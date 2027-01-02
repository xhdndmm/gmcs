//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

const (
	// targetBlockName 是标靶方块名。
	targetBlockName = "minecraft:target"
	// targetBlockPowerValues 是标靶 power 属性的取值个数（0–15）。
	targetBlockPowerValues = 16
	// targetBlockPowerTicks 是命中后输出保持的 tick 数（原版 20 tick）。
	targetBlockPowerTicks = 20
	// targetBlockHitMargin 是投射物命中搜索时沿运动方向的延长量，
	// 与箭矢自身碰撞盒半宽一致。
	targetBlockHitMargin = 0.15
	// maxProjectileRaycastDistance 是单次投射物射线检测允许的最大位移（格）。
	// 正常高速箭矢/三叉戟每 tick 位移远小于该值。
	maxProjectileRaycastDistance = 64.0
	// maxProjectileRaycastSteps 是 3D DDA 射线遍历的体素访问上限。
	maxProjectileRaycastSteps = 256
)

// targetBlockStateTable 把 power 0–15 映射为方块状态 ID。
//
// 注册表当前没有收录 minecraft:target 的属性状态（不在
// internal/registry/block_states_generated.go 的 BlockPropertyStates 中），
// 只有 block_state_names_generated.go 给出的连续状态区间 21550–21565。
// 因此这里按“区间起始状态 = power 0、单整型属性按值升序排列”推断映射：
// 该顺序与本仓库中同类单整型属性方块一致（composter level 0–8 为
// 21541–21549、light_weighted_pressure_plate power 0–15 为 11029–11044），
// **但没有从 reports/blocks.json 验证过，也未与原版状态表逐项核对**。
//
// 推断结果只在自校验通过后才启用：区间内 16 个状态名必须全部是
// minecraft:target，且紧随区间之后的那个状态不能属于标靶（保证数量正好 16）。
// 任一条不满足时返回 ok=false，标靶既不写状态也不发射信号（fail-closed，
// 不降级成别的猜测顺序）。
var targetBlockStateTable = sync.OnceValue(func() targetBlockStateMapping {
	var mapping targetBlockStateMapping
	base, ok := registry.BlockStateIDs[targetBlockName]
	if !ok {
		return mapping
	}
	for power := 0; power < targetBlockPowerValues; power++ {
		state := base + uint16(power)
		if name, ok := registry.BlockNameByState(state); !ok || name != targetBlockName {
			return mapping
		}
		mapping.table[power] = state
	}
	if name, ok := registry.BlockNameByState(base + targetBlockPowerValues); ok && name == targetBlockName {
		return mapping
	}
	mapping.base = base
	mapping.ok = true
	return mapping
})

// targetBlockStateMapping 是 targetBlockStateTable 的自校验结果。
type targetBlockStateMapping struct {
	table [targetBlockPowerValues]uint16
	base  uint16
	ok    bool
}

// targetBlockStates 返回自校验通过的 power→状态表。
func targetBlockStates() (targetBlockStateMapping, bool) {
	mapping := targetBlockStateTable()
	return mapping, mapping.ok
}

// targetBlockStateForPower 返回 power 对应的标靶状态 ID；
// power 越界或映射自校验失败时返回 false。
func targetBlockStateForPower(power int) (uint16, bool) {
	if power < 0 || power >= targetBlockPowerValues {
		return 0, false
	}
	mapping, ok := targetBlockStates()
	if !ok {
		return 0, false
	}
	return mapping.table[power], true
}

// targetBlockPowerOfState 是 targetBlockStateForPower 的反解：返回状态 ID
// 对应的 power；不是标靶状态或映射自校验失败时返回 false。
func targetBlockPowerOfState(state uint16) (int, bool) {
	if state == world.AirBlock {
		return 0, false
	}
	mapping, ok := targetBlockStates()
	if !ok || state < mapping.base || state >= mapping.base+targetBlockPowerValues {
		return 0, false
	}
	return int(state - mapping.base), true
}

// targetSignalStrength 返回命中点对应的红石强度（1–15）。
//
// 只有命中面（相对方块中心偏移最大的轴，即检测到碰撞的那一面）以外的两个
// 分量参与计算：命中面中心 → 15，面内偏移线性衰减，面内最远点
// （方块角，0.5*sqrt2）→ 1。此处是按“命中点越接近面中心信号越强”的几何
// 规则实现，未与原版 TargetBlock.getRedstoneStrength 的归一化公式核对。
func targetSignalStrength(hitX, hitY, hitZ float64, pos [3]int) int {
	if !isFiniteFloat(hitX) || !isFiniteFloat(hitY) || !isFiniteFloat(hitZ) {
		return 1
	}
	dx := hitX - (float64(pos[0]) + 0.5)
	dy := hitY - (float64(pos[1]) + 0.5)
	dz := hitZ - (float64(pos[2]) + 0.5)
	ax, ay, az := math.Abs(dx), math.Abs(dy), math.Abs(dz)
	var u, v float64
	switch {
	case ax >= ay && ax >= az:
		u, v = dy, dz
	case ay >= az:
		u, v = dx, dz
	default:
		u, v = dx, dy
	}
	const faceMaxDistance = 0.5 * math.Sqrt2
	distance := math.Sqrt(u*u + v*v)
	if distance >= faceMaxDistance {
		return 1
	}
	power := int(math.Ceil(15 * (1 - distance/faceMaxDistance)))
	switch {
	case power < 1:
		return 1
	case power > 15:
		return 15
	}
	return power
}

