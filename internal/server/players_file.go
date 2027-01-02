//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 玩家数据持久化：世界目录下的 players.json。
//
// 与 entities.json 一样是 gmcs 自定义格式（不是原版的 playerdata/<uuid>.dat）：
// 保存位置/朝向、生命/饥饿/饱和、游戏模式、物品栏、末影箱、状态效果、
// 玩家属性、进度条件、配方覆盖与统计（物品按命名空间 ID 存储，跨
// Minecraft 版本仍可读）。写入为“临时文件 + 重命名”的原子替换。
//
// 保存时机：玩家退出（会话结束时）、服务器关闭（会话关闭同样走退出路径）
// 与周期自动保存（defaultPlayerAutosaveInterval）；死亡状态一并保存，
// 重连后保持死亡（等待重生请求）。强杀（SIGKILL）最坏丢失一个保存周期的进度。

const (
	playerFileName = "players.json"
	// defaultPlayerAutosaveInterval 是玩家数据的周期自动保存间隔。
	defaultPlayerAutosaveInterval = 30 * time.Second
	// maxStoredAir 是持久化氧气值的上限（原版 300 + 呼吸 III 的 60）。
	maxStoredAir = maxPlayerAir + 3*20
	// maxStoredExhaustion 是持久化疲劳度的合理上限（每 4 点折算 1 点饥饿，
	// 正常游玩不会超过 4；为受伤/自然恢复的瞬时累加留出余量）。
	maxStoredExhaustion = 40
)

type playerFile struct {
	Players []playerRecord `json:"players"`
}

// playerRecord 是一个玩家的持久化状态。死亡状态（Dead）会保存：
// 重连后仍处于死亡状态，需要发送重生请求（与原版一致）。
type playerRecord struct {
	UUID string `json:"uuid"`
	Name string `json:"name"`
	// Dimension 是玩家所在维度名（overworld/the_nether/the_end）；
	// 旧记录缺省为空，按主世界处理。
	Dimension  string  `json:"dimension"`
	X          float64 `json:"x"`
	Y          float64 `json:"y"`
	Z          float64 `json:"z"`
	Yaw        float32 `json:"yaw"`
	Pitch      float32 `json:"pitch"`
	Health     float32 `json:"health"`
	Dead       bool    `json:"dead"`
	Food       int32   `json:"food"`
	Saturation float32 `json:"saturation"`
	// Absorption 是吸收效果剩余的吸收生命值；nil 表示旧记录未保存该字段。
	Absorption *float32 `json:"absorption,omitempty"`
	// Experience 是总经验值（0 表示无经验；死亡后清空）。
	Experience int32        `json:"experience"`
	GameMode   string       `json:"game_mode"`
	Inventory  []playerItem `json:"inventory"`
	// Air 是剩余氧气（原版 Air：300 为满，-20 以下脉发溣水）。
	// 缺省（旧记录）表示按满氧气处理，因此用指针区分“0”与“未保存”。
	Air *int32 `json:"air,omitempty"`
	// FireTicks 是剩余着火 tick（原版 Fire）。
	FireTicks int32 `json:"fire_ticks,omitempty"`
	// TicksFrozen stores the player freeze counter; legacy records default to zero.
	TicksFrozen int32 `json:"ticks_frozen,omitempty"`
	// Exhaustion 是饥饿疲劳度（原版 foodExhaustionLevel）。
	Exhaustion float32 `json:"exhaustion,omitempty"`
	// FoodTimer 是饥饿系统计时（原版 foodTickTimer，0–80）。
	FoodTimer int32 `json:"food_timer,omitempty"`
	// SelectedSlot 是选中的快捷栏槽位（0–8，对应原版 SelectedItemSlot）。
	// 旧记录缺省为 0。
	SelectedSlot int32 `json:"selected_slot,omitempty"`
	// EnderItems 是末影箱内容（27 槽，按玩家独立存储）。
	EnderItems []playerItem `json:"ender_inventory"`
	// Effects 是持续状态效果；旧记录缺省表示无效果。
	Effects []effectRecord `json:"effects,omitempty"`
	// Spawn 是床设置的重生点；旧记录缺省表示使用世界出生点。
	Spawn *spawnRecord `json:"spawn,omitempty"`
	// Attributes 是玩家属性的基础值与修饰符（见 attributes.go 的
	// storedAttribute）；旧记录缺省表示全部使用默认值。
	Attributes []storedAttribute `json:"attributes,omitempty"`
	// Advancements 是已完成的进度条件；旧记录缺省表示没有进度。
	Advancements []advancementProgressRecord `json:"advancements,omitempty"`
	// Recipes 是 /recipe give|take 的显式解锁/加锁覆盖；旧记录缺省表示
	// 没有覆盖（配方书按默认全解锁处理）。
	Recipes []recipeOverrideRecord `json:"recipes,omitempty"`
	// Stats 是原版统计计数器（mined/used/custom 等）；旧记录缺省表示没有
	// 统计。按注册名保存，见 stats.go 的 storedStat。
	Stats []storedStat `json:"stats,omitempty"`
	// ShoulderParrotLeft/ShoulderParrotRight 是玩家左右肩上的鹦鹉状态。
	ShoulderParrotLeft  *shoulderParrotRecord `json:"shoulder_parrot_left,omitempty"`
	ShoulderParrotRight *shoulderParrotRecord `json:"shoulder_parrot_right,omitempty"`
}

// recipeOverrideRecord 是一个配方的显式解锁状态。
type recipeOverrideRecord struct {
	Name     string `json:"name"`
	Unlocked bool   `json:"unlocked"`
}

