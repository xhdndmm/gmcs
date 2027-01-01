//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

const (
	wardenPoseStanding = 0
	wardenPoseRoaring  = 11
	wardenPoseSniffing = 12
	wardenPoseEmerging = 13
	wardenPoseDigging  = 14

	wardenDigCooldownTicks = 1200 // 60s 无目标且无扰动后钻回地下
	wardenDigDurationTicks = 100  // 5s 钻地动画后移除
	wardenSniffAngerGain   = 35   // 原版 Sniffing 嗅探命中目标增加 35 愤怒
	wardenSniffRangeXZ     = 6.0
	wardenSniffRangeY      = 20.0
)

func (s *Server) setWardenPose(ctx *aiContext, pose int32) {
	if s == nil || ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	if m.WardenPose == pose {
		return
	}
	m.WardenPose = pose
	ctx.queueEnv(mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, pose)},
	})
}

// Phase 4.2.1：Warden Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 内目标时累计愤怒/施加黑暗、声波射程内
//     蓄力 34 tick 并发射声波（周期 100 tick）；否则按通用近战/寻路接近。
//   - IDLE（priority 1）：无目标时游荡（保留愤怒衰减 prehook/状态）。
//
// 声波经 aiQueues.sonicBooms 解锁后结算；Warden 的振动/愤怒伤害记忆与
// Boss 血条/事件保持既有独立路径。

func init() {
	registerBrainMob(mobWarden, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      wardenFightCanUse,
				canContinue: wardenFightCanUse,
				tick:        wardenFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        wardenIdleTick,
			},
		},
	})
}

func wardenBrainTarget(ctx *aiContext) (*session, float64) {
	if ctx == nil {
		return nil, 0
	}
	candidate := func(player *session, distance float64) bool {
		if player == nil || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) {
			return false
		}
		return isFiniteFloat64(distance) && distance >= 0
	}
	if candidate(ctx.senses.nearest, ctx.senses.nearestDistance) && ctx.senses.nearestDistance <= ctx.stats.followRange {
		return ctx.senses.nearest, ctx.senses.nearestDistance
	}
	if candidate(ctx.senses.attackerPlayer, ctx.senses.attackerDistance) && ctx.senses.attackerDistance <= ctx.stats.followRange {
		return ctx.senses.attackerPlayer, ctx.senses.attackerDistance
	}
	if candidate(ctx.senses.retained, ctx.senses.retainedDistance) && ctx.senses.retainedDistance <= ctx.stats.followRange {
		return ctx.senses.retained, ctx.senses.retainedDistance
	}
	if candidate(ctx.senses.nearest, ctx.senses.nearestDistance) {
		return ctx.senses.nearest, ctx.senses.nearestDistance
	}
	return nil, 0
}

func wardenFightCanUse(ctx *aiContext) bool {
	target, _ := wardenBrainTarget(ctx)
	return target != nil
}

