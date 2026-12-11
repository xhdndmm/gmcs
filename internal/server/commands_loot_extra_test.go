//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const lootCommandEmptyTableJSON = `{"pools":[{"rolls":0,"entries":[]}]}`

// installLootCommandChest 在测试世界放置一个箱子。
func installLootCommandChest(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	if !instance.testWorld().SetBlock(x, y, z, registry.BlockStateIDs["minecraft:chest"]) {
		t.Fatal("放置箱子失败")
	}
}

// installLootCommandChestItems 把槽位内容写入测试世界的箱子方块实体。
func installLootCommandChestItems(t *testing.T, instance *Server, x, y, z int, items []world.ContainerItem) {
	t.Helper()
	def := instance.containerDefs["minecraft:chest"]
	if def == nil {
		t.Fatal("缺少箱子容器定义")
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: def.BlockEntityTypeID,
		Items:  items,
	}); err != nil {
		t.Fatal(err)
	}
}

// lootCommandChestItems 读取测试世界箱子的槽位内容。
func lootCommandChestItems(t *testing.T, instance *Server, x, y, z int) []world.ContainerItem {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	return entity.Items
}

// TestLootInsertIntoContainer 验证 /loot insert 把表掉落插入箱子，同种物品
// 在同一槽位合并。
func TestLootInsertIntoContainer(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_insert_two_stone", lootCommandTwoStoneTableJSON)
	installLootCommandChest(t, instance, 0, 100, 0)

	buffer.Reset()
	instance.handleCommand(admin, "/loot insert 0 100 0 loot test:loot_insert_two_stone")

	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	items := lootCommandChestItems(t, instance, 0, 100, 0)
	if len(items) != 27 {
		t.Fatalf("箱子槽位数 = %d, want 27", len(items))
	}
	total := int32(0)
	for _, entry := range items {
		if entry.ItemID == stone {
			total += entry.Count
		}
	}
	if total != 2 {
		t.Fatalf("插入箱子石头数量 = %d, want 2", total)
	}
	if items[0].ItemID != stone || items[0].Count != 2 {
		t.Fatalf("箱子槽位 0 = %+v, want 石头 ×2", items[0])
	}
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已向容器 minecraft:chest 插入 2 个物品") {
		t.Fatalf("insert 输出 = %q", output)
	}
}

// TestLootInsertOverflowDropsAtContainer 验证容器已满时溢出的掉落物在方块
// 位置生成。
func TestLootInsertOverflowDropsAtContainer(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_insert_five_stone", lootCommandFiveStoneTableJSON)
	installLootCommandChest(t, instance, 0, 100, 0)
	def := instance.containerDefs["minecraft:chest"]
	if def == nil {
		t.Fatal("缺少箱子容器定义")
	}
	dirt, err := item.FromName("minecraft:dirt", 64)
	if err != nil {
		t.Fatal(err)
	}
	full := make([]world.ContainerItem, def.Slots)
	for i := range full {
		full[i] = containerItemFromStack(dirt)
	}
	installLootCommandChestItems(t, instance, 0, 100, 0, full)

	buffer.Reset()
	instance.handleCommand(admin, "/loot insert 0 100 0 loot test:loot_insert_five_stone")

	items := lootCommandChestItems(t, instance, 0, 100, 0)
	for i, entry := range items {
		if entry.ItemID != dirt.ItemID || entry.Count != 64 {
			t.Fatalf("箱子槽位 %d = %+v, want 泥土 ×64", i, entry)
		}
	}
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	dropped := int64(0)
	positionOK := true
	for _, entity := range instance.items {
		if entity.Stack.ItemID != stone {
			continue
		}
		dropped += int64(entity.Stack.Count)
		if entity.X != 0.5 || entity.Y != 100.5 || entity.Z != 0.5 {
			positionOK = false
		}
	}
	instance.entityMu.Unlock()
	if dropped != 5 {
		t.Fatalf("溢出掉落石头数量 = %d, want 5", dropped)
	}
	if !positionOK {
		t.Fatal("溢出掉落物应在方块中心 (0.5,100.5,0.5)")
	}
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "5 个物品掉落在容器位置") {
		t.Fatalf("overflow 输出 = %q", output)
	}
}

