//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// dragonPhase 对应原版 1.21.11 EnderDragon.Phase 的可见阶段名。
// 阶段状态机按反编译 EnderDragonPhaseManager 与各 Dragon*Phase.doServerTick
// 逐项移植：begin/end、路径点、转向/飞行、扫描、吐息、起飞与冲锋恢复。
type dragonPhase uint8

const (
	dragonPhaseNone dragonPhase = iota
	dragonPhaseHoldingPattern
	dragonPhaseStrafePlayer
	dragonPhaseLandingApproach
	dragonPhaseLanding
	dragonPhaseSittingFlaming
	dragonPhaseSittingScanning
	dragonPhaseSittingAttacking
	dragonPhaseTakeoff
	dragonPhaseChargingPlayer
	dragonPhaseDeath
	dragonPhaseHover
)

func (p dragonPhase) String() string {
	switch p {
	case dragonPhaseHoldingPattern:
		return "HOLDING_PATTERN"
	case dragonPhaseStrafePlayer:
		return "STRAFE_PLAYER"
	case dragonPhaseLandingApproach:
		return "LANDING_APPROACH"
	case dragonPhaseLanding:
		return "LANDING"
	case dragonPhaseSittingFlaming:
		return "SITTING_FLAMING"
	case dragonPhaseSittingScanning:
		return "SITTING_SCANNING"
	case dragonPhaseSittingAttacking:
		return "SITTING_ATTACKING"
	case dragonPhaseTakeoff:
		return "TAKEOFF"
	case dragonPhaseChargingPlayer:
		return "CHARGING_PLAYER"
	case dragonPhaseDeath:
		return "DEATH"
	case dragonPhaseHover:
		return "HOVER"
	default:
		return "NONE"
	}
}

// 原版常量（EnderDragon / 各 Dragon*Phase）。
const (
	dragonFlySpeedDefault      = float32(0.6)
	dragonFlySpeedLanding      = float32(1.5)
	dragonFlySpeedCharging     = float32(3.0)
	dragonStrafeFireballCharge = 5
	dragonChargeRecoveryTicks  = 10
	dragonScanningIdleTicks    = 100
	dragonScanAttackDelay      = 25
	dragonRoarTicks            = 40
	dragonFlameTicks           = 200
	dragonFlameAttacks         = 4
	dragonFlameWarmup          = 10
	dragonFlameSearchDepth     = 16
	dragonHistoryLength        = 64
	dragonSittingDamageShare   = float32(0.25)
	dragonStrafeFireballRange  = 64.0 // squared 4096
	dragonNormalizeEpsilon     = float32(1e-5)
	dragonRadiansToDegrees     = float32(180 / math.Pi)
	dragonDegreesToRadians     = float32(math.Pi / 180)

	// 保留给既有调用方/测试的近似常量；阶段机本身不再用固定时长模拟。
	dragonLandingApproachTicks   = 20
	dragonLandingTicks           = 10
	dragonSittingFlamingTicks    = 100
	dragonSittingScanningTicks   = 20
	dragonSittingAttacking       = 50
	dragonStrafeTicks            = 120
	dragonStrafeFireballInterval = 20
	dragonStrafeRadius           = 12.0
	dragonStrafeTriggerRange     = 20.0
	dragonStrafeEndRange         = 64.0
	dragonStrafeSpeed            = 0.75
)

type dragonPhaseTarget struct {
	point dragonPathPoint
	valid bool
}

// dragonTouchHit 是末影龙部件碰撞对玩家产生的待处理伤害与击退快照，
// 在释放 entityMu 后统一结算，避免 damagePlayer 重入 entityMu 自死锁。
type dragonTouchHit struct {
	player   *session
	damage   float32
	sourceID int32
	source   [3]float64
	knock    bool
	knockX   float64
	knockZ   float64
}

// dragonTickActions 是阶段机本 tick 产生的世界副作用，在释放 entityMu 后结算。
type dragonTickActions struct {
	breath         bool
	diveHit        bool
	divePlayer     *session
	fireball       bool
	fireballTarget dragonPathPoint
	packets        [][]byte
	blockBreaks    [][3]int
	touchHits      []dragonTouchHit
}

func isSittingDragonPhase(p dragonPhase) bool {
	return p == dragonPhaseSittingFlaming || p == dragonPhaseSittingScanning || p == dragonPhaseSittingAttacking
}

func dragonPhaseMinNode(crystals int) int {
	// 原版 firstDragonNode：无战斗/无水晶时只在 12..23（中圈+内圈）寻路。
	if crystals <= 0 {
		return 12
	}
	return 0
}

func (s *Server) dragonAliveCrystalCountLocked() int {
	if s == nil {
		return 0
	}
	count := 0
	for _, c := range s.dragonCrystals {
		if c != nil && !c.Dead {
			count++
		}
	}
	return count
}

func (s *Server) dragonClosestNodeLocked(d *dragonEntity, x, y, z float64) int {
	d.ensureDragonNodes(s.worldFor(world.DimensionEnd))
	return d.dragonFindClosestNode(x, y, z, dragonPhaseMinNode(s.dragonAliveCrystalCountLocked()))
}

func (s *Server) dragonClosestNodeToLocked(d *dragonEntity, point dragonPathPoint) int {
	return s.dragonClosestNodeLocked(d, point.X, point.Y, point.Z)
}

