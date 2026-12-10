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
)

// 水瓶/喷溅水瓶熄灭营火测试：营火变未点燃，水瓶留下玻璃瓶、喷溅水瓶消耗。

// campfireWaterArena 放置点燃的营火并把玩家放到交互距离。
func campfireWaterArena(t *testing.T, name string) (*Server, *session, int, int, int, uint16) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z := spawnAreaBlock(t, instance, 2, 0)
	w := instance.testWorld()
	lit, ok := registry.BlockStateIDs["minecraft:campfire"]
	if !ok || !w.SetBlock(x, y, z, lit) {
		t.Fatal("无法放置营火")
	}
	player.setPlayerPosition(float64(x)+1.5, float64(y), float64(z)+0.5, 90, 45)
	return instance, player, x, y, z, lit
}

// TestWaterBottleExtinguishesCampfire 验证水瓶熄灭并留下玻璃瓶。
func TestWaterBottleExtinguishesCampfire(t *testing.T) {
	instance, player, x, y, z, _ := campfireWaterArena(t, "CampWater")
	bottle, err := item.FromName("minecraft:potion", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, bottle)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	if campfireLitOf(instance.testWorld().BlockAt(x, y, z)) {
		t.Fatal("水瓶没有熄灭营火")
	}
	if name, _ := registry.ItemName(player.inventory.Get(slot).ItemID); name != "minecraft:glass_bottle" {
		t.Fatalf("熄灭后槽位 = %s, want glass_bottle", name)
	}
}

// TestSplashWaterBottleExtinguishesCampfire 验证喷溅水瓶熄灭并消耗。
func TestSplashWaterBottleExtinguishesCampfire(t *testing.T) {
	instance, player, x, y, z, _ := campfireWaterArena(t, "CampSplash")
	splash, err := item.FromName("minecraft:splash_potion", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, splash)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: 1,
	})
	if campfireLitOf(instance.testWorld().BlockAt(x, y, z)) {
		t.Fatal("喷溅水瓶没有熄灭营火")
	}
	if got := player.inventory.Get(slot); !got.IsEmpty() {
		t.Fatalf("喷溅水瓶未被消耗：%+v", got)
	}
}
