//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// 数据包谓词：从 <world>/datapacks/<pack>/data/<namespace>/predicate/**/*.json
// 读取，供 `/execute if predicate <id>` 使用。谓词 JSON 采用原版战利品条件
// 形状（condition 字段 + 参数）；gmcs 支持常用的 inverted、any_of、all_of、
// random_chance、entity_properties、location_check、block_match 以及直接
// 实体/方块谓词对象，其余条件保守地返回不匹配。

func (s *Server) ensurePredicatesLoaded() error {
	s.predicateMu.Lock()
	loaded, loadErr := s.predicatesLoaded, s.predicateLoadErr
	s.predicateMu.Unlock()
	if loaded {
		return loadErr
	}
	preds, err := readPredicateDatapack(s.config.WorldDir)
	s.predicateMu.Lock()
	s.predicatesLoaded = true
	s.predicateLoadErr = err
	if err == nil {
		s.predicates = preds
	}
	s.predicateMu.Unlock()
	return err
}

func readPredicateDatapack(root string) (map[string]json.RawMessage, error) {
	preds := make(map[string]json.RawMessage)
	datapacksDir := filepath.Join(root, "datapacks")
	packs, err := os.ReadDir(datapacksDir)
	if err != nil {
		if os.IsNotExist(err) {
			return preds, nil
		}
		return nil, err
	}
	for _, pack := range packs {
		if !pack.IsDir() {
			continue
		}
		dataDir := filepath.Join(datapacksDir, pack.Name(), "data")
		namespaces, err := os.ReadDir(dataDir)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return nil, err
		}
		for _, namespace := range namespaces {
			if !namespace.IsDir() {
				continue
			}
			predicateDir := filepath.Join(dataDir, namespace.Name(), "predicate")
			err := filepath.WalkDir(predicateDir, func(path string, entry fs.DirEntry, walkErr error) error {
				if walkErr != nil {
					if path == predicateDir && os.IsNotExist(walkErr) {
						return nil
					}
					return walkErr
				}
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					return nil
				}
				data, err := os.ReadFile(path)
				if err != nil {
					return err
				}
				if !json.Valid(data) {
					return fmt.Errorf("解析谓词 %s: JSON 无效", path)
				}
				rel, err := filepath.Rel(predicateDir, path)
				if err != nil {
					return err
				}
				id := strings.ToLower(namespace.Name() + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json"))
				preds[id] = append(json.RawMessage(nil), data...)
				return nil
			})
			if err != nil {
				return nil, err
			}
		}
	}
	return preds, nil
}

func (s *Server) predicateJSON(id string) (json.RawMessage, bool) {
	if err := s.ensurePredicatesLoaded(); err != nil {
		return nil, false
	}
	key := normalizeFunctionID(id)
	s.predicateMu.Lock()
	raw, ok := s.predicates[key]
	s.predicateMu.Unlock()
	if !ok {
		return nil, false
	}
	return append(json.RawMessage(nil), raw...), true
}

// evaluateExecutePredicate 在命令来源上求值一个数据包谓词。
func (s *Server) evaluateExecutePredicate(actor *session, source commandSource, id string) (bool, error) {
	raw, ok := s.predicateJSON(id)
	if !ok {
		return false, fmt.Errorf("未知谓词：%s", id)
	}
	return s.evaluatePredicateJSON(raw, actor, source)
}

func (s *Server) evaluatePredicateJSON(raw json.RawMessage, actor *session, source commandSource) (bool, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true, nil
	}
	switch trimmed[0] {
	case '"', '[':
		// 兼容直接实体类型/列表谓词。
		entity, _ := s.executeCurrentEntity(executeContext{source: source, actor: actor}, actor)
		return advancementEntityPredicateMatches(trimmed, predicateEntityName(entity)), nil
	case '{':
		var object map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &object); err != nil {
			return false, fmt.Errorf("谓词 JSON 无效：%w", err)
		}
		conditionRaw, hasCondition := object["condition"]
		if !hasCondition {
			conditionRaw, hasCondition = object["type"]
		}
		if !hasCondition {
			// 直接实体谓词对象（type/tag）。
			entity, _ := s.executeCurrentEntity(executeContext{source: source, actor: actor}, actor)
			return advancementEntityPredicateMatches(trimmed, predicateEntityName(entity)), nil
		}
		var condition string
		if err := json.Unmarshal(conditionRaw, &condition); err != nil {
			return false, fmt.Errorf("谓词 condition 必须是字符串")
		}
		condition = normalizeFunctionID(condition)
		switch condition {
		case "minecraft:inverted":
			term, ok := object["term"]
			if !ok {
				return false, nil
			}
			matched, err := s.evaluatePredicateJSON(term, actor, source)
			return !matched, err
		case "minecraft:any_of":
			terms, err := predicateTerms(object)
			if err != nil {
				return false, err
			}
			for _, term := range terms {
				matched, err := s.evaluatePredicateJSON(term, actor, source)
				if err != nil {
					return false, err
				}
				if matched {
					return true, nil
				}
			}
			return false, nil
		case "minecraft:all_of":
			terms, err := predicateTerms(object)
			if err != nil {
				return false, err
			}
			for _, term := range terms {
				matched, err := s.evaluatePredicateJSON(term, actor, source)
				if err != nil {
					return false, err
				}
				if !matched {
					return false, nil
				}
			}
			return true, nil
		case "minecraft:random_chance":
			var chance float64
			if v, ok := object["chance"]; !ok || json.Unmarshal(v, &chance) != nil {
				return false, nil
			}
			if chance <= 0 {
				return false, nil
			}
			if chance >= 1 {
				return true, nil
			}
			return float64(s.nextRandom()%1_000_000)/1_000_000 < chance, nil
		case "minecraft:entity_properties":
			entity, _ := s.executeCurrentEntity(executeContext{source: source, actor: actor}, actor)
			predicate, ok := object["predicate"]
			if !ok {
				return true, nil
			}
			return advancementEntityPredicateMatches(predicate, predicateEntityName(entity)), nil
		case "minecraft:location_check":
			predicate, ok := object["predicate"]
			if !ok {
				return true, nil
			}
			return s.predicateLocationMatches(predicate, source), nil
		case "minecraft:block_match":
			var blockName string
			if v, ok := object["block"]; !ok || json.Unmarshal(v, &blockName) != nil {
				return false, nil
			}
			w := s.worldFor(source.dim)
			if w == nil {
				return false, nil
			}
			state := w.BlockAt(int(source.x), int(source.y), int(source.z))
			name, _ := s.blockNameOf(state)
			return advancementBlockPredicateMatches(mustJSON(blockName), name), nil
		default:
			return false, nil
		}
	}
	return false, nil
}

