//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 雕纹书架方块状态回归测试：slot_0_occupied…slot_5_occupied 必须跟随
// 方块实体槽位内容变化，facing 在修改槽位后保持不变，客户端通过方块更新
// 看到书的显示/隐藏。方块实体仍是内容权威来源。
//
// 状态布局来自 1.21.11 reports/blocks.json：facing（north、south、west、east）
// 外层 × 6 个布尔属性（slot_0_occupied 为最高位、slot_5_occupied 为最低位，
// true 排在 false 前），共 256 个状态。

// bookshelfOccupied 把测试槽位编号转换为占用期望表。
func bookshelfOccupied(slots ...int) (occupied [chiseledBookshelfSlots]bool) {
	for _, slot := range slots {
		occupied[slot] = true
	}
	return occupied
}

// checkChiseledBookshelfState 断言方块状态的 facing 与 6 个占用位。
func checkChiseledBookshelfState(t *testing.T, instance *Server, x, y, z int, wantFacing string, want [chiseledBookshelfSlots]bool) {
	t.Helper()
	name, props := blockProps(t, instance, x, y, z)
	if name != chiseledBookshelfName {
		t.Fatalf("(%d,%d,%d) 方块 = %s, want %s", x, y, z, name, chiseledBookshelfName)
	}
	if got := props["facing"]; got != wantFacing {
		t.Fatalf("(%d,%d,%d) facing = %q, want %q", x, y, z, got, wantFacing)
	}
	if len(props) != chiseledBookshelfSlots+1 {
		t.Fatalf("(%d,%d,%d) 属性数量 = %d, want %d: %v", x, y, z, len(props), chiseledBookshelfSlots+1, props)
	}
	for i, prop := range chiseledBookshelfSlotProps {
		value, ok := props[prop]
		if !ok {
			t.Fatalf("(%d,%d,%d) 缺少属性 %s: %v", x, y, z, prop, props)
		}
		if got := value == "true"; got != want[i] {
			t.Fatalf("(%d,%d,%d) 槽位 %d 占用 = %v, want %v（%s=%q）", x, y, z, i, got, want[i], prop, value)
		}
	}
}

// checkChiseledBookshelfStateMatchesEntity 断言状态占用位与方块实体内容一致。
func checkChiseledBookshelfStateMatchesEntity(t *testing.T, instance *Server, x, y, z int, facing string) {
	t.Helper()
	slots, _ := bookshelfSlotsForTest(t, instance, x, y, z)
	var occupied [chiseledBookshelfSlots]bool
	for i, stack := range slots {
		occupied[i] = !stack.IsEmpty()
	}
	checkChiseledBookshelfState(t, instance, x, y, z, facing, occupied)
}

// TestChiseledBookshelfStateTracksSlotOccupancy 验证右键放入/取出书后，状态中
// 对应的 slot_N_occupied 位变化，且始终与方块实体的 6 个槽位一致。
func TestChiseledBookshelfStateTracksSlotOccupancy(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	checkChiseledBookshelfState(t, instance, x, y, z, "north", bookshelfOccupied())

	bookID := bookshelfBookID(t, "minecraft:book")
	player.inventory.Set(0, item.Stack{ItemID: bookID, Count: 4})
	player.setSelectedHotbarSlot(0)

	useBookshelf(instance, player, x, y, z, 0)
	checkChiseledBookshelfState(t, instance, x, y, z, "north", bookshelfOccupied(0))
	checkChiseledBookshelfStateMatchesEntity(t, instance, x, y, z, "north")

	useBookshelf(instance, player, x, y, z, 4)
	checkChiseledBookshelfState(t, instance, x, y, z, "north", bookshelfOccupied(0, 4))
	checkChiseledBookshelfStateMatchesEntity(t, instance, x, y, z, "north")

	// 取出槽位 0 后只清除该位，槽位 4 的书仍可见。
	useBookshelf(instance, player, x, y, z, 0)
	checkChiseledBookshelfState(t, instance, x, y, z, "north", bookshelfOccupied(4))
	checkChiseledBookshelfStateMatchesEntity(t, instance, x, y, z, "north")
}

