//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestPhase5CopperGolemGoalRegistered(t *testing.T) {
	spec := mobAISpecs[mobCopperGolem]
	if spec.tick == nil || len(spec.goals) != 1 || len(spec.targetGoals) != 0 {
		t.Fatalf("CopperGolem Goal 注册异常: goals=%d targets=%d", len(spec.goals), len(spec.targetGoals))
	}
}

func TestPhase5MannequinNoAIBranch(t *testing.T) {
	spec := mobAISpecs[mobMannequin]
	if spec.tick != nil || spec.brain != nil || len(spec.goals) != 0 || len(spec.targetGoals) != 0 {
		t.Fatalf("Mannequin 不应注册 Goal/Brain: tick=%v brain=%v goals=%d targets=%d",
			spec.tick != nil, spec.brain != nil, len(spec.goals), len(spec.targetGoals))
	}
}
