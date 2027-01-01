//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// genworldgen 从 Minecraft 服务端/客户端 jar 提取原版世界生成数据，
// 打包为 internal/world/vanilla/data/worldgen.json.gz。
//
// 提取内容（全部是原版数据包中的 JSON，按注册名索引）：
//   - data/minecraft/worldgen/noise_settings/*.json（噪声设置与噪声路由表）
//   - data/minecraft/worldgen/density_function/**.json（密度函数图）
//   - data/minecraft/worldgen/noise/*.json（噪声参数：firstOctave/amplitudes）
//   - data/minecraft/worldgen/multi_noise_biome_source_parameter_list/*.json
//     （多噪声群系源的参数范围表）
//   - data/minecraft/worldgen/configured_carver/*.json 与群系 carvers 引用
//   - configured_feature / placed_feature 定义与群系 features 阶段引用
//   - data/minecraft/dimension_type/{overworld,the_nether,the_end}.json
//     （刷怪亮度参数与维度光照属性）
//
// 只保留原版 overworld 相关条目，避免把整个数据包塞进仓库；条目以
// “minecraft:<相对路径去扩展名>” 作为键（如 minecraft:overworld/continents）。
//
// 用法：
//
//	go run ./tools/genworldgen -jar <server.jar>
//	go run ./tools/genworldgen -jar <server.jar> -out internal/world/vanilla/data/worldgen.json.gz
package main

import (
	"archive/zip"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path"
	"slices"
	"strconv"
	"strings"
)

// bundle 是打包后的数据文件结构。
type bundle struct {
	Version                  string                     `json:"version"`
	Source                   string                     `json:"source"`
	NoiseSettings            map[string]json.RawMessage `json:"noise_settings"`
	Functions                map[string]json.RawMessage `json:"density_functions"`
	Noises                   map[string]json.RawMessage `json:"noises"`
	BiomeSources             map[string]json.RawMessage `json:"multi_noise_biome_sources"`
	ConfiguredCarvers        map[string]json.RawMessage `json:"configured_carvers"`
	BiomeCarvers             map[string]json.RawMessage `json:"biome_carvers"`
	ConfiguredFeatures       map[string]json.RawMessage `json:"configured_features"`
	PlacedFeatures           map[string]json.RawMessage `json:"placed_features"`
	BiomeFeatures            map[string]json.RawMessage `json:"biome_features"`
	DimensionTypes           map[string]json.RawMessage `json:"dimension_types"`
	CarverReplaceables       []string                   `json:"carver_replaceables"`
	NetherCarverReplaceables []string                   `json:"nether_carver_replaceables"`
	// Biomes 只保留气候相关字段（temperature/downfall/has_precipitation/
	// temperature_modifier），地表规则的 temperature 条件与降雪判定需要它们。
	Biomes map[string]json.RawMessage `json:"biomes"`
}

func fatal(msg string, err error) {
	var buf [256]byte
	out := append(buf[:0], msg...)
	if err != nil {
		out = append(out, err.Error()...)
	}
	out = append(out, '\n')
	_, _ = os.Stderr.Write(out)
	os.Exit(1)
}

