//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// runPlay 发送进入世界所需的初始数据包，注册到玩家列表，并进入游戏主循环。
func (s *session) runPlay() {
	s.teleportID.Store(1)
	// 人数上限（原版 multiplayer.disconnect.server_full）：已满时拒绝新玩家，
	// 同 UUID 的重连（旧会话仍在列表）允许替换加入。
	if s.server.isFullFor(s) {
		s.kickWithComponent("multiplayer.disconnect.server_full")
		return
	}
	if !s.startOutput() {
		return
	}
	defer s.stopOutput()
	// 注册到玩家列表；离开时（任何返回路径）保存玩家数据并注销。
	others := s.server.registerPlayer(s)
	defer s.server.unregisterPlayer(s)
	defer s.server.savePlayerData(s)
	defer s.stopChunkStream()

	// 恢复上次退出时的玩家数据（位置/生命/饥饿/游戏模式/物品栏）；
	// 没有记录时按新玩家处理（出生点 + 初始物品）。
	restored := false
	if record, ok := s.server.playerDataSnapshot(s.uuid); ok {
		s.applyPlayerRecord(record)
		restored = true
	} else if stats, advancements := s.server.loadVanillaPlayerExtras(s.uuid); len(stats) > 0 || len(advancements) > 0 {
		// players.json 没有记录，但原版 stats/advancements JSON 存在：
		// 作为新玩家进入世界时仍恢复统计与进度。
		restoreAdvancementProgress(s.server, s, advancements)
		s.restorePlayerStats(stats)
	}
	// force_gamemode（原版 server.properties 的 force-gamemode）：开启时用配置
	// 的 game_mode 覆盖存档中的模式，否则沿用存档。必须在构造 LoginPlay 之前
	// 应用，Spawn 与后续同步都用这里的最终模式。
	if s.server.config.ForceGameMode {
		s.setGameMode(s.server.defaultGameMode)
	}
	dim := s.dimensionID()
	spawnX, spawnY, spawnZ := s.server.spawnPositionFor(dim)
	if !restored {
		s.setPlayerPosition(spawnX, spawnY, spawnZ, 0, 0)
	}
	x, y, z, yaw, pitch := s.playerPosition()
	// 兜底：玩家初始位置若与方块碰撞形状重叠（恢复的旧存档被地形改动覆盖、
	// 出生点被后放置的方块占据等），必须推到空位，否则客户端的所有移动都会
	// 被穿墙校验拒绝，表现为“出生后无法移动”。
	if w := s.server.worldFor(dim); w != nil {
		if nx, ny, nz, moved := unstickPlayerPosition(w, x, y, z); moved {
			x, y, z = nx, ny, nz
			s.setPlayerPosition(x, y, z, yaw, pitch)
			if !restored {
				spawnX, spawnY, spawnZ = x, y, z
			}
			slog.Warn("玩家初始位置位于方块内，已推送到最近空位",
				"name", s.name, "dimension", dim.Name(), "y", y)
		}
	}

	login := protocol.LoginPlayData{
		EntityID:            s.entityID,
		DimensionNames:      dimensionNames(),
		MaxPlayers:          int32(s.server.serverMaxPlayers()),
		ViewDistance:        int32(s.server.config.ViewDistance),
		SimulationDistance:  int32(s.server.config.ViewDistance),
		EnableRespawnScreen: true,
		EnforcesSecureChat:  s.server.config.OnlineMode,
		Spawn:               s.server.spawnInfo(dim, s.gameModeID()),
	}

	// 注册时按默认维度加载过实体；恢复出的维度可能不同。
	s.server.ensureEntitiesLoaded(dim)

	// 进入世界的前置包。
	packets := [][]byte{
		protocol.EncodeLoginPlay(login),
		// 权限等级（原版 PlayerList.sendPlayerPermissionLevel）：Entity Event
		// 状态 24..28 对应权限等级 0..4，客户端据此更新 LocalPlayer 的
		// permissionLevel；缺失时等级为 0，客户端会本地拦掉 F3+F4 切换。
		protocol.EncodeEntityEvent(s.entityID, playerPermissionLevelEvent(s.server.opLevel(s.name))),
		s.server.difficultyPacket(),
		protocol.EncodeSetDefaultSpawnPosition(dim.Name(),
			int(math.Floor(spawnX)), int(math.Floor(spawnY)), int(math.Floor(spawnZ)), 0, 0),
	}
	if centerX, centerZ, half := s.server.worldBorderSnapshot(); half > 0 {
		// 世界边界（正方形；警告距离 5 格、警告时间 15 秒）。
		size := half * 2
		packets = append(packets, s.server.worldBorderPacket(centerX, centerZ, size))
	}
	centerX := int(math.Floor(x)) >> 4
	centerZ := int(math.Floor(z)) >> 4
	packets = append(packets,
		protocol.EncodeGameEvent(13, 0), // 开始等待区块
		protocol.EncodeSetCenterChunk(int32(centerX), int32(centerZ)),
	)
	if err := s.writePackets(packets...); err != nil {
		return
	}
	s.noteTeleport(s.teleportID.Load())
	// 玩家周围视距内的全部区块（由近到远；跨区块移动时由 updateChunks 增量维护）。
	if err := s.syncChunks(centerX, centerZ); err != nil {
		slog.Error("failed to send spawn chunks", "name", s.name, "error", err)
		return
	}

	visible := s.server.markVisiblePlayersForJoin(s, others, dim, x, z)
	packets = make([][]byte, 0, 16+len(others)*2+len(visible)*4)
	packets = append(packets,
		protocol.EncodeSynchronizePlayerPosition(s.teleportID.Load(), x, y, z, 0, 0, 0, yaw, pitch),
		protocol.EncodePlayerInfoAddPlayer(s.uuid, s.name, s.profileProperties),
	)
	for _, other := range others {
		packets = append(packets, protocol.EncodePlayerInfoAddPlayer(other.uuid, other.name, other.profileProperties))
	}
	for _, other := range others {
		// 已上报聊天会话公钥的玩家：把会话信息也发给新玩家。
		if session := other.chatSessionSnapshot(); session != nil {
			packets = append(packets, protocol.EncodePlayerInfoChatSession(other.uuid, *session))
		}
	}
	for _, other := range visible {
		// 其他玩家已在世界中的实体（皮肤来自上面的玩家列表档案属性；
		// 动态元数据包含皮肤层、主手、姿态、共享 flags 与 living flags）。
		// 只有 64 格内同维度的玩家可见，更远的玩家在靠近时由实体跟踪补发。
		packets = append(packets, s.server.playerSpawnPacket(other))
		packets = append(packets, s.server.playerEntityMetadataPackets(other)...)
		packets = append(packets, s.server.playerEquipmentPacket(other))
	}
	packets = append(packets, protocol.EncodeSystemChat("Welcome to "+s.server.config.VersionName+"!"))
	// 记分板显示槽/分数在进入世界时同步。
	s.server.syncScoreboard(s)
	// 向客户端声明命令树，使聊天栏支持 /help、/list、/say、/spawn、/gamemode。
	packets = append(packets, protocol.EncodeDeclareCommands(s.server.serverCommands(s)))
	// 配方书：声明全部配方并下发显示条目（内容与玩家无关，预编码共享）。
	if book := s.server.currentRecipeBook(); book != nil {
		packets = append(packets,
			book.updateRecipes,
			book.addPacket,
			protocol.EncodeRecipeBookSettings(
				protocol.RecipeBookSetting{}, protocol.RecipeBookSetting{},
				protocol.RecipeBookSetting{}, protocol.RecipeBookSetting{}),
		)
	}
	if !restored {
		// 仅新玩家发放初始物品；恢复的玩家沿用其已保存的物品栏。
		s.giveStartingItems()
	}
	// 进入世界时同步完整物品栏与选中的快捷栏槽位。
	packets = append(packets, s.inventoryContentPacket())
	packets = append(packets, protocol.EncodeSetHeldSlot(int32(s.selectedHotbarSlot())))
	health, food, saturation := s.healthStatus()
	packets = append(packets, protocol.EncodeUpdateHealth(health, food, saturation))
	// 玩家实体基础元数据：主手（来自 Client Information 的 main_hand）、
	// 吸收生命值与分数；姿态、共享 flags 与 living flags 随进入世界一并
	// 下发，避免初始观察者按默认站立/未使用物品渲染。
	packets = append(packets, s.playerBaseMetadataPackets()...)
	packets = append(packets, playerStateMetadataPackets(s)...)
	packets = append(packets, s.effectPackets()...)
	// 世界时间（下界/末地为固定时间，不发送时间更新包）与经验条。
	if dim == world.DimensionOverworld {
		packets = append(packets,
			s.server.updateTimePacket(),
		)
		// 当前天气（gmcs 在进入世界时主动同步，见 weatherJoinPackets）。
		packets = append(packets, s.server.weatherJoinPackets()...)
	}
	experienceBar, experienceLevel, experienceTotal := s.experienceStatus()
	packets = append(packets, protocol.EncodeSetExperience(experienceBar, experienceLevel, experienceTotal))
	if err := s.writePackets(packets...); err != nil {
		return
	}
	// 世界中已有的生物与掉落物也要发送给新玩家。
	if err := s.server.sendExistingEntities(s); err != nil {
		return
	}
	s.markJoined()
	// 配方书的显式 give/take 覆盖在默认全量配方之后重放；必须放在进入世界
	// 的固定初始包序列之后，避免影响登录流程的包顺序断言。
	for _, packet := range s.server.playerRecipeRestorePackets(s) {
		s.tryWrite(packet)
	}
	// 通知其他玩家：新玩家加入（档案属性 + 实体）。
	s.server.broadcastPacketExcluding(protocol.EncodePlayerInfoAddPlayer(s.uuid, s.name, s.profileProperties), s)
	s.server.sendPlayerEntityAdd(s, dim, x, z)
	s.server.broadcastPacketExcluding(protocol.EncodeSystemChat(s.name+" joined the game"), s)
	s.server.auditLog("join", "player", s.name, "uuid", uuidString(s.uuid), "dimension", dim.Name())
	slog.Info("player joined the world", "name", s.name, "entityId", s.entityID)

	stop := make(chan struct{})
	var keepAliveWG sync.WaitGroup
	keepAliveWG.Add(1)
	go func() {
		defer keepAliveWG.Done()
		s.keepAliveLoop(stop)
	}()
	// 进入读循环前把进入世界的全部待写数据刷出（广播路径写入的包
	// 依赖 Tick/读循环的 flush 时机，这里保证客户端立即开始加载）。
	s.flushWrites()
	s.server.drainPlayerWrites()
	s.playReadLoop()
	close(stop)
	keepAliveWG.Wait()
	// 会话结束：保存并关闭可能仍打开的容器/合成窗口。
	s.server.closeContainer(s, false)
	s.server.closeCrafting(s, false)
	s.server.closeStonecutter(s, false)
	s.server.closeSmithing(s, false)
	s.server.closeAnvil(s, false)
	s.server.closeGrindstone(s, false)
	s.server.closeEnchanting(s, false)
	s.server.closeEnderChest(s, false)
	s.server.returnInventoryCraft(s)
	s.awardCustomStat(protocol.CustomStatLeaveGame, 1)
	s.server.auditLog("leave", "player", s.name, "uuid", uuidString(s.uuid))
	slog.Info("player disconnected", "name", s.name)
}

