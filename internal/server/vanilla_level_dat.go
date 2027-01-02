//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"gmcs/internal/config"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 原版 level.dat / scoreboard.dat 兼容层。
//
// gmcs 的主存储仍是 level.json / command_state.json（避免破坏已有世界与
// 测试），同时在保存时把可表达的原版字段镜像进 gzip NBT 的 level.dat 与
// scoreboard.dat；当 JSON 不存在而原版文件存在时，从原版文件读取这些字段。
// 写入已有 level.dat 时保留未识别字段（例如 WorldGenSettings/DataPacks），
// 只覆盖 gmcs 管理的键，避免破坏原版世界启动所需的其余数据。
//
// 已知边界：玩家的 stats/advancements 仍保存在 players.json（未写入原版
// playerdata/<uuid>.dat）；level.dat 新建时只包含 gmcs 认识的最小键集合，
// 不伪造完整 WorldGenSettings；不是完整的原版存档双向转换器。

const vanillaDataVersion int32 = 4671 // Minecraft Java Edition 1.21.11

// vanillaDifficultyLocked 返回 level.dat 中 DifficultyLocked 对应的 0/1。
func boolToNBTByte(value bool) int8 {
	if value {
		return 1
	}
	return 0
}

func nbtBool(value any) (bool, bool) {
	switch v := value.(type) {
	case int8:
		return v != 0, true
	case byte:
		return v != 0, true
	default:
		return false, false
	}
}

func nbtString(value any) (string, bool) {
	text, ok := value.(string)
	return text, ok
}

func nbtCompound(value any) (mcnbt.Compound, bool) {
	switch v := value.(type) {
	case mcnbt.Compound:
		return v, true
	case map[string]any:
		return mcnbt.Compound(v), true
	default:
		return nil, false
	}
}

func nbtInt32Value(value any) (int32, bool) {
	switch v := value.(type) {
	case int32:
		return v, true
	case int16:
		return int32(v), true
	case int8:
		return int32(v), true
	case int:
		return int32(v), true
	default:
		return 0, false
	}
}

func nbtInt64Value(value any) (int64, bool) {
	switch v := value.(type) {
	case int64:
		return v, true
	case int32:
		return int64(v), true
	case int:
		return int64(v), true
	default:
		return 0, false
	}
}

func nbtFloat64Value(value any) (float64, bool) {
	switch v := value.(type) {
	case float64:
		return v, true
	case float32:
		return float64(v), true
	case int32:
		return float64(v), true
	case int64:
		return float64(v), true
	default:
		return 0, false
	}
}

func nbtList(value any) ([]any, bool) {
	list, ok := value.([]any)
	return list, ok
}

// nbtIntSlice 兼容解析原版 1.20+ 的 TagIntArray（[]int32）与旧版 TagList（[]any）。
func nbtIntSlice(value any) ([]int, bool) {
	switch v := value.(type) {
	case []int32:
		out := make([]int, len(v))
		for i, item := range v {
			out[i] = int(item)
		}
		return out, true
	case []any:
		out := make([]int, 0, len(v))
		for _, raw := range v {
			if item, ok := nbtInt32Value(raw); ok {
				out = append(out, int(item))
			}
		}
		return out, true
	default:
		return nil, false
	}
}

// vanillaLevelDatData 读取世界目录的 level.dat 并返回 Data 复合标签。
// 文件不存在返回 (nil, os.ErrNotExist)。
func readVanillaLevelDat(worldDir string) (mcnbt.Compound, error) {
	raw, err := readRegularFileBounded(filepath.Join(worldDir, "level.dat"), maxJSONBackupFileSize)
	if err != nil {
		return nil, err
	}
	root, err := mcnbt.Decode(raw)
	if err != nil {
		return nil, fmt.Errorf("解析 level.dat：%w", err)
	}
	data, ok := nbtCompound(root["Data"])
	if !ok {
		return nil, errors.New("level.dat 缺少 Data 复合标签")
	}
	return data, nil
}

