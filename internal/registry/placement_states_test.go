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

// TestWaterloggedPairsCoverAllWetStates 校验每个 waterlogged=true 状态都有
// 对应的 dry 状态，且反向映射也成立。
func TestWaterloggedPairsCoverAllWetStates(t *testing.T) {
	pairs := 0
	for id := 0; id < BlockWaterloggedStateCount; id++ {
		state := uint16(id)
		if !BlockStateWaterlogged(state) {
			continue
		}
		dry, ok := BlockStateWaterloggedPair(state)
		if !ok || BlockStateWaterlogged(dry) {
			t.Fatalf("wet state %d 缺少 dry 配对", state)
		}
		back, ok := BlockStateWaterloggedPair(dry)
		if !ok || back != state {
			t.Fatalf("dry state %d 反向配对 = %d, %v; want %d", dry, back, ok, state)
		}
		pairs++
	}
	if pairs < 10000 {
		t.Fatalf("waterlogged 配对数 = %d，低于预期", pairs)
	}
}
