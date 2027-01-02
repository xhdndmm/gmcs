//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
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
//   - 龙每 600 tick 进入一次 200 tick 的栖息阶段，落在中心岛出口传送门/
//     地形上方（默认地形约 (0, 70, 0)，见 dragonPerchY），每 20 tick
//     对 12 格内玩家造成 2 点龙息伤害；栖息结束后经过 40 tick 起飞阶段
//     （原版 DragonPhase.TAKEOFF）回到环绕高度；
//   - 环绕阶段周期性向末地玩家发射龙火球；火球命中后留下持续造成龙息伤害并
//     随时间缩小的区域云（见 dragon_breath.go）；
//   - 存活水晶的治疗光束目标取龙的眼睛高度；龙死亡时清除光束。
//   - 攻击水晶会销毁它并产生爆炸；龙死亡后移除 Boss 血条。
//
// 这不是逐字节移植的 EnderDragon 路径点 AI；栖息/龙息是明确记录的近似实现。
type endCrystal struct {
	ID         int32
	UUID       [16]byte
	Dim        world.Dimension
	X, Y, Z    float64
	HideBottom bool
	BeamTarget *[3]int
	Dead       bool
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
	// DeathTicks 是 200 tick 死亡动画进度；DeathXPAwarded 记录已发放经验，
	// DeathFirstKill 决定首次击杀 12000 与后续 500 经验。
	DeathTicks     int
	DeathXPAwarded int32
	DeathFirstKill bool
	DeathFinished  bool
	DeathXP        int32
	// OrbitTicks 是距离下一次栖息阶段的盘旋 tick；PerchTicks 是剩余栖息 tick。
	OrbitTicks int
	PerchTicks int
	// TakeoffTicks 是栖息结束后的起飞阶段剩余 tick（原版 DragonPhase.TAKEOFF）。
	TakeoffTicks int
	// BreathTicks 是龙息喷发间隔；HealTicks 是水晶治疗周期。
	BreathTicks int
	HealTicks   int
	BeamTicks   int
	// PerchY 是栖息阶段的世界 Y，出生时由末地中心地形/出口传送门高度
	// 计算（见 dragonPerchY）；手工构造的实体为 0 时回退旧近似值。
	PerchY float64
	// Phase 是显式阶段状态机（与旧 tick 计数字段同步）。
	Phase dragonPhase
	// TargetPlayer 是当前追踪的最近末地玩家。
	TargetPlayer *session
	// DiveTicks/DiveCooldown/DivePlayer 是俯冲攻击阶段（CHARGING_PLAYER）。
	DiveTicks    int
	DiveCooldown int
	DivePlayer   *session
	DiveX        float64
	DiveY        float64
	DiveZ        float64
	// StrafePlayer/StrafeTicks/StrafeCooldown/StrafeFireballTicks/StrafeAngle
	// 保留给旧调用方；原版阶段状态见下方 Phase* 字段。
	StrafePlayer        *session
	StrafeTicks         int
	StrafeCooldown      int
	StrafeFireballTicks int
	StrafeAngle         float64
	// —— 原版 EnderDragon 阶段/飞行状态（对照 1.21.11 反编译） ——
	VelocityX, VelocityY, VelocityZ float64
	YawA                            float32
	HeadYaw                         float32
	FlightHistory                   [dragonHistoryLength]float64
	FlightHistoryX                  [dragonHistoryLength]float64
	FlightHistoryZ                  [dragonHistoryLength]float64
	FlightHistoryIndex              int
	FlightHistoryInit               bool
	FlightHistoryPosInit            bool
	PhaseTarget                     dragonPathPoint
	PhaseTargetValid                bool
	LeftTargets                     [16]dragonPhaseTarget
	Path                            dragonPathState
	StrafeAttackTarget              *session
	StrafeClockwise                 bool
	StrafeFireballCharge            int
	ChargeTarget                    dragonPathPoint
	ChargeTargetValid               bool
	TimeSinceCharge                 int
	FlameTicks                      int
	FlameCount                      int
	FlameCloudID                    int32
	ScanningTime                    int
	AttackingTicks                  int
	FirstTakeoffTick                bool
	SittingDamage                   float32
	Sensed                          map[*session]bool
	PhaseTicks                      int
	// Parts 是头/颈/身体/双翼/尾巴的独立世界坐标碰撞部位。
	Parts dragonPartsState
	// HurtTime 是受击后 10 tick 的碰撞攻击抑制计时。
	HurtTime int
	// Blocked 表示头/颈/身体撞到 dragon_immune 等不可破坏方块。
	Blocked bool
	// Pitch 是同步给客户端的身体俯仰角；SentHeadYaw/SentPhase 用于去重同步。
	Pitch       float32
	SentHeadYaw float32
	SentPhase   dragonPhase
	// HurtTime 之外的 damage cooldown 由 LivingEntity 伤害路径处理。
	// FireballCooldown 是下一次末影龙火球的剩余 tick。
	FireballCooldown int
	// Fireballs 是仍在飞行、尚未结算的龙火球跟踪项；BreathClouds 是火球
	// 命中后留下的龙息区域云（见 dragon_breath.go）。二者都受
	// Server.entityMu 保护，且随龙的生命周期存在。
	Fireballs    []*dragonFireballTrack
	BreathClouds []*dragonBreathCloud
	// Brain 是独立于 mob 结构的末影龙 Brain 适配器状态（活动与路径点）。
	Brain dragonBrainState
	// Nodes 是 24 节点路径图坐标缓存（由末地高度图生成，见 dragon_nodes.go）。
	Nodes         [dragonNodeCount]dragonNode
	NodesReady    bool
	pathPointsBuf [dragonNodeCount + 1]dragonPathPoint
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
	// dragonTakeoffTicks 是栖息结束后的起飞阶段长度。原版
	// DragonPhase.TAKEOFF 的持续时间取 40 tick（约值）。
	dragonTakeoffTicks = 40
	// dragonOrbitBaseY 是环绕阶段的基准高度；原版盘旋高度随路径点
	// 变化，gmcs 用固定基准加正弦偏移近似。
	dragonOrbitBaseY = 78
	// dragonBreathInterval/Damage 是栖息阶段的龙息周期与单次伤害。
	dragonBreathInterval = 20
	dragonBreathDamage   = 2.0
	// dragonCrystalHealInterval 是每颗水晶的治疗周期（原版 10 tick）。
	dragonCrystalHealInterval = 10
	// dragonCrystalHealRange 是水晶治疗半径（原版 32 格）。
	dragonCrystalHealRange = 32.0
	dragonFireballInterval = 100
	dragonFireballSpeed    = 0.6
	// dragonEyeHeight 是末影龙眼睛相对实体位置（脚底）的高度。原版碰撞箱
	// 高 8 格，Entity.getEyeHeight 默认取 0.85×高度，即 6.8 格；BlockPos
	// 目标按 floor(y + eyeHeight) 定位，用于客户端水晶治疗光束。
	dragonEyeHeight = 6.8
	// dragonPerchHoverAboveExitPortal 是栖息时龙相对出口传送门平台的高度。
	// 旧实现固定 y=70，默认中心岛传送门平台 y=64，因此偏移 6；地形变化时
	// 保持同一悬停高度。
	dragonPerchHoverAboveExitPortal = 6.0
	// dragonPerchYFallback/endExitPortalYFallback 在无世界数据（轻量测试或
	// 维度尚未创建）时沿用旧近似值，避免改变既有可观察行为。
	dragonPerchYFallback   = 70.0
	endExitPortalYFallback = 64
)