func main() {
	jarPath := flag.String("jar", "", "Minecraft 服务端（或客户端）jar 路径")
	out := flag.String("out", "internal/world/vanilla/data/worldgen.json.gz", "输出文件")
	version := flag.String("version", "", "版本标记（默认从 jar 内的 version.json 读取）")
	flag.Parse()
	if *jarPath == "" {
		_, _ = os.Stderr.WriteString("缺少 -jar 参数\n")
		flag.Usage()
		os.Exit(2)
	}
	reader, err := zip.OpenReader(*jarPath)
	if err != nil {
		fatal("打开 jar 失败: ", err)
	}
	defer reader.Close()

	files := make(map[string]*zip.File, len(reader.File))
	for _, file := range reader.File {
		files[file.Name] = file
	}
	// 1.21 起服务端 jar 是 bundler：真实类与数据在 META-INF/versions/<ver>/ 内，
	// 因此这里同时接受带前缀与不带前缀两种布局。
	prefixes := []string{"", "META-INF/versions/"}
	var dataPrefix string
	for _, prefix := range prefixes {
		if _, ok := files[prefix+"data/minecraft/worldgen/noise_settings/overworld.json"]; ok {
			dataPrefix = prefix + "data/minecraft/"
			break
		}
	}
	if dataPrefix == "" {
		// bundler 的版本目录名不固定，扫描一次。
		for name := range files {
			if strings.HasPrefix(name, "META-INF/versions/") &&
				strings.HasSuffix(name, "/data/minecraft/worldgen/noise_settings/overworld.json") {
				dataPrefix = name[:strings.Index(name, "data/minecraft/")+len("data/minecraft/")]
				break
			}
		}
	}
	if dataPrefix == "" {
		fatal("jar 内缺少 data/minecraft/worldgen/noise_settings/overworld.json", nil)
	}

	// Sort jar entry names once so collect() scans only matching prefixes without re-iterating the full map.
	worldgenPrefix := dataPrefix + "worldgen/"
	dimensionPrefix := dataPrefix + "dimension_type/"
	dirFiles := make(map[string][]string, 16)
	var dimensionEntries []string
	for name := range files {
		if !strings.HasSuffix(name, ".json") {
			continue
		}
		if strings.HasPrefix(name, worldgenPrefix) {
			rest := name[len(worldgenPrefix):]
			if dir, _, ok := strings.Cut(rest, "/"); ok {
				dirFiles[dir] = append(dirFiles[dir], name)
			}
		} else if strings.HasPrefix(name, dimensionPrefix) {
			dimensionEntries = append(dimensionEntries, name)
		}
	}

	biomeCount := len(dirFiles["biome"])
	result := bundle{
		Version:            *version,
		Source:             path.Base(*jarPath),
		NoiseSettings:      make(map[string]json.RawMessage, 4),
		Functions:          make(map[string]json.RawMessage, max(64, len(dirFiles["density_function"]))),
		Noises:             make(map[string]json.RawMessage, max(64, len(dirFiles["noise"]))),
		BiomeSources:       make(map[string]json.RawMessage, 4),
		ConfiguredCarvers:  make(map[string]json.RawMessage, max(8, len(dirFiles["configured_carver"]))),
		BiomeCarvers:       make(map[string]json.RawMessage, max(64, biomeCount)),
		ConfiguredFeatures: make(map[string]json.RawMessage, max(128, len(dirFiles["configured_feature"]))),
		PlacedFeatures:     make(map[string]json.RawMessage, max(128, len(dirFiles["placed_feature"]))),
		BiomeFeatures:      make(map[string]json.RawMessage, max(64, biomeCount)),
		DimensionTypes:     make(map[string]json.RawMessage, 4),
		Biomes:             make(map[string]json.RawMessage, max(64, biomeCount)),
	}
	if result.Version == "" {
		if file, ok := files[dataPrefix+"version.json"]; ok {
			if raw, err := readFile(file, nil); err == nil {
				var meta struct {
					Name string `json:"name"`
				}
				if json.Unmarshal(raw, &meta) == nil {
					result.Version = meta.Name
				}
			}
		}
	}

	var readBuf bytes.Buffer
	readBuf.Grow(64 * 1024)
	collect := func(dir string, keep func(key string) bool, dst map[string]json.RawMessage) error {
		prefix := worldgenPrefix + dir + "/"
		names := dirFiles[dir]
		slices.Sort(names)
		for _, name := range names {
			key := "minecraft:" + strings.TrimSuffix(strings.TrimPrefix(name, prefix), ".json")
			if keep != nil && !keep(key) {
				continue
			}
			raw, err := readFile(files[name], &readBuf)
			if err != nil {
				return fmt.Errorf("%s: %w", name, err)
			}
			var probe any
			if err := json.Unmarshal(raw, &probe); err != nil {
				return fmt.Errorf("%s: 非法 JSON: %w", name, err)
			}
			// 重新压缩为紧凑形式，避免把缩进/换行带进产物。
			compact, err := json.Marshal(probe)
			if err != nil {
				return err
			}
			dst[key] = compact
		}
		return nil
	}
	// 密度函数不做过滤：根目录下的 shift_x/shift_z 等被 overworld 路由引用，
	// 只保留 overworld 相关条目会漏掉它们。
	// 只保留 overworld 的噪声设置与群系参数表（下界/末地在各自批次再提取）；
	// 密度函数不做过滤：根目录下的 shift_x/shift_z 等被 overworld 路由引用，
	// 只保留 overworld/ 子目录会漏掉它们。
	dimensionOnly := func(key string) bool {
		return key == "minecraft:overworld" || key == "minecraft:nether" || key == "minecraft:the_end" || key == "minecraft:end"
	}
	if err := collect("noise_settings", dimensionOnly, result.NoiseSettings); err != nil {
		fatal("提取 noise_settings 失败: ", err)
	}
	if err := collect("density_function", nil, result.Functions); err != nil {
		fatal("提取 density_function 失败: ", err)
	}
	if err := collect("noise", nil, result.Noises); err != nil {
		fatal("提取 noise 失败: ", err)
	}
	if err := collect("multi_noise_biome_source_parameter_list", dimensionOnly, result.BiomeSources); err != nil {
		fatal("提取群系参数表失败: ", err)
	}
	if err := collect("configured_carver", nil, result.ConfiguredCarvers); err != nil {
		fatal("提取 configured_carver 失败: ", err)
	}
	// dimension_type 不在 worldgen/ 目录下；只保留三个维度，供刷怪亮度与
	// 维度光照属性使用。
	slices.Sort(dimensionEntries)
	for _, name := range dimensionEntries {
		key := "minecraft:" + strings.TrimSuffix(strings.TrimPrefix(name, dimensionPrefix), ".json")
		if key != "minecraft:overworld" && key != "minecraft:the_nether" && key != "minecraft:the_end" {
			continue
		}
		raw, err := readFile(files[name], &readBuf)
		if err != nil {
			fatal("提取 dimension_type "+key+" 失败: ", err)
		}
		var probe any
		if err := json.Unmarshal(raw, &probe); err != nil {
			fatal("dimension_type "+key+" 非法 JSON: ", err)
		}
		compact, err := json.Marshal(probe)
		if err != nil {
			fatal("序列化 dimension_type "+key+" 失败: ", err)
		}
		result.DimensionTypes[key] = compact
	}
	if err := collect("configured_feature", nil, result.ConfiguredFeatures); err != nil {
		fatal("提取 configured_feature 失败: ", err)
	}
	if err := collect("placed_feature", nil, result.PlacedFeatures); err != nil {
		fatal("提取 placed_feature 失败: ", err)
	}
	result.CarverReplaceables, err = extractCarverReplaceables(files, dataPrefix, "minecraft:overworld_carver_replaceables")
	if err != nil {
		fatal("提取 overworld_carver_replaceables 失败: ", err)
	}
	result.NetherCarverReplaceables, err = extractCarverReplaceables(files, dataPrefix, "minecraft:nether_carver_replaceables")
	if err != nil {
		fatal("提取 nether_carver_replaceables 失败: ", err)
	}
	// 群系只保留气候字段：完整群系 JSON 含特征列表/生成设置，体积大且与地形无关。
	biomeData := make(map[string]json.RawMessage, biomeCount)
	if err := collect("biome", nil, biomeData); err != nil {
		fatal("提取群系失败: ", err)
	}
	climateKeys := []string{"temperature", "downfall", "has_precipitation", "temperature_modifier"}
	trimmed := make(map[string]json.RawMessage, len(climateKeys))
	for name, raw := range biomeData {
		var full map[string]json.RawMessage
		if err := json.Unmarshal(raw, &full); err != nil {
			fatal("解析群系 "+name+" 失败: ", err)
		}
		clear(trimmed)
		for _, key := range climateKeys {
			if value, ok := full[key]; ok {
				trimmed[key] = value
			}
		}
		compact, err := json.Marshal(trimmed)
		if err != nil {
			fatal("序列化群系 "+name+" 失败: ", err)
		}
		result.Biomes[name] = compact
		if features, ok := full["features"]; ok {
			result.BiomeFeatures[name] = features
		}
		if carvers, ok := full["carvers"]; ok {
			// Overworld biomes use a list; nether biomes use a single string
			// reference. Keep both raw forms; the runtime decoder normalizes them.
			result.BiomeCarvers[name] = carvers
		}
	}

	payload, err := json.Marshal(result)
	if err != nil {
		fatal("序列化失败: ", err)
	}
	if err := os.MkdirAll(path.Dir(*out), 0o755); err != nil {
		fatal("创建目录失败: ", err)
	}
	var buf bytes.Buffer
	buf.Grow(len(payload)/4 + 1024)
	writer, err := gzip.NewWriterLevel(&buf, gzip.BestCompression)
	if err != nil {
		fatal("初始化 gzip 失败: ", err)
	}
	if _, err := writer.Write(payload); err != nil {
		fatal("写入 gzip 失败: ", err)
	}
	if err := writer.Close(); err != nil {
		fatal("关闭 gzip 失败: ", err)
	}
	if err := os.WriteFile(*out, buf.Bytes(), 0o644); err != nil {
		fatal("写入 "+*out+" 失败: ", err)
	}
	summary := make([]byte, 0, 256)
	summary = append(summary, "完成："...)
	summary = append(summary, *out...)
	summary = append(summary, "（"...)
	summary = strconv.AppendInt(summary, int64(len(result.NoiseSettings)), 10)
	summary = append(summary, " 条噪声设置 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.Functions)), 10)
	summary = append(summary, " 条密度函数 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.Noises)), 10)
	summary = append(summary, " 条噪声参数 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.BiomeSources)), 10)
	summary = append(summary, " 条群系参数表 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.ConfiguredCarvers)), 10)
	summary = append(summary, " 条配置雕刻器 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.BiomeCarvers)), 10)
	summary = append(summary, " 条群系雕刻器 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.ConfiguredFeatures)), 10)
	summary = append(summary, " 条配置地物 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.PlacedFeatures)), 10)
	summary = append(summary, " 条放置地物 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.BiomeFeatures)), 10)
	summary = append(summary, " 条群系地物 / "...)
	summary = strconv.AppendInt(summary, int64(len(result.Biomes)), 10)
	summary = append(summary, " 条群系气候，原始 "...)
	summary = strconv.AppendInt(summary, int64(len(payload)), 10)
	summary = append(summary, " 字节、压缩后 "...)
	summary = strconv.AppendInt(summary, int64(buf.Len()), 10)
	summary = append(summary, " 字节）\n"...)
	_, _ = os.Stdout.Write(summary)
}

// readFile 读取 zip 条目内容（可选复用 buf）。
func readFile(file *zip.File, buf *bytes.Buffer) ([]byte, error) {
	reader, err := file.Open()
	if err != nil {
		return nil, err
	}
	defer reader.Close()
	if buf == nil {
		var tmp bytes.Buffer
		if file.UncompressedSize64 > 0 && file.UncompressedSize64 <= 64<<20 {
			tmp.Grow(int(file.UncompressedSize64))
		}
		if _, err := tmp.ReadFrom(reader); err != nil {
			return nil, err
		}
		return tmp.Bytes(), nil
	}
	buf.Reset()
	if file.UncompressedSize64 > 0 && file.UncompressedSize64 <= 64<<20 {
		buf.Grow(int(file.UncompressedSize64))
	}
	if _, err := buf.ReadFrom(reader); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func extractCarverReplaceables(files map[string]*zip.File, dataPrefix string, rootTag string) ([]string, error) {
	base := strings.TrimSuffix(dataPrefix, "minecraft/")
	pending := make([]string, 1, 8)
	pending[0] = rootTag
	seenTags := make(map[string]bool, 8)
	blocks := make(map[string]bool, 64)
	var readBuf bytes.Buffer
	for len(pending) > 0 {
		tagName := pending[len(pending)-1]
		pending = pending[:len(pending)-1]
		if seenTags[tagName] {
			continue
		}
		seenTags[tagName] = true
		namespace, pathName, found := strings.Cut(tagName, ":")
		if !found {
			namespace, pathName = "minecraft", namespace
		}
		fileName := base + namespace + "/tags/block/" + pathName + ".json"
		file, ok := files[fileName]
		if !ok {
			return nil, fmt.Errorf("缺少标签文件 %s", fileName)
		}
		payload, err := readFile(file, &readBuf)
		if err != nil {
			return nil, fmt.Errorf("读取 %s 失败：%w", fileName, err)
		}
		var tag struct {
			Values []json.RawMessage `json:"values"`
		}
		if err := json.Unmarshal(payload, &tag); err != nil {
			return nil, fmt.Errorf("解析 %s 失败：%w", fileName, err)
		}
		for _, rawValue := range tag.Values {
			var value string
			if err := json.Unmarshal(rawValue, &value); err != nil {
				var entry struct {
					ID string `json:"id"`
				}
				if err := json.Unmarshal(rawValue, &entry); err != nil || entry.ID == "" {
					return nil, fmt.Errorf("%s 含无效标签值 %s", fileName, rawValue)
				}
				value = entry.ID
			}
			if strings.HasPrefix(value, "#") {
				pending = append(pending, strings.TrimPrefix(value, "#"))
			} else {
				blocks[value] = true
			}
		}
	}
	result := make([]string, 0, len(blocks))
	for name := range blocks {
		result = append(result, name)
	}
	slices.Sort(result)
	return result, nil
}
