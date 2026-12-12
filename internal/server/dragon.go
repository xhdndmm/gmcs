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

// 末影龙与末地水晶。
//
// 原版 EnderDragon 的完整路径点 AI（盘旋/俯冲/栖息/龙息）非常复杂；本实现
// 在原有“固定环绕 + 近战受伤”的基础上补齐了可玩的 Boss 循环：
//   - 10 颗末地水晶生成在末地黑曜石柱环上；存活且与龙相连（同维度、水平与
//     垂直距离都在 32 格内）的水晶每 10 tick 为龙恢复 1 点生命，上限 200；
//     水晶被摧毁后治疗立即停止；
//     （周期/半径按资料近似，未逐个 jar 逐行校验）
//   - 龙每 600 tick 进入一次 200 tick 的栖息阶段，落在 (0, 70, 0)，每 20 tick
//     对 12 格内玩家造成 2 点龙息伤害；
//   - 环绕阶段周期性向末地玩家发射龙火球；火球命中后留下持续造成龙息伤害并
//     随时间缩小的区域云（见 dragon_breath.go）；
//   - 攻击水晶会销毁它并产生爆炸；龙死亡后移除 Boss 血条。
//
// 这不是逐字节移植的 EnderDragon 路径点 AI；栖息/龙息是明确记录的近似实现。
type endCrystal struct {
	ID      int32
	UUID    [16]byte
	Dim     world.Dimension
	X, Y, Z float64
	Dead    bool
}

type dragonEntity struct {
	ID      int32
	UUID    [16]byte
	Dim     world.Dimension
	X, Y, Z float64
	Yaw     float32
	Health  float32
	Angle   float64
	Dead    bool
	// OrbitTicks 是距离下一次栖息阶段的盘旋 tick；PerchTicks 是剩余栖息 tick；
	// BreathTicks 是龙息喷发间隔；HealTicks 是水晶治疗周期。
	OrbitTicks  int
	PerchTicks  int
	BreathTicks int
	HealTicks   int
	BeamTicks   int
	// DiveTicks/DiveCooldown/DivePlayer 是简化的俯冲攻击阶段。
	DiveTicks    int
	DiveCooldown int
	DivePlayer   *session
	DiveX        float64
	DiveY        float64
	DiveZ        float64
	// FireballCooldown 是下一次末影龙火球的剩余 tick。
	FireballCooldown int
	// Fireballs 是仍在飞行、尚未结算的龙火球跟踪项；BreathClouds 是火球
	// 命中后留下的龙息区域云（见 dragon_breath.go）。二者都受
	// Server.entityMu 保护，且随龙的生命周期存在。
	Fireballs    []*dragonFireballTrack
	BreathClouds []*dragonBreathCloud
}

const (
	// gameEventWinGame 是 ClientboundGameEvent 的 WIN_GAME 类型（1.21.11 = 4）。
	gameEventWinGame = 4
	dragonMaxHealth  = 200
	// dragonCrystalCount/Radius/Height 对应原版末地黑曜石柱环（近似坐标）。
	dragonCrystalCount  = 10
	dragonCrystalRadius = 42.0
	dragonCrystalHeight = 76.0
	// dragonPerchInterval/PerchTicks 是盘旋与栖息时长。
	dragonPerchInterval = 600
	dragonPerchTicks    = 200
	// dragonBreathInterval/Damage 是栖息阶段的龙息周期与单次伤害。
	dragonBreathInterval = 20
	dragonBreathDamage   = 2.0
	// dragonCrystalHealInterval 是每颗水晶的治疗周期（原版 10 tick）。
	dragonCrystalHealInterval = 10
	// dragonCrystalHealRange 是水晶治疗半径（原版 32 格）。
	dragonCrystalHealRange = 32.0
	dragonFireballInterval = 100
	dragonFireballSpeed    = 0.6
)

