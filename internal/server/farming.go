//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"slices"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 农业系统：锄头耕地、作物种植、作物随机刻生长、耕地湿度与骨粉催熟。
//
// 原版对照（1.21.11 服务端字节码，映射来自官方 server_mappings）：
//   - HoeItem.useOn（dlj）：可耕作方块表 = 草方块/土径/泥土 → 耕地、
//     砂土 → 泥土、缠根泥土 → 泥土并掉落 1 个垂滴根须；要求点击面不是
//     底面且目标上方是空气；播放 item.hoe.till、消耗 1 点耐久；
//   - CropBlock.randomTick/getGrowthSpeed/performBonemeal（ebp）、
//     NetherWartBlock.randomTick（efg）；
//   - FarmBlock.randomTick（ecs）：4 格内水面 → 湿度 7；否则湿度递减，
//     湿度 0 且上方不是 maintains_farmland 标签方块时变为泥土；
//   - BoneMealItem.useOn/applyBonemeal（dkd）：对可催熟方块先作用于被点击
//     方块、再作用于点击面外侧方块；成功时消耗 1 个骨粉并广播世界事件 1505；
//   - 洞穴藤蔓：cave_vines 是带 age 的生长尖端、cave_vines_plant 是本体，
//     随机刻向下生长（GrowingPlantHeadBlock，age 上限 25）、浆果再生，
//     右键采摘浆果（CaveVines.use，掉落发光浆果并清除 berries）。
//   - 普通藤蔓/垂泪藤/缠怨藤：vine 随机刻沿实心面扩散（VineBlock.randomTick
//     的近似）；weeping_vines/twisting_vines 按 GrowingPlantHeadBlock 的 age
//     上限 25 向下/向上生长（见 vines.go）。
//   - BuddingAmethystBlock.randomTick：紫水晶母岩的随机刻推进相邻的紫水晶
//     芽/簇（母岩本身不变，芽/簇没有随机刻）。
//
// 已知近似（见 docs/TODO.md 已知限制）：
//   - 光照使用光照引擎的 getRawBrightness，室内火把/玻璃温室与树荫按光照值判定；
//   - 随机刻按模拟距离过滤（无玩家时保留测试/预热的确定性全量路径）；
//   - 洞穴藤蔓的向下生长概率 10%、浆果出现概率 11% 取自原版
//     GrowingPlantHeadBlock/CaveVinesBlock 的常量，但未与 1.21.11 字节码核对；
//     采摘后把 cave_vines 的 age 重置为 0、骨粉优先补浆果按 batch 7 规格实现，
//     原版 CaveVines.use/performBonemeal 是否如此未核对。

const (
	// cropRandomTickNumerator/cropRandomTickDenominator 是每个方块每 tick
	// 被随机刻选中的概率。原版每 section（4096 格）每 tick 选 3 个随机位置。
	cropRandomTickNumerator   = 3
	cropRandomTickDenominator = 4096
	// cropGrowthLight 是作物随机刻生长要求的最低光照（原版 getRawBrightness >= 9）。
	cropGrowthLight = 9
	// cropPlaceLight 是作物 canSurvive 要求的最低光照（原版 >= 8）。
	cropPlaceLight = 8
	// farmlandWaterRadius 是耕地判定“附近有水”的水平半径与竖直范围。
	farmlandWaterRadius = 4
	// boneMealGrowthEvent 是骨粉催熟的世界事件（原版 LevelEvent 1505，
	// 数据值为冒出的粒子数 15）。
	boneMealGrowthEvent = 1505
)

// plantableCrops 是物品名 → 可种植的作物方块名（BlockItem 放置出的方块）。
var plantableCrops = map[string]string{
	"minecraft:wheat_seeds":       "minecraft:wheat",
	"minecraft:beetroot_seeds":    "minecraft:beetroots",
	"minecraft:carrot":            "minecraft:carrots",
	"minecraft:potato":            "minecraft:potatoes",
	"minecraft:torchflower_seeds": "minecraft:torchflower_crop",
	"minecraft:nether_wart":       "minecraft:nether_wart",
	"minecraft:melon_seeds":       "minecraft:melon_stem",
	"minecraft:pumpkin_seeds":     "minecraft:pumpkin_stem",
	"minecraft:pitcher_pod":       "minecraft:pitcher_crop",
}

// growableCropBlocks 是登记进随机刻表的方块（作物由 registry.BlockStateAge
// 支持；nether_wart 使用独立的 1/10 增长规则，其余使用 CropBlock 生长公式）。
// 紫水晶母岩没有 age 属性，随机刻推进相邻的紫水晶芽/簇（见
// tickBuddingAmethystAt）；滴水石锥同样没有 age 属性，随机刻执行水滴转移
// （见 tickPointedDripstoneAt）。
var growableCropBlocks = []string{
	"minecraft:wheat",
	"minecraft:beetroots",
	"minecraft:carrots",
	"minecraft:potatoes",
	"minecraft:torchflower_crop",
	"minecraft:nether_wart",
	"minecraft:cocoa",
	"minecraft:melon_stem",
	"minecraft:pumpkin_stem",
	"minecraft:pitcher_crop",
	"minecraft:chorus_flower",
	"minecraft:sugar_cane",
	"minecraft:sweet_berry_bush",
	// 洞穴藤蔓：cave_vines 是带 age 的生长尖端，cave_vines_plant 是本体
	// （本体不生长，但随机刻会再生浆果），两者都参与随机刻。
	"minecraft:cave_vines",
	"minecraft:cave_vines_plant",
	// 藤蔓：vine 随机刻沿实心面扩散/补面；weeping_vines（向下）与
	// twisting_vines（向上）是带 age 的生长尖端。对应的 *_vines_plant 本体
	// 没有随机刻行为，不登记。
	"minecraft:vine",
	"minecraft:weeping_vines",
	"minecraft:twisting_vines",
	"minecraft:budding_amethyst",
	// 滴水石锥不是作物，但复用同一张随机刻登记表执行水滴转移
	// （tickPointedDripstoneAt）；只有锥体起点会实际生效。
	"minecraft:pointed_dripstone",
	// 草方块/菌丝体/菌岩没有 age 属性，随机刻执行扩散或退化
	// （见 block_spread.go）；同样复用随机刻登记表。
	"minecraft:grass_block",
	"minecraft:mycelium",
	"minecraft:crimson_nylium",
	"minecraft:warped_nylium",
	// 树苗没有 age 属性，随机刻按 1/7 概率长成小树或 2×2 巨型树
	// （见 trees.go）。
	"minecraft:oak_sapling",
	"minecraft:birch_sapling",
	"minecraft:spruce_sapling",
	"minecraft:jungle_sapling",
	"minecraft:dark_oak_sapling",
}

// cocoaBlockName 是可可豆方块名。
const cocoaBlockName = "minecraft:cocoa"

// farmlandBlockName 是耕地方块名（原版 1.20.5+ 类名为 FarmBlock）。
const farmlandBlockName = "minecraft:farmland"

// farmSection 标识一个 16×16×16 的随机刻 section（y 为 0..23 的 section 序号）。
// 草方块按 section 抽样，避免在 registry 中保存每个草方块。
type farmSection struct {
	dim  world.Dimension
	x, z int32
	y    uint8
}

// farmSectionEntry 是随机刻 section 注册表的一项：section 坐标 + 所属区块
// 指针（抽样时直接使用，避免每 tick 查世界缓存）。
type farmSectionEntry struct {
	section farmSection
	chunk   *world.Chunk
}

// sectionOf 返回方块坐标所属的 farmSection。
func sectionOf(dim world.Dimension, x, y, z int) farmSection {
	sectionY := floorDiv(y-world.WorldMinY, world.SectionSize)
	if sectionY < 0 {
		sectionY = 0
	} else if sectionY >= world.SectionCount {
		sectionY = world.SectionCount - 1
	}
	return farmSection{
		dim: dim,
		x:   int32(floorDiv(x, world.SectionSize)),
		z:   int32(floorDiv(z, world.SectionSize)),
		y:   uint8(sectionY),
	}
}

// floorDiv 是负数也向负无穷取整的整数除法（与 world 包内部实现一致）。
func floorDiv(a, b int) int {
	q := a / b
	if a%b != 0 && (a < 0) != (b < 0) {
		q--
	}
	return q
}

// registerGrassAt 把草方块所在 section 加入随机刻集合（不逐方块登记）。
// chunk 为所属区块指针（可为 nil，此时按坐标查询）；保存指针让随机刻
// 抽样不需要每 tick 重新查世界缓存（世界缓存读锁在 300 玩家时是热点）。
func (s *Server) registerGrassAt(dim world.Dimension, chunk *world.Chunk, x, y, z int) {
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	section := sectionOf(dim, x, y, z)
	if chunk == nil {
		if w := s.worldFor(dim); w != nil {
			chunk, _ = w.ChunkAt(world.ChunkPos{X: int(section.x), Z: int(section.z)})
		}
	}
	s.farmMu.Lock()
	if s.grassSections == nil {
		s.grassSections = make(map[farmSection]struct{})
	}
	s.grassSections[section] = struct{}{}
	if s.randomTickSections == nil {
		s.randomTickSections = make(map[farmSection]*world.Chunk)
	}
	s.randomTickSections[section] = chunk
	s.farmMu.Unlock()
}

// sectionSampledRandomTickBlocks 是“世界生成中会大量出现、且随机刻行为不依赖
// 逐方块状态”的方块名。这些方块按 section 抽样（原版每 section 每 tick 3 个
// 随机位置），而不是逐方块登记：一片洞穴藤蔓/藤蔓/甘蔗/菌岩可能有上万方块，
// 逐方块遍历注册表会让 tick 成本随已加载地表面积线性增长。
//
// 抽样与原版语义一致：每个 section 固定 3 个候选位置，命中随机刻方块才推进；
// 对“section 内全为该方块”的密度，其单位方块期望与被替换的逐方块 3/4096
// 概率相同。
var sectionSampledRandomTickBlocks = map[string]struct{}{
	"minecraft:vine":              {},
	"minecraft:cave_vines":        {},
	"minecraft:cave_vines_plant":  {},
	"minecraft:weeping_vines":     {},
	"minecraft:twisting_vines":    {},
	"minecraft:sugar_cane":        {},
	"minecraft:pointed_dripstone": {},
	"minecraft:budding_amethyst":  {},
	"minecraft:mycelium":          {},
	"minecraft:crimson_nylium":    {},
	"minecraft:warped_nylium":     {},
}

// isSectionSampledRandomTick 报告方块名是否按 section 抽样。
func isSectionSampledRandomTick(name string) bool {
	_, ok := sectionSampledRandomTickBlocks[name]
	return ok
}

// registerRandomTickSection 把方块所在 section 加入随机刻抽样集合。
// chunk 为所属区块指针（可为 nil，此时按坐标查询）。
func (s *Server) registerRandomTickSection(dim world.Dimension, chunk *world.Chunk, x, y, z int) {
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	section := sectionOf(dim, x, y, z)
	if chunk == nil {
		if w := s.worldFor(dim); w != nil {
			chunk, _ = w.ChunkAt(world.ChunkPos{X: int(section.x), Z: int(section.z)})
		}
	}
	s.farmMu.Lock()
	if s.randomTickSections == nil {
		s.randomTickSections = make(map[farmSection]*world.Chunk)
	}
	s.randomTickSections[section] = chunk
	s.farmMu.Unlock()
}

// netherWartBlockName 是下界疣方块名。
const netherWartBlockName = "minecraft:nether_wart"

// 洞穴藤蔓（发光浆果）：1.21.11 的 cave_vines 只有 age(0..25) 与 berries
// 两个属性（没有 waterlogged），cave_vines_plant 只有 berries。
const (
	caveVinesBlockName      = "minecraft:cave_vines"
	caveVinesPlantBlockName = "minecraft:cave_vines_plant"
	// caveVinesMaxAge 是 cave_vines 的 age 上限（原版 AGE_25）。
	caveVinesMaxAge = 25
	// caveVinesGrowPercent 是随机刻向下生长一格的百分比概率（原版
	// GrowingPlantHeadBlock 的 growthChance 0.1，近似值见文件头）。
	caveVinesGrowPercent = 10
	// caveVinesBerryPercent 是新长出的藤蔓带浆果、以及无浆果藤蔓长出浆果的
	// 百分比概率（原版 CaveVinesBlock.CHANCE_OF_BERRIES_ON_GROWTH 0.11）。
	caveVinesBerryPercent = 11
	// glowBerriesItemName 是采摘与破坏洞穴藤蔓掉落的物品。
	glowBerriesItemName = "minecraft:glow_berries"
)

// growableCropStateTable 是按方块状态 ID 索引的“可生长作物”位表。
// 区块加载扫描与随机刻路径会逐方块查询，使用 O(1) 数组而不是名称查找。
var growableCropStateTable = sync.OnceValue(func() []bool {
	maxState := uint16(0)
	ranges := make([]registry.BlockStateRange, 0, len(growableCropBlocks))
	for _, name := range growableCropBlocks {
		defaultState, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(defaultState)
		if !ok {
			continue
		}
		ranges = append(ranges, r)
		if r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]bool, int(maxState)+1)
	for _, r := range ranges {
		for state := int(r.Start); state <= int(r.End); state++ {
			table[state] = true
		}
	}
	return table
})

