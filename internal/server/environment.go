//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 环境效果：玩家环境（岩浆/着火/溺水/岩浆块/仙人掌）、玩家/生物的细雪冻结
// 与生物的岩浆块踩踏伤害。
// 玩家部分的数值与判定对齐原版 Entity.baseTick / lavaHurt / lavaIgnite 与
// LivingEntity 的氧气结算：
//
//   - 接触岩浆：点燃 15 秒，并受到 4 点岩浆伤害（伤害受 0.5 秒受伤
//     无敌帧限制，即每秒约 8 点）；
//   - 着火：每 20 tick（1 秒）受到 1 点火焰伤害；在岩浆中不结算
//     （由岩浆伤害取代）；身体入水立即熄灭；
//   - 水炼药锅：站在任意水位（1–3）的水炼药锅中熄灭火并清除细雪冻结
//     tick，不造成伤害（岩浆锅的点燃/伤害路径不变）；
//   - 溺水：头部浸水时氧气每 tick 下降，耗尽（-20）后归零并立即受到
//     2 点溺水伤害，之后约每秒一次；
//   - 岩浆块：站在其顶面时每 0.5 秒 1 点伤害（潜行不免疫）；
//   - 创造/旁观模式的免伤与死亡消息细节由 applyDamage / damagePlayerWithMessage 处理。
//
// 着火与氧气通过 Set Entity Data 同步（变化时才发送）：
// 索引 0 的字节是实体共享标志（bit0 = 着火），索引 1 的 VarInt 是氧气值。
const (
	// maxPlayerAir 是满氧气值（15 秒 = 300 tick）。
	maxPlayerAir = 300
	// lavaFireTicks 是岩浆点燃的着火时长（15 秒）。
	lavaFireTicks = 15 * 20
	// envLavaDamage 是每次岩浆伤害结算的数值（4 点）。
	envLavaDamage = 4
	// envFireDamage 是每秒火焰伤害（1 点）。
	envFireDamage = 1
	// envDrownDamage 是每次溺水伤害结算的数值（2 点）。
	envDrownDamage = 2
	// envMagmaDamage 是岩浆块每 0.5 秒的伤害（1 点）。
	envMagmaDamage = 1
	// envCactusDamage 是接触仙人掌每次结算的伤害（原版 CactusBlock.entityInside
	// 造成 1 点，频率由 0.5 秒受伤无敌帧限制）。
	envCactusDamage = 1
	// envLavaCauldronDamage 是站在岩浆锅里每次结算的伤害（近似原版
	// LavaCauldronBlock.entityInside 的岩浆伤害；频率由 0.5 秒无敌帧限制）。
	envLavaCauldronDamage = 1
)

// 细雪冻结（玩家与生物）：对照官方 1.21.11 反编译（server_mappings：Entity = cgk、
// LivingEntity = chl、PowderSnowBlock = eft）：
//
//   - PowderSnowBlock 注册的 InsideBlockEffectType.FREEZE 在
//     Entity.checkInsideBlocks 中对**每个**重叠的细雪方块应用一次：
//     setIsInPowderSnow(true)，可冻结实体 ticksFrozen =
//     min(getTicksRequiredToFreeze(), ticksFrozen+1)；
//   - LivingEntity.tick 的 freezing 段：不在细雪中或不可冻结时
//     ticksFrozen = max(0, ticksFrozen-2)；实体 tickCount % 40 == 0、完全
//     冻结（ticksFrozen >= 140）且可冻结时 hurt(damageSources().freeze(), 1.0)，
//     且 is_freezing 标签的伤害对 freeze_hurts_extra_types 实体 ×5；
//   - BaseFireBlock / LavaFluid / LavaCauldronBlock 注册的 CLEAR_FREEZE 把
//     ticksFrozen 清零；
//   - Entity.canFreeze：实体类型不在 freeze_immune_entity_types 标签；
//     LivingEntity.canFreeze 另外检查已穿戴的 freeze_immune_wearables
//     （皮革靴子等）。
//
// 已知近似：
//   - 伤害节奏用实体独立的 40 tick 倒计时，而原版用 tickCount % 40
//     （相位取决于实体年龄，服务端无法从本仓库状态观测）；
//   - 冻结 tick 通过 Entity Data 索引 7（DATA_TICKS_FROZEN）同步到客户端，
//     但客户端蓝色叠加与伤害动画本批没有真实客户端验证。
const (
	// mobFreezeTicksRequired 是开始受到冻结伤害的冻结 tick 阈值
	// （原版 Entity.BASE_TICKS_REQUIRED_TO_FREEZE / getTicksRequiredToFreeze = 140）。
	mobFreezeTicksRequired = 140
	// mobFreezeHurtFrequency 是冻结伤害间隔（原版 Entity.FREEZE_HURT_FREQUENCY = 40
	// 与 LivingEntity.tick 的 tickCount % 40 == 0 判定）。
	mobFreezeHurtFrequency = 40
	// mobFreezeDecayPerTick 是不在细雪中每 tick 衰减的冻结 tick
	// （原版 LivingEntity.tick：max(0, ticksFrozen - 2)）。
	mobFreezeDecayPerTick = 2
	// mobFreezeDamage 是每次冻结伤害（原版 hurt(damageSources().freeze(), 1.0F)）。
	mobFreezeDamage = 1
	// mobFreezeExtraDamageMultiplier 是 freeze_hurts_extra_types 实体（烈焰人/
	// 岩浆怪/炝足兽）的冻结伤害倍率（原版 LivingEntity.hurt：×5）。
	mobFreezeExtraDamageMultiplier = 5
	// playerTicksFrozenMetadataIndex 是 Entity Data 中 DATA_TICKS_FROZEN 的索引
	// （原版 Entity.defineSynchedData 的第 7 项，类型 VarInt）；protocol 包未
	// 导出该索引，这里按原版定义本地声明。
	playerTicksFrozenMetadataIndex uint8 = 7
)

