//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// /tellraw 的文本组件编码与服务端展开。支持 text/translate/keybind/score/
// selector/nbt（storage/entity/block，含 interpret/separator/source）/color/
// 格式布尔/font/shadow_color/extra/with；click_event 覆盖 open_url/open_file/
// run_command/suggest_command/change_page/copy_to_clipboard/show_dialog/custom，
// hover_event 覆盖 show_text/show_item/show_entity。show_entity 使用官方 1.21.11
// EntityTooltipInfo 字段：id(实体类型字符串)、uuid(UUID 字符串→int array)、可选 name。

const (
	nbtTagByte     = 0x01
	nbtTagInt      = 0x03
	nbtTagDouble   = 0x06
	nbtTagString   = 0x08
	nbtTagList     = 0x09
	nbtTagCompound = 0x0A
	nbtTagIntArray = 0x0B
)

// executeTellRawCommand 实现 /tellraw <targets> <json>。
func (s *Server) executeTellRawCommand(player *session, source commandSource, argument string) {
	argument = strings.TrimSpace(argument)
	if argument == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tellraw <targets> <json>"))
		return
	}
	spans, err := splitCommandTokensWithOffsets(argument)
	if err != nil || len(spans) < 2 {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tellraw <targets> <json>"))
		return
	}
	targetText := spans[0].text
	// JSON 可能包含空格（字符串值/格式空白）。如果整个参数被单/双引号
	// 包住，使用词法解出的 token（保留内部 JSON 引号）；否则取第一个
	// JSON token 到行尾的原始子串，避免通用词法去掉 JSON 双引号。
	jsonText := strings.TrimSpace(argument[spans[1].start:])
	if spans[1].start < len(argument) {
		switch argument[spans[1].start] {
		case '\'':
			// 外层单引号：内部双引号是 JSON 的一部分，token 文本即 JSON。
			jsonText = spans[1].text
		case '"':
			// 外层双引号有两种意图：JSON 对象（内部引号转义）或根字符串
			// （"hello"）。先尝试 token 文本作为 JSON；若它不是合法 JSON，
			// 则保留外层双引号，按 JSON 字符串处理。
			jsonText = spans[1].text
			if !json.Valid([]byte(jsonText)) {
				jsonText = strings.TrimSpace(argument[spans[1].start:spans[1].end])
			}
		}
	}
	if targetText == "" || jsonText == "" {
		player.tryWrite(protocol.EncodeSystemChat("用法：/tellraw <targets> <json>"))
		return
	}
	targets, err := s.resolveCommandTargetsFrom(player, source, targetText)
	if err != nil {
		player.tryWrite(protocol.EncodeSystemChat("目标无效：" + err.Error()))
		return
	}
	if len(jsonText) > maxTellrawJSONBytes {
		player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf("JSON 组件大小超过上限 %d 字节", maxTellrawJSONBytes)))
		return
	}
	var parsed any
	if err := json.Unmarshal([]byte(jsonText), &parsed); err != nil {
		player.tryWrite(protocol.EncodeSystemChat("JSON 组件无效：" + err.Error()))
		return
	}
	for _, target := range targets {
		resolved, err := s.resolveTellrawValue(parsed, player, source, target)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("JSON 组件无效：" + err.Error()))
			return
		}
		component, err := appendTellrawValue(nil, resolved, true)
		if err != nil {
			player.tryWrite(protocol.EncodeSystemChat("JSON 组件无效：" + err.Error()))
			return
		}
		target.tryWrite(protocol.EncodeSystemChatComponent(component, false))
	}
}

func encodeTellrawComponent(text string) ([]byte, error) {
	if len(text) > maxTellrawJSONBytes {
		return nil, fmt.Errorf("JSON 组件大小超过上限 %d 字节", maxTellrawJSONBytes)
	}
	var value any
	if err := json.Unmarshal([]byte(text), &value); err != nil {
		return nil, err
	}
	return appendTellrawValue(nil, value, true)
}

func (s *Server) scoreboardScoreExists(target, objective string) (int32, bool) {
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	if scores := s.scores[objective]; scores != nil {
		v, ok := scores[target]
		return v, ok
	}
	return 0, false
}

// resolveTellrawValue 递归解析服务端动态文本组件（score、selector、nbt），
// 返回可直接交给 appendTellrawValue 编码的文本组件树，不修改原输入。
const (
	maxTellrawDepth           = 16
	maxTellrawNodes           = 1024
	maxTellrawInterpretDepth  = 4
	maxTellrawEncodedBytes    = 256 * 1024
	maxTellrawJSONBytes       = 256 * 1024
	maxTellrawSelectorTargets = 64
)

// sanitizeTellrawControlChars strips disallowed ASCII control characters (<0x20 except \t and \n, and DEL 0x7f).
// Fast path scans bytes and returns the original string with zero allocations when clean.
func sanitizeTellrawControlChars(s string) string {
	clean := true
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 0x20 && c != '\n' && c != '\t') || c == 0x7f {
			clean = false
			break
		}
	}
	if clean {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for i := 0; i < len(s); i++ {
		c := s[i]
		if (c < 0x20 && c != '\n' && c != '\t') || c == 0x7f {
			continue
		}
		b.WriteByte(c)
	}
	return b.String()
}

type tellrawResolveBudget struct {
	nodes int
}

func (b *tellrawResolveBudget) consume() error {
	b.nodes++
	if b.nodes > maxTellrawNodes {
		return fmt.Errorf("文本组件节点数超过上限 %d", maxTellrawNodes)
	}
	return nil
}

