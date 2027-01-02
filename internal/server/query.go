//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	queryMagic0 byte = 0xFE
	queryMagic1 byte = 0xFD

	queryTypeStat      byte = 0x00
	queryTypeHandshake byte = 0x09

	queryChallengeTTL     = 30 * time.Second
	queryRateLimitBurst   = 30.0
	queryRateLimitPerSec  = 10.0
	queryMaxResponseBytes = 1400
)

// queryChallengeStore 使用无状态轮转 HMAC-SHA256 签发与校验 GameSpy4 challenge token，
// 不保存客户端状态表，彻底消除伪造源 IP 洪泛导致的内存增长或全表清空 DoS。
type queryChallengeStore struct {
	secret [32]byte
}

func newQueryChallengeStore() *queryChallengeStore {
	s := &queryChallengeStore{}
	if _, err := rand.Read(s.secret[:]); err != nil {
		binary.BigEndian.PutUint64(s.secret[:8], uint64(time.Now().UnixNano()))
	}
	return s
}

func queryTimeBucket(now time.Time) int64 {
	win := int64(queryChallengeTTL / time.Second)
	if win <= 0 {
		win = 30
	}
	return now.Unix() / win
}

func (c *queryChallengeStore) deriveToken(host string, bucket int64) int32 {
	mac := hmac.New(sha256.New, c.secret[:])
	_, _ = mac.Write([]byte(host))
	var buf [9]byte
	buf[0] = 0
	binary.BigEndian.PutUint64(buf[1:], uint64(bucket))
	_, _ = mac.Write(buf[:])
	sum := mac.Sum(nil)
	return int32(binary.BigEndian.Uint32(sum[:4]) & 0x7FFFFFFF)
}

func (c *queryChallengeStore) issue(host string, now time.Time) int32 {
	return c.deriveToken(host, queryTimeBucket(now))
}

func (c *queryChallengeStore) verify(host string, token int32, now time.Time) bool {
	bucket := queryTimeBucket(now)
	curr := c.deriveToken(host, bucket)
	prev := c.deriveToken(host, bucket-1)
	return subtle.ConstantTimeEq(token, curr) == 1 || subtle.ConstantTimeEq(token, prev) == 1
}

func queryHostKey(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	return remoteIPKey(addr.String())
}

func queryListenHostPort(listenAddr string) (string, uint16) {
	host := "0.0.0.0"
	port := uint16(25565)
	if h, p, err := net.SplitHostPort(listenAddr); err == nil {
		if h != "" {
			host = h
		}
		if parsed, err := strconv.Atoi(p); err == nil && parsed > 0 && parsed <= 65535 {
			port = uint16(parsed)
		}
	}
	return host, port
}

// queryLoop 按配置启动 GameSpy4 UDP Query 监听，并在 ctx 取消时优雅关闭。
func (s *Server) queryLoop(ctx context.Context) {
	if !s.config.QueryEnabled || s.config.QueryAddress == "" {
		return
	}
	conn, err := net.ListenPacket("udp", s.config.QueryAddress)
	if err != nil {
		slog.Error("GameSpy4 UDP Query 监听失败", "address", s.config.QueryAddress, "err", err)
		return
	}
	slog.Info("GameSpy4 UDP Query 已启动", "address", conn.LocalAddr().String())
	if err := s.ServeQuery(ctx, conn); err != nil && !errors.Is(err, net.ErrClosed) {
		slog.Warn("GameSpy4 UDP Query 退出异常", "err", err)
	}
}

