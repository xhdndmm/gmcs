//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 雷暴闪电（原版 LightningBolt / ServerLevel.tickChunk 的落雷判定）。
//
// 原版在区块 tick 中对每个可 tick 区块掷 1/100000 的骰子，命中且该位置
// `isRainingAt` 为真时生成闪电实体（客户端据此渲染闪电与雷声）。
// gmcs 没有区块 tick 网格，改为对每名主世界玩家掷一次“按视距内区块数放大”
// 的骰子：命中概率 = 区块数 / 100000，等效频率与原版同量级。
const (
	// lightningChancePerChunk 是原版每个区块每 tick 的落雷概率倒数。
	lightningChancePerChunk = 100000
	// lightningChunkRadius 是参与概率统计的区块半径（原版模拟距离 10 的近似）。
	lightningChunkRadius = 8
	// lightningLifetime 是闪电实体的存活 tick（原版 LightningBolt 为 2）。
	lightningLifetime = 2
	// lightningDamage 是落雷对范围内的生物与玩家造成的伤害（原版 5 点）。
	lightningDamage = 5
	// lightningHorizontalRadius / lightningVerticalRadius 是伤害范围
	// （原版 AABB.inflate(3, 6, 3)）。
	lightningHorizontalRadius = 3.0
	lightningVerticalRadius   = 6.0
	// lightningFireTicks 是落雷点燃实体的时长（原版 setSecondsOnFire(8)）。
	lightningFireTicks = 8 * 20
	// lightningThunderVolume 是雷声音量（原版 2.0，可听到更远距离）。
	lightningThunderVolume = 2
	// lightningRodPoweredTicks 是避雷针被雷击后 powered=true 的持续 tick 数
	// （原版 LightningRodBlock.onLightningStrike 的 scheduleTick(pos, this, 8)）。
	lightningRodPoweredTicks = 8
	// maxGlobalLightningBolts 限制同时存在的闪电实体数量，防止 /summon 刷屏导致 OOM。
	maxGlobalLightningBolts = 256
)

// lightningBolt 是一个正在显示的闪电实体（受 entityMu 保护）。
// 闪电只用于客户端渲染与落雷结算，不参与实体跟踪：存活 2 tick 后移除。
type lightningBolt struct {
	ID    int32
	UUID  [16]byte
	Dim   world.Dimension
	X     float64
	Y     float64
	Z     float64
	Ticks int
}

// resolveLightningIDs 查询闪电需要的注册表 ID。缺少条目时只禁用闪电，
// 不影响其它系统（与生物系统的“缺条目即禁用”策略一致）。
func (s *Server) resolveLightningIDs() {
	typeID, ok := registry.StaticEntryID("minecraft:entity_type", "minecraft:lightning_bolt")
	if !ok {
		slog.Warn("缺少闪电实体类型，雷暴闪电将被禁用")
		return
	}
	thunder, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.lightning_bolt.thunder")
	if !ok {
		slog.Warn("缺少雷声音效，雷暴闪电将被禁用", "entry", "minecraft:entity.lightning_bolt.thunder")
		return
	}
	impact, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:entity.lightning_bolt.impact")
	if !ok {
		slog.Warn("缺少落雷音效，雷暴闪电将被禁用", "entry", "minecraft:entity.lightning_bolt.impact")
		return
	}
	damageType, ok := registry.SyncEntryID("minecraft:damage_type", "minecraft:lightning_bolt")
	if !ok {
		slog.Warn("缺少闪电伤害类型，雷暴闪电将被禁用", "entry", "minecraft:lightning_bolt")
		return
	}
	s.lightningTypeID = typeID
	s.soundLightningThunder = thunder
	s.soundLightningImpact = impact
	s.lightningDamageTypeID = damageType
	s.lightningBolts = make(map[int32]*lightningBolt)
	s.lightningEnabled = true
}

