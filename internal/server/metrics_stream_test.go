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

// chunkPosSet 构造已发送区块集合（测试用）。
func chunkPosSet(positions ...world.ChunkPos) map[world.ChunkPos]struct{} {
	sent := make(map[world.ChunkPos]struct{}, len(positions))
	for _, pos := range positions {
		sent[pos] = struct{}{}
	}
	return sent
}

// fillChunkWindow 把中心窗口内的全部区块标记为已发送（测试用）。
func fillChunkWindow(sent map[world.ChunkPos]struct{}, center world.ChunkPos, viewDistance int) {
	radius := chunkWindowRadius(viewDistance)
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			sent[world.ChunkPos{X: center.X + dx, Z: center.Z + dz}] = struct{}{}
		}
	}
}

// TestChunkStreamWindowHoles 验证窗口空洞计数：窗口按 Chebyshev 半径裁剪到
// min(3, viewDistance)，边界区块计入、视距外与对角线外（切比雪夫距离超界）
// 不计入。
func TestChunkStreamWindowHoles(t *testing.T) {
	center := world.ChunkPos{X: 10, Z: -7}

	tests := []struct {
		name         string
		viewDistance int
		sent         map[world.ChunkPos]struct{}
		want         int
	}{
		{
			name:         "空集合按视距 2 计 25 个",
			viewDistance: 2,
			want:         25,
		},
		{
			name:         "空集合按视距 8 裁剪为半径 3 计 49 个",
			viewDistance: 8,
			want:         49,
		},
		{
			name:         "视距 0 只统计中心区块",
			viewDistance: 0,
			want:         1,
		},
		{
			name:         "负视距按 0 处理",
			viewDistance: -3,
			want:         1,
		},
		{
			name:         "中心区块已发送",
			viewDistance: 0,
			sent:         chunkPosSet(center),
			want:         0,
		},
		{
			name:         "视距 8 时半径 4 的区块不计入窗口",
			viewDistance: 8,
			sent: chunkPosSet(
				center,
				world.ChunkPos{X: center.X + 3, Z: center.Z},
				world.ChunkPos{X: center.X - 3, Z: center.Z},
				world.ChunkPos{X: center.X, Z: center.Z + 3},
				world.ChunkPos{X: center.X, Z: center.Z - 3},
				// 半径 4：在视距内但不在立即窗口内。
				world.ChunkPos{X: center.X + 4, Z: center.Z + 4},
			),
			want: 44,
		},
		{
			name:         "窗口边界四角计入、对角外一格不计入",
			viewDistance: 2,
			sent: chunkPosSet(
				world.ChunkPos{X: center.X + 2, Z: center.Z + 2},
				world.ChunkPos{X: center.X - 2, Z: center.Z - 2},
				world.ChunkPos{X: center.X + 2, Z: center.Z - 2},
				world.ChunkPos{X: center.X - 2, Z: center.Z + 2},
				world.ChunkPos{X: center.X + 3, Z: center.Z + 3},
			),
			want: 21,
		},
	}
	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			if got := chunkWindowHoles(center, testCase.viewDistance, testCase.sent); got != testCase.want {
				t.Fatalf("chunkWindowHoles(viewDistance=%d) = %d, want %d",
					testCase.viewDistance, got, testCase.want)
			}
		})
	}

	// 满窗口必须精确归零（(2r+1)² 个边界不多不少）。
	for _, viewDistance := range []int{0, 1, 2, 3, 8} {
		sent := make(map[world.ChunkPos]struct{})
		fillChunkWindow(sent, center, viewDistance)
		if got := chunkWindowHoles(center, viewDistance, sent); got != 0 {
			t.Fatalf("铺满后 viewDistance=%d 仍有 %d 个空洞", viewDistance, got)
		}
	}
}

// newBareStreamSession 构造只用于指标观测的会话：没有网络连接，
// markChunkSent* 在没有暂存方块更新时不会触发任何写操作。
func newBareStreamSession(instance *Server) *session {
	return &session{
		server:              instance,
		sentChunks:          make(map[world.ChunkPos]struct{}),
		pendingBlockUpdates: make(map[world.ChunkPos][][]byte),
		chunkStop:           make(chan struct{}),
	}
}