// spawnRecord 是持久化的重生点。
type spawnRecord struct {
	Dimension string  `json:"dimension"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	Z         float64 `json:"z"`
	// Kind 为空表示旧版床记录；"anchor" 表示下界重生锚，"forced" 表示
	// /spawnpoint 设置的强制重生点（任意维度，不依赖床/锚方块）。
	Kind string `json:"kind,omitempty"`
}

// effectRecord 是持久化的一个状态效果。
type effectRecord struct {
	ID        int32 `json:"id"`
	Duration  int32 `json:"duration"`
	Amplifier int32 `json:"amplifier,omitempty"`
	Ambient   bool  `json:"ambient,omitempty"`
	Visible   bool  `json:"visible,omitempty"`
	ShowIcon  bool  `json:"show_icon,omitempty"`
}

// playerItem 是物品栏中的一个堆栈；Item 为命名空间 ID。
// Potion 是药水内容（0 = 无；N > 0 表示药水注册表 ID N-1）；
// Damage 是耐久损耗（0 = 无）；RepairCost 是铁砧累积惩罚（0 = 无）；
// CustomName 是自定义名称（空 = 无）；Enchantments 是附魔列表（按附魔 ID 升序）；
// TrimPattern/TrimMaterial 是纹饰图案与材质名（空 = 无）。
type playerItem struct {
	Slot         int                 `json:"slot"`
	Item         string              `json:"item"`
	Count        int32               `json:"count"`
	Potion       int32               `json:"potion,omitempty"`
	Damage       int32               `json:"damage,omitempty"`
	RepairCost   int32               `json:"repair_cost,omitempty"`
	CustomName   string              `json:"custom_name,omitempty"`
	Enchantments []storedEnchantment `json:"enchantments,omitempty"`
	TrimPattern  string              `json:"trim_pattern,omitempty"`
	TrimMaterial string              `json:"trim_material,omitempty"`
	Components   []storedComponent   `json:"components,omitempty"`
}

// storedComponent 是一个数据组件的原始网络负载（JSON 中为 base64）。
type storedComponent struct {
	ID   int32  `json:"id"`
	Data []byte `json:"data"`
}

// maxStoredComponentSize 是单个数据组件持久化负载上限（与协议层一致）。
const (
	maxStoredComponentSize   = 1 << 20
	maxStoredComponentCount  = 64
	maxStoredEffectAmplifier = 255
)

// storedComponents 把物品组件转为持久化格式。
func storedComponents(entries []item.RawComponent) []storedComponent {
	if len(entries) == 0 {
		return nil
	}
	out := make([]storedComponent, 0, min(len(entries), 64))
	for _, entry := range entries {
		if len(out) >= 64 {
			break
		}
		if entry.ID <= 0 || len(entry.Data) > maxStoredComponentSize {
			continue
		}
		out = append(out, storedComponent{ID: entry.ID, Data: entry.Data})
	}
	return out
}

// applyStoredComponents 把持久化组件应用到堆栈（丢弃非法条目）。
func applyStoredComponents(stack *item.Stack, entries []storedComponent) {
	if len(entries) > 64 {
		entries = entries[:64]
	}
	for _, entry := range entries {
		if entry.ID <= 0 || len(entry.Data) > maxStoredComponentSize {
			continue
		}
		*stack = stack.WithComponent(entry.ID, entry.Data)
	}
}

// storedEnchantment 是持久化的一个附魔条目。
type storedEnchantment struct {
	ID    int32 `json:"id"`
	Level int32 `json:"level"`
}

// storedEnchantments 把附魔列表转为持久化格式。
func storedEnchantments(entries []item.EnchantmentEntry) []storedEnchantment {
	if len(entries) == 0 {
		return nil
	}
	out := make([]storedEnchantment, len(entries))
	for i, entry := range entries {
		out[i] = storedEnchantment{ID: entry.ID, Level: entry.Level}
	}
	return out
}

// itemEnchantments 把持久化附魔列表转为物品附魔（跳过未知/非法条目，按 ID 升序）。
func itemEnchantments(entries []storedEnchantment) []item.EnchantmentEntry {
	if len(entries) == 0 {
		return nil
	}
	out := make([]item.EnchantmentEntry, 0, len(entries))
	sorted := true
	prevID := int32(-1)
	for _, entry := range entries {
		if entry.ID < 0 || entry.ID >= registry.EnchantmentCount || entry.Level <= 0 {
			continue
		}
		if entry.ID < prevID {
			sorted = false
		}
		prevID = entry.ID
		out = append(out, item.EnchantmentEntry{ID: entry.ID, Level: entry.Level})
	}
	if !sorted && len(out) > 1 {
		slices.SortFunc(out, func(a, b item.EnchantmentEntry) int { return cmp.Compare(a.ID, b.ID) })
	}
	return out
}

// loadPlayerData 从世界目录读取玩家数据；文件不存在时保持为空。
// 文件格式损坏时返回错误（服务器记录日志后继续运行）；单条记录损坏时跳过。
func (s *Server) loadPlayerData() error {
	path := filepath.Join(s.config.WorldDir, playerFileName)
	var file playerFile
	if _, err := loadJSONWithBackup(path, &file); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			records, datErr := readAllVanillaPlayerData(s.config.WorldDir)
			if datErr != nil {
				return fmt.Errorf("读取原版 playerdata 失败：%w", datErr)
			}
			file.Players = records
		} else {
			return err
		}
	}
	loaded := make(map[[16]byte]playerRecord, len(file.Players))
	for _, record := range file.Players {
		sanitizePlayerRecord(&record)
		uuid, uuidErr := parseMobUUID(record.UUID)
		if uuidErr != nil {
			slog.Warn("跳过无效的玩家记录", "uuid", record.UUID, "error", uuidErr)
			continue
		}
		// 原版 JSON 是 players.json 缺失字段时的回退来源：旧 gmcs 存档
		// 或从原版世界迁移的玩家记录没有统计/进度时从 stats/、
		// advancements/ 读取。
		if len(record.Stats) == 0 {
			if stats, statsErr := readVanillaPlayerStats(s.config.WorldDir, uuid); statsErr != nil {
				slog.Warn("读取原版玩家统计失败", "uuid", record.UUID, "error", statsErr)
			} else {
				record.Stats = stats
			}
		}
		if len(record.Advancements) == 0 {
			if advancements, advErr := readVanillaPlayerAdvancements(s.config.WorldDir, uuid); advErr != nil {
				slog.Warn("读取原版玩家进度失败", "uuid", record.UUID, "error", advErr)
			} else {
				record.Advancements = advancements
			}
		}
		loaded[uuid] = record
	}
	s.playerDataMu.Lock()
	s.playerData = loaded
	s.playerDataMu.Unlock()
	if len(loaded) > 0 {
		slog.Info("loaded player data", "count", len(loaded))
	}
	return nil
}

// playerDataSnapshot 返回某个玩家的持久化记录（深拷贝副本）与是否存在。
func (s *Server) playerDataSnapshot(uuid [16]byte) (playerRecord, bool) {
	s.playerDataMu.Lock()
	defer s.playerDataMu.Unlock()
	record, ok := s.playerData[uuid]
	if !ok {
		return playerRecord{}, false
	}
	return clonePlayerRecord(record), true
}

func clonePlayerRecord(r playerRecord) playerRecord {
	if r.Absorption != nil {
		v := *r.Absorption
		r.Absorption = &v
	}
	if r.Air != nil {
		v := *r.Air
		r.Air = &v
	}
	if r.Spawn != nil {
		v := *r.Spawn
		r.Spawn = &v
	}
	r.Inventory = clonePlayerItems(r.Inventory)
	r.EnderItems = clonePlayerItems(r.EnderItems)
	if r.Effects != nil {
		r.Effects = append([]effectRecord(nil), r.Effects...)
	}
	if r.Attributes != nil {
		attrs := make([]storedAttribute, len(r.Attributes))
		for i, a := range r.Attributes {
			if a.Modifiers != nil {
				a.Modifiers = append([]storedAttributeModifier(nil), a.Modifiers...)
			}
			attrs[i] = a
		}
		r.Attributes = attrs
	}
	if r.Advancements != nil {
		advs := make([]advancementProgressRecord, len(r.Advancements))
		for i, a := range r.Advancements {
			if a.Criteria != nil {
				a.Criteria = append([]string(nil), a.Criteria...)
			}
			advs[i] = a
		}
		r.Advancements = advs
	}
	if r.Recipes != nil {
		r.Recipes = append([]recipeOverrideRecord(nil), r.Recipes...)
	}
	if r.Stats != nil {
		r.Stats = append([]storedStat(nil), r.Stats...)
	}
	r.ShoulderParrotLeft = cloneShoulderParrotRecord(r.ShoulderParrotLeft)
	r.ShoulderParrotRight = cloneShoulderParrotRecord(r.ShoulderParrotRight)
	return r
}

func clonePlayerItems(items []playerItem) []playerItem {
	if items == nil {
		return nil
	}
	out := make([]playerItem, len(items))
	for i, it := range items {
		if it.Enchantments != nil {
			it.Enchantments = append([]storedEnchantment(nil), it.Enchantments...)
		}
		if it.Components != nil {
			comps := make([]storedComponent, len(it.Components))
			for j, c := range it.Components {
				if c.Data != nil {
					c.Data = append([]byte(nil), c.Data...)
				}
				comps[j] = c
			}
			it.Components = comps
		}
		out[i] = it
	}
	return out
}

func cloneShoulderParrotRecord(p *shoulderParrotRecord) *shoulderParrotRecord {
	if p == nil {
		return nil
	}
	cp := *p
	cp.Equipment = clonePlayerItems(p.Equipment)
	return &cp
}

// playerAutosaveLoop 周期性保存全部在线玩家；ctx 取消时退出。
func (s *Server) playerAutosaveLoop(ctx context.Context) {
	ticker := time.NewTicker(s.playerAutosaveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if s.savesOff.Load() {
				continue
			}
			if err := s.saveAllPlayerData(); err != nil {
				slog.Error("自动保存玩家数据失败", "error", err)
			}
		}
	}
}

// saveAllPlayerData 保存全部已加入玩家的当前状态（周期自动保存）。
// 先构造记录再取 playerDataMu，避免与退出路径的锁顺序产生依赖。
func (s *Server) saveAllPlayerData() error {
	s.mu.Lock()
	players := make([]*session, 0, len(s.players))
	for _, player := range s.players {
		if player.isJoined() {
			players = append(players, player)
		}
	}
	s.mu.Unlock()
	if len(players) == 0 {
		return nil
	}
	records := make([]playerRecord, len(players))
	for i, player := range players {
		records[i] = playerRecordFromSession(player)
		sanitizePlayerRecord(&records[i])
	}
	s.playerDataMu.Lock()
	for i := range records {
		s.playerData[players[i].uuid] = records[i]
	}
	_, err := s.writePlayersJSONLocked()
	s.playerDataMu.Unlock()
	if err != nil {
		return err
	}
	return writeVanillaPlayerExtrasBatch(s.config.WorldDir, records)
}

// savePlayerData 把单个玩家的状态写入内存表并落盘（退出路径与测试使用）。
// 可在任意 goroutine 调用：位置/生命等经 stateMu 读取，物品栏内部有锁。
func (s *Server) savePlayerData(player *session) {
	// 同 UUID 新会话已注册时，旧会话的延迟保存不能覆盖新会话的存档。
	s.mu.Lock()
	current, tracked := s.players[player.uuid]
	s.mu.Unlock()
	if tracked && current != player {
		return
	}
	record := playerRecordFromSession(player)
	sanitizePlayerRecord(&record)
	s.playerDataMu.Lock()
	if s.playerData == nil {
		s.playerData = make(map[[16]byte]playerRecord)
	}
	s.playerData[player.uuid] = record
	_, err := s.writePlayersJSONLocked()
	s.playerDataMu.Unlock()
	if err == nil {
		err = writeVanillaPlayerExtras(s.config.WorldDir, record)
	}
	if err != nil {
		slog.Error("保存玩家数据失败", "name", player.name, "error", err)
	}
}

var r1509PlayerJSONBufPool = sync.Pool{
	New: func() any {
		return bytes.NewBuffer(make([]byte, 0, 4096))
	},
}

const r1509MaxPooledJSONBufCap = 4 << 20

// writePlayerFileLocked 把全部玩家数据原子写入磁盘；调用方必须持有 playerDataMu。
func (s *Server) writePlayersJSONLocked() ([]playerRecord, error) {
	records := make([]playerRecord, 0, len(s.playerData))
	for _, record := range s.playerData {
		sanitizePlayerRecord(&record)
		records = append(records, record)
	}
	slices.SortFunc(records, func(a, b playerRecord) int { return cmp.Compare(a.UUID, b.UUID) })
	buf := r1509PlayerJSONBufPool.Get().(*bytes.Buffer)
	buf.Reset()
	enc := json.NewEncoder(buf)
	enc.SetIndent("", "  ")
	if err := enc.Encode(playerFile{Players: records}); err != nil {
		if buf.Cap() <= r1509MaxPooledJSONBufCap {
			r1509PlayerJSONBufPool.Put(buf)
		}
		return nil, err
	}
	err := writeAtomicFileWithBackup(filepath.Join(s.config.WorldDir, playerFileName), buf.Bytes(), 0o644)
	if buf.Cap() <= r1509MaxPooledJSONBufCap {
		r1509PlayerJSONBufPool.Put(buf)
	}
	if err != nil {
		return nil, err
	}
	return records, nil
}

func writeVanillaPlayerExtrasBatch(worldDir string, records []playerRecord) error {
	var firstErr error
	for _, record := range records {
		if err := writeVanillaPlayerExtras(worldDir, record); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

func (s *Server) writePlayerFileLocked() error {
	records, err := s.writePlayersJSONLocked()
	if err != nil {
		return err
	}
	return writeVanillaPlayerExtrasBatch(s.config.WorldDir, records)
}

// sanitizePlayerRecord 隔离持久化记录中的非有限数值、非法属性条目与五个
// 可选子系统字段（末影箱/效果/配方覆盖/进度条件/统计）的记录级异常。
// 协议解析已经拒绝 NaN/Inf 朝向，但旧存档、插件/测试直接构造的记录仍可能
// 污染整个 players.json；序列化前做最后一道防线，避免单条记录让所有玩家
// 保存失败。
func sanitizePlayerRecord(record *playerRecord) {
	if record == nil {
		return
	}
	invalid := false
	if !finiteFloat64(record.X) || !finiteFloat64(record.Y) || !finiteFloat64(record.Z) {
		record.X, record.Y, record.Z = 0, 64, 0
		invalid = true
	}
	if !finiteFloat64(float64(record.Yaw)) || !finiteFloat64(float64(record.Pitch)) {
		record.Yaw, record.Pitch = 0, 0
		invalid = true
	}
	if !finiteFloat64(float64(record.Health)) {
		record.Health = maxPlayerHealth
		invalid = true
	}
	if record.Food < 0 {
		record.Food = 0
		invalid = true
	} else if record.Food > maxPlayerFood {
		record.Food = maxPlayerFood
		invalid = true
	}
	if !finiteFloat64(float64(record.Saturation)) {
		record.Saturation = playerSaturation
		invalid = true
	}
	if !finiteFloat64(float64(record.Exhaustion)) {
		record.Exhaustion = 0
		invalid = true
	}
	if record.Absorption != nil && !finiteFloat64(float64(*record.Absorption)) {
		record.Absorption = nil
		invalid = true
	}
	if sanitized, changed := sanitizeStoredAttributes(record.Attributes); changed {
		record.Attributes = sanitized
		invalid = true
	}
	if sanitizePlayerRecordSlices(record) {
		invalid = true
	}
	if invalid {
		slog.Warn("玩家记录包含非法字段，已重置或清理", "uuid", record.UUID, "name", record.Name)
	}
}

// sanitizePlayerRecordSlices 清洗记录里五个可选子系统字段（末影箱、效果、
// 配方覆盖、进度条件与统计）。这些字段来自旧存档或第三方工具时可能包含
// 越界槽位、未知效果、重复条目等异常；统一在记录边界归一化，恢复逻辑
// 便只需处理合法数据，落盘内容也保持确定。返回是否发生了修改。
func sanitizePlayerRecordSlices(record *playerRecord) bool {
	items, itemsChanged := sanitizeStoredItemSlots(record.EnderItems, enderChestSlots)
	record.EnderItems = items
	effects, effectsChanged := sanitizeStoredEffects(record.Effects)
	record.Effects = effects
	recipes, recipesChanged := sanitizeStoredRecipeOverrides(record.Recipes)
	record.Recipes = recipes
	advancements, advancementsChanged := sanitizeStoredAdvancementProgress(record.Advancements)
	record.Advancements = advancements
	stats, statsChanged := sanitizeStoredStats(record.Stats)
	record.Stats = stats
	return itemsChanged || effectsChanged || recipesChanged || advancementsChanged || statsChanged
}

// sanitizeStoredItemSlots 归一化持久化的槽位物品列表：丢弃越界槽位、
// 非正数量与空物品名；同一槽位的重复记录保留最后一条（与
// applyPlayerRecord 的覆盖顺序一致），并按槽位升序输出。未知物品名保留，
// 避免旧版本服务器读取新版本存档后做破坏性删除（恢复时会跳过并记录日志）。
func r1509IsTrimmed(s string) bool {
	if s == "" {
		return true
	}
	first, last := s[0], s[len(s)-1]
	if first == ' ' || first == '\t' || first == '\n' || first == '\r' ||
		last == ' ' || last == '\t' || last == '\n' || last == '\r' {
		return false
	}
	if first < 0x80 && last < 0x80 {
		return true
	}
	return strings.TrimSpace(s) == s
}

func r1509IsTrimmedLowerASCII(s string) bool {
	if s == "" {
		return true
	}
	first, last := s[0], s[len(s)-1]
	if first == ' ' || first == '\t' || first == '\n' || first == '\r' ||
		last == ' ' || last == '\t' || last == '\n' || last == '\r' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return strings.ToLower(strings.TrimSpace(s)) == s
		}
		if c >= 'A' && c <= 'Z' {
			return false
		}
	}
	return true
}

func sanitizeStoredItemSlots(entries []playerItem, slots int) ([]playerItem, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	// Fast path: already sorted by strictly increasing valid slot, positive count, and trimmed name.
	prevSlot := -1
	clean := true
	for _, entry := range entries {
		if entry.Slot <= prevSlot || entry.Slot >= slots || entry.Count <= 0 || entry.Item == "" || !r1509IsTrimmed(entry.Item) {
			clean = false
			break
		}
		prevSlot = entry.Slot
	}
	if clean {
		return entries, false
	}
	bySlot := make([]int, slots)
	for i := range bySlot {
		bySlot[i] = -1
	}
	changed := false
	for index, entry := range entries {
		name := strings.TrimSpace(entry.Item)
		if entry.Slot < 0 || entry.Slot >= slots || entry.Count <= 0 || name == "" {
			changed = true
			continue
		}
		if name != entry.Item || bySlot[entry.Slot] >= 0 {
			changed = true
		}
		bySlot[entry.Slot] = index
	}
	out := make([]playerItem, 0, min(len(entries), slots))
	for slot := 0; slot < slots; slot++ {
		index := bySlot[slot]
		if index < 0 {
			continue
		}
		entry := entries[index]
		entry.Slot = slot
		entry.Item = strings.TrimSpace(entry.Item)
		out = append(out, entry)
	}
	if len(out) == 0 {
		return nil, changed
	}
	return out, changed
}

// sanitizeStoredEffects 归一化持久化的状态效果：丢弃未知 ID、已过期/非法
// 持续时间（0 或小于 -1）与瞬间效果（瞬间治疗/伤害/饱和在施加时立即结算，
// 不会进入持续效果列表）；等级（amplifier）为负时夹到 0；同一 ID 的重复
// 记录保留最后一条，并按 ID 升序输出（与固定数组遍历顺序一致）。
func sanitizeStoredEffects(entries []effectRecord) ([]effectRecord, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	prevID := int32(-1)
	clean := true
	for _, entry := range entries {
		if entry.ID <= prevID || entry.ID >= mobEffectCount || entry.Duration == 0 || entry.Duration < -1 ||
			potionInstantEffect(entry.ID) || entry.Amplifier < 0 || entry.Amplifier > maxStoredEffectAmplifier {
			clean = false
			break
		}
		prevID = entry.ID
	}
	if clean {
		return entries, false
	}
	byID := make(map[int32]effectRecord, min(len(entries), mobEffectCount))
	changed := false
	for _, entry := range entries {
		if entry.ID < 0 || entry.ID >= mobEffectCount || entry.Duration == 0 || entry.Duration < -1 ||
			potionInstantEffect(entry.ID) {
			changed = true
			continue
		}
		if clamped := min(max(entry.Amplifier, 0), maxStoredEffectAmplifier); clamped != entry.Amplifier {
			entry.Amplifier = clamped
			changed = true
		}
		if _, exists := byID[entry.ID]; exists {
			changed = true
		}
		byID[entry.ID] = entry
	}
	if len(byID) == 0 {
		return nil, changed
	}
	out := make([]effectRecord, 0, len(byID))
	for id := int32(0); id < mobEffectCount; id++ {
		if entry, ok := byID[id]; ok {
			out = append(out, entry)
		}
	}
	return out, changed
}

// sanitizeStoredRecipeOverrides 归一化 /recipe 的显式覆盖记录：名称去空白、
// 转小写并补全 minecraft: 命名空间，空名丢弃；同名记录保留最后一条；
// "*" 解锁等价于默认全解锁（/recipe give * 会清空覆盖），因此删除该冗余
// 记录；输出按名称排序。
func sanitizeStoredRecipeOverrides(entries []recipeOverrideRecord) ([]recipeOverrideRecord, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	clean := true
	for i, entry := range entries {
		name := entry.Name
		if name == "" || (name == "*" && entry.Unlocked) {
			clean = false
			break
		}
		if !r1509IsTrimmedLowerASCII(name) || (name != "*" && !strings.Contains(name, ":")) {
			clean = false
			break
		}
		if i > 0 && name <= entries[i-1].Name {
			clean = false
			break
		}
	}
	if clean {
		return entries, false
	}
	byName := make(map[string]bool, len(entries))
	changed := false
	for _, entry := range entries {
		name := strings.ToLower(strings.TrimSpace(entry.Name))
		if name == "" {
			changed = true
			continue
		}
		if name != "*" && !strings.Contains(name, ":") {
			name = "minecraft:" + name
		}
		if name != entry.Name {
			changed = true
		}
		if _, exists := byName[name]; exists {
			changed = true
		}
		byName[name] = entry.Unlocked
	}
	// 先按“最后一条生效”去重，再删除最终为解锁的通配符（默认即全解锁）。
	if unlocked, ok := byName["*"]; ok && unlocked {
		delete(byName, "*")
		changed = true
	}
	if len(byName) == 0 {
		return nil, changed
	}
	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}
	slices.Sort(names)
	out := make([]recipeOverrideRecord, 0, len(names))
	for _, name := range names {
		out = append(out, recipeOverrideRecord{Name: name, Unlocked: byName[name]})
	}
	return out, changed
}

// sanitizeStoredAdvancementProgress 归一化持久化的进度条件：ID 去空白并
// 补全 minecraft: 命名空间，条件名去空白、空条件丢弃；同一进度的多条
// 记录合并（与 restoreAdvancementProgress 的合并语义一致），条件和条目
// 分别排序，保证落盘内容确定。
func sanitizeStoredAdvancementProgress(entries []advancementProgressRecord) ([]advancementProgressRecord, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	clean := true
	for i, entry := range entries {
		if entry.ID == "" || normalizeAdvancementID(entry.ID) != entry.ID || len(entry.Criteria) == 0 {
			clean = false
			break
		}
		if i > 0 && entry.ID <= entries[i-1].ID {
			clean = false
			break
		}
		for j, raw := range entry.Criteria {
			if raw == "" || !r1509IsTrimmed(raw) || (j > 0 && raw <= entry.Criteria[j-1]) {
				clean = false
				break
			}
		}
		if !clean {
			break
		}
	}
	if clean {
		return entries, false
	}
	byID := make(map[string]map[string]struct{}, len(entries))
	changed := false
	for _, entry := range entries {
		id := normalizeAdvancementID(entry.ID)
		if id == "" {
			changed = true
			continue
		}
		if id != entry.ID {
			changed = true
		}
		criteria := byID[id]
		if criteria == nil {
			criteria = make(map[string]struct{}, len(entry.Criteria))
			byID[id] = criteria
		} else {
			changed = true
		}
		if len(entry.Criteria) == 0 {
			changed = true
		}
		for _, raw := range entry.Criteria {
			name := strings.TrimSpace(raw)
			if name == "" {
				changed = true
				continue
			}
			if _, exists := criteria[name]; exists || name != raw {
				changed = true
			}
			criteria[name] = struct{}{}
		}
	}
	if len(byID) == 0 {
		return nil, changed
	}
	ids := make([]string, 0, len(byID))
	for id := range byID {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	out := make([]advancementProgressRecord, 0, len(ids))
	for _, id := range ids {
		criteria := byID[id]
		if len(criteria) == 0 {
			changed = true
			continue
		}
		names := make([]string, 0, len(criteria))
		for name := range criteria {
			names = append(names, name)
		}
		slices.Sort(names)
		out = append(out, advancementProgressRecord{ID: id, Criteria: names})
	}
	if len(out) == 0 {
		return nil, changed
	}
	return out, changed
}

// sanitizeStoredStats 归一化持久化统计：类别与条目名去空白并转小写，空名
// 与非正数值丢弃；同一 (类别, 条目) 的重复记录保留最后一条——恢复时
// restorePlayerStats 会逐条累加，重复记录会把统计值算两次；输出按类别、
// 条目排序。
func sanitizeStoredStats(entries []storedStat) ([]storedStat, bool) {
	if len(entries) == 0 {
		return nil, false
	}
	clean := true
	for i, entry := range entries {
		if entry.Category == "" || entry.Stat == "" || entry.Value <= 0 {
			clean = false
			break
		}
		if !r1509IsTrimmedLowerASCII(entry.Category) ||
			!r1509IsTrimmedLowerASCII(entry.Stat) {
			clean = false
			break
		}
		if i > 0 {
			prev := entries[i-1]
			if entry.Category < prev.Category || (entry.Category == prev.Category && entry.Stat <= prev.Stat) {
				clean = false
				break
			}
		}
	}
	if clean {
		return entries, false
	}
	type storedStatKey struct {
		category string
		stat     string
	}
	indexByKey := make(map[storedStatKey]int, len(entries))
	out := make([]storedStat, 0, len(entries))
	changed := false
	for _, entry := range entries {
		category := strings.ToLower(strings.TrimSpace(entry.Category))
		stat := strings.ToLower(strings.TrimSpace(entry.Stat))
		if category == "" || stat == "" || entry.Value <= 0 {
			changed = true
			continue
		}
		if category != entry.Category || stat != entry.Stat {
			changed = true
		}
		sanitized := storedStat{Category: category, Stat: stat, Value: entry.Value}
		key := storedStatKey{category: category, stat: stat}
		if index, exists := indexByKey[key]; exists {
			out[index] = sanitized
			changed = true
			continue
		}
		indexByKey[key] = len(out)
		out = append(out, sanitized)
	}
	if len(out) == 0 {
		return nil, changed
	}
	slices.SortFunc(out, func(a, b storedStat) int {
		if c := cmp.Compare(a.Category, b.Category); c != 0 {
			return c
		}
		return cmp.Compare(a.Stat, b.Stat)
	})
	return out, changed
}

// playerRecordFromSession 由会话当前状态构造持久化记录。
func playerRecordFromSession(player *session) playerRecord {
	x, y, z, yaw, pitch := player.playerPosition()
	player.stateMu.Lock()
	health := player.health
	food := player.food
	saturation := player.saturation
	absorption := player.absorption
	experience := player.experience
	exhaustion := player.exhaustion
	foodTimer := player.foodTimer
	bedSpawn := player.bedSpawn
	attributes := player.storedAttributesLocked()
	advancements := storedAdvancementProgressLocked(player)
	player.stateMu.Unlock()
	recipes := storedRecipeOverrides(player)
	dead := player.dead.Load()
	gameMode := player.gameModeID()
	modeName, ok := config.GameModeName(config.GameMode(gameMode))
	if !ok {
		modeName = "survival"
	}
	enderItems := enderItemsOf(player)
	items := make([]playerItem, 0, item.InventorySlots)
	for slot, stack := range player.inventory.Slots() {
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		items = append(items, playerItem{
			Slot: slot, Item: name, Count: stack.Count, Potion: stack.PotionID,
			Damage: stack.Damage, RepairCost: stack.RepairCost, CustomName: stack.CustomName,
			Enchantments: storedEnchantments(stack.Enchantments),
			TrimPattern:  stack.TrimPattern, TrimMaterial: stack.TrimMaterial,
			Components: storedComponents(stack.Components),
		})
	}
	shoulderLeft, shoulderRight := snapshotShoulderParrots(player.uuid)
	return playerRecord{
		UUID:                r1509FormatUUIDHex(player.uuid),
		Name:                player.name,
		Dimension:           player.dimensionID().Name(),
		X:                   x,
		Y:                   y,
		Z:                   z,
		Yaw:                 yaw,
		Pitch:               pitch,
		Health:              health,
		Dead:                dead,
		Food:                food,
		Saturation:          saturation,
		Absorption:          &absorption,
		Experience:          experience,
		GameMode:            modeName,
		Inventory:           items,
		EnderItems:          enderItems,
		SelectedSlot:        int32(player.selectedHotbarSlot()),
		Air:                 new(player.air.Load()),
		FireTicks:           player.fireTicks.Load(),
		TicksFrozen:         player.ticksFrozen.Load(),
		Exhaustion:          exhaustion,
		FoodTimer:           int32(foodTimer),
		Effects:             storedEffects(player.activeEffects()),
		Spawn:               storedBedSpawn(bedSpawn),
		Attributes:          attributes,
		Advancements:        advancements,
		Recipes:             recipes,
		Stats:               storedPlayerStats(player),
		ShoulderParrotLeft:  shoulderLeft,
		ShoulderParrotRight: shoulderRight,
	}
}

// storedBedSpawn 把床重生点转为持久化格式。
func storedBedSpawn(point *bedSpawnPoint) *spawnRecord {
	if point == nil {
		return nil
	}
	kind := ""
	if point.Anchor {
		kind = "anchor"
	}
	if point.Forced {
		kind = "forced"
	}
	return &spawnRecord{Dimension: point.Dim.Name(), X: point.X, Y: point.Y, Z: point.Z, Kind: kind}
}

func storedEffects(effects []effectSnapshot) []effectRecord {
	if len(effects) == 0 {
		return nil
	}
	out := make([]effectRecord, len(effects))
	for i, effect := range effects {
		out[i] = effectRecord{ID: effect.ID, Duration: effect.Duration, Amplifier: effect.Amplifier,
			Ambient: effect.Ambient, Visible: effect.Visible, ShowIcon: effect.ShowIcon}
	}
	return out
}

// applyStoredTrim 把持久化的纹饰字段应用到堆栈（非法组合直接丢弃）。
func applyStoredTrim(stack *item.Stack, stored playerItem) {
	if item.IsValidTrim(stored.TrimPattern, stored.TrimMaterial) {
		stack.TrimPattern = stored.TrimPattern
		stack.TrimMaterial = stored.TrimMaterial
	}
}

// enderItemsOf 把会话的末影箱内容转为持久化记录格式。
func enderItemsOf(player *session) []playerItem {
	var items []playerItem
	for slot := 0; slot < enderChestSlots; slot++ {
		stack := player.enderChest.Get(slot)
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		if items == nil {
			items = make([]playerItem, 0, enderChestSlots-slot)
		}
		items = append(items, playerItem{
			Slot: slot, Item: name, Count: stack.Count, Potion: stack.PotionID,
			Damage: stack.Damage, RepairCost: stack.RepairCost, CustomName: stack.CustomName,
			Enchantments: storedEnchantments(stack.Enchantments),
			TrimPattern:  stack.TrimPattern, TrimMaterial: stack.TrimMaterial,
			Components: storedComponents(stack.Components),
		})
	}
	return items
}

// applyPlayerRecord 把持久化的玩家状态应用到会话（进入世界前调用）。
// 位置非法（NaN/Inf）时回退到出生点；死亡状态保持死亡（客户端显示死亡界面，
// 等待重生请求）；非死亡记录的非法生命值按满生命处理；
// 未知物品（例如来自其他版本的记录）会被跳过；进度条件只恢复数据包中
// 仍存在的进度与条件，其余丢弃。
func (s *session) applyPlayerRecord(record playerRecord) {
	// 先恢复维度（位置回退需要知道所在维度的出生点）。
	if dim, ok := world.ParseDimension(record.Dimension); ok {
		s.setDimension(dim)
	}
	x, y, z := record.X, record.Y, record.Z
	if !validStoredPosition(x, y, z) {
		x, y, z = s.server.spawnPositionFor(s.dimensionID())
	}
	yaw, pitch := record.Yaw, record.Pitch
	if !finiteFloat(float64(yaw)) {
		yaw = 0
	}
	if !finiteFloat(float64(pitch)) || pitch < -90 || pitch > 90 {
		pitch = 0
	}
	s.setPlayerPosition(x, y, z, yaw, pitch)

	// 属性（尤其是 max_health）必须在读取生命值前恢复：存档中的生命值
	// 要按恢复后的上限夹取。生命提升效果随后在属性值之上叠加。
	s.stateMu.Lock()
	s.restoreAttributesLocked(record.Attributes)
	maxHealth := float32(maxPlayerHealth)
	if instance := s.attributes[attrMaxHealth]; instance != nil {
		maxHealth = float32(s.attributeValueLocked(attrMaxHealth))
	}
	for _, effect := range record.Effects {
		if effect.ID == registry.MobEffectHealthBoost && effect.Duration > 0 {
			amp := min(max(effect.Amplifier, 0), maxStoredEffectAmplifier)
			maxHealth += 4 * float32(amp+1)
			break
		}
	}
	switch {
	case record.Dead:
		// 上次退出时处于死亡状态：保持死亡（发送重生请求后才会复活）。
		s.health = 0
		s.dead.Store(true)
	case record.Health > 0 && record.Health <= maxHealth:
		s.health = record.Health
	default:
		s.health = maxHealth
	}
	food := record.Food
	if food < 0 {
		food = 0
	} else if food > maxPlayerFood {
		food = maxPlayerFood
	}
	s.food = food
	saturation := record.Saturation
	if !finiteFloat(float64(saturation)) || saturation < 0 {
		saturation = 0
	} else if saturation > float32(maxPlayerFood) {
		saturation = float32(maxPlayerFood)
	}
	s.saturation = saturation
	absorption := float32(0)
	if record.Absorption != nil {
		absorption = *record.Absorption
		if !finiteFloat(float64(absorption)) || absorption < 0 {
			absorption = 0
		} else if absorption > maxPlayerHealth {
			absorption = maxPlayerHealth
		}
	}
	s.absorption = absorption
	if record.Experience > 0 {
		s.experience = record.Experience
	}
	if mode, ok := config.GameModeID(record.GameMode); ok {
		s.gameMode.Store(uint32(mode))
	}
	// 疲劳度与饥饿计时（原版 foodExhaustionLevel / foodTickTimer）。
	exhaustion := record.Exhaustion
	if !finiteFloat(float64(exhaustion)) || exhaustion < 0 {
		exhaustion = 0
	} else if exhaustion > maxStoredExhaustion {
		exhaustion = maxStoredExhaustion
	}
	s.exhaustion = exhaustion
	foodTimer := record.FoodTimer
	if foodTimer < 0 {
		foodTimer = 0
	} else if foodTimer > playerFoodTickInterval {
		foodTimer = playerFoodTickInterval
	}
	s.foodTimer = int(foodTimer)
	s.stateMu.Unlock()

	// 氧气与着火（原版 Air/Fire）；旧记录没有 Air 时保持满氧气。
	if record.Air != nil {
		air := *record.Air
		if air < -20 || air > maxStoredAir {
			air = maxPlayerAir
		}
		s.air.Store(air)
	}
	fireTicks := record.FireTicks
	if fireTicks < 0 {
		fireTicks = 0
	} else if fireTicks > maxStoredFireTicks {
		fireTicks = maxStoredFireTicks
	}
	s.fireTicks.Store(fireTicks)
	s.ticksFrozen.Store(min(max(record.TicksFrozen, 0), mobFreezeTicksRequired))

	// 持续状态效果（旧记录缺省为空；非法 ID/持续时间直接跳过）。
	s.stateMu.Lock()
	for _, effect := range record.Effects {
		if effect.ID < 0 || effect.ID >= mobEffectCount || effect.Duration == 0 || effect.Duration < -1 {
			continue
		}
		amp := min(max(effect.Amplifier, 0), maxStoredEffectAmplifier)
		instance := mobEffectInstance{active: true, duration: effect.Duration, amplifier: amp,
			ambient: effect.Ambient, visible: effect.Visible, showIcon: effect.ShowIcon}
		switch effect.ID {
		case registry.MobEffectRegeneration:
			instance.nextTick = effectRegenerationInterval >> max(instance.amplifier, 0)
		case registry.MobEffectPoison:
			instance.nextTick = effectPoisonInterval >> max(instance.amplifier, 0)
		case registry.MobEffectWither:
			instance.nextTick = effectWitherInterval >> max(instance.amplifier, 0)
		}
		s.effects[effect.ID] = instance
	}
	if record.Absorption == nil && s.effects[registry.MobEffectAbsorption].active {
		// 旧记录没有吸收字段：按效果等级恢复到满吸收值。
		amp := min(max(s.effects[registry.MobEffectAbsorption].amplifier, 0), maxStoredEffectAmplifier)
		s.absorption = min(float32(4*(amp+1)), maxPlayerHealth)
	}
	s.clampHealthLocked()
	s.stateMu.Unlock()

	// 重生点（旧记录缺省；非法坐标/维度直接忽略）。
	// 原版 ServerPlayer.setRespawnPosition 同时保存 respawn_position、
	// respawn_dimension 与 respawn_forced；/spawnpoint 设置的 forced 点
	// 不依赖床/锚方块且允许任意维度（近似 respawn_forced=true）。旧实现
	// 只在主世界床与下界锚分支恢复，重启后 forced 点会被静默丢弃。
	if record.Spawn != nil {
		if dim, ok := world.ParseDimension(record.Spawn.Dimension); ok &&
			validStoredPosition(record.Spawn.X, record.Spawn.Y, record.Spawn.Z) {
			point := bedSpawnPoint{Dim: dim, X: record.Spawn.X, Y: record.Spawn.Y, Z: record.Spawn.Z}
			switch {
			case record.Spawn.Kind == "forced":
				s.setForcedSpawn(point)
			case record.Spawn.Kind == "anchor" && dim == world.DimensionNether:
				point.Anchor = true
				s.setAnchorSpawn(point)
			case dim == world.DimensionOverworld:
				s.setBedSpawn(point)
			}
		}
	}

	// 选中的快捷栏槽位（越界值由 setter 忽略，保持默认 0）。
	s.setSelectedHotbarSlot(int(record.SelectedSlot))

	// 进度条件（旧记录缺省表示没有进度；数据包中已不存在的进度/条件丢弃）。
	restoreAdvancementProgress(s.server, s, record.Advancements)

	// 配方解锁覆盖（旧记录缺省表示没有显式覆盖）。
	s.server.restoreRecipeOverrides(s, record.Recipes)

	// 原版统计计数器（旧记录缺省表示没有统计）。
	s.restorePlayerStats(record.Stats)
	if record.ShoulderParrotLeft != nil || record.ShoulderParrotRight != nil {
		restoreShoulderParrots(s.uuid, record.ShoulderParrotLeft, record.ShoulderParrotRight)
	}

	for _, stored := range record.EnderItems {
		if stored.Slot < 0 || stored.Slot >= enderChestSlots || stored.Count <= 0 {
			continue
		}
		stack, err := item.FromName(stored.Item, stored.Count)
		if err != nil {
			slog.Warn("跳过未知的末影箱物品", "name", s.name, "item", stored.Item, "error", err)
			continue
		}
		stack.PotionID = stored.Potion
		stack.Damage = stored.Damage
		stack.RepairCost = stored.RepairCost
		stack.CustomName = stored.CustomName
		stack.Enchantments = itemEnchantments(stored.Enchantments)
		applyStoredTrim(&stack, stored)
		applyStoredComponents(&stack, stored.Components)
		s.enderChest.Set(stored.Slot, sanitizeStoredStack(stack))
	}
	for _, stored := range record.Inventory {
		if stored.Slot < 0 || stored.Slot >= item.InventorySlots || stored.Count <= 0 {
			continue
		}
		stack, err := item.FromName(stored.Item, stored.Count)
		if err != nil {
			slog.Warn("跳过未知的持久化物品", "name", s.name, "item", stored.Item, "error", err)
			continue
		}
		stack.PotionID = stored.Potion
		stack.Damage = stored.Damage
		stack.RepairCost = stored.RepairCost
		stack.CustomName = stored.CustomName
		stack.Enchantments = itemEnchantments(stored.Enchantments)
		applyStoredTrim(&stack, stored)
		applyStoredComponents(&stack, stored.Components)
		s.inventory.Set(stored.Slot, sanitizeStoredStack(stack))
	}

	// 氧气上限受头部呼吸附魔影响；原版读取存档时经 setAirSupply 把值
	// clamp 到当前上限（没有呼吸附魔时 300）。
	maxAir := int32(airCapacityForHelmet(s.inventory.Get(item.SlotHead)))
	if air := s.air.Load(); air > maxAir {
		s.air.Store(maxAir)
	}
}

// sanitizeStoredStack 限制持久化物品的堆叠数量与耐久值；不可损坏物品的
// damage 会被清零（否则客户端会显示异常耐久并在下一次槽位同步时出错）。
func sanitizeStoredStack(stack item.Stack) item.Stack {
	stack.Count = min(stack.Count, stack.MaxStack())
	if maxDamage, ok := registry.MaxDamage(stack.ItemID); ok {
		stack.Damage = min(max(stack.Damage, 0), maxDamage)
	} else {
		stack.Damage = 0
	}
	if stack.RepairCost < 0 {
		stack.RepairCost = 0
	}
	if stack.PotionID < 0 || int(stack.PotionID) > registry.SyncEntryCount("minecraft:potion") {
		stack.PotionID = 0
	}
	return stack
}
