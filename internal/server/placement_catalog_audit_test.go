//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sort"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestAll1166RegisteredBlocksWorldPlacementPersistenceAndDropsAudit 在真实世界与服务端环境中
// 对全部 1,166 个注册方块执行逐方块验收：
//  1. 写入 Overworld 区块后立即读回，状态 ID 精确一致；
//  2. 关闭世界落盘为 MCA Anvil 区域文件后重新加载，1,166 个方块状态全部无损往返；
//  3. 逐方块执行战利品/掉落物解析（空手与精准采集工具），确认无 panic 且所有掉落物品 ID 均已注册且数量 > 0。
func TestAll1166RegisteredBlocksWorldPlacementPersistenceAndDropsAudit(t *testing.T) {
	const expectedBlockCount = 1166
	if got := len(registry.BlockStateIDs); got != expectedBlockCount {
		t.Fatalf("registered block count = %d, want %d", got, expectedBlockCount)
	}

	names := make([]string, 0, len(registry.BlockStateIDs))
	for name := range registry.BlockStateIDs {
		names = append(names, name)
	}
	sort.Strings(names)

	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	srv, err := New(cfg)
	if err != nil {
		t.Fatalf("server.New: %v", err)
	}

	w, err := world.Open(cfg.WorldDir, world.FlatGenerator{})
	if err != nil {
		t.Fatalf("world.Open: %v", err)
	}

	pickaxeID, ok := registry.ItemIDs["minecraft:netherite_pickaxe"]
	if !ok {
		t.Fatalf("missing minecraft:netherite_pickaxe item ID")
	}
	silkID, ok := registry.EnchantmentID("minecraft:silk_touch")
	if !ok {
		t.Fatalf("missing minecraft:silk_touch enchantment ID")
	}
	silkTool := item.Stack{
		ItemID:       pickaxeID,
		Count:        1,
		Enchantments: []item.EnchantmentEntry{{ID: silkID, Level: 1}},
	}

	// 将 1,166 个方块平铺写入 y=80 的 64x20 网格中（覆盖 4x2 个区块），验证写入、读回与掉落计算。
	for i, name := range names {
		stateID := registry.BlockStateIDs[name]
		x := i % 64
		z := i / 64
		y := 80
		w.SetBlock(x, y, z, stateID)
		got := w.BlockAt(x, y, z)
		if got != stateID {
			t.Fatalf("block %q immediate readback = %d, want %d", name, got, stateID)
		}

		// 验证空手与精准采集两种路径的掉落解析均不 panic 且产出合法物品 ID。
		for _, tool := range []item.Stack{{}, silkTool} {
			drops := srv.blockDrops(stateID, tool)
			for _, d := range drops {
				if d.Count <= 0 {
					t.Errorf("block %q (state=%d) produced non-positive drop count %+v", name, stateID, d)
				}
				if _, ok := registry.ItemIDs[d.Item]; !ok {
					t.Errorf("block %q (state=%d) produced unregistered drop item %q", name, stateID, d.Item)
				}
			}
		}
	}

	// 落盘并重新打开世界，验证 1,166 个方块全部通过 Anvil MCA 持久化往返。
	if err := w.Close(); err != nil {
		t.Fatalf("world.Close: %v", err)
	}
	w2, err := world.Open(cfg.WorldDir, world.FlatGenerator{})
	if err != nil {
		t.Fatalf("world.Open reload: %v", err)
	}
	defer w2.Close()

	for i, name := range names {
		want := registry.BlockStateIDs[name]
		x := i % 64
		z := i / 64
		y := 80
		got := w2.BlockAt(x, y, z)
		if got != want {
			t.Fatalf("block %q after MCA reload = %d, want %d", name, got, want)
		}
	}
}
