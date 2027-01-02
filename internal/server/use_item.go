//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"sync"
	"time"
	"unicode/utf8"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

const (
	r1607UseNone uint8 = iota
	r1607UseFireworkRocket
	r1607UseEnderPearl
	r1607UseEnderEye
	r1607UseSnowball
	r1607UseEgg
	r1607UseSplashPotion
	r1607UseLingeringPotion
	r1607UseBow
	r1607UseCrossbow
	r1607UseFishingRod
	r1607UseTrident
	r1607UseShield
	r1607UseSpyglass
	r1607UseGoatHorn
	r1607UseWrittenBook
	r1607UseExperienceBottle
	r1607UseGlassBottle
	r1607UseChorusFruit
)

const (
	r1607UseFlagKnown uint8 = 1 << iota
	r1607UseFlagBundle
	r1607UseFlagWritableBook
	r1607UseFlagConsumable
)

type r1607UseItemData struct {
	kinds                  []uint8
	flags                  []uint8
	writableBookID         int32
	goatHornDefaultSoundID int32
	goatHornSoundIDs       []int32
}

var r1607UseItemTables = sync.OnceValue(func() *r1607UseItemData {
	data := &r1607UseItemData{
		writableBookID:         -1,
		goatHornDefaultSoundID: -1,
	}
	var maxID int32
	for _, id := range registry.ItemIDs {
		if id > maxID {
			maxID = id
		}
	}
	if maxID >= 0 {
		n := int(maxID) + 1
		data.kinds = make([]uint8, n)
		data.flags = make([]uint8, n)
		for name, id := range registry.ItemIDs {
			if id < 0 {
				continue
			}
			f := r1607UseFlagKnown
			if item.IsBundleName(name) {
				f |= r1607UseFlagBundle
			}
			var k uint8
			switch name {
			case "minecraft:firework_rocket":
				k = r1607UseFireworkRocket
			case "minecraft:ender_pearl":
				k = r1607UseEnderPearl
			case "minecraft:ender_eye":
				k = r1607UseEnderEye
			case "minecraft:snowball":
				k = r1607UseSnowball
			case "minecraft:egg":
				k = r1607UseEgg
			case "minecraft:splash_potion":
				k = r1607UseSplashPotion
			case "minecraft:lingering_potion":
				k = r1607UseLingeringPotion
			case "minecraft:bow":
				k = r1607UseBow
			case "minecraft:crossbow":
				k = r1607UseCrossbow
			case "minecraft:fishing_rod":
				k = r1607UseFishingRod
			case "minecraft:trident":
				k = r1607UseTrident
			case "minecraft:shield":
				k = r1607UseShield
			case spyglassItemName:
				k = r1607UseSpyglass
			case "minecraft:goat_horn":
				k = r1607UseGoatHorn
			case "minecraft:written_book":
				k = r1607UseWrittenBook
			case "minecraft:experience_bottle":
				k = r1607UseExperienceBottle
			case "minecraft:glass_bottle":
				k = r1607UseGlassBottle
			case "minecraft:chorus_fruit":
				k = r1607UseChorusFruit
				f |= r1607UseFlagConsumable
			case "minecraft:writable_book":
				f |= r1607UseFlagWritableBook
				data.writableBookID = id
			case "minecraft:potion", "minecraft:milk_bucket", "minecraft:honey_bottle",
				"minecraft:ominous_bottle", "minecraft:golden_apple", "minecraft:enchanted_golden_apple":
				f |= r1607UseFlagConsumable
			}
			data.kinds[id] = k
			data.flags[id] = f
		}
	}
	if defSound, ok := goatHornSoundEvents[goatHornDefaultInstrument]; ok {
		if sid, ok := registry.StaticEntryID("minecraft:sound_event", defSound); ok {
			data.goatHornDefaultSoundID = sid
		}
	}
	names := registry.SyncEntryNames("minecraft:instrument")
	if len(names) > 0 {
		data.goatHornSoundIDs = make([]int32, len(names))
		for i, name := range names {
			data.goatHornSoundIDs[i] = -1
			if sound, ok := goatHornSoundEvents[name]; ok {
				if sid, ok := registry.StaticEntryID("minecraft:sound_event", sound); ok {
					data.goatHornSoundIDs[i] = sid
				}
			}
		}
	}
	return data
})

