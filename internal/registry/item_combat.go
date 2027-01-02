//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

// 物品攻击属性查询（minecraft:attribute_modifiers 的 attack_damage /
// attack_speed，见 item_components_generated.go 的 ItemCombatStats）。
//
// 原版玩家属性：attack_damage 基础值 1.0、attack_speed 基础值 4.0，
// 物品提供的是 add_value 修饰符，因此：
//
//	最终攻击伤害 = 1 + CombatStat.AttackDamage
//	最终攻击速度 = 4 + CombatStat.AttackSpeed
//
// 攻击冷却时长（tick）= 20 / 攻速。

const (
	// PlayerBaseAttackDamage 是玩家 attack_damage 属性的基础值（原版 1.0）。
	PlayerBaseAttackDamage = 1.0
	// PlayerBaseAttackSpeed 是玩家 attack_speed 属性的基础值（原版 4.0）。
	PlayerBaseAttackSpeed = 4.0
)

type itemCombatEntry struct {
	stat CombatStat
	ok   bool
}

var r2001ItemCombatTable = r2001BuildItemCombatTable()

func r2001BuildItemCombatTable() []itemCombatEntry {
	var maxID int32 = -1
	for name := range ItemCombatStats {
		id, ok := ItemIDs[name]
		if ok && id > maxID {
			maxID = id
		}
	}
	if maxID < 0 {
		return nil
	}
	table := make([]itemCombatEntry, maxID+1)
	for name, stat := range ItemCombatStats {
		id, ok := ItemIDs[name]
		if !ok || id < 0 {
			continue
		}
		table[id] = itemCombatEntry{stat: stat, ok: true}
	}
	return table
}

// ItemCombatStat 返回物品在主手提供的攻击属性修饰符数值；未收录时返回 false。
func ItemCombatStat(itemID int32) (CombatStat, bool) {
	if uint(itemID) >= uint(len(r2001ItemCombatTable)) {
		return CombatStat{}, false
	}
	entry := r2001ItemCombatTable[uint(itemID)]
	return entry.stat, entry.ok
}

// ItemAttackDamage 返回手持该物品时的 attack_damage 属性最终值
// （基础 1 加物品修饰符）。
func ItemAttackDamage(itemID int32) float32 {
	damage := float32(PlayerBaseAttackDamage)
	if stat, ok := ItemCombatStat(itemID); ok {
		damage += stat.AttackDamage
	}
	return damage
}

// ItemAttackSpeed 返回手持该物品时的 attack_speed 属性最终值
// （基础 4 加物品修饰符；空手为 4.0）。
func ItemAttackSpeed(itemID int32) float32 {
	speed := float32(PlayerBaseAttackSpeed)
	if stat, ok := ItemCombatStat(itemID); ok {
		speed += stat.AttackSpeed
	}
	return speed
}
