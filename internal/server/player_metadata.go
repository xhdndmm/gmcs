//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/protocol"

// HumanoidArm 的线上枚举值（0=左、1=右）。客户端 Client Information 的
// main_hand 与玩家实体元数据索引 15 使用同一个原版 HumanoidArm 枚举：
// 前者是 ServerboundClientInformationPacket.mainHand，后者是
// EntityDataSerializers.HUMANOID_ARM（类型 38）。索引、序列化器类型与
// 0=左、1=右 的线上映射见 internal/protocol/entity.go，并已由
// TestEncodeEntityMetadataHumanoidArm 校验。
const (
	humanoidArmLeft  int32 = 0
	humanoidArmRight int32 = 1
)

// playerMainHandArm 把 Client Information 的主手映射为玩家主手元数据值。
// 0/1 之外的值回退右手：原版玩家实体的默认主手是 HumanoidArm.RIGHT，
// 不应把非法枚举值透传给其他客户端。
func playerMainHandArm(info protocol.ClientInformation) int32 {
	if info.MainHand == humanoidArmLeft {
		return humanoidArmLeft
	}
	return humanoidArmRight
}

// mainHandArm 返回会话当前主手元数据值（线程安全，读取 clientInfo）。
func (s *session) mainHandArm() int32 {
	s.stateMu.Lock()
	arm := playerMainHandArm(s.clientInfo)
	s.stateMu.Unlock()
	return arm
}

// playerBaseMetadataPackets 编码玩家进入世界时下发给自身的基础元数据：
// 主手 HumanoidArm（索引 15、类型 38）、吸收生命值与分数。
func (s *session) playerBaseMetadataPackets() [][]byte {
	return [][]byte{
		protocol.EncodeEntityMetadataHumanoidArm(s.entityID, protocol.EntityMetadataPlayerMainHandIndex, s.mainHandArm()),
		protocol.EncodeEntityMetadataFloat(s.entityID, protocol.EntityMetadataPlayerAbsorptionIndex, s.absorptionStatus()),
		protocol.EncodeEntityMetadataVarInt(s.entityID, protocol.EntityMetadataPlayerScoreIndex, 0),
	}
}

// broadcastMainHand 把玩家主手元数据广播给同维度附近玩家。与皮肤层广播
// 一样不发给玩家自己：本地客户端已经知道自己的主手设置。arm 由调用方
// 传入，避免广播前再次读取时 Client Information 已变化导致包乱序。
func (s *session) broadcastMainHand(arm int32) {
	if s.server == nil || !s.isJoined() || !s.server.playerEntitiesEnabled {
		return
	}
	x, _, z, _, _ := s.playerPosition()
	s.server.writeToNearbyPlayers(
		protocol.EncodeEntityMetadataHumanoidArm(s.entityID, protocol.EntityMetadataPlayerMainHandIndex, arm),
		s.dimensionID(), x, z, s)
}