func (s *Server) tickDragon(players []*session) {
	var inEnd bool
	for _, player := range players {
		if player.isJoined() && player.dimensionID() == world.DimensionEnd {
			inEnd = true
			break
		}
	}
	if !inEnd || s.dragonTypeID == 0 {
		return
	}
	s.entityMu.Lock()
	if s.dragon == nil {
		if s.endExitPortalPresent() {
			s.entityMu.Unlock()
			return
		}
		dragon := &dragonEntity{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: world.DimensionEnd,
			X: 0, Y: 78, Z: 0, Health: dragonMaxHealth,
		}
		s.dragon = dragon
		s.spawnDragonCrystalsLocked()
		s.entityMu.Unlock()
		return
	}
	dragon := s.dragon
	if dragon.Dead {
		s.entityMu.Unlock()
		return
	}
	// 水晶治疗：每 10 tick 由每颗存活且相连的末地水晶恢复 1 点生命（见
	// tickDragonHealLocked）。
	s.tickDragonHealLocked(dragon)

	breath := false
	diveHit := false
	fireball := false
	var fireballX, fireballY, fireballZ float64
	var divePlayer *session
	if dragon.PerchTicks > 0 {
		dragon.PerchTicks--
		dragon.X, dragon.Y, dragon.Z = 0, 70, 0
		dragon.Yaw = 0
		dragon.BreathTicks++
		if dragon.BreathTicks >= dragonBreathInterval {
			dragon.BreathTicks = 0
			breath = true
		}
		if dragon.PerchTicks == 0 {
			dragon.OrbitTicks = 0
		}
	} else if dragon.DiveTicks > 0 {
		// 俯冲：直线逼近目标玩家，接近后造成一次撞击伤害，再回到环绕。
		dragon.DiveTicks--
		dx, dy, dz := dragon.DiveX-dragon.X, dragon.DiveY-dragon.Y, dragon.DiveZ-dragon.Z
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if distance > 1e-3 {
			step := math.Min(0.9, distance)
			dragon.X += dx / distance * step
			dragon.Y += dy / distance * step
			dragon.Z += dz / distance * step
			dragon.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
		}
		if distance <= 2.5 && dragon.DivePlayer != nil && !dragon.DivePlayer.isDead() {
			divePlayer = dragon.DivePlayer
			diveHit = true
			dragon.DiveTicks = 0
			dragon.DiveCooldown = 200
			dragon.OrbitTicks = 0
		} else if dragon.DiveTicks == 0 {
			dragon.DiveCooldown = 200
			dragon.OrbitTicks = 0
		}
	} else {
		dragon.OrbitTicks++
		if dragon.OrbitTicks >= dragonPerchInterval {
			dragon.PerchTicks = dragonPerchTicks
			dragon.BreathTicks = 0
			dragon.X, dragon.Y, dragon.Z = 0, 70, 0
			dragon.Yaw = 0
		} else {
			// 半径 40 的水平环绕；速度约为原版巡航速度的近似值。
			dragon.Angle += 0.012
			dragon.X = math.Cos(dragon.Angle) * 40
			dragon.Z = math.Sin(dragon.Angle) * 40
			dragon.Y = 78 + math.Sin(dragon.Angle*2)*4
			dragon.Yaw = float32(math.Atan2(-math.Sin(dragon.Angle), math.Cos(dragon.Angle))*180/math.Pi) + 90
			if dragon.DiveCooldown > 0 {
				dragon.DiveCooldown--
			}
			if dragon.DiveCooldown == 0 && dragon.OrbitTicks%120 == 0 {
				for _, player := range players {
					if !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
						continue
					}
					px, py, pz, _, _ := player.playerPosition()
					if math.Hypot(px-dragon.X, pz-dragon.Z) > 80 {
						continue
					}
					dragon.DivePlayer = player
					dragon.DiveX, dragon.DiveY, dragon.DiveZ = px, py, pz
					dragon.DiveTicks = 45
					break
				}
			}
			// 环绕阶段周期性向末地玩家发射龙火球；这是原版 EnderDragon
			// 火球攻击的可玩近似，命中后走现有爆炸投射物结算。
			if dragon.FireballCooldown > 0 {
				dragon.FireballCooldown--
			}
			if dragon.FireballCooldown == 0 && dragon.DiveTicks == 0 {
				for _, player := range players {
					if !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
						continue
					}
					px, py, pz, _, _ := player.playerPosition()
					if math.Hypot(px-dragon.X, pz-dragon.Z) > 80 {
						continue
					}
					fireball = true
					fireballX, fireballY, fireballZ = px, py+1.0, pz
					dragon.FireballCooldown = dragonFireballInterval
					break
				}
			}
		}
	}
	x, y, z, yaw := dragon.X, dragon.Y, dragon.Z, dragon.Yaw
	id := dragon.ID
	// 每 5 tick 更新水晶光束目标；原版客户端根据 BeamTarget 绘制治疗光束。
	dragon.BeamTicks++
	var beamPackets [][]byte
	if dragon.BeamTicks%5 == 0 {
		target := [3]int{int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))}
		for _, crystal := range s.dragonCrystals {
			if crystal.Dead || crystal.Dim != world.DimensionEnd {
				continue
			}
			beamPackets = append(beamPackets, protocol.EncodeEntityMetadataOptionalBlockPos(
				crystal.ID, protocol.EntityMetadataEndCrystalBeamTargetIndex, &target))
		}
	}
	s.entityMu.Unlock()
	if fireball {
		s.spawnDragonFireball(id, x, y, z, fireballX, fireballY, fireballZ)
	}
	packet := protocol.EncodeEntityPositionSync(id, x, y, z, 0, 0, 0, yaw, 0, true)
	s.broadcastToNearby(world.DimensionEnd, packet, x, z, players)
	for _, beam := range beamPackets {
		s.broadcastToNearby(world.DimensionEnd, beam, x, z, players)
	}
	if breath {
		s.dragonBreath(id, x, y, z, players)
	}
	if diveHit && divePlayer != nil {
		position := [3]float64{x, y, z}
		s.damagePlayer(divePlayer, 10, "dragon", id, s.mobAttackDamageTypeID, &position)
	}
}

