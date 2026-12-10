//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// zombieFamily 报告该生物是否属于原版 Zombie 家族。原版 Zombie.hurt
// 会在受击时按概率呼叫附近同类增援；gmcs 用确定性的 16 格群体仇恨
// 近似，避免新增每 tick 随机状态。
func zombieFamily(kind mobKind) bool {
	switch kind {
	case mobZombie, mobHusk, mobDrowned, mobZombieVillager:
		return true
	}
	return false
}

// alertZombieGroupLocked 让 16 格内的僵尸家族记住攻击者并加入追击。
// 调用方必须持有 entityMu。
func (s *Server) alertZombieGroupLocked(source *mob, attacker string) {
	if source == nil || attacker == "" || !zombieFamily(source.Kind) {
		return
	}
	for _, other := range s.mobs {
		if other == source || other.Dead || other.Dim != source.Dim || !zombieFamily(other.Kind) {
			continue
		}
		distance := math.Hypot(other.X-source.X, other.Z-source.Z)
		if distance > 16 {
			continue
		}
		// 原版僵尸增援按难度概率触发；2 格内保证，远处 50% 近似。
		if distance > 2 && s.nextRandom()%2 != 0 {
			continue
		}
		other.HurtByName = attacker
		other.HurtByTicks = 200
		other.Angry = true
	}
}

