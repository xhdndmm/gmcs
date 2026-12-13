//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 草方块/菌丝体扩散与菌岩退化（block_spread.go）的回归测试。

// spreadTestSource 在出生点附近放置一个上方为空气的草方块/菌丝体。
func spreadTestSource(t *testing.T, instance *Server, name string) (int, int, int, uint16) {
	t.Helper()
	x, y, z := buildSpotNearSpawn(t, instance)
	state := placeBlockAt(t, instance, x, y, z, name)
	if !instance.testWorld().SetBlock(x, y+1, z, world.AirBlock) {
		t.Fatalf("无法清空 (%d,%d,%d) 上方", x, y+1, z)
	}
	return x, y, z, state
}

// spreadTestOpenDirt 在指定位置放置上方为空气的泥土，并返回其状态。
func spreadTestOpenDirt(t *testing.T, instance *Server, x, y, z int) uint16 {
	t.Helper()
	state := placeBlockAt(t, instance, x, y, z, dirtBlockName)
	if !instance.testWorld().SetBlock(x, y+1, z, world.AirBlock) {
		t.Fatalf("无法清空 (%d,%d,%d) 上方", x, y+1, z)
	}
	return state
}

// TestGrassAndMyceliumSpreadToDirt 验证草方块与菌丝体把相邻泥土转化为
// 同种方块，且默认 snowy=false。
func TestGrassAndMyceliumSpreadToDirt(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	for _, name := range []string{grassBlockName, myceliumBlockName} {
		x, y, z, state := spreadTestSource(t, instance, name)
		if got, ok := spreadingDirtName(state); !ok || got != name {
			t.Fatalf("spreadingDirtName(%d) = %q (ok=%v), want %q", state, got, ok, name)
		}
		spreadTestOpenDirt(t, instance, x+1, y, z)
		if !instance.spreadDirtTarget(w, dim, name, x+1, y, z) {
			t.Fatalf("%s 未扩散到相邻泥土", name)
		}
		next := w.BlockAt(x+1, y, z)
		if got, _ := registry.BlockNameByState(next); got != name {
			t.Fatalf("扩散结果 = %q, want %q", got, name)
		}
		if base, ok := registry.BlockStateIDs[name]; !ok || next != base {
			t.Fatalf("扩散结果 = %d, want 默认 snowy=false 状态 %d (ok=%v)", next, base, ok)
		}
	}
}

