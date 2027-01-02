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

type r1307CopperBulbEntry struct {
	// nextState[0] is target state when unpowered; nextState[1] when powered.
	nextState [2]uint16
	valid     bool
}

type r1307CopperBulbTable struct {
	minState uint16
	maxState uint16
	ok       bool
	entries  []r1307CopperBulbEntry
}

var r1307CachedCopperBulbTable = sync.OnceValue(func() r1307CopperBulbTable {
	var out r1307CopperBulbTable
	tmp := make(map[uint16][2]uint16, 32)
	first := true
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
			next := [2]uint16{st, st}
			unpowProps := cloneProps(props)
			unpowProps["powered"] = "false"
			if n, ok := registry.BlockStateWithProps(name, unpowProps); ok {
				next[0] = n
			}
			powProps := cloneProps(props)
			powProps["powered"] = "true"
			if !wasPowered {
				powProps["lit"] = boolString(!lit)
			}
			if n, ok := registry.BlockStateWithProps(name, powProps); ok {
				next[1] = n
			}
			tmp[st] = next
			if first {
				out.minState, out.maxState = st, st
				first = false
			} else {
				if st < out.minState {
					out.minState = st
				}
				if st > out.maxState {
					out.maxState = st
				}
			}
		}
	}
	if first {
		return out
	}
	out.entries = make([]r1307CopperBulbEntry, int(out.maxState-out.minState)+1)
	for st, next := range tmp {
		out.entries[st-out.minState] = r1307CopperBulbEntry{nextState: next, valid: true}
	}
	out.ok = true
	return out
})

func r1907CopperBulbLookup(state uint16) (r1307CopperBulbEntry, bool) {
	if state == world.AirBlock {
		return r1307CopperBulbEntry{}, false
	}
	t := r1307CachedCopperBulbTable()
	if !t.ok || state < t.minState || state > t.maxState {
		return r1307CopperBulbEntry{}, false
	}
	info := t.entries[state-t.minState]
	return info, info.valid
}

func isCopperBulbState(state uint16) bool {
	_, ok := r1907CopperBulbLookup(state)
	return ok
}

// refreshCopperBulb 实现 CopperBulbBlock 的红石边沿语义：
// powered 跟随邻近信号；下一次 rising edge 翻转 lit。
func (s *Server) refreshCopperBulb(w *world.World, pos [3]int, state uint16) {
	info, ok := r1907CopperBulbLookup(state)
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
