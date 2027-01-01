//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"sort"
	"strconv"
	"strings"
)

// templateEntityNBTString 把模板实体原始 NBT 编码为 SNBT 复合值，供服务器
// /summon 路径应用完整 NBT。id 与 pos 由命令参数携带，因此从结果中剔除。
func templateEntityNBTString(raw nbtCompound) string {
	if len(raw) == 0 {
		return ""
	}
	var b strings.Builder
	if n := len(raw) * 24; n < maxSNBTOutputBytes {
		b.Grow(n)
	} else {
		b.Grow(maxSNBTOutputBytes)
	}
	budget := maxSNBTOutputBytes
	if !appendSNBTCompoundBudget(&b, raw, 1, true, &budget) {
		return ""
	}
	return b.String()
}

const (
	maxSNBTDepth       = 32
	maxSNBTOutputBytes = 1 << 20
)

func formatSNBTKey(key string) string {
	if isSNBTWordKey(key) {
		return key
	}
	return strconv.Quote(key)
}

func isSNBTWordKey(key string) bool {
	if key == "" {
		return false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		isWord := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '+' || c == '-'
		if !isWord {
			return false
		}
	}
	return true
}

func appendSNBTKey(b *strings.Builder, key string) {
	if isSNBTWordKey(key) {
		b.WriteString(key)
		return
	}
	var scratch [64]byte
	b.Write(strconv.AppendQuote(scratch[:0], key))
}

func snbtTruncate(b *strings.Builder, n int) {
	s := b.String()[:n]
	b.Reset()
	b.WriteString(s)
}

func appendSNBTCompoundBudget(b *strings.Builder, raw nbtCompound, depth int, skipEntityRootKeys bool, budget *int) bool {
	keys := make([]string, 0, len(raw))
	for key := range raw {
		if skipEntityRootKeys && (key == "id" || key == "pos") {
			continue
		}
		keys = append(keys, key)
	}
	if len(keys) == 0 {
		if skipEntityRootKeys {
			return false
		}
		if *budget < 2 {
			return false
		}
		b.WriteString("{}")
		*budget -= 2
		return true
	}
	if *budget < 2 {
		return false
	}
	sort.Strings(keys)
	start := b.Len()
	startBudget := *budget
	b.WriteByte('{')
	*budget--
	wrote := false
	for _, key := range keys {
		prevLen := b.Len()
		prevBudget := *budget
		prefix := formatSNBTKey(key)
		reserve := len(prefix) + 1 + 1 // key + ':' + closing '}'
		if wrote {
			reserve++ // ','
		}
		if *budget < reserve {
			break
		}
		if wrote {
			b.WriteByte(',')
			*budget--
		}
		b.WriteString(prefix)
		b.WriteByte(':')
		*budget -= len(prefix) + 1
		if *budget <= 1 {
			snbtTruncate(b, prevLen)
			*budget = prevBudget
			break
		}
		childBudget := *budget - 1 // reserve closing '}'
		if !appendSNBTValueBudget(b, raw[key], depth, &childBudget) {
			snbtTruncate(b, prevLen)
			*budget = prevBudget
			break
		}
		*budget = childBudget
		wrote = true
	}
	if !wrote && skipEntityRootKeys {
		snbtTruncate(b, start)
		*budget = startBudget
		return false
	}
	if *budget < 1 {
		snbtTruncate(b, start)
		*budget = startBudget
		return false
	}
	b.WriteByte('}')
	*budget--
	return true
}

func nbtValueToSNBT(value any) (string, bool) {
	return nbtValueToSNBTDepth(value, 0)
}

func nbtValueToSNBTDepth(value any, depth int) (string, bool) {
	var b strings.Builder
	budget := maxSNBTOutputBytes
	if !appendSNBTValueBudget(&b, value, depth, &budget) {
		return "", false
	}
	return b.String(), true
}

func appendSNBTIntToken(b *strings.Builder, scratch []byte, value int64, suffix byte, budget *int) bool {
	token := strconv.AppendInt(scratch[:0], value, 10)
	need := len(token)
	if suffix != 0 {
		need++
	}
	if need > *budget {
		return false
	}
	b.Write(token)
	if suffix != 0 {
		b.WriteByte(suffix)
	}
	*budget -= need
	return true
}

