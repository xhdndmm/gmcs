//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestVanillaLevelDatRoundTrip 验证 level.json 写入时同步镜像原版 level.dat，
// 以及 level.json 缺失时从 level.dat 恢复时间/天气/难度/锁定/规则/边界，
// 并保留原版文件里 gmcs 不识别的字段。
func TestVanillaLevelDatRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	cfg.Difficulty = ""
	cfg.DifficultyLocked = false

	// 预置一个带未知原版字段的 level.dat，验证保存时保留。
	existing, err := mcnbt.Encode(mcnbt.Compound{"Data": mcnbt.Compound{
		"LevelName":        "myworld",
		"DataVersion":      int32(4000),
		"WorldGenSettings": mcnbt.Compound{"seed": int64(1234)},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "level.dat"), existing, 0o644); err != nil {
		t.Fatal(err)
	}

	saved := &Server{config: cfg}
	saved.rules.reset()
	saved.worldAge.Store(98765)
	saved.weatherMu.Lock()
	saved.weather.raining = true
	saved.weather.thundering = true
	saved.weather.rainTicks = 4321
	saved.weather.thunderTicks = 8765
	saved.weather.clearTicks = 99
	saved.weatherMu.Unlock()
	saved.difficulty.Store(uint32(config.DifficultyHard))
	saved.difficultyLockFlag.Store(true)
	saved.borderMu.Lock()
	saved.borderCenterX, saved.borderCenterZ, saved.borderHalfSize = 10, -20, 300
	saved.borderDamageAmount, saved.borderDamageBuffer = 0.2, 5
	saved.borderWarningBlocks, saved.borderWarningTime = 299, 15
	saved.borderMu.Unlock()
	if err := saved.rules.set("minecraft:advance_time", "false"); err != nil {
		t.Fatal(err)
	}
	if err := saved.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState: %v", err)
	}
	data, err := readVanillaLevelDat(dir)
	if err != nil {
		t.Fatalf("读取镜像 level.dat: %v", err)
	}
	if data["DataVersion"] != vanillaDataVersion || data["LevelName"] != "myworld" {
		t.Fatalf("DataVersion/LevelName = %v/%v", data["DataVersion"], data["LevelName"])
	}
	if _, ok := data["WorldGenSettings"]; !ok {
		t.Fatal("保存覆盖时丢失了未知原版字段 WorldGenSettings")
	}
	if data["Time"] != int64(98765) || data["Difficulty"] != int8(3) || data["DifficultyLocked"] != int8(1) {
		t.Fatalf("level.dat 字段 = Time %v Difficulty %v Locked %v", data["Time"], data["Difficulty"], data["DifficultyLocked"])
	}
	rules, ok := data["GameRules"].(mcnbt.Compound)
	if !ok || rules["minecraft:advance_time"] != "false" {
		t.Fatalf("GameRules = %v", data["GameRules"])
	}
	border, ok := data["WorldBorder"].(mcnbt.Compound)
	if !ok || border["Size"] != float64(600) || border["WarningBlocks"] != int32(299) {
		t.Fatalf("WorldBorder = %v", data["WorldBorder"])
	}

	// 删除 level.json，仅凭原版 level.dat 恢复。
	if err := os.Remove(filepath.Join(dir, levelFileName)); err != nil {
		t.Fatal(err)
	}
	loaded := &Server{config: cfg}
	loaded.rules.reset()
	if err := loaded.loadLevelState(); err != nil {
		t.Fatalf("loadLevelState(level.dat): %v", err)
	}
	if loaded.worldAge.Load() != 98765 {
		t.Fatalf("恢复时间 = %d", loaded.worldAge.Load())
	}
	state := loaded.weatherSnapshot()
	if !state.raining || !state.thundering || state.rainTicks != 4321 || state.thunderTicks != 8765 {
		t.Fatalf("恢复天气 = %+v", state)
	}
	if loaded.difficultyID() != uint8(config.DifficultyHard) || !loaded.difficultyLocked() {
		t.Fatalf("恢复难度/锁定 = %d/%v", loaded.difficultyID(), loaded.difficultyLocked())
	}
	if value, _ := loaded.rules.get("minecraft:advance_time"); value != "false" {
		t.Fatalf("恢复 gamerule doDaylightCycle = %q", value)
	}
	cx, cz, half := loaded.worldBorderSnapshot()
	if cx != 10 || cz != -20 || half != 300 {
		t.Fatalf("恢复世界边界 = (%v,%v,%v)", cx, cz, half)
	}
}

