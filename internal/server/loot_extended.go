//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// 扩展战利品表条件、函数、复杂方块标签/NBT 谓词与数据包自定义标签支持。

const (
	lootConditionInverted                       = "minecraft:inverted"
	lootConditionAllOf                          = "minecraft:all_of"
	lootConditionAnyOf                          = "minecraft:any_of"
	lootConditionRandomChanceWithEnchantedBonus = "minecraft:random_chance_with_enchanted_bonus"
	lootConditionTableBonus                     = "minecraft:table_bonus"
	lootConditionBlockStateProperty             = "minecraft:block_state_property"
	lootConditionLocationCheck                  = "minecraft:location_check"
	lootConditionMatchTool                      = "minecraft:match_tool"
	lootConditionWeatherCheck                   = "minecraft:weather_check"
	lootConditionTimeCheck                      = "minecraft:time_check"
	lootConditionDamageSourceProperties         = "minecraft:damage_source_properties"

	lootFunctionEnchantedCountIncrease = "minecraft:enchanted_count_increase"
	lootFunctionLootingEnchant         = "minecraft:looting_enchant"
	lootFunctionApplyBonus             = "minecraft:apply_bonus"
	lootFunctionLimitCount             = "minecraft:limit_count"
	lootFunctionFurnaceSmelt           = "minecraft:furnace_smelt"
	lootFunctionExplosionDecay         = "minecraft:explosion_decay"
	lootFunctionSetComponents          = "minecraft:set_components"
	lootFunctionSetCustomData          = "minecraft:set_custom_data"
	lootFunctionSetNBT                 = "minecraft:set_nbt"
)

type datapackTagEntryJSON struct {
	ID       string `json:"id"`
	Required *bool  `json:"required"`
}

type datapackTagFileJSON struct {
	Replace bool              `json:"replace"`
	Values  []json.RawMessage `json:"values"`
}

var datapackTagCategories = []struct {
	dir      string
	registry string
}{
	{"item", "minecraft:item"},
	{"block", "minecraft:block"},
	{"enchantment", "minecraft:enchantment"},
	{"entity_type", "minecraft:entity_type"},
}

