//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package vanilla

import (
	"fmt"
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
	keys := make([]string, 0, len(raw))
	for key := range raw {
		if key == "id" || key == "pos" {
			continue
		}
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	remaining := maxSNBTOutputBytes
	wrote := false
	for _, key := range keys {
		var entry strings.Builder
		prefix := formatSNBTKey(key) + ":"
		entryBudget := remaining - 2 - len(prefix) // reserve outer '{' and '}'
		if wrote {
			entryBudget-- // reserve ','
		}
		if entryBudget <= 0 {
			break
		}
		if !writeSNBTValue(&entry, raw[key], 1, &entryBudget) {
			break
		}
		if !wrote {
			b.WriteByte('{')
			remaining--
			wrote = true
		} else {
			b.WriteByte(',')
			remaining--
		}
		b.WriteString(prefix)
		remaining -= len(prefix)
		s := entry.String()
		b.WriteString(s)
		remaining -= len(s)
	}
	if !wrote {
		return ""
	}
	b.WriteByte('}')
	return b.String()
}

const (
	maxSNBTDepth       = 32
	maxSNBTOutputBytes = 1 << 20
)

func formatSNBTKey(key string) string {
	if key == "" {
		return strconv.Quote(key)
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		isWord := (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') ||
			c == '.' || c == '_' || c == '+' || c == '-'
		if !isWord {
			return strconv.Quote(key)
		}
	}
	return key
}

func nbtValueToSNBT(value any) (string, bool) {
	return nbtValueToSNBTDepth(value, 0)
}

func nbtValueToSNBTDepth(value any, depth int) (string, bool) {
	var b strings.Builder
	budget := maxSNBTOutputBytes
	if !writeSNBTValue(&b, value, depth, &budget) {
		return "", false
	}
	return b.String(), true
}

func writeSNBTStr(b *strings.Builder, s string, budget *int) bool {
	if len(s) > *budget {
		return false
	}
	b.WriteString(s)
	*budget -= len(s)
	return true
}

func writeSNBTValue(b *strings.Builder, value any, depth int, budget *int) bool {
	if depth > maxSNBTDepth || *budget <= 0 {
		return false
	}
	switch typed := value.(type) {
	case string:
		return writeSNBTStr(b, strconv.Quote(typed), budget)
	case int8:
		return writeSNBTStr(b, fmt.Sprintf("%db", typed), budget)
	case int16:
		return writeSNBTStr(b, fmt.Sprintf("%ds", typed), budget)
	case int32:
		return writeSNBTStr(b, strconv.FormatInt(int64(typed), 10), budget)
	case int64:
		return writeSNBTStr(b, strconv.FormatInt(typed, 10)+"L", budget)
	case float32:
		return writeSNBTStr(b, strconv.FormatFloat(float64(typed), 'g', -1, 32)+"f", budget)
	case float64:
		return writeSNBTStr(b, strconv.FormatFloat(typed, 'g', -1, 64)+"d", budget)
	case bool:
		if typed {
			return writeSNBTStr(b, "1b", budget)
		}
		return writeSNBTStr(b, "0b", budget)
	case []byte:
		if !writeSNBTStr(b, "[B;", budget) {
			return false
		}
		for i, item := range typed {
			if i > 0 && !writeSNBTStr(b, ",", budget) {
				return false
			}
			if !writeSNBTStr(b, fmt.Sprintf("%db", int8(item)), budget) {
				return false
			}
		}
		return writeSNBTStr(b, "]", budget)
	case []int32:
		if !writeSNBTStr(b, "[I;", budget) {
			return false
		}
		for i, item := range typed {
			if i > 0 && !writeSNBTStr(b, ",", budget) {
				return false
			}
			if !writeSNBTStr(b, strconv.FormatInt(int64(item), 10), budget) {
				return false
			}
		}
		return writeSNBTStr(b, "]", budget)
	case []int64:
		if !writeSNBTStr(b, "[L;", budget) {
			return false
		}
		for i, item := range typed {
			if i > 0 && !writeSNBTStr(b, ",", budget) {
				return false
			}
			if !writeSNBTStr(b, strconv.FormatInt(item, 10)+"L", budget) {
				return false
			}
		}
		return writeSNBTStr(b, "]", budget)
	case []any:
		if !writeSNBTStr(b, "[", budget) {
			return false
		}
		wrote := false
		for _, item := range typed {
			var elem strings.Builder
			elemBudget := *budget - 1 // reserve closing ']'
			if wrote {
				elemBudget-- // reserve ','
			}
			if elemBudget <= 0 || !writeSNBTValue(&elem, item, depth+1, &elemBudget) {
				if *budget > 0 && elemBudget <= 0 {
					break
				}
				continue
			}
			if wrote {
				if !writeSNBTStr(b, ",", budget) {
					break
				}
			}
			if !writeSNBTStr(b, elem.String(), budget) {
				break
			}
			wrote = true
		}
		return writeSNBTStr(b, "]", budget)
	case nbtCompound:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		if !writeSNBTStr(b, "{", budget) {
			return false
		}
		wrote := false
		for _, key := range keys {
			prefix := formatSNBTKey(key) + ":"
			var elem strings.Builder
			elemBudget := *budget - 1 - len(prefix) // reserve closing '}'
			if wrote {
				elemBudget-- // reserve ','
			}
			if elemBudget <= 0 || !writeSNBTValue(&elem, typed[key], depth+1, &elemBudget) {
				if *budget > 0 && elemBudget <= 0 {
					break
				}
				continue
			}
			if wrote {
				if !writeSNBTStr(b, ",", budget) {
					break
				}
			}
			if !writeSNBTStr(b, prefix, budget) || !writeSNBTStr(b, elem.String(), budget) {
				break
			}
			wrote = true
		}
		return writeSNBTStr(b, "}", budget)
	case map[string]any:
		return writeSNBTValue(b, nbtCompound(typed), depth, budget)
	}
	return false
}
