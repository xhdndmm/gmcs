//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 实体元数据的索引与共享 flags 位定义集中在这里，取值依据 1.21.11
// Entity/LivingEntity/Avatar 的 SynchedEntityData 注册顺序：
//   - Entity 0–7：共享 flags 是索引 0（Byte）；
//   - LivingEntity 8–14：living flags 是索引 8（Byte），bit0/bit1 分别表示
//     主手/副手正在使用物品（原版 USING_ITEM_FLAG / OFFHAND_USING_ITEM_FLAG）；
//   - Avatar 索引 15 主手、16 皮肤层（见 internal/protocol/entity.go）。
//
// 共享 flags 的位来自原版 Entity.setSharedFlag 使用的常量：0x01 着火、
// 0x02 潜行、0x08 疾跑、0x20 隐身、0x40 发光。gmcs 只在状态变化时发送
// 完整掩码，避免旧的“只发着火位”包清掉客户端已有的潜行/疾跑/隐身位。
const (
	entityMetadataSharedFlagsIndex = protocol.EntityMetadataSharedFlagsIndex
	entityMetadataLivingFlagsIndex = protocol.EntityMetadataLivingFlagsIndex

	entitySharedFlagOnFire    byte = 0x01
	entitySharedFlagSneaking  byte = 0x02
	entitySharedFlagSprinting byte = 0x08
	entitySharedFlagInvisible byte = 0x20
	entitySharedFlagGlowing   byte = 0x40

	livingFlagUsingItemMainHand byte = 0x01
	livingFlagUsingItemOffhand  byte = 0x02
)

// playerSharedFlags 返回玩家 Entity.DATA_SHARED_FLAGS_ID 的当前完整掩码。
// 隐身位由原版 Invisibility 效果驱动（LivingEntity.onEffectUpdated 调用
// Entity.setInvisible），gmcs 在每次 Tick 同步时从效果状态重新推导，属于
// 行为等价的状态近似，而不是逐效果回调。
//
// 并发约定：sneaking 只由会话读循环写入（与 refreshPlayerPose 读取潜行
// 状态的既有约定一致），sprinting 通过 stateMu 读取，fireTicks 是原子值。
func (s *session) playerSharedFlags() byte {
	if s == nil {
		return 0
	}
	flags := byte(0)
	if s.fireTicks.Load() > 0 {
		flags |= entitySharedFlagOnFire
	}
	if s.sneaking {
		flags |= entitySharedFlagSneaking
	}
	if s.sprintingStatus() {
		flags |= entitySharedFlagSprinting
	}
	if s.hasEffect(registry.MobEffectInvisibility) {
		flags |= entitySharedFlagInvisible
	}
	return flags
}

// playerSharedFlagsPacket 编码玩家共享 flags 元数据（索引 0、Byte）。
func playerSharedFlagsPacket(player *session) []byte {
	if player == nil {
		return nil
	}
	return protocol.EncodeEntityMetadataByte(player.entityID, entityMetadataSharedFlagsIndex, player.playerSharedFlags())
}

// playerLivingFlagsPacket 编码玩家 living flags 元数据（索引 8、Byte）。
func playerLivingFlagsPacket(player *session) []byte {
	if player == nil {
		return nil
	}
	return protocol.EncodeEntityMetadataByte(player.entityID, entityMetadataLivingFlagsIndex, player.livingFlags())
}

// playerMainHandPacket 编码玩家主手 HumanoidArm 元数据（索引 15、类型 38）。
func playerMainHandPacket(player *session) []byte {
	if player == nil {
		return nil
	}
	return protocol.EncodeEntityMetadataHumanoidArm(
		player.entityID, protocol.EntityMetadataPlayerMainHandIndex, player.mainHandArm())
}

// playerCurrentPose 返回玩家当前姿态的协议序号。poseState 是“已广播姿态 +1”；
// 尚未广播过姿态（刚进入世界）时回退站立。睡眠姿态没有写入 poseState（睡眠
// 路径直接广播），因此单独按 sleeping 状态覆盖，避免新观察者看到站立姿态。
func playerCurrentPose(player *session) byte {
	if player == nil {
		return playerPoseStanding
	}
	if player.isSleeping() {
		return playerPoseSleeping
	}
	state := player.poseState.Load()
	if state == 0 {
		return playerPoseStanding
	}
	return byte(state - 1)
}

