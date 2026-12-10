//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 冰融化随机刻（tryIceMeltAt / tryMeltSample）的测试。
//
// 原版 1.21.11 IceBlock.randomTick：方块光（LightLayer.BLOCK）> 11 - lightBlock
// （冰块 lightBlock 为 0，即 > 11）时融化；融化结果按群系降水决定：有降水时
// 替换为水源（minecraft:water，level 0），无降水群系（下界/末地）直接移除。
// 不产生掉落物。packed_ice / blue_ice / frosted_ice 没有该随机刻。雪层融化本身由 precipitation_snow_melt_block_test.go
// 与 weather_snow_freeze_test.go 覆盖。

// iceMeltWaterState 返回水源方块状态（测试用）。
func iceMeltWaterState(t *testing.T) uint16 {
	t.Helper()
	water, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	return water
}

// iceMeltIceState 返回冰块方块状态（测试用）。
func iceMeltIceState(t *testing.T) uint16 {
	t.Helper()
	ice, ok := registry.BlockStateIDs["minecraft:ice"]
	if !ok {
		t.Fatal("缺少冰块方块状态")
	}
	return ice
}

// netherLitIcePosition 在下界出生点附近放置一块冰与相邻的发光方块，返回冰块
// 坐标。原版 IceBlock.randomTick 仍要求方块光 > 11；无降水群系只在融化时决定
// 移除而不是留下水，因此用例必须提供光照。
func netherLitIcePosition(t *testing.T, instance *Server, nether *world.World, ice, glowstone uint16) (int, int, int) {
	t.Helper()
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionNether)
	x, z := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	baseY := int(math.Floor(spawnY))
	for _, dy := range []int{20, 30, 40, 50, 60, -10, -20, -30} {
		y := baseY + dy
		if !nether.SetBlock(x, y, z, ice) {
			continue
		}
		if !nether.SetBlock(x+1, y, z, glowstone) {
			nether.SetBlock(x, y, z, world.AirBlock)
			continue
		}
		if nether.LightAt(x, y, z, false) > iceMeltBlockLight {
			return x, y, z
		}
		nether.SetBlock(x, y, z, world.AirBlock)
		nether.SetBlock(x+1, y, z, world.AirBlock)
	}
	t.Fatal("下界出生点附近找不到可照亮冰块的位置")
	return 0, 0, 0
}

