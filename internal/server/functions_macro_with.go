//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"gmcs/internal/registry"
)

const (
	maxMacroWithVariables  = 1024
	maxMacroWithValueBytes = 64 * 1024
	maxMacroWithPathBytes  = 1024
)

// resolveFunctionMacroCall 解析 /function 的目标与宏参数，同时支持：
//   - /function <id>
//   - /function <id> {JSON}
//   - /function <id> with storage <storage_id> [<path>]
//   - /function <id> with block <x> <y> <z> [<path>]
//   - /function <id> with entity <target> [<path>]
func (s *Server) resolveFunctionMacroCall(player *session, source commandSource, raw string) (string, map[string]string, bool, error) {
	trimmed := r1710TrimSpaceASCII(raw)
	if trimmed == "" {
		return "", nil, false, nil
	}
	fields, err := splitSummonFields(trimmed)
	if err == nil && len(fields) >= 2 && strings.EqualFold(fields[1], "with") {
		return s.resolveFunctionWithSource(player, source, fields[0], fields[2:])
	}
	return parseFunctionMacroCall(trimmed)
}

func (s *Server) resolveFunctionWithSource(player *session, source commandSource, target string, args []string) (string, map[string]string, bool, error) {
	if len(args) < 2 {
		return "", nil, false, fmt.Errorf("用法：/function <id> with storage|block|entity <来源> [路径]")
	}
	switch toLowerIfNeeded(args[0]) {
	case "storage":
		if len(args) > 3 {
			return "", nil, false, fmt.Errorf("用法：/function <id> with storage <id> [路径]")
		}
		id := normalizeDataStorageID(args[1])
		path := ""
		if len(args) == 3 {
			path = args[2]
		}
		converted, err := s.readStorageMacroValues(id, path)
		if err != nil {
			return "", nil, false, err
		}
		return target, converted, true, nil

	case "block":
		if len(args) < 4 {
			return "", nil, false, fmt.Errorf("用法：/function <id> with block <x> <y> <z> [路径]")
		}
		x, y, z, err := commandBlockPositionFrom(source, args[1], args[2], args[3])
		if err != nil {
			return "", nil, false, fmt.Errorf("坐标无效：%v", err)
		}
		w := s.worldFor(source.dim)
		if w == nil {
			return "", nil, false, fmt.Errorf("目标维度不可用")
		}
		if !w.ChunkLoaded(x, z) {
			return "", nil, false, fmt.Errorf("目标区块未加载")
		}
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			return "", nil, false, fmt.Errorf("读取方块实体失败：%v", err)
		}
		data := blockEntityData(entity)
		if blockName, ok := s.blockNameOf(w.BlockAtNoLoad(x, y, z)); ok && registry.IsSignName(blockName) {
			s.seedSignState(w, source.dim, [3]int{x, y, z})
			state := signEditTableFor(s).get(signEditKey{dim: source.dim, pos: [3]int{x, y, z}})
			data = signCommandData(entity, blockName, state)
		}
		path := ""
		if len(args) == 5 {
			path = args[4]
		} else if len(args) > 5 {
			path = strings.Join(args[4:], " ")
		}
		converted, err := extractCommandDataMacroValues(data, path)
		if err != nil {
			return "", nil, false, err
		}
		return target, converted, true, nil

	case "entity":
		if len(args) < 2 || len(args) > 3 {
			return "", nil, false, fmt.Errorf("用法：/function <id> with entity <目标> [路径]")
		}
		entities, err := s.resolveCommandEntitiesFrom(player, source, args[1])
		if err != nil {
			return "", nil, false, err
		}
		if len(entities) != 1 {
			return "", nil, false, fmt.Errorf("目标选择器必须匹配单个实体")
		}
		data := s.commandEntityData(entities[0])
		path := ""
		if len(args) == 3 {
			path = args[2]
		}
		converted, err := extractCommandDataMacroValues(data, path)
		if err != nil {
			return "", nil, false, err
		}
		return target, converted, true, nil

	default:
		return "", nil, false, fmt.Errorf("不支持的宏数据源 %q（仅支持 storage、block、entity）", args[0])
	}
}

func (s *Server) readStorageCompoundForMacro(id, path string) (map[string]any, error) {
	if len(path) > maxMacroWithPathBytes {
		return nil, fmt.Errorf("宏参数路径长度 %d 超过上限 %d", len(path), maxMacroWithPathBytes)
	}
	s.dataStorageMu.RLock()
	root := s.dataStorage[id]
	var val any
	var exists bool
	var err error
	if path == "" {
		if root != nil {
			val = cloneStorageValue(root)
			exists = true
		}
	} else if root != nil {
		val, exists, err = storageGetPath(root, path)
		if exists && err == nil {
			val = cloneStorageValue(val)
		}
	}
	s.dataStorageMu.RUnlock()
	if err != nil {
		return nil, err
	}
	if !exists {
		if path == "" {
			return nil, fmt.Errorf("Storage %s 不存在", id)
		}
		return nil, fmt.Errorf("Storage %s 中未找到路径 %s", id, path)
	}
	compound, ok := val.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("宏参数来源必须是复合标签（Compound）")
	}
	return compound, nil
}

