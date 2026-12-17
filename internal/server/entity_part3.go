//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"crypto/rand"
	"log/slog"
	"math"
	"time"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// respawnPlayer 处理玩家的重生请求：重置状态、发送 Respawn 包并传送回出生点。
func (s *Server) respawnPlayer(player *session) {
	if !player.markRespawned() {
		return // 未死亡或已在重生中。
	}
	// 原版重生会重建玩家对象与挖掘状态：清除进行中的挖掘/延迟破坏/使用状态。
	player.resetMiningState()
	player.cancelUseItem()
	dim := player.dimensionID()
	spawnX, spawnY, spawnZ := s.spawnPositionFor(dim)
	// 优先使用床设置的重生点；床被破坏时回退到世界出生点。
	if bed, ok := player.bedSpawnSnapshot(); ok {
		if s.validBedSpawn(bed) {
			dim = bed.Dim
			spawnX, spawnY, spawnZ = bed.X, bed.Y, bed.Z
			player.setDimension(dim)
		} else {
			player.clearBedSpawn()
		}
	}
	gameMode := player.gameModeID()
	spawn := s.spawnInfo(dim, gameMode)
	// 世界重建窗口：客户端在收到 Respawn 后会清空实体列表，
	// 期间暂停实体跟踪，重生完成后 resume 并由下一帧统一补发。
	s.suspendEntityTracking(player)
	// 原版重生会重建玩家状态；持续效果不跨死亡保留。
	for _, packet := range player.clearEffects() {
		player.tryWrite(packet)
	}
	if err := player.writePacket(protocol.EncodeRespawn(spawn, 0)); err != nil {
		return
	}
	if err := player.writePacket(s.difficultyPacket()); err != nil {
		return
	}
	// 1.20.2+ 协议要求：每次 Respawn 后都必须重发“开始等待区块”（Game Event 13），
	// 即使重生到同一维度；否则客户端会一直停在“正在加载地形”界面。
	// 与原版一致：该事件必须在区块数据之前发送。
	if err := player.writePacket(protocol.EncodeGameEvent(13, 0)); err != nil {
		return
	}
	// 重生后客户端会清空世界：重置区块记录并重发出生点视距内的区块。
	centerX := int(math.Floor(spawnX)) >> 4
	centerZ := int(math.Floor(spawnZ)) >> 4
	player.resetChunkTracking()
	if err := player.writePacket(protocol.EncodeSetCenterChunk(int32(centerX), int32(centerZ))); err != nil {
		return
	}
	if err := player.syncChunks(centerX, centerZ); err != nil {
		slog.Error("failed to send chunks after respawn", "name", player.name, "error", err)
		return
	}
	player.teleportToPosition(spawnX, spawnY, spawnZ)
	player.corpseTicks.Store(0)
	s.resumeEntityTracking(player, dim)
	// 尸体实体在死亡 20 tick 后已被移除，重生后需要重新登记给附近玩家。
	s.sendPlayerEntityAdd(player, dim, spawnX, spawnZ)
	s.broadcastPlayerMove(player)
	health, food, saturation := player.healthStatus()
	player.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
	// 客户端在重生后会重建玩家实体并清空物品栏，重新同步选中的快捷栏槽位
	// 与完整物品栏内容（keepInventory 保留的物品需要重新下发）。
	player.tryWrite(protocol.EncodeSetHeldSlot(int32(player.selectedHotbarSlot())))
	player.tryWrite(player.inventoryContentPacket())
	slog.Info("player respawned", "name", player.name)
}

// nextRandom 返回确定性伪随机数（splitmix64），用于生物生成与游荡方向。
// 不使用全局 rand 以避免锁竞争；测试可通过固定起始状态复现。
//
// 使用单次 atomic.Add 而不是 Load+CAS 循环：每个调用者仍然得到唯一的
// counter 值（顺序与 CAS 循环相同），但高并发下不会因 CAS 失败重试而在
// 同一 cache line 上反复冲突。随机刻每 tick 抽样上万次，CAS 重试曾是
// Tick 线程的主要阻塞来源之一。
func (s *Server) nextRandom() uint64 {
	next := s.randState.Add(0x9E3779B97F4A7C15)
	z := next
	z ^= z >> 30
	z *= 0xBF58476D1CE4E5B9
	z ^= z >> 27
	z *= 0x94D049BB133111EB
	return z ^ (z >> 31)
}

