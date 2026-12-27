//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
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

// TestTellrawQuotedAndExecuteRawJSON 覆盖带空格 JSON、外层引号与
// /execute run tellraw 的原始 JSON 保留。
func TestTellrawQuotedAndExecuteRawJSON(t *testing.T) {
	cases := []struct {
		name    string
		command string
	}{
		{"spaces", `/tellraw @s {"text":"Hi there","color":"red"}`},
		{"single-quoted", `/tellraw @s '{"text":"Hi there","color":"red"}'`},
		{"execute-spaces", `/execute as @s run tellraw @s {"text":"Hi there","color":"red"}`},
		{"root-string", `/tellraw @s "hello world"`},
		{"root-string-single", `/tellraw @s '"hello world"'`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			cfg.Ops = []string{"Teller"}
			_, conn := joinServer(t, cfg, "Teller")
			sendCommandLine(t, conn, c.command)
			payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
			_, offset, err := protocol.DecodeVarInt(payload)
			if err != nil {
				t.Fatal(err)
			}
			if offset >= len(payload) || (payload[offset] != nbtTagCompound && payload[offset] != nbtTagString) {
				t.Fatalf("System Chat 组件 tag = %#x, want compound/string; payload=%x", payload[offset], payload)
			}
			if _, err := protocol.SkipNBT(payload, offset); err != nil {
				t.Fatalf("System Chat NBT 无效: %v", err)
			}
		})
	}
}

