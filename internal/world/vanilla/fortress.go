//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

var netherFossilTemplates = [14]string{
	"minecraft:nether_fossils/fossil_1",
	"minecraft:nether_fossils/fossil_2",
	"minecraft:nether_fossils/fossil_3",
	"minecraft:nether_fossils/fossil_4",
	"minecraft:nether_fossils/fossil_5",
	"minecraft:nether_fossils/fossil_6",
	"minecraft:nether_fossils/fossil_7",
	"minecraft:nether_fossils/fossil_8",
	"minecraft:nether_fossils/fossil_9",
	"minecraft:nether_fossils/fossil_10",
	"minecraft:nether_fossils/fossil_11",
	"minecraft:nether_fossils/fossil_12",
	"minecraft:nether_fossils/fossil_13",
	"minecraft:nether_fossils/fossil_14",
}

// buildNetherFossil 复刻 NetherFossilStructure.findGenerationPoint 与
// fhw.a 的起点流程：随机 x/z、uniform height、向下扫描第一个“上方空气且
// 下方为灵魂沙或坚固上表面”的列，再按同一随机流选择模板与旋转（mirror
// 固定 NONE）。
func (r *structureRuntime) buildNetherFossil(seed int64, originX, originZ int,
	def structureDefinition, router *Router) *structureStart {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	x := originX*16 + random.nextIntBounded(16)
	z := originZ*16 + random.nextIntBounded(16)
	minY := 0
	height := 256
	if router != nil {
		minY = router.setting.MinY
		height = router.setting.Height
	}
	y, ok := r.structureStartHeightValueWithRandom(router, def, x, z, random)
	if !ok {
		y = 32
	}
	if y > minY+height-1 {
		y = minY + height - 1
	}
	if y < minY+1 {
		y = minY + 1
	}
	if router == nil {
		return nil
	}
	if !router.setting.AquifersEnabled {
		// 对齐原版 NetherFossilStructure.findGenerationPoint：下界仅按 NoiseColumn 单列采样
		// （不含 SurfaceSystem 与 Carver），避免为每个候选结构起点生成整块基础地形。
		sampler := router.NewChunkSampler(x>>4, z>>4)
		aquifer := sampler.Aquifer()
		noiseMinY := router.setting.MinY
		noiseMaxY := noiseMinY + router.setting.Height
		columnAir := func(py int) (isAir, isSolid bool) {
			if py < noiseMinY || py >= noiseMaxY {
				return true, false
			}
			density := sampler.Density(x, py, z)
			kind, defaultBlock := aquifer.ComputeSubstance(x, py, z, density)
			return !defaultBlock && kind == fluidAir, defaultBlock
		}
		aboveAir, _ := columnAir(y)
		for y > minY {
			y--
			belowAir, belowSolid := columnAir(y)
			if aboveAir && belowSolid {
				break
			}
			aboveAir = belowAir
		}
	} else {
		chunk, _, err := router.generateBaseChunkWithBeard(x>>4, z>>4, nil)
		if err != nil || chunk == nil {
			return nil
		}
		defer chunk.Release()
		entries := blockInternSnap.Load().entries
		for y > minY {
			aboveID := chunk.BlockIDAt(x, y, z)
			y--
			belowID := chunk.BlockIDAt(x, y, z)
			if !entries[aboveID].isAir {
				continue
			}
			belowEntry := entries[belowID]
			if belowEntry.block.Name != "minecraft:soul_sand" && (belowEntry.isAir || belowEntry.hasFluid) {
				continue
			}
			break
		}
	}
	if y <= minY {
		return nil
	}
	// fhw.a 先执行 egm rotation = egm.a(random)（nextInt(4)），
	// 再在构造器实参中 bhs.a(FOSSILS, random) 选模板（nextInt(14)）。
	rotation := templateRotation(random.nextIntBounded(4))
	name := netherFossilTemplates[random.nextIntBounded(len(netherFossilTemplates))]
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return nil
	}
	// 原版模板片段以起点 pos 为旋转枢轴（StructureTemplate.transform
	// 绕原点旋转，90/180/270 会产生负局部坐标），而 gmcs 的
	// transformTemplatePos 把旋转后坐标平移到 [0,size) 包围盒内；因此
	// piece.origin 需要对应地反向平移旋转后的包围盒最小值。
	fossilX, fossilZ := x, z
	switch rotation {
	case rotateClockwise90:
		fossilX -= template.Size[2] - 1
	case rotate180:
		fossilX -= template.Size[0] - 1
		fossilZ -= template.Size[2] - 1
	case rotateCounterClockwise90:
		fossilZ -= template.Size[0] - 1
	}
	piece := makePiece(r, name, template, fossilX, y, fossilZ, rotation, false, "", random)
	// ffs 构造器（ffy → ffs(fgf, 0, box)）的 groundLevelDelta 为 0；
	// nether_fossil 的 terrain_adaptation 为 beard_thin，需要传给 Beardifier。
	piece.groundLevelDelta = 0
	piece.projection = "rigid"
	piece.terrainAdaptation = def.TerrainAdaptation
	return &structureStart{pieces: []structurePiece{piece}}
}

