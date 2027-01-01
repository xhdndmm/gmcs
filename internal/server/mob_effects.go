//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// applyPotionToMobLocked 把药水的效果施加到生物；调用方持有 entityMu。
// 瞬间治疗/伤害立即结算，其余效果存入 mob.Effects，由 tickMobEffects 推进。
// 持续效果会生成 Update Mob Effect 包，随箭矢命中/生物 Tick 广播给附近玩家；
// 客户端粒子仍由客户端根据效果状态播放。
func (s *Server) applyPotionToMobLocked(m *mob, potionID int32, env *mobEnvironment) {
	if m == nil || m.Dead || potionID <= 0 {
		return
	}
	s.applyPotionEffectsToMobLocked(m, registry.PotionEffectList(potionID-1), env)
}

// applyPotionEffectsToMobLocked 与 applyPotionToMobLocked 相同，但直接接收
// 效果列表（喷溅/滞留药水按距离缩放持续时间后复用）。调用方持有 entityMu。
const (
	maxMobEffectAmplifier     int32 = 255
	maxMobEffectInstantShift  uint  = 27
	maxMobEffectIntervalShift uint  = 30
)

func clampMobEffectAmplifier(amp int32) int32 {
	if amp < 0 {
		return 0
	}
	if amp > maxMobEffectAmplifier {
		return maxMobEffectAmplifier
	}
	return amp
}

func instantEffectAmount(base, amplifier int32) float32 {
	shift := uint(min(clampMobEffectAmplifier(amplifier), int32(maxMobEffectInstantShift)))
	return float32(base << shift)
}

func nextEffectInterval(baseInterval, amplifier int32) int32 {
	shift := uint(min(clampMobEffectAmplifier(amplifier), int32(maxMobEffectIntervalShift)))
	interval := baseInterval >> shift
	if interval < 1 {
		return 1
	}
	return interval
}

func (s *Server) applyPotionEffectsToMobLocked(m *mob, effects []registry.PotionEffect, env *mobEnvironment) {
	if m == nil || m.Dead {
		return
	}
	// 原版 undead 生物的治疗/伤害效果反转：Instant Health 造成魔法伤害，
	// Instant Damage 反而治疗（LivingEntity.isInvertedHealAndHarm）。
	inverted := mobInvertedHealAndHarm(m)
	for _, effect := range effects {
		switch effect.ID {
		case registry.MobEffectInstantHealth:
			amount := instantEffectAmount(4, effect.Amplifier)
			if inverted {
				if env != nil {
					s.damageMob(m, amount, s.magicDamageTypeID, env)
				}
				continue
			}
			m.Health = min(mobMaxHealth(m), m.Health+amount)
			appendWolfHealthPacketsLocked(m, env)
		case registry.MobEffectInstantDamage:
			amount := instantEffectAmount(6, effect.Amplifier)
			if inverted {
				m.Health = min(mobMaxHealth(m), m.Health+amount)
				appendWolfHealthPacketsLocked(m, env)
				continue
			}
			if env != nil {
				s.damageMob(m, amount, s.magicDamageTypeID, env)
			}
		case registry.MobEffectSaturation:
			// 生物没有饥饿值；饱和对生物无实际效果。
		case registry.MobEffectPoison, registry.MobEffectRegeneration:
			// 原版 LivingEntity.canBeAffected：#minecraft:undead 亡灵免疫中毒与生命恢复。
			if inverted {
				continue
			}
			applyMobEffectInstance(&m.Effects, effect.ID, effect.Duration, effect.Amplifier)
			if env != nil {
				instance := m.Effects[effect.ID]
				env.packets = append(env.packets, mobEffectPacket(m.ID, effect.ID, instance))
			}
		default:
			applyMobEffectInstance(&m.Effects, effect.ID, effect.Duration, effect.Amplifier)
			if effect.ID == registry.MobEffectGlowing {
				m.Glowing = true
			}
			if env != nil {
				instance := m.Effects[effect.ID]
				env.packets = append(env.packets, mobEffectPacket(m.ID, effect.ID, instance))
				if effect.ID == registry.MobEffectGlowing || effect.ID == registry.MobEffectInvisibility {
					env.packets = append(env.packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)))
				}
			}
		}
	}
}

// mobInvertedHealAndHarm 报告生物是否属于 #minecraft:undead 标签：原版这类
// 生物受到 Instant Health 时受伤、受到 Instant Damage 时治疗。
func mobInvertedHealAndHarm(m *mob) bool {
	return m != nil && registry.EntityTypeInTag("minecraft:undead", m.TypeID)
}

