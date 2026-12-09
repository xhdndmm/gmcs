//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestTrackedAliveIndexChangedDetection 验证存活索引的“自上一帧无变化”
// 判定：集合与位置都相同的相邻帧返回 false；新实体、位置/维度变化、
// 集合缩减与高 ID 返回 true。该判定是 tickEntityTracking 批量跳过
// 清理扫描的前提，误判为 false 会漏发 Remove Entities。
func TestTrackedAliveIndexChangedDetection(t *testing.T) {
	var index trackedAliveIndex

	index.reset()
	index.set(world.DimensionOverworld, 1, 10, 20)
	index.set(world.DimensionOverworld, 2, 30, 40)
	if !index.changed() {
		t.Fatal("首帧应视为有变化")
	}

	index.reset()
	index.set(world.DimensionOverworld, 1, 10, 20)
	index.set(world.DimensionOverworld, 2, 30, 40)
	if index.changed() {
		t.Fatal("集合与位置都相同的相邻帧不应视为变化")
	}

	index.reset()
	index.set(world.DimensionOverworld, 1, 10.5, 20)
	index.set(world.DimensionOverworld, 2, 30, 40)
	if !index.changed() {
		t.Fatal("水平位置变化未被检测")
	}

	index.reset()
	index.set(world.DimensionNether, 1, 10.5, 20)
	index.set(world.DimensionOverworld, 2, 30, 40)
	if !index.changed() {
		t.Fatal("维度变化未被检测")
	}

	// 集合缩减（实体销毁）：数量变化必须被视为变化。
	index.reset()
	index.set(world.DimensionNether, 1, 10.5, 20)
	if !index.changed() {
		t.Fatal("实体消失未被检测")
	}

	// 数量相同但 ID 被替换（销毁 + 新增）：新 ID 必须被视为变化。
	index.reset()
	index.set(world.DimensionNether, 1, 10.5, 20)
	index.set(world.DimensionOverworld, 3, 30, 40)
	if !index.changed() {
		t.Fatal("实体 ID 替换未被检测")
	}

	// 高 ID 走 map 回退：保守地始终视为变化。
	highID := int32(trackedIDBitsetSize + 5)
	index.reset()
	index.set(world.DimensionOverworld, highID, 1, 2)
	index.reset()
	index.set(world.DimensionOverworld, highID, 1, 2)
	if !index.changed() {
		t.Fatal("高 ID 帧应保守视为变化")
	}
}

// TestEntityTrackingStableFramesKeepAndRemove 验证稳定帧批处理不会误删
// 跟踪集，同时实体消失后的清理仍然生效（存活集合变化必须使批量跳过失效）。
func TestEntityTrackingStableFramesKeepAndRemove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "StableFrames")
	player := findSession(t, instance, "StableFrames")
	processBarrier(t, conn)

	x, y, z, _, _ := player.playerPosition()
	stack, err := item.FromName("minecraft:dirt", 1)
	if err != nil {
		t.Fatal(err)
	}
	dropped := instance.spawnItem(world.DimensionOverworld, stack, x+10, y, z, 0, 0, 0, 1000)
	if dropped == nil {
		t.Fatal("spawnItem returned nil")
	}
	if payload := expectPlayPacket(t, conn, protocol.PlayPacketIDAddEntity); parseAddEntityID(t, payload) != dropped.ID {
		t.Fatalf("AddEntity id = %d, want item %d", parseAddEntityID(t, payload), dropped.ID)
	}

	// 多帧完全静止：清理扫描被批量跳过，跟踪集必须保持不变。
	for i := 0; i < 8; i++ {
		instance.tick()
	}
	if _, ok := trackedEntityIDs(t, instance, player)[dropped.ID]; !ok {
		t.Fatal("稳定帧误删了仍在范围内的实体")
	}

	// 实体从世界表消失（销毁/过期）：下一帧必须清理跟踪集并补发移除。
	instance.entityMu.Lock()
	delete(instance.items, dropped.ID)
	instance.entityMu.Unlock()
	runTicks(instance, 1)
	if _, ok := trackedEntityIDs(t, instance, player)[dropped.ID]; ok {
		t.Fatal("实体消失后仍留在跟踪集")
	}
	removePayload := expectPlayPacket(t, conn, protocol.PlayPacketIDRemoveEntities)
	if _, ok := parseRemovedEntityIDs(t, removePayload)[dropped.ID]; !ok {
		t.Fatalf("RemoveEntities does not contain item %d", dropped.ID)
	}
}

