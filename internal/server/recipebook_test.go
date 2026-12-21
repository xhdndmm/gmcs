//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// TestRecipeBookPacketsSentOnJoin 验证进入世界时发送 Update Recipes、
// Recipe Book Add 与 Recipe Book Settings 三个数据包。
func TestRecipeBookPacketsSentOnJoin(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	seen := map[int32]bool{}
	instance, _ := joinServerObserved(t, cfg, "Bookworm", func(id int32, payload []byte) {
		seen[id] = true
	})
	if instance.recipeBook == nil {
		t.Fatal("配方书未构建")
	}
	for _, want := range []int32{
		protocol.PlayPacketIDUpdateRecipes,
		protocol.PlayPacketIDRecipeBookAdd,
		protocol.PlayPacketIDRecipeBookSettings,
	} {
		if !seen[want] {
			t.Fatalf("加入流程未发送数据包 %#x", want)
		}
	}
}

// TestRecipeBookDataBuilt 验证配方书共享数据的条目数与槽位一致性。
func TestRecipeBookDataBuilt(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "BookData")
	book := instance.recipeBook
	if book == nil {
		t.Fatal("配方书未构建")
	}
	wantEntries := len(registry.ShapedRecipes) + len(registry.ShapelessRecipes) +
		len(registry.CookingRecipes) + len(registry.SmithingTransformRecipes) +
		len(registry.StonecuttingRecipes) + len(registry.SmithingTrimRecipes) + book.specialEntryCount
	if len(book.entries) != wantEntries {
		t.Fatalf("配方书条目 = %d, want %d", len(book.entries), wantEntries)
	}
	wantSpecial := 10 // 基础特殊配方
	if len(registry.TransmuteRecipes) > 0 {
		wantSpecial += len(registry.TransmuteRecipes) + 2 // repair + tipped arrow
	}
	if book.specialEntryCount != wantSpecial {
		t.Fatalf("特殊配方显示条目 = %d, want %d", book.specialEntryCount, wantSpecial)
	}
	// 合成条目必须指向有效的配方表下标。
	for i, entry := range book.entries {
		switch entry.kind {
		case bookShaped:
			if entry.index < 0 || int(entry.index) >= len(registry.ShapedRecipes) {
				t.Fatalf("条目 %d 的有序配方下标越界：%d", i, entry.index)
			}
		case bookShapeless:
			if entry.index < 0 || int(entry.index) >= len(registry.ShapelessRecipes) {
				t.Fatalf("条目 %d 的无序配方下标越界：%d", i, entry.index)
			}
		case bookSmithing:
			if entry.index < 0 || int(entry.index) >= len(registry.SmithingTransformRecipes) {
				t.Fatalf("条目 %d 的锻造配方下标越界：%d", i, entry.index)
			}
		}
	}
}

// findBookDisplayID 返回指定名称无序配方的显示编号。
func findBookDisplayID(t *testing.T, book *recipeBook, name string) int32 {
	t.Helper()
	for i, entry := range book.entries {
		if entry.kind != bookShapeless {
			continue
		}
		if registry.ShapelessRecipes[entry.index].Name == name {
			return int32(i)
		}
	}
	t.Fatalf("配方书中找不到无序配方 %s", name)
	return -1
}

// countInventoryItems 统计玩家物品栏中指定物品的总数（主背包 + 快捷栏）。
func countInventoryItems(player *session, itemID int32) int32 {
	total := int32(0)
	for slot := 0; slot < 36; slot++ {
		if stack := player.inventory.Get(slot); stack.ItemID == itemID {
			total += stack.Count
		}
	}
	return total
}

