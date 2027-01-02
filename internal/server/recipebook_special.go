//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 特殊合成配方（crafting_special_*）在配方书中的显示条目。
//
// 1.21.11 的配方书由服务端下发“配方显示”而不是让客户端从注册表推导；
// 这些特殊配方没有数据驱动的 recipe JSON 条目，原先不会出现在配方书。
// 这里为每个已实现的特殊配方提供一条近似显示：
//   - 原料使用常见代表物品（染料列出全部 16 色；护甲/旗帜等使用白色基础物品）；
//   - 结果使用基础物品，带组件的实际结果仍由合成格结算；
//   - 点击特殊配方会通过 Targets 自动摆放原料（护甲染色/旗帜类使用更宽的
//     候选物品集合），客户端仍可手动调整。
//
// 显示数据不参与服务端匹配，纯 UI 元数据。

type specialBookDisplay struct {
	Display      protocol.RecipeDisplay
	Category     int32
	Requirements [][]int32
	// Targets 是 Place Recipe 的合成格目标；通常与 Requirements 相同，
	// 护甲染色/旗帜复制等配方可使用更宽的候选物品集合。
	Targets [][]int32
}

type r1308SpecialItemScanData struct {
	damageableNames    []string
	potIngredientNames []string
	transmuteNames     []string
}

var r1308SpecialItemScan = sync.OnceValue(func() r1308SpecialItemScanData {
	var data r1308SpecialItemScanData
	for _, name := range registry.ItemNames() {
		id, err := registry.ItemID(name)
		if err != nil || id <= 0 {
			continue
		}
		if maxDamage, ok := registry.MaxDamage(id); ok && maxDamage > 0 {
			data.damageableNames = append(data.damageableNames, name)
		}
		if registry.ItemInTag("minecraft:decorated_pot_ingredients", id) {
			data.potIngredientNames = append(data.potIngredientNames, name)
		}
	}
	data.transmuteNames = make([]string, len(registry.TransmuteRecipes))
	for i, recipe := range registry.TransmuteRecipes {
		if name, ok := registry.ItemName(recipe.Result); ok {
			data.transmuteNames[i] = name
		} else {
			data.transmuteNames[i] = "minecraft:air"
		}
	}
	return data
})

var r1308LeatherArmorNames = [...]string{
	"minecraft:leather_helmet", "minecraft:leather_chestplate",
	"minecraft:leather_leggings", "minecraft:leather_boots",
}

var r1308BannerNames = [...]string{
	"minecraft:white_banner", "minecraft:orange_banner", "minecraft:magenta_banner",
	"minecraft:light_blue_banner", "minecraft:yellow_banner", "minecraft:lime_banner",
	"minecraft:pink_banner", "minecraft:gray_banner", "minecraft:light_gray_banner",
	"minecraft:cyan_banner", "minecraft:purple_banner", "minecraft:blue_banner",
	"minecraft:brown_banner", "minecraft:green_banner", "minecraft:red_banner",
	"minecraft:black_banner",
}

