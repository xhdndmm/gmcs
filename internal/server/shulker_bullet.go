//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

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
	if shot.target == nil || s.shulkerBulletTypeID == 0 {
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
	s.shulkerBullets[b.ID] = b
	s.entityMu.Unlock()
	s.writeToNearbyPlayers(packet, dim, x, z, nil)
}

func (s *Server) tickShulkerBullets() {
	s.entityMu.Lock()
	list := make([]*shulkerBullet, 0, len(s.shulkerBullets))
	for _, b := range s.shulkerBullets {
		list = append(list, b)
	}
	s.entityMu.Unlock()
	for _, b := range list {
		b.Age++
		if b.Target == nil || b.Target.isDead() || b.Target.dimensionID() != b.Dim || b.Age > 200 {
			s.removeShulkerBullet(b)
			continue
		}
		px, py, pz, _, _ := b.Target.playerPosition()
		dx, dy, dz := px-b.X, py+1-b.Y, pz-b.Z
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if distance <= 0.9 {
			position := [3]float64{b.X, b.Y, b.Z}
			s.damagePlayer(b.Target, b.Damage, "a shulker bullet", 0, s.magicDamageTypeID, &position)
			if packet := b.Target.applyEffect(registry.MobEffectLevitation, 10*20, 0, false); packet != nil {
				b.Target.tryWrite(packet)
			}
			s.removeShulkerBullet(b)
			continue
		}
		step := math.Min(0.7, distance)
		b.X += dx / distance * step
		b.Y += dy / distance * step
		b.Z += dz / distance * step
		packet := protocol.EncodeEntityPositionSync(b.ID, b.X, b.Y, b.Z, 0, 0, 0, 0, 0, true)
		s.writeToNearbyPlayers(packet, b.Dim, b.X, b.Z, nil)
	}
}

func (s *Server) removeShulkerBullet(b *shulkerBullet) {
	s.entityMu.Lock()
	delete(s.shulkerBullets, b.ID)
	s.entityMu.Unlock()
	s.broadcastToNearby(b.Dim, protocol.EncodeRemoveEntities([]int32{b.ID}), b.X, b.Z, s.playerSnapshot())
}

func (s *Server) resolveShulkerBulletID() {
	id, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:shulker_bullet")
	if ok {
		s.shulkerBulletTypeID = id
	}
}
