//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strconv"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 火方块：打火石/发射器点燃，tick 逻辑按原版 FireBlock 反汇编移植。
//
// 对照来源：官方 1.21.11 服务端 jar（FireBlock = ecv、BaseFireBlock = dzd、
// SoulFireBlock = ehq、ServerLevel.canSpreadFireAround、ChunkMap.anyPlayerCloseEnoughTo、
// EnvironmentAttributes.INCREASED_FIRE_BURNOUT）；可燃数值表见
// internal/registry/fire_flammables.go。
//
//   - 放置（原版 FlintAndSteelItem.useOn → BaseFireBlock.canBePlacedAt/getState）：
//     目标必须是空气且放置的火焰状态能存活；下方属于
//     minecraft:soul_fire_base_blocks（灵魂沙/灵魂土）时放置灵魂火；
//   - 排程：放置时、每次 tick 以及 checkBurnOut/蔓延新生成的火方块都按
//     getFireTickDelay = 30 + rand(0..9) 排程（原版 FireBlock.onPlace）；
//     灵魂火没有 tick（原版 SoulFireBlock 未覆写 tick），不推进、不蔓延、不自行熄灭；
//   - 玩家半径（原版 1.21.11 新增游戏规则 fire_spread_radius_around_player，默认 128）：
//     128 格内存在非旁观玩家时火焰才推进/蔓延，否则只重新排程
//     （远处火焰既不熄灭也不蔓延；区块未加载时同样只重新排程）；
//   - 普通火每次推进：age += rand(0..2)/2（上限 15）；六邻域内无可燃方块时，
//     下方顶面完整且 age ≤ 3 才保留，否则熄灭；有可燃方块时 age 到 15 后
//     每 tick 有 1/4 概率在“下方不是可燃方块”时熄灭；
//   - 燃烧判定（checkBurnOut）：对自身六邻域分别按 300/300/250/250/300/300 的
//     基数判定，命中后按 rand(age+10) < 5 决定“点燃该方块（age + rand(0..4)/4）”
//     或“直接烧毁（移除）”；被点燃方块是 TNT 时点燃 TNT；
//   - 蔓延：3×3×6 区域内以空气为目标，按周围可燃度、自身 age 与难度决定是否起火
//     （公式与随机数消耗顺序见 tickFire）；火焰自身位置下雨时不蔓延；
//   - 群系属性（原版环境属性 minecraft:gameplay/increased_fire_burnout，原版在
//     蘑菇岛/尖峭山峰/沼泽/红树林沼泽/雪坡/竹林/冰封山峰/丛林为 true）：
//     燃烧判定基数 −50、蔓延概率减半；gmcs 只在已加载区块中查询群系，
//     对应 gmcs 会生成的群系为沼泽、丛林、雪坡、冰封山峰（其余 4 个原版群系不生成）；
//   - 已知偏差：没有难度设置（按原版默认 Easy、难度 ID 1；原版 Hard 会显著
//     提高蔓延概率）、连接面属性恒为 true（仅影响客户端渲染）、没有传送门
//     （原版火焰可放置在传送门附近）、空气判定只认 air（原版还含
//     cave_air/void_air）。
const (
	fireBlockName     = "minecraft:fire"
	soulFireBlockName = "minecraft:soul_fire"
	// fireMaxAge 是火的最大 age 属性值（原版 15）。
	fireMaxAge = 15
	// fireIncreasedBurnoutReduction 是群系属性开启时燃烧判定基数的减少量（原版 -50）。
	fireIncreasedBurnoutReduction = 50
)

// firePlacementState 返回在 (x, y, z) 放置火焰时应使用的方块状态
// （原版 BaseFireBlock.getState + FireBlock.getStateForPlacement）：
// 下方属于 minecraft:soul_fire_base_blocks 时为灵魂火（没有 age 属性），
// 否则为 age 指定的普通火。连接面属性（east/north/south/up/west）近似的
// 取 true，只影响客户端渲染。
var (
	fireStatesOnce sync.Once
	fireAgeStates  [fireMaxAge + 1]uint16
	fireAgeStateOK [fireMaxAge + 1]bool
	soulFireState  uint16
	soulFireOK     bool
)