// freezeDamageType 返回 minecraft:freeze 的伤害类型 ID（原版 damageSources().freeze()）。
// 服务器初始化时的伤害类型表（resolveMobRegistryIDs）没有登记该项，这里按同步
// 注册表惰性解析；注册表缺失时返回 -1，调用方跳过冻结伤害而不是发送错误 ID。
var freezeDamageType = sync.OnceValue(func() int32 {
	if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:freeze"); ok {
		return id
	}
	return -1
})

// equipmentPreventsFreeze 报告穿戴的护甲是否命中原版 freeze_immune_wearables
// 标签（皮革头盔/胸甲/护腿/靴子等，任一件即免疫）。
// LivingEntity.canFreeze 对穿戴物品的检查只有这一项，生物与玩家共用。
var freezeImmuneSlots = [5]byte{
	protocol.EquipmentHead, protocol.EquipmentChest, protocol.EquipmentLegs,
	protocol.EquipmentFeet, protocol.EquipmentBody,
}

func equipmentPreventsFreeze(stacks *[protocol.EquipmentSlotCount]item.Stack) bool {
	for _, slot := range freezeImmuneSlots {
		stack := stacks[slot]
		if stack.ItemID != 0 && registry.ItemInTag("minecraft:freeze_immune_wearables", stack.ItemID) {
			return true
		}
	}
	return false
}

// mobCanFreeze 对应原版 Entity.canFreeze / LivingEntity.canFreeze：实体类型不在
// freeze_immune_entity_types 标签，且已穿戴的护甲不在 freeze_immune_wearables 标签。
func (s *Server) mobCanFreeze(m *mob) bool {
	if registry.EntityTypeInTag("minecraft:freeze_immune_entity_types", m.TypeID) {
		return false
	}
	return !equipmentPreventsFreeze(&m.Equipment)
}

// canFreeze 是玩家侧的 LivingEntity.canFreeze：玩家类型不在
// freeze_immune_entity_types 标签里，唯一的豁免是穿戴的
// freeze_immune_wearables（皮革护甲任一件）。装备快照由会话读循环维护，
// 这里读同一份快照，不在 Tick 中直接访问物品栏。
func (s *session) canFreeze() bool {
	snapshot := s.equipmentSnapshot()
	return !equipmentPreventsFreeze(&snapshot)
}

// tickMobFreeze 推进生物一帧的细雪冻结，返回需要广播的环境结果（受击动画/
// 伤害事件/死亡掉落）。调用方必须持有 entityMu。
//
// 盒内细雪方块数量决定本 tick 的累加量：环境扫描与 tickMobEnvironment 相同，
// 这里独立扫描一次以免改动燃烧结算的状态结构。
func (s *Server) tickMobFreeze(w *world.World, m *mob) (mobEnvironment, bool) {
	if w == nil || m == nil || m.Dead {
		return mobEnvironment{}, false
	}
	blocks := environmentInBox(w, mobBox(m.X, m.Y, m.Z))
	_, inWaterCauldron := standingCauldrons(w, m.X, m.Y, m.Z)
	return s.tickMobFreezeWithBlocks(w, m, blocks, inWaterCauldron)
}

