//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"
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

// 气泡柱服务端补算（仅在客户端静默时生效）。原版 BubbleColumnBlock 每 tick
// 给实体叠加一个小竖直速度增量并限制上限；下列数值是量级近似，未与原版
// 反编译源码逐值对拍。
const (
	// playerBubbleRiseAccel 是灵魂沙柱每 tick 的向上加速度（格/tick）。
	playerBubbleRiseAccel = 0.05
	// playerBubbleSinkAccel 是岩浆柱每 tick 的向下加速度（格/tick）。
	playerBubbleSinkAccel = 0.06
	// playerBubbleRiseMax / playerBubbleSinkMax 是柱内竖直速度上限
	// （格/tick），保证服务端单 tick 位移有界。
	playerBubbleRiseMax = 0.4
	playerBubbleSinkMax = 0.6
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

// 鞘翅滑翔：按原版 1.21.11 LivingEntity.updateFallFlyingMovement
// （反编译类 chl 的 q(Vec3)）逐 tick 迭代 deltaMovement。原版滑翔是速度
// 迭代（俯冲把垂直速度转成前向速度、抬头把前向速度转成上升），只保存
// 垂直速度无法复现轨迹，因此服务端补算保存完整速度向量。
//
// 客户端仍是位置权威：正常 20 TPS 位置包会命中 playerPhysicsIdle 窗口，
// 服务端不抢占；本模型只在客户端停止上报位置后推进。
const (
	// elytraLevelGravityScale 是原版重力项 (-1 + 0.75·cos²(pitch)) 的 0.75：
	// 平飞（pitch=0）时只有 1/4 重力，垂直俯冲时为全重力。
	elytraLevelGravityScale = 0.75
	// elytraMomentumDamping 是原版“水平动量向视线方向对齐”的混合系数 0.1，
	// 也用于下坠转前向项（d = vy·-0.1·cos²(pitch)）。
	elytraMomentumDamping = 0.1
	// elytraClimbAcceleration / elytraClimbLiftScale 是原版抬头上升项：
	// lift = horizSpeed·(-sin(pitch))·0.04，垂直分量额外乘 3.2。
	elytraClimbAcceleration = 0.04
	elytraClimbLiftScale    = 3.2
	// elytraHorizontalDrag 是原版末端阻力 (0.99, 0.98, 0.99) 的水平分量；
	// 垂直分量与普通下落同为 playerVerticalDrag（0.98）。
	elytraHorizontalDrag = 0.99
	// elytraMaxSpeed 是服务端滑翔补算的单分量速度上界（格/tick）。原版
	// 俯冲终端垂直速度是 gravity/(1-0.98) = 3.92 格/tick；这里取 4.0 只是
	// 防止异常速度上报造成无限位移的防作弊上界，不是原版常量。
	elytraMaxSpeed = 4.0
	// elytraCollisionHeight 是滑翔姿态碰撞盒高度（原版 Pose.FALL_FLYING
	// 为 0.6×0.6，与游泳/爬行一致），用站立 1.8 会误判撞墙。
	elytraCollisionHeight = 0.6
)

// 滑翔撞墙伤害（原版 LivingEntity.handleFallFlyingCollisions，反编译类 chl
// 的 c(double,double)）：水平碰撞时按“碰撞前水平速度 - 碰撞后水平速度”
// 结算 minecraft:fly_into_wall 伤害，damage = lost×10 - 3，不足 0 不结算
// （等价于 lost ≤ 0.3 格/tick 不受伤）。
// gmcs 的滑翔补算只在客户端超过 playerPhysicsIdle 未上报位置时运行，因此
// 撞墙伤害只在服务端补算路径可观察；客户端持续上报位置时由客户端自行结算。
const (
	elytraWallCrashDamageScale = 10.0
	elytraWallCrashDamageBase  = 3.0
)

// 滑翔烟花加速（原版 FireworkRocketEntity.tick 对挂载滑翔实体的加速，
// 1.21.11 反编译类 ddy.g）：每 tick
//
//	v += look×0.1 + (look×1.5 - v)×0.5
//
// 即 v' = v×0.5 + look×0.85，速度向 look×1.7（固定点 0.85/0.5）收敛，
// 这就是原版“烟花 + 鞘翅”的水平终端速度。客户端自己会渲染并模拟挂载火箭，
// 服务端这里只维护同一条加速用于滑翔补算与速度同步。
const (
	elytraRocketBoostBase   = 0.1
	elytraRocketBoostTarget = 1.5
	elytraRocketBoostBlend  = 0.5
)

// 滑翔撞地（服务端保守近似，不是原版公式）：水平落地后若最近垂直速度
// 超过 elytraGlideImpactMinSpeed 格/tick，按 (速度-0.6)×4 结算最多 12 点
// 撞击伤害。原版滑翔本身不结算撞击伤害，只在 fallDistance 超过安全摔落
// 距离时结算 minecraft:fall；服务端无法复现客户端逐 tick fallDistance，
// 因此保留这条保守近似（见 updateFallState）。
const (
	elytraGlideImpactMinSpeed   = 0.6
	elytraGlideImpactDamageRate = 4.0
	elytraGlideImpactDamageMax  = 12.0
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

var (
	physicsBlockCacheOnce sync.Once
	slimeBlockStateMin    uint16
	slimeBlockStateMax    uint16
	slimeBlockStateValid  bool
	canGlideThroughTable  [65536]bool

	r2204StalagmiteTipLUT = sync.OnceValue(func() *[65536]bool {
		var lut [65536]bool
		for st := 0; st < len(lut); st++ {
			p, ok := pointedDripstonePropertiesOf(uint16(st))
			if ok && !p.stalactite && p.thickness == pointedDripstoneThicknessTip {
				lut[st] = true
			}
		}
		return &lut
	})

	r2204SoulSpeedBlockLUT = sync.OnceValue(func() *[65536]bool {
		var lut [65536]bool
		for st := 0; st < len(lut); st++ {
			if registry.BlockTagContains("minecraft:soul_speed_blocks", uint16(st)) {
				lut[st] = true
			}
		}
		return &lut
	})
)

func initPhysicsBlockCache() {
	physicsBlockCacheOnce.Do(func() {
		if id, err := registry.BlockStateID("minecraft:slime_block"); err == nil {
			if r, ok := registry.BlockStateRangeOf(id); ok {
				slimeBlockStateMin, slimeBlockStateMax, slimeBlockStateValid = r.Start, r.End, true
			} else {
				slimeBlockStateMin, slimeBlockStateMax, slimeBlockStateValid = id, id, true
			}
		}
		for st := 0; st < len(canGlideThroughTable); st++ {
			name, ok := registry.BlockNameByState(uint16(st))
			if !ok {
				continue
			}
			blockID, ok := registry.StaticEntryID("minecraft:block", name)
			if ok && registry.BlockInTag("minecraft:can_glide_through", blockID) {
				canGlideThroughTable[st] = true
			}
		}
	})
}

// isSlimeBlockState 报告方块状态是否为黏液块。
func (s *Server) isSlimeBlockState(state uint16) bool {
	initPhysicsBlockCache()
	return slimeBlockStateValid && state >= slimeBlockStateMin && state <= slimeBlockStateMax
}

// slimeBlockLandingBounce 返回玩家落在黏液块顶面时应反弹的垂直速度。
// impactVy 是本 tick 碰撞前的垂直速度（负值表示下落）；潜行不反弹
// （sneaking 由读循环写入，Tick 线程按最近一次上报值判定，与 refreshPlayerPose
// 读取潜行状态的约定一致）。
func (s *session) slimeBlockLandingBounce(w *world.World, x, y, z, impactVy float64) (float64, bool) {
	if w == nil || impactVy >= 0 || !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) || !finiteFloat(impactVy) {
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
	if w == nil || s.airborne.Load() || s.sneaking || !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return
	}
	top, surface, ok := w.SurfaceBelow(playerBox(x, y, z), 0.1)
	if !ok || !s.server.isSlimeBlockState(surface) {
		return
	}
	// 原版生物反弹系数是 1.0，但垂直 0.98 阻尼让实际反弹高度略低于落差，
	// 因此取落差作为上升预算的上界（近似）。
	if fall := s.loadFallStartY() - top; finiteFloat(fall) && fall > 0 {
		s.slimeBounceRise = fall
	}
}

// boxInPowderSnow 报告碰撞盒是否与细雪方块的立方体严格相交（原版
// Entity.checkInsideBlocks 对每个重叠细雪方块应用方块内效果；细雪没有碰撞
// 形状，SurfaceBelow 看不到它，摔落判定必须独立检测）。行列范围用
// entityBlockSpan（与 environmentInBox 的细雪计数口径一致，内收 1e-7）。
func boxInPowderSnow(w *world.World, box world.Box) bool {
	if w == nil {
		return false
	}
	x0, y0, z0, x1, y1, z1 := entityBlockSpan(box)
	for y := y0; y <= y1; y++ {
		if _, ok := world.SectionIndex(y); !ok {
			continue
		}
		for x := x0; x <= x1; x++ {
			for z := z0; z <= z1; z++ {
				if registry.IsPowderSnowState(w.BlockAtNoLoad(x, y, z)) {
					return true
				}
			}
		}
	}
	return false
}

// 石笋（stalagmite）摔落伤害。原版 1.21.11 PointedDripstoneBlock.fallOn
// （反编译类 efq 的 a(Level, BlockState, BlockPos, Entity, double)）只在
// vertical_direction=up 且 thickness=tip 时改用
//
//	entity.causeFallDamage(fallDistance + 2.5, 2.0F, stalagmite)
//
// 其他 pointed_dripstone 状态调用 super.fallOn 走普通摔落。2.5 是
// STALAGMITE_FALL_DISTANCE_OFFSET，2.0 是 STALAGMITE_FALL_DAMAGE_MODIFIER。
// 1.21.11 LivingEntity.calculateFallDamage（反编译类 chl）用 Mth.floor：
// floor((fallDistance + 1e-6 - safeFallDistance) × multiplier × fallDamageMultiplier)。
// 石笋尖因此从 1 格完整落差开始造成 1 点伤害；gmcs 的普通摔落路径仍是对
// 碎格落差取 ceil 的近似（与上述 floor 仅在碎格上可能相差 1 点）。
const (
	stalagmiteFallDistanceOffset = 2.5
	stalagmiteFallDamageModifier = 2.0
	// fallDamageEpsilon 是原版 calculateFallDamage 的浮点容差，保证整格
	// 落差按整格结算。
	fallDamageEpsilon = 1e-6
	// stalagmiteTipHeight 是朝上 tip 状态的碰撞形状顶面高度
	// （原版 PointedDripstoneBlock.SHAPE_TIP_UP 的 y 范围为 0–11，即 11/16）。
	stalagmiteTipHeight = 11.0 / 16.0
	// stalagmiteTipSupportGap 与 updateFallState 调用 SurfaceBelow 时的
	// 着地容差一致；stalagmiteTipTouchEpsilon 对应碰撞检测的贴面容差。
	stalagmiteTipSupportGap   = 0.1
	stalagmiteTipTouchEpsilon = 1e-3
)

// isStalagmiteTip 报告方块状态是否为会加成摔落伤害的石笋尖：
// pointed_dripstone、vertical_direction=up、thickness=tip。
func isStalagmiteTip(state uint16) bool {
	return r2204StalagmiteTipLUT()[state]
}

// stalagmiteTipBelow 返回玩家脚底容差内的石笋尖顶面高度与方块状态。
// gmcs 的方块形状表把 pointed_dripstone 当无碰撞装饰方块，普通 SurfaceBelow
// 看不到石笋尖；这里按原版 SHAPE_TIP_UP 的顶面（11/16）把它当作虚拟支撑面，
// 使客户端落在石笋尖上时服务端能报到与客户端一致的落地高度。方块列按玩家
// 中心所在列近似（石笋尖的水平形状比整方块窄，此处不复刻）。
func stalagmiteTipBelow(w *world.World, x, y, z float64) (float64, uint16, bool) {
	if w == nil || !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return 0, 0, false
	}
	blockX, blockZ := int(math.Floor(x)), int(math.Floor(z))
	topBlockY := int(math.Floor(y))
	for blockY := topBlockY - 1; blockY <= topBlockY; blockY++ {
		state := w.BlockAtNoLoad(blockX, blockY, blockZ)
		if !isStalagmiteTip(state) {
			continue
		}
		tipTop := float64(blockY) + stalagmiteTipHeight
		if tipTop >= y-stalagmiteTipSupportGap && tipTop <= y+stalagmiteTipTouchEpsilon {
			return tipTop, state, true
		}
	}
	return 0, 0, false
}

