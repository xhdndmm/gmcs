//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"crypto/sha1"
	"crypto/subtle"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"gmcs/internal/protocol"
)

// Minecraft 1.21.11 MSMP（Minecraft Server Management Protocol）：
// 基于 WebSocket（RFC 6455）与 HTTP POST 的 JSON-RPC 2.0 管理协议，使用 Bearer Token 鉴权。
const (
	msmpWebSocketGUID         = "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"
	msmpMaxFrameBytes         = 1 << 20 // 1 MiB 单帧上限
	msmpMaxBatchSize          = 64      // 单次 JSON-RPC batch 最大子请求数
	msmpMaxBatchResponseBytes = 2 << 20 // 单次 batch 序列化响应上限（2 MiB）
	msmpNotifyQueueSize       = 64      // 单客户端异步通知队列容量
	msmpMaxClients            = 16
	msmpMaxPlayersLimit       = 10000
	msmpMaxMOTDBytes          = 1024
	msmpMaxSystemMessageBytes = 4096
	msmpWriteTimeout          = 10 * time.Second
	msmpReadIdleTimeout       = 5 * time.Minute
	msmpJSONRPCVersion        = "2.0"
	msmpOpenRPCVersion        = "1.3.2"
	msmpErrParse              = -32700
	msmpErrInvalidReq         = -32600
	msmpErrMethodMissing      = -32601
	msmpErrInvalidParams      = -32602
	msmpErrInternal           = -32603
)

type msmpRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id,omitempty"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params,omitempty"`
}

type msmpResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *msmpRPCError   `json:"error,omitempty"`
}

type msmpNotification struct {
	JSONRPC string `json:"jsonrpc"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type msmpRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    any    `json:"data,omitempty"`
}

type msmpPlayerDTO struct {
	ID   string `json:"id,omitempty"`
	Name string `json:"name"`
}

type msmpOperatorDTO struct {
	Player              msmpPlayerDTO `json:"player"`
	PermissionLevel     int           `json:"permissionLevel"`
	BypassesPlayerLimit bool          `json:"bypassesPlayerLimit"`
}

type msmpBanDTO struct {
	Player  msmpPlayerDTO `json:"player"`
	Reason  string        `json:"reason,omitempty"`
	Source  string        `json:"source,omitempty"`
	Expires string        `json:"expires,omitempty"`
}

type msmpIPBanDTO struct {
	IP      string `json:"ip"`
	Reason  string `json:"reason,omitempty"`
	Source  string `json:"source,omitempty"`
	Expires string `json:"expires,omitempty"`
}

type msmpGameRuleDTO struct {
	Key   string `json:"key"`
	Value any    `json:"value"`
	Type  string `json:"type"`
}

type msmpClient struct {
	conn      net.Conn
	mu        sync.Mutex
	notifyCh  chan []byte
	done      chan struct{}
	closeOnce sync.Once
}

func newMSMPClient(conn net.Conn) *msmpClient {
	return &msmpClient{
		conn:     conn,
		notifyCh: make(chan []byte, msmpNotifyQueueSize),
		done:     make(chan struct{}),
	}
}

func (c *msmpClient) stopNotify() {
	c.closeOnce.Do(func() {
		close(c.done)
	})
}

func (c *msmpClient) notifyLoop(s *Server) {
	for {
		select {
		case <-c.done:
			return
		case payload := <-c.notifyCh:
			if err := c.sendText(payload); err != nil {
				s.unregisterMSMPClient(c)
				_ = c.conn.Close()
				return
			}
		}
	}
}

func (c *msmpClient) enqueueNotification(payload []byte) bool {
	select {
	case <-c.done:
		return false
	default:
	}
	select {
	case c.notifyCh <- payload:
		return true
	default:
		// 慢速客户端队列已满时非阻塞丢弃，避免阻塞游戏主线程。
		return false
	}
}

func (c *msmpClient) sendText(payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(msmpWriteTimeout))
	return writeWSFrame(c.conn, 0x1, payload)
}

func (c *msmpClient) sendPong(payload []byte) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(msmpWriteTimeout))
	return writeWSFrame(c.conn, 0xA, payload)
}

func (c *msmpClient) sendClose() {
	c.mu.Lock()
	defer c.mu.Unlock()
	_ = c.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	_ = writeWSFrame(c.conn, 0x8, nil)
}

// msmpLoop 启动 MSMP HTTP/WebSocket 管理监听并在 ctx 取消时优雅关闭。
func (s *Server) msmpLoop(ctx context.Context) {
	addr := s.config.ManagementServerAddress
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		slog.Error("MSMP 监听启动失败", "address", addr, "err", err)
		return
	}
	slog.Info("MSMP 管理服务已启动", "address", ln.Addr().String())
	s.serveMSMPListener(ctx, ln)
}

func (s *Server) serveMSMPListener(ctx context.Context, ln net.Listener) {
	httpSrv := &http.Server{
		Handler:           s.msmpHandler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		s.closeAllMSMPClients()
	}()
	if err := httpSrv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		slog.Error("MSMP 服务异常退出", "err", err)
	}
}

