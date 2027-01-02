//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"slices"
	"strconv"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 红石系统核心：电源、红石线网络、用电器刷新与计划刻调度。
//
// 实现与 1.21.11 原版对齐（对照官方 mappings 与反编译的组件类）：
//
//   - 电源：拉杆/按钮（powered）、红石块、红石火把（lit）；
//   - 红石线：外部电源取“相邻方块发射值”最大值（方向语义见
//     redstone_signals.go），线间传播按原版 getIncomingWireSignal 的
//     水平相邻/上下越块规则，多轮松弛至收敛；连接方向属性按原版
//     getConnectionState 计算（含直线贯通规则与“向机构方块供电需指向”），
//     供电与客户端渲染同源；
//   - 用电器：红石灯按 hasNeighborSignal 判定（含导体强充能）；
//   - 组件（中继器/比较器/火把/侦测器/按钮/活塞）通过统一的计划刻表驱动，
//     “同一位置已有计划刻时忽略新的调度”（与原版一致）；
//   - 拉杆/按钮/中继器/比较器右键交互、按钮到时自动弹起；
//   - 变更传播按原版：拉杆/按钮额外通知附着方块的邻居，中继器/比较器/
//     侦测器额外通知输出侧方块及其邻居。
//
// 同 tick 计划刻按调度序号稳定结算；完整原版优先级/跨类型排序仍需逐项对拍
// （见 docs/TODO.md）。

const (
	buttonStoneTicks = 20
	buttonWoodTicks  = 30
	// lampOffDelayTicks 是红石灯从亮到灭的延迟（原版 4 tick）。
	lampOffDelayTicks = 4

	// 计划刻优先级取原版 TickPriority 的数值（越小越先结算）。火把用
	// EXTREMELY_HIGH；中继器/比较器按 DiodeBlock.checkTickOnNeighbor 在
	// EXTREMELY_HIGH / VERY_HIGH / HIGH 三档中选择（见 diodeTickPriority）；
	// 其余方块为 NORMAL。
	redstonePriorityExtremelyHigh = -3
	redstonePriorityVeryHigh      = -2
	redstonePriorityHigh          = -1
	redstonePriorityNormal        = 0

	// maxScheduledTicksPerTick 是原版 ServerLevel.tick 传给 LevelTicks.tick
	// 的单 tick 预算（65536）：每 tick 每类（方块/流体）最多结算这么多个
	// 计划刻，未结算的到期计划刻保留到下一 tick，且仍保持原优先级/顺序。
	maxScheduledTicksPerTick = 65536

	wireName              = "minecraft:redstone_wire"
	leverName             = "minecraft:lever"
	lampName              = "minecraft:redstone_lamp"
	stoneButtonName       = "minecraft:stone_button"
	oakButtonName         = "minecraft:oak_button"
	redstoneTorchName     = "minecraft:redstone_torch"
	redstoneWallTorchName = "minecraft:redstone_wall_torch"
	redstoneBlockName     = "minecraft:redstone_block"
	repeaterName          = "minecraft:repeater"
	comparatorName        = "minecraft:comparator"
	observerName          = "minecraft:observer"
	detectorRailName      = "minecraft:detector_rail"
	bellBlockName         = "minecraft:bell"
)

var (
	wireStateRange              = computeBlockStateRange(wireName)
	lampStateRange              = computeBlockStateRange(lampName)
	redstoneTorchStateRange     = computeBlockStateRange(redstoneTorchName)
	redstoneWallTorchStateRange = computeBlockStateRange(redstoneWallTorchName)
	wirePowerTable              = func() []uint8 {
		if !wireStateRange.valid {
			return nil
		}
		table := make([]uint8, int(wireStateRange.max-wireStateRange.min)+1)
		for st := wireStateRange.min; ; st++ {
			_, props, ok := registry.StateProps(st)
			if ok {
				if power, err := strconv.Atoi(props["power"]); err == nil && power >= 0 && power <= 15 {
					table[int(st-wireStateRange.min)] = uint8(power)
				}
			}
			if st == wireStateRange.max {
				break
			}
		}
		return table
	}()
)

// isWireState 报告方块状态是否为红石线。
func isWireState(state uint16) bool {
	if wireStateRange.valid {
		return wireStateRange.contains(state)
	}
	return registry.IsPropertyBlockState(wireName, state)
}

// isLampState 报告方块状态是否为红石灯。
func isLampState(state uint16) bool {
	if lampStateRange.valid {
		return lampStateRange.contains(state)
	}
	return registry.IsPropertyBlockState(lampName, state)
}

// isTorchState 报告方块状态是否为（立式或墙式）红石火把。
func isTorchState(state uint16) bool {
	if redstoneTorchStateRange.valid && redstoneWallTorchStateRange.valid {
		return redstoneTorchStateRange.contains(state) || redstoneWallTorchStateRange.contains(state)
	}
	return registry.IsPropertyBlockState(redstoneTorchName, state) ||
		registry.IsPropertyBlockState(redstoneWallTorchName, state)
}

