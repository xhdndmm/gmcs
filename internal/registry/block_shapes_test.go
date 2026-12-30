//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"strconv"
	"testing"
)

// 形状断言辅助。
func shapeOf(t *testing.T, name string) []ShapeBox {
	t.Helper()
	id, ok := BlockStateIDs[name]
	if !ok {
		t.Fatalf("缺少方块 %s 的默认状态 ID", name)
	}
	return BlockStateShape(id)
}

func boxEqual(a, b ShapeBox) bool {
	return a == b
}

// TestShapeFullBlocks 验证完整方块的碰撞形状。
func TestShapeFullBlocks(t *testing.T) {
	for _, name := range []string{
		"minecraft:stone", "minecraft:grass_block", "minecraft:oak_leaves",
		"minecraft:glass", "minecraft:slime_block",
	} {
		boxes := shapeOf(t, name)
		if len(boxes) != 1 || !boxEqual(boxes[0], ShapeBox{0, 0, 0, 16, 16, 16}) {
			t.Fatalf("%s 形状 = %v, want 整块", name, boxes)
		}
	}
}

// TestShapeEmpty 验证无碰撞方块（空气/水/火把等装饰）。
func TestShapeEmpty(t *testing.T) {
	for _, name := range []string{
		"minecraft:air", "minecraft:water", "minecraft:lava", "minecraft:torch",
		"minecraft:short_grass", "minecraft:oak_sapling", "minecraft:rail",
		"minecraft:oak_sign", "minecraft:wall_torch",
	} {
		if boxes := shapeOf(t, name); len(boxes) != 0 {
			t.Fatalf("%s 形状 = %v, want 无碰撞", name, boxes)
		}
	}
}

// TestShapeSlab 验证半砖三种形态（状态 ID 来自 reports/blocks.json）。
func TestShapeSlab(t *testing.T) {
	// oak_slab：bottom=13131（默认）、top=13129、double=13133。
	cases := []struct {
		state uint16
		want  ShapeBox
	}{
		{13131, ShapeBox{0, 0, 0, 16, 8, 16}},
		{13129, ShapeBox{0, 8, 0, 16, 16, 16}},
		{13133, ShapeBox{0, 0, 0, 16, 16, 16}},
	}
	for _, c := range cases {
		boxes := BlockStateShape(c.state)
		if len(boxes) != 1 || !boxEqual(boxes[0], c.want) {
			t.Fatalf("状态 %d 形状 = %v, want %v", c.state, boxes, c.want)
		}
	}
}

// TestShapeStairs 验证直段楼梯（默认状态：朝北上行、下半）。
func TestShapeStairs(t *testing.T) {
	boxes := shapeOf(t, "minecraft:oak_stairs")
	want := []ShapeBox{
		{0, 0, 0, 16, 8, 16},
		{0, 8, 0, 16, 16, 8},
	}
	if len(boxes) != len(want) {
		t.Fatalf("楼梯形状数 = %d, want %d：%v", len(boxes), len(want), boxes)
	}
	for i := range want {
		if !boxEqual(boxes[i], want[i]) {
			t.Fatalf("楼梯形状[%d] = %v, want %v", i, boxes[i], want[i])
		}
	}
}

// TestShapeFence 验证栅栏：默认无连接只有柱；全连接含四条臂。
// 碰撞柱 4×24×4、臂 4 厚 24 高（原版字节码常量）。
func TestShapeFence(t *testing.T) {
	boxes := shapeOf(t, "minecraft:oak_fence")
	if len(boxes) != 1 || !boxEqual(boxes[0], ShapeBox{6, 0, 6, 10, 24, 10}) {
		t.Fatalf("默认栅栏形状 = %v, want 仅柱", boxes)
	}
	// oak_fence 全连接状态 6764（east/north/south/west 全 true）。
	boxes = BlockStateShape(6764)
	if len(boxes) != 5 {
		t.Fatalf("全连接栅栏形状数 = %d, want 5：%v", len(boxes), boxes)
	}
}

