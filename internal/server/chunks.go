//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"container/list"
	"context"
	"errors"
	"log/slog"
	"math"
	"runtime/debug"
	"sync"
	"sync/atomic"
	"time"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 区块流式加载：玩家视距内的区块持续保持已发送状态；
// 跨区块移动时增量发送新区块，并卸载超出 视距+2 的旧区块。
//
// sentChunks / chunkQueue 由会话 goroutine 与后台区块流 worker 共享，
// 统一由 session.chunkMu 保护；centerChunk 在 /tp 指定目标玩家时也会由
// 命令执行者的 goroutine 访问，因此读写都必须持锁。

// viewDistance 返回该会话使用的区块视距（正方形半径）：客户端 Client
// Information 的 view_distance 与服务端视距的较小值（原版 ChunkMap.b）。
func (s *session) viewDistance() int {
	return s.chunkViewDistance()
}

// chunkWindowRadius 返回区块窗口的有效半径 min(3, viewDistance)。
// 进入世界与跨区块移动时服务器会同步发送这一圈区块，其余交给流 worker，
// 因此这一圈既是一次同步阻塞的上界，也是“铺满/追平”指标的观察范围。
func chunkWindowRadius(viewDistance int) int {
	if viewDistance < 0 {
		return 0
	}
	return min(3, viewDistance)
}

// chunkWindowHoles 返回以 center 为中心、半径 chunkWindowRadius(viewDistance)
// 的正方形窗口内尚未发送的区块数。窗口边界按 Chebyshev 距离裁剪到视距：
// (center.X±r, center.Z±r) 其中 r = min(3, viewDistance)，共 (2r+1)² 个。
// sent 只读（调用方保证）。
func chunkWindowHoles(center world.ChunkPos, viewDistance int, sent map[world.ChunkPos]struct{}) int {
	radius := chunkWindowRadius(viewDistance)
	holes := 0
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			if _, ok := sent[world.ChunkPos{X: center.X + dx, Z: center.Z + dz}]; !ok {
				holes++
			}
		}
	}
	return holes
}

// chunkStreamWindow 是服务端区块流送指标的单窗口观测状态，由 session.chunkMu
// 保护（不新增任何锁）。fill 窗口统计“进入世界铺满中心窗口”，其余窗口
// 统计“中心变化后补满”；补满时由 markChunkSent* 记录一次耗时样本。
// 它只用于诊断，不参与发送决策。
type chunkStreamWindow struct {
	// center 是本窗口的中心区块（setChunkCenter 时对齐到客户端实际中心）。
	center world.ChunkPos
	// viewDistance 是本窗口建立时的视距，用于重算窗口半径。
	viewDistance int
	// startNanos 是计时起点（fill 为 resetChunkTracking 时刻或首个 sync
	// 开始时刻；catch-up 为 syncChunks 入口时刻）。
	startNanos int64
	// pending 是窗口内尚未发送的区块数；0 表示已补满。
	pending int
	// fill 为 true 表示这是“进入世界铺满”窗口。
	fill bool
	// active 表示窗口仍在计时（尚未补满）。
	active bool
}

// beginChunkWindow 记录一次区块窗口观测起点：统计窗口空洞并发布，决定本次
// 是“进入世界铺满”还是“中心变化补满”样本。每个中心变化调用一次（不在
// 每区块热路径上），由 chunkMu 保护。
func (s *session) beginChunkWindow(center world.ChunkPos, viewDistance int, now int64) {
	s.chunkMu.Lock()
	defer s.chunkMu.Unlock()
	holes := chunkWindowHoles(center, viewDistance, s.sentChunks)
	fill := !s.chunkFillDone
	start := now
	if fill && s.chunkFillStart != 0 {
		start = s.chunkFillStart
	}
	s.chunkWindow = chunkStreamWindow{
		center:       center,
		viewDistance: viewDistance,
		startNanos:   start,
		pending:      holes,
		fill:         fill,
		// 首次进入世界即使窗口已满也要记录一次 fill 样本，跨区块移动没有
		// 空洞（无处可发）时不产生无意义的 0 耗时样本。
		active: holes > 0 || fill,
	}
	s.server.metrics.observeChunkStreamHoles(holes)
	if s.chunkWindow.pending == 0 {
		s.completeChunkWindowLocked(now)
	}
}

// noteChunkWindowProgressLocked 在区块首次标记已发送时推进窗口计数，窗口
// 补满时记录一次耗时样本。调用方必须持有 chunkMu。
func (s *session) noteChunkWindowProgressLocked(pos world.ChunkPos) {
	window := &s.chunkWindow
	if !window.active || window.pending == 0 {
		return
	}
	radius := chunkWindowRadius(window.viewDistance)
	if absInt(pos.X-window.center.X) > radius || absInt(pos.Z-window.center.Z) > radius {
		return
	}
	window.pending--
	if window.pending == 0 {
		s.completeChunkWindowLocked(time.Now().UnixNano())
	}
}

// completeChunkWindowLocked 记录窗口补满样本并结束本次窗口观测。
// 调用方必须持有 chunkMu。
func (s *session) completeChunkWindowLocked(now int64) {
	window := &s.chunkWindow
	if !window.active {
		return
	}
	window.active = false
	elapsed := now - window.startNanos
	if elapsed < 0 {
		elapsed = 0
	}
	if window.fill {
		s.chunkFillDone = true
		s.chunkFillStart = 0
		s.server.metrics.observeChunkFill(elapsed)
		return
	}
	s.server.metrics.observeChunkStreamCatchUp(elapsed)
}