func (s *Server) msmpHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.mgmtAuthAllowed(r.RemoteAddr) {
			http.Error(w, "too many authentication failures", http.StatusTooManyRequests)
			return
		}
		if !s.authorizeMSMPRequest(r) {
			s.recordMgmtAuthFailure(r.RemoteAddr)
			w.Header().Set("WWW-Authenticate", `Bearer realm="minecraft-management"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		if isWebSocketUpgrade(r) {
			s.handleMSMPWebSocket(w, r)
			return
		}
		if r.Method != http.MethodPost {
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, msmpMaxFrameBytes))
		if err != nil {
			http.Error(w, "failed to read body", http.StatusBadRequest)
			return
		}
		respBytes := s.dispatchMSMPPayload(body)
		w.Header().Set("Content-Type", "application/json; charset=utf-8")
		if len(respBytes) == 0 {
			w.WriteHeader(http.StatusNoContent)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(respBytes)
	})
}

func (s *Server) authorizeMSMPRequest(r *http.Request) bool {
	secret := s.config.ManagementServerSecret
	if secret == "" {
		return false
	}
	auth := strings.TrimSpace(r.Header.Get("Authorization"))
	const prefix = "Bearer "
	if len(auth) <= len(prefix) || !strings.EqualFold(auth[:len(prefix)], prefix) {
		return false
	}
	token := strings.TrimSpace(auth[len(prefix):])
	return subtle.ConstantTimeCompare([]byte(token), []byte(secret)) == 1
}

func isWebSocketUpgrade(r *http.Request) bool {
	if r.Method != http.MethodGet {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(r.Header.Get("Upgrade")), "websocket") &&
		strings.Contains(strings.ToLower(r.Header.Get("Connection")), "upgrade") &&
		strings.TrimSpace(r.Header.Get("Sec-WebSocket-Key")) != ""
}

func computeWebSocketAccept(key string) string {
	sum := sha1.Sum([]byte(strings.TrimSpace(key) + msmpWebSocketGUID))
	return base64.StdEncoding.EncodeToString(sum[:])
}

func isAllowedMSMPOrigin(r *http.Request) bool {
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin == "" {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return false
	}
	return strings.EqualFold(u.Host, r.Host)
}

func (s *Server) handleMSMPWebSocket(w http.ResponseWriter, r *http.Request) {
	if !isAllowedMSMPOrigin(r) {
		http.Error(w, "cross-origin websocket rejected", http.StatusForbidden)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "websocket hijack unsupported", http.StatusInternalServerError)
		return
	}
	s.msmpMu.Lock()
	if len(s.msmpClients)+s.msmpPending >= msmpMaxClients {
		s.msmpMu.Unlock()
		http.Error(w, "too many management connections", http.StatusServiceUnavailable)
		return
	}
	s.msmpPending++
	s.msmpMu.Unlock()
	pendingReleased := false
	releasePending := func() {
		if !pendingReleased {
			s.msmpMu.Lock()
			s.msmpPending--
			s.msmpMu.Unlock()
			pendingReleased = true
		}
	}
	defer releasePending()

	accept := computeWebSocketAccept(r.Header.Get("Sec-WebSocket-Key"))
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	handshake := "HTTP/1.1 101 Switching Protocols\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Accept: " + accept + "\r\n\r\n"
	if _, err := conn.Write([]byte(handshake)); err != nil {
		_ = conn.Close()
		return
	}

	client := newMSMPClient(conn)
	s.msmpMu.Lock()
	s.msmpPending--
	pendingReleased = true
	if s.msmpClients == nil {
		s.msmpClients = make(map[*msmpClient]struct{})
	}
	s.msmpClients[client] = struct{}{}
	s.msmpMu.Unlock()
	go client.notifyLoop(s)
	defer func() {
		s.unregisterMSMPClient(client)
		_ = conn.Close()
	}()

	reader := rw.Reader
	for {
		_ = conn.SetReadDeadline(time.Now().Add(msmpReadIdleTimeout))
		opcode, payload, err := readWSFrameChecked(reader, true)
		if err != nil {
			return
		}
		switch opcode {
		case 0x1: // Text frame (JSON-RPC 2.0)
			if resp := s.dispatchMSMPPayload(payload); len(resp) > 0 {
				if err := client.sendText(resp); err != nil {
					return
				}
			}
		case 0x8: // Close
			client.sendClose()
			return
		case 0x9: // Ping
			if err := client.sendPong(payload); err != nil {
				return
			}
		case 0xA: // Pong
		default:
			// 忽略不支持的帧类型
		}
	}
}

func (s *Server) registerMSMPClient(c *msmpClient) {
	s.msmpMu.Lock()
	if s.msmpClients == nil {
		s.msmpClients = make(map[*msmpClient]struct{})
	}
	s.msmpClients[c] = struct{}{}
	s.msmpMu.Unlock()
}

func (s *Server) unregisterMSMPClient(c *msmpClient) {
	c.stopNotify()
	s.msmpMu.Lock()
	delete(s.msmpClients, c)
	s.msmpMu.Unlock()
}

func (s *Server) closeAllMSMPClients() {
	s.msmpMu.Lock()
	clients := make([]*msmpClient, 0, len(s.msmpClients))
	for c := range s.msmpClients {
		clients = append(clients, c)
	}
	s.msmpClients = nil
	s.msmpMu.Unlock()
	for _, c := range clients {
		c.stopNotify()
		c.sendClose()
		_ = c.conn.Close()
	}
}

// broadcastMSMPNotification 向所有已连接的 MSMP WebSocket 客户端推送事件通知。
func (s *Server) broadcastMSMPNotification(method string, params any) {
	if s == nil {
		return
	}
	s.msmpMu.Lock()
	if len(s.msmpClients) == 0 {
		s.msmpMu.Unlock()
		return
	}
	clients := make([]*msmpClient, 0, len(s.msmpClients))
	for c := range s.msmpClients {
		clients = append(clients, c)
	}
	s.msmpMu.Unlock()

	note := msmpNotification{
		JSONRPC: msmpJSONRPCVersion,
		Method:  method,
		Params:  params,
	}
	raw, err := json.Marshal(note)
	if err != nil {
		return
	}
	for _, c := range clients {
		c.enqueueNotification(raw)
	}
}

// readWSFrame 读取单帧 RFC 6455 WebSocket 载荷（支持客户端掩码解包与 7/16/64 位长度）。
func readWSFrame(r *bufio.Reader) (byte, []byte, error) {
	return readWSFrameChecked(r, false)
}

func readWSFrameChecked(r *bufio.Reader, requireMask bool) (byte, []byte, error) {
	var hdr [2]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return 0, nil, err
	}
	fin := (hdr[0] & 0x80) != 0
	if hdr[0]&0x70 != 0 {
		return 0, nil, errors.New("websocket reserved bits must be zero")
	}
	opcode := hdr[0] & 0x0F
	masked := (hdr[1] & 0x80) != 0
	if requireMask && !masked {
		return 0, nil, errors.New("websocket client frame must be masked")
	}
	length := uint64(hdr[1] & 0x7F)
	switch length {
	case 126:
		var ext [2]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = uint64(binary.BigEndian.Uint16(ext[:]))
	case 127:
		var ext [8]byte
		if _, err := io.ReadFull(r, ext[:]); err != nil {
			return 0, nil, err
		}
		length = binary.BigEndian.Uint64(ext[:])
	}
	if opcode&0x08 != 0 {
		if !fin {
			return 0, nil, errors.New("websocket control frame must not be fragmented")
		}
		if length > 125 {
			return 0, nil, fmt.Errorf("websocket control frame too large: %d", length)
		}
	}
	if length > msmpMaxFrameBytes {
		return 0, nil, fmt.Errorf("websocket frame too large: %d", length)
	}
	var maskKey [4]byte
	if masked {
		if _, err := io.ReadFull(r, maskKey[:]); err != nil {
			return 0, nil, err
		}
	}
	payload := make([]byte, length)
	if _, err := io.ReadFull(r, payload); err != nil {
		return 0, nil, err
	}
	if masked {
		n := len(payload)
		i := 0
		for ; i+4 <= n; i += 4 {
			payload[i] ^= maskKey[0]
			payload[i+1] ^= maskKey[1]
			payload[i+2] ^= maskKey[2]
			payload[i+3] ^= maskKey[3]
		}
		for ; i < n; i++ {
			payload[i] ^= maskKey[i&3]
		}
	}
	return opcode, payload, nil
}

// writeWSFrame 写入服务端到客户端的无掩码 RFC 6455 WebSocket 帧。
func writeWSFrame(w io.Writer, opcode byte, payload []byte) error {
	var header [10]byte
	header[0] = 0x80 | (opcode & 0x0F)
	n := len(payload)
	var hdrLen int
	switch {
	case n < 126:
		header[1] = byte(n)
		hdrLen = 2
	case n <= 0xFFFF:
		header[1] = 126
		binary.BigEndian.PutUint16(header[2:4], uint16(n))
		hdrLen = 4
	default:
		header[1] = 127
		binary.BigEndian.PutUint64(header[2:10], uint64(n))
		hdrLen = 10
	}
	if _, err := w.Write(header[:hdrLen]); err != nil {
		return err
	}
	if n > 0 {
		if _, err := w.Write(payload); err != nil {
			return err
		}
	}
	return nil
}

var r2109MSMPBatchBufPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 1024))
	},
}

const r2109MaxMSMPPooledBufCap = 256 << 10

// dispatchMSMPPayload 解析单个或批量 JSON-RPC 2.0 请求并返回序列化响应。
func (s *Server) dispatchMSMPPayload(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return mustMarshalMSMP(msmpErrorResp(nil, msmpErrParse, "empty request"))
	}
	if trimmed[0] == '[' {
		var batch []json.RawMessage
		if err := json.Unmarshal(trimmed, &batch); err != nil || len(batch) == 0 {
			return mustMarshalMSMP(msmpErrorResp(nil, msmpErrInvalidReq, "invalid batch request"))
		}
		if len(batch) > msmpMaxBatchSize {
			return mustMarshalMSMP(msmpErrorResp(nil, msmpErrInvalidReq, fmt.Sprintf("batch size exceeds limit (%d)", msmpMaxBatchSize)))
		}
		buf := r2109MSMPBatchBufPool.Get().(*bytes.Buffer)
		buf.Reset()
		buf.Grow(len(batch) * 64)
		buf.WriteByte('[')
		count := 0
		for _, item := range batch {
			if resp, hasResp := s.handleSingleMSMP(item); hasResp {
				encoded := mustMarshalMSMP(resp)
				nextLen := buf.Len() + len(encoded) + 1 // +1 for closing ']'
				if count > 0 {
					nextLen++ // +1 for ','
				}
				if nextLen > msmpMaxBatchResponseBytes {
					if buf.Cap() <= r2109MaxMSMPPooledBufCap {
						r2109MSMPBatchBufPool.Put(buf)
					}
					return mustMarshalMSMP(msmpErrorResp(nil, msmpErrInternal, "batch response exceeds size limit"))
				}
				if count > 0 {
					buf.WriteByte(',')
				}
				buf.Write(encoded)
				count++
			}
		}
		if count == 0 {
			if buf.Cap() <= r2109MaxMSMPPooledBufCap {
				r2109MSMPBatchBufPool.Put(buf)
			}
			return nil
		}
		buf.WriteByte(']')
		out := bytes.Clone(buf.Bytes())
		if buf.Cap() <= r2109MaxMSMPPooledBufCap {
			r2109MSMPBatchBufPool.Put(buf)
		}
		return out
	}
	if resp, hasResp := s.handleSingleMSMP(trimmed); hasResp {
		return mustMarshalMSMP(resp)
	}
	return nil
}

func mustMarshalMSMP(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","id":null,"error":{"code":-32603,"message":"marshal error"}}`)
	}
	return b
}

