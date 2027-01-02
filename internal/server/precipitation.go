//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 群系降水（原版 ServerLevel.tickChunk → tickPrecipitation + Biome.shouldSnow /
// shouldFreeze）与雪层融化（原版 SnowLayerBlock.randomTick）。
//
// 原版对每个可 tick 区块每 tick 抽一个随机方块列（视距 10 时约 441 列/tick），
// 按群系降水类型落雪/结冰；雪层融化则由方块随机刻驱动。gmcs 没有区块 tick
// 网格，两者都改为“每 tick 固定预算、跨玩家轮转”的抽样：抽样总量与在线人数
// 无关，积雪/结冰/融化因此比原版慢，但方块判定规则与原版一致。
const (
	// precipitationMinSampleBudget / precipitationMaxSampleBudget 控制按活跃玩家视距
	// 折算（原版每个 ticking chunk 每 tick 1/16 概率抽样）的每 tick 列抽样预算上下限。
	precipitationMinSampleBudget = 18
	precipitationMaxSampleBudget = 512
	// precipitationRadiusChunks 是抽样范围（区块半径，与原版模拟距离同量级）。
	precipitationRadiusChunks = 8
	// snowMaxLayers 是雪层的最大层数（原版 SnowLayerBlock.MAX_LAYERS）。
	snowMaxLayers = 8
	// precipitationBlockLightLimit 是原版 Biome.shouldFreeze / Biome.shouldSnow 的
	// 方块光上限（LightLayer.BLOCK < 10 才允许结冰或降雪堆积）。
	precipitationBlockLightLimit = 10
	// snowMeltSampleBudget 是每 tick 检查融化的方块位置数上限（与降雪同一抽样
	// 方案，但抽样单位是单个方块位置而不是方块列；雪层融化与冰融化共用这份预算）。
	snowMeltSampleBudget = 64
	// snowMeltBlockLight 是雪层融化的方块光门槛：原版 1.21.11
	// SnowLayerBlock.randomTick 判断 getBrightness(LightLayer.BLOCK, pos) > 11，
	// 只看方块光（日光不会融雪），因此这里比较的是方块光而非 raw brightness。
	snowMeltBlockLight = 11
	// iceMeltBlockLight 是冰融化的方块光门槛：原版 1.21.11 IceBlock.randomTick
	// 判断 getBrightness(LightLayer.BLOCK, pos) > 11 - state.getLightBlock()，
	// 冰块的 lightBlock 为 0，门槛因此是 11（同样只看方块光，日光不融冰）。
	iceMeltBlockLight = 11
)

type snowLayerCache struct {
	states [snowMaxLayers]uint16
	valid  [snowMaxLayers]bool
	minID  uint16
	maxID  uint16
	hasAny bool
	layer  []uint8
}

var cachedSnowLayers = sync.OnceValue(func() snowLayerCache {
	var c snowLayerCache
	for layers := 1; layers <= snowMaxLayers; layers++ {
		id, ok := registry.BlockStateWithProps("minecraft:snow", map[string]string{
			"layers": strconv.Itoa(layers),
		})
		if !ok {
			continue
		}
		c.states[layers-1] = id
		c.valid[layers-1] = true
		if !c.hasAny || id < c.minID {
			c.minID = id
		}
		if !c.hasAny || id > c.maxID {
			c.maxID = id
		}
		c.hasAny = true
	}
	if c.hasAny {
		c.layer = make([]uint8, int(c.maxID-c.minID)+1)
		for layers := 1; layers <= snowMaxLayers; layers++ {
			if c.valid[layers-1] {
				c.layer[c.states[layers-1]-c.minID] = uint8(layers)
			}
		}
	}
	return c
})

// snowLayerState 返回雪层方块在给定层数下的状态 ID。
func snowLayerState(layers int) (uint16, bool) {
	if layers < 1 {
		layers = 1
	}
	if layers > snowMaxLayers {
		layers = snowMaxLayers
	}
	c := cachedSnowLayers()
	return c.states[layers-1], c.valid[layers-1]
}

// snowLayerCount 返回雪层方块的层数（非雪层返回 false）。
func snowLayerCount(state uint16) (int, bool) {
	c := cachedSnowLayers()
	if !c.hasAny || state < c.minID || state > c.maxID {
		return 0, false
	}
	l := c.layer[state-c.minID]
	if l == 0 {
		return 0, false
	}
	return int(l), true
}

type r1508PrecipStateCache struct {
	iceID             uint16
	hasIce            bool
	waterID           uint16
	hasWater          bool
	cauldronID        uint16
	hasCauldron       bool
	waterCauldron     registry.BlockStateRange
	hasWaterCauldron  bool
	snowCauldron      registry.BlockStateRange
	hasSnowCauldron   bool
	lavaCauldron      registry.BlockStateRange
	hasLavaCauldron   bool
	dripstone         registry.BlockStateRange
	hasDripstoneValid bool
}

