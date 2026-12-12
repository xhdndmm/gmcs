//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"
)

// f33ProtoPacket 拼接包 ID 与负载，供本文件构造 serverbound 数据包。
func f33ProtoPacket(packetID int32, payload []byte) []byte {
	packet := AppendVarInt(nil, packetID)
	return append(packet, payload...)
}

// TestF33ProtoParsePlayerAbilities 验证 Player Abilities（0x27）的 flags 字节：
// 只有 bit 0x02 是 FLAG_FLYING，其余位读入后丢弃；截断/尾部多余字节被拒绝。
func TestF33ProtoParsePlayerAbilities(t *testing.T) {
	cases := []struct {
		name   string
		flags  byte
		flying bool
	}{
		{name: "flying", flags: 0x02, flying: true},
		{name: "not_flying", flags: 0x00, flying: false},
		{name: "other_bits", flags: 0xFD, flying: false},
		{name: "flying_with_other_bits", flags: 0xFF, flying: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			packet := f33ProtoPacket(PlayServerboundPacketIDPlayerAbilities, []byte{tc.flags})
			flying, err := ParsePlayerAbilities(packet)
			if err != nil {
				t.Fatalf("ParsePlayerAbilities(%#x): %v", tc.flags, err)
			}
			if flying != tc.flying {
				t.Fatalf("flying = %v, want %v", flying, tc.flying)
			}
		})
	}
	if _, err := ParsePlayerAbilities(f33ProtoPacket(PlayServerboundPacketIDPlayerAbilities, nil)); err == nil {
		t.Fatal("缺少 flags 字节应报错")
	}
	if _, err := ParsePlayerAbilities(f33ProtoPacket(PlayServerboundPacketIDPlayerAbilities, []byte{0x02, 0x00})); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, err := ParsePlayerAbilities(f33ProtoPacket(PlayServerboundPacketIDPingRequest, []byte{0x02})); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF33ProtoParseCustomPayload 验证 Configuration 0x02 / Play 0x15 两个阶段的
// Custom Payload 共用布局：Identifier 通道 + 剩余负载；非法通道/超长负载被拒绝。
func TestF33ProtoParseCustomPayload(t *testing.T) {
	brandData := AppendString(nil, "gmcs-f33")
	configPayload := AppendString(nil, "minecraft:brand")
	configPayload = append(configPayload, brandData...)
	payload, err := ParseCustomPayload(f33ProtoPacket(ConfigServerboundPacketIDPluginMessage, configPayload))
	if err != nil {
		t.Fatalf("ParseCustomPayload(config): %v", err)
	}
	if payload.Channel != "minecraft:brand" || !bytes.Equal(payload.Data, brandData) {
		t.Fatalf("config payload = %+v, want channel minecraft:brand data %x", payload, brandData)
	}
	if brand, err := ParseClientBrand(payload.Data); err != nil || brand != "gmcs-f33" {
		t.Fatalf("ParseClientBrand = %q, %v", brand, err)
	}

	playData := []byte{0x01, 0x02, 0x03}
	playPayload := AppendString(nil, "example:probe")
	playPayload = append(playPayload, playData...)
	payload, err = ParseCustomPayload(f33ProtoPacket(PlayServerboundPacketIDCustomPayload, playPayload))
	if err != nil {
		t.Fatalf("ParseCustomPayload(play): %v", err)
	}
	if payload.Channel != "example:probe" || !bytes.Equal(payload.Data, playData) {
		t.Fatalf("play payload = %+v", payload)
	}

	// 空负载是合法的（通道存在、零字节数据）。
	empty := AppendString(nil, "minecraft:brand")
	payload, err = ParseCustomPayload(f33ProtoPacket(PlayServerboundPacketIDCustomPayload, empty))
	if err != nil || len(payload.Data) != 0 {
		t.Fatalf("空负载应被接受：%+v, %v", payload, err)
	}

	// 非法 Identifier（大写）与超长负载被拒绝。
	badChannel := AppendString(nil, "Example:Probe")
	if _, err := ParseCustomPayload(f33ProtoPacket(PlayServerboundPacketIDCustomPayload, badChannel)); err == nil {
		t.Fatal("非法通道名应报错")
	}
	oversized := AppendString(nil, "example:probe")
	oversized = append(oversized, make([]byte, MaxCustomPayloadSize+1)...)
	if _, err := ParseCustomPayload(f33ProtoPacket(PlayServerboundPacketIDCustomPayload, oversized)); err == nil {
		t.Fatal("超过 MaxCustomPayloadSize 的负载应报错")
	}
	if _, err := ParseCustomPayload(f33ProtoPacket(PlayServerboundPacketIDChatAck, empty)); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
	if _, err := ParseCustomPayload(f33ProtoPacket(PlayServerboundPacketIDCustomPayload, AppendString(nil, "minecraft:brand")[:1])); err == nil {
		t.Fatal("截断的通道名应报错")
	}
}

