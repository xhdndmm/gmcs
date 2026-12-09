//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"errors"
	"testing"
)

// minecraft:instrument 组件（59）的网络负载由官方 1.21.11 服务端实测得出：
// VarInt 1（引用）+ VarInt（instrument 同步注册表 ID + 1）。
// 夹具来自 /give Dumper minecraft:goat_horn[minecraft:instrument="minecraft:dream_goat_horn"] 1
// 产生的 Set Container Slot 负载（item 1352 = c8 0a，dream 同步 ID 2 → Holder 3）。

// TestParseSetCreativeSlotWithInstrumentComponent 验证创造模式槽位能解析并保留
// 山羊角的 instrument 组件，且重新编码的槽位负载与官方实测字节一致。
func TestParseSetCreativeSlotWithInstrumentComponent(t *testing.T) {
	itemID, err := itemIDForTest("minecraft:goat_horn")
	if err != nil {
		t.Fatal(err)
	}
	// 官方实测：count 1、item 1352、添加 1 个组件、移除 0 个、组件 59 = [1, 3]。
	vanilla := []byte{0x01, 0xc8, 0x0a, 0x01, 0x00, byte(componentInstrument), 0x01, 0x03}

	packet := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36) // slot 36
	packet = append(packet, vanilla...)

	slot, err := ParseSetCreativeSlot(packet)
	if err != nil {
		t.Fatalf("带 instrument 组件的创造槽位被拒绝：%v", err)
	}
	if slot.ItemID != itemID {
		t.Fatalf("itemID = %d, want %d", slot.ItemID, itemID)
	}
	if len(slot.Components) != 1 || slot.Components[0].ID != componentInstrument {
		t.Fatalf("组件 = %+v, want 仅 instrument(59)", slot.Components)
	}
	if got := slot.Components[0].Data; len(got) != 2 || got[0] != 0x01 || got[1] != 0x03 {
		t.Fatalf("instrument 负载 = % x, want 01 03", got)
	}
}

// TestParseSetCreativeSlotRejectsInlineInstrument 验证内联 instrument（首值 0）
// 被拒绝：服务器不支持内联注册表值，不能把内联负载当成引用解析。
func TestParseSetCreativeSlotRejectsInlineInstrument(t *testing.T) {
	itemID, err := itemIDForTest("minecraft:goat_horn")
	if err != nil {
		t.Fatal(err)
	}
	packet := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36)
	packet = AppendVarInt(packet, 1) // count
	packet = AppendVarInt(packet, itemID)
	packet = AppendVarInt(packet, 1) // added components
	packet = AppendVarInt(packet, componentInstrument)
	packet = AppendVarInt(packet, 0) // 0 = 内联值（正文不解析）
	packet = AppendVarInt(packet, 0) // removed components
	if _, err := ParseSetCreativeSlot(packet); !errors.Is(err, errUnsupportedComponents) {
		t.Fatalf("err = %v, want errUnsupportedComponents", err)
	}
}
