//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"strings"
	"testing"
)

const testLootTableJSON = `{
  "type": "minecraft:chests/simple_dungeon",
  "unknown_field": {"future": true},
  "pools": [
    {
      "rolls": {"type": "minecraft:constant", "value": 1},
      "conditions": [{"condition": "minecraft:random_chance", "chance": 0.5}],
      "functions": [{"function": "minecraft:set_count", "count": {"type": "minecraft:uniform", "min": 1, "max": 3}}],
      "entries": [
        {"type": "minecraft:item", "name": "minecraft:diamond", "weight": 3, "quality": 2,
         "functions": [{"function": "minecraft:set_name", "name": {"text": "Diamond"}}],
         "conditions": [{"condition": "minecraft:survives_explosion"}]},
        {"type": "minecraft:item", "name": "minecraft:emerald", "weight": 1},
        {"type": "minecraft:empty", "weight": 6}
      ]
    },
    {
      "rolls": {"type": "minecraft:uniform", "min": 2, "max": 5},
      "entries": [
        {"type": "minecraft:group", "children": [
          {"type": "minecraft:item", "name": "minecraft:bread"},
          {"type": "minecraft:alternatives", "children": [
            {"type": "minecraft:item", "name": "minecraft:golden_apple", "weight": 1},
            {"type": "minecraft:empty", "weight": 9}
          ]}
        ]}
      ]
    }
  ]
}`

func TestParseLootTablePoolsAndEntries(t *testing.T) {
	table, err := parseLootTable([]byte(testLootTableJSON))
	if err != nil {
		t.Fatalf("parseLootTable: %v", err)
	}
	if table.Type != "minecraft:chests/simple_dungeon" {
		t.Fatalf("table type = %q", table.Type)
	}
	if len(table.Pools) != 2 {
		t.Fatalf("pools = %d, want 2", len(table.Pools))
	}

	first := table.Pools[0]
	if first.Rolls.Type != lootNumberProviderConstant || first.Rolls.Value != 1 {
		t.Fatalf("pool 0 rolls = %+v, want constant 1", first.Rolls)
	}
	if len(first.Conditions) != 1 || first.Conditions[0].Type != "minecraft:random_chance" {
		t.Fatalf("pool 0 conditions = %+v", first.Conditions)
	}
	if chance := lootRawNumber(t, first.Conditions[0].Raw, "chance"); chance != 0.5 {
		t.Fatalf("condition chance = %v, want 0.5", chance)
	}
	if len(first.Functions) != 1 || first.Functions[0].Type != "minecraft:set_count" {
		t.Fatalf("pool 0 functions = %+v", first.Functions)
	}
	if !strings.Contains(string(first.Functions[0].Raw), "minecraft:uniform") {
		t.Fatalf("function raw not preserved: %s", first.Functions[0].Raw)
	}

	if len(first.Entries) != 3 {
		t.Fatalf("pool 0 entries = %d, want 3", len(first.Entries))
	}
	diamond := first.Entries[0]
	if diamond.Type != lootEntryItem || diamond.Name != "minecraft:diamond" {
		t.Fatalf("entry 0 = %+v", diamond)
	}
	if diamond.Weight != 3 || diamond.Quality != 2 {
		t.Fatalf("entry 0 weight/quality = %d/%d, want 3/2", diamond.Weight, diamond.Quality)
	}
	if len(diamond.Functions) != 1 || diamond.Functions[0].Type != "minecraft:set_name" {
		t.Fatalf("entry 0 functions = %+v", diamond.Functions)
	}
	if len(diamond.Conditions) != 1 || diamond.Conditions[0].Type != "minecraft:survives_explosion" {
		t.Fatalf("entry 0 conditions = %+v", diamond.Conditions)
	}
	if emerald := first.Entries[1]; emerald.Name != "minecraft:emerald" || emerald.Weight != 1 || emerald.Quality != 0 {
		t.Fatalf("entry 1 = %+v", emerald)
	}
	if empty := first.Entries[2]; empty.Type != lootEntryEmpty || empty.Name != "" || empty.Weight != 6 {
		t.Fatalf("entry 2 = %+v", empty)
	}

	second := table.Pools[1]
	if second.Rolls.Type != lootNumberProviderUniform || second.Rolls.Min != 2 || second.Rolls.Max != 5 {
		t.Fatalf("pool 1 rolls = %+v, want uniform 2..5", second.Rolls)
	}
	if len(second.Conditions) != 0 || len(second.Functions) != 0 {
		t.Fatalf("pool 1 conditions/functions = %+v/%+v", second.Conditions, second.Functions)
	}
	if len(second.Entries) != 1 || second.Entries[0].Type != lootEntryGroup {
		t.Fatalf("pool 1 entries = %+v", second.Entries)
	}
	group := second.Entries[0]
	if len(group.Children) != 2 {
		t.Fatalf("group children = %d, want 2", len(group.Children))
	}
	if bread := group.Children[0]; bread.Name != "minecraft:bread" || bread.Weight != 1 {
		t.Fatalf("group child 0 = %+v (缺省 weight 应为 1)", bread)
	}
	alternatives := group.Children[1]
	if alternatives.Type != lootEntryAlternatives || len(alternatives.Children) != 2 {
		t.Fatalf("group child 1 = %+v", alternatives)
	}
	if apple := alternatives.Children[0]; apple.Name != "minecraft:golden_apple" || apple.Weight != 1 {
		t.Fatalf("alternatives child 0 = %+v", apple)
	}
	if empty := alternatives.Children[1]; empty.Type != lootEntryEmpty || empty.Weight != 9 {
		t.Fatalf("alternatives child 1 = %+v", empty)
	}
}

