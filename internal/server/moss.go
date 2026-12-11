//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 苔藓块骨粉（原版 MossBlock / BonemealableBlock 的简化）：把周围 3×3×3
// 内的石头类方块替换为苔藓块。原版还会生成草、杜鹃花丛与苔藓地毯，本实现
// 只覆盖方块替换，未实现植被生成。
var mossReplaceable = map[string]bool{
	"minecraft:stone": true, "minecraft:granite": true, "minecraft:diorite": true,
	"minecraft:andesite": true, "minecraft:tuff": true, "minecraft:deepslate": true,
	"minecraft:dirt": true, "minecraft:coarse_dirt": true, "minecraft:rooted_dirt": true,
}

func (s *Server) applyMossBoneMeal(w *world.World, dim world.Dimension, pos [3]int) bool {
	moss, ok := registry.BlockStateIDs["minecraft:moss_block"]
	if !ok {
		return false
	}
	changed := false
	for dy := -1; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				x, y, z := pos[0]+dx, pos[1]+dy, pos[2]+dz
				name, ok := registry.BlockNameByState(w.BlockAtNoLoad(x, y, z))
				if !ok || !mossReplaceable[name] {
					continue
				}
				if w.SetBlock(x, y, z, moss) {
					s.broadcastBlockUpdate(dim, x, y, z, int32(moss))
					changed = true
				}
			}
		}
	}
	return changed
}
