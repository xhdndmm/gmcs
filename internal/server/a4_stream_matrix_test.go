//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"math"
	"net"
	"strconv"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/world"
)

// TestA4ChunkStreamViewDistanceMatrix 对 view_distance=2/6/10/16 测量服务端
// 区块流送指标：进入世界中心窗口铺满时间、跨一个区块边界后的追平时间、
// 最大空洞数、待发队列峰值与会话发送/缓存基线。使用测试平坦生成器与真实
// 网络 loopback 会话，不依赖客户端渲染；采样口径与 /debug/metrics 一致。
func TestA4ChunkStreamViewDistanceMatrix(t *testing.T) {
	if raceInstrumentation {
		t.Skip("A4 区块流送矩阵在 -race 下耗时过长；由非 race CI/本地运行")
	}
	for _, vd := range []int{2, 6, 10, 16} {
		vd := vd
		t.Run("vd"+strconv.Itoa(vd), func(t *testing.T) {
			name := "A4vd" + strconv.Itoa(vd)
			cfg := config.Default()
			cfg.WorldDir = t.TempDir()
			cfg.SpawnMonsters = false
			cfg.Ops = []string{name}
			instance, conn := joinServerWithViewDistance(t, cfg, name, vd)
			player := findSession(t, instance, name)
			grid := (2*vd + 1) * (2*vd + 1)
			arrivals := newPlayArrivals()
			readerDone := make(chan struct{})
			if err := conn.SetReadDeadline(time.Time{}); err != nil {
				t.Fatal(err)
			}
			go recordPlayPackets(conn, arrivals, readerDone)
			t.Cleanup(func() {
				_ = conn.Close()
				<-readerDone
			})

			// 等待整张视距网格发送完成，再确认服务端已记录中心窗口 fill 样本。
			waitForChunkArrivals(t, arrivals, grid)
			fill := waitForMetrics(t, instance, 30*time.Second, "vd 铺满样本", func(s MetricsSnapshot) bool {
				return s.ChunkFillSamples >= 1 && s.ChunksSent >= int64(grid)
			})
			windowRadius := min(3, vd)
			wantHoles := (2*windowRadius + 1) * (2*windowRadius + 1)
			if fill.ChunkFillMaxNanos <= 0 {
				t.Fatalf("vd=%d ChunkFillMaxNanos=%d, want > 0", vd, fill.ChunkFillMaxNanos)
			}
			if fill.ChunkStreamHolesMax != int64(wantHoles) {
				t.Fatalf("vd=%d 入世界空洞最大 = %d, want %d", vd, fill.ChunkStreamHolesMax, wantHoles)
			}
			if vd > 3 && fill.ChunkStreamQueueMax != int64(grid) {
				t.Fatalf("vd=%d 初始流送队列峰值 = %d, want 视距网格 %d", vd, fill.ChunkStreamQueueMax, grid)
			}

			// 跨中心：中心窗口半径为 min(3, vd)，视距较大时需移动 vd-2
			// 个区块后新 7×7 窗口才会超出已发送的旧视距网格，产生补发空洞
			// 与 catch-up 样本。这里用 /tp 直接切换中心，避免逐步行走途中
			// 后台流 worker 提前把新窗口要用的远景列发完，导致窗口无空洞
			// 而依赖调度时序（服务器只是跑得快时本就不需要追平）。
			chunksToMove := max(1, vd-2)
			startX, _, startZ, _, _ := player.playerPosition()
			targetX := startX + float64(chunksToMove*16)
			floorY := instance.testWorld().SurfaceY(int(math.Floor(targetX)), int(math.Floor(startZ))) + 1
			sendChatCommand(t, conn, fmt.Sprintf("/tp %.2f %d %.2f", targetX, floorY, startZ))
			catch := waitForMetrics(t, instance, 60*time.Second, "vd 跨区块追平", func(s MetricsSnapshot) bool {
				return s.ChunkStreamCatchUpSamples >= 1
			})
			if catch.ChunkStreamCatchUpMaxNanos <= 0 {
				t.Fatalf("vd=%d ChunkStreamCatchUpMaxNanos=%d, want > 0", vd, catch.ChunkStreamCatchUpMaxNanos)
			}
			if vd > 3 && catch.ChunkStreamQueueMax < int64(2*vd+1) {
				t.Fatalf("vd=%d 跨区块队列峰值 = %d, want >= %d", vd, catch.ChunkStreamQueueMax, 2*vd+1)
			}
			if catch.ChunkStreamHolesMax < int64(wantHoles) {
				t.Fatalf("vd=%d 跨区块空洞最大 = %d, want >= %d", vd, catch.ChunkStreamHolesMax, wantHoles)
			}
			t.Logf("vd=%d grid=%d fillMax=%.3fms catchUpMax=%.3fms holesMax=%d queueMax=%d cacheSize=%d p99=%.3fms maxTick=%.3fms",
				vd, grid,
				float64(fill.ChunkFillMaxNanos)/1e6,
				float64(catch.ChunkStreamCatchUpMaxNanos)/1e6,
				catch.ChunkStreamHolesMax,
				catch.ChunkStreamQueueMax,
				catch.ChunkCacheSize,
				float64(catch.TickP99Nanos)/1e6,
				float64(catch.MaxTickNanos)/1e6)
			// 队列在追平后应回落，且不残留大量待发送区块。
			deadline := time.Now().Add(15 * time.Second)
			for {
				snap := instance.MetricsSnapshot()
				if snap.ChunkQueue == 0 {
					break
				}
				if time.Now().After(deadline) {
					t.Fatalf("vd=%d 追平后 ChunkQueue = %d, want 0", vd, snap.ChunkQueue)
				}
				time.Sleep(5 * time.Millisecond)
			}
		})
	}
}

