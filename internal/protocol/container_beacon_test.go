//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// TestParseSetBeaconEffect 验证 1.21.11 Set Beacon Effect（0x33）的两个
// Prefixed Optional VarInt 字段（布尔存在标志 + mob effect 注册表 ID）。
func TestParseSetBeaconEffect(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDSetBeacon)
	packet = AppendBool(packet, true)
	packet = AppendVarInt(packet, 1) // speed
	packet = AppendBool(packet, true)
	packet = AppendVarInt(packet, 10)
	primary, hasPrimary, secondary, hasSecondary, err := ParseSetBeaconEffect(packet)
	if err != nil {
		t.Fatalf("ParseSetBeaconEffect: %v", err)
	}
	if !hasPrimary || primary != 1 || !hasSecondary || secondary != 10 {
		t.Fatalf("effects = (%d,%v,%d,%v), want (1,true,10,true)", primary, hasPrimary, secondary, hasSecondary)
	}

	// 副效果缺失：布尔 0 之后不再读取 VarInt。
	packet = AppendVarInt(nil, PlayServerboundPacketIDSetBeacon)
	packet = AppendBool(packet, true)
	packet = AppendVarInt(packet, 3)
	packet = AppendBool(packet, false)
	primary, hasPrimary, secondary, hasSecondary, err = ParseSetBeaconEffect(packet)
	if err != nil || !hasPrimary || primary != 3 || hasSecondary || secondary != 0 {
		t.Fatalf("missing secondary = (%d,%v,%d,%v,%v), want (3,true,0,false,nil)", primary, hasPrimary, secondary, hasSecondary, err)
	}
}

// TestParseSetBeaconEffectRejectsMalformed 验证错误包 ID、非 0/1 的存在标志、
// 截断的 VarInt 与尾部多余字节都被拒绝。
func TestParseSetBeaconEffectRejectsMalformed(t *testing.T) {
	valid := func() []byte {
		packet := AppendVarInt(nil, PlayServerboundPacketIDSetBeacon)
		packet = AppendBool(packet, true)
		packet = AppendVarInt(packet, 1)
		packet = AppendBool(packet, false)
		return packet
	}
	cases := map[string][]byte{
		"wrong packet id": append(AppendVarInt(nil, PlayServerboundPacketIDContainerButtonClick), 0, 0),
		"bad presence":    append(AppendVarInt(nil, PlayServerboundPacketIDSetBeacon), 2),
		"truncated varint": func() []byte {
			p := AppendVarInt(nil, PlayServerboundPacketIDSetBeacon)
			p = AppendBool(p, true)
			return append(p, 0x80)
		}(),
		"trailing bytes": append(valid(), 0),
	}
	for name, packet := range cases {
		if _, _, _, _, err := ParseSetBeaconEffect(packet); err == nil {
			t.Errorf("%s: 期望解析错误，实际通过", name)
		}
	}
}