// stalagmiteFallDamage 返回原版石笋摔落伤害：
// floor((fallDistance + 2.5 + 1e-6 - 3.0) × 2.0)。
func stalagmiteFallDamage(fall float64) float32 {
	if !finiteFloat(fall) || fall <= 0 {
		return 0
	}
	damage := math.Floor((fall + stalagmiteFallDistanceOffset + fallDamageEpsilon - fallDamageThreshold) * stalagmiteFallDamageModifier)
	if !finiteFloat(damage) || damage < 0 {
		return 0
	}
	if damage > math.MaxFloat32 {
		return math.MaxFloat32
	}
	return float32(damage)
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
	level := soulSpeedLevel(s.inventory.Get(item.SlotFeet))
	if level <= 0 {
		return 0
	}
	// 原版 getBlockStateOn：取脚底支撑面方块（脚底 0.1 格以内的碰撞面）。
	_, surface, ok := w.SurfaceBelow(playerBox(x, y, z), 0.1)
	if !ok || !r2204SoulSpeedBlockLUT()[surface] {
		return 0
	}
	return level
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
	if dx == 0 && dz == 0 {
		return
	}
	switch s.gameModeID() {
	case uint8(config.GameModeCreative), uint8(config.GameModeSpectator):
		return
	}
	if s.soulSpeedLevelOn(w, x, y, z) <= 0 {
		return
	}
	distance := math.Sqrt(dx*dx + dz*dz)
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

var elytraItemID = sync.OnceValues(func() (int32, bool) {
	id, err := registry.ItemID("minecraft:elytra")
	return id, err == nil
})

func (s *session) wearingElytra() bool {
	// 物品栏只由会话读循环串行访问；Tick 线程必须读取装备快照，
	// 否则会与读循环里的背包修改形成数据竞争。
	id, ok := elytraItemID()
	return ok && s.equipmentSnapshot()[protocol.EquipmentChest].ItemID == id
}

// physicsVelocityLimit 是位置包换算出的单 tick 速度上界（格/tick）：客户端
// 在丢包/卡顿后一次上报多 tick 位移时，不允许把瞬时值放大成异常速度。
const physicsVelocityLimit = 10.0

// clampPhysicsVelocity 把位置包换算出的速度限制在 ±physicsVelocityLimit。
func clampPhysicsVelocity(value float64) float64 {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return 0
	}
	if math.Abs(value) > physicsVelocityLimit {
		return math.Copysign(physicsVelocityLimit, value)
	}
	return value
}

