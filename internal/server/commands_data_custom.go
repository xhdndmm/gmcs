//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
)

var (
	r1810ErrCustomFieldEmpty   = errors.New("自定义字段名不能为空")
	r1810ErrCustomKeyTooLong   = errors.New("自定义字段名过长（最多 " + strconv.Itoa(maxCustomEntityFieldKeyLen) + " 字节）")
	r1810ErrCustomValueTooLong = errors.New("自定义字段值过长（最多 " + strconv.Itoa(maxCustomEntityFieldBytes) + " 字节）")
	r1810ErrCustomEntLimit     = errors.New("自定义实体 NBT 存储已达上限（" + strconv.Itoa(maxCustomEntityDataEntities) + "）")
	r1810ErrCustomFieldLimit   = errors.New("实体自定义字段数已达上限（" + strconv.Itoa(maxCustomEntityFieldsPerEntity) + "）")
)

// parseSNBTQuotedString 解析 SNBT 字符串字面量；非引号文本返回 false。
func parseSNBTQuotedString(raw string) (string, bool) {
	text := r1810TrimSpaceASCII(raw)
	if len(text) < 2 || text[0] != '"' || text[len(text)-1] != '"' {
		return "", false
	}
	value, err := strconv.Unquote(text)
	if err != nil {
		return "", false
	}
	return value, true
}

// /data 对任意自定义字段的扩展存储：原版实体 NBT 允许通过 /data 创建
// 自定义标签，gmcs 把无法映射到强类型字段的顶层键以简化 SNBT 文本保存
// 在 Server.entityCustomData 中，随 command_state.json 持久化。

func entityCustomDataKey(uuid [16]byte) string {
	return r1810Hex16(uuid)
}

func (s *Server) customEntityDataFields(uuid [16]byte) []commandDataField {
	s.entityDataMu.Lock()
	defer s.entityDataMu.Unlock()
	fields := s.entityCustomData[entityCustomDataKey(uuid)]
	if len(fields) == 0 {
		return nil
	}
	out := make([]commandDataField, 0, len(fields))
	for key, value := range fields {
		out = append(out, commandDataField{key: key, value: value})
	}
	if len(out) > 1 {
		slices.SortFunc(out, func(a, b commandDataField) int {
			return cmp.Compare(a.key, b.key)
		})
	}
	return out
}

func (s *Server) appendCustomEntityData(data commandData, uuid [16]byte) commandData {
	extras := s.customEntityDataFields(uuid)
	if len(extras) == 0 {
		return data
	}
	// 已知强类型字段优先；同名自定义字段只在不存在时追加。
	for _, extra := range extras {
		if _, exists := lookupCommandDataField(data, extra.key); exists {
			continue
		}
		data.fields = append(data.fields, extra)
	}
	return data
}

func (s *Server) getCustomEntityField(uuid [16]byte, key string) (string, bool) {
	s.entityDataMu.Lock()
	defer s.entityDataMu.Unlock()
	fields := s.entityCustomData[entityCustomDataKey(uuid)]
	if fields == nil {
		return "", false
	}
	value, ok := fields[key]
	if !ok {
		for existing, candidate := range fields {
			if strings.EqualFold(existing, key) {
				return candidate, true
			}
		}
	}
	return value, ok
}

const (
	maxCustomEntityFieldKeyLen     = 64
	maxCustomEntityFieldBytes      = 65536
	maxCustomEntityFieldsPerEntity = 64
	maxCustomEntityDataEntities    = 4096
)

func (s *Server) setCustomEntityField(entity commandEntity, key, value string) error {
	key = r1810TrimSpaceASCII(key)
	if key == "" {
		return r1810ErrCustomFieldEmpty
	}
	if len(key) > maxCustomEntityFieldKeyLen {
		return r1810ErrCustomKeyTooLong
	}
	value = r1810TrimSpaceASCII(value)
	if len(value) > maxCustomEntityFieldBytes {
		return r1810ErrCustomValueTooLong
	}
	s.entityDataMu.Lock()
	defer s.entityDataMu.Unlock()
	if s.entityCustomData == nil {
		s.entityCustomData = make(map[string]map[string]string)
	}
	id := entityCustomDataKey(entity.uuid)
	fields := s.entityCustomData[id]
	if fields == nil {
		if len(s.entityCustomData) >= maxCustomEntityDataEntities {
			return r1810ErrCustomEntLimit
		}
		fields = make(map[string]string)
		s.entityCustomData[id] = fields
	}
	if _, exists := fields[key]; !exists && len(fields) >= maxCustomEntityFieldsPerEntity {
		return r1810ErrCustomFieldLimit
	}
	fields[key] = value
	return nil
}