// nextInt 返回 [0, n) 内的确定性伪随机数（原版 RandomSource.nextInt(n)）；
// n <= 0 时返回 0。
func (s *Server) nextInt(n int) int {
	if n <= 0 {
		return 0
	}
	return int(s.nextRandom() % uint64(n))
}

// newEntityUUID 生成一个随机（v4）实体 UUID。
func newEntityUUID() [16]byte {
	var uuid [16]byte
	if _, err := rand.Read(uuid[:]); err != nil {
		return uuid
	}
	uuid[6] = (uuid[6] & 0x0F) | 0x40 // 版本 4
	uuid[8] = (uuid[8] & 0x3F) | 0x80 // RFC 4122 变体
	return uuid
}

// tickLoopMaxLag 是允许追帧的最大落后量；超过后把下一帧对齐到当前时刻，
// 与原版 MinecraftServer 的 2000 ms 过载重置一致，避免长时间慢 tick 后
// 连续补帧造成雪崩。
const tickLoopMaxLag = 2 * time.Second

// currentTickInterval 返回 /tick rate 覆盖值或配置的 tick 间隔。
func (s *Server) currentTickInterval() time.Duration {
	if nanos := s.tickRateNanos.Load(); nanos > 0 {
		return time.Duration(nanos)
	}
	if s.tickInterval > 0 {
		return s.tickInterval
	}
	return defaultTickInterval
}

// tickLoop 按 tickInterval 驱动实体 Tick；tickInterval <= 0 时后台 Tick 禁用
// （测试手动驱动）。使用固定下一帧时刻而不是 time.Ticker：偶发的慢帧后
// 立即开始下一帧追回时间，长期平均仍为 20 TPS；Ticker 在慢帧后会直接
// 丢弃错过的 tick，使服务器永久变慢。
func (s *Server) tickLoop(ctx context.Context) {
	if s.tickInterval <= 0 {
		return
	}
	next := time.Now()
	timer := time.NewTimer(0)
	defer timer.Stop()
	for {
		wait := time.Until(next)
		if wait < 0 {
			wait = 0
		}
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(wait)
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		now := time.Now()
		frozen := s.tickFrozen.Load()
		if frozen && s.tickSteps.Load() > 0 {
			s.tickSteps.Add(-1)
			frozen = false
		}
		interval := s.currentTickInterval()
		if !frozen {
			s.tickBackground()
		}
		next = advanceTickDeadline(now, next, interval, tickLoopMaxLag)
	}
}

// advanceTickDeadline 计算下一帧的目标时刻：正常情况在上一帧目标上累加
// interval（保留整数 tick 的长期平均）；落后超过 maxLag 时从当前时刻
// 重新起算（原版过载重置）。
func advanceTickDeadline(now, next time.Time, interval, maxLag time.Duration) time.Time {
	if interval <= 0 {
		return now
	}
	if now.Sub(next) > maxLag {
		return now.Add(interval)
	}
	return next.Add(interval)
}

// moveMobAway 让生物朝远离目标的方向移动一步（骷髅保持射程）。
// 会同步更新朝向。调用方必须持有 entityMu。
func (s *Server) moveMobAway(w *world.World, m *mob, fromX, fromZ, speed float64) bool {
	speed *= mobMovementMultiplier(m)
	dx, dz := m.X-fromX, m.Z-fromZ
	distance := math.Hypot(dx, dz)
	if distance < 1e-3 {
		return false
	}
	stepX := dx / distance * speed
	stepZ := dz / distance * speed
	m.Yaw = float32(math.Atan2(-(fromX-m.X), fromZ-m.Z) * 180 / math.Pi)
	if s.tryMoveMob(w, m, m.X+stepX, m.Z+stepZ) {
		return true
	}
	return s.tryMoveMob(w, m, m.X+stepX, m.Z) || s.tryMoveMob(w, m, m.X, m.Z+stepZ)
}

