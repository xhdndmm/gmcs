//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// mobQueryIndex 是一次 tickMobs 期间复用的生物查询索引。
//
// 热路径里多个 AI helper 会按种类/敌对/猎物条件扫描 s.mobs（例如 128 只
// 僵尸互相扫描猎物、128 只青蛙扫描史莱姆）。原实现是每只生物每 tick
// O(N) 扫描，整体 O(N²)。索引在首次查询时扫描一次 s.mobs 建立紧凑切片，
// 之后查询只遍历相关候选；切片随 tickScratch 跨帧复用，不产生额外分配。
//
// 索引只在 tickMobs 持锁循环期间有效；测试/外部在 tick 之外直接调用查询
// helper 时走原有扫描回退。生物在 tick 中可能被删除（delete(s.mobs, id)），
// 查询仍会检查 s.mobs[candidate.ID] == candidate 以保持与原逻辑一致。
type mobQueryIndex struct {
	active bool
	ready  bool

	kindBuckets [mobKindCount][]*mob
	frogPrey    []*mob
	zombiePrey  []*mob
	hostile     []*mob
	raiderPrey  []*mob
}

// reset 在 tickMobs 加锁后调用：清空上一帧遗留候选（含指针槽位，避免
// GC 因切片底层数组保留已删除实体引用），并标记本帧可构建。
func (idx *mobQueryIndex) reset() {
	for i := range idx.kindBuckets {
		if len(idx.kindBuckets[i]) > 0 {
			clear(idx.kindBuckets[i])
			idx.kindBuckets[i] = idx.kindBuckets[i][:0]
		}
	}
	clear(idx.frogPrey)
	idx.frogPrey = idx.frogPrey[:0]
	clear(idx.zombiePrey)
	idx.zombiePrey = idx.zombiePrey[:0]
	clear(idx.hostile)
	idx.hostile = idx.hostile[:0]
	clear(idx.raiderPrey)
	idx.raiderPrey = idx.raiderPrey[:0]
	idx.active = true
	idx.ready = false
}

// deactivate 在 tickMobs 退出时调用，避免 tick 之外误用陈旧索引。
func (idx *mobQueryIndex) deactivate() {
	idx.active = false
	idx.ready = false
}

// ensureMobQueryIndexLocked 在 tickMobs 期间按需构建一次索引；tick 之外返回
// nil，调用方使用原有扫描回退。调用方必须持有 entityMu。
func (s *Server) ensureMobQueryIndexLocked() *mobQueryIndex {
	idx := &s.tickScratch.mobQuery
	if !idx.active {
		return nil
	}
	if idx.ready {
		return idx
	}
	for _, m := range s.mobs {
		if m == nil {
			continue
		}
		if int(m.Kind) < len(idx.kindBuckets) {
			idx.kindBuckets[m.Kind] = append(idx.kindBuckets[m.Kind], m)
		}
		if m.Kind == mobSlime || m.Kind == mobMagmaCube {
			idx.frogPrey = append(idx.frogPrey, m)
		}
		if isZombiePrey(m.Kind) {
			idx.zombiePrey = append(idx.zombiePrey, m)
		}
		if !mobKinds[m.Kind].passive {
			idx.hostile = append(idx.hostile, m)
		}
		if raiderPreyKind(m.Kind) {
			idx.raiderPrey = append(idx.raiderPrey, m)
		}
	}
	idx.ready = true
	return idx
}

// mobQueryCandidatesLocked 返回索引中的候选切片；tick 之外按 predicate 扫描
// s.mobs 构造临时切片（仅测试/外部调用路径）。
func (s *Server) mobQueryCandidatesLocked(indexed []*mob, idx *mobQueryIndex, match func(mobKind) bool) []*mob {
	if idx != nil {
		return indexed
	}
	var out []*mob
	for _, m := range s.mobs {
		if m != nil && match(m.Kind) {
			out = append(out, m)
		}
	}
	return out
}

// mobQueryStillPresentLocked 报告候选指针是否仍在 s.mobs 中（tick 中删除的
// 生物不参与后续 AI 查询，与原逐次扫描一致）。调用方必须持有 entityMu。
func (s *Server) mobQueryStillPresentLocked(candidate *mob) bool {
	return candidate != nil && s.mobs[candidate.ID] == candidate
}
