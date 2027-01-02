//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"sync"

	"gmcs/internal/registry"
)

// 本文件按 1.21.11 反编译实现 DripstoneClusterFeature（exq）、
// LargeDripstoneFeature（eyn）、PointedDripstoneFeature（eyt）以及
// DripstoneUtils（exr）和 Column（eug）。旧实现只做了近似堆叠，既没有
// 按 Column 搜索洞顶/洞底，也没有使用 3×3 WorldGenRegion，导致滴水石
// 洞穴（dripstone_caves）整体位置和数量都与原版偏差很大。

type dripstoneBlockAccess = geodeBlockAccess

type dripstoneColumn struct {
	hasCeiling bool
	ceiling    int
	hasFloor   bool
	floor      int
}

func (c dripstoneColumn) height() (int, bool) {
	if c.hasCeiling && c.hasFloor {
		return c.ceiling - c.floor - 1, true
	}
	return 0, false
}

func (c dripstoneColumn) withFloor(y int) dripstoneColumn {
	c.hasFloor = true
	c.floor = y
	return c
}

func dripstoneIsAirOrWater(block SurfaceBlock) bool {
	return block.IsAir() || block.Name == "minecraft:water"
}

func dripstoneIsAirOrWaterOrLava(block SurfaceBlock) bool {
	return block.IsAir() || block.Name == "minecraft:water" || block.Name == "minecraft:lava"
}

func dripstoneIsNeitherEmptyNorWater(block SurfaceBlock) bool {
	return !block.IsAir() && block.Name != "minecraft:water"
}

var (
	dripstoneBlock             = SurfaceBlock{Name: "minecraft:dripstone_block"}
	dripstoneWaterSourceBlock  = SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}
	dripstoneHorizontalOffsets = [4][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}}

	r1604DripstoneIDsOnce    sync.Once
	r1604DripstoneBlockID    uint16
	r1604DripstoneWaterID    uint16
	r1604PointedDripstoneIDs [2][5][2]uint16
)

func r1604EnsureDripstoneIDs() {
	r1604DripstoneIDsOnce.Do(func() {
		r1604DripstoneBlockID = internBlock(dripstoneBlock)
		r1604DripstoneWaterID = internBlock(dripstoneWaterSourceBlock)
		for d := range pointedDripstoneStates {
			for t := range pointedDripstoneStates[d] {
				for w := range pointedDripstoneStates[d][t] {
					r1604PointedDripstoneIDs[d][t][w] = internBlock(pointedDripstoneStates[d][t][w])
				}
			}
		}
	})
}

func r1604DripstoneSetBlockID(view dripstoneBlockAccess, x, y, z int, id uint16, fallback SurfaceBlock) {
	switch v := view.(type) {
	case *GeneratedChunk:
		v.SetBlockID(x, y, z, id)
	case *featureWorld:
		v.SetBlockID(x, y, z, id)
	default:
		view.SetBlock(x, y, z, fallback)
	}
}

func dripstoneIsBase(block SurfaceBlock) bool {
	if block.Name == "minecraft:dripstone_block" {
		return true
	}
	if block.IsAir() {
		return false
	}
	return registry.BlockNameInTag("minecraft:dripstone_replaceable_blocks", block.Name)
}

func dripstoneIsBaseOrLava(block SurfaceBlock) bool {
	return dripstoneIsBase(block) || block.Name == "minecraft:lava"
}

func dripstoneIsBaseStoneOverworld(block SurfaceBlock) bool {
	if block.IsAir() {
		return false
	}
	return registry.BlockNameInTag("minecraft:base_stone_overworld", block.Name)
}

func dripstoneIsLava(block SurfaceBlock) bool {
	return block.Name == "minecraft:lava"
}

// dripstoneColumnScan 对应 Column.scan(reader, pos, range, p1, p2)。
func dripstoneColumnScan(view dripstoneBlockAccess, x, y, z, searchRange int, pred1 func(SurfaceBlock) bool, pred2 func(SurfaceBlock) bool) (dripstoneColumn, bool) {
	if !pred1(view.BlockAt(x, y, z)) {
		return dripstoneColumn{}, false
	}
	ceiling := y
	for i := 1; i < searchRange && pred1(view.BlockAt(x, ceiling, z)); i++ {
		ceiling++
	}
	hasCeiling := pred2(view.BlockAt(x, ceiling, z))
	if !hasCeiling {
		ceiling = 0
	}
	floor := y
	for i := 1; i < searchRange && pred1(view.BlockAt(x, floor, z)); i++ {
		floor--
	}
	hasFloor := pred2(view.BlockAt(x, floor, z))
	if !hasFloor {
		floor = 0
	}
	return dripstoneColumn{hasCeiling: hasCeiling, ceiling: ceiling, hasFloor: hasFloor, floor: floor}, true
}

