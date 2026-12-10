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

// 苔藓块骨粉测试：周围石头类方块转为苔藓，骨粉消耗 1 个。

// TestMossBoneMealReplacesStone 验证苔藓扩散。
func TestMossBoneMealReplacesStone(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "MossMeal")
	player := findSession(t, instance, "MossMeal")
	x, y, z := spawnAreaBlock(t, instance, 2, 0)
	w := instance.testWorld()
	moss, ok := registry.BlockStateIDs["minecraft:moss_block"]
	if !ok || !w.SetBlock(x, y, z, moss) {
		t.Fatal("无法放置苔藓块")
	}
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				w.SetBlock(x+dx, y+dy, z+dz, world.StoneBlock)
			}
		}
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
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if name, _ := registry.BlockNameByState(w.BlockAt(x+dx, y+dy, z+dz)); name == "minecraft:moss_block" {
					count++
				}
			}
		}
	}
	if count <= 1 {
		t.Fatalf("骨粉后苔藓数量 = %d, want > 1", count)
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("骨粉未被消耗：%+v", got)
	}
}