// isGrowableCropState 报告方块状态是否为已实现随机刻生长的作物。
func isGrowableCropState(state uint16) bool {
	table := growableCropStateTable()
	return int(state) < len(table) && table[state]
}

// isFarmlandState 报告方块状态是否为耕地（任意含水量）。
func isFarmlandState(state uint16) bool {
	return registry.IsPropertyBlockState(farmlandBlockName, state)
}

// registerCrop 登记一个作物位置（随机刻生长用）。
func (s *Server) registerCrop(dim world.Dimension, x, y, z int) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.farmMu.Lock()
	if s.crops == nil {
		s.crops = make(map[containerKey]struct{})
	}
	s.crops[key] = struct{}{}
	s.farmMu.Unlock()
}

// unregisterCrop 取消作物登记。
func (s *Server) unregisterCrop(dim world.Dimension, x, y, z int) {
	s.farmMu.Lock()
	delete(s.crops, containerKey{dim: dim, x: x, y: y, z: z})
	s.farmMu.Unlock()
}

// registerFarmland 登记一块耕地（随机刻湿度与退化用）。
func (s *Server) registerFarmland(dim world.Dimension, x, y, z int) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.farmMu.Lock()
	if s.farmlands == nil {
		s.farmlands = make(map[containerKey]struct{})
	}
	s.farmlands[key] = struct{}{}
	s.farmMu.Unlock()
}

// unregisterFarmland 取消耕地登记。
func (s *Server) unregisterFarmland(dim world.Dimension, x, y, z int) {
	s.farmMu.Lock()
	delete(s.farmlands, containerKey{dim: dim, x: x, y: y, z: z})
	s.farmMu.Unlock()
}

// unregisterFarm 取消同一位置上的作物与耕地登记（方块被移除时调用）。
func (s *Server) unregisterFarm(dim world.Dimension, x, y, z int) {
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.farmMu.Lock()
	delete(s.crops, key)
	delete(s.farmlands, key)
	s.farmMu.Unlock()
}

var r2107DirtStateID = sync.OnceValues(func() (uint16, bool) {
	id, ok := registry.BlockStateIDs["minecraft:dirt"]
	return id, ok
})

// dropFarmBlocksInChunks 丢弃已从内存卸载的区块中的作物/耕地登记。
// 重新加载时由 registerLoadedChunkBlocks 的增量扫描重新登记。
func (s *Server) dropFarmBlocksInChunks(dim world.Dimension, unloaded []world.ChunkPos) {
	if len(unloaded) == 0 {
		return
	}
	type chunkKey [2]int
	var keys map[chunkKey]struct{}
	useLinear := len(unloaded) <= 16
	if !useLinear {
		keys = make(map[chunkKey]struct{}, len(unloaded))
		for _, pos := range unloaded {
			keys[chunkKey{pos.X, pos.Z}] = struct{}{}
		}
	}
	contains := func(cx, cz int) bool {
		if useLinear {
			for _, pos := range unloaded {
				if pos.X == cx && pos.Z == cz {
					return true
				}
			}
			return false
		}
		_, ok := keys[chunkKey{cx, cz}]
		return ok
	}
	s.farmMu.Lock()
	for key := range s.crops {
		if key.dim != dim {
			continue
		}
		if contains(key.x>>4, key.z>>4) {
			delete(s.crops, key)
		}
	}
	for key := range s.farmlands {
		if key.dim != dim {
			continue
		}
		if contains(key.x>>4, key.z>>4) {
			delete(s.farmlands, key)
		}
	}
	for key := range s.copperBlocks {
		if key.dim != dim {
			continue
		}
		if contains(key.x>>4, key.z>>4) {
			delete(s.copperBlocks, key)
		}
	}
	for section := range s.grassSections {
		if section.dim != dim {
			continue
		}
		if contains(int(section.x), int(section.z)) {
			delete(s.grassSections, section)
		}
	}
	for section := range s.randomTickSections {
		if section.dim != dim {
			continue
		}
		if contains(int(section.x), int(section.z)) {
			delete(s.randomTickSections, section)
		}
	}
	s.farmMu.Unlock()
}

