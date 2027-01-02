//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 末影人行为：随机/受击传送（近似原版瞬移）与
// EnderManPickUpBlockGoal 的方块拾取（DATA_CARRY_STATE + 死亡掉落）。
//
// 数值均为近似值，尚未与原版服务端逐项对照验证：
//   - 落点水平偏移取 ±endermanTeleportRange（原版 Enderman.teleport 使用
//     ±32 格随机偏移）；垂直方向由 mobGroundY 的搜索窗口判定，要求落点与
//     当前位置的高度差不超过同一范围。
//   - 每次传送最多尝试 endermanTeleportAttempts 个落点（近似原版
//     LivingEntity.randomTeleport 的有限次尝试）。
//   - endermanRandomTeleportChance 是随机刻传送概率的分母；原版没有对应的
//     随机刻常量，这里按“平均约 30 秒传送一次”取值。
const (
	endermanTeleportRange        = 32
	endermanTeleportAttempts     = 10
	endermanRandomTeleportChance = 600
	// endermanPickupChance 对应原版 EnderManPickUpBlockGoal 的
	// level.random.nextInt(20) == 0 触发概率。
	endermanPickupChance = 20
)

// pendingEndermanBlockChange 记录末影人拿起方块造成的世界变更。持锁时只
// 修改世界，解锁后再广播方块更新、破坏粒子/音效与 sculk 振动。
type pendingEndermanBlockChange struct {
	dim      world.Dimension
	x, y, z  int
	previous uint16
}

// pendingEndermanCarriedDrop 记录死亡末影人携带方块待生成的方块掉落
// （原版 Enderman.dropCustomDeathLoot 按方块战利品表掉落，而不是把方块
// 放回世界）。
type pendingEndermanCarriedDrop struct {
	dim   world.Dimension
	x     float64
	y     float64
	z     float64
	state uint16
}

// teleportEnderman 把末影人随机传送到附近的安全位置；附近没有可用落点时
// 保持原位并返回 false。调用方必须持有 entityMu。
func (s *Server) teleportEnderman(m *mob) bool {
	if s == nil || m == nil || !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return false
	}
	w := s.worldFor(m.Dim)
	if w == nil {
		return false
	}
	offsets := uint64(2*endermanTeleportRange + 1)
	for attempt := 0; attempt < endermanTeleportAttempts; attempt++ {
		dx := int(s.nextRandom()%offsets) - endermanTeleportRange
		dz := int(s.nextRandom()%offsets) - endermanTeleportRange
		newX, newZ := m.X+float64(dx), m.Z+float64(dz)
		if !isFiniteFloat64(newX) || !isFiniteFloat64(newZ) || !s.insideBorder(newX, newZ) {
			continue
		}
		floorX, floorZ := int(math.Floor(newX)), int(math.Floor(newZ))
		// 末影人传送是低频事件，目标区块按原版语义加载；mobGroundY 本身
		// 使用只读查询，不会在随后的地面搜索里反复触发加载。
		if _, err := w.Chunk(floorX>>4, floorZ>>4); err != nil {
			continue
		}
		groundY, ok := s.mobGroundY(w, m, floorX, floorZ,
			m.Y+endermanTeleportRange)
		if !ok || !isFiniteFloat64(groundY) || math.Abs(groundY-m.Y) > endermanTeleportRange {
			continue
		}
		m.X, m.Y, m.Z = newX, groundY, newZ
		return true
	}
	return false
}

// endermanHoldableState 报告方块状态是否属于 1.21.11 的
// #minecraft:enderman_holdable 方块标签（server-1.21.11.jar 的
// data/minecraft/tags/block/enderman_holdable.json）。标签数据已由
// registry 生成；空气永远不可拾取。
func endermanHoldableState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	return registry.BlockTagContains("minecraft:enderman_holdable", state)
}

var r1806EndermanDefaultStates = sync.OnceValue(func() map[uint16]uint16 {
	m := make(map[uint16]uint16, 32)
	for name, defaultState := range registry.BlockStateIDs {
		if !registry.BlockNameInTag("minecraft:enderman_holdable", name) {
			continue
		}
		if r, ok := registry.BlockStateRangeOf(defaultState); ok {
			for st := r.Start; st <= r.End; st++ {
				m[st] = defaultState
				if st == r.End {
					break
				}
			}
		} else {
			m[defaultState] = defaultState
		}
	}
	return m
})