func msmpErrorResp(id json.RawMessage, code int, msg string) msmpResponse {
	if len(id) == 0 {
		id = json.RawMessage("null")
	}
	return msmpResponse{
		JSONRPC: msmpJSONRPCVersion,
		ID:      id,
		Error:   &msmpRPCError{Code: code, Message: msg},
	}
}

func (s *Server) handleSingleMSMP(raw []byte) (msmpResponse, bool) {
	var req msmpRequest
	if err := json.Unmarshal(raw, &req); err != nil {
		return msmpErrorResp(nil, msmpErrParse, "parse error: "+err.Error()), true
	}
	if req.JSONRPC != msmpJSONRPCVersion || req.Method == "" {
		return msmpErrorResp(req.ID, msmpErrInvalidReq, "invalid json-rpc 2.0 request"), true
	}
	isNotification := len(req.ID) == 0
	result, rpcErr := s.executeMSMPMethod(req.Method, req.Params)
	if isNotification {
		return msmpResponse{}, false
	}
	if rpcErr != nil {
		return msmpResponse{
			JSONRPC: msmpJSONRPCVersion,
			ID:      req.ID,
			Error:   rpcErr,
		}, true
	}
	return msmpResponse{
		JSONRPC: msmpJSONRPCVersion,
		ID:      req.ID,
		Result:  result,
	}, true
}

