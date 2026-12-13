//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"testing"

	"gmcs/internal/registry"
)

// 本文件覆盖 F28 战利品表函数/条件的同子系统补全：
// set_count.add、set_damage.add、enchant_randomly 的 options 标签、
// set_name 与 survives_explosion。原版依据来自 1.21.11 官方服务端
// 数据文件与反编译类语义：SetCountFunction/SetItemDamageFunction 的
// add 字段、EnchantRandomlyFunction 的 HolderSet options、
// SetNameFunction 的 custom_name 目标、LootItemSurvivesExplosionCondition
// 的 1/radius 概率（官方 blocks/*.json 使用 minecraft:survives_explosion）。

// f28LootItemTable 生成只含一个物品条目、给定函数列表的战利品表。
func f28LootItemTable(t *testing.T, itemName, functionsJSON string) lootTable {
	t.Helper()
	return mustParseRollTable(t, fmt.Sprintf(`{
		"pools": [{
			"rolls": 1,
			"entries": [{
				"type": "minecraft:item",
				"name": %q,
				"functions": %s
			}]
		}]
	}`, itemName, functionsJSON))
}

// f28LootConditionTable 生成只含一个苹果条目、给定池条件的战利品表。
func f28LootConditionTable(t *testing.T, conditionsJSON string) lootTable {
	t.Helper()
	return mustParseRollTable(t, fmt.Sprintf(`{
		"pools": [{
			"rolls": 1,
			"conditions": %s,
			"entries": [{"type": "minecraft:item", "name": "minecraft:apple"}]
		}]
	}`, conditionsJSON))
}

// TestF28LootSetCountAdd 验证 set_count 的 add 语义：add=true 累加到
// 现有数量（原版 SetCountFunction：setCount(getCount() + count)），
// 缺省/false 仍替换，count=0 且 add=true 时保持现有数量。
func TestF28LootSetCountAdd(t *testing.T) {
	apple := mustRollItem(t, "minecraft:apple", 1)
	cases := []struct {
		name      string
		functions string
		want      int32
		empty     bool
	}{
		{
			name:      "add to entry count",
			functions: `[{"function": "minecraft:set_count", "count": 3, "add": true}]`,
			want:      4,
		},
		{
			name:      "add after replace",
			functions: `[{"function": "minecraft:set_count", "count": 5}, {"function": "minecraft:set_count", "count": 2, "add": true}]`,
			want:      7,
		},
		{
			name:      "add zero keeps count",
			functions: `[{"function": "minecraft:set_count", "count": 0, "add": true}]`,
			want:      1,
		},
		{
			name:      "replace without add",
			functions: `[{"function": "minecraft:set_count", "count": 5}, {"function": "minecraft:set_count", "count": 2}]`,
			want:      2,
		},
		{
			name:      "zero without add empties",
			functions: `[{"function": "minecraft:set_count", "count": 0}]`,
			empty:     true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rollLootTable(newRollTestServer(11), f28LootItemTable(t, "minecraft:apple", tc.functions), lootRollContext{})
			if tc.empty {
				if len(got) != 0 {
					t.Fatalf("set_count 0 未加 add 产出 %+v, want 无掉落", got)
				}
				return
			}
			want := apple
			want.Count = tc.want
			if len(got) != 1 || !got[0].Equal(want) {
				t.Fatalf("set_count 结果 = %+v, want %+v", got, want)
			}
		})
	}
}

