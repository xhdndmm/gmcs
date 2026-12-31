//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"strings"
	"testing"

	"gmcs/internal/registry"
)

func TestVillageJigsawStart(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	setIndex := -1
	for i, set := range runtime.sets {
		if set.Name == "minecraft:villages" {
			setIndex = i
			break
		}
	}
	if setIndex < 0 {
		t.Fatal("缺少 villages 结构集")
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	start := runtime.cachedStart(4321, setIndex, 52, 153, biomes, router)
	if start == nil {
		t.Fatal("村庄起点未生成")
	}
	if len(start.pieces) < 2 {
		t.Fatalf("村庄 piece 数 = %d", len(start.pieces))
	}
	chunk, err := router.GenerateChunk(52, 153)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	chunk.ForEachBlock(func(_, _, _ int, block SurfaceBlock) {
		switch block.Name {
		case "minecraft:oak_planks", "minecraft:cobblestone", "minecraft:oak_log":
			found = true
		}
	})
	if !found {
		t.Fatal("村庄区块没有结构方块")
	}
}

func TestRandomSpreadOriginDeterministic(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	for _, set := range runtime.sets {
		x1, z1 := randomSpreadOrigin(4321, set, 3, -2)
		x2, z2 := randomSpreadOrigin(4321, set, 3, -2)
		if x1 != x2 || z1 != z2 {
			t.Fatalf("%s 的起点不确定", set.Name)
		}
	}
}

func TestProcessorListApplied(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	if len(runtime.data.ProcessorLists) == 0 {
		t.Fatal("没有 processor_list 数据")
	}
	template, err := runtime.data.ParsedTemplate("minecraft:ancient_city/city_center/city_center_1")
	if err != nil {
		t.Fatalf("模板加载失败: %v", err)
	}
	random := newLegacyRandom(4321)
	processed := runtime.applyProcessorList(template, "minecraft:ancient_city_generic_degradation", random)
	if processed == nil || len(processed.Blocks) == 0 {
		t.Fatal("processor_list 应用后模板为空")
	}
}

func TestEndCityTemplatesExist(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{
		"minecraft:end_city/base_floor",
		"minecraft:end_city/second_floor_1",
		"minecraft:end_city/third_floor_1",
		"minecraft:end_city/third_roof",
	} {
		template, err := data.ParsedTemplate(name)
		if err != nil || template == nil || len(template.Blocks) == 0 {
			t.Fatalf("末地城模板 %s 不可用：%v", name, err)
		}
	}
}

// TestRandomSpreadTriangularOrigin 锁定 triangular 起点算法：seed 4321 的
// 末地城结构集在 cell(-4,4) 的官方起点是区块 (-77,84)（官方 /locate 定位
// 到方块 (-1232,1344)）。linear 会得到 (-79,85)，整个城偏移两个区块。
func TestRandomSpreadTriangularOrigin(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	var set structureSetDefinition
	for _, candidate := range runtime.sets {
		if candidate.Name == "minecraft:end_cities" {
			set = candidate
			break
		}
	}
	if set.Name == "" {
		t.Fatal("缺少 minecraft:end_cities 结构集")
	}
	if set.SpreadType != "triangular" {
		t.Fatalf("end_cities spread_type = %q, want triangular", set.SpreadType)
	}
	x, z := randomSpreadOrigin(4321, set, -4, 4)
	if x != -77 || z != 84 {
		t.Fatalf("end_cities 起点 = (%d,%d), want (-77,84)", x, z)
	}
}

func TestEndCityBaseAssembly(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	start := runtime.buildEndCity(4321, 200, 200, router)
	if start == nil || len(start.pieces) < 4 {
		t.Fatalf("末地城基础拼装失败：%+v", start)
	}
	foundBase, foundRoof := false, false
	for _, piece := range start.pieces {
		switch piece.name {
		case "minecraft:end_city/base_floor":
			foundBase = true
		case "minecraft:end_city/base_roof", "minecraft:end_city/second_roof", "minecraft:end_city/third_roof":
			foundRoof = true
		}
	}
	if !foundBase || !foundRoof {
		t.Fatalf("末地城缺少基础/顶部模板：%+v", start.pieces)
	}
}

func TestTemplateBlockEntityItems(t *testing.T) {
	template := &structureTemplate{
		Size: [3]int{1, 1, 1},
		Palette: []SurfaceBlock{
			{Name: "minecraft:chest", Properties: map[string]string{"facing": "north"}},
		},
		Blocks: []templateBlock{{
			Pos: [3]int{0, 0, 0}, State: 0,
			NBT: nbtCompound{
				"id": "minecraft:chest",
				"Items": []any{
					nbtCompound{"id": "minecraft:golden_apple", "count": int8(1), "Slot": int8(13)},
					nbtCompound{"id": "minecraft:bread", "Count": int8(3)},
				},
			},
		}},
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplate(chunk, template, 3, 64, 4, rotateNone, false, newLegacyRandom(1))
	entity, ok := chunk.BlockEntityAt(3, 64, 4)
	if !ok {
		t.Fatal("模板箱子没有生成方块实体")
	}
	if entity.Type != "minecraft:chest" || len(entity.Items) != 2 {
		t.Fatalf("方块实体数据不符：%+v", entity)
	}
	if entity.Items[0].Name != "minecraft:golden_apple" || entity.Items[0].Count != 1 {
		t.Fatalf("第一个物品不符：%+v", entity.Items[0])
	}
	if entity.Items[1].Name != "minecraft:bread" || entity.Items[1].Count != 3 {
		t.Fatalf("第二个物品不符：%+v", entity.Items[1])
	}
}

func TestGenerateBlockEntityFromLootTableNBT(t *testing.T) {
	entity, ok := generatedBlockEntityFromNBT("minecraft:chest", nbtCompound{
		"id":        "minecraft:chest",
		"LootTable": "minecraft:chests/end_city_treasure",
	})
	if !ok || entity.LootTable != "minecraft:chests/end_city_treasure" {
		t.Fatalf("战利品表 NBT 未保留：%+v, ok=%v", entity, ok)
	}
}

func TestLootTableEvaluatesEndCityTreasure(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := data.LootTables["minecraft:chests/end_city_treasure"]; !ok {
		t.Fatal("缺少 end_city_treasure 战利品表")
	}
	items := data.LootItems("minecraft:chests/end_city_treasure", newLegacyRandom(4321))
	if len(items) == 0 {
		t.Fatal("战利品表没有生成物品")
	}
	for _, item := range items {
		if item.Name == "" || item.Count <= 0 {
			t.Fatalf("非法战利品条目：%+v", item)
		}
		if _, err := registry.ItemID(item.Name); err != nil {
			t.Fatalf("战利品物品未收录：%s", item.Name)
		}
	}
}

func TestTemplateLootTableBlockEntity(t *testing.T) {
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:chest"}},
		Blocks: []templateBlock{{
			Pos: [3]int{0, 0, 0}, State: 0,
			NBT: nbtCompound{"id": "minecraft:chest", "LootTable": "minecraft:chests/abandoned_mineshaft"},
		}},
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplate(chunk, template, 3, 64, 4, rotateNone, false, newLegacyRandom(99))
	entity, ok := chunk.BlockEntityAt(3, 64, 4)
	if !ok {
		t.Fatal("战利品箱没有生成方块实体")
	}
	if entity.Type != "minecraft:chest" || len(entity.Items) == 0 || entity.LootTable == "" {
		t.Fatalf("战利品箱数据不符：%+v", entity)
	}
}

func TestMineshaftAndStrongholdBuilders(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	mineshaft, ok := runtime.defs["minecraft:mineshaft"]
	if !ok {
		t.Fatal("缺少矿洞结构定义")
	}
	start := runtime.buildMineshaft(4321, 0, 0, mineshaft, nil)
	if start == nil || len(start.pieces) == 0 || start.pieces[0].mineshaft == nil {
		t.Fatal("矿洞生成器没有产生精确片段")
	}
	if _, ok := runtime.defs["minecraft:stronghold"]; !ok {
		t.Fatal("缺少要塞结构定义")
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	start = runtime.buildStronghold(4321, 0, 0, router)
	if start == nil || len(start.pieces) == 0 || start.pieces[0].stronghold == nil {
		t.Fatal("要塞生成器没有产生精确片段")
	}
	var portalPiece *structurePiece
	for i := range start.pieces {
		if start.pieces[i].stronghold != nil && start.pieces[i].stronghold.kind == shPortalRoom {
			portalPiece = &start.pieces[i]
			break
		}
	}
	if portalPiece == nil {
		t.Fatal("要塞没有传送门房片段")
	}
	portal := portalPiece.stronghold
	var frames [][3]int
	minCX, maxCX := floorDiv(portal.box.minX, 16), floorDiv(portal.box.maxX, 16)
	minCZ, maxCZ := floorDiv(portal.box.minZ, 16), floorDiv(portal.box.maxZ, 16)
	for cx := minCX; cx <= maxCX; cx++ {
		for cz := minCZ; cz <= maxCZ; cz++ {
			chunk := NewGeneratedChunk(cx, cz, router.setting.MinY, router.setting.Height)
			placeStrongholdPiece(chunk, *portalPiece, newLegacyRandom(4321))
			chunk.ForEachBlock(func(lx, y, lz int, b SurfaceBlock) {
				if b.Name == "minecraft:end_portal_frame" {
					frames = append(frames, [3]int{cx*16 + lx, y, cz*16 + lz})
				}
			})
			chunk.Release()
		}
	}
	if len(frames) != 12 {
		t.Fatalf("末地传送门框架 = %d, want 12", len(frames))
	}
	minX, maxX, minZ, maxZ := frames[0][0], frames[0][0], frames[0][2], frames[0][2]
	for _, frame := range frames {
		minX = min(minX, frame[0])
		maxX = max(maxX, frame[0])
		minZ = min(minZ, frame[2])
		maxZ = max(maxZ, frame[2])
	}
	midX, midZ := (minX+maxX)/2, (minZ+maxZ)/2
	for _, frame := range frames {
		dx, dz := frame[0]-midX, frame[2]-midZ
		if dx < 0 {
			dx = -dx
		}
		if dz < 0 {
			dz = -dz
		}
		if dx == 2 && dz == 2 {
			t.Fatalf("末地传送门四角不应有框架：%v", frame)
		}
	}
}

func TestConcentricRingOrigins(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	index := -1
	for i, set := range runtime.sets {
		if set.Name == "minecraft:strongholds" {
			index = i
			break
		}
	}
	if index < 0 {
		t.Fatal("缺少 strongholds 结构集")
	}
	origins := runtime.ringOrigins(4321, index, runtime.sets[index])
	if len(origins) != runtime.sets[index].Count {
		t.Fatalf("要塞环数量 = %d, want %d", len(origins), runtime.sets[index].Count)
	}
	if origins[0] == origins[1] {
		t.Fatal("要塞环原点重复")
	}
}

func TestMineshaftFrequencyFilter(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	var set structureSetDefinition
	found := false
	for _, candidate := range runtime.sets {
		if candidate.Name == "minecraft:mineshafts" {
			set, found = candidate, true
			break
		}
	}
	if !found {
		t.Fatal("缺少 mineshafts 结构集")
	}
	allowed := 0
	const samples = 20000
	for i := 0; i < samples; i++ {
		if structureFrequencyAllows(4321, set, i, i*3) {
			allowed++
		}
	}
	if allowed == 0 || allowed > samples/20 {
		t.Fatalf("矿洞频率过滤结果异常：%d/%d", allowed, samples)
	}
}

func TestBeardThinFillsSupportBelowTemplate(t *testing.T) {
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:stone_bricks"}},
		Blocks:  []templateBlock{{Pos: [3]int{0, 0, 0}, State: 0}},
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := 40; y <= 50; y++ {
				chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:stone"})
			}
		}
	}
	piece := structurePiece{origin: [3]int{8, 64, 8}, template: template, terrainAdaptation: "minecraft:beard_thin"}
	adaptStructureTerrain(chunk, piece)
	for y := 51; y < 64; y++ {
		if got := chunk.BlockAt(8, y, 8).Name; got != "minecraft:stone" {
			t.Fatalf("beard_thin 支撑 y=%d = %s", y, got)
		}
	}
}

func TestJigsawFinalStateReplacesJigsaw(t *testing.T) {
	template := &structureTemplate{
		Size:    [3]int{1, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:jigsaw"}},
		Blocks: []templateBlock{{
			Pos: [3]int{0, 0, 0}, State: 0,
			NBT: nbtCompound{"id": "minecraft:jigsaw", "final_state": "minecraft:oak_planks"},
		}},
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplate(chunk, template, 2, 64, 3, rotateNone, false, newLegacyRandom(1))
	if got := chunk.BlockAt(2, 64, 3).Name; got != "minecraft:oak_planks" {
		t.Fatalf("jigsaw final_state = %s", got)
	}
}

func TestStructureStartStoreRoundTrip(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	runtime.SetStructureCacheDir(t.TempDir())
	defer runtime.SetStructureCacheDir("")
	key := structureStartKey{seed: 1, set: 2, originX: -3, originZ: 4}
	start := &structureStart{pieces: []structurePiece{{
		name:             "test",
		origin:           [3]int{1, 2, 3},
		size:             [3]int{1, 1, 1},
		groundLevelDelta: 3,
		blocks: []structureBlockPlacement{{
			pos: [3]int{1, 2, 3}, state: SurfaceBlock{Name: "minecraft:stone"},
			entity: &GeneratedBlockEntity{Type: "minecraft:chest", Items: []GeneratedItem{{Name: "minecraft:apple", Count: 2}}},
		}},
	}}}
	runtime.startStore().save(key, start)
	loaded, ok := runtime.startStore().load(key, runtime)
	if !ok || len(loaded.pieces) != 1 || len(loaded.pieces[0].blocks) != 1 {
		t.Fatalf("loaded = %#v, ok=%v", loaded, ok)
	}
	if loaded.pieces[0].groundLevelDelta != 3 {
		t.Fatalf("groundLevelDelta = %d, want 3", loaded.pieces[0].groundLevelDelta)
	}
	if got := loaded.pieces[0].blocks[0].state.Name; got != "minecraft:stone" {
		t.Fatalf("state = %s", got)
	}
	if loaded.pieces[0].blocks[0].entity == nil || len(loaded.pieces[0].blocks[0].entity.Items) != 1 {
		t.Fatal("方块实体没有持久化")
	}
}

func TestStructureMarkersCreateChestSentryAndElytra(t *testing.T) {
	template := &structureTemplate{
		Size:    [3]int{3, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:structure_block"}},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0, NBT: nbtCompound{"metadata": "Chest"}},
			{Pos: [3]int{1, 0, 0}, State: 0, NBT: nbtCompound{"metadata": "Sentry"}},
			{Pos: [3]int{2, 0, 0}, State: 0, NBT: nbtCompound{"metadata": "Elytra"}},
		},
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplate(chunk, template, 0, 64, 0, rotateNone, false, newLegacyRandom(2))
	if chunk.BlockAt(0, 64, 0).Name != "minecraft:chest" {
		t.Fatal("Chest 标记没有放置箱子")
	}
	if entity, ok := chunk.BlockEntityAt(0, 64, 0); !ok || entity.LootTable != "minecraft:chests/end_city_treasure" {
		t.Fatalf("箱子战利品 = %+v ok=%v", entity, ok)
	}
	var sentry, elytra bool
	chunk.ForEachEntity(func(entity GeneratedEntity) {
		if entity.Type == "minecraft:shulker" {
			sentry = true
		}
		if entity.Type == "minecraft:item_frame" && entity.Item == "minecraft:elytra" {
			elytra = true
		}
	})
	if !sentry || !elytra {
		t.Fatalf("生成实体 sentry=%v elytra=%v", sentry, elytra)
	}
}

func TestGeneratedBlockEntityParsesSpawnerAndSign(t *testing.T) {
	spawner, ok := generatedBlockEntityFromNBT("minecraft:spawner", nbtCompound{
		"id":        "minecraft:spawner",
		"SpawnData": nbtCompound{"entity": nbtCompound{"id": "minecraft:silverfish"}},
		"Delay":     int16(20), "MinSpawnDelay": int32(200), "MaxSpawnDelay": int32(800),
	})
	if !ok || spawner.SpawnerEntity != "minecraft:silverfish" || spawner.SpawnerMinDelay != 200 {
		t.Fatalf("spawner = %+v ok=%v", spawner, ok)
	}
	sign, ok := generatedBlockEntityFromNBT("minecraft:sign", nbtCompound{
		"id":         "minecraft:sign",
		"front_text": nbtCompound{"messages": []any{`{"text":"line1"}`, `{"text":"line2"}`, `""`, `""`}},
	})
	if !ok || sign.FrontText[0] != "line1" || sign.FrontText[1] != "line2" {
		t.Fatalf("sign = %+v ok=%v", sign, ok)
	}
}

func TestRotateSurfaceBlockDirections(t *testing.T) {
	state := SurfaceBlock{Name: "minecraft:oak_door", Properties: map[string]string{"facing": "north", "hinge": "left"}}
	rotated := rotateSurfaceBlock(state, rotateClockwise90, false)
	if rotated.Properties["facing"] != "east" || rotated.Properties["hinge"] != "left" {
		t.Fatalf("rotated = %+v", rotated.Properties)
	}
	mirrored := rotateSurfaceBlock(state, rotateNone, true)
	if mirrored.Properties["hinge"] != "right" {
		t.Fatalf("mirrored = %+v", mirrored.Properties)
	}
	axis := rotateSurfaceBlock(SurfaceBlock{Name: "minecraft:oak_log", Properties: map[string]string{"axis": "x"}}, rotateClockwise90, false)
	if axis.Properties["axis"] != "z" {
		t.Fatalf("axis = %v", axis.Properties["axis"])
	}
}

func TestCappedRuleProcessorLimitsChanges(t *testing.T) {
	clone := &structureTemplate{
		Palette: []SurfaceBlock{{Name: "minecraft:stone"}},
		Blocks:  make([]templateBlock, 6),
	}
	rule := encodedRule{OutputState: json.RawMessage(`{"Name":"minecraft:dirt"}`)}
	rule.InputPredicate.PredicateType = "minecraft:always_true"
	rules := []encodedRule{rule}
	applyRules(clone, rules, newLegacyRandom(1), 2)
	dirt, stone := 0, 0
	for _, block := range clone.Blocks {
		switch clone.Palette[block.State].Name {
		case "minecraft:dirt":
			dirt++
		case "minecraft:stone":
			stone++
		}
	}
	if dirt != 2 || stone != 4 {
		t.Fatalf("capped rule 改写 dirt=%d stone=%d, want 2/4", dirt, stone)
	}
}

// TestJigsawPieceBoundingBox 验证 jigsaw 片段的 3D 包围盒碰撞，
// 并覆盖持久化后没有 template、只有 size 的片段。
func TestJigsawPieceBoundingBox(t *testing.T) {
	template := &structureTemplate{Size: [3]int{4, 3, 4}}
	a := structurePiece{origin: [3]int{0, 0, 0}, template: template}
	b := structurePiece{origin: [3]int{3, 0, 0}, template: template}
	c := structurePiece{origin: [3]int{4, 0, 0}, template: template}
	if !overlapsAny(b, []structurePiece{a}) {
		t.Fatal("overlapping pieces were not detected")
	}
	if overlapsAny(c, []structurePiece{a}) {
		t.Fatal("touching pieces should not count as overlap")
	}
	materialized := structurePiece{origin: [3]int{1, 1, 1}, size: [3]int{4, 3, 4}}
	if !overlapsAny(materialized, []structurePiece{a}) {
		t.Fatal("materialized piece without template was not checked")
	}
}

// TestProcessorListDataCoverage 验证内置数据包所有 processor_type 都有运行时实现。
func TestProcessorListDataCoverage(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	supported := map[string]bool{
		"minecraft:block_rot": true, "minecraft:protected_blocks": true,
		"minecraft:block_ignore": true, "minecraft:rule": true, "minecraft:capped": true,
	}
	seen := 0
	for name, raw := range data.ProcessorLists {
		var list encodedProcessorList
		if err := json.Unmarshal(raw, &list); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, processor := range list.Processors {
			seen++
			if !supported[qualify(processor.Type)] {
				t.Fatalf("%s: unsupported processor %s", name, processor.Type)
			}
		}
	}
	if seen == 0 {
		t.Fatal("no processor entries found")
	}
}

// TestEndCityRecursiveAssembly 验证末地城塔楼/桥梁递归能够展开出多种片段。
func TestEndCityRecursiveAssembly(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	bridge, tower, ship := false, false, false
	for seed := int64(0); seed < 80 && !(bridge && tower && ship); seed++ {
		start := runtime.buildEndCity(seed, 200, 200, router)
		if start == nil {
			continue
		}
		for _, piece := range start.pieces {
			if strings.Contains(piece.name, "bridge_") {
				bridge = true
			}
			if strings.Contains(piece.name, "tower_") {
				tower = true
			}
			if strings.HasSuffix(piece.name, "/ship") {
				ship = true
			}
		}
	}
	if !bridge || !tower || !ship {
		t.Fatalf("end city recursive pieces: bridge=%v tower=%v ship=%v", bridge, tower, ship)
	}
}

func TestBeardBoxForPiece(t *testing.T) {
	piece := structurePiece{origin: [3]int{10, 60, -4}, size: [3]int{3, 4, 5}}
	box, ok := beardBoxForPiece(piece)
	if !ok {
		t.Fatal("带 size 的片段应生成包围盒")
	}
	want := beardBox{MinX: 10, MinY: 60, MinZ: -4, MaxX: 12, MaxY: 63, MaxZ: 0}
	if box != want {
		t.Fatalf("beardBoxForPiece = %+v, want %+v", box, want)
	}
}

func TestBeardifierForChunkRequiresStructures(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	router.SetStructuresEnabled(false)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	if beard := router.BeardifierForChunk(chunk, nil); beard != nil {
		t.Fatal("关闭结构时不应生成 Beardifier")
	}
}

// TestStructureGenerationRandomUsesLargeFeatureSeed 锁定结构起点选择随机流：
// 原版 Structure.GenerationContext.makeRandom 只使用 worldSeed + 结构起点
// 区块坐标，不混入结构集 salt/坐标哈希。村庄参考区块 (-136,73) 的权重选择
// 必须落在最后一个 village_taiga 候选；旧实现会先选中 village_plains。
func TestStructureGenerationRandomUsesLargeFeatureSeed(t *testing.T) {
	random := newLegacyRandom(0)
	random.setLargeFeatureSeed(4321, -136, 73)
	if got := random.nextIntBounded(5); got != 4 {
		t.Fatalf("结构选择随机值 = %d, want 4", got)
	}
}

func TestNetherFortressBuildsBridgeSpawnerAndWart(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	start := runtime.buildFortress(4321, 6, 4, structureDefinition{Type: "minecraft:fortress"}, router)
	if start == nil || len(start.pieces) < 100 {
		t.Fatalf("fortress pieces = %v, want 1.21.11 NetherFortressPieces 展开结果", len(start.pieces))
	}
	// 1.21.11 种子 4321、起点 chunk (6,4) 的确定性生成结果（与官方
	// NetherFortressPieces 逐片段核对）：根桥方向北、box 98,62,66..116,71,84。
	root := start.pieces[0].fortress
	if root == nil || root.kind != fortBridgeCrossing || root.dir != fortNorth ||
		root.box != (fortBox{98, 62, 66, 116, 71, 84}) {
		t.Fatalf("fortress root = %+v", root)
	}
	var spawnerPiece, stalkPiece, chestPiece *fortressPieceData
	for i := range start.pieces {
		p := start.pieces[i].fortress
		if p == nil {
			t.Fatal("fortress piece 缺少专用 postProcess 数据")
		}
		switch p.kind {
		case fortMonsterThrone:
			if spawnerPiece == nil {
				spawnerPiece = p
			}
		case fortCastleStalkRoom:
			if stalkPiece == nil {
				stalkPiece = p
			}
		}
		if p.hasChest && chestPiece == nil &&
			(p.kind == fortCastleSmallCorridorLeftTurn || p.kind == fortCastleSmallCorridorRightTurn) {
			chestPiece = p
		}
	}
	if spawnerPiece == nil || stalkPiece == nil || chestPiece == nil {
		t.Fatalf("fortress 缺少关键片段 spawner=%v stalk=%v chest=%v", spawnerPiece != nil, stalkPiece != nil, chestPiece != nil)
	}
	// 渲染包含指定片段的单个区块，验证 postProcess 实际写入方块与方块实体。
	renderChunk := func(piece *fortressPieceData, lx, ly, lz int) (*GeneratedChunk, int, int, int) {
		tmp := &fortressEmitter{data: piece}
		wx, wy, wz := tmp.worldPos(lx, ly, lz)
		cx, cz := floorDiv(wx, 16), floorDiv(wz, 16)
		chunk := NewGeneratedChunk(cx, cz, router.setting.MinY, router.setting.Height)
		floorY := wy - 8
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				chunk.SetBlock(cx*16+x, floorY, cz*16+z, SurfaceBlock{Name: "minecraft:netherrack"})
			}
		}
		for i := range start.pieces {
			q := start.pieces[i]
			if q.fortress == nil {
				continue
			}
			b := q.fortress.box
			if b.maxX < cx*16 || b.minX >= cx*16+16 || b.maxZ < cz*16 || b.minZ >= cz*16+16 {
				continue
			}
			placeFortressPiece(chunk, nil, q)
		}
		return chunk, wx, wy, wz
	}
	chunk, wx, wy, wz := renderChunk(spawnerPiece, 3, 5, 5)
	if got := chunk.BlockAt(wx, wy, wz).Name; got != "minecraft:spawner" {
		t.Fatalf("MonsterThrone spawner block = %q, want minecraft:spawner", got)
	}
	if be, ok := chunk.BlockEntityAt(wx, wy, wz); !ok || be.SpawnerEntity != "minecraft:blaze" {
		t.Fatalf("MonsterThrone spawner entity = %+v ok=%v, want blaze", be, ok)
	}
	// CastleStalkRoom 的下界疣园：local (3,5,4) 为 nether_wart，其下为 soul_sand。
	chunk, wx, wy, wz = renderChunk(stalkPiece, 3, 5, 4)
	if got := chunk.BlockAt(wx, wy, wz).Name; got != "minecraft:nether_wart" {
		t.Fatalf("CastleStalkRoom nether wart = %q, want minecraft:nether_wart", got)
	}
	below := chunk.BlockAt(wx, wy-1, wz).Name
	if below != "minecraft:soul_sand" {
		t.Fatalf("CastleStalkRoom wart 下方 = %q, want soul_sand", below)
	}
	// 带 Chest 标记的小走廊片段：验证箱子方块与下界桥战利品表。
	chestX, chestY, chestZ := 1, 2, 3
	if chestPiece.kind == fortCastleSmallCorridorLeftTurn {
		chestX = 3
	}
	chunk, wx, wy, wz = renderChunk(chestPiece, chestX, chestY, chestZ)
	if got := chunk.BlockAt(wx, wy, wz).Name; got != "minecraft:chest" {
		t.Fatalf("fortress chest = %q, want minecraft:chest", got)
	}
	if be, ok := chunk.BlockEntityAt(wx, wy, wz); !ok || be.LootTable != "minecraft:chests/nether_bridge" {
		t.Fatalf("fortress chest entity = %+v ok=%v", be, ok)
	}
}
func TestNetherFossilUsesOfficialTemplate(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	start := runtime.buildNetherFossil(4321, 4, 0, runtime.defs["minecraft:nether_fossil"], router)
	if start == nil || len(start.pieces) != 1 || start.pieces[0].template == nil {
		t.Fatal("nether fossil did not build")
	}
	piece := start.pieces[0]
	if got := piece.templateName; got != "minecraft:nether_fossils/fossil_3" {
		t.Fatalf("unexpected fossil template %q", got)
	}
	// fhw.a 先取旋转再选模板；原版模板旋转绕起点 pos 枢轴，gmcs 包围盒
	// 坐标系需要把 origin 反向平移 (sizeZ-1)，故 originX 从 71 变为 70。
	if piece.origin != [3]int{70, 67, 9} || piece.rotation != rotateClockwise90 || piece.mirror {
		t.Fatalf("unexpected fossil placement origin=%v rotation=%v mirror=%v", piece.origin, piece.rotation, piece.mirror)
	}
	if piece.terrainAdaptation != "minecraft:beard_thin" || piece.groundLevelDelta != 0 || piece.projection != "rigid" {
		t.Fatalf("unexpected fossil beard metadata terrain=%q delta=%d projection=%q",
			piece.terrainAdaptation, piece.groundLevelDelta, piece.projection)
	}
}

func TestSinglePoolElementPlacesTemplateAir(t *testing.T) {
	if !poolElementPlacesAir(templatePoolElementDef{Type: "minecraft:single_pool_element"}) {
		t.Fatal("single_pool_element 应写入模板 air")
	}
	if poolElementPlacesAir(templatePoolElementDef{Type: "minecraft:legacy_single_pool_element"}) {
		t.Fatal("legacy_single_pool_element 应忽略模板 air")
	}
	template, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	data, err := template.ParsedTemplate("minecraft:bastion/treasure/ramparts/top_wall")
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 49, 0, 256)
	// 在模板 air 落点预置下界岩，验证 SinglePoolElement 会清除为 air。
	for x := 0; x < 16; x++ {
		for z := 784; z < 800; z++ {
			chunk.SetBlock(x, 85, z, SurfaceBlock{Name: "minecraft:netherrack"})
		}
	}
	placedAir := false
	for _, bl := range data.Blocks {
		if data.Palette[bl.State].Name != "minecraft:air" {
			continue
		}
		pos := transformTemplatePos(bl.Pos, data.Size, rotateCounterClockwise90, false)
		x, y, z := 5+pos[0], 84+pos[1], 790+pos[2]
		if x >= 0 && x < 16 && y == 85 && z >= 784 && z < 800 {
			placedAir = true
			break
		}
	}
	if !placedAir {
		t.Fatal("测试模板未找到目标区域的 air 方块")
	}
	placeTemplateWithWorldProjectionAnchor(chunk, nil, data, 5, 84, 790, rotateCounterClockwise90, false, newLegacyRandom(1), nil, "rigid", [3]int{0, 32, 0}, true)
	cleared := false
	for x := 0; x < 16; x++ {
		for z := 784; z < 800; z++ {
			if chunk.BlockAt(x, 85, z).Name == "minecraft:air" {
				cleared = true
			}
		}
	}
	if !cleared {
		t.Fatal("placeAir=true 时模板 air 未清除预置方块")
	}
}

func TestBastionJigsawFinalStateRunsProcessor(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	router.SetFeaturesEnabled(false)
	chunk, err := router.GenerateChunk(0, 45)
	if err != nil {
		t.Fatal(err)
	}
	// jigsaw 标记先被 JigsawReplacementProcessor 替换为 final_state，
	// 再交给 high_wall rule processor；旧实现跳过规则会留下原始
	// polished_blackstone_bricks。
	if got := chunk.BlockAt(12, 32, 732).Name; got != "minecraft:cracked_polished_blackstone_bricks" {
		t.Fatalf("bastion jigsaw marker block = %q, want cracked_polished_blackstone_bricks", got)
	}
}

func TestNetherFossilPlacesDriedGhast(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	start := runtime.buildNetherFossil(4321, 4, 0, runtime.defs["minecraft:nether_fossil"], router)
	if start == nil || len(start.pieces) != 1 {
		t.Fatal("nether fossil did not build")
	}
	chunk := NewGeneratedChunk(4, 0, 0, 256)
	postProcessNetherFossil(chunk, start.pieces[0], 4321)
	if got := chunk.BlockAt(70, 67, 10).Name; got != "minecraft:dried_ghast" {
		t.Fatalf("fossil dried_ghast = %q, want minecraft:dried_ghast", got)
	}
}

func TestRuinedPortalUsesOfficialTemplate(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	start := runtime.buildRuinedPortal(4321, 0, 0, router)
	if start == nil || len(start.pieces) != 1 || start.pieces[0].template == nil {
		t.Fatal("ruined portal did not build")
	}
	if !strings.HasPrefix(start.pieces[0].templateName, "minecraft:ruined_portal/") {
		t.Fatalf("unexpected ruined portal template %q", start.pieces[0].templateName)
	}
}

func TestBastionRemnantUsesJigsawRuntime(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	setIndex := -1
	for i, set := range runtime.sets {
		for _, structure := range set.Structures {
			if structure.Name == "minecraft:bastion_remnant" {
				setIndex = i
				break
			}
		}
		if setIndex >= 0 {
			break
		}
	}
	if setIndex < 0 {
		t.Fatal("bastion_remnant structure set missing")
	}
	// 堡垒只生成在 nether_wastes；先找该群系区块，不能假设 (0,0)
	// 在修正下界 climate 随机流后仍是 nether_wastes。
	originX, originZ := 0, 0
	foundBiome := false
	for cx := -8; cx <= 8 && !foundBiome; cx++ {
		for cz := -8; cz <= 8; cz++ {
			if biomes.BiomeAtBlock(cx*16+8, 64, cz*16+8) == "minecraft:nether_wastes" {
				originX, originZ, foundBiome = cx, cz, true
				break
			}
		}
	}
	if !foundBiome {
		t.Skip("nether_wastes biome not found in test radius")
	}
	for seed := int64(1); seed < 200; seed++ {
		start := runtime.buildStart(seed, setIndex, originX, originZ, biomes, router)
		if start == nil || len(start.pieces) == 0 {
			continue
		}
		if strings.HasPrefix(start.pieces[0].templateName, "minecraft:bastion/") {
			return
		}
	}
	t.Fatal("bastion remnant did not produce a bastion template")
}

func TestBuriedTreasureAndShipwreckBuild(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	buried := runtime.buildBuriedTreasure(4321, 0, 0, router)
	if buried == nil || len(buried.pieces) != 1 || len(buried.pieces[0].blocks) != 1 {
		t.Fatal("buried treasure did not build")
	}
	if got := buried.pieces[0].blocks[0].entity; got == nil || got.LootTable != "minecraft:chests/buried_treasure" {
		t.Fatalf("buried treasure loot = %+v", got)
	}
	ship := runtime.buildShipwreck(4321, 0, 0, router)
	if ship == nil || len(ship.pieces) != 1 || ship.pieces[0].template == nil {
		t.Fatal("shipwreck did not build")
	}
}

func TestLocateStrongholdConcentric(t *testing.T) {
	x, z, ok := LocateStructure(4321, "minecraft:overworld", "minecraft:stronghold", 0, 0, 12)
	if !ok {
		t.Fatal("stronghold not located")
	}
	if x == 0 && z == 0 {
		t.Fatal("stronghold returned origin")
	}
}

func TestRemainingCustomStructureBuilders(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name  string
		build func() *structureStart
	}{
		{"igloo", func() *structureStart { return runtime.buildIgloo(4321, 0, 0, router) }},
		{"mansion", func() *structureStart { return runtime.buildWoodlandMansion(4321, 0, 0, router) }},
		{"desert_pyramid", func() *structureStart { return runtime.buildDesertPyramid(4321, 0, 0, router) }},
		{"jungle_temple", func() *structureStart { return runtime.buildJungleTemple(4321, 0, 0, router) }},
		{"ocean_monument", func() *structureStart { return runtime.buildOceanMonument(4321, 0, 0, router) }},
		{"ocean_ruin", func() *structureStart { return runtime.buildOceanRuin(4321, 0, 0, router) }},
		{"swamp_hut", func() *structureStart { return runtime.buildSwampHut(4321, 0, 0, router) }},
	}
	for _, c := range cases {
		start := c.build()
		if start == nil || len(start.pieces) == 0 {
			t.Fatalf("%s did not build", c.name)
		}
	}
}

