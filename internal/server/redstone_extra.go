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

// 红石组件：中继器、比较器、红石火把、侦测器（放大行为对照原版 1.21.11
// 反编译结果实现）。
//
// 语义要点：
//   - 中继器/比较器的 facing 指向“输入侧”（原版 block state 定义：
//     从输出侧指向输入侧；输出在 facing 的反方向）。放置时 facing =
//     玩家视线方向的反方向；
//   - 中继器延迟 delay×2 tick、支持侧向锁定（仅二极管可锁定）；
//   - 比较器支持 compare/subtract 模式、读取容器填充度；
//   - 红石火把被强充能或直接供能时熄灭（2 tick 延迟），高频切换会熔断
//     （60 tick 内 8 次→熄灭 160 tick）；
//   - 侦测器观察 facing 方向的方块变化，输出 2 tick 脉冲到反方向。
//
// 已知近似（见 docs/TODO.md）：计划刻按调度序号稳定结算；
// 比较器读取展示框按原版 ItemFrameComparatorSignal（有物品 rotation+1，空框 0）。

const (
	// repeaterTicksPerDelay 是每级延迟对应的 tick 数（1 红石刻 = 2 tick）。
	repeaterTicksPerDelay = 2
	// comparatorDelayTicks 是比较器的固定延迟（2 tick）。
	comparatorDelayTicks = 2
	// observerPulseTicks 是侦测器脉冲长度（tick）。
	observerPulseTicks = 2
	// torchToggleWindow 是火把熔断统计窗口（tick）。
	torchToggleWindow = 60
	// torchMaxToggles 是窗口内允许的最大切换次数（达到即熔断）。
	torchMaxToggles = 8
	// torchBurnoutTicks 是熔断后的熄灭时长（tick）。
	torchBurnoutTicks = 160
)

// facingOffsets 是朝向属性到单位偏移的映射（north = −Z，与原版一致）。
var facingOffsets = map[string][3]int{
	"north": {0, 0, -1},
	"south": {0, 0, 1},
	"west":  {-1, 0, 0},
	"east":  {1, 0, 0},
	"up":    {0, 1, 0},
	"down":  {0, -1, 0},
}

// clockwiseDir / counterClockwiseDir 返回水平朝向的顺时针/逆时针方向
// （俯视视角：north→east→south→west）。
func clockwiseDir(dir string) string {
	switch dir {
	case "north":
		return "east"
	case "east":
		return "south"
	case "south":
		return "west"
	case "west":
		return "north"
	}
	return dir
}

func counterClockwiseDir(dir string) string {
	switch dir {
	case "north":
		return "west"
	case "west":
		return "south"
	case "south":
		return "east"
	case "east":
		return "north"
	}
	return dir
}

// yawToFacing 把玩家朝向（yaw）转换为水平朝向名（0=南、90=西、180=北、270=东）。
func yawToFacing(yaw float32) string {
	normalized := yaw
	for normalized < 0 {
		normalized += 360
	}
	for normalized >= 360 {
		normalized -= 360
	}
	switch {
	case normalized >= 315 || normalized < 45:
		return "south"
	case normalized < 135:
		return "west"
	case normalized < 225:
		return "north"
	default:
		return "east"
	}
}

// orientPlacementState 为方向类红石方块设置放置朝向：
//   - 中继器/比较器/活塞：facing = 玩家视线方向的反方向（原版放置规则；
//     活塞按俯仰角支持上下）；
//   - 侦测器：facing = 玩家视线方向。
func orientPlacementState(state uint16, yaw, pitch float32) uint16 {
	name, props, ok := registry.StateProps(state)
	if !ok {
		return state
	}
	next := cloneProps(props)
	switch name {
	case repeaterName, comparatorName:
		next["facing"] = oppositeDir(yawToFacing(yaw))
	case observerName:
		next["facing"] = yawToFacing(yaw)
	case tripwireHookName:
		// 绊线钩朝向玩家视线反方向（原版 TripWireHookBlock.getStateForPlacement）。
		next["facing"] = oppositeDir(yawToFacing(yaw))
	case pistonName, stickyPistonName:
		look := yawToFacing(yaw)
		switch {
		case pitch < -45:
			look = "up"
		case pitch > 45:
			look = "down"
		}
		next["facing"] = oppositeDir(look)
		next["extended"] = "false"
	case dispenserBlockName, dropperBlockName:
		// 发射器/投掷器：facing = 玩家最近视线方向的反方向（原版
		// DispenserBlock.getStateForPlacement），支持上下。
		look := yawToFacing(yaw)
		switch {
		case pitch < -45:
			look = "up"
		case pitch > 45:
			look = "down"
		}
		next["facing"] = oppositeDir(look)
		next["triggered"] = "false"
	case anvilBlockName, chippedAnvilBlockName, damagedAnvilBlockName:
		// 铁砧：facing = 玩家视线方向的顺时针（原版 AnvilBlock.getStateForPlacement）。
		next["facing"] = clockwiseDir(yawToFacing(yaw))
	default:
		return state
	}
	if oriented, ok := registry.BlockStateWithProps(name, next); ok {
		return oriented
	}
	return state
}

// ---------------------------------------------------------------------------
// 中继器
// ---------------------------------------------------------------------------

// repeaterLocked 报告中继器是否被侧向的二极管锁定（原版 isLocked：
// 左右两侧的二极管 direct signal > 0）。
func (s *Server) repeaterLocked(w *world.World, pos [3]int, facing string) bool {
	for _, dir := range [2]string{clockwiseDir(facing), counterClockwiseDir(facing)} {
		side := offsetDir(pos, dir)
		if s.controlInputSignal(w, side, dir, true) > 0 {
			return true
		}
	}
	return false
}

type r2106RepeaterStateInfo struct {
	facing  string
	delay   int
	locked  bool
	powered bool
	valid   bool
}

type r2106RepeaterLookup struct {
	start uint16
	end   uint16
	items []r2106RepeaterStateInfo
}

