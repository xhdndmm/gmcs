//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strings"
	"testing"
)

// f33StructRectOverlaps 判断两个 jigsaw 包围盒是否共享方块位置。
func f33StructRectOverlaps(left, right jigsawRect) bool {
	return left.minX <= right.maxX && right.minX <= left.maxX &&
		left.minY <= right.maxY && right.minY <= left.maxY &&
		left.minZ <= right.maxZ && right.minZ <= left.maxZ
}

// f33StructRemovedBlocks 统计模板片段里被 RotProcessor 置空的方块数。
func f33StructRemovedBlocks(template *structureTemplate) int {
	removed := 0
	for _, block := range template.Blocks {
		if block.State < 0 {
			removed++
		}
	}
	return removed
}

// f33StructRotRemovedBlocks 按 RotProcessor 的逐位置随机流独立重算应移除数，
// 用于对拍 applyOceanRuinIntegrity 的 integrity 映射与随机种子。
func f33StructRotRemovedBlocks(template *structureTemplate, integrity float32,
	origin [3]int, rotation templateRotation, mirror bool) int {
	removed := 0
	for _, block := range template.Blocks {
		local := transformTemplatePos(block.Pos, template.Size, rotation, mirror)
		random := newLegacyRandom(mthGetSeed(origin[0]+local[0], origin[1]+local[1], origin[2]+local[2]))
		if random.nextFloat() > integrity {
			removed++
		}
	}
	return removed
}

