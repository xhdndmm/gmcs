//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"testing"

	"gmcs/internal/item"
)

func mustParseRollTable(t *testing.T, raw string) lootTable {
	t.Helper()
	table, err := parseLootTable([]byte(raw))
	if err != nil {
		t.Fatalf("parseLootTable: %v", err)
	}
	return table
}

func mustRollItem(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("item.FromName(%q, %d): %v", name, count, err)
	}
	return stack
}

func newRollTestServer(seed uint64) *Server {
	server := &Server{}
	server.randState.Store(seed)
	return server
}

// 固定种子下的期望值由 splitmix64 序列手工核对：池 rolls 为
// uniform 2..4（首次随机数取 3 次），每次抽取先消耗一次选择随机数，
// 再消耗一次 set_count uniform 2..5 随机数，得到 3/2/2。
func TestRollLootTableDeterministicSeed(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": {"type": "minecraft:uniform", "min": 2, "max": 4},
			"entries": [{
				"type": "minecraft:item",
				"name": "minecraft:apple",
				"functions": [{
					"function": "minecraft:set_count",
					"count": {"type": "minecraft:uniform", "min": 2, "max": 5}
				}]
			}]
		}]
	}`)

	server := newRollTestServer(4242)
	got := rollLootTable(server, table, lootRollContext{})
	want := []item.Stack{
		mustRollItem(t, "minecraft:apple", 3),
		mustRollItem(t, "minecraft:apple", 2),
		mustRollItem(t, "minecraft:apple", 2),
	}
	if !item.EqualStacks(got, want) {
		t.Fatalf("rollLootTable = %+v, want %+v", got, want)
	}

	server.randState.Store(4242)
	again := rollLootTable(server, table, lootRollContext{})
	if !item.EqualStacks(got, again) {
		t.Fatalf("相同种子结果不一致：%+v vs %+v", got, again)
	}
}

// 固定种子 7777 下 400 次选取的权重分布应精确为 300:100（diamond:emerald）。
func TestRollLootTableWeightDistribution(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 400,
			"entries": [
				{"type": "minecraft:item", "name": "minecraft:diamond", "weight": 3},
				{"type": "minecraft:item", "name": "minecraft:emerald", "weight": 1}
			]
		}]
	}`)

	got := rollLootTable(newRollTestServer(7777), table, lootRollContext{})
	diamond := mustRollItem(t, "minecraft:diamond", 1)
	emerald := mustRollItem(t, "minecraft:emerald", 1)
	var diamonds, emeralds int
	for _, stack := range got {
		switch stack.ItemID {
		case diamond.ItemID:
			diamonds++
		case emerald.ItemID:
			emeralds++
		default:
			t.Fatalf("意外物品：%+v", stack)
		}
	}
	if diamonds != 300 || emeralds != 100 {
		t.Fatalf("权重分布 = diamond %d / emerald %d, want 300/100", diamonds, emeralds)
	}
}

// quality*luck 改变权重：emerald 权重 = 3 + 1*5 = 8，diamond = 1，
// 固定种子 5555 下 900 次抽取应精确为 diamond 85 / emerald 815。
func TestRollLootTableQualityLuck(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 900,
			"entries": [
				{"type": "minecraft:item", "name": "minecraft:diamond", "weight": 1, "quality": 0},
				{"type": "minecraft:item", "name": "minecraft:emerald", "weight": 3, "quality": 1}
			]
		}]
	}`)

	got := rollLootTable(newRollTestServer(5555), table, lootRollContext{Luck: 5})
	diamond := mustRollItem(t, "minecraft:diamond", 1)
	emerald := mustRollItem(t, "minecraft:emerald", 1)
	var diamonds, emeralds int
	for _, stack := range got {
		switch stack.ItemID {
		case diamond.ItemID:
			diamonds++
		case emerald.ItemID:
			emeralds++
		default:
			t.Fatalf("意外物品：%+v", stack)
		}
	}
	if diamonds != 85 || emeralds != 815 {
		t.Fatalf("luck 权重分布 = diamond %d / emerald %d, want 85/815", diamonds, emeralds)
	}
}

func TestRollLootTableUniformRolls(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": {"type": "minecraft:uniform", "min": 2, "max": 4},
			"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
		}]
	}`)
	if got := rollLootTable(newRollTestServer(4242), table, lootRollContext{}); len(got) != 3 {
		t.Fatalf("uniform rolls 2..4 抽取 %d 次, want 3", len(got))
	}

	fixed := mustParseRollTable(t, `{
		"pools": [{
			"rolls": {"type": "minecraft:uniform", "min": 2, "max": 2},
			"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
		}]
	}`)
	if got := rollLootTable(newRollTestServer(1), fixed, lootRollContext{}); len(got) != 2 {
		t.Fatalf("uniform rolls 2..2 抽取 %d 次, want 2", len(got))
	}
}

