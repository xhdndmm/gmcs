//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"math"
	"strings"

	"gmcs/internal/registry"
)

type processorList struct {
	Processors []processorDefinition
}

type processorDefinition struct {
	Type           string
	Integrity      float32
	Rottable       string
	RottableBlocks []string
	Rules          []processorRule
}

type processorRule struct {
	InputType           string
	Block               string
	Tag                 string
	Properties          map[string]string
	Probability         float32
	LocationType        string
	LocationBlock       string
	LocationTag         string
	LocationProperties  map[string]string
	LocationProbability float32
	PositionType        string
	PositionAxis        string
	PositionMinDist     int
	PositionMaxDist     int
	PositionMinChance   float32
	PositionMaxChance   float32
	Output              *SurfaceBlock
	OutputAir           bool
	Limit               int
	// RuleBlockEntityModifier（1.20+ ProcessorRule.block_entity_modifier）：
	// passthrough（默认）/ clear / append_static / append_loot。
	BlockEntityModifierType string
	BlockEntityData         nbtCompound
	BlockEntityLootTable    string
	BlockEntityLootTableAny any
	// 复合规则谓词（all_of/any_of/not/height_match）；为空时回退上方扁平字段。
	InputTest    *ruleTestSpec
	LocationTest *ruleTestSpec
}

type ruleTestSpec struct {
	Type         string
	Block        string
	Tag          string
	Properties   map[string]string
	Probability  float32
	Rules        []ruleTestSpec
	Rule         *ruleTestSpec
	MinInclusive *int
	MaxInclusive *int
}

// encodedProcessor 是一个 processor_list 条目的 JSON 结构。Delegate/Limit 供
// capped 包装器使用（数据包中的 capped 通常委托给 rule）。
type encodedProcessor struct {
	Type      string          `json:"processor_type"`
	Integrity float32         `json:"integrity"`
	Mossiness float32         `json:"mossiness"`
	Heightmap string          `json:"heightmap"`
	Offset    int             `json:"offset"`
	Rottable  json.RawMessage `json:"rottable_blocks"`
	Value     json.RawMessage `json:"value"`
	Blocks    json.RawMessage `json:"blocks"`
	Rules     []encodedRule   `json:"rules"`
	Delegate  json.RawMessage `json:"delegate"`
	Limit     int32           `json:"limit"`
}

type encodedRuleTest struct {
	PredicateType string            `json:"predicate_type"`
	Block         string            `json:"block"`
	Tag           string            `json:"tag"`
	Properties    map[string]string `json:"properties"`
	Probability   float32           `json:"probability"`
	Rules         []encodedRuleTest `json:"rules"`
	Rule          *encodedRuleTest  `json:"rule"`
	MinInclusive  *int              `json:"min_inclusive"`
	MaxInclusive  *int              `json:"max_inclusive"`
	MinY          *int              `json:"min_y"`
	MaxY          *int              `json:"max_y"`
}

type encodedRule struct {
	InputPredicate    encodedRuleTest `json:"input_predicate"`
	LocationPredicate encodedRuleTest `json:"location_predicate"`
	PositionPredicate struct {
		PredicateType string  `json:"predicate_type"`
		Axis          string  `json:"axis"`
		MinDist       int     `json:"min_dist"`
		MaxDist       int     `json:"max_dist"`
		MinChance     float32 `json:"min_chance"`
		MaxChance     float32 `json:"max_chance"`
	} `json:"position_predicate"`
	OutputState         json.RawMessage `json:"output_state"`
	BlockEntityModifier json.RawMessage `json:"block_entity_modifier"`
}

type encodedProcessorList struct {
	Processors []encodedProcessor `json:"processors"`
}

// appendTemplatePaletteState 把 SurfaceBlock 复用或追加到模板调色板。
func appendTemplatePaletteState(template *structureTemplate, state SurfaceBlock) int {
	for i, existing := range template.Palette {
		if existing.Equal(state) {
			return i
		}
	}
	template.Palette = append(template.Palette, state)
	return len(template.Palette) - 1
}

// agedBlockState 实现 BlockAgeProcessor 对石砖系列的裂纹/苔藓化近似：保留
// facing/half/shape/type 等属性，并在 mossiness 概率下优先苔藓化。
func agedBlockState(state SurfaceBlock, mossiness float32, random *legacyRandom) (SurfaceBlock, bool) {
	mossy := random.nextFloat() < mossiness
	cracked := random.nextFloat() < 0.5
	var name string
	switch state.Name {
	case "minecraft:stone_bricks":
		if mossy {
			name = "minecraft:mossy_stone_bricks"
		} else if cracked {
			name = "minecraft:cracked_stone_bricks"
		}
	case "minecraft:stone_brick_stairs":
		if mossy {
			name = "minecraft:mossy_stone_brick_stairs"
		}
	case "minecraft:stone_brick_slab":
		if mossy {
			name = "minecraft:mossy_stone_brick_slab"
		}
	case "minecraft:stone_brick_wall":
		if mossy {
			name = "minecraft:mossy_stone_brick_wall"
		}
	case "minecraft:chiseled_stone_bricks":
		if cracked {
			name = "minecraft:cracked_stone_bricks"
		}
	default:
		return SurfaceBlock{}, false
	}
	if name == "" {
		return SurfaceBlock{}, false
	}
	return SurfaceBlock{Name: name, Properties: cloneStringMap(state.Properties)}, true
}

// applyProcessorList 对模板做一份副本并应用 processor_list。
// 支持 block_rot / protected_blocks / block_ignore / rule / capped(rule)。
type parsedProcessor struct {
	kind             string
	rottable         map[string]struct{}
	integrity        float32
	protected        map[string]struct{}
	ignored          map[string]struct{}
	mossiness        float32
	gravityHeightmap string
	gravityOffset    int
	rules            []processorRule
}

type parsedProcessorList struct {
	processors []parsedProcessor
}

func (r *structureRuntime) parsedProcessors(name string) (*parsedProcessorList, bool) {
	r.processorMu.RLock()
	if r.processorCache != nil {
		if cached, ok := r.processorCache[name]; ok {
			r.processorMu.RUnlock()
			return cached, cached != nil
		}
	}
	r.processorMu.RUnlock()

	raw, ok := r.data.ProcessorList(name)
	if !ok {
		r.processorMu.Lock()
		if r.processorCache == nil {
			r.processorCache = make(map[string]*parsedProcessorList)
		}
		r.processorCache[name] = nil
		r.processorMu.Unlock()
		return nil, false
	}
	var encoded encodedProcessorList
	if err := json.Unmarshal(raw, &encoded); err != nil {
		// 原版 StructureProcessorType.DIRECT_CODEC 也接受裸数组形式。
		var bare []encodedProcessor
		if bareErr := json.Unmarshal(raw, &bare); bareErr != nil {
			r.processorMu.Lock()
			if r.processorCache == nil {
				r.processorCache = make(map[string]*parsedProcessorList)
			}
			r.processorCache[name] = nil
			r.processorMu.Unlock()
			return nil, false
		}
		encoded.Processors = bare
	}
	parsed := &parsedProcessorList{
		processors: make([]parsedProcessor, 0, len(encoded.Processors)),
	}
	for _, processor := range encoded.Processors {
		kind := qualify(processor.Type)
		item := parsedProcessor{
			kind:      kind,
			integrity: processor.Integrity,
			mossiness: processor.Mossiness,
		}
		switch kind {
		case "minecraft:block_rot":
			rottable := map[string]struct{}{}
			var single string
			if json.Unmarshal(processor.Rottable, &single) == nil {
				rottable[qualify(single)] = struct{}{}
			} else {
				var many []string
				if json.Unmarshal(processor.Rottable, &many) == nil {
					for _, block := range many {
						rottable[qualify(block)] = struct{}{}
					}
				}
			}
			item.rottable = rottable
		case "minecraft:protected_blocks":
			item.protected = parseBlockList(processor.Value)
		case "minecraft:block_ignore":
			item.ignored = parseBlockList(processor.Blocks)
		case "minecraft:gravity":
			item.gravityHeightmap = strings.ToUpper(processor.Heightmap)
			item.gravityOffset = processor.Offset
		case "minecraft:rule":
			item.rules = parseProcessorRules(processor.Rules, 0)
		case "minecraft:capped":
			var delegate encodedProcessor
			if err := json.Unmarshal(processor.Delegate, &delegate); err != nil {
				continue
			}
			if qualify(delegate.Type) == "minecraft:rule" {
				item.rules = parseProcessorRules(delegate.Rules, int(processor.Limit))
			} else {
				continue
			}
		}
		parsed.processors = append(parsed.processors, item)
	}
	r.processorMu.Lock()
	if r.processorCache == nil {
		r.processorCache = make(map[string]*parsedProcessorList)
	}
	if existing, ok := r.processorCache[name]; ok {
		r.processorMu.Unlock()
		return existing, existing != nil
	}
	r.processorCache[name] = parsed
	r.processorMu.Unlock()
	return parsed, true
}

