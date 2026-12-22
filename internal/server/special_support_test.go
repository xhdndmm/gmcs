//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 洞穴藤蔓与大滴水叶/茎的支撑移除回归测试。
//
// 原版依据（1.21.11 反编译）：
//   - GrowingPlantBlock（edj）canSurvive：洞穴藤蔓上方必须是同族藤蔓或
//     底面完整坚固的方块；
//   - BigDripleafBlock（dzn）canSurvive：下方必须是 big_dripleaf、
//     big_dripleaf_stem 或 minecraft:big_dripleaf_placeable 标签方块；
//   - BigDripleafStemBlock（dzo）canSurvive：下方是茎/可种植方块且上方是
//     茎/叶片。任一支撑被破坏后相连的整条链都应移除并掉落。

func specialSupportTestDropCount(t *testing.T, instance *Server, itemName string) int32 {
	t.Helper()
	itemID := mustItemID(t, itemName)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var total int32
	for _, entity := range instance.items {
		if entity.Dim != world.DimensionOverworld || entity.Stack.ItemID != itemID {
			continue
		}
		total += entity.Stack.Count
	}
	return total
}

// TestCaveVinesDropWhenCeilingRemoved 验证洞穴藤蔓在上方支撑消失后整链移除，
// 且只由带浆果的藤蔓结算发光浆果掉落。
func TestCaveVinesDropWhenCeilingRemoved(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 8)
	x, z := 0, 0
	ceilingY := groundY + 5
	stone := registry.BlockStateIDs["minecraft:stone"]
	plant := caveVinesTestPlantState(t, true) // 带浆果本体
	head := caveVinesTestHeadState(t, 3, false)
	if !w.SetBlock(x, ceilingY, z, stone) ||
		!w.SetBlock(x, ceilingY-1, z, plant) ||
		!w.SetBlock(x, ceilingY-2, z, head) {
		t.Fatal("搭建洞穴藤蔓测试结构失败")
	}

	// 支撑仍在时一次邻居更新不应误删藤蔓。
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, ceilingY, z, int32(stone))
	if w.BlockAt(x, ceilingY-1, z) != plant || w.BlockAt(x, ceilingY-2, z) != head {
		t.Fatal("支撑仍在时洞穴藤蔓被误删")
	}

	w.SetBlock(x, ceilingY, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, ceilingY, z, int32(world.AirBlock))
	if got := w.BlockAt(x, ceilingY-1, z); got != world.AirBlock {
		t.Fatalf("失去支撑的藤蔓本体未移除：state=%d", got)
	}
	if got := w.BlockAt(x, ceilingY-2, z); got != world.AirBlock {
		t.Fatalf("失去支撑的藤蔓尖端未移除：state=%d", got)
	}
	if got := specialSupportTestDropCount(t, instance, "minecraft:glow_berries"); got != 1 {
		t.Fatalf("洞穴藤蔓掉落发光浆果 = %d，want 1", got)
	}
}

// TestCaveVinesKeepWhenSturdySlabAbove 验证底面完整的底半砖可支撑洞穴藤蔓
// （isFaceSturdy(DOWN) 用碰撞形状底面近似）。
func TestCaveVinesKeepWhenSturdySlabAbove(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 8)
	x, z := 0, 0
	slab, ok := registry.StateWithProps("minecraft:oak_slab", map[string]string{
		"type": "bottom", "waterlogged": "false",
	})
	if !ok {
		t.Fatal("缺少 oak_slab bottom 状态")
	}
	head := caveVinesTestHeadState(t, 1, false)
	if !w.SetBlock(x, groundY+4, z, slab) || !w.SetBlock(x, groundY+3, z, head) {
		t.Fatal("搭建半砖支撑测试结构失败")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, groundY+4, z, int32(slab))
	if got := w.BlockAt(x, groundY+3, z); got != head {
		t.Fatalf("底半砖支撑的洞穴藤蔓被误删：state=%d want=%d", got, head)
	}
}

