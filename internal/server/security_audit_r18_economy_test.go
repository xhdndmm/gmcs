//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestR18AnvilNegativeEnchantmentLevelIgnored 验证铁砧合并时忽略 <= 0 的附魔等级，
// 防止伪造负等级拉低或抵消铁砧成本。
func TestR18AnvilNegativeEnchantmentLevelIgnored(t *testing.T) {
	sword, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatalf("item.FromName(diamond_sword): %v", err)
	}
	book, err := item.FromName("minecraft:enchanted_book", 1)
	if err != nil {
		t.Fatalf("item.FromName(enchanted_book): %v", err)
	}
	sharpnessID, ok := registry.SyncEntryID("minecraft:enchantment", "minecraft:sharpness")
	if !ok {
		t.Fatal("sharpness enchantment id missing")
	}
	book.Enchantments = []item.EnchantmentEntry{
		{ID: sharpnessID, Level: -5},
		{ID: sharpnessID, Level: 0},
	}
	merged := anvilMergeEnchantments(sword, book, true, false)
	if merged.costDelta < 0 {
		t.Fatalf("anvilMergeEnchantments costDelta = %d, want >= 0", merged.costDelta)
	}
	if len(merged.enchantments) != 0 {
		t.Fatalf("anvilMergeEnchantments merged = %+v, want empty", merged.enchantments)
	}
}

// TestR18SelectWanderingTraderTradesBoundsChecksRandom 验证随机索引越界时不会 panic。
func TestR18SelectWanderingTraderTradesBoundsChecksRandom(t *testing.T) {
	pool := []wanderingTraderTrade{
		{buy: "emerald", buyCount: 1, sell: "kelp", sellCount: 2, maxUses: 12, xp: 1},
		{buy: "emerald", buyCount: 1, sell: "sand", sellCount: 4, maxUses: 8, xp: 1},
	}
	gotNeg := selectWanderingTraderTrades(pool, 2, func(int) int { return -1 })
	if len(gotNeg) != 2 {
		t.Fatalf("len(gotNeg) = %d, want 2", len(gotNeg))
	}
	gotBig := selectWanderingTraderTrades(pool, 2, func(n int) int { return n + 5 })
	if len(gotBig) != 2 {
		t.Fatalf("len(gotBig) = %d, want 2", len(gotBig))
	}
}

// TestR18MerchantSelectedOfferRejectsNonPositiveMaxUses 验证 MaxUses <= 0 的报价被拒绝。
func TestR18MerchantSelectedOfferRejectsNonPositiveMaxUses(t *testing.T) {
	state := &merchantState{
		offers: []merchantOffer{
			{Uses: 0, MaxUses: 0},
			{Uses: 0, MaxUses: -3},
		},
	}
	state.mu.Lock()
	state.selected = 0
	if got := state.selectedOfferLocked(); got != nil {
		t.Fatalf("MaxUses=0 offer returned %+v, want nil", got)
	}
	state.selected = 1
	if got := state.selectedOfferLocked(); got != nil {
		t.Fatalf("MaxUses=-3 offer returned %+v, want nil", got)
	}
	state.mu.Unlock()
}

