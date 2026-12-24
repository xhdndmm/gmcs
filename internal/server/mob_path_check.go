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

// mobPathTerrainCost 返回进入 (x,z) 列的额外地形代价，对应原版
// WalkNodeEvaluator / PathType malus：水/岩浆/火焰/甜浆果丛/细雪/蜘蛛网 +8，
// 灵魂沙/灵魂土 +0.5，岩浆块 +0.5。
func (s *Server) mobPathTerrainCost(w *world.World) world.PathCostFunc {
	if w == nil {
		return nil
	}
	return func(x, z int) float64 {
		column, ok := w.ColumnAt(x, z)
		if !ok {
			return 0
		}
		state := column.TopState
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
}

// mobPathTerrainCost3D 返回三维地面寻路节点 (x,y,z) 的额外地形代价，
// 与地表 mobPathTerrainCost 保持同一组原版 malus。
func (s *Server) mobPathTerrainCost3D(w *world.World) func(x, y, z int) float64 {
	if w == nil {
		return nil
	}
	return func(x, y, z int) float64 {
		state := w.BlockAtNoLoad(x, y, z)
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

// mobPath3DCostForMode 为各三维寻路模式返回可选代价模型：地面模式带地形
// malus 与门/栅栏门开门代价；水生/飞行/Allay 模式接入地形代价接口（对当前
// 可通行节点通常为 0，未来新增危险方块可以直接复用）。
func (s *Server) mobPath3DCostForMode(w *world.World, m *mob, mode mobPathMode) *world.Path3DCost {
	if w == nil {
		return nil
	}
	cost := &world.Path3DCost{Terrain: s.mobPathTerrainCost3D(w)}
	if mode == mobPathModeGround3D {
		cost.Openable = s.mobPathOpenable3D(w, m)
		cost.OpenableCost = world.DefaultPathLimits().OpenableCost
	}
	return cost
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