var r2106RepeaterTable = sync.OnceValue(func() r2106RepeaterLookup {
	def, ok := registry.BlockStateIDs[repeaterName]
	if !ok {
		return r2106RepeaterLookup{}
	}
	r, ok := registry.BlockStateRangeOf(def)
	if !ok || r.End < r.Start {
		return r2106RepeaterLookup{}
	}
	items := make([]r2106RepeaterStateInfo, int(r.End-r.Start)+1)
	for st := r.Start; ; st++ {
		if name, props, ok := registry.StateProps(st); ok && name == repeaterName {
			items[st-r.Start] = r2106RepeaterStateInfo{
				facing:  props["facing"],
				delay:   repeaterDelay(props),
				locked:  props["locked"] == "true",
				powered: props["powered"] == "true",
				valid:   true,
			}
		}
		if st == r.End {
			break
		}
	}
	return r2106RepeaterLookup{start: r.Start, end: r.End, items: items}
})

func r2106RepeaterInfo(state uint16) (r2106RepeaterStateInfo, bool) {
	tab := r2106RepeaterTable()
	if len(tab.items) == 0 || state < tab.start || state > tab.end {
		return r2106RepeaterStateInfo{}, false
	}
	info := tab.items[state-tab.start]
	return info, info.valid
}

type r2106ComparatorStateInfo struct {
	facing   string
	subtract bool
	powered  bool
	valid    bool
}

type r2106ComparatorLookup struct {
	start uint16
	end   uint16
	items []r2106ComparatorStateInfo
}

var r2106ComparatorTable = sync.OnceValue(func() r2106ComparatorLookup {
	def, ok := registry.BlockStateIDs[comparatorName]
	if !ok {
		return r2106ComparatorLookup{}
	}
	r, ok := registry.BlockStateRangeOf(def)
	if !ok || r.End < r.Start {
		return r2106ComparatorLookup{}
	}
	items := make([]r2106ComparatorStateInfo, int(r.End-r.Start)+1)
	for st := r.Start; ; st++ {
		if name, props, ok := registry.StateProps(st); ok && name == comparatorName {
			items[st-r.Start] = r2106ComparatorStateInfo{
				facing:   props["facing"],
				subtract: props["mode"] == "subtract",
				powered:  props["powered"] == "true",
				valid:    true,
			}
		}
		if st == r.End {
			break
		}
	}
	return r2106ComparatorLookup{start: r.Start, end: r.End, items: items}
})

func r2106ComparatorInfo(state uint16) (r2106ComparatorStateInfo, bool) {
	tab := r2106ComparatorTable()
	if len(tab.items) == 0 || state < tab.start || state > tab.end {
		return r2106ComparatorStateInfo{}, false
	}
	info := tab.items[state-tab.start]
	return info, info.valid
}

// checkDiodeUpdate 在方块更新后重算中继器/比较器：
// 中继器补充 locked 状态与延迟切换调度；比较器调度输出刷新。
func (s *Server) checkDiodeUpdate(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if info, ok := r2106RepeaterInfo(state); ok {
		locked := s.repeaterLocked(w, pos, info.facing)
		if locked != info.locked {
			if next, ok := r1408RepeaterToggleLocked(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
				return
			}
			if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["locked"] = strconv.FormatBool(locked)
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], repeaterName, next)
			}
			return // setRedstoneBlock 已重入本函数（locked 更新后收敛）
		}
		if locked {
			return
		}
		want := s.diodeInputPower(w, pos, info.facing) > 0
		if want != info.powered && !s.hasRedstoneTick(dim, pos) {
			s.scheduleRedstoneTick(dim, pos, info.delay*repeaterTicksPerDelay)
		}
		return
	}
	if info, ok := r2106ComparatorInfo(state); ok {
		if s.comparatorShouldTurnOn(w, pos, state) != info.powered && !s.hasRedstoneTick(dim, pos) {
			s.scheduleRedstoneTick(dim, pos, comparatorDelayTicks)
		}
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok {
		return
	}
	if name == repeaterName {
		facing := props["facing"]
		locked := s.repeaterLocked(w, pos, facing)
		if locked != (props["locked"] == "true") {
			if next, ok := r1408RepeaterToggleLocked(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
				return
			}
			next := cloneProps(props)
			next["locked"] = strconv.FormatBool(locked)
			s.setRedstoneBlock(w, pos[0], pos[1], pos[2], repeaterName, next)
			return // setRedstoneBlock 已重入本函数（locked 更新后收敛）
		}
		if locked {
			return
		}
		want := s.diodeInputPower(w, pos, facing) > 0
		if want != (props["powered"] == "true") && !s.hasRedstoneTick(dim, pos) {
			delay := repeaterDelay(props)
			s.scheduleRedstoneTick(dim, pos, delay*repeaterTicksPerDelay)
		}
		return
	}
	// 比较器
	if s.comparatorShouldTurnOn(w, pos, state) != (props["powered"] == "true") && !s.hasRedstoneTick(dim, pos) {
		s.scheduleRedstoneTick(dim, pos, comparatorDelayTicks)
	}
}

// diodeTickPriority 返回中继器/比较器计划刻的原版 TickPriority，对应
// DiodeBlock.checkTickOnNeighbor（ComparatorBlock 使用同名副本）：
//   - shouldPrioritize 为真时 EXTREMELY_HIGH；
//   - 否则当前已 powered（即本次计划刻要把二极管断电）时 VERY_HIGH；
//   - 其余情况 HIGH。
//
// 调用方在写回新状态之前计算优先级，因此 props 是变化前的属性（与原版
// 读取 state.getValue(POWERED) 一致）。
func (s *Server) diodeTickPriority(w *world.World, pos [3]int, props map[string]string) int {
	if s.diodeShouldPrioritize(w, pos, props) {
		return redstonePriorityExtremelyHigh
	}
	if props["powered"] == "true" {
		return redstonePriorityVeryHigh
	}
	return redstonePriorityHigh
}

