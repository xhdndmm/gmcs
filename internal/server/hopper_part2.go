//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// acquireTransferTarget 解析坐标处的可搬运容器（箱子类/漏斗/熔炉并注册运行时状态）。
// 非容器返回 nil。调用方必须调用返回值的 close（defer 即可）。
func (s *Server) acquireTransferTarget(dim world.Dimension, pos [3]int) *transferTarget {
	return s.acquireTransferTargetInternal(dim, pos, false)
}

// acquireTransferTargetLocked 与 acquireTransferTarget 相同，但假定调用方已持有
// containerTransferMu（例如发射器自身槽位的事务），箱子类目标不再重复加锁，
// 避免自锁（非可重入互斥锁）。
func (s *Server) acquireTransferTargetLocked(dim world.Dimension, pos [3]int) *transferTarget {
	return s.acquireTransferTargetInternal(dim, pos, true)
}

// acquireTransferTargetInternal 实现目标解析；locked 表示已持有 containerTransferMu。
func (s *Server) acquireTransferTargetInternal(dim world.Dimension, pos [3]int, locked bool) *transferTarget {
	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	state := w.BlockAt(pos[0], pos[1], pos[2])
	name, ok := s.blockNameOf(state)
	if !ok {
		return nil
	}
	// 漏斗矿车/箱子矿车是实体容器：优先于同格方块容器解析。
	if target := s.acquireVehicleTransfer(dim, pos); target != nil {
		return target
	}
	switch {
	case name == hopperBlockName:
		hopper := s.registerHopper(dim, pos[0], pos[1], pos[2])
		if hopper == nil {
			return nil
		}
		hopper.mu.Lock()
		target := &transferTarget{
			kind:  transferHopper,
			items: append([]item.Stack(nil), hopper.slots[:]...),
			inner: &hopperTransferCommit{server: s, state: hopper},
		}
		hopper.mu.Unlock()
		return target
	case s.furnaceKindOfName(name):
		furnace := s.registerFurnace(dim, pos[0], pos[1], pos[2])
		if furnace == nil {
			return nil
		}
		furnace.mu.Lock()
		target := &transferTarget{
			kind:  transferFurnace,
			items: append([]item.Stack(nil), furnace.slots[:]...),
			inner: &furnaceTransferCommit{server: s, state: furnace},
		}
		furnace.mu.Unlock()
		return target
	case name == brewingStandBlockName:
		brewing := s.registerBrewing(dim, pos[0], pos[1], pos[2])
		if brewing == nil {
			return nil
		}
		brewing.mu.Lock()
		target := &transferTarget{
			kind:  transferBrewing,
			items: append([]item.Stack(nil), brewing.slots[:]...),
			inner: &brewingTransferCommit{server: s, state: brewing},
		}
		brewing.mu.Unlock()
		return target
	case name == composterBlockName:
		return s.acquireComposterTarget(dim, pos, state)
	case name == chiseledBookshelfName:
		return s.acquireChiseledBookshelfTarget(dim, pos, locked)
	default:
		def, known := s.containerDefs[name]
		if !known || def.IsFurnace {
			return nil
		}
		return s.acquireChestTarget(dim, pos, def, locked)
	}
}

// furnaceKindOfName 报告方块名是否为熔炉类（熔炉/高炉/烟熏炉）。
func (s *Server) furnaceKindOfName(name string) bool {
	def, ok := s.containerDefs[name]
	return ok && def.IsFurnace
}

// acquireChestTarget 以事务方式获取箱子类容器的槽位：
// 容器窗口打开时直接读写 containerState（与点击共用同一把锁），
// 否则读取方块实体副本并在提交时写回；locked 为 false 时用 containerTransferMu
// 与“打开窗口时从方块实体载入”的过程串行化（locked 为 true 时调用方已持有）。
func (s *Server) acquireChestTarget(dim world.Dimension, pos [3]int, def *containerDef, locked bool) *transferTarget {
	if !locked {
		s.containerTransferMu.Lock()
	}
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container != nil {
		container.mu.Lock()
		target := &transferTarget{
			kind:  transferChest,
			items: append([]item.Stack(nil), container.slots...),
			inner: &chestTransferCommit{server: s, container: container, pos: pos, def: def, locked: locked},
		}
		container.mu.Unlock()
		return target
	}
	entity, err := s.worldFor(dim).BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		if !locked {
			s.containerTransferMu.Unlock()
		}
		return nil
	}
	slots := make([]item.Stack, def.Slots)
	for i := range slots {
		if i < len(entity.Items) {
			slots[i] = stackFromContainer(entity.Items[i])
		}
	}
	return &transferTarget{
		kind:  transferChest,
		items: slots,
		inner: &chestEntityTransferCommit{server: s, dim: dim, pos: pos, def: def, locked: locked},
	}
}

