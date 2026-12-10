//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 进度（advancement）数据加载与玩家进度（S2.11-14/19）。
//
// 本文件提供数据与进度基础：解析数据包中的进度定义、按 Server 惰性
// 加载注册表，并在会话上记录条件完成状态。玩家击杀生物时，击杀触发器
// （player_killed_entity/kill_entity）授予匹配条件并发放 experience、loot
// 奖励；玩家进度写入 players.json 并在进入世界时恢复（见 players_file.go）。
// 本阶段不发送进度或经验数据包、不发放配方/函数奖励；/advancement
// grant|revoke 命令见 commands_advancement.go。
//
// 支持的目录布局：
//
//	<world>/datapacks/<pack>/data/<namespace>/advancement/**/*.json
//
// 进度 ID 为 <namespace>:<相对 advancement 目录的路径去 .json>。
// 已知限制：与 functions.go 相同，只读取未压缩的数据包目录，.zip/.jar
// 形式的数据包被忽略；父进度必须由同一批已加载的数据包提供，本阶段
// 没有内置原版进度数据，引用 minecraft:story/root 等原版父进度会报错。

const (
	advancementFrameTask      = "task"
	advancementFrameGoal      = "goal"
	advancementFrameChallenge = "challenge"
)

// advancement 是解析后的进度定义；加载完成后不再修改。
type advancement struct {
	ID           string
	Parent       string
	Display      *advancementDisplay
	Criteria     map[string]advancementCriterion
	Requirements advancementRequirements
	Rewards      advancementRewards
}

// advancementDisplay 是进度的展示信息。Title/Description 保留原始 JSON
// 文本组件，本阶段不做文本求值。
type advancementDisplay struct {
	Title          json.RawMessage
	Description    json.RawMessage
	Icon           advancementIcon
	Frame          string
	Background     string
	ShowToast      bool
	AnnounceToChat bool
	Hidden         bool
}

// advancementIcon 是展示图标；Count 缺省（或非正）时为 1。
type advancementIcon struct {
	Item  string
	Count int32
}

// advancementCriterion 是一个条件定义；Conditions 保留原始 JSON，本阶段
// 不做条件求值。
type advancementCriterion struct {
	Trigger    string
	Conditions json.RawMessage
}

// advancementRequirements 是进度完成条件：
//   - All 对应扁平 []string：列出的条件必须全部完成（AND）；
//   - Groups 对应 [][]string：组内条件全部完成（AND），任一组满足即可
//     （OR-of-AND）。
//
// 二者互斥。JSON 缺少 requirements 或给出空数组时按“全部条件都完成”
// 处理，此时 All 在解析阶段被填充为全部条件名。
type advancementRequirements struct {
	All    []string
	Groups [][]string
}

// advancementRewards 是进度奖励；Experience 与 Loot 在进度新完成时由击杀
// 触发器发放，Recipes 会解锁玩家的配方书条目。Function 本阶段只保留数据；
// Function 为单个函数 ID（不支持新版本的多函数列表形式）。
type advancementRewards struct {
	Experience int32
	Recipes    []string
	Loot       []string
	Function   string
}

// advancementRegistry 是按 Server 惰性加载的进度注册表；零值可用。
type advancementRegistry struct {
	mu      sync.Mutex
	entries map[string]*advancement
	loaded  bool
	loadErr error
}

// advancementProgressRecord 是玩家进度在 players.json 中的持久化条目：
// 只保存已完成的条件；未完成或未知条件不写入。
type advancementProgressRecord struct {
	ID       string   `json:"id"`
	Criteria []string `json:"criteria"`
}

// advancementJSON 是进度文件的解码中间结构（未知字段被忽略）。
type advancementJSON struct {
	Display      *advancementDisplayJSON             `json:"display"`
	Parent       string                              `json:"parent"`
	Criteria     map[string]advancementCriterionJSON `json:"criteria"`
	Requirements json.RawMessage                     `json:"requirements"`
	Rewards      advancementRewardsJSON              `json:"rewards"`
}

