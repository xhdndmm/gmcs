//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 藤蔓随机刻：minecraft:vine（VineBlock）沿实心方块的面扩散；
// minecraft:weeping_vines（向下）与 minecraft:twisting_vines（向上）是
// GrowingPlantHeadBlock 风格的生长尖端，age 上限 25，长出的那一格成为新的
// 尖端，原尖端变成对应的 *_vines_plant 本体。
//
// 已知近似（原版 1.21.11 字节码未在本仓库内核对）：
//   - VineBlock.randomTick 的 1/4 判定、随机方向与 5% 顶面延伸按原版结构实现；
//     沿同一墙面延伸、绕过拐角的分支用通用支撑面选择代替原版的具体分支；
//   - weeping_vines/twisting_vines 使用原版 GrowingPlantHeadBlock 的
//     growPerTickProbability 0.1 与 age 上限 25（与 cave_vines 相同的常量，
//     见 farming.go 文件头）。
//   - 与 cave_vines 不同，这两种藤蔓没有浆果属性，原尖端变为本体时无需
//     继承其它属性。

const (
	// vineBlockName 是普通藤蔓方块名。
	vineBlockName = "minecraft:vine"
	// weepingVinesBlockName/weepingVinesPlantBlockName 是垂泪藤尖端/本体。
	weepingVinesBlockName      = "minecraft:weeping_vines"
	weepingVinesPlantBlockName = "minecraft:weeping_vines_plant"
	// twistingVinesBlockName/twistingVinesPlantBlockName 是缠怨藤尖端/本体。
	twistingVinesBlockName      = "minecraft:twisting_vines"
	twistingVinesPlantBlockName = "minecraft:twisting_vines_plant"
	// growingVinesMaxAge 是 GrowingPlantHeadBlock 的 AGE_25 上限。
	growingVinesMaxAge = 25
	// growingVinesGrowPercent 是每次随机刻向生长方向长一格的概率（原版
	// GrowingPlantHeadBlock 的 growPerTickProbability 0.1）。
	growingVinesGrowPercent = 10
)

// vine 的 5 个面在方块状态 ID 中的位权：west=1、up=2、south=4、north=8、
// east=16；ID 顺序从“全部为 true”（区间起点）开始，每清除一个面 ID +1。
const (
	vineFaceWest uint16 = 1 << iota
	vineFaceUp
	vineFaceSouth
	vineFaceNorth
	vineFaceEast
	// vineFaceAll 是 5 个面的掩码（全部为 true 的状态）。
	vineFaceAll = vineFaceWest | vineFaceUp | vineFaceSouth | vineFaceNorth | vineFaceEast
)

// vineFaceDirection 是一个可依附方向及其面属性位。
type vineFaceDirection struct {
	dx, dy, dz int
	bit        uint16
}

// vinePlacementFaces 是藤蔓可依附的 5 个面（不含 DOWN）。
var vinePlacementFaces = [...]vineFaceDirection{
	{0, 1, 0, vineFaceUp},
	{0, 0, -1, vineFaceNorth},
	{0, 0, 1, vineFaceSouth},
	{-1, 0, 0, vineFaceWest},
	{1, 0, 0, vineFaceEast},
}

// vineHorizontalDirection 是一个水平面方向。clockwise/counterclockwise 是
// vineHorizontalDirections 中的下标（俯视时 north→east→south→west）。
type vineHorizontalDirection struct {
	dx, dz       int
	bit          uint16
	clockwise    int
	counterclock int
}

// vineHorizontalDirections 按 north、east、south、west 排列。
var vineHorizontalDirections = [...]vineHorizontalDirection{
	{0, -1, vineFaceNorth, 1, 3},
	{1, 0, vineFaceEast, 2, 0},
	{0, 1, vineFaceSouth, 3, 1},
	{-1, 0, vineFaceWest, 0, 2},
}

type vineRangeInfo struct {
	start uint16
	ok    bool
}

