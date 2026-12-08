//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestPhantomSpawnsAfterInsomnia 验证连续三天未睡觉的玩家在夜间生成幻翼。
func TestPhantomSpawnsAfterInsomnia(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = true
	cfg.MaxMobs = 16
	instance, _ := joinServer(t, cfg, "Insomniac")
	player := findSession(t, instance, "Insomniac")
	instance.worldAge.Store(worldNightStart)
	player.stateMu.Lock()
	player.restTicks = phantomInsomniaTicks
	player.stateMu.Unlock()
	instance.tickPhantomSpawns([]*session{player})
	instance.entityMu.Lock()
	phantoms := 0
	for _, m := range instance.mobs {
		if m.Kind == mobPhantom && m.Dim == world.DimensionOverworld {
			phantoms++
		}
	}
	instance.entityMu.Unlock()
	if phantoms == 0 {
		t.Fatal("no phantom spawned after insomnia")
	}
	player.stateMu.Lock()
	rest := player.restTicks
	player.stateMu.Unlock()
	if rest != 0 {
		t.Fatalf("rest ticks after phantom spawn = %d, want 0", rest)
	}
}

// TestDoInsomniaPreventsPhantomSpawns 验证 doInsomnia=false 时不生成幻翼。
func TestDoInsomniaPreventsPhantomSpawns(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = true
	cfg.MaxMobs = 16
	instance, _ := joinServer(t, cfg, "NoInsomnia")
	player := findSession(t, instance, "NoInsomnia")
	instance.worldAge.Store(worldNightStart)
	instance.rules.doInsomnia.Store(false)
	player.stateMu.Lock()
	player.restTicks = phantomInsomniaTicks
	player.stateMu.Unlock()
	instance.tickPhantomSpawns([]*session{player})
	instance.entityMu.Lock()
	phantoms := 0
	for _, m := range instance.mobs {
		if m.Kind == mobPhantom {
			phantoms++
		}
	}
	instance.entityMu.Unlock()
	if phantoms != 0 {
		t.Fatalf("doInsomnia=false spawned %d phantoms", phantoms)
	}
}
