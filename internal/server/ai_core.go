//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

// aiMaxGoals 是单个生物一个 selector 注册的 goal 上限；goalSpec.bit 使用
// uint32 位图，mob.AI.goalRunning/targetRunning 与之对应。
const aiMaxGoals = 32

// goalFlags 对应原版 Goal.Flag：同一 flag 同时只能由一个 goal 占用。
type goalFlags uint8

const (
	goalMove goalFlags = 1 << iota
	goalLook
	goalJump
	goalTarget
)

// aiGoal 是 Goal/Selector 架构的最小接口。Priority 越小优先级越高；flags
// 冲突时低优先级 goal 会被高优先级 goal 抢占。所有回调都在 entityMu 内执行，
// 且只能通过 aiContext 的 helper 排队副作用（见 ai_context.go）。
type aiGoal interface {
	Priority() int
	Flags() goalFlags
	CanUse(*aiContext) bool
	CanContinue(*aiContext) bool
	Start(*aiContext)
	Tick(*aiContext)
	Stop(*aiContext)
}

// goalSpec 是注册表里的静态 goal 条目；bit 是每生物运行状态位。
type goalSpec struct {
	goal aiGoal
	bit  uint32
}

// tickGoalSelector 运行一个 selector。target 为 true 时只考虑带 goalTarget
// flag 的 goal，否则排除目标 goal。
//
// 语义尽量贴近原版 GoalSelector：
//   - 先 tick 已运行 goal；CanContinue 为 false 时 Stop。
//   - 再按注册顺序（已按 priority 稳定排序）尝试启动未运行 goal。
//   - flag 冲突时，只有新 goal 的 priority 严格更高才允许抢占；抢占会 Stop
//     冲突的低优先级 goal。
//   - CanUse 在真正抢占之前检查，避免为一个不能运行的目标停掉当前 goal。
//   - 新启动的 goal 不在本 tick 再 Tick（与原版一致）。
func tickGoalSelector(ctx *aiContext, specs []goalSpec, running *uint32, target bool) {
	if ctx == nil || ctx.m == nil || len(specs) == 0 || ctx.m.NoAI {
		return
	}

	used := goalFlags(0)
	for i := range specs {
		spec := &specs[i]
		if *running&spec.bit == 0 {
			continue
		}
		if !spec.goal.CanContinue(ctx) {
			spec.goal.Stop(ctx)
			*running &^= spec.bit
			continue
		}
		spec.goal.Tick(ctx)
		used |= spec.goal.Flags()
	}

	var conflicts [aiMaxGoals]uint32
	for i := range specs {
		spec := &specs[i]
		if *running&spec.bit != 0 {
			continue
		}
		flags := spec.goal.Flags()
		if target {
			if flags&goalTarget == 0 {
				continue
			}
		} else if flags&goalTarget != 0 {
			continue
		}

		conflictCount := 0
		blocked := false
		if flags&used != 0 {
			for j := range specs {
				other := &specs[j]
				if *running&other.bit == 0 || other.goal.Flags()&flags == 0 {
					continue
				}
				if other.goal.Priority() <= spec.goal.Priority() {
					blocked = true
					break
				}
				if conflictCount < len(conflicts) {
					conflicts[conflictCount] = other.bit
					conflictCount++
				}
			}
			if blocked {
				continue
			}
		}
		if !spec.goal.CanUse(ctx) {
			continue
		}

		for k := 0; k < conflictCount; k++ {
			bit := conflicts[k]
			for j := range specs {
				if specs[j].bit != bit {
					continue
				}
				specs[j].goal.Stop(ctx)
				break
			}
			*running &^= bit
		}
		if conflictCount > 0 {
			used = 0
			for j := range specs {
				if *running&specs[j].bit != 0 {
					used |= specs[j].goal.Flags()
				}
			}
		}

		spec.goal.Start(ctx)
		*running |= spec.bit
		used |= flags
	}
}