var (
	vineRangeOnce     sync.Once
	vineRangeCached   vineRangeInfo
	weepingRangeOnce  sync.Once
	weepingRangeInfo  vineRangeInfo
	weepingPlantID    uint16
	weepingPlantOK    bool
	twistingRangeOnce sync.Once
	twistingRangeInfo vineRangeInfo
	twistingPlantID   uint16
	twistingPlantOK   bool
)

func loadVineRange() vineRangeInfo {
	vineRangeOnce.Do(func() {
		defaultState, ok := registry.BlockStateIDs[vineBlockName]
		if !ok {
			return
		}
		r, ok := registry.BlockStateRangeOf(defaultState)
		if !ok || r.Name != vineBlockName || r.End-r.Start != 31 {
			return
		}
		vineRangeCached = vineRangeInfo{start: r.Start, ok: true}
	})
	return vineRangeCached
}

func loadGrowingVineInfo(headName string) (vineRangeInfo, uint16, bool) {
	switch headName {
	case weepingVinesBlockName:
		weepingRangeOnce.Do(func() {
			if defaultState, ok := registry.BlockStateIDs[weepingVinesBlockName]; ok {
				if r, ok := registry.BlockStateRangeOf(defaultState); ok && r.Name == weepingVinesBlockName && int(r.End-r.Start) == growingVinesMaxAge {
					weepingRangeInfo = vineRangeInfo{start: r.Start, ok: true}
				}
			}
			weepingPlantID, weepingPlantOK = registry.BlockStateIDs[weepingVinesPlantBlockName]
		})
		return weepingRangeInfo, weepingPlantID, weepingPlantOK
	case twistingVinesBlockName:
		twistingRangeOnce.Do(func() {
			if defaultState, ok := registry.BlockStateIDs[twistingVinesBlockName]; ok {
				if r, ok := registry.BlockStateRangeOf(defaultState); ok && r.Name == twistingVinesBlockName && int(r.End-r.Start) == growingVinesMaxAge {
					twistingRangeInfo = vineRangeInfo{start: r.Start, ok: true}
				}
			}
			twistingPlantID, twistingPlantOK = registry.BlockStateIDs[twistingVinesPlantBlockName]
		})
		return twistingRangeInfo, twistingPlantID, twistingPlantOK
	}
	return vineRangeInfo{}, 0, false
}

// vineStateMask 返回 minecraft:vine 状态的 5 个面掩码。
func vineStateMask(state uint16) (uint16, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	info := loadVineRange()
	if !info.ok || state < info.start || state > info.start+31 {
		return 0, false
	}
	return uint16(31) - (state - info.start), true
}

// vineStateWithMask 返回 minecraft:vine 指定面掩码的状态。
func vineStateWithMask(mask uint16) (uint16, bool) {
	if mask == 0 || mask&^uint16(vineFaceAll) != 0 {
		return 0, false
	}
	info := loadVineRange()
	if !info.ok {
		return 0, false
	}
	return info.start + (uint16(vineFaceAll) - mask), true
}

// vinePlacementMask 返回 (x,y,z) 上一格新藤蔓可依附的全部面：每个面都要求
// 对应方向的方块能支撑藤蔓（见 vineSupport）。
func vinePlacementMask(w *world.World, x, y, z int) uint16 {
	if w == nil {
		return 0
	}
	var mask uint16
	for _, face := range vinePlacementFaces {
		ny := y + face.dy
		if _, ok := world.SectionIndex(ny); !ok {
			continue
		}
		if vineSupport(w.BlockAtNoLoad(x+face.dx, ny, z+face.dz)) {
			mask |= face.bit
		}
	}
	return mask
}

// placeVine 在 (x,y,z) 放置指定面掩码的藤蔓，并登记随机刻、广播方块更新。
func (s *Server) placeVine(w *world.World, dim world.Dimension, x, y, z int, mask uint16) bool {
	next, ok := vineStateWithMask(mask)
	if !ok || !w.SetBlockLoaded(x, y, z, next) {
		return false
	}
	s.registerCrop(dim, x, y, z)
	s.broadcastBlockUpdate(dim, x, y, z, int32(next))
	return true
}

