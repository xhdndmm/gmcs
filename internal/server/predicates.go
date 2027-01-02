//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"strconv"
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

const (
	maxPredicateEvalDepth = 32
	maxPredicateEvalNodes = 1024
)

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
	var budget datapackReadBudget
	for _, pack := range packs {
		if !pack.IsDir() || pack.Type()&fs.ModeSymlink != 0 {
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
			if !namespace.IsDir() || namespace.Type()&fs.ModeSymlink != 0 {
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
				if entry.Type()&fs.ModeSymlink != 0 {
					return nil
				}
				if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
					return nil
				}
				data, err := readDatapackFileLimited(path, &budget)
				if err != nil {
					return err
				}
				if err := ValidateStrictJSON(data); err != nil {
					return fmt.Errorf("解析谓词 %s: JSON 无效", path)
				}
				rel, err := filepath.Rel(predicateDir, path)
				if err != nil {
					return err
				}
				id := strings.ToLower(namespace.Name() + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json"))
				preds[id] = data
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
	return raw, true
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
	budget := maxPredicateEvalNodes
	return s.evaluatePredicateJSONDepth(raw, actor, source, 0, &budget)
}

func (s *Server) evaluatePredicateJSONDepth(raw json.RawMessage, actor *session, source commandSource, depth int, budget *int) (bool, error) {
	if depth > maxPredicateEvalDepth {
		return false, fmt.Errorf("谓词嵌套深度超过限制（%d）", maxPredicateEvalDepth)
	}
	if budget != nil {
		*budget--
		if *budget < 0 {
			return false, fmt.Errorf("谓词求值节点超过限制（%d）", maxPredicateEvalNodes)
		}
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || (len(trimmed) == 4 && string(trimmed) == "null") {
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
		condition, ok := r1609ParseSimpleJSONString(conditionRaw)
		if !ok {
			if err := json.Unmarshal(conditionRaw, &condition); err != nil {
				return false, fmt.Errorf("谓词 condition 必须是字符串")
			}
		}
		condition = normalizeFunctionID(condition)
		switch condition {
		case "minecraft:inverted":
			term, ok := object["term"]
			if !ok {
				return false, nil
			}
			matched, err := s.evaluatePredicateJSONDepth(term, actor, source, depth+1, budget)
			return !matched, err
		case "minecraft:any_of":
			terms, err := predicateTerms(object)
			if err != nil {
				return false, err
			}
			for _, term := range terms {
				matched, err := s.evaluatePredicateJSONDepth(term, actor, source, depth+1, budget)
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
				matched, err := s.evaluatePredicateJSONDepth(term, actor, source, depth+1, budget)
				if err != nil {
					return false, err
				}
				if !matched {
					return false, nil
				}
			}
			return true, nil
		case "minecraft:random_chance":
			v, ok := object["chance"]
			if !ok {
				return false, nil
			}
			chance, ok := predicateJSONNumber(v)
			if !ok {
				if json.Unmarshal(v, &chance) != nil {
					return false, nil
				}
			}
			if !finiteFloat64(chance) || chance <= 0 {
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
			return s.predicateEntityPropertiesMatches(predicate, entity), nil
		case "minecraft:location_check":
			predicate, ok := object["predicate"]
			if !ok {
				return true, nil
			}
			return s.predicateLocationMatches(predicate, source), nil
		case "minecraft:block_match":
			v, ok := object["block"]
			if !ok {
				return false, nil
			}
			blockName, ok := r1609ParseSimpleJSONString(v)
			if !ok && json.Unmarshal(v, &blockName) != nil {
				return false, nil
			}
			w := s.worldFor(source.dim)
			if w == nil {
				return false, nil
			}
			state, loaded := w.BlockAtLoaded(int(math.Floor(source.x)), int(math.Floor(source.y)), int(math.Floor(source.z)))
			if !loaded {
				return false, nil
			}
			name, _ := s.blockNameOf(state)
			return advancementBlockIDMatches(blockName, name), nil
		case "minecraft:value_check":
			valueRaw, ok := object["value"]
			if !ok {
				return false, nil
			}
			value, ok := s.predicateNumberProvider(valueRaw)
			if !ok {
				return false, nil
			}
			rangeRaw, ok := object["range"]
			if !ok {
				return false, nil
			}
			return predicateNumberRangeContains(rangeRaw, value), nil
		case "minecraft:time_check":
			valueRaw, ok := object["value"]
			if !ok {
				return false, nil
			}
			time := s.worldAge.Load() % 24000
			var period int64
			if periodRaw, ok := object["period"]; ok {
				if json.Unmarshal(periodRaw, &period) != nil || period <= 0 {
					return false, nil
				}
				time %= period
			}
			return predicateNumberRangeContains(valueRaw, float64(time)), nil
		case "minecraft:weather_check":
			if raw, ok := object["raining"]; ok {
				want, boolOK := r1609ParseJSONBool(raw)
				if !boolOK {
					return false, nil
				}
				if s.isRaining() != want {
					return false, nil
				}
			}
			if raw, ok := object["thundering"]; ok {
				want, boolOK := r1609ParseJSONBool(raw)
				if !boolOK {
					return false, nil
				}
				if s.isThundering() != want {
					return false, nil
				}
			}
			return true, nil
		case "minecraft:entity_scores":
			entity, _ := s.executeCurrentEntity(executeContext{source: source, actor: actor}, actor)
			scoresRaw, ok := object["scores"]
			if !ok {
				return false, nil
			}
			return s.predicateEntityScoresMatch(entity, scoresRaw), nil
		case "minecraft:has_nbt":
			entity, _ := s.executeCurrentEntity(executeContext{source: source, actor: actor}, actor)
			return s.predicateHasNBT(entity, object), nil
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
			dim, ok := r1609ParseSimpleJSONString(value)
			if !ok && json.Unmarshal(value, &dim) != nil {
				return false
			}
			if dimensionName(source.dim) != normalizeFunctionID(dim) {
				return false
			}
		case "block":
			if w == nil {
				return false
			}
			state, loaded := w.BlockAtLoaded(int(math.Floor(source.x)), int(math.Floor(source.y)), int(math.Floor(source.z)))
			if !loaded {
				return false
			}
			blockName, _ := s.blockNameOf(state)
			if !advancementBlockPredicateMatches(value, blockName) {
				return false
			}
		case "biome":
			if w == nil {
				return false
			}
			bx, bz := int(math.Floor(source.x)), int(math.Floor(source.z))
			if !w.ChunkLoaded(bx, bz) {
				return false
			}
			biome, ok := w.BiomeAt(bx, bz)
			if !ok {
				return false
			}
			if name, ok := biomeNameByID(int32(biome)); ok {
				want, strOK := r1609ParseSimpleJSONString(value)
				if !strOK {
					if err := json.Unmarshal(value, &want); err == nil {
						strOK = true
					}
				}
				if strOK {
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
	depth := source.funcDepth
	if depth >= maxFunctionRecursionDepth {
		return false, nil
	}
	execution := source.funcExec
	if execution == nil {
		execution = newFunctionExecution(s.rules.maxCommandChainLengthLimit())
	}
	lineSource := source
	lineSource.funcDepth = depth + 1
	lineSource.funcExec = execution
	for _, line := range lines {
		if !execution.allow(player) {
			break
		}
		s.executeFunctionLine(executor, player, lineSource, line, depth+1, execution)
	}
	return true, nil
}

// predicateNumberRangeContains 判断数值是否落在原版 NumberRange 形状中：
// 直接数值为精确匹配，{min,max} 为闭区间。
func predicateNumberRangeContains(raw json.RawMessage, value float64) bool {
	if !finiteFloat64(value) {
		return false
	}
	if number, ok := predicateJSONNumber(raw); ok {
		return value == number
	}
	var bounds struct {
		Min *float64 `json:"min"`
		Max *float64 `json:"max"`
	}
	if err := json.Unmarshal(raw, &bounds); err != nil {
		return false
	}
	if bounds.Min == nil && bounds.Max == nil {
		return false
	}
	if bounds.Min != nil && (!finiteFloat64(*bounds.Min) || value < *bounds.Min) {
		return false
	}
	if bounds.Max != nil && (!finiteFloat64(*bounds.Max) || value > *bounds.Max) {
		return false
	}
	return true
}

func predicateJSONNumber(raw json.RawMessage) (float64, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return 0, false
	}
	switch trimmed[0] {
	case 't':
		if len(trimmed) == 4 && string(trimmed) == "true" {
			return 1, true
		}
		return 0, false
	case 'f':
		if len(trimmed) == 5 && string(trimmed) == "false" {
			return 0, true
		}
		return 0, false
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		if parsed, ok := r1609ParseSimpleIntFloat(trimmed); ok {
			return parsed, true
		}
		if isStrictJSONNumber(trimmed) {
			parsed, err := strconv.ParseFloat(string(trimmed), 64)
			if err != nil || math.IsNaN(parsed) || math.IsInf(parsed, 0) {
				return 0, false
			}
			return parsed, true
		}
		return 0, false
	default:
		return 0, false
	}
}

func isStrictJSONNumber(b []byte) bool {
	i := 0
	if i < len(b) && b[i] == '-' {
		i++
	}
	if i >= len(b) {
		return false
	}
	if b[i] == '0' {
		i++
	} else if b[i] >= '1' && b[i] <= '9' {
		i++
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	} else {
		return false
	}
	if i < len(b) && b[i] == '.' {
		i++
		if i >= len(b) || b[i] < '0' || b[i] > '9' {
			return false
		}
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	}
	if i < len(b) && (b[i] == 'e' || b[i] == 'E') {
		i++
		if i < len(b) && (b[i] == '+' || b[i] == '-') {
			i++
		}
		if i >= len(b) || b[i] < '0' || b[i] > '9' {
			return false
		}
		for i < len(b) && b[i] >= '0' && b[i] <= '9' {
			i++
		}
	}
	return i == len(b)
}

// predicateNumberProvider 求值原版 NumberProvider：常数、uniform、binomial。
func (s *Server) predicateNumberProvider(raw json.RawMessage) (float64, bool) {
	if number, ok := predicateJSONNumber(raw); ok {
		return number, true
	}
	var provider struct {
		Type  string   `json:"type"`
		Value *float64 `json:"value"`
		Min   *float64 `json:"min"`
		Max   *float64 `json:"max"`
		N     *float64 `json:"n"`
		P     *float64 `json:"p"`
	}
	if err := json.Unmarshal(raw, &provider); err != nil {
		return 0, false
	}
	switch normalizeFunctionID(provider.Type) {
	case "minecraft:constant":
		if provider.Value == nil || !finiteFloat64(*provider.Value) {
			return 0, false
		}
		return *provider.Value, true
	case "minecraft:uniform":
		if provider.Min == nil || provider.Max == nil || !finiteFloat64(*provider.Min) || !finiteFloat64(*provider.Max) || *provider.Max < *provider.Min {
			return 0, false
		}
		if *provider.Max == *provider.Min {
			return *provider.Min, true
		}
		span := *provider.Max - *provider.Min
		if !finiteFloat64(span) {
			return 0, false
		}
		ratio := float64(s.nextRandom()%1_000_000) / 1_000_000
		val := *provider.Min + ratio*span
		if !finiteFloat64(val) {
			return 0, false
		}
		return val, true
	case "minecraft:binomial":
		if provider.N == nil || provider.P == nil || !finiteFloat64(*provider.N) || !finiteFloat64(*provider.P) || *provider.N < 0 || *provider.P < 0 || *provider.P > 1 {
			return 0, false
		}
		n := int(math.Floor(*provider.N + 0.5))
		if n < 0 || n > 100000 {
			return 0, false
		}
		total := 0
		for i := 0; i < n; i++ {
			if float64(s.nextRandom()%1_000_000)/1_000_000 < *provider.P {
				total++
			}
		}
		return float64(total), true
	}
	return 0, false
}

// predicateEntityPropertiesMatches 在 execute 命令来源的当前实体上求值
// entity_properties 谓词；支持 type、tag 与 nbt（其余字段保守返回不匹配）。
func (s *Server) predicateEntityPropertiesMatches(raw json.RawMessage, entity commandEntity) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false
	}
	for key, value := range fields {
		switch key {
		case "type":
			typeName, ok := r1609ParseSimpleJSONString(value)
			if !ok && json.Unmarshal(value, &typeName) != nil {
				return false
			}
			if !advancementEntityTypeMatches(typeName, predicateEntityName(entity)) {
				return false
			}
		case "tag":
			tag, ok := r1609ParseSimpleJSONString(value)
			if !ok && json.Unmarshal(value, &tag) != nil {
				return false
			}
			if !advancementEntityTagMatches(tag, predicateEntityName(entity)) {
				return false
			}
		case "nbt":
			expected, ok := predicateNBTExpression(value)
			if !ok {
				return false
			}
			data := commandEntityData(entity)
			filter, err := parseCommandNBTFilter(expected)
			if err != nil || !commandNBTMatches(data, filter) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

func (s *Server) predicateEntityScoresMatch(entity commandEntity, raw json.RawMessage) bool {
	var scores map[string]json.RawMessage
	if err := json.Unmarshal(raw, &scores); err != nil {
		return false
	}
	holder := entity.name
	if holder == "" {
		return false
	}
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	for objective, rangeRaw := range scores {
		score, ok := s.scores[objective][holder]
		if !ok {
			return false
		}
		matched := false
		if number, isNumber := predicateJSONNumber(rangeRaw); isNumber {
			matched = float64(score) == number
		} else {
			var bounds struct {
				Min *int32 `json:"min"`
				Max *int32 `json:"max"`
			}
			if json.Unmarshal(rangeRaw, &bounds) != nil || (bounds.Min == nil && bounds.Max == nil) {
				return false
			}
			matched = true
			if bounds.Min != nil && score < *bounds.Min {
				matched = false
			}
			if bounds.Max != nil && score > *bounds.Max {
				matched = false
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// predicateHasNBT 匹配 has_nbt 谓词：path 指定要检查的实体数据路径，
// nbt/tag 给出期望的 SNBT 复合值（省略时只检查路径存在）。
func (s *Server) predicateHasNBT(entity commandEntity, object map[string]json.RawMessage) bool {
	data := commandEntityData(entity)
	path := ""
	if raw, ok := object["path"]; ok {
		var strOK bool
		if path, strOK = r1609ParseSimpleJSONString(raw); !strOK && json.Unmarshal(raw, &path) != nil {
			return false
		}
	}
	expected := ""
	hasExpected := false
	if raw, ok := object["nbt"]; ok {
		expected, hasExpected = predicateNBTExpression(raw)
		if !hasExpected {
			return false
		}
	} else if raw, ok := object["tag"]; ok {
		expected, hasExpected = predicateNBTExpression(raw)
		if !hasExpected {
			return false
		}
	}
	if path != "" {
		value, label, err := selectCommandData(data, path)
		if err != nil {
			return false
		}
		if !hasExpected {
			_ = label
			return true
		}
		return commandNBTScalarMatches(value, expected, 0)
	}
	if !hasExpected {
		return true
	}
	filter, err := parseCommandNBTFilter(expected)
	if err != nil {
		return false
	}
	return commandNBTMatches(data, filter)
}

func predicateNBTExpression(raw json.RawMessage) (string, bool) {
	if text, ok := r1609ParseSimpleJSONString(raw); ok {
		return strings.TrimSpace(text), true
	}
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return strings.TrimSpace(text), true
	}
	value, ok := jsonToSNBT(raw)
	if !ok {
		return "", false
	}
	return value, true
}

func jsonToSNBT(raw json.RawMessage) (string, bool) {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var value any
	if err := decoder.Decode(&value); err != nil {
		return "", false
	}
	return jsonValueToSNBT(value)
}

func jsonValueToSNBT(value any) (string, bool) {
	switch typed := value.(type) {
	case string:
		return strconv.Quote(typed), true
	case json.Number:
		return typed.String(), true
	case float64:
		if !finiteFloat64(typed) {
			return "", false
		}
		return strconv.FormatFloat(typed, 'g', -1, 64), true
	case bool:
		if typed {
			return "1b", true
		}
		return "0b", true
	case nil:
		return "", false
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			keys = append(keys, key)
		}
		// 稳定输出顺序，便于比较与测试。
		for i := 1; i < len(keys); i++ {
			for j := i; j > 0 && keys[j] < keys[j-1]; j-- {
				keys[j], keys[j-1] = keys[j-1], keys[j]
			}
		}
		var b strings.Builder
		b.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				b.WriteByte(',')
			}
			encoded, ok := jsonValueToSNBT(typed[key])
			if !ok {
				return "", false
			}
			b.WriteString(key)
			b.WriteByte(':')
			b.WriteString(encoded)
		}
		b.WriteByte('}')
		return b.String(), true
	case []any:
		var b strings.Builder
		b.WriteByte('[')
		for i, item := range typed {
			if i > 0 {
				b.WriteByte(',')
			}
			encoded, ok := jsonValueToSNBT(item)
			if !ok {
				return "", false
			}
			b.WriteString(encoded)
		}
		b.WriteByte(']')
		return b.String(), true
	}
	return "", false
}

// r1609ParseSimpleJSONString decodes a JSON string without escapes or control
// characters without calling reflection-based json.Unmarshal.
func r1609ParseSimpleJSONString(raw []byte) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) < 2 || trimmed[0] != '"' || trimmed[len(trimmed)-1] != '"' {
		return "", false
	}
	inner := trimmed[1 : len(trimmed)-1]
	for i := 0; i < len(inner); i++ {
		c := inner[i]
		if c == '\\' || c == '"' || c < 0x20 {
			return "", false
		}
	}
	return string(inner), true
}

// r1609ParseJSONBool decodes a JSON boolean literal without json.Unmarshal.
func r1609ParseJSONBool(raw []byte) (bool, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 4 && string(trimmed) == "true" {
		return true, true
	}
	if len(trimmed) == 5 && string(trimmed) == "false" {
		return false, true
	}
	return false, false
}

// r1609ParseSimpleIntFloat parses strict JSON integer literals up to 15 digits
// into float64 with zero heap allocations.
func r1609ParseSimpleIntFloat(b []byte) (float64, bool) {
	if len(b) == 0 {
		return 0, false
	}
	neg := false
	i := 0
	if b[0] == '-' {
		neg = true
		i = 1
		if i >= len(b) {
			return 0, false
		}
	}
	if b[i] == '0' {
		if i+1 == len(b) {
			return 0, true
		}
		return 0, false
	}
	if b[i] < '1' || b[i] > '9' {
		return 0, false
	}
	digits := len(b) - i
	if digits > 15 {
		return 0, false
	}
	var val int64
	for ; i < len(b); i++ {
		c := b[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		val = val*10 + int64(c-'0')
	}
	if neg {
		val = -val
	}
	return float64(val), true
}