// TestBigDripleafChainDropsWhenGroundRemoved 验证大滴水叶与茎在下方可种植
// 方块被移除后整列消失，只掉落一个 big_dripleaf 物品。
func TestBigDripleafChainDropsWhenGroundRemoved(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 8)
	x, z := 0, 0
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	stem := registry.BlockStateIDs[bigDripleafStemBlockName]
	leaf := registry.BlockStateIDs[bigDripleafBlockName]
	if !registry.BlockTagContains(bigDripleafPlaceableTag, dirt) {
		t.Fatal("dirt 应属于 big_dripleaf_placeable 标签")
	}
	if !w.SetBlock(x, groundY, z, dirt) ||
		!w.SetBlock(x, groundY+1, z, stem) ||
		!w.SetBlock(x, groundY+2, z, stem) ||
		!w.SetBlock(x, groundY+3, z, leaf) {
		t.Fatal("搭建大滴水叶测试结构失败")
	}

	// 支撑完整时邻居更新不应破坏链。
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, groundY, z, int32(dirt))
	if w.BlockAt(x, groundY+1, z) != stem || w.BlockAt(x, groundY+3, z) != leaf {
		t.Fatal("支撑完整时大滴水叶链被误删")
	}

	w.SetBlock(x, groundY, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, groundY, z, int32(world.AirBlock))
	for dy := 1; dy <= 3; dy++ {
		if got := w.BlockAt(x, groundY+dy, z); got != world.AirBlock {
			t.Fatalf("失去地面支撑后 (%d,%d) 未移除：state=%d", x, groundY+dy, got)
		}
	}
	if got := specialSupportTestDropCount(t, instance, bigDripleafBlockName); got != 1 {
		t.Fatalf("大滴水叶掉落数量 = %d，want 1", got)
	}
}

// TestBigDripleafStemsDropWhenLeafRemoved 验证上方叶片被移除后下方整列茎
// 因缺少“上方为茎或叶片”的支撑而全部消失。
func TestBigDripleafStemsDropWhenLeafRemoved(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 8)
	x, z := 0, 0
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	stem := registry.BlockStateIDs[bigDripleafStemBlockName]
	leaf := registry.BlockStateIDs[bigDripleafBlockName]
	if !w.SetBlock(x, groundY, z, dirt) ||
		!w.SetBlock(x, groundY+1, z, stem) ||
		!w.SetBlock(x, groundY+2, z, stem) ||
		!w.SetBlock(x, groundY+3, z, leaf) {
		t.Fatal("搭建大滴水叶测试结构失败")
	}

	w.SetBlock(x, groundY+3, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, groundY+3, z, int32(world.AirBlock))
	for dy := 1; dy <= 2; dy++ {
		if got := w.BlockAt(x, groundY+dy, z); got != world.AirBlock {
			t.Fatalf("叶片移除后茎 (%d,%d) 未移除：state=%d", x, groundY+dy, got)
		}
	}
	if got := w.BlockAt(x, groundY, z); got != dirt {
		t.Fatalf("地面方块不应被移除：state=%d want=%d", got, dirt)
	}
}

// TestSpecialSupportBreaksWhenSupportReplacedByNonSupportBlock 验证支撑方块被
// 替换为“非空气但不满足支撑条件”的方块时，同样触发洞穴藤蔓/大滴水叶移除，
// 而不只响应空气更新。
func TestSpecialSupportBreaksWhenSupportReplacedByNonSupportBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 10)
	x, z := 0, 0
	stone := registry.BlockStateIDs["minecraft:stone"]
	torch, ok := registry.BlockStateIDs["minecraft:torch"]
	if !ok {
		t.Fatal("缺少 minecraft:torch")
	}
	dirt := registry.BlockStateIDs["minecraft:dirt"]
	stem := registry.BlockStateIDs[bigDripleafStemBlockName]
	leaf := registry.BlockStateIDs[bigDripleafBlockName]

	// 洞穴藤蔓上方支撑：stone → torch（无完整底面），整链应移除。
	ceilingY := groundY + 7
	head := caveVinesTestHeadState(t, 2, false)
	if !w.SetBlock(x, ceilingY, z, stone) || !w.SetBlock(x, ceilingY-1, z, head) {
		t.Fatal("搭建洞穴藤蔓非空气支撑测试失败")
	}
	if !w.SetBlock(x, ceilingY, z, torch) {
		t.Fatal("替换洞穴藤蔓支撑为火把失败")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, ceilingY, z, int32(torch))
	if got := w.BlockAt(x, ceilingY-1, z); got != world.AirBlock {
		t.Fatalf("支撑替换为火把后洞穴藤蔓未移除：state=%d", got)
	}

	// 大滴水叶下方支撑：dirt → torch，叶与茎应全部移除。
	ground := groundY
	if !w.SetBlock(x, ground, z, dirt) ||
		!w.SetBlock(x, ground+1, z, stem) ||
		!w.SetBlock(x, ground+2, z, leaf) {
		t.Fatal("搭建大滴水叶非空气支撑测试失败")
	}
	if !w.SetBlock(x, ground, z, torch) {
		t.Fatal("替换大滴水叶支撑为火把失败")
	}
	instance.broadcastBlockUpdate(world.DimensionOverworld, x, ground, z, int32(torch))
	for dy := 1; dy <= 2; dy++ {
		if got := w.BlockAt(x, ground+dy, z); got != world.AirBlock {
			t.Fatalf("支撑替换为火把后大滴水叶链 (%d,%d) 未移除：state=%d", x, ground+dy, got)
		}
	}
}
