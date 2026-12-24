//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 实体碰撞盒与流体顶面的相交判定（原版
// Entity.updateFluidHeightAndDoFluidPushing 的 fluidHeight）。这些测试锁定
// “盒底高于水面时不算在水中”的垂直语义：此前的判定只看“盒所在的方块是不是
// 水”，导致悬在 1/9 高流动水上方的掉落物被当作浸在水里（保持浮力、不下落）。

// TestFluidHeightForBoxUsesSurfaceTop 校验 fluidHeightForBox 使用流体顶面
// （y + getHeight）与盒底比较：同一方块内的水位越低，盒底越容易被判为
// “不在流体里”；盒跨到上一层时按整格流体计入。
func TestFluidHeightForBoxUsesSurfaceTop(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BoxSurface")
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)

	box := func(x, z int, minY float64) world.Box {
		return world.Box{
			MinX: float64(x) + 0.375, MinY: minY, MinZ: float64(z) + 0.375,
			MaxX: float64(x) + 0.625, MaxY: minY + 0.25, MaxZ: float64(z) + 0.625,
		}
	}
	around := func(got, want float64) bool { return math.Abs(got-want) < 1e-9 }

	// 1/9 高的流动水（level 7 → amount 1）：顶面 = floorY + 1/9。
	thin, ok := fluidFlowingState(waterBlockName, 1)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	w.SetBlock(baseX, floorY, baseZ, thin)
	if got := fluidHeightForBox(w, box(baseX, baseZ, float64(floorY)+0.2), waterBlockName); got != 0 {
		t.Fatalf("盒底 0.2 位于 1/9 水面之上的相交高度 = %v, want 0", got)
	}
	half := box(baseX, baseZ, float64(floorY)+0.05)
	if got, want := fluidHeightForBox(w, half, waterBlockName), 1.0/9.0-0.05; !around(got, want) {
		t.Fatalf("盒底 0.05 位于 1/9 水面之下的相交高度 = %v, want %v", got, want)
	}

	// 水源顶面 8/9：同一个 0.05 处的盒底仍在水里，0.95 处不在（上一层是空气）。
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	w.SetBlock(baseX, floorY, baseZ, source)
	if got, want := fluidHeightForBox(w, half, waterBlockName), 8.0/9.0-0.05; !around(got, want) {
		t.Fatalf("水源上方相交高度 = %v, want %v", got, want)
	}
	if got := fluidHeightForBox(w, box(baseX, baseZ, float64(floorY)), waterBlockName); !around(got, 8.0/9.0) {
		t.Fatalf("盒底与水源底面重合的相交高度 = %v, want %v", got, 8.0/9.0)
	}
	high := box(baseX, baseZ, float64(floorY)+0.95)
	if got := fluidHeightForBox(w, high, waterBlockName); got != 0 {
		t.Fatalf("盒底 0.95 位于水源水面之上的相交高度 = %v, want 0", got)
	}
	// 盒跨层：上方仍是同种流体时 getHeight 返回 1.0（盒底取整格上限）。
	falling, ok := fluidFallingState(waterBlockName)
	if !ok {
		t.Fatal("缺少下落水状态")
	}
	w.SetBlock(baseX, floorY+1, baseZ, falling)
	if got, want := fluidHeightForBox(w, box(baseX, baseZ, float64(floorY)), waterBlockName), 1.0; !around(got, want) {
		t.Fatalf("上方另有同种流体时的相交高度 = %v, want %v", got, want)
	}
	// 跨层盒取两层中的较大相交高度：下层顶面 floorY+1（getHeight 1.0），
	// 上层下落水顶面 floorY+1+8/9；盒底 floorY+0.95 时取后者。
	if got, want := fluidHeightForBox(w, high, waterBlockName), 1.0+8.0/9.0-0.95; !around(got, want) {
		t.Fatalf("跨层盒的相交高度 = %v, want %v", got, want)
	}

	// 含水方块按水-源（amount 8）参与，与原版 getFluidState/getHeight 一致。
	wet, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{"type": "bottom", "waterlogged": "true"})
	if !ok {
		t.Fatal("缺少含水台阶状态")
	}
	wetX := baseX + 6
	w.SetBlock(wetX, floorY, baseZ, wet)
	if got, want := fluidHeightForBox(w, box(wetX, baseZ, float64(floorY)), waterBlockName), 8.0/9.0; !around(got, want) {
		t.Fatalf("含水台阶的相交高度 = %v, want %v", got, 8.0/9.0)
	}

	// 其他流体不参与 water 的相交高度。
	lava, ok := fluidSourceState(lavaBlockName)
	if !ok {
		t.Fatal("缺少岩浆源状态")
	}
	lavaX := baseX + 8
	w.SetBlock(lavaX, floorY, baseZ, lava)
	if got := fluidHeightForBox(w, box(lavaX, baseZ, float64(floorY)), waterBlockName); got != 0 {
		t.Fatalf("岩浆位置的水相交高度 = %v, want 0", got)
	}
}