func (s *Server) resolveTellrawValue(value any, sender *session, source commandSource, recipient *session) (any, error) {
	var budget tellrawResolveBudget
	return s.resolveTellrawValueDepth(value, sender, source, recipient, 0, 0, &budget)
}

func (s *Server) resolveTellrawValueDepth(value any, sender *session, source commandSource, recipient *session, depth, interpretDepth int, budget *tellrawResolveBudget) (any, error) {
	if depth > maxTellrawDepth {
		return nil, fmt.Errorf("文本组件嵌套深度超过上限 %d", maxTellrawDepth)
	}
	if err := budget.consume(); err != nil {
		return nil, err
	}
	switch typed := value.(type) {
	case string:
		return sanitizeTellrawControlChars(typed), nil
	case []any:
		out := make([]any, len(typed))
		for i, elem := range typed {
			resolved, err := s.resolveTellrawValueDepth(elem, sender, source, recipient, depth+1, interpretDepth, budget)
			if err != nil {
				return nil, err
			}
			out[i] = resolved
		}
		return out, nil
	case map[string]any:
		copyMap := make(map[string]any, len(typed))
		for k, v := range typed {
			copyMap[k] = v
		}
		if rawExtra, ok := copyMap["extra"].([]any); ok {
			resolvedExtra, err := s.resolveTellrawValueDepth(rawExtra, sender, source, recipient, depth+1, interpretDepth, budget)
			if err != nil {
				return nil, err
			}
			copyMap["extra"] = resolvedExtra
		}
		if rawWith, ok := copyMap["with"].([]any); ok {
			resolvedWith, err := s.resolveTellrawValueDepth(rawWith, sender, source, recipient, depth+1, interpretDepth, budget)
			if err != nil {
				return nil, err
			}
			copyMap["with"] = resolvedWith
		}
		for _, hoverKey := range []string{"hover_event", "hoverEvent"} {
			rawHover, ok := copyMap[hoverKey].(map[string]any)
			if !ok {
				continue
			}
			hoverCopy := make(map[string]any, len(rawHover))
			for hk, hv := range rawHover {
				hoverCopy[hk] = hv
			}
			switch action, _ := hoverCopy["action"].(string); action {
			case "show_text":
				if val, exists := hoverCopy["value"]; exists {
					resolved, err := s.resolveTellrawValueDepth(val, sender, source, recipient, depth+1, interpretDepth, budget)
					if err != nil {
						return nil, err
					}
					hoverCopy["value"] = resolved
				}
				if val, exists := hoverCopy["contents"]; exists {
					resolved, err := s.resolveTellrawValueDepth(val, sender, source, recipient, depth+1, interpretDepth, budget)
					if err != nil {
						return nil, err
					}
					hoverCopy["contents"] = resolved
				}
			case "show_entity":
				if val, exists := hoverCopy["name"]; exists {
					resolved, err := s.resolveTellrawValueDepth(val, sender, source, recipient, depth+1, interpretDepth, budget)
					if err != nil {
						return nil, err
					}
					hoverCopy["name"] = resolved
				}
			}
			copyMap[hoverKey] = hoverCopy
		}
		if rawScore, hasScore := copyMap["score"]; hasScore {
			scoreObj, ok := rawScore.(map[string]any)
			if !ok {
				return nil, errors.New("score 必须是对象")
			}
			name, ok := scoreObj["name"].(string)
			if !ok || name == "" {
				return nil, errors.New("score 缺少 name")
			}
			objective, ok := scoreObj["objective"].(string)
			if !ok || objective == "" {
				return nil, errors.New("score 缺少 objective")
			}
			holder := name
			if holder == "*" && recipient != nil {
				holder = recipient.name
			} else if strings.HasPrefix(holder, "@") {
				if matched, err := s.resolveCommandTargetsFrom(sender, source, holder); err == nil && len(matched) > 0 {
					holder = matched[0].name
				} else {
					holder = ""
				}
			}
			text := ""
			if holder != "" {
				if val, exists := s.scoreboardScoreExists(holder, objective); exists {
					text = strconv.Itoa(int(val))
				}
			}
			delete(copyMap, "score")
			if copyMap["type"] == "score" {
				delete(copyMap, "type")
			}
			copyMap["text"] = text
			return copyMap, nil
		}
		if rawSel, hasSel := copyMap["selector"]; hasSel {
			selStr, ok := rawSel.(string)
			if !ok || selStr == "" {
				return nil, errors.New("selector 必须是非空字符串")
			}
			var sep any = map[string]any{"text": ", ", "color": "gray"}
			if rawSep, hasSep := copyMap["separator"]; hasSep {
				resolvedSep, err := s.resolveTellrawValueDepth(rawSep, sender, source, recipient, depth+1, interpretDepth, budget)
				if err != nil {
					return nil, err
				}
				sep = resolvedSep
			}
			delete(copyMap, "selector")
			delete(copyMap, "separator")
			if copyMap["type"] == "selector" {
				delete(copyMap, "type")
			}
			matched, err := s.resolveCommandTargetsFrom(sender, source, selStr)
			if err != nil || len(matched) == 0 {
				copyMap["text"] = ""
				return copyMap, nil
			}
			if len(matched) > maxTellrawSelectorTargets {
				matched = matched[:maxTellrawSelectorTargets]
			}
			var parts []any
			for i, m := range matched {
				if budget != nil && budget.nodes >= maxTellrawNodes {
					break
				}
				if i > 0 {
					if err := budget.consume(); err != nil {
						break
					}
					parts = append(parts, sep)
				}
				if err := budget.consume(); err != nil {
					break
				}
				parts = append(parts, map[string]any{"text": sanitizeTellrawControlChars(m.name)})
			}
			if existingExtra, ok := copyMap["extra"].([]any); ok && len(existingExtra) > 0 {
				parts = append(parts, existingExtra...)
			}
			copyMap["text"] = ""
			copyMap["extra"] = parts
			return copyMap, nil
		}
		if rawNBT, hasNBT := copyMap["nbt"]; hasNBT {
			return s.resolveTellrawNBTComponent(copyMap, rawNBT, sender, source, recipient, depth, interpretDepth, budget)
		}
		return copyMap, nil
	default:
		return value, nil
	}
}