// TestLootReplaceBlockSlot 验证 /loot replace block 用首个掉落替换指定槽位，
// 空表则清空槽位。
func TestLootReplaceBlockSlot(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_replace_stone", lootCommandStoneTableJSON)
	loadLootCommandTable(t, instance, "test:loot_replace_empty", lootCommandEmptyTableJSON)
	installLootCommandChest(t, instance, 0, 100, 0)
	def := instance.containerDefs["minecraft:chest"]
	if def == nil {
		t.Fatal("缺少箱子容器定义")
	}
	dirt, err := item.FromName("minecraft:dirt", 5)
	if err != nil {
		t.Fatal(err)
	}
	initial := make([]world.ContainerItem, def.Slots)
	initial[3] = containerItemFromStack(dirt)
	installLootCommandChestItems(t, instance, 0, 100, 0, initial)

	buffer.Reset()
	instance.handleCommand(admin, "/loot replace block 0 100 0 3 loot test:loot_replace_stone")
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	items := lootCommandChestItems(t, instance, 0, 100, 0)
	if items[3].ItemID != stone || items[3].Count != 1 {
		t.Fatalf("替换后的槽位 3 = %+v, want 石头 ×1", items[3])
	}
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已将容器 minecraft:chest 的槽位 3 替换为 minecraft:stone ×1") {
		t.Fatalf("replace 输出 = %q", output)
	}

	buffer.Reset()
	instance.handleCommand(admin, "/loot replace block 0 100 0 3 loot test:loot_replace_empty")
	items = lootCommandChestItems(t, instance, 0, 100, 0)
	if len(items) > 3 && !items[3].IsEmpty() {
		t.Fatalf("空表替换后的槽位 3 = %+v, want 空", items[3])
	}
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已清空容器 minecraft:chest 的槽位 3") {
		t.Fatalf("empty replace 输出 = %q", output)
	}
}

// TestLootInsertReplaceInvalidContainerTable 验证非容器与未知战利品表被拒绝。
func TestLootInsertReplaceInvalidContainerTable(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_invalid_stone", lootCommandStoneTableJSON)
	if !instance.testWorld().SetBlock(1, 100, 0, registry.BlockStateIDs["minecraft:stone"]) {
		t.Fatal("放置石头失败")
	}
	for _, tc := range []struct {
		command string
		want    string
	}{
		{"/loot insert 1 100 0 loot test:loot_invalid_stone", "该方块不是容器"},
		{"/loot replace block 1 100 0 0 loot test:loot_invalid_stone", "该方块不是容器"},
		{"/loot insert 0 100 0 loot test:missing", "未知战利品表"},
		{"/loot replace block 0 100 0 0 loot test:missing", "未知战利品表"},
	} {
		buffer.Reset()
		instance.handleCommand(admin, tc.command)
		if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, tc.want) {
			t.Fatalf("%s 输出 = %q, want %q", tc.command, output, tc.want)
		}
	}
}

// TestLootReplaceBlockInvalidSlot 验证超出容器范围或非数字的槽位被拒绝。
func TestLootReplaceBlockInvalidSlot(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_slot_stone", lootCommandStoneTableJSON)
	installLootCommandChest(t, instance, 0, 100, 0)
	for _, tc := range []struct {
		command string
		want    string
	}{
		{"/loot replace block 0 100 0 27 loot test:loot_slot_stone", "槽位超出容器范围"},
		{"/loot replace block 0 100 0 -1 loot test:loot_slot_stone", "无效槽位"},
		{"/loot replace block 0 100 0 abc loot test:loot_slot_stone", "无效槽位"},
	} {
		buffer.Reset()
		instance.handleCommand(admin, tc.command)
		if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, tc.want) {
			t.Fatalf("%s 输出 = %q, want %q", tc.command, output, tc.want)
		}
	}
}

// TestLootInsertReplaceUsageErrors 验证缺失/错误参数返回用法提示。
func TestLootInsertReplaceUsageErrors(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	for _, command := range []string{
		"/loot insert",
		"/loot insert 0 100 0 loot",
		"/loot insert 0 100 loot test:any",
		"/loot insert 0 100 0 give test:any",
		"/loot replace",
		"/loot replace block 0 100 0 loot test:any",
		"/loot replace block 0 100 0 0 with test:any",
		"/loot replace entity 0 100 0 0 loot test:any",
	} {
		buffer.Reset()
		instance.handleCommand(admin, command)
		if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "用法") {
			t.Fatalf("%s 输出 = %q, want 用法提示", command, output)
		}
	}
}
