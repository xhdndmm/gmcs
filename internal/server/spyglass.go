//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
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
// 服务端源码），这里只做 living flags 的近似同步；进食/饮用与盾牌格挡在
// use_item.go 中同样置该标志位，参见 entity_metadata.go 的索引/位常量。
const (
	// spyglassItemName 是望远镜物品名。
	spyglassItemName = "minecraft:spyglass"
	// spyglassUseSound / spyglassStopSound 是原版开始/结束使用望远镜的音效。
	spyglassUseSound  = "minecraft:item.spyglass.use"
	spyglassStopSound = "minecraft:item.spyglass.stop_using"
)

type spyglassSoundTable struct {
	useID  int32
	useOK  bool
	stopID int32
	stopOK bool
}

var spyglassSounds = sync.OnceValue(func() spyglassSoundTable {
	var t spyglassSoundTable
	if id, ok := registry.StaticEntryID("minecraft:sound_event", spyglassUseSound); ok {
		t.useID = id
		t.useOK = true
	}
	if id, ok := registry.StaticEntryID("minecraft:sound_event", spyglassStopSound); ok {
		t.stopID = id
		t.stopOK = true
	}
	return t
})

// useSpyglass 开始（或保持）使用望远镜。重复的 Use Item 包不会重复广播。
func (s *Server) useSpyglass(player *session, slot int, stack item.Stack) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) || stack.IsEmpty() {
		return
	}
	if slot < 0 || slot >= item.InventorySlots {
		return
	}
	player.useMu.Lock()
	already := player.scoping && player.scopingSlot == slot && player.scopingItemID == stack.ItemID
	var flags byte
	if !already {
		player.scoping = true
		player.scopingSlot = slot
		player.scopingItemID = stack.ItemID
		flags = player.r1908LivingFlagsLocked()
	}
	player.useMu.Unlock()
	if already {
		return
	}
	s.r1908SyncLivingFlagsValue(player, flags)
	if st := spyglassSounds(); st.useOK {
		s.playPlayerSoundID(player, st.useID)
	}
}

// stopSpyglass 结束使用望远镜（松开使用键/切换物品/换手/死亡）。
// 返回原本是否正在使用。
func (s *Server) stopSpyglass(player *session) bool {
	if s == nil || player == nil {
		return false
	}
	player.useMu.Lock()
	active := player.scoping
	player.scoping = false
	player.scopingItemID = 0
	var flags byte
	if active {
		flags = player.r1908LivingFlagsLocked()
	}
	player.useMu.Unlock()
	if !active {
		return false
	}
	s.r1908SyncLivingFlagsValue(player, flags)
	if st := spyglassSounds(); st.stopOK {
		s.playPlayerSoundID(player, st.stopID)
	}
	return true
}

// isScoping 返回是否正在使用望远镜（并发安全）。
func (s *session) isScoping() bool {
	if s == nil {
		return false
	}
	s.useMu.Lock()
	active := s.scoping
	s.useMu.Unlock()
	return active
}

// scopingState 返回进行中的望远镜使用状态：槽位、物品 ID 与是否进行中。
func (s *session) scopingState() (slot int, itemID int32, active bool) {
	if s == nil {
		return 0, 0, false
	}
	s.useMu.Lock()
	slot, itemID, active = s.scopingSlot, s.scopingItemID, s.scoping
	s.useMu.Unlock()
	return slot, itemID, active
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

func (s *session) r1908LivingFlagsLocked() byte {
	if s == nil {
		return 0
	}
	flags := byte(0)
	if s.scoping {
		flags |= livingFlagForSlot(s.scopingSlot)
	}
	if s.eating {
		flags |= livingFlagForSlot(s.eatingSlot)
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
	if s.spearCharging {
		flags |= livingFlagForSlot(s.spearSlot)
	}
	if s.blocking.Load() {
		flags |= livingFlagForSlot(int(s.blockSlot.Load()))
	}
	return flags
}

// livingFlags 返回玩家当前所有“使用物品”状态对应的 living flags：
// 望远镜 scoping、进食/饮用、拉弓、弩蓄力、三叉戟蓄力与盾牌格挡都置
// 对应手的 USING_ITEM 位。
// 字段读取约定：scoping/eating 受 useMu 保护，blocking 为原子字段；
// 其余三项只由读循环与测试在会话 goroutine 中访问，与 cancelUseItem
// 同一约定。
func (s *session) livingFlags() byte {
	if s == nil {
		return 0
	}
	s.useMu.Lock()
	flags := s.r1908LivingFlagsLocked()
	s.useMu.Unlock()
	return flags
}

func (s *Server) r1908SyncLivingFlagsValue(player *session, flags byte) {
	if player.livingFlagsSent.Swap(uint32(flags)+1) == uint32(flags)+1 {
		return
	}
	s.broadcastLivingFlags(player, flags)
}

// syncLivingFlags 按当前使用中状态重新同步 living flags（自己 + 附近玩家）；
// 值未变化时不再发包（使用状态会在开火/切换物品/取消等多个路径上清除）。
func (s *Server) syncLivingFlags(player *session) {
	s.r1908SyncLivingFlagsValue(player, player.livingFlags())
}

// playPlayerSoundID 在玩家位置播放一次性音效（原版 SoundSource.PLAYERS）。
// 不发给玩家自己：使用中的音效由本地客户端播放，重复下发会叠音。
func (s *Server) playPlayerSoundID(player *session, soundID int32) {
	x, y, z, _, _ := player.playerPosition()
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, x, y, z, 1, 1, 0)
	s.writeToNearbyPlayers(packet, player.dimensionID(), x, z, player)
}

// playPlayerSound 在玩家位置播放一次性音效（原版 SoundSource.PLAYERS）。
// 不发给玩家自己：使用中的音效由本地客户端播放，重复下发会叠音。
func (s *Server) playPlayerSound(player *session, sound string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", sound)
	if !ok {
		return
	}
	s.playPlayerSoundID(player, soundID)
}
