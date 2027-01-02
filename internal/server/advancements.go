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
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 进度（advancement）数据加载与玩家进度（S2.11-14/19）。
//
// 本文件提供数据与进度基础：解析数据包中的进度定义、按 Server 惰性
// 加载注册表，并在会话上记录条件完成状态。玩家击杀生物时，击杀触发器
// （player_killed_entity/kill_entity）授予匹配条件并发放 experience、loot
// 奖励；玩家移动时，enter_block/location 触发器按脚下方块、维度与群系
// 授予匹配条件并发放同样的奖励。物品消耗（consume_item）、方块放置
// （placed_block）、驯服（tame_animal）、村民交易（villager_trade）、
// 入睡（slept_in_bed）、维度变化（changed_dimension）、发射弩
// （shot_crossbow）与引雷闪电（channeled_lightning）也走同一套授予/发奖
// 流程。玩家进度写入 players.json
// 并在进入世界时恢复（见 players_file.go）。进度变化会按需下发完整的
// Update Advancements 快照与增量包（见 advancement_packet.go）；新完成
// 进度发放经验/配方/战利品/函数奖励，并按 display.announce_to_chat
// 广播进度公告；/advancement grant|revoke 命令见 commands_advancement.go。
// 已知近似：完成时间使用下发时刻而非原版持久化的首次完成时刻。
//
// 支持的目录布局：
//
//	<world>/datapacks/<pack>/data/<namespace>/advancement/**/*.json
//
// 进度 ID 为 <namespace>:<相对 advancement 目录的路径去 .json>。
// 已知限制：与 functions.go 相同，只读取未压缩的数据包目录，.zip/.jar
// 形式的数据包被忽略；父进度必须由同一批已加载的数据包提供，本阶段
// 没有内置原版进度数据，引用 minecraft:story/root 等原版父进度会报错。
// placed_block 接入通用单方块放置、门/床/栅栏门、半砖合并与雪层叠加路径；
// 作物种植（种子/下界疣/可可豆等农业放置分支）暂不触发该进度。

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
// 文本组件，由 advancement_packet.go 编码为网络 NBT。X/Y 是进度树中的
// 布局坐标（原版 DisplayInfo 的 x/y，缺省 0）；根进度以无 parent 与
// 可选 background 标识。
type advancementDisplay struct {
	Title          json.RawMessage
	Description    json.RawMessage
	Icon           advancementIcon
	Frame          string
	Background     string
	ShowToast      bool
	AnnounceToChat bool
	Hidden         bool
	X              float32
	Y              float32
}

// advancementIcon 是展示图标；Count 缺省（或非正）时为 1。
type advancementIcon struct {
	Item  string
	Count int32
}

// advancementCriterion 是一个条件定义；Conditions 保留原始 JSON，由各
// 触发器按支持的简单形状求值（未知形状保守地不匹配）。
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

// advancementRewards 是进度奖励；Experience、Loot、Recipes 与 Function 在
// 进度新完成时由进度触发器发放。Function 为单个函数 ID（1.21.11 仍为
// 单函数字段，不支持列表形式），未知函数按原版静默跳过。
type advancementRewards struct {
	Experience int32
	Recipes    []string
	Loot       []string
	Function   string
}

// advancementCriterionRef 指向一个已加载进度的单个条件；进度加载完成后
// 不再修改，供按触发器建立的索引共享。
type advancementCriterionRef struct {
	advancement *advancement
	name        string
}

// advancementPosition 是位置类触发器上一次求值时的脚下方块与群系快照。
// dimKnown 区分“新会话尚未记录维度”与“真实维度变化”：setDimension 只把
// advancementPositionValid 置 false，保留旧维度快照，changed_dimension
// 触发器据此在下次位置更新时比较 from/to；snapshotSent 记录完整进度树
// 是否已下发（原版登录时下发一次），随位置快照保留以免维度切换重发。
type advancementPosition struct {
	dim          world.Dimension
	x, y, z      int
	biome        uint16
	biomeOK      bool
	dimKnown     bool
	snapshotSent bool
}

// advancementRegistry 是按 Server 惰性加载的进度注册表；零值可用。
// byTrigger 在加载时按规范化触发器名预索引条件，避免每个触发事件扫描
// 全部已加载进度。
type advancementRegistry struct {
	mu          sync.RWMutex
	entries     map[string]*advancement
	byTrigger   map[string][]advancementCriterionRef
	loaded      bool
	loadErr     error
	rewardDepth map[*session]int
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
	X              *float32             `json:"x"`
	Y              *float32             `json:"y"`
}

type advancementIconJSON struct {
	Item  string `json:"item"`
	ID    string `json:"id"`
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
	// Fast path: already trimmed, lowercase ASCII.
	if len(id) > 0 && id[0] > ' ' && id[len(id)-1] > ' ' {
		hasColon := false
		allClean := true
		for i := 0; i < len(id); i++ {
			c := id[i]
			if c >= 'A' && c <= 'Z' || c >= 0x80 {
				allClean = false
				break
			}
			if c == ':' {
				hasColon = true
			}
		}
		if allClean {
			if hasColon {
				return id
			}
			return "minecraft:" + id
		}
	}
	id = strings.ToLower(strings.TrimSpace(id))
	if id == "" || strings.Contains(id, ":") {
		return id
	}
	return "minecraft:" + id
}

const (
	maxAdvancementCriteria         = 256
	maxAdvancements                = 4096
	maxAdvancementFileBytes        = 4 << 20
	maxAdvancementRequirements     = 4096
	maxAdvancementRewardExperience = 100000
	maxAdvancementRewardLootTables = 16
	maxAdvancementRewardLootStacks = 64
	maxAdvancementRewardRecipes    = 64
	maxAdvancementRewardDepth      = 8
)

