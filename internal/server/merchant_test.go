//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestMerchantOpenTradeAndRestock 验证村民交易窗口、报价选择、输入消耗、
// 结果获得与到期补货。
func TestMerchantOpenTradeAndRestock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Trader")
	player := findSession(t, instance, "Trader")
	processBarrier(t, conn)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	villager := instance.addMob(world.DimensionOverworld, mobVillager, x+2, y, z)
	instance.handleInteract(player, protocol.InteractDetails{
		TargetID: villager.ID, Action: protocol.InteractActionInteract, Hand: 0,
	})
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("merchant window did not open")
	}
	if container.def == nil || container.def.Slots != merchantSlotCount {
		t.Fatalf("merchant menu slots = %+v", container.def)
	}
	windowID, menuType := openScreen(t, conn)
	if windowID != player.windowID {
		t.Fatalf("window id = %d, want %d", windowID, player.windowID)
	}
	if menuType != container.def.MenuType {
		t.Fatalf("menu type = %d, want %d", menuType, container.def.MenuType)
	}
	offersPacket := expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers)
	offers, _, err := protocol.DecodeVarInt(offersPacket)
	if err != nil || offers < 1 {
		t.Fatalf("merchant offers count = %d, err = %v", offers, err)
	}

	stick, err := item.FromName("minecraft:stick", 24)
	if err != nil {
		t.Fatal(err)
	}
	container.mu.Lock()
	container.slots[merchantInputSlotA] = stick
	container.mu.Unlock()
	instance.handleSelectTrade(player, 0)
	container.merchant.mu.Lock()
	container.merchant.mu.Unlock()

	player.setCursor(item.Empty())
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: player.windowID, StateID: player.windowState,
		Slot: merchantResultSlot, Mode: protocol.ClickModePickup, MouseButton: 0,
	})
	cursor := player.getCursor()
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" || cursor.Count != 1 {
		t.Fatalf("trade result = %+v, want 1 emerald", cursor)
	}
	container.mu.Lock()
	remaining := container.slots[merchantInputSlotA]
	uses := container.merchant.offers[0].Uses
	container.mu.Unlock()
	if !remaining.IsEmpty() {
		t.Fatalf("sticks after trade = %+v, want empty", remaining)
	}
	if uses != 1 {
		t.Fatalf("offer uses = %d, want 1", uses)
	}

	// 售罄并到期：补货逻辑把使用次数归零（由 tryOpenMerchant 调用）。
	instance.entityMu.Lock()
	for i := range villager.TradeOffers {
		villager.TradeOffers[i].Uses = villager.TradeOffers[i].MaxUses
	}
	instance.worldAge.Store(10)
	villager.TradeRestockAt = 1
	instance.restockMerchantIfDue(villager)
	restocked := villager.TradeOffers[0].Uses
	instance.entityMu.Unlock()
	if restocked != 0 {
		t.Fatalf("restocked uses = %d, want 0", restocked)
	}
}
