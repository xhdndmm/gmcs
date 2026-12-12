//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

const f34FeatPointedDripstoneName = "minecraft:pointed_dripstone"

// f34FeatStoneFloorChunk 构造 y=floorY 以下为石头、以上为空气的区块，
// 供 pointed_dripstone 的贴附面/扩散检查使用。
func f34FeatStoneFloorChunk(t *testing.T, router *Router, floorY int) *GeneratedChunk {
	t.Helper()
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			for y := chunk.MinY; y <= floorY; y++ {
				chunk.SetBlock(x, y, z, stone)
			}
		}
	}
	return chunk
}

// TestF34FeatPointedDripstoneBuildsFrustumAndTip 校验 pointed_dripstone 的
// 2 节柱：原版 DripstoneUtils.buildBaseToTipColumn 在 height=2 时写
// frustum + tip，而不是旧实现的 base + tip；同时滴水石柱必须先把下方
// dripstone_replaceable_blocks 支撑面换成 dripstone_block。
func TestF34FeatPointedDripstoneBuildsFrustumAndTip(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := f34FeatStoneFloorChunk(t, router, 63)
	raw := json.RawMessage(`{
		"chance_of_taller_dripstone": 1,
		"chance_of_directional_spread": 0,
		"chance_of_spread_radius2": 0,
		"chance_of_spread_radius3": 0
	}`)
	router.placePointedDripstone(chunk, newLegacyRandom(7), raw, 8, 64, 8)

	if got := chunk.BlockAt(8, 63, 8).Name; got != "minecraft:dripstone_block" {
		t.Fatalf("支撑面 = %s，want minecraft:dripstone_block", got)
	}
	frustum := chunk.BlockAt(8, 64, 8)
	if frustum.Name != f34FeatPointedDripstoneName {
		t.Fatalf("第一节 = %s，want %s", frustum.Name, f34FeatPointedDripstoneName)
	}
	if got := frustum.Properties["thickness"]; got != "frustum" {
		t.Fatalf("第一节 thickness = %q，want frustum", got)
	}
	if got := frustum.Properties["vertical_direction"]; got != "up" {
		t.Fatalf("第一节 vertical_direction = %q，want up", got)
	}
	tip := chunk.BlockAt(8, 65, 8)
	if tip.Name != f34FeatPointedDripstoneName {
		t.Fatalf("第二节 = %s，want %s", tip.Name, f34FeatPointedDripstoneName)
	}
	if got := tip.Properties["thickness"]; got != "tip" {
		t.Fatalf("第二节 thickness = %q，want tip", got)
	}
}

// TestF34FeatPointedDripstoneWaterloggedTip 校验洞顶滴石从水源格向下生长：
// 原版 growPointedDripstone 会把目标格的水体状态写入 waterlogged=true，
// 旧实现虽然也写 waterlogged，但缺少支撑面替换与 height=1 的 tip 语义。
func TestF34FeatPointedDripstoneWaterloggedTip(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	water := SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 80, z, stone)
			for y := 75; y <= 79; y++ {
				chunk.SetBlock(x, y, z, water)
			}
			for y := 70; y <= 74; y++ {
				chunk.SetBlock(x, y, z, air)
			}
		}
	}
	router.placePointedDripstone(chunk, newLegacyRandom(7), nil, 8, 79, 8)

	if got := chunk.BlockAt(8, 80, 8).Name; got != "minecraft:dripstone_block" {
		t.Fatalf("洞顶支撑面 = %s，want minecraft:dripstone_block", got)
	}
	tip := chunk.BlockAt(8, 79, 8)
	if tip.Name != f34FeatPointedDripstoneName {
		t.Fatalf("洞顶下第一格 = %s，want %s", tip.Name, f34FeatPointedDripstoneName)
	}
	if got := tip.Properties["vertical_direction"]; got != "down" {
		t.Fatalf("vertical_direction = %q，want down", got)
	}
	if got := tip.Properties["waterlogged"]; got != "true" {
		t.Fatalf("waterlogged = %q，want true", got)
	}
	if got := tip.Properties["thickness"]; got != "tip" {
		t.Fatalf("thickness = %q，want tip", got)
	}
}

