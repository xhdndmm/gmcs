//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"io"
	"math"
	"sync"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"

	"gmcs/internal/world"
)

// TestChunkStreamingOnMovement 验证玩家跨越区块边界后服务器增量发送新区块
// （Set Center Chunk → Chunk Data）并卸载超出视距的旧区块（Forget Level Chunk）。
func TestChunkStreamingOnMovement(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Walker")
	_, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)

	// 移动到区块 (10, 0)：距原中心 10 > 视距 2+2，区块 (0,0) 等应被卸载。
	// 逐 tick 速度上限为 10 格/包，这里按 8 格一步分步移动。
	walkTo(t, conn, instance, 10*16+0.5, spawnZ)

	expectPlayPacket(t, conn, protocol.PlayPacketIDSetCenterChunk)
	expectPlayPacket(t, conn, protocol.PlayPacketIDChunkData)
	unload := expectPlayPacket(t, conn, protocol.PlayPacketIDForgetLevelChunk)
	// Forget Level Chunk 的字段顺序为 Z、X。
	_, offset, err := protocol.DecodeVarInt(unload)
	if err != nil {
		t.Fatal(err)
	}
	z, offset, err := protocol.DecodeInt32(unload, offset)
	if err != nil {
		t.Fatal(err)
	}
	x, _, err := protocol.DecodeInt32(unload, offset)
	if err != nil {
		t.Fatal(err)
	}
	if absInt(int(x-10)) <= 4 && absInt(int(z)) <= 4 {
		t.Fatalf("unloaded chunk (%d,%d) is still within the view limit", x, z)
	}
}

// TestChunkUnloadFarFromPlayers 验证远离所有玩家的区块会从世界内存缓存中卸载
// （长时间跑图后内存占用保持有界），玩家附近的区块保留，
// 且被卸载的区块可以正常重新加载。
// stableChunkCount 等待异步视距区块发送完成，返回稳定的区块数量。
func stableChunkCount(gameWorld *world.World) int {
	count := gameWorld.ChunkCount()
	for stable := 0; stable < 5; {
		time.Sleep(10 * time.Millisecond)
		if next := gameWorld.ChunkCount(); next == count {
			stable++
		} else {
			count = next
			stable = 0
		}
	}
	return count
}

func TestChunkUnloadFarFromPlayers(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Explorer")
	// -race 下 500 次同步加载可能超过 joinAt 的 30 秒读超时；
	// 连接超时会导致玩家断开并触发 unloadNow。
	_ = conn.SetDeadline(time.Time{})

	nearCount := stableChunkCount(instance.testWorld())
	if nearCount == 0 {
		t.Fatal("玩家附近应已加载区块")
	}

	// 模拟跑图：加载一组远离出生点的区块（如玩家绕了一圈后离开）。
	// -race 下 500 个区块生成可能超过 playTimeout；周期性发送 Client Tick
	// End，保持会话读循环活跃，避免测试被误判为客户端空闲断开。
	for i := 0; i < 500; i++ {
		if i%32 == 0 {
			_ = protocol.WritePacketWithCompression(conn,
				protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientTickEnd),
				compressionThreshold)
		}
		if _, err := instance.testWorld().Chunk(100+i%50, 100+i/50); err != nil {
			t.Fatal(err)
		}
	}
	// 加入流程的后台预取可能比 nearCount 采样晚完成；等其稳定后再记录
	// 基线，避免把“预取恰好完成”误判为跑图区块未加载。
	loadedCount := stableChunkCount(instance.testWorld())
	if loadedCount < nearCount+500 {
		t.Fatalf("加载跑图区块后 ChunkCount() = %d, want at least %d", loadedCount, nearCount+500)
	}

	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	if got := instance.testWorld().ChunkCount(); got >= loadedCount {
		t.Fatalf("卸载后 ChunkCount() = %d, 跑图区块未被移出内存", got)
	}
	if got := instance.testWorld().ChunkCount(); got > nearCount+64 {
		t.Fatalf("卸载后仍保留过多区块：ChunkCount() = %d, near=%d", got, nearCount)
	}

	// 被卸载的区块在再次访问时应能从磁盘恢复。
	chunk, err := instance.testWorld().Chunk(100, 100)
	if err != nil {
		t.Fatal(err)
	}
	if chunk == nil {
		t.Fatal("重新加载被卸载的区块返回 nil")
	}
}

