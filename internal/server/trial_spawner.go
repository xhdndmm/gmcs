//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 试炼刷怪笼（minecraft:trial_spawner）运行时。
//
// 垂直切片范围（明确的行为边界，未与 jar 逐字段对照）：
//   - 空手右键方块即激活（原版 TrialSpawner 的“玩家交互 → INACTIVE →
//     WAITING_FOR_PLAYERS → ACTIVE”流程被压缩为一次交互直接进入 ACTIVE，
//     且只实现 useWithoutItem 的空手路径）；
//   - 按 8 格内已加入玩家数量生成 1–3 只生物（原版按配置
//     total_mobs/simultaneous_mobs + 每名玩家增量计算，gmcs 用玩家数近似）；
//   - 全部生成物死亡后进入冷却（20 秒）；冷却结束允许再次激活；
//   - 激活者带有不祥之兆（minecraft:bad_omen）时进入不祥模式：生物池换成
//     更强的变体并额外生成 1 只，清完后在原地生成一台不祥物品生成器，
//     由它倒计时后弹出不祥之瓶（见 ominous_item_spawner.go）；
//   - 破坏方块清除运行时状态。
//
// 运行时状态写入区块方块实体（world.BlockEntity 的 TrialSpawner* 字段，
// 随区块保存），区块卸载/重载或服务器重启后由扫描/首次交互恢复；冷却
// 结束与方块破坏时清除持久化字段。原版 TrialSpawner 的 NBT 字段并未逐项
// 对应，这里是 gmcs 自有的状态快照（见 world/block_entity.go）。
// 方块状态属性（trial_spawner_state/ominous）不随运行时状态同步，客户端看到
// 的仍是未激活外观；这是已知的视觉近似。
const (
	// trialSpawnerBlockName 是试炼刷怪笼方块名。
	trialSpawnerBlockName = "minecraft:trial_spawner"
	// trialSpawnerPlayerRange 是激活时统计玩家的水平半径（格）。
	trialSpawnerPlayerRange = 8.0
	// trialSpawnerMaxMobs 是单次激活生成生物数量上限（普通模式 1–3 只）。
	trialSpawnerMaxMobs = 3
	// trialSpawnerCooldownTicks 是全部生物死亡后的重置冷却（20 秒）。
	// 原版 TrialSpawner 的冷却常量尚未与 jar 逐字段核对，这里取可测试的近似值。
	trialSpawnerCooldownTicks = 200
	// trialChamberScanInterval 是扫描已加载区块、恢复试炼刷怪笼/宝库运行时
	// 状态的间隔（tick）。
	trialChamberScanInterval = 20
)

// trialSpawnerNormalMobs 是普通模式的生物池（试炼密室常见近战/远程怪）。
var trialSpawnerNormalMobs = []mobKind{
	mobZombie, mobSkeleton, mobSpider, mobCaveSpider, mobSilverfish,
}

// trialSpawnerOminousMobs 是不祥模式的生物池：原版不祥试炼刷怪笼会换成
// 更强的变体，这里取已接入的 bogged/stray/husk/breeze。
var trialSpawnerOminousMobs = []mobKind{
	mobBogged, mobStray, mobHusk, mobBreeze,
}

// trialChamberBlockKey 是试炼密室运行时状态（试炼刷怪笼/宝库）的键：维度 +
// 方块坐标。
type trialChamberBlockKey struct {
	dim     world.Dimension
	x, y, z int
}

// trialSpawnerRuntime 是一台试炼刷怪笼的运行时状态；字段由 Server.trialMu
// 保护。
type trialSpawnerRuntime struct {
	// Starting 表示激活流程正在生成生物（此时不能判定“全部死亡”）。
	Starting bool
	// Active 表示已经生成生物、等待清空。
	Active bool
	// Ominous 表示本次激活处于不祥模式。
	Ominous bool
	// MobIDs 是本次激活生成的生物实体 ID。
	MobIDs map[int32]struct{}
	// Cooldown 是清空后的剩余重置冷却（tick）。
	Cooldown int
	// RewardTicks/EjectTicks 是清空后 waiting_for_reward_ejection /
	// ejecting_reward 两个相位；OminousReward 记录本次奖励是否不祥。
	RewardTicks   int
	EjectTicks    int
	OminousReward bool
}

// trialSpawnerBlockEntityTypeID 返回试炼刷怪笼方块实体类型 ID（注册表缺失时为 0）。
var trialSpawnerBlockEntityTypeID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:block_entity_type", trialSpawnerBlockName)
	return id
})