// diodeShouldPrioritize 对应原版 DiodeBlock.shouldPrioritize：输出侧
// （facing 反方向）的方块也是二极管，且它的 facing 不指向输出方向（即
// “二极管对着二极管输出”的情形），此时本二极管的计划刻提到最高档。
func (s *Server) diodeShouldPrioritize(w *world.World, pos [3]int, props map[string]string) bool {
	facing, ok := props["facing"]
	if !ok {
		return false
	}
	outputDir := oppositeDir(facing)
	frontState := s.blockIfLoaded(w, offsetDir(pos, outputDir))
	if info, ok := r2106RepeaterInfo(frontState); ok {
		return info.facing != outputDir
	}
	if info, ok := r2106ComparatorInfo(frontState); ok {
		return info.facing != outputDir
	}
	return false
}

// repeaterDelay 解析中继器的 delay 属性（1–4，缺省 1）。
func repeaterDelay(props map[string]string) int {
	switch props["delay"] {
	case "1":
		return 1
	case "2":
		return 2
	case "3":
		return 3
	case "4":
		return 4
	default:
		return 1
	}
}

// tickRepeater 处理中继器计划刻（原版 DiodeBlock.tick）。
func (s *Server) tickRepeater(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if info, ok := r2106RepeaterInfo(state); ok {
		if info.locked {
			return
		}
		want := s.diodeInputPower(w, pos, info.facing) > 0
		switch {
		case info.powered && !want:
			if next, ok := r1408RepeaterTogglePowered(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
				return
			}
			if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = "false"
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], repeaterName, next)
			}
		case !info.powered:
			if next, ok := r1408RepeaterTogglePowered(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			} else if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = "true"
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], repeaterName, next)
			}
			if !want {
				// 原版：导通后再次断电会在延迟后结算（脉冲拉伸）。
				s.scheduleRedstoneTick(dim, pos, info.delay*repeaterTicksPerDelay)
			}
		}
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != repeaterName || props["locked"] == "true" {
		return
	}
	powered := props["powered"] == "true"
	want := s.diodeInputPower(w, pos, props["facing"]) > 0
	switch {
	case powered && !want:
		if next, ok := r1408RepeaterTogglePowered(state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			return
		}
		next := cloneProps(props)
		next["powered"] = "false"
		s.setRedstoneBlock(w, pos[0], pos[1], pos[2], repeaterName, next)
	case !powered:
		if next, ok := r1408RepeaterTogglePowered(state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
		} else {
			next := cloneProps(props)
			next["powered"] = "true"
			s.setRedstoneBlock(w, pos[0], pos[1], pos[2], repeaterName, next)
		}
		if !want {
			// 原版：导通后再次断电会在延迟后结算（脉冲拉伸）。
			s.scheduleRedstoneTick(dim, pos, repeaterDelay(props)*repeaterTicksPerDelay)
		}
	}
}

// ---------------------------------------------------------------------------
// 比较器
// ---------------------------------------------------------------------------

// itemFrameAnalogSignal 返回指定展示框的比较器输出。原版
// ItemFrameComparatorSignal：有物品时为 rotation + 1（1–8），空展示框为 0。
func (s *Server) itemFrameAnalogSignal(dim world.Dimension, pos [3]int) int {
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, frame := range s.frames {
		if frame != nil && frame.Dim == dim &&
			int(math.Floor(frame.X)) == pos[0] && int(math.Floor(frame.Y)) == pos[1] && int(math.Floor(frame.Z)) == pos[2] &&
			frame.ItemID != 0 {
			rotation := frame.Rotation & 7
			return rotation + 1
		}
	}
	return 0
}

const (
	daylightDetectorName   = "minecraft:daylight_detector"
	daylightSensorInterval = 20
	// daylightDetectorStateCount 是 daylight_detector 的全部状态数
	// （16 个 power × 2 个 inverted）。
	daylightDetectorStateCount = 32
	// daylightDetectorPowerStates 是单个 inverted 分组的状态数（power 0–15）。
	daylightDetectorPowerStates = 16
)

// daylightDetectorStateRange 返回 daylight_detector 的连续状态区间。
//
// 注册表没有把 daylight_detector 纳入 BlockPropertyStates（StateProps 查不到
// 属性），因此这里像 target_block.go 一样按 blocks.json 的连续状态区间反推
// 状态布局。区间布局可由默认状态自校验：默认状态是 inverted=false、power=0，
// 位于区间起点 + 16，说明 inverted 是外层属性、true 组占前 16 个状态，
// power 0–15 在内层。区间长度或默认状态偏移不符时 fail-closed（不猜测其它顺序）。
var daylightDetectorStateRange = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	def, ok := registry.BlockStateIDs[daylightDetectorName]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(def)
	if !ok || r.Name != daylightDetectorName ||
		int(r.End-r.Start)+1 != daylightDetectorStateCount ||
		def != r.Start+daylightDetectorPowerStates {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

// isDaylightDetectorState 报告状态是否属于 daylight_detector。
func isDaylightDetectorState(state uint16) bool {
	r, ok := daylightDetectorStateRange()
	return ok && state >= r.Start && state <= r.End
}

// daylightDetectorStateOf 把状态反解为 power（0–15）与 inverted。
func daylightDetectorStateOf(state uint16) (power int, inverted bool, ok bool) {
	r, ok := daylightDetectorStateRange()
	if !ok || state < r.Start || state > r.End {
		return 0, false, false
	}
	offset := int(state - r.Start)
	if offset < daylightDetectorPowerStates {
		return offset, true, true
	}
	return offset - daylightDetectorPowerStates, false, true
}

// daylightDetectorStateWithPower 构造 inverted/power 对应的状态 ID。
func daylightDetectorStateWithPower(inverted bool, power int) (uint16, bool) {
	r, ok := daylightDetectorStateRange()
	if !ok || power < 0 || power >= daylightDetectorPowerStates {
		return 0, false
	}
	offset := power
	if inverted {
		offset += daylightDetectorPowerStates
	}
	return r.Start + uint16(offset), true
}

// daylightDetectorPower 返回当前时刻非反相输出强度：沿用既有的
// celestialAngle 余弦近似，再按传感器位置的天空光（原版
// getBrightness(LightLayer.SKY, pos)）线性衰减。天空光为 0（被方块完全遮挡）
// 时输出 0；晴天露天位置保持原曲线。反相状态由调用方取 15-power。
func (s *Server) daylightDetectorPower(w *world.World, pos [3]int) int {
	if w == nil {
		return 0
	}
	skyLight := int(w.LightAt(pos[0], pos[1], pos[2], true))
	if skyLight <= 0 {
		return 0
	}
	dayTime := s.worldAge.Load() % worldDayLength
	angle := (float64(dayTime-6000) / float64(worldDayLength)) * 2 * math.Pi
	value := (math.Cos(angle) + 1) * 7.5
	if value < 0 {
		value = 0
	}
	if value > 15 {
		value = 15
	}
	return int(math.Round(value * float64(skyLight) / 15))
}

// tickDaylightDetector 更新光照传感器的 power 状态，并安排下一次采样。
// 原版 DaylightDetectorBlock.updateSignal 只在有天空光的维度生效
// （dimensionType().hasSkyLight()），下界/末地保持当前状态。
func (s *Server) tickDaylightDetector(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	power, inverted, ok := daylightDetectorStateOf(state)
	if !ok {
		return
	}
	if dim == world.DimensionOverworld {
		next := s.daylightDetectorPower(w, pos)
		if inverted {
			next = 15 - next
		}
		if next != power {
			if nextState, ok := daylightDetectorStateWithPower(inverted, next); ok {
				s.setDaylightDetectorState(w, pos, nextState)
				return
			}
		}
	}
	s.scheduleRedstoneTick(dim, pos, daylightSensorInterval)
}

// setDaylightDetectorState 写入光照传感器状态、广播方块更新并刷新周边红石；
// daylight_detector 不在 BlockPropertyStates 中，不能复用 setRedstoneBlock
// （后者按属性名查询状态）。
func (s *Server) setDaylightDetectorState(w *world.World, pos [3]int, state uint16) bool {
	if s == nil || w == nil {
		return false
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], state) {
		return false
	}
	s.broadcastBlockUpdate(w.Dimension(), pos[0], pos[1], pos[2], int32(state))
	s.updateRedstoneAround(w.Dimension(), pos[0], pos[1], pos[2])
	return true
}

