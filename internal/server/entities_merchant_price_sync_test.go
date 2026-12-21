//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"math"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 村民报价包的购买数量必须与结算（merchantAdjustedBuy）一致：村庄英雄
// 折扣、SpecialPrice 与 Demand/PriceMultiplier 都在编码时叠加，且不修改
// 存储的报价。公式与近似见 merchant.go 的 merchantAdjustedBuy /
// appendMerchantOffer / sendMerchantOffers。

// merchantPacketStack 是测试从报价包里解出的 ItemCost 或 Slot。
type merchantPacketStack struct {
	itemID int32
	count  int32
}

// merchantPacketOffer 是测试从报价包里解出的一份报价。
type merchantPacketOffer struct {
	buy             merchantPacketStack
	sell            merchantPacketStack
	buyB            merchantPacketStack
	hasBuyB         bool
	disabled        bool
	uses            int32
	maxUses         int32
	xp              int32
	specialPrice    int32
	priceMultiplier float32
	demand          int32
}

func decodeMerchantPacketVarInt(t *testing.T, data []byte, offset *int) int32 {
	t.Helper()
	value, size, err := protocol.DecodeVarInt(data[*offset:])
	if err != nil {
		t.Fatalf("decode varint at %d: %v", *offset, err)
	}
	*offset += size
	return value
}

func decodeMerchantPacketBool(t *testing.T, data []byte, offset *int) bool {
	t.Helper()
	if *offset >= len(data) {
		t.Fatalf("read bool at %d past end of %d-byte payload", *offset, len(data))
	}
	value := data[*offset]
	*offset = *offset + 1
	if value > 1 {
		t.Fatalf("bool byte = %d, want 0 or 1", value)
	}
	return value == 1
}

func decodeMerchantPacketInt32(t *testing.T, data []byte, offset *int) int32 {
	t.Helper()
	if *offset+4 > len(data) {
		t.Fatalf("read int32 at %d past end of %d-byte payload", *offset, len(data))
	}
	value := int32(binary.BigEndian.Uint32(data[*offset:]))
	*offset += 4
	return value
}

// decodeMerchantPacketCost 解析 ItemCost：物品 Holder（注册表 ID + 1）、
// 数量、DataComponentExactPredicate 的期望组件数量；测试报价不带组件。
func decodeMerchantPacketCost(t *testing.T, data []byte, offset *int) merchantPacketStack {
	t.Helper()
	holder := decodeMerchantPacketVarInt(t, data, offset)
	if holder == 0 {
		t.Fatalf("ItemCost item Holder = 0（直接值/inline），want 注册表 ID + 1")
	}
	cost := merchantPacketStack{
		itemID: holder - 1,
		count:  decodeMerchantPacketVarInt(t, data, offset),
	}
	if expected := decodeMerchantPacketVarInt(t, data, offset); expected != 0 {
		t.Fatalf("ItemCost expected components = %d, want 0", expected)
	}
	return cost
}

// decodeMerchantPacketSlot 解析 Slot（数量、物品 ID、空组件补丁）。
func decodeMerchantPacketSlot(t *testing.T, data []byte, offset *int) merchantPacketStack {
	t.Helper()
	count := decodeMerchantPacketVarInt(t, data, offset)
	if count <= 0 {
		return merchantPacketStack{}
	}
	stack := merchantPacketStack{count: count, itemID: decodeMerchantPacketVarInt(t, data, offset)}
	if added := decodeMerchantPacketVarInt(t, data, offset); added != 0 {
		t.Fatalf("Slot added components = %d, want 0", added)
	}
	if removed := decodeMerchantPacketVarInt(t, data, offset); removed != 0 {
		t.Fatalf("Slot removed components = %d, want 0", removed)
	}
	return stack
}

