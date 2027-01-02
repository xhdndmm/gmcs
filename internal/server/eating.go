//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"context"
	"log/slog"
	"sync"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

type r1808EatingIDs struct {
	potion               int32
	milkBucket           int32
	honeyBottle          int32
	chorusFruit          int32
	suspiciousStew       int32
	ominousBottle        int32
	goldenApple          int32
	enchantedGoldenApple int32
}

func r1808LookupItemID(name string) int32 {
	id, err := registry.ItemID(name)
	if err != nil || id <= 0 {
		return -1
	}
	return id
}

var r1808EatingItemTable = sync.OnceValue(func() r1808EatingIDs {
	return r1808EatingIDs{
		potion:               r1808LookupItemID("minecraft:potion"),
		milkBucket:           r1808LookupItemID("minecraft:milk_bucket"),
		honeyBottle:          r1808LookupItemID("minecraft:honey_bottle"),
		chorusFruit:          r1808LookupItemID("minecraft:chorus_fruit"),
		suspiciousStew:       r1808LookupItemID("minecraft:suspicious_stew"),
		ominousBottle:        r1808LookupItemID("minecraft:ominous_bottle"),
		goldenApple:          r1808LookupItemID("minecraft:golden_apple"),
		enchantedGoldenApple: r1808LookupItemID("minecraft:enchanted_golden_apple"),
	}
})

// 进食/饮用使用过程（原版 LivingEntity.startUsingItem → completeUsingItem）。
//
// 使用时长由 foodConsumeProfileFor 决定：绝大多数食物/饮品 1.6 秒，
// 干海带 0.8 秒、蜂蜜瓶 2.0 秒（原版 consumable.consume_seconds）。
// 完成时按物品分支结算：药水效果、牛奶/蜂蜜瓶/鱼桶的 use_remainder、
// 食物营养/饱和度以及 on_consume_effects（饥饿/中毒等）。读取循环每收到
// 一个数据包调用 updateEating；到达截止时刻后由 completeEating 结算。

// beginEating 开始一次进食；deadline 由物品的 consume_seconds 决定。
// 字段受 useMu 保护。
func (s *session) beginEating(slot int, itemID int32) {
	if s == nil {
		return
	}
	duration := foodUseDuration(itemID)
	if duration <= 0 {
		duration = eatDuration
	}
	s.beginEatingAt(slot, itemID, time.Now().Add(duration))
}

// beginEatingAt 以指定完成时刻开始进食（测试可绕过等待）。
func (s *session) beginEatingAt(slot int, itemID int32, deadline time.Time) {
	if s == nil || s.isDead() || s.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	s.useMu.Lock()
	s.eating = true
	s.eatingSlot = slot
	s.eatingItemID = itemID
	s.eatDeadline = deadline
	s.useMu.Unlock()
}

// isEating 返回是否正在进行进食（并发安全）。
func (s *session) isEating() bool {
	if s == nil {
		return false
	}
	s.useMu.Lock()
	eating := s.eating
	s.useMu.Unlock()
	return eating
}

// updateEating 由读循环在每个数据包后调用：到时完成进食。
func (s *session) updateEating() {
	s.useMu.Lock()
	if !s.eating {
		s.useMu.Unlock()
		return
	}
	deadline := s.eatDeadline
	s.useMu.Unlock()
	if time.Now().Before(deadline) {
		return
	}
	s.completeEating()
}

var (
	goldenAppleEffects = []registry.PotionEffect{
		{ID: registry.MobEffectAbsorption, Duration: 2400, Amplifier: 0},
		{ID: registry.MobEffectRegeneration, Duration: 100, Amplifier: 1},
	}
	enchantedGoldenAppleEffects = []registry.PotionEffect{
		{ID: registry.MobEffectAbsorption, Duration: 2400, Amplifier: 3},
		{ID: registry.MobEffectRegeneration, Duration: 400, Amplifier: 1},
		{ID: registry.MobEffectResistance, Duration: 6000, Amplifier: 0},
		{ID: registry.MobEffectFireResistance, Duration: 6000, Amplifier: 0},
	}
)

