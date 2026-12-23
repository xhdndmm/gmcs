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

// 末影龙多部位碰撞箱（对照 1.21.11 EnderDragon.aiStep / moveParts / touch /
// checkWalls）：头、颈、身体、双翼、尾巴各自维护独立世界坐标和碰撞盒。

type dragonVec3 struct {
	X, Y, Z float64
}

type dragonPartsState struct {
	Head  dragonVec3
	Neck  dragonVec3
	Body  dragonVec3
	WingL dragonVec3
	WingR dragonVec3
	Tail1 dragonVec3
	Tail2 dragonVec3
	Tail3 dragonVec3
}

type dragonPartBox struct {
	MinX, MinY, MinZ float64
	MaxX, MaxY, MaxZ float64
}

func dragonMakeBox(center dragonVec3, width, height float64) dragonPartBox {
	half := width / 2
	return dragonPartBox{
		MinX: center.X - half, MinY: center.Y, MinZ: center.Z - half,
		MaxX: center.X + half, MaxY: center.Y + height, MaxZ: center.Z + half,
	}
}

func (b dragonPartBox) grown(across, up, down float64) dragonPartBox {
	return dragonPartBox{
		MinX: b.MinX - across, MinY: b.MinY - up - down, MinZ: b.MinZ - across,
		MaxX: b.MaxX + across, MaxY: b.MaxY + up - down, MaxZ: b.MaxZ + across,
	}
}

func (b dragonPartBox) containsPoint(x, y, z float64) bool {
	return x >= b.MinX && x <= b.MaxX && y >= b.MinY && y <= b.MaxY && z >= b.MinZ && z <= b.MaxZ
}

func (b dragonPartBox) intersectsPlayer(x, y, z float64) bool {
	// 玩家碰撞盒宽 0.6、高 1.8；翼展等大盒按脚底/头顶范围相交判定。
	return x+0.3 >= b.MinX && x-0.3 <= b.MaxX &&
		y+1.8 >= b.MinY && y <= b.MaxY &&
		z+0.3 >= b.MinZ && z-0.3 <= b.MaxZ
}

func (b dragonPartBox) intersectsMob(m *mob) bool {
	if m == nil {
		return false
	}
	// 非玩家实体使用服务端统一的 mobBox（0.6×1.95）。
	return m.X+0.3 >= b.MinX && m.X-0.3 <= b.MaxX &&
		m.Y+1.95 >= b.MinY && m.Y <= b.MaxY &&
		m.Z+0.3 >= b.MinZ && m.Z-0.3 <= b.MaxZ
}

// rayBoxIntersect 返回射线与 AABB 的进入距离 t（起点在盒内为 0）。
func dragonRayBoxIntersect(ox, oy, oz, dx, dy, dz float64, b dragonPartBox) (float64, bool) {
	tmin, tmax := 0.0, math.Inf(1)
	axes := [3][5]float64{
		{ox, dx, b.MinX, b.MaxX, 0},
		{oy, dy, b.MinY, b.MaxY, 0},
		{oz, dz, b.MinZ, b.MaxZ, 0},
	}
	for _, a := range axes {
		o, d, minV, maxV := a[0], a[1], a[2], a[3]
		if math.Abs(d) < 1e-9 {
			if o < minV || o > maxV {
				return 0, false
			}
			continue
		}
		t1 := (minV - o) / d
		t2 := (maxV - o) / d
		if t1 > t2 {
			t1, t2 = t2, t1
		}
		if t1 > tmin {
			tmin = t1
		}
		if t2 < tmax {
			tmax = t2
		}
		if tmin > tmax {
			return 0, false
		}
	}
	return tmin, true
}

// dragonAttackPart 使用玩家眼睛位置与视线方向选择射线命中的最近部位；
// 原版 EnderDragon.hurt 只对 head/neck 造成全额伤害，其它部位造成
// amount/4 + min(amount,1)。返回部位名与是否命中。
func dragonAttackPart(player *session, dragon *dragonEntity) (string, bool) {
	if player == nil || dragon == nil {
		return "", false
	}
	px, py, pz, yaw, pitch := player.playerPosition()
	ey := py + playerEyeHeight
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dx := -math.Cos(pitchRad) * math.Sin(yawRad)
	dy := -math.Sin(pitchRad)
	dz := math.Cos(pitchRad) * math.Cos(yawRad)
	reach := playerEntityInteractionRange(player)
	bestT := reach + 1e-6
	bestName := ""
	for _, entry := range dragon.dragonPartBoxes() {
		t, ok := dragonRayBoxIntersect(px, ey, pz, dx, dy, dz, entry.part)
		if ok && t <= bestT {
			bestT = t
			bestName = entry.name
		}
	}
	return bestName, bestName != ""
}