// playerEntityMetadataPackets 返回玩家实体的动态元数据，供观察者收到
// Add Entity 之后补发：皮肤层、主手、姿态、共享 flags 与 living flags。
// 只发 Add Entity 会让客户端按默认右手、站立、未使用物品渲染；这些字段在
// 原版都由 SynchedEntityData 随实体跟踪一起下发。
// playerSleepingPosPacket 在玩家处于睡眠状态且关联床头格时返回
// DATA_SLEEPING_POS_ID（索引 14）元数据包；未睡觉时返回 nil。
func playerSleepingPosPacket(player *session) []byte {
	if player == nil {
		return nil
	}
	player.stateMu.Lock()
	asleep := player.sleeping
	var headPos *[3]int
	if asleep && player.sleepBedHead != nil {
		pos := *player.sleepBedHead
		headPos = &pos
	}
	player.stateMu.Unlock()
	if !asleep || headPos == nil {
		return nil
	}
	return protocol.EncodeEntityMetadataOptionalBlockPos(
		player.entityID, protocol.EntityMetadataSleepingPosIndex, headPos)
}

func r1906PlayerPoseAndSleepPos(player *session) (pose byte, sleepPos []byte) {
	if player == nil {
		return playerPoseStanding, nil
	}
	player.stateMu.Lock()
	asleep := player.sleeping
	var headPos [3]int
	hasHead := asleep && player.sleepBedHead != nil
	if hasHead {
		headPos = *player.sleepBedHead
	}
	player.stateMu.Unlock()
	if asleep {
		pose = playerPoseSleeping
		if hasHead {
			sleepPos = protocol.EncodeEntityMetadataOptionalBlockPos(
				player.entityID, protocol.EntityMetadataSleepingPosIndex, &headPos)
		}
		return pose, sleepPos
	}
	state := player.poseState.Load()
	if state == 0 {
		return playerPoseStanding, nil
	}
	return byte(state - 1), nil
}

func (s *Server) playerEntityMetadataPackets(player *session) [][]byte {
	if s == nil || player == nil {
		return nil
	}
	pose, sleepPos := r1906PlayerPoseAndSleepPos(player)
	capN := 5
	if sleepPos != nil {
		capN = 6
	}
	packets := make([][]byte, 0, capN)
	packets = append(packets,
		s.playerSkinPacket(player),
		playerMainHandPacket(player),
		playerPoseMetadata(player.entityID, pose),
		playerSharedFlagsPacket(player),
		playerLivingFlagsPacket(player),
	)
	if sleepPos != nil {
		packets = append(packets, sleepPos)
	}
	return packets
}

// playerStateMetadataPackets 返回玩家自身进入世界时需要的基础动态元数据
// （姿态、共享 flags、living flags）。主手与吸收生命/分数仍由
// playerBaseMetadataPackets 负责，皮肤层由客户端本地档案提供。
func playerStateMetadataPackets(player *session) [][]byte {
	if player == nil {
		return nil
	}
	pose, sleepPos := r1906PlayerPoseAndSleepPos(player)
	capN := 3
	if sleepPos != nil {
		capN = 4
	}
	packets := make([][]byte, 0, capN)
	packets = append(packets,
		playerPoseMetadata(player.entityID, pose),
		playerSharedFlagsPacket(player),
		playerLivingFlagsPacket(player),
	)
	if sleepPos != nil {
		packets = append(packets, sleepPos)
	}
	return packets
}

// syncPlayerSharedFlags 按当前完整掩码同步玩家共享 flags：自己与同维度
// 附近玩家都收到，值未变化时不再发包。着火、潜行、疾跑与隐身效果到期都
// 通过这一条路径收敛，避免多个子系统各自发送部分掩码互相覆盖。
func (s *Server) syncPlayerSharedFlags(player *session) {
	if s == nil || player == nil || !player.isJoined() {
		return
	}
	flags := player.playerSharedFlags()
	previous := player.sharedFlagsSent.Swap(uint32(flags) + 1)
	// 初始值为 0（尚未同步）且掩码为 0 时不需要发包：进入世界的状态包
	// 已经下发过 0，避免每个玩家登录后的第一帧多发一个空 flags 包。
	if previous == uint32(flags)+1 || (previous == 0 && flags == 0) {
		return
	}
	packet := protocol.EncodeEntityMetadataByte(player.entityID, entityMetadataSharedFlagsIndex, flags)
	player.tryWrite(packet)
	x, _, z, _, _ := player.playerPosition()
	s.writeToNearbyPlayers(packet, player.dimensionID(), x, z, player)
}

// syncPlayerInputMetadata 在 Player Input 改变潜行/疾跑或开始滑翔后同步
// 姿态与共享 flags。原版姿态与共享 flags 都由服务端按实体状态立即设置，
// 不等下一次移动包；否则站定按潜行的玩家在观察者客户端会一直保持站立。
func (s *Server) syncPlayerInputMetadata(player *session) {
	if s == nil || player == nil {
		return
	}
	s.refreshPlayerPose(player)
	s.syncPlayerSharedFlags(player)
}
