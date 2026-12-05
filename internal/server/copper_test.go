//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestCopperWaxAndScrape 验证蜜脾打蜡、斧头除蜡与刮氧化层。
func TestCopperWaxAndScrape(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	player := &session{server: instance, name: "Copper", writer: io.Discard}
	w := instance.testWorld()
	x, y, z := 3, 100, 3
	state := registry.BlockStateIDs["minecraft:copper_block"]
	w.SetBlock(x, y, z, state)
	honey, _ := item.FromName("minecraft:honeycomb", 2)
	player.inventory.Set(player.selectedHotbarSlot(), honey)
	if !instance.tryUseCopper(player, w, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: y, Z: z}, state) {
		t.Fatal("honeycomb wax was not handled")
	}
	if name, _ := instance.blockNameOf(w.BlockAt(x, y, z)); name != "minecraft:waxed_copper_block" {
		t.Fatalf("after wax = %s, want waxed_copper_block", name)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 1 {
		t.Fatalf("honeycomb count = %d, want 1", got)
	}

	axe, _ := item.FromName("minecraft:iron_axe", 1)
	player.inventory.Set(player.selectedHotbarSlot(), axe)
	waxed := w.BlockAt(x, y, z)
	if !instance.tryUseCopper(player, w, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: y, Z: z}, waxed) {
		t.Fatal("wax off was not handled")
	}
	if name, _ := instance.blockNameOf(w.BlockAt(x, y, z)); name != "minecraft:copper_block" {
		t.Fatalf("after wax off = %s, want copper_block", name)
	}
	exposed := registry.BlockStateIDs["minecraft:exposed_copper"]
	w.SetBlock(x, y, z, exposed)
	if !instance.tryUseCopper(player, w, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: y, Z: z}, exposed) {
		t.Fatal("scrape was not handled")
	}
	if name, _ := instance.blockNameOf(w.BlockAt(x, y, z)); name != "minecraft:copper_block" {
		t.Fatalf("after scrape = %s, want copper_block", name)
	}
}
