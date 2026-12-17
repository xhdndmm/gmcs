//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

type aiTestGoal struct {
	name        string
	priority    int
	flags       goalFlags
	canUse      bool
	canContinue bool
	starts      int
	ticks       int
	stops       int
}

func (g *aiTestGoal) Priority() int               { return g.priority }
func (g *aiTestGoal) Flags() goalFlags            { return g.flags }
func (g *aiTestGoal) CanUse(*aiContext) bool      { return g.canUse }
func (g *aiTestGoal) CanContinue(*aiContext) bool { return g.canContinue }
func (g *aiTestGoal) Start(*aiContext)            { g.starts++ }
func (g *aiTestGoal) Tick(*aiContext)             { g.ticks++ }
func (g *aiTestGoal) Stop(*aiContext)             { g.stops++ }

func TestGoalSelectorPriorityAndFlags(t *testing.T) {
	high := &aiTestGoal{name: "high", priority: 0, flags: goalMove, canUse: true, canContinue: true}
	low := &aiTestGoal{name: "low", priority: 1, flags: goalMove, canUse: true, canContinue: true}
	ctx := &aiContext{m: &mob{}}
	specs := buildGoalSpecs([]aiGoal{low, high})
	var running uint32

	tickGoalSelector(ctx, specs, &running, false)
	if high.starts != 1 || low.starts != 0 {
		t.Fatalf("first tick starts: high=%d low=%d, want 1/0", high.starts, low.starts)
	}
	if running != specs[0].bit {
		t.Fatalf("running=%#x, want high bit %#x", running, specs[0].bit)
	}

	high.canContinue = false
	high.canUse = false // 防止同一 tick 被 selector 重新启动
	tickGoalSelector(ctx, specs, &running, false)
	if high.stops != 1 || low.starts != 1 {
		t.Fatalf("after high stop: high.stops=%d low.starts=%d, want 1/1", high.stops, low.starts)
	}
	if running != specs[1].bit {
		t.Fatalf("running=%#x, want low bit %#x", running, specs[1].bit)
	}
}

func TestGoalSelectorPreemption(t *testing.T) {
	high := &aiTestGoal{name: "high", priority: 0, flags: goalMove, canUse: false, canContinue: true}
	low := &aiTestGoal{name: "low", priority: 1, flags: goalMove, canUse: true, canContinue: true}
	ctx := &aiContext{m: &mob{}}
	specs := buildGoalSpecs([]aiGoal{low, high})
	var running uint32

	tickGoalSelector(ctx, specs, &running, false)
	if low.starts != 1 || high.starts != 0 {
		t.Fatalf("initial: high=%d low=%d, want 0/1", high.starts, low.starts)
	}

	high.canUse = true
	tickGoalSelector(ctx, specs, &running, false)
	if high.starts != 1 || low.stops != 1 {
		t.Fatalf("preempt: high.starts=%d low.stops=%d, want 1/1", high.starts, low.stops)
	}
}

func TestGoalSelectorStableSamePriority(t *testing.T) {
	first := &aiTestGoal{name: "first", priority: 0, flags: goalMove, canUse: true, canContinue: true}
	second := &aiTestGoal{name: "second", priority: 0, flags: goalMove, canUse: true, canContinue: true}
	ctx := &aiContext{m: &mob{}}
	specs := buildGoalSpecs([]aiGoal{first, second})
	if specs[0].goal != first {
		t.Fatal("stable sort changed same-priority registration order")
	}
	var running uint32
	tickGoalSelector(ctx, specs, &running, false)
	if first.starts != 1 || second.starts != 0 {
		t.Fatalf("same priority: first=%d second=%d, want 1/0", first.starts, second.starts)
	}
}

func TestGoalSelectorTargetSeparated(t *testing.T) {
	target := &aiTestGoal{name: "target", priority: 0, flags: goalTarget, canUse: true, canContinue: true}
	move := &aiTestGoal{name: "move", priority: 0, flags: goalMove, canUse: true, canContinue: true}
	ctx := &aiContext{m: &mob{}}
	specs := buildGoalSpecs([]aiGoal{target, move})

	var targetRunning uint32
	tickGoalSelector(ctx, specs, &targetRunning, true)
	if target.starts != 1 || move.starts != 0 {
		t.Fatalf("target selector: target=%d move=%d, want 1/0", target.starts, move.starts)
	}

	var behaviorRunning uint32
	tickGoalSelector(ctx, specs, &behaviorRunning, false)
	if move.starts != 1 || target.starts != 1 {
		t.Fatalf("behavior selector: target=%d move=%d, want 1/1", target.starts, move.starts)
	}
}

func TestGoalSelectorNoAI(t *testing.T) {
	goal := &aiTestGoal{name: "goal", priority: 0, flags: goalMove, canUse: true, canContinue: true}
	ctx := &aiContext{m: &mob{NoAI: true}}
	specs := buildGoalSpecs([]aiGoal{goal})
	var running uint32
	tickGoalSelector(ctx, specs, &running, false)
	if goal.starts != 0 || running != 0 {
		t.Fatalf("NoAI started goal: starts=%d running=%#x", goal.starts, running)
	}
}

func TestBuildGoalSpecsBitsAndOrder(t *testing.T) {
	low := &aiTestGoal{name: "low", priority: 1}
	high := &aiTestGoal{name: "high", priority: 0}
	same := &aiTestGoal{name: "same", priority: 0}
	specs := buildGoalSpecs([]aiGoal{low, high, same})
	if len(specs) != 3 {
		t.Fatalf("len=%d, want 3", len(specs))
	}
	if specs[0].goal != high || specs[1].goal != same || specs[2].goal != low {
		t.Fatalf("order wrong: %s,%s,%s", specs[0].goal.(*aiTestGoal).name, specs[1].goal.(*aiTestGoal).name, specs[2].goal.(*aiTestGoal).name)
	}
	if specs[0].bit != 2 || specs[1].bit != 4 || specs[2].bit != 1 {
		t.Fatalf("bits=%#x,%#x,%#x, want 2,4,1", specs[0].bit, specs[1].bit, specs[2].bit)
	}
}