// resolveTellrawNBTComponent 解析 1.21.11 NbtContents 文本组件
// （storage / entity / block + interpret + separator + source）。
func (s *Server) resolveTellrawNBTComponent(copyMap map[string]any, rawNBT any, sender *session, source commandSource, recipient *session, depth, interpretDepth int, budget *tellrawResolveBudget) (any, error) {
	nbtPath, ok := rawNBT.(string)
	if !ok || strings.TrimSpace(nbtPath) == "" {
		return nil, errors.New("nbt 必须是非空字符串")
	}
	interpret := false
	if rawInterpret, exists := copyMap["interpret"]; exists {
		b, ok := rawInterpret.(bool)
		if !ok {
			return nil, errors.New("interpret 必须是布尔值")
		}
		interpret = b
	}
	sourceKind := ""
	if rawSource, exists := copyMap["source"]; exists {
		srcStr, ok := rawSource.(string)
		if !ok || (srcStr != "block" && srcStr != "entity" && srcStr != "storage") {
			return nil, fmt.Errorf("nbt source 无效：%v", rawSource)
		}
		sourceKind = srcStr
	}
	var sep any = map[string]any{"text": ", "}
	if rawSep, hasSep := copyMap["separator"]; hasSep {
		resolvedSep, err := s.resolveTellrawValueDepth(rawSep, sender, source, recipient, depth+1, interpretDepth, budget)
		if err != nil {
			return nil, err
		}
		sep = resolvedSep
	}
	values, err := s.readTellrawNBTValues(copyMap, nbtPath, sourceKind, sender, source)
	if err != nil {
		return nil, err
	}
	delete(copyMap, "nbt")
	delete(copyMap, "interpret")
	delete(copyMap, "block")
	delete(copyMap, "entity")
	delete(copyMap, "storage")
	delete(copyMap, "source")
	delete(copyMap, "separator")
	if copyMap["type"] == "nbt" {
		delete(copyMap, "type")
	}
	const maxTellrawNBTValues = 64
	var parts []any
	for _, rawVal := range values {
		if len(parts) >= maxTellrawNBTValues {
			break
		}
		if interpret {
			if interpretDepth >= maxTellrawInterpretDepth {
				return nil, fmt.Errorf("nbt interpret 重入深度超过上限 %d", maxTellrawInterpretDepth)
			}
			if len(rawVal) > maxTellrawJSONBytes {
				continue
			}
			if budget != nil && budget.nodes >= maxTellrawNodes {
				break
			}
			var parsed any
			if err := json.Unmarshal([]byte(rawVal), &parsed); err != nil {
				continue
			}
			resolved, err := s.resolveTellrawValueDepth(parsed, sender, source, recipient, depth+1, interpretDepth+1, budget)
			if err != nil {
				if budget != nil && budget.nodes >= maxTellrawNodes {
					break
				}
				continue
			}
			if len(parts) > 0 {
				parts = append(parts, sep)
			}
			parts = append(parts, resolved)
			continue
		}
		if len(parts) > 0 {
			parts = append(parts, sep)
		}
		parts = append(parts, map[string]any{"text": sanitizeTellrawControlChars(rawVal)})
	}
	if existingExtra, ok := copyMap["extra"].([]any); ok && len(existingExtra) > 0 {
		parts = append(parts, existingExtra...)
	}
	copyMap["text"] = ""
	if len(parts) > 0 {
		copyMap["extra"] = parts
	} else {
		delete(copyMap, "extra")
	}
	return copyMap, nil
}

