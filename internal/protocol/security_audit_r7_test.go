//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

func TestSecurityR7ChatSessionUpdateRejectsTrailingBytes(t *testing.T) {
	var pkt []byte
	pkt = AppendVarInt(pkt, PlayServerboundPacketIDChatSessionUpdate)
	pkt = append(pkt, make([]byte, 16)...) // session UUID
	pkt = AppendInt64(pkt, 1234567890)     // expire time
	pkt = AppendVarInt(pkt, 2)
	pkt = append(pkt, 0x01, 0x02) // public key
	pkt = AppendVarInt(pkt, 2)
	pkt = append(pkt, 0x03, 0x04) // key signature

	if _, err := ParseChatSessionUpdate(pkt); err != nil {
		t.Fatalf("expected valid chat session update, got error: %v", err)
	}
	pkt = append(pkt, 0xAA)
	if _, err := ParseChatSessionUpdate(pkt); err == nil {
		t.Fatal("expected error for trailing bytes in chat session update")
	}
}

func TestSecurityR7SignedChatMessageBoolAndTrailingBytes(t *testing.T) {
	build := func(sigFlag byte, trailing []byte) []byte {
		var pkt []byte
		pkt = AppendVarInt(pkt, PlayServerboundPacketIDChatMessage)
		pkt = AppendString(pkt, "hello")
		pkt = AppendInt64(pkt, 1000)
		pkt = AppendInt64(pkt, 42)
		pkt = append(pkt, sigFlag)
		pkt = AppendVarInt(pkt, 0)
		pkt = append(pkt, 0, 0, 0, 1) // acknowledged + checksum
		pkt = append(pkt, trailing...)
		return pkt
	}

	if _, err := ParseSignedChatMessage(build(0, nil)); err != nil {
		t.Fatalf("expected valid unsigned chat message, got error: %v", err)
	}
	if _, err := ParseSignedChatMessage(build(2, nil)); err == nil {
		t.Fatal("expected error for non-strict signature flag byte 0x02")
	}
	if _, err := ParseSignedChatMessage(build(0, []byte{0xFF})); err == nil {
		t.Fatal("expected error for trailing bytes in signed chat message")
	}
}

func TestSecurityR7ConfigurationKeepAliveAndPongRejectTrailingBytes(t *testing.T) {
	var ka []byte
	ka = AppendVarInt(ka, ConfigPacketIDKeepAlive)
	ka = AppendInt64(ka, 99)
	if _, err := ParseConfigurationKeepAlive(ka); err != nil {
		t.Fatalf("expected valid keep alive, got error: %v", err)
	}
	if _, err := ParseConfigurationKeepAlive(append(ka, 0x01)); err == nil {
		t.Fatal("expected error for trailing bytes in configuration keep alive")
	}

	var pong []byte
	pong = AppendVarInt(pong, ConfigPacketIDPong)
	pong = AppendInt32(pong, 77)
	if _, err := ParseConfigurationPong(pong); err != nil {
		t.Fatalf("expected valid pong, got error: %v", err)
	}
	if _, err := ParseConfigurationPong(append(pong, 0x01)); err == nil {
		t.Fatal("expected error for trailing bytes in configuration pong")
	}
}

func TestSecurityR7ParseSlotItemRejectsNegativeCountAndItemID(t *testing.T) {
	if id, count, err := ParseSlotItem(AppendVarInt(nil, 0)); err != nil || id != 0 || count != 0 {
		t.Fatalf("expected empty slot for count=0, got id=%d count=%d err=%v", id, count, err)
	}
	if _, _, err := ParseSlotItem(AppendVarInt(nil, -1)); err == nil {
		t.Fatal("expected error for negative slot count")
	}
	var negID []byte
	negID = AppendVarInt(negID, 1)
	negID = AppendVarInt(negID, -5)
	negID = AppendVarInt(negID, 0)
	negID = AppendVarInt(negID, 0)
	if _, _, err := ParseSlotItem(negID); err == nil {
		t.Fatal("expected error for negative slot item ID")
	}
}

func TestSecurityR7ComponentsRejectNegativeNestedCountAndBannerHolder(t *testing.T) {
	if _, err := skipItemStackPayload(AppendVarInt(nil, -1), 0); err == nil {
		t.Fatal("expected error for negative nested item stack count")
	}
	var banner []byte
	banner = AppendVarInt(banner, 1)  // 1 layer
	banner = AppendVarInt(banner, -1) // negative holder ID
	banner = AppendVarInt(banner, 0)  // color
	if _, err := decodeComponentPayload(banner, 0, componentBannerPatterns); err == nil {
		t.Fatal("expected error for negative banner pattern holder ID")
	}
}