// tickCrops 推进作物与耕地的随机刻（由主 tick 每帧调用）。
// 每个已登记位置按 3/4096 的概率被选中，与原版“每 section 3 个随机位置”
// 的期望一致。
func (s *Server) tickCrops() {
	// 先按每方块 3/4096 的概率筛选本帧需要推进的位置，只把选中的键复制到
	// scratch。草方块等常见方块会大量登记，旧实现对全表逐键复制并逐键查询
	// 世界/区块，单 tick 成本随已加载地表面积线性增长。
	speed := s.rules.randomTickSpeedValue()
	var (
		crops     []containerKey
		farmlands []containerKey
		copper    []containerKey
		entries   []farmSectionEntry
	)
	s.farmMu.RLock()
	hasRandom := len(s.crops) > 0 || len(s.farmlands) > 0 || len(s.copperBlocks) > 0
	if hasRandom && speed > 0 {
		rngState := s.nextRandom()
		crops, rngState = s.selectFarmTicksWithState(&s.farmCropScratch, s.crops, speed, rngState)
		farmlands, rngState = s.selectFarmTicksWithState(&s.farmFarmlandScratch, s.farmlands, speed, rngState)
		copper, _ = s.selectFarmTicksWithState(&s.farmCopperScratch, s.copperBlocks, speed, rngState)
	} else {
		s.farmCropScratch = s.farmCropScratch[:0]
		s.farmFarmlandScratch = s.farmFarmlandScratch[:0]
		s.farmCopperScratch = s.farmCopperScratch[:0]
	}
	if speed > 0 && len(s.randomTickSections) > 0 {
		entries = s.randomSectionScratch[:0]
		for section, chunk := range s.randomTickSections {
			entries = append(entries, farmSectionEntry{section: section, chunk: chunk})
		}
		s.randomSectionScratch = entries[:0]
	}
	s.farmMu.RUnlock()
	if len(crops) == 0 && len(farmlands) == 0 && len(copper) == 0 && len(entries) == 0 {
		return
	}
	// 随机刻只推进模拟距离内的位置；没有玩家时（测试/控制台预热）保留
	// 旧的确定性路径，避免离线测试与生成工具被距离过滤。
	players := s.playerSnapshot()
	limitSq := 0.0
	if len(players) > 0 {
		limit := s.mobSimulationDistance()
		limitSq = limit * limit
	}
	type r1506PlayerPos struct {
		dim  world.Dimension
		x, z float64
	}
	var posBuf [16]r1506PlayerPos
	playerPositions := posBuf[:0]
	for _, player := range players {
		if player == nil {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		playerPositions = append(playerPositions, r1506PlayerPos{
			dim: player.dimensionID(),
			x:   px,
			z:   pz,
		})
	}
	inSimulation := func(key containerKey) bool {
		if len(players) == 0 {
			return true
		}
		kx, kz := float64(key.x), float64(key.z)
		for _, pp := range playerPositions {
			if pp.dim != key.dim {
				continue
			}
			dx, dz := pp.x-kx, pp.z-kz
			if dx*dx+dz*dz <= limitSq {
				return true
			}
		}
		return false
	}
	for _, key := range crops {
		if inSimulation(key) {
			s.tickCropAt(key)
		}
	}
	for _, key := range farmlands {
		if inSimulation(key) {
			s.tickFarmlandAt(key)
		}
	}
	for _, key := range copper {
		if inSimulation(key) {
			s.tickCopperAt(key)
		}
	}
	if len(entries) > 0 {
		s.tickSampledSectionsWithEntries(players, int(speed), entries)
	}
}

// randomTickSampleTable 把方块状态 ID 映射到 section 抽样的随机刻种类：
//
//	0 = 不在 section 抽样集合内
//	1 = 草方块（需要精确抽样点距离判定）
//	2 = 其它 section 抽样方块（藤蔓/洞穴藤蔓/甘蔗/菌岩等）
//
// 随机刻热路径每个抽样点都要判定方块种类；使用 O(1) 数组而不是
// BlockNameByState 的 map 查找 + 字符串比较。
var randomTickSampleTable = sync.OnceValue(func() []uint8 {
	const (
		kindGrass = 1
		kindOther = 2
	)
	table := growableCropStateTable()
	// growableCropStateTable 只覆盖可生长作物；section 抽样方块集合与它
	// 并不完全重合，因此按名字分别填充。
	result := make([]uint8, len(table))
	fill := func(name string, kind uint8) {
		defaultState, ok := registry.BlockStateIDs[name]
		if !ok {
			return
		}
		r, ok := registry.BlockStateRangeOf(defaultState)
		if !ok {
			return
		}
		if int(r.End) >= len(result) {
			grown := make([]uint8, int(r.End)+1)
			copy(grown, result)
			result = grown
		}
		for state := int(r.Start); state <= int(r.End); state++ {
			result[state] = kind
		}
	}
	fill(grassBlockName, kindGrass)
	for name := range sectionSampledRandomTickBlocks {
		fill(name, kindOther)
	}
	return result
})

// tickSampledSections 对每个含随机刻方块的 section 抽 3 个随机位置执行随机刻。
// 原版每 tick 每个 section 选择 3 个随机方块位置；旧实现对每个已登记草方块/
// 藤蔓独立掷 3/4096，二者期望相同，但旧实现的每 tick 成本与方块数成正比。
//
// 抽样点若不是随机刻方块（被替换/未加载）直接跳过。注册表保存了区块指针，
// 每 section 只需一次 Chunk.SampleSectionStates 读锁（3 个位置一次锁），
// 不再每 tick 通过世界缓存查区块。section 卸载时由 dropFarmBlocksInChunks
// 清理注册（连同区块指针）。
func (s *Server) tickSampledSections(players []*session) {
	speed := int(s.rules.randomTickSpeedValue())
	if speed <= 0 {
		return
	}
	s.farmMu.RLock()
	entries := s.randomSectionScratch[:0]
	for section, chunk := range s.randomTickSections {
		entries = append(entries, farmSectionEntry{section: section, chunk: chunk})
	}
	s.farmMu.RUnlock()
	s.randomSectionScratch = entries[:0]
	if len(entries) == 0 {
		return
	}
	s.tickSampledSectionsWithEntries(players, speed, entries)
}

func (s *Server) tickSampledSectionsWithEntries(players []*session, speed int, entries []farmSectionEntry) {
	if s.deterministicOrder {
		slices.SortFunc(entries, func(left, right farmSectionEntry) int {
			a, b := left.section, right.section
			if a.dim != b.dim {
				if a.dim < b.dim {
					return -1
				}
				return 1
			}
			if a.x != b.x {
				if a.x < b.x {
					return -1
				}
				return 1
			}
			if a.z != b.z {
				if a.z < b.z {
					return -1
				}
				return 1
			}
			if a.y < b.y {
				return -1
			}
			if a.y > b.y {
				return 1
			}
			return 0
		})
	}
	limit := s.mobSimulationDistance()
	limitSq := limit * limit
	// 先用合并包围盒粗筛 section 所在区块列：这是精确圆距离判定的
	// 超集，不会减少任何原本会推进的 section。包围盒每条 farmSimRefreshTicks
	// 重建一次，把每 section × 每玩家的距离比较降到每 section 一次包含判断。
	boxes := s.farmSimBoxes(players, limit)
	table := randomTickSampleTable()
	for _, entry := range entries {
		section := entry.section
		if !farmSimBoxContains(boxes, section.dim, int(section.x), int(section.z)) {
			continue
		}
		chunk := entry.chunk
		if chunk == nil {
			continue
		}
		baseX := int(section.x) << 4
		baseZ := int(section.z) << 4
		baseY := world.WorldMinY + int(section.y)*world.SectionSize
		for remaining := speed; remaining > 0; {
			batch := 3
			if remaining < batch {
				batch = remaining
			}
			remaining -= batch
			var coords [3][3]int
			for i := 0; i < batch; i++ {
				coords[i][0] = s.nextInt(16)
				coords[i][1] = s.nextInt(16)
				coords[i][2] = s.nextInt(16)
			}
			states := chunk.SampleSectionStates(int(section.y), &coords)
			for i := 0; i < batch; i++ {
				state := states[i]
				if int(state) >= len(table) {
					continue
				}
				kind := table[state]
				if kind == 0 {
					continue
				}
				key := containerKey{dim: section.dim, x: baseX + coords[i][0], y: baseY + coords[i][1], z: baseZ + coords[i][2]}
				if kind == 1 {
					// 草方块保留精确的抽样点距离判定（与原行为一致）。
					if !grassInSimulation(players, key, limitSq) {
						continue
					}
					s.tickCropAt(key)
					continue
				}
				s.tickSampledFarmBlockAt(key)
			}
		}
	}
}

// grassInSimulation 与 tickCrops 的距离过滤一致；草方块对每个抽样点做精确
// 平方距离比较，避免 math.Hypot。
func grassInSimulation(players []*session, key containerKey, limitSq float64) bool {
	if len(players) == 0 {
		return true
	}
	for _, player := range players {
		if player == nil || player.dimensionID() != key.dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx, dz := px-float64(key.x), pz-float64(key.z)
		if dx*dx+dz*dz <= limitSq {
			return true
		}
	}
	return false
}

// selectFarmTicks 遍历随机刻注册表，按原版“每方块每 tick 3/4096”的概率
// 选出本帧要推进的位置，并写入复用的临时切片（tick 单线程持有，避免每帧
// 重新分配）。调用方需持有 farmMu 读锁。
func (s *Server) selectFarmTicks(dst *[]containerKey, source map[containerKey]struct{}) []containerKey {
	speed := s.rules.randomTickSpeedValue()
	if len(source) == 0 || speed <= 0 {
		*dst = (*dst)[:0]
		return *dst
	}
	out, _ := s.selectFarmTicksWithState(dst, source, speed, s.nextRandom())
	return out
}

func (s *Server) selectFarmTicksWithState(dst *[]containerKey, source map[containerKey]struct{}, speed int32, state uint64) ([]containerKey, uint64) {
	out := (*dst)[:0]
	if len(source) == 0 || speed <= 0 {
		*dst = out
		return out, state
	}
	threshold := uint64(speed)
	always := threshold >= cropRandomTickDenominator
	for key := range source {
		state += 0x9e3779b97f4a7c15
		z := state
		z = (z ^ (z >> 30)) * 0xbf58476d1ce4e5b9
		z = (z ^ (z >> 27)) * 0x94d049bb133111eb
		z ^= z >> 31
		if always || (z&(cropRandomTickDenominator-1)) < threshold {
			out = append(out, key)
		}
	}
	*dst = out
	return out, state
}

// tickCropAt 对单个已登记作物位置执行一次随机刻。
func (s *Server) tickCropAt(key containerKey) {
	s.tickFarmBlockAt(key, true)
}

// tickSampledFarmBlockAt 对 section 抽样出的位置执行一次随机刻。这些位置
// 没有逐方块登记，因此不能（也不需要）从作物表中注销。
func (s *Server) tickSampledFarmBlockAt(key containerKey) {
	s.tickFarmBlockAt(key, false)
}

type r1506FarmTickKind uint8

const (
	r1506FarmTickDefault r1506FarmTickKind = iota
	r1506FarmTickTurtleEgg
	r1506FarmTickCactus
	r1506FarmTickBamboo
	r1506FarmTickKelp
	r1506FarmTickSpreadingDirt
	r1506FarmTickNylium
	r1506FarmTickPitcher
	r1506FarmTickChorus
	r1506FarmTickSugarCane
	r1506FarmTickCaveVinesHead
	r1506FarmTickCaveVinesPlant
	r1506FarmTickVine
	r1506FarmTickWeepingVines
	r1506FarmTickTwistingVines
	r1506FarmTickBuddingAmethyst
	r1506FarmTickPointedDripstone
	r1506FarmTickSapling
	r1506FarmTickSweetBerry
	r1506FarmTickNetherWart
	r1506FarmTickCocoa
	r1506FarmTickStem
)

var r1506FarmTickKindTable = sync.OnceValue(func() []r1506FarmTickKind {
	maxID := len(growableCropStateTable())
	entries := []struct {
		name string
		kind r1506FarmTickKind
	}{
		{turtleEggBlockName, r1506FarmTickTurtleEgg},
		{cactusBlockName, r1506FarmTickCactus},
		{bambooBlockName, r1506FarmTickBamboo},
		{kelpBlockName, r1506FarmTickKelp},
		{grassBlockName, r1506FarmTickSpreadingDirt},
		{myceliumBlockName, r1506FarmTickSpreadingDirt},
		{crimsonNyliumBlockName, r1506FarmTickNylium},
		{warpedNyliumBlockName, r1506FarmTickNylium},
		{pitcherCropName, r1506FarmTickPitcher},
		{chorusFlowerName, r1506FarmTickChorus},
		{sugarCaneBlockName, r1506FarmTickSugarCane},
		{caveVinesBlockName, r1506FarmTickCaveVinesHead},
		{caveVinesPlantBlockName, r1506FarmTickCaveVinesPlant},
		{vineBlockName, r1506FarmTickVine},
		{weepingVinesBlockName, r1506FarmTickWeepingVines},
		{twistingVinesBlockName, r1506FarmTickTwistingVines},
		{buddingAmethystName, r1506FarmTickBuddingAmethyst},
		{pointedDripstoneBlockName, r1506FarmTickPointedDripstone},
		{sweetBerryBushName, r1506FarmTickSweetBerry},
		{netherWartBlockName, r1506FarmTickNetherWart},
		{cocoaBlockName, r1506FarmTickCocoa},
		{"minecraft:melon_stem", r1506FarmTickStem},
		{"minecraft:pumpkin_stem", r1506FarmTickStem},
		{"minecraft:oak_sapling", r1506FarmTickSapling},
		{"minecraft:birch_sapling", r1506FarmTickSapling},
		{"minecraft:spruce_sapling", r1506FarmTickSapling},
		{"minecraft:jungle_sapling", r1506FarmTickSapling},
		{"minecraft:dark_oak_sapling", r1506FarmTickSapling},
	}
	for _, e := range entries {
		def, ok := registry.BlockStateIDs[e.name]
		if !ok {
			continue
		}
		if r, ok := registry.BlockStateRangeOf(def); ok && int(r.End)+1 > maxID {
			maxID = int(r.End) + 1
		}
	}
	table := make([]r1506FarmTickKind, maxID)
	for _, e := range entries {
		def, ok := registry.BlockStateIDs[e.name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(def)
		if !ok {
			continue
		}
		for st := int(r.Start); st <= int(r.End) && st < len(table); st++ {
			table[st] = e.kind
		}
	}
	return table
})

// tickFarmBlockAt 是随机刻的统一实现。unregister 为 true 时，位置失效会从
// 逐方块作物表中移除（玩家种植的作物/耕地路径）。
func (s *Server) tickFarmBlockAt(key containerKey, unregister bool) {
	w := s.worldFor(key.dim)
	if w == nil {
		if unregister {
			s.unregisterCrop(key.dim, key.x, key.y, key.z)
		}
		return
	}
	state, loaded := w.BlockAtLoaded(key.x, key.y, key.z)
	if !loaded {
		if unregister {
			s.unregisterCrop(key.dim, key.x, key.y, key.z)
		}
		return
	}
	table := r1506FarmTickKindTable()
	kind := r1506FarmTickDefault
	if int(state) < len(table) {
		kind = table[state]
	}
	// 海龟蛋不是作物，但复用同一张随机刻登记表推进孵化。
	switch kind {
	case r1506FarmTickTurtleEgg:
		s.turtleEggRandomTick(w, key.dim, key.x, key.y, key.z, state)
		return
	case r1506FarmTickCactus:
		s.cactusRandomTick(w, key.dim, key.x, key.y, key.z, state)
		return
	case r1506FarmTickBamboo:
		s.bambooRandomTick(w, key.dim, key.x, key.y, key.z, state)
		return
	case r1506FarmTickKelp:
		s.kelpRandomTick(w, key.dim, key.x, key.y, key.z, state)
		return
	}
	if !isGrowableCropState(state) {
		// 已被破坏或替换（玩家收割、活塞推动、流体冲走等）。
		if unregister {
			s.unregisterCrop(key.dim, key.x, key.y, key.z)
		}
		return
	}
	var (
		next uint16
		grew bool
	)
	switch kind {
	case r1506FarmTickSpreadingDirt:
		s.spreadingDirtTick(w, key.dim, key.x, key.y, key.z, state)
		return
	case r1506FarmTickNylium:
		s.nyliumRandomTick(w, key.dim, key.x, key.y, key.z)
		return
	case r1506FarmTickPitcher:
		s.tickPitcherAt(w, key, state)
		return
	case r1506FarmTickChorus:
		s.tickChorusAt(w, key, state)
		return
	case r1506FarmTickSugarCane:
		s.tickSugarCaneAt(w, key, state)
		return
	case r1506FarmTickCaveVinesHead:
		s.tickCaveVinesAt(w, key, state, caveVinesBlockName)
		return
	case r1506FarmTickCaveVinesPlant:
		s.tickCaveVinesAt(w, key, state, caveVinesPlantBlockName)
		return
	case r1506FarmTickVine:
		s.tickVineAt(w, key, state)
		return
	case r1506FarmTickWeepingVines:
		s.tickWeepingVinesAt(w, key, state)
		return
	case r1506FarmTickTwistingVines:
		s.tickTwistingVinesAt(w, key, state)
		return
	case r1506FarmTickBuddingAmethyst:
		s.tickBuddingAmethystAt(w, key)
		return
	case r1506FarmTickPointedDripstone:
		s.tickPointedDripstoneAt(w, key, state)
		return
	case r1506FarmTickSapling:
		if name, ok := s.blockNameOf(state); ok && isSaplingBlockName(name) {
			s.tickSaplingAt(w, key, name)
			return
		}
	case r1506FarmTickSweetBerry:
		next, grew = s.sweetBerryRandomTick(w, key.x, key.y, key.z, state)
	case r1506FarmTickNetherWart:
		next, grew = s.netherWartRandomTick(state)
	case r1506FarmTickCocoa:
		next, grew = s.cocoaRandomTick(state)
	case r1506FarmTickStem:
		next, grew = s.cropRandomTick(w, key.x, key.y, key.z, state)
		if !grew {
			next, grew = s.tryGrowStemFruit(w, key, state)
		}
	default:
		next, grew = s.cropRandomTick(w, key.x, key.y, key.z, state)
	}
	if !grew {
		return
	}
	if w.SetBlockLoaded(key.x, key.y, key.z, next) {
		s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
	}
}

// tickFarmlandAt 对单个已登记耕地方块执行一次随机刻（原版 FarmBlock.randomTick）。
func (s *Server) tickFarmlandAt(key containerKey) {
	w := s.worldFor(key.dim)
	if w == nil {
		s.unregisterFarmland(key.dim, key.x, key.y, key.z)
		return
	}
	state, loaded := w.BlockAtLoaded(key.x, key.y, key.z)
	if !loaded {
		s.unregisterFarmland(key.dim, key.x, key.y, key.z)
		return
	}
	moisture, ok := registry.FarmlandMoisture(state)
	if !ok {
		s.unregisterFarmland(key.dim, key.x, key.y, key.z)
		return
	}
	if farmlandNearWater(w, key.x, key.y, key.z) || s.isRainingAt(key.dim, key.x, key.y+1, key.z) {
		if moisture < 7 {
			if next, ok := registry.FarmlandStateWithMoisture(7); ok &&
				w.SetBlockLoaded(key.x, key.y, key.z, next) {
				s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
			}
		}
		return
	}
	if moisture > 0 {
		if next, ok := registry.FarmlandStateWithMoisture(moisture - 1); ok &&
			w.SetBlockLoaded(key.x, key.y, key.z, next) {
			s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
		}
		return
	}
	// 湿度 0 且上方没有 maintains_farmland 标签方块（作物）时退化为泥土。
	above := w.BlockAtNoLoad(key.x, key.y+1, key.z)
	if registry.BlockTagContains("minecraft:maintains_farmland", above) {
		return
	}
	dirt, ok := r2107DirtStateID()
	if !ok || !w.SetBlockLoaded(key.x, key.y, key.z, dirt) {
		return
	}
	s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(dirt))
	s.unregisterFarmland(key.dim, key.x, key.y, key.z)
}

// farmlandNearWater 报告耕地 4 格水平半径、y..y+1 范围内是否存在水
// （原版 FarmBlock.isNearWater：检查 FluidTags.WATER）。
func farmlandNearWater(w *world.World, x, y, z int) bool {
	return w.HasLoadedFluid(
		x-farmlandWaterRadius, y, z-farmlandWaterRadius,
		x+farmlandWaterRadius, y+1, z+farmlandWaterRadius,
		registry.StateKindWater,
	)
}

// cropLightLevel 对应原版 CropBlock.hasSufficientLight / randomTick 使用的
// level.getRawBrightness(pos, 0)：max(blockLight, skyLight)，不做昼夜扣减。
// 区块未加载或光照未就绪时返回 0（保守回退：不能种植/生长）。
func cropLightLevel(w *world.World, x, y, z int) int {
	return localRawBrightness(w, x, y, z, 0)
}

type r2308CropAgeEntry struct {
	nextState uint16
	age       uint8
	maxAge    uint8
	hasAge    bool
	canGrow   bool
}

var r2308CropAgeTable = sync.OnceValue(func() []r2308CropAgeEntry {
	var maxState uint16
	for _, def := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]r2308CropAgeEntry, int(maxState)+1)
	for st := 0; st <= int(maxState); st++ {
		state := uint16(st)
		age, ok := registry.BlockStateAge(state)
		if !ok || age < 0 || age > 255 {
			continue
		}
		entry := r2308CropAgeEntry{
			age:    uint8(age),
			hasAge: true,
		}
		if maxAge, ok := registry.BlockStateMaxAge(state); ok && maxAge >= 0 && maxAge <= 255 {
			entry.maxAge = uint8(maxAge)
			if age < maxAge {
				if next, ok := registry.BlockStateWithAge(state, age+1); ok {
					entry.nextState = next
					entry.canGrow = true
				}
			}
		} else if age < 3 {
			if next, ok := registry.BlockStateWithAge(state, age+1); ok {
				entry.nextState = next
			}
		}
		table[st] = entry
	}
	return table
})

