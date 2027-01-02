//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"sync"

	"gmcs/internal/registry"
)

// 本文件移植 1.21.11 中几个最常用的复杂树木放置器：
// ForkingTrunkPlacer + AcaciaFoliagePlacer、FancyTrunkPlacer +
// FancyFoliagePlacer、DarkOakTrunkPlacer + DarkOakFoliagePlacer。
//
// 原版 TreeFeature 的顺序是：height → foliageHeight → foliageRadius →
// placeTrunk（会消耗随机数并返回树冠挂点）→ 每个挂点 createFoliage。
// 旧实现把树叶放在 trunk 之后并按自己的顺序消费随机数，复杂树形会系统性偏移；
// 这里按原版顺序实现，同时保留原实现作为其他 placer 的回退。

type treeAttachment struct {
	x, y, z      int
	radiusOffset int
	doubleTrunk  bool
}

type treeFoliageCoords struct {
	attachment treeAttachment
	branchBase int
}

func (r *Router) placeForkingTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
		return
	}
	height = freeHeight
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z)
	var attachBuf [2]treeAttachment
	attachments := attachBuf[:0]
	direction := randomHorizontalDirection(random)
	branchHeight := height - random.nextIntBounded(4) - 1
	branchSteps := 3 - random.nextIntBounded(3)
	bx, bz := x, z
	top := 0
	hasTop := false
	for step := 0; step < height; step++ {
		by := y + step
		if step >= branchHeight && branchSteps > 0 {
			bx += direction[0]
			bz += direction[1]
			branchSteps--
		}
		if r.placeTreeLog(chunk, world, configuration, random, bx, by, bz) {
			top = by + 1
			hasTop = true
		}
	}
	if hasTop {
		attachments = append(attachments, treeAttachment{x: bx, y: top, z: bz, radiusOffset: 1})
	}
	bx, bz = x, z
	secondDirection := randomHorizontalDirection(random)
	if secondDirection != direction {
		secondHeight := branchHeight - random.nextIntBounded(2) - 1
		secondSteps := 1 + random.nextIntBounded(3)
		top = 0
		hasTop = false
		for stepY := secondHeight; stepY < height && secondSteps > 0; stepY, secondSteps = stepY+1, secondSteps-1 {
			if stepY < 1 {
				continue
			}
			bx += secondDirection[0]
			bz += secondDirection[1]
			if r.placeTreeLog(chunk, world, configuration, random, bx, y+stepY, bz) {
				top = y + stepY + 1
				hasTop = true
			}
		}
		if hasTop {
			attachments = append(attachments, treeAttachment{x: bx, y: top, z: bz})
		}
	}
	var leavesBuf [64]featurePosition
	leaves := leavesBuf[:0]
	for _, attachment := range attachments {
		r.placeAcaciaFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeFancyTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
		return
	}
	height = freeHeight
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z)
	trunkHeight := height + 2
	top := y + int(math.Floor(float64(trunkHeight)*0.618))
	clusterCount := int(math.Max(1, math.Floor(1.382+math.Pow(float64(trunkHeight)/13.0, 2.0))))
	if clusterCount < 1 {
		clusterCount = 1
	}
	var coordsBuf [16]treeFoliageCoords
	coords := coordsBuf[:0]
	coords = append(coords, treeFoliageCoords{
		attachment: treeAttachment{x: x, y: y + trunkHeight - 5, z: z},
		branchBase: top,
	})
	for current := trunkHeight - 5; current >= 0; current-- {
		shape := fancyTreeShape(trunkHeight, current)
		if shape < 0 {
			continue
		}
		for attempt := 0; attempt < clusterCount; attempt++ {
			spread := shape * (float64(random.nextFloat()) + 0.328)
			angle := float64(random.nextFloat()*2.0) * math.Pi
			px := x + int(math.Floor(spread*math.Sin(angle)+0.5))
			pz := z + int(math.Floor(spread*math.Cos(angle)+0.5))
			py := y + current - 1
			destination := [3]int{px, py + 5, pz}
			if !r.fancyLimb(chunk, world, configuration, random, [3]int{px, py, pz}, destination, false) {
				continue
			}
			dx := x - px
			dz := z - pz
			branchY := float64(py) - math.Sqrt(float64(dx*dx+dz*dz))*0.381
			baseY := int(math.Floor(branchY))
			if branchY > float64(top) {
				baseY = top
			}
			if !r.fancyLimb(chunk, world, configuration, random, [3]int{x, baseY, z}, [3]int{px, py, pz}, false) {
				continue
			}
			coords = append(coords, treeFoliageCoords{
				attachment: treeAttachment{x: px, y: py, z: pz},
				branchBase: baseY,
			})
		}
	}
	_ = r.fancyLimb(chunk, world, configuration, random, [3]int{x, y, z}, [3]int{x, top, z}, true)
	for _, coordinate := range coords {
		if coordinate.branchBase == coordinate.attachment.y && x == coordinate.attachment.x && z == coordinate.attachment.z {
			continue
		}
		if !fancyTrimBranches(trunkHeight, coordinate.branchBase-y) {
			continue
		}
		_ = r.fancyLimb(chunk, world, configuration, random, [3]int{x, coordinate.branchBase, z}, [3]int{coordinate.attachment.x, coordinate.attachment.y, coordinate.attachment.z}, true)
	}
	var leavesBuf [96]featurePosition
	leaves := leavesBuf[:0]
	for _, coordinate := range coords {
		if !fancyTrimBranches(trunkHeight, coordinate.branchBase-y) {
			continue
		}
		r.placeFancyFoliage(chunk, world, random, configuration, coordinate.attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeDarkOakTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
		return
	}
	height = freeHeight
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z)
	r.setTreeDirt(chunk, world, configuration, random, x+1, y-1, z)
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z+1)
	r.setTreeDirt(chunk, world, configuration, random, x+1, y-1, z+1)
	direction := randomHorizontalDirection(random)
	branchHeight := height - random.nextIntBounded(4)
	branchSteps := 2 - random.nextIntBounded(3)
	bx, bz := x, z
	topY := y + height - 1
	for step := 0; step < height; step++ {
		by := y + step
		if step >= branchHeight && branchSteps > 0 {
			bx += direction[0]
			bz += direction[1]
			branchSteps--
		}
		block := treeViewBlockAt(chunk, world, bx, by, bz)
		if !block.IsAir() && !registry.BlockNameInTag("minecraft:leaves", block.Name) {
			continue
		}
		r.placeTreeLog(chunk, world, configuration, random, bx, by, bz)
		r.placeTreeLog(chunk, world, configuration, random, bx+1, by, bz)
		r.placeTreeLog(chunk, world, configuration, random, bx, by, bz+1)
		r.placeTreeLog(chunk, world, configuration, random, bx+1, by, bz+1)
	}
	var attachBuf [16]treeAttachment
	attachments := append(attachBuf[:0], treeAttachment{x: bx, y: topY, z: bz, doubleTrunk: true})
	for dx := -1; dx <= 2; dx++ {
		for dz := -1; dz <= 2; dz++ {
			if dx >= 0 && dx <= 1 && dz >= 0 && dz <= 1 {
				continue
			}
			if random.nextIntBounded(3) > 0 {
				continue
			}
			length := random.nextIntBounded(3) + 2
			for n := 0; n < length; n++ {
				r.placeTreeLog(chunk, world, configuration, random, x+dx, topY-n-1, z+dz)
			}
			attachments = append(attachments, treeAttachment{x: x + dx, y: topY, z: z + dz})
		}
	}
	var leavesBuf [96]featurePosition
	leaves := leavesBuf[:0]
	for _, attachment := range attachments {
		r.placeDarkOakFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

// treeIsFree 对应 TrunkPlacer.isFree：空气/#replaceable_by_trees/#logs 均可穿越。
func treeIsFree(block SurfaceBlock) bool {
	// 原版 TreeFeature.isFree / TrunkPlacer.canPlace（ezj.d）只接受空气或
	// BlockTags.REPLACEABLE_BY_TREES；原木不在此标签内，不能穿过已有原木。
	return treeReplaceableByTrees(block)
}

// treeFits 对应 TreeFeature.getFreeHeight + min_clipped_height 检查。
// 返回裁剪后的树干高度与是否可放置；调用方必须用返回高度继续 placeTrunk。
func (r *Router) treeFits(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, x, y, z, height int) (int, bool) {
	if height <= 0 || y < chunk.MinY+1 || y+height+1 > chunk.MinY+chunk.Height {
		return 0, false
	}
	for checkY := 0; checkY <= height+1; checkY++ {
		radius := treeMinimumWidth(configuration, height, checkY)
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				block := treeViewBlockAt(chunk, world, x+dx, y+checkY, z+dz)
				if treeTrunkIsFree(configuration, block) && (configuration.ignoreVines || block.Name != "minecraft:vine") {
					continue
				}
				freeHeight := checkY - 2
				if freeHeight < height && (!configuration.minClippedHeightSet || freeHeight < configuration.minClippedHeight) {
					return 0, false
				}
				return freeHeight, true
			}
		}
	}
	return height, true
}

