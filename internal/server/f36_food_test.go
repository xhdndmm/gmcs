//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// f36FoodTaskSession 创建一个不接入网络的会话，便于直接驱动 completeEating。
func f36FoodTaskSession(t *testing.T, name string, food int32) *session {
	t.Helper()
	return &session{
		name:       name,
		writer:     &bytes.Buffer{},
		food:       food,
		saturation: 0,
	}
}

// f36FoodTaskEat 完成一次进食（跳过使用时长），返回结算后的槽位内容。
func f36FoodTaskEat(t *testing.T, player *session, name string) item.Stack {
	t.Helper()
	stack := testStack(t, name, 1)
	player.inventory.Set(0, stack)
	player.beginEatingAt(0, stack.ItemID, time.Now().Add(-time.Second))
	player.completeEating()
	return player.inventory.Get(0)
}

// TestF36FoodSaturationAndNutrition 验证食物按官方 minecraft:food 数值恢复
// 饥饿值与饱和度，并验证鱼桶食用后返还空桶。
func TestF36FoodSaturationAndNutrition(t *testing.T) {
	cases := []struct {
		name       string
		nutrition  int32
		saturation float32
		remainder  string
	}{
		{"minecraft:apple", 4, 2.4, ""},
		{"minecraft:golden_carrot", 6, 14.400001, ""},
		{"minecraft:cod_bucket", 2, 0.4, "minecraft:bucket"},
	}
	for _, tc := range cases {
		player := f36FoodTaskSession(t, "F36Food", 10)
		slot := f36FoodTaskEat(t, player, tc.name)
		_, food, saturation := player.healthStatus()
		if food != 10+tc.nutrition {
			t.Fatalf("%s 饥饿值 = %d, want %d", tc.name, food, 10+tc.nutrition)
		}
		if saturation != tc.saturation {
			t.Fatalf("%s 饱和度 = %v, want %v", tc.name, saturation, tc.saturation)
		}
		if tc.remainder != "" {
			want := mustItemID(t, tc.remainder)
			if slot.ItemID != want || slot.Count != 1 {
				t.Fatalf("%s 食用后槽位 = %+v, want %s×1", tc.name, slot, tc.remainder)
			}
		} else if !slot.IsEmpty() {
			t.Fatalf("%s 食用后槽位 = %+v, want 空", tc.name, slot)
		}
	}
}

// TestF36FoodPufferfishAppliesHungerNauseaPoison 验证河豚必定施加
// 饥饿 III/反胃 I 15 秒与中毒 II 60 秒（原版 on_consume_effects）。
func TestF36FoodPufferfishAppliesHungerNauseaPoison(t *testing.T) {
	player := f36FoodTaskSession(t, "F36Puffer", 10)
	f36FoodTaskEat(t, player, "minecraft:pufferfish")
	if got := player.effectLevel(registry.MobEffectHunger); got != 3 {
		t.Fatalf("河豚饥饿等级 = %d, want 3", got)
	}
	if got := effectDurationOf(player, registry.MobEffectHunger); got != 300 {
		t.Fatalf("河豚饥饿时长 = %d, want 300", got)
	}
	if got := player.effectLevel(registry.MobEffectNausea); got != 1 {
		t.Fatalf("河豚反胃等级 = %d, want 1", got)
	}
	if got := effectDurationOf(player, registry.MobEffectNausea); got != 300 {
		t.Fatalf("河豚反胃时长 = %d, want 300", got)
	}
	if got := player.effectLevel(registry.MobEffectPoison); got != 2 {
		t.Fatalf("河豚中毒等级 = %d, want 2", got)
	}
	if got := effectDurationOf(player, registry.MobEffectPoison); got != 1200 {
		t.Fatalf("河豚中毒时长 = %d, want 1200", got)
	}
}

