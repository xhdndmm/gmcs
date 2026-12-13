//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 使用物品（Use Item，serverbound 0x40）：进食、弓蓄力与盾牌格挡。
//
// 与原版一致的 1.6 秒（32 tick）进食过程：首次使用开始进食，达到时长后
// 结算（消耗物品并应用饥饿/生命恢复）；收到 Player Action 的释放动作
// （release_use_item）时取消。进度检查在读循环中按到达的数据包执行——
// 客户端每 tick 发送 Client Tick End，因此实际接近逐 tick 检查。
// 不实现进食粒子/音效（客户端本地播放）。
//
// hand：0 = 主手（选中的快捷栏槽位），1 = 副手。弓与盾牌可来自任一手。

// eatDuration 是进食时长（原版 1.6 秒）。
const eatDuration = 1600 * time.Millisecond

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

// useGoatHorn 播放山羊角对应 instrument 的音效并向附近玩家广播。
// 冷却期间直接忽略（原版 GoatHornItem 在冷却外才播放）；山羊角不消耗。
// 音效分类为 records（原版 SoundSource.RECORDS），位置取玩家当前位置。
func (s *Server) useGoatHorn(player *session, stack item.Stack) {
	if player.goatHornCooldown.Load() > 0 {
		return
	}
	instrument, ok := goatHornInstrument(stack)
	if !ok {
		return
	}
	sound, ok := goatHornSoundEvents[instrument]
	if !ok {
		return
	}
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", sound)
	if !ok {
		return
	}
	x, y, z, _, _ := player.playerPosition()
	s.writeToNearbyPlayers(protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryRecord, x, y, z, 1, 1, 0),
		player.dimensionID(), x, z, nil)
	player.goatHornCooldown.Store(goatHornCooldownTicks)
	player.tryWrite(protocol.EncodeSetCooldown(goatHornCooldownGroup, goatHornCooldownTicks))
}

// handleUseItem 处理使用物品请求（不携带朝向的旧入口）：以玩家当前朝向
// 作为 Use Item 的朝向，保持既有调用方与测试兼容。
func (s *Server) handleUseItem(player *session, hand int32) {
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
	if player.isDead() {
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
	name, known := registry.ItemName(stack.ItemID)
	if !known {
		return
	}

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

	// 收纳袋：主手右键把副手物品按容量存入 / 副手空时取出最后存入的一件。
	if hand == 0 && item.IsBundleName(name) {
		s.useBundle(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	}

	if s.useMapItem(player, slot, stack) {
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	}

	switch name {
	case "minecraft:firework_rocket":
		s.useFireworkRocket(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:ender_pearl":
		s.throwEnderPearl(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:ender_eye":
		s.useEnderEye(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:snowball":
		s.throwThrownItem(player, slot, stack, false)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:egg":
		s.throwThrownItem(player, slot, stack, true)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:splash_potion":
		s.throwPotion(player, slot, stack, false)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:lingering_potion":
		s.throwPotion(player, slot, stack, true)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:bow":
		player.bowCharging = true
		player.bowSlot = slot
		player.bowItemID = stack.ItemID
		player.bowStart = time.Now()
		// 拉弓期间置 living flags 的使用中位（原版 LivingEntity 的
		// USING_ITEM 同步），附近玩家与本人都能看到拉弓动作。
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:crossbow":
		player.crossbowCharging = true
		player.crossbowSlot = slot
		player.crossbowItemID = stack.ItemID
		player.crossbowStart = time.Now()
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:fishing_rod":
		s.useFishingRod(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:trident":
		player.tridentCharging = true
		player.tridentSlot = slot
		player.tridentItemID = stack.ItemID
		player.tridentStart = time.Now()
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:shield":
		player.blocking.Store(true)
		player.blockSlot.Store(int32(slot))
		player.blockItemID.Store(stack.ItemID)
		// 盾牌格挡也是 LivingEntity 的“使用物品”状态：置对应手的
		// USING_ITEM 位，其他玩家能看到格挡动作。
		s.syncLivingFlags(player)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case spyglassItemName:
		// 望远镜：进入 scoping（使用中）状态并广播 living flags（见 spyglass.go）。
		s.useSpyglass(player, slot, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:goat_horn":
		s.useGoatHorn(player, stack)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:experience_bottle":
		s.throwExperienceBottle(player, slot)
		s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
		return
	case "minecraft:glass_bottle":
		if s.collectDragonBreath(player) {
			player.replaceGlassBottleWith(slot, "minecraft:dragon_breath")
			s.notePlayerItemUseWithScoreboard(player, stack.ItemID)
			return
		}
	case "minecraft:chorus_fruit":
		if player.chorusFruitCooldown.Load() > 0 {
			return
		}
	}

	// 药水、牛奶与金苹果也复用 1.6 秒使用过程；药水即使饥饿/生命已满也可饮用。
	consumable := name == "minecraft:potion" || name == "minecraft:milk_bucket" ||
		name == "minecraft:honey_bottle" || name == "minecraft:ominous_bottle" ||
		name == "minecraft:chorus_fruit" ||
		name == "minecraft:golden_apple" || name == "minecraft:enchanted_golden_apple"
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

// beginEating 开始一次进食；deadline 为完成时刻。字段受 useMu 保护。
func (s *session) beginEating(slot int, itemID int32) {
	s.beginEatingAt(slot, itemID, time.Now().Add(eatDuration))
}

// beginEatingAt 以指定完成时刻开始进食（测试可绕过 1.6 秒等待）。
func (s *session) beginEatingAt(slot int, itemID int32, deadline time.Time) {
	s.useMu.Lock()
	s.eating = true
	s.eatingSlot = slot
	s.eatingItemID = itemID
	s.eatDeadline = deadline
	s.useMu.Unlock()
}

// isEating 返回是否正在进行进食（并发安全）。
func (s *session) isEating() bool {
	s.useMu.Lock()
	defer s.useMu.Unlock()
	return s.eating
}

// replaceGlassBottleWith 把手中的玻璃瓶换成 itemName（龙之吐息/蜂蜜瓶）：
// 只剩 1 个时直接替换槽位，多个时减少 1 个并把产物放入物品栏，物品栏满时
// 掉落到玩家脚下。仅由会话读循环使用。
func (s *session) replaceGlassBottleWith(slot int, itemName string) {
	product, err := item.FromName(itemName, 1)
	if err != nil {
		return
	}
	stack := s.inventory.Get(slot)
	if stack.Count <= 1 {
		s.inventory.Set(slot, product)
		s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), product.AppendSlot(nil)))
		return
	}
	stack.Count--
	s.inventory.Set(slot, stack)
	s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
	remaining, changed := s.inventory.Add(product)
	for _, changedSlot := range changed {
		s.syncInventorySlot(changedSlot)
	}
	if remaining > 0 && s.server != nil {
		product.Count = remaining
		x, y, z, _, _ := s.playerPosition()
		s.server.spawnItem(s.dimensionID(), product, x, y+0.5, z, 0, 0.1, 0, itemPickupDelayPlayer)
	}
}

// replaceConsumedWith 把使用后的容器物品（桶/玻璃瓶）写回原槽位。
func (s *session) replaceConsumedWith(slot int, name string) {
	if replacement, err := item.FromName(name, 1); err == nil {
		s.inventory.Set(slot, replacement)
		s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), replacement.AppendSlot(nil)))
		return
	}
	s.inventory.Set(slot, item.Empty())
	s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), item.Empty().AppendSlot(nil)))
}

