//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestAdvancementSixExtraTriggers(t *testing.T) {
	s := newHopperTestServer(t)

	// 注册 6 个对应测试进度。
	defs := map[string]string{
		"test:fall_from_height": `{
			"criteria": {"fall": {"trigger": "minecraft:fall_from_height", "conditions": {
				"start_position": {"position": {"y": {"min": 319}}},
				"distance": {"y": {"min": 379}}
			}}}
		}`,
		"test:ride_entity_in_lava": `{
			"criteria": {"ride": {"trigger": "minecraft:ride_entity_in_lava", "conditions": {
				"distance": {"horizontal": {"min": 50}}
			}}}
		}`,
		"test:allay_drop_item_on_block": `{
			"criteria": {"drop": {"trigger": "minecraft:allay_drop_item_on_block", "conditions": {
				"location": [
					{"condition": "minecraft:location_check", "predicate": {"block": {"blocks": "minecraft:note_block"}}},
					{"condition": "minecraft:match_tool", "predicate": {"items": "minecraft:cake"}}
				]
			}}}
		}`,
		"test:avoid_vibration": `{
			"criteria": {"sneak": {"trigger": "minecraft:avoid_vibration", "conditions": {}}}
		}`,
		"minecraft:adventure/kill_mob_near_sculk_catalyst": vanilla12111AdvancementJSONs["minecraft:adventure/kill_mob_near_sculk_catalyst"],
		"test:thrown_item_picked_up_by_player": `{
			"criteria": {"pickup": {"trigger": "minecraft:thrown_item_picked_up_by_player", "conditions": {
				"entity": [{"condition": "minecraft:entity_properties", "entity": "this", "predicate": {"type": "minecraft:allay"}}],
				"item": {"items": "minecraft:cookie"}
			}}}
		}`,
	}
	for id, raw := range defs {
		if err := s.registerAdvancementJSON(id, []byte(raw)); err != nil {
			t.Fatalf("registerAdvancementJSON(%s): %v", id, err)
		}
	}

	p := newOfflineTestSession(t, s, "ExtraTriggers", 105, nil)

	// 1. fall_from_height: 距离不足时不触发，满足条件时触发。
	advancementTriggerFallFromHeight(s, p, 0, 100, 0, 0, 64, 0)
	if s.advancementCompleted(p, "test:fall_from_height") {
		t.Fatal("fall_from_height should not complete for short fall")
	}
	advancementTriggerFallFromHeight(s, p, 0, 320, 0, 0, -60, 0)
	if !s.advancementCompleted(p, "test:fall_from_height") {
		t.Fatal("fall_from_height should complete for fall from y=320 to y=-60")
	}

	// 2. ride_entity_in_lava: 水平距离 < 50 不触发，>= 50 触发。
	advancementTriggerRideEntityInLava(s, p, 0, 31, 0, 30, 31, 0)
	if s.advancementCompleted(p, "test:ride_entity_in_lava") {
		t.Fatal("ride_entity_in_lava should not complete at 30 blocks")
	}
	advancementTriggerRideEntityInLava(s, p, 0, 31, 0, 55, 31, 0)
	if !s.advancementCompleted(p, "test:ride_entity_in_lava") {
		t.Fatal("ride_entity_in_lava should complete at 55 blocks")
	}

	// 3. allay_drop_item_on_block: 音符盒 + 蛋糕匹配。
	noteBlock := uint16(registry.BlockStateIDs["minecraft:note_block"])
	stoneBlock := uint16(registry.BlockStateIDs["minecraft:stone"])
	advancementTriggerAllayDropItemOnBlock(s, p, world.DimensionOverworld, 0, 64, 0, stoneBlock, testStack(t, "minecraft:cake", 1))
	if s.advancementCompleted(p, "test:allay_drop_item_on_block") {
		t.Fatal("allay_drop_item_on_block should not complete on stone")
	}
	advancementTriggerAllayDropItemOnBlock(s, p, world.DimensionOverworld, 0, 64, 0, noteBlock, testStack(t, "minecraft:cake", 1))
	if !s.advancementCompleted(p, "test:allay_drop_item_on_block") {
		t.Fatal("allay_drop_item_on_block should complete on note_block with cake")
	}

	// 4. avoid_vibration: 触发完成。
	advancementTriggerAvoidVibration(s, p)
	if !s.advancementCompleted(p, "test:avoid_vibration") {
		t.Fatal("avoid_vibration should complete")
	}

	// 5. kill_mob_near_sculk_catalyst (It Spreads): 触发完成。
	advancementTriggerKillMobNearSculkCatalyst(s, p, "minecraft:zombie")
	if !s.advancementCompleted(p, "minecraft:adventure/kill_mob_near_sculk_catalyst") {
		t.Fatal("It Spreads (kill_mob_near_sculk_catalyst) should complete")
	}

	// 6. thrown_item_picked_up_by_player: 悦灵投掷曲奇被玩家拾取。
	advancementTriggerThrownItemPickedUpByPlayer(s, p, "minecraft:zombie", testStack(t, "minecraft:cookie", 1))
	if s.advancementCompleted(p, "test:thrown_item_picked_up_by_player") {
		t.Fatal("thrown_item_picked_up_by_player should not match zombie thrower")
	}
	advancementTriggerThrownItemPickedUpByPlayer(s, p, "minecraft:allay", testStack(t, "minecraft:cookie", 1))
	if !s.advancementCompleted(p, "test:thrown_item_picked_up_by_player") {
		t.Fatal("thrown_item_picked_up_by_player should match allay thrower with cookie")
	}
}
