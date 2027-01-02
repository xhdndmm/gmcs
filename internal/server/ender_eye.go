//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"log/slog"
	"math"
	"math/rand"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
	"gmcs/internal/world/vanilla"
)

const (
	eyeOfEnderTypeName = "minecraft:eye_of_ender"
	eyeOfEnderLifeMax  = 80
	maxEyeOfEnders     = 256
	// worldEventEyeOfEnderShatter 对应原版 LevelEvent.PARTICLES_EYE_OF_ENDER_DEATH (2003)。
	worldEventEyeOfEnderShatter = 2003
)

type r1808EnderEyeIDs struct {
	launchSound    cachedStaticID
	deathSound     cachedStaticID
	enderEyeItemID int32
}

var r1808EnderEyeTable = sync.OnceValue(func() r1808EnderEyeIDs {
	launchID, launchOK := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.ender_eye.launch")
	deathID, deathOK := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.ender_eye.death")
	return r1808EnderEyeIDs{
		launchSound:    cachedStaticID{id: launchID, ok: launchOK},
		deathSound:     cachedStaticID{id: deathID, ok: deathOK},
		enderEyeItemID: r1808LookupItemID("minecraft:ender_eye"),
	}
})

// eyeOfEnderEntity 是原版 EyeOfEnder（minecraft:eye_of_ender）飞行实体。
// 投掷后朝目标要塞水平飞行并缓慢抬升，80 tick 后按 80% 概率掉落末影之眼或
// 20% 概率碎裂并广播 2003 粒子与碎裂音效；字段由 Server.entityMu 保护。
type eyeOfEnderEntity struct {
	ID                int32
	UUID              [16]byte
	Dim               world.Dimension
	X, Y, Z           float64
	VX, VY, VZ        float64
	TargetX           float64
	TargetY           float64
	TargetZ           float64
	Life              int
	SurviveAfterDeath bool
}

type eyeOfEnderFinish struct {
	id      int32
	dim     world.Dimension
	x, y, z float64
	survive bool
}

func (s *Server) resolveEyeOfEnderID() {
	if s == nil {
		return
	}
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", eyeOfEnderTypeName)
	if !ok {
		slog.Warn("缺少末影之眼实体类型，末影之眼将回退到文本提示")
		return
	}
	s.eyeOfEnderTypeID = typeID
}

// spawnEyeOfEnder 创建并广播一颗飞向 (targetX, targetY, targetZ) 的末影之眼实体。
func (s *Server) spawnEyeOfEnder(dim world.Dimension, x, y, z, targetX, targetY, targetZ float64, survive bool) *eyeOfEnderEntity {
	if s == nil || s.eyeOfEnderTypeID == 0 ||
		!finitePosition(x, y, z) || !finitePosition(targetX, targetY, targetZ) {
		return nil
	}
	eye := &eyeOfEnderEntity{
		ID:                s.entityIDs.Add(1),
		UUID:              newEntityUUID(),
		Dim:               dim,
		X:                 x,
		Y:                 y,
		Z:                 z,
		TargetX:           targetX,
		TargetY:           targetY,
		TargetZ:           targetZ,
		SurviveAfterDeath: survive,
	}
	// 按原版 EyeOfEnder.signalTo：距离超过 12 格时沿水平方向取 12 格引导点。
	dx, dz := targetX-x, targetZ-z
	dist := math.Hypot(dx, dz)
	if dist > 12 {
		eye.TargetX = x + dx/dist*12
		eye.TargetZ = z + dz/dist*12
		eye.TargetY = y + 8
	}
	s.entityMu.Lock()
	if s.eyeOfEnders == nil {
		s.eyeOfEnders = make(map[int32]*eyeOfEnderEntity)
	}
	if len(s.eyeOfEnders) >= maxEyeOfEnders {
		s.entityMu.Unlock()
		return nil
	}
	s.eyeOfEnders[eye.ID] = eye
	s.entityMu.Unlock()

	addPkt := protocol.EncodeAddEntity(eye.ID, eye.UUID, s.eyeOfEnderTypeID, x, y, z, 0, 0, 0, 0, 0)
	s.writeToNearbyPlayers(addPkt, dim, x, z, nil)
	if launch := r1808EnderEyeTable().launchSound; launch.ok {
		s.playSoundAt(dim, x, y, z, launch.id)
	}
	return eye
}