// TestF36FoodConsumeEffectChances 验证毒马铃薯/蜘蛛眼/腐肉/生鸡肉的概率
// 与效果数值来自原版 on_consume_effects，并覆盖概率边界判定。
func TestF36FoodConsumeEffectChances(t *testing.T) {
	cases := []struct {
		item   string
		effect int32
		ticks  int32
		chance int
	}{
		{"minecraft:rotten_flesh", registry.MobEffectHunger, 600, 80},
		{"minecraft:chicken", registry.MobEffectHunger, 600, 30},
		{"minecraft:spider_eye", registry.MobEffectPoison, 100, 100},
		{"minecraft:poisonous_potato", registry.MobEffectPoison, 100, 60},
	}
	for _, tc := range cases {
		profile, ok := foodConsumeProfileFor(mustItemID(t, tc.item))
		if !ok {
			t.Fatalf("%s 缺少 consume profile", tc.item)
		}
		found := false
		for _, effect := range profile.Effects {
			if effect.ID != tc.effect {
				continue
			}
			found = true
			if effect.Duration != tc.ticks || effect.ChancePercent != tc.chance {
				t.Fatalf("%s 效果 = %+v, want duration=%d chance=%d",
					tc.item, effect, tc.ticks, tc.chance)
			}
		}
		if !found {
			t.Fatalf("%s 缺少效果 %d", tc.item, tc.effect)
		}
	}

	chanceCases := []struct {
		roll, chance int
		want         bool
	}{
		{0, 0, false},
		{0, 30, true},
		{29, 30, true},
		{30, 30, false},
		{79, 80, true},
		{80, 80, false},
		{99, 100, true},
	}
	for _, tc := range chanceCases {
		if got := foodChanceApplies(tc.roll, tc.chance); got != tc.want {
			t.Fatalf("foodChanceApplies(%d,%d) = %v, want %v", tc.roll, tc.chance, got, tc.want)
		}
	}
}

// TestF36FoodUseDurationsAndAnimations 验证干海带 0.8 秒、蜂蜜瓶 2.0 秒、
// 其余食物/饮品默认 1.6 秒，以及饮用/进食动画分类。
func TestF36FoodUseDurationsAndAnimations(t *testing.T) {
	cases := []struct {
		item      string
		duration  time.Duration
		animation foodUseAnimation
	}{
		{"minecraft:bread", 1600 * time.Millisecond, foodUseAnimationEat},
		{"minecraft:dried_kelp", 800 * time.Millisecond, foodUseAnimationEat},
		{"minecraft:honey_bottle", 2 * time.Second, foodUseAnimationDrink},
		{"minecraft:milk_bucket", 1600 * time.Millisecond, foodUseAnimationDrink},
		{"minecraft:potion", 1600 * time.Millisecond, foodUseAnimationDrink},
		{"minecraft:ominous_bottle", 1600 * time.Millisecond, foodUseAnimationDrink},
	}
	for _, tc := range cases {
		id := mustItemID(t, tc.item)
		if got := foodUseDuration(id); got != tc.duration {
			t.Fatalf("%s 使用时长 = %v, want %v", tc.item, got, tc.duration)
		}
		if got := foodUseAnimationFor(id); got != tc.animation {
			t.Fatalf("%s 动画 = %d, want %d", tc.item, got, tc.animation)
		}
	}

	if got := foodUseDuration(mustItemID(t, "minecraft:stone")); got != 0 {
		t.Fatalf("非食物的使用时长 = %v, want 0", got)
	}

	// beginEating 应把物品对应的时长写入截止时刻。
	player := &session{}
	start := time.Now()
	player.beginEating(0, mustItemID(t, "minecraft:honey_bottle"))
	player.useMu.Lock()
	deadline := player.eatDeadline
	player.useMu.Unlock()
	if elapsed := deadline.Sub(start); elapsed < 1900*time.Millisecond || elapsed > 2200*time.Millisecond {
		t.Fatalf("蜂蜜瓶进食截止时长 = %v, want 约 2s", elapsed)
	}
}

