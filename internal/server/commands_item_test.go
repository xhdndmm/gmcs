//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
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

// TestItemModifyEntityModifiers 验证 /item modify entity 的 set_count、
// set_damage、set_name，并且修改单个字段时保留其它组件。
func TestItemModifyEntityModifiers(t *testing.T) {
	player, run := newItemTestSession(t)
	apple, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatal(err)
	}
	pickaxe, err := registry.ItemID("minecraft:diamond_pickaxe")
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, item.Stack{ItemID: apple, Count: 1, CustomName: "Old"})
	player.inventory.Set(1, item.Stack{ItemID: pickaxe, Count: 1, CustomName: "OldPick"})

	if output := run("/item modify entity @s hotbar.0 set_count 5"); !strings.Contains(output, "已修改") {
		t.Fatalf("set_count output = %q", output)
	}
	got := player.inventory.Get(0)
	if got.Count != 5 || got.CustomName != "Old" {
		t.Fatalf("set_count stack = %+v, want apple ×5 with CustomName Old", got)
	}

	if output := run("/item modify entity @s hotbar.0 set_name \"Green Apple\""); !strings.Contains(output, "已修改") {
		t.Fatalf("set_name output = %q", output)
	}
	got = player.inventory.Get(0)
	if got.CustomName != "Green Apple" || got.Count != 5 {
		t.Fatalf("set_name stack = %+v, want CustomName Green Apple ×5", got)
	}

	maxDamage, ok := registry.MaxDamage(pickaxe)
	if !ok || maxDamage < 2 {
		t.Fatalf("diamond_pickaxe max damage = %d (ok=%v)", maxDamage, ok)
	}
	if output := run("/item modify entity @s hotbar.1 set_damage 0.5"); !strings.Contains(output, "已修改") {
		t.Fatalf("set_damage output = %q", output)
	}
	got = player.inventory.Get(1)
	wantDamage := int32(math.Floor(0.5 * float64(maxDamage-1)))
	if got.Damage != wantDamage || got.CustomName != "OldPick" || got.Count != 1 {
		t.Fatalf("set_damage stack = %+v, want damage %d and CustomName OldPick", got, wantDamage)
	}

	if output := run("/item modify entity @s hotbar.0 set_count 0"); !strings.Contains(output, "数量无效") {
		t.Fatalf("zero count should be rejected: %q", output)
	}
	if output := run("/item modify entity @s hotbar.1 set_damage 2"); !strings.Contains(output, "耐久比例无效") {
		t.Fatalf("out-of-range damage should be rejected: %q", output)
	}
	if output := run("/item modify entity @s hotbar.0 set_count 5 set_name X"); !strings.Contains(output, "用法") {
		t.Fatalf("extra modifier args should be rejected: %q", output)
	}
	if got := player.inventory.Get(0); got.Count != 5 || got.CustomName != "Green Apple" {
		t.Fatalf("invalid modifiers changed the stack: %+v", got)
	}
	if output := run("/item modify entity @s hotbar.2 set_count 1"); !strings.Contains(output, "没有物品") {
		t.Fatalf("empty slot should be rejected: %q", output)
	}
}

// TestItemModifyBlockContainer 验证 /item modify block 修改容器槽位并保留
// 其它组件；错误参数不写回容器。
func TestItemModifyBlockContainer(t *testing.T) {
	w, run := newItemTestWorld(t)
	chest := registry.BlockStateIDs["minecraft:chest"]
	apple, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatal(err)
	}
	pickaxe, err := registry.ItemID("minecraft:diamond_pickaxe")
	if err != nil {
		t.Fatal(err)
	}
	if !w.SetBlock(0, 100, 0, chest) {
		t.Fatal("放置箱子失败")
	}
	entity, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	chestTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chest")
	if !ok {
		t.Fatal("缺少 minecraft:chest 方块实体类型")
	}
	entity.TypeID = chestTypeID
	entity.Items = make([]world.ContainerItem, 27)
	entity.Items[0] = world.ContainerItem{ItemID: apple, Count: 1, CustomName: "Old"}
	entity.Items[1] = world.ContainerItem{ItemID: pickaxe, Count: 1, CustomName: "OldPick"}
	if err := w.SetBlockEntity(0, 100, 0, entity); err != nil {
		t.Fatal(err)
	}

	if output := run("/item modify block 0 100 0 0 set_count 3"); !strings.Contains(output, "已修改容器") {
		t.Fatalf("set_count output = %q", output)
	}
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := entity.Items[0]; got.Count != 3 || got.CustomName != "Old" {
		t.Fatalf("container set_count = %+v, want apple ×3 CustomName Old", got)
	}
	run("/item modify block 0 100 0 0 set_name \"Boxed Apple\"")
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := entity.Items[0]; got.CustomName != "Boxed Apple" || got.Count != 3 {
		t.Fatalf("container set_name = %+v", got)
	}

	if output := run("/item modify block 0 100 0 1 set_damage 1"); !strings.Contains(output, "已修改容器") {
		t.Fatalf("set_damage output = %q", output)
	}
	maxDamage, ok := registry.MaxDamage(pickaxe)
	if !ok || maxDamage < 2 {
		t.Fatalf("diamond_pickaxe max damage = %d (ok=%v)", maxDamage, ok)
	}
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := entity.Items[1]; got.Damage != maxDamage-1 || got.CustomName != "OldPick" {
		t.Fatalf("container set_damage = %+v, want damage %d", got, maxDamage-1)
	}

	if output := run("/item modify block 0 100 0 0 set_count 0"); !strings.Contains(output, "数量无效") {
		t.Fatalf("zero count should be rejected: %q", output)
	}
	if output := run("/item modify block 0 100 0 5 set_name X"); !strings.Contains(output, "没有物品") {
		t.Fatalf("empty container slot should be rejected: %q", output)
	}
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := entity.Items[0]; got.Count != 3 || got.CustomName != "Boxed Apple" {
		t.Fatalf("invalid modifiers changed the container: %+v", got)
	}
}

// TestItemCommandSuggestions 验证 /item 的子命令、参数与修饰器补全（含
// 尾随空格时 current 下标偏移）。
func TestItemCommandSuggestions(t *testing.T) {
	player, _ := newItemTestSession(t)
	hasAll := func(matches []string, want ...string) bool {
		for _, candidate := range want {
			found := false
			for _, match := range matches {
				if match == candidate {
					found = true
					break
				}
			}
			if !found {
				return false
			}
		}
		return true
	}
	if matches, _, _ := player.server.commandSuggestions(player, "/item "); !hasAll(matches, "replace", "modify") {
		t.Fatalf("/item suggestions = %v", matches)
	}
	if matches, _, _ := player.server.commandSuggestions(player, "/item replace "); !hasAll(matches, "entity", "block") {
		t.Fatalf("/item replace suggestions = %v", matches)
	}
	if matches, _, _ := player.server.commandSuggestions(player, "/item modify entity @s hotbar.0 "); !hasAll(matches, "set_count", "set_damage", "set_name") {
		t.Fatalf("/item modify suggestions = %v", matches)
	}
}