// TestF28LootSetDamageAdd 验证 set_damage 的 add 语义：把比例对应的
// 损耗累加到现有 Damage 上并夹取到 [0, maxDamage-1]；不可损坏物品不变。
func TestF28LootSetDamageAdd(t *testing.T) {
	pickaxe := mustRollItem(t, "minecraft:diamond_pickaxe", 1)
	maxDamage, ok := registry.MaxDamage(pickaxe.ItemID)
	if !ok || maxDamage < 4 {
		t.Fatalf("diamond_pickaxe 最大耐久 = %d (ok=%v), want >= 4", maxDamage, ok)
	}
	maxLootDamage := maxDamage - 1
	half := maxLootDamage / 2
	quarter := maxLootDamage / 4
	cases := []struct {
		name      string
		functions string
		want      int32
	}{
		{
			name:      "add half to undamaged",
			functions: `[{"function": "minecraft:set_damage", "damage": 0.5, "add": true}]`,
			want:      half,
		},
		{
			name:      "add quarter after set",
			functions: `[{"function": "minecraft:set_damage", "damage": 0.5}, {"function": "minecraft:set_damage", "damage": 0.25, "add": true}]`,
			want:      half + quarter,
		},
		{
			name:      "add one clamps",
			functions: `[{"function": "minecraft:set_damage", "damage": 0.5}, {"function": "minecraft:set_damage", "damage": 1, "add": true}]`,
			want:      maxLootDamage,
		},
		{
			name:      "add zero keeps damage",
			functions: `[{"function": "minecraft:set_damage", "damage": 0.5}, {"function": "minecraft:set_damage", "damage": 0, "add": true}]`,
			want:      half,
		},
		{
			name:      "add negative keeps damage",
			functions: `[{"function": "minecraft:set_damage", "damage": 0.5}, {"function": "minecraft:set_damage", "damage": -1, "add": true}]`,
			want:      half,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rollLootTable(newRollTestServer(17), f28LootItemTable(t, "minecraft:diamond_pickaxe", tc.functions), lootRollContext{})
			want := pickaxe
			want.Damage = tc.want
			if len(got) != 1 || !got[0].Equal(want) {
				t.Fatalf("set_damage add 结果 = %+v, want %+v", got, want)
			}
		})
	}

	t.Run("non damageable unchanged", func(t *testing.T) {
		got := rollLootTable(newRollTestServer(17), f28LootItemTable(t, "minecraft:apple", `[{"function": "minecraft:set_damage", "damage": 0.5, "add": true}]`), lootRollContext{})
		want := mustRollItem(t, "minecraft:apple", 1)
		if len(got) != 1 || !got[0].Equal(want) {
			t.Fatalf("不可损坏物品 set_damage add = %+v, want %+v", got, want)
		}
	})
}

