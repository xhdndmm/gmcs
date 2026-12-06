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