func (s *Server) tickDragon(players []*session) {
	if s == nil {
		return
	}
	var inEnd bool
	for _, player := range players {
		if player != nil && player.isJoined() && player.dimensionID() == world.DimensionEnd {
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
		s.entityMu.Unlock()
		perchY := dragonPerchY(s.worldFor(world.DimensionEnd))
		s.entityMu.Lock()
		if s.dragon != nil {
			s.entityMu.Unlock()
			return
		}
		dragon := &dragonEntity{
			ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: world.DimensionEnd,
			X: 0, Y: dragonOrbitBaseY, Z: 0, Health: dragonMaxHealth,
			PerchY: perchY,
			Brain:  dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true},
		}
		s.dragon = dragon
		if !s.hasAliveEndCrystalLocked() {
			s.spawnDragonCrystalsLocked()
		}
		s.entityMu.Unlock()
		return
	}
	dragon := s.dragon
	if dragon.Dead {
		// 死亡动画（200 tick）完成后继续逐阶段构建出口传送门/龙蛋/折跃门；
		// 全部完成后保持 Dead 实体占位，防止 tick 重新生成新龙。
		if dragon.DeathFinished && s.dragonPortalStage == 0 {
			s.entityMu.Unlock()
			return
		}
		actions := s.tickDragonDeathLocked(dragon, players)
		x, y, z, id := dragon.X, dragon.Y, dragon.Z, dragon.ID
		s.entityMu.Unlock()
		s.broadcastDragonDeathActions(actions, x, y, z, id, players)
		return
	}
	// 水晶治疗：每 10 tick 由每颗存活且相连的末地水晶恢复 1 点生命（见
	// tickDragonHealLocked）。
	s.tickDragonHealLocked(dragon)

	actions := s.tickDragonPhaseLocked(dragon, players)
	if dragon.Phase != dragon.SentPhase {
		dragon.SentPhase = dragon.Phase
		actions.packets = append(actions.packets,
			protocol.EncodeEntityMetadataVarInt(dragon.ID, protocol.EntityMetadataDragonPhaseIndex, int32(dragon.Phase)))
	}
	if math.Abs(float64(dragon.HeadYaw-dragon.SentHeadYaw)) > 1e-3 {
		dragon.SentHeadYaw = dragon.HeadYaw
		actions.packets = append(actions.packets, protocol.EncodeEntityHeadRotation(dragon.ID, dragon.HeadYaw))
	}
	breath := actions.breath
	diveHit := actions.diveHit
	fireball := actions.fireball
	fireballX, fireballY, fireballZ := actions.fireballTarget.X, actions.fireballTarget.Y, actions.fireballTarget.Z
	divePlayer := actions.divePlayer
	x, y, z, yaw := dragon.X, dragon.Y, dragon.Z, dragon.Yaw
	pitch := dragon.Pitch
	id := dragon.ID
	// 每 5 tick 更新水晶光束目标；原版客户端根据 BeamTarget 绘制治疗光束。
	// 目标取龙的眼睛高度（见 dragonBeamTarget），并按水晶位置分别广播，
	// 保证只跟踪水晶、不在龙附近的玩家也能收到光束目标。锁内只收集
	// 水晶快照，编码与广播在解锁后完成。
	dragon.BeamTicks++
	var beamTargetsBuf [dragonCrystalCount]dragonCrystalBeamTarget
	var beamTargets []dragonCrystalBeamTarget
	if dragon.BeamTicks%5 == 0 {
		beamTargets = r1707DragonCrystalBeamTargetsNearBuf(s.dragonCrystals, x, y, z, beamTargetsBuf[:0])
	}
	s.entityMu.Unlock()
	var beamBroadcastsBuf [dragonCrystalCount]dragonCrystalBeamBroadcast
	var beamBroadcasts []dragonCrystalBeamBroadcast
	if len(beamTargets) > 0 {
		target := dragonBeamTarget(x, y, z)
		beamBroadcasts = r1707DragonCrystalBeamBroadcastsBuf(beamTargets, &target, beamBroadcastsBuf[:0])
	}
	if fireball {
		s.spawnDragonFireball(id, x, y, z, fireballX, fireballY, fireballZ)
	}
	packet := protocol.EncodeEntityPositionSync(id, x, y, z, 0, 0, 0, yaw, pitch, true)
	s.broadcastToNearby(world.DimensionEnd, packet, x, z, players)
	for _, blockPos := range actions.blockBreaks {
		s.broadcastBlockUpdate(world.DimensionEnd, blockPos[0], blockPos[1], blockPos[2], int32(world.AirBlock))
	}
	for _, extraPacket := range actions.packets {
		s.broadcastToNearby(world.DimensionEnd, extraPacket, x, z, players)
	}
	for _, beam := range beamBroadcasts {
		s.broadcastToNearby(world.DimensionEnd, beam.packet, beam.x, beam.z, players)
	}
	if breath {
		s.dragonBreath(id, x, y, z, players)
	}
	for _, hit := range actions.touchHits {
		if hit.player == nil {
			continue
		}
		pos := hit.source
		if s.damagePlayer(hit.player, hit.damage, "dragon", hit.sourceID, s.mobAttackDamageTypeID, &pos) && hit.knock {
			hit.player.tryWrite(protocol.EncodeEntityVelocity(hit.player.entityID, hit.knockX, 0.2, hit.knockZ))
		}
	}
	if diveHit && divePlayer != nil {
		position := [3]float64{x, y, z}
		s.damagePlayer(divePlayer, 10, "dragon", id, s.mobAttackDamageTypeID, &position)
	}
}