// dragonPortalPoint 返回原版 EndDragonFight.getPodiumLocation/传送门位置。
// gmcs 中心岛位于世界原点，Y 使用已有的地形/传送门栖息高度（PerchY）。
func dragonPortalPoint(d *dragonEntity) dragonPathPoint {
	return dragonPathPoint{X: 0, Y: dragonPerchAltitude(d), Z: 0}
}

func dragonDistanceToCenterSquared(point dragonPathPoint, at dragonPathPoint) float64 {
	dx := point.X + 0.5 - at.X
	dy := point.Y + 0.5 - at.Y
	dz := point.Z + 0.5 - at.Z
	return dx*dx + dy*dy + dz*dz
}

// dragonNearbyPlayers 返回同维度、可攻击且距离不超过 range 的玩家。
func dragonNearbyPlayers(s *Server, d *dragonEntity, players []*session, rangeLimit float64) []*session {
	if d == nil || len(players) == 0 || !isFiniteFloat64(d.X) || !isFiniteFloat64(d.Y) || !isFiniteFloat64(d.Z) {
		return nil
	}
	checkRange := rangeLimit > 0 && isFiniteFloat64(rangeLimit)
	var rangeLimitSq float64
	if checkRange {
		rangeLimitSq = rangeLimit * rangeLimit
	}
	var out []*session
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		if !player.canBeAttacked() {
			continue
		}
		if player.gameModeID() == 3 { // spectator
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			continue
		}
		dx, dy, dz := px-d.X, py-d.Y, pz-d.Z
		distSq := dx*dx + dy*dy + dz*dz
		if !isFiniteFloat64(distSq) || (checkRange && distSq > rangeLimitSq) {
			continue
		}
		out = append(out, player)
	}
	return out
}

func dragonNearestPlayerTo(s *Server, d *dragonEntity, players []*session, at dragonPathPoint) *session {
	if d == nil || len(players) == 0 || !isFiniteFloat64(d.X) || !isFiniteFloat64(d.Y) || !isFiniteFloat64(d.Z) ||
		!isFiniteFloat64(at.X) || !isFiniteFloat64(at.Y) || !isFiniteFloat64(at.Z) {
		return nil
	}
	const maxRangeSq = 512.0 * 512.0
	var best *session
	bestAway := math.Inf(1)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		if !player.canBeAttacked() || player.gameModeID() == 3 {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			continue
		}
		dx, dy, dz := px-d.X, py-d.Y, pz-d.Z
		distSq := dx*dx + dy*dy + dz*dz
		if !isFiniteFloat64(distSq) || distSq > maxRangeSq {
			continue
		}
		away := (px-at.X)*(px-at.X) + (py-at.Y)*(py-at.Y) + (pz-at.Z)*(pz-at.Z)
		if isFiniteFloat64(away) && away < bestAway {
			best = player
			bestAway = away
		}
	}
	return best
}

// dragonSenses 对照原版 Sensing.hasLineOfSight：同一 tick 内缓存结果。
func (s *Server) dragonSenses(d *dragonEntity, player *session) bool {
	if s == nil || d == nil || player == nil {
		return false
	}
	if !isFiniteFloat64(d.X) || !isFiniteFloat64(d.Y) || !isFiniteFloat64(d.Z) {
		return false
	}
	if d.Sensed == nil {
		d.Sensed = make(map[*session]bool)
	}
	if seen, ok := d.Sensed[player]; ok {
		return seen
	}
	w := s.worldFor(world.DimensionEnd)
	px, py, pz, _, _ := player.playerPosition()
	if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
		d.Sensed[player] = false
		return false
	}
	sees := true
	if w != nil {
		sees = aiTargetSightSegmentClear(w, d.X, d.Y+dragonEyeHeight, d.Z,
			px, py+playerEyeHeight, pz)
	}
	d.Sensed[player] = sees
	return sees
}

func dragonWrapDegreesF(value float32) float32 {
	value = float32(math.Mod(float64(value), 360))
	if value >= 180 {
		value -= 360
	}
	if value < -180 {
		value += 360
	}
	return value
}

func dragonClampF(value, min, max float32) float32 {
	if value < min {
		return min
	}
	if value > max {
		return max
	}
	return value
}

func dragonJavaSinF(radians float32) float32 {
	return float32(math.Sin(float64(radians)))
}

func dragonJavaCosF(radians float32) float32 {
	return float32(math.Cos(float64(radians)))
}

func dragonNormalizeF(x, y, z float32) (float32, float32, float32) {
	if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) ||
		math.IsNaN(float64(y)) || math.IsInf(float64(y), 0) ||
		math.IsNaN(float64(z)) || math.IsInf(float64(z), 0) {
		return 0, 0, 0
	}
	length := float32(math.Sqrt(float64(x*x + y*y + z*z)))
	if math.IsNaN(float64(length)) || math.IsInf(float64(length), 0) || length < dragonNormalizeEpsilon {
		return 0, 0, 0
	}
	return x / length, y / length, z / length
}

func dragonDotF(ax, ay, az, bx, by, bz float32) float32 {
	return ax*bx + ay*by + az*bz
}

func dragonViewVectorF(xRot, yRot float32) (float32, float32, float32) {
	pitch := float32(xRot * dragonDegreesToRadians)
	yaw := float32(-yRot * dragonDegreesToRadians)
	xCos := dragonJavaCosF(pitch)
	return float32(dragonJavaSinF(yaw) * xCos),
		float32(-dragonJavaSinF(pitch)),
		float32(dragonJavaCosF(yaw) * xCos)
}