// 使用物品（Use Item，serverbound 0x40）：进食、弓蓄力与盾牌格挡。
//
// 与原版一致的默认 1.6 秒（32 tick）进食过程（干海带 0.8 秒、蜂蜜瓶
// 2.0 秒等由 foodConsumeProfiles 覆盖）：首次使用开始进食，达到时长后
// 结算（消耗物品并应用饥饿/生命恢复及 on_consume_effects）；收到 Player
// Action 的释放动作（release_use_item）时取消。进度检查在读循环中按到达的
// 数据包执行——客户端每 tick 发送 Client Tick End，因此实际接近逐 tick 检查。
// 不实现进食粒子/音效（客户端本地播放）。
//
// hand：0 = 主手（选中的快捷栏槽位），1 = 副手。弓与盾牌可来自任一手。

// playServerboundPacketIDEditBook 是 Edit Book（serverbound）的包 ID。
// 1.21.11（协议 774）包表为 0x17（0x16 是 Debug Subscription Request）；
// 仓库 protocol 包尚未声明该常量，按本批约束不改协议层，因此把常量与
// 负载解析保留在 server 层。
const playServerboundPacketIDEditBook = 0x17

// editBookPacket 是 Edit Book 包的解析结果。原版字段：slot（快捷栏槽位或
// 副手 40）、pages（最多 100 页、每页最多 1024 字符）与可选 title
// （最多 32 字符）。title 存在 = 签名成书；不存在 = 只更新书与笔页列表。
type editBookPacket struct {
	Slot     int
	Pages    []string
	Title    string
	HasTitle bool
}

// 收纳袋长按取出的节奏（原版 1.21.11 BundleItem）：每 2 tick 取出一件，最长
// 200 tick（10 秒）。首件由 Server.useBundle 立即取出，见 startBundleUse。
const (
	bundleUseInterval = 100 * time.Millisecond
	bundleUseDuration = 10 * time.Second
)

// 山羊角（原版 GoatHornItem）：右键时播放 instrument 对应的音效事件并施加
// use_duration 冷却（7 秒 = 140 tick），山羊角不消耗、无耐久，冷却期间不能再吹。
// 冷却在创造模式同样生效（原版 use() 不区分游戏模式）。
const (
	// goatHornCooldownTicks 是山羊角使用后的物品冷却 tick
	// （原版 instrument 的 use_duration = 7.0 秒）。
	goatHornCooldownTicks = 140
	// goatHornCooldownGroup 是 Set Cooldown 的冷却组：山羊角没有 use_cooldown
	// 组件，原版 ItemCooldowns 因此按物品本身作为冷却组。
	goatHornCooldownGroup = "minecraft:goat_horn"
	// instrumentComponentID 是 minecraft:instrument 数据组件的 ID
	// （1.21.11 reports/registries.json 的 minecraft:data_component_type）。
	instrumentComponentID = 59
	// goatHornDefaultInstrument 是物品定义里山羊角的默认 instrument
	// （1.21.11 reports/items.json）：未携带 instrument 组件的角等效于该值。
	goatHornDefaultInstrument = "minecraft:ponder_goat_horn"
)

// goatHornSoundEvents 把 instrument 同步注册表条目映射到音效事件
// （1.21.11 官方服务端 jar 的 data/minecraft/instrument/*.json 的 sound_event）。
// instrument 是同步注册表，Registry Data 不携带条目 NBT（由客户端 Known Packs
// 提供定义），因此服务器需要自带这份对应关系才能广播音效。
var goatHornSoundEvents = map[string]string{
	"minecraft:admire_goat_horn": "minecraft:item.goat_horn.sound.4",
	"minecraft:call_goat_horn":   "minecraft:item.goat_horn.sound.5",
	"minecraft:dream_goat_horn":  "minecraft:item.goat_horn.sound.7",
	"minecraft:feel_goat_horn":   "minecraft:item.goat_horn.sound.3",
	"minecraft:ponder_goat_horn": "minecraft:item.goat_horn.sound.0",
	"minecraft:seek_goat_horn":   "minecraft:item.goat_horn.sound.2",
	"minecraft:sing_goat_horn":   "minecraft:item.goat_horn.sound.1",
	"minecraft:yearn_goat_horn":  "minecraft:item.goat_horn.sound.6",
}