// TestF28LootEnchantRandomlyOptionsTag 验证 enchant_randomly 的 options
// 支持原版 HolderSet 顶层附魔标签（1.21.11 数据包常用
// "#minecraft:on_random_loot"）：标签成员展开、only_compatible 过滤与
// 未知标签的保守空候选。
func TestF28LootEnchantRandomlyOptionsTag(t *testing.T) {
	const tagName = "minecraft:on_random_loot"
	tagEntries := registry.SyncTagEntries("minecraft:enchantment", tagName)
	if len(tagEntries) == 0 {
		t.Fatalf("附魔标签 %s 没有成员", tagName)
	}
	inTag := make(map[int32]bool, len(tagEntries))
	for _, id := range tagEntries {
		inTag[id] = true
	}

	t.Run("options tag expands", func(t *testing.T) {
		ids, restricted := lootEnchantOptions(json.RawMessage(`"#` + tagName + `"`))
		if !restricted {
			t.Fatal("附魔标签应把候选集合标记为受限")
		}
		if len(ids) != len(tagEntries) {
			t.Fatalf("标签展开 %d 条, want %d", len(ids), len(tagEntries))
		}
		for i := range ids {
			if ids[i] != tagEntries[i] {
				t.Fatalf("标签展开第 %d 条 = %d, want %d", i, ids[i], tagEntries[i])
			}
		}
	})

	t.Run("book rolls only tag members", func(t *testing.T) {
		book := mustRollItem(t, "minecraft:enchanted_book", 1)
		table := f28LootItemTable(t, "minecraft:enchanted_book", `[{"function": "minecraft:enchant_randomly", "options": "#minecraft:on_random_loot"}]`)
		for seed := uint64(1); seed <= 16; seed++ {
			got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
			if len(got) != 1 || got[0].ItemID != book.ItemID {
				t.Fatalf("seed %d 结果 = %+v, want 1 本附魔书", seed, got)
			}
			if len(got[0].Enchantments) != 1 {
				t.Fatalf("seed %d 附魔书附魔数 = %d, want 1", seed, len(got[0].Enchantments))
			}
			entry := got[0].Enchantments[0]
			if !inTag[entry.ID] {
				t.Fatalf("seed %d 选中标签外附魔 %d", seed, entry.ID)
			}
			maxLevel, ok := registry.EnchantmentMaxLevel(entry.ID)
			if !ok || entry.Level < 1 || entry.Level > maxLevel {
				t.Fatalf("seed %d 附魔 %d 等级 = %d, want [1,%d] (ok=%v)", seed, entry.ID, entry.Level, maxLevel, ok)
			}
		}
	})

	t.Run("only compatible filters tag on plain item", func(t *testing.T) {
		sword := mustRollItem(t, "minecraft:diamond_sword", 1)
		table := f28LootItemTable(t, "minecraft:diamond_sword", `[{"function": "minecraft:enchant_randomly", "options": "#minecraft:on_random_loot"}]`)
		for seed := uint64(1); seed <= 16; seed++ {
			got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
			if len(got) != 1 || got[0].ItemID != sword.ItemID {
				t.Fatalf("seed %d 结果 = %+v, want 1 把钻石剑", seed, got)
			}
			if len(got[0].Enchantments) != 1 {
				t.Fatalf("seed %d 钻石剑附魔数 = %d, want 1", seed, len(got[0].Enchantments))
			}
			entry := got[0].Enchantments[0]
			if !inTag[entry.ID] {
				t.Fatalf("seed %d 选中标签外附魔 %d", seed, entry.ID)
			}
			if !registry.EnchantmentSupported(entry.ID, sword.ItemID) {
				t.Fatalf("seed %d 选中不兼容附魔 %d", seed, entry.ID)
			}
		}
	})

	t.Run("unknown tag yields no enchantment", func(t *testing.T) {
		table := f28LootItemTable(t, "minecraft:diamond_sword", `[{"function": "minecraft:enchant_randomly", "options": "#minecraft:f28_loot_missing_tag"}]`)
		got := rollLootTable(newRollTestServer(3), table, lootRollContext{})
		if len(got) != 1 || len(got[0].Enchantments) != 0 {
			t.Fatalf("未知标签结果 = %+v, want 未附魔的钻石剑", got)
		}
	})
}

// TestF28LootSetName 验证 set_name 的 custom_name 纯文本近似：对象/字符串
// 文本组件写入 CustomName，样式键忽略；item_name 目标、entity 名称来源、
// translate 组件与空名称保持原堆栈。
func TestF28LootSetName(t *testing.T) {
	apple := mustRollItem(t, "minecraft:apple", 1)
	cases := []struct {
		name     string
		function string
		want     string
	}{
		{
			name:     "object text",
			function: `{"function": "minecraft:set_name", "name": {"text": "Diamond"}}`,
			want:     "Diamond",
		},
		{
			name:     "plain string",
			function: `{"function": "minecraft:set_name", "name": "Gem"}`,
			want:     "Gem",
		},
		{
			name:     "styled text approximation",
			function: `{"function": "minecraft:set_name", "name": {"text": "Red", "color": "red", "bold": true}}`,
			want:     "Red",
		},
		{
			name:     "explicit custom name target",
			function: `{"function": "minecraft:set_name", "name": {"text": "X"}, "target": "custom_name"}`,
			want:     "X",
		},
		{
			name:     "item name target ignored",
			function: `{"function": "minecraft:set_name", "name": {"text": "X"}, "target": "item_name"}`,
		},
		{
			name:     "entity source ignored",
			function: `{"function": "minecraft:set_name", "name": {"text": "X"}, "entity": "this"}`,
		},
		{
			name:     "translate component ignored",
			function: `{"function": "minecraft:set_name", "name": {"translate": "item.f28"}}`,
		},
		{
			name:     "empty name ignored",
			function: `{"function": "minecraft:set_name", "name": ""}`,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := rollLootTable(newRollTestServer(5), f28LootItemTable(t, "minecraft:apple", "["+tc.function+"]"), lootRollContext{})
			want := apple
			want.CustomName = tc.want
			if len(got) != 1 || !got[0].Equal(want) {
				t.Fatalf("set_name 结果 = %+v, want CustomName %q", got, tc.want)
			}
		})
	}
}