// comparatorInputSignal 返回比较器的背面输入（原版 ComparatorBlock.getInputSignal）：
// 基础值来自 DiodeBlock.getInputSignal（facing 侧方块的发射值 + 线 power）；
// 若 facing 侧是幽匿传感器，则改为读它的模拟输出（最近一次振动频率）——这是
// 与传感器红石强度（按距离 1–15）不同的通道；若 facing 侧是容器则改为读取其填充度；
// 若 facing 侧是导体方块，则再读取其后方一格的容器信号。
func (s *Server) comparatorInputSignal(w *world.World, pos [3]int, state uint16) int {
	if info, ok := r2106ComparatorInfo(state); ok {
		return s.comparatorInputSignalFacing(w, pos, info.facing)
	}
	_, props, ok := registry.StateProps(state)
	if !ok {
		return 0
	}
	return s.comparatorInputSignalFacing(w, pos, props["facing"])
}

func (s *Server) comparatorInputSignalFacing(w *world.World, pos [3]int, facing string) int {
	if s == nil || w == nil {
		return 0
	}
	back := offsetDir(pos, facing)
	backState := s.blockIfLoaded(w, back)
	signal := s.emittedSignal(w, back, facing)
	if isWireState(backState) {
		if power := wirePowerOf(backState); power > signal {
			signal = power
		}
	}
	if isSculkSensorKind(sculkBlockKindOf(backState)) {
		return s.sculkSensorAnalogSignal(w.Dimension(), back)
	}
	if cauldronSignal, ok := cauldronAnalogSignal(backState); ok {
		return cauldronSignal
	}
	if signal < 15 {
		if frame := s.itemFrameAnalogSignal(w.Dimension(), back); frame > signal {
			signal = frame
		}
	}
	if backName, ok := s.hasAnalogOutputSignalName(backState); ok {
		return s.containerAnalogSignalWithState(w, back, backState, backName)
	}
	if signal < 15 && s.conductorState(backState) {
		further := offsetDir(back, facing)
		furtherState := s.blockIfLoaded(w, further)
		// facing 侧展示框信号已在上面读取；后一格导体后方继续检查容器/炼药锅。
		if furtherName, ok := s.hasAnalogOutputSignalName(furtherState); ok {
			signal = s.containerAnalogSignalWithState(w, further, furtherState, furtherName)
		}
		if cauldronSignal, ok := cauldronAnalogSignal(furtherState); ok {
			signal = cauldronSignal
		}
	}
	return signal
}

var r2106CauldronAnalogTable = sync.OnceValue(func() struct {
	emptyState  uint16
	emptyOK     bool
	lavaState   uint16
	lavaOK      bool
	waterMin    uint16
	waterMax    uint16
	waterOK     bool
	waterLevels []int8
	snowMin     uint16
	snowMax     uint16
	snowOK      bool
	snowLevels  []int8
} {
	var t struct {
		emptyState  uint16
		emptyOK     bool
		lavaState   uint16
		lavaOK      bool
		waterMin    uint16
		waterMax    uint16
		waterOK     bool
		waterLevels []int8
		snowMin     uint16
		snowMax     uint16
		snowOK      bool
		snowLevels  []int8
	}
	t.emptyState, t.emptyOK = registry.BlockStateIDs["minecraft:cauldron"]
	t.lavaState, t.lavaOK = registry.BlockStateIDs["minecraft:lava_cauldron"]
	if def, ok := registry.BlockStateIDs["minecraft:water_cauldron"]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.End >= r.Start {
			t.waterMin, t.waterMax, t.waterOK = r.Start, r.End, true
			t.waterLevels = make([]int8, int(r.End-r.Start)+1)
			for st := r.Start; ; st++ {
				if level, ok := cauldronLevel(st); ok {
					t.waterLevels[st-r.Start] = int8(level)
				} else {
					t.waterLevels[st-r.Start] = -1
				}
				if st == r.End {
					break
				}
			}
		}
	}
	if def, ok := registry.BlockStateIDs["minecraft:powder_snow_cauldron"]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok && r.End >= r.Start {
			t.snowMin, t.snowMax, t.snowOK = r.Start, r.End, true
			t.snowLevels = make([]int8, int(r.End-r.Start)+1)
			for st := r.Start; ; st++ {
				if level, ok := powderSnowCauldronLevel(st); ok {
					t.snowLevels[st-r.Start] = int8(level)
				} else {
					t.snowLevels[st-r.Start] = -1
				}
				if st == r.End {
					break
				}
			}
		}
	}
	return t
})

