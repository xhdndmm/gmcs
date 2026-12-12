package vanilla

import (
	"fmt"
	"testing"
)

func TestProbeFloatingShip(t *testing.T) {
	data, _ := Load()
	router, _ := NewRouter(data, "minecraft:overworld", 4321)
	for _, c := range [][2]int{{-96, -21}, {-58, -66}, {-123, -62}} {
		base, _, err := router.generateBaseChunk(c[0], c[1])
		if err != nil {
			t.Fatal(err)
		}
		chunk, err := router.GenerateChunk(c[0], c[1])
		if err != nil {
			t.Fatal(err)
		}
		fmt.Printf("\n== chunk %v\n", c)
		shown := 0
		chunk.ForEachNonAir(func(x, y, z int, b SurfaceBlock) {
			switch b.Name {
			case "minecraft:oak_planks", "minecraft:spruce_planks", "minecraft:prismarine", "minecraft:prismarine_bricks", "minecraft:dark_oak_planks":
			default:
				return
			}
			if shown >= 6 {
				return
			}
			floor := base.OceanFloorHeight(x, z)
			surf := base.HeightAt(x, z)
			if y > floor+3 {
				fmt.Printf("  %-26s (%d,%d,%d) oceanFloor=%d worldSurface=%d gap=%d\n", b.Name, x, y, z, floor, surf, y-floor)
				shown++
			}
		})
	}
}
