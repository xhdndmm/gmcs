//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
)

// TestStatsLeaveGamePersistsOnDisconnect 验证玩家断开时会累加 custom_stat
// leave_game 并写入 players.json 的 stats 列表。
func TestStatsLeaveGamePersistsOnDisconnect(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "LeaveStat")
	player := findSession(t, instance, "LeaveStat")
	uuid := player.uuid
	_ = conn.Close()
	waitPlayerOffline(t, instance, uuid)
	record := readSavedPlayer(t, cfg.WorldDir, uuid)
	found := false
	for _, stat := range record.Stats {
		if stat.Category == "custom" && stat.Stat == "minecraft:leave_game" && stat.Value >= 1 {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("players.json 缺少 leave_game 统计：%+v", record.Stats)
	}
}
