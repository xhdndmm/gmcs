//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"cmp"
	"math"
	"slices"
	"strings"
	"sync"

	"gmcs/internal/registry"
)

var (
	cocoaDirs = [4]struct {
		dx, dz int
	}{
		{0, 1}, {-1, 0}, {0, -1}, {1, 0},
	}
	cocoaAgeBlocks = [4][3]SurfaceBlock{
		{
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "0", "facing": "north"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "1", "facing": "north"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "2", "facing": "north"}},
		},
		{
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "0", "facing": "east"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "1", "facing": "east"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "2", "facing": "east"}},
		},
		{
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "0", "facing": "south"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "1", "facing": "south"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "2", "facing": "south"}},
		},
		{
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "0", "facing": "west"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "1", "facing": "west"}},
			{Name: "minecraft:cocoa", Properties: map[string]string{"age": "2", "facing": "west"}},
		},
	}
	creakingHeartDormantBlock = SurfaceBlock{
		Name: "minecraft:creaking_heart",
		Properties: map[string]string{
			"axis":                 "y",
			"creaking_heart_state": "dormant",
			"natural":              "true",
		},
	}
	beeNestSouthBlock = SurfaceBlock{
		Name:       "minecraft:bee_nest",
		Properties: map[string]string{"facing": "south", "honey_level": "0"},
	}
	paleMossCarpetBlock       = SurfaceBlock{Name: "minecraft:pale_moss_carpet", Properties: map[string]string{"bottom": "false"}}
	paleMossCarpetBottomBlock = SurfaceBlock{Name: "minecraft:pale_moss_carpet", Properties: map[string]string{"bottom": "true"}}

	r1603CardDirs    = [6][3]int{{0, 1, 0}, {0, -1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}
	r1603BeehiveDirs = [3][3]int{{1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}

	r1603IDsOnce       sync.Once
	r1603ObsidianID    uint16
	r1603EndGatewayID  uint16
	r1603SnowBlockID   uint16
	r1603BlueIceID     uint16
	r1603PackedIceID   uint16
	r1603SandstoneID   uint16
	r1603MossyCobbleID uint16
	r1603CobbleID      uint16
)

func r1603EnsureBlockIDs() {
	r1603IDsOnce.Do(func() {
		r1603ObsidianID = internBlock(SurfaceBlock{Name: "minecraft:obsidian"})
		r1603EndGatewayID = internBlock(SurfaceBlock{Name: "minecraft:end_gateway"})
		r1603SnowBlockID = internBlock(SurfaceBlock{Name: "minecraft:snow_block"})
		r1603BlueIceID = internBlock(SurfaceBlock{Name: "minecraft:blue_ice"})
		r1603PackedIceID = internBlock(SurfaceBlock{Name: "minecraft:packed_ice"})
		r1603SandstoneID = internBlock(SurfaceBlock{Name: "minecraft:sandstone"})
		r1603MossyCobbleID = internBlock(SurfaceBlock{Name: "minecraft:mossy_cobblestone"})
		r1603CobbleID = internBlock(SurfaceBlock{Name: "minecraft:cobblestone"})
	})
}

func r1603IsAirID(id uint16) bool {
	return id == blockIDAir || id == blockIDCaveAir || id == blockIDVoidAir
}

func sortFeaturePositionsByY(positions []featurePosition) {
	slices.SortStableFunc(positions, func(a, b featurePosition) int {
		return cmp.Compare(a.y, b.y)
	})
}

type javaHashNode struct {
	pos  featurePosition
	hash uint32
	next int32
}

type javaHashScratch struct {
	head    []int32
	tail    []int32
	altHead []int32
	altTail []int32
	nodes   []javaHashNode
}

var javaHashPool = sync.Pool{
	New: func() any {
		return &javaHashScratch{
			head:    make([]int32, 0, 128),
			tail:    make([]int32, 0, 128),
			altHead: make([]int32, 0, 128),
			altTail: make([]int32, 0, 128),
			nodes:   make([]javaHashNode, 0, 128),
		}
	},
}

func resetInt32Slice(dst []int32, n int) []int32 {
	if cap(dst) < n {
		dst = make([]int32, n)
	} else {
		dst = dst[:n]
	}
	for i := range dst {
		dst[i] = -1
	}
	return dst
}

// javaBlockPosHashSetOrder 模拟原版 TreeFeature 中 HashSet<BlockPos> 的
// 迭代顺序：BlockPos.hashCode = ((y + z*31)*31 + x)，HashMap 初始容量 16、
// 负载因子 0.75，满阈值后翻倍并按低位链表顺序重排。TreeDecorator.Context
// 会先复制该迭代顺序再按 y 稳定排序；同层坐标顺序直接决定装饰器随机流。
func javaBlockPosHashSetOrder(positions []featurePosition) []featurePosition {
	if len(positions) == 0 {
		return []featurePosition{}
	}
	s := javaHashPool.Get().(*javaHashScratch)
	capacity := 16
	threshold := 12
	head := resetInt32Slice(s.head, capacity)
	tail := resetInt32Slice(s.tail, capacity)
	altHead := s.altHead
	altTail := s.altTail
	nodes := s.nodes[:0]
	count := 0

	for _, p := range positions {
		h32 := int32((p.y+p.z*31)*31 + p.x)
		h := uint32(h32) ^ (uint32(h32) >> 16)
		idx := int(h & uint32(capacity-1))
		exists := false
		for cur := head[idx]; cur != -1; cur = nodes[cur].next {
			if nodes[cur].pos == p {
				exists = true
				break
			}
		}
		if exists {
			continue
		}
		ni := int32(len(nodes))
		nodes = append(nodes, javaHashNode{pos: p, hash: h, next: -1})
		if head[idx] == -1 {
			head[idx] = ni
			tail[idx] = ni
		} else {
			nodes[tail[idx]].next = ni
			tail[idx] = ni
		}
		count++
		if count > threshold {
			newCapacity := capacity * 2
			altHead = resetInt32Slice(altHead, newCapacity)
			altTail = resetInt32Slice(altTail, newCapacity)
			mask := uint32(newCapacity - 1)
			for b := 0; b < capacity; b++ {
				for cur := head[b]; cur != -1; {
					next := nodes[cur].next
					nodes[cur].next = -1
					nidx := int(nodes[cur].hash & mask)
					if altHead[nidx] == -1 {
						altHead[nidx] = cur
						altTail[nidx] = cur
					} else {
						nodes[altTail[nidx]].next = cur
						altTail[nidx] = cur
					}
					cur = next
				}
			}
			head, altHead = altHead, head
			tail, altTail = altTail, tail
			capacity = newCapacity
			threshold = capacity * 3 / 4
		}
	}

	out := make([]featurePosition, 0, count)
	for b := 0; b < capacity; b++ {
		for cur := head[b]; cur != -1; cur = nodes[cur].next {
			out = append(out, nodes[cur].pos)
		}
	}

	if cap(nodes) <= 8192 && cap(head) <= 4096 && cap(altHead) <= 4096 {
		s.head = head[:0]
		s.tail = tail[:0]
		s.altHead = altHead[:0]
		s.altTail = altTail[:0]
		s.nodes = nodes[:0]
		javaHashPool.Put(s)
	}
	return out
}

// treeViewBlockAt 在树/装饰器执行时优先通过 featureWorld 读取 3×3
// 邻域（原版 WorldGenRegion），没有 world 的单元测试回退到中心区块。
// 中心区块内的写入直接落在 chunk 上，装饰器通过 featureWorld 读取越界位置。
func treeViewBlockAt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) SurfaceBlock {
	if world != nil {
		return world.BlockAt(x, y, z)
	}
	return chunk.BlockAt(x, y, z)
}

