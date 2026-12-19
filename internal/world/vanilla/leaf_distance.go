//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"strconv"
)

// leafDistanceNeighbors 是原版 TreeFeature.updateLeavesDistance BFS 使用的
// 6 个方向（Direction.values()）。
var leafDistanceNeighbors = [6][3]int{
	{0, 1, 0},
	{0, -1, 0},
	{0, 0, -1},
	{0, 0, 1},
	{-1, 0, 0},
	{1, 0, 0},
}

// leafDistanceEntry 是 BFS 队列中的方块：日志距离为 0，树叶为其 distance。
type leafDistanceEntry struct {
	pos      featurePosition
	distance int
}

// updateLeavesDistance 复刻原版 TreeFeature 在树冠放置完成后执行的
// updateLeavesDistance（1.21.11 `ezj` 的私有方法）：从树干日志（距离 0）
// 出发做 6 邻域 BFS，树叶距离 = min(自身已有 distance, 邻居距离+1)，
// 上限 7；日志只作为通路，不写入 distance 属性。
//
// 原版还会把本棵树之外已有 distance 的树叶接入 BFS（neighbor 的
// `eei.r(state)` 非空时取 min），这里同样读取已有属性，因此相邻树冠
// 之间也能得到较小的正确距离。
func (r *Router) updateLeavesDistance(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, x, y, z, height int, leaves []featurePosition) {
	if len(leaves) == 0 {
		return
	}
	logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
	if len(logs) == 0 {
		return
	}
	best := make(map[[3]int]int, len(leaves)+len(logs))
	queue := make([]leafDistanceEntry, 0, len(leaves)+len(logs))
	push := func(pos featurePosition, distance int, isLog bool) {
		key := [3]int{pos.x, pos.y, pos.z}
		if old, ok := best[key]; ok && old <= distance {
			return
		}
		best[key] = distance
		queue = append(queue, leafDistanceEntry{pos: pos, distance: distance})
		if !isLog && distance < 7 {
			setLeafDistance(chunk, world, pos, distance)
		}
	}
	for _, log := range logs {
		push(log, 0, true)
	}
	for head := 0; head < len(queue); head++ {
		entry := queue[head]
		if current, ok := best[[3]int{entry.pos.x, entry.pos.y, entry.pos.z}]; !ok || current != entry.distance {
			continue
		}
		for _, direction := range leafDistanceNeighbors {
			next := featurePosition{
				x: entry.pos.x + direction[0],
				y: entry.pos.y + direction[1],
				z: entry.pos.z + direction[2],
			}
			block := treeViewBlockAt(chunk, world, next.x, next.y, next.z)
			switch {
			case isLogSurfaceName(block.Name):
				push(next, 0, true)
			case isLeafBlock(block.Name):
				distance := entry.distance + 1
				if existing := leafBlockDistance(block); existing < distance {
					distance = existing
				}
				if distance > 7 {
					continue
				}
				push(next, distance, false)
			}
		}
	}
}

// leafBlockDistance 返回原版 LeavesBlock 距离语义：日志为 0，带 distance
// 属性的方块取该属性，其余方块（含没有该属性的树叶）回退为 7。
func leafBlockDistance(block SurfaceBlock) int {
	if isLogSurfaceName(block.Name) {
		return 0
	}
	if raw, ok := block.Properties["distance"]; ok {
		if distance, err := strconv.Atoi(raw); err == nil && distance >= 1 && distance <= 7 {
			return distance
		}
	}
	return 7
}

// setLeafDistance 写入树叶的 minecraft:distance 属性；属性表按方块复制，
// 避免多个树叶共享 configuration.leaves 的 map。
func setLeafDistance(chunk *GeneratedChunk, world *featureWorld, pos featurePosition, distance int) {
	if distance < 1 || distance > 7 {
		return
	}
	block := treeViewBlockAt(chunk, world, pos.x, pos.y, pos.z)
	if !isLeafBlock(block.Name) {
		return
	}
	raw := strconv.Itoa(distance)
	if existing, ok := block.Properties["distance"]; ok && existing == raw {
		return
	}
	properties := make(map[string]string, len(block.Properties)+1)
	for key, value := range block.Properties {
		properties[key] = value
	}
	properties["distance"] = raw
	block.Properties = properties
	setTreeBlock(chunk, world, pos.x, pos.y, pos.z, block)
}
