//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// Phase 4.2.1 / 阶段 D1：Giant / Illusioner Brain/Activity 迁移。
//
//   - Giant：通用 Brain FIGHT/IDLE 近战/游荡。
//   - Illusioner：按原版 SpellcasterIllager 实现施法状态机：
//     IllusionerMirrorSpellGoal（优先级 4，冷却 340 tick）在无隐身时施放
//     DISAPPEAR（id 4），warmup 后获得 1200 tick 隐身；IllusionerBlindnessSpellGoal
//     （优先级 5，冷却 180 tick）仅 Hard 难度且目标 ID 改变时施放 BLINDNESS
//     （id 5），warmup 后目标失明 400 tick。施法期间同步 DATA_SPELL_CASTING_ID
//     （索引 17）并停止走位/攻击。原版镜像分身是客户端根据 isInvisible 与
//     受伤/1200 tick 计时本地渲染的 4 个偏移副本，服务端不生成假实体；这里
//     通过隐身效果与共享 flags 同步让客户端渲染镜像。Raider prey pre-AI 保持。

func init() {
	registerBrainMob(mobGiant, &brainSpec{
		activities: []brainActivitySpec{
			{activity: brainActivityFight, priority: 0, canUse: brainMeleeTargetInRange, canContinue: brainMeleeTargetInRange, tick: brainMeleeFightTick},
			{activity: brainActivityIdle, priority: 1, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: brainWanderTick},
		},
	})
	registerBrainMob(mobIllusioner, &brainSpec{
		memory: illusionerBrainMemory,
		activities: []brainActivitySpec{
			{activity: brainActivityFight, priority: 0, canUse: brainMeleeTargetInRange, canContinue: brainMeleeTargetInRange, tick: illusionerFightTick},
			{activity: brainActivityIdle, priority: 1, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: illusionerIdleTick},
		},
	})
}

const (
	illusionerSpellMirrorID           uint8 = 4 // SpellcasterIllager.IllagerSpell.DISAPPEAR
	illusionerSpellBlindnessID        uint8 = 5 // SpellcasterIllager.IllagerSpell.BLINDNESS
	illusionerSpellCastTicks                = 20
	illusionerSpellWarmupTicks              = 10 // adjustedTickDelay(20) = ceil(20/2)
	illusionerMirrorIntervalTicks           = 340
	illusionerBlindnessIntervalTicks        = 180
	illusionerMirrorInvisibilityTicks       = 1200
	illusionerBlindnessTicks                = 400
	// 原版 Illusioner.registerGoals: new BowAttackGoal(this, 1.0, 20, 15.0f)。
	// performRangedAttack 以 1.6 速度射箭（箭矢基础伤害 2）。
	illusionerBowRange            = 15.0
	illusionerBowInterval         = 20
	illusionerArrowSpeed          = 1.6
	illusionerArrowDamage float32 = 2
)

func illusionerBrainMemory(m *mob) aiBrainMemory {
	if m == nil || m.illusioner == nil {
		return aiBrainMemory{}
	}
	st := m.illusioner
	return aiBrainMemory{
		state:    uint32(st.SpellID),
		timer:    int32(st.SpellCastTicks),
		targetID: st.LastBlindTargetID,
		cooldown: int32(st.MirrorCooldown),
	}
}

func illusionerCooldownTick(m *mob) {
	if m == nil {
		return
	}
	st := m.illusioner
	if st == nil {
		return
	}
	if st.MirrorCooldown > 0 {
		st.MirrorCooldown--
	}
	if st.BlindnessCooldown > 0 {
		st.BlindnessCooldown--
	}
}

func illusionerStartSpell(ctx *aiContext, spellID uint8, cooldown *int, interval int) {
	if ctx == nil || ctx.m == nil || cooldown == nil {
		return
	}
	m := ctx.m
	st := m.illusionerState()
	st.SpellID = spellID
	st.SpellCastTicks = illusionerSpellCastTicks
	st.SpellWarmup = illusionerSpellWarmupTicks
	*cooldown = interval
	ctx.queueEnv(mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{
			protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataSpellCastingIndex, spellID),
		},
	})
}