func treeViewInRange(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	if world != nil {
		return world.InRange(x, y, z)
	}
	return chunk.InRange(x, y, z)
}

// setTreeBlock 让本次写入对后续树冠和装饰器可见，并保留区块合并所需的写入记录。
func setTreeBlock(chunk *GeneratedChunk, world *featureWorld, x, y, z int, block SurfaceBlock) {
	if world != nil {
		world.SetBlock(x, y, z, block)
		return
	}
	chunk.SetBlock(x, y, z, block)
}

// TrunkVineDecorator 和 LeaveVineDecorator 依西、东、北、南顺序尝试，
// 写入的属性朝向树干或树叶。
var treeVineDirections = [...]multifaceDirection{
	multifaceDirections[4], multifaceDirections[5], multifaceDirections[2], multifaceDirections[3],
}

func (r *Router) applyTreeDecorators(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height int, leaves []featurePosition) {
	var decorations []featurePosition
	setDecoration := func(x, y, z int, block SurfaceBlock) {
		decorations = append(decorations, featurePosition{x, y, z})
		setTreeBlock(chunk, world, x, y, z, block)
	}
	// TreeDecorator.Context：先复制 HashSet 的迭代顺序，再按 y 稳定排序。
	leaves = javaBlockPosHashSetOrder(leaves)
	sortFeaturePositionsByY(leaves)
	for _, decorator := range configuration.decorators {
		switch decorator.kind {
		case "minecraft:trunk_vine":
			// TrunkVineDecorator（fda）：遍历 ctx.logs（含 dirt，按 y 排序），
			// 方向顺序 WEST,EAST,NORTH,SOUTH；每次 nextInt(3)>0 才尝试。
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			for _, log := range logs {
				for _, direction := range treeVineDirections {
					if random.nextIntBounded(3) == 0 {
						continue
					}
					px, pz := log.x+direction.dx, log.z+direction.dz
					if treeViewInRange(chunk, world, px, log.y, pz) && treeViewBlockAt(chunk, world, px, log.y, pz).IsAir() {
						setDecoration(px, log.y, pz, vineStaticState(multifaceDirections[direction.opposite].name))
					}
				}
			}
		case "minecraft:leave_vine":
			// LeaveVineDecorator（fcv）：方向顺序 WEST,EAST,NORTH,SOUTH。
			for _, leaf := range leaves {
				for _, direction := range treeVineDirections {
					if random.nextFloat() >= decorator.probability {
						continue
					}
					px, pz := leaf.x+direction.dx, leaf.z+direction.dz
					py := leaf.y
					if !treeViewInRange(chunk, world, px, py, pz) || !treeViewBlockAt(chunk, world, px, py, pz).IsAir() {
						continue
					}
					vine := vineStaticState(multifaceDirections[direction.opposite].name)
					setDecoration(px, py, pz, vine)
					for extension := 1; extension <= 4; extension++ {
						if !treeViewInRange(chunk, world, px, py-extension, pz) || !treeViewBlockAt(chunk, world, px, py-extension, pz).IsAir() {
							break
						}
						setDecoration(px, py-extension, pz, vine)
					}
				}
			}
		case "minecraft:cocoa":
			// CocoaDecorator（fct）：每棵树只抽一次 probability；以最低 log
			// y 为基准，遍历 y 差 <= 2 的 logs；对每个水平方向 NORTH,EAST,SOUTH,WEST
			// 各自以 0.25 概率在 opposite 方向放 cocoa，facing 指向树干。
			if random.nextFloat() >= decorator.probability {
				continue
			}
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			if len(logs) == 0 {
				continue
			}
			baseY := logs[0].y
			for _, log := range logs {
				if log.y-baseY > 2 {
					continue
				}
				for dirIdx, dir := range cocoaDirs {
					if random.nextFloat() > 0.25 {
						continue
					}
					px, pz := log.x+dir.dx, log.z+dir.dz
					if !treeViewInRange(chunk, world, px, log.y, pz) || !treeViewBlockAt(chunk, world, px, log.y, pz).IsAir() {
						continue
					}
					setDecoration(px, log.y, pz, cocoaAgeBlocks[dirIdx][random.nextIntBounded(3)])
				}
			}
		case "minecraft:alter_ground":
			if decorator.provider == nil {
				continue
			}
			// AlterGroundDecorator 与 place_on_ground 不同：只替换草/泥土列，
			// 并在命中列上方按 provider 采样（见 fcp 反编译）。
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			if len(logs) == 0 {
				continue
			}
			applyColumn := func(baseX, baseY, baseZ int) {
				for dy := 2; dy >= -3; dy-- {
					ty := baseY + dy
					if !treeViewInRange(chunk, world, baseX, ty, baseZ) {
						break
					}
					state := treeViewBlockAt(chunk, world, baseX, ty, baseZ)
					if registry.BlockNameInTag("minecraft:dirt", state.Name) {
						setDecoration(baseX, ty, baseZ, decorator.provider.sampleAt(random, baseX, baseY, baseZ))
						break
					}
					if !state.IsAir() && dy < 0 {
						break
					}
				}
			}
			applyCenter := func(centerX, centerY, centerZ int) {
				for dx := -2; dx <= 2; dx++ {
					for dz := -2; dz <= 2; dz++ {
						if absInt(dx) == 2 && absInt(dz) == 2 {
							continue
						}
						applyColumn(centerX+dx, centerY, centerZ+dz)
					}
				}
			}
			minY := logs[0].y
			for _, log := range logs {
				if log.y != minY {
					continue
				}
				applyCenter(log.x-1, log.y, log.z-1)
				applyCenter(log.x, log.y, log.z+1)
				applyCenter(log.x-1, log.y-2, log.z)
				applyCenter(log.x, log.y-2, log.z+2)
				for i := 0; i < 5; i++ {
					value := random.nextIntBounded(64)
					dx := value % 8
					dz := value / 8
					if dx != 0 && dx != 7 && dz != 0 && dz != 7 {
						continue
					}
					applyCenter(log.x-3+dx, log.y, log.z-3+dz)
				}
			}
		case "minecraft:place_on_ground":
			if decorator.provider == nil {
				continue
			}
			// 原版 PlaceOnGroundDecorator 以最低树干层的 log 包围盒为基础，
			// 横向扩展 radius、纵向扩展 height，然后每个 try 采样目标点。
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			// TreeDecorator.Context.getLowestTrunkOrRootOfTree 优先使用
			// roots（树干下方的 dirt/根）集合；POG 的纵向包围盒从该层开始。
			if len(r.treeRoots) > 0 {
				logs = append([]featurePosition(nil), r.treeRoots...)
			}
			if len(logs) == 0 {
				continue
			}
			lowestY := logs[0].y
			for _, log := range logs[1:] {
				if log.y < lowestY {
					lowestY = log.y
				}
			}
			minX, maxX, minZ, maxZ := logs[0].x, logs[0].x, logs[0].z, logs[0].z
			for _, log := range logs {
				if log.y != lowestY {
					continue
				}
				minX = min(minX, log.x)
				maxX = max(maxX, log.x)
				minZ = min(minZ, log.z)
				maxZ = max(maxZ, log.z)
			}
			radius := max(decorator.radius, 0)
			if radius > 16 {
				radius = 16
			}
			vertical := max(decorator.height, 0)
			if vertical > 16 {
				vertical = 16
			}
			tries := decorator.tries
			if tries <= 0 {
				tries = 128
			}
			if tries > 1024 {
				tries = 1024
			}
			width := maxX - minX + 2*radius + 1
			depth := maxZ - minZ + 2*radius + 1
			if width <= 0 || depth <= 0 {
				continue
			}
			for attempt := 0; attempt < tries; attempt++ {
				// 原版 PlaceOnGroundDecorator：随机点 pos 是地面，
				// target = pos.above() 必须是空气/可替换，pos 必须
				// isSolidRender()，然后把装饰物放在 target。
				tx := minX - radius + random.nextIntBounded(width)
				ty := lowestY - vertical + random.nextIntBounded(2*vertical+1)
				tz := minZ - radius + random.nextIntBounded(depth)
				targetY := ty + 1
				if !treeViewInRange(chunk, world, tx, ty, tz) || !treeViewInRange(chunk, world, tx, targetY, tz) {
					continue
				}
				ground := treeViewBlockAt(chunk, world, tx, ty, tz)
				if !solidRenderBlock(ground) {
					continue
				}
				// 官方 fcx 的目标谓词：state.isAir() || state.is(Blocks.VINE)。
				// 不是 REPLACEABLE_BY_TREES：leaf_litter/花草等目标会被拒绝。
				targetBlock := treeViewBlockAt(chunk, world, tx, targetY, tz)
				if !targetBlock.IsAir() && targetBlock.Name != "minecraft:vine" {
					continue
				}
				// 原版比较的是 heightmap 返回的“最高方块上方”位置：
				// getHeightmapPos(...).getY() <= target.getY()。
				// treeViewHeightmap 返回最高方块本身，因此上界要加一。
				if treeViewHeightmap(chunk, world, tx, tz, "MOTION_BLOCKING_NO_LEAVES")+1 > targetY {
					continue
				}
				setDecoration(tx, targetY, tz, decorator.provider.sampleAt(random, tx, targetY, tz))
			}
		case "minecraft:attached_to_leaves":
			if decorator.provider == nil || len(decorator.directions) == 0 {
				continue
			}
			// AttachedToLeavesDecorator（fcq）：先洗牌 leaves，再逐个叶子
			// 选方向、检查排除区/概率/所需空位，最后写入 provider 状态。
			orderedLeaves := javaBlockPosHashSetOrder(leaves)
			sortFeaturePositionsByY(orderedLeaves)
			shuffleFeaturePositions(random, orderedLeaves)
			excluded := make(map[[3]int]struct{})
			radiusXZ := max(decorator.exclusionRadiusXZ, 0)
			if radiusXZ > 8 {
				radiusXZ = 8
			}
			radiusY := max(decorator.exclusionRadiusY, 0)
			if radiusY > 8 {
				radiusY = 8
			}
			requiredEmpty := max(decorator.requiredEmptyBlocks, 0)
			if requiredEmpty > 16 {
				requiredEmpty = 16
			}
			for _, leaf := range orderedLeaves {
				direction := decorator.directions[random.nextIntBounded(len(decorator.directions))]
				dx, dy, dz := 0, 0, 0
				switch direction {
				case "down":
					dy = -1
				case "up":
					dy = 1
				case "north":
					dz = -1
				case "south":
					dz = 1
				case "west":
					dx = -1
				case "east":
					dx = 1
				default:
					continue
				}
				tx, ty, tz := leaf.x+dx, leaf.y+dy, leaf.z+dz
				target := [3]int{tx, ty, tz}
				if _, blocked := excluded[target]; blocked {
					continue
				}
				if random.nextFloat() >= decorator.probability {
					continue
				}
				allowed := true
				for i := 1; i <= requiredEmpty; i++ {
					px, py, pz := leaf.x+dx*i, leaf.y+dy*i, leaf.z+dz*i
					if !treeViewInRange(chunk, world, px, py, pz) || !treeViewBlockAt(chunk, world, px, py, pz).IsAir() {
						allowed = false
						break
					}
				}
				if !allowed {
					continue
				}
				for ex := tx - radiusXZ; ex <= tx+radiusXZ; ex++ {
					for ey := ty - radiusY; ey <= ty+radiusY; ey++ {
						for ez := tz - radiusXZ; ez <= tz+radiusXZ; ez++ {
							excluded[[3]int{ex, ey, ez}] = struct{}{}
						}
					}
				}
				setDecoration(tx, ty, tz, decorator.provider.sampleAt(random, tx, ty, tz))
			}
		case "minecraft:pale_moss":
			// PaleMossDecorator（fcw）。
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			if len(logs) == 0 {
				continue
			}
			if random.nextFloat() < decorator.groundProbability {
				lowest := logs[0]
				for _, log := range logs[1:] {
					if log.y < lowest.y {
						lowest = log
					}
				}
				if raw := r.features.configured["minecraft:pale_moss_patch"]; len(raw) > 0 {
					r.applyFeatureRef(chunk, world, random, &featureRef{
						name:   "minecraft:pale_moss_patch",
						inline: raw,
					}, lowest.x, lowest.y+1, lowest.z)
				}
			}
			for _, log := range logs {
				if random.nextFloat() >= decorator.trunkProbability {
					continue
				}
				px, py, pz := log.x, log.y-1, log.z
				if !treeViewInRange(chunk, world, px, py, pz) || !treeViewBlockAt(chunk, world, px, py, pz).IsAir() {
					continue
				}
				addPaleMossHanger(chunk, world, random, px, py, pz, setDecoration)
			}
			for _, leaf := range leaves {
				if random.nextFloat() >= decorator.leavesProbability {
					continue
				}
				px, py, pz := leaf.x, leaf.y-1, leaf.z
				if !treeViewInRange(chunk, world, px, py, pz) || !treeViewBlockAt(chunk, world, px, py, pz).IsAir() {
					continue
				}
				addPaleMossHanger(chunk, world, random, px, py, pz, setDecoration)
			}
		case "minecraft:creaking_heart":
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			if len(logs) == 0 {
				continue
			}
			if random.nextFloat() >= decorator.probability {
				continue
			}
			shuffleFeaturePositions(random, logs)
			for _, log := range logs {
				if !allNeighborsAreLogs(chunk, world, log.x, log.y, log.z) {
					continue
				}
				setDecoration(log.x, log.y, log.z, creakingHeartDormantBlock)
				break
			}
		case "minecraft:beehive":
			// 原版 BeehiveDecorator：每个树都无条件消耗一次 nextFloat；
			// 命中概率后按 logs 的最低层确定 y，候选方向为 EAST/SOUTH/WEST，
			// Util.shuffle 后选取第一个 air(pos) 且 air(pos.south()) 的位置。
			if random.nextFloat() >= decorator.probability {
				continue
			}
			logs := r.treeLogPositions(chunk, world, configuration, x, y, z, height)
			if len(logs) == 0 {
				continue
			}
			sortFeaturePositionsByY(logs)
			lowestLogY := logs[0].y
			highestLogY := logs[len(logs)-1].y
			levelY := 0
			if len(leaves) > 0 {
				levelY = max(leaves[0].y-1, lowestLogY+1)
			} else {
				levelY = min(lowestLogY+1+random.nextIntBounded(3), highestLogY)
			}
			var candidatesBuf [16]featurePosition
			candidates := candidatesBuf[:0]
			for _, log := range logs {
				if log.y != levelY {
					continue
				}
				for _, dir := range r1603BeehiveDirs {
					candidates = append(candidates, featurePosition{x: log.x + dir[0], y: log.y, z: log.z + dir[2]})
				}
			}
			if len(candidates) == 0 {
				continue
			}
			for i := len(candidates) - 1; i > 0; i-- {
				j := random.nextIntBounded(i + 1)
				candidates[i], candidates[j] = candidates[j], candidates[i]
			}
			for _, candidate := range candidates {
				if !treeViewInRange(chunk, world, candidate.x, candidate.y, candidate.z) ||
					!treeViewInRange(chunk, world, candidate.x, candidate.y, candidate.z+1) {
					continue
				}
				if !treeViewBlockAt(chunk, world, candidate.x, candidate.y, candidate.z).IsAir() ||
					!treeViewBlockAt(chunk, world, candidate.x, candidate.y, candidate.z+1).IsAir() {
					continue
				}
				setDecoration(candidate.x, candidate.y, candidate.z, beeNestSouthBlock)
				count := 2 + random.nextIntBounded(2)
				bees := make([]GeneratedBee, count)
				for index := range bees {
					bees[index] = GeneratedBee{TicksInHive: random.nextIntBounded(599), MinTicksInHive: 600}
				}
				chunk.SetBlockEntity(candidate.x, candidate.y, candidate.z,
					GeneratedBlockEntity{Type: "minecraft:bee_nest", Bees: bees})
				break
			}
		}
	}
	// 原版 TreeFeature 在全部装饰器之后执行 updateLeavesDistance；
	// creaking_heart 等装饰器会替换树干日志，顺序必须保持一致。
	finishTreePlacement(chunk, world, r.treeLogPositions(chunk, world, configuration, x, y, z, height), leaves, decorations)
}