// TestF34FeatPointedDripstonePatchSpreads 校验 chance_of_directional_spread
// 会按 Direction.Plane.HORIZONTAL 顺序向四周扩散 dripstone_block；概率为 1
// 时四个水平邻格都必须被替换。
func TestF34FeatPointedDripstonePatchSpreads(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := f34FeatStoneFloorChunk(t, router, 63)
	raw := json.RawMessage(`{
		"chance_of_taller_dripstone": 0,
		"chance_of_directional_spread": 1,
		"chance_of_spread_radius2": 0,
		"chance_of_spread_radius3": 0
	}`)
	router.placePointedDripstone(chunk, newLegacyRandom(11), raw, 8, 64, 8)

	for _, offset := range [][2]int{{0, -1}, {1, 0}, {0, 1}, {-1, 0}} {
		x, z := 8+offset[0], 8+offset[1]
		if got := chunk.BlockAt(x, 63, z).Name; got != "minecraft:dripstone_block" {
			t.Fatalf("(%d,63,%d) = %s，want minecraft:dripstone_block", x, z, got)
		}
	}
}

// TestF34FeatPointedDripstoneColumnThicknessSequence 直接校验
// buildBaseToTipColumn 的分节规则：height=4 时必须写出 base、middle、
// frustum、tip 四节，而不是旧的只写 base/tip 两节。
func TestF34FeatPointedDripstoneColumnThicknessSequence(t *testing.T) {
	router := mustRouter(t, 4321)
	chunk := f34FeatStoneFloorChunk(t, router, 63)
	buildPointedDripstoneColumn(chunk, 8, 64, 8, 1, 4)
	want := []string{"base", "middle", "frustum", "tip"}
	for index, thickness := range want {
		block := chunk.BlockAt(8, 64+index, 8)
		if block.Name != f34FeatPointedDripstoneName {
			t.Fatalf("第 %d 节 = %s，want %s", index, block.Name, f34FeatPointedDripstoneName)
		}
		if got := block.Properties["thickness"]; got != thickness {
			t.Fatalf("第 %d 节 thickness = %q，want %q", index, got, thickness)
		}
	}
}

// f34FeatCarverContext 构造一个空的雕刻上下文，供 nether 雕刻器测试使用。
func f34FeatCarverContext(t *testing.T, router *Router) (*carvingContext, *GeneratedChunk) {
	t.Helper()
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	return &carvingContext{
		router: router,
		chunk:  chunk,
		mask:   make([]bool, len(chunk.blocks)),
		water:  SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
	}, chunk
}

// f34FeatFillNetherrackBox 用下界岩填充以 (cx, cy, cz) 为中心的立方体。
func f34FeatFillNetherrackBox(chunk *GeneratedChunk, cx, cy, cz, radius int) {
	netherrack := SurfaceBlock{Name: "minecraft:netherrack"}
	for x := cx - radius; x <= cx+radius; x++ {
		for y := cy - radius; y <= cy+radius; y++ {
			for z := cz - radius; z <= cz+radius; z++ {
				chunk.SetBlock(x, y, z, netherrack)
			}
		}
	}
}

// TestF34FeatCarverNetherUsesCaveAir 回归 NetherWorldCarver.carveBlock：
// 岩浆液面以上的雕刻结果是 minecraft:cave_air，而不是普通 air；方块状态
// 会随区块数据下发，二者不能互换。
func TestF34FeatCarverNetherUsesCaveAir(t *testing.T) {
	router := mustRouter(t, 4321)
	y := router.setting.MinY + 40
	context, chunk := f34FeatCarverContext(t, router)
	f34FeatFillNetherrackBox(chunk, 8, y, 8, 5)
	definition := router.carvers["minecraft:nether_cave"]
	context.carveEllipsoid(8, float64(y), 8, 4, 4, 4, definition, true, func(float64, float64, float64, int) bool { return false })

	caveAir, lava := 0, 0
	for x := 4; x <= 12; x++ {
		for z := 4; z <= 12; z++ {
			for py := y - 4; py <= y+4; py++ {
				switch chunk.BlockAt(x, py, z).Name {
				case "minecraft:cave_air":
					caveAir++
				case "minecraft:lava":
					lava++
				}
			}
		}
	}
	if caveAir == 0 {
		t.Fatal("岩浆液面以上的下界洞穴没有生成 minecraft:cave_air")
	}
	if lava != 0 {
		t.Fatalf("岩浆液面以上生成了 %d 个岩浆方块", lava)
	}
}

