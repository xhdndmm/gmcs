//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// mobPathMode 选择三维寻路节点判定种类（地面洞穴/水体/飞行/Allay 空气）。
type mobPathMode uint8

const (
	mobPathModeGround3D mobPathMode = iota + 1
	mobPathModeWater
	mobPathModeFlying
	mobPathModeAllay
)

// pathType 对应原版 1.21.11 net.minecraft.world.level.pathfinder.PathType 枚举。
type pathType uint8

const (
	pathTypeBlocked pathType = iota
	pathTypeOpen
	pathTypeWalkable
	pathTypeWalkableDoor
	pathTypeTrapdoor
	pathTypePowderSnow
	pathTypeDangerPowderSnow
	pathTypeFence
	pathTypeLava
	pathTypeWater
	pathTypeWaterBorder
	pathTypeRail
	pathTypeUnpassableRail
	pathTypeDangerFire
	pathTypeDamageFire
	pathTypeDangerOther
	pathTypeDamageOther
	pathTypeDoorOpen
	pathTypeDoorWoodClosed
	pathTypeDoorIronClosed
	pathTypeBreach
	pathTypeLeaves
	pathTypeStickyHoney
	pathTypeCocoa
	pathTypeDamageCautious
	pathTypeDangerTrapdoor
)

const (
	r1706PathTypeMask     uint8 = 0x1F
	r1706PathMalusShift   uint8 = 5
	r1706PathMalusMask    uint8 = 0x03
	r1706PathFlagCollides uint8 = 1 << 7
)

var (
	r1706PathStateOnce sync.Once
	// r1706PathStateTable packs per-block-state metadata into one byte:
	// bits 0..4: pathType (0..25)
	// bits 5..6: malusCode (0=0, 1=0.5, 2=8, 3=16)
	// bit 7: collides (registry.BlockStateCollides)
	r1706PathStateTable [registry.BlockLightStateCount]uint8

	r1706PathMalusValues = [4]float64{0, 0.5, 8, 16}

	r1706PathTypeDefaultMalus = [pathTypeDangerTrapdoor + 1]float64{
		pathTypeBlocked:          -1,
		pathTypeFence:            -1,
		pathTypeLava:             -1,
		pathTypeUnpassableRail:   -1,
		pathTypeDoorWoodClosed:   -1,
		pathTypeDoorIronClosed:   -1,
		pathTypeLeaves:           -1,
		pathTypePowderSnow:       -1,
		pathTypeDamageOther:      -1,
		pathTypeWater:            8,
		pathTypeWaterBorder:      8,
		pathTypeDangerFire:       8,
		pathTypeDangerOther:      8,
		pathTypeStickyHoney:      8,
		pathTypeDamageFire:       16,
		pathTypeBreach:           4,
		pathTypeOpen:             0,
		pathTypeWalkable:         0,
		pathTypeWalkableDoor:     0,
		pathTypeTrapdoor:         0,
		pathTypeDangerPowderSnow: 0,
		pathTypeRail:             0,
		pathTypeDoorOpen:         0,
		pathTypeCocoa:            0,
		pathTypeDamageCautious:   0,
		pathTypeDangerTrapdoor:   0,
	}

	r1706FlyPathTypeMap = [pathTypeDangerTrapdoor + 1]uint8{
		pathTypeLeaves:      uint8(pathTypeOpen) + 1,
		pathTypeOpen:        uint8(pathTypeOpen) + 1,
		pathTypeRail:        uint8(pathTypeOpen) + 1,
		pathTypeCocoa:       uint8(pathTypeOpen) + 1,
		pathTypeLava:        uint8(pathTypeDamageFire) + 1,
		pathTypeDamageFire:  uint8(pathTypeDamageFire) + 1,
		pathTypeWater:       uint8(pathTypeWater) + 1,
		pathTypeDamageOther: uint8(pathTypeDamageOther) + 1,
		pathTypePowderSnow:  uint8(pathTypePowderSnow) + 1,
		pathTypeStickyHoney: uint8(pathTypeStickyHoney) + 1,
	}
)

