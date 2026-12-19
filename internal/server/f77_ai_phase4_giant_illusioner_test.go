//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

func TestPhase4GiantIllusionerBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobGiant, mobIllusioner} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || len(spec.brain.activities) != 2 ||
			spec.brain.activities[0].activity != brainActivityFight ||
			spec.brain.activities[1].activity != brainActivityIdle {
			t.Fatalf("%s Brain 注册异常: %+v", mobKinds[kind].name, spec.brain)
		}
	}
}
