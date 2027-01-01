//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/world"
)

// 窗口有效性校验（原版 ServerPlayer.doTick → AbstractContainerMenu.stillValid
// 每玩家 tick 检查一次，失效即关闭窗口并通知客户端）。
//
// gmcs 在读循环处理完每个数据包后调用（原版客户端每 tick 至少发送一次数据包，
// 因此节奏接近逐 tick）：方块被破坏/替换、玩家离开交互距离时主动关闭窗口。
// 玩家物品栏窗口（windowID=0）与末影箱（无位置约束）不校验。
//
// 距离与原版一致（Player.isWithinBlockInteractionRange(pos, 4.0)：眼睛位置到
// 方块碰撞盒的距离 < 交互距离属性 4.5 + 4.0，见 withinContainerReach）。

func playerCanHoldWindow(player *session) bool {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	return isFiniteFloat64(px) && isFiniteFloat64(py) && isFiniteFloat64(pz)
}

// blockStillIs 报告指定维度坐标处的方块状态是否满足谓词（世界不可用时为 false）。
func (s *Server) blockStillIs(dim world.Dimension, pos [3]int, match func(state uint16) bool) bool {
	if s == nil || match == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return false
	}
	return match(gameWorld.BlockAt(pos[0], pos[1], pos[2]))
}

// containerStillValid 报告容器窗口是否仍有效（原版 ChestMenu.stillValid 等）：
// 方块仍是同一种容器且在交互距离内。
func (s *Server) containerStillValid(player *session, container *containerState) bool {
	if s == nil || container == nil || !playerCanHoldWindow(player) {
		return false
	}
	container.mu.Lock()
	dim, pos, def, closed := container.dim, container.pos, container.def, container.closed
	container.mu.Unlock()
	if closed || player.dimensionID() != dim {
		return false
	}
	ok := s.blockStillIs(dim, pos, func(state uint16) bool {
		if container.crafter != nil {
			return isCrafterState(state)
		}
		gotDef, _, found := s.containerForState(state)
		return found && gotDef == def
	})
	if !ok {
		return false
	}
	return player.withinContainerReach(pos[0], pos[1], pos[2])
}

// craftStillValid 报告工作台窗口是否仍有效（原版 CraftingMenu.stillValid）：
// 方块仍是工作台且在交互距离内。玩家物品栏窗口的 2×2 合成格没有方块，恒有效。
func (s *Server) craftStillValid(player *session, state *craftingState) bool {
	if s == nil || player == nil || state == nil || player.isDead() {
		return false
	}
	state.mu.Lock()
	dim, pos, hasPos := state.dim, state.pos, state.hasPos
	state.mu.Unlock()
	if !hasPos {
		return true
	}
	if !playerCanHoldWindow(player) {
		return false
	}
	if player.dimensionID() != dim {
		return false
	}
	if !s.blockStillIs(dim, pos, func(state uint16) bool {
		name, ok := s.blockNameOf(state)
		return ok && name == "minecraft:crafting_table"
	}) {
		return false
	}
	return player.withinContainerReach(pos[0], pos[1], pos[2])
}

// stonecutterStillValid 报告切石机窗口是否仍有效（原版 StonecutterMenu.stillValid）。
func (s *Server) stonecutterStillValid(player *session, state *stonecutterState) bool {
	if s == nil || state == nil || !playerCanHoldWindow(player) {
		return false
	}
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	if player.dimensionID() != dim {
		return false
	}
	if !s.blockStillIs(dim, pos, func(state uint16) bool {
		name, ok := s.blockNameOf(state)
		return ok && name == "minecraft:stonecutter"
	}) {
		return false
	}
	return player.withinContainerReach(pos[0], pos[1], pos[2])
}

// smithingStillValid 报告锻造台窗口是否仍有效（原版 SmithingMenu.stillValid）。
func (s *Server) smithingStillValid(player *session, state *smithingState) bool {
	if s == nil || state == nil || !playerCanHoldWindow(player) {
		return false
	}
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	if player.dimensionID() != dim {
		return false
	}
	if !s.blockStillIs(dim, pos, func(state uint16) bool {
		name, ok := s.blockNameOf(state)
		return ok && name == "minecraft:smithing_table"
	}) {
		return false
	}
	return player.withinContainerReach(pos[0], pos[1], pos[2])
}