var r1508PrecipStates = sync.OnceValue(func() r1508PrecipStateCache {
	var c r1508PrecipStateCache
	c.iceID, c.hasIce = registry.BlockStateIDs["minecraft:ice"]
	c.waterID, c.hasWater = registry.BlockStateIDs["minecraft:water"]
	c.cauldronID, c.hasCauldron = registry.BlockStateIDs["minecraft:cauldron"]
	if id, ok := registry.BlockStateIDs["minecraft:water_cauldron"]; ok {
		if r, ok := registry.BlockStateRangeOf(id); ok && r.Name == "minecraft:water_cauldron" {
			c.waterCauldron = r
			c.hasWaterCauldron = true
		}
	}
	if id, ok := registry.BlockStateIDs["minecraft:powder_snow_cauldron"]; ok {
		if r, ok := registry.BlockStateRangeOf(id); ok && r.Name == "minecraft:powder_snow_cauldron" {
			c.snowCauldron = r
			c.hasSnowCauldron = true
		}
	}
	if id, ok := registry.BlockStateIDs["minecraft:lava_cauldron"]; ok {
		if r, ok := registry.BlockStateRangeOf(id); ok && r.Name == "minecraft:lava_cauldron" {
			c.lavaCauldron = r
			c.hasLavaCauldron = true
		}
	}
	if id, ok := registry.BlockStateIDs[pointedDripstoneBlockName]; ok {
		if r, ok := registry.BlockStateRangeOf(id); ok && r.Name == pointedDripstoneBlockName &&
			int(r.End-r.Start) == pointedDripstoneStateCount-1 {
			c.dripstone = r
			c.hasDripstoneValid = true
		}
	}
	return c
})

// tickPrecipitation 在视距范围内抽样方块列：先执行雪层/冰的融化（任何天气都生效），
// 降雨（含降雪）时再执行一次原版 tickPrecipitation。抽样预算固定，按玩家轮转分配。
func (s *Server) tickPrecipitation(players []*session) {
	if len(players) == 0 {
		return
	}
	s.tickMeltSampling(players)
	if !s.isRaining() {
		return
	}
	w := s.worldFor(world.DimensionOverworld)
	if w == nil {
		return
	}
	radius := s.precipitationRadius()
	budget := precipitationSamplesForTick(len(players), radius)
	s.precipitationCursor++
	for i := 0; i < budget; i++ {
		player := players[(s.precipitationCursor+i)%len(players)]
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionOverworld {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(pz) {
			continue
		}
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		cx := centerX + s.nextInt(2*radius+1) - radius
		cz := centerZ + s.nextInt(2*radius+1) - radius
		x := cx<<4 + s.nextInt(16)
		z := cz<<4 + s.nextInt(16)
		s.tryPrecipitation(w, x, z)
	}
}

// precipitationRadius 返回当前服务器的降水抽样区块半径（对齐原版模拟距离，下限 4、上限 16）。
func (s *Server) precipitationRadius() int {
	r := s.config.ViewDistance
	if r <= 0 {
		r = precipitationRadiusChunks
	}
	if r < 4 {
		r = 4
	}
	if r > 16 {
		r = 16
	}
	return r
}

// precipitationSamplesForTick 按原版 ServerLevel.tickChunk 每区块 1/16 概率抽样折算
// 每 tick 应抽样的列数：每玩家 ceil((2r+1)^2 / 16)，并约束在上下限内避免单人过慢或多人失控。
func precipitationSamplesForTick(playerCount, radius int) int {
	if playerCount <= 0 {
		return 0
	}
	if radius < 1 {
		radius = 1
	}
	if radius > 16 {
		radius = 16
	}
	side := 2*radius + 1
	perPlayer := (side*side + 15) / 16
	if playerCount > precipitationMaxSampleBudget/perPlayer {
		return precipitationMaxSampleBudget
	}
	total := playerCount * perPlayer
	if total < precipitationMinSampleBudget {
		total = precipitationMinSampleBudget
	}
	if total > precipitationMaxSampleBudget {
		total = precipitationMaxSampleBudget
	}
	return total
}

const (
	r2308PrecipMotionBlocking uint8 = 1 << iota
	r2308PrecipCanDripThrough
)

var r2308PrecipStateLUT = sync.OnceValue(func() []uint8 {
	var maxState uint16
	for _, def := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]uint8, int(maxState)+1)
	table[world.AirBlock] = r2308PrecipCanDripThrough
	for st := 0; st <= int(maxState); st++ {
		state := uint16(st)
		if state == world.AirBlock {
			continue
		}
		var flags uint8
		_, isFluid := fluidInfoOf(state)
		_, isSnow := snowLayerCount(state)
		if registry.BlockStateCollides(state) || isFluid || isSnow || registry.IsWaterloggedState(state) {
			flags |= r2308PrecipMotionBlocking
		}
		canDrip := true
		if fullCubeState(state) {
			canDrip = false
		} else if _, hasFlow := fluidInfoForFlow(state); hasFlow {
			canDrip = false
		} else {
			// REQUIRED_SPACE_TO_DRIP_THROUGH_NON_SOLID_BLOCK = (6,0,6)-(10,16,10)。
			for _, box := range registry.BlockStateShape(state) {
				if box.X1 < 10 && box.X2 > 6 && box.Z1 < 10 && box.Z2 > 6 &&
					box.Y1 < 16 && box.Y2 > 0 {
					canDrip = false
					break
				}
			}
		}
		if canDrip {
			flags |= r2308PrecipCanDripThrough
		}
		table[st] = flags
	}
	return table
})

// isMotionBlockingPrecipitationBlock 等价原版 Heightmap.Types.MOTION_BLOCKING：
// 具有碰撞体积的方块、流体（含含水方块）以及已有雪层（layers=1 无碰撞但仍承接积雪）
// 视为降水命中表面；花草、火把、告示牌等非阻挡方块不遮挡雨雪。
func isMotionBlockingPrecipitationBlock(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	table := r2308PrecipStateLUT()
	if int(state) < len(table) {
		return table[state]&r2308PrecipMotionBlocking != 0
	}
	if registry.BlockStateCollides(state) {
		return true
	}
	if _, isFluid := fluidInfoOf(state); isFluid {
		return true
	}
	if _, isSnow := snowLayerCount(state); isSnow {
		return true
	}
	if registry.IsWaterloggedState(state) {
		return true
	}
	return false
}