func (s *Server) executeMSMPMethod(method string, params json.RawMessage) (any, *msmpRPCError) {
	switch method {
	case "rpc.discover":
		return msmpOpenRPCSchema(), nil

	// --- Server ---
	case "minecraft:server/status":
		return map[string]any{
			"started": true,
			"players": s.msmpOnlinePlayers(),
			"version": map[string]any{
				"name":     s.config.VersionName,
				"protocol": s.config.ProtocolVersion,
			},
		}, nil
	case "minecraft:server/save":
		s.saveAllPlayerData()
		s.broadcastMSMPNotification("minecraft:notification/server/saved", []any{})
		return true, nil
	case "minecraft:server/stop":
		s.broadcastMSMPNotification("minecraft:notification/server/stopping", []any{})
		s.requestStop()
		return true, nil
	case "minecraft:server/system_message":
		return s.msmpSystemMessage(params)

	// --- Players ---
	case "minecraft:players":
		return s.msmpOnlinePlayers(), nil
	case "minecraft:players/kick":
		return s.msmpKickPlayers(params)

	// --- Allowlist ---
	case "minecraft:allowlist":
		return s.msmpGetAllowlist(), nil
	case "minecraft:allowlist/set":
		return s.msmpSetAllowlist(params)
	case "minecraft:allowlist/add":
		return s.msmpAddAllowlist(params)
	case "minecraft:allowlist/remove":
		return s.msmpRemoveAllowlist(params)
	case "minecraft:allowlist/clear":
		return s.msmpClearAllowlist(), nil

	// --- Bans ---
	case "minecraft:bans":
		return s.msmpGetBans(), nil
	case "minecraft:bans/set":
		return s.msmpSetBans(params)
	case "minecraft:bans/add":
		return s.msmpAddBans(params)
	case "minecraft:bans/remove":
		return s.msmpRemoveBans(params)
	case "minecraft:bans/clear":
		return s.msmpClearBans(), nil

	// --- IP Bans ---
	case "minecraft:ip_bans":
		return s.msmpGetIPBans(), nil
	case "minecraft:ip_bans/set":
		return s.msmpSetIPBans(params)
	case "minecraft:ip_bans/add":
		return s.msmpAddIPBans(params)
	case "minecraft:ip_bans/remove":
		return s.msmpRemoveIPBans(params)
	case "minecraft:ip_bans/clear":
		return s.msmpClearIPBans(), nil

	// --- Operators ---
	case "minecraft:operators":
		return s.msmpGetOperators(), nil
	case "minecraft:operators/set":
		return s.msmpSetOperators(params)
	case "minecraft:operators/add":
		return s.msmpAddOperators(params)
	case "minecraft:operators/remove":
		return s.msmpRemoveOperators(params)
	case "minecraft:operators/clear":
		return s.msmpClearOperators(), nil

	// --- Gamerules ---
	case "minecraft:gamerules":
		return s.msmpGetGameRules(), nil
	case "minecraft:gamerules/update":
		return s.msmpUpdateGameRule(params)

	// --- Server Settings ---
	case "minecraft:serversettings/use_allowlist":
		s.whitelistMu.Lock()
		enabled := s.whitelistEnabled
		s.whitelistMu.Unlock()
		return enabled, nil
	case "minecraft:serversettings/use_allowlist/set":
		val, err := parseMSMPBoolParam(params, "use")
		if err != nil {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
		}
		s.whitelistMu.Lock()
		s.whitelistEnabled = val
		s.whitelistMu.Unlock()
		if err := s.saveWhitelist(); err != nil {
			slog.Warn("failed to persist allowlist setting", "err", err)
		}
		return val, nil
	case "minecraft:serversettings/max_players":
		s.msmpSettingsMu.RLock()
		maxP := s.config.MaxPlayers
		s.msmpSettingsMu.RUnlock()
		return maxP, nil
	case "minecraft:serversettings/max_players/set":
		val, err := parseMSMPIntParam(params, "max")
		if err != nil || val < 1 || val > msmpMaxPlayersLimit {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("max players must be between 1 and %d", msmpMaxPlayersLimit)}
		}
		s.msmpSettingsMu.Lock()
		s.config.MaxPlayers = val
		s.msmpSettingsMu.Unlock()
		return val, nil
	case "minecraft:serversettings/motd":
		s.msmpSettingsMu.RLock()
		motd := s.config.MOTD
		s.msmpSettingsMu.RUnlock()
		return motd, nil
	case "minecraft:serversettings/motd/set":
		val, err := parseMSMPStringParam(params, "message")
		if err != nil {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
		}
		if len(val) > msmpMaxMOTDBytes {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("motd exceeds maximum length (%d bytes)", msmpMaxMOTDBytes)}
		}
		s.msmpSettingsMu.Lock()
		s.config.MOTD = val
		s.msmpSettingsMu.Unlock()
		return val, nil
	case "minecraft:serversettings/difficulty":
		s.msmpSettingsMu.RLock()
		diff := s.config.Difficulty
		s.msmpSettingsMu.RUnlock()
		return diff, nil
	case "minecraft:serversettings/difficulty/set":
		val, err := parseMSMPStringParam(params, "difficulty")
		if err != nil {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
		}
		lower := strings.ToLower(strings.TrimSpace(val))
		switch lower {
		case "peaceful", "easy", "normal", "hard":
		default:
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: "invalid difficulty: " + val}
		}
		s.msmpSettingsMu.Lock()
		s.config.Difficulty = lower
		s.msmpSettingsMu.Unlock()
		return lower, nil

	default:
		return nil, &msmpRPCError{Code: msmpErrMethodMissing, Message: "method not found: " + method}
	}
}

func (s *Server) msmpOnlinePlayers() []msmpPlayerDTO {
	s.mu.Lock()
	out := make([]msmpPlayerDTO, 0, len(s.players))
	for uuid, sess := range s.players {
		out = append(out, msmpPlayerDTO{
			ID:   formatUUIDDashed(uuid),
			Name: sess.name,
		})
	}
	s.mu.Unlock()
	slices.SortFunc(out, func(a, b msmpPlayerDTO) int { return cmp.Compare(a.Name, b.Name) })
	return out
}

func formatUUIDDashed(u [16]byte) string {
	var buf [36]byte
	hex.Encode(buf[0:8], u[0:4])
	buf[8] = '-'
	hex.Encode(buf[9:13], u[4:6])
	buf[13] = '-'
	hex.Encode(buf[14:18], u[6:8])
	buf[18] = '-'
	hex.Encode(buf[19:23], u[8:10])
	buf[23] = '-'
	hex.Encode(buf[24:36], u[10:16])
	return string(buf[:])
}

func (s *Server) msmpSystemMessage(params json.RawMessage) (any, *msmpRPCError) {
	var body struct {
		Message          any             `json:"message"`
		Overlay          bool            `json:"overlay"`
		ReceivingPlayers []msmpPlayerDTO `json:"receivingPlayers"`
	}
	if err := decodeMSMPObjectOrFirstArray(params, &body); err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	text := extractMSMPMessageText(body.Message)
	if text == "" {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: "message must not be empty"}
	}
	if len(text) > msmpMaxSystemMessageBytes {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("message exceeds maximum length (%d bytes)", msmpMaxSystemMessageBytes)}
	}
	pkt := protocol.EncodeSystemChatComponent(protocol.AppendNBTString(nil, text), body.Overlay)
	var targetSet map[string]struct{}
	if len(body.ReceivingPlayers) > 0 {
		targetSet = make(map[string]struct{}, len(body.ReceivingPlayers))
		for _, p := range body.ReceivingPlayers {
			if p.Name != "" {
				targetSet[strings.ToLower(p.Name)] = struct{}{}
			}
			if p.ID != "" {
				targetSet[strings.ToLower(p.ID)] = struct{}{}
			}
		}
	}
	s.mu.Lock()
	targets := make([]*session, 0, len(s.players))
	for uuid, sess := range s.players {
		if targetSet == nil {
			targets = append(targets, sess)
			continue
		}
		if _, ok := targetSet[strings.ToLower(sess.name)]; ok {
			targets = append(targets, sess)
			continue
		}
		if _, ok := targetSet[strings.ToLower(formatUUIDDashed(uuid))]; ok {
			targets = append(targets, sess)
		}
	}
	s.mu.Unlock()
	for _, sess := range targets {
		sess.tryWrite(pkt)
	}
	return true, nil
}

