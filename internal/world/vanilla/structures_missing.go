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

// structureTemplateBlockPosition 返回模板中第一个指定方块名的局部坐标。
// igloo/top 的 oak_trapdoor 与 igloo/middle、igloo/bottom 的 ladder 用它对齐。
func structureTemplateBlockPosition(template *structureTemplate, name string) ([3]int, bool) {
	if template == nil {
		return [3]int{}, false
	}
	for _, block := range template.Blocks {
		if block.State < 0 || block.State >= len(template.Palette) {
			continue
		}
		if template.Palette[block.State].Name == name {
			return block.Pos, true
		}
	}
	return [3]int{}, false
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
	rotation := templateRotation(random.nextIntBounded(4))
	mirror := random.nextBoolean()
	piece := makePiece(r, name, template, x, y, z, rotation, mirror, "", random)
	start := &structureStart{pieces: []structurePiece{piece}}
	// 原版 IglooPieces 用 igloo/middle（3×3×3 竖井）与 igloo/bottom
	// （7×6×9 地下室）在部分雪屋下生成密室。这里按 nextDouble() < 0.5
	// 近似“部分雪屋有地下室”，并让 middle/bottom 的 ladder 与顶部
	// oak_trapdoor 同列：middle 在 -3、bottom 在 -9，楼梯连续。
	if random.nextDouble() < 0.5 {
		middleTemplate, middleErr := r.data.ParsedTemplate("minecraft:igloo/middle")
		bottomTemplate, bottomErr := r.data.ParsedTemplate("minecraft:igloo/bottom")
		if middleErr == nil && bottomErr == nil && middleTemplate != nil && bottomTemplate != nil {
			if trapdoor, ok := structureTemplateBlockPosition(template, "minecraft:oak_trapdoor"); ok {
				trapPos := transformTemplatePos(trapdoor, template.Size, rotation, mirror)
				trapX, trapZ := x+trapPos[0], z+trapPos[2]
				middle := makePiece(r, "minecraft:igloo/middle", middleTemplate, trapX-1, y-3, trapZ-1, rotateNone, false, "", random)
				bottom := makePiece(r, "minecraft:igloo/bottom", bottomTemplate, trapX-3, y-9, trapZ-7, rotateNone, false, "", random)
				start.pieces = append(start.pieces, middle, bottom)
			}
		}
	}
	return start
}