// resolveMobRegistryIDs 查询生物/箭矢/伤害系统需要的注册表 ID。
// 任何条目缺失都会禁用生物系统，而不是用错误的 ID 发送协议数据。
func (s *Server) resolveMobRegistryIDs() {
	staticLookup := func(registryName, entry string) (int32, bool) {
		return registry.StaticEntryID(registryName, entry)
	}
	s.mobTypeIDs = make(map[mobKind]int32, mobKindCount)
	s.mobHurtSounds = make(map[mobKind]int32, mobKindCount)
	s.mobDeathSounds = make(map[mobKind]int32, mobKindCount)
	s.arrows = make(map[int32]*arrowEntity)
	s.potionClouds = nil

	s.mobsEnabled = true
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		stats := mobKinds[kind]
		typeID, ok := staticLookup("minecraft:entity_type", stats.name)
		if !ok {
			slog.Error("缺少实体类型注册表条目，生物系统将被禁用", "entry", stats.name)
			s.mobsEnabled = false
			return
		}
		hurt, ok := staticLookup("minecraft:sound_event", stats.hurtSound)
		if !ok {
			slog.Error("缺少音效注册表条目，生物系统将被禁用", "entry", stats.hurtSound)
			s.mobsEnabled = false
			return
		}
		death, ok := staticLookup("minecraft:sound_event", stats.deathSound)
		if !ok {
			slog.Error("缺少音效注册表条目，生物系统将被禁用", "entry", stats.deathSound)
			s.mobsEnabled = false
			return
		}
		s.mobTypeIDs[kind] = typeID
		s.mobHurtSounds[kind] = hurt
		s.mobDeathSounds[kind] = death
	}

	syncLookup := func(registryName, entry string) (int32, bool) {
		return registry.SyncEntryID(registryName, entry)
	}
	for _, item := range []struct {
		registry string
		entry    string
		target   *int32
	}{
		{"minecraft:damage_type", "minecraft:mob_attack", &s.mobAttackDamageTypeID},
		{"minecraft:damage_type", "minecraft:player_attack", &s.playerAttackDamageTypeID},
		{"minecraft:damage_type", "minecraft:fall", &s.fallDamageTypeID},
		{"minecraft:damage_type", "minecraft:arrow", &s.arrowDamageTypeID},
		{"minecraft:damage_type", "minecraft:explosion", &s.explosionDamageTypeID},
		{"minecraft:damage_type", "minecraft:magic", &s.magicDamageTypeID},
		{"minecraft:damage_type", "minecraft:wither", &s.witherDamageTypeID},
		{"minecraft:damage_type", "minecraft:lava", &s.lavaDamageTypeID},
		{"minecraft:damage_type", "minecraft:on_fire", &s.fireDamageTypeID},
		{"minecraft:damage_type", "minecraft:drown", &s.drownDamageTypeID},
		{"minecraft:damage_type", "minecraft:hot_floor", &s.hotFloorDamageTypeID},
		{"minecraft:damage_type", "minecraft:cactus", &s.cactusDamageTypeID},
		{"minecraft:damage_type", "minecraft:campfire", &s.campfireDamageTypeID},
		{"minecraft:damage_type", "minecraft:starve", &s.starveDamageTypeID},
		{"minecraft:damage_type", "minecraft:outside_border", &s.borderDamageTypeID},
	} {
		id, ok := syncLookup(item.registry, item.entry)
		if !ok {
			slog.Error("缺少伤害类型注册表条目，生物系统将被禁用", "entry", item.entry)
			s.mobsEnabled = false
			return
		}
		*item.target = id
	}

	// 箭矢与相关音效。
	arrowType, ok := staticLookup("minecraft:entity_type", "minecraft:arrow")
	if !ok {
		slog.Error("缺少箭矢实体类型，生物系统将被禁用")
		s.mobsEnabled = false
		return
	}
	s.arrowTypeID = arrowType
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:spectral_arrow"); ok {
		s.spectralArrowTypeID = id
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:trident"); ok {
		s.tridentTypeID = id
	} else {
		slog.Warn("缺少三叉戟实体类型，溺尸将只进行近战")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:llama_spit"); ok {
		s.llamaSpitTypeID = id
	} else {
		slog.Warn("缺少羊驼唾液实体类型，羊驼将只进行近战")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:evoker_fangs"); ok {
		s.evokerFangTypeID = id
	} else {
		slog.Warn("缺少尖牙实体类型，唤魔者将退回即时伤害")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:snowball"); ok {
		s.snowballTypeID = id
	} else {
		slog.Warn("缺少雪球实体类型，雪傀儡将只进行近战")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:egg"); ok {
		s.eggTypeID = id
	} else {
		slog.Warn("缺少鸡蛋实体类型，玩家将无法投掷鸡蛋")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:experience_bottle"); ok {
		s.experienceBottleTypeID = id
	} else {
		slog.Warn("缺少附魔之瓶实体类型，玩家将无法投掷附魔之瓶")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:wither_skull"); ok {
		s.witherSkullTypeID = id
	} else {
		slog.Warn("缺少凋灵骷髅实体类型，凋灵将只进行近战")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:breeze_wind_charge"); ok {
		s.breezeWindChargeTypeID = id
	} else {
		slog.Warn("缺少风弹实体类型，旋风人将只进行近战")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:ender_pearl"); ok {
		s.enderPearlTypeID = id
	} else {
		slog.Warn("缺少末影珍珠实体类型，末影珍珠将无法投掷")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:small_fireball"); ok {
		s.smallFireballTypeID = id
	} else {
		slog.Warn("缺少小火球实体类型，烈焰人将只进行近战")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:fireball"); ok {
		s.largeFireballTypeID = id
	} else {
		slog.Warn("缺少大火球实体类型，恶魂将只进行近战")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:splash_potion"); ok {
		s.splashPotionTypeID = id
	} else {
		slog.Warn("缺少喷溅药水实体类型，喷溅药水将无法投掷")
	}
	if id, ok := staticLookup("minecraft:entity_type", "minecraft:lingering_potion"); ok {
		s.lingeringPotionTypeID = id
	} else {
		slog.Warn("缺少滞留药水实体类型，滞留药水将无法投掷")
	}
	if dragonType, ok := staticLookup("minecraft:entity_type", "minecraft:ender_dragon"); ok {
		s.dragonTypeID = dragonType
	}
	if crystalType, ok := staticLookup("minecraft:entity_type", "minecraft:end_crystal"); ok {
		s.endCrystalTypeID = crystalType
	}
	if fireballType, ok := staticLookup("minecraft:entity_type", "minecraft:dragon_fireball"); ok {
		s.dragonFireballTypeID = fireballType
	} else {
		slog.Warn("缺少末影龙火球实体类型，末影龙火球将跳过")
	}
	if frameType, ok := staticLookup("minecraft:entity_type", "minecraft:item_frame"); ok {
		s.itemFrameTypeID = frameType
	} else {
		slog.Warn("缺少物品展示框实体类型，末地船展示框将跳过")
	}
	if glowType, ok := staticLookup("minecraft:entity_type", "minecraft:glow_item_frame"); ok {
		s.glowItemFrameTypeID = glowType
	} else {
		slog.Warn("缺少发光物品展示框实体类型，将回退为普通展示框")
	}
	if paintingType, ok := staticLookup("minecraft:entity_type", "minecraft:painting"); ok {
		s.paintingTypeID = paintingType
	} else {
		slog.Warn("缺少画实体类型，画物品将无法放置")
	}
	for _, entry := range []struct {
		name   string
		target *int32
	}{
		{"minecraft:text_display", &s.textDisplayTypeID},
		{"minecraft:item_display", &s.itemDisplayTypeID},
		{"minecraft:block_display", &s.blockDisplayTypeID},
		{"minecraft:marker", &s.markerTypeID},
		{"minecraft:interaction", &s.interactionTypeID},
	} {
		if id, ok := staticLookup("minecraft:entity_type", entry.name); ok {
			*entry.target = id
		}
	}
	for _, item := range []struct {
		entry  string
		target *int32
	}{
		{"minecraft:entity.arrow.shoot", &s.soundArrowShoot},
		{"minecraft:entity.arrow.hit", &s.soundArrowHit},
		{"minecraft:entity.arrow.hit", &s.soundArrowHitBlock},
		{"minecraft:entity.creeper.primed", &s.soundCreeperPrime},
		{"minecraft:entity.player.hurt", &s.soundPlayerHurt},
		{"minecraft:item.flintandsteel.use", &s.soundFlintUse},
		{"minecraft:block.end_portal_frame.fill", &s.soundEndPortalFrameFill},
		{"minecraft:block.end_portal.spawn", &s.soundEndPortalSpawn},
		{"minecraft:block.portal.travel", &s.soundPortalTravel},
	} {
		id, ok := staticLookup("minecraft:sound_event", item.entry)
		if !ok {
			slog.Error("缺少音效注册表条目，生物系统将被禁用", "entry", item.entry)
			s.mobsEnabled = false
			return
		}
		*item.target = id
	}
	s.arrowsEnabled = s.mobsEnabled
	// 兼容字段：soundMobHurt/soundMobDeath 是僵尸音效（回退用）。
	s.soundMobHurt = s.mobHurtSounds[mobZombie]
	s.soundMobDeath = s.mobDeathSounds[mobZombie]
	s.zombieTypeID = s.mobTypeIDs[mobZombie]
	// 末影人传送音效：可选（缺失时仅不播放音效）。
	if teleport, ok := staticLookup("minecraft:sound_event", "minecraft:entity.enderman.teleport"); ok {
		s.soundEndermanTeleport = teleport
	}
	// 盾牌格挡音效：可选。
	if shieldBlock, ok := staticLookup("minecraft:sound_event", "minecraft:item.shield.block"); ok {
		s.soundShieldBlock = shieldBlock
	}
	// 农业音效（锄地/种植/骨粉）：可选，缺失时静默。
	for _, entry := range []struct {
		name   string
		target *int32
	}{
		{"minecraft:item.hoe.till", &s.soundHoeTill},
		{"minecraft:item.crop.plant", &s.soundCropPlant},
		{"minecraft:item.bone_meal.use", &s.soundBoneMealUse},
	} {
		if id, ok := staticLookup("minecraft:sound_event", entry.name); ok {
			*entry.target = id
		}
	}
}

