//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// splashPotionRadius 是喷溅药水的效果半径（原版 4 格）。
const splashPotionRadius = 4.0

// lingeringPotionRadius 是滞留药水云的影响半径（原版 3 格）。
const lingeringPotionRadius = 3.0

// 滞留药水云参数对照 1.21.11 AreaEffectCloud / ThrownLingeringPotion：
// 命中后 waitTime=10 tick 才开始生效，duration=600 tick，半径每 tick 减少
// radius/duration = 0.005，低于 0.5 时消散。
const (
	lingeringPotionDurationTicks = 600
	lingeringPotionWaitTicks     = 10
	lingeringPotionRadiusPerTick = -0.005
	lingeringPotionMinRadius     = 0.5
	// 原版 AreaEffectCloud 每 5 tick 检查一次，同一实体有 20 tick 的
	// reapplicationDelay；gmcs 直接按 20 tick 结算一次（等效稳态节奏的近似）。
	lingeringPotionApplyTicks = 20
	// maxPotionClouds 限制全局滞留药水云数量，防止 O(N*M) tick 放大。
	maxPotionClouds = 128
)

// potionMinEffectDurationTicks 是非瞬间药水效果经距离缩放后仍会施加的最短
// 持续时间（对照 MobEffectInstance.isDurationGreaterThan(20) 的施加判定）。
const potionMinEffectDurationTicks = 20

// throwPotion 从玩家手中投出喷溅/滞留药水。
func (s *Server) throwPotion(player *session, slot int, stack item.Stack, lingering bool) {
	if s == nil || player == nil || !player.isJoined() || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	typeID := s.splashPotionTypeID
	if lingering {
		typeID = s.lingeringPotionTypeID
	}
	if !s.arrowsEnabled || typeID == 0 {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(float64(yaw)) || !finiteFloat(float64(pitch)) {
		return
	}
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	const speed = 0.5
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	if !s.consumeItemMatching(player, slot, stack.ItemID) {
		return
	}
	if !s.spawnPotionProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
		dirX*speed, dirY*speed, dirZ*speed, stack.PotionID, stack.ItemID, player.entityID, lingering) {
		if player.gameModeID() != uint8(config.GameModeCreative) {
			refund := stack
			refund.Count = 1
			s.givePlayerItem(player, refund)
		}
		return
	}
}

// spawnPotionProjectile 创建药水投射物并广播 Add Entity 与物品元数据。
func (s *Server) spawnPotionProjectile(dim world.Dimension, x, y, z, vx, vy, vz float64,
	potionID, itemID, ownerID int32, lingering bool) bool {
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(vx) || !finiteFloat(vy) || !finiteFloat(vz) {
		return false
	}
	typeID := s.splashPotionTypeID
	if lingering {
		typeID = s.lingeringPotionTypeID
	}
	if !s.arrowsEnabled || typeID == 0 {
		return false
	}
	a := &arrowEntity{
		ID:        s.entityIDs.Add(1),
		UUID:      newEntityUUID(),
		Dim:       dim,
		X:         x,
		Y:         y,
		Z:         z,
		VelX:      vx,
		VelY:      vy,
		VelZ:      vz,
		PotionID:  potionID,
		OwnerID:   ownerID,
		TypeID:    typeID,
		Splash:    true,
		Lingering: lingering,
		ItemID:    itemID,
	}
	s.entityMu.Lock()
	if s.arrows == nil {
		s.arrows = make(map[int32]*arrowEntity)
	}
	if len(s.arrows) >= maxArrows {
		s.entityMu.Unlock()
		return false
	}
	s.arrows[a.ID] = a
	targets := s.markTrackedNearbyLocked(dim, a.X, a.Z, nil, a.ID)
	packets := append([][]byte{s.arrowAddEntityPacket(a)}, s.arrowMetadataPackets(a)...)
	s.entityMu.Unlock()
	for _, player := range targets {
		for _, packet := range packets {
			player.tryWrite(packet)
		}
	}
	return true
}

// consumeItemMatching 原子校验并消耗指定槽位的 1 件预期物品（创造模式直接返回 true）。
func (s *Server) consumeItemMatching(player *session, slot int, expectedItemID int32) bool {
	if player == nil {
		return false
	}
	if player.gameModeID() == uint8(config.GameModeCreative) {
		return true
	}
	after, ok := player.inventory.ConsumeMatching(slot, expectedItemID, 1)
	if !ok {
		return false
	}
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), after.AppendSlot(nil)))
	return true
}

// consumeItemAt 消耗指定槽位的一个物品并同步客户端（创造模式不消耗）。
func (s *Server) consumeItemAt(player *session, slot int) {
	_ = s.consumeItemMatching(player, slot, 0)
}

