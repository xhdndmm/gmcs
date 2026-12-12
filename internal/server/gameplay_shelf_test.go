//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 架子（minecraft:*_shelf）基础存储回归测试：状态布局、右键放入/取出、
// 方块实体持久化、破坏掉落与 powered 随红石信号更新。
//
// 状态编号对照 1.21.11 reports/blocks.json：facing（north/south/west/east）×
// powered（true/false）× side_chain（unconnected/right/center/left）×
// waterlogged（true/false），共 64 个状态；oak_shelf 占 2911–2974，默认状态
// （north/false/unconnected/false）是 2920。
//
// 未验证项：物品内容没有 Block Entity Data 同步给客户端（架子上看不到物品），
// 破坏时内容直接掉落到世界而不是写进架子物品的 minecraft:container 组件；
// side_chain 未跟随邻居更新。详见 shelf.go 顶部说明。

// newShelfTestSpec 返回无网络会话的服务器与可直接调用方块交互入口的会话。
func newShelfTestSpec(t *testing.T) (*Server, *session) {
	t.Helper()
	instance := newHopperTestServer(t)
	return instance, &session{server: instance, name: "Shelver", writer: io.Discard}
}

// shelfCursorForSlot 返回命中架子第 slot 列（0–2）的光标坐标与点击面：
// 点击南面（Direction 3）、局部横轴 X 上 0.1/0.5/0.9。
func shelfCursorForSlot(slot int) (cursorX, cursorY, cursorZ float32) {
	columns := [shelfSlots]float32{0.1, 0.5, 0.9}
	return columns[slot], 0.5, 0.5
}

// useShelfSlot 通过真实交互入口右键架子指定槽位。
func useShelfSlot(instance *Server, player *session, x, y, z, slot int) {
	cursorX, cursorY, cursorZ := shelfCursorForSlot(slot)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		X: x, Y: y, Z: z, Direction: 3,
		CursorX: cursorX, CursorY: cursorY, CursorZ: cursorZ,
	})
}

// placeShelfForTest 放置默认状态（facing=north）的架子，并把会话站到南侧。
func placeShelfForTest(t *testing.T, instance *Server, player *session, x, y, z int, name string) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块 %s", name)
	}
	if !instance.testWorld().SetBlock(x, y, z, state) {
		t.Fatalf("SetBlock(%s) 失败于 (%d,%d,%d)", name, x, y, z)
	}
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	return state
}

// shelfSlotsForTest 读取架子的 3 个槽位。
func shelfSlotsForTest(t *testing.T, instance *Server, x, y, z int) [shelfSlots]item.Stack {
	t.Helper()
	slots, ok := instance.shelfContents(instance.testWorld(), [3]int{x, y, z})
	if !ok {
		t.Fatalf("读取架子内容失败 (%d,%d,%d)", x, y, z)
	}
	return slots
}

// shelfItemID 返回物品 ID，缺失时终止测试。
func shelfItemID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("缺少物品 %s：%v", name, err)
	}
	return id
}

