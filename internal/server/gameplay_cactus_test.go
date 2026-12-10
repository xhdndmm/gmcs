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

// 仙人掌生长测试：age 未满 15 时递增；满 15 后在上方生成新仙人掌，
// 整列高度不超过 3。

// TestCactusAgesAndGrows 验证年龄推进与顶格生长。
func TestCactusAgesAndGrows(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CactusGrow")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	base, ok := registry.BlockStateIDs["minecraft:cactus"]
	if !ok {
		t.Fatal("缺少仙人掌状态")
	}
	w.SetBlock(x, y, z, base)
	// age 0 → 1
	if !instance.cactusRandomTick(w, world.DimensionOverworld, x, y, z, base) {
		t.Fatal("年龄推进失败")
	}
	if got := w.BlockAt(x, y, z); got != base+1 {
		t.Fatalf("age 推进后状态 = %d, want %d", got, base+1)
	}
	// 满 age 后长高一格。
	top := base + 15
	w.SetBlock(x, y, z, top)
	w.SetBlock(x, y+1, z, world.AirBlock)
	if !instance.cactusRandomTick(w, world.DimensionOverworld, x, y, z, top) {
		t.Fatal("仙人掌未长高")
	}
	if got := w.BlockAt(x, y+1, z); got != base {
		t.Fatalf("新仙人掌状态 = %d, want %d", got, base)
	}
	// 高度达到 3 后不再增长。
	w.SetBlock(x, y+1, z, base+15)
	w.SetBlock(x, y+2, z, base)
	w.SetBlock(x, y+3, z, world.AirBlock)
	if instance.cactusRandomTick(w, world.DimensionOverworld, x, y+1, z, base+15) {
		t.Fatal("仙人掌超过 3 格仍继续生长")
	}
}