// cauldronAnalogSignal 返回炼药锅的比较器模拟输出（原版 CauldronBlock 的
// getAnalogOutputSignal）：空锅 0；水/细雪按 level 1–3；岩浆锅固定 3。
// 非炼药锅返回 ok=false。
func cauldronAnalogSignal(state uint16) (int, bool) {
	tab := r2106CauldronAnalogTable()
	if tab.emptyOK && state == tab.emptyState {
		return 0, true
	}
	if tab.lavaOK && state == tab.lavaState {
		return 3, true
	}
	if tab.waterOK && state >= tab.waterMin && state <= tab.waterMax {
		level := tab.waterLevels[state-tab.waterMin]
		if level < 0 {
			return 0, false
		}
		return int(level), true
	}
	if tab.snowOK && state >= tab.snowMin && state <= tab.snowMax {
		level := tab.snowLevels[state-tab.snowMin]
		if level < 0 {
			return 0, false
		}
		return int(level), true
	}
	if tab.emptyOK && tab.lavaOK && tab.waterOK && tab.snowOK {
		return 0, false
	}
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 0, false
	}
	switch name {
	case "minecraft:cauldron":
		return 0, true
	case "minecraft:lava_cauldron":
		return 3, true
	case "minecraft:water_cauldron":
		level, ok := cauldronLevel(state)
		if !ok {
			return 0, false
		}
		return level, true
	case "minecraft:powder_snow_cauldron":
		level, ok := powderSnowCauldronLevel(state)
		if !ok {
			return 0, false
		}
		return level, true
	}
	return 0, false
}

const (
	// beehiveBlockName / beeNestBlockName 是蜂箱与蜂巢方块名；比较器读取它们的
	// honey_level 方块状态作为模拟输出（见 beehiveAnalogSignal）。
	beehiveBlockName = "minecraft:beehive"
	beeNestBlockName = "minecraft:bee_nest"
)

type r2309BeehiveRange struct {
	min    uint16
	max    uint16
	valid  bool
	levels []int8
}

var r2309BeehiveAnalogTable = sync.OnceValue(func() [2]r2309BeehiveRange {
	build := func(blockName string) r2309BeehiveRange {
		def, ok := registry.BlockStateIDs[blockName]
		if !ok {
			return r2309BeehiveRange{}
		}
		r, ok := registry.BlockStateRangeOf(def)
		if !ok || r.End < r.Start {
			return r2309BeehiveRange{}
		}
		levels := make([]int8, int(r.End-r.Start)+1)
		for st := r.Start; ; st++ {
			levels[st-r.Start] = -1
			if name, props, ok := registry.StateProps(st); ok && name == blockName {
				if level, err := strconv.Atoi(props["honey_level"]); err == nil && level >= 0 && level <= 5 {
					levels[st-r.Start] = int8(level)
				}
			}
			if st == r.End {
				break
			}
		}
		return r2309BeehiveRange{min: r.Start, max: r.End, valid: true, levels: levels}
	}
	return [2]r2309BeehiveRange{build(beehiveBlockName), build(beeNestBlockName)}
})

// beehiveAnalogSignal 返回蜂箱/蜂巢的比较器模拟输出（原版 1.21.11
// BeehiveBlock.getAnalogOutputSignal，即 BeehiveBlockEntity.getAnalogOutput）：
// 直接取 honey_level 方块状态值 0–5，与蜜蜂数量、蜂蜜存量无关。非蜂箱/蜂巢
// 或状态缺少合法 honey_level 时 ok=false。
func beehiveAnalogSignal(state uint16) (int, bool) {
	tbl := r2309BeehiveAnalogTable()
	if tbl[0].valid && state >= tbl[0].min && state <= tbl[0].max {
		level := tbl[0].levels[state-tbl[0].min]
		return int(level), level >= 0
	}
	if tbl[1].valid && state >= tbl[1].min && state <= tbl[1].max {
		level := tbl[1].levels[state-tbl[1].min]
		return int(level), level >= 0
	}
	if tbl[0].valid && tbl[1].valid {
		return 0, false
	}
	name, props, ok := registry.StateProps(state)
	if !ok {
		return 0, false
	}
	if name != beehiveBlockName && name != beeNestBlockName {
		return 0, false
	}
	level, err := strconv.Atoi(props["honey_level"])
	if err != nil || level < 0 || level > 5 {
		return 0, false
	}
	return level, true
}

// comparatorSideSignal 返回比较器左右两侧的控制输入最大值
// （原版 getAlternateSignal，非仅二极管）。
func (s *Server) comparatorSideSignal(w *world.World, pos [3]int, facing string) int {
	best := 0
	for _, dir := range [2]string{clockwiseDir(facing), counterClockwiseDir(facing)} {
		side := offsetDir(pos, dir)
		if signal := s.controlInputSignal(w, side, dir, false); signal > best {
			best = signal
		}
	}
	return best
}

// comparatorOutputSignal 返回比较器计算出的输出强度（原版 calculateOutputSignal）。
func (s *Server) comparatorOutputSignal(w *world.World, pos [3]int, state uint16) int {
	if info, ok := r2106ComparatorInfo(state); ok {
		input := s.comparatorInputSignalFacing(w, pos, info.facing)
		if input == 0 {
			return 0
		}
		side := s.comparatorSideSignal(w, pos, info.facing)
		if side > input {
			return 0
		}
		if info.subtract {
			return input - side
		}
		return input
	}
	_, props, ok := registry.StateProps(state)
	if !ok {
		return 0
	}
	facing := props["facing"]
	input := s.comparatorInputSignalFacing(w, pos, facing)
	if input == 0 {
		return 0
	}
	side := s.comparatorSideSignal(w, pos, facing)
	if side > input {
		return 0
	}
	if props["mode"] == "subtract" {
		return input - side
	}
	return input
}

