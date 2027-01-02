//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 滴水石锥（minecraft:pointed_dripstone）支撑与坠落石钟乳。
//
// 原版依据（1.21.11 PointedDripstoneBlock 反编译 efq）：
//   - canSurvive：朝上石笋看下方一格、朝下石钟乳看上方一格；支撑块需有
//     对应面完整坚固（isFaceSturdy），或为同朝向 pointed_dripstone；
//   - updateShape：支撑侧邻居变化且无法存活时安排计划刻，朝下等待 2 tick、
//     朝上等待 1 tick；
//   - tick：石笋失去支撑直接 destroyBlock 掉落；石钟乳失去支撑时从起点向下
//     把整段同朝向锥体转为 falling_block（tip/tip_merge 实体打开 hurtEntities，
//     fallDamagePerDistance = max(1 + 起点Y - 锥尖Y, 6)，最大值 40）；
//   - falling_block 落地时若 pointed_dripstone 无法存活则破坏并掉落物品，
//     不会留下悬空锥体。

const pointedDripstoneThicknessTipMerge = 0

var pointedDripstoneRangeCache = sync.OnceValue(func() struct {
	start uint16
	ok    bool
} {
	base, ok := registry.BlockStateIDs[pointedDripstoneBlockName]
	if !ok {
		return struct {
			start uint16
			ok    bool
		}{}
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != pointedDripstoneBlockName || int(r.End-r.Start) != pointedDripstoneStateCount-1 {
		return struct {
			start uint16
			ok    bool
		}{}
	}
	return struct {
		start uint16
		ok    bool
	}{start: r.Start, ok: true}
})

type r1705DripstoneTableData struct {
	sturdyTop           [1024]uint64
	waterState          uint16
	waterOK             bool
	dripstoneBlockStart uint16
	dripstoneBlockEnd   uint16
	dripstoneBlockOK    bool
}

var r1705DripstoneTables = sync.OnceValue(func() r1705DripstoneTableData {
	var d r1705DripstoneTableData
	if water, ok := registry.BlockStateIDs[waterBlockName]; ok {
		d.waterState, d.waterOK = water, true
	}
	if def, ok := registry.BlockStateIDs["minecraft:dripstone_block"]; ok {
		if r, ok := registry.BlockStateRangeOf(def); ok {
			d.dripstoneBlockStart, d.dripstoneBlockEnd, d.dripstoneBlockOK = r.Start, r.End, true
		}
	}
	for _, def := range registry.BlockStateIDs {
		r, ok := registry.BlockStateRangeOf(def)
		if !ok {
			continue
		}
		for s := int(r.Start); s <= int(r.End); s++ {
			st := uint16(s)
			if st == world.AirBlock {
				continue
			}
			for _, box := range registry.BlockStateShape(st) {
				if box.X1 == 0 && box.X2 == 16 && box.Z1 == 0 && box.Z2 == 16 && box.Y2 == 16 {
					d.sturdyTop[st>>6] |= 1 << (st & 63)
					break
				}
			}
		}
	}
	return d
})

// sturdyTopFace 近似原版 BlockState.isFaceSturdy(level, pos, UP)。
func sturdyTopFace(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	t := r1705DripstoneTables()
	return t.sturdyTop[state>>6]&(1<<(state&63)) != 0
}

// pointedDripstoneCanSurvive 对应 PointedDripstoneBlock.canSurvive。
func pointedDripstoneCanSurvive(w *world.World, x, y, z int, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok {
		return false
	}
	supportY := y - 1
	if p.stalactite {
		supportY = y + 1
	}
	if _, inRange := world.SectionIndex(supportY); !inRange {
		return false
	}
	support := w.BlockAtNoLoad(x, supportY, z)
	if support == world.AirBlock {
		return false
	}
	if sp, ok := pointedDripstonePropertiesOf(support); ok {
		return sp.stalactite == p.stalactite
	}
	if p.stalactite {
		return sturdyBottomFace(support)
	}
	return sturdyTopFace(support)
}

// pointedDripstoneDryState 返回去掉 waterlogged 的同厚度/同朝向状态。
// 原版 FallingBlockEntity.fall 创建实体时会把 WATERLOGGED 置为 false。
func pointedDripstoneDryState(state uint16) (uint16, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok {
		return 0, false
	}
	rc := pointedDripstoneRangeCache()
	if !rc.ok {
		return 0, false
	}
	offset := p.thickness * pointedDripstoneStateStride
	if p.stalactite {
		offset += 2
	}
	// waterlogged=true 在每组 4 个状态的前两位，false 在后两位。
	offset++
	return rc.start + uint16(offset), true
}

// pointedDripstoneThicknessIsTip 对应 PointedDripstoneBlock.isTip(includeMerged)。
func pointedDripstoneThicknessIsTip(thickness int) bool {
	return thickness == pointedDripstoneThicknessTip || thickness == pointedDripstoneThicknessTipMerge
}

// updatePointedDripstoneSupportAround 在方块变更后检查紧邻的滴水石锥：
// 支撑失效按原版方向延迟调度（石笋 1 tick / 石钟乳 2 tick），否则按
// calculateDripstoneThickness 重算厚度（tip/frustum/middle/base/tip_merge）。
func (s *Server) updatePointedDripstoneSupportAround(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	check := func(cy int) {
		if _, ok := world.SectionIndex(cy); !ok {
			return
		}
		state := w.BlockAtNoLoad(x, cy, z)
		if state == world.AirBlock {
			return
		}
		p, ok := pointedDripstonePropertiesOf(state)
		if !ok {
			return
		}
		if !pointedDripstoneCanSurvive(w, x, cy, z, state) {
			delay := 1
			if p.stalactite {
				delay = 2
			}
			s.scheduleRedstoneTick(dim, [3]int{x, cy, z}, delay)
			return
		}
		s.updatePointedDripstoneThicknessAt(w, dim, x, cy, z, state)
	}
	check(y + 1)
	check(y - 1)
}

// tickPointedDripstoneScheduled 结算滴水石锥支撑计划刻。
func (s *Server) tickPointedDripstoneScheduled(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok {
		return
	}
	if pointedDripstoneCanSurvive(w, pos[0], pos[1], pos[2], state) {
		return
	}
	if !p.stalactite {
		// 石笋：直接破坏并掉落自身。
		s.removeUnsupportedBlock(w, dim, pos[0], pos[1], pos[2], state)
		return
	}
	s.spawnFallingStalactite(w, dim, pos[0], pos[1], pos[2], state)
}

// spawnFallingStalactite 对应 PointedDripstoneBlock.spawnFallingStalactite：
// 从起点向下逐格把同朝向石钟乳转为 falling_block；遇到 tip/tip_merge 时
// 给该实体打开 hurtEntities 并结束。
func (s *Server) spawnFallingStalactite(w *world.World, dim world.Dimension, x, startY, z int, state uint16) {
	if w == nil || s.fallingTypeID == 0 {
		return
	}
	dt := r1705DripstoneTables()
	var (
		spawnedBuf [8]fallingBlock
		spawned    = spawnedBuf[:0]
		updatesBuf [8][3]int
		updates    = updatesBuf[:0]
	)
	curY := startY
	curState := state
	for {
		p, ok := pointedDripstonePropertiesOf(curState)
		if !ok || !p.stalactite {
			break
		}
		dryState, ok := pointedDripstoneDryState(curState)
		if !ok {
			break
		}
		s.entityMu.Lock()
		atCap := len(s.fallingBlocks) >= maxGlobalFallingBlocks
		s.entityMu.Unlock()
		if atCap {
			break
		}
		next := uint16(world.AirBlock)
		if registry.IsWaterloggedState(curState) && dt.waterOK {
			next = dt.waterState
		}
		if !w.SetBlockLoaded(x, curY, z, next) {
			break
		}
		f := &fallingBlock{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
			X: float64(x) + 0.5, Y: float64(curY), Z: float64(z) + 0.5,
			State: dryState,
		}
		isTip := pointedDripstoneThicknessIsTip(p.thickness)
		if isTip {
			length := 1 + startY - curY
			if length < 6 {
				length = 6
			}
			f.HurtEntities = true
			f.FallDamagePerDistance = float32(length)
			f.FallDamageMax = 40
		}
		spawned = append(spawned, *f)
		s.entityMu.Lock()
		if s.fallingBlocks == nil {
			s.fallingBlocks = make(map[int32]*fallingBlock)
		}
		s.fallingBlocks[f.ID] = f
		s.entityMu.Unlock()
		updates = append(updates, [3]int{x, curY, z})
		if isTip {
			break
		}
		curY--
		if !worldSectionValidY(curY) {
			break
		}
		curState = w.BlockAtNoLoad(x, curY, z)
	}
	for _, pos := range updates {
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
		s.refreshPaintingsAt(dim, pos[0], pos[1], pos[2])
	}
	for _, f := range spawned {
		s.broadcastFallingAdd(f)
	}
}

func worldSectionValidY(y int) bool {
	_, ok := world.SectionIndex(y)
	return ok
}

// fallingStalactiteDamageTypeID 返回 minecraft:falling_stalactite 同步 ID；
// 缺失时退化为 falling_anvil，保持伤害可结算。
func (s *Server) fallingStalactiteDamageTypeID() int32 {
	if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:falling_stalactite"); ok {
		return id
	}
	return s.fallingAnvilDamageTypeID()
}

