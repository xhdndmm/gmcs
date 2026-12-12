//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 架子（minecraft:*_shelf，1.21.9 起的木质储物方块）基础存储。
//
// 对照 1.21.11 reports/blocks.json：
//   - 方块实体类型是 minecraft:shelf，内容为 3 个物品槽位（NBT Items）；
//   - 方块状态属性为 facing（north/south/west/east）× powered（true/false）×
//     side_chain（unconnected/right/center/left）× waterlogged（true/false），
//     共 64 个状态。属性按名称排序、最后一项变化最快，所以状态 ID 可以按
//     “默认状态 - 9 + facing×16 + powered×8 + side_chain×2 + waterlogged”
//     计算：默认状态是 facing=north、powered=false、side_chain=unconnected、
//     waterlogged=false，在方块状态范围内偏移 9。
//
// 已实现：右键按 facing 的局部横轴三等分命中槽位、放入/取出物品、3 个槽位随
// 方块实体持久化、破坏时掉出内容物、放置时按点击面/玩家朝向设置 facing、
// 内容变化时按相邻红石信号更新 powered。
//
// 近似与未验证项：
//   - 1.21.11 的 shelf 没有整型 power 属性，只有布尔 powered；其原版语义未能
//     确认（没有可对照的服务端源码），这里按“相邻红石信号 > 0”在放置与内容
//     变化时更新它。没有红石更新订阅，信号变化后不会立即重新计算。
//   - side_chain（相邻架子连接）未跟随邻居更新，保持放置时的 unconnected，
//     客户端据此渲染的相邻连接外观与列表状态可能不一致。
//   - 原版把放入的整组物品显示在架子上，content 也在破坏时写进架子物品的
//     minecraft:container 组件；gmcs 没有架子方块实体的客户端同步（Block
//     Entity Data 未建模），因此物品只保存在服务端方块实体里，破坏时直接
//     生成掉落物而不是写入容器组件。
//   - 放入/取出按整组堆栈处理（右键一次搬完整组）；原版更细的交互粒度
//     （例如潜行时的单件搬运）未确认，未实现。
//   - 放置不校验附着支撑（原版架子是否需要背后支撑未确认），也不做相邻架子的
//     side_chain 重算。

const (
	// shelfBlockEntityName 是架子方块实体类型名（全部木质变体共用）。
	shelfBlockEntityName = "minecraft:shelf"
	// shelfSlots 是架子的槽位数（原版 ShelfBlockEntity 3 个槽位）。
	shelfSlots = 3
	// shelfFacingStride 是 facing 属性在状态 ID 中的步长。
	shelfFacingStride = 16
	// shelfPoweredStride 是 powered 属性的步长。
	shelfPoweredStride = 8
	// shelfSideChainStride 是 side_chain 属性的步长。
	shelfSideChainStride = 2
	// shelfDefaultOffset 是默认状态（north/false/unconnected/false）在方块
	// 状态范围内的偏移：powered=false 的 8 + waterlogged=false 的 1。
	shelfDefaultOffset = shelfPoweredStride + 1
	// shelfStateCount 是单个架子的状态总数：facing 4 × powered 2 ×
	// side_chain 4 × waterlogged 2 = 64（即状态范围边界，等于 4 个 facing 步长）。
	shelfStateCount = shelfFacingStride * 4
)

// shelfSideChains 是 side_chain 属性的取值顺序（blocks.json 的枚举顺序）。
var shelfSideChains = [4]string{"unconnected", "right", "center", "left"}

// shelfBlockNames 是全部木质架子变体（1.21.11 的 12 种木材）。
var shelfBlockNames = [...]string{
	"minecraft:acacia_shelf",
	"minecraft:bamboo_shelf",
	"minecraft:birch_shelf",
	"minecraft:cherry_shelf",
	"minecraft:crimson_shelf",
	"minecraft:dark_oak_shelf",
	"minecraft:jungle_shelf",
	"minecraft:mangrove_shelf",
	"minecraft:oak_shelf",
	"minecraft:pale_oak_shelf",
	"minecraft:spruce_shelf",
	"minecraft:warped_shelf",
}

// shelfNameSet 供交互热路径按方块名查表。
var shelfNameSet = func() map[string]struct{} {
	names := make(map[string]struct{}, len(shelfBlockNames))
	for _, name := range shelfBlockNames {
		names[name] = struct{}{}
	}
	return names
}()

// isShelfBlockName 报告方块名是否为架子（任一种木质变体）。
func isShelfBlockName(name string) bool {
	_, ok := shelfNameSet[name]
	return ok
}

