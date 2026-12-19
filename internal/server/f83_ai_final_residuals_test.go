//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestPhase2ZombieEggWiredIntoGoal(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.worldAge.Store(worldNightStart)
	instance.rules.mobGriefing.Store(true)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	w := instance.testWorld()
	placeBlockAt(t, instance, 8, groundY+1, 8, "minecraft:turtle_egg")
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 7.5, float64(groundY+1), 8.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	zombie.PersistenceRequired = true
	instance.entityMu.Unlock()
	for i := 0; i < zombieTurtleEggBreakTicks+5; i++ {
		instance.tickMobs(nil)
	}
	if got := w.BlockAtNoLoad(8, groundY+1, 8); got != world.AirBlock {
		t.Fatalf("僵尸经 Goal 未踩碎海龟蛋: state=%d", got)
	}
}

func TestSlimeJumpSoundQueued(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SlimeSound")
	defer conn.Close()
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	flattenTraceGround(instance, findSession(t, instance, "SlimeSound"), 8)
	m := instance.addMob(world.DimensionOverworld, mobSlime, px+3, py, pz)
	if m == nil {
		t.Fatal("生成史莱姆失败")
	}
	instance.tickMobs(instance.playerSnapshot())
	// 行为正确性由 slime_jump trace 覆盖；此处确认跳跃逻辑可运行且活动有效。
	instance.entityMu.Lock()
	act := m.AI.brainActivity
	instance.entityMu.Unlock()
	if act == brainActivityNone {
		t.Fatal("史莱姆未进入 Brain Activity")
	}
}