func TestAllOfficialStructuresBuild(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	endRouter, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	for name, def := range runtime.defs {
		var start *structureStart
		switch def.Type {
		case "minecraft:end_city":
			start = runtime.buildEndCity(4321, 0, 0, endRouter)
		case "minecraft:mineshaft":
			start = runtime.buildMineshaft(4321, 0, 0, def, router)
		case "minecraft:stronghold":
			start = runtime.buildStronghold(4321, 0, 0, router)
		case "minecraft:fortress":
			start = runtime.buildFortress(4321, 0, 0, def, router)
		case "minecraft:nether_fossil":
			start = runtime.buildNetherFossil(4321, 0, 0, def, router)
		case "minecraft:ruined_portal":
			start = runtime.buildRuinedPortal(4321, 0, 0, router)
		case "minecraft:buried_treasure":
			start = runtime.buildBuriedTreasure(4321, 0, 0, router)
		case "minecraft:shipwreck":
			start = runtime.buildShipwreck(4321, 0, 0, router)
		case "minecraft:igloo":
			start = runtime.buildIgloo(4321, 0, 0, router)
		case "minecraft:woodland_mansion":
			start = runtime.buildWoodlandMansion(4321, 0, 0, router)
		case "minecraft:desert_pyramid":
			start = runtime.buildDesertPyramid(4321, 0, 0, router)
		case "minecraft:jungle_temple":
			start = runtime.buildJungleTemple(4321, 0, 0, router)
		case "minecraft:ocean_monument":
			start = runtime.buildOceanMonument(4321, 0, 0, router)
		case "minecraft:ocean_ruin":
			start = runtime.buildOceanRuin(4321, 0, 0, router)
		case "minecraft:swamp_hut":
			start = runtime.buildSwampHut(4321, 0, 0, router)
		default:
			// 通用 jigsaw：具体变体是否在原点被选中取决于群系/权重；
			// 这里检查结构定义和起点池已解析，实际生成由建筑参考测试覆盖。
			if def.Type == "minecraft:jigsaw" {
				if def.StartPool == "" {
					t.Fatalf("jigsaw 结构 %s 缺少 start_pool", name)
				}
				continue
			}
			t.Fatalf("结构 %s 的类型 %s 没有生成器", name, def.Type)
		}
		if start == nil || len(start.pieces) == 0 {
			t.Fatalf("结构 %s (%s) 无法生成", name, def.Type)
		}
	}
}