// goatHornInstrument 返回山羊角堆栈的 instrument 注册表条目名。
// instrument 组件负载（1.21.11 官方服务端实测）：VarInt 1（引用）+
// VarInt（instrument 同步注册表 ID + 1）；首值 0 表示内联值，客户端不会发送，
// 服务器也不产生，按损坏组件处理（不播放音效，而不是退回默认值）。
// 缺少组件时返回物品定义里的默认 instrument。
func goatHornInstrument(stack item.Stack) (string, bool) {
	payload, present := stack.Component(instrumentComponentID)
	if !present {
		return goatHornDefaultInstrument, true
	}
	kind, offset, err := protocol.DecodeVarInt(payload)
	if err != nil || kind != 1 {
		return "", false
	}
	encoded, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil || encoded <= 0 {
		return "", false
	}
	names := registry.SyncEntryNames("minecraft:instrument")
	if int(encoded-1) >= len(names) {
		return "", false
	}
	return names[encoded-1], true
}

func r1607GoatHornSoundID(stack item.Stack) (int32, bool) {
	tbl := r1607UseItemTables()
	payload, present := stack.Component(instrumentComponentID)
	if !present {
		return tbl.goatHornDefaultSoundID, tbl.goatHornDefaultSoundID >= 0
	}
	kind, offset, err := protocol.DecodeVarInt(payload)
	if err != nil || kind != 1 {
		return 0, false
	}
	encoded, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil || encoded <= 0 {
		return 0, false
	}
	idx := int(encoded - 1)
	if idx >= len(tbl.goatHornSoundIDs) {
		return 0, false
	}
	sid := tbl.goatHornSoundIDs[idx]
	return sid, sid >= 0
}

// useGoatHorn 播放山羊角对应 instrument 的音效并向附近玩家广播。
// 冷却期间直接忽略（原版 GoatHornItem 在冷却外才播放）；山羊角不消耗。
// 音效分类为 records（原版 SoundSource.RECORDS），位置取玩家当前位置。
func (s *Server) useGoatHorn(player *session, stack item.Stack) {
	if s == nil || player == nil || player.isDead() {
		return
	}
	if player.goatHornCooldown.Load() > 0 {
		return
	}
	soundID, ok := r1607GoatHornSoundID(stack)
	if !ok {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	if !finiteFloat(x) || !finiteFloat(y) || !finiteFloat(z) {
		return
	}
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryRecord, x, y, z, 1, 1, 0),
		player.dimensionID(), x, z, nil)
	player.goatHornCooldown.Store(goatHornCooldownTicks)
	player.tryWrite(protocol.EncodeSetCooldown(goatHornCooldownGroup, goatHornCooldownTicks))
}

// handleUseItem 处理使用物品请求（不携带朝向的旧入口）：以玩家当前朝向
// 作为 Use Item 的朝向，保持既有调用方与测试兼容。
func (s *Server) handleUseItem(player *session, hand int32) {
	if s == nil || player == nil {
		return
	}
	_, _, _, yaw, pitch := player.playerPosition()
	s.handleUseItemRotation(player, hand, yaw, pitch)
}

// recordUseRotation 记录 Use Item 包携带的朝向与当时的玩家朝向；非有限值
// 被忽略。记录玩家朝向用于区分“Use Item 比移动包新”与“使用期间玩家
// 又转动了视角”两种情况（见 useDirection）。
func (s *session) recordUseRotation(yaw, pitch float32) {
	if !finitePose(0, 0, 0, yaw, pitch) {
		return
	}
	_, _, _, poseYaw, posePitch := s.playerPosition()
	s.useMu.Lock()
	s.useYaw, s.usePitch = yaw, pitch
	s.usePoseYaw, s.usePosePitch = poseYaw, posePitch
	s.useRotationSet = true
	s.useMu.Unlock()
}

