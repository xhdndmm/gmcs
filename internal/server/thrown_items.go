//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// thrownItemSpeed 是雪球/鸡蛋的初速度（格/tick）。原版 ThrownItemProjectile
// 用 1.5 的 shoot power 并靠拖拽衰减；gmcs 的其他投掷物统一用每 tick 速度，
// 取 0.75 让轨迹与末影珍珠（0.5）保持相近手感。
const (
	thrownItemSpeed            = 0.75
	maxActiveThrownProjectiles = 256
)

func r1308ThrowDirection(yaw, pitch float32) (float64, float64, float64) {
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	return -math.Cos(pitchRad) * math.Sin(yawRad), -math.Sin(pitchRad), math.Cos(pitchRad) * math.Cos(yawRad)
}

func (s *Server) atThrownProjectileCap() bool {
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	return len(s.arrows) >= maxActiveThrownProjectiles
}

var (
	r1906SnowballItemID = sync.OnceValues(func() (int32, error) {
		return registry.ItemID("minecraft:snowball")
	})
	r1906EggItemID = sync.OnceValues(func() (int32, error) {
		return registry.ItemID("minecraft:egg")
	})
	r1906ExperienceBottleItemID = sync.OnceValues(func() (int32, error) {
		return registry.ItemID("minecraft:experience_bottle")
	})
)

// throwThrownItem 投掷雪球或鸡蛋：沿视线方向生成投射物并消耗一个物品。
// 命中结算见 tickArrows（鸡蛋孵化在 hatchEgg）。
func (s *Server) throwThrownItem(player *session, slot int, stack item.Stack, egg bool) {
	if s == nil || player == nil || !s.arrowsEnabled || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if slot < 0 || slot > item.SlotOffhand {
		return
	}
	if s.atThrownProjectileCap() {
		return
	}
	typeID := s.snowballTypeID
	damageName := "a snowball"
	var (
		itemID int32
		err    error
	)
	if egg {
		typeID = s.eggTypeID
		damageName = "an egg"
		itemID, err = r1906EggItemID()
	} else {
		itemID, err = r1906SnowballItemID()
	}
	if typeID == 0 || err != nil {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	if !finitePose(x, y, z, yaw, pitch) {
		return
	}
	dirX, dirY, dirZ := r1308ThrowDirection(yaw, pitch)
	spawnY := y + player.eyeHeight() - 0.1
	vx, vy, vz := dirX*thrownItemSpeed, dirY*thrownItemSpeed, dirZ*thrownItemSpeed
	if !finitePosition(x, spawnY, z) || !finitePosition(vx, vy, vz) {
		return
	}
	if !s.consumeItemMatching(player, slot, itemID) {
		return
	}
	projectile := s.spawnProjectile(player.dimensionID(), x, spawnY, z,
		vx, vy, vz,
		0, player.entityID, 0, false, 0, typeID, itemID, damageName)
	if projectile == nil {
		return
	}
	s.entityMu.Lock()
	projectile.NoDrop = true
	projectile.Snowball = !egg
	projectile.Egg = egg
	s.entityMu.Unlock()
}

// hatchEgg 结算一次鸡蛋命中：原版 ThrownEgg 有 1/8 概率生成 1 只幼年鸡，
// 其中 1/32 概率一次生成 4 只。随机流使用服务器确定性随机源。
func (s *Server) hatchEgg(dim world.Dimension, x, y, z float64) {
	if s == nil || !s.mobsEnabled || !finitePosition(x, y, z) {
		return
	}
	if _, ok := world.SectionIndex(int(math.Floor(y))); !ok {
		return
	}
	if s.nextRandom()%8 != 0 {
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

// throwExperienceBottle 投掷附魔之瓶：沿视线生成 experience_bottle 投射物，
// 命中方块/实体后碎裂并产生 3–11 点经验（原版 ThrownExperienceBottle 的
// 3 + nextInt(9)），不留下可拾取物品。由使用物品路径调用。
func (s *Server) throwExperienceBottle(player *session, slot int) {
	if s == nil || player == nil || !s.arrowsEnabled || s.experienceBottleTypeID == 0 ||
		player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if slot < 0 || slot > item.SlotOffhand {
		return
	}
	if s.atThrownProjectileCap() {
		return
	}
	itemID, err := r1906ExperienceBottleItemID()
	if err != nil {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	if !finitePose(x, y, z, yaw, pitch) {
		return
	}
	dirX, dirY, dirZ := r1308ThrowDirection(yaw, pitch)
	spawnY := y + player.eyeHeight() - 0.1
	vx, vy, vz := dirX*thrownItemSpeed, dirY*thrownItemSpeed, dirZ*thrownItemSpeed
	if !finitePosition(x, spawnY, z) || !finitePosition(vx, vy, vz) {
		return
	}
	if !s.consumeItemMatching(player, slot, itemID) {
		return
	}
	projectile := s.spawnProjectile(player.dimensionID(), x, spawnY, z,
		vx, vy, vz,
		0, player.entityID, 0, false, 0, s.experienceBottleTypeID, itemID, "an experience bottle")
	if projectile == nil {
		return
	}
	s.entityMu.Lock()
	projectile.NoDrop = true
	projectile.ExperienceBottle = true
	s.entityMu.Unlock()
}

// breakExperienceBottle 结算附魔之瓶碎裂：在原位生成 3–11 点经验球。
func (s *Server) breakExperienceBottle(bottle experienceBottleBreak) {
	if s == nil || !finitePosition(bottle.x, bottle.y, bottle.z) {
		return
	}
	// F45：碎裂音效与绿色黏液粒子（只新增广播）。
	s.playExperienceBottleBreakSoundF45(bottle)
	s.playExperienceBottleBreakParticlesF45(bottle)
	s.spawnXPOrbs(bottle.dim, bottle.x, bottle.y+0.5, bottle.z, 3+int32(s.nextInt(9)))
}