// newMetricsStreamTestSession 返回共享同一服务器指标的单个观测会话。
func newMetricsStreamTestSession() (*Server, *session) {
	instance := &Server{}
	return instance, newBareStreamSession(instance)
}

// markWindowChunkSent 把窗口内的全部区块标记为已发送。
func markWindowChunkSent(player *session, center world.ChunkPos, viewDistance int) {
	radius := chunkWindowRadius(viewDistance)
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			player.markChunkSent(world.ChunkPos{X: center.X + dx, Z: center.Z + dz})
		}
	}
}

// TestChunkStreamWindowFillSample 验证“进入世界铺满”窗口：resetChunkTracking
// 起算，窗口内区块全部发送后记录一次 fill 样本，之后的中心变化按追平统计。
func TestChunkStreamWindowFillSample(t *testing.T) {
	instance, player := newMetricsStreamTestSession()
	center := world.ChunkPos{X: 3, Z: -2}

	player.resetChunkTracking()
	// 把铺满窗口的起点人为提前 5ms：Windows 时钟粒度可达 50µs，直接测纯内存
	// 路径会得到 0 耗时，无法验证“从 reset 起算”。
	startedAt := time.Now().Add(-5 * time.Millisecond).UnixNano()
	player.chunkMu.Lock()
	player.chunkFillStart = startedAt
	player.chunkMu.Unlock()
	player.beginChunkWindow(center, 2, time.Now().UnixNano())
	if got := instance.metrics.chunkStreamHolesLast.Load(); got != 25 {
		t.Fatalf("空洞数 = %d, want 25", got)
	}
	if got := instance.metrics.chunkStreamHolesMax.Load(); got != 25 {
		t.Fatalf("空洞最大值 = %d, want 25", got)
	}
	if got := instance.metrics.chunkFillSamples.Load(); got != 0 {
		t.Fatalf("窗口未铺满就有 %d 个 fill 样本", got)
	}

	markWindowChunkSent(player, center, 2)
	if got := instance.metrics.chunkFillSamples.Load(); got != 1 {
		t.Fatalf("fill 样本数 = %d, want 1", got)
	}
	if got := instance.metrics.chunkFillMaxNanos.Load(); got < int64(4*time.Millisecond) {
		t.Fatalf("fill 最大耗时 = %d ns，未从 resetChunkTracking 起算", got)
	}
	if instance.metrics.chunkFillMaxNanos.Load() < instance.metrics.chunkFillLastNanos.Load() {
		t.Fatalf("fill 最大值 %d 小于最近样本 %d",
			instance.metrics.chunkFillMaxNanos.Load(), instance.metrics.chunkFillLastNanos.Load())
	}
	if got := instance.metrics.chunkStreamCatchUpSamples.Load(); got != 0 {
		t.Fatalf("进入世界铺满不应记入追平样本，实际 %d", got)
	}

	// 跨区块移动：新中心窗口只统计“变化时仍缺失”的区块。
	next := world.ChunkPos{X: center.X + 1, Z: center.Z}
	player.setChunkCenter(center)
	player.beginChunkWindow(next, 2, time.Now().Add(-5*time.Millisecond).UnixNano())
	if got := instance.metrics.chunkStreamHolesLast.Load(); got != 5 {
		t.Fatalf("移动一格后的空洞数 = %d, want 5", got)
	}
	radius := chunkWindowRadius(2)
	for dz := -radius; dz <= radius; dz++ {
		player.markChunkSent(world.ChunkPos{X: next.X + radius, Z: next.Z + dz})
	}
	if got := instance.metrics.chunkStreamCatchUpSamples.Load(); got != 1 {
		t.Fatalf("追平样本数 = %d, want 1", got)
	}
	if got := instance.metrics.chunkStreamCatchUpMaxNanos.Load(); got < int64(4*time.Millisecond) {
		t.Fatalf("追平最大耗时 = %d ns，未从中心变化起算", got)
	}
	if instance.metrics.chunkFillSamples.Load() != 1 {
		t.Fatalf("追平窗口不应产生新的 fill 样本: %d", instance.metrics.chunkFillSamples.Load())
	}
}

