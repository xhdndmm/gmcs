//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 末影龙火球命中后留下的龙息区域云。
//
// 原版 DragonFireball 命中后生成一片 AreaEffectCloud（粒子 DRAGON_BREATH），
// 云内生物持续受到龙息伤害，并可用玻璃瓶收集龙之吐息。本实现是服务端伤害
// 加客户端 AreaEffectCloud 显示的可玩近似：
//   - 火球命中（箭矢从 s.arrows 移除且未达寿命上限）时在命中点生成云；
//   - 每 dragonBreathInterval（20）tick 对云内玩家结算一次龙息伤害，数值复用
//     栖息阶段龙息的 dragonBreathDamage（2 点），伤害类型沿用 magic；
//     该数值按项目内既有龙息实现取齐，未与 jar 逐行校验；
//   - 半径按 dragonBreathCloudShrinkPerTick 每 tick 线性收缩，
//     dragonBreathCloudDuration（600 tick = 30 秒）后移除；
//   - 每片云额外以独立的 minecraft:area_effect_cloud 实体下发给客户端，
//     携带半径与 DRAGON_BREATH 粒子元数据；云过期/被采集/龙死亡后由实体
//     跟踪补发 Remove Entities。客户端实体只负责显示，伤害仍由本文件结算。
//     半径每 20 tick 同步一次（新观察者的初始半径由 Add 元数据下发）。
//
// 云的存活依附于末影龙状态（dragonEntity.BreathClouds），龙死亡时清空。

const (
	// dragonBreathCloudRadius/Duration 是原版龙火球效果云的初始半径与持续
	// tick 数（资料值，未逐行比对 jar）。
	dragonBreathCloudRadius   = 3.0
	dragonBreathCloudDuration = 600
	// dragonBreathCloudShrinkPerTick 是半径的线性收缩量：600 tick 收缩到 0。
	dragonBreathCloudShrinkPerTick = -dragonBreathCloudRadius / dragonBreathCloudDuration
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
	// remaining 是剩余存活 tick，nextTick 是距下一次伤害结算的 tick。
	remaining int
	nextTick  int
	// ownerID 是造成该云的火球射手（末影龙实体 ID），作为伤害来源。
	ownerID int32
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
	if radius < 0 {
		radius = 0
	}
	return protocol.EncodeEntityMetadataFloat(cloud.ID, dragonBreathCloudRadiusMetadataIndex, radius)
}

// dragonBreathCloudParticlePacket 编码 DRAGON_BREATH 粒子元数据。
// 原版 AreaEffectCloud 的 DATA_PARTICLE 类型是 ParticleOptions；
// minecraft:dragon_breath 使用 PowerParticleOption，负载是“粒子注册表 ID
// （VarInt）+ power（float32）”。这里用协议原语手工拼接，不改变
// internal/protocol 的公开编码器。
func dragonBreathCloudParticlePacket(cloud *dragonBreathCloud) []byte {
	if cloud == nil || cloud.ID == 0 {
		return nil
	}
	particleID, ok := registry.StaticEntryID("minecraft:particle_type", "minecraft:dragon_breath")
	if !ok {
		return nil
	}
	packet := protocol.AppendVarInt(nil, int32(protocol.PlayPacketIDEntityMetadata))
	packet = protocol.AppendVarInt(packet, cloud.ID)
	packet = append(packet, dragonBreathCloudParticleMetadataIndex)
	packet = protocol.AppendVarInt(packet, dragonBreathCloudParticleMetadataType)
	packet = protocol.AppendVarInt(packet, particleID)
	packet = protocol.AppendFloat32(packet, dragonBreathCloudParticlePower)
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
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:area_effect_cloud")
	if !ok {
		return nil
	}
	packets := [][]byte{protocol.EncodeAddEntity(
		cloud.ID, cloud.UUID, typeID, cloud.x, cloud.y, cloud.z, 0, 0, 0, 0, 0)}
	if packet := dragonBreathCloudRadiusPacket(cloud); packet != nil {
		packets = append(packets, packet)
	}
	if packet := dragonBreathCloudParticlePacket(cloud); packet != nil {
		packets = append(packets, packet)
	}
	return packets
}

