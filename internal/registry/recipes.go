//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"sort"
	"sync"
)

// 配方匹配：在给定合成格（物品 ID 网格）中查找配方，以及按容器类型查询烹饪配方。
//
// 合成格表示：grid 为 width×height 行优先的物品 ID 数组，0 表示空格。
// 有序配方支持水平镜像匹配（与原版 ShapedRecipe 一致）；小图案可在大网格中
// 任意偏移放置，网格中图案外的格子必须为空。

// PropertySet 是一个配方属性集（原版 RecipePropertySet：
// 注册键 + 物品集合）。客户端用它构造锻造台槽位过滤（smithing_*）
// 与配方书筛选（*_input）。
type PropertySet struct {
	// Name 是注册键（如 "minecraft:smithing_template"）。
	Name string
	// Items 是物品注册表 ID（升序去重；集合语义，顺序不敏感）。
	Items []int32
}

// CraftedResult 是配方匹配结果（产物物品、数量与内嵌组件）。
type CraftedResult struct {
	ItemID      int32
	Count       int32
	StewEffects []StewEffect
	// Components 是配方产物附带的通用数据组件（如 custom_name、damage、
	// repair_cost、potion_contents、dyed_color、ominous_bottle_amplifier、
	// trim、enchantments、suspicious_stew_effects）。
	Components *ResultComponents
	// TransmuteInput 是 crafting_transmute 匹配到的可染色原料物品 ID
	// （非 transmute 配方为 0）。原版 TransmuteRecipe.assemble 把输入物品的
	// 数据组件复制到结果（潜影盒内容、bundle 内容、自定义名等），调用方
	// 据此找到输入堆栈并保留这些组件。
	TransmuteInput int32
}

// MatchCrafting 在合成格中查找配方并返回产物。
// grid 为 width×height 行优先物品 ID（0 = 空格）；找不到配方时 ok 为 false。
func MatchCrafting(grid []int32, width, height int32) (result int32, count int32, ok bool) {
	crafted, ok := MatchCraftingResult(grid, width, height)
	return crafted.ItemID, crafted.Count, ok
}

// MatchCraftingResult 在合成格中查找配方并返回含组件的完整产物。
func MatchCraftingResult(grid []int32, width, height int32) (CraftedResult, bool) {
	if int32(len(grid)) != width*height {
		return CraftedResult{}, false
	}
	if r, ok := matchShaped(grid, width, height); ok {
		return CraftedResult{ItemID: r.Result, Count: r.ResultCount, StewEffects: r.StewEffects}, true
	}
	if r, ok := matchShapeless(grid, width, height); ok {
		return CraftedResult{ItemID: r.Result, Count: r.ResultCount, StewEffects: r.StewEffects}, true
	}
	if r, input, ok := matchTransmute(grid); ok {
		return CraftedResult{ItemID: r.Result, Count: r.ResultCount, TransmuteInput: input}, true
	}
	return CraftedResult{}, false
}

type shapedIndexed struct {
	recipe    ShapedRecipe
	nonZero   int
	symmetric bool
}

var (
	shapedByDims            [4][4][]shapedIndexed
	shapedOther             []ShapedRecipe
	shapelessByCount        [][]ShapelessRecipe
	cookingByKindAndItem    map[CookingKind]map[int32]CookingRecipe
	trimMaterialByItemTable []string
)

