package vanilla

import (
	"fmt"
	"testing"
)

func TestProbeTrialFloating(t *testing.T) {
	data, _ := Load()
	router, _ := NewRouter(data, "minecraft:overworld", 4321)
	base, _, err := router.generateBaseChunk(-136, -128)
	if err != nil {
		t.Fatal(err)
	}
	chunk, err := router.GenerateChunk(-136, -128)
	if err != nil {
		t.Fatal(err)
	}
	shown := 0
	for y := 319; y >= -64 && shown < 12; y-- {
		for x := chunk.MinX; x < chunk.MinX+16 && shown < 12; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16 && shown < 12; z++ {
				b := chunk.BlockAt(x, y, z)
				if b.Name != "minecraft:tuff_bricks" && b.Name != "minecraft:chiseled_tuff_bricks" {
					continue
				}
				sh := base.HeightAt(x, z)
				if y > sh {
					fmt.Printf("block %s at (%d,%d,%d) but base WORLD_SURFACE at that column = %d (%.0f above ground)\n",
						b.Name, x, y, z, sh, float64(y-sh))
					shown++
				}
			}
		}
	}
	// baseline: where is the terrain surface across this chunk?
	minH, maxH := 1<<30, -1<<30
	for x := chunk.MinX; x < chunk.MinX+16; x++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			h := base.HeightAt(x, z)
			if h < minH {
				minH = h
			}
			if h > maxH {
				maxH = h
			}
		}
	}
	fmt.Printf("chunk (-136,-128) base surface height range = [%d,%d]\n", minH, maxH)
}