// nearestHostileMobNearLocked 查找 (cx,cz) 附近的敌对生物，供驯服狼
// 保护主人使用。调用方必须持有 entityMu。
func (s *Server) nearestHostileMobNearLocked(source *mob, cx, cz, radius float64) *mob {
	var best *mob
	bestDistance := radius
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == source || candidate.Dead || candidate.Dim != source.Dim {
			continue
		}
		if mobKinds[candidate.Kind].passive {
			continue
		}
		switch candidate.Kind {
		case mobCreeper, mobIronGolem, mobSnowGolem, mobWolf:
			continue
		}
		distance := math.Hypot(candidate.X-cx, candidate.Z-cz)
		if distance <= bestDistance && distance <= sourceFollowRange(source) {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

// tickWolfDefense 处理驯服狼的主人保护。返回 true 表示本 tick 已处理目标，
// 调用方跳过普通玩家索敌。调用方必须持有 entityMu。
func (s *Server) tickWolfDefense(w *world.World, m *mob, owner *session, stats mobStats, envs *[]mobEnvironment) (bool, bool) {
	ox, _, oz, _, _ := owner.playerPosition()
	var target *mob
	// 1) 主人最近被某个生物攻击：优先反击该生物（200 tick 仇恨窗口）。
	if id := owner.lastHurtEntityID.Load(); id != 0 && s.worldAge.Load()-owner.lastHurtAt.Load() <= 200 {
		if attacker := s.mobs[id]; attacker != nil && !attacker.Dead &&
			attacker.Dim == m.Dim && attacker != m {
			if math.Hypot(attacker.X-m.X, attacker.Z-m.Z) <= stats.followRange {
				target = attacker
			}
		}
	}
	// 2) 主人最近攻击的生物目标（OwnerHurtTargetGoal）。
	if target == nil {
		if id := owner.lastAttackEntityID.Load(); id != 0 && s.worldAge.Load()-owner.lastAttackAt.Load() <= 200 {
			if attacked := s.mobs[id]; attacked != nil && !attacked.Dead && attacked.Dim == m.Dim &&
				math.Hypot(attacked.X-m.X, attacked.Z-m.Z) <= stats.followRange {
				target = attacked
			}
		}
	}
	// 3) 否则保护主人附近的敌对生物。
	if target == nil {
		target = s.nearestHostileMobNearLocked(m, ox, oz, 10)
	}
	if target == nil {
		return false, false
	}
	tx, ty, tz := target.X, target.Y, target.Z
	distance := math.Hypot(tx-m.X, tz-m.Z)
	if distance <= 2.2 && math.Abs(ty-m.Y) <= 2 {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 && attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
			m.AttackCooldown = mobAttackCooldown
			m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
			var env mobEnvironment
			s.damageMobFrom(m, target, stats.damage, s.mobAttackDamageTypeID, &env)
			*envs = append(*envs, env)
		}
	} else if s.navigateMob(w, m, tx, ty, tz, stats.walkSpeed) {
		return true, true
	}
	return true, false
}

// goatRamStep 更新山羊这一 tick 的冲撞（Ram）状态。
//
// 原版 Goat 用 RamAttackGoal 状态机在目标靠近后低头加速撞向目标；gmcs 不
// 建模该状态机与低头动画，只保留可观察的两段：目标在 3–8 格、视线畅通、
// 山羊站在可站立地面且不在水中时进入冲刺（移动速度 ×goatRamSpeedMultiplier，
// 见 tickMobs 的山羊分支）；冲刺保持到命中或条件失效，命中后由调用方写入
// goatRamCooldownTicks 冷却。条件不成立时清空冲刺/蓄力状态，下次重新从
// 3–8 格开始。
func goatRamStep(w *world.World, m *mob, distance, targetY float64, clear bool) {
	if m.RamCooldown > 0 || !clear || distance > goatRamMaxRange ||
		math.Abs(targetY-m.Y) >= mobAttackVerticalRange || !mobOnStandableGround(w, m) {
		m.Ramming = false
		m.RamChargeTicks = 0
		return
	}
	if !m.Ramming {
		if distance < goatRamMinRange {
			// 已经贴身：交给普通近战，不启动新的冲撞。
			return
		}
		m.Ramming = true
	}
	m.RamChargeTicks++
}

// mobCategoryClass 是自然生成的类别配额；数值稳定用于测试/日志。
type mobCategoryClass uint8

const (
	mobCategoryMonster mobCategoryClass = iota
	mobCategoryCreature
	mobCategoryWater
	mobCategoryFlying
	mobCategoryCount
)

// vanillaMobCategory 对应 1.21.11 MobCategory，顺序与官方枚举一致。
// 它与 mobStats.passive 不同：passive 只描述当前 AI 是否主动敌对，
// MobCategory 决定和平难度清理、生成配额与反弃用规则。
type vanillaMobCategory uint8

const (
	vanillaMobMonster vanillaMobCategory = iota
	vanillaMobCreature
	vanillaMobAmbient
	vanillaMobAxolotls
	vanillaMobUndergroundWaterCreature
	vanillaMobWaterCreature
	vanillaMobWaterAmbient
	vanillaMobMisc
)

// mobVanillaCategories 来自官方 1.21.11 EntityType 注册表。零值保持
// MONSTER，因此列表只展开非怪物类别。
var mobVanillaCategories = [mobKindCount]vanillaMobCategory{
	mobCow:             vanillaMobCreature,
	mobPig:             vanillaMobCreature,
	mobSheep:           vanillaMobCreature,
	mobCod:             vanillaMobWaterAmbient,
	mobSalmon:          vanillaMobWaterAmbient,
	mobTropicalFish:    vanillaMobWaterAmbient,
	mobSquid:           vanillaMobWaterCreature,
	mobChicken:         vanillaMobCreature,
	mobRabbit:          vanillaMobCreature,
	mobIronGolem:       vanillaMobMisc,
	mobSnowGolem:       vanillaMobMisc,
	mobBee:             vanillaMobCreature,
	mobFox:             vanillaMobCreature,
	mobGoat:            vanillaMobCreature,
	mobLlama:           vanillaMobCreature,
	mobDolphin:         vanillaMobWaterCreature,
	mobPanda:           vanillaMobCreature,
	mobPolarBear:       vanillaMobCreature,
	mobWolf:            vanillaMobCreature,
	mobVillager:        vanillaMobMisc,
	mobWanderingTrader: vanillaMobCreature,
	mobCat:             vanillaMobCreature,
	mobOcelot:          vanillaMobCreature,
	mobParrot:          vanillaMobCreature,
	mobBat:             vanillaMobAmbient,
	mobHorse:           vanillaMobCreature,
	mobDonkey:          vanillaMobCreature,
	mobMule:            vanillaMobCreature,
	mobSkeletonHorse:   vanillaMobCreature,
	mobCamel:           vanillaMobCreature,
	mobAllay:           vanillaMobCreature,
	mobAxolotl:         vanillaMobAxolotls,
	mobFrog:            vanillaMobCreature,
	mobTadpole:         vanillaMobCreature,
	mobTurtle:          vanillaMobCreature,
	mobPufferfish:      vanillaMobWaterAmbient,
	mobMooshroom:       vanillaMobCreature,
	mobSniffer:         vanillaMobCreature,
	mobArmadillo:       vanillaMobCreature,
	mobTraderLlama:     vanillaMobCreature,
	mobArmorStand:      vanillaMobMisc,
	mobStrider:         vanillaMobCreature,
	mobGlowSquid:       vanillaMobUndergroundWaterCreature,
	mobHappyGhast:      vanillaMobCreature,
	mobCopperGolem:     vanillaMobMisc,
	mobNautilus:        vanillaMobWaterCreature,
	mobMannequin:       vanillaMobMisc,
}

func mobVanillaCategoryOf(kind mobKind) vanillaMobCategory {
	if kind >= mobKindCount {
		return vanillaMobMonster
	}
	return mobVanillaCategories[kind]
}

// mobCategoryOf 把官方 MobCategory 映射到当前实现的生成配额桶。
func mobCategoryOf(kind mobKind) mobCategoryClass {
	if kind >= mobKindCount {
		return mobCategoryMonster
	}
	// 飞行生物继续使用独立配额桶，这是 gmcs 的自定义限流策略，
	// 不改变官方 MobCategory 与和平难度/反弃用判定。
	if mobKinds[kind].flying {
		return mobCategoryFlying
	}
	switch mobVanillaCategoryOf(kind) {
	case vanillaMobMonster:
		return mobCategoryMonster
	case vanillaMobWaterAmbient, vanillaMobWaterCreature,
		vanillaMobUndergroundWaterCreature, vanillaMobAxolotls:
		return mobCategoryWater
	case vanillaMobAmbient:
		return mobCategoryFlying
	default:
		return mobCategoryCreature
	}
}

// mobCategoryCap 返回某一类别的上限。总上限仍由 MaxMobs 控制；这里按
// 原版“类别独立上限”的近似给敌对/被动/水生/飞行分配比例，避免单一类别
// 占满全部配额。
func mobCategoryCap(maxMobs int, category mobCategoryClass) int {
	if maxMobs <= 0 {
		return 0
	}
	switch category {
	case mobCategoryCreature:
		return max(1, maxMobs/2)
	case mobCategoryWater:
		return max(1, maxMobs/3)
	case mobCategoryFlying:
		return max(1, maxMobs/4)
	default:
		return max(1, maxMobs*3/4)
	}
}

// mobSimulationDistance 返回生物的模拟距离（方块）。客户端视距是区块数；
// 原版模拟距离通常小于视距，gmcs 用视距换算并至少保留 64 格，兼容小视距测试。
func (s *Server) mobSimulationDistance() float64 {
	distance := float64(s.config.ViewDistance * 16)
	if distance < 32 {
		distance = 32
	}
	return distance
}

// alertPolarBearParentsLocked 让被攻击幼崽附近的成年北极熊保护幼崽。
// 原版 AdultPolarBear 会在幼崽受击时攻击攻击者；这里用 16 格同步仇恨近似。
func (s *Server) alertPolarBearParentsLocked(baby *mob, attacker string) {
	if baby == nil || attacker == "" || baby.Kind != mobPolarBear || !baby.Baby {
		return
	}
	for _, other := range s.mobs {
		if other == baby || other.Dead || other.Kind != mobPolarBear || other.Dim != baby.Dim || other.Baby {
			continue
		}
		if math.Hypot(other.X-baby.X, other.Z-baby.Z) <= 16 {
			other.Angry = true
			other.HurtByName = attacker
			other.HurtByTicks = 200
		}
	}
}

// isZombiePrey 报告僵尸家族会主动攻击的非玩家生物。原版 Zombie 会攻击
// 村民、流浪商人、铁傀儡与雪傀儡；这里不包含其他僵尸，避免同类内耗。
func isZombiePrey(kind mobKind) bool {
	switch kind {
	case mobVillager, mobWanderingTrader, mobIronGolem, mobSnowGolem:
		return true
	}
	return false
}

// nearestZombiePreyLocked 查找僵尸附近最近的村民/傀儡目标。调用方必须
// 持有 entityMu。
func (s *Server) nearestZombiePreyLocked(source *mob) *mob {
	var best *mob
	bestDistance := math.MaxFloat64
	for _, candidate := range s.mobs {
		if candidate == nil || candidate == source || candidate.Dead ||
			candidate.Dim != source.Dim || !isZombiePrey(candidate.Kind) {
			continue
		}
		distance := math.Hypot(candidate.X-source.X, candidate.Z-source.Z)
		if distance <= sourceFollowRange(source) && distance < bestDistance {
			best, bestDistance = candidate, distance
		}
	}
	return best
}

// tickZombiePrey 处理僵尸对村民/傀儡的追击和近战；返回 true 表示本 tick
// 已消耗目标（调用方跳过玩家目标分支）。调用方必须持有 entityMu。
func (s *Server) tickZombiePrey(w *world.World, m *mob, stats mobStats, targets []mobTargetPlayer, envs *[]mobEnvironment) (bool, bool) {
	if !zombieFamily(m.Kind) || m.Baby {
		return false, false
	}
	prey := s.nearestZombiePreyLocked(m)
	if prey == nil {
		return false, false
	}
	// 若玩家明显更近，交给玩家目标分支；与原版多目标优先级近似。
	for i := range targets {
		target := &targets[i]
		if !target.attackable || target.dim != m.Dim {
			continue
		}
		if math.Hypot(target.x-m.X, target.z-m.Z) < math.Hypot(prey.X-m.X, prey.Z-m.Z) {
			return false, false
		}
	}
	tx, ty, tz := prey.X, prey.Y, prey.Z
	distance := math.Hypot(tx-m.X, tz-m.Z)
	if distance <= mobAttackRange && math.Abs(ty-m.Y) < mobAttackVerticalRange &&
		attackPathClear(w, m.X, m.Y+mobEyeHeight, m.Z, tx, ty+mobEyeHeight, tz) {
		if m.AttackCooldown > 0 {
			m.AttackCooldown--
		}
		if m.AttackCooldown <= 0 {
			m.AttackCooldown = mobAttackCooldown
			m.Yaw = float32(math.Atan2(-(tx-m.X), tz-m.Z) * 180 / math.Pi)
			var env mobEnvironment
			s.damageMobFrom(m, prey, stats.damage, s.mobAttackDamageTypeID, &env)
			*envs = append(*envs, env)
		}
	} else if s.navigateMob(w, m, tx, ty, tz, stats.walkSpeed) {
		return true, true
	}
	return true, false
}

// mobBodyHeight 返回寻路所需的近似身体高度（脚部往上占用的方块数）。
func mobBodyHeight(kind mobKind) int {
	switch kind {
	case mobEnderman, mobWarden, mobGhast:
		return 3
	default:
		return 2
	}
}

// mobBodyWidth 返回寻路碰撞盒宽度（方块数，至少 1）。恶魂体积远大于
// 普通生物；路径网格需要检查相邻列，避免擦墙。
func mobBodyWidth(kind mobKind) int {
	if kind == mobGhast {
		return 3
	}
	return 1
}

// mobNodeClear 检查以 (x,y,z) 为中心的碰撞盒是否全部为空气。
func (s *Server) mobNodeClear(w *world.World, x, y, z int, kind mobKind) bool {
	width := mobBodyWidth(kind)
	half := width / 2
	for dx := -half; dx <= half; dx++ {
		for dz := -half; dz <= half; dz++ {
			for dy := 0; dy < mobBodyHeight(kind); dy++ {
				if !s.isAirState(w.BlockAt(x+dx, y+dy, z+dz)) {
					return false
				}
			}
		}
	}
	return true
}
