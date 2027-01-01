//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// genregistries 从 Minecraft 客户端 jar 的内置数据包与官方服务端数据生成器报告
// 生成注册表数据（internal/registry/ 下的 *_generated.go 文件）。
//
// 生成内容：
//   - 每个同步注册表的全部条目名（发送 Registry Data 时省略 NBT，
//     由客户端 Known Packs 提供定义）；
//   - 需要服务器通过 Update Tags 发送的全部标签：同步注册表的标签以条目顺序
//     映射 ID，静态注册表（block、item、entity_type 等）的标签使用客户端内置的
//     全局注册表 ID（来自 reports/registries.json 的 protocol_id）；
//   - 方块默认状态的全局 ID 表（reports/blocks.json，用于地形生成）；
//   - 物品注册表 ID 表（reports/registries.json 的 minecraft:item）；
//   - 可选的方块状态光照表（-light，读取 tools/vgoracle/BlockLight.java 导出的
//     官方 lightEmission/lightBlock 快照）；
//   - 可选的方块状态 blocksMotion 表（-motion，读取
//     tools/vgoracle/BlockMotion.java 导出的快照），用于 OCEAN_FLOOR。
//
// reports/ 的生成方式（需与服务器协议版本一致的服务端 jar）：
//
//	java -DbundlerMainClass=net.minecraft.data.Main -jar server.jar --reports
//
// 用法：
//
//	go run ./tools/genregistries -jar <client.jar> -reports <registries.json> -blocks <blocks.json> \
//	  -light <block_light.txt.gz> -motion <block_motion.txt>
package main

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"go/format"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// licenseHeader 是生成文件统一的版权头（与仓库其他源文件一致）。
const licenseHeader = "//[https://github.com/xhdndmm/gmcs]\n//MIT License\n//Copyright (c) 2026 喜欢电脑的猫咪\n\n"

// syncRegistryDirs 定义 1.21.11 的全部同步注册表及其在数据包中的目录。
// 该列表来自 Minecraft Wiki（Java Edition protocol/Registries#List of synchronized registries）
// 与客户端数据包实际内容核对。
var syncRegistryDirs = []struct {
	Name string
	Dir  string
}{
	{"minecraft:banner_pattern", "data/minecraft/banner_pattern"},
	{"minecraft:cat_variant", "data/minecraft/cat_variant"},
	{"minecraft:chat_type", "data/minecraft/chat_type"},
	{"minecraft:chicken_variant", "data/minecraft/chicken_variant"},
	{"minecraft:cow_variant", "data/minecraft/cow_variant"},
	{"minecraft:damage_type", "data/minecraft/damage_type"},
	{"minecraft:dialog", "data/minecraft/dialog"},
	{"minecraft:dimension_type", "data/minecraft/dimension_type"},
	{"minecraft:enchantment", "data/minecraft/enchantment"},
	{"minecraft:frog_variant", "data/minecraft/frog_variant"},
	{"minecraft:instrument", "data/minecraft/instrument"},
	{"minecraft:jukebox_song", "data/minecraft/jukebox_song"},
	{"minecraft:painting_variant", "data/minecraft/painting_variant"},
	{"minecraft:pig_variant", "data/minecraft/pig_variant"},
	{"minecraft:test_environment", "data/minecraft/test_environment"},
	{"minecraft:test_instance", "data/minecraft/test_instance"},
	{"minecraft:timeline", "data/minecraft/timeline"},
	{"minecraft:trim_material", "data/minecraft/trim_material"},
	{"minecraft:trim_pattern", "data/minecraft/trim_pattern"},
	{"minecraft:wolf_sound_variant", "data/minecraft/wolf_sound_variant"},
	{"minecraft:wolf_variant", "data/minecraft/wolf_variant"},
	{"minecraft:worldgen/biome", "data/minecraft/worldgen/biome"},
	{"minecraft:zombie_nautilus_variant", "data/minecraft/zombie_nautilus_variant"},
}

// staticTagRegistries 是 tags 存在于数据包、条目 ID 由客户端内置注册表决定的
// 静态注册表（tags 目录名 → 注册表名）。它们的条目 ID 取 reports/registries.json
// 的 protocol_id，不能使用数据包文件排序。
var staticTagRegistries = map[string]string{
	"block":                  "minecraft:block",
	"item":                   "minecraft:item",
	"entity_type":            "minecraft:entity_type",
	"fluid":                  "minecraft:fluid",
	"game_event":             "minecraft:game_event",
	"point_of_interest_type": "minecraft:point_of_interest_type",
}

// staticIDRegistries 是需要运行时查询条目 protocol_id 的静态注册表。
// 实体类型与音效事件不是同步注册表，协议中的 ID 必须使用客户端内置编号；
// block 用于 Block Action 等需要方块 ID 的场景，menu 与 block_entity_type
// 分别用于打开容器窗口与方块实体数据。
var staticIDRegistries = []string{
	"minecraft:entity_type",
	"minecraft:mob_effect",
	"minecraft:sound_event",
	"minecraft:block",
	"minecraft:menu",
	"minecraft:block_entity_type",
	"minecraft:particle_type",
}

