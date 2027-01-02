//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package item

import "gmcs/internal/protocol"

// potDecorationsComponentID 是 1.21.11 data_component_type 中
// minecraft:pot_decorations 的协议 ID。
const potDecorationsComponentID = 72

// potDecorationsLimit 是装饰罐四个面的图案数量。
const potDecorationsLimit = 4

// PotDecorations 返回装饰罐物品的四个图案物品 ID，顺序为
// back、left、right、front。缺失或空槽返回 0。
func (s Stack) PotDecorations() [4]int32 {
	var result [4]int32
	for _, component := range s.Components {
		if component.ID != potDecorationsComponentID {
			continue
		}
		parsed, ok := parsePotDecorationsPayload(component.Data)
		if !ok {
			return result
		}
		return parsed
	}
	return result
}

// SetPotDecorations 设置装饰罐四个面的图案物品 ID；全为 0 时移除组件。
// 传入切片按 back、left、right、front 排列，最多读取四个值。
func (s *Stack) SetPotDecorations(decorations []int32) {
	if s == nil {
		return
	}
	var values [4]int32
	for i := 0; i < len(decorations) && i < len(values); i++ {
		if decorations[i] > 0 {
			values[i] = decorations[i]
		}
	}
	allEmpty := true
	for _, value := range values {
		if value != 0 {
			allEmpty = false
			break
		}
	}
	if !allEmpty {
		var buf [potDecorationsLimit*5 + 1]byte
		payload := protocol.AppendVarInt(buf[:0], potDecorationsLimit)
		for _, value := range values {
			payload = protocol.AppendVarInt(payload, value)
		}
		*s = s.WithComponent(potDecorationsComponentID, payload)
		return
	}
	if componentsNormalized(s.Components) {
		idx := -1
		for i, component := range s.Components {
			if component.ID == potDecorationsComponentID {
				idx = i
				break
			}
			if component.ID > potDecorationsComponentID {
				break
			}
		}
		if idx < 0 {
			return
		}
		if len(s.Components) == 1 {
			s.Components = nil
			return
		}
		out := make([]RawComponent, len(s.Components)-1)
		copy(out, s.Components[:idx])
		copy(out[idx:], s.Components[idx+1:])
		s.Components = out
		return
	}
	components := make([]RawComponent, 0, len(s.Components))
	for _, component := range s.Components {
		if component.ID != potDecorationsComponentID {
			components = append(components, component)
		}
	}
	s.Components = normalizeComponents(components)
}
