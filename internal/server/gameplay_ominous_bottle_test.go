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

// 不祥之瓶（minecraft:ominous_bottle）行为测试：
//   - 饮用后获得不祥之兆（minecraft:bad_omen），持续 120000 tick；
//   - 等级来自 ominous_bottle_amplifier（0–4），空/损坏组件回退到 0；
//   - 玻璃瓶替换原物品，生存模式消耗 1 个；
//   - 满饥饿值也能饮用（与药水一致）。

// ominousBottleStack 返回一个带指定 amplifier 的不祥之瓶；amp < 0 表示
// 不带组件，amp == 99 表示写入损坏的组件负载。
func ominousBottleStack(t *testing.T, amp int32) item.Stack {
	t.Helper()
	stack := item.Stack{ItemID: mustItemID(t, "minecraft:ominous_bottle"), Count: 1}
	switch {
	case amp == 99:
		return stack.WithComponent(item.ComponentOminousBottleAmplifier, []byte{0x80})
	case amp >= 0:
		return stack.WithComponent(item.ComponentOminousBottleAmplifier, protocol.AppendVarInt(nil, amp))
	default:
		return stack
	}
}

// drinkOminousBottle 完成一次饮用（跳过 1.6 秒使用过程，直接结算），返回
// 饮用后的槽位内容。
func drinkOminousBottle(t *testing.T, stack item.Stack) (*session, item.Stack) {
	t.Helper()
	player := &session{writer: &bytes.Buffer{}}
	player.inventory.Set(0, stack)
	player.eating = true
	player.eatingSlot = 0
	player.eatingItemID = stack.ItemID
	player.completeEating()
	return player, player.inventory.Get(0)
}

// TestOminousBottleAppliesBadOmen 验证饮用后获得对应等级的不祥之兆，时长
// 120000 tick，并留下空玻璃瓶。
func TestOminousBottleAppliesBadOmen(t *testing.T) {
	for _, tc := range []struct {
		amp  int32
		want int32 // effectLevel（amplifier + 1）
	}{
		{-1, 1}, // 无组件：默认不祥之兆 I
		{0, 1},
		{2, 3},
		{4, 5},
		{99, 1}, // 损坏组件：回退到 I
	} {
		player, slot := drinkOminousBottle(t, ominousBottleStack(t, tc.amp))
		if got := player.effectLevel(registry.MobEffectBadOmen); got != tc.want {
			t.Errorf("amplifier %d 的不祥之兆等级 = %d, want %d", tc.amp, got, tc.want)
		}
		if got := effectDurationOf(player, registry.MobEffectBadOmen); got != 120000 {
			t.Errorf("amplifier %d 的不祥之兆时长 = %d, want 120000", tc.amp, got)
		}
		if name, _ := registry.ItemName(slot.ItemID); name != "minecraft:glass_bottle" || slot.Count != 1 {
			t.Errorf("amplifier %d 饮用后槽位 = %s ×%d, want 玻璃瓶 ×1", tc.amp, name, slot.Count)
		}
	}
}

// TestOminousBottleNotFoodDoesNotChangeHunger 验证不祥之瓶不是食物：
// 饮用不改变饥饿值与饱和度（只施加不祥之兆）。
func TestOminousBottleNotFoodDoesNotChangeHunger(t *testing.T) {
	player := &session{writer: &bytes.Buffer{}, food: maxPlayerFood - 3, saturation: 1}
	stack := ominousBottleStack(t, 1)
	player.inventory.Set(0, stack)
	player.eating = true
	player.eatingSlot = 0
	player.eatingItemID = stack.ItemID
	player.completeEating()
	if player.food != maxPlayerFood-3 || player.saturation != 1 {
		t.Fatalf("饥饿/饱和度 = %d/%v, want %d/1", player.food, player.saturation, maxPlayerFood-3)
	}
	if !player.hasEffect(registry.MobEffectBadOmen) {
		t.Fatal("饮用后缺少不祥之兆")
	}
}
