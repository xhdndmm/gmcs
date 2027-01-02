//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 掉落物（物品实体）：Q 键丢弃、死亡掉落、重力/滑动/水面漂浮、周期合并、
// 拾取与过期消失。
//
// 实现说明（与限制见 docs/TODO.md）：
//   - 逐轴 AABB 碰撞（0.25×0.25×0.25，与原版 ItemEntity 尺寸一致），
//     按 Y→X→Z 顺序推进并在碰撞处停下；
//   - 合并为周期性（每 4 tick、0.5 格内、需视线可通），合并时保留两者中
//     较长的拾取延迟与较短的存在时间；
//   - 水/岩浆/火/仙人掌会改变或销毁掉落物（岩浆/火/仙人掌销毁）；
//   - 掉入虚空（远低于世界底部）直接移除；
//   - 速度不持久化（重启后掉落物停在保存位置）。
const (
	// itemEntityTypeName 是掉落物的实体类型（静态注册表 minecraft:entity_type）。
	itemEntityTypeName = "minecraft:item"
	// itemPickupDelayMining 是挖掘/生物掉落物的拾取延迟（10 tick，与原版一致）。
	itemPickupDelayMining = 10
	// itemPickupDelayPlayer 是玩家丢弃/死亡掉落的拾取延迟（40 tick = 2 秒）。
	itemPickupDelayPlayer = 40
	// itemDespawnTicks 是掉落物的存活时间（6000 tick = 5 分钟）。
	itemDespawnTicks = 6000
	// itemGravityPerTick 是每 tick 的重力速度增量（方块/tick）。
	itemGravityPerTick = 0.04
	// itemAirDrag 是空中每 tick 的水平速度衰减（原版 air friction 0.98）
	// 与垂直速度衰减（原版每 tick y ×0.98）。
	itemAirDrag = 0.98
	// itemGroundFriction 是落地时脚下方块的默认摩擦系数
	// （原版 slipperiness，普通方块 0.6）。
	itemGroundFriction = 0.6
	// itemMinVelocity 是水平速度归零阈值（方块/tick）。
	itemMinVelocity = 0.001
	// itemPickupRange 是可拾取的水平距离（方块）。
	itemPickupRange = 1.0
	// itemPickupVerticalRange 是可拾取的垂直距离（方块）。
	itemPickupVerticalRange = 1.5
	// itemMergeRange 是周期合并的检查距离（方块）。
	itemMergeRange = 0.5
	// itemMergeIntervalMoving 是跨方块边界移动时的合并检查间隔（原版 tickCount % 2）。
	itemMergeIntervalMoving = 2
	// itemMergeIntervalStationary 是静止时的合并检查间隔（原版 tickCount % 40）。
	itemMergeIntervalStationary = 40
	// itemWaterDrag 是水中每 tick 的水平速度衰减（原版 ItemEntity.u() ×0.99）。
	itemWaterDrag = 0.99
	// itemWaterBuoyancy 是水中每 tick 的向上速度增量（原版 5.0E-4，仅当垂直速度
	// 低于 itemWaterBuoyancyThreshold 时累加）。
	itemWaterBuoyancy = 5.0e-4
	// itemWaterBuoyancyThreshold 是水中浮力提速的速度阈值（原版 0.06）。
	itemWaterBuoyancyThreshold = 0.06
	// itemBubbleRiseAccel / itemBubbleSinkAccel 是气泡柱每 tick 的竖直加速度
	// （方块/tick），itemBubbleRiseMax / itemBubbleSinkMax 是柱内竖直速度上限。
	// 对应原版 ItemEntity.onInsideBubbleColumn 的量级近似（灵魂沙上推、
	// 岩浆块下拽），未与原版反编译源码逐值对拍。
	itemBubbleRiseAccel = 0.05
	itemBubbleSinkAccel = 0.06
	itemBubbleRiseMax   = 0.4
	itemBubbleSinkMax   = 0.6
	// 掉落物碰撞盒（与原版 ItemEntity 一致：0.25 见方）。
	itemHalfWidth = 0.125
	itemHeight    = 0.25
)

// itemEntity 是一个掉落物。字段由 Server.entityMu 保护。
type itemEntity struct {
	ID    int32
	UUID  [16]byte
	Stack item.Stack
	// Dim 是该掉落物所在维度（下界传送门跨维度传送时更新）。
	Dim world.Dimension

	X, Y, Z          float64
	VelX, VelY, VelZ float64

	// AgeTicks 是存活时间；达到 itemDespawnTicks 后消失。
	AgeTicks int
	// PickupDelayTicks 是剩余不可拾取时间。
	PickupDelayTicks int
	// PortalCooldown 是跨维度传送后的冷却剩余 tick；PortalTicks 是在下界
	// 传送门方块内连续停留的 tick，达到 entityPortalDelayTicks 后传送
	// （非玩家实体的近似实现，见 portals.go）。
	PortalCooldown int
	PortalTicks    int
}