// illusionerTickCasting 推进施法倒计时：warmup 到 0 时结算当前法术，施法总
// 时长结束时清空 DATA_SPELL_CASTING_ID；期间停止走位/攻击并看向目标。
func illusionerTickCasting(ctx *aiContext, nearest *session) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	st := m.illusionerState()
	if nearest != nil {
		px, py, pz, _, _ := nearest.playerPosition()
		ctx.lookAt(px, py+1, pz)
	}
	if st.SpellWarmup > 0 {
		st.SpellWarmup--
		if st.SpellWarmup == 0 {
			switch st.SpellID {
			case illusionerSpellMirrorID:
				applyMobEffectInstance(&m.Effects, registry.MobEffectInvisibility, illusionerMirrorInvisibilityTicks, 0)
				effect := m.Effects[registry.MobEffectInvisibility]
				ctx.queueEnv(mobEnvironment{
					dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
					packets: [][]byte{
						mobEffectPacket(m.ID, registry.MobEffectInvisibility, effect),
						protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, mobSharedFlags(m)),
					},
				})
			case illusionerSpellBlindnessID:
				if nearest != nil {
					if packet := nearest.applyEffect(registry.MobEffectBlindness, illusionerBlindnessTicks, 0, false); packet != nil {
						nearest.tryWrite(packet)
					}
				}
			}
		}
	}
	if st.SpellCastTicks > 0 {
		st.SpellCastTicks--
		if st.SpellCastTicks == 0 {
			st.SpellID = 0
			ctx.queueEnv(mobEnvironment{
				dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
				packets: [][]byte{
					protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataSpellCastingIndex, 0),
				},
			})
		}
	}
	ctx.queueMove()
}

// illusionerBowFightTick 复刻原版 BowAttackGoal(1.0, 20, 15.0f)：
// 目标在 15 格内且视线畅通时停下、转向目标并按 20 tick 间隔射箭；
// 超出射程或视线被阻挡时寻路接近。Illusioner 没有近战 Goal。
func illusionerBowFightTick(ctx *aiContext, nearest *session) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	nearestDist := ctx.senses.nearestDistance
	if nearestDist <= illusionerBowRange && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz) {
		ctx.lookAt(px, py+1, pz)
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = illusionerBowInterval
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
				targetX: px, targetY: py + 1.0, targetZ: pz,
				damage: illusionerArrowDamage, speed: illusionerArrowSpeed,
				name: "an arrow", noDrop: true,
			})
		}
		finishBrainAction(ctx, false, false)
		return
	}
	attempted := true
	moved := ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
	finishBrainAction(ctx, attempted, moved)
}

func illusionerFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	illusionerCooldownTick(m)
	st := m.illusioner
	if st != nil && st.SpellCastTicks > 0 {
		illusionerTickCasting(ctx, nearest)
		return
	}
	if nearest != nil {
		if (st == nil || st.MirrorCooldown <= 0) && !m.Effects[registry.MobEffectInvisibility].active {
			st = m.illusionerState()
			illusionerStartSpell(ctx, illusionerSpellMirrorID, &st.MirrorCooldown, illusionerMirrorIntervalTicks)
			ctx.queueMove()
			return
		}
		targetID := int32(nearest.entityID)
		if (st == nil || (st.BlindnessCooldown <= 0 && targetID != st.LastBlindTargetID)) &&
			ctx.s.difficultyID() == uint8(config.DifficultyHard) {
			st = m.illusionerState()
			st.LastBlindTargetID = targetID
			illusionerStartSpell(ctx, illusionerSpellBlindnessID, &st.BlindnessCooldown, illusionerBlindnessIntervalTicks)
			ctx.queueMove()
			return
		}
		illusionerBowFightTick(ctx, nearest)
		return
	}
	finishBrainAction(ctx, false, false)
}

func illusionerIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	illusionerCooldownTick(m)
	if st := m.illusioner; st != nil && st.SpellCastTicks > 0 {
		illusionerTickCasting(ctx, nil)
		return
	}
	brainWanderTick(ctx)
}
