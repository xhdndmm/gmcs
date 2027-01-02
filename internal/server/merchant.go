//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 村民/流浪商人交易：MerchantOffer 数据、MerchantMenu 的三个槽位与
// 消耗/补货。交易状态保存在 mob.TradeOffers，窗口打开时复制到
// merchantState；关闭窗口或交易后写回，实体持久化另行保存。
//
// 槽位布局：0=购买项 A、1=购买项 B（可选）、2=出售结果。
// 点击结果槽才结算；输入槽只允许放入当前报价需要的物品。

const (
	merchantInputSlotA = 0
	merchantInputSlotB = 1
	merchantResultSlot = 2
	merchantSlotCount  = 3

	// merchantRestockTicks 是两轮补货之间的世界时间（与原版一天两次
	// 交易的量级一致；此处采用 1 天 = 24000 tick 的一半）。
	merchantRestockTicks = 12000

	// merchantHeroBaseDiscountPercent / merchantHeroDiscountStepPercent
	// 是村庄英雄效果对购买价格的折扣（文档化近似）：I 级 -30%，每多
	// 一级额外 -20%，最多 100%。
	merchantHeroBaseDiscountPercent = int32(30)
	merchantHeroDiscountStepPercent = int32(20)
)

// merchantLevelXPThresholds 是村民交易经验升到下一级所需的总经验（原版
// 1..5 级：0 经验为 1 级，10/70/150/250 依次升到 2..5 级）。
var merchantLevelXPThresholds = [...]int32{10, 70, 150, 250}

// merchantOffer 是一份村民报价。BuyB 为 nil 表示只需要一种购买物。
type merchantOffer struct {
	Buy             item.Stack
	Sell            item.Stack
	BuyB            *item.Stack
	Uses            int32
	MaxUses         int32
	XP              int32
	SpecialPrice    int32
	Demand          int32
	PriceMultiplier float32
}

// cloneMerchantOffers 返回报价的深拷贝，避免窗口与 mob 共享可变 Uses。
func cloneMerchantOffers(offers []merchantOffer) []merchantOffer {
	result := make([]merchantOffer, len(offers))
	copy(result, offers)
	buyBCount := 0
	for i := range result {
		if result[i].BuyB != nil {
			buyBCount++
		}
	}
	if buyBCount > 0 {
		buyBs := make([]item.Stack, buyBCount)
		j := 0
		for i := range result {
			if result[i].BuyB != nil {
				buyBs[j] = *result[i].BuyB
				result[i].BuyB = &buyBs[j]
				j++
			}
		}
	}
	return result
}

// merchantState 是一个打开中的交易窗口。
type merchantState struct {
	mu         sync.Mutex
	mobID      int32
	kind       mobKind
	profession uint8
	dim        world.Dimension
	x, y, z    float64
	offers     []merchantOffer
	selected   int32
	level      int32
	xp         int32
	heroLevel  int32
	reputation int32
	restockAt  int64
	title      string
}

func (m *merchantState) target() (int32, world.Dimension, float64, float64, float64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.mobID, m.dim, m.x, m.y, m.z
}

// selectedOfferLocked 返回当前选中且未售罄的报价；调用方持有 m.mu。
func (m *merchantState) selectedOfferLocked() *merchantOffer {
	if m.selected < 0 || int(m.selected) >= len(m.offers) {
		return nil
	}
	offer := &m.offers[m.selected]
	if offer.MaxUses <= 0 || offer.Uses >= offer.MaxUses {
		return nil
	}
	return offer
}

// outputLocked 返回当前输入匹配时的出售结果；调用方持有 m.mu。
func (m *merchantState) outputLocked(slots []item.Stack) item.Stack {
	offer := m.selectedOfferLocked()
	if offer == nil {
		return item.Empty()
	}
	buy := merchantAdjustedBuyWithReputation(*offer, m.heroLevel, m.reputation)
	if !merchantInputsMatch(*offer, buy, slots) {
		return item.Empty()
	}
	return offer.Sell
}

// OutputFor 返回给定输入槽对应的结果（供窗口 backing 使用）。
func (m *merchantState) OutputFor(slots []item.Stack) item.Stack {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.outputLocked(slots)
}

// merchantInputsMatch 检查槽位 0/1 是否满足报价购买项（只看物品与数量）。
// buy 是已按 Demand/SpecialPrice/村庄英雄调整后的实际购买项。
func merchantInputsMatch(offer merchantOffer, buy item.Stack, slots []item.Stack) bool {
	if len(slots) < merchantSlotCount || !merchantCostMatches(buy, slots[merchantInputSlotA]) {
		return false
	}
	if offer.BuyB == nil {
		return true
	}
	return merchantCostMatches(*offer.BuyB, slots[merchantInputSlotB])
}

func merchantCostMatches(cost, stack item.Stack) bool {
	return !cost.IsEmpty() && stack.ItemID == cost.ItemID && stack.Count >= cost.Count
}

// merchantLevelForXP 返回交易经验对应的村民等级（1..5）。
func merchantLevelForXP(xp int32) int32 {
	level := int32(1)
	for _, threshold := range merchantLevelXPThresholds {
		if xp < threshold {
			break
		}
		level++
	}
	return level
}

// merchantAdjustedBuy 返回本次交易实际需要的购买项：在报价基础数量上叠加
// 需求、特殊价格与村庄英雄折扣，且不修改存储的报价。
//
// 对齐原版 MerchantOffer.getModifiedCostCount / Villager.updateSpecialPrices：
//  1. 基础数量 <= 1 的报价不做调整（保持 1，不叠加需求/特殊价格/折扣）；
//  2. 需求加成为 floor(基础数量 × PriceMultiplier × Demand)，Demand 为负
//     按 0 处理（原版 updateDemand 保证 >= 0）；
//  3. 叠加 SpecialPrice（负数为折扣）；
//  4. 村庄英雄折扣为 floor(基础数量 × (0.3 + 0.0625 × amplifier))；
//  5. 声望折扣为 floor(reputation × PriceMultiplier)（负声望加价）；
//  6. 最终按物品最大堆叠数夹取且至少为 1。
func merchantAdjustedBuy(offer merchantOffer, heroLevel int32) item.Stack {
	return merchantAdjustedBuyWithReputation(offer, heroLevel, 0)
}

