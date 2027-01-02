//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/protocol"
	"gmcs/internal/world"
	"math"
)

// 实体跟踪生命周期：为每名玩家维护“客户端当前持有的实体集合”，
// 在实体进入/离开范围时补发 Add Entity / Remove Entities。
//
// 原实现只在实体生成的一瞬间把它发给 64 格内的玩家，由此带来三类问题：
//   - 之后才靠近的玩家永远收不到 Add Entity（生物/掉落物/箭/TNT/经验球/
//     玩家在多人游戏里互相不可见）；
//   - 离开范围的实体不会被移除，客户端留下冻结的“幽灵实体”；
//   - 维度切换/重生后客户端清空实体列表，但没有重新补发。
//
// 分工：
//   - 生成路径（spawnItem/addMob/fireArrow/spawnXPOrb/spawnTnt 等）在实体
//     入表时调用 markTrackedNearbyLocked 登记“当时在范围内”的玩家并立即
//     发送（低延迟）；
//   - tickEntityTracking 每 tick 对每名玩家做增量同步：补发进入范围的、
//     移除离开范围的，并为“跟踪集中已不存在”的实体补发一次移除
//     （幂等：客户端对未知实体 ID 的移除包忽略，可治愈销毁包与本帧
//     补发包发生线上乱序的极端情形）；
//   - 维度切换/重生时先 suspend（客户端重建世界的窗口内不下发），
//     写完全部重置包后 resume，由随后的一帧统一补发。
//
// 锁序约定：entityMu → s.mu（playerSnapshot）→ stateMu（玩家位置/维度）。
// 发送（tryWrite 会同步写连接）一律在 entityMu 之外执行。
const (
	// entityTrackingRange 是实体下发范围（与实体移动广播一致：64 格）。
	entityTrackingRange = playerMoveBroadcastRange
	// entityTrackingRemoveRange 是移除范围（下发范围 + 16 格滞回，
	// 避免实体在边界附近抖动时反复 Add/Remove）。
	entityTrackingRemoveRange = entityTrackingRange + 16
	// 预计算平方，热路径只做乘加与比较，不再每次乘 limit*limit。
	entityTrackingRangeSq       = entityTrackingRange * entityTrackingRange
	entityTrackingRemoveRangeSq = entityTrackingRemoveRange * entityTrackingRemoveRange
)

// trackedIDSet 是“客户端已下发的实体 ID”集合。
//
// 成员判定需要 O(1)，而每 tick 还要顺序遍历整个集合做范围检查：直接遍历
// map 在大集合（100 名玩家互相可见时每名玩家约 130 项）上会产生可观的
// 哈希迭代开销。因此用 map 做下标查询、用切片做顺序遍历，删除时交换到
// 末尾并在 O(1) 内维护下标。
type trackedIDSet struct {
	// index 用 int32 下标（单玩家跟踪集远小于 2³¹），比 int 少一半值内存。
	index map[int32]int32
	list  []int32
	// bits 是 ID < trackedIDBitsetSize 的成员位图。tickEntityTracking 的
	// 热路径主要是 has（每实体×每玩家一次），位图避免 map 哈希；高 ID 或
	// 越界 ID 仍回退到 index map。8 KiB/玩家，按需分配。
	bits []uint64
}

const trackedIDBitsetSize = 1 << 16

// trackedAliveEntry 是直接索引槽中的存活实体快照。实体 ID 在服务器内
// 全局唯一，因此维度也保存在此处，查询时同时校验维度。
type trackedAliveEntry struct {
	x, z float64
	dim  world.Dimension
}

// trackedAliveIndex 为常见实体 ID 提供直接索引，高 ID 回退到 map。
// 跟踪清理阶段会对每个“玩家 × 已跟踪实体”查询一次存活位置，
// 直接索引可避免该热路径上的 map 哈希与探测。
//
// present/prevPresent 是相邻两帧的存活位图：reset 交换两块缓冲，set 时
// 通过 prevPresent 判定该 ID 是本帧新增还是上一帧已存在，并比较位置。
// 由此 changed() 能在 O(1) 内（低 ID）报告“存活集合与位置是否与上一帧
// 完全一致”，tickEntityTracking 据此批量跳过不可能产生移除的清理扫描。
type trackedAliveIndex struct {
	present        []uint64
	prevPresent    []uint64
	low            []trackedAliveEntry
	high           [3]map[int32]trackPos
	count          int
	prevCount      int
	clearWords     int
	prevClearWords int
	// frameChanged 表示本帧出现了新实体、实体位置/维度变化或高 ID。
	frameChanged bool
	// highUsed 一旦出现高 ID 就保持为真：高 ID 走 map，无法用位图精确
	// 比较集合变化，保守地把之后所有帧都视为“有变化”。
	highUsed bool
	// removeIDs 是 tickEntityTracking 清理扫描复用的临时移除 ID 切片。
	removeIDs []int32
}

const trackedAliveInitialSlots = 1024

func (a *trackedAliveIndex) ensureLowSlot(id int32) {
	if a.low == nil {
		a.low = make([]trackedAliveEntry, trackedAliveInitialSlots)
		a.present = make([]uint64, trackedIDBitsetSize/64)
		a.prevPresent = make([]uint64, trackedIDBitsetSize/64)
	}
	if int(id) < len(a.low) {
		return
	}
	capacity := len(a.low) * 2
	for capacity <= int(id) {
		capacity *= 2
	}
	if capacity > trackedIDBitsetSize {
		capacity = trackedIDBitsetSize
	}
	grown := make([]trackedAliveEntry, capacity)
	copy(grown, a.low)
	a.low = grown
}

