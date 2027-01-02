//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"math"
	"strings"
)

// 原版 1.21.11 方块碰撞形状精确覆盖。
//
// 生成表来自 reports/blocks.json 的旧批次数据，部分装饰性方块曾使用近似盒
// 或无碰撞（花盆、蜡烛、漏斗、堆肥桶、铁砧、砂轮、海龟蛋等）。这里按
// 反编译源码常量在包初始化时覆盖对应状态，保持查找热路径仍是一次数组访问。
// tools/genregistries/shapes.go 已同步为同一组常量，后续重新生成后本文件
// 仍保持幂等（仅追加等价形状）。

var exactShapeIDs map[string]uint16

func registerExactShape(boxes []ShapeBox) uint16 {
	if len(boxes) == 0 {
		if id, ok := exactShapeIDs[""]; ok {
			return id
		}
		id := uint16(len(blockShapeSpans))
		start := len(blockShapeBoxes)
		blockShapeSpans = append(blockShapeSpans, [2]uint16{uint16(start), uint16(start)})
		exactShapeIDs[""] = id
		return id
	}
	key := shapeBoxesKey(boxes)
	if id, ok := exactShapeIDs[key]; ok {
		return id
	}
	if len(blockShapeSpans) >= math.MaxUint16 || len(blockShapeBoxes)+len(boxes) > math.MaxUint16 {
		return 0
	}
	id := uint16(len(blockShapeSpans))
	start := len(blockShapeBoxes)
	blockShapeBoxes = append(blockShapeBoxes, boxes...)
	blockShapeSpans = append(blockShapeSpans, [2]uint16{uint16(start), uint16(len(blockShapeBoxes))})
	exactShapeIDs[key] = id
	return id
}

func shapeBoxesKey(boxes []ShapeBox) string {
	n := len(boxes)
	if n == 0 {
		return ""
	}
	total := n * 6
	var stack [48]byte
	var buf []byte
	if total <= len(stack) {
		buf = stack[:total]
	} else {
		buf = make([]byte, total)
	}
	for i, box := range boxes {
		off := i * 6
		buf[off] = byte(box.X1)
		buf[off+1] = byte(box.Y1)
		buf[off+2] = byte(box.Z1)
		buf[off+3] = byte(box.X2)
		buf[off+4] = byte(box.Y2)
		buf[off+5] = byte(box.Z2)
	}
	return string(buf)
}

func setStateExactShape(state uint16, boxes []ShapeBox) {
	if int(state) >= len(blockStateShapes) {
		return
	}
	blockStateShapes[state] = registerExactShape(boxes)
}

