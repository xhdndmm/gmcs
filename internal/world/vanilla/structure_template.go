//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

// structureTemplate 是原版 structure/*.nbt 的内存表示。
type structureTemplate struct {
	Size    [3]int
	Palette []SurfaceBlock
	// Palettes 保存多调色板模板的全部原始调色板；Palette 是当前选中调色板。
	Palettes [][]SurfaceBlock
	Blocks   []templateBlock
	Entities []nbtCompound
	// rules execute against the placed world position. Street processors inspect
	// location predicates such as "is this position water?" and cannot be
	// materialized before the template is placed.
	rules []processorRule
	// protectedBlocks 是 protected_blocks 处理器的标签/方块集合；放置时若该
	// 位置已存在的世界方块命中集合，则保留世界方块而不是覆盖模板方块。
	protectedBlocks []map[string]struct{}
	// lavaSubmerged 对应 lava_submerged_block 处理器：放置时若世界位置为
	// 熔岩则改写为黑曜石。
	lavaSubmerged bool
	// gravityHeightmap/gravityOffset 对应 gravity 处理器（高度图与偏移）。
	gravityHeightmap string
	gravityOffset    int
	// paletteRoll 保存已预先选定多调色板时的原始调色板数量，使放置阶段仍
	// 消费与原版相同次数/相同绑定的随机数，保持一致随机流。
	paletteRoll   int
	cachedJigsaws []jigsawBlock
	jigsawsReady  bool
}

type templateBlock struct {
	Pos   [3]int
	State int
	NBT   nbtCompound
}

// jigsawBlock 是模板中 jigsaw 方块实体携带的连接信息。
type jigsawBlock struct {
	Pos               [3]int
	Name              string
	Target            string
	Pool              string
	FinalState        string
	Joint             string
	Direction         string
	TopDirection      string
	SelectionPriority int
	PlacementPriority int
}

// templatePool 是原版 template_pool JSON 的解析结果。
type templatePool struct {
	Fallback string
	Elements []templatePoolElement
}

type templatePoolElement struct {
	Weight  int
	Element templatePoolElementDef
}

type templatePoolElementDef struct {
	Type       string
	Location   string
	Feature    string
	Projection string
	Processors string
	Elements   []templatePoolElement
}

// parseStructureTemplate 解析 gzip/裸 NBT 结构模板。
func parseStructureTemplate(raw []byte) (*structureTemplate, error) {
	root, err := decodeNBT(raw)
	if err != nil {
		return nil, err
	}
	template := &structureTemplate{}
	if size, ok := nbtInts(root["size"]); ok && len(size) == 3 {
		template.Size = [3]int{size[0], size[1], size[2]}
	} else {
		return nil, fmt.Errorf("结构模板缺少 size")
	}
	parsePalette := func(raw []any) ([]SurfaceBlock, error) {
		palette := make([]SurfaceBlock, 0, len(raw))
		for index, entry := range raw {
			compound, ok := nbtCompoundValue(entry)
			if !ok {
				return nil, fmt.Errorf("palette[%d] 不是 compound", index)
			}
			name, _ := nbtStringValue(compound["Name"])
			var properties map[string]string
			if props, ok := nbtCompoundValue(compound["Properties"]); ok && len(props) > 0 {
				properties = make(map[string]string, len(props))
				for key, value := range props {
					if text, ok := nbtStringValue(value); ok {
						properties[key] = text
					}
				}
			}
			palette = append(palette, SurfaceBlock{Name: qualify(name), Properties: properties})
		}
		return palette, nil
	}
	if palette, ok := root["palette"].([]any); ok {
		parsed, err := parsePalette(palette)
		if err != nil {
			return nil, err
		}
		template.Palette = parsed
	} else if palettes, ok := root["palettes"].([]any); ok && len(palettes) > 0 {
		template.Palettes = make([][]SurfaceBlock, 0, len(palettes))
		for _, rawPalette := range palettes {
			raw, ok := rawPalette.([]any)
			if !ok {
				return nil, fmt.Errorf("palettes 项不是列表")
			}
			parsed, err := parsePalette(raw)
			if err != nil {
				return nil, err
			}
			template.Palettes = append(template.Palettes, parsed)
		}
		template.Palette = template.Palettes[0]
	}
	if blocks, ok := root["blocks"].([]any); ok {
		template.Blocks = make([]templateBlock, 0, len(blocks))
		for index, entry := range blocks {
			compound, ok := nbtCompoundValue(entry)
			if !ok {
				return nil, fmt.Errorf("blocks[%d] 不是 compound", index)
			}
			pos, ok := nbtInts(compound["pos"])
			if !ok || len(pos) != 3 {
				return nil, fmt.Errorf("blocks[%d] 的 pos 非法", index)
			}
			state, _ := compound["state"].(int32)
			block := templateBlock{Pos: [3]int{pos[0], pos[1], pos[2]}, State: int(state)}
			if data, ok := nbtCompoundValue(compound["nbt"]); ok {
				block.NBT = data
			}
			template.Blocks = append(template.Blocks, block)
		}
	}
	if entities, ok := root["entities"].([]any); ok {
		template.Entities = make([]nbtCompound, 0, len(entities))
		for _, entry := range entities {
			if compound, ok := nbtCompoundValue(entry); ok {
				template.Entities = append(template.Entities, compound)
			}
		}
	}
	if len(template.Palette) == 0 && len(template.Blocks) > 0 {
		return nil, fmt.Errorf("结构模板有方块但没有 palette")
	}
	template.cachedJigsaws = template.computeJigsawBlocks()
	template.jigsawsReady = true
	return template, nil
}