// skippedTagDirs 是数据包中存在 tags、但服务器不通过 Update Tags 发送的
// 世界生成注册表：它们不是同步注册表，客户端从本地数据包加载其内容与标签。
var skippedTagDirs = []string{
	"worldgen/structure",
	"worldgen/world_preset",
	"worldgen/flat_level_generator_preset",
}

// rawTag 是数据包中一个 tag 文件的原始内容。
type rawTag struct {
	values []rawValue
}

// rawValue 是 tag 中的一个引用：普通条目或嵌套 tag（以 # 开头）。
type rawValue struct {
	id       string
	required bool
}

func main() {
	jarPath := flag.String("jar", "", "Minecraft 客户端 jar 路径")
	reportsPath := flag.String("reports", "", "服务端数据生成器输出的 reports/registries.json 路径")
	blocksPath := flag.String("blocks", "", "服务端数据生成器输出的 reports/blocks.json 路径")
	itemsPath := flag.String("items", "", "服务端数据生成器输出的 reports/items.json 路径（食物与堆叠上限；可选）")
	outPath := flag.String("out", "internal/registry/data_generated.go", "输出 Go 文件路径")
	version := flag.String("version", "1.21.11", "Minecraft 版本（写入文件注释）")
	lightPath := flag.String("light", "", "官方 BlockLight 导出的光照快照路径（.txt 或 .txt.gz；可选）")
	motionPath := flag.String("motion", "", "官方 BlockMotion 导出的 blocksMotion 快照路径（.txt 或 .txt.gz；可选）")
	statesOnly := flag.Bool("states-only", false, "仅从 -blocks 生成方块状态相关表（碰撞形状与属性状态），不需要 -jar 与 -reports")
	flag.Parse()
	if *jarPath == "" && !*statesOnly {
		fmt.Fprintln(os.Stderr, "错误：必须提供 -jar 参数（客户端 jar 路径）")
		flag.Usage()
		os.Exit(2)
	}
	if *reportsPath == "" && !*statesOnly {
		fmt.Fprintln(os.Stderr, "错误：必须提供 -reports 参数（reports/registries.json 路径）")
		flag.Usage()
		os.Exit(2)
	}
	if *blocksPath == "" {
		fmt.Fprintln(os.Stderr, "错误：必须提供 -blocks 参数（reports/blocks.json 路径）")
		flag.Usage()
		os.Exit(2)
	}

	if *statesOnly {
		stateData, err := loadBlockShapeData(*blocksPath)
		if err != nil {
			fatal("读取 blocks 形状数据：%v", err)
		}
		if err := writeBlockShapes(filepath.Dir(*outPath), *version, stateData); err != nil {
			fatal("写入碰撞形状表：%v", err)
		}
		fmt.Printf("已生成碰撞形状表（%d 个方块）\n", len(stateData))
		if err := writeBlockPropertyStates(filepath.Dir(*outPath), *version, stateData); err != nil {
			fatal("写入方块属性状态表：%v", err)
		}
		if err := writePlacementStates(filepath.Dir(*outPath), *version, stateData); err != nil {
			fatal("写入放置形态表：%v", err)
		}
		if err := writeBlockStateNames(filepath.Dir(*outPath), *version, stateData); err != nil {
			fatal("写入状态名区间表：%v", err)
		}
		if *lightPath != "" {
			if err := writeBlockLight(filepath.Dir(*outPath), *version, *lightPath, stateData); err != nil {
				fatal("写入方块光照表：%v", err)
			}
		}
		if *motionPath != "" {
			if err := writeBlockMotion(filepath.Dir(*outPath), *version, *motionPath, stateData); err != nil {
				fatal("写入方块 blocksMotion 表：%v", err)
			}
		}
		if err := writeWaterloggedStates(filepath.Dir(*outPath), *version, stateData); err != nil {
			fatal("写入 waterlogged 状态表：%v", err)
		}
		if err := writeBlockFlags(filepath.Dir(*outPath), *version); err != nil {
			fatal("写入方块行为表：%v", err)
		}
		return
	}

	reports, err := loadReports(*reportsPath)
	if err != nil {
		fatal("读取 reports：%v", err)
	}
	blockStates, err := loadBlockStates(*blocksPath)
	if err != nil {
		fatal("读取 blocks：%v", err)
	}

	reader, err := zip.OpenReader(*jarPath)
	if err != nil {
		fatal("打开 jar：%v", err)
	}
	defer reader.Close()

	generated, err := collect(&reader.Reader, reports)
	if err != nil {
		fatal("解析数据包：%v", err)
	}
	if err := writeOutput(*outPath, *version, generated); err != nil {
		fatal("写入 %s：%v", *outPath, err)
	}
	itemIDs, err := reports.entryIDs("minecraft:item")
	if err != nil {
		fatal("读取物品表：%v", err)
	}
	if err := writeRegistryTables(filepath.Dir(*outPath), *version, blockStates, itemIDs); err != nil {
		fatal("写入 ID 表：%v", err)
	}
	blockShapeData, err := loadBlockShapeData(*blocksPath)
	if err != nil {
		fatal("读取 blocks 形状数据：%v", err)
	}
	if err := writeBlockShapes(filepath.Dir(*outPath), *version, blockShapeData); err != nil {
		fatal("写入碰撞形状表：%v", err)
	}
	fmt.Printf("已生成碰撞形状表（%d 个方块）\n", len(blockShapeData))
	if err := writeBlockPropertyStates(filepath.Dir(*outPath), *version, blockShapeData); err != nil {
		fatal("写入方块属性状态表：%v", err)
	}
	if err := writePlacementStates(filepath.Dir(*outPath), *version, blockShapeData); err != nil {
		fatal("写入放置形态表：%v", err)
	}
	if err := writeBlockStateNames(filepath.Dir(*outPath), *version, blockShapeData); err != nil {
		fatal("写入状态名区间表：%v", err)
	}
	if *lightPath != "" {
		if err := writeBlockLight(filepath.Dir(*outPath), *version, *lightPath, blockShapeData); err != nil {
			fatal("写入方块光照表：%v", err)
		}
	}
	if *motionPath != "" {
		if err := writeBlockMotion(filepath.Dir(*outPath), *version, *motionPath, blockShapeData); err != nil {
			fatal("写入方块 blocksMotion 表：%v", err)
		}
	}
	if err := writeWaterloggedStates(filepath.Dir(*outPath), *version, blockShapeData); err != nil {
		fatal("写入 waterlogged 状态表：%v", err)
	}
	if err := writeBlockFlags(filepath.Dir(*outPath), *version); err != nil {
		fatal("写入方块行为表：%v", err)
	}
	if err := writeStaticIDs(filepath.Dir(*outPath), *version, generated.staticIDs); err != nil {
		fatal("写入静态 ID 表：%v", err)
	}
	// 配方表：从 jar 内置数据包提取合成与烹饪配方。
	recipeList, err := collectRecipes(&reader.Reader)
	if err != nil {
		fatal("解析配方：%v", err)
	}
	itemTags := make(map[string][]int32, len(generated.tags["minecraft:item"]))
	for _, tag := range generated.tags["minecraft:item"] {
		itemTags[tag.name] = tag.entries
	}
	recipeTables, err := resolveRecipes(
		recipeList, itemIDs, itemTags, generated.staticIDs["minecraft:mob_effect"])
	if err != nil {
		fatal("展开配方原料：%v", err)
	}
	if err := writeRecipes(filepath.Dir(*outPath), *version, recipeTables); err != nil {
		fatal("写入配方表：%v", err)
	}
	fmt.Printf("已生成配方表（有序 %d、无序 %d、烹饪 %d、切石机 %d、锻造 %d、纹饰 %d）\n",
		len(recipeTables.shaped), len(recipeTables.shapeless), len(recipeTables.cooking),
		len(recipeTables.stonecutting), len(recipeTables.smithing), len(recipeTables.smithingTrim))
	if *itemsPath != "" {
		foods, stackSizes, maxDamages, repairItems, enchantable, armorValues, combatValues, err := loadItemComponents(*itemsPath)
		if err != nil {
			fatal("读取物品组件：%v", err)
		}
		displayNames, err := loadItemDisplayNames(&reader.Reader, *itemsPath)
		if err != nil {
			fatal("读取物品显示名：%v", err)
		}
		storedEnch, err := loadStoredEnchantmentItems(*itemsPath)
		if err != nil {
			fatal("读取附魔书物品：%v", err)
		}
		trimMaterials, err := loadTrimMaterials(*itemsPath)
		if err != nil {
			fatal("读取纹饰材质：%v", err)
		}
		equippable, err := loadEquippableSlots(*itemsPath)
		if err != nil {
			fatal("读取可装备物品：%v", err)
		}
		tools, err := loadToolComponents(*itemsPath)
		if err != nil {
			fatal("读取工具组件：%v", err)
		}
		if err := writeItemComponents(filepath.Dir(*outPath), *version, foods, stackSizes, maxDamages, repairItems, enchantable, armorValues, combatValues, displayNames, storedEnch, trimMaterials, equippable, tools, itemIDs, itemTags); err != nil {
			fatal("写入物品组件表：%v", err)
		}
		fmt.Printf("已生成物品组件表（%d 种食物、%d 项堆叠上限、%d 项耐久上限、%d 项修复材料、%d 项附魔能力、%d 项护甲属性、%d 项显示名、%d 项附魔书、%d 项纹饰材质、%d 项工具）\n",
			len(foods), len(stackSizes), len(maxDamages), len(repairItems), len(enchantable), len(armorValues), len(displayNames), len(storedEnch), len(trimMaterials), len(tools))
	}
	// 附魔表：附魔定义（注册表 ID = 文件路径字典序）与书架/透光方块标签。
	enchantOrder := generated.entries["minecraft:enchantment"]
	enchantments, err := loadEnchantments(&reader.Reader, enchantOrder)
	if err != nil {
		fatal("读取附魔定义：%v", err)
	}
	enchantIndex := make(map[string]int32, len(enchantOrder))
	for i, name := range enchantOrder {
		enchantIndex[name] = int32(i)
	}
	if err := writeEnchants(filepath.Dir(*outPath), *version, &enchantSource{
		enchants:  enchantments,
		enchIndex: enchantIndex,
		enchTags:  tagEntries(generated.tags["minecraft:enchantment"]),
		blockTags: tagEntries(generated.tags["minecraft:block"]),
		itemIDs:   itemIDs,
		itemTags:  itemTags,
	}); err != nil {
		fatal("写入附魔表：%v", err)
	}
	fmt.Printf("已生成附魔表（%d 个附魔）\n", len(enchantments))
	fmt.Printf("已生成 %s：%d 个同步注册表，%d 个注册表含 tags（其中 %d 个静态注册表使用内置 ID）\n",
		*outPath, len(generated.entries), len(generated.tags), len(generated.staticSizes))
	fmt.Printf("已生成方块状态表（%d 项）、物品表（%d 项）与静态 ID 表（%d 个注册表）\n",
		len(blockStates), len(itemIDs), len(generated.staticIDs))
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "错误："+format+"\n", args...)
	os.Exit(1)
}

