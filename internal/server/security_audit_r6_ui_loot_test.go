//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"io"
	"math"
	"os"
	"path/filepath"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestSecurityR6DialogValidationAndGuards(t *testing.T) {
	// Negative max_length must be rejected.
	if _, err := parseDialogJSON("test:neg_len", []byte(`{
		"type": "minecraft:notice",
		"title": "t",
		"inputs": [{"type": "minecraft:text", "key": "k", "max_length": -1}]
	}`)); err == nil {
		t.Fatal("expected negative max_length to be rejected")
	}

	// Excessively large max_length must be clamped.
	def, err := parseDialogJSON("test:big_len", []byte(`{
		"type": "minecraft:notice",
		"title": "t",
		"inputs": [{"type": "minecraft:text", "key": "k", "max_length": 999999}]
	}`))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if def.Inputs[0].MaxLength != 1024 {
		t.Fatalf("expected max_length clamped to 1024, got %d", def.Inputs[0].MaxLength)
	}

	// Step overflow producing Inf/NaN must be rejected.
	tinyStep := 1e-320
	rangeDef := dialogDefinition{
		ID:   "test:step",
		Type: dialogTypeNotice,
		Inputs: []dialogInput{{
			Type:  dialogInputNumberRange,
			Key:   "n",
			Start: 0,
			End:   10,
			Step:  &tinyStep,
		}},
	}
	if _, err := validateDialogSubmission(rangeDef, map[string]any{"n": float64(5)}); err == nil {
		t.Fatal("expected non-finite step division to fail validation")
	}

	// Unjoined player cannot show or trigger dialogs.
	s := &Server{}
	p := &session{writer: io.Discard}
	if s.showDialogToPlayer(p, "minecraft:server_links") {
		t.Fatal("expected unjoined player to be rejected by showDialogToPlayer")
	}
	p.joined.Store(true)
	p.dead.Store(true)
	s.handleCustomClickAction(p, protocol.CustomClickAction{ID: "minecraft:server_links"})
}

func TestSecurityR6GrindstoneAtomicTakeAndGuards(t *testing.T) {
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{}
	st := &grindstoneState{
		dim:    world.DimensionOverworld,
		pos:    [3]int{0, 64, 0},
		inputs: [2]item.Stack{{ItemID: stoneID, Count: 1}, {ItemID: stoneID, Count: 1}},
		result: item.Stack{ItemID: stoneID, Count: 2},
	}
	p := &session{writer: io.Discard}
	p.joined.Store(true)

	// First atomic take succeeds; second returns false (no duplication).
	taken, ok := s.grindstoneTake(p, st)
	if !ok || taken.Count != 2 {
		t.Fatalf("expected first grindstoneTake to succeed with count 2, got ok=%v count=%d", ok, taken.Count)
	}
	if _, ok2 := s.grindstoneTake(p, st); ok2 {
		t.Fatal("expected second grindstoneTake to fail")
	}

	// Out-of-bounds inputStack returns empty instead of panicking.
	if !st.inputStack(-1).IsEmpty() || !st.inputStack(99).IsEmpty() {
		t.Fatal("expected OOB inputStack to return empty stack")
	}

	// Spectator and dead players fail grindstoneStillValid.
	p.gameMode.Store(uint32(config.GameModeSpectator))
	if s.grindstoneStillValid(p, st) {
		t.Fatal("expected spectator to fail grindstoneStillValid")
	}
	p.gameMode.Store(uint32(config.GameModeSurvival))
	p.dead.Store(true)
	if s.grindstoneStillValid(p, st) {
		t.Fatal("expected dead player to fail grindstoneStillValid")
	}

	// Negative damage in merge must not overflow durability.
	swordID, err := registry.ItemID("minecraft:diamond_sword")
	if err != nil {
		t.Fatal(err)
	}
	merged := grindstoneMergeItems(
		item.Stack{ItemID: swordID, Count: 1, Damage: -1000},
		item.Stack{ItemID: swordID, Count: 1, Damage: -1000},
	)
	if merged.Damage < 0 {
		t.Fatalf("expected non-negative merged damage, got %d", merged.Damage)
	}
}