// treeLogPositions 收集树干/树枝的原木位置，供 pale_moss 与 creaking_heart
// 装饰器使用。原版 TreeDecorator.Context 直接持有 trunk placer 写入的 logs 列表；
// gmcs 的树干放置器返回后不再保留该列表，因此在地物写入完成后按树干材料
// 扫描树冠下方的小范围。只用于这些需要 logs 列表的装饰器。
func (r *Router) treeLogPositions(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, x, y, z, height int) []featurePosition {
	if len(r.treeLogs) > 0 || len(r.treeRoots) > 0 {
		// TreeDecorator.Context 的 logs = placeDirt 写入位置 + placeLog 位置；
		// 原版二者写入同一个 HashSet，再复制并按 y 稳定排序。
		inserted := make([]featurePosition, 0, len(r.treeLogs)+len(r.treeRoots))
		inserted = append(inserted, r.treeRoots...)
		inserted = append(inserted, r.treeLogs...)
		logs := javaBlockPosHashSetOrder(inserted)
		sortFeaturePositionsByY(logs)
		return logs
	}
	// 直树干只有一个 x/z；直接返回当前树干的 log，避免把邻近树的 log
	// 误当作本树 PlaceOnGroundDecorator 的最低层包围盒。
	if configuration.trunkType == "minecraft:straight_trunk_placer" {
		logs := make([]featurePosition, 0, max(height, 0))
		for offset := 0; offset < height; offset++ {
			logs = append(logs, featurePosition{x: x, y: y + offset, z: z})
		}
		return logs
	}
	logs := make([]featurePosition, 0, height+4)
	radius := 3
	for py := y; py <= y+height+2; py++ {
		for px := x - radius; px <= x+radius; px++ {
			for pz := z - radius; pz <= z+radius; pz++ {
				if !chunk.InRange(px, py, pz) {
					continue
				}
				block := treeViewBlockAt(chunk, world, px, py, pz)
				if block.Name != configuration.trunk.Name && !isLogSurfaceName(block.Name) {
					continue
				}
				logs = append(logs, featurePosition{x: px, y: py, z: pz})
			}
		}
	}
	return logs
}

