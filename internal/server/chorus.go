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
	chorusFlowerName = "minecraft:chorus_flower"
	chorusPlantName  = "minecraft:chorus_plant"
)

type chorusStateMeta struct {
	flowerRange registry.BlockStateRange
	plantRange  registry.BlockStateRange
	hasFlower   bool
	hasPlant    bool
	flowerAges  [6]uint16
	flowerAgeOK [6]bool
	plantStates [64]uint16
	plantOK     [64]bool
}

var chorusMetaCached = sync.OnceValue(func() chorusStateMeta {
	var m chorusStateMeta
	if def, ok := registry.BlockStateIDs[chorusFlowerName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			m.flowerRange = r
			m.hasFlower = true
		}
	}
	if def, ok := registry.BlockStateIDs[chorusPlantName]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			m.plantRange = r
			m.hasPlant = true
		}
	}
	props := map[string]string{"age": "0"}
	for age := 0; age <= 5; age++ {
		props["age"] = strconv.Itoa(age)
		if st, ok := registry.BlockStateWithProps(chorusFlowerName, props); ok {
			m.flowerAges[age] = st
			m.flowerAgeOK[age] = true
		}
	}
	pprops := map[string]string{"up": "false", "down": "false", "north": "false", "east": "false", "south": "false", "west": "false"}
	boolStr := [2]string{"false", "true"}
	for mask := 0; mask < 64; mask++ {
		pprops["up"] = boolStr[mask&1]
		pprops["down"] = boolStr[(mask>>1)&1]
		pprops["north"] = boolStr[(mask>>2)&1]
		pprops["east"] = boolStr[(mask>>3)&1]
		pprops["south"] = boolStr[(mask>>4)&1]
		pprops["west"] = boolStr[(mask>>5)&1]
		if st, ok := registry.BlockStateWithProps(chorusPlantName, pprops); ok {
			m.plantStates[mask] = st
			m.plantOK[mask] = true
		}
	}
	return m
})

var chorusNeighborOffsets = [6][3]int{
	{0, 1, 0}, {0, -1, 0}, {0, 0, -1},
	{1, 0, 0}, {0, 0, 1}, {-1, 0, 0},
}

var chorusHorizOffsets = [4][3]int{
	{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0},
}

func isChorusState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	m := chorusMetaCached()
	return (m.hasFlower && state >= m.flowerRange.Start && state <= m.flowerRange.End) ||
		(m.hasPlant && state >= m.plantRange.Start && state <= m.plantRange.End)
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
	m := chorusMetaCached()
	mask := 0
	for i, off := range chorusNeighborOffsets {
		state := w.BlockAtNoLoad(pos[0]+off[0], pos[1]+off[1], pos[2]+off[2])
		if state == world.AirBlock {
			continue
		}
		if (m.hasFlower && state >= m.flowerRange.Start && state <= m.flowerRange.End) ||
			(m.hasPlant && state >= m.plantRange.Start && state <= m.plantRange.End) {
			mask |= 1 << i
		}
	}
	return m.plantStates[mask], m.plantOK[mask]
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
	if age < 4 && w.BlockAtNoLoad(above[0], above[1], above[2]) == world.AirBlock &&
		w.BlockAtNoLoad(key.x, key.y+2, key.z) == world.AirBlock {
		s.growChorusFlower(w, key.dim, above, age+1)
	}
	if age < 4 {
		for _, dir := range chorusHorizOffsets {
			tx, ty, tz := key.x+dir[0], key.y, key.z+dir[2]
			if w.BlockAtNoLoad(tx, ty, tz) != world.AirBlock ||
				w.BlockAtNoLoad(tx, ty+1, tz) != world.AirBlock {
				continue
			}
			below := w.BlockAtNoLoad(tx, ty-1, tz)
			if below == world.AirBlock {
				continue
			}
			if !isChorusState(below) {
				belowName, _ := registry.BlockNameByState(below)
				if belowName != "minecraft:end_stone" {
					continue
				}
			}
			s.growChorusFlower(w, key.dim, [3]int{tx, ty, tz}, age+1)
			break
		}
	}
	// 当前花在尝试生长后变为植物；没有可生长方向时保留花并进入成熟态。
	pos := [3]int{key.x, key.y, key.z}
	if plant, ok := s.chorusPlantState(w, pos); ok {
		s.setChorusBlock(w, key.dim, pos, plant)
	}
	if age >= 4 {
		m := chorusMetaCached()
		if m.flowerAgeOK[5] {
			s.setChorusBlock(w, key.dim, pos, m.flowerAges[5])
		}
	}
}

func (s *Server) growChorusFlower(w *world.World, dim world.Dimension, pos [3]int, age int) {
	if age < 0 || age > 5 {
		return
	}
	m := chorusMetaCached()
	if !m.flowerAgeOK[age] {
		return
	}
	s.setChorusBlock(w, dim, pos, m.flowerAges[age])
	s.registerCrop(dim, pos[0], pos[1], pos[2])
}

// removeChorusConnected 在玩家破坏紫颂植物/花后移除连通的紫颂结构。
// 原版 ChorusPlantBlock 在支撑消失时传播破坏；这里按六邻接 BFS 清除，
// 避免留下悬浮的紫颂方块。
func (s *Server) removeChorusConnected(w *world.World, dim world.Dimension, x, y, z int) {
	type pos [3]int
	seen := map[pos]struct{}{{x, y, z}: {}}
	var queueBuf [32]pos
	queueBuf[0] = pos{x, y, z}
	queue := queueBuf[:1]
	for head := 0; head < len(queue); head++ {
		current := queue[head]
		for _, dir := range chorusNeighborOffsets {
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
