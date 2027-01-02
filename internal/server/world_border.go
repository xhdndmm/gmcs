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
	if s == nil {
		return 0, 0, 0
	}
	s.borderMu.RLock()
	centerX, centerZ, half = s.borderCenterX, s.borderCenterZ, s.borderHalfSize
	s.borderMu.RUnlock()
	return centerX, centerZ, half
}

// worldBorderLerpTicks 把剩余 tick 数限制到协议 VarInt 可表示范围。
func worldBorderLerpTicks(ticks int) int32 {
	if ticks <= 0 {
		return 0
	}
	if ticks > math.MaxInt32 {
		return math.MaxInt32
	}
	return int32(ticks)
}

// worldBorderPacket 用当前警告/伤害设置构造边界同步包。
// 收缩/扩展进行中时返回带剩余 lerp 时长的动画包，让中途加入或重新同步的
// 客户端与服务端继续同一段插值；该字段在客户端是持续 tick 数，不是每 tick
// 的直径变化速度。
func (s *Server) worldBorderPacket(centerX, centerZ, size float64) []byte {
	s.borderMu.RLock()
	currentSize := s.borderHalfSize * 2
	targetHalf, ticksLeft := s.borderTargetHalf, s.borderTicksLeft
	warningBlocks, warningTime := s.borderWarningBlocks, s.borderWarningTime
	s.borderMu.RUnlock()
	if ticksLeft > 0 {
		return protocol.EncodeInitializeWorldBorder(centerX, centerZ, currentSize, targetHalf*2,
			worldBorderLerpTicks(ticksLeft), 29999984, warningBlocks, warningTime)
	}
	return protocol.EncodeInitializeWorldBorder(centerX, centerZ, size, size, 0, 29999984, warningBlocks, warningTime)
}

func (s *Server) worldBorderStatePacket() []byte {
	if s == nil {
		return protocol.EncodeInitializeWorldBorder(0, 0, 0, 0, 0, 29999984, 0, 0)
	}
	s.borderMu.RLock()
	centerX, centerZ, half := s.borderCenterX, s.borderCenterZ, s.borderHalfSize
	targetHalf, ticksLeft := s.borderTargetHalf, s.borderTicksLeft
	warningBlocks, warningTime := s.borderWarningBlocks, s.borderWarningTime
	s.borderMu.RUnlock()
	size := half * 2
	if ticksLeft > 0 {
		return protocol.EncodeInitializeWorldBorder(centerX, centerZ, size, targetHalf*2,
			worldBorderLerpTicks(ticksLeft), 29999984, warningBlocks, warningTime)
	}
	return protocol.EncodeInitializeWorldBorder(centerX, centerZ, size, size, 0, 29999984, warningBlocks, warningTime)
}

// setWorldBorder 立即更新世界边界并把 Set Border Size 包返回给调用方广播。
// 客户端已通过 Initialize Border 获知中心/警告参数，单独改变尺寸时只需
// 原版 WorldBorder.setSize 对应的增量包。
func (s *Server) setWorldBorder(centerX, centerZ, size float64) []byte {
	if s == nil {
		return nil
	}
	if !isFiniteFloat64(centerX) || !isFiniteFloat64(centerZ) || !isFiniteFloat64(size) || size <= 0 {
		return s.worldBorderStatePacket()
	}
	half := size / 2
	s.borderMu.Lock()
	s.borderCenterX, s.borderCenterZ, s.borderHalfSize = centerX, centerZ, half
	s.borderTargetHalf, s.borderStep, s.borderTicksLeft = 0, 0, 0
	s.borderMu.Unlock()
	s.clampPlayersToWorldBorder()
	return protocol.EncodeSetBorderSize(size)
}

// setWorldBorderCenter 只更新边界中心，保留正在进行的收缩/扩展，并返回
// Set Border Center 包。
func (s *Server) setWorldBorderCenter(centerX, centerZ float64) []byte {
	if s == nil {
		return nil
	}
	if !isFiniteFloat64(centerX) || !isFiniteFloat64(centerZ) {
		return s.worldBorderStatePacket()
	}
	s.borderMu.Lock()
	s.borderCenterX, s.borderCenterZ = centerX, centerZ
	s.borderMu.Unlock()
	s.clampPlayersToWorldBorder()
	return protocol.EncodeSetBorderCenter(centerX, centerZ)
}

