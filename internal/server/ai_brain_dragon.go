//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// Phase 4.2.3：EnderDragon 独立 Brain 适配器。
//
// 末影龙是独立 dragonEntity，不是 mobKind；因此不把 mob 结构强塞进
// mobAISpec.brain，而是提供独立的活动状态机与路径点推进：
//   - ORBIT：使用原版 24 节点路径图（外圈 60/中圈 40/内圈 20，高度图 +
//     偏移）做 A* 寻路，按 DragonHoldingPatternPhase 的顺时针/逆时针目标
//     选择在节点间移动；
//   - DIVE：锁定目标玩家俯冲，命中或结束后回到 ORBIT；
//   - PERCH：中心岛栖息并周期喷吐龙息；
//   - TAKEOFF：栖息结束后垂直爬升，再回到 ORBIT。
//
// 水晶治疗（tickDragonHealLocked）、龙火球/龙息云（dragon_breath.go）与
// Boss 血条保持独立逻辑，不要求 mob 字段。

type dragonBrainActivity uint8

const (
	dragonActivityNone dragonBrainActivity = iota
	dragonActivityOrbit
	dragonActivityDive
	dragonActivityPerch
	dragonActivityTakeoff
	dragonActivityStrafe
)

func (a dragonBrainActivity) String() string {
	switch a {
	case dragonActivityOrbit:
		return "orbit"
	case dragonActivityDive:
		return "dive"
	case dragonActivityPerch:
		return "perch"
	case dragonActivityTakeoff:
		return "takeoff"
	case dragonActivityStrafe:
		return "strafe"
	default:
		return "none"
	}
}

type dragonBrainState struct {
	Activity dragonBrainActivity
	// Waypoint 是当前路径目标节点索引（0..dragonNodeCount-1）。
	Waypoint int
	// Path 是待飞越的节点索引队列；Path[0] 是当前目标。
	Path []int
	// Clockwise 对应原版 DragonHoldingPatternPhase.clockwise；默认 true。
	Clockwise bool
}

const (
	// dragonOrbitWaypointCount 保留旧名称，等于 24 节点总数。
	dragonOrbitWaypointCount = dragonNodeCount
	dragonOrbitWaypointSpeed = 0.48
	dragonOrbitWaypointReach = 1.5
)

func (d *dragonEntity) setBrainActivity(a dragonBrainActivity) {
	if d != nil {
		d.Brain.Activity = a
		if d.Brain.Waypoint < 0 || d.Brain.Waypoint >= dragonNodeCount {
			d.Brain.Waypoint = 0
		}
		if a != dragonActivityOrbit {
			d.Brain.Path = nil
		}
	}
}

// dragonOrbitWaypoint 返回第 index 个 24 节点路径图坐标（无世界数据时按
// 高度图默认值 64 计算，供轻量测试与调试使用）。
func dragonOrbitWaypoint(index int) (x, y, z float64) {
	nodes := dragonNodesFor(nil)
	index %= dragonNodeCount
	if index < 0 {
		index += dragonNodeCount
	}
	node := nodes[index]
	return float64(node.X), float64(node.Y), float64(node.Z)
}

// advanceOrbitWaypoint 在无服务器上下文时用默认节点表推进一次；正式路径
// 由 advanceDragonOrbitLocked 选择目标并维护路径。
func (d *dragonEntity) advanceOrbitWaypoint() {
	if d == nil {
		return
	}
	d.ensureDragonNodes(nil)
	if len(d.Brain.Path) == 0 {
		current := d.dragonFindClosestNode(d.X, d.Y, d.Z, 0)
		target := dragonHoldingTargetNode(current, d.Brain.Clockwise, false)
		if path := d.dragonFindPath(current, target, 0); len(path) > 1 {
			d.Brain.Path = append(d.Brain.Path[:0], path[1:]...)
		} else {
			d.Brain.Path = []int{target}
		}
		d.Brain.Waypoint = d.Brain.Path[0]
	}
	d.advanceAlongDragonPath()
}

// advanceAlongDragonPath 朝当前路径节点前进一步并处理到达后的出队。
func (d *dragonEntity) advanceAlongDragonPath() {
	if d == nil || len(d.Brain.Path) == 0 {
		return
	}
	targetIdx := d.Brain.Path[0]
	if targetIdx < 0 || targetIdx >= dragonNodeCount {
		d.Brain.Path = d.Brain.Path[1:]
		return
	}
	d.Brain.Waypoint = targetIdx
	node := d.Nodes[targetIdx]
	wx, wy, wz := float64(node.X), float64(node.Y), float64(node.Z)
	dx, dy, dz := wx-d.X, wy-d.Y, wz-d.Z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance <= dragonOrbitWaypointReach {
		d.Brain.Path = d.Brain.Path[1:]
		if len(d.Brain.Path) > 0 {
			d.Brain.Waypoint = d.Brain.Path[0]
			targetIdx = d.Brain.Path[0]
			node = d.Nodes[targetIdx]
			wx, wy, wz = float64(node.X), float64(node.Y), float64(node.Z)
			dx, dy, dz = wx-d.X, wy-d.Y, wz-d.Z
			distance = math.Sqrt(dx*dx + dy*dy + dz*dz)
		} else {
			return
		}
	}
	if distance < 1e-3 {
		return
	}
	step := math.Min(dragonOrbitWaypointSpeed, distance)
	d.X += dx / distance * step
	d.Y += dy / distance * step
	d.Z += dz / distance * step
	d.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
}

// advanceDragonOrbitLocked 推进正式盘旋阶段：确保节点已按末地高度图生成，
// 路径为空时按原版 DragonHoldingPatternPhase.findNewTarget 的规则选择目标
// 节点并用 A* 生成路径，然后沿路径移动。调用方持有 entityMu。
func (s *Server) advanceDragonOrbitLocked(d *dragonEntity) {
	if d == nil {
		return
	}
	var w *world.World
	if s != nil {
		w = s.worldFor(d.Dim)
	}
	d.ensureDragonNodes(w)
	crystalsAlive := 0
	if s != nil {
		for _, crystal := range s.dragonCrystals {
			if crystal != nil && !crystal.Dead && crystal.Dim == world.DimensionEnd {
				crystalsAlive++
			}
		}
	}
	innerOnly := crystalsAlive == 0
	if len(d.Brain.Path) == 0 {
		minIndex := 0
		if innerOnly {
			minIndex = 12
		}
		current := d.dragonFindClosestNode(d.X, d.Y, d.Z, minIndex)
		if s != nil {
			if s.nextInt(8) == 0 {
				d.Brain.Clockwise = !d.Brain.Clockwise
			}
		} else if !d.Brain.Clockwise {
			// 保留零值调用方的顺时针默认；显式 false 时由测试设置。
		}
		target := dragonHoldingTargetNode(current, d.Brain.Clockwise, innerOnly)
		path := d.dragonFindPath(current, target, minIndex)
		if len(path) > 1 {
			d.Brain.Path = append(d.Brain.Path[:0], path[1:]...)
		} else if len(path) == 1 && path[0] != current {
			d.Brain.Path = append(d.Brain.Path[:0], path[0])
		} else {
			d.Brain.Path = append(d.Brain.Path[:0], target)
		}
		d.Brain.Waypoint = d.Brain.Path[0]
	}
	d.advanceAlongDragonPath()
}
