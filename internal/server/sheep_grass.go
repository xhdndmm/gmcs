//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/world"

// pendingSheepGrass 是羊吃草后待把草方块改成泥土并广播的位置。
type pendingSheepGrass struct {
	dim     world.Dimension
	x, y, z int
}
