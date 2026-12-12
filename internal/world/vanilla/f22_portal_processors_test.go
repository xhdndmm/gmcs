//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"reflect"
	"testing"
)

// f22PortalTemplateFromStates 构造每个状态一个方块、沿 X 排列的最小模板。
func f22PortalTemplateFromStates(states ...SurfaceBlock) *structureTemplate {
	template := &structureTemplate{}
	for index, state := range states {
		template.Blocks = append(template.Blocks, templateBlock{
			Pos:   [3]int{index, 0, 0},
			State: appendRuinedPortalPaletteState(template, state),
		})
	}
	template.Size = [3]int{maxInt(1, len(states)), 1, 1}
	return template
}

// f22PortalRuleOutput 在指定世界坐标执行模板 rules；原版三条 setup 规则的
// 位置谓词都是 AlwaysTrueTest，不读取世界方块，因此这里统一返回空气。
func f22PortalRuleOutput(template *structureTemplate, state SurfaceBlock, x, y, z int) SurfaceBlock {
	return applyTemplateRules(template, state,
		func(int, int, int) SurfaceBlock { return SurfaceBlock{Name: "minecraft:air"} },
		x, y, z, map[int]int{})
}

// f22PortalTemplateAirPocket 构造 size 大小、指定局部坐标是空气、其余为
// fill 的模板。
func f22PortalTemplateAirPocket(size [3]int, airPositions map[[3]int]bool, fill SurfaceBlock) *structureTemplate {
	template := &structureTemplate{Size: size}
	fillState := appendRuinedPortalPaletteState(template, fill)
	airState := appendRuinedPortalPaletteState(template, SurfaceBlock{Name: "minecraft:air"})
	for y := 0; y < size[1]; y++ {
		for z := 0; z < size[2]; z++ {
			for x := 0; x < size[0]; x++ {
				state := fillState
				if airPositions[[3]int{x, y, z}] {
					state = airState
				}
				template.Blocks = append(template.Blocks, templateBlock{Pos: [3]int{x, y, z}, State: state})
			}
		}
	}
	return template
}

// TestF22PortalGoldLavaNetherrackRules 验证 RuinedPortalPiece.makeSettings 的
// RuleProcessor（gold_block/lava/netherrack）。逐位置用 Mth.getSeed 重算
// nextFloat，确认随机源、概率和规则顺序都与原版一致，而不是只做统计近似。
func TestF22PortalGoldLavaNetherrackRules(t *testing.T) {
	gold := SurfaceBlock{Name: "minecraft:gold_block"}
	lava := SurfaceBlock{Name: "minecraft:lava"}
	netherrack := SurfaceBlock{Name: "minecraft:netherrack"}
	air := SurfaceBlock{Name: "minecraft:air"}
	magma := SurfaceBlock{Name: "minecraft:magma_block"}

	rules := ruinedPortalRuleProcessors(ruinedPortalOnLandSurface, false)
	if len(rules) != 3 {
		t.Fatalf("非 cold 地表 rules = %d, want 3（gold/lava/netherrack）", len(rules))
	}
	wantRules := []struct {
		inputType   string
		block       string
		probability float32
		output      string
	}{
		{"minecraft:random_block_match", "minecraft:gold_block", 0.3, "minecraft:air"},
		{"minecraft:random_block_match", "minecraft:lava", 0.2, "minecraft:magma_block"},
		{"minecraft:random_block_match", "minecraft:netherrack", 0.07, "minecraft:magma_block"},
	}
	for index, want := range wantRules {
		rule := rules[index]
		if rule.InputType != want.inputType || rule.Block != want.block ||
			rule.Probability != want.probability || rule.LocationType != "minecraft:always_true" ||
			rule.Output == nil || rule.Output.Name != want.output {
			t.Fatalf("rule[%d] = %+v，want input=%s block=%s p=%v output=%s",
				index, rule, want.inputType, want.block, want.probability, want.output)
		}
	}

	template := &structureTemplate{rules: rules}
	for x := 0; x < 512; x++ {
		roll := newLegacyRandom(mthGetSeed(x, 0, 0)).nextFloat()

		want := gold
		if roll < 0.3 {
			want = air
		}
		if got := f22PortalRuleOutput(template, gold, x, 0, 0); !got.Equal(want) {
			t.Fatalf("gold 在 (%d,0,0) roll=%v 输出 %s，want %s", x, roll, got.Name, want.Name)
		}

		want = lava
		if roll < 0.2 {
			want = magma
		}
		if got := f22PortalRuleOutput(template, lava, x, 0, 0); !got.Equal(want) {
			t.Fatalf("lava 在 (%d,0,0) roll=%v 输出 %s，want %s", x, roll, got.Name, want.Name)
		}

		want = netherrack
		if roll < 0.07 {
			want = magma
		}
		if got := f22PortalRuleOutput(template, netherrack, x, 0, 0); !got.Equal(want) {
			t.Fatalf("netherrack 在 (%d,0,0) roll=%v 输出 %s，want %s", x, roll, got.Name, want.Name)
		}
	}

	// gold 规则在模板放置阶段执行，规则表必须挂到模板上。
	piece := structurePiece{template: f22PortalTemplateFromStates(gold, lava, netherrack)}
	applyRuinedPortalSetupProcessors(&piece, ruinedPortalSetup{Placement: ruinedPortalOnLandSurface}, false, false)
	if len(piece.template.rules) != 3 {
		t.Fatalf("setup processor 后 rules = %d, want 3", len(piece.template.rules))
	}
}