// wirePowerOf 返回红石线状态当前的 power 属性值（非红石线返回 0）。
func wirePowerOf(state uint16) int {
	if wireStateRange.valid && wirePowerTable != nil {
		if !wireStateRange.contains(state) {
			return 0
		}
		return int(wirePowerTable[int(state-wireStateRange.min)])
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != wireName {
		return 0
	}
	power, err := strconv.Atoi(props["power"])
	if err != nil {
		return 0
	}
	return power
}

// handleRedstoneUse 处理右键拉杆/按钮/中继器/比较器。
// 返回是否已处理该交互（true 时调用方不应再执行其他交互）。
func (s *Server) handleRedstoneUseBy(player *session, w *world.World, x, y, z int, state uint16) bool {
	if s.spawnProtected(player, x, z) {
		return false
	}
	return s.handleRedstoneUse(w, x, y, z, state)
}

func (s *Server) handleRedstoneUse(w *world.World, x, y, z int, state uint16) bool {
	name, props, ok := registry.StateProps(state)
	if !ok {
		return false
	}
	pos := [3]int{x, y, z}
	switch {
	case name == leverName:
		if next, ok := r1408LeverPowered(state); ok {
			s.r1408SetRedstoneState(w, x, y, z, next)
			return true
		}
		next := cloneProps(props)
		if next["powered"] == "true" {
			next["powered"] = "false"
		} else {
			next["powered"] = "true"
		}
		s.setRedstoneBlock(w, x, y, z, leverName, next)
		return true
	case name == repeaterName:
		// 原版 RepeaterBlock.use 在 locked=true 时直接返回，锁定期间不能
		// 通过右键改变延迟。
		if props["locked"] == "true" {
			return true
		}
		if next, ok := r1408RepeaterNextDelay(state); ok {
			s.r1408SetRedstoneState(w, x, y, z, next)
			return true
		}
		// 右键循环调整延迟（1 → 2 → 3 → 4 → 1），与原版一致。
		delay, err := strconv.Atoi(props["delay"])
		if err != nil || delay < 1 || delay > 4 {
			delay = 1
		}
		next := cloneProps(props)
		next["delay"] = strconv.Itoa(delay%4 + 1)
		s.setRedstoneBlock(w, x, y, z, repeaterName, next)
		return true
	case name == comparatorName:
		// 右键切换 compare/subtract 模式并立即刷新输出（原版 refreshOutputState）。
		if next, ok := r1408ComparatorToggleMode(state); ok {
			if s.r1408SetRedstoneState(w, x, y, z, next) {
				s.refreshComparatorOutput(w, pos)
			}
			return true
		}
		next := cloneProps(props)
		if next["mode"] == "subtract" {
			next["mode"] = "compare"
		} else {
			next["mode"] = "subtract"
		}
		if s.setRedstoneBlock(w, x, y, z, comparatorName, next) {
			s.refreshComparatorOutput(w, pos)
		}
		return true
	case isButtonName(name):
		if props["powered"] == "true" {
			return true // 已按下：忽略重复点击
		}
		var placed bool
		if next, ok := r1408ButtonTogglePowered(state); ok {
			placed = s.r1408SetRedstoneState(w, x, y, z, next)
		} else {
			next := cloneProps(props)
			next["powered"] = "true"
			placed = s.setRedstoneBlock(w, x, y, z, name, next)
		}
		if !placed {
			return true
		}
		ticks := buttonWoodTicks
		if name == stoneButtonName || name == "minecraft:polished_blackstone_button" {
			ticks = buttonStoneTicks
		}
		s.scheduleRedstoneTick(w.Dimension(), pos, ticks)
		return true
	}
	return false
}

// cloneProps 复制属性集合（避免修改注册表共享数据）。
func cloneProps(props map[string]string) map[string]string {
	cloned := make(map[string]string, len(props)+1)
	for key, value := range props {
		cloned[key] = value
	}
	return cloned
}

// setRedstoneBlock 设置红石方块的新状态并广播方块更新，随后重算周边红石；
// 成功返回 true。
func (s *Server) setRedstoneBlock(w *world.World, x, y, z int, name string, props map[string]string) bool {
	state, ok := registry.BlockStateWithProps(name, props)
	if !ok {
		return false
	}
	return s.r1408SetRedstoneState(w, x, y, z, state)
}

func (s *Server) r1408SetRedstoneState(w *world.World, x, y, z int, state uint16) bool {
	oldState := w.BlockAtNoLoad(x, y, z)
	if !w.SetBlockLoaded(x, y, z, state) {
		return false
	}
	s.playRedstoneComponentSound(w.Dimension(), [3]int{x, y, z}, oldState, state)
	s.broadcastBlockUpdate(w.Dimension(), x, y, z, int32(state))
	s.updateRedstoneAround(w.Dimension(), x, y, z)
	return true
}

// r1408StateTable 保存单个方块类型在连续状态 ID 区间上的 O(1) 状态转移表。
type r1408StateTable struct {
	base  uint16
	valid bool
	next  []uint16
}

func (t *r1408StateTable) lookup(state uint16) (uint16, bool) {
	if !t.valid || state < t.base {
		return 0, false
	}
	idx := int(state - t.base)
	if idx >= len(t.next) {
		return 0, false
	}
	next := t.next[idx]
	if next == 0 {
		return 0, false
	}
	return next, true
}

func r1408BuildToggleTable(name, prop, valA, valB string) r1408StateTable {
	r := computeBlockStateRange(name)
	if !r.valid {
		return r1408StateTable{}
	}
	next := make([]uint16, int(r.max-r.min)+1)
	for st := r.min; ; st++ {
		stName, props, ok := registry.StateProps(st)
		if ok && stName == name {
			cur := props[prop]
			var want string
			switch cur {
			case valA:
				want = valB
			case valB:
				want = valA
			}
			if want != "" {
				cloned := cloneProps(props)
				cloned[prop] = want
				if target, ok := registry.BlockStateWithProps(name, cloned); ok && target != 0 {
					next[int(st-r.min)] = target
				}
			}
		}
		if st == r.max {
			break
		}
	}
	return r1408StateTable{base: r.min, valid: true, next: next}
}

func r1408BuildRepeaterDelayCycleTable() r1408StateTable {
	r := computeBlockStateRange(repeaterName)
	if !r.valid {
		return r1408StateTable{}
	}
	next := make([]uint16, int(r.max-r.min)+1)
	for st := r.min; ; st++ {
		stName, props, ok := registry.StateProps(st)
		if ok && stName == repeaterName {
			delay, err := strconv.Atoi(props["delay"])
			if err != nil || delay < 1 || delay > 4 {
				delay = 1
			}
			cloned := cloneProps(props)
			cloned["delay"] = strconv.Itoa(delay%4 + 1)
			if target, ok := registry.BlockStateWithProps(repeaterName, cloned); ok && target != 0 {
				next[int(st-r.min)] = target
			}
		}
		if st == r.max {
			break
		}
	}
	return r1408StateTable{base: r.min, valid: true, next: next}
}

var (
	r1408RedstoneTablesOnce sync.Once

	r1408LampLitTab         r1408StateTable
	r1408TorchLitTab        r1408StateTable
	r1408WallTorchLitTab    r1408StateTable
	r1408LeverPoweredTab    r1408StateTable
	r1408RepeaterPoweredTab r1408StateTable
	r1408RepeaterLockedTab  r1408StateTable
	r1408RepeaterDelayTab   r1408StateTable
	r1408ComparatorPowerTab r1408StateTable
	r1408ComparatorModeTab  r1408StateTable
	r1408ObserverPoweredTab r1408StateTable
	r1408DetectorRailPowTab r1408StateTable
	r1408ButtonPoweredByID  map[uint16]uint16
)

func r1408InitRedstoneTables() {
	r1408RedstoneTablesOnce.Do(func() {
		r1408LampLitTab = r1408BuildToggleTable(lampName, "lit", "false", "true")
		r1408TorchLitTab = r1408BuildToggleTable(redstoneTorchName, "lit", "false", "true")
		r1408WallTorchLitTab = r1408BuildToggleTable(redstoneWallTorchName, "lit", "false", "true")
		r1408LeverPoweredTab = r1408BuildToggleTable("minecraft:lever", "powered", "false", "true")
		r1408RepeaterPoweredTab = r1408BuildToggleTable(repeaterName, "powered", "false", "true")
		r1408RepeaterLockedTab = r1408BuildToggleTable(repeaterName, "locked", "false", "true")
		r1408RepeaterDelayTab = r1408BuildRepeaterDelayCycleTable()
		r1408ComparatorPowerTab = r1408BuildToggleTable(comparatorName, "powered", "false", "true")
		r1408ComparatorModeTab = r1408BuildToggleTable(comparatorName, "mode", "compare", "subtract")
		r1408ObserverPoweredTab = r1408BuildToggleTable(observerName, "powered", "false", "true")
		r1408DetectorRailPowTab = r1408BuildToggleTable(detectorRailName, "powered", "false", "true")

		buttonNames := [...]string{
			stoneButtonName,
			oakButtonName,
			"minecraft:spruce_button",
			"minecraft:birch_button",
			"minecraft:jungle_button",
			"minecraft:acacia_button",
			"minecraft:dark_oak_button",
			"minecraft:mangrove_button",
			"minecraft:cherry_button",
			"minecraft:pale_oak_button",
			"minecraft:bamboo_button",
			"minecraft:crimson_button",
			"minecraft:warped_button",
			"minecraft:polished_blackstone_button",
		}
		m := make(map[uint16]uint16, len(buttonNames)*24)
		for _, bn := range buttonNames {
			r := computeBlockStateRange(bn)
			if !r.valid {
				continue
			}
			for st := r.min; ; st++ {
				stName, props, ok := registry.StateProps(st)
				if ok && stName == bn {
					cloned := cloneProps(props)
					if props["powered"] == "true" {
						cloned["powered"] = "false"
					} else {
						cloned["powered"] = "true"
					}
					if target, ok := registry.BlockStateWithProps(bn, cloned); ok && target != 0 {
						m[st] = target
					}
				}
				if st == r.max {
					break
				}
			}
		}
		r1408ButtonPoweredByID = m
	})
}

func r1408LeverPowered(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408LeverPoweredTab.lookup(state)
}

func r1408RepeaterNextDelay(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408RepeaterDelayTab.lookup(state)
}

func r1408RepeaterTogglePowered(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408RepeaterPoweredTab.lookup(state)
}

func r1408RepeaterToggleLocked(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408RepeaterLockedTab.lookup(state)
}

func r1408ComparatorToggleMode(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408ComparatorModeTab.lookup(state)
}

func r1408ComparatorTogglePowered(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408ComparatorPowerTab.lookup(state)
}

func r1408ObserverTogglePowered(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408ObserverPoweredTab.lookup(state)
}

func r1408DetectorRailTogglePowered(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408DetectorRailPowTab.lookup(state)
}

func r1408LampToggleLit(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	return r1408LampLitTab.lookup(state)
}

func r1408TorchToggleLit(name string, state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	if name == redstoneWallTorchName {
		return r1408WallTorchLitTab.lookup(state)
	}
	return r1408TorchLitTab.lookup(state)
}

func r1408ButtonTogglePowered(state uint16) (uint16, bool) {
	r1408InitRedstoneTables()
	next, ok := r1408ButtonPoweredByID[state]
	return next, ok && next != 0
}

// scheduleRedstoneTick 为位置安排一次计划刻；该位置已有计划刻时忽略
// （与原版“同一方块同一类型的计划刻只保留一个”一致）。
func (s *Server) scheduleRedstoneTick(dim world.Dimension, pos [3]int, ticks int) {
	s.scheduleRedstoneTickPriority(dim, pos, ticks, s.redstoneBlockPriority(dim, pos))
}

// redstoneBlockPriority 返回方块计划刻的原版 TickPriority：火把 EXTREMELY_HIGH；
// 中继器/比较器按 DiodeBlock.checkTickOnNeighbor 的三档规则（见
// diodeTickPriority）；其余方块 NORMAL。数值越小越先结算。
const (
	r2205RedstoneKindNone uint8 = iota
	r2205RedstoneKindTorch
	r2205RedstoneKindRepeater
	r2205RedstoneKindComparator
	r2205RedstoneKindObserver
	r2205RedstoneKindPiston
	r2205RedstoneKindTripwire
	r2205RedstoneKindDetectorRail
	r2205RedstoneKindDispenser
	r2205RedstoneKindFire
	r2205RedstoneKindButton
	r2205RedstoneKindCauldron
)

var r2205RedstoneTickKindTable = sync.OnceValue(func() *[65536]uint8 {
	table := new([65536]uint8)
	count := registry.BlockWaterloggedStateCount
	if count > len(table) {
		count = len(table)
	}
	for id := 0; id < count; id++ {
		name, ok := registry.BlockNameByState(uint16(id))
		if !ok {
			continue
		}
		switch {
		case name == redstoneTorchName || name == redstoneWallTorchName:
			table[id] = r2205RedstoneKindTorch
		case name == repeaterName:
			table[id] = r2205RedstoneKindRepeater
		case name == comparatorName:
			table[id] = r2205RedstoneKindComparator
		case name == observerName:
			table[id] = r2205RedstoneKindObserver
		case name == pistonName || name == stickyPistonName:
			table[id] = r2205RedstoneKindPiston
		case name == tripwireName:
			table[id] = r2205RedstoneKindTripwire
		case name == detectorRailName:
			table[id] = r2205RedstoneKindDetectorRail
		case isDispenserBlockName(name):
			table[id] = r2205RedstoneKindDispenser
		case name == fireBlockName || name == soulFireBlockName:
			table[id] = r2205RedstoneKindFire
		case isButtonName(name):
			table[id] = r2205RedstoneKindButton
		case name == "minecraft:cauldron" || name == "minecraft:water_cauldron":
			table[id] = r2205RedstoneKindCauldron
		}
	}
	return table
})

func (s *Server) redstoneBlockPriority(dim world.Dimension, pos [3]int) int {
	w := s.worldFor(dim)
	if w == nil {
		return redstonePriorityNormal
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	kind := r2205RedstoneTickKindTable()[state]
	switch kind {
	case r2205RedstoneKindTorch:
		return redstonePriorityExtremelyHigh
	case r2205RedstoneKindRepeater, r2205RedstoneKindComparator:
		if _, props, ok := registry.StateProps(state); ok {
			return s.diodeTickPriority(w, pos, props)
		}
	}
	return redstonePriorityNormal
}

// scheduledBlockKindAt 返回位置当前方块名，作为计划刻类型键（对应原版
// ScheduledTick<Block> 的 type）。未加载区块返回空串。
func (s *Server) scheduledBlockKindAt(dim world.Dimension, pos [3]int) string {
	w := s.worldFor(dim)
	if w == nil {
		return ""
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return ""
	}
	name, ok := registry.BlockNameByState(w.BlockAtNoLoad(pos[0], pos[1], pos[2]))
	if !ok {
		return ""
	}
	return name
}

const (
	maxPendingRedstoneTicks         = 131072 // 全局挂起红石计划刻上限（2x 单 tick 预算）
	maxPendingRedstoneTicksPerChunk = 4096   // 单区块挂起红石计划刻上限
	maxRedstoneWireNetworkNodes     = 4096
	maxRedstoneUpdateIterations     = 4096 // 单次红石线网络重算 BFS 最大节点数
)

type redstoneChunkKey struct {
	dim world.Dimension
	cx  int
	cz  int
}

func redstoneChunkKeyOf(key scheduledTickKey) redstoneChunkKey {
	return redstoneChunkKey{dim: key.dim, cx: key.x >> 4, cz: key.z >> 4}
}

func (s *Server) ensureRedstoneMapsLocked() {
	if s.redstoneTicks == nil {
		s.redstoneTicks = make(map[scheduledTickKey]int)
	}
	if s.redstoneDue == nil {
		s.redstoneDue = make(map[scheduledTickKey]int64)
	}
	if s.redstoneBuckets == nil {
		s.redstoneBuckets = make(map[int64][]scheduledTickKey)
	}
	if s.redstoneChunkCounts == nil {
		s.redstoneChunkCounts = make(map[redstoneChunkKey]int)
	}
	if s.redstoneOrder == nil {
		s.redstoneOrder = make(map[scheduledTickKey]int64)
	}
	if s.redstonePriority == nil {
		s.redstonePriority = make(map[scheduledTickKey]int)
	}
}

func (s *Server) putRedstoneTickLocked(key scheduledTickKey, ticks, priority int, replace, keepOrder bool) bool {
	s.ensureRedstoneMapsLocked()
	_, exists := s.redstoneTicks[key]
	if exists && !replace {
		return false
	}
	ck := redstoneChunkKeyOf(key)
	if !exists {
		if len(s.redstoneTicks) >= maxPendingRedstoneTicks || s.redstoneChunkCounts[ck] >= maxPendingRedstoneTicksPerChunk {
			return false
		}
		s.redstoneChunkCounts[ck]++
	}
	due := s.redstoneTickCount + int64(ticks)
	oldDue, hasOldDue := s.redstoneDue[key]
	s.redstoneTicks[key] = ticks
	s.redstoneDue[key] = due
	if !exists || !hasOldDue || oldDue != due {
		if hasOldDue && oldDue != due {
			s.removeFromRedstoneBucketLocked(oldDue, key)
		}
		s.redstoneBuckets[due] = append(s.redstoneBuckets[due], key)
	}
	if !exists || !keepOrder {
		s.redstoneSeq++
		s.redstoneOrder[key] = s.redstoneSeq
		s.redstonePriority[key] = priority
	}
	return true
}

func (s *Server) removeFromRedstoneBucketLocked(due int64, key scheduledTickKey) {
	bucket := s.redstoneBuckets[due]
	for i := len(bucket) - 1; i >= 0; i-- {
		if bucket[i] == key {
			last := len(bucket) - 1
			bucket[i] = bucket[last]
			bucket[last] = scheduledTickKey{}
			bucket = bucket[:last]
		}
	}
	if len(bucket) == 0 {
		delete(s.redstoneBuckets, due)
		return
	}
	s.redstoneBuckets[due] = bucket
}

func (s *Server) deleteRedstoneTickLocked(key scheduledTickKey) {
	if _, ok := s.redstoneTicks[key]; !ok {
		return
	}
	delete(s.redstoneTicks, key)
	delete(s.redstoneDue, key)
	delete(s.redstoneOrder, key)
	delete(s.redstonePriority, key)
	ck := redstoneChunkKeyOf(key)
	if n := s.redstoneChunkCounts[ck]; n <= 1 {
		delete(s.redstoneChunkCounts, ck)
	} else {
		s.redstoneChunkCounts[ck] = n - 1
	}
}

const maxRedstoneTickDelay = 20 * 60 * 60 * 24 // 1 real day in ticks; prevents int64 due overflow

func (s *Server) scheduleRedstoneTickPriority(dim world.Dimension, pos [3]int, ticks, priority int) {
	if ticks < 1 {
		ticks = 1
	} else if ticks > maxRedstoneTickDelay {
		ticks = maxRedstoneTickDelay
	}
	key := scheduledTickKey{
		containerKey: containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]},
		kind:         s.scheduledBlockKindAt(dim, pos),
	}
	s.redstoneMu.Lock()
	s.putRedstoneTickLocked(key, ticks, priority, false, false)
	s.redstoneMu.Unlock()
}

