//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 狐狸扑击（原版 Fox.pounce / FoxEatEntityGoal 的简化）：
// 狐狸会寻找 6 格内的鸡/兔子，快速跃向目标并在近身时造成 2 点伤害。
// 原版的扑击有更复杂的起跳/落地速度与猎物逃跑，这里用一次水平跃迁近似；
// 狐狸仍可被正常伤害，且不抢玩家的猎物目标。
const (
	foxPounceRange  = 6.0
	foxPounceDamage = 2.0
)

// tickFoxPounce 推进一次狐狸扑击；调用方持有 entityMu。
func (s *Server) tickFoxPounce(w *world.World, m *mob, moves *[]pendingMove, envs *[]mobEnvironment) {
	if w == nil || m == nil || m.Kind != mobFox || m.Dead {
		return
	}
	var prey *mob
	best := foxPounceRange
	for _, other := range s.mobs {
		if other == nil || other == m || other.Dead || other.Dim != m.Dim ||
			(other.Kind != mobChicken && other.Kind != mobRabbit) {
			continue
		}
		dx, dz := other.X-m.X, other.Z-m.Z
		if math.Abs(dx) > best || math.Abs(dz) > best {
			continue
		}
		dist := math.Hypot(dx, dz)
		if dist <= best {
			best, prey = dist, other
		}
	}
	if prey == nil {
		return
	}
	if best <= 1.8 {
		env := mobEnvironment{dim: prey.Dim, kind: prey.Kind, x: prey.X, z: prey.Z}
		if s.damageMob(prey, foxPounceDamage, s.mobAttackDamageTypeID, &env) && len(env.packets) > 0 {
			*envs = append(*envs, env)
		}
		return
	}
	dx, dz := prey.X-m.X, prey.Z-m.Z
	length := math.Hypot(dx, dz)
	if length < 1e-9 {
		return
	}
	step := math.Min(0.6, length)
	if s.tryMoveMob(w, m, m.X+dx/length*step, m.Z+dz/length*step) {
		*moves = append(*moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	}
}
