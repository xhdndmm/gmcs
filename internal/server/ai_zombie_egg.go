//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 僵尸踩碎海龟蛋（ZombieAttackTurtleEggGoal / DestroyEggGoal）。
//
// 原版僵尸家族注册 ZombieAttackTurtleEggGoal：靠近海龟蛋后在
// DestroyEggGoal 的破坏计时达到 240 tick 时直接移除蛋块（无掉落），
// 期间按 Block Destruction 广播 0–10 的破坏进度。gmcs 目前只实现玩家
// 踩踏海龟蛋（tryTrampleTurtleEgg），没有僵尸主动破坏蛋的行为。
//
// 这里把破坏计时放在调用方持有的 state 中，避免新增 mob 字段；状态机
// 与僵尸破门（zombieDoorBreakStepLocked）保持一致。搜索范围为生物脚下
// 水平 ±1 格、垂直 ±1 格，破坏距离 1.5 格为对原版 MoveToBlockGoal 的
// 近似。mobGriefing 关闭时不破坏。
const (
	// zombieTurtleEggBreakTicks 是 DestroyEggGoal 的破坏时间（240 tick）。
	zombieTurtleEggBreakTicks = 240
	// zombieTurtleEggReach 是僵尸能够到海龟蛋的最大水平距离（近似 1.5 格）。
	zombieTurtleEggReach = 1.5
)

// zombieTurtleEggBreakState 是一只僵尸对当前海龟蛋的破坏进度。
type zombieTurtleEggBreakState struct {
	Pos      [3]int
	Ticks    int
	Progress int8
}

// pendingZombieTurtleEggBreak 是一次在 entityMu 解锁后执行的蛋块移除。
type pendingZombieTurtleEggBreak struct {
	dim     world.Dimension
	mobID   int32
	x, y, z int
	state   uint16
}

// turtleEggStateBounds 缓存海龟蛋方块状态的连续 ID 区间，使 3×3×3 扫描
// 只需一次整数区间判断，不再对每个石头/空气状态做方块名二分查找。
var turtleEggStateBounds = sync.OnceValue(func() [2]uint16 {
	start, ok := registry.BlockStateIDs[turtleEggBlockName]
	if !ok {
		return [2]uint16{1, 0} // lo > hi：表示缺项
	}
	lo, hi := start, start
	for lo > 0 {
		name, ok := registry.BlockNameByState(lo - 1)
		if !ok || name != turtleEggBlockName {
			break
		}
		lo--
	}
	for int(hi)+1 < registry.BlockWaterloggedStateCount {
		name, ok := registry.BlockNameByState(hi + 1)
		if !ok || name != turtleEggBlockName {
			break
		}
		hi++
	}
	return [2]uint16{lo, hi}
})

// zombieTurtleEggToBreakLocked 返回僵尸附近最近的海龟蛋。调用方必须持有
// entityMu。
func (s *Server) zombieTurtleEggToBreakLocked(w *world.World, m *mob) ([3]int, uint16, bool) {
	if w == nil || m == nil {
		return [3]int{}, 0, false
	}
	bounds := turtleEggStateBounds()
	lo, hi := bounds[0], bounds[1]
	if lo > hi {
		return [3]int{}, 0, false
	}
	mx, my, mz := m.X, m.Y, m.Z
	baseX := int(math.Floor(mx))
	baseY := int(math.Floor(my))
	baseZ := int(math.Floor(mz))
	const r2005ReachSq = zombieTurtleEggReach * zombieTurtleEggReach
	var r2005Box [27]uint16
	minX, minY, minZ := baseX-1, baseY-1, baseZ-1
	w.BlockBoxNoLoad(minX, minY, minZ, 3, 3, 3, r2005Box[:])
	var (
		bestDistanceSq float64
		bestPos        [3]int
		bestState      uint16
		found          bool
	)
	for dx := 0; dx < 3; dx++ {
		bx := minX + dx
		for dz := 0; dz < 3; dz++ {
			bz := minZ + dz
			colBase := (dx*3 + dz) * 3
			for dy := 0; dy < 3; dy++ {
				state := r2005Box[colBase+dy]
				if state < lo || state > hi {
					continue
				}
				by := minY + dy
				ddx := float64(bx) + 0.5 - mx
				ddz := float64(bz) + 0.5 - mz
				distanceSq := ddx*ddx + ddz*ddz
				if distanceSq > r2005ReachSq || math.Abs(float64(by)-my) > 1 {
					continue
				}
				if !found || distanceSq < bestDistanceSq {
					found = true
					bestDistanceSq = distanceSq
					bestPos = [3]int{bx, by, bz}
					bestState = state
				}
			}
		}
	}
	if !found {
		return [3]int{}, 0, false
	}
	return bestPos, bestState, true
}

