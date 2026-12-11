//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const testZombieEntityLootTableJSON = `{
  "type": "minecraft:entity",
  "pools": [
    {
      "rolls": 1,
      "entries": [
        {
          "type": "minecraft:item",
          "name": "minecraft:emerald",
          "functions": [
            {"function": "minecraft:set_count", "count": 3}
          ]
        }
      ]
    }
  ]
}`

// testZombieKilledByPlayerLuckLootTableJSON 只在 killed_by_player 时抽取，
// bonus_rolls 随 luck 增加抽取次数（rolls 1 + floor(1*luck)）。
const testZombieKilledByPlayerLuckLootTableJSON = `{
  "type": "minecraft:entity",
  "pools": [
    {
      "rolls": 1,
      "bonus_rolls": 1,
      "conditions": [
        {"condition": "minecraft:killed_by_player"}
      ],
      "entries": [
        {"type": "minecraft:item", "name": "minecraft:diamond"}
      ]
    }
  ]
}`

// TestMobLootTableID 验证生物名到实体战利品表 id 的规范化。
func TestMobLootTableID(t *testing.T) {
	cases := []struct {
		mob  string
		want string
	}{
		{"minecraft:zombie", "minecraft:entities/zombie"},
		{"zombie", "minecraft:entities/zombie"},
		{"custom:beast", "custom:entities/beast"},
	}
	for _, tc := range cases {
		if got := mobLootTableID(tc.mob); got != tc.want {
			t.Fatalf("mobLootTableID(%q) = %q, want %q", tc.mob, got, tc.want)
		}
	}
}

// TestMobDeathUsesRegisteredEntityLootTable 验证数据包的
// minecraft:entities/zombie 表完全替代僵尸的硬编码掉落。
func TestMobDeathUsesRegisteredEntityLootTable(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/entities/zombie.json": testZombieEntityLootTableJSON,
	})
	const x, y, z = 8, 70, 8
	instance.dropMobLoot(mobZombie, world.DimensionOverworld, x, y, z, 0, false, true)
	expectSingleLootDrop(t, mobLootStacksAt(t, instance, x, y, z), "minecraft:emerald", 3)
}

// TestMobDeathWithoutEntityLootTableUsesHardcodedDrops 验证没有对应实体
// 战利品表的生物继续使用硬编码掉落。
func TestMobDeathWithoutEntityLootTableUsesHardcodedDrops(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/entities/zombie.json": testZombieEntityLootTableJSON,
	})
	const x, y, z = 9, 70, 9
	instance.dropMobLoot(mobPig, world.DimensionOverworld, x, y, z, 0, false, false)
	expectHardcodedPigLoot(t, instance, x, y, z)
}

// TestMobEntityLootTableKilledByPlayerAndLuckContext 验证抽取实体战利品表时
// 传入 killed_by_player 条件与抢夺等级（luck）。
func TestMobEntityLootTableKilledByPlayerAndLuckContext(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/entities/zombie.json": testZombieKilledByPlayerLuckLootTableJSON,
	})
	// 未经玩家击杀：killed_by_player 条件不满足，不产生掉落。
	const nx, ny, nz = 10, 70, 10
	instance.dropMobLoot(mobZombie, world.DimensionOverworld, nx, ny, nz, 2, false, false)
	if stacks := mobLootStacksAt(t, instance, nx, ny, nz); len(stacks) != 0 {
		t.Fatalf("未经玩家击杀的掉落物 = %+v，want 空", stacks)
	}
	// 玩家击杀且抢夺 II：1 + floor(1*2) = 3 次抽取，每次 1 个钻石。
	const kx, ky, kz = 11, 70, 11
	instance.dropMobLoot(mobZombie, world.DimensionOverworld, kx, ky, kz, 2, false, true)
	stacks := mobLootStacksAt(t, instance, kx, ky, kz)
	if len(stacks) != 3 {
		t.Fatalf("玩家击杀掉落堆栈数 = %d，want 3", len(stacks))
	}
	for _, stack := range stacks {
		name, ok := registry.ItemName(stack.ItemID)
		if !ok || name != "minecraft:diamond" || stack.Count != 1 {
			t.Fatalf("掉落物 = %s x%d，want minecraft:diamond x1", name, stack.Count)
		}
	}
}

// TestMobEntityLootTableMissingOrMalformedFallsBack 验证缺失 datapacks 目录
// 或数据包 JSON 损坏时回退到硬编码掉落。
func TestMobEntityLootTableMissingOrMalformedFallsBack(t *testing.T) {
	t.Run("missing datapack", func(t *testing.T) {
		instance := newLootDatapackTestServer(t)
		const x, y, z = 12, 70, 12
		instance.dropMobLoot(mobPig, world.DimensionOverworld, x, y, z, 0, false, false)
		expectHardcodedPigLoot(t, instance, x, y, z)
	})
	t.Run("malformed table", func(t *testing.T) {
		instance := newLootDatapackTestServer(t)
		writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
			"test_pack/data/minecraft/loot_table/entities/pig.json": `{"pools": [`,
		})
		const x, y, z = 13, 70, 13
		instance.dropMobLoot(mobPig, world.DimensionOverworld, x, y, z, 0, false, false)
		expectHardcodedPigLoot(t, instance, x, y, z)
	})
}

// TestMobEntityLootTableReplacesHardcodedDropsWithoutDuplicates 验证使用
// 战利品表时不会额外生成硬编码掉落（牛的皮革/牛肉）。原版牛的硬编码掉落
// 固定为两个堆栈，这里只应存在表产出的一个堆栈。
func TestMobEntityLootTableReplacesHardcodedDropsWithoutDuplicates(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/entities/cow.json": testZombieEntityLootTableJSON,
	})
	const x, y, z = 14, 70, 14
	instance.dropMobLoot(mobCow, world.DimensionOverworld, x, y, z, 0, false, false)
	expectSingleLootDrop(t, mobLootStacksAt(t, instance, x, y, z), "minecraft:emerald", 3)
}

// TestMobEntityLootTableRespectsDropRules 验证实体战利品表仍遵守 doMobLoot
// 与幼年动物不掉落规则。
func TestMobEntityLootTableRespectsDropRules(t *testing.T) {
	t.Run("doMobLoot disabled", func(t *testing.T) {
		instance := newLootDatapackTestServer(t)
		writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
			"test_pack/data/minecraft/loot_table/entities/zombie.json": testZombieEntityLootTableJSON,
		})
		instance.rules.doMobLoot.Store(false)
		const x, y, z = 15, 70, 15
		instance.dropMobLoot(mobZombie, world.DimensionOverworld, x, y, z, 0, false, true)
		if stacks := mobLootStacksAt(t, instance, x, y, z); len(stacks) != 0 {
			t.Fatalf("doMobLoot=false 时掉落物 = %+v，want 空", stacks)
		}
	})
	t.Run("baby animal", func(t *testing.T) {
		instance := newLootDatapackTestServer(t)
		writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
			"test_pack/data/minecraft/loot_table/entities/cow.json": testZombieEntityLootTableJSON,
		})
		const x, y, z = 16, 70, 16
		instance.dropMobLoot(mobCow, world.DimensionOverworld, x, y, z, 0, true, false)
		if stacks := mobLootStacksAt(t, instance, x, y, z); len(stacks) != 0 {
			t.Fatalf("幼年动物掉落物 = %+v，want 空", stacks)
		}
	})
}

// expectHardcodedPigLoot 断言猪的硬编码掉落（1–3 个猪排）。
func expectHardcodedPigLoot(t *testing.T, instance *Server, x, y, z int) {
	t.Helper()
	stacks := mobLootStacksAt(t, instance, x, y, z)
	if len(stacks) != 1 {
		t.Fatalf("掉落物 = %+v，want 1 个猪排堆栈", stacks)
	}
	name, ok := registry.ItemName(stacks[0].ItemID)
	if !ok || name != "minecraft:porkchop" || stacks[0].Count < 1 || stacks[0].Count > 3 {
		t.Fatalf("掉落物 = %s x%d，want minecraft:porkchop x1..3", name, stacks[0].Count)
	}
}

// mobLootStacksAt 返回指定生物死亡位置（水平坐标不变，Y 向上偏移 0.5）
// 的掉落物堆栈快照。
func mobLootStacksAt(t *testing.T, instance *Server, x, y, z int) []item.Stack {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var stacks []item.Stack
	for _, entity := range instance.items {
		if entity.X == float64(x) && entity.Y == float64(y)+0.5 && entity.Z == float64(z) {
			stacks = append(stacks, entity.Stack)
		}
	}
	return stacks
}
