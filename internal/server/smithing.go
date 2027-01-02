//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 锻造台：模板（0）+ 基底（1）+ 添加物（2）+ 结果（3）+ 玩家物品栏（4–39）。
// 结果由 registry.MatchSmithing 实时计算；取走产物消耗三个输入各 1 个。
//
// 与切石机一致，输入的三个槽位是窗口临时状态，关闭窗口时归还背包。

// smithingState 是一个打开的锻造台窗口状态。
type smithingState struct {
	mu     sync.Mutex
	inputs [3]item.Stack // 模板、基底、添加物
	// dim/pos 是锻造台方块的位置（窗口有效性校验）。
	dim world.Dimension
	pos [3]int
}

// inputStack 返回指定输入槽内容（0–2）。
func (st *smithingState) inputStack(index int) item.Stack {
	if st == nil || index < 0 || index >= len(st.inputs) {
		return item.Empty()
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.inputs[index]
}

// setInput 更新指定输入槽。
func (st *smithingState) setInput(index int, stack item.Stack) {
	if st == nil || index < 0 || index >= len(st.inputs) {
		return
	}
	st.mu.Lock()
	st.inputs[index] = stack
	st.mu.Unlock()
}

// resultStack 返回当前输入对应的锻造产物（无匹配时为空）。
// 先尝试升级配方（smithing_transform），再尝试纹饰配方（smithing_trim）。
func (st *smithingState) resultStack() item.Stack {
	if st == nil {
		return item.Empty()
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	return st.resultStackLocked()
}

func (st *smithingState) resultStackLocked() item.Stack {
	if recipe, ok := registry.MatchSmithing(st.inputs[0].ItemID, st.inputs[1].ItemID, st.inputs[2].ItemID); ok {
		if recipe.ResultCount <= 0 {
			return item.Empty()
		}
		return item.Stack{ItemID: recipe.Result, Count: recipe.ResultCount}
	}
	// 纹饰：产物是基底副本（保留其他组件）+ trim 组件；与原版一致，
	// 基底已带相同图案与材质时无产物（SmithingTrimRecipe.applyTrim 返回空）。
	trim, ok := registry.MatchSmithingTrim(st.inputs[0].ItemID, st.inputs[1].ItemID, st.inputs[2].ItemID)
	if !ok {
		return item.Empty()
	}
	material, ok := registry.TrimMaterialForItem(st.inputs[2].ItemID)
	if !ok {
		return item.Empty()
	}
	base := st.inputs[1]
	if base.TrimPattern == trim.Pattern && base.TrimMaterial == material {
		return item.Empty()
	}
	result := base
	result.Count = 1
	result.TrimPattern = trim.Pattern
	result.TrimMaterial = material
	return result
}

// consumeInputs 取走一次产物时消耗三个输入各 1 个。
func (st *smithingState) consumeInputs() {
	if st == nil {
		return
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	st.consumeInputsLocked()
}

func (st *smithingState) consumeInputsLocked() {
	for i := range st.inputs {
		if st.inputs[i].IsEmpty() {
			continue
		}
		st.inputs[i].Count--
		if st.inputs[i].Count <= 0 {
			st.inputs[i] = item.Empty()
		}
	}
}

// consumeMatchingResult 在同一把锁下校验当前结果仍与 expected 一致并消耗输入，防止 TOCTOU 复制。
func (st *smithingState) consumeMatchingResult(expected item.Stack) bool {
	if st == nil || expected.IsEmpty() {
		return false
	}
	st.mu.Lock()
	defer st.mu.Unlock()
	current := st.resultStackLocked()
	if current.IsEmpty() || !current.SameKind(expected) || current.Count != expected.Count {
		return false
	}
	st.consumeInputsLocked()
	return true
}

// 锻造台窗口的槽位布局。
const (
	smithingTemplateSlot = 0
	smithingBaseSlot     = 1
	smithingAdditionSlot = 2
	smithingResultSlot   = 3
	smithingSlots        = 40 // 4 输入/结果 + 36 物品栏
)

// smithingSlotBacking 是锻造台窗口的槽位访问层。
type smithingSlotBacking struct {
	player *session
	state  *smithingState
}

// SlotCount 返回窗口槽位总数。
func (b smithingSlotBacking) SlotCount() int { return smithingSlots }

// Get 返回槽位内容（结果槽实时计算）。
func (b smithingSlotBacking) Get(index int) item.Stack {
	if b.player == nil || b.state == nil || index < 0 || index >= smithingSlots {
		return item.Empty()
	}
	switch {
	case index >= 0 && index <= 2:
		return b.state.inputStack(index)
	case index == smithingResultSlot:
		return b.state.resultStack()
	default:
		return b.player.inventory.Get(containerPlayerInvSlot(index - 4))
	}
}

// Set 设置槽位内容（结果槽忽略）。
func (b smithingSlotBacking) Set(index int, stack item.Stack) {
	if b.player == nil || b.state == nil || index < 0 || index >= smithingSlots {
		return
	}
	switch {
	case index >= 0 && index <= 2:
		b.state.setInput(index, stack)
	case index == smithingResultSlot:
	default:
		b.player.inventory.Set(containerPlayerInvSlot(index-4), stack)
	}
}

// Supported 报告槽位是否可交互（结果槽只取不放）。
func (b smithingSlotBacking) Supported(index int) bool {
	return index >= 0 && index < smithingSlots && index != smithingResultSlot
}

// CanPlace 限制锻造台输入槽可放入的物品（原版 SmithingMenu 的槽位 mayPlace，
// 由 smithing_template/base/addition 属性集驱动）：
// 0 = 模板、1 = 基底、2 = 添加物。物品集合取自全部锻造配方的原料并集
// （与 Update Recipes 发送给客户端的集合一致）。
func (b smithingSlotBacking) CanPlace(index int, stack item.Stack) bool {
	switch index {
	case smithingTemplateSlot:
		return registry.ContainsItem(registry.SmithingTemplateItems(), stack.ItemID)
	case smithingBaseSlot:
		return registry.ContainsItem(registry.SmithingBaseItems(), stack.ItemID)
	case smithingAdditionSlot:
		return registry.ContainsItem(registry.SmithingAdditionItems(), stack.ItemID)
	default:
		return true
	}
}

// openSmithing 打开锻造台窗口（右键锻造台方块）。
// 由会话 goroutine 调用。
func (s *Server) openSmithing(player *session, x, y, z int) {
	if player == nil || !player.isJoined() || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if player.connContainer() != nil {
		s.closeContainer(player, false)
	}
	if player.getOpenCraft() != nil {
		s.closeCrafting(player, false)
	}
	if player.getStonecutter() != nil {
		s.closeStonecutter(player, false)
	}
	if player.getSmithing() != nil {
		s.closeSmithing(player, false)
	}
	if player.getAnvil() != nil {
		s.closeAnvil(player, false)
	}
	if player.getGrindstone() != nil {
		s.closeGrindstone(player, false)
	}
	if player.getEnchanting() != nil {
		s.closeEnchanting(player, false)
	}
	menuType, ok := registry.StaticEntryID("minecraft:menu", "minecraft:smithing")
	if !ok {
		return
	}
	player.setSmithing(&smithingState{dim: player.dimensionID(), pos: [3]int{x, y, z}})
	player.windowID = player.nextWindowID()
	player.windowState = 0
	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, "Smithing")); err != nil {
		return
	}
	s.sendSmithingContent(player)
}

// sendSmithingContent 把锻造台窗口的全部槽位内容发送给玩家。
func (s *Server) sendSmithingContent(player *session) {
	state := player.getSmithing()
	if state == nil {
		return
	}
	backing := smithingSlotBacking{player: player, state: state}
	var slotsBuf [smithingSlots][]byte
	var offsets [smithingSlots][2]int
	var encBuf [512]byte
	buf := encBuf[:0]
	for i := 0; i < smithingSlots; i++ {
		start := len(buf)
		buf = backing.Get(i).AppendSlot(buf)
		offsets[i] = [2]int{start, len(buf)}
	}
	for i := 0; i < smithingSlots; i++ {
		slotsBuf[i] = buf[offsets[i][0]:offsets[i][1]]
	}
	var cursorBuf [64]byte
	cursorBytes := player.getCursor().AppendSlot(cursorBuf[:0])
	_ = player.writePacket(protocol.EncodeContainerSetContent(
		player.windowID, player.windowState, slotsBuf[:], cursorBytes))
}

// closeSmithing 关闭锻造台窗口：三个输入槽归还背包（放不下则掉落）。
// sendClose 表示是否向客户端发送 Close Container。
// 由会话 goroutine 调用。
func (s *Server) closeSmithing(player *session, sendClose bool) {
	state := player.getSmithing()
	if state == nil {
		return
	}
	player.setSmithing(nil)
	windowID := player.windowID
	s.releaseCursor(player)
	for i := 0; i < 3; i++ {
		stack := state.inputStack(i)
		if stack.IsEmpty() {
			continue
		}
		remaining, changed := player.inventory.Add(stack)
		for _, slot := range changed {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), player.inventory.Get(slot).AppendSlot(nil)))
		}
		if remaining > 0 {
			left := stack
			left.Count = remaining
			s.dropFromContainer(player, left)
		}
	}
	if sendClose {
		player.tryWrite(protocol.EncodeContainerClose(windowID))
	}
}

