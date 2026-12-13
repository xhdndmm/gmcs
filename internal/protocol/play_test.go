//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"math"
	"testing"

	"gmcs/internal/registry"
)

func TestPackPositionRoundTrip(t *testing.T) {
	cases := []struct{ x, y, z int }{
		{0, 0, 0},
		{1, -64, 2},
		{-1, 320, -2},
		{33554431, 2047, -33554432},
		{-33554432, -2048, 33554431},
	}
	for _, test := range cases {
		packed := PackPosition(test.x, test.y, test.z)
		x := int(packed >> 38)
		y := int(packed << 52 >> 52)
		z := int(packed << 26 >> 38)
		if x != test.x || y != test.y || z != test.z {
			t.Fatalf("position round trip failed: got (%d,%d,%d), want (%d,%d,%d)",
				x, y, z, test.x, test.y, test.z)
		}
	}
}

func TestEncodeLoginPlay(t *testing.T) {
	data := LoginPlayData{
		EntityID:            7,
		DimensionNames:      []string{"minecraft:overworld"},
		MaxPlayers:          20,
		ViewDistance:        10,
		SimulationDistance:  8,
		EnableRespawnScreen: true,
		Spawn: SpawnInfo{
			DimensionTypeID:  0,
			DimensionName:    "minecraft:overworld",
			GameMode:         1,
			PreviousGameMode: 0xFF,
			SeaLevel:         63,
		},
	}
	packet := EncodeLoginPlay(data)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDLogin {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	entityID, offset, err := DecodeInt32(packet, offset)
	if err != nil || entityID != 7 {
		t.Fatalf("unexpected entity ID %d (err=%v)", entityID, err)
	}
	hardcore, offset, err := DecodeBool(packet, offset)
	if err != nil || hardcore {
		t.Fatalf("unexpected hardcore flag (err=%v)", err)
	}
	worldCount, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || worldCount != 1 {
		t.Fatalf("unexpected dimension name count %d (err=%v)", worldCount, err)
	}
	name, offset, err := readStringAt(packet, offset)
	if err != nil || name != "minecraft:overworld" {
		t.Fatalf("unexpected dimension name %q (err=%v)", name, err)
	}
	maxPlayers, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || maxPlayers != 20 {
		t.Fatalf("unexpected max players %d (err=%v)", maxPlayers, err)
	}
}

func TestEncodeGameEvent(t *testing.T) {
	packet := EncodeGameEvent(13, 0)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDGameEvent {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	if len(packet)-offset != 5 || packet[offset] != 13 {
		t.Fatalf("unexpected game event payload: % x", packet[offset:])
	}
}

func TestEncodePlayerAbilities(t *testing.T) {
	packet := EncodePlayerAbilities(0x07, 0.05, 0.1)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDPlayerAbilities {
		t.Fatalf("packet ID = %#x (err=%v)", packetID, err)
	}
	if offset >= len(packet) || packet[offset] != 0x07 {
		t.Fatalf("flags = %#x, want 0x07", packet[offset])
	}
	offset++
	flying, offset, err := DecodeFloat32(packet, offset)
	if err != nil || flying != 0.05 {
		t.Fatalf("flying speed = %v (err=%v)", flying, err)
	}
	walking, offset, err := DecodeFloat32(packet, offset)
	if err != nil || walking != 0.1 {
		t.Fatalf("walking speed = %v (err=%v)", walking, err)
	}
	if offset != len(packet) {
		t.Fatalf("trailing bytes: %d", len(packet)-offset)
	}
}

func TestEncodeSynchronizePlayerPosition(t *testing.T) {
	packet := EncodeSynchronizePlayerPosition(9, 0.5, 64, -0.25, 1, 2, 3, 90, -45)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDSynchronizePlayerPos {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	teleportID, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || teleportID != 9 {
		t.Fatalf("unexpected teleport ID %d (err=%v)", teleportID, err)
	}
	nextFloat64 := func() float64 {
		t.Helper()
		bits, next, err := DecodeInt64(packet, offset)
		if err != nil {
			t.Fatal(err)
		}
		offset = next
		return math.Float64frombits(uint64(bits))
	}
	for _, want := range []float64{0.5, 64, -0.25, 1, 2, 3} {
		if got := nextFloat64(); got != want {
			t.Fatalf("unexpected coordinate %v, want %v", got, want)
		}
	}
	yawBits, offset, err := DecodeInt32(packet, offset)
	if err != nil || math.Float32frombits(uint32(yawBits)) != 90 {
		t.Fatalf("unexpected yaw (err=%v)", err)
	}
	pitchBits, offset, err := DecodeInt32(packet, offset)
	if err != nil || math.Float32frombits(uint32(pitchBits)) != -45 {
		t.Fatalf("unexpected pitch (err=%v)", err)
	}
	flags, offset, err := DecodeInt32(packet, offset)
	if err != nil || flags != 0 || offset != len(packet) {
		t.Fatalf("unexpected teleport flags %d (err=%v)", flags, err)
	}
}

func TestEncodePlayerInfoAddPlayer(t *testing.T) {
	uuid := OfflineUUID("Steve")
	properties := []GameProfileProperty{
		{Name: "textures", Value: "dGV4dHVyZXM=", Signature: "c2lnbmF0dXJl", Signed: true},
		{Name: "unsigned", Value: "v"},
	}
	packet := EncodePlayerInfoAddPlayer(uuid, "Steve", properties)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDPlayerInfoUpdate {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	actions := packet[offset]
	offset++
	if actions != 0x01|0x08 {
		t.Fatalf("unexpected actions mask %#x", actions)
	}
	count, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || count != 1 {
		t.Fatalf("unexpected player count %d (err=%v)", count, err)
	}
	if len(packet)-offset < len(uuid) || string(packet[offset:offset+len(uuid)]) != string(uuid[:]) {
		t.Fatal("unexpected player UUID")
	}
	offset += len(uuid)
	name, offset, err := readStringAt(packet, offset)
	if err != nil || name != "Steve" {
		t.Fatalf("unexpected player name %q (err=%v)", name, err)
	}
	propertyCount, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || propertyCount != 2 {
		t.Fatalf("unexpected properties count %d (err=%v)", propertyCount, err)
	}
	propertyName, offset, err := readStringAt(packet, offset)
	if err != nil || propertyName != "textures" {
		t.Fatalf("unexpected property name %q (err=%v)", propertyName, err)
	}
	propertyValue, offset, err := readStringAt(packet, offset)
	if err != nil || propertyValue != "dGV4dHVyZXM=" {
		t.Fatalf("unexpected property value %q (err=%v)", propertyValue, err)
	}
	if offset >= len(packet) || packet[offset] != 0x01 {
		t.Fatal("expected signed property")
	}
	offset++
	signature, offset, err := readStringAt(packet, offset)
	if err != nil || signature != "c2lnbmF0dXJl" {
		t.Fatalf("unexpected property signature %q (err=%v)", signature, err)
	}
	propertyName, offset, err = readStringAt(packet, offset)
	if err != nil || propertyName != "unsigned" {
		t.Fatalf("unexpected property name %q (err=%v)", propertyName, err)
	}
	if _, offset, err = readStringAt(packet, offset); err != nil {
		t.Fatalf("unexpected unsigned property value error %v", err)
	}
	if offset >= len(packet) || packet[offset] != 0x00 {
		t.Fatal("expected unsigned property flag")
	}
	offset++
	if offset >= len(packet) || packet[offset] != 0x01 {
		t.Fatal("expected listed=true")
	}
	if offset+1 != len(packet) {
		t.Fatal("trailing data in player info packet")
	}
}

func TestEncodeSystemChat(t *testing.T) {
	packet := EncodeSystemChat("hi")
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDSystemChat {
		t.Fatalf("unexpected packet ID %#x (err=%v)", packetID, err)
	}
	if packet[offset] != nbtTagString {
		t.Fatalf("expected NBT string tag, got %#x", packet[offset])
	}
	offset++
	if len(packet)-offset < 2 {
		t.Fatal("missing NBT string length")
	}
	length := int(binary.BigEndian.Uint16(packet[offset:]))
	offset += 2
	if len(packet)-offset < length+1 || string(packet[offset:offset+length]) != "hi" {
		t.Fatalf("unexpected NBT string payload: % x", packet[offset:])
	}
	offset += length
	if packet[offset] != 0x00 || offset+1 != len(packet) {
		t.Fatal("expected overlay=false as final field")
	}
}

func TestParsePlayKeepAlive(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDKeepAlive)
	packet = AppendInt64(packet, 12345)
	id, err := ParsePlayKeepAlive(packet)
	if err != nil || id != 12345 {
		t.Fatalf("unexpected keep alive ID %d (err=%v)", id, err)
	}
}

func TestParseConfirmTeleportation(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDConfirmTeleportation)
	packet = AppendVarInt(packet, 3)
	id, err := ParseConfirmTeleportation(packet)
	if err != nil || id != 3 {
		t.Fatalf("unexpected teleport ID %d (err=%v)", id, err)
	}
	if _, err := ParseConfirmTeleportation([]byte{PlayServerboundPacketIDKeepAlive}); err == nil {
		t.Fatal("expected wrong packet ID to be rejected")
	}
}

func TestParsePlayClientCommand(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDClientCommand)
	packet = AppendVarInt(packet, 0)
	action, err := ParsePlayClientCommand(packet)
	if err != nil || action != 0 {
		t.Fatalf("unexpected client command action %d (err=%v)", action, err)
	}
}

func TestEncodePlayerChatMessage(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	packet := EncodePlayerChatMessage(PlayerChatData{
		GlobalIndex: 7,
		SenderUUID:  uuid,
		SenderIndex: 3,
		Message:     "hello world",
		Timestamp:   1700000000000,
		DisplayName: "TestPlayer",
	})

	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDPlayerChat {
		t.Fatalf("packet id %#x (err=%v)", packetID, err)
	}
	globalIndex, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || globalIndex != 7 {
		t.Fatalf("global index %d (err=%v)", globalIndex, err)
	}
	if string(packet[offset:offset+16]) != string(uuid[:]) {
		t.Fatalf("uuid mismatch: % x", packet[offset:offset+16])
	}
	offset += 16
	senderIndex, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || senderIndex != 3 {
		t.Fatalf("sender index %d (err=%v)", senderIndex, err)
	}
	if packet[offset] != 0x00 {
		t.Fatalf("signature flag = %#x, want 0", packet[offset])
	}
	offset++
	message, offset, err := readStringAt(packet, offset)
	if err != nil || message != "hello world" {
		t.Fatalf("message %q (err=%v)", message, err)
	}
	timestamp, offset, err := DecodeInt64(packet, offset)
	if err != nil || timestamp != 1700000000000 {
		t.Fatalf("timestamp %d (err=%v)", timestamp, err)
	}
	salt, offset, err := DecodeInt64(packet, offset)
	if err != nil || salt != 0 {
		t.Fatalf("salt %d (err=%v)", salt, err)
	}
	previous, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || previous != 0 {
		t.Fatalf("previous messages %d (err=%v)", previous, err)
	}
	// unsignedChatContent：Some(文本组件)。
	if packet[offset] != 0x01 {
		t.Fatalf("unsigned content flag = %#x, want 1", packet[offset])
	}
	offset++
	unsigned, offset, err := readNBTStringForTest(t, packet, offset)
	if err != nil || unsigned != "hello world" {
		t.Fatalf("unsigned content %q (err=%v)", unsigned, err)
	}
	filterType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || filterType != 0 {
		t.Fatalf("filter type %d (err=%v)", filterType, err)
	}
	chatType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || chatType != registry.ChatTypeChatID+1 {
		t.Fatalf("chat type %d (err=%v), want %d", chatType, err, registry.ChatTypeChatID+1)
	}
	name, offset, err := readNBTStringForTest(t, packet, offset)
	if err != nil || name != "TestPlayer" {
		t.Fatalf("network name %q (err=%v)", name, err)
	}
	// networkTargetName：None。
	if packet[offset] != 0x00 {
		t.Fatalf("network target name flag = %#x, want 0", packet[offset])
	}
	offset++
	if offset != len(packet) {
		t.Fatalf("%d trailing bytes", len(packet)-offset)
	}
}

// TestEncodePlayerChatMessageChatTypeAndTarget 验证 /me、/msg 使用的
// chat_type 与 outgoing target 显示名编码。
func TestEncodePlayerChatMessageChatTypeAndTarget(t *testing.T) {
	packet := EncodePlayerChatMessage(PlayerChatData{
		Message:     "hello",
		Timestamp:   1,
		DisplayName: "Alice",
		ChatTypeID:  2,
		TargetName:  "Bob",
	})
	_, offset, err := DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	_, offset, err = decodeVarIntAt(packet, offset) // global index
	if err != nil {
		t.Fatal(err)
	}
	offset += 16                                                     // sender uuid
	if _, offset, err = decodeVarIntAt(packet, offset); err != nil { // sender index
		t.Fatal(err)
	}
	offset++ // signature flag 0
	if _, offset, err = readStringAt(packet, offset); err != nil {
		t.Fatal(err)
	}
	if _, offset, err = DecodeInt64(packet, offset); err != nil { // timestamp
		t.Fatal(err)
	}
	if _, offset, err = DecodeInt64(packet, offset); err != nil { // salt
		t.Fatal(err)
	}
	if _, offset, err = decodeVarIntAt(packet, offset); err != nil { // last seen count
		t.Fatal(err)
	}
	if packet[offset] != 0x01 {
		t.Fatalf("unsigned content flag = %#x", packet[offset])
	}
	offset++
	if _, offset, err = readNBTStringForTest(t, packet, offset); err != nil { // content
		t.Fatal(err)
	}
	if _, offset, err = decodeVarIntAt(packet, offset); err != nil { // filter type
		t.Fatal(err)
	}
	chatType, offset, err := decodeVarIntAt(packet, offset)
	if err != nil || chatType != 3 {
		t.Fatalf("chat type = %d (err=%v), want 3", chatType, err)
	}
	if _, offset, err = readNBTStringForTest(t, packet, offset); err != nil { // network name
		t.Fatal(err)
	}
	if packet[offset] != 0x01 {
		t.Fatalf("network target flag = %#x, want 1", packet[offset])
	}
	offset++
	target, offset, err := readNBTStringForTest(t, packet, offset)
	if err != nil || target != "Bob" {
		t.Fatalf("network target = %q (err=%v)", target, err)
	}
	if offset != len(packet) {
		t.Fatalf("%d trailing bytes", len(packet)-offset)
	}
}

// readNBTStringForTest 读取 AppendNBTString 写入的文本组件。
func readNBTStringForTest(t *testing.T, data []byte, offset int) (string, int, error) {
	t.Helper()
	if offset >= len(data) || data[offset] != 0x08 {
		t.Fatalf("expected string NBT tag at %d, got % x", offset, data[offset:])
	}
	offset++
	if offset+2 > len(data) {
		t.Fatalf("truncated NBT string length")
	}
	length := int(binary.BigEndian.Uint16(data[offset : offset+2]))
	offset += 2
	if offset+length > len(data) {
		t.Fatalf("truncated NBT string payload")
	}
	return string(data[offset : offset+length]), offset + length, nil
}

func TestParseChatMessage(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDChatMessage)
	packet = appendTestString(t, packet, "hello")
	packet = AppendInt64(packet, 123) // 其余字段未解析
	message, err := ParseChatMessage(packet)
	if err != nil || message != "hello" {
		t.Fatalf("message %q (err=%v)", message, err)
	}
	if _, err := ParseChatMessage(AppendVarInt(nil, 0x00)); err == nil {
		t.Fatal("expected wrong packet ID to be rejected")
	}
}

