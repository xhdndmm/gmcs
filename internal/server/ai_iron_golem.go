//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 铁傀儡村庄巡逻。
//
// 原版 1.21.11 的 IronGolem 由 MoveThroughVillageGoal（速度 0.6，沿村庄
// POI 移动）与 RandomStrollGoal 共同驱动空闲移动；gmcs 没有 POI 索引，因此
// 用“围绕首次 tick 位置（约等于生成点/村庄中心）随机选点”的近似：
//   - 第一次 tick 记录巡逻中心（IronGolemPatrolX/Z），之后不再漂移；
//   - 每次在中心周围 2–8 格选一个水平点，最多用 200 tick 走过去（实际
//     落点由碰撞/寻路决定，选点阶段不做地面探测）；
//   - 到达后停留 40–100 tick 再选下一个点，模拟原版在村庄内的走走停停；
//   - 走路速度沿用铁傀儡现有 walkSpeed，不额外放大。
//
// 未实现：原版基于村庄 POI 的路径、对村庄边界的记忆、举起/放下方块与
// 村民交互。巡逻只接管没有玩家/敌对生物目标时的移动；攻击目标优先级不变
// （见 entity.go 的 ironGolemTargetLocked）。
const (
	// ironGolemPatrolRadius 是巡逻点相对巡逻中心的最大水平距离（格）。
	ironGolemPatrolRadius = 8.0
	// ironGolemPatrolMinDistance 是巡逻点相对中心的最小水平距离（格）。
	ironGolemPatrolMinDistance = 2.0
	// ironGolemPatrolTravelTicks 是一次巡逻点寻路的时间上限，避免被地形
	// 卡住后无限等待；超时后回到中心附近重新选点。
	ironGolemPatrolTravelTicks = 200
	// ironGolemPatrolArriveRange 是判定到达巡逻点的水平距离。
	ironGolemPatrolArriveRange = 0.8
	// ironGolemPatrolWaitMinTicks/ironGolemPatrolWaitMaxTicks 是到达后
	// 的停留区间（原版 RandomStrollGoal 的 idle 停顿近似）。
	ironGolemPatrolWaitMinTicks = 40
	ironGolemPatrolWaitMaxTicks = 100
	r1304IronGolemArriveRangeSq = ironGolemPatrolArriveRange * ironGolemPatrolArriveRange
)

// ironGolemPatrolWaitTicks 返回一次巡逻点停留的随机 tick 数。
func (s *Server) ironGolemPatrolWaitTicks() int {
	span := ironGolemPatrolWaitMaxTicks - ironGolemPatrolWaitMinTicks + 1
	return ironGolemPatrolWaitMinTicks + s.nextInt(span)
}

// tickIronGolemPatrol 推进铁傀儡的空闲巡逻。handled=false 表示不接管移动；
// handled=true 时 moved 表示本 tick 是否产生位移。调用方必须持有 entityMu。
func (s *Server) tickIronGolemPatrol(w *world.World, m *mob, stats mobStats) (handled, moved bool) {
	if s == nil || w == nil || m == nil || m.Kind != mobIronGolem || m.Dead {
		return false, false
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false, false
	}
	if m.IronGolemPatrolSet && (!isFiniteFloat64(m.IronGolemPatrolX) || !isFiniteFloat64(m.IronGolemPatrolZ)) {
		m.IronGolemPatrolX, m.IronGolemPatrolZ = m.X, m.Z
		m.WanderTicks = 0
		m.clearPath()
		m.PathStep = 0
	}
	if !m.IronGolemPatrolSet {
		m.IronGolemPatrolSet = true
		m.IronGolemPatrolX, m.IronGolemPatrolZ = m.X, m.Z
		// 复用游荡字段保存当前巡逻点；初始化为中心，避免第一次选点前
		// 把 (0,0) 当成有效目标。
		m.WanderX, m.WanderZ = m.X, m.Z
		m.WanderTicks = 0
	}
	if m.IronGolemPatrolWait > 0 {
		m.IronGolemPatrolWait--
		return true, false
	}
	if m.WanderTicks > 0 {
		dx, dz := m.WanderX-m.X, m.WanderZ-m.Z
		if math.Abs(dx) <= ironGolemPatrolArriveRange && math.Abs(dz) <= ironGolemPatrolArriveRange &&
			dx*dx+dz*dz <= r1304IronGolemArriveRangeSq {
			m.WanderTicks = 0
			m.clearPath()
			m.PathStep = 0
			m.IronGolemPatrolWait = s.ironGolemPatrolWaitTicks()
			return true, false
		}
		m.WanderTicks--
		if m.WanderTicks == 0 {
			// 巡逻点不可达：放弃当前点，短暂停留后重新选点。
			m.clearPath()
			m.PathStep = 0
			m.IronGolemPatrolWait = s.ironGolemPatrolWaitTicks()
			return true, false
		}
		return true, s.navigateMob(w, m, m.WanderX, m.Y, m.WanderZ, stats.walkSpeed)
	}
	// 没有当前巡逻点：围绕中心选一个 2–8 格的点。角度与半径都来自
	// 服务器的确定性随机源，便于测试复现。
	angle := float64(s.nextRandom()%6283185) / 1000000
	const span = int(ironGolemPatrolRadius - ironGolemPatrolMinDistance)
	radius := ironGolemPatrolMinDistance + float64(s.nextInt(span+1))
	sinA, cosA := math.Sincos(angle)
	targetX := m.IronGolemPatrolX + cosA*radius
	targetZ := m.IronGolemPatrolZ + sinA*radius
	if !s.insideBorder(targetX, targetZ) {
		// 世界边界外：直接下一次重试，避免把铁傀儡引到边界外。
		m.IronGolemPatrolWait = ironGolemPatrolWaitMinTicks
		return true, false
	}
	// 新目标会替换上一条路径，避免沿旧路径走到上个巡逻点。
	m.clearPath()
	m.PathStep = 0
	m.WanderX, m.WanderZ = targetX, targetZ
	m.WanderTicks = ironGolemPatrolTravelTicks
	return true, false
}
