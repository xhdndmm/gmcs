//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/binary"
	"fmt"
	"io"
	"math"
	"sort"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestTickLatencyPercentiles 记录空世界 tick 的 P50/P95/P99，并提供宽松上限
// 防止 CI 上出现数量级回退。真实性能基线由 scripts/bench-baseline.sh 记录。
func TestTickLatencyPercentiles(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	defer instance.closeWorlds()
	const samples = 100
	values := make([]time.Duration, 0, samples)
	for i := 0; i < samples; i++ {
		start := time.Now()
		instance.tick()
		values = append(values, time.Since(start))
	}
	sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
	p := func(percent int) time.Duration { return values[(len(values)-1)*percent/100] }
	p50, p95, p99 := p(50), p(95), p(99)
	t.Logf("empty tick latency: P50=%s P95=%s P99=%s", p50, p95, p99)
	if p99 > time.Second {
		t.Fatalf("empty tick P99 = %s, suspect a large regression", p99)
	}
}

// TestTickLatencyPlayerMatrix 记录单玩家/10/20 玩家（轻量会话、无网络）
// 的 Server.tick 耗时 P50/P95/P99，作为 A6 性能基线矩阵的可复现入口。
// 与 BenchmarkServerTickManyPlayers 一样注入不写网络的会话，场景固定为
// 出生点附近 32 只静止盔甲架；断言只防止数量级回退，不比较绝对机器速度。
func TestTickLatencyPlayerMatrix(t *testing.T) {
	for _, playerCount := range []int{1, 10, 20} {
		t.Run(fmt.Sprintf("%d_players", playerCount), func(t *testing.T) {
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			instance, err := newServer(cfg, testGenerator{})
			if err != nil {
				t.Fatal(err)
			}
			defer instance.closeWorlds()
			instance.worldAge.Store(worldNightStart)
			spawnX, spawnY, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
			gameWorld := instance.worldFor(world.DimensionOverworld)
			for i := 0; i < 32; i++ {
				x := int(math.Floor(spawnX)) + i%8
				z := int(math.Floor(spawnZ)) + i/8
				groundY, ok := gameWorld.GroundY(x, z)
				if !ok {
					t.Fatal("no ground at spawn area")
				}
				if instance.addMob(world.DimensionOverworld, mobArmorStand, float64(x)+0.5, groundY, float64(z)+0.5) == nil {
					t.Fatal("生成盔甲架失败")
				}
			}
			instance.mu.Lock()
			for i := 0; i < playerCount; i++ {
				sess := &session{
					server:   instance,
					entityID: instance.entityIDs.Add(1),
					health:   maxPlayerHealth,
					food:     maxPlayerFood,
					writer:   io.Discard,
				}
				sess.pose.Store(&playerPose{
					dim: world.DimensionOverworld,
					x:   spawnX + float64(i%10),
					y:   spawnY,
					z:   spawnZ + float64(i/10),
				})
				sess.markJoined()
				var id [16]byte
				binary.LittleEndian.PutUint64(id[:8], uint64(i)+1)
				binary.LittleEndian.PutUint64(id[8:], 0x4343434343434343)
				instance.players[id] = sess
			}
			instance.publishPlayersSnapshotLocked()
			instance.mu.Unlock()

			if got := len(instance.playerSnapshot()); got != playerCount {
				t.Fatalf("playerSnapshot = %d, want %d", got, playerCount)
			}
			// 预热，避免首帧实体跟踪/区块加载计入分位数。
			for i := 0; i < 10; i++ {
				instance.tick()
			}
			// Windows 定时器分辨率下单个 0.5ms 级 tick 可能测出 0；每 10 tick
			// 取一次时间再除以 10，得到每 tick 平均耗时，仍保留 P50/P95/P99。
			const batchTicks = 10
			const samples = 100
			values := make([]time.Duration, 0, samples)
			for i := 0; i < samples; i++ {
				start := time.Now()
				for j := 0; j < batchTicks; j++ {
					instance.tick()
				}
				values = append(values, time.Since(start)/batchTicks)
			}
			sort.Slice(values, func(i, j int) bool { return values[i] < values[j] })
			p := func(percent int) time.Duration { return values[(len(values)-1)*percent/100] }
			p50, p95, p99 := p(50), p(95), p(99)
			t.Logf("%d players tick latency (avg of %d-tick batches): P50=%s P95=%s P99=%s max=%s",
				playerCount, batchTicks, p50, p95, p99, values[len(values)-1])
			if p99 > time.Second {
				t.Fatalf("%d players tick P99 = %s, suspect a large regression", playerCount, p99)
			}
		})
	}
}
