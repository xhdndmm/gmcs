//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"log/slog"
	"math"
	"strings"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 方块交互：破坏与放置。服务端校验距离（原版 4.5/5.0 格 + 1.0 容差）与方块后
// 修改世界，并把 Block Update 广播给附近玩家；体素修改会随区块保存
// （Flush/卸载）持久化。
//
// 破坏走挖掘系统（硬度/工具速度/正确工具判定/进度动画，见 mining.go）；
// 掉落物按 1.21.11 方块战利品表语义生成（精准采集/时运/剪刀/概率表，见
// block_drops.go）；放置只支持不携带数据组件的方块物品；冒险与旁观模式
// 不支持交互。

const (
	// playerEyeHeight 是站立姿态的眼睛相对脚部高度。
	playerEyeHeight = 1.62
)

// spawnProtected 报告玩家是否处于出生点保护范围。OP（等级 >= 2）不受限制；
// 保护只作用于主世界出生点，半径由配置决定。
func (s *Server) spawnProtected(player *session, x, z int) bool {
	radius := s.config.SpawnProtectionRadius
	if radius <= 0 || player == nil || player.dimensionID() != world.DimensionOverworld {
		return false
	}
	if s.opLevel(player.name) >= 2 {
		return false
	}
	sx, _, sz := s.spawnPositionFor(world.DimensionOverworld)
	return math.Abs(float64(x)-sx) <= float64(radius) && math.Abs(float64(z)-sz) <= float64(radius)
}

// isInSpawnProtection 报告指定维度坐标是否位于出生点保护范围内。
func (s *Server) isInSpawnProtection(dim world.Dimension, x, z int) bool {
	radius := s.config.SpawnProtectionRadius
	if radius <= 0 || dim != world.DimensionOverworld {
		return false
	}
	sx, _, sz := s.spawnPositionFor(world.DimensionOverworld)
	return math.Abs(float64(x)-sx) <= float64(radius) && math.Abs(float64(z)-sz) <= float64(radius)
}

// handlePlayerAction 处理 Player Action（block_dig）包：破坏方块、丢弃物品、
// 与副手交换与释放使用键。状态编号与原版一致（1.21.11 枚举序号，包按序号编解码）：
// 0 START_DESTROY_BLOCK、1 ABORT_DESTROY_BLOCK、2 STOP_DESTROY_BLOCK、
// 3 DROP_ALL_ITEMS、4 DROP_ITEM、5 RELEASE_USE_ITEM、6 SWAP_ITEM_WITH_OFFHAND。
func (s *Server) handlePlayerAction(player *session, action protocol.PlayerAction) {
	const (
		statusDropStack  = 3 // Ctrl+Q：丢弃整组（原版 DROP_ALL_ITEMS，1.21.11 枚举顺序）。
		statusDropItem   = 4 // Q：丢弃 1 个（原版 DROP_ITEM）。
		statusReleaseUse = 5 // 释放使用键：取消进食等使用中的动作。
	)
	switch action.Status {
	case statusStartDestroy, statusAbortDestroy, statusStopDestroy:
		// 在破坏处理与 BlockUpdate/纠正包入队之后再记录 ack，避免 Tick 线程
		// 抢在方块更新前先发 BlockChangedAck 引发客户端预测回滚竞态。
		defer player.markBlockChangedAck(action.Sequence)
		if player.isDead() {
			return
		}
		s.handleBlockBreakAction(player, action)
	case statusDropStack:
		s.dropItemFromPlayer(player, true)
	case statusDropItem:
		s.dropItemFromPlayer(player, false)
	case statusReleaseUse:
		s.releaseUseItem(player)
	case statusSwapOffhand:
		s.swapItemWithOffhand(player)
	}
}

// statusSwapOffhand 是 Player Action 的“与副手交换”状态（原版 F 键）。
const statusSwapOffhand = 6

// swapItemWithOffhand 交换主手选中槽与副手槽的物品（原版
// ServerGamePacketListenerImpl 的 SWAP_ITEM_WITH_OFFHAND 分支；旁观者不处理），
// 交换后同步两个槽位。
func (s *Server) swapItemWithOffhand(player *session) {
	if player.gameModeID() == uint8(config.GameModeSpectator) || player.isDead() {
		return
	}
	player.cancelUseItem()
	slot := player.selectedHotbarSlot()
	if slot < 0 || slot >= item.InventorySlots {
		return
	}
	var main, off item.Stack
	player.inventory.WithLock(func(slots *[item.InventorySlots]item.Stack) {
		main = slots[slot]
		off = slots[item.SlotOffhand]
		slots[slot] = off
		slots[item.SlotOffhand] = main
	})
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), off.AppendSlot(nil)))
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(item.SlotOffhand), main.AppendSlot(nil)))
}

// playerBreakHooks 运行破坏前的会话级钩子（活塞联动、容器内容物掉落、
// 破坏者打开的窗口关闭），返回 true 表示活塞联动已自行处理破坏。
// 仅由读循环调用（延迟破坏经 applyDeferredMiningEffects 在读循环补发）。
func (s *Server) playerBreakHooks(player *session, dim world.Dimension, w *world.World, x, y, z int, current uint16) bool {
	name, hasName := s.blockNameOf(current)
	// 试炼刷怪笼/宝库：方块被破坏时清除内存运行时状态（见 trial_spawner.go /
	// vault.go）。
	if hasName {
		switch name {
		case trialSpawnerBlockName:
			s.removeTrialSpawner(dim, x, y, z)
		case vaultBlockName:
			s.removeVault(dim, x, y, z)
		}
		// 告示牌：删除方块实体与运行时样式，避免文本残留在已破坏位置
		// （原版 Level.setBlock 随方块移除旧方块实体）。
		if registry.IsSignName(name) {
			s.removeSignBlockEntity(dim, w, [3]int{x, y, z})
		}
	}
	// 活塞基座/活塞头联动：破坏基座时头部消失；破坏头部时基座被移除
	// （原版 PistonHeadBlock 与 PistonBaseBlock 的行为）。
	if s.handlePistonBreak(dim, player, w, x, y, z, current) {
		return true
	}
	// 破坏营火/灵魂营火：内容物掉落到世界中（原版 CampfireBlock.onRemove →
	// dropAllItems；两种方块共用该逻辑）。
	if hasName && isCampfireBlockName(name) {
		s.destroyCampfire(dim, x, y, z)
	}
	// 破坏磁石：所有指向该位置的指南针清空目标（见 clearLodestoneTrackers）。
	if hasName && name == lodestoneBlockName {
		s.clearLodestoneTrackers(dim, x, y, z)
	}
	// 破坏容器方块：先关闭观察窗口，再把内容物掉落到世界中（与原版一致）。
	if def, _, ok := s.containerForState(current); ok {
		switch {
		case def.IsFurnace:
			s.destroyFurnace(dim, player, x, y, z, def)
		case def.IsHopper:
			s.destroyHopper(dim, player, x, y, z, def)
		case def.IsBrewing:
			s.destroyBrewing(dim, player, x, y, z, def)
		default:
			s.destroyContainer(dim, player, x, y, z, def)
		}
	}
	// 蜡烛蛋糕：破坏时只掉出蜡烛，蛋糕本体不返还（原版战利品表）。
	s.dropCandleCakeCandle(dim, w, x, y, z, current)
	// 破坏合成器：9 个输入槽与输出槽的内容掉落到世界并清除方块实体
	// （原版 BaseContainerBlockEntity.preRemoveSideEffects 的容器内容掉落）。
	if hasName && name == crafterBlockName {
		s.dropCrafterContents(dim, x, y, z)
	}
	// 破坏唱片机：掉出唱片并删除方块实体（原版 JukeboxBlock.onRemove 的
	// Containers.dropContents）。不清理方块实体时唱片会留在已破坏的位置。
	if hasName && name == jukeboxBlockName {
		s.dropJukeboxRecord(dim, w, x, y, z)
	}
	// 雕纹书架：掉出 6 个槽位的书并清理方块实体。
	if hasName && name == chiseledBookshelfName {
		s.dropChiseledBookshelfContents(dim, x, y, z)
	}
	// 架子：掉出 3 个槽位的内容并清理方块实体。
	if hasName && isShelfBlockName(name) {
		s.dropShelfContents(dim, x, y, z)
	}
	// 破坏铁砧：关闭破坏者正在使用的铁砧窗口（其他玩家的窗口在下次交互时
	// 通过 stillValid 校验关闭；破坏位置与窗口不符时不影响）。
	if isAnvilState(current) {
		if state := player.getAnvil(); state != nil {
			state.mu.Lock()
			anvilDim, anvilPos := state.dim, state.pos
			state.mu.Unlock()
			if anvilDim == dim && anvilPos == [3]int{x, y, z} {
				s.closeAnvil(player, false)
			}
		}
	}
	// 破坏砂轮机：关闭破坏者正在使用的砂轮机窗口（其他玩家的窗口在下次交互时
	// 通过 stillValid 校验关闭）。
	if state := player.getGrindstone(); state != nil {
		state.mu.Lock()
		grindstoneDim, grindstonePos := state.dim, state.pos
		state.mu.Unlock()
		if grindstoneDim == dim && grindstonePos == [3]int{x, y, z} {
			s.closeGrindstone(player, false)
		}
	}
	// 讲台：先关闭破坏者的阅读窗口（flush 会把书写回方块实体），再掉出书并
	// 删除方块实体。顺序反了会在 dropLecternBook 删除实体后又被 flushLectern
	// 重建一个空/带书的方块实体。
	if hasName && name == "minecraft:lectern" {
		if state := player.getLectern(); state != nil {
			state.mu.Lock()
			lecternDim, lecternPos := state.dim, state.pos
			state.mu.Unlock()
			if lecternDim == dim && lecternPos == [3]int{x, y, z} {
				s.closeLectern(player, false)
			}
		}
		s.dropLecternBook(dim, player, x, y, z)
	}
	// 破坏织布机/制图台：关闭破坏者正在使用的窗口。
	if state := player.getLoom(); state != nil {
		state.mu.Lock()
		loomDim, loomPos := state.dim, state.pos
		state.mu.Unlock()
		if loomDim == dim && loomPos == [3]int{x, y, z} {
			s.closeLoom(player, false)
		}
	}
	if state := player.getCartography(); state != nil {
		state.mu.Lock()
		cartographyDim, cartographyPos := state.dim, state.pos
		state.mu.Unlock()
		if cartographyDim == dim && cartographyPos == [3]int{x, y, z} {
			s.closeCartography(player, false)
		}
	}
	// 破坏附魔台：关闭破坏者正在使用的附魔台窗口（其他玩家的窗口在下次交互时
	// 通过 stillValid 校验关闭）。
	if isEnchantingTableState(current) {
		if state := player.getEnchanting(); state != nil {
			state.mu.Lock()
			enchantingDim, enchantingPos := state.dim, state.pos
			state.mu.Unlock()
			if enchantingDim == dim && enchantingPos == [3]int{x, y, z} {
				s.closeEnchanting(player, false)
			}
		}
	}
	return false
}

// blockFaceOffsets 是 Use Item On 的六个朝向对应的放置偏移（-Y、+Y、-Z、+Z、-X、+X）。
var blockFaceOffsets = [6][3]int{{0, -1, 0}, {0, 1, 0}, {0, 0, -1}, {0, 0, 1}, {-1, 0, 0}, {1, 0, 0}}

// itemBlockOverrides 是物品名 → 方块名的特例表（物品放置出的方块名不同）。
var itemBlockOverrides = map[string]string{
	"minecraft:redstone": "minecraft:redstone_wire",
}

// 唱片机（minecraft:jukebox）。
//
// 交互（原版 JukeboxBlock.useItemOn / useWithoutItem）：
//   - 空唱片机 + 手持音乐唱片：放入 1 张唱片，has_record=true，唱片保存在
//     方块实体里（随区块持久化），并向附近玩家发送世界事件 1010（data 是
//     minecraft:jukebox_song 注册表 ID，客户端据此播放对应的 sound_event）；
//   - 已有唱片：右键弹出唱片（无论手持什么物品，原版 useItemOn 直接返回
//     TRY_WITH_EMPTY_HAND），has_record=false，世界事件 1011 停止播放，
//     唱片作为掉落物弹出。
//
// 比较器：原版 JukeboxBlockEntity.getComparatorOutput 返回唱片对应
// jukebox_song 的 comparator_output（与播放进度无关），无唱片时为 0
// （见 jukeboxAnalogSignal）。

const (
	// jukeboxBlockName 是唱片机方块名。
	jukeboxBlockName = "minecraft:jukebox"
	// levelEventPlayJukeboxSong 与 levelEventStopJukeboxSong 是唱片机开始/停止
	// 播放的世界事件（原版 LevelEvent.SOUND_PLAY_JUKEBOX_SONG /
	// SOUND_STOP_JUKEBOX_SONG）；开始事件的 data 是 jukebox_song 注册表 ID。
	levelEventPlayJukeboxSong = 1010
	levelEventStopJukeboxSong = 1011
	// jukeboxDropPickupDelay 是弹出唱片的拾取延迟（原版
	// ItemEntity.setDefaultPickUpDelay）。
	jukeboxDropPickupDelay = 10
)

// jukeboxSongComparatorOutput 是 jukebox_song 注册名 → 比较器输出强度。
// 数据取自 1.21.11 官方数据包 data/minecraft/jukebox_song/*.json 的
// comparator_output 字段（即原版 JukeboxSong.comparatorOutput）：
// 13→1、cat→2、blocks→3、chirp→4、far→5、mall→6、mellohi→7、stal→8、
// lava_chicken/strad→9、tears/ward→10、11/creator_music_box→11、
// creator/wait→12、pigstep/precipice→13、otherside/relic→14、5→15。
var jukeboxSongComparatorOutput = map[string]int{
	"minecraft:11":                11,
	"minecraft:13":                1,
	"minecraft:5":                 15,
	"minecraft:blocks":            3,
	"minecraft:cat":               2,
	"minecraft:chirp":             4,
	"minecraft:creator":           12,
	"minecraft:creator_music_box": 11,
	"minecraft:far":               5,
	"minecraft:lava_chicken":      9,
	"minecraft:mall":              6,
	"minecraft:mellohi":           7,
	"minecraft:otherside":         14,
	"minecraft:pigstep":           13,
	"minecraft:precipice":         13,
	"minecraft:relic":             14,
	"minecraft:stal":              8,
	"minecraft:strad":             9,
	"minecraft:tears":             10,
	"minecraft:wait":              12,
	"minecraft:ward":              10,
}

// jukeboxSongName 返回音乐唱片物品对应的 jukebox_song 注册名。
// 1.21.11 的 21 张音乐唱片与 21 个 jukebox_song 一一对应，歌曲名是物品名
// 去掉 "minecraft:music_disc_" 前缀；非音乐唱片物品返回 false。
func jukeboxSongName(itemName string) (string, bool) {
	const prefix = "minecraft:music_disc_"
	if !strings.HasPrefix(itemName, prefix) {
		return "", false
	}
	return "minecraft:" + itemName[len(prefix):], true
}

var r2106JukeboxStates = sync.OnceValue(func() struct {
	empty  uint16
	record uint16
	valid  bool
} {
	defaultState, ok := registry.BlockStateIDs[jukeboxBlockName]
	if !ok {
		return struct {
			empty  uint16
			record uint16
			valid  bool
		}{}
	}
	stateRange, ok := registry.BlockStateRangeOf(defaultState)
	if !ok || stateRange.End-stateRange.Start != 1 {
		return struct {
			empty  uint16
			record uint16
			valid  bool
		}{}
	}
	recordState := stateRange.Start
	if defaultState == stateRange.Start {
		recordState = stateRange.End
	}
	return struct {
		empty  uint16
		record uint16
		valid  bool
	}{empty: defaultState, record: recordState, valid: true}
})

// jukeboxState 返回 has_record 取指定值的唱片机方块状态。
// 唱片机没有登记在 registry.BlockPropertyStates 中（生成器只收录需要按属性
// 查询的方块），因此按状态区间派生：唱片机只有 has_record 一个布尔属性、
// 共两个连续状态，默认状态（registry.BlockStateIDs）是 has_record=false。
func jukeboxState(hasRecord bool) (uint16, bool) {
	states := r2106JukeboxStates()
	if !states.valid {
		return 0, false
	}
	if !hasRecord {
		return states.empty, true
	}
	return states.record, true
}

// tryUseJukebox 处理唱片机右键（语义见本段开头的说明）。返回 true 表示交互
// 已被处理，调用方不再进入物品使用/方块放置流程。
func (s *Server) tryUseJukebox(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, state uint16) bool {
	withRecord, ok := jukeboxState(true)
	if !ok {
		return false
	}
	withoutRecord, ok := jukeboxState(false)
	if !ok {
		return false
	}
	if state == withRecord {
		s.ejectJukeboxRecord(dim, w, use.X, use.Y, use.Z)
		return true
	}
	held := player.inventory.Get(player.selectedHotbarSlot())
	if held.IsEmpty() {
		return false
	}
	itemName, ok := registry.ItemName(held.ItemID)
	if !ok {
		return false
	}
	song, ok := jukeboxSongName(itemName)
	if !ok {
		return false
	}
	// 歌曲必须在 jukebox_song 同步注册表中（世界事件 1010 的 data 用该 ID）。
	songID, ok := registry.SyncEntryID("minecraft:jukebox_song", song)
	if !ok {
		return false
	}
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", jukeboxBlockName)
	if !ok {
		// 方块实体类型缺失时无法安全持久化唱片（区块数据会带错误类型 ID），
		// 按“不支持”处理而不是写入伪造 ID。
		slog.Warn("唱片机不可用：缺少方块实体类型注册表项", "block", jukeboxBlockName)
		return false
	}
	disc := held
	disc.Count = 1
	entity := world.BlockEntity{
		TypeID: typeID,
		Items:  []world.ContainerItem{containerItemFromStack(disc)},
	}
	s.containerTransferMu.Lock()
	current := w.BlockAtNoLoad(use.X, use.Y, use.Z)
	if current == withRecord {
		s.containerTransferMu.Unlock()
		s.ejectJukeboxRecord(dim, w, use.X, use.Y, use.Z)
		return true
	}
	if current != withoutRecord {
		s.containerTransferMu.Unlock()
		return false
	}
	if err := w.SetBlockEntity(use.X, use.Y, use.Z, entity); err != nil {
		s.containerTransferMu.Unlock()
		return false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, withRecord) {
		// 方块写入失败时回滚方块实体，避免留下无人使用的唱片记录。
		_ = w.RemoveBlockEntity(use.X, use.Y, use.Z)
		s.containerTransferMu.Unlock()
		return false
	}
	s.containerTransferMu.Unlock()
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(withRecord))
	s.broadcastWorldEvent(dim, [3]int{use.X, use.Y, use.Z}, levelEventPlayJukeboxSong, songID)
	// 原版 JukeboxSongPlayer.play 在开始播放后 updateNeighborsAt(pos, block)，
	// 使相邻比较器重新计算模拟输出。
	s.updateRedstoneAround(dim, use.X, use.Y, use.Z)
	s.consumeHeldItem(player)
	return true
}

