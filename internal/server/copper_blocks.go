//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铜方块家族的方块状态辅助：铜栏杆（*_copper_bars 的 8 个氧化/打蜡变体）、
// 铜灯笼（8 个变体）与铜火把/墙式铜火把。
//
// 状态布局来自 1.21.11 reports/blocks.json（方块状态属性按名称排序，最后一项
// 变化最快；布尔属性 true 排在 false 前面）：
//   - 铜栏杆：east × north × south × waterlogged × west，共 32 个状态。
//     copper_bars 占 7789–7820，默认状态（全部 false、waterlogged=false）是
//     7820；因此状态 ID = 区间起点 + east/north/south/waterlogged/west 的
//     位组合（true 为 0、false 为该属性的位权）。
//   - 铜灯笼：hanging × waterlogged，共 4 个状态。copper_lantern 占
//     20643–20646，默认状态（hanging=false、waterlogged=false）是 20646。
//   - 铜火把：copper_torch 只有 1 个状态（6810），copper_wall_torch 按
//     facing=north/south/west/east 占 6811–6814。
//
// 未验证/已知限制：
//   - 1.21.11 的铜火把没有 waterlogged 属性（状态区间只有 1 + 4 个状态，
//     block_waterlogged 表也没有对应湿态），因此“含水放置”无法保留水源；
//     放置到水中时水被铜火把替换，与原版该方块的状态定义一致。
//   - 铜栏杆的“实心”判定沿用 faceSturdy（完整面碰撞形状），未与
//     CrossCollisionBlock.isExceptionForConnection 的例外表逐项对拍；相邻
//     栏杆按 minecraft:bars 方块标签识别，已覆盖铁栏杆与全部铜栏杆变体。
//     铁栏杆一侧的状态刷新只处理 bars 标签成员，玻璃板互连仍沿用本批之前
//     的放置/更新语义。
//   - 铜灯笼侧向点击时先在下方找支撑（hanging=false），否则尝试上方悬吊；
//     原版 LanternBlock.getStateForPlacement 的精确侧向回退未逐行核对。

const (
	copperTorchName     = "minecraft:copper_torch"
	copperWallTorchName = "minecraft:copper_wall_torch"
	// copperBarsStateCount 是单个铜栏杆方块的状态数（4 个连接位 + 含水）。
	copperBarsStateCount = 32
	// copperLanternStateCount 是单个铜灯笼方块的状态数（悬挂 + 含水）。
	copperLanternStateCount = 4
)

// copperBarsBlockNames 是全部铜栏杆变体（氧化等级 × 是否打蜡）。
var copperBarsBlockNames = [...]string{
	"minecraft:copper_bars",
	"minecraft:exposed_copper_bars",
	"minecraft:oxidized_copper_bars",
	"minecraft:waxed_copper_bars",
	"minecraft:waxed_exposed_copper_bars",
	"minecraft:waxed_oxidized_copper_bars",
	"minecraft:waxed_weathered_copper_bars",
	"minecraft:weathered_copper_bars",
}

// copperLanternBlockNames 是全部铜灯笼变体。铜灯笼与铜栏杆共享氧化/打蜡
// 命名；基础变体 minecraft:copper_lantern 是目前唯一有对应物品的形态。
var copperLanternBlockNames = [...]string{
	"minecraft:copper_lantern",
	"minecraft:exposed_copper_lantern",
	"minecraft:oxidized_copper_lantern",
	"minecraft:waxed_copper_lantern",
	"minecraft:waxed_exposed_copper_lantern",
	"minecraft:waxed_oxidized_copper_lantern",
	"minecraft:waxed_weathered_copper_lantern",
	"minecraft:weathered_copper_lantern",
}

var copperBarsNameSet = buildNameSet(copperBarsBlockNames[:])
var copperLanternNameSet = buildNameSet(copperLanternBlockNames[:])

type r1705BarsPaneEntry struct {
	mask        int
	waterlogged bool
	dryStates   [16]uint16
	wlStates    [16]uint16
	hasWL       bool
}

type r1705CopperTableData struct {
	barsByName    map[string]registry.BlockStateRange
	barsRanges    []registry.BlockStateRange
	barsMin       uint16
	barsMax       uint16
	lanternByName map[string]registry.BlockStateRange
	lanternRanges []registry.BlockStateRange
	lanternMin    uint16
	lanternMax    uint16
	wallTorch     registry.BlockStateRange
	wallTorchOK   bool
	barsPanes     map[uint16]r1705BarsPaneEntry
}

