//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestGameRuleCommandAndPersistence(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Op"}
	instance, conn := joinServer(t, cfg, "Op")
	defer conn.Close()
	player := findSession(t, instance, "Op")
	instance.handleCommand(player, "/gamerule minecraft:advance_time false")
	if instance.rules.doDaylightCycle.Load() {
		t.Fatal("doDaylightCycle was not disabled")
	}
	instance.handleCommand(player, "/gamerule fire_spread_radius_around_player 64")
	if got := instance.rules.fireSpreadRadiusAroundPlayer.Load(); got != 64 {
		t.Fatalf("fire radius = %d, want 64", got)
	}
	instance.handleCommand(player, "/gamerule nope true")
	if _, ok := instance.rules.get("nope"); ok {
		t.Fatal("unknown game rule was accepted")
	}

	content, err := os.ReadFile(filepath.Join(cfg.WorldDir, levelFileName))
	if err != nil {
		t.Fatal(err)
	}
	var state levelState
	if err := json.Unmarshal(content, &state); err != nil {
		t.Fatal(err)
	}
	if state.GameRules == nil {
		t.Fatal("gamerules missing from level.json")
	}
	loaded := &Server{config: cfg}
	loaded.rules.reset()
	if err := loaded.loadLevelState(); err != nil {
		t.Fatal(err)
	}
	if loaded.rules.doDaylightCycle.Load() {
		t.Fatal("doDaylightCycle not restored")
	}
	if got := loaded.rules.fireSpreadRadiusAroundPlayer.Load(); got != 64 {
		t.Fatalf("restored fire radius = %d, want 64", got)
	}
}

func TestDoDaylightCycleStopsWorldAge(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "NoDaylight")
	defer conn.Close()
	instance.rules.doDaylightCycle.Store(false)
	before := instance.worldAge.Load()
	instance.advanceWorldTime()
	if got := instance.worldAge.Load(); got != before {
		t.Fatalf("worldAge advanced from %d to %d with doDaylightCycle=false", before, got)
	}
}

func TestKeepInventoryPreventsDeathDrops(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "KeepInventory")
	defer conn.Close()
	player := findSession(t, instance, "KeepInventory")
	instance.rules.keepInventory.Store(true)
	instance.entityMu.Lock()
	beforeItems := len(instance.items)
	instance.entityMu.Unlock()
	if !instance.damagePlayer(player, maxPlayerHealth, "test", 0, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("lethal damage was not applied")
	}
	instance.entityMu.Lock()
	afterItems := len(instance.items)
	instance.entityMu.Unlock()
	if afterItems != beforeItems {
		t.Fatalf("keepInventory dropped %d items", afterItems-beforeItems)
	}
	if player.inventory.Get(0).IsEmpty() {
		t.Fatal("keepInventory cleared the inventory")
	}
}

func TestMobGriefingPreventsCreeperBlockDamage(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Griefing")
	defer conn.Close()
	player := findSession(t, instance, "Griefing")
	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(x)+2, int(y), int(z)
	// 先放一个确定的非空气方块，避免出生点原本是空气。
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("missing stone block state")
	}
	instance.testWorld().SetBlock(bx, by, bz, stone)
	instance.rules.mobGriefing.Store(false)
	instance.explode(player.dimensionID(), float64(bx)+0.5, float64(by)+0.5, float64(bz)+0.5, 1, 1, "Creeper", false)
	if got := instance.testWorld().BlockAt(bx, by, bz); got != stone {
		t.Fatalf("mobGriefing=false destroyed block: %d", got)
	}
}

func TestGameRuleCompletion(t *testing.T) {
	cfg := config.Default()
	cfg.Ops = []string{"Op"}
	instance := &Server{config: cfg, permissionIndex: buildPermissionIndex(cfg)}
	op := &session{name: "Op"}
	matches, start, length := instance.commandSuggestions(op, "/gamerule minecraft:advance_weather t")
	if len(matches) != 1 || matches[0] != "true" || start != len("/gamerule minecraft:advance_weather ") || length != 1 {
		t.Fatalf("gamerule completion = %v [%d,%d)", matches, start, length)
	}
}

