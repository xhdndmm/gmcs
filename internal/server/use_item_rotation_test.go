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
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// sendUseItemRotation 发送带 yaw/pitch 的 Use Item（0x40）包。
func sendUseItemRotation(t *testing.T, conn net.Conn, yaw, pitch float32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDUseItem)
	packet = protocol.AppendVarInt(packet, 0) // hand
	packet = protocol.AppendVarInt(packet, 0) // sequence
	packet = protocol.AppendFloat32(packet, yaw)
	packet = protocol.AppendFloat32(packet, pitch)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestUseItemRotationDrivesArrowDirection 验证 Use Item 包携带的 yaw/pitch
// 进入物品使用路径：玩家朝向仍为 0（+Z），但拉弓时数据包 yaw=90（-X），
// 释放后的箭应沿数据包朝向而不是旧移动包朝向飞行。
func TestUseItemRotationDrivesArrowDirection(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = config.StringList{"minecraft:bow*1", "minecraft:arrow*16"}
	instance, conn := joinServer(t, cfg, "RotationArcher")
	player := findSession(t, instance, "RotationArcher")
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	player.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)

	sendUseItemRotation(t, conn, 90, 0)
	time.Sleep(1100 * time.Millisecond)
	sendPlayerActionSeq(t, conn, 5, 0, 0, 0, 0, 0)
	waitFor(t, func() bool {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.arrows) == 1
	}, "弓没有生成箭矢")

	instance.entityMu.Lock()
	var arrow *arrowEntity
	for _, candidate := range instance.arrows {
		arrow = candidate
	}
	instance.entityMu.Unlock()
	if arrow == nil {
		t.Fatal("找不到生成的箭矢")
	}
	// yaw=90 的原版方向：dirX=-cos(pitch)*sin(yaw)≈-1、dirZ≈0。
	if arrow.VelX >= -1 {
		t.Fatalf("箭矢 VelX = %v, want < -1（Use Item yaw 未生效）", arrow.VelX)
	}
	if math.Abs(arrow.VelZ) > 0.01 {
		t.Fatalf("箭矢 VelZ = %v, want ≈0", arrow.VelZ)
	}
}
