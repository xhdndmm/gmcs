//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"slices"
	"sort"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 1.21.11 长矛（minecraft:spears）核心战斗闭环：
//   - 武器数据组件驱动（minecraft:attack_range / kinetic_weapon / piercing_weapon /
//     damage_type / minimum_attack_charge / swing_animation / use_effects），支持单物品组件覆盖
//     与七种材料默认配置表回退；
//   - 刺击（Jab）：按材料分档冷却、射线/锥形多目标穿透命中，带 Lunge 1–3 级附魔时触发水平推进、
//     饥饿消耗、耐久损耗与挥动动画/音效；
//   - 冲锋（Charge）：蓄力达到延迟后持续按相对速度结算多段伤害、击退与击落骑手，并同步客户端前冲位移；
//   - 生物 SpearUseGoal：持矛生物（猪灵、僵尸猪灵、尸壳等）按长矛攻击距离与冷却靠近/冲锋攻击。

const (
	spearTagName             = "minecraft:spears"
	spearAttackReach         = 4.5
	spearCreativeAttackReach = 6.5
	spearForwardMovement     = 0.38
	spearMinChargeTicks      = 10
	spearLungeMinFood        = 6
	spearLungeBaseSpeed      = 0.458
	spearMaxChargeDamage     = 100.0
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

// spearCooldownTicks 返回长矛按材料分档的刺击冷却（tick）。
func spearCooldownTicks(stack item.Stack) int {
	if stack.IsEmpty() {
		return 20
	}
	if sa, present, ok := stack.SwingAnimation(); present && ok && sa.Duration > 0 {
		const maxSpearCooldownTicks = 1200
		if sa.Duration > maxSpearCooldownTicks {
			return maxSpearCooldownTicks
		}
		return int(sa.Duration)
	}
	if profile, ok := registry.DefaultSpearWeaponProfile(stack.ItemID); ok && profile.SwingDuration > 0 {
		return int(profile.SwingDuration)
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

// spearChargeTicks 返回长矛冲锋蓄力延迟（优先读取 minecraft:kinetic_weapon.delay_ticks）。
func spearChargeTicks(stack item.Stack) int {
	if kw, present, ok := stack.KineticWeapon(); present && ok && kw.DelayTicks > 0 {
		return int(kw.DelayTicks)
	}
	if profile, ok := registry.DefaultSpearWeaponProfile(stack.ItemID); ok && profile.ChargeDelayTicks > 0 {
		return int(profile.ChargeDelayTicks)
	}
	return spearMinChargeTicks
}

func effectiveSpearAttackRange(stack item.Stack) item.AttackRange {
	if ar, present, ok := stack.AttackRange(); present && ok {
		return ar
	}
	if p, ok := registry.DefaultSpearWeaponProfile(stack.ItemID); ok {
		return item.AttackRange{
			MinRange:         p.MinReach,
			MaxRange:         p.MaxReach,
			MinCreativeRange: p.MinCreativeReach,
			MaxCreativeRange: p.MaxCreativeReach,
			HitboxMargin:     p.HitboxMargin,
			MobFactor:        p.MobFactor,
		}
	}
	return item.AttackRange{
		MinRange:         0,
		MaxRange:         spearAttackReach,
		MinCreativeRange: 0,
		MaxCreativeRange: spearCreativeAttackReach,
		HitboxMargin:     0.125,
		MobFactor:        0.5,
	}
}

func effectiveSpearKineticWeapon(stack item.Stack) item.KineticWeapon {
	if kw, present, ok := stack.KineticWeapon(); present && ok {
		return kw
	}
	if p, ok := registry.DefaultSpearWeaponProfile(stack.ItemID); ok {
		return item.KineticWeapon{
			ContactCooldownTicks: p.ContactCooldownTicks,
			DelayTicks:           p.ChargeDelayTicks,
			DismountConditions: &item.KineticWeaponCondition{
				MaxDurationTicks: p.DismountMaxTicks,
				MinSpeed:         p.DismountMinSpeed,
			},
			KnockbackConditions: &item.KineticWeaponCondition{
				MaxDurationTicks: p.KnockbackMaxTicks,
				MinSpeed:         p.KnockbackMinSpeed,
			},
			DamageConditions: &item.KineticWeaponCondition{
				MaxDurationTicks: p.DamageMaxTicks,
				MinRelativeSpeed: p.DamageMinRelSpeed,
			},
			ForwardMovement:  p.ForwardMovement,
			DamageMultiplier: p.DamageMultiplier,
			Sound:            "minecraft:item.spear.use",
			HitSound:         "minecraft:item.spear.hit",
		}
	}
	return item.KineticWeapon{
		ContactCooldownTicks: 10,
		DelayTicks:           spearMinChargeTicks,
		ForwardMovement:      spearForwardMovement,
		DamageMultiplier:     1.0,
	}
}

func effectiveSpearPiercingWeapon(stack item.Stack) item.PiercingWeapon {
	if pw, present, ok := stack.PiercingWeapon(); present && ok {
		return pw
	}
	if p, ok := registry.DefaultSpearWeaponProfile(stack.ItemID); ok {
		return item.PiercingWeapon{
			DealsKnockback: p.PiercingKnockback,
			Dismounts:      p.PiercingDismounts,
			Sound:          "minecraft:item.spear.attack",
			HitSound:       "minecraft:item.spear.hit",
		}
	}
	return item.PiercingWeapon{DealsKnockback: true}
}

func effectiveSpearUseEffects(stack item.Stack) item.UseEffects {
	if ue, present, ok := stack.UseEffects(); present && ok {
		return ue
	}
	if p, ok := registry.DefaultSpearWeaponProfile(stack.ItemID); ok {
		return item.UseEffects{
			CanSprint:          p.CanSprintWhileUsing,
			InteractVibrations: p.InteractVibrations,
			SpeedMultiplier:    p.UseSpeedMultiplier,
		}
	}
	return item.UseEffects{CanSprint: false, InteractVibrations: true, SpeedMultiplier: 0.2}
}

func spearDamageTypeID(s *Server, stack item.Stack) int32 {
	if name, present, ok := stack.DamageType(); present && ok {
		if id, found := registry.SyncEntryID("minecraft:damage_type", name); found {
			return id
		}
	}
	if p, ok := registry.DefaultSpearWeaponProfile(stack.ItemID); ok && p.DamageType != "" {
		if id, found := registry.SyncEntryID("minecraft:damage_type", p.DamageType); found {
			return id
		}
	}
	return s.playerAttackDamageTypeID
}

// spearTriggersSculkVibration 报告使用长矛是否应触发幽匿振动：
// 1.21.11 长矛默认 minecraft:use_effects.interact_vibrations=false。
func spearTriggersSculkVibration(stack item.Stack) bool {
	return effectiveSpearUseEffects(stack).InteractVibrations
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

func spearTargetInRange(srcX, srcY, srcZ, dirX, dirY, dirZ, tx, ty, tz, minReach, maxReach float64) (float64, bool) {
	dx, dy, dz := tx-srcX, ty-srcY, tz-srcZ
	distSq := dx*dx + dy*dy + dz*dz
	if distSq > maxReach*maxReach {
		return 0, false
	}
	if distSq < minReach*minReach {
		return 0, false
	}
	if distSq < 1e-9 {
		return 0, true
	}
	dist := math.Sqrt(distSq)
	dot := (dx*dirX + dy*dirY + dz*dirZ) / dist
	return dist, dot >= 0.5
}

func horizontalForwardVector(yaw float32) (float64, float64) {
	yawRad := float64(yaw) * math.Pi / 180
	return -math.Sin(yawRad), math.Cos(yawRad)
}

// syncSpearForwardMotion 向客户端同步长矛前冲水平位移（SetEntityMotion）。
func (s *Server) syncSpearForwardMotion(player *session, forwardMovement float32) bool {
	if player == nil || !finiteFloat(float64(forwardMovement)) || forwardMovement <= 0 {
		return false
	}
	const maxSpearForwardMovement = 4.0
	if forwardMovement > maxSpearForwardMovement {
		forwardMovement = maxSpearForwardMovement
	}
	_, _, _, yaw, _ := player.playerPosition()
	hx, hz := horizontalForwardVector(yaw)
	player.tryWrite(protocol.EncodeEntityVelocity(
		player.entityID,
		hx*float64(forwardMovement),
		0,
		hz*float64(forwardMovement),
	))
	return true
}

type r1707SpearSoundIDs struct {
	lunge    [3]int32
	lungeOK  [3]bool
	attack   int32
	attackOK bool
	hit      int32
	hitOK    bool
}

var r1707SpearSounds = sync.OnceValue(func() r1707SpearSoundIDs {
	var out r1707SpearSoundIDs
	names := [3]string{
		"minecraft:item.spear.lunge_1",
		"minecraft:item.spear.lunge_2",
		"minecraft:item.spear.lunge_3",
	}
	for i, name := range names {
		out.lunge[i], out.lungeOK[i] = registry.StaticEntryID("minecraft:sound_event", name)
	}
	out.attack, out.attackOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.spear.attack")
	out.hit, out.hitOK = registry.StaticEntryID("minecraft:sound_event", "minecraft:item.spear.hit")
	return out
})

func r1707SpearSoundID(name string) (int32, bool) {
	sounds := r1707SpearSounds()
	switch name {
	case "minecraft:item.spear.attack":
		return sounds.attack, sounds.attackOK
	case "minecraft:item.spear.hit":
		return sounds.hit, sounds.hitOK
	case "minecraft:item.spear.lunge_1":
		return sounds.lunge[0], sounds.lungeOK[0]
	case "minecraft:item.spear.lunge_2":
		return sounds.lunge[1], sounds.lungeOK[1]
	case "minecraft:item.spear.lunge_3":
		return sounds.lunge[2], sounds.lungeOK[2]
	}
	return registry.StaticEntryID("minecraft:sound_event", name)
}

// applySpearLunge 结算 1.21.11 Lunge 附魔（1–3 级）：
// 仅步行/非骑乘/非滑翔/非飞行且饥饿值 >= 6（创造模式豁免）时生效；
// 向前水平推进、消耗 level 点饥饿值、扣除 1 点耐久（受耐久附魔减免）并广播挥动与音效。
func (s *Server) applySpearLunge(player *session, slot int, stack item.Stack) bool {
	if player == nil || s == nil || !isSpearStack(stack) {
		return false
	}
	level := enchantLevel(stack, enchants().lunge)
	if level <= 0 {
		return false
	}
	if level > 3 {
		level = 3
	}
	if player.mountedVehicle.Load() != 0 || player.elytraGliding.Load() || player.flying.Load() {
		return false
	}
	creative := player.gameModeID() == uint8(config.GameModeCreative)
	var health float32
	var food int32
	var sat float32
	if !creative {
		player.stateMu.Lock()
		if player.food < spearLungeMinFood {
			player.stateMu.Unlock()
			return false
		}
		player.food -= int32(level)
		if player.food < 0 {
			player.food = 0
		}
		health, food, sat = player.health, player.food, player.saturation
		player.stateMu.Unlock()
		player.tryWrite(protocol.EncodeUpdateHealth(health, food, sat))
	}

	px, py, pz, yaw, _ := player.playerPosition()
	hx, hz := horizontalForwardVector(yaw)
	speed := spearLungeBaseSpeed * float64(level)
	player.tryWrite(protocol.EncodeEntityVelocity(player.entityID, hx*speed, 0, hz*speed))

	// 耐久消耗（非创造模式扣除 1 点耐久，受 Unbreaking 概率免除）。
	if !creative {
		if maxDur, ok := registry.MaxDamage(stack.ItemID); ok && maxDur > 0 && !unbreakingSavesDurability(s, stack, false) {
			stack.Damage++
			if stack.Damage >= maxDur {
				stack = item.Empty()
			}
			player.inventory.Set(slot, stack)
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
		}
	}

	s.broadcastSwing(player, 0)
	sounds := r1707SpearSounds()
	soundID, ok := sounds.lunge[level-1], sounds.lungeOK[level-1]
	if !ok {
		soundID, ok = sounds.attack, sounds.attackOK
	}
	if ok {
		s.broadcastToNearby(player.dimensionID(),
			protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, px, py, pz, 1, 1, 0),
			px, pz, s.playerSnapshot())
	}
	return true
}

// dismountMobTargetLocked 击落目标生物的骑乘关系：
// 若目标本身是坐骑上的乘客（如僵尸骑马、尸壳骑骆驼尸壳），解除其与坐骑的绑定；
// 若目标背上有玩家或生物乘客，把骑手从目标背上击落并广播 SetPassengers。
// 调用方必须持有 entityMu。
func (s *Server) dismountMobTargetLocked(m *mob, packets *[][]byte) bool {
	if m == nil {
		return false
	}
	dismounted := false
	if m.PassengerParentID != 0 {
		if parent := s.mobs[m.PassengerParentID]; parent != nil {
			parent.MobPassengers = slices.DeleteFunc(parent.MobPassengers, func(p *mob) bool {
				return p == nil || p.ID == m.ID
			})
			var remBuf [8]int32
			remaining := remBuf[:0]
			for _, p := range [4]*session{parent.Passenger, parent.Passenger2, parent.Passenger3, parent.Passenger4} {
				if p != nil {
					remaining = append(remaining, p.entityID)
				}
			}
			for _, mp := range parent.MobPassengers {
				if mp != nil {
					remaining = append(remaining, mp.ID)
				}
			}
			*packets = append(*packets, protocol.EncodeSetPassengers(parent.ID, remaining))
		}
		m.PassengerParentID = 0
		dismounted = true
	}
	if m.Passenger != nil || m.Passenger2 != nil || m.Passenger3 != nil || m.Passenger4 != nil || len(m.MobPassengers) > 0 {
		for _, p := range [4]*session{m.Passenger, m.Passenger2, m.Passenger3, m.Passenger4} {
			if p != nil {
				p.mountedVehicle.Store(0)
			}
		}
		for _, mp := range m.MobPassengers {
			if mp != nil {
				mp.PassengerParentID = 0
			}
		}
		m.Passenger, m.Passenger2, m.Passenger3, m.Passenger4 = nil, nil, nil, nil
		m.MobPassengers = nil
		*packets = append(*packets, protocol.EncodeSetPassengers(m.ID, nil))
		dismounted = true
	}
	return dismounted
}

type spearHitCandidate struct {
	mob  *mob
	dist float64
}

// performSpearJab 结算长矛刺击（Jab）：
// 按材料分档冷却，沿攻击距离（AttackRange）与前方锥形命中多个目标，
// 施加伤害、可选击退/击落，并按 Lunge 附魔执行前冲推进。返回命中目标数。
func (s *Server) performSpearJab(player *session) int {
	if player == nil || s == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return 0
	}
	slot := player.selectedHotbarSlot()
	stack := player.inventory.Get(slot)
	if !isSpearStack(stack) {
		return 0
	}
	now := time.Now()
	if !player.spearCooldownUntil.IsZero() && now.Before(player.spearCooldownUntil) {
		return 0
	}
	ar := effectiveSpearAttackRange(stack)
	pw := effectiveSpearPiercingWeapon(stack)
	minReach := float64(ar.MinRange)
	maxReach := float64(ar.MaxRange + ar.HitboxMargin)
	if player.gameModeID() == uint8(config.GameModeCreative) {
		minReach = float64(ar.MinCreativeRange)
		maxReach = float64(ar.MaxCreativeRange + ar.HitboxMargin)
	}
	if !finiteFloat(minReach) || !finiteFloat(maxReach) || minReach < 0 || maxReach < minReach {
		return 0
	}

	px, py, pz, yaw, pitch := player.playerPosition()
	dirX, dirY, dirZ := elytraLookVector(yaw, pitch)
	w := s.worldFor(player.dimensionID())
	eyeY := py + player.eyeHeight()
	dmgTypeID := spearDamageTypeID(s, stack)
	baseDamage := spearAttackDamage(stack)

	var hitsBuf [8]spearHitCandidate
	hits := hitsBuf[:0]
	var pktBuf [16][]byte
	allPackets := pktBuf[:0]
	var hitCount int
	var lastHitID int32

	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != player.dimensionID() {
			continue
		}
		dist, ok := spearTargetInRange(px, eyeY, pz, dirX, dirY, dirZ, m.X, m.Y+mobEyeHeight, m.Z, minReach, maxReach)
		if !ok {
			continue
		}
		if !attackPathClear(w, px, eyeY, pz, m.X, m.Y+mobEyeHeight, m.Z) {
			continue
		}
		hits = append(hits, spearHitCandidate{mob: m, dist: dist})
	}
	if len(hits) > 1 {
		sort.Slice(hits, func(i, j int) bool { return hits[i].dist < hits[j].dist })
	}

	for _, c := range hits {
		var env mobEnvironment
		if !s.damageMob(c.mob, baseDamage, dmgTypeID, &env) {
			continue
		}
		hitCount++
		lastHitID = c.mob.ID
		if pw.DealsKnockback && w != nil {
			hx, hz := horizontalForwardVector(yaw)
			c.mob.X += w.ClipMove(mobBox(c.mob.X, c.mob.Y, c.mob.Z), 0, hx*mobKnockback)
			c.mob.Z += w.ClipMove(mobBox(c.mob.X, c.mob.Y, c.mob.Z), 2, hz*mobKnockback)
		}
		if pw.Dismounts {
			s.dismountMobTargetLocked(c.mob, &env.packets)
		}
		allPackets = append(allPackets, env.packets...)
	}
	s.entityMu.Unlock()

	player.spearCooldownUntil = now.Add(time.Duration(spearCooldownTicks(stack)) * 50 * time.Millisecond)
	player.resetAttackCharge()
	if hitCount > 0 {
		player.lastAttackEntityID.Store(lastHitID)
		player.lastAttackAt.Store(s.worldAge.Load())
	}

	var players []*session
	// Lunge 附魔在刺击时触发（自带挥动广播）；无 Lunge 时广播普通刺击挥动。
	if !s.applySpearLunge(player, slot, stack) {
		s.broadcastSwing(player, 0)
		if pw.Sound != "" {
			if soundID, ok := r1707SpearSoundID(pw.Sound); ok {
				players = s.playerSnapshot()
				s.broadcastToNearby(player.dimensionID(),
					protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, px, py, pz, 1, 1, 0),
					px, pz, players)
			}
		}
	}
	if hitCount > 0 && pw.HitSound != "" {
		if soundID, ok := r1707SpearSoundID(pw.HitSound); ok {
			if players == nil {
				players = s.playerSnapshot()
			}
			s.broadcastToNearby(player.dimensionID(),
				protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, px, py, pz, 1, 1, 0),
				px, pz, players)
		}
	}
	if len(allPackets) > 0 {
		if players == nil {
			players = s.playerSnapshot()
		}
		for _, packet := range allPackets {
			s.broadcastToNearby(player.dimensionID(), packet, px, pz, players)
		}
	}
	return hitCount
}

