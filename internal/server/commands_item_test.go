//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// newItemTestSession 创建不依赖世界的离线会话，用于 entity 命令测试。
// 玩家必须加入在线集合，@s 选择器才能解析到自己。
func newItemTestSession(t *testing.T) (*session, func(string) string) {
	t.Helper()
	cfg := config.Default()
	cfg.Ops = []string{"Bo"}
	instance := &Server{config: cfg}
	instance.players = make(map[[16]byte]*session)
	var output bytes.Buffer
	player := &session{server: instance, writer: &output, name: "Bo"}
	player.joined.Store(true)
	instance.players[player.uuid] = player
	run := func(command string) string {
		output.Reset()
		instance.handleCommand(player, command)
		return sessionOutputText(t, output.Bytes())
	}
	return player, run
}

// newItemTestWorld 创建带真实世界的离线服务器，用于 block 容器测试。
func newItemTestWorld(t *testing.T) (*world.World, func(string) string) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Bo"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	var output bytes.Buffer
	player := &session{server: instance, writer: &output, name: "Bo"}
	run := func(command string) string {
		output.Reset()
		instance.handleCommand(player, command)
		return sessionOutputText(t, output.Bytes())
	}
	return instance.testWorld(), run
}

func TestItemReplaceEntitySlots(t *testing.T) {
	player, run := newItemTestSession(t)
	sword, err := registry.ItemID("minecraft:diamond_sword")
	if err != nil {
		t.Fatal(err)
	}
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	helmet, err := registry.ItemID("minecraft:diamond_helmet")
	if err != nil {
		t.Fatal(err)
	}

	// 主手：写入当前选中的快捷栏槽位。
	if output := run("/item replace entity @s weapon.mainhand with minecraft:diamond_sword"); !strings.Contains(output, "weapon.mainhand") {
		t.Fatalf("mainhand command output unexpected: %q", output)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.ItemID != sword || got.Count != 1 {
		t.Fatalf("weapon.mainhand = %+v, want diamond_sword ×1", got)
	}

	// 快捷栏与主背包的具名槽位。
	run("/item replace entity @s hotbar.3 with minecraft:stone")
	if got := player.inventory.Get(3); got.ItemID != stone || got.Count != 1 {
		t.Fatalf("hotbar.3 = %+v, want stone ×1", got)
	}
	run("/item replace entity @s inventory.5 with minecraft:stone 5")
	if got := player.inventory.Get(14); got.ItemID != stone || got.Count != 5 {
		t.Fatalf("inventory.5 = %+v, want stone ×5", got)
	}

	// 盔甲槽：头部对应物品栏槽位 39。
	run("/item replace entity @s armor.head with minecraft:diamond_helmet")
	if got := player.inventory.Get(39); got.ItemID != helmet || got.Count != 1 {
		t.Fatalf("armor.head = %+v, want diamond_helmet ×1", got)
	}

	// 原始槽位编号（40 = 副手）。
	shield, err := registry.ItemID("minecraft:shield")
	if err != nil {
		t.Fatal(err)
	}
	run("/item replace entity @s 40 with minecraft:shield")
	if got := player.inventory.Get(40); got.ItemID != shield || got.Count != 1 {
		t.Fatalf("raw slot 40 = %+v, want shield ×1", got)
	}
}

func TestItemReplaceEntityCountClamped(t *testing.T) {
	player, run := newItemTestSession(t)
	run("/item replace entity @s hotbar.1 with minecraft:stone 100")
	if got := player.inventory.Get(1); got.Count != 64 {
		t.Fatalf("count clamp = %d, want 64", got.Count)
	}
	run("/item replace entity @s hotbar.2 with minecraft:stone 7")
	if got := player.inventory.Get(2); got.Count != 7 {
		t.Fatalf("explicit count = %d, want 7", got.Count)
	}
	if output := run("/item replace entity @s hotbar.2 with minecraft:stone 0"); !strings.Contains(output, "数量无效") {
		t.Fatalf("zero count should be rejected: %q", output)
	}
}

func TestItemReplaceEntityInvalidSlotAndItem(t *testing.T) {
	player, run := newItemTestSession(t)
	if output := run("/item replace entity @s backpack.0 with minecraft:stone"); !strings.Contains(output, "未知槽位") {
		t.Fatalf("invalid slot should be rejected: %q", output)
	}
	if output := run("/item replace entity @s hotbar.9 with minecraft:stone"); !strings.Contains(output, "未知槽位") {
		t.Fatalf("out-of-range hotbar slot should be rejected: %q", output)
	}
	if output := run("/item replace entity @s hotbar.0 with minecraft:no_such_item"); !strings.Contains(output, "未知物品") {
		t.Fatalf("invalid item should be rejected: %q", output)
	}
	if got := player.inventory.Get(0); !got.IsEmpty() {
		t.Fatalf("rejected commands modified hotbar.0: %+v", got)
	}
}

func TestItemReplaceUsageErrors(t *testing.T) {
	_, run := newItemTestSession(t)
	cases := []string{
		"/item replace",
		"/item replace entity @s hotbar.0 minecraft:stone",
		"/item replace entity @s hotbar.0 with",
		"/item replace block 0 100 0 0 with",
	}
	for _, command := range cases {
		if output := run(command); !strings.Contains(output, "用法") {
			t.Fatalf("%q should show usage: %q", command, output)
		}
	}
}

func TestItemReplaceBlockContainer(t *testing.T) {
	w, run := newItemTestWorld(t)
	chest := registry.BlockStateIDs["minecraft:chest"]
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetBlock(0, 100, 0, chest) {
		t.Fatal("放置箱子失败")
	}
	run("/item replace block 0 100 0 0 with minecraft:stone 3")
	entity, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 27 {
		t.Fatalf("chest slot count = %d, want 27", len(entity.Items))
	}
	if got := entity.Items[0]; got.ItemID != stone || got.Count != 3 {
		t.Fatalf("container slot 0 = %+v, want stone ×3", got)
	}
	if output := run("/item replace block 0 100 0 27 with minecraft:stone"); !strings.Contains(output, "超出容器范围") {
		t.Fatalf("out-of-range container slot should be rejected: %q", output)
	}
}

func TestItemReplaceBlockNonContainer(t *testing.T) {
	w, run := newItemTestWorld(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	if !w.SetBlock(1, 100, 0, stone) {
		t.Fatal("放置石头失败")
	}
	if output := run("/item replace block 1 100 0 0 with minecraft:dirt"); !strings.Contains(output, "不是容器") {
		t.Fatalf("non-container block should be rejected: %q", output)
	}
}