// motionBlockingColumnAt 从已加载列顶向下查找 MOTION_BLOCKING 最高表面，
// 跳过上方的空气、花草、火把、线等非运动阻挡方块。
func motionBlockingColumnAt(w *world.World, x, z int) (world.Column, bool) {
	if w == nil {
		return world.Column{}, false
	}
	column, ok := w.ColumnAtLoaded(x, z)
	if !ok || !column.HasTop {
		return world.Column{}, false
	}
	if isMotionBlockingPrecipitationBlock(column.TopState) {
		return column, true
	}
	var buf [16]uint16
	for top := column.TopY; top >= world.WorldMinY; top -= len(buf) {
		start := top - len(buf) + 1
		if start < world.WorldMinY {
			start = world.WorldMinY
		}
		n := w.LoadedColumn(x, start, top, z, buf[:])
		for i := n - 1; i >= 0; i-- {
			if isMotionBlockingPrecipitationBlock(buf[i]) {
				column.TopY = start + i
				column.TopState = buf[i]
				column.HasTop = true
				return column, true
			}
		}
	}
	return world.Column{}, false
}

// tickMeltSampling 在视距范围内抽样 3D 方块位置，对每个位置执行一次原版
// SnowLayerBlock.randomTick（雪层融化）与 IceBlock.randomTick（冰融化）。抽样
// 位置取被抽样玩家所在维度的世界，因此下界玩家附近的冰同样会因超热而融化，
// 末地/下界中放置的雪层也按方块光正常融化。水平范围与降水抽样一致（区块半径
// precipitationRadiusChunks），竖直方向在整个世界高度内均匀取值（原版随机刻
// 覆盖 ticking chunk 的所有 section），因此被其他方块遮住、不在列顶的雪层/冰块
// 同样有机会被判定。两者的随机刻都与天气无关，因此该抽样每 tick 都运行（不要求
// 降雨）；与降雪一致，只在有玩家时抽样（原版随机刻只发生在 ticking chunk 里）。
func (s *Server) tickMeltSampling(players []*session) {
	s.precipitationCursor++
	for i := 0; i < snowMeltSampleBudget; i++ {
		player := players[(s.precipitationCursor+i)%len(players)]
		if player == nil || !player.isJoined() {
			continue
		}
		dim := player.dimensionID()
		w := s.worldFor(dim)
		if w == nil {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if !finiteFloat(px) || !finiteFloat(pz) {
			continue
		}
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		cx := centerX + s.nextInt(2*precipitationRadiusChunks+1) - precipitationRadiusChunks
		cz := centerZ + s.nextInt(2*precipitationRadiusChunks+1) - precipitationRadiusChunks
		x := cx<<4 + s.nextInt(16)
		z := cz<<4 + s.nextInt(16)
		y := world.WorldMinY + s.nextInt(world.WorldHeight)
		s.tryMeltSample(dim, w, x, y, z)
	}
}

// tryMeltSample 对一次抽样位置依次执行雪层融化与冰融化随机刻。两者都按被抽样
// 玩家的维度判定：雪层只需要方块光 > 11；冰在下界超热时无条件融化。
func (s *Server) tryMeltSample(dim world.Dimension, w *world.World, x, y, z int) {
	state, ok := w.BlockAtLoaded(x, y, z)
	if !ok {
		// 随机刻只处理已加载区块；抽样命中未加载区块时不得触发载入/生成。
		return
	}
	s.trySnowMeltState(w, x, y, z, state)
	s.tryIceMeltState(w, dim, x, y, z, state)
}

// trySnowMelt 对 (x, z) 列的列顶方块执行一次融化判定（“只看列顶”的便捷
// 入口，内部委托给 trySnowMeltAt）。逐格抽样的 tickMeltSampling 直接调用
// trySnowMeltState，因此不在列顶的雪层也能被判定。
func (s *Server) trySnowMelt(w *world.World, x, z int) bool {
	column, ok := w.ColumnAtLoaded(x, z)
	if !ok || !column.HasTop {
		return false
	}
	return s.trySnowMeltAt(w, x, column.TopY, z)
}

// trySnowMeltAt 对单个方块位置执行一次原版 SnowLayerBlock.randomTick：该位置是
// 雪层（minecraft:snow，layers 1–8）且方块光 > 11 时，按原版 dropResources +
// removeBlock 掉落战利品并移除整个雪层方块（一次移除全部层数）。
//
// 掉落物沿用本仓库既有的雪层破坏掉落表。
func (s *Server) trySnowMeltAt(w *world.World, x, y, z int) bool {
	state, ok := w.BlockAtLoaded(x, y, z)
	if !ok {
		return false
	}
	return s.trySnowMeltState(w, x, y, z, state)
}

// trySnowMeltState 是 trySnowMeltAt 的状态已读取版本，供逐格抽样复用同一次
// 已加载区块查询（抽样同时要判断雪与冰，避免重复加锁）。融化后的方块更新与
// 掉落物属于世界所在维度：原版方块随机刻在所有维度生效，末地/下界中放置的
// 雪层同样会因方块光 > 11 融化。
func (s *Server) trySnowMeltState(w *world.World, x, y, z int, state uint16) bool {
	// 只有雪层（minecraft:snow，layers 1–8）有该随机刻；雪块 snow_block 不受影响。
	if _, isSnowLayer := snowLayerCount(state); !isSnowLayer {
		return false
	}
	if w.LightAt(x, y, z, false) <= snowMeltBlockLight {
		return false
	}
	if !w.SetBlock(x, y, z, world.AirBlock) {
		return false
	}
	// 原版先 dropResources 再 removeBlock；这里先移除再掉落，避免方块设置
	// 失败时重复产生掉落物。
	dim := w.Dimension()
	s.dropBlockItem(dim, state, x, y, z, item.Empty())
	s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
	return true
}

// tryIceMeltAt 对单个方块位置执行一次原版 IceBlock.randomTick：该位置是冰块
// （minecraft:ice）且方块光 > 11 时融化。原版 IceBlock.melt 在无降水群系
// （群系降水类型 NONE，例如下界/末地）直接移除冰块且不掉落；其余群系替换成
// 水源（minecraft:water，level 0）并调度流体刻。packed_ice / blue_ice /
// frosted_ice 没有该随机刻，不受影响。
func (s *Server) tryIceMeltAt(w *world.World, dim world.Dimension, x, y, z int) bool {
	state, ok := w.BlockAtLoaded(x, y, z)
	if !ok {
		return false
	}
	return s.tryIceMeltState(w, dim, x, y, z, state)
}

// tryIceMeltState 是 tryIceMeltAt 的状态已读取版本，见 trySnowMeltState。
func (s *Server) tryIceMeltState(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	c := r1508PrecipStates()
	if !c.hasIce || state != c.iceID {
		return false
	}
	// 只看方块光：日光/天空光不会让冰融化（原版 LightLayer.BLOCK）。
	if w.LightAt(x, y, z, false) <= iceMeltBlockLight {
		return false
	}
	// 原版 IceBlock.melt：无降水群系移除冰块，不产生水也不掉落。下界/末地
	// 整体无降水；主世界按群系的 has_precipitation 判断（沙漠/恶地等）。
	noPrecipitation := ultraWarm(dim) || dim == world.DimensionEnd
	if !noPrecipitation {
		if biome, biomeOK := w.BiomeAt(x, z); biomeOK &&
			world.PrecipitationAt(biome) == world.PrecipitationNone {
			noPrecipitation = true
		}
	}
	if noPrecipitation {
		if !w.SetBlock(x, y, z, world.AirBlock) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
		return true
	}
	if !c.hasWater || !w.SetBlock(x, y, z, c.waterID) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(c.waterID))
	s.updateFluidsAround(dim, x, y, z)
	s.scheduleFluidTick(dim, [3]int{x, y, z}, fluidTickDelay(waterBlockName, dim))
	return true
}