func isLogSurfaceName(name string) bool {
	n := len(name)
	if n < 4 {
		return false
	}
	switch name[n-1] {
	case 'g':
		return name[n-4:] == "_log"
	case 'd':
		return n >= 5 && name[n-5:] == "_wood"
	case 'm':
		return n >= 5 && name[n-5:] == "_stem"
	case 'e':
		return n >= 7 && name[n-7:] == "_hyphae"
	default:
		return false
	}
}

func shuffleFeaturePositions(random *legacyRandom, positions []featurePosition) {
	for i := len(positions) - 1; i > 0; i-- {
		j := random.nextIntBounded(i + 1)
		positions[i], positions[j] = positions[j], positions[i]
	}
}

// treeViewHeightmap 是装饰器使用的邻域感知高度图；world 非空时逐格
// 通过 featureWorld 读取，保证跨区块 target 与官方 WorldGenRegion 一致。
func treeViewHeightmap(chunk *GeneratedChunk, world *featureWorld, x, z int, kind string) int {
	if world == nil {
		return chunkHeightmap(chunk, x, z, kind)
	}
	return world.ColumnHeightmap(x, z, kind)
}

// addPaleMossHanger 从指定空中位置向下挂 pale_moss_carpet；与原版
// PaleMossDecorator.addMossHanger 的 0.5 终止概率一致。
func addPaleMossHanger(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, x, y, z int, setBlock func(int, int, int, SurfaceBlock)) {
	for treeViewInRange(chunk, world, x, y-1, z) && treeViewBlockAt(chunk, world, x, y-1, z).IsAir() {
		if random.nextFloat() < 0.5 {
			break
		}
		setBlock(x, y, z, paleMossCarpetBlock)
		y--
	}
	setBlock(x, y, z, paleMossCarpetBottomBlock)
}

