//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 绊线：TripWireBlock / TripWireHookBlock 的简化移植。
//
// 语义：
//   - 绊线只有两端都连接到朝向线内的绊线钩时才成为有效线路；
//   - 任意非旁观实体进入线路上的绊线方块检测盒 → 整条线路通电，
//     绊线 powered=true、两端钩 powered/attached=true，钩向相邻方块输出 15；
//   - 实体离开后由 10 tick 计划刻重算（与原版相同的延迟）；
//   - 绊线钩自身通电时沿 facing 方向输出 15。
//
// 与压力板一致，实体进入检测只扫描未通电的绊线；已通电线路由计划刻负责
// 释放，避免站立不动时每 tick 扫描整条线路。

const (
	tripwireName     = "minecraft:tripwire"
	tripwireHookName = "minecraft:tripwire_hook"

	// tripwireMaxLength 是原版 TripWireHookBlock 的最大连线长度（不含钩）。
	tripwireMaxLength = 40
	// tripwireUpdateDelay 是原版 TripWireBlock 的计划刻延迟。
	tripwireUpdateDelay = 10
)

// tripwireAxis 是绊线可连接的两种水平轴。
type tripwireAxis struct {
	negative string
	positive string
}

var tripwireAxes = [2]tripwireAxis{
	{negative: "north", positive: "south"},
	{negative: "west", positive: "east"},
}

// tripwireLine 是一条有效绊线的方块坐标（wires 按 negative→positive 排列）。
type tripwireLine struct {
	wires [][3]int
	hooks [][3]int
}

// tripwireStateFast 是“未通电绊线”的数组查表，供实体进入扫描热路径过滤。
var tripwireStateFast = buildTripwireStateFast()

func buildTripwireStateFast() [65536]uint8 {
	var table [65536]uint8
	states := registry.BlockPropertyStates[tripwireName]
	for _, state := range states {
		if state.Props["powered"] == "false" {
			table[state.ID] = 1
		}
	}
	return table
}

// tripwireConnected 报告绊线状态是否在 dir 方向连接。
func tripwireConnected(props map[string]string, dir string) bool {
	return props != nil && props[dir] == "true"
}

// tripwireBox 返回绊线实体检测盒（原版 TripWireBlock SHAPE 的无附着版本，
// 高 1/16 格）。
func tripwireBox(x, y, z int) world.Box {
	return world.Box{
		MinX: float64(x) + 1.0/16, MinY: float64(y), MinZ: float64(z) + 1.0/16,
		MaxX: float64(x) + 15.0/16, MaxY: float64(y) + 1.0/16, MaxZ: float64(z) + 15.0/16,
	}
}