// spawnDragonFireball 生成一枚从末影龙飞向目标点的龙火球。
// 原版 DragonFireball.onHit 不产生爆炸伤害/不破坏方块，只在命中点生成
// 龙息 AreaEffectCloud；tickDragonBreath 根据火球跟踪项与箭矢消失时刻
// 生成云（见 dragon_breath.go）。
func (s *Server) spawnDragonFireball(ownerID int32, x, y, z, targetX, targetY, targetZ float64) *arrowEntity {
	if s == nil || s.dragonFireballTypeID == 0 {
		return nil
	}
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) ||
		!isFiniteFloat64(targetX) || !isFiniteFloat64(targetY) || !isFiniteFloat64(targetZ) {
		return nil
	}
	dx, dy, dz := targetX-x, targetY-y, targetZ-z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if !isFiniteFloat64(distance) || distance < 1e-3 {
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
	arrow.DragonFireball = true
	arrow.Flame = true
	arrow.NoDrop = true
	arrow.ShooterMobID = ownerID
	// 登记到射手龙名下：命中后由 tickDragonBreath 在命中点生成龙息云。
	const maxDragonFireballs = 64
	if dragon := s.dragon; dragon != nil && dragon.ID == ownerID && len(dragon.Fireballs) < maxDragonFireballs {
		dragon.Fireballs = append(dragon.Fireballs, &dragonFireballTrack{
			id: arrow.ID, arrow: arrow, lastSeen: s.gameTicks.Load(),
		})
	}
	s.entityMu.Unlock()
	return arrow
}

