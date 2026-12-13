//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"
)

// f35ProtoPacket 拼接包 ID 与负载，供本文件的 serverbound 布局测试使用。
func f35ProtoPacket(packetID int32, payload []byte) []byte {
	packet := AppendVarInt(nil, packetID)
	return append(packet, payload...)
}

// TestF35ProtoParsePlayerMovementFlags 验证 Set Player Movement Flags（0x20）
// 的单字节 MovementFlags：bit0 着地、bit1 水平碰撞，未知位忽略。
func TestF35ProtoParsePlayerMovementFlags(t *testing.T) {
	cases := []struct {
		name      string
		raw       byte
		onGround  bool
		collision bool
	}{
		{name: "none", raw: 0x00},
		{name: "on_ground", raw: 0x01, onGround: true},
		{name: "horizontal_collision", raw: 0x02, collision: true},
		{name: "both", raw: 0x03, onGround: true, collision: true},
		{name: "unknown_bits_ignored", raw: 0xFC},
		{name: "all_bits", raw: 0xFF, onGround: true, collision: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			flags, err := ParsePlayerMovementFlags(f35ProtoPacket(PlayServerboundPacketIDPlayerMovementFlags, []byte{tc.raw}))
			if err != nil {
				t.Fatalf("ParsePlayerMovementFlags(%#x): %v", tc.raw, err)
			}
			if flags.OnGround != tc.onGround || flags.HorizontalCollision != tc.collision {
				t.Fatalf("flags = %+v, want onGround=%v collision=%v", flags, tc.onGround, tc.collision)
			}
		})
	}
	if _, err := ParsePlayerMovementFlags(f35ProtoPacket(PlayServerboundPacketIDPlayerMovementFlags, nil)); err == nil {
		t.Fatal("缺少 flags 字节应报错")
	}
	trailing := f35ProtoPacket(PlayServerboundPacketIDPlayerMovementFlags, []byte{0x01, 0x02})
	if _, err := ParsePlayerMovementFlags(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, err := ParsePlayerMovementFlags(f35ProtoPacket(PlayServerboundPacketIDPlayerRotation, []byte{0x01})); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF35ProtoParseSpectate 验证 Spectate（0x3D）的目标 UUID 布局。
func TestF35ProtoParseSpectate(t *testing.T) {
	want := [16]byte{0, 1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15}
	got, err := ParseSpectate(f35ProtoPacket(PlayServerboundPacketIDSpectate, want[:]))
	if err != nil {
		t.Fatalf("ParseSpectate: %v", err)
	}
	if got != want {
		t.Fatalf("target = %x, want %x", got, want)
	}
	if _, err := ParseSpectate(f35ProtoPacket(PlayServerboundPacketIDSpectate, want[:15])); err == nil {
		t.Fatal("截断的 UUID 应报错")
	}
	long := append(append([]byte(nil), want[:]...), 0x10)
	if _, err := ParseSpectate(f35ProtoPacket(PlayServerboundPacketIDSpectate, long)); err == nil {
		t.Fatal("超过 16 字节的 UUID 负载应报错")
	}
	if _, err := ParseSpectate(f35ProtoPacket(PlayServerboundPacketIDSwingArm, want[:])); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// f35ProtoSignedCommandPacket 构造带 n 个参数签名的 Chat Command Signed 包。
func f35ProtoSignedCommandPacket(command string, timestamp, salt int64, arguments int, lastSeenOffset int32, acknowledged [3]byte, checksum byte) []byte {
	payload := AppendString(nil, command)
	payload = AppendInt64(payload, timestamp)
	payload = AppendInt64(payload, salt)
	payload = AppendVarInt(payload, int32(arguments))
	for i := 0; i < arguments; i++ {
		payload = AppendString(payload, "argument")
		payload = append(payload, bytes.Repeat([]byte{byte(0xA0 + i)}, MaxChatSignatureLength)...)
	}
	payload = AppendVarInt(payload, lastSeenOffset)
	payload = append(payload, acknowledged[:]...)
	payload = append(payload, checksum)
	return f35ProtoPacket(PlayServerboundPacketIDChatCommandSigned, payload)
}

// TestF35ProtoParseSignedChatCommand 验证带签名命令的完整布局：
// 命令文本、时间戳、盐、参数签名、LastSeenMessages.Update（偏移/位图/校验和）。
func TestF35ProtoParseSignedChatCommand(t *testing.T) {
	acknowledged := [3]byte{0x01, 0x02, 0x03}
	packet := f35ProtoSignedCommandPacket("give @s stone", 123456789, -42, 2, 3, acknowledged, 0x7F)
	command, err := ParseSignedChatCommand(packet)
	if err != nil {
		t.Fatalf("ParseSignedChatCommand: %v", err)
	}
	if command.Command != "give @s stone" || command.Timestamp != 123456789 || command.Salt != -42 {
		t.Fatalf("命令字段 = %+v", command)
	}
	if len(command.ArgumentSignatures) != 2 {
		t.Fatalf("参数签名数量 = %d, want 2", len(command.ArgumentSignatures))
	}
	for i, argument := range command.ArgumentSignatures {
		if argument.Name != "argument" {
			t.Fatalf("参数 %d 名称 = %q", i, argument.Name)
		}
		if len(argument.Signature) != MaxChatSignatureLength || argument.Signature[0] != byte(0xA0+i) {
			t.Fatalf("参数 %d 签名 = %x", i, argument.Signature)
		}
	}
	if command.LastSeenOffset != 3 || command.LastSeenAcknowledged != acknowledged || command.LastSeenChecksum != 0x7F {
		t.Fatalf("last seen = offset %d acked %x checksum %#x", command.LastSeenOffset, command.LastSeenAcknowledged, command.LastSeenChecksum)
	}

	// 零参数签名合法（原版 ArgumentSignatures.EMPTY）。
	empty, err := ParseSignedChatCommand(f35ProtoSignedCommandPacket("list", 0, 0, 0, 0, [3]byte{}, 1))
	if err != nil || len(empty.ArgumentSignatures) != 0 {
		t.Fatalf("零参数命令 = %+v, %v", empty, err)
	}

	// 签名数量超过原版 ArgumentSignatures 上限（8）。
	tooMany := f35ProtoSignedCommandPacket("list", 0, 0, MaxSignedChatCommandArgumentSignatures+1, 0, [3]byte{}, 1)
	if _, err := ParseSignedChatCommand(tooMany); err == nil {
		t.Fatal("超过参数签名上限应报错")
	}
	// 截断的 256 字节参数签名。
	truncated := f35ProtoPacket(PlayServerboundPacketIDChatCommandSigned, AppendString(nil, "list"))
	truncated = AppendInt64(truncated, 0)
	truncated = AppendInt64(truncated, 0)
	truncated = AppendVarInt(truncated, 1)
	truncated = AppendString(truncated, "arg")
	truncated = append(truncated, make([]byte, MaxChatSignatureLength-1)...)
	if _, err := ParseSignedChatCommand(truncated); err == nil {
		t.Fatal("截断的参数签名应报错")
	}
	// 缺少确认窗口更新。
	missingUpdate := f35ProtoPacket(PlayServerboundPacketIDChatCommandSigned, AppendString(nil, "list"))
	missingUpdate = AppendInt64(missingUpdate, 0)
	missingUpdate = AppendInt64(missingUpdate, 0)
	missingUpdate = AppendVarInt(missingUpdate, 0)
	if _, err := ParseSignedChatCommand(missingUpdate); err == nil {
		t.Fatal("缺少 LastSeenMessages.Update 应报错")
	}
	// 尾部多余字节。
	trailing := append(f35ProtoSignedCommandPacket("list", 0, 0, 0, 0, [3]byte{}, 1), 0x00)
	if _, err := ParseSignedChatCommand(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	// 空命令与错误包 ID。
	emptyCommand := f35ProtoSignedCommandPacket("", 0, 0, 0, 0, [3]byte{}, 1)
	if _, err := ParseSignedChatCommand(emptyCommand); err == nil {
		t.Fatal("空命令应报错")
	}
	if _, err := ParseSignedChatCommand(f35ProtoPacket(PlayServerboundPacketIDChatCommand, AppendString(nil, "list"))); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}