func r1706ComputeWalkPathTypeSlow(state uint16) pathType {
	if state == world.AirBlock {
		return pathTypeOpen
	}
	if registry.IsWaterState(state) {
		return pathTypeWater
	}
	if registry.IsLavaState(state) {
		return pathTypeLava
	}
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return pathTypeOpen
	}
	switch name {
	case "minecraft:fire", "minecraft:soul_fire", "minecraft:campfire", "minecraft:soul_campfire", "minecraft:magma_block":
		return pathTypeDamageFire
	case "minecraft:cactus", "minecraft:wither_rose", "minecraft:pointed_dripstone":
		return pathTypeDamageOther
	case "minecraft:sweet_berry_bush":
		return pathTypeDamageOther
	case "minecraft:powder_snow":
		return pathTypePowderSnow
	case "minecraft:honey_block":
		return pathTypeStickyHoney
	case "minecraft:cocoa":
		return pathTypeCocoa
	case "minecraft:cobweb":
		return pathTypeBlocked
	}
	if strings.HasSuffix(name, "_leaves") {
		return pathTypeLeaves
	}
	if strings.HasSuffix(name, "_rail") || name == "minecraft:rail" {
		return pathTypeRail
	}
	if strings.HasSuffix(name, "_trapdoor") {
		return pathTypeTrapdoor
	}
	if strings.HasSuffix(name, "_fence") || strings.HasSuffix(name, "_wall") {
		return pathTypeFence
	}
	if strings.HasSuffix(name, "_fence_gate") {
		if fenceGateIsOpenState(name, state) {
			return pathTypeDoorOpen
		}
		return pathTypeFence
	}
	if _, isDoor := registry.PlacementDoors[name]; isDoor {
		if doorIsOpenState(name, state) {
			return pathTypeDoorOpen
		}
		if isIronDoorName(name) {
			return pathTypeDoorIronClosed
		}
		return pathTypeDoorWoodClosed
	}
	if !registry.BlockStateCollides(state) {
		return pathTypeOpen
	}
	return pathTypeBlocked
}

func r1706ComputeMalusCodeSlow(state uint16) uint8 {
	if state == world.AirBlock {
		return 0
	}
	if registry.IsWaterState(state) {
		return 2 // 8
	}
	if registry.IsLavaState(state) {
		return 3 // 16
	}
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 0
	}
	switch name {
	case "minecraft:fire", "minecraft:soul_fire", "minecraft:campfire", "minecraft:soul_campfire":
		return 3 // 16
	case "minecraft:cactus", "minecraft:wither_rose", "minecraft:pointed_dripstone":
		return 3 // 16
	case "minecraft:sweet_berry_bush", "minecraft:powder_snow", "minecraft:cobweb", "minecraft:honey_block":
		return 2 // 8
	case "minecraft:soul_sand", "minecraft:soul_soil", "minecraft:magma_block":
		return 1 // 0.5
	}
	return 0
}

func r1706InitPathStateTable() {
	r1706PathStateOnce.Do(func() {
		for i := 0; i < len(r1706PathStateTable); i++ {
			st := uint16(i)
			pt := uint8(r1706ComputeWalkPathTypeSlow(st)) & r1706PathTypeMask
			mc := r1706ComputeMalusCodeSlow(st) & r1706PathMalusMask
			entry := pt | (mc << r1706PathMalusShift)
			if st != world.AirBlock && registry.BlockStateCollides(st) {
				entry |= r1706PathFlagCollides
			}
			r1706PathStateTable[i] = entry
		}
	})
}

func r1706PathStateEntry(state uint16) uint8 {
	if state == world.AirBlock {
		return uint8(pathTypeOpen)
	}
	r1706InitPathStateTable()
	if int(state) >= len(r1706PathStateTable) {
		return uint8(pathTypeOpen)
	}
	return r1706PathStateTable[state]
}