func (s *Server) readTellrawNBTValues(fields map[string]any, nbtPath, sourceKind string, sender *session, source commandSource) ([]string, error) {
	storageRaw, hasStorage := fields["storage"]
	entityRaw, hasEntity := fields["entity"]
	blockRaw, hasBlock := fields["block"]
	if sourceKind == "" {
		switch {
		case hasStorage:
			sourceKind = "storage"
		case hasEntity:
			sourceKind = "entity"
		case hasBlock:
			sourceKind = "block"
		default:
			return nil, errors.New("nbt 组件缺少 storage/entity/block 来源")
		}
	}
	switch sourceKind {
	case "storage":
		idRaw, ok := storageRaw.(string)
		if !ok || strings.TrimSpace(idRaw) == "" {
			return nil, errors.New("nbt.storage 必须是非空字符串")
		}
		id := normalizeDataStorageID(idRaw)
		s.dataStorageMu.RLock()
		root := s.dataStorage[id]
		var val any
		var exists bool
		var err error
		if root != nil {
			val, exists, err = storageGetPath(root, nbtPath)
			if exists && err == nil {
				val = cloneStorageValue(val)
			}
		}
		s.dataStorageMu.RUnlock()
		if err != nil || !exists {
			return nil, nil
		}
		if str, ok := val.(string); ok {
			return []string{str}, nil
		}
		return []string{formatStorageSNBT(val)}, nil
	case "entity":
		selRaw, ok := entityRaw.(string)
		if !ok || strings.TrimSpace(selRaw) == "" {
			return nil, errors.New("nbt.entity 必须是非空字符串")
		}
		entities, err := s.resolveCommandEntitiesFrom(sender, source, selRaw)
		if err != nil || len(entities) == 0 {
			return nil, nil
		}
		const maxTellrawEntityReads = 64
		if len(entities) > maxTellrawEntityReads {
			entities = entities[:maxTellrawEntityReads]
		}
		var out []string
		for _, ent := range entities {
			val, _, err := selectCommandData(commandEntityData(ent), nbtPath)
			if err != nil {
				continue
			}
			out = append(out, sanitizeTellrawControlChars(unquoteTellrawSNBTString(val)))
		}
		return out, nil
	case "block":
		coordRaw, ok := blockRaw.(string)
		if !ok || strings.TrimSpace(coordRaw) == "" {
			return nil, errors.New("nbt.block 必须是非空字符串")
		}
		parts := strings.Fields(coordRaw)
		if len(parts) != 3 {
			return nil, fmt.Errorf("nbt.block 坐标无效：%s", coordRaw)
		}
		x, y, z, err := commandBlockPositionFrom(source, parts[0], parts[1], parts[2])
		if err != nil {
			return nil, nil
		}
		w := s.worldFor(source.dim)
		if w == nil || !w.ChunkLoaded(x, z) {
			return nil, nil
		}
		entity, err := w.BlockEntityAt(x, y, z)
		if err != nil {
			return nil, nil
		}
		data := blockEntityData(entity)
		if blockName, ok := s.blockNameOf(w.BlockAtNoLoad(x, y, z)); ok && registry.IsSignName(blockName) {
			s.seedSignState(w, source.dim, [3]int{x, y, z})
			state := signEditTableFor(s).get(signEditKey{dim: source.dim, pos: [3]int{x, y, z}})
			data = signCommandData(entity, blockName, state)
		}
		val, _, err := selectCommandData(data, nbtPath)
		if err != nil {
			return nil, nil
		}
		return []string{sanitizeTellrawControlChars(unquoteTellrawSNBTString(val))}, nil
	default:
		return nil, fmt.Errorf("nbt source 无效：%s", sourceKind)
	}
}

func unquoteTellrawSNBTString(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
		if unquoted, err := strconv.Unquote(trimmed); err == nil {
			return unquoted
		}
	}
	return trimmed
}

// appendTellrawValue 把 JSON 文本组件编码为网络 NBT。
// root=true 时字符串可直接作为根 String Tag；嵌套字符串统一包装成
// Compound{"text":...}，便于组成 List<Compound>。
type tellrawEncodeBudget struct {
	nodes int
}

func (b *tellrawEncodeBudget) consume() error {
	b.nodes++
	if b.nodes > maxTellrawNodes {
		return fmt.Errorf("文本组件编码节点数超过上限 %d", maxTellrawNodes)
	}
	return nil
}

func checkTellrawEncodedSize(size int) error {
	if size > maxTellrawEncodedBytes {
		return fmt.Errorf("文本组件编码大小超过上限 %d 字节", maxTellrawEncodedBytes)
	}
	return nil
}

func appendTellrawValue(dst []byte, value any, root bool) ([]byte, error) {
	if dst == nil {
		if m, ok := value.(map[string]any); ok {
			dst = make([]byte, 0, 16+len(m)*32)
		} else {
			dst = make([]byte, 0, 64)
		}
	}
	var budget tellrawEncodeBudget
	return appendTellrawValueDepth(dst, value, root, 0, &budget)
}

func appendTellrawValueDepth(dst []byte, value any, root bool, depth int, budget *tellrawEncodeBudget) ([]byte, error) {
	if depth > maxTellrawDepth {
		return nil, fmt.Errorf("文本组件编码深度超过上限 %d", maxTellrawDepth)
	}
	if err := budget.consume(); err != nil {
		return nil, err
	}
	if err := checkTellrawEncodedSize(len(dst)); err != nil {
		return nil, err
	}
	switch typed := value.(type) {
	case string:
		if root {
			out := protocol.AppendNBTString(dst, typed)
			if err := checkTellrawEncodedSize(len(out)); err != nil {
				return nil, err
			}
			return out, nil
		}
		if depth+1 > maxTellrawDepth {
			return nil, fmt.Errorf("文本组件编码深度超过上限 %d", maxTellrawDepth)
		}
		if err := budget.consume(); err != nil {
			return nil, err
		}
		dst = append(dst, nbtTagCompound)
		dst = appendNBTFieldString(dst, "text", typed)
		dst = append(dst, 0)
		if err := checkTellrawEncodedSize(len(dst)); err != nil {
			return nil, err
		}
		return dst, nil
	case map[string]any:
		return appendTellrawCompoundDepth(dst, typed, depth+1, budget)
	case []any:
		if depth+1 > maxTellrawDepth {
			return nil, fmt.Errorf("文本组件编码深度超过上限 %d", maxTellrawDepth)
		}
		if err := budget.consume(); err != nil {
			return nil, err
		}
		dst = append(dst, nbtTagCompound)
		var err error
		dst, err = appendNBTComponentList(dst, "extra", typed, depth+2, budget)
		if err != nil {
			return nil, err
		}
		dst = append(dst, 0)
		if err := checkTellrawEncodedSize(len(dst)); err != nil {
			return nil, err
		}
		return dst, nil
	default:
		return nil, fmt.Errorf("不支持的文本组件类型 %T", value)
	}
}

