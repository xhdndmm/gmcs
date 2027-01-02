//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"maps"
	"slices"
	"sync"
	"sync/atomic"

	"gmcs/internal/registry"
)

type treeVineFace struct {
	pos   featurePosition
	dir   multifaceDirection
	order [4]int
}

type treePlacementScratch struct {
	occBits  []uint64
	occList  []featurePosition
	occupied map[featurePosition]bool
	pending  [7][]featurePosition
	faces    []treeVineFace
}

var treePlacementPool = sync.Pool{
	New: func() any {
		return &treePlacementScratch{
			occBits: make([]uint64, 0, 64),
			occList: make([]featurePosition, 0, 128),
		}
	},
}

func acquireTreePlacementScratch() *treePlacementScratch {
	return treePlacementPool.Get().(*treePlacementScratch)
}

func releaseTreePlacementScratch(s *treePlacementScratch) {
	if cap(s.occBits) > 2048 {
		s.occBits = nil
	} else {
		s.occBits = s.occBits[:0]
	}
	if cap(s.occList) <= 4096 {
		s.occList = s.occList[:0]
	} else {
		s.occList = nil
	}
	if s.occupied != nil {
		if len(s.occupied) <= 4096 {
			clear(s.occupied)
		} else {
			s.occupied = nil
		}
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

// blockTreeMeta 缓存每个驻留方块 ID 在树叶距离传播与藤蔓边缘更新中所需的全部属性，
// 避免热路径上重复解码 SurfaceBlock、查 tag map 以及对同一叶状态重复调用 internBlock。
type blockTreeMeta struct {
	known             bool
	isLeaf            bool
	isLog             bool
	isVine            bool
	isAir             bool
	isOceanFloorSolid bool
	hasFluid          bool
	distance          uint8     // 原版 leafBlockDistance：原木=0，有效 distance 属性=1..7，其余=7
	curDistProp       uint8     // 显式存在的 distance 属性值（1..7），不存在则为 0
	distID            [8]uint16 // 对树叶：distance=1..7 对应的预驻留方块 ID
}

var (
	leafDistanceStrings = [8]string{"0", "1", "2", "3", "4", "5", "6", "7"}
	blockTreeMetaSnap   atomic.Pointer[[]blockTreeMeta]
	blockTreeMetaMu     sync.Mutex
)

func getBlockTreeMeta(id uint16) blockTreeMeta {
	if snap := blockTreeMetaSnap.Load(); snap != nil && int(id) < len(*snap) {
		if m := (*snap)[id]; m.known {
			return m
		}
	}
	return computeBlockTreeMeta(id)
}

func getBlockTreeMetaCached(snap **[]blockTreeMeta, id uint16) blockTreeMeta {
	if s := *snap; s != nil && int(id) < len(*s) {
		if m := (*s)[id]; m.known {
			return m
		}
	}
	m := computeBlockTreeMeta(id)
	*snap = blockTreeMetaSnap.Load()
	return m
}

func computeBlockTreeMeta(id uint16) blockTreeMeta {
	blockTreeMetaMu.Lock()
	defer blockTreeMetaMu.Unlock()
	var table []blockTreeMeta
	if snap := blockTreeMetaSnap.Load(); snap != nil {
		table = *snap
	}
	if int(id) < len(table) && table[id].known {
		return table[id]
	}
	block := SurfaceBlockByID(id)
	m := blockTreeMeta{
		known:             true,
		isLeaf:            isLeafBlock(block.Name),
		isLog:             registry.BlockNameInTag("minecraft:logs", block.Name),
		isVine:            block.Name == "minecraft:vine",
		isAir:             block.IsAir(),
		isOceanFloorSolid: heightmapOceanFloorSolid(block),
		hasFluid:          block.HasFluid(),
		distance:          7,
	}
	if m.isLog {
		m.distance = 0
	} else if raw, ok := block.Properties["distance"]; ok && len(raw) == 1 && raw[0] >= '1' && raw[0] <= '7' {
		d := raw[0] - '0'
		m.distance = d
		m.curDistProp = d
	}
	if m.isLeaf {
		for d := 1; d <= 7; d++ {
			if int(m.curDistProp) == d {
				m.distID[d] = id
				continue
			}
			properties := make(map[string]string, len(block.Properties)+1)
			for key, value := range block.Properties {
				properties[key] = value
			}
			properties["distance"] = leafDistanceStrings[d]
			m.distID[d] = internBlock(SurfaceBlock{Name: block.Name, Properties: properties})
		}
	}
	newLen := len(table)
	if int(id) >= newLen {
		newLen = int(id) + 64
	}
	next := make([]blockTreeMeta, newLen)
	copy(next, table)
	next[id] = m
	blockTreeMetaSnap.Store(&next)
	return m
}

func treeViewBlockIDAt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) uint16 {
	if world != nil {
		return world.BlockIDAt(x, y, z)
	}
	return chunk.BlockIDAt(x, y, z)
}

func setTreeBlockID(chunk *GeneratedChunk, world *featureWorld, x, y, z int, id uint16) {
	if world != nil {
		world.SetBlockID(x, y, z, id)
		return
	}
	chunk.SetBlockID(x, y, z, id)
}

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
			lo = featurePosition{min(lo.x, pos.x), min(lo.y, pos.y), min(lo.z, pos.z)}
			hi = featurePosition{max(hi.x, pos.x), max(hi.y, pos.y), max(hi.z, pos.z)}
		}
	}
	scratch := acquireTreePlacementScratch()
	defer releaseTreePlacementScratch(scratch)

	sx := hi.x - lo.x + 1
	sy := hi.y - lo.y + 1
	sz := hi.z - lo.z + 1
	// 绝大多数真实树木的包围盒体积在几百至几千格内，用致密 bitset 替代
	// map[featurePosition]bool 消除热路径哈希查找开销。
	if sx > 0 && sy > 0 && sz > 0 && int64(sx)*int64(sy)*int64(sz) <= 65536 {
		finishTreePlacementBitset(chunk, world, lo, hi, sx, sy, sz, logs, decorations, scratch)
		return
	}
	finishTreePlacementMap(chunk, world, lo, hi, logs, decorations, scratch)
}

