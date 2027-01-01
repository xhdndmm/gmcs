//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// Phase 4.2.1 / D4 原版对拍：Ravager Brain/Activity。
//
// 原版 Ravager（1.21.11 反编译 dad）：
//   - MeleeAttackGoal 普通近战造成 12 点伤害并设置 attackTick=10（动画期间
//     不移动/不攻击）；
//   - 玩家用盾牌格挡近战时触发 blockedByItem：50% 概率进入 stunnedTick=40
//     的眩晕（期间不攻击/不移动），否则对目标施加强击退 push(dx/d²*4,0.2,
//     dz/d²*4)；
//   - stunnedTick 归零时播放咆哮预备音效并设置 roarTick=20；roarTick 递减到
//     10 时执行 roar：对碰撞盒 inflate(4.0) 内所有非灾厄村民活体造成 6 点
//     伤害，对非玩家生物额外施加强击退，并排除其他 Ravager（谓词见
//     ravagerRoarAffectsMob）。
//
// FIGHT/IDLE 均先推进上述状态；状态期间冻结移动与攻击。

const (
	ravagerAttackDurationTicks = 10
	ravagerStunDurationTicks   = 40
	ravagerRoarDurationTicks   = 20
	ravagerRoarTriggerTick     = 10
)

func init() {
	registerBrainMob(mobRavager, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      brainMeleeTargetInRange,
				canContinue: brainMeleeTargetInRange,
				tick:        ravagerFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        ravagerIdleTick,
			},
		},
	})
}

// ravagerStateTick 推进 attackTick / stunnedTick / roarTick 状态机。
// 返回 true 表示本 tick 生物处于攻击/眩晕/咆哮状态，调用方应跳过移动与
// 近战逻辑。调用方必须持有 entityMu（Brain tick 内）。
func ravagerStateTick(ctx *aiContext) bool {
	m := ctx.m
	attackActive := m.ravagerState().AttackTick > 0
	if attackActive {
		m.ravagerState().AttackTick--
	}
	if m.ravagerState().RoarTick > 0 {
		m.ravagerState().RoarTick--
		if m.ravagerState().RoarTick == ravagerRoarTriggerTick {
			ravagerRoar(ctx)
		}
		finishBrainAction(ctx, false, false)
		return true
	}
	if m.ravagerState().StunTick > 0 {
		m.ravagerState().StunTick--
		if m.ravagerState().StunTick == 0 {
			m.ravagerState().RoarTick = ravagerRoarDurationTicks
			if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.ravager.stunned"); ok {
				ctx.q.envs = append(ctx.q.envs, mobEnvironment{
					dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
					packets: [][]byte{protocol.EncodeEntitySoundEffect(id, protocol.SoundCategoryHostile, m.ID, 1, 1, 0)},
				})
			}
		}
		finishBrainAction(ctx, false, false)
		return true
	}
	if attackActive {
		finishBrainAction(ctx, false, false)
		return true
	}
	return false
}

