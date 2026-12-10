//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 鸣骇者注视冻结测试：玩家看向鸣骇者时它不移动/攻击；不看向时会接近。

// creakingArena 清出一块平地并生成鸣骇者。
func creakingArena(t *testing.T, name string) (*Server, *session, *mob) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	flattenTestArea(instance, int(x), int(y), int(z), 6)
	player.setPlayerPosition(x, y, z, 0, 0)
	creaking := instance.addMob(world.DimensionOverworld, mobCreaking, x, y, z+3)
	if creaking == nil {
		t.Fatal("生成鸣骇者失败")
	}
	return instance, player, creaking
}

// TestCreakingFrozenWhenWatched 验证注视时位置和玩家生命不变。
func TestCreakingFrozenWhenWatched(t *testing.T) {
	instance, player, creaking := creakingArena(t, "CreakWatch")
	beforeX, beforeZ := creaking.X, creaking.Z
	beforeHealth, _, _ := player.healthStatus()
	for i := 0; i < 40; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	afterX, afterZ := creaking.X, creaking.Z
	instance.entityMu.Unlock()
	if math.Abs(afterX-beforeX) > 1e-9 || math.Abs(afterZ-beforeZ) > 1e-9 {
		t.Fatalf("被注视的鸣骇者移动了：(%.3f,%.3f) → (%.3f,%.3f)", beforeX, beforeZ, afterX, afterZ)
	}
	if health, _, _ := player.healthStatus(); health != beforeHealth {
		t.Fatalf("被注视的鸣骇者仍攻击了玩家：%v → %v", beforeHealth, health)
	}
}

// TestCreakingMovesWhenNotWatched 验证背对时鸣骇者会接近。
func TestCreakingMovesWhenNotWatched(t *testing.T) {
	instance, player, creaking := creakingArena(t, "CreakAway")
	player.setPlayerPosition(creaking.X, creaking.Y, creaking.Z-3, 180, 0)
	beforeX, beforeZ := creaking.X, creaking.Z
	for i := 0; i < 40; i++ {
		instance.tick()
	}
	instance.entityMu.Lock()
	afterX, afterZ := creaking.X, creaking.Z
	instance.entityMu.Unlock()
	if math.Abs(afterX-beforeX) < 0.01 && math.Abs(afterZ-beforeZ) < 0.01 {
		t.Fatal("未被注视的鸣骇者没有移动")
	}
}
