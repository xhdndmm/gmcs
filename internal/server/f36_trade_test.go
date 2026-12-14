//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F36 村民交易残差测试：经验奖励量、工作站重新认领、需求更新、流浪商人
// 村庄英雄边界、成交音效。实现依据见 merchant.go 的对应注释。

// TestF36TradeVillagerRewardXPAmount 验证村民成交按原版奖励 3..6 经验，
// offer.XP 只作为是否奖励的开关；XP=0 的报价不产生经验。
func TestF36TradeVillagerRewardXPAmount(t *testing.T) {
	t.Run("positive-xp", func(t *testing.T) {
		instance, player, _ := newMerchantTradeTestPlayer(t, "F36TradeXP")
		offer := merchantOffer{
			Buy:             merchantTestStack(t, "minecraft:stick", 24),
			Sell:            merchantTestStack(t, "minecraft:emerald", 1),
			MaxUses:         12,
			XP:              1,
			PriceMultiplier: 0.05,
		}
		container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
		cursor, working := tradeMerchantTestOffer(instance, player, container,
			merchantTestStack(t, "minecraft:stick", 24))
		if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" || cursor.Count != 1 {
			t.Fatalf("交易结果 = %+v, want 1 emerald", cursor)
		}
		if !working[merchantInputSlotA].IsEmpty() {
			t.Fatalf("交易后输入槽 = %+v, want empty", working[merchantInputSlotA])
		}

		container.merchant.mu.Lock()
		xp, level := container.merchant.xp, container.merchant.level
		container.merchant.mu.Unlock()
		if xp < 3 || xp > 6 {
			t.Fatalf("村民交易经验 = %d, want 3..6（原版 3 + nextInt(4)）", xp)
		}
		if level != 1 {
			t.Fatalf("一次奖励后的等级 = %d, want 1", level)
		}
		instance.entityMu.Lock()
		mobXP := villager.TradeXP
		instance.entityMu.Unlock()
		if mobXP != xp {
			t.Fatalf("mob 写回经验 = %d, want %d", mobXP, xp)
		}
	})

	t.Run("zero-xp", func(t *testing.T) {
		instance, player, _ := newMerchantTradeTestPlayer(t, "F36TradeNoXP")
		offer := merchantOffer{
			Buy:             merchantTestStack(t, "minecraft:stick", 24),
			Sell:            merchantTestStack(t, "minecraft:emerald", 1),
			MaxUses:         12,
			XP:              0,
			PriceMultiplier: 0.05,
		}
		container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
		cursor, _ := tradeMerchantTestOffer(instance, player, container,
			merchantTestStack(t, "minecraft:stick", 24))
		if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" {
			t.Fatalf("XP=0 的交易结果 = %+v, want emerald", cursor)
		}

		container.merchant.mu.Lock()
		xp, level := container.merchant.xp, container.merchant.level
		container.merchant.mu.Unlock()
		if xp != 0 || level != 1 {
			t.Fatalf("XP=0 交易后 xp/level = %d/%d, want 0/1", xp, level)
		}
		instance.entityMu.Lock()
		mobXP := villager.TradeXP
		instance.entityMu.Unlock()
		if mobXP != 0 {
			t.Fatalf("XP=0 时 mob 经验 = %d, want 0", mobXP)
		}
	})
}

// TestF36TradeVillagerReclaimsSameProfessionJobSite 验证失去工作站但保留
// 职业的村民可以认领同职业的新工作站，且不同职业的村民不会被抢走。
func TestF36TradeVillagerReclaimsSameProfessionJobSite(t *testing.T) {
	instance := newVillagerProfessionTestServer(t)
	dim := world.DimensionOverworld
	spawnX, spawnY, spawnZ := instance.spawnPositionFor(dim)
	librarian := instance.addMob(dim, mobVillager, spawnX+2, spawnY, spawnZ)
	farmer := instance.addMob(dim, mobVillager, spawnX+4, spawnY, spawnZ)
	if librarian == nil || farmer == nil {
		t.Fatal("生成村民失败")
	}
	instance.entityMu.Lock()
	librarian.Baby = false
	librarian.Profession = villagerProfessionLibrarian
	librarian.HasJobSite = false
	farmer.Baby = false
	farmer.Profession = villagerProfessionFarmer
	farmer.HasJobSite = false
	instance.entityMu.Unlock()

	blockX, blockY, blockZ := int(spawnX), int(spawnY), int(spawnZ)
	instance.claimVillagerJobSite(dim, blockX, blockY, blockZ, "minecraft:lectern")

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	if librarian.Profession != villagerProfessionLibrarian || !librarian.HasJobSite ||
		librarian.JobSite != [3]int{blockX, blockY, blockZ} {
		t.Fatalf("同职业村民认领结果 = profession %d, hasJobSite %v, jobSite %v; want librarian, true, %v",
			librarian.Profession, librarian.HasJobSite, librarian.JobSite, [3]int{blockX, blockY, blockZ})
	}
	if farmer.Profession != villagerProfessionFarmer || farmer.HasJobSite {
		t.Fatalf("异职业村民被错误认领 = profession %d, hasJobSite %v; want farmer, false",
			farmer.Profession, farmer.HasJobSite)
	}
}

