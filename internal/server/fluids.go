//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"slices"
	"strconv"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 流体模拟：水与岩浆的扩散（对照 1.21.11 反编译的 FlowingFluid/WaterFluid/
// LavaFluid/LiquidBlock 实现）。
//
// 方块状态编码与原版一致：level 0 = 源方块（amount 8），level 1–7 = 流动
// （amount = 8 − level，1 最厚），level ≥ 8 = 下落流体。
//
// 实现语义（逐字节码核对）：
//   - 计划刻延迟：水 5 tick；岩浆主世界 30、下界 10；
//   - dropOff：水 1；岩浆主世界 2、下界 1；slope 搜索距离：水 4；岩浆主世界 2、下界 4；
//   - tick：非源方块先重算（getNewLiquid：相邻两个同源 + 下方固体 → 变源
//     （无限水）；下方同流体 → 下落 level 8；否则 level = 相邻最大 amount −
//     dropOff；≤0 则消失）；然后按 spread 扩散：下方可扩散优先向下（并有
//     3+ 源邻居时同时向侧面），否则（源方块，或下方不是“水孔”）向侧面扩散；
//   - 侧向扩散按原版 getSpread/getSlopeDistance：只在能到达下落点的最短
//     路径方向、且在 slope 搜索距离内扩散；
//   - 砖石交互：岩浆方块的邻居更新里检查上方与水平的同流体；
//     水源 + 岩浆 → 黑曜石、流动水 + 岩浆 → 圆石（灵魂土 + 蓝冰 → 玄武岩）
//     并播放 1501 咝咝声；
//   - 水在下界立即蒸发（不放置/移除）；
//   - 桶：空桶收集源流体，水桶/岩浆桶放置源流体（下界倒水蒸发）。
//
// 已知简化（见 docs/TODO.md）：
//   - 含水方块按常量水源参与流体 tick 的相邻源计数、水位/下落判定、流向、
//     实体推动、海水判定与岩浆凝固（fluidInfoForFlow）；实体方块的碰撞形状
//     按原版 canPassThroughWall 参与面遮挡判定。它不是 LiquidBlock，不会被
//     流体替换或在 tick 中扩散：原版 SimpleWaterloggedBlock.placeLiquid 调度
//     的流动水 tick 会因位置上 FluidState 是水源类型而在 ServerLevel.tickFluid
//     的类型比较中被丢弃，这里保持同样的稳定水源语义；桶在含水方块上的
//     填充/取出由 buckets.go 单独处理；
//   - 流体摧毁可替换方块（草/花/火把/红石线等）时按
//     fluidReplaceableNames 生成同名物品掉落；没有同名物品的方块（火等）
//     保持静默；
//   - 岩浆不点燃相邻可燃方块、不随机造成伤害（伤害由环境的岩浆方块处理）；
//   - canPassThroughWall 用“目标方块朝向来源一侧的碰撞面是否完整”近似原版
//     Shapes.mergedFaceOccludes：本实现的来源总是无碰撞形状的流体方块，
//     合并面只取决于目标方块；
//   - 水不因下雨/细雪等外部因素更新。

// waterBlockName / lavaBlockName 是流体方块名。
const (
	waterBlockName = "minecraft:water"
	lavaBlockName  = "minecraft:lava"
)

// isWaterState 报告状态是否为任意等级的水。
func isWaterState(state uint16) bool {
	return registry.IsWaterState(state)
}

// isLavaState 报告状态是否为任意等级的岩浆。
func isLavaState(state uint16) bool {
	return registry.IsLavaState(state)
}

// fluidInfo 描述一个流体方块状态。
type fluidInfo struct {
	name    string
	source  bool
	falling bool
	// amount 是原版 FluidState.getAmount()：源 8、流动 8−level、下落 8。
	amount int
}

// 流体状态预计算表：流体判定在实体环境、流体高度与寻路热路径每帧调用
// 数万次，state→level 的字符串属性/strconv 解析不能留在每次查询中。
const (
	fluidStateKindNone uint8 = iota
	fluidStateKindWater
	fluidStateKindLava

	fluidStateFlagSource uint8 = 1 << iota
	fluidStateFlagFalling
)

var (
	fluidStateKind, fluidStateAmount, fluidStateFlags = buildFluidStateTables()

	waterSourceID, waterFallingID uint16
	lavaSourceID, lavaFallingID   uint16
	waterSourceOK, waterFallingOK bool
	lavaSourceOK, lavaFallingOK   bool
	waterFlowingIDs               [8]uint16
	waterFlowingOK                [8]bool
	lavaFlowingIDs                [8]uint16
	lavaFlowingOK                 [8]bool
)

func buildFluidStateTables() ([]uint8, []uint8, []uint8) {
	kinds := make([]uint8, registry.BlockWaterloggedStateCount)
	amounts := make([]uint8, registry.BlockWaterloggedStateCount)
	flags := make([]uint8, registry.BlockWaterloggedStateCount)
	for _, def := range []struct {
		name string
		kind uint8
	}{
		{waterBlockName, fluidStateKindWater},
		{lavaBlockName, fluidStateKindLava},
	} {
		for _, state := range registry.BlockPropertyStates[def.name] {
			level, err := strconv.Atoi(state.Props["level"])
			if err != nil || int(state.ID) >= len(kinds) {
				continue
			}
			kinds[state.ID] = def.kind
			switch {
			case level == 0:
				amounts[state.ID] = 8
				flags[state.ID] |= fluidStateFlagSource
				if def.kind == fluidStateKindWater {
					waterSourceID, waterSourceOK = state.ID, true
				} else {
					lavaSourceID, lavaSourceOK = state.ID, true
				}
			case level >= 8:
				amounts[state.ID] = 8
				flags[state.ID] |= fluidStateFlagFalling
				if level == 8 {
					if def.kind == fluidStateKindWater {
						waterFallingID, waterFallingOK = state.ID, true
					} else {
						lavaFallingID, lavaFallingOK = state.ID, true
					}
				}
			default:
				amount := uint8(8 - level)
				amounts[state.ID] = amount
				if def.kind == fluidStateKindWater {
					waterFlowingIDs[amount], waterFlowingOK[amount] = state.ID, true
				} else {
					lavaFlowingIDs[amount], lavaFlowingOK[amount] = state.ID, true
				}
			}
		}
	}
	return kinds, amounts, flags
}

