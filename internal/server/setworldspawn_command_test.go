//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestSetWorldSpawnCommand 验证 /setworldspawn 设置当前维度出生点、影响
// spawnPositionFor，并持久化到 level.json 后在新的 Server 上恢复。
func TestSetWorldSpawnCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"SpawnAdmin"}
	instance, _ := joinServer(t, cfg, "SpawnAdmin")
	player := findSession(t, instance, "SpawnAdmin")

	instance.handleCommand(player, "/setworldspawn 20 70 -10")
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	if x != 20.5 || y != 70 || z != -9.5 {
		t.Fatalf("世界出生点 = %.1f,%.1f,%.1f", x, y, z)
	}
	if err := instance.saveLevelState(); err != nil {
		t.Fatal(err)
	}
	content, err := os.ReadFile(filepath.Join(cfg.WorldDir, levelFileName))
	if err != nil {
		t.Fatal(err)
	}
	var state levelState
	if err := json.Unmarshal(content, &state); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, spawn := range state.Spawns {
		if spawn.Dimension == "minecraft:overworld" && spawn.X == 20.5 && spawn.Y == 70 && spawn.Z == -9.5 {
			found = true
		}
	}
	if !found {
		t.Fatalf("level.json 未保存出生点: %+v", state.Spawns)
	}

	// 新的 Server 加载 level.json 后应直接使用持久化出生点。
	reloaded := &Server{config: cfg}
	if err := reloaded.loadLevelState(); err != nil {
		t.Fatal(err)
	}
	x, y, z = reloaded.spawnPositionFor(world.DimensionOverworld)
	if x != 20.5 || y != 70 || z != -9.5 {
		t.Fatalf("恢复后的世界出生点 = %.1f,%.1f,%.1f", x, y, z)
	}
}