// TestShapeSnowCactusFarm 验证雪层/仙人掌/耕地高度。
func TestShapeSnowCactusFarm(t *testing.T) {
	// 原版 SnowLayerBlock.getCollisionShape：layers=1 无碰撞，
	// layers=2..8 的高度为 2*(layers-1)/16。
	for layers := 1; layers <= 8; layers++ {
		state, ok := BlockStateWithProps("minecraft:snow", map[string]string{
			"layers": strconv.Itoa(layers),
		})
		if !ok {
			t.Fatalf("缺少 snow layers=%d 的状态", layers)
		}
		boxes := BlockStateShape(state)
		if layers == 1 {
			if len(boxes) != 0 {
				t.Fatalf("1 层雪不应有碰撞盒：%v", boxes)
			}
			continue
		}
		wantHeight := uint8(2 * (layers - 1))
		if len(boxes) != 1 || !boxEqual(boxes[0], ShapeBox{0, 0, 0, 16, wantHeight, 16}) {
			t.Fatalf("%d 层雪形状 = %v, want 高度 %d/16", layers, boxes, wantHeight)
		}
	}
	if boxes := shapeOf(t, "minecraft:cactus"); len(boxes) != 1 ||
		!boxEqual(boxes[0], ShapeBox{1, 0, 1, 15, 15, 15}) {
		t.Fatalf("仙人掌形状 = %v", boxes)
	}
	if boxes := shapeOf(t, "minecraft:farmland"); len(boxes) != 1 ||
		!boxEqual(boxes[0], ShapeBox{0, 0, 0, 16, 15, 16}) {
		t.Fatalf("耕地形状 = %v, want 15/16 高", boxes)
	}
}

// TestShapeBedAndPlate 验证床（床垫 3–9）与压力板。
func TestShapeBedAndPlate(t *testing.T) {
	boxes := shapeOf(t, "minecraft:red_bed")
	found := false
	for _, b := range boxes {
		if boxEqual(b, ShapeBox{0, 3, 0, 16, 9, 16}) {
			found = true
		}
	}
	if !found {
		t.Fatalf("床形状 %v 缺少床垫盒", boxes)
	}
	if boxes := shapeOf(t, "minecraft:stone_pressure_plate"); len(boxes) != 0 {
		t.Fatalf("压力板应无碰撞：%v", boxes)
	}
}

// TestShapeNoCollisionElements 验证原版 noCollission() 的压力板、按钮与
// 甜浆果丛（全部 age）都不产生碰撞盒。
func TestShapeNoCollisionElements(t *testing.T) {
	for _, name := range []string{
		"minecraft:stone_pressure_plate",
		"minecraft:heavy_weighted_pressure_plate",
		"minecraft:oak_button",
		"minecraft:stone_button",
		"minecraft:sweet_berry_bush",
	} {
		if boxes := shapeOf(t, name); len(boxes) != 0 {
			t.Fatalf("%s 应无碰撞：%v", name, boxes)
		}
	}
	base, ok := BlockStateIDs["minecraft:sweet_berry_bush"]
	if !ok {
		t.Fatal("缺少甜浆果丛默认状态")
	}
	// blocks.json 中 age=0..3 连续排列（20739..20742）。
	for age := 0; age <= 3; age++ {
		if boxes := BlockStateShape(base + uint16(age)); len(boxes) != 0 {
			t.Fatalf("甜浆果丛 age=%d 应无碰撞：%v", age, boxes)
		}
	}
}

// TestStateShapeBounds 验证所有方块状态都可查询且不越界。
func TestStateShapeBounds(t *testing.T) {
	for id := range blockStateShapes {
		boxes := BlockStateShape(uint16(id))
		for _, b := range boxes {
			if b.X1 > b.X2 || b.Y1 > b.Y2 || b.Z1 > b.Z2 {
				t.Fatalf("状态 %d 的盒子坐标无序：%+v", id, b)
			}
			if b.X2 > 16 || b.Z2 > 16 || b.Y2 > 24 {
				t.Fatalf("状态 %d 的盒子坐标越界：%+v", id, b)
			}
		}
	}
}

