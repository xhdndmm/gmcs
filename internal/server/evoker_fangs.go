//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// evokerFangWarmup 是尖牙出现到造成伤害的延迟（原版 EvokerFangs 的
// warmupDelay=20）。
const evokerFangWarmup = 20

// evokerFang 是一颗唤魔者尖牙；只存在于内存，20 tick 后结算并移除。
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

// spawnEvokerFangLine 从唤魔者向目标生成 5 颗等距尖牙。原版按 1 格
// 递进；这里以目标为终点均分，保证 2–12 格射程内都能覆盖到目标。
func (s *Server) spawnEvokerFangLine(p pendingEvokerFang) {
	if p.target == nil || !p.target.isJoined() || p.target.dimensionID() != p.dim {
		return
	}
	if s.evokerFangTypeID == 0 {
		// 注册表缺少尖牙实体：退回旧的即时伤害，避免唤魔者完全失效。
		px, py, pz, _, _ := p.target.playerPosition()
		position := [3]float64{px, py, pz}
		s.damagePlayer(p.target, 6, "Evoker Fangs", p.ownerID, s.magicDamageTypeID, &position)
		return
	}
	tx, ty, tz, _, _ := p.target.playerPosition()
	w := s.worldFor(p.dim)
	const count = 5
	for i := 1; i <= count; i++ {
		t := float64(i) / count
		x := p.x + (tx-p.x)*t
		z := p.z + (tz-p.z)*t
		y := ty
		if w != nil {
			if ground, ok := w.GroundY(int(math.Floor(x)), int(math.Floor(z))); ok {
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
			Yaw:        float32(math.Atan2(-(tx-x), tz-z) * 180 / math.Pi),
			Warmup:     evokerFangWarmup,
			OwnerMobID: p.ownerID,
			OwnerName:  p.ownerName,
		}
		s.entityMu.Lock()
		if s.evokerFangs == nil {
			s.evokerFangs = make(map[int32]*evokerFang)
		}
		s.evokerFangs[fang.ID] = fang
		s.entityMu.Unlock()
		packet := protocol.EncodeAddEntity(fang.ID, fang.UUID, s.evokerFangTypeID,
			fang.X, fang.Y, fang.Z, 0, 0, 0, fang.Yaw, 0)
		s.broadcastToNearby(p.dim, packet, fang.X, fang.Z, s.playerSnapshot())
	}
}

// tickEvokerFangs 推进尖牙：20 tick 后移除并对周围玩家/生物造成 6 点伤害。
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
				s.damagePlayer(player, 6, "Evoker Fangs", fang.OwnerMobID, s.mobAttackDamageTypeID, &position)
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
			if s.damageMobFrom(owner, mob, 6, s.mobAttackDamageTypeID, &env) {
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