func r1308ResolveItemIDs(itemID func(string) int32, names []string) []int32 {
	out := make([]int32, 0, len(names))
	for _, name := range names {
		if id := itemID(name); id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func specialBookDisplays(itemID func(string) int32) []specialBookDisplay {
	var singleBuf [12]int32
	singleIdx := 0
	one := func(name string) []int32 {
		if id := itemID(name); id > 0 {
			singleBuf[singleIdx] = id
			s := singleBuf[singleIdx : singleIdx+1]
			singleIdx++
			return s
		}
		return []int32{}
	}
	craftingTableID := itemID("minecraft:crafting_table")
	shapeless := func(result string, count int32, ingredients ...[]int32) specialBookDisplay {
		return specialBookDisplay{
			Display: protocol.RecipeDisplay{
				Type: protocol.RecipeDisplayCraftingShapeless, Ingredients: ingredients,
				ResultItem: itemID(result), ResultCount: count,
				CraftingStation: craftingTableID,
			},
			Category: protocol.RecipeCategoryCraftingMisc, Requirements: ingredients,
			Targets: ingredients,
		}
	}
	shaped := func(result string, count int32, width, height int32, ingredients [][]int32) specialBookDisplay {
		// 有序显示的 Ingredients 必须保留空格占位（SlotDisplay.empty）；
		// 但 craftingRequirements 是 Ingredient 列表，客户端 Ingredient
		// 构造函数拒绝空原料集合，必须去掉空占位格。
		requirements := make([][]int32, 0, len(ingredients))
		for _, ingredient := range ingredients {
			if len(ingredient) > 0 {
				requirements = append(requirements, ingredient)
			}
		}
		return specialBookDisplay{
			Display: protocol.RecipeDisplay{
				Type: protocol.RecipeDisplayCraftingShaped, Width: width, Height: height,
				Ingredients: ingredients, ResultItem: itemID(result), ResultCount: count,
				CraftingStation: craftingTableID,
			},
			Category: protocol.RecipeCategoryCraftingMisc, Requirements: requirements,
			Targets: ingredients,
		}
	}
	leatherHelmet := one("minecraft:leather_helmet")
	banner := one("minecraft:white_banner")
	shield := one("minecraft:shield")
	writtenBook := one("minecraft:written_book")
	bookAndQuill := one("minecraft:writable_book")
	filledMap := one("minecraft:filled_map")
	emptyMap := one("minecraft:map")
	paper := one("minecraft:paper")
	gunpowder := one("minecraft:gunpowder")
	fireworkStar := one("minecraft:firework_star")
	dyeIDs := r1308ResolveItemIDs(itemID, dyeColorNames[:])
	allLeatherArmor := r1308ResolveItemIDs(itemID, r1308LeatherArmorNames[:])
	allBanners := r1308ResolveItemIDs(itemID, r1308BannerNames[:])

	scan := r1308SpecialItemScan()
	damageable := r1308ResolveItemIDs(itemID, scan.damageableNames)
	potIngredients := r1308ResolveItemIDs(itemID, scan.potIngredientNames)
	lingeringPotions := one("minecraft:lingering_potion")
	arrow := one("minecraft:arrow")
	entries := make([]specialBookDisplay, 0, 12+len(registry.TransmuteRecipes))
	entries = append(entries,
		shapeless("minecraft:leather_helmet", 1, leatherHelmet, dyeIDs),
		shapeless("minecraft:white_banner", 1, banner, banner),
		shapeless("minecraft:shield", 1, shield, banner),
		shapeless("minecraft:written_book", 1, writtenBook, bookAndQuill),
		shapeless("minecraft:filled_map", 2, filledMap, emptyMap),
		// 地图缩放：3×3 纸包围地图。
		shaped("minecraft:filled_map", 1, 3, 3, [][]int32{
			paper, paper, paper,
			paper, filledMap, paper,
			paper, paper, paper,
		}),
		shapeless("minecraft:firework_star", 1, gunpowder, dyeIDs),
		shapeless("minecraft:firework_star", 1, fireworkStar, dyeIDs),
		shapeless("minecraft:firework_rocket", 3, paper, gunpowder, fireworkStar),
	)
	if len(damageable) > 0 {
		entries = append(entries, shapeless("minecraft:iron_pickaxe", 1, damageable, damageable))
	}
	if len(arrow) > 0 && len(lingeringPotions) > 0 {
		entries = append(entries, shaped("minecraft:tipped_arrow", 8, 3, 3, [][]int32{
			arrow, arrow, arrow,
			arrow, lingeringPotions, arrow,
			arrow, arrow, arrow,
		}))
	}
	for i, recipe := range registry.TransmuteRecipes {
		if recipe.Result <= 0 {
			continue
		}
		inputs := make([]int32, len(recipe.Input))
		copy(inputs, recipe.Input)
		materials := make([]int32, len(recipe.Material))
		copy(materials, recipe.Material)
		entries = append(entries, shapeless(scan.transmuteNames[i], recipe.ResultCount, inputs, materials))
	}
	if len(potIngredients) > 0 {
		entries = append(entries, shaped("minecraft:decorated_pot", 1, 3, 3, [][]int32{
			{}, potIngredients, {},
			potIngredients, {}, potIngredients,
			{}, potIngredients, {},
		}))
	}
	// 护甲染色接受任意皮革护甲，旗帜复制/盾牌装饰接受任意颜色旗帜。
	if len(allLeatherArmor) > 0 {
		entries[0].Targets[0] = allLeatherArmor
	}
	if len(allBanners) > 0 {
		entries[1].Targets[0] = allBanners
		entries[1].Targets[1] = allBanners
		entries[2].Targets[1] = allBanners
	}
	// 结果或必要原料缺失时跳过，避免客户端解码到 itemId=0。
	out := entries[:0]
	for _, entry := range entries {
		if entry.Display.ResultItem <= 0 {
			continue
		}
		out = append(out, entry)
	}
	return out
}