// TestF33StructMansionCorridorAndStairs 校验林地府邸在官方 1x1 房间网格外
// 接入 corridor_floor 走廊、1x2_*_stairs 楼梯、entrance 入口与二层房间，
// 并用空气覆盖层开门洞。原版依据：WoodlandMansionPieces 使用这些官方
// 模板连接房间/走廊/楼梯；这里锁定近似布局的结构约束（一层 9 个 8 高房间、
// 二层 9 个 11 高房间、16 格外圈走廊、一座外挂楼梯），不声称与原版递归
// 5×5 布局或三层/屋顶一致。
func TestF33StructMansionCorridorAndStairs(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	start := runtime.buildWoodlandMansion(4321, 0, 0, router)
	if start == nil {
		t.Fatal("林地府邸未生成")
	}
	const (
		roomStride = 7
		baseX      = 8
		baseZ      = 8
	)
	baseY := runtime.projectStartHeight(router, "WORLD_SURFACE_WG", baseX, baseZ)
	groundRooms, upperRooms, corridors, stairs, entrances, doorBlocks := 0, 0, 0, 0, 0, 0
	groundCells := make(map[[2]int]bool)
	var templatePieces []structurePiece
	for _, piece := range start.pieces {
		if piece.template != nil {
			templatePieces = append(templatePieces, piece)
		}
		switch {
		case strings.HasPrefix(piece.name, "minecraft:woodland_mansion/1x1_b"):
			upperRooms++
			if piece.origin[1] != baseY+8 {
				t.Fatalf("二层房间 %q origin.y=%d, want %d", piece.name, piece.origin[1], baseY+8)
			}
			if piece.template == nil || piece.template.Size[1] != 11 {
				t.Fatalf("二层房间 %q 应使用 11 高 1x1_b* 模板", piece.name)
			}
		case strings.HasPrefix(piece.name, "minecraft:woodland_mansion/1x1_"):
			groundRooms++
			if piece.origin[1] != baseY {
				t.Fatalf("一层房间 %q origin.y=%d, want %d", piece.name, piece.origin[1], baseY)
			}
			if piece.template == nil || piece.template.Size[1] != 8 {
				t.Fatalf("一层房间 %q 应使用 8 高 1x1_a*/1x1_as* 模板", piece.name)
			}
			dx, dz := piece.origin[0]-baseX, piece.origin[2]-baseZ
			if dx%roomStride != 0 || dz%roomStride != 0 {
				t.Fatalf("%q origin=%v 不在 %d 格房间网格上", piece.name, piece.origin, roomStride)
			}
			cell := [2]int{dx / roomStride, dz / roomStride}
			if cell[0] < 0 || cell[0] >= 3 || cell[1] < 0 || cell[1] >= 3 {
				t.Fatalf("%q 房间单元格 %v 越界", piece.name, cell)
			}
			if groundCells[cell] {
				t.Fatalf("一层房间单元格 %v 重复占用", cell)
			}
			groundCells[cell] = true
		case piece.name == "minecraft:woodland_mansion/corridor_floor":
			corridors++
		case strings.HasSuffix(piece.name, "_stairs"):
			stairs++
			if piece.origin != [3]int{baseX - 2*roomStride, baseY, baseZ - roomStride} {
				t.Fatalf("楼梯 origin=%v, want %v", piece.origin,
					[3]int{baseX - 2*roomStride, baseY, baseZ - roomStride})
			}
		case piece.name == "minecraft:woodland_mansion/entrance":
			entrances++
			if piece.origin != [3]int{baseX, baseY, baseZ - 23} {
				t.Fatalf("入口 origin=%v, want %v", piece.origin, [3]int{baseX, baseY, baseZ - 23})
			}
		case piece.name == "minecraft:woodland_mansion/doorways":
			doorBlocks = len(piece.blocks)
			for _, block := range piece.blocks {
				if block.state.Name != "minecraft:air" {
					t.Fatalf("门洞覆盖层写入了非空气方块 %q", block.state.Name)
				}
			}
		default:
			t.Fatalf("林地府邸出现未知片段 %q", piece.name)
		}
	}
	if groundRooms != 9 {
		t.Fatalf("一层房间数=%d, want 9", groundRooms)
	}
	if upperRooms != 9 {
		t.Fatalf("二层房间数=%d, want 9", upperRooms)
	}
	if corridors != 32 {
		t.Fatalf("走廊数=%d, want 32（5×5 外圈 16 格 × 2 层）", corridors)
	}
	if stairs != 1 {
		t.Fatalf("楼梯片段数=%d, want 1", stairs)
	}
	if entrances != 1 {
		t.Fatalf("入口片段数=%d, want 1", entrances)
	}
	if len(groundCells) != 9 {
		t.Fatalf("一层房间覆盖 %d 个单元格, want 9", len(groundCells))
	}
	if doorBlocks != 112 {
		t.Fatalf("门洞空气方块数=%d, want 112（每层 14 个门 × 4 方块）", doorBlocks)
	}
	for i := 0; i < len(templatePieces); i++ {
		for j := i + 1; j < len(templatePieces); j++ {
			if f33StructRectOverlaps(jigsawPieceBox(templatePieces[i]), jigsawPieceBox(templatePieces[j])) {
				t.Fatalf("模板片段重叠：%q %v 与 %q %v", templatePieces[i].name, jigsawPieceBox(templatePieces[i]),
					templatePieces[j].name, jigsawPieceBox(templatePieces[j]))
			}
		}
	}
	again := runtime.buildWoodlandMansion(4321, 0, 0, router)
	if again == nil || len(again.pieces) != len(start.pieces) {
		t.Fatal("林地府邸布局不稳定：两次构建片段数不同")
	}
	for index := range start.pieces {
		if start.pieces[index].name != again.pieces[index].name ||
			start.pieces[index].origin != again.pieces[index].origin ||
			start.pieces[index].rotation != again.pieces[index].rotation ||
			len(start.pieces[index].blocks) != len(again.pieces[index].blocks) {
			t.Fatalf("林地府邸布局不稳定：片段 %d 两次构建不同", index)
		}
	}
}