func appendTellrawCompound(dst []byte, fields map[string]any) ([]byte, error) {
	if dst == nil {
		dst = make([]byte, 0, 16+len(fields)*32)
	}
	var budget tellrawEncodeBudget
	return appendTellrawCompoundDepth(dst, fields, 0, &budget)
}

func appendTellrawCompoundDepth(dst []byte, fields map[string]any, depth int, budget *tellrawEncodeBudget) ([]byte, error) {
	if depth > maxTellrawDepth {
		return nil, fmt.Errorf("文本组件编码深度超过上限 %d", maxTellrawDepth)
	}
	if err := budget.consume(); err != nil {
		return nil, err
	}
	dst = append(dst, nbtTagCompound)
	for key, value := range fields {
		switch key {
		case "text", "translate", "color", "fallback", "font", "insertion", "keybind", "selector", "nbt", "block", "entity", "storage":
			text, ok := value.(string)
			if !ok {
				return nil, fmt.Errorf("%s 必须是字符串", key)
			}
			dst = appendNBTFieldString(dst, key, text)
		case "source":
			srcName, ok := value.(string)
			if !ok {
				return nil, errors.New("source 必须是字符串")
			}
			switch srcName {
			case "block", "entity", "storage":
				dst = appendNBTFieldString(dst, "source", srcName)
			default:
				return nil, fmt.Errorf("未知文本组件 source %s", srcName)
			}
		case "type":
			typeName, ok := value.(string)
			if !ok {
				return nil, errors.New("type 必须是字符串")
			}
			switch typeName {
			case "text", "translatable", "keybind", "score", "selector", "nbt":
				dst = appendNBTFieldString(dst, "type", typeName)
			default:
				return nil, fmt.Errorf("未知文本组件 type %s", typeName)
			}
		case "shadow_color":
			argb, err := parseShadowColorARGB(value)
			if err != nil {
				return nil, err
			}
			dst = appendNBTFieldInt(dst, "shadow_color", argb)
		case "score":
			encoded, err := appendScoreComponent(value)
			if err != nil {
				return nil, err
			}
			if dst, err = appendNBTFieldRaw(dst, "score", encoded); err != nil {
				return nil, err
			}
		case "separator":
			encoded, err := appendTellrawValueDepth(nil, value, true, depth+1, budget)
			if err != nil {
				return nil, err
			}
			if dst, err = appendNBTFieldRaw(dst, "separator", encoded); err != nil {
				return nil, err
			}
		case "bold", "italic", "underlined", "strikethrough", "obfuscated", "interpret":
			flag, ok := value.(bool)
			if !ok {
				return nil, fmt.Errorf("%s 必须是布尔值", key)
			}
			byteValue := byte(0)
			if flag {
				byteValue = 1
			}
			dst = appendNBTFieldByte(dst, key, byteValue)
		case "extra":
			list, ok := value.([]any)
			if !ok {
				return nil, errors.New("extra 必须是数组")
			}
			var err error
			dst, err = appendNBTComponentList(dst, "extra", list, depth+1, budget)
			if err != nil {
				return nil, err
			}
		case "with":
			list, ok := value.([]any)
			if !ok {
				return nil, errors.New("with 必须是数组")
			}
			var err error
			dst, err = appendNBTComponentList(dst, "with", list, depth+1, budget)
			if err != nil {
				return nil, err
			}
		case "click_event", "clickEvent":
			encoded, err := appendClickEvent(value)
			if err != nil {
				return nil, err
			}
			if dst, err = appendNBTFieldRaw(dst, "click_event", encoded); err != nil {
				return nil, err
			}
		case "hover_event", "hoverEvent":
			encoded, err := appendHoverEvent(value, depth+1, budget)
			if err != nil {
				return nil, err
			}
			if dst, err = appendNBTFieldRaw(dst, "hover_event", encoded); err != nil {
				return nil, err
			}
		default:
			return nil, fmt.Errorf("暂不支持文本组件字段 %s", key)
		}
		if err := checkTellrawEncodedSize(len(dst)); err != nil {
			return nil, err
		}
	}
	dst = append(dst, 0) // TAG_End
	if err := checkTellrawEncodedSize(len(dst)); err != nil {
		return nil, err
	}
	return dst, nil
}

func appendNBTComponentList(dst []byte, name string, values []any, depth int, budget *tellrawEncodeBudget) ([]byte, error) {
	if depth > maxTellrawDepth {
		return nil, fmt.Errorf("文本组件编码深度超过上限 %d", maxTellrawDepth)
	}
	dst = append(dst, nbtTagList)
	dst = appendNBTName(dst, name)
	dst = append(dst, nbtTagCompound)
	dst = appendInt32(dst, int32(len(values)))
	var scratch []byte
	if len(values) > 0 {
		scratch = make([]byte, 0, 64)
	}
	for _, value := range values {
		element, err := appendTellrawValueDepth(scratch[:0], value, false, depth+1, budget)
		if err != nil {
			return nil, err
		}
		// NBT List 的元素类型由表头统一声明，元素负载不能再带 tag 字节。
		if len(element) == 0 || element[0] != nbtTagCompound {
			return nil, errors.New("列表元素必须是文本组件 Compound")
		}
		dst = append(dst, element[1:]...)
		scratch = element
		if err := checkTellrawEncodedSize(len(dst)); err != nil {
			return nil, err
		}
	}
	return dst, nil
}