// potionCloud 是一片滞留药水效果云（原版 AreaEffectCloud 的服务端简化：
// 不发送客户端粒子实体；wait/半径衰减/生命周期按原版参数，效果按
// 20 tick 的稳态重应用节奏结算）。
type potionCloud struct {
	dim      world.Dimension
	x, y, z  float64
	potionID int32
	radius   float64
	age      int
	wait     int
	duration int
}

// addPotionCloud 在药水碎裂位置创建滞留效果云。原版水瓶走
// AbstractThrownPotion 的灭火分支，不生成 AreaEffectCloud。
func (s *Server) addPotionCloud(shatter potionShatter) {
	if shatter.potionID <= 0 || shatter.potionID == registry.PotionWater+1 ||
		!finiteFloat(shatter.x) || !finiteFloat(shatter.y) || !finiteFloat(shatter.z) {
		return
	}
	s.entityMu.Lock()
	if len(s.potionClouds) >= maxPotionClouds {
		s.entityMu.Unlock()
		return
	}
	s.potionClouds = append(s.potionClouds, &potionCloud{
		dim: shatter.dim, x: shatter.x, y: shatter.y, z: shatter.z,
		potionID: shatter.potionID, radius: lingeringPotionRadius,
		wait: lingeringPotionWaitTicks, duration: lingeringPotionDurationTicks,
	})
	s.entityMu.Unlock()
}

// tickPotionClouds 推进滞留药水云：等待期不生效；等待结束后逐 tick 缩小
// 半径，并按 20 tick 的稳态节奏对范围内玩家与生物施加一次完整持续时间。
func (s *Server) tickPotionClouds(players []*session) {
	s.entityMu.Lock()
	if len(s.potionClouds) == 0 {
		s.entityMu.Unlock()
		return
	}
	active := s.potionClouds[:0]
	var stepsBuf [4]potionCloud
	steps := stepsBuf[:0]
	for _, cloud := range s.potionClouds {
		cloud.age++
		// 原版 serverTick：age - waitTime >= duration 时消散。
		if cloud.age-cloud.wait >= cloud.duration {
			continue
		}
		if cloud.age < cloud.wait {
			active = append(active, cloud)
			continue
		}
		cloud.radius += lingeringPotionRadiusPerTick
		if cloud.radius < lingeringPotionMinRadius {
			continue
		}
		if (cloud.age-cloud.wait)%lingeringPotionApplyTicks == 0 {
			steps = append(steps, *cloud)
		}
		active = append(active, cloud)
	}
	clear(s.potionClouds[len(active):])
	s.potionClouds = active
	s.entityMu.Unlock()
	for _, cloud := range steps {
		s.applyPotionCloudAoe(cloud.dim, cloud.x, cloud.y, cloud.z,
			cloud.potionID, cloud.radius, players)
	}
}

// applySplashPotion 对半径内的玩家与生物施加喷溅药水效果。
func (s *Server) applySplashPotion(dim world.Dimension, x, y, z float64, potionID int32, players []*session) {
	s.applyPotionAoeScaled(dim, x, y, z, potionID, splashPotionRadius, players)
}

// potionInstantEffect 报告效果是否为瞬间结算（原版 MobEffect.isInstantenous）：
// 瞬间效果不按距离缩短持续时间，也不会被最短持续时间阈值过滤。
func potionInstantEffect(id int32) bool {
	switch id {
	case registry.MobEffectInstantHealth, registry.MobEffectInstantDamage, registry.MobEffectSaturation:
		return true
	}
	return false
}

// potionDistanceSqToBox 返回点到轴对齐碰撞盒的最近距离平方。
func potionDistanceSqToBox(x, y, z float64, box world.Box) float64 {
	var dx, dy, dz float64
	if x < box.MinX {
		d := box.MinX - x
		dx = d * d
	} else if x > box.MaxX {
		d := x - box.MaxX
		dx = d * d
	}
	if y < box.MinY {
		d := box.MinY - y
		dy = d * d
	} else if y > box.MaxY {
		d := y - box.MaxY
		dy = d * d
	}
	if z < box.MinZ {
		d := box.MinZ - z
		dz = d * d
	} else if z > box.MaxZ {
		d := z - box.MaxZ
		dz = d * d
	}
	return dx + dy + dz
}

// potionEffectsAt 返回喷溅药水在爆点半径内的效果副本。
// 对照 1.21.6+（含 1.21.11）语义：喷溅药水在有效半径内统一施加完整效果强度，
// 不再按到爆点的距离衰减持续时间；超出半径则不施加任何效果。
func potionEffectsAt(effects []registry.PotionEffect, distanceSq, radius float64) []registry.PotionEffect {
	if len(effects) == 0 || !finiteFloat(radius) || radius <= 0 || !finiteFloat(distanceSq) || distanceSq < 0 || distanceSq > radius*radius {
		return nil
	}
	uniform := make([]registry.PotionEffect, len(effects))
	copy(uniform, effects)
	return uniform
}

