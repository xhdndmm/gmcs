//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"sort"
)

// Phase 4：Brain / Activity 调度骨架。
//
// Brain 由若干按 priority 排序的 Activity 组成（priority 越小优先级越高）。
// 每只生物在 mob.AI.brainActivity 记录当前 Activity；每次 tick 先持久化
// 当前 Activity 的 canContinue 结果，再尝试更高优先级的 Activity 抢占，
// 最后 tick 当前/新选中的 Activity。Activity 的 per-mob 状态（目标、计时、
// 冷却）放在 mob 现有字段上，不分配 per-mob map/闭包；副作用统一通过
// aiContext 的 pending 队列在 entityMu 解锁后结算。

type brainActivity uint8

const (
	brainActivityNone brainActivity = iota
	brainActivityCore
	brainActivityIdle
	brainActivityWork
	brainActivityPlay
	brainActivityRest
	brainActivityPanic
	brainActivityFight
	brainActivityHunt
	brainActivityPlayDead
)

var r1804BrainActivityNames = [brainActivityPlayDead + 1]string{
	brainActivityNone:     "none",
	brainActivityCore:     "core",
	brainActivityIdle:     "idle",
	brainActivityWork:     "work",
	brainActivityPlay:     "play",
	brainActivityRest:     "rest",
	brainActivityPanic:    "panic",
	brainActivityFight:    "fight",
	brainActivityHunt:     "hunt",
	brainActivityPlayDead: "play_dead",
}

func (a brainActivity) String() string {
	if int(a) < len(r1804BrainActivityNames) {
		return r1804BrainActivityNames[a]
	}
	return "none"
}

// brainActivitySpec 是一个可调度 Activity。activity 在同一 brainSpec 内必须
// 唯一；priority 越小优先级越高。start 在进入 Activity 时调用一次，tick
// 在进入当帧与后续每帧调用，stop 在离开/被抢占时调用。
type brainActivitySpec struct {
	activity    brainActivity
	priority    int
	canUse      func(*aiContext) bool
	canContinue func(*aiContext) bool
	start       func(*aiContext)
	tick        func(*aiContext)
	stop        func(*aiContext)
}

// aiBrainMemory 是 Brain trace 使用的通用每生物 memory 快照。它只由测试/诊断
// 读取，不参与 tick 决策；各家族在 brainSpec.memory 中把自身状态映射到固定
// 槽位，避免 hashMobTrace 为每个新家族追加专用字段。
type aiBrainMemory struct {
	state    uint32
	timer    int32
	targetID int32
	cooldown int32
}

// brainSpec 描述一个 Brain/Activity 生物。sensors 为空时使用通用 senseMob
// （玩家/保留/攻击者/主人快照）；自定义传感器只允许读取并写 aiContext/家族
// memory 字段，不能直接广播或写世界。
type brainSpec struct {
	sensors     func(*aiContext)
	memory      func(*mob) aiBrainMemory
	activities  []brainActivitySpec
	activityIdx [brainActivityPlayDead + 1]int8
	sorted      bool
}

// registerBrainMob 把 kind 注册为 Brain/Activity 驱动生物；同一 kind 只能
// 注册一次，legacy 路径不再进入。
func registerBrainMob(kind mobKind, spec *brainSpec) {
	if int(kind) < 0 || int(kind) >= len(mobAISpecs) {
		panic(fmt.Sprintf("brain: mobKind %d out of range", kind))
	}
	if mobAISpecs[kind].tick != nil {
		panic(fmt.Sprintf("brain: mobKind %d already registered", kind))
	}
	if err := validateBrainSpec(spec); err != nil {
		panic(fmt.Sprintf("brain: mobKind %d: %v", kind, err))
	}
	copied := &brainSpec{
		sensors:    spec.sensors,
		memory:     spec.memory,
		activities: append([]brainActivitySpec(nil), spec.activities...),
		sorted:     true,
	}
	sort.SliceStable(copied.activities, func(i, j int) bool {
		return copied.activities[i].priority < copied.activities[j].priority
	})
	for i := range copied.activityIdx {
		copied.activityIdx[i] = -1
	}
	for i := range copied.activities {
		if int(copied.activities[i].activity) < len(copied.activityIdx) {
			copied.activityIdx[copied.activities[i].activity] = int8(i)
		}
	}
	mobAISpecs[kind] = mobAISpec{
		tick:  tickBrainMob,
		brain: copied,
	}
}

