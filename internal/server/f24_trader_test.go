//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F24 流浪商人行为测试。实现依据是反编译 1.21.11 dde WanderingTrader、
// ddf WanderingTraderSpawner、cux TraderLlama 与 ddb VillagerTrades：
//   - updateTrades 从三组报价中分别随机取 2、2、5 条，商人 canRestock=false；
//   - rewardTradeXp 在成交位置生成 3 + random(4) 点经验；
//   - 夜晚隐身药水、白天牛奶；AvoidEntityGoal 躲避僵尸/灾厄村民/僵尸猪灵；
//   - 商队羊驼自动拴到流浪商人，商人消失后解除链接。

// f24TraderNewTradePlayer 启动带一名已登录玩家的测试服务端（交易窗口需要
// 真实会话）。
func f24TraderNewTradePlayer(t *testing.T, name string) (*Server, *session, net.Conn) {
	t.Helper()
	return newMerchantTradeTestPlayer(t, name)
}

// f24TraderAddTraderNearPlayer 在玩家旁 2 格生成一只流浪商人。
func f24TraderAddTraderNearPlayer(t *testing.T, instance *Server, player *session) *mob {
	t.Helper()
	x, y, z := instance.spawnPositionFor(player.dimensionID())
	trader := instance.addMob(player.dimensionID(), mobWanderingTrader, x+2, y, z)
	if trader == nil {
		t.Fatal("生成流浪商人失败")
	}
	return trader
}

// f24TraderStack 构造测试物品栈；name 不带 minecraft: 前缀。
func f24TraderStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName("minecraft:"+name, count)
	if err != nil {
		t.Fatalf("item.FromName(%q, %d): %v", name, count, err)
	}
	return stack
}

// f24TraderXPOrbTotal 汇总服务器当前全部经验球的经验值。
func f24TraderXPOrbTotal(instance *Server) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var total int32
	for _, orb := range instance.xpOrbs {
		if orb != nil {
			total += orb.Value * orb.Count
		}
	}
	return total
}

// f24TraderTestTrader 在测试场地生成一只流浪商人，返回商人与其脚部 Y。
func f24TraderTestTrader(t *testing.T, instance *Server, x, z float64) (*mob, int) {
	t.Helper()
	groundY := hopperTestPad(t, instance, int(x), int(z), 8)
	trader := instance.addMob(world.DimensionOverworld, mobWanderingTrader, x, float64(groundY+1), z)
	if trader == nil {
		t.Fatal("生成流浪商人失败")
	}
	return trader, groundY
}

// TestF24TraderTradePoolsMatchVanilla 验证三组报价的数量与确定性选择结果，
// 以及 maxUses/XP 来自反编译的 VillagerTrades.b 数据。
func TestF24TraderTradePoolsMatchVanilla(t *testing.T) {
	if got := len(wanderingTraderCommonBuyTrades); got != 5 {
		t.Fatalf("common buy pool = %d, want 5", got)
	}
	if got := len(wanderingTraderCommonSellTrades); got != 13 {
		t.Fatalf("common sell pool = %d, want 13", got)
	}
	if got := len(wanderingTraderRareTrades); got != 73 {
		t.Fatalf("rare pool = %d, want 73", got)
	}

	offers := generateMerchantOffers(mobWanderingTrader, villagerProfessionFarmer)
	if len(offers) != 9 {
		t.Fatalf("wandering trader offers = %d, want 9", len(offers))
	}
	emerald := f24TraderStack(t, "emerald", 1)
	water := f24TraderStack(t, "water_bucket", 1)
	packedIce := f24TraderStack(t, "packed_ice", 1)
	tropicalFish := f24TraderStack(t, "tropical_fish_bucket", 1)

	if offers[0].Buy.ItemID != water.ItemID || offers[0].Buy.Count != 1 ||
		offers[0].Sell.ItemID != emerald.ItemID || offers[0].Sell.Count != 2 ||
		offers[0].MaxUses != 2 || offers[0].XP != 1 {
		t.Fatalf("first common buy offer = %+v, want 1 water bucket -> 2 emeralds (max 2, xp 1)", offers[0])
	}
	if offers[2].Buy.ItemID != emerald.ItemID || offers[2].Buy.Count != 1 ||
		offers[2].Sell.ItemID != packedIce.ItemID || offers[2].Sell.Count != 1 ||
		offers[2].MaxUses != 6 || offers[2].XP != 1 {
		t.Fatalf("first common sell offer = %+v, want 1 emerald -> 1 packed ice (max 6, xp 1)", offers[2])
	}
	if offers[4].Buy.ItemID != emerald.ItemID || offers[4].Buy.Count != 3 ||
		offers[4].Sell.ItemID != tropicalFish.ItemID || offers[4].Sell.Count != 1 ||
		offers[4].MaxUses != 4 || offers[4].XP != 1 {
		t.Fatalf("first rare offer = %+v, want 3 emeralds -> 1 tropical fish bucket (max 4, xp 1)", offers[4])
	}
	for i, offer := range offers {
		if offer.Buy.IsEmpty() || offer.Sell.IsEmpty() ||
			offer.Buy.Count < 1 || offer.Sell.Count < 1 ||
			offer.MaxUses < 1 || offer.XP < 1 || offer.PriceMultiplier <= 0 {
			t.Fatalf("offer %d invalid: %+v", i, offer)
		}
	}
}