// tripwireLineAt 从任意绊线方块出发寻找一条两端都有正确朝向钩子的线路。
// 若方块在交叉点同时属于两条有效线路，会合并两条线路的方块与钩子；
// 任一条有效线路即可通电。没有完整钩子对时返回 nil。
func (s *Server) tripwireLineAt(w *world.World, pos [3]int) *tripwireLine {
	if w == nil {
		return nil
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return nil
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	name, props, ok := registry.StateProps(state)
	if !ok || name != tripwireName {
		return nil
	}
	var line tripwireLine
	seenWire := make(map[[3]int]bool)
	seenHook := make(map[[3]int]bool)
	addWire := func(cell [3]int) {
		if !seenWire[cell] {
			seenWire[cell] = true
			line.wires = append(line.wires, cell)
		}
	}
	addHook := func(cell [3]int) {
		if !seenHook[cell] {
			seenHook[cell] = true
			line.hooks = append(line.hooks, cell)
		}
	}
	valid := false
	for _, axis := range tripwireAxes {
		if !tripwireConnected(props, axis.negative) && !tripwireConnected(props, axis.positive) {
			continue
		}
		wires, hooks, ok := s.tripwireAxisAt(w, pos, axis)
		if !ok {
			continue
		}
		valid = true
		for _, cell := range wires {
			addWire(cell)
		}
		for _, cell := range hooks {
			addHook(cell)
		}
	}
	if !valid {
		return nil
	}
	return &line
}

// tripwireAxisAt 沿一条轴展开线路。返回的线路索引按 negative→positive 顺序。
func (s *Server) tripwireAxisAt(w *world.World, pos [3]int, axis tripwireAxis) ([][3]int, [][3]int, bool) {
	// 向 negative 方向扩展。每一步要求当前格与下一格都在对应方向相连。
	negative := make([][3]int, 0, tripwireMaxLength)
	cur := pos
	curState := w.BlockAtNoLoad(cur[0], cur[1], cur[2])
	_, curProps, _ := registry.StateProps(curState)
	for i := 0; i < tripwireMaxLength; i++ {
		next := offsetDir(cur, axis.negative)
		nextState := w.BlockAtNoLoad(next[0], next[1], next[2])
		name, props, ok := registry.StateProps(nextState)
		if !ok || name != tripwireName || !tripwireConnected(curProps, axis.negative) ||
			!tripwireConnected(props, axis.positive) {
			break
		}
		negative = append(negative, next)
		cur = next
		curProps = props
	}
	negativeEnd := cur
	// 向 positive 方向扩展。
	positive := make([][3]int, 0, tripwireMaxLength)
	cur = pos
	_, curProps, _ = registry.StateProps(w.BlockAtNoLoad(cur[0], cur[1], cur[2]))
	for i := 0; i < tripwireMaxLength; i++ {
		next := offsetDir(cur, axis.positive)
		nextState := w.BlockAtNoLoad(next[0], next[1], next[2])
		name, props, ok := registry.StateProps(nextState)
		if !ok || name != tripwireName || !tripwireConnected(curProps, axis.positive) ||
			!tripwireConnected(props, axis.negative) {
			break
		}
		positive = append(positive, next)
		cur = next
		curProps = props
	}
	positiveEnd := cur
	if len(negative)+len(positive)+1 < 2 {
		return nil, nil, false
	}
	// 两端方块必须分别连接到朝向线内的绊线钩。
	negativeHookPos := offsetDir(negativeEnd, axis.negative)
	positiveHookPos := offsetDir(positiveEnd, axis.positive)
	negativeHook, negativeOK := s.tripwireHookFacing(w, negativeHookPos, oppositeDir(axis.negative))
	positiveHook, positiveOK := s.tripwireHookFacing(w, positiveHookPos, oppositeDir(axis.positive))
	if !negativeOK || !positiveOK {
		return nil, nil, false
	}
	wires := make([][3]int, 0, len(negative)+len(positive)+1)
	for i := len(negative) - 1; i >= 0; i-- {
		wires = append(wires, negative[i])
	}
	wires = append(wires, pos)
	wires = append(wires, positive...)
	return wires, [][3]int{negativeHook, positiveHook}, true
}

// tripwireHookFacing 报告 pos 是否为 facing 指定的绊线钩。
func (s *Server) tripwireHookFacing(w *world.World, pos [3]int, facing string) ([3]int, bool) {
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return pos, false
	}
	name, props, ok := registry.StateProps(w.BlockAtNoLoad(pos[0], pos[1], pos[2]))
	if !ok || name != tripwireHookName || props["facing"] != facing {
		return pos, false
	}
	return pos, true
}

// updateTripwireAt 重算一条线路的通电状态；由实体进入与计划刻调用。
func (s *Server) updateTripwireAt(w *world.World, dim world.Dimension, pos [3]int) {
	if w == nil {
		return
	}
	line := s.tripwireLineAt(w, pos)
	if line == nil {
		return
	}
	powered := false
	for _, cell := range line.wires {
		if s.countEntitiesInPlateBoxLimit(dim, tripwireBox(cell[0], cell[1], cell[2]), false, 1) > 0 {
			powered = true
			break
		}
	}
	s.applyTripwirePower(w, dim, line, powered)
	if powered {
		s.scheduleRedstoneTick(dim, pos, tripwireUpdateDelay)
	}
}

