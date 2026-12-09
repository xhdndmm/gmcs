//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net"
	"time"

	"gmcs/internal/protocol"
)

// drainPlayerWrites 刷出仍使用同步写缓冲的会话（登录/配置或轻量测试）。
// Play 阶段会话有独立 writer goroutine，flushWrites 在这里是无操作，
// 因此 Tick 的广播收尾不会触碰任何慢客户端的网络写锁。
func (s *Server) drainPlayerWrites() {
	snapshot := s.playersSnap.Load()
	if snapshot == nil {
		return
	}
	for _, player := range *snapshot {
		player.flushWrites()
	}
}

// testWriteDrainInterval 是后台 Tick 禁用时写缓冲的刷写周期
// （生产模式由 Tick 尾 drain 覆盖，该循环不运行）。
const testWriteDrainInterval = 5 * time.Millisecond

// writeDrainLoop 在后台 Tick 禁用（tickInterval <= 0）时周期刷写会话写缓冲。
func (s *Server) writeDrainLoop(ctx context.Context) {
	if s.tickInterval > 0 {
		return
	}
	ticker := time.NewTicker(testWriteDrainInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.drainPlayerWrites()
		}
	}
}

// unregisterPlayer 从在线列表移除玩家，并通知其他玩家。
// 仅当列表中的会话仍是本会话时才删除（避免快速重连时旧会话
// 误删新会话的在线记录）。最后一名玩家退出时会唤醒卸载循环立即释放资源。
func (s *Server) unregisterPlayer(player *session) {
	s.mu.Lock()
	removed := false
	if current, ok := s.players[player.uuid]; ok && current == player {
		delete(s.players, player.uuid)
		removed = true
	}
	empty := removed && len(s.players) == 0
	if removed {
		s.publishPlayersSnapshotLocked()
	}
	s.mu.Unlock()
	// 被同 UUID 新会话替换的旧会话：只清理自己的实体跟踪，不能发送
	// Player Info Remove / “left the game”，否则会把仍在线的新会话从其他
	// 客户端的玩家列表中移除。
	if !removed {
		s.dropEntityTracking(player)
		return
	}
	if empty {
		s.wakeChunkUnload()
	}

	s.clearVehiclePassenger(player)
	s.dropEntityTracking(player)
	s.broadcastPlayerRemove(player)
	s.broadcastPacketExcluding(protocol.EncodePlayerInfoRemove([][16]byte{player.uuid}), player)
	s.broadcastPacketExcluding(protocol.EncodeSystemChat(player.name+" left the game"), player)
	// 离开广播写给其他会话（tryWrite 进写缓冲）：立即刷出，
	// 否则要等下一个 Tick 或接收方的下一个包才会到达。
	s.drainPlayerWrites()
}

// isFullFor 报告服务器对给定会话是否已达人数上限。
// 同 UUID 的既有会话视为重连替换（registerPlayer 会覆盖并踢掉旧会话），
// 不占用新名额；MaxPlayers <= 0 视为不限制。
func (s *Server) isFullFor(player *session) bool {
	if s.config.MaxPlayers <= 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.players) < s.config.MaxPlayers {
		return false
	}
	_, replacing := s.players[player.uuid]
	return !replacing
}

// wakeChunkUnload 非阻塞地唤醒区块卸载循环（容量 1，重复信号会被合并）。
// 直接构造的最小 Server（命令测试等）没有 unloadNow 通道，此时忽略。
func (s *Server) wakeChunkUnload() {
	if s.unloadNow == nil {
		return
	}
	select {
	case s.unloadNow <- struct{}{}:
	default:
	}
}

// broadcastPacket 向所有在线玩家发送数据包（忽略单个玩家的写失败）。
func (s *Server) broadcastPacket(packet []byte) {
	s.broadcastPacketExcluding(packet, nil)
}

// broadcastPacketExcluding 向除 except 外的在线玩家发送数据包。
// 压缩帧只构造一次（内容与接收者无关），多玩家共享同一份只读字节：
// 广播规模（玩家数）不再重复压缩与分配；无接收者时不构造。
func (s *Server) broadcastPacketExcluding(packet []byte, except *session) {
	s.mu.Lock()
	targets := make([]*session, 0, len(s.players))
	for _, player := range s.players {
		if player != except {
			targets = append(targets, player)
		}
	}
	s.mu.Unlock()
	if len(targets) == 0 {
		return
	}
	frame, err := protocol.CompressPacketFrame(packet, compressionThreshold)
	if err != nil {
		slog.Error("构造广播帧失败", "error", err)
		return
	}
	for _, player := range targets {
		if err := player.writeFrame(frame); err != nil {
			_ = player.conn.Close()
		}
	}
}

// broadcastChatMessage 广播一条已通过校验的玩家聊天消息（含签名与确认窗口转发）。
//
// 与原版一致：
//   - 每条消息为每个接收连接独立编号（Player Chat 的 globalIndex）；
//   - 收到消息的连接把消息签名记入自己的确认窗口（addPending），
//     待确认数量超过上限时断开该连接。
func (s *Server) broadcastChatMessage(sender *session, message playerChatMessage) {
	s.mu.Lock()
	targets := make([]*session, 0, len(s.players))
	for _, player := range s.players {
		targets = append(targets, player)
	}
	s.mu.Unlock()
	for _, player := range targets {
		// 先登记确认窗口再入队发送：客户端可能在收到包后立刻回传
		// LastSeenMessages.Update，若先发送再登记会产生窗口竞争。
		if len(message.signature) == protocol.MaxChatSignatureLength {
			player.recordPendingChatSignature(message.signature)
		}
		data := protocol.PlayerChatData{
			GlobalIndex: player.nextChatGlobalIndex(),
			SenderUUID:  sender.uuid,
			SenderIndex: message.index,
			Signature:   message.signature,
			Message:     message.content,
			Timestamp:   message.timestampMillis,
			Salt:        message.salt,
			LastSeen:    message.lastSeen,
			DisplayName: sender.name,
		}
		player.tryWrite(protocol.EncodePlayerChatMessage(data))
	}
	slog.Info("chat", "name", sender.name, "message", message.content)
	s.auditLog("chat", "player", sender.name, "message", message.content)
}

