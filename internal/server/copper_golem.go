//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 铜傀儡拾取与投递。
//
// 原版 1.21.11 的 CopperGolem 由 Brain 的 TransportItemsBetweenContainers
// 驱动：从铜箱子取出最多 16 件物品，再走到附近空箱子/装有同类物品的木箱
// 或陷阱箱投递。gmcs 尚未实现“从铜箱子取物”，按本批需求实现掉落物版本：
//   - 空手时寻找 16 格内最近、已过拾取延迟的掉落物，靠近后只取 1 件
//     （物品堆剩余部分保留在地面）；
//   - 携带时寻找 16 格内的箱子/陷阱箱/铜箱变体（原版搜索半径 32×8×32，
//     这里缩小以降低方块扫描成本），靠近后按“空槽优先、同类合并”插入；
//   - 投递失败（容器已满/方块被移除/路径不可达）时保留携带物品，不销毁；
//   - 死亡时把携带物品掉回地面。
//
// 原版铜箱子方块已在注册表中，但未接入玩家容器窗口；铜傀儡投递通过
// copperGolemContainerDef 在需要时构造容器定义，因此支持铜箱子的完整
// 库存转移。原版的 3 秒检查动画与开箱动画未实现。铜傀儡携带物品、氧化
// 阶段与打蜡状态随 entities.json 持久化。1.21.11 的注册表没有
// minecraft:copper_button，因此不实现“发现铜按钮后按下”的行为，避免凭空
// 创建非原版方块。氧化/打蜡/刮削/雕像见本文件后半部分。
const (
	// copperGolemPickupRadius 是寻找掉落物的水平半径（格）。
	copperGolemPickupRadius = 16.0
	// copperGolemPickupReach 是真正收起物品的距离（格，三维欧氏距离）。
	copperGolemPickupReach = 1.25
	// copperGolemTargetTicks 是同一个不可达掉落物目标的最大追踪 tick。
	copperGolemTargetTicks = 200
	// copperGolemContainerRadius/Height 是箱子搜索的半径与垂直范围
	// （原版 32×8，这里取 16×8 的量级近似）。
	copperGolemContainerRadius = 16
	copperGolemContainerHeight = 8
	// copperGolemContainerReach 是开始投递的容器水平距离（格）。
	copperGolemContainerReach = 2.0
	// copperGolemSearchCooldownTicks 是两次容器扫描之间的间隔。
	copperGolemSearchCooldownTicks = 20
	// copperGolemPickupCooldownTicks 是投递成功后暂停拾取的 tick。
	copperGolemPickupCooldownTicks = 40
)

// pendingCopperPickup 是一次铜傀儡拾取，用于锁外广播拾取动画。
// removed 表示掉落物整堆已被取空，需要并入 Destroy 广播。
type pendingCopperPickup struct {
	itemID  int32
	mobID   int32
	dim     world.Dimension
	x, y, z float64
	count   int32
	removed bool
}

// pendingCopperDelivery 是一次待结算的铜傀儡投递。锁内只记录目标坐标与
// 携带物品快照；实际容器读写和实体状态更新在锁外完成。
type pendingCopperDelivery struct {
	mobID int32
	dim   world.Dimension
	pos   [3]int
	stack item.Stack
}

// copperGolemContainerBlock 报告方块名是否是铜傀儡可投递的容器。
// 原版 CopperGolem 在铜箱子与普通箱子/陷阱箱之间运输物品；这里包含
// 铜箱子的全部氧化/打蜡变体。
func copperGolemContainerBlock(name string) bool {
	switch name {
	case "minecraft:chest", "minecraft:trapped_chest":
		return true
	}
	return copperGolemCopperChestBlock(name)
}

// copperGolemCopperChestBlock 报告方块名是否是铜箱子（含氧化/打蜡变体）。
func copperGolemCopperChestBlock(name string) bool {
	switch name {
	case "minecraft:copper_chest", "minecraft:exposed_copper_chest",
		"minecraft:weathered_copper_chest", "minecraft:oxidized_copper_chest",
		"minecraft:waxed_copper_chest", "minecraft:waxed_exposed_copper_chest",
		"minecraft:waxed_weathered_copper_chest", "minecraft:waxed_oxidized_copper_chest":
		return true
	}
	return false
}

