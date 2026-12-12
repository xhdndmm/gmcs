package vanilla

import (
	"fmt"
	"testing"
)

func TestProbeEndCityClip(t *testing.T) {
	data, _ := Load()
	router, _ := NewRouter(data, "minecraft:end", 4321)
	biomes, _ := router.Biomes()
	runtime, _ := loadStructureRuntime()
	for setIndex, set := range runtime.sets {
		if set.Name != "minecraft:end_cities" {
			continue
		}
		for cx := -3; cx <= 3; cx++ {
			for cz := -3; cz <= 3; cz++ {
				ox, oz := randomSpreadOrigin(4321, set, cx, cz)
				start := runtime.cachedStart(4321, setIndex, ox, oz, biomes, router)
				if start == nil {
					continue
				}
				over := 0
				totalPieces := len(start.pieces)
				maxTop := 0
				for _, p := range start.pieces {
					top := p.origin[1] + p.size[1] - 1
					if top > maxTop {
						maxTop = top
					}
					if p.origin[1] > 127 {
						over++
					}
				}
				fmt.Printf("end_city origin=(%d,%d) pieces=%d piecesStartingAboveY127=%d maxTopY=%d (chunk height=%d)\n",
					ox, oz, totalPieces, over, maxTop, router.setting.MinY+router.setting.Height)
			}
		}
	}
}
