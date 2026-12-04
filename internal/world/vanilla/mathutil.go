//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "math"

// absInt 返回整数绝对值。世界生成中的包围盒/树冠半径计算共用此实现，
// 避免各 feature 文件重复定义。
func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

// floorDouble 等价 Mth.floor(double)。
func floorDouble(value float64) int {
	return int(math.Floor(value))
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
