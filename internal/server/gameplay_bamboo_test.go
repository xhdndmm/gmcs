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

// 竹子生长测试：age 0→1，随后向上生成新竹子；高度上限 12。

// TestBambooGrowsUpward 验证两阶段生长。
func TestBambooGrowsUpward(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BambooGrow")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	base, ok := registry.BlockStateIDs[bambooBlockName]
	if !ok {
		t.Fatal("缺少竹子状态")
	}
	w.SetBlock(x, y, z, base)
	w.SetBlock(x, y+1, z, world.AirBlock)
	if !instance.bambooRandomTick(w, world.DimensionOverworld, x, y, z, base) {
		t.Fatal("竹子 age 未推进")
	}
	if got := w.BlockAt(x, y, z); got != base+6 {
		t.Fatalf("age 推进后 = %d, want %d", got, base+6)
	}
	if !instance.bambooRandomTick(w, world.DimensionOverworld, x, y, z, base+6) {
		t.Fatal("竹子未长高")
	}
	if got := w.BlockAt(x, y+1, z); got != base {
		t.Fatalf("新竹子 = %d, want %d", got, base)
	}
}

// TestBambooHeightLimit 验证 12 格后不再长高。
func TestBambooHeightLimit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BambooLimit")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	base, ok := registry.BlockStateIDs[bambooBlockName]
	if !ok {
		t.Fatal("缺少竹子状态")
	}
	for dy := 0; dy < 12; dy++ {
		w.SetBlock(x, y+dy, z, base+6)
	}
	w.SetBlock(x, y+12, z, world.AirBlock)
	if instance.bambooRandomTick(w, world.DimensionOverworld, x, y, z, base+6) {
		t.Fatal("12 格竹子仍继续生长")
	}
	if got := w.BlockAt(x, y+12, z); got != world.AirBlock {
		t.Fatalf("高度上限上方出现方块 %d", got)
	}
}
