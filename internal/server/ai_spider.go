//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 蜘蛛攀爬。
//
// 原版 Spider.tick 每 tick 把 climbing 设为 horizontalCollision；当
// onClimbable() 为真且水平方向仍在碰撞时，LivingEntity.travel 每 tick
// 增加 0.2 的垂直速度（同时清除下落速度），因此蜘蛛可以沿墙、栅栏与
// 玻璃等任何有碰撞的方块向上爬。CaveSpider 继承 Spider，行为相同。
//
// gmcs 的生物移动是离散地面吸附（mobGroundY），没有逐 tick 的垂直速度
// 积分；这里用“面朝方向探测到碰撞就抬升 0.2 格”的步进近似该行为，并在
// 墙顶/天花板处停止，避免穿过方块。调用方必须持有 entityMu。
const (
	// spiderClimbSpeed 是每 tick 的攀爬高度（原版 onClimbable 的水平碰撞
	// 分支为 +0.2 格/tick）。
	spiderClimbSpeed = 0.2
	// spiderClimbProbe 是前方碰撞探测距离（略大于碰撞盒半宽 0.3）。
	spiderClimbProbe = 0.35
)

// spiderClimbKind 报告该种类是否具有蜘蛛攀爬能力。普通蜘蛛与洞穴蜘蛛
// 都继承原版 Spider 的攀爬逻辑。
func spiderClimbKind(kind mobKind) bool {
	return kind == mobSpider || kind == mobCaveSpider
}

// spiderClimbStep 让贴着墙的蜘蛛向上攀爬一格步长。返回 true 表示本 tick
// 的 Y 已增加，调用方需要同步位置。蜘蛛在水中、面朝方向没有碰撞或上方
// 被方块挡住时返回 false。
func (s *Server) spiderClimbStep(w *world.World, m *mob) bool {
	if w == nil || m == nil || m.Dead || !spiderClimbKind(m.Kind) {
		return false
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) || !isFiniteFloat32(m.Yaw) {
		return false
	}
	nextY := math.Round((m.Y+spiderClimbSpeed)*1_000_000) / 1_000_000
	if _, ok := world.SectionIndex(int(math.Floor(m.Y))); !ok {
		return false
	}
	if _, ok := world.SectionIndex(int(math.Floor(nextY))); !ok {
		return false
	}
	// 水中走游泳/漂浮分支，不触发 onClimbable 的攀爬加速。
	if mobBoxHasWater(w, mobBox(m.X, m.Y, m.Z)) {
		return false
	}
	// 原版攀爬沿实体朝向（yaw）发生；gmcs 的 yaw 约定为 0=+Z、90=-X。
	const r2005DegToRad = math.Pi / 180
	sinYaw, cosYaw := math.Sincos(float64(m.Yaw) * r2005DegToRad)
	forwardX, forwardZ := -sinYaw, cosYaw
	probe := mobBox(m.X+forwardX*spiderClimbProbe, m.Y, m.Z+forwardZ*spiderClimbProbe)
	if !w.Collides(probe) {
		return false
	}
	// 抬高后的碰撞盒仍必须为空，防止在墙顶或天花板下继续抬升穿模。
	if w.Collides(mobBox(m.X, m.Y+spiderClimbSpeed, m.Z)) {
		return false
	}
	// 量化到 1e-6 格：0.2 不是二进制精确值，多次累加会让墙顶判定出现
	// 浮点漂移（可能多爬一格）；量化后整数起点的攀爬高度稳定落在格边界。
	m.Y = nextY
	return true
}
