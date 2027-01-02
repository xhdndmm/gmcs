//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 末影龙火球命中后留下的龙息区域云。
//
// 原版依据（1.21.11 反编译 den DragonFireball、cga AreaEffectCloud）：
//   - DragonFireball 命中不产生爆炸伤害/不破坏方块，只在命中点生成
//     AreaEffectCloud（半径 3.0、duration 600、waitTime 20、reapplicationDelay 20）；
//   - 云生成的 potion 为 HARMING，附加 InstantDamage duration=1 amplifier=1，
//     AreaEffectCloud 以 proximity factor 0.5 结算：每次 6 点伤害（0.5 * (6 << 1)）；
//   - 云在 waitTime 期间不结算伤害也不增长；等待结束后半径每 tick 增加
//     (7.0 - 3.0) / 600，600 tick 后达到 7.0；寿命为 waitTime + duration = 620；
//   - 云内玩家从 age=20 起每 20 tick 受到 6 点龙息伤害（magic 伤害类型）；
//   - 每片云以独立 minecraft:area_effect_cloud 实体下发客户端，携带半径与
//     DRAGON_BREATH 粒子元数据；云过期/被采集/龙死亡后由实体跟踪补发 Remove。
//
// 云的存活依附于末影龙状态（dragonEntity.BreathClouds），龙死亡时清空。

const (
	// 原版 DragonFireball / AreaEffectCloud 常量。
	dragonBreathCloudRadius        = 3.0
	dragonBreathCloudMaxRadius     = 7.0
	dragonBreathCloudDuration      = 600
	dragonBreathCloudWaitTicks     = 20
	dragonBreathCloudReapplyTicks  = 20
	dragonBreathCloudDamage        = 6.0
	dragonBreathCloudRadiusPerTick = (dragonBreathCloudMaxRadius - dragonBreathCloudRadius) / dragonBreathCloudDuration
	// maxDragonBreathClouds 限制单条末影龙同时存在的龙息云数量，防止无界增长。
	maxDragonBreathClouds = 64
)

// dragonBreathCloud 是一片龙息区域云；字段由 Server.entityMu 保护。
// ID/UUID 是下发给客户端的 minecraft:area_effect_cloud 实体标识；云仍由
// 本文件在服务端推进伤害/收缩，客户端实体只负责显示 DRAGON_BREATH 粒子。
type dragonBreathCloud struct {
	ID      int32
	UUID    [16]byte
	dim     world.Dimension
	x, y, z float64
	radius  float64
	// age/remaining 是云的已存活 tick 与剩余存活 tick（waitTime+duration）。
	age       int
	remaining int
	// ownerID 是造成该云的火球射手（末影龙实体 ID），作为伤害来源。
	ownerID int32
	// configured 区分新版显式参数云与旧构造/测试云；未配置时沿用火球云默认值。
	configured    bool
	maxRadius     float64
	radiusPerTick float64
	waitTicks     int
	reapplyTicks  int
	damage        float64
	potionScale   float64
	spawnParticle string
	// particleColor/particlePower/particleScale 是自定义 ParticleOptions 的附加负载：
	// entity_effect/tinted_leaves 使用 ARGB particleColor，dust 使用 RGB+scale，
	// dragon_breath/spell/instant_effect 使用 float32 power。
	particleColor int32
	particlePower float32
	particleScale float32
	// harmless 用于 /summon 生成的无龙息伤害区域云：只跳过龙息固定伤害，
	// 仍可携带自定义药水效果 effects。
	harmless bool
	// effects 是 /summon 区域云携带的药水效果（每 reapplyTicks 重应用）。
	effects []registry.PotionEffect
}

func (c *dragonBreathCloud) waitValue() int {
	if c.configured {
		return c.waitTicks
	}
	return dragonBreathCloudWaitTicks
}
func (c *dragonBreathCloud) reapplyValue() int {
	if c.configured && c.reapplyTicks > 0 {
		return c.reapplyTicks
	}
	return dragonBreathCloudReapplyTicks
}
func (c *dragonBreathCloud) maxRadiusValue() float64 {
	if c.configured {
		return c.maxRadius
	}
	return dragonBreathCloudMaxRadius
}
func (c *dragonBreathCloud) radiusPerTickValue() float64 {
	if c.configured {
		return c.radiusPerTick
	}
	return dragonBreathCloudRadiusPerTick
}
func (c *dragonBreathCloud) damageValue() float64 {
	if c.configured && c.damage > 0 {
		return c.damage
	}
	return dragonBreathCloudDamage
}