// merchantAdjustedBuyWithReputation 在 merchantAdjustedBuy 的基础上叠加
// 原版村民声望折扣：specialPriceDiff += -floor(reputation × priceMultiplier)。
// 负声望提高价格，正声望降低价格。reputation 来自村民 GossipContainer，
// 流浪商人恒为 0。
func merchantAdjustedBuyWithReputation(offer merchantOffer, heroLevel, reputation int32) item.Stack {
	buy := offer.Buy
	if buy.Count <= 1 {
		return buy
	}
	base := int64(buy.Count)
	cost := base
	priceMult := float64(offer.PriceMultiplier)
	if math.IsNaN(priceMult) || math.IsInf(priceMult, 0) {
		priceMult = 0
	}
	if offer.Demand > 0 && priceMult != 0 {
		delta := math.Floor(float64(base) * priceMult * float64(offer.Demand))
		if !math.IsNaN(delta) && !math.IsInf(delta, 0) {
			if delta > float64(math.MaxInt32) {
				cost = math.MaxInt32
			} else if delta < float64(math.MinInt32) {
				cost = 1
			} else {
				cost += int64(delta)
			}
		}
	}
	cost += int64(offer.SpecialPrice)
	if reputation != 0 && priceMult != 0 {
		delta := math.Floor(float64(reputation) * priceMult)
		if !math.IsNaN(delta) && !math.IsInf(delta, 0) {
			if delta > float64(math.MaxInt32) {
				cost -= math.MaxInt32
			} else if delta < float64(math.MinInt32) {
				cost -= math.MinInt32
			} else {
				cost -= int64(delta)
			}
		}
	}
	if heroLevel > 0 {
		amplifier := float64(heroLevel - 1)
		discount := math.Floor(float64(base) * (0.3 + 0.0625*amplifier))
		if !math.IsNaN(discount) && !math.IsInf(discount, 0) {
			if discount > float64(math.MaxInt32) {
				cost -= math.MaxInt32
			} else if discount < float64(math.MinInt32) {
				cost -= math.MinInt32
			} else {
				cost -= int64(discount)
			}
		}
	}
	if maxStack := int64(buy.MaxStack()); maxStack > 0 && cost > maxStack {
		cost = maxStack
	}
	if cost < 1 {
		cost = 1
	}
	if cost > math.MaxInt32 {
		cost = math.MaxInt32
	}
	buy.Count = int32(cost)
	return buy
}

// updateDemand 复刻原版 MerchantOffer.updateDemand：每次成交后按
// demand + uses - (maxUses - uses) 累积需求，最小 0。需求在接近售罄时
// 上升，补货重置 uses 后随下一次成交回落；旧存档中的负需求按 0 处理。
func (o *merchantOffer) updateDemand() {
	if o.MaxUses <= 0 {
		return
	}
	demand := int64(o.Demand) + int64(o.Uses) - (int64(o.MaxUses) - int64(o.Uses))
	if demand < 0 {
		demand = 0
	}
	if demand > math.MaxInt32 {
		demand = math.MaxInt32
	}
	o.Demand = int32(demand)
}

// merchantHeroLevelForKind 返回商人交易使用的村庄英雄等级。原版村庄英雄
// 折扣通过村民的声望/特殊价格路径生效，流浪商人没有村民 gossip，报价不
// 享受该折扣。
func merchantHeroLevelForKind(player *session, kind mobKind) int32 {
	if player == nil || kind == mobWanderingTrader {
		return 0
	}
	return player.effectLevel(registry.MobEffectHeroOfTheVillage)
}

// merchantTradeXP 返回一次成功交易应奖励的交易经验。原版
// MerchantOffer.shouldRewardExp 以 offer.xp > 0 作为开关，Villager 与
// WanderingTrader 的 rewardTradeXp 都奖励 3 + nextInt(4)；offer.xp 的
// 数值本身不是经验量。
func (s *Server) merchantTradeXP(offer merchantOffer) int32 {
	if offer.XP <= 0 {
		return 0
	}
	return 3 + int32(s.nextInt(4))
}

// merchantSlotBacking 是交易窗口的槽位访问层。结果槽由报价动态计算，
// 不能直接写入。
type merchantSlotBacking struct {
	server    *Server
	player    *session
	container *containerState
}

func (b merchantSlotBacking) SlotCount() int { return merchantSlotCount + 36 }

func (b merchantSlotBacking) Get(index int) item.Stack {
	if index < merchantSlotCount {
		if index == merchantResultSlot {
			var slotsBuf [merchantSlotCount]item.Stack
			b.container.mu.Lock()
			copy(slotsBuf[:], b.container.slots)
			b.container.mu.Unlock()
			return b.container.merchant.OutputFor(slotsBuf[:])
		}
		b.container.mu.Lock()
		defer b.container.mu.Unlock()
		return b.container.slots[index]
	}
	return b.player.inventory.Get(containerPlayerInvSlot(index - merchantSlotCount))
}

func (b merchantSlotBacking) Set(index int, stack item.Stack) {
	if index < merchantSlotCount {
		if index == merchantResultSlot {
			return // 结果槽只由 OutputFor 计算
		}
		b.container.mu.Lock()
		b.container.slots[index] = stack
		b.container.mu.Unlock()
		return
	}
	b.player.inventory.Set(containerPlayerInvSlot(index-merchantSlotCount), stack)
}

func (b merchantSlotBacking) Supported(index int) bool {
	return index != merchantResultSlot
}

// OutputFor 计算给定输入槽对应的结果（点击处理末尾刷新结果槽用）。
func (b merchantSlotBacking) OutputFor(slots []item.Stack) item.Stack {
	return b.container.merchant.OutputFor(slots)
}

// CanPlace 只允许购买项进入 0/1 槽（客户端的预检查；服务端结算时再次校验）。
func (b merchantSlotBacking) CanPlace(slot int, stack item.Stack) bool {
	if stack.IsEmpty() {
		return true
	}
	if slot != merchantInputSlotA && slot != merchantInputSlotB {
		return false
	}
	b.container.merchant.mu.Lock()
	defer b.container.merchant.mu.Unlock()
	offer := b.container.merchant.selectedOfferLocked()
	if offer == nil {
		return false
	}
	if slot == merchantInputSlotA {
		return stack.ItemID == offer.Buy.ItemID
	}
	return offer.BuyB != nil && stack.ItemID == offer.BuyB.ItemID
}

func appendMerchantOfferWithReputation(dst []byte, offer merchantOffer, heroLevel, reputation int32) []byte {
	dst = appendMerchantItemCost(dst, merchantPacketCost(merchantAdjustedBuyWithReputation(offer, heroLevel, reputation)))
	dst = offer.Sell.AppendSlot(dst)
	if offer.BuyB == nil {
		dst = protocol.AppendBool(dst, false)
	} else {
		dst = protocol.AppendBool(dst, true)
		dst = appendMerchantItemCost(dst, merchantPacketCost(*offer.BuyB))
	}
	dst = protocol.AppendBool(dst, offer.Uses >= offer.MaxUses)
	dst = protocol.AppendInt32(dst, offer.Uses)
	dst = protocol.AppendInt32(dst, offer.MaxUses)
	dst = protocol.AppendInt32(dst, offer.XP)
	dst = protocol.AppendInt32(dst, offer.SpecialPrice)
	dst = protocol.AppendFloat32(dst, offer.PriceMultiplier)
	dst = protocol.AppendInt32(dst, offer.Demand)
	return dst
}

// merchantPacketCost 保证报价包里的 ItemCost 数量至少为 1：正常路径由
// merchantAdjustedBuy 夹取，这里保留编码兜底，避免旧存档或外部写入的
// 零数量购买项让客户端拒绝整份报价包。
func merchantPacketCost(cost item.Stack) item.Stack {
	if cost.Count < 1 {
		cost.Count = 1
	}
	return cost
}

