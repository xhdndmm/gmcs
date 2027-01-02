//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const maxActiveShulkerBullets = 128

// shulkerBullet 是潜影贝弹射物的轻量实体。原版沿轴追踪目标并在命中时
// 造成伤害与漂浮；这里使用直线追踪，保留可见实体、速度和命中效果。
type shulkerBullet struct {
	ID      int32
	UUID    [16]byte
	Dim     world.Dimension
	X, Y, Z float64
	Target  *session
	Damage  float32
	Age     int
	TypeID  int32
}

type pendingShulkerShot struct {
	dim     world.Dimension
	x, y, z float64
	target  *session
}

func (s *Server) spawnShulkerBullet(shot pendingShulkerShot) {
	if s == nil || shot.target == nil || s.shulkerBulletTypeID == 0 {
		return
	}
	if shot.target.isDead() || shot.target.gameModeID() == uint8(config.GameModeSpectator) || shot.target.dimensionID() != shot.dim {
		return
	}
	if !finitePosition(shot.x, shot.y, shot.z) {
		return
	}
	if _, ok := world.SectionIndex(int(math.Floor(shot.y))); !ok {
		return
	}
	b := &shulkerBullet{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: shot.dim,
		X: shot.x, Y: shot.y, Z: shot.z, Target: shot.target, Damage: 4,
		TypeID: s.shulkerBulletTypeID,
	}
	packet := protocol.EncodeAddEntity(b.ID, b.UUID, b.TypeID, b.X, b.Y, b.Z, 0, 0, 0, 0, 0)
	dim, x, z := b.Dim, b.X, b.Z
	s.entityMu.Lock()
	if s.shulkerBullets == nil {
		s.shulkerBullets = make(map[int32]*shulkerBullet)
	}
	if len(s.shulkerBullets) >= maxActiveShulkerBullets {
		s.entityMu.Unlock()
		return
	}
	s.shulkerBullets[b.ID] = b
	s.entityMu.Unlock()
	s.writeToNearbyPlayers(packet, dim, x, z, nil)
}

func (s *Server) tickShulkerBullets() {
	if s == nil {
		return
	}
	s.entityMu.Lock()
	if len(s.shulkerBullets) == 0 {
		s.entityMu.Unlock()
		return
	}
	var stackBuf [maxActiveShulkerBullets]*shulkerBullet
	list := stackBuf[:0]
	for id, b := range s.shulkerBullets {
		if b == nil {
			delete(s.shulkerBullets, id)
			continue
		}
		list = append(list, b)
	}
	s.entityMu.Unlock()
	for _, b := range list {
		s.entityMu.Lock()
		b.Age++
		age, dim, bx, by, bz, target, dmg := b.Age, b.Dim, b.X, b.Y, b.Z, b.Target, b.Damage
		s.entityMu.Unlock()
		if target == nil || target.isDead() || target.gameModeID() == uint8(config.GameModeSpectator) ||
			target.dimensionID() != dim || age > 200 || !finitePosition(bx, by, bz) || !isFiniteFloat32(dmg) || dmg < 0 {
			s.removeShulkerBullet(b)
			continue
		}
		px, py, pz, _, _ := target.playerPosition()
		if !finitePosition(px, py, pz) {
			s.removeShulkerBullet(b)
			continue
		}
		dx, dy, dz := px-bx, py+1-by, pz-bz
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if !finiteFloat(distance) {
			s.removeShulkerBullet(b)
			continue
		}
		if distance <= 0.9 {
			position := [3]float64{bx, by, bz}
			s.damagePlayer(target, dmg, "a shulker bullet", 0, s.magicDamageTypeID, &position)
			if packet := target.applyEffect(registry.MobEffectLevitation, 10*20, 0, false); packet != nil {
				target.tryWrite(packet)
			}
			s.removeShulkerBullet(b)
			continue
		}
		step := math.Min(0.7, distance)
		nx := bx + dx/distance*step
		ny := by + dy/distance*step
		nz := bz + dz/distance*step
		if !finitePosition(nx, ny, nz) {
			s.removeShulkerBullet(b)
			continue
		}
		s.entityMu.Lock()
		b.X, b.Y, b.Z = nx, ny, nz
		s.entityMu.Unlock()
		packet := protocol.EncodeEntityPositionSync(b.ID, nx, ny, nz, 0, 0, 0, 0, 0, true)
		s.writeToNearbyPlayers(packet, dim, nx, nz, nil)
	}
}

func (s *Server) removeShulkerBullet(b *shulkerBullet) {
	if s == nil || b == nil {
		return
	}
	s.entityMu.Lock()
	delete(s.shulkerBullets, b.ID)
	dim, x, z, id := b.Dim, b.X, b.Z, b.ID
	s.entityMu.Unlock()
	if finitePosition(x, 0, z) {
		var idBuf [1]int32
		idBuf[0] = id
		s.broadcastToNearby(dim, protocol.EncodeRemoveEntities(idBuf[:]), x, z, s.playerSnapshot())
	}
}

func (s *Server) resolveShulkerBulletID() {
	if s == nil {
		return
	}
	id, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:shulker_bullet")
	if ok {
		s.shulkerBulletTypeID = id
	}
}
