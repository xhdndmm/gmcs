//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/hex"
	"math"
)

const (
	// gossipHurtQuietTicks 是受击后的传播静默窗口（原版 AI 受击/恐慌期间
	// 不会主动靠近其他村民传播）。
	gossipHurtQuietTicks = 40
	// gossipTradeQuietTicks 是成功交易后的传播静默窗口（原版交易中的村民
	// 暂停普通 AI 行为）。
	gossipTradeQuietTicks = 100
)

// 村民 gossip 容器（对照 1.21.11/26.3 的 GossipContainer、GossipType 与
// Villager.onReputationEventFrom）。
//
// 每个村民按目标（玩家/生物 UUID 字符串）保存最多 5 种 gossip 的正整数
// 强度；声望 = Σ 强度 × 权重。与旧版“单条最近攻击者”近似相比，这里实现：
//   - 类型权重/上限/每日衰减/传播衰减与原版一致；
//   - 每 24000 tick（一天）按 decayPerDay 衰减，强度 < 2 的条目删除；
//   - 村民相遇时按加权随机抽取最多 10 条 gossip 传播，传播值先减去
//     decayPerTransfer 并取新旧最大值；
//   - 受击写入 MINOR_NEGATIVE(25)，击杀时附近的村民目击者写入
//     MAJOR_NEGATIVE(25)，治愈写入 MAJOR_POSITIVE(20) 与 MINOR_POSITIVE(25)，
//     交易写入 TRADING(2)；
//   - 报价折扣按原版 floor(reputation × priceMultiplier) 叠加，在窗口打开、
//     交易后与存活检查时同步重发。
//
// 已知近似：目标以实体 UUID 字符串索引（无 UUID 的测试实体退回名字）；
// 击杀目击范围使用 16 格球形距离，未逐 tick 检查 visibility；传播相遇判定
// 使用 8 格水平距离与 1200 tick 冷却；gossip 与衰减/传播计时随
// entities.json 持久化（见 villager_gossip_persist.go），重载后保留声望。

type gossipType uint8

const (
	gossipMajorNegative gossipType = iota
	gossipMinorNegative
	gossipMinorPositive
	gossipMajorPositive
	gossipTrading
	gossipTypeCount
)

type gossipTypeInfo struct {
	id               string
	weight           int
	max              int
	decayPerDay      int
	decayPerTransfer int
}

var gossipTypes = [gossipTypeCount]gossipTypeInfo{
	gossipMajorNegative: {id: "major_negative", weight: -5, max: 100, decayPerDay: 10, decayPerTransfer: 10},
	gossipMinorNegative: {id: "minor_negative", weight: -1, max: 200, decayPerDay: 20, decayPerTransfer: 20},
	gossipMinorPositive: {id: "minor_positive", weight: 1, max: 25, decayPerDay: 1, decayPerTransfer: 5},
	gossipMajorPositive: {id: "major_positive", weight: 5, max: 20, decayPerDay: 0, decayPerTransfer: 20},
	gossipTrading:       {id: "trading", weight: 1, max: 25, decayPerDay: 2, decayPerTransfer: 20},
}

const (
	gossipEventReputation       = 25
	gossipEverlastingReputation = 20
	gossipTradeReputation       = 2
	gossipDiscardThreshold      = 2
	gossipMaxTargets            = 64
	gossipScanCooldownTicks     = 40
	gossipDecayTicks            = 24000
	gossipTransferCooldownTicks = 1200
	gossipTransferMaxCount      = 10
	gossipMeetRange             = 8.0
	gossipMeetVerticalRange     = 4.0
	gossipMurderWitnessRange    = 16.0
)

// gossipContainer 是单个村民持有的多目标 gossip 表。零值可直接使用。
type gossipContainer struct {
	entries map[string]*gossipTargetEntries
}

type gossipTargetEntries struct {
	values [gossipTypeCount]int
}

func (g *gossipContainer) empty() bool {
	if g == nil {
		return true
	}
	return len(g.entries) == 0
}

func (g *gossipContainer) getOrCreate(target string) *gossipTargetEntries {
	if g.entries == nil {
		g.entries = make(map[string]*gossipTargetEntries)
	}
	entry := g.entries[target]
	if entry == nil {
		if len(g.entries) >= gossipMaxTargets {
			return nil
		}
		entry = &gossipTargetEntries{}
		g.entries[target] = entry
	}
	return entry
}