func (s *Server) msmpKickPlayers(params json.RawMessage) (any, *msmpRPCError) {
	var body struct {
		Kick []struct {
			Player  msmpPlayerDTO `json:"player"`
			Message any           `json:"message"`
		} `json:"kick"`
		Players []msmpPlayerDTO `json:"players"`
		Message any             `json:"message"`
	}
	if err := decodeMSMPObjectOrFirstArray(params, &body); err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	type kickTarget struct {
		name   string
		id     string
		reason string
	}
	var targets []kickTarget
	for _, k := range body.Kick {
		reason := extractMSMPMessageText(k.Message)
		if reason == "" {
			reason = "Kicked by server management"
		}
		targets = append(targets, kickTarget{name: k.Player.Name, id: k.Player.ID, reason: reason})
	}
	defaultReason := extractMSMPMessageText(body.Message)
	if defaultReason == "" {
		defaultReason = "Kicked by server management"
	}
	for _, p := range body.Players {
		targets = append(targets, kickTarget{name: p.Name, id: p.ID, reason: defaultReason})
	}

	kicked := make([]msmpPlayerDTO, 0)
	for _, t := range targets {
		var matched *session
		var matchedUUID [16]byte
		s.mu.Lock()
		for uuid, sess := range s.players {
			if (t.name != "" && strings.EqualFold(sess.name, t.name)) ||
				(t.id != "" && strings.EqualFold(formatUUIDDashed(uuid), t.id)) {
				matched = sess
				matchedUUID = uuid
				break
			}
		}
		s.mu.Unlock()
		if matched != nil {
			matched.kickWithMessage(t.reason)
			kicked = append(kicked, msmpPlayerDTO{ID: formatUUIDDashed(matchedUUID), Name: matched.name})
		}
	}
	return kicked, nil
}

// --- Allowlist ---

func (s *Server) msmpGetAllowlist() []msmpPlayerDTO {
	names := s.whitelistNames()
	out := make([]msmpPlayerDTO, 0, len(names))
	for _, n := range names {
		out = append(out, msmpPlayerDTO{Name: n})
	}
	return out
}

const maxMSMPBatchEntries = 256

func validMSMPOperatorName(name string) bool {
	if name == "" || len(name) > 64 || strings.ContainsRune(name, ':') {
		return false
	}
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < 0x20 || c == 0x7f || c == '\r' || c == '\n' {
			return false
		}
	}
	return true
}

func (s *Server) msmpSetAllowlist(params json.RawMessage) (any, *msmpRPCError) {
	players, err := decodeMSMPPlayerList(params, "players")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(players) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many allowlist entries (max %d)", maxMSMPBatchEntries)}
	}
	s.whitelistMu.Lock()
	s.whitelistPlayers = make(map[string]struct{}, len(players))
	for _, p := range players {
		if name := strings.TrimSpace(p.Name); name != "" {
			s.whitelistPlayers[strings.ToLower(name)] = struct{}{}
		}
	}
	s.whitelistMu.Unlock()
	_ = s.saveWhitelist()
	return s.msmpGetAllowlist(), nil
}

func (s *Server) msmpAddAllowlist(params json.RawMessage) (any, *msmpRPCError) {
	players, err := decodeMSMPPlayerList(params, "add")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(players) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many allowlist entries (max %d)", maxMSMPBatchEntries)}
	}
	added := make([]msmpPlayerDTO, 0, len(players))
	s.whitelistMu.Lock()
	if s.whitelistPlayers == nil {
		s.whitelistPlayers = make(map[string]struct{})
	}
	for _, p := range players {
		if name := strings.TrimSpace(p.Name); name != "" {
			key := strings.ToLower(name)
			if _, exists := s.whitelistPlayers[key]; !exists {
				s.whitelistPlayers[key] = struct{}{}
				added = append(added, msmpPlayerDTO{Name: key})
			}
		}
	}
	s.whitelistMu.Unlock()
	_ = s.saveWhitelist()
	for _, a := range added {
		s.broadcastMSMPNotification("minecraft:notification/allowlist/added", []any{a})
	}
	return s.msmpGetAllowlist(), nil
}

func (s *Server) msmpRemoveAllowlist(params json.RawMessage) (any, *msmpRPCError) {
	players, err := decodeMSMPPlayerList(params, "remove")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(players) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many allowlist entries (max %d)", maxMSMPBatchEntries)}
	}
	removed := make([]msmpPlayerDTO, 0, len(players))
	s.whitelistMu.Lock()
	for _, p := range players {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if _, exists := s.whitelistPlayers[key]; exists {
			delete(s.whitelistPlayers, key)
			removed = append(removed, msmpPlayerDTO{Name: key})
		}
	}
	s.whitelistMu.Unlock()
	_ = s.saveWhitelist()
	for _, r := range removed {
		s.broadcastMSMPNotification("minecraft:notification/allowlist/removed", []any{r})
	}
	return s.msmpGetAllowlist(), nil
}

func (s *Server) msmpClearAllowlist() []msmpPlayerDTO {
	s.whitelistMu.Lock()
	s.whitelistPlayers = make(map[string]struct{})
	s.whitelistMu.Unlock()
	_ = s.saveWhitelist()
	return []msmpPlayerDTO{}
}

// --- Bans ---

func (s *Server) msmpGetBans() []msmpBanDTO {
	s.banMu.Lock()
	out := make([]msmpBanDTO, 0, len(s.bannedPlayers))
	for name, reason := range s.bannedPlayers {
		out = append(out, msmpBanDTO{
			Player: msmpPlayerDTO{Name: name},
			Reason: reason,
			Source: "MSMP",
		})
	}
	s.banMu.Unlock()
	slices.SortFunc(out, func(a, b msmpBanDTO) int { return cmp.Compare(a.Player.Name, b.Player.Name) })
	return out
}

func (s *Server) msmpSetBans(params json.RawMessage) (any, *msmpRPCError) {
	bans, err := decodeMSMPBanList(params, "bans")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(bans) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many ban entries (max %d)", maxMSMPBatchEntries)}
	}
	s.banMu.Lock()
	s.bannedPlayers = make(map[string]string, len(bans))
	for _, b := range bans {
		if name := strings.ToLower(strings.TrimSpace(b.Player.Name)); name != "" {
			s.bannedPlayers[name] = b.Reason
		}
	}
	s.banMu.Unlock()
	_ = s.saveBanList()
	return s.msmpGetBans(), nil
}

func (s *Server) msmpAddBans(params json.RawMessage) (any, *msmpRPCError) {
	bans, err := decodeMSMPBanList(params, "add")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(bans) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many ban entries (max %d)", maxMSMPBatchEntries)}
	}
	added := make([]msmpBanDTO, 0, len(bans))
	s.banMu.Lock()
	if s.bannedPlayers == nil {
		s.bannedPlayers = make(map[string]string)
	}
	for _, b := range bans {
		if name := strings.ToLower(strings.TrimSpace(b.Player.Name)); name != "" {
			s.bannedPlayers[name] = b.Reason
			added = append(added, msmpBanDTO{Player: msmpPlayerDTO{Name: name}, Reason: b.Reason, Source: "MSMP"})
		}
	}
	s.banMu.Unlock()
	_ = s.saveBanList()
	for _, a := range added {
		s.broadcastMSMPNotification("minecraft:notification/bans/added", []any{a})
	}
	return s.msmpGetBans(), nil
}