var r1705CopperTables = sync.OnceValue(func() r1705CopperTableData {
	d := r1705CopperTableData{
		barsByName:    make(map[string]registry.BlockStateRange, len(copperBarsBlockNames)),
		barsRanges:    make([]registry.BlockStateRange, 0, len(copperBarsBlockNames)),
		barsMin:       ^uint16(0),
		lanternByName: make(map[string]registry.BlockStateRange, len(copperLanternBlockNames)),
		lanternRanges: make([]registry.BlockStateRange, 0, len(copperLanternBlockNames)),
		lanternMin:    ^uint16(0),
		barsPanes:     make(map[uint16]r1705BarsPaneEntry),
	}
	for _, name := range copperBarsBlockNames {
		if r, ok := copperBlockStateRange(name, copperBarsStateCount); ok {
			d.barsByName[name] = r
			d.barsRanges = append(d.barsRanges, r)
			if r.Start < d.barsMin {
				d.barsMin = r.Start
			}
			if r.End > d.barsMax {
				d.barsMax = r.End
			}
		}
	}
	for _, name := range copperLanternBlockNames {
		if r, ok := copperBlockStateRange(name, copperLanternStateCount); ok {
			d.lanternByName[name] = r
			d.lanternRanges = append(d.lanternRanges, r)
			if r.Start < d.lanternMin {
				d.lanternMin = r.Start
			}
			if r.End > d.lanternMax {
				d.lanternMax = r.End
			}
		}
	}
	if r, ok := copperBlockStateRange(copperWallTorchName, 4); ok {
		d.wallTorch = r
		d.wallTorchOK = true
	}
	for _, table := range registry.PlacementPanes {
		if len(table) < 16 {
			continue
		}
		var dryStates, wlStates [16]uint16
		isBars := false
		for mask := 0; mask < 16; mask++ {
			st := table[mask]
			dryStates[mask] = st
			if registry.BlockTagContains("minecraft:bars", st) {
				isBars = true
			}
			if wl, ok := registry.WaterloggedState(st, true); ok {
				wlStates[mask] = wl
			}
		}
		if !isBars {
			continue
		}
		for mask := 0; mask < 16; mask++ {
			st := dryStates[mask]
			if st != 0 {
				d.barsPanes[st] = r1705BarsPaneEntry{
					mask:        mask,
					waterlogged: false,
					dryStates:   dryStates,
					wlStates:    wlStates,
					hasWL:       wlStates[mask] != 0,
				}
			}
			wl := wlStates[mask]
			if wl != 0 && wl != st {
				d.barsPanes[wl] = r1705BarsPaneEntry{
					mask:        mask,
					waterlogged: true,
					dryStates:   dryStates,
					wlStates:    wlStates,
					hasWL:       true,
				}
			}
		}
	}
	return d
})

// buildNameSet 把方块名列表转成交互热路径使用的集合。
func buildNameSet(names []string) map[string]struct{} {
	set := make(map[string]struct{}, len(names))
	for _, name := range names {
		set[name] = struct{}{}
	}
	return set
}

// isCopperBarsName 报告方块名是否为任一种铜栏杆。
func isCopperBarsName(name string) bool {
	_, ok := copperBarsNameSet[name]
	return ok
}

// isCopperLanternName 报告方块名是否为任一种铜灯笼。
func isCopperLanternName(name string) bool {
	_, ok := copperLanternNameSet[name]
	return ok
}

// copperBlockStateRange 返回方块名对应的连续状态区间，并校验区间长度。
func copperBlockStateRange(name string, count int) (registry.BlockStateRange, bool) {
	def, ok := registry.BlockStateIDs[name]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(def)
	if !ok || r.Name != name || int(r.End-r.Start)+1 != count {
		return registry.BlockStateRange{}, false
	}
	return r, true
}

// copperBarsLink 是铜栏杆四个水平方向的连接状态。
type copperBarsLink struct {
	east  bool
	north bool
	south bool
	west  bool
}

// copperBarsStateInfo 是铜栏杆方块状态解码出的属性。
type copperBarsStateInfo struct {
	name        string
	link        copperBarsLink
	waterlogged bool
}

// copperBarsState 按连接状态与含水状态构造铜栏杆方块状态。
func copperBarsState(name string, link copperBarsLink, waterlogged bool) (uint16, bool) {
	r, ok := r1705CopperTables().barsByName[name]
	if !ok {
		return 0, false
	}
	index := 0
	if !link.east {
		index |= 16
	}
	if !link.north {
		index |= 8
	}
	if !link.south {
		index |= 4
	}
	if !waterlogged {
		index |= 2
	}
	if !link.west {
		index |= 1
	}
	return r.Start + uint16(index), true
}

