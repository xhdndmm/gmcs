//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"strconv"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 刷子考古回归测试：dusted 状态推进、完成后变为 turns_into 并弹出方块实体
// 战利品表、刷子耐久消耗（创造不消耗）、松开使用键取消并复位 dusted。
//
// 状态编号对照 1.21.11 reports/blocks.json：两者都只有 dusted 属性（0–3），
// 默认状态即 dusted=0，状态 ID 连续。
//
// 未验证项：原版 BrushableBlockEntity 的 40 tick 断连窗口与循环刷拭音效
// 没有实现（见 brush.go 顶部说明），测试只覆盖本实现的行为。

// brushableBlockEntityType 返回可刷方块实体的类型 ID（minecraft:brushable_block）。
func brushableBlockEntityType(t *testing.T) int32 {
	t.Helper()
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:brushable_block")
	if !ok {
		t.Fatal("缺少方块实体类型 minecraft:brushable_block")
	}
	return typeID
}

// newBrushTestSpec 返回一个无网络会话的服务器与可直接调用交互入口的会话。
func newBrushTestSpec(t *testing.T) (*Server, *session) {
	t.Helper()
	instance := newHopperTestServer(t)
	return instance, &session{server: instance, name: "Brushing", writer: io.Discard}
}

// placeBrushableForTest 在 (x, y, z) 放置可刷方块并写入带 LootTable 的方块实体，
// 同时把会话站到方块南侧 1 格内。
func placeBrushableForTest(t *testing.T, instance *Server, player *session, x, y, z int, name, lootTable string) uint16 {
	t.Helper()
	state := placeBlockAt(t, instance, x, y, z, name)
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID:    brushableBlockEntityType(t),
		LootTable: lootTable,
	}); err != nil {
		t.Fatalf("写入可刷方块实体失败：%v", err)
	}
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	return state
}

// registerBrushTestLootTable 注册一张单条目战利品表（set_count 固定为 count）。
func registerBrushTestLootTable(t *testing.T, instance *Server, id, itemName string, count int32) {
	t.Helper()
	payload := `{"pools":[{"rolls":1,"entries":[{"type":"minecraft:item","name":"` + itemName +
		`","functions":[{"function":"minecraft:set_count","count":` + strconv.FormatInt(int64(count), 10) + `}]}]}]}`
	table, err := parseLootTable([]byte(payload))
	if err != nil {
		t.Fatalf("解析战利品表失败：%v", err)
	}
	if err := instance.registerLootTable(id, table); err != nil {
		t.Fatalf("注册战利品表失败：%v", err)
	}
}

// useBrushOn 通过真实交互入口（Use Item On）手持刷子右键目标方块。
func useBrushOn(instance *Server, player *session, x, y, z int) {
	instance.handleUseItemOn(player, protocol.UseItemOn{
		X: x, Y: y, Z: z, Direction: 3,
		CursorX: 0.5, CursorY: 0.5, CursorZ: 0.5,
	})
}

// brushItemID 返回刷子物品 ID，缺失时终止测试。
func brushItemID(t *testing.T) int32 {
	t.Helper()
	id, err := registry.ItemID(brushItemName)
	if err != nil {
		t.Fatalf("缺少物品 %s：%v", brushItemName, err)
	}
	return id
}

// holdBrush 把 1 把刷子放到主手并选中该槽位。
func holdBrush(t *testing.T, player *session) int32 {
	t.Helper()
	id := brushItemID(t)
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: id, Count: 1})
	return id
}

// droppedItemCount 返回世界中全部掉落物的物品 ID 与总数量。
func droppedItemCount(instance *Server) map[int32]int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	counts := make(map[int32]int32, len(instance.items))
	for _, entity := range instance.items {
		counts[entity.Stack.ItemID] += entity.Stack.Count
	}
	return counts
}

