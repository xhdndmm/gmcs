//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铁轨自动连接与红石状态。水平/上下层坡道、弯轨、交叉与多段传播在
// updateRailNeighbors 中递归重算；动力/激活铁轨响应红石，探测铁轨由
// tickVehicles 的矿车脉冲驱动。

const detectorRailPulseTicks = 20

func isRailBlockName(name string) bool {
	return name == "minecraft:rail" || name == "minecraft:powered_rail" ||
		name == "minecraft:detector_rail" || name == "minecraft:activator_rail"
}

// detectorRailPress 是矿车压住探测铁轨后待结算的供电更新。矿车物理在
// entityMu 内推进，供电/红石传播放到锁外统一执行。
type detectorRailPress struct {
	dim world.Dimension
	pos [3]int
}

// updateDetectorRail 把被矿车压住的探测铁轨置为 powered，并在占用期间每
// tick 刷新卸压计划刻：矿车持续在轨时保持 15，矿车离开后由
// tickDetectorRail 在最后的计划刻到点（20 tick）时清零。
func (s *Server) updateDetectorRail(w *world.World, press detectorRailPress) {
	state := w.BlockAtNoLoad(press.pos[0], press.pos[1], press.pos[2])
	name, props, ok := registry.StateProps(state)
	if !ok || name != "minecraft:detector_rail" {
		return
	}
	if props["powered"] != "true" {
		next := cloneProps(props)
		next["powered"] = "true"
		if !s.setRedstoneBlock(w, press.pos[0], press.pos[1], press.pos[2], name, next) {
			return
		}
	}
	s.rescheduleRedstoneTick(press.dim, press.pos, detectorRailPulseTicks)
}

// isRailState 报告方块状态是否为任意铁轨（供红石消费者分派）。
func isRailState(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	return ok && isRailBlockName(name)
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
	state := w.BlockAtNoLoad(x+dx, y, z+dz)
	name, ok := registry.BlockNameByState(state)
	if !ok || !isRailBlockName(name) {
		return 0, "", false
	}
	return state, name, true
}

// desiredRailShape 根据同层邻居与上下层坡道邻居计算铁轨应使用的 shape。
func desiredRailShape(w *world.World, x, y, z int) string {
	connected := make(map[string]bool, 4)
	above := make(map[string]bool, 4)
	below := make(map[string]bool, 4)
	for _, dir := range railDirections {
		if _, _, ok := railAt(w, x, y, z, dir.dx, dir.dz); ok {
			connected[dir.name] = true
			continue
		}
		if _, _, ok := railAt(w, x, y+1, z, dir.dx, dir.dz); ok {
			above[dir.name] = true
		}
		if _, _, ok := railAt(w, x, y-1, z, dir.dx, dir.dz); ok {
			below[dir.name] = true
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
	// 反向坡道：当前轨道比该方向邻居高，从邻居向上进入当前轨道。
	if below["north"] && !below["south"] {
		return "ascending_south"
	}
	if below["south"] && !below["north"] {
		return "ascending_north"
	}
	if below["east"] && !below["west"] {
		return "ascending_west"
	}
	if below["west"] && !below["east"] {
		return "ascending_east"
	}
	n, s := connected["north"], connected["south"]
	e, wst := connected["east"], connected["west"]
	switch {
	case n && s && e && wst:
		// 四向交叉优先保持直轨（南北），避免退化成弯轨。
		return "north_south"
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
	return len(registry.BlockStateShape(w.BlockAtNoLoad(x, y-1, z))) > 0
}

// railPlacementState 返回玩家放置铁轨时应使用的状态。
func (s *Server) railPlacementState(w *world.World, x, y, z int, name string, current uint16) uint16 {
	state := railStateWithShape(name, current, desiredRailShape(w, x, y, z))
	if name == "minecraft:powered_rail" || name == "minecraft:activator_rail" {
		if s.bestNeighborSignal(w, [3]int{x, y, z}) > 0 ||
			s.bestNeighborSignal(w, [3]int{x, y + 1, z}) > 0 {
			if _, props, ok := registry.StateProps(state); ok {
				next := cloneProps(props)
				next["powered"] = "true"
				if updated, ok := registry.BlockStateWithProps(name, next); ok {
					state = updated
				}
			}
		}
	}
	return state
}

// refreshRail 按红石信号更新动力/激活铁轨的 powered；探测铁轨由矿车脉冲
// 控制，不使用普通红石输入。
func (s *Server) refreshRail(w *world.World, pos [3]int, state uint16) {
	name, props, ok := registry.StateProps(state)
	if !ok || (name != "minecraft:powered_rail" && name != "minecraft:activator_rail") {
		return
	}
	powered := s.bestNeighborSignal(w, pos) > 0 || s.bestNeighborSignal(w, [3]int{pos[0], pos[1] + 1, pos[2]}) > 0
	if (props["powered"] == "true") == powered {
		return
	}
	next := cloneProps(props)
	if powered {
		next["powered"] = "true"
	} else {
		next["powered"] = "false"
	}
	s.setRedstoneBlock(w, pos[0], pos[1], pos[2], name, next)
}

// updateRailNeighbors 递归重算 (x,y,z) 附近铁轨的 shape，包括上下层
// 坡道邻居；使用 visited 避免多段坡道/环路重复更新。
func (s *Server) updateRailNeighbors(dim world.Dimension, w *world.World, x, y, z int) {
	type railPos struct{ x, y, z int }
	visited := make(map[railPos]bool)
	queue := []railPos{{x, y, z}}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		if visited[current] || len(visited) > 512 {
			continue
		}
		visited[current] = true
		for _, dx := range []int{-1, 0, 1} {
			for _, dy := range []int{-1, 0, 1} {
				for _, dz := range []int{-1, 0, 1} {
					if dx == 0 && dy == 0 && dz == 0 {
						continue
					}
					nx, ny, nz := current.x+dx, current.y+dy, current.z+dz
					state := w.BlockAtNoLoad(nx, ny, nz)
					name, props, ok := registry.StateProps(state)
					if !ok || !isRailBlockName(name) {
						continue
					}
					shape := desiredRailShape(w, nx, ny, nz)
					if props["shape"] != shape {
						next := railStateWithShape(name, state, shape)
						if next != state && w.SetBlock(nx, ny, nz, next) {
							s.broadcastBlockUpdate(dim, nx, ny, nz, int32(next))
						}
					}
					queue = append(queue, railPos{nx, ny, nz})
					s.refreshRail(w, [3]int{nx, ny, nz}, w.BlockAtNoLoad(nx, ny, nz))
				}
			}
		}
	}
}

// updateRailsAround 在铁轨被移除后重算周围铁轨的 shape。
func (s *Server) updateRailsAround(dim world.Dimension, w *world.World, x, y, z int) {
	s.updateRailNeighbors(dim, w, x, y, z)
}