// copperBarsStateOf 解码铜栏杆方块状态；其它方块返回 false。
func copperBarsStateOf(state uint16) (copperBarsStateInfo, bool) {
	if state == world.AirBlock {
		return copperBarsStateInfo{}, false
	}
	t := r1705CopperTables()
	if state < t.barsMin || state > t.barsMax {
		return copperBarsStateInfo{}, false
	}
	for _, r := range t.barsRanges {
		if state >= r.Start && state <= r.End {
			offset := int(state - r.Start)
			return copperBarsStateInfo{
				name: r.Name,
				link: copperBarsLink{
					east:  offset&16 == 0,
					north: offset&8 == 0,
					south: offset&4 == 0,
					west:  offset&1 == 0,
				},
				waterlogged: offset&2 == 0,
			}, true
		}
	}
	return copperBarsStateInfo{}, false
}

// barsConnectsTo 报告栏杆在 dir 方向是否连接：相邻栏杆（minecraft:bars
// 标签中的铁栏杆/全部铜栏杆变体）或该方向面完整的方块。对照原版
// IronBarsBlock.canConnect 的“同类栏杆或实心面”规则；isExceptionForConnection
// 的例外表仍沿用 faceSturdy 近似。
func (s *Server) barsConnectsTo(w *world.World, pos [3]int, dir string) bool {
	if w == nil {
		return false
	}
	neighbor := offsetDir(pos, dir)
	if _, ok := world.SectionIndex(neighbor[1]); !ok || !w.ChunkLoaded(neighbor[0], neighbor[2]) {
		return false
	}
	state := w.BlockAtNoLoad(neighbor[0], neighbor[1], neighbor[2])
	if registry.BlockTagContains("minecraft:bars", state) {
		return true
	}
	return s.faceSturdy(state, oppositeDir(dir))
}

// copperBarsLinkAt 按指定位置的邻居计算铜栏杆连接状态。
func (s *Server) copperBarsLinkAt(w *world.World, pos [3]int) copperBarsLink {
	return copperBarsLink{
		east:  s.barsConnectsTo(w, pos, "east"),
		north: s.barsConnectsTo(w, pos, "north"),
		south: s.barsConnectsTo(w, pos, "south"),
		west:  s.barsConnectsTo(w, pos, "west"),
	}
}

// copperBarsPlacementState 返回放置铜栏杆时应使用的状态：连接状态取目标位置
// 的邻居，含水状态由 blocks.go 的通用放置逻辑在检测到水源后补上。
func (s *Server) copperBarsPlacementState(w *world.World, name string, pos [3]int) (uint16, bool) {
	return copperBarsState(name, s.copperBarsLinkAt(w, pos), false)
}

// refreshBarsAt 重算某格栏杆的连接状态并广播：铜栏杆使用 32 态布局；
// 铁栏杆等 bars 标签中的玻璃板式栏杆用 registry.PaneState。两者都保留
// waterlogged。非栏杆方块快速返回。
func (s *Server) refreshBarsAt(dim world.Dimension, w *world.World, pos [3]int) {
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	if info, ok := copperBarsStateOf(state); ok {
		link := s.copperBarsLinkAt(w, pos)
		if link == info.link {
			return
		}
		next, ok := copperBarsState(info.name, link, info.waterlogged)
		if !ok {
			return
		}
		if w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
			s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
		}
		return
	}
	entry, ok := r1705CopperTables().barsPanes[state]
	if !ok {
		return
	}
	link := s.copperBarsLinkAt(w, pos)
	mask := barsLinkMask(link)
	if entry.mask == mask {
		return
	}
	next := entry.dryStates[mask]
	if entry.waterlogged {
		next = entry.wlStates[mask]
	}
	if next == 0 {
		return
	}
	if w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	}
}

// paneBarsMask 解码铁栏杆等 PlacementPanes 状态的连接 mask（north=1、east=2、
// south=4、west=8）与 waterlogged。
func paneBarsMask(name string, state uint16) (mask int, waterlogged, ok bool) {
	table, exists := registry.PlacementPanes[name]
	if !exists {
		return 0, false, false
	}
	waterlogged = registry.BlockStateWaterlogged(state)
	base := state
	if waterlogged {
		dry, paired := registry.WaterloggedState(state, false)
		if !paired {
			return 0, false, false
		}
		base = dry
	}
	for candidateMask, candidate := range table {
		if candidate == base {
			return candidateMask, waterlogged, true
		}
	}
	return 0, false, false
}

// barsLinkMask 把铜栏杆连接结构转成 PlacementPanes 的 mask 位顺序。
func barsLinkMask(link copperBarsLink) int {
	mask := 0
	if link.north {
		mask |= 1
	}
	if link.east {
		mask |= 2
	}
	if link.south {
		mask |= 4
	}
	if link.west {
		mask |= 8
	}
	return mask
}

