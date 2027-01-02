//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"strings"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 配方书（1.21.2+ 配方系统）：
//
//   - 进入世界时发送 Update Recipes（0x83）：下发原版配方属性集
//     （smithing_base/template/addition 与四类 *_input 的物品集合）与切石机配方
//     （输入集合 + 结果显示；客户端的锻造台槽位校验依赖属性集，
//     缺失会让客户端拒绝把物品放入槽位）；
//   - 随后发送 Recipe Book Add（0x48）：本实现视玩家已解锁全部配方，
//     因此一次下发全部显示条目（displayId 为服务端构建表中该配方的下标）；
//   - 处理客户端的 Place Recipe（0x26）：把配方的原料从背包放入当前打开
//     的合成格（窗口 0 的 2×2 或工作台 3×3），makeAll 时尽可能多次合成；
//   - 配方书开关设置与“查看配方”记录仅解析保存，不影响服务端逻辑。
//
// 显示数据（物品、分类、工作台图标）在服务器启动时构建一次，跨玩家共享。

// bookRecipeKind 标识配方书条目对应的配方来源表。
type bookRecipeKind uint8

const (
	bookShaped bookRecipeKind = iota
	bookShapeless
	bookSmelting
	bookBlasting
	bookSmoking
	bookCampfire
	bookSmithing
	bookStonecutter
	bookSmithingTrim
	bookSpecial
)

// bookRecipe 是配方书条目对生成表的下标引用。
type bookRecipe struct {
	kind  bookRecipeKind
	index int32
}

// recipeBook 是服务端持有的配方书数据（内容与玩家无关，只读共享）。
type recipeBook struct {
	// updateRecipes / addPacket 是预编码的共享数据包（只读，可跨玩家复用）。
	updateRecipes []byte
	addPacket     []byte
	// addItems 与 addPacket 内容一致，供 /recipe give 按配方名单独下发条目。
	addItems []protocol.RecipeBookAddItem
	// entries[displayId] = 配方引用（仅合成配方参与放置流程）。
	entries []bookRecipe
	// recipeIDs 把配方注册名（如 minecraft:oak_planks）映射到显示编号。
	// 特殊配方（crafting_special_*）没有注册名，因此不在表中。
	recipeIDs map[string][]int32
	// specialEntryCount 是追加在普通配方之后的特殊配方显示条目数。
	specialEntryCount int
	// specialTargets[bookSpecial index] 是 Place Recipe 的合成格目标。
	specialTargets [][][]int32
}