// spawnDragonFireball 生成一枚从末影龙飞向目标点的龙火球。
func (s *Server) spawnDragonFireball(ownerID int32, x, y, z, targetX, targetY, targetZ float64) *arrowEntity {
	if s.dragonFireballTypeID == 0 {
		return nil
	}
	dx, dy, dz := targetX-x, targetY-y, targetZ-z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance < 1e-3 {
		return nil
	}
	speed := dragonFireballSpeed / distance
	arrow := s.spawnProjectile(world.DimensionEnd, x, y, z,
		dx*speed, dy*speed, dz*speed, 0, 0, 0, false, 0,
		s.dragonFireballTypeID, 0, "a dragon fireball")
	if arrow == nil {
		return nil
	}
	s.entityMu.Lock()
	arrow.Explode = true
	arrow.Flame = true
	arrow.NoDrop = true
	arrow.ShooterMobID = ownerID
	// 登记到射手龙名下：命中后由 tickDragonBreath 在命中点生成龙息云。
	if dragon := s.dragon; dragon != nil && dragon.ID == ownerID {
		dragon.Fireballs = append(dragon.Fireballs, &dragonFireballTrack{
			id: arrow.ID, arrow: arrow, lastSeen: s.gameTicks.Load(),
		})
	}
	s.entityMu.Unlock()
	return arrow
}

// endExitPortalPresent 报告已加载的末地世界中心是否存在出口传送门。
// 用于服务器重启后避免在末影龙已被击败的世界重新生成 Boss。
func (s *Server) endExitPortalPresent() bool {
	s.worldMu.RLock()
	w := s.worlds[world.DimensionEnd]
	s.worldMu.RUnlock()
	if w == nil {
		return false
	}
	for y := 0; y < 128; y++ {
		if isEndPortalState(w.BlockAtNoLoad(0, y, 0)) {
			return true
		}
	}
	return false
}

// tickDragonHealLocked 推进一次水晶治疗周期；调用方必须持有 entityMu。
// 治疗只作用于存活的末影龙：已击败（Dead 或生命归零）的龙不会被水晶复活。
// 与龙相连的水晶必须存活且位于末地（玩家在非末地放置的水晶只是实体），
// 并且水平/垂直距离都在 dragonCrystalHealRange 内。
func (s *Server) tickDragonHealLocked(dragon *dragonEntity) {
	if dragon == nil || dragon.Dead || dragon.Health <= 0 {
		return
	}
	dragon.HealTicks++
	if dragon.HealTicks < dragonCrystalHealInterval {
		return
	}
	dragon.HealTicks = 0
	if dragon.Health >= dragonMaxHealth {
		return
	}
	for _, crystal := range s.dragonCrystals {
		if crystal.Dead || crystal.Dim != world.DimensionEnd {
			continue
		}
		if math.Hypot(crystal.X-dragon.X, crystal.Z-dragon.Z) > dragonCrystalHealRange ||
			math.Abs(crystal.Y-dragon.Y) > dragonCrystalHealRange {
			continue
		}
		dragon.Health = min(dragonMaxHealth, dragon.Health+1)
	}
}