var defaultDirtBlock = SurfaceBlock{Name: "minecraft:dirt"}

func (r *Router) setTreeDirt(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, random *legacyRandom, x, y, z int) {
	current := treeViewBlockAt(chunk, world, x, y, z)
	// TrunkPlacer.placeDirt（fdk.a）：force_dirt 为非 #dirt 方块，或是
	// grass_block/mycelium；其余 #dirt（dirt/podzol/coarse/rooted/mud 等）
	// 保持原方块但仍记录写入位置。
	isDirt := registry.BlockNameInTag("minecraft:dirt", current.Name) &&
		current.Name != "minecraft:grass_block" && current.Name != "minecraft:mycelium"
	if configuration.forceDirt || !isDirt {
		dirt := configuration.dirt
		if configuration.hasDirtProvider {
			dirt = configuration.dirtProvider.sampleAt(random, x, y, z)
		} else if !configuration.hasDirt || dirt.Name == "" {
			dirt = defaultDirtBlock
		}
		setTreeBlock(chunk, world, x, y, z, dirt)
		r.treeRoots = append(r.treeRoots, featurePosition{x: x, y: y, z: z})
	}
}

// treeLeafCanReplace 是 FoliagePlacer 的置叶谓词：只允许空气或树叶，
// 不能像树干/树根那样替换草、花、水等 replaceable_by_trees 方块。
func treeLeafCanReplace(block SurfaceBlock) bool {
	// 原版 FoliagePlacer.placeLeavesRow → fbo.a：
	// 1) 若已有方块带 persistent=false（自然树叶），直接跳过，不覆盖；
	// 2) 否则要求 isAir() 或属于 #minecraft:replaceable_by_trees（含草/藤等）。
	if block.Properties["persistent"] == "false" {
		return false
	}
	return treeReplaceableByTrees(block)
}

// treeReplaceableByTrees 对应原版 BlockTags.REPLACEABLE_BY_TREES；
// 直接查询官方导出的方块标签，避免手工列表遗漏/多出条目。
func treeReplaceableByTrees(block SurfaceBlock) bool {
	if block.IsAir() || block.Name == "" {
		return true
	}
	return registry.BlockNameInTag("minecraft:replaceable_by_trees", block.Name)
}

