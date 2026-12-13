//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

// f46Path 前缀的寻路残差测试：门/栅栏门作为可通行节点时的开门代价。
// 无门网格上的 A* 行为见 pathfind_test.go；调用方的门判定见
// internal/server/f46_path_door_test.go。

// f46PathFlatGrid 构造一块 7×3、脚部 Y=64 的平地。
func f46PathFlatGrid() testPathGrid {
	heights := testPathGrid{}
	for x := 0; x <= 6; x++ {
		for z := 0; z <= 2; z++ {
			heights[[2]int{x, z}] = 64
		}
	}
	return heights
}

// TestF46PathOpenableCostPrefersDetour 验证开门代价：中间列需要开门时，
// 代价高会让寻路绕行，代价低则直接穿门。
func TestF46PathOpenableCostPrefersDetour(t *testing.T) {
	grid := f46PathFlatGrid().grid()
	door := func(x, z int) bool { return x == 3 && z == 1 }
	from := PathNode{X: 0, Y: 64, Z: 1}
	goal := PathNode{X: 6, Y: 64, Z: 1}

	limits := DefaultPathLimits()
	limits.OpenableCost = 4
	path := FindPathWithOpenables(grid, door, from, goal, limits)
	if path == nil {
		t.Fatal("绕行路径不应为 nil")
	}
	assertPathValid(t, grid, from, goal, path, limits)
	for _, node := range path {
		if node.X == 3 && node.Z == 1 {
			t.Fatalf("开门代价 4 时仍穿过门列：%v", path)
		}
	}

	limits.OpenableCost = 0.1
	path = FindPathWithOpenables(grid, door, from, goal, limits)
	if path == nil {
		t.Fatal("穿门路径不应为 nil")
	}
	assertPathValid(t, grid, from, goal, path, limits)
	through := false
	for _, node := range path {
		if node.X == 3 && node.Z == 1 {
			through = true
		}
	}
	if !through {
		t.Fatalf("开门代价 0.1 时应直接穿门：%v", path)
	}
}

// TestF46PathOpenableCorridor 验证门是唯一通路时，再高的开门代价也必须走门
// （代价只影响路线选择，不改变可通行性）。
func TestF46PathOpenableCorridor(t *testing.T) {
	heights := testPathGrid{}
	for x := 0; x <= 6; x++ {
		heights[[2]int{x, 0}] = 64
	}
	grid := heights.grid()
	door := func(x, z int) bool { return x == 3 && z == 0 }
	from := PathNode{X: 0, Y: 64, Z: 0}
	goal := PathNode{X: 6, Y: 64, Z: 0}
	limits := DefaultPathLimits()
	limits.OpenableCost = 8
	path := FindPathWithOpenables(grid, door, from, goal, limits)
	if path == nil {
		t.Fatal("唯一通路是门时不应返回 nil")
	}
	assertPathValid(t, grid, from, goal, path, limits)
	through := false
	for _, node := range path {
		if node.X == 3 && node.Z == 0 {
			through = true
		}
	}
	if !through {
		t.Fatalf("门的唯一通路未被使用：%v", path)
	}
}

// TestF46PathOpenableNilAndZeroCost 验证 nil 网格与 0 代价与 FindPath 等价。
func TestF46PathOpenableNilAndZeroCost(t *testing.T) {
	grid := f46PathFlatGrid().grid()
	door := func(x, z int) bool { return x == 3 && z == 1 }
	from := PathNode{X: 0, Y: 64, Z: 1}
	goal := PathNode{X: 6, Y: 64, Z: 1}
	base := FindPath(grid, from, goal, DefaultPathLimits())
	if base == nil {
		t.Fatal("基线路径不应为 nil")
	}
	if got := FindPathWithOpenables(grid, nil, from, goal, DefaultPathLimits()); len(got) != len(base) {
		t.Fatalf("nil 开门网格路径长度 = %d, want %d", len(got), len(base))
	}
	limits := DefaultPathLimits()
	limits.OpenableCost = 0
	got := FindPathWithOpenables(grid, door, from, goal, limits)
	through := false
	for _, node := range got {
		if node.X == 3 && node.Z == 1 {
			through = true
		}
	}
	if !through {
		t.Fatalf("代价 0 时不应绕行：%v", got)
	}
}
