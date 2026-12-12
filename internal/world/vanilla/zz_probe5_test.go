package vanilla

import (
	"fmt"
	"testing"
)

func TestProbePieceDrift(t *testing.T) {
	data, _ := Load()
	router, _ := NewRouter(data, "minecraft:overworld", 4321)
	biomes, _ := router.Biomes()
	runtime, _ := loadStructureRuntime()
	for _, target := range []string{"minecraft:villages", "minecraft:pillager_outposts", "minecraft:trail_ruins", "minecraft:trial_chambers"} {
		worst := 0
		worstInfo := ""
		starts := 0
		for setIndex, set := range runtime.sets {
			if set.Name != target || set.Spacing <= 0 {
				continue
			}
			for cx := -4; cx <= 4; cx++ {
				for cz := -4; cz <= 4; cz++ {
					ox, oz := randomSpreadOrigin(4321, set, cx, cz)
					start := runtime.cachedStart(4321, setIndex, ox, oz, biomes, router)
					if start == nil {
						continue
					}
					starts++
					startY := start.pieces[0].origin[1]
					for _, p := range start.pieces {
						cx16, cz16 := p.origin[0]+p.size[0]/2, p.origin[2]+p.size[2]/2
						surf := runtime.worldgenSurfaceHeight(router, cx16, cz16)
						d := p.origin[1] - surf
						if d < 0 {
							d = -d
						}
						if d > worst {
							worst = d
							worstInfo = fmt.Sprintf("piece=%s origin=%v size=%v surf=%d delta=%d (startY=%d, start=(%d,%d))",
								p.templateName, p.origin, p.size, surf, p.origin[1]-surf, startY, ox, oz)
						}
					}
				}
			}
		}
		fmt.Printf("%s: starts=%d worstPieceDeltaVsSurface=%d\n   %s\n", target, starts, worst, worstInfo)
	}
}
