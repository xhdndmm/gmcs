//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 望远镜回归测试：右键进入 scoping 使用状态、松开结束、不消耗物品也没有
// 耐久损耗，切换物品/换手/空手使用同样结束。
//
// 未验证项：原版 scoping 的镜头效果是客户端本地的；“其他玩家能看到使用中”
// 由 living flags 实体元数据近似同步（见 spyglass.go 顶部说明），没有与本
// 客户端做协议级对拍。

// newSpyglassTestSpec 返回无网络会话的服务器与可直接调用使用物品入口的会话。
func newSpyglassTestSpec(t *testing.T) (*Server, *session) {
	t.Helper()
	instance := newHopperTestServer(t)
	player := &session{server: instance, name: "Scope", writer: io.Discard}
	// 使用物品入口会校验距离与生命状态，这里给出一个有效位置。
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	return instance, player
}

// spyglassItemID 返回望远镜物品 ID，缺失时终止测试。
func spyglassItemID(t *testing.T) int32 {
	t.Helper()
	id, err := registry.ItemID(spyglassItemName)
	if err != nil {
		t.Fatalf("缺少物品 %s：%v", spyglassItemName, err)
	}
	return id
}

// TestSpyglassStartsScoping 验证右键望远镜进入 scoping 状态且不消耗物品。
func TestSpyglassStartsScoping(t *testing.T) {
	instance, player := newSpyglassTestSpec(t)
	spyglassID := spyglassItemID(t)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: spyglassID, Count: 1})

	instance.handleUseItem(player, 0)

	if !player.isScoping() {
		t.Fatal("右键望远镜后未进入 scoping 状态")
	}
	scopingSlot, scopingItemID, active := player.scopingState()
	if !active || scopingSlot != slot || scopingItemID != spyglassID {
		t.Fatalf("scoping 状态 = (槽位 %d, 物品 %d, %v), want (%d, %d, true)",
			scopingSlot, scopingItemID, active, slot, spyglassID)
	}
	held := player.inventory.Get(slot)
	if held.ItemID != spyglassID || held.Count != 1 || held.Damage != 0 {
		t.Fatalf("望远镜被消耗或损耗：%+v", held)
	}
	if _, ok := registry.MaxDamage(spyglassID); ok {
		t.Fatal("望远镜在注册表里不应有耐久上限")
	}
}

// TestSpyglassReleaseEndsScoping 验证松开使用键结束 scoping。
func TestSpyglassReleaseEndsScoping(t *testing.T) {
	instance, player := newSpyglassTestSpec(t)
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: spyglassItemID(t), Count: 1})

	instance.handleUseItem(player, 0)
	if !player.isScoping() {
		t.Fatal("右键望远镜后未进入 scoping 状态")
	}

	instance.releaseUseItem(player)

	if player.isScoping() {
		t.Fatal("松开使用键后仍在 scoping")
	}
	if _, _, active := player.scopingState(); active {
		t.Fatal("松开使用键后 scopingState 仍为 active")
	}
}

// TestSpyglassStopsWhenItemChanges 验证手持物品变化（切换为空手）会结束 scoping。
func TestSpyglassStopsWhenItemChanges(t *testing.T) {
	instance, player := newSpyglassTestSpec(t)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: spyglassItemID(t), Count: 1})

	instance.handleUseItem(player, 0)
	if !player.isScoping() {
		t.Fatal("右键望远镜后未进入 scoping 状态")
	}

	player.inventory.Set(slot, item.Empty())
	instance.handleUseItem(player, 0)

	if player.isScoping() {
		t.Fatal("切换为空手后仍在 scoping")
	}
}

// TestSpyglassOffhandScoping 验证副手使用望远镜时记录副手槽位并使用副手标志位。
func TestSpyglassOffhandScoping(t *testing.T) {
	instance, player := newSpyglassTestSpec(t)
	spyglassID := spyglassItemID(t)
	player.inventory.Set(item.SlotOffhand, item.Stack{ItemID: spyglassID, Count: 1})

	instance.handleUseItem(player, 1)

	scopingSlot, scopingItemID, active := player.scopingState()
	if !active || scopingSlot != item.SlotOffhand || scopingItemID != spyglassID {
		t.Fatalf("副手 scoping 状态 = (槽位 %d, 物品 %d, %v), want (%d, %d, true)",
			scopingSlot, scopingItemID, active, item.SlotOffhand, spyglassID)
	}
	if got := livingFlagForSlot(item.SlotOffhand); got != livingFlagUsingItemOffhand {
		t.Fatalf("副手 living flag = %#x, want %#x", got, livingFlagUsingItemOffhand)
	}
	if got := livingFlagForSlot(player.selectedHotbarSlot()); got != livingFlagUsingItemMainHand {
		t.Fatalf("主手 living flag = %#x, want %#x", got, livingFlagUsingItemMainHand)
	}
}

// TestSpyglassLivingFlagsPacket 验证 living flags 元数据包编码：索引 8、
// 类型 0（byte）、值为主手/副手使用中位，并以数组结束标记收尾。
func TestSpyglassLivingFlagsPacket(t *testing.T) {
	packet := protocol.EncodeEntityMetadataByte(42, entityMetadataLivingFlagsIndex, livingFlagUsingItemMainHand)
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解析数据包 ID 失败：%v", err)
	}
	_, entityBytes, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		t.Fatalf("解析实体 ID 失败：%v", err)
	}
	rest := packet[offset+entityBytes:]
	if len(rest) < 4 {
		t.Fatalf("元数据负载过短：%v", rest)
	}
	if rest[0] != entityMetadataLivingFlagsIndex {
		t.Fatalf("元数据索引 = %d, want %d", rest[0], entityMetadataLivingFlagsIndex)
	}
	metaType, typeBytes, err := protocol.DecodeVarInt(rest[1:])
	if err != nil {
		t.Fatalf("解析元数据类型失败：%v", err)
	}
	if metaType != 0 {
		t.Fatalf("元数据类型 = %d, want 0（byte）", metaType)
	}
	value := rest[1+typeBytes]
	if value != livingFlagUsingItemMainHand {
		t.Fatalf("living flags = %#x, want %#x", value, livingFlagUsingItemMainHand)
	}
	if rest[1+typeBytes+1] != 0xFF {
		t.Fatalf("元数据数组没有以 0xFF 结束：%v", rest)
	}
}
