//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/world"
)

// 本文件是 F20 试炼密室残差批次的回归测试：
//   - 试炼刷怪笼生成失败时的冷却方块状态；
//   - 重启后中断的 Starting 状态恢复；
//   - 宝库 ejecting 相位复位为 inactive；
//   - 不祥物品生成器在区块未加载时暂停倒计时；
//   - 试炼刷怪笼奖励生成失败后的重试。

// f20TrialItemCount 返回当前掉落物数量（测试专用）。
func f20TrialItemCount(instance *Server) int {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	return len(instance.items)
}

// TestF20TrialSpawnerFailedActivationEntersCooldownState 验证生物池无法生成
// 生物时，试炼刷怪笼不仅进入运行时冷却，还把 cooldown（5）写回方块状态并
// 持久化，避免客户端一直显示未激活外观。
func TestF20TrialSpawnerFailedActivationEntersCooldownState(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, trialSpawnerBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)

	oldPool := trialSpawnerNormalMobs
	trialSpawnerNormalMobs = []mobKind{mobKindCount} // addMob 对越界 kind 返回 nil
	defer func() { trialSpawnerNormalMobs = oldPool }()

	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("试炼刷怪笼未处理右键交互")
	}
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	runtime, ok := trialChamberTestState(t, instance, key)
	if !ok || runtime.Active || runtime.Starting || runtime.Cooldown != trialSpawnerCooldownTicks {
		t.Fatalf("生成失败后运行时状态错误：%+v ok=%v", runtime, ok)
	}
	if _, phase, ok := trialSpawnerStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 5 {
		t.Fatalf("生成失败后方块状态 phase = %d ok=%v, want cooldown(5)", phase, ok)
	}
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取试炼刷怪笼方块实体失败：%v", err)
	}
	if entity.TrialSpawnerCooldown != int32(trialSpawnerCooldownTicks) {
		t.Fatalf("生成失败未持久化冷却：%+v", entity)
	}
}

// TestF20TrialSpawnerRestoreInterruptedStarting 验证区块重载后只带
// Starting=true 的中断状态会被清理，不会永久卡在 Starting；清理后仍能正常
// 再次激活。
func TestF20TrialSpawnerRestoreInterruptedStarting(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, trialSpawnerBlockName)
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID:               trialSpawnerBlockEntityTypeID(),
		TrialSpawnerStarting: true,
	}); err != nil {
		t.Fatalf("写入中断的试炼刷怪笼状态失败：%v", err)
	}

	reloadTrialChamberChunk(t, instance, world.DimensionOverworld, x, y, z)
	instance.scanTrialChambers()

	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	if _, ok := trialChamberTestState(t, instance, key); ok {
		t.Fatal("中断的 Starting 状态被恢复进运行时表")
	}
	stored, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取重载后的方块实体失败：%v", err)
	}
	if !stored.Empty() {
		t.Fatalf("中断的 Starting 持久化字段未清理：%+v", stored)
	}

	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("清理中断状态后无法再次激活")
	}
	runtime, ok := trialChamberTestState(t, instance, key)
	if !ok || !runtime.Active || runtime.Starting {
		t.Fatalf("再次激活状态错误：%+v ok=%v", runtime, ok)
	}
}

// TestF20TrialVaultEjectingStateReturnsInactive 验证宝库弹出战利品后保留
// 20 tick 的 ejecting 方块状态，随后复位为 inactive；已领取玩家记录和
// 非不祥标记保持正确。
func TestF20TrialVaultEjectingStateReturnsInactive(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, vaultBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	player.inventory.Set(player.selectedHotbarSlot(),
		item.Stack{ItemID: mustItemID(t, vaultTrialKeyName), Count: 1})
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	if !instance.tryUseVault(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("宝库未处理右键交互")
	}
	for i := 0; i < vaultUnlockTicks; i++ {
		instance.tickVaults()
	}
	runtime, ok := vaultTestState(instance, key)
	if !ok || runtime.EjectTicks != vaultEjectTicks {
		t.Fatalf("解锁完成后未进入 ejecting：%+v ok=%v", runtime, ok)
	}
	if _, phase, ok := vaultStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 3 {
		t.Fatalf("ejecting 方块状态 phase = %d ok=%v, want 3", phase, ok)
	}

	for i := 0; i < vaultEjectTicks-1; i++ {
		instance.tickVaults()
	}
	if _, phase, ok := vaultStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 3 {
		t.Fatalf("ejecting 相位提前结束：phase=%d ok=%v", phase, ok)
	}
	instance.tickVaults()

	runtime, ok = vaultTestState(instance, key)
	if !ok || runtime.EjectTicks != 0 || runtime.UnlockTicks != 0 || runtime.Ominous {
		t.Fatalf("ejecting 结束后运行时状态错误：%+v ok=%v", runtime, ok)
	}
	if _, rewarded := runtime.Rewarded[player.uuid]; !rewarded {
		t.Fatalf("ejecting 结束后丢失已领取玩家：%+v", runtime)
	}
	if _, phase, ok := vaultStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 0 {
		t.Fatalf("ejecting 结束后方块状态 phase = %d ok=%v, want inactive(0)", phase, ok)
	}
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取宝库方块实体失败：%v", err)
	}
	if entity.VaultUnlockTicks != 0 || entity.VaultOminous {
		t.Fatalf("ejecting 结束后持久化相位错误：%+v", entity)
	}
}

