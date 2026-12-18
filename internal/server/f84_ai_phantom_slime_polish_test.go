//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhantomDaylightBurnAndHurtFlee(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ResPhantomPolish")
	defer conn.Close()
	instance.worldAge.Store(0) // daytime
	player := findSession(t, instance, "ResPhantomPolish")
	px, py, pz, _, _ := player.playerPosition()
	flattenTraceGround(instance, player, 12)
	phantom := instance.addMob(world.DimensionOverworld, mobPhantom, px+5, py+4, pz)
	if phantom == nil {
		t.Fatal("生成幻翼失败")
	}
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	onFire := phantom.FireTicks > 0
	instance.entityMu.Unlock()
	if !onFire {
		t.Fatal("白天暴露的幻翼未着火")
	}
	// 受击后进入 PANIC 并远离目标。
	instance.entityMu.Lock()
	phantom.PanicTicks = mobPanicTicks
	phantom.PanicX, phantom.PanicZ = px, pz
	phantom.AI.brainActivity = brainActivityFight
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	act := phantom.AI.brainActivity
	panicLeft := phantom.PanicTicks
	instance.entityMu.Unlock()
	if act != brainActivityPanic || panicLeft != mobPanicTicks-1 {
		t.Fatalf("幻翼受击后 Activity=%v panic=%d, want panic/%d", act, panicLeft, mobPanicTicks-1)
	}
}

func TestSlimeJumpParticleHelper(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ResSlimePart")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	flattenTraceGround(instance, findSession(t, instance, "ResSlimePart"), 6)
	m := &mob{ID: 99, Kind: mobSlime, Dim: world.DimensionOverworld, X: px, Y: py, Z: pz}
	ctx := &aiContext{s: instance, m: m, w: instance.testWorld(), stats: mobKinds[mobSlime]}
	instance.queueSlimeJumpParticles(ctx)
	if len(ctx.q.envs) == 0 || len(ctx.q.envs[0].packets) == 0 {
		t.Fatal("史莱姆落地未排队粒子包")
	}
}
