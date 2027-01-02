//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"log/slog"
	"math"
	"slices"
	"strings"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// mobDoorAt 查找 (x,z) 列上靠近 fromY 的门，返回门下格坐标与状态。
func (s *Server) mobDoorAt(w *world.World, x, z int, fromY float64) ([3]int, uint16, string, bool) {
	if w == nil || !finiteFloat(fromY) {
		return [3]int{}, 0, "", false
	}
	start := int(math.Floor(fromY)) + 2
	loopLow := start - 4
	if loopLow < world.WorldMinY {
		loopLow = world.WorldMinY
	}
	if start < loopLow {
		return [3]int{}, 0, "", false
	}
	chunk := w.LoadedChunk(x>>4, z>>4)
	if chunk == nil {
		return [3]int{}, 0, "", false
	}
	readLow := loopLow - 1
	if readLow < world.WorldMinY {
		readLow = world.WorldMinY
	}
	var colBuf [6]uint16
	need := start - readLow + 1
	n := chunk.CopyColumn(x&15, readLow, start, z&15, colBuf[:need])
	for y := start; y >= loopLow; y-- {
		idx := y - readLow
		if idx >= n {
			continue
		}
		state := colBuf[idx]
		if state == world.AirBlock || aiStateFlagOf(state)&aiStateFlagDoor == 0 {
			continue
		}
		name, ok := s.blockNameOf(state)
		if !ok || !isDoorState(state) {
			continue
		}
		half, _ := doorHalfOf(name, state)
		if half == 1 {
			y--
			if y < world.WorldMinY {
				return [3]int{}, 0, "", false
			}
			belowIdx := y - readLow
			if belowIdx < 0 || belowIdx >= n {
				return [3]int{}, 0, "", false
			}
			state = colBuf[belowIdx]
			if state == world.AirBlock || aiStateFlagOf(state)&aiStateFlagDoor == 0 {
				return [3]int{}, 0, "", false
			}
		}
		if name, ok = s.blockNameOf(state); !ok || !isDoorState(state) {
			return [3]int{}, 0, "", false
		}
		return [3]int{x, y, z}, state, name, true
	}
	return [3]int{}, 0, "", false
}

// mobDoorOpenTicks 是生物打开门/栅栏门后保持打开的 tick 上限。
// 原版依据（近似）：原版 OpenDoorGoal 在目标结束时把门关回去，gmcs 用
// 固定倒计时近似“通过后关门”，避免生物卡在门口时把门永久敞开。
const mobDoorOpenTicks = 40

// mobDoorCloseDistance 是生物离门多远后关门（格）。
const mobDoorCloseDistance = 1.5

// openDoorForMob 在生物走向门口时打开木门或木栅栏门；返回是否打开了方块。
// gmcs 策略：具备开门能力的生物会打开关闭的木门与木栅栏门，但铁门只能由
// 红石打开；活板门不在开门交互范围内（打开后仍然是竖直碰撞板）。
// 成功打开后记录关门倒计时（见 advanceMobDoorClose）。
// 调用方必须持有 entityMu。
func (s *Server) openDoorForMob(w *world.World, m *mob, x, z int) bool {
	if !mobOpensDoors(m.Kind) {
		return false
	}
	if pos, state, name, ok := s.mobDoorAt(w, x, z, m.Y); ok {
		if isIronDoorName(name) || doorIsOpenState(name, state) {
			return false
		}
		if !s.setDoorOpen(w, m.Dim, pos, state, true) {
			return false
		}
		s.beginMobDoorClose(w, m, pos)
		return true
	}
	pos, ok := s.mobOpenFenceGate(w, m, x, z)
	if ok {
		s.beginMobDoorClose(w, m, pos)
	}
	return ok
}

// beginMobDoorClose 记录生物刚打开的门/栅栏门，开始关门倒计时；之前还挂着
// 另一扇门时先把它关回去（生物不可能同时处于两扇门的通行过程中）。
// 调用方必须持有 entityMu。
func (s *Server) beginMobDoorClose(w *world.World, m *mob, pos [3]int) {
	if m.DoorCloseTicks > 0 && m.DoorClosePos != pos {
		s.closeMobDoor(w, m, m.DoorClosePos)
	}
	m.DoorClosePos = pos
	m.DoorCloseTicks = mobDoorOpenTicks
}

// advanceMobDoorClose 推进生物开门后的关闭策略：生物离开门（超过
// mobDoorCloseDistance）或倒计时归零后把门关回去。每 tick 由 navigateMob
// 调用。
// 调用方必须持有 entityMu。
func (s *Server) advanceMobDoorClose(w *world.World, m *mob) {
	if m.DoorCloseTicks <= 0 {
		return
	}
	m.DoorCloseTicks--
	pos := m.DoorClosePos
	dx, dz := float64(pos[0])+0.5-m.X, float64(pos[2])+0.5-m.Z
	if m.DoorCloseTicks > 0 && dx*dx+dz*dz <= mobDoorCloseDistance*mobDoorCloseDistance {
		return
	}
	s.closeMobDoor(w, m, pos)
	m.DoorCloseTicks = 0
	m.DoorClosePos = [3]int{}
}

// closeMobDoor 把生物打开的方块关回去；只处理木门与栅栏门。
// 调用方必须持有 entityMu。
func (s *Server) closeMobDoor(w *world.World, m *mob, pos [3]int) {
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	f := aiStateFlagOf(state)
	if f&(aiStateFlagDoor|aiStateFlagFenceGate) == 0 {
		return
	}
	if f&aiStateFlagDoor != 0 {
		s.setDoorOpen(w, m.Dim, pos, state, false)
		return
	}
	s.setFenceGateOpen(w, m.Dim, pos, state, false)
}

// mobFenceGateAt 查找 (x,z) 列上脚部附近的栅栏门，返回门坐标、状态与方块名。
// 栅栏门是单格方块（碰撞盒 1.5 格高），因此只检查脚部上下各 1 格。
func (s *Server) mobFenceGateAt(w *world.World, x, z int, fromY float64) ([3]int, uint16, string, bool) {
	if w == nil || !finiteFloat(fromY) {
		return [3]int{}, 0, "", false
	}
	start := int(math.Floor(fromY)) + 1
	low := start - 2
	if low < world.WorldMinY {
		low = world.WorldMinY
	}
	if start < low {
		return [3]int{}, 0, "", false
	}
	chunk := w.LoadedChunk(x>>4, z>>4)
	if chunk == nil {
		return [3]int{}, 0, "", false
	}
	var colBuf [3]uint16
	need := start - low + 1
	n := chunk.CopyColumn(x&15, low, start, z&15, colBuf[:need])
	for y := start; y >= low; y-- {
		idx := y - low
		if idx >= n {
			continue
		}
		state := colBuf[idx]
		if state == world.AirBlock || aiStateFlagOf(state)&aiStateFlagFenceGate == 0 {
			continue
		}
		name, ok := s.blockNameOf(state)
		if !ok {
			continue
		}
		return [3]int{x, y, z}, state, name, true
	}
	return [3]int{}, 0, "", false
}

// fenceGateIsOpenState 报告栅栏门状态是否已打开（open=true，含通电打开）。
// 原版 FenceGateBlock 在 open=true 时碰撞形状为空，生物可以直接穿过。
func fenceGateIsOpenState(name string, state uint16) bool {
	for _, tables := range [2]map[string][2][4]uint16{
		registry.PlacementFenceGatesOpen, registry.PlacementFenceGatesPowered,
	} {
		table, ok := tables[name]
		if !ok {
			continue
		}
		for inWall := 0; inWall < 2; inWall++ {
			for facing := 0; facing < 4; facing++ {
				if table[inWall][facing] == state {
					return true
				}
			}
		}
	}
	return false
}

// mobTrapdoorAt 查找 (x,z) 列上与生物身体重叠的活板门（脚部格往上 height
// 格），返回坐标、状态与方块名。低于脚部的活板门不在此范围（如果生物正
// 站在关闭的上半格活板门上，它已经是地面而不是障碍）。
func (s *Server) mobTrapdoorAt(w *world.World, x, z int, fromY float64, height int) ([3]int, uint16, string, bool) {
	if w == nil || !finiteFloat(fromY) {
		return [3]int{}, 0, "", false
	}
	feet := int(math.Floor(fromY))
	if height <= 0 {
		height = 1
	}
	top := feet + height - 1
	low := feet
	if low < world.WorldMinY {
		low = world.WorldMinY
	}
	if top < low {
		return [3]int{}, 0, "", false
	}
	chunk := w.LoadedChunk(x>>4, z>>4)
	if chunk == nil {
		return [3]int{}, 0, "", false
	}
	need := top - low + 1
	var colBuf [8]uint16
	if need <= len(colBuf) {
		n := chunk.CopyColumn(x&15, low, top, z&15, colBuf[:need])
		for y := top; y >= low; y-- {
			idx := y - low
			if idx >= n {
				continue
			}
			state := colBuf[idx]
			if state == world.AirBlock || aiStateFlagOf(state)&aiStateFlagTrapdoor == 0 {
				continue
			}
			name, ok := s.blockNameOf(state)
			if !ok {
				continue
			}
			return [3]int{x, y, z}, state, name, true
		}
		return [3]int{}, 0, "", false
	}
	for y := top; y >= low; y-- {
		state := w.BlockAtNoLoad(x, y, z)
		if state == world.AirBlock || aiStateFlagOf(state)&aiStateFlagTrapdoor == 0 {
			continue
		}
		name, ok := s.blockNameOf(state)
		if !ok {
			continue
		}
		return [3]int{x, y, z}, state, name, true
	}
	return [3]int{}, 0, "", false
}

// trapdoorIsOpenState 报告活板门状态是否已打开（open=true，含通电打开）。
// 打开的活板门是竖直板（原版 TrapDoorBlock.getShape 贴在一侧、占满整格
// 高度），仍然有碰撞，不能像打开的门那样直接穿过。
func trapdoorIsOpenState(name string, state uint16) bool {
	for _, tables := range []map[string][2][4]uint16{
		registry.PlacementTrapdoorsOpen, registry.PlacementTrapdoorsPowered,
	} {
		table, ok := tables[name]
		if !ok {
			continue
		}
		for half := 0; half < 2; half++ {
			for facing := 0; facing < 4; facing++ {
				if table[half][facing] == state {
					return true
				}
			}
		}
	}
	return false
}

// trapdoorClosedBottom 报告活板门是否关闭且是下半格（板贴在格子底部，
// 厚 3/16 格，生物可以直接迈过去）。关闭的上半格（贴顶）与打开状态都不
// 属于这一类。
func trapdoorClosedBottom(name string, state uint16) bool {
	for _, tables := range []map[string][2][4]uint16{
		registry.PlacementTrapdoors, registry.PlacementTrapdoorsClosedPowered,
	} {
		table, ok := tables[name]
		if !ok {
			continue
		}
		for facing := 0; facing < 4; facing++ {
			if table[0][facing] == state {
				return true
			}
		}
	}
	return false
}

// trapdoorSlabHeight 是活板门板的厚度（原版 3/16 格）。
const trapdoorSlabHeight = 3.0 / 16.0

// mobStepHeight 是生物不用起跳就能迈上的高度（原版 0.6 格台阶高度）。
const mobStepHeight = 0.6

// mobOpenablePassable 报告门/栅栏门状态是否为“已打开、没有碰撞”。
// 只处理门与栅栏门：打开的活板门仍然有碰撞（原版 TrapDoorBlock 的碰撞
// 形状挂在方块顶部半格），因此不能当成可穿过的方块。
func (s *Server) mobOpenablePassable(name string, state uint16) bool {
	if _, ok := registry.PlacementDoors[name]; ok {
		return doorIsOpenState(name, state)
	}
	if _, ok := registry.PlacementFenceGates[name]; ok {
		return fenceGateIsOpenState(name, state)
	}
	return false
}

// mobOpenFenceGate 打开生物路径上的木栅栏门；返回门坐标与是否真的改变了状态。
// gmcs 策略：能开门的生物同时能打开木栅栏门（1.21.11 的栅栏门没有铁质
// 变体，注册表只有木质栅栏门，因此不需要像铁门那样排除）。
// 调用方必须持有 entityMu。
func (s *Server) mobOpenFenceGate(w *world.World, m *mob, x, z int) ([3]int, bool) {
	pos, state, name, ok := s.mobFenceGateAt(w, x, z, m.Y)
	if !ok || fenceGateIsOpenState(name, state) {
		return [3]int{}, false
	}
	if !s.setFenceGateOpen(w, m.Dim, pos, state, true) {
		return [3]int{}, false
	}
	return pos, true
}

// setFenceGateOpen 直接设置栅栏门开合状态（玩家右键走 toggleFenceGate、
// 红石走 refreshFenceGate；生物 AI 的开关门也用它）。返回是否真的改变
// 了状态。
// 调用方必须持有 entityMu。
func (s *Server) setFenceGateOpen(w *world.World, dim world.Dimension, pos [3]int, current uint16, opening bool) bool {
	name, ok := s.blockNameOf(current)
	if !ok {
		return false
	}
	closed, ok := registry.PlacementFenceGates[name]
	if !ok {
		return false
	}
	open, ok := registry.PlacementFenceGatesOpen[name]
	if !ok {
		return false
	}
	from, to := closed, open
	if !opening {
		from, to = open, closed
	}
	next, found := uint16(0), false
	for inWall := 0; inWall < 2 && !found; inWall++ {
		for facing := 0; facing < 4; facing++ {
			if from[inWall][facing] == current {
				next, found = to[inWall][facing], true
				break
			}
		}
	}
	if !found || !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	s.playFenceGateSound(dim, pos, opening)
	return true
}

// mobAmphibious 报告该生物是否会游泳穿过水域：原版 Turtle/Frog 使用
// AmphibiousPathNavigation（水陆通用寻路）。gmcs 的海龟走 aquatic 游动
// 分支（swimMob），因此地表寻路只需要为青蛙启用涉水网格。
func mobAmphibious(kind mobKind) bool {
	return kind == mobFrog
}

// mobPathGrid 在 SurfacePathGrid 基础上把门/栅栏门/活板门列按通行规则处理：
// 能开门的生物可以把关闭的木门与木栅栏门当成可通行列（AI 会在走到门口时
// 打开）；已打开的门对所有生物可通行；关闭的铁门对所有生物不可通行。
// 活板门按上下通行规则处理：关闭的下半格是迈得过去的薄台阶，关闭的上半格
// 与打开状态整格阻挡。
// 两栖生物改用允许涉水的水陆网格，其余地形仍沿用快速地表网格。
func (s *Server) mobPathGrid(w *world.World, m *mob) world.PathGrid {
	base := world.SurfacePathGrid(w)
	if mobAmphibious(m.Kind) {
		base = world.SurfaceSwimPathGrid(w)
	}
	openDoors := mobOpensDoors(m.Kind)
	height := mobBodyHeight(m.Kind)
	feetBlock := int(math.Floor(m.Y))
	return func(x, z int) (int, bool) {
		// 先检查门/栅栏门：门的上半格与 1.5 格高的栅栏门会让列顶变成方块
		// 本身，不能直接用 base。
		if pos, state, name, ok := s.mobDoorAt(w, x, z, m.Y); ok {
			if doorIsOpenState(name, state) || (openDoors && !isIronDoorName(name)) {
				return pos[1], true
			}
			return 0, false
		}
		if pos, state, name, ok := s.mobFenceGateAt(w, x, z, m.Y); ok {
			if fenceGateIsOpenState(name, state) || openDoors {
				return pos[1], true
			}
			return 0, false
		}
		if pos, state, name, ok := s.mobTrapdoorAt(w, x, z, m.Y, height); ok {
			if !trapdoorIsOpenState(name, state) && trapdoorClosedBottom(name, state) {
				top := float64(pos[1]) + trapdoorSlabHeight
				if top <= float64(feetBlock)+mobStepHeight {
					// 板顶不高于一个台阶：脚部就是该格底边（整数网格近似）。
					return pos[1], true
				}
			}
			return 0, false
		}
		feet, walkable := base(x, z)
		if !walkable || !s.mobPathBodyClear(w, x, feet, z, m.Kind, mobAmphibious(m.Kind)) {
			return 0, false
		}
		return feet, true
	}
}

// mobPathOpenableGrid 报告列 (x,z) 是否需要开门才能通过：该生物能打开、
// 且当前处于关闭状态的木门/木栅栏门。与 mobPathGrid 配合，寻路给这类
// 列追加开门代价（world.PathLimits.OpenableCost），让生物优先选择不用
// 开门的绕行。
func (s *Server) mobPathOpenableGrid(w *world.World, m *mob) world.PathOpenable {
	if !mobOpensDoors(m.Kind) {
		return nil
	}
	return func(x, z int) bool {
		if _, state, name, ok := s.mobDoorAt(w, x, z, m.Y); ok {
			return !isIronDoorName(name) && !doorIsOpenState(name, state)
		}
		if _, state, name, ok := s.mobFenceGateAt(w, x, z, m.Y); ok {
			return !fenceGateIsOpenState(name, state)
		}
		return false
	}
}

// mobSupportingState 报告方块状态能否作为寻路的脚部支撑：碰撞形状中存在
// 顶面占满整格（1/16 单位的 16×16）的盒。原版 WalkNodeEvaluator 用方块
// 碰撞形状判断可站立支撑；gmcs 用“顶面满格”近似，因此栅栏/墙/火把这类
// 顶面不足一格的方块不可站立，台阶与半砖仍然可以。
func mobSupportingState(state uint16) bool {
	if state == world.AirBlock || isWaterState(state) || isLavaState(state) {
		return false
	}
	for _, box := range registry.BlockStateShape(state) {
		if box.X1 == 0 && box.Z1 == 0 && box.X2 == 16 && box.Z2 == 16 {
			return true
		}
	}
	return false
}

// mobGround3DGrid 是地面生物的 3D 脚部网格：下方有可站立支撑，脚部到头部
// 逐格为空气（打开的门/栅栏门没有碰撞，视为空气）。
// 用于地表 A* 失败时尝试洞穴/多层地形。
func (s *Server) mobGround3DGrid(w *world.World, kind mobKind) world.Path3DGrid {
	return func(x, y, z int) bool {
		return s.mobGround3DPassable(w, kind, x, y, z)
	}
}

// mobPathBodyPassable 报告寻路身体格中的方块是否可穿过：空气、空碰撞形状
// 方块（高草/花/火把/铁轨/红石等）、已打开的门/栅栏门，以及两栖模式下的水。
func (s *Server) mobPathBodyPassable(state uint16, allowWater bool) bool {
	if s.isAirState(state) {
		return true
	}
	if isWaterState(state) {
		return allowWater
	}
	if isLavaState(state) {
		return false
	}
	if aiStateFlagOf(state)&(aiStateFlagDoor|aiStateFlagFenceGate) != 0 {
		if name, ok := s.blockNameOf(state); ok && s.mobOpenablePassable(name, state) {
			return true
		}
	}
	return len(registry.BlockStateShape(state)) == 0
}

// mobPathBodyClear 检查生物从脚部格开始、按 mobBodyHeight 逐格的身体净空。
func (s *Server) mobPathBodyClear(w *world.World, x, feet, z int, kind mobKind, allowWater bool) bool {
	if w == nil {
		return false
	}
	height := mobBodyHeight(kind)
	for bodyY := feet; bodyY < feet+height; bodyY++ {
		if !s.mobPathBodyPassable(w.BlockAtNoLoad(x, bodyY, z), allowWater) {
			return false
		}
	}
	return true
}

// mobGround3DPassable 是 mobGround3DGrid 节点的无闭包实现，供复用的
// mobPathCheck 调用。
func (s *Server) mobGround3DPassable(w *world.World, kind mobKind, x, y, z int) bool {
	if w == nil {
		return false
	}
	if y <= world.WorldMinY || y >= world.WorldMinY+world.WorldHeight-1 {
		return false
	}
	if !mobSupportingState(w.BlockAtNoLoad(x, y-1, z)) {
		return false
	}
	fy := float64(y)
	allowWater := mobAmphibious(kind)
	openDoors := mobOpensDoors(kind)
	height := mobBodyHeight(kind)
	if pos, state, name, ok := s.mobDoorAt(w, x, z, fy); ok && pos[1] == y {
		if !doorIsOpenState(name, state) && (!openDoors || isIronDoorName(name)) {
			return false
		}
		for bodyY := y + 2; bodyY < y+height; bodyY++ {
			if !s.mobPathBodyPassable(w.BlockAtNoLoad(x, bodyY, z), allowWater) {
				return false
			}
		}
		return true
	}
	if pos, state, name, ok := s.mobFenceGateAt(w, x, z, fy); ok && pos[1] == y {
		if !fenceGateIsOpenState(name, state) && !openDoors {
			return false
		}
		for bodyY := y + 1; bodyY < y+height; bodyY++ {
			if !s.mobPathBodyPassable(w.BlockAtNoLoad(x, bodyY, z), allowWater) {
				return false
			}
		}
		return true
	}
	return s.mobPathBodyClear(w, x, y, z, kind, allowWater)
}

// navigateMob 让生物朝目标位置移动一步：开阔地形直接直线移动（与旧行为
// 一致且无需寻路开销），直线受阻时计算并沿 A* 路径行走（绕障、上跳 1 格、
// 下落 ≤3 格）。有路径时只沿路径走（否则障碍边缘的直线回退会造成振荡）。
// targetY 仅在目标列不可站立（如玩家悬空）时作为到达判定的参考高度。
// 调用方必须持有 entityMu。
func (s *Server) navigateMob(w *world.World, m *mob, targetX, targetY, targetZ, speed float64) bool {
	if w == nil || m == nil || !finiteFloat(targetX) || !finiteFloat(targetY) || !finiteFloat(targetZ) || !finiteFloat(speed) {
		return false
	}
	if m.PathCooldown > 0 {
		m.PathCooldown--
	}
	// 推进上一次次开门后的关门倒计时（离开门或超时把门关回去）。
	s.advanceMobDoorClose(w, m)
	// 1) 沿活动路径前进；目标移动超过 2 格或路径走完/失效时丢弃。
	if len(m.Path) > 0 {
		if math.Abs(m.PathGoalX-targetX) > 2 || math.Abs(m.PathGoalZ-targetZ) > 2 {
			m.clearPath()
			m.PathStep = 0
			m.Path3D = false
		} else if m.Path3D {
			if s.followMobPath3D(w, m, speed) {
				return true
			}
			m.clearPath()
			m.PathStep = 0
			m.Path3D = false
		} else if s.followMobPath(w, m, speed) {
			return true
		} else {
			m.clearPath()
			m.PathStep = 0
		}
	}
	// 2) 无路径：先直线移动（开阔地形最常见，无寻路开销）。
	if s.moveMobToward(w, m, targetX, targetZ, speed) {
		return true
	}
	// 3) 直线受阻：按冷却重算 A* 并沿新路径走一步。
	if m.PathCooldown > 0 {
		return false
	}
	m.PathCooldown = mobPathRefreshTicks
	from := world.PathNode{X: int(math.Floor(m.X)), Y: int(math.Floor(m.Y + 0.5)), Z: int(math.Floor(m.Z))}
	goal := world.PathNode{X: int(math.Floor(targetX)), Y: int(math.Floor(targetY + 0.5)), Z: int(math.Floor(targetZ))}
	if pre := s.tickScratch.activePre; pre != nil && pre.pathComputed && pre.pathFrom == from && pre.pathGoal == goal {
		m.Path = pre.path
		m.Path3D = pre.path3D
		m.PathStep = 0
		pre.path = nil
		pre.pathComputed = false
	} else {
		limits := world.DefaultPathLimits()
		limits.MaxStepUp += mobJumpBoostLevel(m)
		m.Path3D = false
		m.Path = world.FindPathWithCosts(s.mobPathGrid(w, m), s.mobPathOpenableGrid(w, m),
			s.mobPathTerrainCost(w), from, goal, limits)
		m.PathStep = 0
		if len(m.Path) == 0 && (math.Abs(targetY-m.Y) > 1.5 ||
			s.mobInCaveOrCovered(w, from.X, from.Y, from.Z) ||
			s.mobInCaveOrCovered(w, goal.X, goal.Y, goal.Z)) {
			// 地表路径失败且目标有高度差或处于洞穴/室内顶棚下：尝试地面 3D 路径。
			limits3D := world.DefaultPath3DLimits()
			limits3D.MaxNodes = 256
			limits3D.MaxRange = 32
			limits3D.MaxStepUp = 1 + mobJumpBoostLevel(m)
			limits3D.MaxFall = 3
			limits3D.GroundMode = true
			cost3D := s.mobPath3DCostForMode(w, m, mobPathModeGround3D)
			m.Path = s.planMobPath3DWithCosts(m, s.withPathCheck(w, m.Kind, mobPathModeGround3D), cost3D, from, goal, limits3D)
			m.PathStep = 0
			m.Path3D = len(m.Path) > 0
		}
	}
	if len(m.Path) == 0 {
		m.clearPath()
		return false
	}
	m.PathGoalX, m.PathGoalZ = targetX, targetZ
	return s.followMobPath(w, m, speed)
}

// followMobPath 沿 m.Path 前进一步：到达当前节点附近时前进到下一个节点；
// 移动失败（路径与地形不符）或路径走完时返回 false。
// 调用方必须持有 entityMu。
func (s *Server) followMobPath(w *world.World, m *mob, speed float64) bool {
	for m.PathStep < len(m.Path) {
		node := m.Path[m.PathStep]
		centerX, centerZ := float64(node.X)+0.5, float64(node.Z)+0.5
		dx, dz := centerX-m.X, centerZ-m.Z
		if dx*dx+dz*dz <= 0.3*0.3 {
			m.PathStep++
			continue
		}
		return s.moveMobToward(w, m, centerX, centerZ, speed)
	}
	return false
}