// tickLightning 推进闪电：先移除到期的闪电实体，再在雷暴中掷落雷判定
// （原版 LightningBolt 只存活 2 tick，落雷伤害/火焰在生成当帧结算）。
func (s *Server) tickLightning(players []*session) {
	if !s.lightningEnabled {
		return
	}
	s.expireLightningBolts(players)
	// 原版 tickChunk 的落雷条件只有 isThundering()（位置是否下雨由
	// isRainingAt 再判定一次），这里保持一致。
	if !s.isThundering() {
		return
	}
	const lightningChunksPerPlayer = (2*lightningChunkRadius + 1) * (2*lightningChunkRadius + 1)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != world.DimensionOverworld {
			continue
		}
		// 单次掷骰，命中概率 = 视距内区块数 / 100000。
		if s.nextInt(lightningChancePerChunk) >= lightningChunksPerPlayer {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(pz) {
			continue
		}
		centerX := int(math.Floor(px)) >> 4
		centerZ := int(math.Floor(pz)) >> 4
		cx := centerX + s.nextInt(2*lightningChunkRadius+1) - lightningChunkRadius
		cz := centerZ + s.nextInt(2*lightningChunkRadius+1) - lightningChunkRadius
		x := cx<<4 + s.nextInt(16)
		z := cz<<4 + s.nextInt(16)
		s.strikeLightning(x, z)
	}
}

// expireLightningBolts 递减已有闪电的寿命并广播移除。
func (s *Server) expireLightningBolts(players []*session) {
	var removedBuf [16]int32
	removed := removedBuf[:0]
	s.entityMu.Lock()
	for id, bolt := range s.lightningBolts {
		if bolt == nil {
			removed = append(removed, id)
			continue
		}
		bolt.Ticks--
		if bolt.Ticks <= 0 {
			removed = append(removed, id)
		}
	}
	for _, id := range removed {
		delete(s.lightningBolts, id)
	}
	s.entityMu.Unlock()
	if len(removed) == 0 {
		return
	}
	packet := protocol.EncodeRemoveEntities(removed)
	for _, player := range players {
		if player != nil {
			player.tryWrite(packet)
		}
	}
}

// strikeLightning 在世界坐标 (x, z) 的地表落雷：生成闪电实体、播放雷声、
// 点燃方块并对范围内的实体结算伤害（原版 LightningBolt 的落雷效果）。
// 位置不满足“下雨 + 可见天空”时直接返回（与原版 tickChunk 一致）。
func (s *Server) strikeLightning(x, z int) {
	w := s.worldFor(world.DimensionOverworld)
	if w == nil {
		return
	}
	surface, ok := w.GroundYLoaded(x, z)
	if !ok {
		return
	}
	y := int(math.Floor(surface))
	if !s.isRainingAt(world.DimensionOverworld, x, y, z) {
		return
	}
	redirected := false
	rodPos := [3]int{}
	if rodX, rodY, rodZ, ok := s.findLightningRod(world.DimensionOverworld, x, y, z); ok {
		x, y, z = rodX, rodY+1, rodZ
		rodPos = [3]int{rodX, rodY, rodZ}
		redirected = true
	}
	if !s.isRainingAt(world.DimensionOverworld, x, y, z) {
		return
	}
	if redirected {
		// 雷击被避雷针引导：按原版 LightningRod.onLightningStrike 输出红石脉冲。
		s.powerLightningRod(w, rodPos)
	}
	bolt := &lightningBolt{
		ID:    s.entityIDs.Add(1),
		UUID:  newEntityUUID(),
		Dim:   world.DimensionOverworld,
		X:     float64(x) + 0.5,
		Y:     float64(y),
		Z:     float64(z) + 0.5,
		Ticks: lightningLifetime,
	}
	add := protocol.EncodeAddEntity(bolt.ID, bolt.UUID, s.lightningTypeID, bolt.X, bolt.Y, bolt.Z, 0, 0, 0, 0, 0)
	s.entityMu.Lock()
	if len(s.lightningBolts) >= maxGlobalLightningBolts {
		s.entityMu.Unlock()
		return
	}
	if s.lightningBolts == nil {
		s.lightningBolts = make(map[int32]*lightningBolt)
	}
	s.lightningBolts[bolt.ID] = bolt
	s.entityMu.Unlock()
	// 闪电实体只对 64 格内的玩家广播（原版实体跟踪范围一致）。
	s.writeToNearbyPlayers(add, bolt.Dim, bolt.X, bolt.Z, nil)
	// 雷声（音量 2，可听到更远；仍按 64 格广播范围发送）。
	s.writeToNearbyPlayers(
		protocol.EncodeSoundEffect(s.soundLightningThunder, protocol.SoundCategoryWeather, bolt.X, bolt.Y, bolt.Z, lightningThunderVolume, 0.8+float32(s.nextInt(5))/10, 0),
		bolt.Dim, bolt.X, bolt.Z, nil)
	// 雷击点方块若为空气且下方顶面完整，则点火（原版 LightningBolt 的 fire 判定：
	// isFaceSturdy(below, UP)）。避雷针引导时落点在避雷针上方，不点火。
	if !redirected {
		s.igniteLightningFire(w, bolt.Dim, x, y, z)
	}
	s.damageEntitiesInLightning(bolt, 0)
	s.writeToNearbyPlayers(
		protocol.EncodeSoundEffect(s.soundLightningImpact, protocol.SoundCategoryWeather, bolt.X, bolt.Y, bolt.Z, 1, 1, 0),
		bolt.Dim, bolt.X, bolt.Z, nil)
	slog.Debug("lightning struck", "x", x, "y", y, "z", z)
}

