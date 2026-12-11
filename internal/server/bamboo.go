//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 竹子生长（原版 BambooBlock.randomTick 的简化）：
//   - age=0 时推进到 age=1；
//   - age=1 且上方是空气、整列高度 < 12 时，在上方生成 age=0 的竹子；
//   - 不模拟 leaves/stage 的随机外观变化与 16 格原版上限（取常见的 12 格）。
const bambooBlockName = "minecraft:bamboo"

// bambooAge 返回竹子 age（0/1）。状态区间 12 个，按 age×6 分组。
func bambooAge(state uint16) (int, bool) {
	base, ok := registry.BlockStateIDs[bambooBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != bambooBlockName || r.End-r.Start != 11 || base != r.Start {
		return 0, false
	}
	if state < r.Start || state > r.End {
		return 0, false
	}
	return int(state-r.Start) / 6, true
}

// bambooStateWithAge 返回保留 leaves/stage、只改 age 的状态。
func bambooStateWithAge(state uint16, age int) (uint16, bool) {
	current, ok := bambooAge(state)
	if !ok || age < 0 || age > 1 {
		return 0, false
	}
	return state + uint16((age-current)*6), true
}

// bambooColumnHeight 返回竹子列总高度。
func bambooColumnHeight(w *world.World, x, y, z int) int {
	height := 0
	for yy := y; yy >= world.WorldMinY; yy-- {
		if name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, yy, z)); !ok || name != bambooBlockName {
			break
		}
		height++
	}
	for yy := y + 1; yy < world.WorldMinY+world.WorldHeight; yy++ {
		if name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, yy, z)); !ok || name != bambooBlockName {
			break
		}
		height++
	}
	return height
}

// bambooRandomTick 推进一次竹子随机刻。
func (s *Server) bambooRandomTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	age, ok := bambooAge(state)
	if !ok {
		return false
	}
	if age == 0 {
		next, ok := bambooStateWithAge(state, 1)
		if !ok || !w.SetBlockLoaded(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	if bambooColumnHeight(w, x, y, z) >= 12 {
		return false
	}
	base, ok := registry.BlockStateIDs[bambooBlockName]
	if !ok || w.BlockAtNoLoad(x, y+1, z) != world.AirBlock || !w.SetBlockLoaded(x, y+1, z, base) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y+1, z, int32(base))
	s.registerCrop(dim, x, y+1, z)
	return true
}