// mobGroundY 从 fromY 附近向下寻找可站立地面，避免把下界基岩顶/洞穴
// 上方的方块误当成目标列地面。炽足兽把岩浆表面视为可站立地面。
//
// 空气/水/岩浆先判并携带“上方方块是空气”的结果：常见落地路径只需 2 次
// 列读取，且不再对空气逐格做方块名二分查找（门判定只在非流体候选上做）。
func (s *Server) mobGroundY(w *world.World, m *mob, x, z int, fromY float64) (float64, bool) {
	if w == nil || m == nil || !finiteFloat(fromY) {
		return 0, false
	}
	// 气泡柱内的生物由柱体垂直推动（mobBubbleColumnStep）决定高度：AI 水平
	// 移动（fromY 就是生物当前高度）沿用该高度，避免地面吸附把上浮/下拽中的
	// 生物重新拉回柱底或柱顶而抵消推动。气泡柱方块不阻挡移动，但周围实心
	// 方块仍不能被穿过：本函数其余路径靠地面搜索隐式拒绝穿墙，这里需要显式
	// 碰撞校验；探测类调用（fromY 不是生物当前高度）保持原地面搜索。
	if math.Abs(fromY-m.Y) < 1e-9 {
		if inColumn, _ := bubbleColumnAt(w, m.X, m.Y, m.Z); inColumn {
			if w.Collides(mobBox(float64(x)+0.5, fromY, float64(z)+0.5)) {
				return fromY, false
			}
			return fromY, true
		}
	}
	chunk, ok := w.ChunkAt(world.ChunkPos{X: x >> 4, Z: z >> 4})
	if !ok || chunk == nil {
		return 0, false
	}
	lx, lz := x&15, z&15
	start := int(math.Floor(fromY)) + 1
	if maxY := world.WorldMinY + world.WorldHeight - 2; start > maxY {
		start = maxY
	}
	feetBlock := int(math.Floor(fromY))
	aboveAir := false
	aboveKnown := false
	var colBuf [16]uint16
	winLow, winHigh := start+1, start // 空窗口，首次迭代填充
	var aboveState uint16
	for y := start; y >= world.WorldMinY; y-- {
		if y < winLow {
			winHigh = y
			// 首段取 8 格（含 start+1 供首次 above 查询），后续按 16 格批读。
			span := 16
			if y == start {
				span = 8
				if start+1 <= world.WorldMinY+world.WorldHeight-1 {
					winHigh = start + 1
				}
			}
			winLow = winHigh - span + 1
			if winLow < world.WorldMinY {
				winLow = world.WorldMinY
			}
			chunk.CopyColumn(lx, winLow, winHigh, lz, colBuf[:winHigh-winLow+1])
			if y == start && winHigh == start+1 {
				aboveState = colBuf[start+1-winLow]
			}
		}
		state := colBuf[y-winLow]
		water, lava := isWaterState(state), isLavaState(state)
		if state == world.AirBlock || water || lava {
			if m.Kind == mobStrider && lava {
				return float64(y) + 1, true
			}
			if water && mobAmphibious(m.Kind) && s.isAirState(aboveState) {
				// 两栖生物贴水面移动：最上层水方块的上一格当作站立面（近似原版
				// 贴水面游泳；gmcs 的脚部高度只有整数）。必须与
				// world.SurfaceSwimPathGrid 的水面判定一致，否则寻路会把生物
				// 引到深水上方、而地面判定落在湖底，使其无法再爬上岸。
				return float64(y) + 1, true
			}
			aboveState = state
			aboveAir, aboveKnown = state == world.AirBlock, true
			continue
		}
		// 非空气/水/岩浆的方块才可能是门/栅栏门/活板门：先查状态位图，避免对普通方块做二分查表。
		if f := aiStateFlagOf(state); f&aiStateFlagOpenableMask != 0 {
			if name, ok := s.blockNameOf(state); ok {
				if f&(aiStateFlagDoor|aiStateFlagFenceGate) != 0 {
					if s.mobOpenablePassable(name, state) {
						// 打开的门/栅栏门没有碰撞：按“可穿过”处理（等价于其上方为空气）。
						// 旧实现把 aboveAir 置为 false，门正下方就是地面时整列都会
						// 找不到可站立面，生物因此无法穿过已打开的门。
						aboveState = state
						aboveAir, aboveKnown = true, true
						continue
					}
					if y >= feetBlock {
						// 关闭的门（含铁门）/栅栏门碰撞形状满格：脚部及以上穿不过去，
						// 也不能把门顶当成一格台阶踩上去。
						return 0, false
					}
				}
				if f&aiStateFlagTrapdoor != 0 {
					// 活板门按上下通行规则（原版 TrapDoorBlock.getShape 近似）：
					//   - 打开：竖直薄板占满整格高度，脚部及以上完全阻挡；
					//   - 关闭的下半格：厚 3/16 的底板，板顶不高于一个台阶时直接
					//     踩上去（站立面 = 板顶）；高过台阶时仍是身体高度的障碍；
					//   - 关闭的上半格（贴顶薄板）：头顶净空不足，交给下面的实心
					//     方块逻辑（可以站在板上，不能从板下钻过去）。
					switch {
					case trapdoorIsOpenState(name, state):
						if y >= feetBlock {
							return 0, false
						}
					case trapdoorClosedBottom(name, state):
						top := float64(y) + trapdoorSlabHeight
						if top <= float64(feetBlock)+mobStepHeight {
							return top, true
						}
						if y >= feetBlock {
							return 0, false
						}
					default:
						// 关闭的上半格：板贴在格子顶部，身体高度的净空不足，脚部
						// 及以上直接阻挡；低于脚部时不在此处理（上方逻辑会把
						// 板顶当成可站立面）。
						if y >= feetBlock {
							return 0, false
						}
					}
				}
			}
		}
		if !aboveKnown {
			aboveAir = y+1 <= world.WorldMinY+world.WorldHeight-1 && s.isAirState(aboveState)
		}
		if aboveAir {
			return float64(y + 1), true
		}
		aboveState = state
		aboveAir, aboveKnown = s.isAirState(state), true
	}
	return 0, false
}

// tryMoveMob 尝试把生物移动到指定位置：校验边界、水面与地面高度差
// （允许上跳 1 格、下落最多 3 格），成功时更新位置。
// 调用方必须持有 entityMu。
func (s *Server) tryMoveMob(w *world.World, m *mob, newX, newZ float64) bool {
	if w == nil || m == nil || !finiteFloat(newX) || !finiteFloat(newZ) {
		return false
	}
	if !s.insideBorder(newX, newZ) {
		return false
	}
	blockX, blockZ := int(math.Floor(newX)), int(math.Floor(newZ))
	s.openDoorForMob(w, m, blockX, blockZ)
	groundY, ok := s.mobGroundY(w, m, blockX, blockZ, m.Y)
	if !ok {
		return false
	}
	delta := groundY - m.Y
	// 跳跃提升每级额外允许约 0.5 格上跳；原版还提高跳跃初速度，
	// gmcs 的离散网格用高度放宽近似。
	maxStep := 1.1 + 0.5*float64(mobJumpBoostLevel(m))
	if delta > maxStep || delta < -mobMaxFall {
		return false
	}
	if delta < -0.5 {
		// 耕地高度为 15/16，groundY=fy+0.9375 时脚下方块坐标就是 fy，
		// 满方块 groundY=fy+1.0 时 floor(groundY-1e-6) 同样精确落回 fy。
		supportY := int(math.Floor(groundY - 1e-6))
		surface := w.BlockAtNoLoad(blockX, supportY, blockZ)
		surfaceTop := float64(supportY)
		for _, box := range registry.BlockStateShape(surface) {
			if top := float64(supportY) + float64(box.Y2)/16; top > surfaceTop {
				surfaceTop = top
			}
		}
		s.tryTrampleFarmlandForMob(m, w, surface, surfaceTop, newX, newZ, m.Y-surfaceTop)
	}
	m.X, m.Y, m.Z = newX, groundY, newZ
	return true
}

// mobSideStepOffsets 是被挡住时的侧移方向（单位：格）。前 4 个轴对齐方向
// 优先，后 4 个对角方向用于“两侧都被挡住、只有斜前方开放”的角落。
// 原版生物靠 PathNavigation 每 tick 重新计算绕行路径；gmcs 的移动是离散
// 网格加高度判定，用侧移近似“绕开障碍”（非原版机制）。
var mobSideStepOffsets = [8][2]float64{
	{mobSideStep, 0}, {-mobSideStep, 0}, {0, mobSideStep}, {0, -mobSideStep},
	{mobSideStep, mobSideStep}, {mobSideStep, -mobSideStep},
	{-mobSideStep, mobSideStep}, {-mobSideStep, -mobSideStep},
}

// trySideStep 让被挡住的生物随机侧移一步（简单避障，无寻路）。侧移成功后
// 丢弃旧路径并清空寻路冷却：原路径的下一节点是相对被挡住的位置算出来的，
// 继续沿它走会把生物又拉回障碍，清空后下一次 navigateMob 从新位置重算。
// 调用方必须持有 entityMu。
func (s *Server) trySideStep(w *world.World, m *mob) bool {
	start := int(s.nextRandom() % uint64(len(mobSideStepOffsets)))
	for i := 0; i < len(mobSideStepOffsets); i++ {
		offset := mobSideStepOffsets[(start+i)%len(mobSideStepOffsets)]
		if !s.tryMoveMob(w, m, m.X+offset[0], m.Z+offset[1]) {
			continue
		}
		m.Yaw = float32(math.Atan2(-offset[0], offset[1]) * 180 / math.Pi)
		m.clearPath()
		m.PathStep = 0
		m.Path3D = false
		m.PathCooldown = 0
		return true
	}
	return false
}

// mobPanicSpeed 是受击逃跑时的速度倍率（原版 PanicGoal 的速度修正 1.25）。
const mobPanicSpeed = 1.25

// mobPanicTicks 是受击后逃跑的持续时间（原版 PanicGoal 判定
// tickCount - lastHurtByMobTimestamp < 100）。
const mobPanicTicks = 100

// fleeMob 让受击的被动生物远离威胁位置（原版 PanicGoal）。
// 威胁位置与自身重合时随机选一个方向。
// 调用方必须持有 entityMu。
func (s *Server) fleeMob(w *world.World, m *mob, speed float64) bool {
	dx, dz := m.X-m.PanicX, m.Z-m.PanicZ
	distSq := dx*dx + dz*dz
	if distSq < 0.5*0.5 {
		angle := float64(s.nextRandom()%6283185) / 1000000
		dx, dz = math.Cos(angle), math.Sin(angle)
	} else {
		distance := math.Sqrt(distSq)
		dx, dz = dx/distance, dz/distance
	}
	return s.navigateMob(w, m, m.X+dx*8, m.Y, m.Z+dz*8, speed)
}

// followMobPath3D 沿三维路径前进：到达当前节点附近后推进，移动前再次
// 检查水体，路径与地形不符时清空并返回 false。调用方必须持有 entityMu。
func (s *Server) followMobPath3D(w *world.World, m *mob, speed float64) bool {
	for m.PathStep < len(m.Path) {
		node := m.Path[m.PathStep]
		centerX, centerY, centerZ := float64(node.X)+0.5, float64(node.Y), float64(node.Z)+0.5
		dx, dy, dz := centerX-m.X, centerY-m.Y, centerZ-m.Z
		distSq := dx*dx + dy*dy + dz*dz
		if distSq <= 0.3*0.3 {
			m.PathStep++
			continue
		}
		distance := math.Sqrt(distSq)
		step := min(speed, distance)
		nx, ny, nz := m.X+dx/distance*step, m.Y+dy/distance*step, m.Z+dz/distance*step
		stats := mobKinds[m.Kind]
		switch {
		case stats.aquatic:
			if !s.waterBodyAt(w, nx, ny, nz) {
				m.clearPath()
				m.PathStep = 0
				m.Path3D = false
				return false
			}
			m.X, m.Y, m.Z = nx, ny, nz
		case stats.flying:
			if !s.isAirState(w.BlockAtNoLoad(int(math.Floor(nx)), int(math.Floor(ny)), int(math.Floor(nz)))) {
				m.clearPath()
				m.PathStep = 0
				m.Path3D = false
				return false
			}
			m.X, m.Y, m.Z = nx, ny, nz
		default:
			if !s.tryMoveMob(w, m, centerX, centerZ) {
				m.clearPath()
				m.PathStep = 0
				m.Path3D = false
				return false
			}
			if math.Abs(m.Y-centerY) > 1.1 {
				m.clearPath()
				m.PathStep = 0
				m.Path3D = false
				return false
			}
		}
		m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
		return true
	}
	return false
}

// swimMob 让水生生物在水体内游动：每 2–6 秒选一个新的三维目标点
// （限制在同一水体：海平面以下、海底以上），每 tick 朝目标点前进一小步。
// 目标点离开水体或到达时重新选择。调用方必须持有 entityMu。
func (s *Server) swimMob(w *world.World, m *mob, speed float64) bool {
	if m.Path3D && len(m.Path) > 0 {
		if s.followMobPath3D(w, m, speed) {
			m.SwimTicks--
			return true
		}
		m.clearPath()
		m.PathStep = 0
		m.Path3D = false
	}
	if m.SwimTicks <= 0 || !s.waterBodyAt(w, m.WanderX, m.WanderY, m.WanderZ) {
		m.SwimTicks = 40 + int(s.nextRandom()%80)
		angle := float64(s.nextRandom()%6283185) / 1000000
		distance := 2 + float64(s.nextRandom()%400)/100
		m.WanderX = m.X + math.Cos(angle)*distance
		m.WanderZ = m.Z + math.Sin(angle)*distance
		m.WanderY = m.Y + float64(s.nextRandom()%300)/100 - 1.5
		// 目标高度夹到水体范围内（原版水生生物不会游出水面或钻进海底）。
		if column, ok := w.ColumnAtLoaded(int(math.Floor(m.WanderX)), int(math.Floor(m.WanderZ))); ok {
			if !column.HasTop {
				return false
			}
			if top := float64(column.TopY) - 1; m.WanderY > top {
				m.WanderY = top
			}
			if bottom := float64(column.SolidY) + 1; m.WanderY < bottom {
				m.WanderY = bottom
			}
		}
		// 新目标：尝试三维水体寻路，绕开海底/岸线；失败时回退到直线游动。
		if s.waterBodyAt(w, m.WanderX, m.WanderY, m.WanderZ) {
			grid := s.withPathCheck(w, m.Kind, mobPathModeWater)
			from := world.PathNode{X: int(math.Floor(m.X)), Y: int(math.Floor(m.Y)), Z: int(math.Floor(m.Z))}
			goal := world.PathNode{X: int(math.Floor(m.WanderX)), Y: int(math.Floor(m.WanderY)), Z: int(math.Floor(m.WanderZ))}
			limits := world.DefaultPath3DLimits()
			limits.MaxNodes = 256
			limits.MaxRange = 16
			if path := s.planMobPath3DWithCosts(m, grid, s.mobPath3DCostForMode(w, m, mobPathModeWater), from, goal, limits); len(path) > 0 {
				m.Path = path
				m.PathStep = 0
				m.Path3D = true
			}
		}
	}
	m.SwimTicks--
	dx, dy, dz := m.WanderX-m.X, m.WanderY-m.Y, m.WanderZ-m.Z
	distSq := dx*dx + dy*dy + dz*dz
	if distSq < 0.1*0.1 {
		m.SwimTicks = 0
		return false
	}
	distance := math.Sqrt(distSq)
	step := min(speed, distance)
	nx := m.X + dx/distance*step
	ny := m.Y + dy/distance*step
	nz := m.Z + dz/distance*step
	if !s.waterBodyAt(w, nx, ny, nz) {
		m.SwimTicks = 0
		return false
	}
	m.X, m.Y, m.Z = nx, ny, nz
	m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
	return true
}

// waterBodyAt 报告 (x, y, z) 是否在水体内：脚部与身体中部两处都是水。
func (s *Server) waterBodyAt(w *world.World, x, y, z float64) bool {
	if w == nil {
		return false
	}
	bx, bz := int(math.Floor(x)), int(math.Floor(z))
	chunk := w.LoadedChunk(bx>>4, bz>>4)
	if chunk == nil {
		return false
	}
	y1, y2 := int(math.Floor(y)), int(math.Floor(y+0.5))
	var col [2]uint16
	if y1 == y2 {
		return chunk.CopyColumn(bx&15, y1, y1, bz&15, col[:1]) == 1 && isWaterState(col[0])
	}
	return chunk.CopyColumn(bx&15, y1, y2, bz&15, col[:]) == 2 && isWaterState(col[0]) && isWaterState(col[1])
}

// mobOnStandableGround 报告生物是否站在可站立的地面上且身体不在水中。
// 山羊冲撞需要地面支撑：脚下方块必须是实心非流体方块，且脚部与头部
// 所在方块都不是水（浅水池也算水中）。
func mobOnStandableGround(w *world.World, m *mob) bool {
	if w == nil {
		return false
	}
	x, z := int(math.Floor(m.X)), int(math.Floor(m.Z))
	chunk := w.LoadedChunk(x>>4, z>>4)
	if chunk == nil {
		return false
	}
	y := int(math.Floor(m.Y))
	var col [3]uint16
	if chunk.CopyColumn(x&15, y-1, y+1, z&15, col[:]) < 3 {
		return false
	}
	below := col[0]
	if below == world.AirBlock || isWaterState(below) || isLavaState(below) {
		return false
	}
	return !isWaterState(col[1]) && !isWaterState(col[2])
}

// attackPathClear 粗略检查两点（眼睛高度）之间是否被方块挡住：
// 采样 35% 与 70% 处的方块，空气与水视为可穿过。
// 用于避免隔墙攻击（生物打玩家与玩家打生物共用）。
func attackPathClear(w *world.World, fromX, fromY, fromZ, toX, toY, toZ float64) bool {
	for _, t := range [2]float64{0.35, 0.7} {
		x := int(math.Floor(fromX + (toX-fromX)*t))
		y := int(math.Floor(fromY + (toY-fromY)*t))
		z := int(math.Floor(fromZ + (toZ-fromZ)*t))
		state := w.BlockAtNoLoad(x, y, z)
		if state != world.AirBlock && !isWaterState(state) {
			return false
		}
	}
	return true
}

// knockbackMob 把生物沿远离攻击者的方向推开指定距离（基础 0.4 格，
// 击退附魔每级 +0.5 格）。调用方必须持有 entityMu；
// 返回位置同步包（无法移动时为 nil）。
func (s *Server) knockbackMob(m *mob, fromX, fromZ, distance float64) []byte {
	if s == nil || m == nil || !finiteFloat(fromX) || !finiteFloat(fromZ) || !finiteFloat(distance) {
		return nil
	}
	// 原版 LivingEntity.knockback：strength *= 1 - knockback_resistance，
	// 衰减到 0 时完全不移动（铁傀儡/监守者免疫普通击退）。
	if resistance := mobKinds[m.Kind].knockbackResistance; resistance > 0 {
		distance *= 1 - resistance
	}
	if distance <= 0 {
		return nil
	}
	dx, dz := m.X-fromX, m.Z-fromZ
	lenSq := dx*dx + dz*dz
	if lenSq < 1e-12 {
		return nil
	}
	length := math.Sqrt(lenSq)
	newX := m.X + dx/length*distance
	newZ := m.Z + dz/length*distance
	if !s.insideBorder(newX, newZ) {
		return nil
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		return nil
	}
	blockX, blockZ := int(math.Floor(newX)), int(math.Floor(newZ))
	groundY, ok := s.mobGroundY(w, m, blockX, blockZ, m.Y)
	if !ok || math.Abs(groundY-m.Y) > 1.1 {
		return nil
	}
	m.X, m.Y, m.Z = newX, groundY, newZ
	return protocol.EncodeEntityPositionSync(m.ID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch, true)
}

// playerLooksAtMob 报告玩家视线（yaw/pitch）是否对准生物：用于末影人的
// “被注视”判定（近似原版：视线夹角小于约 8°，距离 ≤ 24 格，视线无遮挡）。
func playerLooksAtMob(player *session, m *mob) bool {
	if player == nil || m == nil || player.server == nil {
		return false
	}
	px, py, pz, yaw, pitch := player.playerPosition()
	dx := m.X - px
	dy := (m.Y + mobEyeHeight) - (py + player.eyeHeight())
	dz := m.Z - pz
	distSq := dx*dx + dy*dy + dz*dz
	if distSq < 1e-6 || distSq > 24*24 {
		return false
	}
	distance := math.Sqrt(distSq)
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	lookX := -math.Sin(yawRad) * math.Cos(pitchRad)
	lookY := -math.Sin(pitchRad)
	lookZ := math.Cos(yawRad) * math.Cos(pitchRad)
	dot := (dx*lookX + dy*lookY + dz*lookZ) / distance
	if dot < 0.99 {
		return false
	}
	return attackPathClear(player.server.worldFor(player.dimensionID()),
		px, py+mobEyeHeight, pz, m.X, m.Y+mobEyeHeight, m.Z)
}

// trySpawnMob 在随机玩家附近尝试生成一只生物（不限类别）。
// 正式 tick 走 tickMobSpawning 的类别独立计时；本函数保留给手工驱动与测试。
func (s *Server) trySpawnMob(players []*session) {
	s.trySpawnMobCategory(players, mobCategoryCount)
}

