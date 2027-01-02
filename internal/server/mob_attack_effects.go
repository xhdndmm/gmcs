//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// mobAttackEffect 是一次近战命中附加的状态效果。
type mobAttackEffect struct {
	id        int32
	duration  int32
	amplifier int32
}

// difficultySpecialMultiplier 对应原版 Difficulty.getSpecialMultiplier：
// 简单 0.75、普通 1.0、困难 1.5（和平难度不会生成这些生物）。
func difficultySpecialMultiplier(difficulty uint8) float64 {
	switch config.Difficulty(difficulty) {
	case config.DifficultyEasy:
		return 0.75
	case config.DifficultyHard:
		return 1.5
	default:
		return 1.0
	}
}

// mobAttackEffectFor 返回生物命中玩家时附加的效果。
// 对照 1.21.11 反编译：Husk.doHurtTarget 对 LivingEntity 施加
// 140 × getSpecialMultiplier() tick 的饥饿效果。
func mobAttackEffectFor(kind mobKind, difficulty uint8) (mobAttackEffect, bool) {
	switch kind {
	case mobHusk:
		return mobAttackEffect{
			id:       registry.MobEffectHunger,
			duration: int32(140 * difficultySpecialMultiplier(difficulty)),
		}, true
	case mobBee:
		return mobAttackEffect{id: registry.MobEffectPoison, duration: 10 * 20}, true
	case mobWitherSkeleton:
		// WitherSkeleton.doHurtTarget：命中施加 200 tick（10 秒）凋零 I。
		return mobAttackEffect{id: registry.MobEffectWither, duration: 200}, true
	case mobCaveSpider:
		// CaveSpider.doHurtTarget：仅普通/困难难度施加中毒，
		// 普通 7 秒、困难 15 秒；简单/和平不施加。
		switch config.Difficulty(difficulty) {
		case config.DifficultyNormal:
			return mobAttackEffect{id: registry.MobEffectPoison, duration: 7 * 20}, true
		case config.DifficultyHard:
			return mobAttackEffect{id: registry.MobEffectPoison, duration: 15 * 20}, true
		default:
			return mobAttackEffect{}, false
		}
	default:
		return mobAttackEffect{}, false
	}
}

func clampUnitRandom(v float64) float64 {
	if !isFiniteFloat64(v) || v < 0 {
		return 0
	}
	if v > 1 {
		return 1
	}
	return v
}

// hoglinKnockback 返回疣猪兽命中时的水平/垂直击退强度。
// 对照 HoglinBase.hurt：水平为 (攻击击退 - 目标抗性) × (random×0.5+0.2)，
// 垂直为 (攻击击退 - 目标抗性) × random×0.5；玩家基础抗性为 0。
func hoglinKnockback(randomHorizontal, randomVertical float64) (horizontal, vertical float64) {
	return clampUnitRandom(randomHorizontal)*0.5 + 0.2, clampUnitRandom(randomVertical) * 0.5
}

// goatRamKnockback 返回山羊冲撞命中时的水平/垂直击退强度。
// 原版山羊冲撞会把目标推开得比普通近战更远；这里取普通近战
// （hoglinKnockback：水平 0.2–0.7、垂直 0–0.5）的两倍以上：水平 1.2–1.7、
// 垂直 0.4–0.6，与旋风人风弹击退（1.2/0.5）同量级，属近似值。
func goatRamKnockback(randomHorizontal, randomVertical float64) (horizontal, vertical float64) {
	return 1.2 + clampUnitRandom(randomHorizontal)*0.5, 0.4 + clampUnitRandom(randomVertical)*0.2
}

// mobNeutralUntilProvoked 报告生物是否在被激怒前保持中立。
// 当前实现猪灵：未被玩家攻击时不主动索敌（未模拟金装/以物易物）。
var mobNeutralKinds = [mobKindCount]bool{
	mobPiglin:          true,
	mobZombifiedPiglin: true,
	mobIronGolem:       true,
	mobSnowGolem:       true,
	mobBee:             true,
	mobGoat:            true,
	mobLlama:           true,
	mobTraderLlama:     true,
	mobPanda:           true,
	mobPolarBear:       true,
	mobWolf:            true,
}

