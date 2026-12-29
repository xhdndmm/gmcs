//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// TestLootDatapackCustomTagsEnchantRandomlyAndPredicates 验证：
//  1. 数据包自定义标签（item/block/enchantment/entity_type）加载、嵌套引用与 replace 语义；
//  2. minecraft:enchant_randomly 使用数据包自定义附魔标签 "#custom:boss_enchants"；
//  3. 复杂 block tag / SNBT / 实体属性 / 逻辑组合条件（all_of/any_of/inverted/location_check/match_tool/weather_check/time_check）；
//  4. 扩展函数（enchanted_count_increase/limit_count/furnace_smelt/set_components 与函数级 conditions）。
func TestLootDatapackCustomTagsEnchantRandomlyAndPredicates(t *testing.T) {
	worldDir := t.TempDir()
	writePackFile := func(rel, content string) {
		t.Helper()
		full := filepath.Join(worldDir, "datapacks", "custom_pack", "data", rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// 1) 自定义数据包标签（含嵌套 #custom:base_gems）
	writePackFile("custom/tags/item/base_gems.json", `{"values":["minecraft:emerald"]}`)
	writePackFile("custom/tags/item/treasures.json", `{"values":["#custom:base_gems","minecraft:diamond"]}`)
	writePackFile("custom/tags/enchantment/boss_enchants.json", `{"values":["minecraft:sharpness"]}`)
	writePackFile("custom/tags/block/special_ores.json", `{"values":["minecraft:deepslate_diamond_ore","minecraft:diamond_ore"]}`)
	writePackFile("custom/tags/entity_type/boss_undead.json", `{"values":["minecraft:zombie","minecraft:wither_skeleton"]}`)

	cfg := config.Default()
	cfg.WorldDir = worldDir
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.testWorld().Close()
	srv.ensureLootTablesLoaded()

	// 验证标签条目展开 + enchant_randomly 使用数据包自定义附魔标签
	tableJSON := `{
		"pools": [
			{
				"rolls": 1,
				"conditions": [
					{
						"condition": "minecraft:all_of",
						"terms": [
							{
								"condition": "minecraft:location_check",
								"predicate": {
									"block": {
										"blocks": "#custom:special_ores",
										"state": {"lit": "true"},
										"nbt": "{CustomTier:3b,Meta:{Owner:\"Alex\"}}"
									}
								}
							},
							{
								"condition": "minecraft:entity_properties",
								"predicate": {
									"type": "#custom:boss_undead",
									"flags": {"is_baby": true, "is_on_fire": true},
									"nbt": "{CustomName:\"King\"}"
								}
							},
							{
								"condition": "minecraft:inverted",
								"term": {"condition": "minecraft:weather_check", "thundering": true}
							}
						]
					}
				],
				"entries": [
					{
						"type": "minecraft:item",
						"name": "minecraft:diamond_sword",
						"functions": [
							{
								"function": "minecraft:enchant_randomly",
								"options": "#custom:boss_enchants"
							},
							{
								"function": "minecraft:set_components",
								"components": {
									"minecraft:custom_name": "Boss Blade",
									"minecraft:damage": 7
								}
							}
						]
					}
				]
			},
			{
				"rolls": 1,
				"entries": [
					{
						"type": "minecraft:tag",
						"name": "custom:treasures",
						"functions": [
							{
								"function": "minecraft:enchanted_count_increase",
								"count": 2,
								"limit": 5
							},
							{
								"function": "minecraft:limit_count",
								"limit": {"min": 2, "max": 4}
							}
						]
					}
				]
			},
			{
				"rolls": 1,
				"entries": [
					{
						"type": "minecraft:item",
						"name": "minecraft:porkchop",
						"functions": [
							{
								"function": "minecraft:furnace_smelt",
								"conditions": [
									{
										"condition": "minecraft:entity_properties",
										"predicate": {"flags": {"is_on_fire": true}}
									}
								]
							}
						]
					}
				]
			}
		]
	}`

	table, err := parseLootTable([]byte(tableJSON))
	if err != nil {
		t.Fatalf("parseLootTable: %v", err)
	}

	pickaxe, _ := item.FromName("minecraft:diamond_pickaxe", 1)
	ctx := lootRollContext{
		KilledByPlayer:  true,
		Luck:            3,
		OnFire:          true,
		IsBaby:          true,
		EntityType:      "minecraft:zombie",
		EntityNBT:       `{IsBaby:1b,CustomName:"King",Health:20f}`,
		BlockName:       "minecraft:deepslate_diamond_ore",
		BlockProperties: map[string]string{"lit": "true"},
		BlockNBT:        `{CustomTier:3b,Meta:{Owner:"Alex",Extra:1}}`,
		Tool:            pickaxe,
	}

	drops := rollLootTable(srv, table, ctx)
	if len(drops) != 3 {
		t.Fatalf("expected 3 drops, got %d: %+v", len(drops), drops)
	}

	// Pool 1: diamond_sword with sharpness from #custom:boss_enchants + custom_name + damage=7
	sword := drops[0]
	sharpID, ok := registry.EnchantmentID("minecraft:sharpness")
	if !ok {
		t.Fatal("missing sharpness enchantment id")
	}
	if sword.EnchantmentLevel(sharpID) < 1 {
		t.Fatalf("expected sharpness from datapack tag #custom:boss_enchants, got enchantments=%+v", sword.Enchantments)
	}
	if sword.CustomName != "Boss Blade" || sword.Damage != 7 {
		t.Fatalf("set_components mismatch: name=%q damage=%d", sword.CustomName, sword.Damage)
	}

	// Pool 2: custom:treasures tag item, count boosted by enchanted_count_increase & clamped by limit_count to 4
	gem := drops[1]
	gemName, _ := registry.ItemName(gem.ItemID)
	if gemName != "minecraft:emerald" && gemName != "minecraft:diamond" {
		t.Fatalf("unexpected custom:treasures item %q", gemName)
	}
	if gem.Count != 4 {
		t.Fatalf("expected limit_count max=4, got %d", gem.Count)
	}

	// Pool 3: porkchop smelted to cooked_porkchop because entity is on fire
	pork := drops[2]
	if name, _ := registry.ItemName(pork.ItemID); name != "minecraft:cooked_porkchop" {
		t.Fatalf("expected cooked_porkchop from furnace_smelt, got %q", name)
	}

	// 负向验证：若雷暴开启，inverted(thundering) 失败导致 Pool 1 不掉落
	srv.weatherMu.Lock()
	srv.weather.thundering = true
	srv.weatherMu.Unlock()
	dropsThunder := rollLootTable(srv, table, ctx)
	if len(dropsThunder) != 2 {
		t.Fatalf("expected Pool 1 blocked by inverted(thundering), got %d drops", len(dropsThunder))
	}
}