// TestF34FeatCarverNetherBelowLavaLineUsesLava 校验 NetherWorldCarver 在
// y <= minY+31 时写岩浆（原版 carveBlock 的第一条分支）。
func TestF34FeatCarverNetherBelowLavaLineUsesLava(t *testing.T) {
	router := mustRouter(t, 4321)
	y := router.setting.MinY + 20
	context, chunk := f34FeatCarverContext(t, router)
	f34FeatFillNetherrackBox(chunk, 8, y, 8, 5)
	definition := router.carvers["minecraft:nether_cave"]
	context.carveEllipsoid(8, float64(y), 8, 4, 4, 4, definition, true, func(float64, float64, float64, int) bool { return false })

	lava := 0
	for x := 4; x <= 12; x++ {
		for z := 4; z <= 12; z++ {
			for py := y - 4; py <= y+4; py++ {
				switch chunk.BlockAt(x, py, z).Name {
				case "minecraft:lava":
					lava++
				case "minecraft:cave_air":
					t.Fatalf("(%d,%d,%d) 在岩浆液面以下生成了 cave_air", x, py, z)
				}
			}
		}
	}
	if lava == 0 {
		t.Fatal("岩浆液面以下没有生成岩浆")
	}
}

// TestF34FeatCarverReplaceableTagControlsCarving 校验
// CarverConfiguration.replaceable：配置标签只允许 base_stone_nether 里的
// 下界岩被雕刻，普通石头必须保留。旧实现只看 Router 的全局集合，配置标签
// 被完全忽略。
func TestF34FeatCarverReplaceableTagControlsCarving(t *testing.T) {
	router := mustRouter(t, 4321)
	y := router.setting.MinY + 40
	context, chunk := f34FeatCarverContext(t, router)
	chunk.SetBlock(6, y, 8, SurfaceBlock{Name: "minecraft:netherrack"})
	chunk.SetBlock(10, y, 8, SurfaceBlock{Name: "minecraft:stone"})
	chunk.SetBlock(8, y, 6, SurfaceBlock{Name: "minecraft:netherrack"})
	definition := router.carvers["minecraft:nether_cave"]
	definition.replaceable = "#minecraft:base_stone_nether"
	context.carveEllipsoid(8, float64(y), 8, 5, 5, 5, definition, true, func(float64, float64, float64, int) bool { return false })

	if got := chunk.BlockAt(6, y, 8).Name; got != "minecraft:cave_air" {
		t.Fatalf("下界岩 (6,%d,8) = %s，want minecraft:cave_air", y, got)
	}
	if got := chunk.BlockAt(8, y, 6).Name; got != "minecraft:cave_air" {
		t.Fatalf("下界岩 (8,%d,6) = %s，want minecraft:cave_air", y, got)
	}
	if got := chunk.BlockAt(10, y, 8).Name; got != "minecraft:stone" {
		t.Fatalf("石头 (10,%d,8) = %s，配置标签外不应被雕刻", y, got)
	}
}

// f34FeatCountingCarverRandom 记录 carver provider 的取样次数。
type f34FeatCountingCarverRandom struct {
	ints   int
	floats int
	longs  int
}

func (r *f34FeatCountingCarverRandom) carverInt(int) int    { r.ints++; return 0 }
func (r *f34FeatCountingCarverRandom) carverFloat() float32 { r.floats++; return 0 }
func (r *f34FeatCountingCarverRandom) carverLong() int64    { r.longs++; return 0 }
func (r *f34FeatCountingCarverRandom) f34FeatCalls() int    { return r.ints + r.floats + r.longs }