// refreshRedstoneTick 重新计时位置上的计划刻：把剩余 tick 重置为 ticks，
// 已有计划刻时保留原调度序号与优先级，没有则新建。用于“重复触发刷新计时”
// 的方块（避雷针的重复雷击）。
func (s *Server) refreshRedstoneTick(dim world.Dimension, pos [3]int, ticks int) {
	if ticks < 1 {
		ticks = 1
	} else if ticks > maxRedstoneTickDelay {
		ticks = maxRedstoneTickDelay
	}
	priority := s.redstoneBlockPriority(dim, pos)
	key := scheduledTickKey{
		containerKey: containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]},
		kind:         s.scheduledBlockKindAt(dim, pos),
	}
	s.redstoneMu.Lock()
	s.putRedstoneTickLocked(key, ticks, priority, true, true)
	s.redstoneMu.Unlock()
}

// hasRedstoneTick 报告位置是否已有当前方块类型挂起的计划刻（原版按
// ScheduledTick(type,pos) 去重，与位置上的其他方块类型互不影响）。
func (s *Server) hasRedstoneTick(dim world.Dimension, pos [3]int) bool {
	key := scheduledTickKey{
		containerKey: containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]},
		kind:         s.scheduledBlockKindAt(dim, pos),
	}
	s.redstoneMu.Lock()
	_, exists := s.redstoneTicks[key]
	s.redstoneMu.Unlock()
	return exists
}

// tickRedstone 推进红石计划刻并立即结算活塞动画，供测试与工具路径使用。
// 实际服务器 tick 使用 tickRedstoneOnce + tickMovingPistons，保留 2 tick 动画。
func (s *Server) tickRedstone() {
	s.tickRedstoneOnce()
	s.finishMovingPistons(true)
}