// fillCauldronFromRain 在降雨列的最高方块为炼药锅时填充一级水。
func (s *Server) fillCauldronFromRain(w *world.World, x, z int) bool {
	column, ok := motionBlockingColumnAt(w, x, z)
	if !ok || !column.HasTop {
		return false
	}
	return s.fillCauldronFromRainColumn(w, x, z, column)
}

func (s *Server) fillCauldronFromRainColumn(w *world.World, x, z int, column world.Column) bool {
	c := r1508PrecipStates()
	level := 0
	switch {
	case c.hasCauldron && column.TopState == c.cauldronID:
		level = 0
	case c.hasWaterCauldron && column.TopState >= c.waterCauldron.Start && column.TopState <= c.waterCauldron.End:
		level = int(column.TopState-c.waterCauldron.Start) + 1
	default:
		return false
	}
	if level >= 3 {
		return false
	}
	next, ok := cauldronWaterState(level + 1)
	if !ok || !w.SetBlock(x, column.TopY, z, next) {
		return false
	}
	s.broadcastBlockUpdate(world.DimensionOverworld, x, column.TopY, z, int32(next))
	return true
}

// cauldronWaterState 返回指定水位的炼药锅状态（0=空锅，1–3=water_cauldron）。
func cauldronWaterState(level int) (uint16, bool) {
	c := r1508PrecipStates()
	if level <= 0 {
		return c.cauldronID, c.hasCauldron
	}
	if level > 3 || !c.hasWaterCauldron {
		return 0, false
	}
	return c.waterCauldron.Start + uint16(level-1), true
}

