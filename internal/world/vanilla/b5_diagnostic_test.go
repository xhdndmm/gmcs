//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"math"
	"testing"
)

func TestB5Trace(t *testing.T) {
	router := mustRouter(t, 4321)
	for _, p := range [][3]int{{127, -21, 47}, {122, -21, 64}, {110, -21, 67}, {44, -27, 107}} {
		x, y, z := p[0], p[1], p[2]
		sampler := router.NewChunkSampler(x>>4, z>>4)
		a := sampler.Aquifer()
		kind, solid := sampler.Substance(x, y, z)
		t.Logf("%v density=%.17g kind=%d solid=%t schedule=%t", p, sampler.Density(x, y, z), kind, solid, a.ShouldScheduleFluidUpdate())
		distances := [4]int{math.MaxInt32, math.MaxInt32, math.MaxInt32, math.MaxInt32}
		indices := [4]int{}
		for dx := 0; dx <= 1; dx++ {
			for dy := -1; dy <= 1; dy++ {
				for dz := 0; dz <= 1; dz++ {
					index := a.grid.index(blockToAquiferGridXZ(x-5)+dx, blockToAquiferGridY(y+1)+dy, blockToAquiferGridXZ(z-5)+dz)
					loc := a.locations[index]
					px, py, pz := aquiferBlockPosX(loc), aquiferBlockPosY(loc), aquiferBlockPosZ(loc)
					distance := (px-x)*(px-x) + (py-y)*(py-y) + (pz-z)*(pz-z)
					for i := range distances {
						if distance <= distances[i] {
							copy(distances[i+1:], distances[i:3])
							copy(indices[i+1:], indices[i:3])
							distances[i], indices[i] = distance, index
							break
						}
					}
				}
			}
		}
		for i, index := range indices {
			loc := a.locations[index]
			px, py, pz := aquiferBlockPosX(loc), aquiferBlockPosY(loc), aquiferBlockPosZ(loc)
			t.Logf("nearest %d (%d,%d,%d) distance=%d status=%+v floodedness=%.17g spread=%.17g", i, px, py, pz, distances[i], a.statusAt(index), a.evaluator.Evaluate(a.floodedness, Context{X: px, Y: py, Z: pz}), a.evaluator.Evaluate(a.spread, Context{X: floorDiv(px, 16), Y: floorDiv(py, 40), Z: floorDiv(pz, 16)}))
		}
	}
}
