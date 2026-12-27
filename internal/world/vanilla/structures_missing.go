//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"maps"
	"strings"
)

// 1.21.11 IglooPieces (fhn.java) 与 OceanRuinPieces (fia.java) 的精确实现。
// DesertPyramid / JungleTemple / SwampHut 已迁至 scattered_exact.go。

func (r *structureRuntime) procPiece(name string, x, y, z int, size [3]int, blocks []structureBlockPlacement) *structureStart {
	return &structureStart{pieces: []structurePiece{{name: name, origin: [3]int{x, y, z}, size: size, blocks: blocks}}}
}

// structureTemplateBlockPosition 返回模板中第一个指定方块名的局部坐标。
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

// transformPosWithPivot 对应 StructureTemplate.transform(pos, NONE, rot, pivot)。
func transformPosWithPivot(pos [3]int, rot templateRotation, pivot [3]int) [3]int {
	x, y, z := pos[0], pos[1], pos[2]
	dx, dz := x-pivot[0], z-pivot[2]
	switch rot {
	case rotateClockwise90:
		return [3]int{pivot[0] - dz, y, pivot[2] + dx}
	case rotate180:
		return [3]int{pivot[0] - dx, y, pivot[2] - dz}
	case rotateCounterClockwise90:
		return [3]int{pivot[0] + dz, y, pivot[2] - dx}
	default:
		return [3]int{x, y, z}
	}
}

// templateRotatedBoundsWithPivot 计算模板绕 pivot 旋转后相对 templatePos 的包围盒。
func templateRotatedBoundsWithPivot(size [3]int, rot templateRotation, pivot [3]int) (minP, maxP [3]int) {
	c0 := transformPosWithPivot([3]int{0, 0, 0}, rot, pivot)
	c1 := transformPosWithPivot([3]int{size[0] - 1, size[1] - 1, size[2] - 1}, rot, pivot)
	return [3]int{min(c0[0], c1[0]), min(c0[1], c1[1]), min(c0[2], c1[2])},
		[3]int{max(c0[0], c1[0]), max(c0[1], c1[1]), max(c0[2], c1[2])}
}

// ---------- Igloo (fhn.java / fho.java) ----------

type iglooPieceData struct {
	templateName string
	pos          [3]int // 原始 templatePosition（y=90 + offsetY - depth）
	rotation     templateRotation
	pivot        [3]int
	offset       [3]int
	placedY      int // 预计算的实际放置 Y（surfaceY - 90 - 1 + pos[1]）
}

var (
	iglooPivots = map[string][3]int{
		"minecraft:igloo/top":    {3, 5, 5},
		"minecraft:igloo/middle": {1, 3, 1},
		"minecraft:igloo/bottom": {3, 6, 7},
	}
	iglooOffsets = map[string][3]int{
		"minecraft:igloo/top":    {0, 0, 0},
		"minecraft:igloo/middle": {2, -3, 4},
		"minecraft:igloo/bottom": {0, -3, -2},
	}
)