func treeCanReplace(block SurfaceBlock) bool {
	if isLeafBlock(block.Name) {
		// 原版 TreeFeature.validTreePos 允许树叶（含其他树种）被树冠覆盖。
		return true
	}
	switch block.Name {
	case "", "minecraft:air", "minecraft:short_grass", "minecraft:tall_grass", "minecraft:fern", "minecraft:large_fern",
		"minecraft:dead_bush", "minecraft:dandelion", "minecraft:poppy", "minecraft:azure_bluet", "minecraft:oxeye_daisy", "minecraft:cornflower", "minecraft:lily_of_the_valley",
		"minecraft:blue_orchid", "minecraft:allium", "minecraft:white_tulip", "minecraft:orange_tulip",
		"minecraft:pink_tulip", "minecraft:red_tulip", "minecraft:snow", "minecraft:vine", "minecraft:water":
		return true
	}
	return false
}

func (r *Router) placeTreeLog(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, random *legacyRandom, x, y, z int) bool {
	current := treeViewBlockAt(chunk, world, x, y, z)
	if !treeReplaceableByTrees(current) {
		return false
	}
	trunk := configuration.trunk
	if configuration.hasTrunkProvider {
		trunk = configuration.trunkProvider.sampleAt(random, x, y, z)
	}
	setTreeBlock(chunk, world, x, y, z, trunk)
	r.treeLogs = append(r.treeLogs, featurePosition{x: x, y: y, z: z})
	return true
}

var (
	logAxisXProps = map[string]string{"axis": "x"}
	logAxisYProps = map[string]string{"axis": "y"}
	logAxisZProps = map[string]string{"axis": "z"}
)

func (r *Router) placeTreeLogAxis(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, random *legacyRandom, x, y, z int, axis string) bool {
	current := treeViewBlockAt(chunk, world, x, y, z)
	if !treeReplaceableByTrees(current) {
		return false
	}
	trunk := configuration.trunk
	if configuration.hasTrunkProvider {
		trunk = configuration.trunkProvider.sampleAt(random, x, y, z)
	}
	if axis != "" && isLogSurfaceName(trunk.Name) {
		if trunk.Properties["axis"] != axis {
			if len(trunk.Properties) == 0 || (len(trunk.Properties) == 1 && trunk.Properties["axis"] != "") {
				switch axis {
				case "x":
					trunk.Properties = logAxisXProps
				case "y":
					trunk.Properties = logAxisYProps
				case "z":
					trunk.Properties = logAxisZProps
				default:
					trunk.Properties = map[string]string{"axis": axis}
				}
			} else {
				props := make(map[string]string, len(trunk.Properties)+1)
				for k, v := range trunk.Properties {
					props[k] = v
				}
				props["axis"] = axis
				trunk.Properties = props
			}
		}
	}
	setTreeBlock(chunk, world, x, y, z, trunk)
	r.treeLogs = append(r.treeLogs, featurePosition{x: x, y: y, z: z})
	return true
}

func randomHorizontalDirection(random *legacyRandom) [2]int {
	directions := [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	return directions[random.nextIntBounded(4)]
}

func fancyTreeShape(height, current int) float64 {
	if float32(current) < float32(height)*0.3 {
		return -1
	}
	half := float32(height) / 2
	distance := half - float32(current)
	var radius float32
	if distance == 0 {
		radius = half
	} else if float32(math.Abs(float64(distance))) >= half {
		return 0
	} else {
		radius = float32(math.Sqrt(float64(half*half - distance*distance)))
	}
	return float64(radius * 0.5)
}

func fancyTrimBranches(height, branchBase int) bool {
	return float64(branchBase) >= float64(height)*0.2
}

func (r *Router) fancyLimb(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, random *legacyRandom, from, to [3]int, place bool) bool {
	if !place && from == to {
		return true
	}
	dx, dy, dz := to[0]-from[0], to[1]-from[1], to[2]-from[2]
	steps := max(absInt(dx), max(absInt(dy), absInt(dz)))
	if steps == 0 {
		return true
	}
	for step := 0; step <= steps; step++ {
		x := from[0] + int(math.Floor(float64(float32(0.5)+float32(step)*float32(dx)/float32(steps))))
		y := from[1] + int(math.Floor(float64(float32(0.5)+float32(step)*float32(dy)/float32(steps))))
		z := from[2] + int(math.Floor(float64(float32(0.5)+float32(step)*float32(dz)/float32(steps))))
		if place {
			axis := "y"
			adx, adz := absInt(x-from[0]), absInt(z-from[2])
			if adx > 0 || adz > 0 {
				if adx >= adz {
					axis = "x"
				} else {
					axis = "z"
				}
			}
			r.placeTreeLogAxis(chunk, world, configuration, random, x, y, z, axis)
			continue
		}
		if !treeIsFree(treeViewBlockAt(chunk, world, x, y, z)) {
			return false
		}
	}
	return true
}

func (r *Router) placeAcaciaFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	baseY := attachment.y + offset
	row := func(rowRadius, yOffset int) {
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, baseY+yOffset, attachment.z, rowRadius, leaves, func(dx, dz int) bool {
			if yOffset == 0 {
				return (dx > 1 || dz > 1) && dx != 0 && dz != 0
			}
			return dx == rowRadius && dz == rowRadius && rowRadius > 0
		})
	}
	row(radius+attachment.radiusOffset, -1-foliageHeight)
	row(radius-1, -foliageHeight)
	row(radius+attachment.radiusOffset-1, 0)
}