// loadDatapackTags 扫描 root/datapacks/<pack>/data/<ns>/tags/{item,block,enchantment,entity_type}/*.json。
func (s *Server) loadDatapackTags(root string) error {
	datapacksDir := filepath.Join(root, "datapacks")
	packs, err := os.ReadDir(datapacksDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	packNames := make([]string, 0, len(packs))
	for _, entry := range packs {
		if entry.IsDir() {
			packNames = append(packNames, entry.Name())
		}
	}
	sort.Strings(packNames)

	var budget datapackReadBudget
	for _, pack := range packNames {
		dataDir := filepath.Join(datapacksDir, pack, "data")
		namespaces, err := os.ReadDir(dataDir)
		if err != nil {
			continue
		}
		for _, ns := range namespaces {
			if !ns.IsDir() {
				continue
			}
			for _, cat := range datapackTagCategories {
				tagRoot := filepath.Join(dataDir, ns.Name(), "tags", cat.dir)
				info, statErr := os.Lstat(tagRoot)
				if statErr != nil || !info.IsDir() {
					continue
				}
				walkErr := filepath.WalkDir(tagRoot, func(path string, d fs.DirEntry, wErr error) error {
					if wErr != nil || d.IsDir() || d.Type()&fs.ModeSymlink != 0 || !strings.HasSuffix(d.Name(), ".json") {
						return nil
					}
					rel, relErr := filepath.Rel(tagRoot, path)
					if relErr != nil {
						return nil
					}
					tagID := ns.Name() + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json")
					raw, readErr := readDatapackFileLimited(path, &budget)
					if readErr != nil {
						slog.Warn("读取数据包标签失败", "path", path, "error", readErr)
						return nil
					}
					if regErr := s.registerDatapackTagJSON(cat.registry, tagID, raw); regErr != nil {
						slog.Warn("解析数据包标签失败", "path", path, "error", regErr)
					}
					return nil
				})
				if walkErr != nil {
					slog.Warn("遍历数据包标签目录失败", "dir", tagRoot, "error", walkErr)
				}
			}
		}
	}
	return nil
}

// registerDatapackTagJSON 解析并注册一个数据包标签 JSON（支持 replace 语义与嵌套 #tag 引用）。
func (s *Server) registerDatapackTagJSON(category, tagID string, raw []byte) error {
	var file datapackTagFileJSON
	if err := json.Unmarshal(raw, &file); err != nil {
		return fmt.Errorf("tag %s/%s: %w", category, tagID, err)
	}
	tagID = normalizeNamespacedID(tagID)
	values := make([]string, 0, len(file.Values))
	for _, entryRaw := range file.Values {
		trimmed := bytes.TrimSpace(entryRaw)
		if len(trimmed) == 0 {
			continue
		}
		var strVal string
		if trimmed[0] == '"' {
			if err := json.Unmarshal(trimmed, &strVal); err == nil && strVal != "" {
				values = append(values, normalizeTagMemberRef(strVal))
			}
			continue
		}
		var obj datapackTagEntryJSON
		if err := json.Unmarshal(trimmed, &obj); err == nil && obj.ID != "" {
			values = append(values, normalizeTagMemberRef(obj.ID))
		}
	}

	s.lootMu.Lock()
	defer s.lootMu.Unlock()
	if s.datapackTags == nil {
		s.datapackTags = make(map[string]map[string][]string)
	}
	byCat := s.datapackTags[category]
	if byCat == nil {
		byCat = make(map[string][]string)
		s.datapackTags[category] = byCat
	}
	if file.Replace {
		byCat[tagID] = values
	} else {
		existing := byCat[tagID]
		if existing == nil {
			// 首次增量覆盖静态标签时，保留静态注册表基线引用
			existing = staticTagMemberNames(category, tagID)
		}
		byCat[tagID] = append(existing, values...)
	}
	return nil
}

func normalizeNamespacedID(id string) string {
	start, end := 0, len(id)
	for start < end && (id[start] == ' ' || id[start] == '\t' || id[start] == '\n' || id[start] == '\r') {
		start++
	}
	for end > start && (id[end-1] == ' ' || id[end-1] == '\t' || id[end-1] == '\n' || id[end-1] == '\r') {
		end--
	}
	id = id[start:end]
	if id == "" {
		return ""
	}
	if strings.IndexByte(id, ':') < 0 {
		return "minecraft:" + id
	}
	return id
}

func normalizeTagMemberRef(ref string) string {
	ref = strings.TrimSpace(ref)
	if strings.HasPrefix(ref, "#") {
		return "#" + normalizeNamespacedID(strings.TrimPrefix(ref, "#"))
	}
	return normalizeNamespacedID(ref)
}

func staticTagMemberNames(category, tagID string) []string {
	ids := registry.SyncTagEntries(category, tagID)
	if len(ids) == 0 {
		return nil
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		switch category {
		case "minecraft:item":
			if name, ok := registry.ItemName(id); ok {
				out = append(out, name)
			}
		case "minecraft:enchantment":
			if name, ok := registry.EnchantmentName(id); ok {
				out = append(out, name)
			}
		case "minecraft:block":
			if name, ok := registry.StaticEntryName("minecraft:block", id); ok {
				out = append(out, name)
			}
		case "minecraft:entity_type":
			if name, ok := registry.StaticEntryName("minecraft:entity_type", id); ok {
				out = append(out, name)
			}
		}
	}
	return out
}

// resolveDatapackTagMembers 递归展开数据包自定义标签（或回退到静态注册表标签），自动去重与防环。
func (s *Server) resolveDatapackTagMembers(category, tagName string) []string {
	tagID := normalizeNamespacedID(strings.TrimPrefix(strings.TrimSpace(tagName), "#"))
	if tagID == "" {
		return nil
	}
	var byCat map[string][]string
	if s != nil {
		s.lootMu.Lock()
		byCat = s.datapackTags[category]
		defer s.lootMu.Unlock()
	}

	// 快速路径：扁平非嵌套标签不需要分配 visited/seen map 或递归闭包。
	var initial []string
	if byCat != nil {
		if list, ok := byCat[tagID]; ok {
			initial = list
		}
	}
	if initial == nil {
		initial = staticTagMemberNames(category, tagID)
	}
	nested := false
	for _, member := range initial {
		if strings.HasPrefix(member, "#") {
			nested = true
			break
		}
	}
	if !nested {
		if len(initial) <= 1 {
			return initial
		}
		if len(initial) <= 16 {
			hasDup := false
			for i := 1; i < len(initial) && !hasDup; i++ {
				for j := 0; j < i; j++ {
					if initial[j] == initial[i] {
						hasDup = true
						break
					}
				}
			}
			if !hasDup {
				return initial
			}
		}
		seen := make(map[string]bool, len(initial))
		result := make([]string, 0, len(initial))
		for _, member := range initial {
			if !seen[member] {
				seen[member] = true
				result = append(result, member)
			}
		}
		return result
	}

	visited := make(map[string]bool)
	seen := make(map[string]bool)
	var result []string

	const maxDatapackTagDepth = 64
	var walk func(cur string, depth int)
	walk = func(cur string, depth int) {
		if depth > maxDatapackTagDepth || visited[cur] {
			return
		}
		visited[cur] = true
		var rawMembers []string
		if byCat != nil {
			if list, ok := byCat[cur]; ok {
				rawMembers = list
			}
		}
		if rawMembers == nil {
			rawMembers = staticTagMemberNames(category, cur)
		}
		for _, member := range rawMembers {
			if strings.HasPrefix(member, "#") {
				walk(normalizeNamespacedID(strings.TrimPrefix(member, "#")), depth+1)
				continue
			}
			if !seen[member] {
				seen[member] = true
				result = append(result, member)
			}
		}
	}
	walk(tagID, 0)
	return result
}

func r1507StaticTagContains(category, tagID, actualID string) (matched bool, handled bool) {
	var wantID int32
	switch category {
	case "minecraft:item":
		id, ok := registry.ItemIDs[actualID]
		if !ok {
			return false, true
		}
		wantID = id
	case "minecraft:enchantment":
		id, ok := registry.EnchantmentID(actualID)
		if !ok {
			return false, true
		}
		wantID = id
	default:
		return false, false
	}
	for _, id := range registry.SyncTagEntries(category, tagID) {
		if id == wantID {
			return true, true
		}
	}
	return false, true
}

func (s *Server) r1507HasDatapackTag(category, tagID string) bool {
	if s == nil {
		return false
	}
	s.lootMu.Lock()
	byCat := s.datapackTags[category]
	_, ok := byCat[tagID]
	s.lootMu.Unlock()
	return ok
}

func (s *Server) datapackTagContains(category, tagName, actualID string) bool {
	tagID := normalizeNamespacedID(strings.TrimPrefix(strings.TrimSpace(tagName), "#"))
	if tagID == "" {
		return false
	}
	var byCat map[string][]string
	if s != nil {
		s.lootMu.Lock()
		byCat = s.datapackTags[category]
		defer s.lootMu.Unlock()
	}
	var rawMembers []string
	if byCat != nil {
		if list, ok := byCat[tagID]; ok {
			rawMembers = list
		}
	}
	if rawMembers == nil {
		if matched, handled := r1507StaticTagContains(category, tagID, actualID); handled {
			return matched
		}
		rawMembers = staticTagMemberNames(category, tagID)
	}
	hasNested := false
	for _, m := range rawMembers {
		if strings.HasPrefix(m, "#") {
			hasNested = true
			continue
		}
		if m == actualID {
			return true
		}
	}
	if !hasNested {
		return false
	}
	visited := make(map[string]bool)
	visited[tagID] = true
	var walk func(cur string) bool
	walk = func(cur string) bool {
		if visited[cur] {
			return false
		}
		visited[cur] = true
		var members []string
		if byCat != nil {
			if list, ok := byCat[cur]; ok {
				members = list
			}
		}
		if members == nil {
			if matched, handled := r1507StaticTagContains(category, cur, actualID); handled {
				return matched
			}
			members = staticTagMemberNames(category, cur)
		}
		for _, m := range members {
			if strings.HasPrefix(m, "#") {
				if walk(normalizeNamespacedID(strings.TrimPrefix(m, "#"))) {
					return true
				}
				continue
			}
			if m == actualID {
				return true
			}
		}
		return false
	}
	for _, m := range rawMembers {
		if strings.HasPrefix(m, "#") && walk(normalizeNamespacedID(strings.TrimPrefix(m, "#"))) {
			return true
		}
	}
	return false
}

func (s *Server) resolveDatapackItemTagIDs(tagName string) []int32 {
	tagID := normalizeNamespacedID(strings.TrimPrefix(strings.TrimSpace(tagName), "#"))
	if tagID != "" && !s.r1507HasDatapackTag("minecraft:item", tagID) {
		return registry.SyncTagEntries("minecraft:item", tagID)
	}
	members := s.resolveDatapackTagMembers("minecraft:item", tagName)
	if len(members) == 0 {
		return registry.SyncTagEntries("minecraft:item", tagID)
	}
	out := make([]int32, 0, len(members))
	for _, name := range members {
		if id, ok := registry.ItemIDs[name]; ok && id > 0 {
			out = append(out, id)
		}
	}
	return out
}

func (s *Server) resolveDatapackEnchantmentTagIDs(tagName string) []int32 {
	tagID := normalizeNamespacedID(strings.TrimPrefix(strings.TrimSpace(tagName), "#"))
	if tagID != "" && !s.r1507HasDatapackTag("minecraft:enchantment", tagID) {
		return registry.SyncTagEntries("minecraft:enchantment", tagID)
	}
	members := s.resolveDatapackTagMembers("minecraft:enchantment", tagName)
	if len(members) == 0 {
		return registry.SyncTagEntries("minecraft:enchantment", tagID)
	}
	out := make([]int32, 0, len(members))
	for _, name := range members {
		if id, ok := registry.EnchantmentID(name); ok {
			out = append(out, id)
		}
	}
	return out
}

// lootMatchesNamedOrTag 检查 actualID 是否匹配字符串（单个 ID 或 #tag）或数组形式的谓词。
func lootMatchesNamedOrTag(server *Server, category string, raw json.RawMessage, actualID string) bool {
	actualID = normalizeNamespacedID(actualID)
	if actualID == "" {
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] == '"' {
		if len(trimmed) >= 2 && trimmed[len(trimmed)-1] == '"' && bytes.IndexByte(trimmed[1:len(trimmed)-1], '\\') < 0 {
			want := string(trimmed[1 : len(trimmed)-1])
			if want == "" {
				return false
			}
			return lootSingleNameOrTagMatch(server, category, want, actualID)
		}
		var want string
		if err := json.Unmarshal(trimmed, &want); err != nil || want == "" {
			return false
		}
		return lootSingleNameOrTagMatch(server, category, want, actualID)
	}
	if trimmed[0] == '[' {
		var list []string
		if err := json.Unmarshal(trimmed, &list); err != nil || len(list) == 0 {
			return false
		}
		for _, want := range list {
			if lootSingleNameOrTagMatch(server, category, want, actualID) {
				return true
			}
		}
	}
	return false
}

func lootSingleNameOrTagMatch(server *Server, category, want, actualID string) bool {
	want = strings.TrimSpace(want)
	if want == "" {
		return false
	}
	if strings.HasPrefix(want, "#") {
		return server.datapackTagContains(category, want, actualID)
	}
	return normalizeNamespacedID(want) == actualID
}

const (
	maxLootConditionDepth = 32
	maxLootNBTDepth       = 32
	maxLootPoolRolls      = 1024
	maxLootBonusTrials    = 1024
	maxLootDecayTrials    = 1024
	maxLootStackCount     = 64 * 1024
)

// lootNBTSubsetMatch 执行 SNBT 子集匹配（键存在且值相等，支持嵌套大括号和布尔/数值后缀）。
func lootNBTSubsetMatch(actualSNBT, wantSNBT string) bool {
	return lootNBTSubsetMatchDepth(actualSNBT, wantSNBT, 0)
}

func lootNBTSubsetMatchDepth(actualSNBT, wantSNBT string, depth int) bool {
	if depth > maxLootNBTDepth {
		return false
	}
	wantPairs, okW := parseSNBTFlatMap(wantSNBT)
	if !okW {
		return false
	}
	if len(wantPairs) == 0 {
		return true
	}
	actualPairs, okA := parseSNBTFlatMap(actualSNBT)
	if !okA {
		return false
	}
	for k, wantVal := range wantPairs {
		gotVal, exists := actualPairs[k]
		if !exists {
			return false
		}
		if strings.HasPrefix(wantVal, "{") && strings.HasSuffix(wantVal, "}") {
			if !lootNBTSubsetMatchDepth(gotVal, wantVal, depth+1) {
				return false
			}
			continue
		}
		if normalizeSNBTAtom(gotVal) != normalizeSNBTAtom(wantVal) {
			return false
		}
	}
	return true
}

func normalizeSNBTAtom(v string) string {
	v = strings.TrimSpace(v)
	if len(v) >= 2 && ((v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'')) {
		return v[1 : len(v)-1]
	}
	switch v {
	case "true", "1b", "1B":
		return "1b"
	case "false", "0b", "0B":
		return "0b"
	}
	return v
}

// parseSNBTFlatMap 解析顶层 SNBT 复合标签 `{k1:v1,k2:{...}}` 为键值表。
func parseSNBTFlatMap(src string) (map[string]string, bool) {
	s := strings.TrimSpace(src)
	if len(s) < 2 || s[0] != '{' || s[len(s)-1] != '}' {
		return nil, false
	}
	inner := strings.TrimSpace(s[1 : len(s)-1])
	if inner == "" {
		return map[string]string{}, true
	}
	hint := strings.Count(inner, ":")
	if hint > 32 {
		hint = 32
	}
	out := make(map[string]string, hint)
	i := 0
	for i < len(inner) {
		for i < len(inner) && (inner[i] == ' ' || inner[i] == '\t' || inner[i] == ',') {
			i++
		}
		if i >= len(inner) {
			break
		}
		keyStart := i
		for i < len(inner) && inner[i] != ':' {
			i++
		}
		if i >= len(inner) {
			return nil, false
		}
		key := normalizeSNBTAtom(inner[keyStart:i])
		i++ // skip ':'
		for i < len(inner) && (inner[i] == ' ' || inner[i] == '\t') {
			i++
		}
		valStart := i
		depth := 0
		var quote byte
		for i < len(inner) {
			ch := inner[i]
			if quote != 0 {
				if ch == '\\' && i+1 < len(inner) {
					i += 2
					continue
				}
				if ch == quote {
					quote = 0
				}
				i++
				continue
			}
			switch ch {
			case '"', '\'':
				quote = ch
			case '{', '[':
				depth++
			case '}', ']':
				if depth > 0 {
					depth--
				}
			case ',':
				if depth == 0 {
					goto doneVal
				}
			}
			i++
		}
	doneVal:
		out[key] = strings.TrimSpace(inner[valStart:i])
	}
	return out, true
}

// lootBlockPredicateMatch 验证方块谓词（blocks 支持单个方块、数组或 #block_tag，state 验证属性，nbt 验证 SNBT 子集）。
func lootBlockPredicateMatch(server *Server, raw json.RawMessage, ctx lootRollContext) bool {
	pred, ok := parseLootJSONObject(raw)
	if !ok {
		return false
	}
	if blocksRaw, exists := pred["blocks"]; exists {
		if !lootMatchesNamedOrTag(server, "minecraft:block", blocksRaw, ctx.BlockName) {
			return false
		}
	}
	if stateRaw, exists := pred["state"]; exists {
		var props map[string]string
		if err := json.Unmarshal(stateRaw, &props); err != nil {
			return false
		}
		for k, want := range props {
			if ctx.BlockProperties[k] != want {
				return false
			}
		}
	}
	if nbtRaw, exists := pred["nbt"]; exists {
		var wantNBT string
		if err := json.Unmarshal(nbtRaw, &wantNBT); err != nil {
			return false
		}
		if !lootNBTSubsetMatch(ctx.BlockNBT, wantNBT) {
			return false
		}
	}
	return true
}

// lootConditionPassExtended 处理扩展的 1.21.11 战利品表条件。
func lootConditionPassExtended(server *Server, condition lootCondition, ctx lootRollContext, depth int) bool {
	if depth > maxLootConditionDepth {
		return false
	}
	switch condition.Type {
	case lootConditionInverted:
		var wire struct {
			Term json.RawMessage `json:"term"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil || len(wire.Term) == 0 {
			return false
		}
		name, preserved, err := parseLootPayload(wire.Term, "condition")
		if err != nil {
			return false
		}
		return !lootConditionPassDepth(server, lootCondition{Type: name, Raw: preserved}, ctx, depth+1)

	case lootConditionAllOf:
		var wire struct {
			Terms []json.RawMessage `json:"terms"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		for _, term := range wire.Terms {
			name, preserved, err := parseLootPayload(term, "condition")
			if err != nil || !lootConditionPassDepth(server, lootCondition{Type: name, Raw: preserved}, ctx, depth+1) {
				return false
			}
		}
		return true

	case lootConditionAnyOf:
		var wire struct {
			Terms []json.RawMessage `json:"terms"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil || len(wire.Terms) == 0 {
			return false
		}
		for _, term := range wire.Terms {
			name, preserved, err := parseLootPayload(term, "condition")
			if err == nil && lootConditionPassDepth(server, lootCondition{Type: name, Raw: preserved}, ctx, depth+1) {
				return true
			}
		}
		return false

	case lootConditionRandomChanceWithEnchantedBonus:
		var wire struct {
			UnenchantedChance float64         `json:"unenchanted_chance"`
			EnchantedChance   json.RawMessage `json:"enchanted_chance"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		chance := wire.UnenchantedChance
		if ctx.Luck > 0 && len(wire.EnchantedChance) > 0 {
			var linear struct {
				Base           float64 `json:"base"`
				PerLevelAbove1 float64 `json:"per_level_above_first"`
			}
			if err := json.Unmarshal(wire.EnchantedChance, &linear); err == nil && (linear.Base != 0 || linear.PerLevelAbove1 != 0) {
				chance = linear.Base + float64(ctx.Luck-1)*linear.PerLevelAbove1
			}
		}
		if !finiteFloat64(chance) || chance <= 0 {
			return false
		}
		if chance >= 1 {
			return true
		}
		return server.nextRandomFloat24() < chance

	case lootConditionTableBonus:
		var wire struct {
			Chances []float64 `json:"chances"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil || len(wire.Chances) == 0 {
			return false
		}
		idx := int(ctx.Luck)
		if idx < 0 {
			idx = 0
		}
		if idx >= len(wire.Chances) {
			idx = len(wire.Chances) - 1
		}
		chance := wire.Chances[idx]
		if !finiteFloat64(chance) || chance <= 0 {
			return false
		}
		if chance >= 1 {
			return true
		}
		return server.nextRandomFloat24() < chance

	case lootConditionBlockStateProperty:
		var wire struct {
			Block      string            `json:"block"`
			Properties map[string]string `json:"properties"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		if wire.Block != "" && normalizeNamespacedID(wire.Block) != normalizeNamespacedID(ctx.BlockName) {
			return false
		}
		for k, want := range wire.Properties {
			if ctx.BlockProperties[k] != want {
				return false
			}
		}
		return true

	case lootConditionLocationCheck:
		var wire struct {
			Predicate json.RawMessage `json:"predicate"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		pred, ok := parseLootJSONObject(wire.Predicate)
		if !ok {
			return false
		}
		if blockRaw, exists := pred["block"]; exists {
			if !lootBlockPredicateMatch(server, blockRaw, ctx) {
				return false
			}
		}
		return true

	case lootConditionMatchTool:
		var wire struct {
			Predicate json.RawMessage `json:"predicate"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		pred, ok := parseLootJSONObject(wire.Predicate)
		if !ok {
			return false
		}
		if itemsRaw, exists := pred["items"]; exists {
			toolName, ok := registry.ItemName(ctx.Tool.ItemID)
			if !ok || !lootMatchesNamedOrTag(server, "minecraft:item", itemsRaw, toolName) {
				return false
			}
		}
		return true

	case lootConditionWeatherCheck:
		if server == nil {
			return false
		}
		var wire struct {
			Raining    *bool `json:"raining"`
			Thundering *bool `json:"thundering"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		server.weatherMu.Lock()
		raining, thundering := server.weather.raining, server.weather.thundering
		server.weatherMu.Unlock()
		if wire.Raining != nil && raining != *wire.Raining {
			return false
		}
		if wire.Thundering != nil && thundering != *wire.Thundering {
			return false
		}
		return true

	case lootConditionTimeCheck:
		if server == nil {
			return false
		}
		var wire struct {
			Value  json.RawMessage `json:"value"`
			Period int64           `json:"period"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		t := server.worldAge.Load()
		if wire.Period > 0 {
			t %= wire.Period
		}
		var exact int64
		if err := json.Unmarshal(wire.Value, &exact); err == nil {
			return t == exact
		}
		var rng struct {
			Min *int64 `json:"min"`
			Max *int64 `json:"max"`
		}
		if err := json.Unmarshal(wire.Value, &rng); err != nil {
			return false
		}
		if rng.Min != nil && t < *rng.Min {
			return false
		}
		if rng.Max != nil && t > *rng.Max {
			return false
		}
		return true

	case lootConditionDamageSourceProperties:
		var wire struct {
			Predicate struct {
				IsDirect *bool `json:"is_direct"`
			} `json:"predicate"`
		}
		if err := json.Unmarshal(condition.Raw, &wire); err != nil {
			return false
		}
		if wire.Predicate.IsDirect != nil && ctx.IsDirectDamage != *wire.Predicate.IsDirect {
			return false
		}
		return true

	default:
		return false
	}
}

// lootFunctionConditionsPass 校验单个战利品函数自身附带的 conditions 数组。
func lootFunctionConditionsPass(server *Server, raw json.RawMessage, ctx lootRollContext) bool {
	var wire struct {
		Conditions []json.RawMessage `json:"conditions"`
	}
	if err := json.Unmarshal(raw, &wire); err != nil || len(wire.Conditions) == 0 {
		return true
	}
	conds, err := parseLootConditions(wire.Conditions)
	if err != nil {
		return false
	}
	return lootConditionsPass(server, conds, ctx)
}

var lootFurnaceSmeltMap = map[string]string{
	"minecraft:porkchop":    "minecraft:cooked_porkchop",
	"minecraft:beef":        "minecraft:cooked_beef",
	"minecraft:chicken":     "minecraft:cooked_chicken",
	"minecraft:mutton":      "minecraft:cooked_mutton",
	"minecraft:rabbit":      "minecraft:cooked_rabbit",
	"minecraft:cod":         "minecraft:cooked_cod",
	"minecraft:salmon":      "minecraft:cooked_salmon",
	"minecraft:potato":      "minecraft:baked_potato",
	"minecraft:kelp":        "minecraft:dried_kelp",
	"minecraft:raw_iron":    "minecraft:iron_ingot",
	"minecraft:raw_gold":    "minecraft:gold_ingot",
	"minecraft:raw_copper":  "minecraft:copper_ingot",
	"minecraft:cobblestone": "minecraft:stone",
	"minecraft:sand":        "minecraft:glass",
	"minecraft:clay_ball":   "minecraft:brick",
	"minecraft:netherrack":  "minecraft:nether_brick",
}

var r2108FurnaceSmeltByID = sync.OnceValue(func() map[int32]int32 {
	m := make(map[int32]int32, len(lootFurnaceSmeltMap))
	for rawName, cookedName := range lootFurnaceSmeltMap {
		rawID, okRaw := registry.ItemIDs[rawName]
		cookedID, okCooked := registry.ItemIDs[cookedName]
		if okRaw && okCooked {
			m[rawID] = cookedID
		}
	}
	return m
})

// applyLootFunctionExtended 处理扩展的 1.21.11 战利品表函数。
func applyLootFunctionExtended(server *Server, function lootFunction, stack item.Stack, ctx lootRollContext) item.Stack {
	if stack.IsEmpty() {
		return stack
	}
	switch function.Type {
	case lootFunctionEnchantedCountIncrease, lootFunctionLootingEnchant:
		if ctx.Luck <= 0 {
			return stack
		}
		var wire struct {
			Count json.RawMessage `json:"count"`
			Limit int32           `json:"limit"`
		}
		if err := json.Unmarshal(function.Raw, &wire); err != nil || len(wire.Count) == 0 {
			return stack
		}
		provider, err := parseLootNumberProvider(wire.Count, "count")
		if err != nil {
			return stack
		}
		perLvl := rollLootFloat(server, provider)
		if !finiteFloat(perLvl) {
			return stack
		}
		extraF := math.Round(perLvl * float64(ctx.Luck))
		if !finiteFloat(extraF) {
			return stack
		}
		if extraF > float64(maxLootStackCount) {
			extraF = float64(maxLootStackCount)
		} else if extraF < -float64(maxLootStackCount) {
			extraF = -float64(maxLootStackCount)
		}
		next := int64(stack.Count) + int64(extraF)
		if wire.Limit > 0 && next > int64(wire.Limit) {
			next = int64(wire.Limit)
		}
		if next > int64(maxLootStackCount) {
			next = int64(maxLootStackCount)
		}
		if next <= 0 {
			return item.Stack{}
		}
		stack.Count = int32(next)
		return stack

	case lootFunctionApplyBonus:
		lvl := ctx.Luck
		if lvl <= 0 {
			return stack
		}
		var wire struct {
			Formula    string `json:"formula"`
			Parameters struct {
				Extra           int32   `json:"extra"`
				Probability     float64 `json:"probability"`
				BonusMultiplier int32   `json:"bonusMultiplier"`
			} `json:"parameters"`
		}
		if err := json.Unmarshal(function.Raw, &wire); err != nil {
			return stack
		}
		switch wire.Formula {
		case "minecraft:ore_drops":
			bound := int64(lvl) + 2
			if bound > maxLootBonusTrials {
				bound = maxLootBonusTrials
			}
			i := server.nextInt(int(bound)) - 1
			if i < 0 {
				i = 0
			}
			next := int64(stack.Count) * int64(i+1)
			if next > maxLootStackCount {
				next = maxLootStackCount
			}
			stack.Count = int32(next)
		case "minecraft:binomial_with_bonus_count":
			if !finiteFloat64(wire.Parameters.Probability) || wire.Parameters.Probability <= 0 {
				return stack
			}
			trials := int64(lvl) + int64(wire.Parameters.Extra)
			if trials < 0 {
				trials = 0
			}
			if trials > maxLootBonusTrials {
				trials = maxLootBonusTrials
			}
			for i := int64(0); i < trials; i++ {
				if server.nextRandomFloat24() < wire.Parameters.Probability {
					if stack.Count < maxLootStackCount {
						stack.Count++
					}
				}
			}
		case "minecraft:uniform_bonus_count":
			mult := wire.Parameters.BonusMultiplier
			if mult <= 0 {
				mult = 1
			}
			bound := int64(lvl)*int64(mult) + 1
			if bound <= 0 || bound > maxLootStackCount {
				bound = maxLootStackCount
			}
			next := int64(stack.Count) + int64(server.nextInt(int(bound)))
			if next > maxLootStackCount {
				next = maxLootStackCount
			}
			stack.Count = int32(next)
		}
		return stack

	case lootFunctionLimitCount:
		var wire struct {
			Limit struct {
				Min *int32 `json:"min"`
				Max *int32 `json:"max"`
			} `json:"limit"`
		}
		if err := json.Unmarshal(function.Raw, &wire); err != nil {
			return stack
		}
		if wire.Limit.Min != nil && stack.Count < *wire.Limit.Min {
			stack.Count = *wire.Limit.Min
		}
		if wire.Limit.Max != nil && stack.Count > *wire.Limit.Max {
			stack.Count = *wire.Limit.Max
		}
		if stack.Count > maxLootStackCount {
			stack.Count = maxLootStackCount
		}
		if stack.Count <= 0 {
			return item.Stack{}
		}
		return stack

	case lootFunctionFurnaceSmelt:
		if cookedID, ok := r2108FurnaceSmeltByID()[stack.ItemID]; ok {
			stack.ItemID = cookedID
		}
		return stack

	case lootFunctionExplosionDecay:
		if !(ctx.ExplosionRadius > 0) {
			return stack
		}
		chance := 1.0 / ctx.ExplosionRadius
		if chance >= 1 {
			return stack
		}
		count := stack.Count
		if count > maxLootDecayTrials {
			count = maxLootDecayTrials
		}
		var kept int32
		for i := int32(0); i < count; i++ {
			if server.nextRandomFloat24() <= chance {
				kept++
			}
		}
		if kept <= 0 {
			return item.Stack{}
		}
		stack.Count = kept
		return stack

	case lootFunctionSetComponents:
		var wire struct {
			Components map[string]json.RawMessage `json:"components"`
		}
		if err := json.Unmarshal(function.Raw, &wire); err != nil {
			return stack
		}
		if rawName, ok := wire.Components["minecraft:custom_name"]; ok {
			if name, ok := lootTextComponentText(rawName); ok && name != "" {
				stack.CustomName = name
			}
		}
		if rawDmg, ok := wire.Components["minecraft:damage"]; ok {
			var dmg int32
			if err := json.Unmarshal(rawDmg, &dmg); err == nil && dmg >= 0 {
				stack.Damage = dmg
			}
		}
		if rawEnch, ok := wire.Components["minecraft:enchantments"]; ok {
			var enchs map[string]int32
			if err := json.Unmarshal(rawEnch, &enchs); err == nil {
				for enchName, lvl := range enchs {
					if lvl > 255 {
						lvl = 255
					}
					if id, ok := registry.EnchantmentID(normalizeNamespacedID(enchName)); ok && lvl > 0 {
						stack = stack.WithEnchantment(id, lvl)
					}
				}
			}
		}
		return stack

	case lootFunctionSetCustomData, lootFunctionSetNBT:
		var wire struct {
			Tag string `json:"tag"`
		}
		if err := json.Unmarshal(function.Raw, &wire); err == nil && wire.Tag != "" {
			if pairs, ok := parseSNBTFlatMap(wire.Tag); ok {
				if dmgStr, exists := pairs["Damage"]; exists {
					if dmg, err := strconv.ParseInt(strings.TrimRight(dmgStr, "bBsSlL"), 10, 32); err == nil && dmg >= 0 {
						stack.Damage = int32(dmg)
					}
				}
			}
		}
		return stack

	default:
		return stack
	}
}
