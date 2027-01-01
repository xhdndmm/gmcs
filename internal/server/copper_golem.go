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

// 铜傀儡拾取与投递。
//
// 原版 1.21.11 的 CopperGolem 由 Brain 的 TransportItemsBetweenContainers
// 驱动（源谓词是 BlockTags.COPPER_CHESTS，目标谓词是 ChestBlock 或
// TrappedChestBlock）：
//   - 空手时走向最近的铜箱子，从首个非空槽取出 min(16, 堆叠数量)，
//     完成后携带该堆物品；
//   - 携带时走向 16 格内最近的箱子/陷阱箱（原版搜索半径 32×8×32，
//     这里缩小以降低方块扫描成本），靠近后按“空槽优先、同类合并”插入；
//   - 投递失败（容器已满/方块被移除/路径不可达）时保留携带物品，不销毁；
//   - 死亡时把携带物品掉回地面。
//
// 铜箱子已注册为玩家可打开的 27 格容器；铜傀儡通过 copperGolemContainerDef
// 复用同一容器定义，使铜箱子取物/投递走同一套库存事务。gmcs 仍保留
// “没有铜箱子时拾取掉落物”的旧近似路径，避免
// 无容器世界里铜傀儡完全不作为；掉落物路径只取 1 件，不是原版行为。
// 已实现 3 秒（60 tick）检查与开箱动画（Block Event 广播）；铜傀儡携带物品、氧化阶段与打蜡
// 状态随 entities.json 持久化。1.21.11 的注册表没有 minecraft:copper_button，
// 因此不实现“发现铜按钮后按下”的行为，避免凭空创建非原版方块。
// 氧化/打蜡/刮削/雕像/剪天线/雷击见本文件后半部分。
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
	// copperGolemSourceTakeLimit 对应原版 TransportItemsBetweenContainers
	// 从源容器取出时对单堆数量的上限（16）。
	copperGolemSourceTakeLimit = 16
	// copperGolemInspectTicks 对应原版 1.21.11 铜傀儡 3 秒（60 tick）检查/开箱动画时长。
	copperGolemInspectTicks = 60
)

// pendingCopperSource 是一次铜箱子取物。锁内只记录目标坐标；实际读取容器、
// 扣除物品与写回实体状态在 tickMobs 解锁后完成。
type pendingCopperSource struct {
	mobID int32
	dim   world.Dimension
	pos   [3]int
}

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

// pendingCopperScan 是一次移到 entityMu 锁外执行的铜傀儡容器 3D 方块扫描。
type pendingCopperScan struct {
	mobID       int32
	dim         world.Dimension
	x, y, z     float64
	forDelivery bool
}

// copperGolemContainerBlock 报告方块名是否属于铜傀儡可访问的容器家族。
// 它同时覆盖铜箱子（源）与箱子/陷阱箱（目标），供底层库存事务使用；
// AI 的投递目标选择必须使用 copperGolemDeliveryContainerBlock。
func copperGolemContainerBlock(name string) bool {
	return copperGolemDeliveryContainerBlock(name) || copperGolemCopperChestBlock(name)
}

// copperGolemDeliveryContainerBlock 对应反编译 CopperGolemAi 的
// TRANSPORT_ITEM_DESTINATION_BLOCK：只接受 ChestBlock 与 TrappedChestBlock，
// 不包含铜箱子。
func copperGolemDeliveryContainerBlock(name string) bool {
	return name == "minecraft:chest" || name == "minecraft:trapped_chest"
}

// copperChestNameSet 是铜箱子变体集合；与 resolveContainerDefs 的注册共用
// copperChestBlockNames，保证铜傀儡源谓词与玩家容器窗口覆盖同一批方块。
var copperChestNameSet = buildNameSet(copperChestBlockNames[:])

// copperGolemCopperChestBlock 报告方块名是否是铜箱子（含氧化/打蜡变体）。
func copperGolemCopperChestBlock(name string) bool {
	_, ok := copperChestNameSet[name]
	return ok
}

type copperGolemBlockStateSet struct {
	copperChest   [65536]bool
	deliveryChest [65536]bool
	anyContainer  [65536]bool
	air           [65536]bool
}