// moveFlyingMobToward 让飞行生物以三维直线靠近目标；不进行方块碰撞，
// 供幻翼/恼鬼等可穿行于空中的生物使用。需要一个世界中转（碰撞盒校验）的
// 调用方使用 moveFlyingMobTowardWorld。
func (s *Server) moveFlyingMobToward(m *mob, x, y, z, speed float64) bool {
	speed *= mobMovementMultiplier(m)
	dx, dy, dz := x-m.X, y-m.Y, z-m.Z
	distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
	if distance < 0.05 {
		return false
	}
	m.X += dx / distance * speed
	m.Y += dy / distance * speed
	m.Z += dz / distance * speed
	m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
	return true
}

// mobFlyingNodeSize 返回飞行生物在寻路网格上占用的方块尺寸（宽, 高）。
// 原版碰撞盒（1.21.11）：Allay 0.35×0.6、Vex 0.4×0.8、Phantom 0.9×0.5、
// Bat 0.5×0.9、Bee 0.7×0.6、Parrot 0.5×0.9，都不到 1 格宽且不足 2 格高，
// Ghast 与 Happy Ghast 为 4×4。
// 网格按整格取整：小型飞行生物占 1×1（因此 1 格高的缝隙可以飞过，与原版
// 一致）；恶魂按 3×3×3 近似 —— 若按 4×4×4 整格判定，贴墙悬停时自身碰撞盒
// 就与方块重叠，恶魂会完全无法移动。
func mobFlyingNodeSize(kind mobKind) (width, height int) {
	switch kind {
	case mobGhast, mobHappyGhast:
		return 3, 3
	}
	return 1, 1
}