// postProcessNetherFossil 复刻 fhw$a 的化石后处理：以首片段包围盒中心为
// 位置随机种子，50% 概率在化石包围盒内随机一列顶面放置带随机朝向的
// dried_ghast。随机源为 LegacyRandomSource(worldSeed).forkPositional().
// at(bboxCenter) ^ Mth.getSeed(pos)。
func postProcessNetherFossil(chunk *GeneratedChunk, piece structurePiece, seed int64) {
	if chunk == nil || piece.template == nil {
		return
	}
	box := jigsawPieceBox(piece)
	centerX := box.minX + (box.maxX-box.minX+1)/2
	centerY := box.minY + (box.maxY-box.minY+1)/2
	centerZ := box.minZ + (box.maxZ-box.minZ+1)/2
	factorySeed := newLegacyRandom(seed).nextLong()
	random := newLegacyRandom(mthGetSeed(centerX, centerY, centerZ) ^ factorySeed)
	if random.nextFloat() >= 0.5 {
		return
	}
	x := box.minX + random.nextIntBounded(box.maxX-box.minX+1)
	z := box.minZ + random.nextIntBounded(box.maxZ-box.minZ+1)
	y := box.minY
	if !chunk.InRange(x, y, z) || !blockEntryByID(chunk.BlockIDAt(x, y, z)).isAir {
		return
	}
	rotation := templateRotation(random.nextIntBounded(4))
	facing := rotateDirection("north", rotation, false)
	chunk.SetBlock(x, y, z, SurfaceBlock{
		Name:       "minecraft:dried_ghast",
		Properties: map[string]string{"facing": facing},
	})
}

// 废弃传送门的六个垂直放置方式（RuinedPortalPiece.VerticalPlacement
// 的 JSON 名称，与 ruined_portal*.json 的 placement 字段一致）。
const (
	ruinedPortalOnLandSurface = "on_land_surface"
	ruinedPortalPartlyBuried  = "partly_buried"
	ruinedPortalOnOceanFloor  = "on_ocean_floor"
	ruinedPortalInMountain    = "in_mountain"
	ruinedPortalUnderground   = "underground"
	ruinedPortalInNether      = "in_nether"
)

// 官方 RuinedPortalStructure 的模板池与巨型传送门概率（1.21.11 jar
// fid.<clinit>：普通 10 个、巨型 3 个、PROBABILITY_OF_GIANT_PORTAL=0.05）。
var ruinedPortalTemplates = [...]string{
	"minecraft:ruined_portal/portal_1",
	"minecraft:ruined_portal/portal_2",
	"minecraft:ruined_portal/portal_3",
	"minecraft:ruined_portal/portal_4",
	"minecraft:ruined_portal/portal_5",
	"minecraft:ruined_portal/portal_6",
	"minecraft:ruined_portal/portal_7",
	"minecraft:ruined_portal/portal_8",
	"minecraft:ruined_portal/portal_9",
	"minecraft:ruined_portal/portal_10",
}

var ruinedPortalGiantTemplates = [...]string{
	"minecraft:ruined_portal/giant_portal_1",
	"minecraft:ruined_portal/giant_portal_2",
	"minecraft:ruined_portal/giant_portal_3",
}