func dragonAimAngleF(yRot float32, aimX, aimZ float32) float32 {
	ax, _, az := dragonNormalizeF(aimX, 0, aimZ)
	radians := float32(yRot * dragonDegreesToRadians)
	hx := dragonJavaSinF(radians)
	hz := float32(-dragonJavaCosF(radians))
	dot := float32(math.Max(float64(dragonDotF(hx, 0, hz, ax, 0, az)), -1))
	dot = float32(math.Min(float64(dot), 1))
	return float32(float32(math.Acos(float64(dot))*float64(dragonRadiansToDegrees)) + 0.5)
}

func (d *dragonEntity) phaseFlyTarget() (dragonPathPoint, bool) {
	switch d.Phase {
	case dragonPhaseHoldingPattern, dragonPhaseStrafePlayer, dragonPhaseChargingPlayer,
		dragonPhaseLandingApproach, dragonPhaseLanding, dragonPhaseTakeoff:
		return d.PhaseTarget, d.PhaseTargetValid
	default:
		return dragonPathPoint{}, false
	}
}

// setDragonPhaseLocked 对照 EnderDragonPhaseManager.setPhase：保存旧阶段
// 离开时的 flyTarget（本 tick 仍用它飞完），执行旧阶段 end 与新阶段 begin。
func (s *Server) setDragonPhaseLocked(d *dragonEntity, next dragonPhase) {
	if d == nil || d.Phase == next {
		return
	}
	if d.Phase != dragonPhaseNone && int(d.Phase) >= 0 && int(d.Phase) < len(d.LeftTargets) {
		d.LeftTargets[d.Phase] = dragonPhaseTarget{point: d.PhaseTarget, valid: d.PhaseTargetValid}
	}
	old := d.Phase
	d.endDragonPhaseLocked(old)
	d.Phase = next
	d.PhaseTicks = 0
	d.setBrainActivity(dragonActivityForPhase(next))
	s.beginDragonPhaseLocked(d, next)
}

func dragonActivityForPhase(p dragonPhase) dragonBrainActivity {
	switch p {
	case dragonPhaseStrafePlayer:
		return dragonActivityStrafe
	case dragonPhaseLandingApproach, dragonPhaseLanding, dragonPhaseSittingFlaming,
		dragonPhaseSittingScanning, dragonPhaseSittingAttacking, dragonPhaseHover:
		return dragonActivityPerch
	case dragonPhaseTakeoff:
		return dragonActivityTakeoff
	case dragonPhaseChargingPlayer:
		return dragonActivityDive
	default:
		return dragonActivityOrbit
	}
}

func (d *dragonEntity) endDragonPhaseLocked(phase dragonPhase) {
	if phase == dragonPhaseSittingFlaming && d.FlameCloudID != 0 {
		for i, cloud := range d.BreathClouds {
			if cloud != nil && cloud.ID == d.FlameCloudID {
				d.BreathClouds = append(d.BreathClouds[:i], d.BreathClouds[i+1:]...)
				break
			}
		}
		d.FlameCloudID = 0
	}
}

func (s *Server) beginDragonPhaseLocked(d *dragonEntity, phase dragonPhase) {
	switch phase {
	case dragonPhaseHoldingPattern, dragonPhaseLandingApproach:
		d.Path.reset()
		d.PhaseTargetValid = false
		d.OrbitTicks = 0
	case dragonPhaseStrafePlayer:
		d.StrafeFireballCharge = 0
		d.StrafeFireballTicks = 0
		d.PhaseTargetValid = false
		d.Path.reset()
		d.StrafeAttackTarget = nil
		d.StrafePlayer = nil
		d.StrafeTicks = 0
		if d.TargetPlayer != nil {
			s.dragonStrafeAtLocked(d, d.TargetPlayer)
		}
	case dragonPhaseChargingPlayer:
		d.PhaseTarget = d.ChargeTarget
		d.PhaseTargetValid = d.ChargeTargetValid
		d.TimeSinceCharge = 0
		d.OrbitTicks = 0
	case dragonPhaseLanding:
		d.PhaseTargetValid = false
	case dragonPhaseTakeoff:
		d.FirstTakeoffTick = true
		d.Path.reset()
		d.PhaseTargetValid = false
		d.OrbitTicks = 0
	case dragonPhaseSittingScanning:
		d.ScanningTime = 0
		d.SittingDamage = 0
	case dragonPhaseSittingAttacking:
		d.AttackingTicks = 0
	case dragonPhaseSittingFlaming:
		d.FlameTicks = 0
		d.FlameCount++
		d.FlameCloudID = 0
	case dragonPhaseDeath:
		d.PhaseTargetValid = false
		d.OrbitTicks = 0
	}
}

func (d *dragonEntity) recordFlightHistory(y float64) {
	if !d.FlightHistoryInit {
		for i := range d.FlightHistory {
			d.FlightHistory[i] = y
		}
		d.FlightHistoryInit = true
	}
	d.FlightHistory[d.FlightHistoryIndex] = y
	d.FlightHistoryIndex = (d.FlightHistoryIndex + 1) % dragonHistoryLength
}

