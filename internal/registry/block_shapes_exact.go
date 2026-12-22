//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "strings"

// 原版 1.21.11 方块碰撞形状精确覆盖。
//
// 生成表来自 reports/blocks.json 的旧批次数据，部分装饰性方块曾使用近似盒
// 或无碰撞（花盆、蜡烛、漏斗、堆肥桶、铁砧、砂轮、海龟蛋等）。这里按
// 反编译源码常量在包初始化时覆盖对应状态，保持查找热路径仍是一次数组访问。
// tools/genregistries/shapes.go 已同步为同一组常量，后续重新生成后本文件
// 仍保持幂等（仅追加等价形状）。

var exactShapeIDs map[string]uint16

func registerExactShape(boxes []ShapeBox) uint16 {
	key := shapeBoxesKey(boxes)
	if id, ok := exactShapeIDs[key]; ok {
		return id
	}
	id := uint16(len(blockShapeSpans))
	start := len(blockShapeBoxes)
	blockShapeBoxes = append(blockShapeBoxes, boxes...)
	blockShapeSpans = append(blockShapeSpans, [2]uint16{uint16(start), uint16(len(blockShapeBoxes))})
	exactShapeIDs[key] = id
	return id
}

func shapeBoxesKey(boxes []ShapeBox) string {
	if len(boxes) == 0 {
		return ""
	}
	var b strings.Builder
	b.Grow(len(boxes) * 6)
	for _, box := range boxes {
		b.WriteByte(byte(box.X1))
		b.WriteByte(byte(box.Y1))
		b.WriteByte(byte(box.Z1))
		b.WriteByte(byte(box.X2))
		b.WriteByte(byte(box.Y2))
		b.WriteByte(byte(box.Z2))
	}
	return b.String()
}

func setStateExactShape(state uint16, boxes []ShapeBox) {
	if int(state) >= len(blockStateShapes) {
		return
	}
	blockStateShapes[state] = registerExactShape(boxes)
}

