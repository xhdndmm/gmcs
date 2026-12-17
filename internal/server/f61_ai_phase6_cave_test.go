//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase6CaveBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobSilverfish, mobEndermite} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || len(spec.brain.activities) != 2 ||
			spec.brain.activities[0].activity != brainActivityFight ||
			spec.brain.activities[1].activity != brainActivityIdle {
			t.Fatalf("%s Brain 注册异常: %+v", mobKinds[kind].name, spec.brain)
		}
	}
}

func TestPhase6SilverfishEndermiteFightAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Cave")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Cave")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 8)
	for _, kind := range []mobKind{mobSilverfish, mobEndermite} {
		m := instance.addMob(world.DimensionOverworld, kind, px+4, py, pz)
		if m == nil {
			t.Fatalf("生成 %s 失败", mobKinds[kind].name)
		}
		instance.tickMobs(instance.playerSnapshot())
		instance.entityMu.Lock()
		act := m.AI.brainActivity
		instance.entityMu.Unlock()
		if act != brainActivityFight {
			t.Fatalf("%s 有目标 Activity = %v, want fight", mobKinds[kind].name, act)
		}
		player.pose.Store(&playerPose{dim: world.DimensionEnd, x: px, y: py, z: pz})
		instance.tickMobs(instance.playerSnapshot())
		instance.entityMu.Lock()
		act = m.AI.brainActivity
		instance.entityMu.Unlock()
		if act != brainActivityIdle {
			t.Fatalf("%s 无目标 Activity = %v, want idle", mobKinds[kind].name, act)
		}
		player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: px, y: py, z: pz})
	}
}
