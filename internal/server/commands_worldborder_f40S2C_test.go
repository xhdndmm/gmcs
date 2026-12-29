//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
)

// f40S2CBorderCommandPacket 执行一条 /worldborder 命令并返回广播给玩家的
// 第一个数据包（命令自身的系统消息排在其后）。
func f40S2CBorderCommandPacket(t *testing.T, instance *Server, player *session,
	buffer *bytes.Buffer, command string) []byte {
	t.Helper()
	buffer.Reset()
	instance.handleWorldBorderCommand(player, command)
	return f40S2CRead(t, buffer)
}

// TestF40S2CWorldBorderCommandPackets 验证 /worldborder 的增量包：
// set <尺寸> <秒> → Set Border Lerp Size，set → Set Border Size，
// center → Set Border Center，warning distance/time → 对应的警告增量包。
func TestF40S2CWorldBorderCommandPackets(t *testing.T) {
	instance := newHopperTestServer(t)
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "F40BorderOp"}
	player.joined.Store(true)
	player.setPlayerPosition(0, 0, 0, 0, 0)
	players := []*session{player}
	instance.playersSnap.Store(&players)

	lerpPacket := f40S2CBorderCommandPacket(t, instance, player, &buffer, "set 100 10s")
	if id := f40S2CPacketID(t, lerpPacket); id != protocol.PlayPacketIDSetBorderLerpSize {
		t.Fatalf("set <尺寸> <秒> 包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetBorderLerpSize)
	}
	_, offset, err := protocol.DecodeVarInt(lerpPacket)
	if err != nil {
		t.Fatal(err)
	}
	oldSize, offset, err := protocol.DecodeFloat64(lerpPacket, offset)
	if err != nil {
		t.Fatal(err)
	}
	newSize, offset, err := protocol.DecodeFloat64(lerpPacket, offset)
	if err != nil {
		t.Fatal(err)
	}
	lerpTime, _, err := protocol.DecodeVarInt(lerpPacket[offset:])
	if err != nil || oldSize != 0 || newSize != 100 || lerpTime != 200 {
		t.Fatalf("LerpSize = (%v, %v, %d) err=%v, want (0, 100, 200)", oldSize, newSize, lerpTime, err)
	}

	sizePacket := f40S2CBorderCommandPacket(t, instance, player, &buffer, "set 40")
	if id := f40S2CPacketID(t, sizePacket); id != protocol.PlayPacketIDSetBorderSize {
		t.Fatalf("立即设置尺寸包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetBorderSize)
	}

	// center 会把边界中心移到 (20,30)；先把测试玩家放到新边界内，
	// 避免边界夹取先写一个 Synchronize Player Position 包。
	player.setPlayerPosition(20, 0, 30, 0, 0)
	centerPacket := f40S2CBorderCommandPacket(t, instance, player, &buffer, "center 20 30")
	if id := f40S2CPacketID(t, centerPacket); id != protocol.PlayPacketIDSetBorderCenter {
		t.Fatalf("center 包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetBorderCenter)
	}
	_, offset, err = protocol.DecodeVarInt(centerPacket)
	if err != nil {
		t.Fatal(err)
	}
	centerX, offset, err := protocol.DecodeFloat64(centerPacket, offset)
	if err != nil {
		t.Fatal(err)
	}
	centerZ, _, err := protocol.DecodeFloat64(centerPacket, offset)
	if err != nil || centerX != 20 || centerZ != 30 {
		t.Fatalf("center = (%v, %v) err=%v, want (20, 30)", centerX, centerZ, err)
	}

	distancePacket := f40S2CBorderCommandPacket(t, instance, player, &buffer, "warning distance 7")
	if id := f40S2CPacketID(t, distancePacket); id != protocol.PlayPacketIDSetBorderWarningDistance {
		t.Fatalf("warning distance 包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetBorderWarningDistance)
	}
	_, offset, err = protocol.DecodeVarInt(distancePacket)
	if err != nil {
		t.Fatal(err)
	}
	distance, _, err := protocol.DecodeVarInt(distancePacket[offset:])
	if err != nil || distance != 7 {
		t.Fatalf("warning distance = %d err=%v, want 7", distance, err)
	}

	delayPacket := f40S2CBorderCommandPacket(t, instance, player, &buffer, "warning time 30")
	if id := f40S2CPacketID(t, delayPacket); id != protocol.PlayPacketIDSetBorderWarningDelay {
		t.Fatalf("warning time 包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetBorderWarningDelay)
	}
	_, offset, err = protocol.DecodeVarInt(delayPacket)
	if err != nil {
		t.Fatal(err)
	}
	delay, _, err := protocol.DecodeVarInt(delayPacket[offset:])
	if err != nil || delay != 30 {
		t.Fatalf("warning time = %d err=%v, want 30", delay, err)
	}
}
