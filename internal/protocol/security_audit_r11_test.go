package protocol

import (
	"math"
	"testing"
)

func TestR11MoveVehicleSanitizeAndBounds(t *testing.T) {
	pkt := EncodeMoveVehicle(math.NaN(), math.Inf(1), math.Inf(-1), float32(math.NaN()), float32(math.Inf(1)))
	pid, off, err := DecodeVarInt(pkt)
	if err != nil || pid != PlayPacketIDMoveVehicle {
		t.Fatalf("unexpected header: pid=%d err=%v", pid, err)
	}
	for i := 0; i < 3; i++ {
		var v float64
		v, off, err = DecodeFloat64(pkt, off)
		if err != nil || v != 0 {
			t.Fatalf("expected sanitized 0 coord[%d], got %v err=%v", i, v, err)
		}
	}
	for i := 0; i < 2; i++ {
		var v float32
		v, off, err = DecodeFloat32(pkt, off)
		if err != nil || v != 0 {
			t.Fatalf("expected sanitized 0 rot[%d], got %v err=%v", i, v, err)
		}
	}

	buildMove := func(x, y, z float64) []byte {
		out := AppendVarInt(nil, PlayServerboundPacketIDMoveVehicle)
		out = AppendFloat64(out, x)
		out = AppendFloat64(out, y)
		out = AppendFloat64(out, z)
		out = AppendFloat32(out, 0)
		out = AppendFloat32(out, 0)
		return AppendBool(out, true)
	}
	if _, err := ParseMoveVehicle(buildMove(maxVehicleHorizontalCoord+1, 0, 0)); err == nil {
		t.Fatal("expected out-of-bounds X to be rejected")
	}
	if _, err := ParseMoveVehicle(buildMove(0, maxVehicleVerticalCoord+1, 0)); err == nil {
		t.Fatal("expected out-of-bounds Y to be rejected")
	}
	if _, err := ParseMoveVehicle(buildMove(0, 64, -maxVehicleHorizontalCoord-1)); err == nil {
		t.Fatal("expected out-of-bounds Z to be rejected")
	}
}

func TestR11TagQueryAndLoginPluginSizeCaps(t *testing.T) {
	bigTag := make([]byte, maxTagQueryPayloadBytes+1)
	pkt := EncodeTagQueryResponse(7, bigTag)
	if _, _, err := ParseTagQueryResponse(pkt); err == nil {
		t.Fatal("expected oversized tag query response to be rejected")
	}

	bigResp := AppendVarInt(nil, LoginServerboundPacketIDCustomQueryAnswer)
	bigResp = AppendVarInt(bigResp, 1)
	bigResp = append(bigResp, 0x01)
	bigResp = append(bigResp, make([]byte, (1<<20)+1)...)
	if _, err := ParseLoginPluginResponse(bigResp); err == nil {
		t.Fatal("expected oversized login plugin response to be rejected")
	}
}

func TestR11TypesDecodeOverflowAndNegativeOffset(t *testing.T) {
	data := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	if _, _, err := DecodeInt16(data, -1); err == nil {
		t.Fatal("expected DecodeInt16 negative offset error")
	}
	if _, _, err := DecodeInt16(data, math.MaxInt); err == nil {
		t.Fatal("expected DecodeInt16 MaxInt offset error")
	}
	if _, _, err := DecodeInt32(data, math.MaxInt); err == nil {
		t.Fatal("expected DecodeInt32 MaxInt offset error")
	}
	if _, _, err := DecodeInt64(data, math.MaxInt); err == nil {
		t.Fatal("expected DecodeInt64 MaxInt offset error")
	}
	if _, _, err := DecodeBool(data, math.MaxInt); err == nil {
		t.Fatal("expected DecodeBool MaxInt offset error")
	}
}
