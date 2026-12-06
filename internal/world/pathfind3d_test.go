//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func TestFindPath3DVertical(t *testing.T) {
	grid := func(x, y, z int) bool { return true }
	limits := DefaultPath3DLimits()
	path := FindPath3D(grid, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 0, Y: 70, Z: 0}, limits)
	if len(path) == 0 {
		t.Fatal("expected vertical path")
	}
	if last := path[len(path)-1]; path3DChebyshev(last, PathNode{X: 0, Y: 70, Z: 0}) > 1 {
		t.Fatalf("path ended at %v, want near (0,70,0)", last)
	}
}

func TestFindPath3DAroundWall(t *testing.T) {
	// x=2 处 y=64..66 是墙；只能从上方/下方绕行。
	grid := func(x, y, z int) bool {
		return !(x == 2 && y >= 64 && y <= 66 && z == 0)
	}
	limits := DefaultPath3DLimits()
	path := FindPath3D(grid, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 4, Y: 64, Z: 0}, limits)
	if len(path) == 0 {
		t.Fatal("expected path around wall")
	}
	if last := path[len(path)-1]; last.X != 3 && last.X != 4 {
		t.Fatalf("path did not reach wall: %v", path)
	}
}

func TestFindPath3DDisabledVertical(t *testing.T) {
	grid := func(x, y, z int) bool { return true }
	limits := DefaultPath3DLimits()
	limits.AllowVertical = false
	path := FindPath3D(grid, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 0, Y: 70, Z: 0}, limits)
	if path != nil {
		t.Fatalf("vertical path should be disabled, got %v", path)
	}
}