// TestChunkStreamWindowStaleGeneration 验证 generation 切换后旧的流 worker
// 不能推进（或补满）新窗口，且重置会丢弃未完成的窗口样本。
func TestChunkStreamWindowStaleGeneration(t *testing.T) {
	instance, player := newMetricsStreamTestSession()
	center := world.ChunkPos{}

	player.resetChunkTracking()
	player.chunkMu.Lock()
	staleGen := player.chunkStreamGen
	player.chunkMu.Unlock()
	player.beginChunkWindow(center, 2, time.Now().UnixNano())
	// 先记录中间进展，再模拟维度切换/重生递增 generation。
	player.markChunkSent(world.ChunkPos{X: center.X, Z: center.Z})
	player.chunkMu.Lock()
	player.chunkStreamGen++
	player.chunkMu.Unlock()

	if player.markChunkSentIf(staleGen, world.ChunkPos{X: center.X + 1, Z: center.Z}) {
		t.Fatal("旧 generation 的 markChunkSentIf 返回 true")
	}
	player.chunkMu.Lock()
	pending := player.chunkWindow.pending
	player.chunkMu.Unlock()
	if pending != 24 {
		t.Fatalf("旧 generation 推进了窗口计数：pending = %d, want 24", pending)
	}

	// 重置丢弃未完成窗口：不产生 fill 样本；随后新窗口按新起点计时。
	player.resetChunkTracking()
	if got := instance.metrics.chunkFillSamples.Load(); got != 0 {
		t.Fatalf("重置不应产生 fill 样本，实际 %d", got)
	}
	player.chunkMu.Lock()
	active := player.chunkWindow.active
	done := player.chunkFillDone
	player.chunkMu.Unlock()
	if active || done {
		t.Fatalf("重置后窗口状态未清理: active=%v done=%v", active, done)
	}

	// 新 generation 的 worker 可以正常补满新窗口。
	player.beginChunkWindow(center, 2, time.Now().UnixNano())
	player.chunkMu.Lock()
	currentGen := player.chunkStreamGen
	player.chunkMu.Unlock()
	radius := chunkWindowRadius(2)
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if got := player.markChunkSentIf(currentGen, world.ChunkPos{X: center.X + dx, Z: center.Z + dz}); !got {
				t.Fatalf("当前 generation 的 markChunkSentIf 在 (%d,%d) 返回 false", dx, dz)
			}
		}
	}
	if got := instance.metrics.chunkFillSamples.Load(); got != 1 {
		t.Fatalf("fill 样本数 = %d, want 1", got)
	}
}

// TestChunkStreamWindowSessionsIndependent 验证多名玩家（多个会话）的窗口
// 观测互相独立：一个会话补满不会推进另一个会话的窗口计数，样本按会话累计。
func TestChunkStreamWindowSessionsIndependent(t *testing.T) {
	instance := &Server{}
	first := newBareStreamSession(instance)
	second := newBareStreamSession(instance)
	centerFirst := world.ChunkPos{X: 0, Z: 0}
	centerSecond := world.ChunkPos{X: 40, Z: 40}
	startedAt := time.Now().Add(-5 * time.Millisecond).UnixNano()

	first.resetChunkTracking()
	second.resetChunkTracking()
	for _, player := range []*session{first, second} {
		player.chunkMu.Lock()
		player.chunkFillStart = startedAt
		player.chunkMu.Unlock()
	}
	first.beginChunkWindow(centerFirst, 2, time.Now().UnixNano())
	second.beginChunkWindow(centerSecond, 2, time.Now().UnixNano())

	markWindowChunkSent(first, centerFirst, 2)
	if got := instance.metrics.chunkFillSamples.Load(); got != 1 {
		t.Fatalf("第一个会话补满后 fill 样本数 = %d, want 1", got)
	}
	second.chunkMu.Lock()
	pending := second.chunkWindow.pending
	active := second.chunkWindow.active
	second.chunkMu.Unlock()
	if !active || pending != 25 {
		t.Fatalf("另一个会话的窗口被推进: active=%v pending=%d, want active=true pending=25", active, pending)
	}

	markWindowChunkSent(second, centerSecond, 2)
	if got := instance.metrics.chunkFillSamples.Load(); got != 2 {
		t.Fatalf("两个会话补满后 fill 样本数 = %d, want 2", got)
	}
	if instance.metrics.chunkFillMaxNanos.Load() < instance.metrics.chunkFillLastNanos.Load() {
		t.Fatalf("fill 最大值 %d 小于最近样本 %d",
			instance.metrics.chunkFillMaxNanos.Load(), instance.metrics.chunkFillLastNanos.Load())
	}
}