// cachedJigsawBlocks 返回只读的缓存 jigsaw 连接块列表，调用方不得修改返回切片。
func (t *structureTemplate) cachedJigsawBlocks() []jigsawBlock {
	if t.jigsawsReady {
		return t.cachedJigsaws
	}
	return t.computeJigsawBlocks()
}

// jigsawBlocks 返回模板中的 jigsaw 连接块副本（允许调用方原地洗牌）。
func (t *structureTemplate) jigsawBlocks() []jigsawBlock {
	src := t.cachedJigsawBlocks()
	if len(src) == 0 {
		return nil
	}
	out := make([]jigsawBlock, len(src))
	copy(out, src)
	return out
}

func (t *structureTemplate) computeJigsawBlocks() []jigsawBlock {
	var result []jigsawBlock
	for i := range t.Blocks {
		block := &t.Blocks[i]
		if block.NBT == nil {
			continue
		}
		id, _ := nbtStringValue(block.NBT["id"])
		if id != "minecraft:jigsaw" && id != "jigsaw" {
			continue
		}
		jigsaw := jigsawBlock{Pos: block.Pos}
		if block.State >= 0 && block.State < len(t.Palette) {
			orientation := t.Palette[block.State].Properties["orientation"]
			if orientation != "" {
				dir, rest, hasRest := strings.Cut(orientation, "_")
				jigsaw.Direction = dir
				if hasRest {
					top, _, _ := strings.Cut(rest, "_")
					jigsaw.TopDirection = top
				}
			}
		}
		name, _ := nbtStringValue(block.NBT["name"])
		target, _ := nbtStringValue(block.NBT["target"])
		pool, _ := nbtStringValue(block.NBT["pool"])
		jigsaw.Name = qualify(name)
		jigsaw.Target = qualify(target)
		jigsaw.Pool = qualify(pool)
		if jigsaw.Name == "" {
			jigsaw.Name = "minecraft:empty"
		}
		if jigsaw.Target == "" {
			jigsaw.Target = "minecraft:empty"
		}
		if jigsaw.Pool == "" {
			jigsaw.Pool = "minecraft:empty"
		}
		jigsaw.FinalState, _ = nbtStringValue(block.NBT["final_state"])
		jigsaw.Joint, _ = nbtStringValue(block.NBT["joint"])
		if jigsaw.Joint == "" {
			if jigsaw.Direction == "up" || jigsaw.Direction == "down" {
				jigsaw.Joint = "rollable"
			} else {
				jigsaw.Joint = "aligned"
			}
		}
		jigsaw.SelectionPriority = nbtIntValue(block.NBT["selection_priority"])
		jigsaw.PlacementPriority = nbtIntValue(block.NBT["placement_priority"])
		result = append(result, jigsaw)
	}
	if len(result) > 1 {
		slices.SortStableFunc(result, func(a, b jigsawBlock) int {
			if a.Pos[1] != b.Pos[1] {
				return cmp.Compare(a.Pos[1], b.Pos[1])
			}
			if a.Pos[0] != b.Pos[0] {
				return cmp.Compare(a.Pos[0], b.Pos[0])
			}
			return cmp.Compare(a.Pos[2], b.Pos[2])
		})
	}
	return result
}