// updateEating 由读循环在每个数据包后调用：到时完成进食。
func (s *session) updateEating() {
	s.useMu.Lock()
	due := s.eating && !time.Now().Before(s.eatDeadline)
	s.useMu.Unlock()
	if !due {
		return
	}
	s.completeEating()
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

// completeEating 结算进食：消耗物品并应用饥饿/生命恢复，同步物品槽与状态。
func (s *session) completeEating() {
	s.useMu.Lock()
	if !s.eating {
		s.useMu.Unlock()
		return
	}
	slot := s.eatingSlot
	itemID := s.eatingItemID
	s.eating = false
	s.useMu.Unlock()
	// 进食结束（完成或物品已不在手中）后清除 living flags 的使用中位。
	if s.server != nil {
		s.server.syncLivingFlags(s)
	}
	stack := s.inventory.Get(slot)
	if stack.IsEmpty() || stack.ItemID != itemID {
		return // 物品已被移动/替换
	}
	name, _ := registry.ItemName(itemID)
	switch name {
	case "minecraft:potion":
		potionID := stack.PotionID
		if potionID > 0 {
			for _, packet := range s.server.applyPotionEffects(s, registry.PotionEffectList(potionID-1)) {
				s.tryWrite(packet)
			}
		}
	case "minecraft:milk_bucket":
		for _, packet := range s.clearEffects() {
			s.tryWrite(packet)
		}
		s.replaceConsumedWith(slot, "minecraft:bucket")
		// 原版 CriteriaTriggers.CONSUME_ITEM 在 finishUsingItem 消耗前触发。
		advancementTriggerConsumeItem(s.server, s, stack)
		health, food, saturation := s.healthStatus()
		s.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
		return
	case "minecraft:honey_bottle":
		if packet := s.removeEffect(registry.MobEffectPoison); packet != nil {
			s.tryWrite(packet)
		}
		s.eatFoodAllowFull(stack.ItemID, true)
		s.replaceConsumedWith(slot, "minecraft:glass_bottle")
		advancementTriggerConsumeItem(s.server, s, stack)
		return
	case "minecraft:chorus_fruit":
		// 原版紫颂果：食用后随机传送（最多 16 次尝试，16 格内），即使饥饿值
		// 已满也可食用，并施加 1 秒物品冷却。
		if !s.eatFoodAllowFull(stack.ItemID, true) {
			return
		}
		if s.server != nil {
			s.server.teleportChorusFruit(s)
		}
		s.chorusFruitCooldown.Store(chorusFruitCooldownTicks)
		s.tryWrite(protocol.EncodeSetCooldown("minecraft:chorus_fruit", chorusFruitCooldownTicks))
	case "minecraft:suspicious_stew":
		// 原版可疑炖菜：食用后按 suspicious_stew_effects 组件逐条施加效果
		//（等级 0、非环境效果）。组件缺失或损坏时仅正常食用。
		if !s.eatFood(stack.ItemID) {
			return
		}
		if stewEffects, ok := stack.SuspiciousStewEffects(); ok {
			for _, effect := range stewEffects {
				if packet := s.applyEffect(effect.Effect, effect.Duration, 0, false); packet != nil {
					s.tryWrite(packet)
				}
			}
		}
	case "minecraft:ominous_bottle":
		// 原版不祥之瓶：不祥之兆持续 120000 tick，等级来自
		// ominous_bottle_amplifier（0–4）；组件损坏时按 0 级处理。
		amplifier, ok := stack.OminousBottleAmplifier()
		if !ok {
			amplifier = 0
		}
		if packet := s.applyEffect(registry.MobEffectBadOmen, 120000, amplifier, false); packet != nil {
			s.tryWrite(packet)
		}
		s.replaceConsumedWith(slot, "minecraft:glass_bottle")
		advancementTriggerConsumeItem(s.server, s, stack)
		return
	default:
		if name == "minecraft:golden_apple" || name == "minecraft:enchanted_golden_apple" {
			// 金苹果即使饥饿值已满也可以食用；效果仍应结算。
			s.eatFoodAllowFull(stack.ItemID, true)
		} else if !s.eatFood(stack.ItemID) {
			return // 不再是食物或已吃饱
		}
		if name == "minecraft:golden_apple" {
			for _, packet := range s.server.applyPotionEffects(s, []registry.PotionEffect{
				{ID: registry.MobEffectAbsorption, Duration: 2400, Amplifier: 0},
				{ID: registry.MobEffectRegeneration, Duration: 100, Amplifier: 1},
			}) {
				s.tryWrite(packet)
			}
		} else if name == "minecraft:enchanted_golden_apple" {
			for _, packet := range s.server.applyPotionEffects(s, []registry.PotionEffect{
				{ID: registry.MobEffectAbsorption, Duration: 2400, Amplifier: 3},
				{ID: registry.MobEffectRegeneration, Duration: 400, Amplifier: 1},
				{ID: registry.MobEffectResistance, Duration: 6000, Amplifier: 0},
				{ID: registry.MobEffectFireResistance, Duration: 6000, Amplifier: 0},
			}) {
				s.tryWrite(packet)
			}
		}
	}
	// 药水、炖菜、紫颂果与普通食物走到这里才实际扣除物品。先保存扣除前
	// 的堆栈：触发器按原版语义使用消耗前堆栈，而奖励物品可能合并进当前槽位，
	// 必须在写回消耗结果之后再求值，避免覆盖奖励。
	consumed := stack
	stack.Count--
	if stack.Count <= 0 {
		stack = item.Empty()
	}
	s.inventory.Set(slot, stack)
	s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), stack.AppendSlot(nil)))
	health, food, saturation := s.healthStatus()
	s.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
	advancementTriggerConsumeItem(s.server, s, consumed)
	if name != "" {
		slog.Debug("player consumed item", "name", s.name, "item", name)
	}
}

