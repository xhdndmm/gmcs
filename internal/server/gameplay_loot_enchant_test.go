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

// 本文件覆盖战利品函数 minecraft:enchant_randomly 的抽取语义。

// mustParseEnchantRandomlyTable 生成只含一个物品条目、给定函数列表的战利品表。
func mustParseEnchantRandomlyTable(t *testing.T, itemName, functionsJSON string) lootTable {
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

// mustLootEnchantmentID 返回附魔注册表 ID（附魔不存在时终止测试）。
func mustLootEnchantmentID(t *testing.T, name string) int32 {
	t.Helper()
	id, ok := registry.EnchantmentID(name)
	if !ok {
		t.Fatalf("未知附魔 %q", name)
	}
	return id
}

// checkLootEnchantRandomlyLevel 断言等级落在附魔的 [1, max_level] 区间内。
func checkLootEnchantRandomlyLevel(t *testing.T, enchantID, level int32) {
	t.Helper()
	maxLevel, ok := registry.EnchantmentMaxLevel(enchantID)
	if !ok || maxLevel < 1 {
		t.Fatalf("附魔 %d 最大等级 = %d (ok=%v)", enchantID, maxLevel, ok)
	}
	if level < 1 || level > maxLevel {
		t.Fatalf("附魔 %d 等级 = %d, want [1,%d]", enchantID, level, maxLevel)
	}
}

// TestRollLootTableEnchantRandomlyAppliesEnchantment 验证函数会给产物附加
// 选项中的附魔，等级在最大等级内，且物品与数量保持不变。
func TestRollLootTableEnchantRandomlyAppliesEnchantment(t *testing.T) {
	sword := mustRollItem(t, "minecraft:diamond_sword", 1)
	sharpness := mustLootEnchantmentID(t, "minecraft:sharpness")
	table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
		"function": "minecraft:enchant_randomly",
		"options": ["minecraft:sharpness"]
	}]`)

	for seed := uint64(1); seed <= 16; seed++ {
		got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
		if len(got) != 1 {
			t.Fatalf("seed %d: 产出 %d 个堆栈, want 1", seed, len(got))
		}
		stack := got[0]
		if stack.ItemID != sword.ItemID || stack.Count != sword.Count {
			t.Fatalf("seed %d: 物品 = %d×%d, want %d×%d",
				seed, stack.ItemID, stack.Count, sword.ItemID, sword.Count)
		}
		if len(stack.Enchantments) != 1 || stack.Enchantments[0].ID != sharpness {
			t.Fatalf("seed %d: 附魔 = %+v, want 只有 sharpness(%d)", seed, stack.Enchantments, sharpness)
		}
		checkLootEnchantRandomlyLevel(t, sharpness, stack.Enchantments[0].Level)
	}
}

// TestRollLootTableEnchantRandomlyKeepsEnchantmentsSorted 验证多次附加附魔后
// item.Stack.Enchantments 仍按附魔 ID 升序（sharpness 33 < unbreaking 40）。
func TestRollLootTableEnchantRandomlyKeepsEnchantmentsSorted(t *testing.T) {
	sharpness := mustLootEnchantmentID(t, "minecraft:sharpness")
	unbreaking := mustLootEnchantmentID(t, "minecraft:unbreaking")
	if sharpness >= unbreaking {
		t.Fatalf("测试前提不成立：sharpness(%d) 应小于 unbreaking(%d)", sharpness, unbreaking)
	}
	table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[
		{"function": "minecraft:enchant_randomly", "options": ["minecraft:unbreaking"]},
		{"function": "minecraft:enchant_randomly", "options": ["minecraft:sharpness"]}
	]`)

	got := rollLootTable(newRollTestServer(11), table, lootRollContext{})
	if len(got) != 1 || len(got[0].Enchantments) != 2 {
		t.Fatalf("产出 = %+v, want 1 个带 2 条附魔的堆栈", got)
	}
	first, second := got[0].Enchantments[0], got[0].Enchantments[1]
	if first.ID != sharpness || second.ID != unbreaking {
		t.Fatalf("附魔 = %+v, want 按 ID 升序的 sharpness(%d)、unbreaking(%d)",
			got[0].Enchantments, sharpness, unbreaking)
	}
	checkLootEnchantRandomlyLevel(t, sharpness, first.Level)
	checkLootEnchantRandomlyLevel(t, unbreaking, second.Level)
}

