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

func TestNameTagNamesMob(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Namer"}
	instance, conn := joinServer(t, cfg, "Namer")
	defer conn.Close()
	player := findSession(t, instance, "Namer")
	px, py, pz, _, _ := player.playerPosition()
	pig := instance.addMob(world.DimensionOverworld, mobPig, px+1, py, pz)
	if pig == nil {
		t.Fatal("spawn pig failed")
	}
	tag, err := item.FromName("minecraft:name_tag", 1)
	if err != nil {
		t.Fatal(err)
	}
	tag.CustomName = "Bessie"
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, tag)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: pig.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	if pig.CustomName != "Bessie" || !pig.CustomNameVisible {
		t.Fatalf("name tag not applied: %+v", pig)
	}
	if !player.inventory.Get(slot).IsEmpty() {
		t.Fatal("name tag was not consumed")
	}
}
