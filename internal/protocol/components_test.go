package protocol

import (
	"testing"

	"gmcs/internal/registry"
)

// TestParseSetCreativeSlotWithBannerPatterns 验证创造模式槽位解析保留原始组件。
func TestParseSetCreativeSlotWithBannerPatterns(t *testing.T) {
	itemID, err := itemIDForTest("minecraft:white_banner")
	if err != nil {
		t.Fatal(err)
	}
	packet := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36)   // slot 36
	packet = AppendVarInt(packet, 1) // count
	packet = AppendVarInt(packet, itemID)
	packet = AppendVarInt(packet, 2) // added components
	// banner_patterns：1 层，creeper(ID 4 → Holder 5)，红色(14)
	packet = AppendVarInt(packet, componentBannerPatterns)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 5)
	packet = AppendVarInt(packet, 14)
	// base_color：白色(0)
	packet = AppendVarInt(packet, componentBaseColor)
	packet = AppendVarInt(packet, 0)
	packet = AppendVarInt(packet, 0) // removed

	slot, err := ParseSetCreativeSlot(packet)
	if err != nil {
		t.Fatal(err)
	}
	if len(slot.Components) != 2 {
		t.Fatalf("组件数量 = %d, want 2", len(slot.Components))
	}
	if slot.Components[0].ID != componentBannerPatterns || slot.Components[1].ID != componentBaseColor {
		t.Fatalf("组件 ID = %d, %d", slot.Components[0].ID, slot.Components[1].ID)
	}
	if len(slot.Components[0].Data) != 3 {
		t.Fatalf("banner_patterns 负载长度 = %d, want 3", len(slot.Components[0].Data))
	}
}

// TestParseSetCreativeSlotRejectsUnknownComponent 验证未知组件被拒绝。
func TestParseSetCreativeSlotRejectsUnknownComponent(t *testing.T) {
	packet := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 9999) // 不存在的组件 ID
	if _, err := ParseSetCreativeSlot(packet); err == nil {
		t.Fatal("未知组件应返回错误")
	}
}

// TestSkipNBT 验证网络 NBT 跳过（文本组件与复合标签）。
func TestSkipNBT(t *testing.T) {
	payload := AppendNBTString(nil, "hello")
	offset, err := SkipNBT(payload, 0)
	if err != nil || offset != len(payload) {
		t.Fatalf("SkipNBT 字符串失败：offset=%d err=%v", offset, err)
	}
	payload = AppendNBTTranslatable(nil, "chat.test")
	offset, err = SkipNBT(payload, 0)
	if err != nil || offset != len(payload) {
		t.Fatalf("SkipNBT 复合标签失败：offset=%d err=%v", offset, err)
	}
	if _, err := SkipNBT([]byte{0x08, 0x00}, 0); err == nil {
		t.Fatal("截断字符串应返回错误")
	}
}

// itemIDForTest 通过注册表把物品名转成 ID（避免测试依赖具体数值）。
func itemIDForTest(name string) (int32, error) {
	return registry.ItemID(name)
}
