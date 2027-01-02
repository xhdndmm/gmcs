//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 潜影贝传送参数（近似值，未逐值核对 1.21.11 原版 Shulker）：原版
// Shulker#teleportSomewhere 在自身附近随机取点、最多尝试有限次后放弃。
const (
	// shulkerTeleportRadius 是候选位置与当前位置的最大水平/垂直距离（格）。
	shulkerTeleportRadius = 30
	// shulkerTeleportAttempts 是单次传送事件最多搜索的随机列数量。
	shulkerTeleportAttempts = 5
	// shulkerTeleportCooldownTicks 是两次传送尝试之间的最短间隔（tick）。
	shulkerTeleportCooldownTicks = 100
)

// shulkerTeleportSomewhere 让潜影贝尝试传送到附近随机列上的可站立地面：
// 取随机列后从脚下向下搜索支撑面，找到离当前位置 30 格内的可站立位置就
// 更新坐标。传送只改变 X/Y/Z，Yaw/Pitch 保持不变（本实现不保存附着面）。
// 成功返回 true；尝试次数用尽仍没有可站立位置时保持原地。
// 调用方必须持有 entityMu。
func (s *Server) shulkerTeleportSomewhere(m *mob) bool {
	if s == nil || m == nil || m.Dead {
		return false
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		return false
	}
	originX, originZ := int(math.Floor(m.X)), int(math.Floor(m.Z))
	originY := int(math.Floor(m.Y))
	span := 2*shulkerTeleportRadius + 1
	for attempt := 0; attempt < shulkerTeleportAttempts; attempt++ {
		x := originX + s.nextInt(span) - shulkerTeleportRadius
		z := originZ + s.nextInt(span) - shulkerTeleportRadius
		if !s.insideBorder(float64(x)+0.5, float64(z)+0.5) {
			continue
		}
		groundY, ok := s.mobGroundY(w, m, x, z, m.Y)
		if !ok || !isFiniteFloat64(groundY) || math.Abs(groundY-m.Y) > float64(shulkerTeleportRadius) {
			continue
		}
		groundFloorY := int(math.Floor(groundY))
		if _, validY := world.SectionIndex(groundFloorY); !validY {
			continue
		}
		// 传送到原地不算传送：保留真正的位置变化语义。
		if x == originX && z == originZ && groundFloorY == originY {
			continue
		}
		m.X, m.Y, m.Z = float64(x)+0.5, groundY, float64(z)+0.5
		return true
	}
	return false
}

// tryShulkerTeleport 是受击/失支撑传送的统一入口：冷却未到期或附近没有
// 可站立位置时不传送。成功传送后由调用方同步位置（受击路径发位置包，
// 周期路径走本 tick 的移动同步列表）。
// 调用方必须持有 entityMu。
func (s *Server) tryShulkerTeleport(m *mob) bool {
	if s == nil || m == nil || m.Dead || m.ShulkerTeleportCooldown > 0 {
		return false
	}
	// 失败也进入冷却：避免受击/周期检查在同一位置反复做随机搜索。
	m.ShulkerTeleportCooldown = shulkerTeleportCooldownTicks
	return s.shulkerTeleportSomewhere(m)
}

// tickShulkerTeleport 推进潜影贝的传送冷却，并在失去支撑时周期性尝试传送
// （近似原版：潜影贝的附着方块被破坏后会传送）。返回 true 表示本 tick
// 传送成功。
// 调用方必须持有 entityMu。
func (s *Server) tickShulkerTeleport(w *world.World, m *mob) bool {
	if s == nil || m == nil || m.Dead {
		return false
	}
	if m.ShulkerTeleportCooldown > 0 {
		m.ShulkerTeleportCooldown--
		return false
	}
	if !s.shulkerUnsupported(w, m) {
		return false
	}
	return s.tryShulkerTeleport(m)
}

// shulkerUnsupported 判断潜影贝是否已经失去支撑：脚下方块不再是实体方块
// （附着方块被破坏）或脚下方块已超出世界高度。原版的附着面本实现不建模，
// 统一用脚下支撑方块近似。
func (s *Server) shulkerUnsupported(w *world.World, m *mob) bool {
	if s == nil || w == nil || m == nil {
		return false
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false
	}
	x, z := int(math.Floor(m.X)), int(math.Floor(m.Z))
	y := int(math.Floor(m.Y))
	if _, ok := world.SectionIndex(y - 1); !ok {
		return true
	}
	support := w.BlockAtNoLoad(x, y-1, z)
	if support == world.AirBlock {
		return true
	}
	return s.isAirState(support) || isWaterState(support) || isLavaState(support)
}
