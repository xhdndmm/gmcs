//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"testing"
	"time"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// swiftSneakLeggings 返回带指定等级迅捷潜行的护腿堆栈。
func swiftSneakLeggings(t *testing.T, level int32) item.Stack {
	t.Helper()
	id, ok := registry.EnchantmentID("minecraft:swift_sneak")
	if !ok {
		t.Fatal("缺少迅捷潜行附魔")
	}
	return item.Stack{ItemID: mustItemID(t, "minecraft:diamond_leggings"), Count: 1}.
		WithEnchantment(id, level)
}

// TestSwiftSneakSneakSpeedMultiplier 验证潜行速度乘数：
// 0.3 + 0.15×等级（无附魔 0.3、I 0.45、II 0.6、III 0.75）。
func TestSwiftSneakSneakSpeedMultiplier(t *testing.T) {
	cases := []struct {
		level int32
		want  float64
	}{
		{-1, 0.3}, // 负数按无附魔处理
		{0, 0.3},
		{1, 0.45},
		{2, 0.6},
		{3, 0.75},
	}
	for _, tc := range cases {
		if got := sneakSpeedMultiplier(tc.level); math.Abs(got-tc.want) > 1e-9 {
			t.Errorf("sneakSpeedMultiplier(%d) = %v, want %v", tc.level, got, tc.want)
		}
	}
}

// TestSwiftSneakLevelFromEquipment 验证迅捷潜行等级取自装备（四件护甲取最高）。
func TestSwiftSneakLevelFromEquipment(t *testing.T) {
	player := &session{}
	if got := player.swiftSneakLevel(); got != 0 {
		t.Fatalf("未装备护甲时等级 = %d, want 0", got)
	}
	player.inventory.Set(item.SlotLegs, swiftSneakLeggings(t, 2))
	if got := player.swiftSneakLevel(); got != 2 {
		t.Fatalf("护腿迅捷潜行 II 等级 = %d, want 2", got)
	}
	// 原版把迅捷潜行作为属性修饰符施加在装备上：其他护甲槽同样生效，取最高。
	player.inventory.Set(item.SlotFeet, swiftSneakLeggings(t, 1))
	if got := player.swiftSneakLevel(); got != 2 {
		t.Fatalf("靴子 I + 护腿 II 等级 = %d, want 2（取最高）", got)
	}
	player.inventory.Set(item.SlotHead, swiftSneakLeggings(t, 3))
	if got := player.swiftSneakLevel(); got != 3 {
		t.Fatalf("头盔 III + 护腿 II 等级 = %d, want 3（取最高）", got)
	}
}

// TestSwiftSneakLevelCap 验证等级上限 III：超出最大等级的物品按 III 计算。
func TestSwiftSneakLevelCap(t *testing.T) {
	maxLevel, ok := registry.EnchantmentMaxLevel(enchants().swiftSneak)
	if !ok || maxLevel != 3 {
		t.Fatalf("迅捷潜行最大等级 = %d (ok=%v), want 3", maxLevel, ok)
	}
	for _, level := range []int32{4, 5, 10} {
		player := &session{}
		player.sneaking = true
		player.inventory.Set(item.SlotLegs, swiftSneakLeggings(t, level))
		if got := player.swiftSneakLevel(); got != 3 {
			t.Fatalf("物品迅捷潜行 %d 级时等级 = %d, want 3（上限）", level, got)
		}
		if got := player.movementSpeedMultiplier(); math.Abs(got-0.75) > 1e-9 {
			t.Fatalf("物品迅捷潜行 %d 级时潜行乘数 = %v, want 0.75", level, got)
		}
	}
}

