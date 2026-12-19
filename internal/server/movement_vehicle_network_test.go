//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// encodeServerboundMoveVehicle 编码带 OnGround 字段的 Serverbound Move Vehicle。
func encodeServerboundMoveVehicle(x, y, z float64, yaw, pitch float32, onGround bool) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDMoveVehicle)
	packet = protocol.AppendFloat64(packet, x)
	packet = protocol.AppendFloat64(packet, y)
	packet = protocol.AppendFloat64(packet, z)
	packet = protocol.AppendFloat32(packet, yaw)
	packet = protocol.AppendFloat32(packet, pitch)
	return protocol.AppendBool(packet, onGround)
}

func sendServerboundMoveVehicle(t *testing.T, conn net.Conn, x, y, z float64, yaw, pitch float32, onGround bool) {
	t.Helper()
	if err := protocol.WritePacketWithCompression(conn,
		encodeServerboundMoveVehicle(x, y, z, yaw, pitch, onGround), compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestF26VehicleMoveNetworkBoatAndValidation 验证经真实网络包驱动的船只
// Move Vehicle：合法包更新船与乘客座位，三维超距包被拒绝并回拉，且骑乘
// 期间不能被第二个载具/坐骑抢占（骑乘互斥）。
func TestF26VehicleMoveNetworkBoatAndValidation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "NetBoatRider")
	defer conn.Close()
	player := findSession(t, instance, "NetBoatRider")
	px, py, pz, _, _ := player.playerPosition()
	processBarrier(t, conn)

	boat := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, px, py, pz)
	if !instance.tryMountVehicle(player, boat.ID) {
		t.Fatal("上船失败")
	}
	// 骑乘互斥：已在船上时不能直接再骑另一个载具或生物。
	other := f26VehicleTestAdd(instance, "minecraft:oak_boat", vehicleBoat, px+2, py, pz)
	if instance.tryMountVehicle(player, other.ID) {
		t.Fatal("已在船上时又挂载了第二个载具")
	}
	pig := instance.addMob(world.DimensionOverworld, mobPig, px, py, pz)
	if pig == nil {
		t.Fatal("无法生成猪")
	}
	instance.entityMu.Lock()
	pig.Saddle = true
	instance.entityMu.Unlock()
	if instance.tryPigInteraction(player, pig.ID) {
		t.Fatal("已在船上时又骑上了猪")
	}

	// 合法 Move Vehicle 包。
	sendServerboundMoveVehicle(t, conn, px+1.25, py, pz+0.75, 45, 10, true)
	processBarrier(t, conn)
	instance.entityMu.Lock()
	gotX, gotY, gotZ, gotYaw := boat.X, boat.Y, boat.Z, boat.Yaw
	instance.entityMu.Unlock()
	if math.Abs(gotX-(px+1.25)) > 1e-9 || math.Abs(gotY-py) > 1e-9 ||
		math.Abs(gotZ-(pz+0.75)) > 1e-9 || gotYaw != 45 {
		t.Fatalf("网络 Move Vehicle 后船状态 = (%v,%v,%v yaw=%v)", gotX, gotY, gotZ, gotYaw)
	}
	rx, ry, rz, _, _ := player.playerPosition()
	if math.Abs(rx-gotX) > 1e-9 || math.Abs(ry-(gotY+vehicleSeatHeight)) > 1e-9 ||
		math.Abs(rz-gotZ) > 1e-9 {
		t.Fatalf("网络 Move Vehicle 后骑手位置 = (%v,%v,%v)", rx, ry, rz)
	}

	// 三维超距（水平不足 100 但垂直 150）：拒绝并保持原位。
	beforeX, beforeY, beforeZ := boat.X, boat.Y, boat.Z
	sendServerboundMoveVehicle(t, conn, beforeX, beforeY+150, beforeZ, 0, 0, false)
	processBarrier(t, conn)
	instance.entityMu.Lock()
	afterX, afterY, afterZ := boat.X, boat.Y, boat.Z
	instance.entityMu.Unlock()
	if afterX != beforeX || afterY != beforeY || afterZ != beforeZ {
		t.Fatalf("垂直超距 Move Vehicle 未被拒绝: (%v,%v,%v) -> (%v,%v,%v)",
			beforeX, beforeY, beforeZ, afterX, afterY, afterZ)
	}

	instance.dismountVehicle(player)
	if player.mountedVehicle.Load() != 0 {
		t.Fatalf("下船后 mountedVehicle = %d", player.mountedVehicle.Load())
	}
}