// fluidInfoOf 解析水/岩浆方块状态（非流体返回 false）。使用预计算的 O(1)
// 状态表，避免在热路径重复解析方块属性字符串。
func fluidInfoOf(state uint16) (fluidInfo, bool) {
	if int(state) >= len(fluidStateKind) {
		return fluidInfo{}, false
	}
	var name string
	switch fluidStateKind[state] {
	case fluidStateKindWater:
		name = waterBlockName
	case fluidStateKindLava:
		name = lavaBlockName
	default:
		return fluidInfo{}, false
	}
	flags := fluidStateFlags[state]
	return fluidInfo{
		name:    name,
		source:  flags&fluidStateFlagSource != 0,
		falling: flags&fluidStateFlagFalling != 0,
		amount:  int(fluidStateAmount[state]),
	}, true
}

// fluidInfoForFlow 把含水方块（waterlogged）视为水源参与流向、推动和
// 相邻水位计算；它不参与流体方块的自身 tick，也不会被流体覆盖。
func fluidInfoForFlow(state uint16) (fluidInfo, bool) {
	kind := registry.StateKindOf(state)
	return fluidInfoForFlowWithKind(state, kind)
}

// fluidInfoForFlowWithKind 是 fluidInfoForFlow 的已查类别位版本，供热路径
// 避免重复访问 stateKindFlags。
func fluidInfoForFlowWithKind(state uint16, kind registry.StateKind) (fluidInfo, bool) {
	if kind&(registry.StateKindWater|registry.StateKindLava) == 0 {
		if kind&registry.StateKindWaterlogged != 0 {
			return fluidInfo{name: waterBlockName, source: true, amount: 8}, true
		}
		return fluidInfo{}, false
	}
	if info, ok := fluidInfoOf(state); ok {
		return info, true
	}
	if kind&registry.StateKindWaterlogged != 0 {
		return fluidInfo{name: waterBlockName, source: true, amount: 8}, true
	}
	return fluidInfo{}, false
}

// fluidSourceState 返回指定流体的源方块状态（level 0）。
func fluidSourceState(name string) (uint16, bool) {
	switch name {
	case waterBlockName:
		if waterSourceOK {
			return waterSourceID, true
		}
	case lavaBlockName:
		if lavaSourceOK {
			return lavaSourceID, true
		}
	}
	return registry.BlockStateWithProps(name, map[string]string{"level": "0"})
}

// fluidFallingState 返回指定流体的下落状态（level 8）。
func fluidFallingState(name string) (uint16, bool) {
	switch name {
	case waterBlockName:
		if waterFallingOK {
			return waterFallingID, true
		}
	case lavaBlockName:
		if lavaFallingOK {
			return lavaFallingID, true
		}
	}
	return registry.BlockStateWithProps(name, map[string]string{"level": "8"})
}

// fluidFlowingState 返回指定流体按 amount（1–7）对应的流动状态。
func fluidFlowingState(name string, amount int) (uint16, bool) {
	if amount <= 0 || amount > 7 {
		return 0, false
	}
	switch name {
	case waterBlockName:
		if waterFlowingOK[amount] {
			return waterFlowingIDs[amount], true
		}
	case lavaBlockName:
		if lavaFlowingOK[amount] {
			return lavaFlowingIDs[amount], true
		}
	}
	return registry.BlockStateWithProps(name, map[string]string{"level": strconv.Itoa(8 - amount)})
}

// ultraWarm 报告维度是否是主世界外的“超热”维度（下界；水会蒸发）。
func ultraWarm(dim world.Dimension) bool {
	return dim == world.DimensionNether
}

// fluidTickDelay 返回流体的计划刻延迟（水 5；岩浆 30/10）。
func fluidTickDelay(name string, dim world.Dimension) int {
	if name == waterBlockName {
		return 5
	}
	if ultraWarm(dim) {
		return 10
	}
	return 30
}

// fluidSpreadDelay 对应 FlowingFluid.getSpreadDelay：默认等于 tick delay；
// LavaFluid 在非源/非下落且新高度更高时以 1/4 概率把延迟乘 4。
func fluidSpreadDelay(s *Server, dim world.Dimension, oldInfo, newInfo fluidInfo) int {
	delay := fluidTickDelay(newInfo.name, dim)
	if newInfo.name == waterBlockName {
		return delay
	}
	if oldInfo.source || newInfo.source || oldInfo.falling || newInfo.falling {
		return delay
	}
	if newInfo.amount > oldInfo.amount && s.nextInt(4) == 0 {
		delay *= 4
	}
	return delay
}

// fluidDropOff 返回每格流体的等级衰减（水 1；岩浆 2/1）。
func fluidDropOff(name string, dim world.Dimension) int {
	if name == waterBlockName {
		return 1
	}
	if ultraWarm(dim) {
		return 1
	}
	return 2
}

// fluidSlopeDistance 返回流体的“找坡”搜索距离（水 4；岩浆 2/4）。
func fluidSlopeDistance(name string, dim world.Dimension) int {
	if name == waterBlockName {
		return 4
	}
	if ultraWarm(dim) {
		return 4
	}
	return 2
}

// fluidReplaceableNames 是会被流动液体摧毁替换的小型方块（近似原版
// canBeReplaced 判定；流体会倒入并覆盖这些方块，见文件头“已知简化”）。
var fluidReplaceableNames = map[string]bool{
	"minecraft:short_grass":         true,
	"minecraft:tall_grass":          true,
	"minecraft:fern":                true,
	"minecraft:large_fern":          true,
	"minecraft:dead_bush":           true,
	"minecraft:dandelion":           true,
	"minecraft:poppy":               true,
	"minecraft:cornflower":          true,
	"minecraft:oak_sapling":         true,
	"minecraft:spruce_sapling":      true,
	"minecraft:birch_sapling":       true,
	"minecraft:jungle_sapling":      true,
	"minecraft:acacia_sapling":      true,
	"minecraft:dark_oak_sapling":    true,
	"minecraft:sugar_cane":          true,
	"minecraft:snow":                true,
	"minecraft:fire":                true,
	"minecraft:soul_fire":           true,
	"minecraft:torch":               true,
	"minecraft:wall_torch":          true,
	"minecraft:copper_torch":        true,
	"minecraft:copper_wall_torch":   true,
	"minecraft:redstone_torch":      true,
	"minecraft:redstone_wall_torch": true,
	"minecraft:redstone_wire":       true,
	"minecraft:lily_pad":            true,
	"minecraft:rail":                true,
	"minecraft:powered_rail":        true,
	"minecraft:detector_rail":       true,
	"minecraft:activator_rail":      true,
	"minecraft:oak_button":          true,
	"minecraft:lever":               true,
	"minecraft:seagrass":            true,
	"minecraft:tall_seagrass":       true,
}

