//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"math"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestR21ExecuteFunctionConditionInheritsDepthAndBudget(t *testing.T) {
	srv, player, _ := newBossBarCommandTest(t)
	srv.functionMu.Lock()
	srv.functionsLoaded = true
	srv.functionLoadErr = nil
	srv.functions = map[string][]string{
		"minecraft:noop": {"say ok"},
		"minecraft:loop": {"execute if function minecraft:loop run say boom"},
	}
	srv.functionMu.Unlock()

	// At maxFunctionRecursionDepth, executeFunctionCondition must return false without executing.
	deepSource := commandSourceForSession(player)
	deepSource.funcDepth = maxFunctionRecursionDepth
	deepSource.funcExec = newFunctionExecution(10)
	matched, err := srv.executeFunctionCondition(player, player, deepSource, "minecraft:noop")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if matched {
		t.Fatal("expected false when source.funcDepth >= maxFunctionRecursionDepth")
	}
	if deepSource.funcExec.executed != 0 {
		t.Fatalf("expected 0 commands executed at max depth, got %d", deepSource.funcExec.executed)
	}

	// Shared command budget must be inherited and enforced rather than reset.
	exec := newFunctionExecution(2)
	budgetSource := commandSourceForSession(player)
	budgetSource.funcExec = exec
	matched, err = srv.executeFunctionCondition(player, player, budgetSource, "minecraft:loop")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !matched {
		t.Fatal("expected loop function condition to report executed=true for first call")
	}
	if exec.executed > 2 {
		t.Fatalf("expected shared command budget cap of 2, got %d", exec.executed)
	}
}

func TestR21ExpandFunctionMacroLineRejectsControlChars(t *testing.T) {
	cases := []struct {
		name string
		val  string
	}{
		{"newline", "hello\nop"},
		{"carriage_return", "hello\rop"},
		{"nul", "hello\x00op"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := expandFunctionMacroLine("$say $(msg)", map[string]string{"msg": tc.val}); err == nil {
				t.Fatalf("expected error for control char in macro value %q", tc.val)
			}
		})
	}
	got, err := expandFunctionMacroLine("$say $(msg)", map[string]string{"msg": "clean text"})
	if err != nil {
		t.Fatalf("unexpected error for clean value: %v", err)
	}
	if got != "say clean text" {
		t.Fatalf("got %q, want %q", got, "say clean text")
	}
}

