//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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

// mobPathCheck 实现 world.Path3DChecker；作为 Server 字段复用，避免 AI 每帧
// 寻路为闭包产生一次堆分配。调用方必须持有 entityMu（或单线程测试独占）。
type mobPathCheck struct {
	s    *Server
	w    *world.World
	kind mobKind
	mode mobPathMode
}

func (c *mobPathCheck) Passable(x, y, z int) bool {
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

// mobPathStateMalus 返回单个方块状态对应的 PathType malus：
// 水/岩浆/火焰/甜浆果丛/细雪/蜘蛛网 +8，灵魂沙/灵魂土/岩浆块 +0.5。
func mobPathStateMalus(state uint16) float64 {
	if registry.IsWaterState(state) || registry.IsLavaState(state) {
		return 8
	}
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 0
	}
	switch name {
	case "minecraft:fire", "minecraft:soul_fire", "minecraft:sweet_berry_bush",
		"minecraft:powder_snow", "minecraft:cobweb":
		return 8
	case "minecraft:soul_sand", "minecraft:soul_soil", "minecraft:magma_block":
		return 0.5
	}
	return 0
}

// mobPathTerrainCost 返回进入 (x,z) 列的额外地形代价，对应原版
// WalkNodeEvaluator / PathType malus。同时检查脚部格（甜浆果丛/火/细雪等）
// 与支撑方块（灵魂沙/灵魂土/岩浆块），避免列顶装饰方块遮住支撑方块代价。
func (s *Server) mobPathTerrainCost(w *world.World) world.PathCostFunc {
	if w == nil {
		return nil
	}
	base := world.SurfacePathGrid(w)
	return func(x, z int) float64 {
		feet, ok := base(x, z)
		if !ok {
			column, columnOK := w.ColumnAt(x, z)
			if !columnOK {
				return 0
			}
			return mobPathStateMalus(column.TopState)
		}
		malus := mobPathStateMalus(w.BlockAtNoLoad(x, feet, z))
		if support := mobPathStateMalus(w.BlockAtNoLoad(x, feet-1, z)); support > malus {
			malus = support
		}
		return malus
	}
}

// mobPathTerrainCost3D 返回三维地面寻路节点 (x,y,z) 的额外地形代价，
// 与地表 mobPathTerrainCost 保持同一组原版 malus：节点格处理水/火/甜浆果丛等，
// 支撑格 (y-1) 处理灵魂沙/灵魂土/岩浆块。
func (s *Server) mobPathTerrainCost3D(w *world.World) func(x, y, z int) float64 {
	if w == nil {
		return nil
	}
	return func(x, y, z int) float64 {
		malus := mobPathStateMalus(w.BlockAtNoLoad(x, y, z))
		if support := mobPathStateMalus(w.BlockAtNoLoad(x, y-1, z)); support > malus {
			malus = support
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

// mobPathFlightCost3D 是飞行与 Allay 共用的三维空气寻路代价：原版
// FlyNodeEvaluator 的开放空气节点为 PathType.OPEN（malus 0），水体节点按
// PathType.WATER 加 8；不套用地面行走的甜浆果/灵魂沙/magma 等地形 malus。
func (s *Server) mobPathFlightCost3D(w *world.World) func(x, y, z int) float64 {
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

// mobPath3DCostForMode 为各三维寻路模式返回专属代价模型：地面模式带地形
// malus 与门/栅栏门开门代价；水生使用 WATER malus；飞行/Allay 使用 OPEN
// 空气节点模型（水体仍按 WATER malus），三者都不带开门代价。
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
	case mobPathModeFlying, mobPathModeAllay:
		cost.Terrain = s.mobPathFlightCost3D(w)
	default:
		cost.Terrain = s.mobPathTerrainCost3D(w)
	}
	return &cost
}

// planMobPath3D 以 m.PathBuf 作为目标切片复用容量执行三维 A*；找到路径时
// 写入 m.Path 并清空 PathBuf 所有权。调用方必须持有 entityMu。
func (s *Server) planMobPath3D(m *mob, checker world.Path3DChecker, from, goal world.PathNode, limits world.Path3DLimits) []world.PathNode {
	return s.planMobPath3DWithCosts(m, checker, nil, from, goal, limits)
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
