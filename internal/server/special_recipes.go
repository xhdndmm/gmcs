//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// Cached item IDs and tag sets for special crafting recipes.
var (
	specialDecoratedPotID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:decorated_pot")
		if err != nil {
			return -1
		}
		return id
	})
	specialShieldID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:shield")
		if err != nil {
			return -1
		}
		return id
	})
	specialMapID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:map")
		if err != nil {
			return -1
		}
		return id
	})
	specialPaperID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:paper")
		if err != nil {
			return -1
		}
		return id
	})
	specialGunpowderID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:gunpowder")
		if err != nil {
			return -1
		}
		return id
	})
	specialGlowstoneDustID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:glowstone_dust")
		if err != nil {
			return -1
		}
		return id
	})
	specialDiamondID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:diamond")
		if err != nil {
			return -1
		}
		return id
	})
	specialFireworkStarID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:firework_star")
		if err != nil {
			return -1
		}
		return id
	})
	specialFireworkRocketID = sync.OnceValue(func() int32 {
		id, err := registry.ItemID("minecraft:firework_rocket")
		if err != nil {
			return -1
		}
		return id
	})
	specialDecoratedPotIngredients = sync.OnceValue(func() map[int32]struct{} {
		entries := registry.SyncTagEntries("minecraft:item", "minecraft:decorated_pot_ingredients")
		m := make(map[int32]struct{}, len(entries))
		for _, id := range entries {
			m[id] = struct{}{}
		}
		return m
	})
	specialDyeableItems = sync.OnceValue(func() map[int32]struct{} {
		entries := registry.SyncTagEntries("minecraft:item", "minecraft:dyeable")
		m := make(map[int32]struct{}, len(entries))
		for _, id := range entries {
			m[id] = struct{}{}
		}
		return m
	})
	specialBookCloningTargets = sync.OnceValue(func() map[int32]struct{} {
		entries := registry.SyncTagEntries("minecraft:item", "minecraft:book_cloning_target")
		m := make(map[int32]struct{}, len(entries))
		for _, id := range entries {
			m[id] = struct{}{}
		}
		return m
	})
	specialBannerColorByID = sync.OnceValue(func() map[int32]int32 {
		m := make(map[int32]int32, len(dyeColorNames))
		for id, dyeName := range dyeColorNames {
			short := dyeName[len("minecraft:") : len(dyeName)-len("_dye")]
			if itemID, err := registry.ItemID("minecraft:" + short + "_banner"); err == nil {
				m[itemID] = int32(id)
			}
		}
		return m
	})
	specialFireworkShapeByID = sync.OnceValue(func() map[int32]int32 {
		shapes := map[string]int32{
			"minecraft:fire_charge":           1,
			"minecraft:feather":               4,
			"minecraft:gold_nugget":           2,
			"minecraft:skeleton_skull":        3,
			"minecraft:wither_skeleton_skull": 3,
			"minecraft:player_head":           3,
			"minecraft:zombie_head":           3,
			"minecraft:creeper_head":          3,
			"minecraft:dragon_head":           3,
			"minecraft:piglin_head":           3,
		}
		m := make(map[int32]int32, len(shapes))
		for name, shape := range shapes {
			if id, err := registry.ItemID(name); err == nil {
				m[id] = shape
			}
		}
		return m
	})
)

// 原版 crafting_special_* 配方（1.21.11 反编译逐条移植）。
//
// 每个函数返回结果堆栈与“每个合成格消耗数量”（-1 表示整栈消耗），
// 以便书复制/地图复制这类一次消耗多件同类物品的配方正确扣料。
// 未覆盖的配方（数据驱动的可疑炖菜等）仍走普通有序/无序配方匹配。

// specialCraftRecipe 是一次特殊配方匹配的结果。
type specialCraftRecipe struct {
	result  item.Stack
	consume []int32 // 与合成格等长；0 = 不消耗，-1 = 整栈消耗
}