// spawnDragonCrystalsLocked 生成 10 颗末地水晶；调用方必须持有 entityMu。
func (s *Server) spawnDragonCrystalsLocked() []*endCrystal {
	if s.endCrystalTypeID == 0 {
		return nil
	}
	clear(s.dragonCrystals)
	for i := 0; i < dragonCrystalCount; i++ {
		angle := 2 * math.Pi * float64(i) / dragonCrystalCount
		x := math.Cos(angle) * dragonCrystalRadius
		z := math.Sin(angle) * dragonCrystalRadius
		crystal := &endCrystal{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: world.DimensionEnd,
			X: x,
			Y: dragonCrystalY(s.worldFor(world.DimensionEnd), x, z),
			Z: z,
		}
		s.dragonCrystals = append(s.dragonCrystals, crystal)
	}
	return s.dragonCrystals
}

// dragonCrystalY 返回末地黑曜石柱顶端的末地水晶 Y。原版 EndDragonFight
// 在每根 spike 的顶端生成水晶；gmcs 不再固定 y=64/76，而是读取已加载
// 末地世界该列最高固体方块，水晶放在其上方一格。读取不到区块时退回
// dragonCrystalHeight（旧近似值），保证没有世界数据的单元测试仍可运行。
func dragonCrystalY(w *world.World, x, z float64) float64 {
	if w == nil {
		return dragonCrystalHeight
	}
	column, ok := w.ColumnAt(int(math.Floor(x)), int(math.Floor(z)))
	if !ok || !column.HasSolid {
		return dragonCrystalHeight
	}
	return float64(column.SolidY + 1)
}

// dragonBreath 对栖息龙周围 12 格内的玩家造成一次龙息伤害。
func (s *Server) dragonBreath(id int32, x, y, z float64, players []*session) {
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if math.Hypot(px-x, pz-z) > 12 || math.Abs(py-y) > 12 {
			continue
		}
		position := [3]float64{x, y, z}
		s.damagePlayer(player, dragonBreathDamage, "dragon breath", id, s.magicDamageTypeID, &position)
	}
}

// destroyDragonCrystal 销毁一颗水晶并结算无方块破坏的爆炸伤害。
func (s *Server) destroyDragonCrystal(crystal *endCrystal) {
	if crystal == nil {
		return
	}
	s.entityMu.Lock()
	found := false
	for i, c := range s.dragonCrystals {
		if c == crystal && !c.Dead {
			c.Dead = true
			s.dragonCrystals = append(s.dragonCrystals[:i], s.dragonCrystals[i+1:]...)
			found = true
			break
		}
	}
	if !found {
		s.entityMu.Unlock()
		return
	}
	x, y, z, id := crystal.X, crystal.Y, crystal.Z, crystal.ID
	s.entityMu.Unlock()

	players := s.playerSnapshot()
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeEntityDestroy([]int32{id}), x, z, players)
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeExplosion(x, y, z, 6, 0, protocol.ParticleExplosionEmitter), x, z, players)
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		distance := math.Hypot(px-x, pz-z)
		if distance > 6 || math.Abs(py-y) > 6 {
			continue
		}
		damage := float32(6 * (1 - distance/8))
		if damage < 1 {
			damage = 1
		}
		position := [3]float64{x, y, z}
		s.damagePlayer(player, damage, "End Crystal", 0, s.explosionDamageTypeID, &position)
	}
}

// tryAttackDragonCrystal 处理玩家攻击末地水晶；命中并销毁返回 true。
func (s *Server) tryAttackDragonCrystal(player *session, targetID int32) bool {
	s.entityMu.Lock()
	var crystal *endCrystal
	for _, c := range s.dragonCrystals {
		if c.ID == targetID && !c.Dead {
			crystal = c
			break
		}
	}
	if crystal == nil {
		s.entityMu.Unlock()
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	if crystal.Dim != player.dimensionID() ||
		math.Hypot(px-crystal.X, pz-crystal.Z) > playerEntityInteractionRange(player) || math.Abs(py-crystal.Y) > 4 {
		s.entityMu.Unlock()
		return true
	}
	s.entityMu.Unlock()
	s.destroyDragonCrystal(crystal)
	return true
}

// damageDragon 结算玩家对末影龙的近战伤害。
func (s *Server) damageDragon(player *session, dragon *dragonEntity, damage float32) {
	s.entityMu.Lock()
	if dragon == nil || dragon.Dead || dragon.Health <= 0 {
		s.entityMu.Unlock()
		return
	}
	dragon.Health -= damage
	died := dragon.Health <= 0
	if died {
		dragon.Health = 0
		dragon.Dead = true
	}
	x, y, z := dragon.X, dragon.Y, dragon.Z
	id := dragon.ID
	s.entityMu.Unlock()
	position := [3]float64{x, y, z}
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeHurtAnimation(id, 0), x, z, s.playerSnapshot())
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeDamageEvent(id, s.playerAttackDamageTypeID, player.entityID, player.entityID, &position), x, z, s.playerSnapshot())
	if died {
		s.broadcastPacket(protocol.EncodeEntityEvent(id, protocol.EntityEventDeath))
		s.broadcastPacket(protocol.EncodeEntityDestroy([]int32{id}))
		// 龙死亡后发送 WIN_GAME，客户端显示“结束/制作人员名单”。
		s.broadcastToNearby(world.DimensionEnd, protocol.EncodeGameEvent(gameEventWinGame, 0), x, z, s.playerSnapshot())
		s.spawnEndExitPortalAndGateways()
	}
}

