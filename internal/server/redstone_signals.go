//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	r1607DirNorth uint8 = iota
	r1607DirSouth
	r1607DirWest
	r1607DirEast
	r1607DirUp
	r1607DirDown
	r1607DirInvalid uint8 = 255
)

const (
	r1607SigNone uint8 = iota
	r1607SigConst
	r1607SigWire
	r1607SigNotDir15
	r1607SigOnly15
	r1607SigComparator
	r1607SigTrappedChest
	r1607SigSculkSensor
)

const (
	r1607DirSigNone uint8 = iota
	r1607DirSigOnly15
	r1607DirSigOnlyConst
	r1607DirSigComparator
)

type r1607SignalEntry struct {
	ownKind uint8
	ownData uint8
	dirKind uint8
	dirData uint8
}

type r1607RedstoneData struct {
	conductor     [1024]uint64
	fullCube      [1024]uint64
	signalSource  [1024]uint64
	diode         [1024]uint64
	redstoneBlock [1024]uint64
	wire          [1024]uint64
	entries       []r1607SignalEntry
}

func r1607DirFromName(dir string) uint8 {
	switch dir {
	case "north":
		return r1607DirNorth
	case "south":
		return r1607DirSouth
	case "west":
		return r1607DirWest
	case "east":
		return r1607DirEast
	case "up":
		return r1607DirUp
	case "down":
		return r1607DirDown
	default:
		return r1607DirInvalid
	}
}

func r1607OppositeDirIdx(idx uint8) uint8 {
	switch idx {
	case r1607DirNorth:
		return r1607DirSouth
	case r1607DirSouth:
		return r1607DirNorth
	case r1607DirWest:
		return r1607DirEast
	case r1607DirEast:
		return r1607DirWest
	case r1607DirUp:
		return r1607DirDown
	case r1607DirDown:
		return r1607DirUp
	default:
		return r1607DirInvalid
	}
}

func r1607BitSet(bits *[1024]uint64, state uint16) {
	bits[state>>6] |= 1 << (state & 63)
}

func r1607BitTest(bits *[1024]uint64, state uint16) bool {
	return (bits[state>>6] & (1 << (state & 63))) != 0
}