// TestShelfStateLayout 验证 12 种木质架子的状态布局与 1.21.11 blocks.json 一致：
// 每块 64 个状态、默认状态为 north/false/unconnected/false，且
// (facing, powered, side_chain, waterlogged) 与状态 ID 一一对应。
func TestShelfStateLayout(t *testing.T) {
	known := []struct {
		name  string
		state uint16
		props shelfStateInfo
	}{
		{
			name:  "minecraft:oak_shelf",
			state: 2963, // facing=east, powered=true, side_chain=center, waterlogged=true
			props: shelfStateInfo{facing: "east", powered: true, sideChain: "center", waterlogged: true},
		},
		{
			name:  "minecraft:oak_shelf",
			state: 2954, // facing=west, powered=false, side_chain=right, waterlogged=false
			props: shelfStateInfo{facing: "west", powered: false, sideChain: "right", waterlogged: false},
		},
	}
	for _, tc := range known {
		state, ok := shelfState(tc.name, tc.props.facing, tc.props.sideChain, tc.props.powered, tc.props.waterlogged)
		if !ok || state != tc.state {
			t.Fatalf("%s %+v 状态 = %d(ok=%v), want %d", tc.name, tc.props, state, ok, tc.state)
		}
		info, ok := shelfStateOf(state)
		if !ok {
			t.Fatalf("%s 状态 %d 无法解码", tc.name, state)
		}
		if info.facing != tc.props.facing || info.powered != tc.props.powered ||
			info.sideChain != tc.props.sideChain || info.waterlogged != tc.props.waterlogged {
			t.Fatalf("%s 状态 %d 解码 = %+v, want %+v", tc.name, state, info, tc.props)
		}
	}
	for _, name := range shelfBlockNames {
		defaultState, ok := registry.BlockStateIDs[name]
		if !ok {
			t.Fatalf("缺少方块 %s", name)
		}
		info, ok := shelfStateOf(defaultState)
		if !ok {
			t.Fatalf("%s 默认状态 %d 无法解码", name, defaultState)
		}
		if info.name != name || info.facing != "north" || info.powered ||
			info.sideChain != "unconnected" || info.waterlogged {
			t.Fatalf("%s 默认状态 = %+v, want north/false/unconnected/false", name, info)
		}
		seen := make(map[uint16]struct{}, shelfStateCount)
		for _, facing := range horizontalFacings {
			for _, sideChain := range shelfSideChains {
				for _, powered := range []bool{true, false} {
					for _, waterlogged := range []bool{true, false} {
						state, ok := shelfState(name, facing, sideChain, powered, waterlogged)
						if !ok {
							t.Fatalf("%s 缺少状态 %s/%s/powered=%v/waterlogged=%v",
								name, facing, sideChain, powered, waterlogged)
						}
						if gotStateName, ok := registry.BlockNameByState(state); !ok || gotStateName != name {
							t.Fatalf("%s 的状态 %d 属于 %s", name, state, gotStateName)
						}
						if _, duplicate := seen[state]; duplicate {
							t.Fatalf("%s 状态 %d 重复", name, state)
						}
						seen[state] = struct{}{}
					}
				}
			}
		}
		if len(seen) != shelfStateCount {
			t.Fatalf("%s 状态数 = %d, want %d", name, len(seen), shelfStateCount)
		}
	}
	// 非架子方块与非法属性取值必须被拒绝。
	if _, ok := shelfStateOf(world.AirBlock); ok {
		t.Fatal("空气被当作架子")
	}
	if _, ok := shelfState("minecraft:oak_shelf", "up", "unconnected", false, false); ok {
		t.Fatal("架子接受了非法 facing=up")
	}
	if _, ok := shelfState("minecraft:oak_shelf", "north", "sideways", false, false); ok {
		t.Fatal("架子接受了非法 side_chain")
	}
}

// TestShelfHitSlot 验证命中槽位按 facing 的局部横轴三等分。
func TestShelfHitSlot(t *testing.T) {
	cases := []struct {
		facing string
		face   int32
		x, z   float32
		want   int
	}{
		{facing: "south", face: 3, x: 0.1, z: 0.5, want: 0},
		{facing: "south", face: 3, x: 0.9, z: 0.5, want: 2},
		{facing: "north", face: 2, x: 0.1, z: 0.5, want: 2},
		{facing: "west", face: 4, x: 0.5, z: 0.1, want: 0},
		{facing: "east", face: 5, x: 0.5, z: 0.1, want: 2},
	}
	for _, tc := range cases {
		got, ok := shelfHitSlotForFacing(tc.facing, protocol.UseItemOn{
			Direction: tc.face, CursorX: tc.x, CursorY: 0.5, CursorZ: tc.z,
		})
		if !ok || got != tc.want {
			t.Fatalf("facing=%s 面 %d 光标 (%.1f,%.1f) = %d(ok=%v), want %d",
				tc.facing, tc.face, tc.x, tc.z, got, ok, tc.want)
		}
	}
}

