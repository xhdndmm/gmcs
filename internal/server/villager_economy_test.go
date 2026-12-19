//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// TestVillagerEconomyLevelTables 验证每个工作站职业 1–5 级都有可生成的
// 报价，2–5 级每级 2 条，且所有物品名都在注册表中、报价数量合法。
func TestVillagerEconomyLevelTables(t *testing.T) {
	professions := []uint8{
		villagerProfessionFarmer,
		villagerProfessionFisherman,
		villagerProfessionShepherd,
		villagerProfessionFletcher,
		villagerProfessionLibrarian,
		villagerProfessionCartographer,
		villagerProfessionCleric,
		villagerProfessionArmorer,
		villagerProfessionWeaponsmith,
		villagerProfessionToolsmith,
		villagerProfessionButcher,
		villagerProfessionLeatherworker,
		villagerProfessionStoneMason,
	}
	for _, profession := range professions {
		previous := 0
		for level := int32(1); level <= 5; level++ {
			pool := villagerLevelPool(profession, level)
			if level > 1 && len(pool) < 2 {
				t.Fatalf("profession %d level %d pool = %d, want >= 2", profession, level, len(pool))
			}
			offers := generateVillagerOffers(profession, level, nil)
			if len(offers) <= previous {
				t.Fatalf("profession %d level %d offers = %d, want > %d", profession, level, len(offers), previous)
			}
			if level > 1 && len(offers)-previous != 2 {
				t.Fatalf("profession %d level %d added %d offers, want 2", profession, level, len(offers)-previous)
			}
			previous = len(offers)
			for _, offer := range offers {
				if offer.Buy.IsEmpty() || offer.Sell.IsEmpty() || offer.MaxUses <= 0 || offer.XP <= 0 {
					t.Fatalf("profession %d level %d invalid offer: %+v", profession, level, offer)
				}
				if _, ok := registry.ItemName(offer.Buy.ItemID); !ok {
					t.Fatalf("invalid buy item %d", offer.Buy.ItemID)
				}
				if _, ok := registry.ItemName(offer.Sell.ItemID); !ok {
					t.Fatalf("invalid sell item %d", offer.Sell.ItemID)
				}
			}
		}
	}
}

// TestVillagerLevelUpUnlocksOffers 验证升级后交易窗口追加新等级报价，
// 写回 mob 并重发报价包。
func TestVillagerLevelUpUnlocksOffers(t *testing.T) {
	instance, player, conn := newMerchantTradeTestPlayer(t, "VillagerLevelUp")
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 1),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              3,
		PriceMultiplier: 0.05,
	}
	container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
	instance.entityMu.Lock()
	villager.Profession = villagerProfessionFarmer
	instance.entityMu.Unlock()
	container.merchant.mu.Lock()
	container.merchant.profession = villagerProfessionFarmer
	container.merchant.xp = 9
	container.merchant.level = 1
	container.merchant.mu.Unlock()
	expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers)

	_, _ = tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 1))
	after := expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers)
	_, level, xp := decodeMerchantOffersPacket(t, after)
	if level != 2 || xp < 12 {
		t.Fatalf("after levelup level/xp = %d/%d, want level 2 xp >= 12", level, xp)
	}
	container.merchant.mu.Lock()
	offerCount := len(container.merchant.offers)
	container.merchant.mu.Unlock()
	if offerCount < 3 {
		t.Fatalf("level 2 offers = %d, want >= 3 (1 base + 2 unlocked)", offerCount)
	}
	instance.entityMu.Lock()
	mobOffers := len(villager.TradeOffers)
	instance.entityMu.Unlock()
	if mobOffers != offerCount {
		t.Fatalf("mob offers = %d, window = %d", mobOffers, offerCount)
	}
}

// TestMerchantRestockSchedulesAndResets 验证售罄会安排补货时间，到期后
// 重置所有使用次数，且未到期不补货。
func TestMerchantRestockSchedulesAndResets(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "MerchantRestock")
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 1),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         1,
		XP:              1,
		PriceMultiplier: 0.05,
	}
	container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
	_, _ = tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 1))
	container.merchant.mu.Lock()
	restockAt := container.merchant.restockAt
	soldOut := container.merchant.offers[0].Uses
	container.merchant.mu.Unlock()
	if soldOut != 1 || restockAt <= 0 {
		t.Fatalf("after sold out uses=%d restockAt=%d, want 1 and scheduled", soldOut, restockAt)
	}
	instance.entityMu.Lock()
	instance.restockMerchantIfDue(villager)
	instance.entityMu.Unlock()
	container.merchant.mu.Lock()
	notYet := container.merchant.offers[0].Uses
	container.merchant.mu.Unlock()
	if notYet != 1 {
		t.Fatalf("restock happened before due: uses=%d", notYet)
	}
	instance.worldAge.Store(restockAt)
	instance.entityMu.Lock()
	villager.TradeOffers[0].Uses = 1
	instance.restockMerchantIfDue(villager)
	restocked := villager.TradeOffers[0].Uses
	instance.entityMu.Unlock()
	if restocked != 0 {
		t.Fatalf("restock due uses=%d, want 0", restocked)
	}
}
