//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package mcnbt

import (
	"bytes"
	"compress/gzip"
	"testing"
)

func TestNBTCompoundRoundTripAllTypes(t *testing.T) {
	root := Compound{
		"byte":      int8(-5),
		"short":     int16(1234),
		"int":       int32(123456),
		"long":      int64(1234567890123),
		"float":     float32(1.5),
		"double":    float64(-2.25),
		"bytes":     []byte{1, 2, 3, 4},
		"string":    "hello 世界",
		"intarray":  []int32{1, -2, 3},
		"longarray": []int64{4, -5},
		"list":      []any{"a", "b"},
		"nested":    Compound{"value": int32(7)},
		"compounds": []any{
			Compound{"name": "one", "score": int32(1)},
			Compound{"name": "two", "score": int32(2)},
		},
	}
	raw, err := Encode(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(raw) < 2 || raw[0] != 0x1f || raw[1] != 0x8b {
		t.Fatal("Encode 没有输出 gzip 包装")
	}
	decoded, err := Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	if decoded["string"] != "hello 世界" || decoded["int"] != int32(123456) ||
		decoded["long"] != int64(1234567890123) || decoded["double"] != float64(-2.25) {
		t.Fatalf("标量往返失败：%v", decoded)
	}
	list, ok := decoded["list"].([]any)
	if !ok || len(list) != 2 || list[0] != "a" || list[1] != "b" {
		t.Fatalf("字符串列表往返失败：%v", decoded["list"])
	}
	compounds, ok := decoded["compounds"].([]any)
	if !ok || len(compounds) != 2 {
		t.Fatalf("复合标签列表往返失败：%v", decoded["compounds"])
	}
	second, ok := compounds[1].(Compound)
	if !ok || second["name"] != "two" || second["score"] != int32(2) {
		t.Fatalf("复合标签列表元素错误：%v", compounds[1])
	}
	nested, ok := decoded["nested"].(Compound)
	if !ok || nested["value"] != int32(7) {
		t.Fatalf("嵌套复合标签错误：%v", decoded["nested"])
	}
	// Encode 必须确定性：同一状态编码出相同字节（gzip 头也需固定）。
	again, err := Encode(root)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(raw, again) {
		t.Fatal("Encode 输出不确定")
	}
}

func TestNBTDecodeRejectsMalformed(t *testing.T) {
	cases := map[string][]byte{
		"empty":       {},
		"wrong-root":  {TagByte, 0, 0, 1},
		"truncated":   {TagCompound, 0, 0, TagString, 0, 1, 'a'},
		"bad-list":    {TagCompound, 0, 0, TagList, 0, 1, 'l', TagCompound, 0x7f, 0xff, 0xff, 0xff},
		"bad-array":   {TagCompound, 0, 0, TagByteArray, 0, 1, 'b', 0x7f, 0xff, 0xff, 0xff},
		"unknown-tag": {TagCompound, 0, 0, 99, 0, 1, 'x'},
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := Decode(raw); err == nil {
				t.Fatal("期望解码失败")
			}
		})
	}
	// gzip 炸弹（解压后超过上限）必须被拒绝。
	var bomb bytes.Buffer
	writer := gzip.NewWriter(&bomb)
	_, _ = writer.Write(bytes.Repeat([]byte{0}, 65<<20))
	_ = writer.Close()
	if _, err := Decode(bomb.Bytes()); err == nil {
		t.Fatal("期望 gzip 炸弹被拒绝")
	}
}

func TestNBTNetworkRoundTripAndNull(t *testing.T) {
	// nil 编码为单个 TagEnd（0x00），解码回 nil。
	nullBytes, err := EncodeNetwork(nil)
	if err != nil {
		t.Fatalf("EncodeNetwork(nil): %v", err)
	}
	if len(nullBytes) != 1 || nullBytes[0] != TagEnd {
		t.Fatalf("nil 网络 NBT 期望 [0x00]，得到 %x", nullBytes)
	}
	decodedNull, err := DecodeNetwork(nullBytes)
	if err != nil || decodedNull != nil {
		t.Fatalf("DecodeNetwork(null) = (%v, %v)，期望 (nil, nil)", decodedNull, err)
	}

	root := Compound{
		"id":     "minecraft:chest",
		"x":      int32(10),
		"y":      int32(64),
		"z":      int32(-5),
		"Health": float32(20.0),
		"Tags":   []any{"alpha", "beta"},
		"nested": Compound{"flag": int8(1)},
	}
	raw, err := EncodeNetwork(root)
	if err != nil {
		t.Fatalf("EncodeNetwork: %v", err)
	}
	if len(raw) < 2 || raw[0] != TagCompound {
		t.Fatalf("网络 NBT 根标签错误：%x", raw)
	}
	got, err := DecodeNetwork(raw)
	if err != nil {
		t.Fatalf("DecodeNetwork: %v", err)
	}
	if got["id"] != "minecraft:chest" || got["x"] != int32(10) || got["Health"] != float32(20.0) {
		t.Fatalf("网络 NBT 往返不匹配：%v", got)
	}
	if _, err := DecodeNetwork(append(raw, 0x00)); err == nil {
		t.Fatal("带尾部字节的网络 NBT 应当被拒绝")
	}
}

func TestDecodeListOOMGuardAndDecodeLimited(t *testing.T) {
	// Named root compound "" { "l": TAG_List(TAG_Byte, length=0x7fffffff) }
	malicious := []byte{
		0x0a, 0x00, 0x00, // root compound ""
		0x09, 0x00, 0x01, 'l', // TAG_List "l"
		0x01,                   // TAG_Byte
		0x7f, 0xff, 0xff, 0xff, // 2147483647 elements, 0 remaining bytes
	}
	if _, err := Decode(malicious); err == nil {
		t.Fatal("expected Decode to fail fast on oversized TAG_List without OOM")
	}
	if _, err := DecodeLimited(malicious, 64, 16); err == nil {
		t.Fatal("expected DecodeLimited to fail on oversized TAG_List")
	}

	// Byte and node limit enforcement
	valid, err := Encode(Compound{"k": "hello world"})
	if err != nil {
		t.Fatalf("Encode: %v", err)
	}
	if _, err := DecodeLimited(valid, 4, 100); err == nil {
		t.Fatal("expected DecodeLimited to reject payload exceeding maxBytes")
	}
	if _, err := DecodeLimited(valid, 1024, 1); err == nil {
		t.Fatal("expected DecodeLimited to reject payload exceeding maxNodes")
	}
}
