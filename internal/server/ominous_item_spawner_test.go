//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 不祥物品生成器测试：倒计时结束后掉落物品并移除实体；注册表缺项时禁用。

// TestOminousItemSpawnerDropsItemAndRemovesItself 验证倒计时归零时物品以
// 掉落物形式生成、生成器实体被移除。
func TestOminousItemSpawnerDropsItemAndRemovesItself(t *testing.T) {
	instance := newHopperTestServer(t)
	stack := trialChamberItem("minecraft:diamond", 2)
	if stack.IsEmpty() {
		t.Fatal("缺少钻石物品")
	}
	spawner := instance.spawnOminousItemSpawner(world.DimensionOverworld, stack, 8.5, 65, 8.5, 1)
	if spawner == nil {
		t.Fatal("不祥物品生成器未生成（注册表缺少实体类型？）")
	}
	instance.entityMu.Lock()
	count := len(instance.ominousItemSpawners)
	instance.entityMu.Unlock()
	if count != 1 {
		t.Fatalf("生成器数量 = %d, want 1", count)
	}

	instance.tickOminousItemSpawners(nil)
	instance.entityMu.Lock()
	count = len(instance.ominousItemSpawners)
	itemCount := len(instance.items)
	var droppedName string
	var droppedCount int32
	for _, entity := range instance.items {
		droppedName, _ = registry.ItemName(entity.Stack.ItemID)
		droppedCount = entity.Stack.Count
	}
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("生成器到期后未移除：%d", count)
	}
	if itemCount != 1 || droppedName != "minecraft:diamond" || droppedCount != 2 {
		t.Fatalf("掉落物错误：count=%d name=%q stackCount=%d", itemCount, droppedName, droppedCount)
	}
}

// TestOminousItemSpawnerDisabledWithoutRegistryType 验证注册表缺少实体类型时
// 生成请求被忽略（不发送错误的注册表 ID）。
func TestOminousItemSpawnerDisabledWithoutRegistryType(t *testing.T) {
	instance := newHopperTestServer(t)
	instance.ominousItemSpawnerTypeID = 0
	if spawner := instance.spawnOminousItemSpawner(world.DimensionOverworld,
		trialChamberItem("minecraft:diamond", 1), 8.5, 65, 8.5, 1); spawner != nil {
		t.Fatal("实体类型缺失时仍生成了不祥物品生成器")
	}
}
