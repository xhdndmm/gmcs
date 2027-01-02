//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"

	"gmcs/internal/config"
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
//     确认（没有可对照的服务端源码），这里按“相邻红石信号 > 0”在放置、内容
//     变化与红石邻居更新时重新计算它。
//   - side_chain（相邻架子连接）按 facing 的左右水平邻居重算：左右都连接为
//     center、仅一侧为 left/right。原版是否要求相邻架子 facing 相同未在仓库
//     内核对，这里按“同朝向才连接”处理。
//   - 内容变化时向附近玩家发送 Block Entity Data（Items 列表：Slot/id/count）。
//     原版物品堆栈 NBT 还包含 components，gmcs 的 ContainerItem 只保存数据
//     组件的网络负载（不是 NBT），因此这里省略 components：普通物品与默认
//     组件一致，附魔/自定义名称等特殊组件不会在架子上显示。破坏时仍直接
//     生成掉落物而不是写入架子物品的 minecraft:container 组件。
//   - 非潜行右键一次搬运整组堆栈；潜行右键一次只搬运 1 件（gmcs 交互约定）。
//     注意：1.21.11 反编译的 ShelfBlock.useItemOn 没有潜行分支（未通电时
//     与手持堆栈整组交换，通电时 swapHotbar 与快捷栏交换），这里的潜行
//     单件行为是 gmcs 的近似，未与原版逐项对齐。
//   - 放置不校验附着支撑（原版架子是否需要背后支撑未确认）。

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

// isShelfState 报告方块状态是否为架子。
func isShelfState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	t := shelfStateTable()
	if !t.ok || state < t.minState || state > t.maxState {
		return false
	}
	return t.valid[state-t.minState]
}

// shelfSideChainOrdinal 返回 side_chain 取值的序号；未知取值返回 false。
func shelfSideChainOrdinal(chain string) (int, bool) {
	switch chain {
	case "unconnected":
		return 0, true
	case "right":
		return 1, true
	case "center":
		return 2, true
	case "left":
		return 3, true
	default:
		return 0, false
	}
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
	base        uint16
	facingOrd   uint8
	chainOrd    uint8
	powered     bool
	waterlogged bool
}

type shelfVariantRange struct {
	base int
	ok   bool
}

type shelfStateTableData struct {
	minState uint16
	maxState uint16
	ok       bool
	byState  []shelfStateInfo
	valid    []bool
	variants map[string]shelfVariantRange
	leftOff  [4][3]int
	rightOff [4][3]int
}

var shelfStateTable = sync.OnceValue(func() shelfStateTableData {
	var data shelfStateTableData
	for i, f := range horizontalFacings {
		data.leftOff[i] = offsetDir([3]int{}, counterClockwiseDir(f))
		data.rightOff[i] = offsetDir([3]int{}, clockwiseDir(f))
	}
	data.variants = make(map[string]shelfVariantRange, len(shelfBlockNames))
	first := true
	for _, name := range shelfBlockNames {
		def, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		base := int(def) - shelfDefaultOffset
		if base < 0 {
			continue
		}
		data.variants[name] = shelfVariantRange{base: base, ok: true}
		minS := uint16(base)
		maxS := uint16(base + shelfStateCount - 1)
		if first {
			data.minState, data.maxState = minS, maxS
			first = false
		} else {
			if minS < data.minState {
				data.minState = minS
			}
			if maxS > data.maxState {
				data.maxState = maxS
			}
		}
	}
	if first {
		return data
	}
	size := int(data.maxState-data.minState) + 1
	data.byState = make([]shelfStateInfo, size)
	data.valid = make([]bool, size)
	for _, name := range shelfBlockNames {
		vr, ok := data.variants[name]
		if !ok {
			continue
		}
		for offset := 0; offset < shelfStateCount; offset++ {
			st := uint16(vr.base + offset)
			resolved, ok := registry.BlockNameByState(st)
			if !ok || resolved != name {
				continue
			}
			rem := offset
			facingOrd := rem / shelfFacingStride
			facing := horizontalFacings[facingOrd]
			rem %= shelfFacingStride
			powered := rem/shelfPoweredStride == 0
			rem %= shelfPoweredStride
			chainOrd := rem / shelfSideChainStride
			sideChain := shelfSideChains[chainOrd]
			waterlogged := rem%shelfSideChainStride == 0
			idx := int(st - data.minState)
			data.byState[idx] = shelfStateInfo{
				name:        name,
				facing:      facing,
				sideChain:   sideChain,
				base:        uint16(vr.base),
				facingOrd:   uint8(facingOrd),
				chainOrd:    uint8(chainOrd),
				powered:     powered,
				waterlogged: waterlogged,
			}
			data.valid[idx] = true
		}
	}
	data.ok = true
	return data
})

