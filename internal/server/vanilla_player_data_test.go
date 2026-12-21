//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
)

// TestVanillaPlayerStatsAndAdvancementsMirror 验证 gmcs 玩家记录能写回原版
// stats/<uuid>.json 与 advancements/<uuid>.json，并能从原版格式读回。
func TestVanillaPlayerStatsAndAdvancementsMirror(t *testing.T) {
	worldDir := t.TempDir()
	uuid := [16]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08,
		0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}
	record := playerRecord{
		UUID: hex.EncodeToString(uuid[:]),
		Stats: []storedStat{
			{Category: "mined", Stat: "minecraft:stone", Value: 12},
			{Category: "custom", Stat: "minecraft:walk_one_cm", Value: 3400},
		},
		Advancements: []advancementProgressRecord{
			{ID: "minecraft:story/root", Criteria: []string{"crafting_table"}},
			{ID: "minecraft:story/mine_stone", Criteria: []string{"get_stone"}},
		},
	}
	if err := writeVanillaPlayerExtras(worldDir, record); err != nil {
		t.Fatal(err)
	}

	// 原始 JSON 字段必须与原版结构一致。
	statsRaw, err := os.ReadFile(vanillaPlayerFilePath(worldDir, vanillaPlayerStatsDir, uuid))
	if err != nil {
		t.Fatal(err)
	}
	var statsFile vanillaStatsFile
	if err := json.Unmarshal(statsRaw, &statsFile); err != nil {
		t.Fatal(err)
	}
	if statsFile.DataVersion != vanillaDataVersion {
		t.Fatalf("DataVersion = %d, want %d", statsFile.DataVersion, vanillaDataVersion)
	}
	if got := statsFile.Stats["minecraft:mined"]["minecraft:stone"]; got != 12 {
		t.Fatalf("minecraft:mined/minecraft:stone = %d, want 12", got)
	}
	if got := statsFile.Stats["minecraft:custom"]["minecraft:walk_one_cm"]; got != 3400 {
		t.Fatalf("minecraft:custom/minecraft:walk_one_cm = %d, want 3400", got)
	}

	advRaw, err := os.ReadFile(vanillaPlayerFilePath(worldDir, vanillaPlayerAdvancementsDir, uuid))
	if err != nil {
		t.Fatal(err)
	}
	var advFile vanillaAdvancementsFile
	if err := json.Unmarshal(advRaw, &advFile); err != nil {
		t.Fatal(err)
	}
	if advFile.DataVersion != vanillaDataVersion {
		t.Fatalf("DataVersion = %d, want %d", advFile.DataVersion, vanillaDataVersion)
	}
	progress, ok := advFile.Data["minecraft:story/root"]
	if !ok || !progress.Done {
		t.Fatalf("minecraft:story/root 进度缺失或 done=false: %+v", advFile.Data)
	}
	if _, ok := progress.Criteria["crafting_table"]; !ok {
		t.Fatalf("minecraft:story/root 条件缺失: %+v", progress.Criteria)
	}

	// 读回后应与原记录语义一致（统计按类别/名称排序）。
	readStats, err := readVanillaPlayerStats(worldDir, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if len(readStats) != 2 {
		t.Fatalf("读回统计条数 = %d, want 2: %+v", len(readStats), readStats)
	}
	if readStats[0].Category != "custom" || readStats[0].Stat != "minecraft:walk_one_cm" || readStats[0].Value != 3400 {
		t.Fatalf("读回 custom 统计不符: %+v", readStats[0])
	}
	if readStats[1].Category != "mined" || readStats[1].Stat != "minecraft:stone" || readStats[1].Value != 12 {
		t.Fatalf("读回 mined 统计不符: %+v", readStats[1])
	}

	readAdv, err := readVanillaPlayerAdvancements(worldDir, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if len(readAdv) != 2 {
		t.Fatalf("读回进度条数 = %d, want 2: %+v", len(readAdv), readAdv)
	}
	if readAdv[0].ID != "minecraft:story/mine_stone" || len(readAdv[0].Criteria) != 1 ||
		readAdv[0].Criteria[0] != "get_stone" {
		t.Fatalf("读回进度不符: %+v", readAdv)
	}
}

// TestVanillaPlayerDataFallbackAndUnknownEntries 验证 players.json 缺少统计/
// 进度字段时从原版 JSON 读取，未知注册条目被跳过而不是报错。
func TestVanillaPlayerDataFallbackAndUnknownEntries(t *testing.T) {
	worldDir := t.TempDir()
	uuid := [16]byte{0xaa, 0xbb, 0xcc, 0xdd, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0x01}
	statsJSON := `{
  "DataVersion": 4671,
  "stats": {
    "minecraft:mined": {"minecraft:stone": 7, "minecraft:unknown_block": 3},
    "minecraft:custom": {"minecraft:walk_one_cm": 900, "minecraft:unknown_stat": 4},
    "minecraft:unknown_category": {"minecraft:x": 2}
  }
}`
	advJSON := `{
  "DataVersion": 4671,
  "Data": {
    "minecraft:story/root": {
      "criteria": {
        "crafting_table": "2026-01-01 00:00:00 +0000",
        "empty": "",
        "missing": null
      },
      "done": true
    }
  }
}`
	if err := os.MkdirAll(filepath.Join(worldDir, vanillaPlayerStatsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(worldDir, vanillaPlayerAdvancementsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vanillaPlayerFilePath(worldDir, vanillaPlayerStatsDir, uuid), []byte(statsJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(vanillaPlayerFilePath(worldDir, vanillaPlayerAdvancementsDir, uuid), []byte(advJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	// players.json 只有位置记录，没有 Stats/Advancements 字段。
	playersJSON := `{"players":[{"uuid":"` + hex.EncodeToString(uuid[:]) +
		`","name":"VanillaImport","dimension":"overworld","health":20,"game_mode":"survival"}]}`
	if err := os.WriteFile(filepath.Join(worldDir, playerFileName), []byte(playersJSON), 0o644); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.WorldDir = worldDir
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = instance.testWorld().Close() }()
	if err := instance.loadPlayerData(); err != nil {
		t.Fatal(err)
	}
	record, ok := instance.playerDataSnapshot(uuid)
	if !ok {
		t.Fatal("没有加载玩家记录")
	}
	if len(record.Stats) != 2 {
		t.Fatalf("回退加载统计条数 = %d, want 2: %+v", len(record.Stats), record.Stats)
	}
	var sawMined bool
	for _, stat := range record.Stats {
		if stat.Category == "mined" && stat.Stat == "minecraft:stone" && stat.Value == 7 {
			sawMined = true
		}
		if stat.Stat == "minecraft:unknown_block" || stat.Stat == "minecraft:unknown_stat" {
			t.Fatalf("未知统计未被跳过: %+v", stat)
		}
	}
	if !sawMined {
		t.Fatalf("未回退加载 mined 统计: %+v", record.Stats)
	}
	if len(record.Advancements) != 1 || record.Advancements[0].ID != "minecraft:story/root" ||
		len(record.Advancements[0].Criteria) != 1 || record.Advancements[0].Criteria[0] != "crafting_table" {
		t.Fatalf("回退加载进度不符: %+v", record.Advancements)
	}
}

// TestVanillaPlayerExtrasAbsentFiles 验证没有统计/进度的玩家不会创建空的
// 原版 JSON 文件（保持目录整洁），但写入已有文件时会用空数据覆盖。
func TestVanillaPlayerExtrasAbsentFiles(t *testing.T) {
	worldDir := t.TempDir()
	uuid := [16]byte{0x11, 0x22, 0x33, 0x44}
	record := playerRecord{UUID: hex.EncodeToString(uuid[:])}
	if err := writeVanillaPlayerExtras(worldDir, record); err != nil {
		t.Fatal(err)
	}
	if vanillaPlayerFileExists(worldDir, vanillaPlayerStatsDir, uuid) ||
		vanillaPlayerFileExists(worldDir, vanillaPlayerAdvancementsDir, uuid) {
		t.Fatal("没有统计/进度时不应创建原版 JSON 文件")
	}
	if err := writeVanillaPlayerExtras(worldDir, playerRecord{
		UUID:  record.UUID,
		Stats: []storedStat{{Category: "mined", Stat: "minecraft:stone", Value: 1}},
	}); err != nil {
		t.Fatal(err)
	}
	if !vanillaPlayerFileExists(worldDir, vanillaPlayerStatsDir, uuid) {
		t.Fatal("写入统计后应创建 stats JSON")
	}
	if err := writeVanillaPlayerExtras(worldDir, record); err != nil {
		t.Fatal(err)
	}
	stats, err := readVanillaPlayerStats(worldDir, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if len(stats) != 0 {
		t.Fatalf("清空后 stats JSON 应写入空统计，读回 %+v", stats)
	}
}