// tickRedstoneOnce 推进红石计划刻（由主 tick 每帧调用）。
func (s *Server) tickRedstoneOnce() {
	s.redstoneMu.Lock()
	s.redstoneTickCount++
	// 火把熔断历史只在被访问时裁剪会在方块被移除后永久残留；每 20 tick
	// 清一次窗口外的旧条目，避免坐标表随历史火把无限增长（也给热路径
	// 留出摊销空间）。
	if s.redstoneTickCount%20 == 0 {
		s.pruneTorchTogglesLocked()
	}
	now := s.redstoneTickCount
	firesBuf := acquireRedstoneFireBuf()
	fires := firesBuf.items[:0]
	if bucket := s.redstoneBuckets[now]; len(bucket) > 0 {
		delete(s.redstoneBuckets, now)
		if cap(fires) < len(bucket) {
			fires = make([]scheduledFire, 0, len(bucket))
		}
		for _, key := range bucket {
			due, ok := s.redstoneDue[key]
			if !ok || due != now {
				continue
			}
			fires = append(fires, scheduledFire{key: key, order: s.redstoneOrder[key], priority: s.redstonePriority[key]})
			s.deleteRedstoneTickLocked(key)
		}
	}
	// 兼容极少数直接写入 s.redstoneTicks 而未走调度接口的测试路径。
	if len(s.redstoneTicks) > len(s.redstoneDue) {
		for key, remaining := range s.redstoneTicks {
			if _, tracked := s.redstoneDue[key]; tracked {
				continue
			}
			remaining--
			if remaining <= 0 {
				fires = append(fires, scheduledFire{key: key, order: s.redstoneOrder[key], priority: s.redstonePriority[key]})
				s.deleteRedstoneTickLocked(key)
				continue
			}
			s.redstoneTicks[key] = remaining
		}
	}
	// 原版同一 tick 的计划刻按优先级再按调度顺序执行；必须显式排序。
	if len(fires) > 1 {
		slices.SortStableFunc(fires, compareScheduledFire)
	}
	if len(fires) > maxScheduledTicksPerTick {
		// 超出单 tick 预算的到期计划刻重新挂回下一 tick 桶（保留原优先级与调度序号）。
		s.ensureRedstoneMapsLocked()
		nextTick := now + 1
		for _, fire := range fires[maxScheduledTicksPerTick:] {
			ck := redstoneChunkKeyOf(fire.key)
			if _, exists := s.redstoneTicks[fire.key]; !exists {
				s.redstoneChunkCounts[ck]++
			}
			s.redstoneTicks[fire.key] = 1
			s.redstoneDue[fire.key] = nextTick
			s.redstoneBuckets[nextTick] = append(s.redstoneBuckets[nextTick], fire.key)
			s.redstoneOrder[fire.key] = fire.order
			s.redstonePriority[fire.key] = fire.priority
		}
		fires = fires[:maxScheduledTicksPerTick]
	}
	s.redstoneMu.Unlock()

	for _, fire := range fires {
		s.fireRedstoneTick(fire.key)
	}
	firesBuf.items = fires[:0]
	releaseRedstoneFireBuf(firesBuf)
}

type scheduledFire struct {
	key      scheduledTickKey
	order    int64
	priority int
}

type scheduledFireBuf struct {
	items []scheduledFire
}

var redstoneFirePool sync.Pool

func acquireRedstoneFireBuf() *scheduledFireBuf {
	if v := redstoneFirePool.Get(); v != nil {
		return v.(*scheduledFireBuf)
	}
	return &scheduledFireBuf{}
}

func releaseRedstoneFireBuf(b *scheduledFireBuf) {
	if b == nil {
		return
	}
	if cap(b.items) > maxScheduledTicksPerTick*2 {
		b.items = nil
	} else {
		b.items = b.items[:0]
	}
	redstoneFirePool.Put(b)
}

func compareScheduledFire(a, b scheduledFire) int {
	if c := cmp.Compare(a.priority, b.priority); c != 0 {
		return c
	}
	if c := cmp.Compare(a.order, b.order); c != 0 {
		return c
	}
	if c := cmp.Compare(a.key.dim, b.key.dim); c != 0 {
		return c
	}
	if c := cmp.Compare(a.key.x, b.key.x); c != 0 {
		return c
	}
	if c := cmp.Compare(a.key.y, b.key.y); c != 0 {
		return c
	}
	if c := cmp.Compare(a.key.z, b.key.z); c != 0 {
		return c
	}
	return cmp.Compare(a.key.kind, b.key.kind)
}

// fireRedstoneTick 触发到期计划刻：先验证当前方块类型仍与计划刻类型一致
// （原版 ServerLevel.tickBlock 的 state.is(tick.type()) 门控），再按当前
// 方块类型分派。
func (s *Server) fireRedstoneTick(key scheduledTickKey) {
	w := s.worldFor(key.dim)
	if w == nil {
		return
	}
	pos := [3]int{key.x, key.y, key.z}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	blockName, nameOK := registry.BlockNameByState(state)
	if key.kind != "" {
		if !nameOK || blockName != key.kind {
			return
		}
	}
	// 大滴水叶不在 BlockPropertyStates 中，StateProps 查不到，必须先按状态
	// 区间分派倾斜计划刻。
	if _, ok := bigDripleafTiltOf(state); ok {
		s.tickBigDripleafAt(w, key.dim, pos, state)
		return
	}
	// 滴水石锥不在 BlockPropertyStates 中，支撑失效/坠落石钟乳走计划刻。
	if _, ok := pointedDripstonePropertiesOf(state); ok {
		s.tickPointedDripstoneScheduled(w, key.dim, pos, state)
		return
	}
	// 炼药锅滴水计划刻（AbstractCauldronBlock.tick）；必须在 StateProps
	// 分派前处理，避免属性表缺失的回退分支吞掉该计划刻。
	kind := r2205RedstoneTickKindTable()[state]
	if kind == r2205RedstoneKindCauldron {
		s.tickCauldronDripScheduled(w, key.dim, pos, state)
		return
	}
	// 光照传感器同样不在 BlockPropertyStates 中，按状态区间分派。
	if isDaylightDetectorState(state) {
		s.tickDaylightDetector(w, key.dim, pos, state)
		return
	}
	// 珊瑚不在属性状态表中，按方块名识别后走脱水死亡计划刻。
	if _, isCoral := coralNameOfState(state); isCoral {
		s.tickCoral(w, key.dim, pos[0], pos[1], pos[2], state)
		return
	}
	switch kind {
	case r2205RedstoneKindRepeater:
		s.tickRepeater(w, key.dim, pos, state)
		return
	case r2205RedstoneKindComparator:
		s.tickComparator(w, key.dim, pos, state)
		return
	case r2205RedstoneKindTorch:
		s.tickTorch(w, key.dim, pos, state)
		return
	case r2205RedstoneKindObserver:
		s.tickObserver(w, key.dim, pos, state)
		return
	case r2205RedstoneKindPiston:
		s.tickPiston(w, key.dim, pos, state)
		return
	case r2205RedstoneKindTripwire:
		s.updateTripwireAt(w, key.dim, pos)
		return
	case r2205RedstoneKindDetectorRail:
		s.tickDetectorRail(w, key.dim, pos, state)
		return
	case r2205RedstoneKindDispenser:
		s.tickDispenser(w, key.dim, pos, state)
		return
	case r2205RedstoneKindFire:
		s.tickFire(w, key.dim, pos, state)
		return
	case r2205RedstoneKindButton:
		s.tickButton(w, key.dim, pos, state)
		return
	}
	if _, _, ok := registry.StateProps(state); !ok {
		// 标靶/合成器不在属性状态表中，先用状态反解识别再单独分派。
		if _, isTarget := targetBlockPowerOfState(state); isTarget {
			s.tickTargetBlock(w, key.dim, pos, state)
			return
		}
		if isCrafterState(state) {
			s.tickCrafter(w, key.dim, pos)
		}
		return
	}
	switch {
	case isLampState(state):
		s.tickLamp(w, key.dim, pos, state)
	case isNoteBlockState(state):
		s.tickNoteBlock(w, key.dim, pos, state)
	case isLightningRodState(state):
		s.tickLightningRod(w, key.dim, pos, state)
	default:
		if _, ok := plateStateTable[state]; ok {
			s.tickPressurePlate(w, key.dim, pos, state)
		}
	}
}

// tickDetectorRail 处理矿车离开后的探测铁轨脉冲结束。
func (s *Server) tickDetectorRail(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	name, props, ok := registry.StateProps(state)
	if !ok || name != detectorRailName || props["powered"] != "true" {
		return
	}
	if next, ok := r1408DetectorRailTogglePowered(state); ok {
		s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
		return
	}
	next := cloneProps(props)
	next["powered"] = "false"
	s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
}

// tickButton 处理按钮到期：弹起并重算周边红石。
func (s *Server) tickButton(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	name, props, ok := registry.StateProps(state)
	if !ok || !isButtonName(name) || props["powered"] != "true" {
		return
	}
	if next, ok := r1408ButtonTogglePowered(state); ok {
		s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
		return
	}
	next := cloneProps(props)
	next["powered"] = "false"
	s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
}

// neighborOffsets6 是六个正交方向的偏移。
var neighborOffsets6 = [6][3]int{
	{1, 0, 0}, {-1, 0, 0}, {0, 1, 0}, {0, -1, 0}, {0, 0, 1}, {0, 0, -1},
}