// appendMerchantItemCost 编码 ItemCost：物品 Holder（注册表 ID + 1）、数量、
// DataComponentExactPredicate 的期望组件列表（空 = 数量 0）。
// 1.21.11 ItemCost.STREAM_CODEC 由 Item.STREAM_CODEC（holderRegistry）+ VarInt
// 数量 + 组件列表（只有 expected components，没有 removed 列表）组成。
func appendMerchantItemCost(dst []byte, stack item.Stack) []byte {
	dst = protocol.AppendVarInt(dst, stack.ItemID+1)
	dst = protocol.AppendVarInt(dst, stack.Count)
	return protocol.AppendVarInt(dst, 0) // expected components 数量
}

// r1507EncodeMerchantOffers serializes merchant offers into a slice of byte
// slices backed by one contiguous buffer, avoiding per-offer heap allocations.
func r1507EncodeMerchantOffers(offers []merchantOffer, heroLevel, reputation int32) [][]byte {
	n := len(offers)
	if n == 0 {
		return nil
	}
	var ranges [16][2]int
	var rangeSlice [][2]int
	if n <= len(ranges) {
		rangeSlice = ranges[:n]
	} else {
		rangeSlice = make([][2]int, n)
	}
	buf := make([]byte, 0, n*40)
	for i := range offers {
		start := len(buf)
		buf = appendMerchantOfferWithReputation(buf, offers[i], heroLevel, reputation)
		rangeSlice[i] = [2]int{start, len(buf)}
	}
	encoded := make([][]byte, n)
	for i, r := range rangeSlice {
		encoded[i] = buf[r[0]:r[1]]
	}
	return encoded
}

// r2108EncodeMerchantOffersPacket encodes merchant offers using the shared slot scratch pool.
func r2108EncodeMerchantOffersPacket(windowID int32, offers []merchantOffer, heroLevel, reputation, level, xp int32, canRestock bool) []byte {
	n := len(offers)
	if n == 0 {
		return protocol.EncodeMerchantOffers(windowID, nil, level, xp, false, canRestock)
	}
	sc := r2010AcquireSlotEncodeScratch(n)
	for i := range offers {
		start := len(sc.buf)
		sc.buf = appendMerchantOfferWithReputation(sc.buf, offers[i], heroLevel, reputation)
		sc.ranges[i] = [2]int{start, len(sc.buf)}
	}
	for i, r := range sc.ranges {
		sc.slots[i] = sc.buf[r[0]:r[1]]
	}
	pkt := protocol.EncodeMerchantOffers(windowID, sc.slots, level, xp, false, canRestock)
	r2010ReleaseSlotEncodeScratch(sc)
	return pkt
}

// sendMerchantOffers 把窗口报价按 merchantHeroLevelForKind 计算的实际
// 村庄英雄等级调整后发给客户端（流浪商人恒为 0）。交易结算使用同一套
// merchantAdjustedBuy，因此客户端显示的数量与实际扣除一致；同时把当前
// 等级写回窗口状态，供变化检测使用。
func (s *Server) sendMerchantOffers(player *session, state *merchantState) {
	state.mu.Lock()
	kind := state.kind
	state.mu.Unlock()
	heroLevel := merchantHeroLevelForKind(player, kind)
	// 流浪商人的 Merchant.canRestock 保持默认 false（反编译 dvk.gV）：
	// 报价售罄后不会补货；村民仍可补货。
	canRestock := kind == mobVillager
	state.mu.Lock()
	state.heroLevel = heroLevel
	pkt := r2108EncodeMerchantOffersPacket(player.windowID, state.offers, heroLevel, state.reputation, state.level, state.xp, canRestock)
	state.mu.Unlock()
	player.tryWrite(pkt)
}

// merchantSyncPrices 在玩家村庄英雄等级与窗口记录不一致时重发报价包，
// 让客户端显示的购买数量跟随当前等级（结算始终按当前等级计算）。
func (s *Server) merchantSyncPrices(player *session, state *merchantState) {
	state.mu.Lock()
	kind, mobID := state.kind, state.mobID
	state.mu.Unlock()
	heroLevel := merchantHeroLevelForKind(player, kind)
	reputation := int32(0)
	if kind == mobVillager {
		key := playerGossipKey(player)
		s.entityMu.Lock()
		if m := s.mobs[mobID]; m != nil && m.Kind == mobVillager {
			reputation = int32(m.Gossips.reputation(key))
		}
		s.entityMu.Unlock()
	}
	state.mu.Lock()
	changed := state.heroLevel != heroLevel || state.reputation != reputation
	state.heroLevel = heroLevel
	state.reputation = reputation
	state.mu.Unlock()
	if !changed {
		return
	}
	s.sendMerchantOffers(player, state)
}

// playMerchantTradeSound 广播原版 MerchantMenu 成交后播放的
// entity.villager.trade（neutral，音量/音高 1）。gmcs 使用坐标音效而不是
// 实体音效，避免客户端把声音绑定到即将关闭窗口的商人实体。
func (s *Server) playMerchantTradeSound(dim world.Dimension, x, y, z float64) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.villager.trade")
	if !ok {
		return
	}
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryNeutral,
		x, y, z, 1, 1, 0), dim, x, z, nil)
}

// restockMerchantIfDue 在补货到期时重置全部报价使用次数（调用方持有 entityMu）。
// 流浪商人不补货：反编译 1.21.11 WanderingTrader 未覆盖 Merchant.canRestock，
// 接口默认返回 false，因此售罄报价在商人存活期间保持售罄。
func (s *Server) restockMerchantIfDue(m *mob) {
	if m == nil || m.Kind == mobWanderingTrader || m.TradeRestockAt <= 0 ||
		s.worldAge.Load() < m.TradeRestockAt {
		return
	}
	for i := range m.TradeOffers {
		m.TradeOffers[i].Uses = 0
	}
	m.TradeRestockAt = 0
}

// villagerTrade 是一条村民报价模板。buy/sell 为物品名，缺省的
// maxUses/xp/priceMultiplier 使用常见默认（12/2/0.05）；buyB 非空时
// 表示需要第二种购买物（原版 MerchantOffer 的双输入报价）。
type villagerTrade struct {
	buy, sell           string
	buyCount, sellCount int32
	buyB                string
	buyBCount           int32
	maxUses             int32
	xp                  int32
	priceMultiplier     float32
	// dynamic 标记需要运行时数据组件的报价（附魔书/探索地图/药水/药箭）。
	dynamic string
}

func (t villagerTrade) normalized() villagerTrade {
	if t.maxUses <= 0 {
		t.maxUses = 12
	}
	if t.xp <= 0 {
		t.xp = 2
	}
	if t.priceMultiplier == 0 {
		t.priceMultiplier = 0.05
	}
	return t
}

