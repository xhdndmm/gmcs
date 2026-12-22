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

// TestExecuteIfItemsBlockContainer 验证 /execute if items block 读取容器
// 槽位并支持 container.N 与数字槽位、物品名谓词。
func TestExecuteIfItemsBlockContainer(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	w := instance.testWorld()
	chestState := containerBlockStateForTest(t, "minecraft:chest")
	if !w.SetBlock(6, 70, 6, chestState) {
		t.Fatal("SetBlock chest failed")
	}
	entity, err := w.BlockEntityAt(6, 70, 6)
	if err != nil {
		t.Fatal(err)
	}
	if entity.TypeID == 0 {
		if id, ok := registryBlockEntityTypeID("minecraft:chest"); ok {
			entity.TypeID = id
		}
	}
	diamond, err := item.FromName("minecraft:diamond", 2)
	if err != nil {
		t.Fatal(err)
	}
	entity.Items = []world.ContainerItem{{ItemID: diamond.ItemID, Count: 2}}
	if err := w.SetBlockEntity(6, 70, 6, entity); err != nil {
		t.Fatal(err)
	}
	stone := blockStateForTest(t, "minecraft:stone")
	instance.handleCommand(player, "/execute if items block 6 70 6 container.0 minecraft:diamond run setblock 15 70 15 minecraft:stone")
	if w.BlockAt(15, 70, 15) != stone {
		t.Fatalf("容器槽位 0 diamond 应匹配（输出 %q）", sessionOutputText(t, buffer.Bytes()))
	}
	// 0b 表示 slot 字段是 byte，ensure helper 能读；不匹配槽位不执行。
	instance.handleCommand(player, "/execute if items block 6 70 6 container.1 minecraft:diamond run setblock 16 70 16 minecraft:stone")
	if w.BlockAt(16, 70, 16) != world.AirBlock {
		t.Fatal("空槽位不应匹配 diamond")
	}
	// 数字槽位形式也应支持。
	instance.handleCommand(player, "/execute if items block 6 70 6 0 #minecraft:diamond_tool run setblock 17 70 17 minecraft:stone")
	if w.BlockAt(17, 70, 17) != world.AirBlock {
		t.Fatal("钻石不是 diamond_tool 标签，不应匹配")
	}
}

func containerBlockStateForTest(t *testing.T, name string) uint16 {
	t.Helper()
	state, err := registry.BlockStateID(name)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func blockStateForTest(t *testing.T, name string) uint16 {
	t.Helper()
	state, err := registry.BlockStateID(name)
	if err != nil {
		t.Fatal(err)
	}
	return state
}

func registryBlockEntityTypeID(name string) (int32, bool) {
	return registry.StaticEntryID("minecraft:block_entity_type", name)
}