func TestParseLootTableRejectsMalformedJSON(t *testing.T) {
	for _, data := range []string{
		`{`,
		`{"pools": [}`,
		`{"pools": [{"rolls": 1, "entries": [{"type": "minecraft:item",}]}]}`,
	} {
		if _, err := parseLootTable([]byte(data)); err == nil {
			t.Fatalf("parseLootTable(%q) 未报错", data)
		}
	}
}

func TestParseLootTableRejectsInvalidSchema(t *testing.T) {
	cases := []struct {
		name string
		json string
	}{
		{"missing pools", `{"type": "minecraft:generic"}`},
		{"empty pools", `{"pools": []}`},
		{"missing rolls", `{"pools": [{"entries": []}]}`},
		{"missing entries", `{"pools": [{"rolls": 1}]}`},
		{"item without name", `{"pools": [{"rolls": 1, "entries": [{"type": "minecraft:item"}]}]}`},
		{"tag entry", `{"pools": [{"rolls": 1, "entries": [{"type": "minecraft:tag", "name": "minecraft:logs"}]}]}`},
		{"unknown entry type", `{"pools": [{"rolls": 1, "entries": [{"type": "minecraft:loot_table", "value": "minecraft:empty"}]}]}`},
		{"negative weight", `{"pools": [{"rolls": 1, "entries": [{"type": "minecraft:empty", "weight": -1}]}]}`},
		{"unknown number provider", `{"pools": [{"rolls": {"type": "minecraft:score", "target": "this"}, "entries": []}]}`},
		{"condition without name", `{"pools": [{"rolls": 1, "conditions": [{"chance": 0.5}], "entries": []}]}`},
		{"function not object", `{"pools": [{"rolls": 1, "functions": [3], "entries": []}]}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := parseLootTable([]byte(tc.json)); err == nil {
				t.Fatalf("parseLootTable(%s) 未报错", tc.json)
			}
		})
	}
}

func TestParseLootTableRejectsInvalidUniformRange(t *testing.T) {
	for _, data := range []string{
		`{"pools": [{"rolls": {"type": "minecraft:uniform", "min": 5, "max": 2}, "entries": []}]}`,
		`{"pools": [{"rolls": {"type": "minecraft:uniform", "min": 1}, "entries": []}]}`,
		`{"pools": [{"rolls": {"type": "minecraft:uniform", "max": 1}, "entries": []}]}`,
	} {
		if _, err := parseLootTable([]byte(data)); err == nil {
			t.Fatalf("parseLootTable(%s) 未报错", data)
		}
	}
}

func TestLootTableRegistry(t *testing.T) {
	instance := &Server{}
	table, err := parseLootTable([]byte(testLootTableJSON))
	if err != nil {
		t.Fatalf("parseLootTable: %v", err)
	}
	if err := instance.registerLootTable(" chests/simple_dungeon ", table); err != nil {
		t.Fatalf("registerLootTable: %v", err)
	}
	got, ok := instance.lootTableByID("minecraft:chests/simple_dungeon")
	if !ok || len(got.Pools) != 2 {
		t.Fatalf("lootTableByID = %+v, %v; want 2 pools", got, ok)
	}
	if _, ok := instance.lootTableByID("chests/simple_dungeon"); !ok {
		t.Fatal("lootTableByID 未规范化无命名空间 id")
	}
	if _, ok := instance.lootTableByID("minecraft:chests/unknown"); ok {
		t.Fatal("未知 id 不应命中")
	}
	if _, ok := instance.lootTableByID("   "); ok {
		t.Fatal("空 id 不应命中")
	}
	if err := instance.registerLootTable("minecraft:chests/simple_dungeon", table); err == nil {
		t.Fatal("重复注册应返回错误")
	}
	if got, ok := instance.lootTableByID("minecraft:chests/simple_dungeon"); !ok || len(got.Pools) != 2 {
		t.Fatal("重复注册失败后原表应保留")
	}

	replacement := `{"type": "minecraft:chests/simple_dungeon", "pools": [{"rolls": 2, "entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]}]}`
	if err := instance.loadLootTableJSON("chests/simple_dungeon", []byte(replacement)); err != nil {
		t.Fatalf("loadLootTableJSON: %v", err)
	}
	got, ok = instance.lootTableByID("minecraft:chests/simple_dungeon")
	if !ok || len(got.Pools) != 1 || got.Pools[0].Rolls.Value != 2 {
		t.Fatalf("覆盖后 table = %+v, %v", got, ok)
	}
	if len(got.Pools[0].Entries) != 1 || got.Pools[0].Entries[0].Name != "minecraft:apple" {
		t.Fatalf("覆盖后 entries = %+v", got.Pools[0].Entries)
	}

	if err := instance.loadLootTableJSON("chests/broken", []byte(`{"pools":`)); err == nil {
		t.Fatal("非法 JSON 应返回错误")
	}
	if _, ok := instance.lootTableByID("minecraft:chests/broken"); ok {
		t.Fatal("解析失败不应注册")
	}
	if err := instance.registerLootTable("", table); err == nil {
		t.Fatal("空 id 注册应返回错误")
	}
}

// lootRawNumber 从保留的条件/函数原始 JSON 中读取数字字段，验证 RawMessage
// 仍然可解析且内容未被丢弃。
func lootRawNumber(t *testing.T, raw json.RawMessage, field string) float64 {
	t.Helper()
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		t.Fatalf("原始 JSON 不是对象：%v", err)
	}
	value, ok := object[field]
	if !ok {
		t.Fatalf("原始 JSON 缺少字段 %q：%s", field, raw)
	}
	var number float64
	if err := json.Unmarshal(value, &number); err != nil {
		t.Fatalf("字段 %q 不是数字：%v", field, err)
	}
	return number
}