func (a *trackedAliveIndex) reset() {
	// 仅清空上两帧实际写入过的位图字区间（避免每 tick 清空整个 8 KiB）。
	if a.prevPresent != nil && a.prevClearWords > 0 {
		clear(a.prevPresent[:a.prevClearWords])
	}
	// 交换相邻两帧的存活位图：prevPresent 变成上一帧结果（供 set 比较），
	// present 已清零后写入本帧结果。
	a.prevPresent, a.present = a.present, a.prevPresent
	a.prevClearWords, a.clearWords = a.clearWords, 0
	a.prevCount, a.count = a.count, 0
	a.frameChanged = a.highUsed
	for i := range a.high {
		if len(a.high[i]) > 0 {
			clear(a.high[i])
		}
	}
}

func (a *trackedAliveIndex) set(dim world.Dimension, id int32, x, z float64) {
	a.count++
	if id >= 0 && id < trackedIDBitsetSize {
		if int(id) >= len(a.low) {
			a.ensureLowSlot(id)
		}
		word := int(id >> 6)
		if word+1 > a.clearWords {
			a.clearWords = word + 1
		}
		entry := &a.low[id]
		mask := uint64(1) << uint(id&63)
		if a.prevPresent[word]&mask == 0 || entry.x != x || entry.z != z || entry.dim != dim {
			a.frameChanged = true
		}
		entry.x, entry.z, entry.dim = x, z, dim
		a.present[word] |= mask
		return
	}
	// 高 ID 没有直接索引，无法与上一帧精确比较：保守视为变化。
	a.highUsed = true
	a.frameChanged = true
	if int(dim) < 0 || int(dim) >= len(a.high) {
		return
	}
	if a.high[dim] == nil {
		a.high[dim] = make(map[int32]trackPos)
	}
	a.high[dim][id] = trackPos{x: x, z: z}
}

// changed 报告自上一帧以来存活集合或任一实体水平位置/维度是否变化。
// 返回 false 时：上一帧存活的所有实体仍然存活，且没有新增实体或位置
// 变化——跟踪集里已登记且玩家未移动的实体不可能离开移除范围或消失，
// 逐“玩家 × 实体”的清理扫描可以整体跳过。
func (a *trackedAliveIndex) changed() bool {
	return a.frameChanged || a.count != a.prevCount
}

func (a *trackedAliveIndex) get(dim world.Dimension, id int32) (trackPos, bool) {
	if id >= 0 && id < trackedIDBitsetSize {
		if a.present == nil || a.present[id>>6]&(uint64(1)<<uint(id&63)) == 0 {
			return trackPos{}, false
		}
		entry := a.low[id]
		if entry.dim != dim {
			return trackPos{}, false
		}
		return trackPos{x: entry.x, z: entry.z}, true
	}
	if int(dim) < 0 || int(dim) >= len(a.high) {
		return trackPos{}, false
	}
	pos, ok := a.high[dim][id]
	return pos, ok
}

func newTrackedIDSet() *trackedIDSet {
	return &trackedIDSet{index: make(map[int32]int32)}
}

func (t *trackedIDSet) lowID(id int32) bool {
	return id >= 0 && id < trackedIDBitsetSize
}

func (t *trackedIDSet) has(id int32) bool {
	if t.lowID(id) {
		if t.bits == nil {
			return false
		}
		return t.bits[id>>6]&(uint64(1)<<uint(id&63)) != 0
	}
	_, ok := t.index[id]
	return ok
}

func (t *trackedIDSet) setBit(id int32, value bool) {
	if !t.lowID(id) {
		return
	}
	if t.bits == nil {
		if !value {
			return
		}
		t.bits = make([]uint64, trackedIDBitsetSize/64)
	}
	mask := uint64(1) << uint(id&63)
	if value {
		t.bits[id>>6] |= mask
	} else {
		t.bits[id>>6] &^= mask
	}
}

func (t *trackedIDSet) add(id int32) {
	if t.has(id) {
		return
	}
	t.setBit(id, true)
	t.index[id] = int32(len(t.list))
	t.list = append(t.list, id)
}

func (t *trackedIDSet) remove(id int32) {
	raw, ok := t.index[id]
	if !ok {
		return
	}
	t.setBit(id, false)
	i := int(raw)
	last := len(t.list) - 1
	moved := t.list[last]
	t.list[i] = moved
	t.list = t.list[:last]
	delete(t.index, id)
	if i != last {
		t.index[moved] = int32(i)
	}
}

func (t *trackedIDSet) clear() {
	clear(t.index)
	t.list = t.list[:0]
	if t.bits != nil {
		clear(t.bits)
	}
}

// shrinkTrackedIDs 删除顺序遍历中的 list[j]：把末尾元素交换过来（O(1)），
// 返回缩短后的切片。末尾元素被移动到 j，因此调用方不要递增 j。
func shrinkTrackedIDs(set *trackedIDSet, ids []int32, j int, id int32) []int32 {
	last := len(ids) - 1
	moved := ids[last]
	ids[j] = moved
	set.setBit(id, false)
	delete(set.index, id)
	if j != last {
		set.index[moved] = int32(j)
	}
	return ids[:last]
}

func (t *trackedIDSet) size() int {
	return len(t.list)
}

// sessionTracker 是单名玩家已下发的实体集合，受 Server.entityMu 保护。
type sessionTracker struct {
	// dim 是跟踪集所属维度；维度变化（未走 suspend 路径时）整体清空重建。
	dim world.Dimension
	// suspended 表示客户端正处于维度切换/重生的“世界重建”窗口：
	// 窗口内不向该玩家下发实体，等 resumeEntityTracking 后统一补发。
	suspended bool
	// ids 是客户端当前持有的实体 ID 集合。
	ids *trackedIDSet
	// lastScanX/lastScanZ 是最近一次“离开范围/已不存在”清理扫描时的
	// 玩家位置。存活索引报告无变化时，位置未变的玩家可以跳过扫描。
	lastScanX, lastScanZ float64
	lastScanValid        bool
	// prevX/prevZ/prevDim 是上一帧的玩家快照：用于判断本帧是否有玩家
	// 移动（玩家移动会新增/破坏玩家实体之间的可见性组合）。
	prevX, prevZ float64
	prevDim      world.Dimension
	prevValid    bool
}

