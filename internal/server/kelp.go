//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海带生长（原版 KelpBlock.randomTick 的简化）：
//   - age < 25 时递增 age；
//   - age = 25 且上方是水时，在上方生成 age=0 的海带（替换水）；
//   - 不模拟水面高度/海带顶部 leaves 细节。
const (
	kelpBlockName = "minecraft:kelp"
	kelpMaxAge    = 25
)

var kelpRangeCached = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	base, ok := registry.BlockStateIDs[kelpBlockName]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != kelpBlockName || r.End-r.Start != kelpMaxAge || base != r.Start {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

var waterSourceStateCached = sync.OnceValues(func() (uint16, bool) {
	return fluidSourceState(waterBlockName)
})

type r1907KelpCache struct {
	start       uint16
	end         uint16
	waterSource uint16
	ok          bool
	hasWater    bool
}

var r1907KelpCacheVal = sync.OnceValue(func() r1907KelpCache {
	r, ok := kelpRangeCached()
	if !ok {
		return r1907KelpCache{}
	}
	ws, hasWater := waterSourceStateCached()
	return r1907KelpCache{
		start:       r.Start,
		end:         r.End,
		waterSource: ws,
		ok:          true,
		hasWater:    hasWater,
	}
})

// kelpAge 返回海带 age（0–25）。海带不在属性状态表中，状态区间 26 个。
func kelpAge(state uint16) (int, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	c := r1907KelpCacheVal()
	if !c.ok || state < c.start || state > c.end {
		return 0, false
	}
	return int(state - c.start), true
}

// kelpStateWithAge 返回指定 age 的海带状态。
func kelpStateWithAge(age int) (uint16, bool) {
	if age < 0 || age > kelpMaxAge {
		return 0, false
	}
	c := r1907KelpCacheVal()
	if !c.ok {
		return 0, false
	}
	return c.start + uint16(age), true
}

func r1306KelpColumnHeightAtMost(w *world.World, x, y, z int, r registry.BlockStateRange, limit int) int {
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

// kelpColumnHeight 返回海带列总高度。
func kelpColumnHeight(w *world.World, x, y, z int) int {
	if w == nil {
		return 0
	}
	if _, ok := world.SectionIndex(y); !ok {
		return 0
	}
	c := r1907KelpCacheVal()
	if !c.ok {
		return 0
	}
	return r1306KelpColumnHeightAtMost(w, x, y, z, registry.BlockStateRange{Start: c.start, End: c.end}, world.WorldHeight)
}

// kelpRandomTick 推进一次海带随机刻。
func (s *Server) kelpRandomTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if state == world.AirBlock {
		return false
	}
	c := r1907KelpCacheVal()
	if !c.ok || state < c.start || state > c.end {
		return false
	}
	if int(state-c.start) < kelpMaxAge {
		next := state + 1
		if !w.SetBlock(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	if r1306KelpColumnHeightAtMost(w, x, y, z, registry.BlockStateRange{Start: c.start, End: c.end}, kelpMaxAge) >= kelpMaxAge {
		return false
	}
	// 原版 KelpBlock.canGrowInto：仅允许长入完整水源方块（level == 0），
	// 浅层流水或非水方块阻止海带继续向上生长。
	if !c.hasWater || w.BlockAtNoLoad(x, y+1, z) != c.waterSource {
		return false
	}
	base := c.start
	if !w.SetBlock(x, y+1, z, base) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y+1, z, int32(base))
	s.registerCrop(dim, x, y+1, z)
	return true
}