func finishTreePlacementBitset(chunk *GeneratedChunk, world *featureWorld, lo, hi featurePosition,
	sx, sy, sz int, logs, decorations []featurePosition, scratch *treePlacementScratch) {
	total := sx * sy * sz
	strideY := sx * sz
	words := (total + 63) >> 6
	occBits := scratch.occBits
	if cap(occBits) < words {
		occBits = make([]uint64, words)
	} else {
		occBits = occBits[:words]
		clear(occBits)
	}
	occList := scratch.occList[:0]

	markOccupied := func(pos featurePosition) {
		idx := (pos.x - lo.x) + (pos.z-lo.z)*sx + (pos.y-lo.y)*strideY
		w := idx >> 6
		b := uint64(1) << uint(idx&63)
		if occBits[w]&b == 0 {
			occBits[w] |= b
			occList = append(occList, pos)
		}
	}

	for _, pos := range decorations {
		markOccupied(pos)
	}
	pending := &scratch.pending
	pending[0] = append(pending[0], logs...)
	metaSnap := blockTreeMetaSnap.Load()
	for distance := 0; distance < len(pending); {
		if len(pending[distance]) == 0 {
			distance++
			continue
		}
		queue := pending[distance]
		pos := queue[len(queue)-1]
		pending[distance] = queue[:len(queue)-1]
		idx := (pos.x - lo.x) + (pos.z-lo.z)*sx + (pos.y-lo.y)*strideY
		w := idx >> 6
		b := uint64(1) << uint(idx&63)
		if distance != 0 {
			if occBits[w]&b != 0 {
				continue
			}
			setLeafDistanceIDCached(chunk, world, pos, distance, &metaSnap)
		}
		if occBits[w]&b == 0 {
			occBits[w] |= b
			occList = append(occList, pos)
		}
		nextDistance := distance
		for _, dir := range multifaceDirections {
			nx, ny, nz := pos.x+dir.dx, pos.y+dir.dy, pos.z+dir.dz
			if nx < lo.x || nx > hi.x || ny < lo.y || ny > hi.y || nz < lo.z || nz > hi.z {
				continue
			}
			nidx := (nx - lo.x) + (nz-lo.z)*sx + (ny-lo.y)*strideY
			if occBits[nidx>>6]&(uint64(1)<<uint(nidx&63)) != 0 {
				continue
			}
			id := treeViewBlockIDAt(chunk, world, nx, ny, nz)
			if id == blockIDAir {
				continue
			}
			meta := getBlockTreeMetaCached(&metaSnap, id)
			if !meta.isLeaf && !meta.isLog {
				continue
			}
			d := min(int(meta.distance), distance+1)
			if d >= len(pending) {
				continue
			}
			pending[d] = append(pending[d], featurePosition{nx, ny, nz})
			nextDistance = min(nextDistance, d)
		}
		distance = nextDistance
	}
	scratch.occBits = occBits
	scratch.occList = occList
	updateTreeVineEdgesBitset(chunk, world, lo, hi, sx, strideY, occBits, occList, &scratch.faces, &metaSnap)
}