// TestChiseledBookshelfStateMapping 直接覆盖 4 种 facing × 6 个槽位的状态映射：
// 每次只占用一个槽位，新状态必须保留 facing，并且只有该槽位的占用位为 true。
func TestChiseledBookshelfStateMapping(t *testing.T) {
	bookID := bookshelfBookID(t, "minecraft:book")
	for _, facing := range []string{"north", "south", "west", "east"} {
		props := map[string]string{"facing": facing}
		for _, prop := range chiseledBookshelfSlotProps {
			props[prop] = "false"
		}
		base, ok := registry.BlockStateWithProps(chiseledBookshelfName, props)
		if !ok {
			t.Fatalf("缺少 facing=%s 的空书架状态", facing)
		}
		for slot := 0; slot < chiseledBookshelfSlots; slot++ {
			var slots [chiseledBookshelfSlots]item.Stack
			slots[slot] = item.Stack{ItemID: bookID, Count: 1}
			next, ok := chiseledBookshelfState(base, &slots)
			if !ok || next == 0 {
				t.Fatalf("facing=%s 槽位 %d 无法映射状态", facing, slot)
			}
			name, got, ok := registry.StateProps(next)
			if !ok || name != chiseledBookshelfName {
				t.Fatalf("facing=%s 槽位 %d 状态 %d 不属于 %s", facing, slot, next, chiseledBookshelfName)
			}
			if got["facing"] != facing {
				t.Fatalf("facing=%s 槽位 %d 新状态 facing = %q", facing, slot, got["facing"])
			}
			for i, prop := range chiseledBookshelfSlotProps {
				want := "false"
				if i == slot {
					want = "true"
				}
				if got[prop] != want {
					t.Fatalf("facing=%s 槽位 %d 的属性 %s = %q, want %q", facing, slot, prop, got[prop], want)
				}
			}
		}
	}
}

// TestChiseledBookshelfStateKeepsFacing 验证非默认朝向的书架在放入/取出书后
// 保持 facing=east，并按东面的局部横轴更新对应槽位（z 轴镜像）。
func TestChiseledBookshelfStateKeepsFacing(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	props := map[string]string{"facing": "east"}
	for _, prop := range chiseledBookshelfSlotProps {
		props[prop] = "false"
	}
	placeState(t, instance, x, y, z, chiseledBookshelfName, props)
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, -90, 0)
	checkChiseledBookshelfState(t, instance, x, y, z, "east", bookshelfOccupied())

	bookID := bookshelfBookID(t, "minecraft:book")
	player.inventory.Set(0, item.Stack{ItemID: bookID, Count: 2})
	player.setSelectedHotbarSlot(0)

	// 东面：column = 1 - cursorZ。z=0.1 → 第 2 列（槽位 2），y=0.25 → 下排。
	useEastFace := func() {
		instance.handleUseItemOn(player, protocol.UseItemOn{
			X: x, Y: y, Z: z, Direction: 5,
			CursorX: 0.5, CursorY: 0.25, CursorZ: 0.1,
		})
	}
	useEastFace()
	checkChiseledBookshelfState(t, instance, x, y, z, "east", bookshelfOccupied(2))
	checkChiseledBookshelfStateMatchesEntity(t, instance, x, y, z, "east")

	useEastFace()
	checkChiseledBookshelfState(t, instance, x, y, z, "east", bookshelfOccupied())
	checkChiseledBookshelfStateMatchesEntity(t, instance, x, y, z, "east")
}

// TestChiseledBookshelfHopperStateUpdates 验证漏斗插入/抽取后状态占用位跟随
// 方块实体变化（漏斗路径与右键路径共用 saveChiseledBookshelf）。
func TestChiseledBookshelfHopperStateUpdates(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, chiseledBookshelfName)
	checkChiseledBookshelfState(t, instance, x, y, z, "north", bookshelfOccupied())

	bookID := bookshelfBookID(t, "minecraft:book")
	above := hopperAt(t, instance, x, y+1, z, "down")
	setHopperSlot(above, 0, item.Stack{ItemID: bookID, Count: 2})
	instance.tick()
	checkChiseledBookshelfState(t, instance, x, y, z, "north", bookshelfOccupied(0))
	checkChiseledBookshelfStateMatchesEntity(t, instance, x, y, z, "north")

	// 停止上方漏斗，从下方漏斗抽取槽位 0。
	setHopperSlot(above, 0, item.Empty())
	below := hopperAt(t, instance, x, y-1, z, "north")
	instance.tick()
	if got := hopperSlotAt(below, 0); got.ItemID != bookID || got.Count != 1 {
		t.Fatalf("下方漏斗 = %+v, want 1 本书", got)
	}
	checkChiseledBookshelfState(t, instance, x, y, z, "north", bookshelfOccupied())
	checkChiseledBookshelfStateMatchesEntity(t, instance, x, y, z, "north")
}