func TestEncodeSetPlayerInventory(t *testing.T) {
	slotData := AppendVarInt(nil, 64)    // count
	slotData = AppendVarInt(slotData, 1) // item id
	slotData = AppendVarInt(slotData, 0) // added components
	slotData = AppendVarInt(slotData, 0) // removed components
	packet := EncodeSetPlayerInventory(0, slotData)

	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDSetPlayerInventory {
		t.Fatalf("packet id %#x (err=%v)", packetID, err)
	}
	slot, offset, err := DecodeVarInt(packet[offset:])
	if err != nil || slot != 0 {
		t.Fatalf("slot %d (err=%v)", slot, err)
	}
	offset = len(packet) - len(slotData)
	if string(packet[offset:]) != string(slotData) {
		t.Fatalf("slot data mismatch: % x", packet[offset:])
	}
}

// TestEncodeSetHeldSlot 验证 Set Held Slot 的包 ID 与 VarInt 槽位编码
// （1.21.11 官方 protocol_id 103；字段为 VarInt，非固定的字节）。
func TestEncodeSetHeldSlot(t *testing.T) {
	packet := EncodeSetHeldSlot(7)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDSetHeldSlot {
		t.Fatalf("packet id %#x (err=%v), want %#x", packetID, err, PlayPacketIDSetHeldSlot)
	}
	if PlayPacketIDSetHeldSlot != 103 {
		t.Fatalf("Set Held Slot packet id = %d, want 103", PlayPacketIDSetHeldSlot)
	}
	slot, size, err := DecodeVarInt(packet[offset:])
	if err != nil || slot != 7 {
		t.Fatalf("slot %d (err=%v), want 7", slot, err)
	}
	if offset+size != len(packet) {
		t.Fatalf("unexpected trailing bytes: % x", packet[offset+size:])
	}
}