func allNeighborsAreLogs(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	for _, dir := range r1603CardDirs {
		px, py, pz := x+dir[0], y+dir[1], z+dir[2]
		if !treeViewInRange(chunk, world, px, py, pz) {
			return false
		}
		id := treeViewBlockIDAt(chunk, world, px, py, pz)
		if r1603IsAirID(id) || !registry.BlockNameInTag("minecraft:logs", SurfaceBlockByID(id).Name) {
			return false
		}
	}
	return true
}

// sampleStraightFoliage 按原版 TreeFeature.place 的顺序，在树干放置前
// 采样直树干的 foliageHeight 与 foliageRadius（含 PineFoliagePlacer 的
// 额外 height 随机数）。offset 仍由各 createFoliage 在树干之后采样。
// sampleTreeFoliageHeight 复刻 TreeFeature: foliagePlacer.a(random, trunkHeight, config)。
func (r *Router) sampleTreeFoliageHeight(random *legacyRandom, configuration treeConfiguration, height int) int {
	switch configuration.foliageType {
	case "minecraft:spruce_foliage_placer":
		foliageHeight := height - configuration.foliageTrunkHeight.sample(random)
		if foliageHeight < 4 {
			return 4
		}
		return foliageHeight
	case "minecraft:pine_foliage_placer", "minecraft:cherry_foliage_placer":
		if configuration.foliageHeightRandom.kind != "" {
			foliageHeight := configuration.foliageHeightRandom.sample(random)
			if configuration.foliageType == "minecraft:pine_foliage_placer" && foliageHeight <= 0 {
				foliageHeight = configuration.foliageHeight
			}
			return foliageHeight
		}
		foliageHeight := configuration.foliageHeight
		if configuration.foliageType == "minecraft:pine_foliage_placer" && foliageHeight <= 0 {
			foliageHeight = 3
		}
		return foliageHeight
	case "minecraft:acacia_foliage_placer":
		return 0
	case "minecraft:dark_oak_foliage_placer":
		return 4
	case "minecraft:mega_pine_foliage_placer":
		return configuration.crownHeight.sample(random)
	case "minecraft:random_spread_foliage_placer":
		return configuration.randomSpreadHeight.sample(random)
	default:
		foliageHeight := configuration.foliageHeight
		if foliageHeight <= 0 {
			foliageHeight = 3
		}
		return foliageHeight
	}
}

// sampleTreeFoliageRadius 复刻 TreeFeature: foliagePlacer.a(random, height-foliageHeight)。
func (r *Router) sampleTreeFoliageRadius(random *legacyRandom, configuration treeConfiguration, heightArg int) int {
	radius := configuration.foliageRadius.sample(random)
	if configuration.foliageType == "minecraft:pine_foliage_placer" {
		radius += random.nextIntBounded(max(heightArg+1, 1))
	}
	return radius
}

func (r *Router) sampleStraightFoliage(random *legacyRandom, configuration treeConfiguration, height int) (foliageHeight, radius int) {
	foliageHeight = r.sampleTreeFoliageHeight(random, configuration, height)
	radius = r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	return foliageHeight, radius
}

func (r *Router) placeBlobFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	attachment := treeAttachment{x: x, y: y + height, z: z}
	baseY := attachment.y + offset
	// 原版 BlobFoliagePlacer 从 offset 层向下遍历，半径使用
	// radius + attachmentOffset - 1 - dy/2（dy 为负时半径反而增大），
	// 因此树冠顶部窄、底部宽。旧实现用 +layer/2，方向相反，树冠缩成
	// 一两层的小十字。
	for layer := 0; layer <= foliageHeight; layer++ {
		dy := offset - layer
		rowRadius := radius + attachment.radiusOffset - 1 - dy/2
		if rowRadius < 0 {
			rowRadius = 0
		}
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, x, baseY-layer, z, rowRadius, leaves, func(dx, dz int) bool {
			// 1.21.11 BlobFoliagePlacer.shouldSkipLocation 只检查正方向
			// 角点；顶层 dy==0 时固定跳过，其余层先消费一次 nextInt(2)。
			// 负方向及混合方向角点不调用随机数。
			return dx == rowRadius && dz == rowRadius && (random.nextIntBounded(2) == 0 || dy == 0)
		})
	}
}

