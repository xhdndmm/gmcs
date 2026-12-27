//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
	"sort"
	"strings"
	"testing"
)

// TestPlacedFeatureMatrixExecutesAllReferenced 逐个执行所有被群系引用的
// placed_feature，确认每个条目都能在匹配地形的固定区块上真正写入方块。
// 家族 golden 只覆盖每个 configured_feature 家族的一个代表，这里补的是
// placed 层（placement modifier、嵌套 featureRef、群系变体）的逐项矩阵。
func TestPlacedFeatureMatrixExecutesAllReferenced(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	names := auditReferencedPlacedFeatures(router.features)
	if len(names) != 204 {
		t.Fatalf("referenced placed_feature count = %d, want 204", len(names))
	}
	var failures []string
	for _, name := range names {
		placed, ok := router.features.placed[name]
		if !ok {
			failures = append(failures, fmt.Sprintf("%s: missing parsed placed_feature", name))
			continue
		}
		family := placed.kind
		if placed.extra != nil {
			family = placed.extra.kind
		}
		written := 0
		for attempt := 0; attempt < 16 && written == 0; attempt++ {
			chunk, position := preparePlacedMatrixChunk(t, router, name, family, placed, attempt)
			var writes []featureWrite
			chunk.capture = &writes
			featureWorld := router.newFeatureWorld(chunk)
			seed := int64(0x51F70A00 + attempt*0x9E3779B9 + len(name))
			router.placePlacedFeatureAt(chunk, featureWorld, newLegacyRandom(seed), placed, position)
			written = len(writes)
		}
		if written == 0 {
			failures = append(failures, fmt.Sprintf("%s (family=%s kind=%q): no block writes", name, family, placed.kind))
		}
	}
	sort.Strings(failures)
	if len(failures) > 0 {
		t.Fatalf("%d placed_feature 未产生写入：\n%s", len(failures), strings.Join(failures, "\n"))
	}
}

// preparePlacedMatrixChunk 在家族基准地形上按 placed_feature 的特定放置条件
// 调整最小地块（沙地仙人掌、含水甘蔗、下界矿脉、泉水封闭面等）。
// TestNoiseProviderStateProviders 验证 1.21.11 flower_flower_forest /
// flower_meadow 使用的 noise_provider 与 dual_noise_provider 配置可解析、
// 按坐标确定性采样且不会退化成空气。
func TestNoiseProviderStateProviders(t *testing.T) {
	cases := []string{
		`{"type":"minecraft:noise_provider","noise":{"firstOctave":0,"amplitudes":[1.0]},"scale":0.020833334,"seed":2345,"states":[{"Name":"minecraft:dandelion"},{"Name":"minecraft:poppy"}]}`,
		`{"type":"minecraft:dual_noise_provider","variety":[1,3],"slow_noise":{"firstOctave":-10,"amplitudes":[1.0]},"slow_scale":1.0,"noise":{"firstOctave":0,"amplitudes":[1.0]},"scale":1.0,"seed":2345,"states":[{"Name":"minecraft:tall_grass"},{"Name":"minecraft:allium"},{"Name":"minecraft:poppy"}]}`,
	}
	for i, raw := range cases {
		provider, err := parseStateProvider([]byte(raw))
		if err != nil {
			t.Fatalf("case %d parse: %v", i, err)
		}
		if len(provider.entries) != 2 && len(provider.entries) != 3 {
			t.Fatalf("case %d entries = %d", i, len(provider.entries))
		}
		first := provider.sampleAt(newLegacyRandom(1), 8, 65, 8)
		if first.Name == "" || first.Name == "minecraft:air" {
			t.Fatalf("case %d sampled air", i)
		}
		second := provider.sampleAt(newLegacyRandom(1), 8, 65, 8)
		if first.Name != second.Name {
			t.Fatalf("case %d sampleAt must be deterministic by position: %v vs %v", i, first, second)
		}
	}
}

