//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestPhase4PiglinFamilyGoalRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobPiglin, mobPiglinBrute, mobHoglin, mobZoglin, mobZombifiedPiglin} {
		spec := mobAISpecs[kind]
		if spec.tick == nil || len(spec.goals) != 1 || len(spec.targetGoals) != 1 {
			t.Fatalf("%s Goal 注册异常: goals=%d targets=%d", mobKinds[kind].name, len(spec.goals), len(spec.targetGoals))
		}
	}
}