// shelfState 按属性返回架子方块状态。blockName 必须是 12 种木质变体之一。
func shelfState(blockName, facing, sideChain string, powered, waterlogged bool) (uint16, bool) {
	t := shelfStateTable()
	if !t.ok {
		return 0, false
	}
	vr, ok := t.variants[blockName]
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
	offset := vr.base + facingOrdinal*shelfFacingStride + chainOrdinal*shelfSideChainStride
	if !powered {
		offset += shelfPoweredStride
	}
	if !waterlogged {
		offset++
	}
	if offset < int(t.minState) || offset > int(t.maxState) {
		return 0, false
	}
	state := uint16(offset)
	if !t.valid[state-t.minState] || t.byState[state-t.minState].name != blockName {
		return 0, false
	}
	return state, true
}

// shelfStateOf 解码架子方块状态；非架子方块返回 false。
func shelfStateOf(state uint16) (shelfStateInfo, bool) {
	if state == world.AirBlock {
		return shelfStateInfo{}, false
	}
	t := shelfStateTable()
	if !t.ok || state < t.minState || state > t.maxState {
		return shelfStateInfo{}, false
	}
	idx := state - t.minState
	if !t.valid[idx] {
		return shelfStateInfo{}, false
	}
	return t.byState[idx], true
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
	s.r1307SyncShelfBlockEntity(entityType.typeID, dim, pos, slots)
	return true
}

// syncShelfBlockEntity 把架子方块实体数据（3 个槽位的物品列表）作为
// Block Entity Data 包发给同一维度附近的玩家，使客户端能显示架子上的物品。
// 原版在方块实体数据变化时由 ChunkHolder.broadcastBlockEntity 发送；
// gmcs 在每次保存架子内容后主动重发完整的 Items 列表。
func (s *Server) syncShelfBlockEntity(dim world.Dimension, pos [3]int, slots *[shelfSlots]item.Stack) {
	entityType := shelfBlockEntity()
	if !entityType.ok {
		return
	}
	s.r1307SyncShelfBlockEntity(entityType.typeID, dim, pos, slots)
}

func (s *Server) r1307SyncShelfBlockEntity(typeID int32, dim world.Dimension, pos [3]int, slots *[shelfSlots]item.Stack) {
	packet := encodeShelfBlockEntityData(typeID, pos, slots)
	s.writeToNearbyPlayers(packet, dim, float64(pos[0])+0.5, float64(pos[2])+0.5, nil)
}

// shelfBlockEntityItemEntry 是 Block Entity Data 中一个非空槽位的编码输入。
// 物品名无法解析的槽位会被丢弃（不能写出不完整的 Compound）。
type shelfBlockEntityItemEntry struct {
	slot  int
	name  string
	count int32
}

// encodeShelfBlockEntityData 编码架子方块实体的 Block Entity Data 包：
//
//	VarInt 0x06、位置（PackPosition）、VarInt 方块实体类型 ID、网络 NBT。
//
// NBT 根 Compound 含 id（TAG_String，与原版 saveWithFullMetadata 一致）与
// Items 字段：TAG_List<TAG_Compound>，每项含 Slot（TAG_Byte）、id（TAG_String）、
// count（TAG_Int）。1.20.2 起网络 NBT 的根 Compound 省略名称；components
// 省略的含义是物品使用默认数据组件（见文件顶部关于组件近似的说明）。
func encodeShelfBlockEntityData(typeID int32, pos [3]int, slots *[shelfSlots]item.Stack) []byte {
	var entries [shelfSlots]shelfBlockEntityItemEntry
	entryCount := 0
	for index, stack := range slots {
		if stack.IsEmpty() {
			continue
		}
		name, ok := registry.ItemName(stack.ItemID)
		if !ok {
			continue
		}
		entries[entryCount] = shelfBlockEntityItemEntry{slot: index, name: name, count: stack.Count}
		entryCount++
	}
	packet := make([]byte, 0, 64+entryCount*40)
	packet = protocol.AppendVarInt(packet, int32(protocol.PlayPacketIDBlockEntityData))
	packet = protocol.AppendInt64(packet, protocol.PackPosition(pos[0], pos[1], pos[2]))
	packet = protocol.AppendVarInt(packet, typeID)
	packet = append(packet, nbtTagCompound)
	packet = appendNBTFieldString(packet, "id", shelfBlockEntityName)
	packet = append(packet, nbtTagList)
	packet = appendNBTName(packet, "Items")
	packet = append(packet, nbtTagCompound)
	packet = appendInt32(packet, int32(entryCount))
	for i := 0; i < entryCount; i++ {
		entry := entries[i]
		packet = appendNBTFieldByte(packet, "Slot", byte(entry.slot))
		packet = appendNBTFieldString(packet, "id", entry.name)
		packet = appendNBTFieldInt(packet, "count", entry.count)
		packet = append(packet, nbtTagEnd)
	}
	return append(packet, nbtTagEnd)
}