// TestShowDeathMessagesSuppressesChat 验证 showDeathMessages=false 时死亡消息
// 不再广播到其他玩家，但死亡界面包仍发给死者（由 death_screen_test 覆盖）。
func TestShowDeathMessagesSuppressesChat(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Quiet")
	defer conn.Close()
	player := findSession(t, instance, "Quiet")
	instance.rules.showDeathMessages.Store(false)
	if !instance.damagePlayer(player, maxPlayerHealth, "test", 0, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("lethal damage was not applied")
	}
	// showDeathMessages 只抑制聊天广播，死亡界面包仍必须发给死者。
	expectPlayPacket(t, conn, protocol.PlayPacketIDPlayerCombatKill)
	// 死者不应再收到死亡消息 System Chat；给服务端 200ms 投递窗口后
	// 直接读取下一个包，超时即表示没有聊天广播。
	if err := conn.SetReadDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
		t.Fatal(err)
	}
	packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
	if err == nil {
		id, _, decodeErr := protocol.DecodeVarInt(packet)
		if decodeErr == nil && id == protocol.PlayPacketIDSystemChat {
			t.Fatalf("showDeathMessages=false broadcast death chat")
		}
	}
}

// TestDoTileDropsSuppressesBlockDrops 验证 doTileDrops=false 时破坏方块不生成
// 掉落物实体。
func TestDoTileDropsSuppressesBlockDrops(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "NoTileDrops")
	defer conn.Close()
	player := findSession(t, instance, "NoTileDrops")
	instance.rules.doTileDrops.Store(false)
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("missing stone block state")
	}
	instance.entityMu.Lock()
	before := len(instance.items)
	instance.entityMu.Unlock()
	x, y, z, _, _ := player.playerPosition()
	instance.dropBlockItem(player.dimensionID(), stone, int(x)+2, int(y), int(z), item.Stack{})
	instance.entityMu.Lock()
	after := len(instance.items)
	instance.entityMu.Unlock()
	if after != before {
		t.Fatalf("doTileDrops=false spawned %d block drops", after-before)
	}
}

// TestDoMobLootSuppressesMobDrops 验证 doMobLoot=false 时不生成生物死亡掉落，
// 恢复 true 后仍能正常生成。
func TestDoMobLootSuppressesMobDrops(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "NoMobLoot")
	defer conn.Close()
	player := findSession(t, instance, "NoMobLoot")
	x, y, z, _, _ := player.playerPosition()
	dim := player.dimensionID()
	countItems := func() int {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.items)
	}
	before := countItems()
	instance.rules.doMobLoot.Store(false)
	instance.dropMobLoot(mobWither, dim, x+2, y, z, 0, false, true)
	if after := countItems(); after != before {
		t.Fatalf("doMobLoot=false spawned %d drops", after-before)
	}
	instance.rules.doMobLoot.Store(true)
	instance.dropMobLoot(mobWither, dim, x+2, y, z, 0, false, true)
	if after := countItems(); after != before+1 {
		t.Fatalf("doMobLoot=true spawned %d drops, want 1", after-before)
	}
}