func initFireStates() {
	fireStatesOnce.Do(func() {
		soulFireState, soulFireOK = registry.BlockStateWithProps(soulFireBlockName, nil)
		for age := 0; age <= fireMaxAge; age++ {
			fireAgeStates[age], fireAgeStateOK[age] = registry.BlockStateWithProps(fireBlockName, map[string]string{
				"age":   strconv.Itoa(age),
				"east":  "true",
				"north": "true",
				"south": "true",
				"up":    "true",
				"west":  "true",
			})
		}
	})
}

type r1607FireFlammableEntry struct {
	encouragement uint8
	flammability  uint8
}

type r1607FireData struct {
	soulFireBase          [1024]uint64
	infiniburn            [3][1024]uint64
	tnt                   [1024]uint64
	campfire              [1024]uint64
	increasedBurnoutBiome [1024]uint64
	flammable             [65536]r1607FireFlammableEntry
	fireMeta              []uint8 // 0=none, 0x80=soul_fire, 0x40|age=fire
}

func r1607FireDimIdx(dim world.Dimension) int {
	switch dim {
	case world.DimensionNether:
		return 1
	case world.DimensionEnd:
		return 2
	default:
		return 0
	}
}

var r1607FireTables = sync.OnceValue(func() *r1607FireData {
	data := &r1607FireData{}
	var tmpMeta [65536]uint8
	maxMeta := 0
	for id := 1; id < 65536; id++ {
		state := uint16(id)
		if registry.BlockTagContains("minecraft:soul_fire_base_blocks", state) {
			r1607BitSet(&data.soulFireBase, state)
		}
		if registry.BlockTagContains("minecraft:infiniburn_overworld", state) {
			r1607BitSet(&data.infiniburn[0], state)
		}
		if registry.BlockTagContains("minecraft:infiniburn_nether", state) {
			r1607BitSet(&data.infiniburn[1], state)
		}
		if registry.BlockTagContains("minecraft:infiniburn_end", state) {
			r1607BitSet(&data.infiniburn[2], state)
		}
		if enc, flam := registry.FireFlammability(state); enc > 0 || flam > 0 {
			data.flammable[id] = r1607FireFlammableEntry{
				encouragement: uint8(enc),
				flammability:  uint8(flam),
			}
		}
		if name, ok := registry.BlockNameByState(state); ok {
			if name == "minecraft:tnt" {
				r1607BitSet(&data.tnt, state)
			} else if isCampfireBlockName(name) {
				r1607BitSet(&data.campfire, state)
			} else if name == soulFireBlockName {
				tmpMeta[id] = 0x80
				maxMeta = id
			} else if name == fireBlockName {
				if _, props, pOK := registry.StateProps(state); pOK {
					age := 0
					ageStr := props["age"]
					if len(ageStr) == 1 && ageStr[0] >= '0' && ageStr[0] <= '9' {
						age = int(ageStr[0] - '0')
					} else if len(ageStr) == 2 && ageStr[0] == '1' && ageStr[1] >= '0' && ageStr[1] <= '5' {
						age = 10 + int(ageStr[1]-'0')
					} else if parsed, err := strconv.Atoi(ageStr); err == nil && parsed >= 0 && parsed <= fireMaxAge {
						age = parsed
					}
					tmpMeta[id] = 0x40 | uint8(age)
					maxMeta = id
				}
			}
		}
	}
	if maxMeta > 0 {
		data.fireMeta = make([]uint8, maxMeta+1)
		copy(data.fireMeta, tmpMeta[:maxMeta+1])
	}
	for biomeID, enabled := range fireIncreasedBurnoutBiomes() {
		if enabled {
			r1607BitSet(&data.increasedBurnoutBiome, biomeID)
		}
	}
	return data
})

func r1607FireMetaOf(tbl *r1607FireData, state uint16) uint8 {
	if int(state) >= len(tbl.fireMeta) {
		return 0
	}
	return tbl.fireMeta[state]
}

