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

// 宝库（minecraft:vault）测试：钥匙消耗、延迟弹出战利品、普通/不祥区分、
// 每玩家一次与破坏清理。

// vaultTestState 读取宝库运行时状态副本（测试专用）。
func vaultTestState(instance *Server, key trialChamberBlockKey) (vaultRuntime, bool) {
	instance.vaultMu.Lock()
	defer instance.vaultMu.Unlock()
	runtime, ok := instance.vaults[key]
	if !ok {
		return vaultRuntime{}, false
	}
	return *runtime, true
}

// TestVaultConsumesTrialKeyAndEjectsLoot 验证普通钥匙：消耗 1 把、解锁后弹出
// 一份战利品，且宝库随后视为已耗尽。
func TestVaultConsumesTrialKeyAndEjectsLoot(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, vaultBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 2})
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	if !instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("宝库未处理右键交互")
	}
	if got := player.inventory.Get(slot); got.ItemID != mustItemID(t, vaultTrialKeyName) || got.Count != 1 {
		t.Fatalf("钥匙消耗错误：%+v", got)
	}
	runtime, ok := vaultTestState(instance, key)
	if !ok || runtime.UnlockTicks != vaultUnlockTicks || runtime.Ominous {
		t.Fatalf("解锁状态错误：%+v", runtime)
	}
	itemBefore := len(instance.items)
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	runtime, ok = vaultTestState(instance, key)
	if _, rewarded := runtime.Rewarded[player.uuid]; !ok || !rewarded || runtime.UnlockTicks != 0 {
		t.Fatalf("战利品弹出后未记录玩家领取：%+v", runtime)
	}
	if len(instance.items) != itemBefore+1 {
		t.Fatalf("战利品未弹出：before=%d after=%d", itemBefore, len(instance.items))
	}

	// 同一玩家只能领取一次：再次手持钥匙右键不会重新解锁，也不会再弹出战利品。
	player.inventory.Set(slot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 2})
	instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state)
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	if got := player.inventory.Get(slot).Count; got != 2 {
		t.Fatalf("已领取的宝库仍消耗了钥匙：count=%d", got)
	}
	if len(instance.items) != itemBefore+1 {
		t.Fatalf("已领取的宝库仍弹出战利品：%d", len(instance.items))
	}

	// 另一名玩家仍可领取一次。
	other := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	other.uuid = [16]byte{0x42}
	otherSlot := other.selectedHotbarSlot()
	other.inventory.Set(otherSlot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 1})
	if !instance.tryUseVault(other, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("第二名玩家无法开启宝库")
	}
	if got := other.inventory.Get(otherSlot).Count; got != 0 {
		t.Fatalf("第二名玩家钥匙未消耗：count=%d", got)
	}
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	if len(instance.items) != itemBefore+2 {
		t.Fatalf("第二名玩家未获得战利品：%d", len(instance.items))
	}
}

// TestVaultOminousKeySpawnsOminousItemSpawner 验证不祥钥匙弹出沉重核心，
// 且通过不祥物品生成器延迟掉落。
func TestVaultOminousKeySpawnsOminousItemSpawner(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, vaultBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: mustItemID(t, vaultOminousKeyName), Count: 1})
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state)
	runtime, ok := vaultTestState(instance, key)
	if !ok || !runtime.Ominous || runtime.UnlockTicks != vaultUnlockTicks {
		t.Fatalf("不祥钥匙未进入不祥状态：%+v", runtime)
	}
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	instance.entityMu.Lock()
	spawnerCount := len(instance.ominousItemSpawners)
	carrier := ""
	for _, spawner := range instance.ominousItemSpawners {
		carrier, _ = registry.ItemName(spawner.Item.ItemID)
	}
	instance.entityMu.Unlock()
	if spawnerCount != 1 || carrier != vaultOminousLootName {
		t.Fatalf("不祥宝库生成器数 = %d, 物品 = %q", spawnerCount, carrier)
	}
	itemBefore := len(instance.items)
	for i := 0; i < ominousItemSpawnerDelayMax; i++ {
		instance.tickOminousItemSpawners(nil)
	}
	if len(instance.items) != itemBefore+1 {
		t.Fatalf("不祥宝库战利品未掉落：before=%d after=%d", itemBefore, len(instance.items))
	}
}

// TestVaultIgnoresNonKeyAndBreakClearsState 验证非钥匙物品不消耗，以及破坏
// 方块清除运行时状态。
func TestVaultIgnoresNonKeyAndBreakClearsState(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, vaultBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: mustItemID(t, "minecraft:emerald"), Count: 3})
	if instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("非钥匙物品不应消费宝库交互（应回落到方块放置流程）")
	}
	if _, ok := vaultTestState(instance, key); ok {
		t.Fatal("非钥匙物品不应创建解锁状态")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 3 {
		t.Fatalf("非钥匙物品被消耗：count=%d", got)
	}

	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 1})
	instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state)
	if _, ok := vaultTestState(instance, key); !ok {
		t.Fatal("钥匙未创建解锁状态")
	}
	instance.playerBreakHooks(player, world.DimensionOverworld, instance.testWorld(), x, y, z, state)
	if _, ok := vaultTestState(instance, key); ok {
		t.Fatal("破坏方块后宝库运行时状态未清除")
	}
}
