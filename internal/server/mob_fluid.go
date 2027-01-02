//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 生物水流漂流。
//
// 原版 Entity.baseTick 会调用 updateFluidHeightAndDoFluidPushing：
// 碰撞盒覆盖的水源取平均流向，非玩家实体归一化后乘 0.014；玩家由客户端
// 移动逻辑负责，gmcs 的玩家保持客户端权威，不在这里重复推动。
// 掉落物已有 itemWaterFlowPush；本文件把同一套流向计算应用到生物。
//
// 生物仍由 AI 决定主动移动；水流漂流是额外的位置增量，不改变生物朝向。

// mobBoxHasWater 报告生物碰撞盒是否与水体相交（与 itemWaterFlowPush 的
// 流体筛选一致，按流体顶面判定而非“盒所在方块是水”）：盒底高于水面时
// 返回 false，悬在 1/9 高流动水上方的生物不会进入水流推动分支。
func mobBoxHasWater(w *world.World, box world.Box) bool {
	if w == nil ||
		!isFiniteFloat64(box.MinX) || !isFiniteFloat64(box.MinY) || !isFiniteFloat64(box.MinZ) ||
		!isFiniteFloat64(box.MaxX) || !isFiniteFloat64(box.MaxY) || !isFiniteFloat64(box.MaxZ) {
		return false
	}
	if box.MaxY < float64(world.WorldMinY) || box.MinY >= float64(world.WorldMinY+world.WorldHeight) {
		return false
	}
	return boxInWater(w, box)
}

// mobFluidPush 尝试沿水流方向推动生物一小步。
// 返回是否真的改变了位置。调用方必须持有 entityMu（由 tickMobs 保证）。
func (s *Server) mobFluidPush(mobWorld *world.World, m *mob) bool {
	if s == nil || mobWorld == nil || m == nil || m.Dead {
		return false
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false
	}
	if _, ok := world.SectionIndex(int(math.Floor(m.Y))); !ok {
		return false
	}
	box := mobBox(m.X, m.Y, m.Z)
	// 绝大多数生物在陆地上：先用少量方块读取排除干燥碰撞盒，避免对每只
	// 生物每 tick 都进入 fluidFlowVector/碰撞盒遍历。
	if box.MaxY < float64(world.WorldMinY) || box.MinY >= float64(world.WorldMinY+world.WorldHeight) || !boxInWater(mobWorld, box) {
		return false
	}
	dx, _, dz := s.itemWaterFlowPush(mobWorld, box, 0, 0)
	if !isFiniteFloat64(dx) || !isFiniteFloat64(dz) {
		return false
	}
	if math.Abs(dx) < 1e-9 && math.Abs(dz) < 1e-9 {
		return false
	}
	// 先尝试整体移动，再尝试逐轴，避免被墙挡住时完全丢失推动分量。
	nx, nz := m.X+dx, m.Z+dz
	if !isFiniteFloat64(nx) || !isFiniteFloat64(nz) {
		return false
	}
	if !mobWorld.Collides(mobBox(nx, m.Y, nz)) {
		m.X, m.Z = nx, nz
		return true
	}
	moved := false
	if !mobWorld.Collides(mobBox(nx, m.Y, m.Z)) {
		m.X = nx
		moved = true
	}
	if !mobWorld.Collides(mobBox(m.X, m.Y, nz)) {
		m.Z = nz
		moved = true
	}
	return moved
}
