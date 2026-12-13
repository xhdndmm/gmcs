//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 村民交易经验、等级与价格调整测试（公式与近似见 merchant.go 的
// merchantLevelForXP / merchantAdjustedBuy 注释）：
//   - 10/70/150/250 经验把等级从 1 升到 2..5；
//   - offer.XP > 0 时成功交易奖励 3..6 经验（原版奖励量不是 offer.XP），
//     并写回 mob，交易后重发的报价包带上新等级与新经验；
//   - 村庄英雄 I 级 -30%、每多一级额外 -20% 的近似折扣生效，且只按折扣
//     后的数量扣除输入；
//   - 需求加价按基础数量 × PriceMultiplier × Demand，SpecialPrice 与
//     需求调整后购买数量至少为 1；
//   - 没有村庄英雄时购买数量保持基础值。

// newMerchantTradeTestPlayer 启动测试服务端并让一名玩家完成登录，返回
// 服务端、会话与连接。后台实体 Tick 关闭，交易由测试直接驱动。
func newMerchantTradeTestPlayer(t *testing.T, name string) (*Server, *session, net.Conn) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	processBarrier(t, conn)
	return instance, player, conn
}

func merchantTestStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("item.FromName(%q, %d): %v", name, count, err)
	}
	return stack
}

// openMerchantTestWindow 在玩家附近生成一名村民并直接打开交易窗口。报价
// 在打开前写入 mob，避免依赖职业交易表。
func openMerchantTestWindow(t *testing.T, instance *Server, player *session, offers []merchantOffer) (*containerState, *mob) {
	t.Helper()
	x, y, z := instance.spawnPositionFor(player.dimensionID())
	villager := instance.addMob(player.dimensionID(), mobVillager, x+2, y, z)
	instance.entityMu.Lock()
	villager.TradeOffers = cloneMerchantOffers(offers)
	villager.TradeXP = 0
	villager.TradeLevel = 1
	instance.entityMu.Unlock()
	if !instance.tryOpenMerchant(player, villager.ID) {
		t.Fatal("merchant window did not open")
	}
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("merchant container missing")
	}
	return container, villager
}

// tradeMerchantTestOffer 选中第 0 份报价，把 input 放入购买槽 A 并从结果
// 槽取出物品，返回光标与结算后的输入槽副本。
func tradeMerchantTestOffer(instance *Server, player *session, container *containerState, input item.Stack) (item.Stack, []item.Stack) {
	container.mu.Lock()
	container.slots[merchantInputSlotA] = input
	working := append([]item.Stack(nil), container.slots...)
	container.mu.Unlock()
	container.merchant.mu.Lock()
	container.merchant.selected = 0
	container.merchant.mu.Unlock()
	cursor := instance.merchantResultClick(player,
		merchantSlotBacking{server: instance, player: player, container: container},
		working, item.Empty(), protocol.ContainerClick{
			Slot: merchantResultSlot, Mode: protocol.ClickModePickup, MouseButton: 0,
		})
	return cursor, working
}

// merchantOffersLevelXP 从 Merchant Offers 包尾部读取等级与经验：报价流之后
// 固定是 int32 等级、int32 经验与两个 bool 标志。
func merchantOffersLevelXP(t *testing.T, payload []byte) (int32, int32) {
	t.Helper()
	const tailSize = 4 + 4 + 1 + 1
	if len(payload) < tailSize {
		t.Fatalf("merchant offers payload = %d bytes, want at least %d", len(payload), tailSize)
	}
	tail := payload[len(payload)-tailSize:]
	level := int32(binary.BigEndian.Uint32(tail[0:4]))
	xp := int32(binary.BigEndian.Uint32(tail[4:8]))
	return level, xp
}

// TestMerchantLevelForXPThresholds 验证原版 1..5 级的经验门槛。
func TestMerchantLevelForXPThresholds(t *testing.T) {
	cases := []struct {
		xp    int32
		level int32
	}{
		{0, 1}, {9, 1}, {10, 2}, {69, 2}, {70, 3},
		{149, 3}, {150, 4}, {249, 4}, {250, 5}, {1000, 5},
	}
	for _, test := range cases {
		if got := merchantLevelForXP(test.xp); got != test.level {
			t.Fatalf("merchantLevelForXP(%d) = %d, want %d", test.xp, got, test.level)
		}
	}
}

