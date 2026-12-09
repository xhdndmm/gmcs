//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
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

// mobBoxHasWater 报告碰撞盒覆盖的方块中是否有水（与 itemWaterFlowPush
// 的流体筛选一致）。
//
// 按列批量读取：同一 (x, z) 列的连续 y 用一次 LoadedColumn（区块锁只取
// 一次、连续区块存储读取）完成，避免逐格 BlockAt 的锁与 map 查找。
// 区块未加载（LoadedColumn 返回 0）时回退逐格 BlockAt，保持“按需加载
// 区块”的原有语义。
func mobBoxHasWater(w *world.World, box world.Box) bool {
	x0, x1 := int(math.Floor(box.MinX)), int(math.Floor(box.MaxX))
	z0, z1 := int(math.Floor(box.MinZ)), int(math.Floor(box.MaxZ))
	y0, y1 := int(math.Floor(box.MinY)), int(math.Floor(box.MaxY))
	var buf [8]uint16
	for x := x0; x <= x1; x++ {
		for z := z0; z <= z1; z++ {
			for y := y0; y <= y1; y += len(buf) {
				to := y + len(buf) - 1
				if to > y1 {
					to = y1
				}
				n := w.LoadedColumn(x, y, to, z, buf[:to-y+1])
				if n == 0 {
					for yy := y; yy <= to; yy++ {
						if state := w.BlockAt(x, yy, z); isWaterState(state) || registry.IsWaterloggedState(state) {
							return true
						}
					}
					continue
				}
				for i := 0; i < n; i++ {
					if state := buf[i]; isWaterState(state) || registry.IsWaterloggedState(state) {
						return true
					}
				}
			}
		}
	}
	return false
}

// mobFluidPush 尝试沿水流方向推动生物一小步。
// 返回是否真的改变了位置。调用方必须持有 entityMu（由 tickMobs 保证）。
func (s *Server) mobFluidPush(mobWorld *world.World, m *mob) bool {
	if mobWorld == nil || m == nil || m.Dead {
		return false
	}
	box := mobBox(m.X, m.Y, m.Z)
	// 绝大多数生物在陆地上：先用少量方块读取排除干燥碰撞盒，避免对每只
	// 生物每 tick 都进入 fluidFlowVector/碰撞盒遍历。
	if !mobBoxHasWater(mobWorld, box) {
		return false
	}
	dx, _, dz := s.itemWaterFlowPush(mobWorld, box, 0, 0)
	if math.Abs(dx) < 1e-9 && math.Abs(dz) < 1e-9 {
		return false
	}
	// 先尝试整体移动，再尝试逐轴，避免被墙挡住时完全丢失推动分量。
	nx, nz := m.X+dx, m.Z+dz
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
