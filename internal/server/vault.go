//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 宝库（minecraft:vault）运行时。
//
// 垂直切片范围（明确的行为边界，未与 jar 逐字段对照）：
//   - 右键宝库且手持试炼钥匙（minecraft:trial_key）或不祥试炼钥匙
//     （minecraft:ominous_trial_key）时消耗 1 把钥匙，开始 40 tick 的解锁；
//     解锁结束后弹出一份战利品并永久标记为已耗尽（原版按 rewarded_players
//     记录每名玩家、可重复开启；gmcs 简化为一次性，属于已知差异）；
//   - 普通钥匙弹出普通战利品（直接生成掉落物）；不祥钥匙进入不祥状态：
//     在原位生成一台不祥物品生成器，倒计时后弹出沉重核心
//     （minecraft:heavy_core，见 ominous_item_spawner.go）；
//   - 手持非钥匙物品/空手右键不消耗也不解锁，交互仍由宝库消费；
//   - 破坏方块清除运行时状态。
//
// 运行时状态（不祥标记/解锁倒计时/已领取玩家 UUID 集合）写入区块方块
// 实体（world.BlockEntity 的 Vault* 字段）并随区块保存，区块重载或服务器
// 重启后恢复，因此每名玩家的“只能领取一次”限制跨重启保持。原版 Vault 的
// NBT 字段并未逐项对应，这里是 gmcs 自有的状态快照。vault_state/ominous
// 方块状态会随解锁/弹出/复位相位写回并广播；原版的 4 格激活范围、每 20
// tick 一次弹出节奏与 display item 仍是近似。
const (
	// vaultBlockName 是宝库方块名。
	vaultBlockName = "minecraft:vault"
	// vaultUnlockTicks 是解锁到弹出战利品的延迟（2 秒）。
	vaultUnlockTicks = 40
	// vaultEjectTicks 是弹出战利品后的 ejecting 相位长度。原版 VaultState
	// 在 EJECTING 每 20 tick 结算一次，结算完回到 active/inactive；gmcs
	// 一次弹出完毕，用 20 tick 保留开启动画后再复位为 inactive。
	vaultEjectTicks = 20
	// vaultTrialKeyName / vaultOminousKeyName 是两种试炼钥匙的物品名。
	vaultTrialKeyName    = "minecraft:trial_key"
	vaultOminousKeyName  = "minecraft:ominous_trial_key"
	vaultOminousLootName = "minecraft:heavy_core"
	// maxVaultRewardedPlayers caps per-vault rewarded player tracking to prevent
	// unbounded memory and block-entity growth.
	maxVaultRewardedPlayers = 4096
)

// vaultLootEntry 是普通宝库战利品表的一项。
type vaultLootEntry struct {
	name string
	min  int32
	max  int32
}

// vaultNormalLoot 是普通宝库的小型战利品池（原版按 loot table + 随机
// 权重抽取；这里用等概率抽取近似，数量区间可测试）。
var vaultNormalLoot = []vaultLootEntry{
	{name: "minecraft:emerald", min: 2, max: 4},
	{name: "minecraft:diamond", min: 1, max: 2},
	{name: "minecraft:iron_ingot", min: 2, max: 5},
	{name: "minecraft:golden_apple", min: 1, max: 1},
	{name: "minecraft:enchanted_golden_apple", min: 1, max: 1},
}

// vaultRuntime 是一台宝库的运行时状态；字段由 Server.vaultMu 保护。
type vaultRuntime struct {
	// Ominous 表示本次开启使用不祥试炼钥匙。
	Ominous bool
	// UnlockTicks 是距离弹出战利品的剩余 tick；0 表示没有进行中的开启。
	UnlockTicks int
	// PlayerUUID 是本次开启者；Rewarded 记录已经领取过该宝库的玩家。
	PlayerUUID [16]byte
	Rewarded   map[[16]byte]struct{}
	// EjectTicks 是弹出战利品后 ejecting 相位的剩余 tick（仅内存态，
	// 不写入方块实体；重启后由 NeedsStateSync 把残留外观复位）。
	EjectTicks int
	// NeedsStateSync 表示运行时状态刚从方块实体恢复，下一 tick 需要把
	// 方块状态同步到运行时相位（清掉崩溃/卸载时残留的 unlocking/ejecting）。
	NeedsStateSync bool
}

// vaultBlockEntityTypeID 返回宝库方块实体类型 ID（注册表缺失时为 0）。
var vaultBlockEntityTypeID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:block_entity_type", vaultBlockName)
	return id
})

