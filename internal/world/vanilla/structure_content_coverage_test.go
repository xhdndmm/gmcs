//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"sort"
	"strconv"
	"strings"
	"testing"

	"gmcs/internal/registry"
)

// 本文件对内置数据做覆盖矩阵检查：processor_list 里的每种 processor_type、
// 模板里的每种方块实体、模板引用的每张战利品表都必须有明确的运行时归属。
// 数据升级出现代码未跟上的条目时测试失败，而不是静默退化；已经确认的近似与
// 缺口集中写在表格里（见 blockEntityTypeBridgeGaps / lootFunctionSupport 等），
// 不假装支持。

// processorRuntimePaths 记录 applyProcessorList 里每种 processor_type 的处理
// 路径。TestStructureContentCoverageProcessorTypes 会把本表与代码的 switch
// 分支双向比对，因此“表里声明支持、代码没有分支”同样会失败。
var processorRuntimePaths = map[string]string{
	"minecraft:block_rot":            "按 integrity 概率把 rottable_blocks 换成空气",
	"minecraft:protected_blocks":     "记录保护集合，放置时世界方块命中则跳过模板方块",
	"minecraft:block_ignore":         "把 blocks 列出的方块换成空气",
	"minecraft:rule":                 "记录到 template.rules，放置时按 input/location 谓词改写并应用 block_entity_modifier",
	"minecraft:capped":               "解包 delegate（rule）并按 limit 限制改写次数",
	"minecraft:block_age":            "按 mossiness 概率把石砖系列裂纹/苔藓化",
	"minecraft:blackstone_replace":   "把石砖/圆石系列替换为黑石变体",
	"minecraft:jigsaw_replacement":   "按模板 NBT final_state 替换 jigsaw 方块",
	"minecraft:lava_submerged_block": "记录标志，放置时目标位置为熔岩则改黑曜石",
	"minecraft:gravity":              "记录高度图吸附兼容标志",
	"minecraft:nop":                  "无操作占位处理器",
}

// applyProcessorListSwitchCases 用 go/ast 读出 applyProcessorList 中
// qualify(processor.Type) switch 的 case 标签，返回排序后的列表。
func applyProcessorListSwitchCases(t *testing.T) []string {
	t.Helper()
	file, err := parser.ParseFile(token.NewFileSet(), "structure_processors.go", nil, 0)
	if err != nil {
		t.Fatalf("解析 structure_processors.go 失败：%v", err)
	}
	found := false
	cases := map[string]struct{}{}
	for _, decl := range file.Decls {
		fn, ok := decl.(*ast.FuncDecl)
		if !ok || fn.Name == nil || fn.Name.Name != "applyProcessorList" {
			continue
		}
		found = true
		ast.Inspect(fn, func(node ast.Node) bool {
			clause, ok := node.(*ast.CaseClause)
			if !ok {
				return true
			}
			for _, expr := range clause.List {
				literal, ok := expr.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					continue
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					t.Fatalf("case 标签 %s 无法解析：%v", literal.Value, err)
				}
				cases[value] = struct{}{}
			}
			return true
		})
	}
	if !found {
		t.Fatal("structure_processors.go 中找不到 applyProcessorList")
	}
	result := make([]string, 0, len(cases))
	for name := range cases {
		result = append(result, name)
	}
	sort.Strings(result)
	return result
}

func sortedStringKeys[V any](values map[string]V) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

// TestStructureContentCoverageProcessorTypes 枚举内置数据里出现的全部
// processor_type（含 capped 的 delegate），要求每种都在 processorRuntimePaths
// 里有运行时路径，并与 applyProcessorList 的 switch 分支逐一对应。
func TestStructureContentCoverageProcessorTypes(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	delegateCounts := map[string]int{}
	emptyLists := 0
	lists := sortedStringKeys(data.ProcessorLists)
	for _, name := range lists {
		var list encodedProcessorList
		if err := json.Unmarshal(data.ProcessorLists[name], &list); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(list.Processors) == 0 {
			// minecraft:empty 是合法的空 processor_list。
			emptyLists++
			continue
		}
		for _, processor := range list.Processors {
			processorType := qualify(processor.Type)
			counts[processorType]++
			if processorType != "minecraft:capped" {
				continue
			}
			var delegate encodedProcessor
			if err := json.Unmarshal(processor.Delegate, &delegate); err != nil {
				t.Fatalf("%s: capped 的 delegate 无法解析：%v", name, err)
			}
			delegateCounts[qualify(delegate.Type)]++
		}
	}
	if len(counts) == 0 {
		t.Fatal("内置 processor_list 数据为空")
	}
	var unknown []string
	for processorType := range counts {
		if _, ok := processorRuntimePaths[processorType]; !ok {
			unknown = append(unknown, "processor_type "+processorType)
		}
	}
	for processorType := range delegateCounts {
		if _, ok := processorRuntimePaths[processorType]; !ok {
			unknown = append(unknown, "capped delegate "+processorType)
		}
	}
	sort.Strings(unknown)
	if len(unknown) > 0 {
		t.Fatalf("内置 processor_list 出现没有运行时路径的类型：%v（数据计数 %v，delegate 计数 %v）",
			unknown, counts, delegateCounts)
	}
	branches := applyProcessorListSwitchCases(t)
	declared := sortedStringKeys(processorRuntimePaths)
	if strings.Join(branches, ",") != strings.Join(declared, ",") {
		t.Fatalf("applyProcessorList 的 switch 分支 %v 与覆盖表 %v 不一致", branches, declared)
	}
	t.Logf("processor_list 共 %d 个（其中 %d 个是空列表），出现的 processor_type：", len(lists), emptyLists)
	for _, processorType := range declared {
		t.Logf("  %s：%s（数据中出现 %d 次，作为 capped delegate %d 次）",
			processorType, processorRuntimePaths[processorType], counts[processorType], delegateCounts[processorType])
	}
}

