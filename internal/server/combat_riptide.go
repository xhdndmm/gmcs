//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// 三叉戟激流（Riptide）的碰撞结算。
//
// 原版（1.21.11 LivingEntity 的 auto spin attack）：激流释放后玩家进入
// 20+10×等级 tick 的旋转攻击状态，期间逐 tick 与自身碰撞盒膨胀
// (1.0, 0.5, 1.0) 后相交的 LivingEntity 结算伤害并施加击退，同一实体由
// 受击无敌帧（0.5 秒）去重。
//
// gmcs 的激流是一次性弹射（只下发 Entity Velocity，服务端不追踪旋转攻击
// 状态，见 combat_items.go 的 firePlayerTrident），因此这里在弹射瞬间沿
// 视线方向做一次胶囊扫描，把路径上的近距实体各结算一次伤害与击退。
//
// 近似与未验证项：
//   - 胶囊长度/半径、伤害数值按“等级越高越强”的单调关系取值，未从
//     1.21.11 jar 逐值复核；
//   - 伤害类型沿用 minecraft:player_attack（原版使用 minecraft:trident）；
//   - 原版玩家被激流撞到的速度变化包含旋转攻击本身的速度，这里只施加一次
//     标准击退（水平 0.4 格 + 向上 0.4 格）；
//   - 不结算激流粒子/拖尾（见 combat_items.go 顶部说明）。
const (
	// riptideBaseReach / riptideReachPerLevel 是碰撞胶囊沿视线方向的长度：
	// 2 + 等级 格（等级 I/II/III 分别为 3/4/5 格）。
	riptideBaseReach     = 2.0
	riptideReachPerLevel = 1.0
	// riptideHitRadius 是胶囊半径（格）：原版对玩家碰撞盒膨胀 1.0 格后判定。
	riptideHitRadius = 1.0
	// riptideBaseDamage / riptideDamagePerLevel：等级 I 为 8 点（与投掷
	// 三叉戟相同），每多一级 +2 点。
	riptideBaseDamage     = 8.0
	riptideDamagePerLevel = 2.0
	// riptideKnockbackLift 是被激流撞到的实体获得的竖直击退（原版
	// LivingEntity.knockback 着地时取 min(0.4, ...)）。
	riptideKnockbackLift = 0.4
	maxRiptideLevel      = 255
	maxRiptideReach      = 32.0
	maxRiptideDamage     = 1000.0
)

// riptideCollisionDamage 返回激流等级对应的碰撞伤害（0 表示不结算）。
func riptideCollisionDamage(level int32) float32 {
	if level <= 0 {
		return 0
	}
	if level > maxRiptideLevel {
		level = maxRiptideLevel
	}
	damage := riptideBaseDamage + riptideDamagePerLevel*float64(level-1)
	if damage > maxRiptideDamage {
		damage = maxRiptideDamage
	}
	return float32(damage)
}

// riptideCollisionReach 返回激流等级对应的碰撞胶囊长度（格）。
func riptideCollisionReach(level int32) float64 {
	if level <= 0 {
		return 0
	}
	if level > maxRiptideLevel {
		level = maxRiptideLevel
	}
	reach := riptideBaseReach + riptideReachPerLevel*float64(level)
	if reach > maxRiptideReach {
		reach = maxRiptideReach
	}
	return reach
}

// segmentDistance 返回点 (x, y, z) 到“由 (ox, oy, oz) 沿单位方向
// (dx, dy, dz) 延伸 length 格”的线段的最近距离。
func segmentDistance(ox, oy, oz, dx, dy, dz, length, x, y, z float64) float64 {
	t := (x-ox)*dx + (y-oy)*dy + (z-oz)*dz
	t = min(max(t, 0), length)
	cx, cy, cz := ox+dx*t, oy+dy*t, oz+dz*t
	return math.Hypot(math.Hypot(x-cx, y-cy), z-cz)
}

// r1304SegmentDistanceSq 返回点 (x,y,z) 到线段 origin + t·dir（t∈[0,length]）
// 的距离平方；调用方保证 dir 为单位向量。
func r1304SegmentDistanceSq(ox, oy, oz, dx, dy, dz, length, x, y, z float64) float64 {
	t := (x-ox)*dx + (y-oy)*dy + (z-oz)*dz
	t = min(max(t, 0), length)
	cx, cy, cz := ox+dx*t, oy+dy*t, oz+dz*t
	ex, ey, ez := x-cx, y-cy, z-cz
	return ex*ex + ey*ey + ez*ez
}

// riptideHit 记录一次激流碰撞的目标伤害结果，用于在 entityMu 之外广播。
type riptideHit struct {
	kind    mobKind
	x, z    float64
	packets [][]byte
	drop    bool
	baby    bool
	lootX   float64
	lootY   float64
	lootZ   float64
}