// TestItemAboveShallowWaterFalls 是“盒底高于水面”的回归测试：悬在 1/9 高
// 流动水上方的掉落物不在水中，应受重力下落。修复前判定为“盒所在方块是水”，
// 掉落物会停在原地并因浮力上浮（vy = +5.0E-4 × 0.98）。
func TestItemAboveShallowWaterFalls(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ShallowDropper")
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)

	thin, ok := fluidFlowingState(waterBlockName, 1)
	if !ok {
		t.Fatal("缺少流动水状态")
	}
	// 只铺 1/9 高的水，且不推进流体计划刻（只调用 tickItems）：水位保持。
	x, z := baseX+2, baseZ+2
	w.SetBlock(x, floorY, z, thin)

	stack, err := item.FromName("minecraft:dirt", 1)
	if err != nil {
		t.Fatal(err)
	}
	// 盒 0.20–0.45，全部位于水面（0.111）之上。
	above := instance.spawnItem(world.DimensionOverworld, stack,
		float64(x)+0.5, float64(floorY)+0.2, float64(z)+0.5, 0, 0, 0, 10_000)
	if above == nil {
		t.Fatal("spawnItem 失败")
	}
	instance.tickItems(nil)
	if want := -itemGravityPerTick * itemAirDrag; math.Abs(above.VelY-want) > 1e-9 {
		t.Fatalf("水面之上的掉落物 vy = %v, want %v（应受重力，而不是浮力 +%v）",
			above.VelY, want, itemWaterBuoyancy*itemAirDrag)
	}
	// 继续推进：掉落物应下落进入流体，而不是悬停/上浮。
	for i := 0; i < 20; i++ {
		instance.tickItems(nil)
	}
	if above.Y >= float64(floorY)+0.2 {
		t.Fatalf("掉落物 Y = %v（起始 %v），未下落到浅水中", above.Y, float64(floorY)+0.2)
	}
}

// TestItemInsideSourceWaterKeepsBuoyancy 是对照：同一高度上的水源顶面为 8/9，
// 盒底在流体里，掉落物仍走原版水中分支（无重力、浮力提速 ×0.99 水平衰减）。
func TestItemInsideSourceWaterKeepsBuoyancy(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SourceFloater")
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	// 静水池（内部流向为零），排除水流推动对速度的影响。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(baseX+4+dx, floorY, baseZ+2+dz, source)
		}
	}

	stack, err := item.FromName("minecraft:dirt", 1)
	if err != nil {
		t.Fatal(err)
	}
	x, z := baseX+4, baseZ+2
	floating := instance.spawnItem(world.DimensionOverworld, stack,
		float64(x)+0.5, float64(floorY)+0.2, float64(z)+0.5, 0.1, 0, 0, 10_000)
	if floating == nil {
		t.Fatal("spawnItem 失败")
	}
	instance.tickItems(nil)
	if want := itemWaterBuoyancy * itemAirDrag; math.Abs(floating.VelY-want) > 1e-9 {
		t.Fatalf("水源中的掉落物 vy = %v, want %v（浮力提速）", floating.VelY, want)
	}
	if want := 0.1 * itemWaterDrag * itemAirDrag; math.Abs(floating.VelX-want) > 1e-9 {
		t.Fatalf("水源中的掉落物 vx = %v, want %v（水中衰减）", floating.VelX, want)
	}
}