// TestF22PortalCanBeColdLavaRule 验证 setup.can_be_cold 与群系 coldEnoughToSnow
// 的组合，以及 derived cold 对岩浆规则的影响；on_ocean_floor 优先于 cold。
func TestF22PortalCanBeColdLavaRule(t *testing.T) {
	coldClimate := biomeClimate{temperature: 0.1}
	warmClimate := biomeClimate{temperature: 0.5}
	coldSetup := ruinedPortalSetup{CanBeCold: true}

	if !ruinedPortalEffectiveCold(coldSetup, coldClimate, 63, 0, 64, 0) {
		t.Fatal("can_be_cold + 低温群系应得到 cold=true")
	}
	if ruinedPortalEffectiveCold(coldSetup, warmClimate, 63, 0, 64, 0) {
		t.Fatal("can_be_cold + 高温群系不应得到 cold=true")
	}
	if ruinedPortalEffectiveCold(ruinedPortalSetup{}, coldClimate, 63, 0, 64, 0) {
		t.Fatal("can_be_cold=false 时即使群系低温也不应得到 cold=true")
	}
	// 海平面以上 17 格开始的高度衰减会让 0.2 的群系在足够高处变成 cold。
	if !ruinedPortalColdEnoughToSnow(biomeClimate{temperature: 0.2}, 63, 0, 63+200, 0) {
		t.Fatal("高度衰减后的温度应低于 0.15")
	}
	if ruinedPortalColdEnoughToSnow(warmClimate, 63, 0, 64, 0) {
		t.Fatal("0.5 的群系温度不应判定为 cold")
	}

	lava := SurfaceBlock{Name: "minecraft:lava"}
	netherrack := SurfaceBlock{Name: "minecraft:netherrack"}
	magma := SurfaceBlock{Name: "minecraft:magma_block"}
	coldRules := ruinedPortalRuleProcessors(ruinedPortalOnLandSurface, true)
	if len(coldRules) != 2 {
		t.Fatalf("cold rules = %d, want 2（gold/lava，无 netherrack 规则）", len(coldRules))
	}
	coldTemplate := &structureTemplate{rules: coldRules}
	for x := 0; x < 64; x++ {
		if got := f22PortalRuleOutput(coldTemplate, lava, x, 0, 0); got.Name != netherrack.Name {
			t.Fatalf("cold 岩浆在 x=%d 输出 %s，want netherrack", x, got.Name)
		}
		if got := f22PortalRuleOutput(coldTemplate, netherrack, x, 0, 0); got.Name != netherrack.Name {
			t.Fatalf("cold netherrack 在 x=%d 被改写为 %s", x, got.Name)
		}
	}

	// on_ocean_floor 先于 cold：即使 cold=true，岩浆也恒变 magma_block。
	oceanRules := ruinedPortalRuleProcessors(ruinedPortalOnOceanFloor, true)
	if len(oceanRules) != 2 {
		t.Fatalf("ocean+cold rules = %d, want 2", len(oceanRules))
	}
	oceanTemplate := &structureTemplate{rules: oceanRules}
	for x := 0; x < 64; x++ {
		if got := f22PortalRuleOutput(oceanTemplate, lava, x, 0, 0); got.Name != magma.Name {
			t.Fatalf("ocean floor 岩浆在 x=%d 输出 %s，want magma_block", x, got.Name)
		}
	}
}