func (r *Router) placeFancyFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	// 原版 FoliagePlacer.createFoliage 对每个 attachment 单独采样 offset
	// （在 placeTrunk 之后），不能把所有挂点共用一个 offset。
	offset := configuration.foliageOffset.sample(random)
	baseY := attachment.y + offset
	for dy := 0; dy >= -foliageHeight; dy-- {
		rowRadius := radius
		if dy != 0 && dy != -foliageHeight {
			rowRadius++
		}
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, baseY+dy, attachment.z, rowRadius, leaves, func(dx, dz int) bool {
			// FancyFoliagePlacer.shouldSkipLocation 先经过 fbo.b 的 abs，
			// 再计算 Mth.square(abs(dx)+0.5)+Mth.square(abs(dz)+0.5)。
			// 不能 floor，也不能直接使用有符号半格坐标。
			x := float64(absInt(dx)) + 0.5
			z := float64(absInt(dz)) + 0.5
			return x*x+z*z > float64(rowRadius*rowRadius)
		})
	}
}

func (r *Router) placeTreeLeavesRowRaw(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, baseX, baseY, baseZ, radius int, leaves *[]featurePosition, skip func(dx, dz int) bool) {
	extra := 0
	if attachment.doubleTrunk {
		extra = 1
	}
	for dx := -radius; dx <= radius+extra; dx++ {
		for dz := -radius; dz <= radius+extra; dz++ {
			if skip != nil && skip(dx, dz) {
				continue
			}
			x, y, z := baseX+dx, baseY, baseZ+dz
			if !treeLeafCanReplace(treeViewBlockAt(chunk, world, x, y, z)) {
				continue
			}
			leaf := configuration.leaves
			if configuration.hasFoliageProvider {
				leaf = configuration.foliageProvider.sampleAt(random, x, y, z)
			}
			setTreeBlock(chunk, world, x, y, z, leaf)
			*leaves = append(*leaves, featurePosition{x: x, y: y, z: z})
		}
	}
}

func (r *Router) placeDarkOakFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	_ = configuration.foliageOffset.sample(random)
	row := func(rowRadius, yOffset int, doubleTrunk bool) {
		skip := func(dx, dz int) bool {
			if yOffset == 0 && doubleTrunk {
				if (dx == -rowRadius || dx >= rowRadius) && (dz == -rowRadius || dz >= rowRadius) {
					return true
				}
			}
			ax, az := dx, dz
			if doubleTrunk {
				ax = min(absInt(dx), absInt(dx-1))
				az = min(absInt(dz), absInt(dz-1))
			} else {
				ax, az = absInt(dx), absInt(dz)
			}
			if yOffset == -1 && !doubleTrunk {
				return ax == rowRadius && az == rowRadius
			}
			if yOffset == 1 {
				return ax+az > rowRadius*2-2
			}
			return false
		}
		r.placeTreeLeavesRowRaw(chunk, world, random, configuration, attachment, attachment.x, attachment.y+yOffset, attachment.z, rowRadius, leaves, skip)
	}
	if attachment.doubleTrunk {
		row(radius+2, -1, true)
		row(radius+3, 0, true)
		row(radius+2, 1, true)
		if random.nextBoolean() {
			row(radius, 2, true)
		}
	} else {
		row(radius+2, -1, false)
		row(radius+1, 0, false)
	}
}

func (r *Router) placeTreeLeavesRow(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, baseX, baseY, baseZ, radius int, leaves *[]featurePosition, skip func(dx, dz int) bool) {
	extra := 0
	if attachment.doubleTrunk {
		extra = 1
	}
	for dx := -radius; dx <= radius+extra; dx++ {
		for dz := -radius; dz <= radius+extra; dz++ {
			// 原版 FoliagePlacer.placeLeavesRow → shouldSkipLocation 传入的
			// 是绝对值坐标：普通树 abs(dx)/abs(dz)，双格树干取距离 2×2
			// 树干最近距离 min(abs(dx), abs(dx-1))。旧实现普通树干不取
			// abs，导致 BlobFoliagePlacer 只对 (+,+) 角点做随机跳过，其余
			// 三角全部保留，树叶形状与官方系统性不一致。
			signedX, signedZ := absInt(dx), absInt(dz)
			if attachment.doubleTrunk {
				signedX = min(absInt(dx), absInt(dx-1))
				signedZ = min(absInt(dz), absInt(dz-1))
			}
			if skip != nil && skip(signedX, signedZ) {
				continue
			}
			x, y, z := baseX+dx, baseY, baseZ+dz
			var target SurfaceBlock
			if world != nil {
				target = world.BlockAt(x, y, z)
			} else {
				target = chunk.BlockAt(x, y, z)
			}
			if !treeLeafCanReplace(target) {
				continue
			}
			leaf := configuration.leaves
			if configuration.hasFoliageProvider {
				leaf = configuration.foliageProvider.sampleAt(random, x, y, z)
			}
			setTreeBlock(chunk, world, x, y, z, leaf)
			*leaves = append(*leaves, featurePosition{x: x, y: y, z: z})
		}
	}
}