// appendNBTFieldRaw 追加一个字段，payload 是已经编码好的 NBT tag（不含字段名）。
func appendNBTFieldRaw(dst []byte, name string, encoded []byte) ([]byte, error) {
	if len(encoded) == 0 {
		return nil, errors.New("空 NBT 字段")
	}
	dst = append(dst, encoded[0])
	dst = appendNBTName(dst, name)
	return append(dst, encoded[1:]...), nil
}

func appendNBTFieldInt(dst []byte, name string, value int32) []byte {
	dst = append(dst, nbtTagInt)
	dst = appendNBTName(dst, name)
	return appendInt32(dst, value)
}

// parseShadowColorARGB 解析 1.21.4+ 的 shadow_color：支持 ARGB 整数或
// [r, g, b, a] 0..1 浮点数组。
func parseShadowColorARGB(value any) (int32, error) {
	switch typed := value.(type) {
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) || typed != math.Trunc(typed) || typed < math.MinInt32 || typed > math.MaxUint32 {
			return 0, errors.New("shadow_color 整数超出范围")
		}
		return int32(int64(typed)), nil
	case []any:
		if len(typed) != 4 {
			return 0, errors.New("shadow_color 数组必须包含 4 个 [r,g,b,a] 分量")
		}
		var rgba [4]uint32
		for i, elem := range typed {
			f, ok := elem.(float64)
			if !ok || math.IsNaN(f) || math.IsInf(f, 0) || f < 0 || f > 1 {
				return 0, errors.New("shadow_color 数组分量必须是 0..1 浮点数")
			}
			rgba[i] = uint32(math.Round(f * 255))
		}
		return int32((rgba[3] << 24) | (rgba[0] << 16) | (rgba[1] << 8) | rgba[2]), nil
	default:
		return 0, errors.New("shadow_color 必须是整数或 4 元浮点数组")
	}
}

func appendScoreComponent(value any) ([]byte, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("score 必须是对象")
	}
	name, ok := fields["name"].(string)
	if !ok || name == "" {
		return nil, errors.New("score 缺少 name")
	}
	objective, ok := fields["objective"].(string)
	if !ok || objective == "" {
		return nil, errors.New("score 缺少 objective")
	}
	encoded := make([]byte, 1, 64)
	encoded[0] = nbtTagCompound
	encoded = appendNBTFieldString(encoded, "name", name)
	encoded = appendNBTFieldString(encoded, "objective", objective)
	for key := range fields {
		if key != "name" && key != "objective" {
			return nil, fmt.Errorf("score 不支持字段 %s", key)
		}
	}
	return append(encoded, 0), nil
}

// appendClickEvent 编码 1.21.11 Style.Serializer 的 click_event 子结构。
func appendClickEvent(value any) ([]byte, error) {
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("click_event 必须是对象")
	}
	action, ok := fields["action"].(string)
	if !ok || action == "" {
		return nil, errors.New("click_event 缺少 action")
	}
	encoded := make([]byte, 1, 64)
	encoded[0] = nbtTagCompound
	encoded = appendNBTFieldString(encoded, "action", action)
	field := ""
	switch action {
	case "open_url":
		field = "url"
	case "open_file":
		field = "path"
	case "run_command", "suggest_command":
		field = "command"
	case "copy_to_clipboard":
		field = "value"
	case "show_dialog":
		field = "dialog"
	case "change_page":
		page, ok := fields["page"].(float64)
		if !ok || page != float64(int32(page)) {
			return nil, errors.New("change_page 需要整数 page")
		}
		encoded = appendNBTFieldInt(encoded, "page", int32(page))
		for key := range fields {
			if key != "action" && key != "page" {
				return nil, fmt.Errorf("click_event.change_page 不支持字段 %s", key)
			}
		}
		return append(encoded, 0), nil
	case "custom":
		id, ok := fields["id"].(string)
		if !ok || id == "" {
			return nil, errors.New("click_event.custom 缺少 id")
		}
		encoded = appendNBTFieldString(encoded, "id", normalizeResourceLocation(id))
		if payload, exists := fields["payload"]; exists {
			payloadNBT, err := appendJSONNBT(nil, payload)
			if err != nil {
				return nil, fmt.Errorf("click_event.custom.payload：%w", err)
			}
			if encoded, err = appendNBTFieldRaw(encoded, "payload", payloadNBT); err != nil {
				return nil, err
			}
		}
		for key := range fields {
			if key != "action" && key != "id" && key != "payload" {
				return nil, fmt.Errorf("click_event.custom 不支持字段 %s", key)
			}
		}
		return append(encoded, 0), nil
	default:
		return nil, fmt.Errorf("未知 click_event action %s", action)
	}
	text, ok := fields[field].(string)
	if !ok || text == "" {
		return nil, fmt.Errorf("click_event.%s 需要字符串 %s", action, field)
	}
	encoded = appendNBTFieldString(encoded, field, text)
	for key := range fields {
		if key != "action" && key != field {
			return nil, fmt.Errorf("click_event.%s 不支持字段 %s", action, key)
		}
	}
	return append(encoded, 0), nil
}

