//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"strings"

	"gmcs/internal/registry"
)

// placeLake 兼容旧测试入口；正式路径使用 placeLakeInWorld。
func (r *Router) placeLake(chunk *GeneratedChunk, random *legacyRandom, configuration lakeConfiguration, x, y, z int) {
	r.placeLakeInWorld(chunk, r.newFeatureWorld(chunk), random, configuration, x, y, z)
}

// placeLakeInWorld 按反编译 LakeFeature（eym）实现：
//   - 原点 y 必须 > 世界底部 + 4，然后下移 4 格；
//   - shape 生成后采样 fluid；随后在 3×3 WorldGenRegion 内校验紧邻 shape 的
//     外壳（上半层 y>=4 不能是液体，下半层必须是实心方块或同种流体）；
//   - 写入 shape 时跳过 FEATURES_CANNOT_REPLACE；上半层写 cave_air；
//   - 最后采样 barrier，非空气时替换紧邻 shape 的实心外壳（y>=4 50% 跳过，
//     并排除 lava_pool_stone_cannot_replace）。
//
// 旧实现只读写源区块，越界外壳既不校验也不读取，导致邻区块中的水/空气
// 没有让整座湖失败，凭空多出若干 lake_lava（8×8 窗口 500 余块 cave_air/lava）。
func (r *Router) placeLakeInWorld(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration lakeConfiguration, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	if y <= chunk.MinY+4 {
		return
	}
	y -= 4
	if !world.InRange(x, y, z) {
		return
	}
	var shape [2048]bool
	count := random.nextIntBounded(4) + 4
	for i := 0; i < count; i++ {
		d1 := random.nextDouble()*6 + 3
		d2 := random.nextDouble()*4 + 2
		d3 := random.nextDouble()*6 + 3
		x0 := random.nextDouble()*(16-d1-2) + 1 + d1/2
		y0 := random.nextDouble()*(8-d2-4) + 2 + d2/2
		z0 := random.nextDouble()*(16-d3-2) + 1 + d3/2
		for ix := 1; ix < 15; ix++ {
			for iz := 1; iz < 15; iz++ {
				for iy := 1; iy < 7; iy++ {
					dx := (float64(ix) - x0) / (d1 / 2)
					dy := (float64(iy) - y0) / (d2 / 2)
					dz := (float64(iz) - z0) / (d3 / 2)
					if dx*dx+dy*dy+dz*dz < 1 {
						shape[(ix*16+iz)*8+iy] = true
					}
				}
			}
		}
	}
	fluid := configuration.fluid.sample(random)
	for ix := 0; ix < 16; ix++ {
		for iz := 0; iz < 16; iz++ {
			for iy := 0; iy < 8; iy++ {
				index := (ix*16 + iz) * 8
				if shape[index+iy] {
					continue
				}
				neighbor := (ix < 15 && shape[index+16*8+iy]) || (ix > 0 && shape[index-16*8+iy]) ||
					(iz < 15 && shape[index+8+iy]) || (iz > 0 && shape[index-8+iy]) ||
					(iy < 7 && shape[index+iy+1]) || (iy > 0 && shape[index+iy-1])
				if !neighbor {
					continue
				}
				px, py, pz := x+ix, y+iy, z+iz
				block := world.BlockAt(px, py, pz)
				if iy >= 4 {
					if block.HasFluid() {
						return
					}
					continue
				}
				if !heightmapOceanFloorSolid(block) && block.Name != fluid.Name {
					return
				}
			}
		}
	}
	air := SurfaceBlock{Name: "minecraft:cave_air"}
	for ix := 0; ix < 16; ix++ {
		for iz := 0; iz < 16; iz++ {
			for iy := 0; iy < 8; iy++ {
				if !shape[(ix*16+iz)*8+iy] {
					continue
				}
				px, py, pz := x+ix, y+iy, z+iz
				if lakeBlockInTag(world.BlockAt(px, py, pz), "minecraft:features_cannot_replace") {
					continue
				}
				if iy >= 4 {
					world.SetBlock(px, py, pz, air)
				} else {
					world.SetBlock(px, py, pz, fluid)
				}
			}
		}
	}
	barrier := configuration.barrier.sample(random)
	if barrier.IsAir() {
		return
	}
	for ix := 0; ix < 16; ix++ {
		for iz := 0; iz < 16; iz++ {
			for iy := 0; iy < 8; iy++ {
				index := (ix*16 + iz) * 8
				if shape[index+iy] {
					continue
				}
				neighbor := (ix < 15 && shape[index+16*8+iy]) || (ix > 0 && shape[index-16*8+iy]) ||
					(iz < 15 && shape[index+8+iy]) || (iz > 0 && shape[index-8+iy]) ||
					(iy < 7 && shape[index+iy+1]) || (iy > 0 && shape[index+iy-1])
				if !neighbor {
					continue
				}
				if iy >= 4 && random.nextIntBounded(2) == 0 {
					continue
				}
				px, py, pz := x+ix, y+iy, z+iz
				block := world.BlockAt(px, py, pz)
				if !heightmapOceanFloorSolid(block) ||
					lakeBlockInTag(block, "minecraft:lava_pool_stone_cannot_replace") {
					continue
				}
				world.SetBlock(px, py, pz, barrier)
			}
		}
	}
}

// lakeBlockInTag 报告方块是否属于指定方块标签。标签数据按方块注册 ID
// 匹配；注册表缺失时回退为“不在标签中”。
func lakeBlockInTag(block SurfaceBlock, tag string) bool {
	state, ok := blockStateIDForPredicate(block)
	if !ok {
		return false
	}
	return registry.BlockTagContains(tag, state)
}