// TestF22PortalPostProcessMarkersSurviveStore 验证 structureStartStore 重启后
// 恢复 air_pocket/overgrown/vines 标志与 setup 快照，并重建出与首次生成
// 完全一致的模板（BlockAge/Blackstone/rules），否则 postProcess 会丢失。
func TestF22PortalPostProcessMarkersSurviveStore(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	const templateName = "minecraft:ruined_portal/portal_1"
	template, err := runtime.data.ParsedTemplate(templateName)
	if err != nil {
		t.Fatalf("加载 %s 失败：%v", templateName, err)
	}
	setup := ruinedPortalSetup{
		Placement: ruinedPortalOnLandSurface,
		Mossiness: 0.6,
		Overgrown: true,
		Vines:     true,
		CanBeCold: true,
	}
	piece := structurePiece{
		name:             templateName,
		template:         template,
		templateName:     templateName,
		origin:           [3]int{112, 70, -48},
		rotation:         rotateClockwise90,
		mirror:           true,
		size:             transformedSize(template.Size, rotateClockwise90),
		groundLevelDelta: 1,
	}
	applyRuinedPortalSetupProcessors(&piece, setup, true, true)
	want := piece

	key := structureStartKey{dimension: "overworld", seed: 11, set: 2, originX: 7, originZ: 9}
	dir := t.TempDir()
	(&structureStartStore{dir: dir}).save(key, &structureStart{pieces: []structurePiece{piece}})
	loaded, ok := (&structureStartStore{dir: dir}).load(key, runtime)
	if !ok || loaded == nil || len(loaded.pieces) != 1 {
		t.Fatalf("重启读回失败：ok=%v start=%v", ok, loaded)
	}
	got := loaded.pieces[0]
	if got.ruinedPortal == nil {
		t.Fatal("重启后 ruinedPortal postProcess 标志丢失")
	}
	if !got.ruinedPortal.airPocket || !got.ruinedPortal.overgrown || !got.ruinedPortal.vines {
		t.Fatalf("重启后 postProcess 标志 = %+v，want airPocket/overgrown/vines 全为 true", *got.ruinedPortal)
	}
	if got.ruinedPortal.placement != ruinedPortalOnLandSurface || got.ruinedPortal.mossiness != 0.6 ||
		!got.ruinedPortal.cold || got.ruinedPortal.replaceWithBlackstone {
		t.Fatalf("重启后 setup 快照 = %+v", *got.ruinedPortal)
	}
	if got.template == nil {
		t.Fatal("重启后模板丢失")
	}
	if !reflect.DeepEqual(got.template.Palette, want.template.Palette) {
		t.Fatalf("重启后模板 palette 不一致：got=%v want=%v", got.template.Palette, want.template.Palette)
	}
	if !reflect.DeepEqual(got.template.Blocks, want.template.Blocks) {
		t.Fatalf("重启后模板 blocks 不一致：got=%d want=%d", len(got.template.Blocks), len(want.template.Blocks))
	}
	if len(got.template.rules) != len(want.template.rules) || len(got.template.rules) != 2 {
		t.Fatalf("重启后 rules = %d, want %d（cold 时 gold/lava）", len(got.template.rules), len(want.template.rules))
	}
	if got.template.rules[1].Output == nil || got.template.rules[1].Output.Name != "minecraft:netherrack" {
		t.Fatalf("重启后 cold 岩浆规则输出 = %+v，want netherrack", got.template.rules[1].Output)
	}

	// 恢复后的模板与 air_pocket 标志仍然能执行 postProcess：当前区块内
	// 每个模板空气坐标都应被挖空（世界方块本来就是空气，边界始终允许）。
	chunk := NewGeneratedChunk(7, -3, 0, 256)
	expected := 0
	for _, block := range got.template.Blocks {
		if block.State < 0 || block.State >= len(got.template.Palette) {
			continue
		}
		if !got.template.Palette[block.State].IsAir() {
			continue
		}
		local := transformTemplatePos(block.Pos, got.template.Size, got.rotation, got.mirror)
		x, y, z := got.origin[0]+local[0], got.origin[1]+local[1], got.origin[2]+local[2]
		if chunk.InRange(x, y, z) {
			expected++
		}
	}
	if expected == 0 {
		t.Fatal("官方模板在当前区块内没有空气方块，无法验证 postProcess")
	}
	if carved := carveRuinedPortalAirPocket(chunk, got); carved != expected {
		t.Fatalf("恢复后 carve = %d, want %d", carved, expected)
	}
}

