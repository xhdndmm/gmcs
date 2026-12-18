//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// Phase 4.2.1：Giant / Illusioner Brain/Activity 迁移。
//
//   - Giant：通用 Brain FIGHT/IDLE 近战/游荡。
//   - Illusioner：FIGHT/IDLE + 法术轮换近似（每 180 tick）：
//     失明目标（200 tick）与自身隐身（120 tick）交替；仍执行通用近战。
//     原版镜像分身实体未建模（作为已知近似保留），Raider prey pre-AI 保持。

func init() {
	registerBrainMob(mobGiant, &brainSpec{
		activities: []brainActivitySpec{
			{activity: brainActivityFight, priority: 0, canUse: brainMeleeTargetInRange, canContinue: brainMeleeTargetInRange, tick: brainMeleeFightTick},
			{activity: brainActivityIdle, priority: 1, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: brainWanderTick},
		},
	})
	registerBrainMob(mobIllusioner, &brainSpec{
		activities: []brainActivitySpec{
			{activity: brainActivityFight, priority: 0, canUse: brainMeleeTargetInRange, canContinue: brainMeleeTargetInRange, tick: illusionerFightTick},
			{activity: brainActivityIdle, priority: 1, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: illusionerIdleTick},
		},
	})
}

const illusionerSpellCooldownTicks = 180

func illusionerFightTick(ctx *aiContext) {
	m := ctx.m
	if m.IllusionerSpellCooldown > 0 {
		m.IllusionerSpellCooldown--
	}
	nearest := ctx.senses.nearest
	if nearest != nil && ctx.senses.nearestDistance <= 12 && m.IllusionerSpellCooldown <= 0 {
		m.IllusionerSpellCooldown = illusionerSpellCooldownTicks
		if m.IllusionerSpellStep%2 == 0 {
			if packet := nearest.applyEffect(registry.MobEffectBlindness, 200, 0, false); packet != nil {
				nearest.tryWrite(packet)
			}
		} else {
			applyMobEffectInstance(&m.Effects, registry.MobEffectInvisibility, 120, 0)
			effect := m.Effects[registry.MobEffectInvisibility]
			ctx.queueEnv(mobEnvironment{
				dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
				packets: [][]byte{
					mobEffectPacket(m.ID, registry.MobEffectInvisibility, effect),
					protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)),
				},
			})
		}
		m.IllusionerSpellStep++
	}
	brainMeleeFightTick(ctx)
}

func illusionerIdleTick(ctx *aiContext) {
	if ctx.m.IllusionerSpellCooldown > 0 {
		ctx.m.IllusionerSpellCooldown--
	}
	brainWanderTick(ctx)
}
