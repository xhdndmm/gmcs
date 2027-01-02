//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "math"

func abs(value int) int {
	if value == math.MinInt {
		return math.MaxInt
	}
	if value < 0 {
		return -value
	}
	return value
}
