//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package world

import "testing"

func BenchmarkFindPath3DOpenVolume(b *testing.B) {
	grid := func(x, y, z int) bool {
		return x >= 0 && x <= 24 && y >= 56 && y <= 80 && z >= 0 && z <= 24
	}
	limits := DefaultPath3DLimits()
	limits.MaxNodes = 2048
	limits.MaxRange = 48
	from := PathNode{X: 0, Y: 60, Z: 0}
	goal := PathNode{X: 20, Y: 72, Z: 20}
	var dst []PathNode
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		dst = FindPath3DInto(grid, from, goal, limits, dst[:0])
		if len(dst) == 0 {
			b.Fatal("no path")
		}
	}
}

func BenchmarkFindPath3DObstacleWall(b *testing.B) {
	// Solid wall at x=10 forcing vertical/horizontal detour with many 3D expansions.
	grid := func(x, y, z int) bool {
		if x < 0 || x > 24 || y < 56 || y > 76 || z < 0 || z > 24 {
			return false
		}
		if x == 10 && y >= 58 && y <= 70 && z >= 4 && z <= 20 {
			return false
		}
		return true
	}
	limits := DefaultPath3DLimits()
	limits.MaxNodes = 2048
	limits.MaxRange = 48
	from := PathNode{X: 2, Y: 64, Z: 12}
	goal := PathNode{X: 18, Y: 64, Z: 12}
	var dst []PathNode
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		dst = FindPath3DInto(grid, from, goal, limits, dst[:0])
		if len(dst) == 0 {
			b.Fatal("no path")
		}
	}
}