func TestEncodePlayerInfoRemove(t *testing.T) {
	uuid := [16]byte{9, 8, 7}
	packet := EncodePlayerInfoRemove([][16]byte{uuid})
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDPlayerInfoRemove {
		t.Fatalf("packet id %#x (err=%v)", packetID, err)
	}
	count, size, err := DecodeVarInt(packet[offset:])
	if err != nil || count != 1 {
		t.Fatalf("count %d (err=%v)", count, err)
	}
	offset += size
	if len(packet)-offset != 16 || string(packet[offset:]) != string(uuid[:]) {
		t.Fatalf("uuid mismatch: % x", packet[offset:])
	}
}

// TestChunkBatchPackets 验证 Chunk Batch Start/Finished 编码与回执解析。
func TestChunkBatchPackets(t *testing.T) {
	start := EncodeChunkBatchStart()
	if id, _, err := DecodeVarInt(start); err != nil || id != PlayPacketIDChunkBatchStart {
		t.Fatalf("chunk batch start id = %#x (err=%v)", id, err)
	}
	finished := EncodeChunkBatchFinished(49)
	id, offset, err := DecodeVarInt(finished)
	if err != nil || id != PlayPacketIDChunkBatchFinished {
		t.Fatalf("chunk batch finished id = %#x (err=%v)", id, err)
	}
	count, _, err := DecodeVarInt(finished[offset:])
	if err != nil || count != 49 {
		t.Fatalf("batch size = %d (err=%v)", count, err)
	}

	received := AppendVarInt(nil, PlayServerboundPacketIDChunkBatchReceived)
	received = AppendFloat32(received, 8.5)
	rate, err := ParseChunkBatchReceived(received)
	if err != nil || rate != 8.5 {
		t.Fatalf("chunk batch received = %v (err=%v)", rate, err)
	}
	if _, err := ParseChunkBatchReceived(AppendVarInt(nil, 0x7F)); err == nil {
		t.Fatal("wrong packet id should fail")
	}
	negative := AppendVarInt(nil, PlayServerboundPacketIDChunkBatchReceived)
	negative = AppendFloat32(negative, -1)
	if _, err := ParseChunkBatchReceived(negative); err == nil {
		t.Fatal("negative rate should fail")
	}
}