// updateRedstoneAround 在方块变更后重算红石网络与组件：
// 重算连通的红石线网络（批量广播变化），并刷新周边用电器/二极管/火把/活塞。
//
// 除变更点自身外，还按原版规则把“传播源”计入更新范围：
//   - 拉杆/按钮：附着方块（LeverBlock/ButtonBlock.updateNeighbours
//     会更新附着方块及其邻居，如火把放在附着方块上时靠它被通知）；
//   - 中继器/比较器/侦测器：输出侧方块（DiodeBlock.updateNeighborsInFront
//     更新输出侧方块及其邻居，如“中继器 → 方块 → 上方红石线”）；
//   - 红石火把：上方方块（direct signal 朝 DOWN 强充能上方一格，
//     RedstoneTorchBlock 会更新 pos.above() 的邻居）；
//   - 探测铁轨：下方方块（direct signal 朝 UP 强充能下方一格）。
func (s *Server) updateRedstoneAround(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.redstoneUpdateMu.Lock()
	if s.redstoneUpdateActive {
		if s.redstoneUpdateQueued == nil {
			s.redstoneUpdateQueued = make(map[containerKey]struct{})
		}
		if _, dup := s.redstoneUpdateQueued[key]; !dup {
			if len(s.redstoneUpdateQueue) >= maxRedstoneUpdateIterations {
				s.redstoneUpdateMu.Unlock()
				s.scheduleRedstoneTick(key.dim, [3]int{key.x, key.y, key.z}, 1)
				return
			}
			s.redstoneUpdateQueued[key] = struct{}{}
			s.redstoneUpdateQueue = append(s.redstoneUpdateQueue, key)
		}
		s.redstoneUpdateMu.Unlock()
		return
	}
	s.redstoneUpdateActive = true
	if s.redstoneUpdateQueued == nil {
		s.redstoneUpdateQueued = make(map[containerKey]struct{})
	}
	s.redstoneUpdateQueued[key] = struct{}{}
	s.redstoneUpdateQueue = append(s.redstoneUpdateQueue[:0], key)
	s.redstoneUpdateMu.Unlock()

	defer func() {
		var overflow []containerKey
		s.redstoneUpdateMu.Lock()
		if len(s.redstoneUpdateQueue) > 0 {
			overflow = append(overflow, s.redstoneUpdateQueue...)
			s.redstoneUpdateQueue = s.redstoneUpdateQueue[:0]
		}
		clear(s.redstoneUpdateQueued)
		s.redstoneUpdateActive = false
		s.redstoneUpdateMu.Unlock()
		for _, rem := range overflow {
			s.scheduleRedstoneTick(rem.dim, [3]int{rem.x, rem.y, rem.z}, 1)
		}
	}()

	for iters := 0; iters < maxRedstoneUpdateIterations; iters++ {
		s.redstoneUpdateMu.Lock()
		if len(s.redstoneUpdateQueue) == 0 {
			s.redstoneUpdateMu.Unlock()
			break
		}
		curr := s.redstoneUpdateQueue[0]
		s.redstoneUpdateQueue = s.redstoneUpdateQueue[1:]
		delete(s.redstoneUpdateQueued, curr)
		s.redstoneUpdateMu.Unlock()

		cw := s.worldFor(curr.dim)
		if cw == nil {
			continue
		}
		s.updateRedstoneAroundOnce(cw, curr.dim, curr.x, curr.y, curr.z)
	}
}

func (s *Server) updateRedstoneAroundOnce(w *world.World, dim world.Dimension, x, y, z int) {
	pos := [3]int{x, y, z}
	if isDaylightDetectorState(s.blockIfLoaded(w, pos)) {
		s.scheduleRedstoneTick(dim, pos, daylightSensorInterval)
	}
	var originsBuf [2][3]int
	originsBuf[0] = pos
	origins := originsBuf[:1]
	if extra, ok := s.redstonePropagationOrigin(w, pos); ok {
		origins = append(origins, extra)
	}

	// 种子：每个源自身与六个相邻位置中的红石线。
	var seedsBuf [14][3]int
	seeds := seedsBuf[:0]
	for _, origin := range origins {
		if isWireState(s.blockIfLoaded(w, origin)) {
			seeds = append(seeds, origin)
		}
		for _, offset := range neighborOffsets6 {
			neighbor := [3]int{origin[0] + offset[0], origin[1] + offset[1], origin[2] + offset[2]}
			if isWireState(s.blockIfLoaded(w, neighbor)) {
				seeds = append(seeds, neighbor)
			}
		}
	}

	changed := s.recomputeWireNetworks(w, dim, seeds)
	for _, point := range origins {
		s.refreshRedstoneConsumers(w, dim, point)
	}
	for _, point := range changed {
		s.refreshRedstoneConsumers(w, dim, point)
	}
}

// redstonePropagationOrigin 返回原版组件在状态变化时额外通知的单个方块位置
// （见 updateRedstoneAround 的注释），避免为常见的单元素切片做堆分配。
const (
	r2010DirNone uint8 = iota
	r2010DirEast
	r2010DirWest
	r2010DirUp
	r2010DirDown
	r2010DirSouth
	r2010DirNorth
)

var (
	r2010PropTablesOnce  sync.Once
	r2010PropOriginDir   []uint8
	r2010WireConnectMask []uint8
	r2010LampLitFlags    []uint8
	r2010FaceSturdyMask  []uint8
	r2010DirOffsets      = [7][3]int{
		r2010DirNone:  {0, 0, 0},
		r2010DirEast:  {1, 0, 0},
		r2010DirWest:  {-1, 0, 0},
		r2010DirUp:    {0, 1, 0},
		r2010DirDown:  {0, -1, 0},
		r2010DirSouth: {0, 0, 1},
		r2010DirNorth: {0, 0, -1},
	}
)

func r2010DirCode(dir string) uint8 {
	switch dir {
	case "east":
		return r2010DirEast
	case "west":
		return r2010DirWest
	case "up":
		return r2010DirUp
	case "down":
		return r2010DirDown
	case "south":
		return r2010DirSouth
	case "north":
		return r2010DirNorth
	default:
		return r2010DirNone
	}
}

func r2010WireDirBit(dir string) uint8 {
	switch dir {
	case "north":
		return 1 << 0
	case "south":
		return 1 << 1
	case "west":
		return 1 << 2
	case "east":
		return 1 << 3
	default:
		return 0
	}
}

func r2010InitPropTables() {
	r2010PropTablesOnce.Do(func() {
		count := registry.BlockWaterloggedStateCount
		if count <= 0 {
			return
		}
		orig := make([]uint8, count)
		conn := make([]uint8, count)
		lamp := make([]uint8, count)
		sturdy := make([]uint8, count)
		for st := 0; st < count; st++ {
			id := uint16(st)
			if boxes := registry.BlockStateShape(id); len(boxes) > 0 {
				var m uint8
				for _, box := range boxes {
					if box.X1 == 0 && box.X2 == 16 && box.Z1 == 0 && box.Z2 == 16 {
						if box.Y2 == 16 {
							m |= 1 << 0 // up
						}
						if box.Y1 == 0 {
							m |= 1 << 1 // down
						}
					}
					if box.Y1 == 0 && box.Y2 == 16 && box.Z1 == 0 && box.Z2 == 16 {
						if box.X1 == 0 {
							m |= 1 << 2 // west
						}
						if box.X2 == 16 {
							m |= 1 << 3 // east
						}
					}
					if box.X1 == 0 && box.X2 == 16 && box.Y1 == 0 && box.Y2 == 16 {
						if box.Z1 == 0 {
							m |= 1 << 4 // north
						}
						if box.Z2 == 16 {
							m |= 1 << 5 // south
						}
					}
				}
				sturdy[st] = m
			}
			name, props, ok := registry.StateProps(id)
			if !ok {
				if bname, hasName := registry.BlockNameByState(id); hasName && isSignalSourceName(bname) {
					conn[st] = 0x0f
				}
				continue
			}
			switch {
			case name == leverName || isButtonName(name):
				orig[st] = r2010DirCode(oppositeDir(connectedDirection(props)))
			case name == repeaterName || name == comparatorName || name == observerName:
				orig[st] = r2010DirCode(oppositeDir(props["facing"]))
			case name == redstoneTorchName || name == redstoneWallTorchName:
				orig[st] = r2010DirUp
			case name == detectorRailName:
				orig[st] = r2010DirDown
			}
			switch name {
			case wireName:
				conn[st] = 0x0f
			case repeaterName:
				f := props["facing"]
				conn[st] = r2010WireDirBit(f) | r2010WireDirBit(oppositeDir(f))
			case observerName:
				conn[st] = r2010WireDirBit(props["facing"])
			default:
				if isSignalSourceName(name) {
					conn[st] = 0x0f
				}
			}
			if name == lampName {
				if props["lit"] == "true" {
					lamp[st] = 2
				} else {
					lamp[st] = 1
				}
			}
		}
		r2010PropOriginDir = orig
		r2010WireConnectMask = conn
		r2010LampLitFlags = lamp
		r2010FaceSturdyMask = sturdy
	})
}

func r2010LampLitState(state uint16) (lit bool, ok bool) {
	r2010InitPropTables()
	if int(state) >= len(r2010LampLitFlags) {
		return false, false
	}
	switch r2010LampLitFlags[state] {
	case 1:
		return false, true
	case 2:
		return true, true
	default:
		return false, false
	}
}

func (s *Server) redstonePropagationOrigin(w *world.World, pos [3]int) ([3]int, bool) {
	state := s.blockIfLoaded(w, pos)
	if state == world.AirBlock {
		return [3]int{}, false
	}
	r2010InitPropTables()
	if int(state) < len(r2010PropOriginDir) {
		dir := r2010PropOriginDir[state]
		if dir == r2010DirNone {
			return [3]int{}, false
		}
		off := r2010DirOffsets[dir]
		return [3]int{pos[0] + off[0], pos[1] + off[1], pos[2] + off[2]}, true
	}
	name, props, ok := registry.StateProps(state)
	if !ok {
		return [3]int{}, false
	}
	switch {
	case name == leverName || isButtonName(name):
		// connectedDirection 指向“支撑方块 → 组件”，附着方块在其反方向。
		return offsetDir(pos, oppositeDir(connectedDirection(props))), true
	case name == repeaterName || name == comparatorName:
		return offsetDir(pos, oppositeDir(props["facing"])), true
	case name == observerName:
		return offsetDir(pos, oppositeDir(props["facing"])), true
	case name == redstoneTorchName || name == redstoneWallTorchName:
		// 原版 RedstoneTorchBlock.getDirectSignal 只在 direction=DOWN 时输出，
		// 即强充能火把上方一格；状态变化时原版还会更新上方方块的邻居
		// （updateNeighbours(pos.above())），否则上方导体旁的线不会重算。
		return offsetDir(pos, "up"), true
	case name == detectorRailName:
		// 原版 DetectorRailBlock.getDirectSignal 在 powered 时向 UP（接收者
		// 位于铁轨下方）强充能；状态变化时同步刷新下方方块的邻居，
		// 覆盖“铁轨 → 下方导体 → 旁侧红石线”的供电路径。
		return offsetDir(pos, "down"), true
	}
	return [3]int{}, false
}

