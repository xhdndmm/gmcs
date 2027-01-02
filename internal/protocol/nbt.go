//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"fmt"
	"slices"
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
	n := len(value)
	need := 3 + n
	if cap(dst)-len(dst) < need {
		dst = slices.Grow(dst, need)
	}
	dst = append(dst, nbtTagString, byte(n>>8), byte(n))
	return append(dst, value...)
}

// AppendNBTTranslatable 追加一个可翻译文本组件（Compound{"translate": key}）。
// 原版踢出消息（如 chat.disabled.chain_broken）即使用该形式。
func AppendNBTTranslatable(dst []byte, key string) []byte {
	if len(key) > 0xFFFF {
		key = truncateUTF8(key, 0xFFFF)
	}
	n := len(key)
	need := 16 + n
	if cap(dst)-len(dst) < need {
		dst = slices.Grow(dst, need)
	}
	dst = append(dst,
		nbtTagCompound, nbtTagString, 0, 9,
		't', 'r', 'a', 'n', 's', 'l', 'a', 't', 'e',
		byte(n>>8), byte(n),
	)
	dst = append(dst, key...)
	return append(dst, nbtTagEnd)
}

func growBytes(dst []byte, need int) []byte {
	if need <= 0 {
		return dst
	}
	return slices.Grow(dst, need)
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

type r1601NBTFrame struct {
	remaining  int32
	depth      uint16
	tag        byte
	isCompound bool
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
	return r1601SkipNBTLoop(data, offset+1, depth, tag, budget)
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
	return r1601SkipNBTLoop(data, offset, depth, tag, budget)
}

func r1601SkipNBTLoop(data []byte, offset, depth int, tag byte, budgetPtr *int) (int, error) {
	budget := *budgetPtr
	var stackBuf [16]r1601NBTFrame
	stack := stackBuf[:0]

	for {
		switch tag {
		case nbtTagEnd:
			// Root TagEnd or empty compound end handled at frame pop.
		case 1, 2, 3, 4, 5, 6: // byte/short/int/long/float/double
			size := nbtPrimitiveSize[tag]
			if len(data)-offset < size {
				return offset, errNBTTruncated
			}
			offset += size
		case 7: // byte array
			if len(data)-offset < 4 {
				return offset, errNBTTruncated
			}
			length := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
			offset += 4
			if length < 0 || int64(length) > int64(len(data)-offset) {
				return offset, errNBTTruncated
			}
			offset += length
		case nbtTagString:
			if len(data)-offset < 2 {
				return offset, errNBTTruncated
			}
			length := int(binary.BigEndian.Uint16(data[offset : offset+2]))
			offset += 2
			if length > len(data)-offset {
				return offset, errNBTTruncated
			}
			offset += length
		case 9: // list
			if len(data)-offset < 5 {
				return offset, errNBTTruncated
			}
			element := data[offset]
			length := int(int32(binary.BigEndian.Uint32(data[offset+1 : offset+5])))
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
			if length > budget {
				return offset, errNBTTooManyNodes
			}
			if length > 0 {
				childDepth := depth + 1
				if childDepth > maxNBTDepth {
					return offset, errNBTTooDeep
				}
				if element >= 1 && element <= 6 {
					total := int64(length) * int64(nbtPrimitiveSize[element])
					if total > int64(len(data)-offset) {
						return offset, errNBTTruncated
					}
					offset += int(total)
					budget -= length
				} else {
					stack = append(stack, r1601NBTFrame{
						remaining: int32(length),
						depth:     uint16(childDepth),
						tag:       element,
					})
				}
			}
		case 10: // compound
			stack = append(stack, r1601NBTFrame{
				depth:      uint16(depth + 1),
				isCompound: true,
			})
		case 11: // int array
			if len(data)-offset < 4 {
				return offset, errNBTTruncated
			}
			length := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
			offset += 4
			if length < 0 || int64(length)*4 > int64(len(data)-offset) {
				return offset, errNBTTruncated
			}
			offset += length * 4
		case 12: // long array
			if len(data)-offset < 4 {
				return offset, errNBTTruncated
			}
			length := int(int32(binary.BigEndian.Uint32(data[offset : offset+4])))
			offset += 4
			if length < 0 || int64(length)*8 > int64(len(data)-offset) {
				return offset, errNBTTruncated
			}
			offset += length * 8
		default:
			return offset, fmt.Errorf("unknown NBT tag type %d", tag)
		}

		// Advance to the next element in the innermost active container.
		for {
			if len(stack) == 0 {
				*budgetPtr = budget
				return offset, nil
			}
			top := &stack[len(stack)-1]
			if top.isCompound {
				if offset >= len(data) {
					return offset, errNBTTruncated
				}
				child := data[offset]
				if child == nbtTagEnd {
					offset++
					stack = stack[:len(stack)-1]
					continue
				}
				if len(data)-offset < 3 {
					return offset, errNBTTruncated
				}
				nameLength := int(binary.BigEndian.Uint16(data[offset+1 : offset+3]))
				offset += 3
				if nameLength > len(data)-offset {
					return offset, errNBTTruncated
				}
				offset += nameLength
				if budget <= 0 {
					return offset, errNBTTooManyNodes
				}
				budget--
				depth = int(top.depth)
				if depth > maxNBTDepth {
					return offset, errNBTTooDeep
				}
				tag = child
				break
			}
			// List frame.
			if top.remaining == 0 {
				stack = stack[:len(stack)-1]
				continue
			}
			top.remaining--
			if budget <= 0 {
				return offset, errNBTTooManyNodes
			}
			budget--
			depth = int(top.depth)
			if depth > maxNBTDepth {
				return offset, errNBTTooDeep
			}
			tag = top.tag
			break
		}
	}
}
