//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"

	"gmcs/internal/protocol"
)

// Cookie 是 1.21.11 的连接级键值数据（ClientboundCookieRequestPacket /
// ServerboundCookieResponsePacket）。服务端发送 Cookie Request 后，客户端
// 在 Cookie Response 中返回同名 cookie；响应为空表示客户端没有该 cookie。
//
// gmcs 把 cookie 保存在会话里：连接断开/替换后不保留。只有服务端登记过
// 待返回的 key 才会被接收，未请求或未知 key 的响应直接丢弃（与原版服务器
// 对非预期查询响应的防御意图一致，但不主动断线）。

const (
	maxCookieKeyLength = 256
	maxPendingCookies  = 64
	maxStoredCookies   = 64
)

// RequestCookie 向已进入世界的玩家发送 Cookie Request 并登记待返回 key。
// 返回错误表示玩家不在线、key 不是合法 Identifier 或待处理 key 已满。
func (s *Server) RequestCookie(name, key string) error {
	if s == nil {
		return fmt.Errorf("server is nil")
	}
	if len(key) > maxCookieKeyLength || !protocol.ValidIdentifier(key) {
		return fmt.Errorf("invalid cookie key %q", key)
	}
	player := s.findJoinedPlayer(name)
	if player == nil || !player.isJoined() {
		return fmt.Errorf("player %q is not online", name)
	}
	if !player.registerPendingCookie(key) {
		return fmt.Errorf("too many pending cookies for player %q", name)
	}
	player.tryWrite(protocol.EncodeCookieRequest(key))
	return nil
}

// Cookie 返回指定玩家已保存的 cookie 负载。ok=false 表示玩家不在线或没有
// 该 cookie；ok=true 且 len(payload)==0 表示客户端返回了空字节数组。
func (s *Server) Cookie(name, key string) ([]byte, bool) {
	if s == nil || len(key) > maxCookieKeyLength {
		return nil, false
	}
	player := s.findJoinedPlayer(name)
	if player == nil {
		return nil, false
	}
	return player.cookie(key)
}

// registerPendingCookie 登记一个已发送、等待客户端返回的 cookie key。
func (s *session) registerPendingCookie(key string) bool {
	if s == nil || len(key) > maxCookieKeyLength || !protocol.ValidIdentifier(key) {
		return false
	}
	s.cookieMu.Lock()
	defer s.cookieMu.Unlock()
	if s.pendingCookies == nil {
		s.pendingCookies = make(map[string]struct{})
	}
	if _, exists := s.pendingCookies[key]; !exists && len(s.pendingCookies) >= maxPendingCookies {
		return false
	}
	s.pendingCookies[key] = struct{}{}
	return true
}

// handleCookieResponse 解析并保存 Cookie Response。未知/未请求 key、非法
// 负载与超长 payload 都只丢弃，不断线；只有登记过的 key 会覆盖会话 cookie。
func (s *session) handleCookieResponse(packet []byte) {
	if s == nil {
		return
	}
	response, err := protocol.ParseCookieResponse(packet)
	if err != nil {
		return
	}
	if len(response.Key) > maxCookieKeyLength || len(response.Payload) > protocol.MaxCookiePayloadSize {
		return
	}
	s.cookieMu.Lock()
	defer s.cookieMu.Unlock()
	if _, pending := s.pendingCookies[response.Key]; !pending {
		// 已经保存过的 key 也允许客户端主动清除（例如后续响应返回 null）；
		// 未请求且从未保存的 key 仍然丢弃。
		if _, known := s.cookies[response.Key]; !known {
			return
		}
	}
	delete(s.pendingCookies, response.Key)
	if !response.HasPayload {
		delete(s.cookies, response.Key)
		return
	}
	if s.cookies == nil {
		s.cookies = make(map[string][]byte)
	}
	if existing, exists := s.cookies[response.Key]; !exists && len(s.cookies) >= maxStoredCookies {
		return
	} else if len(response.Payload) == 0 {
		s.cookies[response.Key] = nil
	} else if cap(existing) >= len(response.Payload) {
		s.cookies[response.Key] = append(existing[:0], response.Payload...)
	} else {
		s.cookies[response.Key] = append([]byte(nil), response.Payload...)
	}
}

// cookie 返回会话保存的 cookie 负载。
func (s *session) cookie(key string) ([]byte, bool) {
	if s == nil {
		return nil, false
	}
	s.cookieMu.Lock()
	defer s.cookieMu.Unlock()
	payload, ok := s.cookies[key]
	if !ok {
		return nil, false
	}
	if len(payload) == 0 {
		return nil, true
	}
	return append([]byte(nil), payload...), true
}