// resolveItemRegistryIDs 解析掉落物需要的注册表 ID；缺项时禁用掉落物系统
// （与生物系统一致：宁可不启用，也不发送错误的协议数据）。
func (s *Server) resolveItemRegistryIDs() {
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", itemEntityTypeName)
	if !ok {
		slog.Warn("缺少物品实体类型注册表项，掉落物系统已禁用")
		return
	}
	sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.item.pickup")
	if !ok {
		slog.Warn("缺少拾取音效注册表项，掉落物系统已禁用")
		return
	}
	s.itemTypeID = typeID
	s.soundItemPickup = sound
	s.itemsEnabled = true
}

// spawnItem 生成一个掉落物：向所在维度的玩家广播 Add Entity 与 Item 元数据。
// pickupDelay 为可拾取延迟（tick）。dim 是掉落物所在维度。
const maxItemEntities = 8192

func (s *Server) spawnItem(dim world.Dimension, stack item.Stack, x, y, z, vx, vy, vz float64, pickupDelay int) *itemEntity {
	if !s.itemsEnabled || stack.IsEmpty() {
		return nil
	}
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) ||
		!finiteFloat(vx) || !finiteFloat(vy) || !finiteFloat(vz) {
		return nil
	}
	if limit := stack.MaxStack(); stack.Count > limit {
		stack.Count = limit
	}
	e := &itemEntity{
		ID:               s.entityIDs.Add(1),
		UUID:             newEntityUUID(),
		Stack:            stack,
		Dim:              dim,
		X:                x,
		Y:                y,
		Z:                z,
		VelX:             vx,
		VelY:             vy,
		VelZ:             vz,
		PickupDelayTicks: pickupDelay,
	}
	// 广播包在实体入表前用入参快照构造：入表后 tick goroutine 会并发修改
	// 坐标与堆栈字段。
	add := protocol.EncodeAddEntity(e.ID, e.UUID, s.itemTypeID, x, y, z, vx, vy, vz, 0, 0)
	meta := protocol.EncodeEntityMetadataItem(e.ID, stack.AppendSlot(nil))
	s.entityMu.Lock()
	if len(s.items) >= maxItemEntities {
		s.entityMu.Unlock()
		return nil
	}
	if s.items == nil {
		s.items = make(map[int32]*itemEntity)
	}
	s.items[e.ID] = e
	targets := s.markTrackedNearbyLocked(dim, x, z, nil, e.ID)
	s.entityMu.Unlock()
	for _, player := range targets {
		player.tryWrite(add)
		player.tryWrite(meta)
	}
	return e
}

// spawnContainerDrop 按原版 Containers.dropItemStack 生成方块实体内容掉落物：
// 位置在方块中心 ±0.25 随机偏移，速度水平 ±0.05、竖直 0.2，默认拾取延迟 10 tick。
func (s *Server) spawnContainerDrop(dim world.Dimension, stack item.Stack, x, y, z int) {
	if stack.IsEmpty() {
		return
	}
	dx := (randUnit(s) - 0.5) * 0.5
	dy := (randUnit(s) - 0.5) * 0.5
	dz := (randUnit(s) - 0.5) * 0.5
	vx := (randUnit(s) - 0.5) * 0.1
	vz := (randUnit(s) - 0.5) * 0.1
	s.spawnItem(dim, stack, float64(x)+0.5+dx, float64(y)+0.5+dy, float64(z)+0.5+dz,
		vx, 0.2, vz, itemPickupDelayMining)
}