// pathTypeDefaultMalus 返回原版 PathType.getMalus() 的默认代价值（< 0 表示不可通行）。
func pathTypeDefaultMalus(pt pathType) float64 {
	if int(pt) >= len(r1706PathTypeDefaultMalus) {
		return 0
	}
	return r1706PathTypeDefaultMalus[pt]
}

// walkPathTypeFromState 对应原版 WalkNodeEvaluator.getPathTypeFromState：
// 将单个方块状态映射为 PathType。
func walkPathTypeFromState(state uint16) pathType {
	return pathType(r1706PathStateEntry(state) & r1706PathTypeMask)
}

// walkPathTypeIsDangerFire 判断邻居方块是否触发 DANGER_FIRE（火/灵魂火/营火/岩浆/岩浆块）。
func walkPathTypeIsDangerFire(state uint16) bool {
	pt := pathType(r1706PathStateEntry(state) & r1706PathTypeMask)
	return pt == pathTypeLava || pt == pathTypeDamageFire
}

// walkPathTypeIsDangerOther 判断邻居方块是否触发 DANGER_OTHER（仙人掌/甜浆果丛/凋零玫瑰/滴水石锥）。
func walkPathTypeIsDangerOther(state uint16) bool {
	return pathType(r1706PathStateEntry(state)&r1706PathTypeMask) == pathTypeDamageOther
}

// walkPathTypeDanger 在一次注册表查询中同时判定邻居方块是否触发 DANGER_FIRE 或 DANGER_OTHER。
func walkPathTypeDanger(state uint16) pathType {
	pt := pathType(r1706PathStateEntry(state) & r1706PathTypeMask)
	if pt == pathTypeLava || pt == pathTypeDamageFire {
		return pathTypeDangerFire
	}
	if pt == pathTypeDamageOther {
		return pathTypeDangerOther
	}
	return pathTypeOpen
}

// walkNeighborDangerMalus 对应原版 WalkNodeEvaluator.checkNeighbourBlocks：
// 检查水平 8 邻域的火/岩浆（DANGER_FIRE=8）、仙人掌/浆果丛/凋零玫瑰（DANGER_OTHER=8）
// 以及干地紧邻水体（WATER_BORDER=8）。
func walkNeighborDangerMalus(w *world.World, x, y, z int, selfIsWater bool) float64 {
	if w == nil {
		return 0
	}
	r1706InitPathStateTable()
	var malus float64
	for dz := -1; dz <= 1; dz++ {
		for dx := -1; dx <= 1; dx++ {
			if dx == 0 && dz == 0 {
				continue
			}
			st := w.BlockAtNoLoad(x+dx, y, z+dz)
			if st == world.AirBlock || int(st) >= len(r1706PathStateTable) {
				continue
			}
			pt := pathType(r1706PathStateTable[st] & r1706PathTypeMask)
			if pt == pathTypeLava || pt == pathTypeDamageFire || pt == pathTypeDamageOther {
				return 8
			}
			if !selfIsWater && pt == pathTypeWater {
				malus = 8
			}
		}
	}
	return malus
}

// mobPathCheck 实现 world.Path3DChecker；作为 Server 字段复用，避免 AI 每帧
// 寻路为闭包产生一次堆分配。调用方必须持有 entityMu（或单线程测试独占）。
type mobPathCheck struct {
	s    *Server
	w    *world.World
	kind mobKind
	mode mobPathMode
}