func (r *Router) placeSeagrass(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration seagrassConfiguration, x, y, z int) {
	// SeagrassFeature.place（1.21.11 反编译 ezd）：
	//
	//	dx = nextInt(8) - nextInt(8); dz = nextInt(8) - nextInt(8);
	//	y  = getHeight(OCEAN_FLOOR, x+dx, z+dz);
	//	if (!getBlockState(pos).fluidIs(WATER)) return false;   // 不消耗随机数
	//	tall = nextDouble() < probability;                       // 无条件先消耗！
	//	if (state.canSurvive(...)) { ... }
	//
	// 概率抽必须在 canSurvive/支撑面判定**之前**。此前把支撑面检查放在
	// nextDouble 前面，支撑失败时少消耗一次 nextDouble，同一区块后续所有
	// 海草位置从该次开始整体错位（水面/海床上的海草大面积位置不一致）。
	px := x + random.nextIntBounded(8) - random.nextIntBounded(8)
	pz := z + random.nextIntBounded(8) - random.nextIntBounded(8)
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	if !world.InRange(px, chunk.MinY, pz) {
		return
	}
	py := world.OceanFloorHeight(px, pz) + 1
	// 原版 SeagrassFeature 检查 getBlockState(pos).is(Blocks.WATER)：
	// 气泡柱/含水方块不算（is(WATER) 看方块类型，不是流体标签）。
	if world.BlockAt(px, py, pz).Name != "minecraft:water" {
		return
	}
	tall := random.nextDouble() < float64(configuration.probability)
	if tall {
		// TallSeagrassBlock.canSurvive(lower) = VegetationBlock.canSurvive
		// （mayPlaceOn：下方完整坚固面且不是岩浆块）且当前位置为满水。
		below := world.BlockAt(px, py-1, pz)
		if below.IsAir() || below.HasFluid() || below.Name == "minecraft:magma_block" ||
			!solidRenderBlock(below) {
			return
		}
		// 特征随后额外检查上方是水方块，才同时写 lower/upper。
		above := world.BlockAt(px, py+1, pz)
		if above.Name != "minecraft:water" {
			return
		}
		world.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:tall_seagrass", Properties: map[string]string{"half": "lower"}})
		world.SetBlock(px, py+1, pz, SurfaceBlock{Name: "minecraft:tall_seagrass", Properties: map[string]string{"half": "upper"}})
		return
	}
	// SeagrassBlock.canSurvive 只要求上方是水方块，不检查下方支撑。
	if world.BlockAt(px, py+1, pz).Name != "minecraft:water" {
		return
	}
	world.SetBlock(px, py, pz, SurfaceBlock{Name: "minecraft:seagrass"})
}

// hasWaterFluid 对应 BlockState.getFluidState().is(FluidTags.WATER)：
// 水本身、水浸润（waterlogged）方块以及气泡柱等水体方块都算。
func hasWaterFluid(block SurfaceBlock) bool {
	if block.Name == "minecraft:water" || block.Name == "minecraft:bubble_column" {
		return true
	}
	return block.Properties["waterlogged"] == "true"
}
func (r *Router) placeSpring(chunk *GeneratedChunk, spring springConfiguration, x, y, z int) {
	r.placeSpringInWorld(chunk, r.newFeatureWorld(chunk), spring, x, y, z)
}

func (r *Router) placeSpringInWorld(chunk *GeneratedChunk, world *featureWorld, spring springConfiguration, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	if !world.InRange(x, y, z) {
		return
	}
	// 原版 SpringFeature：上方岩石是必需支撑；requires_block_below 为真时
	// 下方也必须是 valid_blocks。此前上下颠倒（检查 below、把 above 计入
	// rock/hole），导致泉水整体嵌入错位一格。
	if !spring.matches(world.BlockAt(x, y+1, z)) {
		return
	}
	if spring.requiresBelow && !spring.matches(world.BlockAt(x, y-1, z)) {
		return
	}
	current := world.BlockAt(x, y, z)
	if !current.IsAir() && !spring.matches(current) {
		return
	}
	valid, holes := 0, 0
	// 原版统计西/东/北/南/下 5 个位置；上方不计入 rock_count/hole_count。
	neighbors := [...][3]int{{x - 1, y, z}, {x + 1, y, z}, {x, y, z - 1}, {x, y, z + 1}, {x, y - 1, z}}
	for _, neighbor := range neighbors {
		block := world.BlockAt(neighbor[0], neighbor[1], neighbor[2])
		if spring.matches(block) {
			valid++
		}
		if block.IsAir() {
			holes++
		}
	}
	if valid != spring.rockCount || holes != spring.holeCount {
		return
	}
	world.SetBlock(x, y, z, spring.state)
}

func (s springConfiguration) matches(block SurfaceBlock) bool {
	if _, ok := s.validBlocks[block.Name]; ok {
		return true
	}
	for key := range s.validBlocks {
		if strings.HasPrefix(key, "#") {
			if state, err := registry.BlockStateID(block.Name); err == nil && registry.BlockTagContains(strings.TrimPrefix(key, "#"), state) {
				return true
			}
		}
	}
	return false
}

func (r *Router) placePatch(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, patch patchConfiguration, x, y, z int) {
	for attempt := 0; attempt < patch.tries; attempt++ {
		// RandomPatchFeature 对每个轴调用两次 nextInt(spread+1) 并相减；
		// 不是一次 nextInt(2*spread+1) 再减 spread。两者范围相同，但随机流
		// 消费和分布不同，会从结构中的下一个 feature piece 开始整体错位。
		offsetX := x + random.nextIntBounded(patch.xzSpread+1) - random.nextIntBounded(patch.xzSpread+1)
		offsetY := y + random.nextIntBounded(patch.yzSpread+1) - random.nextIntBounded(patch.yzSpread+1)
		offsetZ := z + random.nextIntBounded(patch.xzSpread+1) - random.nextIntBounded(patch.xzSpread+1)
		r.applyFeatureRef(chunk, world, random, patch.feature, offsetX, offsetY, offsetZ)
	}
}