// dropItemFromPlayer 处理 Q 键丢弃：dropStack 为 true 时丢出整组（Ctrl+Q），
// 否则只丢 1 个；掉落实体沿视线方向抛出。
func (s *Server) dropItemFromPlayer(player *session, dropStack bool) {
	if s == nil || player == nil || player.isDead() {
		return
	}
	player.cancelUseItem()
	if player.gameModeID() != uint8(config.GameModeSurvival) && player.gameModeID() != uint8(config.GameModeCreative) {
		return
	}
	slot := player.selectedHotbarSlot()
	var (
		dropped   item.Stack
		remaining item.Stack
		ok        bool
	)
	player.inventory.WithLock(func(slots *[item.InventorySlots]item.Stack) {
		if slot < 0 || slot >= item.InventorySlots {
			return
		}
		cur := slots[slot]
		if cur.IsEmpty() {
			return
		}
		dropped = cur
		if !dropStack {
			dropped.Count = 1
		}
		cur.Count -= dropped.Count
		if cur.Count <= 0 {
			cur = item.Empty()
		}
		slots[slot] = cur
		remaining = cur
		ok = true
	})
	if !ok {
		return
	}
	if name, ok := registry.ItemName(dropped.ItemID); ok {
		s.awardPlayerStat(player, statCategoryDropped, name, dropped.Count)
	}
	player.awardCustomStat(protocol.CustomStatDrop, dropped.Count)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), remaining.AppendSlot(nil)))

	// 沿视线方向抛出（wiki：单位向量 x = -cos(pitch)·sin(yaw)，y = -sin(pitch)，
	// z = cos(pitch)·cos(yaw)）。
	x, y, z, yaw, pitch := player.playerPosition()
	if !finitePose(x, y, z, yaw, pitch) {
		return
	}
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	const throwSpeed = 0.3
	s.spawnItem(player.dimensionID(), dropped, x, y+1.0, z, dirX*throwSpeed, dirY*throwSpeed+0.1, dirZ*throwSpeed, itemPickupDelayPlayer)
}

// dropPlayerInventory 在玩家死亡时把整个物品栏（含护甲与副手）掉落为掉落物，
// 并同步清空后的槽位（与原版一致：死亡会失去物品）。
// 带消失诅咒的物品直接销毁（原版 EnchantmentEffectComponents.PREVENT_EQUIPMENT_DROP）。
func (s *Server) dropPlayerInventory(player *session) {
	px, py, pz, _, _ := player.playerPosition()
	for slot := 0; slot < item.InventorySlots; slot++ {
		stack := player.inventory.Take(slot)
		if stack.IsEmpty() {
			continue
		}
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), item.Empty().AppendSlot(nil)))
		if hasVanishingCurse(stack) {
			continue
		}
		// 小幅随机速度让掉落物散开。
		vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		s.spawnItem(player.dimensionID(), stack, px, py+0.5, pz, vx, 0.2, vz, itemPickupDelayPlayer)
	}
}

// itemBoxAt 返回掉落物碰撞盒（0.25×0.25×0.25，与原版 ItemEntity 尺寸一致）。
func itemBoxAt(x, y, z float64) world.Box {
	return world.Box{
		MinX: x - itemHalfWidth, MinY: y, MinZ: z - itemHalfWidth,
		MaxX: x + itemHalfWidth, MaxY: y + itemHeight, MaxZ: z + itemHalfWidth,
	}
}

const (
	r2104ItemBlockIce uint8 = iota + 1
	r2104ItemBlockBlueIce
	r2104ItemBlockSlime
	r2104ItemBlockCactus
	r2104ItemBlockFireHazard
)

var r2104ItemBlockFlags = sync.OnceValue(func() *[65536]uint8 {
	table := new([65536]uint8)
	markRange := func(name string, flag uint8) {
		base, ok := registry.BlockStateIDs[name]
		if !ok {
			return
		}
		if r, ok := registry.BlockStateRangeOf(base); ok && r.End >= r.Start && r.End != 0 {
			for id := int(r.Start); id <= int(r.End); id++ {
				table[id] = flag
			}
			return
		}
		table[base] = flag
	}
	markRange("minecraft:ice", r2104ItemBlockIce)
	markRange("minecraft:packed_ice", r2104ItemBlockIce)
	markRange("minecraft:frosted_ice", r2104ItemBlockIce)
	markRange("minecraft:blue_ice", r2104ItemBlockBlueIce)
	markRange("minecraft:slime_block", r2104ItemBlockSlime)
	markRange("minecraft:cactus", r2104ItemBlockCactus)
	markRange("minecraft:lava", r2104ItemBlockFireHazard)
	markRange("minecraft:fire", r2104ItemBlockFireHazard)
	markRange("minecraft:soul_fire", r2104ItemBlockFireHazard)
	return table
})

var r2104FireResistantItems = sync.OnceValue(func() []bool {
	names := [...]string{
		"minecraft:ancient_debris",
		"minecraft:netherite_scrap",
		"minecraft:netherite_ingot",
		"minecraft:netherite_block",
		"minecraft:netherite_sword",
		"minecraft:netherite_shovel",
		"minecraft:netherite_pickaxe",
		"minecraft:netherite_axe",
		"minecraft:netherite_hoe",
		"minecraft:netherite_spear",
		"minecraft:netherite_helmet",
		"minecraft:netherite_chestplate",
		"minecraft:netherite_leggings",
		"minecraft:netherite_boots",
		"minecraft:netherite_horse_armor",
		"minecraft:netherite_nautilus_armor",
	}
	ids := make([]int32, 0, len(names))
	maxID := int32(-1)
	for _, name := range names {
		id, err := registry.ItemID(name)
		if err != nil || id < 0 {
			continue
		}
		ids = append(ids, id)
		if id > maxID {
			maxID = id
		}
	}
	if maxID < 0 {
		return nil
	}
	table := make([]bool, maxID+1)
	for _, id := range ids {
		table[id] = true
	}
	return table
})