// buildRecipeBook 构建配方书共享数据；注册表数据缺失时保持禁用。
func (s *Server) buildRecipeBook() {
	itemID := func(name string) int32 {
		id, _ := registry.ItemID(name)
		return id
	}
	craftingTable := itemID("minecraft:crafting_table")
	furnaceItem := itemID("minecraft:furnace")
	blastFurnaceItem := itemID("minecraft:blast_furnace")
	smokerItem := itemID("minecraft:smoker")
	smithingTable := itemID("minecraft:smithing_table")
	stonecutterItem := itemID("minecraft:stonecutter")

	customShaped, customShapeless, customCooking := s.customRecipeSnapshots()
	estimated := len(registry.ShapedRecipes) + len(registry.ShapelessRecipes) +
		len(registry.CookingRecipes) + len(registry.SmithingTransformRecipes) +
		len(registry.StonecuttingRecipes) + len(registry.SmithingTrimRecipes) +
		len(customShaped) + len(customShapeless) + len(customCooking) + 64
	addList := make([]protocol.RecipeBookAddItem, 0, estimated)
	entries := make([]bookRecipe, 0, estimated)
	recipeIDs := make(map[string][]int32, estimated)
	// appendAdd 追加一条显示条目；name 是配方注册名（空表示没有注册名）。
	appendAdd := func(display protocol.RecipeDisplay, category int32, ref bookRecipe, requirements [][]int32, name string) {
		displayID := int32(len(entries))
		addList = append(addList, protocol.RecipeBookAddItem{
			DisplayID:       displayID,
			Category:        category,
			HasRequirements: len(requirements) > 0,
			Requirements:    requirements,
			Display:         display,
		})
		entries = append(entries, ref)
		if name != "" {
			recipeIDs[name] = append(recipeIDs[name], displayID)
		}
	}
	copyIngredients := func(ingredients []registry.Ingredient) [][]int32 {
		out := make([][]int32, len(ingredients))
		for i, ingredient := range ingredients {
			out[i] = append([]int32(nil), ingredient...)
		}
		return out
	}
	// shapedDisplayIngredients 把有序配方的紧凑原料表展开为 Width×Height 的
	// 行优先网格。客户端的 ShapedCraftingRecipeDisplay 构造函数强制要求
	// ingredients 数量等于 width*height（空格以 empty 显示占位），否则
	// Recipe Book Add 整个数据包在客户端解码失败并断开连接。
	shapedDisplayIngredients := func(recipe registry.ShapedRecipe) [][]int32 {
		out := make([][]int32, len(recipe.Cells)) // 生成数据保证 len(Cells) == Width*Height
		for cell, ref := range recipe.Cells {
			if ref >= 0 {
				out[cell] = append([]int32(nil), recipe.Ingredients[ref]...)
			}
		}
		return out
	}

	// shapedRequirements 展开有序配方的每个原料格（含重复原料），供客户端
	// StackedItemContents 计算“是否可合成”。
	shapedRequirements := func(recipe registry.ShapedRecipe) [][]int32 {
		out := make([][]int32, 0, len(recipe.Cells))
		for _, ref := range recipe.Cells {
			if ref >= 0 {
				out = append(out, append([]int32(nil), recipe.Ingredients[ref]...))
			}
		}
		return out
	}
	smithingRequirements := func(recipe registry.SmithingTransformRecipe) [][]int32 {
		out := make([][]int32, 0, 3)
		for _, ingredient := range [][]int32{recipe.Template, recipe.Base, recipe.Addition} {
			if len(ingredient) > 0 {
				out = append(out, append([]int32(nil), ingredient...))
			}
		}
		return out
	}

	for i, recipe := range registry.ShapedRecipes {
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplayCraftingShaped,
			Width:           recipe.Width,
			Height:          recipe.Height,
			Ingredients:     shapedDisplayIngredients(recipe),
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: craftingTable,
		}, protocol.RecipeCategoryCraftingMisc, bookRecipe{kind: bookShaped, index: int32(i)}, shapedRequirements(recipe), recipe.Name)
	}
	for i, recipe := range registry.ShapelessRecipes {
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplayCraftingShapeless,
			Ingredients:     copyIngredients(recipe.Ingredients),
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: craftingTable,
		}, protocol.RecipeCategoryCraftingMisc, bookRecipe{kind: bookShapeless, index: int32(i)}, copyIngredients(recipe.Ingredients), recipe.Name)
	}
	cookingKinds := map[registry.CookingKind]struct {
		kind      bookRecipeKind
		category  int32
		stationID int32
	}{
		registry.CookingSmelting: {bookSmelting, protocol.RecipeCategoryFurnaceMisc, furnaceItem},
		registry.CookingBlasting: {bookBlasting, protocol.RecipeCategoryBlastFurnaceMisc, blastFurnaceItem},
		registry.CookingSmoking:  {bookSmoking, protocol.RecipeCategorySmokerFood, smokerItem},
		registry.CookingCampfire: {bookCampfire, protocol.RecipeCategoryCampfire, 0},
	}
	for i, recipe := range registry.CookingRecipes {
		meta, ok := cookingKinds[recipe.Kind]
		if !ok {
			continue
		}
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplayFurnace,
			Ingredients:     [][]int32{append([]int32(nil), recipe.Ingredient...)},
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: meta.stationID,
			Duration:        recipe.CookTime,
			Experience:      float32(recipe.Experience),
		}, meta.category, bookRecipe{kind: meta.kind, index: int32(i)}, [][]int32{append([]int32(nil), recipe.Ingredient...)}, recipe.Name)
	}
	for i, recipe := range registry.SmithingTransformRecipes {
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplaySmithing,
			Template:        append([]int32(nil), recipe.Template...),
			Base:            append([]int32(nil), recipe.Base...),
			Addition:        append([]int32(nil), recipe.Addition...),
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: smithingTable,
		}, protocol.RecipeCategorySmithing, bookRecipe{kind: bookSmithing, index: int32(i)}, smithingRequirements(recipe), recipe.Name)
	}

	// 切石机配方也进入配方书；Place Recipe 会放入输入并选中对应配方。
	for i, recipe := range registry.StonecuttingRecipes {
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplayStonecutter,
			Ingredients:     [][]int32{append([]int32(nil), recipe.Ingredient...)},
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: stonecutterItem,
		}, protocol.RecipeCategoryStonecutter, bookRecipe{kind: bookStonecutter, index: int32(i)},
			[][]int32{append([]int32(nil), recipe.Ingredient...)}, recipe.Name)
	}
	// 锻造纹饰：模板/基底/添加物→基底副本；显示产物使用基底集合的第一个物品。
	for i, recipe := range registry.SmithingTrimRecipes {
		resultItem := int32(0)
		if len(recipe.Base) > 0 {
			resultItem = recipe.Base[0]
		}
		if resultItem == 0 {
			continue
		}
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplaySmithing,
			Template:        append([]int32(nil), recipe.Template...),
			Base:            append([]int32(nil), recipe.Base...),
			Addition:        append([]int32(nil), recipe.Addition...),
			ResultItem:      resultItem,
			ResultCount:     1,
			CraftingStation: smithingTable,
		}, protocol.RecipeCategorySmithing, bookRecipe{kind: bookSmithingTrim, index: int32(i)},
			[][]int32{append([]int32(nil), recipe.Template...), append([]int32(nil), recipe.Base...), append([]int32(nil), recipe.Addition...)}, recipe.Name)
	}

	// 追加数据包自定义配方（data/<ns>/recipe/*.json），使其同步至客户端配方书与 /recipe。
	for i, recipe := range customShaped {
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplayCraftingShaped,
			Width:           recipe.Width,
			Height:          recipe.Height,
			Ingredients:     shapedDisplayIngredients(recipe),
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: craftingTable,
		}, protocol.RecipeCategoryCraftingMisc, bookRecipe{kind: bookShaped, index: int32(len(registry.ShapedRecipes) + i)}, shapedRequirements(recipe), recipe.Name)
	}
	for i, recipe := range customShapeless {
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplayCraftingShapeless,
			Ingredients:     copyIngredients(recipe.Ingredients),
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: craftingTable,
		}, protocol.RecipeCategoryCraftingMisc, bookRecipe{kind: bookShapeless, index: int32(len(registry.ShapelessRecipes) + i)}, copyIngredients(recipe.Ingredients), recipe.Name)
	}
	for i, recipe := range customCooking {
		meta, ok := cookingKinds[recipe.Kind]
		if !ok {
			continue
		}
		appendAdd(protocol.RecipeDisplay{
			Type:            protocol.RecipeDisplayFurnace,
			Ingredients:     [][]int32{append([]int32(nil), recipe.Ingredient...)},
			ResultItem:      recipe.Result,
			ResultCount:     recipe.ResultCount,
			CraftingStation: meta.stationID,
			Duration:        recipe.CookTime,
			Experience:      float32(recipe.Experience),
		}, meta.category, bookRecipe{kind: meta.kind, index: int32(len(registry.CookingRecipes) + i)}, [][]int32{append([]int32(nil), recipe.Ingredient...)}, recipe.Name)
	}

	// 特殊配方（护甲染色/地图复制等）没有 recipe JSON 条目，单独追加显示。
	specialDisplays := specialBookDisplays(itemID)
	for i, entry := range specialDisplays {
		appendAdd(entry.Display, entry.Category, bookRecipe{kind: bookSpecial, index: int32(i)}, entry.Requirements, "")
	}

	stonecutter := make([]protocol.StonecutterRecipeEntry, 0, len(registry.StonecuttingRecipes))
	for _, recipe := range registry.StonecuttingRecipes {
		stonecutter = append(stonecutter, protocol.StonecutterRecipeEntry{
			Input:       append([]int32(nil), recipe.Ingredient...),
			ResultItem:  recipe.Result,
			ResultCount: recipe.ResultCount,
		})
	}

	propertySets := make([]protocol.PropertySetEntry, 0, 7)
	for _, set := range registry.PropertySets() {
		propertySets = append(propertySets, protocol.PropertySetEntry{Name: set.Name, Items: set.Items})
	}

	book := &recipeBook{
		updateRecipes:     protocol.EncodeUpdateRecipes(propertySets, stonecutter),
		addPacket:         protocol.EncodeRecipeBookAdd(addList, true),
		addItems:          addList,
		entries:           entries,
		recipeIDs:         recipeIDs,
		specialEntryCount: len(specialDisplays),
		specialTargets:    make([][][]int32, len(specialDisplays)),
	}
	for i, entry := range specialDisplays {
		book.specialTargets[i] = entry.Targets
	}
	s.recipeBookMu.Lock()
	s.recipeBook = book
	s.recipeBookMu.Unlock()
	slog.Info("配方书已构建",
		"propertySets", len(propertySets), "stonecutter", len(stonecutter), "bookEntries", len(addList), "specialEntries", len(specialDisplays))
}

