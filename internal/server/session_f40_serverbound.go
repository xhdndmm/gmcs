//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/mcnbt"
	"gmcs/internal/protocol"
)

// 本文件把 F39 已解析的 10 个 Play serverbound 包接入会话读循环：
//
//   - Query Block NBT（0x01）、Query Entity NBT（0x18）
//   - Set Difficulty（0x03）、Lock Difficulty（0x1C）
//   - Configuration Acknowledged（0x0F）
//   - Set Slot State（0x13）
//   - Pick Item From Block（0x23）、Pick Item From Entity（0x24）
//   - Pong（0x2C，直接由 session_play.go 派发到 session.handlePingResponse）
//   - Advancement Tab（0x31）
//
// 字段合法性由 internal/protocol 的 Parse* 负责，权限与状态校验在各
// handler 内完成；畸形或越权包静默丢弃，不 panic、不破坏权威状态。

const (
	// pickItemMaxReachSq 是 Pick Item From Block / Entity 的最大交互距离平方
	// （原版玩家交互距离 4.5 + 宽松余量，取 6.5 格）。
	pickItemMaxReachSq = 6.5 * 6.5
)

// blockToPickItemMap 映射方块名与其实际物品名不同的常见方块（如红石线、
// 墙上火把、成熟作物、含液炼药锅、细雪等）。未列出的方块默认直接查同名物品。
var blockToPickItemMap = map[string]string{
	"minecraft:redstone_wire":         "minecraft:redstone",
	"minecraft:wall_torch":            "minecraft:torch",
	"minecraft:soul_wall_torch":       "minecraft:soul_torch",
	"minecraft:redstone_wall_torch":   "minecraft:redstone_torch",
	"minecraft:copper_wall_torch":     "minecraft:copper_torch",
	"minecraft:wheat":                 "minecraft:wheat_seeds",
	"minecraft:carrots":               "minecraft:carrot",
	"minecraft:potatoes":              "minecraft:potato",
	"minecraft:beetroots":             "minecraft:beetroot_seeds",
	"minecraft:melon_stem":            "minecraft:melon_seeds",
	"minecraft:attached_melon_stem":   "minecraft:melon_seeds",
	"minecraft:pumpkin_stem":          "minecraft:pumpkin_seeds",
	"minecraft:attached_pumpkin_stem": "minecraft:pumpkin_seeds",
	"minecraft:torchflower_crop":      "minecraft:torchflower_seeds",
	"minecraft:pitcher_crop":          "minecraft:pitcher_pod",
	"minecraft:tall_seagrass":         "minecraft:seagrass",
	"minecraft:sweet_berry_bush":      "minecraft:sweet_berries",
	"minecraft:cave_vines":            "minecraft:glow_berries",
	"minecraft:cave_vines_plant":      "minecraft:glow_berries",
	"minecraft:cocoa":                 "minecraft:cocoa_beans",
	"minecraft:bamboo_sapling":        "minecraft:bamboo",
	"minecraft:tripwire":              "minecraft:string",
	"minecraft:water_cauldron":        "minecraft:cauldron",
	"minecraft:lava_cauldron":         "minecraft:cauldron",
	"minecraft:powder_snow_cauldron":  "minecraft:cauldron",
	"minecraft:powder_snow":           "minecraft:powder_snow_bucket",
	"minecraft:kelp_plant":            "minecraft:kelp",
	"minecraft:weeping_vines_plant":   "minecraft:weeping_vines",
	"minecraft:twisting_vines_plant":  "minecraft:twisting_vines",
	"minecraft:big_dripleaf_stem":     "minecraft:big_dripleaf",
	"minecraft:water":                 "",
	"minecraft:lava":                  "",
	"minecraft:air":                   "",
	"minecraft:cave_air":              "",
	"minecraft:void_air":              "",
	"minecraft:fire":                  "",
	"minecraft:soul_fire":             "",
	"minecraft:nether_portal":         "",
	"minecraft:end_portal":            "",
	"minecraft:end_gateway":           "",
}