// syncChunks 同步发送 (centerX, centerZ) 附近的核心区块，并把视距内其余
// 尚未发送的区块排入后台流队列。
//
// 进入世界时只同步发送中心附近的一小圈区块（默认半径 3），其余区块交给
// 后台流 worker 分批发送。这样玩家不必等待 400+ 个区块全部生成/编码完成
// 才进入世界，CPU 与内存峰值也由一次性突发放平为持续小批。
// 视距 <= 3（测试/小视距服务器）仍一次性发送全部区块，保持原有行为。
func (s *session) syncChunks(centerX, centerZ int) error {
	if s == nil || s.server == nil {
		return nil
	}
	radius := s.viewDistance()
	dim := s.dimensionID()
	gameWorld := s.server.worldFor(dim)
	// 观测：中心变化（或进入世界）时统计立即窗口空洞数并开始 fill/catch-up
	// 计时；补满时刻在 markChunkSent*/setChunkCenter 里记录。
	s.beginChunkWindow(world.ChunkPos{X: centerX, Z: centerZ}, radius, time.Now().UnixNano())

	// 按由近到远的环序收集尚未发送的区块：单次持锁 + O(radius²) 环周遍历
	// （保持与原三重循环完全一致的顺序，同时把锁次数从 O(radius²) 降为 1）。
	missingPtr := r2009ChunkPosPool.Get().(*[]world.ChunkPos)
	missing := (*missingPtr)[:0]
	defer func() {
		if missingPtr != nil {
			*missingPtr = missing[:0]
			r2009ChunkPosPool.Put(missingPtr)
		}
	}()
	s.chunkMu.Lock()
	if _, ok := s.sentChunks[world.ChunkPos{X: centerX, Z: centerZ}]; !ok {
		missing = append(missing, world.ChunkPos{X: centerX, Z: centerZ})
	}
	for ring := 1; ring <= radius; ring++ {
		for dx := -ring; dx <= ring; dx++ {
			if absInt(dx) == ring {
				for dz := -ring; dz <= ring; dz++ {
					pos := world.ChunkPos{X: centerX + dx, Z: centerZ + dz}
					if _, ok := s.sentChunks[pos]; !ok {
						missing = append(missing, pos)
					}
				}
			} else {
				posNeg := world.ChunkPos{X: centerX + dx, Z: centerZ - ring}
				if _, ok := s.sentChunks[posNeg]; !ok {
					missing = append(missing, posNeg)
				}
				posPos := world.ChunkPos{X: centerX + dx, Z: centerZ + ring}
				if _, ok := s.sentChunks[posPos]; !ok {
					missing = append(missing, posPos)
				}
			}
		}
	}

	// 小视距（测试/小服务器）一次性发送全部区块；生产视距不在登录时
	// 同步发送任何区块，全部交给后台流 worker。此前半径 >3 时仍同步
	// 生成/编码 7×7 个区块，300 人冷启动会把登录阻塞在区块生成上（实测
	// 有客户端在 20 秒内无法进入世界）。后台流会立即开始发送，客户端
	// 进入世界不再依赖这 49 个区块全部就绪。
	const streamPrefetchAhead = 64
	immediate := len(missing)
	if radius > 3 {
		immediate = 0
	}
	// 预取范围包含视距外多一圈，玩家跨区块时新环带已在后台生成。
	prefetchPositions := missing
	outer := radius + 1
	for dx := -outer; dx <= outer; dx++ {
		if absInt(dx) == outer {
			for dz := -outer; dz <= outer; dz++ {
				pos := world.ChunkPos{X: centerX + dx, Z: centerZ + dz}
				if _, ok := s.sentChunks[pos]; !ok {
					prefetchPositions = append(prefetchPositions, pos)
				}
			}
		} else {
			posNeg := world.ChunkPos{X: centerX + dx, Z: centerZ - outer}
			if _, ok := s.sentChunks[posNeg]; !ok {
				prefetchPositions = append(prefetchPositions, posNeg)
			}
			posPos := world.ChunkPos{X: centerX + dx, Z: centerZ + outer}
			if _, ok := s.sentChunks[posPos]; !ok {
				prefetchPositions = append(prefetchPositions, posPos)
			}
		}
	}
	s.chunkMu.Unlock()
	prefetch := immediate + streamPrefetchAhead
	if prefetch > len(prefetchPositions) {
		prefetch = len(prefetchPositions)
	}
	// 先以高优先级生成玩家当前可见的核心区块；远景预取排在其后。
	if immediate > 0 {
		gameWorld.PrefetchPriority(prefetchPositions[:immediate])
	}
	if prefetch > immediate {
		gameWorld.Prefetch(prefetchPositions[immediate:prefetch])
	}

	batch := 0
	for _, pos := range missing[:immediate] {
		chunk, err := gameWorld.Chunk(pos.X, pos.Z)
		if err != nil {
			return err
		}
		if batch == 0 {
			if err := s.writePacket(protocol.EncodeChunkBatchStart()); err != nil {
				return err
			}
		}
		// 共享压缩帧：同一批/跟随的多名玩家复用同一份只读字节，
		// 免去逐连接重复编码与压缩。
		if err := s.writeChunkFrame(dim, pos, chunk); err != nil {
			return err
		}
		s.markChunkSent(pos)
		batch++
	}
	if batch > 0 {
		if err := s.writePacket(protocol.EncodeChunkBatchFinished(int32(batch))); err != nil {
			return err
		}
	}

	// 其余区块由单个流 worker 发送；新中心会递增 generation 并替换队列，
	// 若已有活跃 worker 则直接复用，避免每次跨区块无界派生 goroutine。
	s.chunkMu.Lock()
	s.chunkStreamGen++
	s.chunkStreamDim = dim
	s.chunkQueue = append(s.chunkQueue[:0], missing[immediate:]...)
	s.chunkQueueHead = 0
	startWorker := false
	gen := s.chunkStreamGen
	if len(s.chunkQueue) > 0 && !s.chunkStreamActive {
		s.chunkStreamActive = true
		startWorker = true
	}
	s.server.metrics.observeChunkStreamQueue(len(s.chunkQueue) - s.chunkQueueHead)
	s.chunkMu.Unlock()
	*missingPtr = missing[:0]
	r2009ChunkPosPool.Put(missingPtr)
	missingPtr = nil
	if startWorker {
		go s.streamChunks(gen, dim)
	}

	// 视距外多 2 圈的区块才遗忘，避免跨边界往返反复发送。
	// 直接在锁内筛选超出 limit 的区块，避免每次跨边界拷贝全部已发送集合。
	limit := radius + 2
	toForgetPtr := r2009ChunkPosPool.Get().(*[]world.ChunkPos)
	toForget := (*toForgetPtr)[:0]
	defer func() {
		*toForgetPtr = toForget[:0]
		r2009ChunkPosPool.Put(toForgetPtr)
	}()
	s.chunkMu.Lock()
	for pos := range s.sentChunks {
		if absInt(pos.X-centerX) > limit || absInt(pos.Z-centerZ) > limit {
			toForget = append(toForget, pos)
		}
	}
	s.chunkMu.Unlock()
	forgot := false
	if len(toForget) > 0 {
		forgetPackets := make([][]byte, len(toForget))
		for i, pos := range toForget {
			forgetPackets[i] = protocol.EncodeForgetLevelChunk(int32(pos.X), int32(pos.Z))
		}
		if err := s.writePackets(forgetPackets...); err != nil {
			return err
		}
		s.chunkMu.Lock()
		for _, pos := range toForget {
			delete(s.sentChunks, pos)
			if len(s.pendingBlockUpdates) > 0 {
				delete(s.pendingBlockUpdates, pos)
			}
			if len(s.pendingBlockUpdatesFrame) > 0 {
				delete(s.pendingBlockUpdatesFrame, pos)
			}
		}
		s.chunkMu.Unlock()
		forgot = true
	}
	s.setChunkCenter(world.ChunkPos{X: centerX, Z: centerZ})
	if forgot && s.server != nil {
		// 玩家移动导致视距外区块被遗忘时，立即唤醒卸载循环而不等待 5 秒周期扫描。
		s.server.wakeChunkUnload()
	}
	return nil
}

const maxPendingBlockUpdatesPerChunk = 4096

// queueBlockUpdate 把方块更新发给已经收到该区块的玩家；若区块尚未发送，
// 先按区块暂存，待 markChunkSent 时补发，避免客户端的未加载区块丢弃更新。
func (s *session) queueBlockUpdate(pos world.ChunkPos, packet []byte) {
	s.chunkMu.Lock()
	if _, sent := s.sentChunks[pos]; sent {
		s.chunkMu.Unlock()
		s.tryWrite(packet)
		return
	}
	if s.pendingBlockUpdates == nil {
		s.pendingBlockUpdates = make(map[world.ChunkPos][][]byte)
	}
	if len(s.pendingBlockUpdates[pos]) < maxPendingBlockUpdatesPerChunk {
		s.pendingBlockUpdates[pos] = append(s.pendingBlockUpdates[pos], packet)
	}
	s.chunkMu.Unlock()
}

