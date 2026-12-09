//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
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
	Output              *SurfaceBlock
	OutputAir           bool
	Limit               int
}

// encodedProcessor 是一个 processor_list 条目的 JSON 结构。Delegate/Limit 供
// capped 包装器使用（数据包中的 capped 通常委托给 rule）。
type encodedProcessor struct {
	Type      string          `json:"processor_type"`
	Integrity float32         `json:"integrity"`
	Rottable  json.RawMessage `json:"rottable_blocks"`
	Value     json.RawMessage `json:"value"`
	Blocks    json.RawMessage `json:"blocks"`
	Rules     []encodedRule   `json:"rules"`
	Delegate  json.RawMessage `json:"delegate"`
	Limit     int32           `json:"limit"`
}

type encodedRule struct {
	InputPredicate struct {
		PredicateType string            `json:"predicate_type"`
		Block         string            `json:"block"`
		Tag           string            `json:"tag"`
		Properties    map[string]string `json:"properties"`
		Probability   float32           `json:"probability"`
	} `json:"input_predicate"`
	LocationPredicate struct {
		PredicateType string            `json:"predicate_type"`
		Block         string            `json:"block"`
		Tag           string            `json:"tag"`
		Properties    map[string]string `json:"properties"`
		Probability   float32           `json:"probability"`
	} `json:"location_predicate"`
	OutputState json.RawMessage `json:"output_state"`
}

type encodedProcessorList struct {
	Processors []encodedProcessor `json:"processors"`
}

// applyProcessorList 对模板做一份副本并应用 processor_list。
// 支持 block_rot / protected_blocks / block_ignore / rule / capped(rule)。
func (r *structureRuntime) applyProcessorList(template *structureTemplate, name string, random *legacyRandom) *structureTemplate {
	if name == "" {
		return template
	}
	raw, ok := r.data.ProcessorList(name)
	if !ok {
		return template
	}
	var encoded encodedProcessorList
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return template
	}
	clone := &structureTemplate{
		Size:     template.Size,
		Palette:  append([]SurfaceBlock(nil), template.Palette...),
		Blocks:   append([]templateBlock(nil), template.Blocks...),
		Entities: append([]nbtCompound(nil), template.Entities...),
		rules:    append([]processorRule(nil), template.rules...),
	}
	for _, processor := range encoded.Processors {
		switch qualify(processor.Type) {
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
			for i := range clone.Blocks {
				if clone.Blocks[i].State < 0 || clone.Blocks[i].State >= len(clone.Palette) {
					continue
				}
				block := clone.Palette[clone.Blocks[i].State]
				if !processorMatches(rottable, block.Name) {
					continue
				}
				if random.nextFloat() > processor.Integrity {
					clone.Blocks[i].State = -1
				}
			}
		case "minecraft:protected_blocks":
			protected := parseBlockList(processor.Value)
			for i := range clone.Blocks {
				if clone.Blocks[i].State < 0 || clone.Blocks[i].State >= len(clone.Palette) {
					continue
				}
				if processorMatches(protected, clone.Palette[clone.Blocks[i].State].Name) {
					clone.Blocks[i].State = -1
				}
			}
		case "minecraft:block_ignore":
			ignored := parseBlockList(processor.Blocks)
			for i := range clone.Blocks {
				if clone.Blocks[i].State < 0 || clone.Blocks[i].State >= len(clone.Palette) {
					continue
				}
				if processorMatches(ignored, clone.Palette[clone.Blocks[i].State].Name) {
					clone.Blocks[i].State = -1
				}
			}
		case "minecraft:rule":
			clone.rules = append(clone.rules, parseProcessorRules(processor.Rules, 0)...)
		case "minecraft:capped":
			var delegate encodedProcessor
			if err := json.Unmarshal(processor.Delegate, &delegate); err != nil {
				continue
			}
			if qualify(delegate.Type) == "minecraft:rule" {
				clone.rules = append(clone.rules, parseProcessorRules(delegate.Rules, int(processor.Limit))...)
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
		rules = append(rules, processorRule{
			InputType:           inputType,
			Block:               qualify(rule.InputPredicate.Block),
			Tag:                 strings.TrimPrefix(rule.InputPredicate.Tag, "#"),
			Properties:          rule.InputPredicate.Properties,
			Probability:         rule.InputPredicate.Probability,
			LocationType:        locationType,
			LocationBlock:       qualify(rule.LocationPredicate.Block),
			LocationTag:         strings.TrimPrefix(rule.LocationPredicate.Tag, "#"),
			LocationProperties:  rule.LocationPredicate.Properties,
			LocationProbability: rule.LocationPredicate.Probability,
			Output:              &outputCopy,
			Limit:               limit,
		})
	}
	return rules
}

// applyTemplateRules 在真实世界坐标执行 rule processor。原版 RuleProcessor
// 为每个目标位置创建 Mth.getSeed(pos) 随机源，location_predicate 读取放置
// 前的世界方块；这一步不能提前固化到模板调色板中。
func applyTemplateRules(template *structureTemplate, state SurfaceBlock, worldAt func(int, int, int) SurfaceBlock,
	x, y, z int, limits map[int]int) SurfaceBlock {
	if template == nil || len(template.rules) == 0 {
		return state
	}
	random := newLegacyRandom(mthGetSeed(x, y, z))
	for index, rule := range template.rules {
		if rule.Output == nil {
			continue
		}
		if rule.Limit > 0 && limits[index] >= rule.Limit {
			continue
		}
		if !processorInputMatches(rule.InputType, rule.Block, rule.Tag, rule.Properties, state) {
			continue
		}
		if rule.Probability > 0 && random.nextFloat() >= rule.Probability {
			continue
		}
		location := worldAt(x, y, z)
		if !processorLocationMatches(rule.LocationType, rule.LocationBlock, rule.LocationTag,
			rule.LocationProperties, rule.LocationProbability, location, random) {
			continue
		}
		limits[index]++
		state = *rule.Output
		break
	}
	return state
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
	applied := 0
	for _, rule := range rules {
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
		inputBlock := qualify(rule.InputPredicate.Block)
		inputTag := strings.TrimPrefix(rule.InputPredicate.Tag, "#")
		inputProperties := rule.InputPredicate.Properties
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
			if clone.Blocks[i].State < 0 || clone.Blocks[i].State >= len(clone.Palette) {
				continue
			}
			block := clone.Palette[clone.Blocks[i].State]
			if !processorInputMatches(inputType, inputBlock, inputTag, inputProperties, block) {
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
	if _, ok := blocks[name]; ok {
		return true
	}
	for key := range blocks {
		if strings.HasPrefix(key, "#") {
			if state, err := registry.BlockStateID(name); err == nil && registry.BlockTagContains(strings.TrimPrefix(key, "#"), state) {
				return true
			}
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
