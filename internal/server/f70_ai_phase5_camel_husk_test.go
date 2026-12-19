//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestPhase5CamelHuskZombieHorseGoalRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobCamelHusk, mobZombieHorse} {
		spec := mobAISpecs[kind]
		if spec.tick == nil || len(spec.goals) != 1 || len(spec.targetGoals) != 0 {
			t.Fatalf("%s Goal 注册异常: goals=%d targets=%d", mobKinds[kind].name, len(spec.goals), len(spec.targetGoals))
		}
		if flags := spec.goals[0].goal.Flags(); flags&(goalMove|goalLook|goalJump) != goalMove|goalLook|goalJump {
			t.Fatalf("%s Goal flags = %#x", mobKinds[kind].name, flags)
		}
	}
}