func preparePlacedMatrixChunk(t *testing.T, r *Router, name, family string, placed placedFeature, attempt int) (*GeneratedChunk, featurePosition) {
	t.Helper()
	chunk, position := prepareFeatureFamilyChunk(t, r, family)
	fill := func(x, z, from, to int, block SurfaceBlock) {
		for y := from; y <= to; y++ {
			chunk.SetBlock(x, y, z, block)
		}
	}
	air := SurfaceBlock{Name: "minecraft:air"}
	stone := SurfaceBlock{Name: "minecraft:stone"}
	netherrack := SurfaceBlock{Name: "minecraft:netherrack"}
	sand := SurfaceBlock{Name: "minecraft:sand"}
	water := SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}}
	fillBase := func(from, to int, block SurfaceBlock) {
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, from, to, block)
			}
		}
	}
	switch {
	case name == "minecraft:patch_waterlily":
		fillBase(chunk.MinY, 64, water)
		fillBase(65, 75, air)
		position.y = 65
	case strings.Contains(name, "mushroom"):
		fillBase(chunk.MinY, 64, SurfaceBlock{Name: "minecraft:grass_block"})
		fillBase(65, 75, air)
		fillBase(76, 76, stone)
		position.y = 65
	case strings.HasPrefix(name, "minecraft:patch_cactus"):
		fillBase(chunk.MinY, 64, sand)
		fillBase(65, 75, air)
		position.y = 65
	case name == "minecraft:patch_fire" || name == "minecraft:patch_soul_fire":
		base := netherrack
		if name == "minecraft:patch_soul_fire" {
			base = SurfaceBlock{Name: "minecraft:soul_soil"}
		}
		fillBase(chunk.MinY, 64, base)
		fillBase(65, 75, air)
		position.y = 65
	case strings.HasPrefix(name, "minecraft:patch_sugar_cane"):
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				block := sand
				if (x+z)%2 != 0 {
					block = water
				}
				fill(x, z, chunk.MinY, 63, stone)
				chunk.SetBlock(x, 64, z, block)
				fill(x, z, 65, 75, air)
			}
		}
		position.y = 65
	case strings.HasPrefix(name, "minecraft:ore_") && strings.Contains(name, "nether") ||
		name == "minecraft:ore_blackstone" || name == "minecraft:ore_gold_deltas" ||
		name == "minecraft:ore_quartz_deltas" || name == "minecraft:ore_magma" ||
		name == "minecraft:ore_soul_sand":
		fillBase(chunk.MinY, 78, netherrack)
		position.y = 65
	case name == "minecraft:delta":
		fillBase(chunk.MinY, 64, netherrack)
		fillBase(65, 78, air)
		fillBase(79, 79, netherrack)
		position.y = 64
	case name == "minecraft:warped_fungi":
		fillBase(chunk.MinY, 63, netherrack)
		fillBase(64, 64, SurfaceBlock{Name: "minecraft:warped_nylium"})
		fillBase(65, 78, air)
		position.y = 65
	case strings.HasPrefix(name, "minecraft:spring_"):
		base := stone
		if name == "minecraft:spring_delta" || strings.HasPrefix(name, "minecraft:spring_closed") || name == "minecraft:spring_open" {
			base = netherrack
		}
		if name == "minecraft:spring_lava_frozen" {
			base = SurfaceBlock{Name: "minecraft:packed_ice"}
		}
		fillBase(chunk.MinY, 78, base)
		chunk.SetBlock(position.x, 65, position.z, air)
		// 覆盖 closed(全岩) / open(四面 4 rock + 1 hole) 与不同洞口方向。
		switch attempt % 4 {
		case 1:
			chunk.SetBlock(position.x-1, 65, position.z, air)
		case 2:
			chunk.SetBlock(position.x, 64, position.z, air)
		case 3:
			chunk.SetBlock(position.x, 66, position.z, air)
		}
		position.y = 65
	case strings.HasPrefix(name, "minecraft:pointed_dripstone"):
		fillBase(chunk.MinY, 64, stone)
		fillBase(65, 69, air)
		fillBase(70, 70, SurfaceBlock{Name: "minecraft:dripstone_block"})
		position.y = 65
	case name == "minecraft:warm_ocean_vegetation":
		fillBase(chunk.MinY, 63, stone)
		fillBase(64, 64, sand)
		fillBase(65, 70, water)
		fillBase(71, 75, air)
		position.y = 65
	case name == "minecraft:trees_grove":
		fillBase(chunk.MinY, 63, stone)
		fillBase(64, 64, SurfaceBlock{Name: "minecraft:snow_block"})
		fillBase(65, 75, air)
		position.y = 65
	case name == "minecraft:end_spike":
		spikes := endSpikesForSeed(r.seed)
		if len(spikes) > 0 {
			spike := spikes[0]
			cx, cz := spike.centerX>>4, spike.centerZ>>4
			chunk = NewGeneratedChunk(cx, cz, r.setting.MinY, r.setting.Height)
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
					for y := chunk.MinY; y <= 64; y++ {
						chunk.SetBlock(x, y, z, SurfaceBlock{Name: "minecraft:end_stone"})
					}
				}
			}
			position = featurePosition{x: spike.centerX, y: 65, z: spike.centerZ}
		}
	}
	return chunk, position
}
