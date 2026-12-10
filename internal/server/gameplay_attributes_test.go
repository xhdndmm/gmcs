//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

// TestPlayerAttributeDefaults 验证未显式设置的属性返回原版基础值。
func TestPlayerAttributeDefaults(t *testing.T) {
	player := &session{}
	cases := []struct {
		id   attributeID
		want float64
	}{
		{attrMaxHealth, 20},
		{attrMovementSpeed, 0.1},
		{attrAttackDamage, 1},
		{attrArmor, 0},
		{attrArmorToughness, 0},
	}
	for _, tc := range cases {
		if got := player.attributeValue(tc.id); got != tc.want {
			t.Fatalf("属性 %d 默认值 = %v, want %v", tc.id, got, tc.want)
		}
	}
}

// TestPlayerAttributeModifierOperationOrdering 验证原版结算顺序：
// (base + ADD) * (1 + MULTIPLY_BASE) * (1 + MULTIPLY_TOTAL)。
func TestPlayerAttributeModifierOperationOrdering(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrAttackDamage, 10)
	for _, modifier := range []attributeModifier{
		{ID: "add", Amount: 2, Operation: attributeAdd},
		{ID: "base", Amount: 0.5, Operation: attributeMultiplyBase},
		{ID: "total", Amount: 1, Operation: attributeMultiplyTotal},
	} {
		if err := player.addAttributeModifier(attrAttackDamage, modifier); err != nil {
			t.Fatalf("添加修饰符 %q 失败：%v", modifier.ID, err)
		}
	}
	// (10+2) * (1+0.5) * (1+1) = 36；错误的顺序会得到不同的结果。
	if got := player.attributeValue(attrAttackDamage); got != 36 {
		t.Fatalf("属性最终值 = %v, want 36", got)
	}
}

// TestPlayerAttributeModifierSameIDReplaces 验证同 ID 修饰符替换而非叠加。
func TestPlayerAttributeModifierSameIDReplaces(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrAttackDamage, 10)
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{ID: "boost", Amount: 2, Operation: attributeAdd}); err != nil {
		t.Fatal(err)
	}
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{ID: "boost", Amount: 5, Operation: attributeAdd}); err != nil {
		t.Fatal(err)
	}
	if got := player.attributeValue(attrAttackDamage); got != 15 {
		t.Fatalf("替换后属性值 = %v, want 15", got)
	}
	player.stateMu.Lock()
	count := len(player.attributeInstanceLocked(attrAttackDamage).Modifiers)
	player.stateMu.Unlock()
	if count != 1 {
		t.Fatalf("修饰符数量 = %d, want 1", count)
	}
}

// TestPlayerAttributeModifierRemove 验证按 ID 移除修饰符并恢复基础值。
func TestPlayerAttributeModifierRemove(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrAttackDamage, 10)
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{ID: "boost", Amount: 2, Operation: attributeAdd}); err != nil {
		t.Fatal(err)
	}
	if got := player.attributeValue(attrAttackDamage); got != 12 {
		t.Fatalf("移除前属性值 = %v, want 12", got)
	}
	if !player.removeAttributeModifier(attrAttackDamage, "boost") {
		t.Fatal("已存在的修饰符移除失败")
	}
	if got := player.attributeValue(attrAttackDamage); got != 10 {
		t.Fatalf("移除后属性值 = %v, want 10", got)
	}
	if player.removeAttributeModifier(attrAttackDamage, "boost") {
		t.Fatal("重复移除同一修饰符应返回 false")
	}
}

// TestPlayerAttributeModifierRejectsInvalidOperation 验证无效结算方式被拒绝，
// 且不改变属性值。
func TestPlayerAttributeModifierRejectsInvalidOperation(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrAttackDamage, 10)
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{ID: "bad", Amount: 5, Operation: attributeOperation(3)}); err == nil {
		t.Fatal("无效结算方式应返回错误")
	}
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{ID: "", Amount: 5, Operation: attributeAdd}); err == nil {
		t.Fatal("空修饰符 ID 应返回错误")
	}
	if got := player.attributeValue(attrAttackDamage); got != 10 {
		t.Fatalf("被拒绝的修饰符改变了属性值：%v", got)
	}
}

// TestPlayerAttributeValueClampsToZero 验证最终值夹到 >= 0；max_health
// 另外夹到至少 1，movement_speed 允许为 0（没有正的下限）。
func TestPlayerAttributeValueClampsToZero(t *testing.T) {
	player := &session{}
	if err := player.addAttributeModifier(attrArmorToughness, attributeModifier{ID: "drain", Amount: -5, Operation: attributeAdd}); err != nil {
		t.Fatal(err)
	}
	if got := player.attributeValue(attrArmorToughness); got != 0 {
		t.Fatalf("负属性值 = %v, want 0", got)
	}
	player.setAttributeBase(attrMaxHealth, 0)
	if got := player.maxHealth(); got != 1 {
		t.Fatalf("max_health 下限 = %v, want 1", got)
	}
	player.setAttributeBase(attrMovementSpeed, -1)
	if got := player.attributeValue(attrMovementSpeed); got != 0 {
		t.Fatalf("movement_speed 下限 = %v, want 0", got)
	}
}

// TestPlayerMaxHealthAttributeIntegration 验证基础最大生命属性驱动
// maxHealth()/治疗上限，且降低基础值时当前生命被夹到新上限。
func TestPlayerMaxHealthAttributeIntegration(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrMaxHealth, 30)
	if got := player.maxHealth(); got != 30 {
		t.Fatalf("基础 30 的最大生命 = %v, want 30", got)
	}

	player.stateMu.Lock()
	player.health = 5
	player.stateMu.Unlock()
	player.healImmediate(100)
	if health, _, _ := player.healthStatus(); health != 30 {
		t.Fatalf("治疗上限 = %v, want 30", health)
	}

	player.setAttributeBase(attrMaxHealth, 10)
	if health, _, _ := player.healthStatus(); health != 10 {
		t.Fatalf("降低上限后生命 = %v, want 10", health)
	}
	if got := player.maxHealth(); got != 10 {
		t.Fatalf("降低后最大生命 = %v, want 10", got)
	}

	// 提高上限不会自动治疗。
	player.setAttributeBase(attrMaxHealth, 30)
	if health, _, _ := player.healthStatus(); health != 10 {
		t.Fatalf("提高上限不应治疗：生命 = %v, want 10", health)
	}
}

// TestPlayerMaxHealthAttributeHealthBoostAdditive 验证生命提升效果在属性值
// 之上按每级 +4 叠加，并随效果移除回落。
func TestPlayerMaxHealthAttributeHealthBoostAdditive(t *testing.T) {
	player := &session{}
	player.setAttributeBase(attrMaxHealth, 30)
	player.applyEffect(registry.MobEffectHealthBoost, 100, 0, false)
	if got := player.maxHealth(); got != 34 {
		t.Fatalf("基础 30 + 生命提升 I = %v, want 34", got)
	}
	player.applyEffect(registry.MobEffectHealthBoost, 100, 1, false)
	if got := player.maxHealth(); got != 38 {
		t.Fatalf("基础 30 + 生命提升 II = %v, want 38", got)
	}
	player.removeEffect(registry.MobEffectHealthBoost)
	if got := player.maxHealth(); got != 30 {
		t.Fatalf("移除生命提升后 = %v, want 30", got)
	}
}