// handleQueryBlockNBT 处理 Query Block NBT（0x01）。
// 原版 handleBlockEntityTagQuery 只允许 2 级及以上权限，随后把方块实体 NBT
// （区块未加载或不存在方块实体时为 null / TAG_End）放进 Tag Query Response
// （clientbound 0x79）回送给查询玩家。
func (s *session) handleQueryBlockNBT(packet []byte) {
	txID, x, y, z, err := protocol.ParseQueryBlockNBT(packet)
	if err != nil {
		return
	}
	if s.server.opLevel(s.name) < 2 {
		return
	}
	compound := s.server.queryBlockNBTAt(s.dimensionID(), x, y, z)
	nbtBytes, err := mcnbt.EncodeNetwork(compound)
	if err != nil {
		return
	}
	s.tryWrite(protocol.EncodeTagQueryResponse(txID, nbtBytes))
}

// handleSetDifficulty 处理 Set Difficulty（0x03）。
// 原版 handleChangeDifficulty：2 级权限且难度未锁定时调用
// MinecraftServer.setDifficulty(difficulty, false)，后者保持锁定标志并
// 向所有玩家广播 Change Difficulty。锁定期间请求被忽略。
func (s *session) handleSetDifficulty(difficulty int32) {
	if s.server.opLevel(s.name) < 2 {
		return
	}
	packet, ok := s.server.trySetWorldDifficulty(config.Difficulty(difficulty))
	if !ok {
		return
	}
	s.server.broadcastPacket(packet)
	_ = s.server.saveLevelState()
}

// handleConfigurationAcknowledged 处理 Configuration Acknowledged（0x0F）。
// 仅当服务端先前发送了 Start Configuration（0x74）并置位 awaitingConfigAck
// 时，确认后进入 runConfiguration 完成运行时重配置；未等待确认时收到该包则
// 校验空负载后忽略（不断线）。
func (s *session) handleConfigurationAcknowledged(packet []byte) {
	if err := protocol.ParseConfigurationAcknowledged(packet); err != nil {
		return
	}
	if !s.awaitingConfigAck.CompareAndSwap(true, false) {
		return
	}
	s.reconfiguring.Store(true)
	defer s.reconfiguring.Store(false)
	if !s.runConfiguration() {
		_ = s.conn.Close()
	}
}

// handleSetSlotState 处理 Set Slot State（0x13）。
// 原版 handleContainerSlotStateChanged：旁观者或窗口 ID 不匹配时忽略；
// 当玩家当前打开合成器（Crafter）窗口且槽位 0–8 合法时，更新合成器的禁用
// 槽位位掩码并向该合成器的所有观察者广播 Container Set Data（0=启用，1=禁用）。
func (s *session) handleSetSlotState(slotID, windowID int32, active bool) {
	if s.isDead() || s.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if windowID != s.windowID {
		return
	}
	s.server.setCrafterSlotStateFromWindow(s, slotID, windowID, active)
}

// handleQueryEntityNBT 处理 Query Entity NBT（0x18）。
// 原版 handleEntityTagQuery 只允许 2 级及以上权限，并把同维度实体的 NBT
// （不存在时为 null / TAG_End）放进 Tag Query Response（clientbound 0x79）
// 回送给查询玩家。
func (s *session) handleQueryEntityNBT(packet []byte) {
	txID, entityID, err := protocol.ParseQueryEntityNBT(packet)
	if err != nil {
		return
	}
	if s.server.opLevel(s.name) < 2 {
		return
	}
	compound := s.server.queryEntityNBTByID(s.dimensionID(), entityID)
	nbtBytes, err := mcnbt.EncodeNetwork(compound)
	if err != nil {
		return
	}
	s.tryWrite(protocol.EncodeTagQueryResponse(txID, nbtBytes))
}

// handleLockDifficulty 处理 Lock Difficulty（0x1C）。
// 原版 handleLockDifficulty：2 级权限可切换锁定标志，随后
// MinecraftServer.setDifficultyLocked 向所有玩家广播 Change Difficulty。
func (s *session) handleLockDifficulty(locked bool) {
	if s.server.opLevel(s.name) < 2 {
		return
	}
	s.server.broadcastPacket(s.server.setDifficultyLockFlag(locked))
	_ = s.server.saveLevelState()
}