// queueBlockUpdateFrame 与 queueBlockUpdate 相同，但入参是已经压缩好的帧
// （广播路径压缩一次后由多个会话共享）。同步写路径（无 output）不使用。
func (s *session) queueBlockUpdateFrame(pos world.ChunkPos, frame []byte) {
	s.chunkMu.Lock()
	if _, sent := s.sentChunks[pos]; sent {
		s.chunkMu.Unlock()
		s.tryWriteShared(frame)
		return
	}
	if s.pendingBlockUpdatesFrame == nil {
		s.pendingBlockUpdatesFrame = make(map[world.ChunkPos][][]byte)
	}
	if len(s.pendingBlockUpdatesFrame[pos]) < maxPendingBlockUpdatesPerChunk {
		s.pendingBlockUpdatesFrame[pos] = append(s.pendingBlockUpdatesFrame[pos], frame)
	}
	s.chunkMu.Unlock()
}

// writeChunkFrame 在区块发送锁内确认帧仍对应当前 revision；若方块在
// 编码期间被修改，重新取帧，避免旧 ChunkData 覆盖 Block Update。
func (s *session) writeChunkFrame(dim world.Dimension, pos world.ChunkPos, chunk *world.Chunk) error {
	rev := chunk.Revision()
	pf := s.server.chunkPacketPooled(dim, pos, chunk)
	s.server.chunkSendMu.Lock()
	if chunk.Revision() != rev {
		pf.Release()
		pf = s.server.chunkPacketPooled(dim, pos, chunk)
	}
	err := s.writePooledFrame(pf)
	s.server.chunkSendMu.Unlock()
	if err == nil {
		s.server.metrics.chunksSent.Add(1)
	}
	return err
}

// chunkSendRate 返回客户端回报的每 tick 区块数；尚未回报时返回 0（不节流）。
func (s *session) chunkSendRate() float32 {
	bits := s.desiredChunksPerTick.Load()
	if bits == 0 {
		return 0
	}
	return math.Float32frombits(bits)
}

// streamChunks 后台分块发送剩余区块；generation 改变或会话结束时退出。
// 每个区块仍单独包裹 Chunk Batch Start/Finished；根据客户端 Chunk Batch
// Received 的 rate 限制每 50ms 窗口发送的区块数，避免客户端尚未消费时
// 服务器把整个队列倾泻到连接上。
func (s *session) streamChunks(gen uint64, dim world.Dimension) {
	cleared := false
	defer func() {
		if cleared {
			return
		}
		s.chunkMu.Lock()
		s.chunkStreamActive = false
		s.chunkMu.Unlock()
	}()
	if s.output == nil {
		// 后台流只在 Play 阶段由 syncChunks 启动；Play 阶段的 writeFrame 是
		// 有界队列的非阻塞入队（满则失败关闭连接）。未进入 Play 的轻量会话
		// （测试）没有队列，同步写可能阻塞，因此不在持有 chunkMu 时发送。
		return
	}
	// 批次包固定不变：预先压缩，循环内只做非阻塞入队（不在 chunkMu 内压缩）。
	batchStartFrame, err := compressForOutput(protocol.EncodeChunkBatchStart())
	if err != nil {
		return
	}
	batchFinishedFrame, err := compressForOutput(protocol.EncodeChunkBatchFinished(1))
	if err != nil {
		return
	}
	gameWorld := s.server.worldFor(dim)
	windowStart := time.Now()
	sentInWindow := 0
	aheadBuf := make([]world.ChunkPos, 0, 32)
	prefetchCountdown := 0
	var rateTimer *time.Timer
	defer func() {
		if rateTimer != nil {
			rateTimer.Stop()
		}
	}()
	for {
		select {
		case <-s.chunkStop:
			return
		default:
		}
		s.chunkMu.Lock()
		var pos world.ChunkPos
		alreadySent := false
		for {
			if s.chunkQueueHead >= len(s.chunkQueue) {
				s.chunkQueue = s.chunkQueue[:0]
				s.chunkQueueHead = 0
				s.chunkStreamActive = false
				cleared = true
				s.chunkMu.Unlock()
				return
			}
			if gen != s.chunkStreamGen || dim != s.chunkStreamDim {
				gen = s.chunkStreamGen
				dim = s.chunkStreamDim
				gameWorld = s.server.worldFor(dim)
				prefetchCountdown = 0
			}
			pos = s.chunkQueue[s.chunkQueueHead]
			s.chunkQueueHead++
			if _, alreadySent = s.sentChunks[pos]; !alreadySent {
				break
			}
		}
		aheadBuf = aheadBuf[:0]
		if prefetchCountdown <= 0 {
			rem := s.chunkQueue[s.chunkQueueHead:]
			aheadEnd := min(len(rem), 32)
			aheadBuf = append(aheadBuf, rem[:aheadEnd]...)
			prefetchCountdown = 32
		}
		prefetchCountdown--
		if s.chunkQueueHead >= len(s.chunkQueue) {
			s.chunkQueue = s.chunkQueue[:0]
			s.chunkQueueHead = 0
		}
		s.chunkMu.Unlock()

		if len(aheadBuf) > 0 {
			gameWorld.Prefetch(aheadBuf)
		}
		// 当前要发送的区块高于后续远景预取，避免它排在旧队列尾部。
		var prioPos [1]world.ChunkPos
		prioPos[0] = pos
		gameWorld.PrefetchPriority(prioPos[:])
		chunk, err := gameWorld.Chunk(pos.X, pos.Z)
		if err != nil {
			return
		}
		select {
		case <-s.chunkStop:
			return
		default:
		}
		// 编码在 chunkMu 之外完成；chunkSendMu 内的 revision 复核是既有行为
		// （保证迟到的旧帧不会覆盖已入队的方块更新）。
		rev := chunk.Revision()
		pf := s.server.chunkPacketPooled(dim, pos, chunk)
		s.server.chunkSendMu.Lock()
		if chunk.Revision() != rev {
			pf.Release()
			pf = s.server.chunkPacketPooled(dim, pos, chunk)
		}
		// generation 校验与帧入队必须在同一把 chunkMu 内完成：否则旧维度/
		// 旧中心的区块帧可能排到 Respawn 或新中心控制包之后，客户端会把
		// 旧内容写进新维度同名坐标的区块。帧已在锁外编码，这里只做非阻塞
		// 入队，因此不会在锁内做阻塞网络写；chunkSendMu -> chunkMu 与
		// broadcastBlockUpdate -> queueBlockUpdate 的既有加锁顺序一致。
		s.chunkMu.Lock()
		if gen != s.chunkStreamGen {
			pf.Release()
			s.chunkMu.Unlock()
			s.server.chunkSendMu.Unlock()
			continue
		}
		sendErr := s.writeFrame(batchStartFrame)
		if sendErr == nil {
			sendErr = s.writePooledFrame(pf)
		} else {
			pf.Release()
		}
		if sendErr == nil {
			sendErr = s.writeFrame(batchFinishedFrame)
		}
		if sendErr != nil {
			s.chunkMu.Unlock()
			s.server.chunkSendMu.Unlock()
			_ = s.conn.Close()
			return
		}
		s.markChunkSentLocked(pos)
		s.chunkMu.Unlock()
		s.server.chunkSendMu.Unlock()
		s.server.metrics.chunksSent.Add(1)
		sentInWindow++
		rate := s.chunkSendRate()
		perWindow := 0
		if rate > 0 {
			perWindow = int(math.Ceil(float64(rate) * 0.05))
			if perWindow < 1 {
				perWindow = 1
			}
			if perWindow > 64 {
				perWindow = 64
			}
		}
		if perWindow > 0 && sentInWindow >= perWindow {
			if wait := 50*time.Millisecond - time.Since(windowStart); wait > 0 {
				if rateTimer == nil {
					rateTimer = time.NewTimer(wait)
				} else {
					rateTimer.Reset(wait)
				}
				select {
				case <-rateTimer.C:
				case <-s.chunkStop:
					return
				}
			}
			windowStart = time.Now()
			sentInWindow = 0
		}
	}
}