func init() {
	for _, recipe := range ShapedRecipes {
		nonZero := 0
		for _, cell := range recipe.Cells {
			if cell >= 0 {
				nonZero++
			}
		}
		symmetric := true
		for y := int32(0); y < recipe.Height && symmetric; y++ {
			for x := int32(0); x < recipe.Width/2; x++ {
				a := recipe.Cells[y*recipe.Width+x]
				b := recipe.Cells[y*recipe.Width+(recipe.Width-1-x)]
				if a != b {
					symmetric = false
					break
				}
			}
		}
		if recipe.Width >= 1 && recipe.Width <= 3 && recipe.Height >= 1 && recipe.Height <= 3 {
			shapedByDims[recipe.Height][recipe.Width] = append(shapedByDims[recipe.Height][recipe.Width], shapedIndexed{
				recipe:    recipe,
				nonZero:   nonZero,
				symmetric: symmetric,
			})
		} else {
			shapedOther = append(shapedOther, recipe)
		}
	}

	maxIng := 0
	for _, recipe := range ShapelessRecipes {
		if len(recipe.Ingredients) > maxIng {
			maxIng = len(recipe.Ingredients)
		}
	}
	shapelessByCount = make([][]ShapelessRecipe, maxIng+1)
	for _, recipe := range ShapelessRecipes {
		n := len(recipe.Ingredients)
		shapelessByCount[n] = append(shapelessByCount[n], recipe)
	}

	cookingByKindAndItem = make(map[CookingKind]map[int32]CookingRecipe)
	for _, recipe := range CookingRecipes {
		m := cookingByKindAndItem[recipe.Kind]
		if m == nil {
			m = make(map[int32]CookingRecipe)
			cookingByKindAndItem[recipe.Kind] = m
		}
		for _, id := range recipe.Ingredient {
			if id == 0 {
				continue
			}
			if _, exists := m[id]; !exists {
				m[id] = recipe
			}
		}
	}

	maxItemID := int32(-1)
	for _, id := range ItemIDs {
		if id > maxItemID {
			maxItemID = id
		}
	}
	if maxItemID >= 0 {
		trimMaterialByItemTable = make([]string, int(maxItemID)+1)
		for name, material := range TrimMaterialItems {
			id, ok := ItemIDs[name]
			if !ok || id < 0 || int(id) >= len(trimMaterialByItemTable) {
				continue
			}
			trimMaterialByItemTable[id] = material
		}
	}
}

// gridBounds 计算合成格中非空物品数量及其最小包围盒。
func gridBounds(grid []int32, width, height int32) (nonZero int, minX, minY, bw, bh int32) {
	minX, minY = width, height
	maxX, maxY := int32(-1), int32(-1)
	for y := int32(0); y < height; y++ {
		row := y * width
		for x := int32(0); x < width; x++ {
			if grid[row+x] != 0 {
				nonZero++
				if x < minX {
					minX = x
				}
				if x > maxX {
					maxX = x
				}
				if y < minY {
					minY = y
				}
				if y > maxY {
					maxY = y
				}
			}
		}
	}
	if nonZero == 0 {
		return 0, 0, 0, 0, 0
	}
	return nonZero, minX, minY, maxX - minX + 1, maxY - minY + 1
}

// matchTransmute 匹配 crafting_transmute：合成格恰好包含一个 Input 物品与
// 一个 Material 物品（顺序不限）。当前数据全是“染色 bundle/潜影盒”。
// 第二个返回值是匹配到的 Input 物品 ID（用于复制原料的数据组件）。
func matchTransmute(grid []int32) (TransmuteRecipe, int32, bool) {
	var items [2]int32
	count := 0
	for _, id := range grid {
		if id != 0 {
			if count == 2 {
				return TransmuteRecipe{}, 0, false
			}
			items[count] = id
			count++
		}
	}
	if count != 2 {
		return TransmuteRecipe{}, 0, false
	}
	for _, recipe := range TransmuteRecipes {
		if ingredientAccepts(recipe.Input, items[0]) && ingredientAccepts(recipe.Material, items[1]) {
			return recipe, items[0], true
		}
		if ingredientAccepts(recipe.Input, items[1]) && ingredientAccepts(recipe.Material, items[0]) {
			return recipe, items[1], true
		}
	}
	return TransmuteRecipe{}, 0, false
}

// MatchShapedSlice 在给定的有序配方列表中匹配合成格（含镜像与偏移放置）。
func MatchShapedSlice(recipes []ShapedRecipe, grid []int32, width, height int32) (ShapedRecipe, bool) {
	nonZero, minX, minY, bw, bh := gridBounds(grid, width, height)
	if nonZero == 0 {
		return ShapedRecipe{}, false
	}
	for _, recipe := range recipes {
		if recipe.Width != bw || recipe.Height != bh {
			continue
		}
		if shapedFitsExact(recipe, grid, width, minX, minY, false) ||
			shapedFitsExact(recipe, grid, width, minX, minY, true) {
			return recipe, true
		}
	}
	return ShapedRecipe{}, false
}