// useDirection 返回发射/投掷应使用的朝向。Use Item 包通常比最后一次移动包
// 新：玩家朝向未变化时采用数据包朝向；使用期间玩家转动过视角（移动包已
// 更新朝向）时采用当前朝向，符合原版“释放时按视线方向发射”的行为。
func (s *session) useDirection() (yaw, pitch float32) {
	s.useMu.Lock()
	set := s.useRotationSet
	packetYaw, packetPitch := s.useYaw, s.usePitch
	poseYaw, posePitch := s.usePoseYaw, s.usePosePitch
	s.useMu.Unlock()
	_, _, _, yaw, pitch = s.playerPosition()
	if set && yaw == poseYaw && pitch == posePitch {
		return packetYaw, packetPitch
	}
	return yaw, pitch
}

// handleUseItemRotation 处理 Use Item 请求：开始或继续进食、弓蓄力、
// 盾牌格挡，或吹山羊角。yaw/pitch 是数据包携带的报文朝向，用于弓、
// 三叉戟与弩的方向判定。由会话读循环调用。
func (s *Server) handleUseItemRotation(player *session, hand int32, yaw, pitch float32) {
	if s == nil || player == nil || player.isDead() {
		return
	}
	player.recordUseRotation(yaw, pitch)
	switch player.gameModeID() {
	case 0, 1, 2: // 生存/创造/冒险可以使用物品（与原版一致：仅旁观不能）。
	default:
		return
	}
	slot := player.selectedHotbarSlot()
	if hand == 1 {
		slot = item.SlotOffhand
	}
	stack := player.inventory.Get(slot)
	if stack.IsEmpty() {
		player.cancelUseItem()
		return
	}
	tbl := r1607UseItemTables()
	if stack.ItemID < 0 || int(stack.ItemID) >= len(tbl.flags) {
		return
	}
	flags := tbl.flags[stack.ItemID]
	if flags&r1607UseFlagKnown == 0 {
		return
	}
	kind := tbl.kinds[stack.ItemID]

	// 已在使用同类物品：保持状态（弓蓄力不重置开始时刻）。
	player.useMu.Lock()
	sameEating := player.eating && slot == player.eatingSlot && stack.ItemID == player.eatingItemID
	player.useMu.Unlock()
	if sameEating {
		return
	}
	if player.bowCharging && slot == player.bowSlot && stack.ItemID == player.bowItemID {
		return
	}
	if player.crossbowCharging && slot == player.crossbowSlot && stack.ItemID == player.crossbowItemID {
		return
	}
	if player.tridentCharging && slot == player.tridentSlot && stack.ItemID == player.tridentItemID {
		return
	}
	if player.spearCharging && slot == player.spearSlot && stack.ItemID == player.spearItemID {
		return
	}
	if scopingSlot, scopingItemID, scoping := player.scopingState(); scoping &&
		slot == scopingSlot && stack.ItemID == scopingItemID {
		return
	}
	// 刷拭中收到同一把刷子的 Use Item 包：保持刷拭进度（不重置计时，也不取消）。
	if brushSlot, brushItemID, brushing := player.brushingSlotItem(); brushing &&
		slot == brushSlot && stack.ItemID == brushItemID {
		return
	}
	if player.blocking.Load() && slot == int(player.blockSlot.Load()) && stack.ItemID == player.blockItemID.Load() {
		return
	}
	// 切换到其它物品：取消所有使用状态。
	player.cancelUseItem()

	// 长矛：按住右键进入蓄力/突刺状态，释放时按共享长矛判定命中前方目标。
	if isSpearStack(stack) {
		player.spearCharging = true
		player.spearSlot = slot
		player.spearItemID = stack.ItemID
		player.spearStart = time.Now()
		s.syncLivingFlags(player)
		if spearTriggersSculkVibration(stack) {
			s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		} else if name, ok := registry.ItemName(stack.ItemID); ok {
			s.awardPlayerStat(player, scoreboardStatUsed, name, 1)
		}
		return
	}

	// 收纳袋：主手右键把副手物品按容量存入 / 副手空时取出最后存入的一件。
	if hand == 0 && (flags&r1607UseFlagBundle) != 0 {
		s.useBundle(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	}

	if s.useMapItem(player, slot, stack) {
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	}

	switch kind {
	case r1607UseFireworkRocket:
		s.useFireworkRocket(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseEnderPearl:
		s.throwEnderPearl(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseEnderEye:
		s.useEnderEye(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseSnowball:
		s.throwThrownItem(player, slot, stack, false)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseEgg:
		s.throwThrownItem(player, slot, stack, true)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseSplashPotion:
		s.throwPotion(player, slot, stack, false)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseLingeringPotion:
		s.throwPotion(player, slot, stack, true)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseBow:
		player.bowCharging = true
		player.bowSlot = slot
		player.bowItemID = stack.ItemID
		player.bowStart = time.Now()
		// 拉弓期间置 living flags 的使用中位（原版 LivingEntity 的
		// USING_ITEM 同步），附近玩家与本人都能看到拉弓动作。
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseCrossbow:
		if loaded, ok := stack.ChargedProjectiles(); ok && len(loaded) > 0 {
			// 已装填：本次右键直接发射，不重新进入蓄力。
			s.firePlayerCrossbow(player, slot)
			return
		}
		player.crossbowCharging = true
		player.crossbowSlot = slot
		player.crossbowItemID = stack.ItemID
		player.crossbowStart = time.Now()
		// F45：装填开始音效（不改变蓄力状态）。
		s.playCrossbowLoadingSoundF45(player, fxCrossbowLoadingStartF45)
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseFishingRod:
		s.useFishingRod(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseTrident:
		player.tridentCharging = true
		player.tridentSlot = slot
		player.tridentItemID = stack.ItemID
		player.tridentStart = time.Now()
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseShield:
		player.blocking.Store(true)
		player.blockSlot.Store(int32(slot))
		player.blockItemID.Store(stack.ItemID)
		// 盾牌格挡也是 LivingEntity 的“使用物品”状态：置对应手的
		// USING_ITEM 位，其他玩家能看到格挡动作。
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseSpyglass:
		// 望远镜：进入 scoping（使用中）状态并广播 living flags（见 spyglass.go）。
		s.useSpyglass(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseGoatHorn:
		s.useGoatHorn(player, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseWrittenBook:
		// 原版 ServerPlayer.openItemGui 只对尚未 resolved 的成书发送 Open Book
		// （首次使用会先解析/过滤页面）；已 resolved 的书由客户端本地打开。
		if book, ok := stack.WrittenBookContent(); ok && !book.Resolved {
			player.tryWrite(protocol.EncodeOpenBook(hand))
		}
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseExperienceBottle:
		s.throwExperienceBottle(player, slot)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case r1607UseGlassBottle:
		if s.collectDragonBreath(player) {
			player.replaceGlassBottleWith(slot, "minecraft:dragon_breath")
			s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
			return
		}
	case r1607UseChorusFruit:
		if player.chorusFruitCooldown.Load() > 0 {
			return
		}
	}

	// 药水、牛奶与金苹果也复用 consumable 使用过程；药水即使饥饿/生命已满也可饮用。
	consumable := (flags & r1607UseFlagConsumable) != 0
	if _, isFood := registry.Food(stack.ItemID); !isFood && !consumable {
		return
	}
	if !consumable {
		if health, food, _ := player.healthStatus(); food >= maxPlayerFood && health >= player.maxHealth() {
			return // 饥饿值与生命均满时不开始进食（近似原版）
		}
	}
	player.beginEating(slot, stack.ItemID)
	// 进食/饮用同样置 LivingEntity 的 USING_ITEM 位（原版
	// LivingEntity.startUsingItem）；完成/取消时在下方同步清除。
	s.syncLivingFlags(player)
	s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
}

// replaceGlassBottleWith 把手中的容器换成 itemName（龙之吐息/蜂蜜瓶/鱼桶
// 的 use_remainder）：只剩 1 个时直接替换槽位，多个时减少 1 个并把产物
// 放入物品栏，物品栏满时掉落到玩家脚下。仅由会话读循环使用。
func (s *session) replaceGlassBottleWith(slot int, itemName string) {
	_ = s.replaceGlassBottleWithMatching(slot, 0, itemName)
}

// replaceGlassBottleWithMatching 在物品栏锁内原子校验槽位非空（且当
// expectedItemID > 0 时匹配物品 ID），将 1 个容器替换为 itemName。
// 避免空槽位凭空生成产物或并发覆盖导致复制。
func (s *session) replaceGlassBottleWithMatching(slot int, expectedItemID int32, itemName string) bool {
	if s == nil {
		return false
	}
	product, err := item.FromName(itemName, 1)
	if err != nil {
		return false
	}
	var (
		updated  item.Stack
		consumed bool
		giveBack bool
	)
	s.inventory.WithLock(func(slots *[item.InventorySlots]item.Stack) {
		if slot < 0 || slot >= item.InventorySlots {
			return
		}
		cur := slots[slot]
		if cur.IsEmpty() {
			return
		}
		if expectedItemID > 0 && cur.ItemID != expectedItemID {
			return
		}
		consumed = true
		if cur.Count <= 1 {
			slots[slot] = product
			updated = product
			return
		}
		cur.Count--
		slots[slot] = cur
		updated = cur
		giveBack = true
	})
	if !consumed {
		return false
	}
	s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(nil)))
	if !giveBack {
		return true
	}
	remaining, changed := s.inventory.Add(product)
	for _, changedSlot := range changed {
		s.syncInventorySlot(changedSlot)
	}
	if remaining > 0 && s.server != nil {
		product.Count = remaining
		x, y, z, _, _ := s.playerPosition()
		if finiteFloat(x) && finiteFloat(y) && finiteFloat(z) {
			s.server.spawnItem(s.dimensionID(), product, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
		}
	}
	return true
}

// replaceConsumedWith 把使用后的容器物品（桶/玻璃瓶）写回原槽位。
func (s *session) replaceConsumedWith(slot int, name string) {
	if s == nil || slot < 0 || slot >= item.InventorySlots {
		return
	}
	if replacement, err := item.FromName(name, 1); err == nil {
		s.inventory.Set(slot, replacement)
		s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), replacement.AppendSlot(nil)))
		return
	}
	s.inventory.Set(slot, item.Empty())
	s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), item.Empty().AppendSlot(nil)))
}