// fluidReplaceableStateTable 预计算每个方块状态是否可被流体替换，避免在
// 找坡与扩散热路径上反复调用 blockNameOf 并查询字符串表。
var fluidReplaceableStateTable = buildFluidReplaceableStateTable()

func buildFluidReplaceableStateTable() []bool {
	maxID := registry.BlockWaterloggedStateCount
	for name := range fluidReplaceableNames {
		if defaultID, ok := registry.BlockStateIDs[name]; ok {
			if r, ok := registry.BlockStateRangeOf(defaultID); ok && int(r.End)+1 > maxID {
				maxID = int(r.End) + 1
			}
		}
	}
	table := make([]bool, maxID)
	for name := range fluidReplaceableNames {
		defaultID, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		if r, ok := registry.BlockStateRangeOf(defaultID); ok {
			for id := int(r.Start); id <= int(r.End) && id < len(table); id++ {
				table[id] = true
			}
		} else if int(defaultID) < len(table) {
			table[defaultID] = true
		}
	}
	return table
}

// fluidReplaceable 报告方块状态是否可被指定流体的扩散替换
// （近似原版 canHoldAnyFluid/canHoldSpecificFluid；waterlogging 不支持）。
func (s *Server) fluidReplaceable(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	if int(state) < len(fluidStateKind) && fluidStateKind[state] != fluidStateKindNone {
		return true
	}
	if int(state) < len(fluidReplaceableStateTable) {
		return fluidReplaceableStateTable[state]
	}
	if isWaterState(state) || isLavaState(state) {
		return true
	}
	name, ok := s.blockNameOf(state)
	if !ok {
		return false
	}
	return fluidReplaceableNames[name]
}

// fluidCanBeReplacedWith 报告目标流体状态能否被新流体按 dir 方向替换：
// 同种流体互相合并（升级/降级），不同流体不直接替换（转换由
// fluidShouldSpread 的岩浆判定完成），空气/小方块可替换。
func (s *Server) fluidCanBeReplacedWith(targetState uint16, incoming string, dir string) bool {
	if targetInfo, ok := fluidInfoOf(targetState); ok {
		return targetInfo.name == incoming
	}
	return s.fluidReplaceable(targetState)
}

// 流体计划刻：位置的挂起 tick（受 fluidMu 保护）。

// scheduleWorldgenLavaTicks 为世界生成的岩浆源补计划刻：生成器写入的
// source 不经过 SetBlock 的 updateFluidsAround/scheduleFluidTick 路径。
// 只有向下或水平相邻存在空气/水的源才需要 tick；完全被岩浆/固体包围的
// 湖内部源跳过，避免大岩浆湖满载计划刻。
var worldgenLavaExposeDirs = [5][3]int{{0, -1, 0}, {1, 0, 0}, {-1, 0, 0}, {0, 0, 1}, {0, 0, -1}}

func (s *Server) scheduleWorldgenLavaTicks(w *world.World, dim world.Dimension, pos world.ChunkPos) {
	if w == nil {
		return
	}
	for _, block := range w.ChunkBlockStatePositions(pos.X, pos.Z, func(state uint16) bool {
		return state == world.LavaBlock
	}) {
		x, y, z := block[0], block[1], block[2]
		exposed := false
		for _, dir := range worldgenLavaExposeDirs {
			if _, ok := world.SectionIndex(y + dir[1]); !ok {
				continue
			}
			next := w.BlockAtNoLoad(x+dir[0], y+dir[1], z+dir[2])
			if next == world.AirBlock || next == world.WaterBlock {
				exposed = true
				break
			}
		}
		if exposed {
			s.scheduleFluidTick(dim, [3]int{x, y, z}, 0)
		}
	}
}

// scheduledFluidKindAt 返回位置当前流体类型名（water/lava），作为流体计划刻
// 类型键（对应原版 ScheduledTick<Fluid> 的 type）。
func (s *Server) scheduledFluidKindAt(dim world.Dimension, pos [3]int) string {
	w := s.worldFor(dim)
	if w == nil {
		return ""
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return ""
	}
	if info, ok := fluidInfoOf(w.BlockAtNoLoad(pos[0], pos[1], pos[2])); ok {
		return info.name
	}
	return ""
}

// scheduleFluidTick 安排位置的流体计划刻；同位置同类型已有计划刻时取更早
// 延迟（原版 LevelTicks.schedule 语义），不同类型可共存。
func (s *Server) scheduleFluidTick(dim world.Dimension, pos [3]int, ticks int) {
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if ticks < 1 {
		ticks = 1
	}
	const maxFluidTickDelay = 20 * 60 * 60 // 1 hour cap to prevent due overflow
	if ticks > maxFluidTickDelay {
		ticks = maxFluidTickDelay
	}
	key := scheduledTickKey{
		containerKey: containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]},
		kind:         s.scheduledFluidKindAt(dim, pos),
	}
	s.fluidMu.Lock()
	if s.fluidTicks == nil {
		s.fluidTicks = make(map[scheduledTickKey]int)
	}
	if s.fluidBuckets == nil {
		s.fluidBuckets = make(map[int][]scheduledTickKey)
	}
	if s.fluidOrder == nil {
		s.fluidOrder = make(map[scheduledTickKey]int64)
	}
	const maxScheduledFluidTicks = 262144
	due := s.fluidTickNow + ticks
	if due <= s.fluidTickNow {
		s.fluidMu.Unlock()
		return
	}
	if existing, ok := s.fluidTicks[key]; !ok || due < existing {
		if !ok && len(s.fluidTicks) >= maxScheduledFluidTicks {
			s.fluidMu.Unlock()
			return
		}
		s.fluidTicks[key] = due
		s.fluidBuckets[due] = append(s.fluidBuckets[due], key)
		if _, exists := s.fluidOrder[key]; !exists {
			s.fluidSeq++
			s.fluidOrder[key] = s.fluidSeq
		}
	}
	s.fluidMu.Unlock()
}

