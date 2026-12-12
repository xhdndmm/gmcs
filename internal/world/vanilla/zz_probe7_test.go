package vanilla

import (
	"fmt"
	"testing"

	"gmcs/internal/registry"
)

func TestProbeEndBiomes(t *testing.T) {
	data, _ := Load()
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	biomes, _ := router.Biomes()
	for _, c := range [][2]int{{-80, -64}, {-60, -54}, {-2, -6}, {0, 0}, {66, -35}} {
		name := biomes.BiomeAtBlock(c[0]*16+8, 64, c[1]*16+8)
		id, ok := registry.SyncEntryID("minecraft:worldgen/biome", name)
		inBastion := registry.WorldgenBiomeInTag("minecraft:has_structure/bastion_remnant", id)
		inFossil := registry.WorldgenBiomeInTag("minecraft:has_structure/nether_fossil", id)
		inPortalNether := registry.WorldgenBiomeInTag("minecraft:has_structure/ruined_portal_nether", id)
		fmt.Printf("chunk=%v biome=%q id=%d ok=%v bastion=%v fossil=%v rp_nether=%v\n", c, name, id, ok, inBastion, inFossil, inPortalNether)
	}
	fmt.Println("possible biomes:", biomes.possibleBiomes())
}
