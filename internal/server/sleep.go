//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 床睡觉：服务端维护睡觉状态、床 occupied 状态，并同步实体 Pose 元数据
// （sleeping/standing）；完整躺床位置/朝向仍由客户端本地床交互表现。
// 原版要求所有玩家入睡；这里同样只在同维度所有已加入玩家都睡着后推进时间。
const sleepNightTicks = 100

// 玩家 Pose 元数据值（1.21.11 Pose 枚举协议序号）。
const (
	playerPoseStanding   = 0
	playerPoseFallFlying = 1
	playerPoseSleeping   = 2
	playerPoseSwimming   = 3
	playerPoseSneaking   = 5
	playerPoseCrawling   = 8
)

func playerPoseMetadata(entityID int32, pose byte) []byte {
	return protocol.EncodeEntityMetadataPose(entityID, protocol.EntityMetadataPoseIndex, int32(pose))
}

// broadcastPlayerPose 同步玩家实体姿态；自己与附近客户端都需要更新。
func (s *Server) broadcastPlayerPose(player *session, pose byte) {
	packet := playerPoseMetadata(player.entityID, pose)
	player.tryWrite(packet)
	x, _, z, _, _ := player.playerPosition()
	s.broadcastToNearby(player.dimensionID(), packet, x, z, s.playerSnapshot())
}

// setPlayerPose 仅在姿态变化时广播；姿态是实体元数据，客户端据此切换
// 游泳/爬行/潜行/滑翔动画。
func (s *Server) setPlayerPose(player *session, pose byte) {
	if player == nil || player.poseState.Swap(uint32(pose+1)) == uint32(pose+1) {
		return
	}
	s.broadcastPlayerPose(player, pose)
}

// refreshPlayerPose 根据当前移动状态推导姿态；在移动/传送/入水路径以及
// Player Input 改变潜行/疾跑/滑翔时调用（见 syncPlayerInputMetadata）。
func (s *Server) refreshPlayerPose(player *session) {
	if player == nil || player.isDead() {
		return
	}
	w := player.playerWorld()
	if w == nil {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	pose := byte(playerPoseStanding)
	switch {
	case player.elytraGliding.Load():
		pose = playerPoseFallFlying
	case player.sneaking:
		pose = playerPoseSneaking
	case feetInWater(w, x, y, z):
		pose = playerPoseSwimming
	case !playerCrawlingSpace(w, x, y, z):
		pose = playerPoseCrawling
	}
	s.setPlayerPose(player, pose)
}

// playerCrawlingSpace 报告玩家头部是否有足够净空；被方块压住时使用爬行姿态。
func playerCrawlingSpace(w *world.World, x, y, z float64) bool {
	by := int(math.Floor(y + 1.4))
	return !w.Collides(world.Box{
		MinX: x - 0.3, MinY: float64(by), MinZ: z - 0.3,
		MaxX: x + 0.3, MaxY: float64(by) + 0.4, MaxZ: z + 0.3,
	})
}

// eyeHeight 返回当前姿态的眼睛高度。数值取自原版 Avatar：
// 站立 1.62、潜行 1.27、游泳/爬行/滑翔 0.4。
func (s *session) eyeHeight() float64 {
	switch byte(s.poseState.Load() - 1) {
	case playerPoseCrawling, playerPoseSwimming, playerPoseFallFlying:
		return 0.4
	case playerPoseSneaking:
		return 1.27
	default:
		return playerEyeHeight
	}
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
