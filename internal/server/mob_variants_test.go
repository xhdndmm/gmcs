//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "testing"

// TestHuskDoesNotBurnInDaylight 验证尸壳不会在白天阳光中着火。
func TestHuskDoesNotBurnInDaylight(t *testing.T) {
	if burnsInDaylight(mobHusk) {
		t.Fatal("husk must not burn in daylight")
	}
}