// tryPrecipitation 对一个方块列执行原版 tickPrecipitation：
//
//   - 群系降雪：该列最上方是水时冻成冰；已是雪层时加厚一层（原版
//     SnowLayerBlock.randomTick 的增厚效果）；否则在最高方块上方放一层雪；
//   - 群系降雨：炼药锅接雨水（water_cauldron level 1–3）；其他方块不变。
//
// 返回 true 表示方块发生了变化（已广播）。
func (s *Server) tryPrecipitation(w *world.World, x, z int) bool {
	if w == nil {
		return false
	}
	biome, ok := w.BiomeAt(x, z)
	if !ok || world.PrecipitationAt(biome) == world.PrecipitationNone {
		return false
	}
	column, ok := motionBlockingColumnAt(w, x, z)
	if !ok || !column.HasTop {
		return false
	}
	// 原版 Biome.getPrecipitationAt(BlockPos) 按列顶上方坐标结合高度修正温度判定雨/雪。
	precipitation := world.PrecipitationAtY(biome, column.TopY+1)
	if precipitation == world.PrecipitationRain {
		return s.fillCauldronFromRainColumn(w, x, z, column)
	}
	if precipitation != world.PrecipitationSnow {
		return false
	}
	// 降雪填充炼药锅为细雪锅。
	if filled, ok := s.fillSnowCauldron(w, x, z, column); ok {
		return filled
	}
	// 水面结冰（原版 Biome.shouldFreeze：表层是静止水源且群系足够冷）。
	// 只有 source=true 的水源会结冰；流动水（level 1–7）与下落水（level 8）
	// 都保持原状，岩浆同样不参与结冰。
	if info, isFluid := fluidInfoOf(column.TopState); isFluid &&
		info.name == waterBlockName && info.source {
		if w.LightAt(x, column.TopY, z, false) >= precipitationBlockLightLimit {
			return false
		}
		c := r1508PrecipStates()
		if !c.hasIce {
			return false
		}
		if !w.SetBlock(x, column.TopY, z, c.iceID) {
			return false
		}
		s.broadcastBlockUpdate(world.DimensionOverworld, x, column.TopY, z, int32(c.iceID))
		// 结冰移除水源后通知周围流体重新计算等级并调度衰减刻。
		s.updateFluidsAround(world.DimensionOverworld, x, column.TopY, z)
		return true
	}
	maxSnowLayers := int(s.rules.maxSnowAccumulationHeightValue())
	if maxSnowLayers <= 0 {
		return false
	}
	if maxSnowLayers > snowMaxLayers {
		maxSnowLayers = snowMaxLayers
	}
	// 已有雪层：加厚一层（原版积雪堆积，需方块光 < 10）。
	if layers, isSnow := snowLayerCount(column.TopState); isSnow {
		if layers >= maxSnowLayers || w.LightAt(x, column.TopY, z, false) >= precipitationBlockLightLimit {
			return false
		}
		next, ok := snowLayerState(layers + 1)
		if !ok || !w.SetBlock(x, column.TopY, z, next) {
			return false
		}
		s.broadcastBlockUpdate(world.DimensionOverworld, x, column.TopY, z, int32(next))
		return true
	}
	// 新落雪：最高方块必须允许雪层存活、上方是空气且方块光 < 10。
	// 原版 SnowLayerBlock.canSurvive：snow_layer_cannot_survive_on（冰/浮冰/屏障）
	// 直接拒绝；snow_layer_can_survive_on（灵魂沙/蜂蜜块/泥）直接允许；其余要求
	// 顶面有碰撞形状。
	if column.TopY+1 >= world.WorldMinY+world.WorldHeight {
		return false
	}
	above := w.BlockAtNoLoad(x, column.TopY+1, z)
	if above != world.AirBlock {
		return false
	}
	if w.LightAt(x, column.TopY+1, z, false) >= precipitationBlockLightLimit {
		return false
	}
	if registry.BlockTagContains("minecraft:snow_layer_cannot_survive_on", column.TopState) {
		return false
	}
	if !registry.BlockTagContains("minecraft:snow_layer_can_survive_on", column.TopState) &&
		len(registry.BlockStateShape(column.TopState)) == 0 {
		return false
	}
	snow, ok := snowLayerState(1)
	if !ok {
		return false
	}
	if !w.SetBlock(x, column.TopY+1, z, snow) {
		return false
	}
	s.broadcastBlockUpdate(world.DimensionOverworld, x, column.TopY+1, z, int32(snow))
	return true
}

// fillSnowCauldron 在降雪群系把空炼药锅/细雪锅填充一级细雪。
func (s *Server) fillSnowCauldron(w *world.World, x, z int, column world.Column) (bool, bool) {
	c := r1508PrecipStates()
	level := 0
	switch {
	case c.hasCauldron && column.TopState == c.cauldronID:
		level = 0
	case c.hasSnowCauldron && column.TopState >= c.snowCauldron.Start && column.TopState <= c.snowCauldron.End:
		level = int(column.TopState-c.snowCauldron.Start) + 1
	case (c.hasWaterCauldron && column.TopState >= c.waterCauldron.Start && column.TopState <= c.waterCauldron.End) ||
		(c.hasLavaCauldron && column.TopState >= c.lavaCauldron.Start && column.TopState <= c.lavaCauldron.End):
		// 已有水或岩浆的炼药锅不会被降雪改写，也不应在上方堆雪层。
		return false, true
	default:
		return false, false
	}
	if level >= 3 {
		return false, true
	}
	next, ok := snowCauldronState(level + 1)
	if !ok || !w.SetBlock(x, column.TopY, z, next) {
		return false, true
	}
	s.broadcastBlockUpdate(world.DimensionOverworld, x, column.TopY, z, int32(next))
	return true, true
}

// snowCauldronState 返回指定细雪水位的 powder_snow_cauldron 状态。
func snowCauldronState(level int) (uint16, bool) {
	c := r1508PrecipStates()
	if level < 1 || level > 3 || !c.hasSnowCauldron {
		return 0, false
	}
	return c.snowCauldron.Start + uint16(level-1), true
}

// cauldronLevel 返回炼药锅水位（空锅 0、water_cauldron 1–3）。
func cauldronLevel(state uint16) (int, bool) {
	c := r1508PrecipStates()
	if c.hasCauldron && state == c.cauldronID {
		return 0, true
	}
	if c.hasWaterCauldron && state >= c.waterCauldron.Start && state <= c.waterCauldron.End {
		return int(state-c.waterCauldron.Start) + 1, true
	}
	return 0, false
}

