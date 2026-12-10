//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

func mustParseSetDamageTable(t *testing.T, damage string) lootTable {
	t.Helper()
	return mustParseRollTable(t, fmt.Sprintf(`{
		"pools": [{
			"rolls": 1,
			"entries": [{
				"type": "minecraft:item",
				"name": "minecraft:diamond_pickaxe",
				"functions": [{"function": "minecraft:set_damage", "damage": %s}]
			}]
		}]
	}`, damage))
}

func mustParseEntityPropertiesTable(t *testing.T, predicate string) lootTable {
	t.Helper()
	return mustParseRollTable(t, fmt.Sprintf(`{
		"pools": [{
			"rolls": 1,
			"conditions": [{
				"condition": "minecraft:entity_properties",
				"predicate": %s
			}],
			"entries": [{"type": "minecraft:item", "name": "minecraft:diamond"}]
		}]
	}`, predicate))
}

// TestRollLootTableSetDamageConstant 验证 set_damage 常量比例换算为
// floor(damage * (maxDamage-1))，并裁剪到 [0, maxDamage-1]。
func TestRollLootTableSetDamageConstant(t *testing.T) {
	pickaxe := mustRollItem(t, "minecraft:diamond_pickaxe", 1)
	maxDamage, ok := registry.MaxDamage(pickaxe.ItemID)
	if !ok || maxDamage < 2 {
		t.Fatalf("diamond_pickaxe 最大耐久 = %d (ok=%v), want >= 2", maxDamage, ok)
	}
	maxLootDamage := maxDamage - 1

	cases := []struct {
		name   string
		damage string
		want   int32
	}{
		{name: "zero is undamaged", damage: "0", want: 0},
		{name: "half", damage: "0.5", want: maxLootDamage / 2},
		{name: "one is max damage", damage: "1", want: maxLootDamage},
		{name: "above one clamps", damage: "2", want: maxLootDamage},
		{name: "below zero clamps", damage: "-0.5", want: 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			table := mustParseSetDamageTable(t, tc.damage)
			got := rollLootTable(newRollTestServer(1), table, lootRollContext{})
			want := pickaxe
			want.Damage = tc.want
			if !item.EqualStacks(got, []item.Stack{want}) {
				t.Fatalf("set_damage %s = %+v, want %+v", tc.damage, got, want)
			}
		})
	}
}

// TestRollLootTableSetDamageUniform 验证 uniform 数值提供器可用且结果确定；
// 区间两端换算后的损耗也必须落在合法范围内。
func TestRollLootTableSetDamageUniform(t *testing.T) {
	pickaxe := mustRollItem(t, "minecraft:diamond_pickaxe", 1)
	maxDamage, ok := registry.MaxDamage(pickaxe.ItemID)
	if !ok || maxDamage < 2 {
		t.Fatalf("diamond_pickaxe 最大耐久 = %d (ok=%v), want >= 2", maxDamage, ok)
	}
	maxLootDamage := maxDamage - 1

	t.Run("fixed uniform", func(t *testing.T) {
		table := mustParseSetDamageTable(t, `{"type": "minecraft:uniform", "min": 0.5, "max": 0.5}`)
		got := rollLootTable(newRollTestServer(7), table, lootRollContext{})
		want := pickaxe
		want.Damage = maxLootDamage / 2
		if !item.EqualStacks(got, []item.Stack{want}) {
			t.Fatalf("uniform 0.5..0.5 = %+v, want %+v", got, want)
		}
	})

	t.Run("bounded and deterministic", func(t *testing.T) {
		table := mustParseSetDamageTable(t, `{"type": "minecraft:uniform", "min": 0.25, "max": 0.75}`)
		first := rollLootTable(newRollTestServer(99), table, lootRollContext{})
		second := rollLootTable(newRollTestServer(99), table, lootRollContext{})
		if !item.EqualStacks(first, second) {
			t.Fatalf("相同种子结果不一致：%+v vs %+v", first, second)
		}
		if len(first) != 1 {
			t.Fatalf("uniform set_damage 产出 %d 个堆栈, want 1", len(first))
		}
		low := int32(0.25 * float64(maxLootDamage))
		high := int32(0.75 * float64(maxLootDamage))
		if first[0].Damage < low || first[0].Damage > high {
			t.Fatalf("uniform 0.25..0.75 损耗 = %d, want [%d,%d]", first[0].Damage, low, high)
		}
	})
}

