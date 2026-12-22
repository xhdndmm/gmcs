//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/world"
)

// TestSpawnDragonFireball 验证龙火球投射物的类型、爆炸标记、火焰、
// 不掉落以及射手实体 ID。
func TestSpawnDragonFireball(t *testing.T) {
	instance := &Server{
		arrowsEnabled:        true,
		dragonFireballTypeID: 77,
		arrows:               make(map[int32]*arrowEntity),
	}
	arrow := instance.spawnDragonFireball(9, 0, 70, 0, 10, 70, 0)
	if arrow == nil {
		t.Fatal("龙火球没有生成")
	}
	if arrow.TypeID != 77 || arrow.Dim != world.DimensionEnd {
		t.Fatalf("龙火球 type/dim = %d/%d", arrow.TypeID, arrow.Dim)
	}
	if arrow.Explode || !arrow.DragonFireball || !arrow.Flame || !arrow.NoDrop {
		t.Fatalf("龙火球标记 = explode:%v dragon:%v flame:%v noDrop:%v, want false/true/true/true",
			arrow.Explode, arrow.DragonFireball, arrow.Flame, arrow.NoDrop)
	}
	if arrow.ShooterMobID != 9 {
		t.Fatalf("龙火球射手 = %d, want 9", arrow.ShooterMobID)
	}
	if arrow.VelX <= 0 {
		t.Fatalf("龙火球速度方向 = %+v", arrow)
	}
}
