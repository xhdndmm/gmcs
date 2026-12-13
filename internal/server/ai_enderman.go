//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"

	"gmcs/internal/world"
)

// 末影人放置携带方块（EnderManLeaveBlockGoal）。
//
// 现有 enderman.go 只实现拾取（EnderManPickUpBlockGoal）；原版放置目标
// 依赖每个可持有方块的 getStateForPlacement/canSurvive/实体碰撞检查，
// 因此当时没有实现。这里补充一个可测试的近似：
//   - 每 tick 1/2000 概率尝试（原版 level.random.nextInt(2000) == 0）；
//   - 在脚下水平 ±1 格、向上 0–2 格范围内随机采样；
//   - 目标格必须是空气，下方必须是可站立支撑（顶面满格），先试目标格
//     再试下方一格（原版 tick 的两次 canPlaceBlock）；
//   - 不建模方块自身 canSurvive（花/植物需要特定支撑）与实体碰撞，属于
//     已知近似。
//
// 调用方必须持有 entityMu；mobGriefing 关闭时不放置。
const (
	// endermanLeaveChance 是原版 EnderManLeaveBlockGoal 的 1/2000 触发概率。
	endermanLeaveChance = 2000
)

// pendingEndermanBlockPlace 是一次在 entityMu 解锁后广播的方块放置。
type pendingEndermanBlockPlace struct {
	dim     world.Dimension
	x, y, z int
	state   uint16
}

// endermanCanPlaceCarried 报告携带方块能否放在 (x, y, z)：目标格为空气
// （含 cave_air/void_air）且下方有顶面满格的支撑。水/岩浆既不是空气也
// 不是可站立支撑，会被自然拒绝。
func (s *Server) endermanCanPlaceCarried(w *world.World, x, y, z int, carried uint16) bool {
	if w == nil || carried == world.AirBlock {
		return false
	}
	if !s.isAirState(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	return mobSupportingState(w.BlockAtNoLoad(x, y-1, z))
}

// endermanPlaceCarriedAt 尝试把末影人携带的方块放在指定位置；成功时清除
// m.CarriedBlock 并返回 true。调用方必须持有 entityMu。
func (s *Server) endermanPlaceCarriedAt(w *world.World, m *mob, x, y, z int) bool {
	if m == nil || m.Kind != mobEnderman || m.Dead || m.CarriedBlock == 0 {
		return false
	}
	if !s.endermanCanPlaceCarried(w, x, y, z, m.CarriedBlock) {
		return false
	}
	if !w.SetBlock(x, y, z, m.CarriedBlock) {
		return false
	}
	m.CarriedBlock = 0
	return true
}

// endermanLeaveBlockStep 结算末影人一帧的放置判定。roll 由调用方传入
// nextRandom()，roll%2000 == 0 时尝试放置（把随机源留在调用方便于测试）。
// 成功时返回待广播的方块放置；世界已在本函数内更新。调用方必须持有
// entityMu。
func (s *Server) endermanLeaveBlockStep(w *world.World, m *mob, roll uint64) (pendingEndermanBlockPlace, bool) {
	if m == nil || m.Kind != mobEnderman || m.Dead || w == nil || m.CarriedBlock == 0 ||
		!s.rules.mobGriefing.Load() || roll%endermanLeaveChance != 0 {
		return pendingEndermanBlockPlace{}, false
	}
	random := func() float64 {
		return float64(s.nextRandom()%1_000_000) / 1_000_000
	}
	// 原版 EnderManLeaveBlockGoal.tick：x/z 取 [pos-1, pos+1)，y 取
	// [pos, pos+2)，各用一个 nextDouble()。
	x := int(math.Floor(m.X - 1 + random()*2))
	y := int(math.Floor(m.Y + random()*2))
	z := int(math.Floor(m.Z - 1 + random()*2))
	carried := m.CarriedBlock
	for _, pos := range [][3]int{{x, y, z}, {x, y - 1, z}} {
		if !s.endermanPlaceCarriedAt(w, m, pos[0], pos[1], pos[2]) {
			continue
		}
		return pendingEndermanBlockPlace{
			dim: m.Dim, x: pos[0], y: pos[1], z: pos[2], state: carried,
		}, true
	}
	return pendingEndermanBlockPlace{}, false
}

// applyEndermanBlockPlace 在 entityMu 解锁后广播放置后的方块状态与
// block_place 振动。
func (s *Server) applyEndermanBlockPlace(place pendingEndermanBlockPlace) {
	w := s.worldFor(place.dim)
	if w == nil || w.BlockAtNoLoad(place.x, place.y, place.z) != place.state {
		return
	}
	s.broadcastBlockUpdate(place.dim, place.x, place.y, place.z, int32(place.state))
	s.emitVibration(place.dim, float64(place.x)+0.5, float64(place.y)+0.5,
		float64(place.z)+0.5, vibrationBlockPlace)
}
