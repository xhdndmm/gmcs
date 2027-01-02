//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"gmcs/internal/registry"
)

// 本文件实现数据包生命周期状态（enable/disable 持久化）与自定义配方热加载
// （data/<ns>/recipe/*.json 与 recipes/*.json，支持文件夹与 .zip 数据包）：
//   - 支持 minecraft:crafting_shaped、minecraft:crafting_shapeless 与烹饪类配方
//     （smelting / blasting / smoking / campfire_cooking）；
//   - 原料支持物品 ID 字符串、#物品标签、数组以及 {item/tag} 对象；
//   - /reload 与 /datapack enable|disable 自动重载自定义配方、重建配方书并向在线玩家下发。

const (
	datapackStateFileName = "datapack_state.json"
	maxDatapackStateSize  = 1 << 20
	maxCustomRecipes      = 4096
	maxRecipeCookTime     = 72000
)

var r1610RecipeDirKinds = [...]string{"recipe", "recipes"}

type diskDatapackState struct {
	Disabled []string `json:"disabled,omitempty"`
}

func (s *Server) datapackStatePath() string {
	return filepath.Join(s.config.WorldDir, datapackStateFileName)
}

func normalizeDatapackName(raw string) string {
	name := r1610TrimSpace(raw)
	if len(name) >= 2 && ((name[0] == '"' && name[len(name)-1] == '"') || (name[0] == '\'' && name[len(name)-1] == '\'')) {
		name = r1610TrimSpace(name[1 : len(name)-1])
	}
	if strings.EqualFold(name, "vanilla") {
		return "vanilla"
	}
	name = strings.TrimPrefix(name, "file/")
	return name
}

func (s *Server) loadDatapackState() error {
	if s.config.WorldDir == "" {
		return nil
	}
	path := s.datapackStatePath()
	f, err := openReadNoFollow(path)
	if err != nil {
		if os.IsNotExist(err) {
			s.datapackStateMu.Lock()
			s.disabledDatapacks = nil
			s.datapackStateMu.Unlock()
			return nil
		}
		return err
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("拒绝读取非普通文件 %s", path)
	}
	if info.Size() > maxDatapackStateSize {
		return fmt.Errorf("%s 文件过大 (%d > %d)", datapackStateFileName, info.Size(), maxDatapackStateSize)
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxDatapackStateSize+1))
	if err != nil {
		return err
	}
	if int64(len(raw)) > maxDatapackStateSize {
		return fmt.Errorf("%s 文件过大 (> %d)", datapackStateFileName, maxDatapackStateSize)
	}
	var disk diskDatapackState
	if err := json.Unmarshal(raw, &disk); err != nil {
		return fmt.Errorf("解析 %s：%w", datapackStateFileName, err)
	}
	disabled := make(map[string]bool, len(disk.Disabled))
	for _, name := range disk.Disabled {
		norm := normalizeDatapackName(name)
		if norm != "" && norm != "vanilla" {
			disabled[norm] = true
		}
	}
	s.datapackStateMu.Lock()
	s.disabledDatapacks = disabled
	s.datapackStateMu.Unlock()
	return nil
}

func (s *Server) saveDatapackState() error {
	if s.config.WorldDir == "" {
		return nil
	}
	s.datapackStateMu.RLock()
	list := make([]string, 0, len(s.disabledDatapacks))
	for name, off := range s.disabledDatapacks {
		if off {
			list = append(list, name)
		}
	}
	s.datapackStateMu.RUnlock()
	sort.Strings(list)
	if len(list) == 0 {
		if err := os.Remove(s.datapackStatePath()); err != nil && !os.IsNotExist(err) {
			return err
		}
		return nil
	}
	raw, err := json.MarshalIndent(diskDatapackState{Disabled: list}, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	return writeAtomicFile(s.datapackStatePath(), raw, 0o644)
}

func (s *Server) isDatapackDisabled(packEntryName string) bool {
	s.datapackStateMu.RLock()
	off := s.disabledDatapacks[normalizeDatapackName(packEntryName)]
	s.datapackStateMu.RUnlock()
	return off
}

func (s *Server) discoverDatapackEntries() []string {
	if s.config.WorldDir == "" {
		return nil
	}
	entries, err := os.ReadDir(filepath.Join(s.config.WorldDir, "datapacks"))
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.Type()&fs.ModeSymlink != 0 {
			continue
		}
		if e.IsDir() || isZipDatapackFile(e.Name()) {
			out = append(out, e.Name())
		}
	}
	sort.Strings(out)
	return out
}