// dragonFireballTrack 是一枚仍在飞行的末影龙火球。箭矢从投射物表消失且
// 未达寿命上限时视为命中，并在它最后的位置生成龙息云；lastSeen 记录最后
// 一次在投射物表看到它的游戏刻，用于排除“空闲卸载清空投射物表”这类丢失。
type dragonFireballTrack struct {
	id       int32
	arrow    *arrowEntity
	lastSeen int64
}

// 龙息云的客户端 AreaEffectCloud 元数据字段。索引来自原版
// AreaEffectCloud.defineSynchedData：Entity 基类 0–7 之后只有三个字段，
// 8=DATA_RADIUS（EntityDataSerializers.FLOAT）、9=DATA_WAITING（BOOLEAN）、
// 10=DATA_PARTICLE（PARTICLE）；元数据数组长度 11，索引 11 越界会让客户端
// 解码元数据时断线。EntityDataSerializers.PARTICLE 在 1.21.11 注册顺序为 16
// （与项目已核对的 15=OPTIONAL_BLOCK_STATE、18=VILLAGER_DATA 相邻）。
// 粒子值使用 minecraft:particle_type 注册表中的 dragon_breath（静态 ID 8）。
const (
	dragonBreathCloudRadiusMetadataIndex   = 8
	dragonBreathCloudWaitingMetadataIndex  = 9
	dragonBreathCloudParticleMetadataIndex = 10
	dragonBreathCloudParticleMetadataType  = 16
	// dragonBreathCloudParticlePower 是 ParticleOptions 的 power 参数值：
	// 1.21.9+ 的 minecraft:dragon_breath 是 PowerParticleOption（原版
	// 默认 power 1.0），粒子注册表 ID 之后必须再跟一个 float32，缺字段会
	// 让客户端按错误的长度解码而断线。
	dragonBreathCloudParticlePower = 1.0
)

// dragonBreathCloudRadiusPacket 编码半径元数据；半径按 uint 语义钳到 0。
func dragonBreathCloudRadiusPacket(cloud *dragonBreathCloud) []byte {
	if cloud == nil || cloud.ID == 0 {
		return nil
	}
	radius := float32(cloud.radius)
	if !isFiniteFloat32(radius) || radius < 0 {
		radius = 0
	}
	return protocol.EncodeEntityMetadataFloat(cloud.ID, dragonBreathCloudRadiusMetadataIndex, radius)
}

// dragonBreathCloudWaitingPacket 编码 DATA_WAITING 元数据（索引 9，Boolean）。
// 原版 AreaEffectCloud.isWaiting() 在 age < waitTime 时为 true；客户端据此
// 显示等待阶段的粒子行为。这里由服务端在初始加入以及等待结束时同步。
func dragonBreathCloudWaitingPacket(cloud *dragonBreathCloud) []byte {
	if cloud == nil || cloud.ID == 0 {
		return nil
	}
	return protocol.EncodeEntityMetadataBool(cloud.ID, dragonBreathCloudWaitingMetadataIndex,
		cloud.age < cloud.waitValue())
}

var r1707DragonBreathParticleID = sync.OnceValues(func() (int32, bool) {
	return registry.StaticEntryID("minecraft:particle_type", "minecraft:dragon_breath")
})

var r1707AreaEffectCloudTypeID = sync.OnceValues(func() (int32, bool) {
	return registry.StaticEntryID("minecraft:entity_type", "minecraft:area_effect_cloud")
})