// startBundleUse 开始收纳袋长按取出的计时窗口（原版 BundleItem 的
// startUsingItem + onUseTick）。首件已由 Server.useBundle 立即取出（本实现
// 按功能规格“一次右键取出一件”，与原版“2 tick 后取出第一件”不同），这里只
// 安排后续每 2 tick 一件的持续取出。
func (s *session) startBundleUse(slot int, now time.Time) {
	s.useMu.Lock()
	s.bundleUsing = true
	s.bundleUseSlot = slot
	s.bundleUseDeadline = now.Add(bundleUseDuration)
	s.bundleUseNext = now.Add(bundleUseInterval)
	s.useMu.Unlock()
}

// stopBundleUse 结束长按取出（松开使用键、切换物品、收纳袋空或槽位不再是
// 收纳袋）。
func (s *session) stopBundleUse() {
	s.useMu.Lock()
	s.bundleUsing = false
	s.useMu.Unlock()
}

// updateBundleUse 由读循环在每个数据包后调用：长按收纳袋时每 2 tick 继续取出
// 一件（原版 BundleItem.onUseTick）。
func (s *session) updateBundleUse() {
	s.updateBundleUseAt(time.Now())
}

// updateBundleUseAt 以指定时刻推进长按取出（测试可显式传入时刻）。
// 每次调用最多取出一件：客户端每 tick 发送 Client Tick End，因此实际节奏
// 接近原版；长时间没有数据包后不会一次性补发多件。
func (s *session) updateBundleUseAt(now time.Time) {
	s.useMu.Lock()
	active := s.bundleUsing
	slot := s.bundleUseSlot
	deadline := s.bundleUseDeadline
	next := s.bundleUseNext
	s.useMu.Unlock()
	if !active {
		return
	}
	if !now.Before(deadline) {
		s.stopBundleUse()
		return
	}
	if now.Before(next) {
		return
	}
	// 主手已切换到其它快捷栏槽位：原版切换物品会停止使用。
	if slot >= item.SlotHotbarStart && slot <= item.SlotHotbarEnd && s.selectedHotbarSlot() != slot {
		s.stopBundleUse()
		return
	}
	stack := s.inventory.Get(slot)
	if s.server == nil || !stack.IsBundle() {
		s.stopBundleUse()
		return
	}
	bundle, taken, ok := s.server.takeBundleItem(s, slot, stack)
	if !ok {
		s.stopBundleUse()
		return
	}
	s.inventory.Set(slot, bundle)
	s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), bundle.AppendSlot(nil)))
	s.server.playBundleSound(s, bundleSoundRemoveOne)
	s.server.givePlayerItem(s, taken)
	if remaining, valid := bundle.BundleContents(); !valid || len(remaining) == 0 {
		s.stopBundleUse()
		return
	}
	s.useMu.Lock()
	if s.bundleUsing {
		s.bundleUseNext = now.Add(bundleUseInterval)
	}
	s.useMu.Unlock()
}

