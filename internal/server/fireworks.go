//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	maxActiveFireworks    = 128
	maxFireworkFlight     = 10
	maxFireworkLifeTicks  = 200
	maxFireworkExplosions = 8
)

// useFireworkRocket 生成烟花火箭实体并消耗物品。飞行时长按原版
// fireworks.flight：10*(flight+1) tick；寿命结束时只播放爆炸粒子，
// 不破坏方块。
func (s *Server) useFireworkRocket(player *session, slot int, stack item.Stack) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if slot < 0 || slot > item.SlotOffhand {
		return
	}
	if s.fireworkRocketTypeID == 0 || s.fireworkRocketItemID == 0 {
		return
	}
	rocket, ok := stack.Fireworks()
	life := 20
	if ok {
		flight := int(rocket.Flight)
		if flight < 0 {
			flight = 0
		} else if flight > maxFireworkFlight {
			flight = maxFireworkFlight
		}
		life = 10*(flight+1) + s.nextInt(6) + s.nextInt(7)
		if life < 1 {
			life = 1
		} else if life > maxFireworkLifeTicks {
			life = maxFireworkLifeTicks
		}
	}
	px, py, pz, yaw, pitch := player.playerPosition()
	if !finitePose(px, py, pz, yaw, pitch) {
		return
	}
	if !s.consumeItemMatching(player, slot, s.fireworkRocketItemID) {
		return
	}
	// 滑翔中使用烟花：原版 FireworkRocketEntity 挂到滑翔实体上，并在火箭
	// 寿命内每 tick 给实体施加一次加速（v += look×0.1 + (look×1.5-v)×0.5）。
	// 这里同时生成一个挂载火箭实体（每 tick 跟随玩家位置，供其他客户端
	// 看到滑翔加速特效）并把加速记到会话，由 tickElytraGlide 逐 tick 施加。
	// 实体本身不重复施加物理加速，避免双倍推进。
	if player.elytraGliding.Load() {
		projectile := s.spawnFireworkProjectile(player.dimensionID(), px, py+0.5, pz,
			0, 0, 0, player.entityID, stack, life, rocket.Explosions)
		if projectile != nil {
			s.entityMu.Lock()
			projectile.FireworkAttachedPlayerID = player.entityID
			s.entityMu.Unlock()
		}
		lookX, lookY, lookZ := elytraLookVector(yaw, pitch)
		if !finitePosition(lookX, lookY, lookZ) {
			return
		}
		player.physicsMu.Lock()
		velocity := elytraVelocity{
			x: player.horizontalVelocityX,
			y: player.verticalVelocity,
			z: player.horizontalVelocityZ,
		}
		player.elytraRocketTicks = life
		player.physicsMu.Unlock()
		boosted := elytraFireworkBoost(velocity, elytraVelocity{x: lookX, y: lookY, z: lookZ})
		if !finitePosition(boosted.x, boosted.y, boosted.z) {
			return
		}
		player.physicsMu.Lock()
		player.horizontalVelocityX = boosted.x
		player.verticalVelocity = boosted.y
		player.horizontalVelocityZ = boosted.z
		player.physicsMu.Unlock()
		player.tryWrite(protocol.EncodeEntityVelocity(player.entityID, boosted.x, boosted.y, boosted.z))
		return
	}
	// 手持烟花火箭时沿视线方向发射；若视线几乎水平仍保留少量上升速度。
	sinYaw, cosYaw := math.Sincos(float64(yaw) * r1308DegToRad)
	dirX := -sinYaw
	dirZ := cosYaw
	dirY := -math.Sin(float64(pitch) * r1308DegToRad)
	vx, vy, vz := dirX*0.35, dirY*0.35+0.25, dirZ*0.35
	s.spawnFireworkProjectile(player.dimensionID(), px, py+1.6, pz,
		vx, vy, vz, player.entityID, stack, life, rocket.Explosions)
}

// spawnFireworkProjectile 生成携带完整 fireworks 组件的烟花火箭实体，并在
// 首个 Add Entity 后立即同步 item_stack 元数据（客户端据此渲染颜色/形状）。
func (s *Server) spawnFireworkProjectile(dim world.Dimension, x, y, z, vx, vy, vz float64,
	ownerID int32, stack item.Stack, life int, explosions []item.FireworkExplosion) *arrowEntity {
	if s == nil || !s.arrowsEnabled || s.fireworkRocketTypeID == 0 || s.fireworkRocketItemID == 0 {
		return nil
	}
	if !finitePosition(x, y, z) || !finitePosition(vx, vy, vz) {
		return nil
	}
	if life < 1 {
		life = 1
	} else if life > maxFireworkLifeTicks {
		life = maxFireworkLifeTicks
	}
	if len(explosions) > maxFireworkExplosions {
		explosions = explosions[:maxFireworkExplosions]
	}
	shown := stack
	shown.Count = 1
	yaw, pitch := projectileRotFromVelocity(vx, vy, vz)
	projectile := &arrowEntity{
		ID:                 s.entityIDs.Add(1),
		UUID:               newEntityUUID(),
		Dim:                dim,
		X:                  x,
		Y:                  y,
		Z:                  z,
		VelX:               vx,
		VelY:               vy,
		VelZ:               vz,
		OwnerID:            ownerID,
		Yaw:                yaw,
		Pitch:              pitch,
		TypeID:             s.fireworkRocketTypeID,
		ItemID:             s.fireworkRocketItemID,
		ItemStack:          shown,
		NoDrop:             true,
		Firework:           true,
		FireworkLife:       life,
		FireworkExplosions: append([]item.FireworkExplosion(nil), explosions...),
	}
	s.entityMu.Lock()
	fireworkCount := 0
	for _, existing := range s.arrows {
		if existing != nil && existing.Firework {
			fireworkCount++
		}
	}
	if fireworkCount >= maxActiveFireworks {
		s.entityMu.Unlock()
		return nil
	}
	s.arrows[projectile.ID] = projectile
	targets := s.markTrackedNearbyLocked(dim, x, z, nil, projectile.ID)
	add := s.arrowAddEntityPacket(projectile)
	var slotBuf [64]byte
	metadata := protocol.EncodeEntityMetadataItem(projectile.ID, shown.AppendSlot(slotBuf[:0]))
	s.entityMu.Unlock()
	for _, player := range targets {
		player.tryWrite(add)
		player.tryWrite(metadata)
	}
	return projectile
}

func (s *Server) resolveFireworkIDs() {
	if id, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:firework_rocket"); ok {
		s.fireworkRocketTypeID = id
	}
	if id, ok := registry.ItemID("minecraft:firework_rocket"); ok == nil {
		s.fireworkRocketItemID = id
	}
}