// tickMobFreezeWithBlocks 使用 tickMobEnvironment 已扫描的环境方块结果，避免
// 每只生物每 tick 重复扫描碰撞盒。
func (s *Server) tickMobFreezeWithBlocks(w *world.World, m *mob, blocks environmentBlocks, inWaterCauldron bool) (mobEnvironment, bool) {
	if w == nil || m == nil || m.Dead {
		return mobEnvironment{}, false
	}
	// 绝大多数陆地/水生生物既不在细雪/火/岩浆/水炼药锅，也没有冻结 tick：
	// 直接清零冷却返回，跳过 canFreeze 的实体类型标签与装备快照检查。
	if m.TicksFrozen == 0 && !blocks.powderSnow {
		m.FreezeHurtCooldown = 0
		return mobEnvironment{}, false
	}
	canFreeze := s.mobCanFreeze(m)
	switch {
	// 火方块/岩浆/水炼药锅的 CLEAR_FREEZE 优先于进雪累加
	// （原版这些效果都是方块内效果）。
	case blocks.fire || blocks.lava || inWaterCauldron:
		m.TicksFrozen = 0
	case blocks.powderSnow && canFreeze:
		m.TicksFrozen = min(m.TicksFrozen+blocks.powderSnowBlocks, mobFreezeTicksRequired)
	default:
		m.TicksFrozen = max(m.TicksFrozen-mobFreezeDecayPerTick, 0)
	}
	if m.TicksFrozen < mobFreezeTicksRequired || !canFreeze {
		m.FreezeHurtCooldown = 0
		return mobEnvironment{}, false
	}
	// 完全冻结：每 mobFreezeHurtFrequency tick 结算一次冻结伤害。
	if m.FreezeHurtCooldown > 0 {
		m.FreezeHurtCooldown--
		if m.FreezeHurtCooldown > 0 {
			return mobEnvironment{}, false
		}
	}
	m.FreezeHurtCooldown = mobFreezeHurtFrequency
	damageTypeID := freezeDamageType()
	if damageTypeID < 0 {
		return mobEnvironment{}, false
	}
	damage := float32(mobFreezeDamage)
	if registry.EntityTypeInTag("minecraft:freeze_hurts_extra_types", m.TypeID) {
		damage *= mobFreezeExtraDamageMultiplier
	}
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	if !s.damageMob(m, damage, damageTypeID, &env) {
		return mobEnvironment{}, false
	}
	return env, len(env.packets) > 0 || env.drop
}

// magmaTopAt 报告脚底位于 y 的实体是否踩在岩浆块顶面：踩踏伤害由支撑方块
// （脚底下方那一格）触发，且脚底必须落在该方块顶面 0.1 格容差内，避免悬空
// 或嵌入方块的实体被误判（与玩家 supportedAt 的 0.1 格容差一致）。
func magmaTopAt(w *world.World, x, y, z float64) bool {
	if w == nil || math.Abs(y-float64(math.Floor(y-0.1)+1)) > 0.1 {
		return false
	}
	return fluidAt(w, x, y-0.1, z, world.MagmaBlock)
}

// tickMobMagma 结算生物一帧的岩浆块踩踏伤害（原版 MagmaBlock.stepOn 对踩在
// 顶面的 LivingEntity 调用 hurt(damageSources().hotFloor(), 1.0F)）。
// stepOn 每 tick 触发一次，实际节奏由 0.5 秒受击无敌帧决定（mobHurtCooldownTicks
// = 10），持续站立时每 10 tick 结算 1 点，与玩家岩浆块路径相同。
// 抗火效果免疫 hot_floor：damageMob 的抗火判定只覆盖火焰/岩浆两种伤害类型，
// 这里补上与玩家 applyDamage 相同的 hotFloorDamageTypeID 判定。
// 与原版的已知差异：原版 fireImmune 生物（烈焰人/岩浆怪等）因 hot_floor 属于
// is_fire 标签而免疫，这里与仓库既有的生物岩浆伤害路径保持一致，不做
// fireImmune 豁免（见 mob_fire.go 的“岩浆伤害仍生效”）。
// 生物没有潜行/冰霜行者状态，仓库也没有对应的岩浆块豁免机制。
// 调用方必须持有 entityMu。
func (s *Server) tickMobMagma(w *world.World, m *mob) (mobEnvironment, bool) {
	if w == nil || m == nil || m.Dead || m.Effects[registry.MobEffectFireResistance].active {
		return mobEnvironment{}, false
	}
	if !magmaTopAt(w, m.X, m.Y, m.Z) {
		return mobEnvironment{}, false
	}
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	if !s.damageMob(m, envMagmaDamage, s.hotFloorDamageTypeID, &env) {
		return mobEnvironment{}, false
	}
	return env, len(env.packets) > 0 || env.drop
}