func TestSecurityR6ShelfGuards(t *testing.T) {
	s := &Server{}
	p := &session{writer: io.Discard}
	// Nil, dead, and spectator players must be rejected.
	if s.tryUseShelf(nil, protocol.UseItemOn{}, 0) {
		t.Fatal("expected nil player to be rejected")
	}
	p.dead.Store(true)
	if s.tryUseShelf(p, protocol.UseItemOn{}, 0) {
		t.Fatal("expected dead player to be rejected")
	}
	p.dead.Store(false)
	p.gameMode.Store(uint32(config.GameModeSpectator))
	if s.tryUseShelf(p, protocol.UseItemOn{}, 0) {
		t.Fatal("expected spectator to be rejected")
	}
}

func TestSecurityR6PotionsAndEffectsNaNGuards(t *testing.T) {
	effects := []registry.PotionEffect{{ID: registry.MobEffectSpeed, Duration: 100, Amplifier: 0}}
	if got := potionEffectsAt(effects, math.NaN(), 4); got != nil {
		t.Fatal("expected NaN distanceSq to return nil")
	}
	if got := potionEffectsAt(effects, 1, math.Inf(1)); got != nil {
		t.Fatal("expected Inf radius to return nil")
	}
	if got := potionEffectsAt(effects, -1, 4); got != nil {
		t.Fatal("expected negative distanceSq to return nil")
	}

	s := &Server{arrowsEnabled: true, splashPotionTypeID: 1, lingeringPotionTypeID: 2}
	if s.spawnPotionProjectile(world.DimensionOverworld, math.NaN(), 0, 0, 0, 0, 0, 1, 1, 1, false) {
		t.Fatal("expected NaN x to be rejected in spawnPotionProjectile")
	}
	if s.spawnPotionProjectile(world.DimensionOverworld, 0, 0, 0, math.Inf(1), 0, 0, 1, 1, 1, false) {
		t.Fatal("expected Inf vx to be rejected in spawnPotionProjectile")
	}

	s.addPotionCloud(potionShatter{dim: world.DimensionOverworld, x: math.NaN(), y: 0, z: 0, potionID: 2})
	if len(s.potionClouds) != 0 {
		t.Fatalf("expected NaN cloud to be rejected, got %d clouds", len(s.potionClouds))
	}

	// Spectator must be ignored by applyPotionEffects.
	spec := &session{writer: io.Discard, health: 20, food: 10, saturation: 5}
	spec.gameMode.Store(uint32(config.GameModeSpectator))
	if pkts := s.applyPotionEffects(spec, effects); len(pkts) != 0 {
		t.Fatalf("expected spectator to receive no potion packets, got %d", len(pkts))
	}

	// NaN / Inf / negative addSaturation must not corrupt food or saturation.
	spec.gameMode.Store(uint32(config.GameModeSurvival))
	spec.addSaturation(float32(math.NaN()))
	spec.addSaturation(float32(math.Inf(1)))
	spec.addSaturation(-5)
	if spec.food != 10 || spec.saturation != 5 {
		t.Fatalf("expected food=10 saturation=5 unchanged, got food=%d saturation=%v", spec.food, spec.saturation)
	}
}

func TestSecurityR6StatsCapsAndPositiveDelta(t *testing.T) {
	p := &session{writer: io.Discard, name: "StatTester"}
	for i := int32(0); i < maxPlayerStatEntries+50; i++ {
		p.awardStat(protocol.StatTypeCustom, i, 1)
	}
	if got := len(p.stats); got != maxPlayerStatEntries {
		t.Fatalf("expected stats map capped at %d, got %d", maxPlayerStatEntries, got)
	}

	s := &Server{}
	s.awardPlayerStat(p, scoreboardStatMined, "minecraft:stone", -5)
	if categoryID, ok := statCategoryID(scoreboardStatMined); ok {
		if statID, ok := statRegistryID(categoryID, "minecraft:stone"); ok {
			if v := p.statValue(categoryID, statID); v != 0 {
				t.Fatalf("expected negative delta ignored, got %d", v)
			}
		}
	}
}