func (s *Server) firePlacementState(w *world.World, x, y, z, age int) (uint16, string, bool) {
	initFireStates()
	if _, ok := world.SectionIndex(y - 1); ok {
		if r1607BitTest(&r1607FireTables().soulFireBase, w.BlockAtNoLoad(x, y-1, z)) {
			return soulFireState, soulFireBlockName, soulFireOK
		}
	}
	state, ok := fireStateForAge(fireBlockName, age)
	return state, fireBlockName, ok
}

// fireStateForAge 构造火焰方块状态（含 5 个连接面属性，默认全部 true）。
func fireStateForAge(name string, age int) (uint16, bool) {
	if name == fireBlockName && age >= 0 && age <= fireMaxAge {
		initFireStates()
		return fireAgeStates[age], fireAgeStateOK[age]
	}
	return registry.BlockStateWithProps(name, map[string]string{
		"age":   strconv.Itoa(age),
		"east":  "true",
		"north": "true",
		"south": "true",
		"up":    "true",
		"west":  "true",
	})
}

// fireCanSurvive 报告火焰在当前位置能否存活（原版 FireBlock.canSurvive /
// SoulFireBlock.canSurvive）：普通火要求下方顶面完整或六邻域内有可燃方块；
// 灵魂火要求下方属于 minecraft:soul_fire_base_blocks。
func (s *Server) fireCanSurvive(w *world.World, name string, pos [3]int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(pos[1] - 1); !ok {
		return false
	}
	below := w.BlockAtNoLoad(pos[0], pos[1]-1, pos[2])
	if name == soulFireBlockName {
		return r1607BitTest(&r1607FireTables().soulFireBase, below)
	}
	return s.faceSturdy(below, "up") || s.fireNearFuel(w, pos)
}

// placeFireAt 按原版打火石/发射器的放置规则在 (x, y, z) 放置火焰：
// 目标必须是空气，且放置的火焰状态必须能存活（原版 BaseFireBlock.canBePlacedAt）；
// 下方为灵魂沙/灵魂土时放置灵魂火。成功返回 true。
func (s *Server) placeFireAt(w *world.World, dim world.Dimension, x, y, z int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if w.BlockAtNoLoad(x, y, z) != world.AirBlock {
		return false
	}
	state, name, ok := s.firePlacementState(w, x, y, z, 0)
	if !ok || !s.fireCanSurvive(w, name, [3]int{x, y, z}) {
		return false
	}
	if !w.SetBlockLoaded(x, y, z, state) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(state))
	s.updateRedstoneAround(dim, x, y, z)
	if name == fireBlockName {
		// 灵魂火没有 tick（原版 SoulFireBlock 不排程）。
		s.scheduleRedstoneTick(dim, [3]int{x, y, z}, fireTickDelay(s))
	}
	return true
}

// fireTickDelay 返回下一次火焰推进的延迟（原版 30 + rand(0..9)）。
func fireTickDelay(s *Server) int {
	return 30 + int(s.nextRandom()%10)
}

// tryUseFlintAndSteelFire 处理打火石的常规使用（原版 FlintAndSteelItem.useOn
// 的非营火分支）：点击 TNT 时点燃 TNT，否则在被点击面外侧尝试放置火。
// 返回 true 表示已处理（调用方跳过后续流程）。
func (s *Server) tryUseFlintAndSteelFire(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	if w == nil || (player != nil && (player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator))) {
		return false
	}
	dim := w.Dimension()
	tbl := r1607FireTables()
	if r1607BitTest(&tbl.campfire, current) && !campfireLitOf(current) {
		next, ok := campfireLitState(current, true)
		if !ok || !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
		s.broadcastToNearby(dim,
			protocol.EncodeSoundEffect(s.soundFlintUse, protocol.SoundCategoryBlock,
				float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, 1, 1, 0),
			float64(use.X), float64(use.Z), s.playerSnapshot())
		return true
	}
	if r1607BitTest(&tbl.tnt, current) {
		if !s.primeTntBlock(dim, w, use.X, use.Y, use.Z) {
			return false
		}
		s.broadcastToNearby(dim,
			protocol.EncodeSoundEffect(s.soundFlintUse, protocol.SoundCategoryBlock,
				float64(use.X)+0.5, float64(use.Y)+0.5, float64(use.Z)+0.5, 1, 1, 0),
			float64(use.X), float64(use.Z), s.playerSnapshot())
		return true
	}
	if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return false
	}
	offset := blockFaceOffsets[use.Direction]
	tx, ty, tz := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	if !s.placeFireAt(w, dim, tx, ty, tz) {
		return false
	}
	s.broadcastToNearby(dim,
		protocol.EncodeSoundEffect(s.soundFlintUse, protocol.SoundCategoryBlock,
			float64(tx)+0.5, float64(ty)+0.5, float64(tz)+0.5, 1, 1, 0),
		float64(tx), float64(tz), s.playerSnapshot())
	return true
}