// 逐格查询作为批量读取的参考，保持原来的闭区间扫描与流体顶面计算。
func fluidHeightForBoxReference(w *world.World, box world.Box, name string) float64 {
	var height float64
	for y := int(math.Floor(box.MinY)); y <= int(math.Floor(box.MaxY)); y++ {
		if _, ok := world.SectionIndex(y); !ok {
			continue
		}
		for x := int(math.Floor(box.MinX)); x <= int(math.Floor(box.MaxX)); x++ {
			for z := int(math.Floor(box.MinZ)); z <= int(math.Floor(box.MaxZ)); z++ {
				if h, ok := fluidTopAboveBox(w, x, y, z, box.MinY, name); ok && h > height {
					height = h
				}
			}
		}
	}
	return height
}

func TestFluidHeightForBoxMatchesReference(t *testing.T) {
	w, err := world.Open(t.TempDir(), testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	})
	wet, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{"type": "bottom", "waterlogged": "true"})
	if !ok {
		t.Fatal("missing waterlogged slab")
	}
	states := []uint16{world.AirBlock, world.WaterBlock, world.LavaBlock, wet}
	for amount := 1; amount <= 7; amount++ {
		state, ok := fluidFlowingState(waterBlockName, amount)
		if !ok {
			t.Fatalf("missing flowing water amount %d", amount)
		}
		states = append(states, state)
	}
	for _, x := range []int{-1, 0, 15, 16} {
		for _, z := range []int{0, 15} {
			for y := world.WorldMinY; y < world.WorldMinY+world.WorldHeight; y++ {
				if !w.SetBlock(x, y, z, states[(y-world.WorldMinY+x+len(states))%len(states)]) {
					t.Fatalf("set block (%d,%d,%d)", x, y, z)
				}
			}
		}
	}
	for _, x := range []float64{-1.2, -0.2, 0.2, 15.2, 16.2, 10000} {
		for _, z := range []float64{0.2, 15.2, 10000} {
			for _, y := range []float64{-70, -64, -63.9, 64, 64.05, 64.95, 71, 318.2, 319, 320} {
				for _, height := range []float64{0.25, 1.8, 8, 17} {
					for _, width := range []float64{0.25, 1} {
						box := world.Box{MinX: x, MinY: y, MinZ: z, MaxX: x + width, MaxY: y + height, MaxZ: z + width}
						for _, name := range []string{waterBlockName, lavaBlockName, "minecraft:air"} {
							got := fluidHeightForBox(w, box, name)
							if want := fluidHeightForBoxReference(w, box, name); got != want {
								t.Fatalf("box=%+v fluid=%s height=%v, want %v", box, name, got, want)
							}
						}
					}
				}
			}
		}
	}
	if _, loaded := w.ChunkAt(world.ChunkPos{X: 625, Z: 625}); loaded {
		t.Fatal("fluid query loaded a missing chunk")
	}
}

func BenchmarkFluidHeightForBox(b *testing.B) {
	wet, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{"type": "bottom", "waterlogged": "true"})
	if !ok {
		b.Fatal("missing waterlogged slab")
	}
	for _, scene := range []struct {
		name   string
		state  uint16
		width  float64
		height float64
	}{
		{"dry_item", world.AirBlock, 0.25, 0.25},
		{"dry_mob", world.AirBlock, 1.6, 1.8},
		{"water_mob", world.WaterBlock, 1.6, 1.8},
		{"waterlogged_mob", wet, 1.6, 1.8},
		{"tall", world.WaterBlock, 1.6, 17},
	} {
		b.Run(scene.name, func(b *testing.B) {
			w, err := world.Open(b.TempDir(), testGenerator{})
			if err != nil {
				b.Fatal(err)
			}
			b.Cleanup(func() {
				if err := w.Close(); err != nil {
					b.Error(err)
				}
			})
			for x := 0; x < 2; x++ {
				for z := 0; z < 2; z++ {
					for y := 64; y < 83; y++ {
						if !w.SetBlock(x, y, z, scene.state) {
							b.Fatal("set block")
						}
					}
				}
			}
			box := world.Box{MinX: 0.2, MinY: 64.2, MinZ: 0.2, MaxX: 0.2 + scene.width, MaxY: 64.2 + scene.height, MaxZ: 0.2 + scene.width}
			want := fluidHeightForBoxReference(w, box, waterBlockName)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				if got := fluidHeightForBox(w, box, waterBlockName); got != want {
					b.Fatalf("height=%v, want %v", got, want)
				}
			}
		})
	}
}
