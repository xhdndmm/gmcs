//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

type f20PortalCategory struct {
	state SurfaceBlock
	count int
}

func f20PortalCategoryTemplate(categories []f20PortalCategory) (*structureTemplate, [][2]int) {
	template := &structureTemplate{}
	ranges := make([][2]int, 0, len(categories))
	for _, category := range categories {
		start := len(template.Blocks)
		for index := 0; index < category.count; index++ {
			state := appendRuinedPortalPaletteState(template, category.state)
			template.Blocks = append(template.Blocks, templateBlock{
				Pos:   [3]int{len(template.Blocks), 0, 0},
				State: state,
			})
		}
		ranges = append(ranges, [2]int{start, len(template.Blocks)})
	}
	template.Size = [3]int{maxInt(1, len(template.Blocks)), 1, 1}
	return template, ranges
}

func f20PortalTemplateFromStates(states []SurfaceBlock) *structureTemplate {
	categories := make([]f20PortalCategory, 0, len(states))
	for _, state := range states {
		categories = append(categories, f20PortalCategory{state: state, count: 1})
	}
	template, _ := f20PortalCategoryTemplate(categories)
	return template
}

func f20PortalCheckCategoryNames(t *testing.T, template *structureTemplate, start, end int, allowed map[string]bool) int {
	t.Helper()
	replaced := 0
	for index := start; index < end; index++ {
		block := template.Blocks[index]
		if block.State < 0 || block.State >= len(template.Palette) {
			t.Fatalf("block[%d] state = %d, palette = %d", index, block.State, len(template.Palette))
		}
		name := template.Palette[block.State].Name
		if !allowed[name] {
			t.Fatalf("block[%d] 输出 %s 不在允许集合 %v", index, name, allowed)
		}
		if name != "minecraft:stone_bricks" && name != "minecraft:stone" &&
			name != "minecraft:chiseled_stone_bricks" && name != "minecraft:stone_brick_stairs" &&
			name != "minecraft:stone_brick_slab" && name != "minecraft:stone_brick_wall" &&
			name != "minecraft:obsidian" {
			replaced++
		}
	}
	return replaced
}