// fireNeighborOffsets 是原版 Direction.values() 的六邻域顺序
// （DOWN、UP、NORTH、SOUTH、WEST、EAST）；保持一致可让随机数消耗顺序与原版相同。
var fireNeighborOffsets = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

// fireIsFuel 报告方块状态是否为燃料（原版 FireBlock.isFuel：鼓励值 > 0）。
func (s *Server) fireIsFuel(state uint16) bool {
	return r1607FireTables().flammable[state].encouragement > 0
}

// fireNearFuel 报告位置六邻域内是否存在可燃方块（原版 FireBlock.isNearFuel）。
func (s *Server) fireNearFuel(w *world.World, pos [3]int) bool {
	flammable := &r1607FireTables().flammable
	for _, offset := range fireNeighborOffsets {
		y := pos[1] + offset[1]
		if _, ok := world.SectionIndex(y); !ok {
			continue
		}
		if flammable[w.BlockAtNoLoad(pos[0]+offset[0], y, pos[2]+offset[2])].encouragement > 0 {
			return true
		}
	}
	return false
}

// fireIgniteOdds 返回目标位置的引燃值（原版 FireBlock.getIgniteOdds）：
// 目标不是空气时为 0，否则取六邻域可燃度的最大值。
func (s *Server) fireIgniteOdds(w *world.World, x, y, z int) int {
	if w.BlockAtNoLoad(x, y, z) != world.AirBlock {
		return 0
	}
	flammable := &r1607FireTables().flammable
	odds := 0
	for _, offset := range fireNeighborOffsets {
		ny := y + offset[1]
		if _, ok := world.SectionIndex(ny); !ok {
			continue
		}
		encouragement := int(flammable[w.BlockAtNoLoad(x+offset[0], ny, z+offset[2])].encouragement)
		if encouragement > odds {
			odds = encouragement
		}
	}
	return odds
}

// fireInfiniburnTag 返回维度对应的“永久燃烧”方块标签（原版 dimensionType.infiniburn()）。
func fireInfiniburnTag(dim world.Dimension) string {
	switch dim {
	case world.DimensionNether:
		return "minecraft:infiniburn_nether"
	case world.DimensionEnd:
		return "minecraft:infiniburn_end"
	default:
		return "minecraft:infiniburn_overworld"
	}
}

// fireSpreadAllowed 报告该位置是否允许火焰推进与蔓延
// （原版 ServerLevel.canSpreadFireAround → 规则 fire_spread_radius_around_player，
// 默认 128 格；ChunkMap.anyPlayerCloseEnoughTo 用玩家实体位置与方块角点的三维
// 欧氏距离与半径比较，旁观者不计入）。gmcs 无游戏规则，按默认值处理。
func (s *Server) fireSpreadAllowed(dim world.Dimension, pos [3]int) bool {
	radius := float64(s.rules.fireSpreadRadiusValue())
	if radius < 0 {
		return true
	}
	if radius == 0 {
		return false
	}
	radiusSquared := radius * radius
	for _, player := range s.playerSnapshot() {
		if player == nil || player.dimensionID() != dim || player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		x, y, z, _, _ := player.playerPosition()
		dx := x - float64(pos[0])
		dy := y - float64(pos[1])
		dz := z - float64(pos[2])
		if dx*dx+dy*dy+dz*dz < radiusSquared {
			return true
		}
	}
	return false
}