type r1708VaultIDTable struct {
	trialKeyID      int32
	hasTrialKey     bool
	ominousKeyID    int32
	hasOminousKey   bool
	ominousLootID   int32
	hasOminousLoot  bool
	normalLootIDs   []int32
	hasNormalLootID []bool
}

var r1708VaultIDs = sync.OnceValue(func() r1708VaultIDTable {
	var t r1708VaultIDTable
	if id, err := registry.ItemID(vaultTrialKeyName); err == nil {
		t.trialKeyID, t.hasTrialKey = id, true
	}
	if id, err := registry.ItemID(vaultOminousKeyName); err == nil {
		t.ominousKeyID, t.hasOminousKey = id, true
	}
	if id, err := registry.ItemID(vaultOminousLootName); err == nil {
		t.ominousLootID, t.hasOminousLoot = id, true
	}
	t.normalLootIDs = make([]int32, len(vaultNormalLoot))
	t.hasNormalLootID = make([]bool, len(vaultNormalLoot))
	for i, entry := range vaultNormalLoot {
		if id, err := registry.ItemID(entry.name); err == nil {
			t.normalLootIDs[i] = id
			t.hasNormalLootID[i] = true
		}
	}
	return t
})

// hasVaultEntityState reports whether the block entity holds any persisted
// vault state without allocating.
func hasVaultEntityState(entity world.BlockEntity) bool {
	return entity.VaultOminous || entity.VaultUnlockTicks != 0 ||
		entity.VaultPlayerUUID != [16]byte{} || len(entity.VaultRewarded) != 0
}

// vaultRuntimeFromEntity 从方块实体构建运行时状态；没有持久化状态时返回 nil。
func vaultRuntimeFromEntity(entity world.BlockEntity) *vaultRuntime {
	if !hasVaultEntityState(entity) {
		return nil
	}
	unlockTicks := int(entity.VaultUnlockTicks)
	if unlockTicks < 0 {
		unlockTicks = 0
	} else if unlockTicks > vaultUnlockTicks {
		unlockTicks = vaultUnlockTicks
	}
	runtime := &vaultRuntime{
		Ominous:        entity.VaultOminous,
		UnlockTicks:    unlockTicks,
		PlayerUUID:     entity.VaultPlayerUUID,
		NeedsStateSync: true,
	}
	if len(entity.VaultRewarded) > 0 {
		limit := len(entity.VaultRewarded)
		if limit > maxVaultRewardedPlayers {
			limit = maxVaultRewardedPlayers
		}
		runtime.Rewarded = make(map[[16]byte]struct{}, limit)
		for _, id := range entity.VaultRewarded {
			if len(runtime.Rewarded) >= maxVaultRewardedPlayers {
				break
			}
			runtime.Rewarded[id] = struct{}{}
		}
	}
	return runtime
}

// restoreVault 把方块实体中的持久化状态载入运行时表；已有运行时状态时
// 不覆盖。
func (s *Server) restoreVault(dim world.Dimension, pos [3]int, entity world.BlockEntity) {
	runtime := vaultRuntimeFromEntity(entity)
	if runtime == nil {
		return
	}
	key := trialChamberBlockKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	if _, ok := s.vaults[key]; ok {
		return
	}
	if s.vaults == nil {
		s.vaults = make(map[trialChamberBlockKey]*vaultRuntime)
	}
	s.vaults[key] = runtime
}

// ensureVaultRuntime 在运行时表缺少该宝库时从方块实体恢复，避免区块重载后
// 到下一次扫描前丢失已领取玩家集合或正在进行的解锁。
func (s *Server) ensureVaultRuntime(w *world.World, dim world.Dimension, x, y, z int) {
	if w == nil || !w.ChunkLoaded(x, z) {
		return
	}
	key := trialChamberBlockKey{dim: dim, x: x, y: y, z: z}
	s.vaultMu.Lock()
	_, ok := s.vaults[key]
	s.vaultMu.Unlock()
	if ok {
		return
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		return
	}
	s.restoreVault(dim, [3]int{x, y, z}, entity)
}