// TestDoTileDropsSuppressesCommandDestroy 验证 /setblock ... destroy 也遵守
// doTileDrops，而不是绕过 dropBlockItem 直接生成掉落。
func TestDoTileDropsSuppressesCommandDestroy(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"NoDestroyDrops"}
	instance, conn := joinServer(t, cfg, "NoDestroyDrops")
	defer conn.Close()
	player := findSession(t, instance, "NoDestroyDrops")
	stone, ok := registry.BlockStateIDs["minecraft:stone"]
	if !ok {
		t.Fatal("missing stone block state")
	}
	x, y, z, _, _ := player.playerPosition()
	bx, by, bz := int(x)+2, int(y), int(z)
	w := instance.testWorld()
	if !w.SetBlock(bx, by, bz, stone) {
		t.Fatal("放置 stone 失败")
	}
	instance.rules.doTileDrops.Store(false)
	instance.entityMu.Lock()
	before := len(instance.items)
	instance.entityMu.Unlock()
	instance.handleCommand(player, fmt.Sprintf("/setblock %d %d %d minecraft:air destroy", bx, by, bz))
	instance.entityMu.Lock()
	after := len(instance.items)
	instance.entityMu.Unlock()
	if after != before {
		t.Fatalf("/setblock destroy with doTileDrops=false spawned %d drops", after-before)
	}
	if !w.SetBlock(bx+1, by, bz, stone) {
		t.Fatal("放置 fill stone 失败")
	}
	instance.handleCommand(player, fmt.Sprintf("/fill %d %d %d %d %d %d minecraft:air destroy", bx+1, by, bz, bx+1, by, bz))
	instance.entityMu.Lock()
	after = len(instance.items)
	instance.entityMu.Unlock()
	if after != before {
		t.Fatalf("/fill destroy with doTileDrops=false spawned %d drops", after-before)
	}
}

// TestDoEntityDropsSuppressesItemFrameDrops 验证 doEntityDrops=false 时展示框
// 内容物和框本体都不掉落。
func TestDoEntityDropsSuppressesItemFrameDrops(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "NoFrameDrops")
	defer conn.Close()
	player := findSession(t, instance, "NoFrameDrops")
	px, py, pz, _, _ := player.playerPosition()
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	makeFrame := func(id int32) {
		instance.entityMu.Lock()
		if instance.frames == nil {
			instance.frames = make(map[int32]*frameEntity)
		}
		instance.frames[id] = &frameEntity{
			ID: id, Dim: player.dimensionID(), X: px + 1, Y: py, Z: pz, ItemID: stoneID,
		}
		instance.entityMu.Unlock()
	}
	countItems := func() int {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.items)
	}
	instance.rules.doEntityDrops.Store(false)
	makeFrame(1)
	before := countItems()
	if !instance.tryAttackItemFrame(player, 1) {
		t.Fatal("攻击展示框失败")
	}
	if after := countItems(); after != before {
		t.Fatalf("doEntityDrops=false spawned %d item frame drops", after-before)
	}
	instance.rules.doEntityDrops.Store(true)
	makeFrame(2)
	before = countItems()
	if !instance.tryAttackItemFrame(player, 2) {
		t.Fatal("攻击展示框失败")
	}
	if after := countItems(); after != before+2 {
		t.Fatalf("doEntityDrops=true spawned %d drops, want 2", after-before)
	}
}

