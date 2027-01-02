//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 生物的环境燃烧：接触火/灵魂火方块与岩浆的点燃、着火伤害与入水/水炼药锅熄灭。
//
// 对照来源：官方 1.21.11 服务端反汇编——BaseFireBlock 的方块内效果
// （dzd.a(Entity)：非火免实体在火中被点燃 8 秒）、Entity.baseTick 的岩浆/着火结算
// （岩浆点燃 15 秒、着火每秒 1 点伤害、入水熄灭）与 igniteForTicks 的
// “取较大值”语义。
//
// 着火状态通过实体共享标志（Set Entity Data 索引 0 的 bit0）同步给附近玩家，
// 变化时才发送；随 entities.json 持久化（原版实体存档的 Fire 字段）。
//
// 判定范围：扫描生物碰撞盒覆盖的方块（收缩 1e-7，与原版
// Entity.checkInsideBlocks 对 AABB 的处理一致），而不是只看脚部与上方一格。
// 生物碰撞盒为统一的 0.6×1.95（僵尸尺寸，见 mobBox）；没有天气（原版雨水
// 会熄灭着火）；凋灵骷髅按原版 fireImmune 不被点燃（岩浆伤害仍生效）。
const (
	// mobFireBlockTicks 是站在火方块上点燃的时长（原版 igniteForSeconds(8)）。
	mobFireBlockTicks = 8 * 20
	// mobFireDamageInterval 是着火伤害间隔（原版每秒 1 点）。
	mobFireDamageInterval = 20
	// maxStoredFireTicks 是读取 entities.json 时着火时长的上限（按最长点燃值限幅）。
	maxStoredFireTicks = lavaFireTicks
	// mobDrownDamage 是水敏感生物在水/雨/气泡柱中每次结算的溺水伤害（1 点）。
	mobDrownDamage = 1
)

const (
	r1706MobFlagBurnsInDaylight  uint8 = 1 << 0
	r1706MobFlagSensitiveToWater uint8 = 1 << 1
	r1706MobFlagBodyArmorSunSafe uint8 = 1 << 2
)

var r1706MobFireFlags = [mobKindCount]uint8{
	mobZombie:         r1706MobFlagBurnsInDaylight,
	mobSkeleton:       r1706MobFlagBurnsInDaylight,
	mobStray:          r1706MobFlagBurnsInDaylight,
	mobDrowned:        r1706MobFlagBurnsInDaylight,
	mobPhantom:        r1706MobFlagBurnsInDaylight,
	mobZombieHorse:    r1706MobFlagBurnsInDaylight | r1706MobFlagBodyArmorSunSafe,
	mobZombieNautilus: r1706MobFlagBurnsInDaylight | r1706MobFlagBodyArmorSunSafe,
	mobEnderman:       r1706MobFlagSensitiveToWater,
	mobBlaze:          r1706MobFlagSensitiveToWater,
	mobSnowGolem:      r1706MobFlagSensitiveToWater,
}

const (
	r1706DmgFlagIsFire   uint8 = 1 << 0
	r1706DmgFlagPanicEnv uint8 = 1 << 1
)

var (
	r1706FireCacheOnce          sync.Once
	r1706DamageTypeFlags        []uint8
	r1706EntityBreatheWater     []bool
	r1706SquidInkParticleID     int32
	r1706SquidInkParticleOK     bool
	r1706GlowSquidInkParticleID int32
	r1706GlowSquidInkParticleOK bool
	r1706SquidSquirtSoundID     int32
	r1706SquidSquirtSoundOK     bool
	r1706GlowSquidSquirtSoundID int32
	r1706GlowSquidSquirtSoundOK bool
)