// TestF20PortalMossinessProcessor 验证 BlockAgeProcessor 的 mossiness 分支：
// stone_bricks/stone/chiseled_stone_bricks、stairs、slabs、walls 与 obsidian
// 的输出集合。mossiness=1 时石头整方块只能变成苔石砖或苔石砖楼梯；stairs
// 只能变成苔石砖楼梯/苔石砖台阶；slabs/walls 只能变成苔变体。
func TestF20PortalMossinessProcessor(t *testing.T) {
	stoneStairs := SurfaceBlock{Name: "minecraft:stone_brick_stairs", Properties: map[string]string{
		"facing": "east", "half": "bottom", "shape": "straight", "waterlogged": "false",
	}}
	stoneSlab := SurfaceBlock{Name: "minecraft:stone_brick_slab", Properties: map[string]string{
		"type": "top", "waterlogged": "false",
	}}
	stoneWall := SurfaceBlock{Name: "minecraft:stone_brick_wall", Properties: map[string]string{
		"east": "none", "north": "low", "south": "none", "west": "none", "up": "true", "waterlogged": "false",
	}}
	categories := []f20PortalCategory{
		{state: SurfaceBlock{Name: "minecraft:stone_bricks"}, count: 32},
		{state: SurfaceBlock{Name: "minecraft:stone"}, count: 32},
		{state: SurfaceBlock{Name: "minecraft:chiseled_stone_bricks"}, count: 32},
		{state: stoneStairs, count: 32},
		{state: stoneSlab, count: 32},
		{state: stoneWall, count: 32},
		{state: SurfaceBlock{Name: "minecraft:obsidian"}, count: 32},
	}
	template, ranges := f20PortalCategoryTemplate(categories)
	zero := cloneStructureTemplate(template)

	applyRuinedPortalBlockAge(template, 1, [3]int{0, 0, 0}, rotateNone, false)
	if got := f20PortalCheckCategoryNames(t, template, ranges[0][0], ranges[0][1], map[string]bool{
		"minecraft:stone_bricks":             true,
		"minecraft:mossy_stone_bricks":       true,
		"minecraft:mossy_stone_brick_stairs": true,
	}); got == 0 {
		t.Fatal("mossiness=1 没有把 stone_bricks 替换成苔变体")
	}
	if got := f20PortalCheckCategoryNames(t, template, ranges[1][0], ranges[1][1], map[string]bool{
		"minecraft:stone":                    true,
		"minecraft:mossy_stone_bricks":       true,
		"minecraft:mossy_stone_brick_stairs": true,
	}); got == 0 {
		t.Fatal("mossiness=1 没有把 stone 替换成苔变体")
	}
	if got := f20PortalCheckCategoryNames(t, template, ranges[2][0], ranges[2][1], map[string]bool{
		"minecraft:chiseled_stone_bricks":    true,
		"minecraft:mossy_stone_bricks":       true,
		"minecraft:mossy_stone_brick_stairs": true,
	}); got == 0 {
		t.Fatal("mossiness=1 没有把 chiseled_stone_bricks 替换成苔变体")
	}
	if got := f20PortalCheckCategoryNames(t, template, ranges[3][0], ranges[3][1], map[string]bool{
		"minecraft:stone_brick_stairs":       true,
		"minecraft:mossy_stone_brick_stairs": true,
		"minecraft:mossy_stone_brick_slab":   true,
	}); got == 0 {
		t.Fatal("mossiness=1 没有把 stone_brick_stairs 替换成苔变体")
	}
	if got := f20PortalCheckCategoryNames(t, template, ranges[4][0], ranges[4][1], map[string]bool{
		"minecraft:stone_brick_slab":       true,
		"minecraft:mossy_stone_brick_slab": true,
	}); got == 0 {
		t.Fatal("mossiness=1 没有把 stone_brick_slab 替换成苔变体")
	}
	if got := f20PortalCheckCategoryNames(t, template, ranges[5][0], ranges[5][1], map[string]bool{
		"minecraft:stone_brick_wall":       true,
		"minecraft:mossy_stone_brick_wall": true,
	}); got == 0 {
		t.Fatal("mossiness=1 没有把 stone_brick_wall 替换成苔变体")
	}
	f20PortalCheckCategoryNames(t, template, ranges[6][0], ranges[6][1], map[string]bool{
		"minecraft:obsidian":        true,
		"minecraft:crying_obsidian": true,
	})

	applyRuinedPortalBlockAge(zero, 0, [3]int{0, 0, 0}, rotateNone, false)
	if got := f20PortalCheckCategoryNames(t, zero, ranges[0][0], ranges[0][1], map[string]bool{
		"minecraft:stone_bricks":         true,
		"minecraft:cracked_stone_bricks": true,
		"minecraft:stone_brick_stairs":   true,
	}); got == 0 {
		t.Fatal("mossiness=0 没有出现 cracked_stone_bricks/stone_brick_stairs 分支")
	}
	if got := f20PortalCheckCategoryNames(t, zero, ranges[1][0], ranges[1][1], map[string]bool{
		"minecraft:stone":                true,
		"minecraft:cracked_stone_bricks": true,
		"minecraft:stone_brick_stairs":   true,
	}); got == 0 {
		t.Fatal("mossiness=0 没有处理 stone")
	}
	if got := f20PortalCheckCategoryNames(t, zero, ranges[2][0], ranges[2][1], map[string]bool{
		"minecraft:chiseled_stone_bricks": true,
		"minecraft:cracked_stone_bricks":  true,
		"minecraft:stone_brick_stairs":    true,
	}); got == 0 {
		t.Fatal("mossiness=0 没有处理 chiseled_stone_bricks")
	}
	if got := f20PortalCheckCategoryNames(t, zero, ranges[3][0], ranges[3][1], map[string]bool{
		"minecraft:stone_brick_stairs": true,
		"minecraft:stone_slab":         true,
		"minecraft:stone_brick_slab":   true,
	}); got == 0 {
		t.Fatal("mossiness=0 没有处理 stone_brick_stairs")
	}
	f20PortalCheckCategoryNames(t, zero, ranges[4][0], ranges[4][1], map[string]bool{
		"minecraft:stone_brick_slab": true,
	})
	f20PortalCheckCategoryNames(t, zero, ranges[5][0], ranges[5][1], map[string]bool{
		"minecraft:stone_brick_wall": true,
	})
	f20PortalCheckCategoryNames(t, zero, ranges[6][0], ranges[6][1], map[string]bool{
		"minecraft:obsidian":        true,
		"minecraft:crying_obsidian": true,
	})

	// stairs 变成苔石砖楼梯时保留原楼梯属性。
	foundMossyStairs := false
	for seed := int64(0); seed < 256; seed++ {
		next, replaced := ruinedPortalAgeStairs(stoneStairs, 1, newFeatureRandom(seed))
		if !replaced || next.Name != "minecraft:mossy_stone_brick_stairs" {
			continue
		}
		foundMossyStairs = true
		if next.Properties["facing"] != "east" || next.Properties["half"] != "bottom" {
			t.Fatalf("苔石砖楼梯未保留 facing/half：%v", next.Properties)
		}
		break
	}
	if !foundMossyStairs {
		t.Fatal("没有生成 mossy_stone_brick_stairs，无法验证属性保留")
	}
}

