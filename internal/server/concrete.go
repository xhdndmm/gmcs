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

type concreteTables struct {
	nameByPowderName map[string]string
	minPowderState   uint16
	maxPowderState   uint16
	hasPowderRange   bool
	stateByOffset    []uint16
	validByOffset    []bool
}

var cachedConcreteTables = sync.OnceValue(func() concreteTables {
	nameMap := make(map[string]string, 16)
	stateMap := make(map[uint16]uint16, 16)
	const powderSuffix = "_concrete_powder"
	var minSt, maxSt uint16
	first := true
	for name, powderID := range registry.BlockStateIDs {
		if !strings.HasSuffix(name, powderSuffix) {
			continue
		}
		concreteName := strings.TrimSuffix(name, "_powder")
		concreteID, ok := registry.BlockStateIDs[concreteName]
		if !ok {
			continue
		}
		nameMap[name] = concreteName
		if r, ok := registry.BlockStateRangeOf(powderID); ok && r.Name == name {
			for st := r.Start; st <= r.End; st++ {
				stateMap[st] = concreteID
				if first {
					minSt, maxSt = st, st
					first = false
				} else {
					if st < minSt {
						minSt = st
					}
					if st > maxSt {
						maxSt = st
					}
				}
			}
		} else {
			stateMap[powderID] = concreteID
			if first {
				minSt, maxSt = powderID, powderID
				first = false
			} else {
				if powderID < minSt {
					minSt = powderID
				}
				if powderID > maxSt {
					maxSt = powderID
				}
			}
		}
	}
	out := concreteTables{
		nameByPowderName: nameMap,
	}
	if !first {
		size := int(maxSt-minSt) + 1
		out.minPowderState = minSt
		out.maxPowderState = maxSt
		out.hasPowderRange = true
		out.stateByOffset = make([]uint16, size)
		out.validByOffset = make([]bool, size)
		for st, cid := range stateMap {
			idx := int(st - minSt)
			out.stateByOffset[idx] = cid
			out.validByOffset[idx] = true
		}
	}
	return out
})

// 混凝土粉末遇水凝固（原版 ConcretePowderBlock）：
//   - 方块放到水中时直接变成对应颜色的混凝土；
//   - 下落中的粉末接触水/岩浆时在落点凝固成混凝土方块，而不是掉成物品。
//
// 不处理“水流入粉末所在格”的扩散路径；gmcs 的流体 tick/方块更新尚未完整
// 覆盖该场景（见 docs/TODO 的流体限制）。
func concreteBlockName(powderName string) (string, bool) {
	name, ok := cachedConcreteTables().nameByPowderName[powderName]
	return name, ok
}

// concreteStateForPowderState 把混凝土粉末方块状态转换成对应混凝土状态。
func concreteStateForPowderState(state uint16) (uint16, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	t := r1907ConcreteStateTable()
	if !t.hasPowderRange || state < t.minPowderState || state > t.maxPowderState {
		return 0, false
	}
	cid := t.stateByOffset[state-t.minPowderState]
	if cid == 0 {
		return 0, false
	}
	return cid, true
}

type r1907ConcreteTable struct {
	minPowderState uint16
	maxPowderState uint16
	hasPowderRange bool
	stateByOffset  []uint16
}

var r1907ConcreteStateTable = sync.OnceValue(func() r1907ConcreteTable {
	t := cachedConcreteTables()
	if !t.hasPowderRange {
		return r1907ConcreteTable{}
	}
	size := len(t.stateByOffset)
	flat := make([]uint16, size)
	for i := 0; i < size; i++ {
		if t.validByOffset[i] {
			flat[i] = t.stateByOffset[i]
		}
	}
	return r1907ConcreteTable{
		minPowderState: t.minPowderState,
		maxPowderState: t.maxPowderState,
		hasPowderRange: true,
		stateByOffset:  flat,
	}
})

// concreteAdjacentWater 报告 6 邻接是否有水/waterlogged 方块。原版混凝土
// 粉末放在水旁也会凝固；这里不细分 waterlogged 方块可流水方向。
func concreteAdjacentWater(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	for _, d := range neighborOffsets6 {
		state := w.BlockAtNoLoad(x+d[0], y+d[1], z+d[2])
		if r1907IsWaterOrWaterlogged(state) {
			return true
		}
	}
	return false
}