// selectedHotbarSlot 返回当前选中的快捷栏槽位（0–8）。
func (s *session) selectedHotbarSlot() int {
	return int(s.selectedSlot.Load())
}

// setSelectedHotbarSlot 设置选中的快捷栏槽位；越界值被忽略
// （与原版 Inventory.setSelectedSlot 一样不接受 0–8 之外的值）。
func (s *session) setSelectedHotbarSlot(slot int) {
	if slot < item.SlotHotbarStart || slot > item.SlotHotbarEnd {
		return
	}
	s.selectedSlot.Store(int32(slot))
}

type r1605SlotSpan struct{ start, end int }

// inventoryContentPacket 返回玩家物品栏窗口（窗口 0）的完整内容包。
func (s *session) inventoryContentPacket() []byte {
	backing := craftSlotBacking{player: s, state: s.invCraftState(), windowZero: true}
	count := backing.SlotCount()
	buf := make([]byte, 0, count*2+2)
	var spansBuf [64]r1605SlotSpan
	var spans []r1605SlotSpan
	var slotsBuf [64][]byte
	var slots [][]byte
	if count <= len(spansBuf) {
		spans = spansBuf[:count]
		slots = slotsBuf[:count]
	} else {
		spans = make([]r1605SlotSpan, count)
		slots = make([][]byte, count)
	}
	for i := range count {
		start := len(buf)
		buf = backing.Get(i).AppendSlot(buf)
		spans[i] = r1605SlotSpan{start: start, end: len(buf)}
	}
	cursorStart := len(buf)
	buf = s.getCursor().AppendSlot(buf)
	cursor := buf[cursorStart:]
	for i, sp := range spans {
		slots[i] = buf[sp.start:sp.end]
	}
	return protocol.EncodeContainerSetContent(
		protocol.PlayerInventoryWindowID, s.windowState, slots, cursor)
}

// giveStartingItems 把配置中的初始物品发放到快捷栏，返回同步给客户端的数据包。
// 支持 "minecraft:stone" 与 "minecraft:stone*64" 两种写法。
func (s *session) giveStartingItems() {
	slot := item.SlotHotbarStart
	for _, entry := range s.server.config.StartingItems {
		if slot > item.SlotHotbarEnd {
			break
		}
		name, count := splitItemCount(entry)
		stack, err := item.FromName(name, count)
		if err != nil {
			slog.Warn("unknown starting item", "name", s.name, "item", entry, "error", err)
			continue
		}
		s.inventory.Set(slot, stack)
		slot++
	}
}

// splitItemCount 解析初始物品配置："minecraft:stone"（默认 1 个）或
// "minecraft:stone*64"（显式数量，上限一栈 64）。
func splitItemCount(entry string) (string, int32) {
	name := strings.TrimSpace(entry)
	index := strings.LastIndex(name, "*")
	if index < 0 {
		return name, 1
	}
	parsed, err := strconv.ParseInt(strings.TrimSpace(name[index+1:]), 10, 32)
	if err != nil || parsed < 1 {
		return strings.TrimSpace(name[:index]), 1
	}
	if parsed > 64 {
		parsed = 64
	}
	return strings.TrimSpace(name[:index]), int32(parsed)
}

// keepAliveLoop 周期发送 Keep Alive；写失败时关闭连接以唤醒读循环。
// 与原版一致：上一轮 Keep Alive 未响应时不再发送新包，而是按超时断开
// （避免替换 pending 后旧响应被误判为“未请求的 Keep Alive”）。
func (s *session) keepAliveLoop(stop <-chan struct{}) {
	ticker := time.NewTicker(s.server.keepAliveInterval)
	defer ticker.Stop()
	for {
		select {
		case <-stop:
			return
		case <-ticker.C:
			s.keepAliveMu.Lock()
			if s.pendingKeepAlive != 0 {
				s.keepAliveMu.Unlock()
				s.kickWithComponent("disconnect.timeout")
				return
			}
			id := time.Now().UnixMilli()
			s.pendingKeepAlive = id
			s.keepAliveMu.Unlock()
			if err := s.writePacket(protocol.EncodeKeepAlivePlay(id)); err != nil {
				_ = s.conn.Close()
				return
			}
			// Keep Alive 成功入队后附带一次 Ping 探针；Pong 只用于测量
			// 往返时延，不参与超时判定。
			s.sendPingProbe()
		}
	}
}