type advancementDisplayJSON struct {
	Title          json.RawMessage      `json:"title"`
	Description    json.RawMessage      `json:"description"`
	Icon           *advancementIconJSON `json:"icon"`
	Frame          string               `json:"frame"`
	Background     string               `json:"background"`
	ShowToast      *bool                `json:"show_toast"`
	AnnounceToChat *bool                `json:"announce_to_chat"`
	Hidden         bool                 `json:"hidden"`
}

type advancementIconJSON struct {
	Item  string `json:"item"`
	Count int32  `json:"count"`
}

type advancementCriterionJSON struct {
	Trigger    string          `json:"trigger"`
	Conditions json.RawMessage `json:"conditions"`
}

type advancementRewardsJSON struct {
	Experience int32    `json:"experience"`
	Recipes    []string `json:"recipes"`
	Loot       []string `json:"loot"`
	Function   string   `json:"function"`
}

// normalizeAdvancementID 规范化进度 ID：去除空白、转小写；缺少命名空间
// 时补 minecraft:。空字符串保持空（表示没有 parent）。
func normalizeAdvancementID(id string) string {
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" || strings.Contains(id, ":") {
		return id
	}
	return "minecraft:" + id
}

// parseAdvancement 解析单个进度文件。criteria 必填；display 存在时要求
// title/description/icon.item 齐全；requirements 引用的条件必须存在。
func parseAdvancement(id string, data []byte) (*advancement, error) {
	var wire advancementJSON
	if err := json.Unmarshal(data, &wire); err != nil {
		return nil, err
	}
	if len(wire.Criteria) == 0 {
		return nil, fmt.Errorf("缺少 criteria")
	}
	adv := &advancement{
		ID:     id,
		Parent: normalizeAdvancementID(wire.Parent),
		Rewards: advancementRewards{
			Experience: wire.Rewards.Experience,
			Recipes:    wire.Rewards.Recipes,
			Loot:       wire.Rewards.Loot,
			Function:   wire.Rewards.Function,
		},
	}
	adv.Criteria = make(map[string]advancementCriterion, len(wire.Criteria))
	names := make([]string, 0, len(wire.Criteria))
	for name, criterion := range wire.Criteria {
		name = strings.TrimSpace(name)
		trigger := strings.TrimSpace(criterion.Trigger)
		if name == "" {
			return nil, fmt.Errorf("criteria 含空条件名")
		}
		if trigger == "" {
			return nil, fmt.Errorf("条件 %q 缺少 trigger", name)
		}
		if _, exists := adv.Criteria[name]; exists {
			return nil, fmt.Errorf("条件 %q 重复", name)
		}
		adv.Criteria[name] = advancementCriterion{Trigger: trigger, Conditions: criterion.Conditions}
		names = append(names, name)
	}
	sort.Strings(names)
	if wire.Display != nil {
		display, err := parseAdvancementDisplay(wire.Display)
		if err != nil {
			return nil, err
		}
		adv.Display = display
	}
	requirements, err := parseAdvancementRequirements(wire.Requirements, adv.Criteria, names)
	if err != nil {
		return nil, err
	}
	adv.Requirements = requirements
	return adv, nil
}

