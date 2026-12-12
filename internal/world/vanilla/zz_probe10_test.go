package vanilla

import (
	"fmt"
	"testing"
)

// 检查 placeTemplateWithWorld 实际写入的坐标是否落在 jigsawPieceBox 内。
func TestProbeBoxVsWrite(t *testing.T) {
	data, _ := Load()
	router, _ := NewRouter(data, "minecraft:overworld", 4321)
	biomes, _ := router.Biomes()
	runtime, _ := loadStructureRuntime()
	checked, bad := 0, 0
	for setIndex, set := range runtime.sets {
		if set.Name != "minecraft:villages" && set.Name != "minecraft:pillager_outposts" && set.Name != "minecraft:trial_chambers" {
			continue
		}
		for cx := -2; cx <= 2; cx++ {
			for cz := -2; cz <= 2; cz++ {
				ox, oz := randomSpreadOrigin(4321, set, cx, cz)
				start := runtime.cachedStart(4321, setIndex, ox, oz, biomes, router)
				if start == nil {
					continue
				}
				for _, p := range start.pieces {
					if p.template == nil {
						continue
					}
					box := jigsawPieceBox(p)
					for _, b := range p.template.Blocks {
						if b.State < 0 || b.State >= len(p.template.Palette) {
							continue
						}
						st := p.template.Palette[b.State]
						if st.Name == "minecraft:structure_void" || st.Name == "minecraft:jigsaw" {
							continue
						}
						pos := transformTemplatePos(b.Pos, p.template.Size, p.rotation, p.mirror)
						x, y, z := p.origin[0]+pos[0], p.origin[1]+pos[1], p.origin[2]+pos[2]
						checked++
						if x < box.minX || x > box.maxX || y < box.minY || y > box.maxY || z < box.minZ || z > box.maxZ {
							bad++
							if bad <= 5 {
								fmt.Printf("OUTSIDE: piece=%s rot=%d origin=%v size=%v box=[%d..%d,%d..%d,%d..%d] block=(%d,%d,%d)\n",
									p.templateName, p.rotation, p.origin, p.size,
									box.minX, box.maxX, box.minY, box.maxY, box.minZ, box.maxZ, x, y, z)
							}
						}
					}
				}
			}
		}
	}
	fmt.Printf("checked=%d outside=%d\n", checked, bad)
}