// cancelEating 取消进行中的进食（释放动作/切换物品/死亡等）。
func (s *session) cancelEating() {
	s.useMu.Lock()
	s.eating = false
	s.useMu.Unlock()
	if s.server != nil {
		s.server.syncLivingFlags(s)
	}
}

// cancelUseItem 取消全部使用状态（进食/刷拭/望远镜/弓蓄力/盾牌格挡/收纳袋长按）。
// 由读循环调用。
func (s *session) cancelUseItem() {
	// 先清除蓄力标志再同步 living flags：stopSpyglass 会在清除自己的位后
	// 按剩余状态重算并广播，避免“已取消的拉弓”被当成主手使用中再发一包。
	wasCharging := s.bowCharging || s.crossbowCharging || s.tridentCharging
	s.bowCharging = false
	s.crossbowCharging = false
	s.tridentCharging = false
	if s.server != nil {
		s.server.cancelBrushing(s)
		s.server.stopSpyglass(s)
	}
	s.useMu.Lock()
	wasEating := s.eating
	s.eating = false
	s.bundleUsing = false
	s.useMu.Unlock()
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
	pages := make([]string, 0, count)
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
	if player == nil || edit.Slot < 0 || edit.Slot >= item.InventorySlots {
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
	stack := player.inventory.Get(slot)
	name, known := registry.ItemName(stack.ItemID)
	if !known || name != "minecraft:writable_book" {
		return
	}
	if !edit.HasTitle {
		updated := stack.WithWritableBookPages(edit.Pages)
		player.inventory.Set(slot, updated)
		player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(nil)))
		return
	}
	// 签名：作者是玩家名、代数 0、resolved=false；页列表取本包的最终内容
	// （客户端可能从未发送过中间编辑包），原版用新的成书堆栈替换原槽位。
	updated, ok := stack.SignWritableBookPages(edit.Title, player.name, edit.Pages)
	if !ok {
		return
	}
	player.inventory.Set(slot, updated)
	player.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(nil)))
}
