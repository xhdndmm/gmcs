//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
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
// 该状态只存在于内存（不写区块方块实体、不写 entities.json）：服务器重启
// 或区块卸载后试炼刷怪笼回到未激活状态，未结算的不祥物品生成器同样消失。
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

// tickTrialSpawners 推进全部试炼刷怪笼：清空后进入冷却，冷却结束后删除
// 运行时状态（方块保持可再次激活），不祥模式在清空时生成一台不祥物品
// 生成器作为奖励。
func (s *Server) tickTrialSpawners() {
	type trialSpawnerReward struct {
		dim     world.Dimension
		x, y, z int
		ominous bool
	}
	var rewards []trialSpawnerReward
	s.trialMu.Lock()
	s.entityMu.Lock()
	for key, runtime := range s.trialSpawners {
		if runtime.Starting {
			continue
		}
		if runtime.Cooldown > 0 {
			runtime.Cooldown--
			if runtime.Cooldown == 0 {
				delete(s.trialSpawners, key)
				s.setTrialSpawnerBlockState(key.dim, [3]int{key.x, key.y, key.z}, false, 0) // inactive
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
			continue
		}
		if runtime.EjectTicks > 0 {
			runtime.EjectTicks--
			if runtime.EjectTicks == 0 {
				runtime.Cooldown = trialSpawnerCooldownTicks
				s.setTrialSpawnerBlockState(key.dim, [3]int{key.x, key.y, key.z}, false, 5) // cooldown
			}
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

// removeTrialSpawner 清除被破坏方块对应的试炼刷怪笼运行时状态。
func (s *Server) removeTrialSpawner(dim world.Dimension, x, y, z int) {
	s.trialMu.Lock()
	delete(s.trialSpawners, trialChamberBlockKey{dim: dim, x: x, y: y, z: z})
	s.trialMu.Unlock()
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