// applyVanillaLevelDat 把原版 level.dat 的已知字段应用到服务器。
func (s *Server) applyVanillaLevelDat(data mcnbt.Compound) error {
	if gameTime, ok := nbtInt64Value(data["Time"]); ok && gameTime > 0 {
		s.worldAge.Store(gameTime)
	}
	if dayTime, ok := nbtInt64Value(data["DayTime"]); ok && dayTime > 0 && s.worldAge.Load() == 0 {
		s.worldAge.Store(dayTime)
	}
	s.weatherMu.Lock()
	if value, ok := nbtBool(data["raining"]); ok {
		s.weather.raining = value
	}
	if value, ok := nbtBool(data["thundering"]); ok {
		s.weather.thundering = value
	}
	if value, ok := nbtInt32Value(data["rainTime"]); ok && value >= 0 {
		s.weather.rainTicks = value
	}
	if value, ok := nbtInt32Value(data["thunderTime"]); ok && value >= 0 {
		s.weather.thunderTicks = value
	}
	if value, ok := nbtInt32Value(data["clearWeatherTime"]); ok && value >= 0 {
		s.weather.clearTicks = value
	}
	s.weather.rainLevel = boolLevel(s.weather.raining)
	s.weather.oRainLevel = s.weather.rainLevel
	s.weather.thunderLevel = boolLevel(s.weather.thundering)
	s.weather.oThunderLevel = s.weather.thunderLevel
	s.weatherMu.Unlock()
	s.rainingFlag.Store(s.weather.raining)

	if difficulty, ok := nbtInt32Value(data["Difficulty"]); ok && difficulty >= 0 && difficulty <= 3 {
		// 与 level.json 保持一致：配置中的 difficulty 在启动时强制生效。
		if _, hasConfigured := config.DifficultyID(s.config.Difficulty); !hasConfigured {
			s.difficulty.Store(uint32(difficulty))
		}
	}
	if locked, ok := nbtBool(data["DifficultyLocked"]); ok {
		if !s.config.DifficultyLocked {
			s.difficultyLockFlag.Store(locked)
		}
	}
	if rules, ok := nbtCompound(data["GameRules"]); ok && len(rules) > 0 {
		values := make(map[string]json.RawMessage, min(len(rules), len(gameRuleSpecs)))
		for name, raw := range rules {
			text, ok := nbtString(raw)
			if !ok {
				continue
			}
			if _, _, known := resolvePersistedGameRuleName(name); !known {
				continue
			}
			if text == "true" || text == "false" {
				values[name] = json.RawMessage(text)
			} else if parsed, err := strconv.ParseInt(text, 10, 32); err == nil {
				values[name] = json.RawMessage(strconv.FormatInt(parsed, 10))
			}
		}
		if err := s.rules.load(values); err != nil {
			return err
		}
	}
	if border, ok := nbtCompound(data["WorldBorder"]); ok {
		s.borderMu.Lock()
		if value, ok := nbtFloat64Value(border["CenterX"]); ok && finiteFloat(value) && math.Abs(value) <= maxStoredHorizontal {
			s.borderCenterX = value
		}
		if value, ok := nbtFloat64Value(border["CenterZ"]); ok && finiteFloat(value) && math.Abs(value) <= maxStoredHorizontal {
			s.borderCenterZ = value
		}
		if value, ok := nbtFloat64Value(border["Size"]); ok && finiteFloat(value) && value >= 0 && value <= 100_000_000 {
			s.borderHalfSize = value / 2
		}
		if value, ok := nbtFloat64Value(border["DamagePerBlock"]); ok && finiteFloat(value) && value >= 0 && value <= 1000 {
			s.borderDamageAmount = value
		}
		if value, ok := nbtFloat64Value(border["SafeZone"]); ok && finiteFloat(value) && value >= 0 && value <= maxStoredHorizontal {
			s.borderDamageBuffer = value
		}
		if value, ok := nbtInt32Value(border["WarningBlocks"]); ok && value >= 0 {
			s.borderWarningBlocks = value
		}
		if value, ok := nbtInt32Value(border["WarningTime"]); ok && value >= 0 {
			s.borderWarningTime = value
		}
		s.borderMu.Unlock()
	}
	if dragonFight, ok := nbtCompound(data["DragonFight"]); ok {
		s.dragonFightMu.Lock()
		if killed, ok := nbtBool(dragonFight["DragonKilled"]); ok {
			s.dragonKilled = killed
		}
		if prevKilled, ok := nbtBool(dragonFight["PreviouslyKilled"]); ok {
			s.dragonPreviouslyKilled = prevKilled
		}
		if gateways, ok := nbtIntSlice(dragonFight["Gateways"]); ok {
			if len(gateways) > 256 {
				gateways = gateways[:256]
			}
			s.dragonGateways = gateways
		}
		s.dragonFightMu.Unlock()
	}
	s.applyVanillaCustomBossEvents(data)
	return nil
}