// coverageProcessorTemplate 是处理器行为测试用的小模板：stone + dirt 两个方块。
func coverageProcessorTemplate() *structureTemplate {
	return &structureTemplate{
		Size:    [3]int{2, 1, 1},
		Palette: []SurfaceBlock{{Name: "minecraft:stone"}, {Name: "minecraft:dirt"}},
		Blocks: []templateBlock{
			{Pos: [3]int{0, 0, 0}, State: 0},
			{Pos: [3]int{1, 0, 0}, State: 1},
		},
	}
}

// coverageProcessorRuntime 用注入的 processor_list 构造运行时：applyProcessorList
// 只读 data.ProcessorLists，其余字段对行为测试无意义。
func coverageProcessorRuntime(t *testing.T, processorList string) *structureRuntime {
	t.Helper()
	return &structureRuntime{data: &structureData{
		ProcessorLists: map[string]json.RawMessage{"minecraft:coverage": json.RawMessage(processorList)},
	}}
}

// coverageBlockNames 返回模板方块按调色板解析出的名字；非法状态记为 "<invalid>"。
func coverageBlockNames(template *structureTemplate) []string {
	names := make([]string, 0, len(template.Blocks))
	for _, block := range template.Blocks {
		if block.State < 0 || block.State >= len(template.Palette) {
			names = append(names, "<invalid>")
			continue
		}
		names = append(names, template.Palette[block.State].Name)
	}
	return names
}

func coverageAirWorld(int, int, int) SurfaceBlock {
	return SurfaceBlock{Name: "minecraft:air"}
}

// coverageRuleBody 是一条 always_true → gold_block 的 rule processor。
const coverageRuleBody = `{"input_predicate":{"predicate_type":"minecraft:always_true"},` +
	`"location_predicate":{"predicate_type":"minecraft:always_true"},` +
	`"output_state":{"Name":"minecraft:gold_block"}}`

// TestStructureContentCoverageProcessorRuntime 用注入的 processor_list 逐类型
// 驱动 applyProcessorList，确认每种 processor_type 真的改写模板（或记录成
// 放置阶段规则），而不只是存在一个 case 标签。
func TestStructureContentCoverageProcessorRuntime(t *testing.T) {
	apply := func(t *testing.T, processorList string) *structureTemplate {
		t.Helper()
		processed := coverageProcessorRuntime(t, processorList).
			applyProcessorList(coverageProcessorTemplate(), "minecraft:coverage", newLegacyRandom(1))
		if processed == nil {
			t.Fatal("applyProcessorList 返回 nil")
		}
		if len(processed.Blocks) != 2 {
			t.Fatalf("处理后方块数 = %d，期望 2", len(processed.Blocks))
		}
		return processed
	}

	t.Run("block_rot", func(t *testing.T) {
		processed := apply(t, `{"processors":[{"processor_type":"minecraft:block_rot",`+
			`"integrity":0.0,"rottable_blocks":["minecraft:stone"]}]}`)
		if got := strings.Join(coverageBlockNames(processed), ","); got != "minecraft:air,minecraft:dirt" {
			t.Fatalf("block_rot 结果 = %s，期望 stone 被替换为空气", got)
		}
	})

	t.Run("protected_blocks", func(t *testing.T) {
		processed := apply(t, `{"processors":[{"processor_type":"minecraft:protected_blocks",`+
			`"value":"minecraft:stone"}]}`)
		// protected_blocks 是放置时保护处理器：不预先删除模板方块，只记录保护集合。
		if got := strings.Join(coverageBlockNames(processed), ","); got != "minecraft:stone,minecraft:dirt" {
			t.Fatalf("protected_blocks 结果 = %s，期望模板方块保持不变", got)
		}
		if len(processed.protectedBlocks) != 1 {
			t.Fatalf("protected_blocks 保护集合数量 = %d, want 1", len(processed.protectedBlocks))
		}
	})

	t.Run("block_ignore", func(t *testing.T) {
		processed := apply(t, `{"processors":[{"processor_type":"minecraft:block_ignore",`+
			`"blocks":["minecraft:dirt"]}]}`)
		if got := strings.Join(coverageBlockNames(processed), ","); got != "minecraft:stone,minecraft:air" {
			t.Fatalf("block_ignore 结果 = %s，期望 dirt 被替换为空气", got)
		}
	})

	t.Run("rule", func(t *testing.T) {
		processed := apply(t, `{"processors":[{"processor_type":"minecraft:rule","rules":[`+coverageRuleBody+`]}]}`)
		if len(processed.rules) != 1 {
			t.Fatalf("rule 数 = %d，期望 1", len(processed.rules))
		}
		rule := processed.rules[0]
		if rule.Output == nil || rule.Output.Name != "minecraft:gold_block" || rule.Limit != 0 {
			t.Fatalf("rule = %+v，期望无上限的 gold_block 输出", rule)
		}
		limits := map[int]int{}
		state := applyTemplateRules(processed, SurfaceBlock{Name: "minecraft:stone"}, coverageAirWorld, 0, 0, 0, limits)
		if state.Name != "minecraft:gold_block" {
			t.Fatalf("applyTemplateRules 结果 = %s，期望 minecraft:gold_block", state.Name)
		}
	})

	t.Run("capped", func(t *testing.T) {
		processed := apply(t, `{"processors":[{"processor_type":"minecraft:capped","limit":1,`+
			`"delegate":{"processor_type":"minecraft:rule","rules":[`+coverageRuleBody+`]}}]}`)
		if len(processed.rules) != 1 {
			t.Fatalf("capped 解包出的 rule 数 = %d，期望 1", len(processed.rules))
		}
		if limit := processed.rules[0].Limit; limit != 1 {
			t.Fatalf("capped 的 limit = %d，期望 1", limit)
		}
		limits := map[int]int{}
		first := applyTemplateRules(processed, SurfaceBlock{Name: "minecraft:stone"}, coverageAirWorld, 0, 0, 0, limits)
		second := applyTemplateRules(processed, SurfaceBlock{Name: "minecraft:stone"}, coverageAirWorld, 1, 0, 0, limits)
		if first.Name != "minecraft:gold_block" || second.Name != "minecraft:stone" {
			t.Fatalf("capped 两次结果 = %s/%s，期望 gold_block/stone（第二次已达上限）", first.Name, second.Name)
		}
	})
}

