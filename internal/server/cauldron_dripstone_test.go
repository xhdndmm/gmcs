//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 滴水石锥向下方炼药锅滴水的回归测试。
//
// 原版行为（1.21.11 PointedDripstoneBlock/AbstractCauldronBlock）：
//   - 只有滴水石锥起点（vertical_direction=down 且上方不是 pointed_dripstone）
//     的随机刻会尝试转移流体；
//   - 水源位于锥体根部方块上方一格（根部是从起点向上穿过锥体后遇到的第一个
//     非 pointed_dripstone 方块）；
//   - 从锥尖向下穿过空气等可滴水方块，最多 10 格内找到炼药锅；
//   - 空锅/水位 1–2 的水锅每次 +1，满锅不变；细雪锅与岩浆锅不接收水滴；
//   - 水源必须是静止水，岩浆/流动水等其他流体不填水锅。

// dripstoneStateForTest 按 1.21.11 blocks.json 的 20 状态布局构造
// pointed_dripstone 状态：thickness(5) × vertical_direction(up/down) ×
// waterlogged(true/false)，waterlogged=true 在每组中排在前面。
func dripstoneStateForTest(t *testing.T, thickness int, stalactite, waterlogged bool) uint16 {
	t.Helper()
	defaultState, ok := registry.BlockStateIDs[pointedDripstoneBlockName]
	if !ok {
		t.Fatal("缺少 pointed_dripstone 默认状态")
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.Name != pointedDripstoneBlockName ||
		int(r.End-r.Start) != pointedDripstoneStateCount-1 {
		t.Fatalf("pointed_dripstone 状态区间异常：%+v ok=%v", r, ok)
	}
	vertical := 0 // up
	if stalactite {
		vertical = 1 // down
	}
	offset := thickness*pointedDripstoneStateStride + vertical*2
	if !waterlogged {
		offset++
	}
	return r.Start + uint16(offset)
}

// dripstoneTestStone 返回石头状态。
func dripstoneTestStone(t *testing.T) uint16 {
	t.Helper()
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	return stone
}

// dripstoneWaterSource 返回静止水源方块状态。
func dripstoneWaterSource(t *testing.T) uint16 {
	t.Helper()
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	return water
}

// placeDripstoneCauldronSetup 在干净测试平台上搭建
// water(source) / stone(root) / 滴水石锥 / cauldron 结构，返回锥体起点坐标。
func placeDripstoneCauldronSetup(t *testing.T, instance *Server, cauldronState, tipState, sourceState uint16) (x, startY, z int) {
	t.Helper()
	w := instance.testWorld()
	x, floorY, z := fluidBase(t, instance)
	if !w.SetBlock(x, floorY, z, cauldronState) {
		t.Fatal("放置炼药锅失败")
	}
	if !w.SetBlock(x, floorY+1, z, tipState) {
		t.Fatal("放置滴水石锥失败")
	}
	if !w.SetBlock(x, floorY+2, z, dripstoneTestStone(t)) {
		t.Fatal("放置根部方块失败")
	}
	if !w.SetBlock(x, floorY+3, z, sourceState) {
		t.Fatal("放置滴液源失败")
	}
	return x, floorY + 1, z
}

// advanceCauldronDripTicks 推进指定数量的方块计划刻（测试辅助）。
func advanceCauldronDripTicks(instance *Server, ticks int) {
	for i := 0; i < ticks; i++ {
		instance.tickRedstoneOnce()
	}
}

// TestFillCauldronFromDripstoneRaisesLevel 验证空锅与水位 1–2 的水锅在
// 50 + (tipY - cauldronY) tick 延迟后只增加一级（原版
// PointedDripstoneBlock 调度 + LayeredCauldronBlock.receiveStalactiteDrip）。
func TestFillCauldronFromDripstoneRaisesLevel(t *testing.T) {
	for _, level := range []int{0, 1, 2} {
		level := level
		t.Run(fmt.Sprintf("level_%d", level), func(t *testing.T) {
			instance := newHopperTestServer(t)
			w := instance.testWorld()
			cauldron, ok := cauldronWaterState(level)
			if !ok {
				t.Fatalf("缺少水位 %d 的炼药锅状态", level)
			}
			tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
			x, tipY, z := placeDripstoneCauldronSetup(t, instance, cauldron, tip, dripstoneWaterSource(t))
			if !instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, tipY, z, w.BlockAt(x, tipY, z)) {
				t.Fatal("有效的滴水石锥结构应调度炼药锅计划刻")
			}
			// 原版延迟 = 50 + tipY - cauldronY = 51 tick。
			if got := w.BlockAt(x, tipY-1, z); got != cauldron {
				t.Fatalf("调度后未到期即改变炼药锅：state=%d want=%d", got, cauldron)
			}
			advanceCauldronDripTicks(instance, 50)
			if got := w.BlockAt(x, tipY-1, z); got != cauldron {
				t.Fatalf("第 50 tick 炼药锅提前变化：state=%d want=%d", got, cauldron)
			}
			advanceCauldronDripTicks(instance, 1)
			got, ok := cauldronLevel(w.BlockAt(x, tipY-1, z))
			if !ok || got != level+1 {
				t.Fatalf("滴水后水位 = %d (ok=%v), want %d", got, ok, level+1)
			}
		})
	}
}