// TestF26MobMoveAndJumpNetwork 验证骑马经网络包驱动：Move Vehicle 同步
// 骑手座位，Player Command(START_RIDING_JUMP) 触发马跳跃状态与抬身元数据。
func TestF26MobMoveAndJumpNetwork(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "NetHorseRider")
	defer conn.Close()
	player := findSession(t, instance, "NetHorseRider")
	px, py, pz, _, _ := player.playerPosition()
	processBarrier(t, conn)

	horse := instance.addMob(world.DimensionOverworld, mobHorse, px, py, pz)
	if horse == nil {
		t.Fatal("无法生成马")
	}
	instance.entityMu.Lock()
	horse.Baby = false
	horse.Tamed = true
	horse.Saddle = true
	instance.entityMu.Unlock()
	if !instance.tryPigInteraction(player, horse.ID) {
		t.Fatal("骑马失败")
	}
	sendServerboundMoveVehicle(t, conn, px+1, py, pz+2, 90, 0, true)
	processBarrier(t, conn)
	instance.entityMu.Lock()
	hx, hy, hz := horse.X, horse.Y, horse.Z
	instance.entityMu.Unlock()
	if math.Abs(hx-(px+1)) > 1e-9 || math.Abs(hy-py) > 1e-9 || math.Abs(hz-(pz+2)) > 1e-9 {
		t.Fatalf("网络 Move Vehicle 后马位置 = (%v,%v,%v)", hx, hy, hz)
	}
	rx, ry, rz, _, _ := player.playerPosition()
	if math.Abs(rx-hx) > 1e-9 || math.Abs(ry-(hy+mountedMobSeatHeightFor(mobHorse))) > 1e-9 ||
		math.Abs(rz-hz) > 1e-9 {
		t.Fatalf("网络 Move Vehicle 后马骑手位置 = (%v,%v,%v)", rx, ry, rz)
	}

	packet := protocol.AppendVarInt(nil, playServerboundPacketIDPlayerCommand)
	packet = protocol.AppendVarInt(packet, player.entityID)
	packet = protocol.AppendVarInt(packet, playerCommandActionStartRidingJump)
	packet = protocol.AppendVarInt(packet, 100)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	processBarrier(t, conn)
	instance.entityMu.Lock()
	jumping, standing := horse.HorseJumping, horse.HorseStanding
	instance.entityMu.Unlock()
	if !jumping || !standing {
		t.Fatalf("网络 START_RIDING_JUMP 未触发马跳跃: jumping=%v standing=%v", jumping, standing)
	}
}

// TestF26MinecartMoveNetwork 验证矿车经网络 Move Vehicle 更新位置并同步骑手，
// 且垂直超距包同样被拒绝（覆盖矿车这一载具类别的网络级回归）。
func TestF26MinecartMoveNetwork(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "NetCartRider")
	defer conn.Close()
	player := findSession(t, instance, "NetCartRider")
	px, py, pz, _, _ := player.playerPosition()
	processBarrier(t, conn)

	cart := f26VehicleTestAdd(instance, "minecraft:minecart", vehicleMinecart, px, py, pz)
	if !instance.tryMountVehicle(player, cart.ID) {
		t.Fatal("上矿车失败")
	}
	sendServerboundMoveVehicle(t, conn, px+2, py, pz+1, 180, 0, false)
	processBarrier(t, conn)
	instance.entityMu.Lock()
	cx, cy, cz := cart.X, cart.Y, cart.Z
	instance.entityMu.Unlock()
	if math.Abs(cx-(px+2)) > 1e-9 || math.Abs(cy-py) > 1e-9 || math.Abs(cz-(pz+1)) > 1e-9 {
		t.Fatalf("网络 Move Vehicle 后矿车位置 = (%v,%v,%v)", cx, cy, cz)
	}
	rx, ry, rz, _, _ := player.playerPosition()
	if math.Abs(rx-cx) > 1e-9 || math.Abs(ry-(cy+vehicleSeatHeight)) > 1e-9 || math.Abs(rz-cz) > 1e-9 {
		t.Fatalf("网络 Move Vehicle 后矿车骑手位置 = (%v,%v,%v)", rx, ry, rz)
	}
	sendServerboundMoveVehicle(t, conn, cx, cy+150, cz, 0, 0, false)
	processBarrier(t, conn)
	instance.entityMu.Lock()
	ay := cart.Y
	instance.entityMu.Unlock()
	if ay != cy {
		t.Fatalf("垂直超距矿车移动未被拒绝: y=%v want %v", ay, cy)
	}
	instance.dismountVehicle(player)
}
