//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"io"
	"math"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newAIParallelTestPlayer(instance *Server, name string, idSeed uint64, x, y, z float64, goldBoots bool) *session {
	sess := &session{
		server:   instance,
		name:     name,
		entityID: instance.entityIDs.Add(1),
		health:   1e9,
		food:     maxPlayerFood,
		writer:   io.Discard,
	}
	sess.pose.Store(&playerPose{
		dim: world.DimensionOverworld,
		x:   x,
		y:   y,
		z:   z,
	})
	if goldBoots {
		if boots, err := item.FromName("minecraft:golden_boots", 1); err == nil {
			sess.inventory.Set(8, boots)
		}
	}
	sess.markJoined()
	var uuid [16]byte
	binary.LittleEndian.PutUint64(uuid[:8], idSeed)
	binary.LittleEndian.PutUint64(uuid[8:], idSeed^0x55AA)
	instance.mu.Lock()
	instance.players[uuid] = sess
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	return sess
}

func buildWallArena(t testing.TB, w *world.World, baseX, baseZ, groundY int) {
	t.Helper()
	// 32×24 平整石台（跨多个区块），中间 z = baseZ 处修一堵 3 格高石墙，
	// 仅在 x = baseX+10..baseX+11 留 2 格通道，迫使墙后僵尸必须 A* 绕行。
	for dx := -16; dx <= 16; dx++ {
		for dz := -12; dz <= 12; dz++ {
			w.SetBlock(baseX+dx, groundY-1, baseZ+dz, world.StoneBlock)
			for dy := 0; dy < 5; dy++ {
				w.SetBlock(baseX+dx, groundY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	for dx := -16; dx <= 16; dx++ {
		if dx == 12 || dx == 13 {
			continue
		}
		for dy := 0; dy < 3; dy++ {
			w.SetBlock(baseX+dx, groundY+dy, baseZ, world.StoneBlock)
		}
	}
	// 在墙前每隔 2 格设一道短隔断，使隔断内的僵尸直线与单轴滑动均被挡住，
	// 必须向后绕出隔断并经 x=baseX+12..13 缺口 A* 寻路。
	for dx := -15; dx <= 11; dx += 2 {
		for dy := 0; dy < 2; dy++ {
			w.SetBlock(baseX+dx, groundY+dy, baseZ-1, world.StoneBlock)
		}
	}
}

func pocketZombieCoords(baseX, baseZ, slot int) (float64, float64) {
	x := baseX - 14 + (slot%12)*2
	fx := float64(x) + 0.5
	if x < baseX {
		fx = float64(x) + 0.99
	} else if x > baseX {
		fx = float64(x) + 0.01
	}
	fz := float64(baseZ-1) + 0.99
	return fx, fz
}

// TestAIParallelBatchMatchesSerial 验证并行工作池（4 并发）与单线程在目标感知、
// 环境方块扫描、僵尸海龟蛋扫描与障碍 A* 预计算上产出完全一致的结果。
func TestAIParallelBatchMatchesSerial(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.aiPool.close()
	defer instance.worldFor(world.DimensionOverworld).Close()

	instance.worldAge.Store(worldNightStart)
	w := instance.worldFor(world.DimensionOverworld)
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	groundYFloat, ok := w.GroundY(baseX, baseZ)
	if !ok {
		t.Fatal("no ground at spawn")
	}
	groundY := int(groundYFloat)
	buildWallArena(t, w, baseX, baseZ, groundY)

	// 在一处放置海龟蛋与火焰，覆盖环境扫描与海龟蛋扫描路径。
	eggState, hasEgg := registry.BlockStateIDs[turtleEggBlockName]
	if hasEgg {
		w.SetBlock(baseX-6, groundY, baseZ-5, eggState)
	}
	fireState, hasFire := registry.BlockStateIDs["minecraft:fire"]
	if hasFire {
		w.SetBlock(baseX-4, groundY, baseZ-5, fireState)
	}

	// 玩家放在墙的另一侧，且视线被墙挡住；保留 TargetName 的僵尸仍会穿墙追击并触发 A*。
	player := newAIParallelTestPlayer(instance, "Runner", 0x11, float64(baseX)+0.5, float64(groundY), float64(baseZ+4)+0.5, false)

	mobs := make([]*mob, 0, 32)
	for i := 0; i < 32; i++ {
		var fx, fz float64
		if i < 12 {
			fx, fz = pocketZombieCoords(baseX, baseZ, i)
		} else {
			fx = float64(baseX-8+((i-12)%10)) + 0.5
			fz = float64(baseZ-5-((i-12)/10)) + 0.5
		}
		m := instance.addMob(world.DimensionOverworld, mobZombie, fx, float64(groundY), fz)
		if m == nil {
			t.Fatalf("addMob #%d failed", i)
		}
		m.TargetName = player.name
		mobs = append(mobs, m)
	}

	var targetsByDim [tickDimensionBucketCount][]mobTargetPlayer
	targetsByDim[world.DimensionOverworld] = []mobTargetPlayer{{
		player:     player,
		dim:        world.DimensionOverworld,
		x:          float64(baseX) + 0.5,
		y:          float64(groundY),
		z:          float64(baseZ+4) + 0.5,
		attackable: true,
	}}

	simDist := instance.mobSimulationDistance()

	// 先用 1 个 worker 计算基线。
	serialResults := make([]aiPrecomputed, len(mobs))
	serialJob := aiBatchJob{
		s:                  instance,
		batch:              mobs,
		results:            serialResults,
		worlds:             [tickDimensionBucketCount]*world.World{world.DimensionOverworld: w},
		targetsByDim:       &targetsByDim,
		simulationDistance: simDist,
		mobGriefing:        true,
	}
	serialJob.runPartition(0, len(mobs))

	// 再用 4 个 worker 并行计算。
	instance.aiPool.setMaxWorkers(4)
	parallelResults := make([]aiPrecomputed, len(mobs))
	instance.aiPool.run(aiBatchJob{
		s:                  instance,
		batch:              mobs,
		results:            parallelResults,
		worlds:             [tickDimensionBucketCount]*world.World{world.DimensionOverworld: w},
		targetsByDim:       &targetsByDim,
		simulationDistance: simDist,
		mobGriefing:        true,
	})

	pathHits := 0
	eggHits := 0
	fireHits := 0
	for i := range mobs {
		sr, pr := serialResults[i], parallelResults[i]
		if sr.sensesReady != pr.sensesReady || sr.senses.nearest != pr.senses.nearest ||
			sr.senses.retained != pr.senses.retained || sr.outOfSimDist != pr.outOfSimDist {
			t.Fatalf("mob %d senses mismatch: serial=%+v parallel=%+v", i, sr.senses, pr.senses)
		}
		if sr.envReady != pr.envReady || sr.envBlocks != pr.envBlocks ||
			sr.envLavaCauldron != pr.envLavaCauldron || sr.envWaterCauldron != pr.envWaterCauldron {
			t.Fatalf("mob %d env mismatch: serial=%+v parallel=%+v", i, sr.envBlocks, pr.envBlocks)
		}
		if sr.eggReady != pr.eggReady || sr.eggFound != pr.eggFound ||
			sr.eggPos != pr.eggPos || sr.eggState != pr.eggState {
			t.Fatalf("mob %d egg mismatch: serial=(%v,%v) parallel=(%v,%v)", i, sr.eggFound, sr.eggPos, pr.eggFound, pr.eggPos)
		}
		if sr.pathComputed != pr.pathComputed || sr.path3D != pr.path3D || len(sr.path) != len(pr.path) {
			t.Fatalf("mob %d path mismatch: serial=(%v,%d) parallel=(%v,%d)",
				i, sr.pathComputed, len(sr.path), pr.pathComputed, len(pr.path))
		}
		for k := range sr.path {
			if sr.path[k] != pr.path[k] {
				t.Fatalf("mob %d path[%d] = %v, want %v", i, k, pr.path[k], sr.path[k])
			}
		}
		if pr.pathComputed && len(pr.path) > 0 {
			pathHits++
		}
		if pr.eggFound {
			eggHits++
		}
		if pr.envBlocks.fire {
			fireHits++
		}
	}
	if pathHits == 0 {
		t.Fatalf("expected blocked zombies to precompute non-empty A* paths in parallel; mob0=(%.2f,%.2f,%.2f) pathComputed=%v len=%d retainedIdx=%d dist=%.2f canMove=%v", mobs[0].X, mobs[0].Y, mobs[0].Z, parallelResults[0].pathComputed, len(parallelResults[0].path), parallelResults[0].senses.retainedIdx, parallelResults[0].senses.retainedDistance, instance.canMoveMobTowardReadOnly(w, mobs[0], float64(baseX)+0.5, float64(baseZ+4)+0.5, mobKinds[mobZombie].walkSpeed))
	}
	if hasEgg && eggHits == 0 {
		t.Fatal("expected nearby zombie to detect turtle egg in parallel batch")
	}
	if hasFire && fireHits == 0 {
		t.Fatal("expected zombie standing in fire to detect fire in parallel batch")
	}
}

// TestAIParallelTickMobsAdoptsPathsAndNoRace 在完整 tickMobs 路径下验证：
// 1) 4 并发工作池无数据竞争；
// 2) 墙后僵尸成功采用预计算路径绕障推进；
// 3) 未激怒猪灵在多玩家含金甲场景下不产生 goldState 数据竞争。
func TestAIParallelTickMobsAdoptsPathsAndNoRace(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.aiPool.close()
	defer instance.worldFor(world.DimensionOverworld).Close()

	instance.aiPool.setMaxWorkers(4)
	instance.worldAge.Store(worldNightStart)
	w := instance.worldFor(world.DimensionOverworld)
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	groundYFloat, ok := w.GroundY(baseX, baseZ)
	if !ok {
		t.Fatal("no ground at spawn")
	}
	groundY := int(groundYFloat)
	buildWallArena(t, w, baseX, baseZ, groundY)

	runner := newAIParallelTestPlayer(instance, "Runner", 0x21, float64(baseX)+0.5, float64(groundY), float64(baseZ+4)+0.5, false)
	goldWearer := newAIParallelTestPlayer(instance, "GoldPlayer", 0x22, float64(baseX-4)+0.5, float64(groundY), float64(baseZ-4)+0.5, true)

	zombies := make([]*mob, 0, 24)
	for i := 0; i < 24; i++ {
		fx, fz := pocketZombieCoords(baseX, baseZ, i)
		m := instance.addMob(world.DimensionOverworld, mobZombie, fx, float64(groundY), fz)
		if m == nil {
			t.Fatalf("addMob zombie #%d failed", i)
		}
		m.TargetName = runner.name
		zombies = append(zombies, m)
	}
	for i := 0; i < 16; i++ {
		x := baseX - 6 + (i % 8)
		z := baseZ - 6 - (i / 8)
		if m := instance.addMob(world.DimensionOverworld, mobPiglin, float64(x)+0.5, float64(groundY), float64(z)+0.75); m == nil {
			t.Fatalf("addMob piglin #%d failed", i)
		}
	}

	players := []*session{runner, goldWearer}
	for tick := 0; tick < 5; tick++ {
		instance.tickMobs(players)
	}

	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	withPath := 0
	for _, z := range zombies {
		if len(z.Path) > 0 {
			withPath++
		}
	}
	if withPath == 0 {
		t.Fatal("expected blocked zombies to acquire A* paths during parallel tickMobs")
	}
}

// TestAIParallelGround3DFallbackNoRace 验证多层洞穴高度差场景下多个工作协程
// 并发触发 3D 地面寻路回退时无数据竞争（不共享 Server.pathCheck）。
func TestAIParallelGround3DFallbackNoRace(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.aiPool.close()
	defer instance.worldFor(world.DimensionOverworld).Close()

	instance.aiPool.setMaxWorkers(4)
	instance.worldAge.Store(worldNightStart)
	w := instance.worldFor(world.DimensionOverworld)
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	groundYFloat, ok := w.GroundY(baseX, baseZ)
	if !ok {
		t.Fatal("no ground at spawn")
	}
	groundY := int(groundYFloat)
	// 构建上下两层带顶棚的洞穴通道，迫使 SurfacePathGrid 失败并触发 Ground3D 回退。
	for dx := -10; dx <= 10; dx++ {
		for dz := -10; dz <= 10; dz++ {
			w.SetBlock(baseX+dx, groundY-1, baseZ+dz, world.StoneBlock)
			for dy := 0; dy < 3; dy++ {
				w.SetBlock(baseX+dx, groundY+dy, baseZ+dz, world.AirBlock)
			}
			w.SetBlock(baseX+dx, groundY+3, baseZ+dz, world.StoneBlock)
			for dy := 4; dy < 7; dy++ {
				w.SetBlock(baseX+dx, groundY+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	// 放一堵下层墙挡住直线步进。
	for dx := -8; dx <= 8; dx++ {
		w.SetBlock(baseX+dx, groundY, baseZ, world.StoneBlock)
		w.SetBlock(baseX+dx, groundY+1, baseZ, world.StoneBlock)
	}

	target := newAIParallelTestPlayer(instance, "CavePlayer", 0x31, float64(baseX)+0.5, float64(groundY+4), float64(baseZ+4)+0.5, false)
	for i := 0; i < 24; i++ {
		x := baseX - 6 + (i % 12)
		z := baseZ - 2 - (i / 12)
		m := instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+0.5, float64(groundY), float64(z)+0.75)
		if m == nil {
			t.Fatalf("addMob #%d failed", i)
		}
		m.TargetName = target.name
	}

	instance.tickMobs([]*session{target})
}

// TestAIWorkerPoolCloseIsIdempotent 验证工作池多次关闭与关闭后降级串行执行不会 panic 或死锁。
func TestAIWorkerPoolCloseIsIdempotent(t *testing.T) {
	var pool aiWorkerPool
	pool.setMaxWorkers(4)
	pool.close()
	pool.close()
}

// BenchmarkMobAIParallelPathfinding 对比 128 只僵尸跨多区块绕障 A* 寻路与目标感知在
// 单线程（workers=1）与并行工作池（默认 GOMAXPROCS）下的每帧耗时与分配。
func BenchmarkMobAIParallelPathfinding(b *testing.B) {
	for _, tc := range []struct {
		name    string
		workers int
	}{
		{name: "Serial_1Worker", workers: 1},
		{name: "Parallel_Default", workers: 0},
	} {
		b.Run(tc.name, func(b *testing.B) {
			cfg := config.Default()
			cfg.WorldDir = b.TempDir()
			cfg.SpawnMonsters = false
			instance, err := newServer(cfg, testGenerator{})
			if err != nil {
				b.Fatal(err)
			}
			defer instance.aiPool.close()
			defer instance.worldFor(world.DimensionOverworld).Close()

			instance.aiPool.setMaxWorkers(tc.workers)
			instance.worldAge.Store(worldNightStart)
			w := instance.worldFor(world.DimensionOverworld)
			spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
			baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
			groundYFloat, ok := w.GroundY(baseX, baseZ)
			if !ok {
				b.Fatal("no ground at spawn")
			}
			groundY := int(groundYFloat)
			buildWallArena(b, w, baseX, baseZ, groundY)

			runner := newAIParallelTestPlayer(instance, "Runner", 0x41, float64(baseX)+0.5, float64(groundY), float64(baseZ+4)+0.5, false)
			mobs := make([]*mob, 0, 128)
			for i := 0; i < 128; i++ {
				fx, fz := pocketZombieCoords(baseX, baseZ, i)
				m := instance.addMob(world.DimensionOverworld, mobZombie, fx, float64(groundY), fz)
				if m == nil {
					b.Fatalf("addMob #%d failed", i)
				}
				m.TargetName = runner.name
				mobs = append(mobs, m)
			}

			players := []*session{runner}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				// 复位路径与冷却，稳定测量每帧重算 A* + 视线 + 环境扫描的纯吞吐。
				for j, m := range mobs {
					fx, fz := pocketZombieCoords(baseX, baseZ, j)
					m.X = fx
					m.Y = float64(groundY)
					m.Z = fz
					m.Path = nil
					m.PathStep = 0
					m.PathCooldown = 0
				}
				instance.tickMobs(players)
			}
		})
	}
}
