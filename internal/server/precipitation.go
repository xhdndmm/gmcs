//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strconv"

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
	// precipitationSampleBudget 是每 tick 的抽样列数上限（跨玩家轮转）。
	// 原版视距 10 时约 441 列/tick，这里约为其 1/7。
	precipitationSampleBudget = 64
	// precipitationRadiusChunks 是抽样范围（区块半径，与原版模拟距离同量级）。
	precipitationRadiusChunks = 8
	// snowMaxLayers 是雪层的最大层数（原版 SnowLayerBlock.MAX_LAYERS）。
	snowMaxLayers = 8
	// snowMeltSampleBudget 是每 tick 检查融化的方块位置数上限（与降雪同一抽样
	// 方案，但抽样单位是单个方块位置而不是方块列）。
	snowMeltSampleBudget = 64
	// snowMeltBlockLight 是雪层融化的方块光门槛：原版 1.21.11
	// SnowLayerBlock.randomTick 判断 getBrightness(LightLayer.BLOCK, pos) > 11，
	// 只看方块光（日光不会融雪），因此这里比较的是方块光而非 raw brightness。
	snowMeltBlockLight = 11
)

// snowLayerState 返回雪层方块在给定层数下的状态 ID。
func snowLayerState(layers int) (uint16, bool) {
	if layers < 1 {
		layers = 1
	}
	if layers > snowMaxLayers {
		layers = snowMaxLayers
	}
	return registry.BlockStateWithProps("minecraft:snow", map[string]string{
		"layers": strconv.Itoa(layers),
	})
}

// snowLayerCount 返回雪层方块的层数（非雪层返回 false）。
func snowLayerCount(state uint16) (int, bool) {
	name, props, ok := registry.StateProps(state)
	if !ok || name != "minecraft:snow" {
		return 0, false
	}
	layers, err := strconv.Atoi(props["layers"])
	if err != nil {
		return 0, false
	}
	return layers, true
}