// playReadLoop 处理 Play 阶段的客户端数据包。
func (s *session) playReadLoop() {
	for {
		// 应用 Tick 线程排队的挖掘副作用（延迟破坏补发、耐久损耗）。
		s.applyDeferredMiningEffects()
		timeout := s.server.playTimeout
		if timeout <= 0 {
			timeout = playTimeout
		}
		packet, err := s.readPacket(timeout)
		if err != nil {
			return
		}
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			return
		}
		// 窗口方块的有效性检查（原版 ServerPlayer#tick 的 stillValid）：
		// 玩家走远或方块变化时自动关闭窗口。放在读循环里执行，
		// 保证窗口字段仍只由本会话的读循环串行访问。
		if s.hasAnyOpenWindow() {
			s.server.closeWindowOutOfReach(s)
		}
		switch packetID {
		case protocol.PlayServerboundPacketIDKeepAlive:
			id, err := protocol.ParsePlayKeepAlive(packet)
			if err != nil {
				continue
			}
			s.keepAliveMu.Lock()
			matched := s.pendingKeepAlive != 0 && s.pendingKeepAlive == id
			if matched {
				s.pendingKeepAlive = 0
			}
			s.keepAliveMu.Unlock()
			if !matched {
				// 原版：未请求或过期的 Keep Alive 直接断开。
				s.kickWithComponent("disconnect.timeout")
				return
			}
		case protocol.PlayServerboundPacketIDPong:
			if id, err := protocol.ParsePlayPong(packet); err == nil {
				s.handlePingResponse(id)
			}
		case protocol.PlayServerboundPacketIDChatMessage:
			if !s.chatBudget.allow(time.Now(), chatRate, chatBurst) {
				continue // 聊天洪泛：丢弃（防止广播放大）
			}
			message, err := protocol.ParseSignedChatMessage(packet)
			if err != nil {
				slog.Debug("malformed chat message", "name", s.name, "error", err)
				continue
			}
			// 先校验消息确认窗口（原版 handleChat 的第一步），不一致即断开。
			lastSeen, err := s.applyChatLastSeenUpdate(message)
			if err != nil {
				slog.Info("chat validation failed", "name", s.name, "error", err)
				s.kickWithComponent("multiplayer.disconnect.chat_validation_failed")
				return
			}
			// 再校验消息签名与消息链（原版 SignedMessageChain.Decoder）。
			verified, reason := s.resolveChatMessage(message, lastSeen)
			if reason != "" {
				slog.Info("chat message rejected", "name", s.name, "reason", reason)
				s.kickWithComponent(reason)
				return
			}
			s.server.broadcastChatMessage(s, verified)
		case protocol.PlayServerboundPacketIDChatSessionUpdate:
			if !s.chatBudget.allow(time.Now(), chatRate, chatBurst) {
				continue // 聊天会话更新洪泛：避免全服广播放大
			}
			session, err := protocol.ParseChatSessionUpdate(packet)
			if err != nil {
				slog.Debug("malformed chat session update", "name", s.name, "error", err)
				continue
			}
			switch s.acceptChatSession(session) {
			case chatSessionAccepted:
				// 把会话公钥分发给其他玩家（Player Info 的 Initialize Chat），
				// 使客户端能够识别该玩家的聊天会话信息。
				s.server.broadcastPacketExcluding(protocol.EncodePlayerInfoChatSession(s.uuid, session), s)
			case chatSessionDuplicate:
				// 与原版一致：与现有会话相同的重复上报直接忽略。
			default:
				// 会话被拒绝（公钥非法或密钥降级）：可能已经断开连接。
				return
			}
		case protocol.PlayServerboundPacketIDChatCommand:
			if !s.chatBudget.allow(time.Now(), chatRate, chatBurst) {
				continue // 命令洪泛：与聊天同桶限流
			}
			command, err := protocol.ParseChatCommand(packet)
			if err != nil {
				slog.Debug("malformed chat command", "name", s.name, "error", err)
				continue
			}
			s.server.handleCommand(s, command)
		case protocol.PlayServerboundPacketIDChatCommandSigned:
			if !s.chatBudget.allow(time.Now(), chatRate, chatBurst) {
				continue // 命令洪泛：与聊天同桶限流
			}
			command, err := protocol.ParseSignedChatCommand(packet)
			if err != nil {
				slog.Debug("malformed signed chat command", "name", s.name, "error", err)
				continue
			}
			// 原版 handleChatCommand：先应用 LastSeenMessages.Update，失败按
			// chat_validation_failed 断开；随后按会话消息链校验命令参数签名。
			lastSeen, err := s.applySignedChatCommandLastSeenEntries(command)
			if err != nil {
				slog.Info("signed command chat validation failed", "name", s.name, "error", err)
				s.kickWithComponent("multiplayer.disconnect.chat_validation_failed")
				return
			}
			if reason := s.verifySignedChatCommand(command, lastSeen); reason != "" {
				slog.Info("signed command argument signature rejected", "name", s.name, "reason", reason)
				s.kickWithComponent(reason)
				return
			}
			s.server.handleCommand(s, command.Command)
		case protocol.PlayServerboundPacketIDTabComplete:
			if !s.tabBudget.allow(time.Now(), tabRate, tabBurst) {
				continue // 补全洪泛（每次请求都会构造并发送命令树响应）
			}
			transactionID, text, err := protocol.ParseTabCompleteRequest(packet)
			if err != nil {
				continue
			}
			s.server.handleTabComplete(s, transactionID, text)
		case protocol.PlayServerboundPacketIDConfirmTeleportation:
			if id, err := protocol.ParseConfirmTeleportation(packet); err == nil {
				if s.confirmTeleport(id) {
					slog.Debug("player confirmed teleport", "name", s.name, "teleportId", id)
				} else if id != 0 {
					slog.Debug("player sent stale teleport confirmation", "name", s.name, "teleportId", id)
				}
			}
		case protocol.PlayServerboundPacketIDBundleItemSelected:
			// 收纳袋条目选择：原版由 AbstractContainerMenu.setSelectedBundleItemIndex
			// 直接按窗口槽位写 bundle_contents 的 selectedItem 下标。
			slot, index, err := protocol.ParseSelectBundleItem(packet)
			if err != nil {
				continue
			}
			s.handleSelectBundleItemPacket(slot, index)
		case protocol.PlayServerboundPacketIDInteract:
			details, err := protocol.ParseInteractDetails(packet)
			if err != nil {
				slog.Debug("malformed interact packet", "name", s.name, "error", err)
				continue
			}
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 交互/攻击包洪泛：静默丢弃
			}
			if details.Action == protocol.InteractActionAttack {
				s.server.handleAttack(s, details.TargetID)
			} else {
				s.server.handleInteract(s, details)
			}
		case protocol.PlayServerboundPacketIDChangeGameMode:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 切换游戏模式洪泛：静默丢弃
			}
			mode, err := protocol.ParseChangeGameMode(packet)
			if err == nil {
				s.server.handleChangeGameModePacket(s, mode)
			}
		case protocol.PlayServerboundPacketIDChatAck:
			// 消息确认偏移：原版 LastSeenMessagesValidator.applyOffset。
			offset, err := protocol.ParseChatAck(packet)
			if err != nil {
				continue
			}
			if err := s.applyChatAckOffset(offset); err != nil {
				slog.Info("failed to validate chat acknowledgement offset", "name", s.name, "error", err)
				s.kickWithComponent("multiplayer.disconnect.chat_validation_failed")
				return
			}
		case protocol.PlayServerboundPacketIDClientCommand:
			action, err := protocol.ParsePlayClientCommand(packet)
			if err != nil {
				continue
			}
			switch action {
			case 0:
				// 0 = 重生请求。
				s.server.respawnPlayer(s)
			case 1:
				if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
					continue // 统计请求洪泛：静默丢弃
				}
				// 1 = 请求统计（客户端打开统计界面时发送）：原版
				// ServerGamePacketListenerImpl.handleClientCommand 的
				// REQUEST_STATS 分支调用 ServerStatsCounter.sendStats。
				s.sendStats()
			}
		case protocol.PlayServerboundPacketIDChunkBatchReceived:
			// 客户端回报期望的每 tick 区块数；流 worker 按该速率限制 50ms
			// 窗口内的区块发送量。
			if rate, err := protocol.ParseChunkBatchReceived(packet); err == nil {
				if math.IsNaN(float64(rate)) || math.IsInf(float64(rate), 0) || rate < 0 || rate > 256 {
					rate = 0
				}
				s.desiredChunksPerTick.Store(math.Float32bits(rate))
			}
		case protocol.PlayServerboundPacketIDPlayerPosition:
			x, y, z, onGround, err := protocol.ParsePlayerPosition(packet)
			if err != nil || !validPlayerY(y) {
				continue
			}
			s.setPlayerOnGround(onGround)
			s.handleMove(x, y, z, 0, 0, false, time.Now())
		case protocol.PlayServerboundPacketIDPlayerPositionRotation:
			x, y, z, yaw, pitch, onGround, err := protocol.ParsePlayerPositionRotation(packet)
			if err != nil || !validPlayerY(y) {
				continue
			}
			s.setPlayerOnGround(onGround)
			s.handleMove(x, y, z, yaw, pitch, true, time.Now())
		case protocol.PlayServerboundPacketIDPlayerRotation:
			yaw, pitch, onGround, err := protocol.ParsePlayerRotation(packet)
			if err != nil {
				continue
			}
			if s.teleportAwaitingConfirmation() {
				continue
			}
			if !s.moveBudget.allow(time.Now(), moveRate, moveBurst) {
				continue
			}
			// rotation-only 包同样客户端上报了着地状态（原版 ServerboundMovePlayerPacket.Rot）。
			s.setPlayerOnGround(onGround)
			s.setPlayerRotation(yaw, pitch)
			s.server.broadcastPlayerMove(s)
		case protocol.PlayServerboundPacketIDPlayerMovementFlags:
			// 0x20 只含 MovementFlags 字节（原版 ServerboundMovePlayerPacket$StatusOnly）。
			if flags, err := protocol.ParsePlayerMovementFlags(packet); err == nil {
				s.setPlayerMovementFlags(flags.OnGround, flags.HorizontalCollision)
			}
		case protocol.PlayServerboundPacketIDPlayerAction:
			action, err := protocol.ParsePlayerAction(packet)
			if err != nil {
				continue
			}
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				// 限流丢弃破坏包时仍须确认预测序号（O(1) 合并到下一 tick 单个回执），
				// 否则客户端 BlockStatePredictionHandler 不会回滚本地预测，留下幽灵方块。
				if action.Status == statusStartDestroy || action.Status == statusAbortDestroy || action.Status == statusStopDestroy {
					s.markBlockChangedAck(action.Sequence)
				}
				continue // 交互洪泛（挖掘/丢弃）
			}
			s.server.handlePlayerAction(s, action)
		case protocol.PlayServerboundPacketIDUseItemOn:
			use, err := protocol.ParseUseItemOn(packet)
			if err != nil {
				continue
			}
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				// 限流丢弃放置/使用包时仍须确认预测序号，让客户端回滚本地预测，
				// 避免滚轮连点/高频交互产生大量幽灵方块。
				s.markBlockChangedAck(use.Sequence)
				continue // 交互洪泛（放置/使用）
			}
			s.server.handleUseItemOn(s, use)
		case protocol.PlayServerboundPacketIDSetCarriedItem:
			if slot, err := protocol.ParseSetCarriedItem(packet); err == nil {
				s.server.handleSetCarriedItem(s, slot)
			}
		case protocol.PlayServerboundPacketIDSetCreativeSlot:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 交互洪泛（创造模式物品操作）
			}
			if s.gameModeID() != uint8(config.GameModeCreative) {
				continue // 非创造模式直接忽略，避免触发嵌套组件解码
			}
			slot, err := protocol.ParseSetCreativeSlot(packet)
			if err != nil {
				continue
			}
			var compBuf [8]item.RawComponent
			var components []item.RawComponent
			if len(slot.Components) > 0 {
				if len(slot.Components) <= len(compBuf) {
					components = compBuf[:0]
				} else {
					components = make([]item.RawComponent, 0, len(slot.Components))
				}
				for _, component := range slot.Components {
					components = append(components, item.RawComponent{ID: component.ID, Data: component.Data})
				}
			}
			s.server.handleSetCreativeSlot(s, slot.Slot, slot.ItemID, slot.Count, slot.PotionID, components)
		case protocol.PlayServerboundPacketIDSignUpdate:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 交互洪泛（告示牌提交会向附近玩家广播 Block Entity Data）
			}
			// 告示牌编辑提交：解析后由服务端校验编辑者、蜡封与距离。
			update, err := protocol.ParseSignUpdate(packet)
			if err != nil {
				slog.Debug("malformed sign update", "name", s.name, "error", err)
				continue
			}
			s.server.handleSignUpdate(s, update)
		case protocol.PlayServerboundPacketIDSwingArm:
			if s.dead.Load() {
				continue // 死亡状态不接受挥臂动画
			}
			if !s.swingBudget.allow(time.Now(), swingRate, swingBurst) {
				continue // 挥臂洪泛：丢弃，避免动画广播放大
			}
			if hand, err := protocol.ParseSwingArm(packet); err == nil {
				s.server.broadcastSwing(s, hand)
			}
		case protocol.PlayServerboundPacketIDSpectate:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 旁观传送洪泛：静默丢弃
			}
			if target, err := protocol.ParseSpectate(packet); err == nil {
				s.handleSpectate(target)
			}
		case protocol.PlayServerboundPacketIDSelectTrade:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 交易选择洪泛：静默丢弃
			}
			if index, err := protocol.ParseSelectTrade(packet); err == nil {
				s.server.handleSelectTrade(s, index)
			}
		case protocol.PlayServerboundPacketIDContainerClick:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 交互洪泛（窗口点击）
			}
			click, err := protocol.ParseContainerClick(packet)
			if err != nil {
				slog.Debug("malformed container click", "name", s.name, "error", err)
				continue
			}
			s.server.handleContainerClick(s, click)
		case protocol.PlayServerboundPacketIDRenameItem:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 铁砧重命名洪泛
			}
			// 铁砧重命名输入。
			if name, err := protocol.ParseRenameItem(packet); err == nil {
				s.server.handleRenameItem(s, name)
			}
		case protocol.PlayServerboundPacketIDContainerButtonClick:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 容器按钮洪泛
			}
			// 容器按钮（切石机选择配方等）。
			windowID, buttonID, err := protocol.ParseContainerButtonClick(packet)
			if err != nil || windowID != s.windowID {
				continue
			}
			s.stateMu.Lock()
			hasStonecutter := s.stonecutter != nil
			hasEnchanting := s.enchanting != nil
			hasLoom := s.loom != nil
			hasLectern := s.lectern != nil
			s.stateMu.Unlock()
			if hasStonecutter {
				s.server.handleStonecutterButton(s, buttonID)
			}
			if hasEnchanting {
				s.server.handleEnchantingButton(s, buttonID)
			}
			if hasLoom {
				s.server.handleLoomButton(s, buttonID)
			}
			if hasLectern {
				s.server.handleLecternButton(s, buttonID)
			}
		case protocol.PlayServerboundPacketIDSetBeacon:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 信标设置洪泛
			}
			primary, hasPrimary, secondary, hasSecondary, err := protocol.ParseSetBeaconEffect(packet)
			if err != nil {
				continue
			}
			s.server.handleSetBeaconEffect(s, primary, hasPrimary, secondary, hasSecondary)
		case protocol.PlayServerboundPacketIDPlaceRecipe:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 配方摆放洪泛
			}
			windowID, displayID, makeAll, err := protocol.ParsePlaceRecipe(packet)
			if err != nil {
				continue
			}
			s.server.handlePlaceRecipe(s, windowID, displayID, makeAll)
		case protocol.PlayServerboundPacketIDPlayerAbilities:
			// 原版把手势飞行切换限制在 mayfly 模式：
			// abilities.flying = packet.isFlying() && abilities.mayfly。
			if flying, err := protocol.ParsePlayerAbilities(packet); err == nil {
				s.handlePlayerAbilities(flying)
			}
		case protocol.PlayServerboundPacketIDRecipeBookChangeSettings:
			// 配方书开关/过滤设置：客户端 UI 偏好，服务端仅记录。
			if bookID, open, filtering, err := protocol.ParseRecipeBookChangeSettings(packet); err == nil {
				s.setRecipeBookSettings(bookID, open, filtering)
			}
		case protocol.PlayServerboundPacketIDRecipeBookSeenRecipe:
			// 查看记录（原版用于取消高亮）；本实现统一不高亮，忽略。
			_ = packet
		case protocol.PlayServerboundPacketIDContainerClose:
			windowID, err := protocol.ParseContainerClose(packet)
			if err != nil || windowID != s.windowID {
				continue
			}
			if s.connContainer() != nil {
				s.server.closeContainer(s, false)
			}
			s.stateMu.Lock()
			hasOpenCraft := s.openCraft != nil
			hasStonecutter := s.stonecutter != nil
			hasSmithing := s.smithing != nil
			hasAnvil := s.anvil != nil
			hasLoom := s.loom != nil
			hasCartography := s.cartography != nil
			hasLectern := s.lectern != nil
			hasGrindstone := s.grindstone != nil
			hasEnchanting := s.enchanting != nil
			hasOpenEnder := s.openEnder
			s.stateMu.Unlock()
			if hasOpenCraft {
				s.server.closeCrafting(s, false)
			}
			if hasStonecutter {
				s.server.closeStonecutter(s, false)
			}
			if hasSmithing {
				s.server.closeSmithing(s, false)
			}
			if hasAnvil {
				s.server.closeAnvil(s, false)
			}
			if hasLoom {
				s.server.closeLoom(s, false)
			}
			if hasCartography {
				s.server.closeCartography(s, false)
			}
			if hasLectern {
				s.server.closeLectern(s, false)
			}
			if hasGrindstone {
				s.server.closeGrindstone(s, false)
			}
			if hasEnchanting {
				s.server.closeEnchanting(s, false)
			}
			if hasOpenEnder {
				s.server.closeEnderChest(s, false)
			}
		case protocol.PlayServerboundPacketIDPlayerInput:
			if s.dead.Load() {
				continue
			}
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 输入包洪泛：静默丢弃
			}
			if flags, err := protocol.ParsePlayerInput(packet); err == nil {
				s.sneaking = flags&protocol.PlayerInputShift != 0
				s.vehicleInput.Store(uint32(flags))
				if flags&protocol.PlayerInputJump != 0 {
					s.startFallFlying()
				}
				s.setSprinting(flags&protocol.PlayerInputSprint != 0)
				s.noteJumpInput(flags&protocol.PlayerInputJump != 0)
				if s.sneaking && s.mountedVehicle.Load() != 0 {
					s.server.dismountVehicle(s)
				}
				// 潜行/疾跑/滑翔都由 Player Input 立即改变：同步姿态与共享
				// flags，不等下一次移动包（站定潜行的玩家也要切换姿态）。
				s.server.syncPlayerInputMetadata(s)
			}
		case playServerboundPacketIDPlayerCommand:
			if s.dead.Load() {
				continue
			}
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 玩家动作命令洪泛：静默丢弃
			}
			if entityID, action, data, err := parseServerboundPlayerCommand(packet); err == nil {
				s.handlePlayerCommandPacket(entityID, action, data)
			}
		case protocol.PlayServerboundPacketIDMoveVehicle:
			if s.dead.Load() {
				continue
			}
			if !s.moveBudget.allow(time.Now(), moveRate, moveBurst) {
				continue // 载具移动洪泛：与玩家移动共用限流桶
			}
			if move, err := protocol.ParseMoveVehicle(packet); err == nil {
				s.server.handleMoveVehicle(s, move)
			}
		case protocol.PlayServerboundPacketIDPaddleBoat:
			if s.dead.Load() {
				continue
			}
			if !s.moveBudget.allow(time.Now(), moveRate, moveBurst) {
				continue // 划桨包洪泛
			}
			if left, right, err := protocol.ParsePaddleBoat(packet); err == nil {
				s.server.handlePaddleBoat(s, left, right)
			}
		case protocol.PlayServerboundPacketIDPingRequest:
			if !s.pingBudget.allow(time.Now(), pingRate, pingBurst) {
				continue // Ping 洪泛：独立限流桶避免影响正常交互与延迟探测
			}
			// 原版 ServerCommonPacketListenerImpl.handlePingRequest：
			// 把 int64 原样放进 Pong Response 回送。
			if value, err := protocol.ParsePingRequest(packet); err == nil {
				s.handlePingRequest(value)
			}
		case protocol.PlayServerboundPacketIDUseItem:
			// 使用物品（进食/弓/盾牌）：按 hand 选择主手或副手槽位。
			use, err := protocol.ParseUseItem(packet)
			if err != nil {
				continue
			}
			if s.dead.Load() {
				s.markBlockChangedAck(use.Sequence)
				continue
			}
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				s.markBlockChangedAck(use.Sequence)
				continue // 物品使用洪泛：确认预测序号后丢弃
			}
			s.server.handleUseItemRotation(s, use.Hand, use.Yaw, use.Pitch)
			s.markBlockChangedAck(use.Sequence)
		case protocol.PlayServerboundPacketIDCustomClickAction:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue
			}
			if act, err := protocol.ParseCustomClickAction(packet); err == nil {
				s.server.handleCustomClickAction(s, act)
			}
		case playServerboundPacketIDEditBook:
			// 书与笔编辑/签名（原版书页编辑界面在客户端，服务端只接收结果）。
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 交互洪泛（编辑/签名）
			}
			s.server.handleEditBookPacket(s, packet)
		case protocol.PlayServerboundPacketIDCookieResponse:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 交互洪泛（cookie 响应）
			}
			s.handleCookieResponse(packet)
		case protocol.PlayServerboundPacketIDCustomPayload:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 插件消息洪泛：静默丢弃
			}
			// 客户端品牌（minecraft:brand）与插件消息。原版服务端监听器
			// 对 Custom Payload 是空处理；这里解析通道并保存 brand，其余通道丢弃。
			s.handleCustomPayload(packet)
		case protocol.PlayServerboundPacketIDClientInformation:
			if !s.clientInfoBudget.allow(time.Now(), clientInfoRate, clientInfoBurst) {
				continue // 视距/客户端信息洪泛：防止反复触发区块重同步风暴
			}
			if info, err := protocol.ParseClientInformation(packet); err == nil {
				oldDistance := s.viewDistance()
				oldInfo := s.setClientInfo(info)
				// 皮肤层掩码变化时同步给同维度附近玩家（Entity Metadata 索引 16）。
				if oldInfo.SkinParts != info.SkinParts {
					x, _, z, _, _ := s.playerPosition()
					s.server.writeToNearbyPlayers(
						protocol.EncodeEntityMetadataSkinParts(s.entityID, info.SkinParts), s.dimensionID(), x, z, s)
				}
				// 进入世界后重新下发区块缓存半径/模拟距离：gmcs 的区块跟踪半径
				// 是 clamp(客户端视距, 2, 服务端视距)，与登录包里的服务端视距
				// 可能不同，需要让客户端缓存与此后的区块窗口保持一致。
				if s.isJoined() {
					s.sendClientDistances()
				}
				// view_distance 变化：原版 ChunkMap 在下一 tick 按
				// clamp(requestedViewDistance, 2, serverViewDistance) 重算
				// 玩家区块跟踪范围。这里立即用当前中心重排区块队列，缩小视距
				// 时同时 Forget 掉旧范围外的区块。
				if s.isJoined() && s.viewDistance() != oldDistance {
					center := s.chunkCenter()
					if err := s.syncChunks(center.X, center.Z); err != nil {
						slog.Debug("chunk view distance resync failed", "name", s.name, "error", err)
						_ = s.conn.Close()
						return
					}
				}
			}
		// F40：接入 F39 已解析的 10 个 Play serverbound 包。gmcs 缺少原版
		// 依赖的包由对应 handler 显式解析后丢弃，不再落回 default。
		case protocol.PlayServerboundPacketIDQueryBlockNBT:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue
			}
			s.handleQueryBlockNBT(packet)
		case protocol.PlayServerboundPacketIDSetDifficulty:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue
			}
			if difficulty, err := protocol.ParseSetDifficulty(packet); err == nil {
				s.handleSetDifficulty(difficulty)
			}
		case protocol.PlayServerboundPacketIDConfigurationAcknowledged:
			s.handleConfigurationAcknowledged(packet)
		case protocol.PlayServerboundPacketIDSetSlotState:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue
			}
			if slotID, windowID, active, err := protocol.ParseSetSlotState(packet); err == nil {
				s.handleSetSlotState(slotID, windowID, active)
			}
		case protocol.PlayServerboundPacketIDQueryEntityNBT:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue
			}
			s.handleQueryEntityNBT(packet)
		case protocol.PlayServerboundPacketIDLockDifficulty:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue
			}
			if locked, err := protocol.ParseLockDifficulty(packet); err == nil {
				s.handleLockDifficulty(locked)
			}
		case protocol.PlayServerboundPacketIDPickItemFromBlock:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 取物包洪泛
			}
			s.handlePickItemFromBlock(packet)
		case protocol.PlayServerboundPacketIDPickItemFromEntity:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue // 取物包洪泛
			}
			s.handlePickItemFromEntity(packet)
		case protocol.PlayServerboundPacketIDAdvancementTab:
			if !s.actionBudget.allow(time.Now(), actionRate, actionBurst) {
				continue
			}
			s.handleAdvancementTab(packet)
		default:
			// 未识别的数据包忽略；输入/快捷栏切换等已在上面显式处理。
		}
		// 进食/刷子/收纳袋长按取物进度按时间推进（每个数据包到达时检查；客户端
		// 每 tick 发送 Client Tick End，因此实际接近逐 tick 检查）。
		s.updateEating()
		s.updateBrushing()
		s.updateBundleUse()
		// 打开的窗口是否仍然有效（原版 stillValid 每 tick 检查）。
		// 实体容器（箱子船/箱子矿车/箱子驴等）没有方块，改查实体是否
		// 仍存在并在交互距离内；containerStillValid 只适用于方块容器。
		if s.hasAnyOpenWindow() {
			if container := s.connContainer(); container != nil && (container.mob != nil || container.vehicle != nil) {
				if !s.server.entityContainerStillValid(s, container) {
					s.server.closeContainer(s, true)
				}
			} else {
				s.validateOpenWindow()
			}
		}
		// 装备快照（活动栏/盔甲变化随 Set Equipment 广播给其他玩家）。
		s.refreshEquipmentSnapshot()
		// 本包产生的响应写入（tryWrite 等）合并在循环底一次性写出；
		// 跨会话广播（加入/离开、拾取、窗口同步等）也在这里统一收尾。
		s.flushWrites()
		s.server.drainPlayerWrites()
	}
}