// shouldRespawnDragonFightLocked 报告是否满足原版 4 颗末地水晶围绕出口
// 传送门重生末影龙的条件。调用方持有 entityMu。
func (s *Server) shouldRespawnDragonFightLocked() bool {
	if !s.endExitPortalPresent() {
		return false
	}
	if s.dragon != nil && !s.dragon.Dead {
		return false
	}
	portalY := dragonPerchY(s.worldFor(world.DimensionEnd)) - dragonPerchHoverAboveExitPortal
	count := 0
	for _, crystal := range s.dragonCrystals {
		if crystal == nil || crystal.Dead || crystal.Dim != world.DimensionEnd {
			continue
		}
		dx, dz := crystal.X, crystal.Z
		dy := crystal.Y - (portalY + 1)
		if dx*dx+dz*dz <= 4*4 && math.Abs(dy) <= 4 {
			count++
		}
	}
	return count >= 4
}

// resetDragonFight 执行原版 EndDragonFight 重生流程：移除用于复活的 4 颗
// 末地水晶，重新生成 10 根黑曜石柱顶端水晶并生成满血 HOLDING_PATTERN 龙。
func (s *Server) resetDragonFight() {
	s.dragonFightMu.Lock()
	s.dragonKilled = false
	s.dragonFightMu.Unlock()
	s.entityMu.Lock()
	if !s.shouldRespawnDragonFightLocked() {
		s.entityMu.Unlock()
		return
	}
	removed := make([]*endCrystal, 0, len(s.dragonCrystals))
	kept := make([]*endCrystal, 0, len(s.dragonCrystals))
	for _, crystal := range s.dragonCrystals {
		if crystal == nil {
			continue
		}
		if crystal.Dim != world.DimensionEnd {
			kept = append(kept, crystal)
			continue
		}
		crystal.Dead = true
		s.detachAttachedPassengersLocked(crystal.ID)
		removed = append(removed, crystal)
	}
	s.dragonCrystals = kept
	s.dragonPortalStage = 0
	clearTargets := dragonCrystalBeamTargets(removed)
	s.dragon = &dragonEntity{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: world.DimensionEnd,
		X: 0, Y: dragonOrbitBaseY, Z: 0, Health: dragonMaxHealth,
		PerchY: dragonPerchY(s.worldFor(world.DimensionEnd)),
		Brain:  dragonBrainState{Activity: dragonActivityOrbit, Clockwise: true},
		Phase:  dragonPhaseHoldingPattern,
	}
	s.beginDragonPhaseLocked(s.dragon, dragonPhaseHoldingPattern)
	s.spawnDragonCrystalsLocked()
	dragon := s.dragon
	x, y, z, id := dragon.X, dragon.Y, dragon.Z, dragon.ID
	s.entityMu.Unlock()
	players := s.playerSnapshot()
	var idsBuf [dragonCrystalCount]int32
	ids := idsBuf[:0]
	for _, crystal := range removed {
		ids = append(ids, crystal.ID)
	}
	if len(ids) > 0 {
		s.broadcastToNearby(world.DimensionEnd, protocol.EncodeEntityDestroy(ids), x, z, players)
	}
	for _, beam := range dragonCrystalBeamBroadcasts(clearTargets, nil) {
		s.broadcastToNearby(world.DimensionEnd, beam.packet, beam.x, beam.z, players)
	}
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeAddEntity(id, dragon.UUID, s.dragonTypeID, x, y, z, 0, 0, 0, dragon.Yaw, 0), x, z, players)
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeEntityMetadataVarInt(id, protocol.EntityMetadataDragonPhaseIndex, int32(dragonPhaseHoldingPattern)), x, z, players)
	for _, crystal := range s.dragonCrystals {
		if crystal == nil || crystal.Dim != world.DimensionEnd || s.endCrystalTypeID == 0 {
			continue
		}
		s.broadcastToNearby(world.DimensionEnd, protocol.EncodeAddEntity(crystal.ID, crystal.UUID, s.endCrystalTypeID,
			crystal.X, crystal.Y, crystal.Z, 0, 0, 0, 0, 0), crystal.X, crystal.Z, players)
	}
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
	// 只扫描已加载的中心列：tickDragon 每 tick 调用本函数，不能用 BlockAt
	// 触发区块加载/生成。
	if _, loaded := w.ColumnAtLoaded(0, 0); !loaded {
		return false
	}
	// 扫描完整世界高度，避免地形较高的自定义末地里出口传送门被漏判。
	for y := world.WorldMinY; y < world.WorldMinY+world.WorldHeight; y++ {
		if isEndPortalState(w.BlockAtNoLoad(0, y, 0)) {
			return true
		}
	}
	return false
}