// TestRollLootTableEnchantRandomlyOptionsRestricted 验证候选集合被 options
// 限制：aqua_affinity 只支持头盔，only_compatible=false 时落到剑上也必须
// 恰好是该附魔，不能从全部附魔中随机。
func TestRollLootTableEnchantRandomlyOptionsRestricted(t *testing.T) {
	sword := mustRollItem(t, "minecraft:diamond_sword", 1)
	aquaAffinity := mustLootEnchantmentID(t, "minecraft:aqua_affinity")
	table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
		"function": "minecraft:enchant_randomly",
		"options": ["minecraft:aqua_affinity"],
		"only_compatible": false
	}]`)

	for seed := uint64(1); seed <= 8; seed++ {
		got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
		if len(got) != 1 || got[0].ItemID != sword.ItemID {
			t.Fatalf("seed %d: 产出 = %+v, want 1 把剑", seed, got)
		}
		if len(got[0].Enchantments) != 1 || got[0].Enchantments[0].ID != aquaAffinity {
			t.Fatalf("seed %d: 附魔 = %+v, want 只有 aqua_affinity(%d)",
				seed, got[0].Enchantments, aquaAffinity)
		}
		checkLootEnchantRandomlyLevel(t, aquaAffinity, got[0].Enchantments[0].Level)
	}

	// 多选项中与剑不兼容的 aqua_affinity 会被默认的 only_compatible 过滤，
	// 结果只能落在 sharpness/unbreaking 上。
	sharpness := mustLootEnchantmentID(t, "minecraft:sharpness")
	unbreaking := mustLootEnchantmentID(t, "minecraft:unbreaking")
	mixed := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
		"function": "minecraft:enchant_randomly",
		"options": ["minecraft:sharpness", "minecraft:aqua_affinity", "minecraft:unbreaking"]
	}]`)
	for seed := uint64(1); seed <= 32; seed++ {
		got := rollLootTable(newRollTestServer(seed), mixed, lootRollContext{})
		if len(got) != 1 || len(got[0].Enchantments) != 1 {
			t.Fatalf("seed %d: 产出 = %+v, want 1 个带 1 条附魔的堆栈", seed, got)
		}
		entry := got[0].Enchantments[0]
		if entry.ID != sharpness && entry.ID != unbreaking {
			t.Fatalf("seed %d: 附魔 ID = %d, want sharpness(%d) 或 unbreaking(%d)",
				seed, entry.ID, sharpness, unbreaking)
		}
		checkLootEnchantRandomlyLevel(t, entry.ID, entry.Level)
	}
}

