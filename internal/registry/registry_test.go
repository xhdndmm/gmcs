//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package registry

import (
	"strings"
	"testing"
)

// TestSynchronizedRegistriesNonEmpty 验证每个同步注册表都有条目，
// 条目唯一且都是命名空间 ID。
// 客户端会按发送顺序为条目分配数字 ID，条目缺失或重复都会破坏世界数据。
func TestSynchronizedRegistriesNonEmpty(t *testing.T) {
	registries := Synchronized()
	if len(registries) == 0 {
		t.Fatal("no synchronized registries generated")
	}
	for _, reg := range registries {
		if !strings.Contains(reg.Name, ":") {
			t.Errorf("registry %q is not a namespaced ID", reg.Name)
		}
		if len(reg.Entries) == 0 {
			t.Errorf("registry %s has no entries", reg.Name)
		}
		seen := make(map[string]bool, len(reg.Entries))
		for _, entry := range reg.Entries {
			if !strings.Contains(entry, ":") {
				t.Errorf("registry %s entry %q is not a namespaced ID", reg.Name, entry)
			}
			if seen[entry] {
				t.Errorf("registry %s has duplicate entry %q", reg.Name, entry)
			}
			seen[entry] = true
		}
	}
}

// TestSynchronizedRegistrySet 验证 1.21.11 的全部同步注册表都已生成。
// 客户端在配置阶段会重建同步注册表：未发送的注册表会变为空，
// 缺少任何一个都会导致客户端拒绝完成配置。
func TestSynchronizedRegistrySet(t *testing.T) {
	want := []string{
		"minecraft:banner_pattern",
		"minecraft:cat_variant",
		"minecraft:chat_type",
		"minecraft:chicken_variant",
		"minecraft:cow_variant",
		"minecraft:damage_type",
		"minecraft:dialog",
		"minecraft:dimension_type",
		"minecraft:enchantment",
		"minecraft:frog_variant",
		"minecraft:instrument",
		"minecraft:jukebox_song",
		"minecraft:painting_variant",
		"minecraft:pig_variant",
		"minecraft:test_environment",
		"minecraft:test_instance",
		"minecraft:timeline",
		"minecraft:trim_material",
		"minecraft:trim_pattern",
		"minecraft:wolf_sound_variant",
		"minecraft:wolf_variant",
		"minecraft:worldgen/biome",
		"minecraft:zombie_nautilus_variant",
	}
	have := make(map[string]bool)
	for _, reg := range Synchronized() {
		have[reg.Name] = true
	}
	for _, name := range want {
		if !have[name] {
			t.Errorf("missing synchronized registry %s", name)
		}
	}
	if len(Synchronized()) != len(want) {
		t.Errorf("generated %d registries, want %d", len(Synchronized()), len(want))
	}
}

// TestFixedIDs 验证生成的固定 ID 常量确实指向预期条目。
func TestFixedIDs(t *testing.T) {
	for _, reg := range Synchronized() {
		switch reg.Name {
		case "minecraft:dimension_type":
			if DimensionTypeOverworldID < 0 || DimensionTypeOverworldID >= len(reg.Entries) {
				t.Fatalf("DimensionTypeOverworldID %d out of range [0,%d)", DimensionTypeOverworldID, len(reg.Entries))
			}
			if got := reg.Entries[DimensionTypeOverworldID]; got != "minecraft:overworld" {
				t.Errorf("DimensionTypeOverworldID=%d maps to %s, want minecraft:overworld", DimensionTypeOverworldID, got)
			}
		case "minecraft:worldgen/biome":
			if BiomePlainsID < 0 || BiomePlainsID >= len(reg.Entries) {
				t.Fatalf("BiomePlainsID %d out of range [0,%d)", BiomePlainsID, len(reg.Entries))
			}
			if got := reg.Entries[BiomePlainsID]; got != "minecraft:plains" {
				t.Errorf("BiomePlainsID=%d maps to %s, want minecraft:plains", BiomePlainsID, got)
			}
		}
	}
}

