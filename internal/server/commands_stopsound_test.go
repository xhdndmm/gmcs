//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

func TestStopSoundCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"DJ"}
	_, conn := joinServer(t, cfg, "DJ")

	sendCommandLine(t, conn, "/stopsound @s")
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDStopSound)
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil || offset >= len(payload) || payload[offset] != 0 || len(payload) != offset+1 {
		t.Fatalf("stopsound all payload = %x, off=%d err=%v", payload, offset, err)
	}

	sendCommandLine(t, conn, "/stopsound @s weather")
	payload = expectPlayPacket(t, conn, protocol.PlayPacketIDStopSound)
	_, offset, err = protocol.DecodeVarInt(payload)
	if err != nil || payload[offset] != 1 {
		t.Fatalf("stopsound source flags = %x", payload)
	}
	source, n, err := protocol.DecodeVarInt(payload[offset+1:])
	if err != nil || source != protocol.SoundCategoryWeather {
		t.Fatalf("stopsound source = %d, n=%d, err=%v", source, n, err)
	}

	sendCommandLine(t, conn, "/stopsound @s weather minecraft:weather.rain")
	payload = expectPlayPacket(t, conn, protocol.PlayPacketIDStopSound)
	_, offset, err = protocol.DecodeVarInt(payload)
	if err != nil || payload[offset] != 3 {
		t.Fatalf("stopsound named flags = %x", payload)
	}
	if !bytes.Contains(payload, []byte("minecraft:weather.rain")) {
		t.Fatalf("stopsound named sound missing: %x", payload)
	}
}
