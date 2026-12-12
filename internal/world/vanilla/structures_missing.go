//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// 1.21.11 中剩余的自定义结构生成器。它们不依赖模板池：沙漠神殿、丛林神庙、
// 海底神殿、海底废墟和沼泽小屋在原版中也是程序化拼装；这里提供可探索的
// 结构骨架，保证结构集不再返回 nil。具体房间/机关布局仍是近似实现。

func (r *structureRuntime) procPiece(name string, x, y, z int, size [3]int, blocks []structureBlockPlacement) *structureStart {
	return &structureStart{pieces: []structurePiece{{name: name, origin: [3]int{x, y, z}, size: size, blocks: blocks}}}
}

func (r *structureRuntime) buildIgloo(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	name := "minecraft:igloo/top"
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return nil
	}
	x, z := originX*16+8, originZ*16+8
	// 原版 IglooStructure 投影到 WORLD_SURFACE_WG（StructurePiece 放在地表）。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	piece := makePiece(r, name, template, x, y, z, templateRotation(random.nextIntBounded(4)), random.nextBoolean(), "", random)
	return &structureStart{pieces: []structurePiece{piece}}
}

func (r *structureRuntime) buildWoodlandMansion(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*341873128712 + int64(originZ)*132897987541)
	// 原版 WoodlandMansionPieces 在房间网格上递归生成 1x1/1x2/2x2 房间并
	// 接入走廊、楼梯与屋顶。gmcs 只用官方 1x1 房间模板拼一个 3×3 网格：
	// 每个模板 7×8×7（1x1_b* 高 11），按 7 格间距摆放，与原版房间尺寸
	// 一致；尚未实现房间之间的门洞、走廊与楼梯。
	roomNames := []string{
		"minecraft:woodland_mansion/1x1_a1", "minecraft:woodland_mansion/1x1_a2",
		"minecraft:woodland_mansion/1x1_a3", "minecraft:woodland_mansion/1x1_a4",
		"minecraft:woodland_mansion/1x1_a5", "minecraft:woodland_mansion/1x1_as1",
		"minecraft:woodland_mansion/1x1_as2", "minecraft:woodland_mansion/1x1_as3",
		"minecraft:woodland_mansion/1x1_as4", "minecraft:woodland_mansion/1x1_b1",
		"minecraft:woodland_mansion/1x1_b2", "minecraft:woodland_mansion/1x1_b3",
		"minecraft:woodland_mansion/1x1_b4", "minecraft:woodland_mansion/1x1_b5",
	}
	x, z := originX*16+8, originZ*16+8
	// 原版 WoodlandMansionStructure 投影到 WORLD_SURFACE_WG。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	start := &structureStart{}
	const grid = 3
	const roomStride = 7
	for cellZ := 0; cellZ < grid; cellZ++ {
		for cellX := 0; cellX < grid; cellX++ {
			name := roomNames[random.nextIntBounded(len(roomNames))]
			template, err := r.data.ParsedTemplate(name)
			if err != nil || template == nil {
				return nil
			}
			rotation := templateRotation(random.nextIntBounded(4))
			roomX := x + cellX*roomStride
			roomZ := z + cellZ*roomStride
			piece := makePiece(r, name, template, roomX, y, roomZ, rotation, false, "", random)
			start.pieces = append(start.pieces, piece)
		}
	}
	return start
}

func (r *structureRuntime) buildDesertPyramid(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	x, z := originX*16+8, originZ*16+8
	// 原版 DesertPyramidStructure 投影到 WORLD_SURFACE_WG。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	const half = 10
	var blocks []structureBlockPlacement
	add := func(px, py, pz int, name string) {
		blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
	}
	for layer := 0; layer <= 5; layer++ {
		r := half - layer*2
		for dx := -r; dx <= r; dx++ {
			for dz := -r; dz <= r; dz++ {
				add(x+dx, y+layer, z+dz, "minecraft:sandstone")
			}
		}
	}
	for dy := 1; dy <= 3; dy++ {
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				add(x+dx, y+dy, z+dz, "minecraft:air")
			}
		}
	}
	entity := GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/desert_pyramid", Data: nbtCompound{"id": "minecraft:chest"}}
	blocks = append(blocks, structureBlockPlacement{pos: [3]int{x, y + 1, z}, state: SurfaceBlock{Name: "minecraft:chest"}, entity: &entity})
	_ = random
	return r.procPiece("minecraft:desert_pyramid", x-half, y, z-half, [3]int{2*half + 1, 8, 2*half + 1}, blocks)
}