// ejectJukeboxRecord 弹出唱片机中的唱片（原版
// JukeboxBlockEntity.popOutTheItem）：清空方块实体、has_record=false、
// 世界事件 1011 停止播放，并把唱片作为掉落物弹出到方块中心上方。
func (s *Server) ejectJukeboxRecord(dim world.Dimension, w *world.World, x, y, z int) {
	withRecord, ok := jukeboxState(true)
	if !ok {
		return
	}
	withoutRecord, ok := jukeboxState(false)
	if !ok {
		return
	}
	s.containerTransferMu.Lock()
	if w.BlockAtNoLoad(x, y, z) != withRecord {
		s.containerTransferMu.Unlock()
		return
	}
	disc := s.jukeboxRecordAt(w, x, y, z)
	if !w.SetBlockLoaded(x, y, z, withoutRecord) {
		s.containerTransferMu.Unlock()
		return
	}
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Warn("弹出唱片时移除方块实体失败", "x", x, "y", y, "z", z, "err", err)
	}
	s.containerTransferMu.Unlock()
	s.broadcastBlockUpdate(dim, x, y, z, int32(withoutRecord))
	s.broadcastWorldEvent(dim, [3]int{x, y, z}, levelEventStopJukeboxSong, 0)
	s.updateRedstoneAround(dim, x, y, z)
	s.popJukeboxDisc(dim, x, y, z, disc)
}

// dropJukeboxRecord 在唱片机被破坏时掉出唱片并删除方块实体
// （原版 JukeboxBlock.onRemove → Containers.dropContents）。
func (s *Server) dropJukeboxRecord(dim world.Dimension, w *world.World, x, y, z int) {
	s.containerTransferMu.Lock()
	disc := s.jukeboxRecordAt(w, x, y, z)
	if err := w.RemoveBlockEntity(x, y, z); err != nil {
		slog.Warn("破坏唱片机时移除方块实体失败", "x", x, "y", y, "z", z, "err", err)
	}
	s.containerTransferMu.Unlock()
	s.popJukeboxDisc(dim, x, y, z, disc)
}

// jukeboxRecordAt 返回唱片机方块实体中保存的唱片；无唱片时返回空堆栈。
func (s *Server) jukeboxRecordAt(w *world.World, x, y, z int) item.Stack {
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil || len(entity.Items) == 0 {
		return item.Empty()
	}
	return stackFromContainer(entity.Items[0])
}

// popJukeboxDisc 把唱片作为掉落物弹出到方块中心上方（原版
// popOutTheItem：atLowerCornerWithOffset(0.5, 1.01, 0.5) + offsetRandom(0.7)）。
func (s *Server) popJukeboxDisc(dim world.Dimension, x, y, z int, disc item.Stack) {
	if disc.IsEmpty() {
		return
	}
	s.spawnItem(dim, disc,
		float64(x)+0.5+(randUnit(s)-0.5)*0.7,
		float64(y)+1.01,
		float64(z)+0.5+(randUnit(s)-0.5)*0.7,
		0, 0, 0, jukeboxDropPickupDelay)
}

// jukeboxAnalogSignal 返回唱片机的比较器输出（原版
// JukeboxBlockEntity.getComparatorOutput）：唱片对应 jukebox_song 的
// comparator_output；无唱片或该歌曲没有 comparator_output 数据时为 0。
func (s *Server) jukeboxAnalogSignal(w *world.World, pos [3]int) int {
	disc := s.jukeboxRecordAt(w, pos[0], pos[1], pos[2])
	if disc.IsEmpty() {
		return 0
	}
	itemName, ok := registry.ItemName(disc.ItemID)
	if !ok {
		return 0
	}
	song, ok := jukeboxSongName(itemName)
	if !ok {
		return 0
	}
	return jukeboxSongComparatorOutput[song]
}