// TestShapeDoorAndTrapdoorFacing 验证门/活板门四个朝向的碰撞盒与原版
// 1.21.11 DoorBlock/TrapDoorBlock.getShape 一致：
//
//   - 关闭的门板贴在 facing 的反方向边缘（facing=east → x∈[0,3]）；
//   - 打开的门板绕铰链旋转：hinge=left 取顺时针方向的边、
//     hinge=right 取逆时针方向的边；
//   - 打开的活板门门板同样贴在 facing 的反方向边缘。
func TestShapeDoorAndTrapdoorFacing(t *testing.T) {
	closedDoors := []struct {
		props map[string]string
		want  ShapeBox
	}{
		{map[string]string{"facing": "east", "half": "lower", "hinge": "left", "open": "false"}, ShapeBox{0, 0, 0, 3, 16, 16}},
		{map[string]string{"facing": "west", "half": "lower", "hinge": "left", "open": "false"}, ShapeBox{13, 0, 0, 16, 16, 16}},
		{map[string]string{"facing": "south", "half": "lower", "hinge": "left", "open": "false"}, ShapeBox{0, 0, 0, 16, 16, 3}},
		{map[string]string{"facing": "north", "half": "lower", "hinge": "left", "open": "false"}, ShapeBox{0, 0, 13, 16, 16, 16}},
	}
	for _, tc := range closedDoors {
		state, ok := StateWithProps("minecraft:oak_door", tc.props)
		if !ok {
			t.Fatalf("缺少门状态 %v", tc.props)
		}
		boxes := BlockStateShape(state)
		if len(boxes) != 1 || boxes[0] != tc.want {
			t.Fatalf("门 %v 形状 = %v, want %v", tc.props, boxes, tc.want)
		}
	}
	openDoors := []struct {
		props map[string]string
		want  ShapeBox
	}{
		// facing=east：hinge=left 沿顺时针旋转到北边，right 转到南边。
		{map[string]string{"facing": "east", "half": "lower", "hinge": "left", "open": "true"}, ShapeBox{0, 0, 0, 16, 16, 3}},
		{map[string]string{"facing": "east", "half": "lower", "hinge": "right", "open": "true"}, ShapeBox{0, 0, 13, 16, 16, 16}},
		{map[string]string{"facing": "north", "half": "lower", "hinge": "left", "open": "true"}, ShapeBox{0, 0, 0, 3, 16, 16}},
		{map[string]string{"facing": "north", "half": "lower", "hinge": "right", "open": "true"}, ShapeBox{13, 0, 0, 16, 16, 16}},
	}
	for _, tc := range openDoors {
		state, ok := StateWithProps("minecraft:oak_door", tc.props)
		if !ok {
			t.Fatalf("缺少门状态 %v", tc.props)
		}
		boxes := BlockStateShape(state)
		if len(boxes) != 1 || boxes[0] != tc.want {
			t.Fatalf("开着的门 %v 形状 = %v, want %v", tc.props, boxes, tc.want)
		}
	}
	openTrapdoors := []struct {
		facing string
		want   ShapeBox
	}{
		{"east", ShapeBox{0, 0, 0, 3, 16, 16}},
		{"west", ShapeBox{13, 0, 0, 16, 16, 16}},
		{"south", ShapeBox{0, 0, 0, 16, 16, 3}},
		{"north", ShapeBox{0, 0, 13, 16, 16, 16}},
	}
	for _, tc := range openTrapdoors {
		state, ok := StateWithProps("minecraft:oak_trapdoor", map[string]string{
			"facing": tc.facing, "half": "bottom", "open": "true", "powered": "false",
		})
		if !ok {
			t.Fatalf("缺少活板门状态 facing=%s", tc.facing)
		}
		boxes := BlockStateShape(state)
		if len(boxes) != 1 || boxes[0] != tc.want {
			t.Fatalf("打开的活板门 facing=%s 形状 = %v, want %v", tc.facing, boxes, tc.want)
		}
	}
	for _, half := range []struct {
		half string
		want ShapeBox
	}{{"bottom", ShapeBox{0, 0, 0, 16, 3, 16}}, {"top", ShapeBox{0, 13, 0, 16, 16, 16}}} {
		state, ok := StateWithProps("minecraft:oak_trapdoor", map[string]string{
			"facing": "east", "half": half.half, "open": "false", "powered": "false",
		})
		if !ok {
			t.Fatalf("缺少关闭活板门状态 half=%s", half.half)
		}
		boxes := BlockStateShape(state)
		if len(boxes) != 1 || boxes[0] != half.want {
			t.Fatalf("关闭的活板门 half=%s 形状 = %v, want %v", half.half, boxes, half.want)
		}
	}
}

// TestShapeEndPortalFrameBase 验证末地传送门框架碰撞盒高度为 13/16；
// 15/16 会让站在框架顶面的玩家被服务端误判为嵌入方块而回拉。
func TestShapeEndPortalFrameBase(t *testing.T) {
	state, ok := BlockStateWithProps("minecraft:end_portal_frame",
		map[string]string{"facing": "north", "eye": "false"})
	if !ok {
		t.Fatal("缺少 end_portal_frame 状态")
	}
	boxes := BlockStateShape(state)
	if len(boxes) != 1 || !boxEqual(boxes[0], ShapeBox{0, 0, 0, 16, 13, 16}) {
		t.Fatalf("end_portal_frame 形状 = %v, want 13/16 高", boxes)
	}
}