// comparatorShouldTurnOn 返回比较器是否应处于 powered 状态
// （原版 shouldTurnOn：输入大于侧输入，或 compare 模式下相等）。
func (s *Server) comparatorShouldTurnOn(w *world.World, pos [3]int, state uint16) bool {
	if info, ok := r2106ComparatorInfo(state); ok {
		input := s.comparatorInputSignalFacing(w, pos, info.facing)
		if input == 0 {
			return false
		}
		side := s.comparatorSideSignal(w, pos, info.facing)
		if input > side {
			return true
		}
		return input == side && !info.subtract
	}
	_, props, ok := registry.StateProps(state)
	if !ok {
		return false
	}
	facing := props["facing"]
	input := s.comparatorInputSignalFacing(w, pos, facing)
	if input == 0 {
		return false
	}
	side := s.comparatorSideSignal(w, pos, facing)
	if input > side {
		return true
	}
	return input == side && props["mode"] == "compare"
}

// tickComparator 处理比较器计划刻（原版 DiodeBlock.tick）。
func (s *Server) tickComparator(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if info, ok := r2106ComparatorInfo(state); ok {
		want := s.comparatorShouldTurnOn(w, pos, state)
		switch {
		case info.powered && !want:
			if next, ok := r1408ComparatorTogglePowered(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
				return
			}
			if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = "false"
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], comparatorName, next)
			}
		case !info.powered:
			if next, ok := r1408ComparatorTogglePowered(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			} else if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = "true"
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], comparatorName, next)
			}
			if !want {
				s.scheduleRedstoneTick(dim, pos, comparatorDelayTicks)
			}
		}
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != comparatorName {
		return
	}
	powered := props["powered"] == "true"
	want := s.comparatorShouldTurnOn(w, pos, state)
	switch {
	case powered && !want:
		if next, ok := r1408ComparatorTogglePowered(state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			return
		}
		next := cloneProps(props)
		next["powered"] = "false"
		s.setRedstoneBlock(w, pos[0], pos[1], pos[2], comparatorName, next)
	case !powered:
		if next, ok := r1408ComparatorTogglePowered(state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
		} else {
			next := cloneProps(props)
			next["powered"] = "true"
			s.setRedstoneBlock(w, pos[0], pos[1], pos[2], comparatorName, next)
		}
		if !want {
			s.scheduleRedstoneTick(dim, pos, comparatorDelayTicks)
		}
	}
}

// refreshComparatorOutput 立即刷新比较器的 powered 状态
// （原版 ComparatorBlock.refreshOutputState，用于右键切换模式后）。
func (s *Server) refreshComparatorOutput(w *world.World, pos [3]int) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	state := s.blockIfLoaded(w, pos)
	if info, ok := r2106ComparatorInfo(state); ok {
		want := s.comparatorShouldTurnOn(w, pos, state)
		if want != info.powered {
			if next, ok := r1408ComparatorTogglePowered(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
				return
			}
			if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = strconv.FormatBool(want)
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], comparatorName, next)
			}
		}
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != comparatorName {
		return
	}
	want := s.comparatorShouldTurnOn(w, pos, state)
	if want != (props["powered"] == "true") {
		if next, ok := r1408ComparatorTogglePowered(state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			return
		}
		next := cloneProps(props)
		next["powered"] = strconv.FormatBool(want)
		s.setRedstoneBlock(w, pos[0], pos[1], pos[2], comparatorName, next)
	}
}

// hasAnalogOutputSignal 报告方块状态是否为比较器可读的模拟输出源
// （对应原版 hasAnalogOutputSignal：容器、讲台、蛋糕、堆肥桶等；
// 末影箱等无模拟输出）。
func (s *Server) hasAnalogOutputSignal(state uint16) bool {
	_, ok := s.hasAnalogOutputSignalName(state)
	return ok
}

func (s *Server) hasAnalogOutputSignalName(state uint16) (string, bool) {
	name, ok := s.blockNameOf(state)
	if !ok {
		return "", false
	}
	switch name {
	case "minecraft:lectern", chiseledBookshelfName, beehiveBlockName, beeNestBlockName,
		jukeboxBlockName, composterBlockName, cakeBlockName:
		return name, true
	}
	if _, ok := s.containerDefs[name]; ok {
		return name, true
	}
	return "", false
}

// containerAnalogSignal 返回容器/模拟输出方块的比较器输出强度（原版
// getRedstoneSignalFromContainer：fill = Σ(数量/堆叠上限)/槽位总数，
// 信号 = floor(fill×14) + (非空 ? 1 : 0)）。例外：雕纹书架读最后交互槽位
// + 1（bookshelfAnalogSignal）；堆肥桶读 level（0–8）；蛋糕读 (7−bites)×2。
func (s *Server) containerAnalogSignal(w *world.World, pos [3]int) int {
	if w == nil {
		return 0
	}
	state := s.blockIfLoaded(w, pos)
	name, ok := s.blockNameOf(state)
	if !ok {
		return 0
	}
	return s.containerAnalogSignalWithState(w, pos, state, name)
}

func accumulateAnalogFill(stack item.Stack, fill *float64, nonEmpty *int) {
	if stack.IsEmpty() || stack.Count <= 0 {
		return
	}
	maxStack := stack.MaxStack()
	if maxStack <= 0 {
		maxStack = 64
	}
	*fill += float64(stack.Count) / float64(maxStack)
	*nonEmpty++
}