func (r *Router) placeSimple(chunk *GeneratedChunk, random *legacyRandom, simple simpleBlockConfiguration, x, y, z int) {
	r.placeSimpleAt(chunk, nil, random, simple, x, y, z)
}

// placeSimpleAt 是 placeSimple 的 WorldGenRegion 版本：patch 在区块边缘
// 扩散时，目标格可能落在 3×3 邻域而非中心区块。只读中心区块会把邻域的
// 地面当成空气，导致跨区块的花/草/南瓜/西瓜整片缺失。
func (r *Router) placeSimpleAt(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom,
	simple simpleBlockConfiguration, x, y, z int) {
	if !simpleBlockInRange(chunk, world, x, y, z) || !treeViewBlockAt(chunk, world, x, y, z).IsAir() {
		return
	}
	state := simple.provider.sampleAt(random, x, y, z)
	if !simpleBlockCanSurviveAt(chunk, world, state, x, y, z) {
		return
	}
	if world != nil {
		world.SetBlock(x, y, z, state)
	} else {
		chunk.SetBlock(x, y, z, state)
	}
	// 原版 DoublePlantBlock 会同时放置上半部分；此前只放了下半部分，
	// 留下“只有一格高”的悬空植物。这里补上 upper 状态。
	if state.Name == "minecraft:tall_grass" || state.Name == "minecraft:large_fern" ||
		state.Name == "minecraft:sunflower" || state.Name == "minecraft:lilac" ||
		state.Name == "minecraft:rose_bush" || state.Name == "minecraft:peony" {
		upper := SurfaceBlock{Name: state.Name, Properties: map[string]string{}}
		for key, value := range state.Properties {
			upper.Properties[key] = value
		}
		upper.Properties["half"] = "upper"
		if simpleBlockInRange(chunk, world, x, y+1, z) && treeViewBlockAt(chunk, world, x, y+1, z).IsAir() {
			if world != nil {
				world.SetBlock(x, y+1, z, upper)
			} else {
				chunk.SetBlock(x, y+1, z, upper)
			}
		}
	}
}

func simpleBlockInRange(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	if world != nil {
		return world.InRange(x, y, z)
	}
	return chunk.InRange(x, y, z)
}

// simpleBlockCanSurvive 近似原版 BlockState.canSurvive 对常见地表植物的
// 约束。关键点是：不能只检查目标位置是空气；草/花/矮植物必须站在可支撑
// 的地面方块上。缺少这项检查会让 random_patch 在不同高度的地形之间扩散时
// 生成大量悬空草。
func simpleBlockCanSurvive(chunk *GeneratedChunk, state SurfaceBlock, x, y, z int) bool {
	return simpleBlockCanSurviveAt(chunk, nil, state, x, y, z)
}

func simpleBlockCanSurviveAt(chunk *GeneratedChunk, world *featureWorld, state SurfaceBlock, x, y, z int) bool {
	switch state.Name {
	case "minecraft:short_grass", "minecraft:fern", "minecraft:bush",
		"minecraft:dandelion", "minecraft:poppy", "minecraft:blue_orchid",
		"minecraft:allium", "minecraft:azure_bluet", "minecraft:red_tulip",
		"minecraft:orange_tulip", "minecraft:white_tulip", "minecraft:pink_tulip",
		"minecraft:oxeye_daisy", "minecraft:cornflower", "minecraft:lily_of_the_valley",
		"minecraft:wither_rose", "minecraft:torchflower", "minecraft:pink_petals",
		"minecraft:wildflowers":
		// 1.21.11 VegetationBlock/FlowerBlock（BushBlock.canSurvive）只接受
		// #minecraft:dirt 或耕地；沙地不在其中，不能把花草种在沙上。
		below := treeViewBlockAt(chunk, world, x, y-1, z)
		switch below.Name {
		case "minecraft:grass_block", "minecraft:dirt", "minecraft:coarse_dirt",
			"minecraft:podzol", "minecraft:moss_block", "minecraft:rooted_dirt",
			"minecraft:mud", "minecraft:muddy_mangrove_roots", "minecraft:farmland",
			"minecraft:mycelium":
			return true
		default:
			return false
		}
	case "minecraft:brown_mushroom", "minecraft:red_mushroom":
		// MushroomBlock.canSurvive：下方属于 #minecraft:mushroom_grow_block，
		// 或环境亮度 < 13 且下方 isSolidRender。下界无天光（亮度 0），因此
		// 下界各种实心表层方块（菌岩、下界岩、灵魂土/沙、黑石等）都能支撑；
		// 旧实现只列主世界泥土类，导致下界蘑菇几乎全部缺失。
		below := treeViewBlockAt(chunk, world, x, y-1, z)
		if state, err := registry.BlockStateID(below.Name); err == nil &&
			registry.BlockTagContains("minecraft:mushroom_grow_block", state) {
			return true
		}
		switch below.Name {
		case "minecraft:grass_block", "minecraft:dirt", "minecraft:coarse_dirt",
			"minecraft:podzol", "minecraft:moss_block", "minecraft:rooted_dirt",
			"minecraft:mud", "minecraft:muddy_mangrove_roots", "minecraft:farmland",
			"minecraft:mycelium":
			return true
		case "minecraft:netherrack", "minecraft:soul_sand", "minecraft:soul_soil",
			"minecraft:basalt", "minecraft:smooth_basalt", "minecraft:polished_basalt",
			"minecraft:blackstone", "minecraft:gilded_blackstone",
			"minecraft:polished_blackstone", "minecraft:chiseled_polished_blackstone",
			"minecraft:polished_blackstone_bricks", "minecraft:cracked_polished_blackstone_bricks",
			"minecraft:nether_bricks", "minecraft:magma_block",
			"minecraft:nether_wart_block", "minecraft:warped_wart_block",
			"minecraft:shroomlight", "minecraft:glowstone":
			return solidRenderBlock(below)
		default:
			return false
		}
	case "minecraft:dead_bush":
		below := treeViewBlockAt(chunk, world, x, y-1, z)
		switch below.Name {
		case "minecraft:grass_block", "minecraft:dirt", "minecraft:coarse_dirt",
			"minecraft:podzol", "minecraft:moss_block", "minecraft:rooted_dirt",
			"minecraft:mud", "minecraft:muddy_mangrove_roots", "minecraft:farmland",
			"minecraft:mycelium", "minecraft:sand", "minecraft:red_sand":
			return true
		default:
			return false
		}
	case "minecraft:leaf_litter":
		return leafLitterCanSurviveName(treeViewBlockAt(chunk, world, x, y-1, z).Name)
	case "minecraft:tall_grass", "minecraft:large_fern", "minecraft:sunflower",
		"minecraft:lilac", "minecraft:rose_bush", "minecraft:peony":
		return simpleBlockCanSurviveAt(chunk, world, SurfaceBlock{Name: "minecraft:short_grass"}, x, y, z) &&
			treeViewBlockAt(chunk, world, x, y+1, z).IsAir()
	case "minecraft:crimson_roots", "minecraft:warped_roots", "minecraft:nether_sprouts":
		// RootsBlock / NetherSproutsBlock：下方必须是菌岩、灵魂土或 dirt 类。
		return netherPlantCanSurvive(treeViewBlockAt(chunk, world, x, y-1, z))
	case "minecraft:glow_lichen", "minecraft:sculk_vein":
		return false
	default:
		// 其余 simple block（海带、甘蔗、普通方块等）由各自运行时处理。
		return true
	}
}