// cropRandomTick 是原版 CropBlock.randomTick 的随机数判定部分：
// 要求光照 >= 9、未成熟，并按 getGrowthSpeed 计算概率（nextInt(25/speed+1) == 0）。
func (s *Server) cropRandomTick(w *world.World, x, y, z int, state uint16) (uint16, bool) {
	table := r2308CropAgeTable()
	if int(state) < len(table) {
		e := table[state]
		if !e.canGrow {
			return 0, false
		}
		if cropLightLevel(w, x, y, z) < cropGrowthLight {
			return 0, false
		}
		speed := s.cropGrowthSpeed(w, x, y, z, state)
		if speed <= 0 {
			return 0, false
		}
		if s.nextInt(int(float32(25.0)/speed)+1) != 0 {
			return 0, false
		}
		return e.nextState, true
	}
	age, ok := registry.BlockStateAge(state)
	if !ok {
		return 0, false
	}
	maxAge, ok := registry.BlockStateMaxAge(state)
	if !ok || age >= maxAge {
		return 0, false
	}
	if cropLightLevel(w, x, y, z) < cropGrowthLight {
		return 0, false
	}
	speed := s.cropGrowthSpeed(w, x, y, z, state)
	if speed <= 0 {
		return 0, false
	}
	if s.nextInt(int(float32(25.0)/speed)+1) != 0 {
		return 0, false
	}
	return registry.BlockStateWithAge(state, age+1)
}

// netherWartRandomTick 是原版 NetherWartBlock.randomTick：不看光照，
// 每随机刻以 1/10 概率提升一级年龄。
func (s *Server) netherWartRandomTick(state uint16) (uint16, bool) {
	table := r2308CropAgeTable()
	if int(state) < len(table) {
		e := table[state]
		if !e.hasAge || e.age >= 3 {
			return 0, false
		}
		if s.nextInt(10) != 0 {
			return 0, false
		}
		if e.nextState != 0 {
			return e.nextState, true
		}
		return registry.BlockStateWithAge(state, int(e.age)+1)
	}
	age, ok := registry.BlockStateAge(state)
	if !ok || age >= 3 {
		return 0, false
	}
	if s.nextInt(10) != 0 {
		return 0, false
	}
	return registry.BlockStateWithAge(state, age+1)
}

// cropGrowthSpeed 移植原版 CropBlock.getGrowthSpeed：
// 以 3×3 耕地含水量求和，并对“行列种植”与“对角相邻”作物减半。
func (s *Server) cropGrowthSpeed(w *world.World, x, y, z int, state uint16) float32 {
	cropRange, hasCropRange := registry.BlockStateRangeOf(state)
	var cropName string
	if !hasCropRange {
		cropName, _ = s.blockNameOf(state)
	}
	speed := float32(1)
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			bonus := float32(0)
			if moisture, ok := registry.FarmlandMoisture(s.loadedBlockAt(w, x+dx, y-1, z+dz)); ok {
				bonus = 1
				if moisture > 0 {
					bonus = 3
				}
			}
			if dx != 0 || dz != 0 {
				bonus /= 4
			}
			speed += bonus
		}
	}
	sameCrop := func(nx, nz int) bool {
		nb := s.loadedBlockAt(w, nx, y, nz)
		if nb == world.AirBlock {
			return false
		}
		if nb == state {
			return true
		}
		if hasCropRange {
			return nb >= cropRange.Start && nb <= cropRange.End
		}
		name, ok := s.blockNameOf(nb)
		return ok && name == cropName
	}
	westEast := sameCrop(x-1, z) || sameCrop(x+1, z)
	northSouth := sameCrop(x, z-1) || sameCrop(x, z+1)
	if westEast && northSouth {
		speed /= 2
	} else if sameCrop(x-1, z-1) || sameCrop(x+1, z-1) ||
		sameCrop(x+1, z+1) || sameCrop(x-1, z+1) {
		speed /= 2
	}
	return speed
}

// loadedBlockAt 读取已加载区块中的方块状态；区块未加载时返回空气（不触发
// 加载或地形生成，避免随机刻把已卸载的邻区块重新生成）。
func (s *Server) loadedBlockAt(w *world.World, x, y, z int) uint16 {
	if !w.ChunkLoaded(x, z) {
		return world.AirBlock
	}
	return w.BlockAtNoLoad(x, y, z)
}

// tryFarmUse 处理农业相关的物品使用（锄头/种子/骨粉）。
// 返回 true 表示交互已被处理（与原版“物品 useOn 先于方块交互”一致）。
// 仅由会话读循环调用。
func (s *Server) tryFarmUse(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	if held.IsEmpty() {
		return false
	}
	name, ok := registry.ItemName(held.ItemID)
	if !ok {
		return false
	}
	if name == "minecraft:cocoa_beans" {
		return s.tryPlantCocoa(player, w, use)
	}
	if blockName, ok := plantableCrops[name]; ok {
		if blockName == pitcherCropName {
			return s.tryPlantPitcher(player, w, use)
		}
		return s.tryPlantCrop(player, w, use, blockName)
	}
	if name == "minecraft:bone_meal" {
		return s.tryBoneMeal(player, w, use, current)
	}
	if isHoeItem(name) {
		return s.tryTillSoil(player, w, use, current)
	}
	return false
}

// isHoeItem 报告物品名是否为锄头（原版 Items 中的 7 种锄头）。
func isHoeItem(name string) bool {
	switch name {
	case "minecraft:wooden_hoe", "minecraft:stone_hoe", "minecraft:copper_hoe",
		"minecraft:iron_hoe", "minecraft:golden_hoe", "minecraft:diamond_hoe",
		"minecraft:netherite_hoe":
		return true
	}
	return false
}

// tryTillSoil 处理锄头耕地（原版 HoeItem.useOn）。
func (s *Server) tryTillSoil(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if player == nil || w == nil || use.Direction == 0 { // 不能点击方块底面
		return false
	}
	if _, ok := world.SectionIndex(use.Y); !ok {
		return false
	}
	if w.BlockAtNoLoad(use.X, use.Y+1, use.Z) != world.AirBlock {
		return false
	}
	name, ok := s.blockNameOf(current)
	if !ok {
		return false
	}
	dim := player.dimensionID()
	var (
		nextState     uint16
		dropRoots     bool
		isNewFarmland bool
	)
	switch name {
	case "minecraft:grass_block", "minecraft:dirt", "minecraft:dirt_path":
		var ok bool
		nextState, ok = registry.BlockStateIDs[farmlandBlockName]
		if !ok {
			return false
		}
		isNewFarmland = true
	case "minecraft:coarse_dirt":
		var ok bool
		nextState, ok = registry.BlockStateIDs["minecraft:dirt"]
		if !ok {
			return false
		}
	case "minecraft:rooted_dirt":
		var ok bool
		nextState, ok = registry.BlockStateIDs["minecraft:dirt"]
		if !ok {
			return false
		}
		dropRoots = true
	default:
		return false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, nextState) {
		return false
	}
	if isNewFarmland {
		s.registerFarmland(dim, use.X, use.Y, use.Z)
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(nextState))
	s.updateRedstoneAround(dim, use.X, use.Y, use.Z)
	s.updateFluidsAround(dim, use.X, use.Y, use.Z)
	if dropRoots {
		if roots, err := item.FromName("minecraft:hanging_roots", 1); err == nil {
			s.spawnItem(dim, roots,
				float64(use.X)+0.5, float64(use.Y)+1, float64(use.Z)+0.5,
				0, 0, 0, 10)
		}
	}
	s.playFarmSound(dim, use.X, use.Y, use.Z, s.soundHoeTill, 1, 1)
	player.applyToolDamage(1)
	return true
}

// tryTrampleFarmland 实现原版 FarmBlock.fallOn：落到耕地上时，若
// fallDistance 满足随机判定则退化为泥土。玩家和生物路径共用该规则。
func (s *Server) tryTrampleFarmland(dim world.Dimension, w *world.World, surface uint16, topY, x, z, fall float64) {
	if w == nil ||
		math.IsNaN(topY) || math.IsInf(topY, 0) ||
		math.IsNaN(x) || math.IsInf(x, 0) ||
		math.IsNaN(z) || math.IsInf(z, 0) ||
		math.IsNaN(fall) || math.IsInf(fall, 0) {
		return
	}
	if _, ok := registry.FarmlandMoisture(surface); !ok {
		return
	}
	if fall <= 0.5 {
		return
	}
	if randUnit(s) >= fall-0.5 {
		return
	}
	dirt, ok := r2107DirtStateID()
	if !ok {
		return
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(topY)), int(math.Floor(z))
	if !w.SetBlockLoaded(bx, by, bz, dirt) {
		return
	}
	s.broadcastBlockUpdate(dim, bx, by, bz, int32(dirt))
	s.unregisterFarm(dim, bx, by, bz)
}

// mobCanTrampleFarmland 近似原版 FarmBlock.fallOn 的实体体积门槛
// (bbWidth * bbWidth * bbHeight > 0.512)：小型生物与幼体不会踩坏耕地。
func mobCanTrampleFarmland(m *mob) bool {
	if m == nil || m.Baby {
		return false
	}
	switch m.Kind {
	case mobChicken, mobRabbit, mobCat, mobOcelot, mobSilverfish, mobEndermite,
		mobBat, mobParrot, mobBee, mobFrog, mobTadpole, mobVex, mobAllay,
		mobFox, mobAxolotl, mobCod, mobSalmon, mobPufferfish, mobTropicalFish,
		mobArmorStand:
		return false
	case mobSlime, mobMagmaCube:
		return m.Size > 1
	default:
		return true
	}
}

// tryTrampleFarmlandForMob 供生物着地路径调用：须开启 mob_griefing 且体积达标。
func (s *Server) tryTrampleFarmlandForMob(m *mob, w *world.World, surface uint16, topY, x, z, fall float64) {
	if !s.rules.mobGriefing.Load() || !mobCanTrampleFarmland(m) {
		return
	}
	s.tryTrampleFarmland(m.Dim, w, surface, topY, x, z, fall)
}

// tryPlantCrop 处理种子/作物种植（原版 BlockItem.place + CropBlock.canSurvive）。
func (s *Server) tryPlantCrop(player *session, w *world.World, use protocol.UseItemOn, blockName string) bool {
	if player == nil || w == nil || use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if !s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return false
	}
	prevState, loaded := w.BlockAtLoaded(x, y, z)
	if !loaded || !cropPlantReplaceable(prevState) {
		return false
	}
	belowName, ok := s.blockNameOf(w.BlockAtNoLoad(x, y-1, z))
	if !ok {
		return false
	}
	if blockName == netherWartBlockName {
		// 下界疣只能种在灵魂沙上。
		if belowName != "minecraft:soul_sand" {
			return false
		}
	} else {
		// 其余作物要求下方是耕地。
		if belowName != farmlandBlockName {
			return false
		}
	}
	state, ok := registry.BlockStateIDs[blockName]
	if !ok {
		return false
	}
	// 原版 CropBlock.canSurvive 要求光照 >= 8（下界疣无此限制）。
	if blockName != netherWartBlockName && cropLightLevel(w, x, y, z) < cropPlaceLight {
		return false
	}
	if !w.SetBlockLoaded(x, y, z, state) {
		return false
	}
	if !s.consumeHeldItemChecked(player) {
		_ = w.SetBlockLoaded(x, y, z, prevState)
		return false
	}
	s.broadcastBlockUpdate(player.dimensionID(), x, y, z, int32(state))
	s.registerCrop(player.dimensionID(), x, y, z)
	s.playFarmSound(player.dimensionID(), x, y, z, s.soundCropPlant, 1, 0.8)
	return true
}

// pitcherCropName 是瓶子草作物方块名。
const pitcherCropName = "minecraft:pitcher_crop"

// pitcherHalfState 返回瓶子草 age/half 布局中的状态：
// 每个 age 两个状态，upper 在前、lower 在后。
func pitcherHalfState(state uint16, age int, upper bool) (uint16, bool) {
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.Name != pitcherCropName || r.End-r.Start != 9 || age < 0 || age > 4 {
		return 0, false
	}
	index := age * 2
	if !upper {
		index++
	}
	return r.Start + uint16(index), true
}

// doublePlantReplaceable 报告双格种植是否可覆盖该状态。除常见单格可替换
// 方块外，瓶子草还可以覆盖高草/大型蕨的上下两格（原版 replaceable 标签）。
func doublePlantReplaceable(state uint16) bool {
	if cropPlantReplaceable(state) {
		return true
	}
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return false
	}
	return name == "minecraft:tall_grass" || name == "minecraft:large_fern"
}

// tryPlantPitcher 种植双格瓶子草：下方 lower、上方 upper，同时登记两格。
func (s *Server) tryPlantPitcher(player *session, w *world.World, use protocol.UseItemOn) bool {
	if player == nil || w == nil || use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(y + 1); !ok {
		return false
	}
	if !s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return false
	}
	prevLower, loadedLower := w.BlockAtLoaded(x, y, z)
	prevUpper, loadedUpper := w.BlockAtLoaded(x, y+1, z)
	if !loadedLower || !loadedUpper || !doublePlantReplaceable(prevLower) || !doublePlantReplaceable(prevUpper) {
		return false
	}
	belowName, ok := s.blockNameOf(w.BlockAtNoLoad(x, y-1, z))
	if !ok || belowName != farmlandBlockName {
		return false
	}
	defaultState, ok := registry.BlockStateIDs[pitcherCropName]
	if !ok {
		return false
	}
	lower, ok := pitcherHalfState(defaultState, 0, false)
	if !ok {
		return false
	}
	upper, ok := pitcherHalfState(defaultState, 0, true)
	if !ok {
		return false
	}
	if cropLightLevel(w, x, y, z) < cropPlaceLight {
		return false
	}
	if !w.SetBlockLoaded(x, y, z, lower) {
		return false
	}
	if !w.SetBlockLoaded(x, y+1, z, upper) {
		_ = w.SetBlockLoaded(x, y, z, prevLower)
		return false
	}
	if !s.consumeHeldItemChecked(player) {
		_ = w.SetBlockLoaded(x, y+1, z, prevUpper)
		_ = w.SetBlockLoaded(x, y, z, prevLower)
		return false
	}
	s.broadcastBlockUpdate(player.dimensionID(), x, y, z, int32(lower))
	s.broadcastBlockUpdate(player.dimensionID(), x, y+1, z, int32(upper))
	s.registerCrop(player.dimensionID(), x, y, z)
	s.registerCrop(player.dimensionID(), x, y+1, z)
	s.playFarmSound(player.dimensionID(), x, y, z, s.soundCropPlant, 1, 0.8)
	return true
}

