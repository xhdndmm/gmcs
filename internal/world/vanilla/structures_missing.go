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

func (r *structureRuntime) buildOceanRuin(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	x, z := originX*16+8, originZ*16+8
	// 原版 OceanRuinStructure 放在海床上（OCEAN_FLOOR_WG）。
	y := r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z)
	var blocks []structureBlockPlacement
	add := func(px, py, pz int, name string) {
		if random.nextIntBounded(4) != 0 {
			blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
		}
	}
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			add(x+dx, y, z+dz, "minecraft:stone_bricks")
			if absInt(dx) == 4 || absInt(dz) == 4 {
				add(x+dx, y+1, z+dz, "minecraft:stone_bricks")
			}
		}
	}
	entity := GeneratedBlockEntity{Type: "minecraft:chest", LootTable: "minecraft:chests/underwater_ruin_big", Data: nbtCompound{"id": "minecraft:chest"}}
	blocks = append(blocks, structureBlockPlacement{pos: [3]int{x, y + 1, z}, state: SurfaceBlock{Name: "minecraft:chest"}, entity: &entity})
	return r.procPiece("minecraft:ocean_ruin", x-4, y, z-4, [3]int{9, 3, 9}, blocks)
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
