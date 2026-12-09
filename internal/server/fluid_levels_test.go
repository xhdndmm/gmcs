//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 流体水位/高度/衰减测试。
//
// 对照 1.21.11 反编译的 FlowingFluid：
//   - getNewLiquid 的横向邻居与上方同流体都要经过 canPassThroughWall；
//   - getHeight 返回 amount/9，上方仍是同种流体时返回 1.0；
//   - getSpread/getSlopeDistance 的找坡路径不会穿过同种源流体；
//   - 含水方块（waterlogged）持有水源 FluidState（amount 8），但没有
//     LiquidBlock 的 tick：它只作为水源参与相邻流体的水位/下落/流向计算，
//     自身不会被替换或扩散。

// newFluidLevelServer 构造带玩家的流体测试服务器（计划刻由 tick 驱动）。
func newFluidLevelServer(t *testing.T, name string) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	return instance
}

// wetSlabState 返回指定 half 的含水橡木半砖状态。
func wetSlabState(t *testing.T, slabType string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{
		"type": slabType, "waterlogged": "true",
	})
	if !ok {
		t.Fatalf("oak_slab waterlogged state missing (type=%s)", slabType)
	}
	return state
}

// drySlabState 返回指定 half 的干橡木半砖状态。
func drySlabState(t *testing.T, slabType string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{
		"type": slabType, "waterlogged": "false",
	})
	if !ok {
		t.Fatalf("oak_slab dry state missing (type=%s)", slabType)
	}
	return state
}

// TestFluidSurfaceHeightLevels 验证 getHeight：源/各流动等级的 amount/9、
// 下落水的 amount/9、上方同种流体返回 1.0，以及含水方块按水源高度参与。
func TestFluidSurfaceHeightLevels(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidLevelHeight")
	w := instance.testWorld()
	x, y, z := 12, 90, 12
	w.SetBlock(x, y-1, z, world.StoneBlock)

	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	falling, ok := fluidFallingState(waterBlockName)
	if !ok {
		t.Fatal("缺少下落水状态")
	}
	for amount := 1; amount <= 7; amount++ {
		w.SetBlock(x, y, z, mustFluidState(t, waterBlockName, amount))
		w.SetBlock(x, y+1, z, world.AirBlock)
		if got, want := fluidSurfaceHeight(w, x, y, z), float64(amount)/9.0; math.Abs(got-want) > 1e-9 {
			t.Fatalf("amount %d 高度 = %v, want %v", amount, got, want)
		}
	}

	w.SetBlock(x, y, z, source)
	w.SetBlock(x, y+1, z, world.AirBlock)
	if got := fluidSurfaceHeight(w, x, y, z); math.Abs(got-8.0/9.0) > 1e-9 {
		t.Fatalf("源高度 = %v, want %v", got, 8.0/9.0)
	}
	w.SetBlock(x, y+1, z, mustFluidState(t, waterBlockName, 1))
	if got := fluidSurfaceHeight(w, x, y, z); math.Abs(got-1) > 1e-9 {
		t.Fatalf("上方有同种流体时高度 = %v, want 1", got)
	}
	w.SetBlock(x, y, z, falling)
	w.SetBlock(x, y+1, z, world.AirBlock)
	if got := fluidSurfaceHeight(w, x, y, z); math.Abs(got-8.0/9.0) > 1e-9 {
		t.Fatalf("下落水高度 = %v, want %v", got, 8.0/9.0)
	}

	// 含水方块：水源 amount 8 → 8/9；上方仍是同种流体时 1.0（原版 getHeight
	// 只比较流体类型，与方块形状/含水等级无关）。
	wet := wetSlabState(t, "bottom")
	w.SetBlock(x, y, z, wet)
	w.SetBlock(x, y+1, z, world.AirBlock)
	if got := fluidSurfaceHeight(w, x, y, z); math.Abs(got-8.0/9.0) > 1e-9 {
		t.Fatalf("含水方块高度 = %v, want %v", got, 8.0/9.0)
	}
	w.SetBlock(x, y+1, z, source)
	if got := fluidSurfaceHeight(w, x, y, z); math.Abs(got-1) > 1e-9 {
		t.Fatalf("含水方块上方有水源时高度 = %v, want 1", got)
	}
	w.SetBlock(x, y, z, source)
	w.SetBlock(x, y+1, z, wet)
	if got := fluidSurfaceHeight(w, x, y, z); math.Abs(got-1) > 1e-9 {
		t.Fatalf("水上方是含水方块时高度 = %v, want 1", got)
	}
}

