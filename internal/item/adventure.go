//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"strconv"
	"strings"
)

// 冒险模式数据组件（1.21.11 data_component_type ID）。
const (
	ComponentCanPlaceOn      = 14
	ComponentCanBreak        = 15
	ComponentBlockEntityData = 58
	ComponentBlockState      = 74
)

// propertyMatcher 对应原版 StatePropertiesPredicate 的单个属性匹配：
// exact 非空表示精确值；hasRange 表示 [min,max] 闭区间（min/max 可空）。
type propertyMatcher struct {
	exact    string
	min, max string
	hasRange bool
}

type adventurePredicate struct {
	blocks     map[string]bool
	blockTags  map[string]bool
	wildBlocks bool
	props      map[string]propertyMatcher
}

// parseHolderSet 解析原版 HolderSet<Block>：VarInt(size+1)，0 表示标签名
// （ResourceLocation 字符串），否则为逐个 Holder（VarInt 0 + 元素注册表 ID，
// 或 VarInt id+1 引用）。
func parseHolderSet(payload []byte, offset int) (blocks map[string]bool, tags map[string]bool, wildcard bool, next int, ok bool) {
	countPlus, off, err := readVarInt(payload, offset)
	if err != nil || countPlus < 0 {
		return nil, nil, false, 0, false
	}
	if countPlus == 0 {
		tag, off2, err := readString(payload, off)
		if err != nil {
			return nil, nil, false, 0, false
		}
		return nil, map[string]bool{tag: true}, false, off2, true
	}
	count := int(countPlus - 1)
	if count <= 0 || count > 1024 {
		return nil, nil, false, 0, false
	}
	blocks = make(map[string]bool, count)
	for i := 0; i < count; i++ {
		id, off2, err := readVarInt(payload, off)
		if err != nil || id < 0 {
			return nil, nil, false, 0, false
		}
		off = off2
		rawID := id
		if id == 0 {
			rawID, off, err = readVarInt(payload, off)
			if err != nil || rawID < 0 {
				return nil, nil, false, 0, false
			}
		} else {
			rawID = id - 1
		}
		name, exists := registry.StaticEntryName("minecraft:block", rawID)
		if !exists {
			return nil, nil, false, 0, false
		}
		blocks[name] = true
	}
	return blocks, nil, false, off, true
}

// parseStateProperties 解析 StatePropertiesPredicate：VarInt 数量 + 每项
// （属性名、布尔/字符串数量匹配）。
func parseStateProperties(payload []byte, offset int) (map[string]propertyMatcher, int, bool) {
	count, off, err := readVarInt(payload, offset)
	if err != nil || count < 0 || count > 64 {
		return nil, 0, false
	}
	props := make(map[string]propertyMatcher, count)
	for i := int32(0); i < count; i++ {
		name, off2, err := readString(payload, off)
		if err != nil {
			return nil, 0, false
		}
		if off2 >= len(payload) {
			return nil, 0, false
		}
		mode := payload[off2]
		off2++
		off = off2
		var m propertyMatcher
		switch mode {
		case 1: // Either.left：精确字符串
			value, next, err := readString(payload, off)
			if err != nil {
				return nil, 0, false
			}
			m.exact = value
			m.hasRange = false
			off = next
		case 0: // Either.right：Optional<String> min + Optional<String> max
			m.hasRange = true
			if off >= len(payload) {
				return nil, 0, false
			}
			if payload[off] != 0 {
				off++
				value, next, err := readString(payload, off)
				if err != nil {
					return nil, 0, false
				}
				m.min = value
				off = next
			} else {
				off++
			}
			if off >= len(payload) {
				return nil, 0, false
			}
			if payload[off] != 0 {
				off++
				value, next, err := readString(payload, off)
				if err != nil {
					return nil, 0, false
				}
				m.max = value
				off = next
			} else {
				off++
			}
		default:
			return nil, 0, false
		}
		props[name] = m
	}
	return props, off, true
}

// parseAdventurePredicates 解析 AdventureModePredicate（can_place_on/can_break
// 组件负载）：Predicate 列表；每项 blocks 可选 HolderSet、state 可选属性谓词、
// NBT 可选（不支持的负载返回 ok=false，避免错误放行）。
func parseAdventurePredicates(payload []byte) ([]adventurePredicate, bool) {
	count, off, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > 1024 {
		return nil, false
	}
	preds := make([]adventurePredicate, 0, count)
	for i := int32(0); i < count; i++ {
		if off >= len(payload) {
			return nil, false
		}
		if payload[off] == 0 {
			return nil, false
		}
		off++
		blocks, tags, wild, next, ok := parseHolderSet(payload, off)
		if !ok {
			return nil, false
		}
		off = next
		pred := adventurePredicate{blocks: blocks, blockTags: tags, wildBlocks: wild}
		if off >= len(payload) {
			return nil, false
		}
		hasState := payload[off] != 0
		off++
		if hasState {
			props, next, ok := parseStateProperties(payload, off)
			if !ok {
				return nil, false
			}
			pred.props = props
			off = next
		}
		if off >= len(payload) {
			return nil, false
		}
		hasNBT := payload[off] != 0
		off++
		if hasNBT {
			return nil, false
		}
		// DataComponentMatcher: exact list + partial predicate map，均以
		// VarInt 数量开头；非空时拒绝（不支持的负载保守不放行）。
		exactCount, next, err := readVarInt(payload, off)
		if err != nil || exactCount != 0 {
			return nil, false
		}
		off = next
		partialCount, next, err := readVarInt(payload, off)
		if err != nil || partialCount != 0 {
			return nil, false
		}
		off = next
		preds = append(preds, pred)
	}
	if off != len(payload) {
		return nil, false
	}
	return preds, true
}