// TestF22PortalAirPocketBoundaries 验证 air pocket 挖空遵守原版
// ProtectedBlockProcessor(FEATURES_CANNOT_REPLACE) 与
// LavaSubmergedBlockProcessor：bedrock/chest 等 protected 方块和岩浆都不会
// 被模板空气覆盖，而普通石块/水会被挖成空气。
func TestF22PortalAirPocketBoundaries(t *testing.T) {
	stone := SurfaceBlock{Name: "minecraft:stone"}
	airPositions := map[[3]int]bool{
		{0, 0, 0}: true,
		{1, 0, 0}: true,
		{2, 0, 0}: true,
		{3, 0, 0}: true,
		{4, 0, 0}: true,
	}
	template := f22PortalTemplateAirPocket([3]int{5, 1, 1}, airPositions, stone)
	chunk := NewGeneratedChunk(0, 0, 0, 64)
	worldStates := []SurfaceBlock{
		stone,
		{Name: "minecraft:lava"},
		{Name: "minecraft:bedrock"},
		{Name: "minecraft:chest"},
		{Name: "minecraft:water"},
	}
	for x, state := range worldStates {
		chunk.SetBlock(x, 0, 0, state)
	}
	piece := structurePiece{
		origin:       [3]int{0, 0, 0},
		template:     template,
		ruinedPortal: &ruinedPortalPostProcess{airPocket: true},
	}
	if written := postProcessRuinedPortalPiece(chunk, piece); written != 2 {
		t.Fatalf("postProcess = %d, want 2（仅 stone/water 被挖空）", written)
	}
	if got := chunk.BlockAt(0, 0, 0); !got.IsAir() {
		t.Fatalf("stone 未被挖空：%s", got.Name)
	}
	if got := chunk.BlockAt(1, 0, 0); !got.IsLava() {
		t.Fatalf("岩浆被 air pocket 覆盖：%s", got.Name)
	}
	if got := chunk.BlockAt(2, 0, 0); got.Name != "minecraft:bedrock" {
		t.Fatalf("protected bedrock 被覆盖：%s", got.Name)
	}
	if got := chunk.BlockAt(3, 0, 0); got.Name != "minecraft:chest" {
		t.Fatalf("protected chest 被覆盖：%s", got.Name)
	}
	if got := chunk.BlockAt(4, 0, 0); !got.IsAir() {
		t.Fatalf("水未被挖空：%s", got.Name)
	}
}

