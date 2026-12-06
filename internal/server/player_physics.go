//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 玩家服务端重力。原版客户端是位置权威，但服务器仍需在没有位置包或玩家
// 悬空时模拟重力并做预测回滚；这里采用“客户端位置优先、服务器仅在长时间
// 无包时推进下落”的折中，避免和 20 TPS 的客户端位置包抖动。
const (
	playerGravity            = 0.08
	playerSlowFallingGravity = 0.01
	playerVerticalDrag       = 0.98
	playerPhysicsIdle        = 100 * time.Millisecond
	playerPhysicsSnap        = 0.5
)

// playerGravity 返回当前服务端补算重力；缓降把 0.08 降到 0.01。
func (s *session) playerGravity() float64 {
	if s.effectLevel(registry.MobEffectSlowFalling) > 0 {
		return playerSlowFallingGravity
	}
	return playerGravity
}

func (s *session) wearingElytra() bool {
	// 物品栏只由会话读循环串行访问；Tick 线程必须读取装备快照，
	// 否则会与读循环里的背包修改形成数据竞争。
	stack := s.equipmentSnapshot()[protocol.EquipmentChest]
	name, ok := registry.ItemName(stack.ItemID)
	return ok && name == "minecraft:elytra"
}

// recordPhysicsMove 从相邻两个位置包估算垂直速度。仅由会话读循环调用。
func (s *session) recordPhysicsMove(prevY, y float64, now time.Time) {
	ticks := 1.0
	s.physicsMu.Lock()
	if !s.lastPhysicsMove.IsZero() {
		ticks = math.Max(1, now.Sub(s.lastPhysicsMove).Seconds()*20)
		if ticks > 20 {
			ticks = 20
		}
	}
	s.verticalVelocity = (y - prevY) / ticks
	if math.Abs(s.verticalVelocity) > 10 {
		s.verticalVelocity = math.Copysign(10, s.verticalVelocity)
	}
	s.lastPhysicsMove = now
	s.physicsMu.Unlock()
}

// tickPlayerGravity 在没有新位置包时推进玩家下落，并在明显偏离客户端
// 预测时发送位置回拉。由服务器 Tick goroutine 调用。
func (s *Server) tickPlayerGravity(players []*session) {
	now := time.Now()
	for _, player := range players {
		if !player.isJoined() || player.isDead() {
			continue
		}
		mode := player.gameModeID()
		if mode == uint8(config.GameModeCreative) || mode == uint8(config.GameModeSpectator) {
			continue
		}
		if player.mountedVehicle.Load() != 0 {
			continue
		}
		player.stateMu.Lock()
		sleeping := player.sleeping
		player.stateMu.Unlock()
		if sleeping {
			continue
		}
		if !player.airborne.Load() {
			continue
		}
		w := player.playerWorld()
		if w == nil {
			continue
		}
		player.physicsMu.Lock()
		recent := !player.lastPhysicsMove.IsZero() && now.Sub(player.lastPhysicsMove) < playerPhysicsIdle
		vy := player.verticalVelocity
		player.physicsMu.Unlock()
		if recent {
			continue // 客户端持续上报位置，服务器不插值抢占
		}
		x, y, z, yaw, pitch := player.playerPosition()
		if feetInWater(w, x, y, z) || feetOnClimbable(w, x, y, z) ||
			feetInBubbleColumn(w, x, y, z) ||
			player.effectLevel(registry.MobEffectLevitation) > 0 {
			continue
		}
		if supportedAt(w, x, y, z) {
			player.physicsMu.Lock()
			player.verticalVelocity = 0
			player.physicsMu.Unlock()
			continue
		}
		vy = (vy - player.playerGravity()) * playerVerticalDrag
		// 鞘翅滑翔：不受普通重力加速，近似为缓慢滑翔；客户端仍负责实际轨迹。
		if player.wearingElytra() && player.elytraGliding.Load() && vy < -0.08 {
			vy = -0.08
		}
		box := playerBox(x, y, z)
		dy := w.ClipMove(box, 1, vy)
		if math.Abs(dy) < 1e-9 {
			player.physicsMu.Lock()
			player.verticalVelocity = 0
			player.physicsMu.Unlock()
			continue
		}
		newY := y + dy
		player.setPlayerPosition(x, newY, z, yaw, pitch)
		player.server.refreshPlayerPose(player)
		player.server.broadcastPlayerMove(player)
		player.physicsMu.Lock()
		player.verticalVelocity = vy
		player.physicsMu.Unlock()
		// 只在大偏差时回拉客户端；小幅下落由客户端自己的预测吸收。
		if math.Abs(dy) > playerPhysicsSnap {
			player.resyncPosition()
		}
		player.updateFallState(w, x, newY, z)
	}
}