// pointedDripstoneStateFor 构造指定 thickness/朝向/含水的滴水石锥状态。
func pointedDripstoneStateFor(base uint16, thickness int, stalactite, waterlogged bool) (uint16, bool) {
	rc := pointedDripstoneRangeCache()
	if !rc.ok || base < rc.start || base >= rc.start+pointedDripstoneStateCount {
		return 0, false
	}
	if thickness < 0 || thickness > 4 {
		return 0, false
	}
	offset := thickness * pointedDripstoneStateStride
	if stalactite {
		offset += 2
	}
	if !waterlogged {
		offset++
	}
	return rc.start + uint16(offset), true
}

// pointedDripstoneFluidEmpty 对应 BlockState.getFluidState().isEmpty()：
// 水/岩浆以及 waterlogged 方块都视为非空。
func pointedDripstoneFluidEmpty(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	_, hasFluid := fluidInfoForFlow(state)
	return !hasFluid
}

// pointedDripstoneSupportValid 按 tip 方向检查支撑侧方块。
func pointedDripstoneSupportValid(w *world.World, x, y, z int, stalactite bool) bool {
	supportY := y - 1
	if stalactite {
		supportY = y + 1
	}
	if _, inRange := world.SectionIndex(supportY); !inRange {
		return false
	}
	support := w.BlockAtNoLoad(x, supportY, z)
	if support == world.AirBlock {
		return false
	}
	if sp, ok := pointedDripstonePropertiesOf(support); ok {
		return sp.stalactite == stalactite
	}
	if stalactite {
		return sturdyBottomFace(support)
	}
	return sturdyTopFace(support)
}