// applyRiptideCollision 在激流弹射瞬间结算一次路径碰撞：沿视线方向从眼睛
// 出发的胶囊（长度见 riptideCollisionReach、半径 riptideHitRadius）内的
// 生物与其他玩家各受到一次伤害与击退。每次弹射只调用一次，函数内每个
// 实体只访问一次，因此每个实体每次弹射只结算一次；发射者自己不会受伤。
// dirX/dirY/dirZ 必须是单位向量。
func (s *Server) applyRiptideCollision(player *session, level int32, dirX, dirY, dirZ float64) {
	damage := riptideCollisionDamage(level)
	reach := riptideCollisionReach(level)
	if s == nil || player == nil || damage <= 0 || reach <= 0 {
		return
	}
	if !player.isJoined() || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if !isFiniteFloat64(dirX) || !isFiniteFloat64(dirY) || !isFiniteFloat64(dirZ) {
		return
	}
	dirLen := math.Hypot(math.Hypot(dirX, dirY), dirZ)
	if !isFiniteFloat64(dirLen) || dirLen < 1e-6 {
		return
	}
	dirX, dirY, dirZ = dirX/dirLen, dirY/dirLen, dirZ/dirLen
	px, py, pz, _, _ := player.playerPosition()
	if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
		return
	}
	dim := player.dimensionID()
	originY := py + player.eyeHeight()
	if !isFiniteFloat64(originY) {
		return
	}
	// hit 报告实体中心 (cx, cy, cz) 与 halfWidth 半径是否与胶囊相交。
	hit := func(cx, cy, cz, halfWidth float64) bool {
		radius := riptideHitRadius + halfWidth
		limit := reach + radius
		if math.Abs(cx-px) > limit || math.Abs(cy-originY) > limit || math.Abs(cz-pz) > limit {
			return false
		}
		return r1304SegmentDistanceSq(px, originY, pz, dirX, dirY, dirZ, reach, cx, cy, cz) <= radius*radius
	}

	var hitsBuf [8]riptideHit
	hits := hitsBuf[:0]
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != dim {
			continue
		}
		// 生物碰撞盒是统一近似尺寸（mobBox：0.6×1.95）。
		box := mobBox(m.X, m.Y, m.Z)
		if !hit((box.MinX+box.MaxX)/2, (box.MinY+box.MaxY)/2, (box.MinZ+box.MaxZ)/2, (box.MaxX-box.MinX)/2) {
			continue
		}
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		if !s.damageMob(m, damage, s.playerAttackDamageTypeID, &env) {
			continue
		}
		// 激流命中把发射者记为仇恨来源（原版 hurt 会把攻击者写入 hurtByMob）。
		m.HurtByName = player.name
		m.HurtByTicks = 200
		if !m.Dead {
			if packet := s.knockbackMob(m, px, pz, mobKnockback); packet != nil {
				env.packets = append(env.packets, packet)
			}
		}
		hits = append(hits, riptideHit{
			kind: m.Kind, x: env.x, z: env.z, packets: env.packets, drop: env.drop, baby: m.Baby,
			lootX: env.lootX, lootY: env.lootY, lootZ: env.lootZ,
		})
	}
	s.entityMu.Unlock()

	players := s.playerSnapshot()
	for _, env := range hits {
		for _, packet := range env.packets {
			s.broadcastToNearby(dim, packet, env.x, env.z, players)
		}
		if env.drop {
			if s.dropMobLoot(env.kind, dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, true) {
				advancementTriggerKillMobNearSculkCatalyst(s, player, mobKinds[env.kind].name)
			}
			s.incrementScoreboardCriteria(player.name, "totalKillCount", 1)
			// 原版 Player.awardKillScore 按受害者实体类型累加 killed 统计。
			s.awardPlayerStat(player, scoreboardStatKilled, mobKinds[env.kind].name, 1)
		}
	}
	// 其他玩家：同一胶囊内每人结算一次伤害 + 一次击退，发射者自己跳过。
	position := [3]float64{px, originY, pz}
	for _, target := range players {
		if target == nil || target == player || !target.isJoined() || target.isDead() ||
			target.gameModeID() == uint8(config.GameModeSpectator) ||
			!target.canBeAttacked() || target.dimensionID() != dim {
			continue
		}
		tx, ty, tz, _, _ := target.playerPosition()
		if !isFiniteFloat64(tx) || !isFiniteFloat64(ty) || !isFiniteFloat64(tz) {
			continue
		}
		box := playerBox(tx, ty, tz)
		if !hit((box.MinX+box.MaxX)/2, (box.MinY+box.MaxY)/2, (box.MinZ+box.MaxZ)/2, (box.MaxX-box.MinX)/2) {
			continue
		}
		if !s.damagePlayer(target, damage, player.name, player.entityID,
			s.playerAttackDamageTypeID, &position) {
			continue
		}
		dx, dz := tx-px, tz-pz
		length := math.Hypot(dx, dz)
		if !isFiniteFloat64(length) || length < 1e-3 {
			continue
		}
		target.tryWrite(protocol.EncodeEntityVelocity(target.entityID,
			dx/length*mobKnockback, riptideKnockbackLift, dz/length*mobKnockback))
	}
}