// completeEating 结算进食：消耗物品并应用饥饿/生命恢复，同步物品槽与状态。
func (s *session) completeEating() {
	if s == nil {
		return
	}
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
	if s.isDead() || s.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	stack := s.inventory.Get(slot)
	if stack.IsEmpty() || stack.ItemID != itemID {
		return // 物品已被移动/替换
	}
	ids := r1808EatingItemTable()
	switch itemID {
	case ids.potion:
		potionID := stack.PotionID
		if potionID > 0 && s.server != nil {
			for _, packet := range s.server.applyPotionEffects(s, registry.PotionEffectList(potionID-1)) {
				s.tryWrite(packet)
			}
		}
	case ids.milkBucket:
		if !s.replaceGlassBottleWithMatching(slot, itemID, "minecraft:bucket") {
			return
		}
		for _, packet := range s.clearEffects() {
			s.tryWrite(packet)
		}
		s.r1808EmitConsumeVibrationByID(itemID)
		// 原版 CriteriaTriggers.CONSUME_ITEM 在 finishUsingItem 消耗前触发。
		advancementTriggerConsumeItem(s.server, s, stack)
		health, food, saturation := s.healthStatus()
		s.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
		return
	case ids.honeyBottle:
		if !s.replaceGlassBottleWithMatching(slot, itemID, "minecraft:glass_bottle") {
			return
		}
		if packet := s.removeEffect(registry.MobEffectPoison); packet != nil {
			s.tryWrite(packet)
		}
		s.eatFoodAllowFull(stack.ItemID, true)
		s.r1808EmitConsumeVibrationByID(itemID)
		advancementTriggerConsumeItem(s.server, s, stack)
		return
	case ids.chorusFruit:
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
	case ids.suspiciousStew:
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
	case ids.ominousBottle:
		// 原版不祥之瓶：不祥之兆持续 120000 tick，等级来自
		// ominous_bottle_amplifier（0–4）；组件损坏时按 0 级处理。
		if !s.replaceGlassBottleWithMatching(slot, itemID, "minecraft:glass_bottle") {
			return
		}
		amplifier, ok := stack.OminousBottleAmplifier()
		if !ok {
			amplifier = 0
		}
		if packet := s.applyEffect(registry.MobEffectBadOmen, 120000, amplifier, false); packet != nil {
			s.tryWrite(packet)
		}
		s.r1808EmitConsumeVibrationByID(itemID)
		advancementTriggerConsumeItem(s.server, s, stack)
		return
	default:
		isGoldenApple := itemID == ids.goldenApple
		isEnchantedGoldenApple := itemID == ids.enchantedGoldenApple
		if isGoldenApple || isEnchantedGoldenApple {
			// 金苹果即使饥饿值已满也可以食用；效果仍应结算。
			s.eatFoodAllowFull(stack.ItemID, true)
		} else if !s.eatFood(stack.ItemID) {
			return // 不再是食物或已吃饱
		}
		// on_consume_effects：腐肉/生鸡肉/蜘蛛眼/毒马铃薯/河豚与鱼桶的
		// 饥饿、中毒、反胃；普通食物没有条目。
		s.applyFoodConsumeEffects(stack)
		if isGoldenApple && s.server != nil {
			for _, packet := range s.server.applyPotionEffects(s, goldenAppleEffects) {
				s.tryWrite(packet)
			}
		} else if isEnchantedGoldenApple && s.server != nil {
			for _, packet := range s.server.applyPotionEffects(s, enchantedGoldenAppleEffects) {
				s.tryWrite(packet)
			}
		}
	}
	// 药水、炖菜、紫颂果与普通食物走到这里才实际扣除物品。先保存扣除前
	// 的堆栈：触发器按原版语义使用消耗前堆栈，而奖励物品可能合并进当前槽位，
	// 必须在写回消耗结果之后再求值，避免覆盖奖励。
	consumed := stack
	profile, hasProfile := foodConsumeProfileFor(stack.ItemID)
	if hasProfile && profile.Remainder != "" {
		// use_remainder：鱼桶等 max_stack_size=1 的容器替换为空桶；
		// replaceGlassBottleWithMatching 同时处理异常堆叠（数量 >1 时拆分返还）。
		if !s.replaceGlassBottleWithMatching(slot, itemID, profile.Remainder) {
			return
		}
	} else {
		updated, ok := s.inventory.ConsumeMatching(slot, itemID, 1)
		if !ok {
			return
		}
		var slotBuf [64]byte
		s.tryWrite(protocol.EncodeSetPlayerInventory(int32(slot), updated.AppendSlot(slotBuf[:0])))
	}
	health, food, saturation := s.healthStatus()
	s.tryWrite(protocol.EncodeUpdateHealth(health, food, saturation))
	s.r1808EmitConsumeVibrationByID(itemID)
	advancementTriggerConsumeItem(s.server, s, consumed)
	if slog.Default().Enabled(context.Background(), slog.LevelDebug) {
		if name, _ := registry.ItemName(itemID); name != "" {
			slog.Debug("player consumed item", "name", s.name, "item", name)
		}
	}
}

func (s *session) r1808EmitConsumeVibrationByID(itemID int32) {
	if s == nil || s.server == nil {
		return
	}
	ids := r1808EatingItemTable()
	kind := vibrationEat
	switch itemID {
	case ids.potion, ids.milkBucket, ids.honeyBottle, ids.ominousBottle:
		kind = vibrationDrink
	}
	x, y, z, _, _ := s.playerPosition()
	s.server.emitVibration(s.dimensionID(), x, y, z, kind)
}

// emitConsumeVibration 在玩家完成进食/饮用时发出原版 GameEvent.EAT/DRINK
// 振动，供幽匿传感器/尖啸者/监守者接收。
func (s *session) emitConsumeVibration(itemName string) {
	if s == nil || s.server == nil {
		return
	}
	kind := vibrationEat
	switch itemName {
	case "minecraft:potion", "minecraft:milk_bucket", "minecraft:honey_bottle", "minecraft:ominous_bottle":
		kind = vibrationDrink
	}
	x, y, z, _, _ := s.playerPosition()
	s.server.emitVibration(s.dimensionID(), x, y, z, kind)
}

// cancelEating 取消进行中的进食（释放动作/切换物品/死亡等）。
func (s *session) cancelEating() {
	if s == nil {
		return
	}
	s.useMu.Lock()
	s.eating = false
	s.useMu.Unlock()
	if s.server != nil {
		s.server.syncLivingFlags(s)
	}
}