func TestGameRule12111RegistryNamesAndLegacySemantics(t *testing.T) {
	var state gameRuleState
	state.reset()

	for _, tc := range []struct {
		query string
		want  string
	}{
		{"minecraft:show_death_messages", "true"},
		{"show_death_messages", "true"},
		{"minecraft:raids", "true"},
		{"minecraft:elytra_movement_check", "true"},
		{"minecraft:player_movement_check", "true"},
		{"minecraft:max_command_sequence_length", "65536"},
		{"minecraft:random_tick_speed", "3"},
		{"minecraft:players_sleeping_percentage", "100"},
		{"minecraft:max_snow_accumulation_height", "1"},
		{"minecraft:respawn_radius", "10"},
		{"minecraft:immediate_respawn", "false"},
		{"minecraft:limited_crafting", "false"},
		{"minecraft:max_entity_cramming", "24"},
		{"minecraft:max_block_modifications", "32768"},
		{"minecraft:max_command_forks", "65536"},
		{"minecraft:players_nether_portal_creative_delay", "0"},
		{"minecraft:players_nether_portal_default_delay", "80"},
		{"minecraft:command_blocks_work", "true"},
		{"minecraft:show_advancement_messages", "true"},
		{"minecraft:spawn_patrols", "true"},
		{"minecraft:spawn_wandering_traders", "true"},
		{"minecraft:spawn_wardens", "true"},
		{"minecraft:spawner_blocks_work", "true"},
		{"minecraft:spread_vines", "true"},
		{"minecraft:locator_bar", "true"},
		{"minecraft:fall_damage", "true"},
		{"minecraft:drowning_damage", "true"},
		{"minecraft:fire_damage", "true"},
		{"minecraft:freeze_damage", "true"},
		{"minecraft:pvp", "true"},
		{"minecraft:tnt_explodes", "true"},
		{"minecraft:ender_pearls_vanish_on_death", "true"},
		{"minecraft:allow_entering_nether_using_portals", "true"},
		{"minecraft:command_block_output", "true"},
		{"minecraft:spawn_monsters", "true"},
		{"minecraft:global_sound_events", "true"},
		{"minecraft:reduced_debug_info", "false"},
		{"minecraft:max_minecart_speed", "8"},
	} {
		got, ok := state.get(tc.query)
		if !ok || got != tc.want {
			t.Fatalf("get(%q) = (%q, %v), want (%q, true)", tc.query, got, ok, tc.want)
		}
	}

	for _, legacy := range []string{"doDaylightCycle", "disableRaids", "maxCommandChainLength", "showDeathMessages"} {
		if _, ok := state.get(legacy); ok {
			t.Fatalf("legacy camelCase rule %q unexpectedly accepted by get()", legacy)
		}
		err := state.set(legacy, "false")
		if err == nil || !strings.Contains(err.Error(), "minecraft:") {
			t.Fatalf("set(%q) err = %v, want migration rejection error", legacy, err)
		}
	}

	legacySaved := map[string]json.RawMessage{
		"doDaylightCycle":            json.RawMessage("false"),
		"disableRaids":               json.RawMessage("true"),
		"disableElytraMovementCheck": json.RawMessage("true"),
		"disablePlayerMovementCheck": json.RawMessage("true"),
		"maxCommandChainLength":      json.RawMessage("0"),
		"randomTickSpeed":            json.RawMessage("12"),
		"snowAccumulationHeight":     json.RawMessage("4"),
		"minecartMaxSpeed":           json.RawMessage("20"),
	}
	if err := state.load(legacySaved); err != nil {
		t.Fatalf("load legacy gamerules: %v", err)
	}
	if state.doDaylightCycle.Load() {
		t.Fatal("doDaylightCycle=false did not migrate to minecraft:advance_time=false")
	}
	if state.raidsEnabled() {
		t.Fatal("disableRaids=true did not invert to minecraft:raids=false")
	}
	if state.elytraMovementCheckEnabled() {
		t.Fatal("disableElytraMovementCheck=true did not invert to minecraft:elytra_movement_check=false")
	}
	if state.playerMovementCheckEnabled() {
		t.Fatal("disablePlayerMovementCheck=true did not invert to minecraft:player_movement_check=false")
	}
	if got := state.maxCommandChainLengthLimit(); got != 0 {
		t.Fatalf("max_command_sequence_length = %d, want 0", got)
	}
	if got := state.randomTickSpeedValue(); got != 12 {
		t.Fatalf("random_tick_speed = %d, want 12", got)
	}
	if got := state.maxSnowAccumulationHeightValue(); got != 4 {
		t.Fatalf("max_snow_accumulation_height = %d, want 4", got)
	}
	if got := state.maxMinecartSpeedValue(); got != 20 {
		t.Fatalf("max_minecart_speed = %d, want 20", got)
	}
	raw := state.raw()
	if _, ok := raw["minecraft:raids"]; !ok {
		t.Fatal("raw() missing canonical minecraft:raids key")
	}
	if _, ok := raw["disableRaids"]; ok {
		t.Fatal("raw() should not emit legacy disableRaids key")
	}
}

