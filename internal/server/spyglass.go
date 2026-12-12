//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 望远镜（原版 SpyglassItem）：右键进入“正在使用”状态，松开使用键结束，
// 不消耗物品、也没有耐久损耗。
//
// 原版的镜头放大是客户端本地效果；其他客户端看到的“正在使用物品”来自
// LivingEntity 的 living flags 实体元数据（索引 8，bit0 = 主手使用中、
// bit1 = 副手使用中）。gmcs 没有单独的 scoping 协议字段，因此这里：
//   - 在服务端会话里记录 scoping 状态（交互与测试可观察）；
//   - 向自己与附近玩家广播 living flags 的使用中位（近似原版同步）；
//   - 在开始/结束时播放 item.spyglass.use / item.spyglass.stop_using。
//
// 同一组 living flags 位也由拉弓/弩蓄力/三叉戟蓄力（见 use_item.go 与
// combat_items.go）复用：这些状态都调用 syncLivingFlags 按“当前所有使用中
// 状态”重新计算标志位，因此主手拉弓 + 副手望远镜这类组合不会互相覆盖。
//
// 近似与未验证项：原版是否还发送其它动作/姿态包未能确认（没有可对照的
// 服务端源码），这里只做 living flags 的近似同步；进食也会置该标志位，
// gmcs 尚未为进食广播 living flags。
const (
	// spyglassItemName 是望远镜物品名。
	spyglassItemName = "minecraft:spyglass"
	// entityMetadataLivingFlagsIndex 是 LivingEntity.DATA_LIVING_ENTITY_FLAGS
	// 的实体元数据索引（Entity 的 0–7 之后为 LivingEntity 的第 8 项）。
	entityMetadataLivingFlagsIndex uint8 = 8
	// livingFlagUsingItemMainHand / livingFlagUsingItemOffhand 是 living flags
	// 的使用中位（原版 LivingEntity.USING_ITEM_FLAG / OFFHAND_USING_ITEM_FLAG）。
	livingFlagUsingItemMainHand byte = 0x01
	livingFlagUsingItemOffhand  byte = 0x02
	// spyglassUseSound / spyglassStopSound 是原版开始/结束使用望远镜的音效。
	spyglassUseSound  = "minecraft:item.spyglass.use"
	spyglassStopSound = "minecraft:item.spyglass.stop_using"
)

// useSpyglass 开始（或保持）使用望远镜。重复的 Use Item 包不会重复广播。
func (s *Server) useSpyglass(player *session, slot int, stack item.Stack) {
	player.useMu.Lock()
	already := player.scoping && player.scopingSlot == slot && player.scopingItemID == stack.ItemID
	if !already {
		player.scoping = true
		player.scopingSlot = slot
		player.scopingItemID = stack.ItemID
	}
	player.useMu.Unlock()
	if already {
		return
	}
	s.syncLivingFlags(player)
	s.playPlayerSound(player, spyglassUseSound)
}

// stopSpyglass 结束使用望远镜（松开使用键/切换物品/换手/死亡）。
// 返回原本是否正在使用。
func (s *Server) stopSpyglass(player *session) bool {
	player.useMu.Lock()
	active := player.scoping
	player.scoping = false
	player.scopingItemID = 0
	player.useMu.Unlock()
	if !active {
		return false
	}
	s.syncLivingFlags(player)
	s.playPlayerSound(player, spyglassStopSound)
	return true
}

// isScoping 返回是否正在使用望远镜（并发安全）。
func (s *session) isScoping() bool {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.scoping
}

// scopingState 返回进行中的望远镜使用状态：槽位、物品 ID 与是否进行中。
func (s *session) scopingState() (slot int, itemID int32, active bool) {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.scopingSlot, s.scopingItemID, s.scoping
}

// livingFlagForSlot 把使用中的手映射为 living flags 的使用中位。
func livingFlagForSlot(slot int) byte {
	if slot == item.SlotOffhand {
		return livingFlagUsingItemOffhand
	}
	return livingFlagUsingItemMainHand
}

// broadcastLivingFlags 把 living flags 元数据同步给玩家自己与附近玩家
// （自己也需要更新，否则本地客户端不会按服务端状态收回/恢复物品动作）。
func (s *Server) broadcastLivingFlags(player *session, flags byte) {
	packet := protocol.EncodeEntityMetadataByte(player.entityID, entityMetadataLivingFlagsIndex, flags)
	player.tryWrite(packet)
	x, _, z, _, _ := player.playerPosition()
	s.writeToNearbyPlayers(packet, player.dimensionID(), x, z, player)
}

// livingFlags 返回玩家当前所有“使用物品”状态对应的 living flags：
// 望远镜 scoping、拉弓、弩蓄力与三叉戟蓄力都置对应手的 USING_ITEM 位。
// 字段读取约定：scoping 受 useMu 保护（scopingState），其余三项只由读循环
// 与测试在会话 goroutine 中访问，与 cancelUseItem 同一约定。
func (s *session) livingFlags() byte {
	flags := byte(0)
	if slot, _, active := s.scopingState(); active {
		flags |= livingFlagForSlot(slot)
	}
	if s.bowCharging {
		flags |= livingFlagForSlot(s.bowSlot)
	}
	if s.crossbowCharging {
		flags |= livingFlagForSlot(s.crossbowSlot)
	}
	if s.tridentCharging {
		flags |= livingFlagForSlot(s.tridentSlot)
	}
	return flags
}

// syncLivingFlags 按当前使用中状态重新同步 living flags（自己 + 附近玩家）；
// 值未变化时不再发包（使用状态会在开火/切换物品/取消等多个路径上清除）。
func (s *Server) syncLivingFlags(player *session) {
	flags := player.livingFlags()
	if player.livingFlagsSent.Swap(uint32(flags)+1) == uint32(flags)+1 {
		return
	}
	s.broadcastLivingFlags(player, flags)
}

// playPlayerSound 在玩家位置播放一次性音效（原版 SoundSource.PLAYERS）。
// 不发给玩家自己：使用中的音效由本地客户端播放，重复下发会叠音。
func (s *Server) playPlayerSound(player *session, sound string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", sound)
	if !ok {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, x, y, z, 1, 1, 0)
	s.writeToNearbyPlayers(packet, player.dimensionID(), x, z, player)
}