func (r *Router) placeBushFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height, foliageHeight, radius int, leaves *[]featurePosition) {
	// BushFoliagePlacer（fbk）：继承 Blob 的 offset 采样，但每层半径直减 y
	// （非 y/2），且 shouldSkipLocation 不再有 y==0 顶层例外。
	offset := configuration.foliageOffset.sample(random)
	attachment := treeAttachment{x: x, y: y + height, z: z}
	baseY := attachment.y + offset
	for layer := 0; layer <= foliageHeight; layer++ {
		dy := offset - layer
		rowRadius := radius + attachment.radiusOffset - 1 - dy
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, x, baseY-layer, z, rowRadius, leaves, func(dx, dz int) bool {
			return dx == rowRadius && dz == rowRadius && random.nextIntBounded(2) == 0
		})
	}
}

func (r *Router) placeSpruceFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	attachment := treeAttachment{x: x, y: y + height, z: z}
	current := random.nextIntBounded(2)
	limit := 1
	step := 0
	for yOffset := offset; yOffset >= -foliageHeight; yOffset-- {
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, x, attachment.y+yOffset, z, current, leaves, func(dx, dz int) bool {
			return dx == current && dz == current && current > 0
		})
		if current >= limit {
			current = step
			step = 1
			limit = min(limit+1, radius+attachment.radiusOffset)
		} else {
			current++
		}
	}
}

func (r *Router) placePineFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	attachment := treeAttachment{x: x, y: y + height, z: z}
	baseY := attachment.y + offset
	current := 0
	for dy := 0; dy >= -foliageHeight; dy-- {
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, x, baseY+dy, z, current, leaves, func(dx, dz int) bool {
			return absInt(dx) == current && absInt(dz) == current && current > 0
		})
		if current >= 1 && dy == -foliageHeight+1 {
			current--
		} else if current < radius+attachment.radiusOffset {
			current++
		}
	}
}

func (r *Router) placeFoliageLayer(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, layerY, z, radius int, leaves *[]featurePosition) {
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if radius > 0 && absInt(dx) == radius && absInt(dz) == radius && random.nextIntBounded(2) == 0 {
				continue
			}
			target := treeViewBlockAt(chunk, world, x+dx, layerY, z+dz)
			if !treeLeafCanReplace(target) {
				continue
			}
			setTreeBlock(chunk, world, x+dx, layerY, z+dz, configuration.leaves)
			*leaves = append(*leaves, featurePosition{x: x + dx, y: layerY, z: z + dz})
		}
	}
}

// placeOre 复刻 1.21.11 OreFeature.place / placeOre（见 CFR 反编译 eys）。
var oreVisitedPool = sync.Pool{
	New: func() any {
		b := make([]uint64, 0, 256)
		return &b
	},
}