// TestChunkStreamMetricsEndToEnd 通过真实登录流程验证区块流送指标可查询：
// 进入世界后 ChunkFill* 出现样本，跨区块移动后 Holes/CatchUp* 更新。
func TestChunkStreamMetricsEndToEnd(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "StreamMetrics")
	player := findSession(t, instance, "StreamMetrics")
	if viewDistance := player.viewDistance(); viewDistance != 2 {
		t.Fatalf("测试视距 = %d, want 2", viewDistance)
	}

	fill := waitForMetrics(t, instance, 5*time.Second, "进入世界铺满样本", func(snapshot MetricsSnapshot) bool {
		return snapshot.ChunkFillSamples >= 1
	})
	if fill.ChunkFillLastNanos <= 0 || fill.ChunkFillMaxNanos <= 0 {
		t.Fatalf("进入世界铺满耗时 = last %d / max %d, want > 0",
			fill.ChunkFillLastNanos, fill.ChunkFillMaxNanos)
	}
	if fill.ChunkFillMaxNanos < fill.ChunkFillLastNanos {
		t.Fatalf("铺满耗时最大值 %d 小于最近样本 %d",
			fill.ChunkFillMaxNanos, fill.ChunkFillLastNanos)
	}
	// 进入世界时中心窗口（视距 2 → 5×5）全部缺失。
	if fill.ChunkStreamHolesLast != 25 || fill.ChunkStreamHolesMax < 25 {
		t.Fatalf("进入世界空洞数 = last %d / max %d, want last 25",
			fill.ChunkStreamHolesLast, fill.ChunkStreamHolesMax)
	}

	// 向东移动跨一个区块：新中心窗口缺失一列 5 个区块。
	x, _, z, _, _ := player.playerPosition()
	walkTo(t, conn, instance, x+16, z)
	after := waitForMetrics(t, instance, 5*time.Second, "跨区块追平样本", func(snapshot MetricsSnapshot) bool {
		return snapshot.ChunkStreamCatchUpSamples >= 1 && snapshot.ChunkStreamHolesLast == 5
	})
	if after.ChunkStreamCatchUpLastNanos <= 0 || after.ChunkStreamCatchUpMaxNanos <= 0 {
		t.Fatalf("跨区块追平耗时 = last %d / max %d, want > 0",
			after.ChunkStreamCatchUpLastNanos, after.ChunkStreamCatchUpMaxNanos)
	}
	if after.ChunkStreamCatchUpMaxNanos < after.ChunkStreamCatchUpLastNanos {
		t.Fatalf("追平耗时最大值 %d 小于最近样本 %d",
			after.ChunkStreamCatchUpMaxNanos, after.ChunkStreamCatchUpLastNanos)
	}
	if after.ChunkStreamHolesMax < 25 {
		t.Fatalf("空洞历史最大值 = %d, want >= 25", after.ChunkStreamHolesMax)
	}
	if after.ChunkStreamQueueMax < after.ChunkStreamQueueLast {
		t.Fatalf("队列长度最大值 %d 小于最近值 %d",
			after.ChunkStreamQueueMax, after.ChunkStreamQueueLast)
	}
	if after.ChunkFillSamples != fill.ChunkFillSamples {
		t.Fatalf("跨区块移动后新增了 fill 样本: %d → %d",
			fill.ChunkFillSamples, after.ChunkFillSamples)
	}
}

// waitForMetrics 轮询快照直到条件满足（超时后打印完整快照并失败）。
func waitForMetrics(t *testing.T, instance *Server, timeout time.Duration, what string, ready func(MetricsSnapshot) bool) MetricsSnapshot {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		snapshot := instance.MetricsSnapshot()
		if ready(snapshot) {
			return snapshot
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待 %s 超时（%s），当前快照: %+v", what, timeout, snapshot)
		}
		time.Sleep(5 * time.Millisecond)
	}
}