// TestRecipeBookPlaceCraft 验证配方书点击：Place Recipe 把原料放入 2×2
// 合成格并生成结果；makeAll 尽可能多次合成。
func TestRecipeBookPlaceCraft(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "BookCrafter")

	logID, err := registry.ItemID("minecraft:oak_log")
	if err != nil {
		t.Fatal(err)
	}
	plankID, err := registry.ItemID("minecraft:oak_planks")
	if err != nil {
		t.Fatal(err)
	}
	displayID := findBookDisplayID(t, instance.recipeBook, "minecraft:oak_planks")

	// 给出 3 个原木，点击一次配方（不 makeAll）：合成格应放入 1 个原木、
	// 结果槽显示 4 个木板。
	sendSetCreativeSlot(t, conn, 0, logID, 3)
	sendPlaceRecipe(t, conn, protocol.PlayerInventoryWindowID, displayID, false)
	player := activeSession(t, instance, "BookCrafter")
	processBarrier(t, conn)
	grid := player.invCraftState().gridSnapshot()
	placed := 0
	for _, stack := range grid {
		if !stack.IsEmpty() {
			if stack.ItemID != logID || stack.Count != 1 {
				t.Fatalf("合成格内容 = %+v, want 原木 x1", stack)
			}
			placed++
		}
	}
	if placed != 1 {
		t.Fatalf("合成格放入数量 = %d, want 1", placed)
	}
	backing := craftSlotBacking{player: player, state: player.invCraftState(), windowZero: true}
	if result := backing.resultOf(nil); result.ItemID != plankID || result.Count != 4 {
		t.Fatalf("结果槽 = %+v, want 橡木木板 x4", result)
	}

	// Shift 点击（useMaxItems）：原版 1.21.2+ 的行为是把背包里可用的原料
	// 尽可能多地放进合成格（不自动合成）。此时背包有 2 个原木、合成格 1 个，
	// 可合成 3 次 → 合成格放入 3 个原木堆叠，背包原木清零。
	sendPlaceRecipe(t, conn, protocol.PlayerInventoryWindowID, displayID, true)
	processBarrier(t, conn)
	grid = player.invCraftState().gridSnapshot()
	placed = 0
	for _, stack := range grid {
		if !stack.IsEmpty() {
			if stack.ItemID != logID || stack.Count != 3 {
				t.Fatalf("Shift 放置后合成格 = %+v, want 原木 x3", stack)
			}
			placed++
		}
	}
	if placed != 1 {
		t.Fatalf("Shift 放置后合成格占用数量 = %d, want 1", placed)
	}
	if logs := countInventoryItems(player, logID); logs != 0 {
		t.Fatalf("Shift 放置后背包原木 = %d, want 0", logs)
	}
	if planks := countInventoryItems(player, plankID); planks != 0 {
		t.Fatalf("Shift 放置不应自动合成：背包木板 = %d, want 0", planks)
	}

	// Shift 取走结果槽：3 个原木全部合成 → 背包 12 个木板、合成格清空。
	sendContainerClick(t, conn, protocol.PlayerInventoryWindowID, 0, 0, 0, protocol.ClickModeQuickMove)
	processBarrier(t, conn)
	if planks := countInventoryItems(player, plankID); planks != 12 {
		t.Fatalf("取走产物后木板 = %d, want 12", planks)
	}
	for _, stack := range player.invCraftState().gridSnapshot() {
		if !stack.IsEmpty() {
			t.Fatalf("取走产物后合成格残留 %+v", stack)
		}
	}
}

// TestRecipeBookGhostRecipeWhenInsufficient 验证原料不足时：合成格被清空
// （物品退回背包）并发送 Place Ghost Recipe（原版 clearGrid + 幽灵配方）。
func TestRecipeBookGhostRecipeWhenInsufficient(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "GhostBook")
	displayID := findBookDisplayID(t, instance.recipeBook, "minecraft:oak_planks")

	// 没有原木：点击配方应发送 Place Ghost Recipe（0x3D），合成格保持为空。
	sendPlaceRecipe(t, conn, protocol.PlayerInventoryWindowID, displayID, false)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDPlaceGhostRecipe)
	_, offset, err := protocol.DecodeVarInt(payload) // 跳过包 ID
	if err != nil {
		t.Fatalf("解析 ghost 包 ID：%v", err)
	}
	windowID, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析 ghost 窗口 ID：%v", err)
	}
	if windowID != protocol.PlayerInventoryWindowID {
		t.Fatalf("ghost 窗口 ID = %d, want %d", windowID, protocol.PlayerInventoryWindowID)
	}
	// 1.21.11 Place Ghost Recipe 携带 RecipeDisplay 本体（类型在窗口 ID 之后），
	// 不再回传 RecipeDisplayId；oak_planks 是无序合成配方（类型 0）。
	if got, _, err := protocol.DecodeVarInt(payload[offset+size:]); err != nil || got != protocol.RecipeDisplayCraftingShapeless {
		t.Fatalf("ghost 配方显示类型 = %d（%v），want %d", got, err, protocol.RecipeDisplayCraftingShapeless)
	}
	player := activeSession(t, instance, "GhostBook")
	for _, stack := range player.invCraftState().gridSnapshot() {
		if !stack.IsEmpty() {
			t.Fatalf("幽灵配方不应放入物品，合成格残留 %+v", stack)
		}
	}
}