// TestF20PortalBlackstoneProcessor 验证 BlackstoneReplaceProcessor 的固定
// 替换表，包括 1.21.11 中 stone_brick_stairs/slab 映射到
// polished_blackstone_brick_* 而不是普通 polished_blackstone_*。
func TestF20PortalBlackstoneProcessor(t *testing.T) {
	states := []SurfaceBlock{
		{Name: "minecraft:cobblestone"},
		{Name: "minecraft:mossy_cobblestone"},
		{Name: "minecraft:stone"},
		{Name: "minecraft:stone_bricks"},
		{Name: "minecraft:mossy_stone_bricks"},
		{Name: "minecraft:cobblestone_stairs"},
		{Name: "minecraft:mossy_cobblestone_stairs"},
		{Name: "minecraft:stone_stairs"},
		{Name: "minecraft:stone_brick_stairs", Properties: map[string]string{
			"facing": "east", "half": "bottom", "shape": "outer_left", "waterlogged": "false",
		}},
		{Name: "minecraft:mossy_stone_brick_stairs"},
		{Name: "minecraft:cobblestone_slab"},
		{Name: "minecraft:mossy_cobblestone_slab"},
		{Name: "minecraft:smooth_stone_slab"},
		{Name: "minecraft:stone_slab"},
		{Name: "minecraft:stone_brick_slab", Properties: map[string]string{
			"type": "top", "waterlogged": "true",
		}},
		{Name: "minecraft:mossy_stone_brick_slab"},
		{Name: "minecraft:cobblestone_wall"},
		{Name: "minecraft:mossy_cobblestone_wall"},
		{Name: "minecraft:stone_brick_wall"},
		{Name: "minecraft:mossy_stone_brick_wall"},
		{Name: "minecraft:cracked_stone_bricks"},
		{Name: "minecraft:chiseled_stone_bricks"},
		{Name: "minecraft:iron_bars"},
	}
	want := []string{
		"minecraft:blackstone",
		"minecraft:blackstone",
		"minecraft:polished_blackstone",
		"minecraft:polished_blackstone_bricks",
		"minecraft:polished_blackstone_bricks",
		"minecraft:blackstone_stairs",
		"minecraft:blackstone_stairs",
		"minecraft:polished_blackstone_stairs",
		"minecraft:polished_blackstone_brick_stairs",
		"minecraft:polished_blackstone_brick_stairs",
		"minecraft:blackstone_slab",
		"minecraft:blackstone_slab",
		"minecraft:polished_blackstone_slab",
		"minecraft:polished_blackstone_slab",
		"minecraft:polished_blackstone_brick_slab",
		"minecraft:polished_blackstone_brick_slab",
		"minecraft:blackstone_wall",
		"minecraft:blackstone_wall",
		"minecraft:polished_blackstone_brick_wall",
		"minecraft:polished_blackstone_brick_wall",
		"minecraft:cracked_polished_blackstone_bricks",
		"minecraft:chiseled_polished_blackstone",
		"minecraft:iron_chain",
	}
	template := f20PortalTemplateFromStates(states)
	applyRuinedPortalBlackstone(template)
	if len(template.Blocks) != len(want) {
		t.Fatalf("blocks = %d, want %d", len(template.Blocks), len(want))
	}
	for index, block := range template.Blocks {
		state := template.Palette[block.State]
		if state.Name != want[index] {
			t.Fatalf("state[%d] = %s, want %s", index, state.Name, want[index])
		}
	}
	stairs := template.Palette[template.Blocks[8].State]
	if stairs.Properties["facing"] != "east" || stairs.Properties["half"] != "bottom" {
		t.Fatalf("黑石砖楼梯未保留 facing/half：%v", stairs.Properties)
	}
	if stairs.Properties["shape"] != "straight" {
		t.Fatalf("黑石砖楼梯应使用默认 shape=straight：%v", stairs.Properties)
	}
	slab := template.Palette[template.Blocks[14].State]
	if slab.Properties["type"] != "top" || slab.Properties["waterlogged"] != "false" {
		t.Fatalf("黑石砖台阶未保留 type/默认 waterlogged：%v", slab.Properties)
	}
}