// specialCrafting 尝试全部特殊配方。返回零值表示不匹配。
func specialCrafting(grid []item.Stack) (specialCraftRecipe, bool) {
	nonEmpty := 0
	for i := range grid {
		if !grid[i].IsEmpty() {
			nonEmpty++
		}
	}
	if nonEmpty < 2 {
		return specialCraftRecipe{}, false
	}
	if nonEmpty == 4 && len(grid) == 9 {
		if recipe, ok := decoratedPotRecipe(grid); ok {
			return recipe, true
		}
	}
	if recipe, ok := armorDyeRecipe(grid); ok {
		return recipe, true
	}
	if nonEmpty == 2 {
		if recipe, ok := bannerDuplicateRecipe(grid); ok {
			return recipe, true
		}
		if recipe, ok := shieldDecorationRecipe(grid); ok {
			return recipe, true
		}
	}
	if recipe, ok := bookCloningRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := mapCloningRecipe(grid); ok {
		return recipe, true
	}
	if nonEmpty == 9 && len(grid) == 9 {
		if recipe, ok := mapExtendingRecipe(grid); ok {
			return recipe, true
		}
	}
	if recipe, ok := fireworkRocketRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := fireworkStarFadeRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := fireworkStarRecipe(grid); ok {
		return recipe, true
	}
	return specialCraftRecipe{}, false
}

// decoratedPotRecipe 实现 crafting_special_decoratedpot（原版 DecoratedPotRecipe）：
// 3×3 十字形的四个砖/陶片 → 装饰罐，并把四个材料按 back/left/right/front
// 写入 pot_decorations 数据组件；材料消耗与原版一致。
func decoratedPotRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	if len(grid) != 9 {
		return specialCraftRecipe{}, false
	}
	if !grid[0].IsEmpty() || !grid[2].IsEmpty() || !grid[4].IsEmpty() || !grid[6].IsEmpty() || !grid[8].IsEmpty() {
		return specialCraftRecipe{}, false
	}
	ingSet := specialDecoratedPotIngredients()
	if grid[1].IsEmpty() || grid[3].IsEmpty() || grid[5].IsEmpty() || grid[7].IsEmpty() {
		return specialCraftRecipe{}, false
	}
	for _, slot := range [4]int{1, 3, 5, 7} {
		if _, ok := ingSet[grid[slot].ItemID]; !ok {
			return specialCraftRecipe{}, false
		}
	}
	potID := specialDecoratedPotID()
	if potID < 0 {
		return specialCraftRecipe{}, false
	}
	result := item.Stack{ItemID: potID, Count: 1}
	result.SetPotDecorations([]int32{
		grid[1].ItemID, // back
		grid[3].ItemID, // left
		grid[5].ItemID, // right
		grid[7].ItemID, // front
	})
	return specialCraftRecipe{result: result, consume: consumedPerSlot(grid)}, true
}

// consumedPerSlot 生成“每个非空格消耗 1 个”的消耗表。
func consumedPerSlot(grid []item.Stack) []int32 {
	consume := make([]int32, len(grid))
	for i, stack := range grid {
		if !stack.IsEmpty() {
			consume[i] = 1
		}
	}
	return consume
}

// armorDyeColors 是 DyeColor 的 textureDiffuseColor（原版 DyeColor 构造参数，
// 取自 1.21.11 反编译）。
var armorDyeColors = [16]int32{
	0xF9FFFE, 16351261, 13061821, 3847130, 16701501, 8439583, 15961002, 4673362,
	0x9D9D97, 1481884, 8991416, 3949738, 8606770, 6192150, 11546150, 0x1D1D21,
}

