package vanilla

import (
	"encoding/json"
	"hash/fnv"
	"testing"
)

func optR604Router(tb testing.TB) *Router {
	tb.Helper()
	data, err := Load()
	if err != nil {
		tb.Fatalf("Load failed: %v", err)
	}
	r, err := NewRouter(data, "minecraft:overworld", 123456)
	if err != nil {
		tb.Fatalf("NewRouter failed: %v", err)
	}
	return r
}

func optR604ChunkHash(chunk *GeneratedChunk, minY, maxY int) uint64 {
	h := fnv.New64a()
	var buf [4]byte
	keys := [7]string{"axis", "can_summon", "facing", "level", "thickness", "vertical_direction", "waterlogged"}
	for y := minY; y <= maxY; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				b := chunk.BlockAt(x, y, z)
				if b.IsAir() {
					continue
				}
				buf[0] = byte(x)
				buf[1] = byte(z)
				buf[2] = byte(y)
				buf[3] = byte(y >> 8)
				h.Write(buf[:4])
				h.Write([]byte(b.Name))
				if len(b.Properties) > 0 {
					for _, key := range keys {
						if val, ok := b.Properties[key]; ok {
							h.Write([]byte(key))
							h.Write([]byte("="))
							h.Write([]byte(val))
							h.Write([]byte(";"))
						}
					}
				}
			}
		}
	}
	return h.Sum64()
}

func makeOptR604StoneChunk(minY, maxY int) *GeneratedChunk {
	c := NewGeneratedChunk(0, 0, -64, 384)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	for y := minY; y <= maxY; y++ {
		for z := 0; z < 16; z++ {
			for x := 0; x < 16; x++ {
				c.SetBlock(x, y, z, stone)
			}
		}
	}
	return c
}

func makeOptR604DripstoneChunk(floorMin, floorMax, ceilMin, ceilMax int) *GeneratedChunk {
	c := NewGeneratedChunk(0, 0, -64, 384)
	stone := SurfaceBlock{Name: "minecraft:stone"}
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			for y := floorMin; y <= floorMax; y++ {
				c.SetBlock(x, y, z, stone)
			}
			for y := ceilMin; y <= ceilMax; y++ {
				c.SetBlock(x, y, z, stone)
			}
		}
	}
	return c
}

func makeOptR604CoralChunk() *GeneratedChunk {
	c := NewGeneratedChunk(0, 0, -64, 384)
	sand := SurfaceBlock{Name: "minecraft:sand"}
	water := SurfaceBlock{Name: "minecraft:water"}
	for z := 0; z < 16; z++ {
		for x := 0; x < 16; x++ {
			c.SetBlock(x, 60, z, sand)
			for y := 61; y <= 66; y++ {
				c.SetBlock(x, y, z, water)
			}
		}
	}
	return c
}

func BenchmarkOptR604Geode(b *testing.B) {
	r := optR604Router(b)
	placed, ok := r.features.placed["minecraft:amethyst_geode"]
	if !ok || placed.geode == nil {
		b.Fatal("missing amethyst_geode")
	}
	cfg := *placed.geode
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		chunk := makeOptR604StoneChunk(-16, 16)
		r.placeGeodeExact(chunk, newLegacyRandom(int64(12345+i%4)), cfg, 8, 0, 8)
	}
}

func BenchmarkOptR604DripstoneCluster(b *testing.B) {
	r := optR604Router(b)
	raw := json.RawMessage(`{"floor_to_ceiling_search_range":12,"height":{"type":"minecraft:uniform","min_inclusive":3,"max_inclusive":6},"radius":{"type":"minecraft:uniform","min_inclusive":2,"max_inclusive":5},"max_stalagmite_stalactite_height_diff":1,"height_deviation":3,"dripstone_block_layer_thickness":{"type":"minecraft:uniform","min_inclusive":2,"max_inclusive":4},"density":{"type":"minecraft:uniform","min_inclusive":0.3,"max_inclusive":0.7},"wetness":{"type":"minecraft:clamped_normal","mean":0.1,"deviation":0.3,"min_inclusive":0.1,"max_inclusive":0.9},"chance_of_dripstone_column_at_max_distance_from_center":0.1,"max_distance_from_edge_affecting_chance_of_dripstone_column":3,"max_distance_from_center_affecting_height_bias":8}`)
	cfg := parseDripstoneClusterConfiguration(raw)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := makeOptR604DripstoneChunk(20, 24, 36, 40)
		r.placeDripstoneClusterWithConfig(c, newLegacyRandom(int64(99+i%4)), cfg, 8, 30, 8)
	}
}

func BenchmarkOptR604LargeDripstone(b *testing.B) {
	r := optR604Router(b)
	cfg := parseLargeDripstoneConfiguration(nil)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := makeOptR604DripstoneChunk(10, 14, 44, 48)
		r.placeLargeDripstoneWithConfig(c, c, nil, newLegacyRandom(int64(77+i%4)), cfg, 8, 28, 8)
	}
}

func BenchmarkOptR604SculkPatch(b *testing.B) {
	r := optR604Router(b)
	raw := json.RawMessage(`{"charge_count":10,"amount_per_charge":32,"spread_attempts":64,"spread_rounds":1,"growth_rounds":0,"catalyst_chance":0.5,"extra_rare_growths":{"type":"minecraft:uniform","min_inclusive":1,"max_inclusive":3}}`)
	cfg, err := parseSculkPatchConfiguration(raw)
	if err != nil {
		b.Fatal(err)
	}
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := makeOptR604StoneChunk(30, 39)
		r.placeSculkPatchWithConfig(c, nil, newLegacyRandom(int64(55+i%4)), cfg, 8, 40, 8)
	}
}

