//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"

	"gmcs/internal/registry"
)

// testPathGrid 从 (x,z) → 脚部 Y 的高度表构造行走网格；缺失的列不可行走。
type testPathGrid map[[2]int]int

func (g testPathGrid) grid() PathGrid {
	return func(x, z int) (int, bool) {
		feet, ok := g[[2]int{x, z}]
		return feet, ok
	}
}

// assertPathValid 校验路径的连续性与合法性。
func assertPathValid(t *testing.T, grid PathGrid, from, goal PathNode, path []PathNode, limits PathLimits) {
	t.Helper()
	current := from
	if feet, ok := grid(from.X, from.Z); ok {
		current.Y = feet
	}
	for i, node := range path {
		if _, ok := grid(node.X, node.Z); !ok {
			t.Fatalf("路径节点 %d %v 不可行走", i, node)
		}
		dx := current.X - node.X
		if dx < 0 {
			dx = -dx
		}
		dz := current.Z - node.Z
		if dz < 0 {
			dz = -dz
		}
		if dx > 1 || dz > 1 || dx+dz == 0 {
			t.Fatalf("路径节点 %d %v 与前一节点 %v 不相邻（dx=%d dz=%d）", i, node, current, dx, dz)
		}
		dy := node.Y - current.Y
		if dy > limits.MaxStepUp || dy < -limits.MaxFall {
			t.Fatalf("路径节点 %d 落差 %d 超限", i, dy)
		}
		current = node
	}
	dx := current.X - goal.X
	if dx < 0 {
		dx = -dx
	}
	dz := current.Z - goal.Z
	if dz < 0 {
		dz = -dz
	}
	if dx > 1 || dz > 1 {
		t.Fatalf("路径终点 %v 与目标 %v 不相邻（dx=%d dz=%d）", current, goal, dx, dz)
	}
}

func TestFindPathStraightLine(t *testing.T) {
	heights := testPathGrid{}
	for x := 0; x <= 6; x++ {
		heights[[2]int{x, 0}] = 64
	}
	grid := heights.grid()
	from := PathNode{X: 0, Y: 64, Z: 0}
	goal := PathNode{X: 5, Y: 64, Z: 0}
	path := FindPath(grid, from, goal, DefaultPathLimits())
	if path == nil {
		t.Fatal("直线路径不应为 nil")
	}
	if len(path) != 4 { // 0→1→2→3→4，与目标 5 相邻即停
		t.Fatalf("路径长度 = %d, want 4（%v）", len(path), path)
	}
	if last := path[len(path)-1]; last.X != 4 || last.Z != 0 {
		t.Fatalf("路径终点 = %v, want (4,*,0)", last)
	}
	assertPathValid(t, grid, from, goal, path, DefaultPathLimits())
}

func TestFindPathAroundWall(t *testing.T) {
	// 7×5 平地，x=3 处 z=1..3 是墙（不可行走），只能从 z=0 或 z=4 绕行。
	heights := testPathGrid{}
	for x := 0; x <= 6; x++ {
		for z := 0; z <= 4; z++ {
			if x == 3 && z >= 1 && z <= 3 {
				continue
			}
			heights[[2]int{x, z}] = 64
		}
	}
	grid := heights.grid()
	from := PathNode{X: 0, Y: 64, Z: 2}
	goal := PathNode{X: 6, Y: 64, Z: 2}
	path := FindPath(grid, from, goal, DefaultPathLimits())
	if path == nil {
		t.Fatal("绕墙路径不应为 nil")
	}
	// 八邻接允许斜向绕行，路径会比旧的四邻接实现短；这里只要求至少
	// 能离开起点并绕过墙体。
	if len(path) < 4 {
		t.Fatalf("绕墙路径过短：%v", path)
	}
	assertPathValid(t, grid, from, goal, path, DefaultPathLimits())
	// 必须经过 z=0 或 z=4 的绕行点。
	detoured := false
	for _, node := range path {
		if node.Z == 0 || node.Z == 4 {
			detoured = true
		}
	}
	if !detoured {
		t.Fatalf("路径未绕行：%v", path)
	}
}

func TestFindPathStepUpAndDown(t *testing.T) {
	// x=0..2 高 64，x=3 高 65，x=4 高 66：允许逐级上跳。
	heights := testPathGrid{
		{0, 0}: 64, {1, 0}: 64, {2, 0}: 64, {3, 0}: 65, {4, 0}: 66,
	}
	grid := heights.grid()
	path := FindPath(grid, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 4, Y: 66, Z: 0}, DefaultPathLimits())
	if path == nil {
		t.Fatal("逐级上跳路径不应为 nil")
	}
	assertPathValid(t, grid, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 4, Y: 66, Z: 0}, path, DefaultPathLimits())

	// 2 格高的墙无法直接上跳，且无绕行。
	blocked := testPathGrid{{0, 0}: 64, {1, 0}: 66}
	path = FindPath(blocked.grid(), PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 1, Y: 66, Z: 0}, DefaultPathLimits())
	if path != nil {
		t.Fatalf("2 格高差不应有路径：%v", path)
	}
}

