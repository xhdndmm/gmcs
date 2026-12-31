//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/world"
)

func TestAdvancementMobKabobSpearChargeFiveMobs(t *testing.T) {
	s := newHopperTestServer(t)
	if err := s.registerAdvancementJSON("minecraft:adventure/spear_many_mobs", []byte(builtinAdvancementMobKabobJSON)); err != nil {
		t.Fatalf("registerAdvancementJSON(spear_many_mobs): %v", err)
	}
	adv, ok := s.advancementByID("minecraft:adventure/spear_many_mobs")
	if !ok {
		t.Fatal("minecraft:adventure/spear_many_mobs not found in advancement registry")
	}
	if adv.Parent != "minecraft:adventure/kill_a_mob" {
		t.Fatalf("Mob Kabob parent = %q, want minecraft:adventure/kill_a_mob", adv.Parent)
	}
	if adv.Display == nil || adv.Display.Icon.Item != "minecraft:iron_spear" || adv.Display.Frame != "goal" {
		t.Fatalf("Mob Kabob display mismatch: %+v", adv.Display)
	}

	floor := hopperTestPad(t, s, 4, 4, 10)
	top := float64(floor + 1)
	player := newOfflineTestSession(t, s, "KabobPlayer", 91, nil)
	player.setPlayerPosition(4.5, top, 4.5, 0, 0)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, testStack(t, "minecraft:iron_spear", 1))
	player.spearCharging = true
	player.spearSlot = slot
	player.spearItemID = player.inventory.Get(slot).ItemID
	player.spearStart = time.Now().Add(-1 * time.Second)
	s.worldAge.Store(100)

	// 先在前方放 4 只生物：单次冲锋命中 4 只不应触发 Mob Kabob。
	for i := 0; i < 4; i++ {
		s.addMob(world.DimensionOverworld, mobZombie, 4.5+float64(i-2)*0.15, top, 6.5+float64(i)*0.2)
	}
	hits1 := s.tickPlayerSpearCharge(player, 0, 0, 0.8)
	if hits1 != 4 {
		t.Fatalf("first spear charge hits = %d, want 4", hits1)
	}
	if s.advancementCompleted(player, "minecraft:adventure/spear_many_mobs") {
		t.Fatal("Mob Kabob should NOT complete after only 4 mobs hit")
	}

	// 同一次冲锋再命中第 5 只生物：完成 Mob Kabob。
	s.addMob(world.DimensionOverworld, mobZombie, 4.5, top, 7.3)
	s.worldAge.Add(1)
	hits2 := s.tickPlayerSpearCharge(player, 0, 0, 0.8)
	if hits2 != 1 {
		t.Fatalf("second tick spear charge hits = %d, want 1", hits2)
	}
	if !s.advancementCompleted(player, "minecraft:adventure/spear_many_mobs") {
		t.Fatal("Mob Kabob should complete after hitting 5 unique mobs in one spear charge")
	}
}