func (s *Server) deleteCustomEntityField(entity commandEntity, key string) bool {
	s.entityDataMu.Lock()
	defer s.entityDataMu.Unlock()
	id := entityCustomDataKey(entity.uuid)
	fields := s.entityCustomData[id]
	if fields == nil {
		return false
	}
	target := ""
	for existing := range fields {
		if strings.EqualFold(existing, key) {
			target = existing
			break
		}
	}
	if target == "" {
		return false
	}
	delete(fields, target)
	if len(fields) == 0 {
		delete(s.entityCustomData, id)
	}
	return true
}

// setCommandEntityNestedPathCustom 处理根字段不在强类型列表中的任意路径。
func (s *Server) setCommandEntityNestedPathCustom(entity commandEntity, path, value, action string, insertIndex int) error {
	root, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return err
	}
	current, exists := s.getCustomEntityField(entity.uuid, root)
	if !exists {
		switch {
		case rest == "" && index < 0:
			current = ""
		case index >= 0:
			current = "[]"
		default:
			current = "{}"
		}
	}
	var updated string
	if index < 0 && r1810TrimSpaceASCII(rest) == "" {
		if !exists && action == "set" {
			updated = r1810TrimSpaceASCII(value)
		} else {
			updated, err = applySNBTLeafAction(current, value, action, insertIndex)
		}
	} else {
		if !exists && action != "set" {
			return fmt.Errorf("路径不存在：%s", path)
		}
		updated, err = mutateSNBTValue(current, index, rest, value, action, insertIndex)
	}
	if err != nil {
		return err
	}
	return s.setCustomEntityField(entity, root, updated)
}

// removeSNBTValue 从简化 SNBT 值中移除列表下标元素或复合键；返回更新后的
// 文本与是否实际移除。
func removeSNBTValue(raw string, index int, rest string) (string, bool, error) {
	return removeSNBTValueDepth(raw, index, rest, 0)
}

func removeSNBTValueDepth(raw string, index int, rest string, depth int) (string, bool, error) {
	if depth > maxCommandDataLookupDepth {
		return "", false, fmt.Errorf("路径嵌套过深（最大 %d 层）", maxCommandDataLookupDepth)
	}
	rest = r1810TrimSpaceASCII(rest)
	if index >= 0 {
		prefix, elements, ok := parseSNBTList(raw)
		if !ok {
			return "", false, fmt.Errorf("路径下标只能用于列表：%s", raw)
		}
		if index < 0 || index >= len(elements) {
			return "", false, fmt.Errorf("路径下标超出范围：%d（有效范围 0–%d）", index, len(elements)-1)
		}
		if rest == "" {
			elements = append(elements[:index], elements[index+1:]...)
			return formatSNBTList(prefix, elements), true, nil
		}
		updated, removed, err := removeSNBTValueDepth(elements[index], -1, rest, depth+1)
		if err != nil || !removed {
			return raw, removed, err
		}
		elements[index] = updated
		return formatSNBTList(prefix, elements), true, nil
	}
	if rest == "" {
		return raw, false, fmt.Errorf("不能移除整个根字段：%s", raw)
	}
	key, nextIndex, nextRest, err := parseDataPathSegment(rest)
	if err != nil {
		return "", false, err
	}
	fields, ok := parseSNBTCompoundFields(raw)
	if !ok {
		return "", false, fmt.Errorf("路径需要复合值：%s", raw)
	}
	found := -1
	for i, field := range fields {
		if field.key == key || strings.EqualFold(field.key, key) {
			found = i
			break
		}
	}
	if found < 0 {
		return raw, false, fmt.Errorf("路径不存在：%s", rest)
	}
	if nextIndex < 0 && nextRest == "" {
		fields = append(fields[:found], fields[found+1:]...)
		return formatSNBTCompound(fields), true, nil
	}
	updated, removed, err := removeSNBTValueDepth(fields[found].value, nextIndex, nextRest, depth+1)
	if err != nil || !removed {
		return raw, removed, err
	}
	fields[found].value = updated
	return formatSNBTCompound(fields), true, nil
}

func (s *Server) removeCustomEntityPath(entity commandEntity, path string) (bool, error) {
	root, index, rest, err := parseDataPathSegment(path)
	if err != nil {
		return false, err
	}
	current, exists := s.getCustomEntityField(entity.uuid, root)
	if !exists {
		return false, nil
	}
	if index < 0 && r1810TrimSpaceASCII(rest) == "" {
		return true, nil // 由调用方删除整个顶层字段
	}
	updated, removed, err := removeSNBTValue(current, index, rest)
	if err != nil {
		return true, err
	}
	if !removed {
		return true, nil
	}
	return true, s.setCustomEntityField(entity, root, updated)
}