func predicateEntityName(entity commandEntity) string {
	if entity.typeName != "" {
		return entity.typeName
	}
	return entity.name
}

func predicateTerms(object map[string]json.RawMessage) ([]json.RawMessage, error) {
	raw, ok := object["terms"]
	if !ok {
		return nil, nil
	}
	var terms []json.RawMessage
	if err := json.Unmarshal(raw, &terms); err != nil {
		return nil, fmt.Errorf("谓词 terms 必须是数组")
	}
	return terms, nil
}

func (s *Server) predicateLocationMatches(raw json.RawMessage, source commandSource) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false
	}
	w := s.worldFor(source.dim)
	for key, value := range fields {
		switch key {
		case "position":
			if !advancementPositionPredicateMatches(value, source.x, source.y, source.z) {
				return false
			}
		case "dimension":
			var dim string
			if err := json.Unmarshal(value, &dim); err != nil || dimensionName(source.dim) != normalizeFunctionID(dim) {
				return false
			}
		case "block":
			if w == nil {
				return false
			}
			state := w.BlockAt(int(source.x), int(source.y), int(source.z))
			blockName, _ := s.blockNameOf(state)
			if !advancementBlockPredicateMatches(value, blockName) {
				return false
			}
		case "biome":
			w := s.worldFor(source.dim)
			if w == nil {
				return false
			}
			biome, ok := w.BiomeAt(int(source.x), int(source.z))
			if !ok {
				return false
			}
			if name, ok := biomeNameByID(int32(biome)); ok {
				var want string
				if err := json.Unmarshal(value, &want); err == nil {
					if strings.HasPrefix(want, "#") {
						return false
					}
					if normalizeFunctionID(want) != name {
						return false
					}
				} else if !advancementBlockPredicateMatches(value, name) {
					return false
				}
			}
		default:
			return false
		}
	}
	return true
}

func mustJSON(value string) json.RawMessage {
	encoded, _ := json.Marshal(value)
	return encoded
}

// executeFunctionCondition 执行 `/execute if function <id>` 的目标函数并
// 返回其是否产生可观察成功结果。gmcs 命令处理函数没有统一返回值，这里以
// “函数存在、非空且至少执行了一条命令行”作为成功；缺失/宏函数缺参数按
// 原版条件不成立处理（返回 false 而非报错）。
func (s *Server) executeFunctionCondition(executor, actor *session, source commandSource, target string) (bool, error) {
	if err := s.ensureFunctionsLoaded(); err != nil {
		return false, err
	}
	rawTarget, macroArgs, hasMacroArgs, err := parseFunctionMacroCall(strings.TrimSpace(target))
	if err != nil {
		return false, err
	}
	if rawTarget == "" {
		return false, nil
	}
	var lines []string
	var ok bool
	if strings.HasPrefix(rawTarget, "#") {
		if hasMacroArgs {
			return false, nil
		}
		lines, ok = s.functionTagLines(strings.TrimPrefix(rawTarget, "#"))
	} else {
		lines, ok = s.functionLines(rawTarget)
		if ok && isMacroFunction(lines) {
			expanded := make([]string, 0, len(lines))
			for _, line := range lines {
				line = strings.TrimSpace(line)
				if !strings.HasPrefix(line, "$") {
					continue
				}
				expandedLine, expandErr := expandFunctionMacroLine(line, macroArgs)
				if expandErr != nil {
					return false, nil
				}
				if expandedLine = strings.TrimSpace(expandedLine); expandedLine != "" {
					expanded = append(expanded, expandedLine)
				}
			}
			lines = expanded
		}
	}
	if !ok || len(lines) == 0 {
		return false, nil
	}
	player := actor
	if player == nil {
		player = executor
	}
	if player == nil {
		return false, nil
	}
	execution := newFunctionExecution(s.rules.maxCommandChainLengthLimit())
	for _, line := range lines {
		if !execution.allow(player) {
			break
		}
		s.executeFunctionLine(executor, player, source, line, 1, execution)
	}
	return true, nil
}