// endermanDefaultCarriedState 返回方块默认状态 ID（原版拾取时保存
// Block.defaultBlockState()，例如雪地草方块会变成普通草方块、仙人掌
// age 归零）。未知方块返回 0。
func endermanDefaultCarriedState(state uint16) uint16 {
	if state == world.AirBlock {
		return 0
	}
	if def, ok := r1806EndermanDefaultStates()[state]; ok {
		return def
	}
	name, ok := registry.BlockNameByState(state)
	if !ok {
		return 0
	}
	defaultState, ok := registry.BlockStateIDs[name]
	if !ok {
		return 0
	}
	return defaultState
}

// endermanCarriedBlockName 返回持久化用的方块名（0/未知方块为空）。
func endermanCarriedBlockName(state uint16) string {
	if state == 0 {
		return ""
	}
	name, _ := registry.BlockNameByState(state)
	return name
}

var endermanPickupSampleTs = [2]float64{0.35, 0.7}

// endermanPickupPathClear 近似原版拾取前的视线判定：从末影人所在方块列
// 的中心到目标方块中心，忽略目标方块本身；水不阻挡，其他非空气方块
// 阻挡。
func endermanPickupPathClear(w *world.World, m *mob, x, y, z int) bool {
	if w == nil || m == nil || !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Z) {
		return false
	}
	startX := math.Floor(m.X) + 0.5
	startY := float64(y) + 0.5
	startZ := math.Floor(m.Z) + 0.5
	endX, endY, endZ := float64(x)+0.5, float64(y)+0.5, float64(z)+0.5
	for _, t := range endermanPickupSampleTs {
		sx := int(math.Floor(startX + (endX-startX)*t))
		sy := int(math.Floor(startY + (endY-startY)*t))
		sz := int(math.Floor(startZ + (endZ-startZ)*t))
		if sx == x && sy == y && sz == z {
			continue
		}
		state := w.BlockAt(sx, sy, sz)
		if state != world.AirBlock && !isWaterState(state) {
			return false
		}
	}
	return true
}

// endermanCarriedMetadata 返回 DATA_CARRY_STATE（索引 16，
// OPTIONAL_BLOCK_STATE 类型 15）的 Set Entity Data 包。
func endermanCarriedMetadata(id int32, state uint16) []byte {
	return protocol.EncodeEntityMetadataOptionalBlockState(
		id, protocol.EntityMetadataEndermanCarriedBlockIndex, int32(state))
}

// tickEndermanCarry 结算末影人拾取方块的一帧判定。原版
// EnderManPickUpBlockGoal 规则：空手、mobGriefing 开启、1/20 概率，在
// 脚下 ±2 水平、向上 0–2 格内随机选一格；目标属于
// #enderman_holdable、视线无遮挡时移除方块并保存其默认状态。
//
// 原版放置目标（EnderManLeaveBlockGoal）依赖每个可持有方块的
// getStateForPlacement/canSurvive/实体碰撞检查，gmcs 目前没有等价的
// 完整方块放置模型，因此这里不实现自动放置；携带方块只在死亡时按原版
// 战利品表掉落（见 dropEndermanCarriedBlock）。调用方必须持有 entityMu。
func (s *Server) tickEndermanCarry(w *world.World, m *mob, changes *[]pendingEndermanBlockChange) (mobEnvironment, bool) {
	if s == nil || m == nil || m.Kind != mobEnderman || m.Dead || w == nil || m.CarriedBlock != 0 || changes == nil {
		return mobEnvironment{}, false
	}
	if !isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return mobEnvironment{}, false
	}
	if !s.rules.mobGriefing.Load() {
		return mobEnvironment{}, false
	}
	if s.nextRandom()%endermanPickupChance != 0 {
		return mobEnvironment{}, false
	}
	x := int(math.Floor(m.X - 2 + (float64(s.nextRandom()%1_000_000)/1_000_000)*4))
	y := int(math.Floor(m.Y + (float64(s.nextRandom()%1_000_000)/1_000_000)*3))
	z := int(math.Floor(m.Z - 2 + (float64(s.nextRandom()%1_000_000)/1_000_000)*4))
	state := w.BlockAt(x, y, z)
	if !endermanHoldableState(state) || !endermanPickupPathClear(w, m, x, y, z) {
		return mobEnvironment{}, false
	}
	carried := endermanDefaultCarriedState(state)
	if carried == 0 || !w.SetBlock(x, y, z, world.AirBlock) {
		return mobEnvironment{}, false
	}
	m.CarriedBlock = carried
	*changes = append(*changes, pendingEndermanBlockChange{
		dim: m.Dim, x: x, y: y, z: z, previous: state,
	})
	return mobEnvironment{
		dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z,
		packets: [][]byte{endermanCarriedMetadata(m.ID, carried)},
	}, true
}

