//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

func TestR22EnchantingStateBoundsAndTakeInputs(t *testing.T) {
	sword := testStack(t, "minecraft:diamond_sword", 1)
	lapis := testStack(t, "minecraft:lapis_lazuli", 3)
	st := &enchantingState{}
	st.setInput(-1, sword)
	st.setInput(2, sword)
	if !st.inputStack(-1).IsEmpty() || !st.inputStack(2).IsEmpty() {
		t.Fatal("out-of-bounds enchantingState.inputStack should return empty")
	}
	st.setInput(enchantingInputSlot, sword)
	st.setInput(enchantingLapisSlot, lapis)
	got := st.takeInputs()
	if !got[0].Equal(sword) || !got[1].Equal(lapis) {
		t.Fatalf("takeInputs returned unexpected stacks: %+v", got)
	}
	if !st.inputStack(0).IsEmpty() || !st.inputStack(1).IsEmpty() {
		t.Fatal("takeInputs should clear both enchanting inputs")
	}
	again := st.takeInputs()
	if !again[0].IsEmpty() || !again[1].IsEmpty() {
		t.Fatal("second takeInputs must return empty stacks")
	}
}

func TestR22EnchantingNilGuardsAndAlreadyEnchanted(t *testing.T) {
	var nilServer *Server
	if nilServer.enchantingStillValid(nil, nil) {
		t.Fatal("nil server should not report enchantingStillValid=true")
	}
	nilServer.openEnchanting(nil, 0, 0, 0)
	nilServer.handleEnchantingButton(nil, 0)
	nilServer.applyEnchantment(nil, nil, 0, 1)

	s := &Server{}
	st := &enchantingState{}
	if s.enchantingStillValid(nil, st) {
		t.Fatal("nil player should not report enchantingStillValid=true")
	}
	s.applyEnchantment(nil, st, -1, 1)
	s.applyEnchantment(nil, st, enchantingOptionCount, 1)
	s.applyEnchantment(nil, st, 0, 0)
}

func TestR22GrindstoneStateSetInputTakeInputsAndBounds(t *testing.T) {
	sword := testStack(t, "minecraft:diamond_sword", 1)
	pick := testStack(t, "minecraft:diamond_pickaxe", 1)
	st := &grindstoneState{}
	st.setInput(-1, sword)
	st.setInput(2, pick)
	st.setInput(grindstoneInputSlot, sword)
	st.setInput(grindstoneAdditionSlot, pick)
	if !st.inputStack(0).Equal(sword) || !st.inputStack(1).Equal(pick) {
		t.Fatal("setInput should update only the target slot")
	}
	b := grindstoneSlotBacking{state: st}
	if !b.Get(-1).IsEmpty() || !b.Get(grindstoneSlots).IsEmpty() {
		t.Fatal("grindstoneSlotBacking.Get out of bounds should return empty")
	}
	b.Set(-1, sword)
	b.Set(grindstoneSlots, pick)

	got := st.takeInputs()
	if !got[0].Equal(sword) || !got[1].Equal(pick) {
		t.Fatalf("takeInputs returned unexpected stacks: %+v", got)
	}
	if !st.inputStack(0).IsEmpty() || !st.inputStack(1).IsEmpty() || !st.currentResult().IsEmpty() {
		t.Fatal("takeInputs should clear grindstone inputs and cached result")
	}
}

func TestR22GrindstoneQuickMoveEmptyResultNoOp(t *testing.T) {
	s := &Server{}
	st := &grindstoneState{}
	b := grindstoneSlotBacking{state: st}
	working := make([]item.Stack, grindstoneSlots)
	marker := testStack(t, "minecraft:stone", 5)
	working[3] = marker
	cursor := s.grindstoneResultClick(nil, b, working, item.Empty(), protocol.ContainerClick{
		Slot: grindstoneResultSlot,
		Mode: protocol.ClickModeQuickMove,
	})
	if !cursor.IsEmpty() || !working[3].Equal(marker) {
		t.Fatalf("expected no-op on empty result, got cursor=%+v working[3]=%+v", cursor, working[3])
	}
}