func (c *mobPathCheck) Passable(x, y, z int) bool {
	if c == nil || c.s == nil || c.w == nil {
		return false
	}
	switch c.mode {
	case mobPathModeGround3D:
		return c.s.mobGround3DPassable(c.w, c.kind, x, y, z)
	case mobPathModeWater:
		return c.s.waterBodyAt(c.w, float64(x)+0.5, float64(y), float64(z)+0.5)
	case mobPathModeFlying:
		return c.s.mobFlyingNodeClear(c.w, x, y, z, c.kind)
	case mobPathModeAllay:
		return c.s.mobNodeClear(c.w, x, y, z, c.kind)
	default:
		return false
	}
}

// withPathCheck 设置复用的寻路检查器并返回接口视图（不逃逸分配）。
func (s *Server) withPathCheck(w *world.World, kind mobKind, mode mobPathMode) world.Path3DChecker {
	s.pathCheck = mobPathCheck{s: s, w: w, kind: kind, mode: mode}
	return &s.pathCheck
}

// mobPathStateMalus 返回单个方块状态对应的 WalkNodeEvaluator PathType malus：
//   - 火/灵魂火/营火/岩浆: DAMAGE_FIRE (+16；水/甜浆果丛/细雪/蜘蛛网/蜂蜜块 +8)
//   - 仙人掌/凋零玫瑰/滴水石锥: DAMAGE_OTHER (+16)
//   - 灵魂沙/灵魂土/岩浆块支撑格: +0.5（原版行走减速/伤害地形代价）
func mobPathStateMalus(state uint16) float64 {
	return r1706PathMalusValues[(r1706PathStateEntry(state)>>r1706PathMalusShift)&r1706PathMalusMask]
}

// mobPathTerrainCost 返回进入 (x,z) 列的额外地形代价，对应原版
// WalkNodeEvaluator / PathType malus（含脚部格、支撑格与水平 8 邻域危险检测）。
func (s *Server) mobPathTerrainCost(w *world.World) world.PathCostFunc {
	if w == nil {
		return nil
	}
	base := world.SurfacePathGrid(w)
	r1706InitPathStateTable()
	return func(x, z int) float64 {
		feet, ok := base(x, z)
		if !ok {
			column, columnOK := w.ColumnAt(x, z)
			if !columnOK {
				return 0
			}
			return mobPathStateMalus(column.TopState)
		}
		feetState := w.BlockAtNoLoad(x, feet, z)
		var feetEntry uint8
		if feetState != world.AirBlock && int(feetState) < len(r1706PathStateTable) {
			feetEntry = r1706PathStateTable[feetState]
		}
		malus := r1706PathMalusValues[(feetEntry>>r1706PathMalusShift)&r1706PathMalusMask]
		supportState := w.BlockAtNoLoad(x, feet-1, z)
		if supportState != world.AirBlock && int(supportState) < len(r1706PathStateTable) {
			if support := r1706PathMalusValues[(r1706PathStateTable[supportState]>>r1706PathMalusShift)&r1706PathMalusMask]; support > malus {
				malus = support
			}
		}
		selfIsWater := pathType(feetEntry&r1706PathTypeMask) == pathTypeWater
		if danger := walkNeighborDangerMalus(w, x, feet, z, selfIsWater); danger > malus {
			malus = danger
		}
		return malus
	}
}

// mobPathTerrainCost3D 返回三维地面寻路节点 (x,y,z) 的额外地形代价，
// 与地表 mobPathTerrainCost 保持同一组原版 WalkNodeEvaluator malus（脚部格、支撑格与 8 邻域危险）。
func (s *Server) mobPathTerrainCost3D(w *world.World) func(x, y, z int) float64 {
	if w == nil {
		return nil
	}
	r1706InitPathStateTable()
	return func(x, y, z int) float64 {
		feetState := w.BlockAtNoLoad(x, y, z)
		var feetEntry uint8
		if feetState != world.AirBlock && int(feetState) < len(r1706PathStateTable) {
			feetEntry = r1706PathStateTable[feetState]
		}
		malus := r1706PathMalusValues[(feetEntry>>r1706PathMalusShift)&r1706PathMalusMask]
		supportState := w.BlockAtNoLoad(x, y-1, z)
		if supportState != world.AirBlock && int(supportState) < len(r1706PathStateTable) {
			if support := r1706PathMalusValues[(r1706PathStateTable[supportState]>>r1706PathMalusShift)&r1706PathMalusMask]; support > malus {
				malus = support
			}
		}
		selfIsWater := pathType(feetEntry&r1706PathTypeMask) == pathTypeWater
		if danger := walkNeighborDangerMalus(w, x, y, z, selfIsWater); danger > malus {
			malus = danger
		}
		return malus
	}
}