// readStorageMacroValues 在读锁内直接将目标复合标签转换为字符串映射，
// 避免为仅读取一次的宏参数深拷贝整个 storage 子树。
func (s *Server) readStorageMacroValues(id, path string) (map[string]string, error) {
	s.dataStorageMu.RLock()
	root := s.dataStorage[id]
	var val any
	var exists bool
	var err error
	if path == "" {
		if root != nil {
			val = root
			exists = true
		}
	} else if root != nil {
		val, exists, err = storageGetPath(root, path)
	}
	if err != nil {
		s.dataStorageMu.RUnlock()
		return nil, err
	}
	if !exists {
		s.dataStorageMu.RUnlock()
		if path == "" {
			return nil, fmt.Errorf("Storage %s 不存在", id)
		}
		return nil, fmt.Errorf("Storage %s 中未找到路径 %s", id, path)
	}
	compound, ok := val.(map[string]any)
	if !ok {
		s.dataStorageMu.RUnlock()
		return nil, fmt.Errorf("宏参数来源必须是复合标签（Compound）")
	}
	converted, err := convertStorageMacroValues(compound)
	s.dataStorageMu.RUnlock()
	return converted, err
}

func convertStorageMacroValues(values map[string]any) (map[string]string, error) {
	if len(values) > maxMacroWithVariables {
		return nil, fmt.Errorf("宏变量数量 %d 超过上限 %d", len(values), maxMacroWithVariables)
	}
	converted := make(map[string]string, len(values))
	for name, value := range values {
		for i := 0; i < len(name); i++ {
			if name[i] < 0x20 || name[i] == 0x7f {
				return nil, fmt.Errorf("宏变量名包含控制字符")
			}
		}
		str, ok := formatStorageScalarForMacro(value)
		if !ok {
			// 与原版一致：嵌套复合/列表在作为宏源 Compound 时保留其 SNBT 表示，
			// 供未引用该键的宏函数正常运行，或直接展开。
			str = formatStorageSNBT(value)
		}
		if len(str) > maxMacroWithValueBytes {
			return nil, fmt.Errorf("宏变量 %q 的值长度 %d 超过上限 %d", name, len(str), maxMacroWithValueBytes)
		}
		converted[name] = str
	}
	return converted, nil
}

func formatStorageScalarForMacro(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		return typed, true
	case bool:
		if typed {
			return "1", true
		}
		return "0", true
	case int:
		return strconv.Itoa(typed), true
	case int32:
		return strconv.FormatInt(int64(typed), 10), true
	case int64:
		return strconv.FormatInt(typed, 10), true
	case float32:
		if math.IsNaN(float64(typed)) || math.IsInf(float64(typed), 0) {
			return "0", true
		}
		return strconv.FormatFloat(float64(typed), 'f', -1, 32), true
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return "0", true
		}
		return strconv.FormatFloat(typed, 'f', -1, 64), true
	default:
		return "", false
	}
}

func extractCommandDataMacroValues(data commandData, path string) (map[string]string, error) {
	var fields []commandDataField
	if path == "" {
		fields = data.fields
	} else {
		rawValue, ok, err := commandDataLookupPath(data, path)
		if err != nil {
			return nil, err
		}
		if !ok {
			return nil, fmt.Errorf("未找到路径 %s", path)
		}
		parsed, ok := parseSNBTCompoundFields(rawValue)
		if !ok {
			return nil, fmt.Errorf("路径 %s 对应的数据不是复合标签（Compound）", path)
		}
		fields = parsed
	}
	out := make(map[string]string, len(fields))
	for _, field := range fields {
		out[field.key] = normalizeSNBTValueForMacro(field.value)
	}
	return out, nil
}

func r1710IsNonFiniteSNBT(s string) bool {
	switch len(s) {
	case 3:
		return (s[0]|0x20) == 'n' && (s[1]|0x20) == 'a' && (s[2]|0x20) == 'n' ||
			(s[0]|0x20) == 'i' && (s[1]|0x20) == 'n' && (s[2]|0x20) == 'f'
	case 4:
		return (s[0] == '+' || s[0] == '-') &&
			(s[1]|0x20) == 'i' && (s[2]|0x20) == 'n' && (s[3]|0x20) == 'f'
	case 8:
		return strings.EqualFold(s, "Infinity")
	case 9:
		return (s[0] == '+' || s[0] == '-') && strings.EqualFold(s[1:], "Infinity")
	default:
		return false
	}
}

// normalizeSNBTValueForMacro 将简化 SNBT 字段值转换为宏替换文本：
// 去掉字符串引号以及整数/浮点数的 NBT 类型后缀（b/s/L/f/d）。
func normalizeSNBTValueForMacro(raw string) string {
	trimmed := r1710TrimSpaceASCII(raw)
	if len(trimmed) < 2 {
		return trimmed
	}
	if trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		inner := trimmed[1 : len(trimmed)-1]
		if strings.IndexByte(inner, '\\') < 0 && strings.IndexByte(inner, '"') < 0 {
			return inner
		}
		if unquoted, err := strconv.Unquote(trimmed); err == nil {
			return unquoted
		}
		return trimmed
	}
	if r1710IsNonFiniteSNBT(trimmed) {
		return "0"
	}
	last := trimmed[len(trimmed)-1]
	body := trimmed[:len(trimmed)-1]
	if last == 'f' || last == 'F' || last == 'd' || last == 'D' {
		if r1710IsNonFiniteSNBT(body) {
			return "0"
		}
	}
	first := trimmed[0]
	if (first < '0' || first > '9') && first != '-' && first != '+' && first != '.' {
		return trimmed
	}
	switch last {
	case 'b', 'B', 's', 'S', 'l', 'L':
		if _, err := strconv.ParseInt(body, 10, 64); err == nil {
			return body
		}
	case 'f', 'F', 'd', 'D':
		if _, err := strconv.ParseFloat(body, 64); err == nil {
			return body
		}
	}
	return trimmed
}
