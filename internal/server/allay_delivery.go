//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sort"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// Allay 取物/投递：空手的 Allay 选择附近最近的一份掉落物作为目标，逐 tick
// 朝目标飞行，进入拾取距离后把物品收进 AllayHeld；携带物品时只寻找同物品、
// 同 potion_contents 的堆叠并合并（原版 Allay.wantsToPickUp /
// allayConsidersItemEqual）。携带 allayDeliveryTicks 后优先交给 liked_player，
// 放不下的部分落到安全地面。
//
// 反编译依据（1.21.11 server.jar）：AllayAi.GoToWantedItem（速度 1.75、
// DISTANCE_TO_WANTED_ITEM=32）、GoAndGiveItemsToTarget（速度 2.25、3 格内投出
// 物品、投出后 ITEM_PICKUP_COOLDOWN_TICKS=60）、StayCloseToTarget（
// CLOSE_ENOUGH_TO_TARGET=4、TOO_FAR_FROM_TARGET=16）、AllayAi.getLikedPlayer
// （LIKED_PLAYER 记忆解析，64 格）与 Allay.wantsToPickUp。
//
// 已知近似（见 allay.go 文件头）：
//   - 目标选择不做原版的振动感知（NearestItemSensor），空手时接受任意物品并
//     沿用 gmcs 的 8 格球形半径；携带有物品时按原版规则只接受同类堆叠，
//     半径取 DISTANCE_TO_WANTED_ITEM=32；
//   - 飞行用固定的每 tick 步长沿三维空气 A* 路径靠近目标，近似原版 Brain
//     的 MoveToTargetSink；路径按冷却重算，速度、寻路半径/节点上限与
//     MoveToTargetSink 的重新规划超时均未与反编译常量逐项对拍；
//   - 飞行不会穿过实心方块：路径节点与直线步进的落点碰撞盒必须是空气；
//     没有路径且下一步被挡住时原地等待，而不是原版寻路失败后由其它 Goal
//     接管。碰撞检查复用通用 mobNodeClear（2 格高、1 格宽），比原版
//     Allay 的小碰撞盒保守，1 格高缝隙里的物品因此不可达；mobNodeClear
//     把未加载区块按空气处理，所以只保证已加载区块内不穿墙；
//   - 拾取用 1.25 格球形距离近似“Allay 碰撞盒与物品相交”；整堆放得下时
//     整批转移，放不下时只取到堆叠上限并把剩余数量留在掉落物实体上
//     （InventoryCarrier.pickUpItem 的 addItem 语义）；
//   - 投递在 40 tick 到期后优先交给 8 格内物品栏能放下的 liked_player，
//     再按距离尝试其他玩家（原版只把 liked_player/liked_noteblock 当作投递
//     目标，并在 3 格内把物品扔出去；gmcs 保留直接写入物品栏的近似）；
//   - 地面落点用现有方块检查选择已加载区块内、下方有支撑的空气格，避免
//     把物品写进墙里或掉进虚空；找不到安全落点时保留物品到下一 tick，
//     而不是删除。原版物品直接落在 Allay 位置后受重力影响，没有这层检查；
//   - 拾取冷却是原版 ITEM_PICKUP_COOLDOWN_TICKS=60，避免 Allay 立刻把自己
//     刚投递的物品又捡起来（掉落物本身的拾取延迟同样生效）。

