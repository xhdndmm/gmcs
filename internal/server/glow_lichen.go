//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// glowLichenFaceBit 是 1.21.11 reports/blocks.json 中 glow_lichen 的单面
// 状态位（7 个布尔属性按 down/east/north/south/up/waterlogged/west 排列，
// 每个属性占一位；单个面的状态 = 区间起点 + 127 - bit）。
var glowLichenFaceBit = map[string]uint16{
	"down": 64, "east": 32, "north": 16, "south": 8, "up": 4, "west": 1,
}

// glowLichenFaceBits matches the order: down, up, north, south, west, east.
var glowLichenFaceBits = [6]uint16{64, 4, 16, 8, 1, 32}

var glowLichenRangeCached = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	base, ok := registry.BlockStateIDs["minecraft:glow_lichen"]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != "minecraft:glow_lichen" || r.End-r.Start != 127 || base != r.End {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

// glowLichenStateRange 返回 glow_lichen 的 128 状态区间。
func glowLichenStateRange() (registry.BlockStateRange, bool) {
	return glowLichenRangeCached()
}

// glowLichenStateForFace 返回只在一个方向附着、未含水的发光地衣状态。
// 布局不满足 reports 中的 128 状态区间时 fail-closed。
func glowLichenStateForFace(face string) (uint16, bool) {
	bit, ok := glowLichenFaceBit[face]
	if !ok {
		return 0, false
	}
	r, ok := glowLichenRangeCached()
	if !ok {
		return 0, false
	}
	return r.End - bit, true
}

// glowLichenMergeFace 将单面附着位合并进已有发光地衣状态（保留原有各面与 waterlogged）；
// 若该面已存在或 existing 不是发光地衣，返回 false。
func glowLichenMergeFace(existing uint16, face string) (uint16, bool) {
	bit, ok := glowLichenFaceBit[face]
	if !ok {
		return 0, false
	}
	r, ok := glowLichenRangeCached()
	if !ok || existing < r.Start || existing > r.End {
		return 0, false
	}
	bits := r.End - existing
	if bits&bit != 0 {
		return 0, false
	}
	return r.End - (bits | bit), true
}

// 发光地衣骨粉扩散（原版 GlowLichenBlock / MultifaceBlock）：
// 对发光地衣使用骨粉时，在 7×7×7 范围内选择空气或已有发光地衣方块，把新单面
// 贴到相邻实体方块面上（已有发光地衣则合并新面并保留原有面与含水属性）。
func (s *Server) applyGlowLichenBoneMeal(w *world.World, dim world.Dimension, pos [3]int) bool {
	r, hasRange := glowLichenRangeCached()
	if !hasRange {
		return false
	}
	placed := 0
	target := 2 + int(s.nextInt(3)) // 2–4
	for attempt := 0; attempt < 48 && placed < target; attempt++ {
		x := pos[0] + int(s.nextInt(7)) - 3
		y := pos[1] + int(s.nextInt(7)) - 3
		z := pos[2] + int(s.nextInt(7)) - 3
		cur := w.BlockAtNoLoad(x, y, z)
		faceIndex := int(s.nextInt(len(glowLichenFaceBits)))
		offset := blockFaceOffsets[faceIndex]
		support := w.BlockAtNoLoad(x+offset[0], y+offset[1], z+offset[2])
		if support == world.AirBlock || len(registry.BlockStateShape(support)) == 0 {
			continue
		}
		bit := glowLichenFaceBits[faceIndex]
		var next uint16
		if cur == world.AirBlock {
			next = r.End - bit
		} else {
			if cur < r.Start || cur > r.End {
				continue
			}
			bits := r.End - cur
			if bits&bit != 0 {
				continue
			}
			next = r.End - (bits | bit)
		}
		if !w.SetBlock(x, y, z, next) {
			continue
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		placed++
	}
	return placed > 0
}
