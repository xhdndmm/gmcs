//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestZombieGroupRemembersAttacker(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ZombieGroup")
	player := findSession(t, instance, "ZombieGroup")
	px, py, pz, _, _ := player.playerPosition()

	first := instance.addMob(world.DimensionOverworld, mobZombie, px+1.5, py, pz)
	second := instance.addMob(world.DimensionOverworld, mobHusk, px+2.5, py, pz)
	far := instance.addMob(world.DimensionOverworld, mobZombie, px+20, py, pz)
	if first == nil || second == nil || far == nil {
		t.Fatal("spawn zombies failed")
	}
	instance.handleAttack(player, first.ID)

	instance.entityMu.Lock()
	name, ticks := second.HurtByName, second.HurtByTicks
	farName := far.HurtByName
	instance.entityMu.Unlock()
	if name != player.name || ticks <= 0 {
		t.Fatalf("nearby zombie hurt-by = %q/%d, want %q", name, ticks, player.name)
	}
	if farName != "" {
		t.Fatalf("far zombie should not be alerted: %q", farName)
	}
	if math.Hypot(second.X-first.X, second.Z-first.Z) > 16 {
		t.Fatal("test setup: nearby zombie outside alert range")
	}
}