// TestSwiftSneakOnlyAffectsSneaking 验证迅捷潜行只修改潜行速度：
// 正常行走的乘数保持 1，潜行时才是 0.3 + 0.15×等级；腾空时不参与
// （下落/击退速度与地面潜行速度无关）。
func TestSwiftSneakOnlyAffectsSneaking(t *testing.T) {
	player := &session{}
	player.inventory.Set(item.SlotLegs, swiftSneakLeggings(t, 3))

	// 正常移动对照：带迅捷潜行 III 但不潜行，乘数仍为 1。
	if got := player.movementSpeedMultiplier(); math.Abs(got-1) > 1e-9 {
		t.Fatalf("非潜行移动乘数 = %v, want 1", got)
	}
	// 潜行：0.3 + 0.15×3 = 0.75。
	player.sneaking = true
	if got := player.movementSpeedMultiplier(); math.Abs(got-0.75) > 1e-9 {
		t.Fatalf("迅捷潜行 III 潜行乘数 = %v, want 0.75", got)
	}
	// 无附魔对照：潜行乘数回落到基础 0.3。
	player.inventory.Set(item.SlotLegs, item.Empty())
	if got := player.movementSpeedMultiplier(); math.Abs(got-0.3) > 1e-9 {
		t.Fatalf("无附魔潜行乘数 = %v, want 0.3", got)
	}
	// 与速度效果叠加：速度 II 1.4 × 潜行 0.3。
	player.applyEffect(registry.MobEffectSpeed, 200, 1, false)
	if got := player.movementSpeedMultiplier(); math.Abs(got-0.42) > 1e-9 {
		t.Fatalf("速度 II + 无附魔潜行乘数 = %v, want 0.42", got)
	}
	player.removeEffect(registry.MobEffectSpeed)
	// 腾空时（下落/击退）不应用潜行乘数。
	player.airborne.Store(true)
	if got := player.movementSpeedMultiplier(); math.Abs(got-1) > 1e-9 {
		t.Fatalf("腾空潜行移动乘数 = %v, want 1", got)
	}
	player.airborne.Store(false)

	// 潜行 + 迅捷潜行 III + 缓慢 IV：0.4 × 0.75 = 0.3。
	player.inventory.Set(item.SlotLegs, swiftSneakLeggings(t, 3))
	player.applyEffect(registry.MobEffectSlowness, 200, 3, false)
	if got := player.movementSpeedMultiplier(); math.Abs(got-0.3) > 1e-9 {
		t.Fatalf("缓慢 IV + 迅捷潜行 III 潜行乘数 = %v, want 0.3", got)
	}
}

// TestSwiftSneakMoveBudget 验证逐 tick 速度校验按潜行速度放行：
// 同样的 5 格/tick 位移，无附魔潜行被拒绝（预算 3 格），迅捷潜行 III
// 被接受（预算 7.5 格）；不潜行或腾空时仍按基础预算 10 格放行。
func TestSwiftSneakMoveBudget(t *testing.T) {
	const distance = 5.0
	now := time.Now()
	budget := func(sneaking, airborne bool, level int32) bool {
		player := &session{}
		player.setPlayerPosition(0, 64, 0, 0, 0)
		player.sneaking = sneaking
		player.airborne.Store(airborne)
		if level > 0 {
			player.inventory.Set(item.SlotLegs, swiftSneakLeggings(t, level))
		}
		return player.acceptMove(distance, 64, 0, now)
	}

	if budget(true, false, 0) {
		t.Fatal("无附魔潜行 5 格/tick 应超出潜行速度预算（3 格）")
	}
	if !budget(true, false, 3) {
		t.Fatal("迅捷潜行 III 潜行 5 格/tick 应在预算内（7.5 格）")
	}
	// 正常移动对照：不潜行时基础预算 10 格，照常放行。
	if !budget(false, false, 3) {
		t.Fatal("非潜行 5 格/tick 应被接受")
	}
	// 腾空中不套用潜行预算（下落/击退速度不受潜行影响）。
	if !budget(true, true, 0) {
		t.Fatal("腾空且潜行时不应按潜行速度预算拒绝")
	}
}