// newRuinedPortalRandom 复刻结构 GenerationContext 的随机流：
// WorldgenRandom(new LegacyRandomSource(0)).setLargeFeatureSeed(seed, chunkX, chunkZ)。
func newRuinedPortalRandom(seed int64, originX, originZ int) *legacyRandom {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	return random
}

// selectRuinedPortalSetup 对应官方 RuinedPortalStructure.generate 的 setup
// 加权选择：单 setup 不消耗随机数；多个 setup 先消耗一次 nextFloat，再按
// weight / 总权重依次扣减，第一次 roll < 0 的条目被选中。
func selectRuinedPortalSetup(setups []ruinedPortalSetup, random *legacyRandom) ruinedPortalSetup {
	if len(setups) == 0 {
		return ruinedPortalSetup{Placement: ruinedPortalOnLandSurface}
	}
	if len(setups) == 1 {
		return setups[0]
	}
	var total float32
	for _, setup := range setups {
		total += setup.Weight
	}
	roll := random.nextFloat()
	for _, setup := range setups {
		if total <= 0 {
			break
		}
		roll -= setup.Weight / total
		if roll < 0 {
			return setup
		}
	}
	// 原版在权重全为 0/浮点误差导致未命中时抛异常；这里回退最后一个
	// setup，保证生成不中断。
	return setups[len(setups)-1]
}

// ruinedPortalSample 对应 RuinedPortalStructure.sample：0/1 概率不消耗随机数。
func ruinedPortalSample(random *legacyRandom, probability float32) bool {
	if probability == 0 {
		return false
	}
	if probability == 1 {
		return true
	}
	return random.nextFloat() < probability
}

// ruinedPortalEffectiveCold 复刻 RuinedPortalStructure.findGenerationPoint 里
// 对 Properties.cold 的赋值：只有 setup.can_be_cold 为 true 时才查询群系，
// 结果等价 Biome.coldEnoughToSnow(pos, seaLevel)。
func ruinedPortalEffectiveCold(setup ruinedPortalSetup, climate biomeClimate, seaLevel, x, y, z int) bool {
	if !setup.CanBeCold {
		return false
	}
	return ruinedPortalColdEnoughToSnow(climate, seaLevel, x, y, z)
}

// ruinedPortalColdEnoughToSnow 复刻 Biome.coldEnoughToSnow：
// getHeightAdjustedTemperature(pos, seaLevel) < 0.15。FROZEN 温度修正器与
// 海平面以上 17 格的高度衰减使用与 surfacesystem.go 相同的噪声（种子
// 1234/2345/3456）；因为 surfaceContext 需要完整区块上下文，这里单独实现
// 同一公式供结构起点使用。
func ruinedPortalColdEnoughToSnow(climate biomeClimate, seaLevel, x, y, z int) bool {
	temperature := climate.temperature
	if climate.frozen {
		frozen := biomeFrozenTemperatureNoise.Value(float64(x)*0.05, float64(z)*0.05, false) * 7
		info := frozen + biomeInfoNoise.Value(float64(x)*0.2, float64(z)*0.2, false)
		if info < 0.3 && biomeInfoNoise.Value(float64(x)*0.09, float64(z)*0.09, false) < 0.8 {
			temperature = 0.2
		}
	}
	limit := seaLevel + 17
	if y > limit {
		noise := float32(biomeTemperatureNoise.Value(float64(x)/8, float64(z)/8, false) * 8)
		temperature -= (noise + float32(y) - float32(limit)) * 0.05 / 40
	}
	return temperature < 0.15
}

// ruinedPortalRandomBetween 对应 Mth.randomBetween（闭区间）。
func ruinedPortalRandomBetween(random *legacyRandom, minInclusive, maxInclusive int) int {
	return minInclusive + random.nextIntBounded(maxInclusive-minInclusive+1)
}

// ruinedPortalRandomWithinInterval 对应 RuinedPortalStructure.getRandomWithinInterval。
func ruinedPortalRandomWithinInterval(random *legacyRandom, minInclusive, maxInclusive int) int {
	if minInclusive < maxInclusive {
		return ruinedPortalRandomBetween(random, minInclusive, maxInclusive)
	}
	return maxInclusive
}