// redstonePropagationOrigins 返回原版组件在状态变化时额外通知的方块位置
// （见 updateRedstoneAround 的注释）。
func (s *Server) redstonePropagationOrigins(w *world.World, pos [3]int) [][3]int {
	if extra, ok := s.redstonePropagationOrigin(w, pos); ok {
		return [][3]int{extra}
	}
	return nil
}

type wireNetworkScratch struct {
	visited    map[[3]int]bool
	network    [][3]int
	queue      [][3]int
	power      map[[3]int]int
	dirtyQueue [][3]int
	inDirty    map[[3]int]bool
}

var wireNetworkScratchPool = sync.Pool{
	New: func() any {
		return &wireNetworkScratch{
			visited:    make(map[[3]int]bool, 32),
			network:    make([][3]int, 0, 32),
			queue:      make([][3]int, 0, 32),
			power:      make(map[[3]int]int, 32),
			dirtyQueue: make([][3]int, 0, 32),
			inDirty:    make(map[[3]int]bool, 32),
		}
	},
}

// recomputeWireNetworks 重算包含种子的红石线网络：线间传播迭代至收敛，
// 变化的状态批量写回并广播。返回发生变化的线位置。
func (s *Server) recomputeWireNetworks(w *world.World, dim world.Dimension, seeds [][3]int) [][3]int {
	if len(seeds) == 0 {
		return nil
	}
	sc := wireNetworkScratchPool.Get().(*wireNetworkScratch)
	defer func() {
		clear(sc.visited)
		clear(sc.power)
		clear(sc.inDirty)
		sc.network = sc.network[:0]
		sc.queue = sc.queue[:0]
		sc.dirtyQueue = sc.dirtyQueue[:0]
		if cap(sc.network) <= 4096 && cap(sc.queue) <= 4096 && cap(sc.dirtyQueue) <= 4096 {
			wireNetworkScratchPool.Put(sc)
		}
	}()
	// BFS 收集网络（六向连通 + 原版 getIncomingWireSignal 的上下跨格关系）。
	visited := sc.visited
	network := sc.network[:0]
	queue := sc.queue[:0]
	for _, seed := range seeds {
		if visited[seed] {
			continue
		}
		visited[seed] = true
		queue = append(queue, seed)
	}
	var nbBuf [14][3]int
	for head := 0; head < len(queue) && len(network) < maxRedstoneWireNetworkNodes; head++ {
		point := queue[head]
		if !isWireState(s.blockIfLoaded(w, point)) {
			continue
		}
		network = append(network, point)
		if len(network) >= maxRedstoneWireNetworkNodes {
			break
		}
		for _, nb := range s.wireNetworkNeighborsInto(w, point, nbBuf[:0]) {
			if visited[nb] {
				continue
			}
			visited[nb] = true
			queue = append(queue, nb)
		}
	}
	sc.network = network
	sc.queue = queue
	if len(network) == 0 {
		return nil
	}

	// 初始值：外部电源（相邻方块发射值，红石线按原版在查询中返回 0）。
	power := sc.power
	dirtyQueue := sc.dirtyQueue[:0]
	inDirty := sc.inDirty
	for _, point := range network {
		p := s.wireExternalPower(w, point)
		power[point] = p
		if p > 1 {
			for _, nb := range s.wireNetworkNeighborsInto(w, point, nbBuf[:0]) {
				if !inDirty[nb] {
					inDirty[nb] = true
					dirtyQueue = append(dirtyQueue, nb)
				}
			}
		}
	}

	// 增量变化队列传播：仅重算邻接信号实际抬升的红石线节点，避免 16 轮全网扫描。
	for head := 0; head < len(dirtyQueue); head++ {
		point := dirtyQueue[head]
		inDirty[point] = false
		curPower, ok := power[point]
		if !ok {
			continue
		}
		incoming := 0
		above := [3]int{point[0], point[1] + 1, point[2]}
		aboveState := s.blockIfLoaded(w, above)
		aboveConductive := s.conductorState(aboveState)
		for _, dir := range redstoneDirections {
			neighbor := [3]int{point[0] + dir.dx, point[1], point[2] + dir.dz}
			neighborState := s.blockIfLoaded(w, neighbor)
			if isWireState(neighborState) {
				if value := power[neighbor]; value > incoming {
					incoming = value
				}
			}
			// 原版 getIncomingWireSignal：邻居是导体且本线上方不是导体时，
			// 取邻居“上方”的线（向上爬）；邻居不是导体时取邻居“下方”的线
			// （从更低一层绕行上来/向下走）。
			neighborConductive := s.conductorState(neighborState)
			if neighborConductive && !aboveConductive {
				aboveNeighbor := [3]int{neighbor[0], neighbor[1] + 1, neighbor[2]}
				if isWireState(s.blockIfLoaded(w, aboveNeighbor)) {
					if value := power[aboveNeighbor]; value > incoming {
						incoming = value
					}
				}
			} else if !neighborConductive {
				belowNeighbor := [3]int{neighbor[0], neighbor[1] - 1, neighbor[2]}
				if isWireState(s.blockIfLoaded(w, belowNeighbor)) {
					if value := power[belowNeighbor]; value > incoming {
						incoming = value
					}
				}
			}
		}
		if incoming > 0 {
			incoming--
		}
		if incoming > curPower {
			power[point] = incoming
			if incoming > 1 {
				for _, nb := range s.wireNetworkNeighborsInto(w, point, nbBuf[:0]) {
					if _, exists := power[nb]; exists && !inDirty[nb] {
						inDirty[nb] = true
						dirtyQueue = append(dirtyQueue, nb)
					}
				}
			}
		}
	}
	sc.dirtyQueue = dirtyQueue

	// 写回变化：超大范围红石网络走延迟光照队列，避免逐格同步 BFS 与刷屏 Light Update。
	var changed [][3]int
	deferLight := len(network) >= redstoneDeferredLightThreshold
	var deferredChunks []world.ChunkPos
	for _, point := range network {
		current := s.blockIfLoaded(w, point)
		next := s.wireStateFor(w, point, power[point])
		if next == current {
			continue
		}
		if deferLight {
			if w.SetBlockLoadedDeferred(point[0], point[1], point[2], next) {
				s.writeToNearbyPlayers(protocol.EncodeBlockUpdate(point[0], point[1], point[2], int32(next)),
					dim, float64(point[0])+0.5, float64(point[2])+0.5, nil)
				deferredChunks = append(deferredChunks, world.ChunkPos{X: point[0] >> 4, Z: point[2] >> 4})
				changed = append(changed, point)
			}
		} else if w.SetBlockLoaded(point[0], point[1], point[2], next) {
			s.broadcastBlockUpdate(dim, point[0], point[1], point[2], int32(next))
			changed = append(changed, point)
		}
	}
	if len(deferredChunks) > 0 {
		s.enqueueLightResendChunks(dim, deferredChunks)
	}
	return changed
}

// wireNetworkNeighbors 返回与红石线 point 存在直接供能关系的线位置：
// 六向相邻的线，以及原版 getIncomingWireSignal 中的上下跨格关系
// （两个方向都算：point 的邻居上下方、point 的斜上/斜下邻居）。
// 额外的边只会扩大重算范围，不会引入错误的供电关系（供电判定本身
// 由 recomputeWireNetworks 中的规则给出）。
func (s *Server) wireNetworkNeighbors(w *world.World, point [3]int) [][3]int {
	return s.wireNetworkNeighborsInto(w, point, make([][3]int, 0, 14))
}

func (s *Server) wireNetworkNeighborsInto(w *world.World, point [3]int, neighbors [][3]int) [][3]int {
	for _, offset := range neighborOffsets6 {
		neighbors = append(neighbors, [3]int{point[0] + offset[0], point[1] + offset[1], point[2] + offset[2]})
	}
	aboveState := s.blockIfLoaded(w, [3]int{point[0], point[1] + 1, point[2]})
	belowState := s.blockIfLoaded(w, [3]int{point[0], point[1] - 1, point[2]})
	aboveOpen := !s.conductorState(aboveState)
	belowConductive := s.conductorState(belowState)
	for _, dir := range redstoneDirections {
		forward := [3]int{point[0] + dir.dx, point[1], point[2] + dir.dz}
		backward := [3]int{point[0] - dir.dx, point[1], point[2] - dir.dz}
		forwardConductive := s.conductorState(s.blockIfLoaded(w, forward))
		backwardConductive := s.conductorState(s.blockIfLoaded(w, backward))
		// 本线从“邻居下方/上方”绕行的线收到信号（incoming 方向）。
		if forwardConductive && aboveOpen {
			neighbors = append(neighbors, [3]int{forward[0], forward[1] + 1, forward[2]})
		} else if !forwardConductive {
			neighbors = append(neighbors, [3]int{forward[0], forward[1] - 1, forward[2]})
		}
		// 本线向“反方向的斜上/斜下”的线供电（outgoing 方向）。
		if aboveOpen {
			neighbors = append(neighbors, [3]int{backward[0], backward[1] + 1, backward[2]})
		}
		if belowConductive && !backwardConductive {
			neighbors = append(neighbors, [3]int{backward[0], backward[1] - 1, backward[2]})
		}
	}
	return neighbors
}

