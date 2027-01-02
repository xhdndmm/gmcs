//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"crypto/subtle"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"time"
)

const (
	rconTypeResponse     int32 = 0 // SERVERDATA_RESPONSE_VALUE
	rconTypeExecCommand  int32 = 2 // SERVERDATA_EXECCOMMAND
	rconTypeAuthResponse int32 = 2 // SERVERDATA_AUTH_RESPONSE
	rconTypeAuth         int32 = 3 // SERVERDATA_AUTH

	rconMinPacketLen       = 10   // id(4) + type(4) + 2 null bytes
	rconMaxRequestLen      = 4096 // 原版 Minecraft RCON 单包上限
	rconMaxResponsePayload = 4096 // 单包响应分片上限（不含头尾 10 字节）
	rconMaxConnections     = 16
	rconAuthTimeout        = 10 * time.Second
	rconReadTimeout        = 5 * time.Minute
	rconWriteTimeout       = 15 * time.Second
)

type rconPacket struct {
	ID      int32
	Type    int32
	Payload string
}

var r1903RCONBufPool = sync.Pool{
	New: func() any {
		return new([4 + 4 + 4 + rconMaxResponsePayload + 2]byte)
	},
}

func readRCONPacket(r io.Reader) (rconPacket, error) {
	var lenBuf [4]byte
	if _, err := io.ReadFull(r, lenBuf[:]); err != nil {
		return rconPacket{}, err
	}
	pktLen := int32(binary.LittleEndian.Uint32(lenBuf[:]))
	if pktLen < rconMinPacketLen || pktLen > rconMaxRequestLen {
		return rconPacket{}, fmt.Errorf("invalid rcon packet length %d", pktLen)
	}
	var stackBuf [256]byte
	var pooled *[4 + 4 + 4 + rconMaxResponsePayload + 2]byte
	var body []byte
	if int(pktLen) <= len(stackBuf) {
		body = stackBuf[:pktLen]
	} else {
		pooled = r1903RCONBufPool.Get().(*[4 + 4 + 4 + rconMaxResponsePayload + 2]byte)
		defer r1903RCONBufPool.Put(pooled)
		body = pooled[:pktLen]
	}
	if _, err := io.ReadFull(r, body); err != nil {
		return rconPacket{}, err
	}
	id := int32(binary.LittleEndian.Uint32(body[0:4]))
	pktType := int32(binary.LittleEndian.Uint32(body[4:8]))
	if body[len(body)-2] != 0 || body[len(body)-1] != 0 {
		return rconPacket{}, errors.New("invalid rcon packet terminator")
	}
	payloadBytes := body[8 : len(body)-2]
	return rconPacket{
		ID:      id,
		Type:    pktType,
		Payload: string(payloadBytes),
	}, nil
}

func writeRCONPacket(w io.Writer, pkt rconPacket) error {
	if w == nil {
		return fmt.Errorf("rcon writer is nil")
	}
	payloadLen := len(pkt.Payload)
	if payloadLen > rconMaxResponsePayload {
		return fmt.Errorf("rcon response payload length %d exceeds %d", payloadLen, rconMaxResponsePayload)
	}
	pktLen := int32(4 + 4 + payloadLen + 2)
	totalLen := 4 + int(pktLen)
	var stackBuf [256]byte
	var pooled *[4 + 4 + 4 + rconMaxResponsePayload + 2]byte
	var buf []byte
	if totalLen <= len(stackBuf) {
		buf = stackBuf[:totalLen]
	} else {
		pooled = r1903RCONBufPool.Get().(*[4 + 4 + 4 + rconMaxResponsePayload + 2]byte)
		defer r1903RCONBufPool.Put(pooled)
		buf = pooled[:totalLen]
	}
	binary.LittleEndian.PutUint32(buf[0:4], uint32(pktLen))
	binary.LittleEndian.PutUint32(buf[4:8], uint32(pkt.ID))
	binary.LittleEndian.PutUint32(buf[8:12], uint32(pkt.Type))
	copy(buf[12:12+payloadLen], pkt.Payload)
	buf[12+payloadLen] = 0
	buf[13+payloadLen] = 0
	_, err := w.Write(buf)
	return err
}

// splitRCONPayload 按字节上限切分长输出，避免在 UTF-8 多字节字符中间截断。
func splitRCONPayload(text string, limit int) []string {
	if limit <= 0 || len(text) <= limit {
		return []string{text}
	}
	chunks := make([]string, 0, (len(text)+limit-1)/limit)
	for len(text) > limit {
		cut := limit
		for cut > 0 && (text[cut]&0xC0) == 0x80 {
			cut--
		}
		if cut == 0 {
			cut = limit
		}
		chunks = append(chunks, text[:cut])
		text = text[cut:]
	}
	if len(text) > 0 {
		chunks = append(chunks, text)
	}
	return chunks
}

