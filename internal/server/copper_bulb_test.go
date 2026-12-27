//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/registry"
)

func TestCopperBulbTogglesOnRisingEdge(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	w := instance.testWorld()
	x, y, z := 8, 100, 8
	bulb, ok := registry.BlockStateWithProps("minecraft:copper_bulb", map[string]string{
		"lit": "false", "powered": "false",
	})
	if !ok {
		t.Fatal("copper bulb state missing")
	}
	w.SetBlock(x, y, z, bulb)
	source := registry.BlockStateIDs["minecraft:redstone_block"]
	w.SetBlock(x+1, y, z, source)
	instance.refreshCopperBulb(w, [3]int{x, y, z}, w.BlockAt(x, y, z))
	_, props, _ := registry.StateProps(w.BlockAt(x, y, z))
	if props["powered"] != "true" || props["lit"] != "true" {
		t.Fatalf("rising edge powered=%q lit=%q", props["powered"], props["lit"])
	}
	w.SetBlock(x+1, y, z, registry.BlockStateIDs["minecraft:air"])
	instance.refreshCopperBulb(w, [3]int{x, y, z}, w.BlockAt(x, y, z))
	_, props, _ = registry.StateProps(w.BlockAt(x, y, z))
	if props["powered"] != "false" || props["lit"] != "true" {
		t.Fatalf("falling edge powered=%q lit=%q", props["powered"], props["lit"])
	}
	w.SetBlock(x+1, y, z, source)
	instance.refreshCopperBulb(w, [3]int{x, y, z}, w.BlockAt(x, y, z))
	_, props, _ = registry.StateProps(w.BlockAt(x, y, z))
	if props["lit"] != "false" {
		t.Fatalf("second rising edge lit=%q, want false", props["lit"])
	}
}
