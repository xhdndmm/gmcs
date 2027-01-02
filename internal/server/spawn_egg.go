//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 刷怪蛋（*_spawn_egg）：玩家右键方块与发射器共用同一套“物品名 → 生物
// 种类”解析。1.21 起每个已注册生物都有 <entity_id>_spawn_egg 物品，所以解析
// 直接由 mobKinds 的注册表条目名反查，覆盖全部已实现生物（zombie_villager、
// trader_llama、tropical_fish 等特殊名也自动包含），不再维护硬编码清单。

// spawnEggItemSuffix 是生成蛋物品名的后缀。
const (
	spawnEggItemSuffix = "_spawn_egg"
	spawnEggMaxMobs    = 512
)

// spawnEggMobKinds 是生成蛋物品名 → 生物种类的反查表。
var spawnEggMobKinds = buildSpawnEggMobKinds()

type r1908SpawnEggMeta struct {
	kind      mobKind
	itemID    int32
	hasItemID bool
}

var r1908SpawnEggMetaTable = sync.OnceValue(func() map[string]r1908SpawnEggMeta {
	table := make(map[string]r1908SpawnEggMeta, len(spawnEggMobKinds))
	for eggName, kind := range spawnEggMobKinds {
		entry := r1908SpawnEggMeta{kind: kind}
		if id, err := registry.ItemID(eggName); err == nil {
			entry.itemID = id
			entry.hasItemID = true
		}
		table[eggName] = entry
	}
	return table
})

// buildSpawnEggMobKinds 由 mobKinds 的注册表条目名构建生成蛋反查表。
func buildSpawnEggMobKinds() map[string]mobKind {
	kinds := make(map[string]mobKind, int(mobKindCount))
	for kind := mobKind(0); kind < mobKindCount; kind++ {
		name := mobKinds[kind].name
		if name == "" {
			continue
		}
		kinds["minecraft:"+strings.TrimPrefix(name, "minecraft:")+spawnEggItemSuffix] = kind
	}
	return kinds
}

// spawnEggMobKind 把 *_spawn_egg 物品名解析为生物种类。不是生成蛋，或该生物
// 在 mobKinds 中没有实现（例如末影龙只有物品、没有对应生物）时返回 false。
func spawnEggMobKind(itemName string) (mobKind, bool) {
	if !strings.HasSuffix(itemName, spawnEggItemSuffix) {
		return 0, false
	}
	kind, ok := spawnEggMobKinds[itemName]
	return kind, ok
}

// tryUseSpawnEgg 处理玩家手持刷怪蛋右键方块（原版 SpawnEggItem.useOn）。
//
// 生成位置按原版 BlockPos 规则：被点击方块的碰撞形状为空（空气、草、花等）
// 时就在该方块内生成，否则生成在点击面相邻格；生物脚部落在该格底面中心。
// 目标格没有碰撞形状才生成，避免把生物塞进实体方块。（原版不做该碰撞校验，
// 生物会卡在方块里；这里按“确保有空间”的要求拒绝生成。）
//
// 和平难度下不生成官方 Monster 类别生物：原版这些生物在和平难度无法存在
// （Mob.checkDespawn 立即移除），因此既不生成也不消耗刷怪蛋；被动/中立生物
// （鸡、狼、鹦鹉、牛、羊等）照常生成。
//
// 生成成功后消耗 1 个刷怪蛋并同步槽位；创造模式不消耗（与其它放置路径一致）。
// 成功返回 true，调用方不再继续方块放置流程。
func (s *Server) tryUseSpawnEgg(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16, name string) bool {
	if s == nil || player == nil || w == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return false
	}
	if !strings.HasSuffix(name, spawnEggItemSuffix) {
		return false
	}
	meta, ok := r1908SpawnEggMetaTable()[name]
	if !ok {
		return false
	}
	kind := meta.kind
	if s.peaceful() && mobVanillaCategoryOf(kind) == vanillaMobMonster {
		return false
	}
	x, y, z := use.X, use.Y, use.Z
	if registry.BlockStateCollides(current) {
		if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
			return false
		}
		offset := blockFaceOffsets[use.Direction]
		x, y, z = use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
	}
	if _, ok := world.SectionIndex(y); !ok {
		return false
	}
	sx, sy, sz := float64(x)+0.5, float64(y), float64(z)+0.5
	if !finitePosition(sx, sy, sz) || !s.insideBorder(sx, sz) {
		return false
	}
	if registry.BlockStateCollides(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	s.entityMu.Lock()
	atCap := len(s.mobs) >= spawnEggMaxMobs
	s.entityMu.Unlock()
	if atCap {
		return false
	}
	creative := player.gameModeID() == uint8(config.GameModeCreative)
	slot := player.selectedHotbarSlot()
	var eggItemID int32
	if !creative {
		if !meta.hasItemID {
			return false
		}
		eggItemID = meta.itemID
		held := player.inventory.Get(slot)
		if held.IsEmpty() || held.ItemID != eggItemID || held.Count <= 0 {
			return false
		}
	}
	if s.addMob(dim, kind, sx, sy, sz) == nil {
		return false
	}
	if !creative {
		if after, ok := player.inventory.ConsumeMatching(slot, eggItemID, 1); ok {
			var slotBuf [64]byte
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), after.AppendSlot(slotBuf[:0])))
		}
	}
	return true
}