// dragonPartDamage 按原版 EnderDragon.hurt 对非头颈部位缩放伤害。
func dragonPartDamage(part string, amount float32) float32 {
	if part == "head" || part == "neck" {
		return amount
	}
	damage := amount/4 + min32(amount, 1)
	if damage < 0.01 {
		return 0
	}
	return damage
}

func min32(a, b float32) float32 {
	if a < b {
		return a
	}
	return b
}

// dragonWingKnockback 返回原版双翼碰撞对实体的击退速度向量：以身体中心
// 到目标的水平平方距离 d2 归一化后乘 4，最小 d2=0.1，垂直 0.2。
func dragonWingKnockback(x, z float64, body dragonPartBox) (vx, vy, vz float64) {
	middleX := (body.MinX + body.MaxX) / 2
	middleZ := (body.MinZ + body.MaxZ) / 2
	dx, dz := x-middleX, z-middleZ
	away := dx*dx + dz*dz
	if away < 0.1 {
		away = 0.1
	}
	return dx / away * 4, 0.2, dz / away * 4
}

func (d *dragonEntity) dragonPartBoxes() [8]struct {
	part dragonPartBox
	name string
} {
	var out [8]struct {
		part dragonPartBox
		name string
	}
	out[0] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.Head, 1, 1), "head"}
	out[1] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.Neck, 3, 3), "neck"}
	out[2] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.Body, 5, 3), "body"}
	out[3] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.WingL, 4, 2), "wing"}
	out[4] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.WingR, 4, 2), "wing"}
	out[5] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.Tail1, 2, 2), "tail"}
	out[6] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.Tail2, 2, 2), "tail"}
	out[7] = struct {
		part dragonPartBox
		name string
	}{dragonMakeBox(d.Parts.Tail3, 2, 2), "tail"}
	return out
}

// dragonHeightAgo 返回 DragonFlightHistory 中 ticks 个 tick 前的高度；
// recordFlightHistory 写入后索引后移，所以最新值位于 index-1。
func (d *dragonEntity) dragonHeightAgo(ticks int) float64 {
	index := d.FlightHistoryIndex - 1 - ticks
	index %= dragonHistoryLength
	if index < 0 {
		index += dragonHistoryLength
	}
	return d.FlightHistory[index]
}

// dragonHistoryPosAgo 返回 ticks 个 tick 前的 X/Y/Z 历史位置。
func (d *dragonEntity) dragonHistoryPosAgo(ticks int) dragonVec3 {
	index := d.FlightHistoryIndex - 1 - ticks
	index %= dragonHistoryLength
	if index < 0 {
		index += dragonHistoryLength
	}
	return dragonVec3{X: d.FlightHistoryX[index], Y: d.FlightHistory[index], Z: d.FlightHistoryZ[index]}
}