// copperGolemContainerDef 返回可投递容器的定义。普通箱子/陷阱箱已在
// resolveContainerDefs 中注册；铜箱子当前没有接入容器窗口，这里按需用
// 同一套注册表数据构造 27 格容器定义，使铜傀儡的投递走相同的库存事务。
// 1.21.11 的 block_entity_type 注册表没有独立的 copper_chest 条目（铜箱子
// 沿用 chest 方块实体类型），因此这里以 minecraft:chest 作为方块实体类型；
// 找不到注册表数据时返回 false，调用方保留携带物品。
func (s *Server) copperGolemContainerDef(name string) (*containerDef, bool) {
	if def, ok := s.containerDefs[name]; ok {
		return def, true
	}
	if !copperGolemCopperChestBlock(name) {
		return nil, false
	}
	return resolveContainerDef(name, "minecraft:chest", "minecraft:generic_9x3", "Copper Chest", 27)
}

// tickCopperGolem 推进铜傀儡的拾取/投递状态。返回 handled 表示本 tick
// 已由本函数接管（不需要回退到普通被动生物游荡），moved 表示位置已改变。
// 调用方必须持有 entityMu；投递事务只排队，由 tickMobs 解锁后结算。
func (s *Server) tickCopperGolem(w *world.World, m *mob, pickups *[]pendingCopperPickup,
	deliveries *[]pendingCopperDelivery, envs *[]mobEnvironment) (handled, moved bool) {
	if s == nil || w == nil || m == nil || m.Kind != mobCopperGolem || m.Dead {
		return false, false
	}
	if !s.itemsEnabled {
		return false, false
	}
	if m.CopperPickupCooldown > 0 {
		m.CopperPickupCooldown--
	}
	if m.CopperSearchCooldown > 0 {
		m.CopperSearchCooldown--
	}
	if !m.CopperHeld.IsEmpty() {
		return s.tickCopperGolemDelivery(w, m, deliveries)
	}
	return s.tickCopperGolemPickup(w, m, pickups, envs)
}

// tickCopperGolemPickup 为空手的铜傀儡寻找并走向掉落物。
// 调用方必须持有 entityMu。
func (s *Server) tickCopperGolemPickup(w *world.World, m *mob,
	pickups *[]pendingCopperPickup, envs *[]mobEnvironment) (handled, moved bool) {
	if m.CopperPickupCooldown > 0 {
		m.CopperTargetID = 0
		return true, false
	}
	var target *itemEntity
	if m.CopperTargetID != 0 {
		target = s.items[m.CopperTargetID]
		if target == nil || !copperGolemItemInRange(m, target) {
			m.CopperTargetID = 0
			m.CopperTargetTicks = 0
			target = nil
		} else {
			m.CopperTargetTicks++
			if m.CopperTargetTicks > copperGolemTargetTicks {
				m.CopperTargetID = 0
				m.CopperTargetTicks = 0
				m.CopperSearchCooldown = copperGolemSearchCooldownTicks
				return true, false
			}
		}
	}
	if target == nil {
		if m.CopperSearchCooldown > 0 {
			return false, false
		}
		target = s.nearestCopperGolemItemLocked(m)
		if target == nil {
			// 没有掉落物时短暂停止扫描，让铜傀儡回到普通游荡并避免
			// 每 tick 遍历 s.items。
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
			return false, false
		}
		m.CopperTargetID = target.ID
		m.CopperTargetTicks = 0
	}
	dx, dy, dz := target.X-m.X, target.Y-m.Y, target.Z-m.Z
	if dx*dx+dy*dy+dz*dz <= copperGolemPickupReach*copperGolemPickupReach {
		if target.PickupDelayTicks > 0 {
			return true, false
		}
		s.copperGolemCollectLocked(m, target, pickups, envs)
		return true, false
	}
	speed := mobKinds[mobCopperGolem].walkSpeed
	return true, s.navigateMob(w, m, target.X, target.Y, target.Z, speed)
}