// TestMerchantAdjustedBuy 验证 Demand/PriceMultiplier、SpecialPrice 与村庄
// 英雄折扣的叠加，以及购买数量至少为 1。
func TestMerchantAdjustedBuy(t *testing.T) {
	stick := func(count int32) item.Stack {
		return merchantTestStack(t, "minecraft:stick", count)
	}
	cases := []struct {
		name  string
		offer merchantOffer
		hero  int32
		want  int32
	}{
		{"non-hero", merchantOffer{Buy: stick(10), PriceMultiplier: 0.05}, 0, 10},
		{"single-cost-no-adjustment", merchantOffer{Buy: stick(1), Demand: 4, SpecialPrice: 3, PriceMultiplier: 0.5}, 0, 1},
		{"demand-markup", merchantOffer{Buy: stick(2), Demand: 4, PriceMultiplier: 0.5}, 0, 6},
		{"demand-discount-ignored", merchantOffer{Buy: stick(10), Demand: -2, PriceMultiplier: 0.05}, 0, 10},
		{"demand-uses-base-count", merchantOffer{Buy: stick(10), Demand: 2, PriceMultiplier: 0.5}, 0, 20},
		{"demand-clamped-to-stack", merchantOffer{Buy: stick(64), Demand: 1, PriceMultiplier: 1}, 0, 64},
		{"special-price-discount", merchantOffer{Buy: stick(10), SpecialPrice: -3}, 0, 7},
		{"special-price-clamped", merchantOffer{Buy: stick(5), SpecialPrice: -50}, 0, 1},
		{"hero-level-one", merchantOffer{Buy: stick(10)}, 1, 7},
		{"hero-level-two", merchantOffer{Buy: stick(10)}, 2, 5},
		{"hero-discount-clamped", merchantOffer{Buy: stick(2), SpecialPrice: -9}, 3, 1},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			base := test.offer.Buy.Count
			if got := merchantAdjustedBuy(test.offer, test.hero); got.Count != test.want {
				t.Fatalf("merchantAdjustedBuy() = %d, want %d", got.Count, test.want)
			}
			if test.offer.Buy.Count != base {
				t.Fatalf("merchantAdjustedBuy 修改了存储报价：%d -> %d", base, test.offer.Buy.Count)
			}
		})
	}
}

// TestMerchantTradeGrantsXPAndLevelsUp 验证 offer.XP > 0 时交易奖励原版
// 3..6 经验并写回窗口与 mob，且交易后重发的报价包携带升级后的等级与经验。
func TestMerchantTradeGrantsXPAndLevelsUp(t *testing.T) {
	instance, player, conn := newMerchantTradeTestPlayer(t, "TradeXP")
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 24),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              1,
		PriceMultiplier: 0.05,
	}
	container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})

	// 打开窗口时的报价包：1 级、0 经验。
	before := expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers)
	if level, xp := merchantOffersLevelXP(t, before); level != 1 || xp != 0 {
		t.Fatalf("打开的报价包 level/xp = %d/%d, want 1/0", level, xp)
	}

	// 9 经验 + 一次 3..6 奖励跨过 10 经验门槛，验证升级路径。
	container.merchant.mu.Lock()
	container.merchant.xp = 9
	container.merchant.mu.Unlock()
	instance.entityMu.Lock()
	villager.TradeXP = 9
	instance.entityMu.Unlock()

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
	if xp < 12 || xp > 15 || level != 2 {
		t.Fatalf("窗口交易 xp/level = %d/%d, want 12..15/2", xp, level)
	}

	instance.entityMu.Lock()
	mobXP, mobLevel := villager.TradeXP, villager.TradeLevel
	instance.entityMu.Unlock()
	if mobXP != xp || mobLevel != 2 {
		t.Fatalf("mob 写回 xp/level = %d/%d, want %d/2", mobXP, mobLevel, xp)
	}

	// 交易后服务端重发报价包（客户端据此刷新售罄状态），等级/经验随包更新。
	after := expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers)
	if level, gotXP := merchantOffersLevelXP(t, after); level != 2 || gotXP != xp {
		t.Fatalf("交易后的报价包 level/xp = %d/%d, want 2/%d", level, gotXP, xp)
	}
}