// applyPotionAoe 是 arrows.go 滞留药水碎裂路径的兼容入口。原版滞留药水
// 命中时只生成 AreaEffectCloud，不立即结算效果；因此这里仅保留水瓶的灭火
// 近似（原版 AbstractThrownPotion 对水瓶单独处理），其余药水交给效果云。
func (s *Server) applyPotionAoe(dim world.Dimension, x, y, z float64, potionID int32, _ float64, players []*session) {
	if potionID == registry.PotionWater+1 {
		s.extinguishPotionAoe(dim, x, y, z, players)
	}
}

// applyPotionCloudAoe 结算一次滞留药水云：范围内实体获得完整持续时间，
// 不按距离缩放（原版 AreaEffectCloud 直接复制 MobEffectInstance）。
func (s *Server) applyPotionCloudAoe(dim world.Dimension, x, y, z float64, potionID int32, radius float64, players []*session) {
	if potionID <= 0 || !finiteFloat(radius) || radius <= 0 ||
		!finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return
	}
	if potionID == registry.PotionWater+1 {
		s.extinguishPotionAoe(dim, x, y, z, players)
		return
	}
	effects := registry.PotionEffectList(potionID - 1)
	if len(effects) == 0 {
		return
	}
	radiusSq := radius * radius
	if !finiteFloat(radiusSq) {
		return
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) {
			continue
		}
		if potionDistanceSqToBox(x, y, z, playerBox(px, py, pz)) > radiusSq {
			continue
		}
		for _, packet := range s.applyPotionEffects(player, effects) {
			player.tryWrite(packet)
		}
	}
	s.applyPotionMobAoeWithScale(dim, x, y, z, radius, effects, players, false)
}

// applyPotionAoeScaled 是喷溅药水的范围结算：距离越远持续时间越短，
// 生物效果包在 entityMu 解锁后广播。
func (s *Server) applyPotionAoeScaled(dim world.Dimension, x, y, z float64, potionID int32, radius float64, players []*session) {
	if potionID <= 0 || !finiteFloat(radius) || radius <= 0 ||
		!finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return
	}
	if potionID == registry.PotionWater+1 {
		s.extinguishPotionAoe(dim, x, y, z, players)
		return
	}
	effects := registry.PotionEffectList(potionID - 1)
	if len(effects) == 0 {
		return
	}
	radiusSq := radius * radius
	if !finiteFloat(radiusSq) {
		return
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) {
			continue
		}
		distanceSq := potionDistanceSqToBox(x, y, z, playerBox(px, py, pz))
		if !finiteFloat(distanceSq) || distanceSq > radiusSq {
			continue
		}
		scaled := potionEffectsAt(effects, distanceSq, radius)
		if len(scaled) == 0 {
			continue
		}
		for _, packet := range s.applyPotionEffects(player, scaled) {
			player.tryWrite(packet)
		}
	}
	s.applyPotionMobAoe(dim, x, y, z, radius, effects, players)
}

// applyPotionMobAoe 对范围内生物按距离缩放后结算（喷溅药水路径）。
func (s *Server) applyPotionMobAoe(dim world.Dimension, x, y, z, radius float64,
	effects []registry.PotionEffect, players []*session) {
	s.applyPotionMobAoeWithScale(dim, x, y, z, radius, effects, players, true)
}

// applyPotionMobAoeWithScale 对范围内生物（原版 ThrownPotion/AreaEffectCloud
// 选择 LivingEntity）结算同一药水；scale=false 时使用完整持续时间（效果云）。
// 调用方不得持有 entityMu，效果包在锁外广播。
func (s *Server) applyPotionMobAoeWithScale(dim world.Dimension, x, y, z, radius float64,
	effects []registry.PotionEffect, players []*session, scale bool) {
	if len(effects) == 0 || !finiteFloat(radius) || radius <= 0 ||
		!finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return
	}
	type mobPotionResult struct {
		x, z    float64
		packets [][]byte
	}
	var resultsBuf [4]mobPotionResult
	results := resultsBuf[:0]
	radiusSq := radius * radius
	if !finiteFloat(radiusSq) {
		return
	}
	s.entityMu.Lock()
	if len(s.mobs) == 0 {
		s.entityMu.Unlock()
		return
	}
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim {
			continue
		}
		if !finiteFloat(m.X) || !finiteFloat(m.Y) || !finiteFloat(m.Z) {
			continue
		}
		distanceSq := potionDistanceSqToBox(x, y, z, mobBox(m.X, m.Y, m.Z))
		if !finiteFloat(distanceSq) || distanceSq > radiusSq {
			continue
		}
		applied := effects
		if scale {
			applied = potionEffectsAt(effects, distanceSq, radius)
		}
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		s.applyPotionEffectsToMobLocked(m, applied, &env)
		if len(env.packets) > 0 {
			results = append(results, mobPotionResult{x: m.X, z: m.Z, packets: env.packets})
		}
	}
	s.entityMu.Unlock()
	for _, result := range results {
		for _, packet := range result.packets {
			s.broadcastToNearby(dim, packet, result.x, result.z, players)
		}
	}
}