// parseAdvancementDisplay 解析展示信息并应用原版默认值：frame 缺省为
// task，show_toast/announce_to_chat 缺省为 true，icon.count 缺省为 1。
func parseAdvancementDisplay(wire *advancementDisplayJSON) (*advancementDisplay, error) {
	if wire.Icon == nil || strings.TrimSpace(wire.Icon.Item) == "" {
		return nil, fmt.Errorf("display.icon.item 不能为空")
	}
	if !advancementTextPresent(wire.Title) {
		return nil, fmt.Errorf("display.title 不能为空")
	}
	if !advancementTextPresent(wire.Description) {
		return nil, fmt.Errorf("display.description 不能为空")
	}
	frame := strings.TrimSpace(wire.Frame)
	if frame == "" {
		frame = advancementFrameTask
	}
	switch frame {
	case advancementFrameTask, advancementFrameGoal, advancementFrameChallenge:
	default:
		return nil, fmt.Errorf("display.frame %q 无效", wire.Frame)
	}
	count := wire.Icon.Count
	if count <= 0 {
		count = 1
	}
	display := &advancementDisplay{
		Title:          wire.Title,
		Description:    wire.Description,
		Icon:           advancementIcon{Item: strings.TrimSpace(wire.Icon.Item), Count: count},
		Frame:          frame,
		Background:     strings.TrimSpace(wire.Background),
		ShowToast:      true,
		AnnounceToChat: true,
		Hidden:         wire.Hidden,
	}
	if wire.ShowToast != nil {
		display.ShowToast = *wire.ShowToast
	}
	if wire.AnnounceToChat != nil {
		display.AnnounceToChat = *wire.AnnounceToChat
	}
	return display, nil
}

// advancementTextPresent 报告原始 JSON 文本组件是否存在（null 视为缺失）。
func advancementTextPresent(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) > 0 && !bytes.Equal(trimmed, []byte("null"))
}

// parseAdvancementRequirements 解析 requirements 的两种形状。默认值
// defaultNames 为全部条件名（按名称排序，保证确定性）。
func parseAdvancementRequirements(raw json.RawMessage, criteria map[string]advancementCriterion, defaultNames []string) (advancementRequirements, error) {
	var requirements advancementRequirements
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		requirements.All = append([]string(nil), defaultNames...)
		return requirements, nil
	}
	var items []json.RawMessage
	if err := json.Unmarshal(trimmed, &items); err != nil {
		return advancementRequirements{}, fmt.Errorf("requirements 必须是字符串数组或字符串数组的数组: %w", err)
	}
	if len(items) == 0 {
		requirements.All = append([]string(nil), defaultNames...)
		return requirements, nil
	}
	if bytes.HasPrefix(bytes.TrimSpace(items[0]), []byte{'"'}) {
		requirements.All = make([]string, 0, len(items))
		for _, item := range items {
			var name string
			if err := json.Unmarshal(item, &name); err != nil {
				return advancementRequirements{}, fmt.Errorf("requirements 不能混用字符串与数组")
			}
			name = strings.TrimSpace(name)
			if err := validateAdvancementCriterionName(name, criteria); err != nil {
				return advancementRequirements{}, err
			}
			requirements.All = append(requirements.All, name)
		}
		return requirements, nil
	}
	requirements.Groups = make([][]string, 0, len(items))
	for _, item := range items {
		var group []string
		if err := json.Unmarshal(item, &group); err != nil {
			return advancementRequirements{}, fmt.Errorf("requirements 不能混用字符串与数组")
		}
		if len(group) == 0 {
			return advancementRequirements{}, fmt.Errorf("requirements 包含空分组")
		}
		for i, name := range group {
			name = strings.TrimSpace(name)
			if err := validateAdvancementCriterionName(name, criteria); err != nil {
				return advancementRequirements{}, err
			}
			group[i] = name
		}
		requirements.Groups = append(requirements.Groups, group)
	}
	return requirements, nil
}

// validateAdvancementCriterionName 校验 requirements 引用的条件名。
func validateAdvancementCriterionName(name string, criteria map[string]advancementCriterion) error {
	if name == "" {
		return fmt.Errorf("requirements 含空条件名")
	}
	if _, ok := criteria[name]; !ok {
		return fmt.Errorf("requirements 引用了不存在的条件 %q", name)
	}
	return nil
}

