//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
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
// 该状态只存在于内存（不写区块方块实体、不写 entities.json）：服务器重启
// 或区块卸载后宝库回到未开启状态。方块状态属性（vault_state/ominous）不随
// 运行时状态同步，客户端看到的仍是未开启外观；这是已知的视觉近似。
const (
	// vaultBlockName 是宝库方块名。
	vaultBlockName = "minecraft:vault"
	// vaultUnlockTicks 是解锁到弹出战利品的延迟（2 秒）。
	vaultUnlockTicks = 40
	// vaultTrialKeyName / vaultOminousKeyName 是两种试炼钥匙的物品名。
	vaultTrialKeyName    = "minecraft:trial_key"
	vaultOminousKeyName  = "minecraft:ominous_trial_key"
	vaultOminousLootName = "minecraft:heavy_core"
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
}

// vaultStateWith 返回保留 facing 并设置 ominous/vault_state 的方块状态。
// reports/blocks.json：facing(4) × ominous(2) × vault_state(4)。
func vaultStateWith(state uint16, ominous bool, phase int) (uint16, bool) {
	if phase < 0 || phase > 3 {
		return 0, false
	}
	base, ok := registry.BlockStateIDs[vaultBlockName]
	if !ok {
		return 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != vaultBlockName || r.End-r.Start != 31 || state < r.Start || state > r.End {
		return 0, false
	}
	offset := int(state - r.Start)
	facing := offset / 8
	next := r.Start + uint16(facing*8+phase)
	if !ominous {
		next += 4
	}
	return next, true
}

// vaultStateOf 返回 (ominous, phase)。
func vaultStateOf(state uint16) (bool, int, bool) {
	base, ok := registry.BlockStateIDs[vaultBlockName]
	if !ok {
		return false, 0, false
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != vaultBlockName || r.End-r.Start != 31 || state < r.Start || state > r.End {
		return false, 0, false
	}
	offset := int(state-r.Start) % 8
	return offset < 4, offset % 4, true
}

// setVaultBlockState 写回宝库方块状态（客户端开启动画）。
func (s *Server) setVaultBlockState(dim world.Dimension, pos [3]int, ominous bool, phase int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	next, ok := vaultStateWith(w.BlockAtNoLoad(pos[0], pos[1], pos[2]), ominous, phase)
	if !ok || !w.SetBlock(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
}

// tryUseVault 处理右键宝库：校验并消耗钥匙、开始解锁。不是宝库时返回
// false；是宝库时总是返回 true。调用方必须位于会话读循环（会访问物品栏）。
func (s *Server) tryUseVault(player *session, w *world.World, dim world.Dimension, x, y, z int, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok || name != vaultBlockName {
		return false
	}
	if w == nil {
		return true
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	heldName := ""
	if !held.IsEmpty() {
		heldName, _ = registry.ItemName(held.ItemID)
	}
	trialKey := heldName == vaultTrialKeyName
	ominousKey := heldName == vaultOminousKeyName
	key := trialChamberBlockKey{dim: dim, x: x, y: y, z: z}
	s.vaultMu.Lock()
	runtime := s.vaults[key]
	if runtime != nil {
		if _, rewarded := runtime.Rewarded[player.uuid]; rewarded {
			s.vaultMu.Unlock()
			return true // 已领取：不消耗钥匙，也不重新开启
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
	s.vaultMu.Unlock()
	s.setVaultBlockState(dim, [3]int{x, y, z}, ominousKey, 2) // unlocking
	// 钥匙消耗与网络同步在锁外完成（consumeHeldItem 会写会话）。
	s.consumeHeldItem(player)
	return true
}

// tickVaults 推进宝库解锁倒计时，到期后弹出战利品。
func (s *Server) tickVaults() {
	type vaultEject struct {
		key     trialChamberBlockKey
		ominous bool
	}
	var ejects []vaultEject
	s.vaultMu.Lock()
	for key, runtime := range s.vaults {
		if runtime.UnlockTicks <= 0 {
			continue
		}
		runtime.UnlockTicks--
		if runtime.UnlockTicks > 0 {
			continue
		}
		ominous := runtime.Ominous
		runtime.Ominous = false
		runtime.UnlockTicks = 0
		if runtime.Rewarded == nil {
			runtime.Rewarded = make(map[[16]byte]struct{})
		}
		runtime.Rewarded[runtime.PlayerUUID] = struct{}{}
		s.setVaultBlockState(key.dim, [3]int{key.x, key.y, key.z}, ominous, 3) // ejecting
		ejects = append(ejects, vaultEject{key: key, ominous: ominous})
	}
	s.vaultMu.Unlock()
	for _, eject := range ejects {
		key := eject.key
		if eject.ominous {
			// 不祥宝库：通过不祥物品生成器延迟弹出沉重核心。
			s.spawnOminousItemSpawner(key.dim, trialChamberItem(vaultOminousLootName, 1),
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
	entry := vaultNormalLoot[s.nextInt(len(vaultNormalLoot))]
	count := entry.min
	if entry.max > entry.min {
		count += int32(s.nextInt(int(entry.max - entry.min + 1)))
	}
	stack := trialChamberItem(entry.name, count)
	return stack, !stack.IsEmpty()
}

// removeVault 清除被破坏方块对应的宝库运行时状态。
func (s *Server) removeVault(dim world.Dimension, x, y, z int) {
	s.vaultMu.Lock()
	delete(s.vaults, trialChamberBlockKey{dim: dim, x: x, y: y, z: z})
	s.vaultMu.Unlock()
}
