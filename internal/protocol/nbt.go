//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"fmt"
	"unicode/utf8"
)

// 网络 NBT 编码所需的最小支持。1.20.2 起网络 NBT 的字符串使用标准 UTF-8
// 与 u16 长度前缀（而非 Java 修改版 UTF-8）。
// 当前实现文本组件的 String Tag 与只含 translate 的 Compound（可翻译组件）。

const (
	nbtTagCompound = 0x0A
	nbtTagString   = 0x08
	nbtTagEnd      = 0x00
)

var nbtPrimitiveSize = [7]int{0, 1, 2, 4, 8, 4, 8}

var (
	errNBTTruncated = fmt.Errorf("truncated NBT payload")
	// errNBTTooDeep 表示嵌套层数超过原版 NbtAccounter 的默认上限。
	// 客户端可以在单个数据包里塞入极深的 Compound/List 嵌套；没有上限时
	// 递归跳过会耗尽 goroutine 栈并触发不可恢复的运行时崩溃（DoS）。
	errNBTTooDeep      = fmt.Errorf("NBT nesting exceeds %d levels", maxNBTDepth)
	errNBTInvalidList  = fmt.Errorf("NBT list has TagEnd element with positive length")
	errNBTTooManyNodes = fmt.Errorf("NBT node skip budget exceeds %d", maxNBTSkipNodes)
)

const maxNBTSkipNodes = 1 << 16

// maxNBTDepth 与原版 NbtAccounter.create 的默认深度上限一致（512）。
const maxNBTDepth = 512

// AppendNBTString 追加一个只含文本的 NBT String Tag（可用作 Text Component）。
func AppendNBTString(dst []byte, value string) []byte {
	if len(value) > 0xFFFF {
		value = truncateUTF8(value, 0xFFFF)
	}
	dst = growBytes(dst, 3+len(value))
	dst = append(dst, nbtTagString, byte(len(value)>>8), byte(len(value)))
	return append(dst, value...)
}

// AppendNBTTranslatable 追加一个可翻译文本组件（Compound{"translate": key}）。
// 原版踢出消息（如 chat.disabled.chain_broken）即使用该形式。
func AppendNBTTranslatable(dst []byte, key string) []byte {
	if len(key) > 0xFFFF {
		key = truncateUTF8(key, 0xFFFF)
	}
	const translateKey = "translate"
	dst = growBytes(dst, 1+1+2+len(translateKey)+2+len(key)+1)
	dst = append(dst, nbtTagCompound, nbtTagString, 0, byte(len(translateKey)))
	dst = append(dst, translateKey...)
	dst = append(dst, byte(len(key)>>8), byte(len(key)))
	dst = append(dst, key...)
	return append(dst, nbtTagEnd)
}

func growBytes(dst []byte, need int) []byte {
	if cap(dst)-len(dst) >= need {
		return dst
	}
	if len(dst) == 0 {
		return make([]byte, 0, need)
	}
	grown := make([]byte, len(dst), len(dst)+need)
	copy(grown, dst)
	return grown
}

func appendNBTStringPayload(dst []byte, value string) []byte {
	if len(value) > 0xFFFF {
		value = truncateUTF8(value, 0xFFFF)
	}
	dst = growBytes(dst, 2+len(value))
	dst = append(dst, byte(len(value)>>8), byte(len(value)))
	return append(dst, value...)
}

// truncateUTF8 将字符串截断到最多 limit 字节，且不切断 UTF-8 编码序列。
func truncateUTF8(value string, limit int) string {
	if len(value) <= limit {
		return value
	}
	end := limit
	for end > 0 && !utf8.RuneStart(value[end]) {
		end--
	}
	return value[:end]
}

// SkipNBT 跳过一个网络 NBT 标签，返回新的偏移。
// 只做结构解析（不构造对象），用于安全跳过客户端发来的文本组件等负载。
// 未知标签类型或长度越界返回错误，绝不静默按 0 长度推进。
func SkipNBT(data []byte, offset int) (int, error) {
	budget := maxNBTSkipNodes
	return skipNBT(data, offset, 0, &budget)
}

