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
	b.Grow(len(raw) * 24)
	if !appendSNBTCompound(&b, raw, 1, true) {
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

func appendSNBTCompound(b *strings.Builder, raw nbtCompound, depth int, skipEntityRootKeys bool) bool {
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
		b.WriteString("{}")
		return true
	}
	sort.Strings(keys)
	start := b.Len()
	b.WriteByte('{')
	wrote := false
	for _, key := range keys {
		prevLen := b.Len()
		if wrote {
			b.WriteByte(',')
		}
		appendSNBTKey(b, key)
		b.WriteByte(':')
		if !appendSNBTValue(b, raw[key], depth) {
			// Roll back separator and key if value encoding failed / exceeded max depth.
			s := b.String()[:prevLen]
			b.Reset()
			b.WriteString(s)
			continue
		}
		wrote = true
	}
	if !wrote && skipEntityRootKeys {
		s := b.String()[:start]
		b.Reset()
		b.WriteString(s)
		return false
	}
	b.WriteByte('}')
	return true
}

func nbtValueToSNBT(value any) (string, bool) {
	return nbtValueToSNBTDepth(value, 0)
}

func nbtValueToSNBTDepth(value any, depth int) (string, bool) {
	var b strings.Builder
	if !appendSNBTValue(&b, value, depth) || b.Len() > maxSNBTOutputBytes {
		return "", false
	}
	return b.String(), true
}

func appendSNBTValue(b *strings.Builder, value any, depth int) bool {
	if depth > maxSNBTDepth {
		return false
	}
	var scratch [64]byte
	switch typed := value.(type) {
	case string:
		b.Write(strconv.AppendQuote(scratch[:0], typed))
		return true
	case int8:
		b.Write(strconv.AppendInt(scratch[:0], int64(typed), 10))
		b.WriteByte('b')
		return true
	case int16:
		b.Write(strconv.AppendInt(scratch[:0], int64(typed), 10))
		b.WriteByte('s')
		return true
	case int32:
		b.Write(strconv.AppendInt(scratch[:0], int64(typed), 10))
		return true
	case int64:
		b.Write(strconv.AppendInt(scratch[:0], typed, 10))
		b.WriteByte('L')
		return true
	case float32:
		b.Write(strconv.AppendFloat(scratch[:0], float64(typed), 'g', -1, 32))
		b.WriteByte('f')
		return true
	case float64:
		b.Write(strconv.AppendFloat(scratch[:0], typed, 'g', -1, 64))
		b.WriteByte('d')
		return true
	case bool:
		if typed {
			b.WriteString("1b")
		} else {
			b.WriteString("0b")
		}
		return true
	case []byte:
		b.WriteString("[B;")
		for i, item := range typed {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(strconv.AppendInt(scratch[:0], int64(int8(item)), 10))
			b.WriteByte('b')
		}
		b.WriteByte(']')
		return true
	case []int32:
		b.WriteString("[I;")
		for i, item := range typed {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(strconv.AppendInt(scratch[:0], int64(item), 10))
		}
		b.WriteByte(']')
		return true
	case []int64:
		b.WriteString("[L;")
		for i, item := range typed {
			if i > 0 {
				b.WriteByte(',')
			}
			b.Write(strconv.AppendInt(scratch[:0], item, 10))
			b.WriteByte('L')
		}
		b.WriteByte(']')
		return true
	case []any:
		b.WriteByte('[')
		wrote := false
		for _, item := range typed {
			prevLen := b.Len()
			if wrote {
				b.WriteByte(',')
			}
			if !appendSNBTValue(b, item, depth+1) {
				s := b.String()[:prevLen]
				b.Reset()
				b.WriteString(s)
				continue
			}
			wrote = true
		}
		b.WriteByte(']')
		return true
	case nbtCompound:
		return appendSNBTCompound(b, typed, depth+1, false)
	case map[string]any:
		return appendSNBTCompound(b, nbtCompound(typed), depth+1, false)
	}
	return false
}