// TestSpreadingDirtSnowyVariant 验证目标上方是 1 层雪时，新方块带
// snowy=true（原版 SnowyDirtBlock.isSnowySetting）。
func TestSpreadingDirtSnowyVariant(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z, _ := spreadTestSource(t, instance, myceliumBlockName)
	spreadTestOpenDirt(t, instance, x, y, z-1)
	snow, ok := snowLayerState(1)
	if !ok || !w.SetBlock(x, y+1, z-1, snow) {
		t.Fatal("无法在目标上方放置 1 层雪")
	}
	if !instance.spreadDirtTarget(w, world.DimensionOverworld, myceliumBlockName, x, y, z-1) {
		t.Fatal("目标上方有 1 层雪时菌丝体应能扩散")
	}
	next := w.BlockAt(x, y, z-1)
	if name, _ := registry.BlockNameByState(next); name != myceliumBlockName {
		t.Fatalf("扩散结果 = %q, want mycelium", name)
	}
	base, ok := registry.BlockStateIDs[myceliumBlockName]
	if !ok {
		t.Fatal("缺少菌丝体默认状态")
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || next != r.Start || next == base {
		t.Fatalf("扩散结果 = %d, want snowy=true 状态 %d (默认 %d)", next, r.Start, base)
	}
}

// TestSpreadDirtRejectsInvalidTargets 验证非泥土、上方完整遮挡、上方有水的
// 目标都不会被扩散。
func TestSpreadDirtRejectsInvalidTargets(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	x, y, z, _ := spreadTestSource(t, instance, grassBlockName)

	placeBlockAt(t, instance, x+1, y, z, "minecraft:stone")
	if instance.spreadDirtTarget(w, dim, grassBlockName, x+1, y, z) {
		t.Fatal("非泥土方块不应被扩散")
	}

	spreadTestOpenDirt(t, instance, x-1, y, z)
	placeBlockAt(t, instance, x-1, y+1, z, "minecraft:stone")
	if instance.spreadDirtTarget(w, dim, grassBlockName, x-1, y, z) {
		t.Fatal("上方被完整遮挡的泥土不应被扩散")
	}

	spreadTestOpenDirt(t, instance, x, y, z+1)
	water, ok := registry.BlockStateIDs["minecraft:water"]
	if !ok || !w.SetBlock(x, y+1, z+1, water) {
		t.Fatal("无法在目标上方放置水")
	}
	if instance.spreadDirtTarget(w, dim, grassBlockName, x, y, z+1) {
		t.Fatal("上方有水的泥土不应被扩散")
	}
}

// TestGrassAndNyliumDegradeUnderOpaqueBlock 验证随机刻的两条退化路径：
// 草方块上方被完整遮挡时变成泥土；菌岩上方被完整遮挡时变成下界岩，
// 而上方为空气的菌岩保持不变。
func TestGrassAndNyliumDegradeUnderOpaqueBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	dirt, ok := registry.BlockStateIDs[dirtBlockName]
	if !ok {
		t.Fatal("缺少泥土状态")
	}
	netherrack, ok := registry.BlockStateIDs[netherrackBlockName]
	if !ok {
		t.Fatal("缺少下界岩状态")
	}

	x, y, z, grassState := spreadTestSource(t, instance, grassBlockName)
	placeBlockAt(t, instance, x, y+1, z, "minecraft:stone")
	instance.spreadingDirtTick(w, dim, x, y, z, grassState)
	if got := w.BlockAt(x, y, z); got != dirt {
		t.Fatalf("被遮挡的草方块 = %d, want dirt %d", got, dirt)
	}

	nx, ny, nz := x+2, y, z
	placeBlockAt(t, instance, nx, ny, nz, crimsonNyliumBlockName)
	placeBlockAt(t, instance, nx, ny+1, nz, "minecraft:stone")
	instance.registerCrop(dim, nx, ny, nz)
	instance.nyliumRandomTick(w, dim, nx, ny, nz)
	if got := w.BlockAt(nx, ny, nz); got != netherrack {
		t.Fatalf("被遮挡的菌岩 = %d, want netherrack %d", got, netherrack)
	}

	wx, wy, wz := x-2, y, z
	placeBlockAt(t, instance, wx, wy, wz, warpedNyliumBlockName)
	if !w.SetBlock(wx, wy+1, wz, world.AirBlock) {
		t.Fatal("无法清空菌岩上方")
	}
	instance.nyliumRandomTick(w, dim, wx, wy, wz)
	if name, _ := registry.BlockNameByState(w.BlockAt(wx, wy, wz)); name != warpedNyliumBlockName {
		t.Fatalf("上方为空气的菌岩变成了 %q", name)
	}
}