// TestBrushDustedStateLayout 验证 dusted 状态编号与 1.21.11 blocks.json 一致：
// suspicious_sand 119–122、suspicious_gravel 125–128（默认状态均为 dusted=0）。
func TestBrushDustedStateLayout(t *testing.T) {
	cases := []struct {
		name  string
		first uint16
	}{
		{name: "minecraft:suspicious_sand", first: 119},
		{name: "minecraft:suspicious_gravel", first: 125},
	}
	for _, tc := range cases {
		defaultState, ok := registry.BlockStateIDs[tc.name]
		if !ok {
			t.Fatalf("缺少方块 %s", tc.name)
		}
		if defaultState != tc.first {
			t.Fatalf("%s 默认状态 = %d, want %d", tc.name, defaultState, tc.first)
		}
		for dusted := 0; dusted < brushDustedStages; dusted++ {
			state, ok := brushDustedState(tc.name, dusted)
			if !ok {
				t.Fatalf("%s dusted=%d 状态缺失", tc.name, dusted)
			}
			if want := tc.first + uint16(dusted); state != want {
				t.Fatalf("%s dusted=%d 状态 = %d, want %d", tc.name, dusted, state, want)
			}
			gotDusted, ok := brushDustedOf(state)
			if !ok || gotDusted != dusted {
				t.Fatalf("%s 状态 %d 解码 = %d(ok=%v), want %d", tc.name, state, gotDusted, ok, dusted)
			}
		}
		if _, ok := brushDustedState(tc.name, brushDustedStages); ok {
			t.Fatalf("%s 允许越界的 dusted 阶段", tc.name)
		}
	}
	// 非可刷方块不能被解码为 dusted 状态。
	if _, ok := brushDustedOf(world.AirBlock); ok {
		t.Fatal("空气被当作可刷方块")
	}
}

// TestBrushDustedStageMapping 验证 tick 数到 dusted 阶段的换算（10 tick 完成）。
func TestBrushDustedStageMapping(t *testing.T) {
	cases := []struct {
		ticks int
		want  int
	}{
		{ticks: -1, want: 0},
		{ticks: 0, want: 0},
		{ticks: 2, want: 0},
		{ticks: 3, want: 1},
		{ticks: 5, want: 2},
		{ticks: 8, want: 3},
		{ticks: 10, want: 3},
		{ticks: 40, want: 3},
	}
	for _, tc := range cases {
		if got := brushDustedStage(tc.ticks); got != tc.want {
			t.Fatalf("brushDustedStage(%d) = %d, want %d", tc.ticks, got, tc.want)
		}
	}
}

// TestBrushAdvancesDustedStages 验证刷拭过程中方块 dusted 阶段按进度推进。
func TestBrushAdvancesDustedStages(t *testing.T) {
	instance, player := newBrushTestSpec(t)
	x, y, z := 6, 100, 6
	base := placeBrushableForTest(t, instance, player, x, y, z, "minecraft:suspicious_sand", "")
	holdBrush(t, player)

	useBrushOn(instance, player, x, y, z)
	if !player.isBrushing() {
		t.Fatal("右键刷子后未进入刷拭状态")
	}
	_, _, _, _, start, dusted, active := player.brushingState()
	if !active || dusted != 0 {
		t.Fatalf("刷拭初始状态 = (dusted %d, active %v), want (0, true)", dusted, active)
	}

	stages := []struct {
		after time.Duration
		want  int
	}{
		{after: 150 * time.Millisecond, want: 1},
		{after: 250 * time.Millisecond, want: 2},
		{after: 400 * time.Millisecond, want: 3},
	}
	for _, tc := range stages {
		player.updateBrushingAt(start.Add(tc.after))
		if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z)); name != "minecraft:suspicious_sand" {
			t.Fatalf("推进中方块 = %s, want suspicious_sand", name)
		}
		want, ok := brushDustedState("minecraft:suspicious_sand", tc.want)
		if !ok {
			t.Fatalf("缺少 dusted=%d 状态", tc.want)
		}
		if got := instance.testWorld().BlockAt(x, y, z); got != want {
			t.Fatalf("达到 %v 后 dusted 状态 = %d, want %d（基准 %d）", tc.after, got, want, base)
		}
	}
}

