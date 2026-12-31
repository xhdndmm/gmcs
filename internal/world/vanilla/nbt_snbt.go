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
	parts := make([]string, 0, len(keys))
	for _, key := range keys {
		encoded, ok := nbtValueToSNBTDepth(raw[key], 1)
		if !ok {
			continue
		}
		parts = append(parts, formatSNBTKey(key)+":"+encoded)
	}
	if len(parts) == 0 {
		return ""
	}
	return "{" + strings.Join(parts, ",") + "}"
}

const maxSNBTDepth = 32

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
	if depth > maxSNBTDepth {
		return "", false
	}
	switch typed := value.(type) {
	case string:
		return strconv.Quote(typed), true
	case int8:
		return fmt.Sprintf("%db", typed), true
	case int16:
		return fmt.Sprintf("%ds", typed), true
	case int32:
		return strconv.FormatInt(int64(typed), 10), true
	case int64:
		return strconv.FormatInt(typed, 10) + "L", true
	case float32:
		return strconv.FormatFloat(float64(typed), 'g', -1, 32) + "f", true
	case float64:
		return strconv.FormatFloat(typed, 'g', -1, 64) + "d", true
	case bool:
		if typed {
			return "1b", true
		}
		return "0b", true
	case []byte:
		parts := make([]string, len(typed))
		for i, item := range typed {
			parts[i] = fmt.Sprintf("%db", int8(item))
		}
		return "[B;" + strings.Join(parts, ",") + "]", true
	case []int32:
		parts := make([]string, len(typed))
		for i, item := range typed {
			parts[i] = strconv.FormatInt(int64(item), 10)
		}
		return "[I;" + strings.Join(parts, ",") + "]", true
	case []int64:
		parts := make([]string, len(typed))
		for i, item := range typed {
			parts[i] = strconv.FormatInt(item, 10) + "L"
		}
		return "[L;" + strings.Join(parts, ",") + "]", true
	case []any:
		parts := make([]string, 0, len(typed))
		for _, item := range typed {
			encoded, ok := nbtValueToSNBTDepth(item, depth+1)
			if !ok {
				continue
			}
			parts = append(parts, encoded)
		}
		return "[" + strings.Join(parts, ",") + "]", true
	case nbtCompound:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		parts := make([]string, 0, len(keys))
		for _, key := range keys {
			encoded, ok := nbtValueToSNBTDepth(typed[key], depth+1)
			if !ok {
				continue
			}
			parts = append(parts, formatSNBTKey(key)+":"+encoded)
		}
		return "{" + strings.Join(parts, ",") + "}", true
	case map[string]any:
		return nbtValueToSNBTDepth(nbtCompound(typed), depth)
	}
	return "", false
}
