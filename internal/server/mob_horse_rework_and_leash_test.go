//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestMountedMobWaterBuoyancyAndSkeletonHorseSinks(t *testing.T) {
	s := newHopperTestServer(t)
	w := s.worldFor(world.DimensionOverworld)
	floor := hopperTestPad(t, s, 4, 4, 8)
	// 在 4, floor+1..floor+3 放置水柱。
	for dy := 1; dy <= 3; dy++ {
		w.SetBlock(4, floor+dy, 4, world.WaterBlock)
	}

	// 马/驴/骡/骆驼/僵尸马/骆驼尸壳在水中不下沉。
	for _, kind := range []mobKind{mobHorse, mobDonkey, mobMule, mobCamel, mobZombieHorse, mobCamelHusk} {
		if !mountedMobFloatsInWater(kind) {
			t.Errorf("mountedMobFloatsInWater(%v) = false, want true", kind)
		}
	}
	if mountedMobFloatsInWater(mobSkeletonHorse) {
		t.Fatal("mountedMobFloatsInWater(mobSkeletonHorse) = true, want false")
	}

	player := newOfflineTestSession(t, s, "WaterRider", 85, nil)

	horse := s.addMob(world.DimensionOverworld, mobHorse, 4.5, float64(floor+2), 4.5)
	skel := s.addMob(world.DimensionOverworld, mobSkeletonHorse, 4.5, float64(floor+2), 4.5)
	s.entityMu.Lock()
	horse.Passenger = player
	horseY0 := horse.Y
	tickMountedMobWaterBuoyancy(w, horse)
	horseY1 := horse.Y

	skel.Passenger = player
	skelY0 := skel.Y
	tickMountedMobWaterBuoyancy(w, skel)
	skelY1 := skel.Y
	s.entityMu.Unlock()

	if horseY1 < horseY0 {
		t.Fatalf("mounted horse sank in water: %.3f -> %.3f", horseY0, horseY1)
	}
	if skelY1 >= skelY0 {
		t.Fatalf("mounted skeleton_horse should sink in water: %.3f -> %.3f", skelY0, skelY1)
	}
}

func TestMobControlledNoPanicAndTamedHorseAvoidsHazards(t *testing.T) {
	s := newHopperTestServer(t)
	floor := hopperTestPad(t, s, 6, 6, 8)
	top := float64(floor + 1)

	// 被生物骑乘（控制）时不进入恐慌。
	horse, rider := s.spawnZombieHorseWithRider(world.DimensionOverworld, 6.5, top, 6.5)
	if horse == nil || rider == nil {
		t.Fatal("spawnZombieHorseWithRider returned nil")
	}
	player := newOfflineTestSession(t, s, "HitMount", 86, nil)
	player.setPlayerPosition(6.5, top, 8.0, 0, 0)
	s.handleAttack(player, horse.ID)

	s.entityMu.Lock()
	panicWithRider := horse.PanicTicks
	s.entityMu.Unlock()
	if panicWithRider > 0 {
		t.Fatalf("mob-controlled mount panicked: PanicTicks=%d, want 0", panicWithRider)
	}

	// 驯服马避开仙人掌与甜浆果丛，野生马不强制避开。
	tamedHorse := s.addMob(world.DimensionOverworld, mobHorse, 6.5, top, 6.5)
	wildHorse := s.addMob(world.DimensionOverworld, mobHorse, 6.5, top, 6.5)
	s.entityMu.Lock()
	tamedHorse.Tamed = true
	s.entityMu.Unlock()

	cactus := registry.BlockStateIDs["minecraft:cactus"]
	berry := registry.BlockStateIDs["minecraft:sweet_berry_bush"]
	if !s.mobAvoidsHazardBlock(tamedHorse, uint16(cactus)) {
		t.Fatal("tamed horse should avoid cactus")
	}
	if !s.mobAvoidsHazardBlock(tamedHorse, uint16(berry)) {
		t.Fatal("tamed horse should avoid sweet_berry_bush")
	}
	if s.mobAvoidsHazardBlock(wildHorse, uint16(cactus)) {
		t.Fatal("untamed horse should not trigger tamed-only hazard avoidance")
	}
}