// wireExternalPower 计算红石线的外部电源（原版 getBlockSignal，即
// shouldSignal=false 下的 getBestNeighborSignal）：相邻六向方块的发射值最大值，
// 红石线按原版在该查询中返回 0。
func (s *Server) wireExternalPower(w *world.World, pos [3]int) int {
	best := 0
	for _, offset := range neighborOffsets6 {
		neighbor := [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]}
		if _, ok := world.SectionIndex(neighbor[1]); !ok {
			continue
		}
		state := w.BlockAtNoLoad(neighbor[0], neighbor[1], neighbor[2])
		if isWireState(state) {
			continue
		}
		dir, ok := dirBetween(pos, neighbor)
		if !ok {
			continue
		}
		if signal := s.emittedSignal(w, neighbor, dir); signal > best {
			best = signal
			if best >= 15 {
				return 15
			}
		}
	}
	return best
}

var (
	wireStateTableOnce sync.Once
	wireStateTable     [16][3][3][3][3]uint16
	wireStateTableOK   [16][3][3][3][3]bool
)

func initWireStateTable() {
	wireStateTableOnce.Do(func() {
		connNames := [3]string{"none", "side", "up"}
		props := make(map[string]string, 5)
		for p := 0; p <= 15; p++ {
			props["power"] = strconv.Itoa(p)
			for n, ns := range connNames {
				props["north"] = ns
				for so, ss := range connNames {
					props["south"] = ss
					for we, ws := range connNames {
						props["west"] = ws
						for e, es := range connNames {
							props["east"] = es
							if id, ok := registry.BlockStateWithProps(wireName, props); ok {
								wireStateTable[p][n][so][we][e] = id
								wireStateTableOK[p][n][so][we][e] = true
							}
						}
					}
				}
			}
		}
	})
}

func wireConnIndex(conn string) int {
	switch conn {
	case "side":
		return 1
	case "up":
		return 2
	default:
		return 0
	}
}

var (
	r2205WireDirBitByIdx    = [4]uint8{1 << 0, 1 << 1, 1 << 2, 1 << 3} // north, south, west, east
	r2205FaceSturdyBitByIdx = [4]uint8{1 << 4, 1 << 5, 1 << 2, 1 << 3} // north, south, west, east
)

// wireStateFor 构造红石线在指定供电强度下的方块状态（含原版连接方向规则）。
func (s *Server) wireStateFor(w *world.World, pos [3]int, power int) uint16 {
	if power < 0 {
		power = 0
	}
	if power > 15 {
		power = 15
	}
	initWireStateTable()
	r2010InitPropTables()
	aboves := s.blockIfLoaded(w, [3]int{pos[0], pos[1] + 1, pos[2]})
	canConnectUp := !s.conductorState(aboves)
	// redstoneDirections order: 0=north, 1=south, 2=west, 3=east
	var conns [4]int
	for i, direction := range redstoneDirections {
		conns[i] = s.wireConnectionIndexTo(w, pos, i, direction, canConnectUp)
	}
	// 原版 getConnectionState 的“直线贯通”规则：若南北方向都未连接，
	// 则东西方向强制连接；反之亦然（这让线段的端点也能指向机构方块）。
	noNS := conns[0] == 0 && conns[1] == 0
	noEW := conns[2] == 0 && conns[3] == 0
	if noNS {
		if conns[2] == 0 {
			conns[2] = 1
		}
		if conns[3] == 0 {
			conns[3] = 1
		}
	}
	if noEW {
		if conns[0] == 0 {
			conns[0] = 1
		}
		if conns[1] == 0 {
			conns[1] = 1
		}
	}
	if wireStateTableOK[power][conns[0]][conns[1]][conns[2]][conns[3]] {
		return wireStateTable[power][conns[0]][conns[1]][conns[2]][conns[3]]
	}
	// 理论上不可能（属性组合均存在）；回退到默认状态避免发送无效 ID。
	return world.AirBlock
}

// wireConnectionIndexTo 返回红石线对某水平方向的连接类型索引（0=none, 1=side, 2=up）。
func (s *Server) wireConnectionIndexTo(w *world.World, pos [3]int, dirIdx int, direction struct {
	prop string
	dx   int
	dz   int
}, canConnectUp bool) int {
	neighbor := [3]int{pos[0] + direction.dx, pos[1], pos[2] + direction.dz}
	if _, ok := world.SectionIndex(neighbor[1]); !ok {
		return 0
	}
	neighborState := w.BlockAtNoLoad(neighbor[0], neighbor[1], neighbor[2])
	if canConnectUp && s.canSurviveWireOn(neighborState) {
		aboveNeighbor := [3]int{neighbor[0], neighbor[1] + 1, neighbor[2]}
		aboveState := s.blockIfLoaded(w, aboveNeighbor)
		if isWireState(aboveState) {
			// 邻居上方的线让本线“爬升”过去：面完整时为 up，否则为 side。
			if int(neighborState) < len(r2010FaceSturdyMask) {
				if r2010FaceSturdyMask[neighborState]&r2205FaceSturdyBitByIdx[dirIdx] != 0 {
					return 2
				}
				return 1
			}
			if s.faceSturdy(neighborState, direction.prop) {
				return 2
			}
			return 1
		}
	}
	if neighborState != world.AirBlock {
		if isWireState(neighborState) {
			return 1
		}
		if int(neighborState) < len(r2010WireConnectMask) {
			if r2010WireConnectMask[neighborState]&r2205WireDirBitByIdx[dirIdx] != 0 {
				return 1
			}
		} else if s.shouldConnectWireTo(neighborState, direction.prop) {
			return 1
		}
	}
	if s.conductorState(neighborState) {
		return 0
	}
	belowNeighbor := [3]int{neighbor[0], neighbor[1] - 1, neighbor[2]}
	if isWireState(s.blockIfLoaded(w, belowNeighbor)) {
		// 邻居下方有红石线：连接（side 也表示向下连接）。
		return 1
	}
	return 0
}

// wireConnectionTo 返回红石线对某水平方向的连接类型（none/side/up），
// 对应原版 RedStoneWireBlock.getConnectingSide。
func (s *Server) wireConnectionTo(w *world.World, pos [3]int, direction struct {
	prop string
	dx   int
	dz   int
}, canConnectUp bool) string {
	dirIdx := 0
	switch direction.prop {
	case "south":
		dirIdx = 1
	case "west":
		dirIdx = 2
	case "east":
		dirIdx = 3
	}
	r2010InitPropTables()
	switch s.wireConnectionIndexTo(w, pos, dirIdx, direction, canConnectUp) {
	case 1:
		return "side"
	case 2:
		return "up"
	default:
		return "none"
	}
}

// shouldConnectWireTo 对应原版 RedStoneWireBlock.shouldConnectTo（带方向版本）：
// 红石线连向线自身、中继器（两端均可）、侦测器（正面）以及所有信号源方块。
func (s *Server) shouldConnectWireTo(state uint16, dir string) bool {
	if state == world.AirBlock {
		return false
	}
	if isWireState(state) {
		return true
	}
	r2010InitPropTables()
	if int(state) < len(r2010WireConnectMask) {
		bit := r2010WireDirBit(dir)
		if bit != 0 {
			return r2010WireConnectMask[state]&bit != 0
		}
	}
	name, props, ok := registry.StateProps(state)
	if !ok {
		current, hasName := s.blockNameOf(state)
		return hasName && isSignalSourceName(current)
	}
	switch name {
	case wireName:
		return true
	case repeaterName:
		return props["facing"] == dir || oppositeDir(props["facing"]) == dir
	case observerName:
		return props["facing"] == dir
	}
	return isSignalSourceName(name)
}

// canSurviveWireOn 对应原版 RedStoneWireBlock.canSurviveOn：
// 方块顶面完整（可放置红石线）或是漏斗。
func (s *Server) canSurviveWireOn(state uint16) bool {
	if isHopperState(state) {
		return true
	}
	return s.faceSturdy(state, "up")
}