// shelfConnectsAt 报告某位置是否是与 facing 同朝向的架子。
// 原版是否要求相邻架子 facing 相同未在仓库内核对；这里按“同朝向才视为
// 同一条架子链”处理，避免相反朝向的架子共享侧板外观。
func (s *Server) shelfConnectsAt(w *world.World, pos [3]int, facing string) bool {
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return false
	}
	info, ok := shelfStateOf(w.BlockAtNoLoad(pos[0], pos[1], pos[2]))
	return ok && info.facing == facing
}

// r1307ShelfSideChainOrd 按 facingOrd 的左右水平邻居计算 side_chain 序号。
func (s *Server) r1307ShelfSideChainOrd(w *world.World, pos [3]int, facingOrd uint8, facing string) uint8 {
	t := shelfStateTable()
	lo := t.leftOff[facingOrd]
	ro := t.rightOff[facingOrd]
	left := s.shelfConnectsAt(w, [3]int{pos[0] + lo[0], pos[1] + lo[1], pos[2] + lo[2]}, facing)
	right := s.shelfConnectsAt(w, [3]int{pos[0] + ro[0], pos[1] + ro[1], pos[2] + ro[2]}, facing)
	switch {
	case left && right:
		return 2 // center
	case left:
		return 3 // left
	case right:
		return 1 // right
	default:
		return 0 // unconnected
	}
}

// shelfSideChainAt 按 facing 的左右水平邻居计算 side_chain：左右都连接为
// center，仅一侧连接为 left/right，否则 unconnected。
func (s *Server) shelfSideChainAt(w *world.World, pos [3]int, facing string) string {
	facingOrd, ok := horizontalFacingOrdinal(facing)
	if !ok {
		return "unconnected"
	}
	return shelfSideChains[s.r1307ShelfSideChainOrd(w, pos, uint8(facingOrd), facing)]
}

// applyShelfState 按当前红石信号与相邻架子重算 powered/side_chain（facing 与
// waterlogged 保留），变化时写回并广播。
func (s *Server) applyShelfState(dim world.Dimension, w *world.World, pos [3]int, info shelfStateInfo) bool {
	if w == nil {
		return false
	}
	powered := s.bestNeighborSignal(w, pos) > 0
	chainOrd := s.r1307ShelfSideChainOrd(w, pos, info.facingOrd, info.facing)
	if powered == info.powered && chainOrd == info.chainOrd {
		return true
	}
	t := shelfStateTable()
	offset := int(info.base) + int(info.facingOrd)*shelfFacingStride + int(chainOrd)*shelfSideChainStride
	if !powered {
		offset += shelfPoweredStride
	}
	if !info.waterlogged {
		offset++
	}
	if !t.ok || offset < int(t.minState) || offset > int(t.maxState) {
		return false
	}
	next := uint16(offset)
	if !t.valid[next-t.minState] || t.byState[next-t.minState].base != info.base {
		return false
	}
	if !w.SetBlock(pos[0], pos[1], pos[2], next) {
		slog.Error("保存架子方块状态失败", "dimension", dim, "x", pos[0], "y", pos[1], "z", pos[2], "state", next)
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	return true
}

// syncShelfState 按当前红石信号与相邻架子更新 powered/side_chain 并广播。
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
	return s.applyShelfState(dim, w, pos, info)
}

// refreshShelfAt 重算某格架子的 powered/side_chain；非架子方块静默跳过。
func (s *Server) refreshShelfAt(dim world.Dimension, w *world.World, pos [3]int) {
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return
	}
	info, ok := shelfStateOf(w.BlockAtNoLoad(pos[0], pos[1], pos[2]))
	if !ok {
		return
	}
	s.applyShelfState(dim, w, pos, info)
}

