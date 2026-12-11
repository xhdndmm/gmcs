//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	chorusFlowerName = "minecraft:chorus_flower"
	chorusPlantName  = "minecraft:chorus_plant"
)

func isChorusState(state uint16) bool {
	name, _, ok := registry.StateProps(state)
	return ok && (name == chorusFlowerName || name == chorusPlantName)
}

func (s *Server) setChorusBlock(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], state) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(state))
	return true
}

// chorusPlantState 计算紫颂植物的连接属性。
func (s *Server) chorusPlantState(w *world.World, pos [3]int) (uint16, bool) {
	props := map[string]string{"up": "false", "down": "false", "north": "false", "east": "false", "south": "false", "west": "false"}
	for _, entry := range []struct {
		key string
		dx  int
		dy  int
		dz  int
	}{
		{"up", 0, 1, 0}, {"down", 0, -1, 0}, {"north", 0, 0, -1},
		{"east", 1, 0, 0}, {"south", 0, 0, 1}, {"west", -1, 0, 0},
	} {
		neighbor := [3]int{pos[0] + entry.dx, pos[1] + entry.dy, pos[2] + entry.dz}
		state := w.BlockAtNoLoad(neighbor[0], neighbor[1], neighbor[2])
		name, _, ok := registry.StateProps(state)
		if ok && (name == chorusPlantName || name == chorusFlowerName) {
			props[entry.key] = "true"
		}
	}
	return registry.BlockStateWithProps(chorusPlantName, props)
}

// tickChorusAt 是 ChorusFlowerBlock.randomTick 的简化但可玩实现：
// 每 5 个随机刻尝试一次；优先向上生长，否则向随机水平方向分枝，
// 最后或无可生长方向时进入 age=5 的成熟状态。
func (s *Server) tickChorusAt(w *world.World, key containerKey, state uint16) {
	if s.nextRandom()%5 != 0 {
		return
	}
	age, ok := registry.BlockStateAge(state)
	if !ok || age >= 5 {
		return
	}
	above := [3]int{key.x, key.y + 1, key.z}
	above2 := [3]int{key.x, key.y + 2, key.z}
	if age < 4 && w.BlockAtNoLoad(above[0], above[1], above[2]) == world.AirBlock &&
		w.BlockAtNoLoad(above2[0], above2[1], above2[2]) == world.AirBlock {
		s.growChorusFlower(w, key.dim, above, age+1)
	}
	if age < 4 {
		dirs := [][3]int{{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
		for _, dir := range dirs {
			target := [3]int{key.x + dir[0], key.y, key.z + dir[2]}
			up := [3]int{target[0], target[1] + 1, target[2]}
			below := w.BlockAtNoLoad(target[0], target[1]-1, target[2])
			belowName, _, _ := registry.StateProps(below)
			if w.BlockAtNoLoad(target[0], target[1], target[2]) != world.AirBlock ||
				w.BlockAtNoLoad(up[0], up[1], up[2]) != world.AirBlock ||
				(belowName != "minecraft:end_stone" && !isChorusState(below)) {
				continue
			}
			s.growChorusFlower(w, key.dim, target, age+1)
			break
		}
	}
	// 当前花在尝试生长后变为植物；没有可生长方向时保留花并进入成熟态。
	if plant, ok := s.chorusPlantState(w, [3]int{key.x, key.y, key.z}); ok {
		s.setChorusBlock(w, key.dim, [3]int{key.x, key.y, key.z}, plant)
	}
	if age >= 4 {
		if mature, ok := registry.BlockStateWithProps(chorusFlowerName, map[string]string{"age": "5"}); ok {
			s.setChorusBlock(w, key.dim, [3]int{key.x, key.y, key.z}, mature)
		}
	}
}

func (s *Server) growChorusFlower(w *world.World, dim world.Dimension, pos [3]int, age int) {
	flower, ok := registry.BlockStateWithProps(chorusFlowerName, map[string]string{"age": strconv.Itoa(age)})
	if !ok {
		return
	}
	s.setChorusBlock(w, dim, pos, flower)
	s.registerCrop(dim, pos[0], pos[1], pos[2])
}

// removeChorusConnected 在玩家破坏紫颂植物/花后移除连通的紫颂结构。
// 原版 ChorusPlantBlock 在支撑消失时传播破坏；这里按六邻接 BFS 清除，
// 避免留下悬浮的紫颂方块。
func (s *Server) removeChorusConnected(w *world.World, dim world.Dimension, x, y, z int) {
	type pos [3]int
	seen := map[pos]struct{}{{x, y, z}: {}}
	queue := []pos{{x, y, z}}
	dirs := [][3]int{{0, 1, 0}, {0, -1, 0}, {0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
	for len(queue) > 0 {
		current := queue[0]
		queue = queue[1:]
		for _, dir := range dirs {
			next := pos{current[0] + dir[0], current[1] + dir[1], current[2] + dir[2]}
			if _, ok := seen[next]; ok {
				continue
			}
			state := w.BlockAtNoLoad(next[0], next[1], next[2])
			if !isChorusState(state) {
				continue
			}
			seen[next] = struct{}{}
			queue = append(queue, next)
			if w.SetBlockLoaded(next[0], next[1], next[2], world.AirBlock) {
				s.unregisterFarm(dim, next[0], next[1], next[2])
				s.broadcastBlockUpdate(dim, next[0], next[1], next[2], int32(world.AirBlock))
			}
		}
	}
}
