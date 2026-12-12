//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import (
	"testing"
)

// f32PathJumpCostAboveWalk 是跳跃代价测试使用的容差。
const f32PathJumpCostAboveWalk = 1e-9

// TestF32PathJumpCostExceedsWalkCost 验证上跳一步的代价明显高于平地一步。
// 原版 WalkNodeEvaluator 的代价函数只用节点间距离；gmcs 额外加上
// pathJumpCost 来近似“跳上一格约 10 tick、水平走一格约 5 tick”的时间差，
// 这是近似而不是原版代价函数，因此这里只断言单调关系。
func TestF32PathJumpCostExceedsWalkCost(t *testing.T) {
	flat := pathStepCost(0, false)
	up := pathStepCost(1, false)
	down := pathStepCost(-1, false)
	if up < flat+pathJumpCost-f32PathJumpCostAboveWalk {
		t.Fatalf("上跳代价 %v, want ≥ 平地 %v + pathJumpCost %v", up, flat, pathJumpCost)
	}
	if up <= down {
		t.Fatalf("上跳代价 %v 应高于下落代价 %v", up, down)
	}
	// 对角移动仍按 √2 计价，上跳在对角代价上再加同样的额外代价。
	if diagonalUp := pathStepCost(1, true); diagonalUp < pathStepCost(0, true)+pathJumpCost-f32PathJumpCostAboveWalk {
		t.Fatalf("对角上跳代价 %v 未包含跳跃代价", diagonalUp)
	}
}

// TestF32PathJumpStillPreferredOverDetour 验证加价后 A* 仍愿意逐级上跳：
// 每格高 1 的阶梯只有连续起跳一条路，加价不能让搜索放弃这条唯一的路径。
func TestF32PathJumpStillPreferredOverDetour(t *testing.T) {
	grid := func(x, z int) (int, bool) { return 64 + x, true }
	from := PathNode{X: 0, Y: 64, Z: 0}
	goal := PathNode{X: 3, Y: 67, Z: 0}
	path := FindPath(grid, from, goal, DefaultPathLimits())
	if len(path) != 2 {
		t.Fatalf("阶梯路径长度 = %d (%v), want 2（0→1→2→3，与目标相邻即停）", len(path), path)
	}
	for i, node := range path {
		if node.Y != 65+i {
			t.Fatalf("路径节点 %d Y = %d, want %d", i, node.Y, 65+i)
		}
	}
}

// TestF32PathSurfaceSwimPathGrid 验证水陆通用网格：水面列以水面为准可通行
// （两栖生物贴水面移动；原版 Turtle/Frog 使用 AmphibiousPathNavigation），
// 岩浆列与无固体支撑的列仍然不可通行。
func TestF32PathSurfaceSwimPathGrid(t *testing.T) {
	w := newTestWorld(t)
	grid := SurfaceSwimPathGrid(w)
	feet, ok := grid(0, 0)
	if !ok {
		t.Fatal("平地列应可通行")
	}
	if feet <= WorldMinY {
		t.Fatalf("脚部 Y = %d 不合理", feet)
	}
	// 挖一个 2 格深的水池：水面与地面同高，脚部应落在水面而不湖底。
	if !w.SetBlock(4, feet-1, 4, WaterBlock) || !w.SetBlock(4, feet-2, 4, WaterBlock) {
		t.Fatal("设置水方块失败")
	}
	waterFeet, ok := grid(4, 4)
	if !ok {
		t.Fatal("水面列应可通行")
	}
	if waterFeet != feet {
		t.Fatalf("水面列脚部 = %d, want %d（水面之上一格）", waterFeet, feet)
	}
	if waterFeet == feet-2 {
		t.Fatalf("水面列脚部 = %d，不应落在湖底（%d）", waterFeet, feet-2)
	}
	// 地表网格（不含水）仍然拒绝同一列：两栖网格才是放宽的那个。
	if _, ok := SurfacePathGrid(w)(4, 4); ok {
		t.Fatal("SurfacePathGrid 不应把水面列视为可行走")
	}
	// 岩浆不参与涉水。
	if !w.SetBlock(5, feet-1, 5, LavaBlock) {
		t.Fatal("设置岩浆失败")
	}
	if _, ok := grid(5, 5); ok {
		t.Fatal("岩浆列不应可通行")
	}
}

// TestF32PathSurfaceSwimPathGridCrossesPond 验证两栖网格让 A* 越过水面：
// 用一圈水把一个陆地小岛围住，地表网格找不到路径，两栖网格可以涉水过去。
func TestF32PathSurfaceSwimPathGridCrossesPond(t *testing.T) {
	w := newTestWorld(t)
	feet, ok := SurfacePathGrid(w)(0, 0)
	if !ok {
		t.Fatal("平地列应可行走")
	}
	// 环绕 (4,0) 的 8 个列全部换成水：岛上仍是陆地，但四周不可步行。
	for dx := 3; dx <= 5; dx++ {
		for dz := -1; dz <= 1; dz++ {
			if dx == 4 && dz == 0 {
				continue
			}
			if !w.SetBlock(dx, feet-1, dz, WaterBlock) {
				t.Fatal("设置水方块失败")
			}
		}
	}
	from := PathNode{X: 0, Y: feet, Z: 0}
	goal := PathNode{X: 4, Y: feet, Z: 0}
	if path := FindPath(SurfacePathGrid(w), from, goal, DefaultPathLimits()); path != nil {
		t.Fatalf("地表网格不应越过水面：%v", path)
	}
	path := FindPath(SurfaceSwimPathGrid(w), from, goal, DefaultPathLimits())
	if path == nil {
		t.Fatal("两栖网格应能找到涉水路径")
	}
	crossed := false
	for _, node := range path {
		if node.X >= 3 && node.X <= 5 && node.Z >= -1 && node.Z <= 1 && !(node.X == 4 && node.Z == 0) {
			crossed = true
			if node.Y != feet {
				t.Fatalf("水面节点 %v 的脚部 = %d, want %d（水面）", node, node.Y, feet)
			}
		}
	}
	if !crossed {
		t.Fatalf("路径未经过水面列：%v", path)
	}
}
