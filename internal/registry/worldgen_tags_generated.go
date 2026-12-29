//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

// Code generated from Minecraft 1.21.11 official server data; DO NOT EDIT.

package registry

// nonSyncedWorldgenRegistrySizes 记录 1.21.11 非同步世界生成注册表的条目数，
// 用于校验 Update Tags 中下发的 worldgen/structure 等标签条目索引范围。
var nonSyncedWorldgenRegistrySizes = map[string]int32{
	"minecraft:worldgen/flat_level_generator_preset": 9,
	"minecraft:worldgen/structure":                   34,
	"minecraft:worldgen/world_preset":                6,
}

// nonSyncedWorldgenTags 保存 1.21.11 非同步世界生成注册表标签
// （worldgen/structure、worldgen/world_preset、worldgen/flat_level_generator_preset），
// 合并进 AllTags() 并在配置阶段经 Update Tags（0x0D）下发。
var nonSyncedWorldgenTags = map[string][]tagData{
	"minecraft:worldgen/flat_level_generator_preset": {
		{name: "minecraft:visible", entries: []int32{0, 1, 2, 3, 4, 5, 6, 7, 8}},
	},
	"minecraft:worldgen/structure": {
		{name: "minecraft:cats_spawn_as_black", entries: []int32{26}},
		{name: "minecraft:cats_spawn_in", entries: []int32{26}},
		{name: "minecraft:dolphin_located", entries: []int32{13, 14, 23, 24}},
		{name: "minecraft:eye_of_ender_located", entries: []int32{25}},
		{name: "minecraft:mineshaft", entries: []int32{9, 10}},
		{name: "minecraft:ocean_ruin", entries: []int32{13, 14}},
		{name: "minecraft:on_desert_village_maps", entries: []int32{29}},
		{name: "minecraft:on_jungle_explorer_maps", entries: []int32{7}},
		{name: "minecraft:on_ocean_explorer_maps", entries: []int32{11}},
		{name: "minecraft:on_plains_village_maps", entries: []int32{30}},
		{name: "minecraft:on_savanna_village_maps", entries: []int32{31}},
		{name: "minecraft:on_snowy_village_maps", entries: []int32{32}},
		{name: "minecraft:on_swamp_explorer_maps", entries: []int32{26}},
		{name: "minecraft:on_taiga_village_maps", entries: []int32{33}},
		{name: "minecraft:on_treasure_maps", entries: []int32{2}},
		{name: "minecraft:on_trial_chambers_maps", entries: []int32{28}},
		{name: "minecraft:on_woodland_explorer_maps", entries: []int32{8}},
		{name: "minecraft:ruined_portal", entries: []int32{16, 17, 18, 19, 20, 21, 22}},
		{name: "minecraft:shipwreck", entries: []int32{23, 24}},
		{name: "minecraft:village", entries: []int32{29, 30, 31, 32, 33}},
	},
	"minecraft:worldgen/world_preset": {
		{name: "minecraft:extended", entries: []int32{0, 1, 2, 3, 4, 5}},
		{name: "minecraft:normal", entries: []int32{0, 2, 3, 4, 5}},
	},
}