// TestBrushCompletesArchaeology 验证完成刷拭后：方块变为 sand、战利品弹出、
// 方块实体被清除、刷子消耗 1 点耐久且物品不被消耗。
func TestBrushCompletesArchaeology(t *testing.T) {
	instance, player := newBrushTestSpec(t)
	x, y, z := 6, 100, 6
	registerBrushTestLootTable(t, instance, "minecraft:archaeology/test_sand", "minecraft:emerald", 2)
	placeBrushableForTest(t, instance, player, x, y, z, "minecraft:suspicious_sand", "minecraft:archaeology/test_sand")
	brushID := holdBrush(t, player)
	maxDamage, ok := registry.MaxDamage(brushID)
	if !ok {
		t.Fatalf("刷子 %d 没有耐久上限", brushID)
	}

	useBrushOn(instance, player, x, y, z)
	_, _, _, _, start, _, _ := player.brushingState()
	player.updateBrushingAt(start.Add(brushDurationTicks * brushTickDuration))

	if player.isBrushing() {
		t.Fatal("到时后仍处于刷拭状态")
	}
	if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z)); name != "minecraft:sand" {
		t.Fatalf("刷完后方块 = %s, want sand", name)
	}
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.LootTable != "" || len(entity.Items) > 0 {
		t.Fatalf("刷完后方块实体未清除：%+v", entity)
	}
	emeraldID, err := registry.ItemID("minecraft:emerald")
	if err != nil {
		t.Fatal(err)
	}
	if got := droppedItemCount(instance)[emeraldID]; got != 2 {
		t.Fatalf("战利品掉落 = %d, want 2", got)
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	if held.ItemID != brushID || held.Count != 1 {
		t.Fatalf("刷子被消耗：%+v, want 1 把", held)
	}
	if held.Damage != 1 {
		t.Fatalf("刷子耐久损耗 = %d, want 1（上限 %d）", held.Damage, maxDamage)
	}
}

// TestBrushCreativeKeepsDurability 验证创造模式刷拭不消耗耐久。
func TestBrushCreativeKeepsDurability(t *testing.T) {
	instance, player := newBrushTestSpec(t)
	x, y, z := 6, 100, 6
	placeBrushableForTest(t, instance, player, x, y, z, "minecraft:suspicious_gravel", "")
	holdBrush(t, player)
	player.setGameMode(uint8(config.GameModeCreative))

	useBrushOn(instance, player, x, y, z)
	_, _, _, _, start, _, _ := player.brushingState()
	player.updateBrushingAt(start.Add(brushDurationTicks * brushTickDuration))

	if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z)); name != "minecraft:gravel" {
		t.Fatalf("刷完后方块 = %s, want gravel", name)
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	if held.Damage != 0 {
		t.Fatalf("创造模式刷子耐久损耗 = %d, want 0", held.Damage)
	}
}

// TestBrushReleaseResetsDusted 验证松开使用键取消刷拭并把 dusted 复位为 0，
// 且不会产出战利品。
func TestBrushReleaseResetsDusted(t *testing.T) {
	instance, player := newBrushTestSpec(t)
	x, y, z := 6, 100, 6
	base := placeBrushableForTest(t, instance, player, x, y, z, "minecraft:suspicious_sand", "")
	holdBrush(t, player)

	useBrushOn(instance, player, x, y, z)
	_, _, _, _, start, _, _ := player.brushingState()
	player.updateBrushingAt(start.Add(400 * time.Millisecond))
	if want := mustBrushState(t, "minecraft:suspicious_sand", 3); instance.testWorld().BlockAt(x, y, z) != want {
		t.Fatalf("取消前方块状态 = %d, want dusted=3 (%d)", instance.testWorld().BlockAt(x, y, z), want)
	}

	instance.releaseUseItem(player)

	if player.isBrushing() {
		t.Fatal("松开使用键后仍在刷拭")
	}
	if got := instance.testWorld().BlockAt(x, y, z); got != base {
		t.Fatalf("取消后 dusted 未复位：状态 %d, want %d", got, base)
	}
	if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z)); name != "minecraft:suspicious_sand" {
		t.Fatalf("取消后方块 = %s, want suspicious_sand", name)
	}
	if held := player.inventory.Get(player.selectedHotbarSlot()); held.Damage != 0 {
		t.Fatalf("取消后刷子耐久损耗 = %d, want 0", held.Damage)
	}
	if got := droppedItemCount(instance); len(got) != 0 {
		t.Fatalf("取消后仍产出掉落：%v", got)
	}
}

// mustBrushState 返回可刷方块指定 dusted 阶段的状态（测试辅助）。
func mustBrushState(t *testing.T, name string, dusted int) uint16 {
	t.Helper()
	state, ok := brushDustedState(name, dusted)
	if !ok {
		t.Fatalf("缺少 %s dusted=%d 状态", name, dusted)
	}
	return state
}
