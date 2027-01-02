//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
)

var r1201ErrNilGoal = errors.New("nil goal")

// mobAIState 是每生物的新 Goal/Selector 运行状态。Phase 1 没有生产生物
// 注册 goal，因此该字段保持 0；迁移后的生物使用位图记录运行中的 goal。
type mobAIState struct {
	goalRunning   uint32
	targetRunning uint32
	// brainActivity 是 Phase 4 Brain/Activity 当前运行 Activity；0 表示未运行。
	brainActivity brainActivity
}

// mobAISpec 是每个 mobKind 的 AI 描述。tick == nil 表示继续走 tickMobs 里
// 的 legacy 分支；tick != nil 表示完全接管该 kind 的 AI（legacy 特殊分支
// 会被跳过）。
type mobAISpec struct {
	tick        func(*aiContext)
	goals       []goalSpec
	targetGoals []goalSpec
	brain       *brainSpec
}

// mobAISpecs 按 mobKind 索引；未注册的 kind 默认 legacy。
var mobAISpecs [mobKindCount]mobAISpec

// registerGoalMob 把 kind 注册为 Goal/Selector 驱动的生物。同一 kind 只能
// 注册一次；goals/targetGoals 会按 priority 稳定排序。
func registerGoalMob(kind mobKind, goals, targetGoals []aiGoal) {
	if int(kind) >= len(mobAISpecs) {
		panic(fmt.Sprintf("ai: mobKind %d out of range", kind))
	}
	if mobAISpecs[kind].tick != nil {
		panic(fmt.Sprintf("ai: mobKind %d already registered", kind))
	}
	spec := mobAISpec{
		goals:       buildGoalSpecs(goals),
		targetGoals: buildGoalSpecs(targetGoals),
	}
	if err := validateGoalSpecs(spec.goals); err != nil {
		panic(fmt.Sprintf("ai: mobKind %d goals: %v", kind, err))
	}
	if err := validateGoalSpecs(spec.targetGoals); err != nil {
		panic(fmt.Sprintf("ai: mobKind %d targetGoals: %v", kind, err))
	}
	spec.tick = tickGoalMob
	mobAISpecs[kind] = spec
}

// buildGoalSpecs 为每生物运行状态分配位并稳定排序（priority 小者在前）。
func buildGoalSpecs(goals []aiGoal) []goalSpec {
	if len(goals) == 0 {
		return nil
	}
	if len(goals) > aiMaxGoals {
		panic(fmt.Sprintf("ai: %d goals exceeds aiMaxGoals=%d", len(goals), aiMaxGoals))
	}
	specs := make([]goalSpec, len(goals))
	for i, goal := range goals {
		var priority int
		var flags goalFlags
		var metaInit bool
		if goal != nil {
			priority = goal.Priority()
			flags = goal.Flags()
			metaInit = true
		}
		specs[i] = goalSpec{
			goal:     goal,
			bit:      1 << uint(i),
			priority: priority,
			flags:    flags,
			metaInit: metaInit,
		}
	}
	slices.SortStableFunc(specs, func(a, b goalSpec) int {
		return cmp.Compare(a.priority, b.priority)
	})
	return specs
}

// tickGoalMob 是 Goal/Selector 生物的统一 tick：先感知，再目标 selector，
// 最后行为 selector（与原版 Mob.tick 的顺序一致）。
func tickGoalMob(ctx *aiContext) {
	if ctx == nil || ctx.s == nil || ctx.m == nil || ctx.m.NoAI {
		return
	}
	if int(ctx.m.Kind) < 0 || int(ctx.m.Kind) >= len(mobAISpecs) {
		return
	}
	m := ctx.m
	spec := &mobAISpecs[m.Kind]
	ctx.s.senseMob(ctx)
	if len(spec.targetGoals) > 0 {
		tickGoalSelector(ctx, spec.targetGoals, &m.AI.targetRunning, true)
	}
	if len(spec.goals) > 0 {
		tickGoalSelector(ctx, spec.goals, &m.AI.goalRunning, false)
	}
}

// validateMobAISpecs 在 init 时校验注册表，避免位重复/越界。
func validateMobAISpecs() {
	validateBrainSpecs()
	for kind := range mobAISpecs {
		spec := &mobAISpecs[kind]
		if spec.tick == nil {
			continue
		}
		if err := validateGoalSpecs(spec.goals); err != nil {
			panic(fmt.Sprintf("ai: mobKind %d goals: %v", kind, err))
		}
		if err := validateGoalSpecs(spec.targetGoals); err != nil {
			panic(fmt.Sprintf("ai: mobKind %d targetGoals: %v", kind, err))
		}
	}
}

func validateGoalSpecs(specs []goalSpec) error {
	if len(specs) > aiMaxGoals {
		return fmt.Errorf("%d goals exceeds %d", len(specs), aiMaxGoals)
	}
	seen := uint32(0)
	for _, spec := range specs {
		if spec.goal == nil {
			return r1201ErrNilGoal
		}
		if spec.bit == 0 || spec.bit&(spec.bit-1) != 0 {
			return fmt.Errorf("goal bit %#x is not a single bit", spec.bit)
		}
		if seen&spec.bit != 0 {
			return fmt.Errorf("duplicate goal bit %#x", spec.bit)
		}
		seen |= spec.bit
	}
	return nil
}