// startWorldBorderLerp 应用一次定时收缩/扩展并返回起始尺寸与协议可表示的
// 剩余 lerp 时长。ticks <= 0 或目标尺寸等于当前尺寸时不启动动画，调用方
// 应改走立即切换路径。
func (s *Server) startWorldBorderLerp(centerX, centerZ, targetSize float64, ticks int) (currentSize float64, lerpTicks int32, ok bool) {
	if s == nil || ticks <= 0 || !isFiniteFloat64(centerX) || !isFiniteFloat64(centerZ) ||
		!isFiniteFloat64(targetSize) || targetSize <= 0 {
		return 0, 0, false
	}
	if ticks > math.MaxInt32 {
		ticks = math.MaxInt32
	}
	targetHalf := targetSize / 2
	s.borderMu.Lock()
	current := s.borderHalfSize
	if targetHalf == current {
		s.borderMu.Unlock()
		return 0, 0, false
	}
	s.borderCenterX, s.borderCenterZ = centerX, centerZ
	s.borderTargetHalf = targetHalf
	s.borderTicksLeft = ticks
	s.borderStep = (targetHalf - current) / float64(ticks)
	currentSize = current * 2
	s.borderMu.Unlock()
	return currentSize, worldBorderLerpTicks(ticks), true
}

// setWorldBorderTimed 在 ticks 个 tick 内线性收缩/扩展到 targetSize。
// 返回一次带旧/新直径与剩余 lerp 时长的初始化包，客户端自行插值；服务端
// 每 tick 推进同一个半边长，保证碰撞与伤害使用当前值。
func (s *Server) setWorldBorderTimed(centerX, centerZ, targetSize float64, ticks int) []byte {
	if ticks <= 0 {
		return s.setWorldBorder(centerX, centerZ, targetSize)
	}
	currentSize, lerpTicks, ok := s.startWorldBorderLerp(centerX, centerZ, targetSize, ticks)
	if !ok {
		return s.setWorldBorder(centerX, centerZ, targetSize)
	}
	warningBlocks, warningTime := s.worldBorderWarningConfig()
	return protocol.EncodeInitializeWorldBorder(centerX, centerZ, currentSize, targetSize,
		lerpTicks, 29999984, warningBlocks, warningTime)
}

// setWorldBorderTimedLerp 与 setWorldBorderTimed 相同地推进服务端动画，但返回
// 原版 WorldBorder.lerpSizeBetween 对应的 Set Border Lerp Size 增量包。
func (s *Server) setWorldBorderTimedLerp(centerX, centerZ, targetSize float64, ticks int) []byte {
	if ticks <= 0 {
		return s.setWorldBorder(centerX, centerZ, targetSize)
	}
	currentSize, lerpTicks, ok := s.startWorldBorderLerp(centerX, centerZ, targetSize, ticks)
	if !ok {
		return s.setWorldBorder(centerX, centerZ, targetSize)
	}
	return protocol.EncodeSetBorderLerpSize(currentSize, targetSize, int64(lerpTicks))
}

// tickWorldBorder 推进正在收缩/扩展的世界边界；动画结束时把仍在边界外的
// 玩家拉回边界内（gmcs 没有原版边界推挤碰撞，需要显式夹取）。
func (s *Server) tickWorldBorder() {
	s.borderMu.Lock()
	if s.borderTicksLeft <= 0 {
		s.borderMu.Unlock()
		return
	}
	s.borderTicksLeft--
	finished := s.borderTicksLeft <= 0
	if finished {
		s.borderHalfSize = s.borderTargetHalf
		s.borderTargetHalf, s.borderStep = 0, 0
	} else {
		s.borderHalfSize += s.borderStep
	}
	s.borderMu.Unlock()
	if finished {
		s.clampPlayersToWorldBorder()
	}
}

// setWorldBorderSettings 更新伤害/警告参数。
func (s *Server) setWorldBorderSettings(damageAmount, damageBuffer float64, warningBlocks, warningTime int32) {
	if s == nil {
		return
	}
	if !isFiniteFloat64(damageAmount) || damageAmount < 0 {
		damageAmount = 0
	}
	if !isFiniteFloat64(damageBuffer) || damageBuffer < 0 {
		damageBuffer = 0
	}
	if warningBlocks < 0 {
		warningBlocks = 0
	}
	if warningTime < 0 {
		warningTime = 0
	}
	s.borderMu.Lock()
	s.borderDamageAmount, s.borderDamageBuffer = damageAmount, damageBuffer
	s.borderWarningBlocks, s.borderWarningTime = warningBlocks, warningTime
	s.borderMu.Unlock()
}

// worldBorderWarningDistancePacket 返回当前警告距离的增量包
// （原版 WorldBorder.setWarningBlocks 的客户端同步）。
func (s *Server) worldBorderWarningDistancePacket() []byte {
	warningBlocks, _ := s.worldBorderWarningConfig()
	return protocol.EncodeSetBorderWarningDistance(warningBlocks)
}

// worldBorderWarningDelayPacket 返回当前警告时间的增量包
// （原版 WorldBorder.setWarningTime 的客户端同步）。
func (s *Server) worldBorderWarningDelayPacket() []byte {
	_, warningTime := s.worldBorderWarningConfig()
	return protocol.EncodeSetBorderWarningDelay(warningTime)
}