// hasAnyOpenWindow checks whether the session has any open container or crafting
// window under a single stateMu lock (fast path when no window is open).
func (s *session) hasAnyOpenWindow() bool {
	if s.connContainer() != nil {
		return true
	}
	s.stateMu.Lock()
	open := s.openCraft != nil ||
		s.stonecutter != nil ||
		s.smithing != nil ||
		s.anvil != nil ||
		s.grindstone != nil ||
		s.enchanting != nil ||
		s.loom != nil ||
		s.cartography != nil ||
		s.lectern != nil ||
		s.openEnder
	s.stateMu.Unlock()
	return open
}

// getOpenCraft 返回打开的工作台合成状态（线程安全）。
func (s *session) getOpenCraft() *craftingState {
	s.stateMu.Lock()
	state := s.openCraft
	s.stateMu.Unlock()
	return state
}

// setOpenCraft 设置打开的工作台合成状态（线程安全）。
func (s *session) setOpenCraft(state *craftingState) {
	s.stateMu.Lock()
	s.openCraft = state
	s.stateMu.Unlock()
}

// getStonecutter 返回打开的切石机状态（线程安全）。
func (s *session) getStonecutter() *stonecutterState {
	s.stateMu.Lock()
	state := s.stonecutter
	s.stateMu.Unlock()
	return state
}

