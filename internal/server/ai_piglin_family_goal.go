//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

const (
	piglinCrossbowRange    = 8.0
	piglinCrossbowRetreat  = 4.0
	piglinCrossbowCooldown = 40
	piglinCrossbowSpeed    = 1.6
	piglinCrossbowDamage   = 4.0
)

var piglinCrossbowItemID = sync.OnceValue(func() int32 {
	id, _ := registry.ItemID("minecraft:crossbow")
	return id
})

// Phase 4.2.1：Piglin 家族 Goal/Selector 迁移。
//
//   - Piglin / PiglinBrute / Hoglin / Zoglin / ZombifiedPiglin 注册
//     neutralTargetGoal + 行为 Goal；
//   - Piglin：先执行既有 tickPiglinHunt（成年猪灵狩猎疣猪兽，副作用经
//     ctx.q.envs 解锁后结算），再按 neutralMeleeStep 近战/寻路或
//     passiveDefaultStep 游荡；中性/金甲过滤由 resolveNeutralTargets 与
//     senseMob 处理；群体愤怒/以物易物/僵尸化 pre-AI 保留；
//   - Hoglin：主世界 15 秒转化与排斥方块回避 pre-AI 保留；
//   - Zoglin：活体猎物 pre-AI 保留（命中时 continue），其余近战/游荡；
//   - ZombifiedPiglin：中立+群体仇恨；PiglinBrute：敌对近战。

var piglinCoreGoal = &goalPiglinCore{}

type goalPiglinCore struct{}

func (*goalPiglinCore) Priority() int               { return 0 }
func (*goalPiglinCore) Flags() goalFlags            { return goalMove | goalLook | goalJump }
func (*goalPiglinCore) CanUse(*aiContext) bool      { return true }
func (*goalPiglinCore) CanContinue(*aiContext) bool { return true }
func (*goalPiglinCore) Stop(*aiContext)             {}
func (g *goalPiglinCore) Start(ctx *aiContext)      { g.step(ctx) }
func (g *goalPiglinCore) Tick(ctx *aiContext)       { g.step(ctx) }

func (g *goalPiglinCore) step(ctx *aiContext) {
	if !passiveStepGuard(ctx) || ctx.s == nil {
		return
	}
	ensureNeutralTargets(ctx)
	neutralSetTargetName(ctx)
	m := ctx.m
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return
	}
	// 1. 端详金锭期间（未发怒）暂停追击与游荡，专注以物易物。
	if m.Kind == mobPiglin && !m.Baby && m.PiglinBarterTicks > 0 && !m.Angry {
		passiveResetDoor(ctx)
		passiveTail(ctx, false, false)
		return
	}
	// 2. 原版 AVOID：未发怒时避开 8 格内的灵魂火/灵魂火把/灵魂灯笼/灵魂营火。
	if m.Kind == mobPiglin && !m.Angry {
		if rx, rz, ok := ctx.s.nearestPiglinRepellent(ctx.w, m); ok {
			passiveResetDoor(ctx)
			moved := ctx.s.moveMobAway(ctx.w, m, rx, rz, ctx.stats.walkSpeed)
			passiveTail(ctx, true, moved)
			return
		}
	}
	if m.Kind == mobPiglin && m.Baby {
		if handled, moved := ctx.s.tickPiglinBabyRide(ctx.w, m); handled {
			if moved {
				ctx.moved = true
				ctx.queueMove()
			}
			if m.HurtCooldown > 0 {
				m.HurtCooldown--
			}
			return
		}
	}
	if handled, moved := ctx.s.tickPiglinHunt(ctx.w, m, ctx.stats, ctx.targets, &ctx.q.envs); handled {
		if moved {
			ctx.moved = true
			ctx.queueMove()
		}
		if m.HurtCooldown > 0 {
			m.HurtCooldown--
		}
		return
	}
	attemptedMove, moved := false, false
	if ctx.playerTarget != nil && !ctx.playerTarget.isDead() &&
		isFiniteFloat64(ctx.playerTargetDistance) && ctx.playerTargetDistance <= ctx.stats.followRange {
		px, py, pz, _, _ := ctx.playerTarget.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			passiveResetDoor(ctx)
			attemptedMove, moved = passiveDefaultStep(ctx)
			passiveTail(ctx, attemptedMove, moved)
			return
		}
		// 3. 持长矛猪灵/僵尸猪灵按长矛冲锋 AI 靠近并按长矛攻击距离与冷却攻击。
		mainHand := m.Equipment[protocol.EquipmentMainHand]
		if (m.Kind == mobPiglin || m.Kind == mobZombifiedPiglin) && !m.Baby &&
			isSpearStack(mainHand) {
			spearGoalTickForTarget(ctx, ctx.playerTarget)
			return
		}
		// 4. 持弩猪灵远程射击与近身撤退（不退化为纯近战）。
		if m.Kind == mobPiglin && !m.Baby && !mainHand.IsEmpty() && mainHand.ItemID == piglinCrossbowItemID() &&
			ctx.playerTargetDistance <= piglinCrossbowRange &&
			attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz) {
			if yaw := float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi); isFiniteFloat32(yaw) {
				m.Yaw = yaw
			}
			if m.ShootCooldown > 0 {
				m.ShootCooldown--
			}
			if m.ShootCooldown <= 0 {
				m.ShootCooldown = piglinCrossbowCooldown
				ctx.q.arrows = append(ctx.q.arrows, pendingArrow{
					mobID: m.ID, dim: m.Dim, player: ctx.playerTarget,
					x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
					targetX: px, targetY: py + 1.0, targetZ: pz,
					damage: piglinCrossbowDamage,
					typeID: ctx.s.arrowTypeID, speed: piglinCrossbowSpeed, spread: 0.05,
					name: "Piglin", noDrop: true,
				})
			}
			if ctx.playerTargetDistance < piglinCrossbowRetreat {
				attemptedMove = true
				moved = ctx.s.moveMobAway(ctx.w, m, px, pz, ctx.stats.walkSpeed)
			}
		} else {
			attemptedMove, moved = neutralMeleeStep(ctx, px, py, pz, ctx.playerTargetDistance, attemptedMove, moved, false)
		}
	} else {
		passiveResetDoor(ctx)
		attemptedMove, moved = passiveDefaultStep(ctx)
	}
	passiveTail(ctx, attemptedMove, moved)
}

func init() {
	for _, kind := range []mobKind{mobPiglinBrute, mobHoglin, mobZoglin} {
		registerGoalMob(kind, []aiGoal{neutralMeleeCore}, []aiGoal{neutralTargetGoal})
	}
	registerGoalMob(mobZombifiedPiglin, []aiGoal{piglinCoreGoal}, []aiGoal{neutralTargetGoal})
	registerGoalMob(mobPiglin, []aiGoal{piglinCoreGoal}, []aiGoal{neutralTargetGoal})
}