// matchShaped 尝试全部有序配方（含镜像与偏移放置）。
func matchShaped(grid []int32, width, height int32) (ShapedRecipe, bool) {
	nonZero, minX, minY, bw, bh := gridBounds(grid, width, height)
	if nonZero == 0 {
		return ShapedRecipe{}, false
	}
	if bw >= 1 && bw <= 3 && bh >= 1 && bh <= 3 {
		for _, entry := range shapedByDims[bh][bw] {
			if entry.nonZero != nonZero {
				continue
			}
			if shapedFitsExact(entry.recipe, grid, width, minX, minY, false) {
				return entry.recipe, true
			}
			if !entry.symmetric && shapedFitsExact(entry.recipe, grid, width, minX, minY, true) {
				return entry.recipe, true
			}
		}
		return ShapedRecipe{}, false
	}
	for _, recipe := range shapedOther {
		if recipe.Width != bw || recipe.Height != bh {
			continue
		}
		if shapedFitsExact(recipe, grid, width, minX, minY, false) ||
			shapedFitsExact(recipe, grid, width, minX, minY, true) {
			return recipe, true
		}
	}
	return ShapedRecipe{}, false
}

// shapedFitsExact 在已知紧密包围盒起点 (ox, oy) 处校验图案匹配；
// 调用方已保证 recipe.Width/Height 等于包围盒尺寸，因此包围盒外必然全为空。
func shapedFitsExact(recipe ShapedRecipe, grid []int32, width, ox, oy int32, mirror bool) bool {
	for y := int32(0); y < recipe.Height; y++ {
		gridRow := (oy + y) * width
		recipeRow := y * recipe.Width
		for x := int32(0); x < recipe.Width; x++ {
			px := x
			if mirror {
				px = recipe.Width - 1 - x
			}
			cell := recipe.Cells[recipeRow+px]
			gridItem := grid[gridRow+ox+x]
			if cell < 0 {
				if gridItem != 0 {
					return false
				}
				continue
			}
			if !ingredientAccepts(recipe.Ingredients[cell], gridItem) {
				return false
			}
		}
	}
	return true
}

// matchShapeless 尝试全部无序配方（多重集匹配，忽略位置与顺序）。
func matchShapeless(grid []int32, width, height int32) (ShapelessRecipe, bool) {
	var itemsBuf [9]int32
	var items []int32
	if len(grid) <= len(itemsBuf) {
		n := 0
		for _, id := range grid {
			if id != 0 {
				itemsBuf[n] = id
				n++
			}
		}
		items = itemsBuf[:n]
	} else {
		for _, id := range grid {
			if id != 0 {
				items = append(items, id)
			}
		}
	}
	if len(items) == 0 || len(items) >= len(shapelessByCount) {
		return ShapelessRecipe{}, false
	}
	for _, recipe := range shapelessByCount[len(items)] {
		if shapelessMatches(recipe, items) {
			return recipe, true
		}
	}
	return ShapelessRecipe{}, false
}

// MatchShapelessSlice 在给定的无序配方列表中匹配合成格。
func MatchShapelessSlice(recipes []ShapelessRecipe, grid []int32, width, height int32) (ShapelessRecipe, bool) {
	var itemsBuf [9]int32
	var items []int32
	if len(grid) <= len(itemsBuf) {
		n := 0
		for _, id := range grid {
			if id != 0 {
				itemsBuf[n] = id
				n++
			}
		}
		items = itemsBuf[:n]
	} else {
		for _, id := range grid {
			if id != 0 {
				items = append(items, id)
			}
		}
	}
	if len(items) == 0 {
		return ShapelessRecipe{}, false
	}
	for _, recipe := range recipes {
		if len(recipe.Ingredients) != len(items) {
			continue
		}
		if shapelessMatches(recipe, items) {
			return recipe, true
		}
	}
	return ShapelessRecipe{}, false
}

// shapelessMatches 检查物品多重集能否与原料一一配对（回溯匹配）。
func shapelessMatches(recipe ShapelessRecipe, items []int32) bool {
	if len(items) <= 64 {
		return shapelessAssignMask(recipe.Ingredients, items, 0, 0)
	}
	used := make([]bool, len(items))
	return shapelessAssignSlice(recipe.Ingredients, items, used, 0)
}

func shapelessAssignMask(ingredients []Ingredient, items []int32, used uint64, slot int) bool {
	if slot == len(ingredients) {
		return true
	}
	ing := ingredients[slot]
	for i, id := range items {
		bit := uint64(1) << uint(i)
		if used&bit != 0 || !ingredientAccepts(ing, id) {
			continue
		}
		if shapelessAssignMask(ingredients, items, used|bit, slot+1) {
			return true
		}
	}
	return false
}

func shapelessAssignSlice(ingredients []Ingredient, items []int32, used []bool, slot int) bool {
	if slot == len(ingredients) {
		return true
	}
	ing := ingredients[slot]
	for i, id := range items {
		if used[i] || !ingredientAccepts(ing, id) {
			continue
		}
		used[i] = true
		if shapelessAssignSlice(ingredients, items, used, slot+1) {
			return true
		}
		used[i] = false
	}
	return false
}