// TestF20TrialOminousItemSpawnerPausesInUnloadedChunk 验证不祥物品生成器在
// 所在区块未加载时不减少倒计时（近似原版实体只在已加载区块 tick），区块
// 重新加载后继续倒计时并正常掉落。
func TestF20TrialOminousItemSpawnerPausesInUnloadedChunk(t *testing.T) {
	instance := newHopperTestServer(t)
	w := instance.testWorld()
	if _, err := w.UnloadAll(); err != nil {
		t.Fatalf("卸载区块失败：%v", err)
	}
	if w.ChunkLoaded(8, 8) {
		t.Fatal("测试前置失败：区块 (8,8) 仍处于加载状态")
	}

	spawner := instance.spawnOminousItemSpawner(world.DimensionOverworld,
		trialChamberItem("minecraft:diamond", 1), 8.5, 65, 8.5, 2)
	if spawner == nil {
		t.Fatal("不祥物品生成器未生成（注册表缺少实体类型？）")
	}
	instance.tickOminousItemSpawners(nil)
	instance.entityMu.Lock()
	ticksLeft := spawner.TicksLeft
	count := len(instance.ominousItemSpawners)
	instance.entityMu.Unlock()
	if ticksLeft != 2 || count != 1 {
		t.Fatalf("区块未加载时仍在倒计时：ticksLeft=%d count=%d", ticksLeft, count)
	}

	// 加载区块后继续倒计时；两次 tick 后到期并掉落物品。
	_ = w.BlockAt(8, 65, 8)
	instance.tickOminousItemSpawners(nil)
	instance.entityMu.Lock()
	ticksLeft = spawner.TicksLeft
	instance.entityMu.Unlock()
	if ticksLeft != 1 {
		t.Fatalf("区块加载后未继续倒计时：ticksLeft=%d, want 1", ticksLeft)
	}
	instance.tickOminousItemSpawners(nil)
	instance.entityMu.Lock()
	count = len(instance.ominousItemSpawners)
	instance.entityMu.Unlock()
	if count != 0 {
		t.Fatalf("生成器到期后未移除：%d", count)
	}
	if got := f20TrialItemCount(instance); got != 1 {
		t.Fatalf("区块加载后奖励未掉落：itemCount=%d, want 1", got)
	}
}

// TestF20TrialSpawnerRewardRetriesWhenItemSpawnFails 验证清空奖励在掉落物
// 系统不可用时不推进相位、不丢失；恢复后下一 tick 重新生成且只生成一次。
func TestF20TrialSpawnerRewardRetriesWhenItemSpawnFails(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, trialSpawnerBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("试炼刷怪笼未处理右键交互")
	}
	runtime, ok := trialChamberTestState(t, instance, key)
	if !ok || !runtime.Active {
		t.Fatalf("激活状态错误：%+v ok=%v", runtime, ok)
	}
	killTrialChamberMobs(instance, runtime.MobIDs)
	instance.tickTrialSpawners() // 清空 → waiting_for_reward_ejection
	for i := 0; i < 19; i++ {
		instance.tickTrialSpawners()
	}
	runtime, ok = trialChamberTestState(t, instance, key)
	if !ok || runtime.RewardTicks != 1 || runtime.EjectTicks != 0 {
		t.Fatalf("奖励相位未到等待弹出边界：%+v ok=%v", runtime, ok)
	}

	oldItemsEnabled := instance.itemsEnabled
	instance.itemsEnabled = false
	defer func() { instance.itemsEnabled = oldItemsEnabled }()

	// 连续两次结算失败：保持等待相位，不进入 ejecting/cooldown。
	for i := 0; i < 2; i++ {
		instance.tickTrialSpawners()
		runtime, ok = trialChamberTestState(t, instance, key)
		if !ok || runtime.RewardTicks != 1 || runtime.EjectTicks != 0 || runtime.Cooldown != 0 {
			t.Fatalf("奖励生成失败后状态错误（第 %d 次）：%+v ok=%v", i+1, runtime, ok)
		}
		if _, phase, ok := trialSpawnerStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 3 {
			t.Fatalf("奖励生成失败后方块状态 phase = %d ok=%v, want waiting(3)", phase, ok)
		}
	}
	// 等待奖励期间再次右键不得开新一波，也不得丢失待结算奖励。
	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("等待奖励期间右键未被方块消费")
	}
	runtime, ok = trialChamberTestState(t, instance, key)
	if !ok || runtime.Active || runtime.RewardTicks != 1 {
		t.Fatalf("等待奖励期间右键重置了待结算状态：%+v ok=%v", runtime, ok)
	}
	if got := f20TrialItemCount(instance); got != 0 {
		t.Fatalf("掉落物系统关闭时仍生成了物品：%d", got)
	}

	instance.itemsEnabled = true
	before := f20TrialItemCount(instance)
	instance.tickTrialSpawners()
	runtime, ok = trialChamberTestState(t, instance, key)
	if !ok || runtime.RewardTicks != 0 || runtime.EjectTicks != trialSpawnerEjectTicks {
		t.Fatalf("恢复后奖励未推进：%+v ok=%v", runtime, ok)
	}
	if got := f20TrialItemCount(instance); got != before+1 {
		t.Fatalf("恢复后奖励未生成：before=%d after=%d", before, got)
	}
	if _, phase, ok := trialSpawnerStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 4 {
		t.Fatalf("奖励生成后方块状态 phase = %d ok=%v, want ejecting(4)", phase, ok)
	}
}
