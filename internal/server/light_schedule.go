//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 延迟光照调度：爆炸、/fill、/clone 等批量方块修改通过 World.SetBlockDeferred
// 把光照变化入队，由 tick 每帧以固定 BFS 预算推进，避免单 tick 同步完成
// 整片区域的光照 BFS。每个完成的 dirty chunk 会向附近玩家补发 Light Update，
// 并在必要时重发完整 ChunkData（区块重发策略：Light Update 未覆盖的 section
// 或客户端尚未发送区块时不丢弃，等区块发送路径按新 revision 重新编码）。

const (
	// lightUpdatesPerTickBudget 是单帧最多处理的 BFS 单元格数。取值参考原版
	// LightEngine 每 tick 的更新队列上限，既保证大爆炸在数帧内收敛，又
	// 不会让单个高负载帧被整个光照传播占满。
	lightUpdatesPerTickBudget = 4096
	// lightDirtyChunksPerTick 是单帧最多广播 Light Update 的 dirty chunk 数，
	// 避免一次大范围修改在同帧构造/压缩过多网络包。
	lightDirtyChunksPerTick = 64
)

// tickDeferredLight 推进所有已加载维度的延迟光照队列，并按限额广播 dirty
// chunk 的 Light Update。返回本帧完成的区块数（供测试/诊断）。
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
	processed := 0
	budget := lightUpdatesPerTickBudget
	for _, entry := range worlds {
		if budget <= 0 {
			break
		}
		dirty := entry.world.ProcessLightUpdates(budget)
		// 预算按本帧总量分摊：ProcessLightUpdates 最多消耗预算，但 API 不返回
		// 消耗量，保守按每个 dirty chunk 计数继续分配剩余帧预算。
		if len(dirty) > 0 {
			processed += len(dirty)
			if len(dirty) > lightDirtyChunksPerTick {
				dirty = dirty[:lightDirtyChunksPerTick]
			}
			for _, pos := range dirty {
				s.broadcastLightUpdatesAroundTo(players, entry.dim, pos.X<<4, pos.Z<<4)
				s.resendLightDirtyChunk(players, entry.dim, pos)
			}
		}
		// 大范围修改可能在单帧内完成多个 chunk，但 BFS 预算由 World 控制；
		// 这里留出下一帧空间，避免所有维度在同一帧同时执行到上限。
		budget /= 2
	}
	return processed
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
	// Light Update 已经消费了 dirty section；如果仍有待发送 section，
	// 说明编码期间又发生光照变化，直接补发完整区块更稳妥。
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