func (s *Server) containerAnalogSignalWithState(w *world.World, pos [3]int, state uint16, name string) int {
	if s == nil || w == nil {
		return 0
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return 0
	}
	if name == "minecraft:lectern" {
		if signal, ok := s.lecternAnalogSignal(w, pos); ok {
			return signal
		}
		return 0
	}
	if name == jukeboxBlockName {
		// 唱片机不按填充度计算：直接返回唱片对照 jukebox_song 的
		// comparator_output（原版 JukeboxBlockEntity.getComparatorOutput）。
		return s.jukeboxAnalogSignal(w, pos)
	}
	if name == beehiveBlockName || name == beeNestBlockName {
		if signal, ok := beehiveAnalogSignal(state); ok {
			return signal
		}
		return 0
	}
	if name == chiseledBookshelfName {
		return s.bookshelfAnalogSignal(w, pos)
	}
	if name == composterBlockName {
		// 堆肥桶不按填充度计算：原版 ComposterBlock.getAnalogOutputSignal
		// 直接返回 level 属性（0–8，8 表示已可采集）。
		if level := composterLevelOf(state); level >= 0 {
			return level
		}
		return 0
	}
	if name == cakeBlockName {
		// 蛋糕不在容器表中：原版 CakeBlock.getAnalogOutputSignal
		// 返回 (7 − bites) × 2（完整蛋糕 14，只剩一片 2）。
		return cakeAnalogSignal(state)
	}
	def := s.containerDefs[name]
	if def == nil || def.Slots <= 0 {
		return 0
	}

	fill := 0.0
	nonEmpty := 0
	key := containerKey{dim: w.Dimension(), x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	opened := s.containers[key]
	s.containerMu.Unlock()
	switch {
	case opened != nil && opened.furnace != nil:
		opened.furnace.mu.Lock()
		for i := 0; i < def.Slots && i < len(opened.furnace.slots); i++ {
			accumulateAnalogFill(opened.furnace.slots[i], &fill, &nonEmpty)
		}
		opened.furnace.mu.Unlock()
	case opened != nil && opened.hopper != nil:
		// 漏斗槽位由 hopperState 权威持有（与传输 Tick 共用），在其锁内读取。
		opened.hopper.mu.Lock()
		for i := 0; i < def.Slots && i < len(opened.hopper.slots); i++ {
			accumulateAnalogFill(opened.hopper.slots[i], &fill, &nonEmpty)
		}
		opened.hopper.mu.Unlock()
	case opened != nil:
		opened.mu.Lock()
		for i := 0; i < def.Slots && i < len(opened.slots); i++ {
			accumulateAnalogFill(opened.slots[i], &fill, &nonEmpty)
		}
		opened.mu.Unlock()
	default:
		if !w.ChunkLoaded(pos[0], pos[2]) {
			return 0
		}
		entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
		if err != nil {
			return 0
		}
		for i := 0; i < def.Slots && i < len(entity.Items); i++ {
			accumulateAnalogFill(stackFromContainer(entity.Items[i]), &fill, &nonEmpty)
		}
	}

	fill /= float64(def.Slots)
	signal := int(fill * 14)
	if nonEmpty > 0 {
		signal++
	}
	if signal > 15 {
		signal = 15
	}
	return signal
}

// ---------------------------------------------------------------------------
// 红石火把
// ---------------------------------------------------------------------------

// torchInputSignal 报告火把的附着方块是否向其供电
// （立式：下方方块；墙式：附着方块）。
func (s *Server) torchInputSignal(w *world.World, pos [3]int, state uint16) bool {
	name, props, ok := registry.StateProps(state)
	if !ok {
		return false
	}
	return s.torchInputSignalProps(w, pos, name, props)
}

func (s *Server) torchInputSignalProps(w *world.World, pos [3]int, name string, props map[string]string) bool {
	if name == redstoneTorchName {
		below := [3]int{pos[0], pos[1] - 1, pos[2]}
		return s.emittedSignal(w, below, "down") > 0
	}
	// 墙式：facing 从支撑方块指向火把，检查支撑方块向火把方向的发射值。
	supportDir := oppositeDir(props["facing"])
	support := offsetDir(pos, supportDir)
	return s.emittedSignal(w, support, supportDir) > 0
}

// checkTorchUpdate 在方块更新后重算火把：当前亮灭与应然状态不一致时安排
// 2 tick 计划刻（原版 neighborChanged）。
func (s *Server) checkTorchUpdate(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	name, props, ok := registry.StateProps(state)
	if !ok {
		return
	}
	lit := props["lit"] == "true"
	signal := s.torchInputSignalProps(w, pos, name, props)
	if lit == signal && !s.hasRedstoneTick(dim, pos) {
		s.scheduleRedstoneTick(dim, pos, 2)
	}
}

// tickTorch 处理火把计划刻（原版 RedstoneTorchBlock.tick，含熔断）。
func (s *Server) tickTorch(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || (name != redstoneTorchName && name != redstoneWallTorchName) {
		return
	}
	lit := props["lit"] == "true"
	signal := s.torchInputSignalProps(w, pos, name, props)
	if lit {
		if signal {
			if next, ok := r1408TorchToggleLit(name, state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			} else {
				next := cloneProps(props)
				next["lit"] = "false"
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
			}
			if s.torchToggledTooFrequently(dim, pos, true) {
				// 熔断：熄灭 160 tick 后再尝试恢复。
				s.scheduleRedstoneTick(dim, pos, torchBurnoutTicks)
			}
		}
		return
	}
	if !signal && !s.torchToggledTooFrequently(dim, pos, false) {
		if next, ok := r1408TorchToggleLit(name, state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			return
		}
		next := cloneProps(props)
		next["lit"] = "true"
		s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
	}
}

// pruneTorchTogglesLocked 裁剪所有火把在熔断窗口外的切换记录，删除空条目。
// 调用方必须持有 s.redstoneMu。
func (s *Server) pruneTorchTogglesLocked() {
	now := s.redstoneTickCount
	for key, list := range s.torchToggles {
		pruned := list[:0]
		for _, at := range list {
			if now-at <= torchToggleWindow {
				pruned = append(pruned, at)
			}
		}
		if len(pruned) == 0 {
			delete(s.torchToggles, key)
			continue
		}
		s.torchToggles[key] = pruned
	}
}

// torchToggledTooFrequently 统计火把在窗口内的切换次数；add=true 时把本次
// 切换计入（原版 isToggledTooFrequently）。
func (s *Server) torchToggledTooFrequently(dim world.Dimension, pos [3]int, add bool) bool {
	if s == nil {
		return false
	}
	// 坐标已被换成非火把方块时，旧火把的熔断历史不再适用；否则新放下的
	// 火把会继承同坐标上一只火把的切换次数而提前熔断。
	if w := s.worldFor(dim); w == nil || !isTorchState(w.BlockAtNoLoad(pos[0], pos[1], pos[2])) {
		s.redstoneMu.Lock()
		delete(s.torchToggles, containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]})
		s.redstoneMu.Unlock()
		return false
	}
	s.redstoneMu.Lock()
	defer s.redstoneMu.Unlock()
	now := s.redstoneTickCount
	if s.torchToggles == nil {
		s.torchToggles = make(map[containerKey][]int64)
	}
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	list := s.torchToggles[key]
	pruned := list[:0]
	for _, at := range list {
		if now-at <= torchToggleWindow {
			pruned = append(pruned, at)
		}
	}
	if add {
		pruned = append(pruned, now)
	}
	if len(pruned) == 0 {
		delete(s.torchToggles, key)
	} else {
		s.torchToggles[key] = pruned
	}
	return len(pruned) >= torchMaxToggles
}