type generated struct {
	// entries[注册表名] = 有序条目名
	entries map[string][]string
	// tags[注册表名] = 有序 tag（名 + 条目 ID）
	tags map[string][]resolvedTag
	// staticSizes[注册表名] = 静态注册表的条目数（用于校验标签 ID 范围）
	staticSizes map[string]int32
	// staticIDs[注册表名] = 静态注册表条目 → protocol_id
	staticIDs map[string]map[string]int32
}

type resolvedTag struct {
	name    string
	entries []int32
}

// collect 读取 jar 并收集全部注册表条目与 tags。
func collect(reader *zip.Reader, reports *reportsData) (*generated, error) {
	dirToRegistry := make(map[string]string, len(syncRegistryDirs))
	registryPaths := make([]string, 0, len(syncRegistryDirs))
	for _, item := range syncRegistryDirs {
		dirToRegistry[item.Dir] = item.Name
		registryPaths = append(registryPaths, strings.TrimPrefix(item.Name, "minecraft:"))
	}
	// 按路径长度降序排列，便于 tags 的最长前缀匹配。
	sort.Slice(registryPaths, func(i, j int) bool { return len(registryPaths[i]) > len(registryPaths[j]) })

	entries := make(map[string][]string, len(syncRegistryDirs))
	tagFiles := make(map[string]map[string]rawTag) // 注册表 → tag 名 → 原始内容
	byDir := make(map[string][]string, len(syncRegistryDirs))

	for _, file := range reader.File {
		name := file.Name
		if file.FileInfo().IsDir() || !strings.HasSuffix(name, ".json") {
			continue
		}
		dir := path.Dir(name)
		if registryName, ok := dirToRegistry[dir]; ok {
			base := strings.TrimSuffix(path.Base(name), ".json")
			byDir[registryName] = append(byDir[registryName], "minecraft:"+base)
			continue
		}
		rest, ok := strings.CutPrefix(name, "data/minecraft/tags/")
		if !ok {
			continue
		}
		registryName, tagDir := matchTagRegistry(rest, registryPaths)
		if registryName == "" {
			if !isSkippedTagDir(rest) {
				fmt.Fprintf(os.Stderr, "警告：跳过未知的 tags 目录 %s\n", name)
			}
			continue
		}
		// rest 形如 "<tagDir>/<tagPath>.json"，tagPath 可能含子目录（如 pattern_item/xxx）。
		tagName := "minecraft:" + strings.TrimSuffix(rest[len(tagDir)+1:], ".json")

		content, err := readZipFile(file)
		if err != nil {
			return nil, fmt.Errorf("读取 %s：%w", name, err)
		}
		tag, err := parseTagFile(content)
		if err != nil {
			return nil, fmt.Errorf("解析 %s：%w", name, err)
		}
		if tagFiles[registryName] == nil {
			tagFiles[registryName] = make(map[string]rawTag)
		}
		tagFiles[registryName][tagName] = tag
	}

	// 汇总条目（排序保证确定性）。
	for _, item := range syncRegistryDirs {
		list := byDir[item.Name]
		if len(list) == 0 {
			return nil, fmt.Errorf("注册表 %s 在 jar 中没有数据（版本不匹配？预期目录 %s）", item.Name, item.Dir)
		}
		sort.Strings(list)
		entries[item.Name] = list
	}

	// 静态注册表的条目 ID 来自客户端内置注册表（reports/registries.json）。
	staticSizes := make(map[string]int32, len(staticTagRegistries))
	for _, registryName := range staticTagRegistries {
		ids, err := reports.entryIDs(registryName)
		if err != nil {
			return nil, err
		}
		staticSizes[registryName] = int32(len(ids))
	}
	staticIDs := make(map[string]map[string]int32, len(staticIDRegistries))
	for _, registryName := range staticIDRegistries {
		ids, err := reports.entryIDs(registryName)
		if err != nil {
			return nil, err
		}
		staticIDs[registryName] = ids
	}

	// 展开 tags。
	tags := make(map[string][]resolvedTag, len(tagFiles))
	for registryName, raw := range tagFiles {
		index := make(map[string]int32, len(entries[registryName]))
		if size, ok := staticSizes[registryName]; ok {
			// 静态注册表：条目 ID 是客户端内置的 protocol_id。
			ids, err := reports.entryIDs(registryName)
			if err != nil {
				return nil, err
			}
			for entry, id := range ids {
				if id < 0 || id >= size {
					return nil, fmt.Errorf("注册表 %s 的条目 %s protocol_id %d 超出范围 [0,%d)", registryName, entry, id, size)
				}
				index[entry] = id
			}
		} else {
			for id, entry := range entries[registryName] {
				index[entry] = int32(id)
			}
		}
		resolver := &tagResolver{
			registryName: registryName,
			raw:          raw,
			index:        index,
			memo:         make(map[string][]int32, len(raw)),
			visiting:     make(map[string]bool),
			// 附魔标签保留定义顺序：in_enchanting_table 的顺序决定附魔台随机序列。
			preserveOrder: registryName == "minecraft:enchantment",
		}
		names := make([]string, 0, len(raw))
		for tagName := range raw {
			names = append(names, tagName)
		}
		sort.Strings(names)
		for _, tagName := range names {
			values, err := resolver.resolve(tagName)
			if err != nil {
				return nil, err
			}
			tags[registryName] = append(tags[registryName], resolvedTag{name: tagName, entries: values})
		}
	}

	return &generated{entries: entries, tags: tags, staticSizes: staticSizes, staticIDs: staticIDs}, nil
}

