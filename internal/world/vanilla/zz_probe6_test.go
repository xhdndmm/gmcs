package vanilla

import (
	"fmt"
	"testing"
)

func TestProbeOtherDims(t *testing.T) {
	data, _ := Load()
	for _, setting := range []string{"minecraft:nether", "minecraft:end"} {
		router, err := NewRouter(data, setting, 4321)
		if err != nil {
			t.Fatal(err)
		}
		biomes, _ := router.Biomes()
		runtime, _ := loadStructureRuntime()
		fmt.Printf("\n######## %s minY=%d height=%d\n", setting, router.setting.MinY, router.setting.Height)
		for setIndex, set := range runtime.sets {
			if set.Spacing <= 0 {
				continue
			}
			shown := 0
			for cx := -3; cx <= 3 && shown < 2; cx++ {
				for cz := -3; cz <= 3 && shown < 2; cz++ {
					ox, oz := randomSpreadOrigin(4321, set, cx, cz)
					start := runtime.cachedStart(4321, setIndex, ox, oz, biomes, router)
					if start == nil {
						continue
					}
					shown++
					minY, maxY := 1<<30, -1<<30
					for _, p := range start.pieces {
						if p.origin[1] < minY {
							minY = p.origin[1]
						}
						if p.origin[1]+p.size[1]-1 > maxY {
							maxY = p.origin[1] + p.size[1] - 1
						}
					}
					fmt.Printf("  set=%s struct=%s origin=(%d,%d) pieces=%d y=[%d,%d]\n", set.Name, start.pieces[0].name, ox, oz, len(start.pieces), minY, maxY)
				}
			}
		}
	}
}