// targetBlockHit 是一次待结算的标靶命中：所在维度、方块坐标与命中点世界坐标。
type targetBlockHit struct {
	dim     world.Dimension
	pos     [3]int
	x, y, z float64
}

// projectileTargetHit 返回投射物移动线段 (x0,y0,z0)→(x1,y1,z1) 命中的方块
// 是标靶时，该方块坐标与命中点。
//
// 箭矢碰撞按自身 0.3 格碰撞盒裁剪，中心停在方块面前 targetBlockHitMargin
// 处，因此先把线段沿运动方向延长该距离，再取“第一个命中的碰撞形状”作为
// 命中方块：这样相邻的其它方块不会被误判成标靶，非完整方块（台阶/栅栏等）
// 的遮挡顺序也与碰撞一致。
func projectileTargetHit(w *world.World, x0, y0, z0, x1, y1, z1 float64) (targetBlockHit, bool) {
	hit, ok := projectileFirstBlockHit(w, x0, y0, z0, x1, y1, z1)
	if !ok {
		return targetBlockHit{}, false
	}
	if _, ok := targetBlockPowerOfState(hit.state); !ok {
		return targetBlockHit{}, false
	}
	return targetBlockHit{
		dim: w.Dimension(),
		pos: hit.pos,
		x:   hit.x,
		y:   hit.y,
		z:   hit.z,
	}, true
}

// projectileBlockHit 是投射物线段命中的第一个有碰撞形状的方块。
type projectileBlockHit struct {
	pos     [3]int
	state   uint16
	x, y, z float64
}

func isFiniteFloat(v float64) bool {
	return !math.IsNaN(v) && !math.IsInf(v, 0)
}

func raycastAxisSetup(origin, delta float64, voxel int) (step int, tMax, tDelta float64) {
	if delta > 0 {
		return 1, (float64(voxel+1) - origin) / delta, 1.0 / delta
	}
	if delta < 0 {
		return -1, (float64(voxel) - origin) / delta, -1.0 / delta
	}
	return 0, math.Inf(1), math.Inf(1)
}

// projectileFirstBlockHit 返回投射物移动线段 (x0,y0,z0)→(x1,y1,z1) 命中的
// 第一个有碰撞形状的方块。箭矢碰撞按自身 0.3 格碰撞盒裁剪，中心停在方块
// 面前 0.15 格处，因此先把线段沿运动方向延长该距离，再取“第一个命中的碰撞
// 形状”；非完整方块（台阶/栅栏等）的遮挡顺序与碰撞一致。
func projectileFirstBlockHit(w *world.World, x0, y0, z0, x1, y1, z1 float64) (projectileBlockHit, bool) {
	if w == nil ||
		!isFiniteFloat(x0) || !isFiniteFloat(y0) || !isFiniteFloat(z0) ||
		!isFiniteFloat(x1) || !isFiniteFloat(y1) || !isFiniteFloat(z1) {
		return projectileBlockHit{}, false
	}
	dx, dy, dz := x1-x0, y1-y0, z1-z0
	if !isFiniteFloat(dx) || !isFiniteFloat(dy) || !isFiniteFloat(dz) {
		return projectileBlockHit{}, false
	}
	length := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if !isFiniteFloat(length) || length < 1e-9 {
		return projectileBlockHit{}, false
	}
	if length > maxProjectileRaycastDistance {
		clampScale := maxProjectileRaycastDistance / length
		dx *= clampScale
		dy *= clampScale
		dz *= clampScale
		length = maxProjectileRaycastDistance
	}
	maxComponent := math.Max(math.Abs(dx), math.Max(math.Abs(dy), math.Abs(dz)))
	if !isFiniteFloat(maxComponent) || maxComponent == 0 {
		return projectileBlockHit{}, false
	}
	extension := targetBlockHitMargin*length/maxComponent + 1e-9
	scale := (length + extension) / length
	x1, y1, z1 = x0+dx*scale, y0+dy*scale, z0+dz*scale
	if !isFiniteFloat(x1) || !isFiniteFloat(y1) || !isFiniteFloat(z1) {
		return projectileBlockHit{}, false
	}
	dx, dy, dz = x1-x0, y1-y0, z1-z0
	if !isFiniteFloat(dx) || !isFiniteFloat(dy) || !isFiniteFloat(dz) {
		return projectileBlockHit{}, false
	}

	x := int(math.Floor(x0))
	y := int(math.Floor(y0))
	z := int(math.Floor(z0))
	endX := int(math.Floor(x1))
	endY := int(math.Floor(y1))
	endZ := int(math.Floor(z1))

	stepX, tMaxX, tDeltaX := raycastAxisSetup(x0, dx, x)
	stepY, tMaxY, tDeltaY := raycastAxisSetup(y0, dy, y)
	stepZ, tMaxZ, tDeltaZ := raycastAxisSetup(z0, dz, z)

	var (
		bestT     = math.Inf(1)
		bestPos   [3]int
		bestState uint16
		found     bool
	)
	const inv16 = 1.0 / 16.0
	for steps := 0; steps < maxProjectileRaycastSteps; steps++ {
		if _, ok := world.SectionIndex(y); ok {
			state := w.BlockAtNoLoad(x, y, z)
			if state != world.AirBlock {
				fx, fy, fz := float64(x), float64(y), float64(z)
				for _, shape := range registry.BlockStateShape(state) {
					t, ok := r1704SegmentBoxEntryDelta(
						x0, y0, z0, dx, dy, dz,
						fx+float64(shape.X1)*inv16, fy+float64(shape.Y1)*inv16, fz+float64(shape.Z1)*inv16,
						fx+float64(shape.X2)*inv16, fy+float64(shape.Y2)*inv16, fz+float64(shape.Z2)*inv16,
					)
					if !ok || t >= bestT {
						continue
					}
					bestT, bestPos, bestState, found = t, [3]int{x, y, z}, state, true
				}
			}
		}
		nextT := math.Min(tMaxX, math.Min(tMaxY, tMaxZ))
		if found && bestT < nextT {
			break
		}
		if nextT > 1.0 || (x == endX && y == endY && z == endZ) {
			break
		}
		if tMaxX <= tMaxY && tMaxX <= tMaxZ {
			x += stepX
			tMaxX += tDeltaX
		} else if tMaxY <= tMaxZ {
			y += stepY
			tMaxY += tDeltaY
		} else {
			z += stepZ
			tMaxZ += tDeltaZ
		}
	}
	if !found {
		return projectileBlockHit{}, false
	}
	return projectileBlockHit{
		pos:   bestPos,
		state: bestState,
		x:     x0 + dx*bestT,
		y:     y0 + dy*bestT,
		z:     z0 + dz*bestT,
	}, true
}