// updateShelvesAround 在 (x, y, z) 变化后重算该格与相邻架子的 powered/
// side_chain（含目标格，便于 /setblock 等直接写入世界后补全属性）。
func (s *Server) updateShelvesAround(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	pos := [3]int{x, y, z}
	s.refreshShelfAt(dim, w, pos)
	for _, off := range neighborOffsets6 {
		s.refreshShelfAt(dim, w, [3]int{pos[0] + off[0], pos[1] + off[1], pos[2] + off[2]})
	}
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

// tryUseShelf 实现架子右键放入/取出：命中槽位有物品则取出，空槽则把手中
// 物品放上去；非潜行时搬运整组，潜行时只搬运 1 件。返回 true 表示交互已被
// 处理（不再放置方块）。
func (s *Server) tryUseShelf(player *session, use protocol.UseItemOn, current uint16) bool {
	if s == nil || player == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	info, ok := shelfStateOf(current)
	if !ok {
		return false
	}
	slot, ok := shelfHitSlotForFacing(info.facing, use)
	if !ok || slot < 0 || slot >= shelfSlots {
		return false
	}
	pos := [3]int{use.X, use.Y, use.Z}
	heldSlot := player.selectedHotbarSlot()
	held := player.inventory.Get(heldSlot)
	single := player.sneaking
	var (
		taken     item.Stack
		inserted  bool
		afterHeld item.Stack
	)
	if !s.mutateShelf(player.dimensionID(), pos, func(slots *[shelfSlots]item.Stack) bool {
		if stack := slots[slot]; !stack.IsEmpty() {
			if single {
				// 潜行取出 1 件，剩余数量留在槽位。
				taken = stack
				taken.Count = 1
				stack.Count--
				if stack.Count <= 0 {
					slots[slot] = item.Empty()
				} else {
					slots[slot] = stack
				}
			} else {
				taken = stack
				slots[slot] = item.Empty()
			}
			return true
		}
		if held.IsEmpty() {
			return false
		}
		toPlace := held.Count
		if single {
			toPlace = 1
		}
		after, consumed := player.inventory.ConsumeMatching(heldSlot, held.ItemID, toPlace)
		if !consumed {
			return false
		}
		afterHeld = after
		placed := held
		placed.Count = toPlace
		slots[slot] = placed
		inserted = true
		return true
	}) {
		return false
	}
	switch {
	case !taken.IsEmpty():
		s.givePlayerItem(player, taken)
	case inserted:
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(heldSlot), afterHeld.AppendSlot(nil)))
		player.cancelUseItem()
	}
	return true
}

// shelfPlacementState 返回放置架子时应使用的方块状态：facing 由点击的水平面
// 决定（架子朝向点击面外侧），点击上/下面时退化为玩家水平朝向；powered 取
// 目标位置当前的红石信号；side_chain 按相邻同朝向架子计算；waterlogged 沿用
// 通用放置规则算出的值。
func (s *Server) shelfPlacementState(blockName string, state uint16, w *world.World, pos [3]int, yaw float32, use protocol.UseItemOn) (uint16, bool) {
	facing := yawToFacing(yaw)
	if use.Direction >= 2 && use.Direction <= 5 {
		facing = oppositeDir(faceNames[use.Direction])
	}
	powered := false
	if w != nil {
		powered = s.bestNeighborSignal(w, pos) > 0
	}
	sideChain := s.shelfSideChainAt(w, pos, facing)
	return shelfState(blockName, facing, sideChain, powered, registry.IsWaterloggedState(state))
}

// dropShelfContents 把架子 3 个槽位的内容掉落到世界并删除方块实体
// （原版 BaseContainerBlockEntity.preRemoveSideEffects 的容器内容掉落）。
func (s *Server) dropShelfContents(dim world.Dimension, x, y, z int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	s.containerTransferMu.Lock()
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		s.containerTransferMu.Unlock()
		return
	}
	var dropsBuf [shelfSlots]item.Stack
	drops := dropsBuf[:0]
	for _, slot := range entity.Items {
		if slot.IsEmpty() {
			continue
		}
		drops = append(drops, stackFromContainer(slot))
	}
	removeErr := w.RemoveBlockEntity(x, y, z)
	s.containerTransferMu.Unlock()
	if removeErr != nil {
		slog.Error("清除架子方块实体失败", "x", x, "y", y, "z", z, "error", removeErr)
		return
	}
	for _, drop := range drops {
		s.spawnContainerDrop(dim, drop, x, y, z)
	}
}