const (
	// allayDeliveryTicks 是 gmcs 携带物品到投递的 tick 数（近似；原版
	// GoAndGiveItemsToTarget 的 GIVE_ITEM_TIMEOUT_DURATION=20 只是单次行为
	// 尝试时长，物品会保留到目标可达）。
	allayDeliveryTicks = 40
	// allayPickupRadius 是空手 Allay 主动寻找掉落物的半径（格，欧氏距离）。
	allayPickupRadius = 8.0
	// allayMatchingPickupRadius 是携带物品时寻找同类堆叠的半径；原版
	// AllayAi.DISTANCE_TO_WANTED_ITEM 与 NearestItemSensor 的 XZ 半径都是 32。
	allayMatchingPickupRadius = 32.0
	// allayPickupCooldownTicks 是 Allay 投出物品后的拾取冷却 tick；原版
	// GoAndGiveItemsToTarget 把 ITEM_PICKUP_COOLDOWN_TICKS 设为 60。
	allayPickupCooldownTicks = 60
	// allayGivePlayerRadius 是 Allay 主动把物品交给玩家的半径（格，三维
	// 欧氏距离）。原版 GoAndGiveItemsToTarget 在目标 3 格内投出物品；本实现保留
	// 既有 8 格直接写入物品栏的近似。
	allayGivePlayerRadius = 8.0
	// allayFlySpeed 是 Allay 沿拾取目标飞行的每 tick 步长（格/tick）。
	// 原版 Allay 的飞行速度由 Brain 的 MoveToTargetSink 与实体属性驱动，这里
	// 用固定 0.25 格/tick（约 5 格/秒）近似，未与反编译常量对拍。
	allayFlySpeed = 0.25
	// allayPickupReach 是飞行接近后真正收起掉落物的距离（格，三维欧氏
	// 距离）。原版在 Allay 碰撞盒与物品相交时拾取，这里用球形近似。
	allayPickupReach = 1.25
	// allayPathRefreshTicks 是取得三维路径后的重算间隔（tick）。路径存在
	// 期间一直沿路径前进，不会每 tick 触发 A*。
	allayPathRefreshTicks = 20
	// allayPathFailCooldownTicks 是 A* 找不到路径后的重试间隔（tick），
	// 避免对不可达目标每 tick 搜索。
	allayPathFailCooldownTicks = 40
	// allayPathMaxNodes/allayPathMaxRange 限制单次三维 A* 的规模：空手拾取
	// 半径 8 格、同类合并半径 32 格，20 格 A* 范围与 512 节点足以绕开常见的
	// 墙体与门洞；更远的同类目标沿已有路径/直线步进接近。
	allayPathMaxNodes = 512
	allayPathMaxRange = 20
)

// pendingAllayDrop 是一次待生成的掉落位置（Allay/铜傀儡死亡掉落等）。
type pendingAllayDrop struct {
	dim     world.Dimension
	x, y, z float64
	stack   item.Stack
}

// allayGiveCandidate 是一名可以接收 Allay 物品的玩家候选。距离在锁内记录，
// 锁外排序后才写物品栏：持 entityMu 时获取玩家物品栏锁会扩大锁顺序面。
type allayGiveCandidate struct {
	player     *session
	distanceSq float64
	// liked 标记该玩家是 Allay 的 liked_player（原版 getLikedPlayer）；
	// 投递时排在其它候选之前。
	liked bool
}

// pendingAllayGive 是一次到期的 Allay 投递。锁内只记录携带物品、玩家候选
// 与位置快照；写入物品栏、安全检查与生成掉落物都在 tickMobs 解锁后执行。
type pendingAllayGive struct {
	allayID    int32
	dim        world.Dimension
	x, y, z    float64
	stack      item.Stack
	candidates []allayGiveCandidate
}

// pendingAllayPickup 是一次 Allay 拾取，用于在实体锁外广播拾取动画。
// 整堆拾取时物品归属在锁内就已转移（掉落物从 s.items 删除）；部分合并时
// 掉落物保留剩余堆叠并同步 Item 元数据。这里只记录广播所需的位置与数量。
type pendingAllayPickup struct {
	itemID  int32
	allayID int32
	dim     world.Dimension
	x, y, z float64
	count   int32
	// removed 表示整堆已被搬空（Destroy 广播）；remaining 非空时是部分
	// 拾取后仍留在地面的堆叠，需要在 Collect 动画后同步 Item 元数据。
	removed   bool
	remaining item.Stack
}