// ruinedPortalColumnTops 返回模板包围盒四个角列的高度图顶端（最高非空气/
// 海床方块）。原版用 NoiseColumn.getBlock(y) 逐方块判断；这里用高度图顶端
// 近似“该 y 在列顶以下即为实心”，避免逐方块扫描四个角列。
func (r *structureRuntime) ruinedPortalColumnTops(router *Router, heightmap string, minX, maxX, minZ, maxZ int) [4]int {
	return [4]int{
		r.projectStartHeight(router, heightmap, minX, minZ) - 1,
		r.projectStartHeight(router, heightmap, maxX, minZ) - 1,
		r.projectStartHeight(router, heightmap, minX, maxZ) - 1,
		r.projectStartHeight(router, heightmap, maxX, maxZ) - 1,
	}
}

// ruinedPortalFindSuitableY 对应官方 RuinedPortalStructure.findSuitableY。
// surfaceTop 是模板中心列的高度图顶端（getBaseHeight - 1），
// templateHeight 是旋转后模板的 getYSpan。原版扫描要求包围盒四角中至少
// 三列在候选 y 上“不透明”；这里按角列高度图顶端近似。
func ruinedPortalFindSuitableY(random *legacyRandom, placement string, airPocket bool,
	surfaceTop, templateHeight, worldMinY int, columnTops [4]int) int {
	minY := worldMinY + 15
	var y int
	switch placement {
	case ruinedPortalInNether:
		if airPocket {
			y = ruinedPortalRandomBetween(random, 32, 100)
		} else if random.nextFloat() < 0.5 {
			y = ruinedPortalRandomBetween(random, 27, 29)
		} else {
			y = ruinedPortalRandomBetween(random, 29, 100)
		}
	case ruinedPortalInMountain:
		y = ruinedPortalRandomWithinInterval(random, 70, surfaceTop-templateHeight)
	case ruinedPortalUnderground:
		y = ruinedPortalRandomWithinInterval(random, minY, surfaceTop-templateHeight)
	case ruinedPortalPartlyBuried:
		y = surfaceTop - templateHeight + ruinedPortalRandomBetween(random, 2, 8)
	default:
		// on_land_surface / on_ocean_floor：模板底部落在高度图顶端。
		y = surfaceTop
	}
	for ; y > minY; y-- {
		opaque := 0
		for _, top := range columnTops {
			if y <= top {
				opaque++
			}
		}
		if opaque >= 3 {
			break
		}
	}
	return y
}

// buildRuinedPortal 保留原有测试调用签名；生产路径由 buildStructure 直接
// 调用 buildRuinedPortalWithDefinition，以使用群系变体自己的 setups。
// 下界没有“标准”群系变体入口，wrapper 按下界维度选择 ruined_portal_nether。
func (r *structureRuntime) buildRuinedPortal(seed int64, originX, originZ int, router *Router) *structureStart {
	name := "minecraft:ruined_portal"
	if router != nil && router.setting.Name == "minecraft:nether" {
		name = "minecraft:ruined_portal_nether"
	}
	return r.buildRuinedPortalWithDefinition(seed, originX, originZ, r.defs[name], router)
}