// appendWolfHealthPacketsLocked 在生命值变化后同步狼的 DATA_HEALTH（索引 9）；
// 其他生物没有该字段。调用方持有 entityMu。
func appendWolfHealthPacketsLocked(m *mob, env *mobEnvironment) {
	if m == nil || env == nil || m.Kind != mobWolf {
		return
	}
	if packet := wolfHealthUpdateLocked(m); packet != nil {
		env.packets = append(env.packets, packet)
	}
}

func applyMobEffectInstance(effects *[mobEffectCount]mobEffectInstance, id, duration, amplifier int32) {
	if effects == nil || id < 0 || id >= mobEffectCount || duration <= 0 {
		return
	}
	amplifier = clampMobEffectAmplifier(amplifier)
	effect := &effects[id]
	if effect.active {
		if amplifier > effect.amplifier {
			effect.amplifier = amplifier
			effect.duration = duration
		} else if amplifier == effect.amplifier && duration > effect.duration {
			effect.duration = duration
		}
	} else {
		*effect = mobEffectInstance{active: true, duration: duration, amplifier: amplifier, visible: true, showIcon: true}
	}
	switch id {
	case registry.MobEffectPoison:
		effect.nextTick = nextEffectInterval(effectPoisonInterval, effect.amplifier)
	case registry.MobEffectWither:
		effect.nextTick = nextEffectInterval(effectWitherInterval, effect.amplifier)
	case registry.MobEffectRegeneration:
		effect.nextTick = nextEffectInterval(effectRegenerationInterval, effect.amplifier)
	}
}

// tickMobEffects 推进一只生物的持续效果；返回需要广播的受伤/死亡环境包。
// 调用方持有 entityMu。
func (s *Server) tickMobEffects(m *mob) (mobEnvironment, bool) {
	if m == nil || m.Dead {
		return mobEnvironment{}, false
	}
	var env mobEnvironment
	envReady := false
	for id := range m.Effects {
		effect := &m.Effects[id]
		if !effect.active {
			continue
		}
		if effect.duration > 0 {
			effect.duration--
		}
		if effect.duration <= 0 {
			effect.active = false
			if !envReady {
				env = mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
				envReady = true
			}
			env.packets = append(env.packets, protocol.EncodeRemoveMobEffect(m.ID, int32(id)))
			if id == registry.MobEffectGlowing || id == registry.MobEffectInvisibility {
				if id == registry.MobEffectGlowing {
					m.Glowing = false
				} else {
					// 隐身效果到期时同步清除流浪商人的状态快照。
					m.WanderingTraderInvisible = false
				}
				env.packets = append(env.packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)))
			}
			continue
		}
		if effect.nextTick > 0 {
			effect.nextTick--
			continue
		}
		switch id {
		case registry.MobEffectPoison, registry.MobEffectWither:
			// 原版中毒不会把生物生命降到 1 以下；凋零可以致死。
			if id == registry.MobEffectPoison && m.Health <= 1 {
				effect.nextTick = nextEffectInterval(mobEffectInterval(int32(id)), effect.amplifier)
				continue
			}
			if !envReady {
				env = mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
				envReady = true
			}
			s.damageMob(m, 1, s.magicDamageTypeID, &env)
			if m.Dead {
				return env, len(env.packets) > 0
			}
			effect.nextTick = nextEffectInterval(mobEffectInterval(int32(id)), effect.amplifier)
		case registry.MobEffectRegeneration:
			maxHealth := mobMaxHealth(m)
			if m.Health < maxHealth {
				m.Health = min(maxHealth, m.Health+1)
				if m.Kind == mobWolf {
					if packet := wolfHealthUpdateLocked(m); packet != nil {
						if !envReady {
							env = mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
							envReady = true
						}
						env.packets = append(env.packets, packet)
					}
				}
			}
			effect.nextTick = nextEffectInterval(effectRegenerationInterval, effect.amplifier)
		}
	}
	return env, envReady && len(env.packets) > 0
}

// mobSharedFlags 返回生物 Entity.DATA_SHARED_FLAGS_ID 的完整掩码：着火、
// 发光与隐身。原版 LivingEntity 在 Invisibility 效果生效/移除时调用
// Entity.setInvisible，gmcs 没有逐效果回调，改为每次同步时从效果状态推导
// （行为等价的状态近似）；WanderingTraderInvisible 只保留为流浪商人的
// 状态快照，不再参与掩码计算，避免效果自然到期后仍显示隐身。
func mobSharedFlags(m *mob) byte {
	if m == nil {
		return 0
	}
	var flags byte
	if m.FireTicks > 0 {
		flags |= entitySharedFlagOnFire
	}
	if m.Glowing {
		flags |= entitySharedFlagGlowing
	}
	if m.Effects[registry.MobEffectInvisibility].active {
		flags |= entitySharedFlagInvisible
	}
	return flags
}

