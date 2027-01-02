//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// setCommandEntityNestedPath 处理 /data 对实体数据中复合值/列表的任意嵌套路径
// 写入（例如 profile.properties[0].value、equipment.head.id、Pose.Head[0]）。
// 实现方式：读取当前字段的简化 SNBT 文本，递归按路径修改对应子树，再把
// 完整的新字段值交给该字段原有的 set 处理器校验并写回实体状态。因此只
// 支持 /data get 能读出的实体字段；路径不存在/类型不匹配会明确报错。
func (s *Server) setCommandEntityNestedPath(entity commandEntity, path, value, action string, insertIndex int) error {
	data := s.commandEntityData(entity)
	rootKey, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return err
	}
	field, ok := lookupCommandDataField(data, rootKey)
	if !ok {
		// 空装备/空姿态等复合字段在 get 输出中可能省略：允许从空复合值开始。
		if strings.EqualFold(rootKey, "equipment") && entity.kind == commandEntityMob && entity.mob != nil {
			field = commandDataField{key: "equipment", value: "{}"}
		} else {
			// 任意自定义顶层字段路径：写入 Server 自定义实体 NBT 存储。
			return s.setCommandEntityNestedPathCustom(entity, path, value, action, insertIndex)
		}
	}
	updated, err := mutateSNBTValue(field.value, index, rest, value, action, insertIndex)
	if err != nil {
		return err
	}
	return s.setCommandEntityField(entity, field.key, updated, "set")
}

// lookupCommandDataField 按字段名大小写不敏感查找原始字段（保留输出中的
// 大小写，供 set 处理器识别）。
func lookupCommandDataField(data commandData, key string) (commandDataField, bool) {
	for _, field := range data.fields {
		if field.key == key {
			return field, true
		}
	}
	for _, field := range data.fields {
		if strings.EqualFold(field.key, key) {
			return field, true
		}
	}
	return commandDataField{}, false
}

const (
	maxCommandDataListElements   = 256
	maxCommandDataCompoundFields = 256
	maxCommandDataValueBytes     = 65536
)

var (
	errR1710DataMaxDepth          = errors.New("路径嵌套过深（最大 " + strconv.Itoa(maxCommandDataLookupDepth) + " 层）")
	errR1710DataMaxValueBytes     = errors.New("数据大小超出上限（" + strconv.Itoa(maxCommandDataValueBytes) + " 字节）")
	errR1710DataMaxCompoundFields = errors.New("复合值字段数超出上限（" + strconv.Itoa(maxCommandDataCompoundFields) + "）")
	errR1710DataMaxListElements   = errors.New("列表元素数量超出上限（" + strconv.Itoa(maxCommandDataListElements) + "）")
)

// mutateSNBTValue 修改 raw 表示的一个 NBT 值：index >= 0 时先选择列表元素，
// 再按 rest 路径继续；rest 为空时在当前值上执行 action（set/append/
// prepend/insert/merge）。不修改输入字符串。
func mutateSNBTValue(raw string, index int, rest, value, action string, insertIndex int) (string, error) {
	return mutateSNBTValueDepth(raw, index, rest, value, action, insertIndex, 0)
}

