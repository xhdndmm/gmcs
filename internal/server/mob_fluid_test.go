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

// TestMobFluidPushMovesMob 验证生物会被水流沿水位差推动。
func TestMobFluidPushMovesMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })
	w := instance.worldFor(world.DimensionOverworld)
	stone := registry.BlockStateIDs["minecraft:stone"]
	waterLow, ok := registry.BlockStateWithProps("minecraft:water", map[string]string{"level": "1"})
	if !ok {
		t.Fatal("缺少水方块状态")
	}
	waterSource, ok := registry.BlockStateWithProps("minecraft:water", map[string]string{"level": "0"})
	if !ok {
		t.Fatal("缺少水源方块状态")
	}
	for x := -2; x <= 2; x++ {
		for z := -2; z <= 2; z++ {
			w.SetBlock(x, 69, z, stone)
		}
	}
	// 低水位在西侧、东侧水源：流向应为西（x 减小）。
	w.SetBlock(0, 70, 0, waterLow)
	w.SetBlock(1, 70, 0, waterSource)
	m := &mob{Kind: mobZombie, Dim: world.DimensionOverworld, X: 0, Y: 70, Z: 0, Health: 20}
	before := m.X
	if !instance.mobFluidPush(w, m) {
		t.Fatal("水流未推动生物")
	}
	if m.X >= before {
		t.Fatalf("生物 X = %v, want < %v（向西漂流）", m.X, before)
	}
}
