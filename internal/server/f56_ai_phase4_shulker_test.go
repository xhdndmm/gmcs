//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase4ShulkerBrainRegistered(t *testing.T) {
	spec := mobAISpecs[mobShulker]
	if spec.brain == nil || spec.tick == nil {
		t.Fatal("Shulker 未注册 Brain/Activity")
	}
	if len(spec.brain.activities) != 2 ||
		spec.brain.activities[0].activity != brainActivityFight ||
		spec.brain.activities[1].activity != brainActivityIdle {
		t.Fatalf("Shulker activities 异常: %+v", spec.brain.activities)
	}
}

func TestPhase4ShulkerBrainPeekAndShot(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase4Shulker")
	defer conn.Close()
	player := findSession(t, instance, "Phase4Shulker")
	px, py, pz, _, _ := player.playerPosition()
	shulker := instance.addMob(world.DimensionOverworld, mobShulker, px+4, py, pz)
	if shulker == nil {
		t.Fatal("生成潜影贝失败")
	}
	instance.entityMu.Lock()
	shulker.ShootCooldown = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := shulker.AI.brainActivity
	peek := shulker.ShulkerPeek
	cd := shulker.ShootCooldown
	instance.entityMu.Unlock()
	if act != brainActivityFight || peek != 1 || cd == 0 {
		t.Fatalf("Shulker FIGHT 状态异常: activity=%v peek=%d cooldown=%d", act, peek, cd)
	}
	instance.entityMu.Lock()
	shulker.ShootCooldown = 0
	instance.entityMu.Unlock()
	for i := 0; i < 2; i++ {
		instance.tickMobs(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	peek = shulker.ShulkerPeek
	instance.entityMu.Unlock()
	if peek < 3 {
		t.Fatalf("Shulker 开壳进度未推进: %d", peek)
	}
	// 将玩家移出 16 格，潜影贝应进入 IDLE 并闭壳。
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: px + 25, y: py, z: pz})
	instance.tickMobs(instance.playerSnapshot())
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act = shulker.AI.brainActivity
	peek = shulker.ShulkerPeek
	instance.entityMu.Unlock()
	if act != brainActivityIdle || peek >= 3 {
		t.Fatalf("Shulker 无目标状态异常: activity=%v peek=%d", act, peek)
	}
}
