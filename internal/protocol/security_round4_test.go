//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"math"
	"testing"
)

func TestSecurityRound4MoveVehicleAndUseItemRejectNonFinite(t *testing.T) {
	pkt := AppendVarInt(nil, PlayServerboundPacketIDMoveVehicle)
	pkt = AppendFloat64(pkt, math.NaN())
	pkt = AppendFloat64(pkt, 64)
	pkt = AppendFloat64(pkt, 0)
	pkt = AppendFloat32(pkt, 0)
	pkt = AppendFloat32(pkt, 0)
	pkt = AppendBool(pkt, true)
	if _, err := ParseMoveVehicle(pkt); err == nil {
		t.Fatal("expected ParseMoveVehicle to reject NaN X")
	}

	usePkt := AppendVarInt(nil, PlayServerboundPacketIDUseItem)
	usePkt = AppendVarInt(usePkt, 0)
	usePkt = AppendVarInt(usePkt, 1)
	usePkt = AppendFloat32(usePkt, float32(math.Inf(1)))
	usePkt = AppendFloat32(usePkt, 0)
	if _, err := ParseUseItem(usePkt); err == nil {
		t.Fatal("expected ParseUseItem to reject +Inf yaw")
	}

	useOn := AppendVarInt(nil, PlayServerboundPacketIDUseItemOn)
	useOn = AppendVarInt(useOn, 2)
	useOn = AppendInt64(useOn, PackPosition(0, 64, 0))
	useOn = AppendVarInt(useOn, 1)
	useOn = AppendFloat32(useOn, 0.5)
	useOn = AppendFloat32(useOn, 0.5)
	useOn = AppendFloat32(useOn, 0.5)
	useOn = AppendBool(useOn, false)
	useOn = AppendBool(useOn, false)
	useOn = AppendVarInt(useOn, 1)
	if _, err := ParseUseItemOn(useOn); err == nil {
		t.Fatal("expected ParseUseItemOn to reject invalid hand 2")
	}
}

func TestSecurityRound4DecodeBoolAndCustomClickAction(t *testing.T) {
	if _, _, err := DecodeBool([]byte{1}, -1); err == nil {
		t.Fatal("expected DecodeBool to reject negative offset")
	}

	badUTF8 := AppendVarInt(nil, 2)
	badUTF8 = append(badUTF8, 0xff, 0xfe, 0x00)
	if _, err := DecodeCustomClickAction(badUTF8); err == nil {
		t.Fatal("expected DecodeCustomClickAction to reject invalid UTF-8 ID")
	}

	badNBT := AppendString(nil, "gmcs:test")
	badNBT = append(badNBT, 0x01, 0x0a)
	if _, err := DecodeCustomClickAction(badNBT); err == nil {
		t.Fatal("expected DecodeCustomClickAction to reject truncated NBT payload")
	}
}

func TestSecurityRound4ComponentNestingLimit(t *testing.T) {
	var buildNested func(depth int) []byte
	buildNested = func(depth int) []byte {
		if depth == 0 {
			return AppendVarInt(nil, 0)
		}
		inner := buildNested(depth - 1)
		out := AppendVarInt(nil, 1)
		out = AppendVarInt(out, 1)
		out = AppendVarInt(out, 1)
		out = AppendVarInt(out, 1)
		out = AppendVarInt(out, 0)
		out = AppendVarInt(out, 47)
		out = append(out, inner...)
		return out
	}
	payload := buildNested(12)
	if _, err := decodeComponentPayload(payload, 0, 47); err == nil {
		t.Fatal("expected deeply nested bundle_contents to be rejected")
	}
}