// tickPlayerFreeze 推进玩家一帧的细雪冻结，并在完全冻结时结算冻结伤害。
// 与 tickMobFreeze 共用同一套阈值/衰减/伤害常数与原版判定顺序（原版
// LivingEntity.tick 的 freezing 段对玩家与生物走同一条代码路径）：火/岩浆/
// 水炼药锅的 CLEAR_FREEZE 优先，其次进雪按重叠细雪方块数累加，其余情况
// 每 tick 衰减 2；达到 140 后每 40 tick 结算 1 点 minecraft:freeze 伤害。
// 玩家没有 freeze_hurts_extra_types 的伤害倍率。
// 仅由服务器 Tick goroutine 调用。
func (s *session) tickPlayerFreeze(server *Server, blocks environmentBlocks, waterCauldron bool) {
	// 常见情况：既不在火/岩浆/细雪/水炼药锅里，也没有待衰减的冻结 tick。
	// 直接返回，避免每 tick 为每个玩家取装备快照（canFreeze 会拿 stateMu）。
	frozen := s.ticksFrozen.Load()
	if !blocks.fire && !blocks.lava && !blocks.powderSnow && !waterCauldron && frozen == 0 {
		return
	}
	canFreeze := s.canFreeze()
	switch {
	// 火方块/岩浆/水炼药锅的 CLEAR_FREEZE 优先于进雪累加（原版这些效果
	// 都是方块内效果）。
	case blocks.fire || blocks.lava || waterCauldron:
		frozen = 0
		s.ticksFrozen.Store(0)
	case blocks.powderSnow && canFreeze:
		frozen = min(frozen+int32(blocks.powderSnowBlocks), mobFreezeTicksRequired)
		s.ticksFrozen.Store(frozen)
	default:
		frozen = max(frozen-mobFreezeDecayPerTick, 0)
		s.ticksFrozen.Store(frozen)
	}
	if frozen < mobFreezeTicksRequired || !canFreeze {
		s.freezeHurtCooldown = 0
		return
	}
	// 完全冻结：每 mobFreezeHurtFrequency tick 结算一次冻结伤害。
	if s.freezeHurtCooldown > 0 {
		s.freezeHurtCooldown--
		if s.freezeHurtCooldown > 0 {
			return
		}
	}
	s.freezeHurtCooldown = mobFreezeHurtFrequency
	damageTypeID := freezeDamageType()
	if damageTypeID < 0 {
		// 伤害类型表缺失时跳过伤害，而不是发送错误的 ID（与 tickMobFreeze 一致）。
		return
	}
	server.damagePlayerWithMessage(s, mobFreezeDamage, "freeze", 0, damageTypeID, nil,
		"%s froze to death")
}

// tickPlayerEnvironment 推进所有在线玩家的环境效果（由服务器 Tick 调用）。
func (s *Server) tickPlayerEnvironment(players []*session) {
	for _, player := range players {
		if !player.isJoined() {
			continue
		}
		player.tickPlayerRest()
		player.tickEnvironment(s, players)
	}
}

