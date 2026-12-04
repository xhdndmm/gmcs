//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 床睡觉：服务端维护睡觉状态、床 occupied 状态，并同步实体 Pose 元数据
// （sleeping/standing）；完整躺床位置/朝向仍由客户端本地床交互表现。
// 原版要求所有玩家入睡；这里同样只在同维度所有已加入玩家都睡着后推进时间。
const sleepNightTicks = 100

// 玩家 Pose 元数据值（1.21.11 Pose 枚举协议序号）。
const (
	playerPoseStanding = 0
	playerPoseSleeping = 2
)

func playerPoseMetadata(entityID int32, pose byte) []byte {
	return protocol.EncodeEntityMetadataByte(entityID, protocol.EntityMetadataPoseIndex, pose)
}

// broadcastPlayerPose 同步玩家实体姿态；自己与附近客户端都需要更新。
func (s *Server) broadcastPlayerPose(player *session, pose byte) {
	packet := playerPoseMetadata(player.entityID, pose)
	player.tryWrite(packet)
	x, _, z, _, _ := player.playerPosition()
	s.broadcastToNearby(player.dimensionID(), packet, x, z, s.playerSnapshot())
}

func (s *session) setSleeping(asleep bool) {
	s.stateMu.Lock()
	wasSleeping := s.sleeping
	var wakeBed *bedSpawnPoint
	if !asleep {
		wakeBed = s.sleepBed
		s.sleepBed = nil
		s.sleepTicks = 0
	}
	s.sleeping = asleep
	s.stateMu.Unlock()
	if wakeBed != nil && s.server != nil {
		s.server.setBedOccupied(*wakeBed, false)
	}
	if s.server != nil && wasSleeping != asleep {
		pose := byte(playerPoseStanding)
		if asleep {
			pose = playerPoseSleeping
		}
		s.server.broadcastPlayerPose(s, pose)
	}
}

func (s *session) isSleeping() bool {
	s.stateMu.Lock()
	asleep := s.sleeping
	s.stateMu.Unlock()
	return asleep
}

func (s *session) advanceSleepTick() int {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if !s.sleeping {
		return 0
	}
	s.sleepTicks++
	return s.sleepTicks
}

// tickSleep 推进睡觉计时；所有已加入的主世界玩家都睡着且至少 100 tick
// 后把时间跳到清晨并清除睡觉状态。
func (s *Server) tickSleep(players []*session) {
	if !s.isNight() {
		for _, player := range players {
			if player.isJoined() && player.isSleeping() {
				player.setSleeping(false)
			}
		}
		return
	}
	sleeping, awake, ready := 0, 0, false
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != world.DimensionOverworld {
			continue
		}
		if player.isSleeping() {
			sleeping++
			if player.advanceSleepTick() >= sleepNightTicks {
				ready = true
			}
		} else {
			awake++
		}
	}
	if sleeping == 0 || awake != 0 || !ready {
		return
	}
	s.setWorldTime(0)
	s.broadcastTime()
	for _, player := range players {
		if player.isSleeping() {
			player.setSleeping(false)
		}
	}
}

// wakeUp 在移动/受伤/死亡/传送时清除睡眠状态。
func (s *session) wakeUp() {
	s.setSleeping(false)
}
