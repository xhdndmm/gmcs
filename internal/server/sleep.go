//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 床睡觉：服务端维护睡觉状态、床 occupied 状态、床头躺姿位置与朝向，
// 并同步实体 Pose（索引 6）与 DATA_SLEEPING_POS_ID（索引 14）元数据。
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

func (s *Server) r1808BroadcastPlayerPoseWith(player *session, pose byte, players []*session) {
	if s == nil || player == nil {
		return
	}
	packet := playerPoseMetadata(player.entityID, pose)
	player.tryWrite(packet)
	x, _, z, _, _ := player.playerPosition()
	s.broadcastToNearby(player.dimensionID(), packet, x, z, players)
}

// broadcastPlayerPose 同步玩家实体姿态；自己与附近客户端都需要更新。
func (s *Server) broadcastPlayerPose(player *session, pose byte) {
	if s == nil || player == nil {
		return
	}
	s.r1808BroadcastPlayerPoseWith(player, pose, s.playerSnapshot())
}

func (s *Server) r1808BroadcastPlayerSleepingPosWith(player *session, pos *[3]int, players []*session) {
	if s == nil || player == nil {
		return
	}
	packet := protocol.EncodeEntityMetadataOptionalBlockPos(
		player.entityID, protocol.EntityMetadataSleepingPosIndex, pos)
	player.tryWrite(packet)
	x, _, z, _, _ := player.playerPosition()
	s.broadcastToNearby(player.dimensionID(), packet, x, z, players)
}

// broadcastPlayerSleepingPos 同步玩家 DATA_SLEEPING_POS_ID 元数据（索引 14，
// Optional<BlockPos>）；传入 nil 表示起床并清除躺床格。
func (s *Server) broadcastPlayerSleepingPos(player *session, pos *[3]int) {
	if s == nil || player == nil {
		return
	}
	s.r1808BroadcastPlayerSleepingPosWith(player, pos, s.playerSnapshot())
}

// setPlayerPose 仅在姿态变化时广播；姿态是实体元数据，客户端据此切换
// 游泳/爬行/潜行/滑翔动画。
func (s *Server) setPlayerPose(player *session, pose byte) {
	if s == nil || player == nil || player.poseState.Swap(uint32(pose+1)) == uint32(pose+1) {
		return
	}
	s.broadcastPlayerPose(player, pose)
}

// refreshPlayerPose 根据当前移动状态推导姿态；在移动/传送/入水路径以及
// Player Input 改变潜行/疾跑/滑翔时调用（见 syncPlayerInputMetadata）。
func (s *Server) refreshPlayerPose(player *session) {
	if s == nil || player == nil || player.isDead() {
		return
	}
	w := player.playerWorld()
	if w == nil {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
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
	if w == nil || !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return true
	}
	by := int(math.Floor(y + 1.4))
	return !w.Collides(world.Box{
		MinX: x - 0.3, MinY: float64(by), MinZ: z - 0.3,
		MaxX: x + 0.3, MaxY: float64(by) + 0.4, MaxZ: z + 0.3,
	})
}

// eyeHeight 返回当前姿态的眼睛高度。数值取自原版 Avatar：
// 站立 1.62、潜行 1.27、游泳/爬行/滑翔 0.4。
func (s *session) eyeHeight() float64 {
	if s == nil {
		return playerEyeHeight
	}
	switch byte(s.poseState.Load() - 1) {
	case playerPoseCrawling, playerPoseSwimming, playerPoseFallFlying:
		return 0.4
	case playerPoseSneaking:
		return 1.27
	default:
		return playerEyeHeight
	}
}