func (r *Router) placeGiantTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
		return
	}
	height = freeHeight
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z)
	r.setTreeDirt(chunk, world, configuration, random, x+1, y-1, z)
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z+1)
	r.setTreeDirt(chunk, world, configuration, random, x+1, y-1, z+1)
	for step := 0; step < height; step++ {
		r.placeTreeLog(chunk, world, configuration, random, x, y+step, z)
		if step >= height-1 {
			continue
		}
		r.placeTreeLog(chunk, world, configuration, random, x+1, y+step, z)
		r.placeTreeLog(chunk, world, configuration, random, x+1, y+step, z+1)
		r.placeTreeLog(chunk, world, configuration, random, x, y+step, z+1)
	}
	attachment := treeAttachment{x: x, y: y + height, z: z, doubleTrunk: true}
	var leavesBuf [128]featurePosition
	leaves := leavesBuf[:0]
	r.placeMegaPineFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeMegaJungleTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
		return
	}
	height = freeHeight
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z)
	r.setTreeDirt(chunk, world, configuration, random, x+1, y-1, z)
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z+1)
	r.setTreeDirt(chunk, world, configuration, random, x+1, y-1, z+1)
	for step := 0; step < height; step++ {
		r.placeTreeLog(chunk, world, configuration, random, x, y+step, z)
		if step >= height-1 {
			continue
		}
		r.placeTreeLog(chunk, world, configuration, random, x+1, y+step, z)
		r.placeTreeLog(chunk, world, configuration, random, x+1, y+step, z+1)
		r.placeTreeLog(chunk, world, configuration, random, x, y+step, z+1)
	}
	var attachBuf [8]treeAttachment
	attachments := append(attachBuf[:0], treeAttachment{x: x, y: y + height, z: z, doubleTrunk: true})
	for current := height - 2 - random.nextIntBounded(4); current > height/2; current -= 2 + random.nextIntBounded(4) {
		angle := random.nextFloat() * (float32(math.Pi) * 2)
		dx, dz := 0, 0
		for step := 0; step < 5; step++ {
			dx = int(float32(1.5) + float32(mthCos(float64(angle)))*float32(step))
			dz = int(float32(1.5) + float32(mthSin(float64(angle)))*float32(step))
			r.placeTreeLog(chunk, world, configuration, random, x+dx, y+current-3+step/2, z+dz)
		}
		attachments = append(attachments, treeAttachment{x: x + dx, y: y + current, z: z + dz, radiusOffset: -2})
	}
	var leavesBuf [128]featurePosition
	leaves := leavesBuf[:0]
	for _, attachment := range attachments {
		r.placeMegaJungleFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func blockMatchesTagOrList(block SurfaceBlock, tag string, list []string) bool {
	if tag != "" && registry.BlockNameInTag(tag, block.Name) {
		return true
	}
	for _, name := range list {
		if block.Name == name {
			return true
		}
	}
	return false
}

func treeTrunkIsFree(configuration treeConfiguration, block SurfaceBlock) bool {
	if treeIsFree(block) {
		return true
	}
	return blockMatchesTagOrList(block, configuration.trunkCanGrowThroughTag, configuration.trunkCanGrowThroughList)
}

func (r *Router) placeUpwardsTreeLog(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, random *legacyRandom, x, y, z int) bool {
	current := treeViewBlockAt(chunk, world, x, y, z)
	if !treeTrunkIsFree(configuration, current) {
		return false
	}
	trunk := configuration.trunk
	if configuration.hasTrunkProvider {
		trunk = configuration.trunkProvider.sampleAt(random, x, y, z)
	}
	setTreeBlock(chunk, world, x, y, z, trunk)
	r.treeLogs = append(r.treeLogs, featurePosition{x: x, y: y, z: z})
	return true
}

var (
	r1404WaterloggedTrueProps  = map[string]string{"waterlogged": "true"}
	r1404WaterloggedFalseProps = map[string]string{"waterlogged": "false"}
)

func withWaterloggedIfWater(existing, state SurfaceBlock) SurfaceBlock {
	if _, hasProp := state.Properties["waterlogged"]; !hasProp {
		return state
	}
	waterlogged := "false"
	if existing.IsWater() || existing.Properties["waterlogged"] == "true" {
		waterlogged = "true"
	}
	if state.Properties["waterlogged"] == waterlogged {
		return state
	}
	if len(state.Properties) == 1 {
		if waterlogged == "true" {
			state.Properties = r1404WaterloggedTrueProps
		} else {
			state.Properties = r1404WaterloggedFalseProps
		}
		return state
	}
	props := make(map[string]string, len(state.Properties))
	for k, v := range state.Properties {
		props[k] = v
	}
	props["waterlogged"] = waterlogged
	state.Properties = props
	return state
}

// placeMangroveRoots 按原版 1.21.11 MangroveRootPlacer.placeRoots 逐行实现：
//   - 检查 origin..trunkOrigin-1 竖柱均可放置树根；
//   - 按 Direction.Plane.HORIZONTAL 顺序 (NORTH, EAST, SOUTH, WEST) 递归模拟树根；
//   - 任一方向超过 maxRootLength 时中止整棵红树生成；
//   - 写入 muddy_mangrove_roots / mangrove_roots（含 waterlogged）与顶部 moss_carpet。
func (r *Router) placeMangroveRoots(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, cfg *mangroveRootConfiguration, originX, originY, originZ, trunkY int) bool {
	canPlaceRoot := func(px, py, pz int) bool {
		b := treeViewBlockAt(chunk, world, px, py, pz)
		return treeReplaceableByTrees(b) || blockMatchesTagOrList(b, cfg.canGrowThroughTag, cfg.canGrowThroughList)
	}
	for cy := originY; cy < trunkY; cy++ {
		if !canPlaceRoot(originX, cy, originZ) {
			return false
		}
	}
	var rootBuf [32][3]int
	rootPositions := append(rootBuf[:0], [3]int{originX, trunkY - 1, originZ})

	potentialRootPositions := func(px, py, pz, dx, dz int) ([2][3]int, int) {
		below := [3]int{px, py - 1, pz}
		nextTo := [3]int{px + dx, py, pz + dz}
		width := absInt(px-originX) + absInt(py-trunkY) + absInt(pz-originZ)
		if width > cfg.maxRootWidth-3 && width <= cfg.maxRootWidth {
			if random.nextFloat() < cfg.randomSkewChance {
				return [2][3]int{below, {nextTo[0], nextTo[1] - 1, nextTo[2]}}, 2
			}
			return [2][3]int{below}, 1
		}
		if width > cfg.maxRootWidth {
			return [2][3]int{below}, 1
		}
		if random.nextFloat() < cfg.randomSkewChance {
			return [2][3]int{below}, 1
		}
		if random.nextBoolean() {
			return [2][3]int{nextTo}, 1
		}
		return [2][3]int{below}, 1
	}

	var simulateRoots func(px, py, pz, dx, dz int, out *[][3]int, layer int) bool
	simulateRoots = func(px, py, pz, dx, dz int, out *[][3]int, layer int) bool {
		if layer == cfg.maxRootLength || len(*out) > cfg.maxRootLength {
			return false
		}
		potentials, nPot := potentialRootPositions(px, py, pz, dx, dz)
		for i := 0; i < nPot; i++ {
			pos := potentials[i]
			if canPlaceRoot(pos[0], pos[1], pos[2]) {
				*out = append(*out, pos)
				if !simulateRoots(pos[0], pos[1], pos[2], dx, dz, out, layer+1) {
					return false
				}
			}
		}
		return true
	}

	// Direction.Plane.HORIZONTAL 顺序：NORTH, EAST, SOUTH, WEST。
	horizontalDirs := [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	var dirBuf [16][3]int
	for _, dir := range horizontalDirs {
		startPos := [3]int{originX + dir[0], trunkY, originZ + dir[1]}
		dirPositions := dirBuf[:0]
		if !simulateRoots(startPos[0], startPos[1], startPos[2], dir[0], dir[1], &dirPositions, 0) {
			return false
		}
		rootPositions = append(rootPositions, dirPositions...)
		rootPositions = append(rootPositions, startPos)
	}

	for _, rp := range rootPositions {
		rx, ry, rz := rp[0], rp[1], rp[2]
		cur := treeViewBlockAt(chunk, world, rx, ry, rz)
		if blockMatchesTagOrList(cur, cfg.muddyRootsInTag, cfg.muddyRootsInList) {
			muddy := cfg.muddyRootsProvider.sampleAt(random, rx, ry, rz)
			muddy = withWaterloggedIfWater(cur, muddy)
			setTreeBlock(chunk, world, rx, ry, rz, muddy)
			r.treeRoots = append(r.treeRoots, featurePosition{x: rx, y: ry, z: rz})
			continue
		}
		if !canPlaceRoot(rx, ry, rz) {
			continue
		}
		rootState := cfg.rootProvider.sampleAt(random, rx, ry, rz)
		rootState = withWaterloggedIfWater(cur, rootState)
		setTreeBlock(chunk, world, rx, ry, rz, rootState)
		r.treeRoots = append(r.treeRoots, featurePosition{x: rx, y: ry, z: rz})
		if cfg.hasAboveRoot {
			above := treeViewBlockAt(chunk, world, rx, ry+1, rz)
			if random.nextFloat() < cfg.aboveRootChance && above.IsAir() {
				aboveState := cfg.aboveRootProvider.sampleAt(random, rx, ry+1, rz)
				aboveState = withWaterloggedIfWater(above, aboveState)
				setTreeBlock(chunk, world, rx, ry+1, rz, aboveState)
				r.treeRoots = append(r.treeRoots, featurePosition{x: rx, y: ry + 1, z: rz})
			}
		}
	}
	return true
}

func (r *Router) placeUpwardsTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	trunkY := y
	if configuration.rootPlacer != nil {
		trunkY = y + configuration.rootPlacer.trunkOffsetY.sample(random)
	}
	minY := min(y, trunkY)
	maxY := max(y, trunkY) + height + 1
	if minY < chunk.MinY+1 || maxY > chunk.MinY+chunk.Height {
		return
	}
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, trunkY, z, height)
	if !ok {
		return
	}
	height = freeHeight
	if configuration.rootPlacer != nil {
		if !r.placeMangroveRoots(chunk, world, random, configuration.rootPlacer, x, y, z, trunkY) {
			return
		}
	}
	var attachBuf [8]treeAttachment
	attachments := attachBuf[:0]
	for step := 0; step < height; step++ {
		by := trunkY + step
		placed := r.placeUpwardsTreeLog(chunk, world, configuration, random, x, by, z)
		if placed && step < height-1 && random.nextFloat() < configuration.branchProbability {
			direction := randomHorizontalDirection(random)
			length := configuration.extraBranchLength.sample(random)
			start := max(0, length-configuration.extraBranchLength.sample(random)-1)
			steps := configuration.extraBranchSteps.sample(random)
			branchX, branchZ := x, z
			endY := by + start
			for i := start; i < height && steps > 0; i, steps = i+1, steps-1 {
				if i < 1 {
					continue
				}
				targetY := by + i
				endY = targetY
				branchX += direction[0]
				branchZ += direction[1]
				if r.placeUpwardsTreeLog(chunk, world, configuration, random, branchX, targetY, branchZ) {
					endY = targetY + 1
				}
				attachments = append(attachments, treeAttachment{x: branchX, y: targetY, z: branchZ})
			}
			if endY-by > 1 {
				attachments = append(attachments,
					treeAttachment{x: branchX, y: endY, z: branchZ},
					treeAttachment{x: branchX, y: endY - 2, z: branchZ})
			}
		}
		if step == height-1 {
			attachments = append(attachments, treeAttachment{x: x, y: by + 1, z: z})
		}
	}
	var leavesBuf [128]featurePosition
	leaves := leavesBuf[:0]
	for _, attachment := range attachments {
		r.placeRandomSpreadFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, trunkY, z, height, leaves)
}

