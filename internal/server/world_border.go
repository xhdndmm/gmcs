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

// setWorldBorder 立即更新世界边界并把客户端同步包返回给调用方广播。
func (s *Server) setWorldBorder(centerX, centerZ, size float64) []byte {
	half := size / 2
	s.borderMu.Lock()
	s.borderCenterX, s.borderCenterZ, s.borderHalfSize = centerX, centerZ, half
	s.borderTargetHalf, s.borderStep, s.borderTicksLeft = 0, 0, 0
	s.borderMu.Unlock()
	return s.worldBorderPacket(centerX, centerZ, size)
}

// setWorldBorderTimed 在 ticks 个 tick 内线性收缩/扩展到 targetSize。
// 返回一次带旧/新直径与速度的初始化包，客户端自行插值；服务端每 tick
// 推进同一个半边长，保证碰撞与伤害使用当前值。
func (s *Server) setWorldBorderTimed(centerX, centerZ, targetSize float64, ticks int) []byte {
	if ticks <= 0 {
		return s.setWorldBorder(centerX, centerZ, targetSize)
	}
	targetHalf := targetSize / 2
	s.borderMu.Lock()
	current := s.borderHalfSize
	s.borderCenterX, s.borderCenterZ = centerX, centerZ
	s.borderTargetHalf = targetHalf
	s.borderTicksLeft = ticks
	s.borderStep = (targetHalf - current) / float64(ticks)
	currentSize := current * 2
	warningBlocks, warningTime := s.borderWarningBlocks, s.borderWarningTime
	s.borderMu.Unlock()
	speed := int32(math.Ceil(math.Abs(targetSize-currentSize) / float64(ticks)))
	return protocol.EncodeInitializeWorldBorder(centerX, centerZ, currentSize, targetSize, speed, 29999984, warningBlocks, warningTime)
}

// tickWorldBorder 推进正在收缩/扩展的世界边界。
func (s *Server) tickWorldBorder() {
	s.borderMu.Lock()
	defer s.borderMu.Unlock()
	if s.borderTicksLeft <= 0 {
		return
	}
	s.borderTicksLeft--
	if s.borderTicksLeft <= 0 {
		s.borderHalfSize = s.borderTargetHalf
		s.borderTargetHalf, s.borderStep = 0, 0
		return
	}
	s.borderHalfSize += s.borderStep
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