// decodeMerchantOffersPacket 解析整个 Merchant Offers 包，返回报价列表与
// 尾部的 villagerLevel、villagerXp（1.21.11 中二者都是 VarInt），并校验
// 两个标志之后没有残留字节。
func decodeMerchantOffersPacket(t *testing.T, payload []byte) ([]merchantPacketOffer, int32, int32) {
	t.Helper()
	offset := 0
	if id := decodeMerchantPacketVarInt(t, payload, &offset); id != protocol.PlayPacketIDMerchantOffers {
		t.Fatalf("packet id = %#x, want %#x", id, protocol.PlayPacketIDMerchantOffers)
	}
	_ = decodeMerchantPacketVarInt(t, payload, &offset) // window id
	count := decodeMerchantPacketVarInt(t, payload, &offset)
	offers := make([]merchantPacketOffer, 0, count)
	for i := int32(0); i < count; i++ {
		var offer merchantPacketOffer
		offer.buy = decodeMerchantPacketCost(t, payload, &offset)
		offer.sell = decodeMerchantPacketSlot(t, payload, &offset)
		offer.hasBuyB = decodeMerchantPacketBool(t, payload, &offset)
		if offer.hasBuyB {
			offer.buyB = decodeMerchantPacketCost(t, payload, &offset)
		}
		offer.disabled = decodeMerchantPacketBool(t, payload, &offset)
		offer.uses = decodeMerchantPacketInt32(t, payload, &offset)
		offer.maxUses = decodeMerchantPacketInt32(t, payload, &offset)
		offer.xp = decodeMerchantPacketInt32(t, payload, &offset)
		offer.specialPrice = decodeMerchantPacketInt32(t, payload, &offset)
		offer.priceMultiplier = math.Float32frombits(uint32(decodeMerchantPacketInt32(t, payload, &offset)))
		offer.demand = decodeMerchantPacketInt32(t, payload, &offset)
		offers = append(offers, offer)
	}
	level := decodeMerchantPacketVarInt(t, payload, &offset)
	xp := decodeMerchantPacketVarInt(t, payload, &offset)
	_ = decodeMerchantPacketBool(t, payload, &offset) // show progress
	_ = decodeMerchantPacketBool(t, payload, &offset) // can restock
	if offset != len(payload) {
		t.Fatalf("merchant offers packet has %d trailing bytes", len(payload)-offset)
	}
	return offers, level, xp
}

// TestMerchantOffersEncodeAdjustedBuy 验证打开窗口时的报价包按玩家的村庄
// 英雄等级、SpecialPrice 与 Demand/PriceMultiplier 调整第一个购买项，且
// 不修改存储的报价。
func TestMerchantOffersEncodeAdjustedBuy(t *testing.T) {
	cases := []struct {
		name      string
		player    string
		amplifier int32
		special   int32
		demand    int32
		mult      float32
		wantCount int32
	}{
		{"non-hero", "PriceNonHero", -1, 0, 0, 0.05, 10},
		{"hero-level-one", "PriceHeroOne", 0, 0, 0, 0.05, 7},
		{"hero-level-two", "PriceHeroTwo", 1, 0, 0, 0.05, 5},
		{"special-price-discount", "PriceSpecial", -1, -3, 0, 0.05, 7},
		{"special-price-clamped", "PriceClamped", -1, -50, 0, 0.05, 1},
		{"demand-markup", "PriceDemand", -1, 0, 4, 0.5, 30},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			instance, player, conn := newMerchantTradeTestPlayer(t, test.player)
			if test.amplifier >= 0 {
				player.applyEffect(registry.MobEffectHeroOfTheVillage, 1200, test.amplifier, false)
			}
			offer := merchantOffer{
				Buy:             merchantTestStack(t, "minecraft:stick", 10),
				Sell:            merchantTestStack(t, "minecraft:emerald", 1),
				MaxUses:         12,
				XP:              2,
				SpecialPrice:    test.special,
				Demand:          test.demand,
				PriceMultiplier: test.mult,
			}
			container, _ := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})

			offers, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers))
			if len(offers) != 1 {
				t.Fatalf("报价包数量 = %d, want 1", len(offers))
			}
			if got := offers[0].buy; got.itemID != offer.Buy.ItemID || got.count != test.wantCount {
				t.Fatalf("报价包第一个购买项 = %+v, want id=%d count=%d",
					got, offer.Buy.ItemID, test.wantCount)
			}
			if got := offers[0].sell; got.itemID != offer.Sell.ItemID || got.count != offer.Sell.Count {
				t.Fatalf("报价包出售项 = %+v, want %+v", got, offer.Sell)
			}
			if offers[0].hasBuyB {
				t.Fatalf("报价包意外包含第二个购买项")
			}
			if offers[0].specialPrice != test.special || offers[0].demand != test.demand ||
				offers[0].priceMultiplier != test.mult {
				t.Fatalf("报价包价格字段 = %d/%d/%v, want %d/%d/%v",
					offers[0].specialPrice, offers[0].demand, offers[0].priceMultiplier,
					test.special, test.demand, test.mult)
			}

			container.merchant.mu.Lock()
			stored := container.merchant.offers[0]
			container.merchant.mu.Unlock()
			if stored.Buy.Count != 10 || stored.Buy.ItemID != offer.Buy.ItemID {
				t.Fatalf("报价包编码修改了存储报价：%+v", stored.Buy)
			}
			if stored.SpecialPrice != test.special || stored.Demand != test.demand {
				t.Fatalf("报价包编码修改了存储价格字段：%d/%d", stored.SpecialPrice, stored.Demand)
			}
		})
	}
}