func f20PortalAirPocketTemplate() *structureTemplate {
	template := &structureTemplate{Size: [3]int{4, 2, 4}}
	stone := appendRuinedPortalPaletteState(template, SurfaceBlock{Name: "minecraft:stone"})
	air := appendRuinedPortalPaletteState(template, SurfaceBlock{Name: "minecraft:air"})
	airPositions := map[[3]int]bool{
		{1, 0, 1}: true,
		{2, 0, 1}: true,
		{1, 1, 1}: true,
	}
	for y := 0; y < template.Size[1]; y++ {
		for z := 0; z < template.Size[2]; z++ {
			for x := 0; x < template.Size[0]; x++ {
				state := stone
				if airPositions[[3]int{x, y, z}] {
					state = air
				}
				template.Blocks = append(template.Blocks, templateBlock{Pos: [3]int{x, y, z}, State: state})
			}
		}
	}
	return template
}

// TestF20PortalAirPocketProbabilityAndCarve 验证 air_pocket_probability 的两部分：
// sample 的 0/1/0.5 概率语义，以及 air_pocket=true 时模板空气坐标会被挖空、
// false 时已有地形不被模板空气覆盖。
func TestF20PortalAirPocketProbabilityAndCarve(t *testing.T) {
	random := newFeatureRandom(0x5EED)
	if ruinedPortalSample(random, 0) {
		t.Fatal("probability=0 不应采样成功")
	}
	if !ruinedPortalSample(random, 1) {
		t.Fatal("probability=1 应采样成功")
	}
	trueCount := 0
	for index := 0; index < 1024; index++ {
		if ruinedPortalSample(random, 0.5) {
			trueCount++
		}
	}
	if trueCount < 360 || trueCount > 664 {
		t.Fatalf("probability=0.5 采样 true=%d/1024，偏离过大", trueCount)
	}

	stone := SurfaceBlock{Name: "minecraft:stone"}
	chunk := NewGeneratedChunk(0, 0, 0, 16)
	for y := 0; y < 2; y++ {
		for z := 0; z < 4; z++ {
			for x := 0; x < 4; x++ {
				chunk.SetBlock(x, y, z, stone)
			}
		}
	}
	piece := structurePiece{
		origin:       [3]int{0, 0, 0},
		template:     f20PortalAirPocketTemplate(),
		ruinedPortal: &ruinedPortalPostProcess{airPocket: false},
	}
	if carved := carveRuinedPortalAirPocket(chunk, piece); carved != 0 {
		t.Fatalf("air_pocket=false carved=%d, want 0", carved)
	}
	for _, pos := range [][3]int{{1, 0, 1}, {2, 0, 1}, {1, 1, 1}} {
		if got := chunk.BlockAt(pos[0], pos[1], pos[2]); got.Name != stone.Name {
			t.Fatalf("air_pocket=false 时模板空气覆盖了地形 %v: %s", pos, got.Name)
		}
	}

	piece.ruinedPortal.airPocket = true
	if carved := carveRuinedPortalAirPocket(chunk, piece); carved != 3 {
		t.Fatalf("air_pocket=true carved=%d, want 3", carved)
	}
	for _, pos := range [][3]int{{1, 0, 1}, {2, 0, 1}, {1, 1, 1}} {
		if got := chunk.BlockAt(pos[0], pos[1], pos[2]); !got.IsAir() {
			t.Fatalf("air_pocket=true 未挖空 %v: %s", pos, got.Name)
		}
	}
	if got := chunk.BlockAt(0, 0, 0); got.Name != stone.Name {
		t.Fatalf("非模板空气位置被挖空：%s", got.Name)
	}
}