// trialSpawnerRuntimeFromEntity 从方块实体构建运行时状态；没有持久化状态时
// 返回 nil。
func trialSpawnerRuntimeFromEntity(entity world.BlockEntity) *trialSpawnerRuntime {
	if !entity.TrialSpawnerStarting && !entity.TrialSpawnerActive &&
		!entity.TrialSpawnerOminous && !entity.TrialSpawnerOminousReward &&
		entity.TrialSpawnerCooldown == 0 && entity.TrialSpawnerRewardTicks == 0 &&
		entity.TrialSpawnerEjectTicks == 0 && len(entity.TrialSpawnerMobIDs) == 0 {
		return nil
	}
	runtime := &trialSpawnerRuntime{
		Starting:      entity.TrialSpawnerStarting,
		Active:        entity.TrialSpawnerActive,
		Ominous:       entity.TrialSpawnerOminous,
		Cooldown:      int(entity.TrialSpawnerCooldown),
		RewardTicks:   int(entity.TrialSpawnerRewardTicks),
		EjectTicks:    int(entity.TrialSpawnerEjectTicks),
		OminousReward: entity.TrialSpawnerOminousReward,
	}
	if len(entity.TrialSpawnerMobIDs) > 0 {
		runtime.MobIDs = make(map[int32]struct{}, len(entity.TrialSpawnerMobIDs))
		for _, id := range entity.TrialSpawnerMobIDs {
			runtime.MobIDs[id] = struct{}{}
		}
	}
	return runtime
}

// restoreTrialSpawner 把方块实体中的持久化状态载入运行时表；已有运行时
// 状态时不覆盖。Starting 只还原标记：若进程在生成生物中途退出，恢复后不会
// 自动补完这一波（原版状态机未逐字段核对，见 world/block_entity.go）。
func (s *Server) restoreTrialSpawner(dim world.Dimension, pos [3]int, entity world.BlockEntity) {
	runtime := trialSpawnerRuntimeFromEntity(entity)
	if runtime == nil {
		return
	}
	key := trialChamberBlockKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.trialMu.Lock()
	defer s.trialMu.Unlock()
	if _, ok := s.trialSpawners[key]; ok {
		return
	}
	if s.trialSpawners == nil {
		s.trialSpawners = make(map[trialChamberBlockKey]*trialSpawnerRuntime)
	}
	s.trialSpawners[key] = runtime
}

// ensureTrialSpawnerRuntime 在运行时表缺少该试炼刷怪笼时从方块实体恢复。
// 由交互路径在首次访问时调用，避免区块重载后到下一次扫描前重新激活。
func (s *Server) ensureTrialSpawnerRuntime(w *world.World, dim world.Dimension, x, y, z int) {
	if w == nil || !w.ChunkLoaded(x, z) {
		return
	}
	key := trialChamberBlockKey{dim: dim, x: x, y: y, z: z}
	s.trialMu.Lock()
	_, ok := s.trialSpawners[key]
	s.trialMu.Unlock()
	if ok {
		return
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		return
	}
	s.restoreTrialSpawner(dim, [3]int{x, y, z}, entity)
}

// persistTrialSpawner 把运行时状态写入区块方块实体（runtime 为 nil 时清除
// 试炼刷怪笼持久化字段）。调用方必须持有 s.trialMu。
func (s *Server) persistTrialSpawner(key trialChamberBlockKey, runtime *trialSpawnerRuntime) {
	w := s.worldFor(key.dim)
	if w == nil || !w.ChunkLoaded(key.x, key.z) {
		return
	}
	if name, ok := s.blockNameOf(w.BlockAtNoLoad(key.x, key.y, key.z)); !ok || name != trialSpawnerBlockName {
		return
	}
	entity, err := w.BlockEntityAt(key.x, key.y, key.z)
	if err != nil {
		return
	}
	if typeID := trialSpawnerBlockEntityTypeID(); typeID != 0 {
		entity.TypeID = typeID
	}
	if runtime == nil {
		if trialSpawnerRuntimeFromEntity(entity) == nil {
			return
		}
		entity.TrialSpawnerStarting = false
		entity.TrialSpawnerActive = false
		entity.TrialSpawnerOminous = false
		entity.TrialSpawnerOminousReward = false
		entity.TrialSpawnerCooldown = 0
		entity.TrialSpawnerRewardTicks = 0
		entity.TrialSpawnerEjectTicks = 0
		entity.TrialSpawnerMobIDs = nil
	} else {
		entity.TrialSpawnerStarting = runtime.Starting
		entity.TrialSpawnerActive = runtime.Active
		entity.TrialSpawnerOminous = runtime.Ominous
		entity.TrialSpawnerOminousReward = runtime.OminousReward
		entity.TrialSpawnerCooldown = int32(runtime.Cooldown)
		entity.TrialSpawnerRewardTicks = int32(runtime.RewardTicks)
		entity.TrialSpawnerEjectTicks = int32(runtime.EjectTicks)
		if len(runtime.MobIDs) == 0 {
			entity.TrialSpawnerMobIDs = nil
		} else {
			ids := make([]int32, 0, len(runtime.MobIDs))
			for id := range runtime.MobIDs {
				ids = append(ids, id)
			}
			entity.TrialSpawnerMobIDs = ids
		}
	}
	if err := w.SetBlockEntity(key.x, key.y, key.z, entity); err != nil {
		slog.Error("写回试炼刷怪笼状态失败", "x", key.x, "y", key.y, "z", key.z, "error", err)
	}
}

