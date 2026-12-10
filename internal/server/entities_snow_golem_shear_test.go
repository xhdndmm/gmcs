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

// 雪傀儡剪南瓜测试：默认戴雕刻南瓜，右键剪刀取下头部并掉出雕刻南瓜，
// 剪刀损耗 1 点；再次剪不再掉落。

// TestSnowGolemWearsCarvedPumpkin 验证生成时头部装备是雕刻南瓜。
func TestSnowGolemWearsCarvedPumpkin(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SnowHead")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	golem := instance.addMob(world.DimensionOverworld, mobSnowGolem, x+2, y, z)
	if golem == nil {
		t.Fatal("生成雪傀儡失败")
	}
	instance.entityMu.Lock()
	head := golem.Equipment[protocol.EquipmentHead]
	instance.entityMu.Unlock()
	if name, _ := registry.ItemName(head.ItemID); name != "minecraft:carved_pumpkin" {
		t.Fatalf("雪傀儡头部 = %s, want carved_pumpkin", name)
	}
}

// TestShearSnowGolemDropsPumpkin 验证剪刀取下南瓜并只掉落一次。
func TestShearSnowGolemDropsPumpkin(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SnowShear")
	player := activeSession(t, instance, "SnowShear")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	golem := instance.addMob(world.DimensionOverworld, mobSnowGolem, x+2, y, z)
	if golem == nil {
		t.Fatal("生成雪傀儡失败")
	}
	shears, err := item.FromName("minecraft:shears", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, shears)

	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: golem.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})

	instance.entityMu.Lock()
	head := golem.Equipment[protocol.EquipmentHead]
	pumpkins := int32(0)
	for _, dropped := range instance.items {
		if name, _ := registry.ItemName(dropped.Stack.ItemID); name == "minecraft:carved_pumpkin" {
			pumpkins += dropped.Stack.Count
		}
	}
	instance.entityMu.Unlock()
	if !head.IsEmpty() {
		t.Fatalf("剪切后头部仍为 %+v, want 空", head)
	}
	if pumpkins != 1 {
		t.Fatalf("雕刻南瓜掉落 = %d, want 1", pumpkins)
	}
	if got := player.inventory.Get(slot).Damage; got != 1 {
		t.Fatalf("剪刀耐久损耗 = %d, want 1", got)
	}

	// 第二次右键：已无南瓜，不应再掉落或损耗耐久。
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: golem.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	instance.entityMu.Lock()
	pumpkins = 0
	for _, dropped := range instance.items {
		if name, _ := registry.ItemName(dropped.Stack.ItemID); name == "minecraft:carved_pumpkin" {
			pumpkins += dropped.Stack.Count
		}
	}
	instance.entityMu.Unlock()
	if pumpkins != 1 {
		t.Fatalf("第二次剪切后南瓜掉落 = %d, want 仍为 1", pumpkins)
	}
	if got := player.inventory.Get(slot).Damage; got != 1 {
		t.Fatalf("第二次剪切后剪刀耐久 = %d, want 1", got)
	}
}