// pointedDripstoneThickness 对应 PointedDripstoneBlock.calculateDripstoneThickness。
func pointedDripstoneThickness(w *world.World, x, y, z int, stalactite bool, merged bool) int {
	frontY := y - 1
	backY := y + 1
	if !stalactite {
		frontY = y + 1
		backY = y - 1
	}
	if _, ok := world.SectionIndex(frontY); ok {
		front := w.BlockAtNoLoad(x, frontY, z)
		if front != world.AirBlock {
			if fp, ok := pointedDripstonePropertiesOf(front); ok {
				if fp.stalactite != stalactite {
					if merged || fp.thickness == pointedDripstoneThicknessTipMerge {
						return pointedDripstoneThicknessTipMerge
					}
					return pointedDripstoneThicknessTip
				}
				if fp.thickness == pointedDripstoneThicknessTip || fp.thickness == pointedDripstoneThicknessTipMerge {
					return 2 // frustum
				}
				if _, ok := world.SectionIndex(backY); ok {
					back := w.BlockAtNoLoad(x, backY, z)
					if back != world.AirBlock {
						if bp, ok := pointedDripstonePropertiesOf(back); ok && bp.stalactite == stalactite {
							return 3 // middle
						}
					}
				}
				return 4 // base
			}
		}
	}
	return pointedDripstoneThicknessTip
}

