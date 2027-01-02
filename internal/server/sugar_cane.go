//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const sugarCaneBlockName = "minecraft:sugar_cane"

var sugarCaneHorizDirs = [4][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}}

var sugarCaneRangeCached = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	base, ok := registry.BlockStateIDs[sugarCaneBlockName]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != sugarCaneBlockName {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

type r1907SugarCaneInfo struct {
	start        uint16
	end          uint16
	ok           bool
	contiguous16 bool
}

var r1907SugarCaneInfoCached = sync.OnceValue(func() r1907SugarCaneInfo {
	r, ok := sugarCaneRangeCached()
	if !ok {
		return r1907SugarCaneInfo{}
	}
	return r1907SugarCaneInfo{
		start:        r.Start,
		end:          r.End,
		ok:           true,
		contiguous16: r.End-r.Start == 15,
	}
})

func isSugarCaneState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	info := r1907SugarCaneInfoCached()
	return info.ok && state >= info.start && state <= info.end
}

func sugarCaneCanSurvive(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(y - 1); !ok {
		return false
	}
	below := w.BlockAtNoLoad(x, y-1, z)
	if below == world.AirBlock {
		return false
	}
	if isSugarCaneState(below) {
		return true
	}
	// 原版 SugarCaneBlock.canSurvive：下方必须是 #minecraft:dirt 或
	// #minecraft:sand，且水平四邻在**支撑方块同一层**（y-1）存在水或
	// waterlogged 方块；不是甘蔗自身同层。
	if leafStateFlags(below)&(r1306LeafFlagIsDirt|r1306LeafFlagIsSand) == 0 {
		return false
	}
	for _, dir := range sugarCaneHorizDirs {
		neighbor := w.BlockAtNoLoad(x+dir[0], y-1, z+dir[1])
		if r1907IsWaterOrWaterlogged(neighbor) {
			return true
		}
	}
	return false
}

// tickSugarCaneAt 实现甘蔗随机刻：最多三格高；age<15 时增加 age，
// age=15 时在顶部长出新甘蔗并把当前 age 重置为 0（原版 SugarCaneBlock）。
func (s *Server) tickSugarCaneAt(w *world.World, key containerKey, state uint16) {
	if s == nil || w == nil {
		return
	}
	if _, ok := world.SectionIndex(key.y); !ok {
		return
	}
	info := r1907SugarCaneInfoCached()
	if !info.ok || state < info.start || state > info.end {
		return
	}
	var age int
	if info.contiguous16 {
		age = int(state - info.start)
	} else {
		var ok bool
		age, ok = registry.BlockStateAge(state)
		if !ok || age < 0 || age > 15 {
			return
		}
	}
	height := 0
	for y := key.y - 1; y >= key.y-3; y-- {
		st := w.BlockAtNoLoad(key.x, y, key.z)
		if st < info.start || st > info.end {
			break
		}
		height++
	}
	if height >= 3 {
		return
	}
	if age < 15 {
		var next uint16
		var ok bool
		if info.contiguous16 {
			next, ok = state+1, true
		} else {
			next, ok = registry.BlockStateWithAge(state, age+1)
		}
		if ok && w.SetBlock(key.x, key.y, key.z, next) {
			s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
		}
		return
	}
	aboveX, aboveY, aboveZ := key.x, key.y+1, key.z
	if w.BlockAtNoLoad(aboveX, aboveY, aboveZ) != world.AirBlock {
		return
	}
	top := info.start
	if !info.contiguous16 {
		var ok bool
		top, ok = registry.BlockStateWithAge(state, 0)
		if !ok {
			return
		}
	}
	// 先放置新顶格，再重置当前 age；顺序不影响最终状态。
	if w.SetBlock(aboveX, aboveY, aboveZ, info.start) {
		s.registerCrop(key.dim, aboveX, aboveY, aboveZ)
		s.broadcastBlockUpdate(key.dim, aboveX, aboveY, aboveZ, int32(info.start))
	}
	if w.SetBlock(key.x, key.y, key.z, top) {
		s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(top))
	}
}

// applySugarCaneBoneMeal 对甘蔗使用骨粉：最多补到三格高。原版
// SugarCaneBlock 的 Bonemealable 分支会在顶部追加新甘蔗。
func (s *Server) applySugarCaneBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	info := r1907SugarCaneInfoCached()
	if !info.ok {
		return false
	}
	height := 1
	for y := pos[1] - 1; y >= pos[1]-2; y-- {
		st := w.BlockAtNoLoad(pos[0], y, pos[2])
		if st < info.start || st > info.end {
			break
		}
		height++
	}
	if height >= 3 {
		return false
	}
	aboveX, aboveY, aboveZ := pos[0], pos[1]+1, pos[2]
	if w.BlockAtNoLoad(aboveX, aboveY, aboveZ) != world.AirBlock {
		return false
	}
	if !w.SetBlock(aboveX, aboveY, aboveZ, info.start) {
		return false
	}
	s.registerCrop(dim, aboveX, aboveY, aboveZ)
	s.broadcastBlockUpdate(dim, aboveX, aboveY, aboveZ, int32(info.start))
	if info.contiguous16 {
		if state >= info.start && state <= info.end && state != info.start {
			if w.SetBlock(pos[0], pos[1], pos[2], info.start) {
				s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(info.start))
			}
		}
	} else if age, ok := registry.BlockStateAge(state); ok && age != 0 {
		if reset, ok := registry.BlockStateWithAge(state, 0); ok {
			if w.SetBlock(pos[0], pos[1], pos[2], reset) {
				s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(reset))
			}
		}
	}
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}