// trySpawnMobCategory 在随机玩家附近尝试生成一只属于 category 的生物；
// category == mobCategoryCount 表示不限类别。
//
// 与原版一致：敌对生物只在夜晚生成（下界与末地不区分昼夜），被动生物在
// 白天生成且需要草方块；末地只生成末影人。类别上限、per-chunk 密度、模拟
// 距离与结构专属刷怪分别见 spawn_quota.go 与 structure_spawns.go。
func (s *Server) trySpawnMobCategory(players []*session, category mobCategoryClass) {
	if !s.mobsEnabled || !s.config.SpawnMonsters || !s.rules.doMobSpawning.Load() || s.config.MaxMobs <= 0 || len(players) == 0 {
		return
	}
	if (s.peaceful() || !s.rules.spawnMonstersEnabled()) && category == mobCategoryMonster {
		return
	}
	player := players[s.nextRandom()%uint64(len(players))]
	if player == nil {
		return
	}
	dim := player.dimensionID()
	counts := s.countMobsForSpawn(dim)
	if counts.total >= s.config.MaxMobs {
		return
	}
	px, py, pz, _, _ := player.playerPosition()
	angle := float64(s.nextRandom()%6283185) / 1000000
	// 与原版一致：距玩家 24 格外生成。
	distance := 24 + float64(s.nextRandom()%1200)/100
	blockX := int(math.Floor(px + math.Cos(angle)*distance))
	blockZ := int(math.Floor(pz + math.Sin(angle)*distance))
	if !s.insideBorder(float64(blockX)+0.5, float64(blockZ)+0.5) {
		return
	}
	// 模拟距离过滤：原版只为玩家模拟距离内的区块挑选生成位置，且要求离
	// 玩家超过 24 格（见 spawn_quota.go 的 withinMobSpawnDistance）。
	if !s.withinMobSpawnDistance(dim, float64(blockX)+0.5, float64(blockZ)+0.5, players) {
		return
	}

	w := s.worldFor(dim)
	if w == nil {
		return
	}
	// 结构专属刷怪：结构内的生成列表替换同类别群系列表（见 structure_spawns.go），
	// 所以命中结构时不再走水域/群系/洞穴分支。区块坐标为方块坐标算术右移 4 位
	// （负数同样向下取整），与结构识别缓存一致。
	if site, siteOK := s.structureSpawnSiteAt(dim, blockX>>4, blockZ>>4); siteOK && site.allowsCategory(category) {
		s.spawnStructureMobForCategory(dim, w, site, category, blockX, int(math.Floor(py)), blockZ, counts, players)
		return
	}
	column, ok := w.ColumnAtLoaded(blockX, blockZ)
	if !ok || !column.HasTop {
		return
	}
	// 水域（海洋/河流/湖泊）：生成水生生物（原版鱼群与鱿鱼只在水下生成），
	// 白天与夜晚都可以。只取水面以下 2 格起、海平面以下的位置。
	if dim != world.DimensionEnd && dim != world.DimensionNether && isWaterState(column.TopState) {
		// 水域列只生成水生生物与溺尸；被动/飞行类别的尝试交给陆地与洞穴路径。
		if category == mobCategoryCreature || category == mobCategoryFlying {
			return
		}
		// 原版溺尸在水下生成；不能把所有水面生成都交给鱼类。
		if !s.peaceful() && s.nextRandom()%3 == 0 &&
			(category == mobCategoryCount || category == mobCategoryMonster) {
			if _, ok := s.mobTypeIDs[mobDrowned]; ok && s.naturalSpawnAllowed(dim, mobDrowned, counts, players) {
				y := column.TopY - 1
				if y >= world.WorldMinY && s.spawnLightAllowed(w, dim, blockX, y, blockZ, false) {
					s.spawnNaturalMob(dim, mobDrowned, float64(blockX)+0.5, float64(y), float64(blockZ)+0.5)
					return
				}
			}
		}
		// 水生生物使用独立配额（原版 water 类生物上限远低于敌对/被动生物），
		// 避免鱼群占满总上限导致陆地夜间不刷怪。
		if counts.buckets[mobCategoryWater] >= mobCategoryCap(s.config.MaxMobs, mobCategoryWater) {
			return
		}
		aquaticBiome, aquaticBiomeKnown := "", false
		if dim == world.DimensionOverworld {
			if biomeID, biomeOK := w.BiomeAt(blockX, blockZ); biomeOK {
				aquaticBiome, aquaticBiomeKnown = registry.StaticEntryName("minecraft:worldgen/biome", int32(biomeID))
			}
		}
		aquatic, aquaticOK := s.pickAquaticKindForBiome(aquaticBiome, aquaticBiomeKnown)
		if !aquaticOK || column.SolidY+2 >= column.TopY {
			return // 水太浅，放不下一条鱼
		}
		if !s.naturalSpawnAllowed(dim, aquatic, counts, players) {
			return
		}
		y := float64(column.SolidY + 2)
		if limit := float64(column.TopY) - 1; y > limit {
			y = limit
		}
		s.spawnNaturalMob(dim, aquatic, float64(blockX)+0.5, y, float64(blockZ)+0.5)
		return
	}
	if dim != world.DimensionNether {
		if !column.HasSolid {
			return
		}
		if isLavaState(column.TopState) || column.TopState == world.MagmaBlock {
			return
		}
	}
	biomeName, biomeKnown := "", false
	if dim == world.DimensionOverworld {
		if biomeID, biomeOK := w.BiomeAt(blockX, blockZ); biomeOK {
			biomeName, biomeKnown = registry.StaticEntryName("minecraft:worldgen/biome", int32(biomeID))
		}
	}
	hostileBlockedByBiome := biomeKnown && biomeBlocksHostileSpawns(biomeName)
	// 原版洞穴刷怪：主世界敌对生物不依赖地表光照，白天也会在洞穴内生成。
	// 这里以一半概率优先尝试同一列下方的洞穴空间，失败后再走地表路径。
	if dim == world.DimensionOverworld && !s.peaceful() && !hostileBlockedByBiome &&
		(category == mobCategoryCount || category == mobCategoryMonster) && s.nextRandom()%2 == 0 {
		if caveKind, caveKindOK := s.pickCaveHostileKind(); caveKindOK &&
			caveKind != mobParched &&
			s.naturalSpawnAllowed(dim, caveKind, counts, players) {
			if caveY, caveOK := s.caveSpawnFloor(w, blockX, blockZ); caveOK &&
				s.spawnLightAllowed(w, dim, blockX, caveY, blockZ, false) {
				s.spawnNaturalMob(dim, caveKind, float64(blockX)+0.5, float64(caveY), float64(blockZ)+0.5)
				return
			}
		}
	}
	var kind mobKind
	ok = false
	if dim == world.DimensionEnd {
		// 末地只生成末影人（近似原版）；和平难度不生成敌对生物。
		if s.peaceful() {
			return
		}
		if _, exists := s.mobTypeIDs[mobEnderman]; exists {
			kind, ok = mobEnderman, true
		}
	} else {
		hostile := !s.peaceful() && (dim == world.DimensionNether || (category != mobCategoryCreature && s.isNight()))
		if hostile && dim == world.DimensionNether {
			if biomeID, biomeOK := w.BiomeAt(blockX, blockZ); biomeOK {
				if biome, nameOK := registry.StaticEntryName("minecraft:worldgen/biome", int32(biomeID)); nameOK {
					kind, ok = s.pickNetherBiomeSpawnKind(biome)
				}
			}
		}
		if hostile && dim == world.DimensionOverworld {
			if biomeKnown && !hostileBlockedByBiome {
				kind, ok = s.pickBiomeHostileKind(biomeName)
			}
		}
		if !hostile && dim == world.DimensionOverworld {
			if biomeKnown {
				kind, ok = s.pickBiomePassiveKind(biomeName)
			}
		}
		// 黑名单群系（如 mushroom_fields 的 hostile 候选为空）禁止回退到通用池。
		blocked := hostile && dim == world.DimensionOverworld && hostileBlockedByBiome
		if !ok && !blocked {
			kind, ok = s.pickSpawnKind(dim, hostile)
		}
	}
	if !ok {
		return
	}
	// 类别独立计时：本次尝试只允许本配额桶的生物，随后应用类别上限
	// （配额桶上限 + 原版每类 mobcap 近似，见 naturalSpawnAllowed）。
	if category != mobCategoryCount && mobCategoryOf(kind) != category {
		return
	}
	if !s.naturalSpawnAllowed(dim, kind, counts, players) {
		return
	}
	// CREATURE 类别仅在适合的地表生成；中立动物也属于该类别。
	if mobVanillaCategoryOf(kind) == vanillaMobCreature && dim != world.DimensionNether {
		allowed := false
		switch column.TopState {
		case world.GrassBlock, world.RedSandBlock, world.SandBlock, world.SnowBlock:
			allowed = true
		}
		if !allowed {
			if name, nameOK := s.blockNameOf(column.TopState); nameOK {
				switch name {
				case "minecraft:mycelium", "minecraft:podzol", "minecraft:coarse_dirt":
					allowed = true
				}
			}
		}
		if !allowed {
			return
		}
	}
	spawnY := column.SolidY + 1
	if dim == world.DimensionNether {
		probe := &mob{Kind: kind, Dim: dim, X: float64(blockX) + 0.5, Y: py + 16, Z: float64(blockZ) + 0.5}
		ground, groundOK := s.mobGroundY(w, probe, blockX, blockZ, py+16)
		if !groundOK {
			return
		}
		spawnY = int(ground)
	}
	if !s.spawnLightAllowed(w, dim, blockX, spawnY, blockZ,
		mobVanillaCategoryOf(kind) != vanillaMobMonster) {
		return
	}
	if kind == mobParched && !s.parchedCanSpawnAt(w, blockX, spawnY, blockZ) {
		return
	}
	// 最后再过一层 per-chunk 密度上限（spawnNaturalMob 内，见 spawn_quota.go）。
	s.spawnNaturalMob(dim, kind, float64(blockX)+0.5, float64(spawnY), float64(blockZ)+0.5)
}

// caveSpawnFloor 在同一区块列中寻找可站立的洞穴地板：
// 地板非空气/非流体，脚部与头部两格为空气。用蓄水池抽样均匀选择，
// 避免为每个候选分配切片；只扫描已加载列。
func (s *Server) caveSpawnFloor(w *world.World, x, z int) (int, bool) {
	column, ok := w.ColumnAtLoaded(x, z)
	if !ok || !column.HasSolid {
		return 0, false
	}
	minY := world.WorldMinY + 1
	maxY := column.SolidY - 1
	if maxY < minY {
		return 0, false
	}
	chunk := w.LoadedChunk(x>>4, z>>4)
	if chunk == nil {
		return 0, false
	}
	chosen, count := 0, 0
	var buf [66]uint16
	for winHi := maxY; winHi >= minY; winHi -= 64 {
		winLo := winHi - 63
		if winLo < minY {
			winLo = minY
		}
		readLo := winLo - 1
		readHi := winHi + 1
		need := readHi - readLo + 1
		n := chunk.CopyColumn(x&15, readLo, readHi, z&15, buf[:need])
		if n < need {
			continue
		}
		for y := winHi; y >= winLo; y-- {
			idx := y - readLo
			floor := buf[idx-1]
			if floor == world.AirBlock || isWaterState(floor) || isLavaState(floor) {
				continue
			}
			if buf[idx] != world.AirBlock || buf[idx+1] != world.AirBlock {
				continue
			}
			count++
			if s.nextRandom()%uint64(count) == 0 {
				chosen = y
			}
		}
	}
	return chosen, count > 0
}

// spawnLightAllowed 应用原版刷怪的光照门槛。
//
// 敌对生物对照 Monster.isDarkEnoughToSpawn：
//   - 天空光 > random.nextInt(32) 时拒绝；
//   - 方块光 > dimension_type.monster_spawn_block_light_limit 时拒绝；
//   - max(blockLight, skyLight-skyDarken) 必须 ≤
//     dimension_type.monster_spawn_light_level.sample(random)。
//
// 雷暴时原版把 skyDarken 固定为 10（Level.getMaxLocalRawBrightness(pos,10)）。
// 被动生物使用 getRawBrightness(pos,0) ≥ 9，避免夜晚天光被错误扣减。
// 区块未加载/光照未就绪时保守返回 false。
func (s *Server) spawnLightAllowed(w *world.World, dim world.Dimension, x, y, z int, passive bool) bool {
	if w == nil || !w.ChunkLoaded(x, z) {
		return false
	}
	if passive {
		raw, ok := rawBrightness(w, x, y, z, 0)
		return ok && raw >= 9
	}
	settings := dim.DimensionSettings()
	skyLight := int(w.LightAt(x, y, z, true))
	if skyLight > s.nextInt(32) {
		return false
	}
	blockLight := int(w.LightAt(x, y, z, false))
	if limit := settings.MonsterSpawnBlockLightLimit; limit < 15 && blockLight > limit {
		return false
	}
	skyDarken := s.skyDarken()
	if s.isThundering() {
		skyDarken = 10
	}
	raw, ok := rawBrightness(w, x, y, z, skyDarken)
	if !ok {
		return false
	}
	return raw <= settings.SampleMonsterSpawnLight(s.nextInt)
}

// biomePassiveMobs 是按群系细分的被动生物候选；未列出的群系使用
// 通用候选。权重优先使用 mobKinds.spawnWeight，权重 0 的生物在该群系
// 视为 1，避免“群系特有但从未生成”。
var biomePassiveMobs = map[string][]mobKind{
	"minecraft:mushroom_fields":         {mobMooshroom},
	"minecraft:badlands":                {mobArmadillo, mobRabbit},
	"minecraft:desert":                  {mobCamel, mobRabbit},
	"minecraft:eroded_badlands":         {mobArmadillo, mobRabbit},
	"minecraft:wooded_badlands":         {mobArmadillo, mobRabbit, mobWolf},
	"minecraft:jungle":                  {mobParrot, mobOcelot, mobChicken, mobPanda},
	"minecraft:bamboo_jungle":           {mobPanda, mobParrot, mobOcelot, mobChicken},
	"minecraft:sparse_jungle":           {mobParrot, mobOcelot, mobChicken},
	"minecraft:taiga":                   {mobWolf, mobFox, mobRabbit, mobSheep},
	"minecraft:old_growth_pine_taiga":   {mobWolf, mobFox, mobRabbit, mobSheep},
	"minecraft:old_growth_spruce_taiga": {mobWolf, mobFox, mobRabbit, mobSheep},
	"minecraft:snowy_taiga":             {mobWolf, mobFox, mobRabbit},
	"minecraft:beach":                   {mobTurtle},
	"minecraft:jagged_peaks":            {mobGoat},
	"minecraft:frozen_peaks":            {mobGoat},
	"minecraft:stony_peaks":             {mobGoat},
	"minecraft:grove":                   {mobWolf, mobFox, mobRabbit},
	"minecraft:snowy_plains":            {mobPolarBear, mobRabbit},
	"minecraft:ice_spikes":              {mobPolarBear, mobRabbit},
	"minecraft:snowy_slopes":            {mobGoat, mobPolarBear, mobRabbit},
	"minecraft:savanna":                 {mobHorse, mobDonkey, mobLlama, mobCow, mobSheep},
	"minecraft:savanna_plateau":         {mobHorse, mobDonkey, mobLlama, mobCow, mobSheep},
	"minecraft:windswept_savanna":       {mobHorse, mobDonkey, mobLlama},
	"minecraft:plains":                  {mobCow, mobPig, mobSheep, mobChicken, mobHorse, mobDonkey},
	"minecraft:sunflower_plains":        {mobCow, mobPig, mobSheep, mobChicken, mobHorse, mobDonkey},
	"minecraft:meadow":                  {mobSheep, mobRabbit, mobDonkey},
	"minecraft:cherry_grove":            {mobSheep, mobRabbit, mobPig},
	"minecraft:forest":                  {mobCow, mobPig, mobSheep, mobChicken, mobRabbit},
	"minecraft:birch_forest":            {mobCow, mobPig, mobSheep, mobChicken, mobRabbit},
	"minecraft:old_growth_birch_forest": {mobCow, mobPig, mobSheep, mobChicken, mobRabbit},
	"minecraft:dark_forest":             {mobCow, mobPig, mobSheep, mobChicken, mobRabbit},
	"minecraft:flower_forest":           {mobCow, mobPig, mobSheep, mobChicken, mobRabbit},
	"minecraft:pale_garden":             {mobCow, mobPig, mobSheep, mobChicken, mobRabbit},
	"minecraft:swamp":                   {mobChicken, mobCow, mobFrog},
	"minecraft:mangrove_swamp":          {mobChicken, mobCow, mobFrog},
}

func (s *Server) pickBiomePassiveKind(biome string) (mobKind, bool) {
	kinds, ok := biomePassiveMobs[biome]
	if !ok || len(kinds) == 0 {
		return s.pickSpawnKind(world.DimensionOverworld, false)
	}
	total := 0
	for _, kind := range kinds {
		if _, exists := s.mobTypeIDs[kind]; !exists {
			continue
		}
		weight := mobKinds[kind].spawnWeight
		if weight <= 0 {
			weight = 1
		}
		total += weight
	}
	if total <= 0 {
		return s.pickSpawnKind(world.DimensionOverworld, false)
	}
	roll := int(s.nextRandom() % uint64(total))
	for _, kind := range kinds {
		if _, exists := s.mobTypeIDs[kind]; !exists {
			continue
		}
		weight := mobKinds[kind].spawnWeight
		if weight <= 0 {
			weight = 1
		}
		if roll < weight {
			return kind, true
		}
		roll -= weight
	}
	return s.pickSpawnKind(world.DimensionOverworld, false)
}

// netherBiomeSpawnWeights 是 1.21.11 五个下界群系的近似生成权重。
// 原版还受类别上限、结构生成与模拟距离影响；这里只修正“所有下界群系共用
// 同一个池”的明显偏差。
var netherBiomeSpawnWeights = map[string]map[mobKind]int{
	"minecraft:nether_wastes": {
		mobZombifiedPiglin: 100, mobPiglin: 15, mobGhast: 50, mobMagmaCube: 2,
	},
	"minecraft:soul_sand_valley": {
		mobSkeleton: 20, mobGhast: 50, mobEnderman: 1,
	},
	"minecraft:crimson_forest": {
		mobPiglin: 15, mobHoglin: 9, mobZombifiedPiglin: 100,
	},
	"minecraft:warped_forest": {
		mobEnderman: 100, mobZombifiedPiglin: 1,
	},
	"minecraft:basalt_deltas": {
		mobGhast: 40, mobMagmaCube: 100, mobStrider: 60,
	},
}

// pickNetherBiomeSpawnKind 按下界群系权重挑选敌对/中立生物；群系未知时回退
// 到通用下界池。
func (s *Server) pickNetherBiomeSpawnKind(biome string) (mobKind, bool) {
	weights := netherBiomeSpawnWeights[biome]
	total := 0
	for kind, weight := range weights {
		if _, ok := s.mobTypeIDs[kind]; ok && weight > 0 {
			total += weight
		}
	}
	if total <= 0 {
		return s.pickSpawnKind(world.DimensionNether, true)
	}
	roll := int(s.nextRandom() % uint64(total))
	for kind, weight := range weights {
		if _, ok := s.mobTypeIDs[kind]; !ok || weight <= 0 {
			continue
		}
		if roll < weight {
			return kind, true
		}
		roll -= weight
	}
	return s.pickSpawnKind(world.DimensionNether, true)
}

