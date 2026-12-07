//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"testing"
)

// TestCarveEllipsoidAllowsDistantTunnelCenter 回归 carveEllipsoid 的裁剪逻辑：
// 长隧道的当前段中心可能已经在区块外十几格，但只要椭球仍与区块相交就必须
// 参与雕刻。此前用“中心到区块中心距离 > 16 + 2*半径”整体剔除，导致大量
// 来自相邻源区块的隧道被错误跳过。
func TestCarveEllipsoidAllowsDistantTunnelCenter(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 1)
	if err != nil {
		t.Fatal(err)
	}
	chunk := NewGeneratedChunk(0, 0, router.setting.MinY, router.setting.Height)
	chunk.SetBlock(0, 10, 0, SurfaceBlock{Name: "minecraft:stone"})
	sampler := router.NewChunkSampler(0, 0)
	context := &carvingContext{
		router:  router,
		chunk:   chunk,
		aquifer: sampler.Aquifer(),
		mask:    make([]bool, len(chunk.blocks)),
		water:   SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}},
	}
	definition := router.carvers["minecraft:cave"]
	// 中心在区块外，但半径覆盖 (0,10,0)；旧实现会在距离检查处直接返回。
	context.carveEllipsoid(-20, 10, 0, 25, 25, 25, definition, false, func(float64, float64, float64, int) bool { return false })
	if !context.mask[chunk.index(0, 10, 0)] {
		t.Fatal("椭球与区块相交但目标位置未被标记为已雕刻")
	}
}

func TestCaveFloorSkipDirection(t *testing.T) {
	// CaveWorldCarver.shouldSkip：地板以下（ny <= floor）跳过，地板以上
	// 且仍在椭球内的位置保留。方向写反会生成“只挖上半/下半”的洞穴。
	if !caveShouldSkip(0, -0.8, 0, -0.5) {
		t.Fatal("地板以下的坐标应跳过")
	}
	if caveShouldSkip(0, 0.2, 0, -0.5) {
		t.Fatal("地板以上且椭球内的坐标不应跳过")
	}
	if !caveShouldSkip(1.1, 0.2, 0, -0.5) {
		t.Fatal("椭球外的坐标应跳过")
	}
}

func TestCarverRadiusAngleFloat32(t *testing.T) {
	// 原版先用 float32 乘 PI/step，再除 length；不能用 double 乘 PI。
	if got, want := carverRadiusAngle(1, 2), float32(math.Pi)*1/2; got != want {
		t.Fatalf("carverRadiusAngle(1,2)=%v, want %v", got, want)
	}
	if got, want := carverRadiusAngle(3, 3), float32(math.Pi); got != want {
		t.Fatalf("carverRadiusAngle(3,3)=%v, want %v", got, want)
	}
}

type fakeCaveBranchRandom struct {
	sequence []float32
	lngs     []int64
	order    string
}

func (f *fakeCaveBranchRandom) nextFloat() float32 {
	f.order += "F"
	value := f.sequence[0]
	f.sequence = f.sequence[1:]
	return value
}
func (f *fakeCaveBranchRandom) nextLong() int64 {
	f.order += "L"
	value := f.lngs[0]
	f.lngs = f.lngs[1:]
	return value
}

func TestCaveBranchParamsOrderAndThickness(t *testing.T) {
	fake := &fakeCaveBranchRandom{
		sequence: []float32{0, 1},
		lngs:     []int64{101, 202},
	}
	seedA, thicknessA, seedB, thicknessB := caveBranchParams(fake)
	if fake.order != "LFLF" {
		t.Fatalf("分支随机顺序 = %s，期望 LFLF", fake.order)
	}
	if seedA != 101 || seedB != 202 {
		t.Fatalf("分支种子 = %d/%d，期望 101/202", seedA, seedB)
	}
	if thicknessA != 0.5 || thicknessB != 1.0 {
		t.Fatalf("分支厚度 = %v/%v，期望 0.5/1.0", thicknessA, thicknessB)
	}
}