// fireIncreasedBurnoutBiomes 是设置了原版环境属性
// minecraft:gameplay/increased_fire_burnout 的群系中 gmcs 会生成的那部分。
var fireIncreasedBurnoutBiomes = sync.OnceValue(func() map[uint16]bool {
	// 原版另有 mushroom_fields、jagged_peaks、mangrove_swamp、bamboo_jungle，
	// gmcs 的世界生成不会产生这些群系。
	names := []string{
		"minecraft:swamp",
		"minecraft:jungle",
		"minecraft:snowy_slopes",
		"minecraft:frozen_peaks",
	}
	biomes := make(map[uint16]bool, len(names))
	for _, name := range names {
		if id, ok := registry.SyncEntryID("minecraft:worldgen/biome", name); ok {
			biomes[uint16(id)] = true
		}
	}
	return biomes
})

// fireIncreasedBurnout 报告位置所在群系是否设置了原版环境属性
// minecraft:gameplay/increased_fire_burnout（区块未加载时按 false 处理）。
func (s *Server) fireIncreasedBurnout(w *world.World, pos [3]int) bool {
	if w == nil {
		return false
	}
	biome, ok := w.BiomeAt(pos[0], pos[2])
	if !ok {
		return false
	}
	return r1607BitTest(&r1607FireTables().increasedBurnoutBiome, biome)
}

// fireCheckBurnOut 处理火焰对相邻方块的燃烧判定（原版 FireBlock.checkBurnOut）：
// chance 是判定基数（水平 300、垂直 250，群系属性开启时整体再减 50），
// age 是当前火焰的 age。
func (s *Server) fireCheckBurnOut(w *world.World, dim world.Dimension, pos [3]int, chance, age int) {
	if w == nil {
		return
	}
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return
	}
	target := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	s.fireCheckBurnOutWithTarget(w, dim, pos, target, chance, age)
}

// fireCheckBurnOutWithTarget 与 fireCheckBurnOut 相同，但复用调用方已读取的 target；
// 返回 true 表示修改了目标方块（调用方据此失效 spreadBox）。
func (s *Server) fireCheckBurnOutWithTarget(w *world.World, dim world.Dimension, pos [3]int, target uint16, chance, age int) bool {
	return s.r2405FireCheckBurnOutWithTarget(w, dim, pos, target, chance, age, r1607FireTables())
}

func (s *Server) r2405FireCheckBurnOutWithTarget(w *world.World, dim world.Dimension, pos [3]int, target uint16, chance, age int, tbl *r1607FireData) bool {
	if _, ok := world.SectionIndex(pos[1]); !ok {
		return false
	}
	flammability := int(tbl.flammable[target].flammability)
	// 原版无论可燃度是否为 0 都会消耗一次随机数，这里保持一致。
	if s.nextInt(chance) >= flammability {
		return false
	}
	modified := false
	// 原版：随机判定通过后，若目标位置正在下雨（看不到天空）则不点燃，
	// 直接进入“烧毁该方块”分支（FireBlock.checkBurnOut）。
	if s.nextInt(age+10) < 5 && !s.isRainingAt(dim, pos[0], pos[1], pos[2]) {
		newAge := age + s.nextInt(5)/4
		if newAge > fireMaxAge {
			newAge = fireMaxAge
		}
		if state, name, ok := s.firePlacementState(w, pos[0], pos[1], pos[2], newAge); ok {
			if w.SetBlockLoaded(pos[0], pos[1], pos[2], state) {
				modified = true
				_ = w.RemoveBlockEntity(pos[0], pos[1], pos[2])
				s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(state))
				s.removeDoublePlantPair(w, dim, pos[0], pos[1], pos[2], target)
				s.removeDoorPair(w, dim, pos[0], pos[1], pos[2], target)
				s.removeBedPair(w, dim, pos[0], pos[1], pos[2], target)
				s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
				// 新生成的火方块由 onPlace 自行排程（原版 FireBlock.onPlace）；
				// 否则被点燃的方块永远不会推进/熄灭。灵魂火没有 tick，不排程。
				if name == fireBlockName {
					s.scheduleRedstoneTick(dim, pos, fireTickDelay(s))
				}
			}
		}
	} else if w.SetBlockLoaded(pos[0], pos[1], pos[2], world.AirBlock) {
		modified = true
		_ = w.RemoveBlockEntity(pos[0], pos[1], pos[2])
		s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
		s.removeDoublePlantPair(w, dim, pos[0], pos[1], pos[2], target)
		s.removeDoorPair(w, dim, pos[0], pos[1], pos[2], target)
		s.removeBedPair(w, dim, pos[0], pos[1], pos[2], target)
		s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
	}
	// 原版：被点燃的方块是 TNT 时点燃 TNT（FireBlock.checkBurnOut → TntBlock.primeTnt）。
	if r1607BitTest(&tbl.tnt, target) {
		s.primeTntBlock(dim, w, pos[0], pos[1], pos[2])
		modified = true
	}
	return modified
}