func finishTreePlacementMap(chunk *GeneratedChunk, world *featureWorld, lo, hi featurePosition,
	logs, decorations []featurePosition, scratch *treePlacementScratch) {
	if scratch.occupied == nil {
		scratch.occupied = make(map[featurePosition]bool, 128)
	}
	occupied := scratch.occupied
	for _, pos := range decorations {
		occupied[pos] = true
	}
	pending := &scratch.pending
	pending[0] = append(pending[0], logs...)
	metaSnap := blockTreeMetaSnap.Load()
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
			setLeafDistanceIDCached(chunk, world, pos, distance, &metaSnap)
		}
		occupied[pos] = true
		nextDistance := distance
		for _, dir := range multifaceDirections {
			near := featurePosition{pos.x + dir.dx, pos.y + dir.dy, pos.z + dir.dz}
			if near.x < lo.x || near.x > hi.x || near.y < lo.y || near.y > hi.y || near.z < lo.z || near.z > hi.z || occupied[near] {
				continue
			}
			id := treeViewBlockIDAt(chunk, world, near.x, near.y, near.z)
			if id == blockIDAir {
				continue
			}
			meta := getBlockTreeMetaCached(&metaSnap, id)
			if !meta.isLeaf && !meta.isLog {
				continue
			}
			d := min(int(meta.distance), distance+1)
			if d >= len(pending) {
				continue
			}
			pending[d] = append(pending[d], near)
			nextDistance = min(nextDistance, d)
		}
		distance = nextDistance
	}
	updateTreeVineEdges(chunk, world, occupied, &scratch.faces, &metaSnap)
}

func treeVineFaceOrder(pos featurePosition, dir multifaceDirection) [4]int {
	x, y, z := pos.x, pos.y, pos.z
	switch dir.axis {
	case 2:
		return [4]int{0, x, y, z + max(0, dir.dz)}
	case 0:
		return [4]int{2, y, z, x + max(0, dir.dx)}
	default:
		return [4]int{1, z, x, y + max(0, dir.dy)}
	}
}

func updateTreeVineEdgesBitset(chunk *GeneratedChunk, world *featureWorld, lo, hi featurePosition,
	sx, strideY int, occBits []uint64, occList []featurePosition, facesBuf *[]treeVineFace, metaSnap **[]blockTreeMeta) {
	faces := (*facesBuf)[:0]
	for _, pos := range occList {
		id := treeViewBlockIDAt(chunk, world, pos.x, pos.y, pos.z)
		insideVine := id != blockIDAir && getBlockTreeMetaCached(metaSnap, id).isVine
		for _, dir := range multifaceDirections {
			nx, ny, nz := pos.x+dir.dx, pos.y+dir.dy, pos.z+dir.dz
			if nx >= lo.x && nx <= hi.x && ny >= lo.y && ny <= hi.y && nz >= lo.z && nz <= hi.z {
				nidx := (nx - lo.x) + (nz-lo.z)*sx + (ny-lo.y)*strideY
				if occBits[nidx>>6]&(uint64(1)<<uint(nidx&63)) != 0 {
					continue
				}
			}
			if insideVine {
				faces = append(faces, treeVineFace{pos: pos, dir: dir, order: treeVineFaceOrder(pos, dir)})
				continue
			}
			nid := treeViewBlockIDAt(chunk, world, nx, ny, nz)
			if nid != blockIDAir && getBlockTreeMetaCached(metaSnap, nid).isVine {
				faces = append(faces, treeVineFace{pos: pos, dir: dir, order: treeVineFaceOrder(pos, dir)})
			}
		}
	}
	*facesBuf = faces
	applySortedTreeVineFaces(chunk, world, faces)
}