// TestSpreadingDirtRequiresLight 验证光照 < 9 时草方块不会扩散。使用下界
// 世界（天空光固定 0）避免测试世界封闭暗室的光照引擎更新时序干扰；只验证
// 光照门槛本身，不依赖人工屋顶的遮光传播。
func TestSpreadingDirtRequiresLight(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.worldFor(world.DimensionNether)
	if w == nil {
		t.Fatal("无法创建下界世界")
	}
	t.Cleanup(func() { _ = w.Close() })
	dim := world.DimensionNether
	const x, y, z = 0, 64, 0
	stone := registry.BlockStateIDs["minecraft:stone"]
	grass := registry.BlockStateIDs[grassBlockName]
	dirt := registry.BlockStateIDs[dirtBlockName]
	for _, pos := range [][3]int{{x, y - 1, z}, {x + 1, y - 1, z}} {
		if !w.SetBlock(pos[0], pos[1], pos[2], stone) {
			t.Fatalf("无法放置地基 (%d,%d,%d)", pos[0], pos[1], pos[2])
		}
	}
	if !w.SetBlock(x, y, z, grass) || !w.SetBlock(x+1, y, z, dirt) {
		t.Fatal("无法放置草方块/泥土")
	}
	if !w.SetBlock(x, y+1, z, world.AirBlock) || !w.SetBlock(x+1, y+1, z, world.AirBlock) {
		t.Fatal("无法清空方块上方")
	}
	if light := localRawBrightness(w, x, y+1, z, 0); light >= spreadingDirtLight {
		t.Fatalf("下界光照 = %d, want < %d", light, spreadingDirtLight)
	}
	for i := 0; i < 16; i++ {
		instance.spreadingDirtTick(w, dim, x, y, z, grass)
	}
	if got := w.BlockAt(x+1, y, z); got != dirt {
		t.Fatalf("暗处泥土被扩散为 %d, want %d", got, dirt)
	}
}

// TestSpreadingBlocksRandomTickRegistration 验证草方块/菌丝体/菌岩进入
// 随机刻登记表，并验证 tickCrops 会推进草方块扩散。
func TestSpreadingBlocksRandomTickRegistration(t *testing.T) {
	for _, name := range []string{
		grassBlockName, myceliumBlockName, crimsonNyliumBlockName, warpedNyliumBlockName,
	} {
		state, ok := registry.BlockStateIDs[name]
		if !ok || !isGrowableCropState(state) {
			t.Fatalf("%s 未进入随机刻登记表", name)
		}
	}

	instance := newHopperTestServer(t)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	x, y, z, _ := spreadTestSource(t, instance, grassBlockName)
	// 铺一圈泥土（同层与上一层），让 4 次随机偏移都能找到合法目标。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if dx == 0 && dz == 0 {
				continue
			}
			spreadTestOpenDirt(t, instance, x+dx, y, z+dz)
			spreadTestOpenDirt(t, instance, x+dx, y+1, z+dz)
		}
	}
	instance.registerCrop(dim, x, y, z)
	for i := 0; i < 100000; i++ {
		instance.tickCrops()
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dz == 0 {
					continue
				}
				for _, ty := range []int{y, y + 1} {
					if name, _ := registry.BlockNameByState(w.BlockAt(x+dx, ty, z+dz)); name == grassBlockName {
						return
					}
				}
			}
		}
	}
	t.Fatal("草方块未在 100000 次随机刻内扩散")
}

// TestGrassUsesSectionRandomTick 验证草方块不再逐方块进入 crops 表，而是
// 按 section 抽样；tickCrops 仍能推进草方块扩散。
func TestGrassUsesSectionRandomTick(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	x, y, z, _ := spreadTestSource(t, instance, grassBlockName)
	instance.registerGrassAt(dim, nil, x, y, z)
	key := containerKey{dim: dim, x: x, y: y, z: z}
	section := sectionOf(dim, x, y, z)
	instance.farmMu.RLock()
	_, perBlock := instance.crops[key]
	_, hasSection := instance.grassSections[section]
	instance.farmMu.RUnlock()
	if perBlock {
		t.Fatal("草方块不应逐方块登记到 crops")
	}
	if !hasSection {
		t.Fatal("草方块所在 section 未登记")
	}
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if dx == 0 && dz == 0 {
				continue
			}
			spreadTestOpenDirt(t, instance, x+dx, y, z+dz)
			spreadTestOpenDirt(t, instance, x+dx, y+1, z+dz)
		}
	}
	for i := 0; i < 200000; i++ {
		instance.tickCrops()
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dz == 0 {
					continue
				}
				for _, ty := range []int{y, y + 1} {
					if name, _ := registry.BlockNameByState(w.BlockAt(x+dx, ty, z+dz)); name == grassBlockName {
						return
					}
				}
			}
		}
	}
	t.Fatal("section 随机刻未能把泥土扩散为草方块")
}