// TestF20PortalOvergrownPostProcess 验证 overgrown：下界岩上方 50% 概率生成
// persistent 丛林树叶；上方非空气时不覆盖，overgrown=false 不生成任何树叶。
func TestF20PortalOvergrownPostProcess(t *testing.T) {
	netherrack := SurfaceBlock{Name: "minecraft:netherrack"}
	stone := SurfaceBlock{Name: "minecraft:stone"}
	piece := structurePiece{
		origin:       [3]int{0, 64, 0},
		template:     &structureTemplate{Size: [3]int{16, 4, 16}},
		ruinedPortal: &ruinedPortalPostProcess{overgrown: true},
	}
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			chunk.SetBlock(x, 64, z, netherrack)
		}
	}
	chunk.SetBlock(0, 65, 0, stone)
	if grown := growRuinedPortalOvergrowth(chunk, piece); grown == 0 {
		t.Fatal("overgrown=true 没有生成丛林树叶")
	}
	if got := chunk.BlockAt(0, 65, 0); got.Name != stone.Name {
		t.Fatalf("overgrown 覆盖了上方非空气方块：%s", got.Name)
	}
	leaves := 0
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			state := chunk.BlockAt(x, 65, z)
			if state.Name != "minecraft:jungle_leaves" {
				continue
			}
			leaves++
			if state.Properties["persistent"] != "true" {
				t.Fatalf("树叶不是 persistent=true：%v", state.Properties)
			}
			if chunk.BlockAt(x, 64, z).Name != netherrack.Name {
				t.Fatalf("树叶 (%d,65,%d) 下方不是下界岩", x, z)
			}
		}
	}
	if leaves == 0 {
		t.Fatal("overgrown=true 没有留下丛林树叶")
	}

	emptyChunk := NewGeneratedChunk(0, 0, 0, 128)
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			emptyChunk.SetBlock(x, 64, z, netherrack)
		}
	}
	piece.ruinedPortal.overgrown = false
	if grown := growRuinedPortalOvergrowth(emptyChunk, piece); grown != 0 {
		t.Fatalf("overgrown=false grown=%d, want 0", grown)
	}
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			if got := emptyChunk.BlockAt(x, 65, z); got.Name == "minecraft:jungle_leaves" {
				t.Fatalf("overgrown=false 生成了树叶 (%d,65,%d)", x, z)
			}
		}
	}
}

