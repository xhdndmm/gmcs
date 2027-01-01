//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// vancmp 读取官方服务端生成的区域文件（Anvil），与 gmcs 的原版生成器
// 逐方块对比。配合"纯地形"数据包（清空群系地物与雕刻器、关闭矿脉）使用，
// 这样官方区块只包含 密度 + 含水层 + 表面规则 的结果。
//
// 用法：
//
//	go run ./tools/vancmp -mca /tmp/mcserver/Mojang-1.21.11/terrain/region/r.0.0.mca -seed 4321
package main

import (
	"bufio"
	"bytes"
	"cmp"
	"compress/gzip"
	"compress/zlib"
	"encoding/binary"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/world/vanilla"
)

func dimensionSetting(name string) string {
	switch strings.ToLower(strings.TrimPrefix(name, "minecraft:")) {
	case "nether", "the_nether":
		return "minecraft:nether"
	case "end", "the_end":
		return "minecraft:end"
	default:
		return "minecraft:overworld"
	}
}

func main() {
	mca := flag.String("mca", "", "区域文件路径")
	seed := flag.Int64("seed", 4321, "世界种子")
	dimension := flag.String("dimension", "overworld", "维度：overworld/nether/end")
	limit := flag.Int("limit", 3, "最多对比多少个区块")
	names := flag.Bool("names", false, "只打印区块的方块名统计（不做对比）")
	nameLimit := flag.Int("top", 12, "-names 模式打印多少种方块")
	hist := flag.Bool("hist", false, "打印按 Y 的差异直方图")
	gridNode := flag.String("grid", "", "打印某个密度函数在网格上的取值")
	gridX := flag.Int("gx", 0, "网格起点 x")
	gridZ := flag.Int("gz", 0, "网格起点 z")
	gridY := flag.Int("gy", 64, "网格所在 y")
	dumpNode := flag.String("dump", "", "打印某个密度函数的 JSON 定义")
	listNodes := flag.Bool("list", false, "列出所有密度函数名")
	pairY := flag.Int("pair", -1000, "打印某个 y 的官方/gmcs 符号对照")
	shiftDX := flag.Int("dx", 0, "对比时 gmcs 的 x 偏移")
	shiftDY := flag.Int("dy", 0, "对比时 gmcs 的 y 偏移")
	shiftDZ := flag.Int("dz", 0, "对比时 gmcs 的 z 偏移")
	swapXZ := flag.Bool("swapxz", false, "对比时交换 gmcs 的 x/z")
	export := flag.String("export", "", "导出官方密度符号位图到该路径（配合 -density）")
	density := flag.Bool("density", false, "对比密度符号（配合密度探针世界）")
	flag.StringVar(&densityNode, "density-node", "", "把 final_density 替换成给定的 JSON 表达式")
	column := flag.String("col", "", "打印单个方块列（x,z）的官方与 gmcs 对比")
	aquifers := flag.Bool("aquifers", true, "对比时是否启用含水层（false 表示单独验证密度函数）")
	carvers := flag.Bool("carvers", true, "对比时是否运行雕刻器（false 用于验证密度/含水层/表面规则）")
	features := flag.Bool("features", true, "对比时是否运行群系地物")
	structures := flag.Bool("structures", true, "对比时是否运行结构")
	beard := flag.Bool("beard", true, "结构是否应用 Beardifier 密度偏移")
	featureFilter := flag.String("feature-filter", "", "只执行名称包含该子串的群系地物（空表示全部）")
	featureExact := flag.Bool("feature-exact", false, "把 -feature-filter 当作精确地物名（可带 minecraft: 前缀）")
	oreVeins := flag.Bool("ore-veins", true, "是否启用原版矿脉（ore_veins_enabled）")
	regionFeatures := flag.Bool("region-features", true, "是否合并 3×3 邻域地物写入")
	dumpBlock := flag.String("dumpblock", "", "打印指定方块在官方与生成结果中的前若干坐标")
	onlyCarver := flag.String("only-carver", "", "只保留指定雕刻器（用于逐类对比）")
	diffOut := flag.String("diff-out", "", "把逐方块差异写入该文件（x y z 官方 gmcs）")
	baseMCA := flag.String("base-mca", "", "纯地形参考区域文件；只统计基础地形与 gmcs 一致的位置（用于隔离地物残差）")
	leafDistance := flag.Bool("leaf-distance", false, "compare leaf distance for matching leaf block names")
	leafDistanceOut := flag.String("leaf-distance-out", "", "write mismatched leaf coordinates and official/gmcs distance values")
	onlyBlock := flag.String("only-block", "", "只比较指定方块名（逗号分隔，如 minecraft:tuff），用于隔离单个地物")
	featureIndexOffset := flag.Int("feature-index-offset", 0, "诊断：给 setFeatureSeed 的 feature index 加偏移")
	overrideFeature := flag.String("override-feature", "", "诊断：覆盖指定的 placed_feature")
	overrideCount := flag.Int("override-count", -1, "诊断：把 override-feature 的第一个 count modifier 改为该值")
	overrideConfigured := flag.String("override-configured", "", "诊断：用该 JSON 文件覆盖 override-feature 的 configured_feature")
	halo := flag.Int("halo", 0, "生成目标区块前预生成多少圈邻区块（模拟官方 WorldGenRegion 边界）")
	biomeAt := flag.String("biome-at", "", "诊断：比较指定方块坐标 x,y,z 的官方/gmcs 群系")
	blockOut := flag.String("block-out", "", "把 -only-block 选中方块的全部坐标写入该文件（official/gmcs 前缀）")
	cxMin := flag.Int("cx-min", -1<<30, "只对比区块 x >= 该值的区块")
	cxMax := flag.Int("cx-max", 1<<30, "只对比区块 x <= 该值的区块")
	czMin := flag.Int("cz-min", -1<<30, "只对比区块 z >= 该值的区块")
	czMax := flag.Int("cz-max", 1<<30, "只对比区块 z <= 该值的区块")
	flag.Parse()
	if *mca == "" && *dumpNode == "" && !*listNodes && *gridNode == "" {
		fmt.Fprintln(os.Stderr, "缺少 -mca 参数")
		os.Exit(2)
	}

	if *dumpNode != "" || *listNodes {
		data, err := vanilla.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "加载世界生成数据失败: %v\n", err)
			os.Exit(1)
		}
		if *listNodes {
			names := make([]string, 0, len(data.Functions))
			for name := range data.Functions {
				names = append(names, name)
			}
			slices.Sort(names)
			for _, name := range names {
				fmt.Println(name)
			}
			return
		}
		raw, ok := data.Functions[*dumpNode]
		if !ok {
			fmt.Fprintf(os.Stderr, "%s: 不存在\n", *dumpNode)
			os.Exit(1)
		}
		var pretty any
		if err := json.Unmarshal(raw, &pretty); err != nil {
			fmt.Fprintf(os.Stderr, "解析失败: %v\n", err)
			os.Exit(1)
		}
		out, err := json.MarshalIndent(pretty, "", " ")
		if err != nil {
			fmt.Fprintf(os.Stderr, "格式化失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(string(out))
		return
	}

	if *gridNode != "" {
		data, err := vanilla.Load()
		if err != nil {
			fmt.Fprintf(os.Stderr, "加载世界生成数据失败: %v\n", err)
			os.Exit(1)
		}
		router, err := vanilla.NewRouter(data, dimensionSetting(*dimension), *seed)
		if err != nil {
			fmt.Fprintf(os.Stderr, "构造路由表失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("节点 %s 在 y=%d 的取值网格：\n", *gridNode, *gridY)
		var line strings.Builder
		line.Grow(16 * 9)
		for z := *gridZ; z < *gridZ+16; z++ {
			line.Reset()
			for x := *gridX; x < *gridX+16; x++ {
				value, err := router.EvaluateNamed(*gridNode, vanilla.Context{X: x, Y: *gridY, Z: z})
				if err != nil {
					fmt.Fprintf(os.Stderr, "%v\n", err)
					os.Exit(1)
				}
				fmt.Fprintf(&line, "%9.4f", value)
			}
			fmt.Println(line.String())
		}
		return
	}

	officialMinY, officialHeight := dimensionBounds(*dimension)
	var referenceLeafDistances map[chunkPos][]byte
	if *leafDistance || *leafDistanceOut != "" {
		referenceLeafDistances = make(map[chunkPos][]byte)
	}
	region, statuses, err := readRegion(*mca, officialMinY, officialHeight, *cxMin, *cxMax, *czMin, *czMax, referenceLeafDistances)
	if err != nil {
		fmt.Fprintf(os.Stderr, "读取区域文件失败: %v\n", err)
		os.Exit(1)
	}
	var baseRegion map[chunkPos][]string
	if *baseMCA != "" {
		baseRegion, _, err = readRegion(*baseMCA, officialMinY, officialHeight, *cxMin, *cxMax, *czMin, *czMax, nil)
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取基础地形参考区域失败: %v\n", err)
			os.Exit(1)
		}
	}
	if len(region) == 0 {
		fmt.Fprintln(os.Stderr, "区域文件里没有区块")
		os.Exit(1)
	}
	positions := make([]chunkPos, 0, len(region))
	for pos := range region {
		if pos.x < *cxMin || pos.x > *cxMax || pos.z < *czMin || pos.z > *czMax {
			continue
		}
		positions = append(positions, pos)
	}
	slices.SortFunc(positions, func(a, b chunkPos) int {
		if c := cmp.Compare(a.z, b.z); c != 0 {
			return c
		}
		return cmp.Compare(a.x, b.x)
	})

	if *names {
		for _, pos := range positions {
			if !officialFull(statuses[pos]) {
				continue
			}
			counts := map[string]int{}
			for _, name := range region[pos] {
				counts[name]++
			}
			keys := make([]string, 0, len(counts))
			for name := range counts {
				keys = append(keys, name)
			}
			slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(counts[b], counts[a]) })
			fmt.Printf("chunk (%d,%d) blocks=%d\n", pos.x, pos.z, len(region[pos]))
			for i, name := range keys {
				if i >= *nameLimit {
					fmt.Printf("   ... 共 %d 种\n", len(keys))
					break
				}
				fmt.Printf("   %-40s %d\n", name, counts[name])
			}
		}
		return
	}

	data, err := vanilla.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "加载世界生成数据失败: %v\n", err)
		os.Exit(1)
	}
	if *density {
		if err := applyDensityProbe(data, dimensionSetting(*dimension)); err != nil {
			fmt.Fprintf(os.Stderr, "构造密度探针设置失败: %v\n", err)
			os.Exit(1)
		}
	}
	if !*carvers {
		data.BiomeCarvers = nil
	} else if *onlyCarver != "" {
		allowed := map[string]bool{}
		for _, part := range strings.Split(*onlyCarver, ",") {
			allowed[strings.TrimPrefix(strings.TrimSpace(part), "minecraft:")] = true
		}
		keep := map[string]json.RawMessage{}
		for biome, raw := range data.BiomeCarvers {
			var names []string
			if err := json.Unmarshal(raw, &names); err != nil {
				continue
			}
			filtered := make([]string, 0, len(names))
			for _, name := range names {
				if allowed[strings.TrimPrefix(name, "minecraft:")] {
					filtered = append(filtered, name)
				}
			}
			encoded, err := json.Marshal(filtered)
			if err != nil {
				fmt.Fprintf(os.Stderr, "编码群系雕刻器失败: %v\n", err)
				os.Exit(1)
			}
			keep[biome] = encoded
		}
		data.BiomeCarvers = keep
	}
	if !*aquifers {
		if err := overrideAquifers(data); err != nil {
			fmt.Fprintf(os.Stderr, "关闭含水层失败: %v\n", err)
			os.Exit(1)
		}
	}

	if !*oreVeins {
		var raw map[string]any
		if json.Unmarshal(data.NoiseSettings[dimensionSetting(*dimension)], &raw) == nil {
			raw["ore_veins_enabled"] = false
			if encoded, err := json.Marshal(raw); err == nil {
				data.NoiseSettings[dimensionSetting(*dimension)] = encoded
			}
		}
	}
	if *overrideFeature != "" {
		if *overrideCount >= 0 {
			for _, name := range strings.Split(*overrideFeature, ",") {
				name = strings.TrimSpace(name)
				if name == "" {
					continue
				}
				if err := overridePlacedFeatureCount(data, name, *overrideCount); err != nil {
					fmt.Fprintf(os.Stderr, "覆盖 placed_feature count 失败: %v\n", err)
					os.Exit(1)
				}
			}
		}
		if *overrideConfigured != "" {
			raw, err := os.ReadFile(*overrideConfigured)
			if err != nil {
				fmt.Fprintf(os.Stderr, "读取 configured_feature 覆盖文件失败: %v\n", err)
				os.Exit(1)
			}
			data.ConfiguredFeatures[qualifyFeatureName(*overrideFeature)] = raw
		}
	}
	router, err := vanilla.NewRouter(data, dimensionSetting(*dimension), *seed)
	if err != nil {
		fmt.Fprintf(os.Stderr, "构造路由表失败: %v\n", err)
		os.Exit(1)
	}
	router.SetFeaturesEnabled(*features)
	if *featureFilter != "" {
		needle := *featureFilter
		exact := *featureExact
		router.SetFeatureAllowFilter(func(name string) bool {
			if exact {
				for _, part := range strings.Split(needle, ",") {
					part = qualifyFeatureName(strings.TrimSpace(part))
					if name == part {
						return true
					}
				}
				return false
			}
			return strings.Contains(name, needle)
		})
	}
	router.SetFeatureIndexOffset(*featureIndexOffset)
	router.SetStructuresEnabled(*structures)
	router.SetBeardifierEnabled(*beard)
	router.SetRegionFeaturesEnabled(*regionFeatures)
	var baseRouter *vanilla.Router
	if baseRegion != nil {
		baseRouter, err = vanilla.NewRouter(data, dimensionSetting(*dimension), *seed)
		if err != nil {
			fmt.Fprintf(os.Stderr, "构造基础地形路由表失败: %v\n", err)
			os.Exit(1)
		}
		baseRouter.SetFeaturesEnabled(false)
		baseRouter.SetStructuresEnabled(false)
	}
	if *biomeAt != "" {
		var bx, by, bz int
		if _, err := fmt.Sscanf(*biomeAt, "%d,%d,%d", &bx, &by, &bz); err != nil {
			fmt.Fprintf(os.Stderr, "-biome-at 需要形如 x,y,z 的方块坐标: %v\n", err)
			os.Exit(2)
		}
		official, err := readRegionBiomeAt(*mca, bx, by, bz)
		if err != nil {
			fmt.Fprintf(os.Stderr, "读取官方群系失败: %v\n", err)
			os.Exit(1)
		}
		biomes, err := router.Biomes()
		if err != nil {
			fmt.Fprintf(os.Stderr, "构造群系源失败: %v\n", err)
			os.Exit(1)
		}
		fmt.Printf("官方=%s gmcs-raw=%s gmcs-fuzzy=%s\n",
			official, biomes.BiomeAtBlock(bx, by, bz), biomes.FuzzyBiomeAt(bx, by, bz))
		return
	}

	setting := router.Setting()
	const cellsPerLayer = 16 * 16
	// 诊断工具只需要处理正常维度高度；给体素数量设硬上限，既避免
	// `height*256` 溢出，也避免异常数据触发超大分配。
	const maxChunkVoxels = 16 * 16 * 4096
	if setting.Height <= 0 || setting.Height > maxChunkVoxels/cellsPerLayer {
		fmt.Fprintf(os.Stderr, "无效世界高度: %d\n", setting.Height)
		os.Exit(1)
	}
	blocksPerChunk := setting.Height * cellsPerLayer
	if blocksPerChunk <= 0 || blocksPerChunk > maxChunkVoxels {
		fmt.Fprintf(os.Stderr, "区块体素数量过大: %d\n", blocksPerChunk)
		os.Exit(1)
	}
	// 避免 `blocksPerChunk+7` 在极端输入下溢出；用除法余数计算位图长度。
	bitsLen := blocksPerChunk / 8
	if blocksPerChunk%8 != 0 {
		bitsLen++
	}
	if bitsLen <= 0 || bitsLen > maxChunkVoxels/8+1 {
		fmt.Fprintf(os.Stderr, "区块位图长度非法: %d\n", bitsLen)
		os.Exit(1)
	}

	if *density && *column == "" {
		total, bad := 0, 0
		perY := map[int]int{}
		compared := 0
		for _, pos := range positions {
			if !officialFull(statuses[pos]) {
				continue
			}
			if compared >= *limit {
				break
			}
			compared++
			official := region[pos]
			sampler := router.NewChunkSampler(pos.x, pos.z)
			badChunk := 0
			// 密度只在 noise_settings.height 内有定义；下界/末地区块虽然
			// 是 256 高，密度探针仍只应覆盖 0..127。
			for y := setting.MinY; y < setting.MinY+setting.Height; y++ {
				for z := 0; z < 16; z++ {
					for x := 0; x < 16; x++ {
						index := ((y - setting.MinY) * 256) + (z * 16) + x
						want := official[index] == "minecraft:stone"
						probeX, probeY, probeZ := pos.x*16+x, y, pos.z*16+z
						if *swapXZ {
							probeX, probeZ = probeZ, probeX
						}
						probeX += *shiftDX
						probeY += *shiftDY
						probeZ += *shiftDZ
						got := sampler.Density(probeX, probeY, probeZ) > 0
						total++
						if want != got {
							bad++
							badChunk++
							perY[y]++
						}
					}
				}
			}
			fmt.Printf("chunk (%d,%d): 密度符号不一致 %d / %d\n", pos.x, pos.z, badChunk, blocksPerChunk)
			if *export != "" && compared == 1 {
				bits := make([]byte, bitsLen)
				for y := setting.MinY; y < setting.MinY+setting.Height; y++ {
					for z := 0; z < 16; z++ {
						for x := 0; x < 16; x++ {
							index := ((y - setting.MinY) * 256) + (z * 16) + x
							if official[index] == "minecraft:stone" {
								bits[index/8] |= 1 << (index % 8)
							}
						}
					}
				}
				if err := writeGzip(*export, bits); err != nil {
					fmt.Fprintf(os.Stderr, "写导出文件失败: %v\n", err)
					os.Exit(1)
				}
				fmt.Printf("已导出官方密度符号到 %s（%d 字节）\n", *export, len(bits))
			}
			if compared == 1 && *pairY > -1000 {
				official := region[pos]
				sampler := router.NewChunkSampler(pos.x, pos.z)
				fmt.Printf("y=%d 官方(+ = 石头) / gmcs(+ = 密度>0)：\n", *pairY)
				pairBase := (*pairY - setting.MinY) * 256
				worldXBase, worldZBase := pos.x*16, pos.z*16
				var wantLine, gotLine [16]byte
				for z := 0; z < 16; z++ {
					rowBase := pairBase + (z << 4)
					for x := 0; x < 16; x++ {
						if official[rowBase+x] == "minecraft:stone" {
							wantLine[x] = '+'
						} else {
							wantLine[x] = '.'
						}
						if sampler.Density(worldXBase+x, *pairY, worldZBase+z) > 0 {
							gotLine[x] = '+'
						} else {
							gotLine[x] = '.'
						}
					}
					fmt.Printf("  %s   %s\n", wantLine[:], gotLine[:])
				}
			}
			if compared == 1 {
				fmt.Println("每列最高的石头高度差 (官方 - gmcs)：")
				worldXBase, worldZBase := pos.x*16, pos.z*16
				lineBuf := make([]byte, 0, 16*4)
				var numBuf [20]byte
				for z := 0; z < 16; z++ {
					lineBuf = lineBuf[:0]
					for x := 0; x < 16; x++ {
						wantTop, gotTop := -999, -999
						colOffset := (z << 4) + x
						for y := setting.MinY + setting.Height - 1; y >= setting.MinY; y-- {
							index := ((y - setting.MinY) << 8) + colOffset
							if wantTop == -999 && official[index] == "minecraft:stone" {
								wantTop = y
							}
							if gotTop == -999 && sampler.Density(worldXBase+x, y, worldZBase+z) > 0 {
								gotTop = y
							}
							if wantTop != -999 && gotTop != -999 {
								break
							}
						}
						num := strconv.AppendInt(numBuf[:0], int64(wantTop-gotTop), 10)
						for pad := 4 - len(num); pad > 0; pad-- {
							lineBuf = append(lineBuf, ' ')
						}
						lineBuf = append(lineBuf, num...)
					}
					fmt.Println(string(lineBuf))
				}
			}
		}
		fmt.Printf("合计：%d / %d 个方块的密度符号不一致\n", bad, total)
		if *hist {
			for y := setting.MinY; y < setting.MinY+setting.Height; y++ {
				if perY[y] == 0 {
					continue
				}
				fmt.Printf("   y=%4d %5d %s\n", y, perY[y], strings.Repeat("#", min(perY[y]/8, 60)))
			}
		}
		if bad != 0 {
			os.Exit(1)
		}
		return
	}

	if *column != "" {
		var cx, cz int
		if _, err := fmt.Sscanf(*column, "%d,%d", &cx, &cz); err != nil {
			fmt.Fprintf(os.Stderr, "-col 需要形如 15,32 的方块坐标: %v\n", err)
			os.Exit(2)
		}
		pos := chunkPos{x: floorDiv16(cx), z: floorDiv16(cz)}
		official, ok := region[pos]
		if !ok {
			fmt.Fprintf(os.Stderr, "区域文件里没有区块 (%d,%d)\n", pos.x, pos.z)
			os.Exit(1)
		}
		if !officialFull(statuses[pos]) {
			fmt.Fprintf(os.Stderr, "区块 (%d,%d) 尚未生成到 full（status=%q）\n", pos.x, pos.z, statuses[pos])
			os.Exit(1)
		}
		chunk, err := router.GenerateChunk(pos.x, pos.z)
		if err != nil {
			fmt.Fprintf(os.Stderr, "生成区块失败: %v\n", err)
			os.Exit(1)
		}
		sampler := router.NewChunkSampler(pos.x, pos.z)
		localX := ((cx % 16) + 16) % 16
		localZ := ((cz % 16) + 16) % 16
		for y := setting.MinY + setting.Height - 1; y >= setting.MinY; y-- {
			index := ((y - setting.MinY) * 256) + localZ*16 + localX
			want := official[index]
			got := chunk.BlockAt(cx, y, cz).Name
			mark := " "
			if want != got {
				mark = "*"
			}
			fmt.Printf("%s y=%4d 官方=%-30s gmcs=%-30s 密度=%9.5f\n",
				mark, y, want, got, sampler.Density(cx, y, cz))
		}
		return
	}

	var diffFile *bufio.Writer
	if *diffOut != "" {
		f, err := os.Create(*diffOut)
		if err != nil {
			fmt.Fprintf(os.Stderr, "创建差异文件失败: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		diffFile = bufio.NewWriterSize(f, 64*1024)
		defer diffFile.Flush()
	}
	var leafDistanceFile *bufio.Writer
	if *leafDistanceOut != "" {
		f, err := os.Create(*leafDistanceOut)
		if err != nil {
			fmt.Fprintf(os.Stderr, "创建树叶 distance 差异文件失败: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		leafDistanceFile = bufio.NewWriterSize(f, 64*1024)
		defer leafDistanceFile.Flush()
	}
	var blockFile *bufio.Writer
	if *blockOut != "" {
		f, err := os.Create(*blockOut)
		if err != nil {
			fmt.Fprintf(os.Stderr, "创建方块坐标文件失败: %v\n", err)
			os.Exit(1)
		}
		defer f.Close()
		blockFile = bufio.NewWriterSize(f, 64*1024)
		defer blockFile.Flush()
	}
	var onlyBlocks map[string]struct{}
	var missingLabel, extraLabel string
	if *onlyBlock != "" {
		onlyBlocks = make(map[string]struct{})
		for _, part := range strings.Split(*onlyBlock, ",") {
			name := strings.TrimSpace(part)
			if name != "" {
				onlyBlocks[qualifyBlock(name)] = struct{}{}
			}
		}
		missingLabel = "缺少 " + *onlyBlock
		extraLabel = "多出 " + *onlyBlock
	}
	totalBlocks, totalMismatch, baseSkips := 0, 0, 0
	compared := 0
	leafDistanceTotal, leafDistanceMismatch := 0, 0
	for _, pos := range positions {
		if !officialFull(statuses[pos]) {
			continue
		}
		if compared >= *limit {
			break
		}
		compared++
		official := region[pos]
		distances := referenceLeafDistances[pos]
		for dz := -*halo; dz <= *halo; dz++ {
			for dx := -*halo; dx <= *halo; dx++ {
				if dx == 0 && dz == 0 {
					continue
				}
				if _, err := router.GenerateChunk(pos.x+dx, pos.z+dz); err != nil {
					fmt.Fprintf(os.Stderr, "生成 halo 区块 (%d,%d) 失败: %v\n", pos.x+dx, pos.z+dz, err)
					os.Exit(1)
				}
			}
		}
		chunk, err := router.GenerateChunk(pos.x, pos.z)
		if err != nil {
			fmt.Fprintf(os.Stderr, "生成区块 (%d,%d) 失败: %v\n", pos.x, pos.z, err)
			os.Exit(1)
		}
		var baseChunk *vanilla.GeneratedChunk
		if baseRouter != nil {
			baseChunk, err = baseRouter.GenerateChunk(pos.x, pos.z)
			if err != nil {
				fmt.Fprintf(os.Stderr, "生成基础地形区块 (%d,%d) 失败: %v\n", pos.x, pos.z, err)
				os.Exit(1)
			}
		}
		if *dumpBlock != "" {
			printed := 0
			for y := officialMinY; y < officialMinY+officialHeight && printed < 10; y++ {
				for z := 0; z < 16 && printed < 10; z++ {
					for x := 0; x < 16 && printed < 10; x++ {
						index := ((y - officialMinY) * 256) + (z * 16) + x
						if index < len(official) && official[index] == *dumpBlock {
							fmt.Printf("官方 %s (%d,%d,%d)\n", *dumpBlock, pos.x*16+x, y, pos.z*16+z)
							printed++
						}
					}
				}
			}
			printed = 0
			for y := officialMinY; y < officialMinY+officialHeight && printed < 10; y++ {
				for z := 0; z < 16 && printed < 10; z++ {
					for x := 0; x < 16 && printed < 10; x++ {
						if chunk.BlockAt(pos.x*16+x, y, pos.z*16+z).Name == *dumpBlock {
							fmt.Printf("gmcs %s (%d,%d,%d)\n", *dumpBlock, pos.x*16+x, y, pos.z*16+z)
							printed++
						}
					}
				}
			}
		}
		worldXBase, worldZBase := pos.x*16, pos.z*16
		var rowBuf []byte
		if blockFile != nil || leafDistanceFile != nil || diffFile != nil {
			rowBuf = make([]byte, 0, 128)
		}
		if blockFile != nil && len(onlyBlocks) != 0 {
			for y := officialMinY; y < officialMinY+officialHeight; y++ {
				yBase := (y - officialMinY) << 8
				for z := 0; z < 16; z++ {
					rowBase := yBase + (z << 4)
					wz := worldZBase + z
					for x := 0; x < 16; x++ {
						index := rowBase + x
						wx := worldXBase + x
						if index < len(official) {
							if _, ok := onlyBlocks[official[index]]; ok {
								rowBuf = appendBlockLine(rowBuf[:0], "official ", wx, y, wz, official[index])
								_, _ = blockFile.Write(rowBuf)
							}
						}
						block := chunk.BlockAt(wx, y, wz).Name
						if _, ok := onlyBlocks[block]; ok {
							rowBuf = appendBlockLine(rowBuf[:0], "gmcs ", wx, y, wz, block)
							_, _ = blockFile.Write(rowBuf)
						}
					}
				}
			}
		}
		mismatches := 0
		examples := 0
		perName := make(map[string]int, 16)
		perY := make(map[int]int, 64)
		officialLen := len(official)
		for y := officialMinY; y < officialMinY+officialHeight; y++ {
			yBase := (y - officialMinY) << 8
			for z := 0; z < 16; z++ {
				rowBase := yBase + (z << 4)
				wz := worldZBase + z
				for x := 0; x < 16; x++ {
					index := rowBase + x
					if index < 0 || index >= officialLen {
						continue
					}
					wx := worldXBase + x
					want := official[index]
					block := chunk.BlockAt(wx, y, wz)
					got := block.Name
					if distances != nil && want == got && distances[index] != 0 {
						leafDistanceTotal++
						gotDistance := leafDistanceValue(block.Properties["distance"])
						if gotDistance != distances[index] {
							leafDistanceMismatch++
							if leafDistanceFile != nil {
								rowBuf = appendLeafDistanceLine(rowBuf[:0], wx, y, wz, distances[index], gotDistance)
								_, _ = leafDistanceFile.Write(rowBuf)
							}
						}
					}
					if len(onlyBlocks) != 0 {
						if baseChunk != nil {
							officialBase := baseRegion[pos][index]
							gmcsBase := baseChunk.BlockAt(wx, y, wz).Name
							if officialBase != gmcsBase {
								baseSkips++
								totalBlocks++
								continue
							}
						}
						_, wantSelected := onlyBlocks[want]
						_, gotSelected := onlyBlocks[got]
						totalBlocks++
						if wantSelected != gotSelected {
							mismatches++
							perY[y]++
							if wantSelected {
								perName[missingLabel]++
							} else {
								perName[extraLabel]++
							}
							if diffFile != nil {
								rowBuf = appendDiffLine(rowBuf[:0], wx, y, wz, want, got)
								_, _ = diffFile.Write(rowBuf)
							}
						}
						continue
					}
					totalBlocks++
					if want != got {
						mismatches++
						perY[y]++
						perName[want+" -> "+got]++
						if diffFile != nil {
							rowBuf = appendDiffLine(rowBuf[:0], wx, y, wz, want, got)
							_, _ = diffFile.Write(rowBuf)
						}
						if examples < 5 {
							fmt.Printf("   (%d,%d,%d) 官方=%s gmcs=%s\n",
								wx, y, wz, want, got)
							examples++
						}
					}
				}
			}
		}
		totalMismatch += mismatches
		fmt.Printf("chunk (%d,%d): 不一致 %d / %d\n", pos.x, pos.z, mismatches, 16*16*officialHeight)
		if *hist {
			for y := officialMinY; y < officialMinY+officialHeight; y++ {
				if perY[y] == 0 {
					continue
				}
				fmt.Printf("   y=%4d %5d %s\n", y, perY[y], strings.Repeat("#", min(perY[y]/8, 60)))
			}
		}
		keys := make([]string, 0, len(perName))
		for key := range perName {
			keys = append(keys, key)
		}
		slices.SortFunc(keys, func(a, b string) int { return cmp.Compare(perName[b], perName[a]) })
		for i, key := range keys {
			if i >= 6 {
				fmt.Printf("   ... 共 %d 种差异\n", len(keys))
				break
			}
			fmt.Printf("   %-60s %d\n", key, perName[key])
		}
	}
	if baseRegion != nil {
		fmt.Printf("基础地形不一致而跳过的位置：%d\n", baseSkips)
	}
	fmt.Printf("合计：%d / %d 个方块不一致\n", totalMismatch, totalBlocks)
	if referenceLeafDistances != nil {
		fmt.Printf("leaf distance mismatch: %d / %d\n", leafDistanceMismatch, leafDistanceTotal)
	}
	if diffFile != nil {
		_ = diffFile.Flush()
	}
	if leafDistanceFile != nil {
		_ = leafDistanceFile.Flush()
	}
	if blockFile != nil {
		_ = blockFile.Flush()
	}
	if totalMismatch != 0 || leafDistanceMismatch != 0 {
		os.Exit(1)
	}
}

var debugChunk = os.Getenv("VANCMP_DEBUG") != ""

// densityNode 是 -density-node 的值：把 final_density 替换成这个 JSON 表达式，
// 用于逐个子节点与官方世界对拍。
var densityNode string

// applyDensityProbe 把内嵌数据改成"密度探针"设置：默认方块是石头、默认流体是空气、
// 海平面压到世界之下、关闭含水层与表面规则。这样官方世界的方块就直接等于
// final_density 的符号（stone = 密度为正），可与 gmcs 的密度逐方块对拍。
func applyDensityProbe(data *vanilla.Data, name string) error {
	raw, ok := data.NoiseSettings[name]
	if !ok {
		return fmt.Errorf("内嵌数据缺少 %s", name)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	decoded["aquifers_enabled"] = false
	decoded["ore_veins_enabled"] = false
	decoded["sea_level"] = -65
	decoded["default_block"] = map[string]any{"Name": "minecraft:stone"}
	decoded["default_fluid"] = map[string]any{"Name": "minecraft:air"}
	decoded["surface_rule"] = map[string]any{
		"type":         "minecraft:block",
		"result_state": map[string]any{"Name": "minecraft:stone"},
	}
	if densityNode != "" {
		router, ok := decoded["noise_router"].(map[string]any)
		if !ok {
			return fmt.Errorf("%s 缺少 noise_router", name)
		}
		var expr any
		if err := json.Unmarshal([]byte(densityNode), &expr); err != nil {
			return fmt.Errorf("-density-node 不是合法 JSON: %w", err)
		}
		router["final_density"] = expr
	}
	patched, err := json.Marshal(decoded)
	if err != nil {
		return err
	}
	data.NoiseSettings[name] = patched
	return nil
}

func qualifyBlock(name string) string {
	if strings.Contains(name, ":") {
		return name
	}
	return "minecraft:" + name
}

// floorDiv16 是把方块坐标对齐到区块坐标（Mth.sectionToChunk 的语义）。
func qualifyFeatureName(name string) string {
	if strings.Contains(name, ":") {
		return name
	}
	return "minecraft:" + name
}

func overridePlacedFeatureCount(data *vanilla.Data, name string, count int) error {
	name = qualifyFeatureName(name)
	raw, ok := data.PlacedFeatures[name]
	if !ok {
		return fmt.Errorf("placed_feature %s 不存在", name)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	placements, ok := decoded["placement"].([]any)
	if !ok || len(placements) == 0 {
		return fmt.Errorf("placed_feature %s 没有 placement", name)
	}
	first, ok := placements[0].(map[string]any)
	if !ok {
		return fmt.Errorf("placed_feature %s 的首个 placement 不是对象", name)
	}
	first["count"] = count
	encoded, err := json.Marshal(decoded)
	if err != nil {
		return err
	}
	data.PlacedFeatures[name] = encoded
	return nil
}

func floorDiv16(v int) int {
	if v >= 0 {
		return v >> 4
	}
	return -((-v + 15) >> 4)
}

// writeGzip 把数据 gzip 压缩后写到 path（用于导出官方真值快照）。
func writeGzip(path string, data []byte) error {
	file, err := os.Create(path)
	if err != nil {
		return err
	}
	defer file.Close()
	writer := gzip.NewWriter(file)
	if _, err := writer.Write(data); err != nil {
		return err
	}
	return writer.Close()
}

// overrideAquifers 把内嵌数据里的 overworld 噪声设置改成 aquifers_enabled=false，
// 与官方服务端在同样的数据包设置下生成的对照世界一致。
func overrideAquifers(data *vanilla.Data) error {
	const name = "minecraft:overworld"
	raw, ok := data.NoiseSettings[name]
	if !ok {
		return fmt.Errorf("内嵌数据缺少 %s", name)
	}
	var decoded map[string]any
	if err := json.Unmarshal(raw, &decoded); err != nil {
		return err
	}
	decoded["aquifers_enabled"] = false
	patched, err := json.Marshal(decoded)
	if err != nil {
		return err
	}
	data.NoiseSettings[name] = patched
	return nil
}

// chunkPos 是区块坐标。
type chunkPos struct {
	x int
	z int
}

// officialFull 判断官方区块是否已经生成到 full 状态。
func officialFull(status string) bool {
	// 旧区域文件可能没有 Status；此时保留原行为，按 full 处理。
	return status == "" || strings.TrimPrefix(status, "minecraft:") == "full"
}

// readRegion 读取区域文件并解码每个区块的方块名（按 y→z→x 顺序，共 384×16×16）。
// 同时返回每个区块的生成状态，便于调用方跳过尚未到 full 的区块。
func dimensionBounds(name string) (int, int) {
	switch strings.ToLower(strings.TrimPrefix(name, "minecraft:")) {
	case "nether", "the_nether", "end", "the_end":
		return 0, 256
	default:
		return -64, 384
	}
}

func readRegion(path string, minY, height int, cxMin, cxMax, czMin, czMax int, leafDistances map[chunkPos][]byte) (map[chunkPos][]string, map[chunkPos]string, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	if len(raw) < 8192 {
		return nil, nil, fmt.Errorf("文件太小，不是区域文件")
	}
	regionX, regionZ, err := regionCoords(filepath.Base(path))
	if err != nil {
		return nil, nil, err
	}
	// Pre-count matching chunks to size result maps once.
	expected := 0
	for i := 0; i < 1024; i++ {
		location := binary.BigEndian.Uint32(raw[i*4 : i*4+4])
		if location == 0 || location&0xFF == 0 {
			continue
		}
		cx, cz := regionX*32+i%32, regionZ*32+i/32
		if cx >= cxMin && cx <= cxMax && cz >= czMin && cz <= czMax {
			expected++
		}
	}
	result := make(map[chunkPos][]string, expected)
	statuses := make(map[chunkPos]string, expected)
	var decompBuf bytes.Buffer
	intern := make(map[string]string, 128)
	for i := 0; i < 1024; i++ {
		location := binary.BigEndian.Uint32(raw[i*4 : i*4+4])
		sectorOffset := int(location >> 8)
		sectorCount := int(location & 0xFF)
		if sectorOffset == 0 || sectorCount == 0 {
			continue
		}
		start := sectorOffset * 4096
		if start+5 > len(raw) {
			continue
		}
		length := int(binary.BigEndian.Uint32(raw[start : start+4]))
		if length == 0 || start+4+length > len(raw) {
			continue
		}
		pos := chunkPos{x: regionX*32 + i%32, z: regionZ*32 + i/32}
		// 只解析请求窗口内的区块，避免 32×32 区域文件一次性展开
		// 3,145,728 个方块名导致大范围参考比较内存爆掉。
		if pos.x < cxMin || pos.x > cxMax || pos.z < czMin || pos.z > czMax {
			continue
		}
		compression := raw[start+4]
		payload := raw[start+5 : start+4+length]
		decoded, err := decompressInto(compression, payload, &decompBuf)
		if err != nil {
			continue
		}
		var distances []byte
		if leafDistances != nil {
			distances = make([]byte, height*256)
		}
		names, status, err := decodeChunkWithIntern(decoded, minY, height, distances, intern)
		if err != nil {
			continue
		}
		result[pos] = names
		statuses[pos] = status
		if distances != nil {
			leafDistances[pos] = distances
		}
	}
	return result, statuses, nil
}

// regionCoords 从 r.X.Z.mca 解析区域坐标。
func regionCoords(name string) (int, int, error) {
	rest, ok := strings.CutPrefix(name, "r.")
	if !ok {
		return 0, 0, fmt.Errorf("invalid region filename %q", name)
	}
	rest, ok = strings.CutSuffix(rest, ".mca")
	if !ok {
		return 0, 0, fmt.Errorf("invalid region filename %q", name)
	}
	xs, zs, ok := strings.Cut(rest, ".")
	if !ok {
		return 0, 0, fmt.Errorf("invalid region filename %q", name)
	}
	x, err := strconv.Atoi(xs)
	if err != nil {
		return 0, 0, err
	}
	z, err := strconv.Atoi(zs)
	if err != nil {
		return 0, 0, err
	}
	return x, z, nil
}

func appendBlockLine(buf []byte, prefix string, x, y, z int, block string) []byte {
	buf = append(buf, prefix...)
	buf = strconv.AppendInt(buf, int64(x), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendInt(buf, int64(y), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendInt(buf, int64(z), 10)
	buf = append(buf, ' ')
	buf = append(buf, block...)
	buf = append(buf, '\n')
	return buf
}

func appendLeafDistanceLine(buf []byte, x, y, z int, wantDist, gotDist byte) []byte {
	buf = strconv.AppendInt(buf, int64(x), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendInt(buf, int64(y), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendInt(buf, int64(z), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendUint(buf, uint64(wantDist), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendUint(buf, uint64(gotDist), 10)
	buf = append(buf, '\n')
	return buf
}

func appendDiffLine(buf []byte, x, y, z int, want, got string) []byte {
	buf = strconv.AppendInt(buf, int64(x), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendInt(buf, int64(y), 10)
	buf = append(buf, ' ')
	buf = strconv.AppendInt(buf, int64(z), 10)
	buf = append(buf, ' ')
	buf = append(buf, want...)
	buf = append(buf, ' ')
	buf = append(buf, got...)
	buf = append(buf, '\n')
	return buf
}

var (
	bytesReaderPool = sync.Pool{New: func() any { return new(bytes.Reader) }}
	gzipReaderPool  sync.Pool
	zlibReaderPool  sync.Pool
	decompBufPool   = sync.Pool{New: func() any { return new(bytes.Buffer) }}
)

// decompressInto 解压区块负载到 dst 并返回结果切片（未压缩时直接返回 payload）。
func decompressInto(kind byte, payload []byte, dst *bytes.Buffer) ([]byte, error) {
	if kind == 3 {
		return payload, nil
	}
	br := bytesReaderPool.Get().(*bytes.Reader)
	br.Reset(payload)
	defer bytesReaderPool.Put(br)

	dst.Reset()
	if minCap := len(payload) * 4; minCap < 4096 {
		dst.Grow(4096)
	} else {
		dst.Grow(minCap)
	}

	switch kind {
	case 1:
		var gr *gzip.Reader
		var err error
		if v := gzipReaderPool.Get(); v != nil {
			gr = v.(*gzip.Reader)
			err = gr.Reset(br)
		} else {
			gr, err = gzip.NewReader(br)
		}
		if err != nil {
			if gr != nil {
				gzipReaderPool.Put(gr)
			}
			return nil, err
		}
		_, err = dst.ReadFrom(gr)
		_ = gr.Close()
		gzipReaderPool.Put(gr)
		if err != nil {
			return nil, err
		}
		return dst.Bytes(), nil
	case 2:
		var zr io.ReadCloser
		var err error
		if v := zlibReaderPool.Get(); v != nil {
			zr = v.(io.ReadCloser)
			err = zr.(zlib.Resetter).Reset(br, nil)
		} else {
			zr, err = zlib.NewReader(br)
		}
		if err != nil {
			if zr != nil {
				zlibReaderPool.Put(zr)
			}
			return nil, err
		}
		_, err = dst.ReadFrom(zr)
		_ = zr.Close()
		zlibReaderPool.Put(zr)
		if err != nil {
			return nil, err
		}
		return dst.Bytes(), nil
	default:
		return nil, fmt.Errorf("未知压缩类型 %d", kind)
	}
}

// decompress 解压区块负载（1=gzip，2=zlib，3=未压缩）。
func decompress(kind byte, payload []byte) ([]byte, error) {
	if kind == 3 {
		return payload, nil
	}
	buf := decompBufPool.Get().(*bytes.Buffer)
	decoded, err := decompressInto(kind, payload, buf)
	if err != nil {
		decompBufPool.Put(buf)
		return nil, err
	}
	out := make([]byte, len(decoded))
	copy(out, decoded)
	decompBufPool.Put(buf)
	return out, nil
}

// ---- NBT ----

// tag 是解析后的 NBT 标签。
type tag struct {
	kind byte
	str  string
	num  int64
	list []tag
	comp map[string]tag
	lngs []int64
}

const (
	tagEnd      = 0
	tagByte     = 1
	tagShort    = 2
	tagInt      = 3
	tagLong     = 4
	tagFloat    = 5
	tagDouble   = 6
	tagByteArr  = 7
	tagString   = 8
	tagList     = 9
	tagCompound = 10
	tagIntArr   = 11
	tagLongArr  = 12
)

// nbtReader 是顺序 NBT 读取器。
type nbtReader struct {
	data   []byte
	pos    int
	intern map[string]string
}

func (r *nbtReader) need(n int) error {
	if r.pos+n > len(r.data) {
		return io.ErrUnexpectedEOF
	}
	return nil
}

func (r *nbtReader) u8() (byte, error) {
	if err := r.need(1); err != nil {
		return 0, err
	}
	value := r.data[r.pos]
	r.pos++
	return value, nil
}

func (r *nbtReader) i16() (int16, error) {
	if err := r.need(2); err != nil {
		return 0, err
	}
	value := int16(binary.BigEndian.Uint16(r.data[r.pos:]))
	r.pos += 2
	return value, nil
}