// tickPitcherAt 处理瓶子草随机刻；上下半格都映射到 lower 后统一增长。
func (s *Server) tickPitcherAt(w *world.World, key containerKey, state uint16) {
	upper, ok := registry.BlockStateCropUpperHalf(state)
	if !ok {
		return
	}
	lowerY := key.y
	if upper {
		lowerY--
	}
	lower := w.BlockAtNoLoad(key.x, lowerY, key.z)
	nextLower, nextUpper, grew := s.pitcherRandomTick(w, key.x, lowerY, key.z, lower)
	if !grew {
		return
	}
	if w.SetBlockLoaded(key.x, lowerY, key.z, nextLower) {
		s.broadcastBlockUpdate(key.dim, key.x, lowerY, key.z, int32(nextLower))
	}
	if w.SetBlockLoaded(key.x, lowerY+1, key.z, nextUpper) {
		s.broadcastBlockUpdate(key.dim, key.x, lowerY+1, key.z, int32(nextUpper))
	}
}

// pitcherRandomTick 使用 CropBlock 生长速度/光照判定，同时返回新的上下半格。
func (s *Server) pitcherRandomTick(w *world.World, x, y, z int, lower uint16) (uint16, uint16, bool) {
	age, ok := registry.BlockStateAge(lower)
	if !ok || age >= 4 || cropLightLevel(w, x, y, z) < cropGrowthLight {
		return 0, 0, false
	}
	speed := s.cropGrowthSpeed(w, x, y, z, lower)
	if speed <= 0 || s.nextInt(int(float32(25.0)/speed)+1) != 0 {
		return 0, 0, false
	}
	nextLower, ok := pitcherHalfState(lower, age+1, false)
	if !ok {
		return 0, 0, false
	}
	nextUpper, ok := pitcherHalfState(lower, age+1, true)
	if !ok {
		return 0, 0, false
	}
	return nextLower, nextUpper, true
}

// tryPlantCocoa 处理可可豆种植（原版 CocoaBlock.getStateForPlacement）：
// 只能贴在水平朝向的丛林原木/木块侧面，facing 指向所依附的方块。
func (s *Server) tryPlantCocoa(player *session, w *world.World, use protocol.UseItemOn) bool {
	if player == nil || w == nil || use.Direction < 2 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	x, y, z := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if !s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
		return false
	}
	prevState, loaded := w.BlockAtLoaded(x, y, z)
	if !loaded || !cropPlantReplaceable(prevState) {
		return false
	}
	attached := w.BlockAtNoLoad(use.X, use.Y, use.Z)
	if !registry.BlockTagContains("minecraft:jungle_logs", attached) {
		return false
	}
	facing := oppositeDir(faceNames[use.Direction])
	state, ok := cocoaStateWithFacing(0, horizontalFacingIndex(facing))
	if !ok || !w.SetBlockLoaded(x, y, z, state) {
		return false
	}
	if !s.consumeHeldItemChecked(player) {
		_ = w.SetBlockLoaded(x, y, z, prevState)
		return false
	}
	s.broadcastBlockUpdate(player.dimensionID(), x, y, z, int32(state))
	s.registerCrop(player.dimensionID(), x, y, z)
	s.playFarmSound(player.dimensionID(), x, y, z, s.soundCropPlant, 1, 0.8)
	return true
}

// isStemBlockName 报告方块是否为西瓜/南瓜茎。
func isStemBlockName(name string) bool {
	return name == "minecraft:melon_stem" || name == "minecraft:pumpkin_stem"
}

// tryGrowStemFruit 实现原版 StemBlock.randomTick 在 age=7 时的结果分支：
// 与 age<7 的增长共用同一套光照与 getGrowthSpeed 随机判定；判定通过后
// 随机选一个水平方向，目标位置为空气且下方是耕地或 #minecraft:dirt 标签
// 方块时，在该位置生成西瓜/南瓜。
func (s *Server) tryGrowStemFruit(w *world.World, key containerKey, state uint16) (uint16, bool) {
	age, ok := registry.BlockStateAge(state)
	if !ok || age < 7 {
		return 0, false
	}
	name, ok := s.blockNameOf(state)
	if !ok {
		return 0, false
	}
	fruitName := ""
	switch name {
	case "minecraft:melon_stem":
		fruitName = "minecraft:melon"
	case "minecraft:pumpkin_stem":
		fruitName = "minecraft:pumpkin"
	default:
		return 0, false
	}
	// 原版 StemBlock.randomTick 在 age=7 时仍要求 rawBrightness >= 9，并通过
	// CropBlock.getGrowthSpeed 的 nextInt(25/speed+1) == 0 判定才会结果。
	if cropLightLevel(w, key.x, key.y, key.z) < cropGrowthLight {
		return 0, false
	}
	speed := s.cropGrowthSpeed(w, key.x, key.y, key.z, state)
	if speed <= 0 || s.nextInt(int(float32(25.0)/speed)+1) != 0 {
		return 0, false
	}
	directionIndex := s.nextInt(4)
	direction := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}[directionIndex]
	x, z := key.x+direction[0], key.z+direction[1]
	y := key.y
	if !w.ChunkLoaded(x, z) || w.BlockAtNoLoad(x, y, z) != world.AirBlock {
		return 0, false
	}
	// 原版结果判定为 FARMLAND 或 #minecraft:dirt（BlockTags.DIRT 不含耕地，
	// 因此必须显式接受耕地）。
	support := w.BlockAtNoLoad(x, y-1, z)
	if !isFarmlandState(support) && !registry.BlockTagContains("minecraft:dirt", support) {
		return 0, false
	}
	fruit, ok := registry.BlockStateIDs[fruitName]
	if !ok || !w.SetBlockLoaded(x, y, z, fruit) {
		return 0, false
	}
	s.broadcastBlockUpdate(key.dim, x, y, z, int32(fruit))
	attachedName := "minecraft:attached_melon_stem"
	if fruitName == "minecraft:pumpkin" {
		attachedName = "minecraft:attached_pumpkin_stem"
	}
	if base, ok := registry.BlockStateIDs[attachedName]; ok {
		// 原版 StemBlock 结果后把茎替换为 attached_*_stem，facing 指向果实；
		// 状态顺序与方向数组一致：north、south、west、east。
		return base + uint16(directionIndex), true
	}
	return state, true
}

// cocoaRandomTick 是原版 CocoaBlock.randomTick：age<2 时 1/5 概率增长，
// 不要求光照或耕地。
func (s *Server) cocoaRandomTick(state uint16) (uint16, bool) {
	age, ok := registry.BlockStateAge(state)
	if !ok || age >= 2 {
		return 0, false
	}
	if s.nextInt(5) != 0 {
		return 0, false
	}
	return cocoaStateWithAge(state, age+1)
}

// cocoaStateWithFacing 返回 age×facing 布局中的可可豆状态。
func cocoaStateWithFacing(age, facing int) (uint16, bool) {
	defaultState, ok := registry.BlockStateIDs[cocoaBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.End-r.Start != 11 || age < 0 || age > 2 || facing < 0 || facing > 3 {
		return 0, false
	}
	return r.Start + uint16(age*4+facing), true
}

// cocoaStateWithAge 保持当前 facing，只改变 age。
func cocoaStateWithAge(state uint16, age int) (uint16, bool) {
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.Name != cocoaBlockName || r.End-r.Start != 11 || age < 0 || age > 2 {
		return 0, false
	}
	facing := int(state-r.Start) % 4
	return r.Start + uint16(age*4+facing), true
}

// 洞穴藤蔓状态：cave_vines 的状态区间为 age(0..25) × berries，共 52 个
// 连续状态；BooleanProperty 的取值顺序是 true 在前，因此区间内偶数偏移是
// berries=true（默认状态是 age=0、berries=false，即区间起点 +1）。
// cave_vines_plant 只有 berries，共 2 个状态。这两个方块不在 registry 的
// 作物表（cropAges）中，所以这里用状态区间派生 age/berries。

// caveVinesRange 返回洞穴藤蔓方块的状态区间；head 报告它是否为 cave_vines
// （带 age 的生长尖端）。非洞穴藤蔓或区间形状不符时 ok=false。
func caveVinesRange(state uint16) (r registry.BlockStateRange, head, ok bool) {
	r, ok = registry.BlockStateRangeOf(state)
	if !ok {
		return registry.BlockStateRange{}, false, false
	}
	switch r.Name {
	case caveVinesBlockName:
		if int(r.End-r.Start) != caveVinesMaxAge*2+1 {
			return registry.BlockStateRange{}, false, false
		}
		return r, true, true
	case caveVinesPlantBlockName:
		if r.End-r.Start != 1 {
			return registry.BlockStateRange{}, false, false
		}
		return r, false, true
	}
	return registry.BlockStateRange{}, false, false
}

// caveVinesBerries 报告洞穴藤蔓状态（cave_vines / cave_vines_plant）是否
// 带发光浆果；非洞穴藤蔓返回 ok=false。
func caveVinesBerries(state uint16) (berries, ok bool) {
	r, _, ok := caveVinesRange(state)
	if !ok {
		return false, false
	}
	return (state-r.Start)%2 == 0, true
}

// caveVinesAgeOf 返回 cave_vines（生长尖端）的 age；cave_vines_plant
// 本体没有 age 属性，返回 ok=false。
func caveVinesAgeOf(state uint16) (int, bool) {
	r, head, ok := caveVinesRange(state)
	if !ok || !head {
		return 0, false
	}
	return int(state-r.Start) / 2, true
}

// caveVinesStateWith 返回 cave_vines 指定 age 与 berries 的状态。
func caveVinesStateWith(age int, berries bool) (uint16, bool) {
	defaultState, ok := registry.BlockStateIDs[caveVinesBlockName]
	if !ok {
		return 0, false
	}
	r, head, ok := caveVinesRange(defaultState)
	if !ok || !head || age < 0 || age > caveVinesMaxAge {
		return 0, false
	}
	state := r.Start + uint16(age*2)
	if !berries {
		state++
	}
	return state, true
}

// caveVinesPlantStateWith 返回 cave_vines_plant 指定 berries 的状态。
func caveVinesPlantStateWith(berries bool) (uint16, bool) {
	defaultState, ok := registry.BlockStateIDs[caveVinesPlantBlockName]
	if !ok {
		return 0, false
	}
	r, _, ok := caveVinesRange(defaultState)
	if !ok {
		return 0, false
	}
	if berries {
		return r.Start, true
	}
	return r.Start + 1, true
}

// caveVinesWithBerries 返回同一洞穴藤蔓方块、指定 berries 的状态
// （cave_vines 保留当前 age；本体没有 age）。
func caveVinesWithBerries(state uint16, berries bool) (uint16, bool) {
	if age, ok := caveVinesAgeOf(state); ok {
		return caveVinesStateWith(age, berries)
	}
	return caveVinesPlantStateWith(berries)
}

// caveVinesPickedState 返回采摘浆果后的状态：berries=false；cave_vines
// 尖端同时把 age 重置为 0（近似，见文件头的已知近似）。
func caveVinesPickedState(state uint16) (uint16, bool) {
	if _, ok := caveVinesAgeOf(state); ok {
		return caveVinesStateWith(0, false)
	}
	return caveVinesPlantStateWith(false)
}

type r2107CropReplaceableLUTData struct {
	start uint16
	table []bool
}

var r2107CropReplaceableLUT = sync.OnceValue(func() r2107CropReplaceableLUTData {
	names := [...]string{
		"minecraft:short_grass", "minecraft:fern", "minecraft:dead_bush",
		"minecraft:dandelion", "minecraft:poppy", "minecraft:azure_bluet",
		"minecraft:oxeye_daisy", "minecraft:cornflower", "minecraft:lily_of_the_valley",
		"minecraft:blue_orchid", "minecraft:allium", "minecraft:white_tulip",
		"minecraft:orange_tulip", "minecraft:pink_tulip", "minecraft:red_tulip",
		"minecraft:snow",
	}
	var minID, maxID uint16
	found := false
	for _, name := range names {
		id, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(id)
		if !ok || r.Name != name {
			if !found || id < minID {
				minID = id
			}
			if !found || id > maxID {
				maxID = id
			}
			found = true
			continue
		}
		if !found || r.Start < minID {
			minID = r.Start
		}
		if !found || r.End > maxID {
			maxID = r.End
		}
		found = true
	}
	if !found {
		return r2107CropReplaceableLUTData{}
	}
	table := make([]bool, int(maxID-minID)+1)
	for _, name := range names {
		id, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(id)
		if !ok || r.Name != name {
			table[id-minID] = true
			continue
		}
		for s := r.Start; s <= r.End; s++ {
			table[s-minID] = true
		}
	}
	return r2107CropReplaceableLUTData{start: minID, table: table}
})

// cropPlantReplaceable 报告作物种植目标位置是否可被覆盖。原版 BlockItem
// 会替换空气与 minecraft:replaceable 标签中的草/花/雪层；这里列出常见
// 单格可替换方块，避免把双格植物的上半格残留。
func cropPlantReplaceable(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	lut := r2107CropReplaceableLUT()
	if len(lut.table) == 0 || state < lut.start {
		return false
	}
	idx := int(state - lut.start)
	return idx < len(lut.table) && lut.table[idx]
}

// tryBoneMeal 处理骨粉催熟（原版 BoneMealItem.useOn：先试被点击方块，
// 再试点击面外侧方块；成功时消耗 1 个骨粉并广播世界事件 1505）。
func (s *Server) tryBoneMeal(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if player == nil || w == nil {
		return false
	}
	dim := player.dimensionID()
	if s.applyBoneMeal(w, dim, [3]int{use.X, use.Y, use.Z}, current) {
		s.consumeHeldItem(player)
		return true
	}
	if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	target := [3]int{use.X + offset[0], use.Y + offset[1], use.Z + offset[2]}
	if _, ok := world.SectionIndex(target[1]); !ok {
		return false
	}
	// 原版第二分支要求被点击方块可被替换（例如点击空气）。
	if current != world.AirBlock && !isWaterState(current) && !isLavaState(current) {
		return false
	}
	current = w.BlockAtNoLoad(target[0], target[1], target[2])
	if s.applyBoneMeal(w, dim, target, current) {
		s.consumeHeldItem(player)
		return true
	}
	return false
}

// applyBoneMeal 对一个方块应用骨粉；返回是否成功（是否消耗骨粉）。
// 支持作物（CropBlock，可可豆按 CocoaBlock 每次只长一级）、树苗
// （SaplingBlock，见 trees.go）、巨型蘑菇（MushroomPlantBlock，见
// mushrooms.go）、竹子（BambooStalkBlock）以及垂泪藤/缠怨藤
// （GrowingPlantHeadBlock）；原版 NetherWartBlock 不是 BonemealableBlock。
func (s *Server) applyBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	name, ok := s.blockNameOf(state)
	if !ok {
		return false
	}
	// 洞穴藤蔓的 age 只在 cave_vines 上，不在作物表里，单独处理。
	if name == caveVinesBlockName || name == caveVinesPlantBlockName {
		return s.applyCaveVinesBoneMeal(w, dim, pos, state)
	}
	if name == "minecraft:glow_lichen" {
		return s.applyGlowLichenBoneMeal(w, dim, pos)
	}
	if name == seaPickleBlockName {
		return s.applySeaPickleBoneMeal(w, dim, pos, state)
	}
	if name == "minecraft:moss_block" {
		return s.applyMossBoneMeal(w, dim, pos)
	}
	if isSaplingBlockName(name) {
		return s.applySaplingBoneMeal(w, dim, pos, name)
	}
	if name == mushroomBrownBlockName || name == mushroomRedBlockName {
		return s.applyMushroomBoneMeal(w, dim, pos, name)
	}
	// 竹子不在 growableCropStateTable 中（见 bamboo.go），必须在通用作物
	// 判定之前分派。
	if name == bambooBlockName {
		return s.applyBambooBoneMeal(w, dim, pos, state)
	}
	if name == bigDripleafBlockName {
		return s.applyBigDripleafBoneMeal(w, dim, pos, state)
	}
	if name == netherWartBlockName || !isGrowableCropState(state) {
		return false
	}
	if name == pitcherCropName {
		return s.applyPitcherBoneMeal(w, dim, pos, state)
	}
	if name == sugarCaneBlockName {
		return s.applySugarCaneBoneMeal(w, dim, pos, state)
	}
	// 垂泪藤/缠怨藤是 GrowingPlantHeadBlock 风格的尖端，骨粉沿生长方向
	// 追加若干格（见 applyGrowingVinesBoneMeal）。
	if name == weepingVinesBlockName || name == twistingVinesBlockName {
		return s.applyGrowingVinesBoneMeal(w, dim, pos, state, name)
	}
	if name == sweetBerryBushName {
		return s.applySweetBerryBoneMeal(w, dim, pos, state)
	}
	age, ok := registry.BlockStateAge(state)
	if !ok {
		return false
	}
	maxAge, ok := registry.BlockStateMaxAge(state)
	if !ok || age >= maxAge {
		return false // isValidBonemealTarget = !isMaxAge
	}
	// 原版 CocoaBlock.performBonemeal 只把 AGE 提升 1 级；其余 CropBlock
	// 使用 getBonemealAgeIncrease = Mth.nextInt(random, 2, 5)。
	newAge := age + 1
	if name != cocoaBlockName {
		newAge = age + 2 + s.nextInt(4)
	}
	if newAge > maxAge {
		newAge = maxAge
	}
	next, ok := registry.BlockStateWithAge(state, newAge)
	if !ok {
		return false
	}
	if name == cocoaBlockName {
		// cocoa 的状态顺序为 age×facing，BlockStateWithAge 只返回 age 组
		// 的第一个状态（north），必须保留原 facing。
		next, ok = cocoaStateWithAge(state, newAge)
		if !ok {
			return false
		}
	}
	if w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	}
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}