func TestRollLootTableSetCount(t *testing.T) {
	t.Run("entry function", func(t *testing.T) {
		table := mustParseRollTable(t, `{
			"pools": [{
				"rolls": 1,
				"entries": [{
					"type": "minecraft:item",
					"name": "minecraft:apple",
					"functions": [
						{"function": "minecraft:set_name", "name": {"text": "Ignored"}},
						{"function": "minecraft:set_count", "count": 5}
					]
				}]
			}]
		}`)
		got := rollLootTable(newRollTestServer(1), table, lootRollContext{})
		want := []item.Stack{mustRollItem(t, "minecraft:apple", 5)}
		if !item.EqualStacks(got, want) {
			t.Fatalf("set_count 常量 = %+v, want %+v", got, want)
		}
	})

	t.Run("pool function", func(t *testing.T) {
		table := mustParseRollTable(t, `{
			"pools": [{
				"rolls": 2,
				"functions": [{"function": "minecraft:set_count", "count": 2}],
				"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
			}]
		}`)
		got := rollLootTable(newRollTestServer(1), table, lootRollContext{})
		want := []item.Stack{
			mustRollItem(t, "minecraft:apple", 2),
			mustRollItem(t, "minecraft:apple", 2),
		}
		if !item.EqualStacks(got, want) {
			t.Fatalf("池 set_count = %+v, want %+v", got, want)
		}
	})
}

func TestRollLootTableRandomChance(t *testing.T) {
	const tableTemplate = `{
		"pools": [{
			"rolls": 1,
			"conditions": [{"condition": "minecraft:random_chance", "chance": %s}],
			"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
		}]
	}`
	cases := []struct {
		name   string
		chance string
		seed   uint64
		want   int
	}{
		{name: "zero always fails", chance: "0", seed: 1, want: 0},
		{name: "one always passes", chance: "1", seed: 1, want: 1},
		// 种子 1234/2024 的首次随机浮点分别约为 0.094 / 0.558。
		{name: "half passes with seed 1234", chance: "0.5", seed: 1234, want: 1},
		{name: "half fails with seed 2024", chance: "0.5", seed: 2024, want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			table := mustParseRollTable(t, fmt.Sprintf(tableTemplate, tc.chance))
			if got := rollLootTable(newRollTestServer(tc.seed), table, lootRollContext{}); len(got) != tc.want {
				t.Fatalf("random_chance %s 产出 %d 个堆栈, want %d", tc.chance, len(got), tc.want)
			}
		})
	}
}

func TestRollLootTableKilledByPlayer(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 1,
			"entries": [{
				"type": "minecraft:item",
				"name": "minecraft:diamond",
				"conditions": [{"condition": "minecraft:killed_by_player"}]
			}]
		}]
	}`)

	server := newRollTestServer(1)
	if got := rollLootTable(server, table, lootRollContext{}); len(got) != 0 {
		t.Fatalf("killed_by_player=false 产出 %+v, want 空", got)
	}
	got := rollLootTable(server, table, lootRollContext{KilledByPlayer: true})
	want := []item.Stack{mustRollItem(t, "minecraft:diamond", 1)}
	if !item.EqualStacks(got, want) {
		t.Fatalf("killed_by_player=true 产出 %+v, want %+v", got, want)
	}
}

func TestRollLootTableAlternativesAndGroup(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [
			{
				"rolls": 1,
				"entries": [{
					"type": "minecraft:alternatives",
					"children": [
						{
							"type": "minecraft:item",
							"name": "minecraft:diamond",
							"conditions": [{"condition": "minecraft:killed_by_player"}]
						},
						{"type": "minecraft:item", "name": "minecraft:emerald"}
					]
				}]
			},
			{
				"rolls": 1,
				"entries": [{
					"type": "minecraft:group",
					"children": [
						{"type": "minecraft:item", "name": "minecraft:stick"},
						{"type": "minecraft:item", "name": "minecraft:apple"}
					]
				}]
			}
		]
	}`)

	killed := rollLootTable(newRollTestServer(1), table, lootRollContext{KilledByPlayer: true})
	wantKilled := []item.Stack{
		mustRollItem(t, "minecraft:diamond", 1),
		mustRollItem(t, "minecraft:stick", 1),
		mustRollItem(t, "minecraft:apple", 1),
	}
	if !item.EqualStacks(killed, wantKilled) {
		t.Fatalf("alternatives(killed) + group = %+v, want %+v", killed, wantKilled)
	}

	notKilled := rollLootTable(newRollTestServer(1), table, lootRollContext{})
	wantNotKilled := []item.Stack{
		mustRollItem(t, "minecraft:emerald", 1),
		mustRollItem(t, "minecraft:stick", 1),
		mustRollItem(t, "minecraft:apple", 1),
	}
	if !item.EqualStacks(notKilled, wantNotKilled) {
		t.Fatalf("alternatives(not killed) + group = %+v, want %+v", notKilled, wantNotKilled)
	}
}

func TestRollLootTableSplitsLargeCount(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 1,
			"entries": [{
				"type": "minecraft:item",
				"name": "minecraft:diamond",
				"functions": [{"function": "minecraft:set_count", "count": 100}]
			}]
		}]
	}`)

	got := rollLootTable(newRollTestServer(1), table, lootRollContext{})
	want := []item.Stack{
		mustRollItem(t, "minecraft:diamond", 64),
		mustRollItem(t, "minecraft:diamond", 36),
	}
	if !item.EqualStacks(got, want) {
		t.Fatalf("超过最大堆叠数拆分 = %+v, want %+v", got, want)
	}
}

func TestRollLootTableUnknownItemSkipped(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 8,
			"entries": [
				{"type": "minecraft:item", "name": "minecraft:not_a_real_item", "weight": 1},
				{"type": "minecraft:empty", "weight": 1}
			]
		}]
	}`)

	if got := rollLootTable(newRollTestServer(1), table, lootRollContext{}); len(got) != 0 {
		t.Fatalf("未知物品应被跳过，得到 %+v", got)
	}
}