// cancelUseItem 取消全部使用状态（进食/刷拭/望远镜/弓蓄力/盾牌格挡/收纳袋长按）。
// 由读循环调用。
func (s *session) cancelUseItem() {
	// 先清除蓄力标志再同步 living flags：stopSpyglass 会在清除自己的位后
	// 按剩余状态重算并广播，避免“已取消的拉弓”被当成主手使用中再发一包。
	s.useMu.Lock()
	wasCharging := s.bowCharging || s.crossbowCharging || s.tridentCharging || s.spearCharging
	s.bowCharging = false
	s.crossbowCharging = false
	s.tridentCharging = false
	s.spearCharging = false
	clear(s.spearChargeHitTicks)
	wasEating := s.eating
	s.eating = false
	s.bundleUsing = false
	s.useMu.Unlock()
	if s.server != nil {
		s.server.cancelBrushing(s)
		s.server.stopSpyglass(s)
	}
	wasBlocking := s.blocking.Swap(false)
	if (wasCharging || wasEating || wasBlocking) && s.server != nil {
		s.server.syncLivingFlags(s)
	}
}

// parseEditBookPacket 解析 Edit Book 包：slot、页列表、可选标题。
// 字段布局对照 1.21.11 ServerboundEditBookPacket 的 STREAM_CODEC；
// 页数与标题长度按原版上限在解析阶段拒绝，避免超大分配。
func parseEditBookPacket(packet []byte) (editBookPacket, error) {
	packetID, offset, err := protocol.DecodeVarInt(packet)
	if err != nil || packetID != playServerboundPacketIDEditBook {
		return editBookPacket{}, fmt.Errorf("invalid edit book packet id")
	}
	slot, next, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil {
		return editBookPacket{}, fmt.Errorf("invalid edit book slot: %w", err)
	}
	offset += next
	count, next, err := protocol.DecodeVarInt(packet[offset:])
	if err != nil || count < 0 || count > item.MaxBookPages {
		return editBookPacket{}, fmt.Errorf("invalid edit book page count")
	}
	offset += next
	var pages []string
	if count > 0 {
		pages = make([]string, 0, count)
	}
	for i := int32(0); i < count; i++ {
		page, next, err := readEditBookString(packet, offset, item.MaxBookPageLength)
		if err != nil {
			return editBookPacket{}, err
		}
		pages = append(pages, page)
		offset = next
	}
	hasTitle, next, err := protocol.DecodeBool(packet, offset)
	if err != nil {
		return editBookPacket{}, fmt.Errorf("invalid edit book title flag: %w", err)
	}
	offset = next
	edit := editBookPacket{Slot: int(slot), Pages: pages, HasTitle: hasTitle}
	if hasTitle {
		title, next, err := readEditBookString(packet, offset, item.MaxBookTitleLength)
		if err != nil {
			return editBookPacket{}, err
		}
		edit.Title = title
		offset = next
	}
	if offset != len(packet) {
		return editBookPacket{}, fmt.Errorf("edit book packet has %d trailing bytes", len(packet)-offset)
	}
	return edit, nil
}

