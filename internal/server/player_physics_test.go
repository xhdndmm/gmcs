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
	"gmcs/internal/registry"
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

// TestPlayerCrawlingCollisionHeight 验证爬行姿态使用 0.6 高碰撞盒：
// 站立盒子被 1 格净空挡住时，0.6 盒子应能通过，服务端移动校验不能
// 继续按 1.8 拒绝。
func TestPlayerCrawlingCollisionHeight(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	x, y, z := 8.5, 64.0, 8.5
	w.SetBlock(8, 63, 8, world.StoneBlock)
	w.SetBlock(8, 64, 8, world.AirBlock)
	w.SetBlock(8, 65, 8, world.StoneBlock)
	if positionClearHeight(w, x, y, z, 1.8) {
		t.Fatal("1 格净空不应容纳站立碰撞盒")
	}
	if !positionClearHeight(w, x, y, z, 0.6) {
		t.Fatal("1 格净空应容纳爬行碰撞盒")
	}
	session := &session{}
	session.poseState.Store(uint32(playerPoseCrawling + 1))
	if got := session.movementCollisionHeight(w, x, y, z); got != 0.6 {
		t.Fatalf("爬行 collision height = %v, want 0.6", got)
	}
}

// TestPlayerSlowFallingGravity 验证缓降只降低服务端补算重力，不改变
// 普通状态的重力常量。
func TestPlayerSlowFallingGravity(t *testing.T) {
	player := &session{}
	if got := player.playerGravity(); got != playerGravity {
		t.Fatalf("普通重力 = %v, want %v", got, playerGravity)
	}
	player.applyEffect(registry.MobEffectSlowFalling, 200, 0, false)
	if got := player.playerGravity(); got != playerSlowFallingGravity {
		t.Fatalf("缓降重力 = %v, want %v", got, playerSlowFallingGravity)
	}
}

// TestPlayerEyeHeightByPose 验证原版 Avatar 姿态眼睛高度：
// 站立 1.62、潜行 1.27、爬行/游泳/滑翔 0.4。
func TestPlayerEyeHeightByPose(t *testing.T) {
	player := &session{}
	if got := player.eyeHeight(); got != 1.62 {
		t.Fatalf("站立 eye height = %v, want 1.62", got)
	}
	player.poseState.Store(uint32(playerPoseSneaking + 1))
	if got := player.eyeHeight(); got != 1.27 {
		t.Fatalf("潜行 eye height = %v, want 1.27", got)
	}
	for _, pose := range []byte{playerPoseCrawling, playerPoseSwimming, playerPoseFallFlying} {
		player.poseState.Store(uint32(pose + 1))
		if got := player.eyeHeight(); got != 0.4 {
			t.Fatalf("pose %d eye height = %v, want 0.4", pose, got)
		}
	}
}

// TestVehicleCollisionBoxDimensions 验证船/矿车使用原版实体尺寸。
func TestVehicleCollisionBoxDimensions(t *testing.T) {
	boat := vehicleBox(&vehicle{Kind: vehicleBoat, X: 1, Y: 2, Z: 3})
	if boat.MaxX-boat.MinX != 1.375 || boat.MaxY-boat.MinY != 0.5625 {
		t.Fatalf("boat box = %v", boat)
	}
	cart := vehicleBox(&vehicle{Kind: vehicleMinecart, X: 1, Y: 2, Z: 3})
	if math.Abs((cart.MaxX-cart.MinX)-0.98) > 1e-9 || math.Abs((cart.MaxY-cart.MinY)-0.7) > 1e-9 {
		t.Fatalf("minecart box = %v", cart)
	}
}

// TestVehicleHorizontalCollision 验证离开水面/铁轨后的船与矿车仍做水平
// 逐轴碰撞，而不是直接穿过墙体。
func TestVehicleHorizontalCollision(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	for x := 8; x <= 11; x++ {
		w.SetBlock(x, 63, 8, world.StoneBlock)
		w.SetBlock(x, 64, 8, world.AirBlock)
		w.SetBlock(x, 65, 8, world.AirBlock)
	}
	w.SetBlock(10, 64, 8, world.StoneBlock)
	w.SetBlock(10, 65, 8, world.StoneBlock)
	v := &vehicle{ID: 1, Kind: vehicleBoat, Dim: world.DimensionOverworld, X: 8.5, Y: 64, Z: 8.5, VelX: 1}
	instance.entityMu.Lock()
	instance.vehicles = map[int32]*vehicle{v.ID: v}
	instance.entityMu.Unlock()
	instance.tickVehicles(nil)
	if v.X >= 9.5 {
		t.Fatalf("boat passed through wall: x=%v", v.X)
	}
}

// TestFurnaceMinecartFuelAndPush 验证熔炉矿车燃料标签、消耗、推力方向和持久化。
func TestFurnaceMinecartFuelAndPush(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "FurnaceCart")
	defer conn.Close()
	player := findSession(t, instance, "FurnaceCart")
	px, py, pz, _, _ := player.playerPosition()
	v := &vehicle{
		ID: instance.entityIDs.Add(1), Kind: vehicleMinecart, ItemName: "minecraft:furnace_minecart",
		Dim: world.DimensionOverworld, X: px + 2, Y: py, Z: pz,
	}
	instance.entityMu.Lock()
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	instance.vehicles[v.ID] = v
	instance.entityMu.Unlock()
	coal, err := item.FromName("minecraft:coal", 2)
	if err != nil {
		t.Fatal(err)
	}
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, coal)
	if !instance.tryFuelFurnaceMinecart(player, v.ID, 0) {
		t.Fatal("煤未能给熔炉矿车加燃料")
	}
	if v.Fuel != furnaceMinecartFuelTicks {
		t.Fatalf("fuel = %d, want %d", v.Fuel, furnaceMinecartFuelTicks)
	}
	if got := player.inventory.Get(slot); got.Count != 1 {
		t.Fatalf("coal count = %d, want 1", got.Count)
	}
	if v.PushX <= 0 {
		t.Fatalf("push direction = %v/%v, want away from player", v.PushX, v.PushZ)
	}
	beforeX := v.X
	instance.tickVehicles(nil)
	if v.X == beforeX || v.Fuel != furnaceMinecartFuelTicks-1 {
		t.Fatalf("fueled cart did not move/consume: x %v -> %v fuel %d", beforeX, v.X, v.Fuel)
	}
}

// TestPlayerPositionHistoryRollback 验证拒绝移动后可从最近历史位置回滚，
// 而不是只在当前嵌入方块的位置上反复回拉。
func TestPlayerPositionHistoryRollback(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	for x := 8; x <= 10; x++ {
		w.SetBlock(x, 63, 8, world.StoneBlock)
		w.SetBlock(x, 64, 8, world.AirBlock)
		w.SetBlock(x, 65, 8, world.AirBlock)
	}
	player := &session{}
	player.setPlayerPosition(10.5, 64, 8.5, 0, 0)
	w.SetBlock(8, 64, 8, world.StoneBlock)
	player.setPlayerPosition(8.5, 64, 8.5, 0, 0)
	x, y, z, _, _, ok := player.lastClearPosition(w)
	if !ok || x != 10.5 || y != 64 || z != 8.5 {
		t.Fatalf("rollback = (%v,%v,%v), ok=%v; want (10.5,64,8.5)", x, y, z, ok)
	}
}
