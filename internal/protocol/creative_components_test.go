//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"bytes"
	"testing"
)

// appendCreativeComponentForTest 追加一个组件 ID 与原始负载。
func appendCreativeComponentForTest(packet []byte, id int32, payload []byte) []byte {
	packet = AppendVarInt(packet, id)
	return append(packet, payload...)
}

// TestParseSetCreativeSlotPreservesFullComponents 验证 Set Creative Slot 的
// 完整组件补丁被保留：带专用字段的 damage/custom_name/enchantments 与
// 非专用（dyed_color）组件都按原始负载保存，服务端可原样回发。
func TestParseSetCreativeSlotPreservesFullComponents(t *testing.T) {
	customName := AppendNBTTranslatable(nil, "item.gmcs.renamed")
	enchantments := AppendVarInt(nil, 1) // 1 个附魔
	enchantments = AppendVarInt(enchantments, 23)
	enchantments = AppendVarInt(enchantments, 5)
	// custom_model_data（17）是 item.Stack 没有专用字段的组件；四个列表均为空。
	customModelData := []byte{0x00, 0x00, 0x00, 0x00}

	components := []RawComponent{
		{ID: 3, Data: AppendVarInt(nil, 7)},
		{ID: 6, Data: customName},
		{ID: 13, Data: enchantments},
		{ID: componentCustomModelData, Data: customModelData},
	}

	packet := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	packet = AppendInt16(packet, 36)
	packet = AppendVarInt(packet, 1) // count
	packet = AppendVarInt(packet, 1) // item ID
	packet = AppendVarInt(packet, int32(len(components)))
	packet = AppendVarInt(packet, 0) // removed components
	for _, component := range components {
		packet = appendCreativeComponentForTest(packet, component.ID, component.Data)
	}

	slot, err := ParseSetCreativeSlot(packet)
	if err != nil {
		t.Fatalf("完整组件补丁被拒绝：%v", err)
	}
	if len(slot.Components) != len(components) {
		t.Fatalf("组件数量 = %d, want %d", len(slot.Components), len(components))
	}
	for i, want := range components {
		got := slot.Components[i]
		if got.ID != want.ID || !bytes.Equal(got.Data, want.Data) {
			t.Fatalf("组件 %d = {%d, %x}, want {%d, %x}", i, got.ID, got.Data, want.ID, want.Data)
		}
	}
}

// TestParseSetCreativeSlotStillRejectsUnknownComponentCodec 验证未知组件 ID
// 仍被拒绝：组件负载没有长度前缀，服务端无法猜测其边界，不能静默丢弃。
func TestParseSetCreativeSlotStillRejectsUnknownComponentCodec(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	packet = AppendInt16(packet, 36)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 0)
	packet = AppendVarInt(packet, 9999)
	if _, err := ParseSetCreativeSlot(packet); err == nil {
		t.Fatal("未知组件 ID 应返回错误")
	}
}