// tickEnvironment 推进单个玩家一帧的环境效果。
// 仅由服务器 Tick goroutine 调用。
func (s *session) tickEnvironment(server *Server, players []*session) {
	if s.isDead() {
		return
	}
	w := s.playerWorld()
	if w == nil {
		return
	}
	x, y, z, _, _ := s.playerPosition()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
	s.tickWorldBorderDamage(server, x, z)
	// 火/水/岩浆/仙人掌判定：扫描玩家碰撞盒覆盖的方块（收缩 1e-7，与原版
	// Entity.checkInsideBlocks 的“与方块立方体严格重叠”一致），
	// 而不是只看脚部与上方一格。
	box := playerBox(x, y, z)
	blocks := environmentInBox(w, box)
	inFire, inWater, inLava := blocks.fire, blocks.water, blocks.lava
	fx, fy, fz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	var envCol [2]uint16
	var belowState, feetState uint16
	if n := w.LoadedColumn(fx, fy-1, fy, fz, envCol[:]); n > 0 {
		belowState = envCol[0]
		if n > 1 {
			feetState = envCol[1]
		}
	}
	inLavaCauldron, inWaterCauldron := standingCauldronsState(feetState)

	// 岩浆：点燃 15 秒 + 结算岩浆伤害（无敌帧限制频率）。
	if inLava {
		if s.fireTicks.Load() < lavaFireTicks {
			s.fireTicks.Store(lavaFireTicks)
		}
		server.damagePlayerWithMessage(s, envLavaDamage, "lava", 0, server.lavaDamageTypeID, nil,
			"%s tried to swim in lava")
	}
	// 仙人掌：接触时受到 1 点伤害（原版 CactusBlock.entityInside 的
	// entity.hurt(damageSources().cactus(), 1.0F)；频率由 0.5 秒无敌帧限制）。
	if blocks.cactus {
		server.damagePlayerWithMessage(s, envCactusDamage, "cactus", 0, server.cactusDamageTypeID, nil,
			"%s was pricked to death")
	}
	// 岩浆锅：非抗火玩家站在里面受到岩浆伤害并被点燃。
	if inLavaCauldron && !s.hasEffect(registry.MobEffectFireResistance) {
		if s.fireTicks.Load() < lavaFireTicks {
			s.fireTicks.Store(lavaFireTicks)
		}
		server.damagePlayerWithMessage(s, envLavaCauldronDamage, "lava", 0, server.lavaDamageTypeID, nil,
			"%s tried to swim in lava")
	}
	// 营火/灵魂营火：站在点燃的营火上受到火焰伤害（原版 CampfireBlock 的
	// entityInside；1 点/2 点，伤害频率由 0.5 秒受击无敌帧限制）。
	if damage, ok := standingCampfireDamageState(feetState); ok {
		server.damagePlayerWithMessage(s, damage, "campfire", 0, server.campfireDamageTypeID, nil,
			"%s walked into a campfire")
	}
	// 流体推动：原版玩家在水中同样受水流/岩浆流推动。客户端负责位移，
	// 服务端发送实体速度包；骑乘载具时由载具物理处理，避免双重推动。
	if (inWater || inLava) && s.mountedVehicle.Load() == 0 {
		pushX, _, pushZ := server.itemWaterFlowPush(w, box, 0, 0)
		if math.Hypot(pushX, pushZ) > 1e-8 {
			s.tryWrite(protocol.EncodeEntityVelocity(s.entityID, pushX, 0, pushZ))
		}
	}
	// 入水/水炼药锅/细雪/降雨熄灭（原版 Entity.baseTick：入水、细雪、雨中或
	// 气泡柱时 clearFire；水炼药锅的方块内效果同样熄灭着火。雨中判定为脚部
	// 方块与包围盒顶部方块各一次，见 entityInRain）。
	if inWater || inWaterCauldron || blocks.powderSnow ||
		server.entityInRain(s.dimensionID(), x, y, z, box.MaxY) {
		s.fireTicks.Store(0)
	}
	// 着火：每秒 1 点火焰伤害并递减；岩浆中由岩浆伤害取代。
	if ticks := s.fireTicks.Load(); ticks > 0 {
		if ticks%20 == 0 && !inLava && !inLavaCauldron {
			server.damagePlayerWithMessage(s, envFireDamage, "fire", 0, server.fireDamageTypeID, nil,
				"%s burned to death")
		}
		s.fireTicks.Add(-1)
	}
	// 火方块：点燃 8 秒；玩家在火中每 tick 额外 +rand(1..2)（原版 BaseFireBlock
	// 的方块内效果：非火免实体先累加再取 igniteForSeconds(8) 下限；
	// 方块内效果在 baseTick 之后应用，因此入火当帧结束时着火时长就是完整值）。
	if inFire {
		ticks := s.fireTicks.Load() + 1 + int32(server.nextRandom()%2)
		if ticks < mobFireBlockTicks {
			ticks = mobFireBlockTicks
		}
		s.fireTicks.Store(ticks)
	}
	// 岩浆块：站在顶面时周期性伤害（原版 MagmaBlock.stepOn；节奏由 0.5 秒
	// 受击无敌帧决定，即每 10 tick 1 点）。生物的同类结算见 tickMobMagma。
	belowY := int(math.Floor(y - 0.1))
	var onMagma bool
	if math.Abs(y-float64(belowY+1)) <= 0.1 {
		if belowY == fy-1 {
			onMagma = belowState == world.MagmaBlock
		} else if belowY == fy {
			onMagma = feetState == world.MagmaBlock
		} else {
			onMagma = fluidAt(w, x, y-0.1, z, world.MagmaBlock)
		}
	}
	if onMagma && supportedAt(w, x, y, z) {
		server.damagePlayerWithMessage(s, envMagmaDamage, "magma", 0, server.hotFloorDamageTypeID, nil,
			"%s discovered the floor was lava")
	}
	// 细雪冻结：复用上面这次方块盒扫描的结果；玩家冻结 tick 存在会话里
	// （生物走 tickMobFreeze）。水炼药锅会清除冻结 tick。
	s.tickPlayerFreeze(server, blocks, inWaterCauldron)
	// 溺水：仅当眼睛（头部）浸水时氧气下降。
	// 呼吸附魔按原版 oxygen_bonus 属性把上限提高到 300 + 等级×20
	// （LivingEntity.getMaxAirSupply）；上限缓存在 airCapacity。
	maxAir := int32(s.airCapacityValue())
	origAir := s.air.Load()
	air := origAir
	if inWater && headInWater(w, x, y, z) && !s.hasEffect(registry.MobEffectWaterBreathing) {
		if air > -20 {
			air--
		}
		if air <= -20 {
			air = 0
			server.damagePlayerWithMessage(s, envDrownDamage, "drowning", 0, server.drownDamageTypeID, nil,
				"%s drowned")
		}
	} else if air < maxAir {
		air = maxAir
	}
	if air != origAir {
		s.air.Store(air)
	}
	s.syncEnvironmentMetadata(server, players, x, z)
}

