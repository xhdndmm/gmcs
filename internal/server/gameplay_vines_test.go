//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 藤蔓随机刻测试：minecraft:vine 扩散/补面、weeping_vines/twisting_vines
// 的 age 驱动生长与上限，以及随机刻表登记。
//
// 状态布局（1.21.11 blocks.json）：
//   - minecraft:vine 共 32 个状态，区间起点是 5 个面全部 true，每清除一个面
//     状态 ID +1（位权 west=1、up=2、south=4、north=8、east=16），默认状态
//     8188 是全部 false；
//   - weeping_vines/twisting_vines 各有 26 个状态（age 0..25，age 是唯一属性，
//     区间起点即 age=0）；对应的 *_vines_plant 是单状态本体。

const (
	vineTestFaceWest uint16 = 1 << iota
	vineTestFaceUp
	vineTestFaceSouth
	vineTestFaceNorth
	vineTestFaceEast
)

// vineTestState 按面掩码返回 minecraft:vine 的状态 ID。
func vineTestState(t *testing.T, mask uint16) uint16 {
	t.Helper()
	defaultState, ok := registry.BlockStateIDs["minecraft:vine"]
	if !ok {
		t.Fatal("缺少方块 minecraft:vine")
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.Name != "minecraft:vine" || r.End-r.Start != 31 {
		t.Fatalf("minecraft:vine 状态区间异常：%+v ok=%v", r, ok)
	}
	if mask > 31 {
		t.Fatalf("藤蔓面掩码 %d 超出 0..31", mask)
	}
	return r.Start + (31 - mask)
}

// vineTestHeadState 按 age 返回 weeping_vines/twisting_vines 尖端的
// 状态 ID。
func vineTestHeadState(t *testing.T, name string, age int) uint16 {
	t.Helper()
	if age < 0 || age > 25 {
		t.Fatalf("%s age %d 超出 0..25", name, age)
	}
	defaultState, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块 %s", name)
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.Name != name || r.End-r.Start != 25 {
		t.Fatalf("%s 状态区间异常：%+v ok=%v", name, r, ok)
	}
	return r.Start + uint16(age)
}

// TestVineRandomTickAddsFaceTowardSolidBlock 验证随机刻给现有藤蔓补上朝
// 相邻实心方块的面：状态位为 east、广播后的方块状态与面属性一致。
func TestVineRandomTickAddsFaceTowardSolidBlock(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, y, z := 0, groundY+3, 0
	if !w.SetBlock(x+1, y, z, world.StoneBlock) {
		t.Fatal("放置东侧石头失败")
	}
	initial := vineTestState(t, 0)
	if !w.SetBlock(x, y, z, initial) {
		t.Fatal("放置藤蔓失败")
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	want := vineTestState(t, vineTestFaceEast)
	for i := 0; i < 4000; i++ {
		state := w.BlockAt(x, y, z)
		if state == want {
			return
		}
		if state != initial {
			t.Fatalf("藤蔓状态变为 %d，want %d（east=true）", state, want)
		}
		instance.tickVineAt(w, key, state)
	}
	t.Fatal("随机刻 4000 次后藤蔓仍未连接东侧实心方块")
}

// TestVineRandomTickSpreadsAlongSupportedFace 验证随机刻把藤蔓扩散到相邻
// 空气格：当前藤蔓同时贴着东、南两面墙，西侧空气格靠南面墙支撑，扩散出的
// 新藤蔓应只带 south 面。
func TestVineRandomTickSpreadsAlongSupportedFace(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, y, z := 0, groundY+3, 0
	for _, pos := range [][3]int{
		{x + 1, y, z},     // 当前藤蔓的东侧墙
		{x, y, z + 1},     // 当前藤蔓的南侧墙
		{x - 1, y, z + 1}, // 西侧空气格的南侧墙
	} {
		if !w.SetBlock(pos[0], pos[1], pos[2], world.StoneBlock) {
			t.Fatalf("放置石头 (%d,%d,%d) 失败", pos[0], pos[1], pos[2])
		}
	}
	initial := vineTestState(t, vineTestFaceEast|vineTestFaceSouth)
	if !w.SetBlock(x, y, z, initial) {
		t.Fatal("放置藤蔓失败")
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	want := vineTestState(t, vineTestFaceSouth)
	for i := 0; i < 4000; i++ {
		state := w.BlockAt(x-1, y, z)
		if state == want {
			return
		}
		if state != world.AirBlock {
			t.Fatalf("西侧目标格状态 = %d，want %d（south=true）", state, want)
		}
		instance.tickVineAt(w, key, w.BlockAt(x, y, z))
	}
	t.Fatal("随机刻 4000 次后藤蔓仍未扩散到西侧受支撑的空气格")
}

// TestVineRandomTickDoesNotSpreadWithoutSupport 验证没有实心面支撑时藤蔓
// 既不改变自身状态，也不向空气格扩散。
func TestVineRandomTickDoesNotSpreadWithoutSupport(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, y, z := 0, groundY+3, 0
	initial := vineTestState(t, 0)
	if !w.SetBlock(x, y, z, initial) {
		t.Fatal("放置藤蔓失败")
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	for i := 0; i < 4000; i++ {
		state := w.BlockAt(x, y, z)
		if state != initial {
			t.Fatalf("无支撑藤蔓状态变为 %d，want %d", state, initial)
		}
		instance.tickVineAt(w, key, state)
	}
	for _, off := range [][3]int{{0, 1, 0}, {0, -1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}} {
		if got := w.BlockAt(x+off[0], y+off[1], z+off[2]); got != world.AirBlock {
			t.Errorf("无支撑藤蔓在偏移 %v 处生成了方块 %d", off, got)
		}
	}
}

// TestWeepingVinesRandomTickGrowsDownward 验证垂泪藤尖端向下长一格：
// 原尖端变为 weeping_vines_plant 本体，新尖端 age=1 并登记随机刻。
func TestWeepingVinesRandomTickGrowsDownward(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 4
	head := vineTestHeadState(t, "minecraft:weeping_vines", 0)
	if !w.SetBlock(x, y, z, head) {
		t.Fatal("放置垂泪藤尖端失败")
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	for i := 0; i < 4000 && w.BlockAt(x, y-1, z) == world.AirBlock; i++ {
		state := w.BlockAt(x, y, z)
		if state != head {
			t.Fatalf("生长前尖端状态 = %d，want %d", state, head)
		}
		instance.tickWeepingVinesAt(w, key, state)
	}
	wantHead := vineTestHeadState(t, "minecraft:weeping_vines", 1)
	if got := w.BlockAt(x, y-1, z); got != wantHead {
		t.Fatalf("下方新尖端状态 = %d，want %d（age=1）", got, wantHead)
	}
	body, ok := registry.BlockStateIDs["minecraft:weeping_vines_plant"]
	if !ok {
		t.Fatal("缺少方块 minecraft:weeping_vines_plant")
	}
	if got := w.BlockAt(x, y, z); got != body {
		t.Errorf("原尖端下方本体状态 = %d，want %d", got, body)
	}
	instance.farmMu.Lock()
	_, registered := instance.crops[containerKey{dim: world.DimensionOverworld, x: x, y: y - 1, z: z}]
	instance.farmMu.Unlock()
	if !registered {
		t.Error("垂泪藤新尖端未登记随机刻")
	}
}

// TestTwistingVinesRandomTickGrowsUpward 验证缠怨藤尖端向上长一格：
// 原尖端变为 twisting_vines_plant 本体，新尖端 age=1 并登记随机刻。
func TestTwistingVinesRandomTickGrowsUpward(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	groundY := hopperTestPad(t, instance, 0, 0, 6)
	x, z := 0, 0
	y := groundY + 4
	head := vineTestHeadState(t, "minecraft:twisting_vines", 0)
	if !w.SetBlock(x, y, z, head) {
		t.Fatal("放置缠怨藤尖端失败")
	}
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	for i := 0; i < 4000 && w.BlockAt(x, y+1, z) == world.AirBlock; i++ {
		state := w.BlockAt(x, y, z)
		if state != head {
			t.Fatalf("生长前尖端状态 = %d，want %d", state, head)
		}
		instance.tickTwistingVinesAt(w, key, state)
	}
	wantHead := vineTestHeadState(t, "minecraft:twisting_vines", 1)
	if got := w.BlockAt(x, y+1, z); got != wantHead {
		t.Fatalf("上方新尖端状态 = %d，want %d（age=1）", got, wantHead)
	}
	body, ok := registry.BlockStateIDs["minecraft:twisting_vines_plant"]
	if !ok {
		t.Fatal("缺少方块 minecraft:twisting_vines_plant")
	}
	if got := w.BlockAt(x, y, z); got != body {
		t.Errorf("原尖端上方本体状态 = %d，want %d", got, body)
	}
	instance.farmMu.Lock()
	_, registered := instance.crops[containerKey{dim: world.DimensionOverworld, x: x, y: y + 1, z: z}]
	instance.farmMu.Unlock()
	if !registered {
		t.Error("缠怨藤新尖端未登记随机刻")
	}
}

// TestGrowingVinesRandomTickStopsAtMaxAge 验证两种藤蔓 age=25 时不再生长，
// 目标空气格保持不变。
func TestGrowingVinesRandomTickStopsAtMaxAge(t *testing.T) {
	tests := []struct {
		name string
		dy   int
		tick func(*Server, *world.World, containerKey, uint16)
	}{
		{"minecraft:weeping_vines", -1, func(s *Server, w *world.World, key containerKey, state uint16) {
			s.tickWeepingVinesAt(w, key, state)
		}},
		{"minecraft:twisting_vines", 1, func(s *Server, w *world.World, key containerKey, state uint16) {
			s.tickTwistingVinesAt(w, key, state)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			w := instance.testWorld()
			groundY := hopperTestPad(t, instance, 0, 0, 6)
			x, z := 0, 0
			y := groundY + 4
			head := vineTestHeadState(t, tc.name, 25)
			if !w.SetBlock(x, y, z, head) {
				t.Fatalf("放置 %s age=25 尖端失败", tc.name)
			}
			key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
			for i := 0; i < 4000; i++ {
				state := w.BlockAt(x, y, z)
				if state != head {
					t.Fatalf("age=25 尖端状态变为 %d，want %d", state, head)
				}
				tc.tick(instance, w, key, state)
			}
			if got := w.BlockAt(x, y+tc.dy, z); got != world.AirBlock {
				t.Errorf("age=25 仍生长出方块 %d", got)
			}
		})
	}
}

// TestGrowingVinesRandomTickRequiresAir 验证两种藤蔓只长进空气：目标格是
// 石头时尖端不生长、石头不变。
func TestGrowingVinesRandomTickRequiresAir(t *testing.T) {
	tests := []struct {
		name string
		dy   int
		tick func(*Server, *world.World, containerKey, uint16)
	}{
		{"minecraft:weeping_vines", -1, func(s *Server, w *world.World, key containerKey, state uint16) {
			s.tickWeepingVinesAt(w, key, state)
		}},
		{"minecraft:twisting_vines", 1, func(s *Server, w *world.World, key containerKey, state uint16) {
			s.tickTwistingVinesAt(w, key, state)
		}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			w := instance.testWorld()
			groundY := hopperTestPad(t, instance, 0, 0, 6)
			x, z := 0, 0
			y := groundY + 4
			if !w.SetBlock(x, y+tc.dy, z, world.StoneBlock) {
				t.Fatal("放置目标石头失败")
			}
			head := vineTestHeadState(t, tc.name, 0)
			if !w.SetBlock(x, y, z, head) {
				t.Fatalf("放置 %s 尖端失败", tc.name)
			}
			key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
			for i := 0; i < 4000; i++ {
				state := w.BlockAt(x, y, z)
				if state != head {
					t.Fatalf("目标非空气时尖端状态变为 %d，want %d", state, head)
				}
				tc.tick(instance, w, key, state)
			}
			if got := w.BlockAt(x, y+tc.dy, z); got != world.StoneBlock {
				t.Errorf("目标石头被改为 %d", got)
			}
		})
	}
}

// TestVineRandomTickRegistration 验证 vine、weeping_vines、twisting_vines
// 的全部随机刻状态都在现有随机刻表中，而本体方块不登记（它们没有随机刻）。
func TestVineRandomTickRegistration(t *testing.T) {
	for _, state := range []uint16{
		vineTestState(t, 0),
		vineTestState(t, vineTestFaceWest|vineTestFaceUp|vineTestFaceSouth|vineTestFaceNorth|vineTestFaceEast),
		vineTestHeadState(t, "minecraft:weeping_vines", 0),
		vineTestHeadState(t, "minecraft:weeping_vines", 25),
		vineTestHeadState(t, "minecraft:twisting_vines", 0),
		vineTestHeadState(t, "minecraft:twisting_vines", 25),
	} {
		if !isGrowableCropState(state) {
			t.Errorf("藤蔓状态 %d 未登记随机刻", state)
		}
	}
	for _, name := range []string{"minecraft:weeping_vines_plant", "minecraft:twisting_vines_plant"} {
		state, ok := registry.BlockStateIDs[name]
		if !ok {
			t.Fatalf("缺少方块 %s", name)
		}
		if isGrowableCropState(state) {
			t.Errorf("%s 本体不应登记随机刻", name)
		}
	}
}
