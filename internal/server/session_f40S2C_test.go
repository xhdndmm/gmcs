//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// f40S2CRead 读取会话/广播缓冲中的下一个压缩数据包。
func f40S2CRead(t *testing.T, buffer *bytes.Buffer) []byte {
	t.Helper()
	packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
	if err != nil {
		t.Fatalf("读取数据包: %v", err)
	}
	return packet
}

// f40S2CPacketID 解码数据包 ID。
func f40S2CPacketID(t *testing.T, packet []byte) int32 {
	t.Helper()
	id, _, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解码包 ID: %v", err)
	}
	return id
}

// TestF40S2COpenWrittenBook 验证使用成书时下发 Open Book（0x38），
// hand 来自 Use Item 的主手。
func TestF40S2COpenWrittenBook(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F40Book")
	player := findSession(t, instance, "F40Book")
	processBarrier(t, conn)

	writable, err := item.FromName("minecraft:writable_book", 1)
	if err != nil {
		t.Fatal(err)
	}
	written, ok := writable.SignWritableBookPages("Title", "Author", []string{"page one"})
	if !ok {
		t.Fatal("构造成书失败")
	}
	player.inventory.Set(item.SlotHotbarStart, written)
	player.setSelectedHotbarSlot(0)

	sendUseItemRotation(t, conn, 0, 0)
	packet := expectPlayPacket(t, conn, protocol.PlayPacketIDOpenBook)
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	hand, _, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || hand != 0 {
		t.Fatalf("Open Book hand = %d (err=%v), want 0", hand, err)
	}
}

// TestF40S2CClientDistances 验证 Client Information 后的区块缓存半径与
// 模拟距离：半径取服务端钳制后的有效视距，模拟距离取服务端配置。
func TestF40S2CClientDistances(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.config.ViewDistance = 8

	var buffer bytes.Buffer
	player := &session{
		server:     instance,
		writer:     &buffer,
		name:       "F40Distance",
		clientInfo: protocol.ClientInformation{ViewDistance: 4},
	}
	player.sendClientDistances()

	radiusPacket := f40S2CRead(t, &buffer)
	if id := f40S2CPacketID(t, radiusPacket); id != protocol.PlayPacketIDSetChunkCacheRadius {
		t.Fatalf("区块缓存半径包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetChunkCacheRadius)
	}
	_, offset, err := protocol.DecodeVarInt(radiusPacket)
	if err != nil {
		t.Fatal(err)
	}
	radius, _, err := protocol.DecodeVarInt(radiusPacket[offset:])
	if err != nil || radius != 4 {
		t.Fatalf("区块缓存半径 = %d (err=%v), want 4", radius, err)
	}

	distancePacket := f40S2CRead(t, &buffer)
	if id := f40S2CPacketID(t, distancePacket); id != protocol.PlayPacketIDSetSimulationDistance {
		t.Fatalf("模拟距离包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetSimulationDistance)
	}
	_, offset, err = protocol.DecodeVarInt(distancePacket)
	if err != nil {
		t.Fatal(err)
	}
	distance, _, err := protocol.DecodeVarInt(distancePacket[offset:])
	if err != nil || distance != 8 {
		t.Fatalf("模拟距离 = %d (err=%v), want 8", distance, err)
	}
}

// TestF40S2CCameraReset 验证 Spectate 使用的 Set Camera 及离开旁观模式时
// 恢复自身视角（相机实体 ID = 自身实体 ID）。
func TestF40S2CCameraReset(t *testing.T) {
	instance := newHopperTestServer(t)
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "F40Camera", entityID: 9}
	player.setGameMode(uint8(config.GameModeSpectator))
	player.setCameraEntity(42)

	packet := f40S2CRead(t, &buffer)
	if id := f40S2CPacketID(t, packet); id != protocol.PlayPacketIDSetCamera {
		t.Fatalf("相机包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetCamera)
	}
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	target, _, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || target != 42 {
		t.Fatalf("相机目标 = %d (err=%v), want 42", target, err)
	}

	player.setGameMode(uint8(config.GameModeSurvival))
	packet = f40S2CRead(t, &buffer)
	if id := f40S2CPacketID(t, packet); id != protocol.PlayPacketIDSetCamera {
		t.Fatalf("恢复相机包 ID = %#x, want %#x", id, protocol.PlayPacketIDSetCamera)
	}
	_, offset, err = protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	target, _, err = protocol.DecodeVarInt(packet[offset:])
	if err != nil || target != 9 {
		t.Fatalf("恢复相机目标 = %d (err=%v), want 自身 9", target, err)
	}
	if player.cameraID.Load() != 0 {
		t.Fatalf("离开旁观模式后相机状态 = %d, want 0", player.cameraID.Load())
	}
}

// TestF40S2CPingProbe 验证 Play Ping 探针与 Pong 匹配：未回应时跳过新探针，
// 匹配后清空待回应状态并记录往返时延。
func TestF40S2CPingProbe(t *testing.T) {
	instance := newHopperTestServer(t)
	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "F40Ping"}
	player.sendPingProbe()

	packet := f40S2CRead(t, &buffer)
	if id := f40S2CPacketID(t, packet); id != protocol.PlayPacketIDPing {
		t.Fatalf("Ping 包 ID = %#x, want %#x", id, protocol.PlayPacketIDPing)
	}
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	probeID, _, err := protocol.DecodeInt32(packet, offset)
	if err != nil || probeID == 0 {
		t.Fatalf("Ping ID = %d (err=%v), want 非零", probeID, err)
	}

	sent := buffer.Len()
	player.sendPingProbe()
	if buffer.Len() != sent {
		t.Fatal("上一轮 Ping 未回应时不应发送新探针")
	}

	player.handlePingResponse(probeID + 1)
	if player.pendingPing != probeID {
		t.Fatalf("错误 Pong 清空了待回应 ID：%d", player.pendingPing)
	}
	player.handlePingResponse(probeID)
	if player.pendingPing != 0 {
		t.Fatalf("匹配 Pong 后待回应 ID = %d, want 0", player.pendingPing)
	}
	if player.latencyMillis.Load() < 0 {
		t.Fatalf("往返时延 = %d ms, want >= 0", player.latencyMillis.Load())
	}
}