// requirementsMet 报告给定已完成条件下进度是否完成。Groups 非空时按
// OR-of-AND 求值；否则按 All 的 AND 列表求值。
func (a *advancement) requirementsMet(progress map[string]bool) bool {
	if len(a.Requirements.Groups) > 0 {
		for _, group := range a.Requirements.Groups {
			if advancementGroupMet(group, progress) {
				return true
			}
		}
		return false
	}
	return advancementGroupMet(a.Requirements.All, progress)
}

// advancementGroupMet 报告一个 AND 分组是否全部完成；空分组不满足。
func advancementGroupMet(group []string, progress map[string]bool) bool {
	if len(group) == 0 {
		return false
	}
	for _, name := range group {
		if !progress[name] {
			return false
		}
	}
	return true
}

// readAdvancementDatapack 扫描 root/datapacks 下的全部进度定义并解析
// parent 引用。缺失 datapacks 目录视为空注册表。
func readAdvancementDatapack(root string) (map[string]*advancement, error) {
	advancements := make(map[string]*advancement)
	datapacksDir := filepath.Join(root, "datapacks")
	packs, err := os.ReadDir(datapacksDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return advancements, nil
		}
		return nil, err
	}
	for _, pack := range packs {
		// 仅支持未压缩数据包目录；.zip/.jar 形式的数据包被忽略。
		if !pack.IsDir() {
			continue
		}
		if err := readAdvancementPack(filepath.Join(datapacksDir, pack.Name()), advancements); err != nil {
			return nil, err
		}
	}
	if err := validateAdvancementParents(advancements); err != nil {
		return nil, err
	}
	return advancements, nil
}

// readAdvancementPack 读取单个数据包的 data/<namespace> 目录。
func readAdvancementPack(packDir string, advancements map[string]*advancement) error {
	dataDir := filepath.Join(packDir, "data")
	namespaces, err := os.ReadDir(dataDir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, namespace := range namespaces {
		if !namespace.IsDir() {
			continue
		}
		if err := readAdvancementNamespace(filepath.Join(dataDir, namespace.Name()), namespace.Name(), advancements); err != nil {
			return err
		}
	}
	return nil
}

// readAdvancementNamespace 递归读取 <namespace>/advancement 下的 .json 文件。
// 同一 ID 出现在多个数据包时，后扫描的数据包覆盖先扫描的；os.ReadDir 按
// 名称排序，因此字典序靠后的数据包优先。
func readAdvancementNamespace(namespaceDir, namespace string, advancements map[string]*advancement) error {
	advancementDir := filepath.Join(namespaceDir, "advancement")
	return filepath.WalkDir(advancementDir, func(path string, entry fs.DirEntry, err error) error {
		if err != nil {
			if path == advancementDir && errors.Is(err, fs.ErrNotExist) {
				return nil
			}
			return err
		}
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			return nil
		}
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(advancementDir, path)
		if err != nil {
			return err
		}
		id := normalizeAdvancementID(namespace + ":" + strings.TrimSuffix(filepath.ToSlash(rel), ".json"))
		adv, err := parseAdvancement(id, data)
		if err != nil {
			return fmt.Errorf("解析进度 %s: %w", path, err)
		}
		advancements[id] = adv
		return nil
	})
}

// validateAdvancementParents 校验 parent 引用存在且没有循环。按 ID 排序
// 遍历，保证错误信息确定。
func validateAdvancementParents(advancements map[string]*advancement) error {
	const (
		advancementVisiting = 1
		advancementVisited  = 2
	)
	state := make(map[string]uint8, len(advancements))
	var visit func(id string) error
	visit = func(id string) error {
		switch state[id] {
		case advancementVisiting:
			return fmt.Errorf("进度 %q 的 parent 链存在循环引用", id)
		case advancementVisited:
			return nil
		}
		state[id] = advancementVisiting
		adv := advancements[id]
		if adv.Parent != "" {
			if _, ok := advancements[adv.Parent]; !ok {
				return fmt.Errorf("进度 %q 的 parent %q 不存在", adv.ID, adv.Parent)
			}
			if err := visit(adv.Parent); err != nil {
				return err
			}
		}
		state[id] = advancementVisited
		return nil
	}
	ids := make([]string, 0, len(advancements))
	for id := range advancements {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if err := visit(id); err != nil {
			return err
		}
	}
	return nil
}