// TestF20PortalVinesPostProcess 验证 vines：藤蔓只出现在可附着固体面的相邻
// 空气位置，带一个水平 face=true；vines=false 不生成藤蔓。
func TestF20PortalVinesPostProcess(t *testing.T) {
	stone := SurfaceBlock{Name: "minecraft:stone"}
	chunk := NewGeneratedChunk(0, 0, 0, 128)
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			if (x+z)%2 == 0 {
				chunk.SetBlock(x, 64, z, stone)
			}
		}
	}
	piece := structurePiece{
		origin:       [3]int{0, 64, 0},
		template:     &structureTemplate{Size: [3]int{16, 4, 16}},
		ruinedPortal: &ruinedPortalPostProcess{vines: true},
	}
	if placed := growRuinedPortalVines(chunk, piece); placed == 0 {
		t.Fatal("vines=true 没有生成藤蔓")
	}
	faces := map[string][2]int{
		"north": {0, -1},
		"east":  {1, 0},
		"south": {0, 1},
		"west":  {-1, 0},
	}
	vines := 0
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			state := chunk.BlockAt(x, 64, z)
			if state.Name != "minecraft:vine" {
				continue
			}
			vines++
			if (x+z)%2 == 0 {
				t.Fatalf("藤蔓出现在支撑方块所在格 (%d,64,%d)", x, z)
			}
			trueFaces := 0
			var trueFace string
			for face := range faces {
				if state.Properties[face] == "true" {
					trueFaces++
					trueFace = face
				}
			}
			if trueFaces != 1 {
				t.Fatalf("藤蔓 (%d,64,%d) face 数 = %d, want 1: %v", x, z, trueFaces, state.Properties)
			}
			offset := faces[trueFace]
			support := chunk.BlockAt(x-offset[0], 64, z-offset[1])
			if support.Name != stone.Name {
				t.Fatalf("藤蔓 (%d,64,%d) 的 %s 面没有固体支撑：%s", x, z, trueFace, support.Name)
			}
		}
	}
	if vines == 0 {
		t.Fatal("vines=true 没有留下藤蔓")
	}

	emptyChunk := NewGeneratedChunk(0, 0, 0, 128)
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			if (x+z)%2 == 0 {
				emptyChunk.SetBlock(x, 64, z, stone)
			}
		}
	}
	piece.ruinedPortal.vines = false
	if placed := growRuinedPortalVines(emptyChunk, piece); placed != 0 {
		t.Fatalf("vines=false placed=%d, want 0", placed)
	}
}

// TestF20PortalSetupProcessorsWiring 验证 build 路径调用的入口：模板会被复制、
// BlockAge/Blackstone 按 setup 应用，postProcess 标志写入 piece。
func TestF20PortalSetupProcessorsWiring(t *testing.T) {
	original := f20PortalTemplateFromStates([]SurfaceBlock{
		{Name: "minecraft:stone_bricks"},
		{Name: "minecraft:stone"},
	})
	piece := structurePiece{
		origin:   [3]int{0, 64, 0},
		rotation: rotateNone,
		template: original,
	}
	applyRuinedPortalSetupProcessors(&piece, ruinedPortalSetup{
		Mossiness:             1,
		Overgrown:             true,
		Vines:                 true,
		ReplaceWithBlackstone: true,
	}, true, false)
	if piece.template == original {
		t.Fatal("processor 修改了共享的 ParsedTemplate，应克隆模板")
	}
	if piece.ruinedPortal == nil {
		t.Fatal("applyRuinedPortalSetupProcessors 未设置 postProcess 标志")
	}
	if !piece.ruinedPortal.airPocket || !piece.ruinedPortal.overgrown || !piece.ruinedPortal.vines {
		t.Fatalf("postProcess 标志 = %+v, want 全部 true", *piece.ruinedPortal)
	}
	for _, block := range piece.template.Blocks {
		name := piece.template.Palette[block.State].Name
		if name == "minecraft:stone_bricks" || name == "minecraft:stone" {
			t.Fatalf("setup processor 后仍引用原始石头方块 %s", name)
		}
	}
}