// tickFluids 推进流体计划刻（由主 tick 每帧调用）。
func (s *Server) tickFluids() {
	s.fluidMu.Lock()
	if len(s.fluidTicks) == 0 {
		s.fluidMu.Unlock()
		return
	}
	s.fluidTickNow++
	now := s.fluidTickNow
	bucket := s.fluidBuckets[now]
	delete(s.fluidBuckets, now)
	if len(bucket) == 0 {
		s.fluidMu.Unlock()
		return
	}
	firesPtr := scheduledFluidPool.Get().(*[]scheduledFluid)
	fires := (*firesPtr)[:0]
	defer func() {
		if cap(fires) <= 4096 {
			*firesPtr = fires[:0]
			scheduledFluidPool.Put(firesPtr)
		}
	}()
	for _, key := range bucket {
		due, ok := s.fluidTicks[key]
		if !ok || due != now {
			continue
		}
		fires = append(fires, scheduledFluid{key: key, order: s.fluidOrder[key]})
		delete(s.fluidTicks, key)
		delete(s.fluidOrder, key)
	}
	if len(fires) == 0 {
		s.fluidMu.Unlock()
		return
	}
	// 原版 LevelTicks 同 tick 按 subTickOrder 结算；必须显式排序，
	// 否则相同输入可能产生不同的流体传播结果。
	slices.SortStableFunc(fires, compareScheduledFluid)
	if len(fires) > maxScheduledTicksPerTick {
		// 与方块计划刻相同：超出单 tick 预算的到期流体刻保留到下一 tick，
		// 保持原调度顺序。
		nextDue := now + 1
		for _, fire := range fires[maxScheduledTicksPerTick:] {
			s.fluidTicks[fire.key] = nextDue
			s.fluidOrder[fire.key] = fire.order
			s.fluidBuckets[nextDue] = append(s.fluidBuckets[nextDue], fire.key)
		}
		fires = fires[:maxScheduledTicksPerTick]
	}
	s.fluidMu.Unlock()
	for _, fire := range fires {
		s.fireFluidTick(fire.key)
	}
}

// fireFluidTick 触发到期流体计划刻。
//
// 含水方块不是可流动的 LiquidBlock：它持有的水源 FluidState 只作为
// 相邻流体的源参与 getNewLiquid/getFlow/推动计算（fluidInfoForFlow），
// 自身不执行 tick。原版 SimpleWaterloggedBlock.placeLiquid 虽然会调度
// 流入水的计划刻，但 ServerLevel.tickFluid 用位置上的 FluidState 类型
// 比较（水源 vs 流动水）后会把该 tick 丢弃；这里同样直接返回，保持
// 含水方块不变、不扩散。
func (s *Server) fireFluidTick(key scheduledTickKey) {
	w := s.worldFor(key.dim)
	if w == nil {
		return
	}
	pos := [3]int{key.x, key.y, key.z}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	info, ok := fluidInfoOf(state)
	if !ok {
		return
	}
	if key.kind != "" && info.name != key.kind {
		return
	}
	s.tickFluid(w, key.dim, pos, state)
}

// updateFluidsAround 在方块变更后通知 1 环邻域内的流体（原版 neighbor 更新：
// LiquidBlock.neighborChanged 的 shouldSpreadLiquid 判定 + updateShape 的
// 源方块重调度），可能的变化由随后的计划刻处理。
var (
	soulSoilStateID, soulSoilStateOK = registry.BlockStateIDs["minecraft:soul_soil"]
	blueIceStateID, blueIceStateOK   = registry.BlockStateIDs["minecraft:blue_ice"]
)

func (s *Server) updateFluidsAround(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	candidates := [7][3]int{
		{x, y, z},
		{x + 1, y, z}, {x - 1, y, z}, {x, y + 1, z}, {x, y - 1, z}, {x, y, z + 1}, {x, y, z - 1},
	}
	var neighborStates [6]uint16
	for i, candidate := range candidates {
		if _, ok := world.SectionIndex(candidate[1]); !ok {
			continue
		}
		state := w.BlockAtNoLoad(candidate[0], candidate[1], candidate[2])
		if i > 0 {
			neighborStates[i-1] = state
		}
		info, ok := fluidInfoOf(state)
		if !ok {
			continue
		}
		if !s.fluidShouldSpread(w, dim, candidate, state, info) {
			continue
		}
		s.scheduleFluidTick(dim, candidate, fluidTickDelay(info.name, dim))
	}
	// 水被移除/更新后，六个邻接的珊瑚需要重新检查是否脱水（原版
	// CoralBlock.updateShape 的邻居通知路径）。
	for i, neighbor := range candidates[1:] {
		if _, ok := world.SectionIndex(neighbor[1]); !ok {
			continue
		}
		s.scheduleCoralDeathIfNeeded(dim, w, neighbor[0], neighbor[1], neighbor[2], neighborStates[i])
	}
}

// fluidShouldSpread 对应原版 LiquidBlock.shouldSpreadLiquid：岩浆遇到上方或
// 水平的流体水时凝固为黑曜石（源）/圆石（流动），灵魂土旁的蓝冰转为玄武岩；
// 返回 false 表示本次已转换、不再安排扩散。水恒返回 true（正常调度扩散）。
var r2205FluidConvertStates = sync.OnceValue(func() struct {
	cobble, obsidian, basalt       uint16
	cobbleOK, obsidianOK, basaltOK bool
} {
	var out struct {
		cobble, obsidian, basalt       uint16
		cobbleOK, obsidianOK, basaltOK bool
	}
	out.cobble, out.cobbleOK = registry.BlockStateIDs["minecraft:cobblestone"]
	out.obsidian, out.obsidianOK = registry.BlockStateIDs["minecraft:obsidian"]
	out.basalt, out.basaltOK = registry.BlockStateIDs["minecraft:basalt"]
	return out
})

func (s *Server) r2205SetFluidState(w *world.World, dim world.Dimension, pos [3]int, state uint16, ok bool, fallbackName string) bool {
	if !ok {
		return s.setFluidBlock(w, dim, pos, fallbackName)
	}
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], state) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(state))
	return true
}