// parseAdvancement 解析单个进度文件。criteria 必填；display 存在时要求
// title/description/icon.item 齐全；requirements 引用的条件必须存在。
func parseAdvancement(id string, data []byte) (*advancement, error) {
	var wire advancementJSON
	if err := UnmarshalStrictJSON(data, &wire); err != nil {
		return nil, err
	}
	if len(wire.Criteria) == 0 {
		return nil, fmt.Errorf("缺少 criteria")
	}
	if len(wire.Criteria) > maxAdvancementCriteria {
		return nil, fmt.Errorf("criteria 数量超过上限 %d", maxAdvancementCriteria)
	}
	if len(wire.Rewards.Loot) > maxAdvancementRewardLootTables {
		return nil, fmt.Errorf("rewards.loot 数量超过上限 %d", maxAdvancementRewardLootTables)
	}
	if len(wire.Rewards.Recipes) > maxAdvancementRewardRecipes {
		return nil, fmt.Errorf("rewards.recipes 数量超过上限 %d", maxAdvancementRewardRecipes)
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
	slices.Sort(names)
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
	iconItem := ""
	if wire.Icon != nil {
		iconItem = strings.TrimSpace(wire.Icon.Item)
		if iconItem == "" {
			iconItem = strings.TrimSpace(wire.Icon.ID)
		}
	}
	if iconItem == "" {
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
		Icon:           advancementIcon{Item: iconItem, Count: count},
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
	if wire.X != nil {
		x := float64(*wire.X)
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("display.x 必须是有限数值")
		}
		display.X = *wire.X
	}
	if wire.Y != nil {
		y := float64(*wire.Y)
		if math.IsNaN(y) || math.IsInf(y, 0) {
			return nil, fmt.Errorf("display.y 必须是有限数值")
		}
		display.Y = *wire.Y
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
		if len(items) > maxAdvancementRequirements {
			return advancementRequirements{}, fmt.Errorf("requirements 数量超过上限 %d", maxAdvancementRequirements)
		}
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
	totalRefs := 0
	requirements.Groups = make([][]string, 0, len(items))
	for _, item := range items {
		var group []string
		if err := json.Unmarshal(item, &group); err != nil {
			return advancementRequirements{}, fmt.Errorf("requirements 不能混用字符串与数组")
		}
		if len(group) == 0 {
			return advancementRequirements{}, fmt.Errorf("requirements 包含空分组")
		}
		totalRefs += len(group)
		if totalRefs > maxAdvancementRequirements {
			return advancementRequirements{}, fmt.Errorf("requirements 引用总数超过上限 %d", maxAdvancementRequirements)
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
		packPath := filepath.Join(datapacksDir, pack.Name())
		if pack.IsDir() {
			if err := readAdvancementPack(packPath, advancements); err != nil {
				return nil, err
			}
		} else if isZipDatapackFile(pack.Name()) {
			if err := readAdvancementZipPack(packPath, advancements); err != nil {
				return nil, err
			}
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
		if entry.IsDir() || entry.Type()&os.ModeSymlink != 0 || !strings.HasSuffix(entry.Name(), ".json") {
			return nil
		}
		if len(advancements) >= maxAdvancements {
			return fmt.Errorf("进度数量超过上限 %d", maxAdvancements)
		}
		info, statErr := os.Lstat(path)
		if statErr != nil {
			return statErr
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > maxAdvancementFileBytes {
			return fmt.Errorf("进度文件 %s 超过大小上限 %d 字节", path, maxAdvancementFileBytes)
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
	slices.Sort(ids)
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
	registry.byTrigger = indexAdvancementCriteria(entries)
	return nil
}

// indexAdvancementCriteria 按规范化触发器名建立条件索引。遍历顺序按进度
// ID/条件名排序，保证同一事件中多个条件的授予与发奖顺序确定。
func indexAdvancementCriteria(entries map[string]*advancement) map[string][]advancementCriterionRef {
	index := make(map[string][]advancementCriterionRef)
	ids := make([]string, 0, len(entries))
	for id := range entries {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	var names []string
	for _, id := range ids {
		adv := entries[id]
		names = names[:0]
		if cap(names) < len(adv.Criteria) {
			names = make([]string, 0, len(adv.Criteria))
		}
		for name := range adv.Criteria {
			names = append(names, name)
		}
		slices.Sort(names)
		for _, name := range names {
			trigger := normalizeAdvancementID(adv.Criteria[name].Trigger)
			index[trigger] = append(index[trigger], advancementCriterionRef{advancement: adv, name: name})
		}
	}
	return index
}

// advancementCriteriaForTrigger 返回预索引的某个触发器的条件。注册表加载
// 失败时返回 nil；返回只读切片，元素指向加载后不再修改的进度。
func (s *Server) advancementCriteriaForTrigger(trigger string) []advancementCriterionRef {
	if s == nil {
		return nil
	}
	key := normalizeAdvancementID(trigger)
	registryState := &s.advancements
	registryState.mu.RLock()
	if registryState.loaded {
		var refs []advancementCriterionRef
		if registryState.loadErr == nil {
			refs = registryState.byTrigger[key]
		}
		registryState.mu.RUnlock()
		return refs
	}
	registryState.mu.RUnlock()
	if err := s.loadAdvancementDatapack(s.config.WorldDir); err != nil {
		return nil
	}
	registryState.mu.RLock()
	refs := registryState.byTrigger[key]
	registryState.mu.RUnlock()
	return refs
}

// ensureAdvancementsLoaded 在首次访问进度时惰性加载注册表；加载失败会
// 缓存错误，避免每次调用都重新扫描磁盘。
func (s *Server) ensureAdvancementsLoaded() error {
	registry := &s.advancements
	registry.mu.RLock()
	loaded, loadErr := registry.loaded, registry.loadErr
	registry.mu.RUnlock()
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
	registry.mu.RLock()
	defer registry.mu.RUnlock()
	adv, ok := registry.entries[normalized]
	return adv, ok
}

// grantAdvancementCriterion 将一个条件标记为已完成。返回 true 表示本次
// 调用使进度从未完成变为完成（newly completed）；未知进度/条件、重复
// 授予或仍未满足 requirements 时返回 false。状态变更前先确保客户端已
// 收到完整进度树，变更后下发增量条件状态（用于客户端 toast/界面）。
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
	s.ensureAdvancementSnapshot(player)
	player.stateMu.Lock()
	if player.advancementProgress == nil {
		player.advancementProgress = make(map[string]map[string]bool)
	}
	progress := player.advancementProgress[adv.ID]
	if progress == nil {
		progress = make(map[string]bool)
		player.advancementProgress[adv.ID] = progress
	}
	if progress[criterion] {
		player.stateMu.Unlock()
		return false
	}
	wasCompleted := adv.requirementsMet(progress)
	progress[criterion] = true
	completed := !wasCompleted && adv.requirementsMet(progress)
	snapshot := cloneAdvancementProgress(progress)
	player.stateMu.Unlock()
	s.sendAdvancementProgressUpdate(player, adv, snapshot)
	return completed
}

// grantAdvancement 将进度的全部条件标记为已完成。返回 true 表示本次调用
// 使进度从未完成变为完成（newly completed）；未知进度或原先已完成时返回
// false。与单条件授予一样先发完整快照、再发增量进度。
func (s *Server) grantAdvancement(player *session, advancementID string) bool {
	if player == nil {
		return false
	}
	adv, ok := s.advancementByID(advancementID)
	if !ok {
		return false
	}
	s.ensureAdvancementSnapshot(player)
	progress := make(map[string]bool, len(adv.Criteria))
	for name := range adv.Criteria {
		progress[name] = true
	}
	player.stateMu.Lock()
	if player.advancementProgress == nil {
		player.advancementProgress = make(map[string]map[string]bool)
	}
	wasCompleted := adv.requirementsMet(player.advancementProgress[adv.ID])
	player.advancementProgress[adv.ID] = progress
	completed := !wasCompleted && adv.requirementsMet(progress)
	snapshot := cloneAdvancementProgress(progress)
	player.stateMu.Unlock()
	s.sendAdvancementProgressUpdate(player, adv, snapshot)
	return completed
}

// revokeAdvancementCriterion 清除玩家在该进度上单个条件的完成状态；
// 该进度已无任何完成条件时移除其进度条目。原版 revoke 只清空条件进度，
// 进度定义仍保留在客户端，因此这里下发全条件为未完成的增量包。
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
	s.ensureAdvancementSnapshot(player)
	player.stateMu.Lock()
	progress := player.advancementProgress[adv.ID]
	if progress == nil || !progress[criterion] {
		player.stateMu.Unlock()
		return
	}
	delete(progress, criterion)
	if len(progress) == 0 {
		delete(player.advancementProgress, adv.ID)
	}
	snapshot := cloneAdvancementProgress(progress)
	player.stateMu.Unlock()
	s.sendAdvancementProgressUpdate(player, adv, snapshot)
}

// revokeAdvancement 清除玩家在该进度上的全部条件完成状态；同样保留
// 客户端进度定义，只把全部条件标为未完成。
func (s *Server) revokeAdvancement(player *session, advancementID string) {
	if player == nil {
		return
	}
	adv, ok := s.advancementByID(advancementID)
	if !ok {
		return
	}
	s.ensureAdvancementSnapshot(player)
	player.stateMu.Lock()
	delete(player.advancementProgress, adv.ID)
	player.stateMu.Unlock()
	s.sendAdvancementProgressUpdate(player, adv, nil)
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
	slices.Sort(ids)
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
		slices.Sort(criteria)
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

// awardAdvancementRewards 发放进度新完成时的奖励：经验、配方解锁、
// rewards.loot 与 rewards.function，顺序与原版 AdvancementRewards.grant
// 一致。战利品表按 rollLootTable 抽取（原版 ADVANCEMENT_REWARD 上下文
// 没有额外实体/方块参数），未注册的战利品表静默跳过（数据包可能引用
// 本阶段尚未支持的原版战利品表）；未注册的配方与函数同样静默跳过。
// 调用方必须只在进度“新完成”时调用，否则会重复发奖与重复公告。
func (s *Server) awardAdvancementRewards(player *session, adv *advancement) {
	if s == nil || player == nil || adv == nil {
		return
	}
	if player.isDead() {
		return
	}
	s.advancements.mu.Lock()
	if s.advancements.rewardDepth == nil {
		s.advancements.rewardDepth = make(map[*session]int)
	}
	depth := s.advancements.rewardDepth[player]
	if depth >= maxAdvancementRewardDepth {
		s.advancements.mu.Unlock()
		return
	}
	s.advancements.rewardDepth[player] = depth + 1
	s.advancements.mu.Unlock()
	defer func() {
		s.advancements.mu.Lock()
		if cur := s.advancements.rewardDepth[player]; cur <= 1 {
			delete(s.advancements.rewardDepth, player)
		} else {
			s.advancements.rewardDepth[player] = cur - 1
		}
		s.advancements.mu.Unlock()
	}()

	if experience := adv.Rewards.Experience; experience > 0 {
		if experience > maxAdvancementRewardExperience {
			experience = maxAdvancementRewardExperience
		}
		player.addExperience(experience)
	}
	for _, recipeID := range adv.Rewards.Recipes {
		s.unlockRecipeForPlayer(player, recipeID)
	}
	lootStacksGiven := 0
	for _, tableID := range adv.Rewards.Loot {
		if lootStacksGiven >= maxAdvancementRewardLootStacks {
			break
		}
		table, ok := s.lootTableByID(tableID)
		if !ok {
			continue
		}
		for _, stack := range rollLootTable(s, table, lootRollContext{}) {
			if lootStacksGiven >= maxAdvancementRewardLootStacks {
				break
			}
			s.giveAdvancementLoot(player, stack)
			lootStacksGiven++
		}
	}
	s.runAdvancementRewardFunction(player, adv.Rewards.Function)
	s.announceAdvancement(player, adv)
}

// runAdvancementRewardFunction 以玩家来源执行 rewards.function。原版
// AdvancementRewards.grant 在经验/配方/战利品之后执行函数，函数 ID 缺失
// 或未加载时静默跳过（不向玩家输出错误）。函数命令链使用独立的
// maxCommandChainLength 预算，与原版每次奖励执行的函数一致。
func (s *Server) runAdvancementRewardFunction(player *session, functionID string) {
	if s == nil || player == nil {
		return
	}
	s.advancements.mu.Lock()
	depth := s.advancements.rewardDepth[player]
	s.advancements.mu.Unlock()
	if depth > maxAdvancementRewardDepth {
		return
	}
	id := normalizeFunctionID(functionID)
	if id == "" {
		return
	}
	if err := s.ensureFunctionsLoaded(); err != nil {
		return
	}
	if _, ok := s.functionLines(id); !ok {
		return
	}
	s.handleFunctionCommand(player, player, commandSourceForSession(player), id, 0)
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
// 把匹配 entityName 的条件授予玩家。新完成的进度按 rewards 发放经验、
// 战利品与函数奖励，并下发增量进度包/公告。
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
	primaryRefs := server.advancementCriteriaForTrigger(advancementTriggerPlayerKilledEntityName)
	aliasRefs := server.advancementCriteriaForTrigger(advancementTriggerKillEntityName)
	if len(primaryRefs) == 0 && len(aliasRefs) == 0 {
		return
	}
	// Merge-iterate both pre-sorted slices by (advancement.ID, name) to preserve
	// the exact deterministic granting/reward order of the previous full scan.
	i, j := 0, 0
	for i < len(primaryRefs) || j < len(aliasRefs) {
		var ref advancementCriterionRef
		switch {
		case j >= len(aliasRefs):
			ref = primaryRefs[i]
			i++
		case i >= len(primaryRefs):
			ref = aliasRefs[j]
			j++
		case primaryRefs[i].advancement.ID < aliasRefs[j].advancement.ID ||
			(primaryRefs[i].advancement.ID == aliasRefs[j].advancement.ID && primaryRefs[i].name <= aliasRefs[j].name):
			ref = primaryRefs[i]
			i++
		default:
			ref = aliasRefs[j]
			j++
		}
		criterion, ok := ref.advancement.Criteria[ref.name]
		if !ok || !advancementKillConditionsMatchEntity(criterion.Conditions, entityName) {
			continue
		}
		if server.grantAdvancementCriterion(player, ref.advancement.ID, ref.name) {
			server.awardAdvancementRewards(player, ref.advancement)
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

// advancementEntityConditionsMatch 报告实体类触发器（player_killed_entity/
// kill_entity/tame_animal）的 conditions 是否匹配给定的实体类型。
// 这些触发器的 conditions 形状相同：只允许 entity 谓词；未知形状返回 false。
func advancementEntityConditionsMatch(raw json.RawMessage, entityName string) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	if len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' &&
		len(bytes.TrimSpace(trimmed[1:len(trimmed)-1])) == 0 {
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

// advancementKillConditionsMatchEntity 是击杀类触发器的实体条件匹配别名，
// 保留给既有调用方/测试；实现与 advancementEntityConditionsMatch 相同。
func advancementKillConditionsMatchEntity(raw json.RawMessage, entityName string) bool {
	return advancementEntityConditionsMatch(raw, entityName)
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

// 位置类触发器名称。enter_block 在玩家脚下方块变化时触发；location 在
// 玩家脚下方块或维度/群系变化时触发；changed_dimension 在维度变化后的
// 第一次位置更新时按 from/to 求值。
const (
	advancementTriggerEnterBlockName       = "minecraft:enter_block"
	advancementTriggerLocationName         = "minecraft:location"
	advancementTriggerChangedDimensionName = "minecraft:changed_dimension"
)

// advancementTriggerPosition 在玩家位置更新后求值位置类触发器。只有脚下
// 方块、维度或群系实际变化时才读取世界并扫描预索引条件，同一脚下方块内
// 的细微移动直接返回，避免每个移动包扫描全部进度。首次位置更新会先下发
// 完整进度树快照（原版登录时的 Update Advancements）。
//
// 与击杀触发器一致，匹配的条件经 grantAdvancementCriterion 授予，只有
// 进度新完成时才通过 awardAdvancementRewards 发放奖励一次。
func advancementTriggerPosition(server *Server, player *session, dim world.Dimension, x, y, z float64) {
	if server == nil || player == nil {
		return
	}
	if math.IsNaN(x) || math.IsInf(x, 0) || math.IsNaN(y) || math.IsInf(y, 0) || math.IsNaN(z) || math.IsInf(z, 0) {
		return
	}
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	player.stateMu.Lock()
	previous, tracked := player.advancementPosition, player.advancementPositionValid
	player.stateMu.Unlock()
	// 快照标记随位置快照保留；已发送时不再重复加锁检查。
	snapshotSent := previous.snapshotSent
	if !snapshotSent && player.isJoined() {
		snapshotSent = server.ensureAdvancementSnapshot(player)
	}
	// dimKnown 为 false 表示这是新会话的第一次位置更新；setDimension 只
	// 清除 valid 而保留旧维度，因此真实维度变化仍可由 from/to 比较得到。
	changedDimension := previous.dimKnown && previous.dim != dim
	if !changedDimension && tracked && previous.x == bx && previous.y == by && previous.z == bz {
		return
	}
	changedRefs := []advancementCriterionRef(nil)
	if changedDimension {
		changedRefs = server.advancementCriteriaForTrigger(advancementTriggerChangedDimensionName)
	}
	enterRefs := server.advancementCriteriaForTrigger(advancementTriggerEnterBlockName)
	locationRefs := server.advancementCriteriaForTrigger(advancementTriggerLocationName)
	if changedDimension {
		for _, ref := range changedRefs {
			criterion, ok := ref.advancement.Criteria[ref.name]
			if !ok || !advancementChangedDimensionConditionsMatch(criterion.Conditions, previous.dim, dim) {
				continue
			}
			server.grantAdvancementTriggerCriterion(player, ref)
		}
	}
	if len(enterRefs) == 0 && len(locationRefs) == 0 {
		// 没有位置类条件时也要记录当前脚下方块，让同一方块内的后续移动
		// 走上面的快速返回路径。
		player.stateMu.Lock()
		player.advancementPosition = advancementPosition{
			dim: dim, x: bx, y: by, z: bz, dimKnown: true, snapshotSent: snapshotSent,
		}
		player.advancementPositionValid = true
		player.stateMu.Unlock()
		return
	}
	var (
		blockState uint16
		blockOK    bool
		biomeID    uint16
		biomeOK    bool
	)
	if !changedDimension {
		// 同一维度内垂直移动不改变群系；水平移动（新的方块列）才需要
		// 重新查询，区块未加载时不要沿用其他列的旧群系。
		biomeID, biomeOK = previous.biome, previous.biomeOK
	}
	gameWorld := server.worldFor(dim)
	if gameWorld != nil {
		loaded := gameWorld.ChunkLoaded(bx, bz)
		if len(enterRefs) > 0 && loaded {
			blockState, blockOK = gameWorld.BlockAtNoLoad(bx, by, bz), true
		}
		if len(locationRefs) > 0 && (changedDimension || !biomeOK || previous.x != bx || previous.z != bz) {
			if loaded {
				biomeID, biomeOK = gameWorld.BiomeAt(bx, bz)
			} else {
				biomeID, biomeOK = 0, false
			}
		}
	}
	player.stateMu.Lock()
	player.advancementPosition = advancementPosition{
		dim: dim, x: bx, y: by, z: bz, biome: biomeID, biomeOK: biomeOK,
		dimKnown: true, snapshotSent: snapshotSent,
	}
	player.advancementPositionValid = true
	player.stateMu.Unlock()
	for _, ref := range enterRefs {
		criterion, ok := ref.advancement.Criteria[ref.name]
		if !ok || !advancementEnterBlockConditionsMatch(criterion.Conditions, blockState, blockOK) {
			continue
		}
		server.grantAdvancementTriggerCriterion(player, ref)
	}
	for _, ref := range locationRefs {
		criterion, ok := ref.advancement.Criteria[ref.name]
		if !ok || !advancementLocationConditionsMatch(criterion.Conditions, dim, x, y, z, biomeID, biomeOK) {
			continue
		}
		server.grantAdvancementTriggerCriterion(player, ref)
	}
}

// grantAdvancementTriggerCriterion 授予匹配条件；条件使进度新完成时发放奖励。
func (s *Server) grantAdvancementTriggerCriterion(player *session, ref advancementCriterionRef) {
	if s.grantAdvancementCriterion(player, ref.advancement.ID, ref.name) {
		s.awardAdvancementRewards(player, ref.advancement)
	}
}

// advancementEnterBlockConditionsMatch 报告 enter_block 的 conditions 是否
// 匹配脚下方块状态。支持 block 谓词（方块 ID / blocks 列表）与 state
// 属性谓词；无 conditions/空对象匹配任意方块，未知形状保守地不匹配。
func advancementEnterBlockConditionsMatch(raw json.RawMessage, state uint16, stateKnown bool) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	if len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}' &&
		len(bytes.TrimSpace(trimmed[1:len(trimmed)-1])) == 0 {
		return true
	}
	var conditions map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &conditions); err != nil {
		return false
	}
	if len(conditions) == 0 {
		return true
	}
	if !stateKnown {
		return false
	}
	blockName, named := registry.BlockNameByState(state)
	if !named {
		return false
	}
	_, props, _ := registry.StateProps(state)
	for key, value := range conditions {
		switch key {
		case "block":
			if !advancementBlockPredicateMatches(value, blockName) {
				return false
			}
		case "state":
			if !advancementStatePredicateMatches(value, props) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementBlockPredicateMatches 解析 block 谓词的简单形状：方块 ID
// 字符串、ID 列表，或 {"blocks": ID 或 ID 列表}。tag 与其他谓词字段
// （nbt/state 等）本阶段无法静态判定，保守地不匹配。
func advancementBlockPredicateMatches(raw json.RawMessage, blockName string) bool {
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
		return advancementBlockIDMatches(value, blockName)
	case '[':
		var list []json.RawMessage
		if err := json.Unmarshal(trimmed, &list); err != nil || len(list) == 0 {
			return false
		}
		for _, item := range list {
			var value string
			if err := json.Unmarshal(item, &value); err != nil {
				return false
			}
			if advancementBlockIDMatches(value, blockName) {
				return true
			}
		}
		return false
	case '{':
		var object map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &object); err != nil {
			return false
		}
		if len(object) == 0 {
			return true
		}
		blocksRaw, ok := object["blocks"]
		if !ok || len(object) != 1 {
			return false
		}
		return advancementBlockPredicateMatches(blocksRaw, blockName)
	default:
		return false
	}
}

// advancementBlockIDMatches 匹配方块命名空间 ID；# 前缀的方块标签条件
// 本阶段不支持，保守地不匹配。
func advancementBlockIDMatches(id, blockName string) bool {
	id = strings.TrimSpace(id)
	if strings.HasPrefix(id, "#") {
		return false
	}
	return normalizeAdvancementID(id) == blockName
}

// advancementStatePredicateMatches 匹配 state 属性谓词。支持直接属性映射
// （{"axis":"x"}）与 {"properties": {...}} 包装；空对象匹配任意状态，
// 未知形状保守地不匹配。
func advancementStatePredicateMatches(raw json.RawMessage, props map[string]string) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &object); err != nil {
		return false
	}
	if len(object) == 0 {
		return true
	}
	if wrapped, ok := object["properties"]; ok {
		if len(object) != 1 {
			return false
		}
		return advancementStatePredicateMatches(wrapped, props)
	}
	for name, valueRaw := range object {
		value, ok := advancementStatePropertyValue(valueRaw)
		if !ok {
			return false
		}
		actual, exists := props[name]
		if !exists || actual != value {
			return false
		}
	}
	return true
}

// advancementStatePropertyValue 把状态属性值规范为字符串：字符串原样
// 返回，布尔与数字用 JSON 文本表示；数组/对象/空值属于未知形状。
func advancementStatePropertyValue(raw json.RawMessage) (string, bool) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return "", false
	}
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return "", false
		}
		return value, true
	}
	switch trimmed[0] {
	case 't', 'f':
		var value bool
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return "", false
		}
		if value {
			return "true", true
		}
		return "false", true
	case '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		var value json.Number
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return "", false
		}
		return value.String(), true
	default:
		return "", false
	}
}

// advancementLocationConditionsMatch 报告 location 的 conditions 是否匹配
// 玩家位置。支持 dimension、biome（ID 或 #标签）与 position（精确值或
// min/max 闭区间）；无 conditions/空对象匹配任意位置，未知形状保守地
// 不匹配。position 条件只在脚下方块/维度/群系变化时求值。
func advancementLocationConditionsMatch(raw json.RawMessage, dim world.Dimension, x, y, z float64, biomeID uint16, biomeOK bool) bool {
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
	for key, value := range conditions {
		switch key {
		case "dimension":
			var dimension string
			if err := json.Unmarshal(value, &dimension); err != nil {
				return false
			}
			if normalizeAdvancementID(dimension) != dim.Name() {
				return false
			}
		case "biome":
			var biome string
			if err := json.Unmarshal(value, &biome); err != nil {
				return false
			}
			if !biomeOK || !advancementBiomeMatches(biome, biomeID) {
				return false
			}
		case "position":
			if !advancementPositionPredicateMatches(value, x, y, z) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementChangedDimensionConditionsMatch 报告 changed_dimension 的
// conditions 是否匹配旧/新维度。原版该触发器只有可选的 from/to 两个
// dimension 字段（缺省表示任意维度），其他字段保守地不匹配。
func advancementChangedDimensionConditionsMatch(raw json.RawMessage, from, to world.Dimension) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var conditions map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &conditions); err != nil {
		return false
	}
	for key, value := range conditions {
		var dimension string
		if err := json.Unmarshal(value, &dimension); err != nil {
			return false
		}
		switch key {
		case "from":
			if normalizeAdvancementID(dimension) != from.Name() {
				return false
			}
		case "to":
			if normalizeAdvancementID(dimension) != to.Name() {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementBiomeMatches 匹配群系 ID；# 前缀按原版群系标签查询。
func advancementBiomeMatches(name string, biomeID uint16) bool {
	name = strings.TrimSpace(name)
	if name == "" {
		return false
	}
	if strings.HasPrefix(name, "#") {
		return registry.WorldgenBiomeInTag(normalizeAdvancementID(strings.TrimPrefix(name, "#")), int32(biomeID))
	}
	names := registry.SyncEntryNames("minecraft:worldgen/biome")
	if int(biomeID) >= len(names) {
		return false
	}
	return names[biomeID] == normalizeAdvancementID(name)
}

// advancementPositionPredicateMatches 匹配 position 的 x/y/z 边界：数字
// 表示精确值，{"min":...,"max":...} 表示闭区间；其余字段/形状不匹配。
func advancementPositionPredicateMatches(raw json.RawMessage, x, y, z float64) bool {
	var object map[string]json.RawMessage
	if err := json.Unmarshal(bytes.TrimSpace(raw), &object); err != nil {
		return false
	}
	if len(object) == 0 {
		return true
	}
	for key, valueRaw := range object {
		var actual float64
		switch key {
		case "x":
			actual = x
		case "y":
			actual = y
		case "z":
			actual = z
		default:
			return false
		}
		if !advancementPositionAxisMatches(valueRaw, actual) {
			return false
		}
	}
	return true
}

// advancementPositionAxisMatches 匹配单轴位置边界。
func advancementPositionAxisMatches(raw json.RawMessage, value float64) bool {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return false
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] != '{' {
		var exact float64
		if err := json.Unmarshal(trimmed, &exact); err != nil {
			return false
		}
		if math.IsNaN(exact) || math.IsInf(exact, 0) {
			return false
		}
		return value == exact
	}
	var bounds map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &bounds); err != nil {
		return false
	}
	if len(bounds) == 0 {
		return true
	}
	for key := range bounds {
		switch key {
		case "min", "max":
		default:
			return false
		}
	}
	if rawMin, ok := bounds["min"]; ok {
		var minValue float64
		if err := json.Unmarshal(rawMin, &minValue); err != nil || math.IsNaN(minValue) || math.IsInf(minValue, 0) || value < minValue {
			return false
		}
	}
	if rawMax, ok := bounds["max"]; ok {
		var maxValue float64
		if err := json.Unmarshal(rawMax, &maxValue); err != nil || math.IsNaN(maxValue) || math.IsInf(maxValue, 0) || value > maxValue {
			return false
		}
	}
	return true
}

// —— 消耗、放置、驯服、交易与睡眠类触发器 ——
//
// 这些触发器只在对应事件成功时求值一次。conditions 中无法静态判定的形状
// 保守地视为不匹配，避免错误授予；与击杀/位置触发器一致，条件使进度新
// 完成时通过 awardAdvancementRewards 发放奖励。

const (
	advancementTriggerConsumeItemName        = "minecraft:consume_item"
	advancementTriggerPlacedBlockName        = "minecraft:placed_block"
	advancementTriggerTameAnimalName         = "minecraft:tame_animal"
	advancementTriggerVillagerTradeName      = "minecraft:villager_trade"
	advancementTriggerSleptInBedName         = "minecraft:slept_in_bed"
	advancementTriggerShotCrossbowName       = "minecraft:shot_crossbow"
	advancementTriggerChanneledLightningName = "minecraft:channeled_lightning"
	advancementTriggerEnchantItemName        = "minecraft:enchant_item"
	advancementTriggerFilledBucketName       = "minecraft:filled_bucket"
)

// advancementGrantTriggerMatches 遍历预索引的某个触发器的条件，按 matches
// 求值并授予匹配条件；条件使进度新完成时发放奖励。
func advancementGrantTriggerMatches(server *Server, player *session, trigger string, matches func(advancementCriterion) bool) {
	if server == nil || player == nil || matches == nil {
		return
	}
	for _, ref := range server.advancementCriteriaForTrigger(trigger) {
		criterion, ok := ref.advancement.Criteria[ref.name]
		if !ok || !matches(criterion) {
			continue
		}
		server.grantAdvancementTriggerCriterion(player, ref)
	}
}

// advancementTriggerConsumeItem 在玩家完成一次物品消耗（食物、药水、牛奶桶、
// 蜂蜜瓶、不祥之瓶等）后授予 consume_item 条件。
//
// 原版依据：CriteriaTriggers.CONSUME_ITEM 在 ItemStack.finishUsingItem 的消耗
// 瞬间以消耗前的物品堆栈触发。gmcs 在 completeEating 的各个实际消耗分支调用，
// 因此覆盖物品使用（Use Item）路径；蛋糕片属于方块交互，不走此触发器。
func advancementTriggerConsumeItem(server *Server, player *session, consumed item.Stack) {
	if consumed.IsEmpty() {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerConsumeItemName, func(criterion advancementCriterion) bool {
		return advancementConsumeItemConditionsMatch(criterion.Conditions, consumed)
	})
}

// advancementConsumeItemConditionsMatch 报告 consume_item 的 conditions 是否
// 匹配消耗的物品。原版条件形状为 {"item": ItemPredicate}；无 conditions/空
// 对象匹配任意物品，未知字段保守地不匹配。
func advancementConsumeItemConditionsMatch(raw json.RawMessage, consumed item.Stack) bool {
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
	for key, value := range conditions {
		switch key {
		case "item":
			if !advancementItemPredicateMatches(value, consumed) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementTriggerShotCrossbow 在玩家成功发射弩后授予 shot_crossbow 条件。
//
// 原版依据：CriteriaTriggers.SHOT_CROSSBOW 在 CrossbowItem.performShooting
// 成功发射（箭或烟花火箭）时以弩物品堆栈触发；conditions 形状与
// consume_item 相同，只有 {"item": ItemPredicate}。
func advancementTriggerShotCrossbow(server *Server, player *session, crossbow item.Stack) {
	if crossbow.IsEmpty() {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerShotCrossbowName, func(criterion advancementCriterion) bool {
		return advancementConsumeItemConditionsMatch(criterion.Conditions, crossbow)
	})
}

// advancementTriggerChanneledLightning 在引雷三叉戟闪电命中实体后授予
// channeled_lightning 条件。victims 是落雷范围内被命中的实体类型注册名。
//
// 原版依据：CriteriaTriggers.CHANNELED_LIGHTNING 的 conditions 形状为
// {"victims": [EntityPredicate...]}，列表中的每个谓词都必须至少命中一个
// 受害者实体。gmcs 用现有 advancementEntityPredicateMatches 匹配
// EntityPredicate（支持 condition=entity_properties 包装与 type/tag 字段）。
func advancementTriggerChanneledLightning(server *Server, player *session, victims []string) {
	if len(victims) == 0 {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerChanneledLightningName, func(criterion advancementCriterion) bool {
		return advancementChanneledLightningConditionsMatch(criterion.Conditions, victims)
	})
}

// advancementChanneledLightningConditionsMatch 报告 channeled_lightning 的
// conditions 是否匹配本次落雷受害者集合。每个 victim 谓词都必须在受害者
// 集合中找到至少一个匹配实体；未知字段/形状保守地不匹配。
func advancementChanneledLightningConditionsMatch(raw json.RawMessage, victims []string) bool {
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
	victimsRaw, ok := conditions["victims"]
	if !ok || len(conditions) != 1 {
		return false
	}
	var predicates []json.RawMessage
	if err := json.Unmarshal(victimsRaw, &predicates); err != nil {
		return false
	}
	for _, predicate := range predicates {
		matched := false
		for _, victim := range victims {
			if advancementEntityPredicateMatches(predicate, victim) {
				matched = true
				break
			}
		}
		if !matched {
			return false
		}
	}
	return true
}

// advancementTriggerFilledBucket 在玩家用桶收集流体/生物后授予 filled_bucket 条件。
// 原版依据：CriteriaTriggers.FILLED_BUCKET 在 BucketItem/Bucketable 成功生成
// 装满的桶物品堆栈时触发；conditions 形状与 consume_item 相同（item 谓词）。
func advancementTriggerFilledBucket(server *Server, player *session, filled item.Stack) {
	if filled.IsEmpty() {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerFilledBucketName, func(criterion advancementCriterion) bool {
		return advancementConsumeItemConditionsMatch(criterion.Conditions, filled)
	})
}

// advancementTriggerEnchantItem 在附魔台成功附魔后授予 enchant_item 条件。
//
// 原版依据：CriteriaTriggers.ENCHANTED_ITEM 在 EnchantmentMenu 取走附魔结果时
// 以附魔后的物品堆栈和本次消耗的等级数触发；conditions 支持 item（ItemPredicate）
// 与 levels（MinMaxBounds.Ints，用于匹配本次附魔等级成本）。未知字段保守不匹配。
func advancementTriggerEnchantItem(server *Server, player *session, enchanted item.Stack, levels int32) {
	if enchanted.IsEmpty() {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerEnchantItemName, func(criterion advancementCriterion) bool {
		return advancementEnchantItemConditionsMatch(criterion.Conditions, enchanted, levels)
	})
}

// advancementEnchantItemConditionsMatch 报告 enchant_item 的 conditions 是否
// 匹配本次附魔结果。levels 支持精确整数或 {"min":n,"max":m} 闭区间。
func advancementEnchantItemConditionsMatch(raw json.RawMessage, enchanted item.Stack, levels int32) bool {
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
	for key, value := range conditions {
		switch key {
		case "item":
			if !advancementItemPredicateMatches(value, enchanted) {
				return false
			}
		case "levels":
			if !advancementIntBoundsMatch(value, levels) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementIntBoundsMatch 匹配 MinMaxBounds.Ints 形状：整数或 {min,max} 闭区间。
func advancementIntBoundsMatch(raw json.RawMessage, value int32) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] != '{' {
		var exact int32
		if err := json.Unmarshal(trimmed, &exact); err != nil {
			return false
		}
		return value == exact
	}
	var bounds map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &bounds); err != nil {
		return false
	}
	for key := range bounds {
		if key != "min" && key != "max" {
			return false
		}
	}
	if rawMin, ok := bounds["min"]; ok {
		var minValue int32
		if err := json.Unmarshal(rawMin, &minValue); err != nil || value < minValue {
			return false
		}
	}
	if rawMax, ok := bounds["max"]; ok {
		var maxValue int32
		if err := json.Unmarshal(rawMax, &maxValue); err != nil || value > maxValue {
			return false
		}
	}
	return true
}

// advancementTriggerPlacedBlock 在玩家成功放置方块后授予 placed_block 条件。
// dim/x/y/z 是放置格坐标，state 是实际写入的方块状态，placed 是消耗前的
// 手持物品堆栈。
//
// 原版依据：CriteriaTriggers.PLACED_BLOCK 在 BlockItem.place 成功写入方块后
// 触发，conditions 支持 block（BlockPredicate）、location（LocationPredicate）
// 与 item（ItemPredicate）。gmcs 在通用单方块放置、门/床/栅栏门、半砖合并与
// 雪层叠加成功写入方块后调用；作物种植等农业放置路径暂未接入（已知限制）。
func advancementTriggerPlacedBlock(server *Server, player *session, dim world.Dimension, x, y, z int, state uint16, placed item.Stack) {
	if server == nil || player == nil {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerPlacedBlockName, func(criterion advancementCriterion) bool {
		return advancementPlacedBlockConditionsMatch(criterion.Conditions, dim, x, y, z, state, placed)
	})
}

// advancementPlacedBlockConditionsMatch 报告 placed_block 的 conditions 是否
// 匹配放置结果。支持的字段：
//   - block：方块谓词（方块 ID 或 blocks 列表，见 advancementBlockPredicateMatches）；
//   - item：物品谓词（见 advancementItemPredicateMatches）；
//   - location：复用位置触发器的 dimension/position 谓词；biome 等无法在
//     放置格静态求值的字段保守地不匹配。
//
// location 的位置按放置格中心（x/y/z + 0.5）求值，与原版 PlacedBlockTrigger
// 使用 BlockPos 中心构造 LocationPredicate 的行为一致。
func advancementPlacedBlockConditionsMatch(raw json.RawMessage, dim world.Dimension, x, y, z int, state uint16, placed item.Stack) bool {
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
	for key, value := range conditions {
		switch key {
		case "block":
			blockName, ok := registry.BlockNameByState(state)
			if !ok || !advancementBlockPredicateMatches(value, blockName) {
				return false
			}
		case "item":
			if !advancementItemPredicateMatches(value, placed) {
				return false
			}
		case "location":
			if !advancementLocationConditionsMatch(value, dim,
				float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 0, false) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementTriggerTameAnimal 在玩家成功驯服生物后授予 tame_animal 条件。
//
// 原版依据：CriteriaTriggers.TAME_ANIMAL 在 TamableAnimal.tame 成功时触发，
// conditions 形状与击杀触发器相同（{"entity": EntityPredicate}）。调用点必须
// 在释放实体锁之后执行，因为奖励中的战利品会生成掉落物实体（需要 entityMu）。
func advancementTriggerTameAnimal(server *Server, player *session, entityName string) {
	if server == nil || player == nil {
		return
	}
	entityName = normalizeAdvancementID(entityName)
	if entityName == "" {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerTameAnimalName, func(criterion advancementCriterion) bool {
		return advancementEntityConditionsMatch(criterion.Conditions, entityName)
	})
}

// advancementTriggerVillagerTrade 在玩家完成一次村民/流浪商人交易后授予
// villager_trade 条件。result 是本次交易的出售结果堆栈（原版 TradeTrigger
// 传入 MerchantOffer.getResult()），villagerName 是商人的实体类型名。
//
// 原版依据：CriteriaTriggers.TRADE 在 MerchantMenu 成功结算交易时触发，
// conditions 支持 item（ItemPredicate，匹配出售结果）与 villager
// （EntityPredicate）。这里只支持这两个字段，其余形状保守地不匹配。
func advancementTriggerVillagerTrade(server *Server, player *session, villagerName string, result item.Stack) {
	if server == nil || player == nil || result.IsEmpty() {
		return
	}
	villagerName = normalizeAdvancementID(villagerName)
	if villagerName == "" {
		return
	}
	advancementGrantTriggerMatches(server, player, advancementTriggerVillagerTradeName, func(criterion advancementCriterion) bool {
		return advancementVillagerTradeConditionsMatch(criterion.Conditions, villagerName, result)
	})
}

// advancementVillagerTradeConditionsMatch 报告 villager_trade 的 conditions
// 是否匹配商人类型与出售结果。未知字段保守地不匹配。
func advancementVillagerTradeConditionsMatch(raw json.RawMessage, villagerName string, result item.Stack) bool {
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
	for key, value := range conditions {
		switch key {
		case "item":
			if !advancementItemPredicateMatches(value, result) {
				return false
			}
		case "villager":
			if !advancementEntityPredicateMatches(value, villagerName) {
				return false
			}
		default:
			return false
		}
	}
	return true
}

// advancementTriggerSleptInBed 在玩家开始睡眠时授予 slept_in_bed 条件。
//
// 原版依据：CriteriaTriggers.SLEPT_IN_BED 在 ServerPlayer.startSleeping 中
// 触发，触发实例没有 conditions 字段。gmcs 在 startSleeping 内调用；只有
// 夜晚通过 tryUseBed 成功入睡才可达，白天右键床只设置重生点。
func advancementTriggerSleptInBed(server *Server, player *session) {
	advancementGrantTriggerMatches(server, player, advancementTriggerSleptInBedName, func(criterion advancementCriterion) bool {
		return advancementSleptInBedConditionsMatch(criterion.Conditions)
	})
}

// advancementSleptInBedConditionsMatch 报告 slept_in_bed 的 conditions 是否
// 合法。原版该触发器没有条件字段，因此只接受缺省、null 或空对象。
func advancementSleptInBedConditionsMatch(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return true
	}
	var conditions map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &conditions); err != nil {
		return false
	}
	return len(conditions) == 0
}

// advancementItemPredicateMatches 匹配物品谓词的简单形状：
//   - 物品 ID 字符串（# 前缀按物品标签匹配）；
//   - {"items": 物品 ID 或 ID 列表}；
//   - {"tag": 物品标签}；
//   - {"count": 精确数量或 {"min":...,"max":...} 闭区间}。
//
// 原版 ItemPredicate 还包含 components/predicates 等字段；本阶段无法静态
// 求值，出现这些字段时保守地不匹配。无谓词（缺省/null/空对象）匹配任意
// 非空物品堆栈。
func advancementItemPredicateMatches(raw json.RawMessage, stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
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
		return advancementItemIDMatches(value, stack)
	case '{':
		var object map[string]json.RawMessage
		if err := json.Unmarshal(trimmed, &object); err != nil {
			return false
		}
		if len(object) == 0 {
			return true
		}
		for key, value := range object {
			switch key {
			case "items":
				if !advancementItemListMatches(value, stack) {
					return false
				}
			case "tag":
				var tag string
				if err := json.Unmarshal(value, &tag); err != nil {
					return false
				}
				tag = normalizeAdvancementID(strings.TrimPrefix(strings.TrimSpace(tag), "#"))
				if tag == "" || !registry.ItemInTag(tag, stack.ItemID) {
					return false
				}
			case "count":
				if !advancementItemCountMatches(value, stack.Count) {
					return false
				}
			default:
				return false
			}
		}
		return true
	default:
		return false
	}
}

// advancementItemListMatches 匹配 ItemPredicate.items：单个物品 ID 或 ID 列表。
func advancementItemListMatches(raw json.RawMessage, stack item.Stack) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] == '"' {
		var value string
		if err := json.Unmarshal(trimmed, &value); err != nil {
			return false
		}
		return advancementItemIDMatches(value, stack)
	}
	var list []string
	if err := json.Unmarshal(trimmed, &list); err != nil || len(list) == 0 {
		return false
	}
	for _, value := range list {
		if advancementItemIDMatches(value, stack) {
			return true
		}
	}
	return false
}

// advancementItemIDMatches 匹配物品命名空间 ID；# 前缀按物品标签查询。
func advancementItemIDMatches(id string, stack item.Stack) bool {
	id = strings.TrimSpace(id)
	if id == "" || stack.IsEmpty() {
		return false
	}
	if strings.HasPrefix(id, "#") {
		tag := normalizeAdvancementID(strings.TrimPrefix(id, "#"))
		return tag != "" && registry.ItemInTag(tag, stack.ItemID)
	}
	name, ok := registry.ItemName(stack.ItemID)
	return ok && normalizeAdvancementID(id) == name
}

// advancementItemCountMatches 匹配 ItemPredicate.count：精确整数或
// {"min":...,"max":...} 闭区间；其他形状保守地不匹配。
func advancementItemCountMatches(raw json.RawMessage, count int32) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return false
	}
	if trimmed[0] != '{' {
		var exact int32
		if err := json.Unmarshal(trimmed, &exact); err != nil {
			return false
		}
		return count == exact
	}
	var bounds map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &bounds); err != nil {
		return false
	}
	for key := range bounds {
		switch key {
		case "min", "max":
		default:
			return false
		}
	}
	if rawMin, ok := bounds["min"]; ok {
		var minValue int32
		if err := json.Unmarshal(rawMin, &minValue); err != nil || count < minValue {
			return false
		}
	}
	if rawMax, ok := bounds["max"]; ok {
		var maxValue int32
		if err := json.Unmarshal(rawMax, &maxValue); err != nil || count > maxValue {
			return false
		}
	}
	return true
}

// hasAdvancementTab 报告 tabID 是否是已加载进度表中的有效进度页签（根进度）。
func (s *Server) hasAdvancementTab(tabID string) bool {
	if tabID == "" {
		return false
	}
	if err := s.ensureAdvancementsLoaded(); err != nil {
		return false
	}
	s.advancements.mu.RLock()
	adv := s.advancements.entries[tabID]
	s.advancements.mu.RUnlock()
	return adv != nil && adv.Parent == "" && adv.Display != nil
}

// builtinAdvancementMobKabobJSON 对齐 1.21.11 原版 adventure/spear_many_mobs.json（Mob Kabob）。
const builtinAdvancementMobKabobJSON = `{
  "parent": "minecraft:adventure/kill_a_mob",
  "criteria": {
    "spear_many_mobs": {
      "conditions": {
        "count": 5
      },
      "trigger": "minecraft:spear_mobs"
    }
  },
  "display": {
    "description": {"translate": "advancements.adventure.spear_many_mobs.description"},
    "frame": "goal",
    "icon": {"count": 1, "id": "minecraft:iron_spear"},
    "title": {"translate": "advancements.adventure.spear_many_mobs.title"}
  },
  "requirements": [["spear_many_mobs"]],
  "sends_telemetry_event": true
}`

// registerAdvancementJSON 解析并向当前服务器注册表写入单个进度定义（用于内置进度与测试）。
func (s *Server) registerAdvancementJSON(id string, data []byte) error {
	normalized := normalizeAdvancementID(id)
	adv, err := parseAdvancement(normalized, data)
	if err != nil {
		return err
	}
	reg := &s.advancements
	reg.mu.Lock()
	defer reg.mu.Unlock()
	if reg.entries == nil {
		reg.entries = make(map[string]*advancement)
	}
	reg.entries[normalized] = adv
	reg.byTrigger = indexAdvancementCriteria(reg.entries)
	reg.loaded = true
	return nil
}

// advancementTriggerSpearMobs 在长矛单次冲锋命中生物后触发 minecraft:spear_mobs。
// count 为本次冲锋累计命中的去重生物数（Mob Kabob 要求 count >= 5）。
func advancementTriggerSpearMobs(server *Server, player *session, count int32) {
	if count <= 0 {
		return
	}
	advancementGrantTriggerMatches(server, player, "minecraft:spear_mobs", func(criterion advancementCriterion) bool {
		return advancementSpearMobsConditionsMatch(criterion.Conditions, count)
	})
}

func advancementSpearMobsConditionsMatch(raw json.RawMessage, count int32) bool {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("{}")) {
		return true
	}
	var cond map[string]json.RawMessage
	if err := json.Unmarshal(trimmed, &cond); err != nil {
		return false
	}
	rawCount, ok := cond["count"]
	if !ok {
		return true
	}
	rc := bytes.TrimSpace(rawCount)
	if len(rc) > 0 && rc[0] == '{' {
		return advancementIntBoundsMatch(rc, count)
	}
	var minCount int32
	if err := json.Unmarshal(rc, &minCount); err != nil {
		return false
	}
	return count >= minCount
}
