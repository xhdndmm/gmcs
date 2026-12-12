//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// aiRuinedPortalSurfaceTop 返回结构中心列 WORLD_SURFACE_WG 的顶端方块 y。
// 官方 RuinedPortalStructure 用 getBaseHeight(...) - 1 作为地表基准，等价于
// gmcs projectStartHeight(...) - 1。
func aiRuinedPortalSurfaceTop(runtime *structureRuntime, router *Router, piece structurePiece, heightmap string) int {
	return runtime.projectStartHeight(router, heightmap, piece.origin[0]+piece.size[0]/2, piece.origin[2]+piece.size[2]/2) - 1
}

// TestAiRuinedPortalSetupWeightSelection 验证 setups 从 ruined_portal*.json
// 真正解析，并按原版 weight 加权选择；单 setup 变体不参与随机选择。
func TestAiRuinedPortalSetupWeightSelection(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	def, ok := runtime.defs["minecraft:ruined_portal"]
	if !ok {
		t.Fatal("缺少 minecraft:ruined_portal 结构定义")
	}
	if len(def.RuinedPortalSetups) != 2 {
		t.Fatalf("ruined_portal setups = %d, want 2（standard 变体的 underground/on_land_surface）", len(def.RuinedPortalSetups))
	}
	if got := def.RuinedPortalSetups[0].Placement; got != ruinedPortalUnderground {
		t.Fatalf("setup[0].placement = %q, want %q", got, ruinedPortalUnderground)
	}
	if got := def.RuinedPortalSetups[1].Placement; got != ruinedPortalOnLandSurface {
		t.Fatalf("setup[1].placement = %q, want %q", got, ruinedPortalOnLandSurface)
	}
	if got := def.RuinedPortalSetups[0].Weight; got != 0.5 {
		t.Fatalf("underground weight = %v, want 0.5", got)
	}
	if got := def.RuinedPortalSetups[1].AirPocketProbability; got != 0.5 {
		t.Fatalf("on_land_surface air_pocket_probability = %v, want 0.5", got)
	}

	counts := map[string]int{}
	random := newLegacyRandom(0x5EED)
	for i := 0; i < 1024; i++ {
		setup := selectRuinedPortalSetup(def.RuinedPortalSetups, random)
		counts[setup.Placement]++
	}
	if counts[ruinedPortalUnderground] == 0 || counts[ruinedPortalOnLandSurface] == 0 {
		t.Fatalf("weight 0.5/0.5 的 setup 未同时出现：%v", counts)
	}

	weighted := []ruinedPortalSetup{
		{Placement: ruinedPortalUnderground, Weight: 1},
		{Placement: ruinedPortalOnLandSurface, Weight: 3},
	}
	counts = map[string]int{}
	random = newLegacyRandom(12345)
	for i := 0; i < 1024; i++ {
		setup := selectRuinedPortalSetup(weighted, random)
		counts[setup.Placement]++
	}
	if counts[ruinedPortalOnLandSurface] <= counts[ruinedPortalUnderground]*2 {
		t.Fatalf("1:3 权重未生效：%v", counts)
	}

	single := []ruinedPortalSetup{{Placement: ruinedPortalPartlyBuried, Weight: 1}}
	if got := selectRuinedPortalSetup(single, newLegacyRandom(99)).Placement; got != ruinedPortalPartlyBuried {
		t.Fatalf("单 setup 选择 = %q, want partly_buried", got)
	}
}

// TestAiRuinedPortalVariantSetups 验证 7 个 ruined_portal 群系变体的 setups
// 都从 data/structures.tar.gz 的 worldgen/structure/*.json 解析出来。
func TestAiRuinedPortalVariantSetups(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	cases := map[string][]string{
		"minecraft:ruined_portal":          {ruinedPortalUnderground, ruinedPortalOnLandSurface},
		"minecraft:ruined_portal_desert":   {ruinedPortalPartlyBuried},
		"minecraft:ruined_portal_jungle":   {ruinedPortalOnLandSurface},
		"minecraft:ruined_portal_mountain": {ruinedPortalInMountain, ruinedPortalOnLandSurface},
		"minecraft:ruined_portal_nether":   {ruinedPortalInNether},
		"minecraft:ruined_portal_ocean":    {ruinedPortalOnOceanFloor},
		"minecraft:ruined_portal_swamp":    {ruinedPortalOnOceanFloor},
	}
	for name, wants := range cases {
		def, ok := runtime.defs[name]
		if !ok {
			t.Fatalf("缺少结构定义 %s", name)
		}
		if len(def.RuinedPortalSetups) != len(wants) {
			t.Fatalf("%s setups = %d, want %d", name, len(def.RuinedPortalSetups), len(wants))
		}
		for index, want := range wants {
			if got := def.RuinedPortalSetups[index].Placement; got != want {
				t.Fatalf("%s setup[%d].placement = %q, want %q", name, index, got, want)
			}
		}
	}
}