// updateDragonPartsLocked 更新头/颈/身体/双翼/尾巴并执行本 tick 的碰撞伤害
// 与方块碰撞/破坏。调用方持有 entityMu。
func (s *Server) updateDragonPartsLocked(d *dragonEntity, players []*session, actions *dragonTickActions) {
	if d == nil {
		return
	}
	here := dragonVec3{X: d.X, Y: d.Y, Z: d.Z}
	tilt := float32(float32(float32(d.dragonHeightAgo(5)-d.dragonHeightAgo(10))*10) * dragonDegreesToRadians)
	tiltCos := dragonJavaCosF(tilt)
	tiltSin := dragonJavaSinF(tilt)
	yaw := float32(d.Yaw * dragonDegreesToRadians)
	sin := dragonJavaSinF(yaw)
	cos := dragonJavaCosF(yaw)
	at := func(x, y, z float64) dragonVec3 {
		return dragonVec3{X: here.X + x, Y: here.Y + y, Z: here.Z + z}
	}
	d.Parts.Body = at(float64(float32(sin*0.5)), 0, float64(float32(-cos*0.5)))
	d.Parts.WingL = at(float64(float32(cos*4.5)), 2, float64(float32(sin*4.5)))
	d.Parts.WingR = at(float64(float32(cos*-4.5)), 2, float64(float32(sin*-4.5)))
	// 尾段取原版延迟位置（latency position）：有位置历史时使用
	// 6/8/10 tick 前的位置，否则回退到身体朝向的外推位置（轻量单元测试）。
	if d.FlightHistoryPosInit {
		d.Parts.Tail1 = d.dragonHistoryPosAgo(6)
		d.Parts.Tail2 = d.dragonHistoryPosAgo(8)
		d.Parts.Tail3 = d.dragonHistoryPosAgo(10)
	} else {
		d.Parts.Tail1 = at(float64(float32(-sin*8)), 1.0, float64(float32(cos*8)))
		d.Parts.Tail2 = at(float64(float32(-sin*12)), 1.0, float64(float32(cos*12)))
		d.Parts.Tail3 = at(float64(float32(-sin*16)), 1.0, float64(float32(cos*16)))
	}
	s.dragonTouchLocked(d, players, actions)
	headYaw := float32(yaw - float32(d.YawA*float32(0.01)))
	headSin := dragonJavaSinF(headYaw)
	headCos := dragonJavaCosF(headYaw)
	drop := float32(d.dragonHeightAgo(5) - d.dragonHeightAgo(0))
	if isSittingDragonPhase(d.Phase) {
		drop = -1
	}
	reach := func(length float32) dragonVec3 {
		return at(
			float64(float32(float32(headSin*length)*tiltCos)),
			float64(float32(drop+float32(tiltSin*length))),
			float64(float32(float32(-headCos*length)*tiltCos)),
		)
	}
	d.Parts.Head = reach(6.5)
	d.Parts.Neck = reach(5.5)
	s.dragonCheckWallsLocked(d, actions)
}

// dragonTouchLocked 实现 EnderDragon.aiStep 的 part 攻击判定：受击后 10 tick
// 内不攻击；双翼击退并造成 5 点伤害（栖息时不造成伤害），头/颈各造成 10 点。
func (s *Server) dragonTouchLocked(d *dragonEntity, players []*session, actions *dragonTickActions) {
	if d.HurtTime > 0 {
		return
	}
	sitting := isSittingDragonPhase(d.Phase)
	bodyBox := dragonMakeBox(d.Parts.Body, 5, 3)
	middleX := (bodyBox.MinX + bodyBox.MaxX) / 2
	middleZ := (bodyBox.MinZ + bodyBox.MaxZ) / 2
	wingBoxes := []dragonPartBox{
		dragonMakeBox(d.Parts.WingL, 4, 2).grown(4, 2, 2),
		dragonMakeBox(d.Parts.WingR, 4, 2).grown(4, 2, 2),
	}
	headBox := dragonMakeBox(d.Parts.Head, 1, 1).grown(1, 1, 0)
	neckBox := dragonMakeBox(d.Parts.Neck, 3, 3).grown(1, 1, 0)

	_ = middleX
	_ = middleZ
	pushAway := func(x, z float64) (float64, float64) {
		vx, _, vz := dragonWingKnockback(x, z, bodyBox)
		return vx, vz
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionEnd || player.isDead() {
			continue
		}
		if !player.canBeAttacked() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !sitting {
			for _, box := range wingBoxes {
				if !box.intersectsPlayer(px, py, pz) {
					continue
				}
				if s.damagePlayer(player, 5, "dragon", d.ID, s.mobAttackDamageTypeID, &[3]float64{d.X, d.Y, d.Z}) {
					vx, vz := pushAway(px, pz)
					player.tryWrite(protocol.EncodeEntityVelocity(player.entityID, vx, 0.2, vz))
				}
				break
			}
		}
		if headBox.intersectsPlayer(px, py, pz) || neckBox.intersectsPlayer(px, py, pz) {
			s.damagePlayer(player, 10, "dragon", d.ID, s.mobAttackDamageTypeID, &[3]float64{d.X, d.Y, d.Z})
		}
	}
	// 非玩家实体同样受翅膀/头颈碰撞影响。
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != world.DimensionEnd {
			continue
		}
		hitWing := false
		for _, box := range wingBoxes {
			if box.intersectsMob(m) {
				hitWing = true
				break
			}
		}
		if hitWing && !sitting {
			vx, vz := pushAway(m.X, m.Z)
			m.MotionX += vx
			m.MotionY = 0.2
			m.MotionZ += vz
			if m.HurtCooldown == 0 {
				env := &mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
				if s.damageMobFrom(nil, m, 5, s.mobAttackDamageTypeID, env) {
					actions.packets = append(actions.packets, env.packets...)
				}
			}
		}
		if headBox.intersectsMob(m) || neckBox.intersectsMob(m) {
			if m.HurtCooldown == 0 {
				env := &mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
				if s.damageMobFrom(nil, m, 10, s.mobAttackDamageTypeID, env) {
					actions.packets = append(actions.packets, env.packets...)
				}
			}
		}
	}
}

