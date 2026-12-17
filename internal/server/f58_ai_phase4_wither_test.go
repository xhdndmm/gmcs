//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase4WitherBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobWither]
	if spec.brain == nil || len(spec.brain.activities) != 2 ||
		spec.brain.activities[0].activity != brainActivityFight ||
		spec.brain.activities[1].activity != brainActivityIdle {
		t.Fatalf("Wither activities 异常: %+v", spec.brain)
	}
}

func TestPhase4WitherBrainFightAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Wither")
	defer conn.Close()
	player := findSession(t, instance, "Phase4Wither")
	px, py, pz, _, _ := player.playerPosition()
	wither := instance.addMob(world.DimensionOverworld, mobWither, px+8, py, pz)
	if wither == nil {
		t.Fatal("生成凋灵失败")
	}
	instance.entityMu.Lock()
	wither.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := wither.AI.brainActivity
	cd := wither.ShootCooldown
	instance.entityMu.Unlock()
	if act != brainActivityFight || cd == 0 {
		t.Fatalf("Wither FIGHT 状态异常: activity=%v cooldown=%d", act, cd)
	}
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: px + 35, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = wither.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityIdle {
		t.Fatalf("Wither 无目标时 Activity = %v, want idle", act)
	}
}
