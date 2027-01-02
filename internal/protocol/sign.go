//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"unicode/utf8"
)

// 告示牌相关的 Play 阶段包（1.21.11，协议 774）。
//
// 原版依据：
//   - ServerboundSignUpdatePacket（serverbound 0x3B）：
//     BlockPos + isFrontText（boolean）+ 4 × readUtf(384)。
//   - ClientboundOpenSignEditorPacket（clientbound 0x3A）：
//     BlockPos + isFrontText（boolean）。
//
// 位置都使用协议里的打包 BlockPos（PackPosition），不是三个 int32。
const (
	// PlayServerboundPacketIDSignUpdate 是 Sign Update（serverbound，0x3B）。
	PlayServerboundPacketIDSignUpdate = 0x3B
	// PlayPacketIDOpenSignEditor 是 Open Sign Editor（clientbound，0x3A）。
	PlayPacketIDOpenSignEditor = 0x3A
	// SignTextLineMaxLength 是告示牌单行文本的最大长度（原版 readUtf(384)）。
	// 原版按 Java UTF-16 code unit 计数，见 signTextLineLength。
	SignTextLineMaxLength = 384
)

// SignUpdate 是 Sign Update 包的解析结果：方块位置、编辑的是正面还是背面，
// 以及四行文本。Lines 的顺序与原版一致（下标 0 是编辑器第一行）。
type SignUpdate struct {
	X, Y, Z int
	Front   bool
	Lines   [4]string
}

// ParseSignUpdate 解析 Sign Update（serverbound 0x3B）。
//
// 校验规则对照 1.21.11 ServerboundSignUpdatePacket 的 StreamCodec：
//   - 包 ID 必须匹配；
//   - BlockPos 是打包 int64；
//   - isFrontText 是 1 字节布尔（非 0 即 true，与原版 readBoolean 一致）；
//   - 恰好 4 行，每行 ≤ 384 个 UTF-16 code unit；行长度为 VarInt 字节长度，
//     内容必须是合法 UTF-8；
//   - 四行之后不允许有尾随字节。
func ParseSignUpdate(packet []byte) (SignUpdate, error) {
	var update SignUpdate
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDSignUpdate {
		return update, fmt.Errorf("invalid sign update packet")
	}
	position, offset, err := DecodeInt64(packet, offset)
	if err != nil {
		return update, err
	}
	update.X, update.Y, update.Z = UnpackPosition(position)
	if update.Front, offset, err = DecodeBool(packet, offset); err != nil {
		return update, err
	}
	for index := range update.Lines {
		length, start, err := decodeVarIntAt(packet, offset)
		if err != nil {
			return update, err
		}
		if length < 0 || int(length) > len(packet)-start {
			return update, fmt.Errorf("string length out of range")
		}
		end := start + int(length)
		lineBytes := packet[start:end]
		offset = end
		ascii := true
		for i := 0; i < len(lineBytes); i++ {
			b := lineBytes[i]
			if b < 0x20 || b == 0x7f {
				return update, fmt.Errorf("sign line %d contains control character", index)
			}
			if b >= 0x80 {
				ascii = false
				break
			}
		}
		if ascii {
			if len(lineBytes) > SignTextLineMaxLength {
				return update, fmt.Errorf("sign line %d exceeds %d characters", index, SignTextLineMaxLength)
			}
			update.Lines[index] = string(lineBytes)
			continue
		}
		if !utf8.Valid(lineBytes) {
			return update, fmt.Errorf("string is not valid UTF-8")
		}
		line := string(lineBytes)
		if signTextLineLength(line) > SignTextLineMaxLength {
			return update, fmt.Errorf("sign line %d exceeds %d characters", index, SignTextLineMaxLength)
		}
		for _, r := range line {
			if r < 0x20 || r == 0x7f {
				return update, fmt.Errorf("sign line %d contains control character", index)
			}
		}
		update.Lines[index] = line
	}
	if offset != len(packet) {
		return update, fmt.Errorf("sign update packet has %d trailing bytes", len(packet)-offset)
	}
	return update, nil
}

// signTextLineLength 返回字符串的 UTF-16 code unit 数，对齐原版
// FriendlyByteBuf.readUtf(maxLength) 的 Java String.length() 上限。
// 补充平面字符（如 emoji）在 Java 中占 2 个 code unit。
func signTextLineLength(value string) int {
	for i := 0; i < len(value); i++ {
		if value[i] >= 0x80 {
			length := i
			for _, r := range value[i:] {
				if r > 0xFFFF {
					length += 2
				} else {
					length++
				}
			}
			return length
		}
	}
	return len(value)
}

// EncodeOpenSignEditor 编码 Open Sign Editor（clientbound 0x3A）：
// 打包 BlockPos + isFrontText（boolean）。
func EncodeOpenSignEditor(x, y, z int, front bool) []byte {
	packet := make([]byte, 10)
	packet[0] = PlayPacketIDOpenSignEditor
	binary.BigEndian.PutUint64(packet[1:], uint64(PackPosition(x, y, z)))
	if front {
		packet[9] = 0x01
	}
	return packet
}