// TestFillCauldronFromDripstoneFullCauldron 验证满水锅仍会调度计划刻，
// 但到期后保持满锅状态不变。
func TestFillCauldronFromDripstoneFullCauldron(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	full, ok := cauldronWaterState(3)
	if !ok {
		t.Fatal("缺少满水位炼药锅状态")
	}
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	x, tipY, z := placeDripstoneCauldronSetup(t, instance, full, tip, dripstoneWaterSource(t))
	if !instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, tipY, z, w.BlockAt(x, tipY, z)) {
		t.Fatal("满水锅仍应找到炼药锅并调度计划刻")
	}
	advanceCauldronDripTicks(instance, 51)
	if got := w.BlockAt(x, tipY-1, z); got != full {
		t.Fatalf("满水锅状态被改为 %d, want %d", got, full)
	}
}

// TestFillCauldronFromDripstoneNonWaterSource 验证岩浆源不会填充水锅
// （本项只实现原版的水滴转移，不对非水流体生效）。
func TestFillCauldronFromDripstoneNonWaterSource(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	empty, ok := cauldronWaterState(0)
	if !ok {
		t.Fatal("缺少空炼药锅状态")
	}
	lava, ok := fluidSourceState(lavaBlockName)
	if !ok {
		t.Fatal("缺少岩浆源状态")
	}
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	x, tipY, z := placeDripstoneCauldronSetup(t, instance, empty, tip, lava)
	if instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, tipY, z, w.BlockAt(x, tipY, z)) {
		t.Fatal("岩浆源不应填充水炼药锅")
	}
	if got := w.BlockAt(x, tipY-1, z); got != empty {
		t.Fatalf("非水源填充后炼药锅状态 = %d, want %d", got, empty)
	}
}

// TestFillCauldronFromDripstoneIgnoresOtherCauldrons 验证细雪锅与岩浆锅不会被
// 水滴修改。
func TestFillCauldronFromDripstoneIgnoresOtherCauldrons(t *testing.T) {
	for _, name := range []string{"minecraft:powder_snow_cauldron", "minecraft:lava_cauldron"} {
		name := name
		t.Run(name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			w := instance.testWorld()
			cauldron, ok := registry.BlockStateIDs[name]
			if !ok {
				t.Fatalf("缺少方块状态：%s", name)
			}
			tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
			x, tipY, z := placeDripstoneCauldronSetup(t, instance, cauldron, tip, dripstoneWaterSource(t))
			if instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, tipY, z, w.BlockAt(x, tipY, z)) {
				t.Fatalf("%s 不应接收水滴", name)
			}
			if got := w.BlockAt(x, tipY-1, z); got != cauldron {
				t.Fatalf("%s 被水滴改为 %d", name, got)
			}
		})
	}
}

// TestFillCauldronFromDripstoneMultiBlockStalactite 验证多格锥体：起点在上方
// （base），锥尖在最下方，水源在根部方块上方。
func TestFillCauldronFromDripstoneMultiBlockStalactite(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, floorY, z := fluidBase(t, instance)
	empty, ok := cauldronWaterState(0)
	if !ok {
		t.Fatal("缺少空炼药锅状态")
	}
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	base := dripstoneStateForTest(t, 4, true, false) // thickness=base
	if !w.SetBlock(x, floorY, z, empty) ||
		!w.SetBlock(x, floorY+1, z, tip) ||
		!w.SetBlock(x, floorY+2, z, base) ||
		!w.SetBlock(x, floorY+3, z, dripstoneTestStone(t)) ||
		!w.SetBlock(x, floorY+4, z, dripstoneWaterSource(t)) {
		t.Fatal("搭建多格滴水石锥失败")
	}
	if !instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, floorY+2, z, w.BlockAt(x, floorY+2, z)) {
		t.Fatal("多格滴水石锥应调度炼药锅计划刻")
	}
	advanceCauldronDripTicks(instance, 51)
	if got, ok := cauldronLevel(w.BlockAt(x, floorY, z)); !ok || got != 1 {
		t.Fatalf("多格锥体滴水后水位 = %d (ok=%v), want 1", got, ok)
	}
}

// TestFillCauldronFromDripstoneRequiresWaterAboveRoot 验证原版根方块语义：
// 水必须位于锥体根部方块上方一格；直接放在锥体起点正上方不构成滴液源。
func TestFillCauldronFromDripstoneRequiresWaterAboveRoot(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, floorY, z := fluidBase(t, instance)
	empty, ok := cauldronWaterState(0)
	if !ok {
		t.Fatal("缺少空炼药锅状态")
	}
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	if !w.SetBlock(x, floorY, z, empty) ||
		!w.SetBlock(x, floorY+1, z, tip) ||
		!w.SetBlock(x, floorY+2, z, dripstoneWaterSource(t)) {
		t.Fatal("搭建测试结构失败")
	}
	if instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, floorY+1, z, w.BlockAt(x, floorY+1, z)) {
		t.Fatal("水未位于根部方块上方时不应填充炼药锅")
	}
	if got := w.BlockAt(x, floorY, z); got != empty {
		t.Fatalf("炼药锅状态被改为 %d, want %d", got, empty)
	}
}

