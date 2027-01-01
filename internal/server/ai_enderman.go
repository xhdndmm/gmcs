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

// 末影人放置携带方块（EnderManLeaveBlockGoal）。
//
// 拾取见 enderman.go 的 tickEndermanCarry；本文件实现对应的放置目标：
//   - 每 tick 1/2000 概率尝试（原版 level.random.nextInt(2000) == 0）；
//   - 在脚下水平 ±1 格、向上 0–2 格范围内随机采样；
//   - 目标格必须是空气，下方必须是可站立支撑（顶面满格），先试目标格
//     再试下方一格（原版 tick 的两次 canPlaceBlock）；
//   - 新增 blockState.canSurvive 近似（见 endermanCarriedCanSurvive）：
//     植物类携带方块要求下方是泥土类/菌岩/灵魂土；
//   - 新增实体碰撞检查（见 endermanPlacementClear）：目标格不能被任何
//     生物/玩家碰撞盒占据。
//
// 调用方必须持有 entityMu；mobGriefing 关闭时不放置。
const (
	// endermanLeaveChance 是原版 EnderManLeaveBlockGoal 的 1/2000 触发概率。
	endermanLeaveChance = 2000
)

// endermanBushPlacementBlocks 是 enderman_holdable 标签里继承 BushBlock /
// MushroomBlock 的“植物类”方块：它们的 canSurvive 要求下方是合适的支撑
// （原版 BushBlock.mayPlaceOn = #minecraft:dirt 或耕地；菌类/菌索还允许菌岩
// 与灵魂土/灵魂沙），其余携带方块（土/沙/砾石/南瓜/西瓜/黏土/苔藓/菌岩/
// TNT 等完整方块）的 canSurvive 恒为 true。
var endermanBushPlacementBlocks = map[string]bool{
	"minecraft:dandelion":          true,
	"minecraft:torchflower":        true,
	"minecraft:poppy":              true,
	"minecraft:blue_orchid":        true,
	"minecraft:allium":             true,
	"minecraft:azure_bluet":        true,
	"minecraft:red_tulip":          true,
	"minecraft:orange_tulip":       true,
	"minecraft:white_tulip":        true,
	"minecraft:pink_tulip":         true,
	"minecraft:oxeye_daisy":        true,
	"minecraft:cornflower":         true,
	"minecraft:wither_rose":        true,
	"minecraft:lily_of_the_valley": true,
	"minecraft:open_eyeblossom":    true,
	"minecraft:closed_eyeblossom":  true,
	"minecraft:brown_mushroom":     true,
	"minecraft:red_mushroom":       true,
	"minecraft:warped_fungus":      true,
	"minecraft:crimson_fungus":     true,
	"minecraft:warped_roots":       true,
	"minecraft:crimson_roots":      true,
	"minecraft:cactus_flower":      true,
}

// pendingEndermanBlockPlace 是一次在 entityMu 解锁后广播的方块放置。
type pendingEndermanBlockPlace struct {
	dim     world.Dimension
	x, y, z int
	state   uint16
}

var endermanPlacementStateSets = sync.OnceValues(func() (bush, extraSupport map[uint16]struct{}) {
	bush = make(map[uint16]struct{}, len(endermanBushPlacementBlocks))
	extraSupport = make(map[uint16]struct{}, 5)
	for id := uint16(0); int(id) < registry.BlockWaterloggedStateCount; id++ {
		name, ok := registry.BlockNameByState(id)
		if !ok {
			continue
		}
		if endermanBushPlacementBlocks[name] {
			bush[id] = struct{}{}
			continue
		}
		switch name {
		case "minecraft:farmland", "minecraft:crimson_nylium", "minecraft:warped_nylium",
			"minecraft:soul_soil", "minecraft:soul_sand":
			extraSupport[id] = struct{}{}
		}
	}
	return bush, extraSupport
})

// endermanCarriedCanSurvive 近似原版 BlockState.canSurvive：植物类携带方块
// （见 endermanBushPlacementBlocks）要求下方是 #minecraft:dirt（含耕地）、
// 菌岩或灵魂土/灵魂沙；其它方块直接返回 true。
func endermanCarriedCanSurvive(carried, below uint16) bool {
	bush, extraSupport := endermanPlacementStateSets()
	if _, ok := bush[carried]; !ok {
		return true
	}
	if registry.BlockTagContains("minecraft:dirt", below) {
		return true
	}
	_, ok := extraSupport[below]
	return ok
}

