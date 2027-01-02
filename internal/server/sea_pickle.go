//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海泡菜骨粉增殖（原版 SeaPickleBlock / BonemealableBlock）：水下的海泡菜
// 使用骨粉后 pickles 1→2→3→4，最多 4 枚。gmcs 只处理已 waterlogged 的
// 海泡菜，要求方块自身处于含水状态。
const seaPickleBlockName = "minecraft:sea_pickle"

type r2007SeaPickleEntry struct {
	pickles     int
	waterlogged bool
}

type seaPickleStateRange struct {
	start  uint16
	end    uint16
	valid  bool
	info   [8]r2007SeaPickleEntry
	states [4][2]uint16
}

var cachedSeaPickleRange = sync.OnceValue(func() seaPickleStateRange {
	base, found := registry.BlockStateIDs[seaPickleBlockName]
	if !found {
		return seaPickleStateRange{}
	}
	r, found := registry.BlockStateRangeOf(base)
	if !found || r.Name != seaPickleBlockName || r.End-r.Start != 7 || base != r.Start {
		return seaPickleStateRange{}
	}
	table := seaPickleStateRange{start: r.Start, end: r.End, valid: true}
	for offset := 0; offset < 8; offset++ {
		pickles := offset/2 + 1
		waterlogged := offset%2 == 0
		table.info[offset] = r2007SeaPickleEntry{pickles: pickles, waterlogged: waterlogged}
		dry := 0
		if !waterlogged {
			dry = 1
		}
		table.states[pickles-1][dry] = r.Start + uint16(offset)
	}
	return table
})

// seaPickleInfo 返回 pickles（1–4）与是否含水。
func seaPickleInfo(state uint16) (pickles int, waterlogged, ok bool) {
	if state == world.AirBlock {
		return 0, false, false
	}
	r := cachedSeaPickleRange()
	if !r.valid || state < r.start || state > r.end {
		return 0, false, false
	}
	entry := r.info[state-r.start]
	return entry.pickles, entry.waterlogged, true
}

// seaPickleState 返回指定数量与含水状态的海泡菜状态。
func seaPickleState(pickles int, waterlogged bool) (uint16, bool) {
	if pickles < 1 || pickles > 4 {
		return 0, false
	}
	r := cachedSeaPickleRange()
	if !r.valid {
		return 0, false
	}
	dry := 0
	if !waterlogged {
		dry = 1
	}
	return r.states[pickles-1][dry], true
}

// applySeaPickleBoneMeal 对海泡菜使用骨粉，成功增加一枚时返回 true。
func (s *Server) applySeaPickleBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	pickles, waterlogged, ok := seaPickleInfo(state)
	if !ok || !waterlogged || pickles >= 4 {
		return false
	}
	next := state + 2
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	return true
}
