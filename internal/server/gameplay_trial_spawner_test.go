//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 试炼刷怪笼运行时测试：激活生成、清空冷却、不祥模式奖励与破坏清理。

// trialChamberTestPlayer 构造一个位于 (x, y, z) 的已加入测试会话
// （writer 用内存缓冲，网络写入不会失败）。
func trialChamberTestPlayer(t *testing.T, instance *Server, x, y, z float64) *session {
	t.Helper()
	player := &session{writer: &bytes.Buffer{}}
	player.server = instance
	player.name = "Trial"
	player.joined.Store(true)
	player.setPlayerPosition(x, y, z, 0, 0)
	return player
}

// trialChamberTestState 读取试炼刷怪笼运行时状态副本（测试专用）。
func trialChamberTestState(t *testing.T, instance *Server, key trialChamberBlockKey) (trialSpawnerRuntime, bool) {
	t.Helper()
	instance.trialMu.Lock()
	defer instance.trialMu.Unlock()
	runtime, ok := instance.trialSpawners[key]
	if !ok {
		return trialSpawnerRuntime{}, false
	}
	copyRuntime := *runtime
	copyRuntime.MobIDs = make(map[int32]struct{}, len(runtime.MobIDs))
	for id := range runtime.MobIDs {
		copyRuntime.MobIDs[id] = struct{}{}
	}
	return copyRuntime, true
}

// killTrialChamberMobs 把指定生物标记为死亡（模拟玩家清空波次）。
func killTrialChamberMobs(instance *Server, ids map[int32]struct{}) {
	instance.entityMu.Lock()
	for id := range ids {
		if m := instance.mobs[id]; m != nil {
			m.Dead = true
		}
	}
	instance.entityMu.Unlock()
}

// TestTrialSpawnerActivatesSpawnsAndCoolsDown 验证激活生成 1 只生物、全部死亡
// 后进入冷却、冷却结束后可再次激活。
func TestTrialSpawnerActivatesSpawnsAndCoolsDown(t *testing.T) {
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
	if !ok || !runtime.Active || runtime.Ominous {
		t.Fatalf("激活状态错误：%+v", runtime)
	}
	if len(runtime.MobIDs) != 1 {
		t.Fatalf("单玩家生成的生物数 = %d, want 1", len(runtime.MobIDs))
	}
	if _, phase, ok := trialSpawnerStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 2 {
		t.Fatalf("激活期方块状态 phase = %d ok=%v, want active(2)", phase, ok)
	}

	// 重复右键在激活期间不应生成第二波。
	before := len(instance.mobs)
	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("激活期间右键应返回 true")
	}
	if len(instance.mobs) != before {
		t.Fatalf("激活期间重复右键生成了额外生物：before=%d after=%d", before, len(instance.mobs))
	}

	killTrialChamberMobs(instance, runtime.MobIDs)
	instance.tickTrialSpawners()
	runtime, ok = trialChamberTestState(t, instance, key)
	if !ok || runtime.Active || runtime.RewardTicks != 20 {
		t.Fatalf("清空后未进入奖励等待：%+v", runtime)
	}
	if _, phase, ok := trialSpawnerStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 3 {
		t.Fatalf("奖励等待方块状态 phase = %d ok=%v, want 3", phase, ok)
	}
	for i := 0; i < 20; i++ {
		instance.tickTrialSpawners()
	}
	runtime, ok = trialChamberTestState(t, instance, key)
	if !ok || runtime.EjectTicks != 20 {
		t.Fatalf("奖励弹出相位错误：%+v", runtime)
	}
	for i := 0; i < 20; i++ {
		instance.tickTrialSpawners()
	}
	runtime, ok = trialChamberTestState(t, instance, key)
	if !ok || runtime.Cooldown != trialSpawnerCooldownTicks {
		t.Fatalf("奖励弹出后未进入冷却：%+v", runtime)
	}
	if _, phase, ok := trialSpawnerStateOf(instance.testWorld().BlockAt(x, y, z)); !ok || phase != 5 {
		t.Fatalf("冷却方块状态 phase = %d ok=%v, want cooldown(5)", phase, ok)
	}
	for i := 0; i < trialSpawnerCooldownTicks; i++ {
		instance.tickTrialSpawners()
	}
	if _, ok := trialChamberTestState(t, instance, key); ok {
		t.Fatal("冷却结束后运行时状态未清除")
	}
	if entity, err := instance.testWorld().BlockEntityAt(x, y, z); err != nil || !entity.Empty() {
		t.Fatalf("冷却结束后方块实体未清除：%+v err=%v", entity, err)
	}
	// 冷却结束后可再次激活。
	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("冷却结束后无法再次激活")
	}
	runtime, ok = trialChamberTestState(t, instance, key)
	if !ok || !runtime.Active || len(runtime.MobIDs) != 1 {
		t.Fatalf("再次激活状态错误：%+v ok=%v", runtime, ok)
	}
}