func shapeHasBox(boxes []ShapeBox, want ShapeBox) bool {
	for _, box := range boxes {
		if box == want {
			return true
		}
	}
	return false
}

// TestShapeExactDecorativeBlocks 验证以原版 1.21.4/1.21.11 反编译常量
// 覆盖的装饰方块碰撞盒：漏斗/堆肥桶/蜡烛/铁砧/砂轮/花盆/海龟蛋/滴水石锥/末地烛。
func TestShapeExactDecorativeBlocks(t *testing.T) {
	// 漏斗：BASE(上框 10/16 高 + 4/16 漏斗身) 与按 facing 的漏斗嘴；
	// 不能包含旧近似里 y=0..6 的整格底板。
	hopperNorth, ok := StateWithProps("minecraft:hopper", map[string]string{
		"facing": "north", "enabled": "true",
	})
	if !ok {
		t.Fatal("缺少 hopper facing=north 状态")
	}
	northBoxes := BlockStateShape(hopperNorth)
	if !shapeHasBox(northBoxes, ShapeBox{0, 10, 0, 16, 11, 16}) ||
		!shapeHasBox(northBoxes, ShapeBox{6, 4, 0, 10, 8, 4}) {
		t.Fatalf("漏斗 facing=north 形状 = %v", northBoxes)
	}
	if shapeHasBox(northBoxes, ShapeBox{0, 0, 0, 16, 6, 16}) {
		t.Fatalf("漏斗仍含旧的整格底板近似：%v", northBoxes)
	}
	hopperDown, ok := StateWithProps("minecraft:hopper", map[string]string{
		"facing": "down", "enabled": "true",
	})
	if !ok {
		t.Fatal("缺少 hopper facing=down 状态")
	}
	if boxes := BlockStateShape(hopperDown); !shapeHasBox(boxes, ShapeBox{6, 0, 6, 10, 4, 10}) {
		t.Fatalf("漏斗 facing=down 缺少漏斗嘴：%v", boxes)
	}

	// 堆肥桶：碰撞形状对全部 level 都是底 2/16 + 四壁 2/16 厚至 16/16。
	for _, level := range []string{"0", "8"} {
		state, ok := StateWithProps("minecraft:composter", map[string]string{"level": level})
		if !ok {
			t.Fatalf("缺少 composter level=%s 状态", level)
		}
		boxes := BlockStateShape(state)
		if !shapeHasBox(boxes, ShapeBox{0, 2, 0, 2, 16, 16}) ||
			!shapeHasBox(boxes, ShapeBox{2, 2, 14, 14, 16, 16}) {
			t.Fatalf("堆肥桶 level=%s 形状 = %v，want 四壁高至 16/16", level, boxes)
		}
	}

	// 蜡烛：1..4 支四种盒。
	candleWants := map[string]ShapeBox{
		"1": {7, 0, 7, 9, 6, 9},
		"2": {5, 0, 6, 11, 6, 9},
		"3": {5, 0, 6, 10, 6, 11},
		"4": {5, 0, 5, 11, 6, 10},
	}
	for candles, want := range candleWants {
		state, ok := StateWithProps("minecraft:candle", map[string]string{
			"candles": candles, "lit": "false", "waterlogged": "false",
		})
		if !ok {
			t.Fatalf("缺少 candle candles=%s 状态", candles)
		}
		boxes := BlockStateShape(state)
		if len(boxes) != 1 || boxes[0] != want {
			t.Fatalf("蜡烛 %s 支形状 = %v, want %v", candles, boxes, want)
		}
	}

	// 铁砧：facing=east/west 用 X 轴形状，north/south 用 Z 轴形状。
	anvilEast, ok := StateWithProps("minecraft:anvil", map[string]string{"facing": "east"})
	if !ok {
		t.Fatal("缺少 anvil facing=east 状态")
	}
	if boxes := BlockStateShape(anvilEast); !shapeHasBox(boxes, ShapeBox{0, 10, 3, 16, 16, 13}) {
		t.Fatalf("铁砧 facing=east 形状 = %v", boxes)
	}
	anvilNorth, ok := StateWithProps("minecraft:anvil", map[string]string{"facing": "north"})
	if !ok {
		t.Fatal("缺少 anvil facing=north 状态")
	}
	if boxes := BlockStateShape(anvilNorth); !shapeHasBox(boxes, ShapeBox{3, 10, 0, 13, 16, 16}) {
		t.Fatalf("铁砧 facing=north 形状 = %v", boxes)
	}

	// 砂轮：默认状态（wall, north）含靠北支架 (2,6,7)-(4,10,16)。
	grindstone := shapeOf(t, "minecraft:grindstone")
	if !shapeHasBox(grindstone, ShapeBox{2, 6, 7, 4, 10, 16}) ||
		!shapeHasBox(grindstone, ShapeBox{4, 2, 0, 12, 14, 12}) {
		t.Fatalf("砂轮默认形状 = %v", grindstone)
	}

	// 花盆与 potted_* 方块不可再是无碰撞。
	for _, name := range []string{"minecraft:flower_pot", "minecraft:potted_oak_sapling"} {
		if boxes := shapeOf(t, name); len(boxes) != 1 || boxes[0] != (ShapeBox{5, 0, 5, 11, 6, 11}) {
			t.Fatalf("%s 形状 = %v, want %v", name, boxes, ShapeBox{5, 0, 5, 11, 6, 11})
		}
	}

	// 海龟蛋：单颗与多颗状态形状不同。
	turtleBase, ok := BlockStateIDs["minecraft:turtle_egg"]
	if !ok {
		t.Fatal("缺少 turtle_egg 默认状态")
	}
	if boxes := BlockStateShape(turtleBase); len(boxes) != 1 || boxes[0] != (ShapeBox{3, 0, 3, 12, 7, 12}) {
		t.Fatalf("单颗海龟蛋形状 = %v", boxes)
	}
	if boxes := BlockStateShape(turtleBase + 1); len(boxes) != 1 || boxes[0] != (ShapeBox{1, 0, 1, 15, 7, 15}) {
		t.Fatalf("多颗海龟蛋形状 = %v", boxes)
	}

	// 默认状态：滴水石锥（UP/TIP）与末地烛（UP）。
	if boxes := shapeOf(t, "minecraft:pointed_dripstone"); len(boxes) != 1 ||
		boxes[0] != (ShapeBox{5, 0, 5, 11, 11, 11}) {
		t.Fatalf("滴水石锥默认形状 = %v", boxes)
	}
	if boxes := shapeOf(t, "minecraft:end_rod"); len(boxes) != 1 ||
		boxes[0] != (ShapeBox{6, 0, 6, 10, 16, 10}) {
		t.Fatalf("末地烛默认形状 = %v", boxes)
	}
}

