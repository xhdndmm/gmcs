//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"slices"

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

func fishSchoolingKind(kind mobKind) bool {
	return kind == mobCod || kind == mobSalmon || kind == mobTropicalFish
}

func fishSchoolMaxSize(kind mobKind) int {
	if kind == mobSalmon {
		return 5 // Salmon.getMaxSchoolSize
	}
	return 4 // Mob.getMaxSpawnClusterSize：Cod/TropicalFish 未覆写
}

func salmonVariantMetadata(id int32, variant uint8) []byte {
	return protocol.EncodeEntityMetadataVarInt(id, protocol.EntityMetadataSalmonVariantIndex, int32(variant))
}

func fishIdleTick(ctx *aiContext) {
	aquaticSuffocateStep(ctx)
	m := ctx.m
	if m.PanicTicks > 0 {
		aquaticIdleTick(ctx)
		return
	}
	if fishSchoolingKind(m.Kind) {
		fishSchoolLeaderCleanup(ctx)
		if fishSchoolFollowStep(ctx) {
			return
		}
		if m.FishSchoolNextJoinTicks > 0 {
			m.FishSchoolNextJoinTicks--
		} else {
			fishSchoolTryJoin(ctx)
			if fishSchoolFollowStep(ctx) {
				return
			}
		}
	}
	aquaticIdleTick(ctx)
}

// fishSchoolLeaderCleanup 对应 AbstractSchoolingFish.tick：有跟随者时每 tick
// 以 1/200 概率统计 8 格同种数量，只剩自己则重置 SchoolSize=1。
func fishSchoolLeaderCleanup(ctx *aiContext) {
	m := ctx.m
	if m == nil || m.FishSchoolSize <= 1 {
		return
	}
	if ctx.nextInt(200) != 1 {
		return
	}
	count := 0
	mx, my, mz, mKind, mDim := m.X, m.Y, m.Z, m.Kind, m.Dim
	for _, other := range ctx.s.mobs {
		if other == nil || other.Dead || other.Kind != mKind || other.Dim != mDim {
			continue
		}
		if math.Abs(other.X-mx) <= 8 && math.Abs(other.Y-my) <= 8 && math.Abs(other.Z-mz) <= 8 {
			count++
			if count > 1 {
				return
			}
		}
	}
	if count <= 1 {
		m.FishSchoolSize = 1
	}
}

func fishSchoolStopFollowing(s *Server, m, leader *mob) {
	if m == nil || m.FishSchoolLeaderID == 0 {
		return
	}
	if leader == nil && s != nil {
		leader = s.mobs[m.FishSchoolLeaderID]
	}
	m.FishSchoolLeaderID = 0
	m.FishSchoolPathTicks = 0
	if leader != nil && leader.FishSchoolSize > 1 {
		leader.FishSchoolSize--
	}
}