func r1706InitFireCaches() {
	r1706FireCacheOnce.Do(func() {
		dmgNames := registry.SyncEntryNames("minecraft:damage_type")
		dmgFlags := make([]uint8, len(dmgNames))
		for i := range dmgNames {
			id := int32(i)
			var f uint8
			if registry.DamageTypeInTag("minecraft:is_fire", id) {
				f |= r1706DmgFlagIsFire
			}
			if registry.DamageTypeInTag("minecraft:panic_environmental_causes", id) {
				f |= r1706DmgFlagPanicEnv
			}
			dmgFlags[i] = f
		}
		r1706DamageTypeFlags = dmgFlags

		entCount := registry.StaticEntryCount("minecraft:entity_type")
		breathe := make([]bool, entCount)
		for i := 0; i < entCount; i++ {
			breathe[i] = registry.EntityTypeInTag("minecraft:can_breathe_under_water", int32(i))
		}
		r1706EntityBreatheWater = breathe

		r1706SquidInkParticleID, r1706SquidInkParticleOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:squid_ink")
		r1706GlowSquidInkParticleID, r1706GlowSquidInkParticleOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:glow_squid_ink")
		r1706SquidSquirtSoundID, r1706SquidSquirtSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.squid.squirt")
		r1706GlowSquidSquirtSoundID, r1706GlowSquidSquirtSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.glow_squid.squirt")
	})
}

// mobEnvironment 是一次生物环境燃烧结算产生的广播与掉落（持锁时收集，解锁后处理）。
type mobEnvironment struct {
	dim     world.Dimension
	kind    mobKind
	x, z    float64
	packets [][]byte
	drop    bool
	baby    bool
	lootX   float64
	lootY   float64
	lootZ   float64
}

// burnsInDaylight 报告该生物是否会在阳光下燃烧（原版 #burn_in_daylight
// 实体标签：僵尸/骷髅/尸壳/溺尸等亡灵；苦力怕/蜘蛛/末影人不会）。
func burnsInDaylight(kind mobKind) bool {
	return kind < mobKindCount && r1706MobFireFlags[kind]&r1706MobFlagBurnsInDaylight != 0
}

// mobSensitiveToWater 报告该生物是否水敏感（原版 Entity.isSensitiveToWater：
// 末影人、烈焰人、雪傀儡）。水敏感生物在水中、雨中或气泡柱中受到溺水伤害，
// 雪傀儡还会在无降水群系中融化。
func mobSensitiveToWater(kind mobKind) bool {
	return kind < mobKindCount && r1706MobFireFlags[kind]&r1706MobFlagSensitiveToWater != 0
}

// snowGolemMeltsAt 报告雪傀儡所在位置是否属于无降水群系（原版
// SnowGolem.aiStep 的 Biome.Precipitation.NONE 判定）：下界/末地恒为无降水，
// 主世界按群系降水类型判定；区块未加载时按有降水处理，避免误伤。
func snowGolemMeltsAt(w *world.World, m *mob) bool {
	if m.Dim != world.DimensionOverworld {
		return true
	}
	biome, ok := w.BiomeAt(int(math.Floor(m.X)), int(math.Floor(m.Z)))
	if !ok {
		return false
	}
	return world.PrecipitationAt(biome) == world.PrecipitationNone
}

// tickMobEnvironment 结算单个生物一帧的环境燃烧。调用方必须持有 entityMu；
// ok 为 false 时无需广播（不分配结果结构）。
func (s *Server) tickMobEnvironment(w *world.World, m *mob) (env mobEnvironment, ok bool) {
	if w == nil || m == nil || m.Dead {
		return mobEnvironment{}, false
	}
	// 扫描碰撞盒覆盖的方块（按列批量读取；盒最多 2×2 列、每列 1–3 层）。
	box := mobBox(m.X, m.Y, m.Z)
	blocks := environmentInBox(w, box)
	inLavaCauldron, inWaterCauldron := standingCauldrons(w, m.X, m.Y, m.Z)
	return s.tickMobEnvironmentWithBlocks(w, m, box, blocks, inLavaCauldron, inWaterCauldron)
}

// tickMobEnvironmentWithBlocks 使用调用方已扫描的碰撞盒环境结果，供 tickMobs
// 与 tickMobFreeze/tickMobSweetBerry 共享同一次碰撞盒扫描。
func (s *Server) tickMobEnvironmentWithBlocks(w *world.World, m *mob, box world.Box,
	blocks environmentBlocks, inLavaCauldron, inWaterCauldron bool) (env mobEnvironment, ok bool) {
	feetState := uint16(world.AirBlock)
	if w != nil && m != nil {
		feetState = w.BlockAtNoLoad(int(math.Floor(m.X)), int(math.Floor(m.Y+0.1)), int(math.Floor(m.Z)))
	}
	return s.tickMobEnvironmentWithBlocksState(w, m, box, blocks, inLavaCauldron, inWaterCauldron, feetState)
}