func r1009HasDirPrefix(rest, dir string) bool {
	return len(rest) > len(dir) && rest[len(dir)] == '/' && strings.HasPrefix(rest, dir)
}

func r1009BufWriteInt64(buf *bytes.Buffer, v int64) {
	var tmp [24]byte
	buf.Write(strconv.AppendInt(tmp[:0], v, 10))
}

func r1009BufWriteUint16(buf *bytes.Buffer, v uint16) {
	var tmp [8]byte
	buf.Write(strconv.AppendUint(tmp[:0], uint64(v), 10))
}

func r1009BufWriteFloat32(buf *bytes.Buffer, v float32) {
	var tmp [32]byte
	buf.Write(strconv.AppendFloat(tmp[:0], float64(v), 'g', -1, 32))
}

func r1009BufWriteBool(buf *bytes.Buffer, v bool) {
	if v {
		buf.WriteString("true")
	} else {
		buf.WriteString("false")
	}
}

func r1009BufWriteQuoted(buf *bytes.Buffer, s string) {
	var tmp [64]byte
	buf.Write(strconv.AppendQuote(tmp[:0], s))
}

func r1009StrWriteUint16(b *strings.Builder, v uint16) {
	var tmp [8]byte
	b.Write(strconv.AppendUint(tmp[:0], uint64(v), 10))
}