// setStonecutter 设置打开的切石机状态（线程安全）。
func (s *session) setStonecutter(state *stonecutterState) {
	s.stateMu.Lock()
	s.stonecutter = state
	s.stateMu.Unlock()
}

// getSmithing 返回打开的锻造台状态（线程安全）。
func (s *session) getSmithing() *smithingState {
	s.stateMu.Lock()
	state := s.smithing
	s.stateMu.Unlock()
	return state
}

// setSmithing 设置打开的锻造台状态（线程安全）。
func (s *session) setSmithing(state *smithingState) {
	s.stateMu.Lock()
	s.smithing = state
	s.stateMu.Unlock()
}

// getAnvil 返回打开的铁砧状态（线程安全）。
func (s *session) getAnvil() *anvilState {
	s.stateMu.Lock()
	state := s.anvil
	s.stateMu.Unlock()
	return state
}

// setAnvil 设置打开的铁砧状态（线程安全）。
func (s *session) setAnvil(state *anvilState) {
	s.stateMu.Lock()
	s.anvil = state
	s.stateMu.Unlock()
}

// getGrindstone 返回打开的砂轮机状态（线程安全）。
func (s *session) getGrindstone() *grindstoneState {
	s.stateMu.Lock()
	state := s.grindstone
	s.stateMu.Unlock()
	return state
}