// mobFlyingNodeClear 检查以 (x,y,z) 为脚部的飞行碰撞盒是否全部为空气。
// 与 mobNodeClear 的区别：按 mobFlyingNodeSize 取生物实际尺寸，而不是统一
// 按 2 格高（小体型飞行生物可以从 1 格高的缝隙飞过）。
func (s *Server) mobFlyingNodeClear(w *world.World, x, y, z int, kind mobKind) bool {
	width, height := mobFlyingNodeSize(kind)
	half := width / 2
	for dx := -half; dx <= half; dx++ {
		for dz := -half; dz <= half; dz++ {
			for dy := 0; dy < height; dy++ {
				if !s.isAirState(w.BlockAtNoLoad(x+dx, y+dy, z+dz)) {
					return false
				}
			}
		}
	}
	return true
}

// followFlyingPath 沿三维空气路径前进；节点被方块占用时清空路径并回退
// 到直线飞行。调用方必须持有 entityMu。
func (s *Server) followFlyingPath(w *world.World, m *mob, speed float64) bool {
	for m.PathStep < len(m.Path) {
		node := m.Path[m.PathStep]
		centerX, centerY, centerZ := float64(node.X)+0.5, float64(node.Y), float64(node.Z)+0.5
		dx, dy, dz := centerX-m.X, centerY-m.Y, centerZ-m.Z
		distance := math.Sqrt(dx*dx + dy*dy + dz*dz)
		if distance <= 0.4 {
			m.PathStep++
			continue
		}
		step := min(speed, distance)
		// 首选完整三维步进；斜向步进擦到门框/墙角时退化为水平/单轴
		// 步进，垂直目标（dx=dz=0）则单独沿 Y 轴移动，避免把整条路径作废。
		sx, sy, sz := dx/distance*step, dy/distance*step, dz/distance*step
		options := [][3]float64{
			{sx, sy, sz},
			{sx, 0, sz},
			{sx, 0, 0},
			{0, 0, sz},
			{0, sy, 0},
		}
		for _, option := range options {
			if option[0] == 0 && option[1] == 0 && option[2] == 0 {
				continue
			}
			nx, ny, nz := m.X+option[0], m.Y+option[1], m.Z+option[2]
			bx, by, bz := int(math.Floor(nx)), int(math.Floor(ny)), int(math.Floor(nz))
			if !s.mobFlyingNodeClear(w, bx, by, bz, m.Kind) {
				continue
			}
			m.X, m.Y, m.Z = nx, ny, nz
			m.Yaw = float32(math.Atan2(-dx, dz) * 180 / math.Pi)
			return true
		}
		m.Path = nil
		m.PathStep = 0
		m.Path3D = false
		return false
	}
	return false
}