func TestFindPathFallLimit(t *testing.T) {
	// 下落 4 格超过 MaxFall=3。
	heights := testPathGrid{{0, 0}: 64, {1, 0}: 60}
	path := FindPath(heights.grid(), PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 1, Y: 60, Z: 0}, DefaultPathLimits())
	if path != nil {
		t.Fatalf("超过下落上限不应有路径：%v", path)
	}
	// 下落 3 格允许。
	heights[[2]int{1, 0}] = 61
	path = FindPath(heights.grid(), PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 1, Y: 61, Z: 0}, DefaultPathLimits())
	if path == nil {
		t.Fatal("下落 3 格应有路径")
	}
}

func TestFindPathUnreachable(t *testing.T) {
	// 孤立列。
	heights := testPathGrid{{0, 0}: 64, {5, 5}: 64}
	path := FindPath(heights.grid(), PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 5, Y: 64, Z: 5}, DefaultPathLimits())
	if path != nil {
		t.Fatalf("不可达目标不应有路径：%v", path)
	}
}

func TestFindPathAlreadyAdjacent(t *testing.T) {
	heights := testPathGrid{{0, 0}: 64, {1, 0}: 64}
	path := FindPath(heights.grid(), PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 1, Y: 64, Z: 0}, DefaultPathLimits())
	if path == nil {
		t.Fatal("相邻目标应返回非 nil 空路径")
	}
	if len(path) != 0 {
		t.Fatalf("相邻目标路径应为空：%v", path)
	}
	// 相邻但高差 2 格：不算到达。
	heights[[2]int{1, 0}] = 66
	path = FindPath(heights.grid(), PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 1, Y: 66, Z: 0}, DefaultPathLimits())
	if path != nil {
		t.Fatalf("高差 2 格不应到达：%v", path)
	}
}

func TestFindPathRangeAndNodeLimits(t *testing.T) {
	heights := testPathGrid{}
	for x := 0; x <= 200; x++ {
		heights[[2]int{x, 0}] = 64
	}
	grid := heights.grid()
	from := PathNode{X: 0, Y: 64, Z: 0}
	goal := PathNode{X: 150, Y: 64, Z: 0}
	if path := FindPath(grid, from, goal, DefaultPathLimits()); path != nil {
		t.Fatalf("超出 MaxRange 不应有路径：len=%d", len(path))
	}
	limits := DefaultPathLimits()
	limits.MaxNodes = 20
	goal = PathNode{X: 100, Y: 64, Z: 0}
	if path := FindPath(grid, from, goal, limits); path != nil {
		t.Fatalf("超出 MaxNodes 不应有路径：len=%d", len(path))
	}
}

func TestSurfacePathGrid(t *testing.T) {
	w := newTestWorld(t)
	grid := SurfacePathGrid(w)
	feet, ok := grid(0, 0)
	if !ok {
		t.Fatal("平地列应可行走")
	}
	if feet <= WorldMinY {
		t.Fatalf("脚部 Y = %d 不合理", feet)
	}
	// 把 (4, 4) 的地表替换为水：该列不再可行走。
	if !w.SetBlock(4, feet-1, 4, WaterBlock) {
		t.Fatal("设置水方块失败")
	}
	if _, ok := grid(4, 4); ok {
		t.Fatal("水面列不应可行走")
	}
}

// TestSurfacePathGridIgnoresEmptyCollisionPlants 验证列顶的高草/花等空碰撞方块
// 不抬高脚部位置，也不阻止寻路；栅栏等占据脚部且顶面不是满格的方块不可作为
// 支撑或通行列。
func TestSurfacePathGridIgnoresEmptyCollisionPlants(t *testing.T) {
	w := newTestWorld(t)
	grid := SurfacePathGrid(w)
	baseFeet, ok := grid(0, 0)
	if !ok {
		t.Fatal("平地列应可行走")
	}
	grass, ok := registry.BlockStateIDs["minecraft:short_grass"]
	if !ok {
		t.Fatal("short_grass state missing")
	}
	if !w.SetBlock(2, baseFeet, 0, grass) {
		t.Fatal("放置高草失败")
	}
	if feet, ok := grid(2, 0); !ok || feet != baseFeet {
		t.Fatalf("高草列脚部 = (%d, %v), want (%d, true)", feet, ok, baseFeet)
	}
	fence, ok := registry.BlockStateIDs["minecraft:oak_fence"]
	if !ok {
		t.Fatal("oak_fence state missing")
	}
	if !w.SetBlock(3, baseFeet, 0, fence) {
		t.Fatal("放置栅栏失败")
	}
	if feet, ok := grid(3, 0); ok {
		t.Fatalf("栅栏列不应可行走，feet = %d", feet)
	}
}

func TestFindPathUsesDiagonal(t *testing.T) {
	grid := func(x, z int) (int, bool) { return 64, true }
	path := FindPath(grid, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 2, Y: 64, Z: 2}, DefaultPathLimits())
	if len(path) != 1 {
		t.Fatalf("diagonal path length = %d (%v), want 1", len(path), path)
	}
	if path[0] != (PathNode{X: 1, Y: 64, Z: 1}) {
		t.Fatalf("diagonal path node = %v, want (1,64,1)", path[0])
	}
}

func TestFindPathDoesNotCutCorners(t *testing.T) {
	// 只有对角方向开放，两个正交列都是障碍：不能斜穿。
	grid := func(x, z int) (int, bool) {
		if x == 1 && z == 0 || x == 0 && z == 1 {
			return 0, false
		}
		return 64, true
	}
	path := FindPath(grid, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 1, Y: 64, Z: 1}, DefaultPathLimits())
	if len(path) != 0 {
		t.Fatalf("corner-cutting path = %v, want nil", path)
	}
}