func (s *Server) tickMobEnvironmentWithBlocksState(w *world.World, m *mob, box world.Box,
	blocks environmentBlocks, inLavaCauldron, inWaterCauldron bool, feetState uint16) (env mobEnvironment, ok bool) {
	if w == nil || m == nil || m.Dead {
		return mobEnvironment{}, false
	}
	inFire, inWater, inLava := blocks.fire, blocks.water, blocks.lava
	rainChecked := false
	inRain := false
	checkInRain := func() bool {
		if !rainChecked {
			rainChecked = true
			inRain = s.entityInRain(m.Dim, m.X, m.Y, m.Z, box.MaxY)
		}
		return inRain
	}

	env = mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}

	// 入水/水炼药锅/细雪/降雨熄灭（原版 Entity.baseTick：入水、细雪、雨中或
	// 气泡柱时 clearFire；水炼药锅的方块内效果同样熄灭着火）。
	if m.FireTicks > 0 && (inWater || inWaterCauldron || blocks.powderSnow || checkInRain()) {
		m.FireTicks = 0
	}
	// 岩浆：结算岩浆伤害（原版 Entity.lavaHurt；点燃在下方，只有伤害生效才
	// 点燃）。fireImmune 生物（炽足兽/僵尸疣猪兽/岩浆怪/凋灵等）不受岩浆
	// 伤害，原版 lavaHurt 对它们直接返回。
	fireResistant := m.Effects[registry.MobEffectFireResistance].active
	fireImmune := mobKinds[m.Kind].fireImmune || fireResistant
	if inLava && !fireImmune {
		s.damageMob(m, envLavaDamage, s.lavaDamageTypeID, &env)
	}
	// 岩浆锅：非火免生物站在里面受到岩浆伤害并被点燃。
	if inLavaCauldron && !fireImmune {
		s.damageMob(m, envLavaCauldronDamage, s.lavaDamageTypeID, &env)
		if m.FireTicks < lavaFireTicks {
			m.FireTicks = lavaFireTicks
		}
	}
	// 仙人掌：接触时受到 1 点伤害（原版 CactusBlock.entityInside；
	// 0.5 秒受击无敌帧由 damageMob 的 HurtCooldown 提供）。
	if blocks.cactus {
		s.damageMob(m, envCactusDamage, s.cactusDamageTypeID, &env)
	}
	// 营火/灵魂营火：站在点燃的营火上受到火焰伤害（原版 CampfireBlock 的
	// entityInside，1 点/2 点；伤害频率由 0.5 秒受击无敌帧限制）。
	if damage, ok := standingCampfireDamageState(feetState); ok {
		s.damageMob(m, damage, s.campfireDamageTypeID, &env)
	}
	// 火免生物不会被点燃，也不受火焰/岩浆伤害（岩浆伤害已在上方跳过）。
	if fireImmune {
		m.FireTicks = 0
	}
	// 着火：每秒 1 点火焰伤害并递减；岩浆中由岩浆伤害取代（与玩家环境效果一致）。
	if m.FireTicks > 0 && !fireImmune {
		if m.FireTicks%mobFireDamageInterval == 0 && !inLava && !inLavaCauldron {
			s.damageMob(m, envFireDamage, s.fireDamageTypeID, &env)
		}
		// 死亡时 damageMob 已把着火清零（原版死亡实体不再燃烧）。
		if m.FireTicks > 0 {
			m.FireTicks--
		}
	}
	// 水敏感生物（原版 Entity.baseTick 的 isSensitiveToWater 分支）：在水中、
	// 雨中或气泡柱中受到 1 点溺水伤害；受击无敌帧内不重复结算。
	if mobSensitiveToWater(m.Kind) {
		wet := inWater || checkInRain() || feetInBubbleColumn(w, m.X, m.Y, m.Z)
		if wet && s.damageMob(m, mobDrownDamage, s.drownDamageTypeID, &env) &&
			m.Kind == mobEnderman && !m.Dead {
			// 环境伤害不写伤害来源；同步 PrevHealth，避免本帧稍后的
			// tickEndermanTeleport 把同一笔伤害当作投射物命中再次处理。
			m.PrevHealth = m.Health
			if s.teleportEnderman(m) {
				env.x, env.z = m.X, m.Z
				if s.soundEndermanTeleport != 0 {
					env.packets = append(env.packets, protocol.EncodeEntitySoundEffect(
						s.soundEndermanTeleport, protocol.SoundCategoryHostile, m.ID, 1, 1, 0))
				}
			}
		}
		// 雪傀儡在无降水群系（沙漠/恶地、下界、末地）中融化：每 tick 1 点
		// on_fire 伤害（原版 SnowGolem.aiStep；受击无敌帧限制实际频率）。
		if m.Kind == mobSnowGolem && !wet && !m.Dead && snowGolemMeltsAt(w, m) {
			s.damageMob(m, envFireDamage, s.fireDamageTypeID, &env)
		}
	}
	// 点燃（原版顺序：baseTick 先结算，方块内效果在移动后应用，因此入火当帧
	// 结束时着火时长就是完整值）：火/灵魂火方块 8 秒，岩浆 15 秒（取较大值）。
	if !m.Dead && !fireImmune {
		if inLava && m.FireTicks < lavaFireTicks {
			m.FireTicks = lavaFireTicks
		}
		if inFire && m.FireTicks < mobFireBlockTicks {
			m.FireTicks = mobFireBlockTicks
		}
	}
	// 白天阳光燃烧（原版 Mob.isSunBurnTick + Zombie/Skeleton aiStep 的
	// igniteForSeconds(8)）：只有僵尸与骷髅属于 burn_in_daylight 的亡灵；
	// 需要主世界、白天、头顶可见天空，且不在水/雨中。
	if !m.Dead && burnsInDaylight(m.Kind) && m.Dim == world.DimensionOverworld &&
		!inWater && !s.isNight() && !checkInRain() &&
		canSeeSky(w, int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))) {
		// 穿戴马铠的僵尸马或穿戴鹦鹉螺铠的僵尸鹦鹉螺免于阳光燃烧。
		protectedByBodyArmor := m.Kind < mobKindCount &&
			r1706MobFireFlags[m.Kind]&r1706MobFlagBodyArmorSunSafe != 0 &&
			!m.Equipment[protocol.EquipmentBody].IsEmpty()
		// 原版头盔会挡住阳光点燃，并改为消耗头部装备耐久（下一次 RNG 由
		// 耐久损耗分支消费），因此有头盔时不设置 FireTicks。
		if !protectedByBodyArmor && !s.damageMobHeadEquipmentLocked(m, &env) && m.FireTicks < mobFireBlockTicks {
			m.FireTicks = mobFireBlockTicks
		}
	}
	// 着火标志变化时同步（原版 Set Entity Data 索引 0 的 bit0）；
	// 使用完整共享 flags 掩码，避免清掉发光/隐身位。
	onFire := m.FireTicks > 0
	if onFire != m.FireSynced {
		m.FireSynced = onFire
		env.packets = append(env.packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)))
	}
	return env, len(env.packets) > 0
}

