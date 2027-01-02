//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// tickLeashes 推进牵引绳：解析持有者、同步链接，并在超过有效长度时把
// 生物拉向持有者。持有者可以是玩家，也可以是玩家用拴绳右键栅栏生成的
// 绳结（原版 LeashFenceKnotEntity，实体类型 minecraft:leash_knot）。
//
// 栅栏绳结的实现边界：
//   - 右键栅栏时只把 7 格内、已拴在该玩家身上的生物改系到绳结（对照原版
//     LeadItem.bindPlayerMobs 的 AABB ±7），不消耗手中拴绳；
//   - 原版同一栅栏可挂多条牵引绳，这里用一个绳结实体的 Leashed 集合保存
//     多个生物，并向附近玩家下发 Add Entity 与 Set Entity Link；
//   - 生物被解开或死亡后，集合为空时绳结自毁；栅栏被破坏时由
//     updateLeashKnotAt 标记，下一 Tick 清理并返还每条被解开的拴绳。
//   - 绳结是运行时状态（agents.json/区块存档均不保存），服务器重启后
//     原先系在栅栏上的生物会保留未知持有者 UUID，需要重新操作；这是当前
//     未持久化的已知限制。玩家离线牵引仍按原有 UUID 语义保留。
//
// 与原版的近似：绑定范围用 7 格，系在栅栏上的生物按 wiki 的“约 5 格”
// 拉回（原版实体移动的精确拉扯速度未逐项对拍）；绳结坐标取栅栏方块中心
// 上方 0.5 格。

const (
	// leashKnotBindRange 是右键栅栏时搜索已拴生物的水平/垂直半径。
	leashKnotBindRange = 7.0
	// leashKnotMaxDistance 是系在栅栏上的生物被拉回的距离（wiki：约 5 格）。
	leashKnotMaxDistance = 5.0
	// leashKnotMoveStep 是每次拉回的最大步长（与玩家牵引的 0.5 格一致）。
	leashKnotMoveStep = 0.5
)

// leashKnot 是一个栅栏绳结的运行时状态。字段由 leashKnotTable.mu 保护。
type leashKnot struct {
	ID      int32
	UUID    [16]byte
	Dim     world.Dimension
	Pos     [3]int
	X, Y, Z float64
	// Broken 由方块更新标记；实际清理在下一 Tick 的 tickLeashes 中完成，
	// 避免在世界更新路径里再取实体锁。
	Broken bool
	// Leashed 是本 Tick 仍系在该绳结上的活生物 ID；每 Tick 重建。
	Leashed map[int32]struct{}
	// Seen 是已收到该绳结 Add Entity 的玩家，用于补发给新进入范围的玩家。
	Seen map[*session]struct{}
}

// leashKnotTable 是一台服务器上的全部绳结，按方块位置索引。
type leashKnotTable struct {
	mu    sync.Mutex
	knots map[containerKey]*leashKnot
}

// leashKnotTableFor 返回（必要时创建）服务器的绳结表，生命周期绑定于 Server 实例。
func leashKnotTableFor(s *Server) *leashKnotTable {
	if s == nil {
		return &leashKnotTable{knots: make(map[containerKey]*leashKnot)}
	}
	if existing := s.leashKnots.Load(); existing != nil {
		return existing
	}
	table := &leashKnotTable{knots: make(map[containerKey]*leashKnot)}
	if s.leashKnots.CompareAndSwap(nil, table) {
		return table
	}
	return s.leashKnots.Load()
}

// leashKnotTableIfExists 返回服务器已有的绳结表；没有绳结时不分配表。
func leashKnotTableIfExists(s *Server) *leashKnotTable {
	if s == nil {
		return nil
	}
	return s.leashKnots.Load()
}

// clearLeashKnots 释放服务器实例关联的绳结表，便于服务器停止后回收内存。
func (s *Server) clearLeashKnots() {
	if s == nil {
		return
	}
	s.leashKnots.Store(nil)
}

// leashKnotEntityTypeID 解析 minecraft:leash_knot 的实体类型 ID。
var leashKnotEntityTypeID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:entity_type", "minecraft:leash_knot")
	return id
})

// leashItemID 解析 minecraft:lead 的物品 ID（返还牵引绳用）。
var leashItemID = sync.OnceValue(func() int32 {
	id, _ := registry.ItemID("minecraft:lead")
	return id
})

const r1609RadToDeg = 180.0 / math.Pi

var r1609ZeroUUID [16]byte

