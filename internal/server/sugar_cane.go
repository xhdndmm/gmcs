//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const sugarCaneBlockName = "minecraft:sugar_cane"

func sugarCaneCanSurvive(w *world.World, x, y, z int) bool {
	below := w.BlockAtNoLoad(x, y-1, z)
	belowName, ok := registry.BlockNameByState(below)
	if !ok {
		return false
	}
	if belowName == sugarCaneBlockName {
		return true
	}
	// 原版 SugarCaneBlock.canSurvive：下方必须是 #minecraft:dirt 或
	// #minecraft:sand，且水平四邻在**支撑方块同一层**（y-1）存在水或
	// waterlogged 方块；不是甘蔗自身同层。
	if !registry.BlockNameInTag("minecraft:dirt", belowName) &&
		!registry.BlockNameInTag("minecraft:sand", belowName) {
		return false
	}
	for _, dir := range [][2]int{{0, -1}, {0, 1}, {-1, 0}, {1, 0}} {
		neighbor := w.BlockAtNoLoad(x+dir[0], y-1, z+dir[1])
		if isWaterState(neighbor) || registry.IsWaterloggedState(neighbor) {
			return true
		}
	}
	return false
}

// tickSugarCaneAt 实现甘蔗随机刻：最多三格高；age<15 时增加 age，
// age=15 时在顶部长出新甘蔗并把当前 age 重置为 0（原版 SugarCaneBlock）。
func (s *Server) tickSugarCaneAt(w *world.World, key containerKey, state uint16) {
	age, ok := registry.BlockStateAge(state)
	if !ok || age < 0 || age > 15 {
		return
	}
	height := 0
	for y := key.y - 1; y >= key.y-3; y-- {
		name, ok := registry.BlockNameByState(w.BlockAtNoLoad(key.x, y, key.z))
		if !ok || name != sugarCaneBlockName {
			break
		}
		height++
	}
	if height >= 3 {
		return
	}
	if age < 15 {
		next, ok := registry.BlockStateWithAge(state, age+1)
		if ok && w.SetBlock(key.x, key.y, key.z, next) {
			s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
		}
		return
	}
	above := [3]int{key.x, key.y + 1, key.z}
	if w.BlockAtNoLoad(above[0], above[1], above[2]) != world.AirBlock {
		return
	}
	top, ok := registry.BlockStateWithAge(state, 0)
	if !ok {
		return
	}
	// 先放置新顶格，再重置当前 age；顺序不影响最终状态。
	if w.SetBlock(above[0], above[1], above[2], registry.BlockStateIDs[sugarCaneBlockName]) {
		s.registerCrop(key.dim, above[0], above[1], above[2])
		s.broadcastBlockUpdate(key.dim, above[0], above[1], above[2], int32(registry.BlockStateIDs[sugarCaneBlockName]))
	}
	if w.SetBlock(key.x, key.y, key.z, top) {
		s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(top))
	}
}

// applySugarCaneBoneMeal 对甘蔗使用骨粉：最多补到三格高。原版
// SugarCaneBlock 的 Bonemealable 分支会在顶部追加新甘蔗。
func (s *Server) applySugarCaneBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	height := 1
	for y := pos[1] - 1; y >= pos[1]-2; y-- {
		name, ok := registry.BlockNameByState(w.BlockAtNoLoad(pos[0], y, pos[2]))
		if !ok || name != sugarCaneBlockName {
			break
		}
		height++
	}
	if height >= 3 {
		return false
	}
	above := [3]int{pos[0], pos[1] + 1, pos[2]}
	if w.BlockAtNoLoad(above[0], above[1], above[2]) != world.AirBlock {
		return false
	}
	base := registry.BlockStateIDs[sugarCaneBlockName]
	if !w.SetBlock(above[0], above[1], above[2], base) {
		return false
	}
	s.registerCrop(dim, above[0], above[1], above[2])
	s.broadcastBlockUpdate(dim, above[0], above[1], above[2], int32(base))
	if age, ok := registry.BlockStateAge(state); ok && age != 0 {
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
