//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestSpawnLightUsesDimensionLimits 验证敌对自然刷怪读取
// dimension_type.monster_spawn_block_light_limit：主世界限制为 0，
// 火把等方块光会阻止生成；无方块光的封闭空间允许生成。
func TestSpawnLightUsesDimensionLimits(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := darkFarmSpot(t, instance, x, z)
	w := instance.testWorld()
	y := groundY + 1
	if !instance.spawnLightAllowed(w, world.DimensionOverworld, x, y, z, false) {
		t.Fatal("无方块光的封闭空间应允许敌对生物生成")
	}
	torch, ok := registry.BlockStateIDs["minecraft:torch"]
	if !ok {
		t.Fatal("缺少火把方块状态")
	}
	if !w.SetBlock(x, y, z, torch) {
		t.Fatal("放置火把失败")
	}
	if instance.spawnLightAllowed(w, world.DimensionOverworld, x, y, z, false) {
		t.Fatal("主世界方块光 > monster_spawn_block_light_limit=0 时不应允许生成")
	}
	if instance.spawnLightAllowed(nil, world.DimensionOverworld, x, y, z, false) {
		t.Fatal("nil world 应保守拒绝生成")
	}
}

// TestSpawnLightUnloadedChunkConservative 验证未加载区块保守拒绝刷怪与被动生成。
func TestSpawnLightUnloadedChunkConservative(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	if instance.spawnLightAllowed(w, world.DimensionOverworld, 100000, 100, 100000, false) {
		t.Fatal("未加载区块不应允许敌对生成")
	}
	if instance.spawnLightAllowed(w, world.DimensionOverworld, 100000, 100, 100000, true) {
		t.Fatal("未加载区块不应允许被动生成")
	}
}
