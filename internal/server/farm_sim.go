//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"slices"

	"gmcs/internal/world"
)

// farmSimBox 是一个维度内“玩家模拟范围”的包围盒（区块坐标，含端点）。
// 多个玩家的方框在重建时合并，避免每个 section / 每个抽样点都遍历全部玩家。
type farmSimBox struct {
	dim                        world.Dimension
	minCX, minCZ, maxCX, maxCZ int
}

// farmSimRefreshTicks 是模拟范围包围盒的重建间隔。玩家跨区块的频率远高于
// 此值；缓存 10 tick（0.5 s）只会让最外圈约 2–3 个方块的随机刻稍晚/稍早
// 发生，不影响随机刻的概率与总量。精确的抽样点判定仍使用实时玩家坐标。
const (
	farmSimRefreshTicks    = 10
	maxFarmSimRadiusChunks = 32
)

// farmSimBoxes 返回玩家模拟范围的合并包围盒。结果缓存在 Server 上，
// 最多每 farmSimRefreshTicks 重建一次（tick 单线程调用，无需加锁）。
func (s *Server) farmSimBoxes(players []*session, limit float64) []farmSimBox {
	if s == nil {
		return nil
	}
	if s == nil {
		return nil
	}
	tick := s.gameTicks.Load()
	if s.farmBoxesValid && tick-s.farmBoxesTick < farmSimRefreshTicks {
		return s.farmBoxes
	}
	s.farmBoxesValid = true
	s.farmBoxesTick = tick
	boxes := s.farmBoxesScratch[:0]
	if len(players) == 0 {
		// 无玩家时保持旧的“全部推进”确定性路径。
		s.farmBoxes = nil
		s.farmBoxesScratch = boxes
		return nil
	}
	radiusChunks := 1
	if isFiniteFloat64(limit) && limit > 0 {
		raw := math.Ceil((limit + 12) / 16)
		if raw > float64(maxFarmSimRadiusChunks) {
			radiusChunks = maxFarmSimRadiusChunks
		} else if raw > 1 {
			radiusChunks = int(raw)
		}
	}
	for _, player := range players {
		if player == nil || !player.isJoined() {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(pz) {
			continue
		}
		cx := int(math.Floor(px)) >> 4
		cz := int(math.Floor(pz)) >> 4
		boxes = append(boxes, farmSimBox{
			dim:   player.dimensionID(),
			minCX: cx - radiusChunks, maxCX: cx + radiusChunks,
			minCZ: cz - radiusChunks, maxCZ: cz + radiusChunks,
		})
	}
	boxes = mergeFarmSimBoxes(boxes)
	// 双缓冲交换：旧 s.farmBoxes 回收为下次重建的 scratch，避免每 10 tick 重新分配底层数组。
	prev := s.farmBoxes
	s.farmBoxes = boxes
	s.farmBoxesScratch = prev[:0]
	return boxes
}

func farmSimBoxLess(a, b farmSimBox) bool {
	if a.dim != b.dim {
		return a.dim < b.dim
	}
	if a.minCX != b.minCX {
		return a.minCX < b.minCX
	}
	return a.minCZ < b.minCZ
}

func r1907FarmSimBoxCmp(a, b farmSimBox) int {
	if a.dim != b.dim {
		if a.dim < b.dim {
			return -1
		}
		return 1
	}
	if a.minCX != b.minCX {
		if a.minCX < b.minCX {
			return -1
		}
		return 1
	}
	if a.minCZ != b.minCZ {
		if a.minCZ < b.minCZ {
			return -1
		}
		return 1
	}
	return 0
}

// mergeFarmSimBoxes 把同维度相交（或相邻）的包围盒合并，减少每 section 的
// 包含判断次数。玩家聚在一起时通常只会得到 1 个盒子。
func mergeFarmSimBoxes(boxes []farmSimBox) []farmSimBox {
	if len(boxes) <= 1 {
		return boxes
	}
	if len(boxes) <= 16 {
		for i := 1; i < len(boxes); i++ {
			cur := boxes[i]
			j := i - 1
			for j >= 0 && farmSimBoxLess(cur, boxes[j]) {
				boxes[j+1] = boxes[j]
				j--
			}
			boxes[j+1] = cur
		}
	} else {
		slices.SortFunc(boxes, r1907FarmSimBoxCmp)
	}
	merged := boxes[:1]
	for _, box := range boxes[1:] {
		last := &merged[len(merged)-1]
		if last.dim == box.dim && box.minCX <= last.maxCX+1 &&
			box.minCZ <= last.maxCZ+1 && box.maxCZ >= last.minCZ-1 {
			last.minCX = min(last.minCX, box.minCX)
			last.minCZ = min(last.minCZ, box.minCZ)
			last.maxCX = max(last.maxCX, box.maxCX)
			last.maxCZ = max(last.maxCZ, box.maxCZ)
			continue
		}
		merged = append(merged, box)
	}
	return merged
}

// farmSimBoxContains 报告区块列 (cx, cz) 是否落在任一包围盒内。
func farmSimBoxContains(boxes []farmSimBox, dim world.Dimension, cx, cz int) bool {
	if boxes == nil {
		// 无玩家：保持旧的确定性路径（全部推进）。
		return true
	}
	if len(boxes) == 0 {
		return false
	}
	for _, box := range boxes {
		if box.dim != dim {
			continue
		}
		if cx >= box.minCX && cx <= box.maxCX && cz >= box.minCZ && cz <= box.maxCZ {
			return true
		}
	}
	return false
}