// unemployedVillagerTrades 是无业村民的兜底报价（也是旧存档与未知职业的
// 默认表）。傻瓜村民（villagerProfessionNitwit）沿用该表：原版傻瓜没有
// 交易，但 gmcs 的交易窗口需要至少一份报价才能打开（已知差异）。
var unemployedVillagerTrades = []villagerTrade{
	{buy: "minecraft:stick", buyCount: 24, sell: "minecraft:emerald", sellCount: 1},
	{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:bread", sellCount: 3},
	{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:book", sellCount: 1},
}

// villagerProfessionTrades 是每个工作站职业 1 级的基础报价池。每个职业在
// 1 级解锁其中的全部基础报价；2–5 级再按 villagerProfessionLevelTrades
// 逐级追加报价。物品名必须存在于 item.FromName 的注册表，否则该条报价
// 会被丢弃。
var villagerProfessionTrades = map[uint8][]villagerTrade{
	villagerProfessionFarmer: {
		{buy: "minecraft:wheat", buyCount: 20, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:potato", buyCount: 26, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:bread", sellCount: 6},
	},
	villagerProfessionFisherman: {
		{buy: "minecraft:cod", buyCount: 6, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:salmon", buyCount: 6, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_cod", sellCount: 6},
	},
	villagerProfessionShepherd: {
		{buy: "minecraft:white_wool", buyCount: 18, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:shears", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:painting", sellCount: 1},
	},
	villagerProfessionFletcher: {
		{buy: "minecraft:string", buyCount: 32, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:flint", buyCount: 26, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:arrow", sellCount: 16},
	},
	villagerProfessionLibrarian: {
		{buy: "minecraft:paper", buyCount: 24, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:book", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:bookshelf", sellCount: 1},
	},
	villagerProfessionCartographer: {
		{buy: "minecraft:paper", buyCount: 24, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:compass", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:map", sellCount: 1},
	},
	villagerProfessionCleric: {
		{buy: "minecraft:redstone", buyCount: 4, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:gold_ingot", buyCount: 3, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:lapis_lazuli", sellCount: 1},
	},
	villagerProfessionArmorer: {
		{buy: "minecraft:coal", buyCount: 15, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:iron_ingot", buyCount: 4, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:iron_chestplate", sellCount: 1},
	},
	villagerProfessionWeaponsmith: {
		{buy: "minecraft:flint", buyCount: 26, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:iron_ingot", buyCount: 4, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:iron_axe", sellCount: 1},
	},
	villagerProfessionToolsmith: {
		{buy: "minecraft:iron_ingot", buyCount: 4, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:coal", buyCount: 15, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:iron_pickaxe", sellCount: 1},
	},
	villagerProfessionButcher: {
		{buy: "minecraft:chicken", buyCount: 14, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:beef", buyCount: 10, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:cooked_porkchop", sellCount: 5},
	},
	villagerProfessionLeatherworker: {
		{buy: "minecraft:leather", buyCount: 6, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:flint", buyCount: 26, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:leather_boots", sellCount: 1},
	},
	villagerProfessionStoneMason: {
		{buy: "minecraft:clay_ball", buyCount: 10, sell: "minecraft:emerald", sellCount: 1},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:stone_bricks", sellCount: 4},
		{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:quartz", sellCount: 1},
	},
}

// wanderingTraderTrade 是一条固定的流浪商人报价模板。
//
// 数据来自反编译 1.21.11 ddb VillagerTrades.b（WanderingTrader.updateTrades
// 读取的三组 ItemListing）：前两组各随机取 2 条，第三组随机取 5 条，共 9 条。
// gmcs 只收录固定物品/固定数量的条目；原版三条动态条目（水瓶换绿宝石、
// 附魔铁镐、药水）需要生成数据组件，暂未纳入，因此每组可用条目数略少于
// 原版（5/13/73，原版为 6/15/73）。
type wanderingTraderTrade struct {
	buy, sell                        string
	buyCount, sellCount, maxUses, xp int32
	priceMultiplier                  float32
}

// traderBuyTrade 是 EmeraldForItems：玩家用 count 个 item 换 emeralds 个绿宝石。
func traderBuyTrade(item string, count, emeralds, maxUses, xp int32) wanderingTraderTrade {
	return wanderingTraderTrade{
		buy: item, buyCount: count, sell: "emerald", sellCount: emeralds,
		maxUses: maxUses, xp: xp, priceMultiplier: 0.05,
	}
}

// traderSellTrade 是 ItemsForEmeralds：玩家用 emeraldCost 个绿宝石换 count 个 item。
func traderSellTrade(item string, emeraldCost, count, maxUses, xp int32) wanderingTraderTrade {
	return wanderingTraderTrade{
		buy: "emerald", buyCount: emeraldCost, sell: item, sellCount: count,
		maxUses: maxUses, xp: xp, priceMultiplier: 0.05,
	}
}

var wanderingTraderCommonBuyTrades = []wanderingTraderTrade{
	traderBuyTrade("water_bucket", 1, 2, 2, 1),
	traderBuyTrade("milk_bucket", 1, 2, 2, 1),
	traderBuyTrade("fermented_spider_eye", 1, 2, 2, 1),
	traderBuyTrade("baked_potato", 4, 1, 2, 1),
	traderBuyTrade("hay_block", 1, 1, 2, 1),
}

var wanderingTraderCommonSellTrades = []wanderingTraderTrade{
	traderSellTrade("packed_ice", 1, 1, 6, 1),
	traderSellTrade("blue_ice", 6, 1, 6, 1),
	traderSellTrade("gunpowder", 1, 4, 2, 1),
	traderSellTrade("podzol", 3, 3, 6, 1),
	traderSellTrade("acacia_log", 1, 8, 4, 1),
	traderSellTrade("birch_log", 1, 8, 4, 1),
	traderSellTrade("dark_oak_log", 1, 8, 4, 1),
	traderSellTrade("jungle_log", 1, 8, 4, 1),
	traderSellTrade("oak_log", 1, 8, 4, 1),
	traderSellTrade("spruce_log", 1, 8, 4, 1),
	traderSellTrade("cherry_log", 1, 8, 4, 1),
	traderSellTrade("mangrove_log", 1, 8, 4, 1),
	traderSellTrade("pale_oak_log", 1, 8, 4, 1),
}

var wanderingTraderRareTrades = []wanderingTraderTrade{
	traderSellTrade("tropical_fish_bucket", 3, 1, 4, 1),
	traderSellTrade("pufferfish_bucket", 3, 1, 4, 1),
	traderSellTrade("sea_pickle", 2, 1, 5, 1),
	traderSellTrade("slime_ball", 4, 1, 5, 1),
	traderSellTrade("glowstone", 2, 1, 5, 1),
	traderSellTrade("nautilus_shell", 5, 1, 5, 1),
	traderSellTrade("fern", 1, 1, 12, 1),
	traderSellTrade("sugar_cane", 1, 1, 8, 1),
	traderSellTrade("pumpkin", 1, 1, 4, 1),
	traderSellTrade("kelp", 3, 1, 12, 1),
	traderSellTrade("cactus", 3, 1, 8, 1),
	traderSellTrade("dandelion", 1, 1, 12, 1),
	traderSellTrade("poppy", 1, 1, 12, 1),
	traderSellTrade("blue_orchid", 1, 1, 8, 1),
	traderSellTrade("allium", 1, 1, 12, 1),
	traderSellTrade("azure_bluet", 1, 1, 12, 1),
	traderSellTrade("red_tulip", 1, 1, 12, 1),
	traderSellTrade("orange_tulip", 1, 1, 12, 1),
	traderSellTrade("white_tulip", 1, 1, 12, 1),
	traderSellTrade("pink_tulip", 1, 1, 12, 1),
	traderSellTrade("oxeye_daisy", 1, 1, 12, 1),
	traderSellTrade("cornflower", 1, 1, 12, 1),
	traderSellTrade("lily_of_the_valley", 1, 1, 7, 1),
	traderSellTrade("open_eyeblossom", 1, 1, 7, 1),
	traderSellTrade("wheat_seeds", 1, 1, 12, 1),
	traderSellTrade("beetroot_seeds", 1, 1, 12, 1),
	traderSellTrade("pumpkin_seeds", 1, 1, 12, 1),
	traderSellTrade("melon_seeds", 1, 1, 12, 1),
	traderSellTrade("acacia_sapling", 5, 1, 8, 1),
	traderSellTrade("birch_sapling", 5, 1, 8, 1),
	traderSellTrade("dark_oak_sapling", 5, 1, 8, 1),
	traderSellTrade("jungle_sapling", 5, 1, 8, 1),
	traderSellTrade("oak_sapling", 5, 1, 8, 1),
	traderSellTrade("spruce_sapling", 5, 1, 8, 1),
	traderSellTrade("cherry_sapling", 5, 1, 8, 1),
	traderSellTrade("pale_oak_sapling", 5, 1, 8, 1),
	traderSellTrade("mangrove_propagule", 5, 1, 8, 1),
	traderSellTrade("red_dye", 1, 3, 12, 1),
	traderSellTrade("white_dye", 1, 3, 12, 1),
	traderSellTrade("blue_dye", 1, 3, 12, 1),
	traderSellTrade("pink_dye", 1, 3, 12, 1),
	traderSellTrade("black_dye", 1, 3, 12, 1),
	traderSellTrade("green_dye", 1, 3, 12, 1),
	traderSellTrade("light_gray_dye", 1, 3, 12, 1),
	traderSellTrade("magenta_dye", 1, 3, 12, 1),
	traderSellTrade("yellow_dye", 1, 3, 12, 1),
	traderSellTrade("gray_dye", 1, 3, 12, 1),
	traderSellTrade("purple_dye", 1, 3, 12, 1),
	traderSellTrade("light_blue_dye", 1, 3, 12, 1),
	traderSellTrade("lime_dye", 1, 3, 12, 1),
	traderSellTrade("orange_dye", 1, 3, 12, 1),
	traderSellTrade("brown_dye", 1, 3, 12, 1),
	traderSellTrade("cyan_dye", 1, 3, 12, 1),
	traderSellTrade("brain_coral_block", 3, 1, 8, 1),
	traderSellTrade("bubble_coral_block", 3, 1, 8, 1),
	traderSellTrade("fire_coral_block", 3, 1, 8, 1),
	traderSellTrade("horn_coral_block", 3, 1, 8, 1),
	traderSellTrade("tube_coral_block", 3, 1, 8, 1),
	traderSellTrade("vine", 1, 3, 4, 1),
	traderSellTrade("pale_hanging_moss", 1, 3, 4, 1),
	traderSellTrade("brown_mushroom", 1, 3, 4, 1),
	traderSellTrade("red_mushroom", 1, 3, 4, 1),
	traderSellTrade("lily_pad", 1, 5, 2, 1),
	traderSellTrade("small_dripleaf", 1, 2, 5, 1),
	traderSellTrade("sand", 1, 8, 8, 1),
	traderSellTrade("red_sand", 1, 4, 6, 1),
	traderSellTrade("pointed_dripstone", 1, 2, 5, 1),
	traderSellTrade("rooted_dirt", 1, 2, 5, 1),
	traderSellTrade("moss_block", 1, 2, 5, 1),
	traderSellTrade("pale_moss_block", 1, 2, 5, 1),
	traderSellTrade("wildflowers", 1, 1, 12, 1),
	traderSellTrade("tall_dry_grass", 1, 1, 12, 1),
	traderSellTrade("firefly_bush", 3, 1, 12, 1),
}

// wanderingTraderPools 对应反编译 VillagerTrades.b 的三组报价与每组随机
// 选择条数（2、2、5）。
var wanderingTraderPools = []struct {
	trades []wanderingTraderTrade
	pick   int
}{
	{wanderingTraderCommonBuyTrades, 2},
	{wanderingTraderCommonSellTrades, 2},
	{wanderingTraderRareTrades, 5},
}

// selectWanderingTraderTrades 从 pool 中无重复地随机取 count 条；random 为
// nil 时按顺序取前 count 条，供存档恢复路径生成确定性报价。
func selectWanderingTraderTrades(pool []wanderingTraderTrade, count int, random func(int) int) []wanderingTraderTrade {
	if count <= 0 || len(pool) == 0 {
		return nil
	}
	if count > len(pool) {
		count = len(pool)
	}
	if random == nil {
		return pool[:count]
	}
	var candBuf [80]wanderingTraderTrade
	var candidates []wanderingTraderTrade
	if len(pool) <= len(candBuf) {
		candidates = candBuf[:len(pool)]
		copy(candidates, pool)
	} else {
		candidates = append([]wanderingTraderTrade(nil), pool...)
	}
	picked := make([]wanderingTraderTrade, 0, count)
	for len(picked) < count && len(candidates) > 0 {
		index := random(len(candidates))
		if index < 0 || index >= len(candidates) {
			index = 0
		}
		picked = append(picked, candidates[index])
		candidates = append(candidates[:index], candidates[index+1:]...)
	}
	return picked
}

var cachedMerchantItemIDs sync.Map

func cachedItemIDByName(name string) (int32, bool) {
	if v, ok := cachedMerchantItemIDs.Load(name); ok {
		id := v.(int32)
		return id, id >= 0
	}
	id, err := registry.ItemID(name)
	if err != nil {
		cachedMerchantItemIDs.Store(name, int32(-1))
		return 0, false
	}
	cachedMerchantItemIDs.Store(name, id)
	return id, true
}

func cachedWanderingTraderItemID(shortName string) (int32, bool) {
	if v, ok := cachedMerchantItemIDs.Load(shortName); ok {
		id := v.(int32)
		return id, id >= 0
	}
	id, err := registry.ItemID("minecraft:" + shortName)
	if err != nil {
		cachedMerchantItemIDs.Store(shortName, int32(-1))
		return 0, false
	}
	cachedMerchantItemIDs.Store(shortName, id)
	return id, true
}

// wanderingTraderOffer 把一条模板转成报价；模板物品不在 gmcs 注册表时返回
// false（调用方会跳过该条，避免窗口里出现空槽）。
func wanderingTraderOffer(trade wanderingTraderTrade) (merchantOffer, bool) {
	buyID, ok := cachedWanderingTraderItemID(trade.buy)
	if !ok {
		return merchantOffer{}, false
	}
	sellID, ok := cachedWanderingTraderItemID(trade.sell)
	if !ok {
		return merchantOffer{}, false
	}
	return merchantOffer{
		Buy:     item.Stack{ItemID: buyID, Count: trade.buyCount},
		Sell:    item.Stack{ItemID: sellID, Count: trade.sellCount},
		MaxUses: trade.maxUses, XP: trade.xp,
		PriceMultiplier: trade.priceMultiplier,
	}, true
}

// generateWanderingTraderOffers 按原版 WanderingTrader.updateTrades 的三组
// 报价生成 9 条报价。传入 nil 时确定性选择（存档载入兜底），否则使用
// 服务器随机源。
func generateWanderingTraderOffers(s *Server) []merchantOffer {
	var random func(int) int
	if s != nil {
		random = s.nextInt
	}
	offers := make([]merchantOffer, 0, 9)
	for _, pool := range wanderingTraderPools {
		for _, trade := range selectWanderingTraderTrades(pool.trades, pool.pick, random) {
			if offer, ok := wanderingTraderOffer(trade); ok {
				offers = append(offers, offer)
			}
		}
	}
	return offers
}

// generateMerchantOffers 为村民/流浪商人创建基础报价。村民按职业生成
// 1 级基础报价（确定性顺序，兼容旧存档与固定回归）；流浪商人使用原版
// 三组报价（不受职业影响），确定性选择用于存档恢复。
func generateMerchantOffers(kind mobKind, profession uint8) []merchantOffer {
	return generateMerchantOffersForLevel(kind, profession, 1, nil)
}

// generateMerchantOffersForLevel 按等级生成报价；random 为 nil 时确定性。
func generateMerchantOffersForLevel(kind mobKind, profession uint8, level int32, random func(int) int) []merchantOffer {
	return generateMerchantOffersForLevelWithServer(kind, profession, level, random, nil)
}

func generateMerchantOffersForLevelWithServer(kind mobKind, profession uint8, level int32, random func(int) int, server *Server) []merchantOffer {
	if kind == mobWanderingTrader {
		return generateWanderingTraderOffers(server)
	}
	return generateVillagerOffersWithServer(profession, level, random, server)
}

// ---------------------------------------------------------------------------
// 村民职业与工作站（原版 POI 认领的服务端近似）
// ---------------------------------------------------------------------------

// jobSiteProfessions 是工作站方块名 → 职业的对应表（原版 POI 类型与
// VillagerProfession 的对应关系）。
var jobSiteProfessions = map[string]uint8{
	"minecraft:composter":         villagerProfessionFarmer,
	"minecraft:barrel":            villagerProfessionFisherman,
	"minecraft:loom":              villagerProfessionShepherd,
	"minecraft:fletching_table":   villagerProfessionFletcher,
	"minecraft:lectern":           villagerProfessionLibrarian,
	"minecraft:cartography_table": villagerProfessionCartographer,
	"minecraft:brewing_stand":     villagerProfessionCleric,
	"minecraft:blast_furnace":     villagerProfessionArmorer,
	"minecraft:smithing_table":    villagerProfessionToolsmith,
	"minecraft:grindstone":        villagerProfessionWeaponsmith,
	"minecraft:smoker":            villagerProfessionButcher,
	"minecraft:cauldron":          villagerProfessionLeatherworker,
	"minecraft:stonecutter":       villagerProfessionStoneMason,
}

// villagerJobSiteClaimRange 是认领工作站的搜索半径（格）。
const villagerJobSiteClaimRange = 8.0

// jobSiteProfession 返回工作站方块名对应的职业；非工作站方块返回 false。
func jobSiteProfession(blockName string) (uint8, bool) {
	profession, ok := jobSiteProfessions[blockName]
	return profession, ok
}

// 原版通过 POI 管理器维护工作站索引：失业村民（以及失去工作站的村民）
// 在 48 格内认领未占用的同类型 POI，并在每个游戏日重试。gmcs 没有 POI
// 索引，改为在放置工作站方块时立即让附近的村民认领：
//   - 只搜索放置位置 8 格内、同维度、成年、存活、没有工作站的村民；
//     无业村民可转职为工作站职业，已有职业的村民只认领同职业工作站
//     （近似原版失去 POI 后重新认领同职业工作站的行为）；
//   - 选最近的一只（距离相同时取实体 ID 较小者，保证确定性）；
//   - 不做 AI 驱动的周期扫描，只在方块放置时触发；
//   - 不修改已有报价：转职前已生成的报价保持不变，未生成的报价在下次
//     打开交易窗口时按新职业生成。
//
// 本函数不广播任何数据包，也不要求调用方持有 entityMu。
func (s *Server) claimVillagerJobSite(dim world.Dimension, x, y, z int, blockName string) {
	profession, ok := jobSiteProfession(blockName)
	if !ok {
		return
	}
	target := [3]int{x, y, z}
	centerX, centerY, centerZ := float64(x)+0.5, float64(y), float64(z)+0.5
	limit := villagerJobSiteClaimRange * villagerJobSiteClaimRange
	var best *mob
	bestDistance := math.Inf(1)
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m.Kind != mobVillager || m.Dead || m.Baby || m.Dim != dim || m.HasJobSite {
			continue
		}
		if m.Profession != villagerProfessionUnemployed && m.Profession != profession {
			continue
		}
		dx, dy, dz := m.X-centerX, m.Y-centerY, m.Z-centerZ
		distance := dx*dx + dy*dy + dz*dz
		if distance > limit {
			continue
		}
		if best == nil || distance < bestDistance || (distance == bestDistance && m.ID < best.ID) {
			best, bestDistance = m, distance
		}
	}
	var claimedID int32
	var claimedX, claimedZ float64
	if best != nil {
		best.Profession = profession
		best.JobSite = target
		best.HasJobSite = true
		claimedID = best.ID
		claimedX, claimedZ = best.X, best.Z
	}
	s.entityMu.Unlock()
	if claimedID != 0 {
		s.broadcastToNearby(dim, protocol.EncodeEntityEvent(claimedID, protocol.EntityEventVillagerHappy), claimedX, claimedZ, s.playerSnapshot())
	}
}

// reacquireVillagerJobSite 让失去工作站或无业的成年村民在周边已加载方块内重寻
// 未被占用的工作站 POI，认领后广播职业变更开心粒子事件（Entity Event 14）。
func (s *Server) reacquireVillagerJobSite(m *mob, w *world.World) bool {
	if m == nil || w == nil || m.Kind != mobVillager || m.Dead || m.Baby || m.HasJobSite || m.Profession == villagerProfessionNitwit {
		return false
	}
	cx, cy, cz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	r := int(villagerJobSiteClaimRange)
	s.entityMu.Lock()
	var occupied map[[3]int]struct{}
	for _, other := range s.mobs {
		if other != nil && !other.Dead && other.Kind == mobVillager && other.Dim == m.Dim && other.HasJobSite {
			if occupied == nil {
				occupied = make(map[[3]int]struct{})
			}
			occupied[other.JobSite] = struct{}{}
		}
	}
	prof := m.Profession
	dim := m.Dim
	s.entityMu.Unlock()

	var bestPos [3]int
	var bestProf uint8
	bestDistSq := math.Inf(1)
	found := false
	for dy := -2; dy <= 2; dy++ {
		y := cy + dy
		if _, ok := world.SectionIndex(y); !ok {
			continue
		}
		for dz := -r; dz <= r; dz++ {
			for dx := -r; dx <= r; dx++ {
				distSq := float64(dx*dx + dy*dy + dz*dz)
				if distSq >= bestDistSq {
					continue
				}
				x, z := cx+dx, cz+dz
				pos := [3]int{x, y, z}
				if occupied != nil {
					if _, taken := occupied[pos]; taken {
						continue
					}
				}
				state := w.BlockAtNoLoad(x, y, z)
				name, ok := s.blockNameOf(state)
				if !ok {
					continue
				}
				siteProf, ok := jobSiteProfession(name)
				if !ok {
					continue
				}
				if prof != villagerProfessionUnemployed && prof != siteProf {
					continue
				}
				bestDistSq = distSq
				bestPos = pos
				bestProf = siteProf
				found = true
			}
		}
	}
	if !found {
		return false
	}
	s.entityMu.Lock()
	if m.Dead || m.HasJobSite {
		s.entityMu.Unlock()
		return false
	}
	m.Profession = bestProf
	m.JobSite = bestPos
	m.HasJobSite = true
	id, vx, vz := m.ID, m.X, m.Z
	s.entityMu.Unlock()
	s.broadcastToNearby(dim, protocol.EncodeEntityEvent(id, protocol.EntityEventVillagerHappy), vx, vz, s.playerSnapshot())
	return true
}

// releaseVillagerJobSite 清除认领该坐标的村民的工作站，保留职业（近似
// 原版：村民失去 POI 后不会立刻转职）。由方块移除路径调用，覆盖玩家
// 破坏、爆炸与活塞等经 removeBlockAndBroadcast 移除方块的情况。
func (s *Server) releaseVillagerJobSite(dim world.Dimension, x, y, z int) {
	target := [3]int{x, y, z}
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, m := range s.mobs {
		if m.Kind == mobVillager && m.HasJobSite && m.Dim == dim && m.JobSite == target {
			m.JobSite = [3]int{}
			m.HasJobSite = false
		}
	}
}

// tryOpenMerchant 在实体交互时打开交易窗口，返回 true 表示已处理。
func (s *Server) tryOpenMerchant(player *session, targetID int32) bool {
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[targetID]
	if m == nil || m.Dead || m.Dim != player.dimensionID() ||
		(m.Kind != mobVillager && m.Kind != mobWanderingTrader) ||
		math.Hypot(px-m.X, pz-m.Z) > 6 || math.Abs(py-m.Y) > 4 {
		s.entityMu.Unlock()
		return false
	}
	if len(m.TradeOffers) == 0 {
		if m.Kind == mobWanderingTrader {
			m.TradeOffers = generateWanderingTraderOffers(s)
		} else {
			m.TradeOffers = generateMerchantOffersForLevelWithServer(m.Kind, m.Profession, m.TradeLevel, s.nextInt, s)
		}
	}
	s.restockMerchantIfDue(m)
	offers := cloneMerchantOffers(m.TradeOffers)
	level, xp := m.TradeLevel, m.TradeXP
	if level < 1 {
		level = 1
	}
	profession := m.Profession
	restockAt := m.TradeRestockAt
	title := "Villager"
	if m.Kind == mobWanderingTrader {
		title = "Wandering Trader"
	}
	mobX, mobY, mobZ := m.X, m.Y, m.Z
	mobKind := m.Kind
	reputation := int32(0)
	if mobKind == mobVillager {
		reputation = int32(m.Gossips.reputation(playerGossipKey(player)))
	}
	s.entityMu.Unlock()

	if len(offers) == 0 {
		return false
	}
	menuType, ok := registry.StaticEntryID("minecraft:menu", "minecraft:merchant")
	if !ok {
		return false
	}
	// 关闭玩家当前打开的其他窗口（同一时间只能有一个窗口）。
	if player.connContainer() != nil {
		s.closeContainer(player, false)
	}
	if player.getOpenCraft() != nil {
		s.closeCrafting(player, false)
	}
	if player.getStonecutter() != nil {
		s.closeStonecutter(player, false)
	}
	if player.getSmithing() != nil {
		s.closeSmithing(player, false)
	}
	if player.getAnvil() != nil {
		s.closeAnvil(player, false)
	}
	if player.getGrindstone() != nil {
		s.closeGrindstone(player, false)
	}
	if player.getEnchanting() != nil {
		s.closeEnchanting(player, false)
	}
	if player.getLoom() != nil {
		s.closeLoom(player, false)
	}
	if player.getCartography() != nil {
		s.closeCartography(player, false)
	}
	if player.getLectern() != nil {
		s.closeLectern(player, false)
	}

	state := &merchantState{
		mobID: targetID, kind: mobKind, profession: profession, dim: player.dimensionID(), x: mobX, y: mobY, z: mobZ,
		offers: offers, level: level, xp: xp,
		heroLevel: merchantHeroLevelForKind(player, mobKind), reputation: reputation,
		restockAt: restockAt, title: title,
	}
	def := &containerDef{MenuType: menuType, Slots: merchantSlotCount, Title: title}
	container := &containerState{
		dim: player.dimensionID(), def: def, slots: make([]item.Stack, merchantSlotCount),
		merchant: state, viewers: make(map[*session]struct{}),
	}
	container.viewers[player] = struct{}{}
	container.slots[merchantResultSlot] = state.OutputFor(container.slots)
	player.setConnContainer(container)
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, def.Title)); err != nil {
		player.setConnContainer(nil)
		return true
	}
	s.sendMerchantOffers(player, state)
	s.sendContainerContent(player, container)
	return true
}

