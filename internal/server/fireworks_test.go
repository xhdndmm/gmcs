//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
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

func TestElytraFireworkBoostSpawnsAttachedRocket(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	player := &session{server: instance, name: "Glider", writer: io.Discard, entityID: 42}
	player.setPlayerPosition(8, 100, 8, 0, 0)
	player.elytraGliding.Store(true)
	// 用一个记录 writer 检查 Entity Velocity 包。
	var buf bytes.Buffer
	setSessionWriter(player, &buf)
	rocket, _ := item.FromName("minecraft:firework_rocket", 1)
	player.inventory.Set(player.selectedHotbarSlot(), rocket)
	instance.handleUseItem(player, 0)
	instance.entityMu.Lock()
	var rocketEntity *arrowEntity
	for _, a := range instance.arrows {
		if a.Firework {
			rocketEntity = a
		}
	}
	instance.entityMu.Unlock()
	if rocketEntity == nil {
		t.Fatal("gliding firework did not spawn attached rocket entity")
	}
	if rocketEntity.FireworkAttachedPlayerID != player.entityID {
		t.Fatalf("attached rocket player id = %d, want %d", rocketEntity.FireworkAttachedPlayerID, player.entityID)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 0 {
		t.Fatalf("rocket count = %d, want 0", got)
	}
	if buf.Len() == 0 {
		t.Fatal("gliding firework did not send velocity")
	}
	// 挂载火箭随玩家位置移动，且不会因自身重力掉队。
	player.setPlayerPosition(12, 105, 8, 0, 0)
	for i := 0; i < 3; i++ {
		instance.tickArrows([]*session{player})
	}
	instance.entityMu.Lock()
	gotX, gotY, gotZ := rocketEntity.X, rocketEntity.Y, rocketEntity.Z
	instance.entityMu.Unlock()
	if gotX != 12 || gotY != 105.5 || gotZ != 8 {
		t.Fatalf("attached rocket pos = (%v,%v,%v), want (12,105.5,8)", gotX, gotY, gotZ)
	}
	// 结束滑翔后挂载火箭立即失效移除。
	player.elytraGliding.Store(false)
	instance.tickArrows([]*session{player})
	instance.entityMu.Lock()
	_, still := instance.arrows[rocketEntity.ID]
	instance.entityMu.Unlock()
	if still {
		t.Fatal("attached rocket should be removed when gliding stops")
	}
}