// currentRecipeBook 并发安全地读取当前配方书快照（配合配方热重载写锁）。
func (s *Server) currentRecipeBook() *recipeBook {
	if s == nil {
		return nil
	}
	s.recipeBookMu.RLock()
	book := s.recipeBook
	s.recipeBookMu.RUnlock()
	return book
}

// lookupRecipe 解析 /recipe 的配方名：缺省命名空间补 minecraft，
// 返回规范化后的注册名与全部匹配的显示编号（同名配方可能有多条显示）。
// 原版 /recipe give|take 支持 "*" 表示全部配方，这里返回全部显示编号。
func (b *recipeBook) lookupRecipe(name string) (string, []int32) {
	if b == nil {
		return "", nil
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if name == "" {
		return "", nil
	}
	if name == "*" {
		ids := make([]int32, len(b.entries))
		for i := range ids {
			ids[i] = int32(i)
		}
		return "*", ids
	}
	if !strings.Contains(name, ":") {
		name = "minecraft:" + name
	}
	ids := b.recipeIDs[name]
	if len(ids) == 0 {
		return "", nil
	}
	return name, ids
}

// unlockRecipeForPlayer 向玩家发送一条配方的 Recipe Book Add（replace=false），
// 与 /recipe give 的解锁路径一致；配方名缺省命名空间补 minecraft，同名配方
// 的全部显示条目一次性下发。未注册的配方名返回 false，由调用方静默忽略
// （数据包可能引用本阶段尚未支持的配方），不会 panic。
//
// 已知限制：玩家数据模型没有配方解锁集合，进入世界时仍会一次性下发全部
// 配方（见 buildRecipeBook），因此这里只对当前会话做增量解锁。
func (s *Server) unlockRecipeForPlayer(player *session, recipeName string) bool {
	if s == nil {
		return false
	}
	book := s.currentRecipeBook()
	if player == nil || book == nil {
		return false
	}
	_, displayIDs := book.lookupRecipe(recipeName)
	if len(displayIDs) == 0 {
		return false
	}
	var entriesBuf [4]protocol.RecipeBookAddItem
	entries := entriesBuf[:0]
	if len(displayIDs) > len(entriesBuf) {
		entries = make([]protocol.RecipeBookAddItem, 0, len(displayIDs))
	}
	for _, displayID := range displayIDs {
		if displayID < 0 || int(displayID) >= len(book.addItems) {
			continue
		}
		entries = append(entries, book.addItems[displayID])
	}
	if len(entries) == 0 {
		return false
	}
	player.tryWrite(protocol.EncodeRecipeBookAdd(entries, false))
	return true
}

// handlePlaceRecipe 处理 Place Recipe（配方书点击）。
//
// 对齐原版 1.21.2+ 语义（1.21.11 ServerPlaceRecipe / AbstractCraftingMenu 字节码）；
// 打开熔炉类窗口时走 placeFurnaceRecipe 分支。
//   - 现有合成格物品必须先能全部退回背包（原版 testClearGrid），否则不执行任何操作；
//   - 原料不足（无法合成一次）时清空合成格并发送 Place Ghost Recipe，
//     客户端会把配方以“幽灵”形式显示在合成格中；
//   - 原料足够时清空合成格，再把原料放进合成格：
//     useMaxItems（Shift）→ 每格放入尽可能多的原料（最多可合成次数）；
//     否则若合成格原本已摆成该配方 → 每格再补 1 个；否则每格放 1 个。
//
// 与原版一致，本函数不自动合成：原料留在合成格，玩家自行取走产物
// （旧实现“Shift 立即全部合成并把产物塞进背包”是 1.21.2 之前的旧行为）。
// 支持合成配方（有序/无序）、crafting_special_*、熔炉类烹饪、切石机配方、
// 锻造台 smithing_transform 与 smithing_trim。
// 由会话读循环调用。
func (s *Server) handlePlaceRecipe(player *session, windowID, displayID int32, useMaxItems bool) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	book := s.currentRecipeBook()
	if book == nil || displayID < 0 || int(displayID) >= len(book.entries) {
		return
	}
	ref := book.entries[displayID]
	if windowID == player.windowID {
		if container := player.connContainer(); container != nil && container.furnace != nil {
			s.placeFurnaceRecipe(player, container, ref, useMaxItems)
			return
		}
		if player.getSmithing() != nil {
			s.placeSmithingRecipe(player, ref)
			return
		}
		if player.getStonecutter() != nil {
			s.placeStonecutterRecipe(player, ref)
			return
		}
	}
	var backing craftSlotBacking
	switch {
	case windowID == protocol.PlayerInventoryWindowID && player.getOpenCraft() == nil:
		backing = craftSlotBacking{player: player, state: player.invCraftState(), windowZero: true}
	case player.getOpenCraft() != nil && windowID == player.windowID:
		backing = craftSlotBacking{player: player, state: player.getOpenCraft()}
	default:
		return
	}
	if backing.state == nil {
		return
	}
	gridWidth := int(backing.state.width)
	gridCount := backing.gridCount()

	// 配方原料：targets[合成格下标] = 候选物品集合（空 = 该格留空）。
	var targetsBuf [9][]int32
	var targets [][]int32
	if gridCount <= len(targetsBuf) {
		targets = targetsBuf[:gridCount]
	} else {
		targets = make([][]int32, gridCount)
	}
	switch ref.kind {
	case bookShaped:
		recipe, ok := s.shapedRecipeAt(ref.index)
		if !ok || recipe.Width <= 0 || recipe.Height <= 0 ||
			int(recipe.Width) > gridWidth || int(recipe.Height) > gridWidth ||
			len(recipe.Cells) < int(recipe.Width)*int(recipe.Height) {
			return // 配方无效或放不进当前合成格
		}
		for y := 0; y < int(recipe.Height); y++ {
			for x := 0; x < int(recipe.Width); x++ {
				cell := recipe.Cells[y*int(recipe.Width)+x]
				if cell < 0 {
					continue
				}
				if int(cell) >= len(recipe.Ingredients) {
					return
				}
				targets[y*gridWidth+x] = recipe.Ingredients[cell]
			}
		}
	case bookShapeless:
		recipe, ok := s.shapelessRecipeAt(ref.index)
		if !ok || len(recipe.Ingredients) > gridCount {
			return
		}
		for i, ingredient := range recipe.Ingredients {
			targets[i] = ingredient
		}
	case bookSpecial:
		if int(ref.index) < 0 || int(ref.index) >= len(book.specialTargets) {
			return
		}
		special := book.specialTargets[ref.index]
		if len(special) > gridCount {
			return
		}
		copy(targets, special)
	default:
		return // 烹饪/锻造配方不参与放置
	}

	ranges := backing.invRanges()
	invStart, invEnd := ranges[0][0], ranges[len(ranges)-1][1]
	slotCount := backing.SlotCount()
	var workingBuf [46]item.Stack
	var working []item.Stack
	if slotCount <= len(workingBuf) {
		working = workingBuf[:slotCount]
	} else {
		working = make([]item.Stack, slotCount)
	}
	committed := false
	sendGhost := false

	// 严格按 container/craft mu -> player.inventory.mu 顺序原子完成快照、校验与写回。
	backing.state.mu.Lock()
	player.inventory.WithLock(func(invSlots *[item.InventorySlots]item.Stack) {
		for i := 0; i < gridCount; i++ {
			working[1+i] = backing.state.grid[i]
		}
		for i := 1 + gridCount; i < slotCount; i++ {
			if slot, ok := backing.invSlot(i); ok && slot >= 0 && slot < item.InventorySlots {
				working[i] = invSlots[slot]
			}
		}

		gridMatches := true
		gridMinCount := 0
		for slot := 0; slot < gridCount; slot++ {
			stack := working[1+slot]
			candidates := targets[slot]
			if len(candidates) == 0 {
				if !stack.IsEmpty() {
					gridMatches = false
				}
				continue
			}
			if stack.IsEmpty() || !itemIDIn(stack.ItemID, candidates) {
				gridMatches = false
				continue
			}
			if gridMinCount == 0 || int(stack.Count) < gridMinCount {
				gridMinCount = int(stack.Count)
			}
		}
		if !gridMatches {
			gridMinCount = 0
		}

		maxCrafts := recipeMaxCrafts(working, invStart, invEnd, gridCount, targets)
		if maxCrafts <= 0 {
			if !clearCraftGrid(working, gridCount, invStart, invEnd) {
				return
			}
			for i := 0; i < gridCount; i++ {
				backing.state.grid[i] = working[1+i]
			}
			for i := 1 + gridCount; i < slotCount; i++ {
				if slot, ok := backing.invSlot(i); ok && slot >= 0 && slot < item.InventorySlots {
					invSlots[slot] = working[i]
				}
			}
			committed = true
			sendGhost = true
			return
		}

		if !clearCraftGrid(working, gridCount, invStart, invEnd) {
			return
		}

		amount := 1
		if useMaxItems {
			amount = maxCrafts
		} else if gridMinCount > 0 {
			amount = gridMinCount + 1
		}
		for slot, candidates := range targets {
			if len(candidates) == 0 {
				continue
			}
			placeUpTo(working, invStart, invEnd, candidates, 1+slot, amount)
		}

		for i := 0; i < gridCount; i++ {
			backing.state.grid[i] = working[1+i]
		}
		for i := 1 + gridCount; i < slotCount; i++ {
			if slot, ok := backing.invSlot(i); ok && slot >= 0 && slot < item.InventorySlots {
				invSlots[slot] = working[i]
			}
		}
		committed = true
	})
	backing.state.mu.Unlock()

	if !committed {
		return
	}
	if backing.windowZero {
		_ = player.writePacket(s.inventoryContentPacketFor(player, backing))
	} else {
		s.sendCraftContent(player, backing)
	}
	if sendGhost && int(displayID) < len(book.addItems) {
		_ = player.writePacket(protocol.EncodePlaceGhostRecipe(windowID, book.addItems[displayID].Display))
	}
}