func mutateSNBTValueDepth(raw string, index int, rest, value, action string, insertIndex, depth int) (string, error) {
	if depth > maxCommandDataLookupDepth {
		return "", errR1710DataMaxDepth
	}
	rest = r1710TrimSpaceASCII(rest)
	if index >= 0 {
		prefix, elements, ok := parseSNBTList(raw)
		if !ok {
			return "", fmt.Errorf("路径下标只能用于列表：%s", raw)
		}
		if index >= len(elements) {
			return "", fmt.Errorf("路径下标超出范围：%d（有效范围 0–%d）", index, len(elements)-1)
		}
		if rest == "" {
			updated, err := applySNBTLeafAction(elements[index], value, action, insertIndex)
			if err != nil {
				return "", err
			}
			elements[index] = updated
			out := formatSNBTList(prefix, elements)
			if len(out) > maxCommandDataValueBytes {
				return "", errR1710DataMaxValueBytes
			}
			return out, nil
		}
		updated, err := mutateSNBTValueDepth(elements[index], -1, rest, value, action, insertIndex, depth+1)
		if err != nil {
			return "", err
		}
		elements[index] = updated
		out := formatSNBTList(prefix, elements)
		if len(out) > maxCommandDataValueBytes {
			return "", errR1710DataMaxValueBytes
		}
		return out, nil
	}
	if rest == "" {
		return applySNBTLeafAction(raw, value, action, insertIndex)
	}
	key, nextIndex, nextRest, err := parseDataPathSegment(rest)
	if err != nil {
		return "", err
	}
	fields, ok := parseSNBTCompoundFields(raw)
	if !ok {
		return "", fmt.Errorf("路径需要复合值：%s", raw)
	}
	found := -1
	for i, field := range fields {
		if field.key == key || strings.EqualFold(field.key, key) {
			found = i
			break
		}
	}
	if found < 0 {
		if action == "set" {
			if len(fields) >= maxCommandDataCompoundFields {
				return "", errR1710DataMaxCompoundFields
			}
			if nextIndex < 0 && nextRest == "" {
				trimmed := r1710TrimSpaceASCII(value)
				if len(trimmed) > maxCommandDataValueBytes {
					return "", errR1710DataMaxValueBytes
				}
				fields = append(fields, commandDataField{key: key, value: trimmed})
				out := formatSNBTCompound(fields)
				if len(out) > maxCommandDataValueBytes {
					return "", errR1710DataMaxValueBytes
				}
				return out, nil
			}
			if nextIndex < 0 {
				// 与 NbtPathArgument 的 CompoundChildNode.getOrCreateTag 一致：
				// set 会为缺失的中间复合键创建空复合值。
				created, err := mutateSNBTValueDepth("{}", -1, nextRest, value, action, insertIndex, depth+1)
				if err != nil {
					return "", err
				}
				fields = append(fields, commandDataField{key: key, value: created})
				out := formatSNBTCompound(fields)
				if len(out) > maxCommandDataValueBytes {
					return "", errR1710DataMaxValueBytes
				}
				return out, nil
			}
		}
		return "", fmt.Errorf("路径不存在：%s", rest)
	}
	updated, err := mutateSNBTValueDepth(fields[found].value, nextIndex, nextRest, value, action, insertIndex, depth+1)
	if err != nil {
		return "", err
	}
	fields[found].value = updated
	out := formatSNBTCompound(fields)
	if len(out) > maxCommandDataValueBytes {
		return "", errR1710DataMaxValueBytes
	}
	return out, nil
}

// applySNBTLeafAction 在不存在的路径末端执行操作；append/prepend/insert
// 要求当前值是列表，merge 要求当前值与新值都是复合值。
func applySNBTLeafAction(raw, value, action string, insertIndex int) (string, error) {
	raw = r1710TrimSpaceASCII(raw)
	value = r1710TrimSpaceASCII(value)
	if len(value) > maxCommandDataValueBytes {
		return "", errR1710DataMaxValueBytes
	}
	switch action {
	case "set":
		return value, nil
	case "merge":
		target, ok := parseSNBTCompoundFields(raw)
		if !ok {
			return "", fmt.Errorf("merge 需要复合值：%s", raw)
		}
		incoming, ok := parseSNBTCompoundFields(value)
		if !ok {
			return "", fmt.Errorf("merge 需要复合值：%s", value)
		}
		for _, field := range incoming {
			replaced := false
			for i := range target {
				if target[i].key == field.key || strings.EqualFold(target[i].key, field.key) {
					target[i].value = field.value
					replaced = true
					break
				}
			}
			if !replaced {
				if len(target) >= maxCommandDataCompoundFields {
					return "", errR1710DataMaxCompoundFields
				}
				target = append(target, field)
			}
		}
		out := formatSNBTCompound(target)
		if len(out) > maxCommandDataValueBytes {
			return "", errR1710DataMaxValueBytes
		}
		return out, nil
	case "append", "prepend", "insert":
		prefix, elements, ok := parseSNBTList(raw)
		if !ok {
			return "", fmt.Errorf("%s 需要列表：%s", action, raw)
		}
		newElements := snbtListValues(value)
		if len(elements)+len(newElements) > maxCommandDataListElements {
			return "", errR1710DataMaxListElements
		}
		position := len(elements)
		switch action {
		case "prepend":
			position = 0
		case "insert":
			if insertIndex < 0 || insertIndex > len(elements) {
				return "", fmt.Errorf("插入下标超出范围：%d（有效范围 0–%d）", insertIndex, len(elements))
			}
			position = insertIndex
		}
		next := make([]string, len(elements)+len(newElements))
		copy(next, elements[:position])
		copy(next[position:], newElements)
		copy(next[position+len(newElements):], elements[position:])
		out := formatSNBTList(prefix, next)
		if len(out) > maxCommandDataValueBytes {
			return "", errR1710DataMaxValueBytes
		}
		return out, nil
	default:
		return "", fmt.Errorf("不支持的操作：%s", action)
	}
}

