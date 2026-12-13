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
// 结算时序：原版 EvokerFangs.tick 在 `--warmupDelay < 0` 时结算，delay=0 的
// 尖牙在生成后的第 1 个 tick 命中；gmcs 的 tickEvokerFangs 与生成在同一 tick
// 内、且会先递减一次，因此 Warmup 写 delay+evokerFangTickOffset，保证 delay=0
// 的尖牙到下一个 tick 才结算。
const (
	evokerFangDamage float32 = 6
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
	// evokerFangTickOffset 补偿 gmcs 在同一 tick 内先递减再结算的时序差。
	evokerFangTickOffset = 2
)

// 原版唤魔者召唤恼鬼的数量上限：Evoker 在 16 格内已有 8 只及以上恼鬼时
// （getEntitiesOfClass(Vex.class, getBoundingBox().inflate(16.0))）不再施放召唤
// 法术。
const (
	evokerVexCap       = 8
	evokerVexCapRadius = 16.0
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
	if distanceSq < evokerFangNearRangeSq {
		placements := make([]evokerFangPlacement, 0, evokerFangRingCount+evokerFangOuterCount)
		for i := 0; i < evokerFangRingCount; i++ {
			placements = append(placements, evokerFangPlacement{
				angle:  baseAngle + float64(i)*evokerFangRingAngleStep,
				radius: evokerFangRingRadius,
			})
		}
		for k := 0; k < evokerFangOuterCount; k++ {
			placements = append(placements, evokerFangPlacement{
				angle:  baseAngle + float64(k)*evokerFangOuterAngleStep + evokerFangOuterAngleOffset,
				radius: evokerFangOuterRadius,
				delay:  evokerFangOuterDelay,
			})
		}
		return placements
	}
	placements := make([]evokerFangPlacement, 0, evokerFangLineCount)
	for l := 0; l < evokerFangLineCount; l++ {
		placements = append(placements, evokerFangPlacement{
			angle:  baseAngle,
			radius: evokerFangLineSpacing * float64(l+1),
			delay:  l,
		})
	}
	return placements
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

// evokerFang 是一颗唤魔者尖牙；只存在于内存，Warmup 归零后结算并移除。
type evokerFang struct {
	ID         int32
	UUID       [16]byte
	Dim        world.Dimension
	X, Y, Z    float64
	Yaw        float32
	Warmup     int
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
	tx, ty, tz, _, _ := p.target.playerPosition()
	if s.evokerFangTypeID == 0 {
		// 注册表缺少尖牙实体：退回即时伤害，避免唤魔者完全失效。
		position := [3]float64{tx, ty, tz}
		s.damagePlayer(p.target, evokerFangDamage, "Evoker Fangs", p.ownerID, s.magicDamageTypeID, &position)
		return
	}
	dx, dy, dz := tx-p.x, ty-p.y, tz-p.z
	w := s.worldFor(p.dim)
	for _, placement := range evokerFangLayout(math.Atan2(dz, dx), dx*dx+dy*dy+dz*dz) {
		x := p.x + math.Cos(placement.angle)*placement.radius
		z := p.z + math.Sin(placement.angle)*placement.radius
		y := ty
		if w != nil {
			if ground, ok := w.GroundYLoaded(int(math.Floor(x)), int(math.Floor(z))); ok {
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
			Warmup:     placement.delay + evokerFangTickOffset,
			OwnerMobID: p.ownerID,
			OwnerName:  p.ownerName,
		}
		packet := protocol.EncodeAddEntity(fang.ID, fang.UUID, s.evokerFangTypeID,
			x, y, z, 0, 0, 0, fang.Yaw, 0)
		s.entityMu.Lock()
		if s.evokerFangs == nil {
			s.evokerFangs = make(map[int32]*evokerFang)
		}
		s.evokerFangs[fang.ID] = fang
		s.entityMu.Unlock()
		s.broadcastToNearby(p.dim, packet, x, z, s.playerSnapshot())
	}
}

// tickEvokerFangs 推进尖牙：Warmup 归零后移除并对周围玩家/生物造成伤害。
func (s *Server) tickEvokerFangs(players []*session) {
	type fangTrigger struct {
		fang *evokerFang
	}
	var due []fangTrigger
	s.entityMu.Lock()
	for id, fang := range s.evokerFangs {
		fang.Warmup--
		if fang.Warmup <= 0 {
			due = append(due, fangTrigger{fang: fang})
			delete(s.evokerFangs, id)
		}
	}
	s.entityMu.Unlock()
	if len(due) == 0 {
		return
	}
	for _, trigger := range due {
		fang := trigger.fang
		s.broadcastToNearby(fang.Dim, protocol.EncodeRemoveEntities([]int32{fang.ID}),
			fang.X, fang.Z, players)
		position := [3]float64{fang.X, fang.Y + 1, fang.Z}
		for _, player := range players {
			if player == nil || !player.isJoined() || player.dimensionID() != fang.Dim ||
				player.entityID == fang.OwnerMobID || !player.canBeAttacked() {
				continue
			}
			px, py, pz, _, _ := player.playerPosition()
			if math.Hypot(px-fang.X, pz-fang.Z) <= 1.0 && math.Abs(py-fang.Y) <= 2 {
				s.damagePlayer(player, evokerFangDamage, "Evoker Fangs", fang.OwnerMobID, s.mobAttackDamageTypeID, &position)
			}
		}
		// 尖牙也伤害周围生物（跳过召唤者）。damageMob 要求持有 entityMu。
		s.entityMu.Lock()
		var envs []mobEnvironment
		var owner *mob
		if fang.OwnerMobID != 0 {
			owner = s.mobs[fang.OwnerMobID]
		}
		for _, mob := range s.mobs {
			if mob == nil || mob.Dead || mob.Dim != fang.Dim || mob.ID == fang.OwnerMobID {
				continue
			}
			if math.Hypot(mob.X-fang.X, mob.Z-fang.Z) > 1.0 || math.Abs(mob.Y-fang.Y) > 2 {
				continue
			}
			env := mobEnvironment{dim: fang.Dim, kind: mob.Kind, x: mob.X, z: mob.Z}
			if s.damageMobFrom(owner, mob, evokerFangDamage, s.mobAttackDamageTypeID, &env) {
				envs = append(envs, env)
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
}