func init() {
	exactShapeIDs = make(map[string]uint16, len(blockShapeSpans)+64)
	// 复用来避免把生成表里的既有形状重复追加：先登记现有形状。
	for id, span := range blockShapeSpans {
		if span[0] > span[1] || int(span[1]) > len(blockShapeBoxes) {
			continue
		}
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

	// 末地传送门框架：eye=true 在底座 13/16 上叠加 8×3×8 末影之眼顶块。
	endPortalBase := []ShapeBox{{0, 0, 0, 16, 13, 16}}
	endPortalEye := []ShapeBox{{0, 0, 0, 16, 13, 16}, {4, 13, 4, 12, 16, 12}}
	overrideProps("minecraft:end_portal_frame", func(props map[string]string) []ShapeBox {
		if props["eye"] == "true" {
			return endPortalEye
		}
		return endPortalBase
	})

	// 单次扫描 blockStateNameRanges 完成全部区间驱动的精确碰撞盒覆盖：
	// 花盆/potted_*、海龟蛋、砂轮、灯笼（含铜灯笼家族）、锁链（含铜锁链家族）、
	// 重核心、潮涌核心、嗅探兽蛋、重生锚、灵魂沙、避雷针家族、钟、紫水晶簇/芽、
	// 移动活塞、头颅及 1.21.9+ 展示架（*_shelf）。
	flowerPot := []ShapeBox{{5, 0, 5, 11, 6, 11}}
	turtleEggSingle := []ShapeBox{{3, 0, 3, 12, 7, 12}}
	turtleEggMulti := []ShapeBox{{1, 0, 1, 15, 7, 15}}
	faces := [3]string{"floor", "wall", "ceiling"}
	facings := [4]string{"north", "south", "west", "east"}
	bellAttachments := [4]string{"floor", "ceiling", "single_wall", "double_wall"}
	rodFacings := [6]string{"north", "east", "south", "west", "up", "down"}
	rodX := []ShapeBox{{0, 6, 6, 16, 10, 10}}
	rodY := []ShapeBox{{6, 0, 6, 10, 16, 10}}
	rodZ := []ShapeBox{{6, 6, 0, 10, 10, 16}}
	lanternHanging := []ShapeBox{{5, 1, 5, 11, 8, 11}, {6, 8, 6, 10, 10, 10}}
	lanternStanding := []ShapeBox{{5, 0, 5, 11, 7, 11}, {6, 7, 6, 10, 9, 10}}
	soulSand := []ShapeBox{{0, 0, 0, 16, 14, 16}}
	heavyCore := []ShapeBox{{4, 0, 4, 12, 8, 12}}
	conduit := []ShapeBox{{5, 5, 5, 11, 11, 11}}
	snifferEgg := []ShapeBox{{1, 0, 2, 15, 16, 14}}
	respawnAnchor := []ShapeBox{{0, 0, 0, 16, 16, 16}}
	skullBox := []ShapeBox{{4, 0, 4, 12, 8, 12}}
	piglinSkullBox := []ShapeBox{{3, 0, 3, 13, 8, 13}}
	shelfNorth := []ShapeBox{{0, 0, 11, 16, 16, 16}}
	shelfSouth := []ShapeBox{{0, 0, 0, 16, 16, 5}}
	shelfWest := []ShapeBox{{11, 0, 0, 16, 16, 16}}
	shelfEast := []ShapeBox{{0, 0, 0, 5, 16, 16}}
	wallFacings := [4]string{"north", "south", "west", "east"}

	for _, r := range blockStateNameRanges {
		name := r.Name
		switch {
		case name == "minecraft:flower_pot" || strings.HasPrefix(name, "minecraft:potted_"):
			for id := int(r.Start); id <= int(r.End); id++ {
				setStateExactShape(uint16(id), flowerPot)
			}
		case name == "minecraft:turtle_egg":
			for id := int(r.Start); id <= int(r.End); id++ {
				eggs := (id-int(r.Start))%4 + 1
				if eggs > 1 {
					setStateExactShape(uint16(id), turtleEggMulti)
				} else {
					setStateExactShape(uint16(id), turtleEggSingle)
				}
			}
		case name == "minecraft:grindstone" && int(r.End-r.Start)+1 == 12:
			for i := 0; i < 12; i++ {
				boxes := exactGrindstoneBoxes(faces[i/4], facings[i%4])
				setStateExactShape(r.Start+uint16(i), boxes)
			}
		case name == "minecraft:soul_sand":
			for id := int(r.Start); id <= int(r.End); id++ {
				setStateExactShape(uint16(id), soulSand)
			}
		case name == "minecraft:heavy_core":
			for id := int(r.Start); id <= int(r.End); id++ {
				setStateExactShape(uint16(id), heavyCore)
			}
		case name == "minecraft:conduit":
			for id := int(r.Start); id <= int(r.End); id++ {
				setStateExactShape(uint16(id), conduit)
			}
		case name == "minecraft:sniffer_egg":
			for id := int(r.Start); id <= int(r.End); id++ {
				setStateExactShape(uint16(id), snifferEgg)
			}
		case name == "minecraft:respawn_anchor":
			for id := int(r.Start); id <= int(r.End); id++ {
				setStateExactShape(uint16(id), respawnAnchor)
			}
		case name == "minecraft:bell" && int(r.End-r.Start)+1 == 32:
			for i := 0; i < 32; i++ {
				setStateExactShape(r.Start+uint16(i), exactBellBoxes(bellAttachments[i/8], facings[(i%8)/2]))
			}
		case strings.HasSuffix(name, "_chain") && int(r.End-r.Start)+1 == 6:
			for i := 0; i < 6; i++ {
				switch i / 2 {
				case 0: // x
					setStateExactShape(r.Start+uint16(i), rodX)
				case 2: // z
					setStateExactShape(r.Start+uint16(i), rodZ)
				default: // y
					setStateExactShape(r.Start+uint16(i), rodY)
				}
			}
		case (name == "minecraft:lantern" || strings.HasSuffix(name, "_lantern")) &&
			name != "minecraft:jack_o_lantern" && name != "minecraft:sea_lantern" &&
			int(r.End-r.Start)+1 == 4:
			for i := 0; i < 4; i++ {
				if i/2 == 0 { // hanging=true
					setStateExactShape(r.Start+uint16(i), lanternHanging)
				} else { // hanging=false
					setStateExactShape(r.Start+uint16(i), lanternStanding)
				}
			}
		case (name == "minecraft:lightning_rod" || strings.HasSuffix(name, "_lightning_rod")) &&
			int(r.End-r.Start)+1 == 24:
			for i := 0; i < 24; i++ {
				switch rodFacings[i/4] {
				case "north", "south":
					setStateExactShape(r.Start+uint16(i), rodZ)
				case "east", "west":
					setStateExactShape(r.Start+uint16(i), rodX)
				default:
					setStateExactShape(r.Start+uint16(i), rodY)
				}
			}
		case (name == "minecraft:amethyst_cluster" ||
			name == "minecraft:large_amethyst_bud" ||
			name == "minecraft:medium_amethyst_bud" ||
			name == "minecraft:small_amethyst_bud") && int(r.End-r.Start)+1 == 12:
			for i := 0; i < 12; i++ {
				setStateExactShape(r.Start+uint16(i), exactAmethystClusterBoxes(name, rodFacings[i/2]))
			}
		case name == "minecraft:moving_piston":
			for st := r.Start; st <= r.End; st++ {
				setStateExactShape(st, nil)
			}
		case name == "minecraft:skeleton_skull" ||
			name == "minecraft:wither_skeleton_skull" ||
			name == "minecraft:zombie_head" ||
			name == "minecraft:player_head" ||
			name == "minecraft:creeper_head" ||
			name == "minecraft:dragon_head":
			for st := r.Start; st <= r.End; st++ {
				setStateExactShape(st, skullBox)
			}
		case name == "minecraft:piglin_head":
			for st := r.Start; st <= r.End; st++ {
				setStateExactShape(st, piglinSkullBox)
			}
		case (name == "minecraft:skeleton_wall_skull" ||
			name == "minecraft:wither_skeleton_wall_skull" ||
			name == "minecraft:zombie_wall_head" ||
			name == "minecraft:player_wall_head" ||
			name == "minecraft:creeper_wall_head" ||
			name == "minecraft:dragon_wall_head" ||
			name == "minecraft:piglin_wall_head") && int(r.End-r.Start)+1 == 8:
			isPiglin := name == "minecraft:piglin_wall_head"
			for i := 0; i < 8; i++ {
				setStateExactShape(r.Start+uint16(i), exactWallSkullBoxes(wallFacings[i/2], isPiglin))
			}
		case strings.HasSuffix(name, "_shelf"):
			for st := r.Start; st <= r.End; st++ {
				_, props, ok := StateProps(st)
				facing := "north"
				if ok && props["facing"] != "" {
					facing = props["facing"]
				}
				switch facing {
				case "south":
					setStateExactShape(st, shelfSouth)
				case "west":
					setStateExactShape(st, shelfWest)
				case "east":
					setStateExactShape(st, shelfEast)
				default: // north
					setStateExactShape(st, shelfNorth)
				}
			}
		}
	}

	// 活塞底座与活塞头精确碰撞形状（原版 PistonBaseBlock / PistonHeadBlock）。
	overrideProps("minecraft:piston", exactPistonBaseBoxes)
	overrideProps("minecraft:sticky_piston", exactPistonBaseBoxes)
	overrideProps("minecraft:piston_head", exactPistonHeadBoxes)

	// 初始化完成后释放去重索引，避免常驻内存占用。
	exactShapeIDs = nil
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

func exactBellBoxes(attachment, facing string) []ShapeBox {
	switch attachment {
	case "floor":
		if facing == "north" || facing == "south" {
			return []ShapeBox{{0, 0, 4, 16, 16, 12}}
		}
		return []ShapeBox{{4, 0, 0, 12, 16, 16}}
	case "ceiling":
		return []ShapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}, {7, 13, 7, 9, 16, 9}}
	case "single_wall":
		body := []ShapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}}
		switch facing {
		case "north":
			return append(body, ShapeBox{7, 13, 0, 9, 15, 13})
		case "south":
			return append(body, ShapeBox{7, 13, 3, 9, 15, 16})
		case "east":
			return append(body, ShapeBox{3, 13, 7, 16, 15, 9})
		default:
			return append(body, ShapeBox{0, 13, 7, 13, 15, 9})
		}
	case "double_wall":
		body := []ShapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}}
		if facing == "north" || facing == "south" {
			return append(body, ShapeBox{7, 13, 0, 9, 15, 16})
		}
		return append(body, ShapeBox{0, 13, 7, 16, 15, 9})
	default:
		return []ShapeBox{{4, 4, 4, 12, 6, 12}, {5, 6, 5, 11, 13, 11}}
	}
}

