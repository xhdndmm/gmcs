//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"compress/gzip"
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"
)

// Official 1.21.11 Chunk (62,42), seed 4321, structures.starts.
func TestEndCityVanillaPieces(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := os.ReadFile("testdata/end_city_4321_62_42_pieces.txt")
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(fixture)), "\n")
	if len(lines) != 41 {
		t.Fatalf("official fixture has %d pieces, want 41", len(lines))
	}
	start := runtime.buildEndCity(4321, 62, 42, router)
	if start == nil {
		t.Fatal("end city start missing")
	}
	if len(start.pieces) != len(lines) {
		t.Errorf("end city has %d pieces, want %d", len(start.pieces), len(lines))
	}
	rotations := [...]string{"NONE", "CLOCKWISE_90", "CLOCKWISE_180", "COUNTERCLOCKWISE_90"}
	for i, p := range start.pieces[:minInt(len(start.pieces), len(lines))] {
		var air int
		if p.placeAir {
			air = 1
		}
		box := jigsawPieceBox(p)
		got := fmt.Sprintf("%s %d %d %d %s %d %d %d %d %d %d %d %d", strings.TrimPrefix(p.templateName, "minecraft:end_city/"), p.position[0], p.position[1], p.position[2], rotations[p.rotation], air, p.generationDepth, box.minX, box.minY, box.minZ, box.maxX, box.maxY, box.maxZ)
		if got != strings.TrimSpace(lines[i]) {
			t.Fatalf("piece %d: got %s, want %s", i, got, lines[i])
		}
	}
}

func TestEndCityVanillaBlocks(t *testing.T) {
	file, err := os.Open("testdata/end_city_4321_blocks.json.gz")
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
	if len(fixture.Blocks) != 4015 {
		t.Fatalf("official end city fixture has %d blocks, want 4015", len(fixture.Blocks))
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:end", 4321)
	if err != nil {
		t.Fatal(err)
	}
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
		want := fixture.Palette[entry[3]]
		if got := chunk.BlockAt(x, y, z).Name; got != want {
			t.Fatalf("end city block at (%d,%d,%d): got %s, want %s", x, y, z, got, want)
		}
	}
}