// itemBlockFriction 返回掉落物脚下方块的摩擦系数（原版 BlockBehaviour 的
// slipperiness：冰/浮冰/霜冰 0.98、蓝冰 0.989、粘液块 0.8，其余默认 0.6）。
func itemBlockFriction(s *Server, w *world.World, e *itemEntity) float64 {
	return itemBlockFrictionWithFlags(r2104ItemBlockFlags(), w, e)
}

func itemBlockFrictionWithFlags(flags *[65536]uint8, w *world.World, e *itemEntity) float64 {
	state := w.BlockAtNoLoad(int(math.Floor(e.X)), int(math.Floor(e.Y))-1, int(math.Floor(e.Z)))
	if state == world.AirBlock {
		return itemGroundFriction
	}
	switch flags[state] {
	case r2104ItemBlockIce:
		return 0.98
	case r2104ItemBlockBlueIce:
		return 0.989
	case r2104ItemBlockSlime:
		return 0.8
	default:
		return itemGroundFriction
	}
}

// itemFireResistant 报告物品是否具备火焰/岩浆免疫（1.21.11 minecraft:damage_resistant
// 指向 #minecraft:is_fire：全部下界合金装备、工具、长矛、马铠、鹦鹉螺铠与下界合金材料）。
// 注意：仙人掌伤害不在 #minecraft:is_fire 内，仍会销毁这些物品。
func itemFireResistant(stack item.Stack) bool {
	if stack.IsEmpty() || stack.ItemID < 0 {
		return false
	}
	table := r2104FireResistantItems()
	return int(stack.ItemID) < len(table) && table[stack.ItemID]
}

// itemHazardState 报告掉落物所在位置的方块状态是否为破坏性方块
// （岩浆/火/灵魂火/仙人掌）。与是否在水中的判断共用同一次方块读取。
func (s *Server) itemHazardState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	flag := r2104ItemBlockFlags()[state]
	return flag == r2104ItemBlockCactus || flag == r2104ItemBlockFireHazard
}

// itemDestroyedByHazard 报告掉落物在当前方块状态中是否会被销毁：
// 防火物品免疫岩浆/火/灵魂火，但仍会被仙人掌销毁。
func (s *Server) itemDestroyedByHazard(state uint16, stack item.Stack) bool {
	return itemDestroyedByHazardWithFlags(r2104ItemBlockFlags(), state, stack)
}

func itemDestroyedByHazardWithFlags(flags *[65536]uint8, state uint16, stack item.Stack) bool {
	if state == world.AirBlock {
		return false
	}
	switch flags[state] {
	case r2104ItemBlockCactus:
		return true
	case r2104ItemBlockFireHazard:
		return !itemFireResistant(stack)
	}
	return false
}

// entityBucketCoord 返回合并索引的桶格坐标（桶格 2×2；只在 X/Z 上分桶，
// Y 由距离检查兜底）。
func entityBucketCoord(v float64) int {
	return int(math.Floor(v * 0.5))
}

// entityBucketKey 打包合并索引的桶键：(维度, 桶格 X, 桶格 Z)。
func entityBucketKey(dim world.Dimension, cx, cz int) uint64 {
	return uint64(uint32(int32(cx)))<<32 | (uint64(uint32(int32(cz)))&0x3FFFFFFF)<<2 | uint64(dim&0x3)
}

// rebuildItemMergeIndex 重建掉落物合并空间索引。桶格 2 格 + 扫描邻域
// 1 格：合并帧内任意扫描时刻与建桶时刻的相对水平位移上界（远小于 3 格）
// 不会漏检；桶的底层切片跨帧复用，映射膨胀时换新映射防止无界增长。
// 调用方必须持有 entityMu。
func (s *Server) rebuildItemMergeIndex() {
	m := s.tickScratch.itemBuckets
	if m == nil || len(m) > 4*len(s.items)+64 {
		m = make(map[uint64][]*itemEntity, len(s.items))
		s.tickScratch.itemBuckets = m
	} else {
		for key, bucket := range m {
			m[key] = bucket[:0]
		}
	}
	for _, it := range s.items {
		key := entityBucketKey(it.Dim, entityBucketCoord(it.X), entityBucketCoord(it.Z))
		m[key] = append(m[key], it)
	}
}