// tickFire 是普通火方块的一次计划刻（原版 FireBlock.tick 的完整移植）。
func (s *Server) tickFire(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if w == nil {
		return
	}
	tbl := r1607FireTables()
	meta := r1607FireMetaOf(tbl, state)
	if meta == 0 || (meta&0x80) != 0 {
		// 原版 SoulFireBlock 没有 tick：灵魂火不推进 age、不蔓延、不自行熄灭，
		// 这里不再重新排程（失去支撑由邻接方块更新路径处理）。
		return
	}
	age := int(meta & 0x0f)
	// 原版 tick 第一步就重新排程（无论后续走哪个分支）。
	s.scheduleRedstoneTick(dim, pos, fireTickDelay(s))
	if !w.ChunkLoaded(pos[0], pos[2]) {
		// 区块未加载时不做推进（原版只 tick 已加载区块），保留排程等待加载。
		return
	}
	if !s.fireSpreadAllowed(dim, pos) {
		// 原版：玩家半径之外只重新排程，不推进、不蔓延。
		return
	}
	// F45：火焰环境音按固定节拍广播（不改变火焰推进）。
	if (s.gameTicks.Load()+int64(pos[0]*31+pos[1]*17+pos[2]*13))%4 == 0 {
		s.playFireAmbientSoundF45(dim, pos)
	}
	s.r1607FireTickBodyAge(w, dim, pos, age, tbl)
}

// fireTickBody 执行一次火焰推进（原版 FireBlock.tick 在 canSurvive/年龄/
// 燃烧判定/蔓延部分的行为；区块与玩家半径门控在 tickFire 中）。
func (s *Server) fireTickBody(w *world.World, dim world.Dimension, pos [3]int, props map[string]string) {
	if w == nil {
		return
	}
	ageStr := props["age"]
	var age int
	if len(ageStr) == 1 && ageStr[0] >= '0' && ageStr[0] <= '9' {
		age = int(ageStr[0] - '0')
	} else if len(ageStr) == 2 && ageStr[0] == '1' && ageStr[1] >= '0' && ageStr[1] <= '5' {
		age = 10 + int(ageStr[1]-'0')
	} else if parsed, err := strconv.Atoi(ageStr); err == nil {
		age = parsed
	}
	s.r1607FireTickBodyAge(w, dim, pos, age, r1607FireTables())
}

