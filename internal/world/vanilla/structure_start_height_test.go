//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"testing"
)

// TestStructureStartHeightUniformProvider 验证 trial_chambers 的
// uniform start_height（absolute -40..-20）被正确解析并采样到区间内，
// 而不是回落到兜底的 y=65（地表）。
func TestStructureStartHeightUniformProvider(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	var trial structureDefinition
	found := false
	for name, def := range runtime.defs {
		if name == "minecraft:trial_chambers" {
			trial, found = def, true
			break
		}
	}
	if !found {
		t.Fatal("缺少 minecraft:trial_chambers 结构定义")
	}
	if trial.StartHeight.Uniform == nil {
		t.Fatalf("trial_chambers 的 uniform start_height 未被解析：%+v", trial.StartHeight)
	}
	router := mustRouter(t, 4321)
	for _, pos := range [][2]int{{0, 0}, {16, 0}, {0, 16}, {-2048, -2048}, {1000, -3000}} {
		y := runtime.startHeight(router, trial, pos[0], pos[1])
		if y < -40 || y > -20 {
			t.Fatalf("trial_chambers start y = %d at %v, want -40..-20", y, pos)
		}
	}
	// 同一坐标必须稳定（重复调用/重启后位置不变）。
	if a, b := runtime.startHeight(router, trial, 16, 32), runtime.startHeight(router, trial, 16, 32); a != b {
		t.Fatalf("uniform start_height 不稳定：%d != %d", a, b)
	}
	// 采样必须真正使用区间（不是常量）：多点采样至少出现两个不同值。
	seen := make(map[int]struct{})
	for x := 0; x < 320; x += 16 {
		seen[runtime.startHeight(router, trial, x, x)] = struct{}{}
	}
	if len(seen) < 2 {
		t.Fatalf("uniform start_height 退化为常量：%v", seen)
	}
}

// TestStructureStartHeightsStayInDimension 验证官方 jigsaw 结构的起点高度都
// 落在主世界的高度范围内（不会出现越界高度；uniform provider 不再兜底到
// 地表）。其他维度的结构由各自生成器决定 y，这里只检查主世界结构集。
func TestStructureStartHeightsStayInDimension(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	for name, def := range runtime.defs {
		if def.Type != "minecraft:jigsaw" {
			continue // 其余结构由各自的生成器决定 y
		}
		y := runtime.startHeight(router, def, 16*37, 16*-21)
		if y < router.setting.MinY || y >= router.setting.MinY+router.setting.Height {
			t.Fatalf("%s 的 start y = %d 越界（%d..%d）", name, y,
				router.setting.MinY, router.setting.MinY+router.setting.Height-1)
		}
	}
}

// TestCustomStructureGeneratorsProjectTerrain 验证使用地形投影的自定义结构
// 起点高度等于其生成列上的高度图投影值，而不是固定 64/50/48。
func TestCustomStructureGeneratorsProjectTerrain(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	router := mustRouter(t, 4321)
	cases := []struct {
		name      string
		heightmap string
		builder   func(router *Router, originX, originZ int) *structureStart
	}{
		{"igloo", "WORLD_SURFACE_WG", func(router *Router, x, z int) *structureStart {
			return runtime.buildIgloo(4321, x, z, router)
		}},
		{"desert_pyramid", "WORLD_SURFACE_WG", func(router *Router, x, z int) *structureStart {
			return runtime.buildDesertPyramid(4321, x, z, router)
		}},
		{"jungle_temple", "WORLD_SURFACE_WG", func(router *Router, x, z int) *structureStart {
			return runtime.buildJungleTemple(4321, x, z, router)
		}},
		{"swamp_hut", "WORLD_SURFACE_WG", func(router *Router, x, z int) *structureStart {
			return runtime.buildSwampHut(4321, x, z, router)
		}},
		{"ocean_monument", "OCEAN_FLOOR_WG", func(router *Router, x, z int) *structureStart {
			return runtime.buildOceanMonument(4321, x, z, router)
		}},
		{"shipwreck", "OCEAN_FLOOR_WG", func(router *Router, x, z int) *structureStart {
			return runtime.buildShipwreck(4321, x, z, router)
		}},
	}
	for _, c := range cases {
		ok := false
		for originX := 0; originX < 20 && !ok; originX++ {
			for originZ := 0; originZ < 20 && !ok; originZ++ {
				start := c.builder(router, originX, originZ)
				if start == nil || len(start.pieces) == 0 {
					continue
				}
				want := runtime.projectStartHeight(router, c.heightmap, originX*16+8, originZ*16+8)
				if c.name == "ocean_monument" {
					// OCEAN_FLOOR_WG determines the generation stub biome, while
					// MonumentBuilding places its bounding box at y=39.
					want = 39
				} else if c.name == "igloo" {
					// 1.21.11 IglooPieces embeds top floor 1 block below surface height.
					want--
				}
				got := start.pieces[0].origin[1]
				if got != want {
					t.Fatalf("%s 起点 y=%d，高度图投影应为 %d（结构未投影地形）", c.name, got, want)
				}
				ok = true
			}
		}
		if !ok {
			t.Fatalf("%s 未能在测试窗口内构建", c.name)
		}
	}
}

// TestTrialChambersPiecesStayUnderground 验证试炼密室的所有片段都在地表
// 之下（原版 start_height 为 -40..-20，terrain_adaptation=encapsulate）。
// 修复前 uniform provider 被丢弃、兜底到 y=65，整套密室生成在地表。
func TestTrialChambersPiecesStayUnderground(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	setIndex := -1
	for i, set := range runtime.sets {
		for _, structure := range set.Structures {
			if structure.Name == "minecraft:trial_chambers" {
				setIndex = i
			}
		}
	}
	if setIndex < 0 {
		t.Fatal("缺少 trial_chambers 结构集")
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
	built := 0
	for cellX := -40; cellX < 40 && built < 3; cellX += 4 {
		for cellZ := -40; cellZ < 40 && built < 3; cellZ += 4 {
			start := runtime.cachedStart(router.seed, setIndex, cellX, cellZ, biomes, router)
			if start == nil || len(start.pieces) == 0 {
				continue
			}
			built++
			for _, piece := range start.pieces {
				x, z := piece.origin[0], piece.origin[2]
				surface := runtime.projectStartHeight(router, "WORLD_SURFACE_WG", x, z) - 1
				if piece.origin[1] >= surface {
					t.Fatalf("试炼密室片段 %s 起点 y=%d 不低于地表 %d（应为地下）",
						piece.name, piece.origin[1], surface)
				}
			}
		}
	}
	if built == 0 {
		t.Fatal("测试窗口内没有生成试炼密室起点")
	}
}
