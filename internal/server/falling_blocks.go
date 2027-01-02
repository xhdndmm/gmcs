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

// fallingBlock 是下落实体（沙/砂砾/混凝土粉末等）的服务器简化实现。
type fallingBlock struct {
	ID      int32
	UUID    [16]byte
	Dim     world.Dimension
	X, Y, Z float64
	State   uint16
	VelY    float64
	Age     int
	// FallDistance 是累计下落距离（格），供铁砧/坠落石钟乳落地伤害使用。
	// 它不写入 entities.json：服务器重启后从 0 重新累计。
	FallDistance float64
	// HurtEntities/FallDamagePerDistance/FallDamageMax 对应原版
	// FallingBlockEntity 的 hurtEntities/fallDamagePerDistance/fallDamageMax。
	// 铁砧沿用固定 2/40；坠落石钟乳由 PointedDripstoneBlock 按锥体长度设置。
	HurtEntities          bool
	FallDamagePerDistance float32
	FallDamageMax         float32
}

var fallingBlockNames = map[string]bool{
	"minecraft:sand":                       true,
	"minecraft:red_sand":                   true,
	"minecraft:gravel":                     true,
	"minecraft:white_concrete_powder":      true,
	"minecraft:orange_concrete_powder":     true,
	"minecraft:magenta_concrete_powder":    true,
	"minecraft:light_blue_concrete_powder": true,
	"minecraft:yellow_concrete_powder":     true,
	"minecraft:lime_concrete_powder":       true,
	"minecraft:pink_concrete_powder":       true,
	"minecraft:gray_concrete_powder":       true,
	"minecraft:light_gray_concrete_powder": true,
	"minecraft:cyan_concrete_powder":       true,
	"minecraft:purple_concrete_powder":     true,
	"minecraft:blue_concrete_powder":       true,
	"minecraft:brown_concrete_powder":      true,
	"minecraft:green_concrete_powder":      true,
	"minecraft:red_concrete_powder":        true,
	"minecraft:black_concrete_powder":      true,
	"minecraft:anvil":                      true,
	"minecraft:chipped_anvil":              true,
	"minecraft:damaged_anvil":              true,
	"minecraft:dragon_egg":                 true,
}

// fallingAnvilNames 是落地会伤害实体的落方块。原版只在
// FallingBlockEntity 打开 hurtEntities 的方块上伤害实体，当前实现中
// 只有铁砧三种损坏状态属于这一类；沙/砂砾/混凝土粉末/龙蛋不伤害实体。
var fallingAnvilNames = map[string]bool{
	"minecraft:anvil":         true,
	"minecraft:chipped_anvil": true,
	"minecraft:damaged_anvil": true,
}

// 原版 FallingBlockEntity 的落地伤害参数（fallDamageAmount/fallDamageMax，
// 铁砧沿用默认值）：每级下落 2 点，单次命中上限 40 点。
const (
	fallingAnvilDamagePerBlock = 2.0
	fallingAnvilDamageMax      = 40.0
	maxGlobalFallingBlocks     = 512
)

// fallingAnvilDamage 按原版 FallingBlockEntity 的落地结算计算铁砧对单个
// 实体的伤害：i = ceil(fallDistance - 1)，i <= 0 无伤害；否则
// damage = min(floor(i × 2), 40)。
//
// 近似点（未与原版反编译源码逐行核对）：原版使用落方块实体自身的
// fallDistance（包含落地当 tick 的位移、被流体/方块提前截断的部分），
// 这里使用本实现累计的垂直下落距离。
func fallingAnvilDamage(fallDistance float64) float32 {
	return fallingBlockHurtDamage(fallDistance, fallingAnvilDamagePerBlock, fallingAnvilDamageMax)
}

// fallingBlockHurtDamage 实现原版 FallingBlockEntity.causeFallDamage 的
// 伤害公式：i = ceil(fallDistance - 1)，damage = min(floor(i×perBlock), max)。
func fallingBlockHurtDamage(fallDistance, perBlock, maxDamage float64) float32 {
	if !isFiniteFloat64(fallDistance) || !isFiniteFloat64(perBlock) || !isFiniteFloat64(maxDamage) ||
		perBlock <= 0 || maxDamage <= 0 {
		return 0
	}
	steps := math.Ceil(fallDistance - 1)
	if steps <= 0 {
		return 0
	}
	return float32(math.Min(math.Floor(steps*perBlock), maxDamage))
}

