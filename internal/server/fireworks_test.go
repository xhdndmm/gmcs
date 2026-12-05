//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
)

// TestFireworkRocketUseAndExplode 验证烟花火箭物品生成实体并在寿命后消失。
func TestFireworkRocketUseAndExplode(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	if instance.fireworkRocketTypeID == 0 {
		t.Skip("firework_rocket entity type missing")
	}
	player := &session{server: instance, name: "Firework", writer: io.Discard}
	player.setPlayerPosition(8, 100, 8, 0, 0)
	rocket, _ := item.FromName("minecraft:firework_rocket", 2)
	player.inventory.Set(player.selectedHotbarSlot(), rocket)
	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	var projectile *arrowEntity
	for _, a := range instance.arrows {
		if a.Firework {
			projectile = a
		}
	}
	instance.entityMu.Unlock()
	if projectile == nil {
		t.Fatal("firework rocket entity was not spawned")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 1 {
		t.Fatalf("rocket count = %d, want 1", got)
	}
	for i := 0; i < 40; i++ {
		instance.tickArrows(instance.playerSnapshot())
	}
	instance.entityMu.Lock()
	_, exists := instance.arrows[projectile.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("firework rocket did not expire")
	}
}
