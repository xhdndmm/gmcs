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
	dry, ok := registry.StairState("minecraft:oak_stairs", map[string]string{
		"facing": "north", "half": "bottom", "shape": "straight",
	})
	if !ok {
		t.Fatal("oak stairs dry state unavailable")
	}
	wet := registry.PlacementStairsShapeWaterlogged["minecraft:oak_stairs"][0][0][0]
	if !registry.IsWaterloggedState(wet) {
		t.Fatalf("waterlogged state = %d 未被识别", wet)
	}
	if registry.IsWaterloggedState(dry) {
		t.Fatalf("dry state = %d 被误识别为含水", dry)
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