// 竹子骨粉（原版 BambooStalkBlock，1.21.11 混淆名 dyu）：
//   - isValidBonemealTarget：整列高度 < MAX_HEIGHT（16），且顶格的 stage
//     不是“停止生长”（stage=1）；
//   - performBonemeal：追加 1 + nextInt(2) 格；每格追加前重新检查总高度
//     < 16、顶格 stage != 1、顶格上方是空气，任一不满足就停止。
//
// gmcs 的竹子模板不跟踪 leaves 外观，只用默认状态向上追加，与
// bambooRandomTick 的简化保持一致。bamboo.go 的随机刻仍沿用既有的 12 格
// 近似上限，本常量只约束骨粉路径（原版 1.21.11 MAX_HEIGHT=16）。
const bambooMaxHeight = 16

// bambooStageOf 返回竹子状态的 stage（0=继续生长、1=停止生长）。竹子状态
// 布局为 age(2)×leaves(3)×stage(2)，stage 是最内层属性。
func bambooStageOf(state uint16) (int, bool) {
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.Name != bambooBlockName || r.End-r.Start != 11 {
		return 0, false
	}
	return int((state - r.Start) % 2), true
}

// bambooHeightAbove/bambooHeightBelow 返回点击位置上方/下方的连续竹子格数，
// 最多统计到 bambooMaxHeight（超过上限时调用方只需要知道高度已满）。
func bambooHeightAbove(w *world.World, x, y, z int) int {
	height := 0
	for height < bambooMaxHeight {
		ny := y + height + 1
		if _, ok := world.SectionIndex(ny); !ok {
			break
		}
		if name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, ny, z)); !ok || name != bambooBlockName {
			break
		}
		height++
	}
	return height
}

// bambooHeightBelow 返回点击位置下方的连续竹子格数，最多统计到
// bambooMaxHeight。
func bambooHeightBelow(w *world.World, x, y, z int) int {
	height := 0
	for height < bambooMaxHeight {
		ny := y - height - 1
		if _, ok := world.SectionIndex(ny); !ok {
			break
		}
		if name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, ny, z)); !ok || name != bambooBlockName {
			break
		}
		height++
	}
	return height
}

// applyBambooBoneMeal 对竹子使用骨粉：在整列顶端追加 1–2 格，总高度不超过
// bambooMaxHeight。返回是否真的追加了方块（成功时由 applyBoneMeal 消耗骨粉）。
func (s *Server) applyBambooBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	if w == nil {
		return false
	}
	if _, ok := bambooAge(state); !ok {
		return false
	}
	above := bambooHeightAbove(w, pos[0], pos[1], pos[2])
	below := bambooHeightBelow(w, pos[0], pos[1], pos[2])
	height := above + below + 1
	if height >= bambooMaxHeight {
		return false
	}
	topY := pos[1] + above
	topState := w.BlockAtNoLoad(pos[0], topY, pos[2])
	if stage, ok := bambooStageOf(topState); !ok || stage != 0 {
		return false
	}
	base, ok := registry.BlockStateIDs[bambooBlockName]
	if !ok {
		return false
	}
	toGrow := 1 + s.nextInt(2)
	grew := false
	for i := 0; i < toGrow && height < bambooMaxHeight; i++ {
		if stage, ok := bambooStageOf(topState); !ok || stage != 0 {
			break
		}
		ny := topY + 1
		if _, ok := world.SectionIndex(ny); !ok {
			break
		}
		if w.BlockAtNoLoad(pos[0], ny, pos[2]) != world.AirBlock {
			break
		}
		if !w.SetBlockLoaded(pos[0], ny, pos[2], base) {
			break
		}
		s.registerCrop(dim, pos[0], ny, pos[2])
		s.broadcastBlockUpdate(dim, pos[0], ny, pos[2], int32(base))
		topY = ny
		topState = base
		height++
		grew = true
	}
	if !grew {
		return false
	}
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}

// applyPitcherBoneMeal 对双格瓶子草使用骨粉，同时更新上下两格。
func (s *Server) applyPitcherBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	if w == nil {
		return false
	}
	upper, ok := registry.BlockStateCropUpperHalf(state)
	if !ok {
		return false
	}
	lowerY := pos[1]
	if upper {
		lowerY--
	}
	if _, ok := world.SectionIndex(lowerY); !ok {
		return false
	}
	if _, ok := world.SectionIndex(lowerY + 1); !ok {
		return false
	}
	lower := w.BlockAtNoLoad(pos[0], lowerY, pos[2])
	age, ok := registry.BlockStateAge(lower)
	if !ok || age >= 4 {
		return false
	}
	newAge := age + 2 + s.nextInt(4)
	if newAge > 4 {
		newAge = 4
	}
	nextLower, ok := pitcherHalfState(lower, newAge, false)
	if !ok {
		return false
	}
	nextUpper, ok := pitcherHalfState(lower, newAge, true)
	if !ok {
		return false
	}
	if !w.SetBlockLoaded(pos[0], lowerY, pos[2], nextLower) {
		return false
	}
	if !w.SetBlockLoaded(pos[0], lowerY+1, pos[2], nextUpper) {
		_ = w.SetBlockLoaded(pos[0], lowerY, pos[2], lower)
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], lowerY, pos[2], int32(nextLower))
	s.broadcastBlockUpdate(dim, pos[0], lowerY+1, pos[2], int32(nextUpper))
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}

// 洞穴藤蔓（发光浆果）。
//
// 随机刻：没有浆果的藤蔓按 caveVinesBerryPercent 长出浆果；只有 cave_vines
// （生长尖端）向下生长，cave_vines_plant 是本体。采摘：右键掉落 1 个发光浆果
// 并清除 berries。骨粉：先补浆果，否则让尖端向下长一格。

// caveVinesPickSoundID 是 block.cave_vines.pick_berries 的音效 ID
// （注册表缺项时为 0，playFarmSound 静默跳过）。
var caveVinesPickSoundID = sync.OnceValue(func() int32 {
	id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.cave_vines.pick_berries")
	if !ok {
		return 0
	}
	return id
})

// tickCaveVinesAt 对单个已登记的洞穴藤蔓位置执行一次随机刻。
func (s *Server) tickCaveVinesAt(w *world.World, key containerKey, state uint16, name string) {
	berries, ok := caveVinesBerries(state)
	if !ok {
		return
	}
	if !berries && s.nextInt(100) < caveVinesBerryPercent {
		if next, ok := caveVinesWithBerries(state, true); ok &&
			w.SetBlockLoaded(key.x, key.y, key.z, next) {
			s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
			state, berries = next, true
		}
	}
	if name != caveVinesBlockName {
		return // cave_vines_plant 是本体，不生长
	}
	age, ok := caveVinesAgeOf(state)
	if !ok || age >= caveVinesMaxAge || s.nextInt(100) >= caveVinesGrowPercent {
		return
	}
	s.growCaveVines(w, key.dim, key.x, key.y, key.z, age, berries)
}

// growCaveVines 让 cave_vines 尖端向下生长一格：新尖端放在下方空气格
// （age+1，按 caveVinesBerryPercent 决定是否带浆果），原尖端变为
// cave_vines_plant 本体并继承浆果状态（原版 GrowingPlantHeadBlock 的
// 生长方向是向下）。返回是否真的生长。
func (s *Server) growCaveVines(w *world.World, dim world.Dimension, x, y, z, age int, berries bool) bool {
	if age >= caveVinesMaxAge {
		return false
	}
	belowY := y - 1
	if _, ok := world.SectionIndex(belowY); !ok {
		return false
	}
	if state, loaded := w.BlockAtLoaded(x, belowY, z); !loaded || state != world.AirBlock {
		return false
	}
	head, ok := caveVinesStateWith(age+1, s.nextInt(100) < caveVinesBerryPercent)
	if !ok {
		return false
	}
	body, ok := caveVinesPlantStateWith(berries)
	if !ok {
		return false
	}
	if !w.SetBlockLoaded(x, belowY, z, head) {
		return false
	}
	s.registerCrop(dim, x, belowY, z)
	s.broadcastBlockUpdate(dim, x, belowY, z, int32(head))
	if w.SetBlockLoaded(x, y, z, body) {
		s.broadcastBlockUpdate(dim, x, y, z, int32(body))
	}
	return true
}

