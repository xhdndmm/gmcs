//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"sync"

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
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	name, ok := s.blockNameOf(state)
	if !ok {
		return nil
	}
	// 漏斗矿车/箱子矿车是实体容器：优先于同格方块容器解析。
	if target := s.acquireVehicleTransfer(dim, pos); target != nil {
		return target
	}
	switch {
	case name == beaconBlockName:
		// 原版信标不是 Container（只有支付槽菜单，不暴露 WorldlyContainer），
		// 漏斗/投掷器不能向支付槽搬运，也不能从支付槽抽取。
		return nil
	case name == crafterBlockName:
		return s.acquireCrafterTarget(dim, pos, locked)
	case name == hopperBlockName:
		hopper := s.registerHopper(dim, pos[0], pos[1], pos[2])
		if hopper == nil {
			return nil
		}
		return r1409AcquireHopperTarget(s, hopper)
	case name == jukeboxBlockName:
		return s.acquireJukeboxTarget(dim, pos, locked)
	case name == lecternBlockName:
		return s.acquireLecternTarget(dim, pos, locked)
	case s.furnaceKindOfName(name):
		furnace := s.registerFurnace(dim, pos[0], pos[1], pos[2])
		if furnace == nil {
			return nil
		}
		return r1409AcquireFurnaceTarget(s, furnace)
	case name == brewingStandBlockName:
		brewing := s.registerBrewing(dim, pos[0], pos[1], pos[2])
		if brewing == nil {
			return nil
		}
		return r1409AcquireBrewingTarget(s, brewing)
	case name == composterBlockName:
		return s.acquireComposterTarget(dim, pos, state)
	case name == chiseledBookshelfName:
		return s.acquireChiseledBookshelfTarget(dim, pos, locked)
	default:
		def, known := s.containerDefs[name]
		if !known {
			return nil
		}
		if def.IsFurnace {
			furnace := s.registerFurnace(dim, pos[0], pos[1], pos[2])
			if furnace == nil {
				return nil
			}
			return r1409AcquireFurnaceTarget(s, furnace)
		}
		return s.acquireChestTargetNamed(dim, pos, name, def, locked)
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
	return s.acquireChestTargetNamed(dim, pos, "", def, locked)
}

func (s *Server) acquireChestTargetNamed(dim world.Dimension, pos [3]int, name string, def *containerDef, locked bool) *transferTarget {
	if !locked {
		s.containerTransferMu.Lock()
	}
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container != nil {
		// 已关闭的副本（方块被破坏/爆炸）不能作为搬运目标：它的槽位已被
		// 清空，写回会把内容复活到已移除的方块位置。回退到方块实体路径。
		container.mu.Lock()
		if !container.closed {
			var target *transferTarget
			if len(container.slots) <= len(r2108PooledOpenChestTarget{}.slots) {
				p := r2108OpenChestTargetPool.Get().(*r2108PooledOpenChestTarget)
				n := copy(p.slots[:], container.slots)
				p.commit = chestTransferCommit{server: s, container: container, pos: pos, def: def, locked: locked, pooled: p}
				p.target = transferTarget{
					kind:         transferChest,
					items:        p.slots[:n],
					isShulkerBox: def.IsShulkerBox,
					inner:        &p.commit,
				}
				target = &p.target
			} else {
				target = &transferTarget{
					kind:         transferChest,
					items:        append([]item.Stack(nil), container.slots...),
					isShulkerBox: def.IsShulkerBox,
					inner:        &chestTransferCommit{server: s, container: container, pos: pos, def: def, locked: locked},
				}
			}
			container.mu.Unlock()
			return target
		}
		container.mu.Unlock()
	}
	w := s.worldFor(dim)
	if w == nil {
		if !locked {
			s.containerTransferMu.Unlock()
		}
		return nil
	}
	// 双箱：未打开窗口时也要按原版 CompoundContainer 暴露 54 格，否则漏斗只会
	// 填满朝向的那一半（vanilla HopperBlockEntity.getContainerAt 对双箱返回
	// ChestBlock.getContainer 的合并容器）。配对与槽位顺序与窗口路径一致。
	primary, secondary := pos, [3]int{}
	hasPartner := false
	if name == "" {
		name, _ = s.blockNameOf(w.BlockAtNoLoad(pos[0], pos[1], pos[2]))
	}
	if name != "" {
		if partner, mergeable := s.f33ContDoubleChestPartner(dim, pos, name); mergeable {
			secondary, hasPartner = partner, true
			if f33ContContainerPosLess(secondary, primary) {
				primary, secondary = secondary, primary
			}
		}
	}
	if hasPartner {
		// 另一半已有打开的单箱窗口（相邻箱在窗口打开后才放置）时，本次
		// 搬运退化为只操作目标半格：不能与窗口副本同时写同一对箱子，
		// 否则关闭窗口会用旧副本覆盖漏斗结果（或反之）。
		s.containerMu.Lock()
		other := s.containers[containerKey{dim: dim, x: secondary[0], y: secondary[1], z: secondary[2]}]
		if other == nil {
			other = s.containers[containerKey{dim: dim, x: primary[0], y: primary[1], z: primary[2]}]
		}
		s.containerMu.Unlock()
		if other != nil {
			hasPartner = false
			primary, secondary = pos, [3]int{}
		}
	}
	totalSlots := def.Slots
	if hasPartner {
		totalSlots = def.Slots * 2
	}
	if totalSlots <= len(pooledChestTarget{}.slots) {
		pooled := chestTargetPool.Get().(*pooledChestTarget)
		n, _, err := w.ReadBlockEntityItems(primary[0], primary[1], primary[2], pooled.rawItems[:def.Slots])
		if err != nil {
			clear(pooled.rawItems[:def.Slots])
			chestTargetPool.Put(pooled)
			if !locked {
				s.containerTransferMu.Unlock()
			}
			return nil
		}
		slots := pooled.slots[:totalSlots]
		clear(slots)
		for i := 0; i < n; i++ {
			if !pooled.rawItems[i].IsEmpty() {
				slots[i] = stackFromContainer(pooled.rawItems[i])
			}
		}
		if hasPartner {
			if n2, _, err := w.ReadBlockEntityItems(secondary[0], secondary[1], secondary[2], pooled.rawItems[def.Slots:totalSlots]); err == nil {
				for i := 0; i < n2; i++ {
					if !pooled.rawItems[def.Slots+i].IsEmpty() {
						slots[def.Slots+i] = stackFromContainer(pooled.rawItems[def.Slots+i])
					}
				}
			}
		}
		pooled.commit = chestEntityTransferCommit{
			server: s, dim: dim, pos: primary, pos2: secondary, doubleChest: hasPartner, def: def, locked: locked, pooled: pooled,
		}
		pooled.target = transferTarget{
			kind:         transferChest,
			items:        slots,
			isShulkerBox: def.IsShulkerBox,
			inner:        &pooled.commit,
		}
		return &pooled.target
	}
	if _, err := w.BlockEntityAt(primary[0], primary[1], primary[2]); err != nil {
		if !locked {
			s.containerTransferMu.Unlock()
		}
		return nil
	}
	slots := make([]item.Stack, totalSlots)
	s.f33ContLoadContainerItems(w, primary, slots[:def.Slots])
	if hasPartner {
		s.f33ContLoadContainerItems(w, secondary, slots[def.Slots:])
	}
	return &transferTarget{
		kind:         transferChest,
		items:        slots,
		isShulkerBox: def.IsShulkerBox,
		inner: &chestEntityTransferCommit{
			server: s, dim: dim, pos: primary, pos2: secondary, doubleChest: hasPartner, def: def, locked: locked,
		},
	}
}