var r1607RedstoneTables = sync.OnceValue(func() *r1607RedstoneData {
	data := &r1607RedstoneData{}
	var tmp [65536]r1607SignalEntry
	maxEntry := 0
	for id := 1; id < 65536; id++ {
		state := uint16(id)
		bname, bOK := registry.BlockNameByState(state)
		isFull := fullCubeState(state)
		if isFull {
			r1607BitSet(&data.fullCube, state)
		}
		if bOK && registry.IsRedstoneConductor(prefixlessName(bname), isFull) {
			r1607BitSet(&data.conductor, state)
		}

		var entry r1607SignalEntry
		if isSculkSensorKind(sculkBlockKindOf(state)) {
			entry.ownKind = r1607SigSculkSensor
		} else if power, ok := targetBlockPowerOfState(state); ok {
			if power > 0 {
				entry.ownKind = r1607SigConst
				entry.ownData = uint8(power)
			}
		} else if bOK && bname == "minecraft:trapped_chest" {
			entry.ownKind = r1607SigTrappedChest
		} else if name, props, ok := registry.StateProps(state); ok {
			if isSignalSourceName(name) {
				r1607BitSet(&data.signalSource, state)
			}
			if name == repeaterName || name == comparatorName {
				r1607BitSet(&data.diode, state)
			}
			switch {
			case name == wireName:
				r1607BitSet(&data.wire, state)
				power, err := strconv.ParseUint(props["power"], 10, 8)
				if err == nil && power > 0 {
					if power > 15 {
						power = 15
					}
					mask := uint8(power)
					if wireConnectionConnected(props, "north") {
						mask |= 1 << 4
					}
					if wireConnectionConnected(props, "south") {
						mask |= 1 << 5
					}
					if wireConnectionConnected(props, "west") {
						mask |= 1 << 6
					}
					if wireConnectionConnected(props, "east") {
						mask |= 1 << 7
					}
					entry.ownKind = r1607SigWire
					entry.ownData = mask
				}
			case name == leverName || buttonNames[name]:
				if props["powered"] == "true" {
					entry.ownKind = r1607SigConst
					entry.ownData = 15
					entry.dirKind = r1607DirSigOnly15
					entry.dirData = r1607DirFromName(connectedDirection(props))
				}
			case name == redstoneBlockName:
				r1607BitSet(&data.redstoneBlock, state)
				entry.ownKind = r1607SigConst
				entry.ownData = 15
			case name == redstoneTorchName:
				if props["lit"] == "true" {
					entry.ownKind = r1607SigNotDir15
					entry.ownData = r1607DirUp
					entry.dirKind = r1607DirSigOnly15
					entry.dirData = r1607DirDown
				}
			case name == redstoneWallTorchName:
				if props["lit"] == "true" {
					f := r1607DirFromName(props["facing"])
					entry.ownKind = r1607SigNotDir15
					entry.ownData = f
					if f != r1607DirDown {
						entry.dirKind = r1607DirSigOnly15
						entry.dirData = r1607DirDown
					}
				}
			case name == repeaterName:
				if props["powered"] == "true" {
					f := r1607DirFromName(props["facing"])
					entry.ownKind = r1607SigOnly15
					entry.ownData = f
					entry.dirKind = r1607DirSigOnly15
					entry.dirData = f
				}
			case name == comparatorName:
				if props["powered"] == "true" {
					f := r1607DirFromName(props["facing"])
					entry.ownKind = r1607SigComparator
					entry.ownData = f
					entry.dirKind = r1607DirSigComparator
					entry.dirData = f
				}
			case name == detectorRailName:
				if props["powered"] == "true" {
					entry.ownKind = r1607SigConst
					entry.ownData = 15
					entry.dirKind = r1607DirSigOnly15
					entry.dirData = r1607DirUp
				}
			case name == tripwireHookName:
				if props["powered"] == "true" {
					f := r1607DirFromName(props["facing"])
					entry.ownKind = r1607SigConst
					entry.ownData = 15
					entry.dirKind = r1607DirSigOnly15
					entry.dirData = f
				}
			case name == observerName:
				if props["powered"] == "true" {
					f := r1607DirFromName(props["facing"])
					entry.ownKind = r1607SigOnly15
					entry.ownData = f
					entry.dirKind = r1607DirSigOnly15
					entry.dirData = f
				}
			case isLightningRodName(name):
				if props["powered"] == "true" {
					entry.ownKind = r1607SigConst
					entry.ownData = 15
				}
			default:
				if info, isPlate := plateInfos[name]; isPlate {
					if sig := plateSignalOfProps(info, props); sig > 0 {
						entry.ownKind = r1607SigConst
						entry.ownData = uint8(sig)
						entry.dirKind = r1607DirSigOnlyConst
						entry.dirData = (r1607DirUp << 4) | uint8(sig)
					}
				}
			}
		} else if isDaylightDetectorState(state) {
			if power, _, stateOK := daylightDetectorStateOf(state); stateOK && power > 0 {
				entry.ownKind = r1607SigConst
				entry.ownData = uint8(power)
			}
		}

		if entry.ownKind != r1607SigNone || entry.dirKind != r1607DirSigNone {
			tmp[id] = entry
			maxEntry = id
		}
	}
	if maxEntry > 0 {
		data.entries = make([]r1607SignalEntry, maxEntry+1)
		copy(data.entries, tmp[:maxEntry+1])
	}
	return data
})

// 红石信号核心模型（对照原版 1.21.11 的 SignalGetter / 各组件字节码实现）。
//
// 方向语义：本文件的 direction 参数沿用原版 getSignal(pos, direction) /
// getDirectSignal(pos, direction) 的约定——direction 从“接收者”指向
// “发射者”，即接收者位于 emitter.relative(oppositeDir(direction))。
// 组件的发射规则（对照反编译结果）：
//
//   - 红石线：power>0 时向水平已连接方向与下方发射自身强度；不向上发射；
//   - 拉杆/按钮：powered 时向所有方向发射 15，且向“支撑方块方向”
//     （连接方向）提供 15 的 direct signal（弱充能）；
//   - 红石火把（立式）：lit 时除向上外全向 15；direct signal 向下（向
//     附着方块上方的方块强充能）。墙式：lit 时除附着方向外全向 15；
//     direct signal 向下（与原版 RedstoneWallTorchBlock 未覆盖父类行为一致）；
//   - 红石块：恒向所有方向发射 15（无 direct signal）；
//   - 中继器：powered 时向输出侧（facing 反方向）发射 15；
//   - 比较器：powered 时向输出侧发射计算出的 0–15 强度；
//   - 侦测器：powered 时向输出侧（facing 反方向）发射 15；
//   - 导强充能的方块（isRedstoneConductor）：查询其信号时会额外取
//     “六个相邻方块的 direct signal 最大值”（强充能），例如中继器指向
//     方块后，该方块可以为相邻红石线提供 15。
//
// 发射值的判定顺序与原版一致：先取方块自身发射值，再（仅导体方块）
// 叠加 direct signal 重定向。

