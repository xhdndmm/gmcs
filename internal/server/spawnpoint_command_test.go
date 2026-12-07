//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestSpawnpointCommand 验证 /spawnpoint 设置强制重生点（不依赖床/锚），
// 并允许任意维度；坐标按方块底部中心转换。
func TestSpawnpointCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	cfg.Ops = []string{"Spawnpoint"}
	instance, _ := joinServer(t, cfg, "Spawnpoint")
	player := findSession(t, instance, "Spawnpoint")

	instance.handleCommand(player, "/spawnpoint 10 70 -5")
	point, ok := player.bedSpawnSnapshot()
	if !ok || !point.Forced {
		t.Fatalf("重生点未设置: %+v ok=%v", point, ok)
	}
	if point.Dim != world.DimensionOverworld || point.X != 10.5 || point.Y != 70 || point.Z != -4.5 {
		t.Fatalf("重生点 = %+v", point)
	}
	if !instance.validBedSpawn(point) {
		t.Fatal("强制重生点不应依赖床/锚方块")
	}

	// 再次设置会覆盖旧重生点。
	instance.handleCommand(player, "/spawnpoint 1 32 2")
	point, ok = player.bedSpawnSnapshot()
	if !ok || !point.Forced || point.Dim != world.DimensionOverworld {
		t.Fatalf("重生点覆盖失败: %+v", point)
	}
	if record := storedBedSpawn(&point); record == nil || record.Kind != "forced" {
		t.Fatalf("强制重生点持久化记录 = %+v", record)
	}
	// 强制重生点不要求床/锚，维度也不限于主世界。
	nether := bedSpawnPoint{Dim: world.DimensionNether, X: 1, Y: 32, Z: 2, Forced: true}
	if !instance.validBedSpawn(nether) {
		t.Fatal("强制重生点应允许任意维度")
	}

	// 实际死亡重生应使用 forced 点，而不是世界出生点。
	instance.handleCommand(player, "/spawnpoint 10 70 -5")
	player.dead.Store(true)
	instance.respawnPlayer(player)
	x, y, z, _, _ := player.playerPosition()
	if x != 10.5 || y != 70 || z != -4.5 || player.dimensionID() != world.DimensionOverworld {
		t.Fatalf("重生位置 = %.2f,%.2f,%.2f dim=%v", x, y, z, player.dimensionID())
	}
}
