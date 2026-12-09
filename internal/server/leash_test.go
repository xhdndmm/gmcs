//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestLeadAttachPullDetach(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Leash"}
	instance, conn := joinServer(t, cfg, "Leash")
	defer conn.Close()
	player := findSession(t, instance, "Leash")
	px, py, pz, _, _ := player.playerPosition()
	pig := instance.addMob(world.DimensionOverworld, mobPig, px+1, py, pz)
	if pig == nil {
		t.Fatal("spawn pig failed")
	}
	lead, err := item.FromName("minecraft:lead", 1)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, lead)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: pig.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if pig.LeashHolder != player.uuid || pig.LeashHolderID != player.entityID {
		t.Fatalf("lead not attached: %+v", pig)
	}
	if !player.inventory.Get(slot).IsEmpty() {
		t.Fatal("lead was not consumed")
	}
	// 拉开 10 格后牵引应把生物朝玩家方向拉动。
	player.setPlayerPosition(px+10, py, pz, 0, 0)
	before := pig.X
	instance.tickLeashes([]*session{player})
	if pig.X <= before {
		t.Fatalf("leash did not pull mob: %v -> %v", before, pig.X)
	}
	// 再给一根绳子并右键解除（右键距离仍是 6 格交互范围）。
	player.setPlayerPosition(pig.X, pig.Y, pig.Z, 0, 0)
	player.inventory.Set(slot, lead)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: pig.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if pig.LeashHolder != ([16]byte{}) || pig.LeashHolderID != 0 {
		t.Fatalf("lead not detached: %+v", pig)
	}
}
