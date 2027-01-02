//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 竹子生长（原版 BambooBlock.randomTick 的简化）：
//   - age=0 时推进到 age=1；
//   - age=1 且上方是空气、整列高度 < 12 时，在上方生成 age=0 的竹子；
//   - 不模拟 leaves/stage 的随机外观变化与 16 格原版上限（取常见的 12 格）。
const bambooBlockName = "minecraft:bamboo"

type bambooStateRange struct {
	base  uint16
	start uint16
	end   uint16
	valid bool
}

var cachedBambooStateRange = sync.OnceValue(func() bambooStateRange {
	base, ok := registry.BlockStateIDs[bambooBlockName]
	if !ok {
		return bambooStateRange{}
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != bambooBlockName || r.End-r.Start != 11 || base != r.Start {
		return bambooStateRange{}
	}
	return bambooStateRange{base: base, start: r.Start, end: r.End, valid: true}
})

// bambooAge 返回竹子 age（0/1）。状态区间 12 个，按 age×6 分组。
func bambooAge(state uint16) (int, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	r := cachedBambooStateRange()
	if !r.valid || state < r.start || state > r.end {
		return 0, false
	}
	if state-r.start >= 6 {
		return 1, true
	}
	return 0, true
}

// bambooStateWithAge 返回保留 leaves/stage、只改 age 的状态。
func bambooStateWithAge(state uint16, age int) (uint16, bool) {
	if state == world.AirBlock || age < 0 || age > 1 {
		return 0, false
	}
	r := cachedBambooStateRange()
	if !r.valid || state < r.start || state > r.end {
		return 0, false
	}
	if state-r.start >= 6 {
		if age == 0 {
			return state - 6, true
		}
		return state, true
	}
	if age == 1 {
		return state + 6, true
	}
	return state, true
}

func r1306BambooColumnHeightAtMost(w *world.World, x, y, z int, r bambooStateRange, limit int) int {
	height := 0
	for yy := y; yy >= world.WorldMinY; yy-- {
		st := w.BlockAtNoLoad(x, yy, z)
		if st < r.start || st > r.end {
			break
		}
		height++
		if height >= limit {
			return height
		}
	}
	for yy := y + 1; yy < world.WorldMinY+world.WorldHeight; yy++ {
		st := w.BlockAtNoLoad(x, yy, z)
		if st < r.start || st > r.end {
			break
		}
		height++
		if height >= limit {
			return height
		}
	}
	return height
}

// bambooColumnHeight 返回竹子列总高度。
func bambooColumnHeight(w *world.World, x, y, z int) int {
	r := cachedBambooStateRange()
	if !r.valid {
		return 0
	}
	return r1306BambooColumnHeightAtMost(w, x, y, z, r, world.WorldHeight)
}

// bambooRandomTick 推进一次竹子随机刻。
func (s *Server) bambooRandomTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	r := cachedBambooStateRange()
	if !r.valid || state < r.start || state > r.end {
		return false
	}
	if state-r.start < 6 {
		next := state + 6
		if !w.SetBlockLoaded(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	if r1306BambooColumnHeightAtMost(w, x, y, z, r, 12) >= 12 {
		return false
	}
	if w.BlockAtNoLoad(x, y+1, z) != world.AirBlock || !w.SetBlockLoaded(x, y+1, z, r.base) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y+1, z, int32(r.base))
	s.registerCrop(dim, x, y+1, z)
	return true
}