// TestShapeAllStatesEndRodDripstoneBigDripleaf 锁定末地烛、滴水石锥与大滴水叶
// 全部状态的碰撞形状（不再是只有默认状态精确/其余无碰撞）。
//
// 原版依据（1.21.11 反编译）：
//   - EndRodBlock/RodBlock（ecl/egi）：按 FACING 轴取 4×4 截面；
//   - PointedDripstoneBlock（efq）：thickness × vertical_direction 六类形状；
//   - BigDripleafBlock.getCollisionShape（dzn）：SHAPE_LEAF[TILT]，full 为空。
func TestShapeAllStatesEndRodDripstoneBigDripleaf(t *testing.T) {
	// 末地烛：north,east,south,west,up,down 六个连续状态。
	endRod, ok := BlockStateIDs["minecraft:end_rod"]
	if !ok {
		t.Fatal("缺少 minecraft:end_rod")
	}
	endRange, ok := BlockStateRangeOf(endRod)
	if !ok || endRange.Name != "minecraft:end_rod" || endRange.End-endRange.Start != 5 {
		t.Fatalf("end_rod 状态区间异常：%+v ok=%v", endRange, ok)
	}
	endWants := []ShapeBox{
		{6, 6, 0, 10, 10, 16}, // north
		{0, 6, 6, 16, 10, 10}, // east
		{6, 6, 0, 10, 10, 16}, // south
		{0, 6, 6, 16, 10, 10}, // west
		{6, 0, 6, 10, 16, 10}, // up
		{6, 0, 6, 10, 16, 10}, // down
	}
	for offset, want := range endWants {
		boxes := BlockStateShape(endRange.Start + uint16(offset))
		if len(boxes) != 1 || boxes[0] != want {
			t.Fatalf("end_rod 状态偏移 %d 形状 = %v, want %v", offset, boxes, want)
		}
	}

	// 滴水石锥：thickness(5) × vertical_direction(up/down) × waterlogged。
	drip, ok := BlockStateIDs["minecraft:pointed_dripstone"]
	if !ok {
		t.Fatal("缺少 minecraft:pointed_dripstone")
	}
	dripRange, ok := BlockStateRangeOf(drip)
	if !ok || dripRange.Name != "minecraft:pointed_dripstone" || dripRange.End-dripRange.Start != 19 {
		t.Fatalf("pointed_dripstone 状态区间异常：%+v ok=%v", dripRange, ok)
	}
	for offset := 0; offset < 20; offset++ {
		thickness := offset / 4
		stalactite := (offset/2)%2 == 1
		var want []ShapeBox
		switch thickness {
		case 0:
			want = []ShapeBox{{5, 0, 5, 11, 16, 11}}
		case 1:
			if stalactite {
				want = []ShapeBox{{5, 5, 5, 11, 16, 11}}
			} else {
				want = []ShapeBox{{5, 0, 5, 11, 11, 11}}
			}
		case 2:
			want = []ShapeBox{{4, 0, 4, 12, 16, 12}}
		case 3:
			want = []ShapeBox{{3, 0, 3, 13, 16, 13}}
		default:
			want = []ShapeBox{{2, 0, 2, 14, 16, 14}}
		}
		boxes := BlockStateShape(dripRange.Start + uint16(offset))
		if len(boxes) != len(want) {
			t.Fatalf("pointed_dripstone 偏移 %d 形状 = %v, want %v", offset, boxes, want)
		}
		for i := range want {
			if boxes[i] != want[i] {
				t.Fatalf("pointed_dripstone 偏移 %d 形状[%d] = %v, want %v", offset, i, boxes[i], want[i])
			}
		}
	}

	// 大滴水叶：facing(4) × tilt(none,unstable,partial,full) × waterlogged。
	dripLeaf, ok := BlockStateIDs["minecraft:big_dripleaf"]
	if !ok {
		t.Fatal("缺少 minecraft:big_dripleaf")
	}
	leafRange, ok := BlockStateRangeOf(dripLeaf)
	if !ok || leafRange.Name != "minecraft:big_dripleaf" || leafRange.End-leafRange.Start != 31 {
		t.Fatalf("big_dripleaf 状态区间异常：%+v ok=%v", leafRange, ok)
	}
	for offset := 0; offset < 32; offset++ {
		tilt := (offset % 8) / 2
		var want []ShapeBox
		switch tilt {
		case 2:
			want = []ShapeBox{{0, 11, 0, 16, 13, 16}}
		case 3:
			want = nil
		default:
			want = []ShapeBox{{0, 11, 0, 16, 15, 16}}
		}
		boxes := BlockStateShape(leafRange.Start + uint16(offset))
		if len(boxes) != len(want) {
			t.Fatalf("big_dripleaf 偏移 %d (tilt=%d) 形状 = %v, want %v", offset, tilt, boxes, want)
		}
		for i := range want {
			if boxes[i] != want[i] {
				t.Fatalf("big_dripleaf 偏移 %d (tilt=%d) 形状[%d] = %v, want %v", offset, tilt, i, boxes[i], want[i])
			}
		}
	}
}