// ServeQuery 在给定 UDP PacketConn 上提供 GameSpy4 Query 服务。
func (s *Server) ServeQuery(ctx context.Context, conn net.PacketConn) error {
	stopClose := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stopClose()

	challenges := newQueryChallengeStore()
	limiter := newIPBucketTable(queryRateLimitBurst, queryRateLimitPerSec)
	buf := make([]byte, 1460)
	for {
		n, remote, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		now := time.Now()
		host := queryHostKey(remote)
		if !limiter.allow(host, now) {
			continue
		}
		reply := s.handleQueryDatagram(challenges, host, buf[:n], now)
		if len(reply) == 0 {
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.WriteTo(reply, remote)
	}
}

func (s *Server) handleQueryDatagram(challenges *queryChallengeStore, host string, data []byte, now time.Time) []byte {
	if s == nil || challenges == nil || len(data) < 7 || data[0] != queryMagic0 || data[1] != queryMagic1 {
		return nil
	}
	pktType := data[2]
	sessionID := data[3:7]

	switch pktType {
	case queryTypeHandshake:
		token := challenges.issue(host, now)
		tokenStr := strconv.FormatInt(int64(token), 10)
		var out bytes.Buffer
		out.WriteByte(queryTypeHandshake)
		out.Write(sessionID)
		out.WriteString(tokenStr)
		out.WriteByte(0)
		return out.Bytes()

	case queryTypeStat:
		if len(data) < 11 {
			return nil
		}
		token := int32(binary.BigEndian.Uint32(data[7:11]))
		if !challenges.verify(host, token, now) {
			return nil
		}
		if len(data) >= 15 {
			return s.encodeQueryFullStat(sessionID)
		}
		return s.encodeQueryBasicStat(sessionID)

	default:
		return nil
	}
}

func (s *Server) queryWorldMapName() string {
	if s == nil {
		return "world"
	}
	name := filepath.Base(s.config.WorldDir)
	if name == "" || name == "." || name == "/" {
		return "world"
	}
	return name
}

func (s *Server) queryOnlinePlayerNames() []string {
	players := s.playerSnapshot()
	names := make([]string, 0, len(players))
	for _, p := range players {
		if p != nil && p.name != "" {
			names = append(names, p.name)
		}
	}
	sort.Strings(names)
	return names
}

func truncateQueryString(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && (s[cut]&0xC0) == 0x80 {
		cut--
	}
	return s[:cut]
}

func (s *Server) encodeQueryBasicStat(sessionID []byte) []byte {
	hostIP, hostPort := queryListenHostPort(s.config.ListenAddress)
	players := s.queryOnlinePlayerNames()

	var out bytes.Buffer
	out.WriteByte(queryTypeStat)
	out.Write(sessionID)
	writeQueryCString(&out, truncateQueryString(s.serverMOTD(), 512))
	writeQueryCString(&out, "SMP")
	writeQueryCString(&out, truncateQueryString(s.queryWorldMapName(), 128))
	writeQueryCString(&out, strconv.Itoa(len(players)))
	writeQueryCString(&out, strconv.Itoa(s.serverMaxPlayers()))
	var portBuf [2]byte
	binary.LittleEndian.PutUint16(portBuf[:], hostPort)
	out.Write(portBuf[:])
	writeQueryCString(&out, truncateQueryString(hostIP, 128))
	if out.Len() > queryMaxResponseBytes {
		return out.Bytes()[:queryMaxResponseBytes]
	}
	return out.Bytes()
}

func (s *Server) encodeQueryFullStat(sessionID []byte) []byte {
	hostIP, hostPort := queryListenHostPort(s.config.ListenAddress)
	players := s.queryOnlinePlayerNames()

	var out bytes.Buffer
	out.WriteByte(queryTypeStat)
	out.Write(sessionID)
	out.Write([]byte{'s', 'p', 'l', 'i', 't', 'n', 'u', 'm', 0x00, 0x80, 0x00})

	kv := [][2]string{
		{"hostname", truncateQueryString(s.serverMOTD(), 512)},
		{"gametype", "SMP"},
		{"game_id", "MINECRAFT"},
		{"version", truncateQueryString(s.config.VersionName, 64)},
		{"plugins", ""},
		{"map", truncateQueryString(s.queryWorldMapName(), 128)},
		{"numplayers", strconv.Itoa(len(players))},
		{"maxplayers", strconv.Itoa(s.serverMaxPlayers())},
		{"hostport", strconv.Itoa(int(hostPort))},
		{"hostip", truncateQueryString(hostIP, 128)},
	}
	for _, pair := range kv {
		writeQueryCString(&out, pair[0])
		writeQueryCString(&out, pair[1])
	}
	out.WriteByte(0)
	out.Write([]byte{0x01, 'p', 'l', 'a', 'y', 'e', 'r', '_', 0x00, 0x00})
	for _, name := range players {
		if out.Len()+len(name)+2 > queryMaxResponseBytes {
			break
		}
		writeQueryCString(&out, name)
	}
	out.WriteByte(0)
	return out.Bytes()
}

func writeQueryCString(buf *bytes.Buffer, s string) {
	if strings.IndexByte(s, 0) >= 0 {
		s = strings.ReplaceAll(s, "\x00", "")
	}
	buf.WriteString(s)
	buf.WriteByte(0)
}
