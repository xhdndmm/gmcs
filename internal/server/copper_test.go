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

// TestCopperOxidationNames 验证铜家族到下一氧化等级的命名映射。
func TestCopperOxidationNames(t *testing.T) {
	cases := map[string]string{
		"minecraft:copper_block":            "minecraft:exposed_copper",
		"minecraft:exposed_copper":          "minecraft:weathered_copper",
		"minecraft:weathered_copper":        "minecraft:oxidized_copper",
		"minecraft:copper_bars":             "minecraft:exposed_copper_bars",
		"minecraft:weathered_copper_grate":  "minecraft:oxidized_copper_grate",
		"minecraft:cut_copper_stairs":       "minecraft:exposed_cut_copper_stairs",
		"minecraft:exposed_cut_copper_slab": "minecraft:weathered_cut_copper_slab",
		"minecraft:weathered_cut_copper":    "minecraft:oxidized_cut_copper",
	}
	for from, want := range cases {
		got, ok := copperNextOxidation(from)
		if !ok || got != want {
			t.Fatalf("copperNextOxidation(%s)=%q,%v want %q", from, got, ok, want)
		}
	}
	for _, name := range []string{"minecraft:waxed_copper_block", "minecraft:oxidized_copper", "minecraft:copper_ore"} {
		if got, ok := copperNextOxidation(name); ok {
			t.Fatalf("copperNextOxidation(%s)=%q, want no oxidation", name, got)
		}
	}
}

// TestCopperApplyOxidationPreservesProperties 验证随机氧化推进一级并保留
// 楼梯/台阶等方块的朝向、含水等属性。
func TestCopperApplyOxidationPreservesProperties(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	w := instance.testWorld()
	x, y, z := 5, 100, 5
	state := registry.BlockStateIDs["minecraft:cut_copper_stairs"]
	_, before, ok := registry.StateProps(state)
	if !ok {
		t.Fatal("cut_copper_stairs state missing")
	}
	w.SetBlock(x, y, z, state)
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	if !instance.applyCopperOxidation(w, key, "minecraft:exposed_cut_copper_stairs") {
		t.Fatal("oxidation did not apply")
	}
	_, after, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok {
		t.Fatal("oxidized state missing")
	}
	for key, want := range before {
		if after[key] != want {
			t.Fatalf("property %s=%q, want %q (before=%v after=%v)", key, after[key], want, before, after)
		}
	}
}
