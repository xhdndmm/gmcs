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

// 流体顶面与实体碰撞盒的边界组合（含水方块 / 流动水位 / 顶面齐平）。
//
// 锁定已实现的水位语义：fluids.go 的 fluidInfoForFlow 把含水方块按 amount 8
// 的水源参与流向与水位计算（方块本身不被替换），fluid_flow.go 的
// fluidSurfaceHeight 用 amount/9（上方仍是同种流体时为 1.0），
// fluidHeightForBox / boxInWater 按顶面与盒底比较。本文件覆盖的水位语义：
//   - 含水半砖/楼梯/双层半砖的水面就是水源的 8/9：原版 getFluidState 为水-源
//     （amount 8），FlowingFluid.getHeight 只取 FluidState 自身高度，不按方块
//     碰撞形状裁剪；因此站在方块表面（0.5）的实体仍算浸水；
//   - 流动水 level 1–7 的顶面是 amount/9（level 3 → 5/9），不是整格 1.0；
//     半砖/楼梯上的实体按真实水位取相交高度；
//   - 流体上方的干半砖/楼梯不会把顶面抬到 1.0，含水半砖会（上方同种流体）；
//   - 水源 8/9 与“上方同种流体 → 1.0”无回归；
//   - 顶面恰好齐平盒底时不算相交（fluidTopAboveBox 的 height <= 0 边界），
//     与原版 deflate(0.001) 后的碰撞盒比较一致。

// fluidSurfacePackBox 返回 (x, z) 方块内、盒底为 minY、高 height 的碰撞盒
// （水平 0.25 见方，避免跨到相邻方块）。
func fluidSurfacePackBox(x, z int, minY, height float64) world.Box {
	return world.Box{
		MinX: float64(x) + 0.375, MinY: minY, MinZ: float64(z) + 0.375,
		MaxX: float64(x) + 0.625, MaxY: minY + height, MaxZ: float64(z) + 0.625,
	}
}

// fluidSurfacePackState 返回 name 方块带 props 的状态。props 里
// waterlogged=true 时按 dry/wet 配对表（registry.WaterloggedState）构造，
// 与 fluid_levels_test.go 的 wetSlabState 一致，避免依赖具体的
// waterlogged=true 状态组合是否单独出现在状态表里。台阶/半砖属性组合无法
// 直接命中时退回 registry.StairState / registry.SlabState（同一张全量状态
// 表，非法属性会报错）。
func fluidSurfacePackState(t *testing.T, name string, props map[string]string) uint16 {
	t.Helper()
	wantWet := props["waterlogged"] == "true"
	if wantWet {
		props["waterlogged"] = "false"
	}
	dry, ok := registry.BlockStateWithProps(name, props)
	if !ok {
		if stair, stairOK := registry.StairState(name, props); stairOK {
			dry, ok = stair, true
		}
	}
	if !ok {
		if slab, slabOK := registry.SlabState(name, props); slabOK {
			dry, ok = slab, true
		}
	}
	if !ok {
		t.Fatalf("方块状态缺失: %s %v", name, props)
	}
	if !wantWet {
		return dry
	}
	wet, ok := registry.WaterloggedState(dry, true)
	if !ok || !registry.IsWaterloggedState(wet) {
		t.Fatalf("%s %v 不支持 waterlogged", name, props)
	}
	return wet
}

// fluidSurfacePackAround 是 1e-9 精度的浮点比较。
func fluidSurfacePackAround(got, want float64) bool {
	return math.Abs(got-want) < 1e-9
}