// maxEditBookStringBytes 是原版 FriendlyByteBuf 字符串的字节上限。
const maxEditBookStringBytes = 32767

// readEditBookString 读取一个协议字符串并限制最大字符数。原版校验的是
// String.length()（UTF-16 码元），这里用 Unicode 码点近似；字节长度仍受
// 协议字符串上限约束，且拒绝非法 UTF-8。
func readEditBookString(data []byte, offset, maxChars int) (string, int, error) {
	length, size, err := protocol.DecodeVarInt(data[offset:])
	if err != nil {
		return "", offset, fmt.Errorf("invalid edit book string length: %w", err)
	}
	offset += size
	maxBytes := maxChars * 4 // UTF-8 单字符最多 4 字节
	if maxBytes > maxEditBookStringBytes {
		maxBytes = maxEditBookStringBytes
	}
	if length < 0 || int(length) > maxBytes || int(length) > len(data)-offset {
		return "", offset, fmt.Errorf("edit book string length %d out of range", length)
	}
	value := string(data[offset : offset+int(length)])
	if !utf8.ValidString(value) {
		return "", offset, fmt.Errorf("edit book string is not valid UTF-8")
	}
	if utf8.RuneCountInString(value) > maxChars {
		return "", offset, fmt.Errorf("edit book string exceeds %d characters", maxChars)
	}
	return value, offset + int(length), nil
}