func validateBrainSpec(spec *brainSpec) error {
	if spec == nil {
		return fmt.Errorf("nil brain spec")
	}
	if len(spec.activities) == 0 {
		return fmt.Errorf("brain has no activities")
	}
	if len(spec.activities) > 32 {
		return fmt.Errorf("%d activities exceeds 32", len(spec.activities))
	}
	var seen uint64
	for _, act := range spec.activities {
		if act.activity == brainActivityNone {
			return fmt.Errorf("activity NONE is reserved")
		}
		bit := uint64(1) << act.activity
		if seen&bit != 0 {
			return fmt.Errorf("duplicate activity %s", act.activity)
		}
		seen |= bit
		if act.priority < 0 {
			return fmt.Errorf("activity %s priority %d < 0", act.activity, act.priority)
		}
		if act.tick == nil {
			return fmt.Errorf("activity %s has nil tick", act.activity)
		}
	}
	return nil
}

// tickBrainMob 是 Brain 生物的统一入口：先感知（通用或自定义 sensors），
// 再按 Activity 优先级调度。
func tickBrainMob(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.NoAI {
		return
	}
	if int(ctx.m.Kind) < 0 || int(ctx.m.Kind) >= len(mobAISpecs) {
		return
	}
	spec := mobAISpecs[ctx.m.Kind].brain
	if spec == nil {
		return
	}
	ctx.s.senseBrainSensors(ctx)
	if spec.sensors != nil {
		// 自定义传感器自行定义感知集合；清除 tickMobs 预填的通用感知，
		// 避免潜影贝/河豚等复用过期的 nearest/nearestPlayer。
		ctx.senses = aiSenses{}
		ctx.sensesReady = false
		spec.sensors(ctx)
	} else {
		ctx.s.senseMob(ctx)
	}
	tickBrainActivity(ctx, spec)
}

// tickBrainActivity 调度一个 Brain Activity 集合。它不依赖全局注册表，
// 便于单测直接注入 fake activities 验证优先级/抢占/记忆过期。
func tickBrainActivity(ctx *aiContext, spec *brainSpec) {
	if ctx == nil || ctx.m == nil || spec == nil || len(spec.activities) == 0 {
		return
	}
	m := ctx.m
	current := -1
	if m.AI.brainActivity != brainActivityNone {
		if spec.sorted && int(m.AI.brainActivity) < len(spec.activityIdx) {
			current = int(spec.activityIdx[m.AI.brainActivity])
		} else {
			for i := range spec.activities {
				if spec.activities[i].activity == m.AI.brainActivity {
					current = i
					break
				}
			}
		}
		if current < 0 {
			// 已不在当前 spec 的旧 Activity：清理状态，避免残留。
			m.AI.brainActivity = brainActivityNone
		}
	}
	if current >= 0 {
		cur := &spec.activities[current]
		if cur.canContinue != nil && !cur.canContinue(ctx) {
			if cur.stop != nil {
				cur.stop(ctx)
			}
			m.AI.brainActivity = brainActivityNone
			current = -1
		}
	}
	// 选择最高优先级的可运行 Activity。当前 Activity 未被更高优先级抢占时
	// 继续运行；同优先级 Activity 不会互相抢占，避免每 tick 抖动。
	// 注册的 spec 已按 priority 排序，可直接提前终止扫描；单测注入乱序 spec 时仍完整扫描。
	chosen := current
	bestPriority := int(^uint(0) >> 1)
	if current >= 0 {
		bestPriority = spec.activities[current].priority
	}
	for i := range spec.activities {
		if i == current {
			continue
		}
		cand := &spec.activities[i]
		if cand.priority >= bestPriority {
			if spec.sorted {
				break
			}
			continue
		}
		if cand.canUse != nil && !cand.canUse(ctx) {
			continue
		}
		chosen = i
		bestPriority = cand.priority
		if spec.sorted {
			// 升序排列下首个可运行且优先级严格更高者即为最优。
			break
		}
	}
	if chosen < 0 {
		if current >= 0 {
			chosen = current
		} else {
			return
		}
	}
	act := &spec.activities[chosen]
	if chosen != current {
		if current >= 0 {
			old := &spec.activities[current]
			if old.stop != nil {
				old.stop(ctx)
			}
		}
		m.AI.brainActivity = act.activity
		if act.start != nil {
			act.start(ctx)
		}
	}
	if act.tick != nil {
		ctx.doActivity(act.tick)
	}
}

// validateBrainSpecs 在注册表校验时检查所有已注册 Brain。
func validateBrainSpecs() {
	for kind := range mobAISpecs {
		spec := &mobAISpecs[kind]
		if spec.brain == nil {
			continue
		}
		if err := validateBrainSpec(spec.brain); err != nil {
			panic(fmt.Sprintf("brain: mobKind %d: %v", kind, err))
		}
	}
}