// leafLitterCanSurviveName 近似原版 LeafLitterBlock.canSurvive 的
// isFaceSturdy(UP, FULL)：落叶需要完整坚固的地面方块，不能被放到树叶、
// 原木、草、雪层等非完整支撑面上。
func leafLitterCanSurviveName(name string) bool {
	switch name {
	case "minecraft:grass_block", "minecraft:dirt", "minecraft:coarse_dirt",
		"minecraft:podzol", "minecraft:moss_block", "minecraft:pale_moss_block",
		"minecraft:rooted_dirt", "minecraft:mud", "minecraft:muddy_mangrove_roots",
		"minecraft:farmland", "minecraft:mycelium", "minecraft:sand",
		"minecraft:red_sand", "minecraft:stone", "minecraft:deepslate",
		"minecraft:granite", "minecraft:diorite", "minecraft:andesite",
		"minecraft:tuff", "minecraft:calcite", "minecraft:dripstone_block",
		"minecraft:sandstone", "minecraft:red_sandstone", "minecraft:gravel",
		"minecraft:clay", "minecraft:snow_block", "minecraft:packed_ice",
		"minecraft:ice":
		return true
	}
	return false
}

func (r *Router) placeSelector(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, selector selectorConfiguration, x, y, z int) {
	// 原版 RandomSelectorFeature：nextFloat() 与每个 entry 的 chance
	// 比较，未命中任何 entry 时选 default。官方 worldtrace 第二棵树
	// 的随机流（31,31,24,24,24,24）证明比较消费 31 位 + 命中后
	// feature 加载再消费 4 次 24 位，与这里的实现完全一致。
	var chosen *featureRef
	for _, entry := range selector.entries {
		if random.nextFloat() < entry.chance {
			chosen = entry.ref
			break
		}
	}
	if chosen == nil {
		chosen = selector.defaultRef
	}
	if chosen == nil {
		return
	}
	r.applyFeatureRef(chunk, world, random, chosen, x, y, z)
}

func (r *Router) placePlacedAt(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, placed placedFeature, position featurePosition) {
	if position.y < chunk.MinY || position.y >= chunk.MinY+chunk.Height {
		return
	}
	switch {
	case placed.ore != nil:
		r.placeOre(world, random, *placed.ore, position.x, position.y, position.z)
	case placed.tree != nil:
		r.placeTree(chunk, world, random, *placed.tree, position.x, position.y, position.z)
	case placed.selector != nil:
		r.placeSelector(chunk, world, random, *placed.selector, position.x, position.y, position.z)
	case placed.patch != nil:
		r.placePatch(chunk, world, random, *placed.patch, position.x, position.y, position.z)
	case placed.simple != nil:
		r.placeSimpleAt(chunk, world, random, *placed.simple, position.x, position.y, position.z)
	case placed.spring != nil:
		r.placeSpringInWorld(chunk, world, *placed.spring, position.x, position.y, position.z)
	case placed.seagrass != nil:
		r.placeSeagrass(chunk, world, random, *placed.seagrass, position.x, position.y, position.z)
	case placed.lake != nil:
		r.placeLakeInWorld(chunk, world, random, *placed.lake, position.x, position.y, position.z)
	}
}

