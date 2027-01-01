//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 树叶衰减（原版 LeavesBlock）：
//   - 玩家放置的树叶是 persistent=true（`getStateForPlacement`），不会衰减；
//   - 自然生成的树叶（persistent=false）在原版用 distance 属性扩散
//     （updateShape → 计划刻 2 tick → updateDistance），6 格内没有原木可达时
//     distance 升到 7，下一次随机刻/计划刻即掉落消失；
//   - 衰减掉落沿用方块战利品表（树苗/木棍/苹果等，见 block_drops.go）。
//
// gmcs 的近似：不维护 distance 属性，而是在原木/树叶被移除（或爆炸摧毁）时
// 对周围 15³ 内的自然树叶做一次“6 格内是否有原木”的判定，没有则立即衰减。
// 相比原版最多约 14 tick 的连锁，表现是砍完树后树叶立刻消失。

// leafDecayRadius 是树叶判定半径（原版 distance ≤ 6 依附原木、到 7 即衰减）。
const leafDecayRadius = 6

// leafStateFlagsTable caches per-state classification flags to avoid repeated
// registry string lookups and prefix/suffix checks in decayLeavesAround.
const (
	leafFlagIsLeaf    uint8 = 1 << iota
	leafFlagIsNatural uint8 = 1 << iota
	leafFlagIsLitter  uint8 = 1 << iota
)

var leafStateFlagsTable = sync.OnceValue(func() []uint8 {
	maxState := uint16(0)
	type leafRange struct {
		r          registry.BlockStateRange
		persistent uint16
		hasPersist bool
	}
	var leafRanges []leafRange
	var litterRange registry.BlockStateRange
	hasLitter := false

	for name, state := range registry.BlockStateIDs {
		if name == "minecraft:leaf_litter" {
			if r, ok := registry.BlockStateRangeOf(state); ok {
				litterRange = r
				hasLitter = true
				if r.End > maxState {
					maxState = r.End
				}
			}
			continue
		}
		if !isLeafName(name) {
			continue
		}
		r, ok := registry.BlockStateRangeOf(state)
		if !ok {
			continue
		}
		persistent, hasPersist := registry.LeafPersistentStates[name]
		leafRanges = append(leafRanges, leafRange{r: r, persistent: persistent, hasPersist: hasPersist})
		if r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]uint8, int(maxState)+1)
	for _, lr := range leafRanges {
		for s := int(lr.r.Start); s <= int(lr.r.End); s++ {
			flags := leafFlagIsLeaf
			if !lr.hasPersist || uint16(s) != lr.persistent {
				flags |= leafFlagIsNatural
			}
			table[s] = flags
		}
	}
	if hasLitter {
		for s := int(litterRange.Start); s <= int(litterRange.End); s++ {
			table[s] |= leafFlagIsLitter
		}
	}
	return table
})

func leafStateFlags(state uint16) uint8 {
	if state == world.AirBlock {
		return 0
	}
	table := leafStateFlagsTable()
	if int(state) >= len(table) {
		return 0
	}
	return table[state]
}

// isLogState 报告方块状态是否属于 minecraft:logs 标签（含去皮原木/菌柄）。
func isLogState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return registry.BlockTagContains("minecraft:logs", state)
}

// isLeafName 报告方块名是否为树叶。
func isLeafName(name string) bool {
	return strings.HasPrefix(name, "minecraft:") && strings.HasSuffix(name, "_leaves")
}

// leafPersistentState 返回树叶方块“玩家放置”状态
// （persistent=true、distance=7、waterlogged=false）。
func leafPersistentState(name string) (uint16, bool) {
	state, ok := registry.LeafPersistentStates[name]
	return state, ok
}

// isLeafState 报告方块状态是否为树叶（含玩家放置的 persistent 变体）。
func isLeafState(state uint16) bool {
	return leafStateFlags(state)&leafFlagIsLeaf != 0
}

// isNaturalLeafState 报告该状态是否为自然生成（非 persistent）的树叶。
func isNaturalLeafState(state uint16) bool {
	return leafStateFlags(state)&leafFlagIsNatural != 0
}