func appendSNBTFloatToken(b *strings.Builder, scratch []byte, value float64, bits int, suffix byte, budget *int) bool {
	token := strconv.AppendFloat(scratch[:0], value, 'g', -1, bits)
	need := len(token) + 1
	if need > *budget {
		return false
	}
	b.Write(token)
	b.WriteByte(suffix)
	*budget -= need
	return true
}

func appendSNBTValueBudget(b *strings.Builder, value any, depth int, budget *int) bool {
	if depth > maxSNBTDepth || *budget <= 0 {
		return false
	}
	var scratch [64]byte
	switch typed := value.(type) {
	case string:
		if len(typed)+2 > *budget {
			return false
		}
		quoted := strconv.AppendQuote(scratch[:0], typed)
		if len(quoted) > *budget {
			return false
		}
		b.Write(quoted)
		*budget -= len(quoted)
		return true
	case int8:
		return appendSNBTIntToken(b, scratch[:0], int64(typed), 'b', budget)
	case int16:
		return appendSNBTIntToken(b, scratch[:0], int64(typed), 's', budget)
	case int32:
		return appendSNBTIntToken(b, scratch[:0], int64(typed), 0, budget)
	case int64:
		return appendSNBTIntToken(b, scratch[:0], typed, 'L', budget)
	case float32:
		return appendSNBTFloatToken(b, scratch[:0], float64(typed), 32, 'f', budget)
	case float64:
		return appendSNBTFloatToken(b, scratch[:0], typed, 64, 'd', budget)
	case bool:
		if *budget < 2 {
			return false
		}
		if typed {
			b.WriteString("1b")
		} else {
			b.WriteString("0b")
		}
		*budget -= 2
		return true
	case []byte:
		if *budget < 4 {
			return false
		}
		b.WriteString("[B;")
		*budget -= 3
		for i, item := range typed {
			token := strconv.AppendInt(scratch[:0], int64(int8(item)), 10)
			need := len(token) + 1
			if i > 0 {
				need++
			}
			if need > *budget-1 {
				break
			}
			if i > 0 {
				b.WriteByte(',')
				*budget--
			}
			b.Write(token)
			b.WriteByte('b')
			*budget -= len(token) + 1
		}
		b.WriteByte(']')
		*budget--
		return true
	case []int32:
		if *budget < 4 {
			return false
		}
		b.WriteString("[I;")
		*budget -= 3
		for i, item := range typed {
			token := strconv.AppendInt(scratch[:0], int64(item), 10)
			need := len(token)
			if i > 0 {
				need++
			}
			if need > *budget-1 {
				break
			}
			if i > 0 {
				b.WriteByte(',')
				*budget--
			}
			b.Write(token)
			*budget -= len(token)
		}
		b.WriteByte(']')
		*budget--
		return true
	case []int64:
		if *budget < 4 {
			return false
		}
		b.WriteString("[L;")
		*budget -= 3
		for i, item := range typed {
			token := strconv.AppendInt(scratch[:0], item, 10)
			need := len(token) + 1
			if i > 0 {
				need++
			}
			if need > *budget-1 {
				break
			}
			if i > 0 {
				b.WriteByte(',')
				*budget--
			}
			b.Write(token)
			b.WriteByte('L')
			*budget -= len(token) + 1
		}
		b.WriteByte(']')
		*budget--
		return true
	case []any:
		if *budget < 2 {
			return false
		}
		b.WriteByte('[')
		*budget--
		wrote := false
		for _, item := range typed {
			prevLen := b.Len()
			prevBudget := *budget
			if wrote {
				if *budget < 2 {
					break
				}
				b.WriteByte(',')
				*budget--
			}
			if *budget <= 1 {
				snbtTruncate(b, prevLen)
				*budget = prevBudget
				break
			}
			childBudget := *budget - 1 // reserve closing ']'
			if !appendSNBTValueBudget(b, item, depth+1, &childBudget) {
				snbtTruncate(b, prevLen)
				*budget = prevBudget
				break
			}
			*budget = childBudget
			wrote = true
		}
		b.WriteByte(']')
		*budget--
		return true
	case nbtCompound:
		return appendSNBTCompoundBudget(b, typed, depth+1, false, budget)
	case map[string]any:
		return appendSNBTCompoundBudget(b, nbtCompound(typed), depth+1, false, budget)
	}
	return false
}
