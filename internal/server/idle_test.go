//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestIdleReleaseStages 验证无玩家时按阶段释放：运行时缓存、实体、空闲维度
// 分别由三个时间阈值控制，而不是在最后一名玩家退出时一次性清空。
func TestIdleReleaseStages(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "IdleStages")
	player := findSession(t, instance, "IdleStages")
	gameWorld := instance.testWorld()
	nether := instance.worldFor(world.DimensionNether)
	if nether == nil {
		t.Fatal("下界世界不可用")
	}
	if _, err := nether.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	mob := instance.addMob(world.DimensionOverworld, mobZombie, 0.5, float64(world.FlatGroundLevel+1), 0.5)
	if mob == nil {
		t.Fatal("生成测试生物失败")
	}
	instance.hopperMu.Lock()
	instance.hoppers[containerKey{dim: world.DimensionOverworld, x: 0, y: 64, z: 0}] = &hopperState{}
	instance.hopperMu.Unlock()

	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, player.uuid)

	// Windows/部分 CI 的 time.Now 分辨率可能高于 1ns；先等待一个可观测的时间
	// 间隔，确保使用纳秒级测试延迟时 idleSince 已真正经过。
	time.Sleep(20 * time.Millisecond)

	// 阶段 1：清运行时缓存，保留实体。
	instance.idleMu.Lock()
	instance.idleStage1Delay = time.Nanosecond
	instance.idleStage2Delay = time.Hour
	instance.idleStage3Delay = time.Hour
	instance.idleMu.Unlock()
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	instance.hopperMu.Lock()
	hoppers := len(instance.hoppers)
	instance.hopperMu.Unlock()
	if hoppers != 0 {
		t.Fatalf("阶段 1 后漏斗缓存仍有 %d 条", hoppers)
	}
	instance.entityMu.Lock()
	mobs := len(instance.mobs)
	instance.entityMu.Unlock()
	if mobs == 0 {
		t.Fatal("阶段 1 不应清空实体")
	}
	if gameWorld.ChunkCount() != 0 {
		t.Fatalf("空闲区块未释放：%d", gameWorld.ChunkCount())
	}

	// 阶段 2：持久化并清空实体。
	instance.idleMu.Lock()
	instance.idleStage2Delay = time.Nanosecond
	instance.idleMu.Unlock()
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	mobs = len(instance.mobs)
	instance.entityMu.Unlock()
	if mobs != 0 {
		t.Fatalf("阶段 2 后实体仍有 %d 个", mobs)
	}

	// 阶段 3：关闭非主世界维度。
	instance.idleMu.Lock()
	instance.idleStage3Delay = time.Nanosecond
	instance.idleMu.Unlock()
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	instance.worldMu.RLock()
	_, stillOpen := instance.worlds[world.DimensionNether]
	instance.worldMu.RUnlock()
	if stillOpen {
		t.Fatal("阶段 3 后下界世界仍被保留")
	}

	// 阶段 4：关闭包括主世界在内的全部维度；再次访问时按需重建。
	instance.idleMu.Lock()
	instance.idleStage4Delay = time.Nanosecond
	instance.idleMu.Unlock()
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	instance.worldMu.RLock()
	worldCount := len(instance.worlds)
	instance.worldMu.RUnlock()
	if worldCount != 0 {
		t.Fatalf("阶段 4 后仍保留 %d 个世界对象", worldCount)
	}
	if rebuilt := instance.worldFor(world.DimensionOverworld); rebuilt == nil {
		t.Fatal("阶段 4 后主世界无法按需重建")
	}
}

// TestIdleTickDoesNotReloadChunks 验证无玩家时后台 tick 不推进实体模拟：
// 生物 tick 会通过方块查询重新加载刚被空闲卸载的区块，形成每 5 秒一次的
// unload→load→save 抖动（TODO 已知限制）。tickBackground 在无已加入玩家
// 时应保持区块全部卸载；tick() 仍保留测试用的确定性实体推进。
func TestIdleTickDoesNotReloadChunks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "IdleTicker")
	player := findSession(t, instance, "IdleTicker")
	gameWorld := instance.testWorld()
	if mob := instance.addMob(world.DimensionOverworld, mobZombie, 0.5, float64(world.FlatGroundLevel+1), 0.5); mob == nil {
		t.Fatal("生成测试生物失败")
	}
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, player.uuid)
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	if got := gameWorld.ChunkCount(); got != 0 {
		t.Fatalf("空闲卸载后仍有 %d 个区块", got)
	}
	instance.entityMu.Lock()
	mobs := len(instance.mobs)
	instance.entityMu.Unlock()
	if mobs == 0 {
		t.Fatal("阶段 1 不应清空实体；测试前提不成立")
	}
	for i := 0; i < 100; i++ {
		instance.tickBackground()
	}
	if got := gameWorld.ChunkCount(); got != 0 {
		t.Fatalf("无玩家 tick 重新加载了 %d 个区块", got)
	}
	// 对照组：tick() 保持旧的确定性实体推进语义（测试依赖）。
	for i := 0; i < 5; i++ {
		instance.tick()
	}
	if got := gameWorld.ChunkCount(); got == 0 {
		t.Fatal("tick() 应保留无玩家时的实体推进语义")
	}
}

// TestSpawnChunkAndEmptyWorldTickingAlignment 验证 1.21.9+ 无常驻出生点区块语义：
//   - 从未有玩家加入且无 /forceload 时，无玩家 tick 不推进实体模拟；
//   - 玩家离开后在原版 300 tick（EMPTY_TIME_NO_TICK）窗口内继续模拟，第 301 tick 暂停；
//   - 存在 /forceload 强加载区块时，即使无玩家且超过 300 tick 仍保持模拟。
func TestSpawnChunkAndEmptyWorldTickingAlignment(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.closeWorlds()

	// 1) 从未有玩家加入：不激活出生点常驻 ticking
	if srv.shouldSimulateEntities(nil) {
		t.Fatal("新启动且无玩家/无 forceload 时不应推进实体模拟")
	}

	// 2) 模拟玩家加入后再离开：前 300 tick 继续模拟，第 301 tick 暂停
	joined := &session{}
	joined.joined.Store(true)
	if !srv.shouldSimulateEntities([]*session{joined}) {
		t.Fatal("有已加入玩家时应推进实体模拟")
	}
	for i := 1; i <= emptyWorldTickGrace; i++ {
		if !srv.shouldSimulateEntities(nil) {
			t.Fatalf("玩家离开后第 %d tick 应在 300 tick 宽限期内继续模拟", i)
		}
	}
	if srv.shouldSimulateEntities(nil) {
		t.Fatal("超过 300 tick 宽限期且无 forceload 时应暂停实体模拟")
	}

	// 3) 添加 /forceload 强加载区块：即使无玩家且超过 300 tick 也继续模拟
	srv.forceLoadMu.Lock()
	if srv.forceLoaded == nil {
		srv.forceLoaded = make(map[world.Dimension]map[world.ChunkPos]struct{})
	}
	srv.forceLoaded[world.DimensionOverworld] = map[world.ChunkPos]struct{}{{X: 0, Z: 0}: {}}
	srv.forceLoadMu.Unlock()
	if !srv.shouldSimulateEntities(nil) {
		t.Fatal("存在 /forceload 强加载区块时无玩家也应继续模拟")
	}
}
