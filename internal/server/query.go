//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"log/slog"
	"net"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"
)

const (
	queryMagic0 byte = 0xFE
	queryMagic1 byte = 0xFD

	queryTypeStat      byte = 0x00
	queryTypeHandshake byte = 0x09

	queryChallengeTTL       = 30 * time.Second
	queryChallengeMaxClient = 4096
)

type queryChallenge struct {
	token   int32
	expires time.Time
}

type queryChallengeStore struct {
	mu      sync.Mutex
	entries map[string]queryChallenge
}

func newQueryChallengeStore() *queryChallengeStore {
	return &queryChallengeStore{
		entries: make(map[string]queryChallenge),
	}
}

func (c *queryChallengeStore) issue(host string, now time.Time) int32 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if existing, ok := c.entries[host]; ok && now.Before(existing.expires) {
		return existing.token
	}
	if len(c.entries) >= queryChallengeMaxClient {
		for k, v := range c.entries {
			if !now.Before(v.expires) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= queryChallengeMaxClient {
			clear(c.entries)
		}
	}
	token := randomQueryToken()
	c.entries[host] = queryChallenge{
		token:   token,
		expires: now.Add(queryChallengeTTL),
	}
	return token
}

func (c *queryChallengeStore) verify(host string, token int32, now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[host]
	if !ok || !now.Before(entry.expires) {
		return false
	}
	return entry.token == token
}

func randomQueryToken() int32 {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return int32(time.Now().UnixNano() & 0x7FFFFFFF)
	}
	return int32(binary.BigEndian.Uint32(b[:]) & 0x7FFFFFFF)
}

func queryHostKey(addr net.Addr) string {
	if addr == nil {
		return ""
	}
	host, _, err := net.SplitHostPort(addr.String())
	if err != nil {
		return addr.String()
	}
	return host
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
	buf := make([]byte, 1460)
	for {
		n, remote, err := conn.ReadFrom(buf)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		reply := s.handleQueryDatagram(challenges, queryHostKey(remote), buf[:n], time.Now())
		if len(reply) == 0 {
			continue
		}
		_ = conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
		_, _ = conn.WriteTo(reply, remote)
	}
}

func (s *Server) handleQueryDatagram(challenges *queryChallengeStore, host string, data []byte, now time.Time) []byte {
	if len(data) < 7 || data[0] != queryMagic0 || data[1] != queryMagic1 {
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

func (s *Server) encodeQueryBasicStat(sessionID []byte) []byte {
	hostIP, hostPort := queryListenHostPort(s.config.ListenAddress)
	players := s.queryOnlinePlayerNames()

	var out bytes.Buffer
	out.WriteByte(queryTypeStat)
	out.Write(sessionID)
	writeQueryCString(&out, s.config.MOTD)
	writeQueryCString(&out, "SMP")
	writeQueryCString(&out, s.queryWorldMapName())
	writeQueryCString(&out, strconv.Itoa(len(players)))
	writeQueryCString(&out, strconv.Itoa(s.config.MaxPlayers))
	var portBuf [2]byte
	binary.LittleEndian.PutUint16(portBuf[:], hostPort)
	out.Write(portBuf[:])
	writeQueryCString(&out, hostIP)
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
		{"hostname", s.config.MOTD},
		{"gametype", "SMP"},
		{"game_id", "MINECRAFT"},
		{"version", s.config.VersionName},
		{"plugins", ""},
		{"map", s.queryWorldMapName()},
		{"numplayers", strconv.Itoa(len(players))},
		{"maxplayers", strconv.Itoa(s.config.MaxPlayers)},
		{"hostport", strconv.Itoa(int(hostPort))},
		{"hostip", hostIP},
	}
	for _, pair := range kv {
		writeQueryCString(&out, pair[0])
		writeQueryCString(&out, pair[1])
	}
	out.WriteByte(0)
	out.Write([]byte{0x01, 'p', 'l', 'a', 'y', 'e', 'r', '_', 0x00, 0x00})
	for _, name := range players {
		writeQueryCString(&out, name)
	}
	out.WriteByte(0)
	return out.Bytes()
}

func writeQueryCString(buf *bytes.Buffer, s string) {
	buf.WriteString(s)
	buf.WriteByte(0)
}