// TestRollLootTableEnchantRandomlyOnlyCompatible 验证 only_compatible 的
// 两种取值：默认 true 过滤掉物品不支持（supported_items 不含该物品）的
// 附魔；false 时跳过过滤并施加该附魔。
func TestRollLootTableEnchantRandomlyOnlyCompatible(t *testing.T) {
	aquaAffinity := mustLootEnchantmentID(t, "minecraft:aqua_affinity")
	sword := mustRollItem(t, "minecraft:diamond_sword", 1)

	t.Run("default true leaves incompatible item unchanged", func(t *testing.T) {
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
			"function": "minecraft:enchant_randomly",
			"options": ["minecraft:aqua_affinity"]
		}]`)
		for seed := uint64(1); seed <= 8; seed++ {
			got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
			if !item.EqualStacks(got, []item.Stack{sword}) {
				t.Fatalf("seed %d: 产出 = %+v, want 未附魔的剑 %+v", seed, got, sword)
			}
		}
	})

	t.Run("explicit false applies incompatible enchantment", func(t *testing.T) {
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
			"function": "minecraft:enchant_randomly",
			"options": ["minecraft:aqua_affinity"],
			"only_compatible": false
		}]`)
		got := rollLootTable(newRollTestServer(3), table, lootRollContext{})
		if len(got) != 1 || len(got[0].Enchantments) != 1 ||
			got[0].Enchantments[0].ID != aquaAffinity {
			t.Fatalf("产出 = %+v, want 只带 aqua_affinity(%d) 的剑", got, aquaAffinity)
		}
		checkLootEnchantRandomlyLevel(t, aquaAffinity, got[0].Enchantments[0].Level)
	})

	t.Run("true keeps compatible enchantment", func(t *testing.T) {
		sharpness := mustLootEnchantmentID(t, "minecraft:sharpness")
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
			"function": "minecraft:enchant_randomly",
			"options": ["minecraft:sharpness"],
			"only_compatible": true
		}]`)
		got := rollLootTable(newRollTestServer(5), table, lootRollContext{})
		if len(got) != 1 || len(got[0].Enchantments) != 1 ||
			got[0].Enchantments[0].ID != sharpness {
			t.Fatalf("产出 = %+v, want 只带 sharpness(%d) 的剑", got, sharpness)
		}
		checkLootEnchantRandomlyLevel(t, sharpness, got[0].Enchantments[0].Level)
	})
}

// TestRollLootTableEnchantRandomlySkipsUnknownOptions 验证未知附魔选项被跳过
// 而不是导致 panic 或整表失败；全部选项未知/形状不受支持时不修改堆栈。
func TestRollLootTableEnchantRandomlySkipsUnknownOptions(t *testing.T) {
	sword := mustRollItem(t, "minecraft:diamond_sword", 1)
	sharpness := mustLootEnchantmentID(t, "minecraft:sharpness")

	t.Run("all unknown leaves item unchanged", func(t *testing.T) {
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
			"function": "minecraft:enchant_randomly",
			"options": ["minecraft:not_a_real_enchantment"]
		}]`)
		got := rollLootTable(newRollTestServer(3), table, lootRollContext{})
		if !item.EqualStacks(got, []item.Stack{sword}) {
			t.Fatalf("产出 = %+v, want 未附魔的剑 %+v", got, sword)
		}
	})

	t.Run("unknown skipped known used", func(t *testing.T) {
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
			"function": "minecraft:enchant_randomly",
			"options": ["minecraft:not_a_real_enchantment", "minecraft:sharpness"]
		}]`)
		got := rollLootTable(newRollTestServer(7), table, lootRollContext{})
		if len(got) != 1 || len(got[0].Enchantments) != 1 ||
			got[0].Enchantments[0].ID != sharpness {
			t.Fatalf("产出 = %+v, want 只带 sharpness(%d) 的剑", got, sharpness)
		}
		checkLootEnchantRandomlyLevel(t, sharpness, got[0].Enchantments[0].Level)
	})

	// 附魔标签字符串（#minecraft:curse）按原版 HolderSet 展开，只能得到
	// 绑定诅咒/消失诅咒之一；不能退化为“从全部附魔中随机”。
	t.Run("tag options expand to curse members", func(t *testing.T) {
		binding, ok := registry.EnchantmentID("minecraft:binding_curse")
		if !ok {
			t.Fatal("缺少 binding curse")
		}
		vanishing, ok := registry.EnchantmentID("minecraft:vanishing_curse")
		if !ok {
			t.Fatal("缺少 vanishing curse")
		}
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
			"function": "minecraft:enchant_randomly",
			"options": "#minecraft:curse"
		}]`)
		got := rollLootTable(newRollTestServer(3), table, lootRollContext{})
		if len(got) != 1 || len(got[0].Enchantments) != 1 ||
			(got[0].Enchantments[0].ID != binding && got[0].Enchantments[0].ID != vanishing) {
			t.Fatalf("产出 = %+v, want 只带一个 curse 附魔", got)
		}
	})
}

// TestRollLootTableEnchantRandomlyLeavesNonEnchantableItem 验证不可附魔物品
// （石头不受任何附魔的 supported_items 支持）在缺省选项下保持原样。
func TestRollLootTableEnchantRandomlyLeavesNonEnchantableItem(t *testing.T) {
	stone := mustRollItem(t, "minecraft:stone", 1)
	table := mustParseEnchantRandomlyTable(t, "minecraft:stone", `[{
		"function": "minecraft:enchant_randomly"
	}]`)
	for seed := uint64(1); seed <= 8; seed++ {
		got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
		if !item.EqualStacks(got, []item.Stack{stone}) {
			t.Fatalf("seed %d: 产出 = %+v, want 未附魔的石头 %+v", seed, got, stone)
		}
	}
}

