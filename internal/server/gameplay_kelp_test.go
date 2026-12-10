//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 海带生长测试：age 递增，满 25 后在水上方生成新海带。

// TestKelpGrowsUpward 验证年龄推进与新增顶部海带。
func TestKelpGrowsUpward(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "KelpGrow")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	base, ok := kelpStateWithAge(0)
	if !ok || !w.SetBlock(x, y, z, base) {
		t.Fatal("缺少海带状态")
	}
	water, ok := fluidSourceState(waterBlockName)
	if !ok {
		t.Fatal("缺少水源状态")
	}
	w.SetBlock(x, y+1, z, water)
	if !instance.kelpRandomTick(w, world.DimensionOverworld, x, y, z, base) {
		t.Fatal("海带 age 未推进")
	}
	if got := w.BlockAt(x, y, z); got != base+1 {
		t.Fatalf("age 推进后 = %d, want %d", got, base+1)
	}
	top, _ := kelpStateWithAge(kelpMaxAge)
	w.SetBlock(x, y, z, top)
	if !instance.kelpRandomTick(w, world.DimensionOverworld, x, y, z, top) {
		t.Fatal("海带未长高")
	}
	if got := w.BlockAt(x, y+1, z); got != base {
		t.Fatalf("新海带 = %d, want %d", got, base)
	}
}

// TestKelpNeedsWaterAbove 验证上方不是水时不生长。
func TestKelpNeedsWaterAbove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "KelpDry")
	x, y, z := spawnAreaBlock(t, instance, 3, 0)
	w := instance.testWorld()
	top, _ := kelpStateWithAge(kelpMaxAge)
	w.SetBlock(x, y, z, top)
	w.SetBlock(x, y+1, z, world.AirBlock)
	if instance.kelpRandomTick(w, world.DimensionOverworld, x, y, z, top) {
		t.Fatal("上方无水的海带仍生长")
	}
}
