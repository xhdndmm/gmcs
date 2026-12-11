//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

const lootCommandStoneTableJSON = `{"pools":[{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:stone"}]}]}`

const lootCommandTwoStoneTableJSON = `{"pools":[{"rolls":2,"entries":[{"type":"minecraft:item","name":"minecraft:stone"}]}]}`

const lootCommandFiveStoneTableJSON = `{"pools":[{"rolls":5,"entries":[{"type":"minecraft:item","name":"minecraft:stone"}]}]}`

// newLootCommandTestServer 构造带临时世界目录、掉落物系统已启用与一名
// 管理员玩家的最小服务器（无在线玩家时 spawnItem 不发送实体数据包）。
func newLootCommandTestServer(t *testing.T) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Admin"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	instance.itemsEnabled = true
	buffer := &bytes.Buffer{}
	admin := &session{server: instance, writer: buffer, name: "Admin", uuid: [16]byte{1}}
	admin.markJoined()
	instance.players[admin.uuid] = admin
	return instance, admin, buffer
}

// joinLootCommandTarget 让一名额外玩家进入世界，供目标选择器测试使用。
func joinLootCommandTarget(t *testing.T, instance *Server, uuid byte, name string) *session {
	t.Helper()
	target := &session{server: instance, writer: &bytes.Buffer{}, name: name, uuid: [16]byte{uuid}}
	target.markJoined()
	instance.players[target.uuid] = target
	return target
}

func loadLootCommandTable(t *testing.T, instance *Server, id, data string) {
	t.Helper()
	if err := instance.loadLootTableJSON(id, []byte(data)); err != nil {
		t.Fatal(err)
	}
}

// lootCommandStoneCount 统计玩家物品栏中的石头总数。
func lootCommandStoneCount(t *testing.T, player *session) int32 {
	t.Helper()
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	total := int32(0)
	for slot := 0; slot < item.InventorySlots; slot++ {
		if stack := player.inventory.Get(slot); stack.ItemID == stone {
			total += stack.Count
		}
	}
	return total
}

// TestLootGiveInsertsItems 验证 /loot give 把表掉落放入目标物品栏，且无
// 命名空间的表 id 按 minecraft: 规范化。
func TestLootGiveInsertsItems(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "minecraft:loot_command_stone", lootCommandStoneTableJSON)

	buffer.Reset()
	instance.handleCommand(admin, "/loot give Admin loot loot_command_stone")
	if got := lootCommandStoneCount(t, admin); got != 1 {
		t.Fatalf("目标玩家石头数量 = %d, want 1", got)
	}
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已给予 Admin 1 个物品") {
		t.Fatalf("give 输出 = %q", output)
	}
}

// TestLootGiveOverflowDropsAtPlayer 验证物品栏已满时溢出部分在目标脚下
// 生成掉落物。
func TestLootGiveOverflowDropsAtPlayer(t *testing.T) {
	instance, admin, _ := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_five_stone", lootCommandFiveStoneTableJSON)

	dirt, err := item.FromName("minecraft:dirt", 64)
	if err != nil {
		t.Fatal(err)
	}
	for slot := 0; slot < item.InventorySlots; slot++ {
		admin.inventory.Set(slot, dirt)
	}
	admin.setPlayerPosition(3.5, 100, 4.5, 0, 0)
	instance.handleCommand(admin, "/loot give Admin loot test:loot_five_stone")

	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	dropped := int64(0)
	for _, entity := range instance.items {
		if entity.Stack.ItemID == stone {
			dropped += int64(entity.Stack.Count)
		}
	}
	instance.entityMu.Unlock()
	if dropped != 5 {
		t.Fatalf("溢出掉落石头数量 = %d, want 5", dropped)
	}
}