// loadAdvancementDatapack 读取 root/datapacks 下的全部进度并替换当前
// 注册表；加载失败时保留旧注册表并缓存错误。
func (s *Server) loadAdvancementDatapack(root string) error {
	entries, err := readAdvancementDatapack(root)
	registry := &s.advancements
	registry.mu.Lock()
	defer registry.mu.Unlock()
	registry.loaded = true
	registry.loadErr = err
	if err != nil {
		return err
	}
	registry.entries = entries
	return nil
}

// ensureAdvancementsLoaded 在首次访问进度时惰性加载注册表；加载失败会
// 缓存错误，避免每次调用都重新扫描磁盘。
func (s *Server) ensureAdvancementsLoaded() error {
	registry := &s.advancements
	registry.mu.Lock()
	loaded, loadErr := registry.loaded, registry.loadErr
	registry.mu.Unlock()
	if loaded {
		return loadErr
	}
	return s.loadAdvancementDatapack(s.config.WorldDir)
}

// advancementByID 按 ID 查找进度；ID 会被规范化。
func (s *Server) advancementByID(id string) (*advancement, bool) {
	normalized := normalizeAdvancementID(id)
	if normalized == "" {
		return nil, false
	}
	if err := s.ensureAdvancementsLoaded(); err != nil {
		return nil, false
	}
	registry := &s.advancements
	registry.mu.Lock()
	defer registry.mu.Unlock()
	adv, ok := registry.entries[normalized]
	return adv, ok
}

// grantAdvancementCriterion 将一个条件标记为已完成。返回 true 表示本次
// 调用使进度从未完成变为完成（newly completed）；未知进度/条件、重复
// 授予或仍未满足 requirements 时返回 false。
func (s *Server) grantAdvancementCriterion(player *session, advancementID, criterion string) bool {
	if player == nil {
		return false
	}
	adv, ok := s.advancementByID(advancementID)
	if !ok {
		return false
	}
	criterion = strings.TrimSpace(criterion)
	if _, ok := adv.Criteria[criterion]; !ok {
		return false
	}
	player.stateMu.Lock()
	defer player.stateMu.Unlock()
	if player.advancementProgress == nil {
		player.advancementProgress = make(map[string]map[string]bool)
	}
	progress := player.advancementProgress[adv.ID]
	if progress == nil {
		progress = make(map[string]bool)
		player.advancementProgress[adv.ID] = progress
	}
	if progress[criterion] {
		return false
	}
	wasCompleted := adv.requirementsMet(progress)
	progress[criterion] = true
	return !wasCompleted && adv.requirementsMet(progress)
}

// grantAdvancement 将进度的全部条件标记为已完成。
func (s *Server) grantAdvancement(player *session, advancementID string) {
	if player == nil {
		return
	}
	adv, ok := s.advancementByID(advancementID)
	if !ok {
		return
	}
	progress := make(map[string]bool, len(adv.Criteria))
	for name := range adv.Criteria {
		progress[name] = true
	}
	player.stateMu.Lock()
	defer player.stateMu.Unlock()
	if player.advancementProgress == nil {
		player.advancementProgress = make(map[string]map[string]bool)
	}
	player.advancementProgress[adv.ID] = progress
}