// recordFlightHistoryPos 同时记录 X/Y/Z 位置历史，供尾部三段碰撞盒按原版
// 延迟位置（latency position）取样。
func (d *dragonEntity) recordFlightHistoryPos(x, y, z float64) {
	if !d.FlightHistoryPosInit {
		for i := range d.FlightHistoryX {
			d.FlightHistoryX[i] = x
			d.FlightHistoryZ[i] = z
		}
		d.FlightHistoryPosInit = true
	}
	d.FlightHistoryX[d.FlightHistoryIndex] = x
	d.FlightHistoryZ[d.FlightHistoryIndex] = z
	d.recordFlightHistory(y)
}

func (d *dragonEntity) dragonHeadPoint() dragonPathPoint {
	// 原版龙由多个 Part 组成；服务端头部约在身体前方 6 格、上方 4 格。
	radians := float32(d.HeadYaw * dragonDegreesToRadians)
	forwardX := -float64(dragonJavaSinF(radians))
	forwardZ := float64(dragonJavaCosF(radians))
	return dragonPathPoint{
		X: d.X + forwardX*6,
		Y: d.Y + 4,
		Z: d.Z + forwardZ*6,
	}
}

func (d *dragonEntity) dragonFlySpeed(phase dragonPhase) float32 {
	switch phase {
	case dragonPhaseChargingPlayer:
		return dragonFlySpeedCharging
	case dragonPhaseLanding:
		return dragonFlySpeedLanding
	default:
		return dragonFlySpeedDefault
	}
}

func (d *dragonEntity) dragonTurnSpeed(phase dragonPhase) float32 {
	moving := float32(float32(math.Sqrt(float64(d.VelocityX*d.VelocityX+d.VelocityZ*d.VelocityZ))) + 1)
	capped := moving
	if capped > 40 {
		capped = 40
	}
	if phase == dragonPhaseLanding {
		return float32(capped / moving)
	}
	return float32(float32(float32(0.7)/capped) / moving)
}

// dragonFly 移植 EnderDragon.aiStep 的飞行公式：沿目标爬升/转向/推力/阻力。
func (d *dragonEntity) dragonFly(phase dragonPhase, target dragonPathPoint, targetValid bool) {
	here := dragonPathPoint{X: d.X, Y: d.Y, Z: d.Z}
	if !targetValid {
		return
	}
	if math.IsNaN(here.X) || math.IsInf(here.X, 0) ||
		math.IsNaN(here.Y) || math.IsInf(here.Y, 0) ||
		math.IsNaN(here.Z) || math.IsInf(here.Z, 0) ||
		math.IsNaN(target.X) || math.IsInf(target.X, 0) ||
		math.IsNaN(target.Y) || math.IsInf(target.Y, 0) ||
		math.IsNaN(target.Z) || math.IsInf(target.Z, 0) {
		return
	}
	dx := target.X - here.X
	dy := target.Y - here.Y
	dz := target.Z - here.Z
	awaySq := dx*dx + dy*dy + dz*dz
	if math.IsNaN(awaySq) || math.IsInf(awaySq, 0) {
		return
	}
	if !isFiniteFloat64(d.VelocityX) {
		d.VelocityX = 0
	}
	if !isFiniteFloat64(d.VelocityY) {
		d.VelocityY = 0
	}
	if !isFiniteFloat64(d.VelocityZ) {
		d.VelocityZ = 0
	}
	if !isFiniteFloat32(d.Yaw) {
		d.Yaw = 0
	}
	if !isFiniteFloat32(d.YawA) {
		d.YawA = 0
	}
	rise := d.dragonFlySpeed(phase)
	across := math.Sqrt(dx*dx + dz*dz)
	if across > 0 {
		dy = math.Max(math.Min(dy/across, float64(rise)), -float64(rise))
	}
	d.VelocityY += dy * 0.01
	d.Yaw = dragonWrapDegreesF(d.Yaw)

	aimX, aimY, aimZ := dragonNormalizeF(float32(dx), float32(dy), float32(dz))
	radians := float32(d.Yaw * dragonDegreesToRadians)
	fx, fy, fz := dragonNormalizeF(dragonJavaSinF(radians), float32(d.VelocityY), -dragonJavaCosF(radians))
	alignment := (dragonDotF(fx, fy, fz, aimX, aimY, aimZ) + 0.5) / 1.5
	if alignment < 0 {
		alignment = 0
	}
	if math.Abs(dx) > float64(dragonNormalizeEpsilon) || math.Abs(dz) > float64(dragonNormalizeEpsilon) {
		toward := float32(180-float32(math.Atan2(dx, dz))*dragonRadiansToDegrees) - d.Yaw
		turn := dragonClampF(dragonWrapDegreesF(toward), -50, 50)
		d.YawA = float32(d.YawA * 0.8)
		d.YawA = float32(d.YawA + float32(turn*d.dragonTurnSpeed(phase)))
		d.Yaw = float32(d.Yaw + float32(d.YawA*0.1))
	}
	closeness := float32(2 / (awaySq + 1))
	thrust := float32(float32(0.06) * float32(alignment*closeness+float32(1-closeness)))
	turned := float32(d.Yaw * dragonDegreesToRadians)
	d.VelocityX += float64(thrust * dragonJavaSinF(turned))
	d.VelocityZ -= float64(thrust * dragonJavaCosF(turned))

	step := 1.0
	if d.Blocked {
		step = float64(float32(0.8))
	}
	movedX := here.X + d.VelocityX*step
	movedY := here.Y + d.VelocityY*step
	movedZ := here.Z + d.VelocityZ*step
	vx, vy, vz := dragonNormalizeF(float32(d.VelocityX), float32(d.VelocityY), float32(d.VelocityZ))
	slide := float32(0.8 + 0.15*float64((dragonDotF(vx, vy, vz, fx, fy, fz)+1)/2))
	d.VelocityX *= float64(slide)
	d.VelocityY *= 0.91
	d.VelocityZ *= float64(slide)
	if isFiniteFloat64(movedX) && isFiniteFloat64(movedY) && isFiniteFloat64(movedZ) {
		d.X, d.Y, d.Z = movedX, movedY, movedZ
	}
	horizontal := math.Sqrt(d.VelocityX*d.VelocityX + d.VelocityZ*d.VelocityZ)
	if isFiniteFloat64(horizontal) && horizontal > 1e-4 {
		d.Pitch = float32(-math.Atan2(d.VelocityY, horizontal) * 180 / math.Pi)
	} else {
		d.Pitch = 0
	}
}