// igniteLightningFire 结算原版 LightningBolt 的落雷点火：落点必须是空气且
// 下方方块顶面完整（`isFaceSturdy(below, UP)`）；火焰状态由
// `BaseFireBlock.getState` 决定，下方属于 soul_fire_base_blocks 时生成灵魂火。
// 新火方块必须像原版 FireBlock.onPlace 一样自行排程下一次火焰 tick，否则
// 落雷生成的火永远不会推进/熄灭；灵魂火没有 tick，不排程。
// 返回 true 表示已放置火焰方块。
func (s *Server) igniteLightningFire(w *world.World, dim world.Dimension, x, y, z int) bool {
	if w == nil {
		return false
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	if w.BlockAtNoLoad(x, y, z) != world.AirBlock {
		return false
	}
	below := w.BlockAtNoLoad(x, y-1, z)
	if below == world.AirBlock || !s.faceSturdy(below, "up") {
		return false
	}
	state, name, ok := s.firePlacementState(w, x, y, z, 0)
	if !ok || !w.SetBlockLoaded(x, y, z, state) {
		return false
	}
	s.broadcastBlockUpdate(dim, x, y, z, int32(state))
	s.updateRedstoneAround(dim, x, y, z)
	if name == fireBlockName {
		s.scheduleRedstoneTick(dim, [3]int{x, y, z}, fireTickDelay(s))
	}
	return true
}

// lightningRodBlockNames 是避雷针方块家族的全部名字：未氧化与三级氧化各含
// 打蜡变体，共 8 个方块（每个 24 个状态 = facing × powered × waterlogged）。
var lightningRodBlockNames = map[string]struct{}{
	"minecraft:lightning_rod":                 {},
	"minecraft:exposed_lightning_rod":         {},
	"minecraft:weathered_lightning_rod":       {},
	"minecraft:oxidized_lightning_rod":        {},
	"minecraft:waxed_lightning_rod":           {},
	"minecraft:waxed_exposed_lightning_rod":   {},
	"minecraft:waxed_weathered_lightning_rod": {},
	"minecraft:waxed_oxidized_lightning_rod":  {},
}

// isLightningRodName 报告方块名是否属于避雷针家族。
func isLightningRodName(name string) bool {
	_, ok := lightningRodBlockNames[name]
	return ok
}

// lightningRodStateRanges 是全部避雷针方块的状态区间（含氧化/打蜡变体）。
var lightningRodStateRanges = sync.OnceValue(func() []registry.BlockStateRange {
	ranges := make([]registry.BlockStateRange, 0, len(lightningRodBlockNames))
	for name := range lightningRodBlockNames {
		state, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		if r, ok := registry.BlockStateRangeOf(state); ok {
			ranges = append(ranges, r)
		}
	}
	return ranges
})

type r1705LightningRodTransition struct {
	isRod    bool
	powered  bool
	onState  uint16
	offState uint16
}

type r1705LightningTableData struct {
	rodBits [1024]uint64
	rodInfo [65536]r1705LightningRodTransition
}

var r1705LightningTables = sync.OnceValue(func() r1705LightningTableData {
	var d r1705LightningTableData
	for name := range lightningRodBlockNames {
		def, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(def)
		if !ok {
			continue
		}
		for s := int(r.Start); s <= int(r.End); s++ {
			st := uint16(s)
			d.rodBits[st>>6] |= 1 << (st & 63)
			_, props, ok := registry.StateProps(st)
			if !ok {
				continue
			}
			isPowered := props["powered"] == "true"
			onState := st
			offState := st
			if isPowered {
				offProps := cloneProps(props)
				offProps["powered"] = "false"
				if next, ok := registry.BlockStateWithProps(name, offProps); ok {
					offState = next
				}
			} else {
				onProps := cloneProps(props)
				onProps["powered"] = "true"
				if next, ok := registry.BlockStateWithProps(name, onProps); ok {
					onState = next
				}
			}
			d.rodInfo[st] = r1705LightningRodTransition{
				isRod:    true,
				powered:  isPowered,
				onState:  onState,
				offState: offState,
			}
		}
	}
	return d
})

func isLightningRodState(state uint16) bool {
	if state == world.AirBlock {
		return false
	}
	t := r1705LightningTables()
	return t.rodBits[state>>6]&(1<<(state&63)) != 0
}

// powerLightningRod 结算“雷击落在避雷针上”的红石输出（原版
// LightningRod.onLightningStrike）：把避雷针置为 powered=true（保留 facing/
// waterlogged），通知周边红石，并安排 8 tick 后的计划刻复位。
// 已处于 powered 的避雷针再次被雷击时只刷新计时，方块状态不变。
func (s *Server) powerLightningRod(w *world.World, pos [3]int) {
	if w == nil {
		return
	}
	state := w.BlockAtNoLoad(pos[0], pos[1], pos[2])
	if state == world.AirBlock {
		return
	}
	info := r1705LightningTables().rodInfo[state]
	if !info.isRod {
		return
	}
	if !info.powered {
		if info.onState == state || !s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], info.onState) {
			return
		}
	}
	s.refreshRedstoneTick(w.Dimension(), pos, lightningRodPoweredTicks)
}