var copperGolemBlockStates = sync.OnceValue(func() *copperGolemBlockStateSet {
	set := &copperGolemBlockStateSet{}
	mark := func(dst *[65536]bool, name string) {
		if base, ok := registry.BlockStateIDs[name]; ok {
			if r, ok := registry.BlockStateRangeOf(base); ok {
				for st := int(r.Start); st <= int(r.End); st++ {
					dst[st] = true
				}
			} else {
				dst[base] = true
			}
		}
	}
	for _, name := range copperChestBlockNames {
		mark(&set.copperChest, name)
		mark(&set.anyContainer, name)
	}
	for _, name := range [2]string{"minecraft:chest", "minecraft:trapped_chest"} {
		mark(&set.deliveryChest, name)
		mark(&set.anyContainer, name)
	}
	for _, name := range [3]string{"minecraft:air", "minecraft:cave_air", "minecraft:void_air"} {
		mark(&set.air, name)
	}
	return set
})

var cachedCopperStatueRange = sync.OnceValues(func() (r registry.BlockStateRange, ok bool) {
	base, exists := registry.BlockStateIDs[copperGolemOxidizedStatueBlock]
	if !exists {
		return r, false
	}
	return registry.BlockStateRangeOf(base)
})

// copperGolemContainerDef 返回可访问容器（铜箱子源/箱子目标）的定义。
// 铜箱子已在 resolveContainerDefs 注册为 27 格容器（8 个变体共用一个定义，
// 与 ChestBlockEntity 一致）；这里保留按需构造的兜底，使注册表初始化顺序
// 不影响铜傀儡取物。1.21.11 的 block_entity_type 注册表没有独立的
// copper_chest 条目（反编译 CopperChestBlock 构造函数使用
// BlockEntityType.CHEST），因此以 minecraft:chest 作为方块实体类型；
// 找不到注册表数据时返回 false，调用方保留携带物品。
func (s *Server) copperGolemContainerDef(name string) (*containerDef, bool) {
	if def, ok := s.containerDefs[name]; ok {
		return def, true
	}
	if !copperGolemCopperChestBlock(name) {
		return nil, false
	}
	return resolveContainerDef(copperChestBlockName, "minecraft:chest", "minecraft:generic_9x3", "Chest", copperChestSlots)
}

// tickCopperGolem 推进铜傀儡的取物/投递状态。返回 handled 表示本 tick
// 已由本函数接管（不需要回退到普通被动生物游荡），moved 表示位置已改变。
// 调用方必须持有 entityMu；容器事务只排队，由 tickMobs 解锁后结算。
func (s *Server) tickCopperGolem(w *world.World, m *mob, pickups *[]pendingCopperPickup,
	sources *[]pendingCopperSource, deliveries *[]pendingCopperDelivery,
	envs *[]mobEnvironment) (handled, moved bool) {
	return s.tickCopperGolemWithScans(w, m, pickups, sources, deliveries, nil, envs)
}

func (s *Server) tickCopperGolemWithScans(w *world.World, m *mob, pickups *[]pendingCopperPickup,
	sources *[]pendingCopperSource, deliveries *[]pendingCopperDelivery,
	scans *[]pendingCopperScan, envs *[]mobEnvironment) (handled, moved bool) {
	if s == nil || w == nil || m == nil || m.Kind != mobCopperGolem || m.Dead {
		return false, false
	}
	if m.CopperPickupCooldown > 0 {
		m.CopperPickupCooldown--
	}
	if m.CopperSearchCooldown > 0 {
		m.CopperSearchCooldown--
	}
	if m.CopperInspectActive {
		if m.CopperInspectTicks > 0 {
			m.CopperInspectTicks--
		}
		if m.CopperInspectTicks <= 0 {
			m.CopperInspectActive = false
			if envs != nil && m.CopperInspectBlockID > 0 {
				closePkt := protocol.EncodeBlockAction(
					m.CopperInspectPos[0], m.CopperInspectPos[1], m.CopperInspectPos[2],
					1, 0, m.CopperInspectBlockID,
				)
				*envs = append(*envs, mobEnvironment{
					dim: m.Dim, x: float64(m.CopperInspectPos[0]) + 0.5, z: float64(m.CopperInspectPos[2]) + 0.5,
					packets: [][]byte{closePkt},
				})
			}
		}
	}
	if !m.CopperHeld.IsEmpty() {
		return s.tickCopperGolemDelivery(w, m, deliveries, scans)
	}
	return s.tickCopperGolemPickup(w, m, pickups, sources, scans, envs)
}