func (r *structureRuntime) buildWoodlandMansion(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*341873128712 + int64(originZ)*132897987541)
	// 原版 WoodlandMansionPieces 在 5×5 房间网格上递归生成 1x1/1x2/2x2
	// 房间，并用 entrance/corridor_floor/1x2_*_stairs 模板补齐入口、走廊、
	// 楼梯与二/三层。gmcs 近似为：
	//   - 一层：3×3 个 8 高 1x1_a*/1x1_as* 房间；
	//   - 外圈 16 个 corridor_floor，形成 7 格宽的官方走廊平台；
	//   - 西侧外挂 1x2_c/d_stairs（7×22×15）连接二层；
	//   - 二层：3×3 个 11 高 1x1_b* 房间；
	//   - entrance（21×19×16）放在南侧，并用空气覆盖层开门洞。
	// 原版依据：模板名与尺寸来自 1.21.11 structure/woodland_mansion/*.nbt；
	// 已知近似：不含三层/屋顶，走廊只有官方 corridor_floor 地板（无墙无顶），
	// 房间布局也不是原版的递归 5×5 生成。
	groundRoomNames := []string{
		"minecraft:woodland_mansion/1x1_a1", "minecraft:woodland_mansion/1x1_a2",
		"minecraft:woodland_mansion/1x1_a3", "minecraft:woodland_mansion/1x1_a4",
		"minecraft:woodland_mansion/1x1_a5", "minecraft:woodland_mansion/1x1_as1",
		"minecraft:woodland_mansion/1x1_as2", "minecraft:woodland_mansion/1x1_as3",
		"minecraft:woodland_mansion/1x1_as4",
	}
	upperRoomNames := []string{
		"minecraft:woodland_mansion/1x1_b1", "minecraft:woodland_mansion/1x1_b2",
		"minecraft:woodland_mansion/1x1_b3", "minecraft:woodland_mansion/1x1_b4",
		"minecraft:woodland_mansion/1x1_b5",
	}
	x, z := originX*16+8, originZ*16+8
	// 原版 WoodlandMansionStructure 投影到 WORLD_SURFACE_WG。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	start := &structureStart{}
	const roomStride = 7
	const floorHeight = 8
	placeRooms := func(names []string, floorY int) bool {
		for cellZ := 0; cellZ < 3; cellZ++ {
			for cellX := 0; cellX < 3; cellX++ {
				name := names[random.nextIntBounded(len(names))]
				template, err := r.data.ParsedTemplate(name)
				if err != nil || template == nil {
					return false
				}
				rotation := templateRotation(random.nextIntBounded(4))
				piece := makePiece(r, name, template, x+cellX*roomStride, floorY, z+cellZ*roomStride,
					rotation, false, "", random)
				start.pieces = append(start.pieces, piece)
			}
		}
		return true
	}
	if !placeRooms(groundRoomNames, y) {
		return nil
	}
	corridorName := "minecraft:woodland_mansion/corridor_floor"
	corridor, err := r.data.ParsedTemplate(corridorName)
	if err != nil || corridor == nil {
		return nil
	}
	placeCorridors := func(floorY int) {
		for cellZ := 0; cellZ < 5; cellZ++ {
			for cellX := 0; cellX < 5; cellX++ {
				if cellX != 0 && cellX != 4 && cellZ != 0 && cellZ != 4 {
					continue
				}
				piece := makePiece(r, corridorName, corridor,
					x-roomStride+cellX*roomStride, floorY, z-roomStride+cellZ*roomStride,
					rotateNone, false, "", random)
				start.pieces = append(start.pieces, piece)
			}
		}
	}
	placeCorridors(y)
	stairsName := []string{
		"minecraft:woodland_mansion/1x2_c_stairs",
		"minecraft:woodland_mansion/1x2_d_stairs",
	}[random.nextIntBounded(2)]
	stairs, err := r.data.ParsedTemplate(stairsName)
	if err != nil || stairs == nil {
		return nil
	}
	// 15 格深的楼梯片段放在走廊外圈西侧（x-14..x-8），与 7 格走廊相邻，
	// 避免直接覆盖走廊格（官方模板比两个 7 格房间多 1 格）。
	start.pieces = append(start.pieces,
		makePiece(r, stairsName, stairs, x-2*roomStride, y, z-roomStride, rotateNone, false, "", random))
	entranceName := "minecraft:woodland_mansion/entrance"
	entrance, err := r.data.ParsedTemplate(entranceName)
	if err != nil || entrance == nil {
		return nil
	}
	// entrance 的局部 z=0 面与走廊南侧相接，z=15 面朝外；旋转 180° 把它
	// 放到 x..x+20、z-23..z-8，与 5×5 走廊网格的南边相邻。
	start.pieces = append(start.pieces,
		makePiece(r, entranceName, entrance, x, y, z-23, rotate180, false, "", random))
	if !placeRooms(upperRoomNames, y+floorHeight) {
		return nil
	}
	placeCorridors(y + floorHeight)
	start.pieces = append(start.pieces, woodlandMansionDoorways(x, y, z))
	return start
}

// woodlandMansionDoorways 生成一/二层房间与走廊边界的 2 高门洞。原版
// WoodlandMansionPieces.createDoor 在房间墙上开门；这里用一个 template=nil
// 的空气覆盖层近似，放在所有模板片段之后写入，保证门洞不会被墙体覆盖。
func woodlandMansionDoorways(x, y, z int) structurePiece {
	const roomStride = 7
	const floors = 2
	air := SurfaceBlock{Name: "minecraft:air"}
	blocks := make([]structureBlockPlacement, 0, floors*14*4)
	addDoor := func(px, py, pz int) {
		for dy := 1; dy <= 2; dy++ {
			blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py + dy, pz}, state: air})
		}
	}
	for floor := 0; floor < floors; floor++ {
		floorY := y + floor*8
		for cellZ := 0; cellZ < 3; cellZ++ {
			for cellX := 0; cellX < 3; cellX++ {
				roomX := x + cellX*roomStride
				roomZ := z + cellZ*roomStride
				switch cellX {
				case 0:
					// 西侧房间 -> 西侧走廊
					addDoor(roomX-1, floorY, roomZ+3)
					addDoor(roomX, floorY, roomZ+3)
				case 2:
					// 东侧房间 -> 东侧走廊
					addDoor(roomX+6, floorY, roomZ+3)
					addDoor(roomX+7, floorY, roomZ+3)
				default:
					if cellZ == 1 {
						// 中心房间 -> 东侧房间
						addDoor(roomX+6, floorY, roomZ+3)
						addDoor(roomX+7, floorY, roomZ+3)
					}
				}
				switch cellZ {
				case 0:
					// 北侧房间 -> 北侧走廊
					addDoor(roomX+3, floorY, roomZ-1)
					addDoor(roomX+3, floorY, roomZ)
				case 2:
					// 南侧房间 -> 南侧走廊
					addDoor(roomX+3, floorY, roomZ+6)
					addDoor(roomX+3, floorY, roomZ+7)
				}
			}
		}
		// 楼梯位于走廊西侧 (x-14..x-8)，在走廊西边界开一个门洞。
		addDoor(x-8, floorY, z+3)
		addDoor(x-7, floorY, z+3)
	}
	return structurePiece{
		name:   "minecraft:woodland_mansion/doorways",
		origin: [3]int{x - 2*roomStride, y + 1, z - roomStride},
		size:   [3]int{6 * roomStride, floors*8 + 2, 5 * roomStride},
		blocks: blocks,
	}
}