// pickCaveVines 采摘洞穴藤蔓上的发光浆果（原版 CaveVines.use）：掉落 1 个
// 发光浆果并清除 berries；cave_vines 尖端同时把 age 重置为 0（近似，见文件头）。
// 返回 false 表示该位置没有可采的浆果。
func (s *Server) pickCaveVines(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if berries, ok := caveVinesBerries(state); !ok || !berries {
		return false
	}
	next, ok := caveVinesPickedState(state)
	if !ok {
		return false
	}
	stack, err := item.FromName(glowBerriesItemName, 1)
	if err != nil {
		return false
	}
	if !w.SetBlockLoaded(x, y, z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(next))
	s.spawnItem(dim, stack, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
		0, 0.1, 0, itemPickupDelayPlayer)
	s.playFarmSound(dim, x, y, z, caveVinesPickSoundID(), 1, 1)
	return true
}

// tryPickCaveVines 处理右键采摘。手持物品的用途已在 tryFarmUse 中按原版
// “物品 useOn 先于方块 useWithoutItem”的顺序处理过，因此这里与手持物品无关。
// 仅由会话读循环调用。
func (s *Server) tryPickCaveVines(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	return s.pickCaveVines(w, player.dimensionID(), use.X, use.Y, use.Z, current)
}

// applyCaveVinesBoneMeal 对洞穴藤蔓使用骨粉：没有浆果时先长出浆果；
// 已有浆果时让 cave_vines 尖端向下长一格。两者都不成立时返回 false
// （原版语义：不消耗骨粉）。近似说明见文件头。
func (s *Server) applyCaveVinesBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	berries, ok := caveVinesBerries(state)
	if !ok {
		return false
	}
	changed := false
	if !berries {
		if next, ok := caveVinesWithBerries(state, true); ok &&
			w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
			s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
			changed = true
		}
	} else if age, ok := caveVinesAgeOf(state); ok {
		changed = s.growCaveVines(w, dim, pos[0], pos[1], pos[2], age, berries)
	}
	if !changed {
		return false
	}
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}

// growingVinesBoneMealBlocks 复刻原版 NetherVines.getBlocksToGrowWhenBonemealed：
// 初始概率 1，每成功一格乘以 0.826，直到随机数不再小于当前概率。返回值至少
// 为 1，期望约 6 格；实际生长还会受 age 上限与前方空气限制。
func (s *Server) growingVinesBoneMealBlocks() int {
	probability := 1.0
	count := 0
	for s.nextRandomFloat24() < probability {
		count++
		probability *= 0.826
		if count >= growingVinesMaxAge {
			break
		}
	}
	return count
}

// applyGrowingVinesBoneMeal 对垂泪藤（向下）或缠怨藤（向上）尖端使用骨粉：
// 原版 GrowingPlantHeadBlock.performBonemeal 沿生长方向把 age 逐格加 1
// （上限 25），每一格都要求前方是空气；原尖端依次变成对应 *_vines_plant
// 本体。成功追加至少一格时播放世界事件 1505 与骨粉音效。
func (s *Server) applyGrowingVinesBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16, headName string) bool {
	if w == nil {
		return false
	}
	var (
		bodyName string
		dy       int
	)
	switch headName {
	case weepingVinesBlockName:
		bodyName, dy = weepingVinesPlantBlockName, -1
	case twistingVinesBlockName:
		bodyName, dy = twistingVinesPlantBlockName, 1
	default:
		return false
	}
	age, ok := growingVinesAgeOf(state, headName)
	if !ok || age >= growingVinesMaxAge {
		return false
	}
	body, ok := registry.BlockStateIDs[bodyName]
	if !ok {
		return false
	}
	x, y, z := pos[0], pos[1], pos[2]
	blocksToGrow := s.growingVinesBoneMealBlocks()
	grew := false
	for i := 0; i < blocksToGrow && age < growingVinesMaxAge; i++ {
		ny := y + dy
		if _, ok := world.SectionIndex(ny); !ok {
			break
		}
		if w.BlockAtNoLoad(x, ny, z) != world.AirBlock {
			break
		}
		head, ok := growingVinesStateWithAge(headName, age+1)
		if !ok {
			break
		}
		if !w.SetBlockLoaded(x, ny, z, head) {
			break
		}
		s.registerCrop(dim, x, ny, z)
		s.broadcastBlockUpdate(dim, x, ny, z, int32(head))
		if w.SetBlockLoaded(x, y, z, body) {
			s.broadcastBlockUpdate(dim, x, y, z, int32(body))
		}
		y = ny
		age++
		grew = true
	}
	if !grew {
		return false
	}
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}

// consumeHeldItem 消耗选中的 1 个物品并同步槽位（创造模式不消耗）。
func (s *Server) consumeHeldItem(player *session) {
	_ = s.consumeHeldItemChecked(player)
}

// consumeHeldItemChecked 原子消耗选中槽位的 1 个物品并同步槽位；
// 创造模式直接返回 true 不消耗，槽位为空或并发失效返回 false。
func (s *Server) consumeHeldItemChecked(player *session) bool {
	if player == nil {
		return false
	}
	if player.gameModeID() == uint8(config.GameModeCreative) {
		return true
	}
	slot := player.selectedHotbarSlot()
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		return false
	}
	updated, ok := player.inventory.ConsumeMatching(slot, stack.ItemID, 1)
	if !ok {
		return false
	}
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(nil)))
	return true
}

// playFarmSound 向附近玩家播放方块农业音效；音效 ID 缺失时静默跳过。
func (s *Server) playFarmSound(dim world.Dimension, x, y, z int, soundID int32, volume, pitch float32) {
	if soundID == 0 {
		return
	}
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
		float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, volume, pitch, 0)
	s.writeToNearbyPlayers(packet, dim, float64(x), float64(z), nil)
}

// revertAttachedStems 在西瓜/南瓜被移除后，把指向该果实的附着茎恢复为
// age=7 的普通茎（原版 AttachedStemBlock 的邻居更新）。
func (s *Server) revertAttachedStems(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	directions := [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}
	for _, offset := range directions {
		cx, cz := x+offset[0], z+offset[1]
		state := w.BlockAtNoLoad(cx, y, cz)
		name := blockNameOfState(state)
		stemName := ""
		switch name {
		case "minecraft:attached_melon_stem":
			stemName = "minecraft:melon_stem"
		case "minecraft:attached_pumpkin_stem":
			stemName = "minecraft:pumpkin_stem"
		default:
			continue
		}
		r, ok := registry.BlockStateRangeOf(state)
		if !ok || r.End-r.Start != 3 {
			continue
		}
		facing := int(state-r.Start) % 4
		// facing 指向果实：茎在果实的相反方向。
		if cx+directions[facing][0] != x || cz+directions[facing][1] != z {
			continue
		}
		stemDefault, ok := registry.BlockStateIDs[stemName]
		if !ok {
			continue
		}
		stem, ok := registry.BlockStateWithAge(stemDefault, 7)
		if !ok || !w.SetBlockLoaded(cx, y, cz, stem) {
			continue
		}
		s.broadcastBlockUpdate(dim, cx, y, cz, int32(stem))
	}
}

// ---------------------------------------------------------------------------
// 甜浆果丛（minecraft:sweet_berry_bush）
// ---------------------------------------------------------------------------

// 甜浆果丛交互：成熟采摘、随机刻生长、骨粉催熟与丛内实体效果。
//
// 原版对照（1.21.11 服务端 SweetBerryBushBlock）：
//   - useWithoutItem：age == 3 时掉落 1 + nextInt(2) + 1 = 2–3 个甜浆果、
//     播放 block.sweet_berry_bush.pick_berries，并把方块年龄改回 1；age 1/2
//     的丛不响应右键；
//   - randomTick：age < 3、rawBrightness(pos.above()) >= 9 时以
//     nextInt(5) == 0 的概率长一级；performBonemeal：age < 3 时年龄 +1；
//   - entityInside：玩家与生物（狐狸/蜜蜂除外）在丛中按
//     makeStuckInBlock(new Vec3(0.8, 0.75, 0.8)) 减速；age > 0 且水平位移的
//     任一轴 >= 0.003 时受到 1 点 minecraft:sweet_berry_bush 伤害。
//
// 已知近似：
//   - 玩家的水平移动由客户端权威：原版同样只在 Entity.move 本地应用
//     stuckSpeedMultiplier（该值不通过网络同步），因此减速只作用于服务端
//     驱动的生物移动，玩家侧只结算伤害；
//   - 玩家位移用最近两个位置包采样之差近似原版 getKnownMovement，生物用
//     上一 tick 的位置差近似原版 Entity.oldPosition；
//   - 伤害节奏由玩家 0.5 秒无敌帧与生物 HurtCooldown 提供（与原版一致）。
const (
	// sweetBerryBushName 是甜浆果丛方块名。
	sweetBerryBushName = "minecraft:sweet_berry_bush"
	// sweetBerryRipeAge 是可采摘的成熟年龄（原版 AGE == 3）。
	sweetBerryRipeAge = 3
	// sweetBerryPickedAge 是采摘后的年龄（原版 setValue(AGE, 1)）。
	sweetBerryPickedAge = 1
	// sweetBerryDamage 是丛内移动的伤害（原版 hurtServer(..., 1.0F)）。
	sweetBerryDamage = 1
	// sweetBerryMoveThreshold 是触发伤害的最小水平位移（原版 0.003F）。
	sweetBerryMoveThreshold = 0.003
	// sweetBerryStuckHorizontal/sweetBerryStuckVertical 是原版
	// makeStuckInBlock(new Vec3(0.8, 0.75, 0.8)) 的水平/垂直速度乘数。
	sweetBerryStuckHorizontal = 0.8
	sweetBerryStuckVertical   = 0.75
	// sweetBerryGrowLight 是随机刻生长的最低光照（原版
	// getRawBrightness(pos.above(), 0) >= 9）。
	sweetBerryGrowLight = 9
	// sweetBerryGrowChance 是随机刻生长的概率分母（原版 nextInt(5) == 0）。
	sweetBerryGrowChance = 5
)

// sweetBerryStateFast 是按方块状态 ID 索引的“甜浆果丛”位表：丛内实体判定
// 每 tick 逐方块查询，用 O(1) 数组代替方块名二分查找。
var sweetBerryStateFast = sync.OnceValue(func() []bool {
	defaultState, ok := registry.BlockStateIDs[sweetBerryBushName]
	if !ok {
		return nil
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok {
		return nil
	}
	table := make([]bool, int(r.End)+1)
	for state := int(r.Start); state <= int(r.End); state++ {
		table[state] = true
	}
	return table
})

// isSweetBerryBushState 报告方块状态是否为甜浆果丛（任意年龄）。
func isSweetBerryBushState(state uint16) bool {
	table := sweetBerryStateFast()
	return int(state) < len(table) && table[state]
}

// sweetBerryDamageTypeID 返回 minecraft:sweet_berry_bush 的伤害类型 ID；
// 同步注册表缺项时返回 -1，调用方跳过伤害而不是发送错误 ID。
var sweetBerryDamageTypeID = sync.OnceValue(func() int32 {
	if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:sweet_berry_bush"); ok {
		return id
	}
	return -1
})

// sweetBerryPickSound 返回采摘音效 ID（原版
// block.sweet_berry_bush.pick_berries）；缺项时返回 0，playFarmSound 静默跳过。
var sweetBerryPickSound = sync.OnceValue(func() int32 {
	if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.sweet_berry_bush.pick_berries"); ok {
		return id
	}
	return 0
})

// tryPickSweetBerries 处理右键采摘甜浆果丛（原版
// SweetBerryBushBlock.useWithoutItem）：只有成熟（age == 3）的丛可以被采摘，
// 掉落 2–3 个甜浆果、播放采摘音效并把年龄改回 1；age 1/2 与其他方块返回
// false，交给后续交互处理。仅由会话读循环调用。
func (s *Server) tryPickSweetBerries(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if !isSweetBerryBushState(current) {
		return false
	}
	age, ok := registry.BlockStateAge(current)
	if !ok || age < sweetBerryRipeAge {
		return false
	}
	next, ok := registry.BlockStateWithAge(current, sweetBerryPickedAge)
	if !ok {
		return false
	}
	dim := player.dimensionID()
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	// 掉落数量：原版 popResource(1 + nextInt(2) + (成熟 ? 1 : 0))；这里只处理
	// 成熟丛，因此恒为 2–3 个。
	if s.rules.doTileDrops.Load() {
		if stack, err := item.FromName("minecraft:sweet_berries", int32(2+s.nextInt(2))); err == nil {
			vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
			vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
			s.spawnItem(dim, stack, float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5,
				vx, 0.2, vz, itemPickupDelayMining)
		}
	}
	// 音高：原版 0.8F + random.nextFloat() * 0.4F。
	s.playFarmSound(dim, use.X, use.Y, use.Z, sweetBerryPickSound(), 1, float32(0.8+randUnit(s)*0.4))
	return true
}