// damageMob 对生物结算一次环境伤害（无敌帧内忽略）：广播受击动画、伤害事件与
// 受击音效；生命值归零时标记死亡并记录掉落（掉落由调用方在解锁后生成）。
// 返回 true 表示伤害已生效。调用方必须持有 entityMu。
func (s *Server) damageMob(m *mob, damage float32, damageTypeID int32, env *mobEnvironment) bool {
	return s.damageMobFrom(nil, m, damage, damageTypeID, env)
}

// damageMobFrom 与 damageMob 相同，并记录攻击的生物实体（source 为 nil
// 表示环境伤害）。调用方必须持有 entityMu。
func (s *Server) damageMobFrom(source, m *mob, damage float32, damageTypeID int32, env *mobEnvironment) bool {
	// Mannequin 继承 Avatar → LivingEntity，没有覆写 hurtServer/isInvulnerable；
	// 火、岩浆、溺水、摔落、箭矢与 /damage 等来源都必须走普通伤害路径。
	if m == nil || m.Invulnerable || m.HurtCooldown > 0 || m.Dead || !isFiniteFloat32(damage) || damage < 0 {
		return false
	}
	if env == nil {
		env = &mobEnvironment{}
	}
	// 睡觉中的狐狸被伤害唤醒（原版 Fox 受击后结束睡觉姿态）。
	if m.Kind == mobFox && m.FoxSleeping {
		m.FoxSleeping = false
		m.FoxIdleTicks = 0
		env.packets = append(env.packets, foxSleepPosePacket(m.ID, false))
	}
	// 鸣骇者在 Creaking Heart 存活时把伤害转嫁给心脏：本体不掉血；心脏生命
	// 归零时在 tick 末尾于锁外移除心脏方块并杀死鸣骇者（见 creaking_heart.go）。
	if m.Kind == mobCreaking && m.HasHeart {
		absorbed, breakNow, key := s.absorbCreakingHeartDamageLocked(m, damage)
		if absorbed {
			if breakNow {
				s.queueCreakingHeartBreak(key)
			}
			return false
		}
		// 绑定表缺失：伤害按普通流程继续。
	}
	if source != nil && source != m {
		m.HurtByMobID = source.ID
		m.HurtByMobTicks = 200
	}
	if m.Kind == mobPhantom && !m.Dead && source != nil && source != m {
		m.PanicTicks = mobPanicTicks
		m.PanicX, m.PanicZ = source.X, source.Z
	}
	// 抗火效果免疫火焰/岩浆伤害（与原版 MobEffectInstance Fire Resistance 一致）。
	if m.Effects[registry.MobEffectFireResistance].active &&
		(damageTypeID == s.fireDamageTypeID || damageTypeID == s.lavaDamageTypeID ||
			damageTypeID == s.campfireDamageTypeID) {
		return false
	}
	// 蜷缩中的犰狳按原版 Armadillo.hurt 把伤害变为 (amount-1)/2；
	// 减到 0 时 LivingEntity.hurt 直接返回 false，不进入受击结算。
	if m.Kind == mobArmadillo && m.ArmadilloState != armadilloIdle {
		damage = armadilloReducedDamage(m, damage)
		if damage <= 0 {
			return false
		}
	}
	m.HurtCooldown = mobHurtCooldownTicks
	if m.Kind == mobVillager {
		m.VillagerSleeping = false
	}
	// 女巫自饮药水的“最近一次伤害源”记忆（原版 daj.d_() 的
	// getLastDamageSource().is(bdq.i)）：任何新伤害都会覆盖它，火焰类伤害
	// （minecraft:is_fire）在 40 tick 内保持为真。
	if m.Kind == mobWitch {
		m.WitchFireHurtTicks = 0
		r1706InitFireCaches()
		if damageTypeID >= 0 && int(damageTypeID) < len(r1706DamageTypeFlags) &&
			r1706DamageTypeFlags[damageTypeID]&r1706DmgFlagIsFire != 0 {
			m.WitchFireHurtTicks = witchFireDamageMemoryTicks
		}
	}
	// 狼铠：原版 Wolf.actuallyHurt 完全吸收伤害（生命值不变），改为消耗铠甲耐久。
	armorAbsorbed := s.absorbWolfArmorDamage(m, damage, damageTypeID, &env.packets)
	if armorAbsorbed {
		damage = 0
	} else {
		damage = applyMobBodyArmorReduction(m, damage, damageTypeID)
	}
	damage *= mobDamageMultiplier(m)
	m.Health -= damage
	// 村民把生物攻击写入 MINOR_NEGATIVE gossip；负声望本身由 tickMobs
	// 的村庄条件检查消费（见 villager_gossip.go）。
	if m.Kind == mobVillager && source != nil && source != m {
		key, name := mobGossipTarget(source)
		s.recordVillagerHurtGossipLocked(m, key, name)
	}
	// 狼的生命值随伤害变化；伤害路径立即同步，tickMobs 也会兜底覆盖
	// 箭矢/爆炸/命令等其它来源。原版客户端据 health 计算尾巴角度。
	if m.Kind == mobWolf && m.Health > 0 {
		if packet := wolfHealthUpdateLocked(m); packet != nil {
			env.packets = append(env.packets, packet)
		}
	}
	// 犰狳受击后的状态迁移（原版 Armadillo.actuallyHurt）：生物攻击者刷新
	// 危险记忆并让 idle 进入 rolling；panic_environmental_causes 则强制展开。
	// damageMob 不携带实体来源时，mob_attack/player_attack 伤害类型仍表示
	// 攻击者为活体生物。
	if m.Kind == mobArmadillo && m.Health > 0 {
		livingAttack := (source != nil && source != m) ||
			damageTypeID == s.mobAttackDamageTypeID || damageTypeID == s.playerAttackDamageTypeID
		if livingAttack {
			if packet := s.armadilloAlarmLocked(m); packet != nil {
				env.packets = append(env.packets, packet)
			}
		} else {
			r1706InitFireCaches()
			if damageTypeID >= 0 && int(damageTypeID) < len(r1706DamageTypeFlags) &&
				r1706DamageTypeFlags[damageTypeID]&r1706DmgFlagPanicEnv != 0 {
				if packet := s.armadilloCalmLocked(m); packet != nil {
					env.packets = append(env.packets, packet)
				}
			}
		}
	}
	if damage > 0 && (m.Kind == mobSquid || m.Kind == mobGlowSquid) {
		// 鱿鱼/发光鱿鱼受击喷墨：普通鱿鱼使用 squid_ink 粒子与 squirt 音效，
		// 发光鱿鱼使用 glow_squid_ink 粒子与 glow_squid.squirt 音效。
		r1706InitFireCaches()
		particleID, particleOK := r1706SquidInkParticleID, r1706SquidInkParticleOK
		soundID, soundOK := r1706SquidSquirtSoundID, r1706SquidSquirtSoundOK
		if m.Kind == mobGlowSquid {
			particleID, particleOK = r1706GlowSquidInkParticleID, r1706GlowSquidInkParticleOK
			soundID, soundOK = r1706GlowSquidSquirtSoundID, r1706GlowSquidSquirtSoundOK
		}
		if particleOK {
			env.packets = append(env.packets, protocol.EncodeLevelParticles(
				m.X, m.Y+0.5, m.Z, 0.3, 0.3, 0.3, 0.0, 30, particleID, false))
		}
		if soundOK {
			env.packets = append(env.packets, protocol.EncodeEntitySoundEffect(
				soundID, protocol.SoundCategoryNeutral, m.ID, 1, 1, 0))
		}
	}
	position := [3]float64{m.X, m.Y + 1, m.Z}
	env.packets = append(env.packets,
		protocol.EncodeHurtAnimation(m.ID, m.Yaw),
		protocol.EncodeDamageEvent(m.ID, damageTypeID, 0, 0, &position),
	)
	// 被狼铠吸收时原版不发出生物受击音效（改用 wolf armor 音效，由
	// absorbWolfArmorDamage 追加）。
	if !armorAbsorbed {
		env.packets = append(env.packets, protocol.EncodeEntitySoundEffect(
			s.mobHurtSound(m.Kind), protocol.SoundCategoryHostile, m.ID, 1, 1, 0))
	}
	if m.Health <= 0 {
		if m.Kind == mobVillager && source != nil && source != m {
			key, name := mobGossipTarget(source)
			s.recordVillagerMurderGossipLocked(m, key, name)
		}
		m.Health = 0
		m.Dead = true
		m.DeadTicks = 0
		s.detachDeadMobPassengerLocked(m)
		env.packets = append(env.packets,
			protocol.EncodeEntityEvent(m.ID, protocol.EntityEventDeath),
			protocol.EncodeEntitySoundEffect(s.mobDeathSound(m.Kind), protocol.SoundCategoryHostile, m.ID, 1, 1, 0),
		)
		env.drop = true
		env.baby = m.Baby
		env.lootX, env.lootY, env.lootZ = m.X, m.Y, m.Z
		// 死亡时清除着火（原版死亡实体不再显示火焰）。
		if m.FireSynced || m.FireTicks != 0 {
			m.FireTicks = 0
			m.FireSynced = false
			env.packets = append(env.packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)))
		}
	}
	return true
}

