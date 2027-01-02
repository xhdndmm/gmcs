//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 紫颂果（minecraft:chorus_fruit）的随机传送。
//
// 原版 ChorusFruitItem.use 在吃完后调用 TeleportRandomlyConsumeEffect：
// 最多 16 次尝试，水平/垂直偏移各取两个 nextInt(16) 之差（范围 −15…15），
// 目标位置碰撞盒不能与方块碰撞；成功后传送到目标，并施加 1 秒物品冷却
// （物品定义 use_cooldown.seconds = 1.0）。本实现复用服务端的位置校验与
// 传送确认流程，传送后客户端由 Synchronize Player Position 校正。
const (
	// chorusFruitTeleportRange 是单轴最大偏移（原版 nextInt(16)-nextInt(16)）。
	chorusFruitTeleportRange = 16
	// chorusFruitTeleportAttempts 是原版 TeleportRandomlyConsumeEffect 的尝试次数。
	chorusFruitTeleportAttempts = 16
	// chorusFruitCooldownTicks 是 use_cooldown.seconds = 1.0 换算的 tick 数。
	chorusFruitCooldownTicks = 20
)

// teleportChorusFruit 尝试把玩家随机传送到 16 格内的安全位置。返回 false
// 表示 16 次尝试都失败（原版此时不传送，但物品仍会被消耗）。
func (s *Server) teleportChorusFruit(player *session) bool {
	if player == nil || player.isDead() || s == nil || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	w := player.playerWorld()
	if w == nil {
		return false
	}
	dim := player.dimensionID()
	x, y, z, yaw, pitch := player.playerPosition()
	if !finitePose(x, y, z, yaw, pitch) {
		return false
	}
	for attempt := 0; attempt < chorusFruitTeleportAttempts; attempt++ {
		dx := int(s.nextInt(chorusFruitTeleportRange)) - int(s.nextInt(chorusFruitTeleportRange))
		dy := int(s.nextInt(chorusFruitTeleportRange)) - int(s.nextInt(chorusFruitTeleportRange))
		dz := int(s.nextInt(chorusFruitTeleportRange)) - int(s.nextInt(chorusFruitTeleportRange))
		tx, ty, tz := x+float64(dx), y+float64(dy), z+float64(dz)
		if !finitePosition(tx, ty, tz) || !s.insideBorder(tx, tz) {
			continue
		}
		if _, ok := world.SectionIndex(int(math.Floor(ty))); !ok {
			continue
		}
		// 原版用 noCollision 校验玩家碰撞盒；positionClearHeight 检查同一
		// 站立碰撞盒（宽 0.6、高 1.8），并拒绝嵌在方块内的落点。
		if !positionClearHeight(w, tx, ty, tz, 1.8) {
			continue
		}
		if err := player.teleportTo(dim, tx, ty, tz, yaw, pitch); err != nil {
			return false
		}
		return true
	}
	return false
}
