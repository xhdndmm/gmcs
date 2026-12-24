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

func TestFindPath3DTerrainCostDetour(t *testing.T) {
	grid := func(x, y, z int) bool {
		return y == 64 && x >= 0 && x <= 8 && z >= 0 && z <= 2
	}
	cost := &Path3DCost{Terrain: func(x, y, z int) float64 {
		if x == 4 && y == 64 && z == 1 {
			return 10
		}
		return 0
	}}
	from := PathNode{X: 0, Y: 64, Z: 1}
	goal := PathNode{X: 8, Y: 64, Z: 1}
	limits := DefaultPath3DLimits()
	path := FindPath3DWithCosts(grid, cost, from, goal, limits)
	if len(path) == 0 {
		t.Fatal("costed path missing")
	}
	for _, node := range path {
		if node.X == 4 && node.Y == 64 && node.Z == 1 {
			t.Fatalf("path crossed expensive terrain: %v", path)
		}
	}
	if last := path[len(path)-1]; path3DChebyshev(last, goal) > 1 {
		t.Fatalf("costed path ended at %v, want near %v", last, goal)
	}
}

func TestFindPath3DOpenableCostDetourAndCorridor(t *testing.T) {
	openable := func(x, y, z int) bool { return x == 4 && y == 64 && z == 1 }
	cost := &Path3DCost{Openable: openable, OpenableCost: 6}
	from := PathNode{X: 0, Y: 64, Z: 1}
	goal := PathNode{X: 8, Y: 64, Z: 1}
	limits := DefaultPath3DLimits()
	grid := func(x, y, z int) bool {
		return y == 64 && x >= 0 && x <= 8 && z >= 0 && z <= 2
	}
	path := FindPath3DWithCosts(grid, cost, from, goal, limits)
	if len(path) == 0 {
		t.Fatal("openable detour path missing")
	}
	for _, node := range path {
		if openable(node.X, node.Y, node.Z) {
			t.Fatalf("high openable cost should detour: %v", path)
		}
	}
	corridor := func(x, y, z int) bool { return y == 64 && x >= 0 && x <= 8 && z == 0 }
	path = FindPath3DWithCosts(corridor, cost, PathNode{X: 0, Y: 64, Z: 0}, PathNode{X: 8, Y: 64, Z: 0}, limits)
	if len(path) == 0 {
		t.Fatal("corridor with only openable route must still pass")
	}
	through := false
	for _, node := range path {
		if node.X == 4 && node.Y == 64 && node.Z == 0 {
			through = true
		}
	}
	if !through {
		t.Fatalf("corridor path did not use openable column: %v", path)
	}
}

func TestFindPath3DCostNilEquivalent(t *testing.T) {
	grid := func(x, y, z int) bool {
		return y == 64 && x >= 0 && x <= 8 && z >= 0 && z <= 2
	}
	from := PathNode{X: 0, Y: 64, Z: 1}
	goal := PathNode{X: 8, Y: 64, Z: 1}
	limits := DefaultPath3DLimits()
	base := FindPath3D(grid, from, goal, limits)
	got := FindPath3DWithCosts(grid, nil, from, goal, limits)
	if len(base) != len(got) {
		t.Fatalf("nil cost path length = %d, want %d", len(got), len(base))
	}
	for i := range base {
		if base[i] != got[i] {
			t.Fatalf("nil cost path differs at %d: %v vs %v", i, got, base)
		}
	}
}

func BenchmarkFindPath3DFlat(b *testing.B) {
	grid := func(x, y, z int) bool {
		return y == 64 && x >= 0 && x <= 32 && z >= 0 && z <= 32
	}
	limits := DefaultPath3DLimits()
	limits.MaxNodes = 4096
	limits.MaxRange = 64
	from := PathNode{X: 0, Y: 64, Z: 0}
	goal := PathNode{X: 16, Y: 64, Z: 16}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if path := FindPath3D(grid, from, goal, limits); len(path) == 0 {
			b.Fatal("no path")
		}
	}
}

func BenchmarkFindPath3DFlatWithCosts(b *testing.B) {
	grid := func(x, y, z int) bool {
		return y == 64 && x >= 0 && x <= 32 && z >= 0 && z <= 32
	}
	cost := &Path3DCost{
		Terrain: func(x, y, z int) float64 {
			if x == 8 && z == 8 {
				return 12
			}
			return 0
		},
		Openable: func(x, y, z int) bool {
			return x == 12 && z == 12
		},
		OpenableCost: 4,
	}
	limits := DefaultPath3DLimits()
	limits.MaxNodes = 4096
	limits.MaxRange = 64
	from := PathNode{X: 0, Y: 64, Z: 0}
	goal := PathNode{X: 16, Y: 64, Z: 16}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		if path := FindPath3DWithCosts(grid, cost, from, goal, limits); len(path) == 0 {
			b.Fatal("no path")
		}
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