func r1009StrWriteQuoted(b *strings.Builder, s string) {
	var tmp [64]byte
	b.Write(strconv.AppendQuote(tmp[:0], s))
}

func r1009IsPlayerSlot(slot string) bool {
	switch slot {
	case "head", "chest", "legs", "feet", "offhand":
		return true
	default:
		return false
	}
}

// matchTagRegistry 判断 tags 路径属于哪个注册表，返回注册表名与匹配的目录前缀。
// 优先匹配同步注册表（含 worldgen/biome 等多级路径），再匹配静态注册表。
func matchTagRegistry(rest string, registryPaths []string) (registryName, tagDir string) {
	if matched := matchRegistryPrefix(rest, registryPaths); matched != "" {
		return "minecraft:" + matched, matched
	}
	for dir, registry := range staticTagRegistries {
		if r1009HasDirPrefix(rest, dir) {
			return registry, dir
		}
	}
	return "", ""
}

// isSkippedTagDir 报告 rest 是否属于已知的“不发送”的 tags 目录。
func isSkippedTagDir(rest string) bool {
	for _, dir := range skippedTagDirs {
		if r1009HasDirPrefix(rest, dir) {
			return true
		}
	}
	return false
}

// reportsData 保存服务端数据生成器 reports/registries.json 中的静态注册表条目 ID。
type reportsData struct {
	// registries[注册表名][条目名] = protocol_id
	registries map[string]map[string]int32
}