func (s *Server) shapedRecipeAt(index int32) (registry.ShapedRecipe, bool) {
	idx := int(index)
	if idx < 0 {
		return registry.ShapedRecipe{}, false
	}
	if idx < len(registry.ShapedRecipes) {
		return registry.ShapedRecipes[idx], true
	}
	customShaped, _, _ := s.customRecipeSnapshots()
	cIdx := idx - len(registry.ShapedRecipes)
	if cIdx < 0 || cIdx >= len(customShaped) {
		return registry.ShapedRecipe{}, false
	}
	return customShaped[cIdx], true
}

func (s *Server) shapelessRecipeAt(index int32) (registry.ShapelessRecipe, bool) {
	idx := int(index)
	if idx < 0 {
		return registry.ShapelessRecipe{}, false
	}
	if idx < len(registry.ShapelessRecipes) {
		return registry.ShapelessRecipes[idx], true
	}
	_, customShapeless, _ := s.customRecipeSnapshots()
	cIdx := idx - len(registry.ShapelessRecipes)
	if cIdx < 0 || cIdx >= len(customShapeless) {
		return registry.ShapelessRecipe{}, false
	}
	return customShapeless[cIdx], true
}

func (s *Server) cookingRecipeAt(index int32) (registry.CookingRecipe, bool) {
	idx := int(index)
	if idx < 0 {
		return registry.CookingRecipe{}, false
	}
	if idx < len(registry.CookingRecipes) {
		return registry.CookingRecipes[idx], true
	}
	_, _, customCooking := s.customRecipeSnapshots()
	cIdx := idx - len(registry.CookingRecipes)
	if cIdx < 0 || cIdx >= len(customCooking) {
		return registry.CookingRecipe{}, false
	}
	return customCooking[cIdx], true
}

