package server

import (
	"testing"

	"gmcs/internal/world"
)

func BenchmarkR2009BubbleColumnRangeCheck(b *testing.B) {
	r, ok := r2009BubbleColumnRange()
	if !ok {
		b.Skip("bubble_column not registered")
	}
	state := uint16(0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if state >= r.Start && state <= r.End {
			b.Fatal("unexpected match")
		}
		state = (state + 1) & 0x3ff
	}
}

func BenchmarkR2009ElytraFallFlyingStep(b *testing.B) {
	v := elytraVelocity{x: 0.4, y: -0.1, z: 0.6}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		v = clampElytraVelocity(elytraFallFlyingStep(v, 35, -12, playerGravity))
	}
	if v.x == 1e9 {
		b.Fatal("unreachable")
	}
}

func BenchmarkR2009FrostWalkerCandidateCells(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		cells := frostWalkerCandidateCells(2, 10.5, 64.0, -4.5)
		if len(cells) == 0 {
			b.Fatal("expected cells")
		}
	}
}

func BenchmarkR2009ChunkPosPool(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		ptr := r2009ChunkPosPool.Get().(*[]world.ChunkPos)
		s := (*ptr)[:0]
		s = append(s, world.ChunkPos{X: i, Z: i})
		*ptr = s[:0]
		r2009ChunkPosPool.Put(ptr)
	}
}

func BenchmarkR2009ArrowScratchPool(b *testing.B) {
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sc := r2009ArrowScratchPool.Get().(*r2009ArrowScratch)
		moves := sc.moves[:0]
		moves = append(moves, arrowMove{x: float64(i)})
		clear(moves)
		sc.moves = moves[:0]
		r2009ArrowScratchPool.Put(sc)
	}
}

func BenchmarkR2009AdvanceFrostWalkerIceEmpty(b *testing.B) {
	sess := &session{}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		sess.advanceFrostWalkerIce(nil)
	}
}

func BenchmarkR2009ForEachTrackedCandidateBuckets(b *testing.B) {
	tracked := make([]trackedPlayer, 32)
	buckets := make(map[uint64][]int, 32)
	for i := range tracked {
		x := float64(i * 32)
		z := float64(i * 16)
		tracked[i] = trackedPlayer{
			dim: world.DimensionOverworld,
			x:   x,
			z:   z,
			tr:  &sessionTracker{ids: newTrackedIDSet()},
		}
		key := trackBucketKey(world.DimensionOverworld, int(x)>>6, int(z)>>6)
		buckets[key] = append(buckets[key], i)
	}
	hits := 0
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		forEachTrackedCandidate(tracked, buckets, world.DimensionOverworld, 128, 64, func(tp *trackedPlayer) {
			if tp != nil {
				hits++
			}
		})
	}
	if hits == 0 {
		b.Fatal("expected hits")
	}
}
