//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/world"

// pendingTurtleScute 是小海龟成年后待生成的鳞甲掉落位置。
type pendingTurtleScute struct {
	dim     world.Dimension
	x, y, z float64
}