// armorDyeRecipe 实现 crafting_special_armordye（原版 ArmorDyeRecipe）：
// 一件可染色物品 + 任意数量染料，结果为混合后的染色副本。
func armorDyeRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	dyeableSet := specialDyeableItems()
	dyeableIdx := -1
	var dyeColorsBuf [9]int32
	dyeCount := 0
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if color, ok := dyeColorOf(stack); ok {
			if dyeCount < len(dyeColorsBuf) {
				dyeColorsBuf[dyeCount] = armorDyeColors[color]
			}
			dyeCount++
			continue
		}
		if _, ok := dyeableSet[stack.ItemID]; ok {
			if dyeableIdx >= 0 {
				return specialCraftRecipe{}, false
			}
			dyeableIdx = i
			continue
		}
		return specialCraftRecipe{}, false
	}
	if dyeableIdx < 0 || dyeCount == 0 || dyeCount > len(dyeColorsBuf) {
		return specialCraftRecipe{}, false
	}
	base := grid[dyeableIdx]
	if base.Count != 1 {
		return specialCraftRecipe{}, false
	}
	// 原版 DyedItemColor.applyDyes：对已有颜色与每份染料做
	// 分量平均 + 最亮分量归一化，再混合。
	var r, g, b, brightest, count int32
	if rgb, ok := base.DyedColor(); ok {
		cr, cg, cb := (rgb>>16)&0xFF, (rgb>>8)&0xFF, rgb&0xFF
		r, g, b = r+cr, g+cg, b+cb
		brightest += max(cr, max(cg, cb))
		count++
	}
	for _, index := range dyes {
		colorIdx := dyeColorIndex(grid[index])
		if colorIdx < 0 || int(colorIdx) >= len(armorDyeColors) {
			return specialCraftRecipe{}, false
		}
		color := armorDyeColors[colorIdx]
		cr, cg, cb := (color>>16)&0xFF, (color>>8)&0xFF, color&0xFF
		r, g, b = r+cr, g+cg, b+cb
		brightest += max(cr, max(cg, cb))
		count++
	}
	if count == 0 {
		return specialCraftRecipe{}, false
	}
	r, g, b = r/count, g/count, b/count
	average := float64(brightest) / float64(count)
	maximum := float64(max(r, max(g, b)))
	if maximum > 0 {
		r = int32(float64(r) * average / maximum)
		g = int32(float64(g) * average / maximum)
		b = int32(float64(b) * average / maximum)
	}
	result := base.WithDyedColor(r<<16 | g<<8 | b)
	return specialCraftRecipe{result: result, consume: consumedPerSlot(grid)}, true
}

// bannerItemColor 返回旗帜物品的底色（物品名决定，0–15）。
func bannerItemColor(stack item.Stack) (int32, bool) {
	if stack.IsEmpty() {
		return 0, false
	}
	color, ok := specialBannerColorByID()[stack.ItemID]
	return color, ok
}

// bannerDuplicateRecipe 实现 crafting_special_bannerduplicate：两面同底色旗帜
// （一面有图案、一面无图案）→ 带图案的旗帜（原版结果数量为 1）。
func bannerDuplicateRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	var banners [2]int
	bannerCount := 0
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if !isBannerItem(stack) {
			return specialCraftRecipe{}, false
		}
		if bannerCount >= 2 {
			return specialCraftRecipe{}, false
		}
		banners[bannerCount] = i
		bannerCount++
	}
	if bannerCount != 2 {
		return specialCraftRecipe{}, false
	}
	first, second := grid[banners[0]], grid[banners[1]]
	colorA, okA := bannerItemColor(first)
	colorB, okB := bannerItemColor(second)
	if !okA || !okB || colorA != colorB {
		return specialCraftRecipe{}, false
	}
	layersA, ok := first.BannerLayerCount()
	if !ok || layersA > loomMaxBannerLayers {
		return specialCraftRecipe{}, false
	}
	layersB, ok := second.BannerLayerCount()
	if !ok || layersB > loomMaxBannerLayers {
		return specialCraftRecipe{}, false
	}
	// 恰好一面有图案、一面无图案。
	if (layersA > 0) == (layersB > 0) {
		return specialCraftRecipe{}, false
	}
	patterned := first
	if layersB > 0 {
		patterned = second
	}
	result := patterned
	result.Count = 1
	return specialCraftRecipe{result: result, consume: consumedPerSlot(grid)}, true
}