// tickAllayDelivery 推进 Allay 携带物品的投递倒计时；调用方持有 entityMu。
// 到期后只清空携带并排队：锁外优先尝试把物品交给 8 格内的 liked_player，
// 再按距离尝试其他玩家，剩余部分再找安全地面；没有安全落点时放回 Allay
// 或原地掉落（见 deliverAllayGive）。equipment 收集主手装备同步包，用于
// 通知客户端携带物品已被投出。
func (s *Server) tickAllayDelivery(m *mob, players []mobTargetPlayer, gives *[]pendingAllayGive, equipment *[]pendingPacket) {
	if m == nil || m.Kind != mobAllay || m.AllayHeld.IsEmpty() {
		return
	}
	if !s.itemsEnabled || gives == nil {
		// 掉落物系统未启用（注册表缺项）或调用方没有提供结算列表：物品
		// 留在 Allay 身上，避免“投递”即销毁物品。
		return
	}
	if m.AllayHeldTicks > 0 {
		m.AllayHeldTicks--
	}
	if m.AllayHeldTicks > 0 {
		return
	}
	if len(players) == 0 {
		*gives = append(*gives, pendingAllayGive{
			allayID: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z,
			stack: m.AllayHeld,
		})
		m.AllayHeld = item.Empty()
		m.AllayHeldTicks = 0
		m.AllayPickupCooldown = allayPickupCooldownTicks
		if equipment != nil {
			*equipment = append(*equipment, pendingPacket{
				dim: m.Dim, x: m.X, z: m.Z, packet: allayHeldEquipmentMetadata(m),
			})
		}
		return
	}
	const giveRadiusSq = allayGivePlayerRadius * allayGivePlayerRadius
	dim, mx, my, mz := m.Dim, m.X, m.Y, m.Z
	var candidates []allayGiveCandidate
	for i := range players {
		player := players[i].player
		if player == nil || !player.isJoined() || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) ||
			player.dimensionID() != dim {
			continue
		}
		dx, dy, dz := players[i].x-mx, players[i].y-my, players[i].z-mz
		distanceSq := dx*dx + dy*dy + dz*dz
		if distanceSq > giveRadiusSq {
			continue
		}
		candidates = append(candidates, allayGiveCandidate{
			player:     player,
			distanceSq: distanceSq,
			liked:      allayIsLikedPlayer(m, player),
		})
	}
	*gives = append(*gives, pendingAllayGive{
		allayID: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z,
		stack: m.AllayHeld, candidates: candidates,
	})
	// 锁内先清空携带：投递结果由锁外结算；即使 Allay 在本 tick 后续被
	// 杀死，死亡掉落也不会与已交给玩家的物品重复。
	m.AllayHeld = item.Empty()
	m.AllayHeldTicks = 0
	// 投递后短暂停手：否则 Allay 会在下一 tick 立刻把自己刚放下的物品捡回来。
	m.AllayPickupCooldown = allayPickupCooldownTicks
	if equipment != nil {
		*equipment = append(*equipment, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z, packet: allayHeldEquipmentMetadata(m),
		})
	}
}