// skipNBT 是 SkipNBT 的带深度版本；depth 表示当前已进入的嵌套层数。
func skipNBT(data []byte, offset, depth int, budget *int) (int, error) {
	if *budget <= 0 {
		return offset, errNBTTooManyNodes
	}
	*budget--
	if depth > maxNBTDepth {
		return offset, errNBTTooDeep
	}
	if offset < 0 || offset >= len(data) {
		return offset, errNBTTruncated
	}
	tag := data[offset]
	offset++
	switch tag {
	case nbtTagEnd:
		return offset, nil
	case 1, 2, 3, 4, 5, 6: // byte/short/int/long/float/double
		size := nbtPrimitiveSize[tag]
		if len(data)-offset < size {
			return offset, errNBTTruncated
		}
		return offset + size, nil
	case 7: // byte array
		if len(data)-offset < 4 {
			return offset, errNBTTruncated
		}
		length := int(int32(uint32(data[offset])<<24 | uint32(data[offset+1])<<16 | uint32(data[offset+2])<<8 | uint32(data[offset+3])))
		offset += 4
		if length < 0 || int64(length) > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length, nil
	case nbtTagString:
		if len(data)-offset < 2 {
			return offset, errNBTTruncated
		}
		length := int(data[offset])<<8 | int(data[offset+1])
		offset += 2
		if int64(length) > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length, nil
	case 9: // list
		if len(data)-offset < 5 {
			return offset, errNBTTruncated
		}
		element := data[offset]
		length := int(int32(uint32(data[offset+1])<<24 | uint32(data[offset+2])<<16 | uint32(data[offset+3])<<8 | uint32(data[offset+4])))
		offset += 5
		if element > 12 {
			return offset, fmt.Errorf("unknown NBT list element tag type %d", element)
		}
		if length < 0 {
			return offset, errNBTTruncated
		}
		if element == nbtTagEnd && length > 0 {
			return offset, errNBTInvalidList
		}
		if length > *budget {
			return offset, errNBTTooManyNodes
		}
		for i := 0; i < length; i++ {
			var err error
			offset, err = skipNBTValue(data, offset, element, depth+1, budget)
			if err != nil {
				return offset, err
			}
		}
		return offset, nil
	case 10: // compound
		for {
			if offset >= len(data) {
				return offset, errNBTTruncated
			}
			if data[offset] == nbtTagEnd {
				return offset + 1, nil
			}
			// 标签类型 + 名称 + 负载
			if len(data)-offset < 3 {
				return offset, errNBTTruncated
			}
			child := data[offset]
			nameLength := int(data[offset+1])<<8 | int(data[offset+2])
			offset += 3
			if int64(nameLength) > int64(len(data)-offset) {
				return offset, errNBTTruncated
			}
			offset += nameLength
			var err error
			offset, err = skipNBTValue(data, offset, child, depth+1, budget)
			if err != nil {
				return offset, err
			}
		}
	case 11: // int array
		if len(data)-offset < 4 {
			return offset, errNBTTruncated
		}
		length := int(int32(uint32(data[offset])<<24 | uint32(data[offset+1])<<16 | uint32(data[offset+2])<<8 | uint32(data[offset+3])))
		offset += 4
		if length < 0 || int64(length)*4 > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length*4, nil
	case 12: // long array
		if len(data)-offset < 4 {
			return offset, errNBTTruncated
		}
		length := int(int32(uint32(data[offset])<<24 | uint32(data[offset+1])<<16 | uint32(data[offset+2])<<8 | uint32(data[offset+3])))
		offset += 4
		if length < 0 || int64(length)*8 > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length*8, nil
	}
	return offset, fmt.Errorf("unknown NBT tag type %d", tag)
}

// skipNBTValue 跳过一个已知类型标签的负载（不含类型字节）。
func skipNBTValue(data []byte, offset int, tag byte, depth int, budget *int) (int, error) {
	if *budget <= 0 {
		return offset, errNBTTooManyNodes
	}
	*budget--
	if depth > maxNBTDepth {
		return offset, errNBTTooDeep
	}
	if offset < 0 || offset > len(data) {
		return offset, errNBTTruncated
	}
	// 复用 SkipNBT：先人工塞回类型字节不可行，这里按标签类型直接分派。
	switch tag {
	case nbtTagEnd:
		return offset, nil
	case 1, 2, 3, 4, 5, 6:
		size := nbtPrimitiveSize[tag]
		if len(data)-offset < size {
			return offset, errNBTTruncated
		}
		return offset + size, nil
	case 7:
		if len(data)-offset < 4 {
			return offset, errNBTTruncated
		}
		length := int(int32(uint32(data[offset])<<24 | uint32(data[offset+1])<<16 | uint32(data[offset+2])<<8 | uint32(data[offset+3])))
		offset += 4
		if length < 0 || int64(length) > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length, nil
	case nbtTagString:
		if len(data)-offset < 2 {
			return offset, errNBTTruncated
		}
		length := int(data[offset])<<8 | int(data[offset+1])
		offset += 2
		if int64(length) > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length, nil
	case 9:
		if len(data)-offset < 5 {
			return offset, errNBTTruncated
		}
		element := data[offset]
		length := int(int32(uint32(data[offset+1])<<24 | uint32(data[offset+2])<<16 | uint32(data[offset+3])<<8 | uint32(data[offset+4])))
		offset += 5
		if element > 12 {
			return offset, fmt.Errorf("unknown NBT list element tag type %d", element)
		}
		if length < 0 {
			return offset, errNBTTruncated
		}
		if element == nbtTagEnd && length > 0 {
			return offset, errNBTInvalidList
		}
		if length > *budget {
			return offset, errNBTTooManyNodes
		}
		for i := 0; i < length; i++ {
			var err error
			offset, err = skipNBTValue(data, offset, element, depth+1, budget)
			if err != nil {
				return offset, err
			}
		}
		return offset, nil
	case 10:
		for {
			if offset >= len(data) {
				return offset, errNBTTruncated
			}
			if data[offset] == nbtTagEnd {
				return offset + 1, nil
			}
			if len(data)-offset < 3 {
				return offset, errNBTTruncated
			}
			child := data[offset]
			nameLength := int(data[offset+1])<<8 | int(data[offset+2])
			offset += 3
			if int64(nameLength) > int64(len(data)-offset) {
				return offset, errNBTTruncated
			}
			offset += nameLength
			var err error
			offset, err = skipNBTValue(data, offset, child, depth+1, budget)
			if err != nil {
				return offset, err
			}
		}
	case 11:
		if len(data)-offset < 4 {
			return offset, errNBTTruncated
		}
		length := int(int32(uint32(data[offset])<<24 | uint32(data[offset+1])<<16 | uint32(data[offset+2])<<8 | uint32(data[offset+3])))
		offset += 4
		if length < 0 || int64(length)*4 > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length*4, nil
	case 12:
		if len(data)-offset < 4 {
			return offset, errNBTTruncated
		}
		length := int(int32(uint32(data[offset])<<24 | uint32(data[offset+1])<<16 | uint32(data[offset+2])<<8 | uint32(data[offset+3])))
		offset += 4
		if length < 0 || int64(length)*8 > int64(len(data)-offset) {
			return offset, errNBTTruncated
		}
		return offset + length*8, nil
	}
	return offset, fmt.Errorf("unknown NBT tag type %d", tag)
}