// trackAddOp 是一条待发送的实体加入通知（包只读共享，可在锁外发送）。
type trackAddOp struct {
	player  *session
	packets [3][]byte
	// extra 只指向已经构造好的共享元数据切片，不复制包；玩家等
	// 动态元数据超过 3 个包的实体使用。
	extra [][]byte
	count int
}

// trackRemoveOp 是一条待发送的实体移除通知（已按玩家批量编码）。
type trackRemoveOp struct {
	player *session
	packet []byte
}

// trackPos 是跟踪存活索引中的实体水平位置。
type trackPos struct {
	x, z float64
}

// ensureTrackerLocked 返回玩家的跟踪状态（按需创建）。调用方必须持有 entityMu。
func (s *Server) ensureTrackerLocked(player *session) *sessionTracker {
	tr := s.entityTrack[player]
	if tr == nil {
		tr = &sessionTracker{ids: newTrackedIDSet()}
		s.entityTrack[player] = tr
		// 新跟踪集为空：下一帧必须完整扫描玩家互相可见性。
		s.tickScratch.trackPlayerJoinsSettled = false
	}
	return tr
}

// suspendEntityTracking 暂停某玩家的实体跟踪（维度切换/重生的世界重建窗口，
// 必须在发送 Respawn 之前调用）。
func (s *Server) suspendEntityTracking(player *session) {
	s.entityMu.Lock()
	tr := s.ensureTrackerLocked(player)
	tr.suspended = true
	tr.ids.clear()
	tr.lastScanValid = false
	s.tickScratch.trackPlayerJoinsSettled = false
	s.entityMu.Unlock()
}

// resumeEntityTracking 结束暂停并切换到新维度：跟踪集清空，
// 由随后的一帧 tickEntityTracking 统一补发范围内的实体。
func (s *Server) resumeEntityTracking(player *session, dim world.Dimension) {
	s.entityMu.Lock()
	tr := s.ensureTrackerLocked(player)
	tr.suspended = false
	tr.dim = dim
	tr.ids.clear()
	tr.lastScanValid = false
	s.tickScratch.trackPlayerJoinsSettled = false
	s.entityMu.Unlock()
}

// dropEntityTracking 丢弃玩家的跟踪状态（断开连接时）。
func (s *Server) dropEntityTracking(player *session) {
	s.entityMu.Lock()
	delete(s.entityTrack, player)
	s.tickScratch.trackPlayerJoinsSettled = false
	s.entityMu.Unlock()
}

// markTrackedNearbyLocked 把实体登记进附近玩家的跟踪集，并返回需要发送
// Add Entity 的目标玩家（同维度、已完成进入世界、水平距离 ≤ 64 格）。
// 已经跟踪该实体的玩家不会被返回（避免重复下发）。
// 调用方必须持有 entityMu，并在释放锁之后向返回的玩家发送数据包。
//
// 处于 suspend 窗口的玩家不登记（resume 后会由 tickEntityTracking 补发）。
func (s *Server) markTrackedNearbyLocked(dim world.Dimension, x, z float64, except *session, id int32) []*session {
	var targets []*session
	const rangeSq = float64(entityTrackingRangeSq)
	for _, player := range s.playerSnapshot() {
		if player == except || !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx := px - x
		dz := pz - z
		if dx*dx+dz*dz > rangeSq {
			continue
		}
		tr := s.ensureTrackerLocked(player)
		if tr.suspended {
			continue
		}
		if tr.ids.has(id) {
			continue
		}
		tr.ids.add(id)
		targets = append(targets, player)
	}
	return targets
}

// untrackEntityEverywhere 从全部玩家的跟踪集中移除某个实体 ID。
// 玩家跨维度传送时调用：旧维度的观察者已收到 Remove Entities，
// 清掉跟踪记录以便玩家回到旧维度时能重新下发。
func (s *Server) untrackEntityEverywhere(id int32) {
	s.entityMu.Lock()
	for _, tr := range s.entityTrack {
		tr.ids.remove(id)
	}
	s.tickScratch.trackPlayerJoinsSettled = false
	s.entityMu.Unlock()
}

// sendPlayerEntityAdd 把玩家实体（含皮肤层、主手、姿态/flags 等动态元数据
// 与装备）下发给附近玩家，并把实体登记进他们的跟踪集（进入世界、维度切换
// 与其他实体同一套逻辑）。
func (s *Server) sendPlayerEntityAdd(player *session, dim world.Dimension, x, z float64) {
	s.entityMu.Lock()
	targets := s.markTrackedNearbyLocked(dim, x, z, player, player.entityID)
	s.entityMu.Unlock()
	if len(targets) == 0 {
		return
	}
	var packetsBuf [8][]byte
	packets := packetsBuf[:0]
	packets = append(packets, s.playerSpawnPacket(player))
	packets = append(packets, s.playerEntityMetadataPackets(player)...)
	// 装备包可能为 nil（无装备），放在最后避免提前截断后续元数据。
	packets = append(packets, s.playerEquipmentPacket(player))
	if len(targets) == 1 {
		other := targets[0]
		for _, packet := range packets {
			if packet == nil {
				// 皮肤层等可选元数据可能缺省；跳过而不是截断后续姿态/flags。
				continue
			}
			other.tryWrite(packet)
		}
		return
	}
	for _, packet := range packets {
		if packet == nil {
			continue
		}
		pf, err := protocol.CompressPacketFramePooled(packet, compressionThreshold)
		if err != nil {
			for _, other := range targets {
				other.tryWrite(packet)
			}
			continue
		}
		for _, other := range targets {
			other.tryWritePooled(pf.Retain())
		}
		pf.Release()
	}
}