// oppositeDir 返回某个方向的相反方向。
func oppositeDir(dir string) string {
	switch dir {
	case "north":
		return "south"
	case "south":
		return "north"
	case "west":
		return "east"
	case "east":
		return "west"
	case "up":
		return "down"
	case "down":
		return "up"
	}
	return dir
}

// dirBetween 返回从 from 指向 to 的单位方向名；两点必须六向相邻。
func dirBetween(from, to [3]int) (string, bool) {
	dx := to[0] - from[0]
	dy := to[1] - from[1]
	dz := to[2] - from[2]
	switch {
	case dx == 1 && dy == 0 && dz == 0:
		return "east", true
	case dx == -1 && dy == 0 && dz == 0:
		return "west", true
	case dx == 0 && dy == 1 && dz == 0:
		return "up", true
	case dx == 0 && dy == -1 && dz == 0:
		return "down", true
	case dx == 0 && dy == 0 && dz == 1:
		return "south", true
	case dx == 0 && dy == 0 && dz == -1:
		return "north", true
	}
	return "", false
}

// offsetDir 返回沿方向 dir 的单位偏移。
func offsetDir(pos [3]int, dir string) [3]int {
	switch dir {
	case "north":
		return [3]int{pos[0], pos[1], pos[2] - 1}
	case "south":
		return [3]int{pos[0], pos[1], pos[2] + 1}
	case "west":
		return [3]int{pos[0] - 1, pos[1], pos[2]}
	case "east":
		return [3]int{pos[0] + 1, pos[1], pos[2]}
	case "up":
		return [3]int{pos[0], pos[1] + 1, pos[2]}
	case "down":
		return [3]int{pos[0], pos[1] - 1, pos[2]}
	}
	return pos
}

// fullCubeState 报告方块状态的碰撞形状是否为完整方块（原版
// isCollisionShapeFullBlock 的对应判定，用于 isRedstoneConductor 默认值）。
func fullCubeState(state uint16) bool {
	boxes := registry.BlockStateShape(state)
	return len(boxes) == 1 && boxes[0] == registry.ShapeBox{X1: 0, Y1: 0, Z1: 0, X2: 16, Y2: 16, Z2: 16}
}

// fullCubeStateFast 通过预计算位图 O(1) 判定方块状态是否为完整碰撞箱方块。
func fullCubeStateFast(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return r1607BitTest(&r1607RedstoneTables().fullCube, state)
}

// conductorState 报告方块状态是否导强充能（原版 isRedstoneConductor）。
func (s *Server) conductorState(state uint16) bool {
	return r1607BitTest(&r1607RedstoneTables().conductor, state)
}

// prefixlessName 去掉命名空间的 "minecraft:" 前缀（寄存器行为表以短名索引）。
func prefixlessName(name string) string {
	const prefix = "minecraft:"
	if len(name) > len(prefix) && name[:len(prefix)] == prefix {
		return name[len(prefix):]
	}
	return name
}

// isSignalSourceName 报告方块类型是否是原版意义上的“信号源”（用于比较器
// 侧面输入 getControlInputSignal 与红石线连接判断 shouldConnectTo 的
// state.isSignalSource()）。列表中除拉杆/按钮/压力板等经典电源外，原版
// isSignalSource 还包含光照传感器、探测铁轨、绊线钩、全部避雷针、标靶与
// 两种幽匿传感器（这些方块向红石线供电，红石线因此也连接它们）。
//
// 注意：光照传感器在本仓库注册表里没有属性状态表（不在 BlockPropertyStates
// 中），power 由 redstone_extra.go 的连续状态区间反解（daylightDetectorStateOf）；
// 它既影响红石线连接方向，也按 power 向红石线供电。
func isSignalSourceName(name string) bool {
	switch name {
	case leverName, redstoneBlockName, redstoneTorchName, redstoneWallTorchName,
		repeaterName, comparatorName, observerName,
		daylightDetectorName, detectorRailName, tripwireHookName,
		targetBlockName, sculkSensorBlockName, calibratedSculkSensorBlockName:
		return true
	}
	if isLightningRodName(name) {
		return true
	}
	if buttonNames[name] {
		return true
	}
	_, isPlate := plateInfos[name]
	return isPlate
}