// TestF24TraderRandomOffersAndNoRestock 验证交易窗口生成 9 条随机报价，
// Merchant Offers 包声明 canRestock=false，且到期的 TradeRestockAt 不会
// 重置流浪商人的售罄报价。
func TestF24TraderRandomOffersAndNoRestock(t *testing.T) {
	instance, player, conn := f24TraderNewTradePlayer(t, "F24TraderRestock")
	trader := f24TraderAddTraderNearPlayer(t, instance, player)
	if !instance.tryOpenMerchant(player, trader.ID) {
		t.Fatal("流浪商人交易窗口未打开")
	}
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		t.Fatal("流浪商人容器缺失")
	}
	if len(container.merchant.offers) != 9 {
		t.Fatalf("random offers = %d, want 9", len(container.merchant.offers))
	}
	if container.merchant.kind != mobWanderingTrader {
		t.Fatalf("merchant kind = %d, want wandering trader", container.merchant.kind)
	}
	// 每组内部必须无重复：WanderingTrader.updateTrades 从候选数组中
	// 逐条移除后随机选择。
	buySeen := make(map[int32]bool, 2)
	for _, offer := range container.merchant.offers[:2] {
		if buySeen[offer.Buy.ItemID] {
			t.Fatalf("common buy 组出现重复物品：%+v", container.merchant.offers[:2])
		}
		buySeen[offer.Buy.ItemID] = true
	}
	sellSeen := make(map[int32]bool, 7)
	for _, offer := range container.merchant.offers[2:4] {
		if sellSeen[offer.Sell.ItemID] {
			t.Fatalf("common sell 组出现重复物品：%+v", container.merchant.offers[2:4])
		}
		sellSeen[offer.Sell.ItemID] = true
	}
	clear(sellSeen)
	for _, offer := range container.merchant.offers[4:] {
		if sellSeen[offer.Sell.ItemID] {
			t.Fatalf("rare 组出现重复物品：%+v", container.merchant.offers[4:])
		}
		sellSeen[offer.Sell.ItemID] = true
	}

	openScreen(t, conn)
	offersPacket := expectPlayPacket(t, conn, protocol.PlayPacketIDMerchantOffers)
	if len(offersPacket) < 2 {
		t.Fatalf("merchant offers packet = %d bytes, want at least 2", len(offersPacket))
	}
	tail := offersPacket[len(offersPacket)-2:]
	if tail[0] != 0 || tail[1] != 0 {
		t.Fatalf("merchant offers flags = showProgress %d / canRestock %d, want 0/0", tail[0], tail[1])
	}

	instance.entityMu.Lock()
	trader.TradeOffers = cloneMerchantOffers(container.merchant.offers)
	for i := range trader.TradeOffers {
		trader.TradeOffers[i].Uses = trader.TradeOffers[i].MaxUses
	}
	trader.TradeRestockAt = 1
	instance.worldAge.Store(10)
	instance.restockMerchantIfDue(trader)
	restocked := false
	for _, offer := range trader.TradeOffers {
		if offer.Uses != offer.MaxUses {
			restocked = true
			break
		}
	}
	instance.entityMu.Unlock()
	if restocked {
		t.Fatal("流浪商人的售罄报价被补货重置，原版 canRestock=false")
	}
}

