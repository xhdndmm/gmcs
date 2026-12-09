//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海龟蛋（minecraft:turtle_egg）踩踏破坏测试。
//
// 规则（见 blocks.go 的 tryTrampleTurtleEgg 与 block_drops.go 的 turtle egg 分支）：
//   - 实体脚下是海龟蛋时按概率破坏：站在蛋上每 tick 1/100，落到蛋上 1/3；
//     未命中时不改方块、不产生掉落，未踩踏的蛋也不会掉落；
//   - 命中后移除方块，掉落池固定 1 个海龟蛋，与 eggs 属性（1–4）无关；
//   - 精准采集同样只掉 1 个海龟蛋；
//   - 非海龟蛋方块不受影响。

// turtleEggStates 返回海龟蛋的全部方块状态。注册表没有海龟蛋的属性表
// （registry.StateProps 返回 false），因此按状态区间遍历，不假设 eggs/
// hatch 的具体排列。
func turtleEggStates(t *testing.T) []uint16 {
	t.Helper()
	start, ok := registry.BlockStateIDs["minecraft:turtle_egg"]
	if !ok {
		t.Fatal("缺少海龟蛋方块状态")
	}
	blockRange, ok := registry.BlockStateRangeOf(start)
	if !ok {
		t.Fatal("缺少海龟蛋状态区间")
	}
	states := make([]uint16, 0, blockRange.End-blockRange.Start+1)
	for state := blockRange.Start; state <= blockRange.End; state++ {
		states = append(states, state)
	}
	if len(states) < 2 {
		t.Fatalf("海龟蛋状态数 = %d，want 多蛋状态（1–4 个蛋）", len(states))
	}
	return states
}

// turtleEggDropItems 返回世界中当前的掉落物实体快照。
func turtleEggDropItems(instance *Server) []*itemEntity {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	dropped := make([]*itemEntity, 0, len(instance.items))
	for _, e := range instance.items {
		dropped = append(dropped, e)
	}
	return dropped
}

// trampleTurtleEgg 反复结算踩踏直到命中（返回 true）或达到次数上限。
func trampleTurtleEgg(instance *Server, x, y, z int, fall float64, attempts int) bool {
	w := instance.testWorld()
	for i := 0; i < attempts; i++ {
		if instance.tryTrampleTurtleEgg(world.DimensionOverworld, w,
			float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, fall) {
			return true
		}
	}
	return false
}

// TestTurtleEggTrampleBreaksBlock 验证踩踏海龟蛋会按概率破坏方块，且未踩踏时
// 蛋块既不变也不掉落。
func TestTurtleEggTrampleBreaksBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	eggY := groundY + 1
	egg, ok := registry.BlockStateIDs["minecraft:turtle_egg"]
	if !ok {
		t.Fatal("缺少海龟蛋方块状态")
	}
	if !w.SetBlock(x, eggY, z, egg) {
		t.Fatal("SetBlock(海龟蛋) 失败")
	}

	// 未踩踏：方块保持海龟蛋，且没有任何掉落物。
	if name, _ := registry.BlockNameByState(w.BlockAt(x, eggY, z)); name != "minecraft:turtle_egg" {
		t.Fatalf("放置后方块 = %s，want minecraft:turtle_egg", name)
	}
	if dropped := turtleEggDropItems(instance); len(dropped) != 0 {
		t.Fatalf("未踩踏就产生了 %d 个掉落物", len(dropped))
	}

	// 站在蛋上（fall = 0）反复结算：1/100 概率，几千次内必然命中。
	if !trampleTurtleEgg(instance, x, eggY, z, 0, 5000) {
		t.Fatal("踩踏 5000 次仍未破坏海龟蛋")
	}
	if state := w.BlockAt(x, eggY, z); state != world.AirBlock {
		name, _ := registry.BlockNameByState(state)
		t.Fatalf("踩踏命中后方块 = %s，want 空气", name)
	}
	if dropped := turtleEggDropItems(instance); len(dropped) != 1 {
		t.Fatalf("踩踏破坏生成 %d 个掉落物实体，want 1", len(dropped))
	}
}

// TestTurtleEggTrampleDropsOneEggPerState 验证任一 egg 状态（含多蛋状态）被
// 踩踏破坏时都只掉 1 个海龟蛋；已破坏的蛋块不会重复掉落。
func TestTurtleEggTrampleDropsOneEggPerState(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	eggY := groundY + 1
	eggItemID := mustItemID(t, "minecraft:turtle_egg")

	for i, state := range turtleEggStates(t) {
		if !w.SetBlock(x, eggY, z, state) {
			t.Fatalf("SetBlock(海龟蛋 %d) 失败", state)
		}
		if !trampleTurtleEgg(instance, x, eggY, z, 0, 5000) {
			t.Fatalf("海龟蛋状态 %d 踩踏 5000 次仍未破坏", state)
		}
		dropped := turtleEggDropItems(instance)
		if len(dropped) != i+1 {
			t.Fatalf("状态 %d 破坏后掉落物实体数 = %d，want %d", state, len(dropped), i+1)
		}
		last := dropped[len(dropped)-1]
		if last.Stack.ItemID != eggItemID || last.Stack.Count != 1 {
			t.Fatalf("状态 %d 掉落 = 物品 %d × %d，want 海龟蛋 × 1",
				state, last.Stack.ItemID, last.Stack.Count)
		}
		// 方块已被移除，再结算不会重复掉落。
		if trampleTurtleEgg(instance, x, eggY, z, 0, 1) {
			t.Fatalf("状态 %d 的蛋块破坏后仍被踩踏命中", state)
		}
		if after := turtleEggDropItems(instance); len(after) != i+1 {
			t.Fatalf("破坏后再踩踏新增了掉落物：%d → %d", i+1, len(after))
		}
	}
}