// tickCopperGolemDelivery 让携带物品的铜傀儡走向目标箱子；到达后排队
// 一次投递事务。调用方必须持有 entityMu。
func (s *Server) tickCopperGolemDelivery(w *world.World, m *mob,
	deliveries *[]pendingCopperDelivery) (handled, moved bool) {
	if m.CopperDeliveryQueued {
		return true, false
	}
	if m.HasCopperContainer {
		state := w.BlockAtNoLoad(m.CopperContainer[0], m.CopperContainer[1], m.CopperContainer[2])
		name, ok := s.blockNameOf(state)
		if !ok || !copperGolemContainerBlock(name) {
			m.HasCopperContainer = false
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
			return true, false
		}
	}
	if !m.HasCopperContainer {
		if m.CopperSearchCooldown > 0 {
			return true, false
		}
		pos, ok := s.nearestCopperGolemContainerLocked(w, m)
		if !ok {
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
			return true, false
		}
		m.CopperContainer = pos
		m.HasCopperContainer = true
	}
	targetX := float64(m.CopperContainer[0]) + 0.5
	targetY := float64(m.CopperContainer[1])
	targetZ := float64(m.CopperContainer[2]) + 0.5
	distance := math.Hypot(targetX-m.X, targetZ-m.Z)
	if distance > copperGolemContainerReach || math.Abs(targetY-m.Y) > 2.0 {
		speed := mobKinds[mobCopperGolem].walkSpeed
		return true, s.navigateMob(w, m, targetX, targetY, targetZ, speed)
	}
	m.CopperDeliveryQueued = true
	*deliveries = append(*deliveries, pendingCopperDelivery{
		mobID: m.ID, dim: m.Dim, pos: m.CopperContainer, stack: m.CopperHeld,
	})
	return true, false
}

// nearestCopperGolemItemLocked 返回半径内最近的可拾取掉落物。
// 调用方必须持有 entityMu。
func (s *Server) nearestCopperGolemItemLocked(m *mob) *itemEntity {
	limit := copperGolemPickupRadius * copperGolemPickupRadius
	var nearest *itemEntity
	nearestDistance := limit
	for _, e := range s.items {
		if e == nil || e.Dim != m.Dim || e.Stack.IsEmpty() || e.PickupDelayTicks > 0 {
			continue
		}
		dx, dy, dz := e.X-m.X, e.Y-m.Y, e.Z-m.Z
		distance := dx*dx + dy*dy + dz*dz
		if distance > nearestDistance {
			continue
		}
		nearest, nearestDistance = e, distance
	}
	return nearest
}

// copperGolemItemInRange 报告掉落物是否仍是当前目标。
func copperGolemItemInRange(m *mob, target *itemEntity) bool {
	if m == nil || target == nil || target.Dim != m.Dim || target.Stack.IsEmpty() {
		return false
	}
	dx, dy, dz := target.X-m.X, target.Y-m.Y, target.Z-m.Z
	return dx*dx+dy*dy+dz*dz <= copperGolemPickupRadius*copperGolemPickupRadius
}

// copperGolemCollectLocked 从掉落物堆中取 1 件放入 CopperHeld，并排队
// 拾取动画；整堆取空时从 s.items 删除。调用方必须持有 entityMu。
func (s *Server) copperGolemCollectLocked(m *mob, target *itemEntity,
	pickups *[]pendingCopperPickup, envs *[]mobEnvironment) {
	held := target.Stack
	held.Count = 1
	m.CopperHeld = held
	m.CopperTargetID = 0
	m.CopperTargetTicks = 0
	target.Stack.Count--
	removed := target.Stack.Count <= 0
	if removed {
		delete(s.items, target.ID)
	} else {
		// 同一堆物品只少了 1 件：同步 Item 元数据，观察者能看到数量变化。
		*envs = append(*envs, mobEnvironment{
			dim: target.Dim, kind: mobCopperGolem, x: target.X, z: target.Z,
			packets: [][]byte{protocol.EncodeEntityMetadataItem(target.ID, target.Stack.AppendSlot(nil))},
		})
	}
	*pickups = append(*pickups, pendingCopperPickup{
		itemID: target.ID, mobID: m.ID, dim: target.Dim,
		x: target.X, y: target.Y, z: target.Z, count: 1, removed: removed,
	})
}

