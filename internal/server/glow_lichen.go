//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// glowLichenFaceBit 是 1.21.11 reports/blocks.json 中 glow_lichen 的单面
// 状态位（7 个布尔属性按 down/east/north/south/up/waterlogged/west 排列，
// 每个属性占一位；单个面的状态 = 区间起点 + 127 - bit）。
var glowLichenFaceBit = map[string]uint16{
	"down": 64, "east": 32, "north": 16, "south": 8, "up": 4, "west": 1,
}

// glowLichenStateForFace 返回只在一个方向附着、未含水的发光地衣状态。
// 布局不满足 reports 中的 128 状态区间时 fail-closed。
func glowLichenStateForFace(face string) (uint16, bool) {
	bit, ok := glowLichenFaceBit[face]
	if !ok {
		return 0, false
	}
	base, ok := registry.BlockStateIDs["minecraft:glow_lichen"]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != "minecraft:glow_lichen" || r.End-r.Start != 127 || base != r.End {
		return 0, false
	}
	return r.Start + 127 - bit, true
}

// 发光地衣骨粉扩散（原版 GlowLichenBlock / MultifaceBlock）：
// 对发光地衣使用骨粉时，在 7×7×7 范围内随机选择空气方块，并把地衣贴到其
// 相邻的实体方块面上；每次最多新增 2–4 片。原版有更细的面朝向/已有地衣
// 合并规则，这里只新增单面地衣，不修改已有地衣的多个面。
func (s *Server) applyGlowLichenBoneMeal(w *world.World, dim world.Dimension, pos [3]int) bool {
	placed := 0
	target := 2 + int(s.nextInt(3)) // 2–4
	faces := [...]string{"down", "up", "north", "south", "west", "east"}
	for attempt := 0; attempt < 48 && placed < target; attempt++ {
		x := pos[0] + int(s.nextInt(7)) - 3
		y := pos[1] + int(s.nextInt(7)) - 3
		z := pos[2] + int(s.nextInt(7)) - 3
		if w.BlockAtNoLoad(x, y, z) != world.AirBlock {
			continue
		}
		faceIndex := int(s.nextInt(len(faces)))
		offset := blockFaceOffsets[faceIndex]
		support := w.BlockAtNoLoad(x+offset[0], y+offset[1], z+offset[2])
		if len(registry.BlockStateShape(support)) == 0 {
			continue
		}
		next, ok := glowLichenStateForFace(faces[faceIndex])
		if !ok || !w.SetBlock(x, y, z, next) {
			continue
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		placed++
	}
	return placed > 0
}
