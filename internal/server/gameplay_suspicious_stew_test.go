//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 可疑炖菜（minecraft:suspicious_stew）行为测试：
//   - 食用后按 suspicious_stew_effects 组件逐条施加效果（等级 0，即 I 级）；
//   - 组件缺失/为空/损坏时仍正常食用（恢复饥饿值、消耗 1 个），不施加效果；
//   - 非炖菜食物不施加任何效果。

// suspiciousStewStack 返回带指定效果列表的可疑炖菜（空列表表示无组件）。
func suspiciousStewStack(t *testing.T, effects []item.StewEffect) item.Stack {
	t.Helper()
	stack := item.Stack{ItemID: mustItemID(t, "minecraft:suspicious_stew"), Count: 1}
	return stack.WithSuspiciousStewEffects(effects)
}

// consumeSuspiciousStew 完成一次进食（跳过 1.6 秒使用过程），返回会话与
// 进食后的槽位内容。
func consumeSuspiciousStew(t *testing.T, stack item.Stack) (*session, item.Stack) {
	t.Helper()
	player := &session{writer: &bytes.Buffer{}}
	player.inventory.Set(0, stack)
	player.beginEating(0, stack.ItemID)
	player.completeEating()
	return player, player.inventory.Get(0)
}

// TestSuspiciousStewAppliesComponentEffects 验证食用后组件中的毒药（100
// tick）与生命恢复（220 tick）被施加，且等级为 0（I 级）。
func TestSuspiciousStewAppliesComponentEffects(t *testing.T) {
	stack := suspiciousStewStack(t, []item.StewEffect{
		{Effect: registry.MobEffectPoison, Duration: 100},
		{Effect: registry.MobEffectRegeneration, Duration: 220},
	})
	player, slot := consumeSuspiciousStew(t, stack)
	for _, tc := range []struct {
		id       int32
		duration int32
	}{
		{registry.MobEffectPoison, 100},
		{registry.MobEffectRegeneration, 220},
	} {
		if got := effectDurationOf(player, tc.id); got != tc.duration {
			t.Errorf("效果 %d 时长 = %d, want %d", tc.id, got, tc.duration)
		}
		if got := player.effectLevel(tc.id); got != 1 {
			t.Errorf("效果 %d 等级 = %d, want 1", tc.id, got)
		}
	}
	if slot.Count != 0 || !slot.IsEmpty() {
		t.Errorf("食用后槽位 = %+v, want 空", slot)
	}
}

// TestSuspiciousStewAppliesMultipleEffects 验证组件中的多条效果全部施加。
func TestSuspiciousStewAppliesMultipleEffects(t *testing.T) {
	effects := []item.StewEffect{
		{Effect: registry.MobEffectFireResistance, Duration: 140},
		{Effect: registry.MobEffectNightVision, Duration: 100},
		{Effect: registry.MobEffectJumpBoost, Duration: 60},
	}
	player, _ := consumeSuspiciousStew(t, suspiciousStewStack(t, effects))
	for _, effect := range effects {
		if got := effectDurationOf(player, effect.Effect); got != effect.Duration {
			t.Errorf("效果 %d 时长 = %d, want %d", effect.Effect, got, effect.Duration)
		}
	}
}

// TestSuspiciousStewEmptyComponentStillConsumed 验证组件缺失、为空列表或
// 损坏时仍然正常食用（恢复饥饿值、消耗 1 个），且不施加任何效果。
func TestSuspiciousStewEmptyComponentStillConsumed(t *testing.T) {
	stewID := mustItemID(t, "minecraft:suspicious_stew")
	base := item.Stack{ItemID: stewID, Count: 1}
	for _, tc := range []struct {
		name  string
		stack item.Stack
	}{
		{"missing", base},
		{"zero-length", base.WithComponent(item.ComponentSuspiciousStewEffect, protocol.AppendVarInt(nil, 0))},
		{"corrupted", base.WithComponent(item.ComponentSuspiciousStewEffect, []byte{0x80})},
	} {
		player, slot := consumeSuspiciousStew(t, tc.stack)
		if !slot.IsEmpty() {
			t.Errorf("%s: 食用后槽位 = %+v, want 空", tc.name, slot)
		}
		if player.food <= 0 {
			t.Errorf("%s: 食用后饥饿值 = %d, want > 0", tc.name, player.food)
		}
		if player.hasEffect(registry.MobEffectPoison) || player.hasEffect(registry.MobEffectRegeneration) {
			t.Errorf("%s: 不应施加任何效果", tc.name)
		}
	}
}

// TestNonStewFoodAppliesNoEffects 验证非炖菜食物（面包）不施加效果。
func TestNonStewFoodAppliesNoEffects(t *testing.T) {
	stack := item.Stack{ItemID: mustItemID(t, "minecraft:bread"), Count: 1}
	player, slot := consumeSuspiciousStew(t, stack)
	if !slot.IsEmpty() {
		t.Errorf("食用面包后槽位 = %+v, want 空", slot)
	}
	if player.food <= 0 {
		t.Errorf("食用面包后饥饿值 = %d, want > 0", player.food)
	}
	if player.hasEffect(registry.MobEffectPoison) || player.hasEffect(registry.MobEffectRegeneration) {
		t.Error("面包不应施加效果")
	}
}