// TestFillCauldronFromDripstoneWaterloggedTip 验证含水锥尖不滴水（原版 canDrip
// 要求 waterlogged=false）。
func TestFillCauldronFromDripstoneWaterloggedTip(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	empty, ok := cauldronWaterState(0)
	if !ok {
		t.Fatal("缺少空炼药锅状态")
	}
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, true)
	x, tipY, z := placeDripstoneCauldronSetup(t, instance, empty, tip, dripstoneWaterSource(t))
	if instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, tipY, z, w.BlockAt(x, tipY, z)) {
		t.Fatal("含水锥尖不应填充炼药锅")
	}
	if got := w.BlockAt(x, tipY-1, z); got != empty {
		t.Fatalf("炼药锅状态被改为 %d, want %d", got, empty)
	}
}

// TestPointedDripstoneRandomTickRegistration 验证 pointed_dripstone 进入随机刻
// 登记表，并锁定原版水的转移概率 45/256。
func TestPointedDripstoneRandomTickRegistration(t *testing.T) {
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	if !isGrowableCropState(tip) {
		t.Fatal("pointed_dripstone 未登记进随机刻表")
	}
	if pointedDripstoneWaterTransferChance != 0.17578125 {
		t.Fatalf("水滴转移概率 = %v, want 0.17578125 (45/256)",
			pointedDripstoneWaterTransferChance)
	}
}

// TestPointedDripstoneWaterTransferChance 验证随机刻概率门槛使用原版 45/256：
// roll=0.17 通过、roll=0.18 拒绝，并且只有通过时才改变炼药锅。
func TestPointedDripstoneWaterTransferChance(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	empty, ok := cauldronWaterState(0)
	if !ok {
		t.Fatal("缺少空炼药锅状态")
	}
	tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
	x, tipY, z := placeDripstoneCauldronSetup(t, instance, empty, tip, dripstoneWaterSource(t))
	key := containerKey{dim: world.DimensionOverworld, x: x, y: tipY, z: z}
	state := w.BlockAt(x, tipY, z)

	if instance.tryPointedDripstoneWaterTransfer(w, key, state, 0.18) {
		t.Fatal("roll 0.18 不应触发水滴转移（阈值 45/256）")
	}
	if got := w.BlockAt(x, tipY-1, z); got != empty {
		t.Fatalf("被拒绝的 roll 改变了炼药锅：%d, want %d", got, empty)
	}
	if !instance.tryPointedDripstoneWaterTransfer(w, key, state, 0.17) {
		t.Fatal("roll 0.17 应调度水滴转移（阈值 45/256）")
	}
	if got := w.BlockAt(x, tipY-1, z); got != empty {
		t.Fatalf("调度后未到期即改变炼药锅：%d, want %d", got, empty)
	}
	advanceCauldronDripTicks(instance, 51)
	if got, ok := cauldronLevel(w.BlockAt(x, tipY-1, z)); !ok || got != 1 {
		t.Fatalf("通过概率门槛并到期后水位 = %d (ok=%v), want 1", got, ok)
	}
}

// TestCauldronDripRevalidatesAtScheduledTick 验证计划刻到期时会重新检查
// 上方锥尖/水源：结构在延迟期间被破坏后不再改变炼药锅。
func TestCauldronDripRevalidatesAtScheduledTick(t *testing.T) {
	for _, tc := range []struct {
		name   string
		remove func(t *testing.T, w *world.World, x, floorY, z int)
	}{
		{"水源被移除", func(t *testing.T, w *world.World, x, floorY, z int) {
			w.SetBlock(x, floorY+3, z, world.AirBlock)
		}},
		{"锥体被移除", func(t *testing.T, w *world.World, x, floorY, z int) {
			w.SetBlock(x, floorY+1, z, world.AirBlock)
		}},
	} {
		tc := tc
		t.Run(tc.name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			w := instance.testWorld()
			empty, ok := cauldronWaterState(0)
			if !ok {
				t.Fatal("缺少空炼药锅状态")
			}
			tip := dripstoneStateForTest(t, pointedDripstoneThicknessTip, true, false)
			x, tipY, z := placeDripstoneCauldronSetup(t, instance, empty, tip, dripstoneWaterSource(t))
			if !instance.fillCauldronFromDripstone(w, world.DimensionOverworld, x, tipY, z, w.BlockAt(x, tipY, z)) {
				t.Fatal("应调度炼药锅计划刻")
			}
			tc.remove(t, w, x, tipY-1, z)
			advanceCauldronDripTicks(instance, 51)
			if got := w.BlockAt(x, tipY-1, z); got != empty {
				t.Fatalf("结构失效后炼药锅仍被改变：state=%d want=%d", got, empty)
			}
		})
	}
}
