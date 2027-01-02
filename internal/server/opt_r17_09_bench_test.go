package server

import (
	"encoding/json"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func BenchmarkR1709WorldBorderStatePacket(b *testing.B) {
	s := &Server{
		borderCenterX:       100,
		borderCenterZ:       -50,
		borderHalfSize:      1000,
		borderTargetHalf:    500,
		borderTicksLeft:     200,
		borderWarningBlocks: 5,
		borderWarningTime:   15,
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if pkt := s.worldBorderStatePacket(); len(pkt) == 0 {
			b.Fatal("empty world border packet")
		}
	}
}

func BenchmarkR1709DrainDirtyStats(b *testing.B) {
	sess := &session{
		stats:      make(map[statKey]int32, 32),
		statsDirty: make(map[statKey]struct{}, 32),
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		for j := int32(0); j < 16; j++ {
			sess.awardStat(protocol.StatTypeCustom, j, 1)
		}
		entries := sess.drainDirtyStats()
		if len(entries) != 16 {
			b.Fatalf("expected 16 entries, got %d", len(entries))
		}
	}
}

func BenchmarkR1709AdvancementComponentNBT(b *testing.B) {
	raw := json.RawMessage(`{"translate":"advancements.story.root.title"}`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if out := advancementComponentNBT(raw); len(out) == 0 {
			b.Fatal("empty NBT")
		}
	}
}

func BenchmarkR1709VanillaPlayerFilePath(b *testing.B) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		p := vanillaPlayerFilePath("/tmp/world", vanillaPlayerStatsDir, uuid)
		if len(p) == 0 {
			b.Fatal("empty path")
		}
	}
}

func BenchmarkR1709VanillaCriterionCompleted(b *testing.B) {
	raw := json.RawMessage(`"2026-01-01 12:00:00 +0000"`)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !vanillaCriterionCompleted(raw) {
			b.Fatal("expected completed")
		}
	}
}

func BenchmarkR1709MarshalIndentNewline(b *testing.B) {
	disk := diskForceload{
		Chunks: []diskForceloadChunk{
			{Dimension: "minecraft:overworld", X: 0, Z: 0},
			{Dimension: "minecraft:overworld", X: 1, Z: -2},
			{Dimension: "minecraft:the_nether", X: -4, Z: 8},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		buf, err := r1709MarshalIndentNewline(disk)
		if err != nil {
			b.Fatal(err)
		}
		if buf.Len() == 0 {
			b.Fatal("empty json")
		}
		r1709PutJSONBuf(buf)
	}
}

func BenchmarkR1709PaintingSupportState(b *testing.B) {
	state := uint16(1)
	if id, ok := registry.BlockStateWithProps("minecraft:stone", nil); ok {
		state = id
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = paintingSupportState(state)
	}
}

func BenchmarkR1709ForceloadChunkQuery(b *testing.B) {
	pos := world.ChunkPos{X: 3, Z: -5}
	s := &Server{
		forceLoaded: map[world.Dimension]map[world.ChunkPos]struct{}{
			world.DimensionOverworld: {pos: {}},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		if !s.forceLoadedChunk(world.DimensionOverworld, pos) {
			b.Fatal("expected chunk to be forceloaded")
		}
	}
}

func BenchmarkR1709BossBarSyncNoChange(b *testing.B) {
	uuid := [16]byte{0xaa, 0xbb, 0xcc}
	bars := []bossBarView{
		{
			id:       1,
			uuid:     uuid,
			dim:      world.DimensionOverworld,
			health:   0.75,
			titleKey: witherBossTitleKey,
			color:    witherBossColor,
			overlay:  witherBossOverlay,
			flags:    witherBossFlags,
		},
	}
	sess := &session{
		uuid: [16]byte{1},
		bossBars: map[int32]bossBarSeen{
			1: {
				uuid:    uuid,
				title:   witherBossTitleKey,
				color:   witherBossColor,
				overlay: witherBossOverlay,
				flags:   witherBossFlags,
				health:  0.75,
			},
		},
	}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		sess.syncBossBars(bars)
	}
}