// mirrorVanillaLevelDat 把服务器状态写入 level.dat，保留已有 Data 中未识别
// 的原版字段。
func (s *Server) mirrorVanillaLevelDat(state levelState) error {
	if s.config.WorldDir == "" {
		return nil
	}
	var data mcnbt.Compound
	existing, err := readVanillaLevelDat(s.config.WorldDir)
	switch {
	case err == nil:
		data = existing
	case errors.Is(err, os.ErrNotExist):
		data = mcnbt.Compound{
			"LevelName":     "world",
			"hardcore":      int8(0),
			"initialized":   int8(1),
			"allowCommands": int8(0),
		}
	default:
		return err
	}
	data["DataVersion"] = vanillaDataVersion
	data["WorldGenSettings"] = mergeVanillaWorldGenSettings(data["WorldGenSettings"], s.config.WorldSeed)
	if _, ok := data["LevelName"].(string); !ok || data["LevelName"] == "" {
		data["LevelName"] = "world"
	}
	if mode, ok := config.GameModeID(s.config.GameMode); ok {
		data["GameType"] = int32(mode)
	} else if _, exists := data["GameType"]; !exists {
		data["GameType"] = int32(config.GameModeSurvival)
	}
	data["Time"] = state.WorldAge
	data["DayTime"] = state.WorldAge % 24000
	if state.WorldAge >= 0 {
		data["DayTime"] = state.WorldAge
	}
	data["Difficulty"] = int8(s.difficultyID())
	data["DifficultyLocked"] = int8(boolToNBTByte(s.difficultyLocked()))
	data["raining"] = int8(boolToNBTByte(state.Raining))
	data["thundering"] = int8(boolToNBTByte(state.Thundering))
	data["rainTime"] = state.RainTicks
	data["thunderTime"] = state.ThunderTicks
	data["clearWeatherTime"] = state.ClearTicks

	var gameRules mcnbt.Compound
	if len(state.GameRules) > 0 {
		gameRules = make(mcnbt.Compound, len(state.GameRules))
		for name, raw := range state.GameRules {
			trimmed := bytes.TrimSpace(raw)
			if len(trimmed) >= 2 && trimmed[0] == '"' && trimmed[len(trimmed)-1] == '"' {
				inner := trimmed[1 : len(trimmed)-1]
				if r1509IsSimpleJSONStringBytes(inner) {
					gameRules[name] = string(inner)
					continue
				}
				var decoded string
				if json.Unmarshal(trimmed, &decoded) == nil {
					gameRules[name] = decoded
					continue
				}
			}
			gameRules[name] = string(trimmed)
		}
		data["GameRules"] = gameRules
	}

	s.borderMu.RLock()
	borderCenterX, borderCenterZ, borderHalf := s.borderCenterX, s.borderCenterZ, s.borderHalfSize
	borderTargetHalf, borderTicksLeft := s.borderTargetHalf, s.borderTicksLeft
	borderDamageAmount, borderDamageBuffer := s.borderDamageAmount, s.borderDamageBuffer
	borderWarningBlocks, borderWarningTime := s.borderWarningBlocks, s.borderWarningTime
	s.borderMu.RUnlock()
	borderLerpTarget := borderHalf * 2
	if borderTargetHalf > 0 {
		borderLerpTarget = borderTargetHalf * 2
	}
	border := make(mcnbt.Compound, 9)
	border["CenterX"] = borderCenterX
	border["CenterZ"] = borderCenterZ
	border["Size"] = borderHalf * 2
	border["DamagePerBlock"] = borderDamageAmount
	border["SafeZone"] = borderDamageBuffer
	border["WarningBlocks"] = borderWarningBlocks
	border["WarningTime"] = borderWarningTime
	border["SizeLerpTarget"] = borderLerpTarget
	border["SizeLerpTime"] = int64(borderTicksLeft)
	data["WorldBorder"] = border
	if state.DragonFight != nil {
		dragonFight, ok := nbtCompound(data["DragonFight"])
		if !ok {
			dragonFight = make(mcnbt.Compound, 3)
		}
		dragonFight["DragonKilled"] = int8(boolToNBTByte(state.DragonFight.DragonKilled))
		dragonFight["PreviouslyKilled"] = int8(boolToNBTByte(state.DragonFight.PreviouslyKilled))
		gateways := make([]int32, len(state.DragonFight.Gateways))
		for i, gw := range state.DragonFight.Gateways {
			gateways[i] = int32(gw)
		}
		dragonFight["Gateways"] = gateways
		data["DragonFight"] = dragonFight
	}
	for _, spawn := range state.Spawns {
		if spawn.Dimension == world.DimensionOverworld.Name() && finiteFloat(spawn.X) && finiteFloat(spawn.Y) && finiteFloat(spawn.Z) {
			data["SpawnX"] = int32(spawn.X)
			data["SpawnY"] = int32(spawn.Y)
			data["SpawnZ"] = int32(spawn.Z)
		}
	}
	if bossEvents := s.buildVanillaCustomBossEvents(); len(bossEvents) > 0 {
		data["CustomBossEvents"] = bossEvents
	} else {
		delete(data, "CustomBossEvents")
	}
	root := mcnbt.Compound{"Data": data}
	raw, err := mcnbt.Encode(root)
	if err != nil {
		return err
	}
	path := filepath.Join(s.config.WorldDir, "level.dat")
	if err := writeAtomicFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", path, err)
	}
	return nil
}

type vanillaWorldGenDimDefault struct {
	key       string
	dimType   string
	settings  string
	biomeType string
	preset    string
}

var vanillaWorldGenDefaults = [...]vanillaWorldGenDimDefault{
	{"minecraft:overworld", "minecraft:overworld", "minecraft:overworld", "minecraft:multi_noise", "minecraft:overworld"},
	{"minecraft:the_nether", "minecraft:the_nether", "minecraft:nether", "minecraft:multi_noise", "minecraft:nether"},
	{"minecraft:the_end", "minecraft:the_end", "minecraft:end", "minecraft:the_end", ""},
}