// dripstoneReplaceIfPossible 对应 DripstoneUtils.replaceBlockIfPossible。
func dripstoneReplaceIfPossible(view dripstoneBlockAccess, x, y, z int) bool {
	block := view.BlockAt(x, y, z)
	if block.IsAir() || !registry.BlockNameInTag("minecraft:dripstone_replaceable_blocks", block.Name) {
		return false
	}
	r1604EnsureDripstoneIDs()
	r1604DripstoneSetBlockID(view, x, y, z, r1604DripstoneBlockID, dripstoneBlock)
	return true
}

func dripstoneReplaceWithBlocks(view dripstoneBlockAccess, x, y, z, height, dy int) {
	cx, cy, cz := x, y, z
	for i := 0; i < height; i++ {
		if !dripstoneReplaceIfPossible(view, cx, cy, cz) {
			return
		}
		cy += dy
	}
}

// dripstoneThicknesses 对应 DripstoneUtils.buildBaseToTipColumn。
func dripstoneThicknesses(height int, tipMerge bool) []string {
	if height < 1 {
		return nil
	}
	out := make([]string, 0, height)
	if height >= 3 {
		out = append(out, "base")
		for i := 0; i < height-3; i++ {
			out = append(out, "middle")
		}
	}
	if height >= 2 {
		out = append(out, "frustum")
	}
	if tipMerge {
		out = append(out, "tip_merge")
	} else {
		out = append(out, "tip")
	}
	return out
}

const (
	dripstoneThickTip = iota
	dripstoneThickTipMerge
	dripstoneThickFrustum
	dripstoneThickMiddle
	dripstoneThickBase
)

// pointedDripstoneStates 预分配全部 2×5×2=20 种不可变 pointed_dripstone 方块状态，
// 避免在 dripstoneGrowPointed 热路径中为每个方块分配 map[string]string。
var pointedDripstoneStates = func() [2][5][2]SurfaceBlock {
	dirs := [2]string{"down", "up"}
	thicks := [5]string{"tip", "tip_merge", "frustum", "middle", "base"}
	waters := [2]string{"false", "true"}
	var table [2][5][2]SurfaceBlock
	for d, dir := range dirs {
		for t, thick := range thicks {
			for w, water := range waters {
				table[d][t][w] = SurfaceBlock{
					Name: "minecraft:pointed_dripstone",
					Properties: map[string]string{
						"vertical_direction": dir,
						"thickness":          thick,
						"waterlogged":        water,
					},
				}
			}
		}
	}
	return table
}()

// dripstoneGrowPointed 对应 DripstoneUtils.growPointedDripstone。
func dripstoneGrowPointed(view dripstoneBlockAccess, x, y, z, direction int, height int, tipMerge bool) {
	if height <= 0 || !dripstoneIsBase(view.BlockAt(x, y-direction, z)) {
		return
	}
	r1604EnsureDripstoneIDs()
	dirIdx := 0
	if direction > 0 {
		dirIdx = 1
	}
	cy := y
	for step := 0; step < height; step++ {
		var thickIdx int
		switch {
		case step == height-1:
			if tipMerge {
				thickIdx = dripstoneThickTipMerge
			} else {
				thickIdx = dripstoneThickTip
			}
		case step == height-2:
			thickIdx = dripstoneThickFrustum
		case step == 0:
			thickIdx = dripstoneThickBase
		default:
			thickIdx = dripstoneThickMiddle
		}
		waterIdx := 0
		if hasWaterFluid(view.BlockAt(x, cy, z)) {
			waterIdx = 1
		}
		r1604DripstoneSetBlockID(view, x, cy, z, r1604PointedDripstoneIDs[dirIdx][thickIdx][waterIdx], pointedDripstoneStates[dirIdx][thickIdx][waterIdx])
		cy += direction
	}
}

func boolString(v bool) string {
	if v {
		return "true"
	}
	return "false"
}

// dripstoneGetHeight 对应 DripstoneUtils.getDripstoneHeight。
func dripstoneGetHeight(distance, radius, density, bluntness float64) float64 {
	if radius <= 0 || math.IsNaN(radius) || math.IsInf(radius, 0) {
		return 0
	}
	if distance < bluntness {
		distance = bluntness
	}
	const k = 0.384
	x := distance / radius * k
	if x <= 0 || math.IsNaN(x) || math.IsInf(x, 0) {
		return 0
	}
	a := 0.75 * math.Pow(x, 1.3333333333333333)
	b := math.Pow(x, 0.6666666666666666)
	c := 0.3333333333333333 * math.Log(x)
	value := density * (a - b - c)
	if value < 0 || math.IsNaN(value) || math.IsInf(value, 0) {
		value = 0
	}
	return value / k * radius
}