// shieldDecorationRecipe 实现 crafting_special_shielddecoration：
// 盾牌 + 带图案旗帜 → 应用图案与底色的盾牌。
// 层数超过织布机上限（loomMaxBannerLayers）的旗帜不匹配，与旗帜复制配方
// 保持一致（近似：原版合法路径不可能得到超过 6 层的旗帜，此校验只影响
// 异常/损坏组件）。
func shieldDecorationRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	shieldID := specialShieldID()
	var shieldIndex, bannerIndex = -1, -1
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if shieldID >= 0 && stack.ItemID == shieldID {
			if shieldIndex >= 0 {
				return specialCraftRecipe{}, false
			}
			shieldIndex = i
			continue
		}
		if isBannerItem(stack) {
			if bannerIndex >= 0 {
				return specialCraftRecipe{}, false
			}
			layers, ok := stack.BannerLayerCount()
			if !ok || layers == 0 {
				return specialCraftRecipe{}, false
			}
			bannerIndex = i
			continue
		}
		return specialCraftRecipe{}, false
	}
	if shieldIndex < 0 || bannerIndex < 0 {
		return specialCraftRecipe{}, false
	}
	banner := grid[bannerIndex]
	layers, ok := banner.BannerLayers()
	if !ok || len(layers) == 0 || len(layers) > loomMaxBannerLayers {
		return specialCraftRecipe{}, false
	}
	color, ok := bannerItemColor(banner)
	if !ok {
		return specialCraftRecipe{}, false
	}
	result := grid[shieldIndex]
	result.Count = 1
	result = result.WithBannerLayers(layers).WithBaseColor(color)
	return specialCraftRecipe{result: result, consume: consumedPerSlot(grid)}, true
}

// bookCloningRecipe 实现 crafting_special_bookcloning：
// 一本成书 + N 本书与笔 → N 本代数 +1 的成书（代数 ≥ 2 不可复制）。
func bookCloningRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	targetSet := specialBookCloningTargets()
	var bookIndex = -1
	targets := int32(0)
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if _, ok := stack.WrittenBookContent(); ok {
			if bookIndex >= 0 {
				return specialCraftRecipe{}, false
			}
			bookIndex = i
			continue
		}
		if _, ok := targetSet[stack.ItemID]; ok {
			if stack.Count > math.MaxInt32-targets {
				targets = math.MaxInt32
			} else {
				targets += stack.Count
			}
			continue
		}
		return specialCraftRecipe{}, false
	}
	if bookIndex < 0 || targets < 1 {
		return specialCraftRecipe{}, false
	}
	book := grid[bookIndex]
	content, ok := book.WrittenBookContent()
	if !ok || content.Generation >= 2 {
		return specialCraftRecipe{}, false
	}
	result, ok := book.WithWrittenBookGeneration(content.Generation + 1)
	if !ok {
		return specialCraftRecipe{}, false
	}
	if max := result.MaxStack(); max > 0 && targets > max {
		targets = max
	}
	result.Count = targets
	consume := make([]int32, len(grid))
	for i, stack := range grid {
		if i == bookIndex {
			consume[i] = 1
		} else if !stack.IsEmpty() {
			consume[i] = -1 // 书与笔整栈消耗
		}
	}
	return specialCraftRecipe{result: result, consume: consume}, true
}

