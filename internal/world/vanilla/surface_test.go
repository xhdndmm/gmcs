//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

// TestVerticalAnchorBelowTopUsesDimensionHeight 验证 below_top 锚点使用
// (height - 1) + minY - belowTop；下界 height=128 时必须解析到 122，
// 主世界 -64/384 解析到 314。它用于基岩顶与地表规则。
func TestVerticalAnchorBelowTopUsesDimensionHeight(t *testing.T) {
	five := 5
	anchor := verticalAnchor{belowTop: &five}
	if got := anchor.resolveY(0, 128); got != 122 {
		t.Fatalf("nether below_top(5) = %d, want 122", got)
	}
	if got := anchor.resolveY(-64, 384); got != 314 {
		t.Fatalf("overworld below_top(5) = %d, want 314", got)
	}
}
