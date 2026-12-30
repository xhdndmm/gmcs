//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 延迟光照调度：超大范围红石、爆炸、/fill、/clone 等批量方块修改通过
// World.SetBlockDeferred 把光照变化入队，由 tick 每帧以固定 BFS 预算推进，
// 避免单 tick 同步完成整片区域的光照 BFS。所有完成的 dirty chunk 统一进入
// 去重的重发队列（lightResendQueue），每帧按限额广播 Light Update，超额区块
// 保留至后续 tick 绝不丢弃；若光照编码期间再次变化则回退重发完整 ChunkData。

const (
	// lightUpdatesPerTickBudget 是单帧最多处理的 BFS 单元格数。
	lightUpdatesPerTickBudget = 4096
	// lightDirtyChunksPerTick 是单帧最多广播 Light Update 的 dirty chunk 数。
	lightDirtyChunksPerTick = 64
	// redstoneDeferredLightThreshold 是单次红石网络刷新切换为延迟光照的节点数阈值。
	redstoneDeferredLightThreshold = 64
	// explosionDeferredLightThreshold 是单次爆炸切换为纯延迟分帧光照重发的破坏格数阈值。
	explosionDeferredLightThreshold = 64
)

type lightResendEntry struct {
	dim world.Dimension
	pos world.ChunkPos
}

// enqueueLightResendChunks 把一批 dirty chunk 去重加入延迟重发队列。
func (s *Server) enqueueLightResendChunks(dim world.Dimension, chunks []world.ChunkPos) {
	if s == nil || len(chunks) == 0 {
		return
	}
	s.lightResendMu.Lock()
	if s.lightResendSet == nil {
		s.lightResendSet = make(map[lightResendEntry]struct{}, len(chunks))
	}
	for _, pos := range chunks {
		entry := lightResendEntry{dim: dim, pos: pos}
		if _, exists := s.lightResendSet[entry]; exists {
			continue
		}
		s.lightResendSet[entry] = struct{}{}
		s.lightResendQueue = append(s.lightResendQueue, entry)
	}
	s.lightResendMu.Unlock()
}

// pendingLightResendCount 返回当前滞留在重发队列中的 dirty chunk 数量。
func (s *Server) pendingLightResendCount() int {
	if s == nil {
		return 0
	}
	s.lightResendMu.Lock()
	n := len(s.lightResendQueue)
	s.lightResendMu.Unlock()
	return n
}

// drainLightResendBatch 从重发队列头部取出最多 limit 个区块。
func (s *Server) drainLightResendBatch(limit int) []lightResendEntry {
	if s == nil || limit <= 0 {
		return nil
	}
	s.lightResendMu.Lock()
	defer s.lightResendMu.Unlock()
	if len(s.lightResendQueue) == 0 {
		return nil
	}
	n := len(s.lightResendQueue)
	if n > limit {
		n = limit
	}
	batch := make([]lightResendEntry, n)
	copy(batch, s.lightResendQueue[:n])
	for _, entry := range batch {
		delete(s.lightResendSet, entry)
	}
	rem := copy(s.lightResendQueue, s.lightResendQueue[n:])
	s.lightResendQueue = s.lightResendQueue[:rem]
	return batch
}

// tickDeferredLight 推进所有已加载维度的延迟光照队列，并按限额广播 dirty
// chunk 的 Light Update（超额部分留在队列中由后续 tick 续发）。返回本帧
// 实际广播的区块数（供测试/诊断）。
func (s *Server) tickDeferredLight(players []*session) int {
	if s == nil {
		return 0
	}
	s.worldMu.RLock()
	worlds := make([]struct {
		dim   world.Dimension
		world *world.World
	}, 0, len(s.worlds))
	for dim, gameWorld := range s.worlds {
		if gameWorld != nil {
			worlds = append(worlds, struct {
				dim   world.Dimension
				world *world.World
			}{dim: dim, world: gameWorld})
		}
	}
	s.worldMu.RUnlock()

	budget := lightUpdatesPerTickBudget
	for _, entry := range worlds {
		if budget <= 0 {
			break
		}
		if dirty := entry.world.ProcessLightUpdates(budget); len(dirty) > 0 {
			s.enqueueLightResendChunks(entry.dim, dirty)
		}
		budget /= 2
	}

	batch := s.drainLightResendBatch(lightDirtyChunksPerTick)
	for _, item := range batch {
		s.broadcastLightUpdatesAroundTo(players, item.dim, item.pos.X<<4, item.pos.Z<<4)
		s.resendLightDirtyChunk(players, item.dim, item.pos)
	}
	return len(batch)
}

// resendLightDirtyChunk 是区块重发策略的一部分：若某个 dirty chunk 仍未被
// Light Update 覆盖（例如客户端已持有该区块但光照 revision 在编码前再次
// 变化），向已发送该区块的附近玩家重发完整 ChunkData，保证客户端光照最终
// 一致。正常情况下 Light Update 足够，不重发完整区块。
func (s *Server) resendLightDirtyChunk(players []*session, dim world.Dimension, pos world.ChunkPos) {
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return
	}
	chunk, err := gameWorld.Chunk(pos.X, pos.Z)
	if err != nil || chunk == nil {
		return
	}
	if !chunk.HasPendingLight() {
		return
	}
	pf := s.chunkPacketPooled(dim, pos, chunk)
	if pf == nil || len(pf.Bytes()) == 0 {
		pf.Release()
		return
	}
	defer pf.Release()
	centerX := float64(pos.X<<4) + 8
	centerZ := float64(pos.Z<<4) + 8
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if math.Hypot(px-centerX, pz-centerZ) > mobMoveBroadcastRange {
			continue
		}
		if !player.chunkSent(pos) {
			continue
		}
		player.tryWritePooled(pf.Retain())
	}
}
