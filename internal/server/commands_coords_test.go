//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
)

func TestParseCommandPositionRelativeAndLocal(t *testing.T) {
	player := newTestSession([16]byte{1}, false)
	player.setPlayerPosition(10.25, 64, -3.5, 0, 0)

	x, y, z, err := parseCommandPosition(player, "~1", "~", "~-2")
	if err != nil {
		t.Fatal(err)
	}
	if x != 11.25 || y != 64 || z != -5.5 {
		t.Fatalf("relative = (%v,%v,%v)", x, y, z)
	}

	// yaw=0 面向南（+Z），^ ^ ^1 应前进一格。
	x, y, z, err = parseCommandPosition(player, "^", "^", "^1")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(x-10.25) > 1e-9 || math.Abs(y-64) > 1e-9 || math.Abs(z-(-2.5)) > 1e-9 {
		t.Fatalf("local forward = (%v,%v,%v)", x, y, z)
	}

	// 向上看时 ^ ^ ^1 的 y 分量应为 +1。
	player.setPlayerPosition(10.25, 64, -3.5, 0, -90)
	_, y, _, err = parseCommandPosition(player, "^", "^", "^1")
	if err != nil {
		t.Fatal(err)
	}
	if math.Abs(y-65) > 1e-9 {
		t.Fatalf("local up y = %v, want 65", y)
	}
}

func TestCommandBlockPositionFloorsLocalCoordinates(t *testing.T) {
	player := newTestSession([16]byte{1}, false)
	player.setPlayerPosition(1.2, 64.7, 2.8, 0, 0)
	x, y, z, err := commandBlockPosition(player, "^", "~", "~")
	if err != nil {
		t.Fatal(err)
	}
	if x != 1 || y != 64 || z != 2 {
		t.Fatalf("block position = (%d,%d,%d)", x, y, z)
	}
}
