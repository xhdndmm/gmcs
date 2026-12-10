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
	"gmcs/internal/world"
)

const testStoneBlockLootTableJSON = `{
  "type": "minecraft:block",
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

// writeLootDatapackFiles 在 <root>/datapacks 下写入测试数据包文件
// （key 为相对 datapacks 的路径）。
func writeLootDatapackFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(root, "datapacks", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// newLootDatapackTestServer 构造带临时世界目录、掉落物系统已启用的最小服务器。
func newLootDatapackTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	// 测试直接检查生成的掉落物实体；无玩家时不会发送实体数据包，
	// 因此无需依赖实体类型注册表即可启用掉落物入表。
	instance.itemsEnabled = true
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	return instance
}

// lootDropStacksAt 返回指定方块中心处的掉落物堆栈快照。
func lootDropStacksAt(t *testing.T, instance *Server, x, y, z int) []item.Stack {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var stacks []item.Stack
	for _, entity := range instance.items {
		if entity.X == float64(x)+0.5 && entity.Y == float64(y)+0.5 && entity.Z == float64(z)+0.5 {
			stacks = append(stacks, entity.Stack)
		}
	}
	return stacks
}

// stoneLootState 返回石头方块的状态 ID。
func stoneLootState(t *testing.T) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("缺少石头方块状态")
	}
	return state
}

// expectSingleLootDrop 断言掉落物只有一个指定物品/数量。
func expectSingleLootDrop(t *testing.T, stacks []item.Stack, wantItem string, wantCount int32) {
	t.Helper()
	if len(stacks) != 1 {
		t.Fatalf("掉落物 = %+v，want 1 个堆栈", stacks)
	}
	name, ok := registry.ItemName(stacks[0].ItemID)
	if !ok || name != wantItem || stacks[0].Count != wantCount {
		t.Fatalf("掉落物 = %s x%d，want %s x%d", name, stacks[0].Count, wantItem, wantCount)
	}
}

// TestLoadLootTableDatapackRegistersBlockTables 验证数据包扫描路径、ID 命名
// 与缺失 datapacks 目录的处理。
func TestLoadLootTableDatapackRegistersBlockTables(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/blocks/stone.json":  testStoneBlockLootTableJSON,
		"test_pack/data/custom/loot_table/blocks/deep/ore.json":  testStoneBlockLootTableJSON,
		"test_pack/data/minecraft/loot_table/blocks/empty.json":  `{"pools": [{"rolls": 1, "entries": []}]}`,
		"test_pack/data/minecraft/loot_table/blocks/ignored.zip": `not a loot table`,
	})
	if err := instance.loadLootTableDatapack(instance.config.WorldDir); err != nil {
		t.Fatalf("loadLootTableDatapack: %v", err)
	}
	if _, ok := instance.lootTableByID("minecraft:blocks/stone"); !ok {
		t.Fatal("未注册 minecraft:blocks/stone")
	}
	if _, ok := instance.lootTableByID("blocks/stone"); !ok {
		t.Fatal("无命名空间的 blocks/stone 未规范化")
	}
	if _, ok := instance.lootTableByID("custom:blocks/deep/ore"); !ok {
		t.Fatal("未注册 custom:blocks/deep/ore")
	}
	if _, ok := instance.lootTableByID("minecraft:blocks/dirt"); ok {
		t.Fatal("未定义的 minecraft:blocks/dirt 不应注册")
	}
	if err := instance.loadLootTableDatapack(t.TempDir()); err != nil {
		t.Fatalf("缺失 datapacks 目录应视为空注册表：%v", err)
	}
}

// TestBlockLootTableID 验证方块名到战利品表 ID 的规范化。
func TestBlockLootTableID(t *testing.T) {
	cases := []struct {
		block string
		want  string
	}{
		{"minecraft:stone", "minecraft:blocks/stone"},
		{"stone", "minecraft:blocks/stone"},
		{"custom:block", "custom:blocks/block"},
	}
	for _, tc := range cases {
		if got := blockLootTableID(tc.block); got != tc.want {
			t.Fatalf("blockLootTableID(%q) = %q, want %q", tc.block, got, tc.want)
		}
	}
}

// TestBlockBreakUsesDatapackLootTable 验证破坏石头时使用数据包的
// minecraft:blocks/stone 表，而不是硬编码的圆石掉落。
func TestBlockBreakUsesDatapackLootTable(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/blocks/stone.json": testStoneBlockLootTableJSON,
	})
	if err := instance.loadLootTableDatapack(instance.config.WorldDir); err != nil {
		t.Fatalf("loadLootTableDatapack: %v", err)
	}
	const x, y, z = 8, 70, 8
	instance.dropBlockItem(world.DimensionOverworld, stoneLootState(t), x, y, z, item.Empty())
	expectSingleLootDrop(t, lootDropStacksAt(t, instance, x, y, z), "minecraft:emerald", 3)
}

// TestBlockBreakWithoutDatapackTableUsesHardcodedDrops 验证没有对应战利品表
// 的方块继续使用硬编码掉落。
func TestBlockBreakWithoutDatapackTableUsesHardcodedDrops(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/blocks/dirt.json": testStoneBlockLootTableJSON,
	})
	if err := instance.loadLootTableDatapack(instance.config.WorldDir); err != nil {
		t.Fatalf("loadLootTableDatapack: %v", err)
	}
	const x, y, z = 9, 70, 9
	instance.dropBlockItem(world.DimensionOverworld, stoneLootState(t), x, y, z, item.Empty())
	expectSingleLootDrop(t, lootDropStacksAt(t, instance, x, y, z), "minecraft:cobblestone", 1)
}

// TestLoadLootTableDatapackMalformedJSONKeepsFallback 验证非法 JSON 返回错误、
// 不注册该表，且破坏方块仍回退到硬编码掉落。
func TestLoadLootTableDatapackMalformedJSONKeepsFallback(t *testing.T) {
	instance := newLootDatapackTestServer(t)
	writeLootDatapackFiles(t, instance.config.WorldDir, map[string]string{
		"test_pack/data/minecraft/loot_table/blocks/stone.json": `{"pools": [`,
	})
	if err := instance.loadLootTableDatapack(instance.config.WorldDir); err == nil {
		t.Fatal("非法 JSON 应返回错误")
	}
	if _, ok := instance.lootTableByID("minecraft:blocks/stone"); ok {
		t.Fatal("解析失败的表不应注册")
	}
	const x, y, z = 10, 70, 10
	instance.dropBlockItem(world.DimensionOverworld, stoneLootState(t), x, y, z, item.Empty())
	expectSingleLootDrop(t, lootDropStacksAt(t, instance, x, y, z), "minecraft:cobblestone", 1)
}
