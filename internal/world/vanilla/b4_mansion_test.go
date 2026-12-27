//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

// TestMansionVanillaBlocks compares the full official structure bounding box.
func TestMansionVanillaBlocks(t *testing.T) {
	file, err := os.Open("testdata/mansion_4321_-115_175_blocks.json.gz")
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()
	reader, err := gzip.NewReader(file)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	var fixture struct {
		Min     [3]int
		Size    [3]int
		Palette []string
		Blocks  []int
	}
	if err := json.NewDecoder(reader).Decode(&fixture); err != nil {
		t.Fatal(err)
	}
	if fixture.Min != [3]int{-1900, 62, 2788} || fixture.Size != [3]int{79, 31, 61} {
		t.Fatalf("unexpected fixture bounds min=%v size=%v", fixture.Min, fixture.Size)
	}
	if len(fixture.Blocks) != 149389 {
		t.Fatalf("official mansion fixture has %d states", len(fixture.Blocks))
	}
	router := mustRouter(t, 4321)
	router.SetFeaturesEnabled(false)
	router.SetStructuresEnabled(true)
	router.biomeCarvers = nil
	router.setting.OreVeinsEnabled = false
	chunks := make(map[[2]int]*GeneratedChunk)
	defer func() {
		for _, chunk := range chunks {
			chunk.Release()
		}
	}()
	residual, nameResidual := 0, 0
	for i, index := range fixture.Blocks {
		x := fixture.Min[0] + i%fixture.Size[0]
		y := fixture.Min[1] + i/(fixture.Size[0]*fixture.Size[2])
		z := fixture.Min[2] + i/fixture.Size[0]%fixture.Size[2]
		key := [2]int{x >> 4, z >> 4}
		chunk := chunks[key]
		if chunk == nil {
			chunk, err = router.GenerateChunk(key[0], key[1])
			if err != nil {
				t.Fatal(err)
			}
			chunks[key] = chunk
		}
		state := chunk.BlockAt(x, y, z)
		want := fixture.Palette[index]
		if state.String() != want {
			residual++
			if name, _, _ := strings.Cut(want, "["); state.Name != name {
				nameResidual++
			}
		}
	}
	t.Logf("%d / %d block states differ, including %d block names", residual, len(fixture.Blocks), nameResidual)
	if residual > 309 {
		t.Errorf("mansion block-state residual increased to %d", residual)
	}
	for _, pos := range [][3]int{{-1894, 68, 2797}, {-1890, 88, 2821}, {-1875, 63, 2810}, {-1862, 90, 2808}, {-1862, 90, 2820}, {-1851, 68, 2794}} {
		x, y, z := pos[0], pos[1], pos[2]
		chunk := chunks[[2]int{x >> 4, z >> 4}]
		entity, ok := chunk.BlockEntityAt(x, y, z)
		if !ok || entity.Type != "minecraft:chest" || entity.LootTable != "minecraft:chests/woodland_mansion" || chunk.BlockAt(x, y, z).Name != "minecraft:chest" {
			t.Errorf("mansion loot chest at %v is missing: %+v", pos, entity)
		}
	}
}