func (p adventurePredicate) matches(state uint16) bool {
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return false
	}
	if len(p.blocks) > 0 || len(p.blockTags) > 0 {
		match := p.blocks[name]
		if !match {
			for tag := range p.blockTags {
				if registry.BlockNameInTag(tag, name) {
					match = true
					break
				}
			}
		}
		if !match {
			return false
		}
	}
	if len(p.props) == 0 {
		return true
	}
	_, props, ok := registry.StateProps(state)
	if !ok {
		return false
	}
	for key, matcher := range p.props {
		value, exists := props[key]
		if !exists {
			return false
		}
		if matcher.hasRange {
			if matcher.min != "" && comparePropertyValue(value, matcher.min) < 0 {
				return false
			}
			if matcher.max != "" && comparePropertyValue(value, matcher.max) > 0 {
				return false
			}
		} else if value != matcher.exact {
			return false
		}
	}
	return true
}

// AdventureCanPlaceOn 报告冒险模式下手持物品能否放置在点击方块 state 上。
// 原版语义：没有 can_place_on 组件时冒险模式不能放置方块。
func (s Stack) AdventureCanPlaceOn(state uint16) bool {
	payload, present := s.Component(ComponentCanPlaceOn)
	if !present {
		return false
	}
	preds, ok := parseAdventurePredicates(payload)
	if !ok {
		return false
	}
	for _, p := range preds {
		if p.matches(state) {
			return true
		}
	}
	return false
}

// AdventureCanBreak 报告冒险模式下手持物品能否破坏方块 state。
// 原版语义：没有 can_break 组件时冒险模式不能破坏方块。
func (s Stack) AdventureCanBreak(state uint16) bool {
	payload, present := s.Component(ComponentCanBreak)
	if !present {
		return false
	}
	preds, ok := parseAdventurePredicates(payload)
	if !ok {
		return false
	}
	for _, p := range preds {
		if p.matches(state) {
			return true
		}
	}
	return false
}

func comparePropertyValue(a, b string) int {
	ai, aerr := strconv.Atoi(a)
	bi, berr := strconv.Atoi(b)
	if aerr == nil && berr == nil {
		switch {
		case ai < bi:
			return -1
		case ai > bi:
			return 1
		default:
			return 0
		}
	}
	return strings.Compare(a, b)
}

// BlockEntityData 返回 minecraft:block_entity_data 组件的方块实体类型 ID
// 与网络 NBT 负载（以匿名根 TAG_Compound 的 0x0A 开头）。组件缺失时
// present=false；负载损坏时 ok=false。
func (s Stack) BlockEntityData() (typeID int32, nbtPayload []byte, present, ok bool) {
	payload, present := s.Component(ComponentBlockEntityData)
	if !present {
		return 0, nil, false, true
	}
	value, offset, err := readVarInt(payload, 0)
	if err != nil || value < 0 || offset >= len(payload) {
		return 0, nil, true, false
	}
	end, err := protocol.SkipNBT(payload, offset)
	if err != nil || end != len(payload) {
		return 0, nil, true, false
	}
	return value, payload[offset:], true, true
}

// BlockStateProperties 解析 minecraft:block_state 组件（属性名→字符串值）；
// 组件缺失时返回空 map 与 ok=true，损坏时 ok=false。
func (s Stack) BlockStateProperties() (map[string]string, bool) {
	payload, present := s.Component(ComponentBlockState)
	if !present {
		return nil, true
	}
	return parseBlockStatePropertiesPayload(payload)
}

func parseBlockStatePropertiesPayload(payload []byte) (map[string]string, bool) {
	count, off, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > 128 {
		return nil, false
	}
	props := make(map[string]string, count)
	for i := int32(0); i < count; i++ {
		key, next, err := readString(payload, off)
		if err != nil || key == "" {
			return nil, false
		}
		value, next2, err := readString(payload, next)
		if err != nil {
			return nil, false
		}
		props[key] = value
		off = next2
	}
	if off != len(payload) {
		return nil, false
	}
	return props, true
}

// ApplyBlockStateProperties 把 block_state 组件合并进已计算好朝向的方块状态。
// 与 BlockItemStateProperties.apply 一致：只应用该方块已存在的属性；未知
// 属性/不可解析值忽略，最终属性全部非法时保持原状态。
func ApplyBlockStateProperties(state uint16, props map[string]string) (uint16, bool) {
	if len(props) == 0 {
		return state, true
	}
	name, okName := registry.BlockNameByState(state)
	if !okName {
		return state, true
	}
	_, existing, ok := registry.StateProps(state)
	if !ok {
		// 楼梯/门等专用放置表不在 BlockPropertyStates 反查索引中：交给
		// StateWithProps 按部分属性 + 默认值计算目标状态。
		next, applied := registry.StateWithProps(name, props)
		if !applied {
			return state, true
		}
		return next, true
	}
	changed := false
	for k, v := range props {
		if _, exists := existing[k]; !exists {
			continue
		}
		if existing[k] == v {
			continue
		}
		changed = true
	}
	if !changed {
		return state, true
	}
	merged := make(map[string]string, len(existing))
	for k, v := range existing {
		merged[k] = v
	}
	for k, v := range props {
		if _, exists := merged[k]; exists {
			merged[k] = v
		}
	}
	next, ok := registry.BlockStateWithProps(name, merged)
	if !ok {
		return state, true
	}
	return next, true
}