// moveFlyingMobTowardWorld 让飞行生物通过三维空气 A* 绕开方块；找不到
// 路径时回退到直线飞行（原版 Phantom/Ghast 的移动近似）。
func (s *Server) moveFlyingMobTowardWorld(w *world.World, m *mob, x, y, z, speed float64) bool {
	if w == nil || m == nil {
		return false
	}
	goal := world.PathNode{X: int(math.Floor(x)), Y: int(math.Floor(y)), Z: int(math.Floor(z))}
	// 目标改变时丢弃旧路径，避免继续沿上一目标的三维路径飞走。
	// FindPath3D 在 Chebyshev 距离 <=1 时即到达，因此路径末节点只需与
	// 目标各轴相差不超过 1 就视为同一目标。
	if m.Path3D && len(m.Path) > 0 {
		last := m.Path[len(m.Path)-1]
		if !flyingPathGoalMatches(last, goal) {
			m.Path = nil
			m.PathStep = 0
			m.Path3D = false
			m.PathCooldown = 0
		}
	}
	if m.Path3D && len(m.Path) > 0 {
		if s.followFlyingPath(w, m, speed) {
			return true
		}
		m.Path = nil
		m.PathStep = 0
		m.Path3D = false
	}
	if m.PathCooldown > 0 {
		m.PathCooldown--
	} else {
		grid := func(bx, by, bz int) bool {
			return s.mobFlyingNodeClear(w, bx, by, bz, m.Kind)
		}
		from := world.PathNode{X: int(math.Floor(m.X)), Y: int(math.Floor(m.Y)), Z: int(math.Floor(m.Z))}
		limits := world.DefaultPath3DLimits()
		limits.MaxNodes = 256
		limits.MaxRange = 20
		if path := world.FindPath3D(grid, from, goal, limits); len(path) > 0 {
			m.Path = path
			m.PathStep = 0
			m.Path3D = true
			m.PathCooldown = 20
			if s.followFlyingPath(w, m, speed) {
				return true
			}
		} else {
			m.PathCooldown = 40
		}
	}
	// 直线飞行回退：原版飞行生物仍然与方块碰撞，因此这一步若把生物撞进
	// 方块就退回原位（已经嵌在方块里的生物不限制，避免永久无法脱困）。
	fromX, fromY, fromZ := m.X, m.Y, m.Z
	if !s.moveFlyingMobToward(m, x, y, z, speed) {
		return false
	}
	toX, toY, toZ := int(math.Floor(m.X)), int(math.Floor(m.Y)), int(math.Floor(m.Z))
	if s.mobFlyingNodeClear(w, toX, toY, toZ, m.Kind) {
		return true
	}
	if s.mobFlyingNodeClear(w, int(math.Floor(fromX)), int(math.Floor(fromY)), int(math.Floor(fromZ)), m.Kind) {
		m.X, m.Y, m.Z = fromX, fromY, fromZ
		return false
	}
	return true
}