// dragonCheckWallsLocked 实现 EnderDragon.checkWalls：头/颈/身体盒内非空气、
// 非 dragon_transparent 的方块在 mobGriefing 开启且非 dragon_immune 时被移除；
// 不可破坏方块会使龙本 tick 处于 blocked 状态（飞行速度 ×0.8）。
func (s *Server) dragonCheckWallsLocked(d *dragonEntity, actions *dragonTickActions) {
	w := s.worldFor(world.DimensionEnd)
	if w == nil {
		d.Blocked = false
		return
	}
	griefing := true
	if s != nil {
		// 直接读取零值安全 atomic；未初始化时默认 true（与原版默认一致）。
		griefing = s.rules.mobGriefing.Load()
	}
	boxes := []dragonPartBox{
		dragonMakeBox(d.Parts.Head, 1, 1),
		dragonMakeBox(d.Parts.Neck, 3, 3),
		dragonMakeBox(d.Parts.Body, 5, 3),
	}
	inWall := false
	removed := false
	visited := make(map[[3]int]struct{}, 64)
	for _, box := range boxes {
		x0, y0, z0 := int(math.Floor(box.MinX)), int(math.Floor(box.MinY)), int(math.Floor(box.MinZ))
		x1, y1, z1 := int(math.Floor(box.MaxX)), int(math.Floor(box.MaxY)), int(math.Floor(box.MaxZ))
		for x := x0; x <= x1; x++ {
			for y := y0; y <= y1; y++ {
				for z := z0; z <= z1; z++ {
					key := [3]int{x, y, z}
					if _, ok := visited[key]; ok {
						continue
					}
					visited[key] = struct{}{}
					state := w.BlockAtNoLoad(x, y, z)
					if s.isAirState(state) || registry.BlockTagContains("minecraft:dragon_transparent", state) {
						continue
					}
					if griefing && !registry.BlockTagContains("minecraft:dragon_immune", state) {
						if w.SetBlock(x, y, z, world.AirBlock) {
							actions.blockBreaks = append(actions.blockBreaks, key)
						}
						removed = true
					} else {
						inWall = true
					}
				}
			}
		}
	}
	if removed {
		// 原版 checkWalls 在移除方块后按最后遍历盒尺寸消耗三个随机数。
		body := boxes[len(boxes)-1]
		s.nextInt(int(math.Floor(body.MaxX)) - int(math.Floor(body.MinX)) + 1)
		s.nextInt(int(math.Floor(body.MaxY)) - int(math.Floor(body.MinY)) + 1)
		s.nextInt(int(math.Floor(body.MaxZ)) - int(math.Floor(body.MinZ)) + 1)
	}
	d.Blocked = inWall
}

// dragonPartHitByPlayer 检查玩家视线交互距离内是否可命中任一龙部位碰撞盒。
func dragonPartHitByPlayer(player *session, dragon *dragonEntity) bool {
	if player == nil || dragon == nil {
		return false
	}
	px, py, pz, _, _ := player.playerPosition()
	ex, ey, ez := px, py+playerEyeHeight, pz
	reach := playerEntityInteractionRange(player)
	for _, entry := range dragon.dragonPartBoxes() {
		box := entry.part
		cx := math.Max(box.MinX, math.Min(ex, box.MaxX))
		cy := math.Max(box.MinY, math.Min(ey, box.MaxY))
		cz := math.Max(box.MinZ, math.Min(ez, box.MaxZ))
		dx, dy, dz := ex-cx, ey-cy, ez-cz
		if dx*dx+dy*dy+dz*dz <= reach*reach {
			return true
		}
	}
	return false
}
