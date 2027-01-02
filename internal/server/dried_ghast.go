//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var (
	driedGhastRangeOnce sync.Once
	driedGhastBaseState uint16
	driedGhastRangeOK   bool
)

func initDriedGhastStateRange() {
	driedGhastRangeOnce.Do(func() {
		def, ok := registry.BlockStateIDs[driedGhastBlockName]
		if !ok || def == 0 {
			return
		}
		base := def - 1
		if name, ok := registry.BlockNameByState(base); !ok || name != driedGhastBlockName {
			return
		}
		if name, ok := registry.BlockNameByState(base + driedGhastStateCount - 1); !ok || name != driedGhastBlockName {
			return
		}
		driedGhastBaseState = base
		driedGhastRangeOK = true
	})
}

// 干燥恶魂（minecraft:dried_ghast）的水合与复活。
//
// 对照 1.21.11 reports/blocks.json：状态属性为 facing（north/south/west/east）×
// hydration（0–3）× waterlogged（true/false），共 32 个状态。属性按名称排序、
// 最后一项变化最快，因此状态 ID = 默认状态 - 1 + facing×8 + hydration×2 +
// (waterlogged ? 0 : 1)：默认状态是 facing=north、hydration=0、
// waterlogged=false，即方块状态范围的起点 + 1。
//
// 已实现：
//   - 水中的干燥恶魂（waterlogged=true）按阶段推进 hydration 0→3，每次推进
//     写回方块状态并广播方块更新（客户端据此显示逐阶段的水合外观）；
//   - hydration 达到 3 后再等待一个阶段，方块变为空气，并在原位生成一只
//     幼年快乐恶魂（minecraft:happy_ghast）；
//   - 离开水（waterlogged=false）时暂停计时，已完成的 hydration 阶段保留在
//     方块状态里。
//
// 近似与未验证项：
//   - 原版的阶段推进与复活由方块计划刻（scheduled tick）驱动，gmcs 没有方块
//     计划刻的分派与持久化，因此用服务器内存表按 tick 推进：重启或区块卸载
//     后计时从 0 重新开始（hydration 阶段本身随方块状态持久化）。
//   - 阶段时长取 5 分钟/阶段、复活再 5 分钟（原版数值未能确认），属近似。
//   - 原版是否要求“完全没入水中”还是 waterlogged 即可推进未能确认；这里只认
//     方块状态的 waterlogged=true（在水中放置方块时由通用含水放置规则设置）。
//   - 复活的快乐恶魂按幼年生成（服务端 Baby=true），但 mobKinds 里
//     minecraft:happy_ghast 未标记为 ageable，Baby 标记不会作为实体元数据
//     同步给客户端（原版 Ghastling 是幼年形态）；幼年外观未实现。
const (
	// driedGhastBlockName 是干燥恶魂方块名。
	driedGhastBlockName = "minecraft:dried_ghast"
	// driedGhastMaxHydration 是 hydration 属性的最大值（0–3）。
	driedGhastMaxHydration = 3
	// driedGhastFacingStride 是 facing 属性在状态 ID 中的步长。
	driedGhastFacingStride = 8
	// driedGhastHydrationStride 是 hydration 属性的步长。
	driedGhastHydrationStride = 2
	// driedGhastStateCount 是干燥恶魂的状态总数（4 × 4 × 2）。
	driedGhastStateCount = driedGhastFacingStride * 4
	// driedGhastHydrationTicks 是推进一个水合阶段所需的 tick（近似 5 分钟）。
	driedGhastHydrationTicks int32 = 5 * 60 * 20
	// driedGhastReviveTicks 是完全水合后复活为快乐恶魂所需的 tick（近似 5 分钟）。
	driedGhastReviveTicks int32 = 5 * 60 * 20
)

// driedGhastStateInfo 是干燥恶魂方块状态解码出的属性。
type driedGhastStateInfo struct {
	facing      string
	hydration   int
	waterlogged bool
}

