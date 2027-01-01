//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
)

// Phase 4.2.2：Shulker Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：16 格内有视线畅通的可攻击玩家时开壳（DATA_PEEK
//     0→100）、瞄准并在冷却后发射潜影贝弹射物；失去支撑时尝试传送。
//   - IDLE（priority 1）：无目标时闭壳（100→0），仍会因失去支撑尝试传送。
//
// 潜影贝的传送冷却/受击传送共用现有 ShulkerTeleportCooldown；开壳进度保存在
// mob.ShulkerPeek，不分配 per-mob map。

func init() {
	registerBrainMob(mobShulker, &brainSpec{
		sensors: senseShulker,
		activities: []brainActivitySpec{
			{
				activity:    brainActivityFight,
				priority:    0,
				canUse:      shulkerFightCanUse,
				canContinue: shulkerFightCanUse,
				tick:        shulkerFightTick,
			},
			{
				activity:    brainActivityIdle,
				priority:    1,
				canUse:      alwaysTrueBrain,
				canContinue: alwaysTrueBrain,
				tick:        shulkerIdleTick,
			},
		},
	})
}

// senseShulker 扫描 16 格内最近、可在 16 格内被潜影贝视线命中的可攻击玩家。
func senseShulker(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	mx, eyeY, mz := m.X, m.Y+mobEyeHeight, m.Z
	dim := m.Dim
	best := math.MaxFloat64
	var target *session
	for i := range ctx.targets {
		t := &ctx.targets[i]
		if t.player == nil || !t.attackable || t.player.isDead() ||
			t.player.dimensionID() != dim {
			continue
		}
		dx, dz := t.x-mx, t.z-mz
		distSq := dx*dx + dz*dz
		if distSq > 16*16 || distSq >= best {
			continue
		}
		if !attackPathClear(ctx.w, mx, eyeY, mz,
			t.x, t.y+mobEyeHeight, t.z) {
			continue
		}
		best = distSq
		target = t.player
	}
	if target != nil {
		ctx.senses.nearest = target
		ctx.senses.nearestDistance = math.Sqrt(best)
		ctx.senses.nearestDistanceSq = best
	} else {
		ctx.senses.nearest = nil
		ctx.senses.nearestDistance = math.MaxFloat64
		ctx.senses.nearestDistanceSq = math.MaxFloat64
	}
}

func shulkerFightCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil
}

func shulkerSetPeek(ctx *aiContext, peek byte) {
	m := ctx.m
	if peek > 100 {
		peek = 100
	}
	if m.ShulkerPeek == peek {
		return
	}
	m.ShulkerPeek = peek
	ctx.queueEnv(mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataShulkerPeekIndex, peek)},
	})
}

func shulkerFightTick(ctx *aiContext) {
	m := ctx.m
	if m.ShulkerPeek < 100 {
		shulkerSetPeek(ctx, m.ShulkerPeek+1)
	}
	teleported := ctx.s.tickShulkerTeleport(ctx.w, m)
	if teleported {
		ctx.queueMove()
	}
	nearest := ctx.senses.nearest
	if nearest != nil {
		px, py, pz, _, _ := nearest.playerPosition()
		clear := !teleported && ctx.senses.nearestDistance <= 16
		if !clear {
			clear = attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
		}
		if clear {
			m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
			if m.ShootCooldown > 0 {
				m.ShootCooldown--
			}
			if m.ShootCooldown <= 0 {
				m.ShootCooldown = skeletonShootCooldown
				ctx.q.shulkerShots = append(ctx.q.shulkerShots, pendingShulkerShot{
					dim: m.Dim, x: m.X, y: m.Y + mobEyeHeight, z: m.Z,
					target: nearest,
				})
			}
		}
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
}

func shulkerIdleTick(ctx *aiContext) {
	m := ctx.m
	if m.ShulkerPeek > 0 {
		shulkerSetPeek(ctx, m.ShulkerPeek-1)
	}
	if ctx.s.tickShulkerTeleport(ctx.w, m) {
		ctx.queueMove()
	}
	if m.HurtCooldown > 0 {
		m.HurtCooldown--
	}
}
