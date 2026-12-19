//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 蜂箱/蜂巢采集测试：满蜜（honey_level=5）时玻璃瓶取蜂蜜瓶、剪刀取 3 个蜜脾，
// 并重置 honey_level=0；蜂蜜未满时不消耗物品。

// beehiveTestBlock 放置一个 honey_level 指定的蜂巢，返回坐标与方块状态。
func beehiveTestBlock(t *testing.T, instance *Server, level string) ([3]int, uint16) {
	t.Helper()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX)+3, int(spawnY), int(spawnZ)
	state, ok := registry.BlockStateWithProps("minecraft:bee_nest", map[string]string{
		"facing": "north", "honey_level": level,
	})
	if !ok || !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("无法放置 honey_level=%s 的蜂巢", level)
	}
	return [3]int{x, y, z}, state
}

// TestBeeHiveBottleHarvest 验证满蜜蜂巢用玻璃瓶采集：槽位变成蜂蜜瓶、方块
// 重置为 honey_level=0。
func TestBeeHiveBottleHarvest(t *testing.T) {
	instance, player := newFishingUseServer(t, "BeeBottle")
	pos, _ := beehiveTestBlock(t, instance, "5")
	bottle := item.Stack{ItemID: mustItemID(t, "minecraft:glass_bottle"), Count: 1}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, bottle)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: pos[0], Y: pos[1], Z: pos[2], Direction: 1,
	})
	if got := player.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("采集后槽位 = %+v, want 蜂蜜瓶 ×1", got)
	} else if name, _ := registry.ItemName(got.ItemID); name != "minecraft:honey_bottle" {
		t.Fatalf("采集后物品 = %s, want minecraft:honey_bottle", name)
	}
	name, props, ok := registry.StateProps(instance.testWorld().BlockAt(pos[0], pos[1], pos[2]))
	if !ok || name != "minecraft:bee_nest" || props["honey_level"] != "0" {
		t.Fatalf("采集后方块 = %s %+v, want bee_nest honey_level=0", name, props)
	}
}

// TestBeeHiveShearsHarvest 验证满蜜蜂巢用剪刀采集：掉出 3 个蜜脾、剪刀损耗 1、
// 方块重置为 honey_level=0。
func TestBeeHiveShearsHarvest(t *testing.T) {
	instance, player := newFishingUseServer(t, "BeeShears")
	pos, _ := beehiveTestBlock(t, instance, "5")
	shears := item.Stack{ItemID: mustItemID(t, "minecraft:shears"), Count: 1}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, shears)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: pos[0], Y: pos[1], Z: pos[2], Direction: 1,
	})

	instance.entityMu.Lock()
	dropped := int32(0)
	for _, drop := range instance.items {
		if name, _ := registry.ItemName(drop.Stack.ItemID); name == "minecraft:honeycomb" {
			dropped += drop.Stack.Count
		}
	}
	instance.entityMu.Unlock()
	if dropped != 3 {
		t.Fatalf("蜜脾掉落 = %d, want 3", dropped)
	}
	if got := player.inventory.Get(slot).Damage; got != 1 {
		t.Fatalf("剪刀耐久损耗 = %d, want 1", got)
	}
	name, props, ok := registry.StateProps(instance.testWorld().BlockAt(pos[0], pos[1], pos[2]))
	if !ok || name != "minecraft:bee_nest" || props["honey_level"] != "0" {
		t.Fatalf("采集后方块 = %s %+v, want bee_nest honey_level=0", name, props)
	}
}

// TestBeeHiveNotFullDoesNothing 验证蜂蜜未满时两种采集都不生效。
func TestBeeHiveNotFullDoesNothing(t *testing.T) {
	instance, player := newFishingUseServer(t, "BeeEmpty")
	pos, _ := beehiveTestBlock(t, instance, "4")
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: mustItemID(t, "minecraft:glass_bottle"), Count: 1})
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: pos[0], Y: pos[1], Z: pos[2], Direction: 1,
	})
	if got := player.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("未满蜜时玻璃瓶被消耗：%+v", got)
	} else if name, _ := registry.ItemName(got.ItemID); name != "minecraft:glass_bottle" {
		t.Fatalf("未满蜜时槽位 = %s, want 玻璃瓶", name)
	}
	_, props, ok := registry.StateProps(instance.testWorld().BlockAt(pos[0], pos[1], pos[2]))
	if !ok || props["honey_level"] != "4" {
		t.Fatalf("未满蜜时 honey_level = %q, want 4", props["honey_level"])
	}
}

// newFishingUseServer 返回已加入的玩家和世界；用于不需要钓鱼池的方块交互测试。
func newFishingUseServer(t *testing.T, name string) (*Server, *session) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	setSessionWriter(player, &bytes.Buffer{})
	return instance, player
}