// shelfSideChainOrdinal 返回 side_chain 取值的序号；未知取值返回 false。
func shelfSideChainOrdinal(chain string) (int, bool) {
	for index, value := range shelfSideChains {
		if value == chain {
			return index, true
		}
	}
	return 0, false
}

// shelfBlockEntity 返回架子方块实体类型 ID。注册表是全局静态数据，因此
// 包级缓存一次；缺失时架子交互整体禁用（宁可不支持，也不写错误的协议数据）。
var shelfBlockEntity = sync.OnceValue(func() shelfBlockEntityType {
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", shelfBlockEntityName)
	return shelfBlockEntityType{typeID: typeID, ok: ok}
})

// shelfBlockEntityType 是架子方块实体类型 ID 的解析结果。
type shelfBlockEntityType struct {
	typeID int32
	ok     bool
}

// shelfStateInfo 是架子方块状态解码出的属性。
type shelfStateInfo struct {
	name        string
	facing      string
	sideChain   string
	powered     bool
	waterlogged bool
}

// shelfState 按属性返回架子方块状态。blockName 必须是 12 种木质变体之一。
func shelfState(blockName, facing, sideChain string, powered, waterlogged bool) (uint16, bool) {
	if !isShelfBlockName(blockName) {
		return 0, false
	}
	def, ok := registry.BlockStateIDs[blockName]
	if !ok {
		return 0, false
	}
	facingOrdinal, ok := horizontalFacingOrdinal(facing)
	if !ok {
		return 0, false
	}
	chainOrdinal, ok := shelfSideChainOrdinal(sideChain)
	if !ok {
		return 0, false
	}
	offset := int(def) - shelfDefaultOffset + facingOrdinal*shelfFacingStride + chainOrdinal*shelfSideChainStride
	if !powered {
		offset += shelfPoweredStride
	}
	if !waterlogged {
		offset++
	}
	if offset < 0 {
		return 0, false
	}
	state := uint16(offset)
	// 校验仍在同一方块的状态范围内（防止注册表变化时越界到相邻方块）。
	if name, ok := registry.BlockNameByState(state); !ok || name != blockName {
		return 0, false
	}
	return state, true
}

// shelfStateOf 解码架子方块状态；非架子方块返回 false。
func shelfStateOf(state uint16) (shelfStateInfo, bool) {
	name, ok := registry.BlockNameByState(state)
	if !ok || !isShelfBlockName(name) {
		return shelfStateInfo{}, false
	}
	def, ok := registry.BlockStateIDs[name]
	if !ok {
		return shelfStateInfo{}, false
	}
	offset := int(state) - (int(def) - shelfDefaultOffset)
	if offset < 0 || offset >= shelfStateCount {
		return shelfStateInfo{}, false
	}
	info := shelfStateInfo{name: name}
	info.facing = horizontalFacings[offset/shelfFacingStride]
	offset %= shelfFacingStride
	info.powered = offset/shelfPoweredStride == 0
	offset %= shelfPoweredStride
	info.sideChain = shelfSideChains[offset/shelfSideChainStride]
	info.waterlogged = offset%shelfSideChainStride == 0
	return info, true
}

// shelfContents 读取架子的 3 个槽位；方块实体读取失败时返回 false。
func (s *Server) shelfContents(w *world.World, pos [3]int) ([shelfSlots]item.Stack, bool) {
	var slots [shelfSlots]item.Stack
	if w == nil {
		return slots, false
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		return slots, false
	}
	for i := range slots {
		if i < len(entity.Items) {
			slots[i] = stackFromContainer(entity.Items[i])
		}
	}
	return slots, true
}

// saveShelf 把 3 个槽位写回方块实体，并同步方块状态。
// 调用方必须持有 containerTransferMu（或独自拥有该方块实体）。
func (s *Server) saveShelf(dim world.Dimension, pos [3]int, slots *[shelfSlots]item.Stack) bool {
	entityType := shelfBlockEntity()
	if !entityType.ok {
		return false
	}
	w := s.worldFor(dim)
	if w == nil {
		return false
	}
	items := make([]world.ContainerItem, shelfSlots)
	for i := range slots {
		items[i] = containerItemFromStack(slots[i])
	}
	err := w.SetBlockEntity(pos[0], pos[1], pos[2], world.BlockEntity{
		TypeID: entityType.typeID,
		Items:  items,
	})
	if err != nil {
		slog.Error("保存架子内容失败", "dimension", dim, "x", pos[0], "y", pos[1], "z", pos[2], "error", err)
		return false
	}
	s.syncShelfState(dim, w, pos)
	return true
}