func (s *Server) listDatapacks() (enabled, available []string) {
	enabled = []string{"vanilla"}
	for _, name := range s.discoverDatapackEntries() {
		full := "file/" + name
		if s.isDatapackDisabled(name) {
			available = append(available, full)
		} else {
			enabled = append(enabled, full)
		}
	}
	sort.Strings(enabled)
	sort.Strings(available)
	return enabled, available
}

func (s *Server) setDatapackEnabled(rawName string, enable bool) (string, error) {
	norm := normalizeDatapackName(rawName)
	if norm == "" {
		return "", fmt.Errorf("数据包名称不能为空")
	}
	if norm == "vanilla" {
		if !enable {
			return "", fmt.Errorf("不能禁用内置数据包 vanilla")
		}
		return "vanilla", nil
	}
	entries := s.discoverDatapackEntries()
	matched := ""
	for _, e := range entries {
		if e == norm || e == norm+".zip" {
			matched = e
			break
		}
	}
	if matched == "" {
		return "", fmt.Errorf("找不到数据包 %q", rawName)
	}
	s.datapackStateMu.Lock()
	if s.disabledDatapacks == nil {
		s.disabledDatapacks = make(map[string]bool)
	}
	if enable {
		delete(s.disabledDatapacks, matched)
	} else {
		s.disabledDatapacks[matched] = true
	}
	s.datapackStateMu.Unlock()
	if err := s.saveDatapackState(); err != nil {
		return "", err
	}
	if err := s.reloadAllDatapacks(); err != nil {
		return "", err
	}
	return "file/" + matched, nil
}

// reloadAllDatapacks 统一重载函数/标签、自定义配方并向在线玩家同步配方书。
func (s *Server) reloadAllDatapacks() error {
	if err := s.reloadFunctionDatapack(s.config.WorldDir); err != nil {
		return err
	}
	if err := s.reloadCustomRecipes(); err != nil {
		return err
	}
	s.buildRecipeBook()
	s.syncRecipeBookToOnlinePlayers()
	return nil
}

func (s *Server) syncRecipeBookToOnlinePlayers() {
	s.recipeBookMu.RLock()
	book := s.currentRecipeBook()
	s.recipeBookMu.RUnlock()
	if book == nil {
		return
	}
	for _, p := range s.playerSnapshot() {
		if p == nil || !p.isJoined() {
			continue
		}
		p.tryWrite(book.updateRecipes)
		p.tryWrite(book.addPacket)
	}
}

