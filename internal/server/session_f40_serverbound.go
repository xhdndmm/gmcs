//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/config"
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
//   - Pong（0x2C）
//   - Advancement Tab（0x31）
//
// 处理原则：字段合法性由 internal/protocol 的 Parse* 负责；gmcs 尚缺原版
// 对应依赖的包（NBT Query Response、Crafter 菜单窗口、创造模式选取物品的
// 方块/实体→物品栈映射、Select Advancements Tab、运行时重配置）只做显式
// 解析后丢弃，不 panic、不断线、不伪造客户端状态。难度两个包按原版权限与
// 锁定语义落地，并广播 Change Difficulty。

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
// 原版只在服务端发送 Start Configuration 后等待该确认，并把连接切回配置
// 阶段；gmcs 不支持运行时重配置，也没有等待确认的状态，因此校验空负载后
// 显式丢弃（不断线）。真实客户端在没有收到 Start Configuration 时不会发送
// 该包。
func (s *session) handleConfigurationAcknowledged(packet []byte) {
	if err := protocol.ParseConfigurationAcknowledged(packet); err != nil {
		return
	}
}

// handleSetSlotState 处理 Set Slot State（0x13）。
// 原版 handleContainerSlotStateChanged：旁观者或窗口 ID 不匹配时忽略；匹配
// 后只有 CrafterMenu 会把 slotId/isSlotActive 写进 CrafterBlockEntity。
// gmcs 的合成器窗口尚未接入（见 crafting.go 的 crafterState 注释），没有
// 任何菜单消费该状态，因此这里保留原版的旁观/窗口校验后不改变权威状态。
func (s *session) handleSetSlotState(slotID, windowID int32, active bool) {
	if s.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if windowID != s.windowID {
		return
	}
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
// 原版 handlePickItemFromBlock 在创造模式中键选取时把方块克隆物品写进
// 物品栏（includeData 时复制方块实体数据组件），并同步选中槽位与物品栏。
// gmcs 没有方块状态→物品栈（含方块实体组件）的映射，无法在不猜测的情况
// 下复现选取结果，因此解析校验后显式丢弃；权威物品栏不变。
func (s *session) handlePickItemFromBlock(packet []byte) {
	if _, _, _, _, err := protocol.ParsePickItemFromBlock(packet); err != nil {
		return
	}
}

// handlePickItemFromEntity 处理 Pick Item From Entity（0x24）。
// 原版 handlePickItemFromEntity 按实体 3 格交互距离调用 getPickResult，
// 再把结果写进创造模式物品栏。gmcs 没有实体→选取物品（刷怪蛋/载具物品等）
// 的映射，因此解析校验后显式丢弃；权威物品栏不变。
func (s *session) handlePickItemFromEntity(packet []byte) {
	if _, _, err := protocol.ParsePickItemFromEntity(packet); err != nil {
		return
	}
}

// handlePlayPong 处理 Pong（0x2C）。
// 原版 ServerCommonPacketListenerImpl.handlePong 是空实现：该包只回应
// clientbound Ping（0x3B），服务端没有待匹配的请求状态。gmcs 目前不发送
// Play 阶段 Ping，因此解析校验后丢弃。
func (s *session) handlePlayPong(packet []byte) {
	if _, err := protocol.ParsePlayPong(packet); err != nil {
		return
	}
}

// handleAdvancementTab 处理 Advancement Tab（0x31，原版
// ServerboundSeenAdvancementsPacket）。原版 OPENED_TAB 会查进度树，并在
// 选中页签变化时回送 Select Advancements Tab；gmcs 没有该回包编码器，
// 进度更新也不按页签过滤，因此校验 action/Identifier 后丢弃。
func (s *session) handleAdvancementTab(packet []byte) {
	if _, _, err := protocol.ParseAdvancementTab(packet); err != nil {
		return
	}
}