// loadReports 解析 reports/registries.json。
func loadReports(path string) (*reportsData, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file map[string]struct {
		Entries map[string]struct {
			ProtocolID int32 `json:"protocol_id"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	data := &reportsData{registries: make(map[string]map[string]int32, len(file))}
	for registryName, registry := range file {
		if len(registry.Entries) == 0 {
			continue
		}
		ids := make(map[string]int32, len(registry.Entries))
		for entryName, entry := range registry.Entries {
			ids[entryName] = entry.ProtocolID
		}
		data.registries[registryName] = ids
	}
	return data, nil
}

// entryIDs 返回一个静态注册表的条目 → protocol_id 映射。
func (r *reportsData) entryIDs(registryName string) (map[string]int32, error) {
	ids, ok := r.registries[registryName]
	if !ok {
		return nil, fmt.Errorf("reports 缺少注册表 %s（版本不匹配？）", registryName)
	}
	return ids, nil
}

// loadBlockStates 解析 reports/blocks.json，返回每个方块默认状态的全局 ID。
func loadBlockStates(path string) (map[string]uint16, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file map[string]struct {
		States []struct {
			ID      uint16 `json:"id"`
			Default bool   `json:"default"`
		} `json:"states"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	result := make(map[string]uint16, len(file))
	for name, block := range file {
		found := false
		for _, state := range block.States {
			if state.Default {
				result[name] = state.ID
				found = true
				break
			}
		}
		if !found {
			return nil, fmt.Errorf("方块 %s 没有默认状态", name)
		}
	}
	return result, nil
}

// writeRegistryTables 生成 blocks_generated.go 与 items_generated.go。
func writeRegistryTables(outDir, version string, blockStates map[string]uint16, itemIDs map[string]int32) error {
	if err := writeIDTable(filepath.Join(outDir, "blocks_generated.go"), version, "reports/blocks.json",
		"uint16", "BlockStateIDs", "保存每个方块的默认方块状态全局 ID（客户端内置 ID）。",
		"BlockStateID", "方块", blockStates); err != nil {
		return err
	}
	return writeIDTable(filepath.Join(outDir, "items_generated.go"), version, "reports/registries.json",
		"int32", "ItemIDs", "保存每个物品的注册表 ID（客户端内置 ID）。",
		"ItemID", "物品", itemIDs)
}

// writeIDTable 生成“名称 → 整数 ID”的生成文件（表 + 查询函数）。
func writeIDTable[V ~uint16 | ~int32](outPath, version, source, typeName, varName, varDoc, funcName, kind string, ids map[string]V) error {
	var buf bytes.Buffer
	buf.Grow(len(ids)*40 + 512)
	buf.WriteString(licenseHeader)
	buf.WriteString("// Code generated by tools/genregistries from Minecraft ")
	buf.WriteString(version)
	buf.WriteByte(' ')
	buf.WriteString(source)
	buf.WriteString("; DO NOT EDIT.\n")
	buf.WriteString("//\n")
	buf.WriteString("// 数据来源：官方服务端数据生成器报告，重新生成方式见 tools/genregistries。\n\n")
	buf.WriteString("package registry\n\n")
	buf.WriteString("import \"fmt\"\n\n")
	buf.WriteString("// ")
	buf.WriteString(varName)
	buf.WriteByte(' ')
	buf.WriteString(varDoc)
	buf.WriteByte('\n')
	buf.WriteString("var ")
	buf.WriteString(varName)
	buf.WriteString(" = map[string]")
	buf.WriteString(typeName)
	buf.WriteString("{\n")
	for _, name := range sortedKeys(ids) {
		buf.WriteByte('\t')
		r1009BufWriteQuoted(&buf, name)
		buf.WriteString(": ")
		r1009BufWriteInt64(&buf, int64(ids[name]))
		buf.WriteString(",\n")
	}
	buf.WriteString("}\n\n")
	buf.WriteString("// ")
	buf.WriteString(funcName)
	buf.WriteString(" 返回")
	buf.WriteString(kind)
	buf.WriteString("对应的 ID；未收录时返回错误。\n")
	buf.WriteString("func ")
	buf.WriteString(funcName)
	buf.WriteString("(name string) (")
	buf.WriteString(typeName)
	buf.WriteString(", error) {\n")
	buf.WriteString("\tid, ok := ")
	buf.WriteString(varName)
	buf.WriteString("[name]\n")
	buf.WriteString("\tif !ok {\n")
	buf.WriteString("\t\treturn 0, fmt.Errorf(\"未知")
	buf.WriteString(kind)
	buf.WriteString(" %s\", name)\n")
	buf.WriteString("\t}\n\treturn id, nil\n}\n")

	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return fmt.Errorf("格式化 %s：%w", outPath, err)
	}
	return os.WriteFile(outPath, formatted, 0o644)
}

// writeStaticIDs 生成 static_ids_generated.go：静态注册表条目 → protocol_id 映射。
func writeStaticIDs(outDir, version string, staticIDs map[string]map[string]int32) error {
	est := 512
	for _, entries := range staticIDs {
		est += 48 + len(entries)*40
	}
	var buf bytes.Buffer
	buf.Grow(est)
	buf.WriteString(licenseHeader)
	buf.WriteString("// Code generated by tools/genregistries from Minecraft ")
	buf.WriteString(version)
	buf.WriteString(" reports/registries.json; DO NOT EDIT.\n")
	buf.WriteString("//\n")
	buf.WriteString("// 数据来源：官方服务端数据生成器报告。静态注册表的条目 ID 由客户端内置注册表决定，\n")
	buf.WriteString("// 服务器不能自行编号（如实体类型、音效事件）。\n\n")
	buf.WriteString("package registry\n\n")
	buf.WriteString("// StaticEntryIDs 保存静态注册表（客户端内置 ID）的条目 → protocol_id 映射。\n")
	buf.WriteString("var StaticEntryIDs = map[string]map[string]int32{\n")
	for _, registryName := range sortedKeys(staticIDs) {
		buf.WriteByte('\t')
		r1009BufWriteQuoted(&buf, registryName)
		buf.WriteString(": {\n")
		entries := staticIDs[registryName]
		for _, entry := range sortedKeys(entries) {
			buf.WriteString("\t\t")
			r1009BufWriteQuoted(&buf, entry)
			buf.WriteString(": ")
			r1009BufWriteInt64(&buf, int64(entries[entry]))
			buf.WriteString(",\n")
		}
		buf.WriteString("\t},\n")
	}
	buf.WriteString("}\n")

	outPath := filepath.Join(outDir, "static_ids_generated.go")
	formatted, err := format.Source(buf.Bytes())
	if err != nil {
		return fmt.Errorf("格式化 %s：%w", outPath, err)
	}
	return os.WriteFile(outPath, formatted, 0o644)
}

// foodValue 是一种食物的营养与饱和度（来自物品的 minecraft:food 组件）。
type foodValue struct {
	Nutrition  int32
	Saturation float32
}

// armorValue 是物品的护甲值与韧性（来自 minecraft:attribute_modifiers 组件）。
type armorValue struct {
	Armor     float32
	Toughness float32
}

// combatValue 是物品在主手提供的攻击伤害与攻击速度修饰符数值
// （minecraft:attribute_modifiers 的 attack_damage / attack_speed，
// 仅 add_value；玩家自身基础值 +1 伤害、+4 攻速不包含在内）。
type combatValue struct {
	AttackDamage float32
	AttackSpeed  float32
}

// loadItemComponents 从 reports/items.json 提取食物数值、堆叠上限、耐久上限、修复材料、
// 护甲属性与武器攻击属性。
// 全部数据来自官方服务端数据生成器报告，保证与版本一致。
// repairItems 保留原始条目引用（物品名或 #标签名），由 writeItemComponents 展开。
func loadItemComponents(path string) (map[string]foodValue, map[string]int32, map[string]int32, map[string][]string, map[string]int32, map[string]armorValue, map[string]combatValue, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}
	var file map[string]struct {
		Components map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, nil, nil, nil, nil, nil, nil, err
	}
	foods := make(map[string]foodValue)
	stackSizes := make(map[string]int32)
	maxDamages := make(map[string]int32)
	repairItems := make(map[string][]string)
	enchantable := make(map[string]int32)
	armorValues := make(map[string]armorValue)
	combatValues := make(map[string]combatValue)
	for name, item := range file {
		if raw, ok := item.Components["minecraft:food"]; ok {
			var food struct {
				Nutrition  int32   `json:"nutrition"`
				Saturation float32 `json:"saturation"`
			}
			if err := json.Unmarshal(raw, &food); err != nil {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("解析 %s 的食物组件：%w", name, err)
			}
			foods[name] = foodValue{Nutrition: food.Nutrition, Saturation: food.Saturation}
		}
		if raw, ok := item.Components["minecraft:max_stack_size"]; ok {
			var size int32
			if err := json.Unmarshal(raw, &size); err != nil {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("解析 %s 的堆叠上限：%w", name, err)
			}
			stackSizes[name] = size
		}
		if raw, ok := item.Components["minecraft:max_damage"]; ok {
			var maxDamage int32
			if err := json.Unmarshal(raw, &maxDamage); err != nil {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("解析 %s 的耐久上限：%w", name, err)
			}
			maxDamages[name] = maxDamage
		}
		if raw, ok := item.Components["minecraft:repairable"]; ok {
			var repairable struct {
				Items json.RawMessage `json:"items"`
			}
			if err := json.Unmarshal(raw, &repairable); err != nil {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("解析 %s 的修复材料：%w", name, err)
			}
			items, err := parseItemList(repairable.Items)
			if err != nil {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("解析 %s 的修复材料条目：%w", name, err)
			}
			repairItems[name] = items
		}
		if raw, ok := item.Components["minecraft:enchantable"]; ok {
			var ench struct {
				Value int32 `json:"value"`
			}
			if err := json.Unmarshal(raw, &ench); err != nil {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("解析 %s 的附魔能力：%w", name, err)
			}
			enchantable[name] = ench.Value
		}
		if raw, ok := item.Components["minecraft:attribute_modifiers"]; ok {
			var modifiers []struct {
				Type      string  `json:"type"`
				Amount    float64 `json:"amount"`
				Operation string  `json:"operation"`
			}
			if err := json.Unmarshal(raw, &modifiers); err != nil {
				return nil, nil, nil, nil, nil, nil, nil, fmt.Errorf("解析 %s 的属性修饰符：%w", name, err)
			}
			value := armorValue{}
			combat := combatValues[name]
			for _, modifier := range modifiers {
				if modifier.Operation != "add_value" {
					continue
				}
				switch modifier.Type {
				case "minecraft:armor":
					value.Armor += float32(modifier.Amount)
				case "minecraft:armor_toughness":
					value.Toughness += float32(modifier.Amount)
				case "minecraft:attack_damage":
					combat.AttackDamage += float32(modifier.Amount)
				case "minecraft:attack_speed":
					combat.AttackSpeed += float32(modifier.Amount)
				}
			}
			if value.Armor > 0 || value.Toughness > 0 {
				armorValues[name] = value
			}
			if combat.AttackDamage != 0 || combat.AttackSpeed != 0 {
				combatValues[name] = combat
			}
		}
	}
	return foods, stackSizes, maxDamages, repairItems, enchantable, armorValues, combatValues, nil
}

