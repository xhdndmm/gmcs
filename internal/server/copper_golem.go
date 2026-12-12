//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 铜傀儡拾取与投递。
//
// 原版 1.21.11 的 CopperGolem 由 Brain 的 TransportItemsBetweenContainers
// 驱动：从铜箱子取出最多 16 件物品，再走到附近空箱子/装有同类物品的木箱
// 或陷阱箱投递。gmcs 没有铜箱子方块实现，按本批需求实现掉落物版本：
//   - 空手时寻找 16 格内最近、已过拾取延迟的掉落物，靠近后只取 1 件
//     （物品堆剩余部分保留在地面）；
//   - 携带时寻找 16 格内的箱子/陷阱箱（原版搜索半径 32×8×32，这里缩小
//     以降低方块扫描成本），靠近后按“空槽优先、同类合并”插入；
//   - 投递失败（容器已满/方块被移除/路径不可达）时保留携带物品，不销毁；
//   - 死亡时把携带物品掉回地面。
//
// 原版的 3 秒检查动画、开箱动画、氧化/雕像与铜箱子来源均未实现；
// CopperHeld 等状态只保存在内存中，不写入 entities.json。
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
// 本实现只支持箱子与陷阱箱（任务要求的最小集合）。
func copperGolemContainerBlock(name string) bool {
	return name == "minecraft:chest" || name == "minecraft:trapped_chest"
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
	def, known := s.containerDefs[name]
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