// persistVault 把运行时状态写入区块方块实体（runtime 为 nil 时清除宝库
// 持久化字段）。调用方必须持有 s.vaultMu。
func (s *Server) persistVault(key trialChamberBlockKey, runtime *vaultRuntime) {
	w := s.worldFor(key.dim)
	if w == nil || !w.ChunkLoaded(key.x, key.z) {
		return
	}
	if _, _, isVault := vaultStateOf(w.BlockAtNoLoad(key.x, key.y, key.z)); !isVault {
		return
	}
	entity, err := w.BlockEntityAt(key.x, key.y, key.z)
	if err != nil {
		return
	}
	if typeID := vaultBlockEntityTypeID(); typeID != 0 {
		entity.TypeID = typeID
	}
	if runtime == nil {
		if !hasVaultEntityState(entity) {
			return
		}
		entity.VaultOminous = false
		entity.VaultUnlockTicks = 0
		entity.VaultPlayerUUID = [16]byte{}
		entity.VaultRewarded = nil
	} else {
		entity.VaultOminous = runtime.Ominous
		entity.VaultUnlockTicks = int32(runtime.UnlockTicks)
		entity.VaultPlayerUUID = runtime.PlayerUUID
		if len(runtime.Rewarded) == 0 {
			entity.VaultRewarded = nil
		} else {
			rewarded := entity.VaultRewarded[:0]
			capLen := len(runtime.Rewarded)
			if capLen > maxVaultRewardedPlayers {
				capLen = maxVaultRewardedPlayers
			}
			if cap(rewarded) < capLen {
				rewarded = make([][16]byte, 0, capLen)
			}
			for id := range runtime.Rewarded {
				if len(rewarded) >= maxVaultRewardedPlayers {
					break
				}
				rewarded = append(rewarded, id)
			}
			entity.VaultRewarded = rewarded
		}
	}
	if err := w.SetBlockEntity(key.x, key.y, key.z, entity); err != nil {
		slog.Error("写回宝库状态失败", "x", key.x, "y", key.y, "z", key.z, "error", err)
	}
}

// flushVault 读取当前运行时状态并写入方块实体（调用方不得持有 s.vaultMu）。
func (s *Server) flushVault(key trialChamberBlockKey) {
	s.vaultMu.Lock()
	defer s.vaultMu.Unlock()
	s.persistVault(key, s.vaults[key])
}

var (
	vaultStateRangeOnce  sync.Once
	vaultStateRangeStart uint16
	vaultStateRangeEnd   uint16
	vaultStateRangeOK    bool
)

func vaultStateRange() (uint16, uint16, bool) {
	vaultStateRangeOnce.Do(func() {
		base, ok := registry.BlockStateIDs[vaultBlockName]
		if !ok {
			return
		}
		r, ok := registry.BlockStateRangeOf(base)
		if !ok || r.Name != vaultBlockName || r.End-r.Start != 31 {
			return
		}
		vaultStateRangeStart = r.Start
		vaultStateRangeEnd = r.End
		vaultStateRangeOK = true
	})
	return vaultStateRangeStart, vaultStateRangeEnd, vaultStateRangeOK
}

// vaultStateWith 返回保留 facing 并设置 ominous/vault_state 的方块状态。
// reports/blocks.json：facing(4) × ominous(2) × vault_state(4)。
func vaultStateWith(state uint16, ominous bool, phase int) (uint16, bool) {
	if phase < 0 || phase > 3 {
		return 0, false
	}
	start, end, ok := vaultStateRange()
	if !ok || state < start || state > end {
		return 0, false
	}
	offset := int(state - start)
	facing := offset / 8
	next := start + uint16(facing*8+phase)
	if !ominous {
		next += 4
	}
	return next, true
}

// vaultStateOf 返回 (ominous, phase)。
func vaultStateOf(state uint16) (bool, int, bool) {
	start, end, ok := vaultStateRange()
	if !ok || state < start || state > end {
		return false, 0, false
	}
	offset := int(state-start) % 8
	return offset < 4, offset % 4, true
}

// setVaultBlockState 写回宝库方块状态（客户端开启动画）。
func (s *Server) setVaultBlockState(dim world.Dimension, pos [3]int, ominous bool, phase int) {
	if s == nil {
		return
	}
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(pos[0], pos[2]) {
		return
	}
	next, ok := vaultStateWith(w.BlockAtNoLoad(pos[0], pos[1], pos[2]), ominous, phase)
	if !ok || !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
}

