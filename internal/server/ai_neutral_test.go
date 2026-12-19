//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestPhase3NeutralGoalRegistered(t *testing.T) {
	for _, kind := range []mobKind{
		mobPanda, mobPolarBear, mobGoat, mobWolf, mobBee, mobLlama,
		mobIronGolem, mobSnowGolem, mobEnderman,
	} {
		stats := mobKinds[kind]
		if kind != mobEnderman && !mobNeutralUntilProvoked(kind) {
			t.Fatalf("%s 不在中立表中", stats.name)
		}
		spec := mobAISpecs[kind]
		if spec.tick == nil {
			t.Fatalf("%s 未注册 Goal/Selector", stats.name)
		}
		if len(spec.targetGoals) != 1 {
			t.Fatalf("%s target selector 数量 = %d, want 1", stats.name, len(spec.targetGoals))
		}
		if spec.targetGoals[0].goal.Flags()&goalTarget == 0 {
			t.Fatalf("%s target goal 缺少 goalTarget flag", stats.name)
		}
		if len(spec.goals) != 1 {
			t.Fatalf("%s behavior selector 数量 = %d, want 1", stats.name, len(spec.goals))
		}
		flags := spec.goals[0].goal.Flags()
		if flags&(goalMove|goalLook|goalJump) != goalMove|goalLook|goalJump || flags&goalTarget != 0 {
			t.Fatalf("%s behavior flags = %#x, want move|look|jump", stats.name, flags)
		}
	}
}