// sweetBerryRandomTick 是原版 SweetBerryBushBlock.randomTick：未成熟、
// 上方方块 rawBrightness >= 9 时，每个随机刻以 1/5 概率长一级。
func (s *Server) sweetBerryRandomTick(w *world.World, x, y, z int, state uint16) (uint16, bool) {
	age, ok := registry.BlockStateAge(state)
	if !ok || age >= sweetBerryRipeAge {
		return 0, false
	}
	if s.nextInt(sweetBerryGrowChance) != 0 {
		return 0, false
	}
	if cropLightLevel(w, x, y+1, z) < sweetBerryGrowLight {
		return 0, false
	}
	return registry.BlockStateWithAge(state, age+1)
}

// applySweetBerryBoneMeal 是原版 SweetBerryBushBlock.performBonemeal：
// 未成熟时年龄 +1（一次骨粉只长一级，与 CropBlock 的 2–5 级不同）。
func (s *Server) applySweetBerryBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	age, ok := registry.BlockStateAge(state)
	if !ok || age >= sweetBerryRipeAge {
		return false
	}
	next, ok := registry.BlockStateWithAge(state, age+1)
	if !ok {
		return false
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}

// sweetBerryBushInBox 报告实体盒覆盖的方块中是否有甜浆果丛，并返回其中最高
// 的年龄。原版 Entity.checkInsideBlocks 对每个重叠方块调用一次 entityInside，
// 因此减速对任意年龄生效、伤害只在 age > 0 时生效，这里取最高年龄即可。
// 每 (x,z) 列做一次按列批量读取（实体盒最多覆盖 2×2 列、每列 1–3 层）。
func sweetBerryBushInBox(w *world.World, box world.Box) (inBush bool, maxAge int) {
	if w == nil {
		return false, 0
	}
	x0, y0, z0, x1, y1, z1 := entityBlockSpan(box)
	var buf [8]uint16
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y += len(buf) {
				to := min(y+len(buf)-1, y1)
				n := w.LoadedColumn(x, y, to, z, buf[:to-y+1])
				for i := 0; i < n; i++ {
					if !isSweetBerryBushState(buf[i]) {
						continue
					}
					inBush = true
					if age, ok := registry.BlockStateAge(buf[i]); ok && age > maxAge {
						maxAge = age
					}
				}
			}
		}
	}
	return inBush, maxAge
}

// sweetBerryStuckSpeed 返回在甜浆果丛中移动时的水平/垂直速度乘数（原版
// makeStuckInBlock(new Vec3(0.8, 0.75, 0.8))）；不在丛中时都是 1。
func sweetBerryStuckSpeed(inBush bool) (horizontal, vertical float64) {
	if !inBush {
		return 1, 1
	}
	return sweetBerryStuckHorizontal, sweetBerryStuckVertical
}

// knownMovement 返回玩家最近一次移动数据包的水平/垂直位移，等价于原版
// ServerPlayer.getKnownMovement：取最近两个位置采样之差（采样由
// setPlayerPosition 在 stateMu 内写入）。采样不足两个时返回 0。
func (s *session) knownMovement() (dx, dy, dz float64) {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	n := min(s.positionHistoryN, len(s.positionHistory))
	if n < 2 {
		return 0, 0, 0
	}
	last := (s.positionHistoryI - 1 + len(s.positionHistory)) % len(s.positionHistory)
	prev := (s.positionHistoryI - 2 + len(s.positionHistory)) % len(s.positionHistory)
	current, before := s.positionHistory[last], s.positionHistory[prev]
	return current.x - before.x, current.y - before.y, current.z - before.z
}

// tickSweetBerryBushPlayers 结算玩家与甜浆果丛的交互（原版
// SweetBerryBushBlock.entityInside）：在 age > 0 的丛中水平移动时受到 1 点
// 甜浆果丛伤害。创造/旁观免疫与 0.5 秒受伤无敌帧由 applyDamage 提供。
func (s *Server) tickSweetBerryBushPlayers(players []*session) {
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() {
			continue
		}
		w := player.playerWorld()
		if w == nil {
			continue
		}
		x, y, z, _, _ := player.playerPosition()
		inBush, age := sweetBerryBushInBox(w, playerBox(x, y, z))
		if !inBush || age <= 0 {
			continue
		}
		dx, _, dz := player.knownMovement()
		if math.Abs(dx) < sweetBerryMoveThreshold && math.Abs(dz) < sweetBerryMoveThreshold {
			continue
		}
		damageTypeID := sweetBerryDamageTypeID()
		if damageTypeID < 0 {
			// 伤害类型缺失：不发送错误的 ID（该服务器的注册表不完整）。
			return
		}
		s.damagePlayerWithMessage(player, sweetBerryDamage, "sweet berry bush", 0, damageTypeID, nil,
			"%s was poked to death by a sweet berry bush")
	}
}

// sweetBerryBushImmune 报告该生物是否免疫甜浆果丛（原版 entityInside 排除
// EntityType.FOX 与 EntityType.BEE）。
func sweetBerryBushImmune(kind mobKind) bool {
	return kind == mobFox || kind == mobBee
}

// tickMobSweetBerry 结算单个生物与甜浆果丛的交互（原版
// SweetBerryBushBlock.entityInside）。调用方必须持有 entityMu；
// slowed 为 true 表示生物在丛中，调用方应把移动速度乘以
// sweetBerryStuckHorizontal；ok 为 true 表示产生了需要广播的伤害包。
func (s *Server) tickMobSweetBerry(w *world.World, m *mob) (env mobEnvironment, slowed, ok bool) {
	if w == nil || m.Dead || sweetBerryBushImmune(m.Kind) {
		return mobEnvironment{}, false, false
	}
	blocks := environmentInBox(w, mobBox(m.X, m.Y, m.Z))
	return s.tickMobSweetBerryWithBlocks(m, blocks)
}

// tickMobSweetBerryWithBlocks 使用 tickMobEnvironment 已扫描的碰撞盒结果
// （environmentBlocks.sweetBerry/sweetBerryAge），避免每 tick 重复扫描同一
// 碰撞盒。调用方必须持有 entityMu。
func (s *Server) tickMobSweetBerryWithBlocks(m *mob, blocks environmentBlocks) (env mobEnvironment, slowed, ok bool) {
	if m == nil || m.Dead || sweetBerryBushImmune(m.Kind) {
		return mobEnvironment{}, false, false
	}
	// 每 tick 都推进基准位置（无论是否在丛中），否则进入丛的第一帧会把
	// 整段历史位移当作一次移动结算。
	movedX, movedZ := m.X-m.PrevX, m.Z-m.PrevZ
	if m.PrevX == 0 && m.PrevZ == 0 {
		// (0,0) 是“基准位置未初始化”的哨兵：entities.json 恢复的生物不经过
		// addMobSpawn，本 tick 只建立基准、不结算位移。
		movedX, movedZ = 0, 0
	}
	m.PrevX, m.PrevZ = m.X, m.Z
	if !blocks.sweetBerry {
		return mobEnvironment{}, false, false
	}
	age := blocks.sweetBerryAge
	slowed = true
	if age <= 0 || (math.Abs(movedX) < sweetBerryMoveThreshold && math.Abs(movedZ) < sweetBerryMoveThreshold) {
		return mobEnvironment{}, slowed, false
	}
	damageTypeID := sweetBerryDamageTypeID()
	if damageTypeID < 0 {
		return mobEnvironment{}, slowed, false
	}
	env = mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
	s.damageMob(m, sweetBerryDamage, damageTypeID, &env)
	return env, slowed, len(env.packets) > 0
}

// ---------------------------------------------------------------------------
// 紫水晶母岩与紫水晶芽/簇
// （minecraft:budding_amethyst / *_amethyst_bud / minecraft:amethyst_cluster）
// ---------------------------------------------------------------------------
//
// 原版对照（1.21.11 BuddingAmethystBlock）：
//   - randomTick：random.nextInt(5) == 0 时随机取一个方向（Direction.values()），
//     该方向上的空气或满水位水 → 小紫水晶芽；未含水的小芽 → 中芽 → 大芽 →
//     紫水晶簇；新方块的 facing 取该方向，waterlogged 取目标位置的流体是否为水；
//     成功时在母岩位置播放 amethyst_block_chime。
//   - 芽/簇方块本身没有 randomTick（AmethystClusterBlock），因此只有母岩登记
//     进随机刻表。

const (
	buddingAmethystName   = "minecraft:budding_amethyst"
	smallAmethystBudName  = "minecraft:small_amethyst_bud"
	mediumAmethystBudName = "minecraft:medium_amethyst_bud"
	largeAmethystBudName  = "minecraft:large_amethyst_bud"
	amethystClusterName   = "minecraft:amethyst_cluster"
	// amethystGrowthChance 是原版 randomTick 生长判定的分母：
	// random.nextInt(5) != 0 时直接返回，即 1/5 尝试生长。
	amethystGrowthChance = 5
	// amethystClusterStateCount 是单个紫水晶芽/簇方块的状态数
	// （facing 六个方向 × waterlogged 两个取值）。
	amethystClusterStateCount = 12
	// amethystChimeSound 是生长成功时播放的音效
	// （原版 SoundEvents.AMETHYST_BLOCK_CHIME）。
	amethystChimeSound = "minecraft:block.amethyst_block.chime"
)

// amethystDirections 按原版 BuddingAmethystBlock.DIRECTIONS（Direction.values()）
// 的顺序列出六个方向，并给出该方向在芽/簇方块状态中的 facing 序号。
// 状态区间内 facing 的排列顺序取自 blocks.json 的属性枚举顺序
// （north、east、south、west、up、down，与 observer/lightning_rod 一致）。
var amethystDirections = [6]struct {
	offset      [3]int
	facingIndex int
}{
	{[3]int{0, -1, 0}, 5}, // down
	{[3]int{0, 1, 0}, 4},  // up
	{[3]int{0, 0, -1}, 0}, // north
	{[3]int{0, 0, 1}, 2},  // south
	{[3]int{-1, 0, 0}, 3}, // west
	{[3]int{1, 0, 0}, 1},  // east
}

// amethystState 返回紫水晶芽/簇在指定方向与含水状态下的方块状态。
//
// 这四个方块的 12 个状态在方块状态表中连续排列，顺序为
// facing（north、east、south、west、up、down）× waterlogged（true、false），
// 即区间内偏移 = facingIndex*2 +（含水为 0、干燥为 1）。waterlogged 的切换
// 走 registry 由 blocks.json 生成的配对表，属性顺序与预期不符时返回 false，
// 而不是写出一个错误的方块状态。
func amethystState(name string, facingIndex int, waterlogged bool) (uint16, bool) {
	if facingIndex < 0 || facingIndex > len(amethystDirections)-1 {
		return 0, false
	}
	defaultState, ok := registry.BlockStateIDs[name]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || r.Name != name || r.End-r.Start != amethystClusterStateCount-1 {
		return 0, false
	}
	dry := r.Start + uint16(facingIndex*2+1)
	state, ok := registry.WaterloggedState(dry, waterlogged)
	if !ok || registry.BlockStateWaterlogged(state) != waterlogged {
		return 0, false
	}
	if stateName, ok := registry.BlockNameByState(state); !ok || stateName != name {
		return 0, false
	}
	return state, true
}

// amethystChimeSoundID 返回紫水晶生长音效的注册表 ID；缺失时为 0，
// playFarmSound 会静默跳过。
var amethystChimeSoundID = sync.OnceValue(func() int32 {
	id, ok := registry.StaticEntryID("minecraft:sound_event", amethystChimeSound)
	if !ok {
		return 0
	}
	return id
})

// canAmethystClusterGrowAt 对应原版 BuddingAmethystBlock.canClusterGrowAtState：
// 空气，或满水位的水方块（源与下落水的 amount 都是 8，流动水更小）。
func canAmethystClusterGrowAt(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	info, ok := fluidInfoOf(state)
	return ok && info.name == waterBlockName && info.amount == 8
}

// tickBuddingAmethystAt 执行一次紫水晶母岩的随机刻（原版
// BuddingAmethystBlock.randomTick）：1/5 概率随机选一个方向，把该方向上的
// 空气/满水位水变成小紫水晶芽，或把未含水的芽/簇推进一级，最终成为成熟簇。
func (s *Server) tickBuddingAmethystAt(w *world.World, key containerKey) {
	if s.nextInt(amethystGrowthChance) != 0 {
		return
	}
	direction := amethystDirections[s.nextInt(len(amethystDirections))]
	x, y, z := key.x+direction.offset[0], key.y+direction.offset[1], key.z+direction.offset[2]
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	target := w.BlockAtNoLoad(x, y, z)
	name, hasName := s.blockNameOf(target)
	next := ""
	switch {
	case canAmethystClusterGrowAt(target):
		next = smallAmethystBudName
	case hasName && !registry.BlockStateWaterlogged(target):
		// 原版要求目标芽未含水：被水填满的芽不再生长。
		switch name {
		case smallAmethystBudName:
			next = mediumAmethystBudName
		case mediumAmethystBudName:
			next = largeAmethystBudName
		case largeAmethystBudName:
			next = amethystClusterName
		}
	}
	if next == "" {
		return
	}
	// 原版 getStateForPlacement：facing 取生长方向，waterlogged 取目标位置
	// 的流体是否为水（满水位水 → 含水，空气/芽 → 不含水）。
	state, ok := amethystState(next, direction.facingIndex, isWaterState(target))
	if !ok || !w.SetBlockLoaded(x, y, z, state) {
		return
	}
	s.broadcastBlockUpdate(key.dim, x, y, z, int32(state))
	s.playFarmSound(key.dim, key.x, key.y, key.z, amethystChimeSoundID(), 1, 1)
}