func (r *structureRuntime) buildJungleTemple(seed int64, originX, originZ int, router *Router) *structureStart {
	x, z := originX*16+8, originZ*16+8
	// 原版 JungleTempleStructure 投影到 WORLD_SURFACE_WG。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	const half = 7
	var blocks []structureBlockPlacement
	add := func(px, py, pz int, name string) {
		blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
	}
	for layer := 0; layer <= 4; layer++ {
		r := half - layer
		for dx := -r; dx <= r; dx++ {
			for dz := -r; dz <= r; dz++ {
				add(x+dx, y+layer, z+dz, "minecraft:mossy_cobblestone")
			}
		}
	}
	for dy := 1; dy <= 3; dy++ {
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				add(x+dx, y+dy, z+dz, "minecraft:air")
			}
		}
	}
	entity := GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/jungle_temple", Data: nbtCompound{"id": "minecraft:chest"}}
	blocks = append(blocks, structureBlockPlacement{pos: [3]int{x, y + 1, z}, state: SurfaceBlock{Name: "minecraft:chest"}, entity: &entity})
	return r.procPiece("minecraft:jungle_temple", x-half, y, z-half, [3]int{2*half + 1, 6, 2*half + 1}, blocks)
}

func (r *structureRuntime) buildOceanMonument(seed int64, originX, originZ int, router *Router) *structureStart {
	x, z := originX*16+8, originZ*16+8
	// 原版 OceanMonumentStructure 放在海床上（OCEAN_FLOOR_WG）。
	y := r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z)
	var blocks []structureBlockPlacement
	add := func(px, py, pz int, name string) {
		blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
	}
	const half = 15
	for dx := -half; dx <= half; dx++ {
		for dz := -half; dz <= half; dz++ {
			for dy := 0; dy <= 10; dy++ {
				edge := absInt(dx) == half || absInt(dz) == half || dy == 0 || dy == 10
				if edge {
					add(x+dx, y+dy, z+dz, "minecraft:prismarine")
				}
			}
		}
	}
	for _, pos := range [][2]int{{-8, -8}, {-8, 8}, {8, -8}, {8, 8}} {
		for dy := 1; dy < 10; dy++ {
			add(x+pos[0], y+dy, z+pos[1], "minecraft:prismarine_bricks")
		}
		add(x+pos[0], y+5, z+pos[1], "minecraft:sea_lantern")
	}
	entity := GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/monument", Data: nbtCompound{"id": "minecraft:chest"}}
	blocks = append(blocks, structureBlockPlacement{pos: [3]int{x, y + 1, z}, state: SurfaceBlock{Name: "minecraft:chest"}, entity: &entity})
	return r.procPiece("minecraft:ocean_monument", x-half, y, z-half, [3]int{2*half + 1, 12, 2*half + 1}, blocks)
}

// 1.21.11 反编译 fia 的模板数组。warm 群系只有 warm_*/big_warm_*；
// cold 群系把同一下标的 brick/cracked/mossy 三层叠在同一位置，
// 分别带 integrity 0.9/0.8（large）或 0.8（small）、0.7、0.5。
var oceanRuinWarmTemplates = []string{
	"minecraft:underwater_ruin/warm_1",
	"minecraft:underwater_ruin/warm_2",
	"minecraft:underwater_ruin/warm_3",
	"minecraft:underwater_ruin/warm_4",
	"minecraft:underwater_ruin/warm_5",
	"minecraft:underwater_ruin/warm_6",
	"minecraft:underwater_ruin/warm_7",
	"minecraft:underwater_ruin/warm_8",
}

var oceanRuinWarmLargeTemplates = []string{
	"minecraft:underwater_ruin/big_warm_4",
	"minecraft:underwater_ruin/big_warm_5",
	"minecraft:underwater_ruin/big_warm_6",
	"minecraft:underwater_ruin/big_warm_7",
}

var oceanRuinColdTemplates = [3][]string{
	{
		"minecraft:underwater_ruin/brick_1",
		"minecraft:underwater_ruin/brick_2",
		"minecraft:underwater_ruin/brick_3",
		"minecraft:underwater_ruin/brick_4",
		"minecraft:underwater_ruin/brick_5",
		"minecraft:underwater_ruin/brick_6",
		"minecraft:underwater_ruin/brick_7",
		"minecraft:underwater_ruin/brick_8",
	},
	{
		"minecraft:underwater_ruin/cracked_1",
		"minecraft:underwater_ruin/cracked_2",
		"minecraft:underwater_ruin/cracked_3",
		"minecraft:underwater_ruin/cracked_4",
		"minecraft:underwater_ruin/cracked_5",
		"minecraft:underwater_ruin/cracked_6",
		"minecraft:underwater_ruin/cracked_7",
		"minecraft:underwater_ruin/cracked_8",
	},
	{
		"minecraft:underwater_ruin/mossy_1",
		"minecraft:underwater_ruin/mossy_2",
		"minecraft:underwater_ruin/mossy_3",
		"minecraft:underwater_ruin/mossy_4",
		"minecraft:underwater_ruin/mossy_5",
		"minecraft:underwater_ruin/mossy_6",
		"minecraft:underwater_ruin/mossy_7",
		"minecraft:underwater_ruin/mossy_8",
	},
}

