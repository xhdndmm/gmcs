//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// aiTargetSource 是目标来源（玩家目标）的优先级来源类型。
type aiTargetSource uint8

const (
	// targetSourceNearest：最近的有视线可攻击玩家。
	targetSourceNearest aiTargetSource = iota
	// targetSourceRetained：当前保留目标（TargetName）。
	targetSourceRetained
	// targetSourceAttacker：自身最近攻击者（HurtByName）。
	targetSourceAttacker
	// targetSourceOwnerTarget：驯服狼主人最近攻击的目标。
	targetSourceOwnerTarget
	// targetSourceOwnerAttacker：驯服狼主人的最近攻击者。
	targetSourceOwnerAttacker
)

// aiTargetPriorityDefault 是大多数敌对/中立生物的目标来源优先级
// （从高到低）：自身攻击者（原版 HurtByTargetGoal）> 当前保留目标 >
// 最近可见玩家（NearestAttackableTargetGoal）。
var aiTargetPriorityDefault = []aiTargetSource{
	targetSourceAttacker,
	targetSourceRetained,
	targetSourceNearest,
}

// aiTargetPriorityWolf 是驯服狼的目标来源优先级顺序（从高到低）。
var aiTargetPriorityWolf = []aiTargetSource{
	targetSourceOwnerAttacker,
	targetSourceOwnerTarget,
	targetSourceAttacker,
	targetSourceRetained,
	targetSourceNearest,
}

// aiTargetPriorityByKind 是按 mobKind 下标直接索引的目标来源优先级表；
// 使用定长数组替代 map，避免每次目标评估的哈希查找开销。
var aiTargetPriorityByKind [mobKindCount][]aiTargetSource

func init() {
	for i := range aiTargetPriorityByKind {
		aiTargetPriorityByKind[i] = aiTargetPriorityDefault
	}
	aiTargetPriorityByKind[mobWolf] = aiTargetPriorityWolf
}

// aiTargetPriority 返回该物种的目标来源优先级顺序（从高到低）。
func aiTargetPriority(kind mobKind) []aiTargetSource {
	if int(kind) < len(aiTargetPriorityByKind) {
		return aiTargetPriorityByKind[kind]
	}
	return aiTargetPriorityDefault
}

// aiTargetSourceCandidate 返回某个目标来源当前可用的玩家目标与距离；
// 距离超过 followRange 或目标不满足条件时返回 nil。
func aiTargetSourceCandidate(ctx *aiContext, source aiTargetSource) (*session, float64) {
	if ctx == nil || ctx.m == nil {
		return nil, 0
	}
	followRange := ctx.stats.followRange
	if !isFiniteFloat64(followRange) || followRange < 0 {
		return nil, 0
	}
	senses := &ctx.senses
	switch source {
	case targetSourceOwnerAttacker:
		if senses.ownerAttacker != nil && isFiniteFloat64(senses.ownerAttackerDistance) &&
			senses.ownerAttackerDistance >= 0 && senses.ownerAttackerDistance <= followRange {
			return senses.ownerAttacker, senses.ownerAttackerDistance
		}
	case targetSourceOwnerTarget:
		if senses.ownerTarget != nil && isFiniteFloat64(senses.ownerTargetDistance) &&
			senses.ownerTargetDistance >= 0 && senses.ownerTargetDistance <= followRange {
			return senses.ownerTarget, senses.ownerTargetDistance
		}
	case targetSourceAttacker:
		if senses.attackerPlayer != nil && isFiniteFloat64(senses.attackerDistance) &&
			senses.attackerDistance >= 0 && senses.attackerDistance <= followRange {
			return senses.attackerPlayer, senses.attackerDistance
		}
	case targetSourceRetained:
		if senses.retained != nil && isFiniteFloat64(senses.retainedDistance) &&
			senses.retainedDistance >= 0 && senses.retainedDistance <= followRange {
			return senses.retained, senses.retainedDistance
		}
	case targetSourceNearest:
		if senses.nearest != nil && isFiniteFloat64(senses.nearestDistance) &&
			senses.nearestDistance >= 0 {
			return senses.nearest, senses.nearestDistance
		}
	}
	return nil, 0
}

// selectAITargetPlayer 按物种目标优先级表选择玩家目标。skipSource 非 nil 时
// 可跳过某些来源（例如中立未激怒生物跳过非主人来源）。
func selectAITargetPlayer(ctx *aiContext, skipSource func(aiTargetSource) bool) (*session, float64) {
	if ctx == nil || ctx.m == nil {
		return nil, 0
	}
	senses := &ctx.senses
	if senses.nearest == nil && senses.retained == nil && senses.attackerPlayer == nil &&
		senses.ownerTarget == nil && senses.ownerAttacker == nil {
		return nil, 0
	}
	if skipSource == nil {
		followRange := ctx.stats.followRange
		if ctx.m.Kind == mobWolf {
			if senses.ownerAttacker != nil && senses.ownerAttackerDistance <= followRange {
				return senses.ownerAttacker, senses.ownerAttackerDistance
			}
			if senses.ownerTarget != nil && senses.ownerTargetDistance <= followRange {
				return senses.ownerTarget, senses.ownerTargetDistance
			}
		}
		if senses.attackerPlayer != nil && senses.attackerDistance <= followRange {
			return senses.attackerPlayer, senses.attackerDistance
		}
		if senses.retained != nil && senses.retainedDistance <= followRange {
			return senses.retained, senses.retainedDistance
		}
		if senses.nearest != nil {
			return senses.nearest, senses.nearestDistance
		}
		return nil, 0
	}
	for _, source := range aiTargetPriority(ctx.m.Kind) {
		if skipSource(source) {
			continue
		}
		if player, distance := aiTargetSourceCandidate(ctx, source); player != nil {
			return player, distance
		}
	}
	return nil, 0
}
