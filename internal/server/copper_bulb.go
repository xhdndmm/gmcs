//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

type copperBulbStateInfo struct {
	// nextState[0] is target state when unpowered; nextState[1] when powered.
	nextState [2]uint16
}

var cachedCopperBulbStates = sync.OnceValue(func() map[uint16]copperBulbStateInfo {
	table := make(map[uint16]copperBulbStateInfo, 32)
	for name, base := range registry.BlockStateIDs {
		if name != "minecraft:copper_bulb" && !strings.HasSuffix(name, "_copper_bulb") {
			continue
		}
		r, ok := registry.BlockStateRangeOf(base)
		if !ok || r.Name != name {
			continue
		}
		for st := r.Start; st <= r.End; st++ {
			_, props, ok := registry.StateProps(st)
			if !ok || props == nil {
				continue
			}
			wasPowered := props["powered"] == "true"
			lit := props["lit"] == "true"
			info := copperBulbStateInfo{nextState: [2]uint16{st, st}}
			unpowProps := cloneProps(props)
			unpowProps["powered"] = "false"
			if next, ok := registry.BlockStateWithProps(name, unpowProps); ok {
				info.nextState[0] = next
			}
			powProps := cloneProps(props)
			powProps["powered"] = "true"
			if !wasPowered {
				powProps["lit"] = boolString(!lit)
			}
			if next, ok := registry.BlockStateWithProps(name, powProps); ok {
				info.nextState[1] = next
			}
			table[st] = info
		}
	}
	return table
})

func isCopperBulbState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	_, ok := cachedCopperBulbStates()[state]
	return ok
}

// refreshCopperBulb 实现 CopperBulbBlock 的红石边沿语义：
// powered 跟随邻近信号；下一次 rising edge 翻转 lit。
func (s *Server) refreshCopperBulb(w *world.World, pos [3]int, state uint16) {
	if state == world.AirBlock {
		return
	}
	info, ok := cachedCopperBulbStates()[state]
	if !ok {
		return
	}
	idx := 0
	if s.bestNeighborSignal(w, pos) > 0 {
		idx = 1
	}
	next := info.nextState[idx]
	if next == state {
		return
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return
	}
	dim := w.Dimension()
	s.playRedstoneComponentSound(dim, pos, state, next)
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
}