func (r *structureRuntime) applyProcessorList(template *structureTemplate, name string, random *legacyRandom) *structureTemplate {
	if name == "" {
		return template
	}
	list, ok := r.parsedProcessors(name)
	if !ok {
		return template
	}
	clone := &structureTemplate{
		Size:             template.Size,
		Palette:          append([]SurfaceBlock(nil), template.Palette...),
		Blocks:           append([]templateBlock(nil), template.Blocks...),
		Entities:         append([]nbtCompound(nil), template.Entities...),
		rules:            append([]processorRule(nil), template.rules...),
		protectedBlocks:  append([]map[string]struct{}(nil), template.protectedBlocks...),
		lavaSubmerged:    template.lavaSubmerged,
		gravityHeightmap: template.gravityHeightmap,
		gravityOffset:    template.gravityOffset,
		paletteRoll:      template.paletteRoll,
	}
	if len(template.Palettes) > 0 {
		clone.Palettes = append([][]SurfaceBlock(nil), template.Palettes...)
	}
	for _, processor := range list.processors {
		switch processor.kind {
		case "minecraft:block_rot":
			var matchBuf [64]bool
			var matches []bool
			if len(clone.Palette) <= len(matchBuf) {
				matches = matchBuf[:len(clone.Palette)]
			} else {
				matches = make([]bool, len(clone.Palette))
			}
			for i, block := range clone.Palette {
				matches[i] = processorMatches(processor.rottable, block.Name)
			}
			for i := range clone.Blocks {
				state := clone.Blocks[i].State
				if state < 0 || state >= len(matches) || !matches[state] {
					continue
				}
				if random.nextFloat() > processor.integrity {
					clone.Blocks[i].State = -1
				}
			}
		case "minecraft:protected_blocks":
			// 原版 ProtectedBlockProcessor 在放置时检查世界已有方块是否命中
			// value 标签；命中则保留世界方块，绝不能预先删除模板方块。
			if len(processor.protected) > 0 {
				clone.protectedBlocks = append(clone.protectedBlocks, processor.protected)
			}
		case "minecraft:block_ignore":
			var matchBuf [64]bool
			var matches []bool
			if len(clone.Palette) <= len(matchBuf) {
				matches = matchBuf[:len(clone.Palette)]
			} else {
				matches = make([]bool, len(clone.Palette))
			}
			for i, block := range clone.Palette {
				matches[i] = processorMatches(processor.ignored, block.Name)
			}
			for i := range clone.Blocks {
				state := clone.Blocks[i].State
				if state < 0 || state >= len(matches) || !matches[state] {
					continue
				}
				clone.Blocks[i].State = -1
			}
		case "minecraft:block_age":
			for i := range clone.Blocks {
				if clone.Blocks[i].State < 0 || clone.Blocks[i].State >= len(clone.Palette) {
					continue
				}
				next, ok := agedBlockState(clone.Palette[clone.Blocks[i].State], processor.mossiness, random)
				if !ok {
					continue
				}
				clone.Blocks[i].State = appendTemplatePaletteState(clone, next)
			}
		case "minecraft:blackstone_replace":
			applyRuinedPortalBlackstone(clone)
		case "minecraft:jigsaw_replacement":
			for i := range clone.Blocks {
				if clone.Blocks[i].State < 0 || clone.Blocks[i].State >= len(clone.Palette) ||
					clone.Palette[clone.Blocks[i].State].Name != "minecraft:jigsaw" {
					continue
				}
				final, ok := nbtStringValue(clone.Blocks[i].NBT["final_state"])
				if !ok {
					continue
				}
				parsed, err := parseSimpleBlockState(final)
				if err != nil {
					if parsed.Name == "minecraft:structure_void" {
						clone.Blocks[i].State = -1
					}
					continue
				}
				if parsed.Name == "minecraft:structure_void" {
					clone.Blocks[i].State = -1
					continue
				}
				clone.Blocks[i].State = appendTemplatePaletteState(clone, parsed)
			}
		case "minecraft:lava_submerged_block":
			clone.lavaSubmerged = true
		case "minecraft:gravity":
			clone.gravityHeightmap = processor.gravityHeightmap
			clone.gravityOffset = processor.gravityOffset
		case "minecraft:nop":
			// 无操作占位处理器。
		case "minecraft:rule", "minecraft:capped":
			if len(processor.rules) > 0 {
				clone.rules = append(clone.rules, processor.rules...)
			}
		}
	}
	// State -1 表示被处理器移除，改写为空气调色板项。
	airIndex := -1
	for i, block := range clone.Palette {
		if block.Name == "minecraft:air" {
			airIndex = i
			break
		}
	}
	if airIndex < 0 {
		clone.Palette = append(clone.Palette, SurfaceBlock{Name: "minecraft:air"})
		airIndex = len(clone.Palette) - 1
	}
	for i := range clone.Blocks {
		if clone.Blocks[i].State < 0 {
			clone.Blocks[i].State = airIndex
			clone.Blocks[i].NBT = nil
		}
	}
	return clone
}