// tickDragonHealLocked 推进一次水晶治疗周期；调用方必须持有 entityMu。
// 原版 EnderDragon.tick（cyc.gQ）：每 10 tick 只要存在存活且距离 32 格内
// 的末地水晶，就恢复 1 点生命（不是每颗水晶各恢复 1 点；多颗水晶只提升
// 连接冗余，不叠加治疗速度）。治疗只作用于存活的末影龙。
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
	const healRangeSq = dragonCrystalHealRange * dragonCrystalHealRange
	if !isFiniteFloat64(dragon.X) || !isFiniteFloat64(dragon.Y) || !isFiniteFloat64(dragon.Z) {
		return
	}
	for _, crystal := range s.dragonCrystals {
		if crystal == nil || crystal.Dead || crystal.Dim != world.DimensionEnd {
			continue
		}
		if !isFiniteFloat64(crystal.X) || !isFiniteFloat64(crystal.Y) || !isFiniteFloat64(crystal.Z) {
			continue
		}
		dy := crystal.Y - dragon.Y
		if dy > dragonCrystalHealRange || dy < -dragonCrystalHealRange {
			continue
		}
		dx, dz := crystal.X-dragon.X, crystal.Z-dragon.Z
		distSq := dx*dx + dz*dz
		if !isFiniteFloat64(distSq) || distSq > healRangeSq {
			continue
		}
		dragon.Health = min(dragonMaxHealth, dragon.Health+1)
		return
	}
}

// hasAliveEndCrystalLocked 报告当前是否已有存活的末地维度水晶（例如从
// entities.json 恢复的自定义水晶）。调用方必须持有 entityMu。
func (s *Server) hasAliveEndCrystalLocked() bool {
	for _, crystal := range s.dragonCrystals {
		if crystal != nil && !crystal.Dead && crystal.Dim == world.DimensionEnd {
			return true
		}
	}
	return false
}

// spawnDragonCrystalsLocked 生成 10 颗末地水晶；调用方必须持有 entityMu。
func (s *Server) spawnDragonCrystalsLocked() []*endCrystal {
	if s.endCrystalTypeID == 0 {
		return nil
	}
	// 只替换末地维度水晶，保留玩家在其它维度放置的水晶。
	kept := s.dragonCrystals[:0]
	for _, crystal := range s.dragonCrystals {
		if crystal != nil && !crystal.Dead && crystal.Dim != world.DimensionEnd {
			kept = append(kept, crystal)
		}
	}
	s.dragonCrystals = kept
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
	if w == nil || !isFiniteFloat64(x) || !isFiniteFloat64(z) {
		return dragonCrystalHeight
	}
	column, ok := w.ColumnAtLoaded(int(math.Floor(x)), int(math.Floor(z)))
	if !ok || !column.HasSolid {
		return dragonCrystalHeight
	}
	return float64(column.SolidY + 1)
}

// endExitPortalY 返回末地中心列出口传送门方块的 Y。
// 原版 EndDragonFight 在中心岛构建出口传送门；gmcs 先加载中心列并查找
// 已有的 minecraft:end_portal（保证重复调用幂等），否则读取中心列最高
// 固体方块并返回其上方一格。读取不到世界/地形时 ok=false。
func endExitPortalY(w *world.World) (int, bool) {
	if w == nil {
		return 0, false
	}
	// ColumnAt 按需生成/加载中心区块，之后扫描现有出口传送门；这样即使
	// 传送门刚从磁盘进入内存（区块尚未在内存中）也能识别，保证幂等。
	column, ok := w.ColumnAt(0, 0)
	if !ok {
		return 0, false
	}
	for y := world.WorldMinY; y < world.WorldMinY+world.WorldHeight; y++ {
		if isEndPortalState(w.BlockAtNoLoad(0, y, 0)) {
			return y, true
		}
	}
	if !column.HasSolid {
		return 0, false
	}
	return column.SolidY + 1, true
}

// dragonPerchY 返回栖息阶段龙身的世界 Y。
// 原版末影龙栖息在中心岛出口传送门上方；旧实现固定 y=70。这里用实际
// 出口传送门方块（尚未生成时用中心地形表面）加固定悬停偏移，保持默认
// 地形下可观察高度不变。无世界数据时回退 dragonPerchYFallback。
func dragonPerchY(w *world.World) float64 {
	portalY, ok := endExitPortalY(w)
	if !ok {
		return dragonPerchYFallback
	}
	return float64(portalY) + dragonPerchHoverAboveExitPortal
}

// dragonPerchAltitude 返回实体当前应使用的栖息 Y；PerchY 未设置（手工构造
// 或旧测试）时回退旧近似值，避免把龙放到世界底部。
func dragonPerchAltitude(dragon *dragonEntity) float64 {
	if dragon != nil && dragon.PerchY > 0 {
		return dragon.PerchY
	}
	return dragonPerchYFallback
}