// markVisiblePlayersForJoin 返回新加入玩家视野内（≤ 64 格、同维度）的其他
// 玩家，并把这些玩家实体登记进新玩家的跟踪集（避免 tickEntityTracking
// 在下一帧重复下发）。
func (s *Server) markVisiblePlayersForJoin(player *session, others []*session, dim world.Dimension, x, z float64) []*session {
	const rangeSq = float64(entityTrackingRangeSq)
	s.entityMu.Lock()
	tr := s.ensureTrackerLocked(player)
	tr.suspended = false
	tr.dim = dim
	var visible []*session
	for _, other := range others {
		if !other.isJoined() || other.dimensionID() != dim {
			continue
		}
		ox, _, oz, _, _ := other.playerPosition()
		dx := ox - x
		dz := oz - z
		if dx*dx+dz*dz > rangeSq {
			continue
		}
		if tr.ids.has(other.entityID) {
			continue
		}
		tr.ids.add(other.entityID)
		visible = append(visible, other)
	}
	s.entityMu.Unlock()
	return visible
}

// trackedPlayer 是 tick 跟踪的玩家快照（每帧只读取一次位置与维度）。
type trackedPlayer struct {
	player *session
	dim    world.Dimension
	x, z   float64
	tr     *sessionTracker
}

// inTrackingRangeSq 报告水平距离平方是否在 limitSq 内；调用方传入预计算的
// range*range，热路径只做两次乘法、一次加法与比较。
func inTrackingRangeSq(px, pz, x, z float64, limitSq float64) bool {
	dx := x - px
	dz := z - pz
	return dx*dx+dz*dz <= limitSq
}

const trackSpatialBucketThreshold = 16

func trackBucketKey(dim world.Dimension, bx, bz int) uint64 {
	return (uint64(uint8(dim)) << 56) | (uint64(uint32(bx)&0x0FFFFFFF) << 28) | uint64(uint32(bz)&0x0FFFFFFF)
}

func forEachTrackedCandidate(tracked []trackedPlayer, buckets map[uint64][]int, dim world.Dimension, x, z float64, fn func(*trackedPlayer)) {
	if buckets == nil {
		for i := range tracked {
			tp := &tracked[i]
			if tp.dim != dim || !inTrackingRangeSq(tp.x, tp.z, x, z, entityTrackingRangeSq) {
				continue
			}
			fn(tp)
		}
		return
	}
	cx := int(math.Floor(x)) >> 6
	cz := int(math.Floor(z)) >> 6
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for _, idx := range buckets[trackBucketKey(dim, cx+dx, cz+dz)] {
				tp := &tracked[idx]
				if !inTrackingRangeSq(tp.x, tp.z, x, z, entityTrackingRangeSq) {
					continue
				}
				fn(tp)
			}
		}
	}
}