func TestR21PredicateUnloadedChunkAndNonFiniteGuards(t *testing.T) {
	srv, player, _ := newBossBarCommandTest(t)
	w := srv.worldFor(world.DimensionOverworld)
	if w.ChunkLoaded(1600, 1600) {
		t.Fatal("precondition: chunk at (1600,1600) should not be loaded")
	}
	src := commandSourceForSession(player)
	src.x, src.y, src.z = 1600.5, 64, 1600.5

	blockMatch := json.RawMessage(`{"condition":"minecraft:block_match","block":"minecraft:air"}`)
	matched, err := srv.evaluatePredicateJSON(blockMatch, player, src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if matched {
		t.Fatal("expected block_match to return false on unloaded chunk")
	}
	if w.ChunkLoaded(1600, 1600) {
		t.Fatal("block_match must not force-load unloaded chunk")
	}

	locCheck := json.RawMessage(`{"condition":"minecraft:location_check","predicate":{"block":{"blocks":"minecraft:air"}}}`)
	matched, err = srv.evaluatePredicateJSON(locCheck, player, src)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if matched {
		t.Fatal("expected location_check to return false on unloaded chunk")
	}
	if w.ChunkLoaded(1600, 1600) {
		t.Fatal("location_check must not force-load unloaded chunk")
	}

	// Non-finite values must never match numeric ranges or encode to SNBT.
	rangeJSON := json.RawMessage(`{"min":0,"max":10}`)
	if predicateNumberRangeContains(rangeJSON, math.NaN()) {
		t.Fatal("expected NaN not to match numeric range")
	}
	if predicateNumberRangeContains(rangeJSON, math.Inf(1)) {
		t.Fatal("expected +Inf not to match numeric range")
	}
	if _, ok := jsonValueToSNBT(math.NaN()); ok {
		t.Fatal("expected jsonValueToSNBT to reject NaN")
	}
	if _, ok := jsonValueToSNBT(math.Inf(-1)); ok {
		t.Fatal("expected jsonValueToSNBT to reject -Inf")
	}
}

func TestR21LootUnloadedChunkGuards(t *testing.T) {
	srv, _, _ := newBossBarCommandTest(t)
	w := srv.worldFor(world.DimensionOverworld)
	if w.ChunkLoaded(2000, 2000) {
		t.Fatal("precondition: chunk at (2000,2000) should not be loaded")
	}
	if _, _, err := srv.lootBlockContainer(world.DimensionOverworld, 2000, 64, 2000); err == nil {
		t.Fatal("expected error for unloaded chunk in lootBlockContainer")
	}
	if w.ChunkLoaded(2000, 2000) {
		t.Fatal("lootBlockContainer must not force-load unloaded chunk")
	}
}

func TestR21LootFloatAndEnchantGuards(t *testing.T) {
	if got := lootNumberFloatValue(math.Inf(1)); got != 0 {
		t.Fatalf("lootNumberFloatValue(+Inf) = %v, want 0", got)
	}
	if got := lootNumberFloatValue(math.Inf(-1)); got != 0 {
		t.Fatalf("lootNumberFloatValue(-Inf) = %v, want 0", got)
	}
	if got := lootNumberFloatValue(math.NaN()); got != 0 {
		t.Fatalf("lootNumberFloatValue(NaN) = %v, want 0", got)
	}

	srv, _, _ := newBossBarCommandTest(t)
	// binomial_with_bonus_count with non-finite probability must leave stack unchanged.
	base, err := item.FromName("minecraft:diamond", 1)
	if err != nil {
		t.Fatalf("unexpected item error: %v", err)
	}
	ctx := lootRollContext{Luck: 5}
	fn := lootFunction{
		Type: lootFunctionApplyBonus,
		Raw:  json.RawMessage(`{"function":"minecraft:apply_bonus","formula":"minecraft:binomial_with_bonus_count","parameters":{"extra":3,"probability":0}}`),
	}
	out := applyLootFunctionExtended(srv, fn, base, ctx)
	if out.Count != 1 {
		t.Fatalf("expected count 1 for probability 0, got %d", out.Count)
	}

	// set_components must cap enchantment level to 255.
	sword, err := item.FromName("minecraft:diamond_sword", 1)
	if err != nil {
		t.Fatalf("unexpected item error: %v", err)
	}
	enchID, ok := registry.EnchantmentID("minecraft:sharpness")
	if !ok {
		t.Skip("sharpness enchantment not present in registry")
	}
	setComp := lootFunction{
		Type: lootFunctionSetComponents,
		Raw:  json.RawMessage(`{"function":"minecraft:set_components","components":{"minecraft:enchantments":{"minecraft:sharpness":99999}}}`),
	}
	outSword := applyLootFunctionExtended(srv, setComp, sword, ctx)
	if lvl := outSword.EnchantmentLevel(enchID); lvl != 255 {
		t.Fatalf("expected capped enchantment level 255, got %d", lvl)
	}
}

func TestR21LootTableTotalStackCap(t *testing.T) {
	srv, _, _ := newBossBarCommandTest(t)
	raw := []byte(`{
		"pools": [
			{
				"rolls": 100,
				"entries": [
					{
						"type": "minecraft:item",
						"name": "minecraft:diamond_sword",
						"functions": [
							{"function": "minecraft:set_count", "count": 100}
						]
					}
				]
			}
		]
	}`)
	table, err := parseLootTable(raw)
	if err != nil {
		t.Fatalf("parseLootTable failed: %v", err)
	}
	drops := rollLootTable(srv, table, lootRollContext{})
	if len(drops) != 4096 {
		t.Fatalf("expected total drops capped at 4096 stacks, got %d", len(drops))
	}
}

func TestR21ResolveDatapackTagMembersDepthCap(t *testing.T) {
	srv, _, _ := newBossBarCommandTest(t)
	srv.lootMu.Lock()
	srv.datapackTags = map[string]map[string][]string{
		"minecraft:item": {},
	}
	for i := 0; i < 80; i++ {
		cur := "test:t" + string(rune('a'+(i%26))) + "_" + string(rune('0'+(i/26)))
		next := "test:t" + string(rune('a'+((i+1)%26))) + "_" + string(rune('0'+((i+1)/26)))
		if i == 79 {
			srv.datapackTags["minecraft:item"][cur] = []string{"minecraft:stone"}
		} else {
			srv.datapackTags["minecraft:item"][cur] = []string{"#" + next}
		}
	}
	srv.lootMu.Unlock()
	members := srv.resolveDatapackTagMembers("minecraft:item", "#test:ta_0")
	if len(members) != 0 {
		t.Fatalf("expected deep acyclic tag chain (>64) to be truncated, got %v", members)
	}
}