func (d *dragonEntity) dragonOffCourse() bool {
	away := 0.0
	if d.PhaseTargetValid {
		dx := d.PhaseTarget.X - d.X
		dy := d.PhaseTarget.Y - d.Y
		dz := d.PhaseTarget.Z - d.Z
		away = dx*dx + dy*dy + dz*dz
	}
	return !isFiniteFloat64(away) || away < 100 || away > 22500
}

func (s *Server) dragonToNextNodeLocked(d *dragonEntity) {
	if d.Path.done() {
		return
	}
	node := d.Path.Points[d.Path.Next]
	d.Path.Next++
	y := node.Y
	if node.YDraw {
		y += float64(float32(s.nextRandomFloat24() * 20))
	}
	d.PhaseTarget = dragonPathPoint{X: node.X, Y: y, Z: node.Z}
	d.PhaseTargetValid = true
}

func (s *Server) dragonCircleOnLocked(d *dragonEntity, outer bool, turn dragonPhase) {
	if d.Path.done() {
		crystals := s.dragonAliveCrystalCountLocked()
		first := dragonPhaseMinNode(crystals)
		from := s.dragonClosestNodeLocked(d, d.X, d.Y, d.Z)
		to := from
		if s.nextInt(8) == 0 {
			if turn == dragonPhaseHoldingPattern {
				d.Brain.Clockwise = !d.Brain.Clockwise
			} else {
				d.StrafeClockwise = !d.StrafeClockwise
			}
			to += 6
		}
		cw := d.Brain.Clockwise
		if turn != dragonPhaseHoldingPattern {
			cw = d.StrafeClockwise
		}
		if cw {
			to++
		} else {
			to--
		}
		if outer {
			to = ((to % 12) + 12) % 12
		} else {
			to = ((to - 12) & 7) + 12
		}
		d.Path = d.findDragonPathPoints(from, to, nil, first)
		if d.Path.Valid {
			d.Path.Next++
		}
	}
	s.dragonToNextNodeLocked(d)
}

func (s *Server) dragonHoldingPatternTargetLocked(d *dragonEntity, players []*session) {
	crystals := -1
	if d.Path.Valid && d.Path.done() {
		portal := dragonPortalPoint(d)
		crystals = s.dragonAliveCrystalCountLocked()
		if s.nextInt(crystals+3) == 0 {
			s.setDragonPhaseLocked(d, dragonPhaseLandingApproach)
			return
		}
		player := dragonNearestPlayerTo(s, d, players, portal)
		away := 64.0
		if player != nil {
			px, py, pz, _, _ := player.playerPosition()
			if !math.IsNaN(px) && !math.IsInf(px, 0) &&
				!math.IsNaN(py) && !math.IsInf(py, 0) &&
				!math.IsNaN(pz) && !math.IsInf(pz, 0) {
				away = dragonDistanceToCenterSquared(portal, dragonPathPoint{X: px, Y: py, Z: pz}) / 512
			}
		}
		awayBound := 2
		if !math.IsNaN(away) && !math.IsInf(away, 0) && away >= 0 {
			const maxAway = 1 << 20
			if away > maxAway {
				away = maxAway
			}
			awayBound = int(away + 2)
		}
		if player != nil && (s.nextInt(awayBound) == 0 || s.nextInt(crystals+2) == 0) {
			d.TargetPlayer = player
			s.setDragonPhaseLocked(d, dragonPhaseStrafePlayer)
			return
		}
	}
	// 原版 DragonHoldingPatternPhase.findNewTarget：dragonFight 存在且仍有
	// 存活水晶时外圈（0..11）盘旋，水晶全部死亡后改走中圈（12..19）。
	outer := false
	if s != nil && s.dragonCrystals != nil {
		if crystals < 0 {
			crystals = s.dragonAliveCrystalCountLocked()
		}
		outer = crystals > 0
	}
	s.dragonCircleOnLocked(d, outer, dragonPhaseHoldingPattern)
}

func (s *Server) dragonStrafeLift(dx, dz float64) float64 {
	lift := float64(float32(0.4)) + math.Sqrt(dx*dx+dz*dz)/80 - 1
	if lift > 10 {
		lift = 10
	}
	return lift
}