// deliverAllayGive 在实体锁外结算一次 Allay 投递：按距离从近到远尝试玩家
// 物品栏，剩余物品落到安全地面；没有安全落点时放回仍存活的 Allay。
// 物品栏 Add 已处理同类合并与空槽优先级，因此满栏时剩余数量原样返回。
func (s *Server) deliverAllayGive(give pendingAllayGive) {
	stack := give.stack
	if stack.IsEmpty() {
		return
	}
	// liked_player 优先（原版 getItemDepositPosition 只把 liked_player /
	// liked_noteblock 当作投递目标）；其他玩家仍按距离从近到远作为近似回退。
	if len(give.candidates) > 1 {
		sort.SliceStable(give.candidates, func(i, j int) bool {
			if give.candidates[i].liked != give.candidates[j].liked {
				return give.candidates[i].liked
			}
			return give.candidates[i].distanceSq < give.candidates[j].distanceSq
		})
	}
	for _, candidate := range give.candidates {
		player := candidate.player
		if player == nil || !player.isJoined() || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) ||
			player.dimensionID() != give.dim {
			continue
		}
		remaining, changed := player.inventory.Add(stack)
		for _, slot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(
				int32(slot), player.inventory.Get(slot).AppendSlot(nil)))
		}
		stack.Count = remaining
		if stack.IsEmpty() {
			return
		}
	}
	if stack.IsEmpty() {
		return
	}
	if dropX, dropY, dropZ, dropOK := s.allaySafeDropPosition(give.dim, give.x, give.y, give.z); dropOK {
		s.spawnItem(give.dim, stack, dropX, dropY, dropZ,
			0, 0.15, 0, itemPickupDelayPlayer)
		return
	}
	// 没有安全落点：优先把剩余物品放回仍存活的 Allay 身上。Allay 已死亡
	// 或被移除时只能原地掉落，避免物品被删除。
	s.entityMu.Lock()
	m := s.mobs[give.allayID]
	restored := m != nil && !m.Dead && m.Kind == mobAllay &&
		m.Dim == give.dim && m.AllayHeld.IsEmpty()
	var restorePacket []byte
	var restoreX, restoreZ float64
	var restoreDim world.Dimension
	if restored {
		m.AllayHeld = stack
		m.AllayHeldTicks = 0
		// 投递排队时已广播过“空手”装备包；物品放回后必须再同步主手，
		// 否则客户端会一直渲染空手直到下一次状态变化。
		restorePacket = allayHeldEquipmentMetadata(m)
		restoreDim, restoreX, restoreZ = m.Dim, m.X, m.Z
	}
	s.entityMu.Unlock()
	if !restored {
		s.spawnItem(give.dim, stack, give.x, give.y+0.5, give.z,
			0, 0.15, 0, itemPickupDelayPlayer)
		return
	}
	s.broadcastToNearby(restoreDim, restorePacket, restoreX, restoreZ, s.playerSnapshot())
}

// allaySafeDropPosition 返回 Allay 在 (x,y,z) 投递失败时可以安全生成
// 掉落物的位置。
// 原版物品直接落在 Allay 位置后受重力影响，没有这层检查；这里用现有方块
// 数据避开三个会直接丢失物品的情况：
//   - 落点方块不是空气（Allay 被传送/卡在墙里时，物品会卡在方块内）；
//   - 落点在世界最低高度以下；
//   - 落点下方整列直到世界底部都是空气（物品会掉出世界）。
//
// 只搜索落点所在格与正上方一格及其 3×3 水平邻域，优先最近空气格；
// 未加载区块不做猜测，直接视为不安全。找不到时调用方保留物品重试。
func (s *Server) allaySafeDropPosition(dim world.Dimension, mX, mY, mZ float64) (x, y, z float64, ok bool) {
	w := s.worldFor(dim)
	if w == nil {
		return 0, 0, 0, false
	}
	baseX := int(math.Floor(mX))
	// 掉落物生成在 mY+0.5，安全检查必须看这个下落点所在的方块，而不是
	// 实体脚部所在方块（贴近方块上边界时两者不同）。
	baseY := int(math.Floor(mY + 0.5))
	baseZ := int(math.Floor(mZ))
	bestDistanceSq := 4 // 搜索半径 1 的立方体，最大距离平方为 3。
	for dy := 0; dy <= 1; dy++ {
		for dx := -1; dx <= 1; dx++ {
			for dz := -1; dz <= 1; dz++ {
				bx, by, bz := baseX+dx, baseY+dy, baseZ+dz
				if by <= world.WorldMinY || by >= world.WorldMinY+world.WorldHeight {
					continue
				}
				if !w.ChunkLoaded(bx, bz) {
					continue
				}
				if w.BlockAtNoLoad(bx, by, bz) != world.AirBlock {
					continue
				}
				distanceSq := dx*dx + dy*dy + dz*dz
				if distanceSq >= bestDistanceSq {
					continue
				}
				if !allayDropColumnHasSupport(w, bx, by, bz) {
					continue
				}
				bestDistanceSq = distanceSq
				x, y, z = float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5
				ok = true
			}
		}
	}
	if !ok {
		return 0, 0, 0, false
	}
	if int(math.Floor(x)) == baseX && int(math.Floor(y)) == baseY && int(math.Floor(z)) == baseZ {
		// 当前脚下格就是安全落点：保持原来的精确坐标与 y+0.5，避免投递
		// 落点无故偏移。
		x, y, z = mX, mY+0.5, mZ
	}
	return x, y, z, true
}

