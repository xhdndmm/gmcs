//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Phase 4.2.1：Breeze Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 内目标时保留原版近似：贴脸 <3 格
//     向上 1.5 格跳跃后撤（拒绝落入实心方块），15 格风弹冷却 30 tick；
//     视线受阻或超程滑行接近。
//   - IDLE（priority 1）：无目标地面游荡。
//
// 风弹经 aiQueues.arrows 排队；跳跃冷却/位置写回 mob 字段。

func init() {
	registerBrainMob(mobBreeze, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainMeleeTargetInRange,
				canContinue: brainMeleeTargetInRange,
				tick:        breezeFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        brainWanderTick,
			},
		},
	})
}

const (
	// breezeFiringHeight 对应 Breeze.getFiringYPosition：
	// y + bbHeight(1.77)/2 + 0.3。
	breezeFiringHeight = 1.77/2 + 0.3
	// breezeLongJumpInhaleTicks 对应 LongJump.INHALING_DURATION_TICKS = 10。
	breezeLongJumpInhaleTicks = 10
	breezeLongJumpTicks       = 16
	breezeLongJumpSpeed       = 0.8
	breezeWindChargeSpread    = 0.05
)

const (
	breezePoseStanding    = 0
	breezePoseLongJumping = 6
	breezePoseShooting    = 16
	breezePoseInhaling    = 17
)

func (s *Server) setBreezePose(ctx *aiContext, pose int32) {
	if s == nil || ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	if m.BreezePose == pose {
		return
	}
	m.BreezePose = pose
	ctx.queueEnv(mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, pose)},
	})
}