// ingredientAccepts 报告物品 ID 是否属于原料集合。
func ingredientAccepts(ingredient Ingredient, itemID int32) bool {
	if itemID == 0 {
		return false
	}
	for _, id := range ingredient {
		if id == itemID {
			return true
		}
	}
	return false
}

// ContainsItem 报告升序物品 ID 列表是否包含指定物品（二分查找；
// 用于属性集与配置驱动集合的成员检查）。
func ContainsItem(items []int32, id int32) bool {
	lo, hi := 0, len(items)
	for lo < hi {
		mid := int(uint(lo+hi) >> 1)
		if items[mid] < id {
			lo = mid + 1
		} else {
			hi = mid
		}
	}
	return lo < len(items) && items[lo] == id
}

// CookingRecipeFor 查询指定容器类型下可烹饪该物品的配方。
func CookingRecipeFor(kind CookingKind, itemID int32) (CookingRecipe, bool) {
	if itemID == 0 {
		return CookingRecipe{}, false
	}
	recipe, ok := cookingByKindAndItem[kind][itemID]
	return recipe, ok
}

// stonecuttingIndex 是输入物品 ID → 切石机配方下标（生成顺序，稳定）。
var stonecuttingIndex = func() map[int32][]int32 {
	index := make(map[int32][]int32)
	for i, recipe := range StonecuttingRecipes {
		for _, id := range recipe.Ingredient {
			index[id] = append(index[id], int32(i))
		}
	}
	return index
}()

// StonecuttingRecipesFor 返回可用于该输入物品的切石机配方下标
// （顺序与生成表一致；客户端按钮索引使用同一顺序）。
// 无可用配方时返回 nil。
func StonecuttingRecipesFor(input int32) []int32 {
	return stonecuttingIndex[input]
}

// StonecuttingRecipeAt 按下标返回切石机配方。
func StonecuttingRecipeAt(index int32) (StonecuttingRecipe, bool) {
	if index < 0 || int(index) >= len(StonecuttingRecipes) {
		return StonecuttingRecipe{}, false
	}
	return StonecuttingRecipes[index], true
}

// MatchSmithing 在模板/基底/添加物三个槽位中查找锻造升级配方
// （任一槽位为空时返回 false）。
func MatchSmithing(template, base, addition int32) (SmithingTransformRecipe, bool) {
	if template == 0 || base == 0 || addition == 0 {
		return SmithingTransformRecipe{}, false
	}
	for _, recipe := range SmithingTransformRecipes {
		if ingredientAccepts(recipe.Template, template) &&
			ingredientAccepts(recipe.Base, base) &&
			ingredientAccepts(recipe.Addition, addition) {
			return recipe, true
		}
	}
	return SmithingTransformRecipe{}, false
}

// MatchSmithingTrim 在模板/基底/添加物三个槽位中查找锻造纹饰配方
// （任一槽位为空时返回 false）。
func MatchSmithingTrim(template, base, addition int32) (SmithingTrimRecipe, bool) {
	if template == 0 || base == 0 || addition == 0 {
		return SmithingTrimRecipe{}, false
	}
	for _, recipe := range SmithingTrimRecipes {
		if ingredientAccepts(recipe.Template, template) &&
			ingredientAccepts(recipe.Base, base) &&
			ingredientAccepts(recipe.Addition, addition) {
			return recipe, true
		}
	}
	return SmithingTrimRecipe{}, false
}

// TrimMaterialForItem 返回物品的纹饰材质名（如 minecraft:gold）。
// 物品不携带 minecraft:provides_trim_material 组件时 ok 为 false
// （原版 TrimMaterials.createFromIngredient）。
func TrimMaterialForItem(itemID int32) (string, bool) {
	if itemID < 0 || int(itemID) >= len(trimMaterialByItemTable) {
		return "", false
	}
	material := trimMaterialByItemTable[itemID]
	if material == "" {
		return "", false
	}
	return material, true
}

// TrimMaterialID 返回纹饰材质的同步注册表条目 ID（客户端按 Registry Data
// 的发送顺序编号；trim 组件的 Holder 编码在其上加 1）。
func TrimMaterialID(name string) (int32, bool) {
	return SyncEntryID("minecraft:trim_material", name)
}