// allayDropColumnHasSupport 报告落点下方（不含落点本身）到世界底部之间
// 是否至少有一个非空气方块。整列空气意味着物品会一直掉出世界，按虚空
// 处理；水/岩浆等非空气方块也视为有支撑（物品不会继续无限下落）。
// 使用 LoadedColumn 一次读取整列，避免逐格获取世界读锁。
func allayDropColumnHasSupport(w *world.World, x, y, z int) bool {
	top := y - 1
	if top < world.WorldMinY {
		return false
	}
	var column [world.WorldHeight]uint16
	n := w.LoadedColumn(x, world.WorldMinY, top, z, column[:])
	for i := 0; i < n; i++ {
		if column[i] != world.AirBlock {
			return true
		}
	}
	return false
}

// allayConsidersItemEqual 对应原版 Allay.allayConsidersItemEqual：同物品且
// potion_contents 相同。耐久、附魔、改名等其它组件不参与比较（原版只比较
// ItemStack.isSameItem 与 POTION_CONTENTS 组件）。
func allayConsidersItemEqual(a, b item.Stack) bool {
	return a.ItemID == b.ItemID && a.PotionID == b.PotionID
}

// allayWantsItem 报告掉落物是否满足 Allay 的拾取条件：同维度、非空堆、
// 已过拾取延迟；空手时接受任意物品（gmcs 近似），携带物品时只接受同类
// 堆叠（原版 wantsToPickUp 的 allayConsidersItemEqual 分支）。
func allayWantsItem(m *mob, target *itemEntity) bool {
	if m == nil || target == nil || target.Dim != m.Dim ||
		target.Stack.IsEmpty() || target.PickupDelayTicks > 0 {
		return false
	}
	if m.AllayHeld.IsEmpty() {
		return true
	}
	return allayConsidersItemEqual(m.AllayHeld, target.Stack)
}

// tickAllayTarget 维护 Allay 的拾取目标（只记实体 ID）；调用方持有 entityMu。
//
//   - 拾取冷却每 tick 递减；冷却中时没有目标；
//   - 空手时选择 allayPickupRadius 格内最近、已过拾取延迟的掉落物；
//   - 携带物品时只在 mobGriefing 开启、堆叠还没满且掉落物同类时选目标，
//     半径取原版 DISTANCE_TO_WANTED_ITEM=32（allayMatchingPickupRadius）；
//   - 已有目标仍满足当前选择条件时保留，避免每 tick 重新挑选导致飞行方向抖动。
//
// 实际飞行与拾取见 tickAllayChase（在 AI 的飞行分支里执行，位置同步走
// tickMobs 的常规移动广播）。
const allaySearchCooldownTicks = 20