// TestLootSpawnCreatesItemEntities 验证 /loot spawn 在指定位置生成带拾取
// 延迟的掉落实体。
func TestLootSpawnCreatesItemEntities(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_two_stone", lootCommandTwoStoneTableJSON)

	buffer.Reset()
	instance.handleCommand(admin, "/loot spawn 1 100 2 loot test:loot_two_stone")

	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	count := 0
	positionOK := true
	pickupDelayOK := true
	for _, entity := range instance.items {
		if entity.Stack.ItemID != stone {
			continue
		}
		count++
		if entity.X != 1 || entity.Y != 100 || entity.Z != 2 {
			positionOK = false
		}
		if entity.PickupDelayTicks != itemPickupDelayPlayer {
			pickupDelayOK = false
		}
	}
	instance.entityMu.Unlock()
	if count != 2 {
		t.Fatalf("生成掉落实体数量 = %d, want 2", count)
	}
	if !positionOK {
		t.Fatal("掉落实体位置应为 (1,100,2)")
	}
	if !pickupDelayOK {
		t.Fatal("掉落实体应带拾取延迟")
	}
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已生成 2 个物品") {
		t.Fatalf("spawn 输出 = %q", output)
	}
}

// TestLootUnknownTable 验证未知战利品表返回系统聊天错误。
func TestLootUnknownTable(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	for _, command := range []string{
		"/loot give Admin loot test:missing",
		"/loot spawn 1 100 2 loot test:missing",
	} {
		buffer.Reset()
		instance.handleCommand(admin, command)
		if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "未知战利品表") {
			t.Fatalf("%s 输出 = %q, want 未知战利品表", command, output)
		}
	}
}

// TestLootGiveTargetSelector 验证 /loot give @a 为每名目标独立发放并汇总
// 报告总数。
func TestLootGiveTargetSelector(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	loadLootCommandTable(t, instance, "test:loot_selector", lootCommandStoneTableJSON)
	bob := joinLootCommandTarget(t, instance, 2, "Bob")

	buffer.Reset()
	instance.handleCommand(admin, "/loot give @a loot test:loot_selector")
	if got := lootCommandStoneCount(t, admin); got != 1 {
		t.Fatalf("执行者石头数量 = %d, want 1", got)
	}
	if got := lootCommandStoneCount(t, bob); got != 1 {
		t.Fatalf("Bob 石头数量 = %d, want 1", got)
	}
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已给予 2 名玩家共 2 个物品") {
		t.Fatalf("selector 输出 = %q", output)
	}
}

// TestLootGiveLoadsDatapackTable 验证首次使用时惰性加载世界数据包中的表。
func TestLootGiveLoadsDatapackTable(t *testing.T) {
	instance, admin, _ := newLootCommandTestServer(t)
	path := filepath.Join(instance.config.WorldDir, "datapacks", "test", "data", "test", "loot_table", "lazy_stone.json")
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(lootCommandStoneTableJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	instance.handleCommand(admin, "/loot give Admin loot test:lazy_stone")
	if got := lootCommandStoneCount(t, admin); got != 1 {
		t.Fatalf("数据包表发放石头数量 = %d, want 1", got)
	}
}

// TestLootCommandSpec 验证 /loot 注册为等级 2、节点 gmcs.command.loot 并有说明。
func TestLootCommandSpec(t *testing.T) {
	spec, ok := commandByName("loot")
	if !ok || spec.Level != 2 || spec.Node != "gmcs.command.loot" {
		t.Fatalf("loot 命令注册 = %#v, ok = %v", spec, ok)
	}
	description := commandDescriptions["loot"]
	if !strings.Contains(description, "/loot give") || !strings.Contains(description, "/loot spawn") {
		t.Fatalf("loot 命令说明 = %q", description)
	}
}

// TestLootUsageErrors 验证缺失/错误参数返回用法提示。
func TestLootUsageErrors(t *testing.T) {
	instance, admin, buffer := newLootCommandTestServer(t)
	for _, command := range []string{
		"/loot",
		"/loot give Admin",
		"/loot give Admin loot",
		"/loot spawn 1 100 2 loot",
		"/loot spawn 1 100 loot test:any",
		"/loot spawn 1 100 2 give test:any",
		"/loot unknown",
	} {
		buffer.Reset()
		instance.handleCommand(admin, command)
		if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "用法") {
			t.Fatalf("%s 输出 = %q, want 用法提示", command, output)
		}
	}
}
