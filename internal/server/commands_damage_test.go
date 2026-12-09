//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
)

func TestDamageCommandPlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Damager"}
	instance, conn := joinServer(t, cfg, "Damager")
	defer conn.Close()
	player := findSession(t, instance, "Damager")
	before, _, _ := player.healthStatus()
	instance.handleCommand(player, "/damage @s 4")
	after, _, _ := player.healthStatus()
	if after >= before {
		t.Fatalf("damage did not reduce health: %v -> %v", before, after)
	}
	player.stateMu.Lock()
	player.lastHurt = time.Time{}
	player.stateMu.Unlock()
	instance.handleCommand(player, "/damage @s 4 at ~ ~ ~")
	afterAt, _, _ := player.healthStatus()
	if afterAt >= after {
		t.Fatalf("damage at did not reduce health: %v -> %v", after, afterAt)
	}
}
