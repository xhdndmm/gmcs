//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"math/rand"
	"testing"
)

func linearBiome(t *biomeTree, target *climateTarget) int {
	best := 0
	bestDistance := int64(math.MaxInt64)
	for i := range t.points {
		distance := t.points[i].distance(target)
		if distance < bestDistance || (distance == bestDistance && i < best) {
			best, bestDistance = i, distance
		}
	}
	return best
}

func BenchmarkBiomeTreeQuery(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		b.Fatal(err)
	}
	tree := newBiomeTree(router.biomes.points)
	r := rand.New(rand.NewSource(1))
	targets := make([]climateTarget, 1024)
	for i := range targets {
		for d := 0; d < 6; d++ {
			targets[i].values[d] = int64(r.Intn(20000) - 10000)
		}
	}
	b.Run("tree", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			best, dist := 0, int64(math.MaxInt64)
			tree.query(tree.root, &targets[i%len(targets)], &best, &dist)
		}
	})
	b.Run("linear", func(b *testing.B) {
		for i := 0; b.Loop(); i++ {
			linearBiome(tree, &targets[i%len(targets)])
		}
	})
}
