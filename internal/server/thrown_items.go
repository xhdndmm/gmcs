//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// thrownItemSpeed 是雪球/鸡蛋的初速度（格/tick）。原版 ThrownItemProjectile
// 用 1.5 的 shoot power 并靠拖拽衰减；gmcs 的其他投掷物统一用每 tick 速度，
// 取 0.75 让轨迹与末影珍珠（0.5）保持相近手感。
const thrownItemSpeed = 0.75

// throwThrownItem 投掷雪球或鸡蛋：沿视线方向生成投射物并消耗一个物品。
// 命中结算见 tickArrows（鸡蛋孵化在 hatchEgg）。
func (s *Server) throwThrownItem(player *session, slot int, stack item.Stack, egg bool) {
	if !s.arrowsEnabled {
		return
	}
	typeID := s.snowballTypeID
	itemName := "minecraft:snowball"
	damageName := "a snowball"
	if egg {
		typeID = s.eggTypeID
		itemName = "minecraft:egg"
		damageName = "an egg"
	}
	if typeID == 0 {
		return
	}
	itemID, err := registry.ItemID(itemName)
	if err != nil {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	projectile := s.spawnProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
		dirX*thrownItemSpeed, dirY*thrownItemSpeed, dirZ*thrownItemSpeed,
		0, player.entityID, 0, false, 0, typeID, itemID, damageName)
	if projectile == nil {
		return
	}
	s.entityMu.Lock()
	projectile.NoDrop = true
	projectile.Snowball = !egg
	projectile.Egg = egg
	s.entityMu.Unlock()
	s.consumeItemAt(player, slot)
}

// hatchEgg 结算一次鸡蛋命中：原版 ThrownEgg 有 1/8 概率生成 1 只幼年鸡，
// 其中 1/32 概率一次生成 4 只。随机流使用服务器确定性随机源。
func (s *Server) hatchEgg(dim world.Dimension, x, y, z float64) {
	if !s.mobsEnabled || s.nextRandom()%8 != 0 {
		return
	}
	count := 1
	if s.nextRandom()%32 == 0 {
		count = 4
	}
	for i := 0; i < count; i++ {
		s.addBabyMob(dim, mobChicken, x, y, z)
	}
}