// handleSelectTrade 处理客户端选择报价（Select Trade 包）。
func (s *Server) handleSelectTrade(player *session, index int32) {
	container := player.connContainer()
	if container == nil || container.merchant == nil {
		return
	}
	state := container.merchant
	s.merchantSyncPrices(player, state)
	state.mu.Lock()
	if index < 0 || int(index) >= len(state.offers) {
		state.mu.Unlock()
		return
	}
	state.selected = index
	state.mu.Unlock()

	container.mu.Lock()
	output := state.OutputFor(container.slots)
	container.slots[merchantResultSlot] = output
	container.mu.Unlock()
	var slotBuf [64]byte
	player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState,
		merchantResultSlot, output.AppendSlot(slotBuf[:0])))
}

// merchantResultClick 结算从结果槽取出物品。输入不足、售罄或光标不兼容时
// 返回原光标。
func (s *Server) merchantResultClick(player *session, backing merchantSlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	if click.Slot != merchantResultSlot || (click.Mode != protocol.ClickModePickup && click.Mode != protocol.ClickModeQuickMove) {
		return cursor
	}
	state := backing.container.merchant
	heroLevel := merchantHeroLevelForKind(player, state.kind)
	state.mu.Lock()
	state.heroLevel = heroLevel
	offer := state.selectedOfferLocked()
	if offer == nil {
		state.mu.Unlock()
		return cursor
	}
	buy := merchantAdjustedBuyWithReputation(*offer, heroLevel, state.reputation)
	if !merchantInputsMatch(*offer, buy, working) {
		state.mu.Unlock()
		return cursor
	}
	liveTradeXP := int32(-1)
	if state.kind != mobWanderingTrader && state.mobID != 0 {
		s.entityMu.Lock()
		if m := s.mobs[state.mobID]; m != nil {
			liveTradeXP = m.TradeXP
			if int(state.selected) < len(m.TradeOffers) {
				live := &m.TradeOffers[state.selected]
				if live.MaxUses <= 0 || live.Uses >= live.MaxUses {
					s.entityMu.Unlock()
					state.mu.Unlock()
					return cursor
				}
				live.Uses++
			}
		}
		s.entityMu.Unlock()
	}
	result := offer.Sell
	if click.Mode == protocol.ClickModePickup {
		if !cursor.IsEmpty() && (!cursor.SameKind(result) || int64(cursor.Count)+int64(result.Count) > int64(cursor.MaxStack())) {
			state.mu.Unlock()
			return cursor
		}
	}
	// 消耗输入。working 已在点击副本上，稍后由窗口统一写回。
	consume := func(slot int, cost item.Stack) bool {
		if working[slot].ItemID != cost.ItemID || working[slot].Count < cost.Count {
			return false
		}
		working[slot].Count -= cost.Count
		if working[slot].Count <= 0 {
			working[slot] = item.Empty()
		}
		return true
	}
	if !consume(merchantInputSlotA, buy) {
		state.mu.Unlock()
		return cursor
	}
	if offer.BuyB != nil && !consume(merchantInputSlotB, *offer.BuyB) {
		state.mu.Unlock()
		return cursor
	}
	offer.Uses++
	offer.updateDemand()
	xpReward := s.merchantTradeXP(*offer)
	if state.kind != mobWanderingTrader {
		if liveTradeXP > state.xp {
			state.xp = liveTradeXP
		}
		if state.xp > math.MaxInt32-xpReward {
			state.xp = math.MaxInt32
		} else {
			state.xp += xpReward
		}
		if state.xp < 0 {
			state.xp = 0
		}
		if level := merchantLevelForXP(state.xp); level > state.level {
			oldLevel := state.level
			state.level = level
			// 升级后立即解锁新等级的报价（原版 Villager.updateTrades 在升级时
			// 追加当前等级的交易）。
			for l := oldLevel + 1; l <= level; l++ {
				state.offers = appendVillagerOffersForLevelWithServer(state.offers, state.profession, l, s.nextInt, s)
			}
		}
		if offer.Uses >= offer.MaxUses && state.restockAt == 0 {
			state.restockAt = s.worldAge.Load() + merchantRestockTicks
		}
	}
	isWanderingTrader := state.kind == mobWanderingTrader
	merchantKind := state.kind
	mobID := state.mobID
	state.mu.Unlock()
	if merchantKind == mobVillager {
		// 原版 Villager.customServerAiStep 在交易后的下一 tick 才把 TRADING
		// gossip 写入并刷新特殊价格；本次响应保留当前窗口的声望，下一次
		// 存活检查/重开窗口时 merchantSyncPrices 会同步新折扣。
		key := playerGossipKey(player)
		s.entityMu.Lock()
		if m := s.mobs[mobID]; m != nil && m.Kind == mobVillager {
			s.recordVillagerTradeGossipLocked(m, key)
			m.TradeQuietTicks = gossipTradeQuietTicks
		}
		s.entityMu.Unlock()
	}

	// 原版 CriteriaTriggers.TRADE 在 MerchantMenu 成功结算交易后以出售结果
	// 触发；这里在释放窗口锁后授予条件（奖励可能生成掉落物实体）。
	player.awardCustomStat(protocol.CustomStatTradedWithVillager, 1)
	advancementTriggerVillagerTrade(s, player, mobKinds[merchantKind].name, result)

	_, dim, x, y, z := state.target()
	if isWanderingTrader && xpReward > 0 {
		// 反编译 WanderingTrader.rewardTradeXp：offer.xp > 0 时在商人位置
		// 生成 3 + random(4) 点经验，而不是累积村民交易等级。
		s.spawnXPOrbs(dim, x, y+0.5, z, xpReward)
	}
	// 原版 MerchantMenu 在成功交易后播放 entity.villager.trade（村民与流浪
	// 商人共用）；用坐标音效广播，避免依赖实体音效的客户端绑定。
	s.playMerchantTradeSound(dim, x, y, z)

	if click.Mode == protocol.ClickModePickup {
		if cursor.IsEmpty() {
			cursor = result
		} else {
			cursor.Count += result.Count
		}
	} else {
		remaining, changed := player.inventory.Add(result)
		var slotBuf [64]byte
		for _, slot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(slotBuf[:0])))
		}
		if remaining > 0 {
			drop := result
			drop.Count = remaining
			s.dropFromContainer(player, drop)
		}
	}
	// 使用次数变化后同步报价列表（客户端据此刷新售罄状态），并立即写回
	// mob，避免窗口打开期间自动保存丢失使用次数。
	s.sendMerchantOffers(player, state)
	s.storeMerchantState(state)
	return cursor
}