// TestAiRuinedPortalPlacementOnGrassSurface 用平整草方块地表（顶端 y=63、
// 模板高 10）验证垂直放置公式：underground 整个模板不越过地表，
// partly_buried 底部下沉且顶部露出，on_land_surface 保持地表起点。
func TestAiRuinedPortalPlacementOnGrassSurface(t *testing.T) {
	const (
		surfaceTop     = 63
		templateHeight = 10
		worldMinY      = -64
	)
	tops := [4]int{surfaceTop, surfaceTop, surfaceTop, surfaceTop}

	underground := ruinedPortalFindSuitableY(newLegacyRandom(7), ruinedPortalUnderground, true,
		surfaceTop, templateHeight, worldMinY, tops)
	if underground >= surfaceTop {
		t.Fatalf("underground 起点 y=%d 落在地表 y=%d", underground, surfaceTop)
	}
	if underground+templateHeight > surfaceTop {
		t.Fatalf("underground 模板顶端 y=%d 高于地表 y=%d", underground+templateHeight, surfaceTop)
	}
	if underground < worldMinY+15 {
		t.Fatalf("underground 起点 y=%d 低于世界底部 +15", underground)
	}

	partlyBuried := ruinedPortalFindSuitableY(newLegacyRandom(7), ruinedPortalPartlyBuried, false,
		surfaceTop, templateHeight, worldMinY, tops)
	if partlyBuried >= surfaceTop {
		t.Fatalf("partly_buried 起点 y=%d 未下沉到地表 y=%d 以下", partlyBuried, surfaceTop)
	}
	if partlyBuried+templateHeight <= surfaceTop {
		t.Fatalf("partly_buried 模板顶端 y=%d 完全埋入地表 y=%d 以下", partlyBuried+templateHeight, surfaceTop)
	}

	if got := ruinedPortalFindSuitableY(newLegacyRandom(7), ruinedPortalOnLandSurface, true,
		surfaceTop, templateHeight, worldMinY, tops); got != surfaceTop {
		t.Fatalf("on_land_surface 起点 y=%d, want %d", got, surfaceTop)
	}
	if got := ruinedPortalFindSuitableY(newLegacyRandom(7), ruinedPortalOnOceanFloor, false,
		surfaceTop, templateHeight, worldMinY, tops); got != surfaceTop {
		t.Fatalf("on_ocean_floor 起点 y=%d, want %d", got, surfaceTop)
	}
	if got := ruinedPortalFindSuitableY(newLegacyRandom(7), ruinedPortalInMountain, true,
		surfaceTop, templateHeight, worldMinY, tops); got != surfaceTop-templateHeight {
		t.Fatalf("in_mountain 起点 y=%d, want %d", got, surfaceTop-templateHeight)
	}
	if got := ruinedPortalFindSuitableY(newLegacyRandom(7), ruinedPortalInNether, false,
		surfaceTop, templateHeight, worldMinY, tops); got < 27 || got > 100 {
		t.Fatalf("in_nether 起点 y=%d 不在 27..100", got)
	}
}

