//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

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
	name, ok := BlockNameByState(state)
	if !ok {
		return 0, false
	}
	if table, ok := PlacementStairsShape[name]; ok {
		for h := 0; h < 2; h++ {
			for f := 0; f < 4; f++ {
				for s := 0; s < 5; s++ {
					if table[h][f][s] == state {
						return PlacementStairsShapeWaterlogged[name][h][f][s], true
					}
				}
			}
		}
		return 0, false
	}
	if table, ok := PlacementSlabs[name]; ok {
		for typ := 0; typ < 3; typ++ {
			if table[typ] == state {
				return PlacementSlabsWaterlogged[name][typ], true
			}
		}
	}
	return 0, false
}