// appendHoverEvent 编码 hover_event。show_text 的 value 是嵌套组件；
// show_item 支持 id/count，其余字段明确拒绝。
func appendHoverEvent(value any, depth int, budget *tellrawEncodeBudget) ([]byte, error) {
	if depth > maxTellrawDepth {
		return nil, fmt.Errorf("文本组件编码深度超过上限 %d", maxTellrawDepth)
	}
	if err := budget.consume(); err != nil {
		return nil, err
	}
	fields, ok := value.(map[string]any)
	if !ok {
		return nil, errors.New("hover_event 必须是对象")
	}
	action, ok := fields["action"].(string)
	if !ok || action == "" {
		return nil, errors.New("hover_event 缺少 action")
	}
	encoded := make([]byte, 1, 64)
	encoded[0] = nbtTagCompound
	encoded = appendNBTFieldString(encoded, "action", action)
	switch action {
	case "show_text":
		component, exists := fields["value"]
		if !exists {
			return nil, errors.New("hover_event.show_text 缺少 value")
		}
		nested, err := appendTellrawValueDepth(nil, component, true, depth+1, budget)
		if err != nil {
			return nil, err
		}
		if encoded, err = appendNBTFieldRaw(encoded, "value", nested); err != nil {
			return nil, err
		}
		for key := range fields {
			if key != "action" && key != "value" {
				return nil, fmt.Errorf("hover_event.show_text 不支持字段 %s", key)
			}
		}
	case "show_entity":
		id, ok := fields["id"].(string)
		if !ok || id == "" {
			return nil, errors.New("hover_event.show_entity 缺少 id（实体类型）")
		}
		uuid, ok := fields["uuid"].(string)
		if !ok || uuid == "" {
			return nil, errors.New("hover_event.show_entity 缺少 uuid")
		}
		uuidValues, err := parseUUIDIntArray(uuid)
		if err != nil {
			return nil, fmt.Errorf("hover_event.show_entity.uuid：%w", err)
		}
		encoded = appendNBTFieldString(encoded, "id", normalizeResourceLocation(id))
		encoded = appendNBTFieldIntArray(encoded, "uuid", uuidValues)
		if component, exists := fields["name"]; exists {
			nested, err := appendTellrawValueDepth(nil, component, true, depth+1, budget)
			if err != nil {
				return nil, err
			}
			if encoded, err = appendNBTFieldRaw(encoded, "name", nested); err != nil {
				return nil, err
			}
		}
		for key := range fields {
			if key != "action" && key != "id" && key != "uuid" && key != "name" {
				return nil, fmt.Errorf("hover_event.show_entity 不支持字段 %s", key)
			}
		}
	case "show_item":
		id, ok := fields["id"].(string)
		if !ok || id == "" {
			return nil, errors.New("hover_event.show_item 缺少 id")
		}
		encoded = appendNBTFieldString(encoded, "id", id)
		if raw, exists := fields["count"]; exists {
			count, ok := raw.(float64)
			if !ok || count != float64(int32(count)) {
				return nil, errors.New("hover_event.show_item.count 必须是整数")
			}
			encoded = appendNBTFieldInt(encoded, "count", int32(count))
		}
		if rawComp, exists := fields["components"]; exists {
			compMap, ok := rawComp.(map[string]any)
			if !ok {
				return nil, errors.New("hover_event.show_item.components 必须是对象")
			}
			compNBT, err := appendJSONNBT(nil, compMap)
			if err != nil {
				return nil, fmt.Errorf("hover_event.show_item.components：%w", err)
			}
			if encoded, err = appendNBTFieldRaw(encoded, "components", compNBT); err != nil {
				return nil, err
			}
		}
		for key := range fields {
			if key != "action" && key != "id" && key != "count" && key != "components" {
				return nil, fmt.Errorf("hover_event.show_item 不支持字段 %s", key)
			}
		}
	default:
		return nil, fmt.Errorf("hover_event action %s 暂不支持", action)
	}
	encoded = append(encoded, 0)
	if err := checkTellrawEncodedSize(len(encoded)); err != nil {
		return nil, err
	}
	return encoded, nil
}

func normalizeResourceLocation(value string) string {
	value = strings.TrimSpace(value)
	if value != "" && !strings.Contains(value, ":") {
		return "minecraft:" + value
	}
	return value
}

func r1505HexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	default:
		return 0, false
	}
}

func parseUUIDIntArray(value string) ([4]int32, error) {
	s := strings.TrimSpace(value)
	var result [4]int32
	var raw [16]byte
	n := 0
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '-' {
			continue
		}
		if n >= 32 {
			return result, errors.New("UUID 必须是 32 个十六进制字符（可含连字符）")
		}
		v, ok := r1505HexVal(c)
		if !ok {
			return result, errors.New("UUID 含非十六进制字符")
		}
		if n&1 == 0 {
			raw[n>>1] = v << 4
		} else {
			raw[n>>1] |= v
		}
		n++
	}
	if n != 32 {
		return result, errors.New("UUID 必须是 32 个十六进制字符（可含连字符）")
	}
	for i := 0; i < 4; i++ {
		result[i] = int32(binary.BigEndian.Uint32(raw[i*4 : i*4+4]))
	}
	return result, nil
}

func appendNBTFieldIntArray(dst []byte, name string, values [4]int32) []byte {
	dst = append(dst, nbtTagIntArray)
	dst = appendNBTName(dst, name)
	dst = appendInt32(dst, int32(len(values)))
	for _, value := range values {
		dst = appendInt32(dst, value)
	}
	return dst
}

const (
	maxJSONNBTDepth = 32
	maxJSONNBTNodes = 4096
	maxJSONNBTBytes = 256 * 1024
)

type jsonNBTBudget struct {
	nodes int
	bytes int
}

func (b *jsonNBTBudget) consumeNode() error {
	b.nodes++
	if b.nodes > maxJSONNBTNodes {
		return fmt.Errorf("payload 节点数超过上限 %d", maxJSONNBTNodes)
	}
	return nil
}