// secureProfileEnforced 报告服务器是否强制安全档案（原版 enforce-secure-profile）。
// 原版在离线模式下忽略该选项（客户端无法获取档案密钥）。
func (s *Server) secureProfileEnforced() bool {
	return s.config.OnlineMode && s.config.EnforceSecureProfile
}

// remoteIP 提取连接的远端 IP（用于预认证连接配额）。
func remoteIP(conn net.Conn) string {
	if conn == nil {
		return ""
	}
	if host, _, err := net.SplitHostPort(conn.RemoteAddr().String()); err == nil {
		return host
	}
	return conn.RemoteAddr().String()
}

// acquirePreAuth 为连接申请每 IP 预认证配额；超过上限时返回 nil。
func (s *Server) acquirePreAuth(ip string) *preAuthLease {
	s.preAuthMu.Lock()
	defer s.preAuthMu.Unlock()
	if s.preAuth == nil {
		s.preAuth = make(map[string]int)
	}
	if s.preAuth[ip] >= maxPreAuthPerIP {
		return nil
	}
	s.preAuth[ip]++
	return &preAuthLease{server: s, ip: ip}
}

func (s *Server) serveClient(conn net.Conn) {
	defer s.wg.Done()
	lease := s.acquirePreAuth(remoteIP(conn))
	if lease == nil {
		_ = conn.Close()
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		<-s.clients
		return
	}
	defer lease.release()
	defer func() {
		_ = conn.Close()
		s.mu.Lock()
		delete(s.conns, conn)
		s.mu.Unlock()
		<-s.clients
	}()

	_ = conn.SetReadDeadline(time.Now().Add(clientTimeout))
	handshakePacket, err := protocol.ReadPacket(conn)
	if err != nil {
		return
	}
	handshake, err := protocol.ParseHandshake(handshakePacket)
	if err != nil {
		return
	}

	switch handshake.NextState {
	case 1:
		s.handleStatus(conn)
	case 2:
		sess := newSession(s, conn, handshake.ProtocolVersion)
		sess.preAuth = lease
		sess.run()
	default:
		return
	}
}

func (s *Server) handleStatus(conn net.Conn) {
	request, err := protocol.ReadPacket(conn)
	if err != nil {
		return
	}
	requestID, requestSize, err := protocol.DecodeVarInt(request)
	if err != nil || requestID != 0 || requestSize != len(request) {
		return
	}

	s.mu.Lock()
	online := len(s.players)
	s.mu.Unlock()

	status, err := json.Marshal(struct {
		Version struct {
			Name     string `json:"name"`
			Protocol int32  `json:"protocol"`
		} `json:"version"`
		Players struct {
			Max    int `json:"max"`
			Online int `json:"online"`
		} `json:"players"`
		Description struct {
			Text string `json:"text"`
		} `json:"description"`
		// EnforcesSecureChat = true 时客户端把服务器标记为“强制安全档案”
		// （去掉服务器列表的“未验证”警告）；正版模式且未关闭强制安全档案时为 true。
		EnforcesSecureChat bool `json:"enforcesSecureChat"`
		PreviewsChat       bool `json:"previewsChat"`
	}{
		Version: struct {
			Name     string `json:"name"`
			Protocol int32  `json:"protocol"`
		}{Name: s.config.VersionName, Protocol: s.config.ProtocolVersion},
		Players: struct {
			Max    int `json:"max"`
			Online int `json:"online"`
		}{Max: s.config.MaxPlayers, Online: online},
		Description: struct {
			Text string `json:"text"`
		}{Text: s.config.MOTD},
		EnforcesSecureChat: s.secureProfileEnforced(),
	})
	if err != nil {
		return
	}
	response := protocol.AppendVarInt(nil, 0)
	response = protocol.AppendVarInt(response, int32(len(status)))
	response = append(response, status...)
	_ = conn.SetWriteDeadline(time.Now().Add(sessionWriteTimeout))
	if err := protocol.WritePacket(conn, response); err != nil {
		return
	}

	ping, err := protocol.ReadPacket(conn)
	if err != nil {
		return
	}
	pingID, pingIDSize, err := protocol.DecodeVarInt(ping)
	if err != nil || pingID != 1 || len(ping)-pingIDSize != 8 {
		return
	}
	pong := protocol.AppendVarInt(nil, 1)
	pong = append(pong, ping[pingIDSize:]...)
	_ = conn.SetWriteDeadline(time.Now().Add(sessionWriteTimeout))
	_ = protocol.WritePacket(conn, pong)
}

func DecodeStatusResponse(packet []byte) (string, error) {
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != 0 {
		return "", fmt.Errorf("invalid status response packet ID")
	}
	length, offset, err := decodeLength(packet, offset)
	if err != nil || length < 0 || int(length) != len(packet)-offset {
		return "", fmt.Errorf("invalid status response string length")
	}
	return string(packet[offset:]), nil
}

func decodeLength(packet []byte, offset int) (int32, int, error) {
	length, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return 0, offset, err
	}
	return length, offset + size, nil
}