// TestFluidSurfaceHeightGatesEntityPush 验证 amount/9 的流体顶面参与实体
// 碰撞盒相交判定：碰撞盒底部高于顶面时不受水流推动，低于顶面时受推动。
func TestFluidSurfaceHeightGatesEntityPush(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidLevelGates")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	x, y, z := baseX, floorY, baseZ
	// 本格 amount 3（顶面 3/9），东侧更低（amount 2）产生向东的水流。
	w.SetBlock(x, y, z, mustFluidState(t, waterBlockName, 3))
	w.SetBlock(x+1, y, z, mustFluidState(t, waterBlockName, 2))
	if vx, _, vz := instance.fluidFlowVector(w, [3]int{x, y, z}); math.Hypot(vx, vz) == 0 {
		t.Fatal("测试前提失效：水位差没有产生流向")
	}
	box := func(minY, maxY float64) world.Box {
		return world.Box{
			MinX: float64(x) + 0.25, MaxX: float64(x) + 0.75,
			MinY: minY, MaxY: maxY,
			MinZ: float64(z) + 0.25, MaxZ: float64(z) + 0.75,
		}
	}
	// 顶面 y+3/9 ≈ y+0.333：底部 y+0.4 的碰撞盒在顶面之上，不应被推动。
	if px, _, pz := instance.itemWaterFlowPush(w, box(float64(y)+0.4, float64(y)+1.2), 0, 0); math.Hypot(px, pz) != 0 {
		t.Fatalf("顶面上方的碰撞盒推动 = (%v, %v), want 0", px, pz)
	}
	// 底部 y+0.1 在顶面之下：按高度缩放后的推动非零。
	if px, _, pz := instance.itemWaterFlowPush(w, box(float64(y)+0.1, float64(y)+0.9), 0, 0); math.Hypot(px, pz) == 0 {
		t.Fatal("顶面下方的碰撞盒没有被水流推动")
	}

	// 含水底半砖：水面 8/9，站在砖顶（y+0.5）的碰撞盒仍与水面相交；
	// 抬到 y+0.95（水面之上）后不再相交。
	wet := wetSlabState(t, "bottom")
	w.SetBlock(x, y, z, wet)
	if px, _, pz := instance.itemWaterFlowPush(w, box(float64(y)+0.5, float64(y)+1.3), 0, 0); math.Hypot(px, pz) == 0 {
		t.Fatal("站在含水半砖顶面的碰撞盒没有被水流推动")
	}
	if px, _, pz := instance.itemWaterFlowPush(w, box(float64(y)+0.95, float64(y)+1.5), 0, 0); math.Hypot(px, pz) != 0 {
		t.Fatalf("水面之上的碰撞盒推动 = (%v, %v), want 0", px, pz)
	}
}

// TestWaterloggedSourceRaisesAdjacentLevel 验证单个含水水源参与相邻流动水
// 的 tick 水位重算：amount 3（level 5）→ amount 7（level 1）。
func TestWaterloggedSourceRaisesAdjacentLevel(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidWaterlogged")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	wet := wetSlabState(t, "bottom")

	w.SetBlock(baseX+4, floorY, baseZ, wet)
	w.SetBlock(baseX+5, floorY, baseZ, mustFluidState(t, waterBlockName, 3))
	instance.scheduleFluidTick(dim, [3]int{baseX + 5, floorY, baseZ}, 1)
	instance.tickFluids()
	if name, level, ok := fluidProps(t, instance, baseX+5, floorY, baseZ); !ok || name != waterBlockName || level != "1" {
		t.Fatalf("含水水源旁流动水 = (%q, level %q, ok=%v), want water level 1", name, level, ok)
	}
	if got := w.BlockAt(baseX+4, floorY, baseZ); got != wet {
		t.Fatalf("含水方块被替换: %d, want %d", got, wet)
	}
}