// acquireCrafterTarget 以事务方式获取合成器的 9 个输入槽（原版
// CrafterBlockEntity 的 WorldlyContainer 只向漏斗暴露输入槽；槽位 9 是
// 输出槽，不能插入也不能被漏斗抽取）。窗口打开时以 container.slots 为权威，
// 否则以方块实体为权威，并统一在 containerTransferMu 下串行化。
type r2108PooledCrafterTarget struct {
	target transferTarget
	commit crafterTransferCommit
	slots  [crafterInputSlots]item.Stack
}

var r2108CrafterTargetPool = sync.Pool{
	New: func() any { return new(r2108PooledCrafterTarget) },
}

func (s *Server) acquireCrafterTarget(dim world.Dimension, pos [3]int, locked bool) *transferTarget {
	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	if !locked {
		s.containerTransferMu.Lock()
	}
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container != nil && container.crafter == nil {
		container = nil
	}
	p := r2108CrafterTargetPool.Get().(*r2108PooledCrafterTarget)
	items := p.slots[:]
	clear(items)
	var disabledSlots uint16
	loadedFromWindow := false
	if container != nil {
		container.mu.Lock()
		if !container.closed && len(container.slots) == crafterInputSlots {
			copy(items, container.slots)
			loadedFromWindow = true
		}
		container.mu.Unlock()
		container.crafter.mu.Lock()
		disabledSlots = container.crafter.disabled
		container.crafter.mu.Unlock()
	}
	if !loadedFromWindow {
		entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
		if err != nil {
			clear(items)
			r2108CrafterTargetPool.Put(p)
			if !locked {
				s.containerTransferMu.Unlock()
			}
			return nil
		}
		for i := range items {
			if i < len(entity.Items) {
				items[i] = stackFromContainer(entity.Items[i])
			}
		}
	}
	p.commit = crafterTransferCommit{server: s, dim: dim, pos: pos, container: container, locked: locked, pooled: p}
	p.target = transferTarget{
		kind:  transferCrafter,
		items: items,
		// 原版 CrafterBlockEntity.canPlaceItem 对禁用槽位返回 false；把
		// disabled_slots 位掩码带进事务，canPlace 才能跳过禁用输入槽。
		disabledSlots: disabledSlots,
		inner:         &p.commit,
	}
	return &p.target
}

