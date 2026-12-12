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
