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
)

var turtleEggRangeCached = sync.OnceValues(func() (registry.BlockStateRange, bool) {
	base, ok := registry.BlockStateIDs[turtleEggBlockName]
	if !ok {
		return registry.BlockStateRange{}, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != turtleEggBlockName || r.End-r.Start != 11 || base != r.Start {
		return registry.BlockStateRange{}, false
	}
	return r, true
})

// pendingTurtleEggLay 是一次海龟产卵。锁内只记录坐标与方块状态，解锁后
// 写方块、广播并登记随机刻（避免持 entityMu 广播方块更新/获取 farmMu）。
type pendingTurtleEggLay struct {
	dim     world.Dimension
	x, y, z int
	state   uint16
}

// turtleEggLayFor 结算一次海龟产卵尝试并返回要放置的蛋块；ok=false 表示
// 脚下不是沙子、目标格已被占用或该个体不能产卵（非海龟/幼年）。
//
// 近似：原版 Turtle 的 LayEggGoal 会先爬回出生沙滩并在附近寻找空沙格；
// gmcs 没有归巢/沙滩记忆，只检查脚下是否为沙子标签方块、目标格是否为
// 空气，并且每个周期只尝试脚下这一格。
func (s *Server) turtleEggLayFor(w *world.World, m *mob) (pendingTurtleEggLay, bool) {
	if s == nil || w == nil || m == nil {
		return pendingTurtleEggLay{}, false
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return pendingTurtleEggLay{}, false
	}
	if _, ok := world.SectionIndex(int(math.Floor(m.Y))); !ok {
		return pendingTurtleEggLay{}, false
	}
	if _, ok := world.SectionIndex(int(math.Floor(m.Y)) - 1); !ok {
		return pendingTurtleEggLay{}, false
	}
	if w == nil || m == nil || m.Kind != mobTurtle || m.Baby {
		return pendingTurtleEggLay{}, false
	}
	bx, by, bz := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if w.BlockAtNoLoad(bx, by, bz) != world.AirBlock {
		return pendingTurtleEggLay{}, false
	}
	if leafStateFlags(w.BlockAtNoLoad(bx, by-1, bz))&r1306LeafFlagIsSand == 0 {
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
	if s == nil {
		return false
	}
	if _, ok := world.SectionIndex(lay.y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(lay.y - 1); !ok {
		return false
	}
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

type r1907TurtleEggEntry struct {
	eggs      uint8
	hatch     uint8
	nextEggSt uint16
}

type r1907TurtleEggTable struct {
	start   uint16
	end     uint16
	ok      bool
	entries [12]r1907TurtleEggEntry
}

var r1907TurtleEggTableCached = sync.OnceValue(func() r1907TurtleEggTable {
	r, ok := turtleEggRangeCached()
	if !ok {
		return r1907TurtleEggTable{}
	}
	out := r1907TurtleEggTable{start: r.Start, end: r.End, ok: true}
	for i := 0; i < 12; i++ {
		eggs := i/3 + 1
		hatch := i % 3
		nextEgg := world.AirBlock
		if eggs > 1 {
			nextEgg = r.Start + uint16((eggs-2)*3)
		}
		out.entries[i] = r1907TurtleEggEntry{
			eggs:      uint8(eggs),
			hatch:     uint8(hatch),
			nextEggSt: nextEgg,
		}
	}
	return out
})

// turtleEggStateInfo 返回 eggs（1–4）与 hatch（0–2）。
func turtleEggStateInfo(state uint16) (eggs, hatch int, ok bool) {
	if state == world.AirBlock {
		return 0, 0, false
	}
	t := r1907TurtleEggTableCached()
	if !t.ok || state < t.start || state > t.end {
		return 0, 0, false
	}
	e := t.entries[state-t.start]
	return int(e.eggs), int(e.hatch), true
}

// turtleEggState 返回指定 eggs/hatch 的状态。
func turtleEggState(eggs, hatch int) (uint16, bool) {
	if eggs < 1 || eggs > 4 || hatch < 0 || hatch > 2 {
		return 0, false
	}
	t := r1907TurtleEggTableCached()
	if !t.ok {
		return 0, false
	}
	return t.start + uint16((eggs-1)*3+hatch), true
}

// turtleEggRandomTick 推进一次海龟蛋随机刻。返回是否发生了状态变化。
func (s *Server) turtleEggRandomTick(w *world.World, dim world.Dimension, x, y, z int, state uint16) bool {
	if s == nil || w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if state == world.AirBlock {
		return false
	}
	t := r1907TurtleEggTableCached()
	if !t.ok || state < t.start || state > t.end {
		return false
	}
	e := t.entries[state-t.start]
	if e.hatch < 2 {
		next := state + 1
		if !w.SetBlock(x, y, z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, x, y, z, int32(next))
		return true
	}
	// hatch=2：孵化一只幼年海龟；还有蛋时回到 hatch=0，否则移除方块。
	if s.mobsEnabled {
		s.addBabyMob(dim, mobTurtle, float64(x)+0.5, float64(y), float64(z)+0.5)
	}
	if e.eggs > 1 {
		next := e.nextEggSt
		if !w.SetBlock(x, y, z, next) {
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