// TestWaterloggedSourcesMakeInfiniteWater 验证两个含水水源 + 下方固体按
// 无限水规则把中间流动水变成水源，且含水方块自身不扩散/不被替换。
func TestWaterloggedSourcesMakeInfiniteWater(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidInfiniteSrc")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	wet := wetSlabState(t, "bottom")

	w.SetBlock(baseX-1, floorY, baseZ, wet)
	w.SetBlock(baseX+1, floorY, baseZ, wet)
	w.SetBlock(baseX, floorY, baseZ, mustFluidState(t, waterBlockName, 3))
	instance.scheduleFluidTick(dim, [3]int{baseX, floorY, baseZ}, 1)
	instance.tickFluids()
	if name, level, ok := fluidProps(t, instance, baseX, floorY, baseZ); !ok || name != waterBlockName || level != "0" {
		t.Fatalf("两个含水水源之间 = (%q, level %q, ok=%v), want source", name, level, ok)
	}
	for _, x := range []int{baseX - 1, baseX + 1} {
		if got := w.BlockAt(x, floorY, baseZ); got != wet {
			t.Fatalf("含水方块 (%d,%d,%d) 被替换: %d, want %d", x, floorY, baseZ, got, wet)
		}
	}

	// 含水方块自身不参与扩散：上方与水平相邻的空气不会被灌水。
	runTicks(instance, 5*6)
	for _, x := range []int{baseX - 1, baseX + 1} {
		if got := w.BlockAt(x, floorY, baseZ); got != wet {
			t.Fatalf("含水方块 (%d,%d,%d) 运行后 = %d, want %d", x, floorY, baseZ, got, wet)
		}
		if name, _, ok := fluidProps(t, instance, x, floorY+1, baseZ); ok && name == waterBlockName {
			t.Fatalf("含水方块向 (%d,%d,%d) 扩散了水", x, floorY+1, baseZ)
		}
	}
}

// TestWaterloggedFaceControlsFalling 验证 canPassThroughWall：上方含水方块
// 的实体碰撞形状决定下方水是否被标记为下落。
func TestWaterloggedFaceControlsFalling(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidLevelFace")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	x, y, z := baseX, floorY, baseZ
	water := mustFluidState(t, waterBlockName, 3)

	// 底半砖的底面完整覆盖共享面：下方水不落下；没有横向源 → 消失。
	bottom := wetSlabState(t, "bottom")
	w.SetBlock(x, y, z, water)
	w.SetBlock(x, y+1, z, bottom)
	instance.scheduleFluidTick(dim, [3]int{x, y, z}, 1)
	instance.tickFluids()
	if state := w.BlockAt(x, y, z); state != world.AirBlock {
		name, _, _ := registry.StateProps(state)
		t.Fatalf("底半砖下方水 = %q, want 空气", name)
	}
	if got := w.BlockAt(x, y+1, z); got != bottom {
		t.Fatalf("含水底半砖被修改: %d, want %d", got, bottom)
	}

	// 顶半砖的底面不在共享面上：上方的含水水源让下方水变为下落 level 8。
	top := wetSlabState(t, "top")
	w.SetBlock(x, y, z, water)
	w.SetBlock(x, y+1, z, top)
	instance.scheduleFluidTick(dim, [3]int{x, y, z}, 1)
	instance.tickFluids()
	if name, level, ok := fluidProps(t, instance, x, y, z); !ok || name != waterBlockName || level != "8" {
		t.Fatalf("顶半砖下方水 = (%q, level %q, ok=%v), want water level 8", name, level, ok)
	}
}

// TestWaterloggedFullCubeBlocksHorizontalLevel 验证横向 canPassThroughWall：
// 完整方块形状的含水方块不会作为相邻流动水的水位来源。
func TestWaterloggedFullCubeBlocksHorizontalLevel(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidLevelCube")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	x, y, z := baseX, floorY, baseZ

	dry, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{
		"type": "double", "waterlogged": "false",
	})
	if !ok {
		t.Fatal("oak_slab double 状态缺失")
	}
	wet, ok := registry.WaterloggedState(dry, true)
	if !ok || !registry.IsWaterloggedState(wet) {
		t.Fatal("oak_slab double 含水状态缺失")
	}
	if !fullCubeState(wet) {
		t.Fatalf("double oak_slab 含水状态的碰撞形状不是完整方块（测试前提失效）")
	}
	w.SetBlock(x, y, z, mustFluidState(t, waterBlockName, 3))
	w.SetBlock(x+1, y, z, wet)
	instance.scheduleFluidTick(dim, [3]int{x, y, z}, 1)
	instance.tickFluids()
	if state := w.BlockAt(x, y, z); state != world.AirBlock {
		name, _, _ := registry.StateProps(state)
		t.Fatalf("完整含水方块旁的流动水 = %q, want 空气（共享面被遮挡）", name)
	}
	if got := w.BlockAt(x+1, y, z); got != wet {
		t.Fatalf("含水方块被修改: %d, want %d", got, wet)
	}
}