// tickPlayerSpearCharge 结算长矛冲锋（Charge）单 tick 持续多段判定：
//   - 等待经过 kinetic_weapon.delay_ticks 后激活；
//   - 按攻击者速度（speed，格/秒）与视线方向相对速度（relSpeed，格/秒）判定伤害、击退与击落骑手；
//   - 对每个目标按 contact_cooldown_ticks 独立冷却，支持单次冲锋连续命中多个目标并重复触发。
//
// vx/vy/vz 为玩家当前每 tick 位移速度（格/tick）。返回本 tick 命中目标数。
func (s *Server) tickPlayerSpearCharge(player *session, vx, vy, vz float64) int {
	if player == nil || s == nil || !player.spearCharging || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return 0
	}
	stack := player.inventory.Get(player.spearSlot)
	if !isSpearStack(stack) {
		return 0
	}
	kw := effectiveSpearKineticWeapon(stack)
	elapsedTicks := int32(time.Since(player.spearStart) / (50 * time.Millisecond))
	if elapsedTicks < kw.DelayTicks {
		return 0
	}
	activeTicks := elapsedTicks - kw.DelayTicks

	ar := effectiveSpearAttackRange(stack)
	minReach := float64(ar.MinRange)
	maxReach := float64(ar.MaxRange + ar.HitboxMargin)
	if player.gameModeID() == uint8(config.GameModeCreative) {
		minReach = float64(ar.MinCreativeRange)
		maxReach = float64(ar.MaxCreativeRange + ar.HitboxMargin)
	}
	if !finiteFloat(minReach) || !finiteFloat(maxReach) || minReach < 0 || maxReach < minReach {
		return 0
	}

	px, py, pz, yaw, pitch := player.playerPosition()
	dirX, dirY, dirZ := elytraLookVector(yaw, pitch)
	eyeY := py + player.eyeHeight()
	w := s.worldFor(player.dimensionID())
	if math.IsNaN(vx) || math.IsInf(vx, 0) ||
		math.IsNaN(vy) || math.IsInf(vy, 0) ||
		math.IsNaN(vz) || math.IsInf(vz, 0) {
		return 0
	}
	attackerSpeed := math.Sqrt(vx*vx+vy*vy+vz*vz) * 20.0
	if math.IsNaN(attackerSpeed) || math.IsInf(attackerSpeed, 0) {
		return 0
	}
	nowTick := s.worldAge.Load()
	cooldown := int64(kw.ContactCooldownTicks)
	if cooldown <= 0 {
		cooldown = 10
	}
	dmgTypeID := spearDamageTypeID(s, stack)
	baseDamage := spearAttackDamage(stack)

	var pktBuf [16][]byte
	allPackets := pktBuf[:0]
	hitCount := 0
	var lastHitID int32

	s.entityMu.Lock()
	if len(s.mobs) == 0 {
		s.entityMu.Unlock()
		return 0
	}
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != player.dimensionID() {
			continue
		}
		if lastTick, seen := player.spearChargeHitTicks[m.ID]; seen && nowTick-lastTick < cooldown {
			continue
		}
		if _, ok := spearTargetInRange(px, eyeY, pz, dirX, dirY, dirZ, m.X, m.Y+mobEyeHeight, m.Z, minReach, maxReach); !ok {
			continue
		}
		if !attackPathClear(w, px, eyeY, pz, m.X, m.Y+mobEyeHeight, m.Z) {
			continue
		}
		relSpeed := ((vx-m.CamelDashVelX-m.NautilusDashVelX)*dirX + (vy-m.CamelDashVelY-m.NautilusDashVelY)*dirY + (vz-m.CamelDashVelZ-m.NautilusDashVelZ)*dirZ) * 20.0
		if math.IsNaN(relSpeed) || math.IsInf(relSpeed, 0) || relSpeed < 0 {
			relSpeed = 0
		}

		canDamage := kw.DamageConditions != nil &&
			activeTicks <= kw.DamageConditions.MaxDurationTicks &&
			attackerSpeed >= float64(kw.DamageConditions.MinSpeed) &&
			relSpeed >= float64(kw.DamageConditions.MinRelativeSpeed)
		canKnockback := kw.KnockbackConditions != nil &&
			activeTicks <= kw.KnockbackConditions.MaxDurationTicks &&
			attackerSpeed >= float64(kw.KnockbackConditions.MinSpeed) &&
			relSpeed >= float64(kw.KnockbackConditions.MinRelativeSpeed)
		canDismount := kw.DismountConditions != nil &&
			activeTicks <= kw.DismountConditions.MaxDurationTicks &&
			attackerSpeed >= float64(kw.DismountConditions.MinSpeed) &&
			relSpeed >= float64(kw.DismountConditions.MinRelativeSpeed)

		if !canDamage && !canKnockback && !canDismount {
			continue
		}

		var env mobEnvironment
		acted := false
		if canDamage {
			dmg := float64(baseDamage) + relSpeed*float64(kw.DamageMultiplier)*0.5
			if math.IsNaN(dmg) || math.IsInf(dmg, 0) || dmg < 0 {
				dmg = 0
			} else if dmg > spearMaxChargeDamage {
				dmg = spearMaxChargeDamage
			}
			if dmg > 0 && s.damageMob(m, float32(dmg), dmgTypeID, &env) {
				acted = true
			}
		}
		if canKnockback && w != nil {
			hx, hz := horizontalForwardVector(yaw)
			m.X += w.ClipMove(mobBox(m.X, m.Y, m.Z), 0, hx*0.6)
			m.Z += w.ClipMove(mobBox(m.X, m.Y, m.Z), 2, hz*0.6)
			acted = true
		}
		if canDismount {
			if s.dismountMobTargetLocked(m, &env.packets) {
				acted = true
			}
		}
		if acted {
			if player.spearChargeHitTicks == nil {
				player.spearChargeHitTicks = make(map[int32]int64)
			}
			player.spearChargeHitTicks[m.ID] = nowTick
			hitCount++
			lastHitID = m.ID
			allPackets = append(allPackets, env.packets...)
		}
	}
	uniqueHits := int32(len(player.spearChargeHitTicks))
	s.entityMu.Unlock()

	if hitCount > 0 {
		advancementTriggerSpearMobs(s, player, uniqueHits)
		player.lastAttackEntityID.Store(lastHitID)
		player.lastAttackAt.Store(nowTick)
		players := s.playerSnapshot()
		if kw.HitSound != "" {
			if soundID, ok := r1707SpearSoundID(kw.HitSound); ok {
				s.broadcastToNearby(player.dimensionID(),
					protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, px, py, pz, 1, 1, 0),
					px, pz, players)
			}
		}
		for _, packet := range allPackets {
			s.broadcastToNearby(player.dimensionID(), packet, px, pz, players)
		}
	}
	return hitCount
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
	spearGoalTickForTarget(ctx, ctx.senses.nearest)
}