// mapCloningRecipe 实现 crafting_special_mapcloning：
// 一张已填充地图 + N 张空地图 → N+1 张相同地图。
func mapCloningRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	mapID := specialMapID()
	var mapIndex = -1
	emptyMaps := int32(0)
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if _, ok := stack.MapID(); ok {
			if mapIndex >= 0 {
				return specialCraftRecipe{}, false
			}
			mapIndex = i
			continue
		}
		if mapID >= 0 && stack.ItemID == mapID {
			if stack.Count > math.MaxInt32-emptyMaps {
				emptyMaps = math.MaxInt32
			} else {
				emptyMaps += stack.Count
			}
			continue
		}
		return specialCraftRecipe{}, false
	}
	if mapIndex < 0 || emptyMaps < 1 {
		return specialCraftRecipe{}, false
	}
	count := emptyMaps
	if count < math.MaxInt32 {
		count++
	}
	result := grid[mapIndex]
	if max := result.MaxStack(); max > 0 && count > max {
		count = max
	}
	result.Count = count
	consume := make([]int32, len(grid))
	for i, stack := range grid {
		if i == mapIndex {
			consume[i] = 1
		} else if !stack.IsEmpty() {
			consume[i] = -1 // 空地图整栈消耗
		}
	}
	return specialCraftRecipe{result: result, consume: consume}, true
}

// mapExtendingRecipe 实现 crafting_special_mapextending（原版 MapExtendingRecipe）：
// 3×3 中 8 张纸包围一张地图，结果地图带 SCALE 后处理标记。
// 原版还要求服务端地图数据未锁定且 scale < 4；gmcs 无地图数据。
func mapExtendingRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	if len(grid) != 9 {
		return specialCraftRecipe{}, false
	}
	paperID := specialPaperID()
	if paperID < 0 {
		return specialCraftRecipe{}, false
	}
	for i, stack := range grid {
		if i == 4 {
			continue
		}
		if stack.IsEmpty() || stack.ItemID != paperID {
			return specialCraftRecipe{}, false
		}
	}
	center := grid[4]
	if _, ok := center.MapID(); !ok {
		return specialCraftRecipe{}, false
	}
	result := center
	result.Count = 1
	return specialCraftRecipe{result: result.WithMapPostProcessing(1), consume: consumedPerSlot(grid)}, true
}

// fireworkStarRecipe 实现 crafting_special_firework_star：火药 + 染料 + 可选
// 形状材料/萤石粉（尾迹）/钻石（闪烁）→ 烟花之星。
func fireworkStarRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	gunpowderID := specialGunpowderID()
	glowstoneID := specialGlowstoneDustID()
	diamondID := specialDiamondID()
	shapeMap := specialFireworkShapeByID()
	shape := int32(0)
	hasShape := false
	trail, twinkle := false, false
	var colorsBuf [9]int32
	colorCount := 0
	hasGunpowder := false
	for _, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if gunpowderID >= 0 && stack.ItemID == gunpowderID {
			// 原版 FireworkStarRecipe 用布尔标记记录火药/形状/尾迹/闪烁材料，
			// 第二次出现同类材料直接不匹配（染料可多份）。
			if hasGunpowder {
				return specialCraftRecipe{}, false
			}
			hasGunpowder = true
			continue
		}
		if color, ok := dyeColorOf(stack); ok {
			if color < 0 || int(color) >= len(armorDyeColors) || len(colors) >= maxFireworkStarColors {
				return specialCraftRecipe{}, false
			}
			colors = append(colors, armorDyeColors[color])
			continue
		}
		if glowstoneID >= 0 && stack.ItemID == glowstoneID {
			if trail {
				return specialCraftRecipe{}, false
			}
			trail = true
			continue
		}
		if diamondID >= 0 && stack.ItemID == diamondID {
			if twinkle {
				return specialCraftRecipe{}, false
			}
			twinkle = true
			continue
		}
		if value, ok := shapeMap[stack.ItemID]; ok {
			if hasShape {
				return specialCraftRecipe{}, false
			}
			shape = value
			hasShape = true
			continue
		}
		return specialCraftRecipe{}, false
	}
	if !hasGunpowder || colorCount == 0 || colorCount > len(colorsBuf) {
		return specialCraftRecipe{}, false
	}
	starID := specialFireworkStarID()
	if starID < 0 {
		return specialCraftRecipe{}, false
	}
	colors := make([]int32, colorCount)
	copy(colors, colorsBuf[:colorCount])
	star := item.Stack{ItemID: starID, Count: 1}
	result := star.WithFireworkExplosion(item.FireworkExplosion{
		Shape: shape, Colors: colors, Trail: trail, Twinkle: twinkle,
	})
	return specialCraftRecipe{result: result, consume: consumedPerSlot(grid)}, true
}

