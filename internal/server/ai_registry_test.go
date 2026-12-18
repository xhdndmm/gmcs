//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestValidateGoalSpecs(t *testing.T) {
	goal := &aiTestGoal{name: "g"}
	if err := validateGoalSpecs([]goalSpec{{goal: goal, bit: 1}, {goal: goal, bit: 2}}); err != nil {
		t.Fatalf("valid specs rejected: %v", err)
	}
	cases := []struct {
		name  string
		specs []goalSpec
	}{
		{"nil goal", []goalSpec{{goal: nil, bit: 1}}},
		{"zero bit", []goalSpec{{goal: goal, bit: 0}}},
		{"multi bit", []goalSpec{{goal: goal, bit: 3}}},
		{"duplicate bit", []goalSpec{{goal: goal, bit: 1}, {goal: goal, bit: 1}}},
	}
	for _, tc := range cases {
		if err := validateGoalSpecs(tc.specs); err == nil {
			t.Fatalf("%s: expected error", tc.name)
		}
	}
}

func TestMobAISpecTable(t *testing.T) {
	if len(mobAISpecs) != int(mobKindCount) {
		t.Fatalf("mobAISpecs len=%d, want %d", len(mobAISpecs), mobKindCount)
	}
	validateMobAISpecs()
}

func TestAllMobKindsRegisteredOrStatic(t *testing.T) {
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		spec := mobAISpecs[kind]
		if kind == mobArmorStand || kind == mobMannequin {
			if spec.tick != nil || spec.brain != nil || len(spec.goals) != 0 || len(spec.targetGoals) != 0 {
				t.Fatalf("%s 是静态实体，不应注册 AI", mobKinds[kind].name)
			}
			continue
		}
		if spec.tick == nil {
			t.Fatalf("%s 未注册 Goal/Selector 或 Brain/Activity", mobKinds[kind].name)
		}
	}
}
