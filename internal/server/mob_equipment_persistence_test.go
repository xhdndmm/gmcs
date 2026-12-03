//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestMobEquipmentPersistence 验证生物装备随 entities.json 保存并在重启后恢复。
func TestMobEquipmentPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := first.spawnPositionFor(world.DimensionOverworld)
	m := first.addMob(world.DimensionOverworld, mobZombie, x+1, y, z+1)
	helmet, _ := item.FromName("minecraft:iron_helmet", 1)
	sword, _ := item.FromName("minecraft:iron_sword", 1)
	m.Equipment[protocol.EquipmentHead] = helmet
	m.Equipment[protocol.EquipmentMainHand] = sword
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := first.testWorld().Close(); err != nil {
		t.Fatal(err)
	}
	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.testWorld().Close()
	second.entityMu.Lock()
	var got *mob
	for _, restored := range second.mobs {
		got = restored
	}
	second.entityMu.Unlock()
	if got == nil {
		t.Fatal("mob not restored")
	}
	if got.Equipment[protocol.EquipmentHead].ItemID != helmet.ItemID ||
		got.Equipment[protocol.EquipmentMainHand].ItemID != sword.ItemID {
		t.Fatalf("restored equipment = %+v", got.Equipment)
	}
}

// TestMobEquipmentDropsOnDeath 验证死亡时装备作为掉落物生成且只生成一次。
func TestMobEquipmentDropsOnDeath(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "EquipDrop")
	defer instance.testWorld().Close()
	m := instance.addMob(world.DimensionOverworld, mobZombie, 8, 30, 8)
	helmet, _ := item.FromName("minecraft:iron_helmet", 1)
	m.Equipment[protocol.EquipmentHead] = helmet
	instance.entityMu.Lock()
	m.Dead = true
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	count := 0
	for _, e := range instance.items {
		if name, ok := registry.ItemName(e.Stack.ItemID); ok && name == "minecraft:iron_helmet" {
			count++
		}
	}
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("helmet drops = %d, want 1", count)
	}
}