// setGrindstone 设置打开的砂轮机状态（线程安全）。
func (s *session) setGrindstone(state *grindstoneState) {
	s.stateMu.Lock()
	s.grindstone = state
	s.stateMu.Unlock()
}

// getEnchanting 返回打开的附魔台状态（线程安全）。
func (s *session) getEnchanting() *enchantingState {
	s.stateMu.Lock()
	state := s.enchanting
	s.stateMu.Unlock()
	return state
}

// getLoom 返回打开的织布机状态（线程安全）。
func (s *session) getLoom() *loomState {
	s.stateMu.Lock()
	state := s.loom
	s.stateMu.Unlock()
	return state
}

// setLoom 设置打开的织布机状态（线程安全）。
func (s *session) setLoom(state *loomState) {
	s.stateMu.Lock()
	s.loom = state
	s.stateMu.Unlock()
}

// getCartography 返回打开的制图台状态（线程安全）。
func (s *session) getCartography() *cartographyState {
	s.stateMu.Lock()
	state := s.cartography
	s.stateMu.Unlock()
	return state
}

// setCartography 设置打开的制图台状态（线程安全）。
func (s *session) setCartography(state *cartographyState) {
	s.stateMu.Lock()
	s.cartography = state
	s.stateMu.Unlock()
}

// getLectern 返回打开的讲台状态（线程安全）。
func (s *session) getLectern() *lecternState {
	s.stateMu.Lock()
	state := s.lectern
	s.stateMu.Unlock()
	return state
}

// setLectern 设置打开的讲台状态（线程安全）。
func (s *session) setLectern(state *lecternState) {
	s.stateMu.Lock()
	s.lectern = state
	s.stateMu.Unlock()
}

// setEnchanting 设置打开的附魔台状态（线程安全）。
func (s *session) setEnchanting(state *enchantingState) {
	s.stateMu.Lock()
	s.enchanting = state
	s.stateMu.Unlock()
}

// getEnchantmentSeed 返回玩家的附魔种子（线程安全）。
func (s *session) getEnchantmentSeed() int32 {
	s.stateMu.Lock()
	seed := s.enchantmentSeed
	s.stateMu.Unlock()
	return seed
}

// setEnchantmentSeed 设置玩家的附魔种子（线程安全）。
func (s *session) setEnchantmentSeed(seed int32) {
	s.stateMu.Lock()
	s.enchantmentSeed = seed
	s.stateMu.Unlock()
}

// setRecipeBookSettings 记录客户端的配方书开关/过滤状态（仅诊断用途）。
// bookID：0 合成、1 熔炉、2 高炉、3 烟熏炉（与原版枚举一致）。
func (s *session) setRecipeBookSettings(bookID int32, open, filtering bool) {
	if bookID < 0 || bookID >= 4 {
		return
	}
	s.stateMu.Lock()
	s.recipeBookOpen[bookID] = open
	s.recipeBookFiltering[bookID] = filtering
	s.stateMu.Unlock()
}

// invCraftState 返回窗口 0 的 2×2 合成状态；不存在时按需创建（线程安全）。
func (s *session) invCraftState() *craftingState {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.invCraft == nil {
		s.invCraft = newCraftingState(2)
	}
	return s.invCraft
}

// peekInvCraft 返回窗口 0 的 2×2 合成状态（可能为 nil，不创建）。
func (s *session) peekInvCraft() *craftingState {
	s.stateMu.Lock()
	state := s.invCraft
	s.stateMu.Unlock()
	return state
}

// clearInvCraft 取出并清空窗口 0 的合成状态（线程安全）。
func (s *session) clearInvCraft() *craftingState {
	s.stateMu.Lock()
	state := s.invCraft
	s.invCraft = nil
	s.stateMu.Unlock()
	return state
}

// getOpenEnder 返回末影箱窗口是否打开（线程安全）。
func (s *session) getOpenEnder() bool {
	s.stateMu.Lock()
	open := s.openEnder
	s.stateMu.Unlock()
	return open
}

// setOpenEnder 设置末影箱窗口是否打开（线程安全）。
func (s *session) setOpenEnder(open bool) {
	s.stateMu.Lock()
	s.openEnder = open
	s.stateMu.Unlock()
}

// getCursor 返回鼠标光标持有的物品（线程安全）。
func (s *session) getCursor() item.Stack {
	s.stateMu.Lock()
	cursor := s.cursor
	s.stateMu.Unlock()
	return cursor
}

// setCursor 设置鼠标光标持有的物品（线程安全）。
func (s *session) setCursor(cursor item.Stack) {
	s.stateMu.Lock()
	s.cursor = cursor
	s.stateMu.Unlock()
}

// clearCursor 清空光标并把结果同步给客户端
func (s *session) clearCursor() {
	if s.getCursor().IsEmpty() {
		return
	}
	s.setCursor(item.Empty())
	s.tryWrite(protocol.EncodeSetCursorItem(item.Empty().AppendSlot(nil)))
}

// setClientInfo 更新客户端信息并返回旧值（线程安全：
// 皮肤掩码与主手会被其他会话的生成/广播路径读取）。
// 主手变化时广播 HumanoidArm 元数据；配置阶段尚未进入世界，
// broadcastMainHand 会跳过（初始值由进入世界的数据包下发），
// 只有已进入世界的变更才产生广播，且相同值不重复发送。
func (s *session) setClientInfo(info protocol.ClientInformation) protocol.ClientInformation {
	s.stateMu.Lock()
	old := s.clientInfo
	s.clientInfo = info
	s.clientViewDistanceSet = true
	s.stateMu.Unlock()
	if oldArm, newArm := playerMainHandArm(old), playerMainHandArm(info); oldArm != newArm {
		s.broadcastMainHand(newArm)
	}
	return old
}

// sendClientDistances 向客户端重新下发区块缓存半径与模拟距离。
// gmcs 没有独立的模拟距离配置，沿用服务端视距（与原版 Login 包一致）；
// 区块缓存半径取当前会话的有效视距（客户端上报值被服务端视距钳制后的值）。
func (s *session) sendClientDistances() {
	s.tryWrite(protocol.EncodeSetChunkCacheRadius(int32(s.viewDistance())))
	s.tryWrite(protocol.EncodeSetSimulationDistance(int32(s.server.config.ViewDistance)))
}

// chunkViewDistance 返回区块发送使用的有效视距。
//
// 原版 ServerPlayer.updateOptions 保存 requestedViewDistance，ChunkMap.b(player)
// 使用 clamp(requestedViewDistance, 2, serverViewDistance) 作为玩家的区块跟踪
// 半径（Client Information 变化后由 ChunkMap 下一 tick 重算）。gmcs 的
// 测试/极简客户端可能从未发送 Client Information，此时沿用服务端视距；
// 服务端视距本身小于 2 的测试配置保持原值（原版 ChunkMap 在构造时把服务端
// 视距钳到 2..32，gmcs 没有这层常量）。
func (s *session) chunkViewDistance() int {
	if s == nil || s.server == nil {
		return 0
	}
	s.stateMu.Lock()
	reported := int(s.clientInfo.ViewDistance)
	reportedSet := s.clientViewDistanceSet
	s.stateMu.Unlock()
	// 直接构造 clientInfo 的测试/嵌入方没有经过 setClientInfo；非零视距
	// 视为已上报（真实客户端的 view_distance 最小为 2，0 只会是未初始化）。
	if !reportedSet && reported != 0 {
		reportedSet = true
	}
	serverViewDistance := s.server.config.ViewDistance
	if !reportedSet || serverViewDistance < 2 {
		return serverViewDistance
	}
	return min(serverViewDistance, max(2, reported))
}

