//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import (
	"bytes"
	"encoding/binary"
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

	maxAdventureStringLen  = 256
	maxAdventureNBTDepth   = 32
	maxAdventureNBTEntries = 256
)

// AdventureBlockContext 提供冒险模式谓词校验所需的目标方块实体 NBT 与数据组件快照。
type AdventureBlockContext struct {
	NBT        map[string]string
	Components map[int32][]byte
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
		if err != nil || len(tag) > maxAdventureStringLen {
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

func readStringSpan(data []byte, offset int) ([]byte, int, error) {
	length, next, err := readVarInt(data, offset)
	if err != nil || length < 0 || int(length) > len(data)-next {
		return nil, 0, errStringTruncated
	}
	end := next + int(length)
	return data[next:end], end, nil
}

var errStringTruncated = errAdventureInvalid{}

type errAdventureInvalid struct{}

func (errAdventureInvalid) Error() string { return "invalid adventure string" }

// matchAdventurePredicates 流式校验并匹配 AdventureModePredicate 负载。
// 无论是否已命中，都会完整校验剩余谓词与尾部字节，保证与原版一致的畸形包拒绝语义；
// 常用路径（方块列表、标签、属性匹配）零堆分配。
func matchAdventurePredicates(payload []byte, state uint16, ctx *AdventureBlockContext) bool {
	count, off, err := readVarInt(payload, 0)
	if err != nil || count < 0 || count > 1024 {
		return false
	}
	blockName, okName := registry.BlockNameByState(state)
	var stateProps map[string]string
	statePropsLoaded := false
	matched := false

	for i := int32(0); i < count; i++ {
		if off >= len(payload) {
			return false
		}
		predMatch := okName && !matched

		// 1. Optional HolderSet<Block>
		if payload[off] != 0 {
			off++
			countPlus, next, err := readVarInt(payload, off)
			if err != nil || countPlus < 0 {
				return false
			}
			off = next
			if countPlus == 0 {
				tagBytes, next2, err := readStringSpan(payload, off)
				if err != nil || len(tagBytes) > maxAdventureStringLen {
					return false
				}
				off = next2
				if predMatch && !registry.BlockNameInTag(string(tagBytes), blockName) {
					predMatch = false
				}
			} else {
				holderCount := int(countPlus - 1)
				if holderCount <= 0 || holderCount > 1024 {
					return false
				}
				blockMatched := false
				for j := 0; j < holderCount; j++ {
					id, next2, err := readVarInt(payload, off)
					if err != nil || id < 0 {
						return false
					}
					off = next2
					rawID := id
					if id == 0 {
						rawID, off, err = readVarInt(payload, off)
						if err != nil || rawID < 0 {
							return false
						}
					} else {
						rawID = id - 1
					}
					name, exists := registry.StaticEntryName("minecraft:block", rawID)
					if !exists {
						return false
					}
					if predMatch && !blockMatched && name == blockName {
						blockMatched = true
					}
				}
				if predMatch && !blockMatched {
					predMatch = false
				}
			}
		} else {
			off++
		}

		// 2. Optional StatePropertiesPredicate
		if off >= len(payload) {
			return false
		}
		hasState := payload[off] != 0
		off++
		if hasState {
			propCount, next, err := readVarInt(payload, off)
			if err != nil || propCount < 0 || propCount > 64 {
				return false
			}
			off = next
			if propCount > 0 && predMatch && !statePropsLoaded {
				_, stateProps, statePropsLoaded = registry.StateProps(state)
				if !statePropsLoaded {
					statePropsLoaded = true
					predMatch = false
				}
			}
			for j := int32(0); j < propCount; j++ {
				nameBytes, next2, err := readStringSpan(payload, off)
				if err != nil || len(nameBytes) > maxAdventureStringLen {
					return false
				}
				if next2 >= len(payload) {
					return false
				}
				mode := payload[next2]
				off = next2 + 1
				var actual string
				var exists bool
				if predMatch && stateProps != nil {
					actual, exists = stateProps[string(nameBytes)]
					if !exists {
						predMatch = false
					}
				}
				switch mode {
				case 1: // Either.left: exact string
					valBytes, next3, err := readStringSpan(payload, off)
					if err != nil || len(valBytes) > maxAdventureStringLen {
						return false
					}
					off = next3
					if predMatch && !bytesEqualString(valBytes, actual) {
						predMatch = false
					}
				case 0: // Either.right: Optional<String> min + Optional<String> max
					if off >= len(payload) {
						return false
					}
					if payload[off] != 0 {
						off++
						minBytes, next3, err := readStringSpan(payload, off)
						if err != nil || len(minBytes) > maxAdventureStringLen {
							return false
						}
						off = next3
						if predMatch && len(minBytes) > 0 && comparePropertyValue(actual, string(minBytes)) < 0 {
							predMatch = false
						}
					} else {
						off++
					}
					if off >= len(payload) {
						return false
					}
					if payload[off] != 0 {
						off++
						maxBytes, next3, err := readStringSpan(payload, off)
						if err != nil || len(maxBytes) > maxAdventureStringLen {
							return false
						}
						off = next3
						if predMatch && len(maxBytes) > 0 && comparePropertyValue(actual, string(maxBytes)) > 0 {
							predMatch = false
						}
					} else {
						off++
					}
				default:
					return false
				}
			}
		}

		// 3. Optional NBT predicate
		if off >= len(payload) {
			return false
		}
		hasNBT := payload[off] != 0
		off++
		if hasNBT {
			end, err := protocol.SkipNBT(payload, off)
			if err != nil {
				return false
			}
			if predMatch {
				if ctx == nil || !matchFlatNBTSubset(parseNetworkNBTFlat(payload[off:end]), ctx.NBT) {
					predMatch = false
				}
			}
			off = end
		}

		// 4. DataComponentMatcher: exact list
		exactCount, next, err := readVarInt(payload, off)
		if err != nil || exactCount < 0 || exactCount > 64 {
			return false
		}
		off = next
		for j := int32(0); j < exactCount; j++ {
			compID, nextOff, err := readVarInt(payload, off)
			if err != nil || compID < 0 {
				return false
			}
			off = nextOff
			compEnd, err := protocol.SkipNBT(payload, off)
			if err != nil {
				byteLen, lenOff, lenErr := readVarInt(payload, off)
				if lenErr != nil || byteLen < 0 || int(byteLen) > len(payload)-lenOff {
					return false
				}
				if predMatch {
					if ctx == nil {
						predMatch = false
					} else if got, ok := ctx.Components[compID]; !ok || !bytes.Equal(got, payload[lenOff:lenOff+int(byteLen)]) {
						predMatch = false
					}
				}
				off = lenOff + int(byteLen)
				continue
			}
			if predMatch {
				if ctx == nil {
					predMatch = false
				} else if got, ok := ctx.Components[compID]; !ok || !bytes.Equal(got, payload[off:compEnd]) {
					predMatch = false
				}
			}
			off = compEnd
		}

		// 5. DataComponentMatcher: partial predicate map
		partialCount, next, err := readVarInt(payload, off)
		if err != nil || partialCount < 0 || partialCount > 64 {
			return false
		}
		off = next
		for j := int32(0); j < partialCount; j++ {
			predTypeID, nextOff, err := readVarInt(payload, off)
			if err != nil || predTypeID < 0 {
				return false
			}
			off = nextOff
			nbtEnd, err := protocol.SkipNBT(payload, off)
			if err != nil {
				return false
			}
			if predMatch {
				if ctx == nil || !matchFlatNBTSubset(parseNetworkNBTFlat(payload[off:nbtEnd]), ctx.NBT) {
					predMatch = false
				}
			}
			off = nbtEnd
		}

		if predMatch {
			matched = true
		}
	}
	return off == len(payload) && matched
}

func bytesEqualString(b []byte, s string) bool {
	if len(b) != len(s) {
		return false
	}
	for i := 0; i < len(b); i++ {
		if b[i] != s[i] {
			return false
		}
	}
	return true
}

// AdventureCanPlaceOn 报告冒险模式下手持物品能否放置在点击方块 state 上。
// 原版语义：没有 can_place_on 组件时冒险模式不能放置方块。
func (s Stack) AdventureCanPlaceOn(state uint16) bool {
	return s.AdventureCanPlaceOnWithContext(state, nil)
}

// AdventureCanPlaceOnWithContext 支持校验目标方块实体 NBT 与嵌套组件谓词的 can_place_on。
func (s Stack) AdventureCanPlaceOnWithContext(state uint16, ctx *AdventureBlockContext) bool {
	payload, present := s.Component(ComponentCanPlaceOn)
	if !present {
		return false
	}
	return matchAdventurePredicates(payload, state, ctx)
}

// AdventureCanBreak 报告冒险模式下手持物品能否破坏方块 state。
// 原版语义：没有 can_break 组件时冒险模式不能破坏方块。
func (s Stack) AdventureCanBreak(state uint16) bool {
	return s.AdventureCanBreakWithContext(state, nil)
}

// AdventureCanBreakWithContext 支持校验目标方块实体 NBT 与嵌套组件谓词的 can_break。
func (s Stack) AdventureCanBreakWithContext(state uint16, ctx *AdventureBlockContext) bool {
	payload, present := s.Component(ComponentCanBreak)
	if !present {
		return false
	}
	return matchAdventurePredicates(payload, state, ctx)
}

// matchFlatNBTSubset 按原版 NbtUtils.compareNbt 子集语义比较扁平化 NBT 键值。
func matchFlatNBTSubset(want, actual map[string]string) bool {
	for k, v := range want {
		got, ok := actual[k]
		if !ok || got != v {
			return false
		}
	}
	return true
}

// parseNetworkNBTFlat 解析网络 NBT 复合体（以 0x0A 开头）的顶层及嵌套标量键值为点分隔映射。
func parseNetworkNBTFlat(raw []byte) map[string]string {
	if len(raw) < 2 || raw[0] != 0x0A {
		return nil
	}
	out := make(map[string]string)
	parseNBTCompoundBody(raw, 1, "", out, 0)
	return out
}

func parseNBTCompoundBody(raw []byte, off int, prefix string, out map[string]string, depth int) int {
	if depth > maxAdventureNBTDepth {
		return len(raw)
	}
	for off < len(raw) {
		if len(out) >= maxAdventureNBTEntries {
			return len(raw)
		}
		tag := raw[off]
		off++
		if tag == 0x00 {
			return off
		}
		if off+2 > len(raw) {
			return len(raw)
		}
		nameLen := int(binary.BigEndian.Uint16(raw[off : off+2]))
		off += 2
		if nameLen > maxAdventureStringLen || off+nameLen > len(raw) {
			return len(raw)
		}
		name := string(raw[off : off+nameLen])
		off += nameLen
		fullKey := name
		if prefix != "" {
			fullKey = prefix + "." + name
		}
		switch tag {
		case 1: // Byte
			if off+1 > len(raw) {
				return len(raw)
			}
			out[fullKey] = strconv.Itoa(int(int8(raw[off])))
			off++
		case 2: // Short
			if off+2 > len(raw) {
				return len(raw)
			}
			out[fullKey] = strconv.Itoa(int(int16(binary.BigEndian.Uint16(raw[off : off+2]))))
			off += 2
		case 3: // Int
			if off+4 > len(raw) {
				return len(raw)
			}
			out[fullKey] = strconv.Itoa(int(int32(binary.BigEndian.Uint32(raw[off : off+4]))))
			off += 4
		case 4: // Long
			if off+8 > len(raw) {
				return len(raw)
			}
			out[fullKey] = strconv.FormatInt(int64(binary.BigEndian.Uint64(raw[off:off+8])), 10)
			off += 8
		case 8: // String
			if off+2 > len(raw) {
				return len(raw)
			}
			sLen := int(binary.BigEndian.Uint16(raw[off : off+2]))
			off += 2
			if sLen > maxAdventureStringLen || off+sLen > len(raw) {
				return len(raw)
			}
			out[fullKey] = string(raw[off : off+sLen])
			off += sLen
		case 10: // Nested Compound
			off = parseNBTCompoundBody(raw, off, fullKey, out, depth+1)
		default:
			// 其他标签安全跳过
			return len(raw)
		}
	}
	return off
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
		if err != nil || key == "" || len(key) > maxAdventureStringLen {
			return nil, false
		}
		value, next2, err := readString(payload, next)
		if err != nil || len(value) > maxAdventureStringLen {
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
		cur, exists := existing[k]
		if !exists || cur == v {
			continue
		}
		changed = true
		break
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
