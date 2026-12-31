//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/registry"
)

func TestLootCommandPopulatesEntityRollContext(t *testing.T) {
	instance, admin, _ := newLootCommandTestServer(t)

	// 1. 需要 entity_properties (type=minecraft:player) 的战利品表。
	const playerOnlyTable = `{
		"pools": [{
			"rolls": 1,
			"conditions": [{
				"condition": "minecraft:entity_properties",
				"entity": "this",
				"predicate": {"type": "minecraft:player"}
			}],
			"entries": [{"type": "minecraft:item", "name": "minecraft:stone"}]
		}]
	}`
	loadLootCommandTable(t, instance, "test:player_cond", playerOnlyTable)

	instance.handleCommand(admin, "/loot give Admin loot test:player_cond")
	if got := lootCommandStoneCount(t, admin); got != 1 {
		t.Fatalf("/loot give 未命中 entity_properties(player) 条件：stone=%d, want 1", got)
	}

	// 2. 需要 killed_by_player + on_fire 条件的战利品表。
	const onFireTable = `{
		"pools": [{
			"rolls": 1,
			"conditions": [
				{"condition": "minecraft:killed_by_player"},
				{
					"condition": "minecraft:entity_properties",
					"entity": "this",
					"predicate": {"flags": {"is_on_fire": true}}
				}
			],
			"entries": [{"type": "minecraft:item", "name": "minecraft:emerald"}]
		}]
	}`
	loadLootCommandTable(t, instance, "test:on_fire_cond", onFireTable)

	emeraldID, err := registry.ItemID("minecraft:emerald")
	if err != nil {
		t.Fatal(err)
	}
	// 未着火时不命中。
	admin.fireTicks.Store(0)
	instance.handleCommand(admin, "/loot give Admin loot test:on_fire_cond")
	if got := sessionItemCount(admin, emeraldID); got != 0 {
		t.Fatalf("未着火时不应命中 on_fire 条件：emerald=%d", got)
	}

	// 着火后命中。
	admin.fireTicks.Store(40)
	instance.handleCommand(admin, "/loot give Admin loot test:on_fire_cond")
	if got := sessionItemCount(admin, emeraldID); got != 1 {
		t.Fatalf("着火后应命中 on_fire + killed_by_player 条件：emerald=%d, want 1", got)
	}

	// 3. /loot spawn 也应传递执行者上下文，命中 entity_properties(player)。
	instance.handleCommand(admin, "/loot spawn 1 100 2 loot test:player_cond")
	stoneID, _ := registry.ItemID("minecraft:stone")
	instance.entityMu.Lock()
	spawned := 0
	for _, ent := range instance.items {
		if ent.Stack.ItemID == stoneID {
			spawned += int(ent.Stack.Count)
		}
	}
	instance.entityMu.Unlock()
	if spawned != 1 {
		t.Fatalf("/loot spawn 未命中 entity_properties(player) 条件：spawned=%d, want 1", spawned)
	}
}

func sessionItemCount(player *session, itemID int32) int {
	total := 0
	for i := 0; i < 36; i++ {
		st := player.inventory.Get(i)
		if st.ItemID == itemID {
			total += int(st.Count)
		}
	}
	return total
}