// tickLightningRod 处理避雷针计划刻到期：powered 复位为 false 并重算周边红石
// （原版 LightningRodBlock.tick）。按方块家族的当前状态复位，因此氧化成
// exposed/weathered/oxidized 变体不会打断计时。
func (s *Server) tickLightningRod(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	if state == world.AirBlock {
		return
	}
	info := r1705LightningTables().rodInfo[state]
	if !info.isRod || !info.powered || info.offState == state {
		return
	}
	s.r1408SetRedstoneState(w, pos[0], pos[1], pos[2], info.offState)
}

type lightningChunkKey struct {
	dim world.Dimension
	cx  int
	cz  int
}

// trackLightningRod 在方块更新时维护避雷针索引；非避雷针状态会移除同位置条目。
func (s *Server) trackLightningRod(dim world.Dimension, x, y, z int, state uint16) {
	s.lightningMu.Lock()
	defer s.lightningMu.Unlock()
	ck := lightningChunkKey{dim: dim, cx: x >> 4, cz: z >> 4}
	key := containerKey{dim: dim, x: x, y: y, z: z}
	if isLightningRodState(state) {
		if s.lightningRods == nil {
			s.lightningRods = make(map[lightningChunkKey]map[containerKey]struct{})
		}
		bucket := s.lightningRods[ck]
		if bucket == nil {
			bucket = make(map[containerKey]struct{})
			s.lightningRods[ck] = bucket
		}
		bucket[key] = struct{}{}
		return
	}
	if bucket := s.lightningRods[ck]; bucket != nil {
		delete(bucket, key)
		if len(bucket) == 0 {
			delete(s.lightningRods, ck)
		}
	}
}

// findLightningRod 在 128 格范围内寻找最近的避雷针（原版 ServerLevel 的
// lightning rod POI 搜索）；返回避雷针方块坐标。
func (s *Server) findLightningRod(dim world.Dimension, x, y, z int) (int, int, int, bool) {
	s.lightningMu.Lock()
	defer s.lightningMu.Unlock()
	if len(s.lightningRods) == 0 {
		return 0, 0, 0, false
	}
	bestDist := math.MaxInt
	best := [3]int{}
	found := false
	minCX, maxCX := (x-128)>>4, (x+128)>>4
	minCZ, maxCZ := (z-128)>>4, (z+128)>>4
	if len(s.lightningRods) <= 32 {
		for ck, bucket := range s.lightningRods {
			if ck.dim != dim || ck.cx < minCX || ck.cx > maxCX || ck.cz < minCZ || ck.cz > maxCZ {
				continue
			}
			for key := range bucket {
				if absInt(key.x-x) > 128 || absInt(key.y-y) > 128 || absInt(key.z-z) > 128 {
					continue
				}
				dx, dy, dz := key.x-x, key.y-y, key.z-z
				dist := dx*dx + dy*dy + dz*dz
				if dist < bestDist {
					bestDist = dist
					best = [3]int{key.x, key.y, key.z}
					found = true
				}
			}
		}
		return best[0], best[1], best[2], found
	}
	for cx := minCX; cx <= maxCX; cx++ {
		for cz := minCZ; cz <= maxCZ; cz++ {
			bucket := s.lightningRods[lightningChunkKey{dim: dim, cx: cx, cz: cz}]
			for key := range bucket {
				if absInt(key.x-x) > 128 || absInt(key.y-y) > 128 || absInt(key.z-z) > 128 {
					continue
				}
				dx, dy, dz := key.x-x, key.y-y, key.z-z
				dist := dx*dx + dy*dy + dz*dz
				if dist < bestDist {
					bestDist = dist
					best = [3]int{key.x, key.y, key.z}
					found = true
				}
			}
		}
	}
	return best[0], best[1], best[2], found
}