// nearestCopperGolemContainerLocked 在铜傀儡周围寻找最近的箱子/陷阱箱。
// 调用方必须持有 entityMu；扫描成本由 CopperSearchCooldown 限流。
func (s *Server) nearestCopperGolemContainerLocked(w *world.World, m *mob) ([3]int, bool) {
	if w == nil || m == nil {
		return [3]int{}, false
	}
	centerX := int(math.Floor(m.X))
	centerY := int(math.Floor(m.Y))
	centerZ := int(math.Floor(m.Z))
	bestDistance := float64(copperGolemContainerRadius*copperGolemContainerRadius + copperGolemContainerHeight*copperGolemContainerHeight)
	var best [3]int
	found := false
	for dx := -copperGolemContainerRadius; dx <= copperGolemContainerRadius; dx++ {
		for dy := -copperGolemContainerHeight; dy <= copperGolemContainerHeight; dy++ {
			for dz := -copperGolemContainerRadius; dz <= copperGolemContainerRadius; dz++ {
				x, y, z := centerX+dx, centerY+dy, centerZ+dz
				state := w.BlockAtNoLoad(x, y, z)
				if state == world.AirBlock {
					continue
				}
				name, ok := s.blockNameOf(state)
				if !ok || !copperGolemContainerBlock(name) {
					continue
				}
				distance := float64(dx*dx + dy*dy + dz*dz)
				if distance > bestDistance {
					continue
				}
				bestDistance = distance
				best = [3]int{x, y, z}
				found = true
			}
		}
	}
	return best, found
}

// deliverCopperHeld 在实体锁外结算一次投递：读取容器副本、插入、提交，
// 然后重新获取 entityMu 更新铜傀儡携带状态。容器已满/不可读时保留物品。
func (s *Server) deliverCopperHeld(d pendingCopperDelivery) {
	w := s.worldFor(d.dim)
	if w == nil {
		s.finishCopperDelivery(d, d.stack)
		return
	}
	state := w.BlockAtNoLoad(d.pos[0], d.pos[1], d.pos[2])
	name, ok := s.blockNameOf(state)
	def, known := s.copperGolemContainerDef(name)
	if !ok || !known || !copperGolemContainerBlock(name) {
		s.finishCopperDelivery(d, d.stack)
		return
	}
	target := s.acquireChestTarget(d.dim, d.pos, def, false)
	if target == nil {
		s.finishCopperDelivery(d, d.stack)
		return
	}
	remaining := target.insert(d.stack, "up")
	// 只要插入了任何数量就提交；单件携带时等价于“全部放入”，但保留
	// 部分合并路径的正确性，避免持有数量减少而容器未写回。
	if remaining.Count != d.stack.Count {
		target.commit()
	}
	target.close()
	s.finishCopperDelivery(d, remaining)
}

// finishCopperDelivery 把投递结果写回铜傀儡：全部放入时清空携带并进入
// 拾取冷却；容器满时保留原物品并稍后重新寻找容器。
func (s *Server) finishCopperDelivery(d pendingCopperDelivery, remaining item.Stack) {
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	m := s.mobs[d.mobID]
	if m == nil || m.Dead || m.Kind != mobCopperGolem {
		return
	}
	m.CopperDeliveryQueued = false
	// 只更新快照仍然匹配的携带物品，避免覆盖同一 tick 内的其它状态变化。
	if m.CopperHeld.IsEmpty() || m.CopperHeld.ItemID != d.stack.ItemID ||
		m.CopperHeld.Count != d.stack.Count {
		return
	}
	if remaining.IsEmpty() {
		m.CopperHeld = item.Empty()
		m.CopperPickupCooldown = copperGolemPickupCooldownTicks
		m.HasCopperContainer = false
		return
	}
	m.CopperHeld = remaining
	m.HasCopperContainer = false
	m.CopperSearchCooldown = copperGolemSearchCooldownTicks
}

// 铜傀儡氧化/打蜡/刮削/雕像。
//
// 对照 server-1.21.11.jar 的 CopperGolem 反编译结果：
//   - DATA_WEATHER_STATE 是第一个种类访问器，元数据索引 16，序列化器
//     WEATHERING_COPPER_STATE 的协议 ID 为 34，负载是 WeatherState 序号。
//   - next_weather_age == -1 表示尚未排程，-2 表示已打蜡；每次氧化间隔为
//     504000–552000 tick（约 7–7.67 小时）。完全氧化后每 tick 在“脚下
//     方块是空气”且 nextFloat() <= 0.0058 时转化为 oxidized 铜傀儡雕像。
//   - 原版没有单独的 waxed 实体元数据，打蜡只用 next_weather_age 的哨兵值
//     表示；因此这里只同步 weather_state，CopperWaxed 仅作为服务端状态。
const (
	copperGolemWeatherUnaffected uint8 = iota
	copperGolemWeatherExposed
	copperGolemWeatherWeathered
	copperGolemWeatherOxidized

	// copperGolemWeatherAtUnset / copperGolemWeatherAtWaxed 复刻原版
	// next_weather_age 的 -1/-2 哨兵值。
	copperGolemWeatherAtUnset int64 = -1
	copperGolemWeatherAtWaxed int64 = -2

	copperGolemWeatheringMinTicks  int64 = 504000
	copperGolemWeatheringSpanTicks int64 = 48000

	// copperGolemStatueChancePerMillion 是原版 0.0058 的百万分比近似
	// （nextFloat() <= 0.0058f）。
	copperGolemStatueChancePerMillion int64 = 5800
)

