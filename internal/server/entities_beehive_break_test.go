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

// 蜂箱/蜂巢破坏：含蜜蜂（方块实体 bees 列表）的 bee_nest/beehive 被破坏时
// 释放其中的蜜蜂并激怒它们（原版 BeehiveBlock.playerDestroy →
// BeehiveBlockEntity.emptyAllLivingFromHive）；精准采集破坏时蜜蜂随方块保留、
// 不释放。

// beehiveBeeEntries 生成 count 条蜜蜂方块实体条目（ticks_in_hive 递增，
// min_ticks_in_hive 取原版出巢门槛 600）。
func beehiveBeeEntries(count int) []world.BeeEntry {
	entries := make([]world.BeeEntry, count)
	for i := range entries {
		entries[i] = world.BeeEntry{TicksInHive: int32(i * 20), MinTicksInHive: 600}
	}
	return entries
}

// placeBeehiveWithBees 放置蜂箱/蜂巢并写入 bees 方块实体（世界生成与区块
// 持久化路径使用的数据），返回方块状态。
func placeBeehiveWithBees(t *testing.T, instance *Server, x, y, z int, name string, beeCount int) uint16 {
	t.Helper()
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("注册表缺少 %s", name)
	}
	w := instance.testWorld()
	if !w.SetBlock(x, y, z, state) {
		t.Fatalf("放置 %s 失败：(%d,%d,%d)", name, x, y, z)
	}
	if beeCount == 0 {
		return state
	}
	entity := world.BlockEntity{Bees: beehiveBeeEntries(beeCount)}
	if typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:beehive"); ok {
		entity.TypeID = typeID
	}
	if err := w.SetBlockEntity(x, y, z, entity); err != nil {
		t.Fatalf("写入蜂箱方块实体失败：%v", err)
	}
	return state
}

// beehiveBlockEntityBees 返回坐标处方块实体里的蜜蜂条目数（无方块实体为 0）。
func beehiveBlockEntityBees(t *testing.T, instance *Server, pos [3]int) int {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		t.Fatalf("读取方块实体失败：%v", err)
	}
	return len(entity.Bees)
}

// beeMobs 返回存活蜜蜂的副本（受 entityMu 保护）。
func beeMobs(instance *Server) []*mob {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	bees := make([]*mob, 0, 2)
	for _, m := range instance.mobs {
		if m.Kind == mobBee && !m.Dead {
			bees = append(bees, m)
		}
	}
	return bees
}

// droppedItemCount 统计地面掉落物中指定物品的数量。
func droppedItemCount(instance *Server, name string) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	count := int32(0)
	for _, dropped := range instance.items {
		if itemName, _ := registry.ItemName(dropped.Stack.ItemID); itemName == name {
			count += dropped.Stack.Count
		}
	}
	return count
}

// TestBeehiveBreakReleasesAngryBees 验证普通破坏含蜜蜂的蜂箱与蜂巢时释放
// 方块实体中的全部蜜蜂，并激怒它们（优先追打破坏者），同时清除方块实体。
func TestBeehiveBreakReleasesAngryBees(t *testing.T) {
	for _, name := range []string{beehiveBlockName, beeNestBlockName} {
		t.Run(name, func(t *testing.T) {
			instance := newHopperTestServer(t)
			if !instance.mobsEnabled {
				t.Skip("生物系统未启用")
			}
			groundY := hopperTestPad(t, instance, 8, 8, 6)
			pos := [3]int{8, groundY + 1, 8}
			state := placeBeehiveWithBees(t, instance, pos[0], pos[1], pos[2], name, 2)
			if got := beehiveBlockEntityBees(t, instance, pos); got != 2 {
				t.Fatalf("放置后的蜜蜂条目数 = %d, want 2", got)
			}

			player := &session{server: instance, name: "HiveBreaker"}
			instance.destroyBlockByPlayer(player, item.Empty(), world.DimensionOverworld,
				pos[0], pos[1], pos[2], state)

			if got := instance.testWorld().BlockAt(pos[0], pos[1], pos[2]); got != world.AirBlock {
				t.Fatalf("破坏后的方块状态 = %d, want 空气", got)
			}
			if got := beehiveBlockEntityBees(t, instance, pos); got != 0 {
				t.Fatalf("破坏后残留蜜蜂条目数 = %d, want 0", got)
			}
			bees := beeMobs(instance)
			if len(bees) != 2 {
				t.Fatalf("释放的蜜蜂数量 = %d, want 2", len(bees))
			}
			for _, bee := range bees {
				if !bee.Angry {
					t.Fatal("释放的蜜蜂没有被激怒")
				}
				if bee.HurtByName != player.name {
					t.Fatalf("蜜蜂的仇恨目标 = %q, want %q", bee.HurtByName, player.name)
				}
				if bee.Dim != world.DimensionOverworld {
					t.Fatalf("释放的蜜蜂维度 = %d, want 主世界", bee.Dim)
				}
			}
		})
	}
}

// TestBeehiveSilkTouchKeepsBees 验证精准采集破坏蜂箱时蜜蜂不释放（随方块
// 保留），蜂箱本身照常掉落，方块实体被清除。
func TestBeehiveSilkTouchKeepsBees(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	pos := [3]int{8, groundY + 1, 8}
	state := placeBeehiveWithBees(t, instance, pos[0], pos[1], pos[2], beehiveBlockName, 3)

	silkID, ok := registry.EnchantmentID("minecraft:silk_touch")
	if !ok {
		t.Skip("注册表缺少精准采集附魔")
	}
	held := item.Stack{ItemID: mustItemID(t, "minecraft:diamond_axe"), Count: 1,
		Enchantments: []item.EnchantmentEntry{{ID: silkID, Level: 1}}}
	player := &session{server: instance, name: "SilkBreaker"}
	instance.destroyBlockByPlayer(player, held, world.DimensionOverworld,
		pos[0], pos[1], pos[2], state)

	if got := instance.testWorld().BlockAt(pos[0], pos[1], pos[2]); got != world.AirBlock {
		t.Fatalf("精准采集破坏后的方块状态 = %d, want 空气", got)
	}
	if bees := beeMobs(instance); len(bees) != 0 {
		t.Fatalf("精准采集破坏释放了 %d 只蜜蜂，want 0", len(bees))
	}
	if got := beehiveBlockEntityBees(t, instance, pos); got != 0 {
		t.Fatalf("精准采集破坏后残留蜜蜂条目数 = %d, want 0", got)
	}
	if got := droppedItemCount(instance, beehiveBlockName); got != 1 {
		t.Fatalf("精准采集掉落蜂箱数量 = %d, want 1", got)
	}
}

// TestBeehiveBreakWithoutBeesSpawnsNothing 验证没有蜜蜂的蜂箱被破坏时不生成
// 任何蜜蜂（释放路径只依赖方块实体的 bees 列表）。
func TestBeehiveBreakWithoutBeesSpawnsNothing(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	pos := [3]int{8, groundY + 1, 8}
	state := placeBeehiveWithBees(t, instance, pos[0], pos[1], pos[2], beehiveBlockName, 0)
	player := &session{server: instance, name: "EmptyHive"}
	instance.destroyBlockByPlayer(player, item.Empty(), world.DimensionOverworld,
		pos[0], pos[1], pos[2], state)
	if bees := beeMobs(instance); len(bees) != 0 {
		t.Fatalf("空蜂箱破坏生成了 %d 只蜜蜂，want 0", len(bees))
	}
}