func (s *Server) tickAllayTarget(m *mob) {
	if m == nil || m.Kind != mobAllay || !s.itemsEnabled {
		return
	}
	if m.AllayPickupCooldown > 0 {
		m.AllayPickupCooldown--
	}
	if m.AllaySearchCooldown > 0 {
		m.AllaySearchCooldown--
	}
	if m.AllayPickupCooldown > 0 {
		m.AllayTargetID = 0
		return
	}
	radius := allayPickupRadius
	if !m.AllayHeld.IsEmpty() {
		// 原版 wantsToPickUp 要求 mobGriefing 开启且物品栏 canAddItem：
		// gmcs 的单格携带堆叠已满时不再合并同类掉落物。
		if !s.rules.mobGriefing.Load() || m.AllayHeld.Count >= m.AllayHeld.MaxStack() {
			m.AllayTargetID = 0
			return
		}
		radius = allayMatchingPickupRadius
	}
	if m.AllayTargetID != 0 {
		target := s.items[m.AllayTargetID]
		if allayTargetInRange(m, target, radius) && allayWantsItem(m, target) {
			return
		}
	}
	m.AllayTargetID = 0
	if m.AllaySearchCooldown > 0 {
		return
	}
	if len(s.items) == 0 {
		m.AllaySearchCooldown = allaySearchCooldownTicks
		return
	}
	var nearest *itemEntity
	nearestDistanceSq := radius * radius
	heldEmpty := m.AllayHeld.IsEmpty()
	dim, mx, my, mz := m.Dim, m.X, m.Y, m.Z
	for _, e := range s.items {
		if e == nil || e.Dim != dim || e.Stack.IsEmpty() || e.PickupDelayTicks > 0 {
			continue
		}
		if !heldEmpty && !allayConsidersItemEqual(m.AllayHeld, e.Stack) {
			continue
		}
		dx, dy, dz := e.X-mx, e.Y-my, e.Z-mz
		distanceSq := dx*dx + dy*dy + dz*dz
		if distanceSq > nearestDistanceSq {
			continue
		}
		nearest = e
		nearestDistanceSq = distanceSq
	}
	if nearest != nil {
		m.AllayTargetID = nearest.ID
	} else {
		m.AllaySearchCooldown = allaySearchCooldownTicks
	}
}

// allayTargetInRange 报告掉落物是否仍是 Allay 的有效拾取目标：仍在本 tick
// 的掉落物表里（由调用方按 ID 取出）、同维度、非空堆且在 radius 内。
// 目标被其他拾取方拿走或水流冲远时返回 false，调用方据此清除目标。
func allayTargetInRange(m *mob, target *itemEntity, radius float64) bool {
	if target == nil || m == nil || target.Dim != m.Dim || target.Stack.IsEmpty() {
		return false
	}
	dx, dy, dz := target.X-m.X, target.Y-m.Y, target.Z-m.Z
	return dx*dx+dy*dy+dz*dz <= radius*radius
}

// tickAllayChase 让 Allay 沿三维空气路径朝当前目标飞行一步，靠近到
// allayPickupReach 后才把物品收进 AllayHeld；返回是否发生了位移。调用方
// 持有 entityMu，并把返回值写进本 tick 的移动同步列表（客户端因此能看到
// Allay 飞过去的过程）。飞行路线会绕开实心方块，找不到路径时原地等待。
func (s *Server) tickAllayChase(m *mob, pickups *[]pendingAllayPickup, equipment *[]pendingPacket) bool {
	if m == nil || m.Kind != mobAllay || !s.itemsEnabled || m.AllayTargetID == 0 {
		return false
	}
	target := s.items[m.AllayTargetID]
	radius := allayPickupRadius
	if !m.AllayHeld.IsEmpty() {
		radius = allayMatchingPickupRadius
	}
	if !allayTargetInRange(m, target, radius) || !allayWantsItem(m, target) {
		// 目标消失、超出半径或不再同类：放手，下一 tick 由 tickAllayTarget
		// 重新选择。
		m.AllayTargetID = 0
		return false
	}
	dx, dy, dz := target.X-m.X, target.Y-m.Y, target.Z-m.Z
	if dx*dx+dy*dy+dz*dz <= allayPickupReach*allayPickupReach {
		// 仍在拾取延迟中的掉落物（例如它自己刚投递的那一份）停在旁边等。
		if target.PickupDelayTicks > 0 {
			return false
		}
		s.allayCollect(m, target, pickups, equipment)
		return false
	}
	return s.moveAllayFlightToward(s.worldFor(m.Dim), m, target.X, target.Y, target.Z, allayFlySpeed)
}