// endExitPortalY 是末地出口传送门方块所在的近似黑曜石平台高度。
// 原版由 EndDragonFight 在 (0, 64, 0) 附近构建 3×3 传送门并放置龙蛋；
// 这里保留同一中心区域，但把平台抬到中心岛表面之上，避免埋进末地石。
const endExitPortalRadius = 3

// spawnEndExitPortalAndGateways 在末影龙被击败后构建出口传送门、龙蛋
// 与环绕主岛的折跃门。该函数幂等；由 damageDragon 在广播死亡后调用。
func (s *Server) spawnEndExitPortalAndGateways() {
	w := s.worldFor(world.DimensionEnd)
	if w == nil {
		return
	}
	portalState, ok := registry.BlockStateIDs["minecraft:end_portal"]
	if !ok {
		return
	}
	bedrock := world.BedrockBlock
	air := world.AirBlock
	centerY := w.SurfaceY(0, 0) + 1
	if centerY < 64 {
		centerY = 64
	}
	// 3×3 末地传送门，外圈 5×5 黑曜石平台；先把中心柱清空到平台上方。
	for dx := -2; dx <= 2; dx++ {
		for dz := -2; dz <= 2; dz++ {
			x, z := dx, dz
			if w.SetBlock(x, centerY-1, z, bedrock) {
				s.broadcastBlockUpdate(world.DimensionEnd, x, centerY-1, z, int32(bedrock))
			}
			state := air
			if dx >= -1 && dx <= 1 && dz >= -1 && dz <= 1 {
				state = portalState
			}
			if w.SetBlock(x, centerY, z, state) {
				s.broadcastBlockUpdate(world.DimensionEnd, x, centerY, z, int32(state))
			}
			for dy := 1; dy <= 3; dy++ {
				if w.SetBlock(x, centerY+dy, z, air) {
					s.broadcastBlockUpdate(world.DimensionEnd, x, centerY+dy, z, int32(air))
				}
			}
		}
	}
	eggState, hasEgg := registry.BlockStateIDs["minecraft:dragon_egg"]
	if hasEgg && w.SetBlock(0, centerY+1, 0, eggState) {
		s.broadcastBlockUpdate(world.DimensionEnd, 0, centerY+1, 0, int32(eggState))
	}

	// 20 个折跃门：目标指向主岛外的固定外岛落点，避免再次回到中心。
	gatewayState, hasGateway := registry.BlockStateIDs["minecraft:end_gateway"]
	if !hasGateway {
		return
	}
	gatewayTypeID, hasGatewayType := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:end_gateway")
	for i := 0; i < 20; i++ {
		angle := 2 * math.Pi * float64(i) / 20
		gx := int(math.Round(math.Cos(angle) * 96))
		gz := int(math.Round(math.Sin(angle) * 96))
		gy := w.SurfaceY(gx, gz) + 2
		if gy < 64 {
			gy = 64
		}
		if w.SetBlock(gx, gy, gz, gatewayState) {
			s.broadcastBlockUpdate(world.DimensionEnd, gx, gy, gz, int32(gatewayState))
		}
		if hasGatewayType {
			_ = w.SetBlockEntity(gx, gy, gz, world.BlockEntity{
				TypeID:       gatewayTypeID,
				GatewayExit:  [3]int{gx * 4, gy, gz * 4},
				GatewayExact: false,
			})
		}
	}
}
