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

// 珊瑚脱水死亡（原版 CoralBlock / CoralPlantBlock / CoralFanBlock）：
// 活珊瑚六个相邻方向都没有水或 waterlogged 方块时，在约 3–4.95 秒后变成
// 对应 dead_ 珊瑚；有水时保持。gmcs 用红石计划刻队列承载这个延迟。
//
// 已知限制：计划刻不写入区块存档；区块卸载/重启后未到期的珊瑚不会继续死亡。
const (
	coralDeathDelayMin = 60
	coralDeathDelayMax = 99
)

type r1807CoralStateEntry struct {
	name      string
	deadState uint16
	hasDead   bool
	valid     bool
}

type r1807CoralTableData struct {
	minState uint16
	maxState uint16
	entries  []r1807CoralStateEntry
	ok       bool
}

var r1807CoralStateTable = sync.OnceValue(func() *r1807CoralTableData {
	data := &r1807CoralTableData{}
	tmp := make(map[uint16]r1807CoralStateEntry, 128)
	first := true
	for name, def := range registry.BlockStateIDs {
		liveName, ok := coralNameOfStateName(name)
		if !ok {
			continue
		}
		liveRange, okLive := registry.BlockStateRangeOf(def)
		if !okLive {
			continue
		}
		deadName, hasDead := deadCoralName(liveName)
		var deadBase uint16
		var deadRange registry.BlockStateRange
		var okDead bool
		if hasDead {
			if deadBase, hasDead = registry.BlockStateIDs[deadName]; hasDead {
				deadRange, okDead = registry.BlockStateRangeOf(deadBase)
			}
		}
		for state := liveRange.Start; ; state++ {
			next := deadBase
			if okDead && liveRange.End-liveRange.Start == deadRange.End-deadRange.Start {
				next = deadRange.Start + (state - liveRange.Start)
			}
			tmp[state] = r1807CoralStateEntry{
				name:      liveName,
				deadState: next,
				hasDead:   hasDead,
				valid:     true,
			}
			if first {
				data.minState, data.maxState = state, state
				first = false
			} else {
				if state < data.minState {
					data.minState = state
				}
				if state > data.maxState {
					data.maxState = state
				}
			}
			if state == liveRange.End {
				break
			}
		}
	}
	if first {
		return data
	}
	data.entries = make([]r1807CoralStateEntry, int(data.maxState-data.minState)+1)
	for st, entry := range tmp {
		data.entries[st-data.minState] = entry
	}
	data.ok = true
	return data
})

func r1807LookupCoral(t *r1807CoralTableData, state uint16) (r1807CoralStateEntry, bool) {
	if !t.ok || state < t.minState || state > t.maxState {
		return r1807CoralStateEntry{}, false
	}
	entry := t.entries[state-t.minState]
	return entry, entry.valid
}

var r1807CoralWaterTable = sync.OnceValue(func() []bool {
	maxState := uint16(0)
	for _, base := range registry.BlockStateIDs {
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]bool, int(maxState)+1)
	for st := 1; st <= int(maxState); st++ {
		u := uint16(st)
		if isWaterState(u) || registry.IsWaterloggedState(u) {
			table[st] = true
		}
	}
	return table
})

func r1807IsWaterOrWaterlogged(table []bool, state uint16) bool {
	if state == world.AirBlock || int(state) >= len(table) {
		return false
	}
	return table[state]
}

// coralNameOfState 返回活珊瑚方块名；dead_ 或非珊瑚返回 false。
func coralNameOfState(state uint16) (string, bool) {
	if state == world.AirBlock {
		return "", false
	}
	meta, ok := r1807LookupCoral(r1807CoralStateTable(), state)
	if !ok {
		return "", false
	}
	return meta.name, true
}

// deadCoralName 返回对应 dead_ 珊瑚方块名。
func deadCoralName(name string) (string, bool) {
	coral, ok := coralNameOfStateName(name)
	if !ok {
		return "", false
	}
	rest := strings.TrimPrefix(coral, "minecraft:")
	dead := "minecraft:dead_" + rest
	if _, ok := registry.BlockStateIDs[dead]; !ok {
		return "", false
	}
	return dead, true
}