// TestChunkUnloadEvictsPacketCache 验证区块卸载时同步驱逐区块帧缓存：
// 帧缓存条目持有 *world.Chunk 指针，若不驱逐会阻止已卸载区块被 GC，
// 长时间跑图后内存占用只增不减。回归背景：区块卸载只清 world 缓存，
// 帧缓存仍然强引用旧区块。
func TestChunkUnloadEvictsPacketCache(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "CacheWalker")
	gameWorld := instance.testWorld()
	dim := world.DimensionOverworld

	// 构造一个远离玩家的区块并填充帧缓存。
	pos := world.ChunkPos{X: 100, Z: 100}
	chunk, err := gameWorld.Chunk(pos.X, pos.Z)
	if err != nil {
		t.Fatal(err)
	}
	if frame := instance.chunkPacket(dim, pos, chunk); frame == nil {
		t.Fatal("chunkPacket 返回 nil")
	}
	key := chunkPacketKey{dim: dim, pos: pos}
	instance.chunkPackets.mu.Lock()
	_, cached := instance.chunkPackets.entries[key]
	instance.chunkPackets.mu.Unlock()
	if !cached {
		t.Fatal("帧缓存缺少刚编码的区块条目")
	}

	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	instance.chunkPackets.mu.Lock()
	_, cachedAfter := instance.chunkPackets.entries[key]
	instance.chunkPackets.mu.Unlock()
	if cachedAfter {
		t.Fatal("区块卸载后帧缓存仍持有该区块（阻止 GC，内存持续增长）")
	}

	// 世界缓存中该区块也已卸载：再次访问应重新加载（新指针）。
	reloaded, err := gameWorld.Chunk(pos.X, pos.Z)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded == chunk {
		t.Fatal("区块未被卸载（重新访问返回同一指针）")
	}
}

// TestIdleServerReleasesChunks 验证所有玩家退出后，卸载扫描会释放全部维度的
// 区块与区块帧缓存（空闲服务器不保留跑图积攒的内存）。
func TestIdleServerReleasesChunks(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Leaver")
	player := findSession(t, instance, "Leaver")
	gameWorld := instance.testWorld()
	dim := world.DimensionOverworld

	// 额外加载一个区块并做修改，同时填充区块帧缓存。
	pos := world.ChunkPos{X: 50, Z: 50}
	chunk, err := gameWorld.Chunk(pos.X, pos.Z)
	if err != nil {
		t.Fatal(err)
	}
	chunk.SetBlockState(0, 64, 0, world.StoneBlock)
	gameWorld.MarkDirty(chunk)
	if instance.chunkPacket(dim, pos, chunk) == nil {
		t.Fatal("chunkPacket 返回 nil")
	}
	key := chunkPacketKey{dim: dim, pos: pos}
	instance.chunkPackets.mu.Lock()
	_, cached := instance.chunkPackets.entries[key]
	instance.chunkPackets.mu.Unlock()
	if !cached {
		t.Fatal("帧缓存缺少测试区块条目")
	}
	if gameWorld.ChunkCount() == 0 {
		t.Fatal("玩家在线时应已加载区块")
	}

	// 所有玩家退出：卸载循环被唤醒并释放全部区块（轮询等待异步释放完成）。
	if err := conn.Close(); err != nil {
		t.Fatal(err)
	}
	waitPlayerOffline(t, instance, player.uuid)

	// 区块计数与帧缓存由空闲释放循环分两步更新：ChunkCount 可能在清空
	// cache 之前先归零，因此等待两个条件都满足，避免调度抖动导致假失败。
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		instance.chunkPackets.mu.Lock()
		remaining := len(instance.chunkPackets.entries)
		instance.chunkPackets.mu.Unlock()
		if gameWorld.ChunkCount() == 0 && remaining == 0 {
			break
		}
		time.Sleep(2 * time.Millisecond)
	}
	if got := gameWorld.ChunkCount(); got != 0 {
		t.Fatalf("空闲服务器未释放区块：ChunkCount() = %d", got)
	}
	instance.chunkPackets.mu.Lock()
	remaining := len(instance.chunkPackets.entries)
	instance.chunkPackets.mu.Unlock()
	if remaining != 0 {
		t.Fatalf("空闲服务器区块帧缓存剩余 %d 条", remaining)
	}

	// 被释放的修改已写盘：重新加载可读回。
	saved, err := world.LoadChunk(cfg.WorldDir, pos.X, pos.Z)
	if err != nil {
		t.Fatal(err)
	}
	if saved == nil {
		t.Fatal("释放前未把脏区块写入磁盘")
	}
	if got := saved.GetBlockState(0, 64, 0); got != world.StoneBlock {
		t.Fatalf("磁盘上的方块 = %d, want %d", got, world.StoneBlock)
	}
}