// add 复刻 GossipContainer.add：合并时不允许从上限继续反向减少数值；
// 之后钳制到上限并丢弃 < 2 的条目。
func (g *gossipContainer) add(target string, typ gossipType, amount int) {
	if g == nil || target == "" || typ >= gossipTypeCount || amount == 0 {
		return
	}
	info := gossipTypes[typ]
	entry := g.getOrCreate(target)
	if entry == nil {
		return
	}
	oldValue := entry.values[typ]
	var newValue int
	if amount > 0 && oldValue > math.MaxInt-amount {
		newValue = info.max
	} else if amount < 0 && oldValue < math.MinInt-amount {
		newValue = 0
	} else {
		newValue = oldValue + amount
	}
	if newValue > info.max {
		if info.max > oldValue {
			newValue = info.max
		} else {
			newValue = oldValue
		}
	}
	entry.values[typ] = newValue
	if newValue > info.max {
		entry.values[typ] = info.max
	}
	if entry.values[typ] < gossipDiscardThreshold {
		entry.values[typ] = 0
	}
	if entry.isEmpty() {
		delete(g.entries, target)
	}
}

func (e *gossipTargetEntries) isEmpty() bool {
	for _, value := range e.values {
		if value >= gossipDiscardThreshold {
			return false
		}
	}
	return true
}

func (e *gossipTargetEntries) reputation() int {
	total := 0
	for typ := gossipType(0); typ < gossipTypeCount; typ++ {
		value := e.values[typ]
		if value >= gossipDiscardThreshold {
			total += value * gossipTypes[typ].weight
		}
	}
	return total
}

// reputation 返回指定目标的加权声望总和；空容器或未知目标返回 0。
func (g *gossipContainer) reputation(target string) int {
	if g == nil || target == "" {
		return 0
	}
	entry := g.entries[target]
	if entry == nil {
		return 0
	}
	return entry.reputation()
}

// totalReputation 返回容器内所有目标声望之和，仅用于旧字段兼容汇总。
func (g *gossipContainer) totalReputation() int {
	if g == nil {
		return 0
	}
	total := 0
	for _, entry := range g.entries {
		if entry != nil {
			total += entry.reputation()
		}
	}
	return total
}

// decay 复刻 EntityGossips.decay：每项减去 decayPerDay，< 2 删除。
func (g *gossipContainer) decay() {
	if g == nil {
		return
	}
	for target, entry := range g.entries {
		for typ := gossipType(0); typ < gossipTypeCount; typ++ {
			value := entry.values[typ]
			if value < gossipDiscardThreshold {
				continue
			}
			value -= gossipTypes[typ].decayPerDay
			if value < gossipDiscardThreshold {
				value = 0
			}
			entry.values[typ] = value
		}
		if entry.isEmpty() {
			delete(g.entries, target)
		}
	}
}

type gossipEntry struct {
	target string
	typ    gossipType
	value  int
}

func (g *gossipContainer) unpack() []gossipEntry {
	return g.unpackInto(nil)
}

func (g *gossipContainer) unpackInto(dst []gossipEntry) []gossipEntry {
	if g == nil {
		return dst
	}
	for target, entry := range g.entries {
		for typ := gossipType(0); typ < gossipTypeCount; typ++ {
			value := entry.values[typ]
			if value >= gossipDiscardThreshold {
				dst = append(dst, gossipEntry{target: target, typ: typ, value: value})
			}
		}
	}
	return dst
}

func (e gossipEntry) weightedValue() int {
	return e.value * gossipTypes[e.typ].weight
}

// putAll 合并另一个容器（同类型条目直接覆盖，供治愈沿用僵尸村民 gossip）。
func (g *gossipContainer) putAll(other *gossipContainer) {
	if g == nil || other == nil {
		return
	}
	for target, entry := range other.entries {
		dst := g.getOrCreate(target)
		if dst == nil {
			continue
		}
		for typ := gossipType(0); typ < gossipTypeCount; typ++ {
			if entry.values[typ] >= gossipDiscardThreshold {
				dst.values[typ] = entry.values[typ]
			}
		}
		if dst.isEmpty() {
			delete(g.entries, target)
		}
	}
}