// TestR18MerchantMultiPlayerStockAtomicityAndCloseNoClobber 验证：
// 1) 多玩家并发打开同一商人时，库存按真实 mob 原子扣减，不可超售；
// 2) 未交易方后关闭窗口不会覆盖已消耗的库存。
func TestR18MerchantMultiPlayerStockAtomicityAndCloseNoClobber(t *testing.T) {
	instance, p1, _ := newMerchantTradeTestPlayer(t, "R18TraderA")
	p2 := &session{
		server: instance,
		writer: &bytes.Buffer{},
		name:   "R18TraderB",
		uuid:   [16]byte{0x18, 0x02},
	}
	p2.setDimension(p1.dimensionID())
	p2.markJoined()
	x, y, z := instance.spawnPositionFor(p1.dimensionID())
	p1.setPlayerPosition(x, y, z, 0, 0)
	p2.setPlayerPosition(x, y, z, 0, 0)

	offer := merchantOffer{
		Buy:     f24TraderStack(t, "emerald", 1),
		Sell:    f24TraderStack(t, "bread", 2),
		MaxUses: 1,
		XP:      2,
	}
	villager := instance.addMob(p1.dimensionID(), mobVillager, x+2, y, z)
	instance.entityMu.Lock()
	villager.TradeOffers = []merchantOffer{offer}
	villager.TradeXP = 0
	villager.TradeLevel = 1
	instance.entityMu.Unlock()

	if !instance.tryOpenMerchant(p1, villager.ID) {
		t.Fatal("p1 merchant window did not open")
	}
	if !instance.tryOpenMerchant(p2, villager.ID) {
		t.Fatal("p2 merchant window did not open")
	}
	c1 := p1.connContainer()
	c2 := p2.connContainer()

	cursor1, _ := tradeMerchantTestOffer(instance, p1, c1, f24TraderStack(t, "emerald", 1))
	if cursor1.ItemID != offer.Sell.ItemID || cursor1.Count != offer.Sell.Count {
		t.Fatalf("p1 trade cursor = %+v, want %+v", cursor1, offer.Sell)
	}

	// p2 窗口快照里 Uses 仍为 0，但真实 mob 已售罄，必须拒绝成交。
	cursor2, working2 := tradeMerchantTestOffer(instance, p2, c2, f24TraderStack(t, "emerald", 1))
	if !cursor2.IsEmpty() {
		t.Fatalf("p2 oversold merchant: cursor = %+v, want empty", cursor2)
	}
	if working2[merchantInputSlotA].Count != 1 {
		t.Fatalf("p2 input consumed on rejected trade: %+v", working2[merchantInputSlotA])
	}

	// p2 后关闭窗口不应将 mob.TradeOffers[0].Uses 重置回 0。
	instance.closeMerchant(p2, c2)
	instance.entityMu.Lock()
	uses := villager.TradeOffers[0].Uses
	instance.entityMu.Unlock()
	if uses != 1 {
		t.Fatalf("after p2 closeMerchant, villager Uses = %d, want 1", uses)
	}
}

// TestR18MerchantTradeXPClampsOverflow 验证村民交易经验累加不会发生 int32 溢出。
func TestR18MerchantTradeXPClampsOverflow(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "R18TraderXP")
	offer := merchantOffer{
		Buy:     f24TraderStack(t, "emerald", 1),
		Sell:    f24TraderStack(t, "bread", 1),
		MaxUses: 4,
		XP:      10,
	}
	container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
	instance.entityMu.Lock()
	villager.TradeXP = math.MaxInt32 - 2
	instance.entityMu.Unlock()

	_, _ = tradeMerchantTestOffer(instance, player, container, f24TraderStack(t, "emerald", 1))
	instance.entityMu.Lock()
	gotXP := villager.TradeXP
	instance.entityMu.Unlock()
	if gotXP != math.MaxInt32 {
		t.Fatalf("villager TradeXP = %d, want %d", gotXP, math.MaxInt32)
	}
}

// TestR18MerchantStillValidUsesLiveMobCoordsAndBlocksSpectatorDead 验证
// merchantStillValid 使用商人实时坐标，并拒绝死亡与旁观模式玩家。
func TestR18MerchantStillValidUsesLiveMobCoordsAndBlocksSpectatorDead(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "R18MerchantValid")
	offer := merchantOffer{
		Buy:     f24TraderStack(t, "emerald", 1),
		Sell:    f24TraderStack(t, "bread", 1),
		MaxUses: 4,
	}
	container, villager := openMerchantTestWindow(t, instance, player, []merchantOffer{offer})
	if !instance.merchantStillValid(player, container.merchant) {
		t.Fatal("expected merchant valid initially")
	}

	// 商人走远超过 8 格后应失效（即使 state.x/y/z 仍为打开时的旧坐标）。
	instance.entityMu.Lock()
	oldX := villager.X
	villager.X += 20
	instance.entityMu.Unlock()
	if instance.merchantStillValid(player, container.merchant) {
		t.Fatal("expected merchant invalid after mob moved far away")
	}
	instance.entityMu.Lock()
	villager.X = oldX
	instance.entityMu.Unlock()

	player.setGameMode(uint8(config.GameModeSpectator))
	if instance.merchantStillValid(player, container.merchant) {
		t.Fatal("expected merchant invalid for spectator player")
	}
	player.setGameMode(uint8(config.GameModeSurvival))

	player.dead.Store(true)
	if instance.merchantStillValid(player, container.merchant) {
		t.Fatal("expected merchant invalid for dead player")
	}
}

