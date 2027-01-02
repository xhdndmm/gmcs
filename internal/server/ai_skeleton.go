//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// 骷髅射击走位。
//
// gmcs 的远程骷髅在射程内站定射击（见 tickMobs 的 mobSkeleton 分支），
// 与玩家的距离小于 skeletonMinRange 时才后退。原版 RangedBowAttackGoal
// 在目标进入攻击半径且持续可见后停止直线追击，用 MoveControl.strafe
// 做侧向/前后走位，并每 20 tick 以 30% 概率翻转 strafingClockwise /
// strafingBackwards 方向；这里补充可测试的侧向走位残差：在
// [skeletonMinRange, skeletonMaxRange] 内沿目标方向的垂直方向侧移。
//
// gmcs 没有独立的 Goal 状态，用实体 ID 奇偶固定绕行方向（近似原版每次
// 翻转后的稳定方向）；前后分量仍由 tickMobs 现有的接近/后退分支处理。
// 速度倍率 0.5 为近似值，尚未与原版逐项对照。
const skeletonStrafeSpeedMultiplier = 0.5

// skeletonBowKind 报告该骷髅种类是否使用弓（Parched 继承
// AbstractSkeleton 的 RangedBowAttackGoal；凋灵骷髅是近战，不参与）。
func skeletonBowKind(kind mobKind) bool {
	switch kind {
	case mobSkeleton, mobStray, mobBogged, mobParched:
		return true
	}
	return false
}

// skeletonStrafeStep 返回骷髅本 tick 的侧向走位位移（dx, dz）。
// speed 是 mobStats.walkSpeed（格/tick）；返回向量的长度是
// speed*skeletonStrafeSpeedMultiplier。目标重合、超出射击距离或非弓骷髅
// 时返回零位移。调用方必须持有 entityMu。
func skeletonStrafeStep(m *mob, px, pz, speed float64) (dx, dz float64) {
	if m == nil || m.Dead || !skeletonBowKind(m.Kind) || !isFiniteFloat64(speed) || speed <= 0 {
		return 0, 0
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Z) || !isFiniteFloat64(px) || !isFiniteFloat64(pz) {
		return 0, 0
	}
	vx, vz := px-m.X, pz-m.Z
	ax, az := math.Abs(vx), math.Abs(vz)
	if ax > skeletonMaxRange || az > skeletonMaxRange || ax+az < skeletonMinRange {
		return 0, 0
	}
	// 平方距离预检快速剔除明显越界情况，命中射程时保留 math.Hypot 以确保黄金轨迹逐比特一致。
	distSq := vx*vx + vz*vz
	const (
		r2005SkelMinSqMargin = (skeletonMinRange - 1e-4) * (skeletonMinRange - 1e-4)
		r2005SkelMaxSqMargin = (skeletonMaxRange + 1e-4) * (skeletonMaxRange + 1e-4)
	)
	if distSq < r2005SkelMinSqMargin || distSq > r2005SkelMaxSqMargin || distSq < 1e-12 {
		return 0, 0
	}
	distance := math.Hypot(vx, vz)
	if !isFiniteFloat64(distance) || distance < skeletonMinRange || distance > skeletonMaxRange || distance < 1e-6 {
		return 0, 0
	}
	// 目标方向的单位垂直向量；ID 奇偶决定绕行方向。
	sideX, sideZ := -vz/distance, vx/distance
	if m.ID&1 == 0 {
		sideX, sideZ = -sideX, -sideZ
	}
	step := speed * skeletonStrafeSpeedMultiplier
	return sideX * step, sideZ * step
}
