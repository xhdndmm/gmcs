//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
)

// worldBorderSnapshot 返回当前世界边界的中心与半边长。
func (s *Server) worldBorderSnapshot() (centerX, centerZ, half float64) {
	s.borderMu.RLock()
	defer s.borderMu.RUnlock()
	return s.borderCenterX, s.borderCenterZ, s.borderHalfSize
}

// worldBorderPacket 用当前警告/伤害设置构造边界同步包。
func (s *Server) worldBorderPacket(centerX, centerZ, size float64) []byte {
	s.borderMu.RLock()
	warningBlocks, warningTime := s.borderWarningBlocks, s.borderWarningTime
	s.borderMu.RUnlock()
	return protocol.EncodeInitializeWorldBorder(centerX, centerZ, size, size, 0, 29999984, warningBlocks, warningTime)
}

// setWorldBorder 更新世界边界并把客户端同步包返回给调用方广播。
func (s *Server) setWorldBorder(centerX, centerZ, size float64) []byte {
	half := size / 2
	s.borderMu.Lock()
	s.borderCenterX, s.borderCenterZ, s.borderHalfSize = centerX, centerZ, half
	s.borderMu.Unlock()
	return s.worldBorderPacket(centerX, centerZ, size)
}

// setWorldBorderSettings 更新伤害/警告参数。
func (s *Server) setWorldBorderSettings(damageAmount, damageBuffer float64, warningBlocks, warningTime int32) {
	s.borderMu.Lock()
	s.borderDamageAmount, s.borderDamageBuffer = damageAmount, damageBuffer
	s.borderWarningBlocks, s.borderWarningTime = warningBlocks, warningTime
	s.borderMu.Unlock()
}

// worldBorderDamageConfig 返回边界伤害参数。
func (s *Server) worldBorderDamageConfig() (amount, buffer float64) {
	s.borderMu.RLock()
	defer s.borderMu.RUnlock()
	return s.borderDamageAmount, s.borderDamageBuffer
}

// tickWorldBorderDamage 每秒对越过伤害缓冲区的玩家结算一次边界伤害。
func (s *session) tickWorldBorderDamage(server *Server, x, z float64) {
	centerX, centerZ, half := server.worldBorderSnapshot()
	if half <= 0 || server.worldAge.Load()%20 != 0 {
		return
	}
	distance := math.Max(math.Abs(x-centerX)-half, math.Abs(z-centerZ)-half)
	amount, buffer := server.worldBorderDamageConfig()
	if distance <= buffer {
		return
	}
	damage := float32(math.Ceil((distance - buffer) * amount))
	if damage < 1 {
		damage = 1
	}
	server.damagePlayerWithMessage(s, damage, "world border", 0, server.borderDamageTypeID, nil,
		"%s hit the world border")
}