// setPlayerMovementFlags 记录移动状态包上报的 flags 位（原版
// ServerboundMovePlayerPacket.MovementFlags → Entity.setOnGroundWithMovement）。
// onGround 与位置包共用同一字段；horizontalCollision 只保存供查询。
func (s *session) setPlayerMovementFlags(onGround, horizontalCollision bool) {
	s.stateMu.Lock()
	s.onGround = onGround
	s.horizontalCollision = horizontalCollision
	s.stateMu.Unlock()
}

// playerHorizontalCollision 返回最近一次移动 flags 的水平碰撞位。
func (s *session) playerHorizontalCollision() bool {
	s.stateMu.Lock()
	collision := s.horizontalCollision
	s.stateMu.Unlock()
	return collision
}

// handlePlayerAbilities 结算 Serverbound Player Abilities（0x27）的飞行切换。
// 原版 ServerGamePacketListenerImpl.handlePlayerAbilities：
//
//	player.getAbilities().flying = packet.isFlying() && player.getAbilities().mayfly;
//
// mayfly 只由创造/旁观模式提供；生存/冒险收到该包不改变状态。
func (s *session) handlePlayerAbilities(flying bool) {
	mode := s.gameModeID()
	mayfly := mode == uint8(config.GameModeCreative) || mode == uint8(config.GameModeSpectator)
	s.flying.Store(flying && mayfly)
}

// Serverbound Player Command（0x29）的动作序号（1.21.11
// ServerboundPlayerCommandPacket.Action 枚举）：0 STOP_SLEEPING、
// 1 START_SPRINTING、2 STOP_SPRINTING、3 START_RIDING_JUMP、
// 4 STOP_RIDING_JUMP、5 OPEN_INVENTORY、6 START_FALL_FLYING。
const (
	playerCommandActionStartSprinting  = 1
	playerCommandActionStopSprinting   = 2
	playerCommandActionStartFallFlying = 6
)

// handlePlayerCommandPacket 分发 Player Command 动作。疾跑与鞘翅起跳在
// Player Input 路径也有等价输入，这里按原版 ServerGamePacketListenerImpl
// .handlePlayerCommand 的语义落地相同状态；骑乘跳跃继续交给
// server.handlePlayerCommand（骆驼/马跳跃），其余动作保持忽略。
func (s *session) handlePlayerCommandPacket(entityID, action, data int32) {
	switch action {
	case playerCommandActionStartSprinting:
		s.setSprinting(true)
	case playerCommandActionStopSprinting:
		s.setSprinting(false)
	case playerCommandActionStartFallFlying:
		s.startFallFlying()
	default:
		s.server.handlePlayerCommand(s, entityID, action, data)
	}
}

// startFallFlying 处理 START_FALL_FLYING：原版 Player.tryStartFallFlying
// 要求不在地面、未在滑翔、未在飞行、不是乘客且胸甲为鞘翅；成功后进入滑翔
// 并刷新姿态。
func (s *session) startFallFlying() {
	if s.dead.Load() || !s.airborne.Load() || s.elytraGliding.Load() || s.flying.Load() ||
		s.mountedVehicle.Load() != 0 || !s.wearingElytra() {
		return
	}
	s.elytraGliding.Store(true)
	s.server.refreshPlayerPose(s)
}

// handleCustomPayload 解析 Custom Payload（配置 0x02 / Play 0x15）。
// 原版 1.21.11 服务端监听器的 handleCustomPayload 是空实现（品牌也不保存）；
// gmcs 额外记录 minecraft:brand 供观察/测试，其余通道丢弃（不转发、不报错），
// 不参与任何玩法判定。
func (s *session) handleCustomPayload(packet []byte) {
	payload, err := protocol.ParseCustomPayload(packet)
	if err != nil {
		return
	}
	if payload.Channel != "minecraft:brand" && payload.Channel != "brand" {
		return
	}
	brand, err := protocol.ParseClientBrand(payload.Data)
	if err != nil {
		return
	}
	s.setClientBrand(brand)
}

// setClientBrand 保存客户端品牌（stateMu 保护，配置/Play 读循环都会写入）。
func (s *session) setClientBrand(brand string) {
	s.stateMu.Lock()
	s.clientBrand = brand
	s.stateMu.Unlock()
}

// clientBrandName 返回客户端上报的品牌名（stateMu 保护；空表示尚未上报）。
func (s *session) clientBrandName() string {
	s.stateMu.Lock()
	brand := s.clientBrand
	s.stateMu.Unlock()
	return brand
}

// applyChatAckOffset 应用 Chat Ack（0x05）的确认偏移。
// 原版 ServerGamePacketListenerImpl.handleChatAck 调用
// LastSeenMessagesValidator.applyOffset；偏移非法时记录
// multiplayer.disconnect.chat_validation_failed 并断开连接。
func (s *session) applyChatAckOffset(offset int32) error {
	s.chatMu.Lock()
	defer s.chatMu.Unlock()
	if s.chatLastSeen == nil {
		s.chatLastSeen = newChatLastSeenValidator(protocol.ChatLastSeenWindow)
	}
	return s.chatLastSeen.applyOffset(offset)
}

// applySignedChatCommandLastSeen 应用带签名命令携带的 LastSeenMessages.Update。
// 原版 ServerGamePacketListenerImpl.handleChatCommand 先调用 applyLastSeenMessages，
// 校验失败即断开（chat_validation_failed），成功后才执行命令。gmcs 复用聊天
// 消息的确认窗口校验器，随后由 verifySignedChatCommand 校验命令参数签名。
func (s *session) applySignedChatCommandLastSeen(command protocol.SignedChatCommand) error {
	_, err := s.applySignedChatCommandLastSeenEntries(command)
	return err
}

func (s *session) applySignedChatCommandLastSeenEntries(command protocol.SignedChatCommand) ([][]byte, error) {
	update := protocol.SignedChatMessage{
		Offset:       command.LastSeenOffset,
		Acknowledged: command.LastSeenAcknowledged,
		Checksum:     command.LastSeenChecksum,
	}
	return s.applyChatLastSeenUpdate(update)
}

// spectateTarget 是 Spectate 解析出的目标实体位置与实体 ID。
type spectateTarget struct {
	entityID int32
	dim      world.Dimension
	x        float64
	y        float64
	z        float64
	yaw      float32
	pitch    float32
}

// findSpectateTarget 按 UUID 在在线玩家、生物与载具中查找 Spectate 目标。
// 原版 ServerGamePacketListenerImpl.handleTeleportToEntityPacket 遍历全部维度并
// 调用 ServerLevel.getEntity(UUID)；这里覆盖客户端旁观菜单实际会发送的
// 实体类别（玩家/生物/载具），其他实体（掉落物、箭矢、展示实体等）不解析。
func (s *Server) findSpectateTarget(uuid [16]byte) (spectateTarget, bool) {
	if player := s.playerByUUID(uuid); player != nil && player.isJoined() {
		x, y, z, yaw, pitch := player.playerPosition()
		return spectateTarget{entityID: player.entityID, dim: player.dimensionID(), x: x, y: y, z: z, yaw: yaw, pitch: pitch}, true
	}
	s.entityMu.Lock()
	defer s.entityMu.Unlock()
	for _, m := range s.mobs {
		if m.UUID == uuid {
			return spectateTarget{entityID: m.ID, dim: m.Dim, x: m.X, y: m.Y, z: m.Z, yaw: m.Yaw, pitch: m.Pitch}, true
		}
	}
	for _, v := range s.vehicles {
		if v.UUID == uuid {
			return spectateTarget{entityID: v.ID, dim: v.Dim, x: v.X, y: v.Y, z: v.Z, yaw: v.Yaw, pitch: v.Pitch}, true
		}
	}
	return spectateTarget{}, false
}

