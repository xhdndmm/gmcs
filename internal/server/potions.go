//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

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

// throwPotion 从玩家手中投出喷溅/滞留药水。
func (s *Server) throwPotion(player *session, slot int, stack item.Stack, lingering bool) {
	typeID := s.splashPotionTypeID
	if lingering {
		typeID = s.lingeringPotionTypeID
	}
	if !s.arrowsEnabled || typeID == 0 {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	const speed = 0.5
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	if !s.spawnPotionProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
		dirX*speed, dirY*speed, dirZ*speed, stack.PotionID, stack.ItemID, player.entityID, lingering) {
		return
	}
	s.consumeItemAt(player, slot)
}

// spawnPotionProjectile 创建药水投射物并广播 Add Entity 与物品元数据。
func (s *Server) spawnPotionProjectile(dim world.Dimension, x, y, z, vx, vy, vz float64,
	potionID, itemID, ownerID int32, lingering bool) bool {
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
	s.arrows[a.ID] = a
	targets := s.markTrackedNearbyLocked(dim, a.X, a.Z, nil, a.ID)
	packets := append([][]byte{s.arrowAddEntityPacket(a)}, arrowMetadataPackets(a)...)
	s.entityMu.Unlock()
	for _, player := range targets {
		for _, packet := range packets {
			player.tryWrite(packet)
		}
	}
	return true
}

// consumeItemAt 消耗指定槽位的一个物品并同步客户端（创造模式不消耗）。
func (s *Server) consumeItemAt(player *session, slot int) {
	if player.gameModeID() == uint8(config.GameModeCreative) {
		return
	}
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		return
	}
	stack.Count--
	if stack.Count <= 0 {
		stack = item.Empty()
	}
	player.inventory.Set(slot, stack)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
}

// potionCloud 是一片滞留药水效果云（原版 AreaEffectCloud 的简化：
// 不发送客户端粒子实体，服务端每 20 tick 对范围内玩家结算一次）。
type potionCloud struct {
	dim       world.Dimension
	x, y, z   float64
	potionID  int32
	radius    float64
	remaining int
	nextTick  int
}

// addPotionCloud 在药水碎裂位置创建滞留效果云（30 秒）。
func (s *Server) addPotionCloud(shatter potionShatter) {
	s.entityMu.Lock()
	s.potionClouds = append(s.potionClouds, &potionCloud{
		dim: shatter.dim, x: shatter.x, y: shatter.y, z: shatter.z,
		potionID: shatter.potionID, radius: lingeringPotionRadius, remaining: 600, nextTick: 1,
	})
	s.entityMu.Unlock()
}

// tickPotionClouds 推进滞留药水云：每 20 tick 对范围内玩家与生物施加一次效果。
func (s *Server) tickPotionClouds(players []*session) {
	s.entityMu.Lock()
	if len(s.potionClouds) == 0 {
		s.entityMu.Unlock()
		return
	}
	active := s.potionClouds[:0]
	steps := make([]potionCloud, 0, len(active))
	for _, cloud := range s.potionClouds {
		cloud.remaining--
		cloud.nextTick--
		if cloud.remaining <= 0 {
			continue
		}
		if cloud.nextTick <= 0 {
			cloud.nextTick = 20
			steps = append(steps, *cloud)
		}
		active = append(active, cloud)
	}
	s.potionClouds = active
	s.entityMu.Unlock()
	for _, cloud := range steps {
		s.applyPotionAoe(cloud.dim, cloud.x, cloud.y, cloud.z,
			cloud.potionID, cloud.radius, players)
	}
}

// applySplashPotion 对半径内的玩家与生物施加喷溅药水效果。
func (s *Server) applySplashPotion(dim world.Dimension, x, y, z float64, potionID int32, players []*session) {
	s.applyPotionAoe(dim, x, y, z, potionID, splashPotionRadius, players)
}

// potionEffectsAt 返回按到爆点距离缩放持续时间后的效果副本（原版
// duration × (1 - distance/radius) 近似；距离越远持续时间越短）。
func potionEffectsAt(effects []registry.PotionEffect, distance, radius float64) []registry.PotionEffect {
	scaled := make([]registry.PotionEffect, 0, len(effects))
	for _, effect := range effects {
		duration := effect.Duration
		if duration > 1 {
			factor := 1 - distance/radius
			duration = int32(math.Max(1, math.Floor(float64(duration)*factor)))
		}
		scaled = append(scaled, registry.PotionEffect{ID: effect.ID, Duration: duration, Amplifier: effect.Amplifier})
	}
	return scaled
}