func TestParrotImitatesNew12111MobsAndBatHalloweenRemoved(t *testing.T) {
	s := newHopperTestServer(t)

	cases := []struct {
		kind  mobKind
		sound string
	}{
		{mobZombieNautilus, "minecraft:entity.parrot.imitate.zombie_nautilus"},
		{mobZombieHorse, "minecraft:entity.parrot.imitate.zombie_horse"},
		{mobCamelHusk, "minecraft:entity.parrot.imitate.camel_husk"},
		{mobParched, "minecraft:entity.parrot.imitate.parched"},
	}
	for _, tc := range cases {
		sub := newHopperTestServer(t)
		parrot := sub.addMob(world.DimensionOverworld, mobParrot, 0.5, 64, 0.5)
		_ = sub.addMob(world.DimensionOverworld, tc.kind, 4.5, 64, 0.5)
		wantID, ok := registry.StaticEntryID("minecraft:sound_event", tc.sound)
		if !ok {
			t.Fatalf("missing sound event %s", tc.sound)
		}
		sub.entityMu.Lock()
		gotID, found := sub.parrotImitationSoundLocked(parrot)
		sub.entityMu.Unlock()
		if !found || gotID != wantID {
			t.Errorf("parrot imitation for %v: found=%v id=%d, want true/%d (%s)", tc.kind, found, gotID, wantID, tc.sound)
		}
	}

	// 蝙蝠 10/20–11/03 高刷期已移除：万圣节期间光照阈值与平日一致（均为 3）。
	if got := batSpawnLightThreshold(10, 31); got != 3 {
		t.Fatalf("batSpawnLightThreshold(10, 31) = %d, want 3 (Halloween boost removed)", got)
	}
	if got := batSpawnLightThreshold(6, 15); got != 3 {
		t.Fatalf("batSpawnLightThreshold(6, 15) = %d, want 3", got)
	}
	_ = s
}

func TestLeashTransferAntiInstantSnapKnotDropAndMobRiderBlock(t *testing.T) {
	s := newHopperTestServer(t)
	s.itemsEnabled = true
	s.worldAge.Store(100)
	floor := hopperTestPad(t, s, 8, 8, 12)
	top := float64(floor + 1)

	player := newOfflineTestSession(t, s, "LeashTester", 87, nil)
	player.setPlayerPosition(8.5, top, 9.5, 0, 0)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:lead", 4))

	// 1. MC-304212：被生物骑乘的骆驼尸壳不能拴绳。
	camel, _, _ := s.spawnCamelHuskWithRiders(world.DimensionOverworld, 8.5, top, 8.5)
	s.handleInteract(player, protocol.InteractDetails{TargetID: camel.ID, Action: protocol.InteractActionInteract, Hand: 0})
	s.entityMu.Lock()
	camelLeashed := camel.LeashHolderID != 0
	s.entityMu.Unlock()
	if camelLeashed {
		t.Fatal("MC-304212: mob-ridden camel_husk should NOT be leashable")
	}

	// 2. 拴住一只猪，然后潜行右键一只羊将拴绳转移到羊身上。
	pig := s.addMob(world.DimensionOverworld, mobPig, 8.5, top, 8.5)
	sheep := s.addMob(world.DimensionOverworld, mobSheep, 9.5, top, 8.5)
	s.handleInteract(player, protocol.InteractDetails{TargetID: pig.ID, Action: protocol.InteractActionInteract, Hand: 0})

	// 潜行空手右键羊：转移拴绳。
	player.inventory.Set(slot, item.Empty())
	player.sneaking = true
	s.handleInteract(player, protocol.InteractDetails{TargetID: sheep.ID, Action: protocol.InteractActionInteract, Hand: 0, Sneaking: true})
	player.sneaking = false

	s.entityMu.Lock()
	transferredToSheep := pig.LeashHolder == sheep.UUID && pig.LeashHolderID == sheep.ID
	// 3. 防秒断重拴：刚转移的同一 tick 即使拉开距离也不立刻断绳。
	pig.X = sheep.X + 15
	s.entityMu.Unlock()
	if !transferredToSheep {
		t.Fatal("sneak right-click on sheep should transfer pig's leash from player to sheep")
	}

	s.tickLeashes([]*session{player})
	s.entityMu.Lock()
	stillLeashedSameTick := pig.LeashHolder == sheep.UUID
	s.entityMu.Unlock()
	if !stillLeashedSameTick {
		t.Fatal("leash should NOT snap on the same tick it was attached/transferred")
	}

	// 推进 1 tick 后超过 10 格应断裂并掉落 1 根拴绳。
	s.worldAge.Add(1)
	s.tickLeashes([]*session{player})
	leadID, _ := registry.ItemID("minecraft:lead")
	s.entityMu.Lock()
	snappedAfterTick := pig.LeashHolderID == 0
	leadDrops := 0
	for _, it := range s.items {
		if it.Stack.ItemID == leadID {
			leadDrops += int(it.Stack.Count)
		}
	}
	s.entityMu.Unlock()
	if !snappedAfterTick || leadDrops < 1 {
		t.Fatalf("after 1 tick >10 blocks: snapped=%v leadDrops=%d, want true/>=1", snappedAfterTick, leadDrops)
	}
}