// placeFurnaceRecipe 处理熔炉类窗口的配方书点击：只把匹配原料放入输入槽，
// 不自动添加燃料，也不改动产物槽。
func (s *Server) placeFurnaceRecipe(player *session, container *containerState, ref bookRecipe, useMaxItems bool) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) ||
		container == nil || container.furnace == nil {
		return
	}
	var recipe registry.CookingRecipe
	switch ref.kind {
	case bookSmelting, bookBlasting, bookSmoking, bookCampfire:
		var ok bool
		recipe, ok = s.cookingRecipeAt(ref.index)
		if !ok {
			return
		}
	default:
		return
	}
	if container.def == nil || container.def.CookKind != recipe.Kind {
		return
	}
	backing := furnaceSlotBacking{player: player, state: container.furnace}
	var workingBuf [39]item.Stack
	slotCount := backing.SlotCount()
	var working []item.Stack
	if slotCount <= len(workingBuf) {
		working = workingBuf[:slotCount]
	} else {
		working = make([]item.Stack, slotCount)
	}
	changed := false
	container.furnace.mu.Lock()
	player.inventory.WithLock(func(invSlots *[item.InventorySlots]item.Stack) {
		for i := 0; i < 3; i++ {
			working[i] = container.furnace.slots[i]
		}
		for i := 3; i < len(working); i++ {
			slot := furnaceInvSlot(i)
			if slot >= 0 && slot < item.InventorySlots {
				working[i] = invSlots[slot]
			}
		}
		if !working[furnaceInputSlot].IsEmpty() && !itemIDIn(working[furnaceInputSlot].ItemID, recipe.Ingredient) {
			return
		}
		amount := 1
		if useMaxItems {
			amount = 64
		}
		before := working[furnaceInputSlot]
		placeUpTo(working, 3, len(working), recipe.Ingredient, furnaceInputSlot, amount)
		if working[furnaceInputSlot].IsEmpty() {
			return
		}
		if before.ItemID == working[furnaceInputSlot].ItemID && before.Count == working[furnaceInputSlot].Count {
			return
		}
		container.furnace.slots[furnaceInputSlot] = working[furnaceInputSlot]
		container.furnace.dirty = true
		for i := 3; i < len(working); i++ {
			slot := furnaceInvSlot(i)
			if slot >= 0 && slot < item.InventorySlots {
				invSlots[slot] = working[i]
			}
		}
		changed = true
	})
	container.furnace.mu.Unlock()
	if changed {
		s.sendContainerContent(player, container)
	}
}