func (s *Server) fluidShouldSpread(w *world.World, dim world.Dimension, pos [3]int, state uint16, info fluidInfo) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	if info.name != lavaBlockName {
		return true
	}
	// 原版检查方向：pos.relative(opposite(dir))，dir ∈ {DOWN, N, S, E, W}
	// → 实际检查上方与四个水平邻居的流体状态是否为水。
	candidates := [5][3]int{
		{pos[0], pos[1] + 1, pos[2]},
		{pos[0], pos[1], pos[2] - 1},
		{pos[0], pos[1], pos[2] + 1},
		{pos[0] - 1, pos[1], pos[2]},
		{pos[0] + 1, pos[1], pos[2]},
	}
	soulSoilChecked := false
	soulSoilBelow := false
	converts := r2205FluidConvertStates()
	for _, candidate := range candidates {
		if _, ok := world.SectionIndex(candidate[1]); !ok {
			continue
		}
		candidateState := w.BlockAtNoLoad(candidate[0], candidate[1], candidate[2])
		if candidateInfo, ok := fluidInfoForFlow(candidateState); ok && candidateInfo.name == waterBlockName {
			var setOK bool
			if info.source {
				setOK = s.r2205SetFluidState(w, dim, pos, converts.obsidian, converts.obsidianOK, "minecraft:obsidian")
			} else {
				setOK = s.r2205SetFluidState(w, dim, pos, converts.cobble, converts.cobbleOK, "minecraft:cobblestone")
			}
			if !setOK {
				return true // 无法写回（区块未加载）：保留原状态
			}
			s.broadcastWorldEvent(dim, pos, 1501, 0)
			return false
		}
		isBlueIce := false
		if blueIceStateOK {
			isBlueIce = candidateState == blueIceStateID
		} else if name, ok := s.blockNameOf(candidateState); ok && name == "minecraft:blue_ice" {
			isBlueIce = true
		}
		if isBlueIce {
			if !soulSoilChecked {
				soulSoilChecked = true
				if _, ok := world.SectionIndex(pos[1] - 1); ok {
					belowState := w.BlockAtNoLoad(pos[0], pos[1]-1, pos[2])
					if soulSoilStateOK {
						soulSoilBelow = belowState == soulSoilStateID
					} else if name, ok := s.blockNameOf(belowState); ok && name == "minecraft:soul_soil" {
						soulSoilBelow = true
					}
				}
			}
			if soulSoilBelow {
				if !s.r2205SetFluidState(w, dim, pos, converts.basalt, converts.basaltOK, "minecraft:basalt") {
					return true
				}
				s.broadcastWorldEvent(dim, pos, 1501, 0)
				return false
			}
		}
	}
	return true
}

// setFluidBlock 把位置的流体替换为普通方块（转换用）；成功返回 true。
func (s *Server) setFluidBlock(w *world.World, dim world.Dimension, pos [3]int, name string) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		return false
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], state) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(state))
	return true
}

// tickFluid 推进单个流体方块（原版 FlowingFluid.tick + LiquidBlock.tick）。
func (s *Server) tickFluid(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if w == nil {
		return
	}
	info, ok := fluidInfoOf(state)
	if !ok {
		return
	}
	// 水在下界蒸发（近似原版：流体 tick 时移除 + 咝咝声）。
	if info.name == waterBlockName && ultraWarm(dim) {
		if w.SetBlockLoaded(pos[0], pos[1], pos[2], world.AirBlock) {
			s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
			s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
		}
		return
	}
	if !info.source {
		newState, ok := s.fluidNewLiquid(w, dim, pos, info.name)
		if !ok || newState == 0 {
			// 无法流动：消失（原版 newLiquid 为空 → 置空气）。
			if w.SetBlockLoaded(pos[0], pos[1], pos[2], world.AirBlock) {
				s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
				s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
			}
			return
		}
		if newState != state {
			if !w.SetBlockLoaded(pos[0], pos[1], pos[2], newState) {
				return
			}
			s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(newState))
			s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
			oldInfo := info
			state = newState
			if updated, ok := fluidInfoOf(state); ok {
				info = updated
			}
			// 原版 b(axf,pos,state,fluidState) 在更新状态后仍会继续 spread；
			// 岩浆还会用 getSpreadDelay 计算重调度延迟（高度回升时 1/4 概率 ×4）。
			s.scheduleFluidTick(dim, pos, fluidSpreadDelay(s, dim, oldInfo, info))
		}
	}
	s.fluidSpread(w, dim, pos, state, info)
}

// fluidNewLiquid 对应原版 FlowingFluid.getNewLiquid：以指定流体类型计算
// 位置应处于的流体状态（源/流动/下落/消失）。返回 (0, true) 表示应为空（消失）。
//
// 横向邻居与上方同流体都要求 canPassThroughWall：含水方块按其实体方块
// 碰撞形状遮挡共享面时（例如下方水上方是底半砖）不参与水位/下落判定。
func (s *Server) fluidNewLiquid(w *world.World, dim world.Dimension, pos [3]int, name string) (uint16, bool) {
	sourceCount := 0
	maxAmount := 0
	for i, direction := range horizontalDirections {
		target := [3]int{pos[0] + direction.dx, pos[1], pos[2] + direction.dz}
		if _, ok := world.SectionIndex(target[1]); !ok {
			continue
		}
		targetState := s.blockIfLoaded(w, target)
		if s.faceSturdy(targetState, horizontalOppDirs[i]) {
			continue
		}
		targetInfo, ok := fluidInfoForFlow(targetState)
		if !ok || targetInfo.name != name {
			continue
		}
		if targetInfo.source {
			sourceCount++
		}
		if targetInfo.amount > maxAmount {
			maxAmount = targetInfo.amount
		}
	}
	// 无限水：相邻两个源 + 下方固体（或同流体源）→ 变为源。
	if sourceCount >= 2 && name == waterBlockName {
		below := [3]int{pos[0], pos[1] - 1, pos[2]}
		if _, ok := world.SectionIndex(below[1]); ok {
			belowState := w.BlockAtNoLoad(below[0], below[1], below[2])
			belowInfo, belowIsFluid := fluidInfoForFlow(belowState)
			if registry.BlockStateBlocksMotion(belowState) || (belowIsFluid && belowInfo.name == name && belowInfo.source) {
				if source, ok := fluidSourceState(name); ok {
					return source, true
				}
			}
		}
	}
	// 上方同流体（且共享面可穿过）：变为下落（level 8；原版 getNewLiquid 的
	// pos.relative(UP)）。含水方块按其实体方块形状参与共享面遮挡。
	above := [3]int{pos[0], pos[1] + 1, pos[2]}
	if _, ok := world.SectionIndex(above[1]); ok {
		aboveState := w.BlockAtNoLoad(above[0], above[1], above[2])
		if !s.faceSturdy(aboveState, "down") {
			if aboveInfo, ok := fluidInfoForFlow(aboveState); ok && aboveInfo.name == name {
				if falling, ok := fluidFallingState(name); ok {
					return falling, true
				}
			}
		}
	}
	newAmount := maxAmount - fluidDropOff(name, dim)
	if newAmount <= 0 {
		return 0, true
	}
	return fluidFlowingState(name, newAmount)
}

