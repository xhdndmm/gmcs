//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"context"
	"math"
	"net"
	"sort"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// chunkBacklogViewDistance 是本文件使用的视距。视距 > 3 时 syncChunks 只
// 同步发送中心窗口，其余区块进入后台流队列；跨一个区块边界会留下
// 2*vd+1 = 21 个待发送区块的积压，21×21 = 441 个区块仍在会话写队列
// （sessionOutputQueueSize = 1024 帧）之内，不会因队列满断开连接。
const chunkBacklogViewDistance = 10

// joinServerWithViewDistance 启动一个视距由调用方给定的测试服务器。
// 与 joinServer 的区别只在视距：joinServer 固定改成 2 以减少区块生成，
// 本文件的断言需要较大视距才能让后台流队列留下有界积压。
func joinServerWithViewDistance(t *testing.T, cfg config.Config, name string, viewDistance int) (*Server, net.Conn) {
	t.Helper()
	instance, conn, _ := startServerWithViewDistance(t, cfg, name, viewDistance)
	return instance, conn
}

func startServerWithViewDistance(t *testing.T, cfg config.Config, name string, viewDistance int) (*Server, net.Conn, string) {
	t.Helper()
	cfg.ViewDistance = viewDistance
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	instance.keepAliveInterval = time.Hour // 测试期间不需要 Keep Alive
	instance.tickInterval = 0              // 手动驱动 Tick
	instance.chunkUnloadInterval = time.Hour
	instance.chunkUnloadGrace = 0
	instance.dimensionIdleGrace = time.Hour
	instance.playerAutosaveInterval = time.Hour
	instance.weatherEnabled = false
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	serveResult := make(chan error, 1)
	go func() { serveResult <- instance.Serve(ctx, listener) }()
	// 清理顺序与 joinServerObserved 相同：Cleanup 为 LIFO，先停 Serve/连接，
	// 最后关闭维度并释放 region 句柄，避免 Windows 上 TempDir 删除仍打开的
	// .mca 文件。
	t.Cleanup(func() { _ = instance.closeWorlds() })
	t.Cleanup(func() {
		cancel()
		select {
		case err := <-serveResult:
			if err != nil {
				t.Errorf("Serve() after cancellation: %v", err)
			}
		case <-time.After(30 * time.Second):
			t.Error("Serve() did not stop after context cancellation")
		}
	})
	addr := listener.Addr().String()
	conn := joinAtStreamed(t, cfg, addr, name, instance)
	return instance, conn, addr
}