// TestShapeExactRemainingDecorativeBlocks 验证灯笼、锁链、重核心、潮涌核心、
// 嗅探兽蛋、重生锚、末地传送门框架（含 eye=true）、避雷针、钟、紫水晶簇与灵魂沙的精确碰撞盒。
func TestShapeExactRemainingDecorativeBlocks(t *testing.T) {
	// 1) 重核心 / 潮涌核心 / 嗅探兽蛋 / 重生锚 / 灵魂沙
	singleCases := []struct {
		name string
		want ShapeBox
	}{
		{"minecraft:heavy_core", ShapeBox{4, 0, 4, 12, 8, 12}},
		{"minecraft:conduit", ShapeBox{5, 5, 5, 11, 11, 11}},
		{"minecraft:sniffer_egg", ShapeBox{1, 0, 2, 15, 16, 14}},
		{"minecraft:respawn_anchor", ShapeBox{0, 0, 0, 16, 16, 16}},
		{"minecraft:soul_sand", ShapeBox{0, 0, 0, 16, 14, 16}},
	}
	for _, tc := range singleCases {
		id, ok := BlockStateIDs[tc.name]
		if !ok {
			t.Fatalf("missing %s", tc.name)
		}
		boxes := BlockStateShape(id)
		if len(boxes) != 1 || boxes[0] != tc.want {
			t.Fatalf("%s shape = %v, want [%v]", tc.name, boxes, tc.want)
		}
	}

	// 2) 末地传送门框架 eye=true 增加 8×3×8 顶块
	frameEye, ok := BlockStateWithProps("minecraft:end_portal_frame", map[string]string{"facing": "north", "eye": "true"})
	if !ok {
		t.Fatal("missing end_portal_frame eye=true")
	}
	if boxes := BlockStateShape(frameEye); len(boxes) != 2 || !shapeHasBox(boxes, ShapeBox{4, 13, 4, 12, 16, 12}) {
		t.Fatalf("end_portal_frame eye=true shape = %v", boxes)
	}

	// 3) 悬挂灯笼（hanging=true）位于 y=1..8 / 8..10
	lanternDef := BlockStateIDs["minecraft:lantern"]
	lanternRange, _ := BlockStateRangeOf(lanternDef)
	hangingBoxes := BlockStateShape(lanternRange.Start) // hanging=true, waterlogged=true
	if !shapeHasBox(hangingBoxes, ShapeBox{5, 1, 5, 11, 8, 11}) || !shapeHasBox(hangingBoxes, ShapeBox{6, 8, 6, 10, 10, 10}) {
		t.Fatalf("hanging lantern shape = %v", hangingBoxes)
	}

	// 4) 锁链三轴方向
	chainRange, _ := BlockStateRangeOf(BlockStateIDs["minecraft:iron_chain"])
	if got := BlockStateShape(chainRange.Start); len(got) != 1 || got[0] != (ShapeBox{0, 6, 6, 16, 10, 10}) {
		t.Fatalf("iron_chain axis=x shape = %v", got)
	}
	if got := BlockStateShape(chainRange.Start + 4); len(got) != 1 || got[0] != (ShapeBox{6, 6, 0, 10, 10, 16}) {
		t.Fatalf("iron_chain axis=z shape = %v", got)
	}

	// 5) 避雷针非空且按 facing 区分轴向
	rodRange, _ := BlockStateRangeOf(BlockStateIDs["minecraft:lightning_rod"])
	if got := BlockStateShape(rodRange.Start); len(got) != 1 || got[0] != (ShapeBox{6, 6, 0, 10, 10, 16}) {
		t.Fatalf("lightning_rod north shape = %v", got)
	}
	if got := BlockStateShape(BlockStateIDs["minecraft:lightning_rod"]); len(got) != 1 || got[0] != (ShapeBox{6, 0, 6, 10, 16, 10}) {
		t.Fatalf("lightning_rod up shape = %v", got)
	}

	// 6) 紫水晶簇与小紫水晶芽按 facing 非空
	if got := BlockStateShape(BlockStateIDs["minecraft:amethyst_cluster"]); len(got) != 1 || got[0] != (ShapeBox{3, 0, 3, 13, 7, 13}) {
		t.Fatalf("amethyst_cluster up shape = %v", got)
	}
	if got := BlockStateShape(BlockStateIDs["minecraft:small_amethyst_bud"]); len(got) != 1 || got[0] != (ShapeBox{4, 0, 4, 12, 3, 12}) {
		t.Fatalf("small_amethyst_bud up shape = %v", got)
	}

	// 7) 钟按 attachment 区分 floor/ceiling/single_wall/double_wall
	bellRange, _ := BlockStateRangeOf(BlockStateIDs["minecraft:bell"])
	if got := BlockStateShape(bellRange.Start); len(got) != 1 || got[0] != (ShapeBox{0, 0, 4, 16, 16, 12}) {
		t.Fatalf("bell floor/north shape = %v", got)
	}
	if got := BlockStateShape(bellRange.Start + 8); len(got) != 3 || !shapeHasBox(got, ShapeBox{7, 13, 7, 9, 16, 9}) {
		t.Fatalf("bell ceiling shape = %v", got)
	}
}

