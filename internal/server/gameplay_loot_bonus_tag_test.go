//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

// 原版 LootPool 的抽取次数为 rolls + floor(bonus_rolls * luck)：
// bonus_rolls 只在幸运值非零时生效，负 luck 会减少次数（最终不小于 0）。
func TestLootBonusRollsScalesWithLuck(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 1,
			"bonus_rolls": 3,
			"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
		}]
	}`)

	got := rollLootTable(newRollTestServer(1234), table, lootRollContext{Luck: 2})
	if len(got) != 7 {
		t.Fatalf("luck=2 时掉落数 = %d, want 1+floor(3*2)=7", len(got))
	}
	noLuck := rollLootTable(newRollTestServer(1234), table, lootRollContext{})
	if len(noLuck) != 1 {
		t.Fatalf("luck=0 时掉落数 = %d, want 1（bonus_rolls 只随 luck 生效）", len(noLuck))
	}
	// 负 luck 使额外次数为负；总次数截断到 0。
	negative := rollLootTable(newRollTestServer(1234), table, lootRollContext{Luck: -1})
	if len(negative) != 0 {
		t.Fatalf("luck=-1 时掉落数 = %d, want max(0, 1+floor(3*-1))=0", len(negative))
	}
}

func TestLootBonusRollsFloorsProduct(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 0,
			"bonus_rolls": 0.75,
			"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
		}]
	}`)

	got := rollLootTable(newRollTestServer(99), table, lootRollContext{Luck: 3})
	if len(got) != 2 {
		t.Fatalf("掉落数 = %d, want floor(0.75*3)=2", len(got))
	}
}

func TestLootBonusRollsUniformAddsRolls(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 0,
			"bonus_rolls": {"type": "minecraft:uniform", "min": 2, "max": 4},
			"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
		}]
	}`)

	got := rollLootTable(newRollTestServer(2024), table, lootRollContext{Luck: 2})
	// bonus_rolls 在 [2,4] 内均匀取值，floor(v*2) 落在 [4,8]。
	if len(got) < 4 || len(got) > 8 {
		t.Fatalf("luck=2 时掉落数 = %d, want 4..8", len(got))
	}
	noLuck := rollLootTable(newRollTestServer(2024), table, lootRollContext{})
	if len(noLuck) != 0 {
		t.Fatalf("luck=0 时掉落数 = %d, want 0", len(noLuck))
	}
}

func TestParseLootBonusRollsMalformed(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"invalid uniform range", `{"type": "minecraft:uniform", "min": 5, "max": 2}`},
		{"unknown provider", `{"type": "minecraft:score", "target": "this"}`},
		{"null", `null`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			table := `{"pools": [{"rolls": 1, "bonus_rolls": ` + tc.raw + `, "entries": []}]}`
			if _, err := parseLootTable([]byte(table)); err == nil {
				t.Fatalf("parseLootTable(bonus_rolls=%s) 未报错", tc.raw)
			}
		})
	}
}

func TestParseLootPoolBonusRollsDefaultsToZero(t *testing.T) {
	table := mustParseRollTable(t, `{"pools": [{"rolls": 1, "entries": []}]}`)
	provider := table.Pools[0].BonusRolls
	if provider.Type != lootNumberProviderConstant || provider.Value != 0 {
		t.Fatalf("缺省 bonus_rolls = %+v, want constant 0", provider)
	}
}

func TestLootTagEntryChoosesMemberWithFunctions(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 64,
			"entries": [{
				"type": "minecraft:tag",
				"name": "minecraft:logs",
				"functions": [{"function": "minecraft:set_count", "count": 2}]
			}]
		}]
	}`)

	members := registry.SyncTagEntries("minecraft:item", "minecraft:logs")
	if len(members) < 2 {
		t.Fatalf("minecraft:logs 成员数 = %d, want >= 2", len(members))
	}
	allowed := make(map[int32]struct{}, len(members))
	for _, id := range members {
		allowed[id] = struct{}{}
	}
	got := rollLootTable(newRollTestServer(31337), table, lootRollContext{})
	if len(got) != 64 {
		t.Fatalf("掉落数 = %d, want 64", len(got))
	}
	seen := make(map[int32]struct{})
	for _, stack := range got {
		if _, ok := allowed[stack.ItemID]; !ok {
			t.Fatalf("tag 掉落 %+v 不在 minecraft:logs 内", stack)
		}
		if stack.Count != 2 {
			t.Fatalf("set_count 后数量 = %d, want 2", stack.Count)
		}
		seen[stack.ItemID] = struct{}{}
	}
	if len(seen) < 2 {
		t.Fatalf("64 次抽取只选出一个标签成员（%d），随机选择可能失效", len(seen))
	}
}

// selectLootEntry 每次消耗一个随机数，与现有权重分布测试使用同一随机序列：
// 种子 7777、权重 3:1 时 400 次选择应精确为 300:100。
func TestLootTagEntryRespectsWeight(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 400,
			"entries": [
				{"type": "minecraft:tag", "name": "minecraft:logs", "weight": 3},
				{"type": "minecraft:item", "name": "minecraft:apple", "weight": 1}
			]
		}]
	}`)

	server := newRollTestServer(7777)
	entries := table.Pools[0].Entries
	var tagSelections, appleSelections int
	for i := 0; i < 400; i++ {
		entry, ok := selectLootEntry(server, entries, lootRollContext{})
		if !ok {
			t.Fatal("selectLootEntry 未返回条目")
		}
		switch entry.Type {
		case lootEntryTag:
			tagSelections++
		case lootEntryItem:
			appleSelections++
		default:
			t.Fatalf("意外条目类型 %q", entry.Type)
		}
	}
	if tagSelections != 300 || appleSelections != 100 {
		t.Fatalf("权重分布 = tag %d / apple %d, want 300/100", tagSelections, appleSelections)
	}
}

func TestLootTagEntryQualifiesName(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 1,
			"entries": [{"type": "minecraft:tag", "name": " logs "}]
		}]
	}`)

	got := rollLootTable(newRollTestServer(7), table, lootRollContext{})
	if len(got) != 1 {
		t.Fatalf("掉落数 = %d, want 1", len(got))
	}
	if !registry.ItemInTag("minecraft:logs", got[0].ItemID) {
		t.Fatalf("掉落 %+v 不属于 minecraft:logs", got[0])
	}
}

// 静态物品标签表来自客户端内置数据，当前没有空的物品标签；标签不存在与
// 标签为空在 registry.SyncTagEntries 中都返回 nil，走相同的“无成员”分支。
func TestLootTagEntryMissingTagYieldsNothing(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 8,
			"entries": [{"type": "minecraft:tag", "name": "minecraft:gmcs_missing_item_tag"}]
		}]
	}`)

	if got := rollLootTable(newRollTestServer(4242), table, lootRollContext{}); len(got) != 0 {
		t.Fatalf("未知标签掉落 = %+v, want 无掉落", got)
	}
}

func TestParseLootTagEntryRequiresName(t *testing.T) {
	for _, table := range []string{
		`{"pools": [{"rolls": 1, "entries": [{"type": "minecraft:tag"}]}]}`,
		`{"pools": [{"rolls": 1, "entries": [{"type": "minecraft:tag", "name": "   "}]}]}`,
	} {
		if _, err := parseLootTable([]byte(table)); err == nil {
			t.Fatalf("parseLootTable(%s) 未报错", table)
		}
	}
}