// TestChiseledBookshelfPlacementStates 验证生成器输出的放置状态：四个朝向
// 均存在、6 个槽位为空，避免放下书架时客户端直接显示书。
func TestChiseledBookshelfPlacementStates(t *testing.T) {
	states := registry.PlacementFacing[chiseledBookshelfName]
	for index, wantFacing := range []string{"north", "south", "west", "east"} {
		state := states[index+2]
		if state == 0 {
			t.Fatalf("缺少 facing=%s 的放置状态", wantFacing)
		}
		name, props, ok := registry.StateProps(state)
		if !ok || name != chiseledBookshelfName {
			t.Fatalf("facing=%s 状态 %d 不属于 %s", wantFacing, state, chiseledBookshelfName)
		}
		if got := props["facing"]; got != wantFacing {
			t.Fatalf("facing=%s 放置状态的 facing = %q", wantFacing, got)
		}
		for i, prop := range chiseledBookshelfSlotProps {
			if got := props[prop]; got != "false" {
				t.Fatalf("facing=%s 放置状态槽位 %d = %q, want false", wantFacing, i, got)
			}
		}
	}
}

// TestChiseledBookshelfOrientationPlacement 验证放置时按玩家水平朝向选择
// 朝向状态（原版 HorizontalDirectionalBlock：facing = 玩家朝向的反方向）。
func TestChiseledBookshelfOrientationPlacement(t *testing.T) {
	state := registry.BlockStateIDs[chiseledBookshelfName]
	cases := []struct {
		yaw    float32
		facing string
	}{
		{0, "north"},
		{90, "east"},
		{180, "south"},
		{270, "west"},
	}
	for _, tc := range cases {
		got, gotName, ok := orientPlacement(chiseledBookshelfName, state, tc.yaw, 0, useAt(0, 0, 0, 1, 0.5))
		if !ok || gotName != chiseledBookshelfName {
			t.Fatalf("yaw=%v: ok=%v name=%q", tc.yaw, ok, gotName)
		}
		name, props, ok := registry.StateProps(got)
		if !ok || name != chiseledBookshelfName {
			t.Fatalf("yaw=%v: 状态 %d 不属于 %s", tc.yaw, got, chiseledBookshelfName)
		}
		if props["facing"] != tc.facing {
			t.Fatalf("yaw=%v: facing = %q, want %q", tc.yaw, props["facing"], tc.facing)
		}
		for i, prop := range chiseledBookshelfSlotProps {
			if props[prop] != "false" {
				t.Fatalf("yaw=%v: 放置状态槽位 %d = %q, want false", tc.yaw, i, props[prop])
			}
		}
	}
}

// TestChiseledBookshelfHitSlotFacingMapping 验证命中槽位按 facing 的局部横轴
// 计算（north/south 用 X，west/east 用 Z 并镜像），下排 0–2、上排 3–5。
func TestChiseledBookshelfHitSlotFacingMapping(t *testing.T) {
	cases := []struct {
		facing string
		face   int32
		x, y   float32
		z      float32
		want   int
	}{
		{facing: "north", face: 2, x: 0.1, y: 0.25, z: 0.5, want: 2},
		{facing: "south", face: 3, x: 0.9, y: 0.75, z: 0.5, want: 5},
		{facing: "west", face: 4, x: 0.5, y: 0.25, z: 0.1, want: 0},
		{facing: "east", face: 5, x: 0.5, y: 0.75, z: 0.9, want: 3},
	}
	for _, tc := range cases {
		got, ok := bookshelfHitSlotForFacing(tc.facing, protocol.UseItemOn{
			Direction: tc.face, CursorX: tc.x, CursorY: tc.y, CursorZ: tc.z,
		})
		if !ok || got != tc.want {
			t.Fatalf("facing=%s 面 %d 光标 (%.2f,%.2f,%.2f) = %d(ok=%v), want %d",
				tc.facing, tc.face, tc.x, tc.y, tc.z, got, ok, tc.want)
		}
	}
}