func (g *gossipContainer) copy() gossipContainer {
	var result gossipContainer
	result.putAll(g)
	return result
}

// transferFrom 从 source 按加权随机选择最多 maxCount 条 gossip，减去传播
// 衰减后合并（同类型取新旧最大值），返回被选中的条数。
func (g *gossipContainer) transferFrom(source *gossipContainer, random func() uint64, maxCount int) int {
	if g == nil || source == nil || random == nil || maxCount <= 0 {
		return 0
	}
	var entryBuf [32]gossipEntry
	entries := source.unpackInto(entryBuf[:0])
	n := len(entries)
	if n == 0 {
		return 0
	}
	var rangeBuf [32]int
	var ranges []int
	if n <= len(rangeBuf) {
		ranges = rangeBuf[:n]
	} else {
		ranges = make([]int, n)
	}
	total := 0
	for i, entry := range entries {
		weight := entry.weightedValue()
		if weight < 0 {
			weight = -weight
		}
		total += weight
		ranges[i] = total - 1
	}
	if total <= 0 {
		return 0
	}
	var mask64 uint64
	var seenBig []bool
	if n > 64 {
		seenBig = make([]bool, n)
	}
	var pickedBuf [16]int
	picked := pickedBuf[:0]
	for i := 0; i < maxCount; i++ {
		choice := int(random() % uint64(total))
		lo, hi := 0, n-1
		for lo < hi {
			mid := int(uint(lo+hi) >> 1)
			if ranges[mid] < choice {
				lo = mid + 1
			} else {
				hi = mid
			}
		}
		index := lo
		if n <= 64 {
			bit := uint64(1) << uint(index)
			if mask64&bit != 0 {
				continue
			}
			mask64 |= bit
		} else {
			if seenBig[index] {
				continue
			}
			seenBig[index] = true
		}
		picked = append(picked, index)
	}
	type pendingTransfer struct {
		entryIdx int
		decayed  int
	}
	var newBuf [16]pendingTransfer
	pendingNew := newBuf[:0]
	var seenNewBuf [16]string
	seenNew := seenNewBuf[:0]
	count := 0
	for _, idx := range picked {
		entry := entries[idx]
		decayed := entry.value - gossipTypes[entry.typ].decayPerTransfer
		if decayed < gossipDiscardThreshold {
			continue
		}
		if g.entries != nil {
			if target := g.entries[entry.target]; target != nil {
				if decayed > target.values[entry.typ] {
					target.values[entry.typ] = decayed
				}
				count++
				continue
			}
		}
		pendingNew = append(pendingNew, pendingTransfer{entryIdx: idx, decayed: decayed})
		dup := false
		for _, t := range seenNew {
			if t == entry.target {
				dup = true
				break
			}
		}
		if !dup && len(g.entries)+len(seenNew) < gossipMaxTargets {
			seenNew = append(seenNew, entry.target)
		}
	}
	newTargets := len(seenNew)
	if newTargets == 0 {
		return count
	}
	if g.entries == nil {
		g.entries = make(map[string]*gossipTargetEntries, newTargets)
	}
	slab := make([]gossipTargetEntries, newTargets)
	slabIdx := 0
	for _, item := range pendingNew {
		entry := entries[item.entryIdx]
		target := g.entries[entry.target]
		if target == nil {
			if slabIdx >= newTargets {
				continue
			}
			target = &slab[slabIdx]
			slabIdx++
			g.entries[entry.target] = target
		}
		if item.decayed > target.values[entry.typ] {
			target.values[entry.typ] = item.decayed
		}
		count++
	}
	return count
}

// gossipKeyFromUUID 返回稳定的目标索引键；UUID 为全零时返回空。
func gossipKeyFromUUID(uuid [16]byte) string {
	if uuid == [16]byte{} {
		return ""
	}
	var buf [34]byte
	buf[0] = 'u'
	buf[1] = ':'
	hex.Encode(buf[2:], uuid[:])
	return string(buf[:])
}

func playerGossipKey(player *session) string {
	if player == nil {
		return ""
	}
	if key := gossipKeyFromUUID(player.uuid); key != "" {
		return key
	}
	if player.name == "" {
		return ""
	}
	return "n:" + player.name
}

