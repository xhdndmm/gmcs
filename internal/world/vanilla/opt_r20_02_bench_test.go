//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"testing"
)

func BenchmarkR2002NoiseRegistryHit(b *testing.B) {
	data, err := Load()
	if err != nil {
		b.Fatal(err)
	}
	reg := NewNoiseRegistry(data, 12345)
	_ = reg.Noise("minecraft:temperature")
	_ = reg.Noise("minecraft:vegetation")
	_ = reg.Noise("minecraft:continentalness")
	b.ReportAllocs()
	b.ResetTimer()
	var sink *NormalNoise
	for i := 0; i < b.N; i++ {
		sink = reg.Noise("minecraft:temperature")
		sink = reg.Noise("minecraft:vegetation")
		sink = reg.Noise("minecraft:continentalness")
	}
	if sink == nil {
		b.Fatal("nil noise")
	}
}

func BenchmarkR2002ParsedTemplateHit(b *testing.B) {
	sd, err := LoadStructureData()
	if err != nil {
		b.Fatal(err)
	}
	const name = "minecraft:woodland_mansion/roof"
	if _, err := sd.ParsedTemplate(name); err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	var sink *structureTemplate
	for i := 0; i < b.N; i++ {
		tpl, err := sd.ParsedTemplate(name)
		if err != nil {
			b.Fatal(err)
		}
		sink = tpl
	}
	if sink == nil {
		b.Fatal("nil template")
	}
}

func BenchmarkR2002PlaceStructureBlocksMaterialized(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	blocks := make([]structureBlockPlacement, 0, 512)
	for y := 0; y < 8; y++ {
		for z := 0; z < 8; z++ {
			for x := 0; x < 8; x++ {
				st := stone
				if (x+y+z)&3 == 0 {
					st = air
				}
				blocks = append(blocks, structureBlockPlacement{
					pos:   [3]int{x, y + 64, z},
					state: st,
				})
			}
		}
	}
	piece := structurePiece{blocks: blocks, materialized: true}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		placeStructureBlocks(chunk, piece)
	}
}

func BenchmarkR2002MansionRoofs(b *testing.B) {
	sd, err := LoadStructureData()
	if err != nil {
		b.Fatal(err)
	}
	rt := &structureRuntime{data: sd}
	var floor, upper mansionGrid
	floor.rectangle(2, 2, 8, 8, 1)
	upper.rectangle(3, 3, 6, 6, 1)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		p := &mansionPlacer{
			runtime: rt,
			start:   structureStart{},
		}
		p.roofs([3]int{0, 64, 0}, rotateNone, &floor, &upper)
		if p.failed || len(p.start.pieces) == 0 {
			b.Fatal("mansion roofs failed")
		}
	}
}

func BenchmarkR2002FillPieceBox(b *testing.B) {
	boundary := SurfaceBlock{Name: "minecraft:stone_bricks"}
	inside := SurfaceBlock{Name: "minecraft:air"}
	var count int
	place := func(x, y, z int, block SurfaceBlock) {
		count++
	}
	get := func(x, y, z int) SurfaceBlock {
		return boundary
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		fillPieceBox(0, 0, 0, 7, 7, 7, boundary, inside, false, get, place)
	}
	if count == 0 {
		b.Fatal("no blocks placed")
	}
}

func BenchmarkR2002MathUtilAbsInt(b *testing.B) {
	var sink int
	for i := 0; i < b.N; i++ {
		sink += absInt(i - 50000)
	}
	if sink == -1 {
		b.Fatal("unreachable")
	}
}