func TestGameRuleNumericBoundsValidation(t *testing.T) {
	var state gameRuleState
	state.reset()

	cases := []struct {
		rule    string
		valid   []string
		invalid []string
	}{
		{"minecraft:max_command_sequence_length", []string{"0", "1", "65536"}, []string{"-1", "abc"}},
		{"minecraft:max_block_modifications", []string{"1", "32768"}, []string{"0", "-5"}},
		{"minecraft:fire_spread_radius_around_player", []string{"-1", "0", "128"}, []string{"-2"}},
		{"minecraft:random_tick_speed", []string{"0", "3", "4096"}, []string{"-1"}},
		{"minecraft:max_snow_accumulation_height", []string{"0", "1", "8"}, []string{"-1", "9"}},
		{"minecraft:max_minecart_speed", []string{"1", "8", "1000"}, []string{"0", "1001"}},
		{"minecraft:players_sleeping_percentage", []string{"0", "100", "200"}, []string{"-1"}},
		{"minecraft:respawn_radius", []string{"0", "10"}, []string{"-1"}},
		{"minecraft:max_entity_cramming", []string{"0", "24"}, []string{"-1"}},
		{"minecraft:max_command_forks", []string{"0", "65536"}, []string{"-1"}},
		{"minecraft:players_nether_portal_creative_delay", []string{"0", "10"}, []string{"-1"}},
		{"minecraft:players_nether_portal_default_delay", []string{"0", "80"}, []string{"-1"}},
	}
	for _, tc := range cases {
		for _, v := range tc.valid {
			if err := state.set(tc.rule, v); err != nil {
				t.Fatalf("set(%q, %q) failed: %v", tc.rule, v, err)
			}
		}
		for _, v := range tc.invalid {
			if err := state.set(tc.rule, v); err == nil {
				t.Fatalf("set(%q, %q) unexpectedly succeeded", tc.rule, v)
			}
		}
	}
}

func TestGameRuleFireSpreadRadiusZeroDisablesSpread(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "FireZero")
	defer conn.Close()
	player := findSession(t, instance, "FireZero")
	x, y, z, _, _ := player.playerPosition()
	pos := [3]int{int(x), int(y), int(z)}

	if err := instance.rules.set("minecraft:fire_spread_radius_around_player", "0"); err != nil {
		t.Fatal(err)
	}
	if instance.fireSpreadAllowed(player.dimensionID(), pos) {
		t.Fatal("fire_spread_radius_around_player=0 should disable fire spread even at player position")
	}

	if err := instance.rules.set("minecraft:fire_spread_radius_around_player", "-1"); err != nil {
		t.Fatal(err)
	}
	if !instance.fireSpreadAllowed(player.dimensionID(), [3]int{pos[0] + 10000, pos[1], pos[2] + 10000}) {
		t.Fatal("fire_spread_radius_around_player=-1 should allow fire spread at any distance")
	}
}

func TestGameRuleRandomTickSpeedControlsSelection(t *testing.T) {
	instance := &Server{}
	instance.rules.reset()
	source := map[containerKey]struct{}{
		{dim: world.DimensionOverworld, x: 1, y: 64, z: 1}: {},
		{dim: world.DimensionOverworld, x: 2, y: 64, z: 1}: {},
		{dim: world.DimensionOverworld, x: 3, y: 64, z: 1}: {},
	}
	var scratch []containerKey
	if err := instance.rules.set("minecraft:random_tick_speed", "0"); err != nil {
		t.Fatal(err)
	}
	if got := instance.selectFarmTicks(&scratch, source); len(got) != 0 {
		t.Fatalf("random_tick_speed=0 selected %d blocks, want 0", len(got))
	}
	if err := instance.rules.set("minecraft:random_tick_speed", "4096"); err != nil {
		t.Fatal(err)
	}
	if got := instance.selectFarmTicks(&scratch, source); len(got) != len(source) {
		t.Fatalf("random_tick_speed=4096 selected %d blocks, want %d", len(got), len(source))
	}
}

