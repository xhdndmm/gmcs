//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// TestDragonNodesMatchVanillaLayout 验证 24 节点路径图的外圈 60（12 个）、
// 中圈 40（8 个）、内圈 20（4 个）坐标与高度偏移（+5/+15/+5，最低 73），
// 以及反编译的节点邻接表。
func TestDragonNodesMatchVanillaLayout(t *testing.T) {
	nodes := dragonNodesFor(nil)
	// 节点 0 / 3 / 6 / 9 是外圈四个基准方向（Java float 三角函数 floor 结果）。
	wantOuter := map[int][2]int{
		0: {60, 0}, 3: {0, 60}, 6: {-60, 0}, 9: {0, -60},
	}
	for idx, want := range wantOuter {
		if nodes[idx].X != want[0] || nodes[idx].Z != want[1] {
			t.Fatalf("外圈节点 %d = (%d,%d), want (%d,%d)", idx, nodes[idx].X, nodes[idx].Z, want[0], want[1])
		}
		if nodes[idx].Y != 73 {
			t.Fatalf("外圈节点 %d Y = %d, want 73（max(73, 64+5)）", idx, nodes[idx].Y)
		}
	}
	// 中圈节点 12（-40,0）、14（0,-40）、16（40,0）、18（0,40），Y=64+15=79。
	wantMiddle := map[int][2]int{
		12: {40, 0}, 14: {0, 40}, 16: {-40, 0}, 18: {0, -40},
	}
	for idx, want := range wantMiddle {
		if nodes[idx].X != want[0] || nodes[idx].Z != want[1] {
			t.Fatalf("中圈节点 %d = (%d,%d), want (%d,%d)", idx, nodes[idx].X, nodes[idx].Z, want[0], want[1])
		}
		if nodes[idx].Y != 79 {
			t.Fatalf("中圈节点 %d Y = %d, want 79（max(73, 64+15)）", idx, nodes[idx].Y)
		}
	}
	// 内圈节点 20（-20,0）、21（0,-20）、22（20,0）、23（0,20），Y=73。
	wantInner := map[int][2]int{
		20: {20, 0}, 21: {0, 20}, 22: {-20, 0}, 23: {0, -20},
	}
	for idx, want := range wantInner {
		if nodes[idx].X != want[0] || nodes[idx].Z != want[1] {
			t.Fatalf("内圈节点 %d = (%d,%d), want (%d,%d)", idx, nodes[idx].X, nodes[idx].Z, want[0], want[1])
		}
		if nodes[idx].Y != 73 {
			t.Fatalf("内圈节点 %d Y = %d, want 73", idx, nodes[idx].Y)
		}
	}
	// 邻接表抽样与原版位掩码一致，且所有位都在 24 节点内。
	if dragonNodeAdjacency[0] != 6146 || dragonNodeAdjacency[11] != 525313 ||
		dragonNodeAdjacency[20] != 15216640 || dragonNodeAdjacency[23] != 8257536 {
		t.Fatal("节点邻接位掩码与原版不一致")
	}
	for i, adj := range dragonNodeAdjacency {
		if adj>>24 != 0 {
			t.Fatalf("节点 %d 邻接位越界: %d", i, adj)
		}
	}
}

// TestDragonNodeTargetSelectionAndPath 验证原版 holding pattern 目标节点
// 选择（有水晶外圈顺时针/逆时针、无水晶中圈环绕）与 A* 路径连通性。
func TestDragonNodeTargetSelectionAndPath(t *testing.T) {
	if got := dragonHoldingTargetNode(1, true, false); got != 2 {
		t.Fatalf("有水晶顺时针目标 = %d, want 2", got)
	}
	if got := dragonHoldingTargetNode(0, false, false); got != 11 {
		t.Fatalf("有水晶逆时针目标 = %d, want 11", got)
	}
	if got := dragonHoldingTargetNode(19, true, true); got != 12 {
		t.Fatalf("无水晶中圈目标（19 前一节点） = %d, want 12", got)
	}
	if got := dragonHoldingTargetNode(12, false, true); got != 19 {
		t.Fatalf("无水晶中圈目标（12 后一节点） = %d, want 19", got)
	}

	var d dragonEntity
	d.Nodes = dragonNodesFor(nil)
	d.NodesReady = true
	path := d.dragonFindPath(0, 3, 0)
	if len(path) < 2 || path[0] != 0 || path[len(path)-1] != 3 {
		t.Fatalf("节点 0→3 路径 = %v", path)
	}
	for i := 1; i < len(path); i++ {
		prev, cur := path[i-1], path[i]
		if dragonNodeAdjacency[prev]&(1<<uint(cur)) == 0 {
			t.Fatalf("路径 %v 含不相邻跳转 %d→%d", path, prev, cur)
		}
	}
	if got := d.dragonFindPath(12, 19, 12); len(got) < 2 || got[0] != 12 || got[len(got)-1] != 19 {
		t.Fatalf("无水晶中圈 12→19 路径 = %v", got)
	}
	// 最近节点：站在原点的龙在无水晶时只能选 12..23。
	if got := d.dragonFindClosestNode(0, 78, 0, 12); got < 12 || got >= 24 {
		t.Fatalf("无水晶最近节点 = %d, want 12..23", got)
	}
	if got := d.dragonFindClosestNode(60, 73, 0, 0); got != 0 {
		t.Fatalf("外圈节点位置最近节点 = %d, want 0", got)
	}
}

// TestDragonOrbitFollowsNodeGraph 验证正式盘旋沿 24 节点图推进并保持在
// 节点高度范围附近，而不是旧的固定半径 40 正弦圆环。
func TestDragonOrbitFollowsNodeGraph(t *testing.T) {
	instance := &Server{}
	dragon := &dragonEntity{
		Dim: world.DimensionEnd, Health: dragonMaxHealth,
		X: 60, Y: 73, Z: 0,
		Brain: dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true},
	}
	start := [3]float64{dragon.X, dragon.Y, dragon.Z}
	for i := 0; i < 120; i++ {
		instance.advanceDragonOrbitLocked(dragon)
	}
	if dragon.X == start[0] && dragon.Y == start[1] && dragon.Z == start[2] {
		t.Fatal("龙未沿节点路径移动")
	}
	if dragon.Brain.Waypoint < 0 || dragon.Brain.Waypoint >= dragonNodeCount {
		t.Fatalf("Waypoint 越界: %d", dragon.Brain.Waypoint)
	}
	if dragon.Y < 73-0.01 {
		t.Fatalf("龙高度低于节点最低高度: %v", dragon.Y)
	}
}