func exactAmethystClusterBoxes(name, facing string) []ShapeBox {
	var h, off uint8 = 7, 3
	switch name {
	case "minecraft:large_amethyst_bud":
		h, off = 5, 3
	case "minecraft:medium_amethyst_bud":
		h, off = 4, 3
	case "minecraft:small_amethyst_bud":
		h, off = 3, 4
	}
	hi := 16 - off
	switch facing {
	case "down":
		return []ShapeBox{{off, 16 - h, off, hi, 16, hi}}
	case "north":
		return []ShapeBox{{off, off, 16 - h, hi, hi, 16}}
	case "south":
		return []ShapeBox{{off, off, 0, hi, hi, h}}
	case "east":
		return []ShapeBox{{0, off, off, h, hi, hi}}
	case "west":
		return []ShapeBox{{16 - h, off, off, 16, hi, hi}}
	default:
		return []ShapeBox{{off, 0, off, hi, h, hi}}
	}
}

func exactPistonBaseBoxes(props map[string]string) []ShapeBox {
	if props["extended"] != "true" {
		return []ShapeBox{{0, 0, 0, 16, 16, 16}}
	}
	switch props["facing"] {
	case "down":
		return []ShapeBox{{0, 4, 0, 16, 16, 16}}
	case "up":
		return []ShapeBox{{0, 0, 0, 16, 12, 16}}
	case "north":
		return []ShapeBox{{0, 0, 4, 16, 16, 16}}
	case "south":
		return []ShapeBox{{0, 0, 0, 16, 16, 12}}
	case "west":
		return []ShapeBox{{4, 0, 0, 16, 16, 16}}
	case "east":
		return []ShapeBox{{0, 0, 0, 12, 16, 16}}
	default:
		return []ShapeBox{{0, 0, 0, 16, 16, 16}}
	}
}