// dropLightningRodsInChunks 丢弃已卸载区块中的避雷针索引。
func (s *Server) dropLightningRodsInChunks(dim world.Dimension, unloaded []world.ChunkPos) {
	if len(unloaded) == 0 {
		return
	}
	s.lightningMu.Lock()
	for _, pos := range unloaded {
		delete(s.lightningRods, lightningChunkKey{dim: dim, cx: pos.X, cz: pos.Z})
	}
	s.lightningMu.Unlock()
}

// damageEntitiesInLightning 对闪电周围 AABB 内的生物与玩家结算伤害并点燃
// （原版 LightningBolt：生物 5 点 + 8 秒着火，玩家 5 点 + 8 秒着火）。
func (s *Server) damageEntitiesInLightning(bolt *lightningBolt, ownerID int32) {
	type mobResult struct {
		kind    mobKind
		packets [][]byte
		drop    bool
		baby    bool
	}
	var victimsBuf [8]string
	victims := victimsBuf[:0]
	var resultsBuf [8]mobResult
	results := resultsBuf[:0]
	type lightningTransform struct {
		id      int32
		kind    mobKind
		dim     world.Dimension
		x, y, z float64
	}
	var transformsBuf [4]lightningTransform
	transforms := transformsBuf[:0]
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m == nil || m.Dead || m.Dim != bolt.Dim {
			continue
		}
		if math.Abs(m.X-bolt.X) > lightningHorizontalRadius+0.5 ||
			math.Abs(m.Z-bolt.Z) > lightningHorizontalRadius+0.5 {
			continue
		}
		if m.Y < bolt.Y-lightningVerticalRadius || m.Y > bolt.Y+lightningVerticalRadius {
			continue
		}
		victims = append(victims, mobKinds[m.Kind].name)
		if m.Kind == mobPig || m.Kind == mobVillager {
			// 原版 LightningBolt.hitEntities：猪→僵尸猪灵、村民→女巫。
			target := mobZombifiedPiglin
			if m.Kind == mobVillager {
				target = mobWitch
			}
			delete(s.mobs, m.ID)
			transforms = append(transforms, lightningTransform{
				id: m.ID, kind: target, dim: m.Dim, x: m.X, y: m.Y, z: m.Z,
			})
			continue
		}
		m.FireTicks = lightningFireTicks
		if m.Kind == mobCreeper {
			m.Charged = true
		}
		env := mobEnvironment{dim: m.Dim, kind: m.Kind, x: m.X, z: m.Z}
		if !s.damageMob(m, lightningDamage, s.lightningDamageTypeID, &env) {
			continue
		}
		if m.Kind == mobCreeper {
			env.packets = append(env.packets, protocol.EncodeEntityMetadataBool(m.ID, protocol.EntityMetadataCreeperPoweredIndex, true))
		}
		results = append(results, mobResult{kind: m.Kind, packets: env.packets, drop: env.drop, baby: env.baby})
	}
	s.entityMu.Unlock()
	for _, transform := range transforms {
		s.broadcastPacket(protocol.EncodeEntityDestroy([]int32{transform.id}))
		s.addMob(transform.dim, transform.kind, transform.x, transform.y, transform.z)
	}
	var players []*session
	if len(results) > 0 {
		players = s.playerSnapshot()
	}
	for _, entry := range results {
		for _, packet := range entry.packets {
			s.broadcastToNearby(bolt.Dim, packet, bolt.X, bolt.Z, players)
		}
		if entry.drop {
			s.dropMobLoot(entry.kind, bolt.Dim, bolt.X, bolt.Y, bolt.Z, 0, entry.baby, false)
		}
	}
	// 玩家：5 点伤害 + 8 秒着火（原版 LightningBolt.hitEntities）。
	position := [3]float64{bolt.X, bolt.Y, bolt.Z}
	if players == nil {
		players = s.playerSnapshot()
	}
	for _, player := range players {
		if player == nil || !player.isJoined() || player.dimensionID() != bolt.Dim || player.isDead() {
			continue
		}
		mode := player.gameModeID()
		if mode == uint8(config.GameModeCreative) || mode == uint8(config.GameModeSpectator) {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !isFiniteFloat64(px) || !isFiniteFloat64(py) || !isFiniteFloat64(pz) {
			continue
		}
		if math.Abs(px-bolt.X) > lightningHorizontalRadius ||
			math.Abs(pz-bolt.Z) > lightningHorizontalRadius ||
			py < bolt.Y-lightningVerticalRadius || py > bolt.Y+lightningVerticalRadius {
			continue
		}
		victims = append(victims, "minecraft:player")
		if player.fireTicks.Load() < lightningFireTicks {
			player.fireTicks.Store(lightningFireTicks)
		}
		s.damagePlayerWithMessage(player, lightningDamage, "lightning bolt", 0, s.lightningDamageTypeID, &position, "%s was struck by lightning")
	}
	if ownerID != 0 && len(victims) > 0 {
		if owner := s.playerByEntityID(ownerID); owner != nil {
			advancementTriggerChanneledLightning(s, owner, victims)
		}
	}
}