// tryUseLeashOnFence 处理拴绳右键栅栏：把玩家已拴住的生物系到该栅栏的
// 绳结上（原版 LeadItem.useOn → bindPlayerMobs）。没有可系生物时不创建
// 绳结；无论是否创建，都消费这次方块交互（原版返回 SUCCESS，不消耗物品）。
func (s *Server) tryUseLeashOnFence(player *session, w *world.World, dim world.Dimension,
	use protocol.UseItemOn, state uint16) bool {
	if player == nil || w == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) ||
		player.dimensionID() != dim {
		return false
	}
	leadID := leashItemID()
	if leadID == 0 || player.inventory.Get(player.selectedHotbarSlot()).ItemID != leadID {
		return false
	}
	name, ok := s.blockNameOf(state)
	if !ok || !registry.IsFenceName(name) {
		return false
	}
	centerX := float64(use.X) + 0.5
	centerY := float64(use.Y) + 0.5
	centerZ := float64(use.Z) + 0.5

	s.entityMu.Lock()
	var targetsBuf [8]*mob
	targets := targetsBuf[:0]
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim || m.LeashHolder != player.uuid {
			continue
		}
		if math.Abs(m.X-centerX) > leashKnotBindRange ||
			math.Abs(m.Y-centerY) > leashKnotBindRange ||
			math.Abs(m.Z-centerZ) > leashKnotBindRange {
			continue
		}
		targets = append(targets, m)
	}
	if len(targets) == 0 {
		s.entityMu.Unlock()
		// 原版 LeadItem.useOn 对栅栏总是返回 SUCCESS；没有可系生物时
		// 只消费交互，不生成空绳结。
		return true
	}
	typeID := leashKnotEntityTypeID()
	if typeID == 0 {
		s.entityMu.Unlock()
		return false
	}
	table := leashKnotTableFor(s)
	table.mu.Lock()
	key := containerKey{dim: dim, x: use.X, y: use.Y, z: use.Z}
	knot := table.knots[key]
	if knot == nil {
		knot = &leashKnot{
			ID:      s.entityIDs.Add(1),
			UUID:    newEntityUUID(),
			Dim:     dim,
			Pos:     [3]int{use.X, use.Y, use.Z},
			X:       centerX,
			Y:       centerY,
			Z:       centerZ,
			Leashed: make(map[int32]struct{}),
			Seen:    make(map[*session]struct{}),
		}
		table.knots[key] = knot
	}
	knot.Broken = false
	if knot.Leashed == nil {
		knot.Leashed = make(map[int32]struct{})
	}
	for _, m := range targets {
		m.LeashHolder = knot.UUID
		m.LeashHolderID = knot.ID
		knot.Leashed[m.ID] = struct{}{}
	}
	table.mu.Unlock()
	s.entityMu.Unlock()

	// 绳结实体必须先于牵引链接下发；对已经跟踪该绳结的玩家，Set Entity Link
	// 可在下一步直接发送。
	s.sendLeashKnotToNearby(knot, nil)
	players := s.playerSnapshot()
	for _, m := range targets {
		s.broadcastToNearby(dim,
			protocol.EncodeSetEntityLink(m.ID, knot.ID), knot.X, knot.Z, players)
	}
	return true
}

