//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// aiTargetSightClear 报告生物眼睛与玩家眼睛之间是否有视线，供 tickMobs 的
// 玩家扫描循环挑选“最近的可见玩家”使用。
//
// 原版多数敌对生物以 mustSee = true 的 NearestAttackableTargetGoal 索敌：
// TargetingConditions 在扫描候选时调用 LivingEntity.hasLineOfSight，被方块
// 挡住的玩家不会成为目标（也不会启动 PathFinderGoal）。gmcs 用下面的近似
// 实现同样的效果：
//   - 遮挡按碰撞形状判定（registry.BlockStateCollides）：空气、水、草、火把
//     等无碰撞方块不挡视线；
//   - 沿眼睛到眼睛的线段做 3D DDA 体素步进，薄墙不会被采样点漏掉；
//   - 不把其它实体当作遮挡（原版 clip 同样只裁剪方块）。
//
// 这是近似而非完全一致：原版各生物 mustSee 的默认值并不统一（HurtByTargetGoal、
// 主人保护的 Goal 都不要求视线），hasLineOfSight 也是按方块碰撞盒裁剪而不是
// 整格判定。因此该判定只用于“未激怒时选择最近的可见玩家”；HurtByName 攻击者、
// TargetName 保留目标、驯服狼的主人保护目标、铁傀儡/雪傀儡/狼的生物目标都不
// 经过这里，仍可穿墙保持。
func (s *Server) aiTargetSightClear(m *mob, px, py, pz float64) bool {
	if m == nil {
		// 没有实体就没有可判定的几何：按“不阻断”处理（调用方总会传入
		// 扫描循环中的生物，这里只是防御）。
		return true
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		// 没有世界几何（未配置世界目录的轻量服务器）：不引入额外限制。
		return true
	}
	return aiTargetSightSegmentClear(w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
}

// aiTargetSightSegmentClear 用 3D DDA 体素步进检查线段是否被有碰撞形状的
// 方块挡住。起点体素不参与判定（生物可能站在台阶/半砖上，眼睛所在整格与
// 自身碰撞盒重叠）；终点体素参与判定，与原版 clip 命中终点所在方块一致
// （玩家眼睛正常处于空气中，实际不会因此误判）。
func aiTargetSightSegmentClear(w *world.World, fromX, fromY, fromZ, toX, toY, toZ float64) bool {
	if w == nil {
		return true
	}
	x, y, z := int(math.Floor(fromX)), int(math.Floor(fromY)), int(math.Floor(fromZ))
	endX, endY, endZ := int(math.Floor(toX)), int(math.Floor(toY)), int(math.Floor(toZ))
	dirX, tMaxX, tDeltaX := aiTargetSightAxis(toX-fromX, fromX, x)
	dirY, tMaxY, tDeltaY := aiTargetSightAxis(toY-fromY, fromY, y)
	dirZ, tMaxZ, tDeltaZ := aiTargetSightAxis(toZ-fromZ, fromZ, z)
	for {
		// 选出下一个跨越的体素轴（t 最小者）；三者都超过 1 说明线段已经走完。
		axis, next := 0, tMaxX
		if tMaxY < next {
			axis, next = 1, tMaxY
		}
		if tMaxZ < next {
			axis, next = 2, tMaxZ
		}
		if next > 1 {
			return true
		}
		switch axis {
		case 0:
			x += dirX
			tMaxX += tDeltaX
		case 1:
			y += dirY
			tMaxY += tDeltaY
		default:
			z += dirZ
			tMaxZ += tDeltaZ
		}
		if registry.BlockStateCollides(w.BlockAtNoLoad(x, y, z)) {
			return false
		}
		if x == endX && y == endY && z == endZ {
			// 已经进入终点体素：线段剩余部分都在这一格内。
			return true
		}
	}
}

// aiTargetSightAxis 返回单个体素轴上的步进参数：方向、进入下一个体素的
// 参数 t 与每跨越一格体素的 t 增量。delta 为 0 时该轴 tMax 取 +Inf，
// 配合上面的严格小于比较，永远不会被选中。
func aiTargetSightAxis(delta, origin float64, cell int) (dir int, tMax, tDelta float64) {
	switch {
	case delta > 0:
		return 1, (float64(cell) + 1 - origin) / delta, 1 / delta
	case delta < 0:
		return -1, (origin - float64(cell)) / -delta, -1 / delta
	default:
		return 0, math.Inf(1), math.Inf(1)
	}
}
