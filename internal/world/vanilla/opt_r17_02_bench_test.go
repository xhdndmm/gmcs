//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import "testing"

func BenchmarkR1702FortressBuild(b *testing.B) {
	rt := &structureRuntime{}
	var def structureDefinition
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		start := rt.buildFortress(int64(42+i&15), 2, 3, def, nil)
		if start == nil || len(start.pieces) == 0 {
			b.Fatal("expected fortress start")
		}
	}
}

func BenchmarkR1702FortressPost(b *testing.B) {
	rt := &structureRuntime{}
	start := rt.buildFortress(42, 2, 3, structureDefinition{}, nil)
	if start == nil || len(start.pieces) == 0 {
		b.Fatal("expected fortress start")
	}
	first := start.pieces[0].fortress
	cx := first.box.minX >> 4
	cz := first.box.minZ >> 4
	chunk := NewGeneratedChunk(cx, cz, 0, 128)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, p := range start.pieces {
			placeFortressPiece(chunk, nil, p)
		}
	}
}

func BenchmarkR1702MonumentShell(b *testing.B) {
	box := fortBox{minX: 0, minY: 39, minZ: 0, maxX: 57, maxY: 61, maxZ: 57}
	chunks := []*GeneratedChunk{
		NewGeneratedChunk(0, 0, -64, 384),
		NewGeneratedChunk(1, 1, -64, 384),
		NewGeneratedChunk(2, 2, -64, 384),
		NewGeneratedChunk(3, 3, -64, 384),
	}
	for _, c := range chunks {
		for y := 39; y <= 62; y++ {
			for x := c.MinX; x < c.MinX+16; x++ {
				for z := c.MinZ; z < c.MinZ+16; z++ {
					c.SetBlockID(x, y, z, blockIDWaterLevel0)
				}
			}
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, c := range chunks {
			e := &monumentEmitter{chunk: c, dir: fortSouth, box: box, seaLevel: 63}
			e.wingShell(false, 0)
			e.wingShell(true, 33)
			e.entranceArches()
			e.facade()
			e.centralTower()
			e.lowerShell()
			e.middleShell()
			e.upperShell()
		}
	}
}

func BenchmarkR1702MansionFoundation(b *testing.B) {
	chunk := NewGeneratedChunk(0, 0, -64, 384)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlockID(x, 60, z, blockIDStone)
			chunk.SetBlockID(x, 70, z, blockIDGrassBlock)
		}
	}
	pieces := []structurePiece{
		{origin: [3]int{-4, 70, -4}, size: [3]int{24, 10, 24}},
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for x := 0; x < 16; x++ {
			for z := 0; z < 16; z++ {
				for y := 61; y < 70; y++ {
					chunk.SetBlockID(x, y, z, blockIDAir)
				}
			}
		}
		placeMansionFoundation(chunk, pieces, 70)
	}
}

func BenchmarkR1702MansionRotateBlock(b *testing.B) {
	unchanged := SurfaceBlock{Name: "minecraft:lantern", Properties: map[string]string{"hanging": "true", "waterlogged": "false"}}
	stairs := SurfaceBlock{Name: "minecraft:dark_oak_stairs", Properties: map[string]string{"facing": "north", "half": "bottom", "shape": "inner_left", "waterlogged": "false"}}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = rotateMansionBlock(unchanged, rotateClockwise90, false, false)
		_ = rotateMansionBlock(stairs, rotateClockwise90, false, true)
	}
}

func BenchmarkR1702SpecialBlockBuilderFill(b *testing.B) {
	stone := SurfaceBlock{Name: "minecraft:stone"}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		var sb specialBlockBuilder
		sb.fill(0, 60, 0, 15, 67, 15, stone)
		_ = sb.blocks
	}
}