// ravagerRoar 执行咆哮范围结算：当前实现遍历全部在线玩家与生物，使用
// 原版碰撞盒 inflate(4.0) 的轴对齐近似（每轴额外留 0.5 格半宽）。
func ravagerRoar(ctx *aiContext) {
	m := ctx.m
	for _, target := range ctx.players {
		if target == nil || !target.canBeAttacked() || target.dimensionID() != m.Dim {
			continue
		}
		tx, ty, tz, _, _ := target.playerPosition()
		if math.Abs(tx-m.X) > ravagerRoarRange+1.0 ||
			math.Abs(tz-m.Z) > ravagerRoarRange+1.0 ||
			math.Abs(ty-m.Y) > ravagerRoarRange {
			continue
		}
		ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
			mobID: m.ID, dim: m.Dim, player: target, damage: ravagerRoarDamage,
			name: "Ravager", kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m, roar: true,
		})
	}
	for _, other := range ctx.s.mobs {
		if other == m || !ravagerRoarAffectsMob(other) || other.Dim != m.Dim {
			continue
		}
		if math.Abs(other.X-m.X) > ravagerRoarRange+1.0 ||
			math.Abs(other.Z-m.Z) > ravagerRoarRange+1.0 ||
			math.Abs(other.Y-m.Y) > ravagerRoarRange {
			continue
		}
		var env mobEnvironment
		if ctx.s.damageMobFrom(m, other, ravagerRoarDamage, ctx.s.mobAttackDamageTypeID, &env) {
			ctx.queueEnv(env)
		}
	}
	// 咆哮音效 / 粒子（原版 entity event 69，由客户端播放），服务端只同步
	// 音效事件即可观察。
	if id, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.ravager.roar"); ok {
		ctx.q.envs = append(ctx.q.envs, mobEnvironment{
			dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
			packets: [][]byte{protocol.EncodeEntitySoundEffect(id, protocol.SoundCategoryHostile, m.ID, 1, 1, 0)},
		})
	}
}

func ravagerFightTick(ctx *aiContext) {
	if ravagerStateTick(ctx) {
		return
	}
	ravagerBreakLeaves(ctx)
	if ravagerChargeTick(ctx) {
		return
	}
	brainMeleeFightTick(ctx)
}

func ravagerIdleTick(ctx *aiContext) {
	if ravagerStateTick(ctx) {
		return
	}
	ravagerBreakLeaves(ctx)
	brainWanderTick(ctx)
}

// ravagerBreakLeaves 对应原版 Ravager.aiStep：mobGriefing 开启时，破坏
// 劫掠兽碰撞盒水平外扩 0.2 格范围内的 #minecraft:leaves 方块并广播破坏事件。
func ravagerBreakLeaves(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.w == nil || ctx.m == nil || ctx.m.Dead || !ctx.s.rules.mobGriefing.Load() {
		return
	}
	m := ctx.m
	if !finiteFloat(m.X) || !finiteFloat(m.Y) || !finiteFloat(m.Z) {
		return
	}
	// 原版 Ravager 碰撞盒 1.95×2.2，水平 inflate(0.2) 后半宽 1.175。
	minX := int(math.Floor(m.X - 1.175))
	maxX := int(math.Floor(m.X + 1.175))
	minY := int(math.Floor(m.Y))
	maxY := int(math.Floor(m.Y + 2.2))
	minZ := int(math.Floor(m.Z - 1.175))
	maxZ := int(math.Floor(m.Z + 1.175))
	if maxX < minX || maxZ < minZ || maxX-minX > 4 || maxZ-minZ > 4 {
		return
	}
	var packets [][]byte
	for x := minX; x <= maxX; x++ {
		for y := minY; y <= maxY; y++ {
			if y < world.WorldMinY || y >= world.WorldMinY+world.WorldHeight {
				continue
			}
			for z := minZ; z <= maxZ; z++ {
				state := ctx.w.BlockAtNoLoad(x, y, z)
				if state == world.AirBlock || !registry.BlockTagContains("minecraft:leaves", state) {
					continue
				}
				ctx.q.witherBreaks = append(ctx.q.witherBreaks, pendingWitherBreak{
					dim: m.Dim, x: x, y: y, z: z,
				})
				packets = append(packets, protocol.EncodeWorldEvent(2001, x, y, z, int32(state), false))
			}
		}
	}
	if len(packets) > 0 {
		ctx.q.envs = append(ctx.q.envs, mobEnvironment{
			dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
			packets: packets,
		})
	}
}

const (
	ravagerChargeTicks    = 20
	ravagerChargeCooldown = 80
	ravagerChargeMinRange = 4.0
	ravagerChargeMaxRange = 16.0
	ravagerChargeSpeed    = 1.8
)