// TestChunkUnloadGraceWindow 验证服务器卸载宽限：区块首次判远后宽限期内
// 保留（不卸载），连续超出宽限后才真正释放——玩家在卸载边界来回移动时
// 不会反复加载/卸载/写盘。
func TestChunkUnloadGraceWindow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Graced")
	// 宽限取值远大于两次扫描之间的间隔（100ms），慢机器（-race）下
	// 调度延迟也不会造成“宽限内被误卸载”的误判。
	instance.chunkUnloadGrace = 400 * time.Millisecond
	gameWorld := instance.testWorld()
	nearCount := stableChunkCount(gameWorld)

	// 加载一组远离玩家的区块（模拟跑图后离开了该区域）。
	for i := 0; i < 40; i++ {
		if _, err := gameWorld.Chunk(100+i, 100); err != nil {
			t.Fatal(err)
		}
	}

	// 加入流程的后台预取可能晚于 nearCount 采样完成；以稳定后的实际数量
	// 作为基线，避免把预取完成误判为宽限期失败。
	loadedCount := stableChunkCount(gameWorld)
	if loadedCount < nearCount+40 {
		t.Fatalf("加载跑图区块后 ChunkCount() = %d, want at least %d", loadedCount, nearCount+40)
	}

	// 第一次扫描：区块首次判远，进入宽限期（保留）。
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	if got := gameWorld.ChunkCount(); got != loadedCount {
		t.Fatalf("宽限期内 ChunkCount() = %d, want %d", got, loadedCount)
	}

	// 宽限期内再次扫描：仍保留（计时未超）。
	time.Sleep(100 * time.Millisecond)
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	if got := gameWorld.ChunkCount(); got != loadedCount {
		t.Fatalf("宽限期内第二次扫描后 ChunkCount() = %d, want %d", got, loadedCount)
	}

	// 超过宽限后：远处区块被释放，玩家附近区块保留。
	time.Sleep(450 * time.Millisecond)
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	if got := gameWorld.ChunkCount(); got >= loadedCount {
		t.Fatalf("超出宽限后 ChunkCount() = %d, 远处区块未被释放（loaded=%d）", got, loadedCount)
	}
	if got := gameWorld.ChunkCount(); got > nearCount+64 {
		t.Fatalf("超出宽限后仍保留过多区块：ChunkCount() = %d, near=%d", got, nearCount)
	}
}

