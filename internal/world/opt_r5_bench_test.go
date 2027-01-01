package world

import (
	"testing"

	"gmcs/internal/registry"
)

func makeBenchChunkWithBlockEntities(x, z int) *Chunk {
	c := NewChunk(x, z)
	stone := registry.BlockStateIDs["minecraft:stone"]
	if stone == 0 {
		stone = 1
	}
	for lx := 0; lx < 16; lx++ {
		for lz := 0; lz < 16; lz++ {
			for y := 60; y <= 64; y++ {
				c.SetBlockState(lx, y, lz, stone)
			}
		}
	}
	// Mix of container, sign, spawner, beehive, and profile block entities.
	items := make([]ContainerItem, 12)
	for i := range items {
		items[i] = ContainerItem{ItemID: int32(i + 1), Count: int32(i + 4)}
	}
	c.SetBlockEntity(1, 65, 1, BlockEntity{
		TypeID: 1,
		Items:  items,
	})
	c.SetBlockEntity(2, 65, 2, BlockEntity{
		TypeID:          2,
		SpawnerEntity:   "minecraft:zombie",
		SpawnerDelay:    20,
		SpawnerMinDelay: 200,
		SpawnerMaxDelay: 800,
	})
	c.SetBlockEntity(3, 65, 3, BlockEntity{
		TypeID:         3,
		FrontText:      [4]string{"Line One", "Line Two", "Hello World", ""},
		BackText:       [4]string{"Back 1", "Back 2", "", ""},
		HasSignStyle:   true,
		SignFrontColor: 15,
		SignBackColor:  15,
	})
	c.SetBlockEntity(4, 65, 4, BlockEntity{
		TypeID: 4,
		Bees: []BeeEntry{
			{TicksInHive: 100, MinTicksInHive: 2400},
			{TicksInHive: 200, MinTicksInHive: 2400},
		},
	})
	c.SetBlockEntity(5, 65, 5, BlockEntity{
		TypeID:      5,
		ProfileName: "Steve",
		ProfileUUID: [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16},
		ProfileProperties: []BlockEntityProfileProperty{
			{Name: "textures", Value: "e30=", Signature: "sig"},
		},
	})
	return c
}

func BenchmarkOptR5StorageCodecRoundTrip(b *testing.B) {
	c := makeBenchChunkWithBlockEntities(0, 0)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		compressed, err := encodeCompressedChunkPayload(c)
		if err != nil {
			b.Fatal(err)
		}
		payload, err := zlibDecompress(compressed, maxChunkPayload)
		if err != nil {
			b.Fatal(err)
		}
		_ = payload
	}
}

func BenchmarkOptR5DecodeBlockEntities(b *testing.B) {
	c := makeBenchChunkWithBlockEntities(0, 0)
	payload := encodeChunkPayloadInto(c, nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		decoded, err := decodeChunkPayload(payload)
		if err != nil {
			b.Fatal(err)
		}
		if decoded.BlockEntityCount() != c.BlockEntityCount() {
			b.Fatalf("block entity count mismatch: %d vs %d", decoded.BlockEntityCount(), c.BlockEntityCount())
		}
	}
}

func BenchmarkOptR5AppendBlockEntityPacketData(b *testing.B) {
	c := makeBenchChunkWithBlockEntities(0, 0)
	dst := make([]byte, 0, 4096)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c.mu.RLock()
		dst = c.appendBlockEntityPacketData(dst[:0])
		c.mu.RUnlock()
	}
}

func BenchmarkOptR5BlendChunkSeams(b *testing.B) {
	stone := registry.BlockStateIDs["minecraft:stone"]
	if stone == 0 {
		stone = 1
	}
	makeTerrain := func(x, z, topY int) *Chunk {
		c := NewChunk(x, z)
		for lx := 0; lx < 16; lx++ {
			for lz := 0; lz < 16; lz++ {
				for y := 55; y <= topY; y++ {
					c.SetBlockState(lx, y, lz, stone)
				}
			}
		}
		return c
	}
	neighbors := seamBlendNeighbors{
		makeTerrain(0, -1, 70),
		makeTerrain(0, 1, 60),
		makeTerrain(-1, 0, 68),
		makeTerrain(1, 0, 62),
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := makeTerrain(0, 0, 64)
		BlendChunkSeams(c, neighbors)
	}
}

func BenchmarkOptR5MemorySnapshotRestore(b *testing.B) {
	w := &World{
		dimension: DimensionOverworld,
		chunks:    make(map[ChunkPos]*Chunk, 16),
		dirty:     make(map[ChunkPos]struct{}, 16),
	}
	for cx := 0; cx < 4; cx++ {
		for cz := 0; cz < 4; cz++ {
			c := makeBenchChunkWithBlockEntities(cx, cz)
			w.chunks[ChunkPos{X: cx, Z: cz}] = c
		}
	}
	snap := w.CaptureMemorySnapshot()
	stone := registry.BlockStateIDs["minecraft:stone"]
	if stone == 0 {
		stone = 1
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		w.mu.RLock()
		for _, c := range w.chunks {
			c.SetBlockState(0, 70, 0, stone)
		}
		w.mu.RUnlock()
		if _, err := w.RestoreMemorySnapshot(snap); err != nil {
			b.Fatal(err)
		}
	}
}