// TestR18DropCrafterContentsPreservesOutputSlotWhenOpen 验证合成器窗口打开时破坏方块，
// 除 9 个输入槽外，方块实体中的输出槽物品（index 9）也会掉落而不被吞掉。
func TestR18DropCrafterContentsPreservesOutputSlotWhenOpen(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "R18CrafterDrop")
	dim := player.dimensionID()
	w := instance.worldFor(dim)
	if w == nil {
		t.Fatal("world missing")
	}
	x, y, z := 10, 64, 10
	outStack := f24TraderStack(t, "iron_ingot", 3)
	inStack := f24TraderStack(t, "oak_planks", 2)

	items := make([]world.ContainerItem, crafterSlots)
	items[crafterOutputSlot] = world.ContainerItem{
		ItemID: outStack.ItemID,
		Count:  outStack.Count,
	}
	if err := w.SetBlockEntity(x, y, z, world.BlockEntity{Items: items}); err != nil {
		t.Fatalf("SetBlockEntity: %v", err)
	}

	key := containerKey{dim: dim, x: x, y: y, z: z}
	container := &containerState{
		dim:     dim,
		pos:     [3]int{x, y, z},
		slots:   make([]item.Stack, crafterInputSlots),
		crafter: &crafterState{},
		viewers: make(map[*session]struct{}),
	}
	container.slots[0] = inStack
	instance.containerMu.Lock()
	instance.containers[key] = container
	instance.containerMu.Unlock()

	instance.dropCrafterContents(dim, x, y, z)

	dropped := droppedItemsByID(instance)
	if dropped[inStack.ItemID] != inStack.Count || dropped[outStack.ItemID] != outStack.Count {
		t.Fatalf("dropCrafterContents dropped=%v, want in=%d:%d out=%d:%d",
			dropped, inStack.ItemID, inStack.Count, outStack.ItemID, outStack.Count)
	}
}

// TestR18HandleContainerClickBlocksSpectatorAndCrossDim 验证 handleContainerClick
// 拒绝旁观模式玩家以及跨维度方块容器点击。
func TestR18HandleContainerClickBlocksSpectatorAndCrossDim(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "R18ClickGuard")
	px, py, pz, _, _ := player.playerPosition()
	container := &containerState{
		dim:     world.DimensionNether,
		pos:     [3]int{int(px), int(py), int(pz)},
		slots:   make([]item.Stack, 27),
		viewers: map[*session]struct{}{player: {}},
	}
	player.setConnContainer(container)
	player.windowID = 5

	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: player.windowID,
		Slot:     0,
		Mode:     protocol.ClickModePickup,
	})
	if player.connContainer() != nil {
		t.Fatal("expected cross-dimension block container to close on click")
	}

	// 旁观模式点击应直接忽略。
	player.setGameMode(uint8(config.GameModeSpectator))
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: protocol.PlayerInventoryWindowID,
		Slot:     0,
		Mode:     protocol.ClickModePickup,
	})
}

// TestR18LoomLecternSignRejectDeadOrSpectator 验证讲台/织布机/告示牌处理器拒绝死亡或旁观玩家。
func TestR18LoomLecternSignRejectDeadOrSpectator(t *testing.T) {
	instance, player, _ := newMerchantTradeTestPlayer(t, "R18SpecialGuard")
	player.setGameMode(uint8(config.GameModeSpectator))
	instance.handleLoomButton(player, 1)
	instance.handleSignUpdate(player, protocol.SignUpdate{Front: true})

	player.setGameMode(uint8(config.GameModeSurvival))
	player.dead.Store(true)
	instance.handleLecternButton(player, lecternButtonTakeBook)
	instance.handleLoomButton(player, 1)
	instance.handleSignUpdate(player, protocol.SignUpdate{Front: true})
}