// handleUseItemOn 处理 Use Item On（block_place）包：打开容器或放置方块。
func (s *Server) handleUseItemOn(player *session, use protocol.UseItemOn) {
	// 原版在 Use Item On 处理完方块更新后再确认方块预测序号；使用 defer
	// 确保所有 broadcastBlockUpdate/sendBlockCorrection 先于 BlockChangedAck 入队，
	// 避免 Tick 线程提前发 ack 导致客户端预测与真实状态竞态错位。
	defer player.markBlockChangedAck(use.Sequence)
	// 冒险模式仍允许方块交互（门/容器/按钮/拉杆等）；具体放置/破坏限制
	// 在对应路径按原版 mayBuild（can_place_on / can_break）检查。旁观者与
	// 死亡玩家不处理方块交互。
	if player.isDead() || use.Hand != 0 || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	if use.Direction < 0 || int(use.Direction) >= len(blockFaceOffsets) {
		return
	}
	if !player.withinBlockReach(use.X, use.Y, use.Z) {
		return
	}
	// 右键容器方块：打开窗口（潜行时改为放置，与原版一致）。
	dim := player.dimensionID()
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	offset := blockFaceOffsets[use.Direction]
	placeX := use.X + offset[0]
	placeY := use.Y + offset[1]
	placeZ := use.Z + offset[2]
	targetProtected := s.spawnProtected(player, use.X, use.Z)
	placeProtected := s.spawnProtected(player, placeX, placeZ)
	// 打火石点燃下界传送门 / 末影之眼填充末地传送门框（不受潜行影响）。
	current := w.BlockAtNoLoad(use.X, use.Y, use.Z)
	// 告示牌：原版 ServerPlayerGameMode.useItemOn 先执行方块 useItemOn/
	// useWithoutItem，再执行物品 useOn；潜行且手持物品时跳过方块交互
	// （由 tryUseSign 自行判断）。
	if !targetProtected && s.tryUseSign(player, w, dim, use, current) {
		return
	}
	if held := player.inventory.Get(player.selectedHotbarSlot()); !held.IsEmpty() {
		if heldName, ok := registry.ItemName(held.ItemID); ok {
			switch heldName {
			case flintAndSteelName:
				if !targetProtected && !placeProtected {
					if s.tryUseFlintAndSteel(player, w, use.X, use.Y, use.Z, current) {
						return
					}
					if s.tryUseFlintAndSteelFire(player, w, use, current) {
						return
					}
				}
			case enderEyeName:
				if !targetProtected && s.tryPlaceEnderEye(player, w, use.X, use.Y, use.Z, current) {
					return
				}
			case "minecraft:fire_charge":
				if !targetProtected && !placeProtected && s.tryUseFireCharge(player, w, dim, use, current) {
					return
				}
			case "minecraft:end_crystal":
				if !targetProtected && !placeProtected && s.placeEndCrystal(player, w, dim, use, current) {
					return
				}
			case lodestoneCompassItemName:
				if s.tryUseLodestoneCompass(player, dim, use.X, use.Y, use.Z, current) {
					return
				}
			}
			// 工具物品（剪刀/斧/锹）在方块上的右键交互由 Item.useOn 处理，
			// 必须排在方块放置主路径之前（见 tryUseToolOnBlock）。
			if !targetProtected && s.tryUseToolOnBlock(player, w, dim, use, current, held) {
				return
			}
		}
	}
	if !targetProtected {
		// 刷子考古：手持刷子右键 suspicious_sand/suspicious_gravel 开始刷拭
		// （原版 BrushableBlock.useItemOn；见 brush.go）。
		if s.tryStartBrushing(player, w, dim, use, current) {
			return
		}
		// 钟：右键敲响并让附近袭击者发光（原版 BellBlockEntity）。
		if s.tryUseBell(player, w, dim, use.X, use.Y, use.Z, current) {
			return
		}
		// 试炼刷怪笼：右键激活并生成一波生物（见 trial_spawner.go）。
		if s.tryUseTrialSpawner(player, w, dim, use.X, use.Y, use.Z, current) {
			return
		}
		// 宝库：消耗试炼钥匙并解锁战利品（见 vault.go）。
		if s.tryUseVault(player, w, dim, use.X, use.Y, use.Z, current) {
			return
		}
		// 蜂箱/蜂巢：满蜜时用玻璃瓶取蜂蜜瓶、用剪刀取蜜脾（原版
		// BeehiveBlock.useItemOn）。
		if s.tryUseBeeHive(player, w, dim, use.X, use.Y, use.Z, current) {
			return
		}
		// 唱片机：插入/弹出唱片（原版 JukeboxBlock.useItemOn/useWithoutItem）。
		if name, ok := s.blockNameOf(current); ok && name == jukeboxBlockName {
			if s.tryUseJukebox(player, w, dim, use, current) {
				return
			}
		}
		// 右键营火：放入食物 / 空手取出 / 水桶或铲子熄灭（见 campfire.go）。
		if s.tryCampfireUse(player, w, use, current) {
			return
		}
		// 右键堆肥桶：填入可堆肥物品 / 取出骨粉（原版 ComposterBlock.useItemOn 与
		// useWithoutItem 的组合语义；潜行不影响）。
		if name, ok := s.blockNameOf(current); ok && name == composterBlockName {
			if s.tryComposterUse(player, w, use.X, use.Y, use.Z, current) {
				return
			}
		}
		// 音符盒：右键循环 note 并播放当前乐器音色。
		if s.tryUseNoteBlock(w, dim, use, current) {
			return
		}
		// 蜡烛：叠加、点燃（原版 CandleBlock.use/useItemOn）。
		if s.tryUseCandle(player, w, use, current) {
			return
		}
		// 蛋糕：空手右键吃一片（原版 CakeBlock.useWithoutItem）。
		if s.tryUseCake(player, w, use, current) {
			return
		}
		// 花盆：放入/取出植物（原版 FlowerPotBlock.useItemOn/useWithoutItem）。
		if s.tryUseFlowerPot(player, w, use, current) {
			return
		}
		// 农业物品（锄头/种子/骨粉）按原版顺序在方块交互之前处理。
		if !placeProtected && s.tryFarmUse(player, w, use, current) {
			return
		}
		// 甜浆果丛：成熟时右键采摘（原版 SweetBerryBushBlock.useWithoutItem）。
		if s.tryPickSweetBerries(player, w, use, current) {
			return
		}
		// 洞穴藤蔓：右键采摘发光浆果（原版 CaveVinesBlock.useWithoutItem →
		// CaveVines.use）。与其它方块交互一致：潜行且手持物品时改为放置方块。
		if held := player.inventory.Get(player.selectedHotbarSlot()); !player.sneaking || held.IsEmpty() {
			if s.tryPickCaveVines(player, w, use, current) {
				return
			}
		}
		if s.tryUseCopper(player, w, dim, use, current) {
			return
		}
		// 拴绳右键栅栏：把玩家已拴住的生物系到栅栏绳结（原版 LeadItem.useOn）。
		if s.tryUseLeashOnFence(player, w, dim, use, current) {
			return
		}
		if name, ok := s.blockNameOf(current); ok && name == respawnAnchorName {
			if s.tryUseRespawnAnchor(player, w, dim, use, current) {
				return
			}
		}
		// 架子：右键放入/取出物品（原版 ShelfBlock 的 BlockEntity 交互）；潜行时
		// 一次只搬运 1 件，非潜行搬运整组，因此不在 !player.sneaking 分支内。
		if s.tryUseShelf(player, use, current) {
			return
		}
	}
	if !player.sneaking {
		// 雕纹书架：右键放入/取出书（原版 ChiseledBookShelfBlock.useItemOn/useWithoutItem）。
		if !targetProtected && s.tryUseChiseledBookshelf(player, w, use, current) {
			return
		}
		// 拉杆/按钮：切换红石状态。
		if !targetProtected && s.handleRedstoneUseBy(player, w, use.X, use.Y, use.Z, current) {
			return
		}
		if def, blockName, ok := s.containerForState(current); ok {
			s.openContainer(player, use.X, use.Y, use.Z, def, blockName)
			return
		}
		// 右键工作台：打开 3×3 合成窗口。
		name, hasName := s.blockNameOf(current)
		if hasName && name == "minecraft:crafting_table" {
			s.openCraftingTable(player, use.X, use.Y, use.Z)
			return
		}
		if hasName && name == crafterBlockName {
			s.openCrafter(player, use.X, use.Y, use.Z)
			return
		}
		// 右键切石机/锻造台：打开对应窗口。
		if hasName && name == "minecraft:stonecutter" {
			s.openStonecutter(player, use.X, use.Y, use.Z)
			return
		}
		if hasName && name == "minecraft:smithing_table" {
			s.openSmithing(player, use.X, use.Y, use.Z)
			return
		}
		// 右键铁砧：打开修复/重命名窗口。
		if hasName && isAnvilBlockName(name) {
			s.openAnvil(player, use.X, use.Y, use.Z)
			return
		}
		// 右键砂轮机：打开修复/祛魔窗口。
		if hasName && name == grindstoneBlockName {
			s.openGrindstone(player, use.X, use.Y, use.Z)
			return
		}
		// 右键附魔台：打开附魔窗口。
		if hasName && name == enchantingTableName {
			s.openEnchanting(player, use.X, use.Y, use.Z)
			return
		}
		if hasName && name == "minecraft:loom" {
			s.openLoom(player, use.X, use.Y, use.Z)
			return
		}
		if hasName && name == "minecraft:cartography_table" {
			s.openCartography(player, use.X, use.Y, use.Z)
			return
		}
		// 讲台：有书时打开阅读界面；空讲台且手持成书时先放书再打开
		// （原版 LecternBlock.useItemOn → tryPlaceBook + openMenu）。
		if hasName && name == "minecraft:lectern" {
			if !targetProtected {
				s.tryUseLectern(player, w, dim, use.X, use.Y, use.Z, current)
			}
			return
		}
		// 右键末影箱：打开玩家自己的末影箱（内容随玩家）。
		if hasName && name == "minecraft:ender_chest" {
			s.openEnderChest(player)
			return
		}
	}
	if !targetProtected {
		// 炼药锅：玻璃瓶取水（原版 AbstractCauldronBlock 的瓶交互）。
		if s.tryUseCauldronBottle(player, w, use) {
			return
		}
		// 桶：放置/收集流体（在容器交互之后、方块放置之前，与原版交互顺序一致）。
		if !placeProtected && s.tryUseBucket(player, w, use) {
			return
		}
		// 活板门：右键开合（原版 TrapDoorBlock.useWithoutItem；潜行时改为放置方块）。
		if !player.sneaking && s.toggleTrapdoor(player, w, use, current) {
			return
		}
		// 门：右键开合（铁门只能用红石开合，见 toggleDoor）。
		if !player.sneaking && s.toggleDoor(player, w, use, current) {
			return
		}
		// 栅栏门：右键开合。
		if !player.sneaking && s.toggleFenceGate(player, w, use, current) {
			return
		}
		// 床：原版右键设置重生点（潜行时改为放置方块）。
		if !player.sneaking && s.tryUseBed(player, w, dim, use, current) {
			return
		}
	}
	stack := player.inventory.Get(player.selectedHotbarSlot())
	if stack.IsEmpty() {
		return
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return
	}
	// 冒险模式放置方块物品需要 can_place_on 谓词匹配被点击方块（原版
	// ItemStack.canPlaceOn(clickedState)）。
	if player.gameModeID() == uint8(config.GameModeAdventure) {
		if _, placeable := registry.BlockStateIDs[name]; placeable {
			if !stack.AdventureCanPlaceOn(current) {
				return
			}
		} else if _, override := itemBlockOverrides[name]; override {
			if !stack.AdventureCanPlaceOn(current) {
				return
			}
		} else if name == "minecraft:painting" {
			return
		}
	}
	// 雪层叠加：手持雪球/雪块（及雪层物品）点击未满 8 层的雪层时增加
	// layers，而不是把新方块放到雪层上方（见 tryStackSnowLayer 的原版说明）。
	// 放在相邻格边界检查之前：在世界顶层的雪层上叠层不需要上方有空间。
	if !targetProtected && s.tryStackSnowLayer(player, w, dim, use, current, name) {
		advancementTriggerPlacedBlock(s, player, dim, use.X, use.Y, use.Z,
			w.BlockAtNoLoad(use.X, use.Y, use.Z), stack)
		return
	}
	// 刷怪蛋：生成对应生物（原版 SpawnEggItem.useOn）。该物品不是方块，
	// 生成位置按自己的规则计算，因此排在上面的 placeY 高度检查之前
	// （见 spawn_egg.go）。
	if !targetProtected && !placeProtected && s.tryUseSpawnEgg(player, w, dim, use, current, name) {
		return
	}
	if _, ok := world.SectionIndex(placeY); !ok {
		return
	}
	// 原版 BlockPlaceContext.getClickedPos：点击的方块可被替换时（雪层、
	// 草、花、火、水、岩浆等 #minecraft:replaceable），放置位置就是被点击
	// 方块本身，而不是它的相邻格。
	if replaceableClickedBlock(current, name) {
		placeX, placeY, placeZ = use.X, use.Y, use.Z
		placeProtected = targetProtected
	}
	if !s.insideBorder(float64(placeX)+0.5, float64(placeZ)+0.5) {
		player.sendBlockCorrection(placeX, placeY, placeZ)
		return
	}
	// 物品展示框：在点击面相邻空气方块生成空展示框。
	if name == "minecraft:item_frame" || name == "minecraft:glow_item_frame" {
		if placeProtected {
			player.sendBlockCorrection(placeX, placeY, placeZ)
			return
		}
		if s.tryPlaceItemFrame(player, w, dim, use, current) {
			return
		}
	}
	// 画：在点击面相邻空气方块生成画实体。
	if name == "minecraft:painting" {
		if placeProtected {
			player.sendBlockCorrection(placeX, placeY, placeZ)
			return
		}
		if s.tryPlacePainting(player, w, dim, use, current) {
			return
		}
	}
	// 船/矿车：放置载具实体（原版 BoatItem/MinecartItem 的 useOn）。
	if !targetProtected && !placeProtected && s.tryPlaceVehicleItem(player, w, dim, name, use) {
		return
	}
	// 半砖：点击同种单半砖时叠成双半砖（放置位置就是被点击的半砖）。
	if !targetProtected && s.tryMergeSlab(player, w, dim, use, current, name) {
		advancementTriggerPlacedBlock(s, player, dim, use.X, use.Y, use.Z,
			w.BlockAtNoLoad(use.X, use.Y, use.Z), stack)
		return
	}
	// 门：占上下两格，单独放置（空间不足时什么都不做，与原版一致）。
	if _, isDoor := registry.PlacementDoors[name]; isDoor {
		// placeDoor 按点击面计算门格，不采用上面的 placeX/placeY/placeZ，
		// 因此触发进度时使用同一组坐标。
		doorX, doorY, doorZ := use.X+offset[0], use.Y+offset[1], use.Z+offset[2]
		if s.spawnProtected(player, doorX, doorZ) {
			player.sendBlockCorrection(doorX, doorY, doorZ)
			return
		}
		if s.placeDoor(player, w, dim, use, name) {
			advancementTriggerPlacedBlock(s, player, dim, doorX, doorY, doorZ,
				w.BlockAtNoLoad(doorX, doorY, doorZ), stack)
		}
		return
	}
	// 床：占两格（脚格在点击位置、头格在 facing 方向）。
	if _, isBed := registry.PlacementBeds[name]; isBed {
		if placeProtected {
			player.sendBlockCorrection(placeX, placeY, placeZ)
			return
		}
		_, _, _, bedYaw, _ := player.playerPosition()
		if s.placeBed(player, w, dim, placeX, placeY, placeZ, name, bedYaw) {
			advancementTriggerPlacedBlock(s, player, dim, placeX, placeY, placeZ,
				w.BlockAtNoLoad(placeX, placeY, placeZ), stack)
		}
		return
	}
	// 非方块物品（喷溅药水、末影珍珠、雪球、食物、弓等）：原版
	// ServerPlayerGameMode.useItemOn 在方块交互未消费后会回退到 Item.use；
	// 这里必须进入 handleUseItem，否则玩家对着方块右键掷药水完全无反应。
	if _, placeable := registry.BlockStateIDs[name]; !placeable {
		if _, override := itemBlockOverrides[name]; !override {
			// 投掷药水在瞄准方块时由 UseItemOn 走到这里；原版随后会调用
			// Item.use。雪球等已有专门方块交互的物品不能无条件 fallback，
			// 否则会在雪层满层等场景被误消耗。
			if name == "minecraft:splash_potion" || name == "minecraft:lingering_potion" {
				s.handleUseItem(player, use.Hand)
				return
			}
		}
	}
	existing := w.BlockAtNoLoad(placeX, placeY, placeZ)
	// 目标位置必须可替换：空气/水/岩浆，或属于 #minecraft:replaceable 的
	// 方块（雪层、草、花等，放置会直接覆盖它们）。
	if existing != world.AirBlock && !isWaterState(existing) && !isLavaState(existing) &&
		!replaceableClickedBlock(existing, name) {
		return // 目标位置不可替换
	}
	_, _, _, placeYaw, placePitch := player.playerPosition()
	// 栅栏门：单格，朝向按玩家水平朝向，通电位置直接以打开状态放置。
	if _, isGate := registry.PlacementFenceGates[name]; isGate {
		if placeProtected {
			player.sendBlockCorrection(placeX, placeY, placeZ)
			return
		}
		if s.placeFenceGate(player, w, dim, placeX, placeY, placeZ, name, placeYaw) {
			advancementTriggerPlacedBlock(s, player, dim, placeX, placeY, placeZ,
				w.BlockAtNoLoad(placeX, placeY, placeZ), stack)
		}
		return
	}
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		// 少数物品对应不同名的方块（如红石粉 → 红石线）。
		if blockName, exists := itemBlockOverrides[name]; exists {
			state, ok = registry.BlockStateIDs[blockName]
			if ok {
				name = blockName
			}
		}
	}
	if !ok {
		return // 手持物品不是可放置的方块
	}
	// 红石类方向方块（中继器/比较器/侦测器/活塞）按玩家视线方向设置朝向。
	state = orientPlacementState(state, placeYaw, placePitch)
	if blockName, hasName := s.blockNameOf(state); hasName && blockName == hopperBlockName {
		// 漏斗：按点击面决定朝向（原版 HopperBlock.getStateForPlacement）。
		if hopperState, ok := orientHopperPlacement(int(use.Direction)); ok {
			state = hopperState
		}
	}
	// 其他方块的放置形态（台阶/半砖/柱状/朝向/活板门/梯子/火把）。
	if oriented, _, ok := orientPlacement(name, state, placeYaw, placePitch, use); ok {
		state = oriented
	} else {
		return
	}
	// 滴水石锥：只能沿竖直方向放置，朝向由点击面决定（点击顶面生成朝上
	// 石笋，点击底面生成朝下石钟乳），厚度按相邻锥体计算，水中放置保留水源。
	if name == pointedDripstoneBlockName {
		if use.Direction != 0 && use.Direction != 1 {
			return
		}
		stalactite := use.Direction == 0
		if !pointedDripstoneSupportValid(w, placeX, placeY, placeZ, stalactite) {
			return
		}
		thickness := pointedDripstoneThickness(w, placeX, placeY, placeZ, stalactite, !player.sneaking)
		oriented, ok := pointedDripstoneStateFor(state, thickness, stalactite, isWaterState(existing))
		if !ok {
			return
		}
		state = oriented
	}
	// 大滴水叶：保留支撑检查，facing 继承下方叶片/茎或取玩家朝向反向，
	// waterlogged 由目标位置水源决定。
	if name == bigDripleafBlockName {
		if !bigDripleafCanSurvive(w, placeX, placeY, placeZ, name) {
			return
		}
		facing := -1
		below := w.BlockAtNoLoad(placeX, placeY-1, placeZ)
		if belowName, ok := registry.BlockNameByState(below); ok {
			switch belowName {
			case bigDripleafBlockName:
				if f, ok := bigDripleafFacingIndexOf(below); ok {
					facing = f
				}
			case bigDripleafStemBlockName:
				if r, ok := registry.BlockStateRangeOf(below); ok && int(r.End-r.Start) == 7 {
					facing = int(below-r.Start) / 2
				}
			}
		}
		if facing < 0 {
			dir := oppositeDir(yawToFacing(placeYaw))
			if f, ok := bigDripleafFacingIndexFromDir(dir); ok {
				facing = f
			}
		}
		if facing < 0 {
			return
		}
		oriented, ok := bigDripleafStateFor(state, facing, bigDripleafTiltNone, isWaterState(existing))
		if !ok {
			return
		}
		state = oriented
	}
	// 架子：生成的放置表不含 shelf，这里按点击面/玩家水平朝向设置 facing，
	// 并按目标位置的红石信号设置 powered（见 shelf.go 的近似说明）。
	if isShelfBlockName(name) {
		if oriented, ok := s.shelfPlacementState(name, state, w, [3]int{placeX, placeY, placeZ}, placeYaw, use); ok {
			state = oriented
		}
	}
	// 铜灯笼：按点击面/支撑设置 hanging；铜栏杆：按目标位置邻居设置连接。
	// 两者的 waterlogged 由下面的通用水源放置逻辑补上。
	if isCopperLanternName(name) {
		oriented, ok := s.copperLanternPlacementState(w, name, [3]int{placeX, placeY, placeZ}, use)
		if !ok {
			return
		}
		state = oriented
	}
	if isCopperBarsName(name) {
		oriented, ok := s.copperBarsPlacementState(w, name, [3]int{placeX, placeY, placeZ})
		if !ok {
			return
		}
		state = oriented
	}
	if powered, ok := poweredTrapdoorState(name, state); ok &&
		s.bestNeighborSignal(w, [3]int{placeX, placeY, placeZ}) > 0 {
		state = powered
	}
	if name == noteBlockName {
		if noteState, ok := s.noteBlockPlacementState(w, placeX, placeY, placeZ); ok {
			state = noteState
		}
	}
	// 树叶：玩家放置的树叶为 persistent=true（原版 LeavesBlock.getStateForPlacement），
	// 不会像自然生成的树叶一样衰减。
	if persistent, ok := leafPersistentState(name); ok {
		state = persistent
	}
	// 落叶只能贴在完整地面方块上放置（原版 LeafLitterBlock.canSurvive）。
	if name == "minecraft:leaf_litter" {
		belowName, ok := registry.BlockNameByState(w.BlockAtNoLoad(placeX, placeY-1, placeZ))
		if !ok || !leafLitterSupportName(belowName) {
			return
		}
	}
	// 铁轨：必须有下方支撑，并按相邻铁轨自动选择直轨/弯轨/坡道。
	railPlaced := isRailBlockName(name)
	if railPlaced {
		if !s.railCanSurvive(w, placeX, placeY, placeZ) {
			return
		}
		state = s.railPlacementState(w, placeX, placeY, placeZ, name, state)
	}
	if name == sugarCaneBlockName && !sugarCaneCanSurvive(w, placeX, placeY, placeZ) {
		return
	}
	// 脚手架：必须有下方完整支撑、下方脚手架或水平相邻脚手架；否则客户端
	// 会立即把它当作无支撑方块。原版 ScaffoldingBlock.canSurvive 用距离
	// 0..6 判断，这里只做放置时等价的可支撑性检查。
	scaffoldingPlaced := name == "minecraft:scaffolding"
	if scaffoldingPlaced {
		if !scaffoldingCanSurvive(w, placeX, placeY, placeZ) {
			return
		}
		if scaffoldState, ok := scaffoldingPlacementState(w, placeX, placeY, placeZ); ok {
			state = scaffoldState
		}
	}
	if s.spawnProtected(player, placeX, placeZ) {
		player.sendBlockCorrection(placeX, placeY, placeZ)
		return
	}
	// minecraft:block_state 组件：按组件覆盖放置后的方块属性（原版
	// BlockItem.updateBlockStateFromTag / BlockItemStateProperties.apply）。
	if props, ok := stack.BlockStateProperties(); ok && len(props) > 0 {
		if next, applied := item.ApplyBlockStateProperties(state, props); applied {
			state = next
		}
	}
	// 头颅 powered 属性取放置位置的红石信号：1.21.11 的头颅状态包含
	// powered=true/false（true 在状态区间前半）。
	if headState, headName, ok := func() (uint16, string, bool) {
		name, ok := s.blockNameOf(state)
		if !ok || !isHeadBlockName(name) {
			return 0, "", false
		}
		return state, name, true
	}(); ok && s.bestNeighborSignal(w, [3]int{placeX, placeY, placeZ}) > 0 {
		if powered, ok := headStatePowered(headState); ok {
			state = powered
		}
		_ = headName
	}
	// 在水中放置台阶/半砖时保留水源（原版 SimpleWaterloggedBlock 的
	// getStateForPlacement：fluidState == WATER → waterlogged=true）。
	if isWaterState(existing) {
		if wet, ok := registry.WaterloggedStateForPlacement(state); ok {
			state = wet
		}
	}
	// 混凝土粉末放入水中立即凝固（原版 ConcretePowderBlock.onPlace）。
	if concrete, ok := concreteStateForPowderState(state); ok &&
		(isWaterState(existing) || concreteAdjacentWater(w, placeX, placeY, placeZ)) {
		state = concrete
	}
	if isOperatorOnlyBlockName(name) && (player == nil || s.opLevel(player.name) < 2 || player.gameModeID() != uint8(config.GameModeCreative)) {
		return
	}
	if !w.SetBlockLoaded(placeX, placeY, placeZ, state) {
		return
	}
	if isCommandBlockState(state) {
		if typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:command_block"); ok {
			_ = w.SetBlockEntity(placeX, placeY, placeZ, world.BlockEntity{TypeID: typeID})
		}
	}
	if placedName, ok := s.blockNameOf(state); ok && isPlayerHeadBlockName(placedName) {
		s.placePlayerHeadBlockEntity(w, placeX, placeY, placeZ, stack)
	}
	s.applyPlacedBlockEntityData(player, w, dim, [3]int{placeX, placeY, placeZ}, stack)
	// F45：方块放置音效只新增广播，不改变放置流程或优先级。
	s.playBlockPlaceSoundF45(dim, placeX, placeY, placeZ, state)
	if isOxidizableCopperState(state) {
		s.registerCopperAt(dim, placeX, placeY, placeZ)
	}
	if isGrowableCropState(state) {
		if name == grassBlockName {
			s.registerGrassAt(dim, nil, placeX, placeY, placeZ)
		} else {
			s.registerCrop(dim, placeX, placeY, placeZ)
		}
	}
	if name == turtleEggBlockName || name == cactusBlockName || name == bambooBlockName || name == kelpBlockName {
		s.registerCrop(dim, placeX, placeY, placeZ)
	}
	if name == driedGhastBlockName {
		// 干燥恶魂：开始水合计时（见 dried_ghast.go）。
		s.registerDriedGhast(dim, [3]int{placeX, placeY, placeZ})
	}
	s.broadcastBlockUpdate(dim, placeX, placeY, placeZ, int32(state))
	// 工作站方块：附近的无业村民会认领它并转职（原版 POI 认领的
	// 服务端近似，见 merchant.go 的 claimVillagerJobSite）。
	s.claimVillagerJobSite(dim, placeX, placeY, placeZ, name)
	// 幽匿传感器：玩家放置方块发出 block_place 振动（原版
	// GameEvent.BLOCK_PLACE）。
	s.emitVibration(dim, float64(placeX)+0.5, float64(placeY)+0.5, float64(placeZ)+0.5, vibrationBlockPlace)
	s.scheduleCoralDeathIfNeeded(dim, w, placeX, placeY, placeZ, state)
	if name == "minecraft:wet_sponge" && s.envWaterEvaporates(dim) {
		// 原版 WetSpongeBlock.onPlace：超热维度（下界）里湿海绵放下即变干，
		// 播放熄火音效（不产生水）。
		if dry, ok := registry.BlockStateIDs["minecraft:sponge"]; ok && w.SetBlockLoaded(placeX, placeY, placeZ, dry) {
			state = dry
			s.broadcastBlockUpdate(dim, placeX, placeY, placeZ, int32(dry))
			if soundID, ok := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.fire.extinguish"); ok {
				s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
					float64(placeX)+0.5, float64(placeY)+0.5, float64(placeZ)+0.5, 1, 1, 0),
					dim, float64(placeX)+0.5, float64(placeZ)+0.5, nil)
			}
		}
	}
	if name == "minecraft:sponge" {
		if absorbed := s.absorbSpongeWater(dim, w, placeX, placeY, placeZ); absorbed > 0 {
			if wet, ok := registry.BlockStateIDs["minecraft:wet_sponge"]; ok && w.SetBlockLoaded(placeX, placeY, placeZ, wet) {
				state = wet
				s.broadcastBlockUpdate(dim, placeX, placeY, placeZ, int32(wet))
			}
		}
	}
	if scaffoldingPlaced {
		s.propagateScaffoldingDistances(dim, w, [3]int{placeX, placeY, placeZ})
	}
	if name == tripwireName || name == tripwireHookName {
		s.updateTripwireConnections(w, dim, [3]int{placeX, placeY, placeZ})
	}
	s.updateRedstoneAround(dim, placeX, placeY, placeZ)
	s.updateFluidsAround(dim, placeX, placeY, placeZ)
	// 台阶：新方块可能改变相邻台阶的 shape（原版 StairsBlock.updateShape）。
	s.updateStairsAround(dim, w, placeX, placeY, placeZ)
	if railPlaced {
		s.updateRailNeighbors(dim, w, placeX, placeY, placeZ)
	}
	if name == decoratedPotName {
		// 装饰罐：把物品的 pot_decorations 组件写进方块实体。
		s.saveDecoratedPot(w, dim, placeX, placeY, placeZ, stack)
	}
	if isShulkerBoxBlockName(name) {
		// 潜影盒：把物品的 container 组件恢复为方块实体内容。
		s.restoreShulkerBoxContents(w, dim, placeX, placeY, placeZ, stack)
	}
	if fallingBlockNames[name] {
		s.tryStartFallingAt(w, dim, placeX, placeY, placeZ)
	}
	if blockName, hasName := s.blockNameOf(state); hasName && blockName == hopperBlockName {
		// 新放置的漏斗立即注册（无需等待周期扫描）。
		s.registerHopper(dim, placeX, placeY, placeZ)
	}
	// 方块落入实体体积时把实体推到方块顶面（原版 pushEntitiesUp 行为）：
	// 否则站在其上的玩家会嵌入方块并被反穿墙校验反复回拉。
	s.pushEntitiesUp(dim, w, placeX, placeY, placeZ, state)
	// 原版 CriteriaTriggers.PLACED_BLOCK 在 BlockItem.place 成功写入方块后触发，
	// conditions 使用放置前的物品堆栈。先写回物品消耗再求值：奖励物品可能合并
	// 进当前槽位，提前求值会被下面的 Set 覆盖。
	placedStack := stack
	// 原版 ItemStack.useOn 在放置成功后累加 used 统计。这里覆盖普通方块
	// 放置主路径；门/床/展示框等专用放置路径暂未接入。
	if itemName, ok := registry.ItemName(stack.ItemID); ok {
		s.awardPlayerStat(player, scoreboardStatUsed, itemName, 1)
	}
	if player.gameModeID() != uint8(config.GameModeCreative) {
		// 生存模式消耗一个物品并同步槽位（创意模式不消耗）。
		slot := player.selectedHotbarSlot()
		if remaining, ok := player.inventory.ConsumeMatching(slot, stack.ItemID, 1); ok {
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), remaining.AppendSlot(nil)))
		}
	}
	// 告示牌：放置成功后打开正面编辑器（原版 SignItem.updateCustomBlockEntityTag
	// → SignBlock.openTextEdit(front=true)）。
	s.openSignEditorAfterPlacement(player, dim, [3]int{placeX, placeY, placeZ}, state)
	advancementTriggerPlacedBlock(s, player, dim, placeX, placeY, placeZ,
		w.BlockAtNoLoad(placeX, placeY, placeZ), placedStack)
	// 雕刻南瓜/南瓜灯放在两块雪块上会生成雪傀儡（原版 CarvedPumpkinBlock.onPlace）。
	s.trySpawnSnowGolemOnPumpkin(w, dim, placeX, placeY, placeZ, state)
}