const (
	maxFireworkStarColors = 64
	maxFireworkFadeColors = 64
)

// fireworkStarFadeRecipe 实现 crafting_special_firework_star_fade：
// 烟花之星 + 染料 → 追加淡出颜色。
func fireworkStarFadeRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	var starIndex = -1
	var fadesBuf [9]int32
	fadeCount := 0
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if color, ok := dyeColorOf(stack); ok {
			if color < 0 || int(color) >= len(armorDyeColors) {
				return specialCraftRecipe{}, false
			}
			if len(fades) < maxFireworkFadeColors {
				fades = append(fades, armorDyeColors[color])
			}
			continue
		}
		if _, ok := stack.FireworkExplosionComponent(); ok {
			if starIndex >= 0 {
				return specialCraftRecipe{}, false
			}
			starIndex = i
			continue
		}
		return specialCraftRecipe{}, false
	}
	if starIndex < 0 || fadeCount == 0 {
		return specialCraftRecipe{}, false
	}
	star := grid[starIndex]
	explosion, _ := star.FireworkExplosionComponent()
	if len(explosion.FadeColors) >= maxFireworkFadeColors {
		return specialCraftRecipe{}, false
	}
	fades := fadesBuf[:min(fadeCount, len(fadesBuf))]
	remaining := maxFireworkFadeColors - len(explosion.FadeColors)
	if len(fades) > remaining {
		fades = fades[:remaining]
	}
	explosion.FadeColors = append(explosion.FadeColors, fades...)
	result := star
	result.Count = 1
	result = result.WithFireworkExplosion(explosion)
	consume := consumedPerSlot(grid)
	consume[starIndex] = 1
	return specialCraftRecipe{result: result, consume: consume}, true
}

// fireworkRocketRecipe 实现 crafting_special_firework_rocket：
// 纸 + 1–3 火药 + 至多 7 个烟花之星 → 3 个烟花火箭。
func fireworkRocketRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	paperID := specialPaperID()
	gunpowderID := specialGunpowderID()
	paper := false
	gunpowder := int32(0)
	var explosionsBuf [7]item.FireworkExplosion
	explosionCount := 0
	for _, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		switch {
		case paperID >= 0 && stack.ItemID == paperID:
			if paper {
				return specialCraftRecipe{}, false
			}
			paper = true
		case name == "minecraft:gunpowder":
			if stack.Count <= 0 || stack.Count > 3-gunpowder {
				return specialCraftRecipe{}, false
			}
			gunpowder += stack.Count
		default:
			explosion, ok := stack.FireworkExplosionComponent()
			if !ok || explosionCount >= len(explosionsBuf) {
				return specialCraftRecipe{}, false
			}
			explosionsBuf[explosionCount] = explosion
			explosionCount++
		}
	}
	if !paper || gunpowder < 1 {
		return specialCraftRecipe{}, false
	}
	rocketID := specialFireworkRocketID()
	if rocketID < 0 {
		return specialCraftRecipe{}, false
	}
	var explosions []item.FireworkExplosion
	if explosionCount > 0 {
		explosions = make([]item.FireworkExplosion, explosionCount)
		copy(explosions, explosionsBuf[:explosionCount])
	}
	rocket := item.Stack{ItemID: rocketID, Count: 3}
	result := rocket.WithFireworks(item.FireworkRocket{Flight: gunpowder, Explosions: explosions})
	return specialCraftRecipe{result: result, consume: consumedPerSlot(grid)}, true
}