func TestR22BrewingIngredientSwapCancelsInsteadOfInstantBrew(t *testing.T) {
	s := &Server{}
	s.initBrewingItems()
	potionID, err := registry.ItemID("minecraft:potion")
	if err != nil {
		t.Fatalf("missing minecraft:potion: %v", err)
	}
	netherWartID, err := registry.ItemID("minecraft:nether_wart")
	if err != nil {
		t.Fatalf("missing minecraft:nether_wart: %v", err)
	}
	redstoneID, err := registry.ItemID("minecraft:redstone")
	if err != nil {
		t.Fatalf("missing minecraft:redstone: %v", err)
	}

	st := &brewingState{
		brewTime:   1,
		fuel:       5,
		ingredient: netherWartID,
	}
	st.slots[0] = item.Stack{ItemID: potionID, Count: 1, PotionID: registry.PotionWater + 1}
	// Swap ingredient to a different item right before completion tick.
	st.slots[3] = item.Stack{ItemID: redstoneID, Count: 1}
	changed := s.tickBrewing(st)
	if !changed {
		t.Fatal("expected tickBrewing to report state change when cancelling")
	}
	if st.brewTime != 0 {
		t.Fatalf("expected brewTime reset to 0, got %d", st.brewTime)
	}
	if st.slots[3].ItemID != redstoneID || st.slots[3].Count != 1 {
		t.Fatalf("swapped ingredient should not have been consumed: %+v", st.slots[3])
	}
}

func TestR22BrewingSlotBackingBounds(t *testing.T) {
	st := &brewingState{}
	b := brewingSlotBacking{state: st}
	if !b.Get(-1).IsEmpty() || !b.Get(b.SlotCount()).IsEmpty() {
		t.Fatal("brewingSlotBacking.Get out of bounds should return empty")
	}
	if b.CanPlace(-1, testStack(t, "minecraft:blaze_powder", 1)) {
		t.Fatal("brewingSlotBacking.CanPlace(-1) should be false")
	}
	if b.CanPlace(b.SlotCount(), testStack(t, "minecraft:blaze_powder", 1)) {
		t.Fatal("brewingSlotBacking.CanPlace(SlotCount) should be false")
	}
	b.Set(-1, testStack(t, "minecraft:blaze_powder", 1))
	b.Set(b.SlotCount(), testStack(t, "minecraft:blaze_powder", 1))
}

func TestR22FurnaceXPNaNInfOverflowAndBounds(t *testing.T) {
	s := &Server{}
	st := &furnaceState{}
	b := furnaceSlotBacking{state: st}
	if !b.Get(-1).IsEmpty() || !b.Get(b.SlotCount()).IsEmpty() {
		t.Fatal("furnaceSlotBacking.Get out of bounds should return empty")
	}
	b.Set(-1, testStack(t, "minecraft:coal", 1))
	b.Set(b.SlotCount(), testStack(t, "minecraft:coal", 1))

	// NaN and negative cookXP should return early without touching a nil player.
	st.cookXP = math.NaN()
	s.awardFurnaceXP(nil, st)
	if st.cookXP != 0 {
		t.Fatal("expected cookXP reset after NaN")
	}
	st.cookXP = -5
	s.awardFurnaceXP(nil, st)
	if st.cookXP != 0 {
		t.Fatal("expected cookXP reset after negative value")
	}

	// Positive Inf should clamp cleanly without panicking/overflowing.
	st.cookXP = math.Inf(1)
	p := &session{server: s, name: "FurnaceXPTester", writer: io.Discard}
	p.joined.Store(true)
	s.awardFurnaceXP(p, st)
	_, level, total := p.experienceStatus()
	if level < 0 || total < 0 {
		t.Fatalf("unexpected negative experience after Inf clamp: level=%d total=%d", level, total)
	}
}

