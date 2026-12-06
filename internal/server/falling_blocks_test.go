//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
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

// TestFallingBlockPersistence 验证 falling_block 的方块状态、位置、速度和
// 年龄随 entities.json 保存，并在重启后恢复为可继续下落/落地的实体。
func TestFallingBlockPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	first, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := first.testWorld()
	x, y, z := 8, 80, 8
	for dy := -6; dy <= 2; dy++ {
		w.SetBlock(x, y+dy, z, world.AirBlock)
	}
	w.SetBlock(x, y-5, z, world.StoneBlock)
	w.SetBlock(x, y, z, world.SandBlock)
	if !first.tryStartFallingAt(w, world.DimensionOverworld, x, y, z) {
		t.Fatal("sand did not start falling")
	}
	first.entityMu.Lock()
	var saved *fallingBlock
	for _, f := range first.fallingBlocks {
		saved = f
	}
	first.entityMu.Unlock()
	if saved == nil {
		t.Fatal("falling block missing")
	}
	saved.VelY = -0.37
	saved.Age = 42
	uuid := saved.UUID
	if err := first.saveEntities(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}

	second, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer second.closeWorlds()
	second.entityMu.Lock()
	var restored *fallingBlock
	for _, f := range second.fallingBlocks {
		restored = f
	}
	second.entityMu.Unlock()
	if restored == nil {
		t.Fatal("falling block not restored")
	}
	if restored.UUID != uuid || restored.State != world.SandBlock {
		t.Fatalf("restored uuid/state = %x/%d", restored.UUID, restored.State)
	}
	if restored.Age != 42 || math.Abs(restored.VelY+0.37) > 1e-6 {
		t.Fatalf("restored age/velY = %d/%v", restored.Age, restored.VelY)
	}
	for i := 0; i < 200; i++ {
		second.tickFallingBlocks()
	}
	if got := second.testWorld().BlockAt(x, y-4, z); got != world.SandBlock {
		t.Fatalf("restored falling block did not land: %d", got)
	}
}

// TestFallingColumnPropagatesUpward 验证底部支撑消失后整列沙子都转换为
// falling_block，而不是只有最底层下落。
func TestFallingColumnPropagatesUpward(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 9, 80, 9
	for dy := -6; dy <= 5; dy++ {
		w.SetBlock(x, y+dy, z, world.AirBlock)
	}
	w.SetBlock(x, y-5, z, world.StoneBlock)
	for dy := 0; dy < 3; dy++ {
		w.SetBlock(x, y+dy, z, world.SandBlock)
	}
	if !instance.tryStartFallingAt(w, world.DimensionOverworld, x, y, z) {
		t.Fatal("bottom sand did not start falling")
	}
	instance.entityMu.Lock()
	count := len(instance.fallingBlocks)
	instance.entityMu.Unlock()
	if count != 3 {
		t.Fatalf("falling blocks = %d, want 3", count)
	}
	for dy := 0; dy < 3; dy++ {
		if w.BlockAt(x, y+dy, z) != world.AirBlock {
			t.Fatalf("sand y+%d still present", dy)
		}
	}
}