const (
	// mobAirMetadataIndex 是 Entity Data 中 DATA_AIR_SUPPLY_ID 的索引（与玩家一致，索引 1）。
	mobAirMetadataIndex uint8 = 1
	// mobAirRecoverPerTick 是离水后每 tick 恢复的氧气（原版 LivingEntity.increaseAirSupply = +4）。
	mobAirRecoverPerTick = 4
)

// mobCanBreatheUnderwater 报告生物是否天生可在水下呼吸（水生生物或
// #minecraft:can_breathe_under_water 标签，如骷髅、溺尸、铁傀儡、青蛙、海龟等）。
func mobCanBreatheUnderwater(m *mob) bool {
	if m == nil {
		return true
	}
	if mobKinds[m.Kind].aquatic {
		return true
	}
	r1706InitFireCaches()
	if m.TypeID >= 0 && int(m.TypeID) < len(r1706EntityBreatheWater) {
		return r1706EntityBreatheWater[m.TypeID]
	}
	return registry.EntityTypeInTag("minecraft:can_breathe_under_water", m.TypeID)
}

// mobMaxAirSupply 返回生物的氧气上限（复用玩家头盔水下呼吸附魔公式：300 + level*20）。
func mobMaxAirSupply(m *mob) int {
	if m == nil {
		return maxPlayerAir
	}
	return airCapacityForHelmet(m.Equipment[protocol.EquipmentHead])
}