// revokeAdvancementCriterion 清除玩家在该进度上单个条件的完成状态；
// 该进度已无任何完成条件时移除其进度条目。
func (s *Server) revokeAdvancementCriterion(player *session, advancementID, criterion string) {
	if player == nil {
		return
	}
	adv, ok := s.advancementByID(advancementID)
	if !ok {
		return
	}
	criterion = strings.TrimSpace(criterion)
	if _, ok := adv.Criteria[criterion]; !ok {
		return
	}
	player.stateMu.Lock()
	defer player.stateMu.Unlock()
	progress := player.advancementProgress[adv.ID]
	if progress == nil {
		return
	}
	delete(progress, criterion)
	if len(progress) == 0 {
		delete(player.advancementProgress, adv.ID)
	}
}

// revokeAdvancement 清除玩家在该进度上的全部条件完成状态。
func (s *Server) revokeAdvancement(player *session, advancementID string) {
	if player == nil {
		return
	}
	adv, ok := s.advancementByID(advancementID)
	if !ok {
		return
	}
	player.stateMu.Lock()
	delete(player.advancementProgress, adv.ID)
	player.stateMu.Unlock()
}

// advancementCompleted 报告玩家是否已满足该进度的全部完成条件。
func (s *Server) advancementCompleted(player *session, advancementID string) bool {
	if player == nil {
		return false
	}
	adv, ok := s.advancementByID(advancementID)
	if !ok {
		return false
	}
	player.stateMu.Lock()
	completed := adv.requirementsMet(player.advancementProgress[adv.ID])
	player.stateMu.Unlock()
	return completed
}

// storedAdvancementProgressLocked 把玩家进度转为 players.json 条目：
// 只保留已完成的条件，按 id/条件名排序保证输出确定。调用方必须持有
// player.stateMu。
func storedAdvancementProgressLocked(player *session) []advancementProgressRecord {
	if player == nil || len(player.advancementProgress) == 0 {
		return nil
	}
	ids := make([]string, 0, len(player.advancementProgress))
	for id := range player.advancementProgress {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	out := make([]advancementProgressRecord, 0, len(ids))
	for _, id := range ids {
		progress := player.advancementProgress[id]
		criteria := make([]string, 0, len(progress))
		for name, completed := range progress {
			if completed {
				criteria = append(criteria, name)
			}
		}
		if len(criteria) == 0 {
			continue
		}
		sort.Strings(criteria)
		out = append(out, advancementProgressRecord{ID: id, Criteria: criteria})
	}
	return out
}

// restoreAdvancementProgress 从 players.json 条目恢复已完成的进度条件。
// 数据包可能已删除或改名：未知进度 ID 与未知条件直接丢弃，重复条件
// 合并；旧记录没有该字段时 entries 为空，保持无进度。
func restoreAdvancementProgress(server *Server, player *session, entries []advancementProgressRecord) {
	if server == nil || player == nil || len(entries) == 0 {
		return
	}
	restored := make(map[string]map[string]bool)
	for _, entry := range entries {
		adv, ok := server.advancementByID(entry.ID)
		if !ok {
			continue
		}
		for _, name := range entry.Criteria {
			name = strings.TrimSpace(name)
			if _, ok := adv.Criteria[name]; !ok {
				continue
			}
			progress := restored[adv.ID]
			if progress == nil {
				progress = make(map[string]bool)
				restored[adv.ID] = progress
			}
			progress[name] = true
		}
	}
	if len(restored) == 0 {
		return
	}
	player.stateMu.Lock()
	if player.advancementProgress == nil {
		player.advancementProgress = make(map[string]map[string]bool, len(restored))
	}
	for id, progress := range restored {
		player.advancementProgress[id] = progress
	}
	player.stateMu.Unlock()
}

// awardAdvancementRewards 发放进度新完成时的奖励：经验、配方解锁与
// rewards.loot，顺序与原版 AdvancementRewards.grant 一致。战利品表按
// rollLootTable 抽取（原版 ADVANCEMENT_REWARD 上下文没有额外实体/方块
// 参数），未注册的战利品表静默跳过（数据包可能引用本阶段尚未支持的原版
// 战利品表）；未注册的配方同样静默跳过（见 unlockRecipeForPlayer）；
// function 奖励本阶段不发放。
func (s *Server) awardAdvancementRewards(player *session, adv *advancement) {
	if s == nil || player == nil || adv == nil {
		return
	}
	if experience := adv.Rewards.Experience; experience > 0 {
		player.addExperience(experience)
	}
	for _, recipeID := range adv.Rewards.Recipes {
		s.unlockRecipeForPlayer(player, recipeID)
	}
	for _, tableID := range adv.Rewards.Loot {
		table, ok := s.lootTableByID(tableID)
		if !ok {
			continue
		}
		for _, stack := range rollLootTable(s, table, lootRollContext{}) {
			s.giveAdvancementLoot(player, stack)
		}
	}
}

// giveAdvancementLoot 把一件奖励物品放入玩家物品栏并同步变更槽位；
// 放不下的部分掉落在玩家脚边。
func (s *Server) giveAdvancementLoot(player *session, stack item.Stack) {
	if s == nil || player == nil || stack.IsEmpty() {
		return
	}
	remaining, changed := player.inventory.Add(stack)
	for _, slot := range changed {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(nil)))
	}
	if remaining <= 0 {
		return
	}
	stack.Count = remaining
	s.dropItemFromPlayerStack(player, stack)
}

