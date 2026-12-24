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
	"gmcs/internal/world"
)

// BenchmarkMobAITick 隔离测量 tickMobs 的 AI 成本：128 只僵尸 + 1 名静止玩家，
// 覆盖目标扫描、寻路、攻击判定与 pending 队列 flush。Phase 1 架构重构前后
// 用它确认 ns/op 与 allocs/op 没有回归。
func BenchmarkMobAITick(b *testing.B) {
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer instance.worldFor(world.DimensionOverworld).Close()

	instance.worldAge.Store(worldNightStart)
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	gameWorld := instance.worldFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	groundY, ok := gameWorld.GroundY(baseX, baseZ)
	if !ok {
		b.Fatal("no ground at spawn area")
	}
	// 16×8 的平整石台，避免地形差异影响寻路成本。
	for dx := -10; dx <= 10; dx++ {
		for dz := -6; dz <= 6; dz++ {
			gameWorld.SetBlock(baseX+dx, int(groundY)-1, baseZ+dz, world.StoneBlock)
			for dy := 0; dy < 4; dy++ {
				gameWorld.SetBlock(baseX+dx, int(groundY)+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	for i := 0; i < 128; i++ {
		x := baseX + i%16 - 8
		z := baseZ + i/16 - 4
		if m := instance.addMob(world.DimensionOverworld, mobZombie, float64(x)+0.5, groundY, float64(z)+0.5); m == nil {
			b.Fatal("生成僵尸失败")
		}
	}

	// 静止玩家作为索敌目标；健康值取得足够大，避免基准期间被击杀后 AI 退化。
	sess := &session{
		server:   instance,
		entityID: instance.entityIDs.Add(1),
		health:   1e9,
		food:     maxPlayerFood,
		writer:   io.Discard,
	}
	sess.pose.Store(&playerPose{
		dim: world.DimensionOverworld,
		x:   spawnX + 0.5,
		y:   groundY,
		z:   spawnZ + 0.5,
	})
	sess.markJoined()
	var id [16]byte
	binary.LittleEndian.PutUint64(id[:8], 0xA1)
	binary.LittleEndian.PutUint64(id[8:], 0xB2)
	instance.mu.Lock()
	instance.players[id] = sess
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()

	players := []*session{sess}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		instance.tickMobs(players)
	}
	b.StopTimer()

	instance.entityMu.Lock()
	remaining := len(instance.mobs)
	instance.entityMu.Unlock()
	if remaining != 128 {
		b.Fatalf("剩余生物 %d，期望 128（基准可能未在测量真实 AI 路径）", remaining)
	}
}

// BenchmarkBrainMobAITick 测量 128 只 Frog Brain 生物在平坦场地上的 tick 成本，
// 用于确认 Brain/Activity 路径没有每只生物 map/闭包分配回归。
func BenchmarkBrainMobAITick(b *testing.B) {
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer instance.worldFor(world.DimensionOverworld).Close()
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	gameWorld := instance.worldFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	groundY, ok := gameWorld.GroundY(baseX, baseZ)
	if !ok {
		b.Fatal("no ground at spawn area")
	}
	for dx := -10; dx <= 10; dx++ {
		for dz := -6; dz <= 6; dz++ {
			gameWorld.SetBlock(baseX+dx, int(groundY)-1, baseZ+dz, world.StoneBlock)
			for dy := 0; dy < 4; dy++ {
				gameWorld.SetBlock(baseX+dx, int(groundY)+dy, baseZ+dz, world.AirBlock)
			}
		}
	}
	for i := 0; i < 128; i++ {
		x := baseX + i%16 - 8
		z := baseZ + i/16 - 4
		if m := instance.addMob(world.DimensionOverworld, mobFrog, float64(x)+0.5, groundY, float64(z)+0.5); m == nil {
			b.Fatal("生成青蛙失败")
		}
	}
	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		instance.tickMobs(nil)
	}
	b.StopTimer()
	instance.entityMu.Lock()
	remaining := len(instance.mobs)
	instance.entityMu.Unlock()
	if remaining != 128 {
		b.Fatalf("剩余生物 %d，期望 128", remaining)
	}
}

// BenchmarkMobPath3DModes 测量水生/飞行/Allay 三维 A* 与各自专属代价模型
// 的规划开销（复用 Path3DChecker 与 dst 切片）。
func BenchmarkMobPath3DModes(b *testing.B) {
	cfg := config.Default()
	cfg.WorldDir = b.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		b.Fatal(err)
	}
	defer instance.worldFor(world.DimensionOverworld).Close()
	w := instance.worldFor(world.DimensionOverworld)
	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	baseX, baseZ := int(math.Floor(spawnX)), int(math.Floor(spawnZ))
	groundY, ok := w.GroundY(baseX, baseZ)
	if !ok {
		b.Fatal("no ground at spawn area")
	}
	airY := int(groundY) + 8
	for x := 0; x <= 32; x++ {
		for z := 0; z <= 32; z++ {
			if !w.SetBlock(baseX+x, int(groundY), baseZ+z, world.WaterBlock) {
				b.Fatal("set water")
			}
			for dy := 0; dy <= 4; dy++ {
				if !w.SetBlock(baseX+x, airY+dy, baseZ+z, world.AirBlock) {
					b.Fatal("set air")
				}
			}
		}
	}
	limits := world.DefaultPath3DLimits()
	limits.MaxNodes = 4096
	limits.MaxRange = 64
	cases := []struct {
		name string
		kind mobKind
		mode mobPathMode
		from world.PathNode
		goal world.PathNode
	}{
		{"Water", mobCod, mobPathModeWater,
			world.PathNode{X: baseX, Y: int(groundY), Z: baseZ},
			world.PathNode{X: baseX + 16, Y: int(groundY), Z: baseZ + 16}},
		{"Flying", mobGhast, mobPathModeFlying,
			world.PathNode{X: baseX, Y: airY, Z: baseZ},
			world.PathNode{X: baseX + 16, Y: airY, Z: baseZ + 16}},
		{"Allay", mobAllay, mobPathModeAllay,
			world.PathNode{X: baseX, Y: airY, Z: baseZ},
			world.PathNode{X: baseX + 16, Y: airY, Z: baseZ + 16}},
	}
	for _, tc := range cases {
		b.Run(tc.name, func(b *testing.B) {
			checker := instance.withPathCheck(w, tc.kind, tc.mode)
			m := &mob{Kind: tc.kind}
			cost := instance.mobPath3DCostForMode(w, m, tc.mode)
			dst := make([]world.PathNode, 0, 64)
			b.ReportAllocs()
			b.ResetTimer()
			for b.Loop() {
				path := world.FindPath3DCheckerWithCostsInto(checker, cost, tc.from, tc.goal, limits, dst[:0])
				if len(path) == 0 {
					b.Fatal("no path")
				}
				dst = path
			}
		})
	}
}
