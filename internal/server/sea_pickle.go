//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海泡菜骨粉增殖（原版 SeaPickleBlock / BonemealableBlock）：水下的海泡菜
// 使用骨粉后 pickles 1→2→3→4，最多 4 枚。gmcs 只处理已 waterlogged 的
// 海泡菜，要求方块自身处于含水状态。
const seaPickleBlockName = "minecraft:sea_pickle"

// seaPickleInfo 返回 pickles（1–4）与是否含水。
func seaPickleInfo(state uint16) (pickles int, waterlogged, ok bool) {
	base, found := registry.BlockStateIDs[seaPickleBlockName]
	if !found {
		return 0, false, false
	}
	r, found := registry.BlockStateRangeOf(base)
	if !found || r.Name != seaPickleBlockName || r.End-r.Start != 7 || base != r.Start {
		return 0, false, false
	}
	if state < r.Start || state > r.End {
		return 0, false, false
	}
	offset := int(state - r.Start)
	return offset/2 + 1, offset%2 == 0, true
}

// seaPickleState 返回指定数量与含水状态的海泡菜状态。
func seaPickleState(pickles int, waterlogged bool) (uint16, bool) {
	if pickles < 1 || pickles > 4 {
		return 0, false
	}
	base, ok := registry.BlockStateIDs[seaPickleBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != seaPickleBlockName || r.End-r.Start != 7 || base != r.Start {
		return 0, false
	}
	offset := (pickles - 1) * 2
	if !waterlogged {
		offset++
	}
	return r.Start + uint16(offset), true
}

// applySeaPickleBoneMeal 对海泡菜使用骨粉，成功增加一枚时返回 true。
func (s *Server) applySeaPickleBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	pickles, waterlogged, ok := seaPickleInfo(state)
	if !ok || !waterlogged || pickles >= 4 {
		return false
	}
	next, ok := seaPickleState(pickles+1, true)
	if !ok || !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	return true
}