// placeSmithingRecipe 处理锻造台窗口的配方书点击：template/base/addition
// 三个输入槽各放 1 个匹配物品；transform/trim 都适用，不自动取走结果。
func (s *Server) placeSmithingRecipe(player *session, ref bookRecipe) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	state := player.getSmithing()
	if state == nil {
		return
	}
	var targets [3][]int32
	switch ref.kind {
	case bookSmithing:
		if ref.index < 0 || int(ref.index) >= len(registry.SmithingTransformRecipes) {
			return
		}
		recipe := registry.SmithingTransformRecipes[ref.index]
		targets = [3][]int32{recipe.Template, recipe.Base, recipe.Addition}
	case bookSmithingTrim:
		if ref.index < 0 || int(ref.index) >= len(registry.SmithingTrimRecipes) {
			return
		}
		recipe := registry.SmithingTrimRecipes[ref.index]
		targets = [3][]int32{recipe.Template, recipe.Base, recipe.Addition}
	default:
		return
	}
	backing := smithingSlotBacking{player: player, state: state}
	var workingBuf [40]item.Stack
	slotCount := backing.SlotCount()
	var working []item.Stack
	if slotCount <= len(workingBuf) {
		working = workingBuf[:slotCount]
	} else {
		working = make([]item.Stack, slotCount)
	}
	committed := false
	state.mu.Lock()
	player.inventory.WithLock(func(invSlots *[item.InventorySlots]item.Stack) {
		for i := 0; i < 3; i++ {
			working[i] = state.inputs[i]
		}
		for i := 4; i < len(working); i++ {
			slot := containerPlayerInvSlot(i - 4)
			if slot >= 0 && slot < item.InventorySlots {
				working[i] = invSlots[slot]
			}
		}
		for i := 0; i < 3; i++ {
			if !working[i].IsEmpty() && !itemIDIn(working[i].ItemID, targets[i]) {
				return
			}
		}
		for i := 0; i < 3; i++ {
			placeUpTo(working, 4, len(working), targets[i], i, 1)
		}
		for i := 0; i < 3; i++ {
			state.inputs[i] = working[i]
		}
		for i := 4; i < len(working); i++ {
			slot := containerPlayerInvSlot(i - 4)
			if slot >= 0 && slot < item.InventorySlots {
				invSlots[slot] = working[i]
			}
		}
		committed = true
	})
	state.mu.Unlock()
	if committed {
		s.sendSmithingContent(player)
	}
}