func (s *session) chunkSent(pos world.ChunkPos) bool {
	s.chunkMu.Lock()
	defer s.chunkMu.Unlock()
	_, ok := s.sentChunks[pos]
	return ok
}

func (s *session) markChunkSent(pos world.ChunkPos) {
	s.chunkMu.Lock()
	s.markChunkSentLocked(pos)
	s.chunkMu.Unlock()
}

// markChunkSentLocked 记录已发送区块（并补发暂存的方块更新），首次标记时
// 推进流送窗口观测。调用方必须持有 chunkMu。
func (s *session) markChunkSentLocked(pos world.ChunkPos) {
	if _, sent := s.sentChunks[pos]; !sent {
		s.sentChunks[pos] = struct{}{}
		s.noteChunkWindowProgressLocked(pos)
	}
	if len(s.pendingBlockUpdates) > 0 {
		for _, packet := range s.pendingBlockUpdates[pos] {
			s.tryWrite(packet)
		}
		delete(s.pendingBlockUpdates, pos)
	}
	if len(s.pendingBlockUpdatesFrame) > 0 {
		for _, frame := range s.pendingBlockUpdatesFrame[pos] {
			s.tryWriteShared(frame)
		}
		delete(s.pendingBlockUpdatesFrame, pos)
	}
}

// markChunkSentIf 只在 generation 仍有效时标记，避免旧流 worker 在维度/
// 中心切换后污染新的已发送集合。
func (s *session) markChunkSentIf(gen uint64, pos world.ChunkPos) bool {
	s.chunkMu.Lock()
	defer s.chunkMu.Unlock()
	if gen != s.chunkStreamGen {
		return false
	}
	s.markChunkSentLocked(pos)
	return true
}

func (s *session) forgetChunkSent(pos world.ChunkPos) {
	s.chunkMu.Lock()
	delete(s.sentChunks, pos)
	if len(s.pendingBlockUpdates) > 0 {
		delete(s.pendingBlockUpdates, pos)
	}
	if len(s.pendingBlockUpdatesFrame) > 0 {
		delete(s.pendingBlockUpdatesFrame, pos)
	}
	s.chunkMu.Unlock()
}

func (s *session) chunkSentSnapshot() []world.ChunkPos {
	s.chunkMu.Lock()
	defer s.chunkMu.Unlock()
	positions := make([]world.ChunkPos, 0, len(s.sentChunks))
	for pos := range s.sentChunks {
		positions = append(positions, pos)
	}
	return positions
}

// resetChunkTracking 清空已发送记录与待发送队列（切换维度/重生/首次进入）。
func (s *session) resetChunkTracking() {
	s.chunkMu.Lock()
	hadSent := len(s.sentChunks) > 0
	s.chunkStreamGen++
	if s.sentChunks == nil {
		s.sentChunks = make(map[world.ChunkPos]struct{})
	} else {
		clear(s.sentChunks)
	}
	if s.pendingBlockUpdates != nil {
		clear(s.pendingBlockUpdates)
	}
	if s.pendingBlockUpdatesFrame != nil {
		clear(s.pendingBlockUpdatesFrame)
	}
	s.chunkQueue = s.chunkQueue[:0]
	s.chunkQueueHead = 0
	// 世界重建：旧窗口的计时/空洞状态作废（不产生样本），进入世界铺满
	// 窗口从这里重新计时；旧 generation 的流 worker 也不会再推进该窗口。
	s.chunkWindow = chunkStreamWindow{}
	s.chunkFillDone = false
	s.chunkFillStart = time.Now().UnixNano()
	s.chunkMu.Unlock()
	if hadSent && s.server != nil {
		s.server.wakeChunkUnload()
	}
}

// stopChunkStream 停止后台区块流 worker；可重复调用。
func (s *session) stopChunkStream() {
	if s.chunkStop == nil {
		return
	}
	s.chunkStreamOnce.Do(func() {
		close(s.chunkStop)
	})
}

// chunkCenter 返回最近一次同步的区块中心。centerChunk 由 chunkMu 保护，
// 因为 /tp 指定目标玩家时由命令执行者的 goroutine 调用 syncChunks。
func (s *session) chunkCenter() world.ChunkPos {
	s.chunkMu.Lock()
	center := s.centerChunk
	s.chunkMu.Unlock()
	return center
}

func (s *session) setChunkCenter(center world.ChunkPos) {
	s.chunkMu.Lock()
	s.centerChunk = center
	// 同步发送结束：把窗口锚点对齐到客户端实际使用的中心，并用最终已发送
	// 集合重算剩余空洞。剩 0 时立即记录样本（重复记不了：窗口已不再计时），
	// 否则由后台流 worker 在 markChunkSentIf 里补满。
	window := &s.chunkWindow
	if window.active && window.pending > 0 {
		window.center = center
		window.pending = chunkWindowHoles(center, window.viewDistance, s.sentChunks)
		if window.pending == 0 {
			s.completeChunkWindowLocked(time.Now().UnixNano())
		}
	}
	s.chunkMu.Unlock()
}

// updateChunks 在玩家跨越区块边界时增量同步区块；写失败时关闭连接。
func (s *session) updateChunks(x, z float64) {
	if s == nil || s.server == nil || !isFiniteFloat64(x) || !isFiniteFloat64(z) {
		return
	}
	centerX := int(math.Floor(x)) >> 4
	centerZ := int(math.Floor(z)) >> 4
	center := s.chunkCenter()
	if centerX == center.X && centerZ == center.Z {
		return
	}
	if err := s.writePacket(protocol.EncodeSetCenterChunk(int32(centerX), int32(centerZ))); err != nil {
		_ = s.conn.Close()
		return
	}
	if err := s.syncChunks(centerX, centerZ); err != nil {
		slog.Debug("chunk streaming failed", "name", s.name, "error", err)
		_ = s.conn.Close()
	}
}

func absInt(value int) int {
	if value < 0 {
		return -value
	}
	return value
}

type chunkPacketKey struct {
	dim world.Dimension
	pos world.ChunkPos
}

// chunkPacketCache 是跨玩家共享的区块数据包缓存：多名玩家看到同一区块时
// 只编码一次，后续直接复用同一份只读字节（并发读安全）。按 LRU 有界；
// 条目同时记录来源 *Chunk 与修改计数（revision），区块卸载重载或内容
// 修改后自动失效。键包含维度（不同维度可能有相同区块坐标）。
// 并发的同一区块未命中请求经 inflight 合并（singleflight）：同时进入
// 世界的多名玩家不会对同一区块重复编码与压缩。
type chunkPacketCache struct {
	mu      sync.Mutex
	entries map[chunkPacketKey]*list.Element
	order   *list.List // 前端最新
	// hits/misses 为观测计数：hits = 复用缓存次数，misses = 实际编码次数。
	hits   atomic.Uint64
	misses atomic.Uint64
	// inflight 是进行中的编码（值为完成信号）；等待者醒来后重查缓存。
	inflight map[chunkPacketKey]chan struct{}
}