// buildDesertPyramid 生成沙漠神殿的近似骨架。原版 DesertPyramidPiece 有
// 21×21 四层阶梯、橙色/蓝色陶瓦纹样、中央竖井、地下宝藏室、四个箱子和
// 9 个 TNT 陷阱；这里补齐陶瓦纹样、地下宝藏室与陷阱，仍不声称逐方块
// 对齐原版的房间/楼梯细节。
func (r *structureRuntime) buildDesertPyramid(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	x, z := originX*16+8, originZ*16+8
	// 原版 DesertPyramidStructure 投影到 WORLD_SURFACE_WG。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	const half = 10
	patternOffset := random.nextIntBounded(2)
	var blocks []structureBlockPlacement
	add := func(px, py, pz int, name string) {
		blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
	}
	for layer := 0; layer <= 5; layer++ {
		radius := half - layer*2
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				name := "minecraft:sandstone"
				if layer >= 1 && (absInt(dx) == radius || absInt(dz) == radius) && (dx+dz+patternOffset)&1 == 0 {
					name = "minecraft:orange_terracotta"
				}
				if layer >= 2 && absInt(dx) == radius && absInt(dz) == radius {
					name = "minecraft:blue_terracotta"
				}
				add(x+dx, y+layer, z+dz, name)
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
	// 地下宝藏室：9×7×9 砂岩房间，四个角落各一个箱子，中央地面下埋 9 个
	// TNT，地面上方放石制压力板；中央 3×3 竖井从宝藏室通到塔基。
	chamberY := y - 11
	for dy := 0; dy <= 6; dy++ {
		for dx := -4; dx <= 4; dx++ {
			for dz := -4; dz <= 4; dz++ {
				edge := absInt(dx) == 4 || absInt(dz) == 4 || dy == 0 || dy == 6
				if edge {
					add(x+dx, chamberY+dy, z+dz, "minecraft:sandstone")
				} else {
					add(x+dx, chamberY+dy, z+dz, "minecraft:air")
				}
			}
		}
	}
	for py := chamberY + 7; py < y; py++ {
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				add(x+dx, py, z+dz, "minecraft:air")
			}
		}
	}
	for _, pos := range [][2]int{{-3, -3}, {3, -3}, {-3, 3}, {3, 3}} {
		blocks = append(blocks, desertPyramidChest(x+pos[0], chamberY+1, z+pos[1]))
	}
	for tx := -1; tx <= 1; tx++ {
		for tz := -1; tz <= 1; tz++ {
			add(x+tx, chamberY-1, z+tz, "minecraft:tnt")
		}
	}
	add(x, chamberY, z, "minecraft:stone_pressure_plate")
	add(x, y, z, "minecraft:stone_pressure_plate")
	return r.procPiece("minecraft:desert_pyramid", x-half, y, z-half, [3]int{2*half + 1, 8, 2*half + 1}, blocks)
}

