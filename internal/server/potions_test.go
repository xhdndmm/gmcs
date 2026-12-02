//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// TestSplashPotionAppliesAreaEffect 验证投掷喷溅药水：物品被消耗、
// 投射物碎裂后对半径内投掷者施加药水效果。
func TestSplashPotionAppliesAreaEffect(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Thrower")
	player := findSession(t, instance, "Thrower")

	splashID, err := registry.ItemID("minecraft:splash_potion")
	if err != nil {
		t.Fatal(err)
	}
	stack := item.Stack{ItemID: splashID, Count: 1, PotionID: registry.PotionHarming + 1}
	if instance.splashPotionTypeID == 0 {
		t.Fatal("splash potion entity type missing")
	}
	player.inventory.Set(item.SlotHotbarStart, stack)
	// 朝正下方投掷，几 tick 后就会命中脚下的地面。
	x, y, z, _, _ := player.playerPosition()
	player.setPlayerPosition(x, y, z, 0, 90)
	sendUseItem(t, conn)
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	if got := player.inventory.Get(item.SlotHotbarStart); !got.IsEmpty() {
		t.Fatalf("splash potion should be consumed, got count=%d", got.Count)
	}
	for i := 0; i < 20; i++ {
		instance.tick()
	}
	if health, _, _ := player.healthStatus(); health >= maxPlayerHealth {
		t.Fatalf("harming splash should reduce health, got %v", health)
	}
}
