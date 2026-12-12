//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"fmt"
	"strings"
	"testing"
)

// TestF32CmdAttributeModifierOperationAliases 验证 /attribute modifier add
// 接受 1.21.11 的 add_value/add_multiplied_base/add_multiplied_total 名称，
// 并保持与旧 add/multiply_base/multiply_total 相同的结算顺序。
func TestF32CmdAttributeModifierOperationAliases(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)
	const (
		addID   = "123e4567-e89b-12d3-a456-4266141740b0"
		baseID  = "123e4567-e89b-12d3-a456-4266141740b1"
		totalID = "123e4567-e89b-12d3-a456-4266141740b2"
	)

	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s Flat 4 add_value", addID)); !strings.Contains(output, "添加修饰符 Flat") {
		t.Fatalf("add_value modifier output = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 5 {
		t.Fatalf("attack_damage after add_value = %v, want 5", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s Base 1 add_multiplied_base", baseID)); !strings.Contains(output, "添加修饰符 Base") {
		t.Fatalf("add_multiplied_base modifier output = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 10 {
		t.Fatalf("attack_damage after add_multiplied_base = %v, want 10", got)
	}
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s Total 0.5 add_multiplied_total", totalID)); !strings.Contains(output, "添加修饰符 Total") {
		t.Fatalf("add_multiplied_total modifier output = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 15 {
		t.Fatalf("attack_damage after add_multiplied_total = %v, want 15", got)
	}
}

// TestF32CmdAttributeModifierDuplicate 验证同一 UUID 的修饰符不能被重复
// 添加：原版 AttributeCommand.addModifier 抛 ERROR_MODIFIER_DUPLICATE，
// gmcs 命令层在调用会替换同 ID 的底层方法前拒绝。
func TestF32CmdAttributeModifierDuplicate(t *testing.T) {
	instance, admin, buffer := newAttributeCommandTestServer(t)
	const modifierID = "123e4567-e89b-12d3-a456-4266141740aa"

	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s Boost 4 add", modifierID)); !strings.Contains(output, "添加修饰符 Boost") {
		t.Fatalf("first modifier add output = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 5 {
		t.Fatalf("attack_damage after first add = %v, want 5", got)
	}

	undashed := strings.ToUpper(strings.ReplaceAll(modifierID, "-", ""))
	if output := runAttributeCommand(t, instance, admin, buffer,
		fmt.Sprintf("/attribute Admin attack_damage modifier add %s Again 99 add", undashed)); !strings.Contains(output, "已存在") {
		t.Fatalf("duplicate modifier output = %q", output)
	}
	if got := admin.attributeValue(attrAttackDamage); got != 5 {
		t.Fatalf("duplicate add changed attack_damage = %v, want 5", got)
	}
	if value, ok := admin.attributeModifierValue(attrAttackDamage, modifierID); !ok || value != 4 {
		t.Fatalf("duplicate add replaced modifier value = %v, ok=%v; want 4", value, ok)
	}
}
