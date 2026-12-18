//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase6PhantomBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobPhantom]
	if spec.brain == nil || len(spec.brain.activities) != 3 ||
		spec.brain.activities[0].activity != brainActivityPanic ||
		spec.brain.activities[1].activity != brainActivityFight ||
		spec.brain.activities[2].activity != brainActivityIdle {
		t.Fatalf("Phantom Brain 注册异常: %+v", spec.brain)
	}
}

func TestPhase6PhantomSwoopAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Phantom")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Phantom")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	phantom := instance.addMob(world.DimensionOverworld, mobPhantom, px+10, py+4, pz+6)
	if phantom == nil {
		t.Fatal("生成幻翼失败")
	}
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := phantom.AI.brainActivity
	swoop := phantom.PhantomSwoopTicks
	cd := phantom.PhantomSwoopCooldown
	instance.entityMu.Unlock()
	if act != brainActivityFight || swoop == 0 || cd == 0 {
		t.Fatalf("Phantom FIGHT 状态异常: act=%v swoop=%d cd=%d", act, swoop, cd)
	}
	player.pose.Store(&playerPose{dim: world.DimensionEnd, x: px, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = phantom.AI.brainActivity
	instance.entityMu.Unlock()
	if act != brainActivityIdle {
		t.Fatalf("Phantom 无目标 Activity = %v, want idle", act)
	}
}