// placeStonecutterRecipe 处理切石机配方书点击：把输入放入槽位并选中配方。
func (s *Server) placeStonecutterRecipe(player *session, ref bookRecipe) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if ref.kind != bookStonecutter || ref.index < 0 || int(ref.index) >= len(registry.StonecuttingRecipes) {
		return
	}
	state := player.getStonecutter()
	if state == nil {
		return
	}
	recipe := registry.StonecuttingRecipes[ref.index]
	backing := stonecutterSlotBacking{player: player, state: state}
	var workingBuf [38]item.Stack
	slotCount := backing.SlotCount()
	var working []item.Stack
	if slotCount <= len(workingBuf) {
		working = workingBuf[:slotCount]
	} else {
		working = make([]item.Stack, slotCount)
	}
	committed := false
	var inputItemID int32
	state.mu.Lock()
	player.inventory.WithLock(func(invSlots *[item.InventorySlots]item.Stack) {
		working[stonecutterInputSlot] = state.input
		for i := 2; i < len(working); i++ {
			slot := containerPlayerInvSlot(i - 2)
			if slot >= 0 && slot < item.InventorySlots {
				working[i] = invSlots[slot]
			}
		}
		if !working[stonecutterInputSlot].IsEmpty() &&
			!itemIDIn(working[stonecutterInputSlot].ItemID, recipe.Ingredient) {
			return
		}
		placeUpTo(working, 2, len(working), recipe.Ingredient, stonecutterInputSlot, 1)
		if working[stonecutterInputSlot].IsEmpty() {
			return
		}
		for i := 2; i < len(working); i++ {
			slot := containerPlayerInvSlot(i - 2)
			if slot >= 0 && slot < item.InventorySlots {
				invSlots[slot] = working[i]
			}
		}
		if state.input.ItemID != working[stonecutterInputSlot].ItemID {
			state.selected = -1
		}
		state.input = working[stonecutterInputSlot]
		inputItemID = state.input.ItemID
		committed = true
	})
	state.mu.Unlock()
	if !committed {
		return
	}
	matches := registry.StonecuttingRecipesFor(inputItemID)
	for filtered, global := range matches {
		if global == ref.index {
			state.selectRecipe(int32(filtered))
			break
		}
	}
	s.syncStonecutterSelection(player, state)
	s.sendStonecutterContent(player)
}

// itemIDIn 报告物品 ID 是否在候选集合中。
func itemIDIn(id int32, candidates []int32) bool {
	for _, candidate := range candidates {
		if candidate == id {
			return true
		}
	}
	return false
}

// clearCraftGrid 把合成格内容退回背包（区间 [invStart, invEnd)）。
// 任一格放不下时返回 false，调用方须放弃本次操作。
func clearCraftGrid(working []item.Stack, gridCount, invStart, invEnd int) bool {
	for slot := 1; slot <= gridCount; slot++ {
		stack := working[slot]
		if stack.IsEmpty() {
			continue
		}
		// 合成格物品退回背包时不受槽位限制（原版 placeItemBackInInventory）。
		remaining := mergeIntoArea(craftSlotBacking{}, working, stack, invStart, invEnd)
		if !remaining.IsEmpty() {
			return false
		}
		working[slot] = item.Empty()
	}
	return true
}

type r1505ItemCount struct {
	id    int32
	count int
}