// fluidNameOfState 返回状态的流体名（调用方保证是流体）。
func fluidNameOfState(state uint16) string {
	info, _ := fluidInfoOf(state)
	return info.name
}

// horizontalDirections 是四个水平方向（固定顺序保证模拟确定性）。
var horizontalDirections = [4]struct {
	dx, dz int
	dir    string
}{
	{0, -1, "north"},
	{0, 1, "south"},
	{-1, 0, "west"},
	{1, 0, "east"},
}

var horizontalOppDirs = [4]string{"south", "north", "east", "west"}

// fluidSpread 对应原版 FlowingFluid.spread：优先向下方扩散；否则在
// “源方块或下方不是水孔”时向侧面扩散。
func (s *Server) fluidSpread(w *world.World, dim world.Dimension, pos [3]int, state uint16, info fluidInfo) {
	if state == 0 {
		return
	}
	below := [3]int{pos[0], pos[1] - 1, pos[2]}
	belowState := uint16(0)
	belowOK := false
	if _, ok := world.SectionIndex(below[1]); ok {
		belowState = w.BlockAtNoLoad(below[0], below[1], below[2])
		belowOK = true
	}
	belowInfo, belowIsFluid := fluidInfoOf(belowState)
	if belowOK && s.fluidCanSpreadTo(w, dim, pos, state, info, "down", below, belowState, belowInfo, belowIsFluid) {
		newLiquid, ok := s.fluidNewLiquid(w, dim, below, info.name)
		if ok && newLiquid != 0 && (!belowIsFluid || belowInfo.name == fluidNameOfState(newLiquid)) && (belowIsFluid || s.fluidReplaceable(belowState)) {
			s.fluidSpreadTo(w, dim, below, belowState, newLiquid)
			if s.fluidSourceNeighborCount(w, pos, info.name) >= 3 {
				s.fluidSpreadToSides(w, dim, pos, state, info)
			}
			return
		}
	}
	if info.source || !s.r2205FluidIsWaterHole(w, pos, info.name, below, belowState, belowOK) {
		s.fluidSpreadToSides(w, dim, pos, state, info)
	}
}

// fluidCanSpreadTo 对应原版 canMaybePassThrough：目标不是同流体源、可持有
// 流体，并且沿 dir 的共享面没有被目标方块的碰撞形状遮挡。
func (s *Server) fluidCanSpreadTo(w *world.World, dim world.Dimension, pos [3]int, state uint16, info fluidInfo, dir string, target [3]int, targetState uint16, targetInfo fluidInfo, targetIsFluid bool) bool {
	if targetIsFluid && targetInfo.name == info.name && targetInfo.source {
		return false
	}
	if !s.fluidReplaceable(targetState) {
		return false
	}
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(target[1]); !ok {
		return false
	}
	return !s.faceSturdy(targetState, oppositeDir(dir))
}

func (s *Server) r2205FluidIsWaterHole(w *world.World, pos [3]int, fluidName string, below [3]int, belowState uint16, belowOK bool) bool {
	if !belowOK || w == nil {
		return false
	}
	if s.faceSturdy(belowState, "up") {
		return false
	}
	if belowInfo, ok := fluidInfoForFlow(belowState); ok && belowInfo.name == fluidName {
		return true
	}
	return s.fluidReplaceable(belowState)
}

// fluidIsWaterHole 对应原版 isWaterHole：共享面可穿过，且下方可被本流体
// 填充（已有同流体或可替换）时为“水孔”，此时本方块不向侧面扩散
// （水柱下落不散开）。含水方块按其实体方块形状参与面遮挡。
func (s *Server) fluidIsWaterHole(w *world.World, dim world.Dimension, pos [3]int, state uint16, below [3]int, belowState uint16, belowOK bool) bool {
	return s.r2205FluidIsWaterHole(w, pos, fluidNameOfState(state), below, belowState, belowOK)
}

// fluidSpreadToSides 对应原版 spreadToSides：按 getSpread 选出的方向写入
// 新流体状态。
func (s *Server) fluidSpreadToSides(w *world.World, dim world.Dimension, pos [3]int, state uint16, info fluidInfo) {
	newAmount := info.amount - fluidDropOff(info.name, dim)
	if info.falling {
		newAmount = 7
	}
	if newAmount <= 0 {
		return
	}
	var spreadBuf [4]fluidSpreadEntry
	spread := s.fluidGetSpreadInto(w, dim, pos, state, info, spreadBuf[:0])
	for _, entry := range spread {
		target := [3]int{pos[0] + entry.dx, pos[1], pos[2] + entry.dz}
		targetState := s.blockIfLoaded(w, target)
		s.fluidSpreadTo(w, dim, target, targetState, entry.newState)
	}
}

// fluidSpreadEntry 是一次侧向扩散的目标（方向与目标流体状态）。
type fluidSpreadEntry struct {
	dx, dz   int
	newState uint16
}

// fluidGetSpread 对应原版 getSpread：在 slope 搜索距离内，只保留能到达
// 下落点的最短路径方向（距离计算见 fluidSlopeDistance）；结果按固定顺序。
func (s *Server) fluidGetSpread(w *world.World, dim world.Dimension, pos [3]int, state uint16, info fluidInfo) []fluidSpreadEntry {
	return s.fluidGetSpreadInto(w, dim, pos, state, info, make([]fluidSpreadEntry, 0, 4))
}

func (s *Server) fluidGetSpreadInto(w *world.World, dim world.Dimension, pos [3]int, state uint16, info fluidInfo, result []fluidSpreadEntry) []fluidSpreadEntry {
	minDistance := 1000
	result = result[:0]
	var ctx *fluidSpreadContext
	for dirIdx, direction := range horizontalDirections {
		target := [3]int{pos[0] + direction.dx, pos[1], pos[2] + direction.dz}
		if _, ok := world.SectionIndex(target[1]); !ok {
			continue
		}
		targetState := s.blockIfLoaded(w, target)
		targetInfo, targetIsFluid := fluidInfoOf(targetState)
		if targetIsFluid && targetInfo.name == info.name && targetInfo.source {
			continue
		}
		if !s.fluidReplaceable(targetState) || s.faceSturdy(targetState, horizontalOppDirs[dirIdx]) {
			continue
		}
		newLiquid, ok := s.fluidNewLiquid(w, dim, target, info.name)
		if !ok || newLiquid == 0 {
			continue
		}
		if ctx == nil {
			ctx = acquireFluidSpreadContext(s, w)
			ctx.r2010SetOrigin(pos)
			defer releaseFluidSpreadContext(ctx)
		}
		distance := 0
		if !ctx.isHole(target) {
			limit := fluidSlopeDistance(info.name, dim)
			distance = s.r2010FluidSlopeDistanceTo(w, target, 1, dirIdx^1, limit, info.name, ctx)
		}
		if distance < minDistance {
			result = result[:0]
		}
		if distance <= minDistance {
			canReplace := false
			if targetIsFluid {
				canReplace = targetInfo.name == info.name
			} else {
				canReplace = s.fluidReplaceable(targetState)
			}
			if canReplace {
				result = append(result, fluidSpreadEntry{dx: direction.dx, dz: direction.dz, newState: newLiquid})
			}
			minDistance = distance
		}
	}
	// 原版 Map 迭代按枚举序；这里按固定方向序重排结果的等价实现：
	// result 已按 horizontalDirections 顺序追加，无需再排。
	return result
}

