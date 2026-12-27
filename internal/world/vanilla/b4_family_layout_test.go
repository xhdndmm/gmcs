//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

func TestStructureFamilyVanillaJigsawPieces(t *testing.T) {
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	rotations := [...]string{"NONE", "CLOCKWISE_90", "CLOCKWISE_180", "COUNTERCLOCKWISE_90"}
	for _, sample := range []struct {
		name, dimension string
		x, z, count     int
	}{
		{"ancient_city", "overworld", 107, 86, 88},
		{"trial_chambers", "overworld", -129, 70, 273},
		{"bastion_remnant", "nether", -18, -6, 81},
	} {
		t.Run(sample.name, func(t *testing.T) {
			raw, err := os.ReadFile(fmt.Sprintf("testdata/%s_4321_%d_%d_pieces.txt", sample.name, sample.x, sample.z))
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
			if len(lines) != sample.count {
				t.Fatal("official fixture has an unexpected piece count")
			}
			router, err := NewRouter(data, "minecraft:"+sample.dimension, 4321)
			if err != nil {
				t.Fatal(err)
			}
			def := runtime.defs["minecraft:"+sample.name]
			start := runtime.buildStructure(def, 4321, sample.x, sample.z, 0, 0, router)
			if start == nil {
				t.Fatal("jigsaw start missing")
			}
			if len(start.pieces) != sample.count {
				t.Errorf("got %d pieces, want %d", len(start.pieces), sample.count)
			}
			for i, p := range start.pieces[:minInt(len(lines), len(start.pieces))] {
				box := jigsawPieceBox(p)
				name := p.templateName
				if p.feature != "" {
					name = p.feature
				}
				if name == "" {
					name = p.element.Type
				}
				got := fmt.Sprintf("%s %d %d %d %s %s %d %d %d %d %d %d", name, p.position[0], p.position[1], p.position[2], rotations[p.rotation], p.projection, box.minX, box.minY, box.minZ, box.maxX, box.maxY, box.maxZ)
				if got != strings.TrimSpace(lines[i]) {
					t.Fatalf("piece %d got %s, want %s", i, got, lines[i])
				}
			}
		})
	}
}
