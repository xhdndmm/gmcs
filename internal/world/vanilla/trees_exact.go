//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "math"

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
	foliageHeight := 0
	radius := configuration.foliageRadius.sample(random)
	offset := configuration.foliageOffset.sample(random)
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	r.setTreeDirt(chunk, world, x, y-1, z)
	attachments := make([]treeAttachment, 0, 2)
	direction := randomHorizontalDirection(random)
	branchHeight := height - random.nextIntBounded(4) - 1
	branchSteps := 3 - random.nextIntBounded(3)
	bx, bz := x, z
	top := y
	for step := 0; step < height; step++ {
		by := y + step
		if step >= branchHeight && branchSteps > 0 {
			bx += direction[0]
			bz += direction[1]
			branchSteps--
		}
		if r.placeTreeLog(chunk, world, configuration, bx, by, bz) {
			top = by + 1
		}
	}
	attachments = append(attachments, treeAttachment{x: bx, y: top, z: bz, radiusOffset: 1})
	bx, bz = x, z
	secondDirection := randomHorizontalDirection(random)
	if secondDirection != direction {
		secondHeight := branchHeight - random.nextIntBounded(2) - 1
		secondSteps := 1 + random.nextIntBounded(3)
		top = y
		for stepY := secondHeight; stepY < height && secondSteps > 0; stepY, secondSteps = stepY+1, secondSteps-1 {
			if stepY < 1 {
				continue
			}
			bx += secondDirection[0]
			bz += secondDirection[1]
			if r.placeTreeLog(chunk, world, configuration, bx, y+stepY, bz) {
				top = y + stepY + 1
			}
		}
		attachments = append(attachments, treeAttachment{x: bx, y: top, z: bz})
	}
	leaves := make([]featurePosition, 0, 64)
	for _, attachment := range attachments {
		r.placeAcaciaFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, offset, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeFancyTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := configuration.foliageHeight
	radius := configuration.foliageRadius.sample(random)
	if foliageHeight <= 0 {
		foliageHeight = 4
	}
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	r.setTreeDirt(chunk, world, x, y-1, z)
	// FancyTrunkPlacer.placeTrunk 的随机流顺序：树干高度是 height+2，
	// 主枝基准点是 floor((height+2)*0.618)。每个有效横向候选只消费两次
	// nextFloat；候选线段的碰撞检查不消费随机数，树枝在候选确定后写入。
	trunkHeight := height + 2
	top := y + int(math.Floor(float64(trunkHeight)*0.618))
	clusterCount := int(math.Min(1, math.Floor(1.382+math.Pow(float64(trunkHeight)/13.0, 2.0))))
	if clusterCount < 1 {
		clusterCount = 1
	}
	coords := make([]treeFoliageCoords, 0, 16)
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
			angle := float64(random.nextFloat()*2) * math.Pi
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
			baseY := int(branchY)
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
	leaves := make([]featurePosition, 0, 96)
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
	foliageHeight := 4
	radius := configuration.foliageRadius.sample(random)
	offset := configuration.foliageOffset.sample(random)
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	for dx := 0; dx < 2; dx++ {
		for dz := 0; dz < 2; dz++ {
			r.setTreeDirt(chunk, world, x+dx, y-1, z+dz)
		}
	}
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
		for dx := 0; dx < 2; dx++ {
			for dz := 0; dz < 2; dz++ {
				if r.placeTreeLog(chunk, world, configuration, bx+dx, by, bz+dz) {
					// 原版这里只检查 isAirOrLeaves，不处理返回值。
				}
			}
		}
	}
	attachments := []treeAttachment{{x: bx, y: topY, z: bz, doubleTrunk: true}}
	for dx := -1; dx <= 2; dx++ {
		for dz := -1; dz <= 2; dz++ {
			if (dx >= 0 && dx <= 1 && dz >= 0 && dz <= 1) || random.nextIntBounded(3) == 0 {
				length := random.nextIntBounded(3) + 2
				for n := 0; n < length; n++ {
					r.placeTreeLog(chunk, world, configuration, x+dx, topY-n-1, z+dz)
				}
				attachments = append(attachments, treeAttachment{x: x + dx, y: topY, z: z + dz})
			}
		}
	}
	leaves := make([]featurePosition, 0, 96)
	for _, attachment := range attachments {
		r.placeDarkOakFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, offset, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) treeFits(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, x, y, z, height int) bool {
	if height <= 0 || y+height+configuration.foliageHeight+4 >= chunk.MinY+chunk.Height {
		return false
	}
	freeHeight := height
	for checkY := 0; checkY <= height+1; checkY++ {
		radius := treeMinimumWidth(configuration, height, checkY)
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				block := chunk.BlockAt(x+dx, y+checkY, z+dz)
				if world != nil {
					block = world.BlockAt(x+dx, y+checkY, z+dz)
				}
				// TreeFeature.getFreeHeight 只把空气/藤蔓视为可穿越；
				// replaceable_by_trees 的草花仍会限制树干可用高度。
				if block.IsAir() || block.Name == "minecraft:vine" {
					continue
				}
				freeHeight = checkY - 2
				if freeHeight < height && (configuration.minClippedHeight == 0 || freeHeight < configuration.minClippedHeight) {
					return false
				}
				return freeHeight >= height
			}
		}
	}
	return true
}