// TestF33ProtoParseClientBrand 验证 BrandPayload 是单个字符串，尾部字节被拒绝。
func TestF33ProtoParseClientBrand(t *testing.T) {
	data := AppendString(nil, "vanilla")
	if brand, err := ParseClientBrand(data); err != nil || brand != "vanilla" {
		t.Fatalf("ParseClientBrand = %q, %v", brand, err)
	}
	if _, err := ParseClientBrand(nil); err == nil {
		t.Fatal("缺少长度前缀应报错")
	}
	trailing := append(AppendString(nil, "vanilla"), 0x00)
	if _, err := ParseClientBrand(trailing); err == nil {
		t.Fatal("品牌字符串后的尾部字节应报错")
	}
}

// TestF33ProtoParseChatAck 验证 Chat Ack（0x05）只含一个 VarInt 偏移。
func TestF33ProtoParseChatAck(t *testing.T) {
	for _, value := range []int32{0, 1, 20, 300} {
		packet := f33ProtoPacket(PlayServerboundPacketIDChatAck, AppendVarInt(nil, value))
		got, err := ParseChatAck(packet)
		if err != nil || got != value {
			t.Fatalf("ParseChatAck(%d) = %d, %v", value, got, err)
		}
	}
	if _, err := ParseChatAck(f33ProtoPacket(PlayServerboundPacketIDChatAck, nil)); err == nil {
		t.Fatal("缺少偏移应报错")
	}
	trailing := f33ProtoPacket(PlayServerboundPacketIDChatAck, append(AppendVarInt(nil, 1), 0x00))
	if _, err := ParseChatAck(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, err := ParseChatAck(f33ProtoPacket(PlayServerboundPacketIDBundleItemSelected, AppendVarInt(nil, 1))); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF33ProtoParseSelectBundleItem 验证 Bundle Item Selected（0x02）的
// 窗口槽位与条目下标两个 VarInt；负数由上层按原版 toggle 语义处理。
func TestF33ProtoParseSelectBundleItem(t *testing.T) {
	payload := AppendVarInt(nil, 36)
	payload = AppendVarInt(payload, 1)
	slot, index, err := ParseSelectBundleItem(f33ProtoPacket(PlayServerboundPacketIDBundleItemSelected, payload))
	if err != nil || slot != 36 || index != 1 {
		t.Fatalf("ParseSelectBundleItem = (%d, %d), %v", slot, index, err)
	}
	negative := AppendVarInt(nil, 0)
	negative = AppendVarInt(negative, -1)
	if _, index, err = ParseSelectBundleItem(f33ProtoPacket(PlayServerboundPacketIDBundleItemSelected, negative)); err != nil || index != -1 {
		t.Fatalf("负下标应原样返回：index=%d, err=%v", index, err)
	}
	if _, _, err := ParseSelectBundleItem(f33ProtoPacket(PlayServerboundPacketIDBundleItemSelected, AppendVarInt(nil, 1))); err == nil {
		t.Fatal("缺少条目下标应报错")
	}
	trailing := f33ProtoPacket(PlayServerboundPacketIDBundleItemSelected, append(payload, 0x00))
	if _, _, err := ParseSelectBundleItem(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
}

// TestF33ProtoParsePingRequest 验证 Ping Request（0x25）的 int64 时间戳。
func TestF33ProtoParsePingRequest(t *testing.T) {
	const value = int64(0x1122334455667788)
	packet := f33ProtoPacket(PlayServerboundPacketIDPingRequest, AppendInt64(nil, value))
	got, err := ParsePingRequest(packet)
	if err != nil || got != value {
		t.Fatalf("ParsePingRequest = %#x, %v", got, err)
	}
	if _, err := ParsePingRequest(f33ProtoPacket(PlayServerboundPacketIDPingRequest, nil)); err == nil {
		t.Fatal("缺少 int64 应报错")
	}
	truncated := f33ProtoPacket(PlayServerboundPacketIDPingRequest, make([]byte, 7))
	if _, err := ParsePingRequest(truncated); err == nil {
		t.Fatal("截断的 int64 应报错")
	}
	trailing := f33ProtoPacket(PlayServerboundPacketIDPingRequest, append(AppendInt64(nil, value), 0x00))
	if _, err := ParsePingRequest(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
}

// TestF33ProtoEncodePongResponse 验证 Pong Response（clientbound 0x3C）回声 int64。
func TestF33ProtoEncodePongResponse(t *testing.T) {
	const value = int64(-0x0102030405060708)
	packet := EncodePongResponse(value)
	packetID, offset, err := DecodeVarInt(packet)
	if err != nil || packetID != PlayPacketIDPongResponse {
		t.Fatalf("packet ID = %#x, %v", packetID, err)
	}
	got, offset, err := DecodeInt64(packet, offset)
	if err != nil || got != value {
		t.Fatalf("pong value = %#x, %v", got, err)
	}
	if offset != len(packet) {
		t.Fatalf("pong response has %d trailing bytes", len(packet)-offset)
	}
}