// chunkEncodePool 复用区块编码缓冲（128 KiB/次，容纳真实光照数组），避免每次缓存未命中
// 都分配大缓冲（加入风暴时的分配峰值）。
var chunkEncodePool = sync.Pool{
	New: func() any {
		buffer := make([]byte, 0, 128*1024)
		return &buffer
	},
}

var r2009ChunkPosPool = sync.Pool{
	New: func() any {
		positions := make([]world.ChunkPos, 0, 64)
		return &positions
	},
}

type chunkPacketEntry struct {
	key   chunkPacketKey
	chunk *world.Chunk
	rev   uint64
	// pooled 是零拷贝池化压缩帧；缓存持有一份引用，淘汰/失效时 Release。
	pooled *protocol.PooledFrame
	// frame 是 pooled.Bytes() 的只读切片视图。
	frame []byte
}

// chunkPacketCacheMaxDefault 是缓存的区块包上限默认值。压缩帧约 0.5–2 KiB/项，
// 4096 项上限约 4–8 MiB，且能覆盖多名玩家的完整视距（加入风暴后近 100%
// 命中）；小于单个玩家的区块数会随移动反复失效重编码（实测显著劣化）。
//
// 实际上限按性能档位调整（见 chunkPacketCacheLimit）：低内存档位减少常驻
// 内存，高性能档位保留更多帧以减少重编码。
const chunkPacketCacheMaxDefault = 4096

// chunkPacketCacheLimit 返回当前性能档位的区块帧缓存上限。
func chunkPacketCacheLimit() int {
	switch world.CurrentPerformanceLevel() {
	case world.PerformanceHigh:
		return 8192
	case world.PerformanceMid:
		return chunkPacketCacheMaxDefault
	default:
		return 1024
	}
}

// chunkPacket 返回区块数据包：命中缓存时复用同一份只读字节，
// 否则编码一次并缓存。同一区块的并发未命中经 singleflight 合并：
// 等待者不重复编码，领取同一份共享帧。
// chunkPacket 返回区块数据包只读切片视图（供不参与引用计数的旧调用方与测试使用）。
func (s *Server) chunkPacket(dim world.Dimension, pos world.ChunkPos, chunk *world.Chunk) []byte {
	pf := s.chunkPacketPooled(dim, pos, chunk)
	if pf == nil {
		return nil
	}
	pf.Pin()
	frame := pf.Bytes()
	pf.Release()
	return frame
}

// chunkPacketPooled 返回带引用计数的零拷贝区块压缩帧（调用方拥有 1 次引用，
// 写出或丢弃后必须调用 Release）。命中缓存时零分配共享同一帧，未命中时
// 直接在池化缓冲中原地编码与压缩，并经 singleflight 合并并发编码。
func (s *Server) chunkPacketPooled(dim world.Dimension, pos world.ChunkPos, chunk *world.Chunk) *protocol.PooledFrame {
	key := chunkPacketKey{dim: dim, pos: pos}
	cacheGeneration := s.chunkCacheGeneration.Load()
	for {
		rev := chunk.Revision()
		var stale *protocol.PooledFrame
		s.chunkPackets.mu.Lock()
		if s.chunkPackets.order == nil {
			s.chunkPackets.entries = make(map[chunkPacketKey]*list.Element)
			s.chunkPackets.order = list.New()
		}
		if elem, ok := s.chunkPackets.entries[key]; ok {
			entry := elem.Value.(*chunkPacketEntry)
			if entry.chunk == chunk && entry.rev == rev {
				s.chunkPackets.order.MoveToFront(elem)
				pf := entry.pooled.Retain()
				s.chunkPackets.mu.Unlock()
				s.chunkPackets.hits.Add(1)
				return pf
			}
			s.chunkPackets.order.Remove(elem)
			delete(s.chunkPackets.entries, key)
			stale = entry.pooled
		}
		// 同一区块的编码正在进行：等待结果后重查缓存。
		if wait, inflight := s.chunkPackets.inflight[key]; inflight {
			s.chunkPackets.mu.Unlock()
			stale.Release()
			<-wait
			continue
		}
		if s.chunkPackets.inflight == nil {
			s.chunkPackets.inflight = make(map[chunkPacketKey]chan struct{})
		}
		done := make(chan struct{})
		s.chunkPackets.inflight[key] = done
		s.chunkPackets.mu.Unlock()
		s.chunkPackets.misses.Add(1)

		buffer := chunkEncodePool.Get().(*[]byte)
		packet := world.AppendChunkDataPacket((*buffer)[:0], chunk)
		compressStart := time.Now()
		pf, err := protocol.CompressPacketFramePooled(packet, compressionThreshold)
		frameLen := 0
		if pf != nil {
			frameLen = len(pf.Bytes())
		}
		s.metrics.observeCompression(time.Since(compressStart).Nanoseconds(),
			int64(len(packet)), int64(frameLen))
		if cap(packet) <= 512*1024 {
			*buffer = packet[:0]
		}
		chunkEncodePool.Put(buffer)
		// 在新帧已分配/压缩完成后再释放旧缓存项，避免旧引用未释前被同一帧复用。
		stale.Release()

		var evicted *protocol.PooledFrame
		s.chunkPackets.mu.Lock()
		if err != nil {
			delete(s.chunkPackets.inflight, key)
			close(done)
			s.chunkPackets.mu.Unlock()
			slog.Error("构造区块帧失败", "error", err)
			return nil
		}
		if s.chunkPackets.order == nil {
			s.chunkPackets.entries = make(map[chunkPacketKey]*list.Element)
			s.chunkPackets.order = list.New()
		}
		if cacheGeneration != s.chunkCacheGeneration.Load() || s.chunkCacheIdle.Load() {
			delete(s.chunkPackets.inflight, key)
			close(done)
			s.chunkPackets.mu.Unlock()
			return pf
		}
		if chunk.Revision() != rev {
			delete(s.chunkPackets.inflight, key)
			close(done)
			s.chunkPackets.mu.Unlock()
			pf.Release()
			continue
		}
		entry := &chunkPacketEntry{
			key:    key,
			chunk:  chunk,
			rev:    rev,
			pooled: pf.Retain(),
			frame:  pf.Bytes(),
		}
		s.chunkPackets.entries[key] = s.chunkPackets.order.PushFront(entry)
		if s.chunkPackets.order.Len() > chunkPacketCacheLimit() {
			oldest := s.chunkPackets.order.Back()
			s.chunkPackets.order.Remove(oldest)
			oldEntry := oldest.Value.(*chunkPacketEntry)
			delete(s.chunkPackets.entries, oldEntry.key)
			evicted = oldEntry.pooled
		}
		delete(s.chunkPackets.inflight, key)
		close(done)
		s.chunkPackets.mu.Unlock()
		evicted.Release()
		return pf
	}
}

