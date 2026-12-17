//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// aiSenses 是一次 mob tick 的玩家感知结果。字段与 tickMobs 原有局部变量
// 一一对应，迁移期直接复用，避免行为漂移。
type aiSenses struct {
	nearest           *session
	nearestDistance   float64
	nearestDistanceSq float64

	nearestPlayer           *session
	nearestPlayerDistanceSq float64

	ownerPlayer *session

	ownerAttacker           *session
	ownerAttackerDistance   float64
	ownerAttackerDistanceSq float64

	ownerTarget           *session
	ownerTargetDistance   float64
	ownerTargetDistanceSq float64

	attackerPlayer     *session
	attackerDistance   float64
	attackerDistanceSq float64

	retained           *session
	retainedDistance   float64
	retainedDistanceSq float64

	playerDistance   float64
	playerDistanceSq float64
}

// senseMob 从 tickMobs 原样抽取的玩家感知：
//   - nearestPlayer/playerDistance 含旁观者，用于反弃用；
//   - nearest 是最近的、有视线的可攻击玩家；
//   - retained/attacker/owner 目标供后续优先级覆盖；
//   - ownerAttacker/ownerTarget 只对驯服狼生效。
func (s *Server) senseMob(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	stats := ctx.stats
	senses := &ctx.senses
	*senses = aiSenses{
		nearestDistance:   math.MaxFloat64,
		nearestDistanceSq: math.MaxFloat64,

		nearestPlayerDistanceSq: math.MaxFloat64,

		ownerAttackerDistance:   math.MaxFloat64,
		ownerAttackerDistanceSq: math.MaxFloat64,

		ownerTargetDistance:   math.MaxFloat64,
		ownerTargetDistanceSq: math.MaxFloat64,

		attackerDistance:   math.MaxFloat64,
		attackerDistanceSq: math.MaxFloat64,

		retainedDistance:   math.MaxFloat64,
		retainedDistanceSq: math.MaxFloat64,

		playerDistance:   math.MaxFloat64,
		playerDistanceSq: math.MaxFloat64,
	}

	for i := range ctx.targets {
		target := &ctx.targets[i]
		dx := target.x - m.X
		dy := target.y - m.Y
		dz := target.z - m.Z
		horizontalDistanceSq := dx*dx + dz*dz
		distanceSq := horizontalDistanceSq + dy*dy
		if horizontalDistanceSq < senses.playerDistanceSq {
			senses.playerDistanceSq = horizontalDistanceSq
			senses.nearestPlayer = target.player
		}
		if distanceSq < senses.nearestPlayerDistanceSq {
			senses.nearestPlayerDistanceSq = distanceSq
		}
		if m.Tamed && m.Owner != "" && target.player.name == m.Owner {
			senses.ownerPlayer = target.player
		}
		// 驯服狼的主人的最近攻击者（玩家）优先级高于普通索敌。
		if m.Kind == mobWolf && m.Tamed && senses.ownerPlayer != nil && target.attackable &&
			target.player.entityID == senses.ownerPlayer.lastHurtEntityID.Load() &&
			s.worldAge.Load()-senses.ownerPlayer.lastHurtAt.Load() <= 200 {
			senses.ownerAttacker = target.player
			senses.ownerAttackerDistanceSq = horizontalDistanceSq
		}
		if m.Kind == mobWolf && m.Tamed && senses.ownerPlayer != nil && target.attackable &&
			target.player.entityID == senses.ownerPlayer.lastAttackEntityID.Load() &&
			s.worldAge.Load()-senses.ownerPlayer.lastAttackAt.Load() <= 200 {
			senses.ownerTarget = target.player
			senses.ownerTargetDistanceSq = horizontalDistanceSq
		}
		if m.HurtByName != "" && target.player.name == m.HurtByName && target.attackable &&
			!(horizontalDistanceSq > 4 && target.invisible) {
			senses.attackerPlayer = target.player
			senses.attackerDistanceSq = horizontalDistanceSq
		}
		if m.TargetName != "" && target.player.name == m.TargetName && target.attackable &&
			!(horizontalDistanceSq > 4 && target.invisible) {
			senses.retained = target.player
			senses.retainedDistanceSq = horizontalDistanceSq
		}
		// 距离先判：大多数玩家都比当前最近目标远，能跳过效果/装备查询。
		if horizontalDistanceSq < senses.nearestDistanceSq && target.attackable &&
			!(m.Kind == mobPiglin && !m.Angry && target.wearsGoldArmor()) &&
			!(horizontalDistanceSq > 4 && target.invisible) {
			// 普通索敌要求视线（近似原版 NearestAttackableTargetGoal 的
			// mustSee）：被墙挡住的玩家不算“最近的可见玩家”。
			if horizontalDistanceSq <= stats.followRange*stats.followRange &&
				!s.aiTargetSightClear(m, target.x, target.y, target.z) {
				continue
			}
			senses.nearestDistanceSq = horizontalDistanceSq
			senses.nearest = target.player
		}
	}

	if senses.nearest != nil {
		senses.nearestDistance = math.Sqrt(senses.nearestDistanceSq)
	}
	if senses.ownerAttacker != nil {
		senses.ownerAttackerDistance = math.Sqrt(senses.ownerAttackerDistanceSq)
	}
	if senses.ownerTarget != nil {
		senses.ownerTargetDistance = math.Sqrt(senses.ownerTargetDistanceSq)
	}
	if senses.attackerPlayer != nil {
		senses.attackerDistance = math.Sqrt(senses.attackerDistanceSq)
	}
	if senses.retained != nil {
		senses.retainedDistance = math.Sqrt(senses.retainedDistanceSq)
	}
	if senses.nearestPlayer != nil {
		senses.playerDistance = math.Sqrt(senses.playerDistanceSq)
	}
}