// TestFluidSlopePathSkipsSources 验证 getSlopeDistance 的 canPassThrough：
// 找坡路径不会穿过同种源流体（源方块不是可扩散的流动路径）。
func TestFluidSlopePathSkipsSources(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidLevelSlope")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	dim := world.DimensionOverworld

	// (baseX+1) 为空、(baseX+2) 为水源、(baseX+3) 下方是坑。
	// 用石墙封住斜向绕行，使唯一路径必须穿过 (baseX+2)。
	source, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	w.SetBlock(baseX+1, floorY, baseZ, world.AirBlock)
	w.SetBlock(baseX+2, floorY, baseZ, source)
	w.SetBlock(baseX+3, floorY, baseZ, world.AirBlock)
	w.SetBlock(baseX+2, floorY-1, baseZ, world.StoneBlock)
	w.SetBlock(baseX+3, floorY-1, baseZ, world.AirBlock)
	for _, x := range []int{baseX + 1, baseX + 2, baseX + 3} {
		w.SetBlock(x, floorY, baseZ-1, world.StoneBlock)
		w.SetBlock(x, floorY, baseZ+1, world.StoneBlock)
	}

	ctx := newFluidSpreadContext(instance, w)
	from := [3]int{baseX + 1, floorY, baseZ}
	got := instance.fluidSlopeDistanceTo(w, dim, from, 1, "west", w.BlockAt(from[0], from[1], from[2]), waterBlockName, ctx)
	if got != 1000 {
		t.Fatalf("穿过水源的找坡距离 = %d, want 1000", got)
	}

	// 把源换成流动水后，路径可穿过并找到 2 格外的水孔。
	w.SetBlock(baseX+2, floorY, baseZ, mustFluidState(t, waterBlockName, 7))
	ctx = newFluidSpreadContext(instance, w)
	got = instance.fluidSlopeDistanceTo(w, dim, from, 1, "west", w.BlockAt(from[0], from[1], from[2]), waterBlockName, ctx)
	if got != 2 {
		t.Fatalf("穿过流动水的找坡距离 = %d, want 2", got)
	}
}

// TestFluidDecaysAfterWaterloggedSourceRemoved 验证相邻含水水源移除后，
// 依赖它的流动水在下一次计划刻回落到无源状态并消失。
func TestFluidDecaysAfterWaterloggedSourceRemoved(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidLevelDecay")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	dim := world.DimensionOverworld

	wet := wetSlabState(t, "bottom")
	dry := drySlabState(t, "bottom")
	w.SetBlock(baseX, floorY, baseZ, wet)
	w.SetBlock(baseX+1, floorY, baseZ, mustFluidState(t, waterBlockName, 7))
	instance.scheduleFluidTick(dim, [3]int{baseX + 1, floorY, baseZ}, 1)
	instance.tickFluids()
	if name, level, ok := fluidProps(t, instance, baseX+1, floorY, baseZ); !ok || name != waterBlockName || level != "1" {
		t.Fatalf("含水水源旁水 = (%q, level %q, ok=%v), want water level 1", name, level, ok)
	}

	// 方块更新路径：干半砖替换含水半砖后通知邻接流体。
	if !w.SetBlock(baseX, floorY, baseZ, dry) {
		t.Fatal("无法移除含水方块")
	}
	instance.updateFluidsAround(dim, baseX, floorY, baseZ)
	runTicks(instance, 5*12)
	for dx := 1; dx <= 8; dx++ {
		if name, _, ok := fluidProps(t, instance, baseX+dx, floorY, baseZ); ok && name == waterBlockName {
			t.Fatalf("水源移除后 (%d,%d,%d) 仍残留水", baseX+dx, floorY, baseZ)
		}
	}
	if got := w.BlockAt(baseX, floorY, baseZ); got != dry {
		t.Fatalf("干半砖被流体修改: %d, want %d", got, dry)
	}
}

// TestWaterloggedSourceStaysContained 验证含水方块自身不会在流体 tick 或
// 邻居通知中扩散或失去水源（原版 SimpleWaterloggedBlock 的稳定水源语义）。
func TestWaterloggedSourceStaysContained(t *testing.T) {
	instance := newFluidLevelServer(t, "FluidContained")
	baseX, floorY, baseZ := fluidBase(t, instance)
	w := instance.testWorld()
	dim := world.DimensionOverworld
	wet := wetSlabState(t, "bottom")

	w.SetBlock(baseX, floorY, baseZ, wet)
	instance.updateFluidsAround(dim, baseX, floorY, baseZ)
	runTicks(instance, 5*4)
	if got := w.BlockAt(baseX, floorY, baseZ); got != wet {
		t.Fatalf("含水方块状态 = %d, want %d", got, wet)
	}
	for _, pos := range [][3]int{
		{baseX, floorY + 1, baseZ},
		{baseX + 1, floorY, baseZ},
		{baseX - 1, floorY, baseZ},
		{baseX, floorY, baseZ + 1},
		{baseX, floorY, baseZ - 1},
	} {
		if name, _, ok := fluidProps(t, instance, pos[0], pos[1], pos[2]); ok && name == waterBlockName {
			t.Fatalf("含水方块向 %v 扩散了水", pos)
		}
	}
}