// driedGhastState 按属性返回干燥恶魂方块状态。
func driedGhastState(facing string, hydration int, waterlogged bool) (uint16, bool) {
	initDriedGhastStateRange()
	if !driedGhastRangeOK {
		return 0, false
	}
	facingOrdinal, ok := horizontalFacingOrdinal(facing)
	if !ok || hydration < 0 || hydration > driedGhastMaxHydration {
		return 0, false
	}
	offset := facingOrdinal*driedGhastFacingStride + hydration*driedGhastHydrationStride
	if !waterlogged {
		offset++
	}
	return driedGhastBaseState + uint16(offset), true
}

// driedGhastStateOf 解码干燥恶魂方块状态；其它方块返回 false。
func driedGhastStateOf(state uint16) (driedGhastStateInfo, bool) {
	initDriedGhastStateRange()
	if !driedGhastRangeOK || state < driedGhastBaseState || state >= driedGhastBaseState+driedGhastStateCount {
		return driedGhastStateInfo{}, false
	}
	offset := int(state - driedGhastBaseState)
	info := driedGhastStateInfo{facing: horizontalFacings[offset/driedGhastFacingStride]}
	offset %= driedGhastFacingStride
	info.hydration = offset / driedGhastHydrationStride
	info.waterlogged = offset%driedGhastHydrationStride == 0
	return info, true
}

// isDriedGhastState 报告方块状态是否为干燥恶魂（区块加载扫描用）。
func isDriedGhastState(state uint16) bool {
	initDriedGhastStateRange()
	return driedGhastRangeOK && state >= driedGhastBaseState && state < driedGhastBaseState+driedGhastStateCount
}

// driedGhastProgress 是一个干燥恶魂的运行时计时（当前阶段已累计的 tick）。
type driedGhastProgress struct {
	ticks int32
}

// registerDriedGhast 把方块位置加入水合计时表（已存在时保持不变）。
func (s *Server) registerDriedGhast(dim world.Dimension, pos [3]int) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.driedGhastMu.Lock()
	if s.driedGhasts == nil {
		s.driedGhasts = make(map[containerKey]*driedGhastProgress)
	}
	if _, ok := s.driedGhasts[key]; !ok {
		s.driedGhasts[key] = &driedGhastProgress{}
	}
	s.driedGhastMu.Unlock()
}

// unregisterDriedGhast 从水合计时表移除方块位置。
func (s *Server) unregisterDriedGhast(dim world.Dimension, pos [3]int) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.driedGhastMu.Lock()
	delete(s.driedGhasts, key)
	s.driedGhastMu.Unlock()
}

// driedGhastProgressOf 返回并可选地累加位置的计时值。
func (s *Server) driedGhastProgressOf(dim world.Dimension, pos [3]int, add int32) int32 {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.driedGhastMu.Lock()
	defer s.driedGhastMu.Unlock()
	if s.driedGhasts == nil {
		return 0
	}
	entry := s.driedGhasts[key]
	if entry == nil {
		return 0
	}
	if add > 0 {
		entry.ticks += add
	}
	return entry.ticks
}

// setDriedGhastProgress 覆盖位置的计时值。
func (s *Server) setDriedGhastProgress(dim world.Dimension, pos [3]int, ticks int32) {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.driedGhastMu.Lock()
	if s.driedGhasts == nil {
		s.driedGhasts = make(map[containerKey]*driedGhastProgress)
	}
	entry := s.driedGhasts[key]
	if entry == nil {
		entry = &driedGhastProgress{}
		s.driedGhasts[key] = entry
	}
	entry.ticks = ticks
	s.driedGhastMu.Unlock()
}

// driedGhastCount 返回当前登记的水合计时条目数（测试与诊断用）。
func (s *Server) driedGhastCount() int {
	s.driedGhastMu.Lock()
	defer s.driedGhastMu.Unlock()
	return len(s.driedGhasts)
}

