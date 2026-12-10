//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
)

// parseHumanoidArmMetadata 解析玩家主手 Entity Metadata 包，
// 校验包 ID、实体 ID、索引 15、序列化器类型 38 与终止符，返回 HumanoidArm 值。
func parseHumanoidArmMetadata(t *testing.T, packet []byte, wantEntityID int32) int32 {
	t.Helper()
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != protocol.PlayPacketIDEntityMetadata {
		t.Fatalf("packet ID = %#x (err=%v), want %#x", packetID, err, protocol.PlayPacketIDEntityMetadata)
	}
	entityID, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("decode entity ID: %v", err)
	}
	if entityID != wantEntityID {
		t.Fatalf("entity ID = %d, want %d", entityID, wantEntityID)
	}
	offset += n
	if offset >= len(packet) {
		t.Fatalf("missing metadata index")
	}
	if packet[offset] != protocol.EntityMetadataPlayerMainHandIndex {
		t.Fatalf("metadata index = %d, want %d",
			packet[offset], protocol.EntityMetadataPlayerMainHandIndex)
	}
	offset++
	metaType, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || metaType != protocol.EntityMetadataHumanoidArmType {
		t.Fatalf("metadata type = %d (err=%v), want %d",
			metaType, err, protocol.EntityMetadataHumanoidArmType)
	}
	offset += n
	arm, n, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("decode HumanoidArm: %v", err)
	}
	offset += n
	if offset >= len(packet) || packet[offset] != 0xFF {
		t.Fatalf("missing metadata terminator")
	}
	return arm
}

// TestPlayerMainHandArm 验证 Client Information 主手到元数据枚举的映射：
// 0=左、1=右，其余值回退右手。
func TestPlayerMainHandArm(t *testing.T) {
	cases := []struct {
		name     string
		mainHand int32
		want     int32
	}{
		{"left", 0, humanoidArmLeft},
		{"right", 1, humanoidArmRight},
		{"negative falls back to right", -1, humanoidArmRight},
		{"out of range falls back to right", 2, humanoidArmRight},
		{"large value falls back to right", 99, humanoidArmRight},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := playerMainHandArm(protocol.ClientInformation{MainHand: tc.mainHand}); got != tc.want {
				t.Fatalf("playerMainHandArm(%d) = %d, want %d", tc.mainHand, got, tc.want)
			}
		})
	}
}

// TestPlayerBaseMetadataMainHand 验证进入世界时下发的基础元数据使用
// Client Information 的主手，而不是固定右手。
func TestPlayerBaseMetadataMainHand(t *testing.T) {
	cases := []struct {
		name     string
		mainHand int32
		want     int32
	}{
		{"left", 0, humanoidArmLeft},
		{"right", 1, humanoidArmRight},
		{"invalid falls back to right", 2, humanoidArmRight},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			player := &session{
				entityID:   42,
				clientInfo: protocol.ClientInformation{MainHand: humanoidArmRight},
			}
			// 模拟配置阶段的 Client Information：只保存、不广播。
			player.setClientInfo(protocol.ClientInformation{MainHand: tc.mainHand})
			packets := player.playerBaseMetadataPackets()
			if len(packets) != 3 {
				t.Fatalf("base metadata packet count = %d, want 3", len(packets))
			}
			if got := parseHumanoidArmMetadata(t, packets[0], player.entityID); got != tc.want {
				t.Fatalf("initial HumanoidArm = %d, want %d", got, tc.want)
			}
		})
	}
}

// readBroadcastHumanoidArm 从写缓冲读取一个压缩帧并解析主手元数据。
func readBroadcastHumanoidArm(t *testing.T, buffer *bytes.Buffer, wantEntityID int32) int32 {
	t.Helper()
	packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
	if err != nil {
		t.Fatalf("read broadcast packet: %v", err)
	}
	return parseHumanoidArmMetadata(t, packet, wantEntityID)
}

// TestSetClientInfoBroadcastsMainHandOnlyOnChange 验证 Play 阶段
// Client Information 只在主手变化时广播一次，重复上报相同值不产生广播。
func TestSetClientInfoBroadcastsMainHandOnlyOnChange(t *testing.T) {
	var output bytes.Buffer
	watcher := &session{entityID: 99, writer: &output}
	watcher.markJoined()
	actor := &session{
		entityID:   42,
		clientInfo: protocol.ClientInformation{MainHand: humanoidArmRight},
	}
	actor.markJoined()

	instance := &Server{playerEntitiesEnabled: true}
	players := []*session{actor, watcher}
	instance.playersSnap.Store(&players)
	actor.server = instance

	// 相同主手：不广播。
	actor.setClientInfo(protocol.ClientInformation{MainHand: humanoidArmRight})
	if output.Len() != 0 {
		t.Fatalf("unchanged main hand produced %d broadcast bytes", output.Len())
	}

	// 右手 → 左手：只广播一帧。
	actor.setClientInfo(protocol.ClientInformation{MainHand: humanoidArmLeft})
	if got := readBroadcastHumanoidArm(t, &output, actor.entityID); got != humanoidArmLeft {
		t.Fatalf("broadcast HumanoidArm = %d, want %d", got, humanoidArmLeft)
	}
	if output.Len() != 0 {
		t.Fatalf("main hand change produced extra %d bytes, want exactly one packet", output.Len())
	}

	// 重复上报左手：不再广播。
	actor.setClientInfo(protocol.ClientInformation{MainHand: humanoidArmLeft})
	if output.Len() != 0 {
		t.Fatalf("repeated main hand produced %d broadcast bytes", output.Len())
	}

	// 左手 → 右手：再次广播。
	actor.setClientInfo(protocol.ClientInformation{MainHand: humanoidArmRight})
	if got := readBroadcastHumanoidArm(t, &output, actor.entityID); got != humanoidArmRight {
		t.Fatalf("broadcast HumanoidArm = %d, want %d", got, humanoidArmRight)
	}
	if output.Len() != 0 {
		t.Fatalf("main hand change produced extra %d bytes, want exactly one packet", output.Len())
	}

	// 非法值映射为右手：有效元数据值未变化，不产生广播。
	actor.setClientInfo(protocol.ClientInformation{MainHand: 2})
	if output.Len() != 0 {
		t.Fatalf("invalid main hand produced %d broadcast bytes", output.Len())
	}
}

// TestSetClientInfoBeforeJoinDoesNotBroadcast 验证配置阶段（尚未进入世界）
// 的 Client Information 只保存主手，不向其他玩家广播；进入世界时再由
// 基础元数据下发。
func TestSetClientInfoBeforeJoinDoesNotBroadcast(t *testing.T) {
	var output bytes.Buffer
	watcher := &session{entityID: 99, writer: &output}
	watcher.markJoined()
	actor := &session{
		entityID:   42,
		clientInfo: protocol.ClientInformation{MainHand: humanoidArmRight},
	}

	instance := &Server{playerEntitiesEnabled: true}
	players := []*session{actor, watcher}
	instance.playersSnap.Store(&players)
	actor.server = instance

	actor.setClientInfo(protocol.ClientInformation{MainHand: humanoidArmLeft})
	if output.Len() != 0 {
		t.Fatalf("configuration-phase set produced %d broadcast bytes", output.Len())
	}
	if got := actor.mainHandArm(); got != humanoidArmLeft {
		t.Fatalf("stored HumanoidArm = %d, want %d", got, humanoidArmLeft)
	}
}
