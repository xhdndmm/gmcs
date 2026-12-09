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
	"gmcs/internal/world"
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

// 鞘翅滑翔第一阶段近似（尚未复刻原版完整 travelFallFlying 迭代）：
// 垂直项沿用与普通下落相同的 0.08 重力/0.98 阻尼量级，并叠加由视线
// 俯仰角线性化的升力；水平速度随俯冲角增加，使服务器在客户端超过
// playerPhysicsIdle 没有位置包时也能沿视线方向继续推进。客户端仍是位置
// 权威：正常 20 TPS 位置包会命中空闲窗口，服务端不抢占。
const (
	// elytraPitchLift 把视线竖直分量换算成每 tick 垂直加速度。原版滑翔
	// 的升力项是 cos²(pitch) 与速度的组合，这里取与重力同量级的 0.12
	// 线性近似，保证“俯冲放大下落、抬头抵消重力”的单调性。
	elytraPitchLift = 0.12
	// elytraGlideSpeed 是水平基准滑翔速度（格/tick）。原版平飞速度随
	// 俯仰与已积累速度变化；这里取 0.4（约 8 格/秒）作为保守量级近似。
	elytraGlideSpeed = 0.4
	// elytraDiveSpeedBonus 是最大俯冲带来的额外水平速度。原版由下落速度
	// 逐 tick 转化为前向速度；第一阶段改为由俯仰角直接近似。
	elytraDiveSpeedBonus = 0.6
	// 速度上限：客户端位置包长时间缺失或上报异常速度时，服务端补算不能
	// 产生无限位移。原版终端速度高于这些值，这里刻意取保守上限。
	elytraMaxHorizontalSpeed = 1.0
	elytraMaxRise            = 0.5
	elytraMaxFall            = 2.0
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

// elytraLookVector 把原版 yaw/pitch（度）转换为单位视线向量：
// yaw=0 指向 +Z、yaw=90 指向 -X；pitch>0 表示向下看。
// 与 fireworks.go 中烟花推进使用的视线方向约定一致。
func elytraLookVector(yaw, pitch float32) (x, y, z float64) {
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	cosPitch := math.Cos(pitchRad)
	return -math.Sin(yawRad) * cosPitch, -math.Sin(pitchRad), math.Cos(yawRad) * cosPitch
}

// elytraGlideStep 计算一次服务端滑翔补算的位移（格/tick）：
//
//	vy' = clamp((vy-playerGravity)*playerVerticalDrag + lookY*elytraPitchLift,
//	             -elytraMaxFall, elytraMaxRise)
//	horizontal = clamp(elytraGlideSpeed*cos(pitch) + elytraDiveSpeedBonus*max(0,-lookY),
//	                   0, elytraMaxHorizontalSpeed)
//	(dx, dz) = (-sin(yaw), cos(yaw)) * horizontal
//
// 垂直项复用普通下落的 0.08/0.98 量级；俯仰项与水平速度都是第一阶段
// 近似，不声称与原版逐 tick 轨迹一致。
func elytraGlideStep(vy float64, yaw, pitch float32) (dx, dy, dz float64) {
	_, lookY, _ := elytraLookVector(yaw, pitch)
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dy = (vy-playerGravity)*playerVerticalDrag + lookY*elytraPitchLift
	dy = math.Max(-elytraMaxFall, math.Min(elytraMaxRise, dy))
	dive := math.Max(0, -lookY)
	horizontal := elytraGlideSpeed*math.Cos(pitchRad) + elytraDiveSpeedBonus*dive
	if horizontal < 0 {
		horizontal = 0
	}
	if horizontal > elytraMaxHorizontalSpeed {
		horizontal = elytraMaxHorizontalSpeed
	}
	dirX, dirZ := -math.Sin(yawRad), math.Cos(yawRad)
	return dirX * horizontal, dy, dirZ * horizontal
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
		// updateFallState 在滑翔期间会清掉 airborne 标志以避免累计普通摔落
		// 伤害，因此滑翔状态本身也视为腾空；否则服务端只在第一 tick 补算。
		gliding := player.elytraGliding.Load() && player.wearingElytra()
		if !player.airborne.Load() && !gliding {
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
		if gliding {
			// 烟花推进（fireworks.go）通过 EncodeEntityVelocity 直接加速客户端，
			// 不写服务端 verticalVelocity；被加速的客户端会持续发送位置包，
			// 命中上面的 playerPhysicsIdle 窗口而跳过这里，不会覆盖烟花速度。
			s.tickElytraGlide(player, w, x, y, z, yaw, pitch, vy)
			continue
		}
		vy = (vy - player.playerGravity()) * playerVerticalDrag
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

// tickElytraGlide 应用一次服务端滑翔补算：沿视线偏航方向做水平位移，
// 再按俯仰角修正垂直速度。水平/垂直都用 ClipMove 做单轴碰撞裁剪，避免
// 无位置包期间穿墙；客户端恢复上报后位置仍以客户端为准。
func (s *Server) tickElytraGlide(player *session, w *world.World, x, y, z float64, yaw, pitch float32, vy float64) {
	moveX, moveY, moveZ := elytraGlideStep(vy, yaw, pitch)
	box := playerBox(x, y, z)
	dx := w.ClipMove(box, 0, moveX)
	box = playerBox(x+dx, y, z)
	dz := w.ClipMove(box, 2, moveZ)
	box = playerBox(x+dx, y, z+dz)
	dy := w.ClipMove(box, 1, moveY)
	newX, newY, newZ := x+dx, y+dy, z+dz
	player.physicsMu.Lock()
	player.verticalVelocity = dy
	player.physicsMu.Unlock()
	if math.Abs(dx) < 1e-9 && math.Abs(dy) < 1e-9 && math.Abs(dz) < 1e-9 {
		// 被方块夹住：仍走一次下落状态更新，落地时能结束滑翔。
		player.updateFallState(w, x, y, z)
		return
	}
	player.setPlayerPosition(newX, newY, newZ, yaw, pitch)
	s.refreshPlayerPose(player)
	s.broadcastPlayerMove(player)
	// 与普通下落一致：只在垂直偏差明显时回拉。水平位移由客户端位置包
	// 校正（客户端仍是位置权威），逐 tick 回拉会在高速滑翔时产生包风暴。
	if math.Abs(dy) > playerPhysicsSnap {
		player.resyncPosition()
	}
	player.updateFallState(w, newX, newY, newZ)
}
