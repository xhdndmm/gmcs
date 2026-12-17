//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase4GuardianBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobGuardian, mobElderGuardian} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || spec.tick == nil {
			t.Fatalf("%s 未注册 Brain/Activity", mobKinds[kind].name)
		}
		if len(spec.brain.activities) != 2 ||
			spec.brain.activities[0].activity != brainActivityFight ||
			spec.brain.activities[1].activity != brainActivityIdle {
			t.Fatalf("%s activities 异常: %+v", mobKinds[kind].name, spec.brain.activities)
		}
	}
}

func TestPhase4GuardianBrainFightAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Guardian")
	defer conn.Close()
	player := findSession(t, instance, "Phase4Guardian")
	px, py, pz, _, _ := player.playerPosition()
	w := instance.testWorld()
	for dx := -3; dx <= 3; dx++ {
		for dz := -3; dz <= 3; dz++ {
			for dy := -1; dy <= 2; dy++ {
				w.SetBlock(int(px)+dx, int(py)+dy, int(pz)+dz, world.WaterBlock)
			}
		}
	}
	g := instance.addMob(world.DimensionOverworld, mobGuardian, px+3, py, pz)
	if g == nil {
		t.Fatal("生成守卫者失败")
	}
	instance.entityMu.Lock()
	g.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := g.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityFight {
		t.Fatalf("守卫者有目标时 Activity = %v, want fight", act)
	}
	// 移走玩家目标到 followRange 外后应回落到 IDLE。
	w.SetBlock(int(px)+3, int(py), int(pz), world.AirBlock)
	instance.entityMu.Lock()
	g.X = px + 25
	g.Z = pz
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = g.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityIdle {
		t.Fatalf("守卫者无目标时 Activity = %v, want idle", act)
	}
}