// paneBoolText 返回方块属性文本。
func paneBoolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// updateCopperBarsAround 在 (x, y, z) 变化后重算该格与水平相邻的栏杆连接。
// 包含目标格本身，便于 /setblock 等直接写入世界后也按邻居补全连接；
// 铜栏杆与铁栏杆共用 minecraft:bars 标签的连接规则，因此两侧都会更新。
func (s *Server) updateCopperBarsAround(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	pos := [3]int{x, y, z}
	s.refreshBarsAt(dim, w, pos)
	for _, dir := range [4]string{"north", "south", "west", "east"} {
		s.refreshBarsAt(dim, w, offsetDir(pos, dir))
	}
}

// copperLanternStateInfo 是铜灯笼方块状态解码出的属性。
type copperLanternStateInfo struct {
	name        string
	hanging     bool
	waterlogged bool
}

// copperLanternState 按悬挂与含水状态构造铜灯笼方块状态。
func copperLanternState(name string, hanging, waterlogged bool) (uint16, bool) {
	r, ok := r1705CopperTables().lanternByName[name]
	if !ok {
		return 0, false
	}
	index := 0
	if !hanging {
		index |= 2
	}
	if !waterlogged {
		index |= 1
	}
	return r.Start + uint16(index), true
}

// copperLanternStateOf 解码铜灯笼方块状态；其它方块返回 false。
func copperLanternStateOf(state uint16) (copperLanternStateInfo, bool) {
	if state == world.AirBlock {
		return copperLanternStateInfo{}, false
	}
	t := r1705CopperTables()
	if state < t.lanternMin || state > t.lanternMax {
		return copperLanternStateInfo{}, false
	}
	for _, r := range t.lanternRanges {
		if state >= r.Start && state <= r.End {
			offset := int(state - r.Start)
			return copperLanternStateInfo{
				name:        r.Name,
				hanging:     offset&2 == 0,
				waterlogged: offset&1 == 0,
			}, true
		}
	}
	return copperLanternStateInfo{}, false
}

// copperLanternSupported 报告铜灯笼在指定悬挂状态下是否有支撑：悬挂时要求
// 上方方块底面完整，落地时要求下方方块顶面完整。
func (s *Server) copperLanternSupported(w *world.World, pos [3]int, hanging bool) bool {
	if w == nil {
		return false
	}
	supportY := pos[1] - 1
	face := "up"
	if hanging {
		supportY = pos[1] + 1
		face = "down"
	}
	if _, ok := world.SectionIndex(supportY); !ok {
		return false
	}
	if !w.ChunkLoaded(pos[0], pos[2]) {
		return false
	}
	return s.faceSturdy(w.BlockAtNoLoad(pos[0], supportY, pos[2]), face)
}

// copperLanternPlacementState 返回放置铜灯笼时的 hanging 状态：点击底面
// 悬吊、点击顶面落地；点击侧面时优先落地，其次悬吊。两种支撑都不存在时
// 返回 ok=false（调用方放弃放置，不消耗物品）。
func (s *Server) copperLanternPlacementState(w *world.World, name string, pos [3]int, use protocol.UseItemOn) (uint16, bool) {
	hanging := false
	switch use.Direction {
	case 0: // 点击底面：挂在上方
		hanging = true
	case 1: // 点击顶面：落在地上
		hanging = false
	default:
		if !s.copperLanternSupported(w, pos, false) {
			if !s.copperLanternSupported(w, pos, true) {
				return 0, false
			}
			hanging = true
		}
	}
	if !s.copperLanternSupported(w, pos, hanging) {
		return 0, false
	}
	return copperLanternState(name, hanging, false)
}

// copperWallTorchStateForFacing 构造墙式铜火把状态（facing 指向支撑方块）。
func copperWallTorchStateForFacing(facing string) (uint16, bool) {
	t := r1705CopperTables()
	if !t.wallTorchOK {
		return 0, false
	}
	index := horizontalFacingIndex(facing)
	if horizontalFacings[index] != facing {
		return 0, false
	}
	return t.wallTorch.Start + uint16(index), true
}

// copperWallTorchFacingOf 解码墙式铜火把的 facing。
func copperWallTorchFacingOf(state uint16) (string, bool) {
	if state == world.AirBlock {
		return "", false
	}
	t := r1705CopperTables()
	if !t.wallTorchOK || state < t.wallTorch.Start || state > t.wallTorch.End {
		return "", false
	}
	return horizontalFacings[state-t.wallTorch.Start], true
}