// TestEncodeCollect 验证拾取物品包的三个字段。
func TestEncodeCollect(t *testing.T) {
	packet := EncodeCollect(7, 42, 3)
	id, offset, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDCollect {
		t.Fatalf("collect id = %#x (err=%v)", id, err)
	}
	for _, want := range []int32{7, 42, 3} {
		got, next, err := decodeVarIntAt(packet, offset)
		if err != nil || got != want {
			t.Fatalf("collect field = %d, want %d (err=%v)", got, want, err)
		}
		offset = next
	}
	if offset != len(packet) {
		t.Fatalf("collect trailing bytes: %d", len(packet)-offset)
	}
}

func TestEncodeChangeDifficulty(t *testing.T) {
	for _, tc := range []struct {
		difficulty uint8
		locked     bool
	}{
		{0, false},
		{1, false},
		{2, true},
		{3, true},
	} {
		packet := EncodeChangeDifficulty(tc.difficulty, tc.locked)
		id, offset, err := DecodeVarInt(packet)
		if err != nil || id != PlayPacketIDChangeDifficulty {
			t.Fatalf("packet id = %d (err=%v), want %d", id, err, PlayPacketIDChangeDifficulty)
		}
		if offset >= len(packet) || packet[offset] != tc.difficulty {
			t.Fatalf("difficulty byte = %v, want %d", packet[offset:], tc.difficulty)
		}
		if got := packet[offset+1] != 0; got != tc.locked {
			t.Fatalf("locked = %v, want %v", got, tc.locked)
		}
		if offset+2 != len(packet) {
			t.Fatalf("unexpected trailing bytes: %d", len(packet)-offset-2)
		}
	}
}
