//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 流浪商人生成/消失生命周期（原版 WanderingTrader 的服务端近似）：
//   - 服务器最多跟踪一个由本生成器生成的流浪商人；没有活跃商人时，
//     24000 tick 基础冷却加 0–12000 tick 随机抖动到期后，在随机已加入
//     玩家 24–48 格内寻找安全地面生成一只；
//   - 活跃商人存活 48000 tick，或与同维度所有已加入玩家的水平距离都超过
//     128 格时移除；移除前关闭玩家打开的交易窗口（复用 closeContainer →
//     closeMerchant），避免输入槽物品随实体消失；
//   - 和平难度或 mobsEnabled=false 时不生成新商人；附近 48 格内已有流浪
//     商人（例如 /summon 生成的）时同样跳过，避免重复；
//   - 生成器状态（冷却、活跃实体 ID、生成时刻）只保存在内存中，服务器
//     重启后重新开始冷却，不随存档持久化。生成的商人实体本身仍按普通
//     实体存档规则保存，但重启后不再受本生命周期计时约束（已知限制）。
const (
	wanderingTraderSpawnCooldownTicks = 24000
	wanderingTraderSpawnJitterTicks   = 12000
	wanderingTraderSpawnRetryTicks    = 1200
	wanderingTraderLifetimeTicks      = 48000
	wanderingTraderSpawnMinDistance   = 24.0
	// wanderingTraderSpawnDistanceRange 与 MinDistance 一起给出 24–48 格的
	// 生成距离；wanderingTraderSpawnDistanceMilli 是同一范围的百分之一格
	// 单位，用于从随机数取整后还原为浮点距离。
	wanderingTraderSpawnDistanceRange = 24.0
	wanderingTraderSpawnDistanceMilli = 2400
	wanderingTraderNearbyRange        = 48.0
	wanderingTraderDespawnRange       = 128.0
	wanderingTraderSpawnAttempts      = 8
)

// wanderingTraderSpawner 是服务器级流浪商人生成器的内存状态；只在 tick
// goroutine 中读写（测试直接调用 tickWanderingTrader 驱动）。
type wanderingTraderSpawner struct {
	started       bool
	nextSpawnTick int64
	activeID      int32
	activeUUID    string
	activeSince   int64
}

// wanderingTraderCooldown 返回下一次生成前的基础冷却加随机抖动。
func (s *Server) wanderingTraderCooldown() int64 {
	return wanderingTraderSpawnCooldownTicks +
		int64(s.nextRandom()%uint64(wanderingTraderSpawnJitterTicks))
}

// tickWanderingTrader 推进流浪商人的生成与消失。没有活跃商人时只检查
// 冷却与生成门槛；有活跃商人时检查寿命与离玩家距离。
func (s *Server) tickWanderingTrader(players []*session) {
	if s == nil {
		return
	}
	if !s.mobsEnabled || !s.rules.spawnWanderingTradersEnabled() {
		return
	}
	now := s.worldAge.Load()
	state := &s.wanderingTrader
	if !state.started {
		// 首次 tick 只安排冷却，避免服务器一启动就生成商人。
		state.started = true
		state.nextSpawnTick = now + s.wanderingTraderCooldown()
		return
	}
	if state.activeID == 0 && state.activeUUID != "" {
		state.activeID = s.findMobIDByHexUUID(state.activeUUID, mobWanderingTrader)
		if state.activeID == 0 {
			state.activeUUID = ""
			state.activeSince = 0
		}
	}
	if state.activeID != 0 {
		if !s.wanderingTraderDespawnDue(state, players) {
			return
		}
		s.despawnWanderingTrader(state.activeID, players)
		state.activeID = 0
		state.activeUUID = ""
		state.activeSince = 0
		state.nextSpawnTick = now + s.wanderingTraderCooldown()
		return
	}
	if now < state.nextSpawnTick {
		return
	}
	if s.peaceful() || s.wanderingTraderNearby(players) {
		// 门槛不满足时短间隔重试；冷却本身已经消耗，不能每 tick 重试。
		state.nextSpawnTick = now + wanderingTraderSpawnRetryTicks
		return
	}
	if id := s.spawnWanderingTraderNearPlayer(players); id != 0 {
		state.activeID = id
		state.activeUUID = s.mobHexUUID(id)
		state.activeSince = now
		return
	}
	// 没有找到安全地面（或世界不可用）：稍后重试，避免每 tick 生成。
	state.nextSpawnTick = now + wanderingTraderSpawnRetryTicks
}

// wanderingTraderDespawnDue 报告活跃商人是否应被移除：寿命到期、实体已被
// 其他路径移除/死亡，或同维度所有已加入玩家都超过 128 格。
func (s *Server) wanderingTraderDespawnDue(state *wanderingTraderSpawner, players []*session) bool {
	if s == nil || state == nil {
		return true
	}
	if s.worldAge.Load()-state.activeSince >= wanderingTraderLifetimeTicks {
		return true
	}
	s.entityMu.Lock()
	m := s.mobs[state.activeID]
	if m == nil || m.Dead || m.Kind != mobWanderingTrader {
		s.entityMu.Unlock()
		return true
	}
	dim, x, z := m.Dim, m.X, m.Z
	s.entityMu.Unlock()
	nearestSq := math.Inf(1)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx, dz := px-x, pz-z
		if distSq := dx*dx + dz*dz; distSq < nearestSq {
			nearestSq = distSq
		}
	}
	// 没有同维度玩家时不按距离移除（实体模拟本身也依赖玩家所在区块）。
	const maxDistSq = wanderingTraderDespawnRange * wanderingTraderDespawnRange
	return !math.IsInf(nearestSq, 1) && nearestSq > maxDistSq
}