// syncEnvironmentMetadata 把着火、氧气与冻结状态变化同步给附近玩家（含本人）。
func (s *session) syncEnvironmentMetadata(server *Server, players []*session, x, z float64) {
	// 合并的共享 flags（着火 0x01 与潜行/疾跑/隐身）必须整包发送：旧实现只在
	// 着火状态变化时发送 flags=0x01，会覆盖客户端已有的潜行/疾跑/隐身位。
	server.syncPlayerSharedFlags(s)
	// 冻结 tick（Entity Data 索引 7，DATA_TICKS_FROZEN）：取值范围只有 0–140，
	// 按值变化同步即可（进雪时每 tick 变化，到上限与离雪归零后不再发包）。
	if frozen := s.ticksFrozen.Load(); frozen != s.envFreezeSynced {
		s.envFreezeSynced = frozen
		packet := protocol.EncodeEntityMetadataVarInt(s.entityID, playerTicksFrozenMetadataIndex, frozen)
		server.broadcastToNearby(s.dimensionID(), packet, x, z, players)
	}
	// 氧气：跨过 20 的整数倍、重置或耗尽时同步（降低包量；客户端气泡
	// 按步长刷新，视觉可接受）。呼吸附魔会提高上限，重置值也随之变化。
	maxAir := int32(s.airCapacityValue())
	air := s.air.Load()
	if air != s.envAirSynced && (air == maxAir || air <= 0 || air%20 == 0) {
		s.envAirSynced = air
		packet := protocol.EncodeEntityMetadataVarInt(s.entityID, 1, air)
		server.broadcastToNearby(s.dimensionID(), packet, x, z, players)
	}
}

// fluidAt 报告方块坐标处的方块状态是否为指定方块（水/岩浆/岩浆块）。
func fluidAt(w *world.World, x, y, z float64, state uint16) bool {
	return w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))) == state
}

// fluidKindAt 返回方块坐标处的流体种类（""=非流体、water、lava；任意等级）。
func fluidKindAt(w *world.World, x, y, z float64) string {
	state := w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))
	if isWaterState(state) {
		return waterBlockName
	}
	if isLavaState(state) {
		return lavaBlockName
	}
	return ""
}