// tickLeashes 推进全部牵引绳。调用方是服务器 Tick 单线程。
func (s *Server) tickLeashes(players []*session) {
	table := leashKnotTableIfExists(s)
	// 单锁热路径：没有绳结、也没有牵引中的生物时直接返回（0 分配）。
	s.entityMu.Lock()
	hasKnots := false
	if table != nil {
		table.mu.Lock()
		hasKnots = len(table.knots) > 0
		if !hasKnots {
			table.mu.Unlock()
		}
	}
	hasLeash := hasKnots
	if !hasLeash {
		for _, m := range s.mobs {
			if m != nil && !m.Dead && m.LeashHolder != r1609ZeroUUID {
				hasLeash = true
				break
			}
		}
	}
	if !hasLeash {
		s.entityMu.Unlock()
		return
	}

	var byUUID map[[16]byte]*session
	if len(players) > 8 {
		byUUID = make(map[[16]byte]*session, len(players))
		for _, player := range players {
			if player != nil && player.isJoined() {
				byUUID[player.uuid] = player
			}
		}
	}
	findPlayer := func(uuid [16]byte) *session {
		if len(players) == 0 {
			return nil
		}
		if byUUID != nil {
			return byUUID[uuid]
		}
		for _, player := range players {
			if player != nil && player.isJoined() && player.uuid == uuid {
				return player
			}
		}
		return nil
	}

	var (
		knotsBuf   [8]*leashKnot
		knots      = knotsBuf[:0]
		knotByUUID map[[16]byte]*leashKnot
	)
	if hasKnots {
		if len(table.knots) > 8 {
			knotByUUID = make(map[[16]byte]*leashKnot, len(table.knots))
		}
		// 锁顺序固定为 entityMu → 绳结表。
		for _, knot := range table.knots {
			if knot.Leashed == nil {
				knot.Leashed = make(map[int32]struct{})
			} else {
				clear(knot.Leashed)
			}
			knots = append(knots, knot)
			if knotByUUID != nil {
				knotByUUID[knot.UUID] = knot
			}
		}
	}
	findKnot := func(uuid [16]byte) *leashKnot {
		if len(knots) == 0 {
			return nil
		}
		if knotByUUID != nil {
			return knotByUUID[uuid]
		}
		for _, knot := range knots {
			if knot.UUID == uuid {
				return knot
			}
		}
		return nil
	}

	// mobByUUID 仅在出现非玩家/非绳结牵引者时才惰性构建。
	var mobByUUID map[[16]byte]*mob
	mobByUUIDBuilt := false
	nowTick := s.worldAge.Load()
	var (
		movesBuf   [8]pendingMove
		moves      = movesBuf[:0]
		linksBuf   [8]pendingPacket
		links      = linksBuf[:0]
		dropsBuf   [4]leashDrop
		leashDrops = dropsBuf[:0]
	)
	const maxKnotDistSq = leashKnotMaxDistance * leashKnotMaxDistance
	const playerSlackDistSq = 6.0 * 6.0
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.LeashHolder == r1609ZeroUUID {
			continue
		}
		if holder := findPlayer(m.LeashHolder); holder != nil {
			if holder.isDead() || holder.dimensionID() != m.Dim || holder.gameModeID() == uint8(config.GameModeSpectator) {
				m.LeashHolder = r1609ZeroUUID
				m.LeashHolderID = 0
				links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, 0), x: m.X, z: m.Z})
				leashDrops = append(leashDrops, leashDrop{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
				continue
			}
			if m.LeashHolderID != holder.entityID {
				m.LeashHolderID = holder.entityID
				links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, holder.entityID), x: m.X, z: m.Z})
			}
			px, py, pz, _, _ := holder.playerPosition()
			dx, dz := px-m.X, pz-m.Z
			distSq := dx*dx + dz*dz
			if distSq <= playerSlackDistSq || distSq < 1e-12 {
				continue
			}
			distance := math.Sqrt(distSq)
			step := math.Min(distance-6, leashKnotMoveStep)
			m.X += dx / distance * step
			m.Z += dz / distance * step
			m.Y += (py + 1 - m.Y) * 0.2
			m.Yaw = float32(math.Atan2(-dx, dz) * r1609RadToDeg)
			moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
			continue
		}
		if !mobByUUIDBuilt {
			mobByUUIDBuilt = true
			mobByUUID = make(map[[16]byte]*mob, len(s.mobs))
			for _, candidate := range s.mobs {
				if candidate != nil {
					mobByUUID[candidate.UUID] = candidate
				}
			}
		}
		if holderMob := mobByUUID[m.LeashHolder]; holderMob != nil {
			if holderMob.Dead || holderMob.Dim != m.Dim {
				m.LeashHolder = r1609ZeroUUID
				m.LeashHolderID = 0
				links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, 0), x: m.X, z: m.Z})
				leashDrops = append(leashDrops, leashDrop{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
				continue
			}
			dx, dz := holderMob.X-m.X, holderMob.Z-m.Z
			distSq := dx*dx + dz*dz
			if distSq > 100 && nowTick > m.LeashAttachTick {
				m.LeashHolder = r1609ZeroUUID
				m.LeashHolderID = 0
				links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, 0), x: m.X, z: m.Z})
				leashDrops = append(leashDrops, leashDrop{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
				continue
			}
			if distSq > playerSlackDistSq && distSq >= 1e-12 {
				distance := math.Sqrt(distSq)
				step := math.Min(distance-6, leashKnotMoveStep)
				m.X += dx / distance * step
				m.Z += dz / distance * step
				m.Yaw = float32(math.Atan2(-dx, dz) * r1609RadToDeg)
				moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
			}
			continue
		}
		knot := findKnot(m.LeashHolder)
		if knot == nil {
			// 玩家离线时保留 UUID（重连后继续牵引）；本 Tick 新建的绳结
			// 也可能尚未进入快照，下一 Tick 再解析。
			continue
		}
		if knot.Broken || knot.Dim != m.Dim {
			m.LeashHolder = r1609ZeroUUID
			m.LeashHolderID = 0
			links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, 0), x: m.X, z: m.Z})
			leashDrops = append(leashDrops, leashDrop{dim: m.Dim, x: m.X, y: m.Y, z: m.Z})
			continue
		}
		knot.Leashed[m.ID] = struct{}{}
		if m.LeashHolderID != knot.ID {
			m.LeashHolderID = knot.ID
			links = append(links, pendingPacket{dim: m.Dim, packet: protocol.EncodeSetEntityLink(m.ID, knot.ID), x: m.X, z: m.Z})
		}
		dx, dz := knot.X-m.X, knot.Z-m.Z
		distSq := dx*dx + dz*dz
		if distSq <= maxKnotDistSq || distSq < 1e-12 {
			continue
		}
		distance := math.Sqrt(distSq)
		step := math.Min(distance-leashKnotMaxDistance, leashKnotMoveStep)
		m.X += dx / distance * step
		m.Z += dz / distance * step
		m.Y += (knot.Y - m.Y) * 0.2
		m.Yaw = float32(math.Atan2(-dx, dz) * r1609RadToDeg)
		moves = append(moves, pendingMove{id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch})
	}

	// 没有活生物或栅栏已破坏的绳结在本 Tick 删除。删除时 mob 的持有者
	// 已在上面清空并排队返还拴绳。
	var removedBuf [4]*leashKnot
	removed := removedBuf[:0]
	if hasKnots {
		for _, knot := range knots {
			if !knot.Broken && len(knot.Leashed) > 0 {
				continue
			}
			key := containerKey{dim: knot.Dim, x: knot.Pos[0], y: knot.Pos[1], z: knot.Pos[2]}
			if table.knots[key] == knot {
				delete(table.knots, key)
				removed = append(removed, knot)
			}
		}
		table.mu.Unlock()
	}
	s.entityMu.Unlock()

	if len(links) == 0 && len(moves) == 0 && len(leashDrops) == 0 && len(knots) == 0 && len(removed) == 0 {
		return
	}
	playersSnapshot := players
	if playersSnapshot == nil {
		playersSnapshot = s.playerSnapshot()
	}
	for _, link := range links {
		s.broadcastToNearby(link.dim, link.packet, link.x, link.z, playersSnapshot)
	}
	for _, move := range moves {
		s.broadcastToNearby(move.dim,
			protocol.EncodeEntityPositionSync(move.id, move.x, move.y, move.z, 0, 0, 0, move.yaw, move.pitch, true),
			move.x, move.z, playersSnapshot)
	}
	if len(leashDrops) > 0 {
		if leadID := leashItemID(); leadID != 0 {
			for _, drop := range leashDrops {
				s.spawnItem(drop.dim, item.Stack{ItemID: leadID, Count: 1},
					drop.x, drop.y, drop.z, 0, 0.1, 0, itemPickupDelayPlayer)
			}
		}
	}
	if len(removed) == 0 {
		for _, knot := range knots {
			s.sendLeashKnotToNearby(knot, playersSnapshot)
		}
		return
	}
	if len(removed) == 1 {
		rem := removed[0]
		s.destroyLeashKnot(rem)
		for _, knot := range knots {
			if knot != rem {
				s.sendLeashKnotToNearby(knot, playersSnapshot)
			}
		}
		return
	}
	removedSet := make(map[*leashKnot]bool, len(removed))
	for _, knot := range removed {
		removedSet[knot] = true
		s.destroyLeashKnot(knot)
	}
	for _, knot := range knots {
		if !removedSet[knot] {
			s.sendLeashKnotToNearby(knot, playersSnapshot)
		}
	}
}

