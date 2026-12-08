//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"strings"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// TestParticleCommandPacket 验证 /particle 的坐标、delta、速度、数量、
// force 模式与粒子注册表 ID 编码，以及 @s viewer 定向发送。
func TestParticleCommandPacket(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/particle flame 1 64 2 0.1 0.2 0.3 0.05 3 force @s")
	packet, err := protocol.ReadPacketWithCompression(buf, compressionThreshold)
	if err != nil {
		t.Fatal(err)
	}
	offset := 0
	id, n, err := protocol.DecodeVarInt(packet)
	if err != nil || id != protocol.PlayPacketIDLevelParticles {
		t.Fatalf("packet id = %d, err=%v", id, err)
	}
	offset += n
	if packet[offset] != 1 || packet[offset+1] != 0 {
		t.Fatalf("force/alwaysShow = %d/%d, want 1/0", packet[offset], packet[offset+1])
	}
	offset += 2
	for i, want := range []float64{1, 64, 2} {
		got, next, err := protocol.DecodeFloat64(packet, offset)
		if err != nil || math.Abs(got-want) > 1e-9 {
			t.Fatalf("pos[%d] = %v, err=%v, want %v", i, got, err, want)
		}
		offset = next
	}
	for i, want := range []float32{0.1, 0.2, 0.3, 0.05} {
		got, next, err := protocol.DecodeFloat32(packet, offset)
		if err != nil || math.Abs(float64(got-want)) > 1e-6 {
			t.Fatalf("float[%d] = %v, err=%v, want %v", i, got, err, want)
		}
		offset = next
	}
	count, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || count != 3 {
		t.Fatalf("count = %d, err=%v", count, err)
	}
	offset += size
	particle, _, err := protocol.DecodeVarInt(packet[offset:])
	wantID, _ := registry.StaticEntryID("minecraft:particle_type", "minecraft:flame")
	if err != nil || particle != wantID {
		t.Fatalf("particle = %d, err=%v, want %d", particle, err, wantID)
	}
}

func TestParticleCommandRejectsDataParticle(t *testing.T) {
	instance, player, buf := newBossBarCommandTest(t)
	instance.handleCommand(player, "/particle dust 0 0 0 0 0 0 1 1")
	instance.handleCommand(player, "/particle effect 0 0 0 0 0 0 1 1")
	if text := sessionOutputText(t, buf.Bytes()); text == "" || !strings.Contains(text, "不支持") {
		t.Fatalf("unsupported particle output = %q", text)
	}
}