func mobGossipTarget(m *mob) (key, name string) {
	if m == nil {
		return "", ""
	}
	key = gossipKeyFromUUID(m.UUID)
	if int(m.Kind) >= 0 && int(m.Kind) < len(mobKinds) {
		name = mobKinds[m.Kind].name
	}
	if key == "" {
		if name != "" {
			key = "mob:" + name
		} else {
			key = "mob:"
		}
	}
	return key, name
}

// syncVillagerGossipSummaryLocked 把容器状态汇总回旧字段，保持既有测试与
// 铁傀儡逻辑可观察；latestName 非空时刷新最近攻击者显示名。
func syncVillagerGossipSummaryLocked(m *mob, latestName string) {
	if m == nil {
		return
	}
	m.VillagerGossipReputation = m.Gossips.totalReputation()
	if latestName != "" {
		m.VillagerGossipName = latestName
		m.VillagerGossipTicks = 1200
	}
	if m.Gossips.empty() {
		m.VillagerGossipName = ""
		m.VillagerGossipReputation = 0
		m.VillagerGossipTicks = 0
	}
}

// recordVillagerHurtGossipLocked 写入一次村民受击 gossip（MINOR_NEGATIVE
// 25）并标记下一次 tick 检查铁傀儡生成。调用方必须持有 entityMu。
func (s *Server) recordVillagerHurtGossipLocked(m *mob, key, name string) {
	if s == nil || m == nil || m.Kind != mobVillager || m.Dead || key == "" {
		return
	}
	m.Gossips.add(key, gossipMinorNegative, gossipEventReputation)
	m.VillagerGossipName = name
	m.VillagerGossipTicks = 1200
	syncVillagerGossipSummaryLocked(m, name)
	m.VillageGolemSpawnPending = true
}

// recordVillagerMurderGossipLocked 在村民被击杀时，向附近存活且同维度的
// 村民目击者写入 MAJOR_NEGATIVE(25)。调用方必须持有 entityMu。
func (s *Server) recordVillagerMurderGossipLocked(victim *mob, killerKey, killerName string) {
	if s == nil || victim == nil || victim.Kind != mobVillager || killerKey == "" {
		return
	}
	const witnessRangeSq = gossipMurderWitnessRange * gossipMurderWitnessRange
	for _, witness := range s.mobs {
		if witness == nil || witness == victim || witness.Dead || witness.Kind != mobVillager || witness.Dim != victim.Dim {
			continue
		}
		dx := witness.X - victim.X
		dy := witness.Y - victim.Y
		dz := witness.Z - victim.Z
		if dx*dx+dy*dy+dz*dz > witnessRangeSq {
			continue
		}
		witness.Gossips.add(killerKey, gossipMajorNegative, gossipEventReputation)
		syncVillagerGossipSummaryLocked(witness, killerName)
	}
}

// recordVillagerCureGossipLocked 在治愈完成时写入 MAJOR_POSITIVE(20) 与
// MINOR_POSITIVE(25)。调用方必须持有 entityMu。
func (s *Server) recordVillagerCureGossipLocked(m *mob, key, name string) {
	if s == nil || m == nil || m.Kind != mobVillager || key == "" {
		return
	}
	m.Gossips.add(key, gossipMajorPositive, gossipEverlastingReputation)
	m.Gossips.add(key, gossipMinorPositive, gossipEventReputation)
	syncVillagerGossipSummaryLocked(m, name)
}

// recordVillagerTradeGossipLocked 在村民交易成功后写入 TRADING(2)。
// 调用方必须持有 entityMu；返回该玩家更新后的声望。
func (s *Server) recordVillagerTradeGossipLocked(m *mob, key string) int {
	if m == nil || m.Kind != mobVillager || key == "" {
		if m == nil {
			return 0
		}
		return m.Gossips.reputation(key)
	}
	m.Gossips.add(key, gossipTrading, gossipTradeReputation)
	return m.Gossips.reputation(key)
}