// TestRollLootTableSetDamageSkipsNonDamageable 验证无耐久上限的物品保持
// 未损耗，而不是写入非法 Damage 组件。
func TestRollLootTableSetDamageSkipsNonDamageable(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 1,
			"entries": [{
				"type": "minecraft:item",
				"name": "minecraft:apple",
				"functions": [{"function": "minecraft:set_damage", "damage": 1}]
			}]
		}]
	}`)
	got := rollLootTable(newRollTestServer(1), table, lootRollContext{})
	want := []item.Stack{mustRollItem(t, "minecraft:apple", 1)}
	if !item.EqualStacks(got, want) {
		t.Fatalf("不可损坏物品的 set_damage = %+v, want %+v", got, want)
	}
}

// TestRollLootTableEntityProperties 验证 type、flags.is_on_fire、
// type_specific.type 与未知谓词键的保守判定。
func TestRollLootTableEntityProperties(t *testing.T) {
	t.Run("type", func(t *testing.T) {
		table := mustParseEntityPropertiesTable(t, `{"type": "minecraft:zombie"}`)
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{EntityType: "minecraft:zombie"}); len(got) != 1 {
			t.Fatalf("type 匹配产出 %d 个堆栈, want 1", len(got))
		}
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{EntityType: "minecraft:skeleton"}); len(got) != 0 {
			t.Fatalf("type 不匹配产出 %+v, want 空", got)
		}
	})

	t.Run("on fire", func(t *testing.T) {
		table := mustParseEntityPropertiesTable(t, `{"flags": {"is_on_fire": true}}`)
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{OnFire: true}); len(got) != 1 {
			t.Fatalf("is_on_fire=true 且实体着火产出 %d 个堆栈, want 1", len(got))
		}
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{OnFire: false}); len(got) != 0 {
			t.Fatalf("is_on_fire=true 且实体未着火产出 %+v, want 空", got)
		}
	})

	t.Run("on fire false", func(t *testing.T) {
		table := mustParseEntityPropertiesTable(t, `{"flags": {"is_on_fire": false}}`)
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{OnFire: false}); len(got) != 1 {
			t.Fatalf("is_on_fire=false 且实体未着火产出 %d 个堆栈, want 1", len(got))
		}
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{OnFire: true}); len(got) != 0 {
			t.Fatalf("is_on_fire=false 且实体着火产出 %+v, want 空", got)
		}
	})

	t.Run("type specific", func(t *testing.T) {
		table := mustParseEntityPropertiesTable(t, `{"type_specific": {"type": "minecraft:player"}}`)
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{EntityType: "minecraft:player"}); len(got) != 1 {
			t.Fatalf("type_specific 匹配产出 %d 个堆栈, want 1", len(got))
		}
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{EntityType: "minecraft:zombie"}); len(got) != 0 {
			t.Fatalf("type_specific 不匹配产出 %+v, want 空", got)
		}
	})

	t.Run("unknown predicate key", func(t *testing.T) {
		table := mustParseEntityPropertiesTable(t, `{"type": "minecraft:zombie", "unknown": true}`)
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{EntityType: "minecraft:zombie"}); len(got) != 0 {
			t.Fatalf("未知谓词键产出 %+v, want 空", got)
		}
	})

	t.Run("missing predicate", func(t *testing.T) {
		table := mustParseRollTable(t, `{
			"pools": [{
				"rolls": 1,
				"conditions": [{"condition": "minecraft:entity_properties"}],
				"entries": [{"type": "minecraft:item", "name": "minecraft:diamond"}]
			}]
		}`)
		if got := rollLootTable(newRollTestServer(1), table, lootRollContext{EntityType: "minecraft:zombie"}); len(got) != 0 {
			t.Fatalf("缺少 predicate 产出 %+v, want 空", got)
		}
	})
}

// TestRollLootTableEntityPropertiesPoolInterplay 验证池级 entity_properties
// 与 random_chance、条目级 killed_by_player、set_damage 的组合行为。
func TestRollLootTableEntityPropertiesPoolInterplay(t *testing.T) {
	table := mustParseRollTable(t, `{
		"pools": [{
			"rolls": 1,
			"conditions": [
				{
					"condition": "minecraft:entity_properties",
					"predicate": {"type": "minecraft:zombie", "flags": {"is_on_fire": true}}
				},
				{"condition": "minecraft:random_chance", "chance": 1}
			],
			"entries": [{
				"type": "minecraft:item",
				"name": "minecraft:iron_sword",
				"conditions": [{"condition": "minecraft:killed_by_player"}],
				"functions": [{
					"function": "minecraft:set_damage",
					"damage": {"type": "minecraft:uniform", "min": 0.2, "max": 0.2}
				}]
			}]
		}]
	}`)

	sword := mustRollItem(t, "minecraft:iron_sword", 1)
	maxDamage, ok := registry.MaxDamage(sword.ItemID)
	if !ok || maxDamage < 2 {
		t.Fatalf("iron_sword 最大耐久 = %d (ok=%v), want >= 2", maxDamage, ok)
	}
	sword.Damage = int32(0.2 * float64(maxDamage-1))

	got := rollLootTable(newRollTestServer(1), table, lootRollContext{
		KilledByPlayer: true,
		OnFire:         true,
		EntityType:     "minecraft:zombie",
	})
	if !item.EqualStacks(got, []item.Stack{sword}) {
		t.Fatalf("全部条件满足 = %+v, want %+v", got, sword)
	}

	if got := rollLootTable(newRollTestServer(1), table, lootRollContext{
		KilledByPlayer: false,
		OnFire:         true,
		EntityType:     "minecraft:zombie",
	}); len(got) != 0 {
		t.Fatalf("killed_by_player=false 产出 %+v, want 空", got)
	}
	if got := rollLootTable(newRollTestServer(1), table, lootRollContext{
		KilledByPlayer: true,
		OnFire:         false,
		EntityType:     "minecraft:zombie",
	}); len(got) != 0 {
		t.Fatalf("未着火产出 %+v, want 空", got)
	}
	if got := rollLootTable(newRollTestServer(1), table, lootRollContext{
		KilledByPlayer: true,
		OnFire:         true,
		EntityType:     "minecraft:skeleton",
	}); len(got) != 0 {
		t.Fatalf("类型不匹配产出 %+v, want 空", got)
	}
}