// desertPyramidChest 生成沙漠神殿宝藏室的箱子。
func desertPyramidChest(x, y, z int) structureBlockPlacement {
	return structureBlockPlacement{
		pos:   [3]int{x, y, z},
		state: SurfaceBlock{Name: "minecraft:chest"},
		entity: &GeneratedBlockEntity{
			Type: "minecraft:chest", LootTable: "minecraft:chests/desert_pyramid",
			Data: nbtCompound{"id": "minecraft:chest"},
		},
	}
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

// buildOceanMonument 生成海底神殿的近似骨架。原版 OceanMonumentPieces 由
// 核心房间、四个翼房、四座塔、入口和宝藏室组成；这里保留可放置的 31×12×31
// 海晶石外壳，并补上核心房间、四个翼房、海晶灯、金块与宝藏箱。完整的
// 逐方块房间雕刻、 elder guardian 生成与海绵房仍不在本批范围内。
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
	start := r.procPiece("minecraft:ocean_monument", x-half, y, z-half,
		[3]int{2*half + 1, 12, 2*half + 1}, blocks)

	// 核心房间：9×7×9，深色海晶石地板/天花板，海晶石砖墙，四角海晶灯，
	// 8 个金块围住中央箱子。箱子使用原版 monument 战利品表。
	var coreBlocks []structureBlockPlacement
	coreAdd := func(px, py, pz int, name string) {
		coreBlocks = append(coreBlocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
	}
	coreY := y + 1
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			coreAdd(x+dx, coreY, z+dz, "minecraft:dark_prismarine")
			coreAdd(x+dx, coreY+6, z+dz, "minecraft:dark_prismarine")
			if absInt(dx) == 4 || absInt(dz) == 4 {
				for dy := 1; dy <= 5; dy++ {
					coreAdd(x+dx, coreY+dy, z+dz, "minecraft:prismarine_bricks")
				}
			}
		}
	}
	for _, pos := range [][2]int{{-4, -4}, {4, -4}, {-4, 4}, {4, 4}} {
		coreAdd(x+pos[0], coreY+3, z+pos[1], "minecraft:sea_lantern")
	}
	for _, pos := range [][2]int{{-2, 0}, {2, 0}, {0, -2}, {0, 2}, {-1, -1}, {1, -1}, {-1, 1}, {1, 1}} {
		coreAdd(x+pos[0], coreY, z+pos[1], "minecraft:gold_block")
	}
	coreBlocks = append(coreBlocks, oceanMonumentChest(x, coreY+1, z))
	start.pieces = append(start.pieces, structurePiece{
		name:   "minecraft:ocean_monument/core",
		origin: [3]int{x - 4, coreY, z - 4},
		size:   [3]int{9, 7, 9},
		blocks: coreBlocks,
	})

	// 四个翼房：每间 7×5×7，带海晶灯、湿海绵和宝藏箱；中心间距 10 格，
	// 避免覆盖核心房间墙体。
	for _, direction := range [][2]int{{1, 0}, {-1, 0}, {0, 1}, {0, -1}} {
		cx, cz := x+direction[0]*10, z+direction[1]*10
		wingY := y + 1
		var wingBlocks []structureBlockPlacement
		wingAdd := func(px, py, pz int, name string) {
			wingBlocks = append(wingBlocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
		}
		for dx := -3; dx <= 3; dx++ {
			for dz := -3; dz <= 3; dz++ {
				for dy := 0; dy <= 4; dy++ {
					edge := absInt(dx) == 3 || absInt(dz) == 3 || dy == 0 || dy == 4
					if !edge {
						continue
					}
					name := "minecraft:prismarine_bricks"
					if dy == 0 || dy == 4 {
						name = "minecraft:dark_prismarine"
					}
					wingAdd(cx+dx, wingY+dy, cz+dz, name)
				}
			}
		}
		wingAdd(cx+direction[0]*3, wingY+2, cz+direction[1]*3, "minecraft:sea_lantern")
		wingAdd(cx-2, wingY+1, cz-2, "minecraft:wet_sponge")
		wingBlocks = append(wingBlocks, oceanMonumentChest(cx, wingY+1, cz))
		start.pieces = append(start.pieces, structurePiece{
			name:   "minecraft:ocean_monument/wing",
			origin: [3]int{cx - 3, wingY, cz - 3},
			size:   [3]int{7, 5, 7},
			blocks: wingBlocks,
		})
	}
	return start
}