// TestJigsawStartsDoNotMirror 验证 jigsaw 起点/连接只使用旋转，不消耗
// 额外的 mirror 随机数；这对应 1.21.11 JigsawPlacement 的 Rotation-only 语义。
func TestJigsawStartsDoNotMirror(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	for i, set := range runtime.sets {
		if set.Name != "minecraft:villages" {
			continue
		}
		start := runtime.cachedStart(4321, i, -136, 73, biomes, router)
		if start == nil {
			t.Fatal("village start missing")
		}
		for _, piece := range start.pieces {
			if piece.mirror {
				t.Fatalf("jigsaw piece %s was mirrored", piece.templateName)
			}
		}
		return
	}
	t.Fatal("villages set missing")
}

// TestBeardifierIncludesAllPieceBoxes 验证非地形调整片段也进入 Beardifier
// 的 pieces 列表，参与 bury 的 *0.4 项。
func TestBeardifierIncludesAllPieceBoxes(t *testing.T) {
	box := beardBox{MinX: 0, MinY: 0, MinZ: 0, MaxX: 4, MaxY: 4, MaxZ: 4}
	beard := NewBeardifier(nil, []beardBox{box})
	if beard == nil {
		t.Fatal("包含片段时 Beardifier 不应为空")
	}
	if got := beard.Offset(2, 2, 2); got == 0 {
		t.Fatal("片段子盒没有产生 bury 偏移")
	}
}