func (s *Server) dragonStrafeAtLocked(d *dragonEntity, target *session) {
	if target == nil {
		return
	}
	d.StrafeAttackTarget = target
	d.StrafePlayer = target
	here := dragonPathPoint{X: d.X, Y: d.Y, Z: d.Z}
	px, py, pz, _, _ := target.playerPosition()
	there := dragonPathPoint{X: px, Y: py, Z: pz}
	from := s.dragonClosestNodeLocked(d, here.X, here.Y, here.Z)
	to := s.dragonClosestNodeToLocked(d, there)
	x := math.Floor(there.X)
	z := math.Floor(there.Z)
	up := s.dragonStrafeLift(x-here.X, z-here.Z)
	last := dragonPathPoint{X: x, Y: math.Floor(there.Y + up), Z: z}
	first := dragonPhaseMinNode(s.dragonAliveCrystalCountLocked())
	d.Path = d.findDragonPathPoints(from, to, &last, first)
	if d.Path.Valid {
		d.Path.Next++
		s.dragonToNextNodeLocked(d)
	}
}

func (s *Server) dragonStrafeTickLocked(d *dragonEntity, actions *dragonTickActions) {
	target := d.StrafeAttackTarget
	if target == nil || target.isDead() {
		s.setDragonPhaseLocked(d, dragonPhaseHoldingPattern)
		return
	}
	here := dragonPathPoint{X: d.X, Y: d.Y, Z: d.Z}
	px, py, pz, _, _ := target.playerPosition()
	if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) ||
		!isFiniteFloat64(here.X) || !isFiniteFloat64(here.Y) || !isFiniteFloat64(here.Z) {
		s.setDragonPhaseLocked(d, dragonPhaseHoldingPattern)
		return
	}
	there := dragonPathPoint{X: px, Y: py, Z: pz}
	if d.Path.Valid && d.Path.done() {
		up := s.dragonStrafeLift(there.X-here.X, there.Z-here.Z)
		d.PhaseTarget = dragonPathPoint{X: there.X, Y: there.Y + up, Z: there.Z}
		d.PhaseTargetValid = true
	}
	if d.dragonOffCourse() {
		crystals := s.dragonAliveCrystalCountLocked()
		s.dragonCircleOnLocked(d, crystals > 0, dragonPhaseStrafePlayer)
	}
	distSq := (here.X-there.X)*(here.X-there.X) + (here.Y-there.Y)*(here.Y-there.Y) + (here.Z-there.Z)*(here.Z-there.Z)
	if !isFiniteFloat64(distSq) || distSq >= 4096 || !s.dragonSenses(d, target) {
		if d.StrafeFireballCharge > 0 {
			d.StrafeFireballCharge--
		}
		return
	}
	d.StrafeFireballCharge++
	angle := dragonAimAngleF(d.Yaw, float32(there.X-here.X), float32(there.Z-here.Z))
	if d.StrafeFireballCharge >= dragonStrafeFireballCharge && angle >= 0 && angle < 10 {
		actions.fireball = true
		actions.fireballTarget = there
		d.StrafeFireballCharge = 0
		if d.Path.Valid {
			d.Path.Next = len(d.Path.Points)
		}
		s.setDragonPhaseLocked(d, dragonPhaseHoldingPattern)
	}
}

func (s *Server) dragonChargeTickLocked(d *dragonEntity, actions *dragonTickActions) {
	if !d.PhaseTargetValid {
		s.setDragonPhaseLocked(d, dragonPhaseHoldingPattern)
		return
	}
	if d.TimeSinceCharge > 0 {
		recovered := d.TimeSinceCharge
		d.TimeSinceCharge++
		if recovered >= dragonChargeRecoveryTicks {
			d.ChargeTargetValid = false
			s.setDragonPhaseLocked(d, dragonPhaseHoldingPattern)
			return
		}
	}
	if d.dragonOffCourse() {
		d.TimeSinceCharge++
	}
	if d.DivePlayer != nil && !d.DivePlayer.isDead() {
		px, py, pz, _, _ := d.DivePlayer.playerPosition()
		if isFiniteFloat64(px) && isFiniteFloat64(py) && isFiniteFloat64(pz) &&
			isFiniteFloat64(d.X) && isFiniteFloat64(d.Y) && isFiniteFloat64(d.Z) {
			dx, dy, dz := px-d.X, py-d.Y, pz-d.Z
			if distSq := dx*dx + dy*dy + dz*dz; isFiniteFloat64(distSq) && distSq <= 2.5*2.5 {
				actions.diveHit = true
				actions.divePlayer = d.DivePlayer
			}
		}
	}
}

func (s *Server) dragonLandingApproachTargetLocked(d *dragonEntity, players []*session) {
	if !d.Path.Valid || d.Path.done() {
		first := dragonPhaseMinNode(s.dragonAliveCrystalCountLocked())
		from := s.dragonClosestNodeLocked(d, d.X, d.Y, d.Z)
		portal := dragonPortalPoint(d)
		player := dragonNearestPlayerTo(s, d, players, portal)
		var toPoint dragonPathPoint
		if player == nil {
			toPoint = dragonPathPoint{X: 40, Y: portal.Y, Z: 0}
		} else {
			px, _, pz, _, _ := player.playerPosition()
			ax, _, az := dragonNormalizeF(float32(px), 0, float32(pz))
			toPoint = dragonPathPoint{X: float64(-ax) * 40, Y: 105, Z: float64(-az) * 40}
		}
		to := s.dragonClosestNodeToLocked(d, toPoint)
		d.Path = d.findDragonPathPoints(from, to, &portal, first)
		if d.Path.Valid {
			d.Path.Next++
		}
	}
	s.dragonToNextNodeLocked(d)
	if d.Path.Valid && d.Path.done() {
		s.setDragonPhaseLocked(d, dragonPhaseLanding)
	}
}