// fallingBlockImpactDamage 返回落方块落地时对落点实体的伤害：普通落方块
// 返回 0，铁砧按 fallingAnvilDamage 结算。
func (s *Server) fallingBlockImpactDamage(state uint16, fallDistance float64) float32 {
	if r2205FallingStateTable()[state].flags&r2205FallFlagAnvil == 0 {
		return 0
	}
	return fallingAnvilDamage(fallDistance)
}

const (
	r2205FallFlagFalling uint8 = 1 << iota
	r2205FallFlagAnvil
	r2205FallFlagFree
	r2205FallFlagAnvilShatter
	r2205FallFlagHasDegrade
)

type r2205FallingStateEntry struct {
	flags       uint8
	_           uint8
	degradeNext uint16
}

var r2205FallingStateTable = sync.OnceValue(func() *[65536]r2205FallingStateEntry {
	table := new([65536]r2205FallingStateEntry)
	count := registry.BlockWaterloggedStateCount
	if count > len(table) {
		count = len(table)
	}
	for id := 0; id < count; id++ {
		st := uint16(id)
		var entry r2205FallingStateEntry
		name, props, propOK := registry.StateProps(st)
		hasName := propOK
		if !propOK {
			name, hasName = registry.BlockNameByState(st)
		}
		if st == world.AirBlock || registry.IsFireState(st) ||
			registry.IsWaterState(st) || registry.IsLavaState(st) ||
			(hasName && (name == "minecraft:air" || name == "minecraft:cave_air" || name == "minecraft:void_air")) ||
			registry.BlockTagContains("minecraft:replaceable", st) {
			entry.flags |= r2205FallFlagFree
		}
		if hasName && fallingBlockNames[name] {
			entry.flags |= r2205FallFlagFalling
		}
		if hasName && fallingAnvilNames[name] {
			entry.flags |= r2205FallFlagAnvil
			var target string
			switch name {
			case "minecraft:anvil":
				target = chippedAnvilBlockName
			case chippedAnvilBlockName:
				target = damagedAnvilBlockName
			case damagedAnvilBlockName:
				entry.flags |= r2205FallFlagAnvilShatter
			}
			if target != "" {
				if propOK {
					if next, ok := registry.BlockStateWithProps(target, map[string]string{"facing": props["facing"]}); ok {
						entry.degradeNext = next
						entry.flags |= r2205FallFlagHasDegrade
					}
				}
				if entry.flags&r2205FallFlagHasDegrade == 0 {
					if next, ok := registry.BlockStateIDs[target]; ok {
						entry.degradeNext = next
						entry.flags |= r2205FallFlagHasDegrade
					}
				}
			}
		}
		table[id] = entry
	}
	return table
})

// fallingBlockImpactDamageFor 额外支持实体自带 hurtEntities 参数（坠落石钟乳）。
func (s *Server) fallingBlockImpactDamageFor(f *fallingBlock) float32 {
	if f.HurtEntities {
		perBlock := float64(f.FallDamagePerDistance)
		maxDamage := float64(f.FallDamageMax)
		return fallingBlockHurtDamage(f.FallDistance, perBlock, maxDamage)
	}
	return s.fallingBlockImpactDamage(f.State, f.FallDistance)
}

// fallingBlockHitsBox 报告实体碰撞盒是否与落点方块格相交。原版用落方块
// 实体 0.98³ 的碰撞盒判定，这里用整格方块近似（相触不算）。
func fallingBlockHitsBox(box world.Box, bx, by, bz int) bool {
	return box.MaxX > float64(bx) && box.MinX < float64(bx+1) &&
		box.MaxY > float64(by) && box.MinY < float64(by+1) &&
		box.MaxZ > float64(bz) && box.MinZ < float64(bz+1)
}