func (r *Router) parseConfiguredFeature(placed placedFeature, config json.RawMessage) placedFeature {
	switch placed.kind {
	case "minecraft:ore", "minecraft:scattered_ore":
		ore, err := parseOreConfiguration(config)
		if err != nil {
			placed.supported = false
			return placed
		}
		ore.scattered = placed.kind == "minecraft:scattered_ore"
		placed.ore = ore
	case "minecraft:tree":
		tree, err := parseTreeConfiguration(config)
		if err != nil || tree == nil {
			placed.supported = false
			return placed
		}
		placed.tree = tree
	case "minecraft:random_selector":
		selector, err := parseSelectorConfiguration(config)
		if err != nil || selector == nil {
			placed.supported = false
			return placed
		}
		placed.selector = selector
	case "minecraft:random_patch", "minecraft:flower", "minecraft:no_bonemeal_flower":
		patch, err := parsePatchConfiguration(config)
		if err != nil || patch == nil {
			placed.supported = false
			return placed
		}
		placed.patch = patch
	case "minecraft:simple_block":
		simple, err := parseSimpleBlockConfiguration(config)
		if err != nil || simple == nil {
			placed.supported = false
			return placed
		}
		placed.simple = simple
	case "minecraft:spring_feature":
		spring, err := parseSpringConfiguration(config)
		if err != nil || spring == nil {
			placed.supported = false
			return placed
		}
		placed.spring = spring
	case "minecraft:seagrass":
		seagrass, err := parseSeagrassConfiguration(config)
		if err != nil || seagrass == nil {
			placed.supported = false
			return placed
		}
		placed.seagrass = seagrass
	case "minecraft:lake":
		lake, err := parseLakeConfiguration(config)
		if err != nil || lake == nil {
			placed.supported = false
			return placed
		}
		placed.lake = lake
	case "minecraft:vegetation_patch", "minecraft:waterlogged_vegetation_patch":
		vegetation, err := parseVegetationPatchConfiguration(config)
		if err != nil || vegetation == nil {
			placed.supported = false
			return placed
		}
		placed.vegetation = vegetation
	case "minecraft:block_pile":
		pile, err := parsePileConfiguration(config)
		if err != nil || pile == nil {
			placed.supported = false
			return placed
		}
		placed.pile = pile
	case "minecraft:disk":
		disk, err := parseDiskConfiguration(config)
		if err != nil || disk == nil {
			placed.supported = false
			return placed
		}
		placed.disk = disk
	case "minecraft:bamboo":
		bamboo, err := parseBambooConfiguration(config)
		if err != nil || bamboo == nil {
			placed.supported = false
			return placed
		}
		placed.bamboo = bamboo
	case "minecraft:geode":
		geode, err := parseGeodeConfiguration(config)
		if err != nil || geode == nil {
			placed.supported = false
			return placed
		}
		placed.geode = geode
	default:
		extra, ok := parseExtraFeature(placed.kind, config)
		if !ok {
			placed.supported = false
			return placed
		}
		placed.extra = extra
	}
	return placed
}

// cachedFeatureRef 解析并缓存内嵌 feature 引用。
func (r *Router) cachedFeatureRef(raw json.RawMessage) (*featureRef, error) {
	key := string(raw)
	if cached, ok := r.features.refCache.Load(key); ok {
		return cached.(*featureRef), nil
	}
	ref, err := parseFeatureRef(raw)
	if err != nil {
		return nil, err
	}
	r.features.refCache.Store(key, ref)
	return ref, nil
}