// parseRuleBlockEntityModifier 解析 ProcessorRule 的 block_entity_modifier。
// JSON 字段对照 1.20+ RuleBlockEntityModifier codec：
//
//	{"type":"minecraft:passthrough"}
//	{"type":"minecraft:clear"}
//	{"type":"minecraft:append_static","data":{...}}
//	{"type":"minecraft:append_loot","loot_table":"minecraft:chests/..."}
func parseRuleBlockEntityModifier(raw json.RawMessage) (string, nbtCompound, string) {
	if len(raw) == 0 {
		return "", nil, ""
	}
	var encoded struct {
		Type      string          `json:"type"`
		Data      json.RawMessage `json:"data"`
		LootTable string          `json:"loot_table"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return "", nil, ""
	}
	modifierType := qualify(encoded.Type)
	if modifierType == "" {
		modifierType = "minecraft:passthrough"
	}
	var data nbtCompound
	if modifierType == "minecraft:append_static" && len(encoded.Data) > 0 {
		var decoded any
		if err := json.Unmarshal(encoded.Data, &decoded); err == nil {
			if compound, ok := jsonNBTCompound(decoded); ok {
				data = compound
			}
		}
	}
	return modifierType, data, qualify(encoded.LootTable)
}

// jsonNBTCompound 把 processor_list JSON 中的 compound 转换为 nbtCompound；
// 整数优先保留为 int32（NBT 默认数值类型），小数保留 float64（double）。
func jsonNBTCompound(value any) (nbtCompound, bool) {
	converted, ok := jsonNBTValue(value)
	if !ok {
		return nil, false
	}
	compound, ok := converted.(nbtCompound)
	return compound, ok
}

func jsonNBTValue(value any) (any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		out := make(nbtCompound, len(typed))
		for key, item := range typed {
			converted, ok := jsonNBTValue(item)
			if !ok {
				return nil, false
			}
			out[key] = converted
		}
		return out, true
	case []any:
		out := make([]any, len(typed))
		for i, item := range typed {
			converted, ok := jsonNBTValue(item)
			if !ok {
				return nil, false
			}
			out[i] = converted
		}
		return out, true
	case float64:
		if math.Trunc(typed) == typed && typed >= math.MinInt32 && typed <= math.MaxInt32 {
			return int32(typed), true
		}
		return typed, true
	case string, bool:
		return typed, true
	case nil:
		return nil, false
	default:
		return typed, true
	}
}

// applyRuleBlockEntityModifier 对命中规则的模板方块 NBT 应用修改器。
func applyRuleBlockEntityModifier(rule *processorRule, current nbtCompound, random *legacyRandom) (nbtCompound, bool) {
	switch rule.BlockEntityModifierType {
	case "", "minecraft:passthrough":
		return current, false
	case "minecraft:clear":
		return nil, true
	case "minecraft:append_static":
		out := make(nbtCompound, len(current)+len(rule.BlockEntityData))
		for key, value := range current {
			out[key] = value
		}
		for key, value := range rule.BlockEntityData {
			out[key] = value
		}
		return out, false
	case "minecraft:append_loot":
		extra := 1
		if rule.BlockEntityLootTable != "" {
			extra = 2
		}
		out := make(nbtCompound, len(current)+extra)
		for key, value := range current {
			out[key] = value
		}
		if rule.BlockEntityLootTable != "" {
			if rule.BlockEntityLootTableAny != nil {
				out["LootTable"] = rule.BlockEntityLootTableAny
			} else {
				out["LootTable"] = rule.BlockEntityLootTable
			}
		}
		var seed int64
		if random != nil {
			seed = random.nextLong()
		}
		out["LootTableSeed"] = seed
		return out, false
	default:
		return current, false
	}
}

func parseProcessorRules(encoded []encodedRule, limit int) []processorRule {
	rules := make([]processorRule, 0, len(encoded))
	for _, rule := range encoded {
		if rule.OutputState == nil {
			continue
		}
		output, err := parseFeatureSurfaceBlock(rule.OutputState)
		if err != nil {
			continue
		}
		inputType := qualify(rule.InputPredicate.PredicateType)
		if inputType == "" {
			inputType = "minecraft:block_match"
		}
		locationType := qualify(rule.LocationPredicate.PredicateType)
		if locationType == "" {
			locationType = "minecraft:always_true"
		}
		outputCopy := output
		positionType := qualify(rule.PositionPredicate.PredicateType)
		if positionType == "" {
			positionType = "minecraft:always_true"
		}
		modifierType, modifierData, modifierLoot := parseRuleBlockEntityModifier(rule.BlockEntityModifier)
		var modifierLootAny any
		if modifierLoot != "" {
			modifierLootAny = modifierLoot
		}
		inputSpec := parseRuleTestSpec(rule.InputPredicate)
		locationSpec := parseRuleTestSpec(rule.LocationPredicate)
		rules = append(rules, processorRule{
			InputType:               inputType,
			Block:                   qualify(rule.InputPredicate.Block),
			Tag:                     strings.TrimPrefix(rule.InputPredicate.Tag, "#"),
			Properties:              rule.InputPredicate.Properties,
			Probability:             rule.InputPredicate.Probability,
			LocationType:            locationType,
			LocationBlock:           qualify(rule.LocationPredicate.Block),
			LocationTag:             strings.TrimPrefix(rule.LocationPredicate.Tag, "#"),
			LocationProperties:      rule.LocationPredicate.Properties,
			LocationProbability:     rule.LocationPredicate.Probability,
			PositionType:            positionType,
			PositionAxis:            rule.PositionPredicate.Axis,
			PositionMinDist:         rule.PositionPredicate.MinDist,
			PositionMaxDist:         rule.PositionPredicate.MaxDist,
			PositionMinChance:       rule.PositionPredicate.MinChance,
			PositionMaxChance:       rule.PositionPredicate.MaxChance,
			Output:                  &outputCopy,
			Limit:                   limit,
			BlockEntityModifierType: modifierType,
			BlockEntityData:         modifierData,
			BlockEntityLootTable:    modifierLoot,
			BlockEntityLootTableAny: modifierLootAny,
			InputTest:               inputSpec,
			LocationTest:            locationSpec,
		})
	}
	return rules
}

const maxRuleTestDepth = 32

func parseRuleTestSpec(encoded encodedRuleTest) *ruleTestSpec {
	return parseRuleTestSpecDepth(encoded, 0)
}

func parseRuleTestSpecDepth(encoded encodedRuleTest, depth int) *ruleTestSpec {
	if depth >= maxRuleTestDepth {
		return nil
	}
	if encoded.PredicateType == "" && encoded.Block == "" && encoded.Tag == "" &&
		len(encoded.Rules) == 0 && encoded.Rule == nil && encoded.MinInclusive == nil &&
		encoded.MaxInclusive == nil && encoded.MinY == nil && encoded.MaxY == nil {
		return nil
	}
	spec := &ruleTestSpec{
		Type: qualify(encoded.PredicateType), Block: qualify(encoded.Block),
		Tag: strings.TrimPrefix(encoded.Tag, "#"), Properties: encoded.Properties,
		Probability: encoded.Probability, MinInclusive: encoded.MinInclusive, MaxInclusive: encoded.MaxInclusive,
	}
	if spec.Type == "" {
		spec.Type = "minecraft:block_match"
	}
	if spec.MinInclusive == nil {
		spec.MinInclusive = encoded.MinY
	}
	if spec.MaxInclusive == nil {
		spec.MaxInclusive = encoded.MaxY
	}
	for _, child := range encoded.Rules {
		if converted := parseRuleTestSpecDepth(child, depth+1); converted != nil {
			spec.Rules = append(spec.Rules, *converted)
		}
	}
	if encoded.Rule != nil {
		spec.Rule = parseRuleTestSpecDepth(*encoded.Rule, depth+1)
	}
	return spec
}

func ruleTestMatches(spec *ruleTestSpec, block SurfaceBlock, x, y, z int, random *legacyRandom) bool {
	return ruleTestMatchesDepth(spec, block, x, y, z, random, 0)
}

func ruleTestMatchesDepth(spec *ruleTestSpec, block SurfaceBlock, x, y, z int, random *legacyRandom, depth int) bool {
	if spec == nil {
		return true
	}
	if depth >= maxRuleTestDepth {
		return false
	}
	switch spec.Type {
	case "minecraft:always_true":
		return true
	case "minecraft:all_of":
		for i := range spec.Rules {
			if !ruleTestMatchesDepth(&spec.Rules[i], block, x, y, z, random, depth+1) {
				return false
			}
		}
		return true
	case "minecraft:any_of":
		for i := range spec.Rules {
			if ruleTestMatchesDepth(&spec.Rules[i], block, x, y, z, random, depth+1) {
				return true
			}
		}
		return false
	case "minecraft:not":
		if spec.Rule == nil {
			return false
		}
		return !ruleTestMatchesDepth(spec.Rule, block, x, y, z, random, depth+1)
	case "minecraft:height_match":
		if spec.MinInclusive != nil && y < *spec.MinInclusive {
			return false
		}
		if spec.MaxInclusive != nil && y > *spec.MaxInclusive {
			return false
		}
		return true
	case "minecraft:tag_match":
		state, err := registry.BlockStateID(block.Name)
		return err == nil && registry.BlockTagContains(spec.Tag, state)
	case "minecraft:blockstate_match":
		return processorInputMatches("minecraft:blockstate_match", spec.Block, spec.Tag, spec.Properties, block)
	case "minecraft:block_match":
		matched := block.Name == spec.Block
		if matched && spec.Probability > 0 && random != nil && random.nextFloat() >= spec.Probability {
			return false
		}
		return matched
	case "minecraft:random_block_match":
		if block.Name != spec.Block {
			return false
		}
		return spec.Probability <= 0 || random == nil || random.nextFloat() < spec.Probability
	case "minecraft:random_blockstate_match":
		if !processorInputMatches("minecraft:blockstate_match", spec.Block, spec.Tag, spec.Properties, block) {
			return false
		}
		return spec.Probability <= 0 || random == nil || random.nextFloat() < spec.Probability
	default:
		return processorInputMatches(spec.Type, spec.Block, spec.Tag, spec.Properties, block)
	}
}

// applyTemplateRules 在真实世界坐标执行 rule processor。原版 RuleProcessor
// 为每个目标位置创建 Mth.getSeed(pos) 随机源，location_predicate 读取放置
// 前的世界方块；这一步不能提前固化到模板调色板中。
func applyTemplateRules(template *structureTemplate, state SurfaceBlock, worldAt func(int, int, int) SurfaceBlock,
	x, y, z int, limits map[int]int) SurfaceBlock {
	return applyTemplateRulesAt(template, state, worldAt, x, y, z, limits, [3]int{})
}

func applyTemplateRulesAt(template *structureTemplate, state SurfaceBlock, worldAt func(int, int, int) SurfaceBlock,
	x, y, z int, limits map[int]int, anchor [3]int) SurfaceBlock {
	state, _, _ = applyTemplateRulesWithNBTAtStatus(template, state, nil, worldAt, x, y, z, limits, anchor)
	return state
}

// applyTemplateRulesWithNBTAt 与 applyTemplateRulesAt 相同，同时返回 RuleProcessor
// 的 block_entity_modifier 处理后的方块实体 NBT。
func applyTemplateRulesWithNBTAt(template *structureTemplate, state SurfaceBlock, nbt nbtCompound,
	worldAt func(int, int, int) SurfaceBlock, x, y, z int, limits map[int]int, anchor [3]int) (SurfaceBlock, nbtCompound) {
	state, nbt, _ = applyTemplateRulesWithNBTAtStatus(template, state, nbt, worldAt, x, y, z, limits, anchor)
	return state, nbt
}

// applyTemplateRulesWithNBTAtStatus 在上一函数基础上报告是否命中 clear 修改器。
func applyTemplateRulesWithNBTAtStatus(template *structureTemplate, state SurfaceBlock, nbt nbtCompound,
	worldAt func(int, int, int) SurfaceBlock, x, y, z int, limits map[int]int, anchor [3]int) (SurfaceBlock, nbtCompound, bool) {
	if template == nil || len(template.rules) == 0 {
		return state, nbt, false
	}
	var rng legacyRandom
	rng.setSeed(mthGetSeed(x, y, z))
	random := &rng
	for index := range template.rules {
		rule := &template.rules[index]
		if rule.Output == nil {
			continue
		}
		if rule.Limit > 0 && limits[index] >= rule.Limit {
			continue
		}
		if rule.InputTest != nil {
			if !ruleTestMatches(rule.InputTest, state, x, y, z, random) {
				continue
			}
		} else {
			if !processorInputMatches(rule.InputType, rule.Block, rule.Tag, rule.Properties, state) {
				continue
			}
			if rule.Probability > 0 && random.nextFloat() >= rule.Probability {
				continue
			}
		}
		if rule.LocationTest != nil {
			if rule.LocationTest.Type != "minecraft:always_true" {
				location := worldAt(x, y, z)
				if !ruleTestMatches(rule.LocationTest, location, x, y, z, random) {
					continue
				}
			}
		} else if rule.LocationType != "" && rule.LocationType != "minecraft:always_true" {
			location := worldAt(x, y, z)
			if !processorLocationMatches(rule.LocationType, rule.LocationBlock, rule.LocationTag,
				rule.LocationProperties, rule.LocationProbability, location, random) {
				continue
			}
		}
		if rule.PositionType != "" && rule.PositionType != "minecraft:always_true" &&
			!r1404ProcessorPositionPredicateMatches(rule, x, y, z, anchor, random) {
			continue
		}
		if rule.Limit > 0 && limits != nil {
			limits[index]++
		}
		state = *rule.Output
		var cleared bool
		nbt, cleared = applyRuleBlockEntityModifier(rule, nbt, random)
		if cleared {
			return state, nbt, true
		}
		break
	}
	return state, nbt, false
}

// processorPositionPredicateMatches 对应位置谓词（fjf.position_predicate）。
// 目前数据包只使用 always_true 与 axis_aligned_linear_pos（bastion high_rampart）。
// 官方 fio 始终消费一次 nextFloat，并按 dist 在 [min_dist,max_dist] 上把
// [min_chance,max_chance] 线性插值作为命中概率。
func processorPositionPredicateMatches(rule processorRule, x, y, z int, anchor [3]int, random *legacyRandom) bool {
	return r1404ProcessorPositionPredicateMatches(&rule, x, y, z, anchor, random)
}

func r1404ProcessorPositionPredicateMatches(rule *processorRule, x, y, z int, anchor [3]int, random *legacyRandom) bool {
	switch rule.PositionType {
	case "", "minecraft:always_true":
		return true
	case "minecraft:linear_pos", "minecraft:axis_aligned_linear_pos":
		dist := 0
		if rule.PositionType == "minecraft:linear_pos" {
			dist = absInt(x-anchor[0]) + absInt(y-anchor[1]) + absInt(z-anchor[2])
		} else {
			switch rule.PositionAxis {
			case "x":
				dist = absInt(x - anchor[0])
			case "z":
				dist = absInt(z - anchor[2])
			default:
				dist = absInt(y - anchor[1])
			}
		}
		span := rule.PositionMaxDist - rule.PositionMinDist
		if span <= 0 {
			return true
		}
		t := float32(dist-rule.PositionMinDist) / float32(span)
		chance := rule.PositionMinChance
		switch {
		case t <= 0:
			chance = rule.PositionMinChance
		case t >= 1:
			chance = rule.PositionMaxChance
		default:
			chance = rule.PositionMinChance + t*(rule.PositionMaxChance-rule.PositionMinChance)
		}
		return random.nextFloat() <= chance
	default:
		return true
	}
}

func processorLocationMatches(inputType, blockName, tag string, properties map[string]string,
	probability float32, block SurfaceBlock, random *legacyRandom) bool {
	switch inputType {
	case "minecraft:always_true":
		return true
	case "minecraft:random_block_match":
		return block.Name == blockName && (probability <= 0 || random.nextFloat() < probability)
	case "minecraft:tag_match":
		if state, err := registry.BlockStateID(block.Name); err == nil {
			return registry.BlockTagContains(tag, state)
		}
		return false
	case "minecraft:blockstate_match", "minecraft:block_match":
		return processorInputMatches("minecraft:blockstate_match", blockName, tag, properties, block)
	default:
		return false
	}
}

// applyRules 应用 rule 处理器的规则；limit > 0 时最多改写 limit 个方块
// （capped 的语义）。
func applyRules(clone *structureTemplate, rules []encodedRule, random *legacyRandom, limit int) {
	if len(clone.Blocks) == 0 || len(rules) == 0 {
		return
	}
	applied := 0
	for _, rule := range rules {
		if rule.OutputState == nil {
			continue
		}
		inputType := qualify(rule.InputPredicate.PredicateType)
		if inputType == "" {
			inputType = "minecraft:block_match"
		}
		inputBlock := qualify(rule.InputPredicate.Block)
		inputTag := rule.InputPredicate.Tag
		if len(inputTag) > 0 && inputTag[0] == '#' {
			inputTag = inputTag[1:]
		}
		inputProperties := rule.InputPredicate.Properties
		var r2103MatchBuf [64]bool
		var r2103Matches []bool
		if len(clone.Palette) <= len(r2103MatchBuf) {
			r2103Matches = r2103MatchBuf[:len(clone.Palette)]
		} else {
			r2103Matches = make([]bool, len(clone.Palette))
		}
		anyMatch := false
		for i, block := range clone.Palette {
			matched := processorInputMatches(inputType, inputBlock, inputTag, inputProperties, block)
			r2103Matches[i] = matched
			if matched {
				anyMatch = true
			}
		}
		if !anyMatch {
			continue
		}
		output, err := parseFeatureSurfaceBlock(rule.OutputState)
		if err != nil {
			continue
		}
		probability := rule.InputPredicate.Probability
		stateIndex := -1
		for i, block := range clone.Palette {
			if block.Equal(output) {
				stateIndex = i
				break
			}
		}
		if stateIndex < 0 {
			clone.Palette = append(clone.Palette, output)
			stateIndex = len(clone.Palette) - 1
		}
		for i := range clone.Blocks {
			if limit > 0 && applied >= limit {
				return
			}
			state := clone.Blocks[i].State
			if state < 0 || state >= len(r2103Matches) || !r2103Matches[state] {
				continue
			}
			if probability > 0 && random.nextFloat() >= probability {
				continue
			}
			clone.Blocks[i].State = stateIndex
			applied++
		}
	}
}

func processorInputMatches(inputType, blockName, tag string, properties map[string]string, block SurfaceBlock) bool {
	switch inputType {
	case "minecraft:always_true":
		return true
	case "minecraft:tag_match":
		if state, err := registry.BlockStateID(block.Name); err == nil {
			return registry.BlockTagContains(tag, state)
		}
		return false
	case "minecraft:blockstate_match":
		if block.Name != blockName {
			return false
		}
		for key, value := range properties {
			if block.Properties[key] != value {
				return false
			}
		}
		return true
	default:
		return block.Name == blockName
	}
}

func processorMatches(blocks map[string]struct{}, name string) bool {
	if len(blocks) == 0 {
		return false
	}
	if _, ok := blocks[name]; ok {
		return true
	}
	var r2103State uint16
	var r2103StateLoaded bool
	var r2103StateOK bool
	for key := range blocks {
		if len(key) > 0 && key[0] == '#' {
			if !r2103StateLoaded {
				r2103StateLoaded = true
				var err error
				r2103State, err = registry.BlockStateID(name)
				r2103StateOK = err == nil
			}
			if r2103StateOK && registry.BlockTagContains(key[1:], r2103State) {
				return true
			}
		}
	}
	return false
}

// templateWorldBlockProtected 报告世界坐标处已有方块是否命中 protected_blocks。
func templateWorldBlockProtected(template *structureTemplate, state SurfaceBlock) bool {
	if template == nil || len(template.protectedBlocks) == 0 {
		return false
	}
	if state.Name == "" || state.Name == "minecraft:air" {
		return false
	}
	for _, protected := range template.protectedBlocks {
		if processorMatches(protected, state.Name) {
			return true
		}
	}
	return false
}

// parseBlockList 解析 processor 的字符串/字符串数组字段。
func parseBlockList(raw json.RawMessage) map[string]struct{} {
	result := map[string]struct{}{}
	if len(raw) == 0 {
		return result
	}
	var single string
	if json.Unmarshal(raw, &single) == nil {
		result[qualify(single)] = struct{}{}
		return result
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, value := range many {
			result[qualify(value)] = struct{}{}
		}
	}
	return result
}

// ruinedPortalPostProcess 是 RuinedPortalPiece.Properties 中与 setup 相关的
// 运行时状态：三个 postProcess 标志，加上重建模板 processor 所需的 setup
// 快照。原版把这些字段写进 RuinedPortalPiece 的 NBT；gmcs 的 structurePiece
// 只在内存中携带它们，因此 structureStartStore 必须额外持久化这份快照，
// 否则重启后模板会退化成未处理的原始模板，overgrown/vines/air_pocket 也会
// 全部丢失。
type ruinedPortalPostProcess struct {
	airPocket bool
	overgrown bool
	vines     bool
	// 以下字段只用于结构 start 磁盘缓存重启后重建 setup processor。
	placement             string
	mossiness             float32
	cold                  bool
	replaceWithBlackstone bool
}

// applyRuinedPortalSetupProcessors 复刻 RuinedPortalPiece.makeSettings 中与
// setup 相关的模板 processor，并把 postProcess 标志挂到 piece 上。
//
// 原版 processor 顺序（1.21.11 fic.a(...) 字节码）：BlockIgnoreProcessor →
// RuleProcessor(gold/lava/netherrack) → BlockAgeProcessor(mossiness) →
// ProtectedBlockProcessor(FEATURES_CANNOT_REPLACE) →
// LavaSubmergedBlockProcessor → BlackstoneReplaceProcessor。gmcs 的模板规则
// 在放置时执行，BlockAge/Blackstone 在模板副本上执行；三条 rule 的输入
// （gold_block/lava/netherrack）与 BlockAge/Blackstone 的输入/输出互不重叠，
// 因此可见结果与上述顺序一致。Protected/LavaSubmerged 对空气（含规则生成的
// 空气）的边界在 postProcess 中实现（ruinedPortalProcessorBoundaryAllows）；
// 非空气模板方块由 placeRuinedPortalTemplate 在放置前快照、放置后恢复边界
// （见 structures_ruined_portal.go），通用 placeTemplate 本身不改。
//
// cold 是 setup.can_be_cold 与群系 coldEnoughToSnow 的结果（见 fortress.go），
// 只影响 lava/netherrack 规则。
func applyRuinedPortalSetupProcessors(piece *structurePiece, setup ruinedPortalSetup, airPocket, cold bool) {
	if piece == nil || piece.template == nil {
		return
	}
	template := cloneStructureTemplate(piece.template)
	applyRuinedPortalBlockAge(template, setup.Mossiness, piece.origin, piece.rotation, piece.mirror)
	if setup.ReplaceWithBlackstone {
		applyRuinedPortalBlackstone(template)
	}
	template.rules = append(template.rules, ruinedPortalRuleProcessors(setup.Placement, cold)...)
	piece.template = template
	piece.ruinedPortal = &ruinedPortalPostProcess{
		airPocket:             airPocket,
		overgrown:             setup.Overgrown,
		vines:                 setup.Vines,
		placement:             setup.Placement,
		mossiness:             setup.Mossiness,
		cold:                  cold,
		replaceWithBlackstone: setup.ReplaceWithBlackstone,
	}
}

// ruinedPortalGoldRuleProbability 对应 PROBABILITY_OF_GOLD_GONE=0.3
// （1.21.11 RuinedPortalPiece 静态常量 h）。
const ruinedPortalGoldRuleProbability = 0.3

// ruinedPortalRuleProcessors 复刻 RuinedPortalPiece.makeSettings 的
// RuleProcessor（1.21.11 字节码 fic.a(...)，常量 PROBABILITY_OF_GOLD_GONE=0.3、
// PROBABILITY_OF_MAGMA_INSTEAD_OF_NETHERRACK=0.07、
// PROBABILITY_OF_MAGMA_INSTEAD_OF_LAVA=0.2）：
//  1. gold_block 以 0.3 概率变空气；
//  2. 岩浆规则：on_ocean_floor 恒变 magma_block；cold 恒变 netherrack；
//     其它情况以 0.2 概率变 magma_block（未命中时保留岩浆）；
//  3. 非 cold 时 netherrack 以 0.07 概率变 magma_block。
//
// 原版规则使用 RandomSource.create(Mth.getSeed(pos))，gmcs 的
// applyTemplateRules 使用同一个种子，因此随机流逐位置一致。
func ruinedPortalRuleProcessors(placement string, cold bool) []processorRule {
	rules := []processorRule{
		{
			InputType:    "minecraft:random_block_match",
			Block:        "minecraft:gold_block",
			Probability:  ruinedPortalGoldRuleProbability,
			LocationType: "minecraft:always_true",
			Output:       &SurfaceBlock{Name: "minecraft:air"},
		},
	}
	lava := processorRule{
		InputType:    "minecraft:block_match",
		Block:        "minecraft:lava",
		LocationType: "minecraft:always_true",
		Output:       &SurfaceBlock{Name: "minecraft:magma_block"},
	}
	switch {
	case placement == ruinedPortalOnOceanFloor:
		// 原版先判断 on_ocean_floor：即使 can_be_cold，海床传送门的岩浆也
		// 恒变 magma_block，而不是 netherrack。
	case cold:
		lava.Output = &SurfaceBlock{Name: "minecraft:netherrack"}
	default:
		lava.InputType = "minecraft:random_block_match"
		lava.Probability = 0.2
	}
	rules = append(rules, lava)
	if !cold {
		rules = append(rules, processorRule{
			InputType:    "minecraft:random_block_match",
			Block:        "minecraft:netherrack",
			Probability:  0.07,
			LocationType: "minecraft:always_true",
			Output:       &SurfaceBlock{Name: "minecraft:magma_block"},
		})
	}
	return rules
}

func cloneStructureTemplate(template *structureTemplate) *structureTemplate {
	if template == nil {
		return nil
	}
	return &structureTemplate{
		Size:     template.Size,
		Palette:  append([]SurfaceBlock(nil), template.Palette...),
		Blocks:   append([]templateBlock(nil), template.Blocks...),
		Entities: append([]nbtCompound(nil), template.Entities...),
		rules:    append([]processorRule(nil), template.rules...),
	}
}

func appendRuinedPortalPaletteState(template *structureTemplate, state SurfaceBlock) int {
	for index := range template.Palette {
		if template.Palette[index].Equal(state) {
			return index
		}
	}
	template.Palette = append(template.Palette, state)
	return len(template.Palette) - 1
}

// applyRuinedPortalBlockAge 对应 BlockAgeProcessor。原版为每个目标位置调用
// StructurePlaceSettings.getRandom(pos)，即
// RandomSource.create(Mth.getSeed(pos))；RandomSource.create(long) 返回
// LegacyRandomSource（1.21.11 bgr.a(long) -> new eur(long)），不是地物用的
// Xoroshiro。因此这里必须用 newLegacyRandom，且不消耗结构起点的随机流。
func applyRuinedPortalBlockAge(template *structureTemplate, mossiness float32,
	origin [3]int, rotation templateRotation, mirror bool) {
	for index := range template.Blocks {
		block := &template.Blocks[index]
		if block.State < 0 || block.State >= len(template.Palette) {
			continue
		}
		local := transformTemplatePos(block.Pos, template.Size, rotation, mirror)
		random := newLegacyRandom(mthGetSeed(origin[0]+local[0], origin[1]+local[1], origin[2]+local[2]))
		state := template.Palette[block.State]
		if next, replaced := ruinedPortalBlockAgeState(state, mossiness, random); replaced {
			block.State = appendRuinedPortalPaletteState(template, next)
		}
	}
}

// ruinedPortalBlockAgeState 对应 BlockAgeProcessor.processBlock 的分支顺序：
// 整方块（stone_bricks/stone/chiseled_stone_bricks）→ stairs 标签 →
// slabs 标签 → walls 标签 → obsidian。
func ruinedPortalBlockAgeState(state SurfaceBlock, mossiness float32, random *legacyRandom) (SurfaceBlock, bool) {
	switch state.Name {
	case "minecraft:stone_bricks", "minecraft:stone", "minecraft:chiseled_stone_bricks":
		return ruinedPortalAgeFullBlock(mossiness, random)
	case "minecraft:obsidian":
		if random.nextFloat() < 0.15 {
			return SurfaceBlock{Name: "minecraft:crying_obsidian"}, true
		}
		return SurfaceBlock{}, false
	}
	if ruinedPortalBlockStateInTag(state, "minecraft:stairs") {
		return ruinedPortalAgeStairs(state, mossiness, random)
	}
	if ruinedPortalBlockStateInTag(state, "minecraft:slabs") {
		if random.nextFloat() < mossiness {
			return SurfaceBlock{Name: "minecraft:mossy_stone_brick_slab", Properties: cloneStringMap(state.Properties)}, true
		}
		return SurfaceBlock{}, false
	}
	if ruinedPortalBlockStateInTag(state, "minecraft:walls") {
		if random.nextFloat() < mossiness {
			return SurfaceBlock{Name: "minecraft:mossy_stone_brick_wall", Properties: cloneStringMap(state.Properties)}, true
		}
		return SurfaceBlock{}, false
	}
	return SurfaceBlock{}, false
}

func ruinedPortalBlockStateInTag(state SurfaceBlock, tag string) bool {
	id, err := registry.BlockStateID(state.Name)
	if err != nil {
		return false
	}
	return registry.BlockTagContains(tag, id)
}

func ruinedPortalAgeFullBlock(mossiness float32, random *legacyRandom) (SurfaceBlock, bool) {
	if random.nextFloat() >= 0.5 {
		return SurfaceBlock{}, false
	}
	if random.nextFloat() < mossiness {
		if random.nextIntBounded(2) == 0 {
			return SurfaceBlock{Name: "minecraft:mossy_stone_bricks"}, true
		}
		return ruinedPortalRandomStairs(random, "minecraft:mossy_stone_brick_stairs"), true
	}
	if random.nextIntBounded(2) == 0 {
		return SurfaceBlock{Name: "minecraft:cracked_stone_bricks"}, true
	}
	return ruinedPortalRandomStairs(random, "minecraft:stone_brick_stairs"), true
}

func ruinedPortalAgeStairs(state SurfaceBlock, mossiness float32, random *legacyRandom) (SurfaceBlock, bool) {
	if random.nextFloat() >= 0.5 {
		return SurfaceBlock{}, false
	}
	if random.nextFloat() < mossiness {
		if random.nextIntBounded(2) == 0 {
			return SurfaceBlock{Name: "minecraft:mossy_stone_brick_stairs", Properties: cloneStringMap(state.Properties)}, true
		}
		return SurfaceBlock{Name: "minecraft:mossy_stone_brick_slab"}, true
	}
	if random.nextIntBounded(2) == 0 {
		return SurfaceBlock{Name: "minecraft:stone_slab"}, true
	}
	return SurfaceBlock{Name: "minecraft:stone_brick_slab"}, true
}

// ruinedPortalRandomStairs 对应 BlockAgeProcessor.getRandomFacingStairs：
// Direction.Plane.HORIZONTAL.getRandomDirection 后取 Half.values()。
func ruinedPortalRandomStairs(random *legacyRandom, name string) SurfaceBlock {
	facing := [...]string{"north", "east", "south", "west"}[random.nextIntBounded(4)]
	half := [...]string{"top", "bottom"}[random.nextIntBounded(2)]
	return SurfaceBlock{Name: name, Properties: map[string]string{
		"facing": facing, "half": half, "shape": "straight", "waterlogged": "false",
	}}
}

var ruinedPortalBlackstoneReplacements = map[string]string{
	"minecraft:cobblestone":              "minecraft:blackstone",
	"minecraft:mossy_cobblestone":        "minecraft:blackstone",
	"minecraft:stone":                    "minecraft:polished_blackstone",
	"minecraft:stone_bricks":             "minecraft:polished_blackstone_bricks",
	"minecraft:mossy_stone_bricks":       "minecraft:polished_blackstone_bricks",
	"minecraft:cobblestone_stairs":       "minecraft:blackstone_stairs",
	"minecraft:mossy_cobblestone_stairs": "minecraft:blackstone_stairs",
	"minecraft:stone_stairs":             "minecraft:polished_blackstone_stairs",
	"minecraft:stone_brick_stairs":       "minecraft:polished_blackstone_brick_stairs",
	"minecraft:mossy_stone_brick_stairs": "minecraft:polished_blackstone_brick_stairs",
	"minecraft:cobblestone_slab":         "minecraft:blackstone_slab",
	"minecraft:mossy_cobblestone_slab":   "minecraft:blackstone_slab",
	"minecraft:smooth_stone_slab":        "minecraft:polished_blackstone_slab",
	"minecraft:stone_slab":               "minecraft:polished_blackstone_slab",
	"minecraft:stone_brick_slab":         "minecraft:polished_blackstone_brick_slab",
	"minecraft:mossy_stone_brick_slab":   "minecraft:polished_blackstone_brick_slab",
	"minecraft:cobblestone_wall":         "minecraft:blackstone_wall",
	"minecraft:mossy_cobblestone_wall":   "minecraft:blackstone_wall",
	"minecraft:stone_brick_wall":         "minecraft:polished_blackstone_brick_wall",
	"minecraft:mossy_stone_brick_wall":   "minecraft:polished_blackstone_brick_wall",
	"minecraft:cracked_stone_bricks":     "minecraft:cracked_polished_blackstone_bricks",
	"minecraft:chiseled_stone_bricks":    "minecraft:chiseled_polished_blackstone",
	"minecraft:iron_bars":                "minecraft:iron_chain",
}

// applyRuinedPortalBlackstone 对应 BlackstoneReplaceProcessor：替换表固定、
// 不消耗随机数；只保留原版会复制的 facing/half/type 属性。
func applyRuinedPortalBlackstone(template *structureTemplate) {
	for index := range template.Blocks {
		block := &template.Blocks[index]
		if block.State < 0 || block.State >= len(template.Palette) {
			continue
		}
		state := template.Palette[block.State]
		next := ruinedPortalBlackstoneState(state)
		if state.Equal(next) {
			continue
		}
		block.State = appendRuinedPortalPaletteState(template, next)
	}
}

func ruinedPortalBlackstoneState(state SurfaceBlock) SurfaceBlock {
	name, ok := ruinedPortalBlackstoneReplacements[state.Name]
	if !ok {
		return state
	}
	var properties map[string]string
	switch {
	case strings.HasSuffix(name, "_stairs"):
		// BlackstoneReplaceProcessor 只复制 FACING/HALF；默认状态补齐
		// SHAPE=straight、WATERLOGGED=false。
		properties = make(map[string]string, 4)
		properties["shape"] = "straight"
		properties["waterlogged"] = "false"
		if value, ok := state.Properties["facing"]; ok {
			properties["facing"] = value
		}
		if value, ok := state.Properties["half"]; ok {
			properties["half"] = value
		}
	case strings.HasSuffix(name, "_slab"):
		// 只复制 TYPE；WATERLOGGED 保持默认 false。
		properties = make(map[string]string, 2)
		properties["waterlogged"] = "false"
		if value, ok := state.Properties["type"]; ok {
			properties["type"] = value
		}
	}
	return SurfaceBlock{Name: name, Properties: properties}
}

// postProcessRuinedPortalPiece 在模板放置后执行 setup 的 postProcess 残差。
// 返回值是本次写入的方块数。通用 placeTemplate 的 air 规则保持不变：
// 只有 air_pocket=true 的废弃传送门才会按模板空气位置挖空。
func postProcessRuinedPortalPiece(chunk *GeneratedChunk, piece structurePiece) int {
	if chunk == nil || piece.template == nil || piece.ruinedPortal == nil {
		return 0
	}
	// 原版 RuleProcessor 在放置阶段把 gold_block 换成空气；gmcs 的通用
	// placeTemplate 在规则执行后才判断“模板空气不覆盖已有地形”，会跳过
	// 规则生成的空气。这里按同一条 30% 规则在 postProcess 补写，保持原版
	// 可见结果；对已经是空气的位置是幂等的。gold 规则必须先于 vines/
	// overgrown，因为后者会读取相邻支撑方块。
	written := applyRuinedPortalGoldRule(chunk, piece)
	if piece.ruinedPortal.airPocket {
		written += carveRuinedPortalAirPocket(chunk, piece)
	}
	if piece.ruinedPortal.vines {
		written += growRuinedPortalVines(chunk, piece)
	}
	if piece.ruinedPortal.overgrown {
		written += growRuinedPortalOvergrowth(chunk, piece)
	}
	return written
}

// applyRuinedPortalGoldRule 补执行 gold_block 30% 变空气的规则，并遵守
// ProtectedBlockProcessor/LavaSubmergedBlockProcessor 的边界（见
// ruinedPortalProcessorBoundaryAllows）。随机源与 RuleProcessor 相同：
// LegacyRandomSource(Mth.getSeed(放置后的世界坐标))。
func applyRuinedPortalGoldRule(chunk *GeneratedChunk, piece structurePiece) int {
	if chunk == nil || piece.template == nil {
		return 0
	}
	air := SurfaceBlock{Name: "minecraft:air"}
	written := 0
	for _, block := range piece.template.Blocks {
		if block.State < 0 || block.State >= len(piece.template.Palette) {
			continue
		}
		if piece.template.Palette[block.State].Name != "minecraft:gold_block" {
			continue
		}
		local := transformTemplatePos(block.Pos, piece.template.Size, piece.rotation, piece.mirror)
		x, y, z := piece.origin[0]+local[0], piece.origin[1]+local[1], piece.origin[2]+local[2]
		if !chunk.InRange(x, y, z) {
			continue
		}
		random := newLegacyRandom(mthGetSeed(x, y, z))
		if random.nextFloat() >= ruinedPortalGoldRuleProbability {
			continue
		}
		current := chunk.BlockAt(x, y, z)
		if current.IsAir() || !ruinedPortalProcessorBoundaryAllows(current) {
			continue
		}
		chunk.SetBlock(x, y, z, air)
		written++
	}
	return written
}

// ruinedPortalProcessorBoundaryAllows 复刻 RuinedPortalPiece 放置处理器链的
// 两个边界（均读取放置前的世界方块）：
//   - ProtectedBlockProcessor(BlockTags.FEATURES_CANNOT_REPLACE)：世界方块
//     在保护标签内时，该位置的所有放置被丢弃；
//   - LavaSubmergedBlockProcessor：世界位置是岩浆且待放置方块没有完整
//     碰撞形状时（空气/台阶等），放置结果被改回岩浆。
//
// gmcs 在放置后补写空气，因此用当前方块近似“放置前世界状态”；对单个
// 模板 piece，目标位置不会被该 piece 的其它方块覆盖，因此二者一致。
func ruinedPortalProcessorBoundaryAllows(world SurfaceBlock) bool {
	if world.IsLava() {
		return false
	}
	state, err := registry.BlockStateID(world.Name)
	if err != nil {
		return true
	}
	return !registry.BlockTagContains("minecraft:features_cannot_replace", state)
}

// carveRuinedPortalAirPocket 对应 BlockIgnoreProcessor 在 air_pocket=true 时
// 不再忽略模板空气的效果。gmcs 不改通用 placeTemplate，而是在放置后把模板
// 空气坐标显式写成空气；air_pocket=false 时模板空气仍完全不覆盖已有地形。
// 原版这条空气放置仍会经过 ProtectedBlockProcessor/LavaSubmergedBlockProcessor，
// 所以 protected 方块与岩浆位置不会被挖空。
func carveRuinedPortalAirPocket(chunk *GeneratedChunk, piece structurePiece) int {
	if chunk == nil || piece.template == nil || piece.ruinedPortal == nil || !piece.ruinedPortal.airPocket {
		return 0
	}
	air := SurfaceBlock{Name: "minecraft:air"}
	carved := 0
	for _, block := range piece.template.Blocks {
		if block.State < 0 || block.State >= len(piece.template.Palette) {
			continue
		}
		if !piece.template.Palette[block.State].IsAir() {
			continue
		}
		local := transformTemplatePos(block.Pos, piece.template.Size, piece.rotation, piece.mirror)
		x, y, z := piece.origin[0]+local[0], piece.origin[1]+local[1], piece.origin[2]+local[2]
		if !chunk.InRange(x, y, z) {
			continue
		}
		if !ruinedPortalProcessorBoundaryAllows(chunk.BlockAt(x, y, z)) {
			continue
		}
		chunk.SetBlock(x, y, z, air)
		carved++
	}
	return carved
}

var (
	ruinedPortalHorizontalDirections = [4][3]int{{0, 0, -1}, {1, 0, 0}, {0, 0, 1}, {-1, 0, 0}}
	ruinedPortalHorizontalFaces      = [4]string{"north", "east", "south", "west"}
)

// growRuinedPortalVines 对应 RuinedPortalPiece.addVine：遍历结构包围盒，
// 对非空气/非藤蔓方块随机选择一个水平面，若相邻位置是空气且该面可附着，
// 就在相邻位置放一株藤蔓。原版用 WorldGenLevel 的完整碰撞形状判断可附着
// 面；gmcs 这里用 solidRender 近似，并把写入限制在当前区块内。
func growRuinedPortalVines(chunk *GeneratedChunk, piece structurePiece) int {
	if chunk == nil || piece.template == nil || piece.ruinedPortal == nil || !piece.ruinedPortal.vines {
		return 0
	}
	minX, minY, minZ, maxX, maxY, maxZ, ok := ruinedPortalPieceBounds(piece)
	if !ok {
		return 0
	}
	placed := 0
	for y := max(minY, chunk.MinY); y <= min(maxY, chunk.MinY+chunk.Height-1); y++ {
		for z := max(minZ, chunk.MinZ); z <= min(maxZ, chunk.MinZ+15); z++ {
			for x := max(minX, chunk.MinX); x <= min(maxX, chunk.MinX+15); x++ {
				state := chunk.BlockAt(x, y, z)
				if state.IsAir() || state.Name == "minecraft:vine" || !ruinedPortalVineSupport(state) {
					continue
				}
				random := newFeatureRandom(mthGetSeed(x, y, z))
				index := random.nextIntBounded(4)
				direction := ruinedPortalHorizontalDirections[index]
				nx, nz := x+direction[0], z+direction[2]
				if !chunk.InRange(nx, y, nz) || !chunk.BlockAt(nx, y, nz).IsAir() {
					continue
				}
				properties := map[string]string{
					"north": "false", "east": "false", "south": "false", "west": "false",
					"up": "false", "waterlogged": "false",
				}
				properties[ruinedPortalHorizontalFaces[index]] = "true"
				chunk.SetBlock(nx, y, nz, SurfaceBlock{Name: "minecraft:vine", Properties: properties})
				placed++
			}
		}
	}
	return placed
}

// ruinedPortalVineSupport 是 Block.canSupportCenter 的近似：只有完整固体
// 渲染面才允许藤蔓附着，空气/流体/藤蔓/非完整方块都拒绝。原版按 VoxelShape
// 的六个面判断，gmcs 没有逐状态碰撞形状，因此用 solidRender 作为保守近似。
func ruinedPortalVineSupport(state SurfaceBlock) bool {
	if state.IsAir() || state.Name == "minecraft:vine" || state.HasFluid() {
		return false
	}
	return solidRenderBlock(state)
}

// growRuinedPortalOvergrowth 对应 RuinedPortalPiece.addOvergrown：遍历包围盒，
// 50% 概率把上方为空气的下界岩改成 persistent 丛林树叶。原版随机流来自
// StructurePiece.postProcess；这里按目标位置派生稳定的 Xoroshiro 随机源，
// 便于独立测试且不影响其它结构。
//
// 近似：原版 postProcess 先执行 getSurfaceY 驱动的 netherrack 表面扩散，再对
// 扩散出的下界岩做 overgrown；本实现只覆盖模板内已经存在的下界岩表面，因此
// 树叶覆盖范围比原版小，但概率/方块状态/上方空气约束与原版一致。
func growRuinedPortalOvergrowth(chunk *GeneratedChunk, piece structurePiece) int {
	if chunk == nil || piece.template == nil || piece.ruinedPortal == nil || !piece.ruinedPortal.overgrown {
		return 0
	}
	minX, minY, minZ, maxX, maxY, maxZ, ok := ruinedPortalPieceBounds(piece)
	if !ok {
		return 0
	}
	leaves := SurfaceBlock{
		Name: "minecraft:jungle_leaves",
		Properties: map[string]string{
			"distance": "7", "persistent": "true", "waterlogged": "false",
		},
	}
	grown := 0
	for y := max(minY, chunk.MinY); y <= min(maxY, chunk.MinY+chunk.Height-1); y++ {
		for z := max(minZ, chunk.MinZ); z <= min(maxZ, chunk.MinZ+15); z++ {
			for x := max(minX, chunk.MinX); x <= min(maxX, chunk.MinX+15); x++ {
				if chunk.BlockAt(x, y, z).Name != "minecraft:netherrack" {
					continue
				}
				if !chunk.InRange(x, y+1, z) || !chunk.BlockAt(x, y+1, z).IsAir() {
					continue
				}
				random := newFeatureRandom(mthGetSeed(x, y, z))
				if random.nextFloat() >= 0.5 {
					continue
				}
				chunk.SetBlock(x, y+1, z, leaves)
				grown++
			}
		}
	}
	return grown
}

func ruinedPortalPieceBounds(piece structurePiece) (minX, minY, minZ, maxX, maxY, maxZ int, ok bool) {
	if piece.template == nil {
		return 0, 0, 0, 0, 0, 0, false
	}
	size := transformedSize(piece.template.Size, piece.rotation)
	if size[0] <= 0 || size[1] <= 0 || size[2] <= 0 {
		return 0, 0, 0, 0, 0, 0, false
	}
	return piece.origin[0], piece.origin[1], piece.origin[2],
		piece.origin[0] + size[0] - 1, piece.origin[1] + size[1] - 1, piece.origin[2] + size[2] - 1, true
}
