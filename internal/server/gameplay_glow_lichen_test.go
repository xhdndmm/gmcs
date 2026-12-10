//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 发光地衣骨粉测试：对地衣使用骨粉会在附近空气方块上新增地衣，并消耗 1 个骨粉。

// TestGlowLichenBoneMealSpreads 验证地衣在石面上扩散。
func TestGlowLichenBoneMealSpreads(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "LichenMeal")
	player := findSession(t, instance, "LichenMeal")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(spawnX), int(spawnY), int(spawnZ)
	w := instance.testWorld()
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			w.SetBlock(x+dx, y-1, z+dz, world.StoneBlock)
			for dy := 0; dy <= 3; dy++ {
				w.SetBlock(x+dx, y+dy, z+dz, world.AirBlock)
			}
		}
	}
	lichen, ok := glowLichenStateForFace("down")
	if !ok || !w.SetBlock(x, y, z, lichen) {
		t.Fatal("无法放置发光地衣")
	}
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, 90, 45)
	boneMeal, err := item.FromName("minecraft:bone_meal", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, boneMeal)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	count := 0
	for dx := -3; dx <= 3; dx++ {
		for dy := -3; dy <= 3; dy++ {
			for dz := -3; dz <= 3; dz++ {
				if name, _ := registry.BlockNameByState(w.BlockAt(x+dx, y+dy, z+dz)); name == "minecraft:glow_lichen" {
					count++
				}
			}
		}
	}
	if count <= 1 {
		t.Fatalf("骨粉后发光地衣数量 = %d, want > 1", count)
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("骨粉未被消耗：%+v", got)
	}
}
