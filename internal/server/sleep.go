//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/world"

// 床睡觉的最小实现：服务端只维护睡觉状态并跳过夜晚，不发送客户端躺床
// 姿态（客户端由本地床交互表现）。原版要求所有玩家入睡；这里同样只在
// 同维度所有已加入玩家都睡着后推进时间。
const sleepNightTicks = 100

func (s *session) setSleeping(asleep bool) {
	s.stateMu.Lock()
	s.sleeping = asleep
	if !asleep {
		s.sleepTicks = 0
	}
	s.stateMu.Unlock()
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