// wardenIdleTick 处理出土（134 tick）、嗅探（84 tick）、振动调查与
// 普通游荡。出土/嗅探/调查期间停止移动，对应原版 EMERGE/SNIFF/INVESTIGATE。
func wardenIdleTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m, s := ctx.m, ctx.s
	if m.WardenDigTicks > 0 {
		m.WardenDigTicks--
		s.setWardenPose(ctx, wardenPoseDigging)
		if m.WardenDigTicks == 0 {
			m.Dead = true
		}
		finishBrainAction(ctx, false, false)
		return
	}
	if m.WardenEmergeTicks > 0 {
		m.WardenIdleTicks = 0
		m.WardenEmergeTicks--
		s.setWardenPose(ctx, wardenPoseEmerging)
		finishBrainAction(ctx, false, false)
		return
	}
	if m.WardenSniffTicks > 0 {
		m.WardenSniffTicks--
		s.setWardenPose(ctx, wardenPoseSniffing)
		if m.WardenSniffTicks == 0 {
			// 原版 Sniffing 结束时检测 6x20x6 范围内最近的可攻击目标：增加 35 愤怒并记录扰动点。
			var best *mobTargetPlayer
			bestDistSq := wardenSniffRangeXZ * wardenSniffRangeXZ
			mDim, mx, my, mz := m.Dim, m.X, m.Y, m.Z
			for i := range ctx.targets {
				t := &ctx.targets[i]
				if !t.attackable || t.dim != mDim || t.player == nil {
					continue
				}
				if math.Abs(t.y-my) > wardenSniffRangeY {
					continue
				}
				dx, dz := t.x-mx, t.z-mz
				if dSq := dx*dx + dz*dz; dSq <= bestDistSq {
					bestDistSq = dSq
					best = t
				}
			}
			if best != nil {
				m.WardenAnger = wardenSetAnger(m.WardenAnger + wardenSniffAngerGain)
				m.WardenDisturbanceX, m.WardenDisturbanceY, m.WardenDisturbanceZ = best.x, best.y, best.z
				m.WardenDisturbanceTicks = 100
				m.WardenIdleTicks = 0
			}
		}
		finishBrainAction(ctx, false, false)
		return
	}
	if m.WardenDisturbanceTicks > 0 {
		m.WardenIdleTicks = 0
		s.setWardenPose(ctx, wardenPoseStanding)
		m.WardenDisturbanceTicks--
		dx, dz := m.WardenDisturbanceX-m.X, m.WardenDisturbanceZ-m.Z
		if dx*dx+dz*dz <= 4 {
			m.WardenDisturbanceTicks = 0
			finishBrainAction(ctx, false, false)
			return
		}
		attempted := true
		moved := s.navigateMob(ctx.w, m, m.WardenDisturbanceX, m.WardenDisturbanceY, m.WardenDisturbanceZ, ctx.stats.walkSpeed*0.7)
		finishBrainAction(ctx, attempted, moved)
		return
	}
	if !m.PersistenceRequired && m.CustomName == "" {
		m.WardenIdleTicks++
		if m.WardenIdleTicks >= wardenDigCooldownTicks {
			m.WardenDigTicks = wardenDigDurationTicks
			s.setWardenPose(ctx, wardenPoseDigging)
			finishBrainAction(ctx, false, false)
			return
		}
	} else {
		m.WardenIdleTicks = 0
	}
	if m.WardenSniffCooldown > 0 {
		m.WardenSniffCooldown--
	}
	if m.WardenSniffCooldown <= 0 {
		m.WardenSniffTicks = 84 // ceil(83.2)
		m.WardenSniffCooldown = 120
		s.setWardenPose(ctx, wardenPoseSniffing)
		finishBrainAction(ctx, false, false)
		return
	}
	s.setWardenPose(ctx, wardenPoseStanding)
	if m.WardenAnger > 0 && s.worldAge.Load()%wardenAngerDecayInterval == 0 {
		m.WardenAnger = wardenDecayAnger(m.WardenAnger)
	}
	brainWanderTick(ctx)
}

func wardenFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m, s := ctx.m, ctx.s
	m.WardenIdleTicks = 0
	m.WardenDigTicks = 0
	if m.WardenEmergeTicks > 0 {
		m.WardenEmergeTicks--
		s.setWardenPose(ctx, wardenPoseEmerging)
	}
	nearest, nearestDistance := wardenBrainTarget(ctx)
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, _, _ := nearest.playerPosition()
	if nearestDistance <= 16 {
		m.WardenAnger = wardenSetAnger(m.WardenAnger + wardenAngerGainNearby)
		if wardenAngerLevelFor(m.WardenAnger) == wardenAngerAngry {
			if m.WardenDarknessCooldown > 0 {
				m.WardenDarknessCooldown--
			} else {
				m.WardenDarknessCooldown = 200
				if packet := nearest.applyEffect(registry.MobEffectDarkness, 200, 0, false); packet != nil {
					nearest.tryWrite(packet)
				}
			}
		}
	} else if m.WardenAnger > 0 && ctx.s.worldAge.Load()%wardenAngerDecayInterval == 0 {
		m.WardenAnger = wardenDecayAnger(m.WardenAnger)
	}
	if wardenSonicBoomInRange(nearestDistance, py-m.Y) {
		if m.WardenEmergeTicks == 0 {
			if m.ShootCooldown > 0 && m.ShootCooldown <= wardenSonicBoomChargeTicks {
				ctx.s.setWardenPose(ctx, wardenPoseRoaring)
			} else {
				ctx.s.setWardenPose(ctx, wardenPoseStanding)
			}
		}
		if m.ShootCooldown > 0 {
			m.ShootCooldown--
		}
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = wardenSonicBoomCycleTicks
			ctx.q.sonicBooms = append(ctx.q.sonicBooms, pendingSonicBoom{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: px, y: py, z: pz,
				damage: wardenSonicBoomDamage, name: "a sonic boom",
				damageTypeID: wardenSonicBoomDamageTypeID(ctx.s.magicDamageTypeID),
				darkness:     true, knockback: true,
				srcX: m.X, srcY: m.Y, srcZ: m.Z,
			})
		}
		finishBrainAction(ctx, false, false)
		return
	}
	if m.WardenEmergeTicks == 0 {
		ctx.s.setWardenPose(ctx, wardenPoseStanding)
	}
	brainMeleeFightTick(ctx)
}