// 击杀类触发器名称。原版 player_killed_entity 在玩家击杀生物时触发；
// kill_entity 的 conditions 形状与之相同，一并支持。
const (
	advancementTriggerPlayerKilledEntityName = "minecraft:player_killed_entity"
	advancementTriggerKillEntityName         = "minecraft:kill_entity"
)

// advancementTriggerKillEntity 扫描已加载进度中触发类型为击杀触发器的条件，
// 把匹配 entityName 的条件授予玩家。新完成的进度按 rewards 发放经验与
// 战利品奖励（只更新服务端状态与物品栏，不发送进度数据包）。
//
// conditions 只支持可静态判定的简单形状：缺省/空对象匹配任意击杀；entity
// 为实体类型字符串、{"type":...}、{"tag":...} 或带 # 前缀的标签，以及
// entity_properties 谓词的单元素数组。其余形状（NBT、位置、多个战利品条件
// 等）保守地视为不匹配，避免错误授予。已授予的条件不会重复授予或重复发奖。
func advancementTriggerKillEntity(server *Server, player *session, entityName string) {
	if server == nil || player == nil {
		return
	}
	entityName = normalizeAdvancementID(entityName)
	if entityName == "" {
		return
	}
	if err := server.ensureAdvancementsLoaded(); err != nil {
		return
	}
	type killCriterion struct {
		advancement *advancement
		name        string
	}
	var matches []killCriterion
	registryState := &server.advancements
	registryState.mu.Lock()
	entries := make([]*advancement, 0, len(registryState.entries))
	for _, adv := range registryState.entries {
		entries = append(entries, adv)
	}
	registryState.mu.Unlock()
	sort.Slice(entries, func(i, j int) bool { return entries[i].ID < entries[j].ID })
	for _, adv := range entries {
		names := make([]string, 0, len(adv.Criteria))
		for name := range adv.Criteria {
			names = append(names, name)
		}
		sort.Strings(names)
		for _, name := range names {
			criterion := adv.Criteria[name]
			if !advancementIsKillTrigger(criterion.Trigger) {
				continue
			}
			if !advancementKillConditionsMatchEntity(criterion.Conditions, entityName) {
				continue
			}
			matches = append(matches, killCriterion{advancement: adv, name: name})
		}
	}
	for _, match := range matches {
		if server.grantAdvancementCriterion(player, match.advancement.ID, match.name) {
			server.awardAdvancementRewards(player, match.advancement)
		}
	}
}

// advancementIsKillTrigger 报告触发器是否为支持的击杀触发器。
func advancementIsKillTrigger(trigger string) bool {
	switch normalizeAdvancementID(trigger) {
	case advancementTriggerPlayerKilledEntityName, advancementTriggerKillEntityName:
		return true
	default:
		return false
	}
}