// TestUpdateRecipesPropertySets 验证 Update Recipes 首段是与原版一致的
// 7 个配方属性集（名称与集合规模对照官方 1.21.11 服务端实测抓包）。
// 客户端的锻造台槽位 mayPlace 依赖 smithing_* 属性集，缺失会让槽位拒绝放入。
func TestUpdateRecipesPropertySets(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "PropSets")
	book := instance.recipeBook
	if book == nil {
		t.Fatal("配方书未构建")
	}
	packet := book.updateRecipes
	offset := 0
	readVar := func() int32 {
		t.Helper()
		value, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("VarInt 解码失败：%v", err)
		}
		offset += size
		return value
	}
	if id := readVar(); id != protocol.PlayPacketIDUpdateRecipes {
		t.Fatalf("包 ID = %#x, want %#x", id, protocol.PlayPacketIDUpdateRecipes)
	}
	setCount := readVar()
	sets := make(map[string]int, setCount)
	for i := int32(0); i < setCount; i++ {
		length := readVar()
		if len(packet)-offset < int(length) {
			t.Fatal("属性集名称截断")
		}
		name := string(packet[offset : offset+int(length)])
		offset += int(length)
		itemCount := readVar()
		for j := int32(0); j < itemCount; j++ {
			readVar() // 物品 ID（集合内容由 registry 测试逐项校验）
		}
		sets[name] = int(itemCount)
	}
	want := map[string]int{
		"minecraft:smithing_base":       37,
		"minecraft:smithing_template":   19,
		"minecraft:smithing_addition":   11,
		"minecraft:furnace_input":       156,
		"minecraft:blast_furnace_input": 62,
		"minecraft:smoker_input":        9,
		"minecraft:campfire_input":      9,
	}
	if len(sets) != len(want) {
		t.Fatalf("属性集数量 = %d, want %d（%v）", len(sets), len(want), sets)
	}
	for name, count := range want {
		if sets[name] != count {
			t.Fatalf("属性集 %s 物品数 = %d, want %d", name, sets[name], count)
		}
	}
}

func findSpecialDisplayID(t *testing.T, book *recipeBook, specialIndex int32) int32 {
	t.Helper()
	for displayID, ref := range book.entries {
		if ref.kind == bookSpecial && ref.index == specialIndex {
			return int32(displayID)
		}
	}
	t.Fatalf("未找到 specialIndex=%d 的配方书显示", specialIndex)
	return -1
}

// TestRecipeBookPlaceSpecialFireworkStar 验证特殊配方（火药 + 染料 →
// 烟火之星）现在也能通过配方书点击自动摆料，而不是只能手动摆放。
func TestRecipeBookPlaceSpecialFireworkStar(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "SpecialBook")

	gunpowderID, err := registry.ItemID("minecraft:gunpowder")
	if err != nil {
		t.Fatal(err)
	}
	redDyeID, err := registry.ItemID("minecraft:red_dye")
	if err != nil {
		t.Fatal(err)
	}
	resultID, err := registry.ItemID("minecraft:firework_star")
	if err != nil {
		t.Fatal(err)
	}
	// specialBookDisplays 中第 7 条（索引 6）是 firework_star。
	displayID := findSpecialDisplayID(t, instance.recipeBook, 6)

	sendSetCreativeSlot(t, conn, 0, gunpowderID, 1)
	sendSetCreativeSlot(t, conn, 1, redDyeID, 1)
	sendPlaceRecipe(t, conn, protocol.PlayerInventoryWindowID, displayID, false)
	processBarrier(t, conn)

	player := activeSession(t, instance, "SpecialBook")
	grid := player.invCraftState().gridSnapshot()
	if len(grid) < 2 || grid[0].ItemID != gunpowderID || grid[0].Count != 1 {
		t.Fatalf("特殊配方第一个格子 = %+v，want 火药 x1", grid[0])
	}
	if grid[1].ItemID != redDyeID || grid[1].Count != 1 {
		t.Fatalf("特殊配方第二个格子 = %+v，want 红色染料 x1", grid[1])
	}
	backing := craftSlotBacking{player: player, state: player.invCraftState(), windowZero: true}
	if result := backing.resultOf(nil); result.ItemID != resultID || result.Count != 1 {
		t.Fatalf("特殊配方结果 = %+v，want 烟火之星 x1", result)
	}
}

