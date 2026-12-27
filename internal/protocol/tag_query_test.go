//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"

	"gmcs/internal/mcnbt"
)

func TestEncodeAndParseTagQueryResponse(t *testing.T) {
	// 1. 空结果（nil -> TAG_End 0x00）
	emptyPkt := EncodeTagQueryResponse(42, nil)
	txID, raw, err := ParseTagQueryResponse(emptyPkt)
	if err != nil {
		t.Fatalf("ParseTagQueryResponse(empty): %v", err)
	}
	if txID != 42 {
		t.Fatalf("transactionID = %d, want 42", txID)
	}
	if !bytes.Equal(raw, []byte{mcnbt.TagEnd}) {
		t.Fatalf("empty payload = %x, want [00]", raw)
	}
	compound, err := mcnbt.DecodeNetwork(raw)
	if err != nil || compound != nil {
		t.Fatalf("DecodeNetwork(empty) = (%v, %v), want (nil, nil)", compound, err)
	}

	// 2. 携带网络 NBT 复合标签
	want := mcnbt.Compound{
		"id":      "minecraft:chest",
		"x":       int32(1),
		"y":       int32(64),
		"z":       int32(2),
		"Command": "say hi",
	}
	nbtBytes, err := mcnbt.EncodeNetwork(want)
	if err != nil {
		t.Fatalf("EncodeNetwork: %v", err)
	}
	pkt := EncodeTagQueryResponse(99, nbtBytes)
	txID, raw, err = ParseTagQueryResponse(pkt)
	if err != nil {
		t.Fatalf("ParseTagQueryResponse(compound): %v", err)
	}
	if txID != 99 {
		t.Fatalf("transactionID = %d, want 99", txID)
	}
	got, err := mcnbt.DecodeNetwork(raw)
	if err != nil {
		t.Fatalf("DecodeNetwork: %v", err)
	}
	if got["id"] != "minecraft:chest" || got["Command"] != "say hi" || got["y"] != int32(64) {
		t.Fatalf("unexpected decoded compound: %v", got)
	}

	// 3. 非法包拒绝
	if _, _, err := ParseTagQueryResponse(AppendVarInt(nil, PlayPacketIDTagQuery)); err == nil {
		t.Fatal("truncated tag query response should fail")
	}
	if _, _, err := ParseTagQueryResponse(AppendVarInt(AppendVarInt(nil, PlayPacketIDTagQuery), 1)); err == nil {
		t.Fatal("tag query response missing nbt should fail")
	}
}