func TestR22CraftingBoundsAndOverflow(t *testing.T) {
	state := newCraftingState(3)
	b := craftSlotBacking{state: state}
	if !b.Get(-1).IsEmpty() {
		t.Fatal("craftSlotBacking.Get(-1) should return empty")
	}
	b.Set(-1, testStack(t, "minecraft:stone", 1))

	stone := testStack(t, "minecraft:stone", 1)
	working := make([]item.Stack, 10)
	if fitsInArea(working, -1, 5, stone) {
		t.Fatal("fitsInArea should reject negative start")
	}
	if fitsInArea(working, 0, 20, stone) {
		t.Fatal("fitsInArea should reject end > len(working)")
	}
	if fitsInArea(working, 5, 5, stone) {
		t.Fatal("fitsInArea should reject start >= end")
	}
	working[0] = item.Stack{ItemID: stone.ItemID, Count: math.MaxInt32}
	if fitsInArea(working, 0, 1, stone) {
		t.Fatal("fitsInArea should not overflow int32 when checking MaxStack")
	}

	if _, ok := crafterOutputWith(working[0], stone); ok {
		t.Fatal("crafterOutputWith should reject overflowing stack count")
	}
}

func TestR22CraftingReturnGridDrainsAtomically(t *testing.T) {
	s := &Server{}
	s.returnCraftGrid(nil, nil)
	state := newCraftingState(2)
	stone := testStack(t, "minecraft:stone", 4)
	state.grid[0] = stone
	p := &session{server: s, name: "CraftGridTester", writer: io.Discard}
	p.joined.Store(true)
	s.returnCraftGrid(p, state)
	for i, stack := range state.gridSnapshot() {
		if !stack.IsEmpty() {
			t.Fatalf("expected grid[%d] cleared, got %+v", i, stack)
		}
	}
	found := false
	for slot := 0; slot < item.InventorySlots; slot++ {
		if p.inventory.Get(slot).Equal(stone) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("expected returned stone stack in player inventory")
	}
}

func TestR22LoomAndCartographyTakeInputsAndBounds(t *testing.T) {
	banner := testStack(t, "minecraft:white_banner", 1)
	dye := testStack(t, "minecraft:red_dye", 2)
	loom := &loomState{banner: banner, dye: dye}
	lb := loomSlotBacking{state: loom}
	if !lb.Get(-1).IsEmpty() || !lb.Get(loomSlots).IsEmpty() {
		t.Fatal("loomSlotBacking.Get out of bounds should return empty")
	}
	lb.Set(-1, banner)
	lb.Set(loomSlots, dye)
	gotLoom := loom.takeInputs()
	if !gotLoom[0].Equal(banner) || !gotLoom[1].Equal(dye) {
		t.Fatalf("loom takeInputs mismatch: %+v", gotLoom)
	}
	if !loom.input(loomBannerSlot).IsEmpty() || !loom.input(loomDyeSlot).IsEmpty() {
		t.Fatal("loom takeInputs should clear inputs")
	}

	paper := testStack(t, "minecraft:paper", 3)
	cart := &cartographyState{addition: paper}
	cb := cartographySlotBacking{state: cart}
	if !cb.Get(-1).IsEmpty() || !cb.Get(cartographySlots).IsEmpty() {
		t.Fatal("cartographySlotBacking.Get out of bounds should return empty")
	}
	cb.Set(-1, paper)
	cb.Set(cartographySlots, paper)
	gotCart := cart.takeInputs()
	if !gotCart[1].Equal(paper) {
		t.Fatalf("cartography takeInputs mismatch: %+v", gotCart)
	}
	if !cart.input(cartographyAdditionSlot).IsEmpty() {
		t.Fatal("cartography takeInputs should clear inputs")
	}
}