// smithingResultClick 处理结果槽点击（取走锻造产物），返回新的光标物品。
func (s *Server) smithingResultClick(player *session, b smithingSlotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	if player == nil || b.state == nil {
		return cursor
	}
	syncWorkingInputs := func() {
		if len(working) < 3 {
			return
		}
		b.state.mu.Lock()
		working[0] = b.state.inputs[0]
		working[1] = b.state.inputs[1]
		working[2] = b.state.inputs[2]
		b.state.mu.Unlock()
	}
	var snapBuf [smithingSlots]item.Stack
	var snapshot []item.Stack
	quickMoveOnce := func() bool {
		result := b.state.resultStack()
		if result.IsEmpty() {
			return false
		}
		if snapshot == nil {
			if len(working) <= len(snapBuf) {
				snapshot = snapBuf[:len(working)]
			} else {
				snapshot = make([]item.Stack, len(working))
			}
		}
		copy(snapshot, working)
		// 原版：结果槽 → moveItemStackTo(4, 40, true)——反向填充（先快捷栏末尾）；
		// 背包放不下则不动。
		if !quickMoveAreaWhole(b, working, result, 4, 40, true) {
			return false // 背包放不下（整体回滚，防止半放入刷物品）
		}
		if !b.state.consumeMatchingResult(result) {
			copy(working, snapshot)
			return false
		}
		syncWorkingInputs()
		return true
	}
	switch click.Mode {
	case protocol.ClickModePickup:
		result := b.state.resultStack()
		if result.IsEmpty() || result.Count <= 0 {
			return cursor
		}
		nextCursor := cursor
		switch {
		case cursor.IsEmpty():
			nextCursor = result
		case cursor.SameKind(result) && cursor.Count >= 0 && int64(cursor.Count)+int64(result.Count) <= int64(cursor.MaxStack()):
			nextCursor.Count += result.Count
		default:
			return cursor
		}
		if !b.state.consumeMatchingResult(result) {
			return cursor
		}
		syncWorkingInputs()
		return nextCursor
	case protocol.ClickModeQuickMove:
		for i := 0; i < 64; i++ {
			if !quickMoveOnce() {
				break
			}
		}
		return cursor
	case protocol.ClickModeThrow:
		result := b.state.resultStack()
		if !result.IsEmpty() && b.state.consumeMatchingResult(result) {
			syncWorkingInputs()
			s.dropFromContainer(player, result)
		}
		return cursor
	}
	return cursor
}
