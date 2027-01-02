//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

// SpearWeaponProfile 保存 1.21.11 七种材料长矛的默认武器数据组件参数，
// 供长矛刺击（Jab）、冲锋（Charge）、攻击距离、伤害类型与幽匿振动抑制共用。
type SpearWeaponProfile struct {
	MinReach             float32
	MaxReach             float32
	MinCreativeReach     float32
	MaxCreativeReach     float32
	HitboxMargin         float32
	MobFactor            float32
	MinimumAttackCharge  float32
	DamageType           string
	SwingDuration        int32
	CanSprintWhileUsing  bool
	InteractVibrations   bool
	UseSpeedMultiplier   float32
	PiercingKnockback    bool
	PiercingDismounts    bool
	ContactCooldownTicks int32
	ChargeDelayTicks     int32
	DismountMaxTicks     int32
	DismountMinSpeed     float32
	KnockbackMaxTicks    int32
	KnockbackMinSpeed    float32
	DamageMaxTicks       int32
	DamageMinRelSpeed    float32
	ForwardMovement      float32
	DamageMultiplier     float32
}

// spearWeaponProfilesByItem 按 1.21.11 原版材质分档定义七种长矛的默认武器组件参数。
// 延迟（DelayTicks）、冷却/挥动时长、下马/击退/伤害窗口与伤害倍率按材质递增。
var spearWeaponProfilesByItem = map[string]SpearWeaponProfile{
	"minecraft:wooden_spear": {
		MinReach: 2.0, MaxReach: 4.5, MinCreativeReach: 2.0, MaxCreativeReach: 4.5,
		HitboxMargin: 0.125, MobFactor: 0.5,
		MinimumAttackCharge: 1.0, DamageType: "minecraft:spear", SwingDuration: 13,
		CanSprintWhileUsing: false, InteractVibrations: false, UseSpeedMultiplier: 1.0,
		PiercingKnockback: true, PiercingDismounts: false,
		ContactCooldownTicks: 10, ChargeDelayTicks: 15,
		DismountMaxTicks: 100, DismountMinSpeed: 14.0,
		KnockbackMaxTicks: 160, KnockbackMinSpeed: 5.1,
		DamageMaxTicks: 240, DamageMinRelSpeed: 4.6,
		ForwardMovement: 0.38, DamageMultiplier: 0.7,
	},
	"minecraft:stone_spear": {
		MinReach: 2.0, MaxReach: 4.5, MinCreativeReach: 2.0, MaxCreativeReach: 4.5,
		HitboxMargin: 0.125, MobFactor: 0.5,
		MinimumAttackCharge: 1.0, DamageType: "minecraft:spear", SwingDuration: 15,
		CanSprintWhileUsing: false, InteractVibrations: false, UseSpeedMultiplier: 1.0,
		PiercingKnockback: true, PiercingDismounts: false,
		ContactCooldownTicks: 10, ChargeDelayTicks: 14,
		DismountMaxTicks: 90, DismountMinSpeed: 10.0,
		KnockbackMaxTicks: 145, KnockbackMinSpeed: 5.1,
		DamageMaxTicks: 215, DamageMinRelSpeed: 4.6,
		ForwardMovement: 0.38, DamageMultiplier: 0.82,
	},
	"minecraft:copper_spear": {
		MinReach: 2.0, MaxReach: 4.5, MinCreativeReach: 2.0, MaxCreativeReach: 4.5,
		HitboxMargin: 0.125, MobFactor: 0.5,
		MinimumAttackCharge: 1.0, DamageType: "minecraft:spear", SwingDuration: 17,
		CanSprintWhileUsing: false, InteractVibrations: false, UseSpeedMultiplier: 1.0,
		PiercingKnockback: true, PiercingDismounts: false,
		ContactCooldownTicks: 10, ChargeDelayTicks: 13,
		DismountMaxTicks: 80, DismountMinSpeed: 9.0,
		KnockbackMaxTicks: 135, KnockbackMinSpeed: 5.1,
		DamageMaxTicks: 200, DamageMinRelSpeed: 4.6,
		ForwardMovement: 0.38, DamageMultiplier: 0.82,
	},
	"minecraft:iron_spear": {
		MinReach: 2.0, MaxReach: 4.5, MinCreativeReach: 2.0, MaxCreativeReach: 4.5,
		HitboxMargin: 0.125, MobFactor: 0.5,
		MinimumAttackCharge: 1.0, DamageType: "minecraft:spear", SwingDuration: 19,
		CanSprintWhileUsing: false, InteractVibrations: false, UseSpeedMultiplier: 1.0,
		PiercingKnockback: true, PiercingDismounts: false,
		ContactCooldownTicks: 10, ChargeDelayTicks: 12,
		DismountMaxTicks: 70, DismountMinSpeed: 8.0,
		KnockbackMaxTicks: 120, KnockbackMinSpeed: 5.1,
		DamageMaxTicks: 185, DamageMinRelSpeed: 4.6,
		ForwardMovement: 0.38, DamageMultiplier: 0.95,
	},
	"minecraft:golden_spear": {
		MinReach: 2.0, MaxReach: 4.5, MinCreativeReach: 2.0, MaxCreativeReach: 4.5,
		HitboxMargin: 0.125, MobFactor: 0.5,
		MinimumAttackCharge: 1.0, DamageType: "minecraft:spear", SwingDuration: 19,
		CanSprintWhileUsing: false, InteractVibrations: false, UseSpeedMultiplier: 1.0,
		PiercingKnockback: true, PiercingDismounts: false,
		ContactCooldownTicks: 10, ChargeDelayTicks: 14,
		DismountMaxTicks: 70, DismountMinSpeed: 10.0,
		KnockbackMaxTicks: 130, KnockbackMinSpeed: 5.1,
		DamageMaxTicks: 195, DamageMinRelSpeed: 4.6,
		ForwardMovement: 0.38, DamageMultiplier: 0.7,
	},
	"minecraft:diamond_spear": {
		MinReach: 2.0, MaxReach: 4.5, MinCreativeReach: 2.0, MaxCreativeReach: 4.5,
		HitboxMargin: 0.125, MobFactor: 0.5,
		MinimumAttackCharge: 1.0, DamageType: "minecraft:spear", SwingDuration: 21,
		CanSprintWhileUsing: false, InteractVibrations: false, UseSpeedMultiplier: 1.0,
		PiercingKnockback: true, PiercingDismounts: false,
		ContactCooldownTicks: 10, ChargeDelayTicks: 10,
		DismountMaxTicks: 60, DismountMinSpeed: 7.5,
		KnockbackMaxTicks: 105, KnockbackMinSpeed: 5.1,
		DamageMaxTicks: 165, DamageMinRelSpeed: 4.6,
		ForwardMovement: 0.38, DamageMultiplier: 1.075,
	},
	"minecraft:netherite_spear": {
		MinReach: 2.0, MaxReach: 4.5, MinCreativeReach: 2.0, MaxCreativeReach: 4.5,
		HitboxMargin: 0.125, MobFactor: 0.5,
		MinimumAttackCharge: 1.0, DamageType: "minecraft:spear", SwingDuration: 23,
		CanSprintWhileUsing: false, InteractVibrations: false, UseSpeedMultiplier: 1.0,
		PiercingKnockback: true, PiercingDismounts: false,
		ContactCooldownTicks: 10, ChargeDelayTicks: 8,
		DismountMaxTicks: 50, DismountMinSpeed: 7.0,
		KnockbackMaxTicks: 90, KnockbackMinSpeed: 5.1,
		DamageMaxTicks: 145, DamageMinRelSpeed: 4.6,
		ForwardMovement: 0.38, DamageMultiplier: 1.2,
	},
}