// TestFluidSurfaceWaterloggedShapes 校验含水方块参与水位/碰撞：半砖、楼梯与
// 完整方块形状（双层半砖）的水面都是水源的 8/9，与方块碰撞形状无关；盒底
// 在方块表面上（0.5）时相交高度 = 8/9 − 0.5，水面齐平盒底时不再算浸水。
func TestFluidSurfaceWaterloggedShapes(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "FluidSurfaceWetShapes")

	cases := []struct {
		name  string
		state uint16
		dx    int
	}{
		{"含水底部半砖", fluidSurfacePackState(t, "minecraft:oak_slab",
			map[string]string{"type": "bottom", "waterlogged": "true"}), 0},
		{"含水楼梯", fluidSurfacePackState(t, "minecraft:oak_stairs",
			map[string]string{"facing": "north", "half": "bottom", "shape": "straight", "waterlogged": "true"}), 2},
		{"含水双层半砖", fluidSurfacePackState(t, "minecraft:oak_slab",
			map[string]string{"type": "double", "waterlogged": "true"}), 4},
	}
	for _, c := range cases {
		x := baseX + c.dx
		if !w.SetBlock(x, floorY, baseZ, c.state) {
			t.Fatalf("%s: 无法放置方块", c.name)
		}
		if got := fluidSurfaceHeight(w, x, floorY, baseZ); !fluidSurfacePackAround(got, 8.0/9.0) {
			t.Fatalf("%s 水面高度 = %v, want %v", c.name, got, 8.0/9.0)
		}
		if got := fluidHeightForBox(w, fluidSurfacePackBox(x, baseZ, float64(floorY), 0.25), waterBlockName); !fluidSurfacePackAround(got, 8.0/9.0) {
			t.Fatalf("%s 盒底与方块底面重合时的水相交高度 = %v, want %v", c.name, got, 8.0/9.0)
		}
		// 站在半砖/楼梯表面（0.5）的盒仍在水里。
		surfaceBox := fluidSurfacePackBox(x, baseZ, float64(floorY)+0.5, 0.25)
		if got := fluidHeightForBox(w, surfaceBox, waterBlockName); !fluidSurfacePackAround(got, 8.0/9.0-0.5) {
			t.Fatalf("%s 方块表面上的水相交高度 = %v, want %v", c.name, got, 8.0/9.0-0.5)
		}
		if !boxInWater(w, surfaceBox) {
			t.Fatalf("%s: 方块表面上的盒未被判定为在水中", c.name)
		}
		// 水面齐平（8/9）的盒不在水中。
		if boxInWater(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+8.0/9.0, 0.25)) {
			t.Fatalf("%s: 水面顶面上的盒被误判为在水中", c.name)
		}
		// 查询不写方块：含水方块保持原状态（不被水源替换）。
		if got := w.BlockAt(x, floorY, baseZ); got != c.state {
			t.Fatalf("%s 方块状态被修改: %d, want %d", c.name, got, c.state)
		}
	}
}

// TestFluidSurfaceFlowingLevelAboveSlab 校验半砖/楼梯之上的流动水 level 3
// （amount 5）顶面是 5/9 而不是整格 1.0：站在方块表面（0.5）的盒按
// 1 + 5/9 − 0.5 相交，盒底落在 6/9（高于真实水面）时不算在水中。
func TestFluidSurfaceFlowingLevelAboveSlab(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "FluidSurfaceFlowingSlab")

	flowing, ok := fluidFlowingState(waterBlockName, 5)
	if !ok {
		t.Fatal("缺少流动水 level 3 状态")
	}
	cases := []struct {
		name  string
		state uint16
		dx    int
	}{
		{"干底部半砖", fluidSurfacePackState(t, "minecraft:oak_slab",
			map[string]string{"type": "bottom", "waterlogged": "false"}), 0},
		{"干楼梯", fluidSurfacePackState(t, "minecraft:oak_stairs",
			map[string]string{"facing": "north", "half": "bottom", "shape": "straight", "waterlogged": "false"}), 2},
	}
	for _, c := range cases {
		x := baseX + c.dx
		if !w.SetBlock(x, floorY, baseZ, c.state) {
			t.Fatalf("%s: 无法放置方块", c.name)
		}
		if !w.SetBlock(x, floorY+1, baseZ, flowing) {
			t.Fatalf("%s: 无法放置流动水", c.name)
		}
		if got := fluidSurfaceHeight(w, x, floorY+1, baseZ); !fluidSurfacePackAround(got, 5.0/9.0) {
			t.Fatalf("%s 上方流动水顶面 = %v, want %v", c.name, got, 5.0/9.0)
		}
		// 方块本身不是流体，不被流动水的顶面污染。
		if got := fluidSurfaceHeight(w, x, floorY, baseZ); got != 0 {
			t.Fatalf("%s 方块位置的水面高度 = %v, want 0", c.name, got)
		}
		// 站在方块表面上的盒：相交高度 = 1 + 5/9 − 0.5。
		if got := fluidHeightForBox(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+0.5, 1.8), waterBlockName); !fluidSurfacePackAround(got, 1.0+5.0/9.0-0.5) {
			t.Fatalf("%s 方块表面上的水相交高度 = %v, want %v", c.name, got, 1.0+5.0/9.0-0.5)
		}
		// 盒底 6/9 位于真实水面（5/9）之上、整格顶面（1.0）之下：按整格近似
		// 会误报 3/9 的相交高度。
		if got := fluidHeightForBox(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+1.0+6.0/9.0, 0.25), waterBlockName); got != 0 {
			t.Fatalf("%s 水面之上 1/9 的盒相交高度 = %v, want 0（顶面应是 5/9 而不是整格）", c.name, got)
		}
		// 齐平真实水面不算浸水，水面之下 4/9 处算浸水。
		if boxInWater(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+1.0+5.0/9.0, 0.25)) {
			t.Fatalf("%s: 流动水顶面上的盒被误判为在水中", c.name)
		}
		if !boxInWater(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+1.0+1.0/9.0, 0.25)) {
			t.Fatalf("%s: 流动水中的盒未被判定为在水中", c.name)
		}
	}
}

