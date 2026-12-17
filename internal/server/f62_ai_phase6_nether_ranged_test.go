//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase6NetherRangedBrainRegistered(t *testing.T) {
	for _, kind := range []mobKind{mobBlaze, mobGhast} {
		spec := mobAISpecs[kind]
		if spec.brain == nil || len(spec.brain.activities) != 2 ||
			spec.brain.activities[0].activity != brainActivityFight ||
			spec.brain.activities[1].activity != brainActivityIdle {
			t.Fatalf("%s Brain 注册异常: %+v", mobKinds[kind].name, spec.brain)
		}
	}
}

func TestPhase6BlazeGhastFightAndIdle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Phase6Nether")
	defer conn.Close()
	player := findSession(t, instance, "Phase6Nether")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 16)
	for _, kind := range []mobKind{mobBlaze, mobGhast} {
		m := instance.addMob(world.DimensionOverworld, kind, px+10, py, pz)
		if m == nil {
			t.Fatalf("生成 %s 失败", mobKinds[kind].name)
		}
		instance.entityMu.Lock()
		m.ShootCooldown = 0
		instance.entityMu.Unlock()
		instance.tickMobs(instance.playerSnapshot())
		instance.entityMu.Lock()
		act := m.AI.brainActivity
		cd := m.ShootCooldown
		instance.entityMu.Unlock()
		if act != brainActivityFight || cd == 0 {
			t.Fatalf("%s FIGHT 状态异常: activity=%v cooldown=%d", mobKinds[kind].name, act, cd)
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
