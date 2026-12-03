//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"

	"gmcs/internal/world"
)

// isInfestedBlockName 报告方块是否为蠹虫藏身的 infested_* 方块。
func isInfestedBlockName(name string) bool {
	return strings.HasPrefix(name, "minecraft:infested_")
}

// silverfishCanHide 在蠹虫附近搜索可藏身的 infested 方块。
// 范围对照原版 Silverfish.SilverfishMergeWithStoneGoal：y ±5、x/z ±10。
func (s *Server) silverfishCanHide(w *world.World, m *mob) bool {
	x, y, z := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	for dy := -5; dy <= 5; dy++ {
		for dx := -10; dx <= 10; dx++ {
			for dz := -10; dz <= 10; dz++ {
				if _, ok := world.SectionIndex(y + dy); !ok {
					continue
				}
				state := w.BlockAt(x+dx, y+dy, z+dz)
				if name, ok := s.blockNameOf(state); ok && isInfestedBlockName(name) {
					return true
				}
			}
		}
	}
	return false
}

// spawnSilverfishFromInfested 在 infested 方块被移除时生成蠹虫。
func (s *Server) spawnSilverfishFromInfested(dim world.Dimension, state uint16, x, y, z int) {
	name, ok := s.blockNameOf(state)
	if !ok || !isInfestedBlockName(name) {
		return
	}
	s.addMob(dim, mobSilverfish, float64(x)+0.5, float64(y), float64(z)+0.5)
}