func (s *Server) dragonScanTickLocked(d *dragonEntity, players []*session) {
	d.ScanningTime++
	here := dragonPathPoint{X: d.X, Y: d.Y, Z: d.Z}
	var target *session
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		if !player.canBeAttacked() || player.gameModeID() == 3 {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			continue
		}
		dx, dy, dz := px-here.X, py-here.Y, pz-here.Z
		distSq := dx*dx + dy*dy + dz*dz
		if !isFiniteFloat64(distSq) || distSq > 20*20 || dy > 10 || dy < -10 || !s.dragonSenses(d, player) {
			continue
		}
		target = player
		break
	}
	if target != nil {
		if d.ScanningTime > dragonScanAttackDelay {
			s.setDragonPhaseLocked(d, dragonPhaseSittingAttacking)
			return
		}
		px, _, pz, _, _ := target.playerPosition()
		angle := dragonAimAngleF(d.Yaw, float32(px-here.X), float32(pz-here.Z))
		if angle < 0 || angle > 10 {
			head := d.dragonHeadPoint()
			dx, dz := px-head.X, pz-head.Z
			turn := dragonClampF(dragonWrapDegreesF(float32(180-float32(math.Atan2(dx, dz))*dragonRadiansToDegrees)-d.Yaw), -100, 100)
			d.YawA = float32(d.YawA * 0.8)
			reach := float32(math.Sqrt(dx*dx+dz*dz)) + 1
			capped := reach
			if capped > 40 {
				capped = 40
			}
			d.YawA = float32(d.YawA + float32(turn*float32(float32(0.7)/capped)/reach))
			d.Yaw = float32(d.Yaw + d.YawA)
		}
		return
	}
	if d.ScanningTime >= dragonScanningIdleTicks {
		var charge *session
		for _, player := range players {
			if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
				continue
			}
			if !player.canBeAttacked() || player.gameModeID() == 3 {
				continue
			}
			px, py, pz, _, _ := player.playerPosition()
			if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
				continue
			}
			dx, dy, dz := px-here.X, py-here.Y, pz-here.Z
			if distSq := dx*dx + dy*dy + dz*dz; !isFiniteFloat64(distSq) || distSq > 150*150 {
				continue
			}
			if s.dragonSenses(d, player) {
				charge = player
				break
			}
		}
		s.setDragonPhaseLocked(d, dragonPhaseTakeoff)
		if charge != nil {
			px, py, pz, _, _ := charge.playerPosition()
			d.ChargeTarget = dragonPathPoint{X: px, Y: py, Z: pz}
			d.ChargeTargetValid = true
			d.DivePlayer = charge
			d.DiveX, d.DiveY, d.DiveZ = px, py, pz
			s.setDragonPhaseLocked(d, dragonPhaseChargingPlayer)
		}
	}
}

func (s *Server) dragonFlameTickLocked(d *dragonEntity) bool {
	d.FlameTicks++
	if d.FlameTicks >= dragonFlameTicks {
		if d.FlameCount >= dragonFlameAttacks {
			s.setDragonPhaseLocked(d, dragonPhaseTakeoff)
		} else {
			s.setDragonPhaseLocked(d, dragonPhaseSittingScanning)
		}
		return false
	}
	if d.FlameTicks != dragonFlameWarmup {
		return false
	}
	if len(d.BreathClouds) >= maxDragonBreathClouds {
		return false
	}
	here := dragonPathPoint{X: d.X, Y: d.Y, Z: d.Z}
	head := d.dragonHeadPoint()
	if !isFiniteFloat64(here.X) || !isFiniteFloat64(here.Y) || !isFiniteFloat64(here.Z) ||
		!isFiniteFloat64(head.X) || !isFiniteFloat64(head.Y) || !isFiniteFloat64(head.Z) {
		return false
	}
	outX, _, outZ := dragonNormalizeF(float32(head.X-here.X), 0, float32(head.Z-here.Z))
	x := head.X + float64(outX)*2.5
	z := head.Z + float64(outZ)*2.5
	top := head.Y + 0.5
	y := top
	w := s.worldFor(world.DimensionEnd)
	if w != nil {
		for steps := 0; ; steps++ {
			if !s.isAirState(w.BlockAtNoLoad(int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z)))) {
				break
			}
			y -= 1
			if steps >= dragonFlameSearchDepth {
				y = top
				break
			}
		}
	}
	cloud := &dragonBreathCloud{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), dim: world.DimensionEnd,
		x: x, y: math.Floor(y) + 1, z: z,
		radius: 5, remaining: 200, ownerID: d.ID,
		configured: true, maxRadius: 5, radiusPerTick: 0,
		waitTicks: 0, reapplyTicks: 20, damage: 6,
		spawnParticle: "minecraft:dragon_breath",
	}
	d.BreathClouds = append(d.BreathClouds, cloud)
	d.FlameCloudID = cloud.ID
	return false
}