// TestF24TraderTradeSpawnsExperienceOrbs 验证流浪商人成交生成 3–6 点经验球，
// 而不是累积村民交易等级/经验。
func TestF24TraderTradeSpawnsExperienceOrbs(t *testing.T) {
	instance, player, _ := f24TraderNewTradePlayer(t, "F24TraderXP")
	trader := f24TraderAddTraderNearPlayer(t, instance, player)
	offer := merchantOffer{
		Buy:             f24TraderStack(t, "emerald", 1),
		Sell:            f24TraderStack(t, "kelp", 2),
		MaxUses:         12,
		XP:              2,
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
	container.mu.Lock()
	container.slots[merchantInputSlotA] = f24TraderStack(t, "emerald", 1)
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
	if cursor.ItemID != offer.Sell.ItemID || cursor.Count != 2 {
		t.Fatalf("交易结果 = %+v, want 2 kelp", cursor)
	}
	if xp := f24TraderXPOrbTotal(instance); xp < 3 || xp > 6 {
		t.Fatalf("流浪商人成交经验球 = %d, want 3..6", xp)
	}
	container.merchant.mu.Lock()
	stateXP := container.merchant.xp
	container.merchant.mu.Unlock()
	instance.entityMu.Lock()
	mobXP, mobLevel := trader.TradeXP, trader.TradeLevel
	instance.entityMu.Unlock()
	if stateXP != 0 || mobXP != 0 || mobLevel != 1 {
		t.Fatalf("流浪商人交易 xp/level = %d/%d/%d, want 0/0/1", stateXP, mobXP, mobLevel)
	}
}

// TestF24TraderNightInvisibilityAndDayMilk 验证夜晚喝隐身药水、白天喝牛奶
// 清除全部效果，并同步 WanderingTraderInvisible 状态与元数据包。
func TestF24TraderNightInvisibilityAndDayMilk(t *testing.T) {
	instance := newHopperTestServer(t)
	trader, _ := f24TraderTestTrader(t, instance, 8.5, 8.5)

	instance.worldAge.Store(worldNightStart + 1000)
	instance.entityMu.Lock()
	env, ok := instance.tickWanderingTraderPotionLocked(trader)
	instance.entityMu.Unlock()
	if !ok || len(env.packets) < 2 {
		t.Fatalf("夜晚饮用包 = %d, want 效果与元数据至少 2 个", len(env.packets))
	}
	effect := trader.Effects[registry.MobEffectInvisibility]
	if !effect.active || effect.duration != wanderingTraderPotionDurationTicks || effect.amplifier != 0 {
		t.Fatalf("隐身效果 = %+v, want active duration %d amplifier 0", effect, wanderingTraderPotionDurationTicks)
	}
	if !trader.WanderingTraderInvisible {
		t.Fatal("夜晚喝药后 WanderingTraderInvisible = false")
	}

	applyMobEffectInstance(&trader.Effects, registry.MobEffectSpeed, 100, 1)
	instance.worldAge.Store(6000)
	instance.entityMu.Lock()
	env, ok = instance.tickWanderingTraderPotionLocked(trader)
	instance.entityMu.Unlock()
	if !ok || len(env.packets) == 0 {
		t.Fatal("白天喝牛奶没有产生清除效果包")
	}
	if trader.Effects[registry.MobEffectInvisibility].active ||
		trader.Effects[registry.MobEffectSpeed].active {
		t.Fatal("牛奶没有清除全部状态效果")
	}
	if trader.WanderingTraderInvisible {
		t.Fatal("白天喝牛奶后 WanderingTraderInvisible = true")
	}
}

// TestF24TraderAvoidsUndeadAndIllagers 验证流浪商人躲避附近的原版
// AvoidEntityGoal 目标（僵尸），不躲避普通动物，并在超出 8 格时不触发。
func TestF24TraderAvoidsUndeadAndIllagers(t *testing.T) {
	instance := newHopperTestServer(t)
	trader, groundY := f24TraderTestTrader(t, instance, 8.5, 8.5)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 13.5, float64(groundY+1), 8.5)
	if zombie == nil {
		t.Fatal("生成僵尸失败")
	}
	instance.entityMu.Lock()
	avoided := instance.tickWanderingTraderAvoidLocked(trader)
	panicTicks, panicX := trader.PanicTicks, trader.PanicX
	instance.entityMu.Unlock()
	if !avoided || panicTicks != mobPanicTicks || panicX != zombie.X {
		t.Fatalf("躲僵尸 = %v / panic %d @ %.1f, want true / %d @ %.1f",
			avoided, panicTicks, panicX, mobPanicTicks, zombie.X)
	}

	instance.entityMu.Lock()
	delete(instance.mobs, zombie.ID)
	instance.entityMu.Unlock()
	cow := instance.addMob(world.DimensionOverworld, mobCow, 13.5, float64(groundY+1), 8.5)
	if cow == nil {
		t.Fatal("生成牛失败")
	}
	instance.entityMu.Lock()
	trader.PanicTicks = 0
	avoided = instance.tickWanderingTraderAvoidLocked(trader)
	panicTicks = trader.PanicTicks
	instance.entityMu.Unlock()
	if avoided || panicTicks != 0 {
		t.Fatalf("躲牛 = %v / panic %d, want false / 0", avoided, panicTicks)
	}

	instance.entityMu.Lock()
	delete(instance.mobs, cow.ID)
	instance.entityMu.Unlock()
	farZombie := instance.addMob(world.DimensionOverworld, mobZombie, 30.5, float64(groundY+1), 8.5)
	if farZombie == nil {
		t.Fatal("生成远处僵尸失败")
	}
	instance.entityMu.Lock()
	trader.PanicTicks = 0
	avoided = instance.tickWanderingTraderAvoidLocked(trader)
	panicTicks = trader.PanicTicks
	instance.entityMu.Unlock()
	if avoided || panicTicks != 0 {
		t.Fatalf("8 格外仍躲僵尸 = %v / panic %d, want false / 0", avoided, panicTicks)
	}
}