func (r *Router) placeOre(world *featureWorld, random *legacyRandom, configuration oreConfiguration, originX, originY, originZ int) {
	if configuration.scattered {
		r.placeScatteredOre(world, random, configuration, originX, originY, originZ)
		return
	}
	angle := random.nextFloat() * float32(math.Pi)
	spread := float32(configuration.size) / 8
	radius := int(math.Ceil(float64((float32(configuration.size)/16*2 + 1) / 2)))
	x1 := float64(originX) + math.Sin(float64(angle))*float64(spread)
	x2 := float64(originX) - math.Sin(float64(angle))*float64(spread)
	z1 := float64(originZ) + math.Cos(float64(angle))*float64(spread)
	z2 := float64(originZ) - math.Cos(float64(angle))*float64(spread)
	y1 := float64(originY + random.nextIntBounded(3) - 2)
	y2 := float64(originY + random.nextIntBounded(3) - 2)
	// 原版 bgj.d(float) 是 ceil，不能使用 floor；包围盒与 visited 索引都依赖它。
	spreadBound := int(math.Ceil(float64(spread)))
	minX := originX - spreadBound - radius
	minY := originY - 2 - radius
	minZ := originZ - spreadBound - radius
	sizeX := 2 * (spreadBound + radius)
	sizeY := 2 * (2 + radius)
	// 原版遍历整个包围盒的 x/z，只有在全部列的地表高度都低于包围盒
	// 底部时才放弃；不能只检查源点。
	// 原版用 OCEAN_FLOOR_WG：水面/流体不算地表。用最高非流体
	// 非空气方块判断，避免水下矿石被错误跳过或过早处理。
	// 只需判断范围内是否存在高度 >= minY 的列；按区块批量读取高度数组。
	//
	// 注意高度表示差异：原版 Heightmap.getFirstAvailable/getHeight 返回
	// 最高方块 y + 1；gmcs 内部 oceanHeights 存的是最高方块 y。原版判断是
	// `minY > height` 才跳过，即 top + 1 >= minY，等价于内部 top >= minY - 1。
	// 此前直接拿 top 与 minY 比较会多跳过 minY == top + 1 的情况；一旦某一
	// 次放置的 gate 判断不同，后续位置少/多消费 size 次 nextDouble，同一区块
	// 之后的矿石 blob 会整体错位。
	if !world.AnyOceanFloorAtLeast(minX, minZ, minX+sizeX, minZ+sizeX, minY-1) {
		return
	}
	targetCount := configuration.size
	var centerBuf [256]float64
	var centers []float64
	if targetCount*4 <= len(centerBuf) {
		centers = centerBuf[:targetCount*4]
	} else {
		centers = make([]float64, targetCount*4)
	}
	for i := 0; i < targetCount; i++ {
		t := float32(i) / float32(targetCount)
		centerX := lerp(float64(t), x1, x2)
		centerY := lerp(float64(t), y1, y2)
		centerZ := lerp(float64(t), z1, z2)
		ellipsoidRadius := random.nextDouble() * float64(targetCount) / 16
		// 原版这里调用的是 Mth.sin（65536 项 float 查表），不是 Math.sin。
		// 小半径椭球（size 4~12）对这点量化非常敏感，用双精度 sin 会让
		// 矿脉边缘与官方错位。
		// 注意 (Mth.sin(...) + 1.0f) 仍是 float 加法，不能先在 double 里加 1。
		centerRadius := ((float64(mthSin(float64(float32(math.Pi)*t))+1))*ellipsoidRadius + 1) / 2
		centers[i*4] = centerX
		centers[i*4+1] = centerY
		centers[i*4+2] = centerZ
		centers[i*4+3] = centerRadius
	}
	// 官方先剔除被更大的椭球完全覆盖的椭球。
	for i := 0; i < targetCount-1; i++ {
		ciR := centers[i*4+3]
		if ciR <= 0 {
			continue
		}
		ciX, ciY, ciZ := centers[i*4], centers[i*4+1], centers[i*4+2]
		for j := i + 1; j < targetCount; j++ {
			cjR := centers[j*4+3]
			if cjR <= 0 {
				continue
			}
			dx := ciX - centers[j*4]
			dy := ciY - centers[j*4+1]
			dz := ciZ - centers[j*4+2]
			dr := ciR - cjR
			if dr*dr <= dx*dx+dy*dy+dz*dz {
				continue
			}
			if dr > 0 {
				centers[j*4+3] = -1
			} else {
				centers[i*4+3] = -1
				break
			}
		}
	}
	// 原版使用 BitSet，索引按 stride sizeX/sizeY 计算；x/z 闭区间端点
	// (min+sizeX) 的最大索引超出 sizeX*sizeY*sizeX，必须按完整跨度分配。
	visitedBits := sizeX + sizeY*sizeX + sizeX*sizeX*sizeY + 1
	wordCount := (visitedBits + 63) >> 6
	visPtr := oreVisitedPool.Get().(*[]uint64)
	visited := *visPtr
	if cap(visited) < wordCount {
		visited = make([]uint64, wordCount)
	} else {
		visited = visited[:wordCount]
		clear(visited)
	}
	defer func() {
		if cap(visited) <= 4096 {
			*visPtr = visited
			oreVisitedPool.Put(visPtr)
		}
	}()
	src := world.source
	srcBlocks := src.blocks
	srcMinX := src.MinX
	srcMaxX := srcMinX + 15
	srcMinZ := src.MinZ
	srcMaxZ := srcMinZ + 15
	worldMinY := src.MinY
	worldMaxY := worldMinY + src.Height - 1
	covMinX := (src.ChunkX - 1) << 4
	covMaxX := ((src.ChunkX + 2) << 4) - 1
	covMinZ := (src.ChunkZ - 1) << 4
	covMaxZ := ((src.ChunkZ + 2) << 4) - 1
	strideZ := sizeX * sizeY
	for i := 0; i < targetCount; i++ {
		ellipsoidRadius := centers[i*4+3]
		if ellipsoidRadius < 0 {
			continue
		}
		centerX, centerY, centerZ := centers[i*4], centers[i*4+1], centers[i*4+2]
		startX := max(int(math.Floor(centerX-ellipsoidRadius)), minX)
		startY := max(int(math.Floor(centerY-ellipsoidRadius)), minY)
		startZ := max(int(math.Floor(centerZ-ellipsoidRadius)), minZ)
		endX := max(int(math.Floor(centerX+ellipsoidRadius)), startX)
		endY := max(int(math.Floor(centerY+ellipsoidRadius)), startY)
		endZ := max(int(math.Floor(centerZ+ellipsoidRadius)), startZ)
		if startX < covMinX {
			startX = covMinX
		}
		if endX > covMaxX {
			endX = covMaxX
		}
		if startZ < covMinZ {
			startZ = covMinZ
		}
		if endZ > covMaxZ {
			endZ = covMaxZ
		}
		if startY < worldMinY {
			startY = worldMinY
		}
		if endY > worldMaxY {
			endY = worldMaxY
		}
		if startX > endX || startY > endY || startZ > endZ {
			continue
		}
		for x := startX; x <= endX; x++ {
			dx := float64(x) + 0.5 - centerX
			nx := dx / ellipsoidRadius
			nx2 := nx * nx
			if nx2 >= 1 {
				if dx >= 0 {
					break
				}
				continue
			}
			dxBase := x - minX
			inSrcX := x >= srcMinX && x <= srcMaxX
			srcXLocal := x - srcMinX
			for y := startY; y <= endY; y++ {
				dy := float64(y) + 0.5 - centerY
				ny := dy / ellipsoidRadius
				nx2ny2 := nx2 + ny*ny
				if nx2ny2 >= 1 {
					if dy >= 0 {
						break
					}
					continue
				}
				xyBase := dxBase + (y-minY)*sizeX
				yBit := uint32(1) << uint((y-worldMinY)>>4)
				srcDirect := inSrcX && ((world.overlaySecMask[1][1]|world.priorSecMask[1][1])&yBit) == 0
				srcYBase := (y-worldMinY)*256 + srcXLocal
				for z := startZ; z <= endZ; z++ {
					dz := float64(z) + 0.5 - centerZ
					nz := dz / ellipsoidRadius
					if nx2ny2+nz*nz >= 1 {
						if dz >= 0 {
							break
						}
						continue
					}
					index := xyBase + (z-minZ)*strideZ
					if uint(index) >= uint(visitedBits) {
						continue
					}
					wordIdx := index >> 6
					bitMask := uint64(1) << uint(index&63)
					if visited[wordIdx]&bitMask != 0 {
						continue
					}
					visited[wordIdx] |= bitMask
					var currentID uint16
					if srcDirect && z >= srcMinZ && z <= srcMaxZ {
						currentID = srcBlocks[srcYBase+(z-srcMinZ)*16]
					} else {
						currentID = world.BlockIDAt(x, y, z)
					}
					for ti := range configuration.targets {
						target := &configuration.targets[ti]
						if !oreTargetMatchesID(target, currentID) {
							continue
						}
						if !oreTargetPlaceAllowed(random, configuration.discard, world, x, y, z) {
							continue
						}
						if target.stateID != 0 || target.state.Name == "minecraft:air" {
							world.SetBlockID(x, y, z, target.stateID)
						} else {
							world.SetBlock(x, y, z, target.state)
						}
						break
					}
				}
			}
		}
	}
}

func trimTagPrefix(tag string) string {
	return strings.TrimPrefix(tag, "#")
}