// TrimPatternID 返回纹饰图案的同步注册表条目 ID（同上，Holder 编码加 1）。
func TrimPatternID(name string) (int32, bool) {
	return SyncEntryID("minecraft:trim_pattern", name)
}

// unionItems 归并若干物品 ID 集合为升序去重列表。
func unionItems(groups ...Ingredient) []int32 {
	seen := make(map[int32]bool)
	var ids []int32
	for _, group := range groups {
		for _, id := range group {
			if !seen[id] {
				seen[id] = true
				ids = append(ids, id)
			}
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	return ids
}

var (
	smithingTemplateItems = sync.OnceValue(func() []int32 {
		groups := make([]Ingredient, 0, len(SmithingTransformRecipes)+len(SmithingTrimRecipes))
		for _, recipe := range SmithingTransformRecipes {
			groups = append(groups, recipe.Template)
		}
		for _, recipe := range SmithingTrimRecipes {
			groups = append(groups, recipe.Template)
		}
		return unionItems(groups...)
	})
	smithingBaseItems = sync.OnceValue(func() []int32 {
		groups := make([]Ingredient, 0, len(SmithingTransformRecipes)+len(SmithingTrimRecipes))
		for _, recipe := range SmithingTransformRecipes {
			groups = append(groups, recipe.Base)
		}
		for _, recipe := range SmithingTrimRecipes {
			groups = append(groups, recipe.Base)
		}
		return unionItems(groups...)
	})
	smithingAdditionItems = sync.OnceValue(func() []int32 {
		groups := make([]Ingredient, 0, len(SmithingTransformRecipes)+len(SmithingTrimRecipes))
		for _, recipe := range SmithingTransformRecipes {
			groups = append(groups, recipe.Addition)
		}
		for _, recipe := range SmithingTrimRecipes {
			groups = append(groups, recipe.Addition)
		}
		return unionItems(groups...)
	})
)

// SmithingTemplateItems 返回锻造台模板槽的合法物品集合
// （原版属性集 minecraft:smithing_template：全部锻造配方的模板并集）。
func SmithingTemplateItems() []int32 { return smithingTemplateItems() }

// SmithingBaseItems 返回锻造台基底槽的合法物品集合
// （原版属性集 minecraft:smithing_base）。
func SmithingBaseItems() []int32 { return smithingBaseItems() }

// SmithingAdditionItems 返回锻造台添加物槽的合法物品集合
// （原版属性集 minecraft:smithing_addition）。
func SmithingAdditionItems() []int32 { return smithingAdditionItems() }

var r1405CookingInputByKind = sync.OnceValue(func() map[CookingKind][]int32 {
	groups := make(map[CookingKind][]Ingredient, 4)
	for _, recipe := range CookingRecipes {
		groups[recipe.Kind] = append(groups[recipe.Kind], recipe.Ingredient)
	}
	out := make(map[CookingKind][]int32, len(groups))
	for kind, list := range groups {
		out[kind] = unionItems(list...)
	}
	return out
})

// CookingInputItems 返回指定烹饪容器可接受的输入物品集合
// （原版属性集 minecraft:furnace_input / blast_furnace_input /
// smoker_input / campfire_input）。
func CookingInputItems(kind CookingKind) []int32 {
	return r1405CookingInputByKind()[kind]
}

var propertySets = sync.OnceValue(func() []PropertySet {
	return []PropertySet{
		{Name: "minecraft:smithing_base", Items: SmithingBaseItems()},
		{Name: "minecraft:smithing_template", Items: SmithingTemplateItems()},
		{Name: "minecraft:smithing_addition", Items: SmithingAdditionItems()},
		{Name: "minecraft:furnace_input", Items: CookingInputItems(CookingSmelting)},
		{Name: "minecraft:blast_furnace_input", Items: CookingInputItems(CookingBlasting)},
		{Name: "minecraft:smoker_input", Items: CookingInputItems(CookingSmoking)},
		{Name: "minecraft:campfire_input", Items: CookingInputItems(CookingCampfire)},
	}
})

// PropertySets 返回原版 Update Recipes 包中的全部配方属性集：
// smithing_base/template/addition 用于客户端锻造台槽位的放入校验
// （缺失会让客户端拒绝把物品放入槽位），*_input 用于配方书筛选。
// 返回的集合为升序去重物品 ID（集合语义，顺序不敏感）。
// 调用者不得修改返回的切片内容。
func PropertySets() []PropertySet { return propertySets() }