func (r *structureRuntime) buildIgloo(seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	rotation := templateRotation(random.nextIntBounded(4))
	basePos := [3]int{originX * 16, 90, originZ * 16}

	addPiece := func(name string, depth int) (structurePiece, bool) {
		tmpl, err := r.data.ParsedTemplate(name)
		if err != nil || tmpl == nil {
			return structurePiece{}, false
		}
		pivot := iglooPivots[name]
		off := iglooOffsets[name]
		pos := [3]int{basePos[0] + off[0], basePos[1] + off[1] - depth, basePos[2] + off[2]}
		// 计算高度图采样点：pos + transform((3 - off.x, 0, -off.z), rot, pivot)
		relSample := transformPosWithPivot([3]int{3 - off[0], 0, -off[2]}, rotation, pivot)
		sampleX, sampleZ := pos[0]+relSample[0], pos[2]+relSample[2]
		surfaceY := 90
		if router != nil {
			surfaceY = r.projectStartHeight(router, "WORLD_SURFACE_WG", sampleX, sampleZ)
		}
		placedY := pos[1] + surfaceY - 90 - 1
		minP, maxP := templateRotatedBoundsWithPivot(tmpl.Size, rotation, pivot)
		// 放置包围盒覆盖实际 placedY（x/z 不随 y 变化）
		origin := [3]int{pos[0] + minP[0], placedY + minP[1], pos[2] + minP[2]}
		size := [3]int{maxP[0] - minP[0] + 1, maxP[1] - minP[1] + 1, maxP[2] - minP[2] + 1}
		return structurePiece{
			name:         name,
			template:     tmpl,
			templateName: name,
			origin:       origin,
			position:     pos,
			size:         size,
			rotation:     rotation,
			placeAir:     true,
			igloo: &iglooPieceData{
				templateName: name,
				pos:          pos,
				rotation:     rotation,
				pivot:        pivot,
				offset:       off,
				placedY:      placedY,
			},
		}, true
	}

	start := &structureStart{}
	if random.nextDouble() < 0.5 {
		steps := random.nextIntBounded(8) + 4
		if p, ok := addPiece("minecraft:igloo/bottom", steps*3); ok {
			start.pieces = append(start.pieces, p)
		}
		for i := 0; i < steps-1; i++ {
			if p, ok := addPiece("minecraft:igloo/middle", i*3); ok {
				start.pieces = append(start.pieces, p)
			}
		}
	}
	if p, ok := addPiece("minecraft:igloo/top", 0); ok {
		start.pieces = append(start.pieces, p)
	}
	if len(start.pieces) == 0 {
		return nil
	}
	return start
}

func placeIglooPiece(chunk *GeneratedChunk, piece structurePiece, random *legacyRandom) {
	data := piece.igloo
	if data == nil || piece.template == nil {
		return
	}
	placedPos := [3]int{data.pos[0], data.placedY, data.pos[2]}
	var dataMarkers []struct {
		pos  [3]int
		meta string
	}
	for _, blk := range piece.template.Blocks {
		if blk.State < 0 || blk.State >= len(piece.template.Palette) {
			continue
		}
		state := piece.template.Palette[blk.State]
		if state.Name == "minecraft:structure_block" {
			// 收集 DATA 标记以执行 handleDataMarker（如 "chest"）
			if blk.NBT != nil {
				if mode, _ := blk.NBT["mode"].(string); mode == "DATA" {
					if meta, _ := blk.NBT["metadata"].(string); meta != "" {
						rel := transformPosWithPivot(blk.Pos, data.rotation, data.pivot)
						wp := [3]int{placedPos[0] + rel[0], placedPos[1] + rel[1], placedPos[2] + rel[2]}
						if chunk.InRange(wp[0], wp[1], wp[2]) {
							dataMarkers = append(dataMarkers, struct {
								pos  [3]int
								meta string
							}{pos: wp, meta: meta})
						}
					}
				}
			}
			continue
		}
		rel := transformPosWithPivot(blk.Pos, data.rotation, data.pivot)
		wx, wy, wz := placedPos[0]+rel[0], placedPos[1]+rel[1], placedPos[2]+rel[2]
		if !chunk.InRange(wx, wy, wz) {
			continue
		}
		transformed := rotateMansionBlock(state, data.rotation, false, false)
		// LiquidSettings.APPLY_WATERLOGGING：如果原方块是水且目标方块带 waterlogged 属性，保持水淹
		if chunk.BlockAt(wx, wy, wz).Name == "minecraft:water" {
			if _, hasWL := transformed.Properties["waterlogged"]; hasWL {
				props := maps.Clone(transformed.Properties)
				props["waterlogged"] = "true"
				transformed.Properties = props
			}
		}
		chunk.SetBlock(wx, wy, wz, transformed)
		if blk.NBT != nil {
			if id, _ := blk.NBT["id"].(string); id != "" {
				nbtCopy := maps.Clone(blk.NBT)
				chunk.SetBlockEntity(wx, wy, wz, GeneratedBlockEntity{
					Type: id, Data: nbtCopy,
				})
			}
		}
	}
	for _, m := range dataMarkers {
		if m.meta == "chest" {
			chunk.SetBlock(m.pos[0], m.pos[1], m.pos[2], airState)
			belowY := m.pos[1] - 1
			if chunk.InRange(m.pos[0], belowY, m.pos[2]) {
				chunk.SetBlockEntity(m.pos[0], belowY, m.pos[2], GeneratedBlockEntity{
					Type:      "minecraft:chest",
					LootTable: "minecraft:chests/igloo_chest",
					Data:      nbtCompound{"id": "minecraft:chest", "LootTable": "minecraft:chests/igloo_chest", "LootTableSeed": random.nextLong()},
				})
			}
		}
	}
	// igloo/top 后处理：若 (3,0,5) 下方既不是空气也不是梯子，把 (3,0,5) 改为 snow_block
	if data.templateName == "minecraft:igloo/top" {
		rel := transformPosWithPivot([3]int{3, 0, 5}, data.rotation, data.pivot)
		wx, wy, wz := placedPos[0]+rel[0], placedPos[1]+rel[1], placedPos[2]+rel[2]
		if chunk.InRange(wx, wy, wz) && chunk.InRange(wx, wy-1, wz) {
			below := chunk.BlockAt(wx, wy-1, wz)
			if !below.IsAir() && below.Name != "minecraft:ladder" {
				chunk.SetBlock(wx, wy, wz, SurfaceBlock{Name: "minecraft:snow_block"})
			}
		}
	}
}

