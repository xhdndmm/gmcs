//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// appendCookieResponseForTest 编码一个 Cookie Response（用于协议层测试）。
func appendCookieResponseForTest(packetID int32, key string, present bool, payload []byte) []byte {
	packet := AppendVarInt(nil, packetID)
	packet = AppendString(packet, key)
	if !present {
		return AppendBool(packet, false)
	}
	packet = AppendBool(packet, true)
	packet = AppendVarInt(packet, int32(len(payload)))
	return append(packet, payload...)
}

// TestParseCookieResponse 验证 Cookie Response 的合法负载、空负载、缺失负载、
// 超长/截断/尾部字节与非法 key。
func TestParseCookieResponse(t *testing.T) {
	// 合法的非空 payload：配置阶段与 Play 阶段的包 ID 都接受。
	for _, packetID := range []int32{ConfigServerboundPacketIDCookieResponse, PlayServerboundPacketIDCookieResponse} {
		packet := appendCookieResponseForTest(packetID, "gmcs:test", true, []byte{1, 2, 3})
		response, err := ParseCookieResponse(packet)
		if err != nil {
			t.Fatalf("packet ID %#x: %v", packetID, err)
		}
		if response.Key != "gmcs:test" || !response.HasPayload || string(response.Payload) != "\x01\x02\x03" {
			t.Fatalf("packet ID %#x: response = %+v", packetID, response)
		}
	}

	// 空字节数组是“存在但为空”的 cookie，与缺失负载（false）不同。
	empty := appendCookieResponseForTest(PlayServerboundPacketIDCookieResponse, "minecraft:empty", true, nil)
	response, err := ParseCookieResponse(empty)
	if err != nil || response.Key != "minecraft:empty" || !response.HasPayload || len(response.Payload) != 0 {
		t.Fatalf("empty payload = %+v (err=%v)", response, err)
	}

	// 缺失负载表示客户端没有该 cookie。
	absent := appendCookieResponseForTest(ConfigServerboundPacketIDCookieResponse, "gmcs:absent", false, nil)
	response, err = ParseCookieResponse(absent)
	if err != nil || response.Key != "gmcs:absent" || response.HasPayload || response.Payload != nil {
		t.Fatalf("absent payload = %+v (err=%v)", response, err)
	}

	// 超长负载按长度上限拒绝，不按声明长度分配。
	oversized := AppendVarInt(nil, PlayServerboundPacketIDCookieResponse)
	oversized = AppendString(oversized, "gmcs:big")
	oversized = AppendBool(oversized, true)
	oversized = AppendVarInt(oversized, MaxCookiePayloadSize+1)
	if _, err := ParseCookieResponse(oversized); err == nil {
		t.Fatal("超长 cookie payload 应返回错误")
	}

	// 截断负载。
	truncated := AppendVarInt(nil, PlayServerboundPacketIDCookieResponse)
	truncated = AppendString(truncated, "gmcs:short")
	truncated = AppendBool(truncated, true)
	truncated = AppendVarInt(truncated, 3)
	truncated = append(truncated, 1, 2)
	if _, err := ParseCookieResponse(truncated); err == nil {
		t.Fatal("截断 cookie payload 应返回错误")
	}

	// 尾部多余字节。
	trailing := appendCookieResponseForTest(PlayServerboundPacketIDCookieResponse, "gmcs:trail", true, []byte{1})
	trailing = append(trailing, 0)
	if _, err := ParseCookieResponse(trailing); err == nil {
		t.Fatal("尾部多余字节应返回错误")
	}

	// 缺少 payload 存在标志。
	missingFlag := AppendVarInt(nil, PlayServerboundPacketIDCookieResponse)
	missingFlag = AppendString(missingFlag, "gmcs:flag")
	if _, err := ParseCookieResponse(missingFlag); err == nil {
		t.Fatal("缺少 payload 标志应返回错误")
	}

	// 错误的包 ID、非法 Identifier key、非法存在标志。
	if _, err := ParseCookieResponse(AppendVarInt(nil, PlayServerboundPacketIDKeepAlive)); err == nil {
		t.Fatal("错误包 ID 应返回错误")
	}
	badKey := appendCookieResponseForTest(PlayServerboundPacketIDCookieResponse, "Bad Key!", false, nil)
	if _, err := ParseCookieResponse(badKey); err == nil {
		t.Fatal("非法 cookie key 应返回错误")
	}
	badFlag := AppendVarInt(nil, PlayServerboundPacketIDCookieResponse)
	badFlag = AppendString(badFlag, "gmcs:flag")
	badFlag = append(badFlag, 0x02)
	if _, err := ParseCookieResponse(badFlag); err == nil {
		t.Fatal("非法 payload 存在标志应返回错误")
	}
}

// TestCookieIdentifierValidation 验证 Identifier 语法（命名空间缺省、
// 字符集、空路径与长度上限）。
func TestCookieIdentifierValidation(t *testing.T) {
	valid := []string{"gmcs:test", "test", "minecraft:a/b.c-d_e", "a:b"}
	for _, key := range valid {
		if !ValidIdentifier(key) {
			t.Fatalf("%q 应被视为合法 Identifier", key)
		}
	}
	invalid := []string{"", ":path", "ns:", "Bad:key", "ns:Bad", "ns:key!", "ns/with:slash"}
	for _, key := range invalid {
		if ValidIdentifier(key) {
			t.Fatalf("%q 应被视为非法 Identifier", key)
		}
	}
}

// TestServerboundLayoutCookieResponse 覆盖 Cookie Response（配置 0x01 /
// Play 0x14）：Identifier + bool + VarInt 长度 + 负载。
func TestServerboundLayoutCookieResponse(t *testing.T) {
	for _, packetID := range []int32{ConfigServerboundPacketIDCookieResponse, PlayServerboundPacketIDCookieResponse} {
		packet := appendCookieResponseForTest(packetID, "gmcs:test", true, []byte{0xAA, 0xBB})
		response, err := ParseCookieResponse(packet)
		if err != nil {
			t.Fatalf("packet ID %#x: %v", packetID, err)
		}
		if response.Key != "gmcs:test" || !response.HasPayload || len(response.Payload) != 2 ||
			response.Payload[0] != 0xAA || response.Payload[1] != 0xBB {
			t.Fatalf("packet ID %#x: response = %+v", packetID, response)
		}
	}
}