func TestSecurityR6LootCapsAndSymlinks(t *testing.T) {
	swordID, err := registry.ItemID("minecraft:diamond_sword")
	if err != nil {
		t.Fatal(err)
	}
	// appendSplitLootStack must cap split count even with huge Count.
	split := appendSplitLootStack(nil, item.Stack{ItemID: swordID, Count: math.MaxInt32})
	if len(split) > 1024 {
		t.Fatalf("expected appendSplitLootStack capped at 1024, got %d", len(split))
	}

	// set_count and limit_count must cap to maxLootStackCount.
	s := &Server{}
	got := applyLootSetCount(s, json.RawMessage(`{"count": 2147483647}`), item.Stack{ItemID: swordID, Count: 1})
	if got.Count != maxLootStackCount {
		t.Fatalf("expected set_count capped at %d, got %d", maxLootStackCount, got.Count)
	}
	gotLimit := applyLootFunctionExtended(s, lootFunction{
		Type: lootFunctionLimitCount,
		Raw:  json.RawMessage(`{"function":"minecraft:limit_count","limit":{"min":2147483647}}`),
	}, item.Stack{ItemID: swordID, Count: 1}, lootRollContext{})
	if gotLimit.Count != maxLootStackCount {
		t.Fatalf("expected limit_count capped at %d, got %d", maxLootStackCount, gotLimit.Count)
	}

	// ore_drops must not overflow int32 on extreme luck/count.
	gotBonus := applyLootFunctionExtended(s, lootFunction{
		Type: lootFunctionApplyBonus,
		Raw:  json.RawMessage(`{"function":"minecraft:apply_bonus","formula":"minecraft:ore_drops"}`),
	}, item.Stack{ItemID: swordID, Count: maxLootStackCount}, lootRollContext{Luck: math.MaxInt32})
	if gotBonus.Count < 1 || gotBonus.Count > maxLootStackCount {
		t.Fatalf("expected ore_drops count in [1, %d], got %d", maxLootStackCount, gotBonus.Count)
	}

	// Symlink loot table / tag files must be skipped.
	root := t.TempDir()
	outside := filepath.Join(t.TempDir(), "secret.json")
	if err := os.WriteFile(outside, []byte(`{"pools":[{"rolls":1,"entries":[{"type":"minecraft:item","name":"minecraft:diamond"}]}]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	lootDir := filepath.Join(root, "datapacks", "p1", "data", "minecraft", "loot_table")
	if err := os.MkdirAll(lootDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(lootDir, "sym.json")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if err := s.loadLootTableDatapack(root); err != nil {
		t.Fatalf("unexpected error loading datapack with symlink: %v", err)
	}
	if _, ok := s.lootTableByID("minecraft:sym"); ok {
		t.Fatal("expected symlinked loot table to be skipped")
	}

	tagDir := filepath.Join(root, "datapacks", "p1", "data", "minecraft", "tags", "item")
	if err := os.MkdirAll(tagDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(tagDir, "sym_tag.json")); err != nil {
		t.Skipf("symlink not supported: %v", err)
	}
	if err := s.loadDatapackTags(root); err != nil {
		t.Fatalf("unexpected error loading datapack tags with symlink: %v", err)
	}
}

func TestSecurityR6CommandValidation(t *testing.T) {
	// commandBlockPositionFrom must reject NaN/Inf.
	if _, _, _, err := commandBlockPositionFrom(commandSource{x: math.NaN()}, "~", "64", "0"); err == nil {
		t.Fatal("expected NaN position to be rejected")
	}

	// parseBlockStateProps must reject > 64 properties.
	many := "a=1"
	for i := 0; i < 70; i++ {
		many += ",k" + string(rune('a'+(i%26))) + string(rune('0'+(i/26))) + "=1"
	}
	if _, err := parseBlockStateProps(many); err == nil {
		t.Fatal("expected > 64 block state properties to be rejected")
	}

	// parseSelectorCoordinate must reject overflow to Inf.
	if _, err := parseSelectorCoordinate("~1e308", 1e308); err == nil {
		t.Fatal("expected relative selector coordinate overflow to be rejected")
	}

	// resolveCommandTargetsFrom must reject > 64 selector options.
	s := &Server{}
	sel := "@a["
	for i := 0; i < 65; i++ {
		if i > 0 {
			sel += ","
		}
		sel += "tag=x"
	}
	sel += "]"
	if _, err := s.resolveCommandTargetsFrom(nil, commandSource{}, sel); err == nil {
		t.Fatal("expected > 64 selector options to be rejected")
	}
}