func (r *Router) placeBendingTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
		return
	}
	height = freeHeight
	direction := randomHorizontalDirection(random)
	top := height - 1
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z)
	bx, bz, by := x, z, y
	var attachBuf [16]treeAttachment
	attachments := attachBuf[:0]
	for step := 0; step <= top; step++ {
		if step+1 >= top+random.nextIntBounded(2) {
			bx += direction[0]
			bz += direction[1]
		}
		if treeReplaceableByTrees(treeViewBlockAt(chunk, world, bx, by, bz)) {
			r.placeTreeLog(chunk, world, configuration, random, bx, by, bz)
		}
		if step >= configuration.minHeightForLeaves {
			attachments = append(attachments, treeAttachment{x: bx, y: by, z: bz})
		}
		by++
	}
	bend := configuration.bendLength.sample(random)
	for step := 0; step <= bend; step++ {
		if treeReplaceableByTrees(treeViewBlockAt(chunk, world, bx, by, bz)) {
			r.placeTreeLog(chunk, world, configuration, random, bx, by, bz)
		}
		attachments = append(attachments, treeAttachment{x: bx, y: by, z: bz})
		bx += direction[0]
		bz += direction[1]
	}
	var leavesBuf [128]featurePosition
	leaves := leavesBuf[:0]
	for _, attachment := range attachments {
		r.placeRandomSpreadFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeCherryTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := r.sampleTreeFoliageHeight(random, configuration, height)
	radius := r.sampleTreeFoliageRadius(random, configuration, height-foliageHeight)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
		return
	}
	height = freeHeight
	// CherryTrunkPlacer.placeTrunk：placeDirt 先于分支起点/数量采样。
	r.setTreeDirt(chunk, world, configuration, random, x, y-1, z)
	firstStart := max(0, height-1+configuration.branchStartProvider.sample(random))
	secondStart := max(0, height-1+configuration.branchSecondStartProvider.sample(random))
	if secondStart >= firstStart {
		secondStart++
	}
	count := configuration.branchCount.sample(random)
	three := count == 3
	two := count >= 2
	mainHeight := firstStart + 1
	if three {
		mainHeight = height
	} else if two {
		mainHeight = max(firstStart, secondStart) + 1
	}
	for step := 0; step < mainHeight; step++ {
		r.placeTreeLog(chunk, world, configuration, random, x, y+step, z)
	}
	var attachBuf [3]treeAttachment
	attachments := attachBuf[:0]
	if three {
		attachments = append(attachments, treeAttachment{x: x, y: y + mainHeight, z: z})
	}
	direction := randomHorizontalDirection(random)
	attachments = append(attachments, r.cherryBranch(chunk, world, random, configuration, x, y, z, height, direction, firstStart, firstStart < mainHeight-1))
	if two {
		attachments = append(attachments, r.cherryBranch(chunk, world, random, configuration, x, y, z, height, [2]int{-direction[0], -direction[1]}, secondStart, secondStart < mainHeight-1))
	}
	var leavesBuf [96]featurePosition
	leaves := leavesBuf[:0]
	for _, attachment := range attachments {
		r.placeCherryFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) cherryBranch(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height int, direction [2]int, start int, short bool) treeAttachment {
	bx, bz, by := x, z, y+start
	endOffset := height - 1 + configuration.branchEndProvider.sample(random)
	extended := short || endOffset < start
	length := configuration.branchHorizontal.sample(random)
	if extended {
		length++
	}
	endX, endZ, endY := x+direction[0]*length, z+direction[1]*length, y+endOffset
	count := 1
	if extended {
		count = 2
	}
	axis := "x"
	if direction[0] == 0 {
		axis = "z"
	}
	for i := 0; i < count; i++ {
		bx += direction[0]
		bz += direction[1]
		r.placeTreeLogAxis(chunk, world, configuration, random, bx, by, bz, axis)
	}
	maxSteps := absInt(endX-bx) + absInt(endY-by) + absInt(endZ-bz)
	for step := 0; step < maxSteps; step++ {
		distance := absInt(endX-bx) + absInt(endY-by) + absInt(endZ-bz)
		if distance == 0 {
			break
		}
		chance := float32(absInt(endY-by)) / float32(distance)
		if random.nextFloat() < chance {
			if endY > by {
				by++
			} else {
				by--
			}
			r.placeTreeLogAxis(chunk, world, configuration, random, bx, by, bz, "y")
		} else {
			bx += direction[0]
			bz += direction[1]
			r.placeTreeLogAxis(chunk, world, configuration, random, bx, by, bz, axis)
		}
	}
	return treeAttachment{x: endX, y: endY + 1, z: endZ}
}