// dragonBeamTarget 返回水晶治疗光束的方块目标，取龙的眼睛高度而不是脚底
// 方块；原版客户端从水晶向 BeamTarget 方块中心绘制光束。眼睛高度是近似值，
// 只影响客户端渲染，不参与任何伤害判定。
func dragonBeamTarget(x, y, z float64) [3]int {
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return [3]int{}
	}
	// 原版 BlockPos.containing(dragon.getX(), dragon.getEyeY(), dragon.getZ())，
	// 其中 getEyeY = getY() + getEyeHeight()。
	eyeY := float64(float32(y) + float32(dragonEyeHeight))
	return [3]int{
		int(math.Floor(x)),
		int(math.Floor(eyeY)),
		int(math.Floor(z)),
	}
}

// dragonCrystalBeamTarget 是锁内收集的水晶光束广播目标（水晶 ID 与位置）；
// 编码和广播在锁外进行。
type dragonCrystalBeamTarget struct {
	id   int32
	x, z float64
}

// r1707DragonCrystalBeamTargetsNearBuf collects live End crystals within 32 blocks into dst.
func r1707DragonCrystalBeamTargetsNearBuf(crystals []*endCrystal, x, y, z float64, dst []dragonCrystalBeamTarget) []dragonCrystalBeamTarget {
	const healRangeSq = dragonCrystalHealRange * dragonCrystalHealRange
	targets := dst[:0]
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return targets
	}
	for _, crystal := range crystals {
		if crystal == nil || crystal.Dead || crystal.Dim != world.DimensionEnd {
			continue
		}
		if !isFiniteFloat64(crystal.X) || !isFiniteFloat64(crystal.Y) || !isFiniteFloat64(crystal.Z) {
			continue
		}
		dy := crystal.Y - y
		if dy > dragonCrystalHealRange || dy < -dragonCrystalHealRange {
			continue
		}
		dx, dz := crystal.X-x, crystal.Z-z
		distSq := dx*dx + dz*dz
		if !isFiniteFloat64(distSq) || distSq > healRangeSq {
			continue
		}
		targets = append(targets, dragonCrystalBeamTarget{
			id: crystal.ID, x: crystal.X, z: crystal.Z,
		})
	}
	return targets
}

// dragonCrystalBeamTargetsNear 只收集距离龙 32 格内的存活末地水晶；原版
// 只有处于治疗范围内的水晶才会向龙发射治疗光束（范围外水晶不应绘制光束）。
// 调用方必须持有 entityMu。
func dragonCrystalBeamTargetsNear(crystals []*endCrystal, x, y, z float64) []dragonCrystalBeamTarget {
	const healRangeSq = dragonCrystalHealRange * dragonCrystalHealRange
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return nil
	}
	var targets []dragonCrystalBeamTarget
	for _, crystal := range crystals {
		if crystal == nil || crystal.Dead || crystal.Dim != world.DimensionEnd {
			continue
		}
		if !isFiniteFloat64(crystal.X) || !isFiniteFloat64(crystal.Y) || !isFiniteFloat64(crystal.Z) {
			continue
		}
		dy := crystal.Y - y
		if dy > dragonCrystalHealRange || dy < -dragonCrystalHealRange {
			continue
		}
		dx, dz := crystal.X-x, crystal.Z-z
		distSq := dx*dx + dz*dz
		if !isFiniteFloat64(distSq) || distSq > healRangeSq {
			continue
		}
		if targets == nil {
			targets = make([]dragonCrystalBeamTarget, 0, len(crystals))
		}
		targets = append(targets, dragonCrystalBeamTarget{
			id: crystal.ID, x: crystal.X, z: crystal.Z,
		})
	}
	return targets
}

// dragonCrystalBeamTargets 收集所有存活末地水晶的 ID/位置；调用方必须持有
// entityMu。返回的快照不再引用实体字段，可在锁外安全编码与广播。
func dragonCrystalBeamTargets(crystals []*endCrystal) []dragonCrystalBeamTarget {
	targets := make([]dragonCrystalBeamTarget, 0, len(crystals))
	for _, crystal := range crystals {
		if crystal == nil || crystal.Dead || crystal.Dim != world.DimensionEnd {
			continue
		}
		targets = append(targets, dragonCrystalBeamTarget{
			id: crystal.ID, x: crystal.X, z: crystal.Z,
		})
	}
	return targets
}

// dragonCrystalBeamBroadcast 是一条待广播的水晶 BeamTarget 元数据；坐标取
// 水晶位置，锁外按水晶位置广播给跟踪它的玩家。
type dragonCrystalBeamBroadcast struct {
	x, z   float64
	packet []byte
}