// faceSturdy 报告方块在指定方向的表面是否完整（原版 isFaceSturdy 的形状近似）：
// 存在覆盖该整面的碰撞形状盒。
func (s *Server) faceSturdy(state uint16, dir string) bool {
	if state == world.AirBlock {
		return false
	}
	r2010InitPropTables()
	if int(state) < len(r2010FaceSturdyMask) {
		m := r2010FaceSturdyMask[state]
		switch dir {
		case "up":
			return m&(1<<0) != 0
		case "down":
			return m&(1<<1) != 0
		case "west":
			return m&(1<<2) != 0
		case "east":
			return m&(1<<3) != 0
		case "north":
			return m&(1<<4) != 0
		case "south":
			return m&(1<<5) != 0
		default:
			return false
		}
	}
	boxes := registry.BlockStateShape(state)
	for _, box := range boxes {
		switch dir {
		case "up":
			if box.Y2 == 16 && box.X1 == 0 && box.X2 == 16 && box.Z1 == 0 && box.Z2 == 16 {
				return true
			}
		case "down":
			if box.Y1 == 0 && box.X1 == 0 && box.X2 == 16 && box.Z1 == 0 && box.Z2 == 16 {
				return true
			}
		case "west":
			if box.X1 == 0 && box.Y1 == 0 && box.Y2 == 16 && box.Z1 == 0 && box.Z2 == 16 {
				return true
			}
		case "east":
			if box.X2 == 16 && box.Y1 == 0 && box.Y2 == 16 && box.Z1 == 0 && box.Z2 == 16 {
				return true
			}
		case "north":
			if box.Z1 == 0 && box.X1 == 0 && box.X2 == 16 && box.Y1 == 0 && box.Y2 == 16 {
				return true
			}
		case "south":
			if box.Z2 == 16 && box.X1 == 0 && box.X2 == 16 && box.Y1 == 0 && box.Y2 == 16 {
				return true
			}
		}
	}
	return false
}

// redstoneDirections 是红石线连接属性的四个水平方向。
var redstoneDirections = [4]struct {
	prop string
	dx   int
	dz   int
}{
	{"north", 0, -1},
	{"south", 0, 1},
	{"west", -1, 0},
	{"east", 1, 0},
}

// refreshRedstoneConsumers 刷新 (x, y, z) 及其六邻域中的用电器与组件：
// 红石灯按 hasNeighborSignal 联动；二极管重算锁定/计划刻；火把重算计划刻；
// 活塞（含准连接）重算激活状态。
func (s *Server) refreshRedstoneConsumers(w *world.World, dim world.Dimension, pos [3]int) {
	candidates := [7][3]int{
		pos,
		{pos[0] + 1, pos[1], pos[2]},
		{pos[0] - 1, pos[1], pos[2]},
		{pos[0], pos[1] + 1, pos[2]},
		{pos[0], pos[1] - 1, pos[2]},
		{pos[0], pos[1], pos[2] + 1},
		{pos[0], pos[1], pos[2] - 1},
	}
	for _, candidate := range candidates {
		state := s.blockIfLoaded(w, candidate)
		if state == world.AirBlock {
			continue
		}
		switch {
		case isLampState(state):
			s.refreshLamp(w, candidate, state)
		case isCopperBulbState(state):
			s.refreshCopperBulb(w, candidate, state)
		case isBellState(state):
			// 钟：邻居供电上升沿敲响并记录 powered，断电后清除 powered。
			s.refreshBell(w, dim, candidate, state)
		case isNoteBlockState(state):
			s.refreshNoteBlock(w, candidate, state)
		case isDiodeState(state):
			s.checkDiodeUpdate(w, dim, candidate, state)
		case isTorchState(state):
			s.checkTorchUpdate(w, dim, candidate, state)
		case isTrapdoorState(state), isDoorState(state), isFenceGateState(state):
			s.refreshOpenable(w, dim, candidate, state)
		case isShelfState(state):
			// 架子：powered 随邻居红石信号变化（原版 ShelfBlock 的布尔属性）。
			s.refreshShelfAt(dim, w, candidate)
		case isHopperState(state):
			s.refreshHopperEnabled(w, candidate, state)
		case isRailState(state):
			s.refreshRail(w, candidate, state)
		case isCrafterState(state):
			// 合成器：上电沿安排合成计划刻（原版 CrafterBlock.neighborChanged）。
			s.refreshCrafter(w, dim, candidate)
		case isTntBlockState(state):
			// TNT：受到红石信号时立即点燃（原版 TntBlock.neighborChanged）。
			s.refreshTnt(w, dim, candidate)
		case isCommandBlockState(state):
			s.refreshCommandBlock(w, dim, candidate, state)
		case isHeadBlockState(state):
			s.refreshHeadPowered(w, dim, candidate, state)
		default:
			if r2205RedstoneTickKindTable()[state] == r2205RedstoneKindDispenser {
				s.refreshDispenser(w, candidate, state)
			}
		}
	}
	// 活塞：变更点与其邻居处的活塞（普通供电），以及它们下方的活塞（准连接）。
	for _, candidate := range candidates {
		s.checkPistonAt(w, dim, candidate)
		below := [3]int{candidate[0], candidate[1] - 1, candidate[2]}
		s.checkPistonAt(w, dim, below)
	}
}

// refreshLamp 按 hasNeighborSignal 更新红石灯亮灭（含导体强充能）。
// 原版 RedstoneLampBlock 语义：点亮立即生效；从亮转灭需要 4 tick
// （计划刻到点后再检查一次），熄灭延迟期间恢复供电则取消。
func (s *Server) refreshLamp(w *world.World, pos [3]int, state uint16) {
	lit, ok := r2010LampLitState(state)
	if !ok {
		return
	}
	signal := s.bestNeighborSignal(w, pos) > 0
	if signal == lit {
		return
	}
	if !signal {
		// 亮 → 灭：安排 4 tick 后的熄灭（已有计划刻则忽略）。
		if !s.hasRedstoneTick(w.Dimension(), pos) {
			s.scheduleRedstoneTick(w.Dimension(), pos, lampOffDelayTicks)
		}
		return
	}
	if next, ok := r1408LampToggleLit(state); ok {
		s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
		return
	}
	_, props, ok := registry.StateProps(state)
	if !ok || props == nil {
		return
	}
	next := cloneProps(props)
	next["lit"] = "true"
	s.setRedstoneBlock(w, pos[0], pos[1], pos[2], lampName, next)
}

// tickLamp 处理红石灯计划刻（原版 RedstoneLampBlock.tick）：
// 仍处于熄灭延迟中且无信号时真正熄灭。
func (s *Server) tickLamp(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	lit, ok := r2010LampLitState(state)
	if !ok || !lit {
		return
	}
	if s.bestNeighborSignal(w, pos) > 0 {
		return // 延迟期间恢复供电：保持点亮
	}
	if next, ok := r1408LampToggleLit(state); ok {
		s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
		return
	}
	_, props, ok := registry.StateProps(state)
	if !ok || props == nil {
		return
	}
	next := cloneProps(props)
	next["lit"] = "false"
	s.setRedstoneBlock(w, pos[0], pos[1], pos[2], lampName, next)
}

// neighborsOf 返回六个正交邻居坐标。
func neighborsOf(pos [3]int) [][3]int {
	neighbors := make([][3]int, 0, 6)
	for _, offset := range neighborOffsets6 {
		neighbors = append(neighbors, [3]int{pos[0] + offset[0], pos[1] + offset[1], pos[2] + offset[2]})
	}
	return neighbors
}

// migrateScheduledBlockTick 把同一位置上 oldKind 类型的计划刻迁移到 newKind。
// 用于铜氧化等“同一功能家族换方块名但应保留计时”的转换；普通换方块仍由
// fireRedstoneTick 的类型校验丢弃旧计划刻。
func (s *Server) migrateScheduledBlockTick(key containerKey, oldKind, newKind string) {
	if oldKind == "" || newKind == "" || oldKind == newKind {
		return
	}
	oldKey := scheduledTickKey{containerKey: key, kind: oldKind}
	newKey := scheduledTickKey{containerKey: key, kind: newKind}
	s.redstoneMu.Lock()
	defer s.redstoneMu.Unlock()
	ticks, ok := s.redstoneTicks[oldKey]
	if !ok {
		return
	}
	due, hasDue := s.redstoneDue[oldKey]
	order := s.redstoneOrder[oldKey]
	priority := s.redstonePriority[oldKey]
	s.deleteRedstoneTickLocked(oldKey)
	if !hasDue {
		due = s.redstoneTickCount + int64(ticks)
	}
	rem := int(due - s.redstoneTickCount)
	if rem < 1 {
		rem = 1
	}
	if existingDue, exists := s.redstoneDue[newKey]; !exists || due < existingDue {
		s.ensureRedstoneMapsLocked()
		if exists {
			s.removeFromRedstoneBucketLocked(existingDue, newKey)
		} else {
			ck := redstoneChunkKeyOf(newKey)
			s.redstoneChunkCounts[ck]++
		}
		s.redstoneTicks[newKey] = rem
		s.redstoneDue[newKey] = due
		s.redstoneBuckets[due] = append(s.redstoneBuckets[due], newKey)
		s.redstoneOrder[newKey] = order
		s.redstonePriority[newKey] = priority
	}
}

// refreshHeadPowered 按邻居红石供电状态刷新头颅方块的 powered 属性
// （原版 SkullBlock.neighborChanged / 龙首张嘴与猪灵头动耳的红石状态）。
func (s *Server) refreshHeadPowered(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	powered := s.bestNeighborSignal(w, pos) > 0
	next, ok := headStateWithPowered(state, powered)
	if !ok || next == state {
		return
	}
	if w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	}
}