// recordPhysicsMove 从相邻两个位置包估算每 tick 速度向量（格/tick）。
// 垂直分量用于下落/撞地判定，水平分量是鞘翅滑翔补算的初值（原版
// updateFallFlyingMovement 迭代 deltaMovement，需要水平动量）。
// 仅由会话读循环调用。
func (s *session) recordPhysicsMove(prevX, prevY, prevZ, x, y, z float64, now time.Time) {
	ticks := 1.0
	s.physicsMu.Lock()
	if !s.lastPhysicsMove.IsZero() {
		ticks = math.Max(1, now.Sub(s.lastPhysicsMove).Seconds()*20)
		if ticks > 20 {
			ticks = 20
		}
	}
	s.verticalVelocity = clampPhysicsVelocity((y - prevY) / ticks)
	s.horizontalVelocityX = clampPhysicsVelocity((x - prevX) / ticks)
	s.horizontalVelocityZ = clampPhysicsVelocity((z - prevZ) / ticks)
	s.lastPhysicsMove = now
	s.physicsMu.Unlock()
}

// entityLandingGap 是“落在一个实体顶面”的高度容差（格）：与方块支撑面
// 检测（SurfaceBelow 的 0.1 格）一致，容纳客户端上报的浮点抖动。
const entityLandingGap = 0.1

// feetOnEntityTop 报告玩家碰撞盒底面是否贴在一个实体碰撞盒的顶面上：
// 脚底高度在实体顶面的 entityLandingGap 容差内，且水平范围与实体碰撞盒
// 相交（相触不算）。
func feetOnEntityTop(playerBounds, entityBounds world.Box) bool {
	top := entityBounds.MaxY
	if playerBounds.MinY < top-entityLandingGap || playerBounds.MinY > top+entityLandingGap {
		return false
	}
	return playerBounds.MinX < entityBounds.MaxX && playerBounds.MaxX > entityBounds.MinX &&
		playerBounds.MinZ < entityBounds.MaxZ && playerBounds.MaxZ > entityBounds.MinZ
}