// recipeMaxCrafts 返回用背包（[invStart, invEnd)）与合成格现有物品最多能
// 完成多少次该配方。targets 为空（无原料格）时返回 0。
func recipeMaxCrafts(working []item.Stack, invStart, invEnd, gridCount int, targets [][]int32) int {
	hasTarget := false
	allSingle := true
	for _, candidates := range targets {
		if len(candidates) > 0 {
			hasTarget = true
			if len(candidates) != 1 {
				allSingle = false
			}
		}
	}
	if !hasTarget {
		return 0
	}
	var countsBuf [46]r1505ItemCount
	counts := countsBuf[:0]
	add := func(stack item.Stack) {
		if stack.IsEmpty() {
			return
		}
		id := stack.ItemID
		c := int(stack.Count)
		for i := range counts {
			if counts[i].id == id {
				counts[i].count += c
				return
			}
		}
		counts = append(counts, r1505ItemCount{id: id, count: c})
	}
	for _, stack := range working[invStart:invEnd] {
		add(stack)
	}
	for slot := 1; slot <= gridCount; slot++ {
		add(working[slot])
	}
	if allSingle {
		var reqBuf [9]r1505ItemCount
		reqs := reqBuf[:0]
		for _, candidates := range targets {
			if len(candidates) == 0 {
				continue
			}
			id := candidates[0]
			found := false
			for i := range reqs {
				if reqs[i].id == id {
					reqs[i].count++
					found = true
					break
				}
			}
			if !found {
				reqs = append(reqs, r1505ItemCount{id: id, count: 1})
			}
		}
		if len(reqs) == 0 {
			return 0
		}
		crafts := 4097
		for _, req := range reqs {
			avail := 0
			for i := range counts {
				if counts[i].id == req.id {
					avail = counts[i].count
					break
				}
			}
			c := avail / req.count
			if c < crafts {
				crafts = c
			}
			if crafts == 0 {
				return 0
			}
		}
		return crafts
	}
	crafts := 0
	for {
		cells := 0
		for _, candidates := range targets {
			if len(candidates) == 0 {
				continue
			}
			picked := false
			for _, id := range candidates {
				for i := range counts {
					if counts[i].id == id && counts[i].count > 0 {
						counts[i].count--
						picked = true
						break
					}
				}
				if picked {
					break
				}
			}
			if !picked {
				return crafts
			}
			cells++
		}
		if cells == 0 {
			return 0
		}
		crafts++
		if crafts > 4096 {
			return crafts
		}
	}
}

// placeUpTo 从背包区间取出至多 max 个符合候选集合的物品放入 gridSlot
// （原版 ServerPlaceRecipe.moveItemToGrid：按来源槽位逐个搬运）。
//
// 目标格尊重物品堆叠上限（原版 Slot.safeInsert），且只合并同物品同组件的
// 堆栈：候选集合可能来自标签（例如任意木板），把不同物品的数量加进已有
// 堆栈会悄无声息地转换物品。
func placeUpTo(working []item.Stack, start, end int, candidates []int32, gridSlot, max int) {
	placed := 0
	for slot := start; slot < end && placed < max; slot++ {
		stack := working[slot]
		if stack.IsEmpty() || !itemIDIn(stack.ItemID, candidates) {
			continue
		}
		current := working[gridSlot]
		var space int
		switch {
		case current.IsEmpty():
			space = int(stack.MaxStack())
		case current.SameKind(stack):
			space = int(current.MaxStack()) - int(current.Count)
		default:
			// 目标格已有候选集合中的另一种物品：不能合并，跳过该来源。
			continue
		}
		if space <= 0 {
			continue
		}
		take := min(int(stack.Count), min(max-placed, space))
		if take <= 0 {
			continue
		}
		if current.IsEmpty() {
			current = stack
			current.Count = int32(take)
		} else {
			current.Count += int32(take)
		}
		working[gridSlot] = current
		stack.Count -= int32(take)
		if stack.Count <= 0 {
			stack = item.Empty()
		}
		working[slot] = stack
		placed += take
	}
}

// writeBackCraft 把窗口快照写回合成格状态与玩家物品栏，并重新发送窗口内容。
func (s *Server) writeBackCraft(player *session, backing craftSlotBacking, working []item.Stack, gridCount int) {
	backing.state.mu.Lock()
	for i := 0; i < gridCount; i++ {
		backing.state.grid[i] = working[1+i]
	}
	backing.state.mu.Unlock()
	for i := 1 + gridCount; i < len(working); i++ {
		backing.Set(i, working[i])
	}
	// 重新发送完整窗口内容（合成格、结果槽与玩家物品栏）。
	if backing.windowZero {
		_ = player.writePacket(s.inventoryContentPacketFor(player, backing))
	} else {
		s.sendCraftContent(player, backing)
	}
}

// inventoryContentPacketFor 与 inventoryContentPacket 相同，但使用给定的
// 合成格 backing（配方书放置后刷新窗口 0 的内容）。
func (s *Server) inventoryContentPacketFor(player *session, backing craftSlotBacking) []byte {
	return r2108EncodeContainerContentPacket(protocol.PlayerInventoryWindowID, player.windowState, backing, player.getCursor())
}
