//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// Phase 5.3：1.21.11 长矛（minecraft:spears）使用判定与 SpearUseGoal。
//
// 依据 1.21.11 数据包/反编译核对：
//   - 长矛物品带 consumable（delay_ticks 约 8–15 tick、forward_movement=0.38、
//     damage_multiplier 随材质）、攻击属性与 #minecraft:spears 标签；
//   - 玩家与生物共用“前方锥形 + 距离 + 视线”命中判定、攻击冷却与骑乘分支；
//   - 材质决定基础伤害/攻速与蓄力延迟（见 spearChargeTicks）；
//   - 副作用统一通过 pendingAttack / 现有 damage 路径结算。
//
// 已知近似：未实现客户端侧前冲位移与 lunge 附魔击退动画，仅保留服务端
// 距离/蓄力/冷却/骑乘/命中判定与伤害；骑乘状态允许正常 spear 攻击（不要求
// 下坐骑），与 1.21.11 doq 的 dismount_conditions 语义保持同向。

const (
	spearTagName             = "minecraft:spears"
	spearAttackReach         = 4.5
	spearCreativeAttackReach = 6.5
	spearForwardMovement     = 0.38
	spearMinChargeTicks      = 10
)

func isSpearStack(stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	if registry.ItemInTag(spearTagName, stack.ItemID) {
		return true
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return false
	}
	switch name {
	case "minecraft:wooden_spear", "minecraft:stone_spear", "minecraft:copper_spear",
		"minecraft:iron_spear", "minecraft:golden_spear", "minecraft:diamond_spear",
		"minecraft:netherite_spear":
		return true
	}
	return false
}

func spearAttackDamage(stack item.Stack) float32 {
	if stack.IsEmpty() {
		return 1
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return 1
	}
	stats, ok := registry.ItemCombatStats[name]
	if !ok {
		return 1
	}
	return 1 + stats.AttackDamage
}

func spearCooldownTicks(stack item.Stack) int {
	if stack.IsEmpty() {
		return 20
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return 20
	}
	stats, ok := registry.ItemCombatStats[name]
	if !ok {
		return 20
	}
	speed := 4 + stats.AttackSpeed
	if speed <= 0 {
		return 40
	}
	ticks := int(math.Round(20 / float64(speed)))
	if ticks < 1 {
		ticks = 1
	}
	return ticks
}

// spearChargeTicks 返回长矛使用蓄力延迟（原版 consumable delay_ticks 近似）。
func spearChargeTicks(stack item.Stack) int {
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return spearMinChargeTicks
	}
	switch name {
	case "minecraft:wooden_spear":
		return 15
	case "minecraft:stone_spear":
		return 14
	case "minecraft:copper_spear":
		return 13
	case "minecraft:iron_spear":
		return 12
	case "minecraft:golden_spear":
		return 14
	case "minecraft:diamond_spear":
		return 10
	case "minecraft:netherite_spear":
		return 8
	}
	return spearMinChargeTicks
}

func spearReachForMob(*mob) float64 { return spearAttackReach }

// spearTargetInCone 是玩家/生物共用的长矛命中几何判定：目标位于前方
// ±60° 锥形（dot >= 0.5）且距离不超过 reach。
func spearTargetInCone(srcX, srcY, srcZ, dirX, dirY, dirZ, tx, ty, tz, reach float64) bool {
	dx, dy, dz := tx-srcX, ty-srcY, tz-srcZ
	distanceSq := dx*dx + dy*dy + dz*dz
	if distanceSq > reach*reach {
		return false
	}
	if distanceSq < 1e-9 {
		return true
	}
	distance := math.Sqrt(distanceSq)
	dot := (dx*dirX + dy*dirY + dz*dirZ) / distance
	return dot >= 0.5
}

// goalSpearUse 是通用的生物 SpearUseGoal：主手持长矛且 followRange 内有目标时
// 靠近并在长矛距离内按冷却攻击；目标丢失/换手立即停止。所有攻击通过
// aiQueues.attacks 排队；骑乘（m.Passenger != nil）时原地瞄准攻击/不追击。
type goalSpearUse struct{}

func (*goalSpearUse) Priority() int                   { return 0 }
func (*goalSpearUse) Flags() goalFlags                { return goalMove | goalLook | goalJump }
func (*goalSpearUse) CanUse(ctx *aiContext) bool      { return spearGoalCanUse(ctx) }
func (*goalSpearUse) CanContinue(ctx *aiContext) bool { return spearGoalCanUse(ctx) }
func (*goalSpearUse) Stop(*aiContext)                 {}
func (*goalSpearUse) Start(ctx *aiContext)            { spearGoalTick(ctx) }
func (*goalSpearUse) Tick(ctx *aiContext)             { spearGoalTick(ctx) }