// landedOnEntity 报告玩家当前是否落在同一维度的某个实体（玩家、生物或载具）
// 顶面上。玩家碰撞盒用 playerBox（0.6×1.8），生物碰撞盒用统一近似尺寸
// （mobBox：0.6×1.95），载具用 vehicleBox（船 1.375×0.5625、矿车 0.98×0.7）。
// 实体堆叠（玩家/生物上下叠在一起）时只要有任意一层顶面接住脚底即算落地，
// 因此 updateFallState 会把下落起点贴到当前高度（原版实体碰撞也会挡住下落，
// 落到底下那层之前的落差不再计入摔落伤害）。
// 仅由 updateFallState 调用（会话读循环或 Tick 的下落补算）。
func (s *session) landedOnEntity(x, y, z float64) bool {
	if s.server == nil {
		return false
	}
	box := playerBox(x, y, z)
	minTop := box.MinY - entityLandingGap
	maxTop := box.MinY + entityLandingGap
	dim := s.dimensionID()
	// 其他玩家的位置用 stateMu 保护，先在 entityMu 之外取好碰撞盒，避免
	// 锁嵌套（entityMu 下再读玩家状态）。
	for _, other := range s.server.playerSnapshot() {
		if other == nil || other == s || !other.isJoined() || other.isDead() {
			continue
		}
		if other.dimensionID() != dim {
			continue
		}
		ox, oy, oz, _, _ := other.playerPosition()
		if top := oy + 1.8; top < minTop || top > maxTop {
			continue
		}
		if feetOnEntityTop(box, playerBox(ox, oy, oz)) {
			return true
		}
	}
	s.server.entityMu.Lock()
	defer s.server.entityMu.Unlock()
	for _, m := range s.server.mobs {
		if m == nil || m.Dead || m.Dim != dim {
			continue
		}
		if top := m.Y + 1.95; top < minTop || top > maxTop {
			continue
		}
		if box.MinX < m.X+0.3 && box.MaxX > m.X-0.3 &&
			box.MinZ < m.Z+0.3 && box.MaxZ > m.Z-0.3 {
			return true
		}
	}
	for _, v := range s.server.vehicles {
		if v == nil || v.Dim != dim {
			continue
		}
		if feetOnEntityTop(box, vehicleBox(v)) {
			return true
		}
	}
	return false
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

// elytraVelocity 是滑翔速度向量（格/tick），对应原版 deltaMovement。
// elytraFallFlyingStep 在它上面迭代，因此服务端补算必须保存完整向量，
// 只保留垂直分量会丢掉“俯冲积累前向速度、抬头把前向速度换成高度”的行为。
type elytraVelocity struct {
	x, y, z float64
}

// elytraFallFlyingStep 复刻原版 LivingEntity.updateFallFlyingMovement：
// 输入当前速度 v，返回下一 tick 的速度（不是位移）。gravity 取
// session.playerGravity()（0.08；缓降 0.01，与原版 getEffectiveGravity 一致）。
//
//	look     = 视线单位向量（pitch>0 向下）
//	horizLook= hypot(look.x, look.z)
//	v.y     += gravity × (-1 + 0.75·cos²(pitch))
//	俯冲项   : v.y<0 时 d = v.y × -0.1 × cos²(pitch)，
//	           v += (look.x·d, d, look.z·d) / horizLook
//	抬头项   : pitch<0 时 lift = horizSpeed × -sin(pitch) × 0.04，
//	           v += (-look.x·lift, 3.2·lift, -look.z·lift) / horizLook
//	水平对齐 : v.xz += ((look.xz/horizLook) × horizSpeed - v.xz) × 0.1
//	末端阻力 : v ×= (0.99, 0.98, 0.99)
//
// horizSpeed 取迭代前的水平速率（原版在函数开头一次性取值）。
func elytraFallFlyingStep(v elytraVelocity, yaw, pitch float32, gravity float64) elytraVelocity {
	sinYaw, cosYaw := math.Sincos(float64(yaw) * math.Pi / 180)
	sinPitch, cosPitch := math.Sincos(float64(pitch) * math.Pi / 180)
	lookX := -sinYaw * cosPitch
	lookZ := cosYaw * cosPitch
	cosSquared := cosPitch * cosPitch
	horizLook := math.Sqrt(lookX*lookX + lookZ*lookZ)
	horizSpeed := math.Sqrt(v.x*v.x + v.z*v.z)
	out := elytraVelocity{
		x: v.x,
		y: v.y + gravity*(-1+elytraLevelGravityScale*cosSquared),
		z: v.z,
	}
	if horizLook > 0 {
		invHorizLook := 1.0 / horizLook
		// 俯冲：原版用加上重力之后的垂直分量判定，重新把下落转成沿视线的
		// 前向速度（d 的符号与 v.y 同号，因此 z 分量是加速而不是上升）。
		if out.y < 0 {
			dive := out.y * -elytraMomentumDamping * cosSquared
			out.x += lookX * dive * invHorizLook
			out.y += dive
			out.z += lookZ * dive * invHorizLook
		}
		// 抬头：只有已积累的水平速度能换成上升（原版乘 horizSpeed），因此
		// 从静止抬头不会起飞，与原版一致。
		if pitch < 0 {
			lift := horizSpeed * -sinPitch * elytraClimbAcceleration
			out.x -= lookX * lift * invHorizLook
			out.y += lift * elytraClimbLiftScale
			out.z -= lookZ * lift * invHorizLook
		}
		// 水平动量向视线方向对齐：保留速度大小的同时把方向拉向视线。
		out.x += (lookX*invHorizLook*horizSpeed - out.x) * elytraMomentumDamping
		out.z += (lookZ*invHorizLook*horizSpeed - out.z) * elytraMomentumDamping
	}
	out.x *= elytraHorizontalDrag
	out.y *= playerVerticalDrag
	out.z *= elytraHorizontalDrag
	return clampElytraVelocity(out)
}

// elytraFireworkBoost 施加一次原版滑翔烟花加速（见 elytraRocketBoost*）：
// 逐分量 v += look×0.1 + (look×1.5 - v)×0.5。
func elytraFireworkBoost(v, look elytraVelocity) elytraVelocity {
	boost := func(value, dir float64) float64 {
		if !finiteFloat(value) || !finiteFloat(dir) {
			return 0
		}
		return value + dir*elytraRocketBoostBase + (dir*elytraRocketBoostTarget-value)*elytraRocketBoostBlend
	}
	return elytraVelocity{
		x: boost(v.x, look.x),
		y: boost(v.y, look.y),
		z: boost(v.z, look.z),
	}
}

// clampElytraVelocity 把速度的每个分量限制在 ±elytraMaxSpeed，防止客户端
// 上报的异常速度在服务端补算中放大成无限位移。
func clampElytraVelocity(v elytraVelocity) elytraVelocity {
	clamp := func(value float64) float64 {
		if math.IsNaN(value) || math.IsInf(value, 0) {
			return 0
		}
		if value > elytraMaxSpeed {
			return elytraMaxSpeed
		}
		if value < -elytraMaxSpeed {
			return -elytraMaxSpeed
		}
		return value
	}
	return elytraVelocity{x: clamp(v.x), y: clamp(v.y), z: clamp(v.z)}
}

// tickPlayerGravity 在没有新位置包时推进玩家下落，并在明显偏离客户端
// 预测时发送位置回拉。由服务器 Tick goroutine 调用。
func (s *Server) tickPlayerGravity(players []*session) {
	// 冰霜行者霜冰的老化与融化：Tick 帧没有可用的方块计划刻分派点
	// （fireRedstoneTick 在 redstone.go，不处理霜冰），由本函数的每帧玩家
	// 遍历入口推进（见本文件“冰霜行者”段）。
	s.tickFrostWalkerIce(players)
	now := time.Now()
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() {
			continue
		}
		mode := player.gameModeID()
		if mode == uint8(config.GameModeCreative) || mode == uint8(config.GameModeSpectator) {
			continue
		}
		if player.mountedVehicle.Load() != 0 {
			continue
		}
		// updateFallState 在滑翔期间会清掉 airborne 标志以避免累计普通摔落
		// 伤害，因此滑翔状态本身也视为腾空；否则服务端只在第一 tick 补算。
		airborne := player.airborne.Load()
		glidingFlag := player.elytraGliding.Load()
		if !airborne && !glidingFlag {
			continue
		}
		gliding := glidingFlag && player.wearingElytra()
		if !airborne && !gliding {
			continue
		}
		player.stateMu.Lock()
		sleeping := player.sleeping
		player.stateMu.Unlock()
		if sleeping {
			continue
		}
		w := player.playerWorld()
		if w == nil {
			continue
		}
		player.physicsMu.Lock()
		recent := !player.lastPhysicsMove.IsZero() && now.Sub(player.lastPhysicsMove) < playerPhysicsIdle
		vy := player.verticalVelocity
		if !finiteFloat(vy) {
			vy = 0
			player.verticalVelocity = 0
		}
		player.physicsMu.Unlock()
		if recent {
			continue // 客户端持续上报位置，服务器不插值抢占
		}
		x, y, z, yaw, pitch := player.playerPosition()
		if !finitePose(x, y, z, yaw, pitch) {
			continue
		}
		// 气泡柱：正常游玩时原版客户端在本机按 BubbleColumnBlock 推动玩家
		// （灵魂沙上升、岩浆块下拽），服务端不重复施力；本函数只在客户端超过
		// playerPhysicsIdle 没有上报位置后才会走到这里，此时才由服务端补算。
		if inColumn, upward := bubbleColumnAt(w, x, y, z); inColumn {
			s.tickPlayerBubbleColumn(player, w, x, y, z, yaw, pitch, upward)
			continue
		}
		if feetInWater(w, x, y, z) || feetOnClimbableForPhysics(w, x, y, z, gliding) ||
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
			// 烟花推进由 tickElytraGlide 按原版火箭加速逐 tick 施加；被加速的
			// 客户端会持续发送位置包，命中上面的 playerPhysicsIdle 窗口而
			// 跳过这里，不会与服务端补算互相覆盖。
			s.tickElytraGlide(player, w, x, y, z, yaw, pitch)
			continue
		}
		vy = clampPhysicsVelocity((vy - player.playerGravity()) * playerVerticalDrag)
		// 落地反弹取碰撞前的垂直速度（原版 SlimeBlock.bounceUp 读的是
		// Entity.move 碰撞前的 deltaMovement）。
		impactVy := vy
		box := playerBox(x, y, z)
		dy := w.ClipMove(box, 1, vy)
		if !finiteFloat(dy) || math.Abs(dy) < 1e-9 {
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

// tickPlayerBubbleColumn 在客户端长时间没有上报位置时由服务端补算气泡柱对
// 玩家的推动：灵魂沙柱向上加速、岩浆柱向下加速，垂直速度限制在
// playerBubbleRiseMax / playerBubbleSinkMax。竖直位移用 ClipMove 裁剪，
// 撞到柱底岩浆块或头顶方块时速度清零。
//
// 气泡柱内不推进 updateFallState：原版气泡柱方块是水方块，落水会清零下落
// 距离，因此服务端补算也不累计摔落伤害（进入柱体前的下落状态仍由正常路径
// 结算）。
func (s *Server) tickPlayerBubbleColumn(player *session, w *world.World, x, y, z float64, yaw, pitch float32, upward bool) {
	if player == nil || w == nil || !finitePose(x, y, z, yaw, pitch) {
		return
	}
	player.physicsMu.Lock()
	vy := player.verticalVelocity
	player.physicsMu.Unlock()
	if !finiteFloat(vy) {
		vy = 0
	}
	if upward {
		vy = math.Min(playerBubbleRiseMax, vy+playerBubbleRiseAccel)
	} else {
		vy = math.Max(-playerBubbleSinkMax, vy-playerBubbleSinkAccel)
	}
	dy := w.ClipMove(playerBox(x, y, z), 1, vy)
	if !finiteFloat(dy) || dy != vy {
		// 撞到方块：速度清零，避免贴住后每 tick 反复累积。
		vy = 0
	}
	player.physicsMu.Lock()
	player.verticalVelocity = vy
	player.physicsMu.Unlock()
	if !finiteFloat(dy) || dy == 0 {
		return
	}
	newY := y + dy
	player.setPlayerPosition(x, newY, z, yaw, pitch)
	player.server.refreshPlayerPose(player)
	player.server.broadcastPlayerMove(player)
	if math.Abs(dy) > playerPhysicsSnap {
		player.resyncPosition()
	}
}

// tickElytraGlide 应用一次服务端滑翔补算：按原版 updateFallFlyingMovement
// 迭代速度（含烟花加速），再做逐轴 ClipMove 裁剪。三个轴都用滑翔姿态碰撞盒
// （0.6 高），避免无位置包期间穿墙，也避免站立碰撞盒把低矮通道误判成撞墙；
// 客户端恢复上报位置后位置仍以客户端为准。
func (s *Server) tickElytraGlide(player *session, w *world.World, x, y, z float64, yaw, pitch float32) {
	if player == nil || w == nil || !finitePose(x, y, z, yaw, pitch) {
		return
	}
	player.physicsMu.Lock()
	velocity := elytraVelocity{
		x: player.horizontalVelocityX,
		y: player.verticalVelocity,
		z: player.horizontalVelocityZ,
	}
	rocketTicks := player.elytraRocketTicks
	player.physicsMu.Unlock()
	if rocketTicks > 0 {
		// 烟花火箭寿命内逐 tick 施加原版加速（见 elytraFireworkBoost）。
		lookX, lookY, lookZ := elytraLookVector(yaw, pitch)
		velocity = elytraFireworkBoost(velocity, elytraVelocity{x: lookX, y: lookY, z: lookZ})
	}
	velocity = clampElytraVelocity(elytraFallFlyingStep(velocity, yaw, pitch, player.playerGravity()))
	dx := w.ClipMove(playerBoxHeight(x, y, z, elytraCollisionHeight), 0, velocity.x)
	dz := w.ClipMove(playerBoxHeight(x+dx, y, z, elytraCollisionHeight), 2, velocity.z)
	dy := w.ClipMove(playerBoxHeight(x+dx, y, z+dz, elytraCollisionHeight), 1, velocity.y)
	if !finiteFloat(dx) || !finiteFloat(dy) || !finiteFloat(dz) {
		return
	}
	// 撞墙：原版按“碰撞前水平速度 - 碰撞后水平速度”结算 fly_into_wall 伤害
	// （被挡住的期望速度仍算损失，因此不能直接用截断后的位移当速度）。
	lost := math.Sqrt(velocity.x*velocity.x+velocity.z*velocity.z) - math.Sqrt(dx*dx+dz*dz)
	if finiteFloat(lost) && lost > 1e-9 {
		s.applyElytraWallCrash(player, lost)
	}
	newX, newY, newZ := x+dx, y+dy, z+dz
	player.physicsMu.Lock()
	// 原版 move 之后 deltaMovement 就是截断后的实际位移，因此把实际位移
	// 存回速度状态；否则撞墙后下一 tick 会重复积累被挡住的速度。
	player.verticalVelocity = dy
	player.horizontalVelocityX = dx
	player.horizontalVelocityZ = dz
	if rocketTicks > 0 {
		player.elytraRocketTicks = rocketTicks - 1
	}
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

var cachedFlyIntoWallDamageType = sync.OnceValues(func() (int32, bool) {
	return registry.SyncEntryID("minecraft:damage_type", "minecraft:fly_into_wall")
})

// applyElytraWallCrash 在服务端滑翔补算检测到水平碰撞时结算撞墙伤害。
// 原版 LivingEntity.handleFallFlyingCollisions：lost = 碰撞前/后水平速度差，
// damage = lost×10-3（lost 不足 0.3 格/tick 时伤害非正），伤害类型
// minecraft:fly_into_wall，死亡消息 "%s experienced kinetic energy"。
var flyIntoWallDamageType = sync.OnceValues(func() (int32, bool) {
	return registry.SyncEntryID("minecraft:damage_type", "minecraft:fly_into_wall")
})

func (s *Server) applyElytraWallCrash(player *session, lostHorizontalSpeed float64) {
	if s == nil || player == nil || !finiteFloat(lostHorizontalSpeed) || lostHorizontalSpeed <= 0 {
		return
	}
	damage := float32(lostHorizontalSpeed*elytraWallCrashDamageScale - elytraWallCrashDamageBase)
	if !finiteFloat(float64(damage)) || damage <= 0 {
		return
	}
	damageTypeID, ok := cachedFlyIntoWallDamageType()
	if !ok {
		damageTypeID = s.fallDamageTypeID
	}
	s.damagePlayerWithMessage(player, damage, "kinetic energy", 0, damageTypeID, nil,
		"%s experienced kinetic energy")
}

// stopElytraGliding 结束服务端滑翔状态：清除滑翔标志、残余滑翔速度与烟花
// 加速，并把下落起点贴到当前高度。原版 stopFallFlying 只清共享标志，但
// gmcs 用 fallStartY 累计摔落，必须同时重置，否则会把滑翔段的高度算进
// 下一次落地伤害。
func (s *session) stopElytraGliding(y float64) {
	s.elytraGliding.Store(false)
	s.airborne.Store(false)
	s.physicsMu.Lock()
	s.fallStartY = y
	s.verticalVelocity = 0
	s.horizontalVelocityX = 0
	s.horizontalVelocityZ = 0
	s.elytraRocketTicks = 0
	s.physicsMu.Unlock()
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

// ---------------------------------------------------------------------------
// 冰霜行者（minecraft:frost_walker）
// ---------------------------------------------------------------------------
//
// 原版对照（1.21.11 服务端：FrostWalkerEnchantment.onEntityMoved 与
// FrostedIceBlock）：
//   - 只在实体 onGround 时触发；冻结半径 f = min(16, 2 + 等级)（I 级 3 格、
//     II 级 4 格）；候选格是脚部方块下方一层（冰面所在层）、水平 ±f 的闭区间；
//   - 候选格中心到实体脚部位置的 3D 距离必须 < f（BlockPos.closerToCenterThan）；
//   - 只有“上方是空气、且该格是水源（level=0）”的水会被冻成 age=0 的霜冰；
//     流动水、岩浆、上方被方块或流体遮挡的水都不受影响；
//   - 霜冰按方块光老化：方块光 > 11 - age 时立即融回水源；否则按计划刻
//     老化 age 0→3（每级 20–40 tick），age=3 融回水源；初始老化延迟 60–120 tick。
//
// 近似与限制（未与原版逐 tick 对齐，数值按原版常量换算，不声称完全一致）：
//   - 原版计划刻由区块的方块 tick 表驱动，gmcs 没有可用的方块计划刻分派点，
//     改为每个会话记录自己冻出的霜冰格、由 tickPlayerGravity 的每帧玩家遍历
//     入口推进（见 tickFrostWalkerIce）；玩家退出后其霜冰不再推进老化；
//   - 原版的光照融化走 randomTick（每方块每 tick 1/4096 概率），gmcs 没有
//     随机刻，改为在计划刻到期时按同一光照门槛立即融化（因此比原版慢半个
//     老化周期）；
//   - 原版 tick 里还有 nextInt(3) 与 meltNearby（相邻霜冰加速）分支，这里
//     简化为“到期即老化一级”；
//   - 冻结只在收到移动包时进行（原版每个 onGround tick 都会调用
//     onEntityMoved），因此站立不动不会重冻已融化的水面。
const (
	// frostWalkerMaxRadius 是冻结半径上限（原版 Math.min(16, 2 + 等级)）。
	frostWalkerMaxRadius = 16
	// frostWalkerIceMaxAge 是霜冰的最高老化等级（FrostedIceBlock.MAX_AGE）。
	frostWalkerIceMaxAge = 3
	// frostWalkerIceInitialDelayMin/Max 是新冻出霜冰的首次老化延迟
	// （原版 scheduleTick(pos, FROSTED_ICE, nextInt(60, 120))）。
	frostWalkerIceInitialDelayMin = 60
	frostWalkerIceInitialDelayMax = 120
	// frostWalkerIceStepMin/Max 是每级老化的延迟
	// （原版 slightlyMelt 的 scheduleTick(..., nextInt(20, 40))）。
	frostWalkerIceStepMin = 20
	frostWalkerIceStepMax = 40
	// frostWalkerIceLightBase 是霜冰融化的方块光基数（原版 11 - age）。
	frostWalkerIceLightBase = 11
	// frostWalkerIceTrackCapacity 是会话霜冰登记表的初始容量。
	frostWalkerIceTrackCapacity = 64
	// frostWalkerIceMaxEntries 是单会话霜冰登记表的最大条目数，防止无界增长。
	frostWalkerIceMaxEntries = 2048
)

// frostWalkerRadius 返回冰霜行者等级的冻结半径；无附魔返回 0。
func frostWalkerRadius(level int32) int {
	if level <= 0 {
		return 0
	}
	return min(frostWalkerMaxRadius, 2+int(level))
}

// frostWalkerCell 是候选冻结格的方块坐标。
type frostWalkerCell [3]int

// frostWalkerCandidateCells 按原版 BlockPos.betweenClosed 的遍历顺序
// （x 外层、y 中层、z 内层；y 只有脚部方块下方一层）返回格中心到脚部位置
// 3D 距离 < 冻结半径的候选格。level <= 0 时返回 nil。
func frostWalkerCandidateCells(level int32, x, y, z float64) []frostWalkerCell {
	radius := frostWalkerRadius(level)
	if radius <= 0 {
		return nil
	}
	iceY := int(math.Floor(y)) - 1
	baseX, baseZ := int(math.Floor(x)), int(math.Floor(z))
	limit := float64(radius) * float64(radius)
	dy3 := float64(iceY) + 0.5 - y
	dy3Sq := dy3 * dy3
	cells := make([]frostWalkerCell, 0, (2*radius+1)*(2*radius+1))
	for dx := -radius; dx <= radius; dx++ {
		cellX := baseX + dx
		dx3 := float64(cellX) + 0.5 - x
		dx3Sq := dx3*dx3 + dy3Sq
		for dz := -radius; dz <= radius; dz++ {
			cellZ := baseZ + dz
			dz3 := float64(cellZ) + 0.5 - z
			if dx3Sq+dz3*dz3 >= limit {
				continue
			}
			cells = append(cells, frostWalkerCell{cellX, iceY, cellZ})
		}
	}
	return cells
}

// frostedIceBlockName 是霜冰的方块名。
const frostedIceBlockName = "minecraft:frosted_ice"

var cachedFrostedIceRange = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	base, ok := registry.BlockStateIDs[frostedIceBlockName]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != frostedIceBlockName || int(r.End-r.Start) != frostWalkerIceMaxAge || base != r.Start {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

// frostedIceRangeOf 返回霜冰状态所属的连续区间，并校验派生 age 所需的布局前提：
// 区间正好 4 个状态（age 0–3）、默认状态是区间起点（age 0）。
// 霜冰不在 registry.BlockPropertyStates 中，没有属性匹配表可用，只能按
// “状态 − 区间起点”派生；前提不成立时返回 false（不猜测布局）。
func frostedIceRangeOf(state uint16) (registry.BlockStateRange, bool) {
	r, ok := cachedFrostedIceRange()
	if !ok || state < r.Start || state > r.End {
		return registry.BlockStateRange{}, false
	}
	return r, true
}

// frostedIceAgeOf 返回霜冰状态的老化等级（0–3）；非霜冰返回 false。
func frostedIceAgeOf(state uint16) (int, bool) {
	r, ok := cachedFrostedIceRange()
	if !ok || state < r.Start || state > r.End {
		return 0, false
	}
	return int(state - r.Start), true
}

// frostedIceStateOfAge 返回指定老化等级的霜冰状态。
func frostedIceStateOfAge(age int) (uint16, bool) {
	r, ok := cachedFrostedIceRange()
	if !ok || age < 0 || age > frostWalkerIceMaxAge {
		return 0, false
	}
	return r.Start + uint16(age), true
}

// frostWalkerFreezableAt 报告该位置能否被冰霜行者冻结：该格是水源（level=0）、
// 上方是空气且不含流体（原版 onEntityMoved 的 blocksWater 判定；含水方块
// waterlogged=true 视为上方有流体）。
func (s *Server) frostWalkerFreezableAt(w *world.World, x, y, z int) bool {
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	waterSrc, ok := waterSourceState()
	if !ok || w.BlockAtNoLoad(x, y, z) != waterSrc {
		return false
	}
	above := w.BlockAtNoLoad(x, y+1, z)
	return above == world.AirBlock && !registry.IsWaterloggedState(above)
}

// freezeFrostWalkerWater 把玩家周围的可冻结水源冻成 age=0 的霜冰并登记老化，
// 返回冻结的格数。onGround 是本次移动前的腾空状态（原版 onEntityMoved 只在
// onGround 时触发）。仅由会话读循环（移动包路径）调用。
func (s *Server) freezeFrostWalkerWater(player *session, w *world.World, x, y, z float64, onGround bool) int {
	if s == nil || player == nil || w == nil || !onGround || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) ||
		!finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return 0
	}
	level := frostWalkerLevel(player.inventory.Get(item.SlotFeet))
	if level <= 0 {
		return 0
	}
	ice, ok := frostedIceStateOfAge(0)
	if !ok {
		return 0
	}
	waterSrc, ok := waterSourceState()
	if !ok {
		return 0
	}
	radius := frostWalkerRadius(level)
	if radius <= 0 {
		return 0
	}
	iceY := int(math.Floor(y)) - 1
	if _, ok := world.SectionIndex(iceY); !ok {
		return 0
	}
	baseX, baseZ := int(math.Floor(x)), int(math.Floor(z))
	limit := float64(radius) * float64(radius)
	dy3 := float64(iceY) + 0.5 - y
	dy3Sq := dy3 * dy3
	dim := player.dimensionID()
	frozen := 0
	for dx := -radius; dx <= radius; dx++ {
		cellX := baseX + dx
		dx3 := float64(cellX) + 0.5 - x
		dx3Sq := dx3*dx3 + dy3Sq
		for dz := -radius; dz <= radius; dz++ {
			cellZ := baseZ + dz
			dz3 := float64(cellZ) + 0.5 - z
			if dx3Sq+dz3*dz3 >= limit {
				continue
			}
			if w.BlockAtNoLoad(cellX, iceY, cellZ) != waterSrc {
				continue
			}
			above := w.BlockAtNoLoad(cellX, iceY+1, cellZ)
			if above != world.AirBlock || registry.IsWaterloggedState(above) {
				continue
			}
			if !w.SetBlock(cellX, iceY, cellZ, ice) {
				continue
			}
			s.broadcastBlockUpdate(dim, cellX, iceY, cellZ, int32(ice))
			player.trackFrostWalkerIce(containerKey{dim: dim, x: cellX, y: iceY, z: cellZ},
				s.randIntBetween(frostWalkerIceInitialDelayMin, frostWalkerIceInitialDelayMax))
			frozen++
		}
	}
	return frozen
}

// trackFrostWalkerIce 登记一个刚冻出的霜冰格及其下一次老化检查的延迟。
// 读循环（移动包）与 Tick 线程通过 frostWalkerMu 串行访问登记表。
func (s *session) trackFrostWalkerIce(key containerKey, delay int32) {
	s.frostWalkerMu.Lock()
	if s.frostWalkerIce == nil {
		s.frostWalkerIce = make(map[containerKey]int32, frostWalkerIceTrackCapacity)
	}
	if _, exists := s.frostWalkerIce[key]; !exists && len(s.frostWalkerIce) >= frostWalkerIceMaxEntries {
		s.frostWalkerMu.Unlock()
		return
	}
	s.frostWalkerIce[key] = delay
	s.r2009HasFrostWalkerIce.Store(true)
	s.frostWalkerMu.Unlock()
}

// trackFrostWalkerIceCount 返回当前登记（仍在老化）的霜冰格数；测试与诊断用。
func (s *session) trackFrostWalkerIceCount() int {
	if !s.r2009HasFrostWalkerIce.Load() {
		return 0
	}
	s.frostWalkerMu.Lock()
	count := len(s.frostWalkerIce)
	s.frostWalkerMu.Unlock()
	return count
}

// tickFrostWalkerIce 推进全部玩家登记的霜冰老化（原版 FrostedIceBlock 计划刻）。
// 由 tickPlayerGravity 在每帧玩家遍历入口调用一次。
func (s *Server) tickFrostWalkerIce(players []*session) {
	for _, player := range players {
		if player == nil {
			continue
		}
		player.advanceFrostWalkerIce(s)
	}
	s.advanceServerFrostedIce()
}

// frostedIceTickRecord 是持久化的冰霜行者霜冰老化计划刻。
type frostedIceTickRecord struct {
	Dimension string `json:"dimension"`
	X         int    `json:"x"`
	Y         int    `json:"y"`
	Z         int    `json:"z"`
	Remaining int32  `json:"remaining"`
}

const serverFrostedIceMaxEntries = 8192

func (s *Server) trackServerFrostedIce(key containerKey, delay int32) {
	if delay <= 0 {
		delay = 1
	}
	s.frostedIceMu.Lock()
	if s.frostedIceTicks == nil {
		s.frostedIceTicks = make(map[containerKey]int32)
	}
	if _, exists := s.frostedIceTicks[key]; !exists && len(s.frostedIceTicks) >= serverFrostedIceMaxEntries {
		s.frostedIceMu.Unlock()
		return
	}
	s.frostedIceTicks[key] = delay
	s.frostedIceMu.Unlock()
}

func (s *Server) advanceServerFrostedIce() {
	var dueBuf [16]containerKey
	due := dueBuf[:0]
	s.frostedIceMu.Lock()
	if len(s.frostedIceTicks) == 0 {
		s.frostedIceMu.Unlock()
		return
	}
	for key, remaining := range s.frostedIceTicks {
		remaining--
		if remaining > 0 {
			s.frostedIceTicks[key] = remaining
			continue
		}
		due = append(due, key)
	}
	s.frostedIceMu.Unlock()
	if len(due) == 0 {
		return
	}
	var nextBuf [16]int32
	nexts := nextBuf[:0]
	for _, key := range due {
		nexts = append(nexts, s.ageFrostWalkerIce(key))
	}
	s.frostedIceMu.Lock()
	for i, key := range due {
		if next := nexts[i]; next > 0 {
			s.frostedIceTicks[key] = next
		} else {
			delete(s.frostedIceTicks, key)
		}
	}
	s.frostedIceMu.Unlock()
}

// snapshotFrostedIceTicks 合并服务端与全部在线玩家登记的霜冰老化计划刻以便持久化。
func (s *Server) snapshotFrostedIceTicks() []frostedIceTickRecord {
	var merged map[containerKey]int32
	s.frostedIceMu.Lock()
	if len(s.frostedIceTicks) > 0 {
		merged = make(map[containerKey]int32, len(s.frostedIceTicks))
		for key, rem := range s.frostedIceTicks {
			if rem > 0 {
				merged[key] = rem
			}
		}
	}
	s.frostedIceMu.Unlock()
	for _, player := range s.playerSnapshot() {
		if player == nil || !player.r2009HasFrostWalkerIce.Load() {
			continue
		}
		player.frostWalkerMu.Lock()
		for key, rem := range player.frostWalkerIce {
			if rem > 0 {
				if merged == nil {
					merged = make(map[containerKey]int32, len(player.frostWalkerIce))
				}
				if prev, ok := merged[key]; !ok || rem < prev {
					merged[key] = rem
				}
			}
		}
		player.frostWalkerMu.Unlock()
	}
	if len(merged) == 0 {
		return nil
	}
	out := make([]frostedIceTickRecord, 0, len(merged))
	for key, rem := range merged {
		out = append(out, frostedIceTickRecord{
			Dimension: key.dim.Name(),
			X:         key.x,
			Y:         key.y,
			Z:         key.z,
			Remaining: rem,
		})
	}
	return out
}

// restoreFrostedIceTicks 从存档恢复霜冰老化计划刻至服务端队列。
func (s *Server) restoreFrostedIceTicks(records []frostedIceTickRecord) {
	for _, rec := range records {
		dim, ok := world.ParseDimension(rec.Dimension)
		if !ok || rec.Remaining <= 0 {
			continue
		}
		s.trackServerFrostedIce(containerKey{dim: dim, x: rec.X, y: rec.Y, z: rec.Z}, rec.Remaining)
	}
}

// advanceFrostWalkerIce 递减该玩家登记表里每个霜冰格的延迟，到期格逐个结算。
// 到期格在锁外结算（结算会写方块/广播/刷新光照，不应持有会话锁）。
func (s *session) advanceFrostWalkerIce(server *Server) {
	if !s.r2009HasFrostWalkerIce.Load() {
		return
	}
	var dueBuf [16]containerKey
	due := dueBuf[:0]
	s.frostWalkerMu.Lock()
	if len(s.frostWalkerIce) == 0 {
		s.r2009HasFrostWalkerIce.Store(false)
		s.frostWalkerMu.Unlock()
		return
	}
	for key, remaining := range s.frostWalkerIce {
		remaining--
		if remaining > 0 {
			s.frostWalkerIce[key] = remaining
			continue
		}
		due = append(due, key)
	}
	s.frostWalkerMu.Unlock()
	if len(due) == 0 {
		return
	}
	var nextBuf [16]int32
	nexts := nextBuf[:0]
	for _, key := range due {
		nexts = append(nexts, server.ageFrostWalkerIce(key))
	}
	s.frostWalkerMu.Lock()
	for i, key := range due {
		if next := nexts[i]; next > 0 {
			s.frostWalkerIce[key] = next
		} else {
			delete(s.frostWalkerIce, key)
		}
	}
	if len(s.frostWalkerIce) == 0 {
		s.r2009HasFrostWalkerIce.Store(false)
	}
	s.frostWalkerMu.Unlock()
}

// ageFrostWalkerIce 结算一个到期霜冰格，返回下一次检查的延迟（0 表示不再跟踪：
// 方块已不是霜冰，或已融回水源）。
//
// 方块光 > 11 - age 时老化一级；age 3 融回水源（原版 FrostedIceBlock.tick 的
// slightlyMelt / melt）；光照不足时按 frostWalkerIceRetryMin–Max 重试。
var waterSourceState = sync.OnceValues(func() (uint16, bool) {
	return fluidSourceState(waterBlockName)
})

func (s *Server) ageFrostWalkerIce(key containerKey) int32 {
	w := s.worldFor(key.dim)
	if w == nil {
		return 0
	}
	state := w.BlockAtNoLoad(key.x, key.y, key.z)
	age, ok := frostedIceAgeOf(state)
	if !ok {
		return 0
	}
	if int(w.LightAt(key.x, key.y, key.z, false)) <= frostWalkerIceLightBase-age {
		return s.randIntBetween(frostWalkerIceStepMin, frostWalkerIceStepMax)
	}
	if age >= frostWalkerIceMaxAge {
		water, ok := waterSourceState()
		if !ok || !w.SetBlock(key.x, key.y, key.z, water) {
			return 0
		}
		s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(water))
		return 0
	}
	next, ok := frostedIceStateOfAge(age + 1)
	if !ok || !w.SetBlock(key.x, key.y, key.z, next) {
		return 0
	}
	s.broadcastBlockUpdate(key.dim, key.x, key.y, key.z, int32(next))
	return s.randIntBetween(frostWalkerIceStepMin, frostWalkerIceStepMax)
}

// canGlideThroughBlock 报告方块是否属于 1.21.11 #minecraft:can_glide_through 标签
// （普通藤蔓、缠怨藤、垂泪藤、洞穴藤蔓）：鞘翅滑翔穿过这类方块时不中断滑翔。
func canGlideThroughBlock(state uint16) bool {
	initPhysicsBlockCache()
	return canGlideThroughTable[state]
}

// feetOnClimbableForPhysics 在滑翔状态下放行 #minecraft:can_glide_through 方块。
func feetOnClimbableForPhysics(w *world.World, x, y, z float64, gliding bool) bool {
	if !feetOnClimbable(w, x, y, z) {
		return false
	}
	if !gliding {
		return true
	}
	state := w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))
	return !canGlideThroughBlock(state)
}
