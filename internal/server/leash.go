//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
)

// tickLeashes 推进玩家牵引绳：解析持有者、同步链接，并在超过 6 格时把
// 生物拉向持有者。当前只实现玩家牵引，尚未实现栅栏绳结实体。
func (s *Server) tickLeashes(players []*session) {
	// 没有牵引时不要每 tick 为玩家构建 UUID map（空服务器热路径）。
	s.entityMu.Lock()
	hasLeash := false
	for _, m := range s.mobs {
		if m.LeashHolder != [16]byte{} {
			hasLeash = true
			break
		}
	}
	s.entityMu.Unlock()
	if !hasLeash {
		return
	}
	byUUID := make(map[[16]byte]*session, len(players))
	for _, player := range players {
		if player != nil && player.isJoined() {
			byUUID[player.uuid] = player
		}
	}
	var moves []pendingMove
	var links []pendingPacket
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m.Dead || m.LeashHolder == [16]byte{} {
			continue
		}
		holder := byUUID[m.LeashHolder]
		if holder == nil {
			// 玩家离线：保留 UUID，重连后继续牵引。
			continue
		}
		if holder.isDead() || holder.dimensionID() != m.Dim {
			m.LeashHolder = [16]byte{}
			m.LeashHolderID = 0
			links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, 0), x: m.X, z: m.Z})
			continue
		}
		if m.LeashHolderID != holder.entityID {
			m.LeashHolderID = holder.entityID
			links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, holder.entityID), x: m.X, z: m.Z})
		}
		px, py, pz, _, _ := holder.playerPosition()
		dx, dz := px-m.X, pz-m.Z
		distance := math.Hypot(dx, dz)
		if distance <= 6 || distance < 1e-6 {
			continue
		}
		step := math.Min(distance-6, 0.5)
		m.X += dx / distance * step
		m.Z += dz / distance * step
		m.Y += (py + 1 - m.Y) * 0.2
		m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
		moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	}
	s.entityMu.Unlock()
	playersSnapshot := s.playerSnapshot()
	for _, link := range links {
		s.broadcastToNearby(link.dim, link.packet, link.x, link.z, playersSnapshot)
	}
	for _, move := range moves {
		s.broadcastToNearby(move.dim,
			protocol.EncodeEntityPositionSync(move.id, move.x, move.y, move.z, 0, 0, 0, move.yaw, move.pitch, true),
			move.x, move.z, playersSnapshot)
	}
}