// ---------------------------------------------------------------------------
// 工具物品的方块右键交互
// ---------------------------------------------------------------------------

// tryUseToolOnBlock 处理原版工具物品在方块上的右键交互：
//   - 剪刀雕刻南瓜（PumpkinBlock.useItemOn）、切换绊线 disarmed
//     （TripWireBlock.useItemOn）；
//   - 斧头去除原木/木头/菌柄/菌核与竹块的外皮（AxeItem.useOn）；
//   - 锹削低雪层、把草方块整平为土径、把泥土类方块整平为耕地
//     （ShovelItem.useOn）。
//
// 原版这些交互都由 Item.useOn 在 BlockItem 放置之前执行，且不受潜行影响；
// 因此本函数从 handleUseItemOn 的放置主路径之前调用。返回 true 表示这次
// 右键已被消费，调用方不再进入放置/其它交互流程。
func (s *Server) tryUseToolOnBlock(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16, held item.Stack) bool {
	heldName, ok := registry.ItemName(held.ItemID)
	if !ok {
		return false
	}
	if heldName == "minecraft:shears" {
		if s.tryShearsCarvePumpkin(player, w, dim, use, current) {
			return true
		}
		return s.tryShearsDisarmTripwire(dim, w, use, current)
	}
	if registry.ItemInTag("minecraft:axes", held.ItemID) {
		return s.tryAxeStripLog(player, w, dim, use, current)
	}
	if registry.ItemInTag("minecraft:shovels", held.ItemID) {
		return s.tryShovelOnBlock(player, w, dim, use, current)
	}
	return false
}

// damageToolAfterUse 按原版 ItemStack.hurtAndBreak(1, player, hand) 的语义
// 损耗 1 点耐久；创造模式物品具有无限耐久，不产生损耗。
// 近似：原版 hurtAndBreak 会结算不灭附魔，这里沿用仓库既有的
// damageInventoryItem 路径（该路径本身不结算不灭）。
func (s *Server) damageToolAfterUse(player *session) {
	if player.gameModeID() == uint8(config.GameModeCreative) {
		return
	}
	player.damageInventoryItem(player.selectedHotbarSlot(), 1)
}

// playToolInteractionSound 在方块中心播放工具交互音效
// （原版这些声音的 SoundSource 都是 BLOCKS）。
func (s *Server) playToolInteractionSound(dim world.Dimension, x, y, z int, soundName string) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", soundName)
	if !ok {
		return
	}
	s.playSoundAt(dim, float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, soundID)
}

// tryShearsCarvePumpkin 实现剪刀雕刻南瓜（原版 PumpkinBlock.useItemOn）：
// 把 minecraft:pumpkin 替换为朝向点击面（点击上下两面时取玩家水平朝向的
// 反方向）的雕刻南瓜，在朝向一侧 0.65 格处掉落 4 个南瓜种子，损耗 1 点
// 耐久并播放 block.pumpkin.carve。
//
// 近似：种子初速度取朝向水平分量 0.05 + 固定 0.05 向上；原版还叠加
// [0, 0.02) 的随机水平分量，这里省略。
func (s *Server) tryShearsCarvePumpkin(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok || name != "minecraft:pumpkin" {
		return false
	}
	table, ok := registry.PlacementFacing["minecraft:carved_pumpkin"]
	if !ok {
		return false
	}
	if use.Direction < 0 || int(use.Direction) >= len(faceNames) {
		return false
	}
	facing := faceNames[use.Direction]
	if use.Direction < 2 {
		_, _, _, yaw, _ := player.playerPosition()
		facing = oppositeDir(yawToFacing(yaw))
	}
	facingIndex := horizontalFacingIndex(facing)
	// PlacementFacing 的顺序是 down/up/north/south/west/east，水平朝向
	// 需要偏移 2；直接用 horizontalFacingIndex 会读到 down/up 的 0。
	next := table[2+facingIndex]
	if next == 0 {
		return false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	if seeds, err := item.FromName("minecraft:pumpkin_seeds", 4); err == nil {
		offset := stairsFacingOffsets[facingIndex]
		// 原版 new ItemEntity 的默认拾取延迟是 10 tick。
		s.spawnItem(dim, seeds,
			float64(use.X)+0.5+float64(offset[0])*0.65,
			float64(use.Y)+0.5,
			float64(use.Z)+0.5+float64(offset[2])*0.65,
			float64(offset[0])*0.05, 0.05, float64(offset[2])*0.05,
			itemPickupDelayMining)
	}
	s.playToolInteractionSound(dim, use.X, use.Y, use.Z, "minecraft:block.pumpkin.carve")
	s.damageToolAfterUse(player)
	return true
}

// tryShearsDisarmTripwire 实现剪刀切换绊线的 disarmed（原版
// TripWireBlock.useItemOn）：保留 attached/powered/四向连接属性，只翻转
// disarmed，并播放 item.shears.snip。剪刀不损耗耐久（原版该路径没有
// hurtAndBreak 调用）。
var (
	r1408TripwireDisarmOnce sync.Once
	r1408TripwireDisarmTab  r1408StateTable
)

func r1408TripwireToggleDisarm(state uint16) (uint16, bool) {
	r1408TripwireDisarmOnce.Do(func() {
		r1408TripwireDisarmTab = r1408BuildToggleTable(tripwireName, "disarmed", "false", "true")
	})
	return r1408TripwireDisarmTab.lookup(state)
}

func (s *Server) tryShearsDisarmTripwire(dim world.Dimension, w *world.World, use protocol.UseItemOn, current uint16) bool {
	var next uint16
	var ok bool
	if next, ok = r1408TripwireToggleDisarm(current); !ok {
		name, cachedProps, propsOK := registry.StateProps(current)
		if !propsOK || name != tripwireName {
			return false
		}
		// StateProps 返回注册表缓存 map；就地修改会污染后续查询。
		props := make(map[string]string, len(cachedProps))
		for key, value := range cachedProps {
			props[key] = value
		}
		if props["disarmed"] == "true" {
			props["disarmed"] = "false"
		} else {
			props["disarmed"] = "true"
		}
		next, ok = registry.BlockStateWithProps(name, props)
		if !ok {
			return false
		}
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	s.playToolInteractionSound(dim, use.X, use.Y, use.Z, "minecraft:item.shears.snip")
	return true
}

// tryAxeStripLog 实现斧头去皮（原版 AxeItem.useOn 的 STRIPPABLES 表）：
// 原木/木头/菌柄/菌核与竹块替换为 stripped 变体，并保持 axis 属性不变；
// 播放 item.axe.strip 并损耗 1 点耐久。返回 false 时方块不是可去皮方块。
func (s *Server) tryAxeStripLog(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16) bool {
	name, ok := s.blockNameOf(current)
	if !ok {
		return false
	}
	strippedName, ok := strippedLogBlockName(name)
	if !ok {
		return false
	}
	sourceTable, ok := registry.PlacementAxis[name]
	if !ok {
		return false
	}
	targetTable, ok := registry.PlacementAxis[strippedName]
	if !ok {
		return false
	}
	axis := -1
	for index, state := range sourceTable {
		if state == current {
			axis = index
			break
		}
	}
	if axis < 0 {
		return false
	}
	next := targetTable[axis]
	if next == 0 {
		return false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	s.playToolInteractionSound(dim, use.X, use.Y, use.Z, "minecraft:item.axe.strip")
	s.damageToolAfterUse(player)
	return true
}

// strippedLogBlockName 返回原版 AxeItem.STRIPPABLES 中对应的去皮方块名。
// 1.21.11 的去皮表覆盖全部原木/木头/菌柄/菌核与竹块；这里用
// “stripped_ + 原名”并按 PlacementAxis 是否存在校验，避免把已去皮方块
// 或非木头方块（如泥巴）误判为可去皮。
var (
	r1408StrippedLogOnce  sync.Once
	r1408StrippedLogCache map[string]string
)

func r1408InitStrippedLogCache() {
	r1408StrippedLogOnce.Do(func() {
		m := make(map[string]string, 24)
		m["minecraft:bamboo_block"] = "minecraft:stripped_bamboo_block"
		suffixes := [...]string{"_log", "_wood", "_stem", "_hyphae"}
		for name := range registry.PlacementAxis {
			rest, ok := strings.CutPrefix(name, "minecraft:")
			if !ok {
				continue
			}
			for _, suffix := range suffixes {
				if strings.HasSuffix(rest, suffix) {
					candidate := "minecraft:stripped_" + rest
					if _, exists := registry.PlacementAxis[candidate]; exists {
						m[name] = candidate
					}
					break
				}
			}
		}
		r1408StrippedLogCache = m
	})
}

func strippedLogBlockName(name string) (string, bool) {
	r1408InitStrippedLogCache()
	candidate, ok := r1408StrippedLogCache[name]
	return candidate, ok
}

// tryShovelOnBlock 实现锹的两类右键交互（原版 ShovelItem.useOn）：
//   - 雪层 layers ≥ 1：减少一层；只剩一层时移除方块。原版该路径不产生
//     掉落物，只播放 block.snow.break 并损耗 1 点耐久；
//   - 草方块整平为土径；泥土/砂土/灰化土/缠根泥土/菌丝体整平为耕地。
//     要求目标方块上方为空气；播放 item.shovel.flatten 并损耗 1 点耐久。
//
// 原版对点击底面（Direction.DOWN）直接 PASS，这里保持一致。
func (s *Server) tryShovelOnBlock(player *session, w *world.World, dim world.Dimension, use protocol.UseItemOn, current uint16) bool {
	if use.Direction == 0 {
		return false
	}
	if layers, ok := snowLayerCount(current); ok {
		next := world.AirBlock
		if layers > 1 {
			var stateOK bool
			next, stateOK = snowLayerState(layers - 1)
			if !stateOK {
				return false
			}
		}
		if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
			return false
		}
		s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
		s.playToolInteractionSound(dim, use.X, use.Y, use.Z, "minecraft:block.snow.break")
		s.damageToolAfterUse(player)
		return true
	}
	name, ok := s.blockNameOf(current)
	if !ok {
		return false
	}
	nextName := ""
	switch name {
	case "minecraft:grass_block":
		nextName = "minecraft:dirt_path"
	case "minecraft:dirt", "minecraft:coarse_dirt", "minecraft:podzol",
		"minecraft:rooted_dirt", "minecraft:mycelium":
		nextName = "minecraft:farmland"
	}
	if nextName == "" {
		return false
	}
	// 原版 ShovelItem.useOn 要求目标方块上方是空气才整平。
	if w.BlockAtNoLoad(use.X, use.Y+1, use.Z) != world.AirBlock {
		return false
	}
	next, ok := registry.BlockStateIDs[nextName]
	if !ok {
		return false
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, next) {
		return false
	}
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(next))
	s.playToolInteractionSound(dim, use.X, use.Y, use.Z, "minecraft:item.shovel.flatten")
	s.damageToolAfterUse(player)
	return true
}

// ---------------------------------------------------------------------------
// 蛋糕（逐片食用）
// ---------------------------------------------------------------------------

const (
	cakeBlockName = "minecraft:cake"
	// cakeMaxBites 是蛋糕方块 bites 属性的最大值（原版 CakeBlock.MAX_BITES）：
	// 0 = 完整蛋糕，6 = 只剩一片（比较器输出 2），再吃一片即移除方块。
	cakeMaxBites = 6
	// cakeSliceNutrition 与 cakeSliceSaturation 是每片恢复的饥饿值与饱食度
	// （原版 CakeBlock.useWithoutItem 的 foodData.eat(2, 0.1F)：营养 2，
	// 饱食度增量 = 2 × 0.1 × 2 = 0.4）。
	cakeSliceNutrition  = int32(2)
	cakeSliceSaturation = float32(0.4)
)

var r2106CakeStateRange = sync.OnceValue(func() stateRange {
	base, ok := registry.BlockStateIDs[cakeBlockName]
	if !ok {
		return stateRange{}
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != cakeBlockName || r.End-r.Start != cakeMaxBites {
		return stateRange{}
	}
	return stateRange{min: r.Start, max: r.End, valid: true}
})

// cakeBitesOf 返回蛋糕状态的 bites 值（0–6）；非蛋糕状态返回 false。
//
// 蛋糕不在 registry.BlockPropertyStates（没有属性匹配表），但它的 7 个状态在
// 方块状态区间内按 bites 升序连续排列（默认状态即 bites=0；逐片变窄的碰撞盒
// 也由该顺序决定），所以用“状态 ID − 区间起点”取值。
func cakeBitesOf(state uint16) (int, bool) {
	r := r2106CakeStateRange()
	if !r.valid || state < r.min || state > r.max {
		return 0, false
	}
	return int(state - r.min), true
}

// cakeStateWithBites 返回蛋糕方块指定 bites 值对应的状态。
func cakeStateWithBites(bites int) (uint16, bool) {
	if bites < 0 || bites > cakeMaxBites {
		return 0, false
	}
	r := r2106CakeStateRange()
	if !r.valid {
		return 0, false
	}
	return r.min + uint16(bites), true
}

// tryUseCake 处理空手右键蛋糕：吃掉一片（原版 CakeBlock.useWithoutItem）。
// 饥饿值已满时不结算、也不改变方块（原版 Player.canEat 的判定；创造模式沿用
// 仓库既有食物路径，同样受饥饿值门控）。返回 true 表示这次右键已处理。
func (s *Server) tryUseCake(player *session, w *world.World, use protocol.UseItemOn, current uint16) bool {
	bites, ok := cakeBitesOf(current)
	if !ok {
		return false
	}
	if !player.inventory.Get(player.selectedHotbarSlot()).IsEmpty() {
		return false // 只处理空手：手持物品时先走物品使用/方块放置
	}
	if !player.canEatCake() {
		return true
	}
	// bites 达到最大值时最后一片被吃掉，方块移除（原版 removeBlock）。
	nextState := world.AirBlock
	if bites < cakeMaxBites {
		nextState, _ = cakeStateWithBites(bites + 1)
	}
	if !w.SetBlockLoaded(use.X, use.Y, use.Z, nextState) {
		return true
	}
	if !player.eatCakeSlice() {
		_ = w.SetBlockLoaded(use.X, use.Y, use.Z, current)
		return true
	}
	player.awardCustomStat(protocol.CustomStatEatCakeSlice, 1)
	dim := player.dimensionID()
	s.broadcastBlockUpdate(dim, use.X, use.Y, use.Z, int32(nextState))
	// 比较器输出随剩余片数变化（见 cakeAnalogSignal），需要刷新周围的红石消费方。
	s.updateRedstoneAround(dim, use.X, use.Y, use.Z)
	health, food, saturation := player.healthStatus()
	player.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
	return true
}

// canEatCake 报告玩家当前是否可以吃一片蛋糕（未死亡且饥饿值未满）。
func (s *session) canEatCake() bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	return !s.dead.Load() && s.food < maxPlayerFood
}

// eatCakeSlice 应用一片蛋糕的饥饿恢复（原版 FoodData.eat(2, 0.1F)）。
// 饥饿值已满或已死亡时返回 false（不结算）。
func (s *session) eatCakeSlice() bool {
	s.stateMu.Lock()
	defer s.stateMu.Unlock()
	if s.dead.Load() || s.food >= maxPlayerFood {
		return false
	}
	s.food = min(maxPlayerFood, s.food+cakeSliceNutrition)
	s.saturation = min(float32(s.food), s.saturation+cakeSliceSaturation)
	return true
}

// pushEntitiesUp 把嵌入新放置方块 (x, y, z) 的实体向上推到方块顶面
// （原版 Block.pushEntitiesUp 行为）。玩家/生物/掉落物都处理（仅同维度）；
// 上方被挡住时不推。被推起的玩家通过传送包同步客户端位置。
// 仅由会话读循环（放置方块）调用；生物/掉落物字段在 entityMu 下修改。
func (s *Server) pushEntitiesUp(dim world.Dimension, w *world.World, x, y, z int, state uint16) {
	boxes := registry.BlockStateShape(state)
	if len(boxes) == 0 {
		return
	}
	for _, p := range s.playerSnapshot() {
		if !p.isJoined() || p.dimensionID() != dim {
			continue
		}
		px, py, pz, yaw, pitch := p.playerPosition()
		delta := pushUpDelta(playerBox(px, py, pz), x, y, z, boxes)
		if delta <= 0 || w.Collides(playerBox(px, py+delta, pz)) {
			continue // 不相交或上方被挡住
		}
		p.setPlayerPosition(px, py+delta, pz, yaw, pitch)
		p.resyncPosition()
	}
	type pushMove struct {
		packet []byte
		x, z   float64
	}
	var moves []pushMove
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m.Dim != dim {
			continue
		}
		delta := pushUpDelta(mobBox(m.X, m.Y, m.Z), x, y, z, boxes)
		if delta <= 0 || w.Collides(mobBox(m.X, m.Y+delta, m.Z)) {
			continue
		}
		m.Y += delta
		moves = append(moves, pushMove{
			packet: protocol.EncodeEntityPositionSync(m.ID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch, true),
			x:      m.X,
			z:      m.Z,
		})
	}
	for _, e := range s.items {
		if e.Dim != dim {
			continue
		}
		delta := pushUpDelta(itemBoxAt(e.X, e.Y, e.Z), x, y, z, boxes)
		if delta <= 0 || w.Collides(itemBoxAt(e.X, e.Y+delta, e.Z)) {
			continue
		}
		e.Y += delta
		moves = append(moves, pushMove{
			packet: protocol.EncodeEntityPositionSync(e.ID, e.X, e.Y, e.Z, e.VelX, e.VelY, e.VelZ, 0, 0, true),
			x:      e.X,
			z:      e.Z,
		})
	}
	s.entityMu.Unlock()
	for _, move := range moves {
		s.writeToNearbyPlayers(move.packet, dim, move.x, move.z, nil)
	}
}

