//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// camelDashTestServer 启动测试服务器并生成/骑乘一只已上鞍骆驼。
func camelDashTestServer(t *testing.T, name string) (*Server, *session, *mob, net.Conn) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	processBarrier(t, conn)

	x, _, z, _, _ := player.playerPosition()
	groundY := float64(instance.testWorld().SurfaceY(int(math.Floor(x)), int(math.Floor(z))) + 1)
	camel := instance.addMob(world.DimensionOverworld, mobCamel, x, groundY, z)
	if camel == nil {
		t.Fatal("无法生成骆驼")
	}
	player.inventory.Set(item.SlotHotbarStart, testStack(t, "minecraft:saddle", 1))
	if !instance.tryPigInteraction(player, camel.ID) {
		t.Fatal("给骆驼上鞍失败")
	}
	if !instance.tryPigInteraction(player, camel.ID) {
		t.Fatal("骑乘骆驼失败")
	}
	return instance, player, camel, conn
}

// readCamelDashBroadcasts 从连接读取直到看到骆驼冲刺音效与 DASH=true 元数据。
func readCamelDashBroadcasts(t *testing.T, conn net.Conn, camelID int32) {
	t.Helper()
	wantSound, wantMeta := int32(259), false // minecraft:entity.camel.dash 注册表 ID
	for !wantMeta || wantSound >= 0 {
		id, payload := readCompressedPacket(t, conn)
		switch id {
		case protocol.PlayPacketIDSoundEffect:
			if packetField(t, payload, 1) == protocol.PlayPacketIDSoundEffect &&
				int32(packetField(t, payload, 2)-1) == wantSound &&
				packetField(t, payload, 3) == protocol.SoundCategoryNeutral {
				wantSound = -1
			}
		case protocol.PlayPacketIDEntityMetadata:
			if packetField(t, payload, 2) == camelID && packetField(t, payload, 3) == camelDashMetadataIndex &&
				packetField(t, payload, 5) == 1 {
				wantMeta = true
			}
		}
	}
}

// TestCamelDashStartRidingJump 验证 START_RIDING_JUMP 触发骆驼冲刺：
// DASH 元数据、冲刺音效、55 tick 冷却与冲刺初速度。
func TestCamelDashStartRidingJump(t *testing.T) {
	instance, player, camel, conn := camelDashTestServer(t, "CamelDash")
	defer conn.Close()
	if camelDashMetadataIndex != 18 {
		t.Fatalf("camel DASH metadata index = %d, want 18", camelDashMetadataIndex)
	}

	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)

	instance.entityMu.Lock()
	dashing := camel.CamelDashing
	cooldown := camel.CamelDashCooldown
	vx, vy, vz := camel.CamelDashVelX, camel.CamelDashVelY, camel.CamelDashVelZ
	startX, startZ := camel.X, camel.Z
	instance.entityMu.Unlock()
	if !dashing || cooldown != camelDashCooldownTicks {
		t.Fatalf("冲刺状态 = dashing:%v cooldown:%d, want true/%d", dashing, cooldown, camelDashCooldownTicks)
	}
	if math.Hypot(vx, vz) <= 0 || vy <= 0 {
		t.Fatalf("冲刺速度 = (%v,%v,%v), want 水平>0 且竖直>0", vx, vy, vz)
	}
	readCamelDashBroadcasts(t, conn, camel.ID)

	instance.tick()
	instance.entityMu.Lock()
	movedX, movedY, movedZ := camel.X, camel.Y, camel.Z
	instance.entityMu.Unlock()
	riderX, riderY, riderZ, _, _ := player.playerPosition()
	wantRiderY := movedY + mountedMobSeatHeightFor(mobCamel)
	if math.Hypot(movedX-startX, movedZ-startZ) < 0.1 {
		t.Fatalf("骆驼冲刺后没有移动：(%v,%v) -> (%v,%v)", startX, startZ, movedX, movedZ)
	}
	if math.Abs(riderX-movedX) > 1e-9 || math.Abs(riderY-wantRiderY) > 1e-9 || math.Abs(riderZ-movedZ) > 1e-9 {
		t.Fatalf("骑手未跟随冲刺：rider=(%v,%v,%v) camel=(%v,%v,%v)", riderX, riderY, riderZ, movedX, wantRiderY, movedZ)
	}
}

