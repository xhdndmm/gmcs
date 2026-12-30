//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// teleportDragonEgg 复刻 DragonEggBlock 被玩家击打时的随机瞬移：
// 在 15×7×15 范围内寻找空气方块，把龙蛋移动过去并广播两端方块更新。
// 找不到合法位置时保持原方块不变。
func (s *Server) teleportDragonEgg(w *world.World, dim world.Dimension, x, y, z int) bool {
	egg, ok := registry.BlockStateIDs["minecraft:dragon_egg"]
	if !ok {
		return false
	}
	for attempt := 0; attempt < 16; attempt++ {
		nx := x + int(s.nextRandom()%31) - 15
		ny := y + int(s.nextRandom()%15) - 7
		nz := z + int(s.nextRandom()%31) - 15
		if nx == x && ny == y && nz == z {
			continue
		}
		if _, valid := world.SectionIndex(ny); !valid {
			continue
		}
		if w.BlockAtNoLoad(nx, ny, nz) != world.AirBlock {
			continue
		}
		if !w.SetBlock(nx, ny, nz, egg) {
			continue
		}
		if w.SetBlock(x, y, z, world.AirBlock) {
			s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
		}
		s.broadcastBlockUpdate(dim, nx, ny, nz, int32(egg))
		return true
	}
	return false
}