// TreeFeature 最后对 voxel shape 的边缘调用 StructureTemplate.updateShapeAtEdge。
// VineBlock 在非下方的邻居更新中重新校验连接，包括从上面的藤蔓继承侧面。
func updateTreeVineEdges(chunk *GeneratedChunk, world *featureWorld, occupied map[featurePosition]bool, facesBuf *[]treeVineFace, metaSnap **[]blockTreeMeta) {
	faces := (*facesBuf)[:0]
	for pos := range occupied {
		id := treeViewBlockIDAt(chunk, world, pos.x, pos.y, pos.z)
		insideVine := id != blockIDAir && getBlockTreeMetaCached(metaSnap, id).isVine
		for _, dir := range multifaceDirections {
			near := featurePosition{pos.x + dir.dx, pos.y + dir.dy, pos.z + dir.dz}
			if occupied[near] {
				continue
			}
			if insideVine {
				faces = append(faces, treeVineFace{pos: pos, dir: dir, order: treeVineFaceOrder(pos, dir)})
				continue
			}
			nid := treeViewBlockIDAt(chunk, world, near.x, near.y, near.z)
			if nid != blockIDAir && getBlockTreeMetaCached(metaSnap, nid).isVine {
				faces = append(faces, treeVineFace{pos: pos, dir: dir, order: treeVineFaceOrder(pos, dir)})
			}
		}
	}
	*facesBuf = faces
	applySortedTreeVineFaces(chunk, world, faces)
}

func applySortedTreeVineFaces(chunk *GeneratedChunk, world *featureWorld, faces []treeVineFace) {
	if len(faces) == 0 {
		return
	}
	// DiscreteVoxelShape.forAllFaces 遍历 Z、Y、X 三组切面。相邻藤蔓
	// 可依赖上一格的状态，因此保留原版面遍历顺序。
	slices.SortFunc(faces, func(fi, fj treeVineFace) int {
		a, b := fi.order, fj.order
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
	id := treeViewBlockIDAt(chunk, world, x, y, z)
	if id == blockIDAir || !getBlockTreeMeta(id).isVine {
		return
	}
	vine := SurfaceBlockByID(id)
	aboveID := treeViewBlockIDAt(chunk, world, x, y+1, z)
	aboveIsVine := aboveID != blockIDAir && getBlockTreeMeta(aboveID).isVine
	var above SurfaceBlock
	if aboveIsVine {
		above = SurfaceBlockByID(aboveID)
	}
	var properties map[string]string
	faces := 0
	for _, dir := range multifaceDirections[1:] {
		if vine.Properties[dir.name] != "true" {
			continue
		}
		supportID := treeViewBlockIDAt(chunk, world, x+dir.dx, y+dir.dy, z+dir.dz)
		supported := false
		if supportID != blockIDAir {
			supported = vineSupport(SurfaceBlockByID(supportID), dir)
		}
		if supported || dir.dy == 0 && aboveIsVine && above.Properties[dir.name] == "true" {
			faces++
			continue
		}
		if properties == nil {
			properties = maps.Clone(vine.Properties)
		}
		properties[dir.name] = "false"
	}
	if faces == 0 {
		setTreeBlockID(chunk, world, x, y, z, blockIDAir)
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

// setLeafDistanceIDCached 直接通过预加载的元数据快照写入树叶 distance 属性。
func setLeafDistanceIDCached(chunk *GeneratedChunk, world *featureWorld, pos featurePosition, distance int, metaSnap **[]blockTreeMeta) {
	if distance < 1 || distance > 7 {
		return
	}
	id := treeViewBlockIDAt(chunk, world, pos.x, pos.y, pos.z)
	if id == blockIDAir {
		return
	}
	meta := getBlockTreeMetaCached(metaSnap, id)
	if !meta.isLeaf || int(meta.curDistProp) == distance {
		return
	}
	setTreeBlockID(chunk, world, pos.x, pos.y, pos.z, meta.distID[distance])
}

// setLeafDistanceID 直接通过驻留方块 ID 写入树叶 distance 属性，跳过 SurfaceBlock 解码与 internBlock。
func setLeafDistanceID(chunk *GeneratedChunk, world *featureWorld, pos featurePosition, distance int) {
	if distance < 1 || distance > 7 {
		return
	}
	id := treeViewBlockIDAt(chunk, world, pos.x, pos.y, pos.z)
	if id == blockIDAir {
		return
	}
	meta := getBlockTreeMeta(id)
	if !meta.isLeaf || int(meta.curDistProp) == distance {
		return
	}
	setTreeBlockID(chunk, world, pos.x, pos.y, pos.z, meta.distID[distance])
}

// setLeafDistance 写入树叶的 minecraft:distance 属性。
func setLeafDistance(chunk *GeneratedChunk, world *featureWorld, pos featurePosition, distance int) {
	setLeafDistanceID(chunk, world, pos, distance)
}
