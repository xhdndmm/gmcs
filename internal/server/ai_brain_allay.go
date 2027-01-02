//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// Phase 4.2.2：Allay Brain/Activity 迁移。
//
// Allay 的取物/投递/复制/跳舞状态维护继续在共享 pre-AI 阶段完成
// （见 allay.go / allay_delivery.go），Brain 负责活动调度与飞行：
//   - WORK（priority 0）：有掉落物目标时沿三维空气路径追赶，进入拾取
//     距离后拾取/合并，并保留主手装备同步与移动同步顺序。
//   - PLAY（priority 1）：附近有播放中的唱片机且无拾取目标时，保持原地
//     缓慢盘旋并同步元数据（元数据在 pre-AI 已更新）。
//   - IDLE（priority 2）：无目标时保持原地盘旋（原 flying 分支 Yaw+=2）。
//
// 所有目标/携带/冷却字段仍在 mob 现有字段上，不分配 per-mob map。

func init() {
	registerBrainMob(mobAllay, &brainSpec{
		activities: []brainActivitySpec{
			{
				activity:    brainActivityWork,
				priority:    0,
				canUse:      allayWorkCanUse,
				canContinue: allayWorkCanUse,
				tick:        allayWorkTick,
			},
			{
				activity:    brainActivityPlay,
				priority:    1,
				canUse:      allayPlayCanUse,
				canContinue: allayPlayCanUse,
				tick:        allayHoverTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    2,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        allayHoverTick,
			},
		},
	})
}

func allayWorkCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && !ctx.m.Dead && ctx.m.AllayTargetID != 0
}

func allayPlayCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && !ctx.m.Dead && ctx.m.AllayDancing
}

func allayWorkTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	if !isFiniteFloat32(m.Yaw) {
		m.Yaw = 0
	}
	moved := ctx.s.tickAllayChase(m, &ctx.q.allayPickups, &ctx.q.allayEquipmentPacket)
	if moved {
		ctx.moved = true
	} else {
		m.Yaw += 2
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

func allayHoverTick(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.Dead {
		return
	}
	m := ctx.m
	if !isFiniteFloat32(m.Yaw) {
		m.Yaw = 0
	}
	m.Yaw += 2
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
	if m.AttackCooldown > 0 {
		m.AttackCooldown--
	}
	rotated := false
	if !ctx.fluidMoved {
		rotated = ctx.s.tickMobLook(m, ctx.senses.nearestPlayer, ctx.senses.playerDistance)
	}
	if ctx.fluidMoved {
		ctx.queueMove()
	} else if rotated {
		ctx.queueLookSync()
	}
}
