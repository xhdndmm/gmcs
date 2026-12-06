//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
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

func TestTeleportConfirmationTracking(t *testing.T) {
	session := &session{}
	session.noteTeleport(7)
	if !session.teleportAwaitingConfirmation() {
		t.Fatal("发送传送后应处于待确认状态")
	}
	if session.confirmTeleport(8) {
		t.Fatal("错误传送 ID 不应清除待确认状态")
	}
	if !session.confirmTeleport(7) {
		t.Fatal("当前传送 ID 应确认成功")
	}
	if session.teleportAwaitingConfirmation() {
		t.Fatal("确认后仍处于待确认状态")
	}
}

func TestElytraGlidingActivation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Glider")
	defer conn.Close()
	player := findSession(t, instance, "Glider")
	elytra, err := item.FromName("minecraft:elytra", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotChest, elytra)
	// 先发一个包让读循环刷新装备快照，再在腾空状态按跳跃。
	sendPlayerInput(t, conn, 0)
	waitFor(t, func() bool { return player.wearingElytra() }, "装备快照未刷新")
	player.airborne.Store(true)
	sendPlayerInput(t, conn, protocol.PlayerInputJump)
	waitFor(t, func() bool { return player.elytraGliding.Load() }, "跳跃输入未启动鞘翅滑翔")
}

func TestElytraKineticLandingDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "GlideImpact")
	defer conn.Close()
	player := findSession(t, instance, "GlideImpact")
	x, y, z, _, _ := player.playerPosition()
	w := instance.testWorld()
	gy := int(y) - 1
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			w.SetBlock(int(x)+dx, gy, int(z)+dz, world.StoneBlock)
		}
	}
	player.setPlayerPosition(x, float64(gy+1), z, 0, 0)
	player.elytraGliding.Store(true)
	player.physicsMu.Lock()
	player.verticalVelocity = -2
	player.physicsMu.Unlock()
	before, _, _ := player.healthStatus()
	player.updateFallState(w, x, float64(gy+1), z)
	after, _, _ := player.healthStatus()
	if after >= before {
		t.Fatalf("kinetic landing health = %v -> %v, want damage", before, after)
	}
}

func TestPlayerPoseRefresh(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PoseRefresh")
	defer conn.Close()
	player := findSession(t, instance, "PoseRefresh")
	x, y, z, _, _ := player.playerPosition()
	w := instance.testWorld()
	w.SetBlock(int(x), int(y), int(z), world.WaterBlock)
	player.setPlayerPosition(x, y, z, 0, 0)
	instance.refreshPlayerPose(player)
	if got := byte(player.poseState.Load() - 1); got != playerPoseSwimming {
		t.Fatalf("water pose = %d, want swimming", got)
	}
	player.elytraGliding.Store(true)
	instance.refreshPlayerPose(player)
	if got := byte(player.poseState.Load() - 1); got != playerPoseFallFlying {
		t.Fatalf("gliding pose = %d, want fall_flying", got)
	}
}