// TestAllTags 验证标签数据完整：注册表均已同步或为静态注册表、
// 条目 ID 在范围内、无重复，并且包含客户端解析本地数据所需的关键标签。
func TestAllTags(t *testing.T) {
	entryCounts := make(map[string]int)
	for _, reg := range Synchronized() {
		entryCounts[reg.Name] = len(reg.Entries)
	}
	for name, size := range staticRegistrySizes {
		entryCounts[name] = int(size)
	}
	for name, size := range nonSyncedWorldgenRegistrySizes {
		entryCounts[name] = int(size)
	}

	seenTags := make(map[string]map[string]bool)
	for _, reg := range AllTags() {
		entryCount, ok := entryCounts[reg.Name]
		if !ok {
			t.Errorf("tags for unsynchronized registry %s", reg.Name)
			continue
		}
		if len(reg.Tags) == 0 {
			t.Errorf("registry %s has no tags", reg.Name)
		}
		if seenTags[reg.Name] == nil {
			seenTags[reg.Name] = make(map[string]bool)
		}
		for _, tag := range reg.Tags {
			if !strings.Contains(tag.Name, ":") {
				t.Errorf("registry %s tag %q is not a namespaced ID", reg.Name, tag.Name)
			}
			if seenTags[reg.Name][tag.Name] {
				t.Errorf("registry %s has duplicate tag %s", reg.Name, tag.Name)
			}
			seenTags[reg.Name][tag.Name] = true

			// 原版数据中存在空 tag（如 dialog 的 pause_screen_additions），因此不要求非空。
			seen := make(map[int32]bool, len(tag.Entries))
			for _, id := range tag.Entries {
				if id < 0 || int(id) >= entryCount {
					t.Fatalf("registry %s tag %s references out-of-range ID %d (entry count %d)", reg.Name, tag.Name, id, entryCount)
				}
				if seen[id] {
					t.Errorf("registry %s tag %s has duplicate ID %d", reg.Name, tag.Name, id)
				}
				seen[id] = true
			}
		}
	}

	// 实机客户端会立即校验这些标签：缺失会导致 "Failed to parse local data" /
	// "Unbound tags in registry ..."，随后客户端以网络协议错误断开。
	required := map[string][]string{
		"minecraft:banner_pattern": {
			"minecraft:pattern_item/bordure_indented",
			"minecraft:pattern_item/creeper",
			"minecraft:pattern_item/field_masoned",
			"minecraft:pattern_item/flow",
			"minecraft:pattern_item/flower",
			"minecraft:pattern_item/globe",
			"minecraft:pattern_item/guster",
			"minecraft:pattern_item/mojang",
			"minecraft:pattern_item/piglin",
			"minecraft:pattern_item/skull",
		},
		"minecraft:damage_type": {
			"minecraft:bypasses_shield",
			"minecraft:is_explosion",
			"minecraft:is_fire",
		},
		"minecraft:timeline": {
			"minecraft:in_overworld",
		},
		"minecraft:worldgen/structure": {
			"minecraft:village",
			"minecraft:eye_of_ender_located",
			"minecraft:dolphin_located",
			"minecraft:on_trial_chambers_maps",
		},
		"minecraft:worldgen/world_preset": {
			"minecraft:normal",
			"minecraft:extended",
		},
		"minecraft:worldgen/flat_level_generator_preset": {
			"minecraft:visible",
		},
		// 以下为 enchantment 本地数据（Known Packs）解析时引用的静态注册表标签。
		"minecraft:item": {
			"minecraft:enchantable/head_armor",
			"minecraft:enchantable/armor",
			"minecraft:enchantable/durability",
			"minecraft:enchantable/bow",
		},
		"minecraft:block": {
			"minecraft:lightning_rods",
			"minecraft:soul_speed_blocks",
			"minecraft:blocks_wind_charge_explosions",
		},
		"minecraft:entity_type": {
			"minecraft:arrows",
			"minecraft:sensitive_to_smite",
			"minecraft:sensitive_to_bane_of_arthropods",
			"minecraft:sensitive_to_impaling",
		},
	}
	for registryName, tags := range required {
		have := seenTags[registryName]
		for _, tag := range tags {
			if !have[tag] {
				t.Errorf("missing required tag %s in registry %s", tag, registryName)
			}
		}
	}
}

// TestStaticRegistryTags 验证静态注册表标签齐全且条目数与官方注册表一致。
// 静态注册表的条目 ID 是客户端内置的全局注册表 ID，不随发送顺序变化。
func TestStaticRegistryTags(t *testing.T) {
	// 条目数下限用于发现 reports 与客户端版本不匹配（例如误用旧版本报告）。
	minimumSizes := map[string]int32{
		"minecraft:block":                  1000,
		"minecraft:item":                   1000,
		"minecraft:entity_type":            100,
		"minecraft:fluid":                  2,
		"minecraft:game_event":             50,
		"minecraft:point_of_interest_type": 10,
	}
	for name, min := range minimumSizes {
		size, ok := staticRegistrySizes[name]
		if !ok {
			t.Errorf("static registry %s missing from staticRegistrySizes", name)
			continue
		}
		if size < min {
			t.Errorf("static registry %s has %d entries, want at least %d", name, size, min)
		}
	}

	have := make(map[string]bool)
	for _, reg := range AllTags() {
		if _, ok := staticRegistrySizes[reg.Name]; ok {
			have[reg.Name] = true
		}
	}
	for name := range staticRegistrySizes {
		if !have[name] {
			t.Errorf("static registry %s has no tags", name)
		}
	}
}

