//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"math"
	"testing"
)

// TestEncodeLevelParticles 验证 Level Particles 的官方字段顺序：
// 两个 boolean、三个 double、四个 float、count VarInt、particle VarInt。
func TestEncodeLevelParticles(t *testing.T) {
	packet := EncodeLevelParticles(1.25, 64.5, -3.75, 0.1, 0.2, 0.3, 0.05, 17, 32, true)
	offset := 0
	id, n, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDLevelParticles {
		t.Fatalf("packet id = %d, err=%v", id, err)
	}
	offset += n
	if packet[offset] != 1 || packet[offset+1] != 0 {
		t.Fatalf("booleans = %v/%v, want true/false", packet[offset], packet[offset+1])
	}
	offset += 2
	for i, want := range []float64{1.25, 64.5, -3.75} {
		got, next, err := DecodeFloat64(packet, offset)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Fatalf("double[%d] = %v, err=%v, want %v", i, got, err, want)
		}
		offset = next
	}
	for i, want := range []float32{0.1, 0.2, 0.3, 0.05} {
		got, next, err := DecodeFloat32(packet, offset)
		if err != nil || math.Abs(float64(got-want)) > 1e-6 {
			t.Fatalf("float[%d] = %v, err=%v, want %v", i, got, err, want)
		}
		offset = next
	}
	count, size, err := DecodeVarInt(packet[offset:])
	if err != nil || count != 17 {
		t.Fatalf("count = %d, err=%v", count, err)
	}
	offset += size
	particle, _, err := DecodeVarInt(packet[offset:])
	if err != nil || particle != 32 {
		t.Fatalf("particle = %d, err=%v", particle, err)
	}
}
