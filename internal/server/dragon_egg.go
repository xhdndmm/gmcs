//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var dragonEggMu sync.Mutex

type r2007DragonEggStateEntry struct {
	id uint16
	ok bool
}

var r2007DragonEggState = sync.OnceValue(func() r2007DragonEggStateEntry {
	id, ok := registry.BlockStateIDs["minecraft:dragon_egg"]
	return r2007DragonEggStateEntry{id: id, ok: ok}
})

// teleportDragonEgg 复刻 DragonEggBlock 被玩家击打时的随机瞬移：
// 在 15×7×15 范围内寻找空气方块，把龙蛋移动过去并广播两端方块更新。
// 找不到合法位置时保持原方块不变。
func (s *Server) teleportDragonEgg(w *world.World, dim world.Dimension, x, y, z int) bool {
	if s == nil || w == nil {
		return false
	}
	if _, valid := world.SectionIndex(y); !valid {
		return false
	}
	eggEntry := r2007DragonEggState()
	if !eggEntry.ok {
		return false
	}
	egg := eggEntry.id
	dragonEggMu.Lock()
	defer dragonEggMu.Unlock()
	if w.BlockAtNoLoad(x, y, z) != egg {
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
		if !s.insideBorder(float64(nx)+0.5, float64(nz)+0.5) {
			continue
		}
		if w.BlockAtNoLoad(nx, ny, nz) != world.AirBlock {
			continue
		}
		if w.BlockAtNoLoad(x, y, z) != egg {
			return false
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
