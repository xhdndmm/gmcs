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

// movingPistonBlock 是一个待落地的活塞移动方块。
type movingPistonBlock struct {
	dim         world.Dimension
	pos         [3]int
	finalState  uint16
	visualState uint16
	// facing 是活塞推动方向（方块实体 NBT 的 facing 字段，客户端据此
	// 计算移动方块的渲染偏移）。
	facing    string
	extending bool
	source    bool
	ticks     int
}

const (
	movingPistonTicks      = 2
	maxActiveMovingPistons = 4096
)

func r1308PistonFacingIndex(facing string) int {
	switch facing {
	case "north":
		return 0
	case "south":
		return 1
	case "east":
		return 2
	case "west":
		return 3
	case "up":
		return 4
	case "down":
		return 5
	default:
		return -1
	}
}

var movingPistonStatesCached = sync.OnceValue(func() [2][6]uint16 {
	facings := [6]string{"north", "south", "east", "west", "up", "down"}
	kinds := [2]string{"normal", "sticky"}
	var out [2][6]uint16
	props := map[string]string{"facing": "", "type": ""}
	for i, kind := range kinds {
		props["type"] = kind
		for j, facing := range facings {
			props["facing"] = facing
			if st, ok := registry.BlockStateWithProps("minecraft:moving_piston", props); ok {
				out[i][j] = st
			} else {
				out[i][j] = world.AirBlock
			}
		}
	}
	return out
})

var r1907MovingPistonStatesCached = sync.OnceValue(func() [12]uint16 {
	m := movingPistonStatesCached()
	var out [12]uint16
	copy(out[0:6], m[0][:])
	copy(out[6:12], m[1][:])
	return out
})

// movingPistonBlockState 构造移动活塞方块状态。
func (s *Server) movingPistonBlockState(facing string, sticky bool) uint16 {
	fidx := r1308PistonFacingIndex(facing)
	if fidx < 0 {
		return world.AirBlock
	}
	if sticky {
		fidx += 6
	}
	return r1907MovingPistonStatesCached()[fidx]
}

// startMovingPiston 把目标格替换为 MOVING_PISTON 并登记 2 tick 后落地。
// 已存在同位置动画时先立即结算，避免覆盖。
func (s *Server) startMovingPiston(w *world.World, dim world.Dimension, pos [3]int, final uint16, facing string, sticky, extending, source bool) bool {
	return s.startMovingPistonVisual(w, dim, pos, final, final, facing, sticky, extending, source)
}

// startMovingPistonVisual 允许动画渲染的方块状态与落地状态不同（收回活塞头）。
func (s *Server) startMovingPistonVisual(w *world.World, dim world.Dimension, pos [3]int, final, visual uint16, facing string, sticky, extending, source bool) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	movingState := s.movingPistonBlockState(facing, sticky)
	if movingState == world.AirBlock {
		return false
	}
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.redstoneMu.Lock()
	_, alreadyActive := s.movingPistons[key]
	full := !alreadyActive && len(s.movingPistons) >= maxActiveMovingPistons
	s.redstoneMu.Unlock()
	if full {
		return false
	}
	s.finishMovingPistonAt(dim, pos)
	if !w.SetBlock(pos[0], pos[1], pos[2], movingState) {
		return false
	}
	s.redstoneMu.Lock()
	if s.movingPistons == nil {
		s.movingPistons = make(map[containerKey]*movingPistonBlock)
	}
	s.movingPistons[key] = &movingPistonBlock{
		dim: dim, pos: pos, finalState: final, visualState: visual, facing: facing,
		extending: extending, source: source, ticks: movingPistonTicks,
	}
	s.redstoneMu.Unlock()
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(movingState))
	s.sendMovingPistonEntity(dim, pos, facing, visual, 0, extending, source)
	return true
}

// sendMovingPistonEntity 向附近玩家发送移动方块实体的 NBT（客户端渲染动画）。
func (s *Server) sendMovingPistonEntity(dim world.Dimension, pos [3]int, facing string, final uint16, progress float32, extending, source bool) {
	if s == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	if !isFiniteFloat32(progress) {
		return
	}
	if progress < 0 {
		progress = 0
	} else if progress > 1 {
		progress = 1
	}
	name, props, ok := registry.StateProps(final)
	if !ok {
		return
	}
	packet := protocol.EncodeMovingPistonBlockEntity(pos[0], pos[1], pos[2], facing, name, props, progress, extending, source)
	s.writeToNearbyPlayers(packet, dim, float64(pos[0])+0.5, float64(pos[2])+0.5, nil)
}

// finishMovingPistonAt 立即结算指定位置；用于同格重复推动与测试。
func (s *Server) finishMovingPistonAt(dim world.Dimension, pos [3]int) {
	if s == nil {
		return
	}
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.redstoneMu.Lock()
	entry := s.movingPistons[key]
	if entry != nil {
		delete(s.movingPistons, key)
	}
	s.redstoneMu.Unlock()
	if entry == nil {
		return
	}
	s.applyMovingPiston(entry)
}

// tickMovingPistons 推进动画；2 tick 后落地。由实际服务器 tick 调用。
func (s *Server) tickMovingPistons() {
	if s == nil {
		return
	}
	s.redstoneMu.Lock()
	if len(s.movingPistons) == 0 {
		s.redstoneMu.Unlock()
		return
	}
	var finishedBuf [16]*movingPistonBlock
	var advancingBuf [16]*movingPistonBlock
	finished := finishedBuf[:0]
	advancing := advancingBuf[:0]
	for key, entry := range s.movingPistons {
		if entry == nil {
			delete(s.movingPistons, key)
			continue
		}
		entry.ticks--
		if entry.ticks <= 0 {
			finished = append(finished, entry)
			delete(s.movingPistons, key)
		} else {
			advancing = append(advancing, entry)
		}
	}
	s.redstoneMu.Unlock()
	for _, entry := range advancing {
		progress := float32(movingPistonTicks-entry.ticks) / movingPistonTicks
		s.sendMovingPistonEntity(entry.dim, entry.pos, entry.facing, entry.visualState, progress, entry.extending, entry.source)
	}
	for _, entry := range finished {
		s.applyMovingPiston(entry)
	}
}

// finishMovingPistons 立即结算全部动画（测试与关闭路径）。
func (s *Server) finishMovingPistons(force bool) {
	if s == nil {
		return
	}
	if !force {
		s.tickMovingPistons()
		return
	}
	var entriesBuf [16]*movingPistonBlock
	entries := entriesBuf[:0]
	s.redstoneMu.Lock()
	for key, entry := range s.movingPistons {
		if entry != nil {
			entries = append(entries, entry)
		}
		delete(s.movingPistons, key)
	}
	s.redstoneMu.Unlock()
	for _, entry := range entries {
		s.applyMovingPiston(entry)
	}
}

func (s *Server) applyMovingPiston(entry *movingPistonBlock) {
	if s == nil || entry == nil {
		return
	}
	if _, ok := world.SectionIndex(entry.pos[1]); !ok {
		return
	}
	w := s.worldFor(entry.dim)
	if w == nil {
		return
	}
	if w.SetBlock(entry.pos[0], entry.pos[1], entry.pos[2], entry.finalState) {
		s.broadcastBlockUpdate(entry.dim, entry.pos[0], entry.pos[1], entry.pos[2], int32(entry.finalState))
		s.updateRedstoneAround(entry.dim, entry.pos[0], entry.pos[1], entry.pos[2])
	}
}
