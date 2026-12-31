//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"

	"gmcs/internal/protocol"
)

func TestPlaySoundMinVolumeFallbackAndRange(t *testing.T) {
	// 1. 单元测试 resolvePlaySoundForTarget 数学语义。
	x, y, z, vol, ok := resolvePlaySoundForTarget(0, 64, 0, 10, 64, 0, 0.8, 0.2)
	if !ok || x != 10 || y != 64 || z != 0 || vol != 0.8 {
		t.Fatalf("听觉范围内 = (%v,%v,%v) vol=%v ok=%v, want (10,64,0) vol=0.8 ok=true", x, y, z, vol, ok)
	}
	// 超出 16 格且 min_volume = 0 -> 不发送。
	if _, _, _, _, ok := resolvePlaySoundForTarget(0, 64, 0, 50, 64, 0, 1.0, 0); ok {
		t.Fatalf("超出听觉范围且 min_volume=0 不应发送声音包")
	}
	// 超出 16 格且 min_volume = 0.25 -> 在玩家朝向声源 2 格处以 min_volume 播放。
	x, y, z, vol, ok = resolvePlaySoundForTarget(0, 64, 0, 100, 64, 0, 1.0, 0.25)
	if !ok || math.Abs(x-2) > 1e-6 || math.Abs(y-64) > 1e-6 || math.Abs(z-0) > 1e-6 || vol != 0.25 {
		t.Fatalf("超出范围 min_volume 回退 = (%v,%v,%v) vol=%v ok=%v, want (2,64,0) vol=0.25 ok=true", x, y, z, vol, ok)
	}
	// volume = 2.0 时听觉半径扩大到 32 格，距离 24 格仍以原音量和原坐标播放。
	x, y, z, vol, ok = resolvePlaySoundForTarget(0, 64, 0, 24, 64, 0, 2.0, 0.1)
	if !ok || x != 24 || vol != 2.0 {
		t.Fatalf("volume=2 距离 24 格 = (%v,%v,%v) vol=%v ok=%v, want x=24 vol=2.0", x, y, z, vol, ok)
	}

	// 2. 端到端命令测试：玩家在 (0, 64, 0)，声源在 (100, 64, 0)。
	instance, admin, buffer := newLootCommandTestServer(t)
	admin.setPlayerPosition(0, 64, 0, 0, 0)

	// min_volume = 0 -> 不发送 SoundEffect 包。
	buffer.Reset()
	instance.handleCommand(admin, "/playsound minecraft:block.note_block.bell master Admin 100 64 0 1.0 1.0 0")
	if hasSoundEffectPacket(buffer.Bytes()) {
		t.Fatalf("超出范围且 min_volume=0 时不应下发 SoundEffect 包")
	}

	// min_volume = 0.25 -> 下发重定位至 (2, 64, 0)、音量 0.25 的 SoundEffect 包。
	buffer.Reset()
	instance.handleCommand(admin, "/playsound minecraft:block.note_block.bell master Admin 100 64 0 1.0 1.0 0.25")
	rx, ry, rz, rvol, found := decodeFirstSoundEffectPacket(t, buffer.Bytes())
	if !found {
		t.Fatalf("超出范围但 min_volume=0.25 应下发 SoundEffect 包")
	}
	if rx != 16 || ry != 512 || rz != 0 {
		t.Fatalf("量化坐标 = (%d,%d,%d), want (16,512,0) 即 (2,64,0)", rx, ry, rz)
	}
	if math.Abs(float64(rvol-0.25)) > 1e-5 {
		t.Fatalf("播放音量 = %v, want 0.25", rvol)
	}
}

func extractUncompressedFrames(data []byte) [][]byte {
	var out [][]byte
	for len(data) > 0 {
		frameLen, n, err := protocol.DecodeVarInt(data)
		if err != nil || frameLen < 0 || int(frameLen) > len(data)-n {
			break
		}
		body := data[n : n+int(frameLen)]
		data = data[n+int(frameLen):]
		declared, n2, err := protocol.DecodeVarInt(body)
		if err != nil {
			break
		}
		if declared == 0 {
			out = append(out, body[n2:])
		}
	}
	return out
}

func hasSoundEffectPacket(stream []byte) bool {
	for _, payload := range extractUncompressedFrames(stream) {
		id, _, err := protocol.DecodeVarInt(payload)
		if err == nil && id == protocol.PlayPacketIDSoundEffect {
			return true
		}
	}
	return false
}

func decodeFirstSoundEffectPacket(t *testing.T, stream []byte) (x, y, z int32, vol float32, ok bool) {
	t.Helper()
	for _, payload := range extractUncompressedFrames(stream) {
		id, n, err := protocol.DecodeVarInt(payload)
		if err != nil || id != protocol.PlayPacketIDSoundEffect {
			continue
		}
		offset := n
		_, n, err = protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += n
		_, n, err = protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatal(err)
		}
		offset += n
		x, offset, err = protocol.DecodeInt32(payload, offset)
		if err != nil {
			t.Fatal(err)
		}
		y, offset, err = protocol.DecodeInt32(payload, offset)
		if err != nil {
			t.Fatal(err)
		}
		z, offset, err = protocol.DecodeInt32(payload, offset)
		if err != nil {
			t.Fatal(err)
		}
		vol, _, err = protocol.DecodeFloat32(payload, offset)
		if err != nil {
			t.Fatal(err)
		}
		return x, y, z, vol, true
	}
	return 0, 0, 0, 0, false
}