// biomeHostileMobs 是主世界主要群系的敌对生物候选。原版还受结构、
// 类别上限、昼夜与光照影响；这里先修正“所有主世界群系共用同一池”的偏差。
var biomeHostileMobs = map[string][]mobKind{
	"minecraft:desert":                   {mobHusk, mobParched, mobCamelHusk, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:snowy_plains":             {mobStray, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:snowy_taiga":              {mobStray, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:ice_spikes":               {mobStray, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:swamp":                    {mobWitch, mobSlime, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobBogged},
	"minecraft:mangrove_swamp":           {mobWitch, mobSlime, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobBogged},
	"minecraft:jungle":                   {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:bamboo_jungle":            {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:sparse_jungle":            {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:ocean":                    {mobDrowned, mobZombieNautilus},
	"minecraft:deep_ocean":               {mobDrowned, mobZombieNautilus},
	"minecraft:warm_ocean":               {mobDrowned, mobZombieNautilus},
	"minecraft:lukewarm_ocean":           {mobDrowned, mobZombieNautilus},
	"minecraft:cold_ocean":               {mobDrowned, mobZombieNautilus},
	"minecraft:deep_cold_ocean":          {mobDrowned, mobZombieNautilus},
	"minecraft:frozen_ocean":             {mobDrowned, mobZombieNautilus},
	"minecraft:deep_frozen_ocean":        {mobDrowned, mobZombieNautilus},
	"minecraft:river":                    {mobDrowned, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:frozen_river":             {mobDrowned, mobStray, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:forest":                   {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:birch_forest":             {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:dark_forest":              {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:plains":                   {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch, mobZombieHorse},
	"minecraft:sunflower_plains":         {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch, mobZombieHorse},
	"minecraft:taiga":                    {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:savanna":                  {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch, mobZombieHorse},
	"minecraft:savanna_plateau":          {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch, mobZombieHorse},
	"minecraft:badlands":                 {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:eroded_badlands":          {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:wooded_badlands":          {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:meadow":                   {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:cherry_grove":             {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:grove":                    {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobWitch},
	"minecraft:snowy_slopes":             {mobStray, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:windswept_hills":          {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:windswept_forest":         {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:windswept_gravelly_hills": {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:windswept_savanna":        {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime, mobZombieHorse},
	"minecraft:stony_shore":              {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:beach":                    {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:snowy_beach":              {mobStray, mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:pale_garden":              {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:mushroom_fields":          {},
	"minecraft:lush_caves":               {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:dripstone_caves":          {mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobSlime},
	"minecraft:deep_dark":                {mobZombie, mobSkeleton, mobSpider, mobCreeper, mobEnderman},
}

// biomeBlocksHostileSpawns 报告群系是否在 hostile 表中显式列为空列表
// （目前是 mushroom_fields）：这类群系禁止自然敌对生成，也不能回退通用池。
func biomeBlocksHostileSpawns(biome string) bool {
	kinds, ok := biomeHostileMobs[biome]
	return ok && len(kinds) == 0
}

// pickBiomeHostileKind 按主世界群系权重挑选敌对生物；未列出的群系回退通用池。
func (s *Server) pickBiomeHostileKind(biome string) (mobKind, bool) {
	kinds, ok := biomeHostileMobs[biome]
	if !ok || len(kinds) == 0 {
		return s.pickSpawnKind(world.DimensionOverworld, true)
	}
	total := 0
	for _, kind := range kinds {
		if _, ok := s.mobTypeIDs[kind]; ok {
			weight := mobKinds[kind].spawnWeight
			if weight <= 0 {
				weight = 1
			}
			total += weight
		}
	}
	if total <= 0 {
		return 0, false
	}
	roll := int(s.nextRandom() % uint64(total))
	for _, kind := range kinds {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		weight := mobKinds[kind].spawnWeight
		if weight <= 0 {
			weight = 1
		}
		if roll < weight {
			return kind, true
		}
		roll -= weight
	}
	return s.pickSpawnKind(world.DimensionOverworld, true)
}

// caveHostileMobs 是主世界洞穴敌对候选；洞穴蜘蛛/蠹虫只在这里自然生成。
var caveHostileMobs = []mobKind{
	mobCaveSpider, mobSilverfish, mobZombie, mobSkeleton, mobSpider, mobCreeper, mobEnderman,
}

func (s *Server) pickCaveHostileKind() (mobKind, bool) {
	total := 0
	for _, kind := range caveHostileMobs {
		if _, ok := s.mobTypeIDs[kind]; ok {
			weight := mobKinds[kind].spawnWeight
			if weight <= 0 {
				weight = 1
			}
			total += weight
		}
	}
	if total <= 0 {
		return 0, false
	}
	roll := int(s.nextRandom() % uint64(total))
	for _, kind := range caveHostileMobs {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		weight := mobKinds[kind].spawnWeight
		if weight <= 0 {
			weight = 1
		}
		if roll < weight {
			return kind, true
		}
		roll -= weight
	}
	return 0, false
}

var (
	r2105SpawnPassiveKinds          = []mobKind{mobCow, mobPig, mobSheep, mobChicken, mobRabbit, mobCat, mobOcelot, mobHorse, mobDonkey, mobCamel, mobMooshroom, mobSniffer, mobArmadillo}
	r2105SpawnNetherHostileKinds    = []mobKind{mobWitherSkeleton, mobMagmaCube, mobPiglin, mobHoglin, mobZoglin, mobBlaze, mobGhast, mobZombifiedPiglin, mobStrider}
	r2105SpawnEndHostileKinds       = []mobKind{mobEnderman}
	r2105SpawnOverworldHostileKinds = []mobKind{mobZombie, mobSkeleton, mobCreeper, mobSpider, mobEnderman, mobHusk, mobStray, mobDrowned, mobZombieVillager, mobSlime, mobZombifiedPiglin}
	r2105AquaticSpawnKinds          = []mobKind{mobCod, mobSalmon, mobTropicalFish, mobSquid, mobDolphin, mobAxolotl, mobTadpole, mobTurtle, mobPufferfish, mobGlowSquid}
)

// pickSpawnKind 按权重挑选一种可生成的生物：hostile 为 true 时挑选敌对
// 生物（僵尸/骷髅/苦力怕/蜘蛛/末影人），否则挑选被动生物（牛/猪/羊）。
// 无可用种类时返回 false。
func (s *Server) pickSpawnKind(dim world.Dimension, hostile bool) (mobKind, bool) {
	kinds := r2105SpawnPassiveKinds
	if hostile {
		switch dim {
		case world.DimensionNether:
			// 下界：凋灵骷髅与岩浆怪（其余下界生物尚未移植）。
			kinds = r2105SpawnNetherHostileKinds
		case world.DimensionEnd:
			// 末地：自然敌对生成只有末影人。
			kinds = r2105SpawnEndHostileKinds
		default:
			kinds = r2105SpawnOverworldHostileKinds
		}
	}
	total := 0
	for _, kind := range kinds {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		total += mobKinds[kind].spawnWeight
	}
	if total <= 0 {
		return mobZombie, false
	}
	roll := int(s.nextRandom() % uint64(total))
	for _, kind := range kinds {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		weight := mobKinds[kind].spawnWeight
		if roll < weight {
			return kind, true
		}
		roll -= weight
	}
	return mobZombie, false
}

// dolphinBiomeSpawnWeight 返回原版 1.21.11 海豚在指定群系的自然生成权重：
// ocean/deep_ocean 为 1，lukewarm_ocean/deep_lukewarm_ocean/warm_ocean 为 2，
// 其余群系（河流、冷水/冻洋、陆地湖泊等）为 0。
func dolphinBiomeSpawnWeight(biomeName string) int {
	switch biomeName {
	case "minecraft:ocean", "minecraft:deep_ocean":
		return 1
	case "minecraft:lukewarm_ocean", "minecraft:deep_lukewarm_ocean", "minecraft:warm_ocean":
		return 2
	default:
		return 0
	}
}

// pickAquaticKind 按默认权重挑选一种水生生物（无群系上下文时回退使用）。
func (s *Server) pickAquaticKind() (mobKind, bool) {
	return s.pickAquaticKindForBiome("", false)
}

// pickAquaticKindForBiome 按群系权重挑选一种水生生物（海豚按海洋群系细分权重）。
// 无可用种类（注册表缺失）时返回 false。
func (s *Server) pickAquaticKindForBiome(biomeName string, biomeKnown bool) (mobKind, bool) {
	kinds := r2105AquaticSpawnKinds
	total := 0
	for _, kind := range kinds {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		if kind == mobDolphin && biomeKnown {
			total += dolphinBiomeSpawnWeight(biomeName)
		} else {
			total += mobKinds[kind].spawnWeight
		}
	}
	if total <= 0 {
		return mobCod, false
	}
	roll := int(s.nextRandom() % uint64(total))
	for _, kind := range kinds {
		if _, ok := s.mobTypeIDs[kind]; !ok {
			continue
		}
		var weight int
		if kind == mobDolphin && biomeKnown {
			weight = dolphinBiomeSpawnWeight(biomeName)
		} else {
			weight = mobKinds[kind].spawnWeight
		}
		if weight <= 0 {
			continue
		}
		if roll < weight {
			return kind, true
		}
		roll -= weight
	}
	return mobCod, false
}

// isRideableMob 报告该生物是否支持鞍/骑乘。当前用统一的简化骑乘路径：
// 猪、马、驴、骡、羊驼、商队羊驼、骆驼、骆驼尸壳、骷髅马、僵尸马、
// 炽足兽、快乐恶魂、鹦鹉螺与僵尸鹦鹉螺（AbstractNautilus：普通鹦鹉螺
// 需驯服+鞍，僵尸鹦鹉螺驯服后可无鞍骑乘；CamelHusk 继承 Camel 的双乘客）。
func isRideableMob(kind mobKind) bool {
	switch kind {
	case mobPig, mobHorse, mobDonkey, mobMule, mobLlama, mobTraderLlama, mobCamel, mobCamelHusk, mobSkeletonHorse, mobZombieHorse, mobStrider, mobHappyGhast, mobNautilus, mobZombieNautilus:
		return true
	default:
		return false
	}
}

// isHorseJumpMob 报告该生物是否使用 AbstractHorse 的
// PlayerRideableJumping 实现（Horse/Donkey/Mule/SkeletonHorse/ZombieHorse）。
// Camel 的跳跃是独立的冲刺路径，不在此列。
func isHorseJumpMob(kind mobKind) bool {
	switch kind {
	case mobHorse, mobDonkey, mobMule, mobSkeletonHorse, mobZombieHorse:
		return true
	default:
		return false
	}
}

// mobBabyGrowTicks 是幼年生物成长为成年所需 tick（原版 BABY_START_AGE// mobBabyGrowTicks 是幼年生物成长为成年所需 tick（原版 BABY_START_AGE
// 的绝对值：24000 tick = 20 分钟）。
const mobBabyGrowTicks = 24000

// isTamableMob 报告生物是否使用 TamableAnimal flags（猫/狼/鹦鹉/僵尸鹦鹉螺）。
// 豹猫不在其中：1.21.11 的 Ocelot 直接继承 Animal，索引 17 是
// Ocelot.DATA_TRUSTING（Boolean），与 TamableAnimal 的 Byte flags 类型
// 冲突（见 mobMetadataPackets 的 mobOcelot 分支）。
// 僵尸鹦鹉螺的 AbstractNautilus 继承 TamableAnimal，索引 17 同样有效；
// 它没有 FollowOwnerGoal，跟随逻辑在 tickMobs 中单独排除。
func isTamableMob(kind mobKind) bool {
	switch kind {
	case mobWolf, mobCat, mobParrot, mobZombieNautilus:
		return true
	default:
		return false
	}
}

// mobTameFoodTag 返回驯服食物标签。鹦鹉螺只接受 pufferfish / pufferfish_bucket
// （minecraft:nautilus_taming_items）；成年且已驯服后才接受完整 nautilus_food。
func mobTameFoodTag(kind mobKind) string {
	switch kind {
	case mobWolf:
		return "minecraft:wolf_food"
	case mobCat:
		return "minecraft:cat_food"
	case mobOcelot:
		return "minecraft:ocelot_food"
	case mobParrot:
		return "minecraft:parrot_food"
	case mobNautilus, mobZombieNautilus:
		// 反编译 AbstractNautilus.isFood：野生成年个体只吃
		// minecraft:nautilus_taming_items（河豚/河豚桶），驯服后改吃
		// minecraft:nautilus_food。gmcs 的驯服分支只需要前者。
		return "minecraft:nautilus_taming_items"
	default:
		return ""
	}
}

// catGiftEntry 是 gameplay/cat_morning_gift 战利品表的一条条目。
type catGiftEntry struct {
	item   string
	weight int
}

// catGiftTable 是已驯服猫的早晨礼物表（原版 gameplay/cat_morning_gift：
// 单次抽取 1 条，总权重 44）。权重按原版战利品表；离线环境无法核对
// 上游数据，若与某版本的战利品表有差异，应以此表为唯一修改点。
var catGiftTable = [...]catGiftEntry{
	{item: "minecraft:rabbit_hide", weight: 10},
	{item: "minecraft:rabbit_foot", weight: 2},
	{item: "minecraft:chicken", weight: 10},
	{item: "minecraft:phantom_membrane", weight: 2},
	{item: "minecraft:string", weight: 10},
	{item: "minecraft:rotten_flesh", weight: 10},
}

// catGiftTableTotalWeight 是 catGiftTable 的权重总和。
func catGiftTableTotalWeight() int {
	total := 0
	for _, entry := range catGiftTable {
		total += entry.weight
	}
	return total
}

// catGiftItem 按权重掷一次猫礼物条目。
func (s *Server) catGiftItem() string {
	roll := s.nextInt(catGiftTableTotalWeight())
	for _, entry := range catGiftTable {
		if roll < entry.weight {
			return entry.item
		}
		roll -= entry.weight
	}
	return catGiftTable[0].item
}

// catGiftReady 报告猫本 tick 是否可以送出礼物：已驯服、成年、未坐下，
// 且主人（owner 为 nil 表示主人不在线/不在附近）在 mobCatGiftOwnerRange
// 格内。原版 CatRelaxOnOwnerGoal 要求猫在睡着的玩家床边，这里用水平
// 距离近似。
func catGiftReady(m *mob, owner *session) bool {
	if m.Kind != mobCat || !m.Tamed || m.Baby || m.Sitting || owner == nil {
		return false
	}
	ownerX, _, ownerZ, _, _ := owner.playerPosition()
	dx, dz := ownerX-m.X, ownerZ-m.Z
	return dx*dx+dz*dz <= mobCatGiftOwnerRange*mobCatGiftOwnerRange
}

// 猫项圈元数据。
//
// 1.21.11 的父类链在 Entity 0–7、LivingEntity 8–14、Mob 15、AgeableMob 16
// 之后由 TamableAnimal 注册 flags（17）与 Owner 引用（18）；Cat 再依次注册
// DATA_VARIANT_ID（19）、IS_LYING（20）、RELAX_STATE_ONE（21）、
// DATA_COLLAR_COLOR（22）。服务端 jar 中 DATA_COLLAR_COLOR 是
// EntityDataSerializers.INT（VarInt，协议 ID 1），不是 DYE_COLOR。
// 默认值来自 Cat.defineSynchedData：DyeColor.RED（序号 14）。
const (
	catCollarMetadataIndex uint8 = 22
	catCollarDefaultColor  uint8 = 14
)

// catCollarDyeColors 是染料物品名到 DyeColor 序号的映射。顺序与原版
// DyeColor 一致：white=0、orange=1 … red=14、black=15。只接受 *_dye
// 物品；其它可染色物品（如羊毛）不改变项圈颜色。
var catCollarDyeColors = map[string]uint8{
	"minecraft:white_dye":      0,
	"minecraft:orange_dye":     1,
	"minecraft:magenta_dye":    2,
	"minecraft:light_blue_dye": 3,
	"minecraft:yellow_dye":     4,
	"minecraft:lime_dye":       5,
	"minecraft:pink_dye":       6,
	"minecraft:gray_dye":       7,
	"minecraft:light_gray_dye": 8,
	"minecraft:cyan_dye":       9,
	"minecraft:purple_dye":     10,
	"minecraft:blue_dye":       11,
	"minecraft:brown_dye":      12,
	"minecraft:green_dye":      13,
	"minecraft:red_dye":        14,
	"minecraft:black_dye":      15,
}

var r2105CatCollarDyeIDs = sync.OnceValue(func() map[int32]uint8 {
	m := make(map[int32]uint8, len(catCollarDyeColors))
	for name, color := range catCollarDyeColors {
		if id, err := registry.ItemID(name); err == nil {
			m[id] = color
		}
	}
	return m
})

// catCollarColorForStack 返回染料对应的 DyeColor 序号；非染料返回 false。
func catCollarColorForStack(stack item.Stack) (uint8, bool) {
	color, ok := r2105CatCollarDyeIDs()[stack.ItemID]
	return color, ok
}

// catCollarMetadata 编码猫 DATA_COLLAR_COLOR 的 Set Entity Data 包。
// 1.21.11 该字段是 EntityDataSerializers.INT（VarInt），负载为 DyeColor
// 枚举序号；复用 protocol 的 VarInt 元数据编码器。
func catCollarMetadata(id int32, color uint8) []byte {
	return protocol.EncodeEntityMetadataVarInt(id, catCollarMetadataIndex, int32(color))
}

// villagerProfessionRegistryNames 把 gmcs 的内部职业编号映射到原版
// minecraft:villager_profession 注册表条目名。内部编号只用于交易表选择与
// entities.json 持久化，与原版注册表 ID 无关；未列出的编号按
// minecraft:none 处理。
var villagerProfessionRegistryNames = map[uint8]string{
	villagerProfessionUnemployed:    "minecraft:none",
	villagerProfessionFarmer:        "minecraft:farmer",
	villagerProfessionFisherman:     "minecraft:fisherman",
	villagerProfessionShepherd:      "minecraft:shepherd",
	villagerProfessionFletcher:      "minecraft:fletcher",
	villagerProfessionLibrarian:     "minecraft:librarian",
	villagerProfessionCartographer:  "minecraft:cartographer",
	villagerProfessionCleric:        "minecraft:cleric",
	villagerProfessionArmorer:       "minecraft:armorer",
	villagerProfessionWeaponsmith:   "minecraft:weaponsmith",
	villagerProfessionToolsmith:     "minecraft:toolsmith",
	villagerProfessionButcher:       "minecraft:butcher",
	villagerProfessionLeatherworker: "minecraft:leatherworker",
	villagerProfessionStoneMason:    "minecraft:mason",
	villagerProfessionNitwit:        "minecraft:nitwit",
}

// villagerProfessionRegistryID 返回原版 minecraft:villager_profession 注册表
// ID。registry 的静态注册表快照目前只包含 block/entity_type 等核心注册表，
// 不包含村民职业，因此查不到时回退 0（minecraft:none）：客户端会按无业
// 渲染，但不会收到非法的 Holder 索引。注册表补齐后本函数自动生效。
func villagerProfessionRegistryID(profession uint8) int32 {
	name, ok := villagerProfessionRegistryNames[profession]
	if !ok {
		name = "minecraft:none"
	}
	if id, ok := registry.StaticEntryID("minecraft:villager_profession", name); ok {
		return id
	}
	// 静态快照尚未包含 villager_profession 时使用 1.21.11 的注册表顺序
	// （VillagerProfession 静态字段顺序）。未知编号仍回退 none。
	if id, ok := villagerProfessionFallbackIDs[profession]; ok {
		return id
	}
	return 0
}

// villagerProfessionFallbackIDs 是 1.21.11 minecraft:villager_profession
// 注册表的内置顺序（none、armorer、butcher、cartographer、cleric、farmer、
// fisherman、fletcher、leatherworker、librarian、mason、nitwit、shepherd、
// toolsmith、weaponsmith）。仅在静态注册表快照缺失时使用。
var villagerProfessionFallbackIDs = map[uint8]int32{
	villagerProfessionUnemployed:    0,
	villagerProfessionArmorer:       1,
	villagerProfessionButcher:       2,
	villagerProfessionCartographer:  3,
	villagerProfessionCleric:        4,
	villagerProfessionFarmer:        5,
	villagerProfessionFisherman:     6,
	villagerProfessionFletcher:      7,
	villagerProfessionLeatherworker: 8,
	villagerProfessionLibrarian:     9,
	villagerProfessionStoneMason:    10,
	villagerProfessionNitwit:        11,
	villagerProfessionShepherd:      12,
	villagerProfessionToolsmith:     13,
	villagerProfessionWeaponsmith:   14,
}

// villagerTypeRegistryID 返回原版 minecraft:villager_type 注册表中
// minecraft:plains 的 ID；静态快照缺失时再查同步快照，均不可用时回退 0。
// gmcs 目前不按群系区分村民类型。
func villagerTypeRegistryID() int32 {
	const name = "minecraft:plains"
	if id, ok := registry.StaticEntryID("minecraft:villager_type", name); ok {
		return id
	}
	if id, ok := registry.SyncEntryID("minecraft:villager_type", name); ok {
		return id
	}
	// 1.21.11 VillagerType 内置顺序：desert、jungle、plains、savanna、snow、
	// swamp、taiga。
	return 2
}

// villagerMetadataLevel 返回 DATA_VILLAGER_DATA 的等级；原版 VillagerData
// 构造函数把等级钳制到至少 1，而 gmcs 未交易村民的 TradeLevel 为 0。
func villagerMetadataLevel(tradeLevel int32) int32 {
	return max(1, tradeLevel)
}

// villagerDataMetadata 返回村民当前 DATA_VILLAGER_DATA 的 Set Entity Data 包。
func villagerDataMetadata(id int32, profession uint8, tradeLevel int32) []byte {
	return protocol.EncodeEntityMetadataVillagerData(id, protocol.EntityMetadataVillagerDataIndex,
		villagerTypeRegistryID(), villagerProfessionRegistryID(profession), villagerMetadataLevel(tradeLevel))
}

// villagerDataUpdatePacketLocked 返回职业或等级变化时的 DATA_VILLAGER_DATA
// 同步包，并把已同步快照更新为当前值；未变化时返回 nil。调用方必须持有
// entityMu。
func villagerDataUpdatePacketLocked(m *mob) []byte {
	level := villagerMetadataLevel(m.TradeLevel)
	if m.Profession == m.VillagerProfessionSynced && level == m.VillagerLevelSynced {
		return nil
	}
	m.VillagerProfessionSynced = m.Profession
	m.VillagerLevelSynced = level
	return villagerDataMetadata(m.ID, m.Profession, m.TradeLevel)
}

// frogVariantMetadata 返回青蛙 DATA_VARIANT_ID 的 Set Entity Data 包。
// 1.21.11 的 Frog.DATA_VARIANT_ID 是 Holder<FrogVariant>（serializer 25，
// holderRegistry，线上值为同步注册表 ID 本身）。minecraft:frog_variant 的同步顺序是
// cold=0、temperate=1、warm=2，而 mob.FrogVariant 使用服务端枚举
// temperate=0、warm=1、cold=2，因此这里做显式映射。
func frogVariantMetadata(id int32, variant uint8) []byte {
	name := "minecraft:temperate"
	switch variant {
	case frogVariantWarm:
		name = "minecraft:warm"
	case frogVariantCold:
		name = "minecraft:cold"
	}
	registryID, ok := registry.SyncEntryID("minecraft:frog_variant", name)
	if !ok {
		return nil
	}
	return protocol.EncodeEntityMetadataFrogVariant(id, protocol.EntityMetadataFrogVariantIndex, registryID)
}

// nautilusDashMetadataIndex 是 1.21.11 AbstractNautilus.DASH 的同步元数据
// 索引：Mob 15、AgeableMob 16、TamableAnimal DATA_FLAGS_ID 17 与
// DATA_OWNERUUID_ID 18 之后，AbstractNautilus 注册的第一个字段为 19
// （Boolean）。
const nautilusDashMetadataIndex uint8 = 19

// nautilusDashMetadata 返回鹦鹉螺冲刺动画状态（AbstractNautilus.DASH）。
func nautilusDashMetadata(id int32, dashing bool) []byte {
	return protocol.EncodeEntityMetadataBool(id, nautilusDashMetadataIndex, dashing)
}

// nautilusSaddleEquipmentSlot 是 EquipmentSlot.SADDLE 的协议槽位编号（0–6
// 之外的第七个装备槽）。
const nautilusSaddleEquipmentSlot byte = 7

// mobSaddleEquipmentPacket 返回 SADDLE 装备槽的 Set Equipment 包。1.21.11
// 的猪鞍与鹦鹉螺鞍都存放在 SADDLE 装备槽（客户端据此渲染鞍模型）；gmcs 的
// m.Saddle 布尔值只是服务端状态，跟踪玩家需要这个槽位数据。注意猪没有鞍
// 元数据字段：索引 17 是 DATA_BOOST_TIME（VarInt），向它发送鞍状态会写进
// 客户端的胡萝卜钓竿加速计时。
var r2105SaddleSlotData = sync.OnceValue(func() []byte {
	saddle, err := item.FromName("minecraft:saddle", 1)
	if err != nil {
		return nil
	}
	return saddle.AppendSlot(nil)
})

func mobSaddleEquipmentPacket(id int32) []byte {
	data := r2105SaddleSlotData()
	if data == nil {
		return nil
	}
	return protocol.EncodeSetEquipment(id, []protocol.EquipmentSlotEntry{{
		Slot: nautilusSaddleEquipmentSlot,
		Data: data,
	}})
}

// camelDashMetadataIndex 是 1.21.11 Camel.DASH 的同步元数据索引；
// 由官方服务端 jar 反射导出（cty.cz = 18，serializer = boolean）。
const camelDashMetadataIndex = 18

// camelDashMetadata 返回骆驼冲刺动画状态（Camel.DASH）的 Set Entity Data 包。
func camelDashMetadata(id int32, dashing bool) []byte {
	return protocol.EncodeEntityMetadataBool(id, camelDashMetadataIndex, dashing)
}

// batRestingMetadata 返回蝙蝠倒挂状态（Bat.DATA_IDLE bit0）的 Set Entity
// Data 包；Bat 只使用这一个标志位，因此直接写 0 或 resting 位。
func batRestingMetadata(id int32, resting bool) []byte {
	var flags byte
	if resting {
		flags = protocol.EntityMetadataBatFlagResting
	}
	return protocol.EncodeEntityMetadataByte(id, protocol.EntityMetadataBatFlagsIndex, flags)
}

// horseStandingMetadata 返回 AbstractHorse 跳跃抬身标志（DATA_ID_FLAGS
// bit5）的 Set Entity Data 包。gmcs 尚未同步其他 AbstractHorse 标志位，
// 因此未置位时写 0。
func horseStandingMetadata(id int32, standing bool) []byte {
	var flags byte
	if standing {
		flags = protocol.EntityMetadataAbstractHorseFlagStanding
	}
	return protocol.EncodeEntityMetadataByte(id, protocol.EntityMetadataAbstractHorseFlagsIndex, flags)
}

// 1.21.11 Bat 的碰撞箱高度（cgu.m = 0.5 x 0.9）。休息时原版 aiStep 把
// 蝙蝠 Y 吸附到 floor(Y) + 1 - height，使头顶贴住上方方块下表面。
const batHeight = 0.9

// batWakeRange 是 Bat.BAT_RESTING_TARGETING 的距离（反编译 cte.cu 的
// TargetingConditions.forNonCombat().range(4.0)）。
const batWakeRange = 4.0

// batWakeWorldEvent 是原版 LevelEvent 1025：客户端在指定方块位置播放
// entity.bat.takeoff（Bat 唤醒后由 levelEvent 触发）。
const batWakeWorldEvent = 1025

// tickBat 推进蝙蝠的倒挂/唤醒状态。awake 时每 tick 以 1/100 概率在头顶
// 为实心方块时开始休息；休息时停止移动并把 Y 吸附到方块下表面，附近 4 格
// 内有玩家、受到伤害（生命值相对上一 tick 下降）或头顶方块消失时唤醒。
// 返回 true 表示本 tick 吸附改变了位置，调用方需要广播位置同步。
// 调用方必须持有 entityMu。
func (s *Server) tickBat(m *mob, w *world.World, nearestPlayerDistanceSq float64, packets *[][]byte) (moved bool) {
	if m == nil || m.Kind != mobBat || w == nil {
		return false
	}
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if m.BatResting {
		restY := float64(by) + 1 - batHeight
		if math.Abs(restY-m.Y) > 1e-9 {
			m.Y = restY
			moved = true
		}
		hurt := m.Health < m.PrevHealth
		m.PrevHealth = m.Health
		// 玩家靠近与头顶方块消失由 customServerAiStep 唤醒并播放
		// LevelEvent 1025；受击唤醒（Bat.hurt 覆写）只清除倒挂标志。
		wakeByAI := nearestPlayerDistanceSq <= batWakeRange*batWakeRange ||
			!registry.BlockStateSolidRender(w.BlockAtNoLoad(bx, by+1, bz))
		if m.Dead || hurt || wakeByAI {
			m.BatResting = false
			if packets != nil {
				*packets = append(*packets, batRestingMetadata(m.ID, false))
				if wakeByAI && !hurt {
					*packets = append(*packets, protocol.EncodeWorldEvent(batWakeWorldEvent, bx, by, bz, 0, false))
				}
			}
		}
		return moved
	}
	m.PrevHealth = m.Health
	// 原版 awake 分支：nextInt(100) == 0 且上方方块 isSolidRender 时开始休息。
	if s.nextRandom()%100 != 0 || !registry.BlockStateSolidRender(w.BlockAtNoLoad(bx, by+1, bz)) {
		return false
	}
	m.BatResting = true
	if packets != nil {
		*packets = append(*packets, batRestingMetadata(m.ID, true))
	}
	if restY := float64(by) + 1 - batHeight; math.Abs(restY-m.Y) > 1e-9 {
		m.Y = restY
		moved = true
	}
	return moved
}

// mobBabyMetadataIndex 返回该生物 Baby 布尔字段的元数据索引。大多数可繁殖
// 生物继承 AgeableMob（索引 16）；1.21.11 的 Piglin 直接继承 AbstractPiglin，
// 索引 16 是 AbstractPiglin.DATA_IMMUNE_TO_ZOMBIFICATION（Boolean），baby
// 在 17（官方客户端 jar 反射导出）——把 baby 发到 16 虽然类型同为 Boolean
// 不会断线，但会写进免疫僵尸化标志且幼年状态丢失。
func mobBabyMetadataIndex(kind mobKind) uint8 {
	if kind == mobPiglin {
		return protocol.EntityMetadataPiglinBabyIndex
	}
	return protocol.EntityMetadataAgeableBabyIndex
}

// mobRaiderKind 报告该生物是否属于原版 Raider 类（witch 也是 Raider 子类）。
func mobRaiderKind(kind mobKind) bool {
	switch kind {
	case mobPillager, mobVindicator, mobEvoker, mobIllusioner, mobRavager, mobWitch:
		return true
	}
	return false
}

// 1.21.11 ArmorStand 元数据：LivingEntity 字段 0–14 之后，ArmorStand
// 按静态字段声明顺序注册 ClientFlags(15) 与六个 Rotations(16–21)。
const (
	armorStandMetadataClientFlagsIndex  uint8 = 15
	armorStandMetadataHeadPoseIndex     uint8 = 16
	armorStandMetadataBodyPoseIndex     uint8 = 17
	armorStandMetadataLeftArmPoseIndex  uint8 = 18
	armorStandMetadataRightArmPoseIndex uint8 = 19
	armorStandMetadataLeftLegPoseIndex  uint8 = 20
	armorStandMetadataRightLegPoseIndex uint8 = 21
	// EntityDataSerializers.ROTATIONS 的协议 ID（见 aly.<clinit> 注册顺序）。
	armorStandMetadataRotationsType int32 = 9
)

// ArmorStand.DATA_CLIENT_FLAGS 位定义。
const (
	armorStandFlagSmall       byte = 1 << 0
	armorStandFlagShowArms    byte = 1 << 2
	armorStandFlagNoBasePlate byte = 1 << 3
	armorStandFlagMarker      byte = 1 << 4
)

// 实体共享 flags 的 bit5 表示隐身（Entity.setInvisible）；ArmorStand
// 用独立字段保存 NBT Invisible，并在这里同步（与 entity_metadata.go 的
// entitySharedFlagInvisible 同一概念）。
const armorStandSharedInvisibleFlag byte = entitySharedFlagInvisible

// ArmorStand.DEFAULT_*_POSE 的顺序：Head、Body、LeftArm、RightArm、
// LeftLeg、RightLeg（反编译 cyy.<clinit>）。
const (
	armorStandPoseHead = iota
	armorStandPoseBody
	armorStandPoseLeftArm
	armorStandPoseRightArm
	armorStandPoseLeftLeg
	armorStandPoseRightLeg
	armorStandPoseCount
)

// armorStandDefaultPose 返回 1.21.11 ArmorStand 的默认姿态。
func armorStandDefaultPose() [6][3]float32 {
	return [6][3]float32{
		armorStandPoseHead:     {0, 0, 0},
		armorStandPoseBody:     {0, 0, 0},
		armorStandPoseLeftArm:  {-10, 0, -10},
		armorStandPoseRightArm: {-15, 0, 10},
		armorStandPoseLeftLeg:  {-1, 0, -1},
		armorStandPoseRightLeg: {1, 0, 1},
	}
}

// armorStandSharedFlags 返回实体共享 flags 中与 ArmorStand 相关的位。
func armorStandSharedFlags(m *mob) byte {
	flags := mobSharedFlags(m)
	if m.ArmorStandInvisible {
		flags |= armorStandSharedInvisibleFlag
	}
	return flags
}

// encodeArmorStandPoseMetadata 编码 Rotations 元数据（类型 9，三个 float）。
func encodeArmorStandPoseMetadata(id int32, index uint8, rotation [3]float32) []byte {
	packet := protocol.AppendVarInt(nil, int32(protocol.PlayPacketIDEntityMetadata))
	packet = protocol.AppendVarInt(packet, id)
	packet = append(packet, index)
	packet = protocol.AppendVarInt(packet, armorStandMetadataRotationsType)
	for _, value := range rotation {
		packet = protocol.AppendFloat32(packet, value)
	}
	return append(packet, 0xFF)
}

// armorStandStateMetadataPackets 返回 ArmorStand 自身的 flags 与姿态元数据。
func armorStandStateMetadataPackets(m *mob) [][]byte {
	if m == nil || m.Kind != mobArmorStand {
		return nil
	}
	packets := make([][]byte, 0, 7)
	packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, armorStandMetadataClientFlagsIndex, m.ArmorStandFlags))
	for index := 0; index < armorStandPoseCount; index++ {
		packets = append(packets, encodeArmorStandPoseMetadata(
			m.ID, armorStandMetadataHeadPoseIndex+uint8(index), m.ArmorStandPose[index]))
	}
	return packets
}

// armorStandSoundPacket 返回以盔甲架为声源的实体音效包；注册表缺失时返回 nil。
func armorStandSoundPacket(m *mob, name string, volume float32) []byte {
	id, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		return nil
	}
	return protocol.EncodeEntitySoundEffect(id, protocol.SoundCategoryNeutral, m.ID, volume, 1, 0)
}

// armorStandWobbleLocked 播放 ArmorStand 的晃动事件与受击音效，并记录
// 本次命中时间；5 tick 内的重复攻击不再破坏盔甲架。
func (s *Server) armorStandWobbleLocked(m *mob) [][]byte {
	m.ArmorStandLastHit = s.worldAge.Load()
	packets := [][]byte{protocol.EncodeEntityEvent(m.ID, 32)}
	if sound := armorStandSoundPacket(m, "minecraft:entity.armor_stand.hit", 1); sound != nil {
		packets = append(packets, sound)
	}
	return packets
}

// breakArmorStandLocked 按 ArmorStand.hurtServer 的破坏分支把盔甲架标记为
// 死亡：dropStandItem 对应 brokenByPlayer 的盔甲架物品，dropEquipment 对应
// brokenByAnything 的 dropEquipment。伤害不经过生命值路径。
// 调用方必须持有 entityMu。
func (s *Server) breakArmorStandLocked(m *mob, dropStandItem, dropEquipment bool) [][]byte {
	if m == nil || m.Kind != mobArmorStand || m.Dead {
		return nil
	}
	m.Dead = true
	m.DeadTicks = 0
	m.ArmorStandLastHit = s.worldAge.Load()
	m.ArmorStandDropStandItem = dropStandItem
	m.ArmorStandItemDropped = false
	m.EquipmentDropped = !dropEquipment
	packets := [][]byte{protocol.EncodeEntityEvent(m.ID, protocol.EntityEventDeath)}
	if sound := armorStandSoundPacket(m, "minecraft:entity.armor_stand.break", 1); sound != nil {
		packets = append(packets, sound)
	}
	return packets
}

// armorStandCauseDamageLocked 对应 ArmorStand.causeDamage：伤害把生命值降到
// 0.5 或以下时按玩家破坏处理，否则只扣生命值。
func (s *Server) armorStandCauseDamageLocked(m *mob, amount float32, packets *[][]byte) bool {
	if m == nil || !finiteFloat(float64(amount)) || amount <= 0 || m.Dead {
		return true
	}
	if m.Health-amount <= 0.5 {
		*packets = append(*packets, s.breakArmorStandLocked(m, true, true)...)
		return true
	}
	m.Health -= amount
	return true
}

// absorbArmorStandDamageLocked 实现 ArmorStand.hurtServer 的伤害标签规则。
// 返回 true 表示伤害已被吸收，damageMobFrom 不再扣减生命值。
// 调用方必须持有 entityMu。
func (s *Server) absorbArmorStandDamageLocked(m *mob, damage float32, damageTypeID int32, packets *[][]byte) bool {
	if m == nil || m.Kind != mobArmorStand {
		return false
	}
	// ArmorStand 不使用生物受击无敌帧；重复命中由 ArmorStandLastHit 控制。
	m.HurtCooldown = 0
	if m.Dead || m.ArmorStandInvisible || m.ArmorStandFlags&armorStandFlagMarker != 0 {
		return true
	}
	if registry.DamageTypeInTag("minecraft:bypasses_invulnerability", damageTypeID) {
		*packets = append(*packets, s.breakArmorStandLocked(m, false, false)...)
		return true
	}
	if registry.DamageTypeInTag("minecraft:is_explosion", damageTypeID) {
		// 爆炸走 brokenByAnything：掉装备，但不掉盔甲架物品。
		*packets = append(*packets, s.breakArmorStandLocked(m, false, true)...)
		return true
	}
	if registry.DamageTypeInTag("minecraft:ignites_armor_stands", damageTypeID) {
		if m.FireTicks > 0 {
			return s.armorStandCauseDamageLocked(m, 0.15, packets)
		}
		m.FireTicks = 5
		return true
	}
	if registry.DamageTypeInTag("minecraft:burns_armor_stands", damageTypeID) && m.Health > 0.5 {
		return s.armorStandCauseDamageLocked(m, 4, packets)
	}
	canBreak := registry.DamageTypeInTag("minecraft:can_break_armor_stand", damageTypeID)
	alwaysKills := registry.DamageTypeInTag("minecraft:always_kills_armor_stands", damageTypeID)
	if !canBreak && !alwaysKills {
		// 摔落、溺水、生物近战等普通伤害对盔甲架无效。
		return true
	}
	if !alwaysKills && m.ArmorStandLastHit != 0 && s.worldAge.Load()-m.ArmorStandLastHit <= 5 {
		*packets = append(*packets, s.armorStandWobbleLocked(m)...)
		return true
	}
	*packets = append(*packets, s.breakArmorStandLocked(m, true, true)...)
	return true
}

// armorStandSlotDisabled 对应 ArmorStand.isDisabled：bit0–6 禁止交互，
// 且未显示手臂时主手/副手槽不可交互。
func armorStandSlotDisabled(m *mob, slot int) bool {
	if m == nil {
		return true
	}
	if m.ArmorStandDisabledSlots&(int32(1)<<uint(slot)) != 0 {
		return true
	}
	return (slot == protocol.EquipmentMainHand || slot == protocol.EquipmentOffHand) &&
		m.ArmorStandFlags&armorStandFlagShowArms == 0
}

// armorStandTakeDisabled / armorStandPutDisabled 对应 swapItem 的
// DISABLE_TAKING_OFFSET(8) 与 DISABLE_PUTTING_OFFSET(16) 检查。
func armorStandTakeDisabled(m *mob, slot int) bool {
	return m != nil && m.ArmorStandDisabledSlots&(int32(1)<<uint(slot+8)) != 0
}

func armorStandPutDisabled(m *mob, slot int) bool {
	return m != nil && m.ArmorStandDisabledSlots&(int32(1)<<uint(slot+16)) != 0
}

// armorStandSlotForEquippablePart 把 minecraft:equippable 组件的槽位名映射
// 到协议装备槽；offhand 是 1.21.11 盾牌的装备槽。
func armorStandSlotForEquippablePart(part string) (int, bool) {
	switch part {
	case "head":
		return protocol.EquipmentHead, true
	case "chest":
		return protocol.EquipmentChest, true
	case "legs":
		return protocol.EquipmentLegs, true
	case "feet":
		return protocol.EquipmentFeet, true
	case "offhand":
		return protocol.EquipmentOffHand, true
	}
	return 0, false
}

// armorStandEquipmentSlotForItem 对应 LivingEntity.getEquipmentSlotForItem：
// 物品有可用的 equippable 槽位时使用该槽，否则放入主手。
func armorStandEquipmentSlotForItem(m *mob, stack item.Stack) int {
	if part := registry.PlayerEquippableSlot(stack.ItemID); part != "" {
		if slot, ok := armorStandSlotForEquippablePart(part); ok && !armorStandSlotDisabled(m, slot) {
			return slot
		}
	}
	return protocol.EquipmentMainHand
}

// armorStandClickedSlot 对应 ArmorStand.getClickedSlot：按点击高度从下到上
// 选择实际有物品的槽位，最后回退到有物品的手部槽。
func armorStandClickedSlot(m *mob, hitY float64) int {
	scale := 1.0
	if m.ArmorStandFlags&armorStandFlagSmall != 0 {
		scale = 0.5
	}
	y := (hitY - m.Y) / scale
	hasItem := func(slot int) bool { return !m.Equipment[slot].IsEmpty() }
	if y >= 0.1 {
		limit := 0.45
		if scale == 0.5 {
			limit = 0.8
		}
		if y < 0.1+limit && hasItem(protocol.EquipmentFeet) {
			return protocol.EquipmentFeet
		}
	}
	low := 0.0
	if scale == 0.5 {
		low = 0.3
	}
	if y >= 0.9+low {
		limit := 0.7
		if scale == 0.5 {
			limit = 1.0
		}
		if y < 0.9+low+limit && hasItem(protocol.EquipmentChest) {
			return protocol.EquipmentChest
		}
	}
	if y >= 0.4 {
		limit := 0.8
		if scale == 0.5 {
			limit = 1.0
		}
		if y < 0.4+limit && hasItem(protocol.EquipmentLegs) {
			return protocol.EquipmentLegs
		}
	}
	if y >= 1.6 && hasItem(protocol.EquipmentHead) {
		return protocol.EquipmentHead
	}
	if hasItem(protocol.EquipmentMainHand) {
		return protocol.EquipmentMainHand
	}
	if hasItem(protocol.EquipmentOffHand) {
		return protocol.EquipmentOffHand
	}
	return protocol.EquipmentMainHand
}

// mobMetadataPackets 返回生成/跟踪时补发的实体元数据（着火标志、幼年标记、
// 种类特有状态与猪鞍）。
func mobMetadataPackets(m *mob) [][]byte {
	var packets [][]byte
	if m.LeashHolderID != 0 {
		packets = append(packets, protocol.EncodeSetEntityLink(m.ID, m.LeashHolderID))
	}
	if m.CustomName != "" {
		packets = append(packets,
			protocol.EncodeEntityMetadataOptionalText(m.ID, protocol.EntityMetadataCustomNameIndex,
				protocol.AppendNBTString(nil, m.CustomName)),
			protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataCustomNameVisibleIndex, m.CustomNameVisible))
	}
	sharedFlags := mobSharedFlags(m)
	if m.Kind == mobArmorStand && m.ArmorStandInvisible {
		sharedFlags |= armorStandSharedInvisibleFlag
	}
	if sharedFlags != 0 {
		packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, entityMetadataSharedFlagsIndex, sharedFlags))
	}
	if m.ArrowCount > 0 {
		// 迟到跟踪的玩家需要当前 DATA_ARROW_COUNT_ID（索引 12，VarInt），
		// 否则客户端不会渲染插在生物身上的箭。
		packets = append(packets, protocol.EncodeEntityMetadataVarInt(
			m.ID, protocol.EntityMetadataArrowCountIndex, m.ArrowCount))
	}
	if mobKinds[m.Kind].ageable {
		packets = append(packets, protocol.EncodeEntityMetadataBool(m.ID, mobBabyMetadataIndex(m.Kind), m.Baby))
	}
	// 袭击队长不通过元数据标记：1.21.11 Raider 的索引 16 是
	// DATA_IS_CELEBRATING（Boolean，袭击胜利后的庆祝动画），没有 captain
	// 字段；原版队长由头部的 ominous banner 装备（Set Equipment）标识，
	// 见 patrol.go / raid.go 的生成配置。
	if m.Kind == mobVillager {
		// 生成与新玩家开始跟踪时都要带上当前职业/等级，否则客户端会按
		// 默认的无业村民渲染。
		packets = append(packets, villagerDataMetadata(m.ID, m.Profession, m.TradeLevel))
	}
	if m.Kind == mobFrog {
		if packet := frogVariantMetadata(m.ID, m.FrogVariant); packet != nil {
			packets = append(packets, packet)
		}
		if m.FrogTongueTargetID != 0 {
			targetID := m.FrogTongueTargetID
			packets = append(packets, protocol.EncodeEntityMetadataOptionalInt(
				m.ID, protocol.EntityMetadataFrogTongueTargetIndex, &targetID))
		}
		if m.FrogTongueState == frogTongueCatch || m.FrogTongueState == frogTongueEat {
			packets = append(packets, protocol.EncodeEntityMetadataPose(
				m.ID, protocol.EntityMetadataPoseIndex, frogTonguePoseUsing))
		}
	}
	if m.Kind == mobBreeze && m.BreezePose != 0 {
		packets = append(packets, protocol.EncodeEntityMetadataPose(
			m.ID, protocol.EntityMetadataPoseIndex, m.BreezePose))
	}
	if m.Kind == mobWarden && m.WardenPose != 0 {
		packets = append(packets, protocol.EncodeEntityMetadataPose(
			m.ID, protocol.EntityMetadataPoseIndex, m.WardenPose))
	}
	if m.Kind == mobAxolotl {
		// Axolotl.DATA_VARIANT_ID（索引 17，VarInt 枚举序号 0–4）。
		packets = append(packets, protocol.EncodeEntityMetadataVarInt(
			m.ID, protocol.EntityMetadataAxolotlVariantIndex, int32(m.AxolotlVariant)))
		if m.AxolotlPlayingDead {
			packets = append(packets, protocol.EncodeEntityMetadataBool(
				m.ID, protocol.EntityMetadataAxolotlPlayingDeadIndex, true))
		}
	}
	if m.Kind == mobMooshroom {
		// MushroomCow.DATA_TYPE_ID（索引 17，VarInt 枚举序号 0 red/1 brown）。
		packets = append(packets, protocol.EncodeEntityMetadataVarInt(
			m.ID, protocol.EntityMetadataMooshroomVariantIndex, int32(m.MooshroomVariant)))
	}
	packets = append(packets, mobVariantMetadataPackets(m)...)
	if m.Kind == mobEnderman && m.CarriedBlock != 0 {
		// 迟到跟踪的玩家需要当前 DATA_CARRY_STATE（索引 16）。
		packets = append(packets, endermanCarriedMetadata(m.ID, m.CarriedBlock))
	}
	if m.Kind == mobCopperGolem {
		// 迟到跟踪的玩家需要当前 DATA_WEATHER_STATE（索引 16）；原版没有
		// 单独的 waxed 元数据，打蜡只影响服务端氧化计时。
		packets = append(packets, protocol.EncodeEntityMetadataWeatheringCopperState(
			m.ID, int32(m.CopperWeatherState)))
	}
	if m.Kind == mobPufferfish {
		packets = append(packets, pufferfishPuffMetadata(m.ID, m.PufferPuffState))
	}
	if m.Kind == mobSalmon {
		packets = append(packets, salmonVariantMetadata(m.ID, m.SalmonVariant))
	}
	if (m.Kind == mobMagmaCube || m.Kind == mobSlime) && m.Size > 0 {
		packets = append(packets, protocol.EncodeEntityMetadataVarInt(m.ID, protocol.EntityMetadataSlimeSizeIndex, int32(m.Size)))
	}
	if m.Saddle {
		// 1.21.11 全部可上鞍坐骑（猪/马/驴/骡/骆驼/炽足兽/鹦鹉螺）均走 SADDLE
		// 装备槽（协议槽 7）；mobEquipmentPacket 只覆盖 0–6，因此这里统一补发。
		if packet := mobSaddleEquipmentPacket(m.ID); packet != nil {
			packets = append(packets, packet)
		}
	}
	if m.Kind == mobStrider && m.StriderCold {
		packets = append(packets, striderSuffocatingMetadata(m.ID, true))
	}
	if mobHasChestKind(m.Kind) && m.Chest {
		packets = append(packets, protocol.EncodeEntityMetadataBool(
			m.ID, protocol.EntityMetadataChestedHorseChestIndex, true))
	}
	if (m.Kind == mobCamel || m.Kind == mobCamelHusk) && m.CamelDashing {
		packets = append(packets, camelDashMetadata(m.ID, true))
	}
	if m.Kind == mobBat && m.BatResting {
		packets = append(packets, batRestingMetadata(m.ID, true))
	}
	if m.Kind == mobFox && m.FoxSleeping {
		// 迟到跟踪的玩家需要当前 Pose.SLEEPING（索引 6）。
		packets = append(packets, foxSleepPosePacket(m.ID, true))
	}
	if isHorseJumpMob(m.Kind) && m.HorseStanding {
		packets = append(packets, horseStandingMetadata(m.ID, true))
	}
	if m.Kind == mobOcelot {
		// 豹猫 DATA_TRUSTING（索引 17，Boolean）：迟到跟踪的玩家需要当前值；
		// 类型必须是布尔而不是 Byte，否则真实客户端解码元数据时断线。
		packets = append(packets, protocol.EncodeEntityMetadataBool(
			m.ID, protocol.EntityMetadataOcelotTrustingIndex, m.Trusting))
	}
	if isTamableMob(m.Kind) || m.Kind == mobNautilus {
		var flags byte
		if m.Sitting {
			flags |= 1
		}
		if m.Tamed {
			flags |= 4
		}
		packets = append(packets, protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataTamableFlagsIndex, flags))
	}
	if m.Kind == mobNautilus {
		// AbstractNautilus.DASH 是 TamableAnimal flags(17)/owner(18) 之后
		// 的第一个字段，索引 19；迟到跟踪的骑手/观察者需要当前冲刺动画状态。
		if m.NautilusDashing {
			packets = append(packets, nautilusDashMetadata(m.ID, true))
		}

	}
	if m.Kind == mobCat {
		// 生成与迟到跟踪都必须带上当前项圈颜色，否则客户端会按默认红色
		// 渲染，染料改色后新进入视野的玩家也看不到新颜色。
		packets = append(packets, catCollarMetadata(m.ID, m.CatCollarColor))
	}
	if equipment := mobEquipmentPacket(m); equipment != nil {
		packets = append(packets, equipment)
	}
	if m.Kind == mobCreeper && m.Charged {
		packets = append(packets, protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataCreeperPoweredIndex, true))
	}
	if m.Kind == mobAllay {
		if m.AllayDancing {
			packets = append(packets, allayDancingMetadata(m.ID, true))
		}
		// 迟到跟踪的玩家需要当前 DATA_CAN_DUPLICATE（索引 17）。
		packets = append(packets, protocol.EncodeEntityMetadataBool(
			m.ID, protocol.EntityMetadataAllayCanDuplicateIndex, m.DuplicationCooldown <= 0))
	}
	if m.Kind == mobIllusioner && m.illusionerState().SpellID != 0 {
		// SpellcasterIllager.DATA_SPELL_CASTING_ID（索引 17，Byte）：迟到跟踪
		// 的玩家需要当前施法手势；施法结束会广播 0 清除。
		packets = append(packets, protocol.EncodeEntityMetadataByte(
			m.ID, protocol.EntityMetadataSpellCastingIndex, m.illusionerState().SpellID))
	}
	if m.Kind == mobAllay && !m.AllayHeld.IsEmpty() {
		// 迟到跟踪/生成时让客户端看到 Allay 主手携带的物品（AllayHeld 与
		// 通用 Equipment 分离，mobEquipmentPacket 不会包含它）。
		packets = append(packets, allayHeldEquipmentMetadata(m))
	}
	if m.Kind == mobArmadillo {
		packets = append(packets, armadilloStateMetadata(m.ID, m.ArmadilloState))
	}
	if m.Kind == mobPanda {
		packets = append(packets,
			protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataPandaMainGeneIndex, m.PandaVariant),
			protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataPandaHiddenGeneIndex, m.PandaHiddenVariant),
			protocol.EncodeEntityMetadataByte(m.ID, protocol.EntityMetadataPandaFlagsIndex, m.PandaFlags))
		if m.PandaSneezeTicks > 0 {
			// 迟到跟踪的玩家需要当前的喷嚏动画计时（metadata 18）。
			packets = append(packets, protocol.EncodeEntityMetadataVarInt(
				m.ID, protocol.EntityMetadataPandaSneezeTimeIndex, int32(m.PandaSneezeTicks)))
		}
		if m.PandaEatTicks > 0 {
			// 迟到跟踪的玩家需要当前的进食计数（metadata 19）。
			packets = append(packets, protocol.EncodeEntityMetadataVarInt(
				m.ID, protocol.EntityMetadataPandaEatCounterIndex, int32(m.PandaEatTicks)))
		}
	}
	if m.Kind == mobArmorStand {
		packets = append(packets, armorStandStateMetadataPackets(m)...)
	}
	if m.Kind == mobMannequin {
		// 索引 16 是 Avatar.DATA_PLAYER_MODE_CUSTOMISATION 的可见层掩码
		// （不是 hidden_layers 列表）；0x7F 表示七个模型层全部显示。
		packets = append(packets,
			protocol.EncodeEntityMetadataHumanoidArm(m.ID, protocol.EntityMetadataPlayerMainHandIndex, int32(m.MannequinMainHand)),
			protocol.EncodeEntityMetadataByte(m.ID, 16, m.MannequinLayers),
			protocol.EncodeEntityMetadataBool(m.ID, 18, m.MannequinImmovable),
			protocol.EncodeEntityMetadataPose(m.ID, protocol.EntityMetadataPoseIndex, int32(m.MannequinPose)),
			protocol.EncodeEntityMetadataProfile(m.ID, 17, mannequinProfilePayload(m)),
		)
		var description []byte
		if !m.MannequinHideDesc && m.MannequinDescription != "" {
			rawDescription := strings.TrimSpace(m.MannequinDescription)
			if rawDescription == "entity.minecraft.mannequin.label" {
				description = protocol.AppendNBTTranslatable(nil, rawDescription)
			} else if strings.HasPrefix(rawDescription, "{") || strings.HasPrefix(rawDescription, "[") {
				// 1.21.11 description 是 Component codec：JSON 对象与 JSON
				// 数组都是合法组件，数组会编码成 extra 列表。
				if component, err := encodeTellrawComponent(m.MannequinDescription); err == nil {
					description = component
				}
			} else {
				description = protocol.AppendNBTString(nil, m.MannequinDescription)
			}
		}
		packets = append(packets, protocol.EncodeEntityMetadataOptionalText(m.ID, 19, description))
	}
	if passengerIDs := mobPassengerIDs(m); len(passengerIDs) > 0 {
		// 迟到进入 64 格追踪范围的观察者需要当前坐骑（含挽具快乐恶魂、马匹等）的乘客绑定关系。
		packets = append(packets, protocol.EncodeSetPassengers(m.ID, passengerIDs))
	}
	return packets
}

// armadilloStateMetadata 返回犰狳 DATA_STATE 的 Set Entity Data 包。
func armadilloStateMetadata(id int32, state armadilloState) []byte {
	return protocol.EncodeEntityMetadataArmadilloState(id, int32(state))
}

// armadilloSetStateLocked 切换犰狳状态并重置状态计时；返回需要广播的
// DATA_STATE 元数据包（状态未变化时为 nil）。调用方必须持有 entityMu。
func (s *Server) armadilloSetStateLocked(m *mob, state armadilloState) []byte {
	if m == nil || m.Kind != mobArmadillo || m.ArmadilloState == state {
		return nil
	}
	m.ArmadilloState = state
	m.ArmadilloStateTicks = 0
	switch state {
	case armadilloScared:
		// 原版 scared 状态在威胁持续时每 150–449 tick 窥视一次
		// （scared.b()=50 + nextInt(100,400)）。
		m.ArmadilloPeekTicks = armadilloPeekBaseTicks + s.nextInt(armadilloPeekRandomTicks)
	case armadilloIdle:
		m.ArmadilloDangerTicks = 0
		m.ArmadilloPeekTicks = 0
	}
	return armadilloStateMetadata(m.ID, state)
}

// armadilloAlarmLocked 刷新犰狳的 danger_detected_recently 记忆；处于 idle
// 时进入 rolling（原版 Armadillo.gT）。返回需要广播的 DATA_STATE 包。
// 调用方必须持有 entityMu。
func (s *Server) armadilloAlarmLocked(m *mob) []byte {
	if m == nil || m.Kind != mobArmadillo {
		return nil
	}
	m.ArmadilloDangerTicks = armadilloDangerMemoryTicks
	if m.ArmadilloState != armadilloIdle {
		return nil
	}
	return s.armadilloSetStateLocked(m, armadilloRolling)
}

// armadilloCalmLocked 立即解除蜷缩（原版 Armadillo.gU）：panicked 环境伤害
// 会强制展开，以便逃跑。返回需要广播的 DATA_STATE 包。
// 调用方必须持有 entityMu。
func (s *Server) armadilloCalmLocked(m *mob) []byte {
	if m == nil || m.Kind != mobArmadillo || m.ArmadilloState == armadilloIdle {
		return nil
	}
	m.ArmadilloDangerTicks = 0
	return s.armadilloSetStateLocked(m, armadilloIdle)
}

// armadilloWithinThreatRange 复刻 ArmadilloScareDetectedSensor 的 7×2×7
// 碰撞盒扩张（cto.i 的 dj().c(7.0, 2.0, 7.0)）。
func armadilloWithinThreatRange(m *mob, x, y, z float64) bool {
	return math.Abs(x-m.X) <= armadilloThreatRange &&
		math.Abs(y-m.Y) <= armadilloThreatHeight &&
		math.Abs(z-m.Z) <= armadilloThreatRange
}

// armadilloThreatenedLocked 判断犰狳附近是否有威胁：疾跑/乘坐载具的玩家、
// #minecraft:undead 生物，或最近攻击它且仍在 7×2×7 范围内的生物
// （1.21.11 Armadillo.i(chl) 与 ArmadilloScareDetectedSensor）。
// 调用方必须持有 entityMu。
func (s *Server) armadilloThreatenedLocked(m *mob, targets []mobTargetPlayer) bool {
	for i := range targets {
		t := &targets[i]
		if t.player == nil || t.player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		if !armadilloWithinThreatRange(m, t.x, t.y, t.z) {
			continue
		}
		if t.player.sprintingStatus() || t.player.mountedVehicle.Load() != 0 {
			return true
		}
	}
	if m.HurtByMobTicks > 0 && m.HurtByMobID != 0 {
		if attacker := s.mobs[m.HurtByMobID]; attacker != nil && !attacker.Dead &&
			attacker.Dim == m.Dim && armadilloWithinThreatRange(m, attacker.X, attacker.Y, attacker.Z) {
			return true
		}
	}
	for _, other := range s.mobs {
		if other == nil || other == m || other.Dead || other.Dim != m.Dim {
			continue
		}
		if !registry.EntityTypeInTag("minecraft:undead", other.TypeID) {
			continue
		}
		if armadilloWithinThreatRange(m, other.X, other.Y, other.Z) {
			return true
		}
	}
	return false
}

// tickArmadillo 推进 1.21.11 Armadillo 的状态机：危险记忆 TTL 为 80 tick；
// rolling 持续 10 tick 后进入 scared；scared 在记忆剩余 <30 tick 时开始
// unrolling（unroll_start）；unrolling 在威胁重新出现（TTL >30）时回到
// scared，否则按 30 tick 动画结束回到 idle。scared 期间每 150–449 tick
// 发送一次 peek 实体事件（事件 64）。只在状态改变时返回 DATA_STATE 包，
// 避免每 tick 重复广播。调用方必须持有 entityMu。
func (s *Server) tickArmadillo(m *mob, targets []mobTargetPlayer) []pendingPacket {
	if m == nil || m.Kind != mobArmadillo {
		return nil
	}
	if m.ArmadilloState != armadilloIdle && m.ArmadilloStateTicks < 1<<30 {
		m.ArmadilloStateTicks++
	}
	if m.ArmadilloDangerTicks > 0 {
		m.ArmadilloDangerTicks--
	}
	if s.armadilloThreatenedLocked(m, targets) {
		m.ArmadilloDangerTicks = armadilloDangerMemoryTicks
	}
	var packets []pendingPacket
	appendState := func(state armadilloState) {
		if packet := s.armadilloSetStateLocked(m, state); packet != nil {
			packets = append(packets, pendingPacket{dim: m.Dim, packet: packet, x: m.X, z: m.Z})
		}
	}
	switch m.ArmadilloState {
	case armadilloIdle:
		if m.ArmadilloDangerTicks > 0 {
			appendState(armadilloRolling)
		}
	case armadilloRolling:
		if m.ArmadilloStateTicks > armadilloRollingTicks {
			appendState(armadilloScared)
		}
	case armadilloScared:
		if m.ArmadilloDangerTicks < armadilloScaredUnrollTicks {
			appendState(armadilloUnrolling)
			break
		}
		if m.ArmadilloDangerTicks > armadilloPeekRefreshTicks {
			if m.ArmadilloPeekTicks > 0 {
				m.ArmadilloPeekTicks--
			}
			if m.ArmadilloPeekTicks == 0 {
				packets = append(packets, pendingPacket{
					dim:    m.Dim,
					packet: protocol.EncodeEntityEvent(m.ID, protocol.EntityEventArmadilloPeek),
					x:      m.X, z: m.Z,
				})
				m.ArmadilloPeekTicks = armadilloPeekBaseTicks + s.nextInt(armadilloPeekRandomTicks)
			}
		}
	case armadilloUnrolling:
		if m.ArmadilloDangerTicks > armadilloScaredUnrollTicks {
			appendState(armadilloScared)
		} else if m.ArmadilloStateTicks >= armadilloUnrollingTicks {
			appendState(armadilloIdle)
		}
	}
	return packets
}

// mannequinProfilePayload 编码 ResolvableProfile 的 StreamCodec：
//
//	either(GAME_PROFILE, Partial.STREAM_CODEC) + PlayerSkin.Patch.STREAM_CODEC
//
// name 与 id 同时存在时使用完整 GameProfile（bool=true + UUID + name +
// properties）；只有 name 或 id、或只有 properties 时使用 Partial
// （bool=false + optional name + optional UUID + properties）。最后的
// PlayerSkin.Patch 在本实现中恒为空，四个 optional 字段各写一个 false。
// 属性列表顺序与 entries 中保存的一致。
func mannequinProfilePayload(m *mob) []byte {
	name := ""
	var uuid [16]byte
	var properties []profileProperty
	if m != nil {
		if len(m.MannequinProfileName) <= 16 {
			name = m.MannequinProfileName
		}
		uuid = m.MannequinProfileUUID
		properties = sanitizeProfileProperties(m.mannequinProfileProperties())
	}
	fullProfile := name != "" && uuid != ([16]byte{})
	payload := protocol.AppendBool(nil, fullProfile)
	if fullProfile {
		payload = append(payload, uuid[:]...)
		payload = protocol.AppendString(payload, name)
	} else {
		payload = protocol.AppendBool(payload, name != "")
		if name != "" {
			payload = protocol.AppendString(payload, name)
		}
		hasUUID := uuid != ([16]byte{})
		payload = protocol.AppendBool(payload, hasUUID)
		if hasUUID {
			payload = append(payload, uuid[:]...)
		}
	}
	payload = appendMannequinProfileProperties(payload, properties)
	// PlayerSkin.Patch 的 body/cape/elytra/model 全部 absent。
	return append(payload, 0, 0, 0, 0)
}

// appendMannequinProfileProperties 编码 GAME_PROFILE_PROPERTIES：数量 +
// 每项的 name/value/optional signature。
func appendMannequinProfileProperties(payload []byte, properties []profileProperty) []byte {
	payload = protocol.AppendVarInt(payload, int32(len(properties)))
	for _, property := range properties {
		payload = protocol.AppendString(payload, property.Name)
		payload = protocol.AppendString(payload, property.Value)
		hasSignature := property.Signature != ""
		payload = protocol.AppendBool(payload, hasSignature)
		if hasSignature {
			payload = protocol.AppendString(payload, property.Signature)
		}
	}
	return payload
}

// sanitizeProfileProperties 应用原版 ResolvableProfile 的列表和字符串上限。
// 无效或超限项会被截断/跳过，避免坏存档造成巨大客户端数据包。
func sanitizeProfileProperties(properties []profileProperty) []profileProperty {
	if len(properties) == 0 {
		return nil
	}
	limit := len(properties)
	if limit > 16 {
		limit = 16
	}
	valid := true
	for _, property := range properties[:limit] {
		if property.Name == "" || property.Value == "" ||
			len(property.Name) > 64 || len(property.Value) > 32767 ||
			len(property.Signature) > 1024 {
			valid = false
			break
		}
	}
	if valid && limit == len(properties) {
		return properties
	}
	out := make([]profileProperty, 0, limit)
	for _, property := range properties[:limit] {
		if property.Name == "" || property.Value == "" ||
			len(property.Name) > 64 || len(property.Value) > 32767 ||
			len(property.Signature) > 1024 {
			continue
		}
		out = append(out, property)
	}
	return out
}

// rollHorseJumpStrength 按 1.21.11 AbstractHorse 子类的生成属性初始化
// jump_strength：Horse/SkeletonHorse 为 0.4 + 3 个 uniform(0,0.2)，
// Donkey/Mule 为 0.5，ZombieHorse 为 0.5 + 3 个 uniform(0,1/15)。
// 非马类返回 0，不消耗随机数。
func (s *Server) rollHorseJumpStrength(kind mobKind) float64 {
	unit := func() float64 { return float64(s.nextRandom()%1_000_000) / 1_000_000 }
	switch kind {
	case mobHorse, mobSkeletonHorse:
		return 0.4 + unit()*0.2 + unit()*0.2 + unit()*0.2
	case mobDonkey, mobMule:
		return 0.5
	case mobZombieHorse:
		return 0.5 + (unit()+unit()+unit())/15
	default:
		return 0
	}
}

// addMob 生成一只指定种类的生物并把 Add Entity 广播给同维度的附近玩家。
func (s *Server) addMob(dim world.Dimension, kind mobKind, x, y, z float64) *mob {
	return s.addMobSpawn(dim, kind, x, y, z, 0, false)
}

// addMobSized 生成指定体型的生物；size<=0 时使用该种类默认体型。
func (s *Server) addMobSized(dim world.Dimension, kind mobKind, x, y, z float64, size int) *mob {
	return s.addMobSpawn(dim, kind, x, y, z, size, false)
}

// addBabyMob 生成一只强制幼年的生物（鸡蛋孵化/繁殖等确定性路径使用，
// 不经过 AgeableMob 的 5% 随机幼年判定）。
func (s *Server) addBabyMob(dim world.Dimension, kind mobKind, x, y, z float64) *mob {
	return s.addMobSpawn(dim, kind, x, y, z, 0, true)
}

// addMobSpawn 是 addMob/addMobSized/addBabyMob 的共同实现。
func (s *Server) addMobSpawn(dim world.Dimension, kind mobKind, x, y, z float64, size int, forceBaby bool) *mob {
	return s.addMobSpawnConfigured(dim, kind, x, y, z, size, forceBaby, nil)
}

// addMobSpawnConfigured 与 addMobSpawn 相同，但在构建 Add Entity 与元数据包
// 之前调用 configure。肩乘鹦鹉下肩时用它恢复被移除实体的生命、朝向、主人、
// 坐下与自定义名，确保首次同步就是最终状态。
func (s *Server) addMobSpawnConfigured(dim world.Dimension, kind mobKind, x, y, z float64, size int, forceBaby bool, configure func(*mob)) *mob {
	return s.addMobSpawnWithPandaGenes(dim, kind, x, y, z, size, forceBaby, -1, -1, configure)
}

// addPandaOffspringMob 生成一只继承父母基因的幼年熊猫。基因在 Add Entity
// 与元数据包构造前写入，避免先发随机基因再补发的中间态。
func (s *Server) addPandaOffspringMob(dim world.Dimension, x, y, z float64, main, hidden uint8) *mob {
	return s.addMobSpawnWithPandaGenes(dim, mobPanda, x, y, z, 0, true, int(main), int(hidden), nil)
}

// addMobSpawnWithPandaGenes 是 addMobSpawn 的实现；mainGene/hiddenGene 为
// 负数时按原版生成规则随机（主基因沿用既有 0–6 均匀分布，隐藏基因使用
// Panda.Gene.getRandom 的 1/16 权重表）。configure 在 Add Entity/元数据包
// 构造前执行，用于恢复肩乘鹦鹉等预配置状态。
func (s *Server) addMobSpawnWithAdmit(dim world.Dimension, kind mobKind, x, y, z float64, size int, forceBaby bool, admit func() bool) *mob {
	return s.addMobSpawnFull(dim, kind, x, y, z, size, forceBaby, -1, -1, nil, admit)
}

func (s *Server) addMobSpawnWithPandaGenes(dim world.Dimension, kind mobKind, x, y, z float64, size int, forceBaby bool, mainGene, hiddenGene int, configure func(*mob)) *mob {
	return s.addMobSpawnFull(dim, kind, x, y, z, size, forceBaby, mainGene, hiddenGene, configure, nil)
}

func (s *Server) addMobSpawnFull(dim world.Dimension, kind mobKind, x, y, z float64, size int, forceBaby bool, mainGene, hiddenGene int, configure func(*mob), admit func() bool) *mob {
	if kind >= mobKindCount {
		return nil
	}
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return nil
	}
	stats := mobKinds[kind]
	typeID, typeOK := s.mobTypeIDs[kind]
	if !typeOK {
		return nil
	}
	m := &mob{
		ID:     s.entityIDs.Add(1),
		UUID:   newEntityUUID(),
		TypeID: typeID,
		Kind:   kind,
		Dim:    dim,
		X:      x,
		Y:      y,
		Z:      z,
		Health: stats.health,
		// 末影人受伤传送的伤害基准（见 tickEndermanTeleport）：生成时同步，
		// 避免刚生成就被箭矢命中时报漏一次传送。
		PrevHealth: stats.health,
		// 方块内移动判定（甜浆果丛）以上一 tick 位置为基准，生成时先写入。
		PrevX: x,
		PrevZ: z,
		// 新建鸣骇者已经由 addMob 末尾尝试绑定心脏；从 entities.json 恢复的
		// 实体不会经过这里，保持默认 false 以便按 persisted 心脏方块重建绑定。
		CreakingSpawnChecked: kind == mobCreaking,
	}
	m.HorseJumpStrength = s.rollHorseJumpStrength(kind)
	if kind == mobZombieHorse {
		// 1.21.11 僵尸马随机速度区间 [0.175, 0.25]，由同一次随机属性派生以保持 RNG 序列稳定。
		m.HorseSpeed = 0.175 + (m.HorseJumpStrength-0.5)*0.375
	}
	if zombieFamily(kind) {
		// Zombie.randomizeReinforcementsChance：生成时把
		// spawn_reinforcements 属性随机为 0–0.1。
		m.ReinforcementChance = s.nextRandomFloat24() * 0.1
	}
	if kind == mobCopperGolem {
		// -1 对应原版 next_weather_age 的未排程哨兵，首次 tick 才写入
		// 504000–552000 tick 的随机氧化时刻。
		m.CopperWeatherAt = copperGolemWeatherAtUnset
	}
	if kind == mobMagmaCube || kind == mobSlime {
		if size <= 0 {
			size = 2
		}
		size = min(max(size, 1), 4)
		m.Size = size
		if kind == mobMagmaCube {
			m.Health = float32(size * size * 4)
		} else {
			m.Health = float32(size * size)
		}
		m.PrevHealth = m.Health
	}
	s.rollMobEquipment(m)
	if kind == mobFrog {
		m.FrogVariant = s.frogVariantAt(dim, x, z)
	}
	switch kind {
	case mobCow:
		m.CowVariant = s.farmAnimalVariantAt(dim, x, z)
	case mobPig:
		m.PigVariant = s.farmAnimalVariantAt(dim, x, z)
	case mobChicken:
		m.ChickenVariant = s.farmAnimalVariantAt(dim, x, z)
	case mobCat:
		m.CatVariant = s.catSpawnVariantAt(dim, x, z)
	case mobWolf:
		m.WolfVariant = s.wolfVariantAt(dim, x, z)
		m.WolfSoundVariant = uint8(s.nextInt(int(wolfSoundVariantCount)))
	case mobRabbit:
		m.RabbitVariant = s.rabbitVariantAt(dim, x, z)
	case mobParrot:
		m.ParrotVariant = uint8(s.nextInt(int(parrotVariantCount)))
	case mobSheep:
		m.SheepColor = s.sheepSpawnColorAt(dim, x, z)
	}
	if kind == mobAxolotl {
		// Axolotl.finalizeSpawn 的生成组数据只从 4 种非蓝色变体随机。
		m.AxolotlVariant = uint8(s.nextRandom() % 4)
	}
	if kind == mobSalmon {
		// Salmon.finalizeSpawn：small 30 / medium 50 / large 15（默认 medium）。
		roll := s.nextRandom() % 95
		switch {
		case roll < 30:
			m.SalmonVariant = 0
		case roll < 80:
			m.SalmonVariant = 1
		default:
			m.SalmonVariant = 2
		}
	}
	if fishSchoolingKind(kind) {
		m.FishSchoolSize = 1
		// FollowFlockLeaderGoal.nextStartTick：reducedTickDelay(200 + rand(200)%20)。
		m.FishSchoolNextJoinTicks = (200 + int(s.nextRandom()%200)%20 + 1) / 2
	}
	if kind == mobPanda {
		if mainGene >= 0 {
			m.PandaVariant = uint8(mainGene)
		} else {
			m.PandaVariant = uint8(s.nextRandom() % 7)
		}
		if hiddenGene >= 0 {
			m.PandaHiddenVariant = uint8(hiddenGene)
		} else {
			m.PandaHiddenVariant = pandaGeneFromRoll(s.nextRandom())
		}
	}
	if kind == mobArmorStand {
		// ArmorStand.defineSynchedData 的默认客户端 flags 为 0，六个姿态
		// 使用 DEFAULT_*_POSE（左右臂/腿不是零旋转）。
		m.ArmorStandPose = armorStandDefaultPose()
	}
	if kind == mobMannequin {
		// Mannequin.defineSynchedData 把 Avatar.DATA_PLAYER_MODE_CUSTOMISATION
		// 初始化为 ALL_LAYERS（0x7F，全部可见），主手默认右手，描述默认
		// 为官方翻译键。
		m.MannequinLayers = 0x7F
		m.MannequinMainHand = 1
		m.MannequinDescription = "entity.minecraft.mannequin.label"
	}
	if kind == mobVex {
		m.LifeTicks = 1200 // 原版 Vex 召唤后约 60 秒消失
	}
	if kind == mobCat {
		// 原版 Cat.defineSynchedData 默认项圈颜色为红色。
		m.CatCollarColor = catCollarDefaultColor
	}
	if kind == mobLlama || kind == mobTraderLlama {
		// 原版 Llama.finalizeSpawn 在生成时随机强度 1–5，库存列数
		// （getInventoryColumns）与箱子格数（3 × strength）都由它决定。
		m.LlamaStrength = 1 + int(s.nextRandom()%5)
	}
	if kind == mobAllay {
		// 生成元数据直接带上当前跳舞状态；之后由 tickMobs 在状态变化时同步。
		m.AllayDancing = s.allayDancing(m)
		m.AllayCanDuplicate = m.DuplicationCooldown <= 0
	}
	if kind == mobWarden {
		// 声波在射程内需要先蓄力 34 tick（原版 SonicBoom 的
		// TICKS_BEFORE_PLAYING_SOUND），因此生成后首枚声波同样从蓄力开始。
		m.ShootCooldown = wardenSonicBoomChargeTicks
		// WardenAi.EMERGE_DURATION = ceil(133.6) = 134 tick。
		m.WardenEmergeTicks = 134
		m.WardenSniffCooldown = 120
	}
	if kind == mobPiglin {
		// 幼年猪灵骑乘幼年疣猪兽的首次尝试延迟（原版 RIDE_START_INTERVAL
		// UniformInt(10s,40s) = 200..800 tick）。狩猎冷却在首次狩猎后写入。
		m.PiglinRideCooldown = 200 + int(s.nextInt(601))
	}
	m.AirTicks = maxPlayerAir // 原版 Mob 默认 300 tick 氧气
	if kind == mobDolphin {
		// 海豚在水下停留较久后需要上浮换气（原版水生哺乳动物 4800 tick 近似）。
		m.AirTicks = 4800
	}
	m.AirSynced = int32(m.AirTicks)
	if kind == mobChicken || kind == mobTurtle {
		// 鸡与海龟共用 EggTicks（原版两者都是 6000–12000 tick 的下蛋
		// 倒计时）；两者由 Kind 分流，互不影响。
		m.EggTicks = mobChickenEggMinTicks + s.nextInt(mobChickenEggMaxTicks-mobChickenEggMinTicks+1)
	}
	// 原版 AgeableMob.finalizeSpawn：nextFloat() < 0.05 生成幼年个体。
	if forceBaby || (stats.ageable && s.nextRandom()%20 == 0) {
		m.Baby = true
		m.AgeTicks = mobBabyGrowTicks
	}
	if kind == mobZombieNautilus {
		// ZombieNautilus.isBaby() 恒为 false，getBreedOffspring 返回 null；
		// 即使强制幼年路径也不会生成幼年僵尸鹦鹉螺。
		m.Baby = false
		m.AgeTicks = 0
	}
	// 特殊状态必须在构建生成包之前写入；同时刷新受伤传送基准，
	// 避免恢复后的第一帧被误判为“上一帧之后受伤”。
	if configure != nil {
		configure(m)
		m.PrevHealth = m.Health
	}
	if m.Kind == mobWolf {
		// 记录生命值快照：tickMobs 只在生命值变化时同步 LivingEntity health
		// （索引 9），原版客户端用它计算尾巴角度。
		m.WolfHealthSynced = m.Health
	}
	if m.Kind == mobVillager {
		// 生成包已经携带当前职业/等级；记录快照避免 tickMobs 重复广播。
		m.VillagerProfessionSynced = m.Profession
		m.VillagerLevelSynced = villagerMetadataLevel(m.TradeLevel)
	}
	// 生成包在发布到 s.mobs 前构造；发布后 tick goroutine 可能同时修改字段。
	if m.FireTicks > 0 {
		m.FireSynced = true
	}
	packets := [][]byte{protocol.EncodeAddEntity(m.ID, m.UUID, m.TypeID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch)}
	packets = append(packets, mobMetadataPackets(m)...)
	logID, logX, logY, logZ := m.ID, m.X, m.Y, m.Z
	s.entityMu.Lock()
	if admit != nil && !admit() {
		s.entityMu.Unlock()
		return nil
	}
	s.mobs[m.ID] = m
	targets := s.markTrackedNearbyLocked(dim, x, z, nil, m.ID)
	s.entityMu.Unlock()
	for _, player := range targets {
		for _, packet := range packets {
			player.tryWrite(packet)
		}
	}
	if kind == mobCreaking {
		// 鸣骇者与附近的 Creaking Heart 绑定（见 creaking_heart.go）。
		s.bindCreakingHeart(m)
	}
	slog.Debug("mob spawned", "id", logID, "kind", stats.name, "x", logX, "y", logY, "z", logZ)
	return m
}

// sendExistingEntities 把同维度中 64 格内已有的生物、掉落物、箭矢、TNT 与
// 经验球发送给新加入的玩家，并把这些实体登记进该玩家的跟踪集
// （范围外的实体在玩家靠近时由 tickEntityTracking 补发）。
func (s *Server) sendExistingEntities(player *session) error {
	if s == nil || player == nil {
		return nil
	}
	dim := player.dimensionID()
	px, _, pz, _, _ := player.playerPosition()
	s.entityMu.Lock()
	tr := s.ensureTrackerLocked(player)
	tr.suspended = false
	tr.dim = dim
	packets := make([][]byte, 0, 32)
	inRange := func(x, z float64) bool {
		return inTrackingRangeSq(px, pz, x, z, entityTrackingRangeSq)
	}
	for _, m := range s.mobs {
		if m.Dead || m.Dim != dim || !inRange(m.X, m.Z) {
			continue
		}
		tr.ids.add(m.ID)
		packets = append(packets, protocol.EncodeAddEntity(
			m.ID, m.UUID, m.TypeID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch))
		packets = append(packets, mobMetadataPackets(m)...)
	}
	if s.dragon != nil && !s.dragon.Dead && s.dragon.Dim == dim && inRange(s.dragon.X, s.dragon.Z) {
		tr.ids.add(s.dragon.ID)
		packets = append(packets, protocol.EncodeAddEntity(s.dragon.ID, s.dragon.UUID, s.dragonTypeID,
			s.dragon.X, s.dragon.Y, s.dragon.Z, 0, 0, 0, s.dragon.Yaw, 0))
	}
	for _, frame := range s.frames {
		if frame.Dim != dim || !inRange(frame.X, frame.Z) {
			continue
		}
		tr.ids.add(frame.ID)
		packets = append(packets, s.framePackets(frame)...)
	}
	for _, display := range s.displays {
		if display.Dim != dim || !inRange(display.X, display.Z) {
			continue
		}
		tr.ids.add(display.ID)
		packets = append(packets, s.displayPackets(display)...)
	}
	for _, e := range s.items {
		if e.Dim != dim || !inRange(e.X, e.Z) {
			continue
		}
		tr.ids.add(e.ID)
		packets = append(packets,
			protocol.EncodeAddEntity(e.ID, e.UUID, s.itemTypeID, e.X, e.Y, e.Z, e.VelX, e.VelY, e.VelZ, 0, 0),
			protocol.EncodeEntityMetadataItem(e.ID, e.Stack.AppendSlot(nil)),
		)
	}
	if s.arrowsEnabled {
		for _, a := range s.arrows {
			if a.Dim != dim || !inRange(a.X, a.Z) {
				continue
			}
			tr.ids.add(a.ID)
			packets = append(packets, s.arrowAddEntityPacket(a))
			packets = append(packets, s.arrowMetadataPackets(a)...)
		}
	}
	if s.tntsEnabled {
		for _, t := range s.tnts {
			if t.Dim != dim || !inRange(t.X, t.Z) {
				continue
			}
			tr.ids.add(t.ID)
			packets = append(packets,
				protocol.EncodeAddEntity(t.ID, t.UUID, s.tntTypeID, t.X, t.Y, t.Z, t.VelX, t.VelY, t.VelZ, 0, 0),
				protocol.EncodeEntityMetadataVarInt(t.ID, 8, int32(t.Fuse)),
				protocol.EncodeEntityMetadataBlockState(t.ID, 9, int32(tntBlockState())),
			)
		}
	}
	if s.xpOrbsEnabled {
		for _, o := range s.xpOrbs {
			if o.Dim != dim || !inRange(o.X, o.Z) {
				continue
			}
			tr.ids.add(o.ID)
			packets = append(packets,
				protocol.EncodeAddEntity(o.ID, o.UUID, s.xpOrbTypeID, o.X, o.Y, o.Z, o.VelX, o.VelY, o.VelZ, 0, 0),
				protocol.EncodeEntityMetadataVarInt(o.ID, protocol.EntityMetadataXPValueIndex, o.Value),
			)
		}
	}
	s.entityMu.Unlock()
	for _, packet := range packets {
		if err := player.writePacket(packet); err != nil {
			return err
		}
	}
	return nil
}

// handleAttack 处理玩家攻击实体（Interact 包的 attack 动作）。
func (s *Server) handleAttack(player *session, targetID int32) {
	if s == nil || player == nil || player.isDead() {
		return
	}
	if player.gameModeID() == uint8(config.GameModeSpectator) {
		return // 旁观模式不能攻击。
	}
	px, py, pz, _, _ := player.playerPosition()

	if s.tryAttackInteraction(player, targetID) {
		return
	}
	// Mannequin 继承 Avatar → LivingEntity（不是 ArmorStand），没有覆写
	// hurtServer；攻击必须进入下面的生命/死亡/掉落路径，而不是被吞掉。
	if s.tryAttackItemFrame(player, targetID) {
		return
	}
	if s.tryAttackPainting(player, targetID) {
		return
	}
	if s.tryAttackVehicle(player, targetID) {
		return
	}
	if s.tryAttackDragonCrystal(player, targetID) {
		return
	}

	s.entityMu.Lock()
	if s.dragon != nil && s.dragon.ID == targetID {
		dragon := s.dragon
		dragonDim := dragon.Dim
		part, hit := dragonAttackPart(player, dragon)
		s.entityMu.Unlock()
		if dragonDim != player.dimensionID() || !hit {
			return
		}
		damage := dragonPartDamage(part, playerMeleeDamage(player))
		if damage <= 0 {
			return
		}
		s.damageDragon(player, dragon, damage)
		return
	}
	m := s.mobs[targetID]
	if m == nil || m.Dead {
		s.entityMu.Unlock()
		// 目标不是生物：可能是其他玩家实体（玩家间战斗）。
		s.handlePlayerAttack(player, targetID, px, py, pz)
		return
	}
	if m.Dim != player.dimensionID() {
		s.entityMu.Unlock()
		return // 不同维度：忽略。
	}
	if !attackInReach(player, px, py, pz, m.X, m.Y, m.Z) {
		s.entityMu.Unlock()
		return // 超出攻击距离：丢弃本次攻击（不产生伤害/击退/耐久损耗）。
	}
	if !attackPathClear(s.worldFor(m.Dim), px, py+mobEyeHeight, pz, m.X, m.Y+mobEyeHeight, m.Z) {
		s.entityMu.Unlock()
		return // 隔墙攻击：忽略。
	}
	if m.HurtCooldown > 0 {
		s.entityMu.Unlock()
		return // 受击无敌帧内：忽略。
	}
	if m.Invulnerable {
		s.entityMu.Unlock()
		return
	}
	// 原版 Allay.hurtServer 对 liked_player 的伤害直接返回 false：不扣血、
	// 不触发受击动画/无敌帧。只覆盖玩家近战路径；投掷物路径仍按箭矢结算。
	if m.Kind == mobAllay && allayIsLikedPlayer(m, player) {
		s.entityMu.Unlock()
		return
	}
	if m.Kind == mobArmorStand {
		// ArmorStand.hurtServer 不走生命值路径：can_break_armor_stand 来源
		// 首次命中即破坏，5 tick 内的重复命中只晃动；创造模式直接移除且
		// 不掉落。隐形或 Marker 盔甲架免疫。
		player.lastAttackEntityID.Store(m.ID)
		player.lastAttackAt.Store(s.worldAge.Load())
		var packets [][]byte
		destroyed := false
		creative := player.gameModeID() == uint8(config.GameModeCreative)
		if !m.ArmorStandInvisible && m.ArmorStandFlags&armorStandFlagMarker == 0 {
			now := s.worldAge.Load()
			if !creative && m.ArmorStandLastHit != 0 && now-m.ArmorStandLastHit <= 5 {
				packets = s.armorStandWobbleLocked(m)
			} else {
				packets = s.breakArmorStandLocked(m, !creative, !creative)
				m.ArmorStandLastHit = now
				destroyed = true
			}
		}
		x, y, z, dim := m.X, m.Y, m.Z, m.Dim
		s.entityMu.Unlock()
		for _, packet := range packets {
			s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
		}
		if destroyed {
			s.bloomSculkCatalyst(dim, x, y, z, 0)
		}
		return
	}
	if m.Kind == mobCreaking && m.HasHeart {
		// 鸣骇者本体不掉血，伤害转嫁给心脏（创造模式不转嫁，保留原有的
		// “创造模式下鸣骇者免伤”可观察行为）；旁观模式已在函数开头拦截。
		creakingID := m.ID
		creative := player.gameModeID() == uint8(config.GameModeCreative)
		s.entityMu.Unlock()
		if creative {
			return
		}
		if s.damageCreakingViaHeart(creakingID, playerMeleeDamage(player)) {
			return
		}
		// 绑定表在检查后失效：重新锁定并按普通伤害继续，避免“免伤悬挂”。
		s.entityMu.Lock()
		m = s.mobs[targetID]
		if m == nil || m.Dead || m.HasHeart || m.Dim != player.dimensionID() ||
			!attackInReach(player, px, py, pz, m.X, m.Y, m.Z) ||
			!attackPathClear(s.worldFor(m.Dim), px, py+mobEyeHeight, pz, m.X, m.Y+mobEyeHeight, m.Z) ||
			m.HurtCooldown > 0 || m.Invulnerable {
			s.entityMu.Unlock()
			return
		}
	}
	player.lastAttackEntityID.Store(m.ID)
	player.lastAttackAt.Store(s.worldAge.Load())
	// 主手武器的 attack_damage 修饰符来自装备快照；攻击前刷新一次，保证
	// 拾取/切换后的第一击就使用正确数值。
	player.refreshEquipmentSnapshot()
	held := player.inventory.Get(player.selectedHotbarSlot())
	// 攻击冷却蓄力（原版 Player.attack）：基础伤害按 0.2 + h²·0.8 缩放，
	// 附魔伤害加成按 h 缩放，未满 90% 蓄力不能触发暴击/横扫。
	charge := player.attackStrengthScale(held)
	player.resetAttackCharge()
	baseDamage := playerMeleeDamage(player)
	damage := baseDamage * (0.2 + charge*charge*0.8)
	// 重锤下落攻击：按落距追加额外伤害（数值口径见 combat_items.go 的重锤常量；
	// 原版下落加成同样受蓄力缩放，因为它在基础伤害计算之后叠加）。
	smashFall := player.maceSmashFallDistance(held, py)
	if smashFall > 0 {
		damage += maceSmashBonusDamage(smashFall) * (0.2 + charge*charge*0.8)
	}
	// 跳跃暴击：蓄力 > 90% 且下落中攻击造成 1.5 倍伤害（与原版一致）。
	crit := charge > attackChargeCritThreshold && player.isFalling()
	if crit {
		damage *= playerCritMultiplier
	}
	// 锋利/亡灵杀手/节肢杀手（数值展开自 1.21.11 附魔数据），按蓄力缩放。
	damage += s.meleeEnchantDamage(held, m) * charge
	// 蜷缩中的犰狳按原版 Armadillo.hurt 把伤害变为 (amount-1)/2；
	// 减到 0 时不再进入受击结算（LivingEntity.hurt 对 <=0 返回 false）。
	if m.Kind == mobArmadillo && m.ArmadilloState != armadilloIdle {
		damage = armadilloReducedDamage(m, damage)
		if damage <= 0 {
			s.entityMu.Unlock()
			return
		}
	}
	m.HurtCooldown = mobHurtCooldownTicks
	if m.Kind == mobVillager {
		m.VillagerSleeping = false
	}
	// 横扫判定必须使用主目标受击（击退前）的位置。
	centerX, centerY, centerZ := m.X, m.Y, m.Z
	var packets [][]byte
	// 狼铠：原版 Wolf.actuallyHurt 完全吸收伤害（生命值不变），改为消耗铠甲耐久。
	armorAbsorbed := s.absorbWolfArmorDamage(m, damage, s.playerAttackDamageTypeID, &packets)
	if armorAbsorbed {
		damage = 0
	} else {
		damage = applyMobBodyArmorReduction(m, damage, s.playerAttackDamageTypeID)
	}
	// Wither 半血后的护甲阶段按倍率减伤。
	damage *= mobDamageMultiplier(m)
	if !finiteFloat(float64(damage)) || damage < 0 {
		s.entityMu.Unlock()
		return
	}
	m.Health -= damage
	// 玩家攻击村民时写入 MINOR_NEGATIVE gossip；下一次 tickMobs 检查村庄条件。
	if m.Kind == mobVillager {
		s.recordVillagerHurtGossipLocked(m, playerGossipKey(player), player.name)
	}
	// 狼的生命值随伤害变化，玩家近战路径同样立即同步；原版客户端据此
	// 更新生命条与尾巴角度。
	if m.Kind == mobWolf && m.Health > 0 {
		if packet := wolfHealthUpdateLocked(m); packet != nil {
			packets = append(packets, packet)
		}
	}
	// 荆棘：被近战攻击的生物按护甲上的荆棘等级概率把伤害反弹给攻击者
	// （原版 post_attack；反弹在解锁后结算，用 minecraft:thorns 伤害类型）。
	thornsReflect, thornsPackets := s.mobThornsReflectWithPackets(m)
	packets = append(packets, thornsPackets...)
	// 守卫者/远古守卫者的尖刺：被近战命中时反弹 2 点伤害（既有近似）。
	var spikeReflect float32
	if m.Kind == mobGuardian || m.Kind == mobElderGuardian {
		spikeReflect = 2
	}
	kind := m.Kind
	if kind == mobPhantom && !m.Dead {
		m.PanicTicks = mobPanicTicks
		m.PanicX, m.PanicZ = px, pz
	}
	m.HurtByName = player.name
	m.HurtByTicks = 200 // 10 秒仇恨窗口；原版 HurtByTargetGoal 持续到目标失效。
	if kind == mobZombieNautilus {
		// NautilusAi.ANGER_DURATION=400：受伤后把攻击者写入 ANGRY_AT 20 秒。
		// 玩家是最新攻击者时清除旧的生物仇恨，保持 setAngerTarget 的覆盖语义。
		m.HurtByMobID = 0
		m.HurtByMobTicks = 0
		m.HurtByTicks = f23ZNautilusAngerTicks
	}
	// 僵尸增援（Zombie.hurtServer/summonReinforcements）：锁内只排队，
	// 解锁后再生成实体，避免 addMob 重入 entityMu。群体仇恨与增援判定
	// 都由 alertZombieGroupWithReinforcementLocked 完成。
	reinforcements := s.alertZombieGroupWithReinforcementLocked(m, player.name)
	s.alertPolarBearParentsLocked(m, player.name)
	// 被动生物受击后逃跑（原版 PanicGoal 由 getLastHurtByMob 触发）。
	if mobKinds[kind].passive && len(m.MobPassengers) == 0 {
		m.PanicTicks = mobPanicTicks
		m.PanicX, m.PanicZ = px, pz
	}
	m.Yaw = float32(math.Atan2(-(px-m.X), pz-m.Z) * 180 / math.Pi)
	position := [3]float64{m.X, m.Y + 1, m.Z}
	packets = append(packets,
		protocol.EncodeHurtAnimation(m.ID, m.Yaw),
		protocol.EncodeDamageEvent(m.ID, s.playerAttackDamageTypeID, player.entityID, player.entityID, &position),
	)
	// 被狼铠吸收时原版不发出生物受击音效（改用 wolf armor 音效，由
	// absorbWolfArmorDamage 追加）。
	if !armorAbsorbed {
		packets = append(packets, protocol.EncodeEntitySoundEffect(
			s.mobHurtSound(kind), protocol.SoundCategoryHostile, m.ID, 1, 1, 0))
	}
	died := m.Health <= 0
	if !died && damage > 0 {
		// 玩家近战在伤害结算点直接触发 Axolotl.hurtServer 的装死判定；
		// 其他伤害源由 tickAxolotlPlayDead 的生命值下降检测覆盖。
		if packet := s.tryEnterAxolotlPlayDead(m, damage, m.Health+damage); packet != nil {
			packets = append(packets, packet)
		}
	}
	// 犰狳被生物/玩家近战击中时刷新危险记忆并进入 rolling（原版
	// Armadillo.actuallyHurt 的 gT 调用）；死亡时不再广播状态变化。
	if !died {
		if packet := s.armadilloAlarmLocked(m); packet != nil {
			packets = append(packets, packet)
		}
	}
	// 猪灵受击后激怒（原版猪灵未被激怒时保持中立）。
	if mobNeutralUntilProvoked(kind) || kind == mobSpider {
		m.Angry = true
		if kind == mobZombifiedPiglin || kind == mobPiglin || kind == mobWolf {
			s.alertPiglinGroupToAttackerLocked(m, kind, player.name)
		}
	}
	// 末影人受击：激怒并随机传送（近似原版；未死亡时）。
	if kind == mobWarden {
		m.WardenAnger = 150
	}
	if kind == mobEnderman {
		m.Angry = true
		if !died && s.teleportEnderman(m) {
			packets = append(packets,
				protocol.EncodeEntityPositionSync(m.ID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch, true),
				protocol.EncodeEntitySoundEffect(s.soundEndermanTeleport,
					protocol.SoundCategoryHostile, m.ID, 1, 1, 0))
		}
		// 近战传送已在此结算：同步生命值基准，避免 tickMobs 的受伤传送
		// 判定（见 tickEndermanTeleport）重复传送一次。
		m.PrevHealth = m.Health
	}
	// 潜影贝受击后会尝试传送到附近的可站立位置（原版 Shulker#teleportSomewhere）；
	// 冷却与尝试次数见 shulker.go。
	if kind == mobShulker && !died {
		if s.tryShulkerTeleport(m) {
			packets = append(packets, protocol.EncodeEntityPositionSync(m.ID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch, true))
		}
	}
	if died {
		if kind == mobVillager {
			s.recordVillagerMurderGossipLocked(m, playerGossipKey(player), player.name)
		}
		m.Health = 0
		m.Dead = true
		m.DeadTicks = 0
		s.detachDeadMobPassengerLocked(m)
		packets = append(packets,
			protocol.EncodeEntityEvent(m.ID, protocol.EntityEventDeath),
			protocol.EncodeEntitySoundEffect(s.mobDeathSound(kind), protocol.SoundCategoryHostile, m.ID, 1, 1, 0),
		)
	} else {
		// 火焰附加：点燃 4 秒×等级（原版 post_attack ignite 效果）。
		if level := enchantLevel(held, enchants().fireAspect); level > 0 {
			if ticks := int(level) * 4 * 20; m.FireTicks < ticks {
				m.FireTicks = ticks
			}
		}
		// 击退：基础 0.4 格，每级 +0.5 格；重锤下落攻击在基础击退之上再追加
		// 一段更强的水平击退（落距大于 5 格时更强），并把命中点周围的生物
		// 一起推开。
		knockback := mobKnockback + 0.5*float64(enchantLevel(held, enchants().knockback))
		if smashFall > 0 {
			knockback += maceSmashKnockbackDistance(smashFall)
		}
		if packet := s.knockbackMob(m, px, pz, knockback); packet != nil {
			// 未死亡：沿攻击者反方向击退一小段。
			packets = append(packets, packet)
		}
		if smashFall > 0 {
			packets = append(packets, s.maceSmashKnockbackNearby(m, centerX, centerZ, smashFall)...)
		}
	}
	x, y, z := m.X, m.Y, m.Z
	dim := m.Dim
	baby := m.Baby
	s.entityMu.Unlock()

	s.spawnZombieReinforcements(reinforcements)
	for _, packet := range packets {
		s.broadcastToNearby(dim, packet, x, z, s.playerSnapshot())
	}
	// 荆棘反弹：伤害类型是 minecraft:thorns，因此不会再次触发荆棘。
	if thornsReflect > 0 {
		position := [3]float64{x, y, z}
		s.damagePlayer(player, thornsReflect, mobKinds[kind].name, m.ID, thornsDamageTypeID(), &position)
	}
	if spikeReflect > 0 {
		position := [3]float64{x, y, z}
		s.damagePlayer(player, spikeReflect, mobKinds[kind].name, m.ID, s.mobAttackDamageTypeID, &position)
	}
	// 重锤下落攻击命中后重置下落起点（原版把 fallDistance 归零）：命中前
	// 累计的摔落伤害不再结算，之后继续下落从当前高度重新累计。
	if smashFall > 0 {
		player.resetFallForSmash(py)
	}
	// 横扫：剑、蓄力 > 90%、着地、非疾跑且未暴击时对主目标周围生物造成
	// 横扫伤害；判定中心必须使用主目标受击（击退前）的位置。
	s.applySweepAttack(player, held, dim, m.ID, centerX, centerY, centerZ, px, pz, baseDamage, charge, crit)
	// 攻击消耗疲劳度（与原版一致）。
	player.addExhaustion(playerExhaustionAttack)
	advancementTriggerPlayerHurtEntity(s, player, mobKinds[kind].name, "minecraft:player", false)
	if died {
		slog.Info("mob killed", "id", m.ID, "player", player.name)
		s.incrementScoreboardCriteria(player.name, "totalKillCount", 1)
		// 原版 Player.awardKillScore 按受害实体类型累加 killed 统计。
		s.awardPlayerStat(player, scoreboardStatKilled, mobKinds[kind].name, 1)
		// 直接近战击杀：在 entityMu 之外授予击杀进度条件（环境伤害与
		// 投射物致死不走这里）。
		advancementTriggerKillEntity(s, player, mobKinds[kind].name)
		sculkConsumed := s.dropMobLoot(kind, dim, x, y, z, lootingLevel(held), baby, true)
		// 与原版一致：击杀经验以经验球形式掉落（玩家靠近后拾取）。幽匿
		// 催化剂 bloom 已把经验转换成 sculk charge 时不再掉落经验球。
		if sculkConsumed {
			advancementTriggerKillMobNearSculkCatalyst(s, player, mobKinds[kind].name)
		} else if s.rules.doMobLoot.Load() {
			s.spawnXPOrbs(dim, x, y+0.5, z, mobKinds[kind].experience)
		}
	}
}

// applySweepAttack 实现横扫之刃：对主目标周围 1×0.25×1 范围内的其他生物
// playerMeleeDamage 返回玩家近战基础伤害，即原版 attack_damage 属性值
// （玩家基础 1 + 主手武器的 attack_damage 修饰符）叠加力量/虚弱效果
// （原版 MobEffects.STRENGTH +3/级、WEAKNESS -4/级，最低 0）。
func playerMeleeDamage(player *session) float32 {
	damage := float32(player.attributeValue(attrAttackDamage))
	if level := player.effectLevel(registry.MobEffectStrength); level > 0 {
		damage += 3 * float32(level)
	}
	if level := player.effectLevel(registry.MobEffectWeakness); level > 0 {
		damage -= 4 * float32(level)
	}
	if damage < 0 {
		return 0
	}
	return damage
}

// applySweepAttack 实现原版 Player.attack 的横扫伤害（doSweepAttack）：
//
//   - 触发条件：手持剑、蓄力 > 90%、着地、未疾跑、未暴击；
//   - 范围：主目标受击前碰撞盒向外膨胀 1.0 × 0.25 × 1.0 格内的其他生物；
//   - 伤害 = (1 + 基础攻击力 × sweeping_damage_ratio) × 蓄力，其中
//     sweeping_damage_ratio = level/(level+1)（未附魔为 0，即 1 点基础横扫伤害）；
//   - 附带 0.5 倍普通击退。
//
// targetX/targetY/targetZ 必须是主目标受击（击退前）的位置。
func (s *Server) applySweepAttack(player *session, held item.Stack, dim world.Dimension, targetID int32,
	targetX, targetY, targetZ, px, pz float64, baseDamage, charge float32, crit bool) {
	if crit || player.isFalling() || player.sprintingStatus() {
		return
	}
	if charge <= attackChargeCritThreshold {
		return
	}
	if name, ok := registry.ItemName(held.ItemID); !ok || !isSwordItemName(name) {
		return
	}
	level := enchantLevel(held, enchants().sweepingEdge)
	ratio := float32(0)
	if level > 0 {
		ratio = float32(level) / float32(level+1)
	}
	damage := (1 + baseDamage*ratio) * charge
	if !finiteFloat(float64(damage)) || damage <= 0 {
		return
	}
	type sweepResult struct {
		kind    mobKind
		packets [][]byte
		drop    bool
		baby    bool
	}
	var results []sweepResult
	s.entityMu.Lock()
	for _, other := range s.mobs {
		if other.ID == targetID || other.Dead || other.Dim != dim {
			continue
		}
		// liked_player 的 Allay 对该玩家的横扫伤害同样被 hurtServer 拒绝。
		if other.Kind == mobAllay && allayIsLikedPlayer(other, player) {
			continue
		}
		// 原版以目标碰撞盒 outward 1.0 × 0.25 × 1.0 判定（AABB.inflate 后
		// intersects），gmcs 用生物中心点与同样的膨胀范围比较。
		if math.Abs(other.X-targetX) > 1.0 || math.Abs(other.Z-targetZ) > 1.0 || math.Abs(other.Y-targetY) > 1.25 {
			continue
		}
		env := mobEnvironment{dim: other.Dim, kind: other.Kind, x: other.X, z: other.Z}
		if !s.damageMob(other, damage, s.playerAttackDamageTypeID, &env) {
			continue
		}
		if !other.Dead {
			if packet := s.knockbackMob(other, px, pz, mobKnockback*0.5); packet != nil {
				env.packets = append(env.packets, packet)
			}
		}
		results = append(results, sweepResult{kind: other.Kind, packets: env.packets, drop: env.drop, baby: other.Baby})
	}
	s.entityMu.Unlock()
	for _, entry := range results {
		for _, packet := range entry.packets {
			s.broadcastToNearby(dim, packet, targetX, targetZ, s.playerSnapshot())
		}
		if entry.drop {
			if s.dropMobLoot(entry.kind, dim, targetX, targetY, targetZ, 0, entry.baby, true) {
				advancementTriggerKillMobNearSculkCatalyst(s, player, mobKinds[entry.kind].name)
			}
			s.incrementScoreboardCriteria(player.name, "totalKillCount", 1)
			// 原版 Player.awardKillScore 按受害者实体类型累加 killed 统计。
			s.awardPlayerStat(player, scoreboardStatKilled, mobKinds[entry.kind].name, 1)
		}
	}
}

// snifferState 对应原版 Sniffer.State 中 gmcs 实际实现的三个状态。
// 原版还会经过 SEARCHING 与 FEELING_HAPPY；gmcs 把 SEARCHING 并入
// 嗅探（原地不动）并把 FEELING_HAPPY 并入空闲，只保留可验证的
// “空闲 → 嗅探 → 挖掘 → 掉落 → 冷却”循环。
type snifferState uint8

const (
	// snifferIdling 是等待下一次嗅探的游荡状态，也是新建嗅探兽的初始状态。
	snifferIdling snifferState = iota
	// snifferSniffing 是嗅探动画状态，生物原地不动。
	snifferSniffing
	// snifferDigging 是挖掘动画状态，动画结束时掉落一次战利品。
	snifferDigging
)

// 嗅探兽（Sniffer）挖掘循环的时长。gmcs 没有本地原版数据 dump，以下
// 数值按公开资料近似取值（嗅探/挖掘动画约 3 秒、挖掘冷却约 8 分钟），
// 未与官方 1.21.11 逐 tick 核对；掉落语义与冷却门槛不依赖精确时长。
const (
	// snifferSniffTicks 是嗅探动画时长（近似：3 秒）。
	snifferSniffTicks = 60
	// snifferDigTicks 是挖掘动画时长（近似：3 秒），挖掘完成时掉落。
	snifferDigTicks = 60
	// snifferDigCooldownTicks 是挖掘后的冷却（近似：9600 tick / 8 分钟）。
	snifferDigCooldownTicks = 9600
	// snifferDiggableTag 是挖掘所需的方块标签：草方块/泥土/砂土/灰化土/
	// 缠根泥土/苔藓块/泥巴/红树林根泥/苍白苔藓块。
	snifferDiggableTag = "minecraft:sniffer_diggable_block"
)

// snifferCanDig 报告嗅探兽脚下的方块是否属于原版 sniffer_diggable_block
// 标签（原版 Sniffer.canDig 的方块条件）。
func snifferCanDig(w *world.World, m *mob) bool {
	if w == nil {
		return false
	}
	below := w.BlockAtNoLoad(int(math.Floor(m.X)), int(math.Floor(m.Y))-1, int(math.Floor(m.Z)))
	return registry.BlockTagContains(snifferDiggableTag, below)
}

// snifferDigLootItem 掷一次挖掘战利品。原版 gameplay/sniffer_digging
// 战利品表只有 torchflower_seeds 与 pitcher_pod 两条条目、权重同为 1，
// 因此这里等价于等概率二选一。
func (s *Server) snifferDigLootItem() string {
	if s.nextRandom()%2 == 0 {
		return "minecraft:torchflower_seeds"
	}
	return "minecraft:pitcher_pod"
}

// tickSniffer 推进嗅探兽的嗅探/挖掘循环，返回 true 表示本 tick 原地不动
// （嗅探或挖掘动画中）。返回 false 时调用方按普通被动生物继续游荡/逃跑。
// 调用方必须持有 entityMu；掉落物只排队到 digs，由解锁后结算。
// gmcs 没有发送 Sniffer 的状态元数据与挖掘音效，客户端看不到挖掘动画；
// 这里只保证服务端行为（停步、动画时长、掉落与冷却）。
func (s *Server) tickSniffer(w *world.World, m *mob, digs *[]pendingSnifferDig) bool {
	if m.PanicTicks > 0 {
		// 受击逃跑会打断当前嗅探/挖掘（原版 Sniffer 受伤后停止当前动画）。
		m.snifferState().State = snifferIdling
		m.snifferState().Ticks = 0
		return false
	}
	switch m.snifferState().State {
	case snifferSniffing:
		if m.snifferState().Ticks > 0 {
			m.snifferState().Ticks--
			return true
		}
		if !snifferCanDig(w, m) {
			// 嗅探结束时脚下已不是可挖掘方块：放弃本次挖掘，不消耗冷却。
			m.snifferState().State = snifferIdling
			return false
		}
		m.snifferState().State = snifferDigging
		m.snifferState().Ticks = snifferDigTicks
		return true
	case snifferDigging:
		if m.snifferState().Ticks > 0 {
			m.snifferState().Ticks--
			return true
		}
		*digs = append(*digs, pendingSnifferDig{
			dim: m.Dim, x: m.X, y: m.Y, z: m.Z, item: s.snifferDigLootItem(),
		})
		m.snifferState().State = snifferIdling
		m.snifferState().Ticks = 0
		m.snifferState().Cooldown = snifferDigCooldownTicks
		return true
	default: // snifferIdling
		if m.snifferState().Cooldown > 0 {
			m.snifferState().Cooldown--
			return false
		}
		if !snifferCanDig(w, m) {
			return false
		}
		m.snifferState().State = snifferSniffing
		m.snifferState().Ticks = snifferSniffTicks
		return true
	}
}

// mobHurtSound/mobDeathSound 返回受击/死亡音效 ID（缺失时回退到僵尸音效）。
func (s *Server) mobHurtSound(kind mobKind) int32 {
	if id, ok := s.mobHurtSounds[kind]; ok {
		return id
	}
	return s.soundMobHurt
}

func (s *Server) mobDeathSound(kind mobKind) int32 {
	if id, ok := s.mobDeathSounds[kind]; ok {
		return id
	}
	return s.soundMobDeath
}

// lootingExtra 返回抢夺附魔的额外掉落数量（原版
// enchanted_count_increase 的 uniform 0..等级）。
func (s *Server) lootingExtra(level int32) int32 {
	if level <= 0 {
		return 0
	}
	return int32(s.nextRandom() % (uint64(level) + 1))
}

// spawnPlayerHead 在充能苦力怕炸死玩家时生成带 minecraft:profile 组件的
// 玩家头颅：包含名称、UUID 与完整皮肤属性列表（原版 ResolvableProfile）。
func (s *Server) spawnPlayerHead(dim world.Dimension, x, y, z float64, player *session) {
	stack, err := item.FromName("minecraft:player_head", 1)
	if err != nil {
		return
	}
	if player != nil {
		properties := make([]item.ProfileProperty, 0, len(player.profileProperties))
		for _, property := range player.profileProperties {
			properties = append(properties, item.ProfileProperty{
				Name: property.Name, Value: property.Value, Signature: property.Signature,
			})
		}
		stack = stack.WithPlayerProfile(item.PlayerProfile{
			Name: player.name, UUID: player.uuid, Properties: properties,
		})
	}
	s.spawnMobLootStack(dim, stack, x, y, z)
}

// spawnMobLootItem 在生物死亡位置生成一件掉落物（带随机水平速度）。
func (s *Server) spawnMobLootItem(dim world.Dimension, x, y, z float64, name string, count int32) {
	if count <= 0 {
		return
	}
	stack, err := item.FromName(name, count)
	if err != nil {
		return
	}
	s.spawnMobLootStack(dim, stack, x, y, z)
}

// spawnMobLootStack 在生物死亡位置生成一个掉落物堆栈（带随机水平速度）。
func (s *Server) spawnMobLootStack(dim world.Dimension, stack item.Stack, x, y, z float64) {
	vx := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
	vz := (float64(s.nextRandom()%1000)/1000 - 0.5) * 0.2
	s.spawnItem(dim, stack, x, y+0.5, z, vx, 0.2, vz, mobDropPickupDelay)
}

// chargedCreeperHead 返回被充能苦力怕炸死的生物对应的头颅；
// 原版由 Creeper.killedEntity 查询 charged_creeper/root 掉落表。
func chargedCreeperHead(kind mobKind) string {
	switch kind {
	case mobZombie:
		return "minecraft:zombie_head"
	case mobSkeleton:
		return "minecraft:skeleton_skull"
	case mobCreeper:
		return "minecraft:creeper_head"
	case mobWitherSkeleton:
		return "minecraft:wither_skeleton_skull"
	case mobPiglin:
		return "minecraft:piglin_head"
	}
	return ""
}

// dropMobLoot 生成生物的掉落物（与原版大致一致：0–2 个常规掉落；
// 僵尸的稀有掉落铁锭/胡萝卜/土豆概率 2.5% + 1%×抢夺等级；
// 蜘蛛 1/3 掉落蜘蛛眼）。抢夺等级附加在原版掉落表上：
// 常规掉落 + uniform(0..等级)，蜘蛛眼同样附加。playerKill 用于原版
// “killed_by_player”条件的掉落（湿海绵、金锭、潮汐纹饰模板）。
//
// 数据包为 minecraft:entities/<mob> 注册了战利品表时，该表完全替代
// 下方的硬编码掉落；没有表时保持硬编码行为不变。表在首次查询时惰性加载。
//
// 返回值报告死亡位置 8 格内是否存在幽匿催化剂：存在时死亡经验已转换为
// sculk charge（原版 SculkCatalystBlockEntity 监听 ENTITY_DIE 后调用
// LivingEntity.skipDropExperience），调用方不应再生成经验球。
func (s *Server) dropMobLoot(kind mobKind, dim world.Dimension, x, y, z float64, looting int32, baby bool, playerKill bool) bool {
	sculkConsumed := s.bloomSculkCatalyst(dim, x, y, z, sculkCatalystChargeForMob(kind, baby))
	if !s.rules.doMobLoot.Load() {
		return sculkConsumed
	}
	spawn := func(name string, count int32) {
		s.spawnMobLootItem(dim, x, y, z, name, count)
	}
	// 原版动物战利品表带 is_baby 条件：幼年 Animal 不掉落物品。
	if baby && mobVanillaCategoryOf(kind) == vanillaMobCreature {
		return sculkConsumed
	}
	// 数据包注册了该生物的实体战利品表时，用它抽取的结果完全替代下方的
	// 硬编码掉落；没有表时保持 switch 的原有行为。
	s.ensureLootTablesLoaded()
	if table, found := s.lootTableByID(mobLootTableID(mobKinds[kind].name)); found {
		for _, stack := range rollLootTable(s, table, lootRollContext{
			KilledByPlayer: playerKill,
			Luck:           looting,
		}) {
			s.spawnMobLootStack(dim, stack, x, y, z)
		}
		return sculkConsumed
	}
	switch kind {
	case mobDrowned:
		spawn("minecraft:rotten_flesh", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		if s.nextRandom()%100 < uint64(11+2*looting) {
			spawn("minecraft:copper_ingot", 1)
		}
	case mobHusk:
		spawn("minecraft:rotten_flesh", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobZombieHorse:
		// 1.21.11 僵尸马击杀掉落 2–3 腐肉（含抢夺加成）。
		spawn("minecraft:rotten_flesh", 2+int32(s.nextRandom()%2)+s.lootingExtra(looting))
	case mobCamelHusk:
		spawn("minecraft:rotten_flesh", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobCreaking:
		// 原版 Creaking 不产生普通战利品。
	case mobParched:
		spawn("minecraft:bone", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:arrow", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		// 玩家击杀：0–1 支虚弱药箭；抢夺每级增加 0–1 支，上限 1
		// （entities/parched.json 的 enchanted_count_increase limit=1）。
		if playerKill {
			count := int32(s.nextRandom()%2) + min(s.lootingExtra(looting), int32(1))
			if count > 0 {
				if id, err := registry.ItemID("minecraft:tipped_arrow"); err == nil {
					s.spawnMobLootStack(dim, item.Stack{ItemID: id, Count: count, PotionID: registry.PotionWeakness + 1}, x, y, z)
				}
			}
		}
	case mobZombieNautilus:
		// entities/zombie_nautilus.json：只在该生物被玩家击杀时掉落 0–3 个
		// 腐肉，抢夺每级再增加 0–1。普通鹦鹉螺的 5% 鹦鹉螺壳表不适用于
		// 僵尸鹦鹉螺。
		if playerKill {
			spawn("minecraft:rotten_flesh", int32(s.nextRandom()%4)+s.lootingExtra(looting))
		}
	case mobIllusioner:
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:emerald", 1)
		}
	case mobZombieVillager:
		spawn("minecraft:rotten_flesh", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobZombie:
		spawn("minecraft:rotten_flesh", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		// 原版 random_chance_with_enchanted_bonus：0.025 + 0.01×等级。
		if s.nextRandom()%1000 < uint64(25+10*looting) {
			rare := []string{"minecraft:iron_ingot", "minecraft:carrot", "minecraft:potato"}
			spawn(rare[s.nextRandom()%uint64(len(rare))], 1)
		}
	case mobStray:
		spawn("minecraft:bone", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:arrow", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobSkeleton:
		spawn("minecraft:bone", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:arrow", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobCreeper:
		spawn("minecraft:gunpowder", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobCaveSpider:
		spawn("minecraft:string", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		if s.nextRandom()%3 == 0 {
			spawn("minecraft:spider_eye", 1+s.lootingExtra(looting))
		}
	case mobSpider:
		spawn("minecraft:string", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		if s.nextRandom()%3 == 0 {
			spawn("minecraft:spider_eye", 1+s.lootingExtra(looting))
		}
	case mobEnderman:
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:ender_pearl", 1)
		}
	case mobCow:
		spawn("minecraft:leather", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:beef", 1+int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobPig:
		spawn("minecraft:porkchop", 1+int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobSheep:
		spawn("minecraft:white_wool", 1)
		spawn("minecraft:mutton", 1+int32(s.nextRandom()%2)+s.lootingExtra(looting))
	case mobChicken:
		spawn("minecraft:feather", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:chicken", 1)
	case mobHoglin:
		spawn("minecraft:porkchop", 1+int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:leather", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobZoglin:
		spawn("minecraft:rotten_flesh", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobPiglinBrute:
		// 原版猪灵蛮兵不掉落常规战利品。
	case mobBlaze:
		spawn("minecraft:blaze_rod", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobGhast:
		spawn("minecraft:ghast_tear", int32(s.nextRandom()%2)+s.lootingExtra(looting))
		spawn("minecraft:gunpowder", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobPiglin:
		spawn("minecraft:gold_nugget", int32(s.nextRandom()%5)+s.lootingExtra(looting))
		if s.nextRandom()%100 < uint64(2+1*looting) {
			spawn("minecraft:gold_ingot", 1)
		}
	case mobMagmaCube:
		// 原版小型岩浆怪掉落岩浆膏（0–1，抢夺每级 +1）。
		spawn("minecraft:magma_cream", int32(s.nextRandom()%2)+s.lootingExtra(looting))
	case mobPhantom:
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:phantom_membrane", 1)
		}
	case mobElderGuardian:
		spawn("minecraft:prismarine_shard", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		// 原版第二池：鳕鱼 3、海晶砂粒 2、空 1（各 0–1 + 抢夺）。
		switch roll := s.nextRandom() % 6; {
		case roll < 3:
			spawn("minecraft:cod", int32(s.nextRandom()%2)+s.lootingExtra(looting))
		case roll < 5:
			spawn("minecraft:prismarine_crystals", int32(s.nextRandom()%2)+s.lootingExtra(looting))
		}
		if playerKill {
			// 原版湿海绵（killed_by_player，固定 1 个）。
			spawn("minecraft:wet_sponge", 1)
			if s.nextRandom()%1000 < uint64(25+10*looting) {
				spawn("minecraft:tide_armor_trim_smithing_template", 1)
			}
		}
	case mobLlama:
		spawn("minecraft:leather", int32(s.nextRandom()%3))
	case mobSnowGolem:
		spawn("minecraft:snowball", int32(s.nextRandom()%16))
	case mobIronGolem:
		spawn("minecraft:iron_ingot", 3+int32(s.nextRandom()%3))
		if s.nextRandom()%3 == 0 {
			spawn("minecraft:poppy", 1)
		}
	case mobWither:
		spawn("minecraft:nether_star", 1)
	case mobRavager:
		spawn("minecraft:saddle", 1)
	case mobEvoker:
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:emerald", 1)
		}
	case mobBreeze:
		spawn("minecraft:breeze_rod", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobWarden:
		spawn("minecraft:sculk_catalyst", 1)
	case mobShulker:
		// 原版 shulker_shell：50% + 每级抢夺 6.25%。
		if s.nextRandom()%10000 < uint64(5000+625*looting) {
			spawn("minecraft:shulker_shell", 1)
		}
	case mobZombifiedPiglin:
		spawn("minecraft:rotten_flesh", int32(s.nextRandom()%2)+s.lootingExtra(looting))
		spawn("minecraft:gold_nugget", int32(s.nextRandom()%2)+s.lootingExtra(looting))
		if playerKill && s.nextRandom()%1000 < uint64(25+10*looting) {
			spawn("minecraft:gold_ingot", 1)
		}
	case mobPanda:
		spawn("minecraft:bamboo", 1)
	case mobPolarBear:
		// 原版：鳕鱼 3/4、鲑鱼 1/4（两种鱼各 0–2 + 抢夺）。
		fish := "minecraft:cod"
		if s.nextRandom()%4 == 0 {
			fish = "minecraft:salmon"
		}
		spawn(fish, int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobDolphin:
		spawn("minecraft:cod", int32(s.nextRandom()%2)+s.lootingExtra(looting))
	case mobCat:
		spawn("minecraft:string", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobParrot:
		spawn("minecraft:feather", 1+int32(s.nextRandom()%2)+s.lootingExtra(looting))
	case mobHorse, mobDonkey, mobMule, mobCamel, mobTraderLlama:
		spawn("minecraft:leather", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobMooshroom:
		spawn("minecraft:leather", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:beef", 1+int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobPufferfish:
		spawn("minecraft:pufferfish", 1)
	case mobStrider:
		spawn("minecraft:string", 2+int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobGuardian:
		spawn("minecraft:prismarine_shard", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:prismarine_crystals", int32(s.nextRandom()%2)+s.lootingExtra(looting))
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:cod", 1)
		}
	case mobSlime:
		spawn("minecraft:slime_ball", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobArmadillo:
		spawn("minecraft:armadillo_scute", 1)
	case mobVindicator:
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:emerald", 1)
		}
	case mobPillager:
		spawn("minecraft:arrow", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:emerald", 1)
		}
	case mobWitch:
		spawn("minecraft:glowstone_dust", 1+int32(s.nextRandom()%3))
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:redstone", 1+int32(s.nextRandom()%3))
		}
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:spider_eye", 1)
		}
	case mobBogged:
		spawn("minecraft:bone", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:arrow", int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobWitherSkeleton:
		// 原版：0–2 骨头、0–1 煤炭，稀有掉落凋灵骷髅头（2.5% + 1%×抢夺）。
		spawn("minecraft:bone", int32(s.nextRandom()%3)+s.lootingExtra(looting))
		spawn("minecraft:coal", int32(s.nextRandom()%2)+s.lootingExtra(looting))
		if s.nextRandom()%1000 < uint64(25+10*looting) {
			spawn("minecraft:wither_skeleton_skull", 1)
		}
	case mobRabbit:
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:rabbit_hide", 1+s.lootingExtra(looting))
		}
		if s.nextRandom()%2 == 0 {
			spawn("minecraft:rabbit", 1)
		}
		if s.nextRandom()%100 < uint64(10+10*looting) {
			spawn("minecraft:rabbit_foot", 1)
		}
	case mobCod:
		// 原版鳕鱼掉落 1 个生鳕鱼（着火死亡时掉落熟鳕鱼，未建模）。
		spawn("minecraft:cod", 1+s.lootingExtra(looting))
	case mobSalmon:
		spawn("minecraft:salmon", 1+s.lootingExtra(looting))
	case mobTropicalFish:
		spawn("minecraft:tropical_fish", 1+s.lootingExtra(looting))
	case mobSquid:
		spawn("minecraft:ink_sac", 1+int32(s.nextRandom()%3)+s.lootingExtra(looting))
	case mobGlowSquid:
		spawn("minecraft:glow_ink_sac", 1+int32(s.nextRandom()%3)+s.lootingExtra(looting))
	}
	return sculkConsumed
}

// damagePlayer 对玩家应用伤害：扣血、发送受伤动画与事件、播放音效，
// 濒死时广播死亡消息。damageTypeID 是伤害类型注册表同步 ID（如
// mob_attack/player_attack/fall）。返回伤害是否实际生效。
func (s *Server) damagePlayer(player *session, amount float32, sourceName string, sourceMobID, damageTypeID int32, sourcePosition *[3]float64) bool {
	return s.damagePlayerWithMessage(player, amount, sourceName, sourceMobID, damageTypeID, sourcePosition, "")
}

// damagePlayerWithMessage 与 damagePlayer 相同，但可用 deathTemplate 覆盖
// 默认死亡消息（“<玩家> was slain by <来源>”）。deathTemplate 使用 fmt 的
// 单个 %s 占位玩家名，如 "%s tried to swim in lava"。
func (s *Server) damagePlayerWithMessage(player *session, amount float32, sourceName string, sourceMobID, damageTypeID int32, sourcePosition *[3]float64, deathTemplate string) bool {
	if player == nil || !finiteFloat(float64(amount)) || amount < 0 {
		return false
	}
	if damageTypeID != 0 {
		switch damageTypeID {
		case s.fallDamageTypeID:
			if !s.rules.fallDamageEnabled() {
				return false
			}
		case s.drownDamageTypeID:
			if !s.rules.drowningDamageEnabled() {
				return false
			}
		case s.fireDamageTypeID, s.lavaDamageTypeID, s.campfireDamageTypeID, s.hotFloorDamageTypeID:
			if !s.rules.fireDamageEnabled() {
				return false
			}
		default:
			if damageTypeID == freezeDamageType() && !s.rules.freezeDamageEnabled() {
				return false
			}
		}
	}
	// PvP 与队伍友伤：minecraft:pvp=false 禁止玩家间伤害；
	// Team.isAllowFriendlyFire=false 时同队玩家造成的伤害被取消。
	if sourceMobID != 0 && sourceMobID != player.entityID {
		if attacker := s.playerByEntityID(sourceMobID); attacker != nil {
			if !s.rules.pvpEnabled() {
				return false
			}
			if s.hasTeams() && !s.friendlyFireAllowed(attacker, player) {
				return false
			}
		}
	}
	// 盾牌格挡：正面且不穿透盾牌的伤害完全由盾牌承受（不受护甲减伤影响）。
	if player.tryBlockDamage(s, amount, damageTypeID, sourcePosition) {
		return true
	}
	health, food, saturation, applied, died, _ := player.applyDamage(s, amount, damageTypeID, time.Now())
	if !applied {
		return false
	}
	// 受伤时肩乘鹦鹉下肩。原版只在死亡/落水/下落/飞行/睡眠/细雪时下肩，
	// 这里的伤害触发是 gmcs 的扩展行为，属于已知差异。
	s.dismountShoulderParrots(player)
	// 记录伤害来源供驯服狼/盟友 AI 保护主人；环境伤害的 sourceMobID 为 0。
	if sourceMobID != 0 && sourceMobID != player.entityID {
		player.lastHurtEntityID.Store(sourceMobID)
		player.lastHurtAt.Store(s.worldAge.Load())
	}
	px, py, pz, _, _ := player.playerPosition()
	dim := player.dimensionID()
	// 受伤动画、Damage Event 与受击音效必须广播给附近观察者（原版
	// ServerLevel.broadcastDamageEvent/broadcastEntityEvent），否则其他玩家
	// 看不到目标变红、也听不到受击音效。
	if sourcePosition != nil {
		// 受伤动画的方向：攻击者相对玩家的方向。
		hurtYaw := float32(math.Atan2(-(sourcePosition[0]-px), sourcePosition[2]-pz) * 180 / math.Pi)
		s.writeToNearbyPlayers(protocol.EncodeHurtAnimation(player.entityID, hurtYaw), dim, px, pz, nil)
	}
	s.writeToNearbyPlayers(protocol.EncodeDamageEvent(player.entityID, damageTypeID, sourceMobID, sourceMobID, sourcePosition),
		dim, px, pz, nil)
	player.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(s.soundPlayerHurt, protocol.SoundCategoryPlayer, px, py, pz, 1, 1, 0),
		dim, px, pz, nil)
	if died {
		s.clearVehiclePassenger(player)
		message := player.name + " was slain by " + sourceName
		if deathTemplate != "" {
			message = fmt.Sprintf(deathTemplate, player.name)
		}
		// 原版 ServerPlayer.die：先给自己发 Player Combat Kill（显示死亡界面），
		// 再把死亡消息广播到聊天栏。只发 System Chat 时客户端不会进入死亡界面。
		player.tryWrite(protocol.EncodePlayerCombatKill(player.entityID, message))
		// 其他观察者需要 Entity Event(3) 播放倒地动画，并且约 20 tick 后
		// 尸体实体被移除（见 tickPlayerCorpses）。
		s.writeToNearbyPlayers(protocol.EncodeEntityEvent(player.entityID, protocol.EntityEventDeath),
			dim, px, pz, player)
		s.writeToNearbyPlayers(protocol.EncodeEntityMetadataFloat(player.entityID, protocol.EntityMetadataHealthIndex, 0),
			dim, px, pz, player)
		player.corpseTicks.Store(playerCorpseTicks)
		if s.rules.showDeathMessages.Load() {
			s.broadcastPacket(protocol.EncodeSystemChat(message))
		}
		slog.Info("player died", "name", player.name, "source", sourceName)
		// 原版 ServerPlayer.die / awardKillScore 的记分板副作用。
		s.incrementScoreboardCriteria(player.name, "deathCount", 1)
		// 原版 ServerPlayer.die 同时累加 Stats.DEATHS（自定义统计 deaths）。
		player.awardCustomStat(protocol.CustomStatDeaths, 1)
		if killer := s.playerByEntityID(sourceMobID); killer != nil && killer != player {
			s.incrementScoreboardCriteria(killer.name, "playerKillCount", 1)
			s.incrementScoreboardCriteria(killer.name, "totalKillCount", 1)
			s.awardPlayerStat(killer, scoreboardStatKilled, "minecraft:player", 1)
		}
		// 原版 ServerPlayer.die 的 killed_by 统计：按伤害来源实体类型记录；
		// 环境伤害（sourceMobID=0）与自身来源不记。
		if sourceMobID != player.entityID {
			if entityType, ok := s.scoreboardEntityTypeName(sourceMobID); ok {
				s.awardPlayerStat(player, scoreboardStatKilledBy, entityType, 1)
			}
		}
		// 与原版 keepInventory 一致：开启时保留物品栏与经验，不生成死亡掉落。
		if !s.rules.keepInventory.Load() {
			s.dropPlayerInventory(player)
		}
		var dropped int32
		if _, level, _ := player.experienceStatus(); level > 0 && !s.rules.keepInventory.Load() {
			if level >= 15 {
				dropped = 100
			} else {
				dropped = level * 7
			}
		}
		if s.bloomSculkCatalyst(player.dimensionID(), px, py, pz, int(dropped)) {
			if killer := s.playerByEntityID(sourceMobID); killer != nil && killer != player {
				advancementTriggerKillMobNearSculkCatalyst(s, killer, "minecraft:player")
			}
		} else if dropped > 0 {
			s.spawnXPOrbs(player.dimensionID(), px, py+0.5, pz, dropped)
		}
	}
	// 荆棘：被近战攻击时按护甲上的荆棘等级概率把伤害反弹给攻击者
	// （原版 post_attack；箭矢等远程伤害不触发，见 playerThornsReflect）。
	if reflect := s.playerThornsReflect(player, damageTypeID, sourceMobID); reflect > 0 {
		s.applyThornsReflect(player, sourceMobID, reflect)
	}
	return true
}

// spawnZombieHorseWithRider 按 1.21.11 规则在黑暗平原/热带草原自然生成
// 僵尸马并附带手持长矛的僵尸骑手（计入敌对刷怪上限，骑手死亡有概率掉红蘑菇）。
func (s *Server) spawnZombieHorseWithRider(dim world.Dimension, x, y, z float64) (*mob, *mob) {
	horse := s.addMob(dim, mobZombieHorse, x, y, z)
	if horse == nil {
		return nil, nil
	}
	rider := s.addMob(dim, mobZombie, x, y+1.1, z)
	if rider == nil {
		return horse, nil
	}
	s.entityMu.Lock()
	if spearID, err := registry.ItemID("minecraft:iron_spear"); err == nil {
		rider.Equipment[protocol.EquipmentMainHand] = item.Stack{ItemID: spearID, Count: 1}
	}
	horse.MobPassengers = []*mob{rider}
	rider.PassengerParentID = horse.ID
	s.entityMu.Unlock()
	return horse, rider
}

// zombieNautilusVariantForBiome 按 1.21.11 变种生成条件返回僵尸鹦鹉螺变种 ID：
// minecraft:warm_ocean（#spawns_coral_variant_zombie_nautilus）返回 1（warm/coral），其余返回 0（temperate）。
func zombieNautilusVariantForBiome(biome string) int32 {
	if biome == "minecraft:warm_ocean" {
		return 1
	}
	return 0
}

// spawnZombieNautilusWithDrownedRider 按 1.21.11 规则自然生成僵尸鹦鹉螺
// （暖水海洋为珊瑚变种）并附带手持三叉戟的溺尸骑手。
func (s *Server) spawnZombieNautilusWithDrownedRider(dim world.Dimension, x, y, z float64, biome string) (*mob, *mob) {
	zn := s.addMob(dim, mobZombieNautilus, x, y, z)
	if zn == nil {
		return nil, nil
	}
	rider := s.addMob(dim, mobDrowned, x, y+0.6, z)
	s.entityMu.Lock()
	zn.ZombieNautilusVariant = zombieNautilusVariantForBiome(biome)
	if rider != nil {
		if tridentID, err := registry.ItemID("minecraft:trident"); err == nil {
			rider.Equipment[protocol.EquipmentMainHand] = item.Stack{ItemID: tridentID, Count: 1}
		}
		zn.MobPassengers = []*mob{rider}
		rider.PassengerParentID = zn.ID
	}
	s.entityMu.Unlock()
	return zn, rider
}

// spawnNaturalNautilus 按 1.21.11 规则自然生成鹦鹉螺（5% 概率为幼年）。
func (s *Server) spawnNaturalNautilus(dim world.Dimension, x, y, z float64) *mob {
	if s.nextRandom()%20 == 0 {
		return s.addBabyMob(dim, mobNautilus, x, y, z)
	}
	return s.addMob(dim, mobNautilus, x, y, z)
}

// nautilusAttractsDrowned 报告溺尸是否被附近 16 格内的鹦鹉螺吸引。
func nautilusAttractsDrowned(drowned, nautilus *mob) bool {
	if drowned == nil || nautilus == nil || drowned.Dead || nautilus.Dead {
		return false
	}
	if drowned.Kind != mobDrowned || nautilus.Kind != mobNautilus || drowned.Dim != nautilus.Dim {
		return false
	}
	dx, dz := drowned.X-nautilus.X, drowned.Z-nautilus.Z
	return dx*dx+dz*dz <= 16*16 && math.Abs(drowned.Y-nautilus.Y) <= 8
}

// spawnCamelHuskWithRiders 按 1.21.11 规则自然生成骆驼尸壳，
// 并同时附带前座持矛尸壳 + 后座持弓干尸双骑手。
func (s *Server) spawnCamelHuskWithRiders(dim world.Dimension, x, y, z float64) (*mob, *mob, *mob) {
	camel := s.addMob(dim, mobCamelHusk, x, y, z)
	if camel == nil {
		return nil, nil, nil
	}
	husk := s.addMob(dim, mobHusk, x, y+1.5, z)
	parched := s.addMob(dim, mobParched, x, y+1.5, z)
	s.entityMu.Lock()
	var passengers []*mob
	if husk != nil {
		if spearID, err := registry.ItemID("minecraft:iron_spear"); err == nil {
			husk.Equipment[protocol.EquipmentMainHand] = item.Stack{ItemID: spearID, Count: 1}
		}
		husk.PassengerParentID = camel.ID
		passengers = append(passengers, husk)
	}
	if parched != nil {
		if bowID, err := registry.ItemID("minecraft:bow"); err == nil {
			parched.Equipment[protocol.EquipmentMainHand] = item.Stack{ItemID: bowID, Count: 1}
		}
		parched.PassengerParentID = camel.ID
		passengers = append(passengers, parched)
	}
	camel.MobPassengers = passengers
	s.entityMu.Unlock()
	return camel, husk, parched
}

// detachDeadMobPassengerLocked 在死亡生物作为其他生物乘客时将其从坐骑解绑；
// 若坐骑为骆驼尸壳且全部骑手均已死亡，则按 1.21.11 规则将骆驼尸壳转为已驯服并持久化。
// 调用方必须持有 entityMu。
func (s *Server) detachDeadMobPassengerLocked(m *mob) {
	if m == nil || m.PassengerParentID == 0 {
		return
	}
	parent := s.mobs[m.PassengerParentID]
	m.PassengerParentID = 0
	if parent == nil {
		return
	}
	parent.MobPassengers = slices.DeleteFunc(parent.MobPassengers, func(p *mob) bool {
		return p == nil || p.ID == m.ID || p.Dead
	})
	if parent.Kind == mobCamelHusk && len(parent.MobPassengers) == 0 {
		parent.Tamed = true
		parent.PersistenceRequired = true
	}
}

// parchedCanSpawnAt 校验干尸 1.21.11 生成条件：仅限地表露天（不进洞穴）且方块光照为 0。
func (s *Server) parchedCanSpawnAt(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	col, ok := w.ColumnAtLoaded(x, z)
	if !ok || !col.HasSolid || y < col.SolidY+1 {
		return false
	}
	return w.LightAt(x, y, z, false) == 0
}

// mobAvoidsHazardBlock 报告驯服马在寻路/移动时是否应避开危险方块
// （1.21.11：驯服马避开仙人掌与甜浆果丛）。
func (s *Server) mobAvoidsHazardBlock(m *mob, state uint16) bool {
	if m == nil || m.Kind != mobHorse || !m.Tamed {
		return false
	}
	name, ok := s.blockNameOf(state)
	if !ok {
		return false
	}
	return name == "minecraft:cactus" || name == "minecraft:sweet_berry_bush"
}