// TestStructureContentCoverageProcessorListsApply 把每个内置 processor_list 都
// 应用到同一个模板上，确认数据形态不会让处理器产生非法调色板下标。
func TestStructureContentCoverageProcessorListsApply(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	runtime, err := loadStructureRuntime()
	if err != nil {
		t.Fatal(err)
	}
	names := sortedStringKeys(data.ProcessorLists)
	for _, name := range names {
		processed := runtime.applyProcessorList(coverageProcessorTemplate(), name, newLegacyRandom(7))
		if processed == nil {
			t.Fatalf("%s：applyProcessorList 返回 nil", name)
		}
		if len(processed.Blocks) != 2 {
			t.Fatalf("%s：处理后方块数 = %d，期望 2", name, len(processed.Blocks))
		}
		for _, block := range processed.Blocks {
			if block.State < 0 || block.State >= len(processed.Palette) {
				t.Fatalf("%s：方块状态 %d 越界（调色板 %d 项）", name, block.State, len(processed.Palette))
			}
		}
	}
	t.Logf("已把 %d 个内置 processor_list 应用到测试模板", len(names))
}

// blockEntityCoverage 记录模板方块实体在生成阶段的处理归类。
// parsed 表示 generatedBlockEntityFromNBT 会为该方块保留初始数据；gap 记录
// 未保留的字段或丢弃原因（parsed=true 时可以为空）。
type blockEntityCoverage struct {
	parsed bool
	gap    string
}

// templateBlockEntityCoverage 按模板 NBT 的 id 归类方块实体。模板出现新类型
// （数据升级）时 TestStructureContentCoverageBlockEntityTypes 会失败，必须在
// 这里补一条归类与缺口说明，不允许静默丢弃。
var templateBlockEntityCoverage = map[string]blockEntityCoverage{
	"minecraft:chest":         {parsed: true},
	"minecraft:trapped_chest": {parsed: true},
	"minecraft:barrel":        {parsed: true},
	"minecraft:dispenser":     {parsed: true},
	"minecraft:hopper":        {parsed: true},
	"minecraft:furnace":       {parsed: true, gap: "lit_time_remaining/cooking_* 等烧炼进度未保留"},
	"minecraft:blast_furnace": {parsed: true, gap: "同 furnace：烧炼进度未保留"},
	"minecraft:smoker":        {parsed: true, gap: "同 furnace：烧炼进度未保留"},
	"minecraft:brewing_stand": {parsed: true, gap: "BrewTime/Fuel 未保留"},
	"minecraft:lectern":       {parsed: true, gap: "模板 NBT 只有 id（无书页数据）"},
	"minecraft:decorated_pot": {parsed: true, gap: "sherds 未保留，只用 LootTable"},
	"minecraft:mob_spawner":   {parsed: true, gap: "SpawnPotentials/SpawnCount/SpawnRange/MaxNearbyEntities/RequiredPlayerRange 未保留"},
	"minecraft:sign":          {parsed: true},
	// 以下类型的模板 NBT 只有 id 或只有生成阶段用不到的字段。
	"minecraft:bed":             {parsed: false, gap: "床的颜色在方块状态里，NBT 只有 id，无信息损失"},
	"minecraft:bell":            {parsed: false, gap: "NBT 只有 id，无信息损失"},
	"minecraft:ender_chest":     {parsed: false, gap: "NBT 只有 id，无信息损失"},
	"minecraft:sculk_sensor":    {parsed: false, gap: "NBT 只有 id，无信息损失"},
	"minecraft:skull":           {parsed: false, gap: "NBT 只有 id，无信息损失"},
	"minecraft:comparator":      {parsed: false, gap: "OutputSignal 未保留（结构生成时无意义）"},
	"minecraft:campfire":        {parsed: false, gap: "Items/CookingTimes 未接；当前数据 Items 为空"},
	"minecraft:banner":          {parsed: false, gap: "patterns/components 未保留：结构中的旗帜图案会丢失"},
	"minecraft:trial_spawner":   {parsed: false, gap: "normal_config/ominous_config 未接：试炼刷怪笼没有运行时状态"},
	"minecraft:vault":           {parsed: false, gap: "config.loot_table/key_item 未接：宝库没有运行时状态"},
	"minecraft:jigsaw":          {parsed: false, gap: "jigsaw 方块由 placeTemplate 换成 final_state，不生成方块实体"},
	"minecraft:structure_block": {parsed: false, gap: "结构方块的 marker 由 placeStructureMarker 解释，不生成方块实体"},
}