// TestIdleDimensionReleasedAfterGrace 验证无玩家维度的延迟释放：玩家在
// 其他维度时，空闲维度的全部区块（含脏区块写盘）在宽限到期后被释放，
// 玩家所在维度的区块不受影响。
func TestIdleDimensionReleasedAfterGrace(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "DimensionHopper")

	nether := instance.worldFor(world.DimensionNether)
	if nether == nil {
		t.Fatal("下界世界不可用")
	}
	for i := 0; i < 3; i++ {
		if _, err := nether.Chunk(i, 0); err != nil {
			t.Fatal(err)
		}
	}
	if got := nether.ChunkCount(); got != 3 {
		t.Fatalf("下界 ChunkCount() = %d, want 3", got)
	}
	// 三个区块都加载完成后再把宽限设为 0，避免服务器 tick 线程在 race
	// 慢速生成期间抢先执行空闲释放，干扰 ChunkCount 断言。
	instance.dimensionIdleGrace = 0
	overworldCount := instance.testWorld().ChunkCount()
	if overworldCount == 0 {
		t.Fatal("主世界应已加载玩家附近区块")
	}

	// 玩家仍在主世界：下界无玩家 → 空闲释放；主世界区块保留。
	if err := instance.unloadFarChunks(); err != nil {
		t.Fatal(err)
	}
	if got := nether.ChunkCount(); got != 0 {
		t.Fatalf("空闲下界未释放区块：ChunkCount() = %d", got)
	}
	if got := instance.testWorld().ChunkCount(); got != overworldCount {
		t.Fatalf("玩家所在维度区块不应被释放：%d → %d", overworldCount, got)
	}

	// 释放后的下界可重新加载（按需从磁盘恢复）。
	reloaded, err := nether.Chunk(0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if reloaded == nil {
		t.Fatal("重新加载下界区块返回 nil")
	}
}

// TestChunkPrefetchExtraRing 验证预取范围比发送范围多一圈：进入世界后
// 视距+1 环带的区块已在后台加载（跨区块时发送路径无需等待磁盘/生成器）。
func TestChunkPrefetchExtraRing(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Prefetcher") // joinServer 内部把视距设为 2
	player := findSession(t, instance, "Prefetcher")
	gameWorld := instance.testWorld()

	x, _, z, _, _ := player.playerPosition()
	centerChunkX := int(math.Floor(x)) >> 4
	centerChunkZ := int(math.Floor(z)) >> 4
	// 视距 2，预取半径 3：检查半径 3 的环带区块（视距之外、预取之内）。
	blockX := (centerChunkX + 3) * 16
	blockZ := centerChunkZ * 16

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if gameWorld.ChunkLoaded(blockX, blockZ) {
			return // 预取完成
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("视距+1 环带区块未被预取（跨区块时会发生同步等待）")
}

// TestChunkPacketSingleflight 验证同一区块的并发未命中请求只编码一次：
// 全部调用者领取同一份共享帧（并发进入世界的玩家不会重复编码/压缩）。
func TestChunkPacketSingleflight(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, _ := joinServer(t, cfg, "Stormer")
	gameWorld := instance.testWorld()

	pos := world.ChunkPos{X: 120, Z: 120}
	chunk, err := gameWorld.Chunk(pos.X, pos.Z)
	if err != nil {
		t.Fatal(err)
	}
	dim := world.DimensionOverworld

	const workers = 8
	frames := make([][]byte, workers)
	missesBefore := instance.chunkPackets.misses.Load()
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()
			<-start
			frames[index] = instance.chunkPacket(dim, pos, chunk)
		}(i)
	}
	close(start)
	wg.Wait()

	if got := instance.chunkPackets.misses.Load() - missesBefore; got != 1 {
		t.Fatalf("并发请求编码了 %d 次，want 1（singleflight 未合并）", got)
	}
	base := frames[0]
	if len(base) == 0 {
		t.Fatal("chunkPacket 返回空帧")
	}
	for i, frame := range frames {
		if len(frame) == 0 {
			t.Fatalf("调用者 %d 收到空帧", i)
		}
		if &frame[0] != &base[0] {
			t.Fatalf("调用者 %d 未领取共享帧（重复编码/分配）", i)
		}
	}
}

