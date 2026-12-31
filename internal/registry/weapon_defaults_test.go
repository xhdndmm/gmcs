//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "testing"

func TestDefaultSpearWeaponProfiles(t *testing.T) {
	spears := []string{
		"minecraft:wooden_spear",
		"minecraft:stone_spear",
		"minecraft:copper_spear",
		"minecraft:iron_spear",
		"minecraft:golden_spear",
		"minecraft:diamond_spear",
		"minecraft:netherite_spear",
	}
	for _, name := range spears {
		id, err := ItemID(name)
		if err != nil {
			t.Fatalf("ItemID(%s): %v", name, err)
		}
		p, ok := DefaultSpearWeaponProfile(id)
		if !ok {
			t.Fatalf("DefaultSpearWeaponProfile(%s) missing", name)
		}
		if p.MinReach != 2.0 || p.MaxReach != 4.5 || p.HitboxMargin != 0.125 || p.MobFactor != 0.5 {
			t.Errorf("%s unexpected attack_range defaults: %+v", name, p)
		}
		if p.InteractVibrations {
			t.Errorf("%s should disable interact_vibrations", name)
		}
		if p.MinimumAttackCharge != 1.0 || p.DamageType != "minecraft:spear" {
			t.Errorf("%s unexpected charge/damage_type: %+v", name, p)
		}
		if p.ChargeDelayTicks <= 0 || p.DamageMultiplier <= 0 || p.ForwardMovement <= 0 {
			t.Errorf("%s unexpected kinetic_weapon defaults: %+v", name, p)
		}
	}
}
