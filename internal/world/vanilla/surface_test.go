package vanilla

import "testing"

// TestVerticalAnchorBelowTopUsesDimensionHeight 验证 below_top 锚点使用当前
// 维度高度，而不是硬编码主世界的 384；下界 height=128 时必须解析到 123。
func TestVerticalAnchorBelowTopUsesDimensionHeight(t *testing.T) {
	five := 5
	anchor := verticalAnchor{belowTop: &five}
	if got := anchor.resolveY(0, 128); got != 123 {
		t.Fatalf("nether below_top(5) = %d, want 123", got)
	}
	if got := anchor.resolveY(-64, 384); got != 315 {
		t.Fatalf("overworld below_top(5) = %d, want 315", got)
	}
}
