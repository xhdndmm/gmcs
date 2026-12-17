//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "math"

// Phase 4.2.3：EnderDragon 独立 Brain 适配器。
//
// 末影龙是独立 dragonEntity，不是 mobKind；因此不把 mob 结构强塞进
// mobAISpec.brain，而是提供独立的活动状态机与路径点推进：
//   - ORBIT：沿 12 个环形路径点循环盘旋（每次朝当前点移动，到达后切换）；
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
	default:
		return "none"
	}
}

type dragonBrainState struct {
	Activity dragonBrainActivity
	// Waypoint 是下一目标环形路径点索引（0..dragonOrbitWaypointCount-1）。
	Waypoint int
}

const (
	dragonOrbitWaypointCount  = 12
	dragonOrbitWaypointRadius = 40.0
	dragonOrbitWaypointSpeed  = 0.48
	dragonOrbitWaypointReach  = 1.5
)

func (d *dragonEntity) setBrainActivity(a dragonBrainActivity) {
	if d != nil {
		d.Brain.Activity = a
		d.Brain.Waypoint %= dragonOrbitWaypointCount
	}
}

// dragonOrbitWaypoint 返回第 index 个环形路径点坐标（围绕末地中心 0,0）。
func dragonOrbitWaypoint(index int) (x, y, z float64) {
	index %= dragonOrbitWaypointCount
	if index < 0 {
		index += dragonOrbitWaypointCount
	}
	angle := 2 * math.Pi * float64(index) / float64(dragonOrbitWaypointCount)
	x = math.Cos(angle) * dragonOrbitWaypointRadius
	z = math.Sin(angle) * dragonOrbitWaypointRadius
	y = dragonOrbitBaseY + math.Sin(angle*2)*4
	return x, y, z
}

// advanceOrbitWaypoint 让龙朝当前环形路径点前进一步；到达后推进到下一个
// 路径点。位置同步/广播仍由 tickDragon 在 entityMu 解锁后完成。
func (d *dragonEntity) advanceOrbitWaypoint() {
	if d == nil {
		return
	}
	if d.Brain.Waypoint < 0 || d.Brain.Waypoint >= dragonOrbitWaypointCount {
		d.Brain.Waypoint = 0
	}
	wx, wy, wz := dragonOrbitWaypoint(d.Brain.Waypoint)
	dx, dy, dz := wx-d.X, wy-d.Y, wz-d.Z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance <= dragonOrbitWaypointReach {
		d.Brain.Waypoint = (d.Brain.Waypoint + 1) % dragonOrbitWaypointCount
		wx, wy, wz = dragonOrbitWaypoint(d.Brain.Waypoint)
		dx, dy, dz = wx-d.X, wy-d.Y, wz-d.Z
		distance = math.Sqrt(dx*dx + dy*dy + dz*dz)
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