// buttonNames 是全部按钮方块名（用于信号源判定与按下状态处理）。
var buttonNames = map[string]bool{
	"minecraft:acacia_button":              true,
	"minecraft:bamboo_button":              true,
	"minecraft:birch_button":               true,
	"minecraft:cherry_button":              true,
	"minecraft:crimson_button":             true,
	"minecraft:dark_oak_button":            true,
	"minecraft:jungle_button":              true,
	"minecraft:mangrove_button":            true,
	"minecraft:oak_button":                 true,
	"minecraft:pale_oak_button":            true,
	"minecraft:polished_blackstone_button": true,
	"minecraft:spruce_button":              true,
	"minecraft:stone_button":               true,
	"minecraft:warped_button":              true,
}

// isButtonName 报告方块名是否是按钮。
func isButtonName(name string) bool {
	return buttonNames[name]
}

// connectedDirection 返回拉杆/按钮从“支撑方块”指向“组件自身”的方向
// （原版 getConnectedDirection：floor=支撑在下方→up，ceiling→down，wall→facing）。
func connectedDirection(props map[string]string) string {
	switch props["face"] {
	case "floor":
		return "up"
	case "ceiling":
		return "down"
	default:
		if facing, ok := props["facing"]; ok {
			return facing
		}
		return "north"
	}
}

// wireConnectionConnected 报告红石线某方向属性是否处于连接状态。
func wireConnectionConnected(props map[string]string, dir string) bool {
	value, ok := props[dir]
	return ok && value != "none"
}

// r1607BlockOwnSignalIdx 返回方块自身沿 dirIdx 发射的信号强度（零分配快速路径）。
func (s *Server) r1607BlockOwnSignalIdx(w *world.World, pos [3]int, state uint16, dir string, dirIdx uint8) int {
	if state == world.AirBlock {
		return 0
	}
	return s.r1607BlockOwnSignalIdxTbl(w, pos, state, dir, dirIdx, r1607RedstoneTables())
}

func (s *Server) r1607BlockOwnSignalIdxTbl(w *world.World, pos [3]int, state uint16, dir string, dirIdx uint8, tbl *r1607RedstoneData) int {
	if state == world.AirBlock || int(state) >= len(tbl.entries) {
		return 0
	}
	entry := tbl.entries[state]
	switch entry.ownKind {
	case r1607SigNone:
		return 0
	case r1607SigConst:
		return int(entry.ownData)
	case r1607SigWire:
		if dirIdx == r1607DirDown {
			return 0
		}
		if dirIdx == r1607DirUp {
			return int(entry.ownData & 0x0f)
		}
		if opp := r1607OppositeDirIdx(dirIdx); opp < 4 && (entry.ownData&(1<<(4+opp))) != 0 {
			return int(entry.ownData & 0x0f)
		}
		return 0
	case r1607SigNotDir15:
		if dirIdx != entry.ownData {
			return 15
		}
		return 0
	case r1607SigOnly15:
		if dirIdx == entry.ownData {
			return 15
		}
		return 0
	case r1607SigComparator:
		if dirIdx == entry.ownData {
			return s.comparatorOutputSignal(w, pos, state)
		}
		return 0
	case r1607SigTrappedChest:
		if w != nil && s.trappedChestOpen(w.Dimension(), pos) {
			return 15
		}
		return 0
	case r1607SigSculkSensor:
		if w == nil || calibratedSculkSensorBlocksOutput(state, dir) {
			return 0
		}
		return s.sculkSensorSignal(w.Dimension(), pos)
	}
	return 0
}

// blockOwnSignal 返回方块自身沿 direction 发射的信号强度
// （原版 getSignal 中“方块行为”的部分，不含导体强充能重定向）。
func (s *Server) blockOwnSignal(w *world.World, pos [3]int, state uint16, dir string) int {
	return s.r1607BlockOwnSignalIdx(w, pos, state, dir, r1607DirFromName(dir))
}

