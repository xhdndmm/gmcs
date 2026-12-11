//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// runLootEntityCommand 执行一条命令并返回执行者收到的系统聊天文本。
func runLootEntityCommand(t *testing.T, instance *Server, player *session, buffer *bytes.Buffer, command string) string {
	t.Helper()
	buffer.Reset()
	instance.handleCommand(player, command)
	return sessionOutputText(t, buffer.Bytes())
}

// fillLootEntitySlot 在指定物品栏槽位放入泥土，用于验证替换而非叠加。
func fillLootEntitySlot(t *testing.T, player *session, slot int) item.Stack {
	t.Helper()
	dirt, err := item.FromName("minecraft:dirt", 5)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(slot, dirt)
	return dirt
}

// TestLootReplaceEntitySlots 验证 /loot replace entity 使用 /item replace
// 的槽位解析替换主手、快捷栏与盔甲槽。
func TestLootReplaceEntitySlots(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_entity_stone", lootCommandStoneTableJSON)
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}

	mainhand := admin.selectedHotbarSlot()
	fillLootEntitySlot(t, admin, mainhand)
	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity @s weapon.mainhand loot test:loot_entity_stone"); !strings.Contains(output, "weapon.mainhand") {
		t.Fatalf("weapon.mainhand 输出 = %q", output)
	}
	if got := admin.inventory.Get(mainhand); got.ItemID != stone || got.Count != 1 {
		t.Fatalf("weapon.mainhand 槽位 %d = %+v, want 石头 ×1", mainhand, got)
	}

	fillLootEntitySlot(t, admin, 3)
	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity @s hotbar.3 loot test:loot_entity_stone"); !strings.Contains(output, "hotbar.3") {
		t.Fatalf("hotbar.3 输出 = %q", output)
	}
	if got := admin.inventory.Get(3); got.ItemID != stone || got.Count != 1 {
		t.Fatalf("hotbar.3 槽位 = %+v, want 石头 ×1", got)
	}

	fillLootEntitySlot(t, admin, item.SlotHead)
	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity @s armor.head loot test:loot_entity_stone"); !strings.Contains(output, "armor.head") {
		t.Fatalf("armor.head 输出 = %q", output)
	}
	if got := admin.inventory.Get(item.SlotHead); got.ItemID != stone || got.Count != 1 {
		t.Fatalf("armor.head 槽位 = %+v, want 石头 ×1", got)
	}
}

// TestLootReplaceEntityEmptyTableClearsSlot 验证空战利品表清空目标槽位。
func TestLootReplaceEntityEmptyTableClearsSlot(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_entity_empty", lootCommandEmptyTableJSON)
	fillLootEntitySlot(t, admin, 2)

	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity @s hotbar.2 loot test:loot_entity_empty"); !strings.Contains(output, "已清空") {
		t.Fatalf("空表输出 = %q, want 已清空", output)
	}
	if got := admin.inventory.Get(2); !got.IsEmpty() {
		t.Fatalf("空表替换后的 hotbar.2 = %+v, want 空", got)
	}
}

// TestLootReplaceEntityUnknownTableAndSlot 验证未知战利品表与未知槽位均
// 返回系统聊天错误且不修改物品栏。
func TestLootReplaceEntityUnknownTableAndSlot(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_entity_known", lootCommandStoneTableJSON)
	dirt := fillLootEntitySlot(t, admin, 0)

	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity @s hotbar.0 loot test:loot_entity_missing"); !strings.Contains(output, "未知战利品表") {
		t.Fatalf("未知表输出 = %q, want 未知战利品表", output)
	}
	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity @s backpack.0 loot test:loot_entity_known"); !strings.Contains(output, "未知槽位") {
		t.Fatalf("未知槽位输出 = %q, want 未知槽位", output)
	}
	if got := admin.inventory.Get(0); got.ItemID != dirt.ItemID || got.Count != dirt.Count {
		t.Fatalf("被拒绝的命令修改了 hotbar.0：%+v", got)
	}
}

// TestLootReplaceEntityTargetSelector 验证目标选择器与具名目标：@a 替换
// 所有在线玩家，具名目标只替换指定玩家。
func TestLootReplaceEntityTargetSelector(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_entity_selector", lootCommandStoneTableJSON)
	bob := joinLootCommandTarget(t, instance, 2, "Bo")
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}

	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity @a hotbar.4 loot test:loot_entity_selector"); !strings.Contains(output, "Admin") || !strings.Contains(output, "Bo") {
		t.Fatalf("@a 输出 = %q", output)
	}
	if got := admin.inventory.Get(4); got.ItemID != stone || got.Count != 1 {
		t.Fatalf("Admin hotbar.4 = %+v, want 石头 ×1", got)
	}
	if got := bob.inventory.Get(4); got.ItemID != stone || got.Count != 1 {
		t.Fatalf("Bo hotbar.4 = %+v, want 石头 ×1", got)
	}

	if output := runLootEntityCommand(t, instance, admin, buffer,
		"/loot replace entity Bo armor.feet loot test:loot_entity_selector"); !strings.Contains(output, "Bo") {
		t.Fatalf("具名目标输出 = %q", output)
	}
	if got := bob.inventory.Get(item.SlotFeet); got.ItemID != stone || got.Count != 1 {
		t.Fatalf("Bo armor.feet = %+v, want 石头 ×1", got)
	}
	if got := admin.inventory.Get(item.SlotFeet); !got.IsEmpty() {
		t.Fatalf("具名目标不应修改 Admin 的 armor.feet：%+v", got)
	}
}

// TestLootReplaceEntityUsageErrors 验证缺失或错误参数返回用法提示。
func TestLootReplaceEntityUsageErrors(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	for _, command := range []string{
		"/loot replace",
		"/loot replace entity",
		"/loot replace entity @s hotbar.0 loot",
		"/loot replace entity @s hotbar.0 stone test:any",
		"/loot replace entity @s loot test:any",
		"/loot replace entity @s hotbar.0 give test:any",
	} {
		if output := runLootEntityCommand(t, instance, admin, buffer, command); !strings.Contains(output, "用法") {
			t.Fatalf("%q 输出 = %q, want 用法提示", command, output)
		}
	}
}