// strikeLightningAtPoint 在指定位置生成闪电（引雷三叉戟命中）。
// 原版 EnchantmentEffectComponents.CHANNELING 只在雷暴时生成 LightningBolt，
// 不要求落点满足地表降雨/可见天空；这里保留天气检查，但使用命中点而不是
// 重新查找地表。
func (s *Server) strikeLightningAtPoint(dim world.Dimension, x, y, z float64) {
	s.strikeLightningAtPointOwned(dim, x, y, z, 0)
}

// strikeLightningAtPointOwned 是 strikeLightningAtPoint 的带来源版本：
// ownerID 是引雷三叉戟的投掷者实体 ID，用于触发 channeled_lightning 进度。
func (s *Server) strikeLightningAtPointOwned(dim world.Dimension, x, y, z float64, ownerID int32) {
	if dim != world.DimensionOverworld || !s.lightningEnabled || !s.isThundering() {
		return
	}
	s.spawnLightningBoltAt(dim, x, y, z, ownerID)
}

// strikeLightningAtPointForced 生成一次不受雷暴天气限制的闪电（/summon
// minecraft:lightning_bolt；原版召唤闪电不要求当前维度正在雷暴）。
func (s *Server) strikeLightningAtPointForced(dim world.Dimension, x, y, z float64) {
	if dim != world.DimensionOverworld || !s.lightningEnabled {
		return
	}
	s.spawnLightningBoltAt(dim, x, y, z, 0)
}

func (s *Server) spawnLightningBoltAt(dim world.Dimension, x, y, z float64, ownerID int32) {
	if !isFiniteFloat64(x) || !isFiniteFloat64(y) || !isFiniteFloat64(z) {
		return
	}
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	bolt := &lightningBolt{
		ID:    s.entityIDs.Add(1),
		UUID:  newEntityUUID(),
		Dim:   dim,
		X:     x,
		Y:     y,
		Z:     z,
		Ticks: lightningLifetime,
	}
	add := protocol.EncodeAddEntity(bolt.ID, bolt.UUID, s.lightningTypeID, x, y, z, 0, 0, 0, 0, 0)
	s.entityMu.Lock()
	if s.lightningBolts == nil {
		s.lightningBolts = make(map[int32]*lightningBolt)
	}
	if len(s.lightningBolts) >= maxGlobalLightningBolts {
		s.entityMu.Unlock()
		return
	}
	s.lightningBolts[bolt.ID] = bolt
	s.entityMu.Unlock()
	s.writeToNearbyPlayers(add, bolt.Dim, bolt.X, bolt.Z, nil)
	s.writeToNearbyPlayers(
		protocol.EncodeSoundEffect(s.soundLightningThunder, protocol.SoundCategoryWeather, bolt.X, bolt.Y, bolt.Z,
			lightningThunderVolume, 0.8+float32(s.nextInt(5))/10, 0),
		bolt.Dim, bolt.X, bolt.Z, nil)
	bx, by, bz := int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	if s.insideBorder(x, z) {
		s.igniteLightningFire(w, dim, bx, by, bz)
	}
	s.damageEntitiesInLightning(bolt, ownerID)
	s.writeToNearbyPlayers(
		protocol.EncodeSoundEffect(s.soundLightningImpact, protocol.SoundCategoryWeather, bolt.X, bolt.Y, bolt.Z, 1, 1, 0),
		bolt.Dim, bolt.X, bolt.Z, nil)
}