const (
	copperGolemOxidizedStatueBlock = "minecraft:oxidized_copper_golem_statue"
	copperGolemWaxOnSound          = "minecraft:item.honeycomb.wax_on"
	copperGolemWaxOffSound         = "minecraft:item.axe.wax_off"
	copperGolemScrapeSound         = "minecraft:item.axe.scrape"
	copperGolemBecomeStatueSound   = "minecraft:entity.copper_golem_become_statue"
)

// pendingCopperGolemStatue 是一次完全氧化后的雕像转化。锁内只记录位置与
// 朝向，写方块、广播方块更新与实体移除在 tickMobs 解锁后结算。
type pendingCopperGolemStatue struct {
	id      int32
	dim     world.Dimension
	x, y, z float64
	yaw     float32
}

// copperGolemWeatheringDelay 返回一次氧化所需 tick（原版
// RandomSource.nextInt(504000, 552000)）。
func (s *Server) copperGolemWeatheringDelay() int64 {
	return copperGolemWeatheringMinTicks +
		int64(s.nextRandom()%uint64(copperGolemWeatheringSpanTicks))
}

// tickCopperGolemWeathering 推进铜傀儡氧化；返回 true 表示本 tick 已转化为
// 雕像，调用方必须移除实体。调用方必须持有 entityMu。
//
// 完全氧化时不要求 next_weather_age 到期：原版在 weather_state == oxidized
// 的每个 tick 都会尝试转化，转化的前提是脚下方块为空气。
func (s *Server) tickCopperGolemWeathering(w *world.World, m *mob, now int64,
	envs *[]mobEnvironment, statues *[]pendingCopperGolemStatue) bool {
	if s == nil || m == nil || m.Kind != mobCopperGolem || m.Dead || m.CopperWaxed {
		return false
	}
	if m.CopperWeatherAt == copperGolemWeatherAtUnset {
		m.CopperWeatherAt = now + s.copperGolemWeatheringDelay()
		return false
	}
	if m.CopperWeatherState >= copperGolemWeatherOxidized {
		return s.tryCopperGolemStatue(w, m, statues)
	}
	if now < m.CopperWeatherAt {
		return false
	}
	m.CopperWeatherState++
	if m.CopperWeatherState >= copperGolemWeatherOxidized {
		// 与反编译实现一致：刚进入 oxidized 的这一 tick 不转化，下一 tick
		// 起每 tick 检查雕像概率；next_weather_age 的绝对值不再有意义。
		m.CopperWeatherAt = 0
	} else {
		m.CopperWeatherAt = now + s.copperGolemWeatheringDelay()
	}
	if envs != nil {
		*envs = append(*envs, mobEnvironment{
			dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
			packets: [][]byte{protocol.EncodeEntityMetadataWeatheringCopperState(
				m.ID, int32(m.CopperWeatherState))},
		})
	}
	return false
}

// tryCopperGolemStatue 执行原版 turnToStatue 的空气/概率判定，并把转化
// 排入锁外结算列表。调用方必须持有 entityMu。
func (s *Server) tryCopperGolemStatue(w *world.World, m *mob,
	statues *[]pendingCopperGolemStatue) bool {
	if w == nil || m == nil {
		return false
	}
	x, y, z := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if !w.ChunkLoaded(x, z) || w.BlockAtNoLoad(x, y, z) != world.AirBlock {
		return false
	}
	if s.nextRandom()%1_000_000 >= uint64(copperGolemStatueChancePerMillion) {
		return false
	}
	if statues == nil {
		return false
	}
	*statues = append(*statues, pendingCopperGolemStatue{
		id: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw,
	})
	return true
}

