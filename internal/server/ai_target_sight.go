//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// aiTargetSightSegmentClear 用 3D DDA 体素步进检查线段是否被有碰撞形状的
// 方块挡住。起点体素不参与判定（生物可能站在台阶/半砖上，眼睛所在整格与
// 自身碰撞盒重叠）；终点体素参与判定，与原版 clip 命中终点所在方块一致
// （玩家眼睛正常处于空气中，实际不会因此误判）。
const aiTargetSightMaxSteps = 512

func aiTargetSightSegmentClear(w *world.World, fromX, fromY, fromZ, toX, toY, toZ float64) bool {
	if w == nil {
		return true
	}
	if !isFiniteFloat64(fromX) || !isFiniteFloat64(fromY) || !isFiniteFloat64(fromZ) ||
		!isFiniteFloat64(toX) || !isFiniteFloat64(toY) || !isFiniteFloat64(toZ) {
		return false
	}
	x, y, z := int(math.Floor(fromX)), int(math.Floor(fromY)), int(math.Floor(fromZ))
	endX, endY, endZ := int(math.Floor(toX)), int(math.Floor(toY)), int(math.Floor(toZ))
	if x == endX && y == endY && z == endZ &&
		toX != float64(endX) && toY != float64(endY) && toZ != float64(endZ) {
		return true
	}
	dirX, tMaxX, tDeltaX := aiTargetSightAxis(toX-fromX, fromX, x)
	dirY, tMaxY, tDeltaY := aiTargetSightAxis(toY-fromY, fromY, y)
	dirZ, tMaxZ, tDeltaZ := aiTargetSightAxis(toZ-fromZ, fromZ, z)
	yOK := y >= world.WorldMinY && y < world.WorldMinY+world.WorldHeight
	for steps := 0; steps < aiTargetSightMaxSteps; steps++ {
		// 选出下一个跨越的体素轴（t 最小者）；三者都超过 1 说明线段已经走完。
		axis, next := 0, tMaxX
		if tMaxY < next {
			axis, next = 1, tMaxY
		}
		if tMaxZ < next {
			axis, next = 2, tMaxZ
		}
		if next > 1 || math.IsNaN(next) {
			return true
		}
		switch axis {
		case 0:
			x += dirX
			tMaxX += tDeltaX
		case 1:
			y += dirY
			tMaxY += tDeltaY
			yOK = y >= world.WorldMinY && y < world.WorldMinY+world.WorldHeight
		default:
			z += dirZ
			tMaxZ += tDeltaZ
		}
		if yOK && registry.BlockStateCollides(w.BlockAtNoLoad(x, y, z)) {
			return false
		}
		if x == endX && y == endY && z == endZ {
			// 已经进入终点体素：线段剩余部分都在这一格内。
			return true
		}
	}
	return false
}

// aiTargetSightAxis 返回单个体素轴上的步进参数：方向、进入下一个体素的
// 参数 t 与每跨越一格体素的 t 增量。delta 为 0 时该轴 tMax 取 +Inf，
// 配合上面的严格小于比较，永远不会被选中。
func aiTargetSightAxis(delta, origin float64, cell int) (dir int, tMax, tDelta float64) {
	if !isFiniteFloat64(delta) || !isFiniteFloat64(origin) {
		return 0, math.Inf(1), math.Inf(1)
	}
	switch {
	case delta > 0:
		tMax = (float64(cell) + 1 - origin) / delta
		tDelta = 1 / delta
	case delta < 0:
		tMax = (origin - float64(cell)) / -delta
		tDelta = -1 / delta
	default:
		return 0, math.Inf(1), math.Inf(1)
	}
	if !isFiniteFloat64(tMax) || !isFiniteFloat64(tDelta) || tDelta <= 0 {
		return 0, math.Inf(1), math.Inf(1)
	}
	if delta > 0 {
		return 1, tMax, tDelta
	}
	return -1, tMax, tDelta
}