func (s *Server) blockOwnSignalProps(w *world.World, pos [3]int, state uint16, name string, props map[string]string, dir string) int {
	switch {
	case name == wireName:
		power, _ := parseIntProp(props, "power")
		if power == 0 || dir == "down" {
			return 0
		}
		if dir == "up" {
			return power
		}
		// 水平方向：仅当线在“接收者方向”连接时供电（原版
		// getConnectionState(...).getValue(direction.getOpposite()).isConnected()）。
		if wireConnectionConnected(props, oppositeDir(dir)) {
			return power
		}
		return 0
	case name == leverName || buttonNames[name]:
		if props["powered"] == "true" {
			return 15
		}
		return 0
	case name == redstoneBlockName:
		return 15
	case name == redstoneTorchName:
		// 立式火把：lit 时除向上外全向 15（不向下方方块供电）。
		if props["lit"] == "true" && dir != "up" {
			return 15
		}
		return 0
	case name == redstoneWallTorchName:
		// 墙式火把：lit 时除附着方向（facing）外全向 15。
		if props["lit"] == "true" && dir != props["facing"] {
			return 15
		}
		return 0
	case name == repeaterName:
		if props["powered"] == "true" && dir == props["facing"] {
			return 15
		}
		return 0
	case name == comparatorName:
		if props["powered"] == "true" && dir == props["facing"] {
			return s.comparatorOutputSignal(w, pos, state)
		}
		return 0
	case name == detectorRailName:
		if props["powered"] == "true" {
			return 15
		}
		return 0
	case name == tripwireHookName:
		if props["powered"] == "true" {
			return 15
		}
		return 0
	case name == observerName:
		if props["powered"] == "true" && dir == props["facing"] {
			return 15
		}
		return 0
	case isLightningRodName(name):
		// 原版 LightningRodBlock.getSignal：powered 时不区分方向发射 15。
		if props["powered"] == "true" {
			return 15
		}
		return 0
	}
	// 压力板：向所有方向发射自身信号（原版 BasePressurePlateBlock.getSignal：
	// 轻型 powered ? 15 : 0；加权 power 属性值）。
	if info, ok := plateInfos[name]; ok {
		return plateSignalOfProps(info, props)
	}
	return 0
}

// r1607BlockDirectSignalIdx 返回方块沿 dirIdx 提供的 direct signal（零分配快速路径）。
func (s *Server) r1607BlockDirectSignalIdx(w *world.World, pos [3]int, state uint16, dirIdx uint8) int {
	if state == world.AirBlock {
		return 0
	}
	return s.r1607BlockDirectSignalIdxTbl(w, pos, state, dirIdx, r1607RedstoneTables())
}

func (s *Server) r1607BlockDirectSignalIdxTbl(w *world.World, pos [3]int, state uint16, dirIdx uint8, tbl *r1607RedstoneData) int {
	if state == world.AirBlock || int(state) >= len(tbl.entries) {
		return 0
	}
	entry := tbl.entries[state]
	switch entry.dirKind {
	case r1607DirSigNone:
		return 0
	case r1607DirSigOnly15:
		if dirIdx == entry.dirData {
			return 15
		}
		return 0
	case r1607DirSigOnlyConst:
		if dirIdx == (entry.dirData >> 4) {
			return int(entry.dirData & 0x0f)
		}
		return 0
	case r1607DirSigComparator:
		if dirIdx == entry.dirData {
			return s.comparatorOutputSignal(w, pos, state)
		}
		return 0
	}
	return 0
}

// blockDirectSignal 返回方块沿 direction 提供的 direct signal
// （原版 getDirectSignal；用于导体方块的强充能重定向）。
func (s *Server) blockDirectSignal(w *world.World, pos [3]int, state uint16, dir string) int {
	return s.r1607BlockDirectSignalIdx(w, pos, state, r1607DirFromName(dir))
}

