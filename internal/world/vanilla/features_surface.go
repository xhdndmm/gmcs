//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"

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
	fluidID := internBlock(fluid)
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
					world.SetBlockID(px, py, pz, blockIDCaveAir)
				} else {
					world.SetBlockID(px, py, pz, fluidID)
				}
			}
		}
	}
	barrier := configuration.barrier.sample(random)
	if barrier.IsAir() {
		return
	}
	barrierID := internBlock(barrier)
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
				world.SetBlockID(px, py, pz, barrierID)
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

var (
	tallSeagrassLowerBlock = SurfaceBlock{Name: "minecraft:tall_seagrass", Properties: map[string]string{"half": "lower"}}
	tallSeagrassUpperBlock = SurfaceBlock{Name: "minecraft:tall_seagrass", Properties: map[string]string{"half": "upper"}}
)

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
	py := treeViewHeightmap(chunk, world, px, pz, "OCEAN_FLOOR") + 1
	// 原版 SeagrassFeature 检查 getBlockState(pos).is(Blocks.WATER)：
	// 气泡柱/含水方块不算（is(WATER) 看方块类型，不是流体标签）。
	if world.BlockAt(px, py, pz).Name != "minecraft:water" {
		return
	}
	tall := random.nextDouble() < float64(configuration.probability)
	// SeagrassBlock 与 TallSeagrassBlock 的 canSurvive 均要求下方为完整坚固面且不是岩浆块；
	// 只有高海草（tall=true）额外要求上方 py+1 也是 water 方块（浅水 1 格深可生短海草）。
	below := world.BlockAt(px, py-1, pz)
	if below.IsAir() || below.HasFluid() || below.Name == "minecraft:magma_block" ||
		!solidRenderBlock(below) {
		return
	}
	if tall {
		above := world.BlockAt(px, py+1, pz)
		if above.Name != "minecraft:water" {
			return
		}
		world.SetBlock(px, py, pz, tallSeagrassLowerBlock)
		world.SetBlock(px, py+1, pz, tallSeagrassUpperBlock)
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
	var state uint16
	var stateLoaded bool
	var stateOK bool
	for key := range s.validBlocks {
		if len(key) > 0 && key[0] == '#' {
			if !stateLoaded {
				stateLoaded = true
				var err error
				state, err = registry.BlockStateID(block.Name)
				stateOK = err == nil
			}
			if stateOK && registry.BlockTagContains(key[1:], state) {
				return true
			}
		}
	}
	return false
}