func (s *Server) updatePointedDripstoneThicknessAt(w *world.World, dim world.Dimension, x, y, z int, state uint16) {
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok {
		return
	}
	thickness := pointedDripstoneThickness(w, x, y, z, p.stalactite, p.thickness == pointedDripstoneThicknessTipMerge)
	if thickness == p.thickness {
		return
	}
	next, ok := pointedDripstoneStateFor(state, thickness, p.stalactite, p.waterlogged)
	if !ok {
		return
	}
	if w.SetBlockLoaded(x, y, z, next) {
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
	}
}

// pointedDripstoneFindTip 返回沿 tip 方向最多 maxSteps 内的 tip。
func pointedDripstoneFindTip(w *world.World, x, y, z int, state uint16, maxSteps int) ([3]int, bool) {
	if state == world.AirBlock {
		return [3]int{}, false
	}
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok || !p.stalactite {
		return [3]int{}, false
	}
	if p.thickness == pointedDripstoneThicknessTip {
		return [3]int{x, y, z}, true
	}
	dirY := -1
	if !p.stalactite {
		dirY = 1
	}
	for i := 1; i < maxSteps; i++ {
		ty := y + dirY*i
		if _, ok := world.SectionIndex(ty); !ok {
			return [3]int{}, false
		}
		next := w.BlockAtNoLoad(x, ty, z)
		if next == world.AirBlock {
			return [3]int{}, false
		}
		np, ok := pointedDripstonePropertiesOf(next)
		if !ok || np.stalactite != p.stalactite {
			return [3]int{}, false
		}
		if np.thickness == pointedDripstoneThicknessTip {
			return [3]int{x, ty, z}, true
		}
	}
	return [3]int{}, false
}

// pointedDripstoneCanTipGrow 对应 PointedDripstoneBlock.canTipGrow：
// 尖端前方必须无流体，且为空气或朝相反方向的未合并 tip。
func pointedDripstoneCanTipGrow(w *world.World, x, y, z int, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok || p.thickness != pointedDripstoneThicknessTip {
		return false
	}
	ny := y - 1
	if !p.stalactite {
		ny = y + 1
	}
	if _, ok := world.SectionIndex(ny); !ok {
		return false
	}
	next := w.BlockAtNoLoad(x, ny, z)
	if next == world.AirBlock {
		return true
	}
	if !pointedDripstoneFluidEmpty(next) {
		return false
	}
	np, ok := pointedDripstonePropertiesOf(next)
	return ok && np.thickness == pointedDripstoneThicknessTip && np.stalactite != p.stalactite
}

// growPointedDripstone 对应 PointedDripstoneBlock.grow：
// 若前方是反向 tip 则两侧合并为 tip_merge；否则在前方空气/水中生成新 tip。
func (s *Server) growPointedDripstone(w *world.World, dim world.Dimension, x, y, z int, stalactite bool) bool {
	state := w.BlockAtNoLoad(x, y, z)
	if state == world.AirBlock {
		return false
	}
	p, ok := pointedDripstonePropertiesOf(state)
	if !ok || p.stalactite != stalactite || p.thickness != pointedDripstoneThicknessTip {
		return false
	}
	ny := y - 1
	if !stalactite {
		ny = y + 1
	}
	if _, ok := world.SectionIndex(ny); !ok {
		return false
	}
	next := w.BlockAtNoLoad(x, ny, z)
	if next != world.AirBlock {
		if np, ok := pointedDripstonePropertiesOf(next); ok &&
			np.thickness == pointedDripstoneThicknessTip && np.stalactite != stalactite {
			mergedCurrent, ok1 := pointedDripstoneStateFor(state, pointedDripstoneThicknessTipMerge, stalactite, p.waterlogged)
			mergedNext, ok2 := pointedDripstoneStateFor(next, pointedDripstoneThicknessTipMerge, np.stalactite, np.waterlogged)
			if !ok1 || !ok2 {
				return false
			}
			if !w.SetBlockLoaded(x, ny, z, mergedNext) || !w.SetBlockLoaded(x, y, z, mergedCurrent) {
				return false
			}
			s.broadcastBlockUpdate(dim, x, ny, z, int32(mergedNext))
			s.broadcastBlockUpdate(dim, x, y, z, int32(mergedCurrent))
			return true
		}
	}
	waterlogged := false
	if next != world.AirBlock {
		if !isWaterState(next) {
			return false
		}
		waterlogged = true
	}
	newState, ok := pointedDripstoneStateFor(state, pointedDripstoneThicknessTip, stalactite, waterlogged)
	if !ok || !w.SetBlockLoaded(x, ny, z, newState) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, ny, z, int32(newState))
	return true
}

