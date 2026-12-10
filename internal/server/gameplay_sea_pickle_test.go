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

// 海泡菜骨粉测试：waterlogged 海泡菜 pickles 1→2，最多 4。

// TestSeaPickleBoneMealIncreasesCount 验证骨粉增加一枚并消耗骨粉。
func TestSeaPickleBoneMealIncreasesCount(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PickleMeal")
	player := findSession(t, instance, "PickleMeal")
	x, y, z := spawnAreaBlock(t, instance, 2, 0)
	w := instance.testWorld()
	pickle, ok := seaPickleState(1, true)
	if !ok || !w.SetBlock(x, y, z, pickle) {
		t.Fatal("无法放置海泡菜")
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
	pickles, waterlogged, ok := seaPickleInfo(w.BlockAt(x, y, z))
	if !ok || pickles != 2 || !waterlogged {
		t.Fatalf("骨粉后 = pickles %d waterlogged %v ok=%v, want 2/true", pickles, waterlogged, ok)
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("骨粉未被消耗：%+v", got)
	}
}

// TestSeaPickleBoneMealCapsAtFour 验证 4 枚后不再增加/消耗。
func TestSeaPickleBoneMealCapsAtFour(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PickleCap")
	x, y, z := spawnAreaBlock(t, instance, 2, 0)
	w := instance.testWorld()
	pickle, _ := seaPickleState(4, true)
	w.SetBlock(x, y, z, pickle)
	if instance.applySeaPickleBoneMeal(w, world.DimensionOverworld, [3]int{x, y, z}, pickle) {
		t.Fatal("4 枚海泡菜仍可使用骨粉")
	}
	if got := w.BlockAt(x, y, z); got != pickle {
		t.Fatalf("4 枚海泡菜状态被改动：%d", got)
	}
	if name, _ := registry.BlockNameByState(w.BlockAt(x, y, z)); name == "" {
		t.Fatal("海泡菜状态损坏")
	}
}
