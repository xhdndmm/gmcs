//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// TestDecoratedPotPlacementComponent 验证放置/破坏时保留 pot_decorations。
func TestDecoratedPotPlacementComponent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()

	pot, err := item.FromName("minecraft:decorated_pot", 1)
	if err != nil {
		t.Fatal(err)
	}
	brick, err := item.FromName("minecraft:brick", 1)
	if err != nil {
		t.Fatal(err)
	}
	sherd, err := item.FromName("minecraft:angler_pottery_sherd", 1)
	if err != nil {
		t.Fatal(err)
	}
	want := []int32{brick.ItemID, sherd.ItemID, brick.ItemID, sherd.ItemID}
	pot.SetPotDecorations(want)
	const x, y, z = 4, world.WorldMinY + 60, 4
	instance.saveDecoratedPot(w, world.DimensionOverworld, x, y, z, pot)
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.PotDecorations != [4]int32(want) {
		t.Fatalf("block entity decorations = %v, want %v", entity.PotDecorations, want)
	}
	drop, ok := decoratedPotDropStack(w, x, y, z)
	if !ok {
		t.Fatal("decorated pot drop missing")
	}
	if got := drop.PotDecorations(); got != [4]int32(want) {
		t.Fatalf("drop decorations = %v, want %v", got, want)
	}
}