func (s *Server) blockDirectSignalProps(w *world.World, pos [3]int, state uint16, name string, props map[string]string, dir string) int {
	switch {
	case name == redstoneTorchName || name == redstoneWallTorchName:
		// 两种火把的默认行为：direct signal 仅指向下方（点亮时）。
		if dir == "down" {
			return s.blockOwnSignalProps(w, pos, state, name, props, dir)
		}
		return 0
	case name == leverName || buttonNames[name]:
		if props["powered"] == "true" && dir == connectedDirection(props) {
			return 15
		}
		return 0
	case name == repeaterName || name == comparatorName || name == observerName:
		// 原版二极管/侦测器的 getDirectSignal 委托 getSignal。
		return s.blockOwnSignalProps(w, pos, state, name, props, dir)
	case name == tripwireHookName:
		// 原版 TripWireHookBlock.getDirectSignal：仅向 facing 方向强充能。
		if props["powered"] == "true" && dir == props["facing"] {
			return 15
		}
		return 0
	case name == detectorRailName:
		// 原版 DetectorRailBlock.getDirectSignal：powered 时仅向 UP
		// （接收者位于铁轨下方）提供 15 的强充能，即探测铁轨强充能其下方方块。
		if props["powered"] == "true" && dir == "up" {
			return 15
		}
		return 0
	}
	// 压力板：仅向上提供 direct signal（弱充能下方方块）。
	if info, ok := plateInfos[name]; ok && dir == "up" {
		return plateSignalOfProps(info, props)
	}
	return 0
}

var neighborDirOffsets6 = [6]struct {
	dx, dy, dz int
	dir        string
}{
	{1, 0, 0, "east"},
	{-1, 0, 0, "west"},
	{0, 1, 0, "up"},
	{0, -1, 0, "down"},
	{0, 0, 1, "south"},
	{0, 0, -1, "north"},
}

var r1607NeighborDirOffsets6 = [6]struct {
	dx, dy, dz int
	dir        string
	dirIdx     uint8
}{
	{1, 0, 0, "east", r1607DirEast},
	{-1, 0, 0, "west", r1607DirWest},
	{0, 1, 0, "up", r1607DirUp},
	{0, -1, 0, "down", r1607DirDown},
	{0, 0, 1, "south", r1607DirSouth},
	{0, 0, -1, "north", r1607DirNorth},
}

// directSignalTo 返回“位置 pos 作为导体方块被强充能”的强度：取六个相邻方块
// direct signal 的最大值（原版 SignalGetter.getDirectSignalTo）。
func (s *Server) directSignalTo(w *world.World, pos [3]int) int {
	if w == nil {
		return 0
	}
	return s.directSignalToTbl(w, pos, r1607RedstoneTables())
}

func (s *Server) directSignalToTbl(w *world.World, pos [3]int, tbl *r1607RedstoneData) int {
	best := 0
	entries := tbl.entries
	for _, offset := range r1607NeighborDirOffsets6 {
		ny := pos[1] + offset.dy
		if _, ok := world.SectionIndex(ny); !ok {
			continue
		}
		nx, nz := pos[0]+offset.dx, pos[2]+offset.dz
		state := w.BlockAtNoLoad(nx, ny, nz)
		if state == world.AirBlock || int(state) >= len(entries) || entries[state].dirKind == r1607DirSigNone {
			continue
		}
		if signal := s.r1607BlockDirectSignalIdxTbl(w, [3]int{nx, ny, nz}, state, offset.dirIdx, tbl); signal > best {
			best = signal
			if best >= 15 {
				return 15
			}
		}
	}
	return best
}

// r1607EmittedSignalIdx 是 emittedSignal 的方向索引快速路径。
func (s *Server) r1607EmittedSignalIdx(w *world.World, pos [3]int, dir string, dirIdx uint8) int {
	if w == nil {
		return 0
	}
	return s.r1607EmittedSignalIdxTbl(w, pos, dir, dirIdx, r1607RedstoneTables())
}

func (s *Server) r1607EmittedSignalIdxTbl(w *world.World, pos [3]int, dir string, dirIdx uint8, tbl *r1607RedstoneData) int {
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return 0
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	if state == world.AirBlock {
		return 0
	}
	own := s.r1607BlockOwnSignalIdxTbl(w, pos, state, dir, dirIdx, tbl)
	if r1607BitTest(&tbl.conductor, state) {
		if redirect := s.directSignalToTbl(w, pos, tbl); redirect > own {
			return redirect
		}
	}
	return own
}