// TestF24TraderLlamaLeashesToTrader 验证商队羊驼自动拴到流浪商人并向其
// 靠近，商人移除后解除链接并广播 Set Entity Link(0)。
func TestF24TraderLlamaLeashesToTrader(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 8)
	trader := instance.addMob(world.DimensionOverworld, mobWanderingTrader, 10.5, float64(groundY+1), 8.5)
	llama := instance.addMob(world.DimensionOverworld, mobTraderLlama, 4.5, float64(groundY+1), 8.5)
	if trader == nil || llama == nil {
		t.Fatal("生成商人/羊驼失败")
	}
	before := llama.X
	instance.entityMu.Lock()
	before = llama.X
	var moves []pendingMove
	var links []pendingPacket
	instance.tickTraderLlamaFollow(instance.testWorld(), llama, &moves, &links)
	leashed := llama.TraderLlamaLeashedToTrader
	holder, holderID := llama.LeashHolder, llama.LeashHolderID
	moved := llama.X
	instance.entityMu.Unlock()
	if !leashed || holder != trader.UUID || holderID != trader.ID {
		t.Fatalf("商队羊驼牵引 = %v/%d/%d, want true/%v/%d",
			leashed, holderID, holderID, trader.UUID, trader.ID)
	}
	if len(links) != 1 {
		t.Fatalf("建立牵引链接包 = %d, want 1", len(links))
	}
	if moved <= before {
		t.Fatalf("商队羊驼未靠近商人：%.2f -> %.2f", before, moved)
	}

	instance.entityMu.Lock()
	delete(instance.mobs, trader.ID)
	moves = moves[:0]
	links = links[:0]
	instance.tickTraderLlamaFollow(instance.testWorld(), llama, &moves, &links)
	leashed = llama.TraderLlamaLeashedToTrader
	holder, holderID = llama.LeashHolder, llama.LeashHolderID
	instance.entityMu.Unlock()
	if leashed || holder != ([16]byte{}) || holderID != 0 {
		t.Fatalf("商人消失后牵引 = %v/%d/%d, want false/0/0", leashed, holderID, holderID)
	}
	if len(links) != 1 {
		t.Fatalf("解除牵引链接包 = %d, want 1", len(links))
	}
}
