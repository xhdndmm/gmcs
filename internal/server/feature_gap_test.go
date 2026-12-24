//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func TestPlayerHeadDropCarriesProfileComponent(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.testWorld().Close()
	player := &session{
		server: instance, name: "SkinUser", entityID: 99,
		profileProperties: []protocol.GameProfileProperty{
			{Name: "textures", Value: "skin-value", Signature: "sig", Signed: true},
		},
	}
	player.uuid[0] = 0xAB
	instance.spawnPlayerHead(world.DimensionOverworld, 8, 64, 8, player)
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	for _, drop := range instance.items {
		profile, present, ok := drop.Stack.PlayerProfile()
		if !present || !ok {
			continue
		}
		if profile.Name != "SkinUser" || profile.UUID != player.uuid ||
			len(profile.Properties) != 1 || profile.Properties[0].Value != "skin-value" ||
			profile.Properties[0].Signature != "sig" {
			t.Fatalf("dropped head profile = %+v", profile)
		}
		return
	}
	t.Fatal("player head drop with profile component not found")
}

func TestPiglinHuntBroadcastsGroupAndBabyRidesHoglin(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	defer w.Close()
	const x, y, z = 8.5, 65.0, 8.5
	first := instance.addMob(world.DimensionOverworld, mobPiglin, x, y, z)
	second := instance.addMob(world.DimensionOverworld, mobPiglin, x+3, y, z)
	hoglin := instance.addMob(world.DimensionOverworld, mobHoglin, x+5, y, z)
	if first == nil || second == nil || hoglin == nil {
		t.Fatal("failed to spawn piglin/hoglin")
	}
	instance.entityMu.Lock()
	first.Baby, second.Baby, hoglin.Baby = false, false, false
	first.PiglinHuntCooldown = 0
	second.PiglinHuntCooldown = 0
	first.PiglinHuntTargetID = 0
	second.PiglinHuntTargetID = 0
	_ = instance.nearestPiglinHuntPreyLocked(first)
	gotTarget, gotCooldown := second.PiglinHuntTargetID, second.PiglinHuntCooldown
	instance.entityMu.Unlock()
	if gotTarget != hoglin.ID || gotCooldown < 600 || gotCooldown > 2400 {
		t.Fatalf("group hunt target/cooldown = %d/%d, want %d in [600,2400]", gotTarget, gotCooldown, hoglin.ID)
	}

	babyPiglin := instance.addMob(world.DimensionOverworld, mobPiglin, x, y, z+1)
	babyHoglin := instance.addMob(world.DimensionOverworld, mobHoglin, x, y, z+2)
	if babyPiglin == nil || babyHoglin == nil {
		t.Fatal("failed to spawn baby piglin/hoglin")
	}
	instance.entityMu.Lock()
	babyPiglin.Baby = true
	babyHoglin.Baby = true
	babyPiglin.PiglinRideCooldown = 0
	babyPiglin.X, babyPiglin.Y, babyPiglin.Z = x, y, z+1
	babyHoglin.X, babyHoglin.Y, babyHoglin.Z = x, y, z+1.5
	handled, _ := instance.tickPiglinBabyRide(w, babyPiglin)
	rideID := babyPiglin.PiglinRideHoglinID
	instance.entityMu.Unlock()
	if !handled || rideID != babyHoglin.ID {
		t.Fatalf("baby ride handled=%v target=%d, want true/%d", handled, rideID, babyHoglin.ID)
	}
}
