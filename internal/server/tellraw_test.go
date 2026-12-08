//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// TestTellrawComponentEncoding 验证 /tellraw 的常用文本组件可以生成
// 结构合法的网络 NBT；根 String 与 Compound 两种形式都覆盖。
func TestTellrawComponentEncoding(t *testing.T) {
	simple, err := encodeTellrawComponent(`"hello"`)
	if err != nil {
		t.Fatal(err)
	}
	if simple[0] != nbtTagString {
		t.Fatalf("root string tag = %#x", simple[0])
	}
	if _, err := protocol.SkipNBT(simple, 0); err != nil {
		t.Fatalf("root string NBT 无效: %v", err)
	}
	full, err := encodeTellrawComponent(`{"text":"Hi","color":"red","bold":true,"extra":["!","?"]}`)
	if err != nil {
		t.Fatal(err)
	}
	if full[0] != nbtTagCompound {
		t.Fatalf("root compound tag = %#x", full[0])
	}
	if _, err := protocol.SkipNBT(full, 0); err != nil {
		t.Fatalf("compound NBT 无效: %v", err)
	}
}

// TestTellrawRejectsUnsupportedField 验证未覆盖的组件字段不会被静默丢弃。
func TestTellrawRejectsUnsupportedField(t *testing.T) {
	if _, err := encodeTellrawComponent(`{"text":"Hi","clickEvent":{"action":"run_command"}}`); err == nil {
		t.Fatal("未知组件字段未被拒绝")
	}
}

// TestTellrawCommand 验证 /tellraw 目标解析与 System Chat 组件下发。
func TestTellrawCommand(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Teller"}
	_, conn := joinServer(t, cfg, "Teller")
	sendCommandLine(t, conn, `/tellraw @s {"text":"Hi","color":"red"}`)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	if offset >= len(payload) || payload[offset] != nbtTagCompound {
		t.Logf("System Chat payload: %x", payload)
		t.Fatalf("System Chat 组件 tag = %#x, want compound", payload[offset])
	}
	if _, err := protocol.SkipNBT(payload, offset); err != nil {
		t.Fatalf("System Chat NBT 无效: %v", err)
	}
}