// mobHeadInWater 按生物实际眼高判定头部是否浸水（幼年生物高度减半）。
func mobHeadInWater(w *world.World, m *mob) bool {
	if w == nil || m == nil {
		return false
	}
	h := float64(mobBodyHeight(m.Kind))
	if h <= 0 {
		h = 1.0
	}
	if m.Baby {
		h *= 0.5
	}
	eyeY := m.Y + h*0.65
	return isWaterState(w.BlockAtNoLoad(int(math.Floor(m.X)), int(math.Floor(eyeY)), int(math.Floor(m.Z))))
}

// syncMobAirMetadata 按与玩家一致的节奏同步生物氧气元数据（满值、耗尽或 20 tick 边界）。
func syncMobAirMetadata(m *mob, maxAir int, env *mobEnvironment) {
	if env == nil || m == nil {
		return
	}
	air := int32(m.AirTicks)
	if air != m.AirSynced && (m.AirTicks == maxAir || m.AirTicks <= 0 || m.AirTicks%20 == 0) {
		m.AirSynced = air
		env.packets = append(env.packets, protocol.EncodeEntityMetadataVarInt(m.ID, mobAirMetadataIndex, air))
	}
}

// tickMobAir 推进非玩家 LivingEntity 氧气模型：
//   - 水生生物与 #minecraft:can_breathe_under_water 豁免；
//   - 水下呼吸与潮涌能量效果豁免并维持满氧气；
//   - 头盔水下呼吸附魔提高氧气上限（与玩家共用 300 + level*20）；
//   - 头部浸水递减氧气，耗尽后每 20 tick 受 2 点溺水伤害；离水后每 tick 恢复 4 点至上限；
//   - 通过 Entity Data 索引 1（DATA_AIR_SUPPLY_ID）按步长同步到附近客户端。
func (s *Server) tickMobAir(w *world.World, m *mob, env *mobEnvironment) {
	s.tickMobAirWithHead(w, m, env, false, false)
}