// 区块内存卸载：长时间跑图会让世界内存缓存不断增长，服务器周期性地把
// 距所有玩家都超过 视距+chunkUnloadMargin 的区块移出内存缓存；
// 其中未保存的区块会先写入磁盘，玩家再次接近时重新读取或重新生成。
const (
	// defaultChunkUnloadInterval 是卸载扫描的默认周期（Server.chunkUnloadInterval
	// 可覆盖；测试将其调大以避免周期卸载干扰断言）。
	defaultChunkUnloadInterval = 5 * time.Second
	// chunkUnloadMargin 是卸载半径相对视距的余量（区块）。
	// 大于会话侧的卸载余量（视距+2），避免刚发出的区块立刻被移出缓存。
	chunkUnloadMargin = 4
	// defaultChunkUnloadGrace 是区块卸载的默认宽限期：区块连续远离所有
	// 玩家超过该时长才真正卸载。玩家在视距边缘来回移动（幅度小于阈值、
	// 时间小于宽限）时不会触发反复的卸载→重加载→写盘。
	defaultChunkUnloadGrace = 15 * time.Second
	// defaultDimensionIdleGrace 是无玩家维度释放区块前的默认空闲宽限。
	// 全维度切换时立即释放旧维度会显著增加峰值内存；保留短暂宽限即可。
	defaultDimensionIdleGrace = 5 * time.Second
)

// chunkUnloadLoop 周期性卸载远离玩家的区块，直到 ctx 取消。
// 间隔来自 Server.chunkUnloadInterval；<= 0 时禁用。
func (s *Server) chunkUnloadLoop(ctx context.Context) {
	interval := s.chunkUnloadInterval
	if interval <= 0 {
		return
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			if err := s.unloadFarChunks(); err != nil && !errors.Is(err, world.ErrWorldClosed) {
				slog.Error("区块卸载失败", "error", err)
			}
		case <-s.unloadNow:
			// 最后一名玩家退出：立即释放区块资源，不必等下一个扫描周期。
			if err := s.unloadFarChunks(); err != nil && !errors.Is(err, world.ErrWorldClosed) {
				slog.Error("区块卸载失败", "error", err)
			}
		}
	}
}

