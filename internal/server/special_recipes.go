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

type r1708SpecialItemIDTable struct {
	decoratedPot    int32
	hasDecoratedPot bool
	shield          int32
	hasShield       bool
	mapItem         int32
	hasMapItem      bool
	paper           int32
	hasPaper        bool
	gunpowder       int32
	hasGunpowder    bool
	glowstoneDust   int32
	hasGlowstone    bool
	diamond         int32
	hasDiamond      bool
	fireworkStar    int32
	hasFireworkStar bool
	fireworkRocket  int32
	hasRocket       bool
	shapeByID       map[int32]int32
	bannerColorByID map[int32]int32
}

var r1708SpecialIDs = sync.OnceValue(func() r1708SpecialItemIDTable {
	var t r1708SpecialItemIDTable
	if id, err := registry.ItemID("minecraft:decorated_pot"); err == nil {
		t.decoratedPot, t.hasDecoratedPot = id, true
	}
	if id, err := registry.ItemID("minecraft:shield"); err == nil {
		t.shield, t.hasShield = id, true
	}
	if id, err := registry.ItemID("minecraft:map"); err == nil {
		t.mapItem, t.hasMapItem = id, true
	}
	if id, err := registry.ItemID("minecraft:paper"); err == nil {
		t.paper, t.hasPaper = id, true
	}
	if id, err := registry.ItemID("minecraft:gunpowder"); err == nil {
		t.gunpowder, t.hasGunpowder = id, true
	}
	if id, err := registry.ItemID("minecraft:glowstone_dust"); err == nil {
		t.glowstoneDust, t.hasGlowstone = id, true
	}
	if id, err := registry.ItemID("minecraft:diamond"); err == nil {
		t.diamond, t.hasDiamond = id, true
	}
	if id, err := registry.ItemID("minecraft:firework_star"); err == nil {
		t.fireworkStar, t.hasFireworkStar = id, true
	}
	if id, err := registry.ItemID("minecraft:firework_rocket"); err == nil {
		t.fireworkRocket, t.hasRocket = id, true
	}
	shapes := []struct {
		name  string
		shape int32
	}{
		{"minecraft:fire_charge", 1},
		{"minecraft:feather", 4},
		{"minecraft:gold_nugget", 2},
		{"minecraft:skeleton_skull", 3},
		{"minecraft:wither_skeleton_skull", 3},
		{"minecraft:player_head", 3},
		{"minecraft:zombie_head", 3},
		{"minecraft:creeper_head", 3},
		{"minecraft:dragon_head", 3},
		{"minecraft:piglin_head", 3},
	}
	t.shapeByID = make(map[int32]int32, len(shapes))
	for _, s := range shapes {
		if id, err := registry.ItemID(s.name); err == nil {
			t.shapeByID[id] = s.shape
		}
	}
	t.bannerColorByID = make(map[int32]int32, len(dyeColorNames))
	for colorIdx, dyeName := range dyeColorNames {
		if len(dyeName) <= len("minecraft:_dye") {
			continue
		}
		short := dyeName[len("minecraft:") : len(dyeName)-len("_dye")]
		if id, err := registry.ItemID("minecraft:" + short + "_banner"); err == nil {
			t.bannerColorByID[id] = int32(colorIdx)
		}
	}
	return t
})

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
	if recipe, ok := decoratedPotRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := armorDyeRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := bannerDuplicateRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := shieldDecorationRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := bookCloningRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := mapCloningRecipe(grid); ok {
		return recipe, true
	}
	if recipe, ok := mapExtendingRecipe(grid); ok {
		return recipe, true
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
	for slot, stack := range grid {
		occupied := !stack.IsEmpty()
		wanted := slot == 1 || slot == 3 || slot == 5 || slot == 7
		if occupied != wanted {
			return specialCraftRecipe{}, false
		}
		if wanted && !registry.ItemInTag("minecraft:decorated_pot_ingredients", stack.ItemID) {
			return specialCraftRecipe{}, false
		}
	}
	ids := r1708SpecialIDs()
	if !ids.hasDecoratedPot {
		return specialCraftRecipe{}, false
	}
	result := item.Stack{ItemID: ids.decoratedPot, Count: 1}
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
	dyeableIdx := -1
	var dyesBuf [9]int
	dyes := dyesBuf[:0]
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if _, ok := dyeColorOf(stack); ok {
			dyes = append(dyes, i)
			continue
		}
		if registry.ItemInTag("minecraft:dyeable", stack.ItemID) {
			if dyeableIdx >= 0 {
				return specialCraftRecipe{}, false
			}
			dyeableIdx = i
			continue
		}
		return specialCraftRecipe{}, false
	}
	if dyeableIdx < 0 || len(dyes) == 0 {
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

// dyeColorIndex 返回染料物品的颜色 ID（调用前已确认是染料）。
func dyeColorIndex(stack item.Stack) int32 {
	color, _ := dyeColorOf(stack)
	return color
}

// bannerItemColor 返回旗帜物品的底色（物品名决定，0–15）。
func bannerItemColor(stack item.Stack) (int32, bool) {
	color, ok := r1708SpecialIDs().bannerColorByID[stack.ItemID]
	return color, ok
}

// bannerDuplicateRecipe 实现 crafting_special_bannerduplicate：两面同底色旗帜
// （一面有图案、一面无图案）→ 带图案的旗帜（原版结果数量为 1）。
func bannerDuplicateRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	firstIdx, secondIdx := -1, -1
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if _, ok := bannerItemColor(stack); !ok {
			return specialCraftRecipe{}, false
		}
		if firstIdx < 0 {
			firstIdx = i
		} else if secondIdx < 0 {
			secondIdx = i
		} else {
			return specialCraftRecipe{}, false
		}
	}
	if firstIdx < 0 || secondIdx < 0 {
		return specialCraftRecipe{}, false
	}
	first, second := grid[firstIdx], grid[secondIdx]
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
	ids := r1708SpecialIDs()
	var shieldIndex, bannerIndex = -1, -1
	for i, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if ids.hasShield && stack.ItemID == ids.shield {
			if shieldIndex >= 0 {
				return specialCraftRecipe{}, false
			}
			shieldIndex = i
			continue
		}
		if _, ok := ids.bannerColorByID[stack.ItemID]; ok {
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
		if registry.ItemInTag("minecraft:book_cloning_target", stack.ItemID) {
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
	ids := r1708SpecialIDs()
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
		if ids.hasMapItem && stack.ItemID == ids.mapItem {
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
	ids := r1708SpecialIDs()
	if !ids.hasPaper {
		return specialCraftRecipe{}, false
	}
	for i, stack := range grid {
		if i == 4 {
			continue
		}
		if stack.IsEmpty() || stack.ItemID != ids.paper {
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

// fireworkStarShape 返回额外材料对应的爆炸形状（原版 FireworkStarRecipe 映射）。
func fireworkStarShape(name string) (int32, bool) {
	switch name {
	case "minecraft:fire_charge":
		return 1, true // LARGE_BALL
	case "minecraft:feather":
		return 4, true // BURST
	case "minecraft:gold_nugget":
		return 2, true // STAR
	case "minecraft:skeleton_skull", "minecraft:wither_skeleton_skull",
		"minecraft:player_head", "minecraft:zombie_head",
		"minecraft:creeper_head", "minecraft:dragon_head", "minecraft:piglin_head":
		return 3, true // CREEPER
	}
	return 0, false
}

// fireworkStarRecipe 实现 crafting_special_firework_star：火药 + 染料 + 可选
// 形状材料/萤石粉（尾迹）/钻石（闪烁）→ 烟花之星。
func fireworkStarRecipe(grid []item.Stack) (specialCraftRecipe, bool) {
	ids := r1708SpecialIDs()
	shape := int32(0)
	hasShape := false
	trail, twinkle := false, false
	var colorsBuf [9]int32
	colors := colorsBuf[:0]
	hasGunpowder := false
	for _, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		if ids.hasGunpowder && stack.ItemID == ids.gunpowder {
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
		if ids.hasGlowstone && stack.ItemID == ids.glowstoneDust {
			if trail {
				return specialCraftRecipe{}, false
			}
			trail = true
			continue
		}
		if ids.hasDiamond && stack.ItemID == ids.diamond {
			if twinkle {
				return specialCraftRecipe{}, false
			}
			twinkle = true
			continue
		}
		if value, ok := ids.shapeByID[stack.ItemID]; ok {
			if hasShape {
				return specialCraftRecipe{}, false
			}
			shape = value
			hasShape = true
			continue
		}
		return specialCraftRecipe{}, false
	}
	if !hasGunpowder || len(colors) == 0 || !ids.hasFireworkStar {
		return specialCraftRecipe{}, false
	}
	outColors := make([]int32, len(colors))
	copy(outColors, colors)
	star := item.Stack{ItemID: ids.fireworkStar, Count: 1}
	result := star.WithFireworkExplosion(item.FireworkExplosion{
		Shape: shape, Colors: outColors, Trail: trail, Twinkle: twinkle,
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
	fades := fadesBuf[:0]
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
	if starIndex < 0 || len(fades) == 0 {
		return specialCraftRecipe{}, false
	}
	star := grid[starIndex]
	explosion, _ := star.FireworkExplosionComponent()
	if len(explosion.FadeColors) >= maxFireworkFadeColors {
		return specialCraftRecipe{}, false
	}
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
	ids := r1708SpecialIDs()
	paper := false
	gunpowder := int32(0)
	var expBuf [7]item.FireworkExplosion
	explosions := expBuf[:0]
	for _, stack := range grid {
		if stack.IsEmpty() {
			continue
		}
		switch {
		case ids.hasPaper && stack.ItemID == ids.paper:
			if paper {
				return specialCraftRecipe{}, false
			}
			paper = true
		case ids.hasGunpowder && stack.ItemID == ids.gunpowder:
			if stack.Count <= 0 || stack.Count > 3-gunpowder {
				return specialCraftRecipe{}, false
			}
			gunpowder += stack.Count
		default:
			explosion, ok := stack.FireworkExplosionComponent()
			if !ok || len(explosions) >= 7 {
				return specialCraftRecipe{}, false
			}
			explosions = append(explosions, explosion)
		}
	}
	if !paper || gunpowder < 1 || !ids.hasRocket {
		return specialCraftRecipe{}, false
	}
	var outExplosions []item.FireworkExplosion
	if len(explosions) > 0 {
		outExplosions = make([]item.FireworkExplosion, len(explosions))
		copy(outExplosions, explosions)
	}
	rocket := item.Stack{ItemID: ids.fireworkRocket, Count: 3}
	result := rocket.WithFireworks(item.FireworkRocket{Flight: gunpowder, Explosions: outExplosions})
	return specialCraftRecipe{result: result, consume: consumedPerSlot(grid)}, true
}
