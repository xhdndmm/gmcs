//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func TestVillagerDynamicOffersComponentsAndPersistence(t *testing.T) {
	instance := newHopperTestServer(t)
	random := func(n int) int {
		if n <= 0 {
			return 0
		}
		return 1 % n
	}
	cases := []struct {
		name  string
		trade villagerTrade
		check func(t *testing.T, stack item.Stack)
	}{
		{
			name: "enchanted_book",
			trade: villagerTrade{
				buy: "minecraft:emerald", buyCount: 5,
				sell: "minecraft:enchanted_book", sellCount: 1, dynamic: "enchanted_book",
			},
			check: func(t *testing.T, stack item.Stack) {
				if len(stack.Enchantments) != 1 || stack.Enchantments[0].Level <= 0 {
					t.Fatalf("附魔书没有动态附魔: %+v", stack.Enchantments)
				}
				if len(stack.AppendSlot(nil)) == 0 {
					t.Fatal("附魔书槽位编码为空")
				}
			},
		},
		{
			name: "ocean_explorer_map",
			trade: villagerTrade{
				buy: "minecraft:emerald", buyCount: 7,
				sell: "minecraft:map", sellCount: 1, dynamic: "ocean_explorer_map",
			},
			check: func(t *testing.T, stack item.Stack) {
				id, ok := stack.MapID()
				if !ok || id < 0 {
					t.Fatalf("探索地图缺少 map_id 组件: id=%d ok=%v", id, ok)
				}
				instance.mapMu.Lock()
				state := instance.maps[id]
				instance.mapMu.Unlock()
				if state == nil || !state.Locked || state.Scale != 2 {
					t.Fatalf("探索地图状态 = %+v, want 已锁定 Zoom 2", state)
				}
				if id != 0 && state.CenterX != 2048 && state.CenterX != -2048 {
					t.Fatalf("探索地图中心 = (%d,%d)", state.CenterX, state.CenterZ)
				}
			},
		},
		{
			name: "potion",
			trade: villagerTrade{
				buy: "minecraft:emerald", buyCount: 3,
				sell: "minecraft:potion", sellCount: 1, dynamic: "potion",
			},
			check: func(t *testing.T, stack item.Stack) {
				if stack.PotionID <= 0 {
					t.Fatal("药水报价缺少 potion_contents 药水 ID")
				}
				if len(stack.AppendSlot(nil)) == 0 {
					t.Fatal("药水槽位编码为空")
				}
			},
		},
		{
			name: "tipped_arrow",
			trade: villagerTrade{
				buy: "minecraft:emerald", buyCount: 1,
				sell: "minecraft:tipped_arrow", sellCount: 5, dynamic: "potion",
			},
			check: func(t *testing.T, stack item.Stack) {
				if stack.PotionID <= 0 {
					t.Fatal("药箭报价缺少药水 ID")
				}
				if len(stack.AppendSlot(nil)) == 0 {
					t.Fatal("药箭槽位编码为空")
				}
			},
		},
	}
	offers := make([]merchantOffer, 0, len(cases))
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			offer, ok := buildVillagerOfferWithServer(tc.trade, random, instance)
			if !ok {
				t.Fatal("动态报价构造失败")
			}
			tc.check(t, offer.Sell)
			encoded := offer.Sell.AppendSlot(nil)
			if len(encoded) == 0 {
				t.Fatal("动态报价槽位编码为空")
			}
			offers = append(offers, offer)
		})
	}
	// JSON 持久化往返保留动态组件。
	records := storedMerchantOffers(offers)
	raw, err := json.Marshal(records)
	if err != nil {
		t.Fatal(err)
	}
	var decoded []merchantOfferRecord
	if err := json.Unmarshal(raw, &decoded); err != nil {
		t.Fatal(err)
	}
	restored := loadMerchantOffers(decoded)
	if len(restored) != len(offers) {
		t.Fatalf("恢复报价数 = %d, want %d", len(restored), len(offers))
	}
	if len(restored[0].Sell.Enchantments) != len(offers[0].Sell.Enchantments) {
		t.Fatalf("附魔书附魔未持久化: %+v", restored[0].Sell.Enchantments)
	}
	oldID, _ := offers[1].Sell.MapID()
	newID, ok := restored[1].Sell.MapID()
	if !ok || newID != oldID {
		t.Fatalf("地图 ID 未持久化: %d/%v, want %d", newID, ok, oldID)
	}
	if restored[2].Sell.PotionID != offers[2].Sell.PotionID || restored[2].Sell.PotionID <= 0 {
		t.Fatalf("药水 ID 未持久化: %d, want %d", restored[2].Sell.PotionID, offers[2].Sell.PotionID)
	}
	if restored[3].Sell.PotionID != offers[3].Sell.PotionID || restored[3].Sell.PotionID <= 0 {
		t.Fatalf("药箭 ID 未持久化: %d, want %d", restored[3].Sell.PotionID, offers[3].Sell.PotionID)
	}
	// 生成路径确实会把动态报价加入职业等级报价池。
	librarian := generateVillagerOffersWithServer(villagerProfessionLibrarian, 2, random, instance)
	foundBook := false
	for _, offer := range librarian {
		if name, _ := registry.ItemName(offer.Sell.ItemID); name == "minecraft:enchanted_book" && len(offer.Sell.Enchantments) > 0 {
			foundBook = true
		}
	}
	if !foundBook {
		t.Fatalf("图书管理员 2 级未生成附魔书报价: %+v", librarian)
	}
}