// TestF22PortalBlockAgeRandomSource 钉住 BlockAgeProcessor 的随机源：原版
// StructurePlaceSettings.getRandom 使用 RandomSource.create(Mth.getSeed(pos))，
// 即 LegacyRandomSource，不是地物使用的 Xoroshiro。逐位置用 vanilla 参考状态
// 函数 + newLegacyRandom 重算，任何随机源类型/坐标变换回退都会失败。
func TestF22PortalBlockAgeRandomSource(t *testing.T) {
	states := []SurfaceBlock{
		{Name: "minecraft:stone"},
		{Name: "minecraft:stone_bricks"},
		{Name: "minecraft:chiseled_stone_bricks"},
		{Name: "minecraft:obsidian"},
		{Name: "minecraft:stone_brick_stairs", Properties: map[string]string{
			"facing": "east", "half": "bottom", "shape": "straight", "waterlogged": "false",
		}},
		{Name: "minecraft:stone_brick_slab", Properties: map[string]string{
			"type": "top", "waterlogged": "false",
		}},
		{Name: "minecraft:stone_brick_wall", Properties: map[string]string{
			"east": "none", "north": "low", "south": "none", "west": "none", "up": "true", "waterlogged": "false",
		}},
	}
	template := f22PortalTemplateFromStates(states...)
	origin := [3]int{17, 63, -9}
	applyRuinedPortalBlockAge(template, 0.8, origin, rotateNone, false)

	changed := 0
	for index, original := range states {
		want, replaced := ruinedPortalBlockAgeState(original, 0.8,
			newLegacyRandom(mthGetSeed(origin[0]+index, origin[1], origin[2])))
		got := template.Palette[template.Blocks[index].State]
		if replaced {
			changed++
			if !got.Equal(want) {
				t.Fatalf("block[%d] = %+v，want %+v（LegacyRandomSource 序列）", index, got, want)
			}
			continue
		}
		if !got.Equal(original) {
			t.Fatalf("block[%d] 不应被替换：got=%+v original=%+v", index, got, original)
		}
	}
	if changed == 0 {
		t.Fatal("测试位置没有触发任何 BlockAge 替换，无法固定随机序列")
	}
}

// TestF22PortalSetupSelectionSequence 用与反编译一致的参考实现逐 seed 对比
// setup 加权选择：多 setup 只消耗一次 nextFloat，单 setup 不消耗随机数；
// 同时覆盖 0/1 概率采样不消耗随机数的边界。
func TestF22PortalSetupSelectionSequence(t *testing.T) {
	single := []ruinedPortalSetup{{Placement: ruinedPortalPartlyBuried, Weight: 1}}
	random := newLegacyRandom(12345)
	if got := selectRuinedPortalSetup(single, random); got.Placement != ruinedPortalPartlyBuried {
		t.Fatalf("单 setup = %q, want partly_buried", got.Placement)
	}
	control := newLegacyRandom(12345)
	if random.nextFloat() != control.nextFloat() {
		t.Fatal("单 setup 选择不应消耗随机数")
	}

	cases := [][]ruinedPortalSetup{
		{
			{Placement: ruinedPortalUnderground, Weight: 1},
			{Placement: ruinedPortalOnLandSurface, Weight: 3},
		},
		{
			{Placement: ruinedPortalInMountain, Weight: 1},
			{Placement: ruinedPortalOnLandSurface, Weight: 1},
			{Placement: ruinedPortalUnderground, Weight: 2},
		},
	}
	for _, setups := range cases {
		for seed := int64(0); seed < 64; seed++ {
			random := newLegacyRandom(seed)
			got := selectRuinedPortalSetup(setups, random)

			reference := newLegacyRandom(seed)
			roll := reference.nextFloat()
			total := float32(0)
			for _, setup := range setups {
				total += setup.Weight
			}
			want := setups[len(setups)-1]
			for _, setup := range setups {
				roll -= setup.Weight / total
				if roll < 0 {
					want = setup
					break
				}
			}
			if got != want {
				t.Fatalf("seed=%d 选择 %+v，want %+v", seed, got, want)
			}
			if random.nextFloat() != reference.nextFloat() {
				t.Fatalf("seed=%d 选择消耗的随机数与参考实现不一致", seed)
			}
		}
	}

	for _, probability := range []float32{0, 1} {
		random := newLegacyRandom(7)
		ruinedPortalSample(random, probability)
		control := newLegacyRandom(7)
		if random.nextFloat() != control.nextFloat() {
			t.Fatalf("probability=%v 不应消耗随机数", probability)
		}
	}
	random = newLegacyRandom(7)
	if got, want := ruinedPortalSample(random, 0.5), func() bool {
		return newLegacyRandom(7).nextFloat() < 0.5
	}(); got != want {
		t.Fatalf("probability=0.5 结果 = %v，want %v", got, want)
	}
	control = newLegacyRandom(7)
	control.nextFloat()
	if random.nextFloat() != control.nextFloat() {
		t.Fatal("probability=0.5 应消耗一次 nextFloat")
	}
}