// handleEditBookPacket 处理 Edit Book 请求。原版书与笔编辑界面完全在客户端，
// 服务端只接收这个包：无标题时写回 writable_book_content，有标题时把同一槽位
// 替换为带 written_book_content 的成书。
func (s *Server) handleEditBookPacket(player *session, packet []byte) {
	edit, err := parseEditBookPacket(packet)
	if err != nil {
		return
	}
	s.handleEditBook(player, edit)
}

// handleEditBook 应用一次编辑/签名（原版 handleEditBook）：只接受快捷栏
// 槽位或副手槽（客户端只能编辑手中的书与笔），槽位必须是书与笔。书页编辑
// 界面完全在客户端，服务端只接收这个包的结果并写回槽位。
func (s *Server) handleEditBook(player *session, edit editBookPacket) {
	if player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) ||
		edit.Slot < 0 || edit.Slot >= item.InventorySlots {
		return
	}
	if edit.Slot != item.SlotOffhand && (edit.Slot < item.SlotHotbarStart || edit.Slot > item.SlotHotbarEnd) {
		return
	}
	slot := edit.Slot
	if len(edit.Pages) > item.MaxBookPages {
		return
	}
	for _, page := range edit.Pages {
		if utf8.RuneCountInString(page) > item.MaxBookPageLength {
			return
		}
	}
	if edit.HasTitle && utf8.RuneCountInString(edit.Title) > item.MaxBookTitleLength {
		return
	}
	stack := player.inventory.Get(slot)
	writableBookID := r1607UseItemTables().writableBookID
	if writableBookID < 0 || stack.ItemID != writableBookID {
		return
	}
	var updated item.Stack
	if !edit.HasTitle {
		updated = stack.WithWritableBookPages(edit.Pages)
	} else {
		// 签名：作者是玩家名、代数 0、resolved=false；页列表取本包的最终内容
		// （客户端可能从未发送过中间编辑包），原版用新的成书堆栈替换原槽位。
		var ok bool
		updated, ok = stack.SignWritableBookPages(edit.Title, player.name, edit.Pages)
		if !ok {
			return
		}
	}
	written := false
	player.inventory.WithLock(func(slots *[item.InventorySlots]item.Stack) {
		if slots[slot].ItemID != writableBookID {
			return
		}
		slots[slot] = updated
		written = true
	})
	if !written {
		return
	}
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(nil)))
}