// coralNameOfStateName 只按名称校验活珊瑚。
func coralNameOfStateName(name string) (string, bool) {
	if !strings.HasPrefix(name, "minecraft:") || !strings.Contains(name, "coral") || strings.Contains(name, "dead_") {
		return "", false
	}
	rest := strings.TrimPrefix(name, "minecraft:")
	if !(strings.HasSuffix(rest, "_coral") || strings.HasSuffix(rest, "_coral_block") ||
		strings.HasSuffix(rest, "_coral_fan") || strings.HasSuffix(rest, "_coral_wall_fan")) {
		return "", false
	}
	return name, true
}

// coralHasWater 报告珊瑚六邻接（含自身 waterlogged）是否有水。
func coralHasWater(w *world.World, x, y, z int, state uint16) bool {
	if w == nil {
		return false
	}
	waterTable := r1807CoralWaterTable()
	if r1807IsWaterOrWaterlogged(waterTable, state) {
		return true
	}
	for _, d := range neighborOffsets6 {
		neighbor := w.BlockAtNoLoad(x+d[0], y+d[1], z+d[2])
		if r1807IsWaterOrWaterlogged(waterTable, neighbor) {
			return true
		}
	}
	return false
}

// scheduleCoralDeathIfNeeded 检查珊瑚是否需要安排脱水死亡。
func (s *Server) scheduleCoralDeathIfNeeded(dim world.Dimension, w *world.World, x, y, z int, state uint16) {
	if _, ok := r1807LookupCoral(r1807CoralStateTable(), state); !ok || coralHasWater(w, x, y, z, state) {
		return
	}
	s.scheduleRedstoneTick(dim, [3]int{x, y, z},
		s.nextInt(coralDeathDelayMax-coralDeathDelayMin+1)+coralDeathDelayMin)
}

// tickCoral 处理珊瑚死亡计划刻。
func (s *Server) tickCoral(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	if state == world.AirBlock {
		return
	}
	meta, ok := r1807LookupCoral(r1807CoralStateTable(), state)
	if !ok || !meta.hasDead || coralHasWater(w, x, y, z, state) {
		return
	}
	next := meta.deadState
	if !w.SetBlockLoaded(x, y, z, next) {
		return
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(next))
}

// coralDeathTickRecord 是持久化的珊瑚脱水死亡计划刻。
type coralDeathTickRecord struct {
	Dimension string `json:"dimension"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Z         int    `json:"z"`
	Remaining int    `json:"remaining"`
}

// snapshotCoralDeathTicks 导出当前红石计划刻队列中全部未到期的活珊瑚死亡计划刻。
func (s *Server) snapshotCoralDeathTicks() []coralDeathTickRecord {
	s.redstoneMu.Lock()
	type pending struct {
		key       scheduledTickKey
		remaining int
	}
	var entries []pending
	for key, rem := range s.redstoneTicks {
		if due, ok := s.redstoneDue[key]; ok {
			rem = int(due - s.redstoneTickCount)
		}
		if rem > 0 {
			entries = append(entries, pending{key: key, remaining: rem})
		}
	}
	s.redstoneMu.Unlock()

	var out []coralDeathTickRecord
	for _, entry := range entries {
		w := s.worldFor(entry.key.dim)
		if w == nil {
			continue
		}
		state, loaded := w.BlockAtLoaded(entry.key.x, entry.key.y, entry.key.z)
		if !loaded {
			continue
		}
		if _, ok := coralNameOfState(state); !ok {
			continue
		}
		out = append(out, coralDeathTickRecord{
			Dimension: entry.key.dim.Name(),
			X:         entry.key.x,
			Y:         entry.key.y,
			Z:         entry.key.z,
			Remaining: entry.remaining,
		})
	}
	return out
}

// restoreCoralDeathTicks 把存档中的珊瑚死亡计划刻重新加入红石计划刻队列。
func (s *Server) restoreCoralDeathTicks(records []coralDeathTickRecord) {
	for _, rec := range records {
		dim, ok := world.ParseDimension(rec.Dimension)
		if !ok || rec.Remaining <= 0 {
			continue
		}
		s.scheduleRedstoneTick(dim, [3]int{rec.X, rec.Y, rec.Z}, rec.Remaining)
	}
}