func (s *Server) tickMobAirWithHead(w *world.World, m *mob, env *mobEnvironment, headKnown, headWater bool) {
	if m == nil || m.Dead || mobCanBreatheUnderwater(m) {
		return
	}
	maxAir := mobMaxAirSupply(m)
	waterBreathing := m.Effects[registry.MobEffectWaterBreathing].active ||
		m.Effects[registry.MobEffectConduitPower].active
	if waterBreathing {
		m.AirTicks = maxAir
		m.DrownCooldown = 0
		syncMobAirMetadata(m, maxAir, env)
		return
	}
	if !headKnown {
		headWater = mobHeadInWater(w, m)
	}
	if !headWater {
		m.DrownCooldown = 0
		if m.AirTicks < maxAir {
			m.AirTicks += mobAirRecoverPerTick
			if m.AirTicks > maxAir {
				m.AirTicks = maxAir
			}
		} else if m.AirTicks > maxAir {
			m.AirTicks = maxAir
		}
		syncMobAirMetadata(m, maxAir, env)
		return
	}
	if m.AirTicks > maxAir {
		m.AirTicks = maxAir
	}
	if m.AirTicks > 0 {
		m.AirTicks--
		syncMobAirMetadata(m, maxAir, env)
		return
	}
	syncMobAirMetadata(m, maxAir, env)
	if m.DrownCooldown > 0 {
		m.DrownCooldown--
		return
	}
	m.DrownCooldown = 20
	s.damageMob(m, 2, s.drownDamageTypeID, env)
}