// dragonBreathCloudParticlePacket 编码 DRAGON_BREATH 粒子元数据。
// 原版 AreaEffectCloud 的 DATA_PARTICLE 类型是 ParticleOptions；
// minecraft:dragon_breath 使用 PowerParticleOption，负载是“粒子注册表 ID
// （VarInt）+ power（float32）”。这里用协议原语手工拼接，不改变
// internal/protocol 的公开编码器。
func dragonBreathCloudParticlePacket(cloud *dragonBreathCloud) []byte {
	if cloud == nil || cloud.ID == 0 {
		return nil
	}
	name := cloud.spawnParticle
	if name == "" {
		name = "minecraft:dragon_breath"
	}
	var particleID int32
	var ok bool
	if name == "minecraft:dragon_breath" {
		particleID, ok = r1707DragonBreathParticleID()
	} else {
		particleID, ok = registry.StaticEntryID("minecraft:particle_type", name)
	}
	if !ok {
		name = "minecraft:dragon_breath"
		particleID, ok = r1707DragonBreathParticleID()
		if !ok {
			return nil
		}
	}
	packet := make([]byte, 0, 24)
	packet = protocol.AppendVarInt(packet, int32(protocol.PlayPacketIDEntityMetadata))
	packet = protocol.AppendVarInt(packet, cloud.ID)
	packet = append(packet, dragonBreathCloudParticleMetadataIndex)
	packet = protocol.AppendVarInt(packet, dragonBreathCloudParticleMetadataType)
	packet = protocol.AppendVarInt(packet, particleID)
	switch name {
	case "minecraft:dragon_breath", "minecraft:spell", "minecraft:instant_effect":
		power := cloud.particlePower
		if power <= 0 {
			power = dragonBreathCloudParticlePower
		}
		packet = protocol.AppendFloat32(packet, power)
	case "minecraft:entity_effect", "minecraft:tinted_leaves":
		color := cloud.particleColor
		if color == 0 {
			color = -1 // 0xFFFFFFFF
		}
		packet = protocol.AppendInt32(packet, color)
	case "minecraft:dust":
		color := cloud.particleColor
		if color == 0 {
			color = 0xFF0000
		}
		scale := cloud.particleScale
		if scale <= 0 {
			scale = 1.0
		}
		packet = protocol.AppendInt32(packet, color&0xFFFFFF)
		packet = protocol.AppendFloat32(packet, scale)
	}
	return append(packet, 0xFF)
}

// dragonBreathCloudAddPackets 返回客户端 AreaEffectCloud 的 Add Entity 与初始
// 元数据包；注册表缺少实体类型时返回 nil，缺粒子时仍下发半径元数据（云仍
// 保留服务端伤害逻辑）。元数据包含半径 8、粒子 10，最多 3 个包，正好填满
// 实体的跟踪加入批次。
func dragonBreathCloudAddPackets(cloud *dragonBreathCloud) [][]byte {
	if cloud == nil || cloud.ID == 0 {
		return nil
	}
	typeID, ok := r1707AreaEffectCloudTypeID()
	if !ok {
		return nil
	}
	packets := make([][]byte, 1, 4)
	packets[0] = protocol.EncodeAddEntity(
		cloud.ID, cloud.UUID, typeID, cloud.x, cloud.y, cloud.z, 0, 0, 0, 0, 0)
	if packet := dragonBreathCloudRadiusPacket(cloud); packet != nil {
		packets = append(packets, packet)
	}
	if packet := dragonBreathCloudWaitingPacket(cloud); packet != nil {
		packets = append(packets, packet)
	}
	if packet := dragonBreathCloudParticlePacket(cloud); packet != nil {
		packets = append(packets, packet)
	}
	return packets
}

var dragonBreathInstantDamageEffects = []registry.PotionEffect{{
	ID: registry.MobEffectInstantDamage, Duration: 1, Amplifier: 0,
}}

func advanceDragonBreathClouds(clouds []*dragonBreathCloud, steps, waitEnds *[]dragonBreathCloud) []*dragonBreathCloud {
	active := clouds[:0]
	for _, cloud := range clouds {
		cloud.age++
		cloud.remaining--
		if cloud.remaining <= 0 {
			continue
		}
		active = append(active, cloud)
		wait := cloud.waitValue()
		if cloud.age == wait && wait > 0 {
			*waitEnds = append(*waitEnds, *cloud)
		}
		if cloud.age < wait {
			continue
		}
		cloud.radius += cloud.radiusPerTickValue()
		if maxRadius := cloud.maxRadiusValue(); maxRadius > 0 && cloud.radius > maxRadius {
			cloud.radius = maxRadius
		}
		if cloud.radius < 0 {
			cloud.radius = 0
		}
		if (cloud.age-wait)%cloud.reapplyValue() == 0 {
			*steps = append(*steps, *cloud)
		}
	}
	return active
}