// TestF28LootSurvivesExplosion 验证 survives_explosion：上下文无爆炸半径
// 时恒通过且不消耗随机数；半径 r>0 时以 1/r 概率通过；非正半径按无参数
// 处理。固定种子的首个 nextFloat24 为 seed 1≈0.0092、seed 2≈0.5912。
func TestF28LootSurvivesExplosion(t *testing.T) {
	condition := lootCondition{
		Type: lootConditionSurvivesExplosion,
		Raw:  json.RawMessage(`{"condition": "minecraft:survives_explosion"}`),
	}

	t.Run("absent radius passes without rng", func(t *testing.T) {
		server := newRollTestServer(7)
		before := server.randState.Load()
		if !lootConditionPass(server, condition, lootRollContext{}) {
			t.Fatal("无爆炸半径时应恒通过")
		}
		if server.randState.Load() != before {
			t.Fatal("无爆炸半径时不应消耗随机数")
		}
	})

	t.Run("non-positive radius treated as absent", func(t *testing.T) {
		for _, radius := range []float64{0, -1} {
			server := newRollTestServer(7)
			before := server.randState.Load()
			if !lootConditionPass(server, condition, lootRollContext{ExplosionRadius: radius}) {
				t.Fatalf("半径 %v 应按无参数处理并恒通过", radius)
			}
			if server.randState.Load() != before {
				t.Fatalf("半径 %v 不应消耗随机数", radius)
			}
		}
	})

	t.Run("radius one always passes", func(t *testing.T) {
		if !lootConditionPass(newRollTestServer(7), condition, lootRollContext{ExplosionRadius: 1}) {
			t.Fatal("半径 1 的存活概率为 1，应恒通过")
		}
	})

	t.Run("radius two uses half chance", func(t *testing.T) {
		if !lootConditionPass(newRollTestServer(1), condition, lootRollContext{ExplosionRadius: 2}) {
			t.Fatal("seed 1 首个随机数 0.0092 <= 0.5，应通过")
		}
		if lootConditionPass(newRollTestServer(2), condition, lootRollContext{ExplosionRadius: 2}) {
			t.Fatal("seed 2 首个随机数 0.5912 > 0.5，应失败")
		}
	})

	t.Run("roll context integration", func(t *testing.T) {
		table := f28LootConditionTable(t, `[{"condition": "minecraft:survives_explosion"}]`)
		if got := rollLootTable(newRollTestServer(2), table, lootRollContext{}); len(got) != 1 {
			t.Fatalf("无爆炸半径掉落数 = %d, want 1", len(got))
		}
		if got := rollLootTable(newRollTestServer(2), table, lootRollContext{ExplosionRadius: 1e9}); len(got) != 0 {
			t.Fatalf("极大半径掉落数 = %d, want 0", len(got))
		}
		if got := rollLootTable(newRollTestServer(2), table, lootRollContext{ExplosionRadius: 1}); len(got) != 1 {
			t.Fatalf("半径 1 掉落数 = %d, want 1", len(got))
		}
	})
}
