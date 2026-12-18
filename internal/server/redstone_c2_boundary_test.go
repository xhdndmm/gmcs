//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// C2 红石/方块实体/容器边界补充测试。

// TestC2ComparatorContainerUsesStackMax 验证比较器容器填充度按每种物品的
// 最大堆叠数计算：潜影盒是不可堆叠物品（max_stack_size=1），两个潜影盒
// 在 27 槽箱子中的填充度为 2/27，输出 floor(2/27*14)+1 = 2；若误按 64
// 计算会得到 1。
func TestC2ComparatorContainerUsesStackMax(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	baseX, floorY, baseZ := fluidBase(t, instance)
	chestX, chestY, chestZ := baseX, floorY+1, baseZ
	chestState, ok := registry.BlockStateIDs[plainChestBlockName]
	if !ok {
		t.Fatal("缺少箱子方块状态")
	}
	w.SetBlock(chestX, chestY, chestZ, chestState)
	boxID := mustItemID(t, shulkerBoxTestBlockName)
	contents := make([]item.Stack, 27)
	contents[0] = item.Stack{ItemID: boxID, Count: 1}
	contents[1] = item.Stack{ItemID: boxID, Count: 1}
	seedChestContents(t, instance, plainChestBlockName, chestX, chestY, chestZ, contents)
	if got := instance.containerAnalogSignal(w, [3]int{chestX, chestY, chestZ}); got != 2 {
		t.Fatalf("两个不可堆叠潜影盒的容器信号 = %d, want 2", got)
	}
}

// TestC2PistonPreservesWaterloggedState 验证活塞推动含水方块时完整保留
// waterlogged 状态（移动目标格仍是同一含水状态，不被替换为干方块/水）。
func TestC2PistonPreservesWaterloggedState(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	instance, _ := joinServer(t, cfg, "C2PistonWater")
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	clearRedstoneArea(instance, baseX-1, y, baseZ, 4, 1, 0)
	placeState(t, instance, baseX-1, y, baseZ, leverName,
		map[string]string{"face": "floor", "facing": "north", "powered": "false"})
	placePiston(t, instance, baseX, y, baseZ, pistonName, "east")
	wet, ok := registry.BlockStateWithProps("minecraft:oak_slab", map[string]string{
		"type": "bottom", "waterlogged": "true",
	})
	if !ok {
		t.Fatal("缺少含水半砖状态")
	}
	instance.testWorld().SetBlock(baseX+1, y, baseZ, wet)
	toggleLever(t, instance, baseX-1, y, baseZ)
	instance.tickRedstone()
	if got := instance.testWorld().BlockAt(baseX+2, y, baseZ); got != wet {
		name, props, _ := registry.StateProps(got)
		t.Fatalf("活塞推动后的方块 = %s %v, want 含水半砖 %d", name, props, wet)
	}
}
