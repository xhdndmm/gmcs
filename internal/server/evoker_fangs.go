//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 原版 Evoker.EvokerAttackSpellGoal.performSpellCasting 的尖牙布局
// （server-1.21.11）：
//
//	if distanceToSqr(target) < 9.0（3 格内）：
//	   5 颗：半径 1.5，第 i 颗角度 f + i*0.4π，warmupDelay 0；
//	   8 颗：半径 2.5，第 k 颗角度 f + k*2π/8 + 2π/5，warmupDelay 3；
//	否则：
//	   16 颗：第 l 颗沿 f 方向 1.25*(l+1) 格，warmupDelay l
//
// 其中 f = Mth.atan2(dz, dx) 是唤魔者指向目标的水平弧度角，distanceToSqr 是
// 含 Y 的三维距离平方。Y 由落点方块列的地面高度近似（原版 createSpellEntity
// 在 [min(target.Y, evoker.Y)-1, max+1] 区间内向上找第一块可站立方块）。
//
// 结算时序（反编译 ddw EvokerFangs.tick）：每 tick 先 `--warmupDelay`；当
// warmupDelay < 0 时进入激活阶段：首 tick 广播实体事件 4（客户端播放尖牙
// 伸出的音效/粒子），activeTicks 从 22 递减，减到 <0 后移除；warmupDelay
// 恰好等于 -8 时对受击盒（宽 0.5+0.2 膨胀、高 0.8）内活体造成 6 点伤害。
// gmcs 的尖牙在 tickMobs 后生成，下一 tick 才首次递减，因此 delay=0 的尖牙
// 在生成后第 8 tick 命中、第 23 tick 移除。
const evokerFangDamage float32 = 6

const (
	evokerFangActiveTicks  = 22
	evokerFangDamageWarmup = -8
	evokerFangHitHalfWidth = 0.45
	evokerFangHitHeight    = 0.8
	// evokerFangNearRangeSq 对应原版 `distanceToSqr(target) < 9.0`。
	evokerFangNearRangeSq      = 9.0
	evokerFangRingCount        = 5
	evokerFangRingRadius       = 1.5
	evokerFangRingAngleStep    = 0.4 * math.Pi
	evokerFangOuterCount       = 8
	evokerFangOuterRadius      = 2.5
	evokerFangOuterAngleStep   = 2 * math.Pi / evokerFangOuterCount
	evokerFangOuterAngleOffset = 2 * math.Pi / 5
	evokerFangOuterDelay       = 3
	evokerFangLineCount        = 16
	evokerFangLineSpacing      = 1.25
)

// 原版唤魔者召唤恼鬼的数量上限：Evoker 在 16 格内已有 8 只及以上恼鬼时
// （getEntitiesOfClass(Vex.class, getBoundingBox().inflate(16.0))）不再施放召唤
// 法术。
const (
	evokerVexCap         = 8
	evokerVexCapRadius   = 16.0
	maxActiveEvokerFangs = 256
)

// evokerFangPlacement 是单颗尖牙相对唤魔者的布局：angle 为弧度方向、radius
// 为水平距离（格）、delay 为原版 warmupDelay。
type evokerFangPlacement struct {
	angle  float64
	radius float64
	delay  int
}

// evokerFangLayout 返回一次尖牙法术的完整布局（原版依据见上方常量注释）。
func evokerFangLayout(baseAngle, distanceSq float64) []evokerFangPlacement {
	var buf [evokerFangLineCount]evokerFangPlacement
	out := evokerFangLayoutBuf(baseAngle, distanceSq, &buf)
	res := make([]evokerFangPlacement, len(out))
	copy(res, out)
	return res
}

// evokerFangLayoutBuf 把尖牙布局写入调用方提供的栈数组，避免堆分配。
func evokerFangLayoutBuf(baseAngle, distanceSq float64, buf *[evokerFangLineCount]evokerFangPlacement) []evokerFangPlacement {
	if distanceSq < evokerFangNearRangeSq {
		for i := 0; i < evokerFangRingCount; i++ {
			buf[i] = evokerFangPlacement{
				angle:  baseAngle + float64(i)*evokerFangRingAngleStep,
				radius: evokerFangRingRadius,
			}
		}
		for k := 0; k < evokerFangOuterCount; k++ {
			buf[evokerFangRingCount+k] = evokerFangPlacement{
				angle:  baseAngle + float64(k)*evokerFangOuterAngleStep + evokerFangOuterAngleOffset,
				radius: evokerFangOuterRadius,
				delay:  evokerFangOuterDelay,
			}
		}
		return buf[:evokerFangRingCount+evokerFangOuterCount]
	}
	for l := 0; l < evokerFangLineCount; l++ {
		buf[l] = evokerFangPlacement{
			angle:  baseAngle,
			radius: evokerFangLineSpacing * float64(l+1),
			delay:  l,
		}
	}
	return buf[:evokerFangLineCount]
}