// ravagerChargeTick 处理劫掠兽冲撞：目标处于 4–16 格、直线视线通畅且
// 冷却结束时沿目标方向短时加速；冲撞期间靠近目标仍按普通近战冷却结算
// 伤害。返回 true 表示本 tick 已接管移动/攻击。
func ravagerChargeTick(ctx *aiContext) bool {
	m := ctx.m
	if m.ravagerState().ChargeCooldown > 0 {
		m.ravagerState().ChargeCooldown--
	}
	nearest := ctx.senses.nearest
	if nearest == nil {
		m.ravagerState().ChargeTicks = 0
		return false
	}
	px, py, pz, _, _ := nearest.playerPosition()
	if m.ravagerState().ChargeTicks > 0 {
		m.ravagerState().ChargeTicks--
		if m.ravagerState().ChargeTicks == 0 {
			m.ravagerState().ChargeCooldown = ravagerChargeCooldown
		}
		distance := ctx.senses.nearestDistance
		if distance <= mobAttackRange && math.Abs(py-m.Y) < mobAttackVerticalRange && m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			ctx.attackPlayer(nearest, ctx.stats.damage)
			finishBrainAction(ctx, true, false)
			return true
		}
		tx, tz := px-m.X, pz-m.Z
		stepLen := math.Hypot(tx, tz)
		if stepLen > 1e-3 && ctx.w != nil {
			speed := ctx.stats.walkSpeed * ravagerChargeSpeed
			step := math.Min(speed, stepLen)
			if ctx.s.tryMoveMob(ctx.w, m, m.X+tx/stepLen*step, m.Z+tz/stepLen*step) {
				m.Yaw = float32(math.Atan2(-tx, tz) * 180 / math.Pi)
			}
		}
		finishBrainAction(ctx, true, true)
		return true
	}
	if m.ravagerState().ChargeCooldown <= 0 && m.AttackCooldown <= 0 &&
		ctx.senses.nearestDistance > ravagerChargeMinRange &&
		ctx.senses.nearestDistance <= ravagerChargeMaxRange &&
		attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz) {
		m.ravagerState().ChargeTicks = ravagerChargeTicks
		m.ravagerState().ChargeDirX = px - m.X
		m.ravagerState().ChargeDirZ = pz - m.Z
		finishBrainAction(ctx, false, false)
		return true
	}
	return false
}

// ravagerBlockedByItem 结算原版 Ravager.blockedByItem：护盾格挡成功时
// 50% 进入 40 tick 眩晕（随后 20 tick 咆哮状态），否则对格挡者施加强击退。
// 调用方不得持有 entityMu（performMobAttack 在锁外结算）。
func (s *Server) ravagerBlockedByItem(m *mob, player *session, x, y, z float64) {
	if s == nil || m == nil || m.Kind != mobRavager || m.Dead {
		return
	}
	var (
		knock    bool
		knockVX  float64
		knockVZ  float64
		playerID int32
	)
	s.entityMu.Lock()
	if m.ravagerState().RoarTick == 0 {
		m.ravagerState().AttackTick = ravagerAttackDurationTicks
		if s.nextRandomFloat24() < 0.5 {
			m.ravagerState().StunTick = ravagerStunDurationTicks
		} else if player != nil && finiteFloat(x) && finiteFloat(z) {
			px, _, pz, _, _ := player.playerPosition()
			if finiteFloat(px) && finiteFloat(pz) {
				dx, dz := px-x, pz-z
				d2 := dx*dx + dz*dz
				if finiteFloat(d2) {
					if d2 < 0.001 {
						d2 = 0.001
					}
					vx, vz := dx/d2*ravagerRoarKnockback, dz/d2*ravagerRoarKnockback
					if finiteFloat(vx) && finiteFloat(vz) {
						knock = true
						knockVX, knockVZ = vx, vz
						playerID = player.entityID
					}
				}
			}
		}
	}
	s.entityMu.Unlock()
	if knock && player != nil {
		player.tryWrite(protocol.EncodeEntityVelocity(playerID, knockVX, ravagerRoarKnockbackRise, knockVZ))
	}
}