// TestF36TradeDemandUpdateFormula 验证原版 MerchantOffer.updateDemand 的
// demand + uses - (maxUses - uses) 累积与下限 0。
func TestF36TradeDemandUpdateFormula(t *testing.T) {
	cases := []struct {
		name    string
		demand  int32
		uses    int32
		maxUses int32
		want    int32
	}{
		{"early-use", 0, 1, 12, 0},
		{"over-half", 0, 7, 12, 2},
		{"sold-out", 0, 12, 12, 12},
		{"existing-demand-decays", 8, 1, 12, 0},
		{"negative-clamped", -3, 1, 12, 0},
		{"invalid-max-uses", 4, 1, 0, 4},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			offer := merchantOffer{Demand: test.demand, Uses: test.uses, MaxUses: test.maxUses}
			offer.updateDemand()
			if offer.Demand != test.want {
				t.Fatalf("updateDemand() = %d, want %d", offer.Demand, test.want)
			}
		})
	}
}

// TestF36TradeWanderingTraderIgnoresHeroOfTheVillage 验证村庄英雄折扣只
// 作用于村民：流浪商人的报价包与结算都使用基础购买数量。
func TestF36TradeWanderingTraderIgnoresHeroOfTheVillage(t *testing.T) {
	instance, player, conn := newMerchantTradeTestPlayer(t, "F36TraderHero")
	player.applyEffect(registry.MobEffectHeroOfTheVillage, 1200, 0, false)
	x, y, z := instance.spawnPositionFor(player.dimensionID())
	trader := instance.addMob(player.dimensionID(), mobWanderingTrader, x+2, y, z)
	if trader == nil {
		t.Fatal("生成流浪商人失败")
	}
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              1,
		PriceMultiplier: 0.05,
	}
	instance.entityMu.Lock()
	trader.TradeOffers = []merchantOffer{offer}
	trader.TradeXP = 0
	trader.TradeLevel = 1
	instance.entityMu.Unlock()
	if !instance.tryOpenMerchant(player, trader.ID) {
		t.Fatal("流浪商人交易窗口未打开")
	}
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("流浪商人容器缺失")
	}
	container.merchant.mu.Lock()
	heroLevel := container.merchant.heroLevel
	container.merchant.mu.Unlock()
	if heroLevel != 0 {
		t.Fatalf("流浪商人窗口 heroLevel = %d, want 0", heroLevel)
	}

	offers, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers))
	if len(offers) != 1 || offers[0].buy.count != 10 {
		t.Fatalf("流浪商人报价包 = %+v, want 1 条基础数量 10", offers)
	}
	cursor, working := tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 10))
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" {
		t.Fatalf("流浪商人交易结果 = %+v, want emerald", cursor)
	}
	if !working[merchantInputSlotA].IsEmpty() {
		t.Fatalf("流浪商人交易后输入槽 = %+v, want empty（不应按村庄英雄折扣只扣 7）", working[merchantInputSlotA])
	}
}

// TestF36TradeMerchantTradeSound 验证成功交易广播原版
// entity.villager.trade 坐标音效。
func TestF36TradeMerchantTradeSound(t *testing.T) {
	instance, player, conn := newMerchantTradeTestPlayer(t, "F36TradeSound")
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 24),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              1,
		PriceMultiplier: 0.05,
	}
	container, _ := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
	cursor, _ := tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 24))
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" {
		t.Fatalf("交易结果 = %+v, want emerald", cursor)
	}

	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDSoundEffect)
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.villager.trade")
	if !ok {
		t.Fatal("缺少 entity.villager.trade 声音注册表项")
	}
	_, _, x, y, z := container.merchant.target()
	want := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryNeutral, x, y, z, 1, 1, 0)
	if !bytes.Equal(payload, want) {
		t.Fatalf("成交音效包 = %x, want %x", payload, want)
	}
}
