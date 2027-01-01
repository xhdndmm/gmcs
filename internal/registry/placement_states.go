//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "strconv"

// StairState 按半格/朝向/shape/waterlogged 查找台阶状态。
// 未提供的属性使用原版默认值：half=bottom、facing=north、shape=straight、
// waterlogged=false。未知属性或非法值返回 false，调用方应报错而不是
// 静默接受错误状态。
func StairState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementStairsShape[name]
	if !ok {
		return 0, false
	}
	wet := false
	half := 0
	facing := 0
	shape := 0
	for key, value := range props {
		switch key {
		case "half":
			switch value {
			case "bottom":
				half = 0
			case "top":
				half = 1
			default:
				return 0, false
			}
		case "facing":
			switch value {
			case "north":
				facing = 0
			case "south":
				facing = 1
			case "west":
				facing = 2
			case "east":
				facing = 3
			default:
				return 0, false
			}
		case "shape":
			switch value {
			case "straight":
				shape = 0
			case "inner_left":
				shape = 1
			case "inner_right":
				shape = 2
			case "outer_left":
				shape = 3
			case "outer_right":
				shape = 4
			default:
				return 0, false
			}
		case "waterlogged":
			switch value {
			case "true":
				wet = true
			case "false":
				wet = false
			default:
				return 0, false
			}
		default:
			return 0, false
		}
	}
	if wet {
		table = PlacementStairsShapeWaterlogged[name]
	}
	return table[half][facing][shape], true
}

// SlabState 按 type/waterlogged 查找半砖状态。未提供的属性使用
// type=bottom、waterlogged=false。
func SlabState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementSlabs[name]
	if !ok {
		return 0, false
	}
	wet := false
	typ := 0
	for key, value := range props {
		switch key {
		case "type":
			switch value {
			case "bottom":
				typ = 0
			case "top":
				typ = 1
			case "double":
				typ = 2
			default:
				return 0, false
			}
		case "waterlogged":
			switch value {
			case "true":
				wet = true
			case "false":
				wet = false
			default:
				return 0, false
			}
		default:
			return 0, false
		}
	}
	if wet {
		table = PlacementSlabsWaterlogged[name]
	}
	return table[typ], true
}

// IsStairName 报告方块名是否为台阶（含 copper 等所有注册表台阶）。
func IsStairName(name string) bool {
	_, ok := PlacementStairsShape[name]
	return ok
}

// IsSlabName 报告方块名是否为半砖。
func IsSlabName(name string) bool {
	_, ok := PlacementSlabs[name]
	return ok
}

// WaterloggedStateForPlacement 把 dry 的台阶/半砖状态转换为对应的
// waterlogged=true 状态。用于玩家在水中放置方块时保留水源；其他方块
// 返回 false。
func WaterloggedStateForPlacement(state uint16) (uint16, bool) {
	if BlockStateWaterlogged(state) {
		return 0, false
	}
	next, ok := BlockStateWaterloggedPair(state)
	if !ok || !BlockStateWaterlogged(next) {
		return 0, false
	}
	return next, true
}

// IsDoorName 报告方块名是否为门。
func IsDoorName(name string) bool {
	_, ok := PlacementDoors[name]
	return ok
}

// IsTrapdoorName 报告方块名是否为活板门。
func IsTrapdoorName(name string) bool {
	_, ok := PlacementTrapdoors[name]
	return ok
}

// IsFenceGateName 报告方块名是否为栅栏门。
func IsFenceGateName(name string) bool {
	_, ok := PlacementFenceGates[name]
	return ok
}

func boolProperty(value string) (bool, bool) {
	switch value {
	case "true":
		return true, true
	case "false":
		return false, true
	}
	return false, false
}

func horizontalFacingIndex(value string) (int, bool) {
	switch value {
	case "north":
		return 0, true
	case "south":
		return 1, true
	case "west":
		return 2, true
	case "east":
		return 3, true
	}
	return 0, false
}