func (s *Server) reloadCustomRecipes() error {
	if s.config.WorldDir == "" {
		s.customRecipesMu.Lock()
		s.customShapedRecipes = nil
		s.customShapelessRecipes = nil
		s.customCookingRecipes = nil
		s.customRecipesMu.Unlock()
		return nil
	}
	datapacksDir := filepath.Join(s.config.WorldDir, "datapacks")
	entries := s.discoverDatapackEntries()
	shapedMap := make(map[string]registry.ShapedRecipe)
	shapelessMap := make(map[string]registry.ShapelessRecipe)
	cookingMap := make(map[string]registry.CookingRecipe)

	consumeRecipe := func(id string, data []byte) error {
		if len(shapedMap)+len(shapelessMap)+len(cookingMap) >= maxCustomRecipes {
			return fmt.Errorf("自定义配方数量超过上限 %d", maxCustomRecipes)
		}
		return parseDatapackRecipeJSON(id, data, shapedMap, shapelessMap, cookingMap)
	}

	var budget datapackReadBudget
	for _, name := range entries {
		if s.isDatapackDisabled(name) {
			continue
		}
		packPath := filepath.Join(datapacksDir, name)
		if isZipDatapackFile(name) {
			err := walkZipDatapackFiles(packPath, func(slashPath string, data []byte) error {
				ns, kind, rest, ok := splitDatapackResourcePath(slashPath)
				if !ok || (kind != "recipe" && kind != "recipes") || !strings.HasSuffix(rest, ".json") {
					return nil
				}
				id := r1610LowerASCII(ns + ":" + strings.TrimSuffix(rest, ".json"))
				return consumeRecipe(id, data)
			})
			if err != nil {
				return err
			}
			continue
		}
		dataRoot := filepath.Join(packPath, "data")
		nsEntries, err := os.ReadDir(dataRoot)
		if err != nil {
			continue
		}
		for _, nsEntry := range nsEntries {
			if !nsEntry.IsDir() || nsEntry.Type()&fs.ModeSymlink != 0 {
				continue
			}
			ns := nsEntry.Name()
			for _, dirKind := range r1610RecipeDirKinds {
				recipeDir := filepath.Join(dataRoot, ns, dirKind)
				err := filepath.WalkDir(recipeDir, func(path string, d fs.DirEntry, walkErr error) error {
					if walkErr != nil {
						if path == recipeDir && os.IsNotExist(walkErr) {
							return nil
						}
						return walkErr
					}
					if d.Type()&fs.ModeSymlink != 0 {
						return nil // 拒绝跟随符号链接，防止读取世界目录外文件
					}
					if d.IsDir() || !r1610HasSuffixFold(d.Name(), ".json") {
						return nil
					}
					rel, err := filepath.Rel(recipeDir, path)
					if err != nil {
						return err
					}
					raw, err := readDatapackFileLimited(path, &budget)
					if err != nil {
						return err
					}
					id := r1610LowerASCII(ns + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json"))
					return consumeRecipe(id, raw)
				})
				if err != nil {
					return err
				}
			}
		}
	}

	shaped := make([]registry.ShapedRecipe, 0, len(shapedMap))
	for _, r := range shapedMap {
		shaped = append(shaped, r)
	}
	sort.Slice(shaped, func(i, j int) bool { return shaped[i].Name < shaped[j].Name })

	shapeless := make([]registry.ShapelessRecipe, 0, len(shapelessMap))
	for _, r := range shapelessMap {
		shapeless = append(shapeless, r)
	}
	sort.Slice(shapeless, func(i, j int) bool { return shapeless[i].Name < shapeless[j].Name })

	cooking := make([]registry.CookingRecipe, 0, len(cookingMap))
	for _, r := range cookingMap {
		cooking = append(cooking, r)
	}
	sort.Slice(cooking, func(i, j int) bool { return cooking[i].Name < cooking[j].Name })

	s.customRecipesMu.Lock()
	s.customShapedRecipes = shaped
	s.customShapelessRecipes = shapeless
	s.customCookingRecipes = cooking
	s.customRecipesMu.Unlock()
	return nil
}

func (s *Server) customRecipeSnapshots() ([]registry.ShapedRecipe, []registry.ShapelessRecipe, []registry.CookingRecipe) {
	s.customRecipesMu.RLock()
	defer s.customRecipesMu.RUnlock()
	return slices.Clone(s.customShapedRecipes), slices.Clone(s.customShapelessRecipes), slices.Clone(s.customCookingRecipes)
}

func (s *Server) matchCustomCrafting(grid []int32, width, height int32) (registry.CraftedResult, bool) {
	s.customRecipesMu.RLock()
	shaped := s.customShapedRecipes
	shapeless := s.customShapelessRecipes
	s.customRecipesMu.RUnlock()
	if len(shaped) == 0 && len(shapeless) == 0 {
		return registry.CraftedResult{}, false
	}
	if r, ok := registry.MatchShapedSlice(shaped, grid, width, height); ok {
		return registry.CraftedResult{ItemID: r.Result, Count: r.ResultCount, StewEffects: r.StewEffects}, true
	}
	if r, ok := registry.MatchShapelessSlice(shapeless, grid, width, height); ok {
		return registry.CraftedResult{ItemID: r.Result, Count: r.ResultCount, StewEffects: r.StewEffects}, true
	}
	return registry.CraftedResult{}, false
}

func parseDatapackRecipeJSON(
	id string,
	raw []byte,
	shapedOut map[string]registry.ShapedRecipe,
	shapelessOut map[string]registry.ShapelessRecipe,
	cookingOut map[string]registry.CookingRecipe,
) error {
	var doc struct {
		Type        string                     `json:"type"`
		Group       string                     `json:"group"`
		Pattern     []string                   `json:"pattern"`
		Key         map[string]json.RawMessage `json:"key"`
		Ingredients []json.RawMessage          `json:"ingredients"`
		Ingredient  json.RawMessage            `json:"ingredient"`
		Result      json.RawMessage            `json:"result"`
		Experience  float64                    `json:"experience"`
		CookingTime int32                      `json:"cookingtime"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return fmt.Errorf("解析配方 %s：%w", id, err)
	}
	recipeType := r1610LowerASCII(r1610TrimSpace(doc.Type))
	if strings.IndexByte(recipeType, ':') < 0 {
		recipeType = "minecraft:" + recipeType
	}
	resultID, resultCount, ok := parseRecipeResult(doc.Result)
	if !ok {
		return nil
	}

	switch recipeType {
	case "minecraft:crafting_shaped":
		if len(doc.Pattern) == 0 || len(doc.Pattern) > 3 {
			return nil
		}
		width := 0
		for _, row := range doc.Pattern {
			if len(row) > width {
				width = len(row)
			}
		}
		if width == 0 || width > 3 {
			return nil
		}
		height := len(doc.Pattern)
		cells := make([]int32, width*height)
		ingredients := make([]registry.Ingredient, 0, len(doc.Key))
		var keyToIdx [256]int32 // 0 = unset, otherwise idx+1
		for rIdx, row := range doc.Pattern {
			for cIdx := 0; cIdx < width; cIdx++ {
				cellIdx := rIdx*width + cIdx
				if cIdx >= len(row) || row[cIdx] == ' ' {
					cells[cellIdx] = -1
					continue
				}
				ch := row[cIdx]
				idxPlus1 := keyToIdx[ch]
				if idxPlus1 == 0 {
					rawIng, found := doc.Key[string(ch)]
					if !found {
						return nil
					}
					ing := parseRecipeIngredient(rawIng)
					if len(ing) == 0 {
						return nil
					}
					idxPlus1 = int32(len(ingredients)) + 1
					ingredients = append(ingredients, ing)
					keyToIdx[ch] = idxPlus1
				}
				cells[cellIdx] = idxPlus1 - 1
			}
		}
		delete(shapelessOut, id)
		shapedOut[id] = registry.ShapedRecipe{
			Name:        id,
			Group:       doc.Group,
			Width:       int32(width),
			Height:      int32(height),
			Cells:       cells,
			Ingredients: ingredients,
			Result:      resultID,
			ResultCount: resultCount,
		}

	case "minecraft:crafting_shapeless":
		if len(doc.Ingredients) == 0 || len(doc.Ingredients) > 9 {
			return nil
		}
		ingredients := make([]registry.Ingredient, 0, len(doc.Ingredients))
		for _, rawIng := range doc.Ingredients {
			ing := parseRecipeIngredient(rawIng)
			if len(ing) == 0 {
				return nil
			}
			ingredients = append(ingredients, ing)
		}
		delete(shapedOut, id)
		shapelessOut[id] = registry.ShapelessRecipe{
			Name:        id,
			Group:       doc.Group,
			Ingredients: ingredients,
			Result:      resultID,
			ResultCount: resultCount,
		}

	case "minecraft:smelting", "minecraft:blasting", "minecraft:smoking", "minecraft:campfire_cooking":
		ing := parseRecipeIngredient(doc.Ingredient)
		if len(ing) == 0 {
			return nil
		}
		var kind registry.CookingKind
		defaultTime := int32(200)
		switch recipeType {
		case "minecraft:smelting":
			kind = registry.CookingSmelting
		case "minecraft:blasting":
			kind = registry.CookingBlasting
			defaultTime = 100
		case "minecraft:smoking":
			kind = registry.CookingSmoking
			defaultTime = 100
		case "minecraft:campfire_cooking":
			kind = registry.CookingCampfire
			defaultTime = 600
		}
		cookTime := doc.CookingTime
		if cookTime <= 0 {
			cookTime = defaultTime
		} else if cookTime > maxRecipeCookTime {
			cookTime = maxRecipeCookTime
		}
		exp := doc.Experience
		if math.IsNaN(exp) || math.IsInf(exp, 0) || exp < 0 {
			exp = 0
		}
		cookingOut[id] = registry.CookingRecipe{
			Name:        id,
			Group:       doc.Group,
			Kind:        kind,
			Ingredient:  ing,
			Result:      resultID,
			ResultCount: resultCount,
			Experience:  exp,
			CookTime:    cookTime,
		}
	}
	return nil
}

func parseRecipeResult(raw json.RawMessage) (int32, int32, bool) {
	if len(raw) == 0 {
		return 0, 0, false
	}
	if raw[0] == '"' {
		if asStr, ok := r1609ParseSimpleJSONString(raw); ok {
			id, ok := resolveRecipeItemID(asStr)
			return id, 1, ok
		}
		var asStr string
		if err := json.Unmarshal(raw, &asStr); err == nil {
			id, ok := resolveRecipeItemID(asStr)
			return id, 1, ok
		}
		return 0, 0, false
	}
	var obj struct {
		ID    string `json:"id"`
		Item  string `json:"item"`
		Count int32  `json:"count"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return 0, 0, false
	}
	name := obj.ID
	if name == "" {
		name = obj.Item
	}
	id, ok := resolveRecipeItemID(name)
	if !ok {
		return 0, 0, false
	}
	count := obj.Count
	if count <= 0 {
		count = 1
	} else if count > maxRecipeResultCount {
		count = maxRecipeResultCount
	}
	return id, count, true
}

const (
	maxRecipeResultCount     = 64
	maxRecipeIngredientDepth = 8
	maxRecipeIngredientIDs   = 4096
)

func resolveRecipeItemID(name string) (int32, bool) {
	name = r1610LowerASCII(r1610TrimSpace(name))
	if name == "" {
		return 0, false
	}
	if strings.IndexByte(name, ':') < 0 {
		name = "minecraft:" + name
	}
	id, err := registry.ItemID(name)
	return id, err == nil
}

func parseRecipeIngredient(raw json.RawMessage) registry.Ingredient {
	if len(raw) > 0 && raw[0] == '"' {
		s, ok := r1609ParseSimpleJSONString(raw)
		if !ok {
			if err := json.Unmarshal(raw, &s); err == nil {
				ok = true
			}
		}
		if ok {
			s = r1610LowerASCII(r1610TrimSpace(s))
			if s == "" {
				return nil
			}
			if s[0] != '#' {
				if id, ok := resolveRecipeItemID(s); ok && id != 0 {
					return registry.Ingredient{id}
				}
				return nil
			}
		}
	}
	seen := make(map[int32]struct{})
	ids := parseRecipeIngredientDepth(raw, 0, seen)
	if len(ids) > 1 {
		sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	}
	return ids
}

func parseRecipeIngredientDepth(raw json.RawMessage, depth int, seen map[int32]struct{}) []int32 {
	if len(raw) == 0 || depth > maxRecipeIngredientDepth || len(seen) >= maxRecipeIngredientIDs {
		return nil
	}
	var ids []int32
	addUnique := func(id int32) {
		if id == 0 || len(seen) >= maxRecipeIngredientIDs {
			return
		}
		if _, dup := seen[id]; dup {
			return
		}
		seen[id] = struct{}{}
		ids = append(ids, id)
	}
	addString := func(s string) {
		s = r1610LowerASCII(r1610TrimSpace(s))
		if s == "" {
			return
		}
		if strings.HasPrefix(s, "#") {
			tag := s[1:]
			if strings.IndexByte(tag, ':') < 0 {
				tag = "minecraft:" + tag
			}
			for _, id := range registry.SyncTagEntries("minecraft:item", tag) {
				addUnique(id)
			}
			return
		}
		if id, ok := resolveRecipeItemID(s); ok {
			addUnique(id)
		}
	}

	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		addString(s)
		return ids
	}
	var arr []json.RawMessage
	if err := json.Unmarshal(raw, &arr); err == nil {
		for _, elem := range arr {
			if len(seen) >= maxRecipeIngredientIDs {
				break
			}
			ids = append(ids, parseRecipeIngredientDepth(elem, depth+1, seen)...)
		}
		return ids
	}
	var obj struct {
		Item string `json:"item"`
		Tag  string `json:"tag"`
	}
	if err := json.Unmarshal(raw, &obj); err == nil {
		if obj.Item != "" {
			addString(obj.Item)
		}
		if obj.Tag != "" {
			addString("#" + strings.TrimPrefix(obj.Tag, "#"))
		}
	}
	return ids
}