// tickEntityTracking 为每名玩家增量同步实体集合（加入/移除/治愈）。
// 由 tick() 每帧调用。实体编码在 entityMu 内完成（此时实体字段不会被
// 并发修改），发送在锁外进行（tryWrite 会同步写连接，不能持锁阻塞）。
func (s *Server) tickEntityTracking(players []*session) {
	// 没有任何在线会话时无人接收 Add/Remove，整帧跟踪工作可跳过：
	// 空服务器（或所有玩家已断开、tick 仍未停止的瞬间）不必重建存活索引。
	if len(players) == 0 {
		return
	}
	scratch := &s.tickScratch
	adds := scratch.trackAdds[:0]
	removes := scratch.trackRemoves[:0]
	tracked := scratch.trackPlayers[:0]
	mobs := scratch.trackMobs[:0]
	items := scratch.trackItems[:0]
	arrows := scratch.trackArrows[:0]
	tnts := scratch.trackTnts[:0]
	orbs := scratch.trackOrbs[:0]
	frames := scratch.trackFrames[:0]
	displays := scratch.trackDisplays[:0]
	dragons := scratch.trackDragons[:0]
	crystals := scratch.trackCrystals[:0]
	vehicles := scratch.trackVehicles[:0]
	falling := scratch.trackFalling[:0]
	paintings := scratch.trackPaintings[:0]

	s.entityMu.Lock()
	// 存活索引（按维度分桶）：id → 水平位置。用于“离开范围”判定与
	// “已不存在”的清理（清理时同样补发一次移除，见文件头说明）。
	alive := &scratch.trackAlive
	alive.reset()

	// 先快照玩家：若没有已加入且未暂停的玩家，可跳过全部实体映射扫描。
	playerMoved := false
	for _, player := range players {
		if !player.isJoined() {
			continue
		}
		x, _, z, _, _ := player.playerPosition()
		dim := player.dimensionID()
		tr := s.ensureTrackerLocked(player)
		if tr.prevValid && (tr.prevX != x || tr.prevZ != z || tr.prevDim != dim) {
			playerMoved = true
		}
		tr.prevX, tr.prevZ, tr.prevDim, tr.prevValid = x, z, dim, true
		if tr.dim != dim {
			// 未走 suspend 路径的维度变化：整体重建（正常情况下
			// teleportTo 会先 suspend/resume）。
			tr.ids.clear()
			tr.dim = dim
			tr.lastScanValid = false
			scratch.trackPlayerJoinsSettled = false
		}
		alive.set(dim, player.entityID, x, z)
		if tr.suspended {
			continue
		}
		tracked = append(tracked, trackedPlayer{player: player, dim: dim, x: x, z: z, tr: tr})
	}

	if len(tracked) == 0 {
		s.entityMu.Unlock()
		scratch.trackAdds = adds
		scratch.trackRemoves = removes
		scratch.trackPlayers = tracked
		scratch.trackMobs = mobs
		scratch.trackItems = items
		scratch.trackArrows = arrows
		scratch.trackTnts = tnts
		scratch.trackOrbs = orbs
		scratch.trackFrames = frames
		scratch.trackDisplays = displays
		scratch.trackDragons = dragons
		scratch.trackCrystals = crystals
		scratch.trackVehicles = vehicles
		scratch.trackFalling = falling
		scratch.trackPaintings = paintings
		return
	}

	for _, m := range s.mobs {
		mobs = append(mobs, m)
		alive.set(m.Dim, m.ID, m.X, m.Z)
	}
	for _, e := range s.items {
		items = append(items, e)
		alive.set(e.Dim, e.ID, e.X, e.Z)
	}
	if s.arrowsEnabled {
		for _, a := range s.arrows {
			arrows = append(arrows, a)
			alive.set(a.Dim, a.ID, a.X, a.Z)
		}
	}
	if s.tntsEnabled {
		for _, t := range s.tnts {
			tnts = append(tnts, t)
			alive.set(t.Dim, t.ID, t.X, t.Z)
		}
	}
	if s.xpOrbsEnabled {
		for _, o := range s.xpOrbs {
			orbs = append(orbs, o)
			alive.set(o.Dim, o.ID, o.X, o.Z)
		}
	}
	for _, frame := range s.frames {
		frames = append(frames, frame)
		alive.set(frame.Dim, frame.ID, frame.X, frame.Z)
	}
	for _, display := range s.displays {
		displays = append(displays, display)
		alive.set(display.Dim, display.ID, display.X, display.Z)
	}
	for _, painting := range s.paintings {
		paintings = append(paintings, painting)
		cx, _, cz := paintingCenter(painting)
		alive.set(painting.Dim, painting.ID, cx, cz)
	}
	if s.dragon != nil && !s.dragon.Dead {
		dragons = append(dragons, s.dragon)
		alive.set(s.dragon.Dim, s.dragon.ID, s.dragon.X, s.dragon.Z)
		// 龙息云以独立 minecraft:area_effect_cloud 实体下发；云从龙状态移除
		// （过期/被玻璃瓶采集/龙死亡）后，下面的存活索引清理会给已跟踪
		// 玩家补发 Remove Entities。
		for _, cloud := range s.dragon.BreathClouds {
			if cloud.ID != 0 {
				alive.set(cloud.dim, cloud.ID, cloud.x, cloud.z)
			}
		}
	}
	for _, cloud := range s.areaEffectClouds {
		if cloud.ID != 0 {
			alive.set(cloud.dim, cloud.ID, cloud.x, cloud.z)
		}
	}
	for _, crystal := range s.dragonCrystals {
		if crystal.Dead {
			continue
		}
		crystals = append(crystals, crystal)
		alive.set(crystal.Dim, crystal.ID, crystal.X, crystal.Z)
	}
	for _, v := range s.vehicles {
		vehicles = append(vehicles, v)
		alive.set(v.Dim, v.ID, v.X, v.Z)
	}
	for _, f := range s.fallingBlocks {
		falling = append(falling, f)
		alive.set(f.Dim, f.ID, f.X, f.Z)
	}

	var playerBuckets map[uint64][]int
	if len(tracked) >= trackSpatialBucketThreshold {
		if scratch.trackPlayerBuckets == nil {
			scratch.trackPlayerBuckets = make(map[uint64][]int, len(tracked))
		} else {
			for k, list := range scratch.trackPlayerBuckets {
				scratch.trackPlayerBuckets[k] = list[:0]
			}
		}
		playerBuckets = scratch.trackPlayerBuckets
		for i := range tracked {
			tp := &tracked[i]
			key := trackBucketKey(tp.dim, int(math.Floor(tp.x))>>6, int(math.Floor(tp.z))>>6)
			playerBuckets[key] = append(playerBuckets[key], i)
		}
	}

	// 加入：非玩家实体为外层（同一实体只编码一次），玩家为内层扫描。
	// 只处理“未跟踪且进入 64 格”的组合。
	for _, m := range mobs {
		if m.Dead {
			continue // 死亡动画期间不再为新玩家补发（与原加入逻辑一致）。
		}
		var p1 []byte
		var metadata [][]byte
		built := false
		if playerBuckets == nil {
			for i := range tracked {
				tp := &tracked[i]
				if tp.dim != m.Dim || tp.tr.ids.has(m.ID) || !inTrackingRangeSq(tp.x, tp.z, m.X, m.Z, entityTrackingRangeSq) {
					continue
				}
				if !built {
					p1 = protocol.EncodeAddEntity(m.ID, m.UUID, m.TypeID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch)
					metadata = mobMetadataPackets(m)
					built = true
				}
				tp.tr.ids.add(m.ID)
				op := trackAddOp{player: tp.player, count: 1 + len(metadata)}
				op.packets[0] = p1
				mainMetadata := min(len(metadata), len(op.packets)-1)
				for j := 0; j < mainMetadata; j++ {
					op.packets[1+j] = metadata[j]
				}
				if len(metadata) > mainMetadata {
					op.extra = metadata[mainMetadata:]
				}
				adds = append(adds, op)
			}
			continue
		}
		cx := int(math.Floor(m.X)) >> 6
		cz := int(math.Floor(m.Z)) >> 6
		dimBits := uint64(uint8(m.Dim)) << 56
		for dx := -1; dx <= 1; dx++ {
			bxBits := dimBits | (uint64(uint32(cx+dx)&0x0FFFFFFF) << 28)
			for dz := -1; dz <= 1; dz++ {
				for _, idx := range playerBuckets[bxBits|uint64(uint32(cz+dz)&0x0FFFFFFF)] {
					tp := &tracked[idx]
					if tp.tr.ids.has(m.ID) || !inTrackingRangeSq(tp.x, tp.z, m.X, m.Z, entityTrackingRangeSq) {
						continue
					}
					if !built {
						p1 = protocol.EncodeAddEntity(m.ID, m.UUID, m.TypeID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch)
						metadata = mobMetadataPackets(m)
						built = true
					}
					tp.tr.ids.add(m.ID)
					op := trackAddOp{player: tp.player, count: 1 + len(metadata)}
					op.packets[0] = p1
					mainMetadata := min(len(metadata), len(op.packets)-1)
					for i := 0; i < mainMetadata; i++ {
						op.packets[1+i] = metadata[i]
					}
					if len(metadata) > mainMetadata {
						op.extra = metadata[mainMetadata:]
					}
					adds = append(adds, op)
				}
			}
		}
	}
	for _, painting := range paintings {
		var op trackAddOp
		built := false
		cx, _, cz := paintingCenter(painting)
		for i := range tracked {
			tp := &tracked[i]
			if tp.dim != painting.Dim || !inTrackingRangeSq(tp.x, tp.z, cx, cz, entityTrackingRangeSq) {
				continue
			}
			if tp.tr.ids.has(painting.ID) {
				continue
			}
			if !built {
				packets := s.paintingPackets(painting)
				if len(packets) == 0 {
					break
				}
				op.count = len(packets)
				mainPackets := min(len(packets), len(op.packets))
				for k := 0; k < mainPackets; k++ {
					op.packets[k] = packets[k]
				}
				if len(packets) > mainPackets {
					op.extra = packets[mainPackets:]
				}
				built = true
			}
			op.player = tp.player
			tp.tr.ids.add(painting.ID)
			adds = append(adds, op)
		}
	}
	for _, e := range items {
		var p1, p2 []byte
		built := false
		if playerBuckets == nil {
			for i := range tracked {
				tp := &tracked[i]
				if tp.dim != e.Dim || tp.tr.ids.has(e.ID) || !inTrackingRangeSq(tp.x, tp.z, e.X, e.Z, entityTrackingRangeSq) {
					continue
				}
				if !built {
					var slotBuf [64]byte
					p1 = protocol.EncodeAddEntity(e.ID, e.UUID, s.itemTypeID, e.X, e.Y, e.Z, e.VelX, e.VelY, e.VelZ, 0, 0)
					p2 = protocol.EncodeEntityMetadataItem(e.ID, e.Stack.AppendSlot(slotBuf[:0]))
					built = true
				}
				tp.tr.ids.add(e.ID)
				adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1, p2}, count: 2})
			}
			continue
		}
		cx := int(math.Floor(e.X)) >> 6
		cz := int(math.Floor(e.Z)) >> 6
		dimBits := uint64(uint8(e.Dim)) << 56
		for dx := -1; dx <= 1; dx++ {
			bxBits := dimBits | (uint64(uint32(cx+dx)&0x0FFFFFFF) << 28)
			for dz := -1; dz <= 1; dz++ {
				for _, idx := range playerBuckets[bxBits|uint64(uint32(cz+dz)&0x0FFFFFFF)] {
					tp := &tracked[idx]
					if tp.tr.ids.has(e.ID) || !inTrackingRangeSq(tp.x, tp.z, e.X, e.Z, entityTrackingRangeSq) {
						continue
					}
					if !built {
						var slotBuf [64]byte
						p1 = protocol.EncodeAddEntity(e.ID, e.UUID, s.itemTypeID, e.X, e.Y, e.Z, e.VelX, e.VelY, e.VelZ, 0, 0)
						p2 = protocol.EncodeEntityMetadataItem(e.ID, e.Stack.AppendSlot(slotBuf[:0]))
						built = true
					}
					tp.tr.ids.add(e.ID)
					adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1, p2}, count: 2})
				}
			}
		}
	}
	for _, dragon := range dragons {
		var p1, p2 []byte
		built := false
		for i := range tracked {
			tp := &tracked[i]
			if tp.dim != dragon.Dim || !inTrackingRangeSq(tp.x, tp.z, dragon.X, dragon.Z, entityTrackingRangeSq) {
				continue
			}
			if tp.tr.ids.has(dragon.ID) {
				continue
			}
			if !built {
				p1 = protocol.EncodeAddEntity(dragon.ID, dragon.UUID, s.dragonTypeID, dragon.X, dragon.Y, dragon.Z, 0, 0, 0, dragon.Yaw, dragon.Pitch)
				p2 = protocol.EncodeEntityMetadataVarInt(dragon.ID, protocol.EntityMetadataDragonPhaseIndex, int32(dragon.Phase))
				built = true
			}
			tp.tr.ids.add(dragon.ID)
			adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1, p2}, count: 2})
		}
	}
	// 龙息云：Add Entity + radius/particle 元数据。云 ID 为 0（手工构造/旧
	// 测试云）或注册表缺少 area_effect_cloud 时跳过客户端下发。
	addClouds := func(clouds []*dragonBreathCloud) {
		for _, cloud := range clouds {
			var packets [][]byte
			built := false
			for i := range tracked {
				tp := &tracked[i]
				if tp.dim != cloud.dim ||
					!inTrackingRangeSq(tp.x, tp.z, cloud.x, cloud.z, entityTrackingRangeSq) ||
					tp.tr.ids.has(cloud.ID) {
					continue
				}
				if !built {
					packets = dragonBreathCloudAddPackets(cloud)
					if len(packets) == 0 {
						break
					}
					built = true
				}
				tp.tr.ids.add(cloud.ID)
				var slots [3][]byte
				n := min(len(packets), len(slots))
				copy(slots[:], packets[:n])
				op := trackAddOp{player: tp.player, packets: slots, count: len(packets)}
				if len(packets) > n {
					op.extra = packets[n:]
				}
				adds = append(adds, op)
			}
		}
	}
	if s.dragon != nil && !s.dragon.Dead {
		addClouds(s.dragon.BreathClouds)
	}
	addClouds(s.areaEffectClouds)
	for _, crystal := range crystals {
		var p1 []byte
		built := false
		for i := range tracked {
			tp := &tracked[i]
			if tp.dim != crystal.Dim || !inTrackingRangeSq(tp.x, tp.z, crystal.X, crystal.Z, entityTrackingRangeSq) {
				continue
			}
			if tp.tr.ids.has(crystal.ID) {
				continue
			}
			if !built {
				p1 = protocol.EncodeAddEntity(crystal.ID, crystal.UUID, s.endCrystalTypeID, crystal.X, crystal.Y, crystal.Z, 0, 0, 0, 0, 0)
				built = true
			}
			tp.tr.ids.add(crystal.ID)
			adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1}, count: 1})
		}
	}
	for _, frame := range frames {
		var op trackAddOp
		built := false
		for i := range tracked {
			tp := &tracked[i]
			if tp.dim != frame.Dim || !inTrackingRangeSq(tp.x, tp.z, frame.X, frame.Z, entityTrackingRangeSq) {
				continue
			}
			if tp.tr.ids.has(frame.ID) {
				continue
			}
			if !built {
				packets := s.framePackets(frame)
				if len(packets) == 0 {
					break
				}
				op.count = len(packets)
				mainPackets := min(len(packets), len(op.packets))
				for k := 0; k < mainPackets; k++ {
					op.packets[k] = packets[k]
				}
				if len(packets) > mainPackets {
					op.extra = packets[mainPackets:]
				}
				built = true
			}
			op.player = tp.player
			tp.tr.ids.add(frame.ID)
			adds = append(adds, op)
		}
	}
	for _, display := range displays {
		var op trackAddOp
		built := false
		for i := range tracked {
			tp := &tracked[i]
			if tp.dim != display.Dim ||
				!inTrackingRangeSq(tp.x, tp.z, display.X, display.Z, entityTrackingRangeSq) ||
				tp.tr.ids.has(display.ID) {
				continue
			}
			if !built {
				packets := s.displayPackets(display)
				if len(packets) == 0 {
					break
				}
				op.count = min(len(packets), len(op.packets))
				for k := 0; k < op.count; k++ {
					op.packets[k] = packets[k]
				}
				built = true
			}
			tp.tr.ids.add(display.ID)
			op.player = tp.player
			adds = append(adds, op)
		}
	}
	for _, a := range arrows {
		var p1, p2 []byte
		built := false
		forEachTrackedCandidate(tracked, playerBuckets, a.Dim, a.X, a.Z, func(tp *trackedPlayer) {
			if tp.tr.ids.has(a.ID) {
				return
			}
			if !built {
				p1 = s.arrowAddEntityPacket(a)
				if metadata := s.arrowMetadataPackets(a); len(metadata) > 0 {
					p2 = metadata[0]
				}
				built = true
			}
			tp.tr.ids.add(a.ID)
			if p2 != nil {
				adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1, p2}, count: 2})
			} else {
				adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1}, count: 1})
			}
		})
	}
	for _, v := range vehicles {
		var p1 []byte
		built := false
		forEachTrackedCandidate(tracked, playerBuckets, v.Dim, v.X, v.Z, func(tp *trackedPlayer) {
			if tp.tr.ids.has(v.ID) {
				return
			}
			if !built {
				p1 = s.vehicleAddPacket(v)
				built = true
			}
			tp.tr.ids.add(v.ID)
			adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1}, count: 1})
		})
	}
	for _, f := range falling {
		var p1 []byte
		built := false
		forEachTrackedCandidate(tracked, playerBuckets, f.Dim, f.X, f.Z, func(tp *trackedPlayer) {
			if tp.tr.ids.has(f.ID) {
				return
			}
			if !built {
				p1 = protocol.EncodeAddEntityWithData(f.ID, f.UUID, s.fallingTypeID,
					f.X, f.Y, f.Z, 0, f.VelY, 0, 0, 0, int32(f.State))
				built = true
			}
			tp.tr.ids.add(f.ID)
			adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1}, count: 1})
		})
	}
	for _, t := range tnts {
		var p1, p2, p3 []byte
		built := false
		forEachTrackedCandidate(tracked, playerBuckets, t.Dim, t.X, t.Z, func(tp *trackedPlayer) {
			if tp.tr.ids.has(t.ID) {
				return
			}
			if !built {
				p1 = protocol.EncodeAddEntity(t.ID, t.UUID, s.tntTypeID, t.X, t.Y, t.Z, t.VelX, t.VelY, t.VelZ, 0, 0)
				p2 = protocol.EncodeEntityMetadataVarInt(t.ID, 8, int32(t.Fuse))
				p3 = protocol.EncodeEntityMetadataBlockState(t.ID, 9, int32(tntBlockState()))
				built = true
			}
			tp.tr.ids.add(t.ID)
			adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1, p2, p3}, count: 3})
		})
	}
	for _, o := range orbs {
		var p1, p2 []byte
		built := false
		forEachTrackedCandidate(tracked, playerBuckets, o.Dim, o.X, o.Z, func(tp *trackedPlayer) {
			if tp.tr.ids.has(o.ID) {
				return
			}
			if !built {
				p1 = protocol.EncodeAddEntity(o.ID, o.UUID, s.xpOrbTypeID, o.X, o.Y, o.Z, o.VelX, o.VelY, o.VelZ, 0, 0)
				p2 = protocol.EncodeEntityMetadataVarInt(o.ID, protocol.EntityMetadataXPValueIndex, o.Value)
				built = true
			}
			tp.tr.ids.add(o.ID)
			adds = append(adds, trackAddOp{player: tp.player, packets: [3][]byte{p1, p2}, count: 2})
		})
	}
	// 玩家实体的加入：来源（被观察者）为外层，只发给尚未跟踪的其他玩家。
	//
	// 稳定帧批处理：上一帧的完整扫描已经把全部“同维度且在 64 格内”的
	// 玩家组合登记进跟踪集。只要此后没有玩家移动、跟踪集也没有被清理，
	// 重新扫描不可能产生新的加入，直接跳过 O(玩家²) 的组合检查。
	if !scratch.trackPlayerJoinsSettled || playerMoved {
		for i := range tracked {
			q := &tracked[i]
			var p1 []byte
			var metadata [][]byte
			built := false
			if q.player.isDead() {
				// 死亡玩家的尸体实体在 20 tick 后被移除（见 tickPlayerCorpses），
				// 移除后到重生前不再重新下发。
				continue
			}
			forEachTrackedCandidate(tracked, playerBuckets, q.dim, q.x, q.z, func(tp *trackedPlayer) {
				if tp.player == q.player || tp.tr.ids.has(q.player.entityID) {
					return
				}
				if !built {
					p1 = s.playerSpawnPacket(q.player)
					// 皮肤层、主手、姿态、共享 flags 与 living flags：只发
					// Add Entity 会让迟到跟踪的玩家看到默认右手/站立姿态。
					metadata = s.playerEntityMetadataPackets(q.player)
					if equipment := s.playerEquipmentPacket(q.player); equipment != nil {
						metadata = append(metadata, equipment)
					}
					built = true
				}
				tp.tr.ids.add(q.player.entityID)
				op := trackAddOp{player: tp.player, count: 1 + len(metadata)}
				op.packets[0] = p1
				mainMetadata := min(len(metadata), len(op.packets)-1)
				copy(op.packets[1:], metadata[:mainMetadata])
				if len(metadata) > mainMetadata {
					op.extra = metadata[mainMetadata:]
				}
				adds = append(adds, op)
			})
		}
		// 本次完整扫描后，所有在范围内的玩家组合都已登记：后续帧可在
		// “无玩家移动、无跟踪集变化”时沿用该结果。
		scratch.trackPlayerJoinsSettled = true
	}

	// 移除与清理：按玩家顺序遍历跟踪集（切片顺序遍历比 map 迭代快）。
	// 删除采用交换到末尾的方式，因此遍历下标不前进（当前位可能被换了新值）。
	//
	// 稳定帧批处理：存活索引报告“自上一帧以来无实体新增/移除/移动”时，
	// 位置未变的玩家所跟踪的实体在最近一次扫描中全部存活且在移除范围内，
	// 本帧不可能产生移除，跳过该玩家的逐实体扫描（O(玩家 × 实体)）。
	scanAll := alive.changed()
	removeIDs := scratch.trackRemoveIDs[:0]
	alivePresent := alive.present
	aliveLow := alive.low
	for i := range tracked {
		tp := &tracked[i]
		tpDim := tp.dim
		tpX, tpZ := tp.x, tp.z
		if !scanAll && tp.tr.lastScanValid && tpX == tp.tr.lastScanX && tpZ == tp.tr.lastScanZ {
			continue
		}
		removeIDs = removeIDs[:0]
		ids := tp.tr.ids.list
		for j := 0; j < len(ids); {
			id := ids[j]
			var px, pz float64
			var ok bool
			if id >= 0 && id < trackedIDBitsetSize {
				if alivePresent != nil && alivePresent[id>>6]&(uint64(1)<<uint(id&63)) != 0 {
					entry := aliveLow[id]
					if entry.dim == tpDim {
						px, pz, ok = entry.x, entry.z, true
					}
				}
			} else {
				var pos trackPos
				pos, ok = alive.get(tpDim, id)
				px, pz = pos.x, pos.z
			}
			if !ok {
				// 实体已销毁/已离开该维度：其销毁路径已向所有玩家广播
				// Remove Entities，这里补发一次幂等移除并清理跟踪集
				// （可治愈“销毁包先于本帧补发的加入包到达”的极端乱序）。
				removeIDs = append(removeIDs, id)
				ids = shrinkTrackedIDs(tp.tr.ids, ids, j, id)
				scratch.trackPlayerJoinsSettled = false
				continue
			}
			if !inTrackingRangeSq(tpX, tpZ, px, pz, entityTrackingRemoveRangeSq) {
				removeIDs = append(removeIDs, id)
				ids = shrinkTrackedIDs(tp.tr.ids, ids, j, id)
				scratch.trackPlayerJoinsSettled = false
				continue
			}
			j++
		}
		tp.tr.ids.list = ids
		tp.tr.lastScanX, tp.tr.lastScanZ, tp.tr.lastScanValid = tpX, tpZ, true
		if len(removeIDs) > 0 {
			removes = append(removes, trackRemoveOp{player: tp.player, packet: protocol.EncodeRemoveEntities(removeIDs)})
		}
	}
	scratch.trackRemoveIDs = removeIDs[:0]
	s.entityMu.Unlock()

	// 发送阶段在锁外完成，不阻塞其他实体处理。
	for _, op := range adds {
		for i := 0; i < op.count; i++ {
			if i < len(op.packets) {
				op.player.tryWrite(op.packets[i])
			} else {
				op.player.tryWrite(op.extra[i-len(op.packets)])
			}
		}
	}
	for _, op := range removes {
		op.player.tryWrite(op.packet)
	}
	clear(adds)
	clear(removes)
	scratch.trackAdds = adds
	scratch.trackRemoves = removes
	scratch.trackPlayers = tracked
	scratch.trackMobs = mobs
	scratch.trackItems = items
	scratch.trackArrows = arrows
	scratch.trackTnts = tnts
	scratch.trackOrbs = orbs
	scratch.trackFrames = frames
	scratch.trackDisplays = displays
	scratch.trackDragons = dragons
	scratch.trackCrystals = crystals
	scratch.trackVehicles = vehicles
	scratch.trackFalling = falling
	scratch.trackPaintings = paintings
}
