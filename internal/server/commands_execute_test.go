//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func newExecuteTestServer(t *testing.T) (*Server, *session, *bytes.Buffer) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Builder"}
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.testWorld().Close() })
	buffer := &bytes.Buffer{}
	player := &session{server: instance, writer: buffer, name: "Builder"}
	return instance, player, buffer
}

func TestExecutePositionedAndRotated(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]

	instance.handleCommand(player, "/execute positioned 5 100 7 run setblock ~ ~ ~ minecraft:stone")
	if got := instance.testWorld().BlockAt(5, 100, 7); got != stone {
		t.Fatalf("positioned block = %d, want stone", got)
	}

	buffer.Reset()
	// yaw=90 面向西，left = +Z；^1 ^ ^ 落在 (5,100,8)。
	instance.handleCommand(player, "/execute positioned 5 100 7 rotated 90 0 run setblock ^1 ^ ^ minecraft:stone")
	if got := instance.testWorld().BlockAt(5, 100, 8); got != stone {
		t.Fatalf("rotated local block = %d, want stone", got)
	}
}

func TestExecuteAtAndEntitySelectorKillTeleport(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, 100, 9.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}

	instance.handleCommand(player, "/execute at @e[type=zombie,limit=1] run setblock ~ ~ ~ minecraft:stone")
	if got := instance.testWorld().BlockAt(8, 100, 9); got != stone {
		t.Fatalf("execute at block = %d, want stone", got)
	}

	instance.handleCommand(player, "/tp @e[type=zombie] 3 101 4")
	instance.entityMu.Lock()
	x, y, z := zombie.X, zombie.Y, zombie.Z
	instance.entityMu.Unlock()
	if x != 3 || y != 101 || z != 4 {
		t.Fatalf("teleported zombie = (%v,%v,%v)", x, y, z)
	}

	instance.handleCommand(player, "/kill @e[type=zombie]")
	instance.entityMu.Lock()
	dead := zombie.Dead
	instance.entityMu.Unlock()
	if !dead {
		t.Fatal("zombie should be dead after /kill @e[type=zombie]")
	}

	// execute positioned 必须同时改变后续目标选择器的距离基准。
	far := instance.addMob(world.DimensionOverworld, mobZombie, 30.5, 64, 0.5)
	if far == nil {
		t.Fatal("second addMob returned nil")
	}
	instance.handleCommand(player, "/execute positioned 30 64 0 run kill @e[type=zombie,distance=..1]")
	instance.entityMu.Lock()
	farDead := far.Dead
	instance.entityMu.Unlock()
	if !farDead {
		t.Fatal("execute positioned did not feed selector distance")
	}
}

func TestKillEntitySelectorItem(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	stack, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.setPlayerPosition(4.5, 100, 4.5, 0, 0)
	itemEntity := instance.spawnItem(world.DimensionOverworld, stack, 4, 100, 4, 0, 0, 0, 0)
	if itemEntity == nil {
		t.Fatal("spawnItem returned nil")
	}
	instance.handleCommand(player, "/kill @e[type=item,distance=..8]")
	instance.entityMu.Lock()
	_, exists := instance.items[itemEntity.ID]
	instance.entityMu.Unlock()
	if exists {
		t.Fatal("item entity still exists after /kill @e[type=item]")
	}
}

func TestExecuteAsPlayerEntitySelector(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	player.uuid = [16]byte{9}
	player.markJoined()
	instance.players[player.uuid] = player
	player.setPlayerPosition(2.5, 100, 2.5, 0, 0)
	instance.handleCommand(player, "/execute as @e[type=player] run setblock 1 100 1 minecraft:stone")
	stone := registry.BlockStateIDs["minecraft:stone"]
	if got := instance.testWorld().BlockAt(1, 100, 1); got != stone {
		t.Fatalf("execute as block = %d, want stone", got)
	}
}

func TestResolveCommandEntitiesTypeAndDistance(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	player.setPlayerPosition(0, 64, 0, 0, 0)
	instance.addMob(world.DimensionOverworld, mobZombie, 1, 64, 0)
	instance.addMob(world.DimensionOverworld, mobPig, 20, 64, 0)
	entities, err := instance.resolveCommandEntities(player, "@e[type=zombie]")
	if err != nil || len(entities) != 1 || entities[0].typeName != "minecraft:zombie" {
		t.Fatalf("type selector = %v, %v", entities, err)
	}
	entities, err = instance.resolveCommandEntities(player, "@e[distance=..10,limit=1]")
	if err != nil || len(entities) != 1 {
		t.Fatalf("distance selector = %v, %v", entities, err)
	}
	if output := strings.ToLower(entities[0].typeName); output == "" {
		t.Fatal("entity type name empty")
	}
}

func TestClearCommandItemFilterAndLimit(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	stone, _ := item.FromName("minecraft:stone", 3)
	dirt, _ := item.FromName("minecraft:dirt", 2)
	player.inventory.Set(0, stone)
	player.inventory.Set(1, dirt)
	player.inventory.Set(2, stone)
	instance.handleCommand(player, "/clear stone 5")
	if got := player.inventory.Get(0).Count; got != 0 {
		t.Fatalf("slot 0 count = %d, want 0", got)
	}
	if got := player.inventory.Get(1); got.Count != 2 {
		t.Fatalf("dirt count = %d, want 2", got.Count)
	}
	if got := player.inventory.Get(2).Count; got != 1 {
		t.Fatalf("slot 2 count = %d, want 1", got)
	}
}