// tickFlyingMobWander 推进没有专门目标的小型飞行生物（蝙蝠/鹦鹉）的
// 三维空中游荡。目标选在当前格附近 2–8 格内的空气格，使用带碰撞校验的
// 三维空气 A* 靠近；找不到可行落点时原地等待下一次选点，绝不穿墙。
// 调用方必须持有 entityMu。
func (s *Server) tickFlyingMobWander(w *world.World, m *mob, speed float64) bool {
	if s == nil || w == nil || m == nil || m.Dead || m.NoAI || m.Sitting || m.Passenger != nil {
		return false
	}
	if m.Kind == mobBat && m.BatResting {
		return false
	}
	if m.WanderTicks > 0 {
		dx, dy, dz := m.WanderX-m.X, m.WanderY-m.Y, m.WanderZ-m.Z
		if math.Sqrt(dx*dx+dy*dy+dz*dz) <= 0.6 {
			m.WanderTicks = 0
			m.Path = nil
			m.PathStep = 0
			m.Path3D = false
			return false
		}
		m.WanderTicks--
		if m.WanderTicks == 0 {
			m.Path = nil
			m.PathStep = 0
			m.Path3D = false
			return false
		}
		return s.moveFlyingMobTowardWorld(w, m, m.WanderX, m.WanderY, m.WanderZ, speed)
	}
	for attempt := 0; attempt < 6; attempt++ {
		angle := float64(s.nextRandom()%6283185) / 1000000
		radius := 2.0 + float64(s.nextRandom()%600)/100
		tx := m.X + math.Cos(angle)*radius
		tz := m.Z + math.Sin(angle)*radius
		ty := m.Y + (float64(int(s.nextRandom()%5))-2)*0.5
		if !s.insideBorder(tx, tz) {
			continue
		}
		if !s.mobFlyingNodeClear(w, int(math.Floor(tx)), int(math.Floor(ty)), int(math.Floor(tz)), m.Kind) {
			continue
		}
		m.WanderX, m.WanderY, m.WanderZ = tx, ty, tz
		m.WanderTicks = 60 + int(s.nextRandom()%60)
		m.Path = nil
		m.PathStep = 0
		m.Path3D = false
		m.PathCooldown = 0
		return s.moveFlyingMobTowardWorld(w, m, tx, ty, tz, speed)
	}
	m.WanderTicks = 20
	return false
}

// flyingPathGoalMatches 报告三维路径末节点是否已到达目标附近（FindPath3D
// 在 Chebyshev 距离 <=1 时即判定到达）。
func flyingPathGoalMatches(last, goal world.PathNode) bool {
	within := func(d int) bool { return d >= -1 && d <= 1 }
	return within(last.X-goal.X) && within(last.Y-goal.Y) && within(last.Z-goal.Z)
}
