//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// newEquipmentAttributePlayer 创建一名已加入的玩家会话，用于直接驱动
// refreshEquipmentSnapshot（与 weather_player_freeze_test.go 的做法一致）。
func newEquipmentAttributePlayer(t *testing.T, name string) *session {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, conn := joinServer(t, cfg, name)
	player := findSession(t, instance, name)
	if player == nil {
		t.Fatalf("未找到会话 %s", name)
	}
	// 等待读循环处理完加入流程，避免测试线程与读循环同时访问物品栏。
	processBarrier(t, conn)
	return player
}

// equipmentTestStack 按注册名构造单件物品。
func equipmentTestStack(t *testing.T, name string) item.Stack {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("物品 %s 不在注册表：%v", name, err)
	}
	return item.Stack{ItemID: id, Count: 1}
}

// equipmentAttributeModifierCount 返回属性上的全部修饰符数量。
func equipmentAttributeModifierCount(player *session, id attributeID) int {
	player.stateMu.Lock()
	defer player.stateMu.Unlock()
	if instance := player.attributes[id]; instance != nil {
		return len(instance.Modifiers)
	}
	return 0
}

// TestPlayerEquipmentArmorAttributes 验证穿戴盔甲会写入 armor 与
// armor_toughness 属性，且每个槽位使用稳定的修饰符 ID。
func TestPlayerEquipmentArmorAttributes(t *testing.T) {
	player := newEquipmentAttributePlayer(t, "ArmorAttributes")
	player.inventory.Set(item.SlotHead, equipmentTestStack(t, "minecraft:diamond_helmet"))
	player.inventory.Set(item.SlotChest, equipmentTestStack(t, "minecraft:diamond_chestplate"))
	player.refreshEquipmentSnapshot()

	// 钻石头盔 3/2、钻石胸甲 8/2。
	if got := player.attributeValue(attrArmor); got != 11 {
		t.Fatalf("armor = %v, want 11", got)
	}
	if got := player.attributeValue(attrArmorToughness); got != 4 {
		t.Fatalf("armor_toughness = %v, want 4", got)
	}
	headArmorID := equipmentAttributeModifierID("head", attrArmor)
	if got, ok := player.attributeModifierValue(attrArmor, headArmorID); !ok || got != 3 {
		t.Fatalf("头盔 armor 修饰符 = %v（存在=%v），want 3", got, ok)
	}
	chestArmorID := equipmentAttributeModifierID("chest", attrArmor)
	if got, ok := player.attributeModifierValue(attrArmor, chestArmorID); !ok || got != 8 {
		t.Fatalf("胸甲 armor 修饰符 = %v（存在=%v），want 8", got, ok)
	}
	chestToughnessID := equipmentAttributeModifierID("chest", attrArmorToughness)
	if got, ok := player.attributeModifierValue(attrArmorToughness, chestToughnessID); !ok || got != 2 {
		t.Fatalf("胸甲 armor_toughness 修饰符 = %v（存在=%v），want 2", got, ok)
	}
}

// TestPlayerEquipmentAttributesUnequipRemovesModifiers 验证脱下装备后
// 派生修饰符随之为空，属性回到默认值。
func TestPlayerEquipmentAttributesUnequipRemovesModifiers(t *testing.T) {
	player := newEquipmentAttributePlayer(t, "ArmorUnequip")
	player.inventory.Set(item.SlotHead, equipmentTestStack(t, "minecraft:diamond_helmet"))
	player.refreshEquipmentSnapshot()
	if got := player.attributeValue(attrArmor); got != 3 {
		t.Fatalf("穿戴后 armor = %v, want 3", got)
	}

	player.inventory.Set(item.SlotHead, item.Empty())
	player.refreshEquipmentSnapshot()
	if got := player.attributeValue(attrArmor); got != 0 {
		t.Fatalf("脱下后 armor = %v, want 0", got)
	}
	if got := player.attributeValue(attrArmorToughness); got != 0 {
		t.Fatalf("脱下后 armor_toughness = %v, want 0", got)
	}
	if _, ok := player.attributeModifierValue(attrArmor, equipmentAttributeModifierID("head", attrArmor)); ok {
		t.Fatal("脱下头盔后 armor 修饰符仍然存在")
	}
	if count := equipmentAttributeModifierCount(player, attrArmor); count != 0 {
		t.Fatalf("脱下后 armor 修饰符数量 = %d, want 0", count)
	}
}