// ---------- OceanRuin (fia.java / fib.java) ----------

type oceanRuinPieceData struct {
	templateName string
	pos          [3]int // templatePosition（含最终放置 Y）
	rotation     templateRotation
	integrity    float32
	isWarm       bool
	isLarge      bool
	seed         int64
}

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

// oceanRuinColdIntegrity 对应 1.21.11 fia 的 RotProcessor 参数。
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

// applyOceanRuinIntegrity 保留供单元测试引用。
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

// oceanRuinNextIntBetween 对应 Mth.nextInt(random, min, max)。
func oceanRuinNextIntBetween(random *legacyRandom, lo, hi int) int {
	if lo >= hi {
		return lo
	}
	return random.nextIntBounded(hi-lo+1) + lo
}

// buildOceanRuin 保留旧入口，默认按 warm 群系生成。
func (r *structureRuntime) buildOceanRuin(seed int64, originX, originZ int, router *Router) *structureStart {
	return r.buildOceanRuinWithDefinition(structureDefinition{BiomeTemp: "warm"}, seed, originX, originZ, router)
}

func (r *structureRuntime) oceanRuinPieceHeight(router *Router, pos [3]int, size [3]int, rot templateRotation) int {
	if router == nil {
		return 60
	}
	startY := r.projectStartHeight(router, "OCEAN_FLOOR_WG", pos[0], pos[2])
	c2Rel := transformPosWithPivot([3]int{size[0] - 1, 0, size[2] - 1}, rot, [3]int{})
	c2X, c2Z := pos[0]+c2Rel[0], pos[2]+c2Rel[2]
	minX, maxX := min(pos[0], c2X), max(pos[0], c2X)
	minZ, maxZ := min(pos[2], c2Z), max(pos[2], c2Z)

	y := startY
	minColY := 512
	base := y - 1
	dropped := 0
	for z := minZ; z <= maxZ; z++ {
		for x := minX; x <= maxX; x++ {
			// OCEAN_FLOOR_WG 返回海床上方第一格（即水底之上 1 格），海床实心顶面为 floorY - 1
			floorTop := r.projectStartHeight(router, "OCEAN_FLOOR_WG", x, z) - 1
			colY := base
			if floorTop < colY {
				colY = floorTop
			}
			if colY < router.setting.MinY+1 {
				colY = router.setting.MinY + 1
			}
			if colY < minColY {
				minColY = colY
			}
			if colY < base-2 {
				dropped++
			}
		}
	}
	dx := pos[0] - c2X
	if dx < 0 {
		dx = -dx
	}
	if base-minColY > 2 && dropped > dx-2 {
		y = minColY + 1
	}
	return y
}