func (s *session) r1808SetSleepingWith(asleep bool, players []*session) {
	if s == nil {
		return
	}
	s.stateMu.Lock()
	wasSleeping := s.sleeping
	var wakeBed *bedSpawnPoint
	if !asleep {
		wakeBed = s.sleepBed
		s.sleepBed = nil
		s.sleepBedHead = nil
		s.sleepBedFacing = 0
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
		} else {
			if players == nil {
				players = s.server.playerSnapshot()
			}
			s.server.r1808BroadcastPlayerSleepingPosWith(s, nil, players)
		}
		if players == nil {
			players = s.server.playerSnapshot()
		}
		s.server.r1808BroadcastPlayerPoseWith(s, pose, players)
	}
}

func (s *session) setSleeping(asleep bool) {
	s.r1808SetSleepingWith(asleep, nil)
}

func (s *session) isSleeping() bool {
	if s == nil {
		return false
	}
	s.stateMu.Lock()
	asleep := s.sleeping
	s.stateMu.Unlock()
	return asleep
}

func (s *session) advanceSleepTick() int {
	if s == nil {
		return 0
	}
	s.stateMu.Lock()
	if !s.sleeping {
		s.stateMu.Unlock()
		return 0
	}
	s.sleepTicks++
	ticks := s.sleepTicks
	s.stateMu.Unlock()
	return ticks
}

// tickSleep 推进睡觉计时；所有已加入的主世界玩家都睡着且至少 100 tick
// 后把时间跳到下一个清晨并清除睡觉状态。
func (s *Server) tickSleep(players []*session) {
	if s == nil {
		return
	}
	if !s.isNight() {
		for _, player := range players {
			if player != nil && player.isJoined() && player.isSleeping() {
				player.r1808SetSleepingWith(false, players)
			}
		}
		return
	}
	sleeping, awake, ready := 0, 0, false
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) ||
			player.dimensionID() != world.DimensionOverworld {
			continue
		}
		if ticks := player.advanceSleepTick(); ticks > 0 {
			sleeping++
			if ticks >= sleepNightTicks {
				ready = true
			}
		} else {
			awake++
		}
	}
	if sleeping == 0 || !ready {
		return
	}
	pct := int(s.rules.playersSleepingPercentageValue())
	total := sleeping + awake
	if pct > 100 || (pct > 0 && sleeping*100 < total*pct) {
		return
	}
	// 原版 ServerLevel 睡眠跳夜使用 dayTime + 24000 向下取整到天边界，
	// 因此跳到“下一个清晨”并保留已过去的天数；不能把时间直接归零，否则
	// worldAge 会在同一天内倒退到 0 点，依赖绝对时间的计时会错乱。
	s.skipToNextMorning()
	// 原版睡过整夜后会在降雨/雷暴时清除天气（雨天睡觉会放晴）。这里只在
	// 确实处于降水状态时重置两个计时；停止下雨事件在本函数补发，强度事件
	// 由随后的 tickWeather 按 0.01 步进继续广播。
	if weather := s.weatherSnapshot(); weather.raining || weather.thundering {
		s.setWeatherParameters(0, 0, false, false)
		// setWeatherParameters 已经直接写入 rainingFlag，tickWeather 的
		// previousRaining 对比无法再看到这次翻转；这里补发原版的停止下雨
		// 事件（强度事件由随后的 tickWeather 按 0.01 步进继续广播）。
		s.broadcastToOverworld(protocol.EncodeGameEvent(gameEventStopRaining, 0), players)
	}
	s.broadcastTime()
	for _, player := range players {
		if player != nil && player.isSleeping() {
			player.r1808SetSleepingWith(false, players)
		}
	}
}

// skipToNextMorning 把世界时间推进到下一个天边界（原版睡眠跳夜的
// `l = dayTime + 24000; l - l%24000`）。
func (s *Server) skipToNextMorning() {
	dayTime := s.worldAge.Load() + worldDayLength
	s.worldAge.Store(dayTime - dayTime%worldDayLength)
}

// wakeUp 在移动/受伤/死亡/传送时清除睡眠状态。
func (s *session) wakeUp() {
	if s == nil {
		return
	}
	s.setSleeping(false)
}