func init() {
	exactShapeIDs = make(map[string]uint16, 64)
	// 复用来避免把生成表里的既有形状重复追加：先登记现有形状。
	for id, span := range blockShapeSpans {
		key := shapeBoxesKey(blockShapeBoxes[span[0]:span[1]])
		if _, exists := exactShapeIDs[key]; !exists {
			exactShapeIDs[key] = uint16(id)
		}
	}

	overrideProps := func(name string, shape func(map[string]string) []ShapeBox) {
		for _, state := range BlockPropertyStates[name] {
			setStateExactShape(state.ID, shape(state.Props))
		}
	}

	overrideProps("minecraft:hopper", func(props map[string]string) []ShapeBox {
		boxes := []ShapeBox{
			{0, 10, 0, 16, 11, 16},
			{0, 11, 0, 2, 16, 16}, {14, 11, 0, 16, 16, 16},
			{2, 11, 0, 14, 16, 2}, {2, 11, 14, 14, 16, 16},
			{4, 4, 4, 12, 10, 12},
		}
		switch props["facing"] {
		case "north":
			boxes = append(boxes, ShapeBox{6, 4, 0, 10, 8, 4})
		case "south":
			boxes = append(boxes, ShapeBox{6, 4, 12, 10, 8, 16})
		case "west":
			boxes = append(boxes, ShapeBox{0, 4, 6, 4, 8, 10})
		case "east":
			boxes = append(boxes, ShapeBox{12, 4, 6, 16, 8, 10})
		default:
			boxes = append(boxes, ShapeBox{6, 0, 6, 10, 4, 10})
		}
		return boxes
	})

	// 堆肥桶碰撞盒对全部 level 都使用 SHAPES[0]（原版 getCollisionShape）。
	composter := []ShapeBox{
		{0, 0, 0, 16, 2, 16},
		{0, 2, 0, 2, 16, 16}, {14, 2, 0, 16, 16, 16},
		{2, 2, 0, 14, 16, 2}, {2, 2, 14, 14, 16, 16},
	}
	overrideProps("minecraft:composter", func(map[string]string) []ShapeBox { return composter })

	overrideProps("minecraft:candle", func(props map[string]string) []ShapeBox {
		switch props["candles"] {
		case "2":
			return []ShapeBox{{5, 0, 6, 11, 6, 9}}
		case "3":
			return []ShapeBox{{5, 0, 6, 10, 6, 11}}
		case "4":
			return []ShapeBox{{5, 0, 5, 11, 6, 10}}
		default:
			return []ShapeBox{{7, 0, 7, 9, 6, 9}}
		}
	})

	overrideProps("minecraft:anvil", func(props map[string]string) []ShapeBox {
		base := ShapeBox{2, 0, 2, 14, 4, 14}
		if props["facing"] == "east" || props["facing"] == "west" {
			return []ShapeBox{
				base,
				{3, 4, 4, 13, 5, 12}, {4, 5, 6, 12, 10, 10},
				{0, 10, 3, 16, 16, 13},
			}
		}
		return []ShapeBox{
			base,
			{4, 4, 3, 12, 5, 13}, {6, 5, 4, 10, 10, 12},
			{3, 10, 0, 13, 16, 16},
		}
	})

	// 滴水石锥全状态碰撞形状。1.21.11 PointedDripstoneBlock（反编译 efq）：
	// SHAPE_TIP_MERGE=(5,0,5,11,16,11)、SHAPE_TIP_UP=(5,0,5,11,11,11)、
	// SHAPE_TIP_DOWN=(5,5,5,11,16,11)、SHAPE_FRUSTUM=(4,0,4,12,16,12)、
	// SHAPE_MIDDLE=(3,0,3,13,16,13)、SHAPE_BASE=(2,0,2,14,16,14)。
	// blocks.json 状态布局为 thickness(5) × vertical_direction(up/down) ×
	// waterlogged(true/false)，见 precipitation.go 的推导。
	if def, ok := BlockStateIDs["minecraft:pointed_dripstone"]; ok {
		if r, ok := BlockStateRangeOf(def); ok && r.Name == "minecraft:pointed_dripstone" && int(r.End-r.Start) == 19 {
			for id := int(r.Start); id <= int(r.End); id++ {
				offset := id - int(r.Start)
				thickness := offset / 4
				stalactite := (offset/2)%2 == 1
				setStateExactShape(uint16(id), exactPointedDripstoneBoxes(thickness, stalactite))
			}
		}
	}

	// 末地烛全状态碰撞形状。1.21.11 RodBlock（反编译 egi）：按 facing 的轴
	// 取 4×4 截面；FACING 属性顺序为 north,east,south,west,up,down
	// （BlockStateProperties.FACING），默认状态为 up（区间起点 + 4）。
	if def, ok := BlockStateIDs["minecraft:end_rod"]; ok {
		if r, ok := BlockStateRangeOf(def); ok && r.Name == "minecraft:end_rod" && int(r.End-r.Start) == 5 && def == r.Start+4 {
			for offset := 0; offset < 6; offset++ {
				var boxes []ShapeBox
				switch offset {
				case 0, 2: // north, south
					boxes = []ShapeBox{{6, 6, 0, 10, 10, 16}}
				case 1, 3: // east, west
					boxes = []ShapeBox{{0, 6, 6, 16, 10, 10}}
				default: // up, down
					boxes = []ShapeBox{{6, 0, 6, 10, 16, 10}}
				}
				setStateExactShape(r.Start+uint16(offset), boxes)
			}
		}
	}

	// 大滴水叶碰撞形状。1.21.11 BigDripleafBlock（反编译 dzn）：
	// getCollisionShape 取 SHAPE_LEAF[TILT]：none/unstable=(0,11,0,16,15,16)、
	// partial=(0,11,0,16,13,16)、full=空。blocks.json 状态布局为
	// facing(4) × tilt(none,unstable,partial,full) × waterlogged(true/false)，
	// 见 blocks.go 的 bigDripleafRangeOf 推导。
	if def, ok := BlockStateIDs["minecraft:big_dripleaf"]; ok {
		if r, ok := BlockStateRangeOf(def); ok && r.Name == "minecraft:big_dripleaf" && int(r.End-r.Start) == 31 {
			// facing 每组 8 个状态、tilt 每组 2 个状态（waterlogged 最内层）。
			const bigDripleafFacingStride = 8
			const bigDripleafTiltStride = 2
			for id := int(r.Start); id <= int(r.End); id++ {
				tilt := (id - int(r.Start)) % bigDripleafFacingStride / bigDripleafTiltStride
				var boxes []ShapeBox
				switch tilt {
				case 2: // partial
					boxes = []ShapeBox{{0, 11, 0, 16, 13, 16}}
				case 3: // full
					boxes = nil
				default: // none, unstable
					boxes = []ShapeBox{{0, 11, 0, 16, 15, 16}}
				}
				setStateExactShape(uint16(id), boxes)
			}
		}
	}

	// 花盆与全部 potted_* 方块共用 FlowerPotBlock.SHAPE。
	flowerPot := []ShapeBox{{5, 0, 5, 11, 6, 11}}
	for _, r := range blockStateNameRanges {
		if r.Name != "minecraft:flower_pot" && !strings.HasPrefix(r.Name, "minecraft:potted_") {
			continue
		}
		for id := int(r.Start); id <= int(r.End); id++ {
			setStateExactShape(uint16(id), flowerPot)
		}
	}

	// 海龟蛋：1 颗 3..12×7，多颗 1..15×7；HATCH×EGGS 状态按区间顺序。
	for _, r := range blockStateNameRanges {
		if r.Name != "minecraft:turtle_egg" {
			continue
		}
		for id := int(r.Start); id <= int(r.End); id++ {
			eggs := (id-int(r.Start))%4 + 1
			if eggs > 1 {
				setStateExactShape(uint16(id), []ShapeBox{{1, 0, 1, 15, 7, 15}})
			} else {
				setStateExactShape(uint16(id), []ShapeBox{{3, 0, 3, 12, 7, 12}})
			}
		}
	}

	// 砂轮状态不在 BlockPropertyStates 中，按原版状态 ID 顺序还原：
	// FACE(floor,wall,ceiling) × FACING(north,south,west,east)。
	faces := [3]string{"floor", "wall", "ceiling"}
	facings := [4]string{"north", "south", "west", "east"}
	for _, r := range blockStateNameRanges {
		if r.Name != "minecraft:grindstone" || int(r.End-r.Start)+1 != 12 {
			continue
		}
		for i := 0; i < 12; i++ {
			boxes := exactGrindstoneBoxes(faces[i/4], facings[i%4])
			setStateExactShape(r.Start+uint16(i), boxes)
		}
	}
}