// leashDrop 是待生成的拴绳返还物。
type leashDrop struct {
	dim     world.Dimension
	x, y, z float64
}

// sendLeashKnotToNearby 向新进入 64 格范围的玩家补发绳结 Add Entity 与
// 已系生物的 Set Entity Link；已收到过的玩家不会重复收到 Add Entity。
func (s *Server) sendLeashKnotToNearby(knot *leashKnot, players []*session) {
	if knot == nil {
		return
	}
	typeID := leashKnotEntityTypeID()
	if typeID == 0 {
		return
	}
	table := leashKnotTableIfExists(s)
	if table == nil {
		return
	}
	if players == nil {
		players = s.playerSnapshot()
	}
	var (
		targetsBuf [8]*session
		targets    = targetsBuf[:0]
		removedBuf [4]*session
		removed    = removedBuf[:0]
		mobsBuf    [8]int32
		mobs       []int32
		mobsBuilt  bool
	)

	table.mu.Lock()
	if knot.Broken {
		table.mu.Unlock()
		return
	}
	if knot.Seen == nil {
		knot.Seen = make(map[*session]struct{})
	}
	for seen := range knot.Seen {
		if seen == nil || !seen.isJoined() || seen.dimensionID() != knot.Dim ||
			!leashKnotWithin(seen, knot, entityTrackingRemoveRange) {
			delete(knot.Seen, seen)
			if seen != nil {
				removed = append(removed, seen)
			}
		}
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != knot.Dim ||
			!leashKnotWithin(player, knot, entityTrackingRange) {
			continue
		}
		if _, ok := knot.Seen[player]; ok {
			continue
		}
		knot.Seen[player] = struct{}{}
		if !mobsBuilt && len(knot.Leashed) > 0 {
			mobsBuilt = true
			if len(knot.Leashed) <= len(mobsBuf) {
				mobs = mobsBuf[:0]
			} else {
				mobs = make([]int32, 0, len(knot.Leashed))
			}
			for id := range knot.Leashed {
				mobs = append(mobs, id)
			}
		}
		targets = append(targets, player)
	}
	table.mu.Unlock()

	if len(removed) > 0 {
		var idBuf [1]int32
		idBuf[0] = knot.ID
		destroy := protocol.EncodeEntityDestroy(idBuf[:])
		for _, player := range removed {
			player.tryWrite(destroy)
		}
	}
	if len(targets) == 0 {
		return
	}
	add := protocol.EncodeAddEntity(knot.ID, knot.UUID, typeID,
		knot.X, knot.Y, knot.Z, 0, 0, 0, 0, 0)
	for _, player := range targets {
		player.tryWrite(add)
		for _, id := range mobs {
			player.tryWrite(protocol.EncodeSetEntityLink(id, knot.ID))
		}
	}
}