// advancementKillConditionsMatchEntity 报告击杀触发器的 conditions 是否匹配
// 被击杀的实体类型。未知条件形状返回 false。
func advancementKillConditionsMatchEntity(raw json.RawMessage, entityName string) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var conditions map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &conditions); err != nil {
		return false
	}
	if len(conditions) == 0 {
		return true
	}
	entityRaw, ok := conditions["entity"]
	if !ok || len(conditions) != 1 {
		return false
	}
	return advancementEntityPredicateMatches(entityRaw, entityName)
}

// advancementEntityPredicateMatches 解析 conditions.entity 支持的简单谓词
// 形状；无法静态判定的字段一律返回 false。
func advancementEntityPredicateMatches(raw json.RawMessage, entityName string) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	switch trimmed[0] {
	case '"':
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return false
		}
		return advancementEntityTypeMatches(value, entityName)
	case '[':
		var list []json.RawMessage
		if err := json.Unmarshal(trimmed, &list); err != nil || len(list) != 1 {
			return false
		}
		return advancementEntityPredicateMatches(list[0], entityName)
	case '{':
		var object map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &object); err != nil {
			return false
		}
		if len(object) == 0 {
			return true
		}
		if conditionRaw, ok := object["condition"]; ok {
			for key := range object {
				switch key {
				case "condition", "entity", "predicate":
				default:
					return false
				}
			}
			var condition string
			if err := json.Unmarshal(conditionRaw, &condition); err != nil ||
				normalizeAdvancementID(condition) != "minecraft:entity_properties" {
				return false
			}
			if entityRaw, ok := object["entity"]; ok {
				var target string
				if err := json.Unmarshal(entityRaw, &target); err != nil {
					return false
				}
				switch strings.TrimSpace(target) {
				case "", "this":
				default:
					return false
				}
			}
			predicateRaw, ok := object["predicate"]
			if !ok {
				return true
			}
			return advancementEntityPredicateFieldsMatch(predicateRaw, entityName)
		}
		return advancementEntityPredicateFieldsMatch(trimmed, entityName)
	default:
		return false
	}
}

// advancementEntityPredicateFieldsMatch 匹配实体谓词中的 type/tag 字段；
// 其他字段（NBT、位置、装备等）本阶段无法求值，视为不匹配。
func advancementEntityPredicateFieldsMatch(raw json.RawMessage, entityName string) bool {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(raw, &fields); err != nil {
		return false
	}
	for key, value := range fields {
		switch key {
		case "type":
			var typeName string
			if err := json.Unmarshal(value, &typeName); err != nil {
				return false
			}
			if !advancementEntityTypeMatches(typeName, entityName) {
				return false
			}
		case "tag":
			var tag string
			if err := json.Unmarshal(value, &tag); err != nil {
				return false
			}
			if !advancementEntityTagMatches(tag, entityName) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementEntityTypeMatches 匹配实体类型字符串；# 前缀表示实体标签。
func advancementEntityTypeMatches(typeName, entityName string) bool {
	typeName = strings.TrimSpace(typeName)
	if typeName == "" {
		return true
	}
	if strings.HasPrefix(typeName, "#") {
		return advancementEntityTagMatches(strings.TrimPrefix(typeName, "#"), entityName)
	}
	return normalizeAdvancementID(typeName) == entityName
}

// advancementEntityTagMatches 匹配实体类型标签；空标签视为任意实体。
func advancementEntityTagMatches(tag, entityName string) bool {
	tag = normalizeAdvancementID(strings.TrimPrefix(strings.TrimSpace(tag), "#"))
	if tag == "" {
		return true
	}
	entityTypeID, ok := registry.StaticEntryID("minecraft:entity_type", entityName)
	if !ok {
		return false
	}
	return registry.EntityTypeInTag(tag, entityTypeID)
}