func (s *Server) r1607FireTickBodyAge(w *world.World, dim world.Dimension, pos [3]int, age int, tbl *r1607FireData) {
	if w == nil {
		return
	}
	// 预读 5x8x5 区域（覆盖 3x3x6 蔓延目标、自身六邻域及其六邻域），
	// 把 fireCanSurvive/fireNearFuel/checkBurnOut/蔓延循环的数百次单格锁查询合并为 1 次。
	// 若后续燃烧判定或蔓延实际写入了方块，则失效并回退实时读取。
	const (
		boxSizeX = 5
		boxSizeY = 8
		boxSizeZ = 5
		// 自身 (pos) 在 spreadBox 中的坐标为 (2, 2, 2)。
		selfIdx = (2*boxSizeZ+2)*boxSizeY + 2
	)
	var spreadBox [boxSizeX * boxSizeY * boxSizeZ]uint16
	w.BlockBoxNoLoad(pos[0]-2, pos[1]-2, pos[2]-2, boxSizeX, boxSizeY, boxSizeZ, spreadBox[:])
	boxValid := true
	flammable := &tbl.flammable

	var belowID uint16
	_, belowOK := world.SectionIndex(pos[1] - 1)
	if belowOK {
		belowID = spreadBox[selfIdx-1]
	}
	belowSturdy := belowOK && s.faceSturdy(belowID, "up")
	// 从已预读的六邻域计算 nearFuel（顺序与 fireNeighborOffsets 一致）。
	nearFuel := false
	for _, offset := range fireNeighborOffsets {
		ny := pos[1] + offset[1]
		if _, ok := world.SectionIndex(ny); !ok {
			continue
		}
		nIdx := selfIdx + offset[0]*boxSizeZ*boxSizeY + offset[2]*boxSizeY + offset[1]
		if flammable[spreadBox[nIdx]].encouragement > 0 {
			nearFuel = true
			break
		}
	}
	if !belowSturdy && !nearFuel {
		// 原版：失去支撑时先移除，然后继续执行后面的分支（可能以新 age 重新放置）。
		s.removeFire(w, dim, pos)
	}
	infiniburn := r1607BitTest(&tbl.infiniburn[r1607FireDimIdx(dim)], belowID)
	// 原版：正在下雨且火焰附近（自身 + 四个水平邻居）下雨时，按
	// 0.2 + age × 0.03 的概率直接被浇灭（FireBlock.tick 中先于年龄推进结算）。
	// 降雨浇灭不受 infiniburn 影响：原版 FireBlock.tick 的降雨分支在
	// infiniburn 检查之外，下界岩上的火同样会被雨浇灭。
	if s.isRaining() && s.fireRainingAround(dim, pos[0], pos[1], pos[2]) &&
		s.fxNextFloat() < weatherFireExtinguishBase+float32(age)*weatherFireExtinguishPerAge {
		s.removeFire(w, dim, pos)
		return
	}
	newAge := age + s.nextInt(3)/2
	if newAge > fireMaxAge {
		newAge = fireMaxAge
	}
	if newAge != age {
		if updated, ok := fireStateForAge(fireBlockName, newAge); ok && w.SetBlockLoaded(pos[0], pos[1], pos[2], updated) {
			spreadBox[selfIdx] = updated
			s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(updated))
		}
	}
	if !infiniburn {
		if !nearFuel {
			// 原版：下方顶面不再完整，或顶面完整但 age 已超过 3 → 熄灭；
			// 只有“下方顶面完整且 age ≤ 3”的无燃料火焰才继续燃烧。
			if !belowSturdy || age > 3 {
				s.removeFire(w, dim, pos)
			}
			return
		}
		if age == fireMaxAge && s.nextInt(4) == 0 && flammable[belowID].encouragement == 0 {
			s.removeFire(w, dim, pos)
			return
		}
	}
	increasedBurnout := s.fireIncreasedBurnout(w, pos)
	// 燃烧判定：原版顺序为 EAST、WEST、下方、上方、NORTH、SOUTH，
	// 基数为 300/300/250/250/300/300（群系属性开启时整体 -50）。
	chance := 300
	if increasedBurnout {
		chance -= fireIncreasedBurnoutReduction
	}
	checkBurn := func(npos [3]int, nIdx, c int) {
		var target uint16
		if boxValid {
			target = spreadBox[nIdx]
		} else {
			target = w.BlockAtNoLoad(npos[0], npos[1], npos[2])
		}
		if s.r2405FireCheckBurnOutWithTarget(w, dim, npos, target, c, age, tbl) {
			boxValid = false
		}
	}
	checkBurn([3]int{pos[0] + 1, pos[1], pos[2]}, selfIdx+boxSizeZ*boxSizeY, chance)
	checkBurn([3]int{pos[0] - 1, pos[1], pos[2]}, selfIdx-boxSizeZ*boxSizeY, chance)
	checkBurn([3]int{pos[0], pos[1] - 1, pos[2]}, selfIdx-1, chance-fireIncreasedBurnoutReduction)
	checkBurn([3]int{pos[0], pos[1] + 1, pos[2]}, selfIdx+1, chance-fireIncreasedBurnoutReduction)
	checkBurn([3]int{pos[0], pos[1], pos[2] - 1}, selfIdx-boxSizeY, chance)
	checkBurn([3]int{pos[0], pos[1], pos[2] + 1}, selfIdx+boxSizeY, chance)
	// 原版：火焰自身位置下雨时不向周围空气蔓延（FireBlock.tick 的蔓延循环）。
	if s.isRainingAt(dim, pos[0], pos[1], pos[2]) {
		return
	}
	difficultyBonus := int(s.difficultyID()) * 7

	// 蔓延：原版循环顺序为 x → z → y（影响随机数消耗顺序，保持一致）。
	for dx := -1; dx <= 1; dx++ {
		for dz := -1; dz <= 1; dz++ {
			for dy := -1; dy <= 4; dy++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				tx, ty, tz := pos[0]+dx, pos[1]+dy, pos[2]+dz
				if _, ok := world.SectionIndex(ty); !ok {
					continue
				}
				// 原版：越往上越难蔓延（dy > 1 时每格基数 +100）。
				spreadChance := 100
				if dy > 1 {
					spreadChance += (dy - 1) * 100
				}
				var fuel int
				if boxValid {
					bx, by, bz := dx+2, dy+2, dz+2
					centerIdx := (bx*boxSizeZ+bz)*boxSizeY + by
					if spreadBox[centerIdx] == world.AirBlock {
						n0 := int(flammable[spreadBox[centerIdx-1]].encouragement)
						n1 := int(flammable[spreadBox[centerIdx+1]].encouragement)
						n2 := int(flammable[spreadBox[centerIdx-boxSizeY]].encouragement)
						n3 := int(flammable[spreadBox[centerIdx+boxSizeY]].encouragement)
						n4 := int(flammable[spreadBox[centerIdx-boxSizeZ*boxSizeY]].encouragement)
						n5 := int(flammable[spreadBox[centerIdx+boxSizeZ*boxSizeY]].encouragement)
						fuel = max(n0, n1, n2, n3, n4, n5)
					}
				} else {
					fuel = s.fireIgniteOdds(w, tx, ty, tz)
				}
				if fuel <= 0 {
					continue
				}
				// 原版公式：(可燃度 + 40 + 难度 × 7) / (age + 30)，群系属性开启时再除以 2。
				odds := (fuel + 40 + difficultyBonus) / (age + 30)
				if increasedBurnout {
					odds /= 2
				}
				if odds <= 0 {
					continue
				}
				if s.nextInt(spreadChance) > odds {
					continue
				}
				targetAge := age + s.nextInt(5)/4
				if targetAge > fireMaxAge {
					targetAge = fireMaxAge
				}
				if state, name, ok := s.firePlacementState(w, tx, ty, tz, targetAge); ok {
					if w.SetBlockLoaded(tx, ty, tz, state) {
						boxValid = false
						s.broadcastBlockUpdate(dim, tx, ty, tz, int32(state))
						s.updateRedstoneAround(dim, tx, ty, tz)
						// 蔓延生成的火方块同样由 onPlace 排程；灵魂火不排程。
						if name == fireBlockName {
							s.scheduleRedstoneTick(dim, [3]int{tx, ty, tz}, fireTickDelay(s))
						}
					}
				}
			}
		}
	}
}

// removeFire 移除火方块并广播（水流灌入、燃料耗尽或失去支撑时）。
func (s *Server) removeFire(w *world.World, dim world.Dimension, pos [3]int) {
	if w == nil {
		return
	}
	current := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	if r1607FireMetaOf(r1607FireTables(), current) == 0 {
		return
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], world.AirBlock) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(world.AirBlock))
	s.updateRedstoneAround(dim, pos[0], pos[1], pos[2])
}
