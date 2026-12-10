//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// pendingAllayDrop 是 Allay 投递物品时待生成的掉落位置。
type pendingAllayDrop struct {
	dim     world.Dimension
	x, y, z float64
	stack   item.Stack
}

// tickAllayDelivery 推进 Allay 携带物品的投递倒计时；调用方持有 entityMu。
// 简化为 40 tick 后在 Allay 位置掉落，而不是原版的玩家物品栏投递。
func (s *Server) tickAllayDelivery(m *mob, drops *[]pendingAllayDrop) {
	if m == nil || m.Kind != mobAllay || m.AllayHeld.IsEmpty() {
		return
	}
	if m.AllayHeldTicks > 0 {
		m.AllayHeldTicks--
	}
	if m.AllayHeldTicks > 0 {
		return
	}
	*drops = append(*drops, pendingAllayDrop{
		dim: m.Dim, x: m.X, y: m.Y + 0.5, z: m.Z, stack: m.AllayHeld,
	})
	m.AllayHeld = item.Empty()
}
