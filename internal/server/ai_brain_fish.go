//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// Phase 6.1：普通水生鱼群与河豚 Brain/Activity 迁移。
//
//   - Cod / Salmon / TropicalFish：IDLE 复用 aquaticIdleTick 的三维游动、
//     受击 PanicTicks 加速与尾部结算；离水时推进鱼类窒息（AirTicks 300，
//     耗尽后每 20 tick 2 点溺水伤害）。
//   - Pufferfish：
//     * PANIC（priority 0）：5 格内有玩家或当前已膨胀时，按距离推进
//       DATA_PUFF_STATE（0→1→2 / 远离 5 格逐级回落）；2.5 格内 100 tick
//       冷却给玩家施加 60 tick 中毒；膨胀时 1.5 格内按 20 tick 冷却造成
//       1+state 接触伤害；元数据在状态变化时通过 env 队列广播。
//     * IDLE（priority 1）：无威胁且未膨胀时只做水生游动/窒息/尾部。
//
// 所有伤害/中毒副作用通过 aiContext 队列在 entityMu 解锁后结算。

const (
	pufferPuffRadius       = 3.0
	pufferDeflateRadius    = 5.0
	pufferPoisonRadius     = 2.5
	pufferPoisonCooldown   = 100
	pufferContactRadius    = 1.5
	pufferContactCooldown  = 20
	pufferPoisonDuration   = 60
	fishOutOfWaterAirTicks = 300
)

func init() {
	for _, kind := range []mobKind{mobCod, mobSalmon, mobTropicalFish} {
		registerBrainMob(kind, &brainSpec{
			activities: []brainActivitySpec{
				{activity: brainActivityIdle, priority: 0, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: fishIdleTick},
			},
		})
	}
	registerBrainMob(mobPufferfish, &brainSpec{
		sensors: sensePufferfish,
		memory: func(m *mob) aiBrainMemory {
			if m == nil {
				return aiBrainMemory{}
			}
			return aiBrainMemory{state: uint32(m.PufferPuffState)}
		},
		activities: []brainActivitySpec{
			{
				activity:    brainActivityPanic,
				priority:    0,
				canUse:      pufferPanicCanUse,
				canContinue: pufferPanicCanUse,
				tick:        pufferPanicTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        pufferIdleTick,
			},
		},
	})
}

func fishIdleTick(ctx *aiContext) {
	aquaticSuffocateStep(ctx)
	aquaticIdleTick(ctx)
}

// aquaticSuffocateStep 推进鱼类离水窒息：AirTicks 初始 300，在水里每 tick
// 重置；离水耗尽后每 20 tick 通过 damageMob 造成 2 点溺水伤害。
func aquaticSuffocateStep(ctx *aiContext) {
	m := ctx.m
	if m == nil || ctx.w == nil {
		return
	}
	if ctx.s.waterBodyAt(ctx.w, m.X, m.Y, m.Z) {
		m.AirTicks = fishOutOfWaterAirTicks
		m.DrownCooldown = 0
		return
	}
	if m.AirTicks > 0 {
		m.AirTicks--
		return
	}
	if m.DrownCooldown > 0 {
		m.DrownCooldown--
		return
	}
	m.DrownCooldown = 20
	var env mobEnvironment
	if ctx.s.damageMob(m, 2, ctx.s.drownDamageTypeID, &env) {
		ctx.queueEnv(env)
	}
}

func sensePufferfish(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	var nearest *session
	bestSq := math.MaxFloat64
	for i := range ctx.targets {
		t := &ctx.targets[i]
		if t.player == nil || t.player.isDead() || t.player.dimensionID() != m.Dim ||
			t.player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		dx, dz := t.x-m.X, t.z-m.Z
		distSq := dx*dx + dz*dz
		if distSq < bestSq {
			bestSq = distSq
			nearest = t.player
		}
	}
	if nearest != nil {
		ctx.playerTarget = nearest
		ctx.senses.nearestPlayer = nearest
		ctx.senses.playerDistanceSq = bestSq
		ctx.senses.playerDistance = math.Sqrt(bestSq)
		ctx.senses.nearestPlayerDistanceSq = bestSq
	}
}

func pufferPanicCanUse(ctx *aiContext) bool {
	if ctx == nil || ctx.m == nil {
		return false
	}
	if ctx.m.PufferPuffState > 0 {
		return true
	}
	return ctx.playerTarget != nil && ctx.senses.playerDistance <= pufferDeflateRadius
}

func pufferfishPuffMetadata(id int32, state uint8) []byte {
	// Pufferfish.DATA_PUFF_STATE 在 1.21.11 的序列化器是 VarInt（协议类型 1）。
	return protocol.EncodeEntityMetadataVarInt(id, protocol.EntityMetadataPufferfishPuffStateIndex, int32(state))
}

func pufferSetState(ctx *aiContext, state uint8) {
	m := ctx.m
	if state > 2 {
		state = 2
	}
	if m.PufferPuffState == state {
		return
	}
	m.PufferPuffState = state
	ctx.queueEnv(mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{pufferfishPuffMetadata(m.ID, state)},
	})
}

func pufferPanicTick(ctx *aiContext) {
	m := ctx.m
	target := ctx.playerTarget
	dist := ctx.senses.playerDistance
	state := m.PufferPuffState
	if target != nil {
		// 3 格内逐级膨胀；3–5 格保持当前膨胀；5 格外逐级回落。
		if dist <= pufferPuffRadius && state < 2 {
			state++
		} else if dist > pufferDeflateRadius && state > 0 {
			state--
		}
	} else if state > 0 {
		state--
	}
	pufferSetState(ctx, state)

	if m.PufferPoisonCooldown > 0 {
		m.PufferPoisonCooldown--
	}
	if target != nil && m.PufferPuffState > 0 && dist <= pufferPoisonRadius && m.PufferPoisonCooldown <= 0 {
		m.PufferPoisonCooldown = pufferPoisonCooldown
		ctx.q.pufferPoison = append(ctx.q.pufferPoison, target)
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
	if target != nil && m.PufferPuffState > 0 && dist <= pufferContactRadius && m.AttackCooldown <= 0 {
		m.AttackCooldown = pufferContactCooldown
		ctx.attackPlayer(target, float32(1+m.PufferPuffState))
	}
	aquaticSuffocateStep(ctx)
	aquaticIdleTick(ctx)
}

func pufferIdleTick(ctx *aiContext) {
	m := ctx.m
	if m.PufferPoisonCooldown > 0 {
		m.PufferPoisonCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
	pufferSetState(ctx, 0)
	aquaticSuffocateStep(ctx)
	aquaticIdleTick(ctx)
}