// TestEntityTrackingPlayerReAddAfterLeavingRange 验证玩家实体的稳定帧
// 批处理：玩家移动/离开范围会让跳过条件失效，回到范围内必须重新下发
// Add Entity（玩家实体加入扫描不会被旧的“已结算”状态永久跳过）。
func TestEntityTrackingPlayerReAddAfterLeavingRange(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, connA := joinServer(t, cfg, "BatchA")
	playerA := findSession(t, instance, "BatchA")
	processBarrier(t, connA)

	connB := joinAt(t, cfg, connA.RemoteAddr().String(), "BatchB")
	playerB := findSession(t, instance, "BatchB")
	processBarrier(t, connB)

	// 两帧静止：A/B 在出生点附近应互相跟踪，且后续静止帧不会误删。
	runTicks(instance, 2)
	if _, ok := trackedEntityIDs(t, instance, playerA)[playerB.entityID]; !ok {
		t.Fatal("Beta 的玩家实体未被 Alpha 跟踪")
	}
	if _, ok := trackedEntityIDs(t, instance, playerB)[playerA.entityID]; !ok {
		t.Fatal("Alpha 的玩家实体未被 Beta 跟踪")
	}
	runTicks(instance, 3)
	if _, ok := trackedEntityIDs(t, instance, playerA)[playerB.entityID]; !ok {
		t.Fatal("静止帧误删了玩家实体跟踪")
	}

	bx, by, bz, _, _ := playerB.playerPosition()
	playerB.setPlayerPosition(bx+300, by, bz, 0, 0)
	runTicks(instance, 1)
	if _, ok := trackedEntityIDs(t, instance, playerA)[playerB.entityID]; ok {
		t.Fatal("离开范围后仍跟踪 Beta 的玩家实体")
	}

	// 回到范围内：加入扫描必须重新执行并补发。
	playerB.setPlayerPosition(bx, by, bz, 0, 0)
	runTicks(instance, 1)
	if _, ok := trackedEntityIDs(t, instance, playerA)[playerB.entityID]; !ok {
		t.Fatal("回到范围后未重新跟踪 Beta 的玩家实体")
	}
	if _, ok := trackedEntityIDs(t, instance, playerB)[playerA.entityID]; !ok {
		t.Fatal("回到范围后 Beta 未重新跟踪 Alpha 的玩家实体")
	}
}

// TestEntityTrackingNewPlayerJoinsSettled 验证稳定帧之后有新玩家加入时，
// 新建跟踪集会使“玩家互相可见性已结算”状态失效：新玩家与其范围内的
// 其他玩家必须互相跟踪。
func TestEntityTrackingNewPlayerJoinsSettled(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, connA := joinServer(t, cfg, "SettledA")
	playerA := findSession(t, instance, "SettledA")
	processBarrier(t, connA)
	runTicks(instance, 3) // 单玩家：进入稳定帧

	connB := joinAt(t, cfg, connA.RemoteAddr().String(), "SettledB")
	playerB := findSession(t, instance, "SettledB")
	processBarrier(t, connB)
	runTicks(instance, 2)

	if _, ok := trackedEntityIDs(t, instance, playerA)[playerB.entityID]; !ok {
		t.Fatal("新玩家未被已有玩家跟踪")
	}
	if _, ok := trackedEntityIDs(t, instance, playerB)[playerA.entityID]; !ok {
		t.Fatal("新玩家未跟踪已有玩家")
	}
}