// TestMerchantOffersEncodeSecondCost 验证第二个购买项按存储值编码、数量
// 至少为 1，并且第一个购买项的折扣不影响第二个购买项。
func TestMerchantOffersEncodeSecondCost(t *testing.T) {
	instance, player, conn := newMerchantTradeTestPlayer(t, "PriceSecondCost")
	player.applyEffect(registry.MobEffectHeroOfTheVillage, 1200, 0, false)
	buyB := merchantTestStack(t, "minecraft:emerald", 2)
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		BuyB:            &buyB,
		MaxUses:         12,
		XP:              2,
		PriceMultiplier: 0.05,
	}
	container, _ := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})

	offers, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers))
	if len(offers) != 1 || !offers[0].hasBuyB {
		t.Fatalf("报价包缺少第二个购买项：%+v", offers)
	}
	if got := offers[0].buy; got.itemID != offer.Buy.ItemID || got.count != 7 {
		t.Fatalf("村庄英雄 I 的第一个购买项 = %+v, want id=%d count=7", got, offer.Buy.ItemID)
	}
	if got := offers[0].buyB; got.itemID != buyB.ItemID || got.count != 2 {
		t.Fatalf("报价包第二个购买项 = %+v, want %+v", got, buyB)
	}
	container.merchant.mu.Lock()
	stored := container.merchant.offers[0]
	container.merchant.mu.Unlock()
	if stored.BuyB == nil || stored.BuyB.Count != 2 || stored.Buy.Count != 10 {
		t.Fatalf("报价包编码修改了存储报价：buy=%+v buyB=%+v", stored.Buy, stored.BuyB)
	}

	// 存储的第二个购买项数量异常（0）时，包里仍然编码为合法数量 1。
	invalidBuyB := merchantTestStack(t, "minecraft:emerald", 1)
	invalidBuyB.Count = 0
	instance2, player2, conn2 := newMerchantTradeTestPlayer(t, "PriceSecondClamp")
	offerWithInvalidBuyB := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		BuyB:            &invalidBuyB,
		MaxUses:         12,
		XP:              2,
		PriceMultiplier: 0.05,
	}
	openMerchantTestWindow(t, instance2, player2, []merchantOffer{offerWithInvalidBuyB})
	clamped, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn2, protocol.PlayPacketIDMerchantOffers))
	if len(clamped) != 1 || !clamped[0].hasBuyB {
		t.Fatalf("报价包缺少第二个购买项：%+v", clamped)
	}
	if got := clamped[0].buyB; got.itemID != invalidBuyB.ItemID || got.count != 1 {
		t.Fatalf("第二个购买项数量未 clamp 到 1：%+v", got)
	}
}