// TestVanillaScoreboardDatRoundTrip 验证记分板/队伍/显示槽写入原版
// scoreboard.dat，并在 command_state.json 缺失时从原版文件恢复。
func TestVanillaScoreboardDatRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	saved := &Server{config: cfg}
	saved.objectives = map[string]*scoreboardObjective{
		"points": {name: "points", criteria: "dummy", display: "Points", renderType: 0},
		"hearts": {name: "hearts", criteria: "health", display: `{"text":"HP"}`, renderType: 1},
	}
	saved.scores = map[string]map[string]int32{
		"points": {"Alice": 5, "Bob": -3},
		"hearts": {"Alice": 20},
	}
	team := newScoreboardTeam("red")
	team.display = "Red Team"
	team.prefix = "[R] "
	team.suffix = "!"
	team.color = 12
	team.options = protocol.TeamOptionFriendlyFire
	team.nametagVisibility = 2
	team.deathMessageVisibility = 1
	team.collisionRule = 3
	team.members["Alice"] = struct{}{}
	saved.teams = map[string]*scoreboardTeam{"red": team}
	saved.scoreboardDisplay = map[string]string{"sidebar": "points", "below_name": "hearts", "sidebar.team.red": "points"}
	if err := saved.saveCommandState(); err != nil {
		t.Fatalf("saveCommandState: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "scoreboard.dat")); err != nil {
		t.Fatalf("scoreboard.dat 未写入: %v", err)
	}
	// 解析原版文件结构，确认字段名与类型符合原版 Data 结构。
	raw, err := os.ReadFile(filepath.Join(dir, "scoreboard.dat"))
	if err != nil {
		t.Fatal(err)
	}
	root, err := mcnbt.Decode(raw)
	if err != nil {
		t.Fatal(err)
	}
	data, ok := root["Data"].(mcnbt.Compound)
	if !ok {
		t.Fatal("scoreboard.dat 缺少 Data")
	}
	if data["DataVersion"] != vanillaDataVersion {
		t.Fatalf("DataVersion = %v", data["DataVersion"])
	}
	objectives, ok := data["Objectives"].([]any)
	if !ok || len(objectives) != 2 {
		t.Fatalf("Objectives = %v", data["Objectives"])
	}
	first, ok := objectives[0].(mcnbt.Compound)
	if !ok || first["Name"] != "hearts" || first["CriteriaName"] != "health" || first["RenderType"] != "hearts" {
		t.Fatalf("objective[0] = %v", objectives[0])
	}
	teams, ok := data["Teams"].([]any)
	if !ok || len(teams) != 1 {
		t.Fatalf("Teams = %v", data["Teams"])
	}
	teamData, ok := teams[0].(mcnbt.Compound)
	if !ok || teamData["Name"] != "red" || teamData["NameTagVisibility"] != "hideForOtherTeams" ||
		teamData["CollisionRule"] != "pushOwnTeam" || teamData["Color"] != int32(12) {
		t.Fatalf("team = %v", teams[0])
	}
	slots, ok := data["DisplaySlots"].(mcnbt.Compound)
	if !ok || slots["slot_1"] != "points" || slots["slot_2"] != "hearts" || slots["slot_15"] != "points" {
		t.Fatalf("DisplaySlots = %v", data["DisplaySlots"])
	}
	// 删除 command_state.json 后仅从原版 scoreboard.dat 恢复。
	if err := os.Remove(filepath.Join(dir, commandStateFileName)); err != nil {
		t.Fatal(err)
	}
	loaded := &Server{config: cfg}
	if err := loaded.loadCommandState(); err != nil {
		t.Fatalf("loadCommandState(scoreboard.dat): %v", err)
	}
	if loaded.objectives["points"] == nil || loaded.objectives["points"].display != "Points" ||
		loaded.objectives["hearts"].renderType != 1 {
		t.Fatalf("恢复 objectives = %+v", loaded.objectives)
	}
	if loaded.scores["points"]["Alice"] != 5 || loaded.scores["points"]["Bob"] != -3 {
		t.Fatalf("恢复 scores = %+v", loaded.scores)
	}
	restored := loaded.teams["red"]
	if restored == nil || restored.display != "Red Team" || restored.prefix != "[R] " ||
		restored.color != 12 || restored.nametagVisibility != 2 || restored.collisionRule != 3 ||
		restored.options&protocol.TeamOptionFriendlyFire == 0 {
		t.Fatalf("恢复 team = %+v", restored)
	}
	if _, ok := restored.members["Alice"]; !ok {
		t.Fatal("恢复队伍成员 Alice 缺失")
	}
	if loaded.scoreboardDisplay["sidebar"] != "points" || loaded.scoreboardDisplay["below_name"] != "hearts" {
		t.Fatalf("恢复 DisplaySlots = %+v", loaded.scoreboardDisplay)
	}
	// 确保 level.dat 测试用到的 world 常量仍有效（避免 import 被误删）。
	_ = world.DimensionOverworld
}

