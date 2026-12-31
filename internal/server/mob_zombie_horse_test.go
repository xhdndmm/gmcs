//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"slices"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestZombieHorseStatsRandomSpeedJumpAndBiomeSpawn(t *testing.T) {
	s := newHopperTestServer(t)
	zh := s.addMob(world.DimensionOverworld, mobZombieHorse, 0.5, 64, 0.5)
	if zh == nil {
		t.Fatal("addMob(mobZombieHorse) returned nil")
	}
	if mobKinds[mobZombieHorse].health != 25 || zh.Health != 25 {
		t.Fatalf("zombie_horse health = %.1f (kind %.1f), want 25", zh.Health, mobKinds[mobZombieHorse].health)
	}
	if zh.HorseJumpStrength < 0.5 || zh.HorseJumpStrength > 0.7+1e-6 {
		t.Fatalf("zombie_horse jump strength = %.4f, want [0.5, 0.7]", zh.HorseJumpStrength)
	}
	if zh.HorseSpeed < 0.175 || zh.HorseSpeed > 0.25+1e-6 {
		t.Fatalf("zombie_horse speed = %.4f, want [0.175, 0.25]", zh.HorseSpeed)
	}

	// 验证平原与热带草原敌对刷怪池包含僵尸马。
	for _, biome := range []string{"minecraft:plains", "minecraft:sunflower_plains", "minecraft:savanna", "minecraft:savanna_plateau"} {
		if !slices.Contains(biomeHostileMobs[biome], mobZombieHorse) {
			t.Errorf("biomeHostileMobs[%s] missing mobZombieHorse", biome)
		}
	}

	// 验证自然生成携带持矛僵尸骑手。
	horse, rider := s.spawnZombieHorseWithRider(world.DimensionOverworld, 2.5, 64, 2.5)
	if horse == nil || rider == nil {
		t.Fatal("spawnZombieHorseWithRider returned nil")
	}
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	if len(horse.MobPassengers) != 1 || horse.MobPassengers[0].ID != rider.ID || rider.PassengerParentID != horse.ID {
		t.Fatalf("zombie horse rider binding broken: passengers=%v parent=%d", horse.MobPassengers, rider.PassengerParentID)
	}
	if !isSpearStack(rider.Equipment[protocol.EquipmentMainHand]) {
		t.Fatal("zombie horse rider should hold a spear")
	}
}

func TestZombieHorseSunlightBurnAndArmorProtection(t *testing.T) {
	s := newHopperTestServer(t)
	s.worldAge.Store(6000) // 正午白天
	floor := hopperTestPad(t, s, 4, 4, 6)
	top := float64(floor + 1)

	zh := s.addMob(world.DimensionOverworld, mobZombieHorse, 4.5, top, 4.5)
	if zh == nil {
		t.Fatal("failed to spawn zombie horse")
	}
	if !burnsInDaylight(mobZombieHorse) {
		t.Fatal("burnsInDaylight(mobZombieHorse) = false, want true")
	}
	s.entityMu.Lock()
	s.tickMobEnvironment(s.worldFor(world.DimensionOverworld), zh)
	burnedUnarmored := zh.FireTicks > 0

	// 穿马铠后免晒。
	zh.FireTicks = 0
	zh.Equipment[protocol.EquipmentBody] = testStack(t, "minecraft:iron_horse_armor", 1)
	s.tickMobEnvironment(s.worldFor(world.DimensionOverworld), zh)
	burnedArmored := zh.FireTicks > 0
	s.entityMu.Unlock()

	if !burnedUnarmored {
		t.Fatal("unarmored zombie_horse should burn in sunlight")
	}
	if burnedArmored {
		t.Fatal("armored zombie_horse should NOT burn in sunlight")
	}
}

func TestZombieHorseRedMushroomHealTemptPersistenceAndLoot(t *testing.T) {
	s := newHopperTestServer(t)
	s.itemsEnabled = true
	floor := hopperTestPad(t, s, 6, 6, 8)
	top := float64(floor + 1)

	redMushroom := testStack(t, "minecraft:red_mushroom", 2)
	if !mobAcceptsFood(mobZombieHorse, redMushroom) {
		t.Fatal("mobAcceptsFood(mobZombieHorse, red_mushroom) = false, want true")
	}

	zh := s.addMob(world.DimensionOverworld, mobZombieHorse, 6.5, top, 6.5)
	s.entityMu.Lock()
	zh.Health = 18
	zh.PersistenceRequired = false
	s.entityMu.Unlock()

	player := newOfflineTestSession(t, s, "ZHInteract", 81, nil)
	player.setPlayerPosition(6.5, top, 7.5, 0, 0)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, redMushroom)

	s.handleInteract(player, protocol.InteractDetails{TargetID: zh.ID, Action: protocol.InteractActionInteract, Hand: 0})

	s.entityMu.Lock()
	hpAfter := zh.Health
	persistent := zh.PersistenceRequired
	s.entityMu.Unlock()
	if hpAfter != 21 {
		t.Fatalf("zombie_horse health after red_mushroom = %.1f, want 21", hpAfter)
	}
	if !persistent {
		t.Fatal("zombie_horse should become persistent after player interaction")
	}
	if got := player.inventory.Get(slot).Count; got != 1 {
		t.Fatalf("red_mushroom count = %d, want 1", got)
	}

	// 验证击杀掉落 2–3 腐肉。
	s.dropMobLoot(mobZombieHorse, world.DimensionOverworld, 6.5, top, 6.5, 0, false, true)
	rottenID, _ := registry.ItemID("minecraft:rotten_flesh")
	s.entityMu.Lock()
	var totalRotten int32
	for _, it := range s.items {
		if it.Stack.ItemID == rottenID {
			totalRotten += it.Stack.Count
		}
	}
	s.entityMu.Unlock()
	if totalRotten < 2 || totalRotten > 3 {
		t.Fatalf("zombie_horse rotten_flesh drop = %d, want 2..3", totalRotten)
	}
}

func TestZombieHorseLeashAfterRiderRemoved(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 8, 8, 8)
	top := float64(floor + 1)

	horse, rider := s.spawnZombieHorseWithRider(world.DimensionOverworld, 8.5, top, 8.5)
	if horse == nil || rider == nil {
		t.Fatal("spawnZombieHorseWithRider returned nil")
	}

	player := newOfflineTestSession(t, s, "ZHLeash", 82, nil)
	player.setPlayerPosition(8.5, top, 9.5, 0, 0)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:lead", 2))

	// 有骑手时不能拴绳。
	s.handleInteract(player, protocol.InteractDetails{TargetID: horse.ID, Action: protocol.InteractActionInteract, Hand: 0})
	s.entityMu.Lock()
	leashedWithRider := horse.LeashHolderID != 0
	// 移除骑手。
	horse.MobPassengers = nil
	rider.PassengerParentID = 0
	s.entityMu.Unlock()
	if leashedWithRider {
		t.Fatal("zombie_horse should NOT be leashable while ridden by a mob")
	}

	// 移除骑手后可正常拴绳并转持久化。
	s.handleInteract(player, protocol.InteractDetails{TargetID: horse.ID, Action: protocol.InteractActionInteract, Hand: 0})
	s.entityMu.Lock()
	leashedAfter := horse.LeashHolderID == player.entityID
	persistent := horse.PersistenceRequired
	s.entityMu.Unlock()
	if !leashedAfter {
		t.Fatal("zombie_horse should be leashable after rider is removed")
	}
	if !persistent {
		t.Fatal("zombie_horse should become persistent after being leashed")
	}
}