// tickEyeOfEnders 推进所有飞行中的末影之眼实体（每 tick 调用）。
func (s *Server) tickEyeOfEnders(players []*session) {
	if s == nil {
		return
	}
	s.entityMu.Lock()
	n := len(s.eyeOfEnders)
	if n == 0 {
		s.entityMu.Unlock()
		return
	}
	type moveBroadcast struct {
		dim    world.Dimension
		x, z   float64
		packet []byte
	}
	var movesBuf [8]moveBroadcast
	moves := movesBuf[:0]
	if len(players) > 0 && n > len(movesBuf) {
		moves = make([]moveBroadcast, 0, n)
	}
	var finishedBuf [4]eyeOfEnderFinish
	finished := finishedBuf[:0]
	for id, eye := range s.eyeOfEnders {
		if eye == nil || !finitePosition(eye.X, eye.Y, eye.Z) ||
			!finitePosition(eye.TargetX, eye.TargetY, eye.TargetZ) {
			delete(s.eyeOfEnders, id)
			continue
		}
		dx := eye.TargetX - eye.X
		dz := eye.TargetZ - eye.Z
		distSq := dx*dx + dz*dz
		dist := math.Sqrt(distSq)
		speed := math.Sqrt(eye.VX*eye.VX + eye.VZ*eye.VZ)
		targetSpeed := speed + (0.0025-speed)*0.025
		if dist < 1.0 {
			targetSpeed *= 0.8
			eye.VY *= 0.8
		}
		if dist > 1e-6 {
			if speed < 0.25 && dist >= 1.0 {
				targetSpeed = math.Min(0.35, speed+0.03)
			}
			invDist := targetSpeed / dist
			eye.VX = dx * invDist
			eye.VZ = dz * invDist
		}
		if eye.Y < eye.TargetY {
			eye.VY += (1.0 - eye.VY) * 0.014999999664723873
		} else {
			eye.VY += (-1.0 - eye.VY) * 0.014999999664723873
		}
		// 限制垂直速度避免过冲。
		if eye.VY > 0.2 {
			eye.VY = 0.2
		} else if eye.VY < -0.2 {
			eye.VY = -0.2
		}
		eye.X += eye.VX
		eye.Y += eye.VY
		eye.Z += eye.VZ
		eye.Life++
		if eye.Life > eyeOfEnderLifeMax {
			delete(s.eyeOfEnders, id)
			finished = append(finished, eyeOfEnderFinish{
				id: id, dim: eye.Dim, x: eye.X, y: eye.Y, z: eye.Z, survive: eye.SurviveAfterDeath,
			})
			continue
		}
		if len(players) > 0 {
			pkt := protocol.EncodeEntityPositionSync(
				eye.ID, eye.X, eye.Y, eye.Z, eye.VX, eye.VY, eye.VZ, 0, 0, false,
			)
			moves = append(moves, moveBroadcast{dim: eye.Dim, x: eye.X, z: eye.Z, packet: pkt})
		}
	}
	s.entityMu.Unlock()

	const broadcastDistSq = 64 * 64
	for _, mv := range moves {
		for _, p := range players {
			if p == nil || p.dimensionID() != mv.dim {
				continue
			}
			px, _, pz, _, _ := p.playerPosition()
			pdx, pdz := px-mv.x, pz-mv.z
			if pdx*pdx+pdz*pdz <= broadcastDistSq {
				p.tryWrite(mv.packet)
			}
		}
	}
	if len(finished) == 0 {
		return
	}
	ids := r1808EnderEyeTable()
	var rmIDs [1]int32
	for _, fin := range finished {
		rmIDs[0] = fin.id
		rmPkt := protocol.EncodeRemoveEntities(rmIDs[:])
		for _, p := range players {
			if p == nil {
				continue
			}
			if p.dimensionID() == fin.dim {
				p.tryWrite(rmPkt)
			}
		}
		if fin.survive {
			if ids.enderEyeItemID > 0 {
				s.spawnItem(fin.dim, item.Stack{ItemID: ids.enderEyeItemID, Count: 1}, fin.x, fin.y, fin.z, 0, 0.05, 0, 10)
			}
		} else {
			if ids.deathSound.ok {
				s.playSoundAt(fin.dim, fin.x, fin.y, fin.z, ids.deathSound.id)
			}
			evPkt := protocol.EncodeWorldEvent(worldEventEyeOfEnderShatter,
				int(math.Floor(fin.x)), int(math.Floor(fin.y)), int(math.Floor(fin.z)), 0, false)
			for _, p := range players {
				if p == nil || p.dimensionID() != fin.dim {
					continue
				}
				px, _, pz, _, _ := p.playerPosition()
				pdx, pdz := px-fin.x, pz-fin.z
				if pdx*pdx+pdz*pdz <= broadcastDistSq {
					p.tryWrite(evPkt)
				}
			}
		}
	}
}

// useEnderEye 在主世界定位最近要塞并投掷真实 minecraft:eye_of_ender 飞行实体，
// 同时向玩家反馈方向提示并按原版规则消耗一个末影之眼。
func (s *Server) useEnderEye(player *session) {
	if s == nil || player == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if player.dimensionID() != world.DimensionOverworld {
		player.tryWrite(protocol.EncodeSystemChat("末影之眼只在主世界指向要塞。"))
		return
	}
	px, py, pz, _, _ := player.playerPosition()
	cx, cz := int(math.Floor(px))>>4, int(math.Floor(pz))>>4
	x, z, ok := vanilla.LocateStructure(s.config.WorldSeed, "minecraft:overworld", "minecraft:stronghold", cx, cz, 12)
	if !ok {
		player.tryWrite(protocol.EncodeSystemChat("没有找到要塞。"))
		return
	}
	targetX, targetZ := float64(x*16+8), float64(z*16+8)
	dx, dz := targetX-px, targetZ-pz
	distance := math.Hypot(dx, dz)
	direction := "东"
	switch {
	case dz < -math.Abs(dx):
		direction = "北"
	case dz > math.Abs(dx):
		direction = "南"
	case dx < 0:
		direction = "西"
	}
	survive := rand.Intn(5) > 0
	s.spawnEyeOfEnder(player.dimensionID(), px, py+1.62, pz, targetX, py, targetZ, survive)
	player.tryWrite(protocol.EncodeSystemChat(fmt.Sprintf(
		"末影之眼指向%s，最近要塞约 %.0f 格。", direction, distance)))
	if player.gameModeID() != uint8(config.GameModeCreative) {
		s.consumeSelectedItem(player, "minecraft:ender_eye")
	}
}