// TestVillageStartTemplateAndBellPosition 锁定正式参考 (种子 4321,
// 村庄起点区块 -136,73)：原版起点是 plains_fountain_01，NONE 旋转，
// origin 为区块最小角；bell 位于 (-2172,73,1170)。
func TestVillageStartTemplateAndBellPosition(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	setIndex := -1
	for i, set := range runtime.sets {
		if set.Name == "minecraft:villages" {
			setIndex = i
			break
		}
	}
	if setIndex < 0 {
		t.Fatal("缺少 villages 结构集")
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	start := runtime.cachedStart(4321, setIndex, -136, 73, biomes, router)
	if start == nil || len(start.pieces) == 0 {
		t.Fatal("村庄起点未生成")
	}
	first := start.pieces[0]
	if first.templateName != "minecraft:village/plains/town_centers/plains_fountain_01" {
		t.Fatalf("村庄起点模板 = %q", first.templateName)
	}
	if first.origin != [3]int{-2176, 71, 1168} || first.rotation != rotateNone {
		t.Fatalf("村庄起点 origin/rotation = %v/%v", first.origin, first.rotation)
	}
	if len(start.pieces) != 174 {
		t.Fatalf("村庄子片段数 = %d，官方参考为 174", len(start.pieces))
	}
	const streetTemplate = "minecraft:village/plains/streets/crossroad_03"
	streetPosition := [3]int{-2180, 70, 1167}
	streetMatches := 0
	for _, piece := range start.pieces {
		if piece.templateName != streetTemplate || piece.position != streetPosition {
			continue
		}
		streetMatches++
		// PoolElementStructurePiece rebuilds its bounds from the template when loaded from NBT.
		box := runtime.jigsawElementBox(piece.element, piece.template, piece.position, piece.rotation)
		if box != (jigsawRect{minX: -2180, minY: 70, minZ: 1152, maxX: -2165, maxY: 71, maxZ: 1167}) || piece.rotation != rotateCounterClockwise90 {
			t.Fatalf("official street template box/rotation = %v/%v", box, piece.rotation)
		}
	}
	if streetMatches != 1 {
		t.Fatalf("官方街道片段匹配数 = %d，want 1", streetMatches)
	}
	for _, block := range first.template.Blocks {
		if block.State >= 0 && block.State < len(first.template.Palette) &&
			first.template.Palette[block.State].Name == "minecraft:bell" {
			pos := [3]int{first.origin[0] + block.Pos[0], first.origin[1] + block.Pos[1], first.origin[2] + block.Pos[2]}
			if pos != [3]int{-2172, 73, 1170} {
				t.Fatalf("bell = %v", pos)
			}
			return
		}
	}
	t.Fatal("起点模板没有 bell")
}

// TestTemplatePlacementBlockEntities 验证模板放置链路本身会创建箱子、
// 刷怪笼和告示牌方块实体，而不是只验证 NBT 解析函数。
func TestTemplatePlacementBlockEntities(t *testing.T) {
	template := &structureTemplate{
		Size: [3]int{3, 1, 1},
		Palette: []SurfaceBlock{
			{Name: "minecraft:chest"},
			{Name: "minecraft:spawner"},
			{Name: "minecraft:oak_sign"},
		},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0, NBT: nbtCompound{"id": "minecraft:chest", "LootTable": "minecraft:chests/abandoned_mineshaft"}},
			{Pos: [3]int{1, 0, 0}, State: 1, NBT: nbtCompound{
				"id":        "minecraft:spawner",
				"SpawnData": nbtCompound{"entity": nbtCompound{"id": "minecraft:silverfish"}},
			}},
			{Pos: [3]int{2, 0, 0}, State: 2, NBT: nbtCompound{
				"id":         "minecraft:sign",
				"front_text": nbtCompound{"messages": []any{`{"text":"a"}`, `{"text":"b"}`, `""`, `""`}},
			}},
		},
	}
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	placeTemplate(chunk, template, 2, 64, 3, rotateNone, false, newLegacyRandom(1))
	chest, ok := chunk.BlockEntityAt(2, 64, 3)
	if !ok || chest.Type != "minecraft:chest" || chest.LootTable != "minecraft:chests/abandoned_mineshaft" {
		t.Fatalf("chest entity = %+v ok=%v", chest, ok)
	}
	spawner, ok := chunk.BlockEntityAt(3, 64, 3)
	if !ok || spawner.SpawnerEntity != "minecraft:silverfish" {
		t.Fatalf("spawner entity = %+v ok=%v", spawner, ok)
	}
	sign, ok := chunk.BlockEntityAt(4, 64, 3)
	if !ok || sign.FrontText[0] != "a" || sign.FrontText[1] != "b" {
		t.Fatalf("sign entity = %+v ok=%v", sign, ok)
	}
}

