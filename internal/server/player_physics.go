//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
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

// 潜行地面移动速度（原版 1.21.2+ 的 minecraft:player.sneaking_speed 属性）：
// 基础值 0.3 乘到移动速度上，迅捷潜行每级 +0.15。gmcs 没有属性系统
// （registry 不含 attribute 数据），这两项是按原版数值取的常量近似；
// 等级由附魔数据限定为 III，见 session.swiftSneakLevel。
const (
	playerSneakSpeed         = 0.3
	playerSwiftSneakPerLevel = 0.15
)

// sneakSpeedMultiplier 返回潜行时的地面移动速度乘数：
// 0.3 + 0.15×等级（无附魔 0.3、III 0.75）。
// 只用于潜行状态：原版迅捷潜行修改的是 player.sneaking_speed，
// 而不是 movement_speed，正常行走不受影响。
func sneakSpeedMultiplier(level int32) float64 {
	if level <= 0 {
		return playerSneakSpeed
	}
	return playerSneakSpeed + playerSwiftSneakPerLevel*float64(level)
}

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

// 黏液块反弹（原版 SlimeBlock.bounceUp）：实体落在黏液块顶面且垂直速度为负时
// 把垂直速度取反并按实体类型缩放——生物 1.0（非生物的 0.8 分支这里不需要，
// 玩家与生物都是生物实体）；潜行中的生物被 LivingEntity.isSuppressingBounce
// 抑制，不反弹。原版 SlimeBlock 同时不结算摔落伤害，本条已由
// Server.fallDamageMultipliers 的 0 倍率覆盖（见 resolveFallDamageBlocks）。
const slimeBlockLivingBounce = 1.0

// slimeBlockBounceVelocity 返回落在黏液块顶面后的垂直速度（格/tick）：
// 向下运动按生物反弹系数取反；向上运动或抑制反弹（潜行）时原样返回。
func slimeBlockBounceVelocity(vy float64, suppressBounce bool) float64 {
	if vy >= 0 || suppressBounce {
		return vy
	}
	return -vy * slimeBlockLivingBounce
}

// isSlimeBlockState 报告方块状态是否为黏液块。
func (s *Server) isSlimeBlockState(state uint16) bool {
	name, ok := s.blockNameOf(state)
	return ok && name == "minecraft:slime_block"
}

// slimeBlockLandingBounce 返回玩家落在黏液块顶面时应反弹的垂直速度。
// impactVy 是本 tick 碰撞前的垂直速度（负值表示下落）；潜行不反弹
// （sneaking 由读循环写入，Tick 线程按最近一次上报值判定，与 refreshPlayerPose
// 读取潜行状态的约定一致）。
func (s *session) slimeBlockLandingBounce(w *world.World, x, y, z, impactVy float64) (float64, bool) {
	if impactVy >= 0 {
		return 0, false
	}
	_, surface, ok := w.SurfaceBelow(playerBox(x, y, z), 0.1)
	if !ok || !s.server.isSlimeBlockState(surface) {
		return 0, false
	}
	bounce := slimeBlockBounceVelocity(impactVy, s.sneaking)
	return bounce, bounce > 0
}

// noteSlimeBlockLanding 按这次黏液块落地的下落距离记下反弹允许的上升量。
// 原版客户端落在黏液块上会自行反弹（反弹高度≈落差），服务端把这次落差记为
// acceptRise 的上升预算，避免把原版高弹判成飞行；潜行（原版
// LivingEntity.isSuppressingBounce）与普通方块不记录。仅由会话读循环调用。
func (s *session) noteSlimeBlockLanding(w *world.World, x, y, z float64) {
	if s.airborne.Load() || s.sneaking {
		return
	}
	top, surface, ok := w.SurfaceBelow(playerBox(x, y, z), 0.1)
	if !ok || !s.server.isSlimeBlockState(surface) {
		return
	}
	// 原版生物反弹系数是 1.0，但垂直 0.98 阻尼让实际反弹高度略低于落差，
	// 因此取落差作为上升预算的上界（近似）。
	if fall := s.fallStartY - top; fall > 0 {
		s.slimeBounceRise = fall
	}
}

// 灵魂疾行（minecraft:soul_speed）：玩家站在灵魂沙/灵魂土上时按附魔等级
// 获得移动速度加成，并按走过的水平距离消耗靴子耐久。生效条件对照原版
// LivingEntity.tryAddSoulSpeed：脚下方块属于 minecraft:soul_speed_blocks
// 标签（1.21.11 数据包：soul_sand、soul_soil）且靴子带该附魔；数值与
// 耐久消耗的近似说明见 enchants.go 的 soulSpeedSpeedBoostPerLevel。