// flushTrialSpawner 读取当前运行时状态并写入方块实体（调用方不得持有
// s.trialMu）。
func (s *Server) flushTrialSpawner(key trialChamberBlockKey) {
	s.trialMu.Lock()
	defer s.trialMu.Unlock()
	s.persistTrialSpawner(key, s.trialSpawners[key])
}

// trialSpawnerStateWith 返回保留 ominous 并设置 trial_spawner_state 的方块状态。
// reports/blocks.json：12 个状态按 ominous(2) × state(6) 排列。
func trialSpawnerStateWith(state uint16, ominous bool, phase int) (uint16, bool) {
	if phase < 0 || phase > 5 {
		return 0, false
	}
	base, ok := registry.BlockStateIDs[trialSpawnerBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != trialSpawnerBlockName || r.End-r.Start != 11 || state < r.Start || state > r.End {
		return 0, false
	}
	offset := phase
	if !ominous {
		offset += 6
	}
	return r.Start + uint16(offset), true
}

// trialSpawnerStateOf 返回 (ominous, phase)。
func trialSpawnerStateOf(state uint16) (bool, int, bool) {
	base, ok := registry.BlockStateIDs[trialSpawnerBlockName]
	if !ok {
		return false, 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != trialSpawnerBlockName || r.End-r.Start != 11 || state < r.Start || state > r.End {
		return false, 0, false
	}
	offset := int(state - r.Start)
	return offset < 6, offset % 6, true
}

// setTrialSpawnerBlockState 把运行时相位写回方块状态（客户端动画/外观）。
func (s *Server) setTrialSpawnerBlockState(dim world.Dimension, pos [3]int, ominous bool, phase int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	next, ok := trialSpawnerStateWith(w.BlockAtNoLoad(pos[0], pos[1], pos[2]), ominous, phase)
	if !ok || !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
}

// tryUseTrialSpawner 处理空手右键试炼刷怪笼：激活并生成一波生物。不是试炼
// 刷怪笼或手持物品时返回 false（交回物品使用/方块放置流程）；其余情况
// 返回 true，表示交互已被方块消费。
func (s *Server) tryUseTrialSpawner(player *session, w *world.World, dim world.Dimension, x, y, z int, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok || name != trialSpawnerBlockName {
		return false
	}
	// 原版 TrialSpawnerBlock.useWithoutItem：只有空手右键才激活；手持物品时
	// 交回物品使用/方块放置流程（例如潜行放置方块）。
	if !player.inventory.Get(player.selectedHotbarSlot()).IsEmpty() {
		return false
	}
	if w == nil || !s.mobsEnabled {
		return true
	}
	s.ensureTrialSpawnerRuntime(w, dim, x, y, z)
	ominous := player.hasEffect(registry.MobEffectBadOmen)
	playerCount := s.trialSpawnerPlayerCount(player, dim, x, y, z)
	mobCount := min(max(playerCount, 1), trialSpawnerMaxMobs)
	if ominous {
		// 不祥模式更强：额外生成 1 只（总上限放宽到 4）。
		mobCount++
	}
	pool := trialSpawnerNormalMobs
	if ominous {
		pool = trialSpawnerOminousMobs
	}
	key := trialChamberBlockKey{dim: dim, x: x, y: y, z: z}
	s.trialMu.Lock()
	runtime := s.trialSpawners[key]
	if runtime == nil {
		runtime = &trialSpawnerRuntime{}
		if s.trialSpawners == nil {
			s.trialSpawners = make(map[trialChamberBlockKey]*trialSpawnerRuntime)
		}
		s.trialSpawners[key] = runtime
	}
	if runtime.Starting || runtime.Active || runtime.Cooldown > 0 {
		s.trialMu.Unlock()
		return true
	}
	runtime.Starting = true
	s.trialMu.Unlock()

	ids := make([]int32, 0, mobCount)
	for i := 0; i < mobCount; i++ {
		kind := pool[s.nextInt(len(pool))]
		offset := trialSpawnerSpawnOffset(i)
		m := s.addMob(dim, kind, float64(x)+0.5+offset[0], float64(y), float64(z)+0.5+offset[1])
		if m != nil {
			ids = append(ids, m.ID)
		}
	}

	s.trialMu.Lock()
	runtime.Starting = false
	if len(ids) == 0 {
		// 生成失败（注册表/区块异常）：直接进入冷却，避免反复空转。
		runtime.Ominous = false
		runtime.Cooldown = trialSpawnerCooldownTicks
		s.trialMu.Unlock()
		s.flushTrialSpawner(key)
		return true
	}
	runtime.Active = true
	runtime.Ominous = ominous
	runtime.RewardTicks = 0
	runtime.EjectTicks = 0
	runtime.MobIDs = make(map[int32]struct{}, len(ids))
	for _, id := range ids {
		runtime.MobIDs[id] = struct{}{}
	}
	s.trialMu.Unlock()
	s.setTrialSpawnerBlockState(dim, [3]int{x, y, z}, ominous, 2) // active
	s.flushTrialSpawner(key)
	return true
}

// trialSpawnerSpawnOffset 返回第 i 只生物相对刷怪笼中心的水平偏移。
// 原版在 spawn_range 内随机取点；这里用固定的环形偏移保证可测试且不会
// 生成在方块内部。
func trialSpawnerSpawnOffset(i int) [2]float64 {
	offsets := [8][2]float64{
		{1.5, 0}, {-1.5, 0}, {0, 1.5}, {0, -1.5},
		{1.5, 1.5}, {-1.5, -1.5}, {1.5, -1.5}, {-1.5, 1.5},
	}
	return offsets[i%len(offsets)]
}

// trialSpawnerPlayerCount 返回以刷怪笼为中心、水平半径
// trialSpawnerPlayerRange 内的已加入玩家数量；激活者自身至少计 1（测试与
// 直接调用路径中激活者可能尚未进入 playerSnapshot）。
func (s *Server) trialSpawnerPlayerCount(player *session, dim world.Dimension, x, y, z int) int {
	count := 1
	cx, cz := float64(x)+0.5, float64(z)+0.5
	for _, other := range s.playerSnapshot() {
		if other == player || other == nil || !other.isJoined() || other.dimensionID() != dim {
			continue
		}
		ox, oy, oz, _, _ := other.playerPosition()
		if oy < float64(y)-8 || oy > float64(y)+8 {
			continue
		}
		dx, dz := ox-cx, oz-cz
		if dx*dx+dz*dz > trialSpawnerPlayerRange*trialSpawnerPlayerRange {
			continue
		}
		count++
	}
	return count
}

// scanTrialChambers 从已加载区块的方块实体恢复试炼刷怪笼/宝库运行时状态。
// 由 tickTrialSpawners 每 trialChamberScanInterval tick 调用一次，使服务器
// 重启后加载的区块能继续推进冷却/解锁倒计时。
func (s *Server) scanTrialChambers() {
	trialType, vaultType := trialSpawnerBlockEntityTypeID(), vaultBlockEntityTypeID()
	typeIDs := make(map[int32]bool, 2)
	if trialType != 0 {
		typeIDs[trialType] = true
	}
	if vaultType != 0 {
		typeIDs[vaultType] = true
	}
	if len(typeIDs) == 0 {
		return
	}
	for _, loaded := range s.knownWorlds() {
		for _, pos := range loaded.world.FurnaceBlockPositions(typeIDs) {
			entity, err := loaded.world.BlockEntityAt(pos[0], pos[1], pos[2])
			if err != nil {
				continue
			}
			name, _ := s.blockNameOf(loaded.world.BlockAtNoLoad(pos[0], pos[1], pos[2]))
			if trialType != 0 && entity.TypeID == trialType && name == trialSpawnerBlockName {
				s.restoreTrialSpawner(loaded.dim, pos, entity)
			}
			if vaultType != 0 && entity.TypeID == vaultType && name == vaultBlockName {
				s.restoreVault(loaded.dim, pos, entity)
			}
		}
	}
}

// tickTrialSpawners 推进全部试炼刷怪笼：清空后进入冷却，冷却结束后删除
// 运行时状态（方块保持可再次激活），不祥模式在清空时生成一台不祥物品
// 生成器作为奖励。运行时状态每次变化都写回方块实体，随区块保存。
func (s *Server) tickTrialSpawners() {
	s.trialChamberScanCounter++
	if s.trialChamberScanCounter >= trialChamberScanInterval {
		s.trialChamberScanCounter = 0
		s.scanTrialChambers()
	}
	type trialSpawnerReward struct {
		dim     world.Dimension
		x, y, z int
		ominous bool
	}
	var rewards []trialSpawnerReward
	s.trialMu.Lock()
	s.entityMu.Lock()
	for key, runtime := range s.trialSpawners {
		w := s.worldFor(key.dim)
		if w == nil || !w.ChunkLoaded(key.x, key.z) {
			// 区块已卸载：丢弃内存状态，重载后由方块实体恢复。
			delete(s.trialSpawners, key)
			continue
		}
		if runtime.Starting {
			s.persistTrialSpawner(key, runtime)
			continue
		}
		if runtime.Cooldown > 0 {
			runtime.Cooldown--
			if runtime.Cooldown == 0 {
				delete(s.trialSpawners, key)
				s.setTrialSpawnerBlockState(key.dim, [3]int{key.x, key.y, key.z}, false, 0) // inactive
				s.persistTrialSpawner(key, nil)
			} else {
				s.persistTrialSpawner(key, runtime)
			}
			continue
		}
		if runtime.RewardTicks > 0 {
			runtime.RewardTicks--
			if runtime.RewardTicks == 0 {
				runtime.EjectTicks = 20
				s.setTrialSpawnerBlockState(key.dim, [3]int{key.x, key.y, key.z}, runtime.OminousReward, 4) // ejecting
				rewards = append(rewards, trialSpawnerReward{
					dim: key.dim, x: key.x, y: key.y, z: key.z, ominous: runtime.OminousReward,
				})
			}
			s.persistTrialSpawner(key, runtime)
			continue
		}
		if runtime.EjectTicks > 0 {
			runtime.EjectTicks--
			if runtime.EjectTicks == 0 {
				runtime.Cooldown = trialSpawnerCooldownTicks
				s.setTrialSpawnerBlockState(key.dim, [3]int{key.x, key.y, key.z}, false, 5) // cooldown
			}
			s.persistTrialSpawner(key, runtime)
			continue
		}
		if !runtime.Active {
			continue
		}
		alive := false
		for id := range runtime.MobIDs {
			if mob := s.mobs[id]; mob != nil && !mob.Dead {
				alive = true
				break
			}
		}
		if alive {
			continue
		}
		runtime.Active = false
		runtime.MobIDs = nil
		runtime.OminousReward = runtime.Ominous
		runtime.RewardTicks = 20
		s.setTrialSpawnerBlockState(key.dim, [3]int{key.x, key.y, key.z}, runtime.Ominous, 3) // waiting for reward
		runtime.Ominous = false
		s.persistTrialSpawner(key, runtime)
	}
	s.entityMu.Unlock()
	s.trialMu.Unlock()

	for _, reward := range rewards {
		// 普通奖励：弹出一次战利品；不祥奖励额外生成不祥物品生成器，
		// 倒计时后弹出不祥之瓶。
		if stack, ok := s.rollVaultLoot(); ok {
			s.spawnItem(reward.dim, stack, float64(reward.x)+0.5, float64(reward.y)+1.0, float64(reward.z)+0.5,
				0, 0.2, 0, itemPickupDelayMining)
		}
		if reward.ominous {
			s.spawnOminousItemSpawner(reward.dim, trialChamberItem("minecraft:ominous_bottle", 1),
				float64(reward.x)+0.5, float64(reward.y)+1.2, float64(reward.z)+0.5, 0)
		}
	}
}

// removeTrialSpawner 清除被破坏方块对应的试炼刷怪笼运行时状态与方块实体
// 持久化字段。
func (s *Server) removeTrialSpawner(dim world.Dimension, x, y, z int) {
	s.trialMu.Lock()
	delete(s.trialSpawners, trialChamberBlockKey{dim: dim, x: x, y: y, z: z})
	s.trialMu.Unlock()
	if w := s.worldFor(dim); w != nil {
		if err := w.RemoveBlockEntity(x, y, z); err != nil {
			slog.Error("清除试炼刷怪笼方块实体失败", "x", x, "y", y, "z", z, "error", err)
		}
	}
}

// trialChamberItem 按物品名构造物品堆栈；注册表缺少该物品时返回空堆栈
// （调用方按空堆栈跳过生成）。
func trialChamberItem(name string, count int32) item.Stack {
	id, err := registry.ItemID(name)
	if err != nil {
		return item.Empty()
	}
	return item.Stack{ItemID: id, Count: count}
}