// leashKnotWithin 报告玩家是否在绳结的水平范围内。
func leashKnotWithin(player *session, knot *leashKnot, radius int) bool {
	px, _, pz, _, _ := player.playerPosition()
	dx, dz := px-knot.X, pz-knot.Z
	return dx*dx+dz*dz <= float64(radius*radius)
}

// destroyLeashKnot 向已收到绳结的玩家发送 Remove Entities，并清空观察者表。
func (s *Server) destroyLeashKnot(knot *leashKnot) {
	table := leashKnotTableIfExists(s)
	if table == nil || knot == nil {
		return
	}
	table.mu.Lock()
	if len(knot.Seen) == 0 {
		knot.Seen = nil
		table.mu.Unlock()
		return
	}
	var seenBuf [8]*session
	seen := seenBuf[:0]
	for player := range knot.Seen {
		seen = append(seen, player)
	}
	knot.Seen = nil
	table.mu.Unlock()

	var idBuf [1]int32
	idBuf[0] = knot.ID
	packet := protocol.EncodeEntityDestroy(idBuf[:])
	for _, player := range seen {
		if player != nil {
			player.tryWrite(packet)
		}
	}
}

// updateLeashKnotAt 在 (x, y, z) 方块变化后检查该位置的栅栏绳结。方块不再是
// 栅栏时只标记 Broken，避免在世界更新路径中获取 entityMu；真正的实体/
// 牵引绳清理由下一 Tick 的 tickLeashes 完成。
func (s *Server) updateLeashKnotAt(dim world.Dimension, x, y, z int) {
	table := leashKnotTableIfExists(s)
	if table == nil {
		return
	}
	table.mu.Lock()
	if len(table.knots) == 0 {
		table.mu.Unlock()
		return
	}
	key := containerKey{dim: dim, x: x, y: y, z: z}
	knot := table.knots[key]
	table.mu.Unlock()
	if knot == nil {
		return
	}
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(x, z) {
		return
	}
	name, ok := s.blockNameOf(w.BlockAtNoLoad(x, y, z))
	if ok && registry.IsFenceName(name) {
		return
	}
	table.mu.Lock()
	if table.knots[key] == knot {
		knot.Broken = true
	}
	table.mu.Unlock()
}