// anvilFallDegradeChance 对应原版 FallingBlockEntity.causeFallDamage 中
// 铁砧概率损坏公式：chance = 0.05 + steps × 0.05，steps = ceil(fallDistance - 1)。
func anvilFallDegradeChance(fallDistance float64) float64 {
	if !isFiniteFloat64(fallDistance) {
		return 0
	}
	steps := math.Ceil(fallDistance - 1)
	if steps <= 0 {
		return 0
	}
	return 0.05 + steps*0.05
}

// degradeFallingAnvilState 对应 AnvilBlock.getFallingState：anvil → chipped_anvil
// → damaged_anvil → nil（破碎不放置、不掉落）。保留 FACING 属性。
func (s *Server) degradeFallingAnvilState(state uint16) (newState uint16, shatter bool, ok bool) {
	entry := r2205FallingStateTable()[state]
	if entry.flags&r2205FallFlagAnvilShatter != 0 {
		return 0, true, true
	}
	if entry.flags&r2205FallFlagHasDegrade != 0 {
		return entry.degradeNext, false, true
	}
	return 0, false, false
}

// maybeDegradeFallingAnvil 按原版概率对落地铁砧执行损坏判定；返回是否触发。
func (s *Server) maybeDegradeFallingAnvil(f *fallingBlock) (newState uint16, shatter, triggered bool) {
	chance := anvilFallDegradeChance(f.FallDistance)
	if chance <= 0 || s.nextRandomFloat24() >= chance {
		return 0, false, false
	}
	return s.degradeFallingAnvilState(f.State)
}

// fallingAnvilDamageTypeID 返回原版 falling_anvil 伤害类型的同步 ID。
// 注册表条目缺失时退化为摔落伤害类型（护甲/附魔交互与 falling_anvil
// 不同，属降级路径，正常构建不会触发）。
func (s *Server) fallingAnvilDamageTypeID() int32 {
	if id, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:falling_anvil"); ok {
		return id
	}
	return s.fallDamageTypeID
}

// tryStartFallingAt 在方块失去支撑或放置到空中时，把该位置的落方块
// 转成 falling_block 实体。返回 true 表示已消费该方块。
func (s *Server) tryStartFallingAt(w *world.World, dim world.Dimension, x, y, z int) bool {
	if w == nil {
		return false
	}
	state := w.BlockAtNoLoad(x, y, z)
	if r2205FallingStateTable()[state].flags&r2205FallFlagFalling == 0 {
		return false
	}
	if y <= world.WorldMinY || !fallingStateIsFree(w.BlockAtNoLoad(x, y-1, z)) {
		return false
	}
	if s.fallingTypeID == 0 {
		return false
	}
	s.entityMu.Lock()
	atCap := len(s.fallingBlocks) >= maxGlobalFallingBlocks
	s.entityMu.Unlock()
	if atCap {
		return false
	}
	if !w.SetBlockLoaded(x, y, z, world.AirBlock) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(world.AirBlock))
	s.refreshPaintingsAt(dim, x, y, z)
	f := &fallingBlock{
		ID: s.entityIDs.Add(1), UUID: newEntityUUID(), Dim: dim,
		X: float64(x) + 0.5, Y: float64(y), Z: float64(z) + 0.5, State: state,
	}
	snapshot := *f
	s.entityMu.Lock()
	if s.fallingBlocks == nil {
		s.fallingBlocks = make(map[int32]*fallingBlock)
	}
	s.fallingBlocks[f.ID] = f
	s.entityMu.Unlock()
	s.broadcastFallingAdd(snapshot)
	return true
}

// fallingStateIsFree 对应原版 FallingBlock.isFree：
// 空气、火、液体与 #minecraft:replaceable 方块可以穿过下落。
func fallingStateIsFree(state uint16) bool {
	if state == world.AirBlock {
		return true
	}
	return r2205FallingStateTable()[state].flags&r2205FallFlagFree != 0
}

// fallingBlockAddPackets 返回落方块的 Add Entity 包。原版 FallingBlockEntity
// 只包含 Entity 基类元数据（索引 0–7）与 DATA_START_POS（索引 8，BlockPos）；
// 方块状态通过 Add Entity 的 object data 字段传递，不存在索引 9 的
// BlockState 元数据。
func fallingBlockAddPackets(f fallingBlock, typeID int32) [][]byte {
	if typeID == 0 {
		return nil
	}
	return [][]byte{protocol.EncodeAddEntityWithData(f.ID, f.UUID, typeID,
		f.X, f.Y, f.Z, 0, f.VelY, 0, 0, 0, int32(f.State))}
}

