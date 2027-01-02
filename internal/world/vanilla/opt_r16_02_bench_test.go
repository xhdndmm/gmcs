package vanilla

import (
	"testing"
)

func r1602LoadOverworldRouter(b *testing.B) *Router {
	b.Helper()
	data, err := Load()
	if err != nil {
		b.Fatalf("Load() failed: %v", err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 12345)
	if err != nil {
		b.Fatalf("NewRouter() failed: %v", err)
	}
	return router
}

func BenchmarkR1602DensityEvaluate(b *testing.B) {
	router := r1602LoadOverworldRouter(b)
	eval := router.Evaluator()
	finalNode := router.nodes["final_density"]
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := i & 15
		y := ((i >> 4) & 31) * 4
		z := (i >> 9) & 15
		sum += eval.Evaluate(finalNode, Context{X: x, Y: y, Z: z})
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602ChunkSamplerDensity(b *testing.B) {
	router := r1602LoadOverworldRouter(b)
	sampler := router.NewChunkSampler(0, 0)
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := i & 15
		y := -64 + ((i >> 4) & 255)
		z := (i >> 12) & 15
		sum += sampler.Density(x, y, z)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602ChunkSamplerBuildGrid(b *testing.B) {
	router := r1602LoadOverworldRouter(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s := router.NewChunkSampler(i&7, (i>>3)&7)
		if s.InterpolatedNodes() < 0 {
			b.Fatal("unreachable")
		}
	}
}

func BenchmarkR1602ImprovedNoise(b *testing.B) {
	rng := NewXoroshiro(42)
	noise := NewImprovedNoise(rng)
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255)*0.125 + 1.5
		y := float64((i>>4)&63)*0.25 + 0.3
		z := float64((i>>8)&255)*0.125 - 2.7
		sum += noise.Noise(x, y, z)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602ImprovedNoiseSmeared(b *testing.B) {
	rng := NewXoroshiro(42)
	noise := NewImprovedNoise(rng)
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255)*0.125 + 1.5
		y := float64((i>>4)&63)*0.25 + 0.3
		z := float64((i>>8)&255)*0.125 - 2.7
		sum += noise.NoiseSmeared(x, y, z, 0.0625, 0.5)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602NormalNoiseValue(b *testing.B) {
	rng := NewXoroshiro(11111)
	nn := NewNormalNoiseLegacy(rng, -7, []float64{1, 1, 2, 2, 2, 1, 1, 1, 1})
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		x := float64(i&255) + 0.5
		y := float64((i>>4)&63) + 0.25
		z := float64((i>>8)&255) - 0.5
		sum += nn.Value(x, y, z)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602SampleAndLerpBlendXYZ(b *testing.B) {
	rng := NewXoroshiro(42)
	noise := NewImprovedNoise(rng)
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		d := float64(i&15) * 0.0625
		e := float64((i>>4)&15) * 0.0625
		f := float64((i>>8)&15) * 0.0625
		sum += noise.sampleAndLerp(i, i>>2, i>>4, d, e, f, blendXYZ)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602RouterFinalDensity(b *testing.B) {
	router := r1602LoadOverworldRouter(b)
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum += router.FinalDensity(Context{X: i & 15, Y: 64 + (i & 31), Z: (i >> 4) & 15})
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602XoroshiroNextLong(b *testing.B) {
	rng := NewXoroshiro(999)
	var sum int64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum ^= rng.NextLong()
	}
	if sum == 12345678901234567 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602XoroshiroNextInt(b *testing.B) {
	rng := NewXoroshiro(999)
	var sum int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum += rng.NextInt(256 - (i & 127))
	}
	if sum == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602LegacyRandomNextIntBounded(b *testing.B) {
	rng := newLegacyRandom(999)
	var sum int
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum += rng.nextIntBounded(256 - (i & 127))
	}
	if sum == -1 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602DenseGridSample(b *testing.B) {
	router := r1602LoadOverworldRouter(b)
	sampler := router.NewChunkSampler(0, 0)
	grid := sampler.densityGrid
	if grid == nil {
		b.Skip("no densityGrid")
	}
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v, _ := grid.sample(Context{
			X: i & 15,
			Y: grid.originY + ((i >> 4) & 255),
			Z: (i >> 12) & 15,
		})
		sum += v
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR1602PositionalAtDouble(b *testing.B) {
	rng := NewXoroshiro(777)
	factory := rng.ForkPositional()
	var sum float64
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sum += factory.AtDouble(i&255, (i>>4)&63, (i>>8)&255)
	}
	if sum == 1e300 {
		b.Fatal("unreachable")
	}
}