func (s *Server) broadcastDragonBreathWaitEnds(waitEnds []dragonBreathCloud, players []*session) {
	for i := range waitEnds {
		if packet := dragonBreathCloudWaitingPacket(&waitEnds[i]); packet != nil {
			s.broadcastToNearby(waitEnds[i].dim, packet, waitEnds[i].x, waitEnds[i].z, players)
		}
	}
}

// tickDragonBreath 推进末影龙的龙息云：先收缩/结算已有云，再把本 tick 命中
// 的火球转成新的云（未能确认命中的火球只丢弃跟踪）。由 tick() 在 tickArrows
// 之后调用。
func (s *Server) tickDragonBreath(players []*session) {
	s.entityMu.Lock()
	dragon := s.dragon
	if dragon == nil && len(s.areaEffectClouds) == 0 {
		s.entityMu.Unlock()
		return
	}
	var stepsBuf [4]dragonBreathCloud
	var waitEndsBuf [4]dragonBreathCloud
	steps := stepsBuf[:0]
	waitEnds := waitEndsBuf[:0]
	if len(s.areaEffectClouds) > 0 {
		s.areaEffectClouds = advanceDragonBreathClouds(s.areaEffectClouds, &steps, &waitEnds)
	}
	if dragon == nil {
		s.entityMu.Unlock()
		s.broadcastDragonBreathWaitEnds(waitEnds, players)
		for i := range steps {
			s.applyDragonBreathCloud(steps[i], players)
			if packet := dragonBreathCloudRadiusPacket(&steps[i]); packet != nil {
				s.broadcastToNearby(steps[i].dim, packet, steps[i].x, steps[i].z, players)
			}
		}
		return
	}
	if dragon.Dead {
		// 龙死亡后不再推进龙息云，也不应继续保留客户端 AreaEffectCloud；清空
		// 后由 tickEntityTracking 给观察者补发 Remove Entities。独立 /summon
		// 区域云仍在 steps/advanceDragonBreathClouds 中按自身寿命推进。
		dragon.Fireballs = nil
		dragon.BreathClouds = nil
		s.entityMu.Unlock()
		s.broadcastDragonBreathWaitEnds(waitEnds, players)
		for i := range steps {
			s.applyDragonBreathCloud(steps[i], players)
			if packet := dragonBreathCloudRadiusPacket(&steps[i]); packet != nil {
				s.broadcastToNearby(steps[i].dim, packet, steps[i].x, steps[i].z, players)
			}
		}
		return
	}
	if len(dragon.Fireballs) == 0 && len(dragon.BreathClouds) == 0 && len(steps) == 0 && len(waitEnds) == 0 {
		s.entityMu.Unlock()
		return
	}
	// 1. 推进已有龙息云：waitTime 内只等待；之后半径按原版 (7-3)/600 扩张，
	// 从 age=20 起每 reapplyDelay=20 tick 结算一次伤害。本 tick 新建的云
	// 从下一 tick 开始计时，避免刚命中就掉血。
	if len(dragon.BreathClouds) > 0 {
		dragon.BreathClouds = advanceDragonBreathClouds(dragon.BreathClouds, &steps, &waitEnds)
	}

	// 2. 结算龙火球：箭矢已从投射物表移除、上一 tick 仍在飞、且未达寿命上限
	// 才视为命中；寿命到期中途消散与投射物表被清空都不生成云。
	var newCloudsBuf [4]*dragonBreathCloud
	newClouds := newCloudsBuf[:0]
	if len(dragon.Fireballs) > 0 {
		now := s.gameTicks.Load()
		activeFireballs := dragon.Fireballs[:0]
		for _, track := range dragon.Fireballs {
			if _, flying := s.arrows[track.id]; flying {
				track.lastSeen = now
				activeFireballs = append(activeFireballs, track)
				continue
			}
			if now-track.lastSeen > 1 || track.arrow.AgeTicks > arrowLifetimeTicks {
				continue
			}
			// 箭矢对象在从投射物表移除后仍保留命中位置（tickArrows 命中时已把
			// 坐标裁剪到碰撞点）。
			newClouds = append(newClouds, &dragonBreathCloud{
				ID: s.entityIDs.Add(1), UUID: newEntityUUID(),
				dim: track.arrow.Dim, x: track.arrow.X, y: track.arrow.Y, z: track.arrow.Z,
				radius:        dragonBreathCloudRadius,
				remaining:     dragonBreathCloudWaitTicks + dragonBreathCloudDuration,
				ownerID:       dragon.ID,
				configured:    true,
				maxRadius:     dragonBreathCloudMaxRadius,
				radiusPerTick: dragonBreathCloudRadiusPerTick,
				waitTicks:     dragonBreathCloudWaitTicks,
				reapplyTicks:  dragonBreathCloudReapplyTicks,
				damage:        dragonBreathCloudDamage,
				spawnParticle: "minecraft:dragon_breath",
			})
		}
		dragon.Fireballs = activeFireballs
	}
	for _, cloud := range newClouds {
		if len(dragon.BreathClouds) >= maxDragonBreathClouds {
			break
		}
		dragon.BreathClouds = append(dragon.BreathClouds, cloud)
	}
	s.entityMu.Unlock()
	s.broadcastDragonBreathWaitEnds(waitEnds, players)
	for i := range steps {
		s.applyDragonBreathCloud(steps[i], players)
		// 半径每 20 tick 同步一次，客户端 AreaEffectCloud 的粒子范围随
		// 服务端扩张；新建云的初始半径由实体跟踪的 Add 元数据下发。
		if packet := dragonBreathCloudRadiusPacket(&steps[i]); packet != nil {
			s.broadcastToNearby(steps[i].dim, packet, steps[i].x, steps[i].z, players)
		}
	}
}