// mergeVanillaWorldGenSettings 生成完整的原版 WorldGenSettings 复合标签：
// 保留已有 Data 中未识别字段，补齐三个维度及 noise generator 的必填字段。
func mergeVanillaWorldGenSettings(existing any, seed int64) mcnbt.Compound {
	old, hasOld := nbtCompound(existing)
	outCap := 4
	if hasOld {
		outCap = len(old) + 4
	}
	out := make(mcnbt.Compound, outCap)
	if hasOld {
		for key, value := range old {
			out[key] = value
		}
	}
	out["seed"] = seed
	if _, ok := nbtBool(out["bonus_chest"]); !ok {
		out["bonus_chest"] = int8(0)
	}
	if _, ok := nbtBool(out["generate_features"]); !ok {
		out["generate_features"] = int8(1)
	}
	existingDims, _ := nbtCompound(out["dimensions"])
	dims := make(mcnbt.Compound, len(existingDims)+len(vanillaWorldGenDefaults))
	for key, value := range existingDims {
		dims[key] = value
	}
	for _, def := range vanillaWorldGenDefaults {
		oldDim, hasOldDim := nbtCompound(dims[def.key])
		dim := make(mcnbt.Compound, max(2, len(oldDim)+2))
		if hasOldDim {
			for key, value := range oldDim {
				dim[key] = value
			}
		}
		if _, ok := dim["type"]; !ok {
			dim["type"] = def.dimType
		}
		oldGen, hasOldGen := nbtCompound(dim["generator"])
		gen := make(mcnbt.Compound, max(4, len(oldGen)+4))
		if hasOldGen {
			for key, value := range oldGen {
				gen[key] = value
			}
		}
		if _, ok := gen["type"]; !ok {
			gen["type"] = "minecraft:noise"
		}
		if _, ok := gen["settings"]; !ok {
			gen["settings"] = def.settings
		}
		if _, ok := gen["seed"]; !ok {
			gen["seed"] = seed
		}
		oldBio, hasOldBio := nbtCompound(gen["biome_source"])
		bio := make(mcnbt.Compound, max(2, len(oldBio)+2))
		if hasOldBio {
			for key, value := range oldBio {
				bio[key] = value
			}
		}
		if _, ok := bio["type"]; !ok {
			bio["type"] = def.biomeType
		}
		if def.preset != "" {
			if _, ok := bio["preset"]; !ok {
				bio["preset"] = def.preset
			}
		} else if _, ok := bio["seed"]; !ok {
			bio["seed"] = seed
		}
		gen["biome_source"] = bio
		dim["generator"] = gen
		dims[def.key] = dim
	}
	out["dimensions"] = dims
	return out
}

// vanillaWorldGenSettingsSeed 读取 level.dat 中 WorldGenSettings.seed。
func vanillaWorldGenSettingsSeed(data mcnbt.Compound) (int64, bool) {
	settings, ok := nbtCompound(data["WorldGenSettings"])
	if !ok {
		return 0, false
	}
	return nbtInt64Value(settings["seed"])
}

// readVanillaWorldSeed 从原版 level.dat 读取世界种子，供 level.json 缺失时
// 与配置种子对拍，避免静默在旧世界上换种生成区块。
func readVanillaWorldSeed(worldDir string) (int64, bool, error) {
	data, err := readVanillaLevelDat(worldDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, err
	}
	seed, ok := vanillaWorldGenSettingsSeed(data)
	return seed, ok, nil
}

// scoreboard.dat 兼容层 ----------------------------------------------------

type scoreboardTextComponent struct {
	Text string `json:"text"`
}

func r1509IsSimpleJSONStringBytes(b []byte) bool {
	for _, c := range b {
		if c < 0x20 || c == '"' || c == '\\' {
			return false
		}
	}
	return true
}

func r1509IsSimpleJSONString(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c < 0x20 || c == '"' || c == '\\' || c == '<' || c == '>' || c == '&' {
			return false
		}
	}
	return true
}

// scoreboardDisplayJSON 把 gmcs 的显示名转成原版组件 JSON 字符串。
func scoreboardDisplayJSON(text string) string {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) > 0 && (trimmed[0] == '{' || trimmed[0] == '[') {
		if json.Valid([]byte(trimmed)) {
			return trimmed
		}
	}
	if r1509IsSimpleJSONString(text) {
		var buf strings.Builder
		buf.Grow(len(text) + 11)
		buf.WriteString(`{"text":"`)
		buf.WriteString(text)
		buf.WriteString(`"}`)
		return buf.String()
	}
	raw, _ := json.Marshal(scoreboardTextComponent{Text: text})
	return string(raw)
}

// scoreboardDisplayFromJSON 尝试把单 text 文本组件降回纯文本；带样式或
// 多段组件保留 JSON 字符串，供网络编码继续按 JSON 解析。
func scoreboardDisplayFromJSON(text string) string {
	trimmed := strings.TrimSpace(text)
	if len(trimmed) == 0 || trimmed[0] != '{' || !strings.Contains(trimmed, `"text"`) {
		return text
	}
	// Fast path for the common {"text":"..."} form without allocating a map.
	if trimmed[len(trimmed)-1] == '}' {
		inner := strings.TrimSpace(trimmed[1 : len(trimmed)-1])
		if strings.HasPrefix(inner, `"text"`) {
			afterKey := strings.TrimSpace(inner[len(`"text"`):])
			if strings.HasPrefix(afterKey, ":") {
				valRaw := strings.TrimSpace(afterKey[1:])
				if len(valRaw) >= 2 && valRaw[0] == '"' && valRaw[len(valRaw)-1] == '"' {
					unquoted := valRaw[1 : len(valRaw)-1]
					if r1509IsSimpleJSONString(unquoted) {
						return unquoted
					}
					var plain string
					if err := json.Unmarshal([]byte(valRaw), &plain); err == nil {
						return plain
					}
				}
			}
		}
	}
	var object map[string]any
	if err := json.Unmarshal([]byte(trimmed), &object); err != nil {
		return text
	}
	if len(object) == 1 {
		if plain, ok := object["text"].(string); ok {
			return plain
		}
	}
	return text
}

// teamVisibilityName / collisionRuleName 把内部字节还原为原版枚举名。
func teamVisibilityName(value byte) string {
	switch value {
	case 1:
		return "never"
	case 2:
		return "hideForOtherTeams"
	case 3:
		return "hideForOwnTeam"
	default:
		return "always"
	}
}

func teamCollisionName(value byte) string {
	switch value {
	case 1:
		return "never"
	case 2:
		return "pushOtherTeams"
	case 3:
		return "pushOwnTeam"
	default:
		return "always"
	}
}