// followAllayPath 沿 Allay 的三维空气路径前进一步。与通用的
// followFlyingPath 相比，它在斜向一步会擦到墙角的体素时，先尝试沿单轴
// 移动（x 或 z），避免 Allay 卡在门洞内侧的拐角：A* 节点是门洞中心，
// 但从门洞中心直接斜向下一节点时，步进落点仍可能落在门框方块内。
// 调用方必须持有 entityMu。
func (s *Server) followAllayPath(w *world.World, m *mob, speed float64) bool {
	for m.PathStep < len(m.Path) {
		node := m.Path[m.PathStep]
		centerX, centerY, centerZ := float64(node.X)+0.5, float64(node.Y), float64(node.Z)+0.5
		dx, dy, dz := centerX-m.X, centerY-m.Y, centerZ-m.Z
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if distance <= 0.4 {
			m.PathStep++
			continue
		}
		step := min(speed, distance)
		invDistStep := step / distance
		stepX := dx * invDistStep
		stepZ := dz * invDistStep
		stepY := dy * invDistStep
		// 首选完整三维步进；被门框/墙角挡住时退化为单轴步进。
		options := [3][2]float64{
			{stepX, stepZ},
			{stepX, 0},
			{0, stepZ},
		}
		for i, option := range options {
			if option[0] == 0 && option[1] == 0 {
				continue
			}
			nx, nz := m.X+option[0], m.Z+option[1]
			ny := m.Y
			if i == 0 {
				ny = m.Y + stepY
			}
			if s.mobNodeClear(w, int(math.Floor(nx)), int(math.Floor(ny)), int(math.Floor(nz)), m.Kind) {
				m.X, m.Y, m.Z = nx, ny, nz
				m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
				return true
			}
		}
		return false
	}
	return false
}

// moveAllayFlightToward 让 Allay 朝 (x,y,z) 飞一步：优先沿已有三维空气
// 路径前进；没有路径时按冷却用 world.FindPath3D 规划绕障路线；只有在落点
// 碰撞盒全部为空气时才允许直线靠近。任何分支都不会把 Allay 移进实心方块。
//
// 原版 Allay 通过 Brain 的 MoveToTargetSink 朝掉落物移动，这里用固定步长 +
// 三维 A* 近似，未与反编译参数逐项对拍。调用方必须持有 entityMu。
func (s *Server) moveAllayFlightToward(w *world.World, m *mob, x, y, z, speed float64) bool {
	if w == nil {
		// 没有世界/方块数据时无法判断碰撞：宁可原地等待，也不穿墙。
		return false
	}
	speed *= mobMovementMultiplier(m)
	if m.PathCooldown > 0 {
		m.PathCooldown--
	}
	// 1) 沿活动路径前进；目标横向移动超过 2 格时丢弃旧路径（与 navigateMob
	// 的失效规则一致），避免追着旧目标留下的路线飞。
	if m.Path3D && len(m.Path) > 0 {
		if math.Abs(m.PathGoalX-x) > 2 || math.Abs(m.PathGoalZ-z) > 2 {
			m.clearPath()
			m.PathStep = 0
			m.Path3D = false
		} else if s.followAllayPath(w, m, speed) {
			return true
		} else {
			m.clearPath()
			m.PathStep = 0
			m.Path3D = false
		}
	}
	// 2) 没有路径且冷却结束：规划到目标方块的三维空气路径。A* 只把
	// mobNodeClear 的节点当作可通行，因此路线会绕开实心方块。
	if m.PathCooldown == 0 {
		grid := s.withPathCheck(w, m.Kind, mobPathModeAllay)
		from := world.PathNode{X: int(math.Floor(m.X)), Y: int(math.Floor(m.Y)), Z: int(math.Floor(m.Z))}
		goal := world.PathNode{X: int(math.Floor(x)), Y: int(math.Floor(y)), Z: int(math.Floor(z))}
		limits := world.DefaultPath3DLimits()
		limits.MaxNodes = allayPathMaxNodes
		limits.MaxRange = allayPathMaxRange
		path := s.planMobPath3DWithCosts(m, grid, s.mobPath3DCostForMode(w, m, mobPathModeAllay), from, goal, limits)
		if len(path) > 0 {
			m.Path = path
			m.PathStep = 0
			m.Path3D = true
			m.PathGoalX, m.PathGoalZ = x, z
			m.PathCooldown = allayPathRefreshTicks
			if s.followAllayPath(w, m, speed) {
				return true
			}
			// 路径第一步就被方块挡住（地形刚变化）：丢弃路径，等待重算。
			m.clearPath()
			m.PathStep = 0
			m.Path3D = false
			m.PathCooldown = allayPathFailCooldownTicks
		} else {
			// 无路径（或目标已在 A* 到达判定的一格内）：按冷却重试，但
			// 仍允许下面在落点净空时直线接近目标。
			m.PathCooldown = allayPathFailCooldownTicks
		}
	}
	// 3) 原版 FlyingPathNavigation 对齐：寻路失败时不盲目直线趋近远处不可达目标；
	// 仅当目标已在末段范围（A* 终点可能停在目标邻格，最远约 2.12 格）且落点净空时直线靠近。
	dx, dy, dz := x-m.X, y-m.Y, z-m.Z
	if dx*dx+dy*dy+dz*dz > 2.25*2.25 {
		return false
	}
	return s.moveAllayFlightStep(w, m, x, y, z, speed)
}