// evokerCanSummonVexLocked 报告唤魔者能否召唤恼鬼（见 evokerVexCap）。gmcs 用
// 唤魔者位置逐轴 16 格的范围近似原版包围盒 inflate(16.0)。调用方必须持有
// entityMu。
func (s *Server) evokerCanSummonVexLocked(m *mob) bool {
	if m == nil {
		return false
	}
	count := 0
	for _, other := range s.mobs {
		if other == nil || other.Dead || other.Dim != m.Dim || other.Kind != mobVex {
			continue
		}
		if math.Abs(other.X-m.X) > evokerVexCapRadius ||
			math.Abs(other.Y-m.Y) > evokerVexCapRadius ||
			math.Abs(other.Z-m.Z) > evokerVexCapRadius {
			continue
		}
		count++
		if count >= evokerVexCap {
			return false
		}
	}
	return true
}

// evokerFang 是一颗唤魔者尖牙；只存在于内存。Warmup 对应原版
// EvokerFangs.warmupDelay（每 tick 递减；<0 后 Activated 置真并开始计
// Life=activeTicks，Warmup==-8 时结算伤害，Life<0 时移除）。
type evokerFang struct {
	ID         int32
	UUID       [16]byte
	Dim        world.Dimension
	X, Y, Z    float64
	Yaw        float32
	Warmup     int
	Life       int
	Activated  bool
	OwnerMobID int32
	OwnerName  string
}

// pendingEvokerFang 是 mob Tick 解锁后要生成的尖牙波。
type pendingEvokerFang struct {
	dim       world.Dimension
	x, y, z   float64
	target    *session
	ownerID   int32
	ownerName string
}

// spawnEvokerFangPattern 按原版布局生成一整套尖牙（近距 5+8 环或远程 16 颗，
// 见 evokerFangLayout）。
func (s *Server) spawnEvokerFangPattern(p pendingEvokerFang) {
	if p.target == nil || !p.target.isJoined() || p.target.dimensionID() != p.dim {
		return
	}
	if !finiteFloat(p.x) || !finiteFloat(p.y) || !finiteFloat(p.z) {
		return
	}
	tx, ty, tz, _, _ := p.target.playerPosition()
	if !finiteFloat(tx) || !finiteFloat(ty) || !finiteFloat(tz) {
		return
	}
	if s.evokerFangTypeID == 0 {
		// 注册表缺少尖牙实体：退回即时伤害，避免唤魔者完全失效。
		if !p.target.canBeAttacked() {
			return
		}
		position := [3]float64{tx, ty, tz}
		s.damagePlayer(p.target, evokerFangDamage, "Evoker Fangs", p.ownerID, s.magicDamageTypeID, &position)
		return
	}
	dx, dy, dz := tx-p.x, ty-p.y, tz-p.z
	distSq := dx*dx + dy*dy + dz*dz
	if !finiteFloat(distSq) {
		return
	}
	w := s.worldFor(p.dim)
	playersSnapshot := s.playerSnapshot()
	var buf [evokerFangLineCount]evokerFangPlacement
	placements := evokerFangLayoutBuf(math.Atan2(dz, dx), dx*dx+dy*dy+dz*dz, &buf)
	for _, placement := range placements {
		x := p.x + math.Cos(placement.angle)*placement.radius
		z := p.z + math.Sin(placement.angle)*placement.radius
		y := ty
		if !finiteFloat(x) || !finiteFloat(z) || !finiteFloat(y) {
			continue
		}
		if w != nil {
			if ground, ok := w.GroundYLoaded(int(math.Floor(x)), int(math.Floor(z))); ok && finiteFloat(ground) {
				y = ground
			}
		}
		fang := &evokerFang{
			ID:         s.entityIDs.Add(1),
			UUID:       newEntityUUID(),
			Dim:        p.dim,
			X:          x,
			Y:          y,
			Z:          z,
			Yaw:        float32(placement.angle * 180 / math.Pi),
			Warmup:     placement.delay,
			Life:       evokerFangActiveTicks,
			OwnerMobID: p.ownerID,
			OwnerName:  p.ownerName,
		}
		packet := protocol.EncodeAddEntity(fang.ID, fang.UUID, s.evokerFangTypeID,
			x, y, z, 0, 0, 0, fang.Yaw, 0)
		s.entityMu.Lock()
		if s.evokerFangs == nil {
			s.evokerFangs = make(map[int32]*evokerFang)
		}
		if len(s.evokerFangs) >= maxActiveEvokerFangs {
			s.entityMu.Unlock()
			return
		}
		s.evokerFangs[fang.ID] = fang
		s.entityMu.Unlock()
		s.broadcastToNearby(p.dim, packet, x, z, playersSnapshot)
	}
}