// endermanPlacementClear 报告目标方块格内没有活体实体的碰撞盒。原版放置前
// 要求目标位置不被实体占据；gmcs 用整格立方与生物/玩家碰撞盒的重叠判定
// 近似该检查（跳过末影人自己）。调用方必须持有 entityMu。
func (s *Server) endermanPlacementClear(m *mob, x, y, z int, players []*session) bool {
	if s == nil || m == nil {
		return false
	}
	dim := m.Dim
	box := world.Box{
		MinX: float64(x), MinY: float64(y), MinZ: float64(z),
		MaxX: float64(x) + 1, MaxY: float64(y) + 1, MaxZ: float64(z) + 1,
	}
	for _, other := range s.mobs {
		if other == nil || other == m || other.Dead || other.Dim != dim {
			continue
		}
		if boxesOverlap(box, mobBox(other.X, other.Y, other.Z)) {
			return false
		}
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if boxesOverlap(box, playerBox(px, py, pz)) {
			return false
		}
	}
	return true
}

// endermanCanPlaceCarried 报告携带方块能否放在 (x, y, z)：目标格为空气
// （含 cave_air/void_air）、下方有顶面满格的支撑、方块自身 canSurvive 成立，
// 且目标格没有实体碰撞。水/岩浆既不是空气也不是可站立支撑，会被自然拒绝。
func (s *Server) endermanCanPlaceCarried(w *world.World, m *mob, x, y, z int, players []*session) bool {
	if s == nil || w == nil || m == nil || m.CarriedBlock == world.AirBlock {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if _, ok := world.SectionIndex(y - 1); !ok {
		return false
	}
	if !s.isAirState(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	below := w.BlockAtNoLoad(x, y-1, z)
	if !mobSupportingState(below) {
		return false
	}
	if !endermanCarriedCanSurvive(m.CarriedBlock, below) {
		return false
	}
	return s.endermanPlacementClear(m, x, y, z, players)
}

// endermanPlaceCarriedAt 尝试把末影人携带的方块放在指定位置；成功时清除
// m.CarriedBlock 并返回 true。调用方必须持有 entityMu。
func (s *Server) endermanPlaceCarriedAt(w *world.World, m *mob, x, y, z int, players []*session) bool {
	if s == nil || m == nil || m.Kind != mobEnderman || m.Dead || m.CarriedBlock == 0 {
		return false
	}
	if !s.endermanCanPlaceCarried(w, m, x, y, z, players) {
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
func (s *Server) endermanLeaveBlockStep(w *world.World, m *mob, roll uint64, players []*session) (pendingEndermanBlockPlace, bool) {
	if s == nil || m == nil || m.Kind != mobEnderman || m.CarriedBlock == 0 || m.Dead || w == nil ||
		!isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) ||
		roll%endermanLeaveChance != 0 || !s.rules.mobGriefing.Load() {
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
	candidates := [2][3]int{{x, y, z}, {x, y - 1, z}}
	for _, pos := range candidates {
		if !s.endermanPlaceCarriedAt(w, m, pos[0], pos[1], pos[2], players) {
			continue
		}
		return pendingEndermanBlockPlace{
			dim: m.Dim, x: pos[0], y: pos[1], z: pos[2], state: carried,
		}, true
	}
	return pendingEndermanBlockPlace{}, false
}

// tickEndermanLeaveBlockLocked 从服务端随机源抽取放置概率并结算末影人放置
// 携带方块（原版 EnderManLeaveBlockGoal，见 endermanLeaveBlockStep）。
// 调用方必须持有 entityMu。
func (s *Server) tickEndermanLeaveBlockLocked(w *world.World, m *mob, players []*session) (pendingEndermanBlockPlace, bool) {
	if s == nil {
		return pendingEndermanBlockPlace{}, false
	}
	return s.endermanLeaveBlockStep(w, m, s.nextRandom(), players)
}

// applyEndermanBlockPlace 在 entityMu 解锁后广播放置后的方块状态与
// block_place 振动。
func (s *Server) applyEndermanBlockPlace(place pendingEndermanBlockPlace) {
	if s == nil {
		return
	}
	w := s.worldFor(place.dim)
	if w == nil || w.BlockAtNoLoad(place.x, place.y, place.z) != place.state {
		return
	}
	s.broadcastBlockUpdate(place.dim, place.x, place.y, place.z, int32(place.state))
	s.emitVibration(place.dim, float64(place.x)+0.5, float64(place.y)+0.5,
		float64(place.z)+0.5, vibrationBlockPlace)
}