// unloadFarChunks 卸载距所有已加入玩家都超出 视距+chunkUnloadMargin 的区块
// （按维度分别计算中心点；连续超出 chunkUnloadGrace 宽限期才真正卸载，
// 防止玩家在卸载边界来回移动时反复加载/卸载/写盘）。
// 服务器没有任何已加入玩家时，卸载全部维度的全部区块并驱逐区块帧缓存
// （释放内存；下次进入时按需从磁盘加载或重新生成）。
// 已打开但当前无玩家的维度在空闲超过 dimensionIdleGrace 后同样释放全部
// 区块（玩家切维度/传送后旧维度不会长期占用内存）。
func (s *Server) unloadFarChunks() error {
	s.chunkUnloadMu.Lock()
	defer s.chunkUnloadMu.Unlock()
	players := s.playerSnapshot()
	centers := make(map[world.Dimension][]world.ChunkPos, 3)
	for _, player := range players {
		if !player.isJoined() {
			continue
		}
		x, _, z, _, _ := player.playerPosition()
		dim := player.dimensionID()
		centers[dim] = append(centers[dim], world.ChunkPos{
			X: int(math.Floor(x)) >> 4,
			Z: int(math.Floor(z)) >> 4,
		})
	}
	if len(centers) == 0 {
		// 仍有已注册但尚未完成加入流程的会话（正在登录/接收初始区块）时
		// 不能执行“空闲释放全部区块”：否则空闲卸载会与登录途中的
		// syncChunks 争抢/卸载刚生成的区块，导致登录在空载服务器上反复
		// 重生成而严重变慢（A4 视距采样在真实服务端上复现）。
		if len(players) > 0 {
			s.resetIdleRelease()
			return nil
		}
		// 服务器没有已加入玩家：先立即释放全部区块（含区块帧缓存），
		// 再按空闲持续时间逐级释放运行时缓存、实体和空闲维度。
		// 空闲 tick 不再推进方块实体/活塞动画；在卸载前结算进行中的
		// 活塞动画，避免区块带着 moving_piston 状态落盘后永久卡住。
		s.finishMovingPistons(true)
		err := s.unloadAllChunks()
		s.advanceIdleRelease(time.Now())
		return err
	}
	// 有玩家在线：取消尚未完成的空闲释放进度。
	s.resetIdleRelease()
	var firstErr error
	forcedByDimension := s.forceLoadSnapshot()
	for dim, dimCenters := range centers {
		gameWorld := s.worldFor(dim)
		forced := forcedByDimension[dim]
		unloaded, err := gameWorld.UnloadFarExcept(dimCenters, s.config.ViewDistance+chunkUnloadMargin, s.chunkUnloadGrace, func(pos world.ChunkPos) bool {
			_, ok := forced[pos]
			return ok
		})
		if err != nil {
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		s.releaseChunkCaches(dim, unloaded)
		if len(unloaded) > 0 {
			slog.Debug("chunks unloaded", "dimension", dim, "count", len(unloaded))
		}
	}
	s.releaseIdleDimensions(centers)
	return firstErr
}

// releaseChunkCaches 在区块卸载后丢弃相关运行时缓存：
// 区块帧缓存持有 *world.Chunk 指针，不驱逐会阻止已卸载区块被 GC
// （内存随探索持续增长）；漏斗注册同理需要丢弃（内容已随卸载写盘，
// 重新加载时重新读取）。
func (s *Server) releaseChunkCaches(dim world.Dimension, unloaded []world.ChunkPos) {
	if len(unloaded) == 0 {
		return
	}
	var cachedSet map[[2]int]struct{}
	chunkSet := func() map[[2]int]struct{} {
		if cachedSet == nil {
			cachedSet = unloadedChunkSet(unloaded)
		}
		return cachedSet
	}
	s.dropHoppersInChunks(dim, unloaded)
	s.dropFurnacesInChunksWithSet(dim, unloaded, chunkSet)
	s.dropBrewingsInChunksWithSet(dim, unloaded, chunkSet)
	s.dropCompostersInChunksWithSet(dim, unloaded, chunkSet)
	s.dropBlockTicksInChunksWithSet(dim, unloaded, chunkSet)
	s.dropFarmBlocksInChunks(dim, unloaded)
	s.dropLightningRodsInChunks(dim, unloaded)
	s.evictChunkPackets(dim, unloaded)
	for _, pos := range unloaded {
		// 稀有方块扫描缓存持有 *world.Chunk 指针，不驱逐会阻止已卸载区块被
		// GC（探测地图时内存随探索范围持续增长）。
		s.forgetRareScan(dim, pos)
	}
}

// unloadedChunkSet 把区块位置列表转成 O(1) 查询集合。
func unloadedChunkSet(unloaded []world.ChunkPos) map[[2]int]struct{} {
	keys := make(map[[2]int]struct{}, len(unloaded))
	for _, pos := range unloaded {
		keys[[2]int{pos.X, pos.Z}] = struct{}{}
	}
	return keys
}

// dropFurnacesInChunks 丢弃已卸载区块的熔炉运行时状态。状态在每次变化时
// 已写回方块实体并随脏区块保存；保留缓存会让 tickFurnaces 通过写回路径
// 重新加载区块（与漏斗同理）。仍被玩家打开的容器不丢弃。
func (s *Server) dropFurnacesInChunks(dim world.Dimension, unloaded []world.ChunkPos) {
	s.dropFurnacesInChunksWithSet(dim, unloaded, nil)
}

func (s *Server) dropFurnacesInChunksWithSet(dim world.Dimension, unloaded []world.ChunkPos, chunkSet func() map[[2]int]struct{}) {
	if len(unloaded) == 0 {
		return
	}
	s.furnaceMu.Lock()
	empty := len(s.furnaces) == 0
	s.furnaceMu.Unlock()
	if empty {
		return
	}
	var chunks map[[2]int]struct{}
	single := len(unloaded) == 1
	var sx, sz int
	if single {
		sx, sz = unloaded[0].X, unloaded[0].Z
	} else if chunkSet != nil {
		chunks = chunkSet()
	} else {
		chunks = unloadedChunkSet(unloaded)
	}
	// 先快照打开的容器，避免持有 furnaceMu 时再取 containerMu（锁顺序）。
	var open map[containerKey]struct{}
	s.containerMu.Lock()
	if len(s.containers) > 0 {
		open = make(map[containerKey]struct{}, len(s.containers))
		for key := range s.containers {
			open[key] = struct{}{}
		}
	}
	s.containerMu.Unlock()
	s.furnaceMu.Lock()
	for key := range s.furnaces {
		if key.dim != dim {
			continue
		}
		if single {
			if key.x>>4 != sx || key.z>>4 != sz {
				continue
			}
		} else if _, ok := chunks[[2]int{key.x >> 4, key.z >> 4}]; !ok {
			continue
		}
		if _, opened := open[key]; opened {
			continue
		}
		delete(s.furnaces, key)
	}
	s.furnaceMu.Unlock()
}

// dropBrewingsInChunks 丢弃已卸载区块的酿造台运行时状态（规则同熔炉）。
func (s *Server) dropBrewingsInChunks(dim world.Dimension, unloaded []world.ChunkPos) {
	s.dropBrewingsInChunksWithSet(dim, unloaded, nil)
}

func (s *Server) dropBrewingsInChunksWithSet(dim world.Dimension, unloaded []world.ChunkPos, chunkSet func() map[[2]int]struct{}) {
	if len(unloaded) == 0 {
		return
	}
	s.brewingMu.Lock()
	empty := len(s.brewings) == 0
	s.brewingMu.Unlock()
	if empty {
		return
	}
	var chunks map[[2]int]struct{}
	single := len(unloaded) == 1
	var sx, sz int
	if single {
		sx, sz = unloaded[0].X, unloaded[0].Z
	} else if chunkSet != nil {
		chunks = chunkSet()
	} else {
		chunks = unloadedChunkSet(unloaded)
	}
	var open map[containerKey]struct{}
	s.containerMu.Lock()
	if len(s.containers) > 0 {
		open = make(map[containerKey]struct{}, len(s.containers))
		for key := range s.containers {
			open[key] = struct{}{}
		}
	}
	s.containerMu.Unlock()
	s.brewingMu.Lock()
	for key := range s.brewings {
		if key.dim != dim {
			continue
		}
		if single {
			if key.x>>4 != sx || key.z>>4 != sz {
				continue
			}
		} else if _, ok := chunks[[2]int{key.x >> 4, key.z >> 4}]; !ok {
			continue
		}
		if _, opened := open[key]; opened {
			continue
		}
		delete(s.brewings, key)
	}
	s.brewingMu.Unlock()
}

// dropCompostersInChunks 丢弃已卸载区块的堆肥桶到期表项；堆肥进度保存在
// 方块状态中，兜底扫描会在区块重新加载后重新登记。
func (s *Server) dropCompostersInChunks(dim world.Dimension, unloaded []world.ChunkPos) {
	s.dropCompostersInChunksWithSet(dim, unloaded, nil)
}

func (s *Server) dropCompostersInChunksWithSet(dim world.Dimension, unloaded []world.ChunkPos, chunkSet func() map[[2]int]struct{}) {
	if len(unloaded) == 0 {
		return
	}
	s.composterMu.Lock()
	if len(s.composterDue) == 0 {
		s.composterMu.Unlock()
		return
	}
	var chunks map[[2]int]struct{}
	single := len(unloaded) == 1
	var sx, sz int
	if single {
		sx, sz = unloaded[0].X, unloaded[0].Z
	} else if chunkSet != nil {
		chunks = chunkSet()
	} else {
		chunks = unloadedChunkSet(unloaded)
	}
	for key := range s.composterDue {
		if key.dim != dim {
			continue
		}
		if single {
			if key.x>>4 == sx && key.z>>4 == sz {
				delete(s.composterDue, key)
			}
		} else if _, ok := chunks[[2]int{key.x >> 4, key.z >> 4}]; ok {
			delete(s.composterDue, key)
		}
	}
	s.composterMu.Unlock()
}

// dropBlockTicksInChunks 丢弃已卸载区块的计划刻（红石/流体）。原版计划刻
// 随区块卸载丢弃、不会在重新加载后继续执行；保留它们会让 tickRedstoneOnce
// 通过方块查询重新加载区块。
func (s *Server) dropBlockTicksInChunks(dim world.Dimension, unloaded []world.ChunkPos) {
	s.dropBlockTicksInChunksWithSet(dim, unloaded, nil)
}

func (s *Server) dropBlockTicksInChunksWithSet(dim world.Dimension, unloaded []world.ChunkPos, chunkSet func() map[[2]int]struct{}) {
	if len(unloaded) == 0 {
		return
	}
	s.redstoneMu.Lock()
	redstoneEmpty := len(s.redstoneTicks) == 0 && len(s.torchToggles) == 0
	s.redstoneMu.Unlock()
	s.fluidMu.Lock()
	fluidEmpty := len(s.fluidTicks) == 0
	s.fluidMu.Unlock()
	if redstoneEmpty && fluidEmpty {
		return
	}
	var chunks map[[2]int]struct{}
	single := len(unloaded) == 1
	var sx, sz int
	if single {
		sx, sz = unloaded[0].X, unloaded[0].Z
	} else if chunkSet != nil {
		chunks = chunkSet()
	} else {
		chunks = unloadedChunkSet(unloaded)
	}
	inChunk := func(key containerKey) bool {
		if key.dim != dim {
			return false
		}
		if single {
			return key.x>>4 == sx && key.z>>4 == sz
		}
		_, ok := chunks[[2]int{key.x >> 4, key.z >> 4}]
		return ok
	}
	if !redstoneEmpty {
		s.redstoneMu.Lock()
		for key := range s.redstoneTicks {
			if inChunk(key.containerKey) {
				s.deleteRedstoneTickLocked(key)
			}
		}
		for key := range s.torchToggles {
			if inChunk(key) {
				delete(s.torchToggles, key)
			}
		}
		s.redstoneMu.Unlock()
	}
	if !fluidEmpty {
		s.fluidMu.Lock()
		for key := range s.fluidTicks {
			if inChunk(key.containerKey) {
				delete(s.fluidTicks, key)
				delete(s.fluidOrder, key)
			}
		}
		if len(s.fluidTicks) == 0 {
			clear(s.fluidBuckets)
		}
		s.fluidMu.Unlock()
	}
}

// releaseIdleDimensions 释放"当前没有任何已加入玩家的已打开维度"的
// 全部区块：维度首次变为空闲时只记录时间，空闲超过 dimensionIdleGrace
// 后才真正释放（玩家快速切回维度时无需重建）；宽限 <= 0 时立即释放。
// active 是有玩家维度的中心点集合。
func (s *Server) releaseIdleDimensions(active map[world.Dimension][]world.ChunkPos) {
	s.worldMu.RLock()
	worlds := make(map[world.Dimension]*world.World, len(s.worlds))
	for dim, gameWorld := range s.worlds {
		worlds[dim] = gameWorld
	}
	s.worldMu.RUnlock()

	now := time.Now()
	type releaseTarget struct {
		dim       world.Dimension
		gameWorld *world.World
	}
	var releases []releaseTarget
	s.dimIdleMu.Lock()
	if s.dimIdleSince == nil {
		s.dimIdleSince = make(map[world.Dimension]time.Time, len(worlds))
	}
	for dim, gameWorld := range worlds {
		if _, inUse := active[dim]; inUse {
			delete(s.dimIdleSince, dim)
			continue
		}
		if s.dimensionIdleGrace <= 0 {
			releases = append(releases, releaseTarget{dim: dim, gameWorld: gameWorld})
			delete(s.dimIdleSince, dim)
			continue
		}
		since, tracked := s.dimIdleSince[dim]
		if !tracked {
			// 首次观察到空闲：只记录时间，给玩家快速切回留出宽限。
			s.dimIdleSince[dim] = now
			continue
		}
		if now.Sub(since) < s.dimensionIdleGrace {
			continue
		}
		releases = append(releases, releaseTarget{dim: dim, gameWorld: gameWorld})
		delete(s.dimIdleSince, dim)
	}
	s.dimIdleMu.Unlock()

	for _, target := range releases {
		forced := s.forceLoadSnapshot()[target.dim]
		unloaded, err := target.gameWorld.UnloadAllExcept(func(pos world.ChunkPos) bool {
			_, ok := forced[pos]
			return ok
		})
		if err != nil {
			slog.Error("空闲维度区块释放失败", "dimension", target.dim, "error", err)
			continue
		}
		target.gameWorld.ReleaseCaches()
		s.releaseChunkCaches(target.dim, unloaded)
		if len(unloaded) > 0 {
			slog.Debug("空闲维度区块已释放", "dimension", target.dim, "count", len(unloaded))
		}
	}
	if len(releases) > 0 {
		// 维度切换后把已释放的区块/生成器缓存页归还 OS，避免 RSS 长期
		// 停留在上一个维度的探索峰值。
		debug.FreeOSMemory()
	}
}

// evictChunkPacket 从区块帧缓存移除指定位置（区块卸载时调用）。
func (s *Server) evictChunkPacket(dim world.Dimension, pos world.ChunkPos) {
	key := chunkPacketKey{dim: dim, pos: pos}
	var evicted *protocol.PooledFrame
	s.chunkPackets.mu.Lock()
	if elem, ok := s.chunkPackets.entries[key]; ok {
		s.chunkPackets.order.Remove(elem)
		evicted = elem.Value.(*chunkPacketEntry).pooled
		delete(s.chunkPackets.entries, key)
	}
	s.chunkPackets.mu.Unlock()
	evicted.Release()
}

// evictChunkPackets 批量移除已卸载区块的帧缓存条目：单次持锁移除全部键，
// 锁外统一释放池化帧引用，降低大批量卸载时的锁竞争。
func (s *Server) evictChunkPackets(dim world.Dimension, positions []world.ChunkPos) {
	if len(positions) == 0 {
		return
	}
	var evictedBuf [32]*protocol.PooledFrame
	evicted := evictedBuf[:0]
	s.chunkPackets.mu.Lock()
	if len(s.chunkPackets.entries) > 0 {
		for _, pos := range positions {
			key := chunkPacketKey{dim: dim, pos: pos}
			if elem, ok := s.chunkPackets.entries[key]; ok {
				s.chunkPackets.order.Remove(elem)
				if pf := elem.Value.(*chunkPacketEntry).pooled; pf != nil {
					evicted = append(evicted, pf)
				}
				delete(s.chunkPackets.entries, key)
			}
		}
	}
	s.chunkPackets.mu.Unlock()
	for _, pf := range evicted {
		pf.Release()
	}
}

// unloadAllChunks 卸载所有已打开维度的全部区块并驱逐区块帧缓存；
// 服务器没有玩家时由卸载循环调用（释放内存资源）。
func (s *Server) unloadAllChunks() error {
	// 先让所有正在编码的区块帧失效；空闲期间禁止任何区块帧重新入缓存，
	// 直到新玩家注册（registerPlayer 清除该标志）。
	s.chunkCacheIdle.Store(true)
	s.chunkCacheGeneration.Add(1)
	s.worldMu.Lock()
	worlds := make(map[world.Dimension]*world.World, len(s.worlds))
	for dim, gameWorld := range s.worlds {
		worlds[dim] = gameWorld
	}
	s.worldMu.Unlock()

	var firstErr error
	// 玩家退出时可能仍有在途的视距区块加载。UnloadAll 只清理调用瞬间已存在
	// 的区块，因此在途加载完成后可能重新出现少量区块；这里做有界重试，
	// 避免空闲服务器长期残留这些区块（测试把周期卸载设为 1h 时会暴露）。
	// 加入光照初始化后，视距内区块的加载/光照计算可能比旧实现更久；
	// 给在途生成 1 秒窗口，避免空闲测试/退出后残留少量区块。
	// 先取消排队中的后台预生成：无玩家时继续生成只会把区块重新发布
	// 回内存，与空闲卸载互相拉锯（见 CancelPrefetch）。
	for _, gameWorld := range worlds {
		gameWorld.CancelPrefetch()
	}
	for attempt := 0; attempt < 100; attempt++ {
		remaining := 0
		forcedByDimension := s.forceLoadSnapshot()
		for dim, gameWorld := range worlds {
			forced := forcedByDimension[dim]
			forcedLoaded := 0
			for pos := range forced {
				if gameWorld.ChunkLoaded(pos.X, pos.Z) {
					forcedLoaded++
				}
			}
			unloaded, err := gameWorld.UnloadAllExcept(func(pos world.ChunkPos) bool {
				_, ok := forced[pos]
				return ok
			})
			if err != nil {
				if firstErr == nil {
					firstErr = err
				}
				continue
			}
			s.releaseChunkCaches(dim, unloaded)
			if len(unloaded) > 0 {
				slog.Info("空闲服务器释放区块", "dimension", dim, "count", len(unloaded))
			}
			worldRemaining := gameWorld.ChunkCount() + gameWorld.PendingCount()
			// forcedLoaded 是在卸载前统计的；forceload 区块不会被卸载，
			// 因此剩余的 forced 数不应让空闲释放循环空转 1 秒。
			if worldRemaining > forcedLoaded {
				remaining += worldRemaining - forcedLoaded
			}
			gameWorld.ReleaseCaches()
		}
		if remaining == 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	s.chunkCacheGeneration.Add(1)
	if !s.hasJoinedIdlePlayers() {
		// UnloadAllExcept 只返回本次实际卸载的位置；此前已由其他路径卸载的
		// 区块可能仍留给 LRU 条目。空闲全量卸载没有接收者，因此统一清空
		// entries/order，避免已不可见的帧继续持有 Chunk 指针。inflight 不在这里
		// 删除：等待者仍需要完成信号，编码结束后的 generation/idle 检查会阻止
		// 迟到帧重新入缓存。期间有新玩家加入时保留缓存，避免误清活跃数据。
		s.chunkPackets.mu.Lock()
		oldEntries := s.chunkPackets.entries
		s.chunkPackets.entries = nil
		s.chunkPackets.order = nil
		s.chunkPackets.mu.Unlock()
		for _, elem := range oldEntries {
			elem.Value.(*chunkPacketEntry).pooled.Release()
		}
	}
	// 空闲服务器不再持有区域文件句柄（fd 交给 GC 回收）。
	world.ReleaseRegionHandles()
	return firstErr
}