// syncShelfState 按当前红石信号更新 powered（其它属性保持不变）并广播方块更新。
func (s *Server) syncShelfState(dim world.Dimension, w *world.World, pos [3]int) bool {
	if w == nil {
		return false
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	info, ok := shelfStateOf(current)
	if !ok {
		slog.Error("架子方块状态无法解析", "x", pos[0], "y", pos[1], "z", pos[2], "state", current)
		return false
	}
	powered := s.bestNeighborSignal(w, pos) > 0
	if powered == info.powered {
		return true
	}
	next, ok := shelfState(info.name, info.facing, info.sideChain, powered, info.waterlogged)
	if !ok {
		return false
	}
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
		slog.Error("保存架子方块状态失败", "dimension", dim, "x", pos[0], "y", pos[1], "z", pos[2], "state", next)
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	return true
}

// mutateShelf 在 containerTransferMu 下对架子执行一次“读 → 改写 → 写回”事务
// （与原版对 BlockEntity 的同步修改等价）。mutate 返回 false 表示内容不变。
// 返回 false 表示方块实体不可读/写（调用方应放弃交互）。
func (s *Server) mutateShelf(dim world.Dimension, pos [3]int, mutate func(*[shelfSlots]item.Stack) bool) bool {
	w := s.worldFor(dim)
	if w == nil || !shelfBlockEntity().ok {
		return false
	}
	s.containerTransferMu.Lock()
	defer s.containerTransferMu.Unlock()
	slots, ok := s.shelfContents(w, pos)
	if !ok {
		return false
	}
	if !mutate(&slots) {
		return true
	}
	return s.saveShelf(dim, pos, &slots)
}

// shelfHitSlotForFacing 返回点击位置沿架子正面（facing）局部横轴命中的槽位
// （0–2）。偏移量与雕纹书架的列映射一致（见 bookshelfColumnForFacing）。
func shelfHitSlotForFacing(front string, use protocol.UseItemOn) (int, bool) {
	return bookshelfColumnForFacing(front, use)
}

// tryUseShelf 实现架子右键放入/取出：命中槽位有物品则整组取出，空槽则把
// 手中整组物品放上去。返回 true 表示交互已被处理（不再放置方块）。
func (s *Server) tryUseShelf(player *session, use protocol.UseItemOn, current uint16) bool {
	info, ok := shelfStateOf(current)
	if !ok {
		return false
	}
	slot, ok := shelfHitSlotForFacing(info.facing, use)
	if !ok {
		return false
	}
	pos := [3]int{use.X, use.Y, use.Z}
	heldSlot := player.selectedHotbarSlot()
	held := player.inventory.Get(heldSlot)
	var (
		taken    item.Stack
		inserted bool
	)
	if !s.mutateShelf(player.dimensionID(), pos, func(slots *[shelfSlots]item.Stack) bool {
		if stack := slots[slot]; !stack.IsEmpty() {
			taken = stack
			slots[slot] = item.Empty()
			return true
		}
		if held.IsEmpty() {
			return false
		}
		slots[slot] = held
		inserted = true
		return true
	}) {
		return false
	}
	switch {
	case !taken.IsEmpty():
		s.givePlayerItem(player, taken)
	case inserted:
		// 整组放入：清空手持槽位（与原版把整组物品放上架子等价）。
		player.inventory.Set(heldSlot, item.Empty())
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(heldSlot), item.Empty().AppendSlot(nil)))
		player.cancelUseItem()
	}
	return true
}

// shelfPlacementState 返回放置架子时应使用的方块状态：facing 由点击的水平面
// 决定（架子朝向点击面外侧），点击上/下面时退化为玩家水平朝向；powered 取
// 目标位置当前的红石信号；side_chain 保持 unconnected；waterlogged 沿用通用
// 放置规则算出的值。
func (s *Server) shelfPlacementState(blockName string, state uint16, w *world.World, pos [3]int, yaw float32, use protocol.UseItemOn) (uint16, bool) {
	facing := yawToFacing(yaw)
	if use.Direction >= 2 && use.Direction <= 5 {
		facing = oppositeDir(faceNames[use.Direction])
	}
	powered := false
	if w != nil {
		powered = s.bestNeighborSignal(w, pos) > 0
	}
	return shelfState(blockName, facing, "unconnected", powered, registry.IsWaterloggedState(state))
}

// dropShelfContents 把架子 3 个槽位的内容掉落到世界并删除方块实体
// （原版 BaseContainerBlockEntity.preRemoveSideEffects 的容器内容掉落）。
func (s *Server) dropShelfContents(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		return
	}
	for _, slot := range entity.Items {
		if slot.IsEmpty() {
			continue
		}
		stack := stackFromContainer(slot)
		vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
		s.spawnItem(dim, stack, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, vx, 0.2, vz, itemPickupDelayPlayer)
	}
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Error("清除架子方块实体失败", "x", x, "y", y, "z", z, "error", err)
	}
}