// TestVanillaLevelDatCustomBossEventsRoundTrip 验证自定义 Boss 条写入 level.dat
// 的 Data.CustomBossEvents 复合标签，并在 command_state.json 与 level.json 缺失时
// 从 level.dat 完整恢复，以及删除后清除旧条目。
func TestVanillaLevelDatCustomBossEventsRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	saved := &Server{config: cfg}
	saved.rules.reset()
	titleNBT, err := encodeBossBarTitle(`{"text":"Dragon Siege","color":"gold"}`)
	if err != nil {
		t.Fatal(err)
	}
	playerUUID := protocol.OfflineUUID("Hero")
	saved.customBossBars = map[string]*customBossBar{
		"custom:siege": {
			id:       "custom:siege",
			protoID:  saved.customBossSeq.Add(-1),
			uuid:     newBossBarUUID(),
			titleNBT: titleNBT,
			title:    string(titleNBT),
			value:    42,
			max:      120,
			color:    protocol.BossBarColorRed,
			overlay:  protocol.BossBarOverlayNotched10,
			visible:  false,
			players:  map[[16]byte]string{playerUUID: "Hero"},
		},
	}
	if err := saved.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState: %v", err)
	}
	data, err := readVanillaLevelDat(dir)
	if err != nil {
		t.Fatalf("readVanillaLevelDat: %v", err)
	}
	events, ok := nbtCompound(data["CustomBossEvents"])
	if !ok {
		t.Fatalf("level.dat 缺少 CustomBossEvents：%v", data["CustomBossEvents"])
	}
	entry, ok := nbtCompound(events["custom:siege"])
	if !ok {
		t.Fatalf("CustomBossEvents 缺少 custom:siege：%v", events)
	}
	if entry["Value"] != int32(42) || entry["Max"] != int32(120) ||
		entry["Color"] != "red" || entry["Overlay"] != "notched_10" ||
		entry["Visible"] != int8(0) {
		t.Fatalf("CustomBossEvents 字段不符：%v", entry)
	}
	rawPlayers, ok := nbtList(entry["Players"])
	if !ok || len(rawPlayers) != 1 {
		t.Fatalf("CustomBossEvents.Players = %v", entry["Players"])
	}
	if arr, ok := rawPlayers[0].([]int32); !ok || len(arr) != 4 {
		t.Fatalf("CustomBossEvents.Players[0] = %T %v, want []int32(len=4)", rawPlayers[0], rawPlayers[0])
	}

	// 场景 1：仅删 command_state.json（保留 level.json），loadCommandState 仍能从 level.dat 补载。
	loadedCmd := &Server{config: cfg}
	loadedCmd.rules.reset()
	if err := loadedCmd.loadCommandState(); err != nil {
		t.Fatalf("loadCommandState(level.dat fallback): %v", err)
	}
	bar := loadedCmd.customBossBars["custom:siege"]
	if bar == nil {
		t.Fatal("command_state.json 缺失时未从 level.dat 恢复 custom:siege")
	}
	if bar.value != 42 || bar.max != 120 || bar.color != protocol.BossBarColorRed ||
		bar.overlay != protocol.BossBarOverlayNotched10 || bar.visible {
		t.Fatalf("恢复 Boss 条属性不符：%+v", bar)
	}
	if _, ok := bar.players[playerUUID]; !ok {
		t.Fatalf("恢复 Boss 条丢失玩家 UUID：%v", bar.players)
	}

	// 场景 2：删除 level.json，直接通过 loadLevelState 从 level.dat 恢复。
	if err := os.Remove(filepath.Join(dir, levelFileName)); err != nil {
		t.Fatal(err)
	}
	loadedLevel := &Server{config: cfg}
	loadedLevel.rules.reset()
	if err := loadedLevel.loadLevelState(); err != nil {
		t.Fatalf("loadLevelState(level.dat): %v", err)
	}
	if loadedLevel.customBossBars["custom:siege"] == nil {
		t.Fatal("level.json 缺失时未从 level.dat 恢复 custom:siege")
	}

	// 删除全部自定义 Boss 条并保存，验证 CustomBossEvents 从 level.dat 清除。
	saved.customBossBars = nil
	if err := saved.saveLevelState(); err != nil {
		t.Fatalf("saveLevelState(empty bossbars): %v", err)
	}
	data, err = readVanillaLevelDat(dir)
	if err != nil {
		t.Fatal(err)
	}
	if _, exists := data["CustomBossEvents"]; exists {
		t.Fatalf("清空后 level.dat 仍残留 CustomBossEvents：%v", data["CustomBossEvents"])
	}
}
