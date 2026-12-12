package vanilla

import (
	"fmt"
	"sort"
	"testing"
)

var naturalNames = map[string]bool{
	"minecraft:air": true, "minecraft:stone": true, "minecraft:dirt": true,
	"minecraft:grass_block": true, "minecraft:water": true, "minecraft:sand": true,
	"minecraft:gravel": true, "minecraft:deepslate": true, "minecraft:tuff": true,
	"minecraft:bedrock": true, "minecraft:andesite": true, "minecraft:granite": true,
	"minecraft:diorite": true, "minecraft:clay": true, "minecraft:sandstone": true,
	"minecraft:moss_block": true, "minecraft:calcite": true, "minecraft:snow_block": true,
	"minecraft:ice": true, "minecraft:podzol": true, "minecraft:coarse_dirt": true,
}

func TestProbeRealChunk(t *testing.T) {
	data, _ := Load()
	router, _ := NewRouter(data, "minecraft:overworld", 4321)
	for _, c := range [][2]int{{-136, -128}, {-120, -94}, {-126, -59}} {
		base, _, err := router.generateBaseChunk(c[0], c[1])
		if err != nil {
			t.Fatal(err)
		}
		chunk, err := router.GenerateChunk(c[0], c[1])
		if err != nil {
			t.Fatal(err)
		}
		above := map[string]int{}
		maxYAbove := 0
		chunk.ForEachNonAir(func(x, y, z int, b SurfaceBlock) {
			if naturalNames[b.Name] {
				return
			}
			sh := base.HeightAt(x, z)
			if y > sh+1 {
				above[b.Name]++
				if y-sh > maxYAbove {
					maxYAbove = y - sh
				}
			}
		})
		names := make([]string, 0, len(above))
		for n := range above {
			names = append(names, n)
		}
		sort.Slice(names, func(i, j int) bool { return above[names[i]] > above[names[j]] })
		fmt.Printf("\n== chunk %v maxBlocksAboveBaseSurface=%d\n", c, maxYAbove)
		for i, n := range names {
			if i > 8 {
				break
			}
			fmt.Printf("   %-45s above=%5d\n", n, above[n])
		}
	}
}