// moveAllayFlightStep 朝目标直线飞一小步；落点碰撞盒必须全部为空气，否则
// 不移动。调用方必须持有 entityMu。
func (s *Server) moveAllayFlightStep(w *world.World, m *mob, x, y, z, speed float64) bool {
	dx, dy, dz := x-m.X, y-m.Y, z-m.Z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance < 0.05 {
		return false
	}
	step := min(speed, distance)
	invDistStep := step / distance
	nx, ny, nz := m.X+dx*invDistStep, m.Y+dy*invDistStep, m.Z+dz*invDistStep
	if !s.mobNodeClear(w, int(math.Floor(nx)), int(math.Floor(ny)), int(math.Floor(nz)), m.Kind) {
		return false
	}
	m.X, m.Y, m.Z = nx, ny, nz
	m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
	return true
}

// allayCollect 把掉落物按堆叠上限移入 AllayHeld；调用方持有 entityMu。
// 空手时整堆收下（不超过 MaxStack）；携带同类堆叠时只取到 MaxStack，剩余数量留在掉落物实体上
// （对应原版 InventoryCarrier.pickUpItem 的 addItem 语义，既不复制物品，
// 也不会给客户端留下数量错误的 Item 元数据）。
func (s *Server) allayCollect(m *mob, target *itemEntity, pickups *[]pendingAllayPickup, equipment *[]pendingPacket) {
	if m == nil || target == nil || target.Stack.Count <= 0 {
		return
	}
	taken := target.Stack.Count
	if m.AllayHeld.IsEmpty() {
		maxStack := target.Stack.MaxStack()
		if maxStack <= 0 {
			m.AllayTargetID = 0
			return
		}
		m.AllayHeld = target.Stack
		if taken > maxStack {
			taken = maxStack
			m.AllayHeld.Count = taken
		}
	} else {
		maxStack := m.AllayHeld.MaxStack()
		if maxStack <= 0 {
			m.AllayTargetID = 0
			return
		}
		room := maxStack - m.AllayHeld.Count
		if room <= 0 {
			m.AllayTargetID = 0
			return
		}
		taken = min(room, target.Stack.Count)
		m.AllayHeld.Count += taken
	}
	m.AllayHeldTicks = allayDeliveryTicks
	m.AllayTargetID = 0
	// 丢弃上一目标的残余路径：投递完成后的新目标必须重新规划。
	m.clearPath()
	m.PathStep = 0
	m.Path3D = false
	removed := taken >= target.Stack.Count
	remaining := item.Stack{}
	if removed {
		delete(s.items, target.ID)
	} else {
		target.Stack.Count -= taken
		remaining = target.Stack
	}
	*pickups = append(*pickups, pendingAllayPickup{
		itemID: target.ID, allayID: m.ID, dim: target.Dim,
		x: target.X, y: target.Y, z: target.Z, count: taken,
		removed: removed, remaining: remaining,
	})
	if equipment != nil {
		*equipment = append(*equipment, pendingPacket{
			dim: m.Dim, x: m.X, z: m.Z, packet: allayHeldEquipmentMetadata(m),
		})
	}
}