// tickVineAt 对单个已登记的 minecraft:vine 位置执行一次随机刻
// （原版 VineBlock.randomTick 的近似实现）：
//   - 1/4 判定后按 Direction.values() 的顺序随机取一个方向（DOWN 没有藤蔓面，
//     不参与扩散）；
//   - 水平方向：目标面尚未连接时，目标格是实心方块则给当前藤蔓补上该面；
//     目标格是空气则尝试把新藤蔓贴在目标格的侧墙、拐角或 5% 概率的顶面；
//   - UP：5% 概率在正上方空气格长出一格有支撑的藤蔓。
func (s *Server) tickVineAt(w *world.World, key containerKey, state uint16) {
	if !s.rules.spreadVinesEnabled() {
		return
	}
	mask, ok := vineStateMask(state)
	if !ok || s.nextInt(4) != 0 {
		return
	}
	switch s.nextInt(6) {
	case 0: // DOWN：藤蔓没有 DOWN 面属性。
		return
	case 1: // UP
		s.growVineUpward(w, key)
	case 2: // NORTH
		s.spreadVineHorizontal(w, key, mask, vineHorizontalDirections[0])
	case 3: // SOUTH
		s.spreadVineHorizontal(w, key, mask, vineHorizontalDirections[2])
	case 4: // WEST
		s.spreadVineHorizontal(w, key, mask, vineHorizontalDirections[3])
	case 5: // EAST
		s.spreadVineHorizontal(w, key, mask, vineHorizontalDirections[1])
	}
}

// spreadVineHorizontal 处理 VineBlock.randomTick 的一个水平方向。
func (s *Server) spreadVineHorizontal(w *world.World, key containerKey, mask uint16, dir vineHorizontalDirection) {
	if w == nil || mask&dir.bit != 0 {
		return // 该面已经存在，原版不会在同一方向重复扩散。
	}
	tx, ty, tz := key.x+dir.dx, key.y, key.z+dir.dz
	if _, ok := world.SectionIndex(ty); !ok {
		return
	}
	target := w.BlockAtNoLoad(tx, ty, tz)
	if target != world.AirBlock {
		if !vineSupport(target) {
			return
		}
		// 目标格是实心方块：给当前藤蔓补上朝它的面。
		if next, ok := vineStateWithMask(mask | dir.bit); ok &&
			w.SetBlockLoaded(key.x, key.y, key.z, next) {
			s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
		}
		return
	}
	// 目标格是空气：优先把新藤蔓贴在目标格侧面与当前藤蔓相同的墙面上。
	clockwise := vineHorizontalDirections[dir.clockwise]
	counterclockwise := vineHorizontalDirections[dir.counterclock]
	if mask&counterclockwise.bit != 0 &&
		vineSupport(w.BlockAtNoLoad(tx+counterclockwise.dx, ty, tz+counterclockwise.dz)) {
		s.placeVine(w, key.dim, tx, ty, tz, counterclockwise.bit)
		return
	}
	if mask&clockwise.bit != 0 &&
		vineSupport(w.BlockAtNoLoad(tx+clockwise.dx, ty, tz+clockwise.dz)) {
		s.placeVine(w, key.dim, tx, ty, tz, clockwise.bit)
		return
	}
	// 绕过拐角：在目标格的侧向空气格放置一个可依附的新藤蔓。
	for _, side := range [2]vineHorizontalDirection{counterclockwise, clockwise} {
		if mask&side.bit == 0 {
			continue
		}
		sx, sz := tx+side.dx, tz+side.dz
		if w.BlockAtNoLoad(sx, ty, sz) != world.AirBlock {
			continue
		}
		if sideMask := vinePlacementMask(w, sx, ty, sz); sideMask != 0 {
			s.placeVine(w, key.dim, sx, ty, sz, sideMask)
			return
		}
	}
	// 原版兜底：5% 概率在目标格长出贴在顶面的藤蔓。
	if _, ok := world.SectionIndex(ty + 1); ok && s.nextInt(100) < 5 && vineSupport(w.BlockAtNoLoad(tx, ty+1, tz)) {
		s.placeVine(w, key.dim, tx, ty, tz, vineFaceUp)
	}
}