// tickCopperGolemPickup 为空手的铜傀儡寻找铜箱子源；没有铜箱子时保留
// 旧的掉落物拾取近似路径。调用方必须持有 entityMu。
func (s *Server) tickCopperGolemPickup(w *world.World, m *mob,
	pickups *[]pendingCopperPickup, sources *[]pendingCopperSource,
	scans *[]pendingCopperScan, envs *[]mobEnvironment) (handled, moved bool) {
	if m.CopperDeliveryQueued {
		return true, false
	}
	if m.CopperPickupCooldown > 0 {
		m.CopperTargetID = 0
		return true, false
	}
	if m.HasCopperContainer {
		state := w.BlockAtNoLoad(m.CopperContainer[0], m.CopperContainer[1], m.CopperContainer[2])
		name, ok := s.blockNameOf(state)
		if !ok || !copperGolemCopperChestBlock(name) {
			m.HasCopperContainer = false
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
		} else {
			return s.tickCopperGolemSourceApproach(w, m, sources)
		}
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
		// 原版源谓词是 BlockTags.COPPER_CHESTS；找到后优先于掉落物。
		// tickMobs 路径将大范围 3D 方块扫描移出 entityMu 临界区。
		if scans != nil {
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
			*scans = append(*scans, pendingCopperScan{
				mobID: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, forDelivery: false,
			})
		} else if pos, ok := s.nearestCopperGolemSourceLocked(w, m); ok {
			m.CopperContainer = pos
			m.HasCopperContainer = true
			return s.tickCopperGolemSourceApproach(w, m, sources)
		}
		if !s.itemsEnabled {
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
			return false, false
		}
		target = s.nearestCopperGolemItemLocked(m)
		if target == nil {
			// 没有容器/掉落物时短暂停止扫描，让铜傀儡回到普通游荡并避免
			// 每 tick 遍历 s.items 与方块扫描。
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

// tickCopperGolemSourceApproach 让铜傀儡走向当前铜箱子源，到达后排队
// 一次取物事务。调用方必须持有 entityMu。
func (s *Server) tickCopperGolemSourceApproach(w *world.World, m *mob,
	sources *[]pendingCopperSource) (handled, moved bool) {
	targetX := float64(m.CopperContainer[0]) + 0.5
	targetY := float64(m.CopperContainer[1])
	targetZ := float64(m.CopperContainer[2]) + 0.5
	distance := math.Hypot(targetX-m.X, targetZ-m.Z)
	if distance > copperGolemContainerReach || math.Abs(targetY-m.Y) > 2.0 {
		speed := mobKinds[mobCopperGolem].walkSpeed
		return true, s.navigateMob(w, m, targetX, targetY, targetZ, speed)
	}
	m.CopperDeliveryQueued = true
	*sources = append(*sources, pendingCopperSource{
		mobID: m.ID, dim: m.Dim, pos: m.CopperContainer,
	})
	return true, false
}

// tickCopperGolemDelivery 让携带物品的铜傀儡走向目标箱子；到达后排队
// 一次投递事务。调用方必须持有 entityMu。目标谓词排除铜箱子（原版
// TRANSPORT_ITEM_DESTINATION_BLOCK 只包含箱子/陷阱箱）。
func (s *Server) tickCopperGolemDelivery(w *world.World, m *mob,
	deliveries *[]pendingCopperDelivery, scans *[]pendingCopperScan) (handled, moved bool) {
	if m.CopperDeliveryQueued {
		return true, false
	}
	if m.HasCopperContainer {
		state := w.BlockAtNoLoad(m.CopperContainer[0], m.CopperContainer[1], m.CopperContainer[2])
		name, ok := s.blockNameOf(state)
		if !ok || !copperGolemDeliveryContainerBlock(name) {
			m.HasCopperContainer = false
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
			return true, false
		}
	}
	if !m.HasCopperContainer {
		if m.CopperSearchCooldown > 0 {
			return true, false
		}
		if scans != nil {
			m.CopperSearchCooldown = copperGolemSearchCooldownTicks
			*scans = append(*scans, pendingCopperScan{
				mobID: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, forDelivery: true,
			})
			return true, false
		}
		pos, ok := s.nearestCopperGolemDestinationLocked(w, m)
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

// nearestCopperGolemContainerLocked 在铜傀儡周围寻找最近的任一容器家族
// 方块（铜箱子或箱子/陷阱箱）。保留给底层调用与 F20 兼容测试；AI 的
// 投递目标选择使用 nearestCopperGolemDestinationLocked。
// 调用方必须持有 entityMu；扫描成本由 CopperSearchCooldown 限流。
func (s *Server) nearestCopperGolemContainerLocked(w *world.World, m *mob) ([3]int, bool) {
	if m == nil {
		return [3]int{}, false
	}
	return s.nearestCopperGolemBlockBySet(w, m.X, m.Y, m.Z, &copperGolemBlockStates().anyContainer)
}

// nearestCopperGolemSourceLocked 寻找最近的铜箱子源（含所有氧化/打蜡变体）。
func (s *Server) nearestCopperGolemSourceLocked(w *world.World, m *mob) ([3]int, bool) {
	if m == nil {
		return [3]int{}, false
	}
	return s.nearestCopperGolemBlockBySet(w, m.X, m.Y, m.Z, &copperGolemBlockStates().copperChest)
}

// nearestCopperGolemDestinationLocked 寻找最近的箱子/陷阱箱投递目标。
func (s *Server) nearestCopperGolemDestinationLocked(w *world.World, m *mob) ([3]int, bool) {
	if m == nil {
		return [3]int{}, false
	}
	return s.nearestCopperGolemBlockBySet(w, m.X, m.Y, m.Z, &copperGolemBlockStates().deliveryChest)
}

// nearestCopperGolemBlockLocked 扫描铜傀儡周围的方块并返回匹配 match 的
// 最近位置。调用方必须持有 entityMu。
func (s *Server) nearestCopperGolemBlockLocked(w *world.World, m *mob,
	match func(string) bool) ([3]int, bool) {
	if m == nil {
		return [3]int{}, false
	}
	return s.nearestCopperGolemBlock(w, m.X, m.Y, m.Z, match)
}

// nearestCopperGolemBlockBySet 使用缓存的 uint16 状态位图和 LoadedColumn 扫描最近容器方块。
func (s *Server) nearestCopperGolemBlockBySet(w *world.World, x, y, z float64,
	set *[65536]bool) ([3]int, bool) {
	if w == nil || set == nil {
		return [3]int{}, false
	}
	centerX := int(math.Floor(x))
	centerY := int(math.Floor(y))
	centerZ := int(math.Floor(z))
	bestDistSq := copperGolemContainerRadius*copperGolemContainerRadius + copperGolemContainerHeight*copperGolemContainerHeight
	var best [3]int
	found := false

	var col [copperGolemContainerHeight*2 + 1]uint16
	yMin := centerY - copperGolemContainerHeight
	yMax := centerY + copperGolemContainerHeight
	for dx := -copperGolemContainerRadius; dx <= copperGolemContainerRadius; dx++ {
		dx2 := dx * dx
		if dx2 > bestDistSq {
			continue
		}
		bx := centerX + dx
		for dz := -copperGolemContainerRadius; dz <= copperGolemContainerRadius; dz++ {
			dxz2 := dx2 + dz*dz
			if dxz2 > bestDistSq {
				continue
			}
			bz := centerZ + dz
			n := w.LoadedColumn(bx, yMin, yMax, bz, col[:])
			for i := 0; i < n; i++ {
				state := col[i]
				if state == world.AirBlock || !set[state] {
					continue
				}
				dy := i - copperGolemContainerHeight
				distSq := dxz2 + dy*dy
				if distSq > bestDistSq {
					continue
				}
				bestDistSq = distSq
				best = [3]int{bx, yMin + i, bz}
				found = true
			}
		}
	}
	return best, found
}

// nearestCopperGolemBlock 在不依赖 entityMu 的前提下扫描 (x,y,z) 周围匹配 match 的最近方块。
func (s *Server) nearestCopperGolemBlock(w *world.World, x, y, z float64,
	match func(string) bool) ([3]int, bool) {
	if w == nil || match == nil {
		return [3]int{}, false
	}
	centerX := int(math.Floor(x))
	centerY := int(math.Floor(y))
	centerZ := int(math.Floor(z))
	bestDistSq := copperGolemContainerRadius*copperGolemContainerRadius + copperGolemContainerHeight*copperGolemContainerHeight
	var best [3]int
	found := false

	var col [copperGolemContainerHeight*2 + 1]uint16
	yMin := centerY - copperGolemContainerHeight
	yMax := centerY + copperGolemContainerHeight
	for dx := -copperGolemContainerRadius; dx <= copperGolemContainerRadius; dx++ {
		dx2 := dx * dx
		if dx2 > bestDistSq {
			continue
		}
		bx := centerX + dx
		for dz := -copperGolemContainerRadius; dz <= copperGolemContainerRadius; dz++ {
			dxz2 := dx2 + dz*dz
			if dxz2 > bestDistSq {
				continue
			}
			bz := centerZ + dz
			n := w.LoadedColumn(bx, yMin, yMax, bz, col[:])
			for i := 0; i < n; i++ {
				state := col[i]
				if state == world.AirBlock {
					continue
				}
				name, ok := s.blockNameOf(state)
				if !ok || !match(name) {
					continue
				}
				dy := i - copperGolemContainerHeight
				distSq := dxz2 + dy*dy
				if distSq > bestDistSq {
					continue
				}
				bestDistSq = distSq
				best = [3]int{bx, yMin + i, bz}
				found = true
			}
		}
	}
	return best, found
}

// resolveCopperScan 在 entityMu 锁外执行 3D 容器方块扫描，再短锁回写目标坐标。
func (s *Server) resolveCopperScan(scan pendingCopperScan) {
	w := s.worldFor(scan.dim)
	if w == nil {
		return
	}
	set := &copperGolemBlockStates().copperChest
	if scan.forDelivery {
		set = &copperGolemBlockStates().deliveryChest
	}
	pos, ok := s.nearestCopperGolemBlockBySet(w, scan.x, scan.y, scan.z, set)
	if !ok {
		return
	}
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	m := s.mobs[scan.mobID]
	if m == nil || m.Dead || m.Kind != mobCopperGolem || m.Dim != scan.dim || m.HasCopperContainer {
		return
	}
	if scan.forDelivery != !m.CopperHeld.IsEmpty() {
		return
	}
	m.CopperContainer = pos
	m.HasCopperContainer = true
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
	s.startCopperGolemChestInspect(d.mobID, d.dim, d.pos, name)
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

// takeCopperFromChest 在实体锁外结算一次铜箱子取物：读取首个非空槽，
// 取出 min(16, 堆叠数量)，提交后把物品写入铜傀儡的携带状态。源方块已被
// 移除/不是铜箱子或容器不可读时按“没取到”处理，不消耗物品。
func (s *Server) takeCopperFromChest(d pendingCopperSource) {
	w := s.worldFor(d.dim)
	if w == nil {
		s.finishCopperGolemSource(d, item.Empty())
		return
	}
	state := w.BlockAtNoLoad(d.pos[0], d.pos[1], d.pos[2])
	name, ok := s.blockNameOf(state)
	if !ok || !copperGolemCopperChestBlock(name) {
		s.finishCopperGolemSource(d, item.Empty())
		return
	}
	def, known := s.copperGolemContainerDef(name)
	if !known {
		s.finishCopperGolemSource(d, item.Empty())
		return
	}
	target := s.acquireChestTarget(d.dim, d.pos, def, false)
	if target == nil {
		s.finishCopperGolemSource(d, item.Empty())
		return
	}
	for i := range target.items {
		if target.items[i].IsEmpty() {
			continue
		}
		taken := target.items[i]
		if taken.Count > copperGolemSourceTakeLimit {
			taken.Count = copperGolemSourceTakeLimit
		}
		target.items[i].Count -= taken.Count
		if target.items[i].Count <= 0 {
			target.items[i] = item.Empty()
		}
		target.markTouched(i)
		target.commit()
		target.close()
		s.startCopperGolemChestInspect(d.mobID, d.dim, d.pos, name)
		s.finishCopperGolemSource(d, taken)
		return
	}
	target.close()
	s.startCopperGolemChestInspect(d.mobID, d.dim, d.pos, name)
	s.finishCopperGolemSource(d, item.Empty())
}

// finishCopperGolemSource 把取物结果写回铜傀儡：取到物品时清空源目标，
// 下一 tick 进入投递；空箱子只进入短暂扫描冷却。若铜傀儡在事务期间死亡/
// 已携带其它物品，把刚取出的物品掉回源箱子位置，避免静默丢失。
func (s *Server) finishCopperGolemSource(d pendingCopperSource, taken item.Stack) {
	s.entityMu.Lock()
	m := s.mobs[d.mobID]
	if m != nil && m.Kind == mobCopperGolem && !m.Dead {
		m.CopperDeliveryQueued = false
		m.HasCopperContainer = false
	}
	if m == nil || m.Dead || m.Kind != mobCopperGolem || !m.CopperHeld.IsEmpty() {
		s.entityMu.Unlock()
		if !taken.IsEmpty() {
			s.spawnItem(d.dim, taken, float64(d.pos[0])+0.5, float64(d.pos[1])+0.5,
				float64(d.pos[2])+0.5, 0, 0, 0, 0)
		}
		return
	}
	if taken.IsEmpty() {
		m.CopperSearchCooldown = copperGolemSearchCooldownTicks
		s.entityMu.Unlock()
		return
	}
	m.CopperHeld = taken
	s.entityMu.Unlock()
}

// 铜傀儡氧化/打蜡/刮削/雕像。
//
// 对照 server-1.21.11.jar 的 CopperGolem 反编译结果：
//
// 雕像的自定义名称未复刻：原版 turnToStatue 把 golem.getCustomName() 写进
// CopperGolemStatueBlockEntity 的 DataComponentMap（components/custom_name），
// 而 gmcs 的 world.BlockEntity 没有组件字段；增加字段会改变区块存档格式，
// 超出本批允许的修改范围。姿态、facing 与 waterlogged 已按方块属性编码。
//   - DATA_WEATHER_STATE 是第一个种类访问器，元数据索引 16，序列化器
//     WEATHERING_COPPER_STATE 的协议 ID 为 34，负载是 WeatherState 序号。
//   - next_weather_age == -1 表示尚未排程，-2 表示已打蜡；每次氧化间隔为
//     504000–552000 tick（约 7–7.67 小时）。完全氧化后每 tick 在“脚下
//     方块是空气”且 nextFloat() <= 0.0058 时转化为 oxidized 铜傀儡雕像。
//   - thunderHit 先执行 LivingEntity.thunderHit（伤害/着火由 lightning.go
//     结算），再在“新闪电 UUID 且 weather_state != unaffected”时把
//     next_weather_age 置为 -1，并强制同步一次 weather_state。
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
	// 反编译的 CopperGolem.mobInteract 在除蜡与刮削两个分支都播放
	// SoundEvents.AXE_SCRAPE；AXE_WAX_OFF 只用于方块除蜡。
	copperGolemWaxOffSound       = "minecraft:item.axe.scrape"
	copperGolemScrapeSound       = "minecraft:item.axe.scrape"
	copperGolemShearSound        = "minecraft:entity.copper_golem_shear"
	copperGolemBecomeStatueSound = "minecraft:entity.copper_golem_become_statue"
)

// copperGolemStatuePose 对应 CopperGolemStatueBlock.Pose 的枚举序号
// （standing=0、sitting=1、running=2、star=3）。
type copperGolemStatuePose uint8

const (
	copperGolemStatuePoseStanding copperGolemStatuePose = iota
	copperGolemStatuePoseSitting
	copperGolemStatuePoseRunning
	copperGolemStatuePoseStar
	copperGolemStatuePoseCount
)

// pendingCopperGolemStatue 是一次完全氧化后的雕像转化。锁内只记录位置、
// 朝向与随机姿态；写方块、广播方块更新与实体移除在 tickMobs 解锁后结算。
type pendingCopperGolemStatue struct {
	id      int32
	dim     world.Dimension
	x, y, z float64
	yaw     float32
	pose    copperGolemStatuePose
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
	if s == nil || m == nil || m.Kind != mobCopperGolem || m.Dead {
		return false
	}
	// thunderHit：新闪电命中且已氧化时，把 next_weather_age 重置为未排程
	// 并强制同步当前 weather_state。原版不检查 -2，因此打蜡状态也会被
	// 雷击清除（-2 只是 next_weather_age 的哨兵，不是独立字段）。
	if s.copperGolemStruckByLightningLocked(m) &&
		m.CopperWeatherState != copperGolemWeatherUnaffected {
		m.CopperWaxed = false
		m.CopperWeatherAt = copperGolemWeatherAtUnset
		if envs != nil {
			*envs = append(*envs, mobEnvironment{
				dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
				packets: [][]byte{protocol.EncodeEntityMetadataWeatheringCopperState(
					m.ID, int32(m.CopperWeatherState))},
			})
		}
	}
	if m.CopperWaxed {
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

// copperGolemStruckByLightningLocked 检查本 tick 是否有尚未处理过的闪电
// 命中铜傀儡。LightningBolt 的伤害/着火已在 lightning.go 的
// damageEntitiesInLightning 中结算；这里只复刻 CopperGolem.thunderHit 的
// 额外计时器重置部分。调用方必须持有 entityMu。
func (s *Server) copperGolemStruckByLightningLocked(m *mob) bool {
	if len(s.lightningBolts) == 0 {
		return false
	}
	for id, bolt := range s.lightningBolts {
		if bolt == nil || id == m.CopperLightningBoltID || bolt.Dim != m.Dim {
			continue
		}
		if math.Abs(m.X-bolt.X) > lightningHorizontalRadius+0.5 ||
			math.Abs(m.Z-bolt.Z) > lightningHorizontalRadius+0.5 {
			continue
		}
		if m.Y < bolt.Y-lightningVerticalRadius || m.Y > bolt.Y+lightningVerticalRadius {
			continue
		}
		m.CopperLightningBoltID = id
		return true
	}
	return false
}

// copperGolemBlockIsAir 对应 BlockState.isAir()：普通空气、洞穴空气与
// 虚空空气都算空气；水/其它方块不算。
func copperGolemBlockIsAir(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	return copperGolemBlockStates().air[state]
}

// copperGolemStatueCanPlaceAt 报告 turnToStatue 是否能在该脚部位置放置雕像。
// 原版要求区块已加载且该位置方块是空气；水/其它方块都会阻止转化。
func copperGolemStatueCanPlaceAt(w *world.World, x, y, z int) bool {
	return w != nil && w.ChunkLoaded(x, z) && copperGolemBlockIsAir(w.BlockAtNoLoad(x, y, z))
}

// tryCopperGolemStatue 执行原版 turnToStatue 的空气/概率判定，并把转化
// 排入锁外结算列表。姿态由原版 Pose.values()[random.nextInt(4)] 随机选择。
// 调用方必须持有 entityMu。
func (s *Server) tryCopperGolemStatue(w *world.World, m *mob,
	statues *[]pendingCopperGolemStatue) bool {
	if w == nil || m == nil {
		return false
	}
	x, y, z := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if !copperGolemStatueCanPlaceAt(w, x, y, z) {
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
		pose: copperGolemStatuePose(s.nextRandom() % uint64(copperGolemStatuePoseCount)),
	})
	return true
}

// copperGolemStatueState 返回 oxidized 铜傀儡雕像的状态 ID。
//
// CopperGolemStatueBlock.createBlockStateDefinition 的属性插入顺序是
// facing（north/south/west/east）→ pose（standing/sitting/running/star）
// → waterlogged（true/false）；布尔属性值为 true/false 两颗状态。
// 因此状态 = 方块区间起点 + facing*8 + pose*2 + (waterlogged ? 0 : 1)。
// BlockStateIDs 保存的是默认状态（north/standing/false），不能直接当起点。
func copperGolemStatueState(yaw float32, pose copperGolemStatuePose, waterlogged bool) (uint16, bool) {
	rangeOf, ok := cachedCopperStatueRange()
	if !ok {
		return 0, false
	}
	if pose >= copperGolemStatuePoseCount {
		return 0, false
	}
	facing := horizontalFacingIndex(yawToFacing(yaw))
	state := rangeOf.Start + uint16(facing*8) + uint16(pose)*2
	if !waterlogged {
		state++
	}
	if state < rangeOf.Start || state > rangeOf.End {
		return 0, false
	}
	return state, true
}

// applyCopperGolemStatue 在实体锁外放置 oxidized 雕像、移除客户端跟踪并
// 播放原版 become_statue 音效。实体已在本 tick 的 Destroy 广播中移除。
func (s *Server) applyCopperGolemStatue(c pendingCopperGolemStatue) {
	w := s.worldFor(c.dim)
	if w == nil {
		return
	}
	x, y, z := int(math.Floor(c.x)), int(math.Floor(c.y)), int(math.Floor(c.z))
	state, ok := copperGolemStatueState(c.yaw, c.pose, false)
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

// copperGolemReadyForShearing 对应反编译的 CopperGolem.readyForShearing：
// 只有站在 #minecraft:lightning_rods 方块上时才能用剪刀取天线。gmcs 没有
// onGround 字段，用脚下方块是否为避雷针家族近似。
func (s *Server) copperGolemReadyForShearing(w *world.World, m *mob) bool {
	if w == nil || m == nil {
		return false
	}
	x := int(math.Floor(m.X))
	y := int(math.Floor(m.Y)) - 1
	z := int(math.Floor(m.Z))
	return w.ChunkLoaded(x, z) && isLightningRodState(w.BlockAtNoLoad(x, y, z))
}

// tryCopperGolemInteraction 处理手持蜜脾/斧头/剪刀右键铜傀儡。返回 true
// 表示交互已被本函数接管。创造模式不消耗蜜脾、不损耗工具。
//
// 反编译 CopperGolem.mobInteract 的分支顺序：蜜脾打蜡（next_weather_age
// != -2）→ 斧头除蜡（-2）→ 斧头刮削（weather_state != unaffected）→
// 剪刀剪天线（readyForShearing 时）。
func (s *Server) tryCopperGolemInteraction(player *session, details protocol.InteractDetails) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	handSlot := player.selectedHotbarSlot()
	if details.Hand == 1 {
		handSlot = item.SlotOffhand
	}
	held := player.inventory.Get(handSlot)
	honeycomb := isItem(held, "minecraft:honeycomb")
	axe := registry.ItemInTag("minecraft:axes", held.ItemID)
	shears := isItem(held, "minecraft:shears")
	if !honeycomb && !axe && !shears {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	interactionWorld := s.worldFor(player.dimensionID())
	s.entityMu.Lock()
	m := s.mobs[details.TargetID]
	if m == nil || m.Dead || m.Kind != mobCopperGolem || m.Dim != player.dimensionID() ||
		math.Hypot(px-m.X, pz-m.Z) > playerEntityInteractionRange(player) || math.Abs(py-m.Y) > 4 {
		s.entityMu.Unlock()
		return false
	}
	prevWaxed := m.CopperWaxed
	prevWeatherAt := m.CopperWeatherAt
	prevWeatherState := m.CopperWeatherState
	consumed := false
	damaged := false
	sound := ""
	worldEvent := int32(0)
	category := int32(protocol.SoundCategoryNeutral)
	var metadata []byte
	switch {
	case shears:
		if !s.copperGolemReadyForShearing(interactionWorld, m) {
			s.entityMu.Unlock()
			return false
		}
		damaged = true
		sound = copperGolemShearSound
		category = protocol.SoundCategoryPlayer
	case honeycomb:
		if !m.CopperWaxed {
			m.CopperWaxed = true
			m.CopperWeatherAt = copperGolemWeatherAtWaxed
			consumed = true
			sound = copperGolemWaxOnSound
			// 原版 LevelEvent 3003：打蜡粒子。
			worldEvent = 3003
		}
	case m.CopperWaxed:
		// 原版先除蜡，不降低氧化阶段。
		m.CopperWaxed = false
		m.CopperWeatherAt = copperGolemWeatherAtUnset
		damaged = true
		sound = copperGolemWaxOffSound
		// 原版 LevelEvent 3004：除蜡粒子。
		worldEvent = 3004
	case m.CopperWeatherState > copperGolemWeatherUnaffected:
		m.CopperWeatherState--
		m.CopperWeatherAt = copperGolemWeatherAtUnset
		damaged = true
		sound = copperGolemScrapeSound
		// 原版 LevelEvent 3005：刮削粒子。
		worldEvent = 3005
		metadata = protocol.EncodeEntityMetadataWeatheringCopperState(
			m.ID, int32(m.CopperWeatherState))
	}
	id, dim, x, y, z := m.ID, m.Dim, m.X, m.Y, m.Z
	s.entityMu.Unlock()

	revert := func() {
		s.entityMu.Lock()
		if cur := s.mobs[id]; cur != nil && !cur.Dead && cur.Kind == mobCopperGolem {
			cur.CopperWaxed = prevWaxed
			cur.CopperWeatherAt = prevWeatherAt
			cur.CopperWeatherState = prevWeatherState
		}
		s.entityMu.Unlock()
	}
	if consumed && player.gameModeID() != uint8(config.GameModeCreative) {
		if _, ok := player.inventory.ConsumeMatching(handSlot, held.ItemID, 1); !ok {
			revert()
			return false
		}
		player.syncInventorySlot(handSlot)
	}
	if damaged && player.gameModeID() != uint8(config.GameModeCreative) {
		if !player.damageInventoryItemMatching(handSlot, 1, func(cur item.Stack) bool {
			return cur.ItemID == held.ItemID
		}) {
			revert()
			return false
		}
		player.syncInventorySlot(handSlot)
	}
	if metadata != nil {
		s.broadcastToNearby(dim, metadata, x, z, s.playerSnapshot())
	}
	if worldEvent != 0 {
		s.broadcastToNearby(dim, protocol.EncodeWorldEvent(
			worldEvent, int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)), 0, false),
			x, z, s.playerSnapshot())
	}
	if sound != "" {
		if soundID, ok := registry.StaticEntryID("minecraft:sound_event", sound); ok {
			s.broadcastToNearby(dim, protocol.EncodeEntitySoundEffect(
				soundID, category, id, 1, 1, 0),
				x, z, s.playerSnapshot())
		}
	}
	return true
}

// startCopperGolemChestInspect 广播箱子打开动画（Block Action paramA=1, paramB=1）
// 并为铜傀儡启动 3 秒（60 tick）检查计时，倒计时结束时自动关闭箱盖。
func (s *Server) startCopperGolemChestInspect(mobID int32, dim world.Dimension, pos [3]int, blockName string) {
	blockID, ok := registry.StaticEntryID("minecraft:block", blockName)
	if !ok {
		return
	}
	s.entityMu.Lock()
	if m := s.mobs[mobID]; m != nil && !m.Dead && m.Kind == mobCopperGolem {
		m.CopperInspectActive = true
		m.CopperInspectTicks = copperGolemInspectTicks
		m.CopperInspectPos = pos
		m.CopperInspectBlockID = blockID
	}
	s.entityMu.Unlock()
	openPkt := protocol.EncodeBlockAction(pos[0], pos[1], pos[2], 1, 1, blockID)
	s.writeToNearbyPlayers(openPkt, dim, float64(pos[0])+0.5, float64(pos[2])+0.5, nil)
}