func breezeFightTick(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || ctx.s == nil {
		return
	}
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		ctx.s.setBreezePose(ctx, breezePoseStanding)
		finishBrainAction(ctx, false, false)
		return
	}
	px, py, pz, pyaw, _ := nearest.playerPosition()
	s, w := ctx.s, ctx.w
	dist := ctx.senses.nearestDistance
	if m.ShootCooldown > 0 {
		m.ShootCooldown--
	}
	if m.LeapCooldown > 0 {
		m.LeapCooldown--
	}
	// 长跳滞空：沿水平方向推进并叠加原版跳跃重力/阻力。
	if m.BreezeJumpTicks > 0 {
		m.BreezeJumpTicks--
		dx, dz := m.WanderX-m.X, m.WanderZ-m.Z
		distance := math.Hypot(dx, dz)
		moved := false
		if distance > 1e-3 && w != nil {
			step := math.Min(breezeLongJumpSpeed, distance)
			nx, nz := m.X+dx/distance*step, m.Z+dz/distance*step
			if s.insideBorder(nx, nz) && s.tryMoveMob(w, m, nx, nz) {
				moved = true
			}
		}
		s.tickMobHop(m)
		m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
		if m.BreezeJumpTicks == 0 {
			m.LeapCooldown = 10
			s.setBreezePose(ctx, breezePoseStanding)
		}
		finishBrainAction(ctx, true, moved)
		return
	}
	// 起跳前吸气蓄力（原版 Pose.INHALING，10 tick）期间不移动/不射击。
	if m.BreezeJumpCharge > 0 {
		m.BreezeJumpCharge--
		if m.BreezeJumpCharge == 0 {
			m.PandaHopGroundY = m.Y
			m.PandaHopVelocity = mobJumpVelocity
			m.BreezeJumpTicks = breezeLongJumpTicks
			s.setBreezePose(ctx, breezePoseLongJumping)
		}
		finishBrainAction(ctx, false, false)
		return
	}
	// 贴身规避：原版 LongJump 拒绝 4 格内目标，但既有回归约定贴身
	// (<3) 立即向上后撤跳避。保留这一可观察行为。
	if dist < breezeShootMinRange && m.LeapCooldown <= 0 {
		m.LeapCooldown = 40
		dx, dz := m.X-px, m.Z-pz
		if distance := math.Hypot(dx, dz); distance > 1e-3 && w != nil {
			targetX := m.X + dx/distance*1.5
			targetZ := m.Z + dz/distance*1.5
			if s.insideBorder(targetX, targetZ) &&
				!w.Collides(mobBox(targetX, m.Y+1.5, targetZ)) {
				m.X, m.Z = targetX, targetZ
			}
		}
		m.Y += 1.5
		m.Yaw = float32(math.Atan2(-(m.X-px), m.Z-pz) * 180 / math.Pi)
		finishBrainAction(ctx, true, true)
		return
	}
	clear := attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	// Shoot 优先级高于 LongJump：目标在 16 格且视线通畅时先射击。
	if clear && dist <= breezeShootRange {
		m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
		if m.ShootCooldown <= 0 {
			m.ShootCooldown = breezeShootCooldown
			s.setBreezePose(ctx, breezePoseShooting)
			ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
				mobID: m.ID, dim: m.Dim, player: nearest,
				x: m.X, y: m.Y + breezeFiringHeight, z: m.Z,
				targetX: px, targetY: py + 1.0, targetZ: pz, damage: ctx.stats.damage,
				typeID: s.breezeWindChargeTypeID, speed: breezeWindChargeSpeed, spread: breezeWindChargeSpread,
				name: "a wind charge", noDrop: true, windCharge: true,
			})
		} else {
			if m.BreezePose == breezePoseShooting {
				s.setBreezePose(ctx, breezePoseStanding)
			}
			// 原版 Slide 行为：在射程内且处于射击冷却期时沿目标切线方向侧移，遇阻反向。
			if dist >= 4 && w != nil {
				if m.BreezeSlideDir == 0 {
					m.BreezeSlideDir = 1
				}
				dx, dz := px-m.X, pz-m.Z
				if slideDist := math.Hypot(dx, dz); slideDist > 1e-3 {
					dir := float64(m.BreezeSlideDir)
					sx := m.X + (-dz/slideDist)*dir*ctx.stats.walkSpeed
					sz := m.Z + (dx/slideDist)*dir*ctx.stats.walkSpeed
					moved := false
					if s.insideBorder(sx, sz) && s.tryMoveMob(w, m, sx, sz) {
						moved = true
					} else {
						m.BreezeSlideDir = -m.BreezeSlideDir
						dir = float64(m.BreezeSlideDir)
						sx = m.X + (-dz/slideDist)*dir*ctx.stats.walkSpeed
						sz = m.Z + (dx/slideDist)*dir*ctx.stats.walkSpeed
						if s.insideBorder(sx, sz) && s.tryMoveMob(w, m, sx, sz) {
							moved = true
						}
					}
					finishBrainAction(ctx, true, moved)
					return
				}
			}
		}
		finishBrainAction(ctx, false, false)
		return
	}
	// LongJump：目标 >4 格（原版 tooCloseForJump 拒绝 4 格内）、地面且
	// 头顶 4 格无阻挡时，选目标背后 4–8 格随机点并开始吸气蓄力。
	if m.LeapCooldown <= 0 && dist > 4 &&
		dist <= ctx.stats.followRange && w != nil &&
		breezeCanLongJump(w, m) {
		viewYaw := float64(m.Yaw) + 180
		if pyaw != 0 {
			viewYaw = float64(pyaw) + 180
		}
		angle := (viewYaw + float64(ctx.nextInt(2001)-1000)/1000*45) * math.Pi / 180
		radius := 4 + float64(ctx.randomFloat())*4
		tx := px - math.Sin(angle)*radius
		tz := pz + math.Cos(angle)*radius
		if s.insideBorder(tx, tz) && !w.Collides(mobBox(tx, m.Y, tz)) {
			m.WanderX, m.WanderZ = tx, tz
			m.BreezeJumpCharge = breezeLongJumpInhaleTicks
			s.setBreezePose(ctx, breezePoseInhaling)
			m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
			finishBrainAction(ctx, false, false)
			return
		}
	}
	if m.BreezePose != breezePoseStanding {
		s.setBreezePose(ctx, breezePoseStanding)
	}
	attempted, moved := false, false
	if dist < 4 {
		attempted = true
		moved = s.moveMobAway(w, m, px, pz, ctx.stats.walkSpeed)
	} else if dist > breezeShootRange || !clear {
		attempted = true
		moved = s.navigateMob(w, m, px, py, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

var breezeHoneyBlockState = sync.OnceValues(func() (uint16, bool) {
	id, ok := registry.BlockStateIDs["minecraft:honey_block"]
	return id, ok
})

// breezeCanLongJump 对应 LongJump.canJumpFromCurrentPosition：脚下方块非
// 蜂蜜块且头顶 1..4 格均为空气或水。
func breezeCanLongJump(w *world.World, m *mob) bool {
	if w == nil || m == nil ||
		!isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false
	}
	if _, ok := world.SectionIndex(int(math.Floor(m.Y))); !ok {
		return false
	}
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if honeyID, ok := breezeHoneyBlockState(); ok && w.BlockAtNoLoad(bx, by-1, bz) == honeyID {
		return false
	}
	for i := 0; i <= 4; i++ {
		state := w.BlockAtNoLoad(bx, by+i, bz)
		if state == world.AirBlock || registry.IsWaterState(state) {
			continue
		}
		return false
	}
	return true
}