// soulSpeedLevelOn 返回玩家在 (x, y, z) 处生效的灵魂疾行等级：
// 脚下支撑面是灵魂沙/灵魂土且靴子带该附魔时返回钳制后的等级，否则 0。
// 只读方块与物品栏（物品栏由会话读循环串行访问，调用方须在同一 goroutine）。
func (s *session) soulSpeedLevelOn(w *world.World, x, y, z float64) int32 {
	if w == nil {
		return 0
	}
	// 原版 getBlockStateOn：取脚底支撑面方块（脚底 0.1 格以内的碰撞面）。
	_, surface, ok := w.SurfaceBelow(playerBox(x, y, z), 0.1)
	if !ok || !registry.BlockTagContains("minecraft:soul_speed_blocks", surface) {
		return 0
	}
	return soulSpeedLevel(s.inventory.Get(item.SlotFeet))
}

// soulSpeedMovementMultiplierAt 返回灵魂疾行在 (x, y, z) 处提供的移动速度
// 乘数（生效时为 1 + 0.105×等级，否则 1）。
func (s *session) soulSpeedMovementMultiplierAt(w *world.World, x, y, z float64) float64 {
	return soulSpeedMovementMultiplier(s.soulSpeedLevelOn(w, x, y, z))
}

// applySoulSpeedWear 按本次移动的水平位移在灵魂沙/灵魂土上消耗靴子耐久。
// 创造/旁观不消耗（与弓、三叉戟等耐久路径一致）；不灭附魔按原版概率免除。
// 仅由会话读循环调用。
func (s *session) applySoulSpeedWear(w *world.World, dx, dz, x, y, z float64) {
	switch s.gameModeID() {
	case uint8(config.GameModeCreative), uint8(config.GameModeSpectator):
		return
	}
	if s.soulSpeedLevelOn(w, x, y, z) <= 0 {
		return
	}
	distance := math.Hypot(dx, dz)
	if !soulSpeedWearsDurability(s.server, distance) {
		return
	}
	if unbreakingSavesDurability(s.server, s.inventory.Get(item.SlotFeet), true) {
		return
	}
	s.damageInventoryItem(item.SlotFeet, 1)
}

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
		// 贴地只在“不再向上运动”时按站立处理：黏液块反弹与服务端补算的跳跃
		// 需要继续推进上升（滑翔仍按原逻辑在贴地时结束）。
		if supportedAt(w, x, y, z) && (vy <= 0 || gliding) {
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
		// 落地反弹取碰撞前的垂直速度（原版 SlimeBlock.bounceUp 读的是
		// Entity.move 碰撞前的 deltaMovement）。
		impactVy := vy
		box := playerBox(x, y, z)
		dy := w.ClipMove(box, 1, vy)
		if math.Abs(dy) < 1e-9 {
			player.physicsMu.Lock()
			player.verticalVelocity = 0
			player.physicsMu.Unlock()
			continue
		}
		landed := vy < 0 && dy > vy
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
		if !landed {
			continue
		}
		// 落在黏液块顶面且未潜行：按原版系数把落地速度取反后继续腾空（摔落
		// 伤害已由落地时的 0 倍率结算为 0）。回拉包会把客户端速度清零，因此
		// 反弹速度用 Entity Velocity 另发一次并继续服务端补算。
		if bounce, ok := player.slimeBlockLandingBounce(w, x, newY, z, impactVy); ok {
			player.physicsMu.Lock()
			player.verticalVelocity = bounce
			player.physicsMu.Unlock()
			player.airborne.Store(true)
			player.tryWrite(protocol.EncodeEntityVelocity(player.entityID, 0, bounce, 0))
		}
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

// 水中水平移动与深海探索者（depth_strider）。原版 1.21.11
// LivingEntity.travelInWater（字节码 chl.a(ftm,D,Z,D)）：
//
//	friction = isSprinting() ? 0.9 : getWaterSlowDown()（=0.8）
//	accel    = 0.02
//	eff      = water_movement_efficiency 属性（0…1）
//	不在支撑面上时 eff ×0.5
//	eff > 0 时 friction += (0.54600006 - friction) × eff
//	            accel    += (getSpeed() - 0.02) × eff
//	本次位移的垂直分量仍 ×0.8（与附魔无关），水平分量 ×friction
//
// 深海探索者附魔数据（server.jar data/minecraft/enchantment/depth_strider.json）：
// 以 linear base = per_level_above_first = 0.33333334 修改
// water_movement_efficiency，max_level = 3，因此每级把水中水平阻尼降低 1/3，
// III 级把 0.8 完全换成 0.54600006。
const (
	waterSlowDown                 = 0.8
	waterSprintSlowDown           = 0.9
	waterFrictionAtFullEfficiency = 0.54600006
	waterBaseAcceleration         = 0.02
	waterEfficiencyPerLevel       = 0.33333334
	maxWaterMovementEfficiency    = 1
	maxDepthStriderLevel          = 3
	// playerBaseMovementSpeed 是原版玩家 movement_speed 属性基值；疾跑通过
	// ×1.3 的属性修饰提高它。
	playerBaseMovementSpeed     = 0.1
	playerSprintSpeedMultiplier = 1.3
	// landWalkSpeedPerTick 是陆地步行的终端水平速度：约 4.317 格/秒
	// ≈ 0.21585 格/tick（原版移动属性 0.1 + 0.91 阻尼的稳态值，近似）。
	landWalkSpeedPerTick = 0.21585
)

// depthStriderEfficiency 返回深海探索者等级对应的 water_movement_efficiency：
// 每级 0.33333334，等级上限 III（附魔 max_level），属性上限 1.0。
func depthStriderEfficiency(level int32) float64 {
	if level <= 0 {
		return 0
	}
	level = min(level, maxDepthStriderLevel)
	return min(float64(level)*waterEfficiencyPerLevel, maxWaterMovementEfficiency)
}

// waterFriction 返回水中水平阻尼（每 tick 的速度乘数）：疾跑 0.9、其余
// getWaterSlowDown() 的 0.8；深海探索者按 eff 插值到 0.54600006。
func waterFriction(sprinting bool, efficiency float64) float64 {
	friction := waterSlowDown
	if sprinting {
		friction = waterSprintSlowDown
	}
	efficiency = min(max(efficiency, 0), maxWaterMovementEfficiency)
	return friction + (waterFrictionAtFullEfficiency-friction)*efficiency
}

// waterHorizontalSpeedPerTick 返回水中水平终端速度（格/tick）：
// accel / (1 - friction)。onGround 对应原版 travelInWater 对不在支撑面上的
// 实体把 water_movement_efficiency 减半（游泳时附魔收益减半）。movementSpeed
// 是 movement_speed 属性值（疾跑修饰在函数内叠加）。
// 垂直速度不经过这里：原版水中垂直仍按 0.8 阻尼，不受附魔影响。
func waterHorizontalSpeedPerTick(level int32, movementSpeed float64, sprinting, onGround bool) float64 {
	efficiency := depthStriderEfficiency(level)
	if !onGround {
		efficiency *= 0.5
	}
	if sprinting {
		movementSpeed *= playerSprintSpeedMultiplier
	}
	acceleration := waterBaseAcceleration +
		(movementSpeed-waterBaseAcceleration)*min(efficiency, maxWaterMovementEfficiency)
	return acceleration / (1 - waterFriction(sprinting, efficiency))
}

// landHorizontalSpeedPerTick 返回陆地步行的终端水平速度（格/tick）：
// 4.317 格/秒的近似值按移动速度属性缩放（疾跑 ×1.3）。深海探索者只改
// 水中阻尼，不参与陆地速度。
func landHorizontalSpeedPerTick(movementSpeed float64, sprinting bool) float64 {
	if sprinting {
		movementSpeed *= playerSprintSpeedMultiplier
	}
	return landWalkSpeedPerTick * movementSpeed / playerBaseMovementSpeed
}

// playerHorizontalSpeedPerTick 按介质返回每 tick 的水平速度上界：陆上走步行
// 速度模型（与深海探索者无关），水中走 travelInWater 模型，并取“站在支撑面上/
// 游泳”两种状态的较大值作为校验容差上界。
func playerHorizontalSpeedPerTick(inWater bool, level int32, movementSpeed float64, sprinting bool) float64 {
	if !inWater {
		return landHorizontalSpeedPerTick(movementSpeed, sprinting)
	}
	return max(
		waterHorizontalSpeedPerTick(level, movementSpeed, sprinting, true),
		waterHorizontalSpeedPerTick(level, movementSpeed, sprinting, false),
	)
}