// dripstoneCircleEmbedded 对应 DripstoneUtils.isCircleMostlyEmbeddedInStone。
func dripstoneCircleEmbedded(view dripstoneBlockAccess, x, y, z, radius int) bool {
	if view == nil || radius <= 0 {
		return false
	}
	if dripstoneIsAirOrWaterOrLava(view.BlockAt(x, y, z)) {
		return false
	}
	const six = 6.0
	step := six / float32(radius)
	for angle := float32(0); angle < float32(math.Pi*2); angle += step {
		// 原版 Mth.cos/Mth.sin 使用 65536 项查表，并且 float → int 是截断
		// 而非 floor（负半轴会差 1 格）。
		dx := int(mthCos(float64(angle)) * float32(radius))
		dz := int(mthSin(float64(angle)) * float32(radius))
		if dripstoneIsAirOrWaterOrLava(view.BlockAt(x+dx, y, z+dz)) {
			return false
		}
	}
	return true
}

// floatProviderFeatureSample 按原版 SampleFloat/IntProvider 语义采样。
func (p floatProvider) sampleFeature(random *legacyRandom) float32 {
	switch p.kind {
	case "constant":
		return p.constant
	case "minecraft:uniform":
		return random.nextFloat()*(p.maximum-p.minimum) + p.minimum
	case "minecraft:trapezoid":
		width := p.maximum - p.minimum
		plateau := (width - p.plateau) / 2
		outer := width - plateau
		return p.minimum + random.nextFloat()*outer + random.nextFloat()*plateau
	case "minecraft:clamped_normal":
		value := p.mean + float32(random.nextGaussian())*p.deviation
		if value < p.minInclusive {
			return p.minInclusive
		}
		if value > p.maxInclusive {
			return p.maxInclusive
		}
		return value
	default:
		return p.constant
	}
}

type largeDripstoneConfiguration struct {
	floorRange              int
	columnRadius            intProvider
	heightScale             floatProvider
	maxColumnRadiusToHeight float32
	stalactiteBluntness     floatProvider
	stalagmiteBluntness     floatProvider
	windSpeed               floatProvider
	minRadiusForWind        int
	minBluntnessForWind     float32
}