// mobPathOpenable3D 返回三维地面寻路节点 (x,y,z) 是否需要开门。
func (s *Server) mobPathOpenable3D(w *world.World, m *mob) func(x, y, z int) bool {
	if w == nil || m == nil || !mobOpensDoors(m.Kind) {
		return nil
	}
	return func(x, y, z int) bool {
		fy := float64(y)
		if _, state, name, ok := s.mobDoorAt(w, x, z, fy); ok {
			return !isIronDoorName(name) && !doorIsOpenState(name, state)
		}
		if _, state, name, ok := s.mobFenceGateAt(w, x, z, fy); ok {
			return !fenceGateIsOpenState(name, state)
		}
		return false
	}
}

// mobPathWaterCost3D 是水生三维寻路的节点代价：原版 PathType.WATER 的
// malus 为 8，因此每个水体节点增加 8；不套用地面行走的甜浆果/灵魂沙等
// 地形 malus（水生节点只接受水体）。
func (s *Server) mobPathWaterCost3D(w *world.World) func(x, y, z int) float64 {
	if w == nil {
		return nil
	}
	return func(x, y, z int) float64 {
		if registry.IsWaterState(w.BlockAtNoLoad(x, y, z)) {
			return 8
		}
		return 0
	}
}

// flyPathTypeAt 对应原版 FlyNodeEvaluator.getPathType：
// 开放空气/树叶为 OPEN；水为 WATER；火/岩浆/营火/岩浆块为 DAMAGE_FIRE；
// 仙人掌/凋零玫瑰/甜浆果丛为 DAMAGE_OTHER；6 邻域紧贴火/岩浆/仙人掌为 DANGER_FIRE/DANGER_OTHER。
func flyPathTypeAt(w *world.World, x, y, z int) pathType {
	if w == nil {
		return pathTypeOpen
	}
	r1706InitPathStateTable()
	st := w.BlockAtNoLoad(x, y, z)
	if st != world.AirBlock && int(st) < len(r1706PathStateTable) {
		pt := pathType(r1706PathStateTable[st] & r1706PathTypeMask)
		if mapped := r1706FlyPathTypeMap[pt]; mapped != 0 {
			return pathType(mapped - 1)
		}
	}
	for _, off := range neighborOffsets6 {
		nst := w.BlockAtNoLoad(x+off[0], y+off[1], z+off[2])
		if nst == world.AirBlock || int(nst) >= len(r1706PathStateTable) {
			continue
		}
		npt := pathType(r1706PathStateTable[nst] & r1706PathTypeMask)
		if npt == pathTypeLava || npt == pathTypeDamageFire {
			return pathTypeDangerFire
		}
		if npt == pathTypeDamageOther {
			return pathTypeDangerOther
		}
	}
	return pathTypeOpen
}