var r1509ScoreboardSlotKeys = [...]string{
	"slot_0", "slot_1", "slot_2", "slot_3", "slot_4",
	"slot_5", "slot_6", "slot_7", "slot_8", "slot_9",
	"slot_10", "slot_11", "slot_12", "slot_13", "slot_14",
	"slot_15", "slot_16", "slot_17", "slot_18",
}

// buildVanillaScoreboardData 从当前内存状态构造 scoreboard.dat 的 Data。
func (s *Server) buildVanillaScoreboardData() mcnbt.Compound {
	data := mcnbt.Compound{"DataVersion": vanillaDataVersion}
	s.scoreboardMu.Lock()
	objectives := make([]any, 0, len(s.objectives))
	playersList := make([]any, 0, len(s.scores))
	totalScores := 0
	names := make([]string, 0, len(s.objectives))
	for name := range s.objectives {
		names = append(names, name)
	}
	slices.Sort(names)
	for _, name := range names {
		objective := s.objectives[name]
		if objective == nil {
			continue
		}
		render := "integer"
		if objective.renderType == 1 {
			render = "hearts"
		}
		objectives = append(objectives, mcnbt.Compound{
			"Name":         objective.name,
			"CriteriaName": objective.criteria,
			"DisplayName":  scoreboardDisplayJSON(objective.display),
			"RenderType":   render,
		})
	}
	scoreOwners := make([]string, 0, len(s.scores))
	for objective := range s.scores {
		scoreOwners = append(scoreOwners, objective)
	}
	slices.Sort(scoreOwners)
	for _, objective := range scoreOwners {
		entries := s.scores[objective]
		owners := make([]string, 0, len(entries))
		for owner := range entries {
			owners = append(owners, owner)
		}
		slices.Sort(owners)
		for _, owner := range owners {
			playersList = append(playersList, mcnbt.Compound{
				"Name":      owner,
				"Objective": objective,
				"Score":     entries[owner],
			})
			totalScores++
		}
	}
	teams := make([]any, 0, len(s.teams))
	teamNames := make([]string, 0, len(s.teams))
	for name := range s.teams {
		teamNames = append(teamNames, name)
	}
	slices.Sort(teamNames)
	for _, name := range teamNames {
		team := s.teams[name]
		if team == nil {
			continue
		}
		players := make([]string, 0, len(team.members))
		for member := range team.members {
			players = append(players, member)
		}
		slices.Sort(players)
		teams = append(teams, mcnbt.Compound{
			"Name":                   team.name,
			"DisplayName":            scoreboardDisplayJSON(team.display),
			"Color":                  team.color,
			"FriendlyFire":           int8(boolToNBTByte(team.options&protocol.TeamOptionFriendlyFire != 0)),
			"SeeFriendlyInvisibles":  int8(boolToNBTByte(team.options&protocol.TeamOptionSeeFriendlyInvisibles != 0)),
			"NameTagVisibility":      teamVisibilityName(team.nametagVisibility),
			"DeathMessageVisibility": teamVisibilityName(team.deathMessageVisibility),
			"CollisionRule":          teamCollisionName(team.collisionRule),
			"Prefix":                 scoreboardDisplayJSON(team.prefix),
			"Suffix":                 scoreboardDisplayJSON(team.suffix),
			"Players":                players,
		})
	}
	displaySlots := make(mcnbt.Compound, len(s.scoreboardDisplay))
	for slot, objective := range s.scoreboardDisplay {
		if objective == "" {
			continue
		}
		id, ok := scoreboardSlotID(slot)
		if !ok {
			continue
		}
		var key string
		if id >= 0 && int(id) < len(r1509ScoreboardSlotKeys) {
			key = r1509ScoreboardSlotKeys[id]
		} else {
			key = "slot_" + strconv.FormatInt(int64(id), 10)
		}
		displaySlots[key] = objective
	}
	s.scoreboardMu.Unlock()
	if len(objectives) > 0 {
		data["Objectives"] = objectives
	}
	if totalScores > 0 {
		data["Players"] = playersList
	}
	if len(teams) > 0 {
		data["Teams"] = teams
	}
	if len(displaySlots) > 0 {
		data["DisplaySlots"] = displaySlots
	}
	return data
}

// saveVanillaScoreboardDat 原子写入 scoreboard.dat。
func (s *Server) saveVanillaScoreboardDat() error {
	if s.config.WorldDir == "" {
		return nil
	}
	data := s.buildVanillaScoreboardData()
	if _, ok := data["Objectives"]; !ok {
		if _, ok := data["Players"]; !ok {
			if _, ok := data["Teams"]; !ok {
				if _, ok := data["DisplaySlots"]; !ok {
					if err := os.Remove(filepath.Join(s.config.WorldDir, "scoreboard.dat")); err != nil && !errors.Is(err, os.ErrNotExist) {
						return err
					}
					return nil
				}
			}
		}
	}
	raw, err := mcnbt.Encode(mcnbt.Compound{"Data": data})
	if err != nil {
		return err
	}
	path := filepath.Join(s.config.WorldDir, "scoreboard.dat")
	if err := writeAtomicFile(path, raw, 0o644); err != nil {
		return fmt.Errorf("写入 %s：%w", path, err)
	}
	return nil
}