// TestF33StructIglooBasementAssembly 校验雪屋地下室由官方 igloo/middle 与
// igloo/bottom 模板组成：middle 位于顶部下方 3 格、bottom 下方 9 格，
// 三段的 ladder 列与顶部 oak_trapdoor 对齐。原版依据：IglooPieces 用
// middle/bottom 模板生成带村民/僵尸村民的地下室；地下室概率用
// nextDouble()<0.5 近似（原版只对部分雪屋生成地下室）。
func TestF33StructIglooBasementAssembly(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	var basement *structureStart
	basementCount, surfaceCount := 0, 0
	// 固定 (0,0) 起点只生成一个高度图区块；用不同 seed 覆盖
	// nextDouble()<0.5 的两条分支，避免测试扫描 256 个区块。
	for seed := int64(0); seed < 64; seed++ {
		start := runtime.buildIgloo(seed, 0, 0, router)
		if start == nil {
			t.Fatalf("雪屋 seed=%d 未生成", seed)
		}
		switch len(start.pieces) {
		case 1:
			surfaceCount++
		case 3:
			basementCount++
			if basement == nil {
				basement = start
			}
		default:
			t.Fatalf("雪屋 seed=%d 片段数=%d, want 1 或 3", seed, len(start.pieces))
		}
	}
	if basement == nil {
		t.Fatal("64 个 seed 内没有出现带地下室的雪屋")
	}
	if surfaceCount == 0 {
		t.Fatal("所有雪屋都带地下室，nextDouble()<0.5 概率分支未生效")
	}
	if basementCount == 0 || basementCount+surfaceCount != 64 {
		t.Fatalf("雪屋地下室统计异常：basement=%d surface=%d", basementCount, surfaceCount)
	}
	top, middle, bottom := basement.pieces[0], basement.pieces[1], basement.pieces[2]
	if top.name != "minecraft:igloo/top" || middle.name != "minecraft:igloo/middle" ||
		bottom.name != "minecraft:igloo/bottom" {
		t.Fatalf("雪屋片段顺序=%q/%q/%q", top.name, middle.name, bottom.name)
	}
	topY := runtime.projectStartHeight(router, "WORLD_SURFACE_WG", 8, 8)
	if top.origin[1] != topY {
		t.Fatalf("雪屋顶部 y=%d, want %d", top.origin[1], topY)
	}
	if middle.origin[1] != topY-3 || bottom.origin[1] != topY-9 {
		t.Fatalf("地下室 y=%d/%d, want %d/%d", middle.origin[1], bottom.origin[1], topY-3, topY-9)
	}
	trapdoor, ok := structureTemplateBlockPosition(top.template, "minecraft:oak_trapdoor")
	if !ok {
		t.Fatal("igloo/top 缺少 oak_trapdoor")
	}
	trapLocal := transformTemplatePos(trapdoor, top.template.Size, top.rotation, top.mirror)
	trapX, trapZ := top.origin[0]+trapLocal[0], top.origin[2]+trapLocal[2]
	for _, piece := range []structurePiece{middle, bottom} {
		ladder, ok := structureTemplateBlockPosition(piece.template, "minecraft:ladder")
		if !ok {
			t.Fatalf("%q 缺少 ladder", piece.name)
		}
		local := transformTemplatePos(ladder, piece.template.Size, piece.rotation, piece.mirror)
		if piece.origin[0]+local[0] != trapX || piece.origin[2]+local[2] != trapZ {
			t.Fatalf("%q ladder 未对齐 trapdoor：(%d,%d) vs (%d,%d)", piece.name,
				piece.origin[0]+local[0], piece.origin[2]+local[2], trapX, trapZ)
		}
	}
	entities := map[string]bool{}
	for _, entity := range bottom.template.Entities {
		if id, ok := nbtStringValue(entity["id"]); ok {
			entities[qualify(id)] = true
		}
	}
	if !entities["minecraft:villager"] || !entities["minecraft:zombie_villager"] {
		t.Fatalf("igloo/bottom 实体=%v, want villager + zombie_villager", entities)
	}
}

