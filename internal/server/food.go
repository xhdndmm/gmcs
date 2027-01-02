//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// 食物/饮品的使用参数与进食后的附加效果。
//
// 原版 1.21.11 的 minecraft:consumable 组件定义 consume_seconds、animation
// 与 on_consume_effects；minecraft:use_remainder 定义鱼桶等物品食用后返还的
// 容器。本文件的数值来自官方物品数据/原版 FoodData 与 Consumable 行为，
// 但仓库的注册表生成器目前只导出 minecraft:food 的营养/饱和度，因此把
// 不在默认值内的少量条目手写在 server 层；这些手写值尚未由生成器自动
// 与 1.21.11 items.json 对拍。

// eatDuration 是原版 consumable 组件的默认使用时长（1.6 秒 = 32 tick）。
// 干海带（0.8 秒）与蜂蜜瓶（2.0 秒）覆盖该值，见 foodConsumeProfiles。
const eatDuration = 1600 * time.Millisecond

// foodUseAnimation 是原版 consumable.animation 的服务器侧镜像。
// 客户端根据物品组件选择进食/饮用动画；服务器只用它描述使用过程，
// 不额外发送动画包（LivingEntity 的 USING_ITEM 已由 syncLivingFlags 同步）。
type foodUseAnimation uint8

const (
	foodUseAnimationEat foodUseAnimation = iota
	foodUseAnimationDrink
)

// foodConsumeEffect 是 on_consume_effects 中的一条 apply_effects 条目。
// ChancePercent 为 0–100 的整数概率：原版概率使用 nextFloat()，这里按
// 1/100 粒度离散化，便于测试边界且与原版数值（0.3/0.6/0.8）等价。
type foodConsumeEffect struct {
	ID            int32
	Duration      int32
	Amplifier     int32
	ChancePercent int
}

// foodConsumeProfile 描述一种可食用/可饮用物品的使用过程。
type foodConsumeProfile struct {
	Duration  time.Duration
	Animation foodUseAnimation
	// Remainder 是 use_remainder 返还的物品名；空表示不返还容器。
	Remainder string
	Effects   []foodConsumeEffect
}

// foodConsumeProfiles 覆盖默认 1.6 秒进食之外的条目。
//
// 原版依据：
//   - 干海带 consumable.consume_seconds = 0.8；
//   - 蜂蜜瓶 consumable.consume_seconds = 2.0，饮用后清除中毒；
//   - 药水/牛奶桶/不祥之瓶为 drink 动画，默认 1.6 秒；
//   - 腐肉 80% 概率饥饿 I 30 秒，生鸡肉 30% 概率饥饿 I 30 秒；
//   - 蜘蛛眼 100% 中毒 I 5 秒，毒马铃薯 60% 概率中毒 I 5 秒；
//   - 河豚饥饿 III/反胃 I 15 秒、中毒 II 60 秒（全部必定施加）；
//   - 鱼桶食用后返还空桶；河豚桶按河豚的 on_consume_effects 近似
//     （注册表未导出 consumable 组件，鱼桶效果按同种鱼处理）。
var foodConsumeProfiles = map[string]foodConsumeProfile{
	"minecraft:dried_kelp": {
		Duration:  800 * time.Millisecond,
		Animation: foodUseAnimationEat,
	},
	"minecraft:honey_bottle": {
		Duration:  2 * time.Second,
		Animation: foodUseAnimationDrink,
	},
	"minecraft:milk_bucket": {
		Duration:  eatDuration,
		Animation: foodUseAnimationDrink,
	},
	"minecraft:potion": {
		Duration:  eatDuration,
		Animation: foodUseAnimationDrink,
	},
	"minecraft:ominous_bottle": {
		Duration:  eatDuration,
		Animation: foodUseAnimationDrink,
	},
	"minecraft:rotten_flesh": {
		Effects: []foodConsumeEffect{
			{ID: registry.MobEffectHunger, Duration: 600, ChancePercent: 80},
		},
	},
	"minecraft:chicken": {
		Effects: []foodConsumeEffect{
			{ID: registry.MobEffectHunger, Duration: 600, ChancePercent: 30},
		},
	},
	"minecraft:spider_eye": {
		Effects: []foodConsumeEffect{
			{ID: registry.MobEffectPoison, Duration: 100, ChancePercent: 100},
		},
	},
	"minecraft:poisonous_potato": {
		Effects: []foodConsumeEffect{
			{ID: registry.MobEffectPoison, Duration: 100, ChancePercent: 60},
		},
	},
	"minecraft:pufferfish": {
		Effects: []foodConsumeEffect{
			{ID: registry.MobEffectHunger, Duration: 300, Amplifier: 2, ChancePercent: 100},
			{ID: registry.MobEffectNausea, Duration: 300, ChancePercent: 100},
			{ID: registry.MobEffectPoison, Duration: 1200, Amplifier: 1, ChancePercent: 100},
		},
	},
	"minecraft:cod_bucket": {
		Remainder: "minecraft:bucket",
	},
	"minecraft:salmon_bucket": {
		Remainder: "minecraft:bucket",
	},
	"minecraft:tropical_fish_bucket": {
		Remainder: "minecraft:bucket",
	},
	"minecraft:pufferfish_bucket": {
		Remainder: "minecraft:bucket",
		Effects: []foodConsumeEffect{
			{ID: registry.MobEffectHunger, Duration: 300, Amplifier: 2, ChancePercent: 100},
			{ID: registry.MobEffectNausea, Duration: 300, ChancePercent: 100},
			{ID: registry.MobEffectPoison, Duration: 1200, Amplifier: 1, ChancePercent: 100},
		},
	},
}