// joinAtStreamed 完成握手 → 登录 → 配置阶段，等待服务器把玩家标记为已进入
// 世界，再确认传送；Play 阶段的初始数据包留给用例自行读取。
//
// 不复用 joinAt：joinAt 按固定顺序期待 Play 初始包，并在等待 Chunk Data 时
// 跳过其他包；这只对“视距 ≤ 3 时全部区块同步发送”成立。视距 > 3 时区块由
// 后台 worker 分批发，初始包与区块数据交错到达，固定顺序会把后续期待的包
// 提前消费掉。
func joinAtStreamed(t *testing.T, cfg config.Config, addr, name string, instance *Server) net.Conn {
	t.Helper()
	conn, err := net.DialTimeout("tcp", addr, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if err := conn.SetDeadline(time.Now().Add(60 * time.Second)); err != nil {
		t.Fatal(err)
	}

	// 握手（next state = 2，登录）
	handshake := protocol.AppendVarInt(nil, 0)
	handshake = protocol.AppendVarInt(handshake, cfg.ProtocolVersion)
	handshake = appendTestString(handshake, "localhost")
	handshake = append(handshake, 0x63, 0xDD)
	handshake = protocol.AppendVarInt(handshake, 2)
	if err := protocol.WritePacket(conn, handshake); err != nil {
		t.Fatal(err)
	}

	// Login Start
	loginStart := protocol.AppendVarInt(nil, 0)
	loginStart = appendTestString(loginStart, name)
	uuid := protocol.OfflineUUID(name)
	loginStart = append(loginStart, uuid[:]...)
	if err := protocol.WritePacket(conn, loginStart); err != nil {
		t.Fatal(err)
	}

	// Set Compression → Login Success → Login Acknowledged
	if _, err := protocol.ReadPacket(conn); err != nil {
		t.Fatal(err)
	}
	if id, _ := readCompressedPacket(t, conn); id != 2 {
		t.Fatalf("expected login success, got %#x", id)
	}
	if err := protocol.WritePacketWithCompression(conn, protocol.AppendVarInt(nil, 3), compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// 配置阶段：Brand → Feature Flags → Known Packs
	for _, want := range []int32{0x01, 0x0C, 0x0E} {
		if id, _ := readCompressedPacket(t, conn); id != want {
			t.Fatalf("expected configuration packet %#x, got %#x", want, id)
		}
	}
	knownPacks := protocol.AppendVarInt(nil, 0x07)
	knownPacks = protocol.AppendVarInt(knownPacks, 1)
	knownPacks = appendTestString(knownPacks, "minecraft")
	knownPacks = appendTestString(knownPacks, "core")
	knownPacks = appendTestString(knownPacks, "1.21.11")
	if err := protocol.WritePacketWithCompression(conn, knownPacks, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	for range registry.Synchronized() {
		if id, _ := readCompressedPacket(t, conn); id != 0x07 {
			t.Fatalf("expected registry data, got %#x", id)
		}
	}
	if id, _ := readCompressedPacket(t, conn); id != 0x0D {
		t.Fatalf("expected update tags, got %#x", id)
	}
	if id, _ := readCompressedPacket(t, conn); id != 0x03 {
		t.Fatalf("expected finish configuration, got %#x", id)
	}
	if err := protocol.WritePacketWithCompression(conn, protocol.AppendVarInt(nil, 0x03), compressionThreshold); err != nil {
		t.Fatal(err)
	}

	// 进入世界：服务端把视距网格排入后台队列后即标记已加入，不等待区块
	// 全部发送。
	findSession(t, instance, name)

	// 确认服务器下发的同步位置（teleport ID 1），否则客户端预测会被回滚。
	confirm := protocol.AppendVarInt(nil, 0x00)
	confirm = protocol.AppendVarInt(confirm, 1)
	if err := protocol.WritePacketWithCompression(conn, confirm, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	return conn
}

// playPacketRecord 是后台读取协程记录的非区块数据包。
type playPacketRecord struct {
	id      int32
	payload []byte
}

// playArrivals 是后台读取协程的客户端侧观测：chunks 记录每个 Chunk Data 的
// 到达时刻（用于测量发送间隔，不受用例线程何时读取影响），others 记录其他
// 数据包（用于断言命令等仍被处理）。
type playArrivals struct {
	chunks chan time.Time
	others chan playPacketRecord
}

func newPlayArrivals() *playArrivals {
	return &playArrivals{
		chunks: make(chan time.Time, 4096),
		others: make(chan playPacketRecord, 1024),
	}
}

// recordPlayPackets 在后台连续读取连接：用例线程只消费记录，不需要在特定
// 时刻读取；同时保证客户端“一直在读”，服务端写不会因为客户端不读而触发
// 写超时（sessionWriteTimeout = 5s）。读失败（连接关闭）后退出。
// 本测试关闭了 Keep Alive，因此这里不需要回复心跳。
func recordPlayPackets(conn net.Conn, arrivals *playArrivals, done chan<- struct{}) {
	defer close(done)
	for {
		packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
		if err != nil {
			return
		}
		id, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			return
		}
		if id == protocol.PlayPacketIDChunkData {
			arrivals.chunks <- time.Now()
			continue
		}
		select {
		case arrivals.others <- playPacketRecord{id: id, payload: packet}:
		default: // 用例不关心的包不阻塞读取
		}
	}
}

// chunkStreamSnapshot 在同一把 chunkMu 下读取后台区块队列与已发送集合的
// 长度，避免两次读取之间被流 worker 改变。
func chunkStreamSnapshot(s *session) (queued, sent int) {
	s.chunkMu.Lock()
	defer s.chunkMu.Unlock()
	return len(s.chunkQueue) - s.chunkQueueHead, len(s.sentChunks)
}

// waitForChunkStream 轮询区块流送状态直到 cond 成立，返回期间观测到的队列
// 长度峰值（用于断言队列有界）；超时让测试失败。
func waitForChunkStream(t *testing.T, s *session, timeout time.Duration, what string, cond func(queued, sent int) bool) int {
	t.Helper()
	deadline := time.Now().Add(timeout)
	peak := 0
	for {
		queued, sent := chunkStreamSnapshot(s)
		if queued > peak {
			peak = queued
		}
		if cond(queued, sent) {
			return peak
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待 %s 超时：排队=%d 已发送=%d", what, queued, sent)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// waitForChunkArrivals 等待客户端收到 count 个 Chunk Data，返回它们的到达时刻。
// 超时（例如服务端停止发送）让测试失败。
func waitForChunkArrivals(t *testing.T, arrivals *playArrivals, count int) []time.Time {
	t.Helper()
	times := make([]time.Time, 0, count)
	deadline := time.After(60 * time.Second)
	for len(times) < count {
		select {
		case at := <-arrivals.chunks:
			times = append(times, at)
		case <-deadline:
			t.Fatalf("等待 Chunk Data 超时：只到达 %d/%d", len(times), count)
		}
	}
	return times
}

// pendingChunkArrivals 非阻塞地取走已记录的到达时刻（用于清掉上一段的记录）。
func pendingChunkArrivals(arrivals *playArrivals) []time.Time {
	var times []time.Time
	for {
		select {
		case at := <-arrivals.chunks:
			times = append(times, at)
		default:
			return times
		}
	}
}

// waitForSystemChat 等待包含 text 的 System Chat；其余数据包按到达顺序消费。
func waitForSystemChat(t *testing.T, arrivals *playArrivals, text string) {
	t.Helper()
	deadline := time.After(30 * time.Second)
	for {
		select {
		case record := <-arrivals.others:
			if record.id == protocol.PlayPacketIDSystemChat && bytes.Contains(record.payload, []byte(text)) {
				return
			}
		case <-deadline:
			t.Fatalf("等待包含 %q 的 System Chat 超时", text)
		}
	}
}

// sendChunkBatchRate 上报客户端期望的每 tick 区块数（Chunk Batch Received）。
func sendChunkBatchRate(t *testing.T, conn net.Conn, rate float32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChunkBatchReceived)
	packet = protocol.AppendFloat32(packet, rate)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// waitForChunkSendRate 等待会话读循环处理完上报的速率。
func waitForChunkSendRate(t *testing.T, s *session, rate float32) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for math.Float32frombits(s.desiredChunksPerTick.Load()) != rate {
		if time.Now().After(deadline) {
			t.Fatalf("会话未应用客户端上报的区块速率：got=%v want=%v",
				math.Float32frombits(s.desiredChunksPerTick.Load()), rate)
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// TestSessionChunkBacklogDegradesWithoutBlockingTick 覆盖 TODO §2.1 P0-2
// “预取队列积压时降级为降低发送速率，而不是阻塞 tick”：
//  1. 队列有界：跨区块后后台队列 = 新中心缺失的整列 2*vd+1 个区块，且始终
//     不超过视距网格；
//  2. tick 不被阻塞：积压期间连续 tick 计数前进、单帧耗时不出现阻塞级尖峰，
//     且积压不会被 tick 消化（tick 不等待区块生成/发送）；
//  3. 其他数据包仍被处理：积压期间 /list 正常返回 System Chat；
//  4. 速率限制生效：客户端回报每 tick 1 个区块后，Chunk Data 的到达间隔保持
//     接近 50ms 窗口；
//  5. 积压最终排空：整列区块全部到达客户端，服务端队列清空，当前视距
//     窗口没有空洞。
func TestSessionChunkBacklogDegradesWithoutBlockingTick(t *testing.T) {
	if raceInstrumentation {
		// 该用例断言 50ms 区块限速窗口与三帧 tick 的相对时序；-race 会把
		// 单帧 tick 放大到数百毫秒，后台队列在断言前就被发完，时序假设失效。
		// 非 race CI 仍执行本用例；阻塞回归另有 tickBlockedBudget 门禁。
		t.Skip("chunk backlog 50ms timing assertions are not meaningful under -race")
	}
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServerWithViewDistance(t, cfg, "Backlogged", chunkBacklogViewDistance)
	player := findSession(t, instance, "Backlogged")
	grid := (2*chunkBacklogViewDistance + 1) * (2*chunkBacklogViewDistance + 1)
	column := 2*chunkBacklogViewDistance + 1

	// 后台读取协程：客户端侧到达时刻与“一直在读”的保证。
	arrivals := newPlayArrivals()
	readerDone := make(chan struct{})
	if err := conn.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	if err := conn.SetWriteDeadline(time.Now().Add(5 * time.Minute)); err != nil {
		t.Fatal(err)
	}
	go recordPlayPackets(conn, arrivals, readerDone)
	t.Cleanup(func() {
		_ = conn.Close()
		<-readerDone
	})

	// 加入世界：未回报速率（不限速），后台 worker 一次把整张视距网格发完。
	waitForChunkArrivals(t, arrivals, grid)
	waitForChunkStream(t, player, 60*time.Second, "加入世界后的区块流静默",
		func(queued, sent int) bool { return queued == 0 && sent == grid })

	// 客户端回报“每 tick 1 个区块”：streamChunks 每个 50ms 窗口最多发 1 个。
	sendChunkBatchRate(t, conn, 1)
	waitForChunkSendRate(t, player, 1)
	centerBefore := player.chunkCenter()

	// 跨一个区块边界：新中心窗口多出一整列 column 个区块，全部进入后台队列。
	startX, _, startZ, _, _ := player.playerPosition()
	walkTo(t, conn, instance, startX+16, startZ)
	wantCenter := world.ChunkPos{X: centerBefore.X + 1, Z: centerBefore.Z}
	// syncChunks 先填队列并启动流 worker，最后才更新 centerChunk；只等队列
	// 非空会在中心更新前通过，导致测试在跨边界包尚未完全处理时断言失败。
	deadline := time.Now().Add(20 * time.Second)
	for player.chunkCenter() != wantCenter {
		if time.Now().After(deadline) {
			t.Fatalf("区块中心 = %+v, want %+v：玩家应正好跨过一个区块边界",
				player.chunkCenter(), wantCenter)
		}
		time.Sleep(2 * time.Millisecond)
	}
	waitForChunkStream(t, player, 20*time.Second, "中心变化后的后台积压",
		func(queued, _ int) bool { return queued > 0 })
	queued, sent := chunkStreamSnapshot(player)
	// 流 worker 会先把队首区块出队、生成并发送后才标记已发送，因此“排队 +
	// 本次新增已发送”可能比整列少 1（恰好一个区块在途）。
	if inFlight := column - queued - (sent - grid); inFlight < 0 || inFlight > 1 {
		t.Fatalf("积压快照 排队=%d 本次新增已发送=%d, want 合计 %d（新中心缺失的整列，允许一个在途）",
			queued, sent-grid, column)
	}
	if queued > grid {
		t.Fatalf("后台队列长度 = %d 超过视距网格 %d", queued, grid)
	}

	// tick 不被积压阻塞：tick 只做内存逻辑并把数据包放入会话写队列。
	// 单帧上限 500ms = 正常帧预算 50ms 的 10 倍，只用于捕捉“tick 内等待
	// 区块生成/网络写”这类阻塞级回归；性能判定由 benchmark 负责。
	// 3 帧 tick 远短于积压存活时间（column 个区块 × 50ms 窗口 ≈ 1s），
	// 即使 -race 下变慢也不会把积压跑完。
	tickBlockedBudget := 500 * time.Millisecond
	if raceInstrumentation {
		// -race 下区块序列化/调度显著变慢；保留 2s 上限只捕捉真正的
		// 阻塞级回归，避免把 race 插桩耗时误判为 tick 阻塞。
		tickBlockedBudget = 2 * time.Second
	}
	const tickCount = 3
	tickStart := instance.gameTicks.Load()
	var worstTick time.Duration
	for i := 0; i < tickCount; i++ {
		started := time.Now()
		instance.tick()
		if elapsed := time.Since(started); elapsed > worstTick {
			worstTick = elapsed
		}
	}
	if got := instance.gameTicks.Load(); got != tickStart+tickCount {
		t.Fatalf("积压期间游戏刻 %d → %d, want +%d", tickStart, got, tickCount)
	}
	if worstTick > tickBlockedBudget {
		t.Fatalf("积压期间单帧 tick 耗时 %v 超过 %v", worstTick, tickBlockedBudget)
	}
	// 积压由 50ms 窗口限速，每窗口最多 1 个区块；tickCount 帧 tick（毫秒级）
	// 不可能把整列积压发完。队列已空就说明 tick 等过区块流。
	if queued, _ := chunkStreamSnapshot(player); queued <= 0 {
		t.Fatalf("%d 帧 tick（最慢 %v）之后后台队列已清空：tick 不应等待区块流发送", tickCount, worstTick)
	}

	// 积压期间其他数据包仍被处理：命令走会话读循环，与区块流 worker 独立。
	sendChatCommand(t, conn, "/list")
	waitForSystemChat(t, arrivals, "当前有")

	// 速率限制：积压的整列区块都应接 50ms 窗口到达客户端。到达时刻由后台
	// 读取协程记录，与用例线程何时消费无关（客户端读缓冲不会把间隔压扁）。
	// 单次调度停顿会把两个包挤在一起，因此用中位间隔 + 整段吞吐两个不限
	// 偶发停顿的口径：停顿只会让整段更长，不会变小。
	backlogArrivals := waitForChunkArrivals(t, arrivals, column)
	gaps := make([]time.Duration, 0, len(backlogArrivals)-1)
	for i := 1; i < len(backlogArrivals); i++ {
		gaps = append(gaps, backlogArrivals[i].Sub(backlogArrivals[i-1]))
	}
	sort.Slice(gaps, func(i, j int) bool { return gaps[i] < gaps[j] })
	// 30ms 下界：限速按 50ms 窗口计算，回环网络与调度误差远小于 20ms；
	// 不限速时相邻区块只相隔亚毫秒，两者不会混淆。
	if median := gaps[len(gaps)/2]; median < 30*time.Millisecond {
		t.Fatalf("积压期间 Chunk Data 中位到达间隔 %v < 30ms：按回报速率限速未生效；间隔 %v", median, gaps)
	}
	elapsed := backlogArrivals[len(backlogArrivals)-1].Sub(backlogArrivals[0])
	// 每 50ms 窗口最多 1 个区块：column-1 个间隔至少要 (column-2) 个窗口；
	// 下界取 40ms/窗口，留出计时误差余量。
	if minimum := time.Duration(column-2) * 40 * time.Millisecond; elapsed < minimum {
		t.Fatalf("%d 个区块在 %v 内全部到达，短于 %v：按回报速率限速未生效", column, elapsed, minimum)
	}

	// 客户端恢复不限速回报：排空后不得再补发区块。
	sendChunkBatchRate(t, conn, 0)
	if extra := pendingChunkArrivals(arrivals); len(extra) != 0 {
		t.Fatalf("中心变化后共收到 %d 个区块，want %d", len(backlogArrivals)+len(extra), column)
	}
	peak := waitForChunkStream(t, player, 30*time.Second, "积压排空",
		func(queued, sent int) bool { return queued == 0 && sent >= grid+column })
	if peak > grid {
		t.Fatalf("排空过程中后台队列峰值 = %d 超过视距网格 %d", peak, grid)
	}

	// 当前视距窗口无空洞：积压排空后再跨区块也不会补发旧窗口。
	center := player.chunkCenter()
	player.chunkMu.Lock()
	sentChunks := make(map[world.ChunkPos]struct{}, len(player.sentChunks))
	for pos := range player.sentChunks {
		sentChunks[pos] = struct{}{}
	}
	player.chunkMu.Unlock()
	if holes := chunkWindowHoles(center, chunkBacklogViewDistance, sentChunks); holes != 0 {
		t.Fatalf("排空后当前中心 %+v 的视距窗口仍有 %d 个空洞", center, holes)
	}
}