type spearWeaponTable struct {
	minID   int32
	entries []spearWeaponEntry
}

type spearWeaponEntry struct {
	profile SpearWeaponProfile
	ok      bool
}

var r1901SpearWeaponTable = func() spearWeaponTable {
	var minID, maxID int32
	first := true
	for name := range spearWeaponProfilesByItem {
		id, ok := ItemIDs[name]
		if !ok {
			continue
		}
		if first {
			minID, maxID = id, id
			first = false
			continue
		}
		if id < minID {
			minID = id
		}
		if id > maxID {
			maxID = id
		}
	}
	if first {
		return spearWeaponTable{}
	}
	entries := make([]spearWeaponEntry, maxID-minID+1)
	for name, profile := range spearWeaponProfilesByItem {
		id, ok := ItemIDs[name]
		if !ok {
			continue
		}
		entries[id-minID] = spearWeaponEntry{profile: profile, ok: true}
	}
	return spearWeaponTable{minID: minID, entries: entries}
}()

// DefaultSpearWeaponProfile 返回长矛物品的默认武器数据组件配置。
func DefaultSpearWeaponProfile(itemID int32) (SpearWeaponProfile, bool) {
	idx := uint32(itemID - r1901SpearWeaponTable.minID)
	if idx >= uint32(len(r1901SpearWeaponTable.entries)) {
		return SpearWeaponProfile{}, false
	}
	entry := r1901SpearWeaponTable.entries[idx]
	return entry.profile, entry.ok
}