// f33ContCrafterDisabledMask 返回坐标处合成器的禁用槽位位掩码；没有运行时
// 状态时为 0。只读查询，不为漏斗访问创建空的合成器运行时记录。
func (s *Server) f33ContCrafterDisabledMask(dim world.Dimension, pos [3]int) uint16 {
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.containerMu.Lock()
	container := s.containers[key]
	s.containerMu.Unlock()
	if container == nil || container.crafter == nil {
		return 0
	}
	container.crafter.mu.Lock()
	defer container.crafter.mu.Unlock()
	return container.crafter.disabled
}

// crafterTransferCommit 把漏斗改动同步到活跃的合成器窗口槽位（如有）并写回
// 合成器方块实体的 9 个输入槽，保留输出槽（槽位 9）的原有内容。
type crafterTransferCommit struct {
	server    *Server
	dim       world.Dimension
	pos       [3]int
	container *containerState
	locked    bool
	pooled    *r2108PooledCrafterTarget
}

func (c *crafterTransferCommit) apply(target *transferTarget) {
	w := c.server.worldFor(c.dim)
	if w == nil {
		return
	}
	if name, ok := c.server.blockNameOf(w.BlockAtNoLoad(c.pos[0], c.pos[1], c.pos[2])); !ok || name != crafterBlockName {
		return
	}
	entity, err := w.BlockEntityAt(c.pos[0], c.pos[1], c.pos[2])
	if err != nil {
		return
	}
	type slotUpdate struct {
		index int
		prev  item.Stack
		stack item.Stack
	}
	container := c.container
	if container == nil {
		key := containerKey{dim: c.dim, x: c.pos[0], y: c.pos[1], z: c.pos[2]}
		c.server.containerMu.Lock()
		active := c.server.containers[key]
		c.server.containerMu.Unlock()
		if active != nil && active.crafter != nil {
			container = active
		}
	}
	var updatesBuf [crafterInputSlots]slotUpdate
	updates := updatesBuf[:0]
	if container != nil {
		container.mu.Lock()
		if !container.closed && len(container.slots) == crafterInputSlots {
			for _, index := range target.touched {
				if index >= 0 && index < crafterInputSlots && index < len(target.items) {
					prev := container.slots[index]
					next := target.items[index]
					container.slots[index] = next
					updates = append(updates, slotUpdate{index: index, prev: prev, stack: next})
				}
			}
		}
		container.mu.Unlock()
	}
	items := make([]world.ContainerItem, crafterSlots)
	for i := 0; i < crafterSlots && i < len(entity.Items); i++ {
		items[i] = entity.Items[i]
	}
	for i := 0; i < crafterInputSlots && i < len(target.items); i++ {
		items[i] = containerItemFromStack(target.items[i])
	}
	if entity.TypeID == 0 {
		entity.TypeID = crafterBlockEntityTypeID()
	}
	entity.Items = items
	if err := w.SetBlockEntity(c.pos[0], c.pos[1], c.pos[2], entity); err != nil {
		if container != nil && len(updates) > 0 {
			container.mu.Lock()
			if !container.closed && len(container.slots) == crafterInputSlots {
				for _, u := range updates {
					container.slots[u.index] = u.prev
				}
			}
			container.mu.Unlock()
		}
		slog.Error("写回合成器输入槽失败", "x", c.pos[0], "y", c.pos[1], "z", c.pos[2], "error", err)
		return
	}
	for _, u := range updates {
		c.server.broadcastContainerSlot(container, u.index, u.stack, nil)
	}
}

func (c *crafterTransferCommit) setHopperCooldown(int64) {}

func (c *crafterTransferCommit) close() {
	if !c.locked {
		c.server.containerTransferMu.Unlock()
	}
	if p := c.pooled; p != nil {
		clear(p.slots[:])
		p.target = transferTarget{}
		p.commit = crafterTransferCommit{}
		r2108CrafterTargetPool.Put(p)
	}
}

type r1409PooledHopperTarget struct {
	target transferTarget
	commit hopperTransferCommit
	slots  [hopperSlots]item.Stack
}

var r1409HopperTargetPool = sync.Pool{
	New: func() any { return new(r1409PooledHopperTarget) },
}

func r1409AcquireHopperTarget(s *Server, hopper *hopperState) *transferTarget {
	p := r1409HopperTargetPool.Get().(*r1409PooledHopperTarget)
	hopper.mu.Lock()
	p.slots = hopper.slots
	hopper.mu.Unlock()
	p.commit = hopperTransferCommit{server: s, state: hopper, pooled: p}
	p.target = transferTarget{
		kind:  transferHopper,
		items: p.slots[:],
		inner: &p.commit,
	}
	return &p.target
}

// hopperTransferCommit 提交对漏斗目标的事务。
type hopperTransferCommit struct {
	server *Server
	state  *hopperState
	pooled *r1409PooledHopperTarget
}