// applyDragonBreathCloud 对云内玩家结算一次龙息伤害。范围取“以云心为球心、
// 当前半径为半径”的球体（原版用方形碰撞盒，属近似），并随半径扩张而增大。
func (s *Server) applyDragonBreathCloud(cloud dragonBreathCloud, players []*session) {
	if !isFiniteFloat64(cloud.radius) || cloud.radius <= 0 ||
		!isFiniteFloat64(cloud.x) || !isFiniteFloat64(cloud.y) || !isFiniteFloat64(cloud.z) {
		return
	}
	radiusSq := cloud.radius * cloud.radius
	if !cloud.harmless {
		damage := cloud.damageValue()
		if !isFiniteFloat64(damage) || damage < 0 {
			damage = dragonBreathCloudDamage
		}
		position := [3]float64{cloud.x, cloud.y, cloud.z}
		for _, player := range players {
			if player == nil || !player.isJoined() || player.dimensionID() != cloud.dim || player.isDead() {
				continue
			}
			px, py, pz, _, _ := player.playerPosition()
			dx, dy, dz := px-cloud.x, py-cloud.y, pz-cloud.z
			sqr := dx*dx + dy*dy + dz*dz
			if !isFiniteFloat64(sqr) || sqr > radiusSq {
				continue
			}
			s.damagePlayer(player, float32(damage), "dragon breath", cloud.ownerID, s.magicDamageTypeID, &position)
		}
		// AreaEffectCloud 的 HARMING 药水内容同样作用于非玩家实体：每 20 tick
		// 对云内 LivingEntity 施加 Instant Damage（6 点；亡灵按原版反转规则治疗）。
		var envsBuf [4]mobEnvironment
		envs := envsBuf[:0]
		s.entityMu.Lock()
		for _, m := range s.mobs {
			if m == nil || m.Dead || m.Dim != cloud.dim {
				continue
			}
			dx, dy, dz := m.X-cloud.x, m.Y+mobEyeHeight/2-cloud.y, m.Z-cloud.z
			sqr := dx*dx + dy*dy + dz*dz
			if !isFiniteFloat64(sqr) || sqr > radiusSq {
				continue
			}
			env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
			s.applyPotionEffectsToMobLocked(m, dragonBreathInstantDamageEffects, &env)
			if len(env.packets) > 0 || env.drop {
				envs = append(envs, env)
			}
		}
		s.entityMu.Unlock()
		for _, env := range envs {
			for _, packet := range env.packets {
				s.broadcastToNearby(env.dim, packet, env.x, env.z, players)
			}
			if env.drop {
				s.dropMobLoot(env.kind, env.dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
			}
		}
	}
	if len(cloud.effects) > 0 {
		for _, player := range players {
			if player == nil || !player.isJoined() || player.dimensionID() != cloud.dim || player.isDead() ||
				player.gameModeID() == uint8(config.GameModeSpectator) {
				continue
			}
			px, py, pz, _, _ := player.playerPosition()
			dx, dy, dz := px-cloud.x, py-cloud.y, pz-cloud.z
			sqr := dx*dx + dy*dy + dz*dz
			if !isFiniteFloat64(sqr) || sqr > radiusSq {
				continue
			}
			for _, packet := range s.applyPotionEffects(player, cloud.effects) {
				player.tryWrite(packet)
			}
		}
		s.applyPotionMobAoeWithScale(cloud.dim, cloud.x, cloud.y, cloud.z, cloud.radius, cloud.effects, players, false)
	}
}

// dragonBreathBottleShrink 是每次用玻璃瓶收集龙息时云半径的缩减量。
// 原版 AreaEffectCloud 被玻璃瓶采集时半径减 1；半径降到 0 以下时移除。
const dragonBreathBottleShrink = 1.0

// collectDragonBreath 尝试用玻璃瓶收集玩家所在位置的区域云（龙息云或
// /summon 生成的独立 area_effect_cloud），返回是否成功。成功时调用方负责把
// 玻璃瓶替换为龙之吐息。云半径每次减少 1，缩到 <= 0 时从世界的云列表移除
// （原版 AreaEffectCloud 的玻璃瓶采集行为；任意存活区域云都可采集）。
func (s *Server) collectDragonBreath(player *session) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	x, y, z, _, _ := player.playerPosition()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return false
	}
	dim := player.dimensionID()
	s.entityMu.Lock()
	collected := false
	var updatesBuf [1]dragonBreathCloud
	updates := updatesBuf[:0]
	if dragon := s.dragon; dragon != nil && !dragon.Dead {
		active := dragon.BreathClouds[:0]
		for _, cloud := range dragon.BreathClouds {
			if cloud == nil {
				continue
			}
			if collected || cloud.dim != dim || !isFiniteFloat64(cloud.radius) || cloud.radius <= 0 {
				active = append(active, cloud)
				continue
			}
			dx, dy, dz := x-cloud.x, y-cloud.y, z-cloud.z
			sqr := dx*dx + dy*dy + dz*dz
			if !isFiniteFloat64(sqr) || sqr > cloud.radius*cloud.radius {
				active = append(active, cloud)
				continue
			}
			collected = true
			cloud.radius -= dragonBreathBottleShrink
			if cloud.radius > 0 {
				active = append(active, cloud)
				updates = append(updates, *cloud)
			}
		}
		dragon.BreathClouds = active
	}
	if !collected && len(s.areaEffectClouds) > 0 {
		active := s.areaEffectClouds[:0]
		for _, cloud := range s.areaEffectClouds {
			if cloud == nil {
				continue
			}
			if collected || cloud.dim != dim || !isFiniteFloat64(cloud.radius) || cloud.radius <= 0 {
				active = append(active, cloud)
				continue
			}
			dx, dy, dz := x-cloud.x, y-cloud.y, z-cloud.z
			sqr := dx*dx + dy*dy + dz*dz
			if !isFiniteFloat64(sqr) || sqr > cloud.radius*cloud.radius {
				active = append(active, cloud)
				continue
			}
			collected = true
			cloud.radius -= dragonBreathBottleShrink
			if cloud.radius > 0 {
				active = append(active, cloud)
				updates = append(updates, *cloud)
			}
		}
		s.areaEffectClouds = active
	}
	s.entityMu.Unlock()
	if len(updates) > 0 {
		players := s.playerSnapshot()
		for i := range updates {
			if packet := dragonBreathCloudRadiusPacket(&updates[i]); packet != nil {
				s.broadcastToNearby(updates[i].dim, packet, updates[i].x, updates[i].z, players)
			}
		}
	}
	return collected
}