func (b *jsonNBTBudget) consumeBytes(n int) error {
	b.bytes += n
	if b.bytes > maxJSONNBTBytes {
		return fmt.Errorf("payload NBT 大小超过上限 %d 字节", maxJSONNBTBytes)
	}
	return nil
}

// appendJSONNBT 把 JSON 值转换为 NBT tag；用于 click_event.custom 的
// payload（官方字段是 CompoundTag）。支持对象/列表/字符串/布尔/数字，
// 对象键排序保证确定性，并强制限制嵌套深度、节点总数与编码字节数。
func appendJSONNBT(dst []byte, value any) ([]byte, error) {
	budget := &jsonNBTBudget{}
	return appendJSONNBTDepth(dst, value, 0, budget)
}

func appendJSONNBTDepth(dst []byte, value any, depth int, budget *jsonNBTBudget) ([]byte, error) {
	if depth > maxJSONNBTDepth {
		return nil, fmt.Errorf("payload 嵌套深度超过上限 %d", maxJSONNBTDepth)
	}
	if err := budget.consumeNode(); err != nil {
		return nil, err
	}
	switch typed := value.(type) {
	case string:
		encodedLen := len(typed)
		if encodedLen > 0xFFFF {
			encodedLen = 0xFFFF
		}
		if err := budget.consumeBytes(1 + 2 + encodedLen); err != nil {
			return nil, err
		}
		return appendNBTStringPayload(append(dst, nbtTagString), typed), nil
	case bool:
		if err := budget.consumeBytes(2); err != nil {
			return nil, err
		}
		b := byte(0)
		if typed {
			b = 1
		}
		return append(dst, nbtTagByte, b), nil
	case float64:
		if math.IsNaN(typed) || math.IsInf(typed, 0) {
			return nil, fmt.Errorf("payload 包含非法浮点数")
		}
		if typed == math.Trunc(typed) && typed >= math.MinInt32 && typed <= math.MaxInt32 {
			if err := budget.consumeBytes(5); err != nil {
				return nil, err
			}
			return appendInt32(append(dst, nbtTagInt), int32(typed)), nil
		}
		if err := budget.consumeBytes(9); err != nil {
			return nil, err
		}
		return protocol.AppendFloat64(append(dst, nbtTagDouble), typed), nil
	case map[string]any:
		if len(typed) > maxJSONNBTNodes-budget.nodes {
			return nil, fmt.Errorf("payload 节点数超过上限 %d", maxJSONNBTNodes)
		}
		if err := budget.consumeBytes(2); err != nil {
			return nil, err
		}
		dst = append(dst, nbtTagCompound)
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		var childBuf []byte
		if len(keys) > 0 {
			childBuf = make([]byte, 0, 32)
		}
		for _, key := range keys {
			keyLen := len(key)
			if keyLen > 0xFFFF {
				keyLen = 0xFFFF
			}
			if err := budget.consumeBytes(2 + keyLen); err != nil {
				return nil, err
			}
			child, err := appendJSONNBTDepth(childBuf[:0], typed[key], depth+1, budget)
			if err != nil {
				return nil, err
			}
			childBuf = child
			dst = append(dst, child[0])
			dst = appendNBTName(dst, key)
			dst = append(dst, child[1:]...)
		}
		return append(dst, 0), nil
	case []any:
		if len(typed) > maxJSONNBTNodes-budget.nodes {
			return nil, fmt.Errorf("payload 节点数超过上限 %d", maxJSONNBTNodes)
		}
		if err := budget.consumeBytes(6); err != nil {
			return nil, err
		}
		tagOffset := len(dst) + 1
		dst = append(dst, nbtTagList, 0)
		dst = appendInt32(dst, int32(len(typed)))
		if len(typed) == 0 {
			return dst, nil
		}
		tag := byte(0)
		var elemBuf [64]byte
		scratch := elemBuf[:0]
		for i, element := range typed {
			child, err := appendJSONNBTDepth(scratch[:0], element, depth+1, budget)
			if err != nil {
				return nil, err
			}
			if i == 0 {
				tag = child[0]
				dst[tagOffset] = tag
			} else if child[0] != tag {
				return nil, errors.New("payload 列表元素必须是相同 NBT 类型")
			}
			dst = append(dst, child[1:]...)
			scratch = child
		}
		return dst, nil
	default:
		return nil, errors.New("payload 只支持字符串/布尔/数字/对象/列表")
	}
}

func appendNBTFieldString(dst []byte, name, value string) []byte {
	dst = append(dst, nbtTagString)
	dst = appendNBTName(dst, name)
	return appendNBTStringPayload(dst, sanitizeTellrawControlChars(value))
}

func appendNBTFieldByte(dst []byte, name string, value byte) []byte {
	dst = append(dst, nbtTagByte)
	dst = appendNBTName(dst, name)
	return append(dst, value)
}

func appendNBTName(dst []byte, name string) []byte {
	if len(name) > 0xFFFF {
		name = name[:0xFFFF]
	}
	dst = append(dst, byte(len(name)>>8), byte(len(name)))
	return append(dst, name...)
}

func appendNBTStringPayload(dst []byte, value string) []byte {
	if len(value) > 0xFFFF {
		value = value[:0xFFFF]
	}
	dst = append(dst, byte(len(value)>>8), byte(len(value)))
	return append(dst, value...)
}

func appendInt32(dst []byte, value int32) []byte {
	return append(dst, byte(value>>24), byte(value>>16), byte(value>>8), byte(value))
}
