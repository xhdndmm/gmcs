//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "fmt"

// 下界要塞的轻量程序化生成器。
//
// 原版 NetherFortressPieces 由走廊、桥梁、楼梯、房间和刷怪室等模板片段
// 递归拼装；gmcs 的 fortress 没有 NBT 模板，因此这里生成一个可探索的
// 主桥 + 两侧房间：黑砖地板/墙体、围墙、火焰人刷怪笼、灵魂沙下界疣园和
// 战利品箱。它保留结构起点、方块和方块实体，可被 region 写入和保存，
// 但不等同于原版逐段随机拼装。

type fortressBuilder struct {
	blocks []structureBlockPlacement
	add    func(x, y, z int, name string)
	spawn  func(x, y, z int, entity GeneratedBlockEntity)
}

func (r *structureRuntime) buildFortress(seed int64, originX, originZ int, def structureDefinition, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*341873128712 + int64(originZ)*132897987541)
	startX := originX*16 + 8
	startZ := originZ*16 + 8
	y := r.startHeight(router, def, startX, startZ)
	if y < 32 || y > 110 {
		y = 64
	}
	length := 32 + random.nextIntBounded(17)
	width := 5
	half := width / 2
	b := &fortressBuilder{}
	b.add = func(x, y, z int, name string) {
		b.blocks = append(b.blocks, structureBlockPlacement{
			pos: [3]int{x, y, z}, state: SurfaceBlock{Name: "minecraft:" + name},
		})
	}
	b.spawn = func(x, y, z int, entity GeneratedBlockEntity) {
		b.blocks = append(b.blocks, structureBlockPlacement{
			pos: [3]int{x, y, z}, state: SurfaceBlock{Name: "minecraft:spawner"}, entity: &entity,
		})
	}
	// 主桥：沿 X 轴延伸，中央 5 格宽，两侧护栏和顶部黑砖檐。
	for x := 0; x <= length; x++ {
		for z := -half; z <= half; z++ {
			b.add(startX+x, y-1, startZ+z, "nether_bricks")
			if z == -half || z == half {
				for dy := 0; dy <= 2; dy++ {
					b.add(startX+x, y+dy, startZ+z, "nether_bricks")
				}
				if x%4 == 0 {
					b.add(startX+x, y+3, startZ+z, "nether_brick_fence")
				}
			} else {
				b.add(startX+x, y, startZ+z, "air")
				b.add(startX+x, y+1, startZ+z, "air")
				b.add(startX+x, y+2, startZ+z, "air")
			}
		}
	}
	// 每隔一段向两侧伸出小房间，带刷怪笼/下界疣/箱子。
	for _, offset := range []int{7, 19, length - 7} {
		x := startX + offset
		side := 1
		if random.nextBoolean() {
			side = -1
		}
		roomZ := startZ + side*(half+4)
		for dx := -2; dx <= 2; dx++ {
			for dz := -2; dz <= 2; dz++ {
				b.add(x+dx, y-1, roomZ+dz, "nether_bricks")
				b.add(x+dx, y, roomZ+dz, "air")
				b.add(x+dx, y+1, roomZ+dz, "air")
				if absInt(dx) == 2 || absInt(dz) == 2 {
					b.add(x+dx, y+2, roomZ+dz, "nether_bricks")
				}
			}
		}
		b.add(x, y, roomZ, "nether_brick_fence")
		b.add(x, y+1, roomZ, "air")
		if offset == 19 {
			b.spawn(x, y, roomZ, GeneratedBlockEntity{
				Type: "minecraft:spawner", SpawnerEntity: "minecraft:blaze",
				SpawnerDelay: 20, SpawnerMinDelay: 200, SpawnerMaxDelay: 800,
			})
			for dx := -1; dx <= 1; dx++ {
				b.add(x+dx, y-1, roomZ+1, "soul_sand")
				b.add(x+dx, y, roomZ+1, "nether_wart")
			}
		} else {
			b.add(x, y, roomZ, "chest")
			// 结构战利品表由容器打开时解析；下界桥箱使用官方表。
			b.blocks[len(b.blocks)-1].entity = &GeneratedBlockEntity{
				Type: "minecraft:chest", LootTable: "minecraft:chests/nether_bridge",
			}
		}
	}
	// 中央大厅：两层黑砖与四角柱，提供可识别的要塞地标。
	centerX := startX + length/2
	for dx := -4; dx <= 4; dx++ {
		for dz := -4; dz <= 4; dz++ {
			b.add(centerX+dx, y-1, startZ+dz, "nether_bricks")
			if absInt(dx) == 4 || absInt(dz) == 4 {
				for dy := 0; dy <= 4; dy++ {
					b.add(centerX+dx, y+dy, startZ+dz, "nether_bricks")
				}
			}
		}
	}
	for _, corner := range [][2]int{{-4, -4}, {-4, 4}, {4, -4}, {4, 4}} {
		b.add(centerX+corner[0], y+5, startZ+corner[1], "nether_brick_fence")
	}
	piece := structurePiece{
		name:   "minecraft:fortress",
		origin: [3]int{startX - 5, y - 1, startZ - half - 6},
		size:   [3]int{length + 11, 8, width + 13},
		blocks: b.blocks,
	}
	return &structureStart{pieces: []structurePiece{piece}}
}