// pushUpDelta 返回把碰撞盒推离方块 (x, y, z) 的形状所需的最小向上位移；
// 与形状不相交时返回 0。
func pushUpDelta(box world.Box, x, y, z int, boxes []registry.ShapeBox) float64 {
	delta := 0.0
	for _, shape := range boxes {
		sx1 := float64(x) + float64(shape.X1)/16
		sy1 := float64(y) + float64(shape.Y1)/16
		sz1 := float64(z) + float64(shape.Z1)/16
		sx2 := float64(x) + float64(shape.X2)/16
		sy2 := float64(y) + float64(shape.Y2)/16
		sz2 := float64(z) + float64(shape.Z2)/16
		if box.MinX >= sx2 || box.MaxX <= sx1 || box.MinZ >= sz2 || box.MaxZ <= sz1 {
			continue
		}
		if box.MinY >= sy2 || box.MaxY <= sy1 {
			continue
		}
		if d := sy2 - box.MinY; d > delta {
			delta = d
		}
	}
	return delta
}

// mobBox 返回生物碰撞盒（宽 0.6、高 1.95，僵尸尺寸）。
func mobBox(x, y, z float64) world.Box {
	return world.Box{
		MinX: x - 0.3, MinY: y, MinZ: z - 0.3,
		MaxX: x + 0.3, MaxY: y + 1.95, MaxZ: z + 0.3,
	}
}

// handleSetCarriedItem 记录玩家切换的快捷栏槽位（放置时使用）。
func (s *Server) handleSetCarriedItem(player *session, slot int32) {
	// 切换快捷栏物品会取消进食/弓蓄力/盾牌格挡（与原版切换物品一致）。
	player.cancelUseItem()
	player.setSelectedHotbarSlot(int(slot))
}

// handleSetCreativeSlot 处理创造模式物品栏设置（Set Creative Mode Slot）。
//
// 线上槽位号是“玩家物品栏菜单”编号（与 vanilla handleSetCreativeModeSlot
// 经 inventoryMenu 写入一致）：1–4 合成格、5–8 盔甲（头/胸/腿/脚）、9–35 主背包、
// 36–44 快捷栏、45 副手；需要映射到物品栏内部槽位后再存储与回执，
// 否则创造模式把物品放到快捷栏会被存进盔甲/副手槽，客户端物品错乱。
// 0–4（合成结果与合成格）在本实现中没有持久槽位，忽略。
// 负数槽位与原版一致：把物品掉落到世界中（创造界面丢弃手势）。
func (s *Server) handleSetCreativeSlot(player *session, slot int, itemID int32, count int32, potionID int32, components []item.RawComponent) {
	if player.gameModeID() != uint8(config.GameModeCreative) {
		slog.Debug("非创造模式忽略了物品栏设置", "name", player.name)
		return
	}
	if slot < 0 {
		s.dropCreativeTrash(player, itemID, count, potionID, components)
		return
	}
	invSlot, ok := playerInvForMenuSlot(slot)
	if !ok {
		return
	}
	if count <= 0 || itemID <= 0 {
		player.inventory.Set(invSlot, item.Empty())
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(invSlot), item.Empty().AppendSlot(nil)))
		return
	}
	name, ok := registry.ItemName(itemID)
	if !ok {
		slog.Debug("未知的物品 ID", "name", player.name, "itemID", itemID)
		return
	}
	if s.opLevel(player.name) < 2 {
		if isOperatorOnlyItemName(name) {
			slog.Warn("非 OP 创造模式玩家尝试获取管理员专属物品，已拒绝", "name", player.name, "item", name)
			return
		}
		components = stripPrivilegedCreativeComponents(components)
	}
	stack, err := item.FromName(name, count)
	if err != nil {
		return
	}
	if stack.Count > stack.MaxStack() {
		return // 与原版一致：超过堆叠上限的设置被忽略
	}
	stack.PotionID = potionID
	stack = stack.WithRawComponents(components)
	player.inventory.Set(invSlot, stack)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(invSlot), stack.AppendSlot(nil)))
}

// dropCreativeTrash 处理创造模式物品栏的负数槽位设置：把物品沿视线抛出。
func (s *Server) dropCreativeTrash(player *session, itemID int32, count int32, potionID int32, components []item.RawComponent) {
	if count <= 0 || itemID <= 0 {
		return
	}
	name, ok := registry.ItemName(itemID)
	if !ok {
		return
	}
	if s.opLevel(player.name) < 2 {
		if isOperatorOnlyItemName(name) {
			slog.Warn("非 OP 创造模式玩家尝试丢弃管理员专属物品，已拒绝", "name", player.name, "item", name)
			return
		}
		components = stripPrivilegedCreativeComponents(components)
	}
	stack, err := item.FromName(name, count)
	if err != nil || stack.Count > stack.MaxStack() {
		return
	}
	stack.PotionID = potionID
	stack = stack.WithRawComponents(components)
	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	const throwSpeed = 0.3
	s.spawnItem(player.dimensionID(), stack, x, y+1.0, z,
		-math.Cos(pitchRad)*math.Sin(yawRad)*throwSpeed,
		-math.Sin(pitchRad)*throwSpeed+0.1,
		math.Cos(pitchRad)*math.Cos(yawRad)*throwSpeed,
		itemPickupDelayPlayer)
}

// broadcastBlockUpdate 把方块更新发送给指定维度内附近的玩家，并刷新光照。
func (s *Server) broadcastBlockUpdate(dim world.Dimension, x, y, z int, state int32) {
	players := s.playerSnapshot()
	s.broadcastBlockUpdateHooks(dim, x, y, z, state)
	packet := protocol.EncodeBlockUpdate(x, y, z, state)
	// 与区块帧入队互斥：若区块帧正在发送，先让旧帧进入队列，再让
	// 方块更新排在它后面；若更新先到，发送方会重新编码区块帧。
	s.chunkSendMu.Lock()
	s.broadcastEncodedBlockUpdateTo(players, dim, x, z, packet)
	s.broadcastLightUpdatesAroundTo(players, dim, x, z)
	s.chunkSendMu.Unlock()
	// 任何方块变为空气都可能让上方依附方块失去支撑（爆炸、活塞、
	// 流体等路径不经过玩家破坏入口）。
	if state == int32(world.AirBlock) {
		if w := s.worldFor(dim); w != nil {
			s.tryStartFallingAt(w, dim, x, y+1, z)
			// 果实被移除后，指向它的附着茎恢复为 age=7 的普通茎。
			s.revertAttachedStems(dim, x, y, z)
			// 藤蔓按面更新，失去全部支撑时掉落。
			s.updateVinesAround(dim, x, y, z)
			// 火把/梯子/拉杆/告示牌/铁轨/压力板/植物等失去支撑时移除并掉落。
			s.dropUnsupportedAttachedBlocks(dim, x, y, z)
		}
	}
	// 画依赖整面支撑墙，方块被替换为水/空气或新方块侵入占位时，原版
	// survives() 都会在下一次检查失败。refreshPaintingsAt 只复核占位或
	// 支撑墙命中的画，未命中的画仅做一次矩形包含判断。
	s.refreshPaintingsAt(dim, x, y, z)
	s.refreshFramesAt(dim, x, y, z)
	// 甘蔗的水源可能在任意方块更新中被替换/移除；只在更新后四周检查，
	// 避免每次空气更新都扫描甘蔗列。
	if !registry.IsWaterState(uint16(state)) && !registry.IsWaterloggedState(uint16(state)) {
		s.dropUnsupportedSugarCane(dim, x, y, z)
	}
	// 洞穴藤蔓与大滴水叶/茎的支撑来自上下相邻方块；任何方块替换都可能触发
	// 整列失去支撑，按原版 canSurvive 关系即时移除并结算掉落。
	s.updateSpecialSupportAround(dim, x, y, z)
	// 铜栏杆连接与架子 side_chain/powered 需要跟随邻居方块变化；两者都
	// 只扫描相邻格，非目标方块会快速返回。栅栏绳结在栅栏被替换/破坏时
	// 标记失效，由下一实体 Tick 清理并返还拴绳。
	s.updateCopperBarsAround(dim, x, y, z)
	s.updateShelvesAround(dim, x, y, z)
	s.updateLeashKnotAt(dim, x, y, z)
}

// broadcastBlockUpdateNoLight 发送方块更新但不发送 Light Update；
// 批量修改（如 /fill）可在全部改动完成后按区块统一刷新光照。
func (s *Server) broadcastBlockUpdateNoLight(dim world.Dimension, x, y, z int, state int32) {
	s.broadcastBlockUpdateNoLightTo(s.playerSnapshot(), dim, x, y, z, state)
}

func (s *Server) broadcastBlockUpdateHooks(dim world.Dimension, x, y, z int, state int32) {
	if state >= 0 && state <= 0xFFFF {
		s.trackLightningRod(dim, x, y, z, uint16(state))
	}
	// 方块变化通知观察该位置的侦测器（脉冲输出）。
	s.notifyObservers(dim, x, y, z)
}

// broadcastBlockUpdateNoLightTo 是 broadcastBlockUpdateNoLight 的快照版本，
// 批量修改（如 /fill）可复用同一玩家快照，避免每方块重新分配/扫描玩家列表。
func (s *Server) broadcastBlockUpdateNoLightTo(players []*session, dim world.Dimension, x, y, z int, state int32) {
	s.broadcastBlockUpdateHooks(dim, x, y, z, state)
	packet := protocol.EncodeBlockUpdate(x, y, z, state)
	s.broadcastEncodedBlockUpdateTo(players, dim, x, z, packet)
}

func (s *Server) broadcastEncodedBlockUpdateTo(players []*session, dim world.Dimension, x, z int, packet []byte) {
	bx := float64(x) + 0.5
	bz := float64(z) + 0.5
	const maxRangeSq = mobMoveBroadcastRange * mobMoveBroadcastRange
	chunkPos := world.ChunkPos{X: x >> 4, Z: z >> 4}
	// 同一个方块更新对所有观察者字节相同：压缩一次后共享同一份只读帧，
	// 避免每名玩家重复执行 zlib（多人同屏时方块更新/随机刻广播是热点）。
	var frame []byte
	for _, player := range players {
		if !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		px, _, pz, _, _ := player.playerPosition()
		dx, dz := px-bx, pz-bz
		if dx*dx+dz*dz > maxRangeSq {
			continue
		}
		if player.output == nil {
			// 测试/登录阶段的同步写路径没有压缩层，直接发原始包。
			player.queueBlockUpdate(chunkPos, packet)
			continue
		}
		if frame == nil {
			compressed, err := protocol.CompressPacketFrame(packet, compressionThreshold)
			if err != nil {
				slog.Error("构造方块更新帧失败", "error", err)
				return
			}
			frame = compressed
		}
		player.queueBlockUpdateFrame(chunkPos, frame)
	}
}

// broadcastLightUpdatesAround 把目标区块及相邻区块的 Light Update 发给附近玩家。
func (s *Server) broadcastLightUpdatesAround(dim world.Dimension, x, z int) {
	s.broadcastLightUpdatesAroundTo(s.playerSnapshot(), dim, x, z)
}

func (s *Server) broadcastLightUpdatesAroundTo(players []*session, dim world.Dimension, x, z int) {
	gameWorld := s.worldFor(dim)
	if gameWorld == nil {
		return
	}
	bx := float64(x) + 0.5
	bz := float64(z) + 0.5
	const maxRangeSq = mobMoveBroadcastRange * mobMoveBroadcastRange
	for _, lightPacket := range gameWorld.EncodeLightUpdatesAround(x, z) {
		var pf *protocol.PooledFrame
		for _, player := range players {
			if !player.isJoined() || player.dimensionID() != dim {
				continue
			}
			px, _, pz, _, _ := player.playerPosition()
			dx, dz := px-bx, pz-bz
			if dx*dx+dz*dz > maxRangeSq {
				continue
			}
			if player.output == nil {
				player.tryWrite(lightPacket)
				continue
			}
			if pf == nil {
				compressed, err := protocol.CompressPacketFramePooled(lightPacket, compressionThreshold)
				if err != nil {
					slog.Error("构造光照更新帧失败", "error", err)
					break
				}
				pf = compressed
			}
			player.tryWritePooled(pf.Retain())
		}
		if pf != nil {
			pf.Release()
		}
	}
}

// 海龟蛋（minecraft:turtle_egg）踩踏破坏。
//
// 原版 TurtleEggBlock 在实体踩到蛋块时按概率破坏并播放蛋壳破碎音效：
//   - stepOn（实体站在蛋块上）：nextInt(100) == 0，即每次约 1/100；
//   - fallOn（实体落到蛋块上）：nextInt(3) == 0，即每次约 1/3。
// 命中时移除方块并掉落 1 个海龟蛋；未命中时不改动方块、不产生掉落。
//
// 与 1.21.11 的已知差异（gmcs 状态模型限制）：
//   - 掉落池固定 1 个蛋：海龟蛋的 eggs 属性（1–4）不改变掉落数量，与原版
//     战利品表一致（rolls = 1），见 blockDrops；
//   - 踩踏/僵尸破坏整块移除，不按 eggs 属性逐蛋递减；随机刻孵化路径会按
//     eggs 逐只减蛋（见 turtle_egg.go）；
//   - fallOn 概率（fall>0.5 时 1/3）在 tryTrampleTurtleEgg 中实现，但当前
//     生产 tick 的玩家/生物踩踏调用传入 fall=0（按 stepOn 1/100 结算），
//     玩家落地与生物寻路落地的 fallOn 接线仍待补。

// turtleEggBlockName 是海龟蛋方块名。
const turtleEggBlockName = "minecraft:turtle_egg"

// 原版 stepOn/fallOn 的破坏概率分母（1/100、1/3）。
const (
	turtleEggStepChance = 100
	turtleEggFallChance = 3
)

// turtleEggBreakSound 是原版 TurtleEggBlock 播放的蛋壳破碎音效。
const turtleEggBreakSound = "minecraft:entity.turtle.egg_break"

var r2106TurtleEggRange = sync.OnceValue(func() stateRange {
	base, ok := registry.BlockStateIDs[turtleEggBlockName]
	if !ok {
		return stateRange{}
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != turtleEggBlockName || r.End < r.Start {
		return stateRange{}
	}
	return stateRange{min: r.Start, max: r.End, valid: true}
})

// turtleEggBlockAt 返回实体脚部坐标（向下取整）处的海龟蛋方块状态与坐标；
// 脚下不是海龟蛋时 ok=false。实体站在蛋块顶面时脚部 y 落在蛋块所在格内，
// 因此向下取整后的方块就是被踩的蛋块。
func (s *Server) turtleEggBlockAt(w *world.World, x, y, z float64) (state uint16, bx, by, bz int, ok bool) {
	if w == nil {
		return 0, 0, 0, 0, false
	}
	bx, by, bz = int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))
	state = w.BlockAtNoLoad(bx, by, bz)
	if state == world.AirBlock {
		return 0, 0, 0, 0, false
	}
	r := r2106TurtleEggRange()
	if !r.valid || state < r.min || state > r.max {
		return 0, 0, 0, 0, false
	}
	return state, bx, by, bz, true
}

// tryTrampleTurtleEgg 结算一次实体踩踏：实体脚下是海龟蛋时按原版概率破坏，
// fall <= 0.5 按 stepOn 概率（1/100），否则按 fallOn 概率（1/3）。
// 返回 true 表示本次命中：方块已移除，并按掉落表生成 1 个海龟蛋
// （受 doTileDrops 约束）。
func (s *Server) tryTrampleTurtleEgg(dim world.Dimension, w *world.World, x, y, z, fall float64) bool {
	state, bx, by, bz, ok := s.turtleEggBlockAt(w, x, y, z)
	if !ok {
		return false
	}
	chance := uint64(turtleEggStepChance)
	if fall > 0.5 {
		chance = turtleEggFallChance
	}
	if s.nextRandom()%chance != 0 {
		return false
	}
	if !w.SetBlockLoaded(bx, by, bz, world.AirBlock) {
		return false
	}
	s.broadcastBlockUpdate(dim, bx, by, bz, int32(world.AirBlock))
	s.dropBlockItem(dim, state, bx, by, bz, item.Empty())
	s.playTurtleEggBreakSound(dim, bx, by, bz)
	return true
}

// playTurtleEggBreakSound 播放蛋壳破碎音效（原版音量 0.7、音高 0.9–1.1）。
func (s *Server) playTurtleEggBreakSound(dim world.Dimension, x, y, z int) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", turtleEggBreakSound)
	if !ok {
		return
	}
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryBlock,
		float64(x)+0.5, float64(y)+0.5, float64(z)+0.5,
		0.7, float32(0.9+s.nextRandomFloat24()*0.2), 0)
	s.writeToNearbyPlayers(packet, dim, float64(x), float64(z), nil)
}

// tickPlayerTurtleEgg 结算玩家踩踏海龟蛋（原版 TurtleEggBlock.stepOn）：
// 玩家脚部所在方块是海龟蛋时按 1/100 概率破坏。旁观者不参与方块碰撞，
// 死亡玩家不参与。每名玩家每 tick 一次方块查询，无分配。
func (s *Server) tickPlayerTurtleEgg(players []*session) {
	for _, player := range players {
		if !player.isJoined() || player.isDead() ||
			player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		x, y, z, _, _ := player.playerPosition()
		s.tryTrampleTurtleEgg(player.dimensionID(), player.playerWorld(), x, y, z, 0)
	}
}

// ---------------------------------------------------------------------------
// 大滴水叶（big_dripleaf）倾斜
// ---------------------------------------------------------------------------

