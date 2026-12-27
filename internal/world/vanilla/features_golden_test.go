//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"testing"
)

// featureFamilyGolden 是地物家族 golden 测试文件。每个运行时地物家族
// （configured_feature type）至少选一个代表地物，在固定地形、固定种子与
// 固定位置上执行，记录所有写入方块的坐标/状态摘要。
//
// 它不是与原版逐方块对拍，而是防止家族运行时回退的基准；官方逐方块参考
// 残差仍由 tools/vancmp 与 docs 中的世界生成审计单独跟踪。
const featureFamilyGoldenPath = "testdata/feature_family_golden.txt"

type featureFamilyCase struct {
	family string
	name   string
	placed placedFeature
}

type featureFamilyResult struct {
	count  int
	digest string
}

func collectFeatureFamilies(r *Router) []featureFamilyCase {
	selected := make(map[string]featureFamilyCase)
	for name, placed := range r.features.placed {
		if !placed.hasRuntime() {
			continue
		}
		family := placed.kind
		if placed.extra != nil {
			family = placed.extra.kind
		}
		current, exists := selected[family]
		if !exists || name < current.name {
			selected[family] = featureFamilyCase{family: family, name: name, placed: placed}
		}
	}
	result := make([]featureFamilyCase, 0, len(selected))
	for _, entry := range selected {
		result = append(result, entry)
	}
	sort.Slice(result, func(i, j int) bool { return result[i].family < result[j].family })
	return result
}

func featureFamilyIsNether(family string) bool {
	switch family {
	case "minecraft:basalt_columns", "minecraft:basalt_pillar", "minecraft:delta_feature",
		"minecraft:glowstone_blob", "minecraft:nether_forest_vegetation",
		"minecraft:netherrack_replace_blobs", "minecraft:twisting_vines",
		"minecraft:weeping_vines", "minecraft:spring_feature":
		return true
	}
	return false
}

func featureFamilyIsEnd(family string) bool {
	switch family {
	case "minecraft:end_gateway", "minecraft:end_island", "minecraft:end_platform",
		"minecraft:end_spike", "minecraft:chorus_plant":
		return true
	}
	return false
}

func featureFamilyIsWater(family string) bool {
	switch family {
	case "minecraft:kelp", "minecraft:seagrass", "minecraft:sea_pickle",
		"minecraft:underwater_magma", "minecraft:blue_ice", "minecraft:iceberg",
		"minecraft:freeze_top_layer":
		return true
	}
	return false
}

func featureFamilyIsUnderground(family string) bool {
	switch family {
	case "minecraft:ore", "minecraft:scattered_ore", "minecraft:geode",
		"minecraft:sculk_patch", "minecraft:dripstone_cluster", "minecraft:large_dripstone",
		"minecraft:monster_room", "minecraft:fossil":
		return true
	}
	return false
}

// featureFamilyColdChunk 找一个有降水的寒冷群系，供 freeze_top_layer 使用。
func featureFamilyColdChunk(t *testing.T, r *Router) (int, int) {
	t.Helper()
	biomes, err := r.Biomes()
	if err != nil {
		t.Fatal(err)
	}
	for x := 0; x < 8192; x += 16 {
		for z := 0; z < 8192; z += 16 {
			name := biomes.BiomeAtBlock(x, 64, z)
			climate := biomes.Climate(name)
			if climate.hasPrecipitation && climate.temperature < 0.15 {
				return x >> 4, z >> 4
			}
		}
	}
	return 0, 0
}

