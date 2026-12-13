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

// TestBowCriticalDamage 验证满蓄力箭伤害为 1.5 倍（原版暴击箭只要求
// 满蓄力，不要求射手下落；下落不构成暴击的对照见 F29 残差测试）。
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