const (
	bigDripleafBlockName = "minecraft:big_dripleaf"
	// 原版 BigDripleafBlock.DELAY_UNTIL_NEXT_TILT_STATE：进入 unstable 与
	// partial 各 10 tick，进入 full 100 tick（到 full 后下一次 tick 恢复 none）。
	bigDripleafUnstableTicks = 10
	bigDripleafPartialTicks  = 10
	bigDripleafFullTicks     = 100
	// bigDripleafStateCount 是大滴水叶的状态数：facing(4) × tilt(4) × waterlogged(2)。
	bigDripleafStateCount = 32
	// bigDripleafFacingStride/bigDripleafTiltStride 是状态布局的步长：每级 facing
	// 占 8 个状态、每级 tilt 占 2 个状态（waterlogged 是最内层属性）。
	bigDripleafFacingStride = 8
	bigDripleafTiltStride   = 2
	// bigDripleafDropNudge 是完全倾斜时把实体脚部推到方块底面之下的距离。
	bigDripleafDropNudge = 0.01
	// bigDripleafEntityTiltMinY 对应 BigDripleafBlock.canEntityTilt：实体脚部
	// 高于方块 y + 0.6875 且 onGround。
	bigDripleafEntityTiltMinY = 0.6875
)

// 大滴水叶的倾斜阶段，顺序与原版 BigDripleafBlock.Tilt 一致。
const (
	bigDripleafTiltNone = iota
	bigDripleafTiltUnstable
	bigDripleafTiltPartial
	bigDripleafTiltFull
)

var bigDripleafTiltDownSoundID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.big_dripleaf.tilt_down")
	return id
})

var bigDripleafTiltUpSoundID = sync.OnceValue(func() int32 {
	id, _ := registry.StaticEntryID("minecraft:sound_event", "minecraft:block.big_dripleaf.tilt_up")
	return id
})

func bigDripleafTiltDelay(tilt int) int {
	switch tilt {
	case bigDripleafTiltUnstable:
		return bigDripleafUnstableTicks
	case bigDripleafTiltPartial:
		return bigDripleafPartialTicks
	case bigDripleafTiltFull:
		return bigDripleafFullTicks
	default:
		return 0
	}
}

// bigDripleafRangeOf 返回大滴水叶状态所属的状态区间，并校验派生倾斜阶段所需的
// 布局前提：区间正好 32 个状态，且 waterlogged 是最快属性（dry/wet 状态相邻）。
//
// 布局来源：1.21.11 数据生成器的 reports/blocks.json 中 minecraft:big_dripleaf
// 的 32 个状态按 facing(north,south,west,east) 外层 × tilt(none,unstable,
// partial,full) 中层 × waterlogged(true,false) 内层排列（状态 27661–27692，
// 默认状态 27662 = 北/无倾斜/不含水）。该方块不在 registry.BlockPropertyStates
// 中，没有属性匹配表可用，因此只能按“状态 − 区间起点”派生；前提不成立时返回
// false，调用方按不支持处理（不猜测布局）。
var r2405BigDripleafRange = sync.OnceValue(func() stateRange {
	base, ok := registry.BlockStateIDs[bigDripleafBlockName]
	if !ok {
		return stateRange{}
	}
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != bigDripleafBlockName || int(r.End-r.Start) != bigDripleafStateCount-1 {
		return stateRange{}
	}
	paired, ok := registry.BlockStateWaterloggedPair(base)
	if !ok || (paired != base+1 && paired != base-1) {
		return stateRange{}
	}
	return stateRange{min: r.Start, max: r.End, valid: true}
})

func bigDripleafRangeOf(state uint16) (registry.BlockStateRange, bool) {
	sr := r2405BigDripleafRange()
	if !sr.valid || state < sr.min || state > sr.max {
		return registry.BlockStateRange{}, false
	}
	return registry.BlockStateRange{Name: bigDripleafBlockName, Start: sr.min, End: sr.max}, true
}

// bigDripleafTiltOf 返回大滴水叶状态的倾斜阶段（0 = 无倾斜 … 3 = 完全倾斜）。
func bigDripleafTiltOf(state uint16) (int, bool) {
	r, ok := bigDripleafRangeOf(state)
	if !ok {
		return 0, false
	}
	return int(state-r.Start) % bigDripleafFacingStride / bigDripleafTiltStride, true
}

// bigDripleafStateWithTilt 返回同一 facing/waterlogged、倾斜阶段为 tilt 的状态。
// tilt 在 0–3 之间时状态偏移只在同一 facing 的 8 个状态内变化（tilt×2 +
// waterlogged 位），因此 facing 与 waterlogged 都保持不变。
func bigDripleafStateWithTilt(state uint16, tilt int) (uint16, bool) {
	current, ok := bigDripleafTiltOf(state)
	if !ok || tilt < bigDripleafTiltNone || tilt > bigDripleafTiltFull {
		return 0, false
	}
	next := uint16(int(state) + (tilt-current)*bigDripleafTiltStride)
	if got, ok := bigDripleafTiltOf(next); !ok || got != tilt {
		return 0, false
	}
	if registry.BlockStateWaterlogged(next) != registry.BlockStateWaterlogged(state) {
		return 0, false
	}
	return next, true
}

// bigDripleafCellOf 返回实体脚部所在的方块坐标。
func bigDripleafCellOf(x, y, z float64) [3]int {
	return [3]int{int(math.Floor(x)), int(math.Floor(y)), int(math.Floor(z))}
}

// bigDripleafStateFor 按 facing 序号（north,south,west,east）、tilt 与
// waterlogged 构造状态。
func bigDripleafStateFor(base uint16, facing, tilt int, waterlogged bool) (uint16, bool) {
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != bigDripleafBlockName || int(r.End-r.Start) != bigDripleafStateCount-1 {
		return 0, false
	}
	if facing < 0 || facing > 3 || tilt < bigDripleafTiltNone || tilt > bigDripleafTiltFull {
		return 0, false
	}
	offset := facing*bigDripleafFacingStride + tilt*bigDripleafTiltStride
	if !waterlogged {
		offset++
	}
	state := r.Start + uint16(offset)
	if got, ok := bigDripleafTiltOf(state); !ok || got != tilt {
		return 0, false
	}
	if registry.BlockStateWaterlogged(state) != waterlogged {
		return 0, false
	}
	return state, true
}

func bigDripleafFacingIndexOf(state uint16) (int, bool) {
	r, ok := bigDripleafRangeOf(state)
	if !ok {
		return 0, false
	}
	return int(state-r.Start) / bigDripleafFacingStride, true
}

func bigDripleafStemStateFor(base uint16, facing int, waterlogged bool) (uint16, bool) {
	r, ok := registry.BlockStateRangeOf(base)
	if !ok || r.Name != bigDripleafStemBlockName || int(r.End-r.Start) != 7 {
		return 0, false
	}
	if facing < 0 || facing > 3 {
		return 0, false
	}
	offset := facing * 2
	if !waterlogged {
		offset++
	}
	state := r.Start + uint16(offset)
	if registry.BlockStateWaterlogged(state) != waterlogged {
		return 0, false
	}
	return state, true
}

func bigDripleafFacingIndexFromDir(dir string) (int, bool) {
	switch dir {
	case "north":
		return 0, true
	case "south":
		return 1, true
	case "west":
		return 2, true
	case "east":
		return 3, true
	}
	return 0, false
}

// bigDripleafCanEntityTilt 对应 BigDripleafBlock.canEntityTilt：实体必须
// onGround 且脚部高于方块 y + 0.6875。
func bigDripleafPlayerCanTilt(player *session, x, y, z float64, cell [3]int) bool {
	return bigDripleafCellOf(x, y, z) == cell &&
		y > float64(cell[1])+bigDripleafEntityTiltMinY && player.playerOnGround()
}

func (s *Server) triggerBigDripleafTilt(dim world.Dimension, cell [3]int) {
	w := s.worldFor(dim)
	if w == nil {
		return
	}
	state := w.BlockAtNoLoad(cell[0], cell[1], cell[2])
	tilt, ok := bigDripleafTiltOf(state)
	if !ok || tilt != bigDripleafTiltNone {
		return
	}
	if s.bestNeighborSignal(w, cell) > 0 {
		return
	}
	s.setBigDripleafTilt(w, dim, cell, state, bigDripleafTiltUnstable, false)
}

// tickBigDripleaf 近似原版 entityInside 触发：站在叶面上（onGround 且脚部
// 高于 11/16）且无红石信号时进入 UNSTABLE。
func (s *Server) tickBigDripleaf(players []*session) {
	for _, player := range players {
		if !player.isJoined() || player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		x, y, z, _, _ := player.playerPosition()
		cell := bigDripleafCellOf(x, y, z)
		if !bigDripleafPlayerCanTilt(player, x, y, z, cell) {
			continue
		}
		s.triggerBigDripleafTilt(player.dimensionID(), cell)
	}
	type mobCell struct {
		dim  world.Dimension
		cell [3]int
	}
	var cellsBuf [32]mobCell
	cells := cellsBuf[:0]
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m.Dead {
			continue
		}
		cell := bigDripleafCellOf(m.X, m.Y, m.Z)
		if m.Y > float64(cell[1])+bigDripleafEntityTiltMinY {
			cells = append(cells, mobCell{dim: m.Dim, cell: cell})
		}
	}
	s.entityMu.Unlock()
	for _, mc := range cells {
		s.triggerBigDripleafTilt(mc.dim, mc.cell)
	}
}

func (s *Server) playBigDripleafTiltSound(dim world.Dimension, pos [3]int, soundID int32) {
	if soundID == 0 {
		return
	}
	pitch := float32(0.8 + s.nextRandomFloat24()*0.4)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], soundID, 1, pitch)
}

// setBigDripleafTilt 对应 BigDripleafBlock.setTiltAndScheduleTick。
func (s *Server) setBigDripleafTilt(w *world.World, dim world.Dimension, pos [3]int, state uint16, target int, playSound bool) {
	next, ok := bigDripleafStateWithTilt(state, target)
	if !ok || !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	if playSound {
		s.playBigDripleafTiltSound(dim, pos, bigDripleafTiltDownSoundID())
	}
	if target == bigDripleafTiltFull {
		s.dropEntitiesIntoBigDripleaf(dim, pos)
	}
	if delay := bigDripleafTiltDelay(target); delay > 0 {
		s.scheduleRedstoneTick(dim, pos, delay)
	}
}

// resetBigDripleafTilt 对应 BigDripleafBlock.resetTilt：恢复 none 并播放
// tilt_up 音效（仅实际改变状态时）。
func (s *Server) resetBigDripleafTilt(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	tilt, ok := bigDripleafTiltOf(state)
	if !ok || tilt == bigDripleafTiltNone {
		return
	}
	next, ok := bigDripleafStateWithTilt(state, bigDripleafTiltNone)
	if !ok || !w.SetBlockLoaded(pos[0], pos[1], pos[2], next) {
		return
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(next))
	s.playBigDripleafTiltSound(dim, pos, bigDripleafTiltUpSoundID())
}

// tickBigDripleafAt 结算原版 BigDripleafBlock.tick：有红石信号时复位；
// UNSTABLE → PARTIAL（10 tick）、PARTIAL → FULL（100 tick）、FULL → NONE。
func (s *Server) tickBigDripleafAt(w *world.World, dim world.Dimension, pos [3]int, state uint16) {
	tilt, ok := bigDripleafTiltOf(state)
	if !ok {
		return
	}
	if s.bestNeighborSignal(w, pos) > 0 {
		s.resetBigDripleafTilt(w, dim, pos, state)
		return
	}
	switch tilt {
	case bigDripleafTiltUnstable:
		s.setBigDripleafTilt(w, dim, pos, state, bigDripleafTiltPartial, true)
	case bigDripleafTiltPartial:
		s.setBigDripleafTilt(w, dim, pos, state, bigDripleafTiltFull, true)
	case bigDripleafTiltFull:
		s.resetBigDripleafTilt(w, dim, pos, state)
	}
}

// applyBigDripleafBoneMeal 对应 BigDripleafBlock.performBonemeal：上方可替换时
// 当前叶片变为茎，并在上方生成新的大滴水叶（保留 facing/waterlogged）。
func (s *Server) applyBigDripleafBoneMeal(w *world.World, dim world.Dimension, pos [3]int, state uint16) bool {
	facing, ok := bigDripleafFacingIndexOf(state)
	if !ok {
		return false
	}
	aboveY := pos[1] + 1
	if _, ok := world.SectionIndex(aboveY); !ok {
		return false
	}
	above := w.BlockAtNoLoad(pos[0], aboveY, pos[2])
	aboveName, _ := registry.BlockNameByState(above)
	if above != world.AirBlock && !isWaterState(above) && aboveName != "minecraft:small_dripleaf" {
		return false
	}
	waterlogged := registry.BlockStateWaterlogged(state)
	stemBase, ok := registry.BlockStateIDs[bigDripleafStemBlockName]
	if !ok {
		return false
	}
	stemState, ok := bigDripleafStemStateFor(stemBase, facing, waterlogged)
	if !ok {
		return false
	}
	leafBase, ok := registry.BlockStateIDs[bigDripleafBlockName]
	if !ok {
		return false
	}
	leafState, ok := bigDripleafStateFor(leafBase, facing, bigDripleafTiltNone, isWaterState(above))
	if !ok {
		return false
	}
	if !w.SetBlockLoaded(pos[0], pos[1], pos[2], stemState) ||
		!w.SetBlockLoaded(pos[0], aboveY, pos[2], leafState) {
		return false
	}
	s.broadcastBlockUpdate(dim, pos[0], pos[1], pos[2], int32(stemState))
	s.broadcastBlockUpdate(dim, pos[0], aboveY, pos[2], int32(leafState))
	s.broadcastWorldEvent(dim, pos, boneMealGrowthEvent, 15)
	s.playFarmSound(dim, pos[0], pos[1], pos[2], s.soundBoneMealUse, 1, 1)
	return true
}

// dropEntitiesIntoBigDripleaf 把站在完全倾斜的大滴水叶上的玩家与生物下推到
// 方块底面之下。原版靠碰撞形状（完全倾斜后叶面几乎贴地）让实体自然下落；
// gmcs 没有该方块的碰撞盒，只能用位置下推近似“叶面不再提供支撑”。
// 仅由计划刻路径调用。
func (s *Server) dropEntitiesIntoBigDripleaf(dim world.Dimension, pos [3]int) {
	targetY := float64(pos[1]) - bigDripleafDropNudge
	for _, player := range s.playerSnapshot() {
		if !player.isJoined() || player.dimensionID() != dim {
			continue
		}
		if player.gameModeID() == uint8(config.GameModeSpectator) {
			continue
		}
		x, y, z, yaw, pitch := player.playerPosition()
		if bigDripleafCellOf(x, y, z) != pos {
			continue
		}
		player.setPlayerPosition(x, targetY, z, yaw, pitch)
		player.resyncPosition()
	}
	type droppedMob struct {
		packet []byte
		x, z   float64
	}
	var moves []droppedMob
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m.Dim != dim || m.Dead {
			continue
		}
		if bigDripleafCellOf(m.X, m.Y, m.Z) != pos {
			continue
		}
		m.Y = targetY
		moves = append(moves, droppedMob{
			packet: protocol.EncodeEntityPositionSync(m.ID, m.X, m.Y, m.Z, 0, 0, 0, m.Yaw, m.Pitch, true),
			x:      m.X,
			z:      m.Z,
		})
	}
	s.entityMu.Unlock()
	for _, move := range moves {
		s.writeToNearbyPlayers(move.packet, dim, move.x, move.z, nil)
	}
}

// ---------------------------------------------------------------------------
// 信标（原版 BeaconBlockEntity 的基座判定、激活与效果施加）
// ---------------------------------------------------------------------------
//
// 已实现：铁/金/钻石/绿宝石/下界合金块基座（1–4 层）、天空可见判定、支付物品
// （铁锭/金锭/钻石/绿宝石/下界合金锭）扣除与激活、窗口效果选择（主效果按基座
// 层数解锁，4 层可选副效果含再生，见 beaconPacketSelection）、每 80 tick 向范围
// 内玩家施加所选效果。
//
// 近似与已知限制（在当前的代码约束内无法与原版一致）：
//   - 原版只在 GUI 的“确认”按钮时扣除支付物品并写入效果；本实现保留“支付
//     物品进入支付槽即扣 1 并激活”的既有近似（该路径的效果为未选择状态）。
//     效果选择走 1.21.11 的 Set Beacon Effect（0x33，主/副效果各为 Prefixed
//     Optional VarInt，见 handleSetBeaconEffect）：支付槽内仍有支付物品时扣 1，
//     支付槽为空时只有该信标已激活（支付物品已在放入时扣除）才接受本次选择。
//     1.21.11 客户端不再发送 Container Button Click，因此不使用按钮包。
//   - 效果选择不随区块持久化：激活状态与选择只保存在内存（world.BlockEntity
//     没有原版的 primary_effect / secondary_effect 字段），重启后需要重新放入
//     支付物品。
//   - 天空可见判定用 TopBlock（该列最高非空气方块）近似原版 canSeeSky 的
//     MOTION_BLOCKING 高度图：火把/草等不阻挡运动的方块会被判为遮挡。
//   - 信标登记进容器定义表以复用窗口/持久化/破坏掉落路径；漏斗路径在
//     acquireTransferTarget 中显式排除信标（原版信标不是 Container），
//     比较器仍可读出支付槽填充度（原版信标同样不支持）。
//   - 客户端光束渲染不做验证（需要真实客户端）。

const (
	// beaconBlockName 是信标的方块名。
	beaconBlockName = "minecraft:beacon"
	// beaconPaymentSlot 是支付物品所在槽位（原版 BeaconMenu 只有这 1 个槽位）。
	beaconPaymentSlot = 0
	// beaconSlotLimit 是支付槽的堆叠上限（原版 BeaconMenu 支付槽 getMaxStackSize）。
	beaconSlotLimit = 1
	// beaconMaxLevel 是信标基座的最大层数（原版 4 层，底层 9×9）。
	beaconMaxLevel = 4
	// beaconEffectInterval 是重新施加效果的周期（原版 80 tick = 4 秒）。
	beaconEffectInterval = 80
)

// beaconBaseBlockNames 是原版 BlockTags.BEACON_BASE_BLOCKS：铁块/金块/钻石块/
// 绿宝石块/下界合金块。
var beaconBaseBlockNames = [...]string{
	"minecraft:iron_block",
	"minecraft:gold_block",
	"minecraft:diamond_block",
	"minecraft:emerald_block",
	"minecraft:netherite_block",
}

