//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase6WitchBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobWitch]
	if spec.brain == nil || len(spec.brain.activities) != 2 ||
		spec.brain.activities[0].activity != brainActivityFight ||
		spec.brain.activities[1].activity != brainActivityIdle {
		t.Fatalf("Witch Brain 注册异常: %+v", spec.brain)
	}
}

func TestPhase6WitchFightAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Witch")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Witch")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 10)
	witch := instance.addMob(world.DimensionOverworld, mobWitch, px+8, py, pz)
	if witch == nil {
		t.Fatal("生成女巫失败")
	}
	instance.entityMu.Lock()
	witch.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := witch.AI.brainActivity
	cd := witch.ShootCooldown
	instance.entityMu.Unlock()
	if act != brainActivityFight || cd == 0 {
		t.Fatalf("Witch FIGHT 状态异常: act=%v cooldown=%d", act, cd)
	}
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: px, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = witch.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityIdle {
		t.Fatalf("Witch 无目标 Activity = %v, want idle", act)
	}
}
