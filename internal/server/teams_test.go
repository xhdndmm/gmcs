//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func TestTeamCommandsAndFriendlyFire(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Leader"}
	instance, conn := joinServer(t, cfg, "Leader")
	defer conn.Close()
	leader := findSession(t, instance, "Leader")

	victim := &session{name: "Victim", entityID: 9102}
	setSessionWriter(victim, protocol.NewStreamWriter(io.Discard, nopCipherStream{}))
	victim.stateMu.Lock()
	victim.health = 20
	victim.food = 20
	victim.saturation = 5
	victim.stateMu.Unlock()
	uuid := [16]byte{0x91, 0x02}
	instance.mu.Lock()
	instance.players[uuid] = victim
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	t.Cleanup(func() {
		instance.mu.Lock()
		delete(instance.players, uuid)
		instance.publishPlayersSnapshotLocked()
		instance.mu.Unlock()
	})

	instance.handleCommand(leader, "/team add red Red")
	instance.scoreboardMu.Lock()
	team := instance.teams["red"]
	if team == nil || team.display != "Red" {
		instance.scoreboardMu.Unlock()
		t.Fatalf("team not created: %+v", team)
	}
	instance.scoreboardMu.Unlock()

	instance.handleCommand(leader, "/team join red Leader Victim")
	instance.scoreboardMu.Lock()
	_, leaderIn := instance.teams["red"].members["Leader"]
	_, victimIn := instance.teams["red"].members["Victim"]
	instance.scoreboardMu.Unlock()
	if !leaderIn || !victimIn {
		t.Fatalf("team members = %+v", instance.teams["red"].members)
	}

	instance.handleCommand(leader, "/team modify red color red")
	instance.handleCommand(leader, "/team modify red friendlyFire false")
	instance.scoreboardMu.Lock()
	color := instance.teams["red"].color
	options := instance.teams["red"].options
	instance.scoreboardMu.Unlock()
	if color != 12 {
		t.Fatalf("team color = %d, want 12", color)
	}
	if options&protocol.TeamOptionFriendlyFire != 0 {
		t.Fatal("friendly fire option was not cleared")
	}
	if instance.damagePlayer(victim, 1, "Leader", leader.entityID, instance.playerAttackDamageTypeID, nil) {
		t.Fatal("same-team damage was not blocked")
	}
	instance.handleCommand(leader, "/team modify red friendlyFire true")
	if !instance.damagePlayer(victim, 1, "Leader", leader.entityID, instance.playerAttackDamageTypeID, nil) {
		t.Fatal("same-team damage was blocked after enabling friendlyFire")
	}
	victim.stateMu.Lock()
	health := victim.health
	victim.stateMu.Unlock()
	if health != 19 {
		t.Fatalf("victim health = %v, want 19", health)
	}

	instance.handleCommand(leader, "/team list red")
	instance.handleCommand(leader, "/team leave Victim")
	instance.scoreboardMu.Lock()
	_, victimIn = instance.teams["red"].members["Victim"]
	instance.scoreboardMu.Unlock()
	if victimIn {
		t.Fatal("Victim was not removed from team")
	}
	instance.handleCommand(leader, "/team remove red")
	instance.scoreboardMu.Lock()
	_, exists := instance.teams["red"]
	instance.scoreboardMu.Unlock()
	if exists {
		t.Fatal("team was not removed")
	}
}

func TestTeamCommandRejectsDuplicate(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.Ops = []string{"Captain"}
	instance, conn := joinServer(t, cfg, "Captain")
	defer conn.Close()
	player := findSession(t, instance, "Captain")
	instance.handleCommand(player, "/team add blue Blue")
	instance.handleCommand(player, "/team add blue Blue")
	instance.scoreboardMu.Lock()
	team := instance.teams["blue"]
	instance.scoreboardMu.Unlock()
	if team == nil || !strings.EqualFold(team.display, "Blue") {
		t.Fatalf("team = %+v", team)
	}
}
