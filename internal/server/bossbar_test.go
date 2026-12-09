//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"io"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

func decodeBossBarPacket(t *testing.T, data interface {
	io.Reader
	Bytes() []byte
}) (action int32, health float32) {
	t.Helper()
	packet, err := protocol.ReadPacketWithCompression(data, compressionThreshold)
	if err != nil {
		t.Fatalf("读取 Boss 包: %v", err)
	}
	id, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || id != protocol.PlayPacketIDBossEvent {
		t.Fatalf("包 ID = %d (err=%v)", id, err)
	}
	offset += 16 // UUID
	if len(packet) < offset {
		t.Fatal("Boss 包缺少 UUID")
	}
	action, size, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("Boss action: %v", err)
	}
	offset += size
	if action == protocol.BossBarActionAdd {
		if _, err := protocol.SkipNBT(packet, offset); err != nil {
			t.Fatalf("Boss title: %v", err)
		}
		offset, err = protocol.SkipNBT(packet, offset)
		if err != nil {
			t.Fatalf("Boss title: %v", err)
		}
		if health, _, err = protocol.DecodeFloat32(packet, offset); err != nil {
			t.Fatalf("Boss health: %v", err)
		}
	}
	if action == protocol.BossBarActionHealth {
		if health, _, err = protocol.DecodeFloat32(packet, offset); err != nil {
			t.Fatalf("Boss health: %v", err)
		}
	}
	return action, health
}

// TestWitherBossBarSync 验证 add/update/remove 的同步与去重。
func TestWitherBossBarSync(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4}
	instance := &Server{mobs: map[int32]*mob{
		7: {ID: 7, UUID: uuid, Kind: mobWither, Dim: world.DimensionEnd, Health: 300},
	}}
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionEnd})

	instance.syncBossBars([]*session{player})
	if action, health := decodeBossBarPacket(t, &buf); action != protocol.BossBarActionAdd || health != 1 {
		t.Fatalf("add action=%d health=%v", action, health)
	}
	// 未变化不重复发送。
	before := buf.Len()
	instance.syncBossBars([]*session{player})
	if buf.Len() != before {
		t.Fatalf("未变化时重复发送了 Boss 包：%d -> %d", before, buf.Len())
	}
	// 生命值变化 → update health。
	instance.mobs[7].Health = 150
	instance.syncBossBars([]*session{player})
	if action, health := decodeBossBarPacket(t, &buf); action != protocol.BossBarActionHealth || health != 0.5 {
		t.Fatalf("health action=%d health=%v", action, health)
	}
	// 死亡 → remove。
	instance.mobs[7].Dead = true
	instance.syncBossBars([]*session{player})
	if action, _ := decodeBossBarPacket(t, &buf); action != protocol.BossBarActionRemove {
		t.Fatalf("remove action=%d", action)
	}
}

// TestWitherBossBarDimensionFilter 验证不同维度不会看到血条。
func TestWitherBossBarDimensionFilter(t *testing.T) {
	instance := &Server{mobs: map[int32]*mob{
		7: {ID: 7, UUID: [16]byte{7}, Kind: mobWither, Dim: world.DimensionEnd, Health: 300},
	}}
	var buf bytes.Buffer
	player := &session{writer: &buf, server: instance}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld})
	instance.syncBossBars([]*session{player})
	if buf.Len() != 0 {
		t.Fatalf("主世界收到了末地 Wither 血条：%d 字节", buf.Len())
	}
	player.setDimension(world.DimensionEnd)
	instance.syncBossBars([]*session{player})
	if action, _ := decodeBossBarPacket(t, &buf); action != protocol.BossBarActionAdd {
		t.Fatalf("进入末地后 action=%d, want add", action)
	}
}

// TestWitherPhases 验证 50%/25% 阶段与伤害倍率。
func TestWitherPhases(t *testing.T) {
	cases := []struct {
		health float32
		phase  int
		mult   float32
	}{
		{300, 0, 1}, {151, 0, 1}, {150, 1, 0.5}, {76, 1, 0.5}, {75, 2, 0.25}, {0, 2, 0.25},
	}
	for _, c := range cases {
		m := &mob{Kind: mobWither, Health: c.health}
		if got := witherPhase(c.health); got != c.phase {
			t.Fatalf("health %v phase=%d, want %d", c.health, got, c.phase)
		}
		if got := mobDamageMultiplier(m); got != c.mult {
			t.Fatalf("health %v multiplier=%v, want %v", c.health, got, c.mult)
		}
	}
	if got := mobDamageMultiplier(&mob{Kind: mobZombie, Health: 10}); got != 1 {
		t.Fatalf("普通生物倍率=%v, want 1", got)
	}
}
