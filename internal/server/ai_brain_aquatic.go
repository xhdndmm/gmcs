//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Phase 4.4.2：水域/两栖 Brain/Activity 迁移：Axolotl / Squid / GlowSquid / Dolphin。
//
// Axolotl:
//   - PLAY_DEAD（priority 0）：装死期间停止移动/逃跑/寻路与看向目标，仅
//     递减受击/攻击冷却（原 AxolotlMoveControl/AxolotlLookControl 不 tick）。
//   - HUNT（priority 1）：追踪并攻击 8 格内的 axolotl_always_hostiles
//     （Drowned / Guardian / ElderGuardian）与 axolotl_hunt_targets
//     （Cod / GlowSquid / Pufferfish / Salmon / Squid / Tadpole / TropicalFish）。
//   - IDLE（priority 2）：保留水生游动与 Panic 加速；离水时允许陆地游荡。
//
// Squid / GlowSquid / Dolphin:
//   - IDLE（priority 0）：保留原 stats.aquatic 三维游动、panic 加速与尾部结算；
//     Dolphin 的恩惠/换气 pre-AI 逻辑仍在共享前置阶段运行；受击喷墨在
//     damageMob 中按种类分别使用 squid_ink / glow_squid_ink。

const (
	axolotlHuntRange       = 8.0
	axolotlAttackDamage    = float32(2)
	axolotlAttackReach     = 2.2
	axolotlAttackVertReach = 2.0
)

func init() {
	registerBrainMob(mobAxolotl, &brainSpec{
		sensors: senseAxolotl,
		activities: []brainActivitySpec{
			{
				activity:    brainActivityPlayDead,
				priority:    0,
				canUse:      axolotlPlayDeadCanUse,
				canContinue: axolotlPlayDeadCanUse,
				tick:        axolotlPlayDeadTick,
			},
			{
				activity:    brainActivityHunt,
				priority:    1,
				canUse:      axolotlHuntCanUse,
				canContinue: axolotlHuntCanUse,
				tick:        axolotlHuntTick,
			},
			{activity: brainActivityIdle, priority: 2, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: axolotlIdleTick},
		},
	})
	for _, kind := range []mobKind{mobSquid, mobGlowSquid, mobDolphin} {
		registerBrainMob(kind, &brainSpec{
			activities: []brainActivitySpec{
				{activity: brainActivityIdle, priority: 0, canUse: alwaysTrueBrain, canContinue: alwaysTrueBrain, tick: aquaticIdleTick},
			},
		})
	}
}

func axolotlPlayDeadCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.m.Kind == mobAxolotl && ctx.m.AxolotlPlayingDead
}

func axolotlPlayDeadTick(ctx *aiContext) {
	m := ctx.m
	m.PanicTicks = 0
	m.WanderTicks = 0
	m.clearPath()
	m.PathStep = 0
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
}

const r1805BlockStateBitsetWords = (registry.BlockWaterloggedStateCount + 63) / 64

type r1805BlockStateBitset [r1805BlockStateBitsetWords]uint64

func (b *r1805BlockStateBitset) set(state uint16) {
	if int(state) < registry.BlockWaterloggedStateCount {
		b[state>>6] |= 1 << (state & 63)
	}
}

func (b *r1805BlockStateBitset) has(state uint16) bool {
	if int(state) >= registry.BlockWaterloggedStateCount {
		return false
	}
	return b[state>>6]&(1<<(state&63)) != 0
}

var r1805AxolotlHuntKinds = sync.OnceValue(func() *[4]uint64 {
	bits := new([4]uint64)
	for _, k := range []mobKind{
		mobDrowned, mobGuardian, mobElderGuardian,
		mobCod, mobGlowSquid, mobPufferfish, mobSalmon, mobSquid, mobTadpole, mobTropicalFish,
	} {
		bits[k>>6] |= 1 << (k & 63)
	}
	return bits
})

func axolotlHuntsKind(kind mobKind) bool {
	bits := r1805AxolotlHuntKinds()
	return bits[kind>>6]&(1<<(kind&63)) != 0
}

// senseAxolotl 复用通用玩家感知，并扫描同维度 8 格内最近的水生猎物。
// 遍历 s.mobs 时以 ID 打破距离相同的并列，保证随机种子下结果确定。
func senseAxolotl(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || ctx.s == nil {
		return
	}
	ctx.s.senseMob(ctx)
	m := ctx.m
	mx, my, mz, mDim := m.X, m.Y, m.Z, m.Dim
	if !finiteFloat(mx) || !finiteFloat(my) || !finiteFloat(mz) {
		ctx.mobPrey = nil
		m.AxolotlTargetID = 0
		return
	}
	huntKinds := r1805AxolotlHuntKinds()
	var best *mob
	bestDistSq := axolotlHuntRange * axolotlHuntRange
	var bestID int32
	for _, other := range ctx.s.mobs {
		if other == nil || other == m || other.Dead || other.Dim != mDim {
			continue
		}
		if huntKinds[other.Kind>>6]&(1<<(other.Kind&63)) == 0 {
			continue
		}
		if !finiteFloat(other.X) || !finiteFloat(other.Y) || !finiteFloat(other.Z) {
			continue
		}
		dx, dy, dz := other.X-mx, other.Y-my, other.Z-mz
		distSq := dx*dx + dy*dy + dz*dz
		if !finiteFloat(distSq) || distSq > bestDistSq || (distSq == bestDistSq && best != nil && other.ID >= bestID) {
			continue
		}
		best = other
		bestDistSq = distSq
		bestID = other.ID
	}
	ctx.mobPrey = best
	if best == nil {
		m.AxolotlTargetID = 0
	} else {
		m.AxolotlTargetID = best.ID
	}
}

func axolotlHuntCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && !ctx.m.AxolotlPlayingDead && ctx.mobPrey != nil
}

func axolotlHuntTick(ctx *aiContext) {
	m := ctx.m
	prey := ctx.mobPrey
	if prey == nil {
		return
	}
	dx, dy, dz := prey.X-m.X, prey.Y-m.Y, prey.Z-m.Z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	moved := false
	attempted := false
	if distance <= axolotlAttackReach && math.Abs(dy) < axolotlAttackVertReach {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
			var env mobEnvironment
			if ctx.s.damageMobFrom(m, prey, axolotlAttackDamage, ctx.s.mobAttackDamageTypeID, &env) {
				ctx.queueEnv(env)
			}
		}
	} else {
		attempted = true
		moved = axolotlSwimToward(ctx, prey.X, prey.Y, prey.Z, ctx.stats.walkSpeed)
	}
	ctx.attemptedMove = attempted
	ctx.moved = moved
	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
	} else if attempted && !ctx.stats.aquatic {
		m.StuckTicks++
		if m.StuckTicks >= mobStuckTicks {
			m.StuckTicks = 0
			moved = ctx.sideStepCore()
			ctx.moved = moved
		}
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 && distance > axolotlAttackReach {
		m.AttackCooldown--
	}
	rotated := false
	if !moved && !ctx.fluidMoved {
		rotated = ctx.s.tickMobLook(m, ctx.senses.nearestPlayer, ctx.senses.playerDistance)
	}
	if moved || ctx.fluidMoved {
		ctx.queueMove()
	} else if rotated {
		ctx.queueLookSync()
	}
}

// axolotlSwimToward 朝目标点游动一步；目标点在水中时保持在水体内，离水时
// 回退到水平地面移动（美西螈可短暂离水爬行）。
func axolotlSwimToward(ctx *aiContext, tx, ty, tz, speed float64) bool {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.w == nil {
		return false
	}
	m := ctx.m
	w := ctx.w
	if !finiteFloat(tx) || !finiteFloat(ty) || !finiteFloat(tz) || !finiteFloat(speed) ||
		!finiteFloat(m.X) || !finiteFloat(m.Y) || !finiteFloat(m.Z) || speed <= 0 {
		return false
	}
	dx, dy, dz := tx-m.X, ty-m.Y, tz-m.Z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if !finiteFloat(distance) || distance < 0.1 {
		return false
	}
	step := min(speed, distance)
	nx := m.X + dx/distance*step
	ny := m.Y + dy/distance*step
	nz := m.Z + dz/distance*step
	if !finiteFloat(nx) || !finiteFloat(ny) || !finiteFloat(nz) {
		return false
	}
	if ctx.s.waterBodyAt(w, nx, ny, nz) {
		m.X, m.Y, m.Z = nx, ny, nz
		m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
		return true
	}
	return ctx.s.moveMobToward(w, m, tx, tz, speed)
}

func axolotlIdleTick(ctx *aiContext) {
	m := ctx.m
	if ctx.w != nil && !ctx.s.waterBodyAt(ctx.w, m.X, m.Y, m.Z) {
		// 离水时保持原有被动游荡/逃跑逻辑，仅使用地面寻路，避免美西螈在
		// 岸上完全静止。
		attempted := false
		moved := false
		if m.PanicTicks > 0 {
			m.PanicTicks--
			attempted = true
			moved = ctx.s.fleeMob(ctx.w, m, ctx.stats.walkSpeed*mobPanicSpeed)
		} else {
			m.WanderTicks--
			if m.WanderTicks <= 0 {
				m.WanderTicks = 40 + int(ctx.random()%80)
				angle := float64(ctx.random()%6283185) / 1000000
				m.WanderX = m.X + math.Cos(angle)*6
				m.WanderZ = m.Z + math.Sin(angle)*6
			}
			attempted = true
			moved = ctx.navigateCore(m.WanderX, m.Y, m.WanderZ, mobWanderSpeed)
		}
		ctx.attemptedMove = attempted
		ctx.moved = moved
		if moved || ctx.fluidMoved {
			m.StuckTicks = 0
		} else if attempted {
			m.StuckTicks++
			if m.StuckTicks >= mobStuckTicks {
				m.StuckTicks = 0
				moved = ctx.sideStepCore()
				ctx.moved = moved
			}
		}
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		rotated := false
		if !moved && !ctx.fluidMoved {
			rotated = ctx.s.tickMobLook(m, ctx.senses.nearestPlayer, ctx.senses.playerDistance)
		}
		if moved || ctx.fluidMoved {
			ctx.queueMove()
		} else if rotated {
			ctx.queueLookSync()
		}
		return
	}
	aquaticIdleTick(ctx)
}