func (r *Router) applyFeatureRef(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, ref *featureRef, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	if len(ref.inline) == 0 {
		if nested, ok := r.features.placed[ref.name]; ok {
			positions := []featurePosition{{x: x, y: y, z: z}}
			modifiers := append(append([]placementModifier{}, nested.placements...), ref.placements...)
			for _, modifier := range modifiers {
				if !modifier.supported {
					return
				}
				switch modifier.kind {
				case "minecraft:block_predicate_filter":
					filtered := positions[:0]
					for _, position := range positions {
						if r.blockPredicateMatchesAt(chunk, world, modifier.predicate, position.x, position.y, position.z) {
							filtered = append(filtered, position)
						}
					}
					positions = filtered
				case "minecraft:heightmap":
					for i := range positions {
						positions[i].y = chunkHeightmap(chunk, positions[i].x, positions[i].z, modifier.heightmap) + 1
					}
				case "minecraft:surface_water_depth_filter", "minecraft:biome":
				default:
					return
				}
			}
			for _, position := range positions {
				r.placePlacedAt(chunk, world, random, nested, position)
			}
			return
		}
	}
	raw := ref.inline
	var placed placedFeature
	if len(raw) == 0 {
		if cached, ok := r.configuredCache[ref.name]; ok {
			placed = cached
			placed.placements = ref.placements
		} else {
			var ok bool
			raw, ok = r.features.configured[ref.name]
			if !ok {
				return
			}
		}
	}
	if len(raw) != 0 {
		key := string(raw)
		if cached, ok := r.features.inlineConfigured.Load(key); ok {
			placed = cached.(placedFeature)
			placed.placements = ref.placements
		} else {
			var configured struct {
				Type   string          `json:"type"`
				Config json.RawMessage `json:"config"`
			}
			if err := json.Unmarshal(raw, &configured); err != nil {
				return
			}
			placed = placedFeature{feature: ref.name, kind: qualify(configured.Type), placements: ref.placements, supported: true}
			parsed := r.parseConfiguredFeature(placed, configured.Config)
			if !parsed.supported {
				return
			}
			placed = parsed
			cached := placed
			cached.placements = nil
			r.features.inlineConfigured.Store(key, cached)
		}
	}

	if len(ref.placements) == 0 {
		switch {
		case placed.ore != nil:
			r.placeOre(world, random, *placed.ore, x, y, z)
		case placed.tree != nil:
			r.placeTree(chunk, world, random, *placed.tree, x, y, z)
		case placed.selector != nil:
			r.placeSelector(chunk, world, random, *placed.selector, x, y, z)
		case placed.patch != nil:
			r.placePatch(chunk, world, random, *placed.patch, x, y, z)
		case placed.simple != nil:
			r.placeSimpleAt(chunk, world, random, *placed.simple, x, y, z)
		case placed.spring != nil:
			r.placeSpringInWorld(chunk, world, *placed.spring, x, y, z)
		case placed.seagrass != nil:
			r.placeSeagrass(chunk, world, random, *placed.seagrass, x, y, z)
		case placed.lake != nil:
			r.placeLakeInWorld(chunk, world, random, *placed.lake, x, y, z)
		case placed.vegetation != nil:
			r.placeVegetationPatch(chunk, world, random, *placed.vegetation, x, y, z)
		case placed.pile != nil:
			r.placeBlockPile(chunk, world, random, *placed.pile, x, y, z)
		case placed.disk != nil:
			r.placeDiskInWorld(chunk, world, random, *placed.disk, x, y, z)
		case placed.bamboo != nil:
			r.placeBamboo(chunk, random, *placed.bamboo, x, y, z)
		case placed.kelp != nil:
			r.placeKelpInWorld(chunk, world, random, x, y, z)
		case placed.multiface != nil:
			r.placeMultifaceInWorld(chunk, world, random, *placed.multiface, x, y, z)
		case placed.fossil != nil:
			r.placeFossil(chunk, random, *placed.fossil, x, y, z)
		case placed.fallenTree != nil:
			r.placeFallenTree(chunk, random, *placed.fallenTree, x, y, z)
		case placed.geode != nil:
			r.placeGeodeExact(chunk, random, *placed.geode, x, y, z)
		case placed.extra != nil:
			r.placeExtra(chunk, world, random, *placed.extra, x, y, z)
		}
		return
	}
	// 内层 placed feature 通常只有 block predicate；从头应用 placement 会把
	// 随机原点再次当作区块原点，因此这里只应用确定性的 predicate/heightmap。
	positions := []featurePosition{{x: x, y: y, z: z}}
	for _, modifier := range ref.placements {
		if !modifier.supported {
			return
		}
		switch modifier.kind {
		case "minecraft:environment_scan":
			next := make([]featurePosition, 0, len(positions))
			for _, position := range positions {
				if modifier.allowed != nil && !r.blockPredicateMatchesAt(chunk, world, modifier.allowed, position.x, position.y, position.z) {
					continue
				}
				dx, dy, dz := directionDelta(modifier.direction)
				found := false
				for step := 0; step < modifier.maxSteps; step++ {
					position.x += dx
					position.y += dy
					position.z += dz
					if !chunk.InRange(position.x, position.y, position.z) {
						break
					}
					if modifier.predicate == nil || r.blockPredicateMatchesAt(chunk, world, modifier.predicate, position.x, position.y, position.z) {
						found = true
						break
					}
				}
				if found {
					next = append(next, position)
				}
			}
			positions = next
		case "minecraft:surface_relative_threshold_filter":
			filtered := positions[:0]
			for _, position := range positions {
				height := chunkHeightmap(chunk, position.x, position.z, modifier.heightmap)
				value := position.y - height
				if modifier.thresholdMin != nil && value < *modifier.thresholdMin {
					continue
				}
				if modifier.thresholdMax != nil && value > *modifier.thresholdMax {
					continue
				}
				filtered = append(filtered, position)
			}
			positions = filtered
		case "minecraft:count_on_every_layer":
			next := make([]featurePosition, 0, len(positions))
			for _, position := range positions {
				layer := 0
				for {
					found := false
					count := modifier.count.sample(random)
					for n := 0; n < count; n++ {
						px := position.x + random.nextIntBounded(16)
						pz := position.z + random.nextIntBounded(16)
						py := countOnEveryLayerY(chunk, px, pz, layer)
						if py != math.MinInt {
							next = append(next, featurePosition{x: px, y: py, z: pz})
							found = true
						}
					}
					if !found {
						break
					}
					layer++
				}
			}
			positions = next
		case "minecraft:fixed_placement":
			next := positions[:0]
			for range positions {
				for _, fixed := range modifier.positions {
					if fixed[0] >= chunk.MinX && fixed[0] < chunk.MinX+16 && fixed[2] >= chunk.MinZ && fixed[2] < chunk.MinZ+16 {
						next = append(next, featurePosition{x: fixed[0], y: fixed[1], z: fixed[2]})
					}
				}
			}
			positions = next
		case "minecraft:random_offset":
			for i := range positions {
				xOffset := modifier.xzSpread.sample(random)
				zOffset := modifier.xzSpread.sample(random)
				positions[i].x += xOffset
				positions[i].z += zOffset
				positions[i].y += modifier.ySpread.sample(random)
			}
		case "minecraft:block_predicate_filter":
			filtered := positions[:0]
			for _, position := range positions {
				if r.blockPredicateMatchesAt(chunk, world, modifier.predicate, position.x, position.y, position.z) {
					filtered = append(filtered, position)
				}
			}
			positions = filtered
		case "minecraft:heightmap":
			for i := range positions {
				positions[i].y = chunkHeightmap(chunk, positions[i].x, positions[i].z, modifier.heightmap) + 1
			}
		case "minecraft:surface_water_depth_filter":
			// 在内层 rare 情况下直接保留。
		case "minecraft:biome":
		default:
			return
		}
	}
	for _, position := range positions {
		switch {
		case placed.ore != nil:
			r.placeOre(world, random, *placed.ore, position.x, position.y, position.z)
		case placed.tree != nil:
			r.placeTree(chunk, world, random, *placed.tree, position.x, position.y, position.z)
		case placed.selector != nil:
			r.placeSelector(chunk, world, random, *placed.selector, position.x, position.y, position.z)
		case placed.patch != nil:
			r.placePatch(chunk, world, random, *placed.patch, position.x, position.y, position.z)
		case placed.simple != nil:
			r.placeSimpleAt(chunk, world, random, *placed.simple, position.x, position.y, position.z)
		case placed.spring != nil:
			r.placeSpringInWorld(chunk, world, *placed.spring, position.x, position.y, position.z)
		case placed.seagrass != nil:
			r.placeSeagrass(chunk, world, random, *placed.seagrass, position.x, position.y, position.z)
		case placed.lake != nil:
			r.placeLakeInWorld(chunk, world, random, *placed.lake, position.x, position.y, position.z)
		case placed.vegetation != nil:
			r.placeVegetationPatch(chunk, world, random, *placed.vegetation, position.x, position.y, position.z)
		case placed.pile != nil:
			r.placeBlockPile(chunk, world, random, *placed.pile, position.x, position.y, position.z)
		case placed.disk != nil:
			r.placeDiskInWorld(chunk, world, random, *placed.disk, position.x, position.y, position.z)
		case placed.bamboo != nil:
			r.placeBamboo(chunk, random, *placed.bamboo, position.x, position.y, position.z)
		case placed.kelp != nil:
			r.placeKelpInWorld(chunk, world, random, position.x, position.y, position.z)
		case placed.multiface != nil:
			r.placeMultifaceInWorld(chunk, world, random, *placed.multiface, position.x, position.y, position.z)
		case placed.fossil != nil:
			r.placeFossil(chunk, random, *placed.fossil, position.x, position.y, position.z)
		case placed.fallenTree != nil:
			r.placeFallenTree(chunk, random, *placed.fallenTree, position.x, position.y, position.z)
		case placed.geode != nil:
			r.placeGeodeExact(chunk, random, *placed.geode, position.x, position.y, position.z)
		case placed.extra != nil:
			r.placeExtra(chunk, world, random, *placed.extra, position.x, position.y, position.z)
		}
	}
}

