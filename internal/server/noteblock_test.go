//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestNoteBlockRightClickCyclesNote(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 14, 90, 14
	state := registry.BlockStateIDs[noteBlockName]
	w.SetBlock(x, y, z, state)
	use := protocol.UseItemOn{X: x, Y: y, Z: z}
	if !instance.tryUseNoteBlock(w, world.DimensionOverworld, use, state) {
		t.Fatal("note block interaction rejected")
	}
	_, props, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || props["note"] != "1" {
		t.Fatalf("note = %q, want 1", props["note"])
	}
}

func TestNoteBlockPlacementInstrument(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 15, 90, 15
	w.SetBlock(x, y-1, z, world.StoneBlock)
	state, ok := instance.noteBlockPlacementState(w, x, y, z)
	if !ok {
		t.Fatal("note block placement state missing")
	}
	_, props, ok := registry.StateProps(state)
	if !ok || props["instrument"] != "basedrum" {
		t.Fatalf("instrument = %q, want basedrum (stone below)", props["instrument"])
	}
}

func TestNoteBlockRedstoneEdge(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 16, 90, 16
	note := registry.BlockStateIDs[noteBlockName]
	w.SetBlock(x, y, z, note)
	source := registry.BlockStateIDs["minecraft:redstone_block"]
	w.SetBlock(x+1, y, z, source)
	instance.refreshNoteBlock(w, [3]int{x, y, z}, note)
	_, props, ok := registry.StateProps(w.BlockAt(x, y, z))
	if !ok || props["powered"] != "true" {
		t.Fatalf("powered=%q, want true", props["powered"])
	}
	w.SetBlock(x+1, y, z, world.AirBlock)
	instance.refreshNoteBlock(w, [3]int{x, y, z}, w.BlockAt(x, y, z))
	_, props, _ = registry.StateProps(w.BlockAt(x, y, z))
	if props["powered"] != "false" {
		t.Fatalf("powered=%q, want false", props["powered"])
	}
}