var oceanRuinColdLargeTemplates = [3][]string{
	{
		"minecraft:underwater_ruin/big_brick_1",
		"minecraft:underwater_ruin/big_brick_2",
		"minecraft:underwater_ruin/big_brick_3",
		"minecraft:underwater_ruin/big_brick_8",
	},
	{
		"minecraft:underwater_ruin/big_cracked_1",
		"minecraft:underwater_ruin/big_cracked_2",
		"minecraft:underwater_ruin/big_cracked_3",
		"minecraft:underwater_ruin/big_cracked_8",
	},
	{
		"minecraft:underwater_ruin/big_mossy_1",
		"minecraft:underwater_ruin/big_mossy_2",
		"minecraft:underwater_ruin/big_mossy_3",
		"minecraft:underwater_ruin/big_mossy_8",
	},
}

// buildOceanRuin 保留旧入口，默认按 warm 群系生成。
func (r *structureRuntime) buildOceanRuin(seed int64, originX, originZ int, router *Router) *structureStart {
	return r.buildOceanRuinWithDefinition(structureDefinition{BiomeTemp: "warm"}, seed, originX, originZ, router)
}

// buildOceanRuinWithDefinition 复刻 OceanRuinStructure 的模板选择主流程：
//   - 起始 y 用 OCEAN_FLOOR_WG 投影（原版先生成 y=90，再由片段后处理
//     下移到海床；gmcs 在起点直接用海床高度）；
//   - large_probability 决定 big_* 模板；
//   - biome_temp=warm 放单个 warm 模板；cold 放同下标的
//     brick/cracked/mossy 三个模板片段。
//
// 已知近似：原版 cold 片段分别带 0.9/0.8、0.7、0.5 的 integrity，并且
// cluster_probability 还会在同一结构起点周围生成 4..8 个附加废墟。
// gmcs 的通用模板放置没有 integrity processor，本批只对齐模板族与
// 片段结构，不声称逐方块对齐这两项。
func (r *structureRuntime) buildOceanRuinWithDefinition(def structureDefinition, seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	rotation := templateRotation(random.nextIntBounded(4))
	large := random.nextFloat() <= def.LargeProbability
	x, z := originX*16+8, originZ*16+8
	y := r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z)
	if def.BiomeTemp == "warm" {
		templates := oceanRuinWarmTemplates
		if large {
			templates = oceanRuinWarmLargeTemplates
		}
		name := templates[random.nextIntBounded(len(templates))]
		template, err := r.data.ParsedTemplate(name)
		if err != nil || template == nil {
			return nil
		}
		piece := makePiece(r, name, template, x, y, z, rotation, false, "", random)
		return &structureStart{pieces: []structurePiece{piece}}
	}
	templates := oceanRuinColdTemplates
	if large {
		templates = oceanRuinColdLargeTemplates
	}
	index := random.nextIntBounded(len(templates[0]))
	names := [3]string{templates[0][index], templates[1][index], templates[2][index]}
	start := &structureStart{pieces: make([]structurePiece, 0, len(names))}
	for _, name := range names {
		template, err := r.data.ParsedTemplate(name)
		if err != nil || template == nil {
			return nil
		}
		start.pieces = append(start.pieces, makePiece(r, name, template, x, y, z, rotation, false, "", random))
	}
	return start
}

func (r *structureRuntime) buildSwampHut(seed int64, originX, originZ int, router *Router) *structureStart {
	x, z := originX*16+8, originZ*16+8
	// 原版 SwampHutStructure 投影到 WORLD_SURFACE_WG。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	var blocks []structureBlockPlacement
	add := func(px, py, pz int, name string) {
		blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
	}
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			add(x+dx, y, z+dz, "minecraft:spruce_planks")
			if absInt(dx) == 4 || absInt(dz) == 4 {
				for dy := 1; dy <= 3; dy++ {
					add(x+dx, y+dy, z+dz, "minecraft:spruce_planks")
				}
			}
		}
	}
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			add(x+dx, y+4, z+dz, "minecraft:spruce_planks")
		}
	}
	entity := GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/abandoned_mineshaft", Data: nbtCompound{"id": "minecraft:chest"}}
	blocks = append(blocks, structureBlockPlacement{pos: [3]int{x, y + 1, z}, state: SurfaceBlock{Name: "minecraft:chest"}, entity: &entity})
	return r.procPiece("minecraft:swamp_hut", x-4, y, z-4, [3]int{9, 6, 9}, blocks)
}
