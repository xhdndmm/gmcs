//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"maps"
	"slices"
	"sync"

	"gmcs/internal/registry"
)

type treeVineFace struct {
	pos featurePosition
	dir multifaceDirection
}

type treePlacementScratch struct {
	occupied map[featurePosition]bool
	pending  [7][]featurePosition
	faces    []treeVineFace
}

var treePlacementPool = sync.Pool{
	New: func() any {
		return &treePlacementScratch{
			occupied: make(map[featurePosition]bool, 128),
		}
	},
}

func acquireTreePlacementScratch() *treePlacementScratch {
	return treePlacementPool.Get().(*treePlacementScratch)
}

func releaseTreePlacementScratch(s *treePlacementScratch) {
	if len(s.occupied) <= 4096 {
		clear(s.occupied)
	} else {
		s.occupied = make(map[featurePosition]bool, 128)
	}
	for i := range s.pending {
		if cap(s.pending[i]) <= 2048 {
			s.pending[i] = s.pending[i][:0]
		} else {
			s.pending[i] = nil
		}
	}
	if cap(s.faces) <= 2048 {
		s.faces = s.faces[:0]
	} else {
		s.faces = nil
	}
	treePlacementPool.Put(s)
}

var (
	leafDistanceStrings = [8]string{"0", "1", "2", "3", "4", "5", "6", "7"}
	leafDistanceMu      sync.RWMutex
	leafDistanceCache   = make(map[uint32]SurfaceBlock, 128)
)

// finishTreePlacement 对应 TreeFeature.updateLeaves 和后续边缘更新。传播限于本次放置的
// 包围盒，装饰器写入的位置先标记为已处理。既有原木和树叶可参与传播。
func finishTreePlacement(chunk *GeneratedChunk, world *featureWorld, logs, leaves, decorations []featurePosition) {
	if len(logs) == 0 && len(leaves) == 0 {
		return
	}
	var first featurePosition
	if len(logs) > 0 {
		first = logs[0]
	} else {
		first = leaves[0]
	}
	lo, hi := first, first
	groups := [3][]featurePosition{logs, leaves, decorations}
	for _, positions := range groups {
		for _, pos := range positions {
			lo = featurePosition{minInt(lo.x, pos.x), minInt(lo.y, pos.y), minInt(lo.z, pos.z)}
			hi = featurePosition{maxInt(hi.x, pos.x), maxInt(hi.y, pos.y), maxInt(hi.z, pos.z)}
		}
	}
	scratch := acquireTreePlacementScratch()
	defer releaseTreePlacementScratch(scratch)

	// 原版 voxel shape 包含原木、装饰器和传播触达的方块。
	occupied := scratch.occupied
	for _, pos := range decorations {
		occupied[pos] = true
	}
	pending := &scratch.pending
	pending[0] = append(pending[0], logs...)
	for distance := 0; distance < len(pending); {
		if len(pending[distance]) == 0 {
			distance++
			continue
		}
		queue := pending[distance]
		pos := queue[len(queue)-1]
		pending[distance] = queue[:len(queue)-1]
		if distance != 0 {
			if occupied[pos] {
				continue
			}
			setLeafDistance(chunk, world, pos, distance)
		}
		occupied[pos] = true
		nextDistance := distance
		for _, dir := range multifaceDirections {
			near := featurePosition{pos.x + dir.dx, pos.y + dir.dy, pos.z + dir.dz}
			if near.x < lo.x || near.x > hi.x || near.y < lo.y || near.y > hi.y || near.z < lo.z || near.z > hi.z || occupied[near] {
				continue
			}
			block := treeViewBlockAt(chunk, world, near.x, near.y, near.z)
			if !isLeafBlock(block.Name) && !registry.BlockNameInTag("minecraft:logs", block.Name) {
				continue
			}
			d := minInt(leafBlockDistance(block), nextDistance+1)
			if d >= len(pending) {
				continue
			}
			pending[d] = append(pending[d], near)
			nextDistance = minInt(nextDistance, d)
		}
		distance = nextDistance
	}
	updateTreeVineEdges(chunk, world, occupied, &scratch.faces)
}

func treeVineFaceOrder(f treeVineFace) [4]int {
	x, y, z := f.pos.x, f.pos.y, f.pos.z
	switch f.dir.axis {
	case 2:
		return [4]int{0, x, y, z + maxInt(0, f.dir.dz)}
	case 0:
		return [4]int{2, y, z, x + maxInt(0, f.dir.dx)}
	default:
		return [4]int{1, z, x, y + maxInt(0, f.dir.dy)}
	}
}