// hopperTransferCommit 提交对漏斗目标的事务。
type hopperTransferCommit struct {
	server *Server
	state  *hopperState
}

func (c *hopperTransferCommit) apply(target *transferTarget) {
	c.state.mu.Lock()
	for _, index := range target.touched {
		if index < len(c.state.slots) {
			c.state.slots[index] = target.items[index]
		}
	}
	c.state.mu.Unlock()
	c.server.flushHopper(c.state)
	c.server.refreshHopperWindow(c.state)
}

func (c *hopperTransferCommit) setHopperCooldown(sourceTick int64) {
	c.state.mu.Lock()
	defer c.state.mu.Unlock()
	if c.state.cooldown > hopperMoveItemSpeed {
		return // 已有“自定义冷却”（原版 isOnCustomCooldown）
	}
	if c.state.lastTick >= sourceTick {
		c.state.cooldown = hopperChainedCooldown
	} else {
		c.state.cooldown = hopperMoveItemSpeed
	}
}

func (c *hopperTransferCommit) close() {}

// furnaceTransferCommit 提交对熔炉目标的事务。
type furnaceTransferCommit struct {
	server *Server
	state  *furnaceState
}

func (c *furnaceTransferCommit) apply(target *transferTarget) {
	c.state.mu.Lock()
	for _, index := range target.touched {
		if index < len(c.state.slots) {
			c.state.slots[index] = target.items[index]
		}
	}
	c.state.mu.Unlock()
	c.server.flushFurnace(c.state)
	c.server.refreshFurnaceWindow(c.state)
}

func (c *furnaceTransferCommit) setHopperCooldown(int64) {}

func (c *furnaceTransferCommit) close() {}

// brewingTransferCommit 提交对酿造台目标的事务。
type brewingTransferCommit struct {
	server *Server
	state  *brewingState
}

func (c *brewingTransferCommit) apply(target *transferTarget) {
	c.state.mu.Lock()
	for _, index := range target.touched {
		if index < len(c.state.slots) {
			c.state.slots[index] = target.items[index]
		}
	}
	c.state.dirty = true
	c.state.mu.Unlock()
	c.server.flushBrewing(c.state)
	c.server.refreshBrewingWindow(c.state)
}

func (c *brewingTransferCommit) setHopperCooldown(int64) {}

func (c *brewingTransferCommit) close() {}

// chestTransferCommit 提交对“已打开窗口”的箱子类容器事务。
type chestTransferCommit struct {
	server    *Server
	container *containerState
	pos       [3]int
	def       *containerDef
	// locked 为 true 时 containerTransferMu 由外层持有，close 不解锁。
	locked bool
}

func (c *chestTransferCommit) apply(target *transferTarget) {
	c.container.mu.Lock()
	for _, index := range target.touched {
		if index < len(c.container.slots) {
			c.container.slots[index] = target.items[index]
		}
	}
	c.container.mu.Unlock()
	c.server.flushContainer(c.container)
	// 广播改动槽位（观察者需要看到漏斗搬运的结果）。
	for _, index := range target.touched {
		c.container.mu.Lock()
		stack := item.Empty()
		if index < len(c.container.slots) {
			stack = c.container.slots[index]
		}
		c.container.mu.Unlock()
		c.server.broadcastContainerSlot(c.container, index, stack, nil)
	}
}

func (c *chestTransferCommit) setHopperCooldown(int64) {}

func (c *chestTransferCommit) close() {
	if !c.locked {
		c.server.containerTransferMu.Unlock()
	}
}

// chestEntityTransferCommit 提交对“未打开”的箱子类容器事务（读写方块实体）。
type chestEntityTransferCommit struct {
	server *Server
	dim    world.Dimension
	pos    [3]int
	def    *containerDef
	// locked 为 true 时 containerTransferMu 由外层持有，close 不解锁。
	locked bool
}

func (c *chestEntityTransferCommit) apply(target *transferTarget) {
	entity := world.BlockEntity{
		TypeID: c.def.BlockEntityTypeID,
		Items:  make([]world.ContainerItem, len(target.items)),
	}
	for i, stack := range target.items {
		entity.Items[i] = containerItemFromStack(stack)
	}
	if err := c.server.worldFor(c.dim).SetBlockEntity(c.pos[0], c.pos[1], c.pos[2], entity); err != nil {
		slog.Error("写回容器内容失败", "x", c.pos[0], "y", c.pos[1], "z", c.pos[2], "error", err)
	}
}

func (c *chestEntityTransferCommit) setHopperCooldown(int64) {}

func (c *chestEntityTransferCommit) close() {
	if !c.locked {
		c.server.containerTransferMu.Unlock()
	}
}

