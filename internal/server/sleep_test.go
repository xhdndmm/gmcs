//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
)

// TestBedSleepSkipsNight 验证夜间入睡后在所有玩家入睡满 100 tick 时跳到清晨。
func TestBedSleepSkipsNight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "SleeperNight")
	defer instance.testWorld().Close()
	player := findSession(t, instance, "SleeperNight")
	instance.worldAge.Store(worldNightStart)
	player.setSleeping(true)
	players := instance.playerSnapshot()
	for i := 0; i < sleepNightTicks; i++ {
		instance.tickSleep(players)
	}
	if instance.isNight() {
		t.Fatal("night should be skipped after sleeping")
	}
	if player.isSleeping() {
		t.Fatal("player should wake after night skip")
	}
}
