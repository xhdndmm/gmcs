//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestCamelHuskDoubleRidersTameOnKillAndFoodTag(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 6, 6, 8)
	top := float64(floor + 1)

	// #camel_husk_food 标签包含兔子脚。
	rabbitFoot, err := registry.ItemID("minecraft:rabbit_foot")
	if err != nil {
		t.Fatalf("rabbit_foot item id: %v", err)
	}
	if mobFoodTag(mobCamelHusk) != "minecraft:camel_husk_food" {
		t.Fatalf("mobFoodTag(mobCamelHusk) = %q, want minecraft:camel_husk_food", mobFoodTag(mobCamelHusk))
	}
	if !registry.ItemInTag("minecraft:camel_husk_food", rabbitFoot) {
		t.Fatal("rabbit_foot should be in #minecraft:camel_husk_food")
	}

	// 自然生成双骑：前座持矛尸壳 + 后座持弓干尸。
	camel, husk, parched := s.spawnCamelHuskWithRiders(world.DimensionOverworld, 6.5, top, 6.5)
	if camel == nil || husk == nil || parched == nil {
		t.Fatal("spawnCamelHuskWithRiders returned nil")
	}
	s.entityMu.Lock()
	if len(camel.MobPassengers) != 2 {
		s.entityMu.Unlock()
		t.Fatalf("camel_husk passengers = %d, want 2", len(camel.MobPassengers))
	}
	if !isSpearStack(husk.Equipment[protocol.EquipmentMainHand]) {
		s.entityMu.Unlock()
		t.Fatal("camel_husk front rider (husk) should hold a spear")
	}
	bowID, _ := registry.ItemID("minecraft:bow")
	if parched.Equipment[protocol.EquipmentMainHand].ItemID != bowID {
		s.entityMu.Unlock()
		t.Fatal("camel_husk rear rider (parched) should hold a bow")
	}

	// 击杀第一名骑手后尚未全部清空，不提前驯服。
	env := &mobEnvironment{dim: world.DimensionOverworld, kind: husk.Kind, x: husk.X, z: husk.Z}
	s.damageMob(husk, 100, s.magicDamageTypeID, env)
	tamedAfterOne := camel.Tamed
	remainingAfterOne := len(camel.MobPassengers)

	// 击杀第二名骑手后，骆驼尸壳自动解绑并转为已驯服 + 持久化。
	env2 := &mobEnvironment{dim: world.DimensionOverworld, kind: parched.Kind, x: parched.X, z: parched.Z}
	s.damageMob(parched, 100, s.magicDamageTypeID, env2)
	tamedAfterBoth := camel.Tamed
	persistentAfterBoth := camel.PersistenceRequired
	remainingAfterBoth := len(camel.MobPassengers)
	s.entityMu.Unlock()

	if tamedAfterOne || remainingAfterOne != 1 {
		t.Fatalf("after killing 1 rider: tamed=%v remaining=%d, want false/1", tamedAfterOne, remainingAfterOne)
	}
	if !tamedAfterBoth || !persistentAfterBoth || remainingAfterBoth != 0 {
		t.Fatalf("after killing both riders: tamed=%v persistent=%v remaining=%d, want true/true/0",
			tamedAfterBoth, persistentAfterBoth, remainingAfterBoth)
	}
}

func TestParchedSurfaceLightZeroSunlightImmunityUndeadAndArmadillo(t *testing.T) {
	s := newHopperTestServer(t)
	s.worldAge.Store(6000) // 正午白天
	floor := hopperTestPad(t, s, 8, 8, 8)
	top := floor + 1
	w := s.worldFor(world.DimensionOverworld)

	// 干尸仅地表 0 方块光照生成（洞穴下方拒绝，地表有光源拒绝）。
	if !s.parchedCanSpawnAt(w, 8, top, 8) {
		t.Fatal("parchedCanSpawnAt should allow surface block with block light 0")
	}
	if s.parchedCanSpawnAt(w, 8, floor-2, 8) {
		t.Fatal("parchedCanSpawnAt should reject cave position below surface")
	}
	torchState, ok := registry.BlockStateIDs["minecraft:torch"]
	if !ok {
		t.Fatal("torch state missing")
	}
	w.SetBlock(8, top, 8, uint16(torchState))
	if s.parchedCanSpawnAt(w, 8, top, 8) {
		t.Fatal("parchedCanSpawnAt should reject surface position with non-zero block light")
	}

	// 干尸免疫阳光燃烧。
	if burnsInDaylight(mobParched) {
		t.Fatal("burnsInDaylight(mobParched) = true, want false")
	}
	parched := s.addMob(world.DimensionOverworld, mobParched, 8.5, float64(top), 8.5)
	armadillo := s.addMob(world.DimensionOverworld, mobArmadillo, 10.5, float64(top), 8.5)
	s.entityMu.Lock()
	s.tickMobEnvironment(w, parched)
	burned := parched.FireTicks > 0

	// 亡灵药水反转与中毒/生命恢复免疫。
	parched.Health = 10
	env := &mobEnvironment{dim: parched.Dim, kind: parched.Kind, x: parched.X, z: parched.Z}
	s.applyPotionEffectsToMobLocked(parched, []registry.PotionEffect{
		{ID: registry.MobEffectInstantHealth, Amplifier: 0, Duration: 1},
	}, env)
	hpAfterHeal := parched.Health
	s.applyPotionEffectsToMobLocked(parched, []registry.PotionEffect{
		{ID: registry.MobEffectInstantDamage, Amplifier: 0, Duration: 1},
	}, env)
	hpAfterHarm := parched.Health
	s.applyPotionEffectsToMobLocked(parched, []registry.PotionEffect{
		{ID: registry.MobEffectPoison, Amplifier: 0, Duration: 100},
		{ID: registry.MobEffectRegeneration, Amplifier: 0, Duration: 100},
	}, env)
	poisonActive := parched.Effects[registry.MobEffectPoison].active
	regenActive := parched.Effects[registry.MobEffectRegeneration].active

	// 干尸（属于 #minecraft:undead）激怒附近犰狳卷曲。
	threatened := s.armadilloThreatenedLocked(armadillo, nil)
	s.entityMu.Unlock()

	if burned {
		t.Fatal("parched should be immune to daylight burning")
	}
	if hpAfterHeal >= 10 {
		t.Fatalf("undead instant_health should damage parched: hp=%.1f", hpAfterHeal)
	}
	if hpAfterHarm <= hpAfterHeal {
		t.Fatalf("undead instant_damage should heal parched: before=%.1f after=%.1f", hpAfterHeal, hpAfterHarm)
	}
	if poisonActive || regenActive {
		t.Fatalf("undead parched should be immune to poison (%v) and regeneration (%v)", poisonActive, regenActive)
	}
	if !threatened {
		t.Fatal("parched (undead) should provoke nearby armadillo to roll up")
	}
}