func (r *Router) placePatch(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, patch patchConfiguration, x, y, z int) {
	if patch.feature == nil || patch.tries <= 0 {
		return
	}
	tries := patch.tries
	if tries > 1024 {
		tries = 1024
	}
	xzSpread := patch.xzSpread
	if xzSpread < 0 {
		xzSpread = 0
	} else if xzSpread > 32 {
		xzSpread = 32
	}
	yzSpread := patch.yzSpread
	if yzSpread < 0 {
		yzSpread = 0
	} else if yzSpread > 32 {
		yzSpread = 32
	}
	for attempt := 0; attempt < tries; attempt++ {
		// RandomPatchFeature 对每个轴调用两次 nextInt(spread+1) 并相减；
		// 不是一次 nextInt(2*spread+1) 再减 spread。两者范围相同，但随机流
		// 消费和分布不同，会从结构中的下一个 feature piece 开始整体错位。
		offsetX := x + random.nextIntBounded(xzSpread+1) - random.nextIntBounded(xzSpread+1)
		offsetY := y + random.nextIntBounded(yzSpread+1) - random.nextIntBounded(yzSpread+1)
		offsetZ := z + random.nextIntBounded(xzSpread+1) - random.nextIntBounded(xzSpread+1)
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
	if !simpleBlockInRange(chunk, world, x, y, z) || !r1603IsAirID(treeViewBlockIDAt(chunk, world, x, y, z)) {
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
	if upper, ok := doublePlantUpperBlock(state); ok {
		if simpleBlockInRange(chunk, world, x, y+1, z) && r1603IsAirID(treeViewBlockIDAt(chunk, world, x, y+1, z)) {
			if world != nil {
				world.SetBlock(x, y+1, z, upper)
			} else {
				chunk.SetBlock(x, y+1, z, upper)
			}
		}
	}
}

var (
	tallGrassUpperBlock = SurfaceBlock{Name: "minecraft:tall_grass", Properties: map[string]string{"half": "upper"}}
	largeFernUpperBlock = SurfaceBlock{Name: "minecraft:large_fern", Properties: map[string]string{"half": "upper"}}
	sunflowerUpperBlock = SurfaceBlock{Name: "minecraft:sunflower", Properties: map[string]string{"half": "upper"}}
	lilacUpperBlock     = SurfaceBlock{Name: "minecraft:lilac", Properties: map[string]string{"half": "upper"}}
	roseBushUpperBlock  = SurfaceBlock{Name: "minecraft:rose_bush", Properties: map[string]string{"half": "upper"}}
	peonyUpperBlock     = SurfaceBlock{Name: "minecraft:peony", Properties: map[string]string{"half": "upper"}}
)

func doublePlantUpperBlock(state SurfaceBlock) (SurfaceBlock, bool) {
	var preset SurfaceBlock
	switch state.Name {
	case "minecraft:tall_grass":
		preset = tallGrassUpperBlock
	case "minecraft:large_fern":
		preset = largeFernUpperBlock
	case "minecraft:sunflower":
		preset = sunflowerUpperBlock
	case "minecraft:lilac":
		preset = lilacUpperBlock
	case "minecraft:rose_bush":
		preset = roseBushUpperBlock
	case "minecraft:peony":
		preset = peonyUpperBlock
	default:
		return SurfaceBlock{}, false
	}
	if len(state.Properties) == 0 {
		return preset, true
	}
	if len(state.Properties) == 1 {
		if _, ok := state.Properties["half"]; ok {
			return preset, true
		}
	}
	properties := make(map[string]string, len(state.Properties)+1)
	for key, value := range state.Properties {
		properties[key] = value
	}
	properties["half"] = "upper"
	return SurfaceBlock{Name: state.Name, Properties: properties}, true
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
	case "minecraft:short_grass", "minecraft:fern", "minecraft:bush", "minecraft:firefly_bush",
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
		// 1.21.11 MushroomBlock.canSurvive：下方属于 #minecraft:mushroom_grow_block
		// 时无视光照；否则要求下方 isSolidRender 且 rawBrightness < 13（含方块光照与主世界天光）。
		below := treeViewBlockAt(chunk, world, x, y-1, z)
		if state, ok := blockStateIDForPredicate(below); ok &&
			registry.BlockTagContains("minecraft:mushroom_grow_block", state) {
			return true
		}
		if !solidRenderBlock(below) {
			return false
		}
		if mushroomHasBrightBlockLight(chunk, world, x, y, z) {
			return false
		}
		// 主世界（has_skylight=true）露天位置天光 15 >= 13，上方必须有遮光方块才能存活。
		if chunk != nil && chunk.MinY < 0 {
			for sy := y + 1; sy < chunk.MinY+chunk.Height; sy++ {
				above := treeViewBlockAt(chunk, world, x, sy, z)
				if !above.IsAir() && (solidRenderBlock(above) || isLeafBlock(above.Name)) {
					return true
				}
			}
			return false
		}
		return true
	case "minecraft:short_dry_grass", "minecraft:tall_dry_grass":
		// 1.21.11 DryVegetationBlock.mayPlaceOn：#minecraft:dry_vegetation_may_place_on。
		below := treeViewBlockAt(chunk, world, x, y-1, z)
		return lakeBlockInTag(below, "minecraft:dry_vegetation_may_place_on")
	case "minecraft:lily_pad":
		// 1.21.11 WaterlilyBlock.mayPlaceOn：下方为水（源/流动水）或冰，且当前位置无流体。
		cur := treeViewBlockAt(chunk, world, x, y, z)
		if cur.HasFluid() {
			return false
		}
		below := treeViewBlockAt(chunk, world, x, y-1, z)
		return below.Name == "minecraft:water" || below.Name == "minecraft:ice" || below.Name == "minecraft:frosted_ice"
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
		vegetation.waterlogged = placed.kind == "minecraft:waterlogged_vegetation_patch"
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
	r.features.jsonCacheMu.RLock()
	cached, ok := r.features.refCache[string(raw)]
	r.features.jsonCacheMu.RUnlock()
	if ok {
		return cached, nil
	}
	ref, err := parseFeatureRef(raw)
	if err != nil {
		return nil, err
	}
	r.features.jsonCacheMu.Lock()
	if r.features.refCache == nil {
		r.features.refCache = make(map[string]*featureRef)
	}
	r.features.refCache[string(raw)] = ref
	r.features.jsonCacheMu.Unlock()
	return ref, nil
}

func (r *Router) applyFeatureRef(chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, ref *featureRef, x, y, z int) {
	if world == nil {
		world = r.newFeatureWorld(chunk)
	}
	if len(ref.inline) == 0 {
		if nested, ok := r.features.placed[ref.name]; ok {
			// 1.21.11 的部分选择器条目直接引用 placed_feature（例如
			// trees_grove 的 pine_on_snow/spruce_on_snow）。此时必须完整执行
			// 该 placed_feature 的 placement 链，不能只保留 predicate/heightmap，
			// 否则嵌套条目的 count/in_square/height_range 会让整棵树静默丢失。
			combined := nested
			if len(ref.placements) > 0 {
				merged := make([]placementModifier, len(nested.placements)+len(ref.placements))
				copy(merged, nested.placements)
				copy(merged[len(nested.placements):], ref.placements)
				combined.placements = merged
			}
			r.applyPlacedFeatureFrom(chunk, world, random, combined, nil, featurePosition{x: x, y: y, z: z})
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
		r.features.jsonCacheMu.RLock()
		cached, ok := r.features.inlineConfigured[string(raw)]
		r.features.jsonCacheMu.RUnlock()
		if ok {
			placed = cached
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
			r.features.jsonCacheMu.Lock()
			if r.features.inlineConfigured == nil {
				r.features.inlineConfigured = make(map[string]placedFeature)
			}
			r.features.inlineConfigured[string(raw)] = cached
			r.features.jsonCacheMu.Unlock()
		}
	}

	// 内层 placed feature 的 placement 链必须按原版 Stream.flatMap 的逐位置
	// 递归语义执行；旧实现按 modifier 逐个批量处理，会在 count/height_range/
	// in_square 交错时改变随机数消费顺序。这里统一复用 applyPlacedFeatureFrom。
	if len(ref.placements) > 0 {
		placed.placements = ref.placements
		r.applyPlacedFeatureFrom(chunk, world, random, placed, nil, featurePosition{x: x, y: y, z: z})
		return
	}
	r.placePlacedFeatureAt(chunk, world, random, placed, featurePosition{x: x, y: y, z: z})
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
	// 原版 TreeFeature.place 在 placeTrunk 之前先采样 foliageHeight 与
	// foliageRadius；直树干（橡木/白桦等）必须保持这个随机数顺序，否则
	// 后续树的候选位置会整体错位。
	foliageHeight, foliageRadius := r.sampleStraightFoliage(random, configuration, height)
	freeHeight, ok := r.treeFits(chunk, world, configuration, x, y, z, height)
	if !ok {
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
	// StraightTrunkPlacer.placeTrunk：先 placeDirt，再逐格 placeLog。
	// placeLog 只在空气/#replaceable_by_trees 写入，不能覆盖其它原木；
	// 逐格失败不返回，树干仍继续向上并返回顶部 foliage attachment。
	for dx := 0; dx < width; dx++ {
		for dz := 0; dz < width; dz++ {
			r.setTreeDirt(chunk, world, configuration, random, x+dx, y-1, z+dz)
			for offset := 0; offset < height; offset++ {
				r.placeTreeLog(chunk, world, configuration, random, x+dx, y+offset, z+dz)
			}
		}
	}
	// upwards_branching / cherry / fancy 的枝干近似。
	if configuration.trunkType == "minecraft:upwards_branching_trunk_placer" ||
		configuration.trunkType == "minecraft:cherry_trunk_placer" ||
		configuration.trunkType == "minecraft:fancy_trunk_placer" {
		r.placeTreeBranches(chunk, world, random, configuration, x, y, z, height)
	}
	var leavesBuf [64]featurePosition
	leaves := leavesBuf[:0]
	leafX, leafZ := x, z
	switch configuration.foliageType {
	case "minecraft:spruce_foliage_placer":
		r.placeSpruceFoliage(chunk, world, random, configuration, leafX, y, leafZ, height, foliageHeight, foliageRadius, &leaves)
	case "minecraft:pine_foliage_placer":
		r.placePineFoliage(chunk, world, random, configuration, leafX, y, leafZ, height, foliageHeight, foliageRadius, &leaves)
	case "minecraft:bush_foliage_placer":
		r.placeBushFoliage(chunk, world, random, configuration, leafX, y, leafZ, height, foliageHeight, foliageRadius, &leaves)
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
	var branchLeavesBuf [16]featurePosition
	for branch := 0; branch < branchCount; branch++ {
		startY := y + height - 2 - random.nextIntBounded(2)
		length := 2
		if configuration.branchHorizontal.kind != "" {
			length = configuration.branchHorizontal.sample(random)
		}
		if length < 1 {
			length = 1
		}
		directions := [4][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}}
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
			bl := branchLeavesBuf[:0]
			r.placeFoliageLayer(chunk, world, random, configuration, bx, by+1, bz, 1, &bl)
		}
	}
}

// mushroomHasBrightBlockLight 检查 (x, y, z) 处的方块光照是否 >= 13。
// 原版最大方块发光为 15（熔岩/火/萤石/菌光体等），每次传播至少衰减 max(1, lightBlock)，
// 因此距离 >= 3 的光源最多贡献 15 - 3 = 12 < 13；只需精确检查 1 跳（发光 >= 14）与
// 经由 lightBlock <= 1 透光邻居的 2 跳（发光 >= 15）即可与 BlockLightEngine 完全等价。
func mushroomHasBrightBlockLight(chunk *GeneratedChunk, world *featureWorld, x, y, z int) bool {
	blockLightAttrs := func(bx, by, bz int) (emission, lightBlock uint8) {
		id := treeViewBlockIDAt(chunk, world, bx, by, bz)
		if r1603IsAirID(id) {
			return 0, 0
		}
		b := SurfaceBlockByID(id)
		if b.IsAir() {
			return 0, 0
		}
		state, ok := blockStateIDForPredicate(b)
		if !ok {
			return 0, 0
		}
		return registry.BlockLightAttributes(state)
	}
	for _, d1 := range r1603CardDirs {
		n1x, n1y, n1z := x+d1[0], y+d1[1], z+d1[2]
		em1, lb1 := blockLightAttrs(n1x, n1y, n1z)
		if em1 >= 14 {
			return true
		}
		if lb1 > 1 {
			continue
		}
		for _, d2 := range r1603CardDirs {
			if d2[0] == -d1[0] && d2[1] == -d1[1] && d2[2] == -d1[2] {
				continue
			}
			em2, _ := blockLightAttrs(n1x+d2[0], n1y+d2[1], n1z+d2[2])
			if em2 >= 15 {
				return true
			}
		}
	}
	return false
}
