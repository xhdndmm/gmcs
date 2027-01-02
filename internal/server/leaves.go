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
// registry string lookups and prefix/suffix checks in decayLeavesAround and flora/tree checks.
const (
	leafFlagIsLeaf              uint8 = 1 << iota
	leafFlagIsNatural           uint8 = 1 << iota
	leafFlagIsLitter            uint8 = 1 << iota
	r1306LeafFlagIsLog          uint8 = 1 << iota
	r1306LeafFlagIsTagLeaf      uint8 = 1 << iota
	r1306LeafFlagIsDirt         uint8 = 1 << iota
	r1306LeafFlagIsSand         uint8 = 1 << iota
	r1306LeafFlagIsMushroomGrow uint8 = 1 << iota
)

var leafStateFlagsTable = sync.OnceValue(func() []uint8 {
	maxState := uint16(0)
	type rangeFlag struct {
		r          registry.BlockStateRange
		flags      uint8
		persistent uint16
		hasPersist bool
	}
	var entries []rangeFlag

	for name, state := range registry.BlockStateIDs {
		var flags uint8
		var persistent uint16
		hasPersist := false

		if name == "minecraft:leaf_litter" {
			flags |= leafFlagIsLitter
		}
		if isLeafName(name) {
			flags |= leafFlagIsLeaf
			persistent, hasPersist = registry.LeafPersistentStates[name]
		}
		if registry.BlockNameInTag("minecraft:logs", name) {
			flags |= r1306LeafFlagIsLog
		}
		if registry.BlockNameInTag("minecraft:leaves", name) {
			flags |= r1306LeafFlagIsTagLeaf
		}
		if registry.BlockNameInTag("minecraft:dirt", name) {
			flags |= r1306LeafFlagIsDirt
		}
		if registry.BlockNameInTag("minecraft:sand", name) {
			flags |= r1306LeafFlagIsSand
		}
		if registry.BlockNameInTag("minecraft:mushroom_grow_block", name) {
			flags |= r1306LeafFlagIsMushroomGrow
		}
		if flags == 0 {
			continue
		}
		r, ok := registry.BlockStateRangeOf(state)
		if !ok {
			continue
		}
		entries = append(entries, rangeFlag{r: r, flags: flags, persistent: persistent, hasPersist: hasPersist})
		if r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]uint8, int(maxState)+1)
	for _, e := range entries {
		isLeaf := e.flags&leafFlagIsLeaf != 0
		for s := int(e.r.Start); s <= int(e.r.End); s++ {
			f := e.flags
			if isLeaf && (!e.hasPersist || uint16(s) != e.persistent) {
				f |= leafFlagIsNatural
			}
			table[s] |= f
		}
	}
	return table
})

func r1306FlagsOf(table []uint8, state uint16) uint8 {
	if state == world.AirBlock || int(state) >= len(table) {
		return 0
	}
	return table[state]
}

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
	return leafStateFlags(state)&r1306LeafFlagIsLog != 0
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

var r2405LeafPosPool = sync.Pool{
	New: func() any {
		s := make([][3]int, 0, 256)
		return &s
	},
}

