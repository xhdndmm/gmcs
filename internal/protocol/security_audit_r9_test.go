package protocol

import (
	"bytes"
	"math"
	"testing"
)

func TestSecurityR9FrameNilReader(t *testing.T) {
	if _, err := ReadPacket(nil); err == nil {
		t.Fatal("expected error for nil reader in ReadPacket")
	}
	if _, err := ReadPacketWithCompression(nil, 256); err == nil {
		t.Fatal("expected error for nil reader in ReadPacketWithCompression")
	}
}

func TestSecurityR9FrameTruncatedOversized(t *testing.T) {
	var buf []byte
	buf = AppendVarInt(buf, MaxPacketSize)
	// Truncated body: 0 bytes following declared MaxPacketSize length.
	if _, err := ReadPacket(bytes.NewReader(buf)); err == nil {
		t.Fatal("expected error for truncated oversized frame")
	}
	if _, err := ReadPacketWithCompression(bytes.NewReader(buf), 256); err == nil {
		t.Fatal("expected error for truncated oversized compressed frame")
	}
}

func TestSecurityR9ParseChunkBatchReceivedNonFinite(t *testing.T) {
	for _, bad := range []float32{
		float32(math.NaN()),
		float32(math.Inf(1)),
		float32(math.Inf(-1)),
		-1.0,
	} {
		pkt := AppendVarInt(nil, PlayServerboundPacketIDChunkBatchReceived)
		pkt = AppendFloat32(pkt, bad)
		if _, err := ParseChunkBatchReceived(pkt); err == nil {
			t.Fatalf("expected error for invalid chunks per tick %v", bad)
		}
	}
}

func TestSecurityR9DecodePotionContentsOverflowAndTruncated(t *testing.T) {
	// Empty slice / negative offset.
	if _, _, err := decodePotionContents(nil, 0); err == nil {
		t.Fatal("expected error for empty potion contents")
	}
	if _, _, err := decodePotionContents([]byte{0}, -1); err == nil {
		t.Fatal("expected error for negative offset")
	}
	// MaxInt32 potion ID would overflow on +1.
	payload := []byte{1}
	payload = AppendVarInt(payload, math.MaxInt32)
	payload = append(payload, 0, 0, 0)
	if _, _, err := decodePotionContents(payload, 0); err == nil {
		t.Fatal("expected error for MaxInt32 potion ID")
	}
	// Negative potion ID.
	negPayload := []byte{1}
	negPayload = AppendVarInt(negPayload, -1)
	negPayload = append(negPayload, 0, 0, 0)
	if _, _, err := decodePotionContents(negPayload, 0); err == nil {
		t.Fatal("expected error for negative potion ID")
	}
}

func TestSecurityR9AngleByteAndSoundCoordNonFinite(t *testing.T) {
	if got := angleByte(float32(math.NaN())); got != 0 {
		t.Fatalf("angleByte(NaN) = %d, want 0", got)
	}
	if got := angleByte(float32(math.Inf(1))); got != 0 {
		t.Fatalf("angleByte(+Inf) = %d, want 0", got)
	}
	if got := clampSoundCoord(math.NaN()); got != 0 {
		t.Fatalf("clampSoundCoord(NaN) = %d, want 0", got)
	}
	if got := clampSoundCoord(math.Inf(-1)); got != 0 {
		t.Fatalf("clampSoundCoord(-Inf) = %d, want 0", got)
	}
	if got := clampSoundCoord(1e20); got != math.MaxInt32 {
		t.Fatalf("clampSoundCoord(1e20) = %d, want MaxInt32", got)
	}
	if got := clampSoundCoord(-1e20); got != math.MinInt32 {
		t.Fatalf("clampSoundCoord(-1e20) = %d, want MinInt32", got)
	}
}