// TestFluidSurfaceBlockAboveWater 校验流体上方方块对顶面的影响：干半砖/楼梯
// 不会把下方水源顶面抬到 1.0；含水半砖（上方仍是同种流体）会把顶面抬到
// 1.0，与原版 FlowingFluid.getHeight 的“上方同种流体 → 1.0”一致。
func TestFluidSurfaceBlockAboveWater(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "FluidSurfaceAboveWater")

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	dryCases := []struct {
		name  string
		state uint16
		dx    int
	}{
		{"干半砖", fluidSurfacePackState(t, "minecraft:oak_slab",
			map[string]string{"type": "bottom", "waterlogged": "false"}), 0},
		{"干楼梯", fluidSurfacePackState(t, "minecraft:oak_stairs",
			map[string]string{"facing": "north", "half": "bottom", "shape": "straight", "waterlogged": "false"}), 2},
	}
	for _, c := range dryCases {
		x := baseX + c.dx
		if !w.SetBlock(x, floorY, baseZ, source) {
			t.Fatalf("%s: 无法放置水源", c.name)
		}
		if !w.SetBlock(x, floorY+1, baseZ, c.state) {
			t.Fatalf("%s: 无法放置方块", c.name)
		}
		if got := fluidSurfaceHeight(w, x, floorY, baseZ); !fluidSurfacePackAround(got, 8.0/9.0) {
			t.Fatalf("%s 上方水源顶面 = %v, want %v（干方块不应抬到 1.0）", c.name, got, 8.0/9.0)
		}
		if got := fluidHeightForBox(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+0.5, 0.25), waterBlockName); !fluidSurfacePackAround(got, 8.0/9.0-0.5) {
			t.Fatalf("%s 水源中的水相交高度 = %v, want %v", c.name, got, 8.0/9.0-0.5)
		}
		if boxInWater(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+8.0/9.0, 0.25)) {
			t.Fatalf("%s: 水源顶面上的盒被误判为在水中", c.name)
		}
	}

	// 含水半砖在 y+1：y 处水源上方仍是同种流体 → 顶面 1.0，盒底 0.9 算浸水。
	x := baseX + 4
	wetSlab := fluidSurfacePackState(t, "minecraft:oak_slab",
		map[string]string{"type": "bottom", "waterlogged": "true"})
	if !w.SetBlock(x, floorY, baseZ, source) {
		t.Fatal("无法放置水源")
	}
	if !w.SetBlock(x, floorY+1, baseZ, wetSlab) {
		t.Fatal("无法放置含水半砖")
	}
	if got := fluidSurfaceHeight(w, x, floorY, baseZ); !fluidSurfacePackAround(got, 1.0) {
		t.Fatalf("含水方块上方水源顶面 = %v, want 1.0（上方同种流体）", got)
	}
	if !boxInWater(w, fluidSurfacePackBox(x, baseZ, float64(floorY)+0.9, 0.25)) {
		t.Fatal("上方是含水方块时，盒底 0.9 应算浸水（顶面 1.0）")
	}
}

// TestFluidSurfaceSourceRegression 是水源无回归对照：顶面 8/9、盒底与方块
// 底面重合时相交高度 8/9、齐平水面不算浸水、上方下落水把顶面抬到 1.0。
func TestFluidSurfaceSourceRegression(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "FluidSurfaceSource")

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, source) {
		t.Fatal("无法放置水源")
	}
	if got := fluidSurfaceHeight(w, baseX, floorY, baseZ); !fluidSurfacePackAround(got, 8.0/9.0) {
		t.Fatalf("水源顶面 = %v, want %v", got, 8.0/9.0)
	}
	if got := fluidHeightForBox(w, fluidSurfacePackBox(baseX, baseZ, float64(floorY), 0.25), waterBlockName); !fluidSurfacePackAround(got, 8.0/9.0) {
		t.Fatalf("盒底与水源底面重合的相交高度 = %v, want %v", got, 8.0/9.0)
	}
	if boxInWater(w, fluidSurfacePackBox(baseX, baseZ, float64(floorY)+8.0/9.0, 0.25)) {
		t.Fatal("水源顶面上的盒被误判为在水中")
	}
	if !boxInWater(w, fluidSurfacePackBox(baseX, baseZ, float64(floorY)+0.5, 0.25)) {
		t.Fatal("水源中的盒未被判定为在水中")
	}

	falling, ok := fluidFallingState(waterBlockName)
	if !ok {
		t.Fatal("缺少下落水状态")
	}
	if !w.SetBlock(baseX, floorY+1, baseZ, falling) {
		t.Fatal("无法放置下落水")
	}
	if got := fluidSurfaceHeight(w, baseX, floorY, baseZ); !fluidSurfacePackAround(got, 1.0) {
		t.Fatalf("上方下落水时的水源顶面 = %v, want 1.0", got)
	}
}