// loadVanillaScoreboardDat 从 scoreboard.dat 读取目标/分数/队伍/显示槽并
// 合并到当前服务器状态（仅在 command_state.json 缺失时调用）。未知字段
// 与非法条目被忽略。
func (s *Server) loadVanillaScoreboardDat() error {
	raw, err := readRegularFileBounded(filepath.Join(s.config.WorldDir, "scoreboard.dat"), maxJSONBackupFileSize)
	if err != nil {
		return err
	}
	root, err := mcnbt.Decode(raw)
	if err != nil {
		return fmt.Errorf("解析 scoreboard.dat：%w", err)
	}
	data, ok := nbtCompound(root["Data"])
	if !ok {
		return errors.New("scoreboard.dat 缺少 Data 复合标签")
	}
	s.scoreboardMu.Lock()
	defer s.scoreboardMu.Unlock()
	if s.objectives == nil {
		s.objectives = make(map[string]*scoreboardObjective)
	}
	if s.scores == nil {
		s.scores = make(map[string]map[string]int32)
	}
	if s.teams == nil {
		s.teams = make(map[string]*scoreboardTeam)
	}
	if s.scoreboardDisplay == nil {
		s.scoreboardDisplay = make(map[string]string)
	}
	const (
		maxVanillaScoreboardObjectives  = 4096
		maxVanillaScoreboardScores      = 65536
		maxVanillaScoreboardTeams       = 4096
		maxVanillaScoreboardTeamMembers = 4096
	)
	if list, ok := nbtList(data["Objectives"]); ok {
		for _, entry := range list {
			if len(s.objectives) >= maxVanillaScoreboardObjectives {
				break
			}
			compound, ok := nbtCompound(entry)
			if !ok {
				continue
			}
			name, _ := nbtString(compound["Name"])
			if name == "" {
				continue
			}
			criteria, _ := nbtString(compound["CriteriaName"])
			display, _ := nbtString(compound["DisplayName"])
			if display != "" {
				display = scoreboardDisplayFromJSON(display)
			}
			if display == "" {
				display = name
			}
			renderType := int32(0)
			switch value := compound["RenderType"].(type) {
			case string:
				if r1102EqualFoldASCII(value, "hearts") {
					renderType = 1
				}
			case int32:
				renderType = value
			}
			s.objectives[name] = &scoreboardObjective{
				name: name, criteria: criteria, display: display, renderType: renderType,
			}
		}
	}
	if list, ok := nbtList(data["Players"]); ok {
		loadedScores := 0
		for _, entry := range list {
			if loadedScores >= maxVanillaScoreboardScores {
				break
			}
			compound, ok := nbtCompound(entry)
			if !ok {
				continue
			}
			owner, _ := nbtString(compound["Name"])
			objective, _ := nbtString(compound["Objective"])
			if owner == "" || objective == "" {
				continue
			}
			score, ok := nbtInt32Value(compound["Score"])
			if !ok {
				continue
			}
			if s.scores[objective] == nil {
				s.scores[objective] = make(map[string]int32)
			}
			s.scores[objective][owner] = score
			loadedScores++
		}
	}
	if list, ok := nbtList(data["Teams"]); ok {
		for _, entry := range list {
			if len(s.teams) >= maxVanillaScoreboardTeams {
				break
			}
			compound, ok := nbtCompound(entry)
			if !ok {
				continue
			}
			name, _ := nbtString(compound["Name"])
			if name == "" {
				continue
			}
			team := newScoreboardTeam(name)
			if display, ok := nbtString(compound["DisplayName"]); ok && display != "" {
				team.display = scoreboardDisplayFromJSON(display)
			}
			if prefix, ok := nbtString(compound["Prefix"]); ok {
				team.prefix = scoreboardDisplayFromJSON(prefix)
			}
			if suffix, ok := nbtString(compound["Suffix"]); ok {
				team.suffix = scoreboardDisplayFromJSON(suffix)
			}
			if color, ok := nbtInt32Value(compound["Color"]); ok {
				team.color = color
			}
			team.options = 0
			if friendly, ok := nbtBool(compound["FriendlyFire"]); ok && friendly {
				team.options |= protocol.TeamOptionFriendlyFire
			}
			if see, ok := nbtBool(compound["SeeFriendlyInvisibles"]); ok && see {
				team.options |= protocol.TeamOptionSeeFriendlyInvisibles
			}
			if visibility, ok := nbtString(compound["NameTagVisibility"]); ok {
				if id, ok := teamVisibilityID(visibility); ok {
					team.nametagVisibility = id
				}
			}
			if visibility, ok := nbtString(compound["DeathMessageVisibility"]); ok {
				if id, ok := teamVisibilityID(visibility); ok {
					team.deathMessageVisibility = id
				}
			}
			if rule, ok := nbtString(compound["CollisionRule"]); ok {
				if id, ok := teamCollisionID(rule); ok {
					team.collisionRule = id
				}
			}
			if members, ok := nbtList(compound["Players"]); ok && len(members) > 0 {
				team.members = make(map[string]struct{}, len(members))
				for _, member := range members {
					if len(team.members) >= maxVanillaScoreboardTeamMembers {
						break
					}
					if name, ok := member.(string); ok && name != "" {
						team.members[name] = struct{}{}
					}
				}
			}
			s.teams[name] = team
		}
	}
	if slots, ok := nbtCompound(data["DisplaySlots"]); ok {
		for key, value := range slots {
			if !strings.HasPrefix(key, "slot_") {
				continue
			}
			id, err := strconv.ParseInt(key[5:], 10, 32)
			if err != nil || id < 0 || id > protocol.ScoreboardSlotTeamWhite {
				continue
			}
			objective, ok := nbtString(value)
			if !ok || objective == "" {
				continue
			}
			s.scoreboardDisplay[scoreboardDisplaySlotKey(int32(id))] = objective
		}
	}
	return nil
}