// TestAiRuinedPortalUndergroundStaysBelowGrassSurface 验证 standard ruined_portal
// 选中 underground setup 时，真实地形投影后的起点整体位于地表草方块之下。
func TestAiRuinedPortalUndergroundStaysBelowGrassSurface(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	def, ok := runtime.defs["minecraft:ruined_portal"]
	if !ok {
		t.Fatal("缺少 minecraft:ruined_portal 结构定义")
	}
	var seed int64 = -1
	for candidate := int64(0); candidate < 512; candidate++ {
		random := newRuinedPortalRandom(candidate, 1, 0)
		if selectRuinedPortalSetup(def.RuinedPortalSetups, random).Placement == ruinedPortalUnderground {
			seed = candidate
			break
		}
	}
	if seed < 0 {
		t.Fatal("512 个种子内没有选中 underground setup")
	}
	router := mustRouter(t, 4321)
	start := runtime.buildRuinedPortalWithDefinition(seed, 1, 0, def, router)
	if start == nil || len(start.pieces) == 0 {
		t.Fatal("underground ruined portal 未生成")
	}
	piece := start.pieces[0]
	surfaceTop := aiRuinedPortalSurfaceTop(runtime, router, piece, "WORLD_SURFACE_WG")
	if piece.origin[1] >= surfaceTop {
		t.Fatalf("underground 起点 y=%d 未低于地表 y=%d", piece.origin[1], surfaceTop)
	}
	if piece.origin[1]+piece.size[1] > surfaceTop {
		t.Fatalf("underground 模板顶端 y=%d 高于地表 y=%d", piece.origin[1]+piece.size[1], surfaceTop)
	}
}

// TestAiRuinedPortalPartlyBuriedSinksBelowSurface 验证沙漠 ruined_portal 的唯一
// setup（partly_buried）会按原版公式把起点沉到地表以下，而不是贴在地表。
func TestAiRuinedPortalPartlyBuriedSinksBelowSurface(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	def, ok := runtime.defs["minecraft:ruined_portal_desert"]
	if !ok {
		t.Fatal("缺少 minecraft:ruined_portal_desert 结构定义")
	}
	if len(def.RuinedPortalSetups) != 1 || def.RuinedPortalSetups[0].Placement != ruinedPortalPartlyBuried {
		t.Fatalf("desert setups = %+v, want 单个 partly_buried", def.RuinedPortalSetups)
	}
	router := mustRouter(t, 4321)
	start := runtime.buildRuinedPortalWithDefinition(4321, 0, 0, def, router)
	if start == nil || len(start.pieces) == 0 {
		t.Fatal("partly_buried ruined portal 未生成")
	}
	piece := start.pieces[0]
	surfaceTop := aiRuinedPortalSurfaceTop(runtime, router, piece, "WORLD_SURFACE_WG")
	if piece.origin[1] >= surfaceTop {
		t.Fatalf("partly_buried 起点 y=%d 未低于地表 y=%d", piece.origin[1], surfaceTop)
	}
}

// TestAiRuinedPortalLandSurfaceKeepsGrassOutsideTemplate 在草方块地表放置官方
// on_land_surface 模板，验证模板包围盒之外的草方块不会被改成石头/空气。
// 当前 gmcs 尚未实现原版 RuinedPortalPiece 的 netherrack 扩散 postProcess，
// 因此包围盒外不应出现任何额外写入。
func TestAiRuinedPortalLandSurfaceKeepsGrassOutsideTemplate(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	template, err := runtime.data.ParsedTemplate("minecraft:ruined_portal/portal_1")
	if err != nil || template == nil {
		t.Fatalf("加载 portal_1 模板失败: %v", err)
	}

	chunk := NewGeneratedChunk(0, 0, -64, 384)
	grass := SurfaceBlock{Name: "minecraft:grass_block"}
	stone := SurfaceBlock{Name: "minecraft:stone"}
	const surfaceTop = 63
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := -64; y < surfaceTop; y++ {
				chunk.SetBlock(x, y, z, stone)
			}
			chunk.SetBlock(x, surfaceTop, z, grass)
		}
	}
	placeTemplate(chunk, template, 0, surfaceTop, 0, rotateNone, false, nil)

	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			if x < template.Size[0] && z < template.Size[2] {
				continue
			}
			if got := chunk.BlockAt(x, surfaceTop, z).Name; got != grass.Name {
				t.Fatalf("模板外草方块 (%d,%d,%d) 被改成 %s", x, surfaceTop, z, got)
			}
			if got := chunk.BlockAt(x, surfaceTop-1, z).Name; got != stone.Name {
				t.Fatalf("模板外地表之下 (%d,%d,%d) 被改成 %s", x, surfaceTop-1, z, got)
			}
			for y := surfaceTop + 1; y <= surfaceTop+template.Size[1]; y++ {
				if got := chunk.BlockAt(x, y, z).Name; got != "minecraft:air" {
					t.Fatalf("模板外地面之上 (%d,%d,%d) 出现 %s", x, y, z, got)
				}
			}
		}
	}
}
