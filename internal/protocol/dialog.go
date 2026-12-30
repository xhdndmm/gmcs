//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"fmt"
	"io"
	"unicode/utf8"
)

// 1.21.11（协议 774）Dialogs 对话框协议包 ID。
const (
	// Configuration 阶段 clientbound
	ConfigPacketIDClearDialog = 0x11 // 17
	ConfigPacketIDShowDialog  = 0x12 // 18

	// Play 阶段 clientbound
	PlayPacketIDClearDialog = 0x89 // 137
	PlayPacketIDShowDialog  = 0x8A // 138

	// Play 阶段 serverbound
	PlayServerboundPacketIDCustomClickAction = 0x41
)

// CustomClickAction 表示客户端通过对话框按钮或聊天点击触发的自定义动作上报。
type CustomClickAction struct {
	ID         string
	HasPayload bool
	PayloadNBT []byte
}

// EncodeConfigClearDialog 编码配置阶段 Clear Dialog 包（0x11，无载荷）。
func EncodeConfigClearDialog() []byte {
	return AppendVarInt(nil, ConfigPacketIDClearDialog)
}

// EncodeConfigShowDialog 编码配置阶段 Show Dialog 包（0x12，内联匿名 NBT Compound）。
func EncodeConfigShowDialog(inlineNBT []byte) []byte {
	out := AppendVarInt(nil, ConfigPacketIDShowDialog)
	if len(inlineNBT) == 0 {
		// 空匿名 Compound：tagType=10 + TAG_End(0)
		out = append(out, 0x0a, 0x00)
		return out
	}
	return append(out, inlineNBT...)
}

// EncodePlayClearDialog 编码 Play 阶段 Clear Dialog 包（0x89，无载荷）。
func EncodePlayClearDialog() []byte {
	return AppendVarInt(nil, PlayPacketIDClearDialog)
}

// EncodePlayShowDialog 编码 Play 阶段 Show Dialog 包（0x8A，Holder<Dialog>）：
//   - registryID >= 0：写入 VarInt(registryID + 1)，引用同步注册表 minecraft:dialog 中的条目；
//   - registryID < 0：写入 VarInt(0) + 内联匿名 NBT Compound。
func EncodePlayShowDialog(registryID int32, inlineNBT []byte) []byte {
	out := AppendVarInt(nil, PlayPacketIDShowDialog)
	if registryID >= 0 {
		return AppendVarInt(out, registryID+1)
	}
	out = AppendVarInt(out, 0)
	if len(inlineNBT) == 0 {
		return append(out, 0x0a, 0x00)
	}
	return append(out, inlineNBT...)
}

// DecodeCustomClickAction 解码客户端上报的 custom_click_action（Identifier + Optional Anonymous NBT）。
func DecodeCustomClickAction(payload []byte) (CustomClickAction, error) {
	r := bytes.NewReader(payload)
	strLen, err := ReadVarInt(r)
	if err != nil {
		return CustomClickAction{}, fmt.Errorf("custom_click_action id len: %w", err)
	}
	if strLen < 0 || strLen > 32767 {
		return CustomClickAction{}, fmt.Errorf("custom_click_action id len out of range: %d", strLen)
	}
	if int(strLen) > r.Len() {
		return CustomClickAction{}, fmt.Errorf("custom_click_action id truncated: need %d, have %d", strLen, r.Len())
	}
	idBuf := make([]byte, strLen)
	if _, err := io.ReadFull(r, idBuf); err != nil {
		return CustomClickAction{}, fmt.Errorf("custom_click_action id: %w", err)
	}
	if !utf8.Valid(idBuf) {
		return CustomClickAction{}, fmt.Errorf("custom_click_action id is not valid UTF-8")
	}
	id := string(idBuf)
	if !ValidIdentifier(id) {
		return CustomClickAction{}, fmt.Errorf("custom_click_action id is not a valid identifier: %q", id)
	}
	flag, err := r.ReadByte()
	if err != nil {
		return CustomClickAction{}, fmt.Errorf("custom_click_action has_payload: %w", err)
	}
	if flag > 1 {
		return CustomClickAction{}, fmt.Errorf("custom_click_action invalid has_payload flag: %d", flag)
	}
	act := CustomClickAction{
		ID:         id,
		HasPayload: flag == 1,
	}
	if act.HasPayload {
		const maxCustomClickPayloadBytes = 64 * 1024
		rest, err := io.ReadAll(io.LimitReader(r, maxCustomClickPayloadBytes+1))
		if err != nil {
			return CustomClickAction{}, fmt.Errorf("custom_click_action payload: %w", err)
		}
		if len(rest) > maxCustomClickPayloadBytes {
			return CustomClickAction{}, fmt.Errorf("custom_click_action payload exceeds %d bytes", maxCustomClickPayloadBytes)
		}
		if len(rest) > 0 {
			end, err := SkipNBT(rest, 0)
			if err != nil || end != len(rest) {
				return CustomClickAction{}, fmt.Errorf("custom_click_action payload invalid NBT")
			}
		}
		act.PayloadNBT = rest
	}
	return act, nil
}

// ParseCustomClickAction 解析带包 ID 前缀的 Play 阶段 custom_click_action 上行包（0x41）。
func ParseCustomClickAction(packet []byte) (CustomClickAction, error) {
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayServerboundPacketIDCustomClickAction {
		return CustomClickAction{}, fmt.Errorf("invalid custom_click_action packet")
	}
	return DecodeCustomClickAction(packet[offset:])
}