func spearGoalTickForTarget(ctx *aiContext, nearest *session) {
	m := ctx.m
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

// firePlayerSpear 结算玩家释放长矛：蓄力达到材料延迟后，向客户端同步前冲位移，
// 并在共享锥形/距离/视线判定中命中前方目标；受物品攻击速度冷却限制。支持步行与
// 骑乘状态（骑乘期间不要求下坐骑）。
func (s *Server) firePlayerSpear(player *session) {
	if player == nil || !player.spearCharging || s == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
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
	kw := effectiveSpearKineticWeapon(stack)
	if kw.ForwardMovement > 0 {
		s.syncSpearForwardMotion(player, kw.ForwardMovement)
	}
	px, py, pz, yaw, pitch := player.playerPosition()
	dirX, dirY, dirZ := elytraLookVector(yaw, pitch)
	reach := spearAttackReach
	if player.gameModeID() == uint8(config.GameModeCreative) {
		reach = spearCreativeAttackReach
	}
	w := s.worldFor(player.dimensionID())
	eyeY := py + player.eyeHeight()
	dmgTypeID := spearDamageTypeID(s, stack)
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
	applied := s.damageMob(target, spearAttackDamage(stack), dmgTypeID, &env)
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
	sounds := r1707SpearSounds()
	var players []*session
	if sounds.hitOK {
		players = s.playerSnapshot()
		s.broadcastToNearby(player.dimensionID(),
			protocol.EncodeSoundEffect(sounds.hit, protocol.SoundCategoryPlayer, tx, py, tz, 1, 1, 0),
			tx, tz, players)
	}
	if len(env.packets) > 0 {
		if players == nil {
			players = s.playerSnapshot()
		}
		for _, packet := range env.packets {
			s.broadcastToNearby(player.dimensionID(), packet, tx, tz, players)
		}
	}
}