// TestTrialSpawnerOminousRewardCreatesItemSpawner 验证带不祥之兆激活时生成
// 更强波次，清空后生成不祥物品生成器并最终弹出不祥之瓶。
func TestTrialSpawnerOminousRewardCreatesItemSpawner(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, trialSpawnerBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	if packet := player.applyEffect(registry.MobEffectBadOmen, 120000, 2, false); packet == nil {
		t.Fatal("无法施加不祥之兆")
	}
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state)
	runtime, ok := trialChamberTestState(t, instance, key)
	if !ok || !runtime.Ominous {
		t.Fatalf("未进入不祥模式：%+v", runtime)
	}
	if entity, err := instance.testWorld().BlockEntityAt(x, y, z); err != nil || !entity.TrialSpawnerOminous || !entity.TrialSpawnerActive {
		t.Fatalf("不祥激活状态未写入方块实体：%+v err=%v", entity, err)
	}
	// 单玩家普通模式 1 只；不祥模式额外 +1。
	if len(runtime.MobIDs) != 2 {
		t.Fatalf("不祥模式生成生物数 = %d, want 2", len(runtime.MobIDs))
	}

	killTrialChamberMobs(instance, runtime.MobIDs)
	instance.tickTrialSpawners()
	if entity, err := instance.testWorld().BlockEntityAt(x, y, z); err != nil || !entity.TrialSpawnerOminousReward || entity.TrialSpawnerOminous {
		t.Fatalf("不祥奖励相位未写入方块实体：%+v err=%v", entity, err)
	}
	for i := 0; i < 20; i++ {
		instance.tickTrialSpawners()
	}
	instance.entityMu.Lock()
	spawnerCount := len(instance.ominousItemSpawners)
	var carrierStack = ""
	for _, spawner := range instance.ominousItemSpawners {
		carrierStack, _ = registry.ItemName(spawner.Item.ItemID)
	}
	instance.entityMu.Unlock()
	if spawnerCount != 1 || carrierStack != "minecraft:ominous_bottle" {
		t.Fatalf("不祥奖励生成器数 = %d, 物品 = %q", spawnerCount, carrierStack)
	}

	// 推进生成器倒计时：掉落不祥之瓶并移除生成器。
	itemBefore := len(instance.items)
	for i := 0; i < ominousItemSpawnerDelayMax; i++ {
		instance.tickOminousItemSpawners(nil)
	}
	instance.entityMu.Lock()
	spawnerCount = len(instance.ominousItemSpawners)
	itemAfter := len(instance.items)
	instance.entityMu.Unlock()
	if spawnerCount != 0 {
		t.Fatalf("生成器到期后未移除：%d", spawnerCount)
	}
	if itemAfter != itemBefore+1 {
		t.Fatalf("不祥奖励未掉落：before=%d after=%d", itemBefore, itemAfter)
	}
}

// TestTrialSpawnerBreakClearsRuntimeState 验证方块被破坏时清除运行时状态。
func TestTrialSpawnerBreakClearsRuntimeState(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, trialSpawnerBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state)
	if _, ok := trialChamberTestState(t, instance, key); !ok {
		t.Fatal("激活后没有运行时状态")
	}
	instance.playerBreakHooks(player, world.DimensionOverworld, instance.testWorld(), x, y, z, state)
	if _, ok := trialChamberTestState(t, instance, key); ok {
		t.Fatal("破坏方块后运行时状态未清除")
	}
	if entity, err := instance.testWorld().BlockEntityAt(x, y, z); err != nil || !entity.Empty() {
		t.Fatalf("破坏方块后方块实体未清除：%+v err=%v", entity, err)
	}
}

