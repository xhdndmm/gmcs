//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestExplosionDropsBlocks 验证爆炸销毁方块时会按概率掉落方块物品。
// 使用 power=1 使 1/power 掉落概率为 1，避免随机测试。
func TestExplosionDropsBlocks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BoomDrops")
	defer instance.testWorld().Close()
	w := instance.testWorld()
	const x, y, z = 8, 30, 8
	if !w.SetBlock(x, y, z, world.StoneBlock) {
		t.Fatal("failed to place stone")
	}
	instance.explode(world.DimensionOverworld, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, "TNT")
	instance.entityMu.Lock()
	items := len(instance.items)
	instance.entityMu.Unlock()
	if items == 0 {
		t.Fatal("explosion should drop the destroyed stone block")
	}
}