// TreeFeature 最后对 voxel shape 的边缘调用 StructureTemplate.updateShapeAtEdge。
// VineBlock 在非下方的邻居更新中重新校验连接，包括从上面的藤蔓继承侧面。
func updateTreeVineEdges(chunk *GeneratedChunk, world *featureWorld, occupied map[featurePosition]bool, facesBuf *[]treeVineFace) {
	faces := (*facesBuf)[:0]
	for pos := range occupied {
		insideVine := treeViewBlockAt(chunk, world, pos.x, pos.y, pos.z).Name == "minecraft:vine"
		for _, dir := range multifaceDirections {
			near := featurePosition{pos.x + dir.dx, pos.y + dir.dy, pos.z + dir.dz}
			if occupied[near] {
				continue
			}
			if insideVine || treeViewBlockAt(chunk, world, near.x, near.y, near.z).Name == "minecraft:vine" {
				faces = append(faces, treeVineFace{pos, dir})
			}
		}
	}
	*facesBuf = faces
	if len(faces) == 0 {
		return
	}
	// DiscreteVoxelShape.forAllFaces 遍历 Z、Y、X 三组切面。相邻藤蔓
	// 可依赖上一格的状态，因此保留原版面遍历顺序。
	slices.SortFunc(faces, func(fi, fj treeVineFace) int {
		a, b := treeVineFaceOrder(fi), treeVineFaceOrder(fj)
		for k := range a {
			if a[k] < b[k] {
				return -1
			}
			if a[k] > b[k] {
				return 1
			}
		}
		return 0
	})
	for _, f := range faces {
		x, y, z := f.pos.x, f.pos.y, f.pos.z
		if f.dir.name != "down" {
			updateTreeVine(chunk, world, x, y, z)
		}
		if f.dir.name != "up" {
			updateTreeVine(chunk, world, x+f.dir.dx, y+f.dir.dy, z+f.dir.dz)
		}
	}
}

func updateTreeVine(chunk *GeneratedChunk, world *featureWorld, x, y, z int) {
	vine := treeViewBlockAt(chunk, world, x, y, z)
	if vine.Name != "minecraft:vine" {
		return
	}
	above := treeViewBlockAt(chunk, world, x, y+1, z)
	var properties map[string]string
	faces := 0
	for _, dir := range multifaceDirections[1:] {
		if vine.Properties[dir.name] != "true" {
			continue
		}
		support := treeViewBlockAt(chunk, world, x+dir.dx, y+dir.dy, z+dir.dz)
		if vineSupport(support, dir) || dir.dy == 0 && above.Name == vine.Name && above.Properties[dir.name] == "true" {
			faces++
			continue
		}
		if properties == nil {
			properties = maps.Clone(vine.Properties)
		}
		properties[dir.name] = "false"
	}
	if faces == 0 {
		setTreeBlock(chunk, world, x, y, z, SurfaceBlock{Name: "minecraft:air"})
		return
	}
	if properties != nil {
		vine.Properties = properties
		setTreeBlock(chunk, world, x, y, z, vine)
	}
}

// leafBlockDistance 返回原版 LeavesBlock 距离语义：日志为 0，带 distance
// 属性的方块取该属性，其余方块（含没有该属性的树叶）回退为 7。
func leafBlockDistance(block SurfaceBlock) int {
	if registry.BlockNameInTag("minecraft:logs", block.Name) {
		return 0
	}
	if raw, ok := block.Properties["distance"]; ok {
		if len(raw) == 1 && raw[0] >= '1' && raw[0] <= '7' {
			return int(raw[0] - '0')
		}
	}
	return 7
}

// setLeafDistance 写入树叶的 minecraft:distance 属性；缓存 (origBlockID, distance) → 不可变
// SurfaceBlock，消除逐叶复制 map[string]string 的堆分配。
func setLeafDistance(chunk *GeneratedChunk, world *featureWorld, pos featurePosition, distance int) {
	if distance < 1 || distance > 7 {
		return
	}
	block := treeViewBlockAt(chunk, world, pos.x, pos.y, pos.z)
	if !isLeafBlock(block.Name) {
		return
	}
	raw := leafDistanceStrings[distance]
	if existing, ok := block.Properties["distance"]; ok && existing == raw {
		return
	}
	origID := internBlock(block)
	key := (uint32(origID) << 3) | uint32(distance)
	leafDistanceMu.RLock()
	cached, ok := leafDistanceCache[key]
	leafDistanceMu.RUnlock()
	if !ok {
		properties := make(map[string]string, len(block.Properties)+1)
		for k, v := range block.Properties {
			properties[k] = v
		}
		properties["distance"] = raw
		cached = block
		cached.Properties = properties
		leafDistanceMu.Lock()
		leafDistanceCache[key] = cached
		leafDistanceMu.Unlock()
	}
	setTreeBlock(chunk, world, pos.x, pos.y, pos.z, cached)
}