func parseLargeDripstoneConfiguration(raw json.RawMessage) largeDripstoneConfiguration {
	cfg := largeDripstoneConfiguration{
		floorRange:              30,
		columnRadius:            intProvider{kind: "minecraft:uniform", minimum: 3, maximum: 19},
		heightScale:             floatProvider{kind: "minecraft:uniform", minimum: 0.4, maximum: 2},
		maxColumnRadiusToHeight: 0.33,
		stalactiteBluntness:     floatProvider{kind: "minecraft:uniform", minimum: 0.3, maximum: 0.9},
		stalagmiteBluntness:     floatProvider{kind: "minecraft:uniform", minimum: 0.4, maximum: 1},
		windSpeed:               floatProvider{kind: "minecraft:uniform", minimum: 0, maximum: 0.3},
		minRadiusForWind:        4,
		minBluntnessForWind:     0.6,
	}
	if len(raw) == 0 {
		return cfg
	}
	var encoded struct {
		FloorRange          *int            `json:"floor_to_ceiling_search_range"`
		ColumnRadius        json.RawMessage `json:"column_radius"`
		HeightScale         json.RawMessage `json:"height_scale"`
		Ratio               *float32        `json:"max_column_radius_to_cave_height_ratio"`
		StalactiteBluntness json.RawMessage `json:"stalactite_bluntness"`
		StalagmiteBluntness json.RawMessage `json:"stalagmite_bluntness"`
		WindSpeed           json.RawMessage `json:"wind_speed"`
		MinRadiusForWind    *int            `json:"min_radius_for_wind"`
		MinBluntness        *float32        `json:"min_bluntness_for_wind"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return cfg
	}
	if encoded.FloorRange != nil {
		cfg.floorRange = *encoded.FloorRange
	}
	parseInt := func(raw json.RawMessage, dst *intProvider) {
		if len(raw) == 0 {
			return
		}
		if v, err := parseIntProvider(raw); err == nil {
			*dst = v
		}
	}
	parseFloat := func(raw json.RawMessage, dst *floatProvider) {
		if len(raw) == 0 {
			return
		}
		if v, err := parseFloatProvider(raw); err == nil {
			*dst = v
		}
	}
	parseInt(encoded.ColumnRadius, &cfg.columnRadius)
	parseFloat(encoded.HeightScale, &cfg.heightScale)
	if encoded.Ratio != nil {
		cfg.maxColumnRadiusToHeight = *encoded.Ratio
	}
	parseFloat(encoded.StalactiteBluntness, &cfg.stalactiteBluntness)
	parseFloat(encoded.StalagmiteBluntness, &cfg.stalagmiteBluntness)
	parseFloat(encoded.WindSpeed, &cfg.windSpeed)
	if encoded.MinRadiusForWind != nil {
		cfg.minRadiusForWind = *encoded.MinRadiusForWind
	}
	if encoded.MinBluntness != nil {
		cfg.minBluntnessForWind = *encoded.MinBluntness
	}
	return cfg
}

type largeDripstoneWind struct {
	originY int
	hasWind bool
	dx, dz  float64
}

func (w *largeDripstoneWind) offset(x, y, z int) (int, int, int) {
	if !w.hasWind {
		return x, y, z
	}
	dy := float64(w.originY - y)
	return x + int(math.Floor(w.dx*dy)), y, z + int(math.Floor(w.dz*dy))
}

type largeDripstoneColumn struct {
	x, y, z     int
	isUp        bool
	radius      int
	bluntness   float64
	heightScale float64
}

func (c *largeDripstoneColumn) heightAt(distance float32) int {
	return int(dripstoneGetHeight(float64(distance), float64(c.radius), c.heightScale, c.bluntness))
}

func (c *largeDripstoneColumn) hasWind(cfg largeDripstoneConfiguration) bool {
	return c.radius >= cfg.minRadiusForWind && c.bluntness >= float64(cfg.minBluntnessForWind)
}

func (c *largeDripstoneColumn) scanAnchor(view dripstoneBlockAccess, wind *largeDripstoneWind) bool {
	for c.radius > 1 {
		cx, cy, cz := c.x, c.y, c.z
		limit := c.heightAt(0)
		if limit > 10 {
			limit = 10
		}
		dy := 1
		if c.isUp {
			dy = -1
		}
		for i := 0; i < limit; i++ {
			if dripstoneIsLava(view.BlockAt(cx, cy, cz)) {
				return false
			}
			wx, wy, wz := wind.offset(cx, cy, cz)
			if dripstoneCircleEmbedded(view, wx, wy, wz, c.radius) {
				c.x, c.y, c.z = cx, cy, cz
				return true
			}
			cy += dy
		}
		c.radius /= 2
	}
	return false
}

func (c *largeDripstoneColumn) place(view dripstoneBlockAccess, chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, wind *largeDripstoneWind) {
columns:
	for dx := -c.radius; dx <= c.radius; dx++ {
		for dz := -c.radius; dz <= c.radius; dz++ {
			dist := float32(math.Sqrt(float64(dx*dx + dz*dz)))
			if dist > float32(c.radius) {
				continue
			}
			height := c.heightAt(dist)
			if height <= 0 {
				continue
			}
			if float64(random.nextFloat()) < 0.2 {
				height = int(float32(height) * (random.nextFloat()*(1.0-0.8) + 0.8))
			}
			px, py, pz := c.x+dx, c.y, c.z+dz
			placed := false
			topY := math.MaxInt
			if c.isUp {
				// WorldGenRegion.getHeight(WORLD_SURFACE) 返回 first available
				// （最高非空气方块 y + 1），不是高度图顶层 y。
				topY = treeViewHeightmap(chunk, world, px, pz, "WORLD_SURFACE") + 1
			}
			for i := 0; i < height && py < topY; i++ {
				wx, wy, wz := wind.offset(px, py, pz)
				block := view.BlockAt(wx, wy, wz)
				if dripstoneIsAirOrWater(block) {
					placed = true
					r1604EnsureDripstoneIDs()
					r1604DripstoneSetBlockID(view, wx, wy, wz, r1604DripstoneBlockID, dripstoneBlock)
				} else if placed && dripstoneIsBaseStoneOverworld(block) {
					// 原版 continue block1 跳到外层 dx 循环，跳过当前 dx 的
					// 其余 dz 列；旧实现只 break 当前列，导致同一行后续列
					// 仍继续放置额外的滴水石柱。
					continue columns
				}
				if c.isUp {
					py++
				} else {
					py--
				}
			}
		}
	}
}

func (r *Router) placeLargeDripstoneWithView(view dripstoneBlockAccess, chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := parseLargeDripstoneConfiguration(raw)
	r.placeLargeDripstoneWithConfig(view, chunk, world, random, cfg, x, y, z)
}

func (r *Router) placeLargeDripstoneWithConfig(view dripstoneBlockAccess, chunk *GeneratedChunk, world *featureWorld, random *legacyRandom, cfg largeDripstoneConfiguration, x, y, z int) {
	if !dripstoneIsAirOrWater(view.BlockAt(x, y, z)) {
		return
	}
	column, ok := dripstoneColumnScan(view, x, y, z, cfg.floorRange, dripstoneIsAirOrWater, dripstoneIsBaseOrLava)
	if !ok || !column.hasCeiling || !column.hasFloor {
		return
	}
	interiorHeight, ok := column.height()
	if !ok || interiorHeight < 4 {
		return
	}
	// 原版：clamped = Mth.clamp(interiorHeight * maxRatio, minRadius, maxRadius)，
	// 再 Mth.nextInt(random, minRadius, clamped)（两端闭区间）。
	// 旧实现把 clamp 分支写反：ratio > max 时反而增大上限，洞穴很高时
	// 会产生 30+ 格半径的巨型滴水石柱，单个区块写入上万格 dripstone_block。
	ratio := int(float32(interiorHeight) * cfg.maxColumnRadiusToHeight)
	minRadius := cfg.columnRadius.minimum
	maxRadius := cfg.columnRadius.maximum
	if ratio < minRadius {
		maxRadius = minRadius
	} else if ratio < maxRadius {
		maxRadius = ratio
	}
	radius := minRadius + random.nextIntBounded(maxRadius-minRadius+1)
	stalactite := largeDripstoneColumn{
		x: x, y: column.ceiling - 1, z: z, isUp: false, radius: radius,
		bluntness:   float64(cfg.stalactiteBluntness.sampleFeature(random)),
		heightScale: float64(cfg.heightScale.sampleFeature(random)),
	}
	stalagmite := largeDripstoneColumn{
		x: x, y: column.floor + 1, z: z, isUp: true, radius: radius,
		bluntness:   float64(cfg.stalagmiteBluntness.sampleFeature(random)),
		heightScale: float64(cfg.heightScale.sampleFeature(random)),
	}
	wind := largeDripstoneWind{originY: y}
	if stalactite.hasWind(cfg) && stalagmite.hasWind(cfg) {
		speed := cfg.windSpeed.sampleFeature(random)
		angle := random.nextFloat() * float32(math.Pi)
		wind.hasWind = true
		wind.dx = float64(mthCos(float64(angle)) * speed)
		wind.dz = float64(mthSin(float64(angle)) * speed)
	}
	canStalactite := stalactite.scanAnchor(view, &wind)
	canStalagmite := stalagmite.scanAnchor(view, &wind)
	if canStalactite {
		stalactite.place(view, chunk, world, random, &wind)
	}
	if canStalagmite {
		stalagmite.place(view, chunk, world, random, &wind)
	}
}

func (r *Router) placeLargeDripstone(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeLargeDripstoneWithView(chunk, chunk, nil, random, raw, x, y, z)
}

func (r *Router) placeLargeDripstoneInWorld(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if world == nil {
		r.placeLargeDripstone(chunk, random, raw, x, y, z)
		return
	}
	r.placeLargeDripstoneWithView(world, chunk, world, random, raw, x, y, z)
}

type dripstoneClusterConfiguration struct {
	floorRange            int
	height                intProvider
	radius                intProvider
	maxHeightDiff         int
	heightDeviation       int
	layerThickness        intProvider
	density               floatProvider
	wetness               floatProvider
	chanceAtMaxDistance   float32
	maxDistanceFromEdge   int
	maxDistanceFromCenter int
}

func parseDripstoneClusterConfiguration(raw json.RawMessage) dripstoneClusterConfiguration {
	cfg := dripstoneClusterConfiguration{
		floorRange:            12,
		height:                intProvider{kind: "minecraft:uniform", minimum: 3, maximum: 6},
		radius:                intProvider{kind: "minecraft:uniform", minimum: 2, maximum: 8},
		maxHeightDiff:         1,
		heightDeviation:       3,
		layerThickness:        intProvider{kind: "minecraft:uniform", minimum: 2, maximum: 4},
		density:               floatProvider{kind: "minecraft:uniform", minimum: 0.3, maximum: 0.7},
		wetness:               floatProvider{kind: "minecraft:clamped_normal", mean: 0.1, deviation: 0.3, minInclusive: 0.1, maxInclusive: 0.9},
		chanceAtMaxDistance:   0.1,
		maxDistanceFromEdge:   3,
		maxDistanceFromCenter: 8,
	}
	if len(raw) == 0 {
		return cfg
	}
	var encoded struct {
		FloorRange *int            `json:"floor_to_ceiling_search_range"`
		Height     json.RawMessage `json:"height"`
		Radius     json.RawMessage `json:"radius"`
		MaxDiff    *int            `json:"max_stalagmite_stalactite_height_diff"`
		Deviation  *int            `json:"height_deviation"`
		Thickness  json.RawMessage `json:"dripstone_block_layer_thickness"`
		Density    json.RawMessage `json:"density"`
		Wetness    json.RawMessage `json:"wetness"`
		Chance     *float32        `json:"chance_of_dripstone_column_at_max_distance_from_center"`
		EdgeAffect *int            `json:"max_distance_from_edge_affecting_chance_of_dripstone_column"`
		CenterBias *int            `json:"max_distance_from_center_affecting_height_bias"`
	}
	if json.Unmarshal(raw, &encoded) != nil {
		return cfg
	}
	if encoded.FloorRange != nil {
		cfg.floorRange = *encoded.FloorRange
	}
	parseInt := func(raw json.RawMessage, dst *intProvider) {
		if len(raw) == 0 {
			return
		}
		if v, err := parseIntProvider(raw); err == nil {
			*dst = v
		}
	}
	parseFloat := func(raw json.RawMessage, dst *floatProvider) {
		if len(raw) == 0 {
			return
		}
		if v, err := parseFloatProvider(raw); err == nil {
			*dst = v
		}
	}
	parseInt(encoded.Height, &cfg.height)
	parseInt(encoded.Radius, &cfg.radius)
	parseInt(encoded.Thickness, &cfg.layerThickness)
	parseFloat(encoded.Density, &cfg.density)
	parseFloat(encoded.Wetness, &cfg.wetness)
	if encoded.MaxDiff != nil {
		cfg.maxHeightDiff = *encoded.MaxDiff
	}
	if encoded.Deviation != nil {
		cfg.heightDeviation = *encoded.Deviation
	}
	if encoded.Chance != nil {
		cfg.chanceAtMaxDistance = *encoded.Chance
	}
	if encoded.EdgeAffect != nil {
		cfg.maxDistanceFromEdge = *encoded.EdgeAffect
	}
	if encoded.CenterBias != nil {
		cfg.maxDistanceFromCenter = *encoded.CenterBias
	}
	return cfg
}

func clampedMapFloat(value, fromMin, fromMax, toMin, toMax float32) float32 {
	if fromMax == fromMin {
		return toMin
	}
	alpha := (value - fromMin) / (fromMax - fromMin)
	if alpha < 0 {
		return toMin
	}
	if alpha > 1 {
		return toMax
	}
	return toMin + alpha*(toMax-toMin)
}

func dripstoneClusterChance(radiusX, radiusZ, dx, dz int, cfg dripstoneClusterConfiguration) float64 {
	minRemain := radiusX - absInt(dx)
	if z := radiusZ - absInt(dz); z < minRemain {
		minRemain = z
	}
	return float64(clampedMapFloat(float32(minRemain), 0, float32(cfg.maxDistanceFromEdge), cfg.chanceAtMaxDistance, 1))
}

func dripstoneClusterHeight(random *legacyRandom, dx, dz int, densityValue float32, maxHeight int, cfg dripstoneClusterConfiguration) int {
	if random.nextFloat() > densityValue {
		return 0
	}
	dist := absInt(dx) + absInt(dz)
	bias := float32(0)
	if cfg.maxDistanceFromCenter != 0 {
		bias = clampedMapFloat(float32(dist), 0, float32(cfg.maxDistanceFromCenter), float32(maxHeight)/2, 0)
	}
	// 原版 ClampedNormalFloat.sample(random, mean=bias, deviation=heightDeviation, min=0, max=maxHeight)
	value := random.nextGaussian()
	normal := bias + float32(value)*float32(cfg.heightDeviation)
	if normal < 0 {
		normal = 0
	}
	if normal > float32(maxHeight) {
		normal = float32(maxHeight)
	}
	return int(normal)
}

func dripstoneCanPlacePool(view dripstoneBlockAccess, x, y, z int) bool {
	block := view.BlockAt(x, y, z)
	if block.Name == "minecraft:water" || block.Name == "minecraft:dripstone_block" || block.Name == "minecraft:pointed_dripstone" {
		return false
	}
	if hasWaterFluid(view.BlockAt(x, y+1, z)) {
		return false
	}
	for _, dir := range dripstoneHorizontalOffsets {
		nx, nz := x+dir[0], z+dir[1]
		nb := view.BlockAt(nx, y, nz)
		if !dripstoneIsBaseStoneOverworld(nb) && !hasWaterFluid(nb) {
			return false
		}
	}
	below := view.BlockAt(x, y-1, z)
	return dripstoneIsBaseStoneOverworld(below) || hasWaterFluid(below)
}

func (r *Router) placeDripstoneClusterColumn(view dripstoneBlockAccess, random *legacyRandom, x, originY, z, dx, dz int, wetness float32, chance float64, height int, densityValue float32, cfg dripstoneClusterConfiguration) {
	column, ok := dripstoneColumnScan(view, x, originY, z, cfg.floorRange, dripstoneIsAirOrWater, dripstoneIsNeitherEmptyNorWater)
	if !ok {
		return
	}
	if !column.hasCeiling && !column.hasFloor {
		return
	}
	wet := random.nextFloat() < wetness
	if wet && column.hasFloor && dripstoneCanPlacePool(view, x, column.floor, z) {
		fl := column.floor
		column = column.withFloor(fl - 1)
		r1604EnsureDripstoneIDs()
		r1604DripstoneSetBlockID(view, x, fl, z, r1604DripstoneWaterID, dripstoneWaterSourceBlock)
	}
	ceiling := column.ceiling
	floor := column.floor
	placeCeil := random.nextDouble() < chance
	stalactiteHeight := 0
	if column.hasCeiling && placeCeil && !dripstoneIsLava(view.BlockAt(x, ceiling, z)) {
		thickness := cfg.layerThickness.sample(random)
		dripstoneReplaceWithBlocks(view, x, ceiling, z, thickness, 1)
		maxHeight := height
		if column.hasFloor {
			if d := ceiling - floor; d < maxHeight {
				maxHeight = d
			}
		}
		stalactiteHeight = dripstoneClusterHeight(random, dx, dz, densityValue, maxHeight, cfg)
	}
	placeFloor := random.nextDouble() < chance
	stalagmiteHeight := 0
	if column.hasFloor && placeFloor && !dripstoneIsLava(view.BlockAt(x, floor, z)) {
		thickness := cfg.layerThickness.sample(random)
		dripstoneReplaceWithBlocks(view, x, floor, z, thickness, -1)
		if column.hasCeiling {
			delta := random.nextIntBounded(cfg.maxHeightDiff*2+1) - cfg.maxHeightDiff
			stalagmiteHeight = stalactiteHeight + delta
			if stalagmiteHeight < 0 {
				stalagmiteHeight = 0
			}
		} else {
			stalagmiteHeight = dripstoneClusterHeight(random, dx, dz, densityValue, height, cfg)
		}
	}
	stalactite := stalactiteHeight
	stalagmite := stalagmiteHeight
	if column.hasCeiling && column.hasFloor && ceiling-stalactite <= floor+stalagmite {
		top := ceiling
		bottom := floor
		low := top - stalactite
		if bottom+1 > low {
			low = bottom + 1
		}
		high := bottom + stalagmite
		if top-1 < high {
			high = top - 1
		}
		split := low + random.nextIntBounded(high-low+2)
		// 原版 bgj.b(random, low, high+1) = nextInt(high+1-low+1)+low
		// 上面按同样公式消费；split 的范围与 Java 一致。
		upper := split - 1
		stalactite = top - split
		stalagmite = upper - bottom
	}
	colHeight, hasHeight := column.height()
	tipMerge := random.nextBoolean() && stalactite > 0 && stalagmite > 0 && hasHeight && stalactite+stalagmite == colHeight
	if column.hasCeiling {
		dripstoneGrowPointed(view, x, ceiling-1, z, -1, stalactite, tipMerge)
	}
	if column.hasFloor {
		dripstoneGrowPointed(view, x, floor+1, z, 1, stalagmite, tipMerge)
	}
}

func (r *Router) placeDripstoneClusterWithView(view dripstoneBlockAccess, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := parseDripstoneClusterConfiguration(raw)
	r.placeDripstoneClusterWithConfig(view, random, cfg, x, y, z)
}

func (r *Router) placeDripstoneClusterWithConfig(view dripstoneBlockAccess, random *legacyRandom, cfg dripstoneClusterConfiguration, x, y, z int) {
	if !dripstoneIsAirOrWater(view.BlockAt(x, y, z)) {
		return
	}
	height := cfg.height.sample(random)
	wetness := cfg.wetness.sampleFeature(random)
	density := cfg.density.sampleFeature(random)
	radiusX := cfg.radius.sample(random)
	radiusZ := cfg.radius.sample(random)
	for dx := -radiusX; dx <= radiusX; dx++ {
		for dz := -radiusZ; dz <= radiusZ; dz++ {
			chance := dripstoneClusterChance(radiusX, radiusZ, dx, dz, cfg)
			r.placeDripstoneClusterColumn(view, random, x+dx, y, z+dz, dx, dz, wetness, chance, height, density, cfg)
		}
	}
}

func (r *Router) placeDripstoneCluster(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placeDripstoneClusterWithView(chunk, random, raw, x, y, z)
}

func (r *Router) placeDripstoneClusterInWorld(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if world == nil {
		r.placeDripstoneCluster(chunk, random, raw, x, y, z)
		return
	}
	r.placeDripstoneClusterWithView(world, random, raw, x, y, z)
}

// --- PointedDripstoneFeature ---

type pointedDripstoneConfiguration struct {
	chanceOfTallerDripstone   float32
	chanceOfDirectionalSpread float32
	chanceOfSpreadRadius2     float32
	chanceOfSpreadRadius3     float32
}

func parsePointedDripstoneConfiguration(raw json.RawMessage) pointedDripstoneConfiguration {
	var encoded struct {
		ChanceOfTallerDripstone   float32 `json:"chance_of_taller_dripstone"`
		ChanceOfDirectionalSpread float32 `json:"chance_of_directional_spread"`
		ChanceOfSpreadRadius2     float32 `json:"chance_of_spread_radius2"`
		ChanceOfSpreadRadius3     float32 `json:"chance_of_spread_radius3"`
	}
	if len(raw) > 0 {
		_ = json.Unmarshal(raw, &encoded)
	}
	return pointedDripstoneConfiguration{
		chanceOfTallerDripstone:   encoded.ChanceOfTallerDripstone,
		chanceOfDirectionalSpread: encoded.ChanceOfDirectionalSpread,
		chanceOfSpreadRadius2:     encoded.ChanceOfSpreadRadius2,
		chanceOfSpreadRadius3:     encoded.ChanceOfSpreadRadius3,
	}
}

var pointedDripstoneHorizontalDirections = [4][3]int{
	{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0},
}

var pointedDripstoneDirections = [6][3]int{
	{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0},
}

func pointedDripstoneTipDirection(view dripstoneBlockAccess, x, y, z int, random *legacyRandom) (int, bool) {
	above := dripstoneIsBase(view.BlockAt(x, y+1, z))
	below := dripstoneIsBase(view.BlockAt(x, y-1, z))
	switch {
	case above && below:
		if random.nextBoolean() {
			return -1, true
		}
		return 1, true
	case above:
		return -1, true
	case below:
		return 1, true
	default:
		return 0, false
	}
}

func pointedDripstonePatch(view dripstoneBlockAccess, random *legacyRandom, cfg pointedDripstoneConfiguration, x, y, z int) {
	dripstoneReplaceIfPossible(view, x, y, z)
	for _, horizontal := range pointedDripstoneHorizontalDirections {
		if random.nextFloat() > cfg.chanceOfDirectionalSpread {
			continue
		}
		px, pz := x+horizontal[0], z+horizontal[2]
		dripstoneReplaceIfPossible(view, px, y, pz)
		if random.nextFloat() > cfg.chanceOfSpreadRadius2 {
			continue
		}
		direction := pointedDripstoneDirections[random.nextIntBounded(len(pointedDripstoneDirections))]
		px, py, pz := px+direction[0], y+direction[1], pz+direction[2]
		dripstoneReplaceIfPossible(view, px, py, pz)
		if random.nextFloat() > cfg.chanceOfSpreadRadius3 {
			continue
		}
		direction = pointedDripstoneDirections[random.nextIntBounded(len(pointedDripstoneDirections))]
		dripstoneReplaceIfPossible(view, px+direction[0], py+direction[1], pz+direction[2])
	}
}

func (r *Router) placePointedDripstoneWithView(view dripstoneBlockAccess, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	cfg := parsePointedDripstoneConfiguration(raw)
	r.placePointedDripstoneWithConfig(view, random, cfg, x, y, z)
}

func (r *Router) placePointedDripstoneWithConfig(view dripstoneBlockAccess, random *legacyRandom, cfg pointedDripstoneConfiguration, x, y, z int) {
	direction, ok := pointedDripstoneTipDirection(view, x, y, z, random)
	if !ok {
		return
	}
	// 支持面位于 origin 的反方向。
	sx, sy, sz := x, y-direction, z
	pointedDripstonePatch(view, random, cfg, sx, sy, sz)
	height := 1
	if random.nextFloat() < cfg.chanceOfTallerDripstone && dripstoneIsAirOrWater(view.BlockAt(x, y+direction, z)) {
		height = 2
	}
	dripstoneGrowPointed(view, x, y, z, direction, height, false)
}

func (r *Router) placePointedDripstone(chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	r.placePointedDripstoneWithView(chunk, random, raw, x, y, z)
}

func (r *Router) placePointedDripstoneInWorld(world *featureWorld, chunk *GeneratedChunk, random *legacyRandom, raw json.RawMessage, x, y, z int) {
	if world == nil {
		r.placePointedDripstone(chunk, random, raw, x, y, z)
		return
	}
	r.placePointedDripstoneWithView(world, random, raw, x, y, z)
}

func buildPointedDripstoneColumn(chunk *GeneratedChunk, x, y, z, direction, height int) {
	dripstoneGrowPointed(chunk, x, y, z, direction, height, false)
}