// exactPointedDripstoneBoxes 返回原版 PointedDripstoneBlock 的碰撞形状
// （1/16 单位）。thickness 序号：0=tip_merge、1=tip、2=frustum、
// 3=middle、4=base；stalactite 为 vertical_direction=down。
func exactPointedDripstoneBoxes(thickness int, stalactite bool) []ShapeBox {
	switch thickness {
	case 0: // tip_merge
		return []ShapeBox{{5, 0, 5, 11, 16, 11}}
	case 1: // tip
		if stalactite {
			return []ShapeBox{{5, 5, 5, 11, 16, 11}}
		}
		return []ShapeBox{{5, 0, 5, 11, 11, 11}}
	case 2: // frustum
		return []ShapeBox{{4, 0, 4, 12, 16, 12}}
	case 3: // middle
		return []ShapeBox{{3, 0, 3, 13, 16, 13}}
	default: // base
		return []ShapeBox{{2, 0, 2, 14, 16, 14}}
	}
}

func exactGrindstoneBoxes(face, facing string) []ShapeBox {
	ns := facing == "north" || facing == "south"
	if face == "floor" || face == "" {
		if ns {
			return []ShapeBox{
				{2, 0, 6, 4, 7, 10}, {2, 7, 5, 4, 13, 11},
				{12, 0, 6, 14, 7, 10}, {12, 7, 5, 14, 13, 11},
				{4, 4, 2, 12, 16, 14},
			}
		}
		return []ShapeBox{
			{6, 0, 2, 10, 7, 4}, {5, 7, 2, 11, 13, 4},
			{6, 0, 12, 10, 7, 14}, {5, 7, 12, 11, 13, 14},
			{2, 4, 4, 14, 16, 12},
		}
	}
	if face == "ceiling" {
		if ns {
			return []ShapeBox{
				{2, 9, 6, 4, 16, 10}, {2, 3, 5, 4, 9, 11},
				{12, 9, 6, 14, 16, 10}, {12, 3, 5, 14, 9, 11},
				{4, 0, 2, 12, 12, 14},
			}
		}
		return []ShapeBox{
			{6, 9, 2, 10, 16, 4}, {5, 3, 2, 11, 9, 4},
			{6, 9, 12, 10, 16, 14}, {5, 3, 12, 11, 9, 14},
			{2, 0, 4, 14, 12, 12},
		}
	}
	switch facing {
	case "north":
		return []ShapeBox{
			{2, 6, 7, 4, 10, 16}, {2, 5, 3, 4, 11, 9},
			{12, 6, 7, 14, 10, 16}, {12, 5, 3, 14, 11, 9},
			{4, 2, 0, 12, 14, 12},
		}
	case "south":
		return []ShapeBox{
			{2, 6, 0, 4, 10, 7}, {2, 5, 7, 4, 11, 13},
			{12, 6, 0, 14, 10, 7}, {12, 5, 7, 14, 11, 13},
			{4, 2, 4, 12, 14, 16},
		}
	case "east":
		return []ShapeBox{
			{0, 6, 2, 9, 10, 4}, {7, 5, 2, 13, 11, 4},
			{0, 6, 12, 9, 10, 14}, {7, 5, 12, 13, 11, 14},
			{4, 2, 4, 16, 14, 12},
		}
	default: // west
		return []ShapeBox{
			{7, 6, 2, 16, 10, 4}, {3, 5, 2, 9, 11, 4},
			{7, 6, 12, 16, 10, 14}, {3, 5, 12, 9, 11, 14},
			{0, 2, 4, 12, 14, 12},
		}
	}
}