// TestCamelDashCooldownBlocksRetrigger 验证冷却期间重复 START_RIDING_JUMP
// 不会重置速度/冷却；冷却结束后 dash_ready 音效发出。
func TestCamelDashCooldownBlocksRetrigger(t *testing.T) {
	instance, player, camel, conn := camelDashTestServer(t, "CamelDashCooldown")
	defer conn.Close()
	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)
	instance.entityMu.Lock()
	vx, vy, vz := camel.CamelDashVelX, camel.CamelDashVelY, camel.CamelDashVelZ
	instance.entityMu.Unlock()

	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)
	instance.entityMu.Lock()
	cooldown := camel.CamelDashCooldown
	gotVX, gotVY, gotVZ := camel.CamelDashVelX, camel.CamelDashVelY, camel.CamelDashVelZ
	instance.entityMu.Unlock()
	if cooldown != camelDashCooldownTicks {
		t.Fatalf("冷却中被重置为 %d, want %d", cooldown, camelDashCooldownTicks)
	}
	if gotVX != vx || gotVY != vy || gotVZ != vz {
		t.Fatalf("冷却中冲刺速度被重置：(%v,%v,%v) -> (%v,%v,%v)", vx, vy, vz, gotVX, gotVY, gotVZ)
	}

	runTicks(instance, camelDashCooldownTicks)
	instance.entityMu.Lock()
	cooldown = camel.CamelDashCooldown
	dashing := camel.CamelDashing
	instance.entityMu.Unlock()
	if cooldown != 0 || dashing {
		t.Fatalf("冷却结束状态 = cooldown:%d dashing:%v, want 0/false", cooldown, dashing)
	}
	// dash_ready（注册表 ID 260）在冷却归零时播放。
	deadline := time.Now().Add(playPacketTimeout)
	for {
		if time.Now().After(deadline) {
			t.Fatal("未收到骆驼 dash_ready 音效")
		}
		id, payload := readCompressedPacket(t, conn)
		if id == protocol.PlayPacketIDSoundEffect &&
			int32(packetField(t, payload, 2)-1) == 260 &&
			packetField(t, payload, 3) == protocol.SoundCategoryNeutral {
			break
		}
	}
}

// TestCamelDashRequiresRider 验证未骑乘的骆驼不会响应 START_RIDING_JUMP。
func TestCamelDashRequiresRider(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "CamelNoRider")
	defer conn.Close()
	player := findSession(t, instance, "CamelNoRider")
	processBarrier(t, conn)

	x, _, z, _, _ := player.playerPosition()
	groundY := float64(instance.testWorld().SurfaceY(int(math.Floor(x)), int(math.Floor(z))) + 1)
	camel := instance.addMob(world.DimensionOverworld, mobCamel, x, groundY, z)
	if camel == nil {
		t.Fatal("无法生成骆驼")
	}
	instance.handlePlayerCommand(player, player.entityID, playerCommandActionStartRidingJump, 100)

	instance.entityMu.Lock()
	dashing := camel.CamelDashing
	cooldown := camel.CamelDashCooldown
	vx, vy, vz := camel.CamelDashVelX, camel.CamelDashVelY, camel.CamelDashVelZ
	instance.entityMu.Unlock()
	if dashing || cooldown != 0 || vx != 0 || vy != 0 || vz != 0 {
		t.Fatalf("未骑乘骆驼被触发：dashing=%v cooldown=%d vel=(%v,%v,%v)", dashing, cooldown, vx, vy, vz)
	}
}

// TestParseServerboundPlayerCommand 验证 START_RIDING_JUMP 包的三个 VarInt
// 字段与尾随字节拒绝逻辑。
func TestParseServerboundPlayerCommand(t *testing.T) {
	packet := protocol.AppendVarInt(nil, playServerboundPacketIDPlayerCommand)
	packet = protocol.AppendVarInt(packet, 42)
	packet = protocol.AppendVarInt(packet, playerCommandActionStartRidingJump)
	packet = protocol.AppendVarInt(packet, 100)
	entityID, action, data, err := parseServerboundPlayerCommand(packet)
	if err != nil || entityID != 42 || action != playerCommandActionStartRidingJump || data != 100 {
		t.Fatalf("parse = (%d,%d,%d,%v), want (42,%d,100,nil)",
			entityID, action, data, err, playerCommandActionStartRidingJump)
	}
	if _, _, _, err := parseServerboundPlayerCommand(append(packet, 0)); err == nil {
		t.Fatal("带尾随字节的 player command 应报错")
	}
}