// entityBlockSpan 返回实体盒覆盖的方块坐标范围（盒内收 1e-7，与原版
// Entity.checkInsideBlocks 对 AABB 的处理一致：与方块立方体严格重叠的
// 方块才会触发方块内效果）。
func entityBlockSpan(box world.Box) (x0, y0, z0, x1, y1, z1 int) {
	const epsilon = 1e-7
	x0 = int(math.Floor(box.MinX + epsilon))
	y0 = int(math.Floor(box.MinY + epsilon))
	z0 = int(math.Floor(box.MinZ + epsilon))
	x1 = int(math.Floor(box.MaxX - epsilon))
	y1 = int(math.Floor(box.MaxY - epsilon))
	z1 = int(math.Floor(box.MaxZ - epsilon))
	return x0, y0, z0, x1, y1, z1
}

// environmentBlocks 是实体盒覆盖方块中包含的环境危害类别。
type environmentBlocks struct {
	fire, water, lava, cactus, powderSnow bool
	// powderSnowBlocks 是盒内细雪方块的数量：原版 checkInsideBlocks 对每个
	// 重叠方块应用一次 InsideBlockEffectType.FREEZE，冻结 tick 按数量累加。
	powderSnowBlocks int
	// sweetBerry/sweetBerryAge 是由同一次碰撞盒扫描顺带得到的甜浆果丛
	// 判定，供 tickMobSweetBerry 复用，避免每 tick 再扫描一次同一碰撞盒。
	sweetBerry    bool
	sweetBerryAge int
}

func r1606AllFinite6(a, b, c, d, e, f float64) bool {
	const expMask uint64 = 0x7ff0000000000000
	return math.Float64bits(a)&expMask != expMask &&
		math.Float64bits(b)&expMask != expMask &&
		math.Float64bits(c)&expMask != expMask &&
		math.Float64bits(d)&expMask != expMask &&
		math.Float64bits(e)&expMask != expMask &&
		math.Float64bits(f)&expMask != expMask
}

// environmentInBox 扫描实体盒覆盖的方块，报告是否包含火/灵魂火、
// 与水相交（按流体顶面判定，见 boxInWater）、岩浆（任意等级）或仙人掌。
// 每 (x,z) 列做一次按列批量读取
// （玩家/生物盒最多覆盖 2×2 列、每列 1–3 层）。
func environmentInBox(w *world.World, box world.Box) environmentBlocks {
	var blocks environmentBlocks
	if w == nil || !r1606AllFinite6(box.MinX, box.MinY, box.MinZ, box.MaxX, box.MaxY, box.MaxZ) {
		return blocks
	}
	waterSeen := false
	x0, y0, z0, x1, y1, z1 := entityBlockSpan(box)
	if x1 < x0 || y1 < y0 || z1 < z0 || x1-x0 > 8 || y1-y0 > 8 || z1-z0 > 8 {
		return blocks
	}
	var buf [8]uint16
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y += len(buf) {
				to := y + len(buf) - 1
				if to > y1 {
					to = y1
				}
				n := w.LoadedColumn(x, y, to, z, buf[:to-y+1])
				for i := 0; i < n; i++ {
					state := buf[i]
					// 一次位表查询判定各类别（消息热路径每格一次）。
					if kind := registry.StateKindOf(state); kind != 0 {
						switch {
						case kind&registry.StateKindFire != 0:
							blocks.fire = true
						case kind&(registry.StateKindWater|registry.StateKindWaterlogged) != 0:
							waterSeen = true
						case kind&registry.StateKindLava != 0:
							blocks.lava = true
						case kind&registry.StateKindCactus != 0:
							blocks.cactus = true
						case kind&registry.StateKindPowderSnow != 0:
							blocks.powderSnow = true
							blocks.powderSnowBlocks++
						}
					}
					if isSweetBerryBushState(state) {
						blocks.sweetBerry = true
						if age, ok := registry.BlockStateAge(state); ok && age > blocks.sweetBerryAge {
							blocks.sweetBerryAge = age
						}
					}
				}
			}
		}
	}
	// 水按流体顶面判定：盒内存在水方块但盒底高于水面（悬在 1/9 高流动水上方、
	// 站在水面顶面）时不算在水中，避免湿盒把火熄灭/施加水中推动。
	if waterSeen {
		blocks.water = boxInWater(w, box)
	}
	return blocks
}

// headInWater 报告玩家眼睛位置浸水（原版溺水判定按眼睛；任意等级的水）。
func headInWater(w *world.World, x, y, z float64) bool {
	return isWaterState(w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y+1.5)), int(math.Floor(z))))
}