// buildNetherFossil 使用官方 nether_fossils/fossil_1..14 模板生成下界化石。
// 原版 NetherFossilStructure 的起点高度是 32 到世界顶部的均匀分布；这里
// 固定在 64 附近，交由模板本身在地形中形成化石。
func (r *structureRuntime) buildNetherFossil(seed int64, originX, originZ int) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*17 + int64(originZ)*31)
	name := fmt.Sprintf("minecraft:nether_fossils/fossil_%d", 1+random.nextIntBounded(14))
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return nil
	}
	rotation := templateRotation(random.nextIntBounded(4))
	mirror := random.nextBoolean()
	x := originX*16 + 8
	z := originZ*16 + 8
	y := 64
	piece := makePiece(r, name, template, x, y, z, rotation, mirror, "", random)
	return &structureStart{pieces: []structurePiece{piece}}
}

// buildRuinedPortal 使用官方 ruined_portal/*.nbt 模板生成废弃传送门。
// 原版会根据 setup 选择地下/地表、巨型/普通、黑石替换和藤蔓等变体；
// 这里使用模板本身，并固定在地表高度附近，确保结构、框架和战利品箱可见。
func (r *structureRuntime) buildRuinedPortal(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*341873128712 + int64(originZ)*132897987541)
	name := "minecraft:ruined_portal/portal_1"
	if random.nextIntBounded(5) == 0 {
		name = fmt.Sprintf("minecraft:ruined_portal/giant_portal_%d", 1+random.nextIntBounded(3))
	} else {
		name = fmt.Sprintf("minecraft:ruined_portal/portal_%d", 1+random.nextIntBounded(10))
	}
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return nil
	}
	x := originX*16 + 8
	z := originZ*16 + 8
	// 主世界的废弃传送门原版投影到 WORLD_SURFACE_WG；下界变体继续使用
	// 固定高度（下界表面高度图包含基岩顶盖，直接投影会落到天花板）。
	y := 64
	if router.setting.Name != "minecraft:nether" {
		y = r.projectStartHeight(router, "WORLD_SURFACE_WG", x, z)
	}
	rotation := templateRotation(random.nextIntBounded(4))
	mirror := random.nextBoolean()
	piece := makePiece(r, name, template, x, y, z, rotation, mirror, "", random)
	return &structureStart{pieces: []structurePiece{piece}}
}

// buildBuriedTreasure 在沙滩地下放置一个带官方 buried_treasure 战利品的箱子。
// 原版 BuriedTreasureStructure 只是一个单方块结构，没有模板拼装。
func (r *structureRuntime) buildBuriedTreasure(seed int64, originX, originZ int, router *Router) *structureStart {
	x := originX*16 + 8
	z := originZ*16 + 8
	// 原版 BuriedTreasureStructure 埋在海床下的沙层里（OCEAN_FLOOR_WG - 3）。
	y := r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z) - 3
	entity := GeneratedBlockEntity{
		Type: "minecraft:chest", LootTable: "minecraft:chests/buried_treasure",
		Data: nbtCompound{"id": "minecraft:chest"},
	}
	piece := structurePiece{
		name:   "minecraft:buried_treasure",
		origin: [3]int{x, y, z},
		size:   [3]int{1, 1, 1},
		blocks: []structureBlockPlacement{{pos: [3]int{x, y, z}, state: SurfaceBlock{Name: "minecraft:chest"}, entity: &entity}},
	}
	return &structureStart{pieces: []structurePiece{piece}}
}

// buildShipwreck 使用官方 shipwreck/* 模板生成沉船。原版根据群系/是否搁浅
// 选择完整/半截、正立/侧翻/倒置模板；这里优先使用完整模板并随机旋转。
func (r *structureRuntime) buildShipwreck(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(seed + int64(originX)*341873128712 + int64(originZ)*132897987541)
	candidates := []string{
		"minecraft:shipwreck/rightsideup_full",
		"minecraft:shipwreck/upsidedown_full",
		"minecraft:shipwreck/sideways_full",
		"minecraft:shipwreck/with_mast",
	}
	name := candidates[random.nextIntBounded(len(candidates))]
	template, err := r.data.ParsedTemplate(name)
	if err != nil || template == nil {
		return nil
	}
	x := originX*16 + 8
	z := originZ*16 + 8
	// 原版 ShipwreckStructure 放在海床上（OCEAN_FLOOR_WG）。
	y := r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z)
	rotation := templateRotation(random.nextIntBounded(4))
	mirror := random.nextBoolean()
	piece := makePiece(r, name, template, x, y, z, rotation, mirror, "", random)
	return &structureStart{pieces: []structurePiece{piece}}
}
