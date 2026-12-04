//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newWaterloggedTestConfig(t *testing.T) config.Config {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	return cfg
}

func TestWaterloggedStateAndEnvironment(t *testing.T) {
	dry, ok := registry.BlockStateWithProps("minecraft:oak_stairs", map[string]string{
		"facing": "north", "half": "bottom", "shape": "straight", "waterlogged": "false",
	})
	if !ok {
		t.Skip("oak stairs waterlogged states unavailable")
	}
	wet, ok := registry.WaterloggedState(dry, true)
	if !ok || !registry.IsWaterloggedState(wet) {
		t.Fatalf("waterlogged state = %d, ok=%v", wet, ok)
	}
	if next, ok := registry.WaterloggedState(wet, false); !ok || registry.IsWaterloggedState(next) {
		t.Fatalf("dry state = %d, ok=%v", next, ok)
	}
	cfg := newWaterloggedTestConfig(t)
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	instance.testWorld().SetBlock(4, 100, 4, wet)
	box := world.Box{MinX: 4.1, MinY: 100.1, MinZ: 4.1, MaxX: 4.9, MaxY: 100.9, MaxZ: 4.9}
	if blocks := environmentInBox(instance.testWorld(), box); !blocks.water {
		t.Fatal("waterlogged block was not detected as water")
	}
}