// applyPotionAoe 是喷溅/滞留药水共用的范围效果结算；距离越远持续时间越短
// （原版 duration × (1 - distance/radius) 近似）。玩家与生物都按同一条
// 距离缩放规则结算；生物效果包在 entityMu 解锁后广播。
func (s *Server) applyPotionAoe(dim world.Dimension, x, y, z float64, potionID int32, radius float64, players []*session) {
	if potionID <= 0 || radius <= 0 {
		return
	}
	// 水瓶没有状态效果，但喷溅水瓶会熄灭范围内实体的火。
	if potionID == registry.PotionWater+1 {
		s.extinguishPotionAoe(dim, x, y, z, radius, players)
		return
	}
	effects := registry.PotionEffectList(potionID - 1)
	if len(effects) == 0 {
		return
	}
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != dim || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		distance := math.Sqrt((px-x)*(px-x) + (py-y)*(py-y) + (pz-z)*(pz-z))
		if distance > radius {
			continue
		}
		for _, packet := range s.applyPotionEffects(player, potionEffectsAt(effects, distance, radius)) {
			player.tryWrite(packet)
		}
	}
	s.applyPotionMobAoe(dim, x, y, z, radius, effects, players)
}

// applyPotionMobAoe 对范围内生物（原版 ThrownPotion/AreaEffectCloud 选择
// LivingEntity）结算同一药水；此前 gmcs 只对玩家结算。调用方不得持有
// entityMu，效果包在锁外广播。
func (s *Server) applyPotionMobAoe(dim world.Dimension, x, y, z, radius float64,
	effects []registry.PotionEffect, players []*session) {
	if len(effects) == 0 {
		return
	}
	type mobPotionResult struct {
		x, z    float64
		packets [][]byte
	}
	results := make([]mobPotionResult, 0, 4)
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim {
			continue
		}
		distance := math.Sqrt((m.X-x)*(m.X-x) + (m.Y-y)*(m.Y-y) + (m.Z-z)*(m.Z-z))
		if distance > radius {
			continue
		}
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		s.applyPotionEffectsToMobLocked(m, potionEffectsAt(effects, distance, radius), &env)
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

// extinguishPotionAoe 处理喷溅水瓶：熄灭范围内玩家与生物的着火状态。
func (s *Server) extinguishPotionAoe(dim world.Dimension, x, y, z, radius float64, players []*session) {
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != dim || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if math.Sqrt((px-x)*(px-x)+(py-y)*(py-y)+(pz-z)*(pz-z)) <= radius {
			player.fireTicks.Store(0)
		}
	}
	var packets [][]byte
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m.Dim != dim || m.Dead || m.FireTicks <= 0 {
			continue
		}
		if math.Sqrt((m.X-x)*(m.X-x)+(m.Y-y)*(m.Y-y)+(m.Z-z)*(m.Z-z)) > radius {
			continue
		}
		m.FireTicks = 0
		if m.FireSynced {
			m.FireSynced = false
			var flags byte
			if m.Glowing {
				flags |= 0x40
			}
			packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, 0, flags))
		}
	}
	s.entityMu.Unlock()
	for _, packet := range packets {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	}
}

// registryPotionHarming 是喷溅伤害药水的 potion_contents 编码（1-based）。
const registryPotionHarming = registry.PotionHarming + 1

// splashPotionItemID 返回喷溅药水物品 ID（注册表缺失时为 0）。
func splashPotionItemID() int32 {
	id, _ := registry.ItemID("minecraft:splash_potion")
	return id
}

// throwEnderPearl 投掷末影珍珠；命中后由 tickArrows 结算传送。
func (s *Server) throwEnderPearl(player *session, slot int, stack item.Stack) {
	if !s.arrowsEnabled || s.enderPearlTypeID == 0 {
		return
	}
	if player.enderPearlCooldown.Load() > 0 {
		return
	}
	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	const speed = 0.5
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	itemID, _ := registry.ItemID("minecraft:ender_pearl")
	projectile := s.spawnProjectile(player.dimensionID(), x, y+player.eyeHeight()-0.1, z,
		dirX*speed, dirY*speed, dirZ*speed, 0, player.entityID, 0, false, 0,
		s.enderPearlTypeID, itemID, "")
	if projectile == nil {
		return
	}
	s.entityMu.Lock()
	projectile.EnderPearl = true
	projectile.NoDrop = true
	s.entityMu.Unlock()
	s.consumeItemAt(player, slot)
	// 原版 use_cooldown 组件在物品使用后应用 20 tick 冷却（创造模式同样生效）；
	// 客户端据此禁用快捷栏。
	player.enderPearlCooldown.Store(enderPearlCooldownTicks)
	player.tryWrite(protocol.EncodeSetCooldown("minecraft:ender_pearl", enderPearlCooldownTicks))
}
