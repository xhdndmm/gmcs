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

// aiTargetPriorityByKind 是逐物种目标来源优先级表；未列出的物种使用
// aiTargetPriorityDefault。驯服狼把主人的目标/攻击者置于自身攻击者之前
// （原版 DefendOwnerTargetGoal / DefendOwnerGoal 优先级高于 HurtByTargetGoal）。
var aiTargetPriorityByKind = map[mobKind][]aiTargetSource{
	mobWolf: {
		targetSourceOwnerAttacker,
		targetSourceOwnerTarget,
		targetSourceAttacker,
		targetSourceRetained,
		targetSourceNearest,
	},
	mobZombie:          aiTargetPriorityDefault,
	mobHusk:            aiTargetPriorityDefault,
	mobDrowned:         aiTargetPriorityDefault,
	mobZombieVillager:  aiTargetPriorityDefault,
	mobSkeleton:        aiTargetPriorityDefault,
	mobStray:           aiTargetPriorityDefault,
	mobBogged:          aiTargetPriorityDefault,
	mobWitherSkeleton:  aiTargetPriorityDefault,
	mobSpider:          aiTargetPriorityDefault,
	mobCaveSpider:      aiTargetPriorityDefault,
	mobCreeper:         aiTargetPriorityDefault,
	mobPiglin:          aiTargetPriorityDefault,
	mobPiglinBrute:     aiTargetPriorityDefault,
	mobZombifiedPiglin: aiTargetPriorityDefault,
	mobHoglin:          aiTargetPriorityDefault,
	mobZoglin:          aiTargetPriorityDefault,
	mobEnderman:        aiTargetPriorityDefault,
	mobPanda:           aiTargetPriorityDefault,
	mobPolarBear:       aiTargetPriorityDefault,
	mobGoat:            aiTargetPriorityDefault,
	mobBee:             aiTargetPriorityDefault,
	mobLlama:           aiTargetPriorityDefault,
	mobTraderLlama:     aiTargetPriorityDefault,
	mobIronGolem:       aiTargetPriorityDefault,
}

// aiTargetPriority 返回该物种的目标来源优先级顺序（从高到低）。
func aiTargetPriority(kind mobKind) []aiTargetSource {
	if order, ok := aiTargetPriorityByKind[kind]; ok {
		return order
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
	senses := &ctx.senses
	switch source {
	case targetSourceOwnerAttacker:
		if senses.ownerAttacker != nil && senses.ownerAttackerDistance <= followRange {
			return senses.ownerAttacker, senses.ownerAttackerDistance
		}
	case targetSourceOwnerTarget:
		if senses.ownerTarget != nil && senses.ownerTargetDistance <= followRange {
			return senses.ownerTarget, senses.ownerTargetDistance
		}
	case targetSourceAttacker:
		if senses.attackerPlayer != nil && senses.attackerDistance <= followRange {
			return senses.attackerPlayer, senses.attackerDistance
		}
	case targetSourceRetained:
		if senses.retained != nil && senses.retainedDistance <= followRange {
			return senses.retained, senses.retainedDistance
		}
	case targetSourceNearest:
		if senses.nearest != nil {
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
	for _, source := range aiTargetPriority(ctx.m.Kind) {
		if skipSource != nil && skipSource(source) {
			continue
		}
		if player, distance := aiTargetSourceCandidate(ctx, source); player != nil {
			return player, distance
		}
	}
	return nil, 0
}