// TestA4ChunkStreamMovementScenarios 补齐 A4 的非直线场景：斜向移动、
// 高速飞行（旁观者连续大步位移）、掉线重连、跨维度切换与死亡重生。
// 每个场景都确认区块流送指标记录了对应样本/发送量，且队列最终排空。
func TestA4ChunkStreamMovementScenarios(t *testing.T) {
	if raceInstrumentation {
		t.Skip("A4 场景矩阵在 -race 下耗时过长；由非 race CI/本地运行")
	}
	setup := func(t *testing.T, name string, vd int) (*Server, net.Conn, string, int) {
		t.Helper()
		grid := (2*vd + 1) * (2*vd + 1)
		cfg := config.Default()
		cfg.WorldDir = t.TempDir()
		cfg.SpawnMonsters = false
		cfg.Ops = []string{name}
		instance, conn, addr := startServerWithViewDistance(t, cfg, name, vd)
		arrivals := newPlayArrivals()
		done := make(chan struct{})
		if err := conn.SetReadDeadline(time.Time{}); err != nil {
			t.Fatal(err)
		}
		go recordPlayPackets(conn, arrivals, done)
		t.Cleanup(func() {
			_ = conn.Close()
			<-done
		})
		waitForChunkArrivals(t, arrivals, grid)
		waitForMetrics(t, instance, 30*time.Second, "初始网格", func(s MetricsSnapshot) bool {
			return s.ChunkFillSamples >= 1 && s.ChunksSent >= int64(grid)
		})
		return instance, conn, addr, grid
	}

	waitQueueDrain := func(t *testing.T, instance *Server) {
		t.Helper()
		deadline := time.Now().Add(15 * time.Second)
		for {
			if instance.MetricsSnapshot().ChunkQueue == 0 {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("ChunkQueue 未排空: %d", instance.MetricsSnapshot().ChunkQueue)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}

	t.Run("diagonal", func(t *testing.T) {
		instance, conn, _, grid := setup(t, "A4Diag", 6)
		player := findSession(t, instance, "A4Diag")
		instance.handleCommand(player, "/gamemode spectator")
		deadline := time.Now().Add(2 * time.Second)
		for player.gameModeID() != uint8(config.GameModeSpectator) {
			if time.Now().After(deadline) {
				t.Fatal("切换旁观者失败")
			}
			time.Sleep(5 * time.Millisecond)
		}
		startX, _, startZ, _, _ := player.playerPosition()
		steps := 20
		for i := 1; i <= steps; i++ {
			delta := float64(i) * 3.2 // 每步约 4.5 格斜向位移（旁观者模式下跨 4 个区块触发追平）
			sendGroundMove(t, conn, instance, startX+delta, startZ+delta)
		}
		catch := waitForMetrics(t, instance, 30*time.Second, "斜向追平", func(s MetricsSnapshot) bool {
			return s.ChunkStreamCatchUpSamples >= 1
		})
		if catch.ChunkStreamHolesMax < 49 {
			t.Fatalf("斜向移动空洞最大 = %d, want >= 49", catch.ChunkStreamHolesMax)
		}
		if catch.ChunkStreamQueueMax < int64(grid) {
			t.Fatalf("斜向移动队列峰值 = %d, want >= %d", catch.ChunkStreamQueueMax, grid)
		}
		waitQueueDrain(t, instance)
		t.Logf("diagonal catchUpMax=%.3fms holesMax=%d queueMax=%d",
			float64(catch.ChunkStreamCatchUpMaxNanos)/1e6,
			catch.ChunkStreamHolesMax, catch.ChunkStreamQueueMax)
	})

	t.Run("high_speed_flight", func(t *testing.T) {
		instance, conn, _, grid := setup(t, "A4Fly", 6)
		player := findSession(t, instance, "A4Fly")
		instance.handleCommand(player, "/gamemode spectator")
		deadline := time.Now().Add(2 * time.Second)
		for player.gameModeID() != uint8(config.GameModeSpectator) {
			if time.Now().After(deadline) {
				t.Fatal("切换旁观者失败")
			}
			time.Sleep(5 * time.Millisecond)
		}
		startX, startY, startZ, _, _ := player.playerPosition()
		// 连续 10 次 8 格位移突发（低于单包 10 格上限、在移动包突发预算内），
		// 跨 5 个区块，超过区块流 worker 的即时追平能力以产生追平样本。
		for i := 1; i <= 10; i++ {
			sendPlayerPosition(t, conn, startX+float64(i*8), startY, startZ, false)
		}
		catch := waitForMetrics(t, instance, 30*time.Second, "高速飞行追平", func(s MetricsSnapshot) bool {
			return s.ChunkStreamCatchUpSamples >= 1
		})
		waitQueueDrain(t, instance)
		after := waitForMetrics(t, instance, 5*time.Second, "高速飞行发送完成", func(s MetricsSnapshot) bool {
			return s.ChunkQueue == 0 && s.ChunksSent >= int64(grid+5*(2*6+1))
		})
		endX, _, endZ, _, _ := player.playerPosition()
		t.Logf("high_speed_flight moved=(%.1f,%.1f) catchUpMax=%.3fms chunksSent=%d queueMax=%d",
			endX-startX, endZ-startZ,
			float64(catch.ChunkStreamCatchUpMaxNanos)/1e6,
			after.ChunksSent, after.ChunkStreamQueueMax)
	})

	t.Run("reconnect", func(t *testing.T) {
		instance, conn, addr, grid := setup(t, "A4Reconnect", 6)
		player := findSession(t, instance, "A4Reconnect")
		if err := conn.Close(); err != nil {
			t.Fatal(err)
		}
		waitPlayerOffline(t, instance, player.uuid)
		before := instance.MetricsSnapshot()
		cfg := config.Default()
		cfg.SpawnMonsters = false
		newConn := joinAtStreamed(t, cfg, addr, "A4Reconnect", instance)
		arrivals := newPlayArrivals()
		done := make(chan struct{})
		if err := newConn.SetReadDeadline(time.Time{}); err != nil {
			t.Fatal(err)
		}
		go recordPlayPackets(newConn, arrivals, done)
		t.Cleanup(func() {
			_ = newConn.Close()
			<-done
		})
		waitForChunkArrivals(t, arrivals, grid)
		after := waitForMetrics(t, instance, 30*time.Second, "重连铺满", func(s MetricsSnapshot) bool {
			return s.ChunkFillSamples >= before.ChunkFillSamples+1 &&
				s.ChunksSent >= before.ChunksSent+int64(grid)
		})
		waitQueueDrain(t, instance)
		if after.Players != 1 {
			t.Fatalf("重连后 Players = %d, want 1", after.Players)
		}
		t.Logf("reconnect fillMax=%.3fms chunksSent=%d queueMax=%d",
			float64(after.ChunkFillMaxNanos)/1e6,
			after.ChunksSent, after.ChunkStreamQueueMax)
	})

	t.Run("dimension_switch", func(t *testing.T) {
		// 测试世界只给主世界提供快速 testGenerator，下界走真实生成器；
		// 用视距 2（25 区块）避免生成耗时主导测量。
		instance, conn, _, grid := setup(t, "A4Dim", 2)
		player := findSession(t, instance, "A4Dim")
		before := instance.MetricsSnapshot()
		sendChatCommand(t, conn, "/dimension the_nether")
		waitForMetrics(t, instance, 120*time.Second, "跨维度发送", func(s MetricsSnapshot) bool {
			return player.dimensionID() == world.DimensionNether &&
				s.ChunksSent >= before.ChunksSent+int64(grid)
		})
		waitQueueDrain(t, instance)
		after := instance.MetricsSnapshot()
		if after.ChunkStreamHolesMax < int64(grid) {
			t.Fatalf("跨维度空洞最大 = %d, want >= %d", after.ChunkStreamHolesMax, grid)
		}
		t.Logf("dimension_switch chunksSent=%d holesMax=%d queueMax=%d",
			after.ChunksSent, after.ChunkStreamHolesMax, after.ChunkStreamQueueMax)
	})

	t.Run("death_respawn", func(t *testing.T) {
		instance, conn, _, grid := setup(t, "A4Respawn", 6)
		player := findSession(t, instance, "A4Respawn")
		spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
		floorY := instance.testWorld().SurfaceY(int(math.Floor(spawnX)), int(math.Floor(spawnZ))) + 1
		sendChatCommand(t, conn, fmt.Sprintf("/tp %.2f %d %.2f", spawnX+128, floorY, spawnZ+128))
		waitForMetrics(t, instance, 30*time.Second, "传送到远处", func(s MetricsSnapshot) bool {
			return s.ChunkStreamCatchUpSamples >= 1
		})
		before := instance.MetricsSnapshot()
		if !instance.damagePlayer(player, maxPlayerHealth, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
			t.Fatal("致命伤害未生效")
		}
		sendClientRespawn(t, conn)
		waitForMetrics(t, instance, 30*time.Second, "死亡重生发送", func(s MetricsSnapshot) bool {
			return player.dimensionID() == world.DimensionOverworld &&
				s.ChunksSent >= before.ChunksSent+int64(grid)
		})
		waitQueueDrain(t, instance)
		after := instance.MetricsSnapshot()
		t.Logf("death_respawn chunksSent=%d holesMax=%d queueMax=%d",
			after.ChunksSent, after.ChunkStreamHolesMax, after.ChunkStreamQueueMax)
	})
}
