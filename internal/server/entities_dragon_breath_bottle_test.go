//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 用玻璃瓶收集龙息云测试：云内右键玻璃瓶得到龙之吐息，云半径减少 1；
// 云外/异维度不采集，云半径降到 0 时从龙身移除。

// TestCollectDragonBreathWithGlassBottle 验证云内玻璃瓶被替换为龙之吐息。
func TestCollectDragonBreathWithGlassBottle(t *testing.T) {
	instance := &Server{}
	player := &session{server: instance, writer: &bytes.Buffer{}}
	player.setPlayerPosition(0.5, 70, 0.5, 0, 0)
	player.setDimension(world.DimensionEnd)
	player.inventory.Set(0, item.Stack{ItemID: mustItemID(t, "minecraft:glass_bottle"), Count: 1})
	cloud := &dragonBreathCloud{
		dim: world.DimensionEnd, x: 0.5, y: 70, z: 0.5,
		radius: dragonBreathCloudRadius, remaining: dragonBreathCloudDuration,
		nextTick: dragonBreathInterval, ownerID: 9,
	}
	instance.dragon = &dragonEntity{ID: 9, Dim: world.DimensionEnd, BreathClouds: []*dragonBreathCloud{cloud}}

	instance.handleUseItem(player, 0)

	if got := player.inventory.Get(0); got.Count != 1 {
		t.Fatalf("采集后槽位 = %+v, want 1 个龙之吐息", got)
	} else if name, _ := registry.ItemName(got.ItemID); name != "minecraft:dragon_breath" {
		t.Fatalf("采集后物品 = %s, want minecraft:dragon_breath", name)
	}
	if len(instance.dragon.BreathClouds) != 1 {
		t.Fatalf("半径 %.1f 的云被错误移除", dragonBreathCloudRadius)
	}
	if got := instance.dragon.BreathClouds[0].radius; got != dragonBreathCloudRadius-dragonBreathBottleShrink {
		t.Fatalf("采集后云半径 = %v, want %v", got, dragonBreathCloudRadius-dragonBreathBottleShrink)
	}
}

// TestCollectDragonBreathRemovesLastLayer 验证半径 1 的云被采集后移除。
func TestCollectDragonBreathRemovesLastLayer(t *testing.T) {
	instance := &Server{}
	player := &session{server: instance, writer: &bytes.Buffer{}}
	player.setPlayerPosition(0.5, 70, 0.5, 0, 0)
	player.setDimension(world.DimensionEnd)
	player.inventory.Set(0, item.Stack{ItemID: mustItemID(t, "minecraft:glass_bottle"), Count: 1})
	instance.dragon = &dragonEntity{ID: 9, Dim: world.DimensionEnd, BreathClouds: []*dragonBreathCloud{{
		dim: world.DimensionEnd, x: 0.5, y: 70, z: 0.5,
		radius: 1, remaining: 100, nextTick: 10, ownerID: 9,
	}}}

	instance.handleUseItem(player, 0)

	if len(instance.dragon.BreathClouds) != 0 {
		t.Fatalf("采集最后一层后云数量 = %d, want 0", len(instance.dragon.BreathClouds))
	}
	if name, _ := registry.ItemName(player.inventory.Get(0).ItemID); name != "minecraft:dragon_breath" {
		t.Fatalf("采集后物品 = %s, want 龙之吐息", name)
	}
}

// TestCollectDragonBreathOutsideCloud 验证云外右键玻璃瓶不消耗、不产生物品。
func TestCollectDragonBreathOutsideCloud(t *testing.T) {
	instance := &Server{}
	player := &session{server: instance, writer: &bytes.Buffer{}}
	player.setPlayerPosition(10.5, 70, 0.5, 0, 0)
	player.setDimension(world.DimensionEnd)
	bottle := item.Stack{ItemID: mustItemID(t, "minecraft:glass_bottle"), Count: 1}
	player.inventory.Set(0, bottle)
	instance.dragon = &dragonEntity{ID: 9, Dim: world.DimensionEnd, BreathClouds: []*dragonBreathCloud{{
		dim: world.DimensionEnd, x: 0.5, y: 70, z: 0.5,
		radius: 2, remaining: 100, nextTick: 10, ownerID: 9,
	}}}

	instance.handleUseItem(player, 0)

	if got := player.inventory.Get(0); got.ItemID != bottle.ItemID || got.Count != 1 {
		t.Fatalf("云外采集后槽位 = %+v, want 玻璃瓶 ×1", got)
	}
	if len(instance.dragon.BreathClouds) != 1 || instance.dragon.BreathClouds[0].radius != 2 {
		t.Fatal("云外采集不应改动龙息云")
	}
}