// worldBorderDamageConfig 返回边界伤害参数。
func (s *Server) worldBorderDamageConfig() (amount, buffer float64) {
	s.borderMu.RLock()
	amount, buffer = s.borderDamageAmount, s.borderDamageBuffer
	s.borderMu.RUnlock()
	return amount, buffer
}

// worldBorderWarningConfig 返回客户端警告距离与警告时间（tick）。
func (s *Server) worldBorderWarningConfig() (warningBlocks, warningTime int32) {
	s.borderMu.RLock()
	warningBlocks, warningTime = s.borderWarningBlocks, s.borderWarningTime
	s.borderMu.RUnlock()
	return warningBlocks, warningTime
}

// worldBorderDamageFor 计算越过伤害缓冲区后的单次伤害：与原版一致，按
// ceil((距离 - 缓冲区) × 伤害系数) 取整；系数为 0 时边界伤害关闭。
func worldBorderDamageFor(distance, buffer, amount float64) float32 {
	if !isFiniteFloat64(distance) || !isFiniteFloat64(buffer) || !isFiniteFloat64(amount) ||
		amount <= 0 || distance <= buffer {
		return 0
	}
	value := math.Ceil((distance - buffer) * amount)
	if math.IsNaN(value) || value <= 0 {
		return 0
	}
	if math.IsInf(value, 1) || value > math.MaxFloat32 {
		return math.MaxFloat32
	}
	return float32(value)
}

// clampToWorldBorder 把水平坐标夹取到当前边界内（边界未启用时原样返回）。
func (s *Server) clampToWorldBorder(x, z float64) (float64, float64) {
	centerX, centerZ, half := s.worldBorderSnapshot()
	return clampToWorldBorderBox(x, z, centerX, centerZ, half)
}

// clampToWorldBorderBox 把坐标夹取到以 (centerX, centerZ) 为中心、半边长
// 为 half 的正方形边界内。
func clampToWorldBorderBox(x, z, centerX, centerZ, half float64) (float64, float64) {
	if half <= 0 || !isFiniteFloat64(half) || !isFiniteFloat64(centerX) || !isFiniteFloat64(centerZ) {
		return x, z
	}
	if isFiniteFloat64(x) {
		x = math.Max(centerX-half, math.Min(centerX+half, x))
	}
	if isFiniteFloat64(z) {
		z = math.Max(centerZ-half, math.Min(centerZ+half, z))
	}
	return x, z
}

// clampPlayersToWorldBorder 把已加入且位于边界外的玩家夹回最近的边界点，
// 并同步客户端位置。仅在边界尺寸/中心变化后调用，避免每 tick 传送。
func (s *Server) clampPlayersToWorldBorder() {
	centerX, centerZ, half := s.worldBorderSnapshot()
	if half <= 0 {
		return
	}
	for _, player := range s.playerSnapshot() {
		if player == nil || !player.isJoined() || player.isDead() {
			continue
		}
		x, y, z, yaw, pitch := player.playerPosition()
		clampedX, clampedZ := clampToWorldBorderBox(x, z, centerX, centerZ, half)
		if clampedX == x && clampedZ == z {
			continue
		}
		player.syncWorldBorderClamp(clampedX, y, clampedZ, yaw, pitch)
	}
}

// syncWorldBorderClamp 把边界夹取后的位置同步给客户端与观察者。
func (s *session) syncWorldBorderClamp(x, y, z float64, yaw, pitch float32) {
	teleportID := s.teleportID.Add(1)
	s.setPlayerPosition(x, y, z, yaw, pitch)
	s.resetFallState()
	s.noteTeleport(teleportID)
	packet := protocol.EncodeSynchronizePlayerPosition(teleportID, x, y, z, 0, 0, 0, yaw, pitch)
	if err := s.writePacket(packet); err != nil {
		if s.conn != nil {
			_ = s.conn.Close()
		}
		return
	}
	s.server.broadcastPlayerMove(s)
}

// tickWorldBorderDamage 每秒对越过伤害缓冲区的玩家结算一次边界伤害。
func (s *session) tickWorldBorderDamage(server *Server, x, z float64) {
	if server.worldAge.Load()%20 != 0 {
		return
	}
	server.borderMu.RLock()
	centerX, centerZ, half := server.borderCenterX, server.borderCenterZ, server.borderHalfSize
	amount, buffer := server.borderDamageAmount, server.borderDamageBuffer
	server.borderMu.RUnlock()
	if half <= 0 || amount <= 0 {
		return
	}
	distance := math.Max(math.Abs(x-centerX)-half, math.Abs(z-centerZ)-half)
	damage := worldBorderDamageFor(distance, buffer, amount)
	if damage <= 0 {
		return
	}
	server.damagePlayerWithMessage(s, damage, "world border", 0, server.borderDamageTypeID, nil,
		"%s hit the world border")
}