// loadTrimMaterials 从 reports/items.json 提取物品 → 纹饰材质映射
// （minecraft:provides_trim_material 组件；如 gold_ingot → minecraft:gold）。
func loadTrimMaterials(path string) (map[string]string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file map[string]struct {
		Components map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	materials := make(map[string]string)
	for name, item := range file {
		raw, ok := item.Components["minecraft:provides_trim_material"]
		if !ok {
			continue
		}
		var material string
		if err := json.Unmarshal(raw, &material); err != nil {
			return nil, fmt.Errorf("解析 %s 的纹饰材质：%w", name, err)
		}
		materials[name] = material
	}
	return materials, nil
}

// parseItemList 解析组件数据中的物品（或标签）引用，支持单值与数组两种形式。
func parseItemList(raw json.RawMessage) ([]string, error) {
	var single string
	if err := json.Unmarshal(raw, &single); err == nil {
		return []string{single}, nil
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil {
		return list, nil
	}
	return nil, fmt.Errorf("既不是字符串也不是字符串数组：%s", string(raw))
}

// loadItemDisplayNames 生成「物品注册名 → 服务端悬停名」表。
//
// 服务端物品悬停名 = 物品的 minecraft:item_name 组件（全部物品均为 translate
// 键）在服务端语言文件（jar 内 assets/minecraft/lang/en_us.json）中的译文。
// 铁砧重命名需要用它与玩家输入比较（原版 ItemStack.getHoverName().getString()）。
func loadItemDisplayNames(reader *zip.Reader, itemsPath string) (map[string]string, error) {
	langFile, err := reader.Open("assets/minecraft/lang/en_us.json")
	if err != nil {
		return nil, fmt.Errorf("打开语言文件：%w", err)
	}
	defer langFile.Close()
	var lang map[string]string
	if err := json.NewDecoder(langFile).Decode(&lang); err != nil {
		return nil, fmt.Errorf("解析语言文件：%w", err)
	}
	content, err := os.ReadFile(itemsPath)
	if err != nil {
		return nil, err
	}
	var file map[string]struct {
		Components map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	names := make(map[string]string, len(file))
	for name, item := range file {
		raw, ok := item.Components["minecraft:item_name"]
		if !ok {
			continue
		}
		var ref struct {
			Translate string `json:"translate"`
		}
		if err := json.Unmarshal(raw, &ref); err != nil {
			return nil, fmt.Errorf("解析 %s 的物品名组件：%w", name, err)
		}
		if ref.Translate == "" {
			return nil, fmt.Errorf("物品 %s 的物品名不是纯翻译键", name)
		}
		// 与 Language.getOrDefault 一致：缺翻译时使用翻译键本身。
		if translated, ok := lang[ref.Translate]; ok {
			names[name] = translated
		} else {
			names[name] = ref.Translate
		}
	}
	return names, nil
}

// loadStoredEnchantmentItems 返回携带 minecraft:stored_enchantments 组件的物品集合
// （1.21.11 为附魔书；用于铁砧的附魔书判定 rightIsBook）。
func loadStoredEnchantmentItems(itemsPath string) (map[string]bool, error) {
	content, err := os.ReadFile(itemsPath)
	if err != nil {
		return nil, err
	}
	var file map[string]struct {
		Components map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	result := make(map[string]bool)
	for name, item := range file {
		if _, ok := item.Components["minecraft:stored_enchantments"]; ok {
			result[name] = true
		}
	}
	return result, nil
}

// loadEquippableSlots 从 reports/items.json 提取【可由玩家装备】的物品 → 装备槽名
// （minecraft:equippable 组件的 slot：head/chest/legs/feet/offhand）。
// allowed_entities 不含玩家（或缺席之外的限制）的物品被排除：马铠/狼铠/挽具为 body、
// 鞍为 saddle，玩家均无法装备（对照 LivingEntity.getEquipmentSlotForItem +
// canUseSlot：玩家只支持 mainhand/offhand/feet/legs/chest/head）。
func loadEquippableSlots(path string) (map[string]string, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var file map[string]struct {
		Components map[string]json.RawMessage `json:"components"`
	}
	if err := json.Unmarshal(content, &file); err != nil {
		return nil, err
	}
	result := make(map[string]string)
	for name, item := range file {
		raw, ok := item.Components["minecraft:equippable"]
		if !ok {
			continue
		}
		var eq struct {
			Slot            string          `json:"slot"`
			AllowedEntities json.RawMessage `json:"allowed_entities"`
		}
		if err := json.Unmarshal(raw, &eq); err != nil {
			return nil, fmt.Errorf("解析 %s 的装备组件：%w", name, err)
		}
		if !r1009IsPlayerSlot(eq.Slot) {
			continue
		}
		if len(eq.AllowedEntities) > 0 {
			allowed, err := parseItemList(eq.AllowedEntities)
			if err != nil {
				return nil, fmt.Errorf("解析 %s 的 allowed_entities：%w", name, err)
			}
			player := false
			for _, entry := range allowed {
				if entry == "minecraft:player" {
					player = true
					break
				}
			}
			if !player {
				continue
			}
		}
		result[name] = eq.Slot
	}
	return result, nil
}