// decayLeavesAround 处理方块被移除后的树叶衰减：只有被移除的方块是原木或
// 树叶时才扫描周围；6 格内没有原木的自然树叶立即衰减。
func (s *Server) decayLeavesAround(dim world.Dimension, w *world.World, x, y, z int, removed uint16) {
	if w == nil || removed == world.AirBlock || (!isLogState(removed) && !isLeafState(removed)) {
		return
	}
	r := leafDecayRadius
	minBY := y - r
	if minBY < world.WorldMinY {
		minBY = world.WorldMinY
	}
	maxBY := y + r
	maxWorldY := world.WorldMinY + world.WorldHeight - 1
	if maxBY > maxWorldY {
		maxBY = maxWorldY
	}
	if minBY > maxBY {
		return
	}
	var leavesBuf [128][3]int
	var logsBuf [64][3]int
	leaves := leavesBuf[:0]
	logs := logsBuf[:0]
	for dx := -r; dx <= r; dx++ {
		bx := x + dx
		for dz := -r; dz <= r; dz++ {
			bz := z + dz
			if !w.ChunkLoaded(bx, bz) {
				continue
			}
			for by := minBY; by <= maxBY; by++ {
				state := w.BlockAtNoLoad(bx, by, bz)
				if state == world.AirBlock {
					continue
				}
				switch {
				case isLogState(state):
					logs = append(logs, [3]int{bx, by, bz})
				case isNaturalLeafState(state):
					leaves = append(leaves, [3]int{bx, by, bz})
				}
			}
		}
	}
	for _, pos := range leaves {
		supported := false
		for _, log := range logs {
			if absInt(pos[0]-log[0]) <= r && absInt(pos[1]-log[1]) <= r && absInt(pos[2]-log[2]) <= r {
				supported = true
				break
			}
		}
		if !supported {
			s.decayLeafAt(dim, w, pos[0], pos[1], pos[2])
		}
	}
}

// isLeafLitterState 报告状态是否为 1.21.11 的 leaf_litter 方块。
func isLeafLitterState(state uint16) bool {
	return leafStateFlags(state)&leafFlagIsLitter != 0
}

// leafLitterSupportName 报告方块名能否作为 leaf_litter 的支撑面。
// 对应原版 LeafLitterBlock.canSurvive 的 isFaceSturdy(UP, FULL)；
// 这里列出完整地面方块（不含树叶/原木/流体）。
func leafLitterSupportName(name string) bool {
	switch name {
	case "minecraft:grass_block", "minecraft:dirt", "minecraft:coarse_dirt",
		"minecraft:podzol", "minecraft:moss_block", "minecraft:pale_moss_block",
		"minecraft:rooted_dirt", "minecraft:mud", "minecraft:muddy_mangrove_roots",
		"minecraft:farmland", "minecraft:mycelium", "minecraft:sand",
		"minecraft:red_sand", "minecraft:stone", "minecraft:deepslate",
		"minecraft:gravel", "minecraft:clay", "minecraft:snow_block",
		"minecraft:packed_ice", "minecraft:ice":
		return true
	}
	return false
}

// updateLeafLitterAbove 在方块被移除后处理其上方失去支撑的 leaf_litter。
// 原版 LeafLitterBlock 通过 updateShape 在支撑消失时立即破坏并掉落；
// gmcs 没有通用方块 updateShape，因此在破坏/爆炸路径显式检查。
func (s *Server) updateLeafLitterAbove(dim world.Dimension, w *world.World, x, y, z int) {
	if w == nil {
		return
	}
	aboveY := y + 1
	state := w.BlockAtNoLoad(x, aboveY, z)
	if !isLeafLitterState(state) {
		return
	}
	below := w.BlockAtNoLoad(x, y, z)
	if below != world.AirBlock {
		if belowName, ok := registry.BlockNameByState(below); ok && leafLitterSupportName(belowName) {
			return
		}
	}
	if !w.SetBlock(x, aboveY, z, world.AirBlock) {
		return
	}
	s.broadcastBlockUpdate(dim, x, aboveY, z, int32(world.AirBlock))
	s.dropBlockItem(dim, state, x, aboveY, z, item.Empty())
}

// decayLeafAt 让单个树叶位置衰减：按方块战利品表掉落并移除。
// 由 Tick goroutine（爆炸）或读循环（破坏方块）调用。
func (s *Server) decayLeafAt(dim world.Dimension, w *world.World, x, y, z int) {
	state := w.BlockAtNoLoad(x, y, z)
	if !isNaturalLeafState(state) {
		return
	}
	if !w.SetBlock(x, y, z, world.AirBlock) {
		return
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
	s.updateRedstoneAround(dim, x, y, z)
	// 原版树叶衰减使用方块战利品表（空手 = 无精准采集；时运仍然生效）。
	s.dropBlockItem(dim, state, x, y, z, item.Empty())
}