// blockEntityTypeBridgeGap 报告 GeneratedBlockEntity.Type 能否直接在
// minecraft:block_entity_type 注册表中解析。不能解析时，internal/world 的
// 生成桥接层（registry.StaticEntryID）会直接丢弃该方块实体。
// 返回的说明用于在测试日志里登记这个已知缺口。
func blockEntityTypeBridgeGap(entityType string) (string, bool) {
	if _, ok := registry.StaticEntryID("minecraft:block_entity_type", entityType); ok {
		return "", false
	}
	switch {
	case entityType == "minecraft:spawner":
		return "block_entity_type 注册名是 minecraft:mob_spawner", true
	case strings.HasSuffix(entityType, "_hanging_sign"):
		return "block_entity_type 注册名是 minecraft:hanging_sign", true
	case strings.HasSuffix(entityType, "_sign"):
		return "block_entity_type 注册名是 minecraft:sign", true
	case entityType == "minecraft:bee_nest":
		return "block_entity_type 注册名是 minecraft:beehive", true
	}
	return "", false
}

// blockEntityObservation 是某模板里出现的一个方块实体。
type blockEntityObservation struct {
	template  string
	blockName string
	nbtID     string
	data      nbtCompound
}

// TestStructureContentCoverageBlockEntityTypes 扫描全部内置模板，按 NBT id
// 归类方块实体，并断言：(1) 每个类型都在归类表里；(2) 归类表的 parsed 结论与
// generatedBlockEntityFromNBT 的实际行为一致；(3) 关键字段（战利品表、容器
// 物品、刷怪笼、告示牌）被原样保留；(4) Type 不能解析为 block_entity_type 时
// 必须在已知桥接缺口清单里。
func TestStructureContentCoverageBlockEntityTypes(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	observations := make([]blockEntityObservation, 0, 1024)
	blocksByType := map[string]map[string]int{}
	itemsWithComponents := 0
	for _, name := range sortedStringKeys(data.Templates) {
		template, err := data.ParsedTemplate(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, block := range template.Blocks {
			if len(block.NBT) == 0 {
				continue
			}
			nbtID, ok := nbtStringValue(block.NBT["id"])
			if !ok || nbtID == "" {
				t.Fatalf("%s：坐标 %v 的 NBT 没有 id", name, block.Pos)
			}
			blockName := "<invalid>"
			if block.State >= 0 && block.State < len(template.Palette) {
				blockName = template.Palette[block.State].Name
			}
			nbtID = qualify(nbtID)
			observations = append(observations, blockEntityObservation{
				template: name, blockName: blockName, nbtID: nbtID, data: block.NBT,
			})
			if blocksByType[nbtID] == nil {
				blocksByType[nbtID] = map[string]int{}
			}
			blocksByType[nbtID][blockName]++
		}
	}
	if len(observations) == 0 {
		t.Fatal("内置模板没有携带方块实体")
	}

	var unknown, stale []string
	for nbtID := range blocksByType {
		if _, ok := templateBlockEntityCoverage[nbtID]; !ok {
			unknown = append(unknown, nbtID)
		}
	}
	for nbtID := range templateBlockEntityCoverage {
		if _, ok := blocksByType[nbtID]; !ok {
			stale = append(stale, nbtID)
		}
	}
	sort.Strings(unknown)
	sort.Strings(stale)
	if len(unknown) > 0 {
		t.Fatalf("模板出现未归类的方块实体：%v（需要在 templateBlockEntityCoverage 登记处理方式与缺口）", unknown)
	}
	if len(stale) > 0 {
		t.Fatalf("templateBlockEntityCoverage 有数据中已不存在的条目：%v", stale)
	}

	bridgeGaps := map[string]string{}
	for _, observation := range observations {
		coverage := templateBlockEntityCoverage[observation.nbtID]
		entity, ok := generatedBlockEntityFromNBT(observation.blockName, observation.data)
		if ok != coverage.parsed {
			t.Fatalf("%s：%s(%s) 的 generatedBlockEntityFromNBT = %v，归类表声明 %v",
				observation.template, observation.blockName, observation.nbtID, ok, coverage.parsed)
		}
		if !ok {
			if coverage.gap == "" {
				t.Fatalf("%s(%s) 未解析但归类表没有记录缺口", observation.blockName, observation.nbtID)
			}
			continue
		}
		if entity.Data == nil {
			t.Fatalf("%s(%s) 解析后丢失原始 NBT", observation.blockName, observation.nbtID)
		}
		checkGeneratedBlockEntityFields(t, observation, entity)
		if rawItems, ok := observation.data["Items"].([]any); ok {
			for _, raw := range rawItems {
				item, ok := nbtCompoundValue(raw)
				if !ok {
					continue
				}
				if _, ok := item["components"]; ok {
					itemsWithComponents++
				}
			}
		}
		if reason, gap := blockEntityTypeBridgeGap(entity.Type); gap {
			bridgeGaps[entity.Type] = reason
		}
	}

	if len(bridgeGaps) > 0 {
		names := sortedStringKeys(bridgeGaps)
		t.Logf("已知桥接缺口（internal/world 生成桥接层查 block_entity_type 失败会丢弃，本次范围外修复）：")
		for _, name := range names {
			t.Logf("  %s：%s", name, bridgeGaps[name])
		}
	}
	if itemsWithComponents == 0 {
		t.Fatal("模板物品没有 components，物品组件缺口说明需要更新")
	}
	t.Logf("已知缺口：GeneratedItem 只有名字与数量，模板物品的 Slot 槽位号与 components（%d 项带组件，如药水内容）不保留", itemsWithComponents)

	t.Logf("模板方块实体覆盖（NBT id → 出现过的方块名）：")
	for _, nbtID := range sortedStringKeys(blocksByType) {
		coverage := templateBlockEntityCoverage[nbtID]
		names := sortedStringKeys(blocksByType[nbtID])
		state := "已解析"
		if !coverage.parsed {
			state = "未解析"
		}
		t.Logf("  %s（%s）：%s", nbtID, state, strings.Join(names, ", "))
	}
}

// checkGeneratedBlockEntityFields 逐字段断言已解析的方块实体保留了关键数据。
func checkGeneratedBlockEntityFields(t *testing.T, observation blockEntityObservation, entity GeneratedBlockEntity) {
	t.Helper()
	where := observation.template + "/" + observation.blockName
	if rawTable, ok := nbtStringValue(observation.data["LootTable"]); ok {
		if entity.LootTable != qualify(rawTable) {
			t.Fatalf("%s：LootTable = %q，期望 %q", where, entity.LootTable, qualify(rawTable))
		}
	} else if entity.LootTable != "" {
		t.Fatalf("%s：没有 LootTable 字段却解析出 %q", where, entity.LootTable)
	}
	expectedItems := 0
	if rawItems, ok := observation.data["Items"].([]any); ok {
		for _, raw := range rawItems {
			item, ok := nbtCompoundValue(raw)
			if !ok {
				t.Fatalf("%s：Items 条目不是 compound", where)
			}
			name, _ := nbtStringValue(item["id"])
			if name == "" || nbtIntValue(item["count"]) <= 0 {
				continue
			}
			expectedItems++
		}
	}
	if len(entity.Items) != expectedItems {
		t.Fatalf("%s：Items = %d 项，期望 %d 项", where, len(entity.Items), expectedItems)
	}
	for _, item := range entity.Items {
		if item.Count <= 0 || item.Count > 64 {
			t.Fatalf("%s：物品 %s 数量 %d 非法", where, item.Name, item.Count)
		}
	}
	if rawItems, ok := observation.data["Items"].([]any); ok && len(rawItems) > 0 {
		first, ok := nbtCompoundValue(rawItems[0])
		if !ok {
			t.Fatalf("%s：Items 条目不是 compound", where)
		}
		// 缺口清单必须与数据一致：模板物品带 Slot 槽位号，而 GeneratedItem 没有
		// 槽位字段，容器内容按顺序填充而不是落回原槽位。
		if _, ok := first["Slot"]; !ok {
			t.Fatalf("%s：Items 条目没有 Slot，槽位缺口说明需要更新", where)
		}
	}
	if observation.nbtID == "minecraft:mob_spawner" {
		spawnData, ok := nbtCompoundValue(observation.data["SpawnData"])
		if !ok {
			t.Fatalf("%s：刷怪笼缺少 SpawnData", where)
		}
		spawnEntity, ok := nbtCompoundValue(spawnData["entity"])
		if !ok {
			t.Fatalf("%s：刷怪笼 SpawnData 缺少 entity", where)
		}
		entityID, _ := nbtStringValue(spawnEntity["id"])
		if entity.SpawnerEntity != qualify(entityID) {
			t.Fatalf("%s：SpawnerEntity = %q，期望 %q", where, entity.SpawnerEntity, qualify(entityID))
		}
		if entity.SpawnerDelay != nbtIntValue(observation.data["Delay"]) ||
			entity.SpawnerMinDelay != nbtIntValue(observation.data["MinSpawnDelay"]) ||
			entity.SpawnerMaxDelay != nbtIntValue(observation.data["MaxSpawnDelay"]) {
			t.Fatalf("%s：刷怪笼延迟 = %d/%d/%d，与 NBT 不一致", where,
				entity.SpawnerDelay, entity.SpawnerMinDelay, entity.SpawnerMaxDelay)
		}
	}
	if observation.nbtID == "minecraft:sign" {
		for side, text := range map[string][4]string{"front_text": entity.FrontText, "back_text": entity.BackText} {
			want := signTemplateLines(observation.data, side)
			for index, line := range text {
				if strings.Contains(line, `"`) {
					t.Fatalf("%s：%s 第 %d 行保留了未解析的 JSON 引号：%q", where, side, index+1, line)
				}
				if want[index] != "" && !strings.Contains(line, want[index]) {
					t.Fatalf("%s：%s 第 %d 行 = %q，期望包含模板文本 %q", where, side, index+1, line, want[index])
				}
			}
		}
		if !hasSignText(observation.data) && (entity.FrontText != [4]string{} || entity.BackText != [4]string{}) {
			t.Fatalf("%s：NBT 没有文本却解析出 %v/%v", where, entity.FrontText, entity.BackText)
		}
		if got := signMessagesField(observation.data, "front_text", "filtered_messages"); got != entity.SignFrontFiltered {
			t.Fatalf("%s：front_text.filtered_messages = %v，期望 %v", where, entity.SignFrontFiltered, got)
		}
		if got := signMessagesField(observation.data, "back_text", "filtered_messages"); got != entity.SignBackFiltered {
			t.Fatalf("%s：back_text.filtered_messages = %v，期望 %v", where, entity.SignBackFiltered, got)
		}
	}
}

// signTemplateLines 独立地从模板 NBT 取出一侧 4 行文本，作为生成结果的对拍
// 依据（compound 取 text 字段，字符串取纯字符串或 JSON 的 text）。
func signTemplateLines(data nbtCompound, side string) [4]string {
	var result [4]string
	text, ok := nbtCompoundValue(data[side])
	if !ok {
		return result
	}
	messages, ok := text["messages"].([]any)
	if !ok {
		return result
	}
	for index := 0; index < len(messages) && index < 4; index++ {
		switch message := messages[index].(type) {
		case nbtCompound:
			result[index], _ = nbtStringValue(message["text"])
		case string:
			var component struct {
				Text string `json:"text"`
			}
			if json.Unmarshal([]byte(message), &component) == nil {
				result[index] = component.Text
				continue
			}
			result[index] = message
		}
	}
	return result
}

// hasSignText 报告告示牌 NBT 的 messages 是否有非空文本。
func hasSignText(data nbtCompound) bool {
	for _, side := range []string{"front_text", "back_text"} {
		for _, line := range signMessages(data, side) {
			if line != "" {
				return true
			}
		}
	}
	return false
}

// TestStructureContentCoverageSpawnerRoundTrip 验证刷怪笼 NBT 往返（代码实际
// 支持的字段），并把数据里存在但未接入的字段显式记录为缺口。
func TestStructureContentCoverageSpawnerRoundTrip(t *testing.T) {
	input := nbtCompound{
		"id": "minecraft:mob_spawner",
		"SpawnData": nbtCompound{"entity": nbtCompound{
			"id":  "minecraft:silverfish",
			"Pos": []any{float64(0), float64(0), float64(0)},
		}},
		"Delay":               int16(0),
		"MinSpawnDelay":       int32(200),
		"MaxSpawnDelay":       int32(800),
		"SpawnCount":          int32(4),
		"SpawnRange":          int32(4),
		"RequiredPlayerRange": int32(16),
		"SpawnPotentials": []any{nbtCompound{"weight": int32(1), "data": nbtCompound{
			"entity": nbtCompound{"id": "minecraft:silverfish"},
		}}},
	}
	entity, ok := generatedBlockEntityFromNBT("minecraft:spawner", input)
	if !ok {
		t.Fatal("minecraft:spawner 未被识别为方块实体")
	}
	if entity.SpawnerEntity != "minecraft:silverfish" ||
		entity.SpawnerDelay != 0 || entity.SpawnerMinDelay != 200 || entity.SpawnerMaxDelay != 800 {
		t.Fatalf("刷怪笼解析 = %+v", entity)
	}
	if entity.Data == nil {
		t.Fatal("刷怪笼未保留原始 NBT")
	}

	// 真实模板：堡垒遗迹熔岩池的岩浆怪刷怪笼。
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	template, err := data.ParsedTemplate("minecraft:bastion/treasure/bases/lava_basin")
	if err != nil {
		t.Fatal(err)
	}
	var spawnerNBT nbtCompound
	for _, block := range template.Blocks {
		if block.State >= 0 && block.State < len(template.Palette) &&
			template.Palette[block.State].Name == "minecraft:spawner" {
			spawnerNBT = block.NBT
			break
		}
	}
	if spawnerNBT == nil {
		t.Fatal("lava_basin 模板里没有刷怪笼")
	}
	real, ok := generatedBlockEntityFromNBT("minecraft:spawner", spawnerNBT)
	if !ok || real.SpawnerEntity != "minecraft:magma_cube" ||
		real.SpawnerDelay != 0 || real.SpawnerMinDelay != 200 || real.SpawnerMaxDelay != 800 {
		t.Fatalf("真实刷怪笼解析 = %+v ok=%v", real, ok)
	}
	// 缺口清单必须与数据一致：这些字段存在于模板但 GeneratedBlockEntity 没有
	// 对应字段（服务端只能用固定的生成数量/半径与单一实体类型）。
	for _, field := range []string{"SpawnPotentials", "SpawnCount", "SpawnRange", "MaxNearbyEntities", "RequiredPlayerRange"} {
		if _, ok := spawnerNBT[field]; !ok {
			t.Fatalf("真实刷怪笼模板缺少 %q，缺口清单需要更新", field)
		}
	}
	t.Logf("刷怪笼缺口：SpawnPotentials/SpawnCount/SpawnRange/MaxNearbyEntities/RequiredPlayerRange 未进入 GeneratedBlockEntity")
}

// TestStructureContentCoverageSignRoundTrip 验证告示牌 front_text/back_text 往返，
// 覆盖 1.21 模板里的 NBT 文本组件与早期 JSON 字符串两种写法。
func TestStructureContentCoverageSignRoundTrip(t *testing.T) {
	input := nbtCompound{
		"id": "minecraft:sign",
		"front_text": nbtCompound{
			"messages": []any{
				nbtCompound{"text": "line1"},
				nbtCompound{"text": "line2", "extra": []any{nbtCompound{"text": "!"}}},
				`{"text":"json line"}`,
				"",
			},
			"filtered_messages": []any{
				nbtCompound{"text": "safe1"},
				"",
				"",
				"",
			},
			"color": "red", "has_glowing_text": int8(1),
		},
		"back_text": nbtCompound{
			"messages": []any{
				nbtCompound{"text": "back"},
				nbtCompound{"text": ""},
				nbtCompound{"text": ""},
				nbtCompound{"text": ""},
			},
			"color": "blue",
		},
		"is_waxed": int8(1),
	}
	entity, ok := generatedBlockEntityFromNBT("minecraft:spruce_wall_sign", input)
	if !ok {
		t.Fatal("minecraft:spruce_wall_sign 未被识别为方块实体")
	}
	wantFront := [4]string{"line1", "line2!", "json line", ""}
	if entity.FrontText != wantFront {
		t.Fatalf("front_text = %v，期望 %v", entity.FrontText, wantFront)
	}
	if entity.BackText != [4]string{"back", "", "", ""} {
		t.Fatalf("back_text = %v", entity.BackText)
	}
	if entity.SignFrontFiltered != ([4]string{"safe1", "", "", ""}) {
		t.Fatalf("front_text.filtered_messages = %v", entity.SignFrontFiltered)
	}
	if !entity.HasSignStyle || entity.SignFrontColor != 14 || !entity.SignFrontGlowing ||
		entity.SignBackColor != 11 || entity.SignBackGlowing || !entity.SignWaxed {
		t.Fatalf("告示牌样式解析错误: %+v", entity)
	}

	// 真实模板：雪屋地下入口的告示牌（1.21.11 数据里 messages 是 NBT 组件）。
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	template, err := data.ParsedTemplate("minecraft:igloo/bottom")
	if err != nil {
		t.Fatal(err)
	}
	var signNBT nbtCompound
	signBlock := ""
	for _, block := range template.Blocks {
		if block.State < 0 || block.State >= len(template.Palette) {
			continue
		}
		name := template.Palette[block.State].Name
		if strings.HasSuffix(name, "_sign") && len(block.NBT) != 0 {
			signBlock, signNBT = name, block.NBT
			break
		}
	}
	if signNBT == nil {
		t.Fatal("igloo/bottom 模板里没有告示牌")
	}
	real, ok := generatedBlockEntityFromNBT(signBlock, signNBT)
	if !ok {
		t.Fatalf("%s 未被识别为方块实体", signBlock)
	}
	want := [4]string{"", "<----", "---->", ""}
	if real.FrontText != want {
		t.Fatalf("igloo 告示牌 front_text = %v，期望 %v（1.21 模板 messages 是 NBT 文本组件）", real.FrontText, want)
	}
	// 模板字段必须进入模型：样式与 filtered_messages 均保留。
	frontText, ok := nbtCompoundValue(signNBT["front_text"])
	if !ok {
		t.Fatal("告示牌缺少 front_text")
	}
	for _, field := range []string{"color", "has_glowing_text", "filtered_messages"} {
		if _, ok := frontText[field]; !ok {
			t.Fatalf("告示牌 front_text 缺少 %q", field)
		}
	}
	if real.HasSignStyle && (real.SignFrontColor > 15 || real.SignBackColor > 15) {
		t.Fatalf("igloo 告示牌颜色越界: %+v", real)
	}
	showFront := signMessagesField(signNBT, "front_text", "filtered_messages")
	if real.SignFrontFiltered != showFront {
		t.Fatalf("igloo 告示牌 filtered_messages = %v，期望 %v", real.SignFrontFiltered, showFront)
	}
}

// lootSupport 记录战利品表要素的实现状态。
type lootSupport map[string]bool

// lootEntryTypeSupport 是 loot.go 求值器支持的条目类型。
var lootEntryTypeSupport = lootSupport{
	"minecraft:item":       true,
	"minecraft:empty":      true,
	"minecraft:loot_table": true,
}

// lootFunctionSupport 是 loot.go 支持的物品函数；false 表示求值器忽略该函数
// （物品名/数量保留，但附魔、伤害、药水等组件不会生效）。
var lootFunctionSupport = lootSupport{
	"minecraft:set_count":                    true,
	"minecraft:limit_count":                  true,
	"minecraft:enchant_randomly":             false,
	"minecraft:enchant_with_levels":          false,
	"minecraft:set_enchantments":             false,
	"minecraft:set_damage":                   false,
	"minecraft:set_potion":                   false,
	"minecraft:set_stew_effect":              false,
	"minecraft:set_ominous_bottle_amplifier": false,
}

// lootConditionSupport 是 loot.go 支持的条件；random_chance 只在条目级生效，
// 池级条件（lootPoolConfig 没有 Conditions 字段）会被忽略。
var lootConditionSupport = lootSupport{
	"minecraft:random_chance": true,
}

// lootAuditEntry 只用于统计内置战利品表里出现的要素，与求值器实现无关。
type lootAuditEntry struct {
	Type       string            `json:"type"`
	Value      string            `json:"value"`
	Name       string            `json:"name"`
	Children   []lootAuditEntry  `json:"children"`
	Functions  []json.RawMessage `json:"functions"`
	Conditions []json.RawMessage `json:"conditions"`
}

type lootAuditTable struct {
	Pools []struct {
		Conditions []json.RawMessage `json:"conditions"`
		Entries    []lootAuditEntry  `json:"entries"`
	} `json:"pools"`
}

func lootAuditName(raw json.RawMessage, field string) string {
	var decoded map[string]any
	if json.Unmarshal(raw, &decoded) != nil {
		return ""
	}
	value, _ := decoded[field].(string)
	return value
}

// TestStructureContentCoverageLootReferences 断言模板引用的战利品表都能在内置
// 数据里解析、都能求值出物品，并检查引用的条目类型/函数/条件都在支持表里
// （未支持的已在表里登记为近似）。
func TestStructureContentCoverageLootReferences(t *testing.T) {
	data, err := LoadStructureData()
	if err != nil {
		t.Fatal(err)
	}
	references := map[string]struct{}{}
	for _, name := range sortedStringKeys(data.Templates) {
		template, err := data.ParsedTemplate(name)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, block := range template.Blocks {
			if len(block.NBT) == 0 {
				continue
			}
			if table, ok := nbtStringValue(block.NBT["LootTable"]); ok && table != "" {
				references[qualify(table)] = struct{}{}
			}
			// 宝库（vault）的战利品表写在 config.loot_table 里。
			if config, ok := nbtCompoundValue(block.NBT["config"]); ok {
				if table, ok := nbtStringValue(config["loot_table"]); ok && table != "" {
					references[qualify(table)] = struct{}{}
				}
			}
		}
	}
	if len(references) == 0 {
		t.Fatal("模板没有引用任何战利品表")
	}

	entryTypes := map[string]int{}
	functions := map[string]int{}
	conditions := map[string]int{}
	reachable := map[string]struct{}{}
	stack := sortedStringKeys(references)
	for len(stack) > 0 {
		name := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		if _, ok := reachable[name]; ok {
			continue
		}
		reachable[name] = struct{}{}
		raw, ok := data.LootTables[name]
		if !ok {
			continue
		}
		var table lootAuditTable
		if err := json.Unmarshal(raw, &table); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		for _, pool := range table.Pools {
			for _, condition := range pool.Conditions {
				conditions["pool:"+qualify(lootAuditName(condition, "condition"))]++
			}
			for _, entry := range pool.Entries {
				stack = append(stack, auditLootEntry(entry, entryTypes, functions, conditions)...)
			}
		}
	}

	var missing []string
	for name := range references {
		if _, ok := data.LootTables[name]; !ok {
			missing = append(missing, name)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		t.Fatalf("模板引用的战利品表不在内置数据里：%v", missing)
	}

	var unknownEntries, unknownFunctions, unknownConditions []string
	for name := range entryTypes {
		if _, ok := lootEntryTypeSupport[name]; !ok {
			unknownEntries = append(unknownEntries, name)
		}
	}
	for name := range functions {
		if _, ok := lootFunctionSupport[name]; !ok {
			unknownFunctions = append(unknownFunctions, name)
		}
	}
	for name := range conditions {
		base := strings.TrimPrefix(name, "pool:")
		if _, ok := lootConditionSupport[base]; !ok {
			unknownConditions = append(unknownConditions, name)
		}
	}
	sort.Strings(unknownEntries)
	sort.Strings(unknownFunctions)
	sort.Strings(unknownConditions)
	if len(unknownEntries) > 0 || len(unknownFunctions) > 0 || len(unknownConditions) > 0 {
		t.Fatalf("战利品表出现未登记的实现状态：条目类型 %v，函数 %v，条件 %v",
			unknownEntries, unknownFunctions, unknownConditions)
	}

	// 每张被引用的表都要能求值出物品（固定种子，结果确定）。
	for _, name := range sortedStringKeys(references) {
		found := false
		for seed := int64(1); seed <= 8 && !found; seed++ {
			found = len(data.LootItems(name, newLegacyRandom(seed))) > 0
		}
		if !found {
			t.Fatalf("%s：8 个固定种子都求值出 0 件物品", name)
		}
	}

	var approximated []string
	for name, supported := range lootFunctionSupport {
		if !supported {
			approximated = append(approximated, name)
		}
	}
	sort.Strings(approximated)
	t.Logf("模板引用 %d 张战利品表，递归可达 %d 张；条目类型 %v；函数 %v；条件 %v",
		len(references), len(reachable), sortedStringKeys(entryTypes), sortedStringKeys(functions), sortedStringKeys(conditions))
	t.Logf("已知近似：函数 %v 只保留物品名与数量；池级条件（如 minecraft:chests/trial_chambers/reward.json 的 random_chance 0.25）被忽略；bonus_rolls 未使用（当前数据全为 0）",
		approximated)
}

// auditLootEntry 递归统计一个战利品表条目的类型/函数/条件，并返回需要继续
// 展开的嵌套 loot_table 引用。
func auditLootEntry(entry lootAuditEntry, entryTypes, functions, conditions map[string]int) []string {
	entryTypes[qualify(entry.Type)]++
	for _, function := range entry.Functions {
		functions[qualify(lootAuditName(function, "function"))]++
	}
	for _, condition := range entry.Conditions {
		conditions[qualify(lootAuditName(condition, "condition"))]++
	}
	var nested []string
	if qualify(entry.Type) == "minecraft:loot_table" {
		target := entry.Value
		if target == "" {
			target = entry.Name
		}
		nested = append(nested, qualify(target))
	}
	for _, child := range entry.Children {
		nested = append(nested, auditLootEntry(child, entryTypes, functions, conditions)...)
	}
	return nested
}