// TestReleaseChunkCachesDropsBlockEntityState 验证区块卸载后丢弃相关的
// 方块实体/计划刻运行时状态：保留它们会让 tick 循环通过方块查询重新加载
// 已卸载区块（熔炉写回、红石计划刻、流体计划刻）。
func TestReleaseChunkCachesDropsBlockEntityState(t *testing.T) {
	instance := &Server{
		furnaces:         make(map[containerKey]*furnaceState),
		brewings:         make(map[containerKey]*brewingState),
		composterDue:     make(map[composterKey]int64),
		redstoneTicks:    make(map[scheduledTickKey]int),
		redstoneOrder:    make(map[scheduledTickKey]int64),
		redstonePriority: make(map[scheduledTickKey]int),
		torchToggles:     make(map[containerKey][]int64),
		fluidTicks:       make(map[scheduledTickKey]int),
		containers:       make(map[containerKey]*containerState),
	}
	dim := world.DimensionOverworld
	unloadedKey := containerKey{dim: dim, x: 40*16 + 1, y: 70, z: 40*16 + 1}
	keptKey := containerKey{dim: dim, x: 1, y: 70, z: 1}
	instance.furnaces[unloadedKey] = &furnaceState{}
	instance.furnaces[keptKey] = &furnaceState{}
	instance.brewings[unloadedKey] = &brewingState{}
	instance.brewings[keptKey] = &brewingState{}
	instance.composterDue[composterKey{dim: dim, x: unloadedKey.x, y: unloadedKey.y, z: unloadedKey.z}] = 1
	instance.composterDue[composterKey{dim: dim, x: keptKey.x, y: keptKey.y, z: keptKey.z}] = 1
	unloadedTickKey := scheduledTickKey{containerKey: unloadedKey, kind: "minecraft:stone"}
	keptTickKey := scheduledTickKey{containerKey: keptKey, kind: "minecraft:stone"}
	unloadedFluidKey := scheduledTickKey{containerKey: unloadedKey, kind: waterBlockName}
	keptFluidKey := scheduledTickKey{containerKey: keptKey, kind: waterBlockName}
	instance.redstoneTicks[unloadedTickKey] = 1
	instance.redstoneTicks[keptTickKey] = 1
	instance.redstoneOrder[unloadedTickKey] = 1
	instance.redstoneOrder[keptTickKey] = 1
	instance.redstonePriority[unloadedTickKey] = 1
	instance.redstonePriority[keptTickKey] = 1
	instance.torchToggles[unloadedKey] = []int64{1}
	instance.torchToggles[keptKey] = []int64{1}
	instance.fluidTicks[unloadedFluidKey] = 1
	instance.fluidTicks[keptFluidKey] = 1

	instance.releaseChunkCaches(dim, []world.ChunkPos{{X: 40, Z: 40}})

	if _, ok := instance.furnaces[unloadedKey]; ok {
		t.Fatal("已卸载区块的熔炉状态未丢弃")
	}
	if _, ok := instance.brewings[unloadedKey]; ok {
		t.Fatal("已卸载区块的酿造台状态未丢弃")
	}
	if _, ok := instance.composterDue[composterKey{dim: dim, x: unloadedKey.x, y: unloadedKey.y, z: unloadedKey.z}]; ok {
		t.Fatal("已卸载区块的堆肥桶到期项未丢弃")
	}
	if _, ok := instance.redstoneTicks[unloadedTickKey]; ok {
		t.Fatal("已卸载区块的红石计划刻未丢弃")
	}
	if _, ok := instance.redstoneOrder[unloadedTickKey]; ok {
		t.Fatal("已卸载区块的红石调度序号未丢弃")
	}
	if _, ok := instance.redstonePriority[unloadedTickKey]; ok {
		t.Fatal("已卸载区块的红石优先级未丢弃")
	}
	if _, ok := instance.torchToggles[unloadedKey]; ok {
		t.Fatal("已卸载区块的火把熔断记录未丢弃")
	}
	if _, ok := instance.fluidTicks[unloadedFluidKey]; ok {
		t.Fatal("已卸载区块的流体计划刻未丢弃")
	}
	if _, ok := instance.furnaces[keptKey]; !ok {
		t.Fatal("其他区块的熔炉状态被误删")
	}
	if _, ok := instance.redstoneTicks[keptTickKey]; !ok {
		t.Fatal("其他区块的红石计划刻被误删")
	}
	if _, ok := instance.fluidTicks[keptFluidKey]; !ok {
		t.Fatal("其他区块的流体计划刻被误删")
	}
}