// TestRollLootTableEnchantRandomlyLevelWithinBounds 验证随机等级始终落在
// [1, max_level]：多级附魔（efficiency，max 5）覆盖区间，单级附魔
// （mending，max 1）恒为 1。
func TestRollLootTableEnchantRandomlyLevelWithinBounds(t *testing.T) {
	t.Run("multi-level enchantment", func(t *testing.T) {
		efficiency := mustLootEnchantmentID(t, "minecraft:efficiency")
		maxLevel, ok := registry.EnchantmentMaxLevel(efficiency)
		if !ok || maxLevel < 2 {
			t.Fatalf("efficiency 最大等级 = %d (ok=%v), want >= 2", maxLevel, ok)
		}
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_pickaxe", `[{
			"function": "minecraft:enchant_randomly",
			"options": ["minecraft:efficiency"]
		}]`)
		for seed := uint64(1); seed <= 64; seed++ {
			got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
			if len(got) != 1 || len(got[0].Enchantments) != 1 ||
				got[0].Enchantments[0].ID != efficiency {
				t.Fatalf("seed %d: 产出 = %+v, want 只带 efficiency(%d) 的镐",
					seed, got, efficiency)
			}
			checkLootEnchantRandomlyLevel(t, efficiency, got[0].Enchantments[0].Level)
		}
	})

	t.Run("single-level enchantment", func(t *testing.T) {
		mending := mustLootEnchantmentID(t, "minecraft:mending")
		maxLevel, ok := registry.EnchantmentMaxLevel(mending)
		if !ok || maxLevel != 1 {
			t.Fatalf("mending 最大等级 = %d (ok=%v), want 1", maxLevel, ok)
		}
		table := mustParseEnchantRandomlyTable(t, "minecraft:diamond_sword", `[{
			"function": "minecraft:enchant_randomly",
			"options": ["minecraft:mending"]
		}]`)
		for seed := uint64(1); seed <= 16; seed++ {
			got := rollLootTable(newRollTestServer(seed), table, lootRollContext{})
			if len(got) != 1 || len(got[0].Enchantments) != 1 ||
				got[0].Enchantments[0].ID != mending {
				t.Fatalf("seed %d: 产出 = %+v, want 只带 mending(%d) 的剑",
					seed, got, mending)
			}
			if level := got[0].Enchantments[0].Level; level != 1 {
				t.Fatalf("seed %d: mending 等级 = %d, want 1", seed, level)
			}
		}
	})
}

// TestRollLootTableEnchantRandomlyTransmutesBook 验证普通书与原版一致先转换
// 为附魔书（使用 stored_enchantments 组件），再附加任意附魔。
func TestRollLootTableEnchantRandomlyTransmutesBook(t *testing.T) {
	enchantedBook := mustRollItem(t, "minecraft:enchanted_book", 1)
	sharpness := mustLootEnchantmentID(t, "minecraft:sharpness")
	table := mustParseEnchantRandomlyTable(t, "minecraft:book", `[{
		"function": "minecraft:enchant_randomly",
		"options": ["minecraft:sharpness"]
	}]`)

	got := rollLootTable(newRollTestServer(9), table, lootRollContext{})
	if len(got) != 1 {
		t.Fatalf("产出 %d 个堆栈, want 1", len(got))
	}
	stack := got[0]
	if stack.ItemID != enchantedBook.ItemID {
		t.Fatalf("物品 ID = %d, want 附魔书(%d)", stack.ItemID, enchantedBook.ItemID)
	}
	if !registry.HasStoredEnchantments(stack.ItemID) {
		t.Fatalf("物品 %d 应携带 stored_enchantments 组件", stack.ItemID)
	}
	if len(stack.Enchantments) != 1 || stack.Enchantments[0].ID != sharpness {
		t.Fatalf("附魔 = %+v, want 只有 sharpness(%d)", stack.Enchantments, sharpness)
	}
	checkLootEnchantRandomlyLevel(t, sharpness, stack.Enchantments[0].Level)
}
