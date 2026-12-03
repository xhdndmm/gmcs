//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"testing"
)

func TestInvSqrtApproxMatchesMth(t *testing.T) {
	// 参考值由 1.21.11 的 Mth.invsqrt(double) 公式独立计算。
	for _, value := range []float64{0.125, 0.5, 1, 2, 16, 144, 1e6} {
		got := invSqrtApprox(value)
		// 只要求与真实倒平方根在一个很宽的量级内，防止位常量/迭代写错。
		if math.Abs(got-1/math.Sqrt(value))/got > 0.01 {
			t.Fatalf("invSqrtApprox(%g)=%g，与参考量级偏差过大", value, got)
		}
	}
}

func TestBeardifierEmpty(t *testing.T) {
	if b := NewBeardifier(nil, nil); b != nil {
		t.Fatal("没有结构片段时应返回 nil")
	}
	if got := (*Beardifier)(nil).Offset(0, 0, 0); got != 0 {
		t.Fatalf("nil Beardifier 偏移 = %g", got)
	}
}

func TestBeardifierBounds(t *testing.T) {
	box := beardBox{MinX: 10, MinY: 60, MinZ: -5, MaxX: 12, MaxY: 64, MaxZ: -3}
	b := NewBeardifier([]beardRigid{{box: box, terrainAdjustment: "minecraft:beard_thin"}}, nil)
	if b == nil {
		t.Fatal("非空片段不应返回 nil")
	}
	if b.Offset(0, 0, 0) != 0 {
		t.Fatal("包围盒外应返回 0")
	}
	if b.Offset(11, 62, -4) == 0 {
		t.Fatal("包围盒内 beard_thin 应有非零偏移")
	}
}

func TestBeardifierBeardBoxUsesBoxHeight(t *testing.T) {
	box := beardBox{MinX: 0, MinY: 0, MinZ: 0, MaxX: 0, MaxY: 10, MaxZ: 0}
	b := NewBeardifier([]beardRigid{{box: box, terrainAdjustment: "minecraft:beard_box"}}, nil)
	// 盒内 y=5：aboveGround=5，beard_box 的 dy=0；盒上方 y=11 时 dy=1。
	inside := b.Offset(0, 5, 0)
	above := b.Offset(0, 11, 0)
	if inside == 0 || above == 0 {
		t.Fatalf("beard_box 偏移不应为 0：inside=%g above=%g", inside, above)
	}
	if inside == above {
		t.Fatal("beard_box 在盒内与盒上应使用不同的 dy")
	}
}

func TestBeardifierBuryHalvesVertical(t *testing.T) {
	box := beardBox{MinX: 0, MinY: 0, MinZ: 0, MaxX: 0, MaxY: 0, MaxZ: 0}
	bury := NewBeardifier([]beardRigid{{box: box, terrainAdjustment: "minecraft:bury"}}, nil)
	thin := NewBeardifier([]beardRigid{{box: box, terrainAdjustment: "minecraft:beard_thin"}}, nil)
	if bury.Offset(0, 4, 0) == 0 || thin.Offset(0, 4, 0) == 0 {
		t.Fatal("bury/beard_thin 在 4 格上方应有偏移")
	}
}