// beaconPaymentItemNames 是原版 ItemTags.BEACON_PAYMENT_ITEMS：铁锭/金锭/钻石/
// 绿宝石/下界合金锭。
var beaconPaymentItemNames = [...]string{
	"minecraft:iron_ingot",
	"minecraft:gold_ingot",
	"minecraft:diamond",
	"minecraft:emerald",
	"minecraft:netherite_ingot",
}

// beaconEffect 是一个要施加的效果及其等级（amplifier 0 = I 级）。
type beaconEffect struct {
	id        int32
	amplifier int32
}

// beaconSelection 是信标窗口选择的效果：primary 为主效果，secondary 为副效果
// （仅 4 层基座可选）。hasPrimary/hasSecondary 为 false 时表示尚未选择——注册表
// 中 minecraft:speed 的同步 ID 就是 0，不能用 0 作“未选择”的哨兵值。零值等于
// “未选择”，此时按 beaconEffectLevels 施加默认集合。
type beaconSelection struct {
	primary      int32
	secondary    int32
	hasPrimary   bool
	hasSecondary bool
}

// effects 返回该选择实际施加的效果；未选择主效果时返回 nil（调用方回退到
// beaconEffectLevels 的默认集合）。主/副效果相同时按原版提升主效果等级。
func (sel beaconSelection) effects() []beaconEffect {
	if !sel.hasPrimary {
		return nil
	}
	primaryAmplifier := int32(0)
	if sel.hasSecondary && sel.secondary == sel.primary {
		primaryAmplifier = 1
	}
	effects := []beaconEffect{{id: sel.primary, amplifier: primaryAmplifier}}
	if sel.hasSecondary && sel.secondary != sel.primary {
		effects = append(effects, beaconEffect{id: sel.secondary})
	}
	return effects
}

// beaconEffectOption 是一个可选效果及其所需基座层数。
type beaconEffectOption struct {
	effect int32
	// tier 是解锁该效果所需的最低基座层数（原版 GUI 按层数解锁）。
	tier int
}

// beaconPrimaryOptions 是主效果按钮（ID 0..4）对应的效果，顺序即按钮 ID 顺序。
// 等级解锁规则对应原版 GUI：速度/急迫 1 层，抗性/跳跃提升 2 层，力量 3 层。
var beaconPrimaryOptions = [...]beaconEffectOption{
	{registry.MobEffectSpeed, 1},
	{registry.MobEffectHaste, 1},
	{registry.MobEffectResistance, 2},
	{registry.MobEffectJumpBoost, 2},
	{registry.MobEffectStrength, 3},
}

// beaconSecondaryOptions 是副效果可选列表：原版副效果只在 4 层基座解锁，
// 且额外可选再生。
var beaconSecondaryOptions = [...]beaconEffectOption{
	{registry.MobEffectSpeed, beaconMaxLevel},
	{registry.MobEffectHaste, beaconMaxLevel},
	{registry.MobEffectResistance, beaconMaxLevel},
	{registry.MobEffectJumpBoost, beaconMaxLevel},
	{registry.MobEffectStrength, beaconMaxLevel},
	{registry.MobEffectRegeneration, beaconMaxLevel},
}

// beaconEffectLevels 按基座等级（下标 = 层数 - 1）保存未选择效果时施加的默认
// 效果集合：L1 速度/急迫、L2 增加抗性/跳跃提升、L3 增加力量、L4 与 L3 相同
// （原版只有玩家选择后才会施加再生与副效果，见 beaconSelection）。
var beaconEffectLevels = [beaconMaxLevel][]beaconEffect{
	{{id: registry.MobEffectSpeed}, {id: registry.MobEffectHaste}},
	{{id: registry.MobEffectSpeed}, {id: registry.MobEffectHaste}, {id: registry.MobEffectResistance}, {id: registry.MobEffectJumpBoost}},
	{{id: registry.MobEffectSpeed}, {id: registry.MobEffectHaste}, {id: registry.MobEffectResistance}, {id: registry.MobEffectJumpBoost}, {id: registry.MobEffectStrength}},
	{{id: registry.MobEffectSpeed}, {id: registry.MobEffectHaste}, {id: registry.MobEffectResistance}, {id: registry.MobEffectJumpBoost}, {id: registry.MobEffectStrength}},
}

// beaconBaseStateTable 是按方块状态 ID 索引的“信标基座方块”查找表
// （基座判定每层最多 81 格，逐格比较方块名开销太大）。
var beaconBaseStateTable = sync.OnceValue(func() []bool {
	maxState := uint16(0)
	ranges := make([]registry.BlockStateRange, 0, len(beaconBaseBlockNames))
	for _, name := range beaconBaseBlockNames {
		defaultState, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(defaultState)
		if !ok {
			continue
		}
		ranges = append(ranges, r)
		if r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]bool, int(maxState)+1)
	for _, r := range ranges {
		for state := int(r.Start); state <= int(r.End); state++ {
			table[state] = true
		}
	}
	return table
})

// isBeaconBaseState 报告方块状态是否属于信标基座方块。
func isBeaconBaseState(state uint16) bool {
	table := beaconBaseStateTable()
	return int(state) < len(table) && table[state]
}

var r2106BeaconStateID = sync.OnceValue(func() struct {
	id uint16
	ok bool
} {
	id, ok := registry.BlockStateIDs[beaconBlockName]
	return struct {
		id uint16
		ok bool
	}{id: id, ok: ok}
})

// isBeaconState 报告方块状态是否为信标。
func isBeaconState(state uint16) bool {
	entry := r2106BeaconStateID()
	return entry.ok && state == entry.id
}

// isBeaconPaymentItem 报告物品是否为信标支付物品。
func isBeaconPaymentItem(stack item.Stack) bool {
	if stack.IsEmpty() {
		return false
	}
	name, ok := registry.ItemName(stack.ItemID)
	if !ok {
		return false
	}
	for _, payment := range beaconPaymentItemNames {
		if name == payment {
			return true
		}
	}
	return false
}

// beaconBaseLevel 返回信标下方有效基座层数（0–4），对应原版
// BeaconBlockEntity.updateBase：第 k 层位于信标下方 k 格，覆盖以信标为中心
// (2k+1)² 的范围，该层全部为 BEACON_BASE_BLOCKS 方块才计入；遇到第一个不完整
// 的层即结束统计（上层不会再被检查）。
func beaconBaseLevel(w *world.World, x, y, z int) int {
	if w == nil {
		return 0
	}
	levels := 0
	for k := 1; k <= beaconMaxLevel; k++ {
		layerY := y - k
		if _, ok := world.SectionIndex(layerY); !ok {
			break
		}
		complete := true
		for dx := -k; dx <= k && complete; dx++ {
			for dz := -k; dz <= k; dz++ {
				if !isBeaconBaseState(w.BlockAtNoLoad(x+dx, layerY, z+dz)) {
					complete = false
					break
				}
			}
		}
		if !complete {
			break
		}
		levels = k
	}
	return levels
}

// beaconSkyOpen 报告信标上方该列是否可以看见天空（近似，见文件段首说明）。
func beaconSkyOpen(w *world.World, x, y, z int) bool {
	if w == nil {
		return false
	}
	_, top, ok := w.TopBlock(x, z)
	if !ok {
		return false
	}
	// TopBlock 含信标本体：top == y 表示信标上方没有其他方块。
	return top <= y
}

// beaconActiveLevels 返回信标当前生效的基座层数：基座无效或天空被遮挡时返回
// false（对应原版信标停止施加效果；激活状态保留，修好后继续生效）。
func beaconActiveLevels(w *world.World, x, y, z int) (int, bool) {
	levels := beaconBaseLevel(w, x, y, z)
	if levels == 0 || !beaconSkyOpen(w, x, y, z) {
		return 0, false
	}
	return levels, true
}

// beaconEffectRange 返回效果作用半径（原版 BeaconBlockEntity.applyEffects 的
// levels*10+10 格）。
func beaconEffectRange(levels int) float64 {
	return float64(levels*10 + 10)
}

// beaconEffectDuration 返回效果时长（tick；原版 (9+levels*2)*20）。
func beaconEffectDuration(levels int) int32 {
	return int32((9 + levels*2) * 20)
}

// registerBeacon 把 (x, y, z) 处的信标登记为已激活（未选择效果：按基座等级
// 施加 beaconEffectLevels 的全部解锁效果）。该位置当前不是信标方块时返回 false。
func (s *Server) registerBeacon(dim world.Dimension, x, y, z int) bool {
	return s.storeBeacon(dim, x, y, z, beaconSelection{})
}

// storeBeacon 记录信标的效果选择并登记为已激活。该位置当前不是信标方块时
// 返回 false。
func (s *Server) storeBeacon(dim world.Dimension, x, y, z int, selection beaconSelection) bool {
	w := s.worldFor(dim)
	if w == nil || !w.ChunkLoaded(x, z) || !isBeaconState(w.BlockAtNoLoad(x, y, z)) {
		return false
	}
	key := containerKey{dim: dim, x: x, y: y, z: z}
	s.beaconMu.Lock()
	s.beacons[key] = selection
	s.beaconMu.Unlock()
	return true
}

// beaconSelectionAt 返回已激活信标的效果选择；第二个返回值报告该信标是否已激活。
func (s *Server) beaconSelectionAt(key containerKey) (beaconSelection, bool) {
	s.beaconMu.Lock()
	selection, ok := s.beacons[key]
	s.beaconMu.Unlock()
	return selection, ok
}

// beaconSnapshot 复制已激活信标及其效果选择，供 tick 在锁外处理。
func (s *Server) beaconSnapshot() map[containerKey]beaconSelection {
	s.beaconMu.Lock()
	snapshot := make(map[containerKey]beaconSelection, len(s.beacons))
	for key, selection := range s.beacons {
		snapshot[key] = selection
	}
	s.beaconMu.Unlock()
	return snapshot
}

// unregisterBeacon 移除已激活信标（方块被破坏/替换时）。
func (s *Server) unregisterBeacon(key containerKey) {
	s.beaconMu.Lock()
	delete(s.beacons, key)
	s.beaconMu.Unlock()
}

// applyBeaconEffects 向信标范围内的玩家施加该基座等级解锁的全部效果（未选择
// 效果时的默认行为）。范围对应原版 applyEffects 的 AABB：水平与向下各
// 10+10×层数 格，向上不限制（原版向上扩展到建筑高度）。ambient=true 对应原版
// 信标效果的环境标记。
func (s *Server) applyBeaconEffects(players []*session, dim world.Dimension, pos [3]int, levels int) {
	if levels <= 0 || levels > beaconMaxLevel {
		return
	}
	s.applyBeaconEffectList(players, dim, pos, levels, beaconEffectLevels[levels-1])
}

// applyBeaconEffectList 向信标范围内的玩家施加 effects（范围与时长同
// applyBeaconEffects）。调用方保证 levels 在 1–beaconMaxLevel 之间。
func (s *Server) applyBeaconEffectList(players []*session, dim world.Dimension, pos [3]int, levels int, effects []beaconEffect) {
	radius := beaconEffectRange(levels)
	duration := beaconEffectDuration(levels)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() || player.dimensionID() != dim {
			continue
		}
		x, y, z, _, _ := player.playerPosition()
		if math.Abs(x-float64(pos[0])) > radius || math.Abs(z-float64(pos[2])) > radius {
			continue
		}
		if y < float64(pos[1])-radius {
			continue
		}
		for _, effect := range effects {
			if packet := player.applyEffect(effect.id, duration, effect.amplifier, true); packet != nil {
				player.tryWrite(packet)
			}
		}
	}
}

// activateBeaconFromSlot 处理“支付物品进入信标支付槽”：扣除 1 个支付物品并注册
// 激活状态（近似原版 GUI 确认按钮，见文件段首说明）。效果由 80 tick 周期施加，
// 与原版一样最多等 4 秒生效。基座无效或天空被遮挡时不扣除也不激活（原版的确认
// 按钮同样只在基座有效时可用）。此路径写入的是“未选择效果”的激活状态，效果选择
// 由 handleSetBeaconEffect 负责。由会话读循环在窗口点击后调用。
func (s *Server) activateBeaconFromSlot(player *session, container *containerState) {
	if player == nil || container == nil || container.def == nil || !container.def.IsBeacon {
		return
	}
	dim, pos := container.dim, container.pos
	w := s.worldFor(dim)
	if _, ok := beaconActiveLevels(w, pos[0], pos[1], pos[2]); !ok {
		return
	}
	if !s.consumeBeaconPayment(player, container) {
		return
	}
	s.registerBeacon(dim, pos[0], pos[1], pos[2])
}

// consumeBeaconPayment 从支付槽扣除 1 个支付物品并同步给窗口观察者；槽内不是
// 支付物品时返回 false 且不做任何修改。
func (s *Server) consumeBeaconPayment(player *session, container *containerState) bool {
	container.mu.Lock()
	if beaconPaymentSlot >= len(container.slots) {
		container.mu.Unlock()
		return false
	}
	slot := container.slots[beaconPaymentSlot]
	if !isBeaconPaymentItem(slot) {
		container.mu.Unlock()
		return false
	}
	remaining := slot
	remaining.Count--
	if remaining.Count <= 0 {
		remaining = item.Empty()
	}
	container.slots[beaconPaymentSlot] = remaining
	container.mu.Unlock()
	s.flushContainer(container)
	player.windowState++
	player.tryWrite(protocol.EncodeSetContainerSlot(player.windowID, player.windowState, int16(beaconPaymentSlot), remaining.AppendSlot(nil)))
	s.broadcastContainerSlot(container, beaconPaymentSlot, remaining, player)
	return true
}

// handleSetBeaconEffect 处理 Set Beacon Effect（0x33）包：校验窗口、基座与
// 效果组合后写入选择并扣除支付物品。由会话读循环调用。
//
// 规则（原版 BeaconMenu 确认按钮的语义，结合本实现的支付近似——见文件段首
// 说明）：
//   - 只在信标窗口打开、方块仍是信标且在交互距离内、基座有效（1–4 层 + 天空
//     可见）时生效；
//   - 主效果必须非空且在该基座层数解锁；副效果需要 4 层，可选主效果之一或再生；
//   - 支付槽内仍有支付物品时扣 1 个；支付槽为空时只有该信标已激活（支付物品
//     已在放入时扣除）才接受本次选择，否则拒绝。
func (s *Server) handleSetBeaconEffect(player *session, primary int32, hasPrimary bool, secondary int32, hasSecondary bool) {
	if player == nil {
		return
	}
	container := player.connContainer()
	if container == nil || container.def == nil || !container.def.IsBeacon {
		return
	}
	if !s.containerStillValid(player, container) {
		return
	}
	dim, pos := container.dim, container.pos
	levels, ok := beaconActiveLevels(s.worldFor(dim), pos[0], pos[1], pos[2])
	if !ok {
		return
	}
	selection, ok := beaconPacketSelection(primary, hasPrimary, secondary, hasSecondary, levels)
	if !ok {
		return
	}
	// 包内容合法后才扣物品，不得因为无效效果消耗支付物品。
	key := containerKey{dim: dim, x: pos[0], y: pos[1], z: pos[2]}
	_, activated := s.beaconSelectionAt(key)
	consumed := s.consumeBeaconPayment(player, container)
	if !consumed && !activated {
		return
	}
	s.storeBeacon(dim, pos[0], pos[1], pos[2], selection)
}

// beaconPacketSelection 按基座层数校验 Set Beacon Effect 包里的效果并转换为
// 内部选择。主效果为空、效果未解锁、副效果未解锁或副效果不在允许列表时返回
// false 且不改变已有选择。
func beaconPacketSelection(primary int32, hasPrimary bool, secondary int32, hasSecondary bool, levels int) (beaconSelection, bool) {
	if !hasPrimary || !beaconEffectUnlocked(beaconPrimaryOptions[:], primary, levels) {
		return beaconSelection{}, false
	}
	selection := beaconSelection{primary: primary, hasPrimary: true}
	if !hasSecondary {
		return selection, true
	}
	if levels < beaconMaxLevel || !beaconEffectUnlocked(beaconSecondaryOptions[:], secondary, levels) {
		return beaconSelection{}, false
	}
	selection.secondary = secondary
	selection.hasSecondary = true
	return selection, true
}

// beaconEffectUnlocked 报告 effect 是否在 options 中且基座层数满足其解锁条件。
func beaconEffectUnlocked(options []beaconEffectOption, effect int32, levels int) bool {
	for _, option := range options {
		if option.effect == effect {
			return levels >= option.tier
		}
	}
	return false
}

// tickBeacons 每 beaconEffectInterval tick 向已激活信标范围内的玩家重新施加效果
// （原版 BeaconBlockEntity.tick 的 80 tick 周期）：有选择时只施加所选效果，未选择
// 时施加该等级的默认效果集合。区块未加载时保留激活状态并跳过；方块已被破坏/
// 替换时移除激活状态。
func (s *Server) tickBeacons(players []*session) {
	if len(players) == 0 || s.gameTicks.Load()%beaconEffectInterval != 0 {
		return
	}
	for key, selection := range s.beaconSnapshot() {
		w := s.worldFor(key.dim)
		if w == nil || !w.ChunkLoaded(key.x, key.z) {
			continue
		}
		if !isBeaconState(w.BlockAtNoLoad(key.x, key.y, key.z)) {
			s.unregisterBeacon(key)
			continue
		}
		levels, ok := beaconActiveLevels(w, key.x, key.y, key.z)
		if !ok {
			continue
		}
		pos := [3]int{key.x, key.y, key.z}
		if effects := selection.effects(); effects != nil {
			s.applyBeaconEffectList(players, key.dim, pos, levels, effects)
			continue
		}
		s.applyBeaconEffects(players, key.dim, pos, levels)
	}
}

// ---------------------------------------------------------------------------
// 潮涌核心（conduit）
// ---------------------------------------------------------------------------

