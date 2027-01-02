//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

var r1305WitherBreakableStates = sync.OnceValue(func() *[65536]bool {
	var table [65536]bool
	for i := 0; i < len(table); i++ {
		if i == int(world.AirBlock) {
			continue
		}
		name, ok := registry.BlockNameByState(uint16(i))
		if ok && !explosionResistantBlocks[name] {
			table[i] = true
		}
	}
	return &table
})

// witherImmuneToDrowning 报告凋灵是否免疫溺水伤害。原版 1.21.11 的
// #minecraft:wither_immune_to 伤害类型标签只包含 minecraft:drown
// （data/minecraft/tags/damage_type/wither_immune_to.json）。gmcs 的
// tickMobAir 只负责氧气推进与溺水伤害，因此对凋灵直接跳过整个函数；
// 凋灵的 AirTicks 不再推进，也不会受到周期性溺水伤害。
func (s *Server) witherImmuneToDrowning(m *mob) bool {
	if s == nil || m == nil || m.Kind != mobWither {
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
type pendingWitherBreak struct {
	dim     world.Dimension
	x, y, z int
}

// witherBreakTargets 收集凋灵阶段可破坏的方块位置；实际 SetBlock 与广播在
// tickMobs 解锁后执行，避免在 entityMu 持锁期间写世界/网络。
func (s *Server) witherBreakTargets(w *world.World, m *mob) []pendingWitherBreak {
	if s == nil || w == nil || m == nil || m.Dead {
		return nil
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return nil
	}
	if math.Abs(m.X) > 3e7 || math.Abs(m.Z) > 3e7 || math.Abs(m.Y) > 1e6 {
		return nil
	}
	breakable := r1305WitherBreakableStates()
	var buf [35]pendingWitherBreak
	n := 0
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	for dx := -1; dx <= 1; dx++ {
		x := bx + dx
		for dy := -1; dy <= 2; dy++ {
			y := by + dy
			if y <= world.WorldMinY || y >= world.WorldMinY+world.WorldHeight {
				continue
			}
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				z := bz + dz
				state := w.BlockAtNoLoad(x, y, z)
				if state == world.AirBlock || !breakable[state] {
					continue
				}
				buf[n] = pendingWitherBreak{dim: m.Dim, x: x, y: y, z: z}
				n++
			}
		}
	}
	if n == 0 {
		return nil
	}
	breaks := make([]pendingWitherBreak, n)
	copy(breaks, buf[:n])
	return breaks
}