// oreFastCommonBlocks 是矿石椭球内占比 >99% 的无属性常见方块。
var oreFastCommonBlocks = [...]string{
	"minecraft:air",
	"minecraft:cave_air",
	"minecraft:water",
	"minecraft:lava",
	"minecraft:stone",
	"minecraft:granite",
	"minecraft:diorite",
	"minecraft:andesite",
	"minecraft:deepslate",
	"minecraft:tuff",
	"minecraft:netherrack",
	"minecraft:basalt",
	"minecraft:blackstone",
	"minecraft:soul_sand",
	"minecraft:soul_soil",
	"minecraft:magma_block",
	"minecraft:glowstone",
	"minecraft:end_stone",
	"minecraft:dirt",
	"minecraft:grass_block",
	"minecraft:gravel",
	"minecraft:sand",
	"minecraft:sandstone",
	"minecraft:clay",
	"minecraft:calcite",
	"minecraft:obsidian",
	"minecraft:bedrock",
	"minecraft:coal_ore",
	"minecraft:iron_ore",
	"minecraft:copper_ore",
	"minecraft:gold_ore",
	"minecraft:redstone_ore",
	"minecraft:lapis_ore",
	"minecraft:diamond_ore",
	"minecraft:emerald_ore",
	"minecraft:deepslate_coal_ore",
	"minecraft:deepslate_iron_ore",
	"minecraft:deepslate_copper_ore",
	"minecraft:deepslate_gold_ore",
	"minecraft:deepslate_redstone_ore",
	"minecraft:deepslate_lapis_ore",
	"minecraft:deepslate_diamond_ore",
	"minecraft:deepslate_emerald_ore",
	"minecraft:nether_quartz_ore",
	"minecraft:nether_gold_ore",
}

var (
	oreFastCommonOnce sync.Once
	oreFastCommonIDs  [len(oreFastCommonBlocks)]uint16
)

func initOreFastCommonIDs() {
	oreFastCommonOnce.Do(func() {
		for i, name := range oreFastCommonBlocks {
			oreFastCommonIDs[i] = internBlock(SurfaceBlock{Name: name})
		}
	})
}

func computeOreFastTagMask(tag string) (matchMask, knownMask [2]uint64) {
	initOreFastCommonIDs()
	for i, name := range oreFastCommonBlocks {
		id := oreFastCommonIDs[i]
		if id >= 128 {
			continue
		}
		word := id >> 6
		bit := uint64(1) << (id & 63)
		knownMask[word] |= bit
		if registry.BlockNameInTag(tag, name) {
			matchMask[word] |= bit
		}
	}
	return matchMask, knownMask
}

func oreTargetMatchesID(target *oreTarget, id uint16) bool {
	if target.tag != "" {
		if id < 128 {
			word := id >> 6
			bit := uint64(1) << (id & 63)
			if (target.fastKnownMask[word] & bit) != 0 {
				return (target.fastTagMask[word] & bit) != 0
			}
		}
		tag := target.tag
		if len(tag) > 0 && tag[0] == '#' {
			tag = tag[1:]
		}
		return registry.BlockNameInTag(tag, SurfaceBlockByID(id).Name)
	}
	if target.block == "" {
		return true
	}
	if target.blockID != 0 && id == target.blockID {
		return true
	}
	return target.block == SurfaceBlockByID(id).Name
}

// oreTargetMatches 判断 OreConfiguration.TargetBlockState.target 的
// tag_match/block_match 谓词。
func (r *Router) oreTargetMatches(target oreTarget, block SurfaceBlock) bool {
	if target.tag != "" {
		return registry.BlockNameInTag(strings.TrimPrefix(target.tag, "#"), block.Name)
	}
	return target.block == "" || qualify(target.block) == block.Name
}

// oreTargetPlaceAllowed 复刻 OreFeature.canPlaceOre：
//
//	if (!target.test(state)) return false;
//	if (discard <= 0) return true;
//	if (discard >= 1) return !isAdjacentToAir(pos);
//	if (random.nextFloat() >= discard) return true;
//	return !isAdjacentToAir(pos);
//
// 关键点：discard 落在 (0,1) 时每个匹配目标谓词的方块都会无条件消耗一次
// nextFloat；空气判定检查六邻域是否存在空气（air/cave_air/void_air）。
func oreTargetPlaceAllowed(random *legacyRandom, discard float32, world *featureWorld, x, y, z int) bool {
	if discard <= 0 {
		return true
	}
	if discard >= 1 {
		return !world.HasAirExposure(x, y, z)
	}
	if random.nextFloat() >= discard {
		return true
	}
	return !world.HasAirExposure(x, y, z)
}

func (w *featureWorld) HasAirExposure(x, y, z int) bool {
	if src := w.source; src != nil {
		lx := x - src.MinX
		lz := z - src.MinZ
		ly := y - src.MinY
		if uint(lx-1) < 14 && uint(lz-1) < 14 && uint(ly-1) < uint(src.Height-2) {
			dirty := w.overlaySecMask[1][1] | w.priorSecMask[1][1]
			yMask := (uint32(1) << uint((ly-1)>>4)) | (uint32(1) << uint(ly>>4)) | (uint32(1) << uint((ly+1)>>4))
			if dirty&yMask == 0 {
				blocks := src.blocks
				idx := ly*256 + lz*16 + lx
				return r1603IsAirID(blocks[idx+1]) ||
					r1603IsAirID(blocks[idx-1]) ||
					r1603IsAirID(blocks[idx+256]) ||
					r1603IsAirID(blocks[idx-256]) ||
					r1603IsAirID(blocks[idx+16]) ||
					r1603IsAirID(blocks[idx-16])
			}
		}
	}
	if w.InRange(x+1, y, z) {
		if id := w.BlockIDAt(x+1, y, z); r1603IsAirID(id) {
			return true
		}
	}
	if w.InRange(x-1, y, z) {
		if id := w.BlockIDAt(x-1, y, z); r1603IsAirID(id) {
			return true
		}
	}
	if w.InRange(x, y+1, z) {
		if id := w.BlockIDAt(x, y+1, z); r1603IsAirID(id) {
			return true
		}
	}
	if w.InRange(x, y-1, z) {
		if id := w.BlockIDAt(x, y-1, z); r1603IsAirID(id) {
			return true
		}
	}
	if w.InRange(x, y, z+1) {
		if id := w.BlockIDAt(x, y, z+1); r1603IsAirID(id) {
			return true
		}
	}
	if w.InRange(x, y, z-1) {
		if id := w.BlockIDAt(x, y, z-1); r1603IsAirID(id) {
			return true
		}
	}
	return false
}

// mthSinTable 复刻 Mth.SIN：SIN[i] = (float)Math.sin(i / 10430.378350470453)。
var mthSinTable = func() [65536]float32 {
	var table [65536]float32
	for i := range table {
		table[i] = float32(math.Sin(float64(i) / 10430.378350470453))
	}
	return table
}()

// mthSin 复刻 Mth.sin(double) 的 16 位索引查表语义。
func mthSin(value float64) float32 {
	index := int(int64(value*10430.378350470453) & 0xFFFF)
	return mthSinTable[index]
}
