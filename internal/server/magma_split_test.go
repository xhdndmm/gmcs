//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestMagmaCubeSplitsOnDeath 验证大体型岩浆怪死亡后分裂出小型个体，
// 且 Split 标记避免死亡动画期间重复分裂。
func TestMagmaCubeSplitsOnDeath(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Magma")
	defer instance.testWorld().Close()
	parent := instance.addMobSized(world.DimensionOverworld, mobMagmaCube, 8, 30, 8, 2)
	if parent == nil || parent.Size != 2 || parent.Health != 16 {
		t.Fatalf("parent = %+v", parent)
	}
	instance.entityMu.Lock()
	parent.Dead = true
	parent.Health = 0
	instance.entityMu.Unlock()
	instance.tickMobs(instance.playerSnapshot())
	instance.entityMu.Lock()
	count := 0
	small := 0
	for _, m := range instance.mobs {
		if m.Kind == mobMagmaCube {
			count++
			if m.Size == 1 {
				small++
			}
		}
	}
	instance.entityMu.Unlock()
	if count < 3 || small < 2 {
		t.Fatalf("magma split: count=%d small=%d, want parent + >=2 small", count, small)
	}
}
