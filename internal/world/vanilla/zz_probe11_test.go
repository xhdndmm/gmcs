package vanilla

import (
	"fmt"
	"testing"
)

func TestProbeMakePieceBox(t *testing.T) {
	data, _ := Load()
	router, _ := NewRouter(data, "minecraft:overworld", 4321)
	runtime, _ := loadStructureRuntime()
	for seed := int64(1); seed < 12; seed++ {
		start := runtime.buildShipwreck(seed, 7, 9, router)
		if start == nil {
			continue
		}
		p := start.pieces[0]
		box := jigsawPieceBox(p)
		total, outside := 0, 0
		var ex [3]int
		for _, b := range p.template.Blocks {
			st := p.template.Palette[b.State]
			if st.Name == "minecraft:air" || st.Name == "minecraft:structure_void" {
				continue
			}
			pos := transformTemplatePos(b.Pos, p.template.Size, p.rotation, p.mirror)
			x, y, z := p.origin[0]+pos[0], p.origin[1]+pos[1], p.origin[2]+pos[2]
			total++
			if x < box.minX || x > box.maxX || z < box.minZ || z > box.maxZ {
				outside++
				ex = [3]int{x, y, z}
			}
		}
		fmt.Printf("seed=%d template=%s rot=%d mirror=%v origin=%v size=%v box=[x %d..%d z %d..%d] blocks=%d outside=%d ex=%v\n",
			seed, p.templateName, p.rotation, p.mirror, p.origin, p.size, box.minX, box.maxX, box.minZ, box.maxZ, total, outside, ex)
	}
}