var foodConsumeProfilesByID = sync.OnceValue(func() map[int32]foodConsumeProfile {
	table := make(map[int32]foodConsumeProfile, len(foodConsumeProfiles))
	for name, profile := range foodConsumeProfiles {
		id, err := registry.ItemID(name)
		if err != nil {
			continue
		}
		if profile.Duration <= 0 {
			profile.Duration = eatDuration
		}
		table[id] = profile
	}
	return table
})

type r1808FoodProfileEntry struct {
	profile foodConsumeProfile
	ok      bool
}

var r1808FoodProfileTable = sync.OnceValue(func() []r1808FoodProfileEntry {
	var maxID int32
	for id := range foodConsumeProfilesByID() {
		if id > maxID {
			maxID = id
		}
	}
	for _, name := range registry.ItemNames() {
		if id, err := registry.ItemID(name); err == nil && id > maxID {
			maxID = id
		}
	}
	table := make([]r1808FoodProfileEntry, maxID+1)
	for id := int32(1); id <= maxID; id++ {
		if _, ok := registry.Food(id); ok {
			table[id] = r1808FoodProfileEntry{
				profile: foodConsumeProfile{Duration: eatDuration, Animation: foodUseAnimationEat},
				ok:      true,
			}
		}
	}
	for id, profile := range foodConsumeProfilesByID() {
		if id >= 0 && int(id) < len(table) {
			table[id] = r1808FoodProfileEntry{profile: profile, ok: true}
		}
	}
	return table
})

// foodConsumeProfileFor 返回物品的使用参数。所有带 minecraft:food 组件的
// 物品默认使用 1.6 秒进食动画；非食物但可饮用的药水/牛奶/不祥之瓶由表
// 显式覆盖。
func foodConsumeProfileFor(itemID int32) (foodConsumeProfile, bool) {
	if itemID >= 0 {
		table := r1808FoodProfileTable()
		if int(itemID) < len(table) {
			e := table[itemID]
			return e.profile, e.ok
		}
	}
	return foodConsumeProfile{}, false
}

// foodUseDuration 返回一次进食/饮用的使用时长（原版 consume_seconds）；
// 不是可食用/可饮用物品时返回 0。
func foodUseDuration(itemID int32) time.Duration {
	profile, ok := foodConsumeProfileFor(itemID)
	if !ok || profile.Duration <= 0 {
		return 0
	}
	return profile.Duration
}

// foodUseAnimationFor 返回进食/饮用动画类型（测试与行为审计用）。
func foodUseAnimationFor(itemID int32) foodUseAnimation {
	profile, ok := foodConsumeProfileFor(itemID)
	if !ok {
		return foodUseAnimationEat
	}
	return profile.Animation
}

// foodChanceApplies 判断一次 0–100 概率判定是否命中。原版 apply_effects
// 使用 random.nextFloat() < probability；gmcs 用 nextInt(100) 实现同等
// 概率，roll 必须落在 [0,100)。
func foodChanceApplies(roll, chancePercent int) bool {
	if chancePercent >= 100 {
		return true
	}
	if chancePercent <= 0 || roll < 0 || roll >= 100 {
		return false
	}
	return roll < chancePercent
}

// applyFoodConsumeEffects 结算食物的 on_consume_effects。只由 completeEating
// 在 eatFood 成功之后调用：饥饿值已满导致的提前返回不应施加效果。
func (s *session) applyFoodConsumeEffects(stack item.Stack) {
	if s == nil {
		return
	}
	profile, ok := foodConsumeProfileFor(stack.ItemID)
	if !ok {
		return
	}
	for _, effect := range profile.Effects {
		if effect.Duration <= 0 || effect.Amplifier < 0 {
			continue
		}
		if effect.ChancePercent < 100 {
			// 测试中的裸 session 没有 Server 随机源；概率效果无法判定时
			// 按原版“未命中”处理，保证确定性与并发安全。
			if s.server == nil || !foodChanceApplies(s.server.nextInt(100), effect.ChancePercent) {
				continue
			}
		}
		if packet := s.applyEffect(effect.ID, effect.Duration, effect.Amplifier, false); packet != nil {
			s.tryWrite(packet)
		}
	}
}