// tickPrecipitation 在视距范围内抽样方块列：先执行雪层融化（任何天气都生效），
// 降雨（含降雪）时再执行一次原版 tickPrecipitation。抽样预算固定，按玩家轮转分配。
func (s *Server) tickPrecipitation(players []*session) {
	if len(players) == 0 {
		return
	}
	s.tickSnowMelt(players)
	if !s.isRaining() {
		return
	}
	w := s.worldFor(world.DimensionOverworld)
	if w == nil {
		return
	}
	s.precipitationCursor++
	for i := 0; i < precipitationSampleBudget; i++ {
		player := players[(s.precipitationCursor+i)%len(players)]
		if !player.isJoined() || player.dimensionID() != world.DimensionOverworld {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		cx := centerX + s.nextInt(2*precipitationRadiusChunks+1) - precipitationRadiusChunks
		cz := centerZ + s.nextInt(2*precipitationRadiusChunks+1) - precipitationRadiusChunks
		x := cx<<4 + s.nextInt(16)
		z := cz<<4 + s.nextInt(16)
		s.tryPrecipitation(w, x, z)
	}
}

// tickSnowMelt 在视距范围内抽样 3D 方块位置并执行一次原版
// SnowLayerBlock.randomTick。水平范围与降水抽样一致（区块半径
// precipitationRadiusChunks），竖直方向在整个世界高度内均匀取值（原版随机刻
// 覆盖 ticking chunk 的所有 section），因此被其他方块遮住、不在列顶的雪层同样
// 有机会被判定。雪层方块的随机刻与天气无关，因此该抽样每 tick 都运行（不要求
// 降雨）；与降雪一致，只在有玩家时抽样（原版随机刻只发生在 ticking chunk 里）。
func (s *Server) tickSnowMelt(players []*session) {
	w := s.worldFor(world.DimensionOverworld)
	if w == nil {
		return
	}
	s.precipitationCursor++
	for i := 0; i < snowMeltSampleBudget; i++ {
		player := players[(s.precipitationCursor+i)%len(players)]
		if !player.isJoined() || player.dimensionID() != world.DimensionOverworld {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		cx := centerX + s.nextInt(2*precipitationRadiusChunks+1) - precipitationRadiusChunks
		cz := centerZ + s.nextInt(2*precipitationRadiusChunks+1) - precipitationRadiusChunks
		x := cx<<4 + s.nextInt(16)
		z := cz<<4 + s.nextInt(16)
		y := world.WorldMinY + s.nextInt(world.WorldHeight)
		s.trySnowMeltAt(w, x, y, z)
	}
}

// trySnowMelt 对 (x, z) 列的列顶方块执行一次融化判定（“只看列顶”的便捷
// 入口，内部委托给 trySnowMeltAt）。逐格抽样的 tickSnowMelt 直接调用
// trySnowMeltAt，因此不在列顶的雪层也能被判定。
func (s *Server) trySnowMelt(w *world.World, x, z int) bool {
	column, ok := w.ColumnAt(x, z)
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
	state := w.BlockAt(x, y, z)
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
	s.dropBlockItem(world.DimensionOverworld, state, x, y, z, item.Empty())
	s.broadcastBlockUpdate(world.DimensionOverworld, x, y, z, int32(world.AirBlock))
	return true
}

// fillCauldronFromRain 在降雨列的最高方块为炼药锅时填充一级水。
func (s *Server) fillCauldronFromRain(w *world.World, x, z int) bool {
	column, ok := w.ColumnAt(x, z)
	if !ok || !column.HasTop {
		return false
	}
	name, ok := registry.BlockNameByState(column.TopState)
	if !ok {
		return false
	}
	level := 0
	switch name {
	case "minecraft:cauldron":
		level = 0
	case "minecraft:water_cauldron":
		r, exists := registry.BlockStateRangeOf(column.TopState)
		if !exists {
			return false
		}
		level = int(column.TopState-r.Start) + 1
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
	if level <= 0 {
		state, ok := registry.BlockStateIDs["minecraft:cauldron"]
		return state, ok
	}
	if level > 3 {
		return 0, false
	}
	state, ok := registry.BlockStateIDs["minecraft:water_cauldron"]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.Name != "minecraft:water_cauldron" {
		return 0, false
	}
	return r.Start + uint16(level-1), true
}

// tryPrecipitation 对一个方块列执行原版 tickPrecipitation：
//
//   - 群系降雪：该列最上方是水时冻成冰；已是雪层时加厚一层（原版
//     SnowLayerBlock.randomTick 的增厚效果）；否则在最高方块上方放一层雪；
//   - 群系降雨：炼药锅接雨水（water_cauldron level 1–3）；其他方块不变。
//
// 返回 true 表示方块发生了变化（已广播）。
func (s *Server) tryPrecipitation(w *world.World, x, z int) bool {
	biome, ok := w.BiomeAt(x, z)
	if !ok {
		return false
	}
	precipitation := world.PrecipitationAt(biome)
	if precipitation == world.PrecipitationRain {
		return s.fillCauldronFromRain(w, x, z)
	}
	if precipitation != world.PrecipitationSnow {
		return false
	}
	column, ok := w.ColumnAt(x, z)
	if !ok || !column.HasTop {
		return false
	}
	// 降雪填充炼药锅为细雪锅。
	if filled, ok := s.fillSnowCauldron(w, x, z, column); ok {
		return filled
	}
	// 水面结冰（原版 Biome.shouldFreeze：表层是水且群系足够冷）。
	if registry.IsWaterState(column.TopState) {
		ice, ok := registry.BlockStateIDs["minecraft:ice"]
		if !ok {
			return false
		}
		if !w.SetBlock(x, column.TopY, z, ice) {
			return false
		}
		s.broadcastBlockUpdate(world.DimensionOverworld, x, column.TopY, z, int32(ice))
		return true
	}
	// 已有雪层：加厚一层（原版积雪堆积）。
	if layers, isSnow := snowLayerCount(column.TopState); isSnow {
		if layers >= snowMaxLayers {
			return false
		}
		next, ok := snowLayerState(layers + 1)
		if !ok || !w.SetBlock(x, column.TopY, z, next) {
			return false
		}
		s.broadcastBlockUpdate(world.DimensionOverworld, x, column.TopY, z, int32(next))
		return true
	}
	// 新落雪：最高方块必须是可支撑雪的实心方块，且上方是空气。
	if column.TopY+1 >= world.WorldMinY+world.WorldHeight {
		return false
	}
	above := w.BlockAt(x, column.TopY+1, z)
	if above != world.AirBlock {
		return false
	}
	if len(registry.BlockStateShape(column.TopState)) == 0 {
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
	name, ok := registry.BlockNameByState(column.TopState)
	if !ok {
		return false, false
	}
	level := 0
	switch name {
	case "minecraft:cauldron":
		level = 0
	case "minecraft:powder_snow_cauldron":
		r, exists := registry.BlockStateRangeOf(column.TopState)
		if !exists {
			return false, true
		}
		level = int(column.TopState-r.Start) + 1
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
	if level < 1 || level > 3 {
		return 0, false
	}
	state, ok := registry.BlockStateIDs["minecraft:powder_snow_cauldron"]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(state)
	if !ok || r.Name != "minecraft:powder_snow_cauldron" {
		return 0, false
	}
	return r.Start + uint16(level-1), true
}

// cauldronLevel 返回炼药锅水位（空锅 0、water_cauldron 1–3）。
func cauldronLevel(state uint16) (int, bool) {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 0, false
	}
	switch name {
	case "minecraft:cauldron":
		return 0, true
	case "minecraft:water_cauldron":
		r, ok := registry.BlockStateRangeOf(state)
		if !ok {
			return 0, false
		}
		return int(state-r.Start) + 1, true
	}
	return 0, false
}
