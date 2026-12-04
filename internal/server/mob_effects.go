//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/registry"

// applyPotionToMobLocked 把药水的效果施加到生物；调用方持有 entityMu。
// 瞬间治疗/伤害立即结算，其余效果存入 mob.Effects，由 tickMobEffects 推进。
// 生物效果目前不向客户端发送 Update Mob Effect（客户端粒子仍是后续工作），
// 但服务端的中毒/凋零/再生结算与玩家保持一致。
func (s *Server) applyPotionToMobLocked(m *mob, potionID int32, env *mobEnvironment) {
	if m == nil || m.Dead || potionID <= 0 {
		return
	}
	for _, effect := range registry.PotionEffectList(potionID - 1) {
		switch effect.ID {
		case registry.MobEffectInstantHealth:
			m.Health = min(mobKinds[m.Kind].health, m.Health+float32(int32(4)<<uint(max(effect.Amplifier, 0))))
		case registry.MobEffectInstantDamage:
			s.damageMob(m, float32(int32(6)<<uint(max(effect.Amplifier, 0))), s.magicDamageTypeID, env)
		case registry.MobEffectSaturation:
			// 生物没有饥饿值；饱和对生物无实际效果。
		default:
			applyMobEffectInstance(&m.Effects, effect.ID, effect.Duration, effect.Amplifier)
		}
	}
}

func applyMobEffectInstance(effects *[mobEffectCount]mobEffectInstance, id, duration, amplifier int32) {
	if id < 0 || id >= mobEffectCount || duration <= 0 {
		return
	}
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
		effect.nextTick = effectPoisonInterval >> uint(max(effect.amplifier, 0))
	case registry.MobEffectWither:
		effect.nextTick = effectWitherInterval >> uint(max(effect.amplifier, 0))
	case registry.MobEffectRegeneration:
		effect.nextTick = effectRegenerationInterval >> uint(max(effect.amplifier, 0))
	}
}

// tickMobEffects 推进一只生物的持续效果；返回需要广播的受伤/死亡环境包。
// 调用方持有 entityMu。
func (s *Server) tickMobEffects(m *mob) (mobEnvironment, bool) {
	if m == nil || m.Dead {
		return mobEnvironment{}, false
	}
	env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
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
			continue
		}
		if effect.nextTick > 0 {
			effect.nextTick--
			continue
		}
		switch id {
		case registry.MobEffectPoison, registry.MobEffectWither:
			s.damageMob(m, 1, s.magicDamageTypeID, &env)
			if m.Dead {
				return env, len(env.packets) > 0
			}
			effect.nextTick = mobEffectInterval(int32(id)) >> uint(max(effect.amplifier, 0))
		case registry.MobEffectRegeneration:
			maxHealth := mobKinds[m.Kind].health
			if m.Health < maxHealth {
				m.Health = min(maxHealth, m.Health+1)
			}
			effect.nextTick = effectRegenerationInterval >> uint(max(effect.amplifier, 0))
		}
	}
	return env, len(env.packets) > 0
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