// segmentBoxEntry 返回线段进入轴对齐盒的参数 t（0–1）；不相交时返回 false。
func segmentBoxEntry(x0, y0, z0, x1, y1, z1 float64, box world.Box) (float64, bool) {
	return segmentBoxEntryDelta(x0, y0, z0, x1-x0, y1-y0, z1-z0, box)
}

func r1704SegmentBoxEntryDelta(x0, y0, z0, dx, dy, dz, minX, minY, minZ, maxX, maxY, maxZ float64) (float64, bool) {
	tmin, tmax := 0.0, 1.0
	if !clipSlab(dx, x0, minX, maxX, &tmin, &tmax) {
		return 0, false
	}
	if !clipSlab(dy, y0, minY, maxY, &tmin, &tmax) {
		return 0, false
	}
	if !clipSlab(dz, z0, minZ, maxZ, &tmin, &tmax) {
		return 0, false
	}
	return tmin, true
}

func segmentBoxEntryDelta(x0, y0, z0, dx, dy, dz float64, box world.Box) (float64, bool) {
	return r1704SegmentBoxEntryDelta(x0, y0, z0, dx, dy, dz, box.MinX, box.MinY, box.MinZ, box.MaxX, box.MaxY, box.MaxZ)
}

// setTargetPower 把标靶方块状态写为指定 power，并通知周边红石。
// 映射自校验失败（fail-closed）或状态未变化时返回 false。
func (s *Server) setTargetPower(w *world.World, dim world.Dimension, pos [3]int, power int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	state, ok := targetBlockStateForPower(power)
	if !ok {
		return false
	}
	if w.BlockAtNoLoad(pos[0], pos[1], pos[2]) == state {
		return false
	}
	if !w.SetBlock(pos[0], pos[1], pos[2], state) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(state))
	s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
	return true
}

// applyTargetHit 结算一次投射物对标靶的命中：按命中点写入 power，并把复位
// 计划刻刷新为 20 tick（重复命中同时刷新强度与计时）。
func (s *Server) applyTargetHit(hit targetBlockHit) {
	w := s.worldFor(hit.dim)
	if w == nil {
		return
	}
	if _, ok := targetBlockPowerOfState(w.BlockAtNoLoad(hit.pos[0], hit.pos[1], hit.pos[2])); !ok {
		return
	}
	power := targetSignalStrength(hit.x, hit.y, hit.z, hit.pos)
	s.setTargetPower(w, hit.dim, hit.pos, power)
	s.refreshRedstoneTick(hit.dim, hit.pos, targetBlockPowerTicks)
}

// tickTargetBlock 处理标靶复位计划刻：power>0 时把输出清零。
func (s *Server) tickTargetBlock(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if w == nil {
		return
	}
	power, ok := targetBlockPowerOfState(state)
	if !ok || power == 0 {
		return
	}
	s.setTargetPower(w, dim, pos, 0)
}