func treeMinimumWidth(configuration treeConfiguration, treeHeight, layer int) int {
	if configuration.minimumThreeLayers {
		if layer < configuration.minimumSizeLimit {
			return configuration.minimumLower
		}
		if layer >= treeHeight-configuration.minimumUpperLimit {
			return configuration.minimumUpper
		}
		return configuration.minimumMiddle
	}
	if configuration.twoLayers {
		if layer < configuration.minimumSizeLimit {
			return configuration.minimumLower
		}
		return configuration.minimumUpper
	}
	return 0
}

// placeTree 实现 straight/dark_oak/giant/mega_jungle 等树干放置器与
// blob/spruce/pine 树叶放置器。2×2 树干已支持；复杂分叉树仍退化为
// 2×2 主干，minimum_size 只做基础空间检查。
func (r *Router) placeTree(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z int) {
	// 原版 TreeFeature 的最低树干起点为 getMinY()+1；分叉/巨型等专用
	// trunk placer 也必须遵守，不能只在直树干路径检查。
	if y < chunk.MinY+1 {
		return
	}
	r.treeLogs = r.treeLogs[:0]
	r.treeRoots = r.treeRoots[:0]
	switch configuration.trunkType {
	case "minecraft:forking_trunk_placer":
		r.placeForkingTree(chunk, world, random, configuration, x, y, z)
		return
	case "minecraft:fancy_trunk_placer":
		r.placeFancyTree(chunk, world, random, configuration, x, y, z)
		return
	case "minecraft:dark_oak_trunk_placer":
		r.placeDarkOakTree(chunk, world, random, configuration, x, y, z)
		return
	case "minecraft:giant_trunk_placer":
		r.placeGiantTree(chunk, world, random, configuration, x, y, z)
		return
	case "minecraft:mega_jungle_trunk_placer":
		r.placeMegaJungleTree(chunk, world, random, configuration, x, y, z)
		return
	case "minecraft:upwards_branching_trunk_placer":
		r.placeUpwardsTree(chunk, world, random, configuration, x, y, z)
		return
	case "minecraft:bending_trunk_placer":
		r.placeBendingTree(chunk, world, random, configuration, x, y, z)
		return
	case "minecraft:cherry_trunk_placer":
		r.placeCherryTree(chunk, world, random, configuration, x, y, z)
		return
	}
	height := configuration.baseHeight + random.nextIntBounded(configuration.heightRandA+1) + random.nextIntBounded(configuration.heightRandB+1)
	// 原版 TreeFeature 在采样树干高度后检查
	// minY >= getMinY()+1 且 origin.y+trunkHeight+1 <= getMaxY()+1；
	// 不把 foliageHeight 计入上界，也不允许树干落在世界底部一格。
	if height <= 0 || y < chunk.MinY+1 || y+height+1 > chunk.MinY+chunk.Height {
		return
	}
	// 原版 TreeFeature.place 在 placeTrunk 之前先采样 foliageHeight 与
	// foliageRadius；直树干（橡木/白桦等）必须保持这个随机数顺序，否则
	// 后续树的候选位置会整体错位。
	foliageHeight, foliageRadius := r.sampleStraightFoliage(random, configuration, height)
	freeHeight := height
	for checkY := 0; checkY <= height+1; checkY++ {
		radius := treeMinimumWidth(configuration, height, checkY)
		blocked := false
		for dx := -radius; dx <= radius && !blocked; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				block := chunk.BlockAt(x+dx, y+checkY, z+dz)
				if world != nil {
					block = world.BlockAt(x+dx, y+checkY, z+dz)
				}
				if block.IsAir() || block.Name == "minecraft:vine" {
					continue
				}
				freeHeight = checkY - 2
				blocked = true
				break
			}
		}
		if blocked {
			break
		}
	}
	if freeHeight < height && (configuration.minClippedHeight == 0 || freeHeight < configuration.minClippedHeight) {
		return
	}
	if freeHeight < height && freeHeight > 0 {
		height = freeHeight
	}
	width := 1
	switch configuration.trunkType {
	case "minecraft:dark_oak_trunk_placer", "minecraft:giant_trunk_placer", "minecraft:mega_jungle_trunk_placer":
		width = 2
	}
	if configuration.twoLayers {
		limit := configuration.minimumSizeLimit
		if limit <= 0 {
			limit = 1
		}
		// two_layers 的最低层宽度由 limit 控制；2×2 树干至少要求 limit >= 1。
		if width == 2 && limit < 1 {
			return
		}
	}
	if configuration.threeLayers && width == 2 && configuration.minimumSizeLimit <= 0 {
		return
	}
	for dx := 0; dx < width; dx++ {
		for dz := 0; dz < width; dz++ {
			for offset := 0; offset < height; offset++ {
				block := chunk.BlockAt(x+dx, y+offset, z+dz)
				if !block.IsAir() && block.Name != configuration.leaves.Name {
					return
				}
			}
		}
	}
	for dx := 0; dx < width; dx++ {
		for dz := 0; dz < width; dz++ {
			for offset := 0; offset < height; offset++ {
				setTreeBlock(chunk, world, x+dx, y+offset, z+dz, configuration.trunk)
				r.treeLogs = append(r.treeLogs, featurePosition{x: x + dx, y: y + offset, z: z + dz})
			}
		}
	}
	// upwards_branching / cherry / fancy 的枝干近似。
	if configuration.trunkType == "minecraft:upwards_branching_trunk_placer" ||
		configuration.trunkType == "minecraft:cherry_trunk_placer" ||
		configuration.trunkType == "minecraft:fancy_trunk_placer" {
		r.placeTreeBranches(chunk, world, random, configuration, x, y, z, height)
	}
	// 深色橡木/巨型树在主干顶部向外分叉；简单增加两层树干。
	if width == 2 && configuration.trunkType != "minecraft:mega_jungle_trunk_placer" {
		for offset := height - 2; offset < height; offset++ {
			placeBranch := func(bx, by, bz int, place bool) {
				if !place {
					return
				}
				setTreeBlock(chunk, world, bx, by, bz, configuration.trunk)
				if chunk.InRange(bx, by, bz) {
					r.treeLogs = append(r.treeLogs, featurePosition{x: bx, y: by, z: bz})
				}
			}
			placeBranch(x-1, y+offset, z+random.nextIntBounded(2), random.nextBoolean())
			placeBranch(x+width, y+offset, z+random.nextIntBounded(2), random.nextBoolean())
			placeBranch(x+random.nextIntBounded(2), y+offset, z-1, random.nextBoolean())
			placeBranch(x+random.nextIntBounded(2), y+offset, z+width, random.nextBoolean())
		}
	}
	leaves := make([]featurePosition, 0, 64)
	leafX, leafZ := x, z
	if width == 2 {
		leafX, leafZ = x, z
		// 巨型树树冠覆盖 2×2 主干上方；blob 半径加一以接近原版体积。
		configuration.foliageRadius = intProvider{kind: "minecraft:constant", constant: configuration.foliageRadius.sample(random) + 1}
	}
	switch configuration.foliageType {
	case "minecraft:spruce_foliage_placer":
		r.placeSpruceFoliage(chunk, world, random, configuration, leafX, y, leafZ, height, foliageHeight, foliageRadius, &leaves)
	case "minecraft:pine_foliage_placer":
		r.placePineFoliage(chunk, world, random, configuration, leafX, y, leafZ, height, foliageHeight, foliageRadius, &leaves)
	default:
		r.placeBlobFoliage(chunk, world, random, configuration, leafX, y, leafZ, height, foliageHeight, foliageRadius, &leaves)
	}
	r.applyTreeDecorators(chunk, world, random, configuration, x, y, z, height, leaves)
}