func spearGoalCanUse(ctx *aiContext) bool {
	if ctx == nil || ctx.m == nil || ctx.m.Dead || ctx.m.NoAI {
		return false
	}
	if !isSpearStack(ctx.m.Equipment[protocol.EquipmentMainHand]) {
		return false
	}
	return ctx.senses.nearest != nil && ctx.senses.nearestDistance <= ctx.stats.followRange
}

func spearGoalTick(ctx *aiContext) {
	m := ctx.m
	nearest := ctx.senses.nearest
	if nearest == nil {
		finishBrainAction(ctx, false, false)
		return
	}
	stack := m.Equipment[protocol.EquipmentMainHand]
	px, py, pz, _, _ := nearest.playerPosition()
	dirX, dirY, dirZ := px-m.X, (py+1)-(m.Y+mobEyeHeight), pz-m.Z
	dist := math.Sqrt(dirX*dirX + dirY*dirY + dirZ*dirZ)
	if dist > 1e-6 {
		dirX, dirY, dirZ = dirX/dist, dirY/dist, dirZ/dist
	}
	reach := spearReachForMob(m)
	inCone := spearTargetInCone(m.X, m.Y+mobEyeHeight, m.Z, dirX, dirY, dirZ, px, py+1, pz, reach)
	clear := inCone && attackPathClear(ctx.w, m.X, m.Y+mobEyeHeight, m.Z, px, py+mobEyeHeight, pz)
	riding := m.Passenger != nil
	attempted, moved := false, false
	if clear {
		m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = spearCooldownTicks(stack)
			ctx.q.attacks = append(ctx.q.attacks, pendingAttack{
				mobID: m.ID, dim: m.Dim, player: nearest, damage: spearAttackDamage(stack),
				name: "a spear", kind: m.Kind, x: m.X, y: m.Y, z: m.Z, source: m,
			})
		}
	} else if !riding {
		attempted = true
		moved = ctx.s.navigateMob(ctx.w, m, px, py, pz, ctx.stats.walkSpeed)
	}
	finishBrainAction(ctx, attempted, moved)
}

// firePlayerSpear 结算玩家释放长矛：蓄力达到材料延迟后，在共享锥形/距离/
// 视线判定中选择最近目标并造成伤害；受物品攻击速度冷却限制。支持步行与
// 骑乘状态（骑乘期间不要求下坐骑）。
func (s *Server) firePlayerSpear(player *session) {
	if player == nil || !player.spearCharging || s == nil {
		return
	}
	stack := player.inventory.Get(player.spearSlot)
	if !isSpearStack(stack) {
		return
	}
	if !player.spearCooldownUntil.IsZero() && time.Now().Before(player.spearCooldownUntil) {
		return
	}
	elapsed := time.Since(player.spearStart)
	if elapsed < time.Duration(spearChargeTicks(stack))*50*time.Millisecond {
		return
	}
	px, py, pz, yaw, pitch := player.playerPosition()
	dirX, dirY, dirZ := elytraLookVector(yaw, pitch)
	reach := spearAttackReach
	if player.gameModeID() == 1 { // config.GameModeCreative
		reach = spearCreativeAttackReach
	}
	w := s.worldFor(player.dimensionID())
	eyeY := py + player.eyeHeight()
	var target *mob
	best := math.MaxFloat64
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != player.dimensionID() {
			continue
		}
		if !spearTargetInCone(px, eyeY, pz, dirX, dirY, dirZ, m.X, m.Y+mobEyeHeight, m.Z, reach) {
			continue
		}
		if !attackPathClear(w, px, eyeY, pz, m.X, m.Y+mobEyeHeight, m.Z) {
			continue
		}
		dx, dy, dz := m.X-px, m.Y+1-eyeY, m.Z-pz
		d := dx*dx + dy*dy + dz*dz
		if d < best {
			best, target = d, m
		}
	}
	if target == nil {
		s.entityMu.Unlock()
		return
	}
	var env mobEnvironment
	applied := s.damageMob(target, spearAttackDamage(stack), s.playerAttackDamageTypeID, &env)
	tx, tz, tid := target.X, target.Z, target.ID
	s.entityMu.Unlock()
	if !applied {
		return
	}
	player.lastAttackEntityID.Store(tid)
	player.lastAttackAt.Store(s.worldAge.Load())
	player.resetAttackCharge()
	player.spearCooldownUntil = time.Now().Add(time.Duration(spearCooldownTicks(stack)) * 50 * time.Millisecond)
	player.spearCharging = true // releaseUseItem 的 cancelUseItem 会清理
	s.broadcastSwing(player, 0)
	if sound, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:item.spear.hit"); ok {
		s.broadcastToNearby(player.dimensionID(),
			protocol.EncodeSoundEffect(sound, protocol.SoundCategoryPlayer, tx, py, tz, 1, 1, 0),
			tx, tz, s.playerSnapshot())
	}
	for _, packet := range env.packets {
		s.broadcastToNearby(player.dimensionID(), packet, tx, tz, s.playerSnapshot())
	}
}