// applyTripwirePower 把通电状态写入线路上所有绊线与钩子（仅变化时写方块）。
func (s *Server) applyTripwirePower(w *world.World, dim world.Dimension, line *tripwireLine, powered bool) {
	if w == nil || line == nil {
		return
	}
	value := boolString(powered)
	for _, cell := range line.wires {
		state := w.BlockAtNoLoad(cell[0], cell[1], cell[2])
		name, props, ok := registry.StateProps(state)
		if !ok || name != tripwireName || props["powered"] == value {
			continue
		}
		next := cloneProps(props)
		next["powered"] = value
		s.setRedstoneBlock(w, cell[0], cell[1], cell[2], name, next)
	}
	for _, cell := range line.hooks {
		state := w.BlockAtNoLoad(cell[0], cell[1], cell[2])
		name, props, ok := registry.StateProps(state)
		if !ok || name != tripwireHookName {
			continue
		}
		if props["powered"] == value && props["attached"] == "true" {
			continue
		}
		next := cloneProps(props)
		next["powered"] = value
		next["attached"] = "true"
		s.setRedstoneBlock(w, cell[0], cell[1], cell[2], name, next)
	}
}

// updateTripwireConnections 在放置绊线或钩子后更新本格与水平邻居的连接属性。
// 绊线只连接绊线或朝向本格的钩子；钩子在相邻绊线存在时标记 attached。
func (s *Server) updateTripwireConnections(w *world.World, dim world.Dimension, pos [3]int) {
	if w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	curState := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	curName, curProps, curOK := registry.StateProps(curState)
	if !curOK {
		return
	}
	neighborInfo := func(dir string) (string, map[string]string, bool, [3]int) {
		cell := offsetDir(pos, dir)
		name, props, ok := registry.StateProps(w.BlockAtNoLoad(cell[0], cell[1], cell[2]))
		return name, props, ok, cell
	}
	// 先更新本格：绊线按邻居决定连接；钩子按 facing 前方的绊线决定 attached。
	if curName == tripwireName {
		next := cloneProps(curProps)
		changed := false
		for _, axis := range tripwireAxes {
			for _, dir := range []string{axis.negative, axis.positive} {
				name, props, ok, _ := neighborInfo(dir)
				connect := ok && name == tripwireName
				if ok && name == tripwireHookName && props["facing"] == oppositeDir(dir) {
					connect = true
				}
				if next[dir] != boolString(connect) {
					next[dir] = boolString(connect)
					changed = true
				}
			}
		}
		if changed {
			s.setRedstoneBlock(w, pos[0], pos[1], pos[2], curName, next)
			curProps = next
		}
	} else if curName == tripwireHookName {
		facing := curProps["facing"]
		name, _, ok, _ := neighborInfo(facing)
		attached := ok && name == tripwireName
		if curProps["attached"] != boolString(attached) {
			next := cloneProps(curProps)
			next["attached"] = boolString(attached)
			s.setRedstoneBlock(w, pos[0], pos[1], pos[2], curName, next)
			curProps = next
		}
	}
	// 再更新邻居：让已有绊线/钩子连接到新方块。
	for _, axis := range tripwireAxes {
		for _, dir := range []string{axis.negative, axis.positive} {
			name, props, ok, cell := neighborInfo(dir)
			if !ok {
				continue
			}
			switch name {
			case tripwireName:
				connect := curName == tripwireName
				if curName == tripwireHookName && curProps["facing"] == dir {
					connect = true
				}
				property := oppositeDir(dir)
				if props[property] != boolString(connect) {
					next := cloneProps(props)
					next[property] = boolString(connect)
					s.setRedstoneBlock(w, cell[0], cell[1], cell[2], name, next)
				}
			case tripwireHookName:
				attached := curName == tripwireName
				if attached && props["attached"] != "true" {
					next := cloneProps(props)
					next["attached"] = "true"
					s.setRedstoneBlock(w, cell[0], cell[1], cell[2], name, next)
				}
			}
		}
	}
}