// TestF22PortalTemplateAirOverride 验证模板空气覆盖规则与原版一致：
//   - air_pocket=false 时模板空气不覆盖已有地形；
//   - air_pocket=true 时模板空气覆盖地形；
//   - 规则生成的空气（gold_block 30%→air）无论 air_pocket 与否都应覆盖地形。
//
// 最后一条是此前的真实偏差：通用 placeTemplate 在规则之后才判断“空气不
// 覆盖地形”，导致规则生成的空气被跳过；postProcess 现在按原版规则补写。
func TestF22PortalTemplateAirOverride(t *testing.T) {
	stone := SurfaceBlock{Name: "minecraft:stone"}
	triggerX, keepX := -1, -1
	for x := 1; x < 16; x++ {
		roll := newLegacyRandom(mthGetSeed(x, 0, 0)).nextFloat()
		if roll < ruinedPortalGoldRuleProbability && triggerX < 0 {
			triggerX = x
		}
		if roll >= ruinedPortalGoldRuleProbability && keepX < 0 {
			keepX = x
		}
	}
	if triggerX < 0 || keepX < 0 {
		t.Fatalf("当前区块内找不到 gold 规则命中/未命中的位置：trigger=%d keep=%d", triggerX, keepX)
	}

	template := &structureTemplate{Size: [3]int{16, 1, 1}}
	airState := appendRuinedPortalPaletteState(template, SurfaceBlock{Name: "minecraft:air"})
	goldState := appendRuinedPortalPaletteState(template, SurfaceBlock{Name: "minecraft:gold_block"})
	template.Blocks = []templateBlock{
		{Pos: [3]int{0, 0, 0}, State: airState},
		{Pos: [3]int{triggerX, 0, 0}, State: goldState},
		{Pos: [3]int{keepX, 0, 0}, State: goldState},
	}
	for _, airPocket := range []bool{false, true} {
		piece := structurePiece{origin: [3]int{0, 0, 0}, template: template}
		applyRuinedPortalSetupProcessors(&piece, ruinedPortalSetup{Placement: ruinedPortalOnLandSurface}, airPocket, false)
		chunk := NewGeneratedChunk(0, 0, 0, 64)
		for x := 0; x < 16; x++ {
			chunk.SetBlock(x, 0, 0, stone)
		}
		placeTemplate(chunk, piece.template, 0, 0, 0, rotateNone, false, newLegacyRandom(3))
		postProcessRuinedPortalPiece(chunk, piece)

		airTemplate := chunk.BlockAt(0, 0, 0)
		if airPocket && !airTemplate.IsAir() {
			t.Fatalf("air_pocket=true 时模板空气未覆盖地形：%s", airTemplate.Name)
		}
		if !airPocket && airTemplate.Name != stone.Name {
			t.Fatalf("air_pocket=false 时模板空气覆盖了地形：%s", airTemplate.Name)
		}
		if got := chunk.BlockAt(triggerX, 0, 0); !got.IsAir() {
			t.Fatalf("air_pocket=%v 时 gold 规则命中位置 = %s，want air", airPocket, got.Name)
		}
		if got := chunk.BlockAt(keepX, 0, 0); got.Name != "minecraft:gold_block" {
			t.Fatalf("air_pocket=%v 时 gold 规则未命中位置 = %s，want gold_block", airPocket, got.Name)
		}
	}
}