func (c *hopperTransferCommit) apply(target *transferTarget) {
	c.state.mu.Lock()
	for _, index := range target.touched {
		if index >= 0 && index < len(c.state.slots) && index < len(target.items) {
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

func (c *hopperTransferCommit) close() {
	if p := c.pooled; p != nil {
		clear(p.slots[:])
		p.target = transferTarget{}
		p.commit = hopperTransferCommit{}
		r1409HopperTargetPool.Put(p)
	}
}

type r1409PooledFurnaceTarget struct {
	target transferTarget
	commit furnaceTransferCommit
	slots  [3]item.Stack
}

var r1409FurnaceTargetPool = sync.Pool{
	New: func() any { return new(r1409PooledFurnaceTarget) },
}

func r1409AcquireFurnaceTarget(s *Server, furnace *furnaceState) *transferTarget {
	p := r1409FurnaceTargetPool.Get().(*r1409PooledFurnaceTarget)
	furnace.mu.Lock()
	p.slots = furnace.slots
	furnace.mu.Unlock()
	p.commit = furnaceTransferCommit{server: s, state: furnace, pooled: p}
	p.target = transferTarget{
		kind:  transferFurnace,
		items: p.slots[:],
		inner: &p.commit,
	}
	return &p.target
}

// furnaceTransferCommit 提交对熔炉目标的事务。
type furnaceTransferCommit struct {
	server *Server
	state  *furnaceState
	pooled *r1409PooledFurnaceTarget
}

func (c *furnaceTransferCommit) apply(target *transferTarget) {
	c.state.mu.Lock()
	for _, index := range target.touched {
		if index >= 0 && index < len(c.state.slots) && index < len(target.items) {
			c.state.slots[index] = target.items[index]
		}
	}
	c.state.mu.Unlock()
	c.server.flushFurnace(c.state)
	c.server.refreshFurnaceWindow(c.state)
}

func (c *furnaceTransferCommit) setHopperCooldown(int64) {}

func (c *furnaceTransferCommit) close() {
	if p := c.pooled; p != nil {
		clear(p.slots[:])
		p.target = transferTarget{}
		p.commit = furnaceTransferCommit{}
		r1409FurnaceTargetPool.Put(p)
	}
}

type r1409PooledBrewingTarget struct {
	target transferTarget
	commit brewingTransferCommit
	slots  [brewingSlots]item.Stack
}

var r1409BrewingTargetPool = sync.Pool{
	New: func() any { return new(r1409PooledBrewingTarget) },
}

func r1409AcquireBrewingTarget(s *Server, brewing *brewingState) *transferTarget {
	p := r1409BrewingTargetPool.Get().(*r1409PooledBrewingTarget)
	brewing.mu.Lock()
	p.slots = brewing.slots
	brewing.mu.Unlock()
	p.commit = brewingTransferCommit{server: s, state: brewing, pooled: p}
	p.target = transferTarget{
		kind:  transferBrewing,
		items: p.slots[:],
		inner: &p.commit,
	}
	return &p.target
}

// brewingTransferCommit 提交对酿造台目标的事务。
type brewingTransferCommit struct {
	server *Server
	state  *brewingState
	pooled *r1409PooledBrewingTarget
}

func (c *brewingTransferCommit) apply(target *transferTarget) {
	c.state.mu.Lock()
	for _, index := range target.touched {
		if index >= 0 && index < len(c.state.slots) && index < len(target.items) {
			c.state.slots[index] = target.items[index]
		}
	}
	c.state.dirty = true
	c.state.mu.Unlock()
	c.server.flushBrewing(c.state)
	c.server.refreshBrewingWindow(c.state)
}

func (c *brewingTransferCommit) setHopperCooldown(int64) {}

func (c *brewingTransferCommit) close() {
	if p := c.pooled; p != nil {
		clear(p.slots[:])
		p.target = transferTarget{}
		p.commit = brewingTransferCommit{}
		r1409BrewingTargetPool.Put(p)
	}
}

type r2108PooledOpenChestTarget struct {
	target transferTarget
	commit chestTransferCommit
	slots  [54]item.Stack
}

var r2108OpenChestTargetPool = sync.Pool{
	New: func() any { return new(r2108PooledOpenChestTarget) },
}

// chestTransferCommit 提交对“已打开窗口”的箱子类容器事务。
type chestTransferCommit struct {
	server    *Server
	container *containerState
	pos       [3]int
	def       *containerDef
	// locked 为 true 时 containerTransferMu 由外层持有，close 不解锁。
	locked bool
	pooled *r2108PooledOpenChestTarget
}

func (c *chestTransferCommit) apply(target *transferTarget) {
	c.container.mu.Lock()
	if c.container.closed {
		c.container.mu.Unlock()
		return
	}
	for _, index := range target.touched {
		if index >= 0 && index < len(c.container.slots) && index < len(target.items) {
			c.container.slots[index] = target.items[index]
		}
	}
	c.container.mu.Unlock()
	c.server.flushContainer(c.container)
	// 广播改动槽位（观察者需要看到漏斗搬运的结果）。
	for _, index := range target.touched {
		c.container.mu.Lock()
		if c.container.closed {
			c.container.mu.Unlock()
			return
		}
		stack := item.Empty()
		if index >= 0 && index < len(c.container.slots) {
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
	if p := c.pooled; p != nil {
		clear(p.target.items)
		p.target = transferTarget{}
		p.commit = chestTransferCommit{}
		r2108OpenChestTargetPool.Put(p)
	}
}

// chestEntityTransferCommit 提交对“未打开”的箱子类容器事务（读写方块实体）。
type pooledChestTarget struct {
	target   transferTarget
	commit   chestEntityTransferCommit
	slots    [54]item.Stack
	rawItems [54]world.ContainerItem
}

var chestTargetPool = sync.Pool{
	New: func() any { return new(pooledChestTarget) },
}

type chestEntityTransferCommit struct {
	server *Server
	dim    world.Dimension
	pos    [3]int
	// pos2/doubleChest 标记双箱的副箱；false 时 pos2 忽略。
	pos2        [3]int
	doubleChest bool
	def         *containerDef
	// locked 为 true 时 containerTransferMu 由外层持有，close 不解锁。
	locked bool
	pooled *pooledChestTarget
}

func (c *chestEntityTransferCommit) apply(target *transferTarget) {
	w := c.server.worldFor(c.dim)
	if w == nil {
		return
	}
	var rawBuf []world.ContainerItem
	if c.pooled != nil {
		rawBuf = c.pooled.rawItems[:]
	}
	if c.doubleChest {
		half := c.def.Slots
		for part, at := range [2][3]int{c.pos, c.pos2} {
			var items []world.ContainerItem
			if half <= len(rawBuf) {
				items = rawBuf[:half]
				clear(items)
			} else {
				items = make([]world.ContainerItem, half)
			}
			start := part * half
			for i := 0; i < half && start+i < len(target.items); i++ {
				items[i] = containerItemFromStack(target.items[start+i])
			}
			if err := w.SetBlockEntityItems(at[0], at[1], at[2], c.def.BlockEntityTypeID, items, 0, false); err != nil {
				slog.Error("写回双箱内容失败", "x", at[0], "y", at[1], "z", at[2], "error", err)
			}
		}
		return
	}
	var items []world.ContainerItem
	if len(target.items) <= len(rawBuf) {
		items = rawBuf[:len(target.items)]
	} else {
		items = make([]world.ContainerItem, len(target.items))
	}
	for i, stack := range target.items {
		items[i] = containerItemFromStack(stack)
	}
	if err := w.SetBlockEntityItems(c.pos[0], c.pos[1], c.pos[2], c.def.BlockEntityTypeID, items, 0, false); err != nil {
		slog.Error("写回容器内容失败", "x", c.pos[0], "y", c.pos[1], "z", c.pos[2], "error", err)
	}
}

func (c *chestEntityTransferCommit) setHopperCooldown(int64) {}

func (c *chestEntityTransferCommit) close() {
	if !c.locked {
		c.server.containerTransferMu.Unlock()
	}
	if p := c.pooled; p != nil {
		clear(p.target.items)
		clear(p.rawItems[:len(p.target.items)])
		p.target = transferTarget{}
		p.commit = chestEntityTransferCommit{}
		chestTargetPool.Put(p)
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
	slots := state.slots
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
	slots := state.slots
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

var r2108HopperPlacementStates = sync.OnceValue(func() [6]struct {
	state uint16
	ok    bool
} {
	var out [6]struct {
		state uint16
		ok    bool
	}
	faces := [6]string{"down", "up", "north", "south", "west", "east"}
	props := make(map[string]string, 2)
	props["enabled"] = "true"
	for i, face := range faces {
		facing := oppositeDir(face)
		if facing == "up" || facing == "down" {
			facing = "down"
		}
		props["facing"] = facing
		st, ok := registry.BlockStateWithProps(hopperBlockName, props)
		out[i] = struct {
			state uint16
			ok    bool
		}{state: st, ok: ok}
	}
	return out
})

// orientHopperPlacement 按点击面设置漏斗朝向（原版 HopperBlock.getStateForPlacement：
// facing = 点击面反方向，竖直方向退化为 DOWN；enabled 初始为 true）。
func orientHopperPlacement(clickedFace int) (uint16, bool) {
	if clickedFace < 0 || clickedFace >= 6 {
		return 0, false
	}
	entry := r2108HopperPlacementStates()[clickedFace]
	return entry.state, entry.ok
}

type r2108PooledJukeboxTarget struct {
	target transferTarget
	commit jukeboxTransferCommit
	slots  [1]item.Stack
}

var (
	r2108JukeboxTargetPool = sync.Pool{New: func() any { return new(r2108PooledJukeboxTarget) }}
	r2108JukeboxBETypeID   = sync.OnceValues(func() (int32, bool) {
		return registry.StaticEntryID("minecraft:block_entity_type", jukeboxBlockName)
	})
)

// acquireJukeboxTarget 以快照事务方式获取唱片机的单槽内容（原版
// JukeboxBlockEntity 实现 Container，漏斗可从任意面插入/抽出）。
// 与箱子类方块实体事务一样用 containerTransferMu 串行化读写。
func (s *Server) acquireJukeboxTarget(dim world.Dimension, pos [3]int, locked bool) *transferTarget {
	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	if !locked {
		s.containerTransferMu.Lock()
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		if !locked {
			s.containerTransferMu.Unlock()
		}
		return nil
	}
	disc := item.Empty()
	if len(entity.Items) > 0 {
		disc = stackFromContainer(entity.Items[0])
	}
	p := r2108JukeboxTargetPool.Get().(*r2108PooledJukeboxTarget)
	p.slots[0] = disc
	p.commit = jukeboxTransferCommit{server: s, dim: dim, pos: pos, locked: locked, pooled: p}
	p.target = transferTarget{
		kind:  transferJukebox,
		items: p.slots[:],
		inner: &p.commit,
	}
	return &p.target
}

// jukeboxTransferCommit 把唱片机事务写回方块实体与方块状态。
// 原版 JukeboxBlockEntity.setItem 在内容变化后更新 has_record 与邻居红石；
// 这里按空/非空同步播放与世界事件（具体触发点未逐字节核对，属近似）。
// 物品数据组件的网络负载未映射到 NBT，方块实体仅保留物品 ID/数量。
type jukeboxTransferCommit struct {
	server *Server
	dim    world.Dimension
	pos    [3]int
	locked bool
	pooled *r2108PooledJukeboxTarget
}

func (c *jukeboxTransferCommit) apply(target *transferTarget) {
	disc := item.Empty()
	if len(target.items) > 0 {
		disc = target.items[0]
	}
	w := c.server.worldFor(c.dim)
	if w == nil {
		return
	}
	// 事务提交前重新校验方块：并发破坏/替换后不能把方块实体或状态写回原地。
	if name, ok := c.server.blockNameOf(w.BlockAtNoLoad(c.pos[0], c.pos[1], c.pos[2])); !ok || name != jukeboxBlockName {
		return
	}
	if disc.IsEmpty() {
		if err := w.RemoveBlockEntity(c.pos[0], c.pos[1], c.pos[2]); err != nil {
			slog.Error("清除唱片机方块实体失败", "x", c.pos[0], "y", c.pos[1], "z", c.pos[2], "error", err)
			return
		}
	} else {
		typeID, ok := r2108JukeboxBETypeID()
		if !ok {
			return
		}
		if err := w.SetBlockEntity(c.pos[0], c.pos[1], c.pos[2], world.BlockEntity{
			TypeID: typeID,
			Items:  []world.ContainerItem{containerItemFromStack(disc)},
		}); err != nil {
			slog.Error("写回唱片机内容失败", "x", c.pos[0], "y", c.pos[1], "z", c.pos[2], "error", err)
			return
		}
	}
	if state, ok := jukeboxState(!disc.IsEmpty()); ok {
		if w.SetBlockLoaded(c.pos[0], c.pos[1], c.pos[2], state) {
			c.server.broadcastBlockUpdate(c.dim, c.pos[0], c.pos[1], c.pos[2], int32(state))
		}
	}
	if disc.IsEmpty() {
		c.server.broadcastWorldEvent(c.dim, c.pos, levelEventStopJukeboxSong, 0)
	} else if itemName, ok := registry.ItemName(disc.ItemID); ok {
		if song, ok := jukeboxSongName(itemName); ok {
			if songID, ok := registry.SyncEntryID("minecraft:jukebox_song", song); ok {
				c.server.broadcastWorldEvent(c.dim, c.pos, levelEventPlayJukeboxSong, songID)
			}
		}
	}
	c.server.updateRedstoneAround(c.dim, c.pos[0], c.pos[1], c.pos[2])
}

func (c *jukeboxTransferCommit) setHopperCooldown(int64) {}

func (c *jukeboxTransferCommit) close() {
	if !c.locked {
		c.server.containerTransferMu.Unlock()
	}
	if p := c.pooled; p != nil {
		p.slots[0] = item.Empty()
		p.target = transferTarget{}
		p.commit = jukeboxTransferCommit{}
		r2108JukeboxTargetPool.Put(p)
	}
}

// lecternBlockName 是讲台方块名；讲台方块实体类型同名。
const lecternBlockName = "minecraft:lectern"

type r2108PooledLecternTarget struct {
	target transferTarget
	commit lecternTransferCommit
	slots  [1]item.Stack
}

var (
	r2108LecternTargetPool = sync.Pool{New: func() any { return new(r2108PooledLecternTarget) }}
	r2108LecternBETypeID   = sync.OnceValues(func() (int32, bool) {
		return registry.StaticEntryID("minecraft:block_entity_type", lecternBlockName)
	})
)

// acquireLecternTarget 以快照事务方式获取讲台的单槽内容（原版
// LecternBlockEntity 实现 Container，漏斗可从任意面插入/抽出）。
func (s *Server) acquireLecternTarget(dim world.Dimension, pos [3]int, locked bool) *transferTarget {
	w := s.worldFor(dim)
	if w == nil {
		return nil
	}
	if !locked {
		s.containerTransferMu.Lock()
	}
	entity, err := w.BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		if !locked {
			s.containerTransferMu.Unlock()
		}
		return nil
	}
	book := item.Empty()
	if len(entity.Items) > 0 {
		book = stackFromContainer(entity.Items[0])
	}
	p := r2108LecternTargetPool.Get().(*r2108PooledLecternTarget)
	p.slots[0] = book
	p.commit = lecternTransferCommit{server: s, dim: dim, pos: pos, locked: locked, pooled: p}
	p.target = transferTarget{
		kind:  transferLectern,
		items: p.slots[:],
		inner: &p.commit,
	}
	return &p.target
}

// lecternTransferCommit 把讲台事务写回方块实体与 has_book 方块状态；
// 内容变化同样需要刷新比较器（原版 LecternBlockEntity.getRedstoneSignal）。
type lecternTransferCommit struct {
	server *Server
	dim    world.Dimension
	pos    [3]int
	locked bool
	pooled *r2108PooledLecternTarget
}

func (c *lecternTransferCommit) apply(target *transferTarget) {
	book := item.Empty()
	if len(target.items) > 0 {
		book = target.items[0]
	}
	w := c.server.worldFor(c.dim)
	if w == nil {
		return
	}
	// 事务提交前重新校验方块：并发破坏/替换后不能把方块实体或状态写回原地。
	if name, ok := c.server.blockNameOf(w.BlockAtNoLoad(c.pos[0], c.pos[1], c.pos[2])); !ok || name != lecternBlockName {
		return
	}
	typeID, ok := r2108LecternBETypeID()
	if !ok {
		return
	}
	entity, err := w.BlockEntityAt(c.pos[0], c.pos[1], c.pos[2])
	if err != nil {
		return
	}
	entity.TypeID = typeID
	entity.LecternPage = 0
	if book.IsEmpty() {
		entity.Items = nil
	} else {
		entity.Items = []world.ContainerItem{containerItemFromStack(book)}
	}
	if err := w.SetBlockEntity(c.pos[0], c.pos[1], c.pos[2], entity); err != nil {
		slog.Error("写回讲台内容失败", "x", c.pos[0], "y", c.pos[1], "z", c.pos[2], "error", err)
		return
	}
	c.server.setLecternBlockHasBook(c.dim, c.pos, !book.IsEmpty())
	// 原版 LecternMenu 直接读取方块实体的实时内容；gmcs 的阅读窗口持有副本，
	// 不更新就会在关闭/翻页时把旧书写回，造成复制或物品丢失。
	c.server.syncLecternWindowBook(c.dim, c.pos, book)
	c.server.updateRedstoneAround(c.dim, c.pos[0], c.pos[1], c.pos[2])
}

func (c *lecternTransferCommit) setHopperCooldown(int64) {}

func (c *lecternTransferCommit) close() {
	if !c.locked {
		c.server.containerTransferMu.Unlock()
	}
	if p := c.pooled; p != nil {
		p.slots[0] = item.Empty()
		p.target = transferTarget{}
		p.commit = lecternTransferCommit{}
		r2108LecternTargetPool.Put(p)
	}
}

// acquireVehicleTransfer 以非快照持锁事务方式获取矿车/箱子船库存。
// 箱子矿车/箱子船 27 格、漏斗矿车 5 格；普通载具不参与漏斗搬运。
//
// 窗口打开时直接持有 container.mu 并原地读写 container.slots；未打开时
// 直接持有 entityMu 并原地读写 v.Storage，消除快照复制与并发覆盖窗口。
func (s *Server) acquireVehicleTransfer(dim world.Dimension, pos [3]int) *transferTarget {
	var (
		cart  *vehicle
		slots int
		id    int32
	)
	s.entityMu.Lock()
	for _, v := range s.vehicles {
		if v == nil || v.Dim != dim || int(math.Floor(v.X)) != pos[0] || int(math.Floor(v.Y)) != pos[1] || int(math.Floor(v.Z)) != pos[2] {
			continue
		}
		slots = vehicleTransferSlots(v.ItemName)
		if slots == 0 {
			continue
		}
		if len(v.Storage) != slots {
			storage := make([]item.Stack, slots)
			copy(storage, v.Storage)
			v.Storage = storage
		}
		cart = v
		id = v.ID
		break
	}
	if cart == nil {
		s.entityMu.Unlock()
		return nil
	}
	s.entityMu.Unlock()

	// 窗口打开时以 containerState 为权威：持有 container.mu 原地操作 container.slots。
	s.containerMu.Lock()
	container := s.containers[entityContainerKey(dim, id)]
	s.containerMu.Unlock()
	if container != nil {
		container.mu.Lock()
		valid := !container.closed && container.vehicle == cart && len(container.viewers) > 0 && len(container.slots) == slots
		if valid {
			return &transferTarget{
				kind:  transferChest,
				items: container.slots,
				inner: &vehicleContainerTransferCommit{server: s, container: container},
			}
		}
		container.mu.Unlock()
	}

	// 未打开窗口时重新持有 entityMu 并原地操作 v.Storage，避免快照拷贝与竞态覆盖。
	s.entityMu.Lock()
	v := s.vehicles[id]
	if v == nil || v.Dim != dim {
		s.entityMu.Unlock()
		return nil
	}
	slots = vehicleTransferSlots(v.ItemName)
	if slots == 0 {
		s.entityMu.Unlock()
		return nil
	}
	if len(v.Storage) != slots {
		storage := make([]item.Stack, slots)
		copy(storage, v.Storage)
		v.Storage = storage
	}
	return &transferTarget{
		kind:  transferChest,
		items: v.Storage,
		inner: &vehicleTransferCommit{server: s},
	}
}

// vehicleContainerTransferCommit 在持有 container.mu 原地修改 container.slots 后，
// 解锁并持久化与广播改动槽位（非快照事务）。
type vehicleContainerTransferCommit struct {
	server    *Server
	container *containerState
	unlocked  bool
}

func (c *vehicleContainerTransferCommit) apply(target *transferTarget) {
	if c.unlocked {
		return
	}
	type slotUpdate struct {
		index int
		stack item.Stack
	}
	var updatesBuf [27]slotUpdate
	updates := updatesBuf[:0]
	if !c.container.closed {
		if len(target.touched) > len(updatesBuf) {
			updates = make([]slotUpdate, 0, len(target.touched))
		}
		for _, index := range target.touched {
			if index >= 0 && index < len(c.container.slots) {
				updates = append(updates, slotUpdate{index: index, stack: c.container.slots[index]})
			}
		}
	}
	c.unlocked = true
	c.container.mu.Unlock()
	if len(updates) == 0 {
		return
	}
	c.server.flushContainer(c.container)
	for _, u := range updates {
		c.server.broadcastContainerSlot(c.container, u.index, u.stack, nil)
	}
}

func (c *vehicleContainerTransferCommit) setHopperCooldown(int64) {}

func (c *vehicleContainerTransferCommit) close() {
	if !c.unlocked {
		c.unlocked = true
		c.container.mu.Unlock()
	}
}

// vehicleTransferCommit 持有 entityMu 原地修改 v.Storage，close 时统一释放锁。
type vehicleTransferCommit struct {
	server   *Server
	unlocked bool
}

func (c *vehicleTransferCommit) apply(*transferTarget) {}

func (c *vehicleTransferCommit) setHopperCooldown(int64) {}

func (c *vehicleTransferCommit) close() {
	if !c.unlocked {
		c.unlocked = true
		c.server.entityMu.Unlock()
	}
}

// hopperMinecartTransfer 是一只漏斗矿车在某一 tick 的搬运快照。
// 载具库存由 entityMu 保护，而搬运目标解析可能再次获取 entityMu，
// 因此在 tickVehicles 内复制快照，解锁后再执行搬运。
type hopperMinecartTransfer struct {
	id       int32
	dim      world.Dimension
	pos      [3]int
	slots    [hopperSlots]item.Stack
	gameTick int64
}

var r2108MinecartHopperStatePool = sync.Pool{
	New: func() any { return new(hopperState) },
}

// tickHopperMinecartTransfers 推进漏斗矿车的搬运：向下方容器推出 1 个物品，
// 再从上方容器/掉落物吸入（复用方块漏斗的 8 tick 冷却与错峰规则）。
// 搬运在 entityMu 之外执行，避免 acquireVehicleTransfer 重入死锁；完成后
// 按快照差异写回矿车库存与冷却。
func (s *Server) tickHopperMinecartTransfers(carts []hopperMinecartTransfer) {
	if len(carts) == 0 {
		return
	}
	state := r2108MinecartHopperStatePool.Get().(*hopperState)
	defer func() {
		*state = hopperState{}
		r2108MinecartHopperStatePool.Put(state)
	}()
	for _, cart := range carts {
		w := s.worldFor(cart.dim)
		if w == nil {
			continue
		}
		state.dim = cart.dim
		state.pos = cart.pos
		state.slots = cart.slots
		state.lastTick = cart.gameTick
		// 快照状态只在本 goroutine 内可见；加锁只是为了满足搬运辅助函数
		// “调用方持有 state.mu”的约定。
		state.mu.Lock()
		moved := false
		if !hopperEmpty(state) {
			moved = s.hopperPush(state, "down")
		}
		if !hopperFull(state) {
			moved = s.hopperSuck(state, w) || moved
		}
		state.mu.Unlock()
		cooldown := 0
		if moved {
			cooldown = hopperMoveItemSpeed
		}
		s.entityMu.Lock()
		v := s.vehicles[cart.id]
		if v != nil && v.Dim == cart.dim && v.ItemName == "minecraft:hopper_minecart" {
			if len(v.Storage) != hopperSlots {
				storage := make([]item.Stack, hopperSlots)
				copy(storage, v.Storage)
				v.Storage = storage
			}
			for i := range state.slots {
				if !state.slots[i].Equal(cart.slots[i]) && v.Storage[i].Equal(cart.slots[i]) {
					v.Storage[i] = state.slots[i]
				}
			}
			v.TransferCooldown = cooldown
		}
		s.entityMu.Unlock()
	}
}