// snbtListValues 把 append/prepend/insert 的值解析为列表元素：列表值展开
// 为多个元素，其它值作为单个元素。
func snbtListValues(value string) []string {
	if _, elements, ok := parseSNBTList(value); ok {
		return elements
	}
	return []string{r1710TrimSpaceASCII(value)}
}

// parseSNBTCompoundFields 解析简化 SNBT 复合值并保留字段顺序/原始值文本。
func parseSNBTCompoundFields(raw string) ([]commandDataField, bool) {
	raw = r1710TrimSpaceASCII(raw)
	if len(raw) < 2 || raw[0] != '{' || raw[len(raw)-1] != '}' {
		return nil, false
	}
	body := r1710TrimSpaceASCII(raw[1 : len(raw)-1])
	if body == "" {
		return nil, true
	}
	parts := splitTopLevel(body, ',')
	fields := make([]commandDataField, 0, len(parts))
	for _, part := range parts {
		key, value, ok := strings.Cut(part, ":")
		if !ok {
			return nil, false
		}
		fields = append(fields, commandDataField{
			key:   r1710TrimQuotesASCII(key),
			value: r1710TrimSpaceASCII(value),
		})
	}
	return fields, true
}

func formatSNBTCompound(fields []commandDataField) string {
	if len(fields) == 0 {
		return "{}"
	}
	n := 2 + len(fields) - 1
	for _, field := range fields {
		n += len(field.key) + 1 + len(field.value)
	}
	var b strings.Builder
	b.Grow(n)
	b.WriteByte('{')
	for i, field := range fields {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(field.key)
		b.WriteByte(':')
		b.WriteString(field.value)
	}
	b.WriteByte('}')
	return b.String()
}

// parseSNBTList 解析简化 SNBT 列表（含 [I;]/[B;]/[L;] 类型前缀），返回
// 列表类型前缀与元素原始文本。
func parseSNBTList(raw string) (prefix string, elements []string, ok bool) {
	raw = r1710TrimSpaceASCII(raw)
	if len(raw) < 2 || raw[0] != '[' || raw[len(raw)-1] != ']' {
		return "", nil, false
	}
	body := r1710TrimSpaceASCII(raw[1 : len(raw)-1])
	if len(body) >= 2 && body[1] == ';' && (body[0] == 'B' || body[0] == 'I' || body[0] == 'L') {
		prefix = body[:2]
		body = r1710TrimSpaceASCII(body[2:])
	}
	if body == "" {
		return prefix, []string{}, true
	}
	return prefix, splitTopLevel(body, ','), true
}

func formatSNBTList(prefix string, elements []string) string {
	if len(elements) == 0 {
		return "[" + prefix + "]"
	}
	n := 2 + len(prefix) + len(elements) - 1
	for _, elem := range elements {
		n += len(elem)
	}
	var b strings.Builder
	b.Grow(n)
	b.WriteByte('[')
	b.WriteString(prefix)
	for i, elem := range elements {
		if i > 0 {
			b.WriteByte(',')
		}
		b.WriteString(elem)
	}
	b.WriteByte(']')
	return b.String()
}