// reloadTrialChamberChunk 模拟区块卸载/服务器重启：保存世界、卸载全部区块、
// 丢弃试炼密室运行时表，再按需从磁盘重新加载目标方块所在区块。
func reloadTrialChamberChunk(t *testing.T, instance *Server, dim world.Dimension, x, y, z int) {
	t.Helper()
	w := instance.worldFor(dim)
	if err := w.Flush(); err != nil {
		t.Fatalf("保存世界失败：%v", err)
	}
	if _, err := w.UnloadAll(); err != nil {
		t.Fatalf("卸载区块失败：%v", err)
	}
	instance.trialMu.Lock()
	clear(instance.trialSpawners)
	instance.trialMu.Unlock()
	instance.vaultMu.Lock()
	clear(instance.vaults)
	instance.vaultMu.Unlock()
	if state := w.BlockAt(x, y, z); state == world.AirBlock {
		t.Fatalf("重载后 (%d,%d,%d) 不是方块", x, y, z)
	}
}

// TestTrialSpawnerStatePersistsAcrossChunkReload 验证激活后的试炼刷怪笼状态
// （Active/生成生物 ID/不祥标记）写入区块方块实体，卸载重载后不会重新激活；
// 清空后进入的冷却同样持久化。
func TestTrialSpawnerStatePersistsAcrossChunkReload(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 4)
	x, y, z := 8, groundY+1, 8
	state := placeBlockAt(t, instance, x, y, z, trialSpawnerBlockName)
	player := trialChamberTestPlayer(t, instance, float64(x)+0.5, float64(y), float64(z)+0.5)
	key := trialChamberBlockKey{dim: world.DimensionOverworld, x: x, y: y, z: z}

	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("试炼刷怪笼未处理右键交互")
	}
	activated, ok := trialChamberTestState(t, instance, key)
	if !ok || !activated.Active || len(activated.MobIDs) != 1 {
		t.Fatalf("激活状态错误：%+v", activated)
	}
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取方块实体失败：%v", err)
	}
	if entity.TypeID != trialSpawnerBlockEntityTypeID() || !entity.TrialSpawnerActive || len(entity.TrialSpawnerMobIDs) != 1 {
		t.Fatalf("激活后方块实体 = %+v", entity)
	}

	if err := instance.testWorld().Flush(); err != nil {
		t.Fatalf("保存世界失败：%v", err)
	}
	stored, err := world.LoadChunk(instance.config.WorldDir, x>>4, z>>4)
	if err != nil || stored == nil {
		t.Fatalf("读取磁盘区块失败：%v", err)
	}
	storedEntity, ok := stored.BlockEntityAt(x&15, y, z&15)
	if !ok || !storedEntity.TrialSpawnerActive || len(storedEntity.TrialSpawnerMobIDs) != 1 {
		t.Fatalf("磁盘方块实体缺少激活状态：%+v ok=%v", storedEntity, ok)
	}

	// 卸载重载后首次交互应从方块实体恢复，不得重新生成第二波生物。
	reloadTrialChamberChunk(t, instance, world.DimensionOverworld, x, y, z)
	mobsBefore := len(instance.mobs)
	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("重载后试炼刷怪笼未处理右键交互")
	}
	if len(instance.mobs) != mobsBefore {
		t.Fatalf("重载后重复激活生成了额外生物：before=%d after=%d", mobsBefore, len(instance.mobs))
	}
	restored, ok := trialChamberTestState(t, instance, key)
	if !ok || !restored.Active || len(restored.MobIDs) != 1 {
		t.Fatalf("重载后未恢复激活状态：%+v ok=%v", restored, ok)
	}

	// 清空波次并推进到冷却，再重载：冷却状态不得被重复激活重置。
	killTrialChamberMobs(instance, restored.MobIDs)
	instance.tickTrialSpawners()
	for i := 0; i < 20; i++ {
		instance.tickTrialSpawners()
	}
	for i := 0; i < 20; i++ {
		instance.tickTrialSpawners()
	}
	cooling, ok := trialChamberTestState(t, instance, key)
	if !ok || cooling.Cooldown != trialSpawnerCooldownTicks {
		t.Fatalf("清空后未进入冷却：%+v ok=%v", cooling, ok)
	}
	reloadTrialChamberChunk(t, instance, world.DimensionOverworld, x, y, z)
	mobsBefore = len(instance.mobs)
	if !instance.tryUseTrialSpawner(player, instance.testWorld(), world.DimensionOverworld, x, y, z, state) {
		t.Fatal("冷却重载后试炼刷怪笼未处理右键交互")
	}
	if len(instance.mobs) != mobsBefore {
		t.Fatalf("冷却状态被重复激活：before=%d after=%d", mobsBefore, len(instance.mobs))
	}
	restored, ok = trialChamberTestState(t, instance, key)
	if !ok || restored.Active || restored.Cooldown != trialSpawnerCooldownTicks {
		t.Fatalf("重载后未恢复冷却状态：%+v ok=%v", restored, ok)
	}
}