func (s *Server) msmpRemoveBans(params json.RawMessage) (any, *msmpRPCError) {
	players, err := decodeMSMPPlayerList(params, "remove")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(players) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many ban entries (max %d)", maxMSMPBatchEntries)}
	}
	removed := make([]msmpPlayerDTO, 0, len(players))
	s.banMu.Lock()
	for _, p := range players {
		key := strings.ToLower(strings.TrimSpace(p.Name))
		if _, exists := s.bannedPlayers[key]; exists {
			delete(s.bannedPlayers, key)
			removed = append(removed, msmpPlayerDTO{Name: key})
		}
	}
	s.banMu.Unlock()
	_ = s.saveBanList()
	for _, r := range removed {
		s.broadcastMSMPNotification("minecraft:notification/bans/removed", []any{r})
	}
	return s.msmpGetBans(), nil
}

func (s *Server) msmpClearBans() []msmpBanDTO {
	s.banMu.Lock()
	s.bannedPlayers = make(map[string]string)
	s.banMu.Unlock()
	_ = s.saveBanList()
	return []msmpBanDTO{}
}

// --- IP Bans ---

func (s *Server) msmpGetIPBans() []msmpIPBanDTO {
	s.banIPMu.Lock()
	out := make([]msmpIPBanDTO, 0, len(s.bannedIPs))
	for ip, reason := range s.bannedIPs {
		out = append(out, msmpIPBanDTO{IP: ip, Reason: reason, Source: "MSMP"})
	}
	s.banIPMu.Unlock()
	slices.SortFunc(out, func(a, b msmpIPBanDTO) int { return cmp.Compare(a.IP, b.IP) })
	return out
}

func (s *Server) msmpSetIPBans(params json.RawMessage) (any, *msmpRPCError) {
	bans, err := decodeMSMPIPBanList(params, "banlist")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(bans) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many ip ban entries (max %d)", maxMSMPBatchEntries)}
	}
	s.banIPMu.Lock()
	s.bannedIPs = make(map[string]string, len(bans))
	for _, b := range bans {
		if ip := normalizeIP(b.IP); ip != "" {
			s.bannedIPs[ip] = b.Reason
		}
	}
	s.banIPMu.Unlock()
	_ = s.saveBanIPs()
	return s.msmpGetIPBans(), nil
}

func (s *Server) msmpAddIPBans(params json.RawMessage) (any, *msmpRPCError) {
	bans, err := decodeMSMPIPBanList(params, "add")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(bans) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many ip ban entries (max %d)", maxMSMPBatchEntries)}
	}
	added := make([]msmpIPBanDTO, 0, len(bans))
	s.banIPMu.Lock()
	if s.bannedIPs == nil {
		s.bannedIPs = make(map[string]string)
	}
	for _, b := range bans {
		if ip := normalizeIP(b.IP); ip != "" {
			s.bannedIPs[ip] = b.Reason
			added = append(added, msmpIPBanDTO{IP: ip, Reason: b.Reason, Source: "MSMP"})
		}
	}
	s.banIPMu.Unlock()
	_ = s.saveBanIPs()
	for _, a := range added {
		s.broadcastMSMPNotification("minecraft:notification/ip_bans/added", []any{a})
	}
	return s.msmpGetIPBans(), nil
}

func (s *Server) msmpRemoveIPBans(params json.RawMessage) (any, *msmpRPCError) {
	var ips []string
	var obj map[string][]string
	if err := json.Unmarshal(params, &obj); err == nil && len(obj["ip"]) > 0 {
		ips = obj["ip"]
	} else if err := json.Unmarshal(params, &ips); err != nil {
		var arr []json.RawMessage
		if err2 := json.Unmarshal(params, &arr); err2 == nil && len(arr) > 0 {
			_ = json.Unmarshal(arr[0], &ips)
		}
	}
	if len(ips) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many ip ban entries (max %d)", maxMSMPBatchEntries)}
	}
	removed := make([]string, 0, len(ips))
	s.banIPMu.Lock()
	for _, rawIP := range ips {
		ip := normalizeIP(rawIP)
		if _, exists := s.bannedIPs[ip]; exists {
			delete(s.bannedIPs, ip)
			removed = append(removed, ip)
		}
	}
	s.banIPMu.Unlock()
	_ = s.saveBanIPs()
	for _, ip := range removed {
		s.broadcastMSMPNotification("minecraft:notification/ip_bans/removed", []any{ip})
	}
	return s.msmpGetIPBans(), nil
}

func (s *Server) msmpClearIPBans() []msmpIPBanDTO {
	s.banIPMu.Lock()
	s.bannedIPs = make(map[string]string)
	s.banIPMu.Unlock()
	_ = s.saveBanIPs()
	return []msmpIPBanDTO{}
}

// --- Operators ---

func (s *Server) msmpGetOperators() []msmpOperatorDTO {
	s.opsMu.Lock()
	out := make([]msmpOperatorDTO, 0, len(s.config.Ops))
	for _, entry := range s.config.Ops {
		name, lvl := splitOpEntry(entry)
		if name == "" {
			continue
		}
		out = append(out, msmpOperatorDTO{
			Player:              msmpPlayerDTO{Name: name},
			PermissionLevel:     lvl,
			BypassesPlayerLimit: lvl >= 4,
		})
	}
	s.opsMu.Unlock()
	slices.SortFunc(out, func(a, b msmpOperatorDTO) int { return cmp.Compare(a.Player.Name, b.Player.Name) })
	return out
}

func (s *Server) msmpSetOperators(params json.RawMessage) (any, *msmpRPCError) {
	ops, err := decodeMSMPOperatorList(params, "operators")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(ops) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many operator entries (max %d)", maxMSMPBatchEntries)}
	}
	next := make([]string, 0, len(ops))
	for _, op := range ops {
		name := strings.TrimSpace(op.Player.Name)
		if !validMSMPOperatorName(name) {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: "invalid operator name"}
		}
		lvl := op.PermissionLevel
		if lvl < 1 || lvl > 4 {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: "permissionLevel must be between 1 and 4"}
		}
		if lvl == 4 {
			next = append(next, name)
		} else {
			next = append(next, name+":"+strconv.Itoa(lvl))
		}
	}
	s.opsCommandMu.Lock()
	defer s.opsCommandMu.Unlock()
	s.opsMu.Lock()
	s.config.Ops = next
	s.opsMu.Unlock()
	_ = s.saveOps()
	return s.msmpGetOperators(), nil
}

