//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

func TestServerGravityFallsIdlePlayer(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "survival"
	instance, conn := joinServer(t, cfg, "Gravity")
	player := findSession(t, instance, "Gravity")
	processBarrier(t, conn)
	x, _, z := instance.spawnPositionFor(world.DimensionOverworld)
	w := instance.testWorld()
	// 清出玩家头顶的方块，确保是真正的空中下落。
	baseY := w.SurfaceY(int(math.Floor(x)), int(math.Floor(z))) + 1
	for dy := 0; dy < 8; dy++ {
		w.SetBlock(int(math.Floor(x)), baseY+dy, int(math.Floor(z)), world.AirBlock)
	}
	player.setPlayerPosition(x, float64(baseY+5), z, 0, 0)
	player.airborne.Store(true)
	player.physicsMu.Lock()
	player.lastPhysicsMove = time.Time{}
	player.verticalVelocity = 0
	player.physicsMu.Unlock()
	runTicks(instance, 3)
	if _, gotY, _, _, _ := player.playerPosition(); gotY >= float64(baseY+5) {
		t.Fatalf("服务端重力未推进：y = %v, start = %v", gotY, baseY+5)
	}
}