// fishSchoolTryJoin 对应 FollowFlockLeaderGoal 的 8 格半径聚合：优先选择
// 已可被跟随的领队，否则自己成为领队；按实体 ID 升序分配以保证确定性。
func fishSchoolTryJoin(ctx *aiContext) {
	m := ctx.m
	if m == nil || m.FishSchoolLeaderID != 0 {
		return
	}
	next := (200 + ctx.nextInt(200)%20 + 1) / 2 // reducedTickDelay(200 + rand(200)%20)
	m.FishSchoolNextJoinTicks = next
	var idBuf [32]int32
	ids := idBuf[:0]
	mx, my, mz, mKind, mDim := m.X, m.Y, m.Z, m.Kind, m.Dim
	for id, other := range ctx.s.mobs {
		if other == nil || other == m || other.Dead || other.Kind != mKind || other.Dim != mDim {
			continue
		}
		if math.Abs(other.X-mx) <= 8 && math.Abs(other.Y-my) <= 8 && math.Abs(other.Z-mz) <= 8 {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		if m.FishSchoolSize < 1 {
			m.FishSchoolSize = 1
		}
		return
	}
	slices.Sort(ids)
	leader := m
	leaderID := m.ID
	for _, id := range ids {
		other := ctx.s.mobs[id]
		if other.FishSchoolSize > 1 && other.FishSchoolSize < fishSchoolMaxSize(other.Kind) {
			leader, leaderID = other, other.ID
			break
		}
	}
	if leader == m {
		if m.FishSchoolSize < 1 {
			m.FishSchoolSize = 1
		}
	}
	capacity := fishSchoolMaxSize(leader.Kind) - leader.FishSchoolSize
	if leader != m && capacity > 0 {
		m.FishSchoolLeaderID = leaderID
		m.FishSchoolPathTicks = 0
		leader.FishSchoolSize++
		capacity--
	}
	for _, id := range ids {
		if capacity <= 0 {
			break
		}
		other := ctx.s.mobs[id]
		if other == leader || other.FishSchoolLeaderID != 0 {
			continue
		}
		other.FishSchoolLeaderID = leaderID
		other.FishSchoolPathTicks = 0
		leader.FishSchoolSize++
		capacity--
	}
}

// fishSchoolFollowStep 模拟 FollowFlockLeaderGoal 的跟随：领队距离 >11 格、
// 死亡或换种类时解除跟随；每 5 tick（adjustedTickDelay(10)）把 wander 目标
// 指向领队并交由三维水生路径跟随。
func fishSchoolFollowStep(ctx *aiContext) bool {
	m := ctx.m
	if m == nil || m.FishSchoolLeaderID == 0 {
		return false
	}
	leader := ctx.s.mobs[m.FishSchoolLeaderID]
	if leader == nil || leader.Dead || leader.Dim != m.Dim || leader.Kind != m.Kind ||
		!fishSchoolingKind(leader.Kind) || !fishSchoolInRange(m, leader) {
		fishSchoolStopFollowing(ctx.s, m, leader)
		return false
	}
	if m.FishSchoolPathTicks > 0 {
		m.FishSchoolPathTicks--
	}
	if m.FishSchoolPathTicks <= 0 {
		m.FishSchoolPathTicks = 5
		m.WanderX, m.WanderY, m.WanderZ = leader.X, leader.Y, leader.Z
		m.clearPath()
		m.PathStep = 0
		m.Path3D = false
		m.SwimTicks = 5
	}
	moved := ctx.s.swimMob(ctx.w, m, ctx.stats.walkSpeed)
	ctx.attemptedMove = true
	ctx.moved = moved
	aquaticFinishStep(ctx, true, moved)
	return true
}

func fishSchoolInRange(m, leader *mob) bool {
	dx, dy, dz := leader.X-m.X, leader.Y-m.Y, leader.Z-m.Z
	return dx*dx+dy*dy+dz*dz <= 121 // AbstractSchoolingFish.inRangeOfLeader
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
	mx, mz, mDim := m.X, m.Z, m.Dim
	if !finiteFloat(mx) || !finiteFloat(mz) {
		return
	}
	var nearest *session
	bestSq := math.MaxFloat64
	for i := range ctx.targets {
		t := &ctx.targets[i]
		if t.player == nil {
			continue
		}
		if !finiteFloat(t.x) || !finiteFloat(t.z) {
			continue
		}
		dx, dz := t.x-mx, t.z-mz
		distSq := dx*dx + dz*dz
		if distSq >= bestSq {
			continue
		}
		if !t.player.isJoined() || t.player.isDead() || t.player.dimensionID() != mDim ||
			t.player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		bestSq = distSq
		nearest = t.player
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
	return ctx.playerTarget != nil && ctx.senses.playerDistanceSq <= pufferDeflateRadius*pufferDeflateRadius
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
	distSq := ctx.senses.playerDistanceSq
	state := m.PufferPuffState
	if target != nil {
		// 3 格内逐级膨胀；3–5 格保持当前膨胀；5 格外逐级回落。
		if distSq <= pufferPuffRadius*pufferPuffRadius && state < 2 {
			state++
		} else if distSq > pufferDeflateRadius*pufferDeflateRadius && state > 0 {
			state--
		}
	} else if state > 0 {
		state--
	}
	pufferSetState(ctx, state)

	if m.PufferPoisonCooldown > 0 {
		m.PufferPoisonCooldown--
	}
	if target != nil && m.PufferPuffState > 0 && distSq <= pufferPoisonRadius*pufferPoisonRadius && m.PufferPoisonCooldown <= 0 {
		m.PufferPoisonCooldown = pufferPoisonCooldown
		ctx.q.pufferPoison = append(ctx.q.pufferPoison, target)
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
	if target != nil && m.PufferPuffState > 0 && distSq <= pufferContactRadius*pufferContactRadius && m.AttackCooldown <= 0 {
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