// buildRuinedPortalWithDefinition 使用官方 ruined_portal/*.nbt 模板生成废弃传送门。
// setup 选择、巨型概率、旋转/镜像与起点高度按 1.21.11 服务端
// RuinedPortalStructure/RuinedPortalPiece 字节码顺序复刻：
// setup 选择 → air pocket 采样 → 巨型判定 → 模板 → 旋转 → 镜像 →
// 中心列高度图 → 垂直放置与 3/4 角列实心扫描 → 群系 cold 判定 →
// setup processors/postProcess。
func (r *structureRuntime) buildRuinedPortalWithDefinition(seed int64, originX, originZ int, def structureDefinition, router *Router) *structureStart {
	random := newRuinedPortalRandom(seed, originX, originZ)
	setup := selectRuinedPortalSetup(def.RuinedPortalSetups, random)
	// airPocket 对应 setup 的 BlockIgnoreProcessor 分支：为 true 时模板空气
	// 不进入 ignore 列表。gmcs 保持通用 placeTemplate 的“模板空气不覆盖已有
	// 地形”规则，改由 portal postProcess 在放置后按模板空气位置挖空。
	airPocket := ruinedPortalSample(random, setup.AirPocketProbability)

	var name string
	if random.nextFloat() < 0.05 {
		name = ruinedPortalGiantTemplates[random.nextIntBounded(len(ruinedPortalGiantTemplates))]
	} else {
		name = ruinedPortalTemplates[random.nextIntBounded(len(ruinedPortalTemplates))]
	}
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return nil
	}
	rotation := templateRotation(random.nextIntBounded(4))
	mirror := random.nextFloat() < 0.5

	x := originX*16 + 8
	z := originZ*16 + 8
	size := transformedSize(template.Size, rotation)
	heightmap := "WORLD_SURFACE_WG"
	if setup.Placement == ruinedPortalOnOceanFloor {
		heightmap = "OCEAN_FLOOR_WG"
	}

	var surfaceTop int
	var columnTops [4]int
	minY, height := 0, 128
	if router != nil {
		minY = router.setting.MinY
		height = router.setting.Height
	}
	if setup.Placement == ruinedPortalInNether {
		// 下界的 WORLD_SURFACE_WG 包含基岩顶盖，不能用于起点投影；原版
		// IN_NETHER 也不使用地表高度，只在 32..100 内选 y 后向下扫描。这里
		// 把角列视为实心（下界 32..100 基本连续），避免投影到天花板。
		surfaceTop = minY
		roof := minY + height - 1
		columnTops = [4]int{roof, roof, roof, roof}
	} else {
		centerX := x + size[0]/2
		centerZ := z + size[2]/2
		surfaceTop = r.projectStartHeight(router, heightmap, centerX, centerZ) - 1
		columnTops = r.ruinedPortalColumnTops(router, heightmap, x, x+size[0]-1, z, z+size[2]-1)
	}

	y := ruinedPortalFindSuitableY(random, setup.Placement, airPocket, surfaceTop, size[1], minY, columnTops)
	piece := makePiece(r, name, template, x, y, z, rotation, mirror, "", random)
	// 原版在 StructurePiecesBuilder 消费者里用起点位置的群系计算
	// Properties.cold，再构造 RuinedPortalPiece；本步不消耗结构随机流。
	cold := false
	if setup.CanBeCold && router != nil && router.biomes != nil {
		climate := router.biomes.Climate(router.biomes.BiomeAtBlock(x, y, z))
		cold = ruinedPortalEffectiveCold(setup, climate, router.setting.SeaLevel, x, y, z)
	}
	applyRuinedPortalSetupProcessors(&piece, setup, airPocket, cold)
	return &structureStart{pieces: []structurePiece{piece}}
}

// buildBuriedTreasure 在沙滩地下放置一个带官方 buried_treasure 战利品的箱子。
// 原版 BuriedTreasureStructure 只是一个单方块结构，没有模板拼装。
func (r *structureRuntime) buildBuriedTreasure(seed int64, originX, originZ int, router *Router) *structureStart {
	x := originX*16 + 8
	z := originZ*16 + 8
	// 原版 BuriedTreasureStructure 埋在海床下的沙层里（OCEAN_FLOOR_WG - 3）。
	y := r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z) - 3
	entity := GeneratedBlockEntity{
		Type: "minecraft:chest", LootTable: "minecraft:chests/buried_treasure",
		Data: nbtCompound{"id": "minecraft:chest"},
	}
	piece := structurePiece{
		name:   "minecraft:buried_treasure",
		origin: [3]int{x, y, z},
		size:   [3]int{1, 1, 1},
		blocks: []structureBlockPlacement{{pos: [3]int{x, y, z}, state: SurfaceBlock{Name: "minecraft:chest"}, entity: &entity}},
	}
	return &structureStart{pieces: []structurePiece{piece}}
}