func (s *Server) dragonTakeoffTargetLocked(d *dragonEntity) {
	crystals := s.dragonAliveCrystalCountLocked()
	first := dragonPhaseMinNode(crystals)
	from := s.dragonClosestNodeLocked(d, d.X, d.Y, d.Z)
	portal := dragonPortalPoint(d)
	lift := math.Sqrt(dragonDistanceToCenterSquared(portal, dragonPathPoint{X: d.X, Y: d.Y, Z: d.Z})) / 4
	if lift < 1 {
		lift = 1
	}
	pitch := float32(float32(-float32(6/lift)*1.5) * 5)
	lookX, _, lookZ := dragonViewVectorF(pitch, d.HeadYaw)
	toPoint := dragonPathPoint{X: float64(-lookX) * 40, Y: 105, Z: float64(-lookZ) * 40}
	to := s.dragonClosestNodeToLocked(d, toPoint)
	if crystals > 0 {
		to = ((to % 12) + 12) % 12
	} else {
		to = ((to - 12) & 7) + 12
	}
	d.Path = d.findDragonPathPoints(from, to, nil, first)
	if !d.Path.Valid {
		return
	}
	d.Path.Next++
	if !d.Path.done() {
		s.dragonToNextNodeLocked(d)
	}
}

func (s *Server) dragonPhaseServerTickLocked(d *dragonEntity, players []*session, actions *dragonTickActions) {
	switch d.Phase {
	case dragonPhaseHoldingPattern:
		d.OrbitTicks++
		if d.dragonOffCourse() {
			s.dragonHoldingPatternTargetLocked(d, players)
		}
	case dragonPhaseStrafePlayer:
		s.dragonStrafeTickLocked(d, actions)
	case dragonPhaseChargingPlayer:
		s.dragonChargeTickLocked(d, actions)
	case dragonPhaseLandingApproach:
		if d.dragonOffCourse() {
			s.dragonLandingApproachTargetLocked(d, players)
		}
	case dragonPhaseLanding:
		portal := dragonPortalPoint(d)
		if !d.PhaseTargetValid {
			d.PhaseTarget = dragonPathPoint{X: portal.X + 0.5, Y: portal.Y, Z: portal.Z + 0.5}
			d.PhaseTargetValid = true
		}
		dx, dy, dz := d.PhaseTarget.X-d.X, d.PhaseTarget.Y-d.Y, d.PhaseTarget.Z-d.Z
		if dx*dx+dy*dy+dz*dz < 1 {
			d.FlameCount = 0
			s.setDragonPhaseLocked(d, dragonPhaseSittingScanning)
		}
	case dragonPhaseTakeoff:
		if !d.FirstTakeoffTick && d.Path.Valid {
			portal := dragonPortalPoint(d)
			if dragonDistanceToCenterSquared(portal, dragonPathPoint{X: d.X, Y: d.Y, Z: d.Z}) >= 100 {
				s.setDragonPhaseLocked(d, dragonPhaseHoldingPattern)
			}
		} else {
			d.FirstTakeoffTick = false
			s.dragonTakeoffTargetLocked(d)
		}
	case dragonPhaseSittingScanning:
		s.dragonScanTickLocked(d, players)
	case dragonPhaseSittingAttacking:
		d.AttackingTicks++
		if d.AttackingTicks > dragonRoarTicks {
			s.setDragonPhaseLocked(d, dragonPhaseSittingFlaming)
		}
	case dragonPhaseSittingFlaming:
		if s.dragonFlameTickLocked(d) {
			actions.breath = true
		}
	}
}

// tickDragonPhaseLocked 按原版 EnderDragon.tick 顺序推进：阶段 tick（若
// 阶段在 tick 中切换，再对新阶段补一次 doServerTick）、按原阶段目标飞行。
func (s *Server) tickDragonPhaseLocked(d *dragonEntity, players []*session) dragonTickActions {
	var actions dragonTickActions
	if d.Sensed != nil {
		clear(d.Sensed)
	}
	d.PhaseTicks++
	if d.HurtTime > 0 {
		d.HurtTime--
	}
	d.Yaw = dragonWrapDegreesF(d.Yaw)
	if d.Phase == dragonPhaseNone {
		d.Phase = dragonPhaseHoldingPattern
		s.beginDragonPhaseLocked(d, d.Phase)
	}
	d.recordFlightHistoryPos(d.X, d.Y, d.Z)
	fromX, fromZ := d.X, d.Z
	flying := d.Phase
	s.dragonPhaseServerTickLocked(d, players, &actions)
	if d.Phase != flying {
		flying = d.Phase
		s.dragonPhaseServerTickLocked(d, players, &actions)
	}
	var target dragonPathPoint
	var valid bool
	if flying == d.Phase {
		target, valid = d.phaseFlyTarget()
	} else {
		left := d.LeftTargets[flying]
		target, valid = left.point, left.valid
	}
	d.dragonFly(flying, target, valid)
	s.updateDragonPartsLocked(d, players, &actions)
	// BodyRotationControl.clientTick：实际发生位移时头部逐步转向身体，单 tick
	// 最多保留 75° 滞后（Mob.getMaxHeadYRot）。
	if dx, dz := d.X-fromX, d.Z-fromZ; dx*dx+dz*dz > 2.5000003e-7 {
		behind := dragonClampF(dragonWrapDegreesF(d.Yaw-d.HeadYaw), -75, 75)
		d.HeadYaw = float32(d.Yaw - behind)
	}
	d.setBrainActivity(dragonActivityForPhase(d.Phase))
	// 兼容旧测试的栖息/起飞计数镜像（不参与阶段判定）。
	if d.Phase == dragonPhaseTakeoff {
		if d.TakeoffTicks < dragonTakeoffTicks {
			d.TakeoffTicks = dragonTakeoffTicks
		}
		if d.TakeoffTicks > 0 {
			d.TakeoffTicks--
		}
	} else {
		d.TakeoffTicks = 0
	}
	return actions
}