// rconLoop 按配置启动 Source RCON TCP 监听，并在 ctx 取消时优雅关闭。
func (s *Server) rconLoop(ctx context.Context) {
	if !s.config.RCONEnabled || s.config.RCONAddress == "" || s.config.RCONPassword == "" {
		return
	}
	ln, err := net.Listen("tcp", s.config.RCONAddress)
	if err != nil {
		slog.Error("RCON 监听失败", "address", s.config.RCONAddress, "err", err)
		return
	}
	slog.Info("RCON 已启动", "address", ln.Addr().String())
	if err := s.ServeRCON(ctx, ln); err != nil && !errors.Is(err, net.ErrClosed) {
		slog.Warn("RCON 服务退出异常", "err", err)
	}
}

// ServeRCON 在给定 TCP listener 上提供 Source RCON 协议服务。
func (s *Server) ServeRCON(ctx context.Context, listener net.Listener) error {
	stopClose := context.AfterFunc(ctx, func() {
		_ = listener.Close()
	})
	defer stopClose()

	const rconMaxConnsPerIP = 4
	sem := make(chan struct{}, rconMaxConnections)
	var ipMu sync.Mutex
	ipConns := make(map[string]int)
	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		conn, err := listener.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		peerIP := remoteIP(conn)
		ipMu.Lock()
		if peerIP != "" && ipConns[peerIP] >= rconMaxConnsPerIP {
			ipMu.Unlock()
			_ = conn.Close()
			continue
		}
		select {
		case sem <- struct{}{}:
			if peerIP != "" {
				ipConns[peerIP]++
			}
			ipMu.Unlock()
		default:
			ipMu.Unlock()
			_ = conn.Close()
			continue
		}
		wg.Add(1)
		go func(c net.Conn, ip string) {
			defer wg.Done()
			defer func() {
				if ip != "" {
					ipMu.Lock()
					if ipConns[ip] <= 1 {
						delete(ipConns, ip)
					} else {
						ipConns[ip]--
					}
					ipMu.Unlock()
				}
				<-sem
			}()
			s.handleRCONConn(ctx, c)
		}(conn, peerIP)
	}
}

func (s *Server) handleRCONConn(ctx context.Context, conn net.Conn) {
	defer conn.Close()
	stopClose := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stopClose()

	remoteAddr := ""
	if conn.RemoteAddr() != nil {
		remoteAddr = conn.RemoteAddr().String()
	}
	if !s.mgmtAuthAllowed(remoteAddr) {
		return
	}
	authed := false
	expectedPassword := []byte(s.config.RCONPassword)
	for {
		readTimeout := rconAuthTimeout
		if authed {
			readTimeout = rconReadTimeout
		}
		_ = conn.SetReadDeadline(time.Now().Add(readTimeout))
		pkt, err := readRCONPacket(conn)
		if err != nil {
			return
		}
		switch pkt.Type {
		case rconTypeAuth:
			if !s.mgmtAuthAllowed(remoteAddr) {
				return
			}
			ok := len(expectedPassword) > 0 &&
				subtle.ConstantTimeCompare([]byte(pkt.Payload), expectedPassword) == 1
			_ = conn.SetWriteDeadline(time.Now().Add(rconWriteTimeout))
			if !ok {
				s.recordMgmtAuthFailure(remoteAddr)
				_ = writeRCONPacket(conn, rconPacket{ID: -1, Type: rconTypeAuthResponse})
				return
			}
			authed = true
			if err := writeRCONPacket(conn, rconPacket{ID: pkt.ID, Type: rconTypeAuthResponse}); err != nil {
				return
			}
		case rconTypeExecCommand:
			if !authed {
				_ = conn.SetWriteDeadline(time.Now().Add(rconWriteTimeout))
				_ = writeRCONPacket(conn, rconPacket{ID: -1, Type: rconTypeAuthResponse})
				return
			}
			output, stop := s.ExecuteConsoleCommand(pkt.Payload)
			s.auditLog("rcon_command", "remote", remoteAddr, "command", pkt.Payload)
			for _, chunk := range splitRCONPayload(output, rconMaxResponsePayload) {
				_ = conn.SetWriteDeadline(time.Now().Add(rconWriteTimeout))
				if err := writeRCONPacket(conn, rconPacket{
					ID:      pkt.ID,
					Type:    rconTypeResponse,
					Payload: chunk,
				}); err != nil {
					return
				}
			}
			if stop {
				s.requestStop()
				return
			}
		default:
			if !authed {
				return
			}
			_ = conn.SetWriteDeadline(time.Now().Add(rconWriteTimeout))
			if err := writeRCONPacket(conn, rconPacket{
				ID:      pkt.ID,
				Type:    rconTypeResponse,
				Payload: "Unknown request " + strconv.FormatInt(int64(pkt.Type), 16),
			}); err != nil {
				return
			}
		}
	}
}