// tickDriedGhasts 推进全部已登记干燥恶魂 elapsed tick。服务器每 tick 传 1；
// 测试可传入更大的值一次推进多个阶段。
func (s *Server) tickDriedGhasts(elapsed int32) {
	if elapsed <= 0 {
		return
	}
	s.driedGhastMu.Lock()
	n := len(s.driedGhasts)
	if n == 0 {
		s.driedGhastMu.Unlock()
		return
	}
	var stackBuf [8]containerKey
	keys := stackBuf[:0]
	if n > len(stackBuf) {
		keys = make([]containerKey, 0, n)
	}
	for key := range s.driedGhasts {
		keys = append(keys, key)
	}
	s.driedGhastMu.Unlock()
	for _, key := range keys {
		s.tickDriedGhastAt(key, elapsed)
	}
}

func (s *Server) r1808AdvanceDriedGhastProgress(key containerKey, elapsed int32) (int32, bool) {
	s.driedGhastMu.Lock()
	if s.driedGhasts == nil {
		s.driedGhastMu.Unlock()
		return 0, false
	}
	entry := s.driedGhasts[key]
	if entry == nil {
		s.driedGhastMu.Unlock()
		return 0, false
	}
	if elapsed > 0 {
		entry.ticks += elapsed
	}
	ticks := entry.ticks
	s.driedGhastMu.Unlock()
	return ticks, true
}

func (s *Server) r1808ResetDriedGhastProgressIfNonZero(key containerKey) {
	s.driedGhastMu.Lock()
	if s.driedGhasts != nil {
		if entry := s.driedGhasts[key]; entry != nil && entry.ticks != 0 {
			entry.ticks = 0
		}
	}
	s.driedGhastMu.Unlock()
}

// tickDriedGhastAt 推进单个干燥恶魂：未加载区块中的条目视为冻结（并删除，
// 区块重新加载时由 registerLoadedChunkBlocks 重新登记），方块已不是干燥恶魂
// 时删除条目。
func (s *Server) tickDriedGhastAt(key containerKey, elapsed int32) {
	pos := [3]int{key.x, key.y, key.z}
	w := s.worldFor(key.dim)
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		s.unregisterDriedGhast(key.dim, pos)
		return
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	info, ok := driedGhastStateOf(current)
	if !ok {
		s.unregisterDriedGhast(key.dim, pos)
		return
	}
	if !info.waterlogged {
		// 离开水：暂停计时，已完成的 hydration 阶段保留在方块状态里。
		s.r1808ResetDriedGhastProgressIfNonZero(key)
		return
	}
	progress, present := s.r1808AdvanceDriedGhastProgress(key, elapsed)
	if !present {
		return
	}
	changed := false
	for {
		if info.hydration < driedGhastMaxHydration {
			if progress < driedGhastHydrationTicks {
				break
			}
			progress -= driedGhastHydrationTicks
			changed = true
			info.hydration++
			next, ok := driedGhastState(info.facing, info.hydration, info.waterlogged)
			if !ok || !w.SetBlock(pos[0], pos[1], pos[2], next) {
				break
			}
			s.broadcastBlockUpdate(key.dim, pos[0], pos[1], pos[2], int32(next))
			continue
		}
		if progress < driedGhastReviveTicks {
			break
		}
		// 完全水合的干燥恶魂复活为幼年快乐恶魂。
		s.reviveDriedGhast(key, w, pos)
		return
	}
	if changed {
		s.setDriedGhastProgress(key.dim, pos, progress)
	}
}

// reviveDriedGhast 把完全水合的干燥恶魂变为空气，并在原位生成幼年快乐恶魂。
func (s *Server) reviveDriedGhast(key containerKey, w *world.World, pos [3]int) {
	if !w.SetBlock(pos[0], pos[1], pos[2], world.AirBlock) {
		return
	}
	s.broadcastBlockUpdate(key.dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
	s.unregisterDriedGhast(key.dim, pos)
	// 原版由干燥恶魂复活出幼年快乐恶魂（Ghastling），这里按幼年生成。
	s.addBabyMob(key.dim, mobHappyGhast, float64(pos[0])+0.5, float64(pos[1]), float64(pos[2])+0.5)
}
