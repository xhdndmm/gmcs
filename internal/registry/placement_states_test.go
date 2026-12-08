//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import "testing"

func TestWaterloggedStateForPlacement(t *testing.T) {
	stair := PlacementStairsShape["minecraft:oak_stairs"][0][3][0]
	wetStair, ok := WaterloggedStateForPlacement(stair)
	if !ok || wetStair != PlacementStairsShapeWaterlogged["minecraft:oak_stairs"][0][3][0] {
		t.Fatalf("oak_stairs dry=%d -> wet=%d ok=%v", stair, wetStair, ok)
	}
	slab := PlacementSlabs["minecraft:oak_slab"][0]
	wetSlab, ok := WaterloggedStateForPlacement(slab)
	if !ok || wetSlab != PlacementSlabsWaterlogged["minecraft:oak_slab"][0] {
		t.Fatalf("oak_slab dry=%d -> wet=%d ok=%v", slab, wetSlab, ok)
	}
	if _, ok := WaterloggedStateForPlacement(BlockStateIDs["minecraft:stone"]); ok {
		t.Fatal("stone 不应支持 waterlogged 放置转换")
	}
}

func TestBlockStateWaterloggedKnownStates(t *testing.T) {
	stairDry := PlacementStairsShape["minecraft:oak_stairs"][0][0][0]
	stairWet := PlacementStairsShapeWaterlogged["minecraft:oak_stairs"][0][0][0]
	slabDry := PlacementSlabs["minecraft:oak_slab"][0]
	slabWet := PlacementSlabsWaterlogged["minecraft:oak_slab"][0]
	cases := []struct {
		name string
		id   uint16
		want bool
	}{
		{"oak_stairs_dry", stairDry, false},
		{"oak_stairs_wet", stairWet, true},
		{"oak_slab_dry", slabDry, false},
		{"oak_slab_wet", slabWet, true},
		{"stone", BlockStateIDs["minecraft:stone"], false},
		{"water", BlockStateIDs["minecraft:water"], false},
	}
	for _, c := range cases {
		if got := BlockStateWaterlogged(c.id); got != c.want {
			t.Fatalf("%s (%d) waterlogged = %v, want %v", c.name, c.id, got, c.want)
		}
		if got := IsWaterloggedState(c.id); got != c.want {
			t.Fatalf("%s (%d) IsWaterloggedState = %v, want %v", c.name, c.id, got, c.want)
		}
	}
}