// buildOceanRuinWithDefinition 精确复刻 1.21.11 OceanRuinStructure + OceanRuinPieces (fia.java)。
func (r *structureRuntime) buildOceanRuinWithDefinition(def structureDefinition, seed int64, originX, originZ int, router *Router) *structureStart {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(seed, originX, originZ)
	rotation := templateRotation(random.nextIntBounded(4))
	isWarm := def.BiomeTemp != "cold"
	isLarge := random.nextFloat() <= def.LargeProbability
	integrity := float32(0.8)
	if isLarge {
		integrity = 0.9
	}
	basePos := [3]int{originX * 16, 90, originZ * 16}
	start := &structureStart{}

	addTemplatePiece := func(name string, pos [3]int, rot templateRotation, integ float32, large bool) {
		tmpl, err := r.data.ParsedTemplate(name)
		if err != nil || tmpl == nil {
			return
		}
		placedY := r.oceanRuinPieceHeight(router, pos, tmpl.Size, rot)
		placedPos := [3]int{pos[0], placedY, pos[2]}
		minP, maxP := templateRotatedBoundsWithPivot(tmpl.Size, rot, [3]int{})
		origin := [3]int{placedPos[0] + minP[0], placedPos[1] + minP[1], placedPos[2] + minP[2]}
		size := [3]int{maxP[0] - minP[0] + 1, maxP[1] - minP[1] + 1, maxP[2] - minP[2] + 1}
		start.pieces = append(start.pieces, structurePiece{
			name:         name,
			template:     tmpl,
			templateName: name,
			origin:       origin,
			position:     placedPos,
			size:         size,
			rotation:     rot,
			placeAir:     false,
			oceanRuin: &oceanRuinPieceData{
				templateName: name,
				pos:          placedPos,
				rotation:     rot,
				integrity:    integ,
				isWarm:       isWarm,
				isLarge:      large,
				seed:         seed,
			},
		})
	}

	addRuin := func(pos [3]int, rot templateRotation, large bool, integ float32) {
		if isWarm {
			templates := oceanRuinWarmTemplates
			if large {
				templates = oceanRuinWarmLargeTemplates
			}
			name := templates[random.nextIntBounded(len(templates))]
			addTemplatePiece(name, pos, rot, integ, large)
			return
		}
		templates := oceanRuinColdTemplates
		if large {
			templates = oceanRuinColdLargeTemplates
		}
		idx := random.nextIntBounded(len(templates[0]))
		addTemplatePiece(templates[0][idx], pos, rot, integ, large)
		addTemplatePiece(templates[1][idx], pos, rot, 0.7, large)
		addTemplatePiece(templates[2][idx], pos, rot, 0.5, large)
	}

	addRuin(basePos, rotation, isLarge, integrity)

	// addClusterRuins (fia.java)
	if isLarge && random.nextFloat() <= def.ClusterProbability {
		c7Rel := transformPosWithPivot([3]int{15, 0, 15}, rotation, [3]int{})
		c7 := [3]int{basePos[0] + c7Rel[0], 90, basePos[2] + c7Rel[2]}
		mainBox := fortBox{
			minX: min(basePos[0], c7[0]), minY: 90, minZ: min(basePos[2], c7[2]),
			maxX: max(basePos[0], c7[0]), maxY: 90, maxZ: max(basePos[2], c7[2]),
		}
		corner := [3]int{mainBox.minX, 90, mainBox.minZ}
		slots := [][3]int{
			{corner[0] - 16 + oceanRuinNextIntBetween(random, 1, 8), 90, corner[2] + 16 + oceanRuinNextIntBetween(random, 1, 7)},
			{corner[0] - 16 + oceanRuinNextIntBetween(random, 1, 8), 90, corner[2] + oceanRuinNextIntBetween(random, 1, 7)},
			{corner[0] - 16 + oceanRuinNextIntBetween(random, 1, 8), 90, corner[2] - 16 + oceanRuinNextIntBetween(random, 4, 8)},
			{corner[0] + oceanRuinNextIntBetween(random, 1, 7), 90, corner[2] + 16 + oceanRuinNextIntBetween(random, 1, 7)},
			{corner[0] + oceanRuinNextIntBetween(random, 1, 7), 90, corner[2] - 16 + oceanRuinNextIntBetween(random, 4, 6)},
			{corner[0] + 16 + oceanRuinNextIntBetween(random, 1, 7), 90, corner[2] + 16 + oceanRuinNextIntBetween(random, 3, 8)},
			{corner[0] + 16 + oceanRuinNextIntBetween(random, 1, 7), 90, corner[2] + oceanRuinNextIntBetween(random, 1, 7)},
			{corner[0] + 16 + oceanRuinNextIntBetween(random, 1, 7), 90, corner[2] - 16 + oceanRuinNextIntBetween(random, 4, 8)},
		}
		count := oceanRuinNextIntBetween(random, 4, 8)
		for i := 0; i < count && len(slots) > 0; i++ {
			pick := random.nextIntBounded(len(slots))
			slotPos := slots[pick]
			slots = append(slots[:pick], slots[pick+1:]...)
			rot2 := templateRotation(random.nextIntBounded(4))
			eRel := transformPosWithPivot([3]int{5, 0, 6}, rot2, [3]int{})
			ePos := [3]int{slotPos[0] + eRel[0], 90, slotPos[2] + eRel[2]}
			subBox := fortBox{
				minX: min(slotPos[0], ePos[0]), minY: 90, minZ: min(slotPos[2], ePos[2]),
				maxX: max(slotPos[0], ePos[0]), maxY: 90, maxZ: max(slotPos[2], ePos[2]),
			}
			if subBox.intersects(mainBox) {
				continue
			}
			addRuin(slotPos, rot2, false, 0.8)
		}
	}

	if len(start.pieces) == 0 {
		return nil
	}
	return start
}