func (r *Router) setTreeDirt(chunk *GeneratedChunk, world *featureWorld, x, y, z int) {
	current := chunk.BlockAt(x, y, z)
	if world != nil {
		current = world.BlockAt(x, y, z)
	}
	if current.Name == "minecraft:grass_block" || treeCanReplace(current) || current.Name == "minecraft:dirt" || current.Name == "minecraft:coarse_dirt" || current.Name == "minecraft:podzol" || current.Name == "minecraft:mycelium" || current.Name == "minecraft:rooted_dirt" || current.Name == "minecraft:mud" {
		setTreeBlock(chunk, world, x, y, z, SurfaceBlock{Name: "minecraft:dirt"})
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
// 这是树干/树冠放置与 PlaceOnGround target 使用的精确集合。
func treeReplaceableByTrees(block SurfaceBlock) bool {
	if block.IsAir() || isLeafBlock(block.Name) {
		return true
	}
	switch block.Name {
	case "minecraft:pale_moss_carpet", "minecraft:short_grass", "minecraft:fern",
		"minecraft:dead_bush", "minecraft:vine", "minecraft:glow_lichen",
		"minecraft:sunflower", "minecraft:lilac", "minecraft:rose_bush",
		"minecraft:peony", "minecraft:tall_grass", "minecraft:large_fern",
		"minecraft:hanging_roots", "minecraft:pitcher_plant", "minecraft:water",
		"minecraft:seagrass", "minecraft:tall_seagrass", "minecraft:bush",
		"minecraft:firefly_bush", "minecraft:warped_roots", "minecraft:nether_sprouts",
		"minecraft:crimson_roots", "minecraft:leaf_litter", "minecraft:short_dry_grass",
		"minecraft:tall_dry_grass",
		"minecraft:dandelion", "minecraft:poppy", "minecraft:blue_orchid",
		"minecraft:allium", "minecraft:azure_bluet", "minecraft:red_tulip",
		"minecraft:orange_tulip", "minecraft:white_tulip", "minecraft:pink_tulip",
		"minecraft:oxeye_daisy", "minecraft:cornflower", "minecraft:lily_of_the_valley",
		"minecraft:wither_rose", "minecraft:torchflower", "minecraft:pink_petals",
		"minecraft:wildflowers":
		return true
	}
	return false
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

func (r *Router) placeTreeLog(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, x, y, z int) bool {
	current := chunk.BlockAt(x, y, z)
	if world != nil {
		current = world.BlockAt(x, y, z)
	}
	if !treeReplaceableByTrees(current) {
		return false
	}
	// 树干/树枝可以跨出源区块。SetBlock 会记录越界写入，合并邻域时
	// 再落到真正拥有该坐标的区块；直接拒绝越界会让边界树缺失枝干。
	setTreeBlock(chunk, world, x, y, z, configuration.trunk)
	r.treeLogs = append(r.treeLogs, featurePosition{x: x, y: y, z: z})
	return true
}

func randomHorizontalDirection(random *legacyRandom) [2]int {
	directions := [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}
	return directions[random.nextIntBounded(4)]
}

func fancyTreeShape(height, current int) float64 {
	if float64(current) < float64(height)*0.3 {
		return -1
	}
	half := float64(height) / 2
	distance := half - float64(current)
	var radius float64
	if distance == 0 {
		radius = half
	} else if math.Abs(distance) >= half {
		return 0
	} else {
		radius = math.Sqrt(half*half - distance*distance)
	}
	return radius * 0.5
}

func fancyTrimBranches(height, branchBase int) bool {
	return float64(branchBase) >= float64(height)*0.2
}

func (r *Router) fancyLimb(chunk *GeneratedChunk, world *featureWorld, configuration treeConfiguration, random *legacyRandom, from, to [3]int, place bool) bool {
	if !place && from == to {
		return true
	}
	dx, dy, dz := to[0]-from[0], to[1]-from[1], to[2]-from[2]
	steps := maxInt(absInt(dx), maxInt(absInt(dy), absInt(dz)))
	if steps == 0 {
		return true
	}
	for step := 0; step <= steps; step++ {
		x := from[0] + int(math.Floor(0.5+float64(step*dx)/float64(steps)))
		y := from[1] + int(math.Floor(0.5+float64(step*dy)/float64(steps)))
		z := from[2] + int(math.Floor(0.5+float64(step*dz)/float64(steps)))
		if place {
			r.placeTreeLog(chunk, world, configuration, x, y, z)
			continue
		}
		// FancyTrunkPlacer 的候选树枝可以跨出源区块；原版在
		// WorldGenRegion 上检查 isFree，必须读取 3×3 邻域而不是只看
		// 中心区块。只读 chunk 会把邻区块的实心方块误判成空气，让
		// 本应失败的树枝通过并写入跨区块树冠。
		if !treeCanReplace(treeViewBlockAt(chunk, world, x, y, z)) {
			return false
		}
	}
	return true
}

func (r *Router) placeAcaciaFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius, offset int, leaves *[]featurePosition) {
	baseY := attachment.y + offset
	row := func(rowRadius, dy int) {
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, baseY+dy, attachment.z, rowRadius, leaves, func(dx, dz int) bool {
			if dy == 0 {
				return (absInt(dx) > 1 || absInt(dz) > 1) && dx != 0 && dz != 0
			}
			return absInt(dx) == rowRadius && absInt(dz) == rowRadius && rowRadius > 0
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

func (r *Router) placeDarkOakFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius, offset int, leaves *[]featurePosition) {
	baseY := attachment.y + offset
	double := attachment.doubleTrunk
	row := func(rowRadius, dy int) {
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, baseY+dy, attachment.z, rowRadius, leaves, func(dx, dz int) bool {
			if dy == -1 && !double {
				return absInt(dx) == rowRadius && absInt(dz) == rowRadius
			}
			if dy == 1 {
				return absInt(dx)+absInt(dz) > rowRadius*2-2
			}
			return false
		})
	}
	if double {
		row(radius+2, -1)
		row(radius+3, 0)
		row(radius+2, 1)
		if random.nextBoolean() {
			row(radius, 2)
		}
	} else {
		row(radius+2, -1)
		row(radius+1, 0)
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
				signedX = minInt(absInt(dx), absInt(dx-1))
				signedZ = minInt(absInt(dz), absInt(dz-1))
			}
			if skip != nil && skip(signedX, signedZ) {
				continue
			}
			x, y, z := baseX+dx, baseY, baseZ+dz
			target := chunk.BlockAt(x, y, z)
			if world != nil {
				target = world.BlockAt(x, y, z)
			}
			if !treeLeafCanReplace(target) {
				continue
			}
			setTreeBlock(chunk, world, x, y, z, configuration.leaves)
			*leaves = append(*leaves, featurePosition{x: x, y: y, z: z})
		}
	}
}

func (r *Router) placeGiantTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := configuration.crownHeight.sample(random)
	if foliageHeight <= 0 {
		foliageHeight = configuration.foliageHeight
	}
	if foliageHeight <= 0 {
		foliageHeight = 1
	}
	radius := configuration.foliageRadius.sample(random)
	offset := configuration.foliageOffset.sample(random)
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	for dx := 0; dx < 2; dx++ {
		for dz := 0; dz < 2; dz++ {
			r.setTreeDirt(chunk, world, x+dx, y-1, z+dz)
		}
	}
	for step := 0; step < height; step++ {
		r.placeTreeLog(chunk, world, configuration, x, y+step, z)
		if step >= height-1 {
			continue
		}
		r.placeTreeLog(chunk, world, configuration, x+1, y+step, z)
		r.placeTreeLog(chunk, world, configuration, x+1, y+step, z+1)
		r.placeTreeLog(chunk, world, configuration, x, y+step, z+1)
	}
	attachment := treeAttachment{x: x, y: y + height, z: z, doubleTrunk: true}
	leaves := make([]featurePosition, 0, 128)
	attachment.y += offset
	r.placeMegaPineFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeMegaJungleTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := configuration.foliageHeight
	radius := configuration.foliageRadius.sample(random)
	offset := configuration.foliageOffset.sample(random)
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	for dx := 0; dx < 2; dx++ {
		for dz := 0; dz < 2; dz++ {
			r.setTreeDirt(chunk, world, x+dx, y-1, z+dz)
		}
	}
	for step := 0; step < height; step++ {
		r.placeTreeLog(chunk, world, configuration, x, y+step, z)
		if step >= height-1 {
			continue
		}
		r.placeTreeLog(chunk, world, configuration, x+1, y+step, z)
		r.placeTreeLog(chunk, world, configuration, x+1, y+step, z+1)
		r.placeTreeLog(chunk, world, configuration, x, y+step, z+1)
	}
	attachments := []treeAttachment{{x: x, y: y + height, z: z, doubleTrunk: true}}
	for current := height - 2 - random.nextIntBounded(4); current > height/2; current -= 2 + random.nextIntBounded(4) {
		angle := float64(random.nextFloat()) * math.Pi * 2
		dx, dz := 0, 0
		for step := 0; step < 5; step++ {
			dx = int(1.5 + math.Cos(angle)*float64(step))
			dz = int(1.5 + math.Sin(angle)*float64(step))
			r.placeTreeLog(chunk, world, configuration, x+dx, y+current-3+step/2, z+dz)
		}
		attachments = append(attachments, treeAttachment{x: x + dx, y: y + current, z: z + dz, radiusOffset: -2})
	}
	leaves := make([]featurePosition, 0, 128)
	for _, attachment := range attachments {
		attachment.y += offset
		r.placeMegaJungleFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeUpwardsTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := configuration.randomSpreadHeight.sample(random)
	radius := configuration.foliageRadius.sample(random)
	offset := configuration.foliageOffset.sample(random)
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	r.setTreeDirt(chunk, world, x, y-1, z)
	attachments := make([]treeAttachment, 0, 8)
	bx, bz := x, z
	for step := 0; step < height; step++ {
		by := y + step
		if r.placeTreeLog(chunk, world, configuration, bx, by, bz) && step < height-1 && random.nextFloat() < configuration.branchProbability {
			direction := randomHorizontalDirection(random)
			length := configuration.extraBranchLength.sample(random)
			start := maxInt(0, length-configuration.extraBranchLength.sample(random)-1)
			steps := configuration.extraBranchSteps.sample(random)
			branchX, branchZ := bx, bz
			endY := by
			for i := start; i < height && steps > 0; i, steps = i+1, steps-1 {
				if i < 1 {
					continue
				}
				branchX += direction[0]
				branchZ += direction[1]
				if r.placeTreeLog(chunk, world, configuration, branchX, by+i, branchZ) {
					endY = by + i + 1
				}
				attachments = append(attachments, treeAttachment{x: branchX, y: by + i, z: branchZ})
			}
			if endY-by > 1 {
				attachments = append(attachments,
					treeAttachment{x: branchX, y: endY, z: branchZ},
					treeAttachment{x: branchX, y: endY - 2, z: branchZ})
			}
		}
		if step == height-1 {
			attachments = append(attachments, treeAttachment{x: bx, y: by + 1, z: bz})
		}
	}
	leaves := make([]featurePosition, 0, 128)
	for _, attachment := range attachments {
		attachment.y += offset
		r.placeRandomSpreadFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeBendingTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := configuration.randomSpreadHeight.sample(random)
	radius := configuration.foliageRadius.sample(random)
	offset := configuration.foliageOffset.sample(random)
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	r.setTreeDirt(chunk, world, x, y-1, z)
	direction := randomHorizontalDirection(random)
	top := height - 1
	bx, bz, by := x, z, y
	attachments := make([]treeAttachment, 0, height)
	for step := 0; step <= top; step++ {
		if step+1 >= top+random.nextIntBounded(2) {
			bx += direction[0]
			bz += direction[1]
		}
		r.placeTreeLog(chunk, world, configuration, bx, by, bz)
		if step >= configuration.minHeightForLeaves {
			attachments = append(attachments, treeAttachment{x: bx, y: by, z: bz})
		}
		by++
	}
	bend := configuration.bendLength.sample(random)
	for step := 0; step <= bend; step++ {
		r.placeTreeLog(chunk, world, configuration, bx, by, bz)
		attachments = append(attachments, treeAttachment{x: bx, y: by, z: bz})
		bx += direction[0]
		bz += direction[1]
	}
	leaves := make([]featurePosition, 0, 128)
	for _, attachment := range attachments {
		attachment.y += offset
		r.placeRandomSpreadFoliage(chunk, world, random, configuration, attachment, foliageHeight, radius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeCherryTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	foliageHeight := configuration.foliageHeight
	if configuration.foliageHeightRandom.kind != "" {
		foliageHeight = configuration.foliageHeightRandom.sample(random)
	}
	radius := configuration.foliageRadius.sample(random)
	firstStart := maxInt(0, height-1+configuration.branchStartProvider.sample(random))
	secondStart := maxInt(0, height-1+configuration.branchSecondStartProvider.sample(random))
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
		mainHeight = maxInt(firstStart, secondStart) + 1
	}
	if !r.treeFits(chunk, world, configuration, x, y, z, height) {
		return
	}
	r.setTreeDirt(chunk, world, x, y-1, z)
	for step := 0; step < mainHeight; step++ {
		r.placeTreeLog(chunk, world, configuration, x, y+step, z)
	}
	attachments := make([]treeAttachment, 0, 3)
	if three {
		attachments = append(attachments, treeAttachment{x: x, y: y + mainHeight, z: z})
	}
	direction := randomHorizontalDirection(random)
	attachments = append(attachments, r.cherryBranch(chunk, world, random, configuration, x, y, z, height, direction, firstStart, firstStart < mainHeight-1))
	if two {
		attachments = append(attachments, r.cherryBranch(chunk, world, random, configuration, x, y, z, height, [2]int{-direction[0], -direction[1]}, secondStart, secondStart < mainHeight-1))
	}
	leaves := make([]featurePosition, 0, 96)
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
	for i := 0; i < count; i++ {
		bx += direction[0]
		bz += direction[1]
		r.placeTreeLog(chunk, world, configuration, bx, by, bz)
	}
	up := endY > by
	for {
		distance := absInt(endX-bx) + absInt(endY-by) + absInt(endZ-bz)
		if distance == 0 {
			break
		}
		chance := float32(absInt(endY-by)) / float32(distance)
		if random.nextFloat() < chance {
			if up {
				by++
			} else {
				by--
			}
		} else {
			bx += direction[0]
			bz += direction[1]
		}
		r.placeTreeLog(chunk, world, configuration, bx, by, bz)
	}
	return treeAttachment{x: endX, y: endY + 1, z: endZ}
}

func (r *Router) placeMegaPineFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	if foliageHeight <= 0 {
		foliageHeight = 1
	}
	previous := 0
	baseY := attachment.y
	for y := baseY - foliageHeight; y <= baseY; y++ {
		dy := baseY - y
		current := radius + attachment.radiusOffset + int(math.Floor(float64(dy)/float64(foliageHeight)*3.5))
		if dy > 0 && current == previous && y&1 == 0 {
			current++
		}
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, y, attachment.z, current, leaves, func(dx, dz int) bool {
			return absInt(dx)+absInt(dz) >= 7 || dx*dx+dz*dz > current*current
		})
		previous = current
	}
}

func (r *Router) placeMegaJungleFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	layers := 1 + random.nextIntBounded(2)
	if attachment.doubleTrunk {
		layers = foliageHeight
	}
	for dy := 0; dy <= layers; dy++ {
		current := radius + attachment.radiusOffset + 1 - dy
		r.placeTreeLeavesRow(chunk, world, random, configuration, attachment, attachment.x, attachment.y-dy, attachment.z, current, leaves, func(dx, dz int) bool {
			return dx+dz >= 7 || dx*dx+dz*dz > current*current
		})
	}
}

func (r *Router) placeRandomSpreadFoliage(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, attachment treeAttachment, foliageHeight, radius int, leaves *[]featurePosition) {
	attempts := configuration.leafPlacementAttempts
	if attempts <= 0 {
		attempts = 1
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
	leafSet := make(map[[3]int]struct{}, len(*leaves)+96)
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
						target := chunk.BlockAt(hx, hy, hz)
						if world != nil {
							target = world.BlockAt(hx, hy, hz)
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