func nbtIntValue(value any) int {
	switch number := value.(type) {
	case int8:
		return int(number)
	case int16:
		return int(number)
	case int32:
		return int(number)
	case int64:
		return int(number)
	}
	return 0
}

// parseTemplatePool 解析 template_pool JSON。
func parseTemplatePool(raw []byte) (*templatePool, error) {
	var encoded struct {
		Fallback string `json:"fallback"`
		Elements []struct {
			Weight  int             `json:"weight"`
			Element json.RawMessage `json:"element"`
		} `json:"elements"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return nil, err
	}
	pool := &templatePool{Fallback: qualify(encoded.Fallback)}
	if len(encoded.Elements) > 0 {
		pool.Elements = make([]templatePoolElement, 0, len(encoded.Elements))
	}
	for index, entry := range encoded.Elements {
		element, err := parsePoolElement(entry.Element)
		if err != nil {
			return nil, fmt.Errorf("elements[%d]：%w", index, err)
		}
		weight := entry.Weight
		if weight == 0 {
			weight = 1
		}
		pool.Elements = append(pool.Elements, templatePoolElement{Weight: weight, Element: element})
	}
	return pool, nil
}

const maxPoolElementDepth = 16

func parsePoolElement(raw json.RawMessage) (templatePoolElementDef, error) {
	return parsePoolElementDepth(raw, 0)
}

func parsePoolElementDepth(raw json.RawMessage, depth int) (templatePoolElementDef, error) {
	if depth > maxPoolElementDepth {
		return templatePoolElementDef{}, fmt.Errorf("template pool element nesting exceeds %d", maxPoolElementDepth)
	}
	var encoded struct {
		Type        string          `json:"type"`
		ElementType string          `json:"element_type"`
		Location    string          `json:"location"`
		Feature     string          `json:"feature"`
		Projection  string          `json:"projection"`
		Processors  json.RawMessage `json:"processors"`
		// list_pool_element 的 elements 是直接的元素数组（无 weight/element
		// 包装）；为兼容两种形态先保留原始 JSON 再逐项解析。
		Elements []json.RawMessage `json:"elements"`
	}
	if err := json.Unmarshal(raw, &encoded); err != nil {
		return templatePoolElementDef{}, err
	}
	elementType := encoded.Type
	if elementType == "" {
		elementType = encoded.ElementType
	}
	def := templatePoolElementDef{
		Type:       qualify(elementType),
		Location:   qualify(encoded.Location),
		Feature:    qualify(encoded.Feature),
		Projection: encoded.Projection,
	}
	if len(encoded.Processors) != 0 {
		var processor string
		if err := json.Unmarshal(encoded.Processors, &processor); err == nil {
			def.Processors = qualify(processor)
		}
	}
	if len(encoded.Elements) > 0 {
		def.Elements = make([]templatePoolElement, 0, len(encoded.Elements))
	}
	for _, rawEntry := range encoded.Elements {
		var wrapped struct {
			Weight  int             `json:"weight"`
			Element json.RawMessage `json:"element"`
		}
		if err := json.Unmarshal(rawEntry, &wrapped); err != nil {
			return templatePoolElementDef{}, err
		}
		weight := wrapped.Weight
		if weight == 0 {
			weight = 1
		}
		rawElement := wrapped.Element
		if len(rawElement) == 0 {
			// list_pool_element 的直接子元素：整项就是 element，权重默认 1。
			rawElement = rawEntry
		}
		element, err := parsePoolElementDepth(rawElement, depth+1)
		if err != nil {
			return templatePoolElementDef{}, err
		}
		def.Elements = append(def.Elements, templatePoolElement{Weight: weight, Element: element})
	}
	return def, nil
}