func aquaticIdleTick(ctx *aiContext) {
	m := ctx.m
	if m.Kind == mobDolphin {
		ctx.s.tickDolphinBreath(ctx)
	}
	swimSpeed := ctx.stats.walkSpeed
	if m.PanicTicks > 0 {
		m.PanicTicks--
		swimSpeed *= mobPanicSpeed
	}
	attemptedMove := true
	moved := false
	if m.Kind == mobDolphin && ctx.s.tickDolphinGuideMove(ctx, swimSpeed) {
		moved = true
	} else {
		moved = ctx.s.swimMob(ctx.w, m, swimSpeed)
	}
	ctx.attemptedMove = attemptedMove
	ctx.moved = moved
	aquaticFinishStep(ctx, attemptedMove, moved)
}

// aquaticFinishStep 是 aquaticIdleTick 与鱼群 follower 路径共用的公共尾部：
// 卡住侧移、冷却、朝向同步与移动广播。
func aquaticFinishStep(ctx *aiContext, attemptedMove, moved bool) {
	m := ctx.m
	if moved || ctx.fluidMoved {
		m.StuckTicks = 0
	} else if attemptedMove && !ctx.stats.aquatic {
		m.StuckTicks++
		if m.StuckTicks >= mobStuckTicks {
			m.StuckTicks = 0
			moved = ctx.sideStepCore()
			ctx.moved = moved
		}
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
	rotated := false
	if !moved && !ctx.fluidMoved {
		rotated = ctx.s.tickMobLook(m, ctx.senses.nearestPlayer, ctx.senses.playerDistance)
	}
	if moved || ctx.fluidMoved {
		ctx.queueMove()
	} else if rotated {
		ctx.queueLookSync()
	}
}

// tickDolphinBreath 近似海豚水面换气：头部露出水面时重置 4800 tick 氧气；
// 长时间潜水耗尽后每 20 tick 受 2 点溺水伤害。
func (s *Server) tickDolphinBreath(ctx *aiContext) {
	m := ctx.m
	if m == nil || ctx.w == nil {
		return
	}
	atSurface := !isWaterState(ctx.w.BlockAtNoLoad(
		int(math.Floor(m.X)), int(math.Floor(m.Y+1.5)), int(math.Floor(m.Z))))
	if atSurface {
		m.AirTicks = 4800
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
	if s.damageMob(m, 2, s.drownDamageTypeID, &env) {
		ctx.queueEnv(env)
	}
}

// tickDolphinGuideMove 推进海豚引路记忆：目标为最近 buried_treasure 中心，
// 玩家离开/目标到达/记忆过期后停止；只在水体内朝目标游动，落到普通水生
// 游动回退。
func (s *Server) tickDolphinGuideMove(ctx *aiContext, speed float64) bool {
	m := ctx.m
	if m == nil || ctx.w == nil {
		return false
	}
	ds := m.dolphinState()
	if ds.GuideTicks <= 0 {
		return false
	}
	ds.GuideTicks--
	if m.Passenger != nil || m.Dim != world.DimensionOverworld {
		ds.GuideTicks = 0
		return false
	}
	if ds.GuidePlayer != "" {
		players := ctx.players
		if players == nil {
			players = s.playerSnapshot()
		}
		var owner *session
		for _, p := range players {
			if p != nil && p.name == ds.GuidePlayer {
				owner = p
				break
			}
		}
		if owner == nil || !owner.isJoined() || owner.isDead() || owner.dimensionID() != m.Dim ||
			owner.gameModeID() == uint8(config.GameModeSpectator) {
			ds.GuideTicks = 0
			return false
		}
		ox, _, oz, _, _ := owner.playerPosition()
		dx, dz := ox-m.X, oz-m.Z
		distSq := dx*dx + dz*dz
		if !finiteFloat(ox) || !finiteFloat(oz) || !finiteFloat(m.X) || !finiteFloat(m.Z) ||
			!finiteFloat(distSq) || distSq > 64*64 {
			ds.GuideTicks = 0
			return false
		}
	}
	if !finiteFloat(ds.GuideX) || !finiteFloat(ds.GuideZ) || !finiteFloat(m.X) || !finiteFloat(m.Z) ||
		!finiteFloat(speed) || speed <= 0 {
		ds.GuideTicks = 0
		return false
	}
	dx, dz := ds.GuideX-m.X, ds.GuideZ-m.Z
	distSq := dx*dx + dz*dz
	if !finiteFloat(distSq) || distSq < 9 {
		ds.GuideTicks = 0
		return false
	}
	distance := math.Sqrt(distSq)
	step := min(speed, distance)
	nx, nz := m.X+dx/distance*step, m.Z+dz/distance*step
	if !finiteFloat(nx) || !finiteFloat(nz) || !s.waterBodyAt(ctx.w, nx, m.Y, nz) {
		return false
	}
	m.X, m.Z = nx, nz
	m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
	return true
}