// TestF34FeatCarverConstantHeightSkipsRandom 校验 ConstantHeight：
// 直接返回锚点，不消耗任何随机数（旧实现把它当 uniform，调用 nextInt(1)）。
func TestF34FeatCarverConstantHeightSkipsRandom(t *testing.T) {
	setting := NoiseSetting{MinY: -64, Height: 384}
	provider, err := parseHeightProvider(json.RawMessage(`{"type":"minecraft:constant","value":{"absolute":42}}`))
	if err != nil {
		t.Fatal(err)
	}
	random := &f34FeatCountingCarverRandom{}
	if got := provider.sample(random, setting); got != 42 {
		t.Fatalf("constant height = %d, want 42", got)
	}
	if calls := random.f34FeatCalls(); calls != 0 {
		t.Fatalf("constant height 消耗了 %d 次随机数，want 0", calls)
	}

	aboveBottom, err := parseHeightProvider(json.RawMessage(`{"type":"minecraft:constant","value":{"above_bottom":8}}`))
	if err != nil {
		t.Fatal(err)
	}
	random = &f34FeatCountingCarverRandom{}
	if got := aboveBottom.sample(random, setting); got != -56 {
		t.Fatalf("above_bottom constant height = %d, want -56", got)
	}
	if calls := random.f34FeatCalls(); calls != 0 {
		t.Fatalf("above_bottom constant height 消耗了 %d 次随机数，want 0", calls)
	}
}

// TestF34FeatCarverTrapezoidHeightMatchesVanilla 校验 TrapezoidHeight：
// plateau 覆盖整个区间时退化为一次 nextInt(span+1)；否则按
// left=(span-plateau)/2、right=span-left 抽取两次。旧实现把 plateau
// 完全忽略，按 uniform 只抽一次。
func TestF34FeatCarverTrapezoidHeightMatchesVanilla(t *testing.T) {
	setting := NoiseSetting{MinY: -64, Height: 384}
	raw := json.RawMessage(`{
		"type": "minecraft:trapezoid",
		"min_inclusive": {"absolute": 0},
		"max_inclusive": {"absolute": 10},
		"plateau": 4
	}`)
	provider, err := parseHeightProvider(raw)
	if err != nil {
		t.Fatal(err)
	}
	random := newLegacyRandom(99)
	wantRandom := newLegacyRandom(99)
	for step := 0; step < 32; step++ {
		got := provider.sample(random, setting)
		want := wantRandom.nextIntBounded(8) + wantRandom.nextIntBounded(4)
		if got != want {
			t.Fatalf("step %d: trapezoid height = %d, want %d", step, got, want)
		}
	}

	fullRaw := json.RawMessage(`{
		"type": "minecraft:trapezoid",
		"min_inclusive": {"absolute": 0},
		"max_inclusive": {"absolute": 10},
		"plateau": 10
	}`)
	full, err := parseHeightProvider(fullRaw)
	if err != nil {
		t.Fatal(err)
	}
	random = newLegacyRandom(7)
	wantRandom = newLegacyRandom(7)
	for step := 0; step < 16; step++ {
		got := full.sample(random, setting)
		want := wantRandom.nextIntBounded(11)
		if got != want {
			t.Fatalf("step %d: full plateau height = %d, want %d", step, got, want)
		}
	}
}

// TestF34FeatCarverConfigReplaceableParsed 校验数据里的三个雕刻器都保留了
// 自己的 replaceable 标签，避免解析层再次退回全局集合。
func TestF34FeatCarverConfigReplaceableParsed(t *testing.T) {
	router := mustRouter(t, 4321)
	cases := map[string]string{
		"minecraft:cave":        "#minecraft:overworld_carver_replaceables",
		"minecraft:canyon":      "#minecraft:overworld_carver_replaceables",
		"minecraft:nether_cave": "#minecraft:nether_carver_replaceables",
	}
	for name, want := range cases {
		definition, ok := router.carvers[name]
		if !ok {
			t.Fatalf("缺少雕刻器 %s", name)
		}
		if definition.replaceable != want {
			t.Fatalf("%s replaceable = %q, want %q", name, definition.replaceable, want)
		}
	}
}