// ---------------------------------------------------------------------------
// 侦测器
// ---------------------------------------------------------------------------

type r2106ObserverStateInfo struct {
	facing  string
	powered bool
	valid   bool
}

type r2106ObserverLookup struct {
	start uint16
	end   uint16
	items []r2106ObserverStateInfo
}

var r2106ObserverTable = sync.OnceValue(func() r2106ObserverLookup {
	def, ok := registry.BlockStateIDs[observerName]
	if !ok {
		return r2106ObserverLookup{}
	}
	r, ok := registry.BlockStateRangeOf(def)
	if !ok || r.End < r.Start {
		return r2106ObserverLookup{}
	}
	items := make([]r2106ObserverStateInfo, int(r.End-r.Start)+1)
	for st := r.Start; ; st++ {
		if name, props, ok := registry.StateProps(st); ok && name == observerName {
			items[st-r.Start] = r2106ObserverStateInfo{
				facing:  props["facing"],
				powered: props["powered"] == "true",
				valid:   true,
			}
		}
		if st == r.End {
			break
		}
	}
	return r2106ObserverLookup{start: r.Start, end: r.End, items: items}
})

func r2106ObserverInfo(state uint16) (r2106ObserverStateInfo, bool) {
	tab := r2106ObserverTable()
	if len(tab.items) == 0 || state < tab.start || state > tab.end {
		return r2106ObserverStateInfo{}, false
	}
	info := tab.items[state-tab.start]
	return info, info.valid
}

// notifyObservers 在方块更新广播前调用：观察该方块的侦测器安排 2 tick 脉冲。
func (s *Server) notifyObservers(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	changed := [3]int{x, y, z}
	tab := r2106ObserverTable()
	hasTable := len(tab.items) > 0
	for _, offset := range neighborOffsets6 {
		observer := [3]int{x + offset[0], y + offset[1], z + offset[2]}
		if _, ok := world.SectionIndex(observer[1]); !ok {
			continue
		}
		state := w.BlockAtNoLoad(observer[0], observer[1], observer[2])
		if hasTable {
			if state < tab.start || state > tab.end {
				continue
			}
			info := tab.items[state-tab.start]
			if !info.valid {
				continue
			}
			if offsetDir(observer, info.facing) != changed {
				continue // 不是本侦测器观察的方向
			}
			if info.powered || s.hasRedstoneTick(dim, observer) {
				continue // 脉冲期间不重新触发（原版 updateShape 的 powered 检查）
			}
			s.scheduleRedstoneTick(dim, observer, observerPulseTicks)
			continue
		}
		name, props, ok := registry.StateProps(state)
		if !ok || name != observerName {
			continue
		}
		facing := props["facing"]
		if offsetDir(observer, facing) != changed {
			continue // 不是本侦测器观察的方向
		}
		if props["powered"] == "true" || s.hasRedstoneTick(dim, observer) {
			continue // 脉冲期间不重新触发（原版 updateShape 的 powered 检查）
		}
		s.scheduleRedstoneTick(dim, observer, observerPulseTicks)
	}
}

// tickObserver 处理侦测器计划刻（原版 ObserverBlock.tick）：
// 未通电→通电并再排一次（构成 2 tick 脉冲）；已通电→断电。
func (s *Server) tickObserver(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if info, ok := r2106ObserverInfo(state); ok {
		if info.powered {
			if next, ok := r1408ObserverTogglePowered(state); ok {
				s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
				return
			}
			if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = "false"
				s.setRedstoneBlock(w, pos[0], pos[1], pos[2], observerName, next)
			}
			return
		}
		if next, ok := r1408ObserverTogglePowered(state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
		} else if _, props, ok := registry.StateProps(state); ok {
			next := cloneProps(props)
			next["powered"] = "true"
			s.setRedstoneBlock(w, pos[0], pos[1], pos[2], observerName, next)
		}
		s.scheduleRedstoneTick(dim, pos, observerPulseTicks)
		return
	}
	name, props, ok := registry.StateProps(state)
	if !ok || name != observerName {
		return
	}
	if props["powered"] == "true" {
		if next, ok := r1408ObserverTogglePowered(state); ok {
			s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
			return
		}
		next := cloneProps(props)
		next["powered"] = "false"
		s.setRedstoneBlock(w, pos[0], pos[1], pos[2], observerName, next)
		return
	}
	if next, ok := r1408ObserverTogglePowered(state); ok {
		s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], next)
	} else {
		next := cloneProps(props)
		next["powered"] = "true"
		s.setRedstoneBlock(w, pos[0], pos[1], pos[2], observerName, next)
	}
	s.scheduleRedstoneTick(dim, pos, observerPulseTicks)
}