// handlePickItemFromBlock 处理 Pick Item From Block（0x23）。
// 校验交互距离与已加载区块，将目标方块映射为对应物品堆栈后按原版规则选取：
// 快捷栏已有同类物品时直接切换选中槽位；背包已有时与空/当前快捷栏槽位交换；
// 创造模式背包中不存在时放入空/当前快捷栏槽位。includeData 暂不复制方块实体组件。
func (s *session) handlePickItemFromBlock(packet []byte) {
	x, y, z, _, err := protocol.ParsePickItemFromBlock(packet)
	if err != nil {
		return
	}
	if s.isDead() || s.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	px, py, pz, _, _ := s.playerPosition()
	dx := (float64(x) + 0.5) - px
	dy := (float64(y) + 0.5) - (py + 1.62)
	dz := (float64(z) + 0.5) - pz
	if !(dx*dx+dy*dy+dz*dz <= pickItemMaxReachSq) {
		return
	}
	w := s.server.worldFor(s.dimensionID())
	if w == nil {
		return
	}
	state := w.BlockAtNoLoad(x, y, z)
	blockName, ok := s.server.blockNameOf(state)
	if !ok {
		return
	}
	stack, ok := pickItemForBlock(blockName)
	if !ok || stack.IsEmpty() {
		return
	}
	s.applyPickedItem(stack)
}

// handlePickItemFromEntity 处理 Pick Item From Entity（0x24）。
// 按同维度实体 ID 与交互距离定位生物、载具、物品展示框或画作，映射为对应
// 刷怪蛋/物品堆栈后执行与 Pick Item From Block 相同的快捷栏选取逻辑。
func (s *session) handlePickItemFromEntity(packet []byte) {
	entityID, _, err := protocol.ParsePickItemFromEntity(packet)
	if err != nil {
		return
	}
	if s.isDead() || s.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	stack, ok := s.server.pickItemForEntity(s, entityID)
	if !ok || stack.IsEmpty() {
		return
	}
	s.applyPickedItem(stack)
}

// handleAdvancementTab 处理 Advancement Tab（0x31，原版
// ServerboundSeenAdvancementsPacket）：
//   - action 0（OPENED_TAB）：校验页签在已加载进度树中存在（为根进度），保存
//     选中页签并回送 Select Advancements Tab（clientbound 0x53）；不存在则清空。
//   - action 1（CLOSED_SCREEN）：清空当前选中页签。
func (s *session) handleAdvancementTab(packet []byte) {
	action, tabID, err := protocol.ParseAdvancementTab(packet)
	if err != nil {
		return
	}
	switch action {
	case 0:
		if s.server.hasAdvancementTab(tabID) {
			s.setSelectedAdvancementTab(tabID)
			s.tryWrite(protocol.EncodeSelectAdvancementsTab(tabID))
		} else {
			s.setSelectedAdvancementTab("")
		}
	case 1:
		s.setSelectedAdvancementTab("")
	}
}

func buildR1310MobPickItemNames() []string {
	names := make([]string, len(mobKinds))
	for i := range mobKinds {
		name := mobKinds[i].name
		switch {
		case name == "":
			continue
		case name == "minecraft:armor_stand":
			names[i] = name
		default:
			names[i] = name + "_spawn_egg"
		}
	}
	return names
}

var r1310MobPickItemNames = buildR1310MobPickItemNames()

func r1310WithinPickReach(px, py, pz, ex, ey, ez float64) bool {
	if !finiteFloat(px) || !finiteFloat(py) || !finiteFloat(pz) ||
		!finiteFloat(ex) || !finiteFloat(ey) || !finiteFloat(ez) {
		return false
	}
	dx, dy, dz := ex-px, ey-py, ez-pz
	return dx*dx+dy*dy+dz*dz <= pickItemMaxReachSq
}

// pickItemForBlock 将方块名映射为中键选取的物品堆栈（数量 1）。
func pickItemForBlock(blockName string) (item.Stack, bool) {
	if mapped, found := blockToPickItemMap[blockName]; found {
		if mapped == "" {
			return item.Empty(), false
		}
		return pickStackByName(mapped)
	}
	return pickStackByName(blockName)
}

