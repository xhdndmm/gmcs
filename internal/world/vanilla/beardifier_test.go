//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"testing"
)

func TestInvSqrtApproxMatchesMth(t *testing.T) {
	// 参考值由 1.21.11 Mth.invsqrt(double) 的位常量 + 一次牛顿迭代算出，
	// 用于锁死位常量、运算顺序和 magic number。
	want := map[float64]float64{
		0.125: 2.8277186031818555,
		0.5:   1.4138593015909278,
		1:     0.9983081427118145,
		2:     0.7069296507954639,
		16:    0.2495770356779536,
		144:   0.08323819628108522,
	}
	for value, expected := range want {
		if got := invSqrtApprox(value); math.Abs(got-expected) > 1e-15 {
			t.Fatalf("invSqrtApprox(%g)=%.17g, want %.17g", value, got, expected)
		}
	}
}

func TestBeardKernelZeroOffset(t *testing.T) {
	// beardKernelOffset(0,0,0,0) = -0.5*invsqrt(0.125)/2 * exp(-0.5/16)。
	kernel := float64(float32(math.Exp(-0.25 / 16)))
	want := -0.5 * 2.8277186031818555 / 2 * kernel
	if got := beardKernelOffset(0, 0, 0, 0); math.Abs(got-want) > 1e-15 {
		t.Fatalf("beardKernelOffset(0,0,0,0)=%.17g, want %.17g", got, want)
	}
}

func TestBeardKernelUsesSquaredDistance(t *testing.T) {
	// 官方 eud.a(int,int,int,int) 使用 bgj.f(x,y,z) 的平方距离，
	// 而不是 sqrt 后距离。
	invSqrt := invSqrtApprox((64.0 + 0.25) / 2)
	kernel := float64(float32(math.Exp(-(64.0 + 0.25) / 16)))
	want := -0.5 * invSqrt / 2 * kernel
	if got := beardKernelOffset(8, 0, 0, 0); math.Abs(got-want) > 1e-6 {
		t.Fatalf("beardKernelOffset(8,0,0,0)=%.17g, want %.17g", got, want)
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

func TestBeardifierBoundsExpandsUnion(t *testing.T) {
	left := beardBox{MinX: 0, MinY: 0, MinZ: 0, MaxX: 0, MaxY: 0, MaxZ: 0}
	right := beardBox{MinX: 100, MinY: 0, MinZ: 0, MaxX: 100, MaxY: 0, MaxZ: 0}
	b := NewBeardifier([]beardRigid{
		{box: left, terrainAdjustment: "minecraft:beard_thin"},
		{box: right, terrainAdjustment: "minecraft:beard_thin"},
	}, nil)
	if b == nil {
		t.Fatal("非空片段不应返回 nil")
	}
	want := beardBox{MinX: -24, MinY: -24, MinZ: -24, MaxX: 124, MaxY: 24, MaxZ: 24}
	if b.bounds != want {
		t.Fatalf("bounds = %+v, want %+v", b.bounds, want)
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

func TestChunkSamplerBeardOffset(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	box := beardBox{MinX: 4, MinY: 50, MinZ: 4, MaxX: 8, MaxY: 70, MaxZ: 8}
	beard := NewBeardifier([]beardRigid{{box: box, terrainAdjustment: "minecraft:beard_box"}}, nil)
	if beard == nil {
		t.Fatal("Beardifier 不应为空")
	}
	sampler := router.NewChunkSampler(0, 0)
	base := sampler.Density(6, 60, 6)
	sampler.SetBeard(beard)
	got := sampler.Density(6, 60, 6)
	want := base + beard.Offset(6, 60, 6)
	if math.Abs(got-want) > 1e-12 {
		t.Fatalf("Density 未叠加 Beardifier：got=%g want=%g", got, want)
	}
	if math.Abs(got-base) < 1e-12 {
		t.Fatal("结构内部的 Beardifier 偏移不应为 0")
	}
}

// TestBeardifierGroundLevelDelta 验证结构片段的 groundLevelDelta 会参与
// beard_thin 的地面高度，而不是被固定为 0。
func TestBeardifierGroundLevelDelta(t *testing.T) {
	box := beardBox{MinX: 0, MinY: 64, MinZ: 0, MaxX: 4, MaxY: 68, MaxZ: 4}
	zero := NewBeardifier([]beardRigid{{box: box, terrainAdjustment: "minecraft:beard_thin", groundLevelDelta: 0}}, nil)
	raised := NewBeardifier([]beardRigid{{box: box, terrainAdjustment: "minecraft:beard_thin", groundLevelDelta: 4}}, nil)
	if zero == nil || raised == nil {
		t.Fatal("Beardifier should not be nil")
	}
	if got, want := raised.Offset(2, 68, 2), zero.Offset(2, 68, 2); got == want {
		t.Fatalf("groundLevelDelta did not change offset: %v vs %v", got, want)
	}
}
