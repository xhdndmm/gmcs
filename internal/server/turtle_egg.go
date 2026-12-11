//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 海龟蛋孵化（原版 TurtleEggBlock.randomTick）：
//   - 状态 eggs=1..4、hatch=0..2；随机刻先把 hatch 推进到 2，再孵化一只幼年海龟；
//   - 孵化后 eggs 减 1，最后一枚蛋孵化时移除方块。
//
// 近似：原版还受夜晚/沙地/玩家踩踏等条件影响；gmcs 复用农作物的 3/4096 随机刻，
// 并且孵化只在蛋被放置时登记，区块重载不会恢复已登记位置（不持久化）。

const (
	// turtleEggSandTag 是海龟产卵时脚下必需的方块标签（原版 TurtleEggBlock
	// 的 canSurvive 同样检查 BlockTags.SAND，含沙子/红沙）。
	turtleEggSandTag = "minecraft:sand"
	// turtleEggMaxClusterEggs 是单个蛋块的最大蛋数（原版 1 + nextInt(4)）。
	turtleEggMaxClusterEggs = 4
	// turtleEggHomeBeachRadius 是海龟产卵时允许偏离出生沙滩的最大距离
	// （原版 Turtle.homePos 与 closerToCenterThan(pos, 16.0)）。
	turtleEggHomeBeachRadius = 16.0
)

// pendingTurtleEggLay 是一次海龟产卵。锁内只记录坐标与方块状态，解锁后
// 写方块、广播并登记随机刻（避免持 entityMu 广播方块更新/获取 farmMu）。
type pendingTurtleEggLay struct {
	dim     world.Dimension
	x, y, z int
	state   uint16
}

// ensureTurtleHome 在首次观察到海龟站在沙地上时记录出生沙滩坐标（原版
// Turtle 在沙滩生成时写入 homePos）。返回该海龟是否已有出生沙滩；一旦
// 记录便不再改写，即使海龟之后离开沙滩。
func (s *Server) ensureTurtleHome(w *world.World, m *mob) bool {
	if w == nil || m == nil || m.Kind != mobTurtle {
		return false
	}
	if m.HomeBeachSet {
		return true
	}
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if !registry.BlockTagContains(turtleEggSandTag, w.BlockAt(bx, by-1, bz)) {
		return false
	}
	m.HomeBeachSet = true
	m.HomeBeachX, m.HomeBeachY, m.HomeBeachZ = bx, by, bz
	return true
}

// turtleAtHomeBeach 报告海龟是否仍在出生沙滩方块中心 16 格内（与原版
// closerToCenterThan 一样使用三维距离）。
func turtleAtHomeBeach(m *mob) bool {
	if m == nil || !m.HomeBeachSet {
		return false
	}
	dx := m.X - (float64(m.HomeBeachX) + 0.5)
	dy := m.Y - float64(m.HomeBeachY)
	dz := m.Z - (float64(m.HomeBeachZ) + 0.5)
	return dx*dx+dy*dy+dz*dz <= turtleEggHomeBeachRadius*turtleEggHomeBeachRadius
}

// turtleEggLayFor 结算一次海龟产卵尝试并返回要放置的蛋块；ok=false 表示
// 海龟还没有出生沙滩、已离开出生沙滩 16 格、脚下不是沙子、目标格已被占用
// 或该个体不能产卵（非海龟/幼年）。
//
// 近似：原版 Turtle 的 LayEggGoal 会先爬回出生沙滩并在附近寻找空沙格；
// gmcs 只记录出生沙滩坐标，不做归巢寻路，并且每个周期只尝试脚下这一格。
func (s *Server) turtleEggLayFor(w *world.World, m *mob) (pendingTurtleEggLay, bool) {
	if w == nil || m == nil || m.Kind != mobTurtle || m.Baby {
		return pendingTurtleEggLay{}, false
	}
	if !s.ensureTurtleHome(w, m) || !turtleAtHomeBeach(m) {
		return pendingTurtleEggLay{}, false
	}
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if w.BlockAtNoLoad(bx, by, bz) != world.AirBlock {
		return pendingTurtleEggLay{}, false
	}
	if !registry.BlockTagContains(turtleEggSandTag, w.BlockAtNoLoad(bx, by-1, bz)) {
		return pendingTurtleEggLay{}, false
	}
	state, ok := turtleEggState(1+s.nextInt(turtleEggMaxClusterEggs), 0)
	if !ok {
		return pendingTurtleEggLay{}, false
	}
	return pendingTurtleEggLay{dim: m.Dim, x: bx, y: by, z: bz, state: state}, true
}

// applyTurtleEggLay 放置一次产卵的蛋块并广播/登记随机刻。目标格在锁外
// 已被其它方块占用时静默放弃，避免覆盖并发写入的方块。
func (s *Server) applyTurtleEggLay(lay pendingTurtleEggLay) bool {
	w := s.worldFor(lay.dim)
	if w == nil || w.BlockAtNoLoad(lay.x, lay.y, lay.z) != world.AirBlock {
		return false
	}
	if !w.SetBlock(lay.x, lay.y, lay.z, lay.state) {
		return false
	}
	s.broadcastBlockUpdate(lay.dim, lay.x, lay.y, lay.z, int32(lay.state))
	s.registerCrop(lay.dim, lay.x, lay.y, lay.z)
	return true
}

// turtleEggStateInfo 返回 eggs（1–4）与 hatch（0–2）。
func turtleEggStateInfo(state uint16) (eggs, hatch int, ok bool) {
	base, ok := registry.BlockStateIDs[turtleEggBlockName]
	if !ok {
		return 0, 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != turtleEggBlockName || r.End-r.Start != 11 || base != r.Start {
		return 0, 0, false
	}
	offset := int(state - r.Start)
	if offset < 0 || offset > 11 {
		return 0, 0, false
	}
	return offset/3 + 1, offset % 3, true
}

// turtleEggState 返回指定 eggs/hatch 的状态。
func turtleEggState(eggs, hatch int) (uint16, bool) {
	if eggs < 1 || eggs > 4 || hatch < 0 || hatch > 2 {
		return 0, false
	}
	base, ok := registry.BlockStateIDs[turtleEggBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != turtleEggBlockName || r.End-r.Start != 11 || base != r.Start {
		return 0, false
	}
	return r.Start + uint16((eggs-1)*3+hatch), true
}

// turtleEggRandomTick 推进一次海龟蛋随机刻。返回是否发生了状态变化。
func (s *Server) turtleEggRandomTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	eggs, hatch, ok := turtleEggStateInfo(state)
	if !ok {
		return false
	}
	if hatch < 2 {
		next, ok := turtleEggState(eggs, hatch+1)
		if !ok || !w.SetBlock(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	// hatch=2：孵化一只幼年海龟；还有蛋时回到 hatch=0，否则移除方块。
	if s.mobsEnabled {
		s.addBabyMob(dim, mobTurtle, float64(x)+0.5, float64(y), float64(z)+0.5)
	}
	if eggs > 1 {
		next, ok := turtleEggState(eggs-1, 0)
		if !ok || !w.SetBlock(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	if !w.SetBlock(x, y, z, world.AirBlock) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
	s.unregisterCrop(dim, x, y, z)
	return true
}
