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

// 哞菇剪取测试：成年哞菇被剪刀右键后掉落 5 个红蘑菇、剪刀损耗 1 点，
// 并在原位置转换为牛（原版 Mooshroom.shear 的 convertTo 语义）。

// mushroomDropCountLocked 统计掉落物中的红蘑菇数量；调用方需持有 entityMu。
func mushroomDropCountLocked(instance *Server) int32 {
	count := int32(0)
	for _, dropped := range instance.items {
		if name, _ := registry.ItemName(dropped.Stack.ItemID); name == "minecraft:red_mushroom" {
			count += dropped.Stack.Count
		}
	}
	return count
}

// TestShearMooshroomDropsMushroomsAndConvertsCow 验证 5 个红蘑菇、哞菇被
// 牛替换（沿用自定义名与位置）以及剪刀损耗 1 点。
func TestShearMooshroomDropsMushroomsAndConvertsCow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "MooshroomShear")
	player := activeSession(t, instance, "MooshroomShear")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	mooshroom := instance.addMob(world.DimensionOverworld, mobMooshroom, x+2, y, z)
	if mooshroom == nil {
		t.Fatal("生成哞菇失败")
	}
	instance.entityMu.Lock()
	mooshroom.Baby = false
	mooshroom.AgeTicks = 0
	mooshroom.CustomName = "Bessie"
	mooshroom.CustomNameVisible = true
	targetID, mooshroomX, mooshroomZ := mooshroom.ID, mooshroom.X, mooshroom.Z
	instance.entityMu.Unlock()

	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, shears)

	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})

	instance.entityMu.Lock()
	_, mooshroomRemains := instance.mobs[targetID]
	mushrooms := mushroomDropCountLocked(instance)
	namedCows := 0
	cowNameVisible := false
	var cowX, cowZ float64
	for _, m := range instance.mobs {
		if m.Kind != mobCow || m.CustomName != "Bessie" {
			continue
		}
		namedCows++
		cowNameVisible = m.CustomNameVisible
		cowX, cowZ = m.X, m.Z
	}
	instance.entityMu.Unlock()

	if mushrooms != 5 {
		t.Fatalf("红蘑菇掉落 = %d, want 5", mushrooms)
	}
	if mooshroomRemains {
		t.Fatal("剪切后哞菇仍在实体表中")
	}
	if namedCows != 1 {
		t.Fatalf("同位置同名牛数量 = %d, want 1", namedCows)
	}
	if !cowNameVisible {
		t.Fatal("牛未继承自定义名可见标记")
	}
	if cowX != mooshroomX || cowZ != mooshroomZ {
		t.Fatalf("牛位置 = (%v, %v), want (%v, %v)", cowX, cowZ, mooshroomX, mooshroomZ)
	}
	if got := player.inventory.Get(slot).Damage; got != 1 {
		t.Fatalf("剪刀耐久损耗 = %d, want 1", got)
	}
}

// TestShearMooshroomBabyNoOp 验证幼年哞菇不能被剪取。
func TestShearMooshroomBabyNoOp(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "MooshroomBaby")
	player := activeSession(t, instance, "MooshroomBaby")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	baby := instance.addMob(world.DimensionOverworld, mobMooshroom, x+2, y, z)
	if baby == nil {
		t.Fatal("生成哞菇失败")
	}
	instance.entityMu.Lock()
	baby.Baby = true
	baby.AgeTicks = mobBabyGrowTicks
	targetID := baby.ID
	instance.entityMu.Unlock()

	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, shears)

	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})

	instance.entityMu.Lock()
	_, remains := instance.mobs[targetID]
	mushrooms := mushroomDropCountLocked(instance)
	instance.entityMu.Unlock()
	if !remains {
		t.Fatal("幼年哞菇被剪取移除")
	}
	if mushrooms != 0 {
		t.Fatalf("幼年哞菇掉落红蘑菇 = %d, want 0", mushrooms)
	}
	if got := player.inventory.Get(slot).Damage; got != 0 {
		t.Fatalf("幼年哞菇损耗剪刀耐久 = %d, want 0", got)
	}
}

// TestShearMooshroomWithoutShearsNoOp 验证手持非剪刀物品时不转换也不掉落。
func TestShearMooshroomWithoutShearsNoOp(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "MooshroomNoShear")
	player := activeSession(t, instance, "MooshroomNoShear")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	mooshroom := instance.addMob(world.DimensionOverworld, mobMooshroom, x+2, y, z)
	if mooshroom == nil {
		t.Fatal("生成哞菇失败")
	}
	instance.entityMu.Lock()
	mooshroom.Baby = false
	mooshroom.AgeTicks = 0
	targetID := mooshroom.ID
	cowsBefore := 0
	for _, m := range instance.mobs {
		if m.Kind == mobCow {
			cowsBefore++
		}
	}
	instance.entityMu.Unlock()

	stick, err := item.FromName("minecraft:stick", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, stick)

	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: targetID, Action: protocol.InteractActionInteract, Hand: 0,
	})

	instance.entityMu.Lock()
	_, remains := instance.mobs[targetID]
	mushrooms := mushroomDropCountLocked(instance)
	cowsAfter := 0
	for _, m := range instance.mobs {
		if m.Kind == mobCow {
			cowsAfter++
		}
	}
	instance.entityMu.Unlock()
	if !remains {
		t.Fatal("手持非剪刀物品时哞菇被移除")
	}
	if mushrooms != 0 {
		t.Fatalf("手持非剪刀物品掉落红蘑菇 = %d, want 0", mushrooms)
	}
	if cowsAfter != cowsBefore {
		t.Fatalf("手持非剪刀物品生成牛 %d 只, want 0", cowsAfter-cowsBefore)
	}
	if got := player.inventory.Get(slot).Damage; got != 0 {
		t.Fatalf("木棍耐久损耗 = %d, want 0", got)
	}
}