// TestFluidSurfaceFlushTopNotIntersecting 校验顶面齐平边界：流体顶面恰好等于
// 盒底时 fluidTopAboveBox 不报告相交（原版用 deflate(0.001) 的碰撞盒比较，
// 齐平时顶面低于盒底），盒底低 0.001 时相交高度 0.001。
func TestFluidSurfaceFlushTopNotIntersecting(t *testing.T) {
	_, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "FluidSurfaceFlush")

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	if !w.SetBlock(baseX, floorY, baseZ, source) {
		t.Fatal("无法放置水源")
	}
	top := float64(floorY) + 8.0/9.0
	if height, ok := fluidTopAboveBox(w, baseX, floorY, baseZ, top, waterBlockName); ok {
		t.Fatalf("顶面齐平盒底时 fluidTopAboveBox = %v/%v, want 未相交", height, ok)
	}
	if got := fluidHeightForBox(w, fluidSurfacePackBox(baseX, baseZ, top, 0.25), waterBlockName); got != 0 {
		t.Fatalf("顶面齐平盒底的相交高度 = %v, want 0", got)
	}
	height, ok := fluidTopAboveBox(w, baseX, floorY, baseZ, top-0.001, waterBlockName)
	if !ok || !fluidSurfacePackAround(height, 0.001) {
		t.Fatalf("盒底低于水面 0.001 时的相交高度 = %v/%v, want 0.001/true", height, ok)
	}
}

// TestFluidSurfaceWaterloggedFlowPush 校验含水方块参与流向推动：含水半砖的
// 东侧是流动水 level 3 时，盒内推动为 +0.014（原版 fluidFlowMotionScale 的
// 归一化流向），同位置换成干半砖则没有推动。
func TestFluidSurfaceWaterloggedFlowPush(t *testing.T) {
	instance, w, baseX, floorY, baseZ := fluidSurfaceTestServer(t, "FluidSurfaceWetFlow")

	flowing, ok := fluidFlowingState(waterBlockName, 5)
	if !ok {
		t.Fatal("缺少流动水 level 3 状态")
	}
	wetSlab := fluidSurfacePackState(t, "minecraft:oak_slab",
		map[string]string{"type": "bottom", "waterlogged": "true"})
	drySlab := fluidSurfacePackState(t, "minecraft:oak_slab",
		map[string]string{"type": "bottom", "waterlogged": "false"})

	wetX := baseX
	if !w.SetBlock(wetX, floorY, baseZ, wetSlab) {
		t.Fatal("无法放置含水半砖")
	}
	if !w.SetBlock(wetX+1, floorY, baseZ, flowing) {
		t.Fatal("无法放置流动水")
	}
	vx, vy, vz := instance.itemWaterFlowPush(w, fluidSurfacePackBox(wetX, baseZ, float64(floorY)+0.1, 0.25), 0, 0)
	if !fluidSurfacePackAround(vx, fluidFlowMotionScale) || vy != 0 || vz != 0 {
		t.Fatalf("含水半砖处的流向推动 = (%v, %v, %v), want (%v, 0, 0)",
			vx, vy, vz, fluidFlowMotionScale)
	}

	dryX := baseX + 2
	if !w.SetBlock(dryX, floorY, baseZ, drySlab) {
		t.Fatal("无法放置干半砖")
	}
	if !w.SetBlock(dryX+1, floorY, baseZ, flowing) {
		t.Fatal("无法放置流动水")
	}
	if vx, vy, vz := instance.itemWaterFlowPush(w, fluidSurfacePackBox(dryX, baseZ, float64(floorY)+0.1, 0.25), 0, 0); vx != 0 || vy != 0 || vz != 0 {
		t.Fatalf("干半砖处的流向推动 = (%v, %v, %v), want 零", vx, vy, vz)
	}
}