// zombieTurtleEggBreakStepLocked 推进僵尸对海龟蛋的破坏。返回本 tick 需要
// 广播的 Block Destruction 包，以及达到 240 tick 时待移除的蛋块。目标
// 丢失、mobGriefing 关闭或生物不再满足条件时清除进度并广播 -1。
// 调用方必须持有 entityMu。
func (s *Server) zombieTurtleEggBreakStepLocked(w *world.World, m *mob,
	state *zombieTurtleEggBreakState) ([]pendingPacket, *pendingZombieTurtleEggBreak) {
	return s.zombieTurtleEggBreakStepWithPrecomputed(w, m, state, false, [3]int{}, 0, false)
}

func (s *Server) zombieTurtleEggBreakStepWithPrecomputed(w *world.World, m *mob,
	state *zombieTurtleEggBreakState, preReady bool, prePos [3]int, preState uint16,
	preFound bool) ([]pendingPacket, *pendingZombieTurtleEggBreak) {
	if state == nil {
		return nil, nil
	}
	if m == nil || w == nil || m.Dead || !zombieFamily(m.Kind) || !s.rules.mobGriefing.Load() {
		return s.resetZombieTurtleEggBreakLocked(m, state), nil
	}
	var (
		pos        [3]int
		blockState uint16
		ok         bool
	)
	if preReady {
		pos, blockState, ok = prePos, preState, preFound
	} else {
		pos, blockState, ok = s.zombieTurtleEggToBreakLocked(w, m)
	}
	if !ok {
		return s.resetZombieTurtleEggBreakLocked(m, state), nil
	}
	var packets []pendingPacket
	if state.Ticks > 0 && state.Pos != pos {
		packets = append(packets, s.resetZombieTurtleEggBreakLocked(m, state)...)
	}
	if state.Ticks == 0 {
		state.Pos = pos
		state.Progress = -1
	}
	state.Ticks++
	progress := int8(state.Ticks * 10 / zombieTurtleEggBreakTicks)
	if progress != state.Progress {
		state.Progress = progress
		packets = append(packets, pendingPacket{
			dim: m.Dim, x: float64(pos[0]) + 0.5, z: float64(pos[2]) + 0.5,
			packet: protocol.EncodeBlockDestruction(m.ID, pos[0], pos[1], pos[2], progress),
		})
	}
	if state.Ticks < zombieTurtleEggBreakTicks {
		return packets, nil
	}
	broken := &pendingZombieTurtleEggBreak{
		dim: m.Dim, mobID: m.ID,
		x: pos[0], y: pos[1], z: pos[2], state: blockState,
	}
	state.Ticks = 0
	state.Pos = [3]int{}
	state.Progress = -1
	return packets, broken
}

// resetZombieTurtleEggBreakLocked 清除破坏进度并返回移除动画包；没有进行中
// 的破坏时返回 nil。调用方必须持有 entityMu。
func (s *Server) resetZombieTurtleEggBreakLocked(m *mob, state *zombieTurtleEggBreakState) []pendingPacket {
	if state == nil || state.Ticks == 0 {
		return nil
	}
	pos := state.Pos
	state.Ticks = 0
	state.Pos = [3]int{}
	state.Progress = -1
	if m == nil {
		return nil
	}
	return []pendingPacket{{
		dim: m.Dim, x: float64(pos[0]) + 0.5, z: float64(pos[2]) + 0.5,
		packet: protocol.EncodeBlockDestruction(m.ID, pos[0], pos[1], pos[2], -1),
	}}
}

// applyZombieTurtleEggBreak 在 entityMu 解锁后移除蛋块、广播方块更新与
// 蛋壳破碎音效（原版 DestroyEggGoal 不产生掉落物）。
func (s *Server) applyZombieTurtleEggBreak(broken pendingZombieTurtleEggBreak) {
	w := s.worldFor(broken.dim)
	if w == nil {
		return
	}
	current := w.BlockAtNoLoad(broken.x, broken.y, broken.z)
	if current != broken.state {
		return
	}
	bounds := turtleEggStateBounds()
	if bounds[0] > bounds[1] || current < bounds[0] || current > bounds[1] {
		return
	}
	s.broadcastBlockDestruction(broken.dim, broken.mobID, broken.x, broken.y, broken.z, -1)
	if s.removeBlockAndBroadcast(broken.dim, w, broken.x, broken.y, broken.z, current) {
		s.playTurtleEggBreakSound(broken.dim, broken.x, broken.y, broken.z)
	}
}