// prepareFeatureFamilyChunk 构造与家族匹配的最小固定地形。
func prepareFeatureFamilyChunk(t *testing.T, r *Router, family string) (*GeneratedChunk, featurePosition) {
	t.Helper()
	chunkX, chunkZ := 0, 0
	if family == "minecraft:freeze_top_layer" {
		chunkX, chunkZ = featureFamilyColdChunk(t, r)
	}
	chunk := NewGeneratedChunk(chunkX, chunkZ, r.setting.MinY, r.setting.Height)
	fill := func(x, z, from, to int, block SurfaceBlock) {
		for y := from; y <= to; y++ {
			chunk.SetBlock(x, y, z, block)
		}
	}
	stone := SurfaceBlock{Name: "minecraft:stone"}
	air := SurfaceBlock{Name: "minecraft:air"}
	netherrack := SurfaceBlock{Name: "minecraft:netherrack"}
	endStone := SurfaceBlock{Name: "minecraft:end_stone"}
	for x := chunk.MinX; x < chunk.MinX+16; x++ {
		for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
			fill(x, z, chunk.MinY, 63, stone)
			chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:grass_block"})
			fill(x, z, 65, 70, air)
		}
	}
	origin := featurePosition{x: 8, y: 65, z: 8}

	switch {
	case featureFamilyIsNether(family):
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, chunk.MinY, 64, netherrack)
				fill(x, z, 65, 78, air)
				chunk.SetBlock(x, 79, z, netherrack)
			}
		}
		if family == "minecraft:basalt_pillar" || family == "minecraft:glowstone_blob" || family == "minecraft:weeping_vines" {
			// 玄武岩柱、萤石团和垂泪藤都依赖上方天花板支撑并向下生长。
			origin.y = 78
		}
		if family == "minecraft:spring_feature" {
			// 封闭岩浆泉要求五个相邻面都是有效岩石、且没有空洞。
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
					fill(x, z, 65, 78, netherrack)
				}
			}
			chunk.SetBlock(origin.x, origin.y, origin.z, air)
		}
		if family == "minecraft:huge_fungus" || family == "minecraft:nether_forest_vegetation" {
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
					chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:crimson_nylium"})
					fill(x, z, 65, 78, air)
				}
			}
		}
	case featureFamilyIsEnd(family):
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, chunk.MinY, 64, endStone)
				fill(x, z, 65, 80, air)
			}
		}
	case featureFamilyIsWater(family):
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, 64, 64, SurfaceBlock{Name: "minecraft:sand"})
				if family == "minecraft:freeze_top_layer" {
					// 水面必须是空气上方的水源方块，MOTION_BLOCKING 才能看到水面。
					fill(x, z, 65, 69, SurfaceBlock{Name: "minecraft:water", Properties: map[string]string{"level": "0"}})
					fill(x, z, 70, 75, air)
				} else {
					fill(x, z, 65, 70, SurfaceBlock{Name: "minecraft:water"})
					fill(x, z, 71, 75, air)
				}
			}
		}
		origin.y = 65
	case featureFamilyIsUnderground(family):
		switch family {
		case "minecraft:dripstone_cluster", "minecraft:large_dripstone":
			// 石洞：地板 60、空气 61..68、天花板 69。
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
					fill(x, z, chunk.MinY, 60, stone)
					fill(x, z, 61, 68, air)
					fill(x, z, 69, 69, stone)
				}
			}
			origin.y = 64
		case "minecraft:monster_room":
			// 只挖 3×3 房间与左侧一个入口，保证生成器统计到 1–5 个开口。
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
					fill(x, z, chunk.MinY, 63, stone)
					fill(x, z, 64, 67, stone)
					fill(x, z, 68, 68, stone)
				}
			}
			for y := 64; y <= 67; y++ {
				for x := 7; x <= 9; x++ {
					for z := 7; z <= 9; z++ {
						chunk.SetBlock(x, y, z, air)
					}
				}
			}
			for y := 64; y <= 65; y++ {
				chunk.SetBlock(4, y, 8, air)
				chunk.SetBlock(5, y, 8, air)
			}
			origin.y = 64
		case "minecraft:sculk_patch":
			// 深板岩洞穴，起点放一块 sculk 作为扩散源。
			for x := chunk.MinX; x < chunk.MinX+16; x++ {
				for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
					fill(x, z, chunk.MinY, 60, SurfaceBlock{Name: "minecraft:deepslate"})
					fill(x, z, 61, 68, air)
					fill(x, z, 69, 69, SurfaceBlock{Name: "minecraft:deepslate"})
				}
			}
			origin.y = 64
			chunk.SetBlock(origin.x, origin.y, origin.z, SurfaceBlock{Name: "minecraft:sculk"})
		default:
			// 矿石/化石：实心石头，起点位于地下。
			origin.y = 20
			if family == "minecraft:scattered_ore" {
				for x := chunk.MinX; x < chunk.MinX+16; x++ {
					for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
						fill(x, z, chunk.MinY, 63, netherrack)
					}
				}
			}
		}
	case family == "minecraft:block_column":
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, 65, 77, air)
				chunk.SetBlock(x, 78, z, stone)
			}
		}
		origin.y = 77
	case family == "minecraft:vines":
		// VinesFeature can attach to a ceiling or a wall.
		chunk.SetBlock(origin.x, origin.y+1, origin.z, stone)
	case family == "minecraft:disk":
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:dirt"})
			}
		}
		origin.y = 64
	case family == "minecraft:huge_fungus", family == "minecraft:nether_forest_vegetation":
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				chunk.SetBlock(x, 64, z, SurfaceBlock{Name: "minecraft:crimson_nylium"})
				fill(x, z, 65, 78, air)
			}
		}
	case family == "minecraft:multiface_growth":
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, 65, 70, air)
			}
		}
		for y := 65; y <= 70; y++ {
			chunk.SetBlock(7, y, 8, stone)
			chunk.SetBlock(9, y, 8, stone)
		}
		chunk.SetBlock(8, 70, 8, stone)
		chunk.SetBlock(8, 64, 8, stone)
	case family == "minecraft:vegetation_patch":
		// 洞顶必须落在 vertical_range（5）之内，否则官方 VegetationPatchFeature
		// 的垂直扫描到不了支撑面（isEmptyBlock(cursor) 为 false）而不放置任何
		// 方块——这不是“有交互”的基准。
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, 65, 68, air)
				chunk.SetBlock(x, 69, z, stone)
			}
		}
		origin.y = 65
	case family == "minecraft:random_patch":
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				chunk.SetBlock(x, 76, z, stone)
			}
		}
	case family == "minecraft:freeze_top_layer":
		origin.y = 65
	case family == "minecraft:lake":
		// LakeFeature 固定从原点偏移 (ix,iy,iz)，ix/iz 覆盖 0..15；把原点
		// 放在区块最小角，整个 shape 与外壳都落在源区块内，测试不依赖邻区地形。
		// 外壳校验要求 shape 周围是实心方块，因此把 65..75 填成石头。
		for x := chunk.MinX; x < chunk.MinX+16; x++ {
			for z := chunk.MinZ; z < chunk.MinZ+16; z++ {
				fill(x, z, 65, 75, stone)
			}
		}
		origin.x = chunk.MinX
		origin.z = chunk.MinZ
		origin.y = 68
	}
	return chunk, origin
}