// TestTurtleEggSilkTouchDropsOneEgg 验证精准采集挖掘海龟蛋只掉 1 个蛋
// （与原版一致：掉落池 rolls = 1，多蛋状态不倍增），空手/时运同样为 1 个。
func TestTurtleEggSilkTouchDropsOneEgg(t *testing.T) {
	instance := newHopperTestServer(t)
	silkID, ok := registry.EnchantmentID("minecraft:silk_touch")
	if !ok {
		t.Fatal("缺少精准采集附魔")
	}
	fortuneID, ok := registry.EnchantmentID("minecraft:fortune")
	if !ok {
		t.Fatal("缺少时运附魔")
	}
	silkHeld := item.Stack{ItemID: mustItemID(t, "minecraft:diamond_shovel"), Count: 1,
		Enchantments: []item.EnchantmentEntry{{ID: silkID, Level: 1}}}
	fortuneHeld := item.Stack{ItemID: mustItemID(t, "minecraft:diamond_shovel"), Count: 1,
		Enchantments: []item.EnchantmentEntry{{ID: fortuneID, Level: 3}}}

	for _, state := range turtleEggStates(t) {
		for _, held := range []struct {
			name  string
			stack item.Stack
		}{
			{"空手", item.Empty()},
			{"精准采集", silkHeld},
			{"时运 III", fortuneHeld},
		} {
			drops := instance.blockDrops(state, held.stack)
			if len(drops) != 1 || drops[0].Item != "minecraft:turtle_egg" ||
				drops[0].Count != 1 {
				t.Fatalf("状态 %d（%s）掉落 = %+v，want minecraft:turtle_egg×1",
					state, held.name, drops)
			}
		}
	}
}

// TestTurtleEggTrampleIgnoresOtherBlocks 验证非海龟蛋方块不受踩踏影响：
// 石头在同样的踩踏调用下既不变为空气，也不产生掉落。
func TestTurtleEggTrampleIgnoresOtherBlocks(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	stoneY := groundY + 1
	if !w.SetBlock(x, stoneY, z, world.StoneBlock) {
		t.Fatal("SetBlock(石头) 失败")
	}
	for i := 0; i < 500; i++ {
		if instance.tryTrampleTurtleEgg(world.DimensionOverworld, w,
			float64(x)+0.5, float64(stoneY)+0.5, float64(z)+0.5, 0) {
			t.Fatal("踩踏命中了非海龟蛋方块")
		}
		if instance.tryTrampleTurtleEgg(world.DimensionOverworld, w,
			float64(x)+0.5, float64(stoneY)+0.5, float64(z)+0.5, 3) {
			t.Fatal("落地判定命中了非海龟蛋方块")
		}
	}
	if state := w.BlockAt(x, stoneY, z); state != world.StoneBlock {
		t.Fatalf("石头被踩踏修改为 %d", state)
	}
	if dropped := turtleEggDropItems(instance); len(dropped) != 0 {
		t.Fatalf("非海龟蛋方块产生了 %d 个掉落物", len(dropped))
	}
}

// TestTurtleEggFallBreaksFasterThanStep 验证落到蛋上（fallOn，1/3）比站在蛋上
// （stepOn，1/100）更快命中：同样的尝试次数内落地判定必然破坏蛋块。
func TestTurtleEggFallBreaksFasterThanStep(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 40, 40
	groundY := hopperTestPad(t, instance, x, z, 4)
	w := instance.testWorld()
	eggY := groundY + 1
	egg, ok := registry.BlockStateIDs["minecraft:turtle_egg"]
	if !ok {
		t.Fatal("缺少海龟蛋方块状态")
	}
	if !w.SetBlock(x, eggY, z, egg) {
		t.Fatal("SetBlock(海龟蛋) 失败")
	}
	// 1/3 概率：200 次内不命中的概率约为 (2/3)^200 ≈ 1e-35。
	if !trampleTurtleEgg(instance, x, eggY, z, 3, 200) {
		t.Fatal("落到蛋上 200 次仍未破坏海龟蛋")
	}
	if state := w.BlockAt(x, eggY, z); state != world.AirBlock {
		name, _ := registry.BlockNameByState(state)
		t.Fatalf("落地命中后方块 = %s，want 空气", name)
	}
	if dropped := turtleEggDropItems(instance); len(dropped) != 1 {
		t.Fatalf("落地破坏生成 %d 个掉落物实体，want 1", len(dropped))
	}
}