// TestF33StructOceanRuinColdIntegrity 校验 cold 海底废墟的 RotProcessor
// integrity：brick 0.9(large)/0.8(small)、cracked 0.7、mossy 0.5，并按
// StructurePlaceSettings.getRandom(pos) 的逐位置随机流烘焙进模板；warm
// 废墟不带 rot。原版依据：1.21.11 OceanRuinPieces 为 cold 三层片段添加
// 不同 integrity 的 RotProcessor。
func TestF33StructOceanRuinColdIntegrity(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	cold := runtime.defs["minecraft:ocean_ruin_cold"]
	cases := []struct {
		name   string
		large  bool
		layers []string
	}{
		{"large", true, []string{"big_brick_", "big_cracked_", "big_mossy_"}},
		{"small", false, []string{"brick_", "cracked_", "mossy_"}},
	}
	for _, tc := range cases {
		def := cold
		if tc.large {
			def.LargeProbability = 1
		} else {
			def.LargeProbability = -1
		}
		start := runtime.buildOceanRuinWithDefinition(def, 4321, 0, 0, router)
		if start == nil || len(start.pieces) != 3 {
			t.Fatalf("%s cold 海底废墟片段数=%v, want 3", tc.name, len(start.pieces))
		}
		for index, piece := range start.pieces {
			if !strings.Contains(piece.templateName, "minecraft:underwater_ruin/"+tc.layers[index]) {
				t.Fatalf("%s 片段 %d 模板=%q, want %s*", tc.name, index, piece.templateName, tc.layers[index])
			}
			if !piece.materialized {
				t.Fatalf("%s 片段 %d 未标记 materialized，重启后会丢失 rot 结果", tc.name, index)
			}
			original, err := runtime.data.ParsedTemplate(piece.templateName)
			if err != nil {
				t.Fatal(err)
			}
			integrity := oceanRuinColdIntegrity(tc.large, index)
			expected := f33StructRotRemovedBlocks(original, integrity, piece.origin, piece.rotation, piece.mirror)
			actual := f33StructRemovedBlocks(piece.template)
			if actual != expected {
				t.Fatalf("%s 片段 %d 移除方块=%d, want %d（integrity=%v）",
					tc.name, index, actual, expected, integrity)
			}
			if actual == 0 || actual == len(piece.template.Blocks) {
				t.Fatalf("%s 片段 %d integrity=%v 退化为全保留/全移除", tc.name, index, integrity)
			}
		}
	}
	if oceanRuinColdIntegrity(true, 0) <= oceanRuinColdIntegrity(false, 0) {
		t.Fatal("large brick integrity 应高于 small brick")
	}
	if oceanRuinColdIntegrity(false, 0) <= oceanRuinColdIntegrity(false, 1) ||
		oceanRuinColdIntegrity(false, 1) <= oceanRuinColdIntegrity(false, 2) {
		t.Fatal("cold brick/cracked/mossy integrity 必须递减")
	}
	warm := runtime.defs["minecraft:ocean_ruin_warm"]
	start := runtime.buildOceanRuinWithDefinition(warm, 4321, 0, 0, router)
	if start == nil || len(start.pieces) != 1 {
		t.Fatal("warm 海底废墟没有生成")
	}
	for _, piece := range start.pieces {
		if removed := f33StructRemovedBlocks(piece.template); removed != 0 {
			t.Fatalf("warm 海底废墟被 rot 移除 %d 个方块", removed)
		}
	}
}

// TestF33StructOceanRuinIntegrityPersists 校验 cold rot 结果走
// materialized 持久化路径：重启后读回的是绝对方块而不是重新解析未 rot 的
// 模板名。
func TestF33StructOceanRuinIntegrityPersists(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	def := runtime.defs["minecraft:ocean_ruin_cold"]
	def.LargeProbability = 1
	start := runtime.buildOceanRuinWithDefinition(def, 4321, 0, 0, router)
	if start == nil || len(start.pieces) != 3 {
		t.Fatal("cold 海底废墟没有生成 3 个片段")
	}
	store := &structureStartStore{dir: t.TempDir()}
	key := structureStartKey{dimension: "overworld", seed: 4321, set: 0, originX: 0, originZ: 0}
	store.save(key, start)
	loaded, ok := store.load(key, &structureRuntime{data: runtime.data})
	if !ok {
		t.Fatal("海底废墟 start 未能从磁盘读回")
	}
	if len(loaded.pieces) != len(start.pieces) {
		t.Fatalf("读回片段数=%d, want %d", len(loaded.pieces), len(start.pieces))
	}
	for index, piece := range loaded.pieces {
		if piece.template != nil {
			t.Fatalf("读回片段 %d 重新解析了模板 %q，rot 结果丢失", index, piece.templateName)
		}
		expected := materializeTemplatePiece(start.pieces[index])
		if len(expected) >= len(start.pieces[index].template.Blocks) {
			t.Fatalf("片段 %d 没有发生 rot 移除", index)
		}
		if len(piece.blocks) != len(expected) {
			t.Fatalf("读回片段 %d 方块数=%d, want %d", index, len(piece.blocks), len(expected))
		}
	}
}