// ---------------------------------------------------------------------------
// 滴水石锥（minecraft:pointed_dripstone）向炼药锅滴水
// ---------------------------------------------------------------------------
//
// 原版对照（1.21.11 PointedDripstoneBlock / AbstractCauldronBlock /
// LayeredCauldronBlock / CauldronBlock 字节码）：
//   - randomTick 对锥体起点调用 maybeTransferFluid(state, level, pos,
//     random.nextFloat())；水的转移概率为 WATER_TRANSFER_PROBABILITY_PER_RANDOM_TICK
//     = 0.17578125F（45/256），随机值 >= 该阈值时不转移；
//   - 只有“锥体起点”参与：vertical_direction=down 且上方不是 pointed_dripstone；
//   - 水源位于锥体根部方块上方一格。根部是从起点沿锥体向上穿过同朝向的
//     pointed_dripstone 后遇到的第一个非 pointed_dripstone（原版 findRootBlock），
//     getFluidAboveStalactite 取 rootPos.above() 的流体。水源必须是静止水
//     （Fluid == Fluids.WATER）；流动水、岩浆与其他流体不在本项范围；
//   - 从起点向下最多 10 格找到 thickness=tip 的锥尖，再从锥尖向下最多 10 格
//     穿过可滴水方块寻找可接收滴水的炼药锅；
//   - 空锅与 level 1–2 的 water_cauldron 每次水位 +1，满锅（level 3）不变；
//     powder_snow_cauldron 与 lava_cauldron 不接收水滴；
//   - 填充时播放世界事件 1047（水滴入锅音效），找到锅时在锥尖播放 1504
//     （滴水粒子/音效）。
//
// 已知近似：原版在找到锅后 scheduleTick(pos, cauldron, 50 + tipY - cauldronY)，
// 由 AbstractCauldronBlock.tick 再次验证后填充。gmcs 没有通用方块计划刻队列，
// 因此在触发的随机刻内直接填充；随机刻本身沿用本仓库每方块每 tick 3/4096 的
// 抽样节奏，长期平均填充间隔与“先调度、再延迟 50+distance tick”一致
// （约 4096/3/(45/256) ≈ 7767 tick/次），只是少了 50+distance tick 的固定延迟。

const (
	pointedDripstoneBlockName = "minecraft:pointed_dripstone"
	// pointedDripstoneWaterTransferChance 是原版水的随机刻转移概率
	// （PointedDripstoneBlock.WATER_TRANSFER_PROBABILITY_PER_RANDOM_TICK）。
	pointedDripstoneWaterTransferChance = 45.0 / 256.0
	// pointedDripstoneGrowthChance 是原版 GROWTH_PROBABILITY_PER_RANDOM_TICK
	// = 0.011377778F。
	pointedDripstoneGrowthChance = 0.011377778
	// pointedDripstoneSearchLength 是原版 findBlockVertical 的 maxSteps：
	// 搜索长度 11，从 1 开始循环，因此最多移动 10 格。
	pointedDripstoneSearchLength = 11
	// 1.21.11 blocks.json 中 pointed_dripstone 的 20 个状态按
	// thickness(5) × vertical_direction(up/down) × waterlogged(true/false)
	// 排列；状态 ID 连续，因此可由区间起点和偏移量推导属性。
	pointedDripstoneStateStride = 4
	pointedDripstoneStateCount  = 20
	// pointedDripstoneThicknessTip 是 thickness 枚举中的 tip 序号
	// （0=tip_merge、1=tip、2=frustum、3=middle、4=base）。
	pointedDripstoneThicknessTip = 1
	// cauldronDripWorldEvent 是原版 LevelEvent 1047：水滴入炼药锅
	// （block.pointed_dripstone.drip_water_into_cauldron）。
	cauldronDripWorldEvent = 1047
	// pointedDripstoneDripEvent 是原版 LevelEvent 1504：从锥尖滴落的粒子/音效。
	pointedDripstoneDripEvent = 1504
)

// pointedDripstoneProperties 是由方块状态 ID 推导出的 pointed_dripstone 属性。
type pointedDripstoneProperties struct {
	// thickness 是 DripstoneThickness 序号（tip_merge 0 … base 4）。
	thickness int
	// stalactite 报告 vertical_direction 是否为 down（锥体朝下）。
	stalactite bool
	// waterlogged 报告方块是否含水；含水锥尖不滴水（原版 canDrip）。
	waterlogged bool
}

// pointedDripstonePropertiesOf 解析 pointed_dripstone 状态属性。
// 状态区间布局与 1.21.11 blocks.json 一致；不是该方块或区间形状不符时返回
// false，而不是猜测。
func pointedDripstonePropertiesOf(state uint16) (pointedDripstoneProperties, bool) {
	c := r1508PrecipStates()
	if !c.hasDripstoneValid || state < c.dripstone.Start || state > c.dripstone.End {
		return pointedDripstoneProperties{}, false
	}
	offset := int(state - c.dripstone.Start)
	return pointedDripstoneProperties{
		thickness:   offset / pointedDripstoneStateStride,
		stalactite:  (offset/2)%2 == 1,
		waterlogged: offset%2 == 0,
	}, true
}

// canDripFromPointedDripstone 对应原版 canDrip：stalactite、thickness=tip 且
// 不含水。只有这个状态的锥尖会滴水。
func canDripFromPointedDripstone(state uint16) bool {
	p, ok := pointedDripstonePropertiesOf(state)
	return ok && p.stalactite && p.thickness == pointedDripstoneThicknessTip && !p.waterlogged
}