func (s *Server) broadcastFallingAdd(f fallingBlock) {
	for _, packet := range fallingBlockAddPackets(f, s.fallingTypeID) {
		s.writeToNearbyPlayers(packet, f.Dim, f.X, f.Z, nil)
	}
}

// fallingAnvilImpact 是一次落方块落地命中的落点：用来在 unlock 后给玩家
// 结算伤害（生物部分在 entityMu 内已结算）。铁砧与坠落石钟乳共用结构，
// 由伤害类型与死亡消息区分。
type fallingAnvilImpact struct {
	dim          world.Dimension
	id           int32
	bx, by, bz   int
	damage       float32
	x, z         float64
	damageTypeID int32
	sourceName   string
	deathMessage string
}

type r1406FallingMove struct {
	id      int32
	dim     world.Dimension
	x, y, z float64
}

var r1406FallingMovesPool = sync.Pool{New: func() any {
	s := make([]r1406FallingMove, 0, 32)
	return &s
}}

// tickFallingBlocks 推进掉落物理；落地/落水/超时后结算。
func (s *Server) tickFallingBlocks() {
	type fallingBlockUpdate struct {
		dim     world.Dimension
		x, y, z int
		state   uint16
	}
	type fallingRemoval struct {
		dim  world.Dimension
		id   int32
		x, z float64
	}
	type fallingDrop struct {
		dim     world.Dimension
		state   uint16
		x, y, z float64
	}
	type fallingMobHit struct {
		dim     world.Dimension
		kind    mobKind
		x, y, z float64
		packets [][]byte
		drop    bool
		baby    bool
	}
	movesPtr := r1406FallingMovesPool.Get().(*[]r1406FallingMove)
	moves := (*movesPtr)[:0]
	defer func() {
		*movesPtr = moves
		r1406FallingMovesPool.Put(movesPtr)
	}()
	var (
		updatesBuf [8]fallingBlockUpdate
		removesBuf [8]fallingRemoval
		dropsBuf   [8]fallingDrop
		impactsBuf [4]fallingAnvilImpact
		mobHitsBuf [4]fallingMobHit
		updates    = updatesBuf[:0]
		removes    = removesBuf[:0]
		drops      = dropsBuf[:0]
		impacts    = impactsBuf[:0]
		mobHits    = mobHitsBuf[:0]
	)

	const maxFallingBlocksPerTick = 256
	var (
		lastDim    world.Dimension
		lastW      *world.World
		hasLastDim bool
	)
	s.entityMu.Lock()
	if len(s.fallingBlocks) == 0 {
		s.entityMu.Unlock()
		return
	}
	processed := 0
	for id, f := range s.fallingBlocks {
		if processed >= maxFallingBlocksPerTick {
			break
		}
		processed++
		if f == nil ||
			!isFiniteFloat64(f.X) || !isFiniteFloat64(f.Y) || !isFiniteFloat64(f.Z) ||
			!isFiniteFloat64(f.VelY) || !isFiniteFloat64(f.FallDistance) {
			delete(s.fallingBlocks, id)
			removes = append(removes, fallingRemoval{id: id})
			continue
		}
		var w *world.World
		if hasLastDim && f.Dim == lastDim {
			w = lastW
		} else {
			w = s.worldFor(f.Dim)
			lastDim = f.Dim
			lastW = w
			hasLastDim = true
		}
		if w == nil {
			continue
		}
		f.Age++
		f.VelY -= 0.04
		if f.VelY < -1.2 {
			f.VelY = -1.2
		}
		// 与位置推进一致地下落距离累加：用本 tick 的标称位移，
		// 使落地当 tick 的位移也计入（与实体 fallDistance 的口径近似）。
		f.FallDistance += -f.VelY
		newY := f.Y + f.VelY
		bx, bz := int(math.Floor(f.X)), int(math.Floor(f.Z))
		startBy := int(math.Floor(f.Y))
		by := int(math.Floor(newY))
		concrete, concreteOK := concreteStateForPowderState(f.State)
		waterBelow := false
		landBlocked := false
		for cy := startBy; cy >= by; cy-- {
			if cy-1 < world.WorldMinY {
				by = cy
				break
			}
			below := w.BlockAtNoLoad(bx, cy-1, bz)
			if concreteOK && (isWaterState(below) || registry.IsWaterloggedState(below)) {
				by = cy
				waterBelow = true
				break
			}
			if !fallingStateIsFree(below) {
				by = cy
				landBlocked = true
				break
			}
		}
		if by-1 >= world.WorldMinY && concreteOK && waterBelow {
			// 混凝土粉末接触水立即凝固（原版 ConcretePowderBlock）；不像沙/
			// 砂砾/铁砧/龙蛋那样穿水，而是在水面落点固化。
			if fallingStateIsFree(w.BlockAtNoLoad(bx, by, bz)) && w.SetBlockLoaded(bx, by, bz, concrete) {
				updates = append(updates, fallingBlockUpdate{
					dim: f.Dim, x: bx, y: by, z: bz, state: concrete,
				})
			} else {
				drops = append(drops, fallingDrop{
					dim: f.Dim, state: f.State, x: f.X, y: f.Y, z: f.Z,
				})
			}
			delete(s.fallingBlocks, id)
			removes = append(removes, fallingRemoval{dim: f.Dim, id: id, x: f.X, z: f.Z})
			continue
		}
		if landBlocked {
			landState := f.State
			if concreteOK && concreteAdjacentWater(w, bx, by, bz) {
				landState = concrete
			}
			shatter := false
			if newState, broke, triggered := s.maybeDegradeFallingAnvil(f); triggered {
				if broke {
					shatter = true
				} else {
					f.State = newState
					landState = newState
				}
			}
			canPlace := !shatter && fallingStateIsFree(w.BlockAtNoLoad(bx, by, bz))
			if canPlace {
				if _, isDripstone := pointedDripstonePropertiesOf(landState); isDripstone {
					canPlace = pointedDripstoneCanSurvive(w, bx, by, bz, landState)
				}
			}
			if canPlace && w.SetBlockLoaded(bx, by, bz, landState) {
				updates = append(updates, fallingBlockUpdate{
					dim: f.Dim, x: bx, y: by, z: bz, state: landState,
				})
			} else if !shatter {
				// 原版 FallingBlockEntity 落地时落点被占/canSurvive 失败/区块未加载：
				// 不覆写目标方块，走 onBrokenAfterFall 并掉落物品。
				drops = append(drops, fallingDrop{
					dim: f.Dim, state: f.State, x: f.X, y: f.Y, z: f.Z,
				})
			}
			if damage := s.fallingBlockImpactDamageFor(f); damage > 0 {
				impact := fallingAnvilImpact{
					dim: f.Dim, id: f.ID, bx: bx, by: by, bz: bz,
					damage: damage, x: f.X, z: f.Z,
					damageTypeID: s.fallingAnvilDamageTypeID(),
					sourceName:   "a falling anvil",
					deathMessage: "%s was squashed by a falling anvil",
				}
				if f.HurtEntities {
					impact.damageTypeID = s.fallingStalactiteDamageTypeID()
					impact.sourceName = "a falling stalactite"
					impact.deathMessage = "%s was impaled by a falling stalactite"
				}
				impacts = append(impacts, impact)
			}
			delete(s.fallingBlocks, id)
			removes = append(removes, fallingRemoval{dim: f.Dim, id: id, x: f.X, z: f.Z})
			continue
		}
		if by <= world.WorldMinY || f.Age > 600 {
			drops = append(drops, fallingDrop{
				dim: f.Dim, state: f.State, x: f.X, y: f.Y, z: f.Z,
			})
			delete(s.fallingBlocks, id)
			removes = append(removes, fallingRemoval{dim: f.Dim, id: id, x: f.X, z: f.Z})
			continue
		}
		f.Y = newY
		moves = append(moves, r1406FallingMove{id: f.ID, dim: f.Dim, x: f.X, y: f.Y, z: f.Z})
	}
	// 铁砧落地伤害的生物部分需要在 entityMu 内结算（与闪电伤害一致），
	// 受击/死亡包与掉落留到解锁后处理。
	for _, impact := range impacts {
		for _, m := range s.mobs {
			if m == nil || m.Dead || m.Dim != impact.dim || !fallingBlockHitsBox(mobBox(m.X, m.Y, m.Z), impact.bx, impact.by, impact.bz) {
				continue
			}
			env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
			if !s.damageMob(m, impact.damage, impact.damageTypeID, &env) {
				continue
			}
			mobHits = append(mobHits, fallingMobHit{
				dim: m.Dim, kind: m.Kind, x: m.X, y: m.Y, z: m.Z,
				packets: env.packets, drop: env.drop, baby: env.baby,
			})
		}
	}
	s.entityMu.Unlock()

	for _, update := range updates {
		s.broadcastBlockUpdate(update.dim, update.x, update.y, update.z, int32(update.state))
		s.refreshPaintingsAt(update.dim, update.x, update.y, update.z)
	}
	var players []*session
	if len(mobHits) > 0 || len(removes) > 0 || len(moves) > 0 {
		players = s.playerSnapshot()
	}
	for _, hit := range mobHits {
		for _, packet := range hit.packets {
			s.broadcastToNearby(hit.dim, packet, hit.x, hit.z, players)
		}
		if hit.drop {
			s.dropMobLoot(hit.kind, hit.dim, hit.x, hit.y, hit.z, 0, hit.baby, false)
		}
	}
	for _, impact := range impacts {
		s.damageFallingAnvilPlayers(impact)
	}
	for _, drop := range drops {
		s.dropFallingItem(fallingBlock{Dim: drop.dim, State: drop.state, X: drop.x, Y: drop.y, Z: drop.z})
	}
	for _, removal := range removes {
		var idBuf [1]int32
		idBuf[0] = removal.id
		s.broadcastToNearby(removal.dim, protocol.EncodeRemoveEntities(idBuf[:]),
			removal.x, removal.z, players)
	}
	if len(moves) > 0 {
		buf := packetBufferPool.Get().(*[]byte)
		for _, move := range moves {
			packet := protocol.AppendEntityPositionSync((*buf)[:0], move.id, move.x, move.y, move.z, 0, 0, 0, 0, 0, true)
			*buf = packet
			s.broadcastToNearby(move.dim, packet, move.x, move.z, players)
		}
		packetBufferPool.Put(buf)
	}
}