func mobEffectInterval(id int32) int32 {
	switch id {
	case registry.MobEffectPoison:
		return effectPoisonInterval
	case registry.MobEffectWither:
		return effectWitherInterval
	default:
		return effectRegenerationInterval
	}
}

// mobEffectPacket 构造生物的 Update Mob Effect 包。生物效果不区分环境/图标，
// 默认可见并显示图标，使客户端能播放原版的药水粒子与 HUD 效果。
func mobEffectPacket(entityID, effectID int32, effect mobEffectInstance) []byte {
	var flags uint8
	if effect.visible {
		flags |= protocol.MobEffectFlagVisible
	}
	if effect.showIcon {
		flags |= protocol.MobEffectFlagShowIcon
	}
	if effect.ambient {
		flags |= protocol.MobEffectFlagAmbient
	}
	return protocol.EncodeUpdateMobEffect(entityID, effectID, effect.amplifier, effect.duration, flags)
}

// mobMovementMultiplier 返回速度/缓慢效果对生物移动速度的乘数。
// 速度每级 +20%，缓慢每级 -15%，与玩家效果倍率一致。
func mobMovementMultiplier(m *mob) float64 {
	if m == nil {
		return 1
	}
	multiplier := 1.0
	if m.Kind == mobPanda {
		switch m.PandaVariant {
		case 1: // lazy
			multiplier *= 0.55
		case 3: // playful
			multiplier *= 1.25
		}
	}
	if effect := m.Effects[registry.MobEffectSpeed]; effect.active {
		multiplier += 0.2 * float64(clampMobEffectAmplifier(effect.amplifier)+1)
	}
	if effect := m.Effects[registry.MobEffectSlowness]; effect.active {
		multiplier -= 0.15 * float64(clampMobEffectAmplifier(effect.amplifier)+1)
	}
	if multiplier < 0.1 {
		multiplier = 0.1
	}
	return multiplier
}

// mobJumpBoostLevel 返回跳跃提升等级（0 表示无效果）。
func mobJumpBoostLevel(m *mob) int {
	if m == nil || int(registry.MobEffectJumpBoost) >= mobEffectCount {
		return 0
	}
	effect := m.Effects[registry.MobEffectJumpBoost]
	if !effect.active {
		return 0
	}
	return int(clampMobEffectAmplifier(effect.amplifier)) + 1
}

// mobAttackDamage 应用力量/虚弱对生物近战伤害的修正（原版每级力量
// +3、虚弱 -4 攻击伤害，最低 0）。
func mobAttackDamage(m *mob, base float32) float32 {
	if m == nil {
		return base
	}
	if effect := m.Effects[registry.MobEffectStrength]; effect.active {
		base += 3 * float32(clampMobEffectAmplifier(effect.amplifier)+1)
	}
	if effect := m.Effects[registry.MobEffectWeakness]; effect.active {
		base -= 4 * float32(clampMobEffectAmplifier(effect.amplifier)+1)
	}
	if m.Kind == mobPanda && m.PandaVariant == 5 { // weak 主基因
		base *= 0.5
	}
	if base < 0 {
		return 0
	}
	return base
}

// mobAttackCooldownFor 根据急迫/挖掘疲劳效果修正生物近战攻击冷却：
// 急迫每级缩短 10%（最低 max(4, base/2)），挖掘疲劳每级延长 25%。
func mobAttackCooldownFor(m *mob, base int) int {
	if m == nil || base <= 0 {
		return base
	}
	scale := 1.0
	if effect := m.Effects[registry.MobEffectHaste]; effect.active {
		scale -= 0.10 * float64(clampMobEffectAmplifier(effect.amplifier)+1)
	}
	if effect := m.Effects[registry.MobEffectMiningFatigue]; effect.active {
		scale += 0.25 * float64(clampMobEffectAmplifier(effect.amplifier)+1)
	}
	if scale < 0.5 {
		scale = 0.5
	}
	cooldown := int(float64(base)*scale + 0.5)
	minCooldown := max(4, base/2)
	if cooldown < minCooldown {
		return minCooldown
	}
	return cooldown
}

// mobTargetFollowRange 根据失明/黑暗效果修正生物目标选择探测半径：
// 失明限制索敌距离上限为 4 格，黑暗将索敌距离减半。
func mobTargetFollowRange(m *mob, base float64) float64 {
	if m == nil || base <= 0 {
		return base
	}
	rangeLimit := base
	if effect := m.Effects[registry.MobEffectDarkness]; effect.active {
		rangeLimit *= 0.5
	}
	if effect := m.Effects[registry.MobEffectBlindness]; effect.active && rangeLimit > 4.0 {
		rangeLimit = 4.0
	}
	return rangeLimit
}