// 潮涌核心（minecraft:conduit）的激活、给玩家上效果与攻击敌对生物。
//
// 行为范围（与原版 ConduitBlock / ConduitBlockEntity 对应的部分）：
//   - 框架：导管所在 3×3×3 外壳中的海晶石家族方块（prismarine、
//     prismarine_bricks、dark_prismarine、sea_lantern，即原版
//     minecraft:conduit_frame 方块标签的成员），外壳共 26 格；
//   - 激活：导管方块处于水中（waterlogged）且框架至少 16 格；
//   - 框架档位：16–22 格为第 1 档，23 格起为第 2 档（每 7 格升一档）；
//     效果半径第 1 档 32 格，每升一档 +16 格；
//   - 效果：每 conduitTickInterval 为半径内的玩家刷新潮涌能量
//     （水下呼吸 / 夜视 / 挖掘加速，见 effects.go 的 applyConduitPower）；
//   - 攻击：框架填满时每 conduitTickInterval 攻击 8 格内的敌对生物，
//     每次 4 点魔法伤害。
//
// 与原版/本功能规格的已知差异（均在对应位置标注）：
//   - 原版完整框架为 42 格，比一个 3×3×3 外壳的 26 格更大；本实现只覆盖外壳，
//     因此“外壳填满（26 格）”即视为完整框架、也是攻击阈值。原版框架的精确
//     格数、外壳之外多出的位置，以及各档位半径的官方常量均未在本机与官方
//     源码核对（数值按公开资料取近似）。
//   - 原版只下发潮涌能量一个效果，它的水下呼吸/夜视/挖掘加速由客户端派生；
//     gmcs 这三项在服务端各自按独立效果 ID 结算，因此这里同时下发三个子效果
//     （已知差异：客户端会多显示 3 个效果图标）。
//   - 攻击目标只按“敌对生物 + 距离”筛选；原版是否额外要求目标接触水未核对。
//   - 客户端表现（方块激活粒子、音效、攻击射线）不实现，也不验证。

const (
	// conduitBlockName 是潮涌核心的方块名（方块实体类型同名）。
	conduitBlockName = "minecraft:conduit"
	// conduitTickInterval 是效果刷新与攻击结算的间隔（tick，2 秒）。
	conduitTickInterval = 40
	// conduitPowerDuration 是每次下发的效果持续时间（tick）：每 40 tick 刷新
	// 260 tick，留出余量后才自然消失（原版刷新节奏相同）。
	conduitPowerDuration = 260
	// conduitFrameMinBlocks 是激活所需的最少框架方块数。
	conduitFrameMinBlocks = 16
	// conduitFrameFullBlocks 是 3×3×3 外壳的格数，也是攻击所需的最少框架方块数。
	conduitFrameFullBlocks = 26
	// conduitBlocksPerRangeStep 是效果半径每提升一档所需的额外框架方块数。
	conduitBlocksPerRangeStep = 7
	// conduitMinEffectRange 是第 1 档框架的效果半径（方块）。
	conduitMinEffectRange = 32
	// conduitEffectRangeStep 是每升一档增加的效果半径（方块）。
	conduitEffectRangeStep = 16
	// conduitAttackRange 是满框架时的攻击半径（方块）。
	conduitAttackRange = 8
	// conduitAttackDamage 是每次攻击的伤害（4 点 = 2 颗心）。
	conduitAttackDamage = 4
)

// conduitFrameNames 是原版 minecraft:conduit_frame 方块标签的成员。
// registry 目前没有收录方块标签数据（BlockTagContains 对该标签返回 false），
// 因此在此按方块名列出。
var conduitFrameNames = [...]string{
	"minecraft:prismarine",
	"minecraft:prismarine_bricks",
	"minecraft:dark_prismarine",
	"minecraft:sea_lantern",
}

// conduitFrameOffsets 是 3×3×3 外壳的 26 个偏移：除导管自身外的全部位置
// （含与导管正交相邻的 6 个面位，均按原版视为框架位）。
var conduitFrameOffsets = func() [conduitFrameFullBlocks][3]int {
	var offsets [conduitFrameFullBlocks][3]int
	index := 0
	for dx := -1; dx <= 1; dx++ {
		for dy := -1; dy <= 1; dy++ {
			for dz := -1; dz <= 1; dz++ {
				if dx == 0 && dy == 0 && dz == 0 {
					continue
				}
				offsets[index] = [3]int{dx, dy, dz}
				index++
			}
		}
	}
	return offsets
}()

// conduitStates 是潮涌核心的全部方块状态（干燥与浸水）。潮涌核心只有
// waterlogged 一个属性，因此状态恰好两个，且登记在 dry/wet 配对表而不在
// BlockPropertyStates 中（registry.IsPropertyBlockState 对它返回 false）。
// 这里预先解析成两个状态 ID：40 tick 的扫描路径用 O(1) 相等判定，
// 避免对每个方块状态做方块名二分查找。
var conduitStates = sync.OnceValue(func() [2]uint16 {
	defaultState, ok := registry.BlockStateIDs[conduitBlockName]
	if !ok {
		return [2]uint16{}
	}
	states := [2]uint16{defaultState, defaultState}
	for index, wet := range []bool{false, true} {
		if state, ok := registry.WaterloggedState(defaultState, wet); ok {
			states[index] = state
		}
	}
	return states
})

// isConduitState 报告方块状态是否为潮涌核心。
func isConduitState(state uint16) bool {
	states := conduitStates()
	return state == states[0] || state == states[1]
}

var r2106ConduitFrameTable = sync.OnceValue(func() []bool {
	frameNames := []string{
		"minecraft:prismarine",
		"minecraft:prismarine_bricks",
		"minecraft:dark_prismarine",
		"minecraft:sea_lantern",
	}
	maxState := uint16(0)
	ranges := make([]registry.BlockStateRange, 0, len(frameNames))
	for _, name := range frameNames {
		defaultState, ok := registry.BlockStateIDs[name]
		if !ok {
			continue
		}
		r, ok := registry.BlockStateRangeOf(defaultState)
		if !ok {
			continue
		}
		ranges = append(ranges, r)
		if r.End > maxState {
			maxState = r.End
		}
	}
	table := make([]bool, int(maxState)+1)
	for _, r := range ranges {
		for state := int(r.Start); state <= int(r.End); state++ {
			table[state] = true
		}
	}
	return table
})

// isConduitFrameState 报告方块状态是否为合法的潮涌核心框架方块。
func isConduitFrameState(state uint16) bool {
	table := r2106ConduitFrameTable()
	return int(state) < len(table) && table[state]
}

// conduitFrameBlocks 返回 (x, y, z) 处导管周围的框架方块数（0..26）。
// 只读取已加载区块（未加载的邻居按空气处理，不会触发区块加载）。
func (s *Server) conduitFrameBlocks(w *world.World, x, y, z int) int {
	count := 0
	for _, offset := range conduitFrameOffsets {
		if isConduitFrameState(w.BlockAtNoLoad(x+offset[0], y+offset[1], z+offset[2])) {
			count++
		}
	}
	return count
}

// conduitFrameLevel 返回框架档位：0 表示未激活（框架不足 16 格）；1 表示刚
// 激活（16–20 格），此后每 conduitBlocksPerRangeStep 格升一档。
func conduitFrameLevel(count int) int {
	if count < conduitFrameMinBlocks {
		return 0
	}
	return (count-conduitFrameMinBlocks)/conduitBlocksPerRangeStep + 1
}

// conduitEffectRange 返回框架档位对应的效果半径（方块）；未激活返回 0。
func conduitEffectRange(level int) int {
	if level <= 0 {
		return 0
	}
	return conduitMinEffectRange + (level-1)*conduitEffectRangeStep
}

// conduitInRange 报告坐标 (px, py, pz) 是否在以 (x, y, z) 处方块为中心、
// 半径 radius 的立方盒内：原版用 AABB.inflate(range) 的方形判定，因此三个轴
// 的容差都是 radius+0.5。
func conduitInRange(x, y, z, radius int, px, py, pz float64) bool {
	limit := float64(radius) + 0.5
	return math.Abs(px-(float64(x)+0.5)) <= limit &&
		math.Abs(py-(float64(y)+0.5)) <= limit &&
		math.Abs(pz-(float64(z)+0.5)) <= limit
}

// tickConduits 按 conduitTickInterval 的相位结算已加载区块中的全部潮涌核心。
// 由 Tick 帧调用；没有已加入玩家时直接返回（与原版“只有 ticking chunk 的方块
// 实体才 tick”一致）。
//
// 潮涌核心的方块实体没有可持久化数据，激活状态完全由周围方块推导，因此这里
// 不建立运行时注册表：每 40 tick 扫描一次已加载区块的方块状态（调色板可快速
// 排除不含导管的 section，代价与营火/堆肥桶的周期扫描同级），区块卸载后自然
// 不再参与。
func (s *Server) tickConduits(players []*session) {
	joined := false
	for _, player := range players {
		if player != nil && player.isJoined() {
			joined = true
			break
		}
	}
	if !joined || s.gameTicks.Load()%conduitTickInterval != 0 {
		return
	}
	for _, loaded := range s.knownWorlds() {
		for _, pos := range loaded.world.BlockStatePositions(isConduitState) {
			s.tickConduitAt(loaded.world, loaded.dim, pos, players)
		}
	}
}

// tickConduitAt 结算单个潮涌核心的一次周期：校验浸水与框架 → 给范围内玩家
// 刷新效果 → 满框架时攻击敌对生物。
func (s *Server) tickConduitAt(w *world.World, dim world.Dimension, pos [3]int, players []*session) {
	// 未浸水的导管不激活：原版要求导管处于水中，gmcs 用方块状态的
	// waterlogged 属性表达同一条件。
	if !registry.BlockStateWaterlogged(w.BlockAtNoLoad(pos[0], pos[1], pos[2])) {
		return
	}
	count := s.conduitFrameBlocks(w, pos[0], pos[1], pos[2])
	level := conduitFrameLevel(count)
	if level == 0 {
		return
	}
	radius := conduitEffectRange(level)
	for _, player := range players {
		if player == nil || !player.isJoined() || player.isDead() || player.dimensionID() != dim {
			continue
		}
		px, py, pz, _, _ := player.playerPosition()
		if !conduitInRange(pos[0], pos[1], pos[2], radius, px, py, pz) {
			continue
		}
		for _, packet := range player.applyConduitPower(conduitPowerDuration) {
			player.tryWrite(packet)
		}
	}
	if count < conduitFrameFullBlocks {
		return
	}
	s.huntConduitMobs(dim, pos, players)
}

// huntConduitMobs 让满框架的潮涌核心攻击 conduitAttackRange 内的敌对生物。
// 伤害走生物通用结算（受击动画/音效/无敌帧/掉落），因此需要在解锁后再广播
// 数据包并生成掉落物。
func (s *Server) huntConduitMobs(dim world.Dimension, pos [3]int, players []*session) {
	var envs []mobEnvironment
	s.entityMu.Lock()
	for _, m := range s.mobs {
		if m.Dead || m.Dim != dim || mobVanillaCategoryOf(m.Kind) != vanillaMobMonster {
			continue
		}
		if !conduitInRange(pos[0], pos[1], pos[2], conduitAttackRange, m.X, m.Y, m.Z) {
			continue
		}
		env := mobEnvironment{dim: dim, kind: m.Kind, x: m.X, z: m.Z}
		if !s.damageMob(m, conduitAttackDamage, s.magicDamageTypeID, &env) {
			continue
		}
		envs = append(envs, env)
	}
	s.entityMu.Unlock()
	for _, env := range envs {
		for _, packet := range env.packets {
			s.broadcastToNearby(dim, packet, env.x, env.z, players)
		}
		if env.drop {
			s.dropMobLoot(env.kind, dim, env.lootX, env.lootY, env.lootZ, 0, env.baby, false)
		}
	}
}

// ---------------------------------------------------------------------------
// 磁石指南针（minecraft:lodestone_tracker）
// ---------------------------------------------------------------------------

const (
	// lodestoneBlockName 是磁石方块（原版 Blocks.LODESTONE）。
	lodestoneBlockName = "minecraft:lodestone"
	// lodestoneCompassItemName 是能被磁石锁定的指南针物品（原版 CompassItem
	// 对应的 minecraft:compass；恢复指南针不属于本功能）。
	lodestoneCompassItemName = "minecraft:compass"
	// lodestoneCompassLockSound 是锁定磁石时播放的音效（原版
	// SoundEvents.LODESTONE_COMPASS_LOCK，SoundSource.PLAYERS，音量/音高 1.0）。
	lodestoneCompassLockSound = "minecraft:item.lodestone_compass.lock"
)

// tryUseLodestoneCompass 处理“手持指南针右键磁石”。
//
// 对照 1.21.11 反编译的 CompassItem.useOn：目标方块不是磁石时不做处理（继续
// 后续方块/物品交互），否则在方块位置播放 LODESTONE_COMPASS_LOCK（PLAYERS 分类）,
// 并把 GlobalPos（维度 + 方块坐标）与 tracked=true 写入 minecraft:lodestone_tracker
// （new LodestoneTracker(Optional.of(GlobalPos.of(dimension, pos)), true)）。
// 生存模式且手中只有 1 个时直接改写该堆栈；否则复制一个保留其余组件的指南针
// 写入目标、消耗 1 个（创造模式不消耗）、放入背包，放不下时掉落。
//
// 目标所在维度与玩家当前维度不一致时组件保持不变，客户端按“没有目标”随机
// 旋转（原版 CompassItemPropertyFunction 先比较维度）。
// 返回 true 表示本次交互已被处理。
func (s *Server) tryUseLodestoneCompass(player *session, dim world.Dimension, x, y, z int, current uint16) bool {
	if name, ok := s.blockNameOf(current); !ok || name != lodestoneBlockName {
		return false
	}
	slot := player.selectedHotbarSlot()
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		return false
	}
	if name, ok := registry.ItemName(stack.ItemID); !ok || name != lodestoneCompassItemName {
		return false
	}
	s.playLodestoneCompassLockSound(dim, x, y, z)
	tracker := item.LodestoneTracker{
		Target:    item.LodestoneTarget{Dimension: dim.Name(), X: int32(x), Y: int32(y), Z: int32(z)},
		HasTarget: true,
		Tracked:   true,
	}
	infinite := player.gameModeID() == uint8(config.GameModeCreative)
	if !infinite && stack.Count == 1 {
		locked := stack.WithLodestoneTracker(tracker)
		player.inventory.Set(slot, locked)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), locked.AppendSlot(nil)))
		return true
	}
	// 多数量或创造模式：复制 1 个指南针（保留其余组件）写入目标后放回背包。
	locked := stack
	locked.Count = 1
	locked = locked.WithLodestoneTracker(tracker)
	if !infinite {
		remaining, ok := player.inventory.ConsumeMatching(slot, stack.ItemID, 1)
		if !ok {
			return true
		}
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), remaining.AppendSlot(nil)))
	}
	remaining, changed := player.inventory.Add(locked)
	for _, changedSlot := range changed {
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(changedSlot), player.inventory.Get(changedSlot).AppendSlot(nil)))
	}
	if remaining > 0 {
		locked.Count = remaining
		s.dropItemFromPlayerStack(player, locked)
	}
	return true
}

// playLodestoneCompassLockSound 播放磁石锁定音效（原版音量/音高 1.0，
// SoundSource.PLAYERS：附近玩家都能听到）。
func (s *Server) playLodestoneCompassLockSound(dim world.Dimension, x, y, z int) {
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", lodestoneCompassLockSound)
	if !ok {
		return
	}
	packet := protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer,
		float64(x)+0.5, float64(y)+0.5, float64(z)+0.5, 1, 1, 0)
	s.writeToNearbyPlayers(packet, dim, float64(x), float64(z), nil)
}

// clearLodestoneTrackers 清空所有指向 (dim, x, y, z) 的指南针目标，保留
// tracked 标记。
//
// 对照 1.21.11 反编译的 LodestoneTracker.tick：tracked 为 true 且目标存在时，
// 目标维度与物品所在维度不同则原样返回（跨维度保留目标），否则目标位置超出
// 世界边界或不再是磁石 POI 时返回 new LodestoneTracker(Optional.empty(), true)。
// 原版由 CompassItem.inventoryTick 逐 tick 调用；服务器没有 POI 索引与物品
// tick，因此在磁石被玩家破坏的钩子里对所有在线玩家的物品栏扫描一次
// （破坏是低频事件），只清空目标维度/坐标与本次破坏一致的指南针。
func (s *Server) clearLodestoneTrackers(dim world.Dimension, x, y, z int) {
	dimension := dim.Name()
	for _, player := range s.playerSnapshot() {
		for slot := 0; slot < item.InventorySlots; slot++ {
			stack := player.inventory.Get(slot)
			if _, present := stack.Component(item.ComponentLodestoneTracker); !present {
				continue
			}
			tracker, ok := stack.LodestoneTracker()
			if !ok || !tracker.HasTarget {
				continue
			}
			target := tracker.Target
			if target.Dimension != dimension || target.X != int32(x) || target.Y != int32(y) || target.Z != int32(z) {
				continue
			}
			cleared := stack.WithLodestoneTracker(item.LodestoneTracker{Tracked: tracker.Tracked})
			player.inventory.Set(slot, cleared)
			player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), cleared.AppendSlot(nil)))
		}
	}
}

func isOperatorOnlyBlockName(name string) bool {
	switch name {
	case "minecraft:command_block",
		"minecraft:repeating_command_block",
		"minecraft:chain_command_block",
		"minecraft:structure_block",
		"minecraft:jigsaw":
		return true
	default:
		return false
	}
}

func isOperatorOnlyItemName(name string) bool {
	if isOperatorOnlyBlockName(name) {
		return true
	}
	switch name {
	case "minecraft:command_block_minecart",
		"minecraft:debug_stick":
		return true
	default:
		return false
	}
}

// stripPrivilegedCreativeComponents 为非 OP 创造模式玩家剥离可注入特权 NBT 的物品组件
// （minecraft:entity_data=56、minecraft:bucket_entity_data=57、minecraft:block_entity_data=58）。
func stripPrivilegedCreativeComponents(components []item.RawComponent) []item.RawComponent {
	if len(components) == 0 {
		return components
	}
	hasPrivileged := false
	for _, c := range components {
		if c.ID == 56 || c.ID == 57 || c.ID == item.ComponentBlockEntityData {
			hasPrivileged = true
			break
		}
	}
	if !hasPrivileged {
		return components
	}
	filtered := make([]item.RawComponent, 0, len(components)-1)
	for _, c := range components {
		switch c.ID {
		case 56, 57, item.ComponentBlockEntityData:
			continue
		default:
			filtered = append(filtered, c)
		}
	}
	return filtered
}
