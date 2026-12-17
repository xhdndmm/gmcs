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

// BenchmarkPassiveMobAITick 隔离测量 128 只通用被动陆生动物（牛）的 tickMobs
// 成本，用于 Phase 3 迁移前后对比；与 BenchmarkMobAITick 一样只驱动生物 AI。
func BenchmarkPassiveMobAITick(b *testing.B) {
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
		if m := instance.addMob(world.DimensionOverworld, mobCow, float64(x)+0.5, groundY, float64(z)+0.5); m == nil {
			b.Fatal("生成牛失败")
		}
	}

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
	binary.LittleEndian.PutUint64(id[:8], 0xC3)
	binary.LittleEndian.PutUint64(id[8:], 0xD4)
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
	if remaining < 128 {
		b.Fatalf("剩余生物 %d，期望至少 128（基准可能未在测量真实 AI 路径）", remaining)
	}
}