// TestMerchantOffersHeroChangeResends 验证窗口打开期间获得村庄英雄效果后，
// 存活性检查重发带折扣的报价包，且存储报价保持基础数量。
func TestMerchantOffersHeroChangeResends(t *testing.T) {
	instance, player, conn := newMerchantTradeTestPlayer(t, "PriceHeroChange")
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              2,
		PriceMultiplier: 0.05,
	}
	container, _ := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})

	before, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers))
	if len(before) != 1 || before[0].buy.count != 10 {
		t.Fatalf("无村庄英雄时报价包购买项 = %+v, want count=10", before)
	}

	player.applyEffect(registry.MobEffectHeroOfTheVillage, 1200, 0, false)
	if !instance.merchantStillValid(player, container.merchant) {
		t.Fatal("窗口应保持有效")
	}
	after, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers))
	if len(after) != 1 || after[0].buy.count != 7 {
		t.Fatalf("获得村庄英雄后报价包购买项 = %+v, want count=7", after)
	}
	container.merchant.mu.Lock()
	heroLevel := container.merchant.heroLevel
	stored := container.merchant.offers[0].Buy.Count
	container.merchant.mu.Unlock()
	if heroLevel != 1 {
		t.Fatalf("窗口 heroLevel = %d, want 1", heroLevel)
	}
	if stored != 10 {
		t.Fatalf("重发报价包修改了存储报价：Buy.Count = %d, want 10", stored)
	}
}

// TestMerchantOffersAfterTradeReflectUsesAndDemand 验证交易后重发的报价包
// 带上新的使用次数与 updateDemand 后的需求，且存储报价的基础数量不被修改。
func TestMerchantOffersAfterTradeReflectUsesAndDemand(t *testing.T) {
	instance, player, conn := newMerchantTradeTestPlayer(t, "PriceAfterTrade")
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              2,
		Demand:          1,
		PriceMultiplier: 0.5,
	}
	container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})

	before, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers))
	if len(before) != 1 || before[0].buy.count != 15 || before[0].uses != 0 || before[0].demand != 1 {
		t.Fatalf("打开窗口时的报价 = %+v, want buy=15 uses=0 demand=1", before)
	}

	// 交易前需求上涨：结算与重发的报价包都必须使用新的需求。
	container.merchant.mu.Lock()
	container.merchant.offers[0].Demand = 2
	container.merchant.mu.Unlock()

	cursor, working := tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 20))
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" || cursor.Count != 1 {
		t.Fatalf("需求调整后的交易结果 = %+v, want 1 emerald", cursor)
	}
	if !working[merchantInputSlotA].IsEmpty() {
		t.Fatalf("交易后输入槽 = %+v, want empty", working[merchantInputSlotA])
	}

	after, _, _ := decodeMerchantOffersPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers))
	if len(after) != 1 {
		t.Fatalf("报价包数量 = %d, want 1", len(after))
	}
	// updateDemand：2 + 1 - (12 - 1) < 0，夹到 0，因此购买数量回到基础 10。
	if after[0].buy.count != 10 || after[0].uses != 1 || after[0].demand != 0 {
		t.Fatalf("交易后的报价 = %+v, want buy=10 uses=1 demand=0", after[0])
	}
	if after[0].disabled {
		t.Fatalf("使用 1/12 次后报价不应售罄")
	}

	container.merchant.mu.Lock()
	stored := container.merchant.offers[0]
	container.merchant.mu.Unlock()
	if stored.Buy.Count != 10 {
		t.Fatalf("交易修改了存储报价：Buy.Count = %d, want 10", stored.Buy.Count)
	}
	instance.entityMu.Lock()
	mobBuy := villager.TradeOffers[0].Buy.Count
	instance.entityMu.Unlock()
	if mobBuy != 10 {
		t.Fatalf("写回 mob 的报价被修改：Buy.Count = %d, want 10", mobBuy)
	}
}