func (r *Router) placeMegaPineFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	if foliageHeight <= 0 {
		foliageHeight = 1
	}
	previous := 0
	baseY := attachment.y
	for y := baseY - foliageHeight + offset; y <= baseY+offset; y++ {
		dy := baseY - y
		baseRadius := radius + attachment.radiusOffset + int(math.Floor(float64(float32(dy)/float32(foliageHeight)*3.5)))
		current := baseRadius
		if dy > 0 && baseRadius == previous && y&1 == 0 {
			current++
		}
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, y, attachment.z, current, leaves, func(dx, dz int) bool {
			return dx+dz >= 7 || dx*dx+dz*dz > current*current
		})
		previous = baseRadius
	}
}

func (r *Router) placeMegaJungleFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	offset := configuration.foliageOffset.sample(random)
	layers := 1 + random.nextIntBounded(2)
	if attachment.doubleTrunk {
		layers = foliageHeight
	}
	for dy := 0; dy <= layers; dy++ {
		yOffset := offset - dy
		current := radius + attachment.radiusOffset + 1 - yOffset
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, attachment.y+yOffset, attachment.z, current, leaves, func(dx, dz int) bool {
			return dx+dz >= 7 || dx*dx+dz*dz > current*current
		})
	}
}

func (r *Router) placeRandomSpreadFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	// FoliagePlacer.createFoliage 无条件为每个 attachment 采样一次 offset；
	// RandomSpreadFoliagePlacer 不使用 offset 值，但仍消耗随机数。
	_ = configuration.foliageOffset.sample(random)
	if radius <= 0 || foliageHeight <= 0 {
		return
	}
	attempts := configuration.leafPlacementAttempts
	if attempts <= 0 {
		attempts = 1
	}
	if attempts > 512 {
		attempts = 512
	}
	for attempt := 0; attempt < attempts; attempt++ {
		dx1, dx2 := random.nextIntBounded(radius), random.nextIntBounded(radius)
		dy1, dy2 := random.nextIntBounded(foliageHeight), random.nextIntBounded(foliageHeight)
		dz1, dz2 := random.nextIntBounded(radius), random.nextIntBounded(radius)
		dx := dx1 - dx2
		dy := dy1 - dy2
		dz := dz1 - dz2
		x, y, z := attachment.x+dx, attachment.y+dy, attachment.z+dz
		// RandomSpreadFoliagePlacer 同样在 WorldGenRegion 上判断能否放叶；
		// 弯曲/向上分枝树冠经常跨区块，必须读取邻区块的已有方块。
		if treeCanReplace(treeViewBlockAt(chunk, world, x, y, z)) {
			setTreeBlock(chunk, world, x, y, z, configuration.leaves)
			*leaves = append(*leaves, featurePosition{x: x, y: y, z: z})
		}
	}
}