// TestShapePistonHeadStairCornersAndSkulls 验证活塞/活塞头/移动中活塞、
// 四种楼梯转角（内/外×左/右×底/顶）与全部 7 种非玩家/玩家头颅（地面/墙面）的碰撞盒。
func TestShapePistonHeadStairCornersAndSkulls(t *testing.T) {
	// 1. 活塞底座（缩回=满格，伸出=12/16）与活塞头（头板+推杆，区分 short）
	retracted, ok := BlockStateWithProps("minecraft:piston", map[string]string{"facing": "up", "extended": "false"})
	if !ok {
		t.Fatal("missing piston retracted state")
	}
	if boxes := BlockStateShape(retracted); len(boxes) != 1 || boxes[0] != (ShapeBox{0, 0, 0, 16, 16, 16}) {
		t.Fatalf("retracted piston boxes = %v, want full cube", boxes)
	}
	extended, ok := BlockStateWithProps("minecraft:sticky_piston", map[string]string{"facing": "north", "extended": "true"})
	if !ok {
		t.Fatal("missing sticky_piston extended north state")
	}
	if boxes := BlockStateShape(extended); len(boxes) != 1 || boxes[0] != (ShapeBox{0, 0, 4, 16, 16, 16}) {
		t.Fatalf("extended sticky_piston north boxes = %v, want {0,0,4,16,16,16}", boxes)
	}
	headLong, ok := BlockStateWithProps("minecraft:piston_head", map[string]string{"facing": "east", "short": "false", "type": "normal"})
	if !ok {
		t.Fatal("missing piston_head east long state")
	}
	if boxes := BlockStateShape(headLong); len(boxes) != 2 || boxes[0] != (ShapeBox{12, 0, 0, 16, 16, 16}) || boxes[1] != (ShapeBox{0, 6, 6, 12, 10, 10}) {
		t.Fatalf("piston_head east long boxes = %v", boxes)
	}
	headShort, ok := BlockStateWithProps("minecraft:piston_head", map[string]string{"facing": "east", "short": "true", "type": "sticky"})
	if !ok {
		t.Fatal("missing piston_head east short state")
	}
	if boxes := BlockStateShape(headShort); len(boxes) != 2 || boxes[1] != (ShapeBox{4, 6, 6, 12, 10, 10}) {
		t.Fatalf("piston_head east short boxes = %v", boxes)
	}
	if moving, ok := BlockStateIDs["minecraft:moving_piston"]; !ok || len(BlockStateShape(moving)) != 0 {
		t.Fatalf("moving_piston should have empty collision shape")
	}

	// 2. 楼梯转角（facing=north(0), half=bottom(0)/top(1) 的四种转角：
	// PlacementStairsShape[name][half][facing][shape], shape: 0=straight,1=inner_left,2=inner_right,3=outer_left,4=outer_right）
	stairTable, ok := PlacementStairsShape["minecraft:oak_stairs"]
	if !ok {
		t.Fatal("missing PlacementStairsShape for minecraft:oak_stairs")
	}
	stairCases := []struct {
		half  int
		shape int
		want  int
	}{
		{0, 3, 2}, // bottom outer_left
		{0, 4, 2}, // bottom outer_right
		{0, 1, 3}, // bottom inner_left
		{0, 2, 3}, // bottom inner_right
		{1, 3, 2}, // top outer_left
		{1, 2, 3}, // top inner_right
	}
	for _, tc := range stairCases {
		st := stairTable[tc.half][0][tc.shape]
		if boxes := BlockStateShape(st); len(boxes) != tc.want {
			t.Fatalf("oak_stairs %+v (state=%d) boxes len = %d, want %d (%v)", tc, st, len(boxes), tc.want, boxes)
		}
	}

	// 3. 非玩家头颅（地面/墙面，含猪灵头加宽碰撞盒）
	for _, standing := range []string{
		"minecraft:skeleton_skull", "minecraft:wither_skeleton_skull",
		"minecraft:zombie_head", "minecraft:creeper_head", "minecraft:dragon_head",
	} {
		st := BlockStateIDs[standing]
		if boxes := BlockStateShape(st); len(boxes) != 1 || boxes[0] != (ShapeBox{4, 0, 4, 12, 8, 12}) {
			t.Fatalf("%s boxes = %v, want {4,0,4,12,8,12}", standing, boxes)
		}
	}
	if boxes := BlockStateShape(BlockStateIDs["minecraft:piglin_head"]); len(boxes) != 1 || boxes[0] != (ShapeBox{3, 0, 3, 13, 8, 13}) {
		t.Fatalf("piglin_head boxes = %v, want {3,0,3,13,8,13}", boxes)
	}
	if boxes := BlockStateShape(BlockStateIDs["minecraft:dragon_wall_head"]); len(boxes) != 1 || boxes[0] != (ShapeBox{4, 4, 8, 12, 12, 16}) {
		t.Fatalf("dragon_wall_head (north) boxes = %v, want {4,4,8,12,12,16}", boxes)
	}
	if boxes := BlockStateShape(BlockStateIDs["minecraft:piglin_wall_head"]); len(boxes) != 1 || boxes[0] != (ShapeBox{3, 4, 8, 13, 12, 16}) {
		t.Fatalf("piglin_wall_head (north) boxes = %v, want {3,4,8,13,12,16}", boxes)
	}
}
