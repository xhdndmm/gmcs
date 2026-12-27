//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"compress/gzip"
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

// TestMonumentVanillaBlocks compares the selected monument block names from
// the frozen official 1.21.11 reference. The fixture contains the prismarine,
// lantern, sponge, and gold block set used by the vancmp isolation run.
func TestMonumentVanillaBlocks(t *testing.T) {
	file, err := os.Open("testdata/monument_4321_blocks.json.gz")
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
		Palette []string `json:"palette"`
		Blocks  [][4]int `json:"blocks"`
	}
	if err := json.NewDecoder(reader).Decode(&fixture); err != nil {
		t.Fatal(err)
	}
	if len(fixture.Blocks) != 13569 {
		t.Fatalf("official monument fixture has %d blocks, want 13569", len(fixture.Blocks))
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
	for _, entry := range fixture.Blocks {
		x, y, z := entry[0], entry[1], entry[2]
		key := [2]int{x >> 4, z >> 4}
		chunk := chunks[key]
		if chunk == nil {
			chunk, err = router.GenerateChunk(key[0], key[1])
			if err != nil {
				t.Fatal(err)
			}
			chunks[key] = chunk
		}
		if got := chunk.BlockAt(x, y, z).Name; got != fixture.Palette[entry[3]] {
			t.Fatalf("monument block %d at %d,%d,%d: got %s, want %s", entry[3], x, y, z, got, fixture.Palette[entry[3]])
		}
	}
}

func TestMonumentStartStoreDeterministic(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	key := structureStartKey{seed: 4321, originX: -18, originZ: -18}
	start := runtime.buildOceanMonument(key.seed, key.originX, key.originZ, nil)
	if len(start.pieces) != 1 {
		t.Fatalf("got %d top-level monument pieces, want 1", len(start.pieces))
	}
	piece := start.pieces[0]
	want := snapshotMonument(piece.monument)
	if want.Box != [6]int{-317, 39, -317, -260, 61, -260} || len(want.Rooms) != 49 {
		t.Fatalf("unexpected monument box %v or room count %d", want.Box, len(want.Rooms))
	}
	store := &structureStartStore{dir: t.TempDir()}
	store.save(key, start)
	restored, ok := store.load(key, runtime)
	if !ok || len(restored.pieces) != 1 || restored.pieces[0].monument == nil {
		t.Fatal("monument piece did not survive reload")
	}
	again := runtime.buildOceanMonument(key.seed, key.originX, key.originZ, nil)
	if got := snapshotMonument(again.pieces[0].monument); !reflect.DeepEqual(got, want) {
		t.Fatal("monument room graph changed on rebuild")
	}
	if got := snapshotMonument(restored.pieces[0].monument); !reflect.DeepEqual(got, want) {
		t.Fatal("monument room graph changed on reload")
	}
}