// decayLeavesAround 处理方块被移除后的树叶衰减：只有被移除的方块是原木或
// 树叶时才扫描周围；6 格内没有原木的自然树叶立即衰减。
func (s *Server) decayLeavesAround(dim world.Dimension, w *world.World, x, y, z int, removed uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	if removed == world.AirBlock {
		return
	}
	table := leafStateFlagsTable()
	if r1306FlagsOf(table, removed)&(r1306LeafFlagIsLog|leafFlagIsLeaf) == 0 {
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
	const boxSpan = leafDecayRadius*2 + 1
	sizeY := maxBY - minBY + 1
	var box [boxSpan * boxSpan * boxSpan]uint16
	minBX := x - r
	minBZ := z - r
	w.BlockBoxNoLoad(minBX, minBY, minBZ, boxSpan, sizeY, boxSpan, box[:boxSpan*sizeY*boxSpan])

	leavesPtr := r2405LeafPosPool.Get().(*[][3]int)
	leaves := (*leavesPtr)[:0]
	var logsBuf [64][3]int
	logs := logsBuf[:0]
	defer func() {
		if cap(leaves) <= 4096 {
			*leavesPtr = leaves[:0]
			r2405LeafPosPool.Put(leavesPtr)
		}
	}()

	var minLX, maxLX, minLY, maxLY, minLZ, maxLZ int
	hasLog := false
	for dx := 0; dx < boxSpan; dx++ {
		bx := minBX + dx
		xOff := dx * boxSpan * sizeY
		for dz := 0; dz < boxSpan; dz++ {
			bz := minBZ + dz
			base := xOff + dz*sizeY
			for dy := 0; dy < sizeY; dy++ {
				state := box[base+dy]
				if state == world.AirBlock {
					continue
				}
				flags := r1306FlagsOf(table, state)
				if flags&(r1306LeafFlagIsLog|leafFlagIsNatural) == 0 {
					continue
				}
				by := minBY + dy
				if flags&r1306LeafFlagIsLog != 0 {
					logs = append(logs, [3]int{bx, by, bz})
					if !hasLog {
						minLX, maxLX = bx, bx
						minLY, maxLY = by, by
						minLZ, maxLZ = bz, bz
						hasLog = true
					} else {
						if bx < minLX {
							minLX = bx
						} else if bx > maxLX {
							maxLX = bx
						}
						if by < minLY {
							minLY = by
						} else if by > maxLY {
							maxLY = by
						}
						if bz < minLZ {
							minLZ = bz
						} else if bz > maxLZ {
							maxLZ = bz
						}
					}
				} else {
					leaves = append(leaves, [3]int{bx, by, bz})
				}
			}
		}
	}
	if len(leaves) == 0 {
		return
	}
	if len(logs) == 0 {
		for _, pos := range leaves {
			s.decayLeafAt(dim, w, pos[0], pos[1], pos[2])
		}
		return
	}
	minLX -= r
	maxLX += r
	minLY -= r
	maxLY += r
	minLZ -= r
	maxLZ += r
	for _, pos := range leaves {
		if pos[0] < minLX || pos[0] > maxLX || pos[1] < minLY || pos[1] > maxLY || pos[2] < minLZ || pos[2] > maxLZ {
			s.decayLeafAt(dim, w, pos[0], pos[1], pos[2])
			continue
		}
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

var r1807LeafLitterSupportTable = sync.OnceValue(func() []bool {
	var ranges []registry.BlockStateRange
	maxState := uint16(0)
	for name, state := range registry.BlockStateIDs {
		if !leafLitterSupportName(name) {
			continue
		}
		r, ok := registry.BlockStateRangeOf(state)
		if !ok {
			continue
		}
		ranges = append(ranges, r)
		if r.End > maxState {
			maxState = r.End
		}
	}
	if len(ranges) == 0 {
		return nil
	}
	table := make([]bool, int(maxState)+1)
	for _, r := range ranges {
		for s := int(r.Start); s <= int(r.End); s++ {
			table[s] = true
		}
	}
	return table
})

func r1807IsLeafLitterSupportState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	table := r1807LeafLitterSupportTable()
	if int(state) >= len(table) {
		return false
	}
	return table[state]
}

// updateLeafLitterAbove 在方块被移除后处理其上方失去支撑的 leaf_litter。
// 原版 LeafLitterBlock 通过 updateShape 在支撑消失时立即破坏并掉落；
// gmcs 没有通用方块 updateShape，因此在破坏/爆炸路径显式检查。
func (s *Server) updateLeafLitterAbove(dim world.Dimension, w *world.World, x, y, z int) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
	if w == nil {
		return
	}
	aboveY := y + 1
	state := w.BlockAtNoLoad(x, aboveY, z)
	if !isLeafLitterState(state) {
		return
	}
	below := w.BlockAtNoLoad(x, y, z)
	if r1807IsLeafLitterSupportState(below) {
		return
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
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(y); !ok {
		return
	}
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