func TestStructureStartCacheReloads(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	runtime.SetStructureCacheDir(t.TempDir())
	defer runtime.SetStructureCacheDir("")
	setIndex := -1
	for i, set := range runtime.sets {
		if set.Name == "minecraft:villages" {
			setIndex = i
			break
		}
	}
	if setIndex < 0 {
		t.Fatal("缺少 villages 结构集")
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, err := router.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	first := runtime.cachedStart(4321, setIndex, 52, 153, biomes, router)
	if first == nil || len(first.pieces) == 0 {
		t.Fatal("首次结构起点为空")
	}
	runtime.cacheMu.Lock()
	clear(runtime.cache)
	runtime.cacheOrder = runtime.cacheOrder[:0]
	runtime.cacheMu.Unlock()
	second := runtime.cachedStart(4321, setIndex, 52, 153, biomes, router)
	if second == nil || len(second.pieces) != len(first.pieces) {
		t.Fatalf("重载 piece 数 = %v, want %d", second, len(first.pieces))
	}
	if second.pieces[0].origin != first.pieces[0].origin ||
		second.pieces[0].templateName != first.pieces[0].templateName {
		t.Fatalf("重载起点 = %v %q, want %v %q",
			second.pieces[0].origin, second.pieces[0].templateName,
			first.pieces[0].origin, first.pieces[0].templateName)
	}
}

// TestRouterStructureContainsAt 验证结构片段包围盒查询：swamp_hut 中心坐标
// 命中，远离结构的坐标不命中。
func TestRouterStructureContainsAt(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	originX, originZ, ok := LocateStructure(4321, "minecraft:overworld", "minecraft:swamp_hut", 0, 0, 600)
	if !ok {
		t.Skip("seed 4321 附近没有 swamp_hut")
	}
	centerX, centerZ := originX*16+3, originZ*16+3
	if !router.StructureContainsAt("minecraft:swamp_hut", centerX, centerZ) {
		t.Fatalf("swamp_hut center (%d,%d) not inside structure", centerX, centerZ)
	}
	if router.StructureContainsAt("minecraft:swamp_hut", centerX+64, centerZ+64) {
		t.Fatalf("far position unexpectedly inside swamp_hut")
	}
	if router.StructureContainsAt("minecraft:woodland_mansion", centerX, centerZ) {
		t.Fatalf("swamp_hut position reported as woodland_mansion")
	}
	if !router.StructureIntersectsChunk("minecraft:swamp_hut", originX, originZ) {
		t.Fatalf("swamp_hut origin chunk (%d,%d) not reported as intersecting", originX, originZ)
	}
	if router.StructureIntersectsChunk("minecraft:swamp_hut", originX+64, originZ+64) {
		t.Fatalf("far chunk unexpectedly reported as intersecting swamp_hut")
	}
}

func TestFortressInlineStep7Visibility(t *testing.T) {
	if !isInlineStepStructure(chunkStructureEntry{step: 7, definition: structureDefinition{TerrainAdaptation: "none"}}) {
		t.Fatal("step 7 structure with adapt=none (fortress) should be inlined")
	}
	if !isInlineStepStructure(chunkStructureEntry{step: 7, definition: structureDefinition{}}) {
		t.Fatal("step 7 structure with empty adapt should be inlined")
	}
	if isInlineStepStructure(chunkStructureEntry{step: 7, definition: structureDefinition{TerrainAdaptation: "beard_box"}}) {
		t.Fatal("step 7 structure with beard_box (ancient_city) must not be inlined")
	}
	if isInlineStepStructure(chunkStructureEntry{step: 7, definition: structureDefinition{TerrainAdaptation: "beard_thin"}}) {
		t.Fatal("step 7 structure with beard_thin (nether_fossil) must not be inlined")
	}

	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:nether", 4321)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	// Base terrain: solid netherrack at y=40, air above.
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 40, z, SurfaceBlock{Name: "minecraft:netherrack"})
		}
	}
	world := router.newFeatureWorld(chunk)
	// Prior neighbor wrote basalt at (2, 46, 2) where fortress bridge places nether_bricks,
	// and basalt at (2, 43, 2) which should stop fortress down() pillar if visible via world.
	prior := map[biomeKey]uint16{
		makeBiomeKey(2, 46, 2): internBlock(SurfaceBlock{Name: "minecraft:basalt"}),
		makeBiomeKey(2, 43, 2): internBlock(SurfaceBlock{Name: "minecraft:basalt"}),
	}
	world.setPrior(prior)

	piece := structurePiece{
		fortress: &fortressPieceData{
			kind: fortBridgeStraight,
			dir:  fortSouth,
			box:  fortBox{minX: 0, minY: 45, minZ: 0, maxX: 4, maxY: 54, maxZ: 18},
		},
	}
	placeFortressPiece(chunk, world, piece)

	// Fortress bricks at (2, 48, 2) must be visible through world.BlockAt for subsequent step 7 features.
	if got := world.BlockAt(2, 48, 2).Name; got != "minecraft:nether_bricks" {
		t.Fatalf("world.BlockAt(2,48,2) = %q, want minecraft:nether_bricks", got)
	}
	// Fortress bricks at (2, 46, 2) must shadow prior basalt in world.BlockAt.
	if got := world.BlockAt(2, 46, 2).Name; got != "minecraft:nether_bricks" {
		t.Fatalf("world.BlockAt(2,46,2) = %q, want minecraft:nether_bricks shadowing prior", got)
	}
	// down() starts at y=44 (ly=-1): (2,44,2) is air -> filled with nether_bricks,
	// (2,43,2) is basalt in prior -> pillar stops above it, leaving (2,42,2) air.
	if got := world.BlockAt(2, 44, 2).Name; got != "minecraft:nether_bricks" {
		t.Fatalf("world.BlockAt(2,44,2) = %q, want minecraft:nether_bricks", got)
	}
	if got := world.BlockAt(2, 42, 2).Name; got != "minecraft:air" {
		t.Fatalf("world.BlockAt(2,42,2) = %q, want minecraft:air (pillar stopped by prior basalt at y=43)", got)
	}
}