func exactPistonHeadBoxes(props map[string]string) []ShapeBox {
	short := props["short"] == "true"
	switch props["facing"] {
	case "down":
		if short {
			return []ShapeBox{{0, 0, 0, 16, 4, 16}, {6, 4, 6, 10, 12, 10}}
		}
		return []ShapeBox{{0, 0, 0, 16, 4, 16}, {6, 4, 6, 10, 16, 10}}
	case "up":
		if short {
			return []ShapeBox{{0, 12, 0, 16, 16, 16}, {6, 4, 6, 10, 12, 10}}
		}
		return []ShapeBox{{0, 12, 0, 16, 16, 16}, {6, 0, 6, 10, 12, 10}}
	case "north":
		if short {
			return []ShapeBox{{0, 0, 0, 16, 16, 4}, {6, 6, 4, 10, 10, 12}}
		}
		return []ShapeBox{{0, 0, 0, 16, 16, 4}, {6, 6, 4, 10, 10, 16}}
	case "south":
		if short {
			return []ShapeBox{{0, 0, 12, 16, 16, 16}, {6, 6, 4, 10, 10, 12}}
		}
		return []ShapeBox{{0, 0, 12, 16, 16, 16}, {6, 6, 0, 10, 10, 12}}
	case "west":
		if short {
			return []ShapeBox{{0, 0, 0, 4, 16, 16}, {4, 6, 6, 12, 10, 10}}
		}
		return []ShapeBox{{0, 0, 0, 4, 16, 16}, {4, 6, 6, 16, 10, 10}}
	case "east":
		if short {
			return []ShapeBox{{12, 0, 0, 16, 16, 16}, {4, 6, 6, 12, 10, 10}}
		}
		return []ShapeBox{{12, 0, 0, 16, 16, 16}, {0, 6, 6, 12, 10, 10}}
	default:
		return []ShapeBox{{0, 0, 0, 16, 16, 4}, {6, 6, 4, 10, 10, 16}}
	}
}

func exactWallSkullBoxes(facing string, isPiglin bool) []ShapeBox {
	if isPiglin {
		switch facing {
		case "north":
			return []ShapeBox{{3, 4, 8, 13, 12, 16}}
		case "south":
			return []ShapeBox{{3, 4, 0, 13, 12, 8}}
		case "west":
			return []ShapeBox{{8, 4, 3, 16, 12, 13}}
		default: // east
			return []ShapeBox{{0, 4, 3, 8, 12, 13}}
		}
	}
	switch facing {
	case "north":
		return []ShapeBox{{4, 4, 8, 12, 12, 16}}
	case "south":
		return []ShapeBox{{4, 4, 0, 12, 12, 8}}
	case "west":
		return []ShapeBox{{8, 4, 4, 16, 12, 12}}
	default: // east
		return []ShapeBox{{0, 4, 4, 8, 12, 12}}
	}
}