// emittedSignal 对应原版 SignalGetter.getSignal(pos, direction)：
// 方块自身发射值与（仅导体方块的）强充能重定向取最大值。
func (s *Server) emittedSignal(w *world.World, pos [3]int, dir string) int {
	return s.r1607EmittedSignalIdx(w, pos, dir, r1607DirFromName(dir))
}

// bestNeighborSignal 对应原版 Level.getBestNeighborSignal：
// 六个相邻方块向本位置发射的信号最大值。
func (s *Server) bestNeighborSignal(w *world.World, pos [3]int) int {
	if w == nil {
		return 0
	}
	tbl := r1607RedstoneTables()
	best := 0
	for _, offset := range r1607NeighborDirOffsets6 {
		neighbor := [3]int{pos[0] + offset.dx, pos[1] + offset.dy, pos[2] + offset.dz}
		if signal := s.r1607EmittedSignalIdxTbl(w, neighbor, offset.dir, offset.dirIdx, tbl); signal > best {
			best = signal
			if best >= 15 {
				return 15
			}
		}
	}
	return best
}

// diodeInputPower 返回中继器/比较器的“背面输入”强度（原版 DiodeBlock.getInputSignal）：
// 输入方块位于 facing 方向，信号查询方向为 facing；红石线输入额外直接取其 power。
//
// 比较器在原版 ComparatorBlock.getInputSignal 中会再读输入方块的模拟输出
// （getAnalogOutputSignal）并覆盖该值；gmcs 的模拟输出读取在
// comparatorInputSignal（redstone_extra.go）中完成（hasAnalogOutputSignal /
// containerAnalogSignal），包括蛋糕与堆肥桶这类不发射红石信号的方块。
func (s *Server) diodeInputPower(w *world.World, pos [3]int, facing string) int {
	if w == nil {
		return 0
	}
	inputPos := offsetDir(pos, facing)
	signal := s.emittedSignal(w, inputPos, facing)
	if state := s.blockIfLoaded(w, inputPos); isWireState(state) {
		if power := wirePowerOf(state); power > signal {
			signal = power
		}
	}
	return signal
}

// cakeAnalogSignal 返回蛋糕的比较器模拟输出（原版
// CakeBlock.getAnalogOutputSignal：完整蛋糕 14，每吃一片 − 2，只剩一片时 2）；
// 非蛋糕状态返回 0。
func cakeAnalogSignal(state uint16) int {
	bites, ok := cakeBitesOf(state)
	if !ok {
		return 0
	}
	return (cakeMaxBites + 1 - bites) * 2
}

// blockIfLoaded 读取方块状态；坐标所在 section 未加载时返回空气。
func (s *Server) blockIfLoaded(w *world.World, pos [3]int) uint16 {
	if w == nil {
		return world.AirBlock
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return world.AirBlock
	}
	return w.BlockAtNoLoad(pos[0], pos[1], pos[2])
}

// controlInputSignal 对应原版 SignalGetter.getControlInputSignal：
// 比较器侧面输入（diodesOnly=true 时仅二极管）使用的信号。
func (s *Server) controlInputSignal(w *world.World, pos [3]int, dir string, diodesOnly bool) int {
	state := s.blockIfLoaded(w, pos)
	if state == world.AirBlock {
		return 0
	}
	tbl := r1607RedstoneTables()
	if diodesOnly {
		if r1607BitTest(&tbl.diode, state) {
			return s.r1607BlockDirectSignalIdx(w, pos, state, r1607DirFromName(dir))
		}
		return 0
	}
	if r1607BitTest(&tbl.redstoneBlock, state) {
		return 15
	}
	if r1607BitTest(&tbl.wire, state) {
		if int(state) < len(tbl.entries) && tbl.entries[state].ownKind == r1607SigWire {
			return int(tbl.entries[state].ownData & 0x0f)
		}
		return 0
	}
	if r1607BitTest(&tbl.signalSource, state) {
		return s.r1607BlockDirectSignalIdx(w, pos, state, r1607DirFromName(dir))
	}
	return 0
}

// isDiodeState 报告方块状态是否为中继器或比较器。
func isDiodeState(state uint16) bool {
	return r1607BitTest(&r1607RedstoneTables().diode, state)
}

// parseIntProp 解析属性表中的整数字符串。
func parseIntProp(props map[string]string, key string) (int, error) {
	value, ok := props[key]
	if !ok {
		return 0, strconv.ErrSyntax
	}
	return strconv.Atoi(value)
}
