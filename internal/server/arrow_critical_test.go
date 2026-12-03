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

// TestBowCriticalDamage 验证下落状态射出的满蓄力箭伤害为 1.5 倍。
func TestBowCriticalDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Crit")
	player := findSession(t, instance, "Crit")
	bow, _ := item.FromName("minecraft:bow", 1)
	arrow, _ := item.FromName("minecraft:arrow", 1)
	player.inventory.Set(item.SlotHotbarStart, bow)
	player.inventory.Set(item.SlotHotbarStart+1, arrow)
	player.bowCharging = true
	player.bowSlot = item.SlotHotbarStart
	player.bowItemID = bow.ItemID
	player.bowStart = time.Now().Add(-2 * time.Second)
	player.airborne.Store(true)
	instance.firePlayerBow(player)
	instance.entityMu.Lock()
	var got *arrowEntity
	for _, a := range instance.arrows {
		got = a
	}
	instance.entityMu.Unlock()
	if got == nil {
		t.Fatal("arrow not spawned")
	}
	if got.Damage != 9 {
		t.Fatalf("critical damage = %v, want 9", got.Damage)
	}
}