func (r *Router) placeTreeBranches(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, configuration treeConfiguration, x, y, z, height int) {
	branchCount := 1
	if configuration.branchCount.kind != "" {
		branchCount = configuration.branchCount.sample(random)
	}
	if branchCount <= 0 {
		branchCount = 1
	}
	if branchCount > 3 {
		branchCount = 3
	}
	for branch := 0; branch < branchCount; branch++ {
		startY := y + height - 2 - random.nextIntBounded(2)
		length := 2
		if configuration.branchHorizontal.kind != "" {
			length = configuration.branchHorizontal.sample(random)
		}
		if length < 1 {
			length = 1
		}
		directions := [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
		direction := directions[random.nextIntBounded(4)]
		bx, bz := x, z
		by := startY
		for step := 0; step < length; step++ {
			bx += direction[0]
			bz += direction[1]
			by++
			if chunk.InRange(bx, by, bz) {
				setTreeBlock(chunk, world, bx, by, bz, configuration.trunk)
				r.treeLogs = append(r.treeLogs, featurePosition{x: bx, y: by, z: bz})
			}
		}
		if chunk.InRange(bx, by+1, bz) {
			r.placeFoliageLayer(chunk, world, random, configuration, bx, by+1, bz, 1, &[]featurePosition{})
		}
	}
}