// refreshHopperWindow 在漏斗窗口打开时把槽位同步给观察者。
func (s *Server) refreshHopperWindow(state *hopperState) {
	key := containerKey{dim: state.dim, x: state.pos[0], y: state.pos[1], z: state.pos[2]}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container == nil {
		return
	}
	state.mu.Lock()
	slots := append([]item.Stack(nil), state.slots[:]...)
	state.mu.Unlock()
	for index, stack := range slots {
		s.broadcastContainerSlot(container, index, stack, nil)
	}
}

// refreshFurnaceWindow 在熔炉窗口打开时把槽位同步给观察者。
func (s *Server) refreshFurnaceWindow(state *furnaceState) {
	key := containerKey{dim: state.dim, x: state.pos[0], y: state.pos[1], z: state.pos[2]}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container == nil || container.furnace != state {
		return
	}
	state.mu.Lock()
	slots := append([]item.Stack(nil), state.slots[:]...)
	state.mu.Unlock()
	for index, stack := range slots {
		s.broadcastContainerSlot(container, index, stack, nil)
	}
}

// updateHopperEnabled 按相邻信号更新漏斗的 enabled 属性
// （原版 HopperBlock.checkPoweredState：enabled = !hasNeighborSignal）。
func (s *Server) refreshHopperEnabled(w *world.World, pos [3]int, state uint16) {
	name, props, ok := registry.StateProps(state)
	if !ok || name != hopperBlockName {
		return
	}
	powered := s.bestNeighborSignal(w, pos) > 0
	if powered == (props["enabled"] == "false") {
		return // 已一致
	}
	next := cloneProps(props)
	if powered {
		next["enabled"] = "false"
	} else {
		next["enabled"] = "true"
	}
	s.setRedstoneBlock(w, pos[0], pos[1], pos[2], hopperBlockName, next)
}

// orientHopperPlacement 按点击面设置漏斗朝向（原版 HopperBlock.getStateForPlacement：
// facing = 点击面反方向，竖直方向退化为 DOWN；enabled 初始为 true）。
func orientHopperPlacement(clickedFace int) (uint16, bool) {
	faces := [6]string{"down", "up", "north", "south", "west", "east"}
	if clickedFace < 0 || clickedFace >= len(faces) {
		return 0, false
	}
	facing := oppositeDir(faces[clickedFace])
	if facing == "up" || facing == "down" {
		facing = "down"
	}
	state, ok := registry.BlockStateWithProps(hopperBlockName, map[string]string{
		"facing":  facing,
		"enabled": "true",
	})
	return state, ok
}

// acquireVehicleTransfer 以快照事务方式获取矿车库存。箱子矿车 27 格、
// 漏斗矿车 5 格；普通载具不参与漏斗搬运。
func (s *Server) acquireVehicleTransfer(dim world.Dimension, pos [3]int) *transferTarget {
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, v := range s.vehicles {
		if v == nil || v.Dim != dim || int(v.X) != pos[0] || int(v.Y) != pos[1] || int(v.Z) != pos[2] {
			continue
		}
		slots := vehicleTransferSlots(v.ItemName)
		if slots == 0 {
			continue
		}
		if len(v.Storage) != slots {
			storage := make([]item.Stack, slots)
			copy(storage, v.Storage)
			v.Storage = storage
		}
		items := make([]item.Stack, slots)
		copy(items, v.Storage)
		return &transferTarget{
			kind:  transferChest,
			items: items,
			inner: &vehicleTransferCommit{server: s, id: v.ID, dim: dim, pos: pos},
		}
	}
	return nil
}

// vehicleTransferCommit 把漏斗事务写回矿车库存。载具可能已被移动/移除，
// 提交时按 ID 重新查找并校验位置。
type vehicleTransferCommit struct {
	server *Server
	id     int32
	dim    world.Dimension
	pos    [3]int
}

func (c *vehicleTransferCommit) apply(target *transferTarget) {
	c.server.entityMu.Lock()
	v := c.server.vehicles[c.id]
	if v == nil || v.Dim != c.dim {
		c.server.entityMu.Unlock()
		return
	}
	slots := vehicleTransferSlots(v.ItemName)
	if slots == 0 {
		c.server.entityMu.Unlock()
		return
	}
	if len(v.Storage) != slots {
		storage := make([]item.Stack, slots)
		copy(storage, v.Storage)
		v.Storage = storage
	}
	for _, index := range target.touched {
		if index >= 0 && index < len(v.Storage) {
			v.Storage[index] = target.items[index]
		}
	}
	c.server.entityMu.Unlock()
}

func (c *vehicleTransferCommit) setHopperCooldown(int64) {}
func (c *vehicleTransferCommit) close()                  {}
