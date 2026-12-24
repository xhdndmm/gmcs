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
)

// TestVanillaPlayerDatMissingFieldsDefaults 验证原版 playerdata 缺失可选字段时
// 使用默认值，未知字段不会导致解析失败。
func TestVanillaPlayerDatMissingFieldsDefaults(t *testing.T) {
	dir := t.TempDir()
	uuid := [16]byte{0x01, 0x02, 0x03, 0x04, 0x05, 0x06, 0x07, 0x08, 0x09, 0x0a, 0x0b, 0x0c, 0x0d, 0x0e, 0x0f, 0x10}
	path := vanillaPlayerDatPath(dir, uuid)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	root := mcnbt.Compound{
		"DataVersion":  vanillaDataVersion,
		"UUID":         []int32{int32(0x01020304), int32(0x05060708), int32(0x090a0b0c), int32(0x0d0e0f10)},
		"Pos":          []any{1.5, 64.0, -2.5},
		"UnknownField": mcnbt.Compound{"x": int32(1)},
	}
	raw, err := mcnbt.Encode(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, raw, 0o644); err != nil {
		t.Fatal(err)
	}
	record, err := readVanillaPlayerDat(dir, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if record.X != 1.5 || record.Y != 64 || record.Z != -2.5 {
		t.Fatalf("Pos = (%v,%v,%v)", record.X, record.Y, record.Z)
	}
	if record.Dimension != "overworld" || record.Food != 20 || record.Saturation != 5 || record.Health != 20 {
		t.Fatalf("defaults = dim:%q food:%v sat:%v health:%v", record.Dimension, record.Food, record.Saturation, record.Health)
	}
}

func TestVanillaPlayerDataDatRoundTripAndFallback(t *testing.T) {
	dir := t.TempDir()
	uuid := [16]byte{0x12, 0x34, 0x56, 0x78, 0x9a, 0xbc, 0xde, 0xf0,
		0x11, 0x22, 0x33, 0x44, 0x55, 0x66, 0x77, 0x88}
	air := int32(123)
	record := playerRecord{
		UUID:      uuidString(uuid),
		Name:      "DatPlayer",
		Dimension: "the_nether",
		X:         12.5, Y: 70.25, Z: -8.75, Yaw: 90, Pitch: -15,
		Health: 13.5, Food: 17, Saturation: 3.5, Exhaustion: 1.25, FoodTimer: 7,
		Experience: 321, GameMode: "creative", Air: &air, FireTicks: 20,
		TicksFrozen: 9, SelectedSlot: 4,
		Inventory: []playerItem{
			{Slot: 0, Item: "minecraft:diamond_sword", Count: 1, Damage: 7,
				CustomName: "Dat Blade", TrimPattern: "minecraft:bolt", TrimMaterial: "minecraft:gold",
				Enchantments: []storedEnchantment{{ID: 1, Level: 3}},
				Components:   []storedComponent{{ID: 49, Data: []byte{31}}}},
			{Slot: 5, Item: "minecraft:potion", Count: 1, Potion: 32},
		},
		EnderItems: []playerItem{{Slot: 2, Item: "minecraft:stone", Count: 12}},
		Effects:    []effectRecord{{ID: 1, Duration: 200, Amplifier: 1, Ambient: true, Visible: true, ShowIcon: true}},
		Spawn:      &spawnRecord{Dimension: "overworld", X: 1, Y: 65, Z: 2, Kind: "forced"},
	}
	if err := writeVanillaPlayerExtras(dir, record); err != nil {
		t.Fatal(err)
	}
	path := vanillaPlayerDatPath(dir, uuid)
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("playerdata dat 未写入 %s: %v", path, err)
	}
	// 原版 NBT 根字段必须存在。
	raw, err := readVanillaPlayerDatCompound(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["UUID"].([]int32); !ok {
		t.Fatal("playerdata 缺少 UUID int32[4]")
	}
	if _, ok := raw["Pos"].([]any); !ok {
		t.Fatal("playerdata 缺少 Pos 列表")
	}
	if got, ok := nbtString(raw["Dimension"]); !ok || got != "minecraft:the_nether" {
		t.Fatalf("Dimension = %v/%v", raw["Dimension"], ok)
	}
	// 手工加入未知字段后再次写入应保留。
	raw["CustomPluginData"] = "keep-me"
	if encoded, err := mcnbt.Encode(raw); err != nil {
		t.Fatal(err)
	} else if err := os.WriteFile(path, encoded, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := writeVanillaPlayerDat(dir, record); err != nil {
		t.Fatal(err)
	}
	after, err := readVanillaPlayerDatCompound(path)
	if err != nil {
		t.Fatal(err)
	}
	if after["CustomPluginData"] != "keep-me" {
		t.Fatalf("覆盖写入丢失未知字段: %v", after["CustomPluginData"])
	}

	got, err := readVanillaPlayerDat(dir, uuid)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != record.Name || got.Dimension != record.Dimension ||
		got.X != record.X || got.Y != record.Y || got.Z != record.Z ||
		got.Yaw != record.Yaw || got.Pitch != record.Pitch ||
		got.Health != record.Health || got.Food != record.Food ||
		got.Saturation != record.Saturation || got.Exhaustion != record.Exhaustion ||
		got.FoodTimer != record.FoodTimer || got.Experience != record.Experience ||
		got.GameMode != record.GameMode || got.SelectedSlot != record.SelectedSlot ||
		got.FireTicks != record.FireTicks || got.TicksFrozen != record.TicksFrozen {
		t.Fatalf("玩家基础字段往返不一致: %+v", got)
	}
	if got.Air == nil || *got.Air != air {
		t.Fatalf("Air = %v, want %d", got.Air, air)
	}
	if len(got.Inventory) != 2 || got.Inventory[0].Damage != 7 ||
		got.Inventory[0].CustomName != "Dat Blade" ||
		got.Inventory[0].TrimPattern != "minecraft:bolt" ||
		len(got.Inventory[0].Enchantments) != 1 ||
		len(got.Inventory[0].Components) != 1 {
		t.Fatalf("Inventory 物品组件往返丢失: %+v", got.Inventory)
	}
	if got.Inventory[1].Potion != 32 {
		t.Fatalf("药水 ID 往返丢失: %+v", got.Inventory[1])
	}
	if len(got.EnderItems) != 1 || got.EnderItems[0].Count != 12 {
		t.Fatalf("EnderItems = %+v", got.EnderItems)
	}
	if len(got.Effects) != 1 || got.Effects[0].Duration != 200 || !got.Effects[0].ShowIcon {
		t.Fatalf("Effects = %+v", got.Effects)
	}
	if got.Spawn == nil || got.Spawn.Kind != "forced" || got.Spawn.X != 1 || got.Spawn.Z != 2 {
		t.Fatalf("Spawn = %+v", got.Spawn)
	}

	// 没有 players.json 时服务器应从 playerdata/*.dat 恢复。
	if err := os.Remove(filepath.Join(dir, playerFileName)); err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	server := &Server{config: config.Config{WorldDir: dir}}
	server.playerData = make(map[[16]byte]playerRecord)
	if err := server.loadPlayerData(); err != nil {
		t.Fatal(err)
	}
	restored, ok := server.playerDataSnapshot(uuid)
	if !ok || restored.Name != "DatPlayer" || restored.Experience != 321 {
		t.Fatalf("playerdata 回退恢复失败: %+v ok=%v", restored, ok)
	}
}

func TestVanillaWorldGenSettingsFullInterop(t *testing.T) {
	dir := t.TempDir()
	cfg := config.Default()
	cfg.WorldDir = dir
	cfg.WorldSeed = 4321
	// 已有 level.dat 中保留一个未知字段和一个旧 WorldGenSettings 扩展字段。
	existing, err := mcnbt.Encode(mcnbt.Compound{"Data": mcnbt.Compound{
		"LevelName": "myworld",
		"WorldGenSettings": mcnbt.Compound{
			"custom_flag": int8(1),
			"seed":        int64(1234),
			"dimensions": mcnbt.Compound{
				"minecraft:overworld": mcnbt.Compound{"extra": "keep"},
			},
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "level.dat"), existing, 0o644); err != nil {
		t.Fatal(err)
	}
	saved := &Server{config: cfg}
	saved.rules.reset()
	if err := saved.saveLevelState(); err != nil {
		t.Fatal(err)
	}
	data, err := readVanillaLevelDat(dir)
	if err != nil {
		t.Fatal(err)
	}
	settings, ok := nbtCompound(data["WorldGenSettings"])
	if !ok {
		t.Fatal("level.dat 缺少 WorldGenSettings")
	}
	if settings["seed"] != int64(4321) || settings["custom_flag"] != int8(1) {
		t.Fatalf("WorldGenSettings 顶层字段 = %+v", settings)
	}
	if _, ok := nbtBool(settings["generate_features"]); !ok {
		t.Fatalf("WorldGenSettings 缺少 generate_features: %+v", settings)
	}
	if _, ok := nbtBool(settings["bonus_chest"]); !ok {
		t.Fatalf("WorldGenSettings 缺少 bonus_chest: %+v", settings)
	}
	dims, ok := nbtCompound(settings["dimensions"])
	if !ok {
		t.Fatal("WorldGenSettings 缺少 dimensions")
	}
	for _, dimName := range []string{"minecraft:overworld", "minecraft:the_nether", "minecraft:the_end"} {
		dim, ok := nbtCompound(dims[dimName])
		if !ok {
			t.Fatalf("缺少维度 %s", dimName)
		}
		gen, ok := nbtCompound(dim["generator"])
		if !ok {
			t.Fatalf("%s 缺少 generator", dimName)
		}
		if gen["type"] != "minecraft:noise" || gen["seed"] != int64(4321) {
			t.Fatalf("%s generator = %+v", dimName, gen)
		}
		bio, ok := nbtCompound(gen["biome_source"])
		if !ok || bio["type"] == "" {
			t.Fatalf("%s biome_source = %+v", dimName, bio)
		}
	}
	// 保留已有维度扩展字段。
	overworld, _ := nbtCompound(dims["minecraft:overworld"])
	if overworld["extra"] != "keep" {
		t.Fatalf("覆盖写入丢失 overworld 扩展字段: %+v", overworld)
	}
	if seed, ok := vanillaWorldGenSettingsSeed(data); !ok || seed != 4321 {
		t.Fatalf("解析 WorldGenSettings.seed = %d/%v", seed, ok)
	}
	// level.json 缺失时 checkWorldSeed 必须拒绝与 level.dat 不一致的种子。
	if err := os.Remove(filepath.Join(dir, levelFileName)); err != nil {
		t.Fatal(err)
	}
	if err := checkWorldSeed(dir, 9999); err == nil {
		t.Fatal("level.dat 种子冲突未被 checkWorldSeed 拒绝")
	}
	if err := checkWorldSeed(dir, 4321); err != nil {
		t.Fatalf("相同种子被拒绝: %v", err)
	}
}