// fluidSlopeDistanceTo 对应原版 getSlopeDistance：从 (pos) 出发（限制
// slopeFindDistance 步），返回沿该方向到达最近下落点的距离；找不到返回 1000。
func (s *Server) fluidSlopeDistanceTo(w *world.World, dim world.Dimension, pos [3]int, distance int, fromDir string, state uint16, name string, ctx *fluidSpreadContext) int {
	fromDirIdx := -1
	for i, d := range horizontalDirections {
		if d.dir == fromDir {
			fromDirIdx = i
			break
		}
	}
	return s.r2010FluidSlopeDistanceTo(w, pos, distance, fromDirIdx, fluidSlopeDistance(name, dim), name, ctx)
}

func (s *Server) r2010FluidSlopeDistanceTo(w *world.World, pos [3]int, distance int, fromDirIdx int, limit int, name string, ctx *fluidSpreadContext) int {
	min := 1000
	for i, direction := range horizontalDirections {
		if i == fromDirIdx {
			continue
		}
		target := [3]int{pos[0] + direction.dx, pos[1], pos[2] + direction.dz}
		if _, ok := world.SectionIndex(target[1]); !ok {
			continue
		}
		targetState := ctx.blockState(target)
		targetInfo, targetIsFluid := fluidInfoOf(targetState)
		// 原版 canPassThrough：目标不是同种源流体，可持有流体，且共享面
		// 可穿过。已存在的同种流体会被水位重算覆盖，但不能是源方块
		// （源不会作为找坡路径被穿过）。
		passable := false
		if targetIsFluid {
			passable = targetInfo.name == name && !targetInfo.source
		} else {
			passable = s.fluidReplaceable(targetState)
		}
		if !passable || s.faceSturdy(targetState, horizontalOppDirs[i]) {
			continue
		}
		if ctx.isHole(target) {
			return distance
		}
		if distance < limit {
			sub := s.r2010FluidSlopeDistanceTo(w, target, distance+1, i^1, limit, name, ctx)
			if sub < min {
				min = sub
			}
		}
	}
	return min
}

// fluidSourceNeighborCount 对应原版 sourceNeighborCount：水平相邻的同流体
// 源方块数量。
func (s *Server) fluidSourceNeighborCount(w *world.World, pos [3]int, name string) int {
	count := 0
	for _, direction := range horizontalDirections {
		target := [3]int{pos[0] + direction.dx, pos[1], pos[2] + direction.dz}
		if _, ok := world.SectionIndex(target[1]); !ok {
			continue
		}
		if info, ok := fluidInfoForFlow(s.blockIfLoaded(w, target)); ok && info.name == name && info.source {
			count++
		}
	}
	return count
}

type scheduledFluid struct {
	key   scheduledTickKey
	order int64
}

var scheduledFluidPool = sync.Pool{
	New: func() any {
		s := make([]scheduledFluid, 0, 64)
		return &s
	},
}

