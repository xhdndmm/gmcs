//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// TestFallingSandLands 验证沙子在失去支撑后转为实体并落地为方块。
func TestFallingSandLands(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 8, 80, 8
	for dy := -6; dy <= 2; dy++ {
		w.SetBlock(x, y+dy, z, world.AirBlock)
	}
	w.SetBlock(x, y-5, z, world.StoneBlock)
	sand := world.SandBlock
	w.SetBlock(x, y, z, sand)
	if !instance.tryStartFallingAt(w, world.DimensionOverworld, x, y, z) {
		t.Fatal("sand did not start falling")
	}
	if w.BlockAt(x, y, z) != world.AirBlock {
		t.Fatal("source sand was not removed")
	}
	instance.entityMu.Lock()
	count := len(instance.fallingBlocks)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("falling blocks = %d, want 1", count)
	}
	for i := 0; i < 200; i++ {
		instance.tickFallingBlocks()
		if w.BlockAt(x, y-4, z) == sand {
			break
		}
	}
	if got := w.BlockAt(x, y-4, z); got != sand {
		t.Fatalf("landed block = %d, want sand", got)
	}
	instance.entityMu.Lock()
	count = len(instance.fallingBlocks)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("falling block still active: %d", count)
	}
}
