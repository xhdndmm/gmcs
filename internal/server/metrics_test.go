//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestMetricsSnapshot(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	instance.addMob(world.DimensionOverworld, mobCow, 0.5, 100, 0.5)
	instance.tick()
	snapshot := instance.MetricsSnapshot()
	if snapshot.Ticks < 1 || snapshot.TickNanos <= 0 {
		t.Fatalf("tick metrics = %+v", snapshot)
	}
	if snapshot.Mobs != 1 {
		t.Fatalf("mob metrics = %+v, want 1", snapshot)
	}
}
