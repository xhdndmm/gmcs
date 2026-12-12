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
	if entity, err := instance.testWorld().BlockEntityAt(x, y, z); err != nil || !entity.Empty() {
		t.Fatalf("破坏方块后宝库方块实体未清除：%+v err=%v", entity, err)
	}
}

// vaultTestContainsRewarded 报告已领取玩家集合是否包含指定 UUID。
func vaultTestContainsRewarded(runtime vaultRuntime, id [16]byte) bool {
	_, ok := runtime.Rewarded[id]
	return ok
}

// TestVaultRewardedPlayersPersistAcrossChunkReload 验证宝库的已领取玩家
// UUID 集合写入方块实体：同一玩家重载后仍不能再领，不同玩家可各自领取
// 一次。
func TestVaultRewardedPlayersPersistAcrossChunkReload(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, vaultBlockName)
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	first := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	first.uuid = [16]byte{0x11}
	firstSlot := first.selectedHotbarSlot()
	first.inventory.Set(firstSlot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 2})
	if !instance.tryUseVault(first, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("第一名玩家无法开启宝库")
	}
	itemsBefore := len(instance.items)
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	if len(instance.items) != itemsBefore+1 {
		t.Fatalf("第一名玩家未获得战利品：before=%d after=%d", itemsBefore, len(instance.items))
	}
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取宝库方块实体失败：%v", err)
	}
	if entity.TypeID != vaultBlockEntityTypeID() || len(entity.VaultRewarded) != 1 || entity.VaultRewarded[0] != first.uuid {
		t.Fatalf("宝库方块实体未记录第一名玩家：%+v", entity)
	}

	// 模拟服务器重启：状态从磁盘恢复后，同一玩家不能再次领取。
	reloadTrialChamberChunk(t, instance, world.DimensionOverworld, x, y, z)
	first.inventory.Set(firstSlot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 2})
	if !instance.tryUseVault(first, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("已领取玩家右键应被宝库消费")
	}
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	if got := first.inventory.Get(firstSlot).Count; got != 2 {
		t.Fatalf("已领取玩家重载后仍消耗了钥匙：count=%d", got)
	}
	if len(instance.items) != itemsBefore+1 {
		t.Fatalf("已领取玩家重载后仍获得战利品：%d", len(instance.items))
	}

	// 另一名玩家仍可领取一次。
	second := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	second.uuid = [16]byte{0x22}
	secondSlot := second.selectedHotbarSlot()
	second.inventory.Set(secondSlot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 1})
	if !instance.tryUseVault(second, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("第二名玩家无法开启宝库")
	}
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	if len(instance.items) != itemsBefore+2 {
		t.Fatalf("第二名玩家未获得战利品：%d", len(instance.items))
	}
	runtime, ok := vaultTestState(instance, key)
	if !ok || !vaultTestContainsRewarded(runtime, first.uuid) || !vaultTestContainsRewarded(runtime, second.uuid) {
		t.Fatalf("宝库未记录两名已领取玩家：%+v ok=%v", runtime, ok)
	}

	// 再次重载，两名玩家的领取记录都应保留在磁盘方块实体中。
	if err := instance.testWorld().Flush(); err != nil {
		t.Fatalf("保存世界失败：%v", err)
	}
	stored, err := world.LoadChunk(instance.config.WorldDir, x>>4, z>>4)
	if err != nil || stored == nil {
		t.Fatalf("读取磁盘区块失败：%v", err)
	}
	storedEntity, ok := stored.BlockEntityAt(x&15, y, z&15)
	if !ok || len(storedEntity.VaultRewarded) != 2 {
		t.Fatalf("磁盘方块实体奖励记录 = %+v ok=%v", storedEntity, ok)
	}
	reloadTrialChamberChunk(t, instance, world.DimensionOverworld, x, y, z)
	second.inventory.Set(secondSlot, item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 1})
	if !instance.tryUseVault(second, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("已领取玩家重载后右键应被宝库消费")
	}
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	if got := second.inventory.Get(secondSlot).Count; got != 1 {
		t.Fatalf("第二名玩家重载后重复领取消耗了钥匙：count=%d", got)
	}
	if len(instance.items) != itemsBefore+2 {
		t.Fatalf("第二名玩家重载后重复领取了战利品：%d", len(instance.items))
	}
}

// TestVaultUnlockStatePersistsAcrossChunkReload 验证不祥/解锁倒计时/开启者
// UUID 写入方块实体，重载后解锁继续完成并只奖励原开启者。
func TestVaultUnlockStatePersistsAcrossChunkReload(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, vaultBlockName)
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.uuid = [16]byte{0x33}
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: mustItemID(t, vaultOminousKeyName), Count: 1})
	if !instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("不祥钥匙无法开启宝库")
	}
	runtime, ok := vaultTestState(instance, key)
	if !ok || !runtime.Ominous || runtime.UnlockTicks != vaultUnlockTicks {
		t.Fatalf("不祥解锁状态错误：%+v ok=%v", runtime, ok)
	}

	reloadTrialChamberChunk(t, instance, world.DimensionOverworld, x, y, z)
	// 手持钥匙交互应恢复正在进行的解锁并阻止新的钥匙消耗。
	player.inventory.Set(player.selectedHotbarSlot(), item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 1})
	if !instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("重载后宝库未处理交互")
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()).Count; got != 1 {
		t.Fatalf("重载后的进行中解锁仍消耗了钥匙：count=%d", got)
	}
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	runtime, ok = vaultTestState(instance, key)
	if !ok || !vaultTestContainsRewarded(runtime, player.uuid) {
		t.Fatalf("重载后的解锁未奖励原开启者：%+v ok=%v", runtime, ok)
	}
	instance.entityMu.Lock()
	spawners := len(instance.ominousItemSpawners)
	instance.entityMu.Unlock()
	if spawners != 1 {
		t.Fatalf("重载后的不祥解锁未生成不祥物品生成器：%d", spawners)
	}
}
