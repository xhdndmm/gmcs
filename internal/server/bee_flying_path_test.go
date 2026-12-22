//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// TestBeeFlyingPathAvoidsWall 验证蜜蜂/鹦鹉等中立飞行生物改用三维空气
// A* 后不会直线穿过实心墙；遇到墙应绕行或越过并到达目标附近。
func TestBeeFlyingPathAvoidsWall(t *testing.T) {
	instance, _, _ := newExecuteTestServer(t)
	w := instance.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	// 在 x=4 处建一堵 5 宽 × 5 高石墙（z=1..5, y=65..69），蜜蜂在墙西侧。
	for z := 1; z <= 5; z++ {
		for y := 65; y <= 69; y++ {
			if !w.SetBlock(4, y, z, world.StoneBlock) {
				t.Fatalf("SetBlock wall (%d,%d,%d) failed", 4, y, z)
			}
		}
	}
	m := &mob{Kind: mobBee, Dim: world.DimensionOverworld, X: 1.5, Y: 66, Z: 3.5}
	targetX, targetY, targetZ := 8.5, 66.0, 3.5
	reached := false
	for i := 0; i < 300; i++ {
		instance.moveFlyingMobTowardWorld(w, m, targetX, targetY, targetZ, 0.25)
		bx, by, bz := int(m.X), int(m.Y), int(m.Z)
		if bx == 4 && bz >= 1 && bz <= 5 && by >= 65 && by <= 69 {
			t.Fatalf("蜜蜂进入墙内位置 (%v,%v,%v)", m.X, m.Y, m.Z)
		}
		if m.X > 7.0 {
			reached = true
			break
		}
	}
	if !reached {
		t.Fatalf("蜜蜂未绕过墙到达目标附近: 位置=(%v,%v,%v) step=%d path3D=%v", m.X, m.Y, m.Z, m.PathStep, m.Path3D)
	}
}