// growVineUpward 以 5% 概率在藤蔓正上方的空气格长出一格（原版
// VineBlock.randomTick 的 UP 分支）。新藤蔓必须有至少一个可依附的面。
func (s *Server) growVineUpward(w *world.World, key containerKey) {
	ny := key.y + 1
	if _, ok := world.SectionIndex(ny); !ok || w.BlockAtNoLoad(key.x, ny, key.z) != world.AirBlock {
		return
	}
	if s.nextInt(100) >= 5 {
		return
	}
	mask := vinePlacementMask(w, key.x, ny, key.z)
	if mask == 0 {
		return
	}
	s.placeVine(w, key.dim, key.x, ny, key.z, mask)
}

// growingVinesAgeOf 返回 weeping_vines/twisting_vines 尖端的 age。
func growingVinesAgeOf(state uint16, headName string) (int, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	info, _, _ := loadGrowingVineInfo(headName)
	if !info.ok || state < info.start || state > info.start+growingVinesMaxAge {
		return 0, false
	}
	return int(state - info.start), true
}

// growingVinesStateWithAge 返回 weeping_vines/twisting_vines 指定 age 的状态。
func growingVinesStateWithAge(headName string, age int) (uint16, bool) {
	if age < 0 || age > growingVinesMaxAge {
		return 0, false
	}
	info, _, _ := loadGrowingVineInfo(headName)
	if !info.ok {
		return 0, false
	}
	return info.start + uint16(age), true
}

// tickWeepingVinesAt 对垂泪藤尖端执行一次随机刻（向下生长）。
func (s *Server) tickWeepingVinesAt(w *world.World, key containerKey, state uint16) {
	s.tickGrowingVinesAt(w, key, state, weepingVinesBlockName, weepingVinesPlantBlockName, -1)
}

// tickTwistingVinesAt 对缠怨藤尖端执行一次随机刻（向上生长）。
func (s *Server) tickTwistingVinesAt(w *world.World, key containerKey, state uint16) {
	s.tickGrowingVinesAt(w, key, state, twistingVinesBlockName, twistingVinesPlantBlockName, 1)
}

// tickGrowingVinesAt 实现原版 GrowingPlantHeadBlock.randomTick 的共用部分：
// age < 25 且 10% 概率时，沿 dy（-1 向下、+1 向上）在空气格长出一格
// age+1 的新尖端，原尖端变为对应的 *_vines_plant 本体。
func (s *Server) tickGrowingVinesAt(w *world.World, key containerKey, state uint16,
	headName, bodyName string, dy int) {
	age, ok := growingVinesAgeOf(state, headName)
	if !ok || age >= growingVinesMaxAge || s.nextInt(100) >= growingVinesGrowPercent {
		return
	}
	ny := key.y + dy
	if _, ok := world.SectionIndex(ny); !ok {
		return
	}
	if w.BlockAtNoLoad(key.x, ny, key.z) != world.AirBlock {
		return
	}
	info, body, bodyOK := loadGrowingVineInfo(headName)
	if !info.ok || !bodyOK {
		return
	}
	head := info.start + uint16(age+1)
	if !w.SetBlockLoaded(key.x, ny, key.z, head) {
		return
	}
	s.registerCrop(key.dim, key.x, ny, key.z)
	s.broadcastBlockUpdate(key.dim, key.x, ny, key.z, int32(head))
	if w.SetBlockLoaded(key.x, key.y, key.z, body) {
		s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(body))
	}
}