// TestShelfInsertAndTake 验证右键把整组物品放上架子、再次右键整组取回。
func TestShelfInsertAndTake(t *testing.T) {
	instance, player := newShelfTestSpec(t)
	x, y, z := 6, 100, 6
	placeShelfForTest(t, instance, player, x, y, z, "minecraft:oak_shelf")
	stoneID := shelfItemID(t, "minecraft:stone")
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: stoneID, Count: 16})

	useShelfSlot(instance, player, x, y, z, 1)

	slots := shelfSlotsForTest(t, instance, x, y, z)
	if !slots[0].IsEmpty() || !slots[2].IsEmpty() {
		t.Fatalf("未命中的槽位不应有物品：%+v", slots)
	}
	if slots[1].ItemID != stoneID || slots[1].Count != 16 {
		t.Fatalf("放入后槽位 1 = %+v, want 16 个石头", slots[1])
	}
	if held := player.inventory.Get(slot); !held.IsEmpty() {
		t.Fatalf("放入后手持 = %+v, want 空", held)
	}
	if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z)); name != "minecraft:oak_shelf" {
		t.Fatalf("交互后方块 = %s, want oak_shelf", name)
	}

	useShelfSlot(instance, player, x, y, z, 1)

	slots = shelfSlotsForTest(t, instance, x, y, z)
	if !slots[1].IsEmpty() {
		t.Fatalf("取出后槽位 1 = %+v, want 空", slots[1])
	}
	if held := player.inventory.Get(slot); held.ItemID != stoneID || held.Count != 16 {
		t.Fatalf("取出后手持 = %+v, want 16 个石头", held)
	}
}

// TestShelfEmptyHandKeepsContents 验证空手右键有物品的槽位取出物品、空手右键
// 空槽位不改变内容。
func TestShelfEmptyHandKeepsContents(t *testing.T) {
	instance, player := newShelfTestSpec(t)
	x, y, z := 6, 100, 6
	placeShelfForTest(t, instance, player, x, y, z, "minecraft:spruce_shelf")
	appleID := shelfItemID(t, "minecraft:apple")

	useShelfSlot(instance, player, x, y, z, 0)
	if slots := shelfSlotsForTest(t, instance, x, y, z); !slots[0].IsEmpty() {
		t.Fatalf("空手右键空槽位后槽位 0 = %+v, want 空", slots[0])
	}

	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: appleID, Count: 3})
	useShelfSlot(instance, player, x, y, z, 0)
	slots := shelfSlotsForTest(t, instance, x, y, z)
	if slots[0].ItemID != appleID || slots[0].Count != 3 {
		t.Fatalf("放入后槽位 0 = %+v, want 3 个苹果", slots[0])
	}
}

// TestShelfPersists 验证 3 个槽位随方块实体持久化（Flush → 卸载 → 重新加载）。
func TestShelfPersists(t *testing.T) {
	instance, player := newShelfTestSpec(t)
	x, y, z := 6, 100, 6
	placeShelfForTest(t, instance, player, x, y, z, "minecraft:birch_shelf")
	appleID := shelfItemID(t, "minecraft:apple")
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: appleID, Count: 5})
	useShelfSlot(instance, player, x, y, z, 2)

	w := instance.testWorld()
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.UnloadFar([]world.ChunkPos{{X: 1000, Z: 1000}}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Chunk(x>>4, z>>4); err != nil {
		t.Fatal(err)
	}

	slots := shelfSlotsForTest(t, instance, x, y, z)
	if slots[2].ItemID != appleID || slots[2].Count != 5 {
		t.Fatalf("重载后槽位 2 = %+v, want 5 个苹果", slots[2])
	}
}