// damageFallingAnvilPlayers 对与铁砧落点相交的玩家结算伤害。原版
// FallingBlockEntity 以落方块实体为伤害来源，死亡消息为
// “was squashed by a falling anvil”。调用方不得持有 entityMu。
func (s *Server) damageFallingAnvilPlayers(impact fallingAnvilImpact) {
	position := [3]float64{impact.x, float64(impact.by), impact.z}
	for _, player := range s.playerSnapshot() {
		if player == nil || !player.isJoined() || player.dimensionID() != impact.dim || player.isDead() {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !fallingBlockHitsBox(playerBox(px, py, pz), impact.bx, impact.by, impact.bz) {
			continue
		}
		s.damagePlayerWithMessage(player, impact.damage, impact.sourceName, impact.id, impact.damageTypeID, &position,
			impact.deathMessage)
	}
}

func (s *Server) dropFallingItem(f fallingBlock) {
	name, ok := s.blockNameOf(f.State)
	if !ok {
		return
	}
	stack, err := itemFromBlockName(name)
	if err != nil {
		return
	}
	s.spawnItem(f.Dim, stack, f.X, f.Y, f.Z, 0, 0.2, 0, itemPickupDelayMining)
}

func itemFromBlockName(name string) (stack item.Stack, err error) {
	return item.FromName(name, 1)
}

// resolveFallingRegistryID 在启动时解析 falling_block 实体类型。
func (s *Server) resolveFallingRegistryID() {
	id, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:falling_block")
	if !ok {
		return
	}
	s.fallingTypeID = id
}
