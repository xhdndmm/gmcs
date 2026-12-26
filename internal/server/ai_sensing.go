//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"unsafe"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// aiSenses 是一次 mob tick 的玩家感知结果。字段与 tickMobs 原有局部变量
// 一一对应，迁移期直接复用，避免行为漂移。
type aiSenses struct {
	nearest           *session
	nearestDistance   float64
	nearestDistanceSq float64
	nearestIdx        int

	nearestPlayer           *session
	nearestPlayerDistanceSq float64

	ownerPlayer *session

	ownerAttacker           *session
	ownerAttackerDistance   float64
	ownerAttackerDistanceSq float64

	ownerTarget           *session
	ownerTargetDistance   float64
	ownerTargetDistanceSq float64

	attackerPlayer     *session
	attackerDistance   float64
	attackerDistanceSq float64
	attackerIdx        int

	retained           *session
	retainedDistance   float64
	retainedDistanceSq float64
	retainedIdx        int

	playerDistance   float64
	playerDistanceSq float64
}

// senseMob 从 tickMobs 原样抽取的玩家感知：
//   - nearestPlayer/playerDistance 含旁观者，用于反弃用；
//   - nearest 是最近的、有视线的可攻击玩家；
//   - retained/attacker/owner 目标供后续优先级覆盖；
//   - ownerAttacker/ownerTarget 只对驯服狼生效。
//
// mobTargetsFingerprint 对一次目标快照做低成本校验，确保复用 aiContext
// 时目标坐标/可攻击性/隐身变化能失效感知缓存。
func mobTargetsFingerprint(targets []mobTargetPlayer) uint64 {
	const offset64 = 1469598103934665603
	const prime64 = 1099511628211
	h := uint64(offset64) ^ uint64(len(targets))
	mix := func(v uint64) {
		h ^= v
		h *= prime64
	}
	for i := range targets {
		t := &targets[i]
		mix(uint64(t.dim))
		mix(math.Float64bits(t.x))
		mix(math.Float64bits(t.y))
		mix(math.Float64bits(t.z))
		mix(uint64(uintptr(unsafe.Pointer(t.player))))
		var flags uint64
		if t.attackable {
			flags |= 1
		}
		if t.invisible {
			flags |= 2
		}
		mix(flags)
	}
	return h
}

// senseMob 从 tickMobs 原样抽取的玩家感知：
//   - nearestPlayer/playerDistance 含旁观者，用于反弃用；
//   - nearest 是最近的、有视线的可攻击玩家；
//   - retained/attacker/owner 目标供后续优先级覆盖；
//   - ownerAttacker/ownerTarget 只对驯服狼生效。
func (s *Server) senseMob(ctx *aiContext) {
	if ctx == nil || ctx.m == nil {
		return
	}
	m := ctx.m
	fingerprint := mobTargetsFingerprint(ctx.targets)
	if ctx.sensesReady && ctx.sensesTargetFingerprint == fingerprint &&
		m.X == ctx.sensesX && m.Y == ctx.sensesY && m.Z == ctx.sensesZ {
		return
	}
	w := ctx.w
	if w == nil {
		w = s.worldFor(m.Dim)
	}
	ctx.senses = computeMobSenses(s, w, m, ctx.stats, ctx.targets)
	ctx.sensesReady = true
	ctx.sensesX, ctx.sensesY, ctx.sensesZ = m.X, m.Y, m.Z
	ctx.sensesTargetFingerprint = fingerprint
}

// aiBrainSensors 是一次 Brain tick 的结构化环境/状态快照（Phase 4.1）。
// 所有字段均为值类型，复用 aiContext 内存，不分配 map/闭包：
//   - 玩家：由 senseMob 写入 ctx.senses；
//   - 物品/方块：主手物品、脚下方块；
//   - 伤害：当前生命与仇恨窗口；
//   - 时间/天气：worldAge、夜晚、降雨、雷雨。
type aiBrainSensors struct {
	worldTime  int64
	night      bool
	raining    bool
	thundering bool
	inWater    bool
	blockBelow uint16
	mainHandID int32
	health     float32
	hurtTicks  int
}

func (s *Server) senseBrainSensors(ctx *aiContext) {
	if ctx == nil || ctx.m == nil || s == nil {
		return
	}
	m := ctx.m
	snap := aiBrainSensors{
		worldTime:  s.worldAge.Load(),
		night:      s.isNight(),
		raining:    s.weather.raining,
		thundering: s.weather.thundering,
		mainHandID: m.Equipment[protocol.EquipmentMainHand].ItemID,
		health:     m.Health,
		hurtTicks:  m.HurtByTicks,
	}
	if ctx.w != nil {
		x, y, z := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
		if _, ok := world.SectionIndex(y - 1); ok {
			snap.blockBelow = ctx.w.BlockAtNoLoad(x, y-1, z)
		}
		snap.inWater = mobBoxHasWater(ctx.w, mobBox(m.X, m.Y, m.Z))
	}
	ctx.sensors = snap
}