// extinguishPotionAoe 处理水瓶：对照 1.21.11 AbstractThrownPotion 的水瓶
// 分支，范围内的水敏感生物受到 1 点间接魔法伤害，着火实体会被熄灭。
// 范围用 4 格球半径近似原版 inflate(4,2,4) 的 AABB 选取。
func (s *Server) extinguishPotionAoe(dim world.Dimension, x, y, z float64, players []*session) {
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return
	}
	const waterSplashRadiusSq = splashPotionRadius * splashPotionRadius
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) {
			continue
		}
		if potionDistanceSqToBox(x, y, z, playerBox(px, py, pz)) > waterSplashRadiusSq {
			continue
		}
		if player.fireTicks.Load() > 0 {
			player.fireTicks.Store(0)
		}
	}
	type mobWaterResult struct {
		x, z    float64
		packets [][]byte
	}
	var resultsBuf [4]mobWaterResult
	results := resultsBuf[:0]
	s.entityMu.Lock()
	if len(s.mobs) == 0 {
		s.entityMu.Unlock()
		return
	}
	for _, m := range s.mobs {
		if m == nil || m.Dim != dim || m.Dead {
			continue
		}
		if !finiteFloat(m.X) || !finiteFloat(m.Y) || !finiteFloat(m.Z) {
			continue
		}
		if potionDistanceSqToBox(x, y, z, mobBox(m.X, m.Y, m.Z)) > waterSplashRadiusSq {
			continue
		}
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		if mobSensitiveToWater(m.Kind) {
			s.damageMob(m, 1, s.magicDamageTypeID, &env)
		}
		if m.FireTicks > 0 {
			m.FireTicks = 0
			if m.FireSynced {
				m.FireSynced = false
				env.packets = append(env.packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)))
			}
		}
		if len(env.packets) > 0 {
			results = append(results, mobWaterResult{x: m.X, z: m.Z, packets: env.packets})
		}
	}
	s.entityMu.Unlock()
	for _, result := range results {
		for _, packet := range result.packets {
			s.broadcastToNearby(dim, packet, result.x, result.z, players)
		}
	}
}

// registryPotionHarming 是喷溅伤害药水的 potion_contents 编码（1-based）。
const registryPotionHarming = registry.PotionHarming + 1

var r1707SplashPotionItemID = sync.OnceValue(func() int32 {
	id, _ := registry.ItemID("minecraft:splash_potion")
	return id
})

var r1707EnderPearlItemID = sync.OnceValue(func() int32 {
	id, _ := registry.ItemID("minecraft:ender_pearl")
	return id
})

// splashPotionItemID 返回喷溅药水物品 ID（注册表缺失时为 0）。
func splashPotionItemID() int32 {
	return r1707SplashPotionItemID()
}

// throwEnderPearl 投掷末影珍珠；命中后由 tickArrows 结算传送。
func (s *Server) throwEnderPearl(player *session, slot int, stack item.Stack) {
	if s == nil || player == nil || !player.isJoined() || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if !s.arrowsEnabled || s.enderPearlTypeID == 0 {
		return
	}
	if !player.enderPearlCooldown.CompareAndSwap(0, enderPearlCooldownTicks) {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(float64(yaw)) || !finiteFloat(float64(pitch)) {
		player.enderPearlCooldown.Store(0)
		return
	}
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	const speed = 0.5
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	itemID := r1707EnderPearlItemID()
	if !s.consumeItemMatching(player, slot, itemID) {
		player.enderPearlCooldown.Store(0)
		return
	}
	projectile := s.spawnProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
		dirX*speed, dirY*speed, dirZ*speed, 0, player.entityID, 0, false, 0,
		s.enderPearlTypeID, itemID, "")
	if projectile == nil {
		player.enderPearlCooldown.Store(0)
		if player.gameModeID() != uint8(config.GameModeCreative) {
			refund := stack
			refund.Count = 1
			s.givePlayerItem(player, refund)
		}
		return
	}
	s.entityMu.Lock()
	projectile.EnderPearl = true
	projectile.NoDrop = true
	s.entityMu.Unlock()
	// 原版 use_cooldown 组件在物品使用后应用 20 tick 冷却（创造模式同样生效）；
	// 客户端据此禁用快捷栏。
	player.tryWrite(protocol.EncodeSetCooldown("minecraft:ender_pearl", enderPearlCooldownTicks))
}
