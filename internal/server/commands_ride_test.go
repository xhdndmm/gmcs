//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestRideCommandMountDismount(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Rider"}
	instance, conn := joinServer(t, cfg, "Rider")
	defer conn.Close()
	player := findSession(t, instance, "Rider")
	x, y, z, _, _ := player.playerPosition()
	pig := instance.addMob(world.DimensionOverworld, mobPig, x+1, y, z)
	if pig == nil {
		t.Fatal("spawn pig failed")
	}
	instance.handleCommand(player, "/ride Rider mount @e[type=minecraft:pig]")
	if pig.Passenger != player || player.mountedVehicle.Load() == 0 {
		t.Fatal("ride mount did not attach player")
	}
	instance.handleCommand(player, "/ride Rider dismount")
	if pig.Passenger != nil || player.mountedVehicle.Load() != 0 {
		t.Fatal("ride dismount did not detach player")
	}
}
