//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

// 1.21.11 中剩余的自定义结构生成器。它们不依赖模板池：沙漠神殿、丛林神庙、
// 海底废墟和沼泽小屋在原版中也有专用生成逻辑；这里提供可探索的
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