func runFeatureFamilyGolden(t *testing.T, r *Router, entry featureFamilyCase) featureFamilyResult {
	captured := map[[3]int]SurfaceBlock{}
	// 少数地物（洞穴藤蔓、水下岩浆等）的配置在单个随机种子下可能不写入；
	// 依次尝试固定种子偏移，取第一个真正产生写入的结果，保证基准不是空操作。
	for attempt := 0; attempt < 32; attempt++ {
		candidate, position := prepareFeatureFamilyChunk(t, r, entry.family)
		writes := make([]featureWrite, 0, 128)
		candidate.capture = &writes
		world := r.newFeatureWorld(candidate)
		seedBase := int64(0x5EED0000 + len(entry.family))
		if entry.family == "minecraft:scattered_ore" {
			// scattered_ore 的首个随机数是 nextInt(size+1)，相邻种子高位相同会
			// 连续抽到 0；用黄金比例步长扩展尝试种子，覆盖非零写入分支。
			seedBase += int64(attempt) * 0x9E3779B9
		} else {
			seedBase += int64(attempt)
		}
		random := newLegacyRandom(seedBase)
		r.placePlacedFeatureAt(candidate, world, random, entry.placed, position)
		clear(captured)
		for _, write := range writes {
			captured[[3]int{write.x, write.y, write.z}] = write.block
		}
		if len(captured) > 0 {
			break
		}
	}

	keys := make([][3]int, 0, len(captured))
	for pos := range captured {
		keys = append(keys, pos)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, b := keys[i], keys[j]
		if a[1] != b[1] {
			return a[1] < b[1]
		}
		if a[2] != b[2] {
			return a[2] < b[2]
		}
		return a[0] < b[0]
	})
	hash := sha256.New()
	for _, pos := range keys {
		block := captured[pos]
		props := make([]string, 0, len(block.Properties))
		for key := range block.Properties {
			props = append(props, key+"="+block.Properties[key])
		}
		sort.Strings(props)
		fmt.Fprintf(hash, "%d,%d,%d:%s:%s\n", pos[0], pos[1], pos[2], block.Name, strings.Join(props, ","))
	}
	return featureFamilyResult{count: len(keys), digest: hex.EncodeToString(hash.Sum(nil))}
}

