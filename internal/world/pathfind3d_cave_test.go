//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func TestFindPath3DGroundModeDropJumpCostAndCornerBlock(t *testing.T) {
	// 1. GroundMode 支持 3 格下跳（MaxFall=3）和 2 格跳跃提升（MaxStepUp=2）
	passable := map[PathNode]bool{
		{0, 10, 0}: true,
		{1, 7, 0}:  true, // 一次下跳 3 格
		{2, 9, 0}:  true, // 一次上跳 2 格
		{3, 9, 0}:  true,
	}
	limits := DefaultPath3DLimits()
	limits.GroundMode = true
	limits.MaxStepUp = 2
	limits.MaxFall = 3
	path := FindPath3D(func(x, y, z int) bool { return passable[PathNode{x, y, z}] },
		PathNode{0, 10, 0}, PathNode{3, 9, 0}, limits)
	if len(path) == 0 {
		t.Fatal("GroundMode 应支持 3 格下跳与 2 格上跳")
	}

	// 2. JumpCost 让生物在“爬坡 1 格”与“平路绕行 1 格”间优先平路
	// 路径 A (爬坡): (0,5,0) -> (1,6,0) -> (2,5,0)
	// 路径 B (平路): (0,5,0) -> (0,5,1) -> (1,5,1) -> (2,5,1) -> (2,5,0)
	// 使用大 JumpCost=5 验证代价生效，路线应绕平路不经过 (1,6,0)。
	gridJump := map[PathNode]bool{
		{0, 5, 0}: true, {1, 6, 0}: true, {2, 5, 0}: true,
		{0, 5, 1}: true, {1, 5, 1}: true, {2, 5, 1}: true,
		{3, 5, 0}: true,
	}
	cost := &Path3DCost{JumpCost: 5.0}
	limitsFlat := DefaultPath3DLimits()
	limitsFlat.GroundMode = true
	pathFlat := FindPath3DWithCosts(func(x, y, z int) bool { return gridJump[PathNode{x, y, z}] },
		cost, PathNode{0, 5, 0}, PathNode{3, 5, 0}, limitsFlat)
	if len(pathFlat) == 0 {
		t.Fatal("期望找到平路绕行路径")
	}
	for _, n := range pathFlat {
		if n == (PathNode{1, 6, 0}) {
			t.Fatalf("JumpCost=5 时不应选择爬坡节点 (1,6,0)，path=%v", pathFlat)
		}
	}
}

func TestFindPath3DFlyingPreventsDiagonalCornerCutting(t *testing.T) {
	// (0,5,0) -> (2,5,2)，中间在 (1,5,0) 和 (0,5,1) 放两根柱子堵死对角缝隙，
	// 飞行生物不能直接从 (0,5,0) 对角穿到 (1,5,1)，必须绕高或绕侧。
	blocked := map[PathNode]bool{
		{1, 5, 0}: true,
		{0, 5, 1}: true,
	}
	grid := func(x, y, z int) bool {
		if x < -2 || x > 4 || y < 4 || y > 7 || z < -2 || z > 4 {
			return false
		}
		return !blocked[PathNode{x, y, z}]
	}
	limits := DefaultPath3DLimits()
	path := FindPath3D(grid, PathNode{0, 5, 0}, PathNode{2, 5, 2}, limits)
	if len(path) == 0 {
		t.Fatal("期望飞行生物绕行通过障碍")
	}
	prev := PathNode{0, 5, 0}
	for _, cur := range path {
		if prev == (PathNode{0, 5, 0}) && cur == (PathNode{1, 5, 1}) {
			t.Fatalf("飞行寻路不应从对角墙缝穿过：%v -> %v", prev, cur)
		}
		prev = cur
	}
}