// TestF33StructMaterializedAirKeepsWater 校验物化模板片段读回后的空气
// 语义：模板空气只覆盖空气，不应清空水体；专用生成器/门洞覆盖层（未标记
// materialized）仍按绝对方块无条件写入空气。
func TestF33StructMaterializedAirKeepsWater(t *testing.T) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	chunk.SetBlock(0, 0, 0, SurfaceBlock{Name: "minecraft:water"})
	air := SurfaceBlock{Name: "minecraft:air"}
	materialized := structurePiece{
		materialized: true,
		blocks:       []structureBlockPlacement{{pos: [3]int{0, 0, 0}, state: air}},
	}
	placeStructureBlocks(chunk, materialized)
	if got := chunk.BlockAt(0, 0, 0); !got.IsWater() {
		t.Fatalf("materialized 空气清空了水体：%q", got.Name)
	}
	overlay := structurePiece{
		blocks: []structureBlockPlacement{{pos: [3]int{0, 0, 0}, state: air}},
	}
	placeStructureBlocks(chunk, overlay)
	if got := chunk.BlockAt(0, 0, 0); !got.IsAir() {
		t.Fatalf("非 materialized 的覆盖层没有写入空气：%q", got.Name)
	}
}

// TestF33StructTrailRuinsProjectStartOffset 校验 project_start_to_heightmap
// 与 start_height 叠加：trail_ruins 的 absolute -15 必须把塔放到地表下，
// 而不是忽略 start_height 直接放在地表。原版依据：JigsawStructure 在
// project_start_to_heightmap 存在时取 getFirstFreeHeight 后叠加
// start_height（村庄/前哨站的 0 不改变高度）。
func TestF33StructTrailRuinsProjectStartOffset(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	def, ok := runtime.defs["minecraft:trail_ruins"]
	if !ok {
		t.Fatal("缺少 minecraft:trail_ruins 结构定义")
	}
	if def.ProjectStart != "WORLD_SURFACE_WG" {
		t.Fatalf("trail_ruins project_start_to_heightmap=%q", def.ProjectStart)
	}
	if def.StartHeight.Absolute == nil || *def.StartHeight.Absolute != -15 {
		t.Fatalf("trail_ruins start_height=%+v, want absolute -15", def.StartHeight)
	}
	router := mustRouter(t, 4321)
	const originX, originZ = 3, -2
	startX, startZ := originX*16, originZ*16
	offset, ok := runtime.structureStartHeightValue(router, def, startX, startZ)
	if !ok || offset != -15 {
		t.Fatalf("trail_ruins start_height 采样=%d ok=%v, want -15", offset, ok)
	}
	start := runtime.buildStructure(def, 4321, originX, originZ, originX, originZ, router)
	if start == nil || len(start.pieces) == 0 {
		t.Fatal("trail_ruins 起点未生成")
	}
	surface := runtime.projectStartHeight(router, "WORLD_SURFACE_WG", startX, startZ)
	want := surface + 1 - 15
	got := start.pieces[0].origin[1]
	if got != want {
		t.Fatalf("trail_ruins 起点 y=%d, want %d（地表 %d + getFirstFreeHeight - 15）", got, want, surface)
	}
	if got >= surface {
		t.Fatalf("trail_ruins 起点 y=%d 未埋到地表 %d 以下", got, surface)
	}
	zero := 0
	withoutOffset := def
	withoutOffset.StartHeight = structureStartHeight{Absolute: &zero}
	baseline := runtime.buildStructure(withoutOffset, 4321, originX, originZ, originX, originZ, router)
	if baseline == nil || len(baseline.pieces) == 0 {
		t.Fatal("trail_ruins 无 offset 对照未生成")
	}
	if baseline.pieces[0].origin[1]-got != 15 {
		t.Fatalf("start_height -15 只产生了 %d 格偏移", baseline.pieces[0].origin[1]-got)
	}
}