// mobNeutralUntilProvoked 通过查表判断生物是否在被攻击前保持中立，
// 避免每只生物每 tick 走长布尔比较链。
func mobNeutralUntilProvoked(kind mobKind) bool {
	return kind < mobKindCount && mobNeutralKinds[kind]
}

var r1906GoldenItems = sync.OnceValue(func() []bool {
	names := registry.ItemNames()
	var maxID int32
	for _, name := range names {
		if strings.HasPrefix(name, "minecraft:golden_") {
			if id, err := registry.ItemID(name); err == nil && id > maxID {
				maxID = id
			}
		}
	}
	if maxID <= 0 {
		return nil
	}
	table := make([]bool, maxID+1)
	for _, name := range names {
		if strings.HasPrefix(name, "minecraft:golden_") {
			if id, err := registry.ItemID(name); err == nil && id >= 0 {
				table[id] = true
			}
		}
	}
	return table
})

// playerWearsGoldArmor 报告玩家四个盔甲槽中是否有金质装备。
func playerWearsGoldArmor(player *session) bool {
	if player == nil {
		return false
	}
	table := r1906GoldenItems()
	if len(table) == 0 {
		return false
	}
	for _, slot := range [...]int{item.SlotFeet, item.SlotLegs, item.SlotChest, item.SlotHead} {
		stack := player.inventory.Get(slot)
		if stack.ItemID >= 0 && int(stack.ItemID) < len(table) && table[stack.ItemID] {
			return true
		}
	}
	return false
}

// mobIgnoresPlayer 报告生物是否因玩家装备而不主动索敌。
// 原版猪灵不会攻击至少穿戴一件金质盔甲的玩家（未激怒时）。
func mobIgnoresPlayer(m *mob, player *session) bool {
	if m == nil || player == nil {
		return false
	}
	return m.Kind == mobPiglin && !m.Angry && playerWearsGoldArmor(player)
}

// mobMissesInvisiblePlayer 近似原版 Invisibility 的索敌规则：隐身玩家
// 在 2 格内仍会被发现，距离更远时不会成为新的 AI 目标。
func mobMissesInvisiblePlayer(player *session, distance float64) bool {
	if player == nil || !isFiniteFloat64(distance) {
		return false
	}
	return distance > 2 && player.hasEffect(registry.MobEffectInvisibility)
}

// alertPiglinGroupLocked 让 8 格内的同类猪灵/僵尸猪灵一起激怒。
// 调用方必须持有 entityMu。对照原版受击后的群体仇恨。
func (s *Server) alertPiglinGroupLocked(source *mob, kind mobKind) {
	s.alertPiglinGroupToAttackerLocked(source, kind, "")
}

// alertPiglinGroupToAttackerLocked 在群体激怒时同时记录攻击者，保证
// 8 格内的同类不会因为附近有更近的玩家而丢失真正攻击者。
func (s *Server) alertPiglinGroupToAttackerLocked(source *mob, kind mobKind, attacker string) {
	if s == nil || source == nil || source.Dead {
		return
	}
	if !isFiniteFloat64(source.X) || !isFiniteFloat64(source.Z) {
		return
	}
	for _, other := range s.mobs {
		if other == nil || other == source || other.Dead || other.Kind != kind ||
			other.Dim != source.Dim {
			continue
		}
		if !isFiniteFloat64(other.X) || !isFiniteFloat64(other.Z) {
			continue
		}
		dx, dz := other.X-source.X, other.Z-source.Z
		if math.Abs(dx) <= 8 && math.Abs(dz) <= 8 && dx*dx+dz*dz <= 64 {
			other.Angry = true
			if attacker != "" {
				other.HurtByName = attacker
				other.HurtByTicks = 200
			}
		}
	}
}

// mobBabyAvoidsCombat 报告该生物的幼年个体是否不主动攻击。
// 原版幼年猪灵与幼年疣猪兽不会攻击玩家。
func mobBabyAvoidsCombat(kind mobKind) bool {
	return kind == mobPiglin || kind == mobHoglin
}