// TestTryIceMeltAtMeltsBrightIce 验证方块光 > 11 的冰块融化成水源，
// 且不产生任何掉落物（原版 IceBlock.melt 只 setBlockAndUpdate）。
func TestTryIceMeltAtMeltsBrightIce(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	ice := iceMeltIceState(t)
	water := iceMeltWaterState(t)
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetBlock(baseX, floorY, baseZ, ice) {
		t.Fatal("放置冰块失败")
	}
	if !w.SetBlock(baseX+1, floorY, baseZ, glowstone) {
		t.Fatal("放置发光方块失败")
	}
	if light := w.LightAt(baseX, floorY, baseZ, false); light <= iceMeltBlockLight {
		t.Fatalf("冰块方块光 = %d, want > %d", light, iceMeltBlockLight)
	}

	if !instance.tryIceMeltAt(w, world.DimensionOverworld, baseX, floorY, baseZ) {
		t.Fatal("方块光 > 11 的冰块应融化")
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != water {
		t.Fatalf("融化后方块 = %d, want 水源 %d", got, water)
	}
	if drops := snowMeltDropItems(instance); len(drops) != 0 {
		t.Fatalf("冰块融化掉落物数量 = %d, want 0", len(drops))
	}
}

// TestTryIceMeltAtKeepsDarkIce 验证方块光 ≤ 11 的冰块不融化：该位置天空光
// 仍是 15，确认日光不会融冰。
func TestTryIceMeltAtKeepsDarkIce(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	ice := iceMeltIceState(t)
	darkX := baseX + 15
	if !w.SetBlock(darkX, floorY, baseZ, ice) {
		t.Fatal("放置暗处冰块失败")
	}
	if light := w.LightAt(darkX, floorY, baseZ, false); light > iceMeltBlockLight {
		t.Fatalf("暗处方块光 = %d, want ≤ %d", light, iceMeltBlockLight)
	}
	if instance.tryIceMeltAt(w, world.DimensionOverworld, darkX, floorY, baseZ) {
		t.Fatal("方块光 ≤ 11 的冰块不应融化")
	}
	if got := w.BlockAt(darkX, floorY, baseZ); got != ice {
		t.Fatalf("暗处冰块 = %d, want %d（不应融化）", got, ice)
	}
}

// TestTryIceMeltAtMeltsNetherIce 验证下界（无降水群系）的冰块在方块光 > 11
// 时被移除而不是留下水源（原版 IceBlock.melt 的 NONE 分支）。
func TestTryIceMeltAtMeltsNetherIce(t *testing.T) {
	instance := newHopperTestServer(t)
	nether := instance.worldFor(world.DimensionNether)
	if nether == nil {
		t.Fatal("无法创建下界世界")
	}
	t.Cleanup(func() { _ = nether.Close() })
	ice := iceMeltIceState(t)
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	x, y, z := netherLitIcePosition(t, instance, nether, ice, glowstone)

	if !instance.tryIceMeltAt(nether, world.DimensionNether, x, y, z) {
		t.Fatal("下界方块光 > 11 的冰块应融化")
	}
	if got := nether.BlockAt(x, y, z); got != world.AirBlock {
		t.Fatalf("下界冰块融化后 = %d, want 空气 %d", got, world.AirBlock)
	}
}

// TestTryIceMeltAtIgnoresPackedBlueAndFrostedIce 验证只有 minecraft:ice 有该
// 随机刻：packed_ice / blue_ice / frosted_ice 在亮处不融化。
func TestTryIceMeltAtIgnoresPackedBlueAndFrostedIce(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	names := []string{"minecraft:packed_ice", "minecraft:blue_ice", "minecraft:frosted_ice"}
	for i, name := range names {
		state, err := registry.BlockStateID(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		x := baseX + i*2
		if !w.SetBlock(x, floorY, baseZ, state) {
			t.Fatalf("放置 %s 失败", name)
		}
		if !w.SetBlock(x+1, floorY, baseZ, glowstone) {
			t.Fatal("放置发光方块失败")
		}
		if light := w.LightAt(x, floorY, baseZ, false); light <= iceMeltBlockLight {
			t.Fatalf("%s 方块光 = %d, want > %d", name, light, iceMeltBlockLight)
		}
		if instance.tryIceMeltAt(w, world.DimensionOverworld, x, floorY, baseZ) {
			t.Fatalf("%s 不应被融化随机刻移除", name)
		}
		if got := w.BlockAt(x, floorY, baseZ); got != state {
			t.Fatalf("%s 状态 = %d, want %d", name, got, state)
		}
	}

	// 世界高度之外的坐标（读作空气）不会被误判为冰块。
	if instance.tryIceMeltAt(w, world.DimensionOverworld, baseX, world.WorldMinY+world.WorldHeight, baseZ) {
		t.Fatal("世界高度之外不应有融化")
	}
}

// TestTryMeltSampleRoutesIceMelt 验证融化抽样入口 tryMeltSample 按方块光执行：
// 主世界的亮冰块留下水源，下界的亮冰块按无降水群系移除。
func TestTryMeltSampleRoutesIceMelt(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	ice := iceMeltIceState(t)
	water := iceMeltWaterState(t)
	glowstone, err := registry.BlockStateID("minecraft:glowstone")
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetBlock(baseX, floorY, baseZ, ice) {
		t.Fatal("放置冰块失败")
	}
	if !w.SetBlock(baseX+1, floorY, baseZ, glowstone) {
		t.Fatal("放置发光方块失败")
	}
	instance.tryMeltSample(world.DimensionOverworld, w, baseX, floorY, baseZ)
	if got := w.BlockAt(baseX, floorY, baseZ); got != water {
		t.Fatalf("主世界抽样融化后 = %d, want 水源 %d", got, water)
	}

	nether := instance.worldFor(world.DimensionNether)
	if nether == nil {
		t.Fatal("无法创建下界世界")
	}
	t.Cleanup(func() { _ = nether.Close() })
	nx, ny, nz := netherLitIcePosition(t, instance, nether, ice, glowstone)
	instance.tryMeltSample(world.DimensionNether, nether, nx, ny, nz)
	if got := nether.BlockAt(nx, ny, nz); got != world.AirBlock {
		t.Fatalf("下界抽样融化后 = %d, want 空气 %d", got, world.AirBlock)
	}
}