// 1.21.11 反编译 fie 的两个模板数组。原版 ShipwreckStructure.generate
// 按 is_beached 选择数组，再用 structure 随机源取下标；顺序为
// Rotation -> 模板下标（没有 Mirror，沉船片段的随机流里也不消耗
// nextBoolean）。旧实现固定使用 4 个完整模板并额外镜像，既缩小了
// 变体集合，也让后续结构随机流错位。
var shipwreckBeachedTemplates = []string{
	"minecraft:shipwreck/with_mast",
	"minecraft:shipwreck/sideways_full",
	"minecraft:shipwreck/sideways_fronthalf",
	"minecraft:shipwreck/sideways_backhalf",
	"minecraft:shipwreck/rightsideup_full",
	"minecraft:shipwreck/rightsideup_fronthalf",
	"minecraft:shipwreck/rightsideup_backhalf",
	"minecraft:shipwreck/with_mast_degraded",
	"minecraft:shipwreck/rightsideup_full_degraded",
	"minecraft:shipwreck/rightsideup_fronthalf_degraded",
	"minecraft:shipwreck/rightsideup_backhalf_degraded",
}

var shipwreckUnderwaterTemplates = []string{
	"minecraft:shipwreck/with_mast",
	"minecraft:shipwreck/upsidedown_full",
	"minecraft:shipwreck/upsidedown_fronthalf",
	"minecraft:shipwreck/upsidedown_backhalf",
	"minecraft:shipwreck/sideways_full",
	"minecraft:shipwreck/sideways_fronthalf",
	"minecraft:shipwreck/sideways_backhalf",
	"minecraft:shipwreck/rightsideup_full",
	"minecraft:shipwreck/rightsideup_fronthalf",
	"minecraft:shipwreck/rightsideup_backhalf",
	"minecraft:shipwreck/with_mast_degraded",
	"minecraft:shipwreck/upsidedown_full_degraded",
	"minecraft:shipwreck/upsidedown_fronthalf_degraded",
	"minecraft:shipwreck/upsidedown_backhalf_degraded",
	"minecraft:shipwreck/sideways_full_degraded",
	"minecraft:shipwreck/sideways_fronthalf_degraded",
	"minecraft:shipwreck/sideways_backhalf_degraded",
	"minecraft:shipwreck/rightsideup_full_degraded",
	"minecraft:shipwreck/rightsideup_fronthalf_degraded",
	"minecraft:shipwreck/rightsideup_backhalf_degraded",
}

// buildShipwreck 保留旧入口，供既有测试按非搁浅沉船调用。
func (r *structureRuntime) buildShipwreck(seed int64, originX, originZ int, router *Router) *structureStart {
	return r.buildShipwreckWithDefinition(structureDefinition{}, seed, originX, originZ, router)
}

// buildShipwreckWithDefinition 使用官方 shipwreck/* 模板生成沉船。
// 原版依据（1.21.11 fie）：
//   - is_beached 选 11 个搁浅模板或 20 个水下模板；
//   - 搁浅沉船投影 WORLD_SURFACE_WG，水下沉船投影 OCEAN_FLOOR_WG；
//   - 片段只有 Rotation，没有 Mirror。
//
// 已知近似：原版 ShipwreckPiece.postProcess 还会按模板覆盖范围内的
// 最低/平均高度重新计算 y，并在搁浅时减去模板高度的一半与 nextInt(3)；
// 这里仍用生成点单列高度，尚未逐方块对齐该后处理。
func (r *structureRuntime) buildShipwreckWithDefinition(def structureDefinition, seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*341873128712 + int64(originZ)*132897987541)
	rotation := templateRotation(random.nextIntBounded(4))
	templates := shipwreckUnderwaterTemplates
	heightmap := "OCEAN_FLOOR_WG"
	if def.IsBeached {
		templates = shipwreckBeachedTemplates
		heightmap = "WORLD_SURFACE_WG"
	}
	name := templates[random.nextIntBounded(len(templates))]
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return nil
	}
	x := originX*16 + 8
	z := originZ*16 + 8
	y := r.projectStartHeight(router, heightmap, x, z)
	piece := makePiece(r, name, template, x, y, z, rotation, false, "", random)
	return &structureStart{pieces: []structurePiece{piece}}
}
