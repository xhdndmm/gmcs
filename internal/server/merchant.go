//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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
	for i := range result {
		if result[i].BuyB != nil {
			copy := *result[i].BuyB
			result[i].BuyB = &copy
		}
	}
	return result
}

// merchantState 是一个打开中的交易窗口。
type merchantState struct {
	mu        sync.Mutex
	mobID     int32
	dim       world.Dimension
	x, y, z   float64
	offers    []merchantOffer
	selected  int32
	level     int32
	xp        int32
	heroLevel int32
	restockAt int64
	title     string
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
	if offer.Uses >= offer.MaxUses {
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
	buy := merchantAdjustedBuy(*offer, m.heroLevel)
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
// Demand/PriceMultiplier、SpecialPrice 与村庄英雄折扣，且不修改存储的报价。
// 这是原版 MerchantOffer.getModifiedCostA 的近似：
//  1. 需求加成：floor(Demand * PriceMultiplier)（原版 demand 的具体累积
//     方式未逐版本验证）；
//  2. 特殊价格：+ SpecialPrice（负数为折扣，原版的基础价上限未实现）；
//  3. 村庄英雄：I 级 -30%，每多一级额外 -20%（文档化近似）；
//  4. 最终数量至少为 1。
func merchantAdjustedBuy(offer merchantOffer, heroLevel int32) item.Stack {
	buy := offer.Buy
	if buy.Count <= 0 {
		return buy
	}
	cost := buy.Count
	if offer.Demand != 0 && offer.PriceMultiplier != 0 {
		cost += int32(math.Floor(float64(offer.Demand) * float64(offer.PriceMultiplier)))
	}
	cost += offer.SpecialPrice
	if heroLevel > 0 {
		discount := merchantHeroBaseDiscountPercent + merchantHeroDiscountStepPercent*(heroLevel-1)
		if discount > 100 {
			discount = 100
		}
		cost -= cost * discount / 100
	}
	if cost < 1 {
		cost = 1
	}
	buy.Count = cost
	return buy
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
			b.container.mu.Lock()
			slots := append([]item.Stack(nil), b.container.slots...)
			b.container.mu.Unlock()
			return b.container.merchant.OutputFor(slots)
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

// appendMerchantOffer 按原版 MerchantOffer 的流格式编码一份报价。第一个
// 购买项使用 heroLevel 对应的调整后数量（与 merchantAdjustedBuy 的结算
// 一致），其余字段保持存储值；传入的报价不会被修改。
func appendMerchantOffer(dst []byte, offer merchantOffer, heroLevel int32) []byte {
	dst = appendMerchantItemCost(dst, merchantPacketCost(merchantAdjustedBuy(offer, heroLevel)))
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

// merchantPacketCost 保证报价包里的 ItemCost 数量至少为 1：调整后的数量
// 在极端 SpecialPrice 下可能为 0，客户端不接受数量为 0 的购买项。
func merchantPacketCost(cost item.Stack) item.Stack {
	if cost.Count < 1 {
		cost.Count = 1
	}
	return cost
}

// appendMerchantItemCost 编码 ItemCost：物品 ID、数量、数据组件补丁（空）。
func appendMerchantItemCost(dst []byte, stack item.Stack) []byte {
	dst = protocol.AppendVarInt(dst, stack.ItemID)
	dst = protocol.AppendVarInt(dst, stack.Count)
	dst = protocol.AppendVarInt(dst, 0)  // 添加的组件数
	return protocol.AppendVarInt(dst, 0) // 移除的组件数
}

// sendMerchantOffers 把窗口报价按玩家当前的村庄英雄等级调整后发给客户端。
// 交易结算使用同一套 merchantAdjustedBuy，因此客户端显示的数量与实际
// 扣除一致；同时把当前等级写回窗口状态，供变化检测使用。
func (s *Server) sendMerchantOffers(player *session, state *merchantState) {
	heroLevel := player.effectLevel(registry.MobEffectHeroOfTheVillage)
	state.mu.Lock()
	state.heroLevel = heroLevel
	offers := cloneMerchantOffers(state.offers)
	level, xp := state.level, state.xp
	state.mu.Unlock()
	encoded := make([][]byte, 0, len(offers))
	for _, offer := range offers {
		encoded = append(encoded, appendMerchantOffer(nil, offer, heroLevel))
	}
	player.tryWrite(protocol.EncodeMerchantOffers(player.windowID, encoded, level, xp, false, true))
}

// merchantSyncPrices 在玩家村庄英雄等级与窗口记录不一致时重发报价包，
// 让客户端显示的购买数量跟随当前等级（结算始终按当前等级计算）。
func (s *Server) merchantSyncPrices(player *session, state *merchantState) {
	heroLevel := player.effectLevel(registry.MobEffectHeroOfTheVillage)
	state.mu.Lock()
	changed := state.heroLevel != heroLevel
	state.mu.Unlock()
	if !changed {
		return
	}
	s.sendMerchantOffers(player, state)
}

// restockMerchantIfDue 在补货到期时重置全部报价使用次数（调用方持有 entityMu）。
func (s *Server) restockMerchantIfDue(m *mob) {
	if m == nil || m.TradeRestockAt <= 0 || s.worldAge.Load() < m.TradeRestockAt {
		return
	}
	for i := range m.TradeOffers {
		m.TradeOffers[i].Uses = 0
	}
	m.TradeRestockAt = 0
}

// villagerTrade 是一份固定报价模板（单一购买物、固定数量）。原版按职业
// 等级逐步解锁多组报价；gmcs 只保留每个职业的基础一组。
type villagerTrade struct {
	buy, sell           string
	buyCount, sellCount int32
}

// unemployedVillagerTrades 是无业村民的兜底报价（也是旧存档与未知职业的
// 默认表）。傻瓜村民（villagerProfessionNitwit）沿用该表：原版傻瓜没有
// 交易，但 gmcs 的交易窗口需要至少一份报价才能打开（已知差异）。
var unemployedVillagerTrades = []villagerTrade{
	{buy: "minecraft:stick", buyCount: 24, sell: "minecraft:emerald", sellCount: 1},
	{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:bread", sellCount: 3},
	{buy: "minecraft:emerald", buyCount: 1, sell: "minecraft:book", sellCount: 1},
}

// villagerProfessionTrades 是每个工作站职业的基础报价模板。物品名必须存在
// 于 item.FromName 的注册表，否则该条报价会被丢弃。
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

// generateMerchantOffers 为村民/流浪商人创建基础报价。村民按职业选择固定
// 交易表；无业与未知职业使用兜底表。流浪商人保持自己的固定表，不受职业
// 影响。
func generateMerchantOffers(kind mobKind, profession uint8) []merchantOffer {
	makeStack := func(name string, count int32) item.Stack {
		stack, err := item.FromName(name, count)
		if err != nil {
			return item.Empty()
		}
		return stack
	}
	makeOffer := func(buyName string, buyCount int32, sellName string, sellCount int32) (merchantOffer, bool) {
		buy := makeStack(buyName, buyCount)
		sell := makeStack(sellName, sellCount)
		if buy.IsEmpty() || sell.IsEmpty() {
			return merchantOffer{}, false
		}
		return merchantOffer{
			Buy: buy, Sell: sell, MaxUses: 12, XP: 2, PriceMultiplier: 0.05,
		}, true
	}
	var offers []merchantOffer
	add := func(offer merchantOffer, ok bool) {
		if ok {
			offers = append(offers, offer)
		}
	}
	if kind == mobWanderingTrader {
		add(makeOffer("minecraft:emerald", 1, "minecraft:kelp", 2))
		add(makeOffer("minecraft:emerald", 1, "minecraft:sand", 4))
		return offers
	}
	trades := unemployedVillagerTrades
	if table, ok := villagerProfessionTrades[profession]; ok {
		trades = table
	}
	for _, trade := range trades {
		add(makeOffer(trade.buy, trade.buyCount, trade.sell, trade.sellCount))
	}
	return offers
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
// 索引，改为在放置工作站方块时立即让附近的无业村民转职：
//   - 只搜索放置位置 8 格内、同维度、成年、存活、无职业且没有工作站的
//     村民，选最近的一只（距离相同时取实体 ID 较小者，保证确定性）；
//   - 不做 AI 驱动的周期扫描；失去工作站但保留职业的村民不会自动认领
//     同职业的新工作站（只有无业村民会转职），这是与原版的已知差异；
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
		if m.Kind != mobVillager || m.Dead || m.Baby || m.Dim != dim ||
			m.Profession != villagerProfessionUnemployed || m.HasJobSite {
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
	if best != nil {
		best.Profession = profession
		best.JobSite = target
		best.HasJobSite = true
	}
	s.entityMu.Unlock()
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
	heroLevel := player.effectLevel(registry.MobEffectHeroOfTheVillage)
	s.entityMu.Lock()
	m := s.mobs[targetID]
	if m == nil || m.Dead || m.Dim != player.dimensionID() ||
		(m.Kind != mobVillager && m.Kind != mobWanderingTrader) ||
		math.Hypot(px-m.X, pz-m.Z) > 6 || math.Abs(py-m.Y) > 4 {
		s.entityMu.Unlock()
		return false
	}
	if len(m.TradeOffers) == 0 {
		m.TradeOffers = generateMerchantOffers(m.Kind, m.Profession)
	}
	s.restockMerchantIfDue(m)
	offers := cloneMerchantOffers(m.TradeOffers)
	level, xp := m.TradeLevel, m.TradeXP
	if level < 1 {
		level = 1
	}
	restockAt := m.TradeRestockAt
	title := "Villager"
	if m.Kind == mobWanderingTrader {
		title = "Wandering Trader"
	}
	mobX, mobY, mobZ := m.X, m.Y, m.Z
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
		mobID: targetID, dim: player.dimensionID(), x: mobX, y: mobY, z: mobZ,
		offers: offers, level: level, xp: xp, heroLevel: heroLevel, restockAt: restockAt, title: title,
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
	player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState,
		merchantResultSlot, output.AppendSlot(nil)))
}

// merchantResultClick 结算从结果槽取出物品。输入不足、售罄或光标不兼容时
// 返回原光标。
func (s *Server) merchantResultClick(player *session, backing merchantSlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	if click.Slot != merchantResultSlot || (click.Mode != protocol.ClickModePickup && click.Mode != protocol.ClickModeQuickMove) {
		return cursor
	}
	state := backing.container.merchant
	heroLevel := player.effectLevel(registry.MobEffectHeroOfTheVillage)
	state.mu.Lock()
	state.heroLevel = heroLevel
	offer := state.selectedOfferLocked()
	if offer == nil {
		state.mu.Unlock()
		return cursor
	}
	buy := merchantAdjustedBuy(*offer, heroLevel)
	if !merchantInputsMatch(*offer, buy, working) {
		state.mu.Unlock()
		return cursor
	}
	result := offer.Sell
	if click.Mode == protocol.ClickModePickup {
		if !cursor.IsEmpty() && (cursor.ItemID != result.ItemID || cursor.Count+result.Count > cursor.MaxStack()) {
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
	state.xp += offer.XP
	if level := merchantLevelForXP(state.xp); level > state.level {
		state.level = level
	}
	if offer.Uses >= offer.MaxUses && state.restockAt == 0 {
		state.restockAt = s.worldAge.Load() + merchantRestockTicks
	}
	state.mu.Unlock()

	if click.Mode == protocol.ClickModePickup {
		if cursor.IsEmpty() {
			cursor = result
		} else {
			cursor.Count += result.Count
		}
	} else {
		remaining, changed := player.inventory.Add(result)
		for _, slot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(nil)))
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
	mobID, dim, x, y, z := state.target()
	px, py, pz, _, _ := player.playerPosition()
	if math.Hypot(px-x, pz-z) > 8 || math.Abs(py-y) > 5 {
		return false
	}
	s.entityMu.Lock()
	m := s.mobs[mobID]
	valid := m != nil && !m.Dead && m.Dim == dim && m.Dim == player.dimensionID()
	s.entityMu.Unlock()
	if !valid {
		return false
	}
	// 村庄英雄效果可能在窗口打开期间获得或失效：等级变化时重发报价包，
	// 让客户端显示的购买数量与结算一致。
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
	container.mu.Lock()
	inputs := append([]item.Stack(nil), container.slots[:merchantResultSlot]...)
	for i := 0; i < merchantResultSlot; i++ {
		container.slots[i] = item.Empty()
	}
	container.mu.Unlock()
	for _, stack := range inputs {
		if stack.IsEmpty() {
			continue
		}
		remaining, changed := player.inventory.Add(stack)
		for _, slot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(nil)))
		}
		if remaining > 0 {
			stack.Count = remaining
			s.dropFromContainer(player, stack)
		}
	}
	s.storeMerchantState(state)
}