func placeOceanRuinPiece(chunk *GeneratedChunk, piece structurePiece, random *legacyRandom, seaLevel int) {
	data := piece.oceanRuin
	if data == nil || piece.template == nil {
		return
	}
	type pendingBlock struct {
		wx, wy, wz int
		state      SurfaceBlock
		nbt        nbtCompound
	}
	var processed []pendingBlock
	var dataMarkers []struct {
		wx, wy, wz int
		meta       string
	}
	for _, blk := range piece.template.Blocks {
		if blk.State < 0 || blk.State >= len(piece.template.Palette) {
			continue
		}
		state := piece.template.Palette[blk.State]
		rel := transformPosWithPivot(blk.Pos, data.rotation, [3]int{})
		wx, wy, wz := data.pos[0]+rel[0], data.pos[1]+rel[1], data.pos[2]+rel[2]
		// DATA marker 由 TemplateStructurePiece.postProcess -> filterBlocks(STRUCTURE_BLOCK)
		// 独立处理，不受 BlockRotProcessor 丢弃，但仅在当前区块内执行。
		if state.Name == "minecraft:structure_block" {
			if chunk.InRange(wx, wy, wz) && blk.NBT != nil {
				if mode, _ := blk.NBT["mode"].(string); mode == "DATA" {
					if meta, _ := blk.NBT["metadata"].(string); meta != "" {
						dataMarkers = append(dataMarkers, struct {
							wx, wy, wz int
							meta       string
						}{wx, wy, wz, meta})
					}
				}
			}
			continue
		}
		if state.IsAir() {
			continue
		}
		// BlockRotProcessor(integrity): 使用 Mth.getSeed(worldPos)，在全模板上运行，
		// 保证后续 CappedProcessor(5) 的 processed 列表与官方完全一致。
		if data.integrity < 1 {
			rotRand := newLegacyRandom(mthGetSeed(wx, wy, wz))
			if rotRand.nextFloat() > data.integrity {
				continue
			}
		}
		transformed := rotateMansionBlock(state, data.rotation, false, false)
		processed = append(processed, pendingBlock{wx: wx, wy: wy, wz: wz, state: transformed, nbt: blk.NBT})
	}

	// CappedProcessor(5) (fiv.java): 把最多 5 个 sand->suspicious_sand (warm) 或 gravel->suspicious_gravel (cold)
	if len(processed) > 0 {
		capRand := newLegacyRandom(data.seed).ForkPositional().At(data.pos[0], data.pos[1], data.pos[2])
		limit := min(5, len(processed))
		indices := make([]int, len(processed))
		for i := range indices {
			indices[i] = i
		}
		for i := len(indices); i > 1; i-- {
			j := capRand.nextIntBounded(i)
			indices[i-1], indices[j] = indices[j], indices[i-1]
		}
		targetSrc := "minecraft:gravel"
		targetDst := SurfaceBlock{Name: "minecraft:suspicious_gravel", Properties: map[string]string{"dusted": "0"}}
		archLoot := "minecraft:archaeology/ocean_ruin_cold"
		if data.isWarm {
			targetSrc = "minecraft:sand"
			targetDst = SurfaceBlock{Name: "minecraft:suspicious_sand", Properties: map[string]string{"dusted": "0"}}
			archLoot = "minecraft:archaeology/ocean_ruin_warm"
		}
		replaced := 0
		for _, idx := range indices {
			if replaced >= limit {
				break
			}
			if processed[idx].state.Name != targetSrc {
				continue
			}
			pb := &processed[idx]
			pb.state = targetDst
			pb.nbt = nbtCompound{
				"id":            "minecraft:brushable_block",
				"LootTable":     archLoot,
				"LootTableSeed": blockPosAsLong(pb.wx, pb.wy, pb.wz),
			}
			replaced++
		}
	}

	// 写入方块（含 APPLY_WATERLOGGING，此处再按当前区块裁剪）
	for _, pb := range processed {
		if !chunk.InRange(pb.wx, pb.wy, pb.wz) {
			continue
		}
		state := pb.state
		if chunk.BlockAt(pb.wx, pb.wy, pb.wz).Name == "minecraft:water" {
			if _, hasWL := state.Properties["waterlogged"]; hasWL {
				props := maps.Clone(state.Properties)
				props["waterlogged"] = "true"
				state.Properties = props
			}
		}
		chunk.SetBlock(pb.wx, pb.wy, pb.wz, state)
		if pb.nbt != nil {
			if id, _ := pb.nbt["id"].(string); id != "" {
				nbtCopy := maps.Clone(pb.nbt)
				loot, _ := pb.nbt["LootTable"].(string)
				chunk.SetBlockEntity(pb.wx, pb.wy, pb.wz, GeneratedBlockEntity{
					Type: id, LootTable: loot, Data: nbtCopy,
				})
			}
		}
	}

	// handleDataMarker (fia.java)
	for _, m := range dataMarkers {
		switch m.meta {
		case "chest":
			wl := "false"
			if chunk.BlockAt(m.wx, m.wy, m.wz).Name == "minecraft:water" {
				wl = "true"
			}
			chunk.SetBlock(m.wx, m.wy, m.wz, SurfaceBlock{
				Name: "minecraft:chest",
				Properties: map[string]string{
					"facing": "north", "type": "single", "waterlogged": wl,
				},
			})
			loot := "minecraft:chests/underwater_ruin_small"
			if data.isLarge {
				loot = "minecraft:chests/underwater_ruin_big"
			}
			chunk.SetBlockEntity(m.wx, m.wy, m.wz, GeneratedBlockEntity{
				Type:      "minecraft:chest",
				LootTable: loot,
				Data:      nbtCompound{"id": "minecraft:chest", "LootTable": loot, "LootTableSeed": random.nextLong()},
			})
		case "drowned":
			if m.wy > seaLevel {
				chunk.SetBlock(m.wx, m.wy, m.wz, airState)
			} else {
				chunk.SetBlock(m.wx, m.wy, m.wz, SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}})
			}
		}
	}
	_ = strings.HasPrefix
}