// CustomBossEvents 兼容层（level.dat -> Data.CustomBossEvents）------------

func bossBarColorName(color int32) string {
	switch color {
	case protocol.BossBarColorPink:
		return "pink"
	case protocol.BossBarColorBlue:
		return "blue"
	case protocol.BossBarColorRed:
		return "red"
	case protocol.BossBarColorGreen:
		return "green"
	case protocol.BossBarColorYellow:
		return "yellow"
	case protocol.BossBarColorPurple:
		return "purple"
	default:
		return "white"
	}
}

func bossBarOverlayName(overlay int32) string {
	switch overlay {
	case protocol.BossBarOverlayNotched6:
		return "notched_6"
	case protocol.BossBarOverlayNotched10:
		return "notched_10"
	case protocol.BossBarOverlayNotched12:
		return "notched_12"
	case protocol.BossBarOverlayNotched20:
		return "notched_20"
	default:
		return "progress"
	}
}

func int32ArrayToUUID(values []int32) ([16]byte, bool) {
	if len(values) != 4 {
		return [16]byte{}, false
	}
	var out [16]byte
	binary.BigEndian.PutUint32(out[0:4], uint32(values[0]))
	binary.BigEndian.PutUint32(out[4:8], uint32(values[1]))
	binary.BigEndian.PutUint32(out[8:12], uint32(values[2]))
	binary.BigEndian.PutUint32(out[12:16], uint32(values[3]))
	return out, true
}

func bossBarTitleToNBTValue(titleNBT []byte, fallback string) any {
	if len(titleNBT) > 0 && titleNBT[0] == mcnbt.TagCompound {
		if comp, err := mcnbt.DecodeNetwork(titleNBT); err == nil && comp != nil {
			return comp
		}
	}
	if len(titleNBT) >= 3 && titleNBT[0] == mcnbt.TagString {
		size := int(binary.BigEndian.Uint16(titleNBT[1:3]))
		if 3+size == len(titleNBT) {
			return string(titleNBT[3:])
		}
	}
	return fallback
}

func bossBarTitleFromNBTValue(raw any, fallback string) ([]byte, error) {
	if comp, ok := nbtCompound(raw); ok && len(comp) > 0 {
		return mcnbt.EncodeNetwork(comp)
	}
	if text, ok := nbtString(raw); ok && strings.TrimSpace(text) != "" {
		return encodeBossBarTitle(text)
	}
	return encodeBossBarTitle(fallback)
}