// TestPlayerEquipmentAttributesSwapReplacesModifiers 验证换装会替换同槽位
// 的修饰符（含韧性从有到无），而不是叠加两件装备的数值。
func TestPlayerEquipmentAttributesSwapReplacesModifiers(t *testing.T) {
	player := newEquipmentAttributePlayer(t, "ArmorSwap")
	player.inventory.Set(item.SlotChest, equipmentTestStack(t, "minecraft:diamond_chestplate"))
	player.refreshEquipmentSnapshot()
	if got := player.attributeValue(attrArmor); got != 8 {
		t.Fatalf("钻石胸甲 armor = %v, want 8", got)
	}
	if got := player.attributeValue(attrArmorToughness); got != 2 {
		t.Fatalf("钻石胸甲 armor_toughness = %v, want 2", got)
	}

	// 铁胸甲 6/0：替换后韧性修饰符必须消失，护甲值只能是 6。
	player.inventory.Set(item.SlotChest, equipmentTestStack(t, "minecraft:iron_chestplate"))
	player.refreshEquipmentSnapshot()
	if got := player.attributeValue(attrArmor); got != 6 {
		t.Fatalf("换成铁胸甲后 armor = %v, want 6", got)
	}
	if got := player.attributeValue(attrArmorToughness); got != 0 {
		t.Fatalf("换成铁胸甲后 armor_toughness = %v, want 0", got)
	}
	chestArmorID := equipmentAttributeModifierID("chest", attrArmor)
	if got, ok := player.attributeModifierValue(attrArmor, chestArmorID); !ok || got != 6 {
		t.Fatalf("换装后胸甲 armor 修饰符 = %v（存在=%v），want 6", got, ok)
	}
	if _, ok := player.attributeModifierValue(attrArmorToughness, equipmentAttributeModifierID("chest", attrArmorToughness)); ok {
		t.Fatal("换成铁胸甲后 armor_toughness 修饰符仍然存在")
	}
	if count := equipmentAttributeModifierCount(player, attrArmor); count != 1 {
		t.Fatalf("换装后 armor 修饰符数量 = %d, want 1", count)
	}
}

// TestPlayerEquipmentAttributesNoDuplicateModifiers 验证反复刷新装备
// （包含来回换装）不会累积重复修饰符。
func TestPlayerEquipmentAttributesNoDuplicateModifiers(t *testing.T) {
	player := newEquipmentAttributePlayer(t, "ArmorNoDuplicate")
	for i := 0; i < 10; i++ {
		name := "minecraft:diamond_helmet"
		if i%2 == 1 {
			name = "minecraft:iron_helmet"
		}
		player.inventory.Set(item.SlotHead, equipmentTestStack(t, name))
		player.inventory.Set(item.SlotLegs, equipmentTestStack(t, "minecraft:diamond_leggings"))
		player.refreshEquipmentSnapshot()
	}
	// 最后固定为钻石头盔 + 钻石护腿（3/2 + 6/2），并再重复同步几次。
	player.inventory.Set(item.SlotHead, equipmentTestStack(t, "minecraft:diamond_helmet"))
	player.refreshEquipmentSnapshot()
	for i := 0; i < 5; i++ {
		player.refreshEquipmentSnapshot()
	}

	if got := player.attributeValue(attrArmor); got != 9 {
		t.Fatalf("重复同步后 armor = %v, want 9", got)
	}
	if got := player.attributeValue(attrArmorToughness); got != 4 {
		t.Fatalf("重复同步后 armor_toughness = %v, want 4", got)
	}
	if count := equipmentAttributeModifierCount(player, attrArmor); count != 2 {
		t.Fatalf("重复同步后 armor 修饰符数量 = %d, want 2", count)
	}
	if count := equipmentAttributeModifierCount(player, attrArmorToughness); count != 2 {
		t.Fatalf("重复同步后 armor_toughness 修饰符数量 = %d, want 2", count)
	}
}

// TestPlayerEquipmentAttributesAttackDamage 验证主手武器按
// minecraft:attribute_modifiers 的 attack_damage 修饰符改变属性最终值
// （钻石剑 +6 → 7），并且 /attribute 添加的修饰符仍然叠加。
func TestPlayerEquipmentAttributesAttackDamage(t *testing.T) {
	player := newEquipmentAttributePlayer(t, "AttackDamage")
	player.inventory.Set(player.selectedHotbarSlot(), equipmentTestStack(t, "minecraft:diamond_sword"))
	player.refreshEquipmentSnapshot()

	if got := player.attributeValue(attrAttackDamage); got != attributeDefaultBase(attrAttackDamage)+6 {
		t.Fatalf("钻石剑的 attack_damage = %v, want %v",
			got, attributeDefaultBase(attrAttackDamage)+6)
	}
	if count := equipmentAttributeModifierCount(player, attrAttackDamage); count != 1 {
		t.Fatalf("装备派生 attack_damage 修饰符数量 = %d, want 1", count)
	}

	const modifierID = "test:attack_damage"
	if err := player.addAttributeModifier(attrAttackDamage, attributeModifier{
		ID: modifierID, Name: "Test", Amount: 4, Operation: attributeAdd,
	}); err != nil {
		t.Fatalf("添加 attack_damage 修饰符失败：%v", err)
	}
	if got := player.attributeValue(attrAttackDamage); got != attributeDefaultBase(attrAttackDamage)+6+4 {
		t.Fatalf("添加修饰符后 attack_damage = %v, want %v", got, attributeDefaultBase(attrAttackDamage)+6+4)
	}
	if !player.removeAttributeModifier(attrAttackDamage, modifierID) {
		t.Fatal("移除 attack_damage 修饰符失败")
	}
}