// mergeItems 执行一次周期合并：把同类型、0.5 格内且视线可通的掉落物
// 合并进当前堆叠（上限 64），保留较长的拾取延迟与较短的存在时间。
// 候选来自本帧的空间索引（见 rebuildItemMergeIndex）：索引是建桶时刻的
// 快照，已被并入其他堆叠的条目通过“仍在本表中”校验跳过。结果就地追加到
// updates/removals（通常指向 tickItems 的复用缓冲，避免每次合并的切片分配）。
// 调用方必须持有 entityMu。
func (s *Server) mergeItems(e *itemEntity, updates [][]byte, removals []int32) ([][]byte, []int32) {
	if e == nil {
		return updates, removals
	}
	limit := e.Stack.MaxStack()
	if limit <= 0 || e.Stack.Count <= 0 || e.Stack.Count >= limit {
		return updates, removals
	}
	var mergeWorld *world.World
	index := s.tickScratch.itemBuckets
	changed := false
	dim := e.Dim
	itemID := e.Stack.ItemID
	ex, ey, ez := e.X, e.Y, e.Z
	baseX, baseZ := entityBucketCoord(ex), entityBucketCoord(ez)
	dimBits := uint64(dim & 0x3)
	for dcx := -1; dcx <= 1 && e.Stack.Count < limit; dcx++ {
		cxBits := uint64(uint32(int32(baseX+dcx))) << 32
		for dcz := -1; dcz <= 1 && e.Stack.Count < limit; dcz++ {
			key := cxBits | (uint64(uint32(int32(baseZ+dcz)))&0x3FFFFFFF)<<2 | dimBits
			bucket := index[key]
			if len(bucket) == 0 {
				continue
			}
			for _, other := range bucket {
				if other == e || other.Stack.ItemID != itemID || other.Dim != dim {
					continue
				}
				if other.Stack.Count <= 0 || other.Stack.Count >= limit {
					continue
				}
				if math.Abs(other.X-ex) > itemMergeRange || math.Abs(other.Y-ey) > itemMergeRange ||
					math.Abs(other.Z-ez) > itemMergeRange {
					continue
				}
				if !other.Stack.SameKind(e.Stack) {
					continue
				}
				// 索引是建桶时刻的快照：已被合并掉的条目不再处理。
				if current, ok := s.items[other.ID]; !ok || current != other {
					continue
				}
				if mergeWorld == nil {
					mergeWorld = s.worldFor(dim)
				}
				if !attackPathClear(mergeWorld, ex, ey+0.1, ez, other.X, other.Y+0.1, other.Z) {
					continue // 隔墙不合并（与原版 Paper 的修复一致）
				}
				total := int64(e.Stack.Count) + int64(other.Stack.Count)
				merged := min(total, int64(limit))
				e.Stack.Count = int32(merged)
				other.Stack.Count = int32(total - merged)
				e.PickupDelayTicks = max(e.PickupDelayTicks, other.PickupDelayTicks)
				e.AgeTicks = min(e.AgeTicks, other.AgeTicks)
				changed = true
				if other.Stack.Count <= 0 {
					delete(s.items, other.ID)
					removals = append(removals, other.ID)
				} else {
					var slotBuf [64]byte
					updates = append(updates, protocol.EncodeEntityMetadataItem(other.ID, other.Stack.AppendSlot(slotBuf[:0])))
				}
				if e.Stack.Count >= limit {
					break
				}
			}
		}
	}
	if changed {
		var slotBuf [64]byte
		updates = append(updates, protocol.EncodeEntityMetadataItem(e.ID, e.Stack.AppendSlot(slotBuf[:0])))
	}
	return updates, removals
}

// itemPickup 记录一次拾取（锁外发送数据包）。
type itemPickup struct {
	player   *session
	entityID int32
	itemID   int32
	x, y, z  float64
	added    int32
	slots    []int
}

type r1406ItemMove struct {
	id         int32
	dim        world.Dimension
	x, y, z    float64
	vx, vy, vz float64
}

var r1406ItemMovesPool = sync.Pool{New: func() any {
	s := make([]r1406ItemMove, 0, 64)
	return &s
}}