// TestF36FoodFishBucketRemainder 验证鱼桶食用后返还空桶（use_remainder）；
// 河豚桶额外施加河豚的饥饿/反胃/中毒。
func TestF36FoodFishBucketRemainder(t *testing.T) {
	for _, tc := range []struct {
		name      string
		nutrition int32
	}{
		{"minecraft:cod_bucket", 2},
		{"minecraft:salmon_bucket", 2},
		{"minecraft:tropical_fish_bucket", 1},
	} {
		player := f36FoodTaskSession(t, "F36Bucket", 10)
		slot := f36FoodTaskEat(t, player, tc.name)
		if want := mustItemID(t, "minecraft:bucket"); slot.ItemID != want || slot.Count != 1 {
			t.Fatalf("%s 食用后槽位 = %+v, want 空桶×1", tc.name, slot)
		}
		if _, food, _ := player.healthStatus(); food != 10+tc.nutrition {
			t.Fatalf("%s 食用后饥饿值 = %d, want %d", tc.name, food, 10+tc.nutrition)
		}
	}

	player := f36FoodTaskSession(t, "F36PufferBucket", 10)
	slot := f36FoodTaskEat(t, player, "minecraft:pufferfish_bucket")
	if want := mustItemID(t, "minecraft:bucket"); slot.ItemID != want || slot.Count != 1 {
		t.Fatalf("河豚桶食用后槽位 = %+v, want 空桶×1", slot)
	}
	if player.effectLevel(registry.MobEffectHunger) != 3 ||
		player.effectLevel(registry.MobEffectNausea) != 1 ||
		player.effectLevel(registry.MobEffectPoison) != 2 {
		t.Fatal("河豚桶未施加河豚的饥饿/反胃/中毒效果")
	}
}

// TestF36FoodCampfireCooksFish 验证营火把生鳕鱼/生鲑鱼烤成熟鱼（原版
// *_from_campfire_cooking 配方，600 tick），且不接受不是配方的鱼桶。
func TestF36FoodCampfireCooksFish(t *testing.T) {
	spec := newCampfireTestSpec(t)
	x, y, z := placeCampfireAtNearSpawn(t, spec)
	for _, raw := range []string{"minecraft:cod", "minecraft:salmon"} {
		holdCampfireItem(spec, item.Stack{ItemID: campfireItemID(t, raw), Count: 1})
		if !useCampfire(spec, x, y, z) {
			t.Fatalf("%s 应能放入营火", raw)
		}
	}

	holdCampfireItem(spec, item.Stack{ItemID: campfireItemID(t, "minecraft:cod_bucket"), Count: 1})
	if useCampfire(spec, x, y, z) {
		t.Fatal("营火不应接受没有营火配方的鱼桶")
	}
	if held := spec.player.inventory.Get(spec.player.selectedHotbarSlot()); held.Count != 1 {
		t.Fatalf("鱼桶被误消耗：%+v", held)
	}

	for i := 0; i < campfireFallbackCookTicks; i++ {
		spec.server.tickCampfires()
	}
	want := map[int32]bool{
		campfireItemID(t, "minecraft:cooked_cod"):    false,
		campfireItemID(t, "minecraft:cooked_salmon"): false,
	}
	for _, drop := range campfireDroppedItems(spec) {
		if _, ok := want[drop.ItemID]; ok && drop.Count == 1 {
			want[drop.ItemID] = true
		}
	}
	for id, found := range want {
		if !found {
			t.Fatalf("营火未产出熟鱼物品 %d（drops=%+v）", id, campfireDroppedItems(spec))
		}
	}
}

// TestF36FoodFishingBookEnchantLevels 验证钓鱼宝藏附魔书按原版
// enchant_with_levels 的 5–17 等级预算近似选择等级，且不超过附魔上限；
// 普通宝藏附魔（弓/鱼竿）仍保持 1..max。
func TestF36FoodFishingBookEnchantLevels(t *testing.T) {
	server := &Server{}
	seenAboveOne := false
	for i := 0; i < 200; i++ {
		level := server.fishingBookEnchantLevel(5)
		if level < 1 || level > 5 {
			t.Fatalf("附魔书等级预算结果 = %d, want 1..5", level)
		}
		if level > 1 {
			seenAboveOne = true
		}
	}
	if !seenAboveOne {
		t.Fatal("等级预算从未超过 1，enchant_with_levels 近似未生效")
	}
	if got := server.fishingBookEnchantLevel(1); got != 1 {
		t.Fatalf("上限 1 的附魔等级 = %d, want 1", got)
	}

	book := testStack(t, "minecraft:enchanted_book", 1)
	for i := 0; i < 100; i++ {
		stack := book
		server.enchantFishingTreasure(&stack)
		if len(stack.Enchantments) != 1 {
			t.Fatalf("附魔书附魔数量 = %d, want 1", len(stack.Enchantments))
		}
		entry := stack.Enchantments[0]
		if maxLevel, ok := registry.EnchantmentMaxLevel(entry.ID); ok && entry.Level > maxLevel {
			t.Fatalf("附魔书等级 %d 超过上限 %d", entry.Level, maxLevel)
		}
	}
}
