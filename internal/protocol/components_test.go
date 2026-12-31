//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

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
	packet = AppendVarInt(packet, 0) // removed components
	// banner_patterns：1 层，creeper(ID 4 → Holder 5)，红色(14)
	packet = AppendVarInt(packet, componentBannerPatterns)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, 5)
	packet = AppendVarInt(packet, 14)
	// base_color：白色(0)
	packet = AppendVarInt(packet, componentBaseColor)
	packet = AppendVarInt(packet, 0)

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

// TestSkipNBTDepthLimit 验证恶意深层嵌套不会无限递归（DoS 防护）。
// 原版 NbtAccounter 的默认深度上限是 512。
func TestSkipNBTDepthLimit(t *testing.T) {
	nested := func(depth int) []byte {
		payload := []byte{nbtTagCompound}
		for i := 0; i < depth; i++ {
			// 每个嵌套层：子 Compound 类型 + 空名称长度。
			payload = append(payload, nbtTagCompound, 0, 0)
		}
		for i := 0; i <= depth; i++ {
			payload = append(payload, nbtTagEnd)
		}
		return payload
	}
	if _, err := SkipNBT(nested(maxNBTDepth), 0); err != nil {
		t.Fatalf("深度 %d 应被接受，得到 %v", maxNBTDepth, err)
	}
	if _, err := SkipNBT(nested(maxNBTDepth+1), 0); err == nil {
		t.Fatalf("深度 %d 应被拒绝", maxNBTDepth+1)
	}
	// 远超上限的输入必须快速返回错误而不是栈溢出。
	if _, err := SkipNBT(nested(100000), 0); err == nil {
		t.Fatal("极深嵌套应被拒绝")
	}
}

// TestSkipNBTDeepList 验证 List 嵌套同样受限（List 元素不带名称）。
func TestSkipNBTDeepList(t *testing.T) {
	// 每层：类型 9（List）+ 元素类型 9 + 长度 1。
	var payload []byte
	const depth = 4096
	for i := 0; i < depth; i++ {
		payload = append(payload, 9, 9, 0, 0, 0, 1)
	}
	if _, err := SkipNBT(payload, 0); err == nil {
		t.Fatal("深层 List 嵌套应被拒绝")
	}
}

// TestParseSetCreativeSlotWithContainerComponent 验证 shulker/bundle 的
// container 组件可跳过，并保留其嵌套 ItemStack（含子组件）。
func TestParseSetCreativeSlotWithContainerComponent(t *testing.T) {
	shulkerID, err := itemIDForTest("minecraft:shulker_box")
	if err != nil {
		t.Fatal(err)
	}
	stoneID, err := itemIDForTest("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	packet := AppendVarInt(nil, PlayServerboundPacketIDSetCreativeSlot)
	packet = append(packet, 0, 36)
	packet = AppendVarInt(packet, 1)
	packet = AppendVarInt(packet, shulkerID)
	packet = AppendVarInt(packet, 1) // one outer component
	packet = AppendVarInt(packet, 0) // outer removed components
	packet = AppendVarInt(packet, componentContainer)
	packet = AppendVarInt(packet, 1) // one contained item
	packet = AppendVarInt(packet, 1) // nested stack count
	packet = AppendVarInt(packet, stoneID)
	packet = AppendVarInt(packet, 1) // nested added components
	packet = AppendVarInt(packet, 0) // nested removed components
	packet = AppendVarInt(packet, 3) // damage component ID
	packet = AppendVarInt(packet, 5)

	slot, err := ParseSetCreativeSlot(packet)
	if err != nil {
		t.Fatal(err)
	}
	if len(slot.Components) != 1 || slot.Components[0].ID != componentContainer {
		t.Fatalf("container components = %+v", slot.Components)
	}
	if len(slot.Components[0].Data) == 0 {
		t.Fatal("container payload was not preserved")
	}
}

func TestSkipNBTRejectsTagEndListAndExcessiveNodes(t *testing.T) {
	// Compound { "a": TAG_List(element=TAG_End, length=0x7fffffff) }
	malicious := []byte{
		0x0a,       // TAG_Compound (network unnamed root)
		0x09,       // TAG_List
		0x00, 0x01, // name len = 1
		'a',                    // name = "a"
		0x00,                   // element type = TAG_End
		0x7f, 0xff, 0xff, 0xff, // length = 2147483647
		0x00, // TAG_End
	}
	if _, err := SkipNBT(malicious, 0); err == nil {
		t.Fatal("expected SkipNBT to reject TAG_List of TAG_End with positive length")
	}

	// Nested list claiming > maxNBTSkipNodes elements of TAG_Byte
	tooMany := []byte{
		0x0a,
		0x09,
		0x00, 0x01, 'b',
		0x01,                   // TAG_Byte
		0x00, 0x02, 0x00, 0x00, // 131072 > maxNBTSkipNodes (65536)
	}
	if _, err := SkipNBT(tooMany, 0); err == nil {
		t.Fatal("expected SkipNBT to reject list exceeding node budget")
	}
}
