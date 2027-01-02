//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 仙人掌生长（原版 CactusBlock.randomTick）：
//   - age < 15 时增加 age；
//   - age = 15 且上方是空气、整列高度 < 3 时，在上方生成 age=0 的仙人掌。
//
// gmcs 复用农作物的 3/4096 随机刻登记表；新长出的顶格也会登记。
const cactusBlockName = "minecraft:cactus"

var cactusRangeCached = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	base, ok := registry.BlockStateIDs[cactusBlockName]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != cactusBlockName || r.End-r.Start != 15 || base != r.Start {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

type r1907CactusRange struct {
	start uint16
	end   uint16
	ok    bool
}

var r1907CactusRangeCached = sync.OnceValue(func() r1907CactusRange {
	r, ok := cactusRangeCached()
	if !ok {
		return r1907CactusRange{}
	}
	return r1907CactusRange{start: r.Start, end: r.End, ok: true}
})

// cactusAge 返回仙人掌状态 age（0–15）。仙人掌不在属性状态表中，按
// reports/blocks.json 的 16 个 age 状态（默认 age=0、连续递增）派生。
func cactusAge(state uint16) (int, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	r := r1907CactusRangeCached()
	if !r.ok || state < r.start || state > r.end {
		return 0, false
	}
	return int(state - r.start), true
}

// cactusStateWithAge 返回指定 age 的仙人掌状态。
func cactusStateWithAge(age int) (uint16, bool) {
	if age < 0 || age > 15 {
		return 0, false
	}
	r := r1907CactusRangeCached()
	if !r.ok {
		return 0, false
	}
	return r.start + uint16(age), true
}

func r1306CactusColumnHeightAtMost(w *world.World, x, y, z int, r registry.BlockStateRange, limit int) int {
	height := 0
	for yy := y; yy >= world.WorldMinY; yy-- {
		st := w.BlockAtNoLoad(x, yy, z)
		if st < r.Start || st > r.End {
			break
		}
		height++
		if height >= limit {
			return height
		}
	}
	for yy := y + 1; yy < world.WorldMinY+world.WorldHeight; yy++ {
		st := w.BlockAtNoLoad(x, yy, z)
		if st < r.Start || st > r.End {
			break
		}
		height++
		if height >= limit {
			return height
		}
	}
	return height
}

// cactusColumnHeight 返回 (x,y,z) 所在仙人掌列的总高度（向下计数）。
func cactusColumnHeight(w *world.World, x, y, z int) int {
	r := r1907CactusRangeCached()
	if !r.ok {
		return 0
	}
	return r1306CactusColumnHeightAtMost(w, x, y, z, registry.BlockStateRange{Start: r.start, End: r.end}, world.WorldHeight)
}

// cactusRandomTick 推进一次仙人掌随机刻。
func (s *Server) cactusRandomTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	r := r1907CactusRangeCached()
	if !r.ok || state < r.start || state > r.end {
		return false
	}
	if int(state-r.start) < 15 {
		next := state + 1
		if !w.SetBlockLoaded(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	if r1306CactusColumnHeightAtMost(w, x, y, z, registry.BlockStateRange{Start: r.start, End: r.end}, 3) >= 3 {
		return false
	}
	base := r.start
	if w.BlockAtNoLoad(x, y+1, z) != world.AirBlock {
		return false
	}
	if !w.SetBlockLoaded(x, y+1, z, base) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y+1, z, int32(base))
	s.registerCrop(dim, x, y+1, z)
	return true
}