func (s *Server) msmpAddOperators(params json.RawMessage) (any, *msmpRPCError) {
	ops, err := decodeMSMPOperatorList(params, "add")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(ops) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many operator entries (max %d)", maxMSMPBatchEntries)}
	}
	toAdd := make([]msmpOperatorDTO, 0, len(ops))
	for _, op := range ops {
		name := strings.TrimSpace(op.Player.Name)
		if !validMSMPOperatorName(name) {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: "invalid operator name"}
		}
		lvl := op.PermissionLevel
		if lvl < 1 || lvl > 4 {
			return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: "permissionLevel must be between 1 and 4"}
		}
		toAdd = append(toAdd, msmpOperatorDTO{
			Player:              msmpPlayerDTO{Name: name},
			PermissionLevel:     lvl,
			BypassesPlayerLimit: lvl >= 4,
		})
	}
	s.opsCommandMu.Lock()
	added := make([]msmpOperatorDTO, 0, len(toAdd))
	for _, op := range toAdd {
		_ = s.setOpLevel(op.Player.Name, op.PermissionLevel)
		added = append(added, msmpOperatorDTO{
			Player:              msmpPlayerDTO{Name: strings.ToLower(op.Player.Name)},
			PermissionLevel:     op.PermissionLevel,
			BypassesPlayerLimit: op.BypassesPlayerLimit,
		})
	}
	current := s.msmpGetOperators()
	s.opsCommandMu.Unlock()
	for _, a := range added {
		s.broadcastMSMPNotification("minecraft:notification/operators/added", []any{a})
	}
	return current, nil
}

func (s *Server) msmpRemoveOperators(params json.RawMessage) (any, *msmpRPCError) {
	players, err := decodeMSMPPlayerList(params, "remove")
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if len(players) > maxMSMPBatchEntries {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: fmt.Sprintf("too many operator entries (max %d)", maxMSMPBatchEntries)}
	}
	s.opsCommandMu.Lock()
	removed := make([]string, 0, len(players))
	for _, p := range players {
		name := strings.TrimSpace(p.Name)
		if name == "" {
			continue
		}
		exists := false
		s.opsMu.Lock()
		for _, entry := range s.config.Ops {
			entryName, _ := splitOpEntry(entry)
			if entryName != "" && strings.EqualFold(entryName, name) {
				exists = true
				break
			}
		}
		s.opsMu.Unlock()
		if !exists {
			continue
		}
		_ = s.removeOpLevel(name)
		removed = append(removed, strings.ToLower(name))
	}
	current := s.msmpGetOperators()
	s.opsCommandMu.Unlock()
	for _, name := range removed {
		s.broadcastMSMPNotification("minecraft:notification/operators/removed", []any{msmpPlayerDTO{Name: name}})
	}
	return current, nil
}

func (s *Server) msmpClearOperators() []msmpOperatorDTO {
	s.opsCommandMu.Lock()
	defer s.opsCommandMu.Unlock()
	s.opsMu.Lock()
	s.config.Ops = nil
	s.opsMu.Unlock()
	_ = s.saveOps()
	return []msmpOperatorDTO{}
}

// --- Gamerules ---

func (s *Server) msmpGetGameRules() []msmpGameRuleDTO {
	out := make([]msmpGameRuleDTO, 0, len(gameRuleSpecs))
	for _, spec := range gameRuleSpecs {
		rawVal, ok := s.rules.get(spec.name)
		if !ok {
			continue
		}
		dto := msmpGameRuleDTO{Key: spec.name}
		if spec.kind == gameRuleBool {
			dto.Type = "boolean"
			dto.Value = rawVal == "true"
		} else {
			dto.Type = "integer"
			if n, err := strconv.Atoi(rawVal); err == nil {
				dto.Value = n
			} else {
				dto.Value = rawVal
			}
		}
		out = append(out, dto)
	}
	return out
}

func (s *Server) msmpUpdateGameRule(params json.RawMessage) (any, *msmpRPCError) {
	var body struct {
		GameRule *struct {
			Key   string `json:"key"`
			Value any    `json:"value"`
		} `json:"gamerule"`
		Key   string `json:"key"`
		Value any    `json:"value"`
	}
	if err := decodeMSMPObjectOrFirstArray(params, &body); err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	key := body.Key
	val := body.Value
	if body.GameRule != nil {
		key = body.GameRule.Key
		val = body.GameRule.Value
	}
	if key == "" {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: "gamerule key is required"}
	}
	valStr, err := formatMSMPGameRuleValue(val)
	if err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if err := s.rules.set(key, valStr); err != nil {
		return nil, &msmpRPCError{Code: msmpErrInvalidParams, Message: err.Error()}
	}
	if err := s.saveLevelState(); err != nil {
		slog.Warn("failed to persist gamerule update", "key", key, "err", err)
	}
	spec, _ := gameRuleSpecByName(key)
	dto := msmpGameRuleDTO{Key: spec.name}
	if spec.kind == gameRuleBool {
		dto.Type = "boolean"
		dto.Value = strings.EqualFold(valStr, "true")
	} else {
		dto.Type = "integer"
		if n, err := strconv.Atoi(valStr); err == nil {
			dto.Value = n
		} else {
			dto.Value = valStr
		}
	}
	s.broadcastMSMPNotification("minecraft:notification/gamerules/updated", []any{dto})
	return dto, nil
}

func formatMSMPGameRuleValue(v any) (string, error) {
	switch x := v.(type) {
	case bool:
		if x {
			return "true", nil
		}
		return "false", nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) || x < -0x1p63 || x >= 0x1p63 {
			return "", fmt.Errorf("gamerule numeric value out of range")
		}
		return strconv.FormatInt(int64(x), 10), nil
	case string:
		return strings.TrimSpace(x), nil
	default:
		return fmt.Sprint(v), nil
	}
}

// --- Parameter decoding helpers ---

func decodeMSMPObjectOrFirstArray(params json.RawMessage, dst any) error {
	trimmed := bytes.TrimSpace(params)
	if len(trimmed) == 0 {
		return fmt.Errorf("missing params")
	}
	if trimmed[0] == '[' {
		var arr []json.RawMessage
		if err := json.Unmarshal(trimmed, &arr); err != nil || len(arr) == 0 {
			return fmt.Errorf("invalid array params")
		}
		return json.Unmarshal(arr[0], dst)
	}
	return json.Unmarshal(trimmed, dst)
}

