//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// 数据组件 ID（1.21.11 registries.json 的 minecraft:data_component_type）。
const (
	testCustomNameComponentID      int32 = 6
	testEnchantmentsComponentID    int32 = 13
	testCustomModelDataComponentID int32 = 17
)

// TestStackWithRawComponentsRoundTripsCreativeComponents 验证创造模式槽位
// 解析出的原始组件能进入 item.Stack 并原样回发：可提升的附魔写入专用字段，
// 复合文本的 custom_name 与非专用组件（custom_model_data）保留原始负载。
func TestStackWithRawComponentsRoundTripsCreativeComponents(t *testing.T) {
	customName := protocol.AppendNBTTranslatable(nil, "item.gmcs.renamed")
	enchantments := protocol.AppendVarInt(nil, 1) // 1 个附魔
	enchantments = protocol.AppendVarInt(enchantments, 23)
	enchantments = protocol.AppendVarInt(enchantments, 5)
	customModelData := []byte{0x00, 0x00, 0x00, 0x00} // 四个空列表

	stack := item.Stack{ItemID: 42, Count: 1}.WithRawComponents([]item.RawComponent{
		{ID: testEnchantmentsComponentID, Data: enchantments},
		{ID: testCustomNameComponentID, Data: customName},
		{ID: testCustomModelDataComponentID, Data: customModelData},
	})

	if got := stack.EnchantmentLevel(23); got != 5 {
		t.Fatalf("附魔等级 = %d, want 5（原始附魔应提升到专用字段）", got)
	}
	if stack.CustomName != "" {
		t.Fatalf("复合文本 custom_name 不应降级成字符串：%q", stack.CustomName)
	}
	payload, ok := stack.Component(testCustomNameComponentID)
	if !ok || !bytes.Equal(payload, customName) {
		t.Fatalf("custom_name 原始负载未保留：present=%v payload=%x", ok, payload)
	}

	got := stack.AppendSlot(nil)
	want := protocol.AppendVarInt(nil, 1)  // count
	want = protocol.AppendVarInt(want, 42) // item ID
	want = protocol.AppendVarInt(want, 3)  // 添加的组件数
	want = protocol.AppendVarInt(want, 0)  // 移除的组件数
	want = protocol.AppendVarInt(want, testCustomNameComponentID)
	want = append(want, customName...)
	want = protocol.AppendVarInt(want, testEnchantmentsComponentID)
	want = append(want, enchantments...)
	want = protocol.AppendVarInt(want, testCustomModelDataComponentID)
	want = append(want, customModelData...)
	if !bytes.Equal(got, want) {
		t.Fatalf("槽位往返不符\n got=%x\nwant=%x", got, want)
	}
}

// TestStackWithRawComponentsKeepsEmptyEnchantmentComponent 验证空附魔列表
// 不会被专用字段的“空列表不写出”规则吞掉（保持组件补丁原样）。
func TestStackWithRawComponentsKeepsEmptyEnchantmentComponent(t *testing.T) {
	empty := protocol.AppendVarInt(nil, 0)
	stack := item.Stack{ItemID: 42, Count: 1}.WithRawComponents([]item.RawComponent{
		{ID: testEnchantmentsComponentID, Data: empty},
	})
	if len(stack.Enchantments) != 0 {
		t.Fatalf("空附魔列表不应提升到专用字段：%+v", stack.Enchantments)
	}
	got := stack.AppendSlot(nil)
	want := protocol.AppendVarInt(nil, 1)
	want = protocol.AppendVarInt(want, 42)
	want = protocol.AppendVarInt(want, 1)
	want = protocol.AppendVarInt(want, 0)
	want = protocol.AppendVarInt(want, testEnchantmentsComponentID)
	want = append(want, 0x00)
	if !bytes.Equal(got, want) {
		t.Fatalf("空附魔组件往返不符\n got=%x\nwant=%x", got, want)
	}
}