func compareScheduledFluid(x, y scheduledFluid) int {
	if x.order != y.order {
		if x.order < y.order {
			return -1
		}
		return 1
	}
	a, b := x.key, y.key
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
	if a.y != b.y {
		if a.y < b.y {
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
	if a.kind < b.kind {
		return -1
	}
	if a.kind > b.kind {
		return 1
	}
	return 0
}

// fluidSpreadContext 缓存一次扩散计算中的方块状态与“水孔”判定
// （对应原版 FlowingFluid.SpreadContext）。
const r2010FluidWinRadius = 5
const r2010FluidWinSize = r2010FluidWinRadius*2 + 1

type fluidSpreadContext struct {
	server          *Server
	w               *world.World
	states          map[[3]int]uint16
	isHoles         map[[3]int]bool
	r2010HasOrigin  bool
	r2010Origin     [3]int
	r2010Gen        uint32
	r2010StateGen   [2][r2010FluidWinSize][r2010FluidWinSize]uint32
	r2010StateCache [2][r2010FluidWinSize][r2010FluidWinSize]uint16
	r2010HoleGen    [r2010FluidWinSize][r2010FluidWinSize]uint32
	r2010HoleCache  [r2010FluidWinSize][r2010FluidWinSize]bool
	r2010MapDirty   bool
}

func (c *fluidSpreadContext) r2010SetOrigin(pos [3]int) {
	c.r2010HasOrigin = true
	c.r2010Origin = pos
	c.r2010Gen++
	if c.r2010Gen == 0 {
		c.r2010StateGen = [2][r2010FluidWinSize][r2010FluidWinSize]uint32{}
		c.r2010HoleGen = [r2010FluidWinSize][r2010FluidWinSize]uint32{}
		c.r2010Gen = 1
	}
}

var fluidSpreadCtxPool = sync.Pool{
	New: func() any {
		return &fluidSpreadContext{
			states:  make(map[[3]int]uint16, 32),
			isHoles: make(map[[3]int]bool, 16),
		}
	},
}

// newFluidSpreadContext 创建扩散上下文（测试兼容入口）。
func newFluidSpreadContext(s *Server, w *world.World) *fluidSpreadContext {
	return &fluidSpreadContext{
		server:  s,
		w:       w,
		states:  make(map[[3]int]uint16, 32),
		isHoles: make(map[[3]int]bool, 16),
	}
}

func acquireFluidSpreadContext(s *Server, w *world.World) *fluidSpreadContext {
	ctx := fluidSpreadCtxPool.Get().(*fluidSpreadContext)
	ctx.server = s
	ctx.w = w
	ctx.r2010HasOrigin = false
	return ctx
}

func releaseFluidSpreadContext(ctx *fluidSpreadContext) {
	if ctx.r2010MapDirty {
		clear(ctx.states)
		clear(ctx.isHoles)
		ctx.r2010MapDirty = false
	}
	ctx.r2010HasOrigin = false
	ctx.server = nil
	ctx.w = nil
	fluidSpreadCtxPool.Put(ctx)
}

// blockState 返回位置状态（带缓存）。
func (c *fluidSpreadContext) blockState(pos [3]int) uint16 {
	if c == nil || c.w == nil {
		return world.AirBlock
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return world.AirBlock
	}
	if c.r2010HasOrigin {
		dy := c.r2010Origin[1] - pos[1] // 0 for same y, 1 for below
		dx := pos[0] - c.r2010Origin[0] + r2010FluidWinRadius
		dz := pos[2] - c.r2010Origin[2] + r2010FluidWinRadius
		if uint(dy) <= 1 && uint(dx) < r2010FluidWinSize && uint(dz) < r2010FluidWinSize {
			if c.r2010StateGen[dy][dx][dz] == c.r2010Gen {
				return c.r2010StateCache[dy][dx][dz]
			}
			state := c.w.BlockAtNoLoad(pos[0], pos[1], pos[2])
			c.r2010StateGen[dy][dx][dz] = c.r2010Gen
			c.r2010StateCache[dy][dx][dz] = state
			return state
		}
	}
	if state, ok := c.states[pos]; ok {
		return state
	}
	state := c.w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	c.states[pos] = state
	c.r2010MapDirty = true
	return state
}

// isHole 报告位置是否是“水孔”（下方可被同种或任意流体填充）。
func (c *fluidSpreadContext) isHole(pos [3]int) bool {
	var inWin bool
	var dx, dz int
	if c.r2010HasOrigin && pos[1] == c.r2010Origin[1] {
		dx = pos[0] - c.r2010Origin[0] + r2010FluidWinRadius
		dz = pos[2] - c.r2010Origin[2] + r2010FluidWinRadius
		if uint(dx) < r2010FluidWinSize && uint(dz) < r2010FluidWinSize {
			inWin = true
			if c.r2010HoleGen[dx][dz] == c.r2010Gen {
				return c.r2010HoleCache[dx][dz]
			}
		}
	}
	if !inWin {
		if hole, ok := c.isHoles[pos]; ok {
			return hole
		}
	}
	below := [3]int{pos[0], pos[1] - 1, pos[2]}
	hole := false
	if _, ok := world.SectionIndex(below[1]); ok {
		belowState := c.blockState(below)
		belowInfo, belowIsFluid := fluidInfoForFlow(belowState)
		if !belowIsFluid {
			hole = c.server.fluidReplaceable(belowState)
		} else {
			state := c.blockState(pos)
			stateInfo, stateIsFluid := fluidInfoForFlow(state)
			hole = stateIsFluid && belowInfo.name == stateInfo.name
		}
	}
	if inWin {
		c.r2010HoleGen[dx][dz] = c.r2010Gen
		c.r2010HoleCache[dx][dz] = hole
	} else {
		c.isHoles[pos] = hole
		c.r2010MapDirty = true
	}
	return hole
}

// fluidSpreadTo 对应原版 spreadTo：把目标位置的方块替换为新流体状态，
// 并调度目标位置的后续扩散与邻居流体更新。目标已是相同状态时直接返回
// （避免无变化的重复调度形成无限 tick 级联）。
// dropFluidReplacedBlock 为被流动流体覆盖的小方块生成掉落物。
// 原版由方块自身的 getDrops 决定；这里优先使用与方块同名的物品，
// 找不到物品的方块（火、红石线等）保持静默，避免生成错误物品。
var r2205FluidReplaceableNameTable = sync.OnceValue(func() []string {
	table := make([]string, len(fluidReplaceableStateTable))
	for name := range fluidReplaceableNames {
		defaultID, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		if r, ok := registry.BlockStateRangeOf(defaultID); ok {
			for id := int(r.Start); id <= int(r.End) && id < len(table); id++ {
				table[id] = name
			}
		} else if int(defaultID) < len(table) {
			table[defaultID] = name
		}
	}
	return table
})

func (s *Server) dropFluidReplacedBlock(dim world.Dimension, pos [3]int, targetState uint16) {
	if targetState == world.AirBlock || isWaterState(targetState) || isLavaState(targetState) {
		return
	}
	if int(targetState) < len(fluidReplaceableStateTable) && !fluidReplaceableStateTable[targetState] {
		return
	}
	var name string
	names := r2205FluidReplaceableNameTable()
	if int(targetState) < len(names) {
		name = names[targetState]
	} else {
		var ok bool
		name, ok = s.blockNameOf(targetState)
		if !ok || !fluidReplaceableNames[name] {
			return
		}
	}
	if name == "" {
		return
	}
	stack, err := item.FromName(name, 1)
	if err != nil {
		return
	}
	s.spawnItem(dim, stack, float64(pos[0])+0.5, float64(pos[1])+0.5, float64(pos[2])+0.5, 0, 0, 0, itemPickupDelayMining)
}

func (s *Server) fluidSpreadTo(w *world.World, dim world.Dimension, pos [3]int, targetState uint16, newState uint16) {
	if w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if targetState == newState {
		return
	}
	newInfo, ok := fluidInfoOf(newState)
	if !ok {
		return
	}
	if !s.fluidCanBeReplacedWith(targetState, newInfo.name, "down") &&
		targetState != world.AirBlock {
		// 仅当可替换时写入（callers 已判定；双保险）。
		if info, ok := fluidInfoOf(targetState); !ok || info.name != newInfo.name {
			if !s.fluidReplaceable(targetState) {
				return
			}
		}
	}
	// Tick 线程的流体扩散只能写入已加载区块；BlockAtNoLoad 会把未加载
	// 区块当空气，若用 SetBlock 会把流体扩散变成同步区块生成（PR #78 实测
	// 世界生成岩浆源跨区块扩散时引发数秒 tick 卡顿）。
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], newState) {
		return
	}
	// 原版流动流体会摧毁可替换的小方块并产生掉落物；仅在写入成功且
	// doTileDrops 开启时生成对应方块物品。
	if s.rules.doTileDrops.Load() {
		s.dropFluidReplacedBlock(dim, pos, targetState)
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(newState))
	s.updateFluidsAround(dim, pos[0], pos[1], pos[2])
	s.scheduleFluidTick(dim, pos, fluidTickDelay(newInfo.name, dim))
}