// merchantStillValid 检查窗口对应的商人仍存在、存活且在交互距离内。
func (s *Server) merchantStillValid(player *session, state *merchantState) bool {
	if s == nil || player == nil || state == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	mobID, dim, _, _, _ := state.target()
	px, _, pz, _, _ := player.playerPosition()
	if !isFiniteFloat64(px) || !isFiniteFloat64(pz) {
		return false
	}
	s.entityMu.Lock()
	m := s.mobs[mobID]
	var mx, mz float64
	valid := m != nil && !m.Dead && m.Dim == dim && m.Dim == player.dimensionID() &&
		isFiniteFloat64(m.X) && isFiniteFloat64(m.Z)
	if valid {
		mx, mz = m.X, m.Z
	}
	s.entityMu.Unlock()
	if !valid {
		return false
	}
	if math.Hypot(px-mx, pz-mz) > 8 {
		return false
	}
	s.merchantSyncPrices(player, state)
	return true
}

// storeMerchantState 把当前窗口报价写回 mob（使用次数/补货时间）。
func (s *Server) storeMerchantState(state *merchantState) {
	if state == nil {
		return
	}
	state.mu.Lock()
	offers := cloneMerchantOffers(state.offers)
	level, xp, restockAt := state.level, state.xp, state.restockAt
	mobID := state.mobID
	state.mu.Unlock()
	s.entityMu.Lock()
	if m := s.mobs[mobID]; m != nil {
		for i := range offers {
			if i < len(m.TradeOffers) && m.TradeOffers[i].Uses > offers[i].Uses {
				offers[i].Uses = m.TradeOffers[i].Uses
			}
		}
		m.TradeOffers = offers
		m.TradeLevel = level
		m.TradeXP = xp
		m.TradeRestockAt = restockAt
	}
	s.entityMu.Unlock()
}

// closeMerchant 在窗口关闭时把输入槽退回玩家背包/掉落，并把报价写回 mob。
func (s *Server) closeMerchant(player *session, container *containerState) {
	if container == nil || container.merchant == nil {
		return
	}
	state := container.merchant
	var inputs [merchantResultSlot]item.Stack
	container.mu.Lock()
	copy(inputs[:], container.slots[:merchantResultSlot])
	for i := 0; i < merchantResultSlot; i++ {
		container.slots[i] = item.Empty()
	}
	container.mu.Unlock()
	var slotBuf [64]byte
	for _, stack := range inputs {
		if stack.IsEmpty() {
			continue
		}
		remaining, changed := player.inventory.Add(stack)
		for _, slot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(slotBuf[:0])))
		}
		if remaining > 0 {
			stack.Count = remaining
			s.dropFromContainer(player, stack)
		}
	}
	s.storeMerchantState(state)
}