func decodeMSMPPlayerList(params json.RawMessage, field string) ([]msmpPlayerDTO, error) {
	first := firstNonSpaceByte(params)
	if first == '{' {
		var wrapper map[string][]msmpPlayerDTO
		if err := json.Unmarshal(params, &wrapper); err == nil {
			if list, ok := wrapper[field]; ok {
				return list, nil
			}
			if list, ok := wrapper["players"]; ok {
				return list, nil
			}
		}
	} else if first == '[' {
		var direct []msmpPlayerDTO
		if err := json.Unmarshal(params, &direct); err == nil {
			return direct, nil
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(params, &arr); err == nil && len(arr) > 0 {
			if err2 := json.Unmarshal(arr[0], &direct); err2 == nil {
				return direct, nil
			}
		}
	}
	return nil, fmt.Errorf("invalid player list params")
}

func decodeMSMPBanList(params json.RawMessage, field string) ([]msmpBanDTO, error) {
	first := firstNonSpaceByte(params)
	if first == '{' {
		var wrapper map[string][]msmpBanDTO
		if err := json.Unmarshal(params, &wrapper); err == nil {
			if list, ok := wrapper[field]; ok {
				return list, nil
			}
		}
	} else if first == '[' {
		var direct []msmpBanDTO
		if err := json.Unmarshal(params, &direct); err == nil {
			return direct, nil
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(params, &arr); err == nil && len(arr) > 0 {
			if err2 := json.Unmarshal(arr[0], &direct); err2 == nil {
				return direct, nil
			}
		}
	}
	return nil, fmt.Errorf("invalid ban list params")
}

func decodeMSMPIPBanList(params json.RawMessage, field string) ([]msmpIPBanDTO, error) {
	first := firstNonSpaceByte(params)
	if first == '{' {
		var wrapper map[string][]msmpIPBanDTO
		if err := json.Unmarshal(params, &wrapper); err == nil {
			if list, ok := wrapper[field]; ok {
				return list, nil
			}
		}
	} else if first == '[' {
		var direct []msmpIPBanDTO
		if err := json.Unmarshal(params, &direct); err == nil {
			return direct, nil
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(params, &arr); err == nil && len(arr) > 0 {
			if err2 := json.Unmarshal(arr[0], &direct); err2 == nil {
				return direct, nil
			}
		}
	}
	return nil, fmt.Errorf("invalid ip ban list params")
}

func decodeMSMPOperatorList(params json.RawMessage, field string) ([]msmpOperatorDTO, error) {
	first := firstNonSpaceByte(params)
	if first == '{' {
		var wrapper map[string][]msmpOperatorDTO
		if err := json.Unmarshal(params, &wrapper); err == nil {
			if list, ok := wrapper[field]; ok {
				return list, nil
			}
		}
	} else if first == '[' {
		var direct []msmpOperatorDTO
		if err := json.Unmarshal(params, &direct); err == nil {
			return direct, nil
		}
		var arr []json.RawMessage
		if err := json.Unmarshal(params, &arr); err == nil && len(arr) > 0 {
			if err2 := json.Unmarshal(arr[0], &direct); err2 == nil {
				return direct, nil
			}
		}
	}
	return nil, fmt.Errorf("invalid operators params")
}

func parseMSMPBoolParam(params json.RawMessage, field string) (bool, error) {
	first := firstNonSpaceByte(params)
	switch first {
	case '{':
		var obj map[string]bool
		if err := json.Unmarshal(params, &obj); err == nil {
			if v, ok := obj[field]; ok {
				return v, nil
			}
		}
	case '[':
		var arr []bool
		if err := json.Unmarshal(params, &arr); err == nil && len(arr) > 0 {
			return arr[0], nil
		}
	default:
		var b bool
		if err := json.Unmarshal(params, &b); err == nil {
			return b, nil
		}
	}
	return false, fmt.Errorf("expected boolean parameter %q", field)
}

func parseMSMPIntParam(params json.RawMessage, field string) (int, error) {
	first := firstNonSpaceByte(params)
	switch first {
	case '{':
		var obj map[string]int
		if err := json.Unmarshal(params, &obj); err == nil {
			if v, ok := obj[field]; ok {
				return v, nil
			}
		}
	case '[':
		var arr []int
		if err := json.Unmarshal(params, &arr); err == nil && len(arr) > 0 {
			return arr[0], nil
		}
	default:
		var n int
		if err := json.Unmarshal(params, &n); err == nil {
			return n, nil
		}
	}
	return 0, fmt.Errorf("expected integer parameter %q", field)
}

func parseMSMPStringParam(params json.RawMessage, field string) (string, error) {
	first := firstNonSpaceByte(params)
	switch first {
	case '{':
		var obj map[string]string
		if err := json.Unmarshal(params, &obj); err == nil {
			if v, ok := obj[field]; ok {
				return v, nil
			}
		}
	case '[':
		var arr []string
		if err := json.Unmarshal(params, &arr); err == nil && len(arr) > 0 {
			return arr[0], nil
		}
	default:
		var str string
		if err := json.Unmarshal(params, &str); err == nil {
			return str, nil
		}
	}
	return "", fmt.Errorf("expected string parameter %q", field)
}

func extractMSMPMessageText(v any) string {
	switch m := v.(type) {
	case string:
		return m
	case map[string]any:
		if lit, ok := m["literal"].(string); ok {
			return lit
		}
		if txt, ok := m["text"].(string); ok {
			return txt
		}
		if tr, ok := m["translatable"].(string); ok {
			return tr
		}
	}
	return ""
}

var (
	cachedMSMPOpenRPCSchemaOnce sync.Once
	cachedMSMPOpenRPCSchemaJSON json.RawMessage
)

func msmpOpenRPCSchema() json.RawMessage {
	cachedMSMPOpenRPCSchemaOnce.Do(func() {
		methods := []string{
			"minecraft:allowlist", "minecraft:allowlist/set", "minecraft:allowlist/add", "minecraft:allowlist/remove", "minecraft:allowlist/clear",
			"minecraft:bans", "minecraft:bans/set", "minecraft:bans/add", "minecraft:bans/remove", "minecraft:bans/clear",
			"minecraft:ip_bans", "minecraft:ip_bans/set", "minecraft:ip_bans/add", "minecraft:ip_bans/remove", "minecraft:ip_bans/clear",
			"minecraft:players", "minecraft:players/kick",
			"minecraft:operators", "minecraft:operators/set", "minecraft:operators/add", "minecraft:operators/remove", "minecraft:operators/clear",
			"minecraft:server/status", "minecraft:server/save", "minecraft:server/stop", "minecraft:server/system_message",
			"minecraft:gamerules", "minecraft:gamerules/update",
			"minecraft:serversettings/use_allowlist", "minecraft:serversettings/use_allowlist/set",
			"minecraft:serversettings/max_players", "minecraft:serversettings/max_players/set",
			"minecraft:serversettings/motd", "minecraft:serversettings/motd/set",
			"minecraft:serversettings/difficulty", "minecraft:serversettings/difficulty/set",
		}
		methodEntries := make([]map[string]string, len(methods))
		for i, m := range methods {
			methodEntries[i] = map[string]string{"name": m}
		}
		raw, err := json.Marshal(map[string]any{
			"openrpc": msmpOpenRPCVersion,
			"info": map[string]string{
				"title":   "Minecraft Server Management Protocol",
				"version": "1.21.11",
			},
			"methods": methodEntries,
		})
		if err == nil {
			cachedMSMPOpenRPCSchemaJSON = json.RawMessage(raw)
		}
	})
	return cachedMSMPOpenRPCSchemaJSON
}
