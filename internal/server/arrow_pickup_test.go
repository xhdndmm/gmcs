//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestArrowHitBlockDropsPickup 验证命中方块的箭会变成可拾取掉落物。
func TestArrowHitBlockDropsPickup(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "ArrowPickup")
	defer instance.testWorld().Close()
	player := findSession(t, instance, "ArrowPickup")
	x, y, z, _, _ := player.playerPosition()
	w := instance.testWorld()
	bx, by, bz := int(x), int(y)-1, int(z)
	w.SetBlock(bx, by, bz, world.StoneBlock)
	instance.spawnArrow(world.DimensionOverworld, x, float64(by+1)+0.2, z, 0, -1, 0, 1, player.entityID, 0, false, 0)
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	items := len(instance.items)
	instance.entityMu.Unlock()
	if items == 0 {
		t.Fatal("arrow should drop as an item after hitting a block")
	}
}