// growStalagmiteBelow 对应 PointedDripstoneBlock.growStalagmiteBelow：
// 从石钟乳锥尖向下最多 10 格寻找可继续生长的石笋尖，或在合法支撑面上生成
// 新石笋尖。
func (s *Server) growStalagmiteBelow(w *world.World, dim world.Dimension, start [3]int) bool {
	for dy := 1; dy <= 10; dy++ {
		y := start[1] - dy
		if _, ok := world.SectionIndex(y); !ok {
			return false
		}
		state := w.BlockAtNoLoad(start[0], y, start[2])
		if state == world.AirBlock {
			if pointedDripstoneSupportValid(w, start[0], y, start[2], false) {
				rc := pointedDripstoneRangeCache()
				if !rc.ok {
					return false
				}
				newState, ok := pointedDripstoneStateFor(rc.start, pointedDripstoneThicknessTip, false, false)
				if !ok || !w.SetBlockLoaded(start[0], y, start[2], newState) {
					return false
				}
				s.broadcastBlockUpdate(dim, start[0], y, start[2], int32(newState))
				return true
			}
			continue
		}
		if !pointedDripstoneFluidEmpty(state) {
			return false
		}
		if p, ok := pointedDripstonePropertiesOf(state); ok && !p.stalactite &&
			p.thickness == pointedDripstoneThicknessTip &&
			pointedDripstoneCanTipGrow(w, start[0], y, start[2], state) {
			return s.growPointedDripstone(w, dim, start[0], y, start[2], false)
		}
		if !canDripThroughState(state) {
			return false
		}
	}
	return false
}

// growPointedDripstoneIfPossible 对应 PointedDripstoneBlock.growStalactiteOrStalagmiteIfPossible。
func (s *Server) growPointedDripstoneIfPossible(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	if _, ok := world.SectionIndex(y + 2); !ok {
		return false
	}
	above1 := w.BlockAtNoLoad(x, y+1, z)
	if above1 == world.AirBlock {
		return false
	}
	dt := r1705DripstoneTables()
	if !dt.dripstoneBlockOK || above1 < dt.dripstoneBlockStart || above1 > dt.dripstoneBlockEnd {
		return false
	}
	above2 := w.BlockAtNoLoad(x, y+2, z)
	if above2 == world.AirBlock {
		return false
	}
	info, ok := fluidInfoOf(above2)
	if !ok || !info.source || info.name != waterBlockName {
		return false
	}
	tip, ok := pointedDripstoneFindTip(w, x, y, z, state, 7)
	if !ok {
		return false
	}
	tipState := w.BlockAtNoLoad(tip[0], tip[1], tip[2])
	if !canDripFromPointedDripstone(tipState) || !pointedDripstoneCanTipGrow(w, tip[0], tip[1], tip[2], tipState) {
		return false
	}
	if s.nextInt(2) == 0 {
		return s.growPointedDripstone(w, dim, tip[0], tip[1], tip[2], true)
	}
	return s.growStalagmiteBelow(w, dim, tip)
}
