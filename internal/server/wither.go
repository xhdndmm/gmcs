//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// witherImmuneToDrowning 报告凋灵是否免疫溺水伤害。原版 1.21.11 的
// #minecraft:wither_immune_to 伤害类型标签只包含 minecraft:drown
// （data/minecraft/tags/damage_type/wither_immune_to.json）。gmcs 的
// tickMobAir 只负责氧气推进与溺水伤害，因此对凋灵直接跳过整个函数；
// 凋灵的 AirTicks 不再推进，也不会受到周期性溺水伤害。
func (s *Server) witherImmuneToDrowning(m *mob) bool {
	if m == nil || m.Kind != mobWither {
		return false
	}
	if s.drownDamageTypeID == 0 {
		// 注册表尚未解析出 drown 时仍按生物类型免疫，避免把未知 ID 当成
		// “不在标签里”而让凋灵受到溺水伤害。
		return true
	}
	return registry.DamageTypeInTag("minecraft:wither_immune_to", s.drownDamageTypeID)
}

// witherBreakAround 近似凋灵阶段破坏方块：每 20 tick 清理自身周围 1 格
// 内的低抗性方块。基岩、黑曜石等 explosionResistantBlocks 不会被清理。
// 调用方必须持有 entityMu。
func (s *Server) witherBreakAround(w *world.World, m *mob) {
	if w == nil || m == nil || m.Dead {
		return
	}
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 2; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				x, y, z := bx+dx, by+dy, bz+dz
				if y <= world.WorldMinY || y >= world.WorldMinY+world.WorldHeight {
					continue
				}
				state := w.BlockAtNoLoad(x, y, z)
				if state == world.AirBlock {
					continue
				}
				name, ok := registry.BlockNameByState(state)
				if !ok || explosionResistantBlocks[name] {
					continue
				}
				if w.SetBlock(x, y, z, world.AirBlock) {
					s.broadcastBlockUpdate(m.Dim, x, y, z, int32(world.AirBlock))
				}
			}
		}
	}
}