// r1707DragonCrystalBeamBroadcastsBuf encodes crystal beam targets into dst.
func r1707DragonCrystalBeamBroadcastsBuf(targets []dragonCrystalBeamTarget, target *[3]int, dst []dragonCrystalBeamBroadcast) []dragonCrystalBeamBroadcast {
	broadcasts := dst[:0]
	for _, crystal := range targets {
		broadcasts = append(broadcasts, dragonCrystalBeamBroadcast{
			x: crystal.x, z: crystal.z,
			packet: protocol.EncodeEntityMetadataOptionalBlockPos(
				crystal.id, protocol.EntityMetadataEndCrystalBeamTargetIndex, target),
		})
	}
	return broadcasts
}

// dragonCrystalBeamBroadcasts 在锁外把水晶快照编码为 BeamTarget 元数据包。
// target 为 nil 时编码“无目标”，用于龙死亡后清除残留光束。
func dragonCrystalBeamBroadcasts(targets []dragonCrystalBeamTarget, target *[3]int) []dragonCrystalBeamBroadcast {
	return r1707DragonCrystalBeamBroadcastsBuf(targets, target, make([]dragonCrystalBeamBroadcast, 0, len(targets)))
}

// dragonBreath 对栖息龙周围 12 格内的玩家造成一次龙息伤害。
func (s *Server) dragonBreath(id int32, x, y, z float64, players []*session) {
	if s == nil || !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
	position := [3]float64{x, y, z}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			continue
		}
		dy := py - y
		if dy > 12 || dy < -12 {
			continue
		}
		dx, dz := px-x, pz-z
		distSq := dx*dx + dz*dz
		if !isFiniteFloat64(distSq) || distSq > 144 {
			continue
		}
		s.damagePlayer(player, dragonBreathDamage, "dragon breath", id, s.magicDamageTypeID, &position)
	}
}

// destroyDragonCrystal 销毁一颗水晶并结算无方块破坏的爆炸伤害。
func (s *Server) destroyDragonCrystal(crystal *endCrystal) {
	s.destroyDragonCrystalBy(crystal, nil)
}

// destroyDragonCrystalBy 销毁一颗末地水晶，并按原版 EnderDragon.onCrystalDestroyed
// 触发正在受该水晶治疗的末影龙 10 点伤害及 HOLDING_PATTERN -> STRAFE_PLAYER 切换。
func (s *Server) destroyDragonCrystalBy(crystal *endCrystal, attacker *session) {
	if s == nil || crystal == nil {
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
	s.detachAttachedPassengersLocked(crystal.ID)
	x, y, z, id := crystal.X, crystal.Y, crystal.Z, crystal.ID
	var hurtDragon *dragonEntity
	if attacker != nil && s.dragon != nil && !s.dragon.Dead && s.dragon.Dim == world.DimensionEnd {
		dx, dy, dz := s.dragon.X-x, s.dragon.Y-y, s.dragon.Z-z
		if distSq := dx*dx + dy*dy + dz*dz; isFiniteFloat64(distSq) && distSq <= dragonCrystalHealRange*dragonCrystalHealRange {
			hurtDragon = s.dragon
		}
		if s.dragon.Phase == dragonPhaseHoldingPattern &&
			attacker.isJoined() && !attacker.isDead() && attacker.canBeAttacked() &&
			attacker.dimensionID() == world.DimensionEnd {
			s.dragon.TargetPlayer = attacker
			s.setDragonPhaseLocked(s.dragon, dragonPhaseStrafePlayer)
			s.dragonStrafeAtLocked(s.dragon, attacker)
		}
	}
	s.entityMu.Unlock()
	if hurtDragon != nil {
		s.damageDragon(attacker, hurtDragon, 10)
	}

	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
	players := s.playerSnapshot()
	var destroyID [1]int32
	destroyID[0] = id
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeEntityDestroy(destroyID[:]), x, z, players)
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeExplosion(x, y, z, 6, 0, protocol.ParticleExplosionEmitter), x, z, players)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			continue
		}
		distance := math.Hypot(px-x, pz-z)
		if !isFiniteFloat64(distance) || distance > 6 || math.Abs(py-y) > 6 {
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
	if s == nil || player == nil || player.isDead() ||
		player.gameModeID() == uint8(config.GameModeSpectator) ||
		player.gameModeID() == uint8(config.GameModeAdventure) {
		return false
	}
	s.entityMu.Lock()
	var crystal *endCrystal
	for _, c := range s.dragonCrystals {
		if c != nil && c.ID == targetID && !c.Dead {
			crystal = c
			break
		}
	}
	if crystal == nil {
		s.entityMu.Unlock()
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) ||
		!isFiniteFloat64(crystal.X) || !isFiniteFloat64(crystal.Y) || !isFiniteFloat64(crystal.Z) {
		s.entityMu.Unlock()
		return true
	}
	if crystal.Dim != player.dimensionID() ||
		math.Hypot(px-crystal.X, pz-crystal.Z) > playerEntityInteractionRange(player) || math.Abs(py-crystal.Y) > 4 {
		s.entityMu.Unlock()
		return true
	}
	s.entityMu.Unlock()
	s.destroyDragonCrystalBy(crystal, player)
	return true
}