func BenchmarkOptR604RootSystem(b *testing.B) {
	r := optR604Router(b)
	raw := json.RawMessage(`{"root_radius":3,"root_placement_attempts":20,"root_column_max_height":40,"root_state_provider":{"type":"minecraft:simple_state_provider","state":{"Name":"minecraft:rooted_dirt"}},"root_replaceable":"#minecraft:azalea_root_replaceable","hanging_root_radius":3,"hanging_root_placement_attempts":20,"hanging_roots_vertical_span":2,"hanging_root_state_provider":{"type":"minecraft:simple_state_provider","state":{"Name":"minecraft:hanging_roots"}},"required_vertical_space_for_tree":3}`)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := makeOptR604StoneChunk(50, 69)
		r.placeRootSystem(c, newLegacyRandom(int64(2024+i%4)), raw, 8, 70, 8)
	}
}

func BenchmarkOptR604Coral(b *testing.B) {
	r := optR604Router(b)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		c := makeOptR604CoralChunk()
		r.placeCoral(c, newLegacyRandom(int64(1+i%5)), "minecraft:coral_mushroom", 8, 61, 8)
	}
}

func BenchmarkOptR604RotatedStateProvider(b *testing.B) {
	p := stateProvider{
		kind:    "minecraft:rotated_block_provider",
		entries: []weightedState{{state: SurfaceBlock{Name: "minecraft:oak_log"}, weight: 1}},
	}
	rng := newLegacyRandom(42)
	b.ReportAllocs()
	b.ResetTimer()
	var sink SurfaceBlock
	for i := 0; i < b.N; i++ {
		sink = p.sample(rng)
	}
	_ = sink
}

func TestOptR604DeterminismChecksums(t *testing.T) {
	r := optR604Router(t)
	placed, ok := r.features.placed["minecraft:amethyst_geode"]
	if !ok || placed.geode == nil {
		t.Fatal("missing amethyst_geode")
	}
	geodeChunk := makeOptR604StoneChunk(-16, 16)
	r.placeGeodeExact(geodeChunk, newLegacyRandom(12345), *placed.geode, 8, 0, 8)
	t.Logf("geode_hash=0x%016x", optR604ChunkHash(geodeChunk, -16, 16))

	dcRaw := json.RawMessage(`{"floor_to_ceiling_search_range":12,"height":{"type":"minecraft:uniform","min_inclusive":3,"max_inclusive":6},"radius":{"type":"minecraft:uniform","min_inclusive":2,"max_inclusive":5},"max_stalagmite_stalactite_height_diff":1,"height_deviation":3,"dripstone_block_layer_thickness":{"type":"minecraft:uniform","min_inclusive":2,"max_inclusive":4},"density":{"type":"minecraft:uniform","min_inclusive":0.3,"max_inclusive":0.7},"wetness":{"type":"minecraft:clamped_normal","mean":0.1,"deviation":0.3,"min_inclusive":0.1,"max_inclusive":0.9},"chance_of_dripstone_column_at_max_distance_from_center":0.1,"max_distance_from_edge_affecting_chance_of_dripstone_column":3,"max_distance_from_center_affecting_height_bias":8}`)
	dcChunk := makeOptR604DripstoneChunk(20, 24, 36, 40)
	r.placeDripstoneClusterWithConfig(dcChunk, newLegacyRandom(99), parseDripstoneClusterConfiguration(dcRaw), 8, 30, 8)
	t.Logf("dripstone_cluster_hash=0x%016x", optR604ChunkHash(dcChunk, 18, 42))

	scRaw := json.RawMessage(`{"charge_count":10,"amount_per_charge":32,"spread_attempts":64,"spread_rounds":1,"growth_rounds":0,"catalyst_chance":0.5,"extra_rare_growths":{"type":"minecraft:uniform","min_inclusive":1,"max_inclusive":3}}`)
	scCfg, _ := parseSculkPatchConfiguration(scRaw)
	scChunk := makeOptR604StoneChunk(30, 39)
	r.placeSculkPatchWithConfig(scChunk, nil, newLegacyRandom(55), scCfg, 8, 40, 8)
	t.Logf("sculk_hash=0x%016x", optR604ChunkHash(scChunk, 25, 45))

	coralChunk := makeOptR604CoralChunk()
	r.placeCoral(coralChunk, newLegacyRandom(1), "minecraft:coral_mushroom", 8, 61, 8)
	t.Logf("coral_hash=0x%016x", optR604ChunkHash(coralChunk, 60, 66))

	ldChunk := makeOptR604DripstoneChunk(10, 14, 44, 48)
	r.placeLargeDripstoneWithConfig(ldChunk, ldChunk, nil, newLegacyRandom(77), parseLargeDripstoneConfiguration(nil), 8, 28, 8)
	t.Logf("large_dripstone_hash=0x%016x", optR604ChunkHash(ldChunk, 8, 50))

	rsRaw := json.RawMessage(`{"root_radius":3,"root_placement_attempts":20,"root_column_max_height":40,"root_state_provider":{"type":"minecraft:simple_state_provider","state":{"Name":"minecraft:rooted_dirt"}},"root_replaceable":"#minecraft:azalea_root_replaceable","hanging_root_radius":3,"hanging_root_placement_attempts":20,"hanging_roots_vertical_span":2,"hanging_root_state_provider":{"type":"minecraft:simple_state_provider","state":{"Name":"minecraft:hanging_roots"}},"required_vertical_space_for_tree":3}`)
	rsChunk := makeOptR604StoneChunk(50, 69)
	r.placeRootSystem(rsChunk, newLegacyRandom(2024), rsRaw, 8, 70, 8)
	t.Logf("root_system_hash=0x%016x", optR604ChunkHash(rsChunk, 48, 72))
}