// TestF33StructDimensionPadding 校验 JigsawStructure.dimension_padding 被
// 解析并限制展开自由空间：trial_chambers 的 10 格 padding 必须阻止片段贴到
// 世界底部/顶部。原版依据：trial_chambers.json 的 dimension_padding=10。
func TestF33StructDimensionPadding(t *testing.T) {
	cases := []struct {
		name        string
		raw         string
		bottom, top int
	}{
		{"integer", `10`, 10, 10},
		{"object", `{"bottom":4,"top":6}`, 4, 6},
		{"bottom_only", `{"bottom":3}`, 3, 0},
		{"empty_object", `{}`, 0, 0},
		{"null", `null`, 0, 0},
		{"negative", `-5`, 0, 0},
	}
	for _, tc := range cases {
		bottom, top := parseDimensionPadding(json.RawMessage(tc.raw))
		if bottom != tc.bottom || top != tc.top {
			t.Fatalf("%s: dimension_padding=(%d,%d), want (%d,%d)",
				tc.name, bottom, top, tc.bottom, tc.top)
		}
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	trial, ok := runtime.defs["minecraft:trial_chambers"]
	if !ok {
		t.Fatal("缺少 minecraft:trial_chambers 结构定义")
	}
	if trial.DimensionPaddingBottom != 10 || trial.DimensionPaddingTop != 10 {
		t.Fatalf("trial_chambers dimension_padding=(%d,%d), want (10,10)",
			trial.DimensionPaddingBottom, trial.DimensionPaddingTop)
	}
	router := mustRouter(t, 4321)
	connectorName := "minecraft:trial_chambers/spawner/connectors/ranged"
	childName := "minecraft:trial_chambers/spawner/ranged/skeleton"
	connector, err := runtime.data.ParsedTemplate(connectorName)
	if err != nil {
		t.Fatal(err)
	}
	local := &structureRuntime{
		data: runtime.data,
		pools: map[string]*templatePool{
			"minecraft:f33/dimension_padding_children": {
				Elements: []templatePoolElement{{
					Weight: 1,
					Element: templatePoolElementDef{
						Type:       "minecraft:single_pool_element",
						Location:   childName,
						Projection: "rigid",
					},
				}},
			},
		},
	}
	element := templatePoolElementDef{Type: "minecraft:single_pool_element", Location: connectorName, Projection: "rigid"}
	definition := structureDefinition{
		Type:                  "minecraft:jigsaw",
		Size:                  1,
		MaxDistanceFromCenter: 80,
		PoolAliases: []poolAliasBinding{{
			Type:   "minecraft:direct",
			Alias:  "minecraft:trial_chambers/spawner/contents/ranged",
			Target: "minecraft:f33/dimension_padding_children",
		}},
	}
	expandAt := func(y int, def structureDefinition) int {
		piece := makeJigsawPiece(local, element, connector, 0, y, 0, rotateNone)
		start := &structureStart{pieces: []structurePiece{piece}}
		local.expandJigsawStart(def, piece, start, newLegacyRandom(1), router, "")
		return len(start.pieces)
	}
	if pieces := expandAt(-60, definition); pieces != 2 {
		t.Fatalf("无 padding 时 -60 的展开片段数=%d, want 2（连接测试本身失效）", pieces)
	}
	paddedBottom := definition
	paddedBottom.DimensionPaddingBottom = 10
	if pieces := expandAt(-60, paddedBottom); pieces != 1 {
		t.Fatalf("底部 padding=10 时 -60 仍展开 %d 个子片段", pieces-1)
	}
	if pieces := expandAt(316, definition); pieces != 2 {
		t.Fatalf("无 padding 时 316 的展开片段数=%d, want 2（连接测试本身失效）", pieces)
	}
	paddedTop := definition
	paddedTop.DimensionPaddingTop = 10
	if pieces := expandAt(316, paddedTop); pieces != 1 {
		t.Fatalf("顶部 padding=10 时 316 仍展开 %d 个子片段", pieces-1)
	}
}
