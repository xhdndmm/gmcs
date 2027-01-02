//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// Phase 6.2：Slime / MagmaCube Brain/Activity 迁移。
//
//   - FIGHT（priority 0）：followRange 内有玩家目标时面向目标跳跃、近战；
//   - IDLE（priority 1）：无目标时随机方向跳跃；
//   - 跳跃使用现有 PandaHopVelocity/GroundY 弹道字段（初速 0.42、重力 0.08、
//     阻力 0.98），水平移动通过 moveMobToward 做碰撞；跳跃间隔按体型
//     `10 + nextInt(20*size + 10)`。
//   - 体型初始化：Slime 最大生命 size²、MagmaCube size²×4；两者均同步
//     DATA_SIZE（索引 16，VarInt）。死亡分裂继续由 tickMobs 全局路径处理。
//
// 随机数与伤害副作用遵守既有顺序；近战伤害按体型计算：
// Slime=size，MagmaCube=2+size。

var (
	slimeAssetCacheOnce  sync.Once
	slimeJumpSoundID     int32
	slimeJumpSoundOK     bool
	magmaCubeJumpSoundID int32
	magmaCubeJumpSoundOK bool
	slimeJumpParticleID  int32
	slimeJumpParticleOK  bool
	magmaCubeParticleID  int32
	magmaCubeParticleOK  bool
)

func initSlimeAssetCache() {
	slimeAssetCacheOnce.Do(func() {
		slimeJumpSoundID, slimeJumpSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.slime.jump")
		magmaCubeJumpSoundID, magmaCubeJumpSoundOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.magma_cube.jump")
		slimeJumpParticleID, slimeJumpParticleOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:item_slime")
		magmaCubeParticleID, magmaCubeParticleOK = registry.StaticEntryID("minecraft:particle_type", "minecraft:flame")
	})
}

var sharedSlimeBrainSpec = &brainSpec{
	activities: []brainActivitySpec{
		{
			activity:    brainActivityFight,
			priority:    0,
			canUse:      slimeFightCanUse,
			canContinue: slimeFightCanUse,
			tick:        slimeFightTick,
		},
		{
			activity:    brainActivityIdle,
			priority:    1,
			canUse:      alwaysTrueBrain,
			canContinue: alwaysTrueBrain,
			tick:        slimeIdleTick,
		},
	},
}

func init() {
	registerBrainMob(mobSlime, sharedSlimeBrainSpec)
	registerBrainMob(mobMagmaCube, sharedSlimeBrainSpec)
}

func slimeFightTick(ctx *aiContext) { slimeCoreTick(ctx, true) }
func slimeIdleTick(ctx *aiContext)  { slimeCoreTick(ctx, false) }

func slimeFightCanUse(ctx *aiContext) bool {
	return ctx != nil && ctx.m != nil && ctx.senses.nearest != nil &&
		ctx.senses.nearest.gameModeID() != uint8(config.GameModeSpectator) &&
		isFiniteFloat64(ctx.senses.nearestDistance) && isFiniteFloat64(ctx.stats.followRange) &&
		ctx.senses.nearestDistance <= ctx.stats.followRange
}

func slimeSizeOf(m *mob) int {
	if m == nil || m.Size <= 0 {
		return 1
	}
	if m.Size > 4 {
		return 4
	}
	return m.Size
}

func slimeAttackDamage(m *mob) float32 {
	size := slimeSizeOf(m)
	if m == nil {
		return float32(size)
	}
	if m.Kind == mobMagmaCube {
		return float32(2 + size)
	}
	return float32(size)
}

var r1905SlimeSpeedScale = [5]float64{
	0,
	0.8 + 0.2*1,
	0.8 + 0.2*2,
	0.8 + 0.2*3,
	0.8 + 0.2*4,
}

func slimeCoreTick(ctx *aiContext, hasTarget bool) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	if m.PandaHopVelocity != 0 {
		wasAirborne := m.PandaHopVelocity > 0
		moved := ctx.s.tickMobHop(m)
		if wasAirborne && m.PandaHopVelocity == 0 {
			ctx.s.queueSlimeJumpParticles(ctx)
		}
		finishBrainAction(ctx, false, moved)
		return
	}
	nearest := ctx.senses.nearest
	targetActive := hasTarget && nearest != nil
	clear := false
	mx, my, mz := m.X, m.Y, m.Z
	var px, py, pz float64
	if targetActive {
		px, py, pz, _, _ = nearest.playerPosition()
		inAttack := ctx.senses.nearestDistance <= mobAttackRange &&
			math.Abs(py-my) < mobAttackVerticalRange
		clear = inAttack && attackPathClear(ctx.w, mx, my+mobEyeHeight, mz, px, py+mobEyeHeight, pz)
		if clear && !m.WasInRange && m.AttackCooldown < mobAttackWindupTicks {
			m.AttackCooldown = mobAttackWindupTicks
		}
		m.WasInRange = clear
		if clear && m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldownFor(m, mobAttackCooldown)
			ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
				mobID: m.ID, dim: m.Dim, player: nearest, damage: slimeAttackDamage(m),
				name: ctx.stats.name, kind: m.Kind, x: mx, y: my, z: mz, source: m,
			})
		}
	} else {
		m.WasInRange = false
	}

	attempted, moved := false, false
	m.SlimeJumpTicks--
	if m.SlimeJumpTicks <= 0 {
		size := slimeSizeOf(m)
		m.SlimeJumpTicks = 10 + ctx.nextInt(20*size+10)
		angle := float64(ctx.random()%6283185) / 1000000
		if targetActive {
			angle = math.Atan2(px-mx, pz-mz) // 注意 game yaw 轴：dx=sin, dz=cos
		}
		dirX, dirZ := math.Sincos(angle)
		speed := ctx.stats.walkSpeed * r1905SlimeSpeedScale[size]
		moved = ctx.s.moveMobToward(ctx.w, m, mx+dirX*2, mz+dirZ*2, speed)
		// 即使水平被挡住也起跳（原版跳跃动画仍发生）。
		m.PandaHopGroundY = m.Y
		m.PandaHopVelocity = mobJumpVelocity
		if ctx.s.tickMobHop(m) {
			moved = true
		}
		initSlimeAssetCache()
		soundID, ok := magmaCubeJumpSoundID, magmaCubeJumpSoundOK
		if m.Kind == mobSlime {
			soundID, ok = slimeJumpSoundID, slimeJumpSoundOK
		}
		if ok {
			ctx.queueEnv(mobEnvironment{
				dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
				packets: [][]byte{protocol.EncodeEntitySoundEffect(
					soundID, protocol.SoundCategoryHostile, m.ID, 1, 1, 0)},
			})
		}
		attempted = true
	}
	finishBrainAction(ctx, attempted, moved)
}

func (s *Server) queueSlimeJumpParticles(ctx *aiContext) {
	if s == nil || ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	initSlimeAssetCache()
	particleID, ok := slimeJumpParticleID, slimeJumpParticleOK
	count := int32(8)
	if m.Kind == mobMagmaCube {
		particleID, ok = magmaCubeParticleID, magmaCubeParticleOK
		count = int32(4)
	}
	if !ok {
		return
	}
	ctx.queueEnv(mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{protocol.EncodeLevelParticles(
			m.X, m.Y+0.2, m.Z, 0.25, 0.1, 0.25, 0.0, count, particleID, false)},
	})
}
