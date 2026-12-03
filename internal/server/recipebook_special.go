//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/protocol"

// 特殊合成配方（crafting_special_*）在配方书中的显示条目。
//
// 1.21.11 的配方书由服务端下发“配方显示”而不是让客户端从注册表推导；
// 这些特殊配方没有数据驱动的 recipe JSON 条目，原先不会出现在配方书。
// 这里为每个已实现的特殊配方提供一条近似显示：
//   - 原料使用常见代表物品（染料列出全部 16 色；护甲/旗帜等使用白色基础物品）；
//   - 结果使用基础物品，带组件的实际结果仍由合成格结算；
//   - 点击特殊配方目前不会自动摆放原料（Place Recipe 只支持普通配方），
//     客户端仍可看到配方并手动合成。
//
// 显示数据不参与服务端匹配，纯 UI 元数据。

type specialBookDisplay struct {
	Display      protocol.RecipeDisplay
	Category     int32
	Requirements [][]int32
}

func specialBookDisplays(itemID func(string) int32) []specialBookDisplay {
	ids := func(names ...string) []int32 {
		out := make([]int32, 0, len(names))
		for _, name := range names {
			if id := itemID(name); id > 0 {
				out = append(out, id)
			}
		}
		return out
	}
	one := func(name string) []int32 { return ids(name) }
	dyes := func() []int32 {
		names := make([]string, 0, len(dyeColorNames))
		for _, name := range dyeColorNames {
			names = append(names, name)
		}
		return ids(names...)
	}
	shapeless := func(result string, count int32, ingredients ...[]int32) specialBookDisplay {
		return specialBookDisplay{
			Display: protocol.RecipeDisplay{
				Type: protocol.RecipeDisplayCraftingShapeless, Ingredients: ingredients,
				ResultItem: itemID(result), ResultCount: count,
				CraftingStation: itemID("minecraft:crafting_table"),
			},
			Category: protocol.RecipeCategoryCraftingMisc, Requirements: ingredients,
		}
	}
	shaped := func(result string, count int32, width, height int32, ingredients [][]int32) specialBookDisplay {
		return specialBookDisplay{
			Display: protocol.RecipeDisplay{
				Type: protocol.RecipeDisplayCraftingShaped, Width: width, Height: height,
				Ingredients: ingredients, ResultItem: itemID(result), ResultCount: count,
				CraftingStation: itemID("minecraft:crafting_table"),
			},
			Category: protocol.RecipeCategoryCraftingMisc, Requirements: ingredients,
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

	entries := []specialBookDisplay{
		shapeless("minecraft:leather_helmet", 1, leatherHelmet, dyes()),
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
		shapeless("minecraft:firework_star", 1, gunpowder, dyes()),
		shapeless("minecraft:firework_star", 1, fireworkStar, dyes()),
		shapeless("minecraft:firework_rocket", 3, paper, gunpowder, fireworkStar),
	}
	// 结果或必要原料缺失时跳过，避免客户端解码到 itemId=0。
	out := entries[:0]
	for _, entry := range entries {
		if entry.Display.ResultItem <= 0 {
			continue
		}
		valid := true
		for _, ingredient := range entry.Display.Ingredients {
			if len(ingredient) == 0 {
				valid = false
				break
			}
		}
		if valid {
			out = append(out, entry)
		}
	}
	return out
}
