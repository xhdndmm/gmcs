//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// TestC2AdvEnchantItemTrigger 验证附魔台成功附魔会触发 enchant_item：
// 匹配物品与 levels 区间/精确值才授予，物品或等级不匹配不授予。
func TestC2AdvEnchantItemTrigger(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "AdvEnchant")
	defer conn.Close()
	player := findSession(t, instance, "AdvEnchant")
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"c2/data/test/advancement/enchant_sword.json": `{
  "criteria": {"enchanted": {
    "trigger": "minecraft:enchant_item",
    "conditions": {"item": {"items": "minecraft:diamond_sword"}, "levels": {"min": 1, "max": 10}}
  }}
}`,
		"c2/data/test/advancement/enchant_sword_exact.json": `{
  "criteria": {"enchanted": {
    "trigger": "minecraft:enchant_item",
    "conditions": {"item": {"items": "minecraft:diamond_sword"}, "levels": 2}
  }}
}`,
		"c2/data/test/advancement/enchant_bow.json": `{
  "criteria": {"enchanted": {
    "trigger": "minecraft:enchant_item",
    "conditions": {"item": {"items": "minecraft:bow"}}
  }}
}`,
		"c2/data/test/advancement/enchant_too_high.json": `{
  "criteria": {"enchanted": {
    "trigger": "minecraft:enchant_item",
    "conditions": {"item": {"items": "minecraft:diamond_sword"}, "levels": {"min": 100}}
  }}
}`,
	})

	sword, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatal(err)
	}
	lapis, err := item.FromName("minecraft:lapis_lazuli", 3)
	if err != nil {
		t.Fatal(err)
	}
	player.giveExperienceLevels(10)
	state := &enchantingState{
		inputs: [2]item.Stack{sword, lapis},
		seed:   player.getEnchantmentSeed(),
	}
	state.costs[0] = 2
	state.costs[1] = 3
	state.costs[2] = 4
	instance.applyEnchantment(player, state, 0, 1)

	if !instance.advancementCompleted(player, "test:enchant_sword") {
		t.Fatal("附魔钻石剑（成本 2）应完成 enchant_sword 区间条件")
	}
	if !instance.advancementCompleted(player, "test:enchant_sword_exact") {
		t.Fatal("附魔钻石剑（成本 2）应完成 levels=2 精确条件")
	}
	if instance.advancementCompleted(player, "test:enchant_bow") {
		t.Fatal("附魔钻石剑不应完成弓的 enchant_item 条件")
	}
	if instance.advancementCompleted(player, "test:enchant_too_high") {
		t.Fatal("成本 2 不应完成 levels.min=100 条件")
	}
	if got := player.statValue(protocol.StatTypeCustom, protocol.CustomStatEnchantItem); got != 1 {
		t.Fatalf("custom enchant_item stat = %d, want 1", got)
	}
}