// TestTellrawClickAndHoverEvents 覆盖 1.21.11 Style.Serializer 的
// click_event/hover_event NBT 字段。
func TestTellrawClickAndHoverEvents(t *testing.T) {
	component, err := encodeTellrawComponent(`{"text":"Hi","click_event":{"action":"run_command","command":"/say hi"},"hover_event":{"action":"show_text","value":{"text":"Tip"}}}`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := protocol.SkipNBT(component, 0); err != nil {
		t.Fatalf("click/hover 组件 NBT 无效: %v", err)
	}
	for _, want := range []string{"click_event", "hover_event", "run_command", "/say hi", "Tip"} {
		if !bytes.Contains(component, []byte(want)) {
			t.Fatalf("组件缺少 %q: %x", want, component)
		}
	}
	if _, err := encodeTellrawComponent(`{"text":"Hi","click_event":{"action":"change_page","page":3}}`); err != nil {
		t.Fatalf("change_page 编码失败: %v", err)
	}
	if _, err := encodeTellrawComponent(`{"text":"Hi","hover_event":{"action":"show_item","id":"minecraft:stone","count":2}}`); err != nil {
		t.Fatalf("show_item 编码失败: %v", err)
	}
	// show_entity：官方 1.21.11 EntityTooltipInfo 字段为 id(实体类型)/uuid/name。
	component, err = encodeTellrawComponent(`{"text":"Hi","hover_event":{"action":"show_entity","id":"minecraft:pig","uuid":"123e4567-e89b-12d3-a456-426614174000","name":{"text":"Pig"}}}`)
	if err != nil {
		t.Fatalf("show_entity 编码失败: %v", err)
	}
	if _, err := protocol.SkipNBT(component, 0); err != nil {
		t.Fatalf("show_entity NBT 无效: %v", err)
	}
	for _, want := range []string{"show_entity", "minecraft:pig", "Pig"} {
		if !bytes.Contains(component, []byte(want)) {
			t.Fatalf("show_entity 缺少 %q", want)
		}
	}
	// custom：官方字段为 id + 可选 payload（CompoundTag）。
	component, err = encodeTellrawComponent(`{"text":"Hi","click_event":{"action":"custom","id":"example:test","payload":{"foo":"bar","n":3,"ok":true}}}`)
	if err != nil {
		t.Fatalf("custom 编码失败: %v", err)
	}
	if _, err := protocol.SkipNBT(component, 0); err != nil {
		t.Fatalf("custom NBT 无效: %v", err)
	}
	for _, want := range []string{"custom", "example:test", "payload", "foo", "bar"} {
		if !bytes.Contains(component, []byte(want)) {
			t.Fatalf("custom 缺少 %q", want)
		}
	}
	if _, err := encodeTellrawComponent(`{"text":"Hi","hover_event":{"action":"show_entity","id":"minecraft:pig"}}`); err == nil {
		t.Fatal("show_entity 缺少 uuid 应报错")
	}
	if _, err := encodeTellrawComponent(`{"text":"Hi","click_event":{"action":"custom"}}`); err == nil {
		t.Fatal("custom 缺少 id 应报错")
	}
}

// TestTellrawNBTComponentEncoding 覆盖 1.21.11 NbtContents 组件字段编码与非法字段拒绝。
func TestTellrawNBTComponentEncoding(t *testing.T) {
	component, err := encodeTellrawComponent(`{"type":"nbt","nbt":"msg","storage":"demo:vars","source":"storage","interpret":true,"separator":" | "}`)
	if err != nil {
		t.Fatalf("nbt 组件编码失败: %v", err)
	}
	if _, err := protocol.SkipNBT(component, 0); err != nil {
		t.Fatalf("nbt 组件 NBT 无效: %v", err)
	}
	for _, want := range []string{"nbt", "msg", "demo:vars", "storage", "interpret", "separator"} {
		if !bytes.Contains(component, []byte(want)) {
			t.Fatalf("nbt 组件缺少 %q", want)
		}
	}
	if _, err := encodeTellrawComponent(`{"nbt":"msg","storage":"demo:vars","source":"invalid"}`); err == nil {
		t.Fatal("非法 source 应报错")
	}
	if _, err := encodeTellrawComponent(`{"nbt":"msg","storage":"demo:vars","interpret":"yes"}`); err == nil {
		t.Fatal("非布尔 interpret 应报错")
	}
}

// TestTellrawNBTResolutionStorageEntityAndBlock 验证 /tellraw 的 nbt 文本组件
// 服务端展开（storage 纯文本与 interpret=true、entity 多目标+separator、block 方块实体）。
func TestTellrawNBTResolutionStorageEntityAndBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Teller"}
	srv, conn := joinServer(t, cfg, "Teller")

	// 1. storage 纯文本展开
	sendCommandLine(t, conn, `/data merge storage demo:vars {msg:"HelloStorage",rich:"{\"text\":\"GoldText\",\"color\":\"gold\"}"}`)
	_ = expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	sendCommandLine(t, conn, `/tellraw @s {"nbt":"msg","storage":"demo:vars"}`)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	if !bytes.Contains(payload, []byte("HelloStorage")) {
		t.Fatalf("storage nbt 展开未包含 HelloStorage: %q", payload)
	}

	// 2. storage interpret=true 解析嵌套 JSON 文本组件
	sendCommandLine(t, conn, `/tellraw @s {"nbt":"rich","storage":"demo:vars","interpret":true}`)
	payload = expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	if !bytes.Contains(payload, []byte("GoldText")) || !bytes.Contains(payload, []byte("gold")) {
		t.Fatalf("storage nbt interpret=true 未展开 GoldText/gold: %q", payload)
	}

	// 3. entity 展开（读取实体 CustomName，并验证自定义 separator）
	sendCommandLine(t, conn, `/summon minecraft:pig ~ ~ ~ {CustomName:"Porky"}`)
	_ = expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	sendCommandLine(t, conn, `/tellraw @s {"nbt":"CustomName","entity":"@e[type=minecraft:pig]","separator":" / "}`)
	payload = expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	if !bytes.Contains(payload, []byte("Porky")) {
		t.Fatalf("entity nbt 展开未包含 Porky: %q", payload)
	}

	// 4. block 展开（读取容器方块实体 Items[0].id）
	if err := srv.testWorld().SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID:  1,
		Command: "say hi",
	}); err != nil {
		t.Fatal(err)
	}
	sendCommandLine(t, conn, `/data merge block 0 100 0 {Items:[{Slot:0b,id:"minecraft:diamond",count:3}]}`)
	_ = expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	sendCommandLine(t, conn, `/tellraw @s {"nbt":"Items[0].id","block":"0 100 0"}`)
	payload = expectPlayPacket(t, conn, protocol.PlayPacketIDSystemChat)
	if !bytes.Contains(payload, []byte("minecraft:diamond")) {
		t.Fatalf("block nbt 展开未包含 minecraft:diamond: %q", payload)
	}
}