// copperGolemStatueState 返回 oxidized 铜傀儡雕像的状态 ID。
//
// blocks.json 的属性顺序为 copper_golem_pose（standing/sitting/running/star）
// → facing（north/south/west/east）→ waterlogged（true/false），默认状态是
// standing/north/waterlogged=false。gmcs 固定使用 standing 姿态，只按实体
// yaw 保留 facing（原版会随机选择四种姿态，这里不做随机化）。
func copperGolemStatueState(yaw float32) (uint16, bool) {
	base, ok := registry.BlockStateIDs[copperGolemOxidizedStatueBlock]
	if !ok {
		return 0, false
	}
	facing := horizontalFacingIndex(yawToFacing(yaw))
	return base + uint16(facing*2), true
}

// applyCopperGolemStatue 在实体锁外放置 oxidized 雕像、移除客户端跟踪并
// 播放原版 become_statue 音效。实体已在本 tick 的 Destroy 广播中移除。
func (s *Server) applyCopperGolemStatue(c pendingCopperGolemStatue) {
	w := s.worldFor(c.dim)
	if w == nil {
		return
	}
	x, y, z := int(math.Floor(c.x)), int(math.Floor(c.y)), int(math.Floor(c.z))
	state, ok := copperGolemStatueState(c.yaw)
	if !ok || !w.SetBlock(x, y, z, state) {
		return
	}
	s.untrackEntityEverywhere(c.id)
	s.broadcastBlockUpdate(c.dim, x, y, z, int32(state))
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", copperGolemBecomeStatueSound); ok {
		s.broadcastToNearby(c.dim, protocol.EncodeSoundEffect(
			sound, protocol.SoundCategoryBlock,
			float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, 0),
			float64(x)+0.5, float64(z)+0.5, s.playerSnapshot())
	}
}

// tryCopperGolemInteraction 处理手持蜜脾/斧头右键铜傀儡。返回 true 表示
// 交互已被本函数接管。创造模式不消耗蜜脾、不损耗斧头。
func (s *Server) tryCopperGolemInteraction(player *session, details protocol.InteractDetails) bool {
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	held := player.inventory.Get(handSlot)
	honeycomb := isItem(held, "minecraft:honeycomb")
	axe := registry.ItemInTag("minecraft:axes", held.ItemID)
	if !honeycomb && !axe {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Kind != mobCopperGolem || m.Dim != player.dimensionID() ||
		math.Hypot(px-m.X, pz-m.Z) > playerEntityInteractionRange(player) || math.Abs(py-m.Y) > 4 {
		s.entityMu.Unlock()
		return false
	}
	consumed := false
	damaged := false
	sound := ""
	var metadata []byte
	switch {
	case honeycomb:
		if !m.CopperWaxed {
			m.CopperWaxed = true
			m.CopperWeatherAt = copperGolemWeatherAtWaxed
			consumed = true
			sound = copperGolemWaxOnSound
		}
	case m.CopperWaxed:
		// 原版先除蜡，不降低氧化阶段。
		m.CopperWaxed = false
		m.CopperWeatherAt = copperGolemWeatherAtUnset
		damaged = true
		sound = copperGolemWaxOffSound
	case m.CopperWeatherState > copperGolemWeatherUnaffected:
		m.CopperWeatherState--
		m.CopperWeatherAt = copperGolemWeatherAtUnset
		damaged = true
		sound = copperGolemScrapeSound
		metadata = protocol.EncodeEntityMetadataWeatheringCopperState(
			m.ID, int32(m.CopperWeatherState))
	}
	id, dim, x, z := m.ID, m.Dim, m.X, m.Z
	s.entityMu.Unlock()

	if consumed && player.gameModeID() != uint8(config.GameModeCreative) {
		held.Count--
		if held.Count <= 0 {
			held = item.Empty()
		}
		player.inventory.Set(handSlot, held)
		player.syncInventorySlot(handSlot)
	}
	if damaged && player.gameModeID() != uint8(config.GameModeCreative) {
		player.damageInventoryItem(handSlot, 1)
		player.syncInventorySlot(handSlot)
	}
	if metadata != nil {
		s.broadcastToNearby(dim, metadata, x, z, s.playerSnapshot())
	}
	if sound != "" {
		if soundID, ok := registry.StaticEntryID("minecraft:sound_event", sound); ok {
			s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
				soundID, protocol.SoundCategoryNeutral, id, 1, 1, 0),
				x, z, s.playerSnapshot())
		}
	}
	return true
}
