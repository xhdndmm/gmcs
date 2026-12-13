//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"encoding/json"
	"fmt"
)

// parseTemplatePoolWithLists 是 parseTemplatePool 的 list_pool_element 版本。
//
// 1.21.11 的 pillager_outpost/towers 与 ancient_city/structures 在
// list_pool_element.elements 里直接放元素对象（没有 weight/element 包装），
// 而通用 parsePoolElement 只接受带 element 字段的包装形式，导致这两个池
// 解析失败：前哨站没有瞭望塔、远古城市没有任何内部建筑。这里同时接受两种
// 形式，供结构运行时统一使用；普通池的解析结果与 parseTemplatePool 一致。
func parseTemplatePoolWithLists(raw []byte) (*templatePool, error) {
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
	for index, entry := range encoded.Elements {
		element, err := parsePoolElementWithLists(entry.Element)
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

// parsePoolElementWithLists 解析单个模板池元素，并保留 list_pool_element
// 的每个子元素。子元素可以是直接的 single/legacy/feature/list 元素，也可以
// 是带 weight/element 的包装；原版 list 的子元素按顺序全部放置。
func parsePoolElementWithLists(raw json.RawMessage) (templatePoolElementDef, error) {
	var encoded struct {
		Type        string            `json:"type"`
		ElementType string            `json:"element_type"`
		Location    string            `json:"location"`
		Feature     string            `json:"feature"`
		Projection  string            `json:"projection"`
		Processors  json.RawMessage   `json:"processors"`
		Elements    []json.RawMessage `json:"elements"`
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
	for index, entryRaw := range encoded.Elements {
		childRaw := entryRaw
		weight := 1
		var wrapper struct {
			Weight  int             `json:"weight"`
			Element json.RawMessage `json:"element"`
		}
		if err := json.Unmarshal(entryRaw, &wrapper); err == nil && len(wrapper.Element) > 0 {
			childRaw = wrapper.Element
			if wrapper.Weight > 0 {
				weight = wrapper.Weight
			}
		}
		child, err := parsePoolElementWithLists(childRaw)
		if err != nil {
			return templatePoolElementDef{}, fmt.Errorf("elements[%d]：%w", index, err)
		}
		def.Elements = append(def.Elements, templatePoolElement{Weight: weight, Element: child})
	}
	return def, nil
}

// jigsawElementPiecesAtBox 把单个模板池元素物化为一个或多个 structurePiece。
// list_pool_element 在原版里会在同一位置依次放置所有子元素；这里把每个子
// 模板展开成独立片段，保留各自的 rotation/projection/processors，供放置、
// 持久化与连接展开复用。空子元素被跳过；嵌套 list 递归展开。
func (r *structureRuntime) jigsawElementPiecesAtBox(element templatePoolElementDef, position [3]int, rotation templateRotation) []structurePiece {
	if isEmptyPoolElement(element) {
		return nil
	}
	if isListPoolElement(element) {
		pieces := make([]structurePiece, 0, len(element.Elements))
		for _, entry := range element.Elements {
			child := entry.Element
			if child.Projection == "" {
				child.Projection = poolElementProjection(element)
			}
			pieces = append(pieces, r.jigsawElementPiecesAtBox(child, position, rotation)...)
		}
		return pieces
	}
	if isSinglePoolElement(element) {
		template, ok := r.jigsawElementTemplate(element)
		if !ok {
			return nil
		}
		box := r.jigsawElementBox(element, template, position, rotation)
		return []structurePiece{makeJigsawPieceAtBox(element, template, position, rotation, box)}
	}
	if isFeaturePoolElement(element) {
		box := r.jigsawElementBox(element, nil, position, rotation)
		return []structurePiece{makeJigsawPieceAtBox(element, nil, position, rotation, box)}
	}
	return nil
}