// isPointedDripstoneStart 对应原版 isStalactiteStartPos：锥体朝下且上方不是
// pointed_dripstone。随机刻的流体转移只从锥体起点尝试。
func isPointedDripstoneStart(w *world.World, x, y, z int, state uint16) bool {
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok || !p.stalactite {
		return false
	}
	above := w.BlockAtNoLoad(x, y+1, z)
	_, isDripstone := pointedDripstonePropertiesOf(above)
	return !isDripstone
}

// pointedDripstoneRoot 对应原版 findRootBlock：从锥体起点向上穿过同朝向的
// pointed_dripstone，返回第一个非 pointed_dripstone 方块（根部方块）。
// 原版 getFluidAboveStalactite 取 rootPos.above() 的流体作为滴液来源。
func pointedDripstoneRoot(w *world.World, x, y, z int, state uint16) (int, bool) {
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok || !p.stalactite {
		return 0, false
	}
	for i := 1; i < pointedDripstoneSearchLength; i++ {
		rootY := y + i
		if _, ok := world.SectionIndex(rootY); !ok {
			return 0, false
		}
		next := w.BlockAtNoLoad(x, rootY, z)
		nextProps, isDripstone := pointedDripstonePropertiesOf(next)
		if !isDripstone {
			return rootY, true
		}
		if !nextProps.stalactite {
			return 0, false
		}
	}
	return 0, false
}

// pointedDripstoneTip 对应原版 findTip：从锥体起点向下穿过同朝向的
// pointed_dripstone，返回 thickness=tip 的锥尖（最多移动 10 格）。
func pointedDripstoneTip(w *world.World, x, y, z int, state uint16) ([3]int, bool) {
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok || !p.stalactite {
		return [3]int{}, false
	}
	if p.thickness == pointedDripstoneThicknessTip {
		return [3]int{x, y, z}, true
	}
	for i := 1; i < pointedDripstoneSearchLength; i++ {
		tipY := y - i
		if _, ok := world.SectionIndex(tipY); !ok {
			return [3]int{}, false
		}
		next := w.BlockAtNoLoad(x, tipY, z)
		nextProps, isDripstone := pointedDripstonePropertiesOf(next)
		if !isDripstone || !nextProps.stalactite {
			return [3]int{}, false
		}
		if nextProps.thickness == pointedDripstoneThicknessTip {
			return [3]int{x, tipY, z}, true
		}
	}
	return [3]int{}, false
}

// waterSourceAt 报告该位置是否为静止水源（含 waterlogged 方块）。原版
// maybeTransferFluid 只接受 Fluid == Fluids.WATER，流动水（FLOWING_WATER）
// 不参与滴水填锅。
func waterSourceAt(w *world.World, x, y, z int) bool {
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	info, ok := fluidInfoForFlow(w.BlockAtNoLoad(x, y, z))
	return ok && info.name == waterBlockName && info.source
}

// canDripThroughState 对应原版 canDripThrough：空气可穿过；完整实心方块、
// 含流体/含水的方块、以及与中心 4×4 竖直通道相交的碰撞盒均不可穿过。
func canDripThroughState(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	table := r2308PrecipStateLUT()
	if int(state) < len(table) {
		return table[state]&r2308PrecipCanDripThrough != 0
	}
	if fullCubeState(state) {
		return false
	}
	if _, ok := fluidInfoForFlow(state); ok {
		return false
	}
	// REQUIRED_SPACE_TO_DRIP_THROUGH_NON_SOLID_BLOCK = (6,0,6)-(10,16,10)。
	for _, box := range registry.BlockStateShape(state) {
		if box.X1 < 10 && box.X2 > 6 && box.Z1 < 10 && box.Z2 > 6 &&
			box.Y1 < 16 && box.Y2 > 0 {
			return false
		}
	}
	return true
}

// waterCauldronStateInfo 返回炼药锅的水位和能否接收水滴。空锅可接收水滴；
// water_cauldron 任意水位都“可接收”（满锅由调用方跳过填充）；细雪锅与岩浆锅
// 不接收水滴；其他方块返回 isCauldron=false。
func waterCauldronStateInfo(state uint16) (level int, canReceive, isCauldron bool) {
	c := r1508PrecipStates()
	switch {
	case c.hasCauldron && state == c.cauldronID:
		return 0, true, true
	case c.hasWaterCauldron && state >= c.waterCauldron.Start && state <= c.waterCauldron.End:
		return int(state-c.waterCauldron.Start) + 1, true, true
	case (c.hasSnowCauldron && state >= c.snowCauldron.Start && state <= c.snowCauldron.End) ||
		(c.hasLavaCauldron && state >= c.lavaCauldron.Start && state <= c.lavaCauldron.End):
		return 0, false, true
	}
	return 0, false, false
}

