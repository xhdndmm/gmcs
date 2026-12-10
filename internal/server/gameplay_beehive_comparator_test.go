//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 蜂箱/蜂巢（minecraft:beehive / minecraft:bee_nest）的比较器模拟输出。
//
// 对照原版 1.21.11：BeehiveBlock.hasAnalogOutputSignal = true，
// getAnalogOutputSignal（即 BeehiveBlockEntity.getAnalogOutput）直接返回
// honey_level 方块状态值 0–5，与蜜蜂数量、蜂蜜存量无关。因此比较器背面直面
// 蜂箱时读该值，也能像读容器那样穿透一格导体方块读取它，且优先于容器填充度
// 计算（见 beehiveAnalogSignal）。
//
// 未验证项：蜜蜂归巢采蜜（fillBeeHive）在持有 entityMu 时改变 honey_level，
// 未额外触发红石邻居更新，比较器要到下一次方块更新才重新计算。

// beehiveComparatorRig 返回已加入的服务器/玩家，并在基准位置清出比较器
// (baseX) → 输入侧 (baseX+1) → 更后方 (baseX+2) 的朝东通路。
func beehiveComparatorRig(t *testing.T, name string) (*Server, *session, [3]int) {
	t.Helper()
	instance, player := newFishingUseServer(t, name)
	baseX, baseY, baseZ := redstoneBase(instance)
	y := baseY + 1
	for dx := -1; dx <= 3; dx++ {
		for dy := 0; dy <= 1; dy++ {
			instance.testWorld().SetBlock(baseX+dx, y+dy, baseZ, world.AirBlock)
		}
	}
	return instance, player, [3]int{baseX, y, baseZ}
}

// placeComparatorFacingEast 放置比较器（facing=east ⇒ 输入侧在 +X）。
func placeComparatorFacingEast(t *testing.T, instance *Server, pos [3]int) uint16 {
	t.Helper()
	return placeState(t, instance, pos[0], pos[1], pos[2], comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
}

// placeBeehiveState 放置指定 honey_level 的蜂箱/蜂巢。
func placeBeehiveState(t *testing.T, instance *Server, pos [3]int, blockName, honeyLevel string) uint16 {
	t.Helper()
	return placeState(t, instance, pos[0], pos[1], pos[2], blockName,
		map[string]string{"facing": "north", "honey_level": honeyLevel})
}

// TestBeehiveComparatorOutputHoneyLevel 验证比较器背面直面 bee_nest/beehive
// 时输出 honey_level 0–5。
func TestBeehiveComparatorOutputHoneyLevel(t *testing.T) {
	instance, _, comparatorPos := beehiveComparatorRig(t, "BeehiveCmpLevel")
	w := instance.testWorld()
	comparator := placeComparatorFacingEast(t, instance, comparatorPos)
	sourcePos := [3]int{comparatorPos[0] + 1, comparatorPos[1], comparatorPos[2]}

	for _, blockName := range []string{"minecraft:beehive", "minecraft:bee_nest"} {
		for level := 0; level <= 5; level++ {
			state := placeBeehiveState(t, instance, sourcePos, blockName, strconv.Itoa(level))
			if !instance.hasAnalogOutputSignal(state) {
				t.Fatalf("%s honey_level=%d 未被识别为比较器模拟输出源", blockName, level)
			}
			if got := instance.comparatorInputSignal(w, comparatorPos, comparator); got != level {
				t.Fatalf("%s honey_level=%d 比较器输入 = %d, want %d", blockName, level, got, level)
			}
			if got := instance.comparatorOutputSignal(w, comparatorPos, comparator); got != level {
				t.Fatalf("%s honey_level=%d 比较器输出 = %d, want %d", blockName, level, got, level)
			}
		}
	}
}

// TestBeehiveComparatorReadsThroughConductor 验证比较器像读容器那样穿透一格
// 导体方块读取后方的蜂巢。
func TestBeehiveComparatorReadsThroughConductor(t *testing.T) {
	instance, _, comparatorPos := beehiveComparatorRig(t, "BeehiveCmpThrough")
	w := instance.testWorld()
	comparator := placeComparatorFacingEast(t, instance, comparatorPos)
	placeBlockAt(t, instance, comparatorPos[0]+1, comparatorPos[1], comparatorPos[2], "minecraft:stone")
	sourcePos := [3]int{comparatorPos[0] + 2, comparatorPos[1], comparatorPos[2]}

	for level := 0; level <= 5; level++ {
		placeBeehiveState(t, instance, sourcePos, "minecraft:bee_nest", strconv.Itoa(level))
		if got := instance.comparatorOutputSignal(w, comparatorPos, comparator); got != level {
			t.Fatalf("穿透导体读取 honey_level=%d 的比较器输出 = %d, want %d", level, got, level)
		}
	}
}

// TestBeehiveComparatorUpdatesAfterHarvest 验证采集把 honey_level 从 5 重置为
// 0 后比较器经计划刻断电（原版方块状态变化触发邻居更新）。
func TestBeehiveComparatorUpdatesAfterHarvest(t *testing.T) {
	instance, player, comparatorPos := beehiveComparatorRig(t, "BeehiveCmpHarvest")
	w := instance.testWorld()
	placeComparatorFacingEast(t, instance, comparatorPos)
	sourcePos := [3]int{comparatorPos[0] + 1, comparatorPos[1], comparatorPos[2]}
	placeBeehiveState(t, instance, sourcePos, "minecraft:bee_nest", "5")

	instance.updateRedstoneAround(world.DimensionOverworld, sourcePos[0], sourcePos[1], sourcePos[2])
	for i := 0; i < 4; i++ {
		instance.tickRedstone()
	}
	if _, props := blockProps(t, instance, comparatorPos[0], comparatorPos[1], comparatorPos[2]); props["powered"] != "true" {
		t.Fatalf("满蜜蜂巢旁的比较器未上电：%+v", props)
	}

	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: mustItemID(t, "minecraft:glass_bottle"), Count: 1})
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: sourcePos[0], Y: sourcePos[1], Z: sourcePos[2], Direction: 1,
	})
	name, props, ok := registry.StateProps(w.BlockAt(sourcePos[0], sourcePos[1], sourcePos[2]))
	if !ok || name != "minecraft:bee_nest" || props["honey_level"] != "0" {
		t.Fatalf("采集后蜂巢 = %s %+v, want bee_nest honey_level=0", name, props)
	}

	for i := 0; i < 4; i++ {
		instance.tickRedstone()
	}
	if _, props := blockProps(t, instance, comparatorPos[0], comparatorPos[1], comparatorPos[2]); props["powered"] != "false" {
		t.Fatalf("采集后比较器未断电：%+v", props)
	}
}
