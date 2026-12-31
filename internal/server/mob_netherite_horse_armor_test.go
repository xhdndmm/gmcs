//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestNetheriteHorseArmorDamageReduction(t *testing.T) {
	s := newHopperTestServer(t)
	m := s.addMob(world.DimensionOverworld, mobHorse, 0.5, 64, 0.5)
	if m == nil {
		t.Fatal("addMob(mobHorse) returned nil")
	}
	armor := testStack(t, "minecraft:netherite_horse_armor", 1)

	s.entityMu.Lock()
	m.Equipment[protocol.EquipmentBody] = armor
	m.Health = 30
	gotArmor, gotToughness := mobArmorValues(m)
	if gotArmor != 19 || gotToughness != 3 {
		s.entityMu.Unlock()
		t.Fatalf("mobArmorValues = (%.1f, %.1f), want (19, 3)", gotArmor, gotToughness)
	}

	var env mobEnvironment
	// 10 点普通攻击伤害经 19 护甲 + 3 韧性减免。
	wantReduced := damageAfterArmor(10, 19, 3)
	if !s.damageMob(m, 10, s.mobAttackDamageTypeID, &env) {
		s.entityMu.Unlock()
		t.Fatal("damageMob returned false")
	}
	gotDamage := 30 - m.Health
	if math.Abs(float64(gotDamage-wantReduced)) > 1e-4 {
		s.entityMu.Unlock()
		t.Fatalf("horse took %.5f damage with netherite horse armor, want %.5f", gotDamage, wantReduced)
	}

	// 穿透护甲伤害（摔落）不经过马铠减伤。
	m.HurtCooldown = 0
	hpBeforeFall := m.Health
	if !s.damageMob(m, 4, s.fallDamageTypeID, &env) {
		s.entityMu.Unlock()
		t.Fatal("fall damageMob returned false")
	}
	if math.Abs(float64((hpBeforeFall-m.Health)-4)) > 1e-4 {
		s.entityMu.Unlock()
		t.Fatalf("fall damage = %.5f, want 4.0 (bypasses_armor)", hpBeforeFall-m.Health)
	}
	s.entityMu.Unlock()
}

func TestNetheriteItemsFireAndLavaImmunity(t *testing.T) {
	s := newHopperTestServer(t)
	lavaState := mustBlockState(t, "minecraft:lava")
	fireState := mustBlockState(t, "minecraft:fire")
	soulFireState := mustBlockState(t, "minecraft:soul_fire")
	cactusState := mustBlockState(t, "minecraft:cactus")

	fireImmune := []string{
		"minecraft:netherite_horse_armor",
		"minecraft:netherite_spear",
		"minecraft:netherite_nautilus_armor",
		"minecraft:netherite_ingot",
	}
	for _, name := range fireImmune {
		st := testStack(t, name, 1)
		if !itemFireResistant(st) {
			t.Errorf("itemFireResistant(%s) = false, want true", name)
		}
		if s.itemDestroyedByHazard(lavaState, st) {
			t.Errorf("%s should survive lava", name)
		}
		if s.itemDestroyedByHazard(fireState, st) {
			t.Errorf("%s should survive fire", name)
		}
		if s.itemDestroyedByHazard(soulFireState, st) {
			t.Errorf("%s should survive soul_fire", name)
		}
		if !s.itemDestroyedByHazard(cactusState, st) {
			t.Errorf("%s should still be destroyed by cactus", name)
		}
	}

	flammable := testStack(t, "minecraft:diamond_horse_armor", 1)
	if itemFireResistant(flammable) {
		t.Fatal("diamond_horse_armor should not be fire resistant")
	}
	if !s.itemDestroyedByHazard(lavaState, flammable) || !s.itemDestroyedByHazard(fireState, flammable) {
		t.Fatal("diamond_horse_armor should be destroyed by lava and fire")
	}

	// 验证 tickItems 实际跳过下界合金马铠的岩浆销毁，而销毁钻石马铠。
	s.worldFor(world.DimensionOverworld).SetBlock(2, 64, 2, lavaState)
	netheriteID := s.spawnItem(world.DimensionOverworld, testStack(t, "minecraft:netherite_horse_armor", 1), 2.5, 64.2, 2.5, 0, 0, 0, 0)
	diamondID := s.spawnItem(world.DimensionOverworld, flammable, 2.5, 64.2, 2.5, 0, 0, 0, 0)
	s.tickItems(nil)

	s.entityMu.Lock()
	_, netheriteAlive := s.items[netheriteID.ID]
	_, diamondAlive := s.items[diamondID.ID]
	s.entityMu.Unlock()
	if !netheriteAlive {
		t.Fatal("netherite_horse_armor item entity was destroyed in lava")
	}
	if diamondAlive {
		t.Fatal("diamond_horse_armor item entity survived lava")
	}
}

func TestSmithingTransformNetheriteHorseArmorAndSpear(t *testing.T) {
	template := testStack(t, "minecraft:netherite_upgrade_smithing_template", 1)
	ingot := testStack(t, "minecraft:netherite_ingot", 1)

	cases := []struct {
		baseName   string
		resultName string
	}{
		{"minecraft:diamond_horse_armor", "minecraft:netherite_horse_armor"},
		{"minecraft:diamond_spear", "minecraft:netherite_spear"},
	}
	for _, tc := range cases {
		base := testStack(t, tc.baseName, 1)
		recipe, ok := registry.MatchSmithing(template.ItemID, base.ItemID, ingot.ItemID)
		if !ok {
			t.Fatalf("MatchSmithing(%s) returned ok=false", tc.baseName)
		}
		wantID, err := registry.ItemID(tc.resultName)
		if err != nil {
			t.Fatalf("ItemID(%s): %v", tc.resultName, err)
		}
		if recipe.Result != wantID || recipe.ResultCount != 1 {
			t.Fatalf("MatchSmithing(%s) = (%d,%d), want (%d,1)", tc.baseName, recipe.Result, recipe.ResultCount, wantID)
		}
	}
}