var r2103TreeLeafSetPool = sync.Pool{
	New: func() any {
		return make(map[[3]int]struct{}, 256)
	},
}

func (r *Router) placeCherryFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	// CherryFoliagePlacer.createFoliage（fbl）：
	// public FoliagePlacer.createFoliage 先采样 offset（在树干之后、每个
	// attachment 各采样一次），pos = attachment.pos().above(offset)；
	// 再按 radius+attachment.radiusOffset-1 的基准半径放置：
	//   y=foliageHeight-3, foliageHeight-4, foliageHeight-5..0（相对 pos.y）
	// 以及两层带垂挂叶（hanging leaves）的 y=-1/-2 行。
	offset := configuration.foliageOffset.sample(random)
	baseX, baseY, baseZ := attachment.x, attachment.y+offset, attachment.z
	rowBaseRadius := radius + attachment.radiusOffset - 1
	leafSet := r2103TreeLeafSetPool.Get().(map[[3]int]struct{})
	defer func() {
		if len(leafSet) <= 4096 {
			clear(leafSet)
			r2103TreeLeafSetPool.Put(leafSet)
		}
	}()
	for _, p := range *leaves {
		leafSet[[3]int{p.x, p.y, p.z}] = struct{}{}
	}
	placeRow := func(rowRadius, relY int) {
		before := len(*leaves)
		skip := func(dx, dz int) bool {
			if relY == -1 && (absInt(dx) == rowRadius || absInt(dz) == rowRadius) &&
				random.nextFloat() < configuration.cherryWideBottom {
				return true
			}
			corner := absInt(dx) == rowRadius && absInt(dz) == rowRadius
			if rowRadius > 2 {
				return corner || absInt(dx)+absInt(dz) > rowRadius*2-2 &&
					random.nextFloat() < configuration.cherryCorner
			}
			return corner && random.nextFloat() < configuration.cherryCorner
		}
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment,
			baseX, baseY+relY, baseZ, rowRadius, leaves, skip)
		for _, p := range (*leaves)[before:] {
			leafSet[[3]int{p.x, p.y, p.z}] = struct{}{}
		}
	}
	placeHangingRow := func(rowRadius, relY int) {
		placeRow(rowRadius, relY)
		extra := 0
		if attachment.doubleTrunk {
			extra = 1
		}
		// FoliagePlacer.placeLeavesRowWithHangingLeavesBelow
		// Direction.Plane.HORIZONTAL: north,east,south,west。
		dirs := [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
		anchorX, anchorY, anchorZ := baseX, baseY-1, baseZ
		for i, dir := range dirs {
			clockwise := dirs[(i+1)%4]
			sideRadius := rowRadius
			if clockwise[0] > 0 || clockwise[1] > 0 { // AxisDirection.POSITIVE
				sideRadius = rowRadius + extra
			}
			cx, cy, cz := baseX, baseY+relY-1, baseZ
			cx += clockwise[0] * sideRadius
			cz += clockwise[1] * sideRadius
			cx += dir[0] * (-rowRadius)
			cz += dir[1] * (-rowRadius)
			for n := -rowRadius; n < rowRadius+extra; n++ {
				_, hasLeafAbove := leafSet[[3]int{cx, cy + 1, cz}]
				if hasLeafAbove {
					placeHanging := func(hx, hy, hz int, chance float32) {
						if absInt(hx-anchorX)+absInt(hy-anchorY)+absInt(hz-anchorZ) >= 7 {
							return
						}
						if random.nextFloat() > chance {
							return
						}
						if hy < chunk.MinY || hy >= chunk.MinY+chunk.Height {
							return
						}
						var target SurfaceBlock
						if world != nil {
							target = world.BlockAt(hx, hy, hz)
						} else {
							target = chunk.BlockAt(hx, hy, hz)
						}
						if !treeLeafCanReplace(target) {
							return
						}
						setTreeBlock(chunk, world, hx, hy, hz, configuration.leaves)
						*leaves = append(*leaves, featurePosition{x: hx, y: hy, z: hz})
						leafSet[[3]int{hx, hy, hz}] = struct{}{}
					}
					placeHanging(cx, cy, cz, configuration.cherryHanging)
					placeHanging(cx, cy-1, cz, configuration.cherryHangingExt)
				}
				cx += dir[0]
				cz += dir[1]
			}
		}
	}
	placeRow(rowBaseRadius-2, foliageHeight-3)
	placeRow(rowBaseRadius-1, foliageHeight-4)
	for relY := foliageHeight - 5; relY >= 0; relY-- {
		placeRow(rowBaseRadius, relY)
	}
	placeHangingRow(rowBaseRadius, -1)
	placeHangingRow(rowBaseRadius-1, -2)
}