// oceanMonumentChest 生成海底神殿的宝藏箱片段。
func oceanMonumentChest(x, y, z int) structureBlockPlacement {
	return structureBlockPlacement{
		pos:   [3]int{x, y, z},
		state: SurfaceBlock{Name: "minecraft:chest"},
		entity: &GeneratedBlockEntity{
			Type: "minecraft:chest", LootTable: "minecraft:chests/monument",
			Data: nbtCompound{"id": "minecraft:chest"},
		},
	}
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

// oceanRuinColdIntegrity 对应 1.21.11 fia 的 RotProcessor 参数：cold 废墟
// 的 brick/cracked/mossy 三层分别用 0.9(large)/0.8(small)、0.7、0.5。
func oceanRuinColdIntegrity(large bool, layer int) float32 {
	switch layer {
	case 0:
		if large {
			return 0.9
		}
		return 0.8
	case 1:
		return 0.7
	default:
		return 0.5
	}
}

// applyOceanRuinIntegrity 把 RotProcessor 的 integrity 烘焙进模板副本。
// 原版 RotProcessor.processBlock 用 StructurePlaceSettings.getRandom(pos)，
// 即 RandomSource.create(Mth.getSeed(pos))；这里对每个模板方块的旋转后世界
// 坐标使用同一个随机种子，和废弃传送门 BlockAge 的逐位置随机流一致。
func applyOceanRuinIntegrity(template *structureTemplate, integrity float32,
	origin [3]int, rotation templateRotation, mirror bool) *structureTemplate {
	if template == nil || integrity >= 1 {
		return template
	}
	clone := cloneStructureTemplate(template)
	if clone == nil {
		return nil
	}
	for index := range clone.Blocks {
		block := &clone.Blocks[index]
		if block.State < 0 || block.State >= len(clone.Palette) {
			continue
		}
		local := transformTemplatePos(block.Pos, clone.Size, rotation, mirror)
		random := newLegacyRandom(mthGetSeed(origin[0]+local[0], origin[1]+local[1], origin[2]+local[2]))
		if random.nextFloat() > integrity {
			block.State = -1
		}
	}
	return clone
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
// cold 片段的 0.9/0.8、0.7、0.5 integrity 已按 RotProcessor 的逐位置随机流
// 烘焙进模板（见 applyOceanRuinIntegrity）。已知未实现：cluster_probability
// 仍只解析用于数据审计，尚未在同一结构起点周围生成附加废墟。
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
	for layer, name := range names {
		template, err := r.data.ParsedTemplate(name)
		if err != nil || template == nil {
			return nil
		}
		template = applyOceanRuinIntegrity(template, oceanRuinColdIntegrity(large, layer), [3]int{x, y, z}, rotation, false)
		piece := makePiece(r, name, template, x, y, z, rotation, false, "", random)
		// integrity 依赖逐位置随机流；重启后不能从模板名重建，必须物化方块。
		piece.materialized = true
		start.pieces = append(start.pieces, piece)
	}
	return start
}

// buildSwampHut 生成沼泽小屋的近似骨架。原版 SwampHutPiece 是 7×7 的
// 抬升木屋：四角栅栏腿、云杉木地板/墙、门与窗户、阶梯屋顶，以及炼药锅、
// 工作台和花盆；此前 gmcs 生成的是 9×9 平放的盒子且错误地放了矿洞箱子。
func (r *structureRuntime) buildSwampHut(seed int64, originX, originZ int, router *Router) *structureStart {
	x, z := originX*16+8, originZ*16+8
	// 原版 SwampHutStructure 投影到 WORLD_SURFACE_WG。
	y := r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	const half = 3
	floorY := y + 4
	var blocks []structureBlockPlacement
	add := func(px, py, pz int, name string) {
		blocks = append(blocks, structureBlockPlacement{pos: [3]int{px, py, pz}, state: SurfaceBlock{Name: name}})
	}
	for _, corner := range [][2]int{{-half, -half}, {half, -half}, {-half, half}, {half, half}} {
		for py := y; py < floorY; py++ {
			add(x+corner[0], py, z+corner[1], "minecraft:spruce_fence")
		}
	}
	for dx := -half; dx <= half; dx++ {
		for dz := -half; dz <= half; dz++ {
			add(x+dx, floorY, z+dz, "minecraft:spruce_planks")
		}
	}
	for dx := -half; dx <= half; dx++ {
		for dz := -half; dz <= half; dz++ {
			if absInt(dx) != half && absInt(dz) != half {
				continue
			}
			for dy := 1; dy <= 3; dy++ {
				name := "minecraft:spruce_planks"
				if dy == 2 && ((dx == -half && dz == 0) || (dx == half && dz == 0) || (dx == 0 && dz == -half)) {
					name = "minecraft:glass_pane"
				}
				if dx == 0 && dz == half && dy <= 2 {
					name = "minecraft:air"
				}
				add(x+dx, floorY+dy, z+dz, name)
			}
		}
	}
	for layer := 0; layer < 3; layer++ {
		radius := half + 1 - layer
		for dx := -radius; dx <= radius; dx++ {
			for dz := -radius; dz <= radius; dz++ {
				add(x+dx, floorY+4+layer, z+dz, "minecraft:spruce_planks")
			}
		}
	}
	add(x-1, floorY+1, z, "minecraft:crafting_table")
	add(x+1, floorY+1, z, "minecraft:cauldron")
	add(x, floorY+1, z-half+1, "minecraft:flower_pot")
	return r.procPiece("minecraft:swamp_hut", x-half, y, z-half, [3]int{7, 13, 7}, blocks)
}
