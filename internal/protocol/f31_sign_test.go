//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"strings"
	"testing"
)

// f31SignUpdatePacket 构造一个合法的 Sign Update 包。
func f31SignUpdatePacket(pos [3]int, front bool, lines [4]string) []byte {
	packet := AppendVarInt(nil, int32(PlayServerboundPacketIDSignUpdate))
	packet = AppendInt64(packet, PackPosition(pos[0], pos[1], pos[2]))
	packet = AppendBool(packet, front)
	for _, line := range lines {
		packet = AppendString(packet, line)
	}
	return packet
}

// TestF31SignParseSignUpdateLayout 覆盖 Sign Update（0x3B）的字段布局与边界：
// 打包 BlockPos、isFrontText、4 行 readUtf(384)、尾随字节拒绝。
func TestF31SignParseSignUpdateLayout(t *testing.T) {
	lines := [4]string{"第一行", "", "back line", "emoji 😀"}
	packet := f31SignUpdatePacket([3]int{10, 64, -3}, true, lines)
	update, err := ParseSignUpdate(packet)
	if err != nil {
		t.Fatalf("ParseSignUpdate: %v", err)
	}
	if update.X != 10 || update.Y != 64 || update.Z != -3 {
		t.Fatalf("position = (%d,%d,%d), want (10,64,-3)", update.X, update.Y, update.Z)
	}
	if !update.Front {
		t.Fatal("isFrontText = false, want true")
	}
	if update.Lines != lines {
		t.Fatalf("lines = %q, want %q", update.Lines, lines)
	}

	// 错误包 ID：使用 Swing Arm（0x3C）的 ID + Sign Update 负载。
	wrongID := f31SignUpdatePacket([3]int{0, 0, 0}, false, [4]string{})
	wrongID[0] = byte(PlayServerboundPacketIDSwingArm)
	if _, err := ParseSignUpdate(wrongID); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}

	// 截断：少最后一行（只编码 3 行）。
	truncated := AppendVarInt(nil, int32(PlayServerboundPacketIDSignUpdate))
	truncated = AppendInt64(truncated, PackPosition(0, 0, 0))
	truncated = AppendBool(truncated, false)
	truncated = AppendString(truncated, "a")
	truncated = AppendString(truncated, "b")
	truncated = AppendString(truncated, "c")
	if _, err := ParseSignUpdate(truncated); err == nil {
		t.Fatal("截断的 Sign Update 应返回错误")
	}

	// 尾随字节。
	if _, err := ParseSignUpdate(append(packet, 0x00)); err == nil {
		t.Fatal("尾随字节应返回错误")
	}

	// 单行上限 384 个 UTF-16 code unit：384 个 ASCII 字符接受，385 拒绝。
	atLimit := [4]string{strings.Repeat("a", SignTextLineMaxLength)}
	if _, err := ParseSignUpdate(f31SignUpdatePacket([3]int{0, 0, 0}, true, atLimit)); err != nil {
		t.Fatalf("384 字符行应被接受：%v", err)
	}
	overLimit := [4]string{strings.Repeat("a", SignTextLineMaxLength+1)}
	if _, err := ParseSignUpdate(f31SignUpdatePacket([3]int{0, 0, 0}, true, overLimit)); err == nil {
		t.Fatal("385 字符行应被拒绝")
	}

	// 补充平面字符按 2 个 UTF-16 code unit 计数（对齐 Java String.length）。
	emojiAtLimit := [4]string{strings.Repeat("😀", SignTextLineMaxLength/2)}
	if _, err := ParseSignUpdate(f31SignUpdatePacket([3]int{0, 0, 0}, true, emojiAtLimit)); err != nil {
		t.Fatalf("192 个 emoji（384 code unit）应被接受：%v", err)
	}
	emojiOverLimit := [4]string{strings.Repeat("😀", SignTextLineMaxLength/2+1)}
	if _, err := ParseSignUpdate(f31SignUpdatePacket([3]int{0, 0, 0}, true, emojiOverLimit)); err == nil {
		t.Fatal("193 个 emoji（386 code unit）应被拒绝")
	}

	// 非法 UTF-8 行内容。
	invalid := AppendVarInt(nil, int32(PlayServerboundPacketIDSignUpdate))
	invalid = AppendInt64(invalid, PackPosition(0, 0, 0))
	invalid = AppendBool(invalid, true)
	invalid = AppendVarInt(invalid, 1)
	invalid = append(invalid, 0xFF)
	invalid = AppendString(invalid, "")
	invalid = AppendString(invalid, "")
	invalid = AppendString(invalid, "")
	if _, err := ParseSignUpdate(invalid); err == nil {
		t.Fatal("非法 UTF-8 行应返回错误")
	}
}

// TestF31SignEncodeOpenSignEditor 覆盖 Open Sign Editor（0x3A）：
// 打包 BlockPos + isFrontText，无尾随字节。
func TestF31SignEncodeOpenSignEditor(t *testing.T) {
	for _, front := range []bool{true, false} {
		packet := EncodeOpenSignEditor(10, 64, -3, front)
		id, offset, err := DecodeVarInt(packet)
		if err != nil || id != PlayPacketIDOpenSignEditor {
			t.Fatalf("packet id = %#x (err=%v), want %#x", id, err, PlayPacketIDOpenSignEditor)
		}
		position, offset, err := DecodeInt64(packet, offset)
		if err != nil {
			t.Fatal(err)
		}
		x, y, z := UnpackPosition(position)
		if x != 10 || y != 64 || z != -3 {
			t.Fatalf("position = (%d,%d,%d), want (10,64,-3)", x, y, z)
		}
		got, offset, err := DecodeBool(packet, offset)
		if err != nil || got != front {
			t.Fatalf("isFrontText = %v (err=%v), want %v", got, err, front)
		}
		if offset != len(packet) {
			t.Fatalf("Open Sign Editor 有 %d 字节尾随数据", len(packet)-offset)
		}
	}
}