// DoorState 按 half/facing/hinge/open/powered 查找门状态；缺省值为
// lower/north/left/false/false。门没有 waterlogged 属性。
func DoorState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementDoors[name]
	if !ok {
		return 0, false
	}
	half, facing, hinge := 0, 0, 0
	open, powered := false, false
	for key, value := range props {
		switch key {
		case "half":
			switch value {
			case "lower":
				half = 0
			case "upper":
				half = 1
			default:
				return 0, false
			}
		case "facing":
			var ok bool
			facing, ok = horizontalFacingIndex(value)
			if !ok {
				return 0, false
			}
		case "hinge":
			switch value {
			case "left":
				hinge = 0
			case "right":
				hinge = 1
			default:
				return 0, false
			}
		case "open":
			var ok bool
			open, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		case "powered":
			var ok bool
			powered, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	switch {
	case !open && !powered:
		// table is already PlacementDoors[name]
	case open && !powered:
		table = PlacementDoorsOpen[name]
	case open && powered:
		table = PlacementDoorsPowered[name]
	default:
		table = PlacementDoorsClosedPowered[name]
	}
	return table[half][facing][hinge], true
}

// TrapdoorState 按 half/facing/open/powered/waterlogged 查找活板门状态。
func TrapdoorState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementTrapdoors[name]
	if !ok {
		return 0, false
	}
	half, facing := 0, 0
	open, powered, wet := false, false, false
	for key, value := range props {
		switch key {
		case "half":
			switch value {
			case "bottom":
				half = 0
			case "top":
				half = 1
			default:
				return 0, false
			}
		case "facing":
			var ok bool
			facing, ok = horizontalFacingIndex(value)
			if !ok {
				return 0, false
			}
		case "open":
			var ok bool
			open, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		case "powered":
			var ok bool
			powered, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		case "waterlogged":
			var ok bool
			wet, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	switch {
	case !open && !powered:
		// table is already PlacementTrapdoors[name]
	case open && !powered:
		table = PlacementTrapdoorsOpen[name]
	case open && powered:
		table = PlacementTrapdoorsPowered[name]
	default:
		table = PlacementTrapdoorsClosedPowered[name]
	}
	state := table[half][facing]
	if wet {
		return WaterloggedState(state, true)
	}
	return state, true
}

// FenceGateState 按 in_wall/facing/open/powered 查找栅栏门状态。
func FenceGateState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementFenceGates[name]
	if !ok {
		return 0, false
	}
	inWall, facing := 0, 0
	open, powered := false, false
	for key, value := range props {
		switch key {
		case "in_wall":
			parsed, ok := boolProperty(value)
			if !ok {
				return 0, false
			}
			if parsed {
				inWall = 1
			}
		case "facing":
			var ok bool
			facing, ok = horizontalFacingIndex(value)
			if !ok {
				return 0, false
			}
		case "open":
			var ok bool
			open, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		case "powered":
			var ok bool
			powered, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	switch {
	case !open && !powered:
		// table is already PlacementFenceGates[name]
	case open && !powered:
		table = PlacementFenceGatesOpen[name]
	case open && powered:
		table = PlacementFenceGatesPowered[name]
	default:
		table = PlacementFenceGatesClosedPowered[name]
	}
	return table[inWall][facing], true
}

// IsLadderName 报告方块名是否为梯子。
func IsLadderName(name string) bool {
	_, ok := PlacementLadders[name]
	return ok
}

// IsSignName 报告方块名是否为立式/墙式告示牌（含悬挂告示牌）。
func IsSignName(name string) bool {
	if _, ok := PlacementStandingSigns[name]; ok {
		return true
	}
	_, ok := PlacementWallSigns[name]
	return ok
}

// LadderState 按 facing/waterlogged 查找梯子状态。
func LadderState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementLadders[name]
	if !ok {
		return 0, false
	}
	facing := 0
	wet := false
	for key, value := range props {
		switch key {
		case "facing":
			var ok bool
			facing, ok = horizontalFacingIndex(value)
			if !ok {
				return 0, false
			}
		case "waterlogged":
			var ok bool
			wet, ok = boolProperty(value)
			if !ok {
				return 0, false
			}
		default:
			return 0, false
		}
	}
	state := table[facing]
	if wet {
		return WaterloggedState(state, true)
	}
	return state, true
}

func parseRotation16(value string) (int, bool) {
	if len(value) == 1 && value[0] >= '0' && value[0] <= '9' {
		return int(value[0] - '0'), true
	}
	if len(value) == 2 && value[0] == '1' && value[1] >= '0' && value[1] <= '5' {
		return 10 + int(value[1]-'0'), true
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 || parsed > 15 {
		return 0, false
	}
	return parsed, true
}

// SignState 按 rotation/facing/waterlogged 查找告示牌状态。立式牌用
// rotation（0–15），墙式牌用 facing；两者都支持 waterlogged。
func SignState(name string, props map[string]string) (uint16, bool) {
	if table, ok := PlacementStandingSigns[name]; ok {
		rotation := 0
		wet := false
		for key, value := range props {
			switch key {
			case "rotation":
				parsed, ok := parseRotation16(value)
				if !ok {
					return 0, false
				}
				rotation = parsed
			case "waterlogged":
				var ok bool
				wet, ok = boolProperty(value)
				if !ok {
					return 0, false
				}
			default:
				return 0, false
			}
		}
		state := table[rotation]
		if wet {
			return WaterloggedState(state, true)
		}
		return state, true
	}
	if table, ok := PlacementWallSigns[name]; ok {
		facing := 0
		wet := false
		for key, value := range props {
			switch key {
			case "facing":
				var ok bool
				facing, ok = horizontalFacingIndex(value)
				if !ok {
					return 0, false
				}
			case "waterlogged":
				var ok bool
				wet, ok = boolProperty(value)
				if !ok {
					return 0, false
				}
			default:
				return 0, false
			}
		}
		state := table[facing]
		if wet {
			return WaterloggedState(state, true)
		}
		return state, true
	}
	return 0, false
}

// IsFenceName 报告方块名是否为栅栏（不含栅栏门）。
func IsFenceName(name string) bool {
	_, ok := PlacementFences[name]
	return ok
}

// IsPaneName 报告方块名是否为玻璃板/铁栏杆。
func IsPaneName(name string) bool {
	_, ok := PlacementPanes[name]
	return ok
}

func connectionMask(props map[string]string) (mask int, wet bool, ok bool) {
	for key, value := range props {
		switch key {
		case "north", "east", "south", "west":
			parsed, valid := boolProperty(value)
			if !valid {
				return 0, false, false
			}
			if parsed {
				switch key {
				case "north":
					mask |= 1
				case "east":
					mask |= 2
				case "south":
					mask |= 4
				case "west":
					mask |= 8
				}
			}
		case "waterlogged":
			parsed, valid := boolProperty(value)
			if !valid {
				return 0, false, false
			}
			wet = parsed
		default:
			return 0, false, false
		}
	}
	return mask, wet, true
}

// FenceState 按四向连接/waterlogged 查找栅栏状态。
func FenceState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementFences[name]
	if !ok {
		return 0, false
	}
	mask, wet, ok := connectionMask(props)
	if !ok {
		return 0, false
	}
	state := table[mask]
	if wet {
		return WaterloggedState(state, true)
	}
	return state, true
}

// PaneState 按四向连接/waterlogged 查找玻璃板/铁栏杆状态。
func PaneState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementPanes[name]
	if !ok {
		return 0, false
	}
	mask, wet, ok := connectionMask(props)
	if !ok {
		return 0, false
	}
	state := table[mask]
	if wet {
		return WaterloggedState(state, true)
	}
	return state, true
}

// IsWallName 报告方块名是否为墙。
func IsWallName(name string) bool {
	_, ok := PlacementWalls[name]
	return ok
}

// WallState 按 up/north/east/south/west/waterlogged 查找墙状态。
// 缺省值为 up=true、四向 none、waterlogged=false。
func WallState(name string, props map[string]string) (uint16, bool) {
	table, ok := PlacementWalls[name]
	if !ok {
		return 0, false
	}
	up := 1
	sides := [4]int{}
	wet := false
	for key, value := range props {
		switch key {
		case "up":
			parsed, valid := boolProperty(value)
			if !valid {
				return 0, false
			}
			if parsed {
				up = 1
			} else {
				up = 0
			}
		case "north", "east", "south", "west":
			side := -1
			switch value {
			case "none":
				side = 0
			case "low":
				side = 1
			case "tall":
				side = 2
			}
			if side < 0 {
				return 0, false
			}
			switch key {
			case "north":
				sides[0] = side
			case "east":
				sides[1] = side
			case "south":
				sides[2] = side
			case "west":
				sides[3] = side
			}
		case "waterlogged":
			parsed, valid := boolProperty(value)
			if !valid {
				return 0, false
			}
			wet = parsed
		default:
			return 0, false
		}
	}
	mask := ((sides[0]*3+sides[1])*3+sides[2])*3 + sides[3]
	state := table[up*81+mask]
	if wet {
		return WaterloggedState(state, true)
	}
	return state, true
}
