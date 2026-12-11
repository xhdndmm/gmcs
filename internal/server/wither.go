//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// witherBreakAround 近似凋灵阶段破坏方块：每 20 tick 清理自身周围 1 格
// 内的低抗性方块。基岩、黑曜石等 explosionResistantBlocks 不会被清理。
// 调用方必须持有 entityMu。
func (s *Server) witherBreakAround(w *world.World, m *mob) {
	if w == nil || m == nil || m.Dead {
		return
	}
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 2; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				x, y, z := bx+dx, by+dy, bz+dz
				if y <= world.WorldMinY || y >= world.WorldMinY+world.WorldHeight {
					continue
				}
				state := w.BlockAtNoLoad(x, y, z)
				if state == world.AirBlock {
					continue
				}
				name, ok := registry.BlockNameByState(state)
				if !ok || explosionResistantBlocks[name] {
					continue
				}
				if w.SetBlock(x, y, z, world.AirBlock) {
					s.broadcastBlockUpdate(m.Dim, x, y, z, int32(world.AirBlock))
				}
			}
		}
	}
}