// handleSpectate 处理 Spectate（原版 ServerboundTeleportToEntityPacket，0x3D）。
// 原版只有旁观模式玩家可以执行；目标不存在时静默忽略。gmcs 复用普通传送
// 路径（跨维度时发送 Respawn 并重建区块），传送成功后按原版
// ServerPlayer.setCamera 发送 Set Camera，让客户端视角跟随目标。
func (s *session) handleSpectate(uuid [16]byte) {
	if s.gameModeID() != uint8(config.GameModeSpectator) {
		return
	}
	target, ok := s.server.findSpectateTarget(uuid)
	if !ok {
		return
	}
	if err := s.teleportTo(target.dim, target.x, target.y, target.z, target.yaw, target.pitch); err != nil {
		slog.Debug("spectate teleport failed", "name", s.name, "error", err)
		if s.conn != nil {
			_ = s.conn.Close()
		}
		return
	}
	s.setCameraEntity(target.entityID)
}

// setCameraEntity 记录并同步客户端视角跟随的实体（原版
// ServerPlayer.setCamera）；传自身实体 ID 表示恢复第一人称。
func (s *session) setCameraEntity(entityID int32) {
	if s.cameraID.Swap(entityID) == entityID {
		return
	}
	s.tryWrite(protocol.EncodeSetCamera(entityID))
}

// resetCamera 在离开旁观模式时把客户端视角切回自身。
func (s *session) resetCamera() {
	if s.cameraID.Swap(0) == 0 {
		return
	}
	s.tryWrite(protocol.EncodeSetCamera(s.entityID))
}

// handlePingRequest 回应 Ping Request：原版把 int64 原样写入
// Clientbound Pong Response，客户端据此计算延迟。
func (s *session) handlePingRequest(value int64) {
	s.tryWrite(protocol.EncodePongResponse(value))
}

// sendPingProbe 发送一个 Play Ping（0x3B），等待客户端以 Pong（0x2C）回应。
// 上一轮尚未回应时跳过，避免无响应客户端堆积待匹配 ID；真正的断线超时
// 仍由 Keep Alive 负责。
func (s *session) sendPingProbe() {
	id := int32(time.Now().UnixMilli())
	if id == 0 {
		id = 1
	}
	s.pingMu.Lock()
	if s.pendingPing != 0 {
		s.pingMu.Unlock()
		return
	}
	s.pendingPing = id
	s.pingSentAt = time.Now()
	s.pingMu.Unlock()
	if err := s.writePacket(protocol.EncodePing(id)); err != nil {
		_ = s.conn.Close()
	}
}

// handlePingResponse 结算 Pong（0x2C）并记录 Ping/Pong 往返时延；与待回应
// ID 不匹配的 Pong 静默忽略（原版 Play Pong 没有额外玩法副作用）。
func (s *session) handlePingResponse(id int32) {
	s.pingMu.Lock()
	if s.pendingPing == 0 || s.pendingPing != id {
		s.pingMu.Unlock()
		return
	}
	s.pendingPing = 0
	sent := s.pingSentAt
	s.pingMu.Unlock()
	s.latencyMillis.Store(time.Since(sent).Milliseconds())
}

// handleSelectBundleItemPacket 结算 Bundle Item Selected（0x02）。
// 原版 AbstractContainerMenu.setSelectedBundleItemIndex 会按窗口槽位直接更新
// 物品的 bundle_contents selectedItem；gmcs 的选中状态按物品栏槽位保存，
// 因此先把窗口槽位映射到物品栏槽位。
func (s *session) handleSelectBundleItemPacket(windowSlot, index int32) {
	slot, ok := s.bundleSelectionInventorySlot(windowSlot)
	if !ok || s.server == nil {
		return
	}
	stack := s.inventory.Get(slot)
	if !stack.IsBundle() {
		return
	}
	items, valid := stack.BundleContents()
	if !valid {
		return
	}
	// 原版 BundleContents.Mutable.toggleSelectedItem：与当前下标相同或
	// 越界时把选中项置为 -1（gmcs 用清除 map 条目表示“无选择”）。
	s.useMu.Lock()
	current, selected := s.bundleSelection[slot]
	s.useMu.Unlock()
	if index < 0 || int(index) >= len(items) || (selected && current == int(index)) {
		s.clearBundleSelection(slot)
		return
	}
	s.server.handleSelectBundleItem(s, slot, int(index))
}

// bundleSelectionInventorySlot 把 Bundle Item Selected 的窗口槽位映射到
// 物品栏槽位。原版选中状态存在物品组件里，对任何菜单槽都有效；gmcs 只对
// 物品栏槽位维护 side table，因此：
//   - 无容器窗口（窗口 0）：按原版 InventoryMenu 布局映射；
//   - 普通容器窗口：容器自身槽位没有物品栏槽位，返回 false；
//     玩家背包/快捷栏槽位按 containerPlayerInvSlot 映射；
//   - 铁砧/工作台/末影箱/锻造台/切石机/砂轮机/附魔台/织布机/制图台等专用窗口：
//     按各自菜单的玩家背包起始偏移映射到物品栏槽位（讲台无玩家背包槽，返回 false）。
func (s *session) bundleSelectionInventorySlot(windowSlot int32) (int, bool) {
	if windowSlot < 0 {
		return 0, false
	}
	slot := int(windowSlot)
	if container := s.connContainer(); container != nil {
		offset := slot - len(container.slots)
		if offset < 0 || offset >= 36 {
			return 0, false
		}
		return containerPlayerInvSlot(offset), true
	}
	// windowID 在关闭窗口后不会归零（只在新开窗口时递增），因此不能用
	// windowID 判断“当前是否窗口 0”；改为按打开的专用窗口类型映射。
	s.stateMu.Lock()
	openCraft := s.openCraft
	openEnder := s.openEnder
	hasStonecutter := s.stonecutter != nil
	hasSmithing := s.smithing != nil
	hasAnvil := s.anvil != nil
	hasGrindstone := s.grindstone != nil
	hasEnchanting := s.enchanting != nil
	hasLoom := s.loom != nil
	hasCartography := s.cartography != nil
	hasLectern := s.lectern != nil
	s.stateMu.Unlock()
	switch {
	case openCraft != nil:
		return craftSlotBacking{player: s, state: openCraft}.invSlot(slot)
	case openEnder:
		return enderSlotBacking{player: s}.invSlot(slot)
	case hasStonecutter:
		return specializedMenuPlayerInvSlot(slot, 2)
	case hasSmithing:
		return specializedMenuPlayerInvSlot(slot, 4)
	case hasAnvil:
		return specializedMenuPlayerInvSlot(slot, 3)
	case hasGrindstone:
		return specializedMenuPlayerInvSlot(slot, 3)
	case hasEnchanting:
		return specializedMenuPlayerInvSlot(slot, 2)
	case hasLoom:
		return specializedMenuPlayerInvSlot(slot, loomResultSlot+1)
	case hasCartography:
		return specializedMenuPlayerInvSlot(slot, cartographyResultSlot+1)
	case hasLectern:
		// 讲台菜单只有 1 个书槽，不含玩家物品栏。
		return 0, false
	}
	return playerInvForMenuSlot(slot)
}

// specializedMenuPlayerInvSlot 把带 36 格玩家物品栏的专用菜单槽位映射到玩家槽位。
func specializedMenuPlayerInvSlot(windowSlot, playerStart int) (int, bool) {
	offset := windowSlot - playerStart
	if offset < 0 || offset >= 36 {
		return 0, false
	}
	return containerPlayerInvSlot(offset), true
}

// skinParts 返回客户端上报的皮肤层显示掩码（线程安全）。
func (s *session) skinParts() uint8 {
	s.stateMu.Lock()
	parts := s.clientInfo.SkinParts
	s.stateMu.Unlock()
	return parts
}

// validPlayerY 拒绝世界范围之外的坐标（简单的服务端校验）。
func validPlayerY(y float64) bool {
	return y >= world.WorldMinY-16 && y <= world.WorldMinY+world.WorldHeight+16
}

var r1605ValidUsernameChar = func() (tbl [256]bool) {
	for c := byte('a'); c <= 'z'; c++ {
		tbl[c] = true
	}
	for c := byte('A'); c <= 'Z'; c++ {
		tbl[c] = true
	}
	for c := byte('0'); c <= '9'; c++ {
		tbl[c] = true
	}
	tbl['_'] = true
	return tbl
}()

// validUsername 校验离线模式玩家名：1-16 个字符，只允许字母、数字与下划线
// （与 1.21.11 服务端的用户名限制一致）。
func validUsername(name string) bool {
	if len(name) == 0 || len(name) > 16 {
		return false
	}
	for i := 0; i < len(name); i++ {
		if !r1605ValidUsernameChar[name[i]] {
			return false
		}
	}
	return true
}

// containsCorePack 检查客户端上报的 Known Packs 是否包含本服务器的原版数据包。
func containsCorePack(packs []protocol.KnownPack) bool {
	for _, pack := range packs {
		if pack.Namespace == corePack.Namespace && pack.ID == corePack.ID && pack.Version == corePack.Version {
			return true
		}
	}
	return false
}