func TestGameRuleSpawnMobsBlocksGeneratedEntities(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "SpawnGen")
	defer conn.Close()

	if err := instance.rules.set("minecraft:spawn_mobs", "false"); err != nil {
		t.Fatal(err)
	}
	instance.entityMu.Lock()
	before := len(instance.mobs)
	instance.entityMu.Unlock()
	instance.processGeneratedEntity(world.PendingEntity{
		Dim:  world.DimensionOverworld,
		Type: "minecraft:elder_guardian",
		X:    10.5, Y: 70, Z: 10.5,
	})
	instance.entityMu.Lock()
	after := len(instance.mobs)
	instance.entityMu.Unlock()
	if after != before {
		t.Fatalf("spawn_mobs=false spawned %d chunk-generated mobs, want 0", after-before)
	}
	if err := instance.rules.set("minecraft:spawn_mobs", "true"); err != nil {
		t.Fatal(err)
	}
	instance.processGeneratedEntity(world.PendingEntity{
		Dim:  world.DimensionOverworld,
		Type: "minecraft:elder_guardian",
		X:    10.5, Y: 70, Z: 10.5,
	})
	instance.entityMu.Lock()
	afterEnabled := len(instance.mobs)
	instance.entityMu.Unlock()
	if afterEnabled != before+1 {
		t.Fatalf("spawn_mobs=true spawned %d chunk-generated mobs, want 1", afterEnabled-before)
	}
}

func TestGameRuleInvertedMovementAndDamageGates(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "GateCheck")
	defer conn.Close()
	player := findSession(t, instance, "GateCheck")
	px, py, pz, _, _ := player.playerPosition()

	if player.acceptMove(px+50, py, pz, time.Now()) {
		t.Fatal("player_movement_check=true should reject 50-block single-tick move")
	}
	if err := instance.rules.set("minecraft:player_movement_check", "false"); err != nil {
		t.Fatal(err)
	}
	if !player.acceptMove(px+50, py, pz, time.Now()) {
		t.Fatal("player_movement_check=false should allow move without speed check")
	}
	if err := instance.rules.set("minecraft:player_movement_check", "true"); err != nil {
		t.Fatal(err)
	}

	player.elytraGliding.Store(true)
	if err := instance.rules.set("minecraft:elytra_movement_check", "false"); err != nil {
		t.Fatal(err)
	}
	if !player.acceptMove(px+50, py, pz, time.Now()) {
		t.Fatal("elytra_movement_check=false should allow gliding move")
	}
	player.elytraGliding.Store(false)

	if err := instance.rules.set("minecraft:fall_damage", "false"); err != nil {
		t.Fatal(err)
	}
	if instance.damagePlayer(player, 4, "fall", 0, instance.fallDamageTypeID, nil) {
		t.Fatal("fall_damage=false should block fall damage")
	}
	if err := instance.rules.set("minecraft:drowning_damage", "false"); err != nil {
		t.Fatal(err)
	}
	if instance.damagePlayer(player, 2, "drown", 0, instance.drownDamageTypeID, nil) {
		t.Fatal("drowning_damage=false should block drowning damage")
	}
	if err := instance.rules.set("minecraft:fire_damage", "false"); err != nil {
		t.Fatal(err)
	}
	if instance.damagePlayer(player, 2, "fire", 0, instance.fireDamageTypeID, nil) {
		t.Fatal("fire_damage=false should block fire damage")
	}
	if err := instance.rules.set("minecraft:freeze_damage", "false"); err != nil {
		t.Fatal(err)
	}
	if instance.damagePlayer(player, 2, "freeze", 0, freezeDamageType(), nil) {
		t.Fatal("freeze_damage=false should block freeze damage")
	}
}