// tryUseVault 处理右键宝库：校验并消耗钥匙、开始解锁。不是宝库时返回
// false；是宝库时总是返回 true。调用方必须位于会话读循环（会访问物品栏）。
func (s *Server) tryUseVault(player *session, w *world.World, dim world.Dimension, x, y, z int, current uint16) bool {
	if _, _, isVault := vaultStateOf(current); !isVault {
		name, ok := s.blockNameOf(current)
		if !ok || name != vaultBlockName {
			return false
		}
	}
	if s == nil || player == nil || w == nil || !w.ChunkLoaded(x, z) ||
		player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return true
	}
	s.ensureVaultRuntime(w, dim, x, y, z)
	slot := player.selectedHotbarSlot()
	held := player.inventory.Get(slot)
	ids := r1708VaultIDs()
	trialKey := !held.IsEmpty() && ids.hasTrialKey && held.ItemID == ids.trialKeyID
	ominousKey := !held.IsEmpty() && ids.hasOminousKey && held.ItemID == ids.ominousKeyID
	expectedKeyID := held.ItemID
	isCreative := player.gameModeID() == uint8(config.GameModeCreative)
	key := trialChamberBlockKey{dim: dim, x: x, y: y, z: z}
	var updatedSlot item.Stack
	consumed := false
	s.vaultMu.Lock()
	runtime := s.vaults[key]
	if runtime != nil {
		if _, rewarded := runtime.Rewarded[player.uuid]; rewarded {
			s.vaultMu.Unlock()
			return true // 已领取：不消耗钥匙，也不重新开启
		}
		if len(runtime.Rewarded) >= maxVaultRewardedPlayers {
			s.vaultMu.Unlock()
			return true // 已达到单宝库玩家记录上限：不消耗钥匙
		}
		if runtime.UnlockTicks > 0 {
			s.vaultMu.Unlock()
			return true // 其他玩家正在开启：不消耗钥匙
		}
	}
	if !trialKey && !ominousKey {
		s.vaultMu.Unlock()
		return false
	}
	if !isCreative {
		var ok bool
		updatedSlot, ok = player.inventory.ConsumeMatching(slot, expectedKeyID, 1)
		if !ok {
			s.vaultMu.Unlock()
			return true // 并发换槽或钥匙已被消耗：不解锁宝库
		}
		consumed = true
	}
	if runtime == nil {
		runtime = &vaultRuntime{Rewarded: make(map[[16]byte]struct{})}
		if s.vaults == nil {
			s.vaults = make(map[trialChamberBlockKey]*vaultRuntime)
		}
		s.vaults[key] = runtime
	}
	runtime.PlayerUUID = player.uuid
	runtime.Ominous = ominousKey
	runtime.UnlockTicks = vaultUnlockTicks
	// 新解锁优先于残留的 ejecting 动画；方块状态在锁外写回。
	runtime.EjectTicks = 0
	runtime.NeedsStateSync = false
	s.vaultMu.Unlock()
	if consumed {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updatedSlot.AppendSlot(nil)))
	}
	s.setVaultBlockState(dim, [3]int{x, y, z}, ominousKey, 2) // unlocking
	s.flushVault(key)
	return true
}

// vaultEject 是一台宝库到期后待生成的战利品；锁内只排队，生成在锁外。
type vaultEject struct {
	key     trialChamberBlockKey
	ominous bool
}

// vaultStateChange 是一次待应用的方块状态更新：锁内只排队，广播在解锁后
// 执行，避免在持有 vaultMu 时做网络与区块工作。
type vaultStateChange struct {
	key     trialChamberBlockKey
	ominous bool
	phase   int
}