// TestRecipeBookPlaceSmithing 验证锻造台窗口点击配方书会把模板/基底/添加物
// 放入三个输入槽，而不是静默失败。
func TestRecipeBookPlaceSmithing(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "SmithingBook")

	var displayID int32 = -1
	var recipe registry.SmithingTransformRecipe
	for id, ref := range instance.recipeBook.entries {
		if ref.kind != bookSmithing || int(ref.index) < 0 || int(ref.index) >= len(registry.SmithingTransformRecipes) {
			continue
		}
		recipe = registry.SmithingTransformRecipes[ref.index]
		if len(recipe.Template) > 0 && len(recipe.Base) > 0 && len(recipe.Addition) > 0 {
			displayID = int32(id)
			break
		}
	}
	if displayID < 0 {
		t.Fatal("未找到可用的锻造配方书条目")
	}

	x, y, z := placeMenuBlock(t, instance, "minecraft:smithing_table")
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	_ = expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	player := activeSession(t, instance, "SmithingBook")
	player.inventory.Set(9, itemStackFor(recipe.Template[0], 1))
	player.inventory.Set(10, itemStackFor(recipe.Base[0], 1))
	player.inventory.Set(11, itemStackFor(recipe.Addition[0], 1))
	sendPlaceRecipe(t, conn, windowID, displayID, false)
	processBarrier(t, conn)

	state := player.getSmithing()
	if state == nil {
		t.Fatal("锻造台窗口未打开")
	}
	state.mu.Lock()
	got := [3]item.Stack{state.inputs[0], state.inputs[1], state.inputs[2]}
	state.mu.Unlock()
	want := [3]int32{recipe.Template[0], recipe.Base[0], recipe.Addition[0]}
	for i := range got {
		if got[i].ItemID != want[i] || got[i].Count != 1 {
			t.Fatalf("锻造输入槽 %d = %+v，want item=%d x1", i, got[i], want[i])
		}
	}
}

// TestPlaceStonecutterAndSmithingTrimBook 验证切石机与锻造纹饰的配方书点击
// 会放置输入/选中切石配方，并把纹饰三槽原料放入锻造台。
func TestPlaceStonecutterAndSmithingTrimBook(t *testing.T) {
	cfg := config.Default()
	cfg.SpawnMonsters = false
	instance := &Server{config: cfg}
	instance.buildRecipeBook()
	if instance.recipeBook == nil {
		t.Fatal("配方书未构建")
	}
	var buffer bytes.Buffer

	stoneRef := bookRecipe{kind: bookStonecutter, index: 0}
	stoneRecipe := registry.StonecuttingRecipes[0]
	player := &session{server: instance, writer: &buffer, name: "Cutter"}
	player.inventory.Set(item.SlotMainStart, itemStackFor(stoneRecipe.Ingredient[0], 2))
	state := &stonecutterState{selected: -1}
	player.setStonecutter(state)
	instance.placeStonecutterRecipe(player, stoneRef)
	if got := state.inputStack(); got.ItemID != stoneRecipe.Ingredient[0] || got.Count != 1 {
		t.Fatalf("stonecutter input = %+v", got)
	}
	if state.selectedIndex() < 0 {
		t.Fatal("stonecutter recipe not selected")
	}

	trimRef := bookRecipe{kind: bookSmithingTrim, index: 0}
	trim := registry.SmithingTrimRecipes[0]
	player2 := &session{server: instance, writer: &buffer, name: "Trimmer"}
	player2.inventory.Set(item.SlotMainStart, itemStackFor(trim.Template[0], 1))
	player2.inventory.Set(item.SlotMainStart+1, itemStackFor(trim.Base[0], 1))
	player2.inventory.Set(item.SlotMainStart+2, itemStackFor(trim.Addition[0], 1))
	smithing := &smithingState{}
	player2.setSmithing(smithing)
	instance.placeSmithingRecipe(player2, trimRef)
	got := [3]item.Stack{smithing.inputStack(0), smithing.inputStack(1), smithing.inputStack(2)}
	want := [3]int32{trim.Template[0], trim.Base[0], trim.Addition[0]}
	for i := range got {
		if got[i].ItemID != want[i] || got[i].Count != 1 {
			t.Fatalf("trim slot %d = %+v, want item=%d", i, got[i], want[i])
		}
	}
}