// TestBlockStateAge 验证作物成熟度由状态区间推导，且非作物/越界状态返回 false。
func TestBlockStateAge(t *testing.T) {
	base, err := BlockStateID("minecraft:wheat")
	if err != nil {
		t.Fatal(err)
	}
	for age := 0; age <= 7; age++ {
		got, ok := BlockStateAge(base + uint16(age))
		if !ok || got != age {
			t.Fatalf("wheat age=%d: got (%d, %v)", age, got, ok)
		}
	}
	if _, ok := BlockStateAge(base + 8); ok {
		t.Fatal("越过小麦状态区间的 ID 不应被识别为作物")
	}
	stone, err := BlockStateID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := BlockStateAge(stone); ok {
		t.Fatal("石头不应有作物年龄")
	}
	// 所有可推导年龄的作物都必须能完整推导（防止数据更新后区间长度变化）。
	for name, info := range cropAges {
		base, err := BlockStateID(name)
		if err != nil {
			t.Fatalf("%s 不在方块注册表：%v", name, err)
		}
		for age := 0; age <= info.maxAge; age++ {
			id := base + uint16(age*info.stride)
			if got, ok := BlockStateAge(id); !ok || got != age {
				t.Fatalf("%s age=%d 推导失败：got=(%d,%v)", name, age, got, ok)
			}
		}
	}
}

// TestBlockStateHalfUpper 验证双格植物上半格判定（两状态、upper→lower）。
func TestBlockStateHalfUpper(t *testing.T) {
	base, err := BlockStateID("minecraft:tall_grass")
	if err != nil {
		t.Fatal(err)
	}
	// BlockStateID 返回默认状态（half=lower），上半格是区间起点。
	r, ok := BlockStateRangeOf(base)
	if !ok {
		t.Fatal("missing state range")
	}
	if upper, ok := BlockStateHalfUpper(r.Start); !ok || !upper {
		t.Fatalf("tall_grass start：upper=%v ok=%v，want true/true", upper, ok)
	}
	if upper, ok := BlockStateHalfUpper(r.Start + 1); !ok || upper {
		t.Fatalf("tall_grass lower：upper=%v ok=%v，want false/true", upper, ok)
	}
	stone, err := BlockStateID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := BlockStateHalfUpper(stone); ok {
		t.Fatal("石头不应被识别为双格植物")
	}
}

// TestBlockStateCropUpperHalf 验证带 half 属性的作物（pitcher_crop）上下半格判定。
func TestBlockStateCropUpperHalf(t *testing.T) {
	base, err := BlockStateID("minecraft:pitcher_crop")
	if err != nil {
		t.Fatal(err)
	}
	r, ok := BlockStateRangeOf(base)
	if !ok {
		t.Fatal("missing state range")
	}
	// 10 个状态：age 0–4 × half（upper 在前）。
	if got := r.End - r.Start + 1; got != 10 {
		t.Fatalf("pitcher_crop 状态数 = %d，want 10", got)
	}
	for age := 0; age <= 4; age++ {
		for half := 0; half <= 1; half++ {
			upper, ok := BlockStateCropUpperHalf(r.Start + uint16(age*2+half))
			if !ok || upper != (half == 0) {
				t.Fatalf("age=%d half=%d：upper=%v ok=%v", age, half, upper, ok)
			}
		}
	}
	if _, ok := BlockStateCropUpperHalf(r.End + 1); ok {
		t.Fatal("越过区间不应被识别")
	}
}

// TestBlockStatePickleCount 验证海泡菜 pickles 数量（pickles 主序、waterlogged 次序）。
func TestBlockStatePickleCount(t *testing.T) {
	base, err := BlockStateID("minecraft:sea_pickle")
	if err != nil {
		t.Fatal(err)
	}
	r, ok := BlockStateRangeOf(base)
	if !ok {
		t.Fatal("missing state range")
	}
	for i := 0; i < 8; i++ {
		want := i/2 + 1
		if got, ok := BlockStatePickleCount(r.Start + uint16(i)); !ok || got != want {
			t.Fatalf("offset=%d：got=(%d,%v)，want %d", i, got, ok, want)
		}
	}
	if _, ok := BlockStatePickleCount(r.End + 1); ok {
		t.Fatal("越过海泡菜状态区间的 ID 不应被识别")
	}
}

// TestAllRegisteredBlocksHaveStateRange 验证每个已注册方块都有默认状态 ID、
// 连续状态区间，并且默认状态能反查回同名称。注册表数据更新时该测试会
// 立即暴露缺失的状态范围/名称映射。
func TestAllRegisteredBlocksHaveStateRange(t *testing.T) {
	seen := make(map[uint16]string, len(BlockStateIDs))
	for name, id := range BlockStateIDs {
		rangeInfo, ok := BlockStateRangeOf(id)
		if !ok {
			t.Fatalf("%s default state %d has no state range", name, id)
		}
		if rangeInfo.Start > id || rangeInfo.End < id {
			t.Fatalf("%s default state %d outside range %d..%d", name, id, rangeInfo.Start, rangeInfo.End)
		}
		got, ok := BlockNameByState(id)
		if !ok || got != name {
			t.Fatalf("%s default state reverse lookup = %q, ok=%v", name, got, ok)
		}
		if previous, exists := seen[id]; exists {
			t.Fatalf("default state %d shared by %s and %s", id, previous, name)
		}
		seen[id] = name
	}
	if len(BlockStateIDs) == 0 {
		t.Fatal("block registry is empty")
	}
}
