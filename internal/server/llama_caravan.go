//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 商队羊驼跟随（原版 TraderLlama 跟随 WanderingTrader 的简化）：商队羊驼
// 在 16 格内寻找最近的流浪商人并向其靠近；没有商人时保持普通游荡。
const llamaCaravanRange = 16.0

// tickTraderLlamaFollow 推进一次商队羊驼跟随；调用方持有 entityMu。
func (s *Server) tickTraderLlamaFollow(w *world.World, m *mob, moves *[]pendingMove) {
	if w == nil || m == nil || m.Kind != mobTraderLlama || m.Dead {
		return
	}
	var trader *mob
	best := llamaCaravanRange
	for _, other := range s.mobs {
		if other == nil || other.Dead || other.Dim != m.Dim || other.Kind != mobWanderingTrader {
			continue
		}
		dist := math.Hypot(other.X-m.X, other.Z-m.Z)
		if dist <= best {
			best, trader = dist, other
		}
	}
	if trader == nil || best <= 2.5 {
		return
	}
	dx, dz := trader.X-m.X, trader.Z-m.Z
	length := math.Hypot(dx, dz)
	if length < 1e-9 {
		return
	}
	step := math.Min(0.35, length-2)
	if step <= 0 {
		return
	}
	if s.tryMoveMob(w, m, m.X+dx/length*step, m.Z+dz/length*step) {
		*moves = append(*moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	}
}