// tickDragonBreath 推进末影龙的龙息云：先收缩/结算已有云，再把本 tick 命中
// 的火球转成新的云（未能确认命中的火球只丢弃跟踪）。由 tick() 在 tickArrows
// 之后调用。
func (s *Server) tickDragonBreath(players []*session) {
	s.entityMu.Lock()
	dragon := s.dragon
	if dragon == nil {
		s.entityMu.Unlock()
		return
	}
	if dragon.Dead {
		// 龙死亡后不再推进云，也不应继续保留客户端 AreaEffectCloud；清空
		// 后由 tickEntityTracking 给观察者补发 Remove Entities。
		dragon.Fireballs = nil
		dragon.BreathClouds = nil
		s.entityMu.Unlock()
		return
	}
	if len(dragon.Fireballs) == 0 && len(dragon.BreathClouds) == 0 {
		s.entityMu.Unlock()
		return
	}
	// 1. 收缩并结算已有云；本 tick 新建的云从下一 tick 开始计时，避免刚命中就
	// 掉一次血。
	activeClouds := dragon.BreathClouds[:0]
	steps := make([]dragonBreathCloud, 0, len(dragon.BreathClouds))
	for _, cloud := range dragon.BreathClouds {
		cloud.remaining--
		cloud.radius += dragonBreathCloudShrinkPerTick
		if cloud.remaining <= 0 {
			continue
		}
		cloud.nextTick--
		if cloud.nextTick <= 0 {
			cloud.nextTick = dragonBreathInterval
			steps = append(steps, *cloud)
		}
		activeClouds = append(activeClouds, cloud)
	}
	dragon.BreathClouds = activeClouds

	// 2. 结算龙火球：箭矢已从投射物表移除、上一 tick 仍在飞、且未达寿命上限
	// 才视为命中；寿命到期中途消散与投射物表被清空都不生成云。
	now := s.gameTicks.Load()
	activeFireballs := dragon.Fireballs[:0]
	var newClouds []*dragonBreathCloud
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
			radius:    dragonBreathCloudRadius,
			remaining: dragonBreathCloudDuration,
			nextTick:  dragonBreathInterval,
			ownerID:   dragon.ID,
		})
	}
	dragon.Fireballs = activeFireballs
	dragon.BreathClouds = append(dragon.BreathClouds, newClouds...)
	s.entityMu.Unlock()
	for _, cloud := range steps {
		s.applyDragonBreathCloud(cloud, players)
		// 半径每 20 tick 同步一次，客户端 AreaEffectCloud 的粒子范围随
		// 服务端收缩；新建云的初始半径由实体跟踪的 Add 元数据下发。
		if packet := dragonBreathCloudRadiusPacket(&cloud); packet != nil {
			s.broadcastToNearby(cloud.dim, packet, cloud.x, cloud.z, players)
		}
	}
}

// applyDragonBreathCloud 对云内玩家结算一次龙息伤害。范围取“以云心为球心、
// 当前半径为半径”的球体（原版用方形碰撞盒，属近似），并随半径收缩而缩小。
func (s *Server) applyDragonBreathCloud(cloud dragonBreathCloud, players []*session) {
	if cloud.radius <= 0 {
		return
	}
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != cloud.dim || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		dx, dy, dz := px-cloud.x, py-cloud.y, pz-cloud.z
		if math.Sqrt(dx*dx+dy*dy+dz*dz) > cloud.radius {
			continue
		}
		position := [3]float64{cloud.x, cloud.y, cloud.z}
		s.damagePlayer(player, dragonBreathDamage, "dragon breath", cloud.ownerID, s.magicDamageTypeID, &position)
	}
}

// dragonBreathBottleShrink 是每次用玻璃瓶收集龙息时云半径的缩减量。
// 原版 AreaEffectCloud 被玻璃瓶采集时半径减 1；半径降到 0 以下时移除。
const dragonBreathBottleShrink = 1.0

// collectDragonBreath 尝试用玻璃瓶收集玩家所在位置的龙息云，返回是否成功。
// 成功时调用方负责把玻璃瓶替换为龙之吐息。云半径每次减少 1，缩到 <= 0 时
// 从世界的云列表移除（原版 AreaEffectCloud 的玻璃瓶采集行为）。
func (s *Server) collectDragonBreath(player *session) bool {
	if player == nil {
		return false
	}
	x, y, z, _, _ := player.playerPosition()
	dim := player.dimensionID()
	s.entityMu.Lock()
	dragon := s.dragon
	if dragon == nil || dragon.Dead {
		s.entityMu.Unlock()
		return false
	}
	collected := false
	active := dragon.BreathClouds[:0]
	var updates []dragonBreathCloud
	for _, cloud := range dragon.BreathClouds {
		if collected || cloud.dim != dim {
			active = append(active, cloud)
			continue
		}
		dx, dy, dz := x-cloud.x, y-cloud.y, z-cloud.z
		if math.Sqrt(dx*dx+dy*dy+dz*dz) > cloud.radius {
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
	s.entityMu.Unlock()
	for _, cloud := range updates {
		if packet := dragonBreathCloudRadiusPacket(&cloud); packet != nil {
			s.broadcastToNearby(cloud.dim, packet, cloud.x, cloud.z, s.playerSnapshot())
		}
	}
	return collected
}
