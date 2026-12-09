//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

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
	instance.handleCommand(player, "/gamerule doDaylightCycle false")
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
	matches, start, length := instance.commandSuggestions(op, "/gamerule doWeatherCycle t")
	if len(matches) != 1 || matches[0] != "true" || start != len("/gamerule doWeatherCycle ") || length != 1 {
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
	observer := &session{server: instance, name: "Watcher", uuid: [16]byte{9}}
	observer.joined.Store(true)
	observer.pose.Store(&playerPose{dim: world.DimensionOverworld})
	var buf bytes.Buffer
	observer.writer = &buf
	instance.mu.Lock()
	instance.players[observer.uuid] = observer
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	instance.rules.showDeathMessages.Store(false)
	if !instance.damagePlayer(player, maxPlayerHealth, "test", 0, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("lethal damage was not applied")
	}
	// showDeathMessages 只抑制聊天广播，死亡界面包仍必须发给死者。
	expectPlayPacket(t, conn, protocol.PlayPacketIDPlayerCombatKill)
	if bytes.Contains(buf.Bytes(), []byte("was slain")) {
		t.Fatalf("showDeathMessages=false broadcast death chat: %q", buf.Bytes())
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