// damageDragon 结算玩家对末影龙的近战伤害。
func (s *Server) damageDragon(player *session, dragon *dragonEntity, damage float32) {
	if s == nil || !finiteFloat(float64(damage)) || damage <= 0 {
		return
	}
	s.entityMu.Lock()
	if dragon == nil || dragon.Dead || dragon.Health <= 0 {
		s.entityMu.Unlock()
		return
	}
	dragon.Health -= damage
	dragon.HurtTime = 10
	// 原版 EnderDragon.hurtServer：栖息阶段累计受伤超过最大生命 25% 时
	// 强制起飞（DragonPhase.TAKEOFF）。
	wasSitting := isSittingDragonPhase(dragon.Phase)
	if wasSitting {
		dragon.SittingDamage += damage
	}
	died := dragon.Health <= 0
	if died {
		dragon.Health = 0
		dragon.Dead = true
		// 原版 EnderDragon.tickDeath：死亡动画 200 tick，首次击杀掉 12000 经验、
		// 后续击杀 500；死亡动画结束后才发送 WIN_GAME 并逐阶段开启出口传送门。
		s.dragonFightMu.Lock()
		prevKilled := s.dragonPreviouslyKilled
		s.dragonFightMu.Unlock()
		dragon.DeathFirstKill = !prevKilled && !s.endExitPortalPresent()
		if dragon.DeathFirstKill {
			dragon.DeathXP = 12000
		} else {
			dragon.DeathXP = 500
		}
		dragon.DeathTicks = 0
		dragon.DeathXPAwarded = 0
		dragon.DeathFinished = false
		s.setDragonPhaseLocked(dragon, dragonPhaseDeath)
	} else if wasSitting && dragon.SittingDamage > dragonSittingDamageShare*dragonMaxHealth {
		dragon.SittingDamage = 0
		s.setDragonPhaseLocked(dragon, dragonPhaseTakeoff)
	}
	x, y, z := dragon.X, dragon.Y, dragon.Z
	id := dragon.ID
	var clearTargets []dragonCrystalBeamTarget
	if died {
		// 龙死亡后 tickDragon 不再推进光束；这里在锁内收集水晶快照，锁外
		// 下发空 BeamTarget，避免客户端继续向死亡位置绘制治疗光束。
		clearTargets = dragonCrystalBeamTargets(s.dragonCrystals)
	}
	s.entityMu.Unlock()
	position := [3]float64{x, y, z}
	players := s.playerSnapshot()
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeHurtAnimation(id, 0), x, z, players)
	sourceID := int32(0)
	if player != nil {
		sourceID = player.entityID
	}
	s.broadcastToNearby(world.DimensionEnd, protocol.EncodeDamageEvent(id, s.playerAttackDamageTypeID, sourceID, sourceID, &position), x, z, players)
	if died {
		// 玩家击杀末影龙掉落龙头（原版 EnderDragon 战利品表）。
		s.spawnMobLootItem(world.DimensionEnd, x, y, z, "minecraft:dragon_head", 1)
		// 原版 Player.awardKillScore 同样按受害者实体类型记录龙击杀。
		if player != nil {
			s.awardPlayerStat(player, scoreboardStatKilled, "minecraft:ender_dragon", 1)
		}
		// 立即清除水晶治疗光束；实体死亡事件、WIN_GAME、出口传送门与经验球
		// 由 tickDragonDeathLocked 在 200 tick 死亡动画期间/结束时处理。
		clearBeams := dragonCrystalBeamBroadcasts(clearTargets, nil)
		for _, beam := range clearBeams {
			s.broadcastToNearby(world.DimensionEnd, beam.packet, beam.x, beam.z, players)
		}
	}
}

// endExitPortalRadius 是末地出口传送门平台外围半径的近似常量。
const endExitPortalRadius = 3

// spawnEndExitPortalAndGateways 立即构建完整出口传送门、龙蛋（仅首次击败）
// 与折跃门。正常死亡流程会经 tickDragonDeathLocked 逐 tick 调用同样四个
// 阶段；本函数保留给直接构造/测试与幂等恢复使用。
func (s *Server) spawnEndExitPortalAndGateways() {
	w := s.worldFor(world.DimensionEnd)
	if w == nil {
		return
	}
	if s.endExitPortalPresent() {
		return
	}
	centerY, ok := endExitPortalY(w)
	if !ok {
		centerY = endExitPortalYFallback
	}
	for stage := dragonDeathPortalStageBase; stage <= dragonDeathPortalStageGates; stage++ {
		for _, update := range buildDragonExitPortalStage(w, stage, centerY, true) {
			s.broadcastBlockUpdate(world.DimensionEnd, update.x, update.y, update.z, int32(update.state))
		}
	}
}