// buildVanillaCustomBossEvents 把当前自定义 Boss 条序列化为原版 level.dat 的
// Data.CustomBossEvents 复合标签。
func (s *Server) buildVanillaCustomBossEvents() mcnbt.Compound {
	s.customBossMu.Lock()
	defer s.customBossMu.Unlock()
	if len(s.customBossBars) == 0 {
		return nil
	}
	ids := make([]string, 0, len(s.customBossBars))
	for id := range s.customBossBars {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	events := make(mcnbt.Compound, len(ids))
	for _, id := range ids {
		bar := s.customBossBars[id]
		if bar == nil {
			continue
		}
		entry := mcnbt.Compound{
			"Name":           bossBarTitleToNBTValue(bar.titleNBT, id),
			"Value":          bar.value,
			"Max":            bar.max,
			"Color":          bossBarColorName(bar.color),
			"Overlay":        bossBarOverlayName(bar.overlay),
			"Visible":        int8(boolToNBTByte(bar.visible)),
			"CreateWorldFog": int8(0),
			"DarkenScreen":   int8(0),
			"PlayBossMusic":  int8(0),
		}
		if len(bar.players) > 0 {
			uuids := make([][16]byte, 0, len(bar.players))
			for u := range bar.players {
				uuids = append(uuids, u)
			}
			slices.SortFunc(uuids, func(a, b [16]byte) int {
				return bytes.Compare(a[:], b[:])
			})
			players := make([]any, 0, len(uuids))
			for _, u := range uuids {
				players = append(players, uuidToInt32Array(u))
			}
			entry["Players"] = players
		}
		events[id] = entry
	}
	return events
}

// applyVanillaCustomBossEvents 从 level.dat 的 Data.CustomBossEvents 恢复自定义 Boss 条。
func (s *Server) applyVanillaCustomBossEvents(data mcnbt.Compound) {
	events, ok := nbtCompound(data["CustomBossEvents"])
	if !ok || len(events) == 0 {
		return
	}
	ids := make([]string, 0, len(events))
	for id := range events {
		ids = append(ids, id)
	}
	slices.Sort(ids)

	const (
		maxVanillaCustomBossBars    = 256
		maxVanillaCustomBossPlayers = 4096
	)
	if len(ids) > maxVanillaCustomBossBars {
		ids = ids[:maxVanillaCustomBossBars]
	}
	s.customBossMu.Lock()
	defer s.customBossMu.Unlock()
	if s.customBossBars == nil {
		s.customBossBars = make(map[string]*customBossBar, len(ids))
	}
	for _, rawID := range ids {
		id := normalizeBossBarID(rawID)
		if id == "" {
			continue
		}
		if _, exists := s.customBossBars[id]; !exists && len(s.customBossBars) >= maxVanillaCustomBossBars {
			break
		}
		entry, ok := nbtCompound(events[rawID])
		if !ok {
			continue
		}
		titleNBT, err := bossBarTitleFromNBTValue(entry["Name"], id)
		if err != nil {
			continue
		}
		maxValue := int32(100)
		if v, ok := nbtInt32Value(entry["Max"]); ok && v >= 1 {
			maxValue = v
		}
		value := int32(0)
		if v, ok := nbtInt32Value(entry["Value"]); ok && v >= 0 {
			value = min(v, maxValue)
		}
		color := int32(protocol.BossBarColorWhite)
		if colorName, ok := nbtString(entry["Color"]); ok {
			if parsed, ok := parseBossBarColor(colorName); ok {
				color = parsed
			}
		}
		overlay := int32(protocol.BossBarOverlayProgress)
		if overlayName, ok := nbtString(entry["Overlay"]); ok {
			if parsed, ok := parseBossBarOverlay(overlayName); ok {
				overlay = parsed
			}
		}
		visible := true
		if v, ok := nbtBool(entry["Visible"]); ok {
			visible = v
		}
		var players map[[16]byte]string
		if rawPlayers, ok := nbtList(entry["Players"]); ok {
			playersCap := len(rawPlayers)
			if playersCap > maxVanillaCustomBossPlayers {
				playersCap = maxVanillaCustomBossPlayers
			}
			players = make(map[[16]byte]string, playersCap)
			for _, item := range rawPlayers {
				if len(players) >= maxVanillaCustomBossPlayers {
					break
				}
				switch v := item.(type) {
				case []int32:
					if u, ok := int32ArrayToUUID(v); ok {
						players[u] = vanillaPlayerDatUUIDString(u)
					}
				case []any:
					if ints, ok := nbtIntSlice(v); ok && len(ints) == 4 {
						arr := [4]int32{int32(ints[0]), int32(ints[1]), int32(ints[2]), int32(ints[3])}
						if u, ok := int32ArrayToUUID(arr[:]); ok {
							players[u] = vanillaPlayerDatUUIDString(u)
						}
					}
				}
			}
		} else {
			players = make(map[[16]byte]string)
		}
		s.customBossBars[id] = &customBossBar{
			id:       id,
			protoID:  s.customBossSeq.Add(-1),
			uuid:     newBossBarUUID(),
			titleNBT: titleNBT,
			title:    string(titleNBT),
			value:    value,
			max:      maxValue,
			color:    color,
			overlay:  overlay,
			visible:  visible,
			players:  players,
		}
	}
}

// loadVanillaCustomBossEventsFromLevelDat 在 command_state.json 缺失时从 level.dat
// 补载 CustomBossEvents（若内存中尚未加载任何自定义 Boss 条）。
func (s *Server) loadVanillaCustomBossEventsFromLevelDat() error {
	if s.config.WorldDir == "" {
		return nil
	}
	s.customBossMu.Lock()
	alreadyLoaded := len(s.customBossBars) > 0
	s.customBossMu.Unlock()
	if alreadyLoaded {
		return nil
	}
	data, err := readVanillaLevelDat(s.config.WorldDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	s.applyVanillaCustomBossEvents(data)
	return nil
}

// r1102EqualFoldASCII compares s against a known lowercase ASCII literal
// case-insensitively without allocating or invoking Unicode case tables.
func r1102EqualFoldASCII(s, lower string) bool {
	if len(s) != len(lower) {
		return false
	}
	for i := 0; i < len(lower); i++ {
		c := s[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if c != lower[i] {
			return false
		}
	}
	return true
}

// r1102HasSuffixFoldASCII reports whether s ends with a known lowercase ASCII
// suffix, comparing case-insensitively without allocating.
func r1102HasSuffixFoldASCII(s, lowerSuffix string) bool {
	if len(s) < len(lowerSuffix) {
		return false
	}
	return r1102EqualFoldASCII(s[len(s)-len(lowerSuffix):], lowerSuffix)
}

// r1102ToLowerASCII returns s unchanged if already lowercase ASCII, lowercases
// pure-ASCII strings with a single allocation, and falls back to strings.ToLower
// only if a non-ASCII byte is present.
func r1102ToLowerASCII(s string) string {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c >= 0x80 {
			return strings.ToLower(s)
		}
		if c >= 'A' && c <= 'Z' {
			b := []byte(s)
			b[i] = c + ('a' - 'A')
			for j := i + 1; j < len(b); j++ {
				cj := b[j]
				if cj >= 0x80 {
					return strings.ToLower(s)
				}
				if cj >= 'A' && cj <= 'Z' {
					b[j] = cj + ('a' - 'A')
				}
			}
			return string(b)
		}
	}
	return s
}

// r1102AppendHex6Upper appends v (masked to 24-bit RGB) as 6 uppercase hex digits.
func r1102AppendHex6Upper(dst []byte, v int32) []byte {
	const hexDigits = "0123456789ABCDEF"
	u := uint32(v)
	return append(dst,
		hexDigits[(u>>20)&0xF],
		hexDigits[(u>>16)&0xF],
		hexDigits[(u>>12)&0xF],
		hexDigits[(u>>8)&0xF],
		hexDigits[(u>>4)&0xF],
		hexDigits[u&0xF],
	)
}
