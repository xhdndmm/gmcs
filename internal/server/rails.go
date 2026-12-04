//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铁轨自动连接。玩家放置/破坏铁轨时按相邻铁轨重新计算 shape；
// 这里只处理水平直轨、四向弯轨和单方向坡道，完整原版 RailState
// 的连接传播（多段坡道/交叉状态）仍是近似。

func isRailBlockName(name string) bool {
	return name == "minecraft:rail" || name == "minecraft:powered_rail" ||
		name == "minecraft:detector_rail" || name == "minecraft:activator_rail"
}

// railStateShape 返回铁轨状态的 shape 属性。
func railStateShape(state uint16) (string, bool) {
	name, props, ok := registry.StateProps(state)
	if !ok || !isRailBlockName(name) {
		return "", false
	}
	shape, ok := props["shape"]
	return shape, ok
}

// railStateWithShape 复制当前铁轨状态并替换 shape（保留 powered/waterlogged 等属性）。
func railStateWithShape(name string, current uint16, shape string) uint16 {
	props := make(map[string]string)
	if _, old, ok := registry.StateProps(current); ok {
		for key, value := range old {
			props[key] = value
		}
	}
	props["shape"] = shape
	if state, ok := registry.BlockStateWithProps(name, props); ok {
		return state
	}
	return current
}

type railDirection struct {
	name string
	dx   int
	dz   int
}

var railDirections = [...]railDirection{
	{"north", 0, -1},
	{"south", 0, 1},
	{"west", -1, 0},
	{"east", 1, 0},
}

// railAt 报告从 (x,y,z) 沿方向偏移的方块是否为铁轨。
func railAt(w *world.World, x, y, z, dx, dz int) (uint16, string, bool) {
	state := w.BlockAt(x+dx, y, z+dz)
	name, ok := registry.BlockNameByState(state)
	if !ok || !isRailBlockName(name) {
		return 0, "", false
	}
	return state, name, true
}

// desiredRailShape 根据同层邻居与上方坡道邻居计算铁轨应使用的 shape。
func desiredRailShape(w *world.World, x, y, z int) string {
	connected := make(map[string]bool, 4)
	above := make(map[string]bool, 4)
	for _, dir := range railDirections {
		if _, _, ok := railAt(w, x, y, z, dir.dx, dir.dz); ok {
			connected[dir.name] = true
			continue
		}
		if _, _, ok := railAt(w, x, y+1, z, dir.dx, dir.dz); ok {
			above[dir.name] = true
		}
	}
	// 单方向高一层：该方向为坡道上升端。
	if above["north"] && !above["south"] {
		return "ascending_north"
	}
	if above["south"] && !above["north"] {
		return "ascending_south"
	}
	if above["east"] && !above["west"] {
		return "ascending_east"
	}
	if above["west"] && !above["east"] {
		return "ascending_west"
	}
	n, s := connected["north"], connected["south"]
	e, wst := connected["east"], connected["west"]
	switch {
	case n && s && !e && !wst:
		return "north_south"
	case e && wst && !n && !s:
		return "east_west"
	case n && e:
		return "north_east"
	case n && wst:
		return "north_west"
	case s && e:
		return "south_east"
	case s && wst:
		return "south_west"
	case n || s:
		return "north_south"
	case e || wst:
		return "east_west"
	default:
		return "north_south"
	}
}

// railCanSurvive 报告铁轨下方是否有可提供支撑的方块。
func (s *Server) railCanSurvive(w *world.World, x, y, z int) bool {
	if y <= world.WorldMinY {
		return false
	}
	return len(registry.BlockStateShape(w.BlockAt(x, y-1, z))) > 0
}

// railPlacementState 返回玩家放置铁轨时应使用的状态。
func (s *Server) railPlacementState(w *world.World, x, y, z int, name string, current uint16) uint16 {
	return railStateWithShape(name, current, desiredRailShape(w, x, y, z))
}

// updateRailNeighbors 重算 (x,y,z) 四周同层铁轨的 shape；变化时广播方块更新。
func (s *Server) updateRailNeighbors(dim world.Dimension, w *world.World, x, y, z int) {
	for _, dir := range railDirections {
		nx, nz := x+dir.dx, z+dir.dz
		state := w.BlockAt(nx, y, nz)
		name, props, ok := registry.StateProps(state)
		if !ok || !isRailBlockName(name) {
			continue
		}
		shape := desiredRailShape(w, nx, y, nz)
		if props["shape"] == shape {
			continue
		}
		next := railStateWithShape(name, state, shape)
		if next == state || !w.SetBlock(nx, y, nz, next) {
			continue
		}
		s.broadcastBlockUpdate(dim, nx, y, nz, int32(next))
	}
}

// updateRailsAround 在铁轨被移除后重算周围铁轨的 shape。
func (s *Server) updateRailsAround(dim world.Dimension, w *world.World, x, y, z int) {
	s.updateRailNeighbors(dim, w, x, y, z)
}
