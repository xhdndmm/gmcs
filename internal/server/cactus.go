//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 仙人掌生长（原版 CactusBlock.randomTick）：
//   - age < 15 时增加 age；
//   - age = 15 且上方是空气、整列高度 < 3 时，在上方生成 age=0 的仙人掌。
//
// gmcs 复用农作物的 3/4096 随机刻登记表；新长出的顶格也会登记。
const cactusBlockName = "minecraft:cactus"

// cactusAge 返回仙人掌状态 age（0–15）。仙人掌不在属性状态表中，按
// reports/blocks.json 的 16 个 age 状态（默认 age=0、连续递增）派生。
func cactusAge(state uint16) (int, bool) {
	base, ok := registry.BlockStateIDs[cactusBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != cactusBlockName || r.End-r.Start != 15 || base != r.Start {
		return 0, false
	}
	if state < r.Start || state > r.End {
		return 0, false
	}
	return int(state - r.Start), true
}

// cactusStateWithAge 返回指定 age 的仙人掌状态。
func cactusStateWithAge(age int) (uint16, bool) {
	if age < 0 || age > 15 {
		return 0, false
	}
	base, ok := registry.BlockStateIDs[cactusBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != cactusBlockName || r.End-r.Start != 15 || base != r.Start {
		return 0, false
	}
	return r.Start + uint16(age), true
}

// cactusColumnHeight 返回 (x,y,z) 所在仙人掌列的总高度（向下计数）。
func cactusColumnHeight(w *world.World, x, y, z int) int {
	height := 0
	for yy := y; yy >= world.WorldMinY; yy-- {
		name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, yy, z))
		if !ok || name != cactusBlockName {
			break
		}
		height++
	}
	for yy := y + 1; yy < world.WorldMinY+world.WorldHeight; yy++ {
		name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, yy, z))
		if !ok || name != cactusBlockName {
			break
		}
		height++
	}
	return height
}

// cactusRandomTick 推进一次仙人掌随机刻。
func (s *Server) cactusRandomTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	age, ok := cactusAge(state)
	if !ok {
		return false
	}
	if age < 15 {
		next, ok := cactusStateWithAge(age + 1)
		if !ok || !w.SetBlockLoaded(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	if cactusColumnHeight(w, x, y, z) >= 3 {
		return false
	}
	base, ok := registry.BlockStateIDs[cactusBlockName]
	if !ok || w.BlockAtNoLoad(x, y+1, z) != world.AirBlock {
		return false
	}
	if !w.SetBlockLoaded(x, y+1, z, base) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y+1, z, int32(base))
	s.registerCrop(dim, x, y+1, z)
	return true
}
