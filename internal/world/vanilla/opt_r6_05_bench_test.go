//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"testing"
)

func BenchmarkOptR605BuildFortress(b *testing.B) {
	rt := &structureRuntime{}
	def := structureDefinition{}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = rt.buildFortress(123456789+int64(i%16), i%8, (i/8)%8, def, nil)
	}
}

func BenchmarkOptR605PlaceFortress(b *testing.B) {
	rt := &structureRuntime{}
	start := rt.buildFortress(123456789, 0, 0, structureDefinition{}, nil)
	if start == nil || len(start.pieces) == 0 {
		b.Fatal("expected fortress pieces")
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := NewGeneratedChunk(0, 0, 0, 128)
		for _, p := range start.pieces {
			placeFortressPiece(chunk, nil, p)
		}
	}
}

func BenchmarkOptR605PlaceMonument(b *testing.B) {
	box := fortBox{minX: 0, minY: 39, minZ: 0, maxX: 57, maxY: 61, maxZ: 57}
	baseRooms := [4]*monumentRoom{}
	for i := 0; i < 4; i++ {
		baseRooms[i] = &monumentRoom{id: 25 + i}
		baseRooms[i].open[monumentNorth] = true
		baseRooms[i].open[monumentSouth] = true
		baseRooms[i].open[monumentEast] = true
		baseRooms[i].open[monumentWest] = true
	}
	baseRooms[0].neighbors[monumentNorth] = baseRooms[1]
	baseRooms[0].neighbors[monumentEast] = baseRooms[2]
	baseRooms[0].neighbors[monumentUp] = baseRooms[3]
	baseRooms[1].neighbors[monumentUp] = baseRooms[3]
	baseRooms[2].neighbors[monumentUp] = baseRooms[3]
	rng := newLegacyRandom(42)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := NewGeneratedChunk(1, 1, -64, 384)
		e := &monumentEmitter{
			chunk:    chunk,
			random:   rng,
			dir:      fortSouth,
			box:      box,
			room:     baseRooms[0],
			variant:  0,
			seaLevel: 63,
		}
		e.wingShell(false, 0)
		e.wingShell(true, 33)
		e.entranceArches()
		e.facade()
		e.centralTower()
		e.lowerShell()
		e.middleShell()
		e.upperShell()
		e.penthouse()
		e.wingRoom()
		e.coreRoom()
		e.doubleYZRoom()
		e.doubleXYRoom()
		e.doubleZRoom()
		e.doubleXRoom()
		e.doubleYRoom()
		e.spongeRoom()
		e.simpleRoom()
		e.entranceRoom()
	}
}

func BenchmarkOptR605PlaceScattered(b *testing.B) {
	hutData := &scatteredPieceData{
		kind: scatteredSwampHut, dir: fortNorth,
		box: fortBox{0, 64, 0, 6, 70, 8}, width: 7, height: 7, depth: 9,
		hPos: 64, seed: 12345, originX: 0, originZ: 0,
	}
	pyrData := &scatteredPieceData{
		kind: scatteredDesertPyramid, dir: fortEast,
		box: fortBox{0, 64, 0, 20, 78, 20}, width: 21, height: 15, depth: 21,
		hPos: 64, seed: 12345, originX: 0, originZ: 0,
	}
	tmpData := &scatteredPieceData{
		kind: scatteredJungleTemple, dir: fortSouth,
		box: fortBox{0, 64, 0, 11, 73, 14}, width: 12, height: 10, depth: 15,
		hPos: 64, seed: 12345, originX: 0, originZ: 0,
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(999)
		chunk := NewGeneratedChunk(0, 0, -64, 384)
		placeSwampHutExact(chunk, hutData)
		placeDesertPyramidExact(chunk, pyrData, rng)
		placeJungleTempleExact(chunk, tmpData, rng)
	}
}

func BenchmarkOptR605NetherExact(b *testing.B) {
	r := &Router{}
	vegRaw := json.RawMessage(`{"spread_width":8,"spread_height":4,"state_provider":{"type":"minecraft:simple_state_provider","state":{"Name":"minecraft:crimson_roots"}}}`)
	vinesRaw := json.RawMessage(`{"spread_width":8,"spread_height":4,"max_height":8}`)
	fungusRaw := json.RawMessage(`{"stem_state":{"Name":"minecraft:crimson_stem"},"hat_state":{"Name":"minecraft:nether_wart_block"},"decor_state":{"Name":"minecraft:shroomlight"},"valid_base_block":{"Name":"minecraft:crimson_nylium"},"planted":false,"replaceable_blocks":{"blocks":["minecraft:crimson_roots","minecraft:nether_sprouts"]}}`)
	nylium := SurfaceBlock{Name: "minecraft:crimson_nylium"}
	netherrack := SurfaceBlock{Name: "minecraft:netherrack"}

	chunk := NewGeneratedChunk(0, 0, 0, 128)
	for x := 0; x < 16; x++ {
		for z := 0; z < 16; z++ {
			chunk.SetBlock(x, 30, z, nylium)
			chunk.SetBlock(x, 90, z, netherrack)
		}
	}

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		rng := newLegacyRandom(777)
		r.placeNetherForestVegetationInWorld(chunk, nil, rng, vegRaw, 8, 31, 8)
		r.placeTwistingVinesInWorld(chunk, nil, rng, vinesRaw, 8, 31, 8)
		r.placeWeepingVinesInWorld(chunk, nil, rng, 8, 89, 8)
		r.placeGlowstoneBlobInWorld(chunk, nil, rng, 4, 89, 4)
		r.placeHugeFungusInWorld(chunk, nil, rng, fungusRaw, 8, 31, 8)
	}
}