// loomStillValid 报告织布机窗口是否仍有效。
func (s *Server) loomStillValid(player *session, state *loomState) bool {
	if s == nil || state == nil || !playerCanHoldWindow(player) {
		return false
	}
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	if player.dimensionID() != dim {
		return false
	}
	if !s.blockStillIs(dim, pos, func(state uint16) bool {
		name, ok := s.blockNameOf(state)
		return ok && name == "minecraft:loom"
	}) {
		return false
	}
	return player.withinContainerReach(pos[0], pos[1], pos[2])
}

// cartographyStillValid 报告制图台窗口是否仍有效。
func (s *Server) cartographyStillValid(player *session, state *cartographyState) bool {
	if s == nil || state == nil || !playerCanHoldWindow(player) {
		return false
	}
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	if player.dimensionID() != dim {
		return false
	}
	if !s.blockStillIs(dim, pos, func(state uint16) bool {
		name, ok := s.blockNameOf(state)
		return ok && name == "minecraft:cartography_table"
	}) {
		return false
	}
	return player.withinContainerReach(pos[0], pos[1], pos[2])
}

// lecternStillValid 报告讲台窗口是否仍有效。
func (s *Server) lecternStillValid(player *session, state *lecternState) bool {
	if s == nil || state == nil || !playerCanHoldWindow(player) {
		return false
	}
	state.mu.Lock()
	dim, pos := state.dim, state.pos
	state.mu.Unlock()
	if player.dimensionID() != dim {
		return false
	}
	if !s.blockStillIs(dim, pos, func(state uint16) bool {
		name, ok := s.blockNameOf(state)
		return ok && name == "minecraft:lectern"
	}) {
		return false
	}
	return player.withinContainerReach(pos[0], pos[1], pos[2])
}

// validateOpenWindow 校验玩家当前打开的窗口是否仍然有效，失效时主动关闭并
// 通知客户端（原版 stillValid 每 tick 检查）。由会话读循环在每个数据包后调用。
func (s *session) validateOpenWindow() {
	if s == nil {
		return
	}
	server := s.server
	if server == nil {
		return
	}
	switch {
	case s.connContainer() != nil:
		if container := s.connContainer(); container != nil && !server.containerStillValid(s, container) {
			server.closeContainer(s, true)
		}
	case s.getOpenCraft() != nil:
		if state := s.getOpenCraft(); state != nil && !server.craftStillValid(s, state) {
			server.closeCrafting(s, true)
		}
	case s.getStonecutter() != nil:
		if state := s.getStonecutter(); state != nil && !server.stonecutterStillValid(s, state) {
			server.closeStonecutter(s, true)
		}
	case s.getSmithing() != nil:
		if state := s.getSmithing(); state != nil && !server.smithingStillValid(s, state) {
			server.closeSmithing(s, true)
		}
	case s.getAnvil() != nil:
		if state := s.getAnvil(); state != nil && !server.anvilStillValid(s, state) {
			server.closeAnvil(s, true)
		}
	case s.getGrindstone() != nil:
		if state := s.getGrindstone(); state != nil && !server.grindstoneStillValid(s, state) {
			server.closeGrindstone(s, true)
		}
	case s.getEnchanting() != nil:
		if state := s.getEnchanting(); state != nil && !server.enchantingStillValid(s, state) {
			server.closeEnchanting(s, true)
		}
	case s.getLoom() != nil:
		if state := s.getLoom(); state != nil && !server.loomStillValid(s, state) {
			server.closeLoom(s, true)
		}
	case s.getCartography() != nil:
		if state := s.getCartography(); state != nil && !server.cartographyStillValid(s, state) {
			server.closeCartography(s, true)
		}
	case s.getLectern() != nil:
		if state := s.getLectern(); state != nil && !server.lecternStillValid(s, state) {
			server.closeLectern(s, true)
		}
	}
}
