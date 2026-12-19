//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
)

// 弩发射烟花火箭测试：无箭时消耗栏内烟花，生成 Firework 投射物。

// TestCrossbowFiresFireworkRocket 验证烟花弹药路径。
func TestCrossbowFiresFireworkRocket(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CrossbowFW")
	player := findSession(t, instance, "CrossbowFW")
	if !instance.arrowsEnabled || instance.fireworkRocketTypeID == 0 {
		t.Skip("箭矢/烟花实体不可用")
	}
	crossbow, err := item.FromName("minecraft:crossbow", 1)
	if err != nil {
		t.Fatal(err)
	}
	firework, err := item.FromName("minecraft:firework_rocket", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, crossbow)
	player.inventory.Set(item.SlotHotbarStart+1, firework)
	player.crossbowSlot = slot
	player.crossbowItemID = crossbow.ItemID
	player.crossbowStart = time.Now().Add(-2 * time.Second)
	player.setPlayerPosition(0.5, 70, 0.5, 0, 0)

	instance.loadPlayerCrossbow(player)
	if got := player.inventory.Get(item.SlotHotbarStart + 1); !got.IsEmpty() {
		t.Fatalf("装填烟花后未被消耗：%+v", got)
	}
	instance.firePlayerCrossbow(player, slot)

	instance.entityMu.Lock()
	found := false
	for _, arrow := range instance.arrows {
		if arrow.Firework && arrow.TypeID == instance.fireworkRocketTypeID {
			found = true
			break
		}
	}
	instance.entityMu.Unlock()
	if !found {
		t.Fatal("弩没有发射烟花火箭投射物")
	}
	if got := player.inventory.Get(item.SlotHotbarStart + 1); !got.IsEmpty() {
		t.Fatalf("烟花未被消耗：%+v", got)
	}
}