// tickVaults 推进宝库解锁倒计时与 ejecting 相位：解锁到期后弹出战利品，
// ejecting 保留 20 tick 后回到 inactive（原版 VaultState.EJECTING 每 20 tick
// 结算一次，结算完再按附近玩家回到 active/inactive）。
func (s *Server) tickVaults() {
	var ejectsBuf [8]vaultEject
	var stateChangesBuf [8]vaultStateChange
	ejects := ejectsBuf[:0]
	stateChanges := stateChangesBuf[:0]
	s.vaultMu.Lock()
	if len(s.vaults) == 0 {
		s.vaultMu.Unlock()
		return
	}
	var (
		lastDim    world.Dimension
		lastWorld  *world.World
		hasLastDim bool
	)
	for key, runtime := range s.vaults {
		var w *world.World
		if hasLastDim && key.dim == lastDim {
			w = lastWorld
		} else {
			w = s.worldFor(key.dim)
			lastDim = key.dim
			lastWorld = w
			hasLastDim = true
		}
		if w == nil || !w.ChunkLoaded(key.x, key.z) {
			// 区块已卸载：丢弃内存状态，重载后由方块实体恢复。
			delete(s.vaults, key)
			continue
		}
		if runtime.NeedsStateSync {
			// 恢复后第一次 tick：把方块状态对齐到运行时相位；不稳定态
			// （ejecting 未持久化）直接回到 inactive，避免永久卡在动画。
			runtime.NeedsStateSync = false
			phase, ominous := 0, false
			if runtime.UnlockTicks > 0 {
				phase, ominous = 2, runtime.Ominous
			} else if runtime.EjectTicks > 0 {
				phase, ominous = 3, runtime.Ominous
			} else {
				// 没有进行中的解锁/弹出：不祥标记只对本次开启有意义，
				// 恢复后清除，避免残留的 ominous 方块状态反复出现。
				runtime.Ominous = false
			}
			stateChanges = append(stateChanges, vaultStateChange{key: key, ominous: ominous, phase: phase})
			s.persistVault(key, runtime)
		}
		if runtime.UnlockTicks > 0 {
			runtime.UnlockTicks--
			if runtime.UnlockTicks > 0 {
				s.persistVault(key, runtime)
				continue
			}
			ominous := runtime.Ominous
			runtime.Ominous = false
			runtime.UnlockTicks = 0
			runtime.EjectTicks = vaultEjectTicks
			if runtime.Rewarded == nil {
				runtime.Rewarded = make(map[[16]byte]struct{})
			}
			if len(runtime.Rewarded) < maxVaultRewardedPlayers {
				runtime.Rewarded[runtime.PlayerUUID] = struct{}{}
			}
			stateChanges = append(stateChanges, vaultStateChange{key: key, ominous: ominous, phase: 3}) // ejecting
			s.persistVault(key, runtime)
			ejects = append(ejects, vaultEject{key: key, ominous: ominous})
			continue
		}
		if runtime.EjectTicks > 0 {
			runtime.EjectTicks--
			if runtime.EjectTicks == 0 {
				stateChanges = append(stateChanges, vaultStateChange{key: key, phase: 0}) // inactive
				s.persistVault(key, runtime)
			}
			continue
		}
	}
	s.vaultMu.Unlock()
	for _, change := range stateChanges {
		s.setVaultBlockState(change.key.dim, [3]int{change.key.x, change.key.y, change.key.z},
			change.ominous, change.phase)
	}
	for _, eject := range ejects {
		key := eject.key
		if eject.ominous {
			// 不祥宝库：通过不祥物品生成器延迟弹出沉重核心。
			ids := r1708VaultIDs()
			var loot item.Stack
			if ids.hasOminousLoot {
				loot = item.Stack{ItemID: ids.ominousLootID, Count: 1}
			} else {
				loot = trialChamberItem(vaultOminousLootName, 1)
			}
			s.spawnOminousItemSpawner(key.dim, loot,
				float64(key.x)+0.5, float64(key.y)+1.2, float64(key.z)+0.5, 0)
			continue
		}
		stack, ok := s.rollVaultLoot()
		if !ok {
			continue
		}
		s.spawnItem(key.dim, stack, float64(key.x)+0.5, float64(key.y)+1.0, float64(key.z)+0.5,
			0, 0.2, 0, itemPickupDelayMining)
	}
}

// rollVaultLoot 从普通宝库战利品池抽取一份掉落物。
func (s *Server) rollVaultLoot() (item.Stack, bool) {
	if len(vaultNormalLoot) == 0 {
		return item.Empty(), false
	}
	idx := s.nextInt(len(vaultNormalLoot))
	if idx < 0 || idx >= len(vaultNormalLoot) {
		idx = 0
	}
	entry := vaultNormalLoot[idx]
	count := entry.min
	if entry.max > entry.min {
		count += int32(s.nextInt(int(entry.max - entry.min + 1)))
	}
	ids := r1708VaultIDs()
	if idx < len(ids.normalLootIDs) && ids.hasNormalLootID[idx] && count > 0 {
		return item.Stack{ItemID: ids.normalLootIDs[idx], Count: count}, true
	}
	stack := trialChamberItem(entry.name, count)
	return stack, !stack.IsEmpty()
}

// removeVault 清除被破坏方块对应的宝库运行时状态与方块实体持久化字段。
func (s *Server) removeVault(dim world.Dimension, x, y, z int) {
	if s == nil {
		return
	}
	s.vaultMu.Lock()
	delete(s.vaults, trialChamberBlockKey{dim: dim, x: x, y: y, z: z})
	s.vaultMu.Unlock()
	if w := s.worldFor(dim); w != nil && w.ChunkLoaded(x, z) {
		if err := w.RemoveBlockEntity(x, y, z); err != nil {
			slog.Error("清除宝库方块实体失败", "x", x, "y", y, "z", z, "error", err)
		}
	}
}