// TestShelfBreakDropsContents 验证破坏架子时 3 个槽位的内容掉落到世界并清理
// 方块实体。
func TestShelfBreakDropsContents(t *testing.T) {
	instance, player := newShelfTestSpec(t)
	x, y, z := 6, 100, 6
	placeShelfForTest(t, instance, player, x, y, z, "minecraft:jungle_shelf")
	appleID := shelfItemID(t, "minecraft:apple")
	for _, slot := range []int{0, 2} {
		player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: appleID, Count: 1})
		useShelfSlot(instance, player, x, y, z, slot)
	}

	w := instance.testWorld()
	state := w.BlockAt(x, y, z)
	if instance.playerBreakHooks(player, world.DimensionOverworld, w, x, y, z, state) {
		t.Fatal("架子破坏不应由活塞联动处理")
	}
	if got := droppedItemCount(instance)[appleID]; got != 2 {
		t.Fatalf("破坏后掉落 = %d, want 2 个苹果", got)
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	for _, slot := range entity.Items {
		if !slot.IsEmpty() {
			t.Fatalf("破坏后仍有方块实体内容：%+v", entity.Items)
		}
	}
}

// TestShelfPoweredFollowsRedstone 验证内容变化时按相邻红石信号更新 powered。
func TestShelfPoweredFollowsRedstone(t *testing.T) {
	instance, player := newShelfTestSpec(t)
	x, y, z := 6, 100, 6
	placeShelfForTest(t, instance, player, x, y, z, "minecraft:dark_oak_shelf")
	appleID := shelfItemID(t, "minecraft:apple")
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: appleID, Count: 1})
	placeBlockAt(t, instance, x-1, y, z, "minecraft:redstone_block")

	useShelfSlot(instance, player, x, y, z, 1)

	info, ok := shelfStateOf(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatal("架子状态无法解码")
	}
	if !info.powered {
		t.Fatal("相邻红石方块通电时 powered = false, want true")
	}
	if info.facing != "north" || info.sideChain != "unconnected" || info.waterlogged {
		t.Fatalf("内容变化改动了其它属性：%+v", info)
	}

	// 移除红石方块后取出物品：powered 回到 false。
	instance.testWorld().SetBlock(x-1, y, z, world.AirBlock)
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	useShelfSlot(instance, player, x, y, z, 1)
	info, ok = shelfStateOf(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatal("架子状态无法解码")
	}
	if info.powered {
		t.Fatal("红石方块移除后 powered = true, want false")
	}
}

// TestShelfPlacementFacing 验证放置架子的 facing：点击水平面时朝向点击面外侧，
// 点击上/下面时按玩家水平朝向。
func TestShelfPlacementFacing(t *testing.T) {
	instance, _ := newShelfTestSpec(t)
	w := instance.testWorld()
	cases := []struct {
		name      string
		direction int32
		yaw       float32
		want      string
	}{
		{name: "点击南面", direction: 3, yaw: 0, want: "north"},
		{name: "点击西面", direction: 4, yaw: 0, want: "east"},
		{name: "点击顶面朝向 90", direction: 1, yaw: 90, want: "west"},
		{name: "点击底面朝向 180", direction: 0, yaw: 180, want: "north"},
	}
	for _, tc := range cases {
		state, ok := instance.shelfPlacementState("minecraft:oak_shelf", world.AirBlock, w, [3]int{0, 100, 0}, tc.yaw,
			protocol.UseItemOn{Direction: tc.direction, CursorX: 0.5, CursorY: 0.5, CursorZ: 0.5})
		if !ok {
			t.Fatalf("%s: 放置状态缺失", tc.name)
		}
		info, ok := shelfStateOf(state)
		if !ok {
			t.Fatalf("%s: 状态 %d 无法解码", tc.name, state)
		}
		if info.facing != tc.want {
			t.Fatalf("%s: facing = %q, want %q", tc.name, info.facing, tc.want)
		}
		if info.sideChain != "unconnected" || info.waterlogged || info.powered {
			t.Fatalf("%s: 其它属性 = %+v, want unconnected/false/false", tc.name, info)
		}
	}
}