// flyNodeMalusAt 计算飞行生物与 Allay 在三维空气节点 (x, y, z) 的 FlyNodeEvaluator 代价。
func flyNodeMalusAt(w *world.World, x, y, z int, isAllay bool) float64 {
	if w == nil {
		return 0
	}
	var malus float64
	switch flyPathTypeAt(w, x, y, z) {
	case pathTypeDamageFire:
		malus = 16
	case pathTypeWater, pathTypeDangerFire, pathTypeDangerOther,
		pathTypeDamageOther, pathTypePowderSnow, pathTypeStickyHoney:
		malus = 8
	}
	// Allay 在开阔空气中优先远离紧贴的实心顶棚/地面（轻微偏好代价 0.25），
	// 仅作为平手打散项，不阻断狭窄缝隙通行。
	if isAllay && malus == 0 {
		below := w.BlockAtNoLoad(x, y-1, z)
		above := w.BlockAtNoLoad(x, y+1, z)
		if (below != world.AirBlock && int(below) < len(r1706PathStateTable) && r1706PathStateTable[below]&r1706PathFlagCollides != 0) ||
			(above != world.AirBlock && int(above) < len(r1706PathStateTable) && r1706PathStateTable[above]&r1706PathFlagCollides != 0) {
			malus = 0.25
		}
	}
	return malus
}

// mobPathFlightCost3D 是飞行生物三维空气寻路代价，按 FlyNodeEvaluator
// 对水体/火焰/岩浆/邻域危险建代价。
func (s *Server) mobPathFlightCost3D(w *world.World) func(x, y, z int) float64 {
	if w == nil {
		return nil
	}
	return func(x, y, z int) float64 {
		return flyNodeMalusAt(w, x, y, z, false)
	}
}

// mobPathAllayCost3D 是 Allay 专属三维空气寻路代价，在 FlyNodeEvaluator 基础上
// 增加开阔空气偏好（远离实心顶棚/地面）。
func (s *Server) mobPathAllayCost3D(w *world.World) func(x, y, z int) float64 {
	if w == nil {
		return nil
	}
	return func(x, y, z int) float64 {
		return flyNodeMalusAt(w, x, y, z, true)
	}
}

// mobPath3DCostForMode 为各三维寻路模式返回专属代价模型：地面模式带地形
// malus 与门/栅栏门开门代价；水生使用 WATER malus；飞行/Allay 使用 FlyNodeEvaluator
// 三维空气节点模型，三者都不带开门代价。
func (s *Server) mobPath3DCostForMode(w *world.World, m *mob, mode mobPathMode) *world.Path3DCost {
	if w == nil {
		return nil
	}
	var cost world.Path3DCost
	switch mode {
	case mobPathModeGround3D:
		cost.Terrain = s.mobPathTerrainCost3D(w)
		cost.Openable = s.mobPathOpenable3D(w, m)
		cost.OpenableCost = world.DefaultPathLimits().OpenableCost
		cost.JumpCost = 1.0
	case mobPathModeWater:
		cost.Terrain = s.mobPathWaterCost3D(w)
	case mobPathModeFlying:
		cost.Terrain = s.mobPathFlightCost3D(w)
	case mobPathModeAllay:
		cost.Terrain = s.mobPathAllayCost3D(w)
	default:
		cost.Terrain = s.mobPathTerrainCost3D(w)
	}
	return &cost
}

// planMobPath3DWithCosts 是带可选地形/开门代价的三维寻路入口。
func (s *Server) planMobPath3DWithCosts(m *mob, checker world.Path3DChecker, cost *world.Path3DCost,
	from, goal world.PathNode, limits world.Path3DLimits) []world.PathNode {
	path := world.FindPath3DCheckerWithCostsInto(checker, cost, from, goal, limits, m.PathBuf)
	if len(path) > 0 {
		m.Path = path
		m.PathBuf = nil
	} else if path != nil {
		m.PathBuf = path[:0]
	}
	return path
}

// mobInCaveOrCovered 报告脚部节点 (x, y, z) 是否位于地表下方（洞穴、室内或屋檐下）。
// 当地表 2D 寻路失败且起点或终点位于有顶棚覆盖的空间时，应回退到地面 3D 洞穴寻路。
func (s *Server) mobInCaveOrCovered(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	col, ok := w.ColumnAtLoaded(x, z)
	if !ok || !col.HasSolid {
		return false
	}
	return col.SolidY >= y+2
}