// TestMobDropsFalseSuppressesXPAndEquipment 验证 minecraft:mob_drops=false 同时
// 阻断生物死亡经验球与装备掉落（盔甲架仍按非生物实体掉落）。
func TestMobDropsFalseSuppressesXPAndEquipment(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Slayer")
	defer conn.Close()
	player := findSession(t, instance, "Slayer")
	px, py, pz, _, _ := player.playerPosition()
	dim := player.dimensionID()

	countXP := func() int {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.xpOrbs)
	}
	countItems := func() int {
		instance.entityMu.Lock()
		defer instance.entityMu.Unlock()
		return len(instance.items)
	}

	// 1. 近战击杀僵尸：mob_drops=false 不生成经验球。
	instance.rules.doMobLoot.Store(false)
	z1 := instance.addMob(dim, mobZombie, px+1.5, py, pz)
	if z1 == nil {
		t.Fatal("addMob(zombie) failed")
	}
	instance.entityMu.Lock()
	z1.Health = 0.5
	instance.entityMu.Unlock()
	xpBefore := countXP()
	instance.handleAttack(player, z1.ID)
	if after := countXP(); after != xpBefore {
		t.Fatalf("mob_drops=false 近战击杀仍生成了经验球: %d -> %d", xpBefore, after)
	}

	// 2. 装备掉落：mob_drops=false 时多只带装备僵尸死亡也不掉落任何装备。
	itemsBefore := countItems()
	for i := 0; i < 30; i++ {
		z := instance.addMob(dim, mobZombie, px+2.5, py, pz)
		instance.entityMu.Lock()
		z.Dead = true
		z.HurtByName = "Slayer"
		for slot := range z.Equipment {
			z.Equipment[slot] = item.Stack{ItemID: 1, Count: 1}
		}
		instance.entityMu.Unlock()
	}
	instance.tickMobs(instance.playerSnapshot())
	if after := countItems(); after != itemsBefore {
		t.Fatalf("mob_drops=false 死亡仍掉落了装备: %d -> %d", itemsBefore, after)
	}

	// 3. 恢复 mob_drops=true 后近战击杀正常生成经验球。
	instance.rules.doMobLoot.Store(true)
	z2 := instance.addMob(dim, mobZombie, px+1.5, py, pz)
	if z2 == nil {
		t.Fatal("addMob(zombie2) failed")
	}
	instance.entityMu.Lock()
	z2.Health = 0.1
	instance.entityMu.Unlock()
	xpBefore = countXP()
	instance.worldAge.Add(20)
	player.lastAttackAt.Store(0)
	instance.handleAttack(player, z2.ID)
	if after := countXP(); after <= xpBefore {
		t.Fatalf("mob_drops=true 近战击杀未生成经验球: %d -> %d", xpBefore, after)
	}
}

// TestDoMobLootCanonicalAndLegacyPersistence 核实 doMobLoot/minecraft:mob_drops
// 的规范名、旧存档别名迁移与默认值语义。
func TestDoMobLootCanonicalAndLegacyPersistence(t *testing.T) {
	var r gameRuleState
	r.reset()
	if val, ok := r.get("minecraft:mob_drops"); !ok || val != "true" {
		t.Fatalf("default minecraft:mob_drops = (%q, %v), want (true, true)", val, ok)
	}
	// 旧版存档键 doMobLoot 加载后应正确迁移到 minecraft:mob_drops。
	if err := r.load(map[string]json.RawMessage{"doMobLoot": json.RawMessage("false")}); err != nil {
		t.Fatalf("load legacy doMobLoot: %v", err)
	}
	if r.doMobLoot.Load() {
		t.Fatal("legacy doMobLoot=false did not disable doMobLoot")
	}
	snap := r.raw()
	if string(snap["minecraft:mob_drops"]) != "false" {
		t.Fatalf("snapshot[minecraft:mob_drops] = %s, want false", snap["minecraft:mob_drops"])
	}
}