// pickItemForEntity 查找同维度交互距离内的实体并解析中键选取物品堆栈。
func (s *Server) pickItemForEntity(player *session, entityID int32) (item.Stack, bool) {
	dim := player.dimensionID()
	px, py, pz, _, _ := player.playerPosition()
	eyeY := py + 1.62

	s.entityMu.Lock()
	defer s.entityMu.Unlock()

	if m, ok := s.mobs[entityID]; ok && m != nil && m.Dim == dim && !m.Dead {
		if !r1310WithinPickReach(px, eyeY, pz, m.X, m.Y, m.Z) {
			return item.Empty(), false
		}
		if int(m.Kind) >= 0 && int(m.Kind) < len(r1310MobPickItemNames) {
			if name := r1310MobPickItemNames[m.Kind]; name != "" {
				return pickStackByName(name)
			}
		}
		return item.Empty(), false
	}
	if v, ok := s.vehicles[entityID]; ok && v != nil && v.Dim == dim {
		if !r1310WithinPickReach(px, eyeY, pz, v.X, v.Y, v.Z) {
			return item.Empty(), false
		}
		if v.ItemName != "" {
			return pickStackByName(v.ItemName)
		}
		return item.Empty(), false
	}
	if f, ok := s.frames[entityID]; ok && f != nil && f.Dim == dim {
		if !r1310WithinPickReach(px, eyeY, pz, f.X, f.Y, f.Z) {
			return item.Empty(), false
		}
		if !f.Item.IsEmpty() {
			picked := f.Item
			picked.Count = 1
			return picked, true
		}
		if f.Glow {
			return pickStackByName("minecraft:glow_item_frame")
		}
		return pickStackByName("minecraft:item_frame")
	}
	if p, ok := s.paintings[entityID]; ok && p != nil && p.Dim == dim {
		if !r1310WithinPickReach(px, eyeY, pz, p.X, p.Y, p.Z) {
			return item.Empty(), false
		}
		return pickStackByName("minecraft:painting")
	}
	return item.Empty(), false
}

// applyPickedItem 将选取的物品放入/切换至玩家快捷栏并同步客户端。
func (s *session) applyPickedItem(stack item.Stack) {
	if stack.IsEmpty() {
		return
	}
	target := -1
	syncSlot := -1
	selected := s.selectedHotbarSlot()
	creative := s.gameModeID() == uint8(config.GameModeCreative)
	pickTarget := func(invSlots *[item.InventorySlots]item.Stack) int {
		for slot := 0; slot < 9; slot++ {
			if invSlots[slot].IsEmpty() {
				return slot
			}
		}
		if selected >= 0 && selected < 9 {
			return selected
		}
		return 0
	}

	s.inventory.WithLock(func(invSlots *[item.InventorySlots]item.Stack) {
		// 1. 快捷栏已有同类物品：直接切换到该槽位。
		for slot := 0; slot < 9; slot++ {
			if cur := invSlots[slot]; !cur.IsEmpty() && cur.ItemID == stack.ItemID {
				target = slot
				return
			}
		}
		// 2. 主背包（9–35）已有同类物品：换入空快捷栏或当前选中快捷栏槽位。
		for invSlot := 9; invSlot < 36; invSlot++ {
			if cur := invSlots[invSlot]; !cur.IsEmpty() && cur.ItemID == stack.ItemID {
				t := pickTarget(invSlots)
				prev := invSlots[t]
				invSlots[t] = cur
				invSlots[invSlot] = prev
				target = t
				syncSlot = invSlot
				return
			}
		}
		// 3. 创造模式：背包中没有时生成 1 件放入空/当前快捷栏槽位。
		if !creative {
			return
		}
		t := pickTarget(invSlots)
		if prev := invSlots[t]; !prev.IsEmpty() {
			// 若当前快捷栏槽位非空，尽量把原物品移到主背包空位。
			for invSlot := 9; invSlot < 36; invSlot++ {
				if invSlots[invSlot].IsEmpty() {
					invSlots[invSlot] = prev
					syncSlot = invSlot
					break
				}
			}
		}
		stack.Count = 1
		invSlots[t] = stack
		target = t
	})
	if target < 0 {
		return
	}
	if syncSlot >= 0 {
		s.syncInventorySlot(syncSlot)
	}
	s.syncInventorySlot(target)
	s.setSelectedHotbarSlot(target)
	s.tryWrite(protocol.EncodeSetHeldSlot(int32(target)))
}

// pickTargetHotbarSlot 优先返回快捷栏首个空槽位，否则返回当前选中槽位。
func (s *session) pickTargetHotbarSlot() int {
	target := -1
	s.inventory.WithLock(func(invSlots *[item.InventorySlots]item.Stack) {
		for slot := 0; slot < 9; slot++ {
			if invSlots[slot].IsEmpty() {
				target = slot
				return
			}
		}
	})
	if target >= 0 {
		return target
	}
	return s.selectedHotbarSlot()
}

func pickStackByName(name string) (item.Stack, bool) {
	stack, err := item.FromName(name, 1)
	if err != nil || stack.IsEmpty() {
		return item.Empty(), false
	}
	return stack, true
}