// fillableWaterCauldronBelow 对应原版 findFillableCauldronBelowStalactiteTip：
// 从锥尖向下最多 10 格，穿过可滴水方块寻找可接收水滴的炼药锅。
func fillableWaterCauldronBelow(w *world.World, x, y, z int) ([3]int, int, bool) {
	for i := 1; i < pointedDripstoneSearchLength; i++ {
		cauldronY := y - i
		if _, ok := world.SectionIndex(cauldronY); !ok {
			return [3]int{}, 0, false
		}
		state := w.BlockAtNoLoad(x, cauldronY, z)
		level, canReceive, isCauldron := waterCauldronStateInfo(state)
		if isCauldron && canReceive {
			return [3]int{x, cauldronY, z}, level, true
		}
		// 不接收该流体的炼药锅（细雪锅/岩浆锅）不是目标；原版 canDripThrough
		// 对炼药锅外壳的中心通道返回 true，因此搜索会继续向下。
		if !canDripThroughState(state) {
			return [3]int{}, 0, false
		}
	}
	return [3]int{}, 0, false
}

// tickPointedDripstoneAt 执行 pointed_dripstone 随机刻：先按原版 water/lava
// 转移概率尝试滴液，再以 0.011377778 概率尝试锥体生长。
func (s *Server) tickPointedDripstoneAt(w *world.World, key containerKey, state uint16) {
	s.tryPointedDripstoneWaterTransfer(w, key, state, s.nextRandomFloat24())
	if s.nextRandomFloat24() >= pointedDripstoneGrowthChance {
		return
	}
	if !isPointedDripstoneStart(w, key.x, key.y, key.z, state) {
		return
	}
	s.growPointedDripstoneIfPossible(w, key.dim, key.x, key.y, key.z, state)
}

// tryPointedDripstoneWaterTransfer 应用原版水的随机刻概率门槛。roll 是
// random.nextFloat() 的等价随机值（[0,1)）：roll >= 45/256 时不转移。
func (s *Server) tryPointedDripstoneWaterTransfer(w *world.World, key containerKey, state uint16, roll float64) bool {
	if roll >= pointedDripstoneWaterTransferChance {
		return false
	}
	return s.fillCauldronFromDripstone(w, key.dim, key.x, key.y, key.z, state)
}

// fillCauldronFromDripstone 执行原版 maybeTransferFluid 的“找到炼药锅并调度
// 计划刻”阶段：验证锥体起点、根部水源、锥尖与下方炼药锅后，广播锥尖滴水
// 粒子/音效，并给炼药锅安排 50 + (tipY - cauldronY) tick 的方块计划刻。
// 真正的加水在 tickCauldronDripScheduled 中再次校验后执行。
// 返回是否找到可接收水滴的炼药锅并成功调度（满锅也会调度，但到期不改状态）。
func (s *Server) fillCauldronFromDripstone(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if !isPointedDripstoneStart(w, x, y, z, state) {
		return false
	}
	rootY, ok := pointedDripstoneRoot(w, x, y, z, state)
	if !ok || !waterSourceAt(w, x, rootY+1, z) {
		return false
	}
	tip, ok := pointedDripstoneTip(w, x, y, z, state)
	if !ok {
		return false
	}
	tipState := w.BlockAtNoLoad(tip[0], tip[1], tip[2])
	if !canDripFromPointedDripstone(tipState) {
		return false
	}
	cauldron, _, ok := fillableWaterCauldronBelow(w, tip[0], tip[1], tip[2])
	if !ok {
		return false
	}
	// 原版找到锅后立即播放锥尖滴水粒子/音效；满锅仍会调度，到期后由
	// LayeredCauldronBlock.isFull 判定不改变方块。
	s.broadcastWorldEvent(dim, tip, pointedDripstoneDripEvent, 0)
	delay := 50 + tip[1] - cauldron[1]
	if delay < 1 {
		delay = 1
	}
	s.scheduleRedstoneTick(dim, cauldron, delay)
	return true
}

// stalactiteTipAboveCauldron 对应 PointedDripstoneBlock.findStalactiteTipAboveCauldron：
// 从炼药锅上方穿过可滴水方块，最多 10 格寻找可滴水的石钟乳锥尖。
func stalactiteTipAboveCauldron(w *world.World, x, cauldronY, z int) ([3]int, uint16, bool) {
	for i := 1; i < pointedDripstoneSearchLength; i++ {
		y := cauldronY + i
		if _, ok := world.SectionIndex(y); !ok {
			return [3]int{}, 0, false
		}
		state := w.BlockAtNoLoad(x, y, z)
		if canDripFromPointedDripstone(state) {
			return [3]int{x, y, z}, state, true
		}
		if !canDripThroughState(state) {
			return [3]int{}, 0, false
		}
	}
	return [3]int{}, 0, false
}

// waterSourceAboveStalactite 验证锥尖上方根部方块再上方一格仍是静止水源。
func waterSourceAboveStalactite(w *world.World, tip [3]int, tipState uint16) bool {
	rootY, ok := pointedDripstoneRoot(w, tip[0], tip[1], tip[2], tipState)
	if !ok {
		return false
	}
	return waterSourceAt(w, tip[0], rootY+1, tip[2])
}

// tickCauldronDripScheduled 是炼药锅的滴水方块计划刻（原版
// AbstractCauldronBlock.tick）：重新寻找上方锥尖并验证水源，再执行
// receiveStalactiteDrip 提升水位。满锅保持原状态。
func (s *Server) tickCauldronDripScheduled(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	tip, tipState, ok := stalactiteTipAboveCauldron(w, pos[0], pos[1], pos[2])
	if !ok || !waterSourceAboveStalactite(w, tip, tipState) {
		return false
	}
	level, ok := cauldronLevel(state)
	if !ok || level >= 3 {
		return false
	}
	next, ok := cauldronWaterState(level + 1)
	if !ok || !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	s.broadcastWorldEvent(dim, pos, cauldronDripWorldEvent, 0)
	return true
}