// tickItems 推进全部掉落物：重力/滑动/漂浮、过期与虚空销毁、玩家拾取。
// 由 tick() 每帧调用。
func (s *Server) tickItems(players []*session) {
	if !s.itemsEnabled {
		return
	}
	// 复用临时切片：入口截断、退出时写回（容量保留供下一帧使用）。
	scratch := &s.tickScratch
	movesPtr := r1406ItemMovesPool.Get().(*[]r1406ItemMove)
	moves := (*movesPtr)[:0]
	removals := scratch.itemRemovals[:0]
	updates := scratch.itemUpdates[:0]
	pickups := scratch.itemPickups[:0]
	insides := scratch.itemInsides[:0]
	defer func() {
		*movesPtr = moves
		r1406ItemMovesPool.Put(movesPtr)
		scratch.itemRemovals = removals
		scratch.itemUpdates = updates
		scratch.itemPickups = pickups
		scratch.itemInsides = insides
	}()
	mergeIndexBuilt := false
	hasPickable := false
	itemFlags := r2104ItemBlockFlags()
	bubbleRanges := r1704BubbleRanges()
	// 传送门：锁内只累计进入时间并排队，解锁后再解析/构建目标门并移动
	// 实体；无掉落物进入传送门的帧不分配切片。
	var portalMoves []pendingEntityPortal

	var (
		lastDim    world.Dimension
		lastW      *world.World
		hasLastDim bool
	)
	s.entityMu.Lock()
	for id, e := range s.items {
		if e == nil {
			delete(s.items, id)
			continue
		}
		e.AgeTicks++
		if e.AgeTicks >= itemDespawnTicks {
			delete(s.items, id)
			removals = append(removals, id)
			continue
		}
		if e.PickupDelayTicks > 0 {
			e.PickupDelayTicks--
		}
		if e.PickupDelayTicks == 0 {
			hasPickable = true
		}
		// 区块未加载时冻结：不推进物理，也不强制重新加载区块。
		var w *world.World
		if hasLastDim && e.Dim == lastDim {
			w = lastW
		} else {
			w = s.worldFor(e.Dim)
			lastDim = e.Dim
			lastW = w
			hasLastDim = true
		}
		if w == nil {
			continue
		}
		if !finiteFloat(e.X) || !finiteFloat(e.Y) || !finiteFloat(e.Z) ||
			!finiteFloat(e.VelX) || !finiteFloat(e.VelY) || !finiteFloat(e.VelZ) {
			delete(s.items, id)
			removals = append(removals, id)
			continue
		}
		bx := int(math.Floor(e.X))
		by := int(math.Floor(e.Y + 0.1))
		bz := int(math.Floor(e.Z))
		var state uint16
		if _, yOk := world.SectionIndex(by); yOk {
			var loaded bool
			state, loaded = w.BlockAtLoaded(bx, by, bz)
			if !loaded {
				continue
			}
		} else if !w.ChunkLoaded(bx, bz) {
			continue
		}
		// 下界传送门：掉落物在传送门方块内停留达到 entityPortalDelayTicks
		// 后传送到目标维度（冷却防止立即回传）。
		if e.PortalCooldown > 0 {
			e.PortalCooldown--
		}
		if e.PortalCooldown == 0 && isNetherPortalState(state) &&
			(e.Dim == world.DimensionOverworld || e.Dim == world.DimensionNether) {
			e.PortalTicks++
			if e.PortalTicks >= entityPortalDelayTicks {
				e.PortalTicks = 0
				portalMoves = append(portalMoves, pendingEntityPortal{
					id: id, item: true, from: e.Dim, x: e.X, y: e.Y, z: e.Z,
				})
				continue
			}
		} else {
			e.PortalTicks = 0
		}
		if state != world.AirBlock && itemDestroyedByHazardWithFlags(itemFlags, state, e.Stack) {
			delete(s.items, id)
			removals = append(removals, id)
			continue
		}
		startX, startY, startZ := e.X, e.Y, e.Z
		// 气泡柱推动（原版 ItemEntity 覆写 Entity.onInsideBubbleColumn）：灵魂沙
		// 柱向上、岩浆柱向下，竖直速度按柱体加速并限制上限。气泡柱分支优先于
		// 普通水中浮力，避免两个竖直修正互相抵消。
		var inColumn, upward bool
		if state != world.AirBlock && r1704IsBubbleColumnState(bubbleRanges, state) {
			inColumn, upward = bubbleColumnAt(w, e.X, e.Y, e.Z)
		}
		// 是否浸在水中按原版 Entity.updateFluidHeightAndDoFluidPushing 的流体
		// 顶面规则判定（fluidHeightForBox，含含水方块）：盒底高于水面时不算在
		// 水中，否则悬在 1/9 高流动水上方的掉落物会一直保持浮力、不下落。
		box := itemBoxAt(e.X, e.Y, e.Z)
		var inWater bool
		if !inColumn {
			if state != world.AirBlock ||
				int(math.Floor(box.MinX)) != bx || int(math.Floor(box.MaxX)) != bx ||
				int(math.Floor(box.MinY)) != by || int(math.Floor(box.MaxY)) != by ||
				int(math.Floor(box.MinZ)) != bz || int(math.Floor(box.MaxZ)) != bz {
				inWater = fluidHeightForBox(w, box, waterBlockName) > 0
			}
		}
		switch {
		case inColumn && upward:
			e.VelY = math.Min(itemBubbleRiseMax, e.VelY+itemBubbleRiseAccel)
		case inColumn:
			e.VelY = math.Max(-itemBubbleSinkMax, e.VelY-itemBubbleSinkAccel)
		case inWater:
			// 水流推动（原版 Entity.updateFluidHeightAndDoFluidPushing + FlowingFluid.getFlow）。
			flowX, flowY, flowZ := s.itemWaterFlowPush(w, box, e.VelX, e.VelZ)
			e.VelX += flowX
			e.VelY += flowY
			e.VelZ += flowZ
			// 原版 ItemEntity.u()：水平 ×0.99、垂直提速 5.0E-4（仅当垂直速度低于
			// 0.06）；水中不减重力、不做垂直阻尼。
			e.VelX *= itemWaterDrag
			e.VelZ *= itemWaterDrag
			if e.VelY < itemWaterBuoyancyThreshold {
				e.VelY += itemWaterBuoyancy
			}
		default:
			e.VelY -= itemGravityPerTick
		}
		// 逐轴移动（Y → X → Z，与原版一致）：速度取碰撞裁剪后的实际位移
		// （原版 Entity.move 之后 deltaMovement 即为裁剪结果）。
		clippedY := w.ClipMove(box, 1, e.VelY)
		e.Y += clippedY
		box.MinY += clippedY
		box.MaxY += clippedY
		landed := e.VelY < 0 && clippedY != e.VelY
		e.VelY = clippedY
		if math.Abs(e.VelX) > itemMinVelocity {
			if s.insideBorder(e.X+e.VelX, e.Z) {
				clipped := w.ClipMove(box, 0, e.VelX)
				e.X += clipped
				box.MinX += clipped
				box.MaxX += clipped
				e.VelX = clipped
			} else {
				e.VelX = 0
			}
		}
		if math.Abs(e.VelZ) > itemMinVelocity {
			if s.insideBorder(e.X, e.Z+e.VelZ) {
				clipped := w.ClipMove(box, 2, e.VelZ)
				e.Z += clipped
				box.MinZ += clipped
				box.MaxZ += clipped
				e.VelZ = clipped
			} else {
				e.VelZ = 0
			}
		}
		// 摩擦与反弹（原版 tick 尾部）：水平摩擦 = 落地时 脚下方块摩擦 ×0.98、
		// 否则 0.98（冰面更滑）；垂直恒 ×0.98；落地且仍在下落时垂直速度 ×-0.5。
		if e.VelX != 0 || e.VelZ != 0 {
			friction := itemAirDrag
			if landed {
				friction = itemBlockFrictionWithFlags(itemFlags, w, e) * itemAirDrag
			}
			e.VelX *= friction
			e.VelZ *= friction
		}
		e.VelY *= itemAirDrag
		if landed && e.VelY < 0 {
			e.VelY *= -0.5
		}
		if math.Abs(e.VelX) <= itemMinVelocity {
			e.VelX = 0
		}
		if math.Abs(e.VelZ) <= itemMinVelocity {
			e.VelZ = 0
		}
		// 周期合并（原版：跨方块边界移动时每 2 tick 检查、静止时每 40 tick）：
		// 本帧首次合并前惰性重建空间索引。
		mergeInterval := itemMergeIntervalStationary
		moved := e.X != startX || e.Y != startY || e.Z != startZ
		if moved {
			if int(math.Floor(startX)) != int(math.Floor(e.X)) ||
				int(math.Floor(startY)) != int(math.Floor(e.Y)) ||
				int(math.Floor(startZ)) != int(math.Floor(e.Z)) {
				mergeInterval = itemMergeIntervalMoving
			}
		}
		if e.AgeTicks%mergeInterval == 0 && len(s.items) > 1 {
			if !mergeIndexBuilt {
				s.rebuildItemMergeIndex()
				mergeIndexBuilt = true
			}
			updates, removals = s.mergeItems(e, updates, removals)
		}
		if e.Y < float64(world.WorldMinY)-16 {
			delete(s.items, id)
			removals = append(removals, id)
			continue
		}
		if moved {
			moves = append(moves, r1406ItemMove{
				id: e.ID, dim: e.Dim,
				x: e.X, y: e.Y, z: e.Z,
				vx: e.VelX, vy: e.VelY, vz: e.VelZ,
			})
			// 移动到新位置：通知实体进入方块（压力板）。
			insides = append(insides, insideCheck{dim: e.Dim, box: box, w: w})
		}
	}
	// 拾取检查：每个存活玩家一帧内可拾取多个掉落物（仅同维度）。
	// 复用 2×2 空间分桶索引，把 O(players × items) 降至 O(players × local_items)。
	if hasPickable && len(s.items) > 0 && len(players) > 0 {
		if !mergeIndexBuilt {
			s.rebuildItemMergeIndex()
			mergeIndexBuilt = true
		}
		itemBuckets := s.tickScratch.itemBuckets
		for _, player := range players {
			if player == nil || !player.isJoined() || player.isDead() {
				continue
			}
			switch player.gameModeID() {
			case uint8(config.GameModeCreative), uint8(config.GameModeSurvival):
			default:
				continue // 旁观/冒险模式不拾取。
			}
			playerDim := player.dimensionID()
			px, py, pz, _, _ := player.playerPosition()
			if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) {
				continue
			}
			bcx, bcz := entityBucketCoord(px), entityBucketCoord(pz)
			for dx := -1; dx <= 1; dx++ {
				for dz := -1; dz <= 1; dz++ {
					bucket := itemBuckets[entityBucketKey(playerDim, bcx+dx, bcz+dz)]
					for _, e := range bucket {
						if e == nil || e.Stack.IsEmpty() || e.PickupDelayTicks > 0 || e.Dim != playerDim {
							continue
						}
						if math.Abs(e.X-px) > itemPickupRange || math.Abs(e.Z-pz) > itemPickupRange {
							continue
						}
						if e.Y < py-itemPickupVerticalRange || e.Y > py+itemPickupVerticalRange {
							continue
						}
						id := e.ID
						if _, stillPresent := s.items[id]; !stillPresent {
							continue
						}
						remaining, changed := player.inventory.Add(e.Stack)
						added := e.Stack.Count - remaining
						if added <= 0 {
							continue
						}
						pickups = append(pickups, itemPickup{
							player: player, entityID: id, itemID: e.Stack.ItemID,
							x: e.X, y: e.Y, z: e.Z, added: added, slots: changed,
						})
						if remaining == 0 {
							delete(s.items, id)
							removals = append(removals, id)
						} else {
							e.Stack.Count = remaining
							var slotBuf [64]byte
							updates = append(updates, protocol.EncodeEntityMetadataItem(e.ID, e.Stack.AppendSlot(slotBuf[:0])))
						}
					}
				}
			}
		}
	}
	s.entityMu.Unlock()

	// 传送门：锁外解析/构建目标门并移动掉落物（旧维度广播移除）。
	for _, travel := range portalMoves {
		s.applyEntityNetherPortalTravel(travel)
	}

	if len(moves) > 0 {
		buf := packetBufferPool.Get().(*[]byte)
		for _, move := range moves {
			packet := protocol.AppendEntityPositionSync((*buf)[:0], move.id, move.x, move.y, move.z, move.vx, move.vy, move.vz, 0, 0, true)
			*buf = packet
			s.broadcastToNearby(move.dim, packet, move.x, move.z, players)
		}
		packetBufferPool.Put(buf)
	}
	// 移动过的掉落物通知压力板（与原版 Entity.checkInsideBlocks 一致）。
	for _, inside := range insides {
		s.entityInsideBlocks(inside.w, inside.dim, inside.box)
	}
	for _, packet := range updates {
		s.broadcastPacket(packet)
	}
	// 先发拾取动画（引用尚未移除的实体），再广播移除。
	for _, pickup := range pickups {
		var slotBuf [64]byte
		for _, slot := range pickup.slots {
			pickup.player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), pickup.player.inventory.Get(slot).AppendSlot(slotBuf[:0])))
		}
		dim := pickup.player.dimensionID()
		s.broadcastToNearby(dim, protocol.EncodeCollect(pickup.entityID, pickup.player.entityID, pickup.added), pickup.x, pickup.z, players)
		s.broadcastToNearby(dim, protocol.EncodeSoundEffect(s.soundItemPickup, protocol.SoundCategoryPlayer, pickup.x, pickup.y, pickup.z, 0.2, 2.0, 0), pickup.x, pickup.z, players)
		// 原版 ItemEntity.playerTouch 在拾取成功时发出 ENTITY_INTERACT 振动并
		// 累加 picked_up 统计（按实际拾取数量）。
		if name, ok := registry.ItemName(pickup.itemID); ok {
			s.awardPlayerStat(pickup.player, statCategoryPickedUp, name, pickup.added)
		}
		s.emitVibration(dim, pickup.x, pickup.y, pickup.z, vibrationEntityInteract)
	}
	if len(removals) > 0 {
		s.broadcastPacket(protocol.EncodeEntityDestroy(removals))
	}
}