// wanderingTraderNearby 报告是否有流浪商人已经靠近任一已加入玩家。
func (s *Server) wanderingTraderNearby(players []*session) bool {
	if s == nil || len(players) == 0 {
		return false
	}
	const nearbySq = wanderingTraderNearbyRange * wanderingTraderNearbyRange
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, m := range s.mobs {
		if m == nil || m.Kind != mobWanderingTrader || m.Dead {
			continue
		}
		for _, player := range players {
			if player == nil || !player.isJoined() || player.dimensionID() != m.Dim {
				continue
			}
			px, _, pz, _, _ := player.playerPosition()
			dx, dz := px-m.X, pz-m.Z
			if dx*dx+dz*dz <= nearbySq {
				return true
			}
		}
	}
	return false
}

// spawnWanderingTraderNearPlayer 在随机已加入玩家附近寻找安全地面并生成
// 一只流浪商人，返回实体 ID；没有玩家或找不到地面时返回 0。
func (s *Server) spawnWanderingTraderNearPlayer(players []*session) int32 {
	if s == nil {
		return 0
	}
	joinedCount := 0
	for _, player := range players {
		if player != nil && player.isJoined() {
			joinedCount++
		}
	}
	if joinedCount == 0 {
		return 0
	}
	pick := int(s.nextRandom() % uint64(joinedCount))
	var player *session
	for _, candidate := range players {
		if candidate == nil || !candidate.isJoined() {
			continue
		}
		if pick == 0 {
			player = candidate
			break
		}
		pick--
	}
	if player == nil {
		return 0
	}
	dim := player.dimensionID()
	px, _, pz, _, _ := player.playerPosition()
	w := s.worldFor(dim)
	if w == nil {
		return 0
	}
	for attempt := 0; attempt < wanderingTraderSpawnAttempts; attempt++ {
		angle := float64(s.nextRandom()%6283185) / 1000000
		distance := wanderingTraderSpawnMinDistance +
			float64(s.nextRandom()%uint64(wanderingTraderSpawnDistanceMilli))/100
		blockX := int(math.Floor(px + math.Cos(angle)*distance))
		blockZ := int(math.Floor(pz + math.Sin(angle)*distance))
		if !s.insideBorder(float64(blockX)+0.5, float64(blockZ)+0.5) {
			continue
		}
		if s.patrolAreaBlocked(dim, float64(blockX)+0.5, float64(blockZ)+0.5) {
			continue
		}
		column, ok := w.ColumnAtLoaded(blockX, blockZ)
		if !ok || !column.HasSolid || isWaterState(column.TopState) ||
			isLavaState(column.TopState) || column.TopState == world.MagmaBlock {
			continue
		}
		// 与原版自然生成相同：地面顶面上方一格作为脚部位置。PersistenceRequired
		// 让 tickMobs 的反弃用逻辑不抢先移除商人，生命周期完全由本生成器负责。
		m := s.addMobSpawnConfigured(dim, mobWanderingTrader,
			float64(blockX)+0.5, float64(column.SolidY+1), float64(blockZ)+0.5,
			0, false, func(m *mob) { m.PersistenceRequired = true })
		if m == nil {
			return 0
		}
		return m.ID
	}
	return 0
}

// despawnWanderingTrader 关闭该商人打开的交易窗口并移除实体，广播 Destroy。
func (s *Server) despawnWanderingTrader(id int32, players []*session) {
	if s == nil {
		return
	}
	s.entityMu.Lock()
	m := s.mobs[id]
	if m == nil || m.Dead || m.Kind != mobWanderingTrader {
		s.entityMu.Unlock()
		return
	}
	delete(s.mobs, id)
	s.entityMu.Unlock()
	// 实体已从 s.mobs 删除后 closeMerchant 不会写回报价，但仍会把输入槽
	// 物品退回玩家背包并发送关闭窗口包。
	s.closeWanderingTraderWindows(id, players)
	r1806DestroyID := [1]int32{id}
	s.broadcastPacket(protocol.EncodeEntityDestroy(r1806DestroyID[:]))
}

// closeWanderingTraderWindows 关闭该商人当前打开的交易窗口。复用
// closeContainer 的 closeMerchant 分支，保证输入槽物品退回玩家背包。
func (s *Server) closeWanderingTraderWindows(id int32, players []*session) {
	if s == nil {
		return
	}
	for _, player := range players {
		if player == nil {
			continue
		}
		container := player.connContainer()
		if container == nil || container.merchant == nil {
			continue
		}
		if mobID, _, _, _, _ := container.merchant.target(); mobID != id {
			continue
		}
		s.closeContainer(player, true)
	}
}

// mobHexUUID 返回指定生物 ID 的 32 位十六进制 UUID（不存在时返回空串）。
func (s *Server) mobHexUUID(id int32) string {
	if s == nil {
		return ""
	}
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	m := s.mobs[id]
	if m == nil || m.Dead {
		return ""
	}
	return hex.EncodeToString(m.UUID[:])
}

// findMobIDByHexUUID 按十六进制 UUID 查找已加载且未死亡的指定类型生物。
func (s *Server) findMobIDByHexUUID(hexUUID string, kind mobKind) int32 {
	if s == nil || len(hexUUID) != 32 {
		return 0
	}
	var srcBuf [32]byte
	copy(srcBuf[:], hexUUID)
	var target [16]byte
	if _, err := hex.Decode(target[:], srcBuf[:]); err != nil {
		return 0
	}
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for id, m := range s.mobs {
		if m != nil && !m.Dead && m.Kind == kind && m.UUID == target {
			return id
		}
	}
	return 0
}