func loadFeatureFamilyGolden(t *testing.T) map[string]featureFamilyResult {
	t.Helper()
	raw, err := os.ReadFile(featureFamilyGoldenPath)
	if err != nil {
		t.Fatal(err)
	}
	result := make(map[string]featureFamilyResult)
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.TrimSpace(line) == "" || strings.HasPrefix(line, "#") {
			continue
		}
		parts := strings.Split(line, "|")
		if len(parts) != 3 {
			t.Fatalf("invalid feature golden line: %q", line)
		}
		count, err := strconv.Atoi(parts[1])
		if err != nil {
			t.Fatalf("invalid feature golden count: %q", line)
		}
		result[strings.TrimSpace(parts[0])] = featureFamilyResult{count: count, digest: strings.TrimSuffix(parts[2], "\r")}
	}
	return result
}

// TestFeatureFamilyGolden 覆盖每个已接入的地物家族；设置
// UPDATE_FEATURE_GOLDEN=1 可重新生成基准（仅用于有意的实现变更）。
func TestFeatureFamilyGolden(t *testing.T) {
	data, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	router, err := NewRouter(data, "minecraft:overworld", 4321)
	if err != nil {
		t.Fatal(err)
	}
	cases := collectFeatureFamilies(router)
	if len(cases) < 40 {
		t.Fatalf("地物家族数量 = %d，运行时覆盖可能不完整", len(cases))
	}
	update := os.Getenv("UPDATE_FEATURE_GOLDEN") == "1"
	var golden map[string]featureFamilyResult
	if !update {
		golden = loadFeatureFamilyGolden(t)
	}
	var output strings.Builder
	output.WriteString("# feature family golden: family|written blocks|sha256\n")
	output.WriteString("# 固定地形/种子/位置，仅记录地物写入方块；UPDATE_FEATURE_GOLDEN=1 可更新。\n")
	for _, entry := range cases {
		result := runFeatureFamilyGolden(t, router, entry)
		if update {
			fmt.Fprintf(&output, "%s|%d|%s\n", entry.family, result.count, result.digest)
			continue
		}
		expected, ok := golden[entry.family]
		if !ok {
			t.Fatalf("缺少地物家族基准 %s（代表 %s）", entry.family, entry.name)
		}
		if result.count != expected.count || result.digest != expected.digest {
			t.Fatalf("%s（%s）写入 %d 个方块，摘要 %s；基准为 %d，%s",
				entry.family, entry.name, result.count, result.digest, expected.count, expected.digest)
		}
	}
	if update {
		if err := os.WriteFile(featureFamilyGoldenPath, []byte(output.String()), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}