// dropEndermanCarriedBlock 按原版 Enderman.dropCustomDeathLoot 使用携带
// 方块的战利品表生成掉落（例如草方块掉泥土、黏土掉黏土球）；调用方负责
// 在锁外执行，并先按 doMobLoot 规则过滤。
func (s *Server) dropEndermanCarriedBlock(drop pendingEndermanCarriedDrop) {
	if s == nil || drop.state == 0 || !isFiniteFloat64(drop.x) || !isFiniteFloat64(drop.y) || !isFiniteFloat64(drop.z) {
		return
	}
	for _, spec := range s.blockDrops(drop.state, item.Empty()) {
		if spec.Item == "" || spec.Count <= 0 {
			continue
		}
		s.spawnMobLootItem(drop.dim, drop.x, drop.y, drop.z, spec.Item, spec.Count)
	}
}

// tickEndermanTeleport 结算末影人一帧的传送判定，返回本次传送需要广播的
// 传送音效（teleported 为 false 时不广播）。调用方必须持有 entityMu。
//
// 箭矢/投掷物的伤害在 tickMobs 之外的投射物结算里完成（见 damageMob），
// 因此这里用“生命值比上一帧下降 + 存在伤害来源（HurtByName/HurtByMobID）”
// 近似“刚被箭矢或投掷物击中”：环境伤害（着火/岩浆/溺水/仙人掌）不会写入
// 伤害来源，因此不会触发传送。近战路径已经在 handleAttack 内完成传送并同步
// PrevHealth，不会在这里重复触发。传送不改写 HurtByName/HurtByTicks 与
// TargetName，仇恨得以保留。
func (s *Server) tickEndermanTeleport(m *mob) (env mobEnvironment, teleported bool) {
	if s == nil || m == nil || m.Kind != mobEnderman || m.Dead ||
		!isFiniteFloat64(m.X) || !isFiniteFloat64(m.Y) || !isFiniteFloat64(m.Z) {
		return mobEnvironment{}, false
	}
	hurt := m.Health < m.PrevHealth && (m.HurtByName != "" || m.HurtByMobID != 0)
	m.PrevHealth = m.Health
	switch {
	case hurt:
		// 原版：被玩家伤害后敌视玩家。
		if m.HurtByName != "" {
			m.Angry = true
		}
	case m.Angry || m.TargetName != "":
		return mobEnvironment{}, false
	case s.nextRandom()%endermanRandomTeleportChance != 0:
		return mobEnvironment{}, false
	}
	fromX, fromY, fromZ := m.X, m.Y, m.Z
	if !s.teleportEnderman(m) {
		return mobEnvironment{}, false
	}
	// F45：起点与终点各广播一簇 portal 粒子。
	packets := make([][]byte, 1, 3)
	packets[0] = protocol.EncodeEntitySoundEffect(s.soundEndermanTeleport,
		protocol.SoundCategoryHostile, m.ID, 1, 1, 0)
	if packet := endermanTeleportParticlePacketF45(fromX, fromY, fromZ); packet != nil {
		packets = append(packets, packet)
	}
	if packet := endermanTeleportParticlePacketF45(m.X, m.Y, m.Z); packet != nil {
		packets = append(packets, packet)
	}
	return mobEnvironment{
		dim:     m.Dim,
		kind:    m.Kind,
		x:       m.X,
		z:       m.Z,
		packets: packets,
	}, true
}
