//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestCaveSpawnFloor 验证洞穴刷怪候选点需要“实体地板 + 两格净空”，
// 并覆盖地表下方的洞穴，而不是只取地表高度。
func TestCaveSpawnFloor(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Caver")
	defer instance.testWorld().Close()

	const x, z, caveY = 3, 3, 20
	w := instance.testWorld()
	// 把这一列做成实心石柱后挖出一个两格高的洞穴，确保扫描到的唯一
	// 合法地板就是 caveY。
	for y := world.WorldMinY; y <= 40; y++ {
		if !w.SetBlock(x, y, z, world.StoneBlock) {
			t.Fatalf("SetBlock stone at y=%d failed", y)
		}
	}
	for y := caveY; y <= caveY+1; y++ {
		if !w.SetBlock(x, y, z, world.AirBlock) {
			t.Fatalf("SetBlock air at y=%d failed", y)
		}
	}
	for attempt := 0; attempt < 8; attempt++ {
		y, ok := instance.caveSpawnFloor(w, x, z)
		if !ok || y != caveY {
			t.Fatalf("caveSpawnFloor = (%d, %v), want (%d, true)", y, ok, caveY)
		}
	}
}