// tickVillagerGossipStateLocked 推进单个村民的每日衰减、与附近村民的
// gossip 传播以及旧字段倒计时。调用方必须持有 entityMu。
// mobGossipSpreadBlocked 报告村民当前状态是否阻止主动 gossip 传播：死亡
// 动画、作为乘客、睡眠、刚受击（无敌帧/仇恨窗口）或处于交易静默窗口。
func mobGossipSpreadBlocked(m *mob) bool {
	if m == nil {
		return true
	}
	if m.Dead || m.DeadTicks > 0 || m.Health <= 0 || m.PassengerParentID != 0 || m.VillagerSleeping {
		return true
	}
	return m.HurtCooldown > 0 || m.HurtByTicks > 0 || m.TradeQuietTicks > 0
}

func (s *Server) tickVillagerGossipStateLocked(m *mob) {
	if s == nil || m == nil || m.Kind != mobVillager || m.Dead {
		return
	}
	if m.TradeQuietTicks > 0 {
		m.TradeQuietTicks--
	}
	// 未加载区块中的村民不 tick（原版 EntityTickList/区块加载语义）：既不
	// 衰减也不与其它村民传播，避免卸载区块里的村民随时间变化或跨区块传染。
	w := s.worldFor(m.Dim)
	if w != nil && !w.ChunkLoaded(int(math.Floor(m.X)), int(math.Floor(m.Z))) {
		return
	}
	now := s.worldAge.Load()
	if m.LastGossipDecayTime == 0 {
		// 0 既是零值又是合法世界时间：若 now 已跨过一天，首次初始化时补一次
		// 衰减，避免世界从 tick 0 开始时第二天只设置基准却漏掉衰减。
		m.LastGossipDecayTime = now
		if now >= gossipDecayTicks {
			m.Gossips.decay()
			syncVillagerGossipSummaryLocked(m, "")
		}
	} else if now >= m.LastGossipDecayTime+gossipDecayTicks {
		m.Gossips.decay()
		m.LastGossipDecayTime = now
		syncVillagerGossipSummaryLocked(m, "")
	}
	if m.VillagerGossipTicks > 0 {
		m.VillagerGossipTicks--
		if m.VillagerGossipTicks == 0 {
			m.VillagerGossipName = ""
		}
	}
	// 传播：两个村民相遇且都过了 1200 tick 冷却时，当前村民从对方复制
	// 最多 10 条 gossip（数值先按类型衰减再取最大值）。空容器也可以接收，
	// 因此这里不能因 m.Gossips 为空提前返回。
	if now < gossipTransferCooldownTicks || now < m.LastVillagerGossipTime+gossipTransferCooldownTicks {
		return
	}
	if mobGossipSpreadBlocked(m) {
		return
	}
	if m.GossipScanCooldown > 0 {
		m.GossipScanCooldown--
		return
	}
	spread := false
	sawNearby := false
	for _, other := range s.mobs {
		if other == nil || other == m || other.Dead || other.Kind != mobVillager || other.Dim != m.Dim {
			continue
		}
		dx := math.Abs(other.X - m.X)
		dz := math.Abs(other.Z - m.Z)
		if dx > gossipMeetRange || dz > gossipMeetRange || math.Abs(other.Y-m.Y) > gossipMeetVerticalRange {
			continue
		}
		// 附近存在可配对村民时不做 40 tick 扫描退避：否则阻塞状态解除、
		// 墙体移除或另一村民进入可传播状态后，传播会被无意义延迟。
		sawNearby = true
		if mobGossipSpreadBlocked(other) {
			continue
		}
		if w != nil && !w.ChunkLoaded(int(math.Floor(other.X)), int(math.Floor(other.Z))) {
			continue
		}
		if other.Gossips.empty() {
			continue
		}
		if now < other.LastVillagerGossipTime+gossipTransferCooldownTicks {
			continue
		}
		if w != nil &&
			!aiTargetSightSegmentClear(w, m.X, m.Y+mobEyeHeight, m.Z, other.X, other.Y+mobEyeHeight, other.Z) {
			continue // 原版传播要求两名村民之间无方块遮挡（hasLineOfSight）
		}
		transferred := m.Gossips.transferFrom(&other.Gossips, s.nextRandom, gossipTransferMaxCount)
		if transferred <= 0 {
			continue
		}
		m.LastVillagerGossipTime = now
		other.LastVillagerGossipTime = now
		syncVillagerGossipSummaryLocked(m, "")
		spread = true
		break
	}
	if !spread && !sawNearby {
		m.GossipScanCooldown = gossipScanCooldownTicks
	}
}