// TestTickDropsStateForUnloadedChunks 验证熔炉/酿造台 tick 在遇到已卸载
// 区块的状态时只丢弃缓存，不会为了写回而重新加载区块。
func TestTickDropsStateForUnloadedChunks(t *testing.T) {
	dim := world.DimensionOverworld
	gameWorld, err := world.Open(t.TempDir(), world.FlatGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer gameWorld.Close()
	instance := &Server{
		worlds:   map[world.Dimension]*world.World{dim: gameWorld},
		furnaces: make(map[containerKey]*furnaceState),
		brewings: make(map[containerKey]*brewingState),
		config:   config.Default(),
	}
	pos := [3]int{40*16 + 1, world.FlatGroundLevel, 40*16 + 1}
	furnace := &furnaceState{dim: dim, pos: pos}
	brewing := &brewingState{dim: dim, pos: pos}
	furnaceKey := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	instance.furnaces[furnaceKey] = furnace
	instance.brewings[furnaceKey] = brewing
	instance.tickFurnaces()
	instance.tickBrewingStands()
	if _, ok := instance.furnaces[furnaceKey]; ok {
		t.Fatal("未卸载区块的熔炉状态未丢弃")
	}
	if _, ok := instance.brewings[furnaceKey]; ok {
		t.Fatal("未卸载区块的酿造台状态未丢弃")
	}
	if got := gameWorld.ChunkCount(); got != 0 {
		t.Fatalf("tick 重新加载了 %d 个区块", got)
	}
}

// TestImmediateChunkUnloadOnPlayerMove 验证玩家移动使旧区块离开视野后，
// 通过 unloadNow 立即触发卸载而无需等待 5 秒周期扫描。
func TestImmediateChunkUnloadOnPlayerMove(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.ViewDistance = 2
	cfg.SpawnMonsters = false
	srv, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer srv.closeWorlds()
	srv.chunkUnloadInterval = time.Hour
	srv.chunkUnloadGrace = 0

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go srv.chunkUnloadLoop(ctx)

	w := srv.testWorld()
	if _, err := w.Chunk(0, 0); err != nil {
		t.Fatal(err)
	}
	// 构造一个已加入且持有 (0,0) 已发送记录的会话，并将其移至远方 (40,0) 区块。
	player := &session{
		server:     srv,
		name:       "Mover",
		uuid:       [16]byte{0x42},
		sentChunks: map[world.ChunkPos]struct{}{{X: 0, Z: 0}: {}},
		writer:     io.Discard,
	}
	player.joined.Store(true)
	player.setPlayerPosition(40*16+0.5, 65, 0.5, 0, 0)
	srv.mu.Lock()
	srv.players[player.uuid] = player
	srv.mu.Unlock()

	if err := player.syncChunks(40, 0); err != nil {
		t.Fatalf("syncChunks: %v", err)
	}
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if !w.ChunkLoaded(0, 0) {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("远距区块 (0,0) 未在玩家移动后即时卸载")
}
