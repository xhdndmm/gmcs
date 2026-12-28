//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestSugarCaneLootTableToolEnchantAndAge 验证原版 1.21.11 甘蔗战利品表：
// 无论 age（0..15）、工具（空手/铲/镐/剪刀）还是附魔（时运 III / 精准采集），
// 每格甘蔗均固定掉落 1 个 minecraft:sugar_cane。
func TestSugarCaneLootTableToolEnchantAndAge(t *testing.T) {
	srv := &Server{}
	baseState, ok := registry.BlockStateIDs[sugarCaneBlockName]
	if !ok {
		t.Fatal("缺少 minecraft:sugar_cane 方块状态")
	}
	fortuneID, ok := registry.EnchantmentID("minecraft:fortune")
	if !ok {
		t.Fatal("缺少 minecraft:fortune 附魔")
	}
	silkID, ok := registry.EnchantmentID("minecraft:silk_touch")
	if !ok {
		t.Fatal("缺少 minecraft:silk_touch 附魔")
	}
	shovelID := registry.ItemIDs["minecraft:diamond_shovel"]
	shearsID := registry.ItemIDs["minecraft:shears"]

	tools := []struct {
		name string
		held item.Stack
	}{
		{"bare_hand", item.Empty()},
		{"diamond_shovel", item.Stack{ItemID: shovelID, Count: 1}},
		{"shears", item.Stack{ItemID: shearsID, Count: 1}},
		{"fortune_3", item.Stack{ItemID: shovelID, Count: 1}.WithEnchantment(fortuneID, 3)},
		{"silk_touch", item.Stack{ItemID: shovelID, Count: 1}.WithEnchantment(silkID, 1)},
	}

	for age := 0; age <= 15; age++ {
		state, ok := registry.BlockStateWithAge(baseState, age)
		if !ok {
			t.Fatalf("无法构造 age=%d 的甘蔗状态", age)
		}
		for _, tc := range tools {
			drops := srv.blockDrops(state, tc.held)
			if len(drops) != 1 || drops[0].Item != sugarCaneBlockName || drops[0].Count != 1 {
				t.Fatalf("age=%d tool=%s drops=%+v, want [{%s 1}]", age, tc.name, drops, sugarCaneBlockName)
			}
		}
	}
}

func countDroppedSugarCaneItems(s *Server) int32 {
	caneItemID := registry.ItemIDs[sugarCaneBlockName]
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	var total int32
	for _, d := range s.items {
		if d.Stack.ItemID == caneItemID {
			total += d.Stack.Count
		}
	}
	return total
}

func clearDroppedItems(s *Server) {
	s.entityMu.Lock()
	clear(s.items)
	s.entityMu.Unlock()
}

// TestSugarCaneColumnDropEntitiesOnWaterAndSupportLoss 验证三格甘蔗列（含自然生长与骨粉生长）
// 在失去水源、破坏底部甘蔗与破坏支撑方块三种场景下，全部方格均清空并生成对应数量掉落物实体。
func TestSugarCaneColumnDropEntitiesOnWaterAndSupportLoss(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CaneDrops")
	px, py, pz := instance.spawnPositionFor(world.DimensionOverworld)
	x, y, z := int(px)+8, int(py)+4, int(pz)
	w := instance.worldFor(world.DimensionOverworld)
	sand := registry.BlockStateIDs["minecraft:sand"]
	water := registry.BlockStateIDs["minecraft:water"]
	cane := registry.BlockStateIDs[sugarCaneBlockName]

	// 准备基础环境：sand(y) + water(x+1,y) + cane(y+1)
	setup3Tall := func(bx, by, bz int) {
		for dy := 0; dy <= 4; dy++ {
			w.SetBlock(bx, by+dy, bz, world.AirBlock)
		}
		w.SetBlock(bx, by, bz, sand)
		w.SetBlock(bx+1, by, bz, water)
		w.SetBlock(bx, by+1, bz, cane)
		instance.registerCrop(world.DimensionOverworld, bx, by+1, bz)
		// 通过随机刻 age=15 长出第 2 格。
		age15, ok := registry.BlockStateWithAge(cane, 15)
		if !ok {
			t.Fatal("缺少 age=15 甘蔗状态")
		}
		w.SetBlock(bx, by+1, bz, age15)
		instance.tickSugarCaneAt(w, containerKey{dim: world.DimensionOverworld, x: bx, y: by + 1, z: bz}, age15)
		if got := blockNameOfState(w.BlockAt(bx, by+2, bz)); got != sugarCaneBlockName {
			t.Fatalf("自然生长第 2 格失败: got %q", got)
		}
		// 通过骨粉长出第 3 格。
		if !instance.applySugarCaneBoneMeal(w, world.DimensionOverworld, [3]int{bx, by + 2, bz}, cane) {
			t.Fatal("骨粉追加第 3 格甘蔗失败")
		}
		if got := blockNameOfState(w.BlockAt(bx, by+3, bz)); got != sugarCaneBlockName {
			t.Fatalf("骨粉生长第 3 格失败: got %q", got)
		}
	}

	// 场景 1：失去水源 -> 整列 3 格清空，生成 3 个甘蔗掉落物。
	clearDroppedItems(instance)
	setup3Tall(x, y, z)
	w.SetBlock(x+1, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+1, y, z, int32(world.AirBlock))
	for dy := 1; dy <= 3; dy++ {
		if got := w.BlockAt(x, y+dy, z); got != world.AirBlock {
			t.Fatalf("失水后第 %d 格甘蔗未移除: %d", dy, got)
		}
	}
	if got := countDroppedSugarCaneItems(instance); got != 3 {
		t.Fatalf("失水后甘蔗掉落总数 = %d, want 3", got)
	}

	// 场景 2：破坏支撑沙块 -> 整列 3 格清空，生成 3 个甘蔗掉落物。
	clearDroppedItems(instance)
	setup3Tall(x+4, y, z)
	w.SetBlock(x+4, y, z, world.AirBlock)
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+4, y, z, int32(world.AirBlock))
	for dy := 1; dy <= 3; dy++ {
		if got := w.BlockAt(x+4, y+dy, z); got != world.AirBlock {
			t.Fatalf("破坏支撑后第 %d 格甘蔗未移除: %d", dy, got)
		}
	}
	if got := countDroppedSugarCaneItems(instance); got != 3 {
		t.Fatalf("破坏支撑后甘蔗掉落总数 = %d, want 3", got)
	}

	// 场景 3：破坏底格甘蔗 -> 底格掉落 1 + 上方 2 格连锁掉落 2 = 共 3 个甘蔗掉落物。
	clearDroppedItems(instance)
	setup3Tall(x+8, y, z)
	bottomState := w.BlockAt(x+8, y+1, z)
	w.SetBlock(x+8, y+1, z, world.AirBlock)
	instance.dropBlockItem(world.DimensionOverworld, bottomState, x+8, y+1, z, item.Empty())
	instance.broadcastBlockUpdate(world.DimensionOverworld, x+8, y+1, z, int32(world.AirBlock))
	for dy := 1; dy <= 3; dy++ {
		if got := w.BlockAt(x+8, y+dy, z); got != world.AirBlock {
			t.Fatalf("破坏底格后第 %d 格甘蔗未移除: %d", dy, got)
		}
	}
	if got := countDroppedSugarCaneItems(instance); got != 3 {
		t.Fatalf("破坏底格后甘蔗掉落总数 = %d, want 3", got)
	}
}