// tickEvokerFangs 按原版 EvokerFangs.tick 推进尖牙：
//   - 每 tick Warmup--；<0 时首次激活广播实体事件 4；
//   - Warmup == -8 时对尖牙周围受击盒内玩家/生物结算 6 点伤害；
//   - 激活后 Life--，<0 时移除实体。
func (s *Server) tickEvokerFangs(players []*session) {
	s.entityMu.Lock()
	if len(s.evokerFangs) == 0 {
		s.entityMu.Unlock()
		return
	}
	var activatedBuf [evokerFangLineCount]*evokerFang
	var dueBuf [evokerFangLineCount]*evokerFang
	var removedBuf [evokerFangLineCount]*evokerFang
	activated := activatedBuf[:0]
	due := dueBuf[:0]
	removed := removedBuf[:0]
	for id, fang := range s.evokerFangs {
		if fang == nil {
			delete(s.evokerFangs, id)
			continue
		}
		if !finiteFloat(fang.X) || !finiteFloat(fang.Y) || !finiteFloat(fang.Z) {
			removed = append(removed, fang)
			delete(s.evokerFangs, id)
			continue
		}
		fang.Warmup--
		if fang.Warmup >= 0 {
			continue
		}
		if !fang.Activated {
			fang.Activated = true
			activated = append(activated, fang)
		}
		if fang.Warmup == evokerFangDamageWarmup {
			due = append(due, fang)
		}
		fang.Life--
		if fang.Life < 0 {
			removed = append(removed, fang)
			delete(s.evokerFangs, id)
		}
	}
	s.entityMu.Unlock()
	for _, fang := range activated {
		s.broadcastToNearby(fang.Dim, protocol.EncodeEntityEvent(fang.ID, 4),
			fang.X, fang.Z, players)
	}
	var rmID [1]int32
	for _, fang := range removed {
		rmID[0] = fang.ID
		s.broadcastToNearby(fang.Dim, protocol.EncodeRemoveEntities(rmID[:]),
			fang.X, fang.Z, players)
	}
	if len(due) == 0 {
		return
	}
	const playerHitPad = evokerFangHitHalfWidth + 0.3
	for _, fang := range due {
		position := [3]float64{fang.X, fang.Y, fang.Z}
		for _, player := range players {
			if player == nil || !player.isJoined() || player.dimensionID() != fang.Dim ||
				(fang.OwnerMobID != 0 && player.entityID == fang.OwnerMobID) || !player.canBeAttacked() {
				continue
			}
			px, py, pz, _, _ := player.playerPosition()
			if math.Abs(px-fang.X) > playerHitPad ||
				math.Abs(pz-fang.Z) > playerHitPad {
				continue
			}
			// 玩家碰撞盒宽 0.6、高 1.8（脚部 py）；与尖牙受击盒相交才命中。
			if py >= fang.Y+evokerFangHitHeight || py+1.8 <= fang.Y {
				continue
			}
			s.damagePlayer(player, evokerFangDamage, "Evoker Fangs", fang.OwnerMobID, s.mobAttackDamageTypeID, &position)
		}
	}
	// 尖牙也伤害周围生物（跳过召唤者）。damageMob 要求持有 entityMu。
	s.entityMu.Lock()
	var envsBuf [8]mobEnvironment
	envs := envsBuf[:0]
	if len(s.mobs) > 0 {
		for _, fang := range due {
			var owner *mob
			if fang.OwnerMobID != 0 {
				owner = s.mobs[fang.OwnerMobID]
			}
			minX, maxX := fang.X-evokerFangHitHalfWidth, fang.X+evokerFangHitHalfWidth
			minZ, maxZ := fang.Z-evokerFangHitHalfWidth, fang.Z+evokerFangHitHalfWidth
			minY, maxY := fang.Y, fang.Y+evokerFangHitHeight
			for _, mob := range s.mobs {
				if mob == nil || mob.Dead || mob.Dim != fang.Dim || mob.ID == fang.OwnerMobID {
					continue
				}
				box := mobBox(mob.X, mob.Y, mob.Z)
				if box.MaxX < minX || box.MinX > maxX ||
					box.MaxZ < minZ || box.MinZ > maxZ ||
					box.MinY >= maxY || box.MaxY <= minY {
					continue
				}
				env := mobEnvironment{dim: fang.Dim, kind: mob.Kind, x: mob.X, z: mob.Z}
				if s.damageMobFrom(owner, mob, evokerFangDamage, s.mobAttackDamageTypeID, &env) {
					envs = append(envs, env)
				}
			}
		}
	}
	s.entityMu.Unlock()
	for _, env := range envs {
		for _, packet := range env.packets {
			s.broadcastToNearby(env.dim, packet, env.x, env.z, players)
		}
		if env.drop {
			s.dropMobLoot(env.kind, env.dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
		}
	}
}