// TestMerchantHeroOfTheVillageDiscount 验证村庄英雄折扣按等级生效，且服务
// 端只按折扣后的数量扣除输入。
func TestMerchantHeroOfTheVillageDiscount(t *testing.T) {
	cases := []struct {
		name      string
		player    string
		amplifier int32
		wantHero  int32
		wantCost  int32
	}{
		{"level-one", "HeroOne", 0, 1, 7},
		{"level-two", "HeroTwo", 1, 2, 5},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			instance, player, _ := newMerchantTradeTestPlayer(t, test.player)
			player.applyEffect(registry.MobEffectHeroOfTheVillage, 1200, test.amplifier, false)
			offer := merchantOffer{
				Buy:             merchantTestStack(t, "minecraft:stick", 10),
				Sell:            merchantTestStack(t, "minecraft:emerald", 1),
				MaxUses:         12,
				XP:              2,
				PriceMultiplier: 0.05,
			}
			container, _ := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})

			container.merchant.mu.Lock()
			heroLevel := container.merchant.heroLevel
			adjusted := merchantAdjustedBuy(container.merchant.offers[0], heroLevel)
			container.merchant.mu.Unlock()
			if heroLevel != test.wantHero {
				t.Fatalf("窗口 heroLevel = %d, want %d", heroLevel, test.wantHero)
			}
			if adjusted.Count != test.wantCost {
				t.Fatalf("村庄英雄（等级 %d）的购买数量 = %d, want %d", heroLevel, adjusted.Count, test.wantCost)
			}

			// 只放折扣后的数量：若服务端仍按基础 10 个校验，交易会失败。
			cursor, working := tradeMerchantTestOffer(instance, player, container,
				merchantTestStack(t, "minecraft:stick", test.wantCost))
			if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" || cursor.Count != 1 {
				t.Fatalf("折扣交易结果 = %+v, want 1 emerald", cursor)
			}
			if !working[merchantInputSlotA].IsEmpty() {
				t.Fatalf("折扣交易后输入槽 = %+v, want empty", working[merchantInputSlotA])
			}
			container.merchant.mu.Lock()
			stored := container.merchant.offers[0].Buy.Count
			container.merchant.mu.Unlock()
			if stored != 10 {
				t.Fatalf("折扣交易修改了存储报价：Buy.Count = %d, want 10", stored)
			}
		})
	}
}

// TestMerchantNonHeroPriceUnchanged 验证没有村庄英雄时购买数量保持基础值，
// 并且少放物品的交易会被拒绝。
func TestMerchantNonHeroPriceUnchanged(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "NoHero")
	offer := merchantOffer{
		Buy:             merchantTestStack(t, "minecraft:stick", 10),
		Sell:            merchantTestStack(t, "minecraft:emerald", 1),
		MaxUses:         12,
		XP:              2,
		PriceMultiplier: 0.05,
	}
	container, _ := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})

	container.merchant.mu.Lock()
	heroLevel := container.merchant.heroLevel
	adjusted := merchantAdjustedBuy(container.merchant.offers[0], heroLevel)
	container.merchant.mu.Unlock()
	if heroLevel != 0 {
		t.Fatalf("无村庄英雄时 heroLevel = %d, want 0", heroLevel)
	}
	if adjusted.Count != 10 {
		t.Fatalf("无村庄英雄时购买数量 = %d, want 10", adjusted.Count)
	}

	cursor, working := tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 9))
	if !cursor.IsEmpty() {
		t.Fatalf("少放物品的交易返回光标 = %+v, want empty", cursor)
	}
	if working[merchantInputSlotA].Count != 9 {
		t.Fatalf("被拒绝的交易扣除了输入：%+v", working[merchantInputSlotA])
	}

	cursor, working = tradeMerchantTestOffer(instance, player, container,
		merchantTestStack(t, "minecraft:stick", 10))
	if name, ok := registry.ItemName(cursor.ItemID); !ok || name != "minecraft:emerald" || cursor.Count != 1 {
		t.Fatalf("基础价格交易结果 = %+v, want 1 emerald", cursor)
	}
	if !working[merchantInputSlotA].IsEmpty() {
		t.Fatalf("基础价格交易后输入槽 = %+v, want empty", working[merchantInputSlotA])
	}
}
