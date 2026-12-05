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
)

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
	if offer == nil || !merchantInputsMatch(*offer, slots) {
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
func merchantInputsMatch(offer merchantOffer, slots []item.Stack) bool {
	if len(slots) < merchantSlotCount || !merchantCostMatches(offer.Buy, slots[merchantInputSlotA]) {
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

// merchantOfferBytes 按原版 MerchantOffer 的流格式编码一份报价。
func appendMerchantOffer(dst []byte, offer merchantOffer) []byte {
	dst = appendMerchantItemCost(dst, offer.Buy)
	dst = offer.Sell.AppendSlot(dst)
	if offer.BuyB == nil {
		dst = protocol.AppendBool(dst, false)
	} else {
		dst = protocol.AppendBool(dst, true)
		dst = appendMerchantItemCost(dst, *offer.BuyB)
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

// appendMerchantItemCost 编码 ItemCost：物品 ID、数量、数据组件补丁（空）。
func appendMerchantItemCost(dst []byte, stack item.Stack) []byte {
	dst = protocol.AppendVarInt(dst, stack.ItemID)
	dst = protocol.AppendVarInt(dst, stack.Count)
	dst = protocol.AppendVarInt(dst, 0)  // 添加的组件数
	return protocol.AppendVarInt(dst, 0) // 移除的组件数
}

func (s *Server) sendMerchantOffers(player *session, state *merchantState) {
	state.mu.Lock()
	offers := cloneMerchantOffers(state.offers)
	level, xp := state.level, state.xp
	state.mu.Unlock()
	encoded := make([][]byte, 0, len(offers))
	for _, offer := range offers {
		encoded = append(encoded, appendMerchantOffer(nil, offer))
	}
	player.tryWrite(protocol.EncodeMerchantOffers(player.windowID, encoded, level, xp, false, true))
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

// generateMerchantOffers 为村民/流浪商人创建基础报价。没有职业数据时使用
// 固定但有效的交易表；重点是窗口、消耗与补货路径，而不是逐职业经济表。
func generateMerchantOffers(kind mobKind) []merchantOffer {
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
	} else {
		add(makeOffer("minecraft:stick", 24, "minecraft:emerald", 1))
		add(makeOffer("minecraft:emerald", 1, "minecraft:bread", 3))
		add(makeOffer("minecraft:emerald", 1, "minecraft:book", 1))
	}
	return offers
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
		m.TradeOffers = generateMerchantOffers(m.Kind)
	}
	s.restockMerchantIfDue(m)
	offers := cloneMerchantOffers(m.TradeOffers)
	level, xp := m.TradeLevel, m.TradeXP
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
		offers: offers, level: level, xp: xp, restockAt: restockAt, title: title,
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
	state.mu.Lock()
	offer := state.selectedOfferLocked()
	if offer == nil || !merchantInputsMatch(*offer, working) {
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
	if !consume(merchantInputSlotA, offer.Buy) {
		state.mu.Unlock()
		return cursor
	}
	if offer.BuyB != nil && !consume(merchantInputSlotB, *offer.BuyB) {
		state.mu.Unlock()
		return cursor
	}
	offer.Uses++
	state.xp += offer.XP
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
	defer s.entityMu.Unlock()
	m := s.mobs[mobID]
	return m != nil && !m.Dead && m.Dim == dim && m.Dim == player.dimensionID()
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
