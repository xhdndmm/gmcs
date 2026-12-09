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

func TestClearCommandItemTag(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	planks, _ := item.FromName("minecraft:oak_planks", 3)
	stone, _ := item.FromName("minecraft:stone", 2)
	player.inventory.Set(0, planks)
	player.inventory.Set(1, stone)
	instance.handleCommand(player, "/clear #minecraft:planks")
	if got := player.inventory.Get(0); !got.IsEmpty() {
		t.Fatalf("planks = %+v, want empty", got)
	}
	if got := player.inventory.Get(1).Count; got != 2 {
		t.Fatalf("stone count = %d, want 2", got)
	}
}

func TestResolveCommandEntitiesExtendedKinds(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	instance.entityMu.Lock()
	instance.arrowsEnabled = true
	instance.xpOrbsEnabled = true
	instance.tntsEnabled = true
	if instance.arrows == nil {
		instance.arrows = make(map[int32]*arrowEntity)
	}
	if instance.xpOrbs == nil {
		instance.xpOrbs = make(map[int32]*xpOrb)
	}
	if instance.vehicles == nil {
		instance.vehicles = make(map[int32]*vehicle)
	}
	if instance.tnts == nil {
		instance.tnts = make(map[int32]*primedTnt)
	}
	instance.arrows[101] = &arrowEntity{ID: 101, Dim: world.DimensionOverworld, X: 1, Y: 64, Z: 1}
	instance.xpOrbs[102] = &xpOrb{ID: 102, Dim: world.DimensionOverworld, X: 2, Y: 64, Z: 2}
	instance.vehicles[103] = &vehicle{ID: 103, ItemName: "minecraft:oak_boat", Dim: world.DimensionOverworld, X: 3, Y: 64, Z: 3}
	instance.tnts[104] = &primedTnt{ID: 104, Dim: world.DimensionOverworld, X: 4, Y: 64, Z: 4}
	instance.entityMu.Unlock()

	cases := []struct {
		selector string
		typeName string
	}{
		{"@e[type=arrow]", "minecraft:arrow"},
		{"@e[type=experience_orb]", "minecraft:experience_orb"},
		{"@e[type=oak_boat]", "minecraft:oak_boat"},
		{"@e[type=tnt]", "minecraft:tnt"},
	}
	for _, tc := range cases {
		entities, err := instance.resolveCommandEntities(player, tc.selector)
		if err != nil || len(entities) != 1 || entities[0].typeName != tc.typeName {
			t.Fatalf("%s = %v, %v; want type %s", tc.selector, entities, err, tc.typeName)
		}
	}
}

func TestResolveCommandEntitiesSpecialKinds(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	instance.entityMu.Lock()
	if instance.frames == nil {
		instance.frames = make(map[int32]*frameEntity)
	}
	instance.frames[201] = &frameEntity{ID: 201, Dim: world.DimensionOverworld, X: 1, Y: 64, Z: 1}
	instance.dragon = &dragonEntity{ID: 202, Dim: world.DimensionEnd, X: 0, Y: 78, Z: 0, Health: 200}
	instance.dragonCrystals = []*endCrystal{{ID: 203, Dim: world.DimensionEnd, X: 42, Y: 76, Z: 0}}
	instance.entityMu.Unlock()

	cases := []struct {
		selector string
		dim      world.Dimension
		typeName string
	}{
		{"@e[type=item_frame]", world.DimensionOverworld, "minecraft:item_frame"},
		{"@e[type=ender_dragon]", world.DimensionEnd, "minecraft:ender_dragon"},
		{"@e[type=end_crystal]", world.DimensionEnd, "minecraft:end_crystal"},
	}
	for _, tc := range cases {
		entities, err := instance.resolveCommandEntitiesFrom(player, commandSource{dim: tc.dim}, tc.selector)
		if err != nil || len(entities) != 1 || entities[0].typeName != tc.typeName {
			t.Fatalf("%s = %v, %v; want %s", tc.selector, entities, err, tc.typeName)
		}
	}
}

// TestExecuteIfUnlessConditions 验证 if/unless 的 block 与 score 条件。
func TestExecuteIfUnlessConditions(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{42}
	player.markJoined()
	instance.players[player.uuid] = player
	instance.handleCommand(player, "/scoreboard objectives add points dummy")
	instance.handleCommand(player, "/scoreboard players set @s points 7")
	instance.testWorld().SetBlock(5, 100, 7, registry.BlockStateIDs["minecraft:stone"])

	buffer.Reset()
	instance.handleCommand(player, "/execute if block 5 100 7 minecraft:stone run setblock 1 100 1 minecraft:stone")
	if got := instance.testWorld().BlockAt(1, 100, 1); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatal("if block condition did not run command")
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute unless block 5 100 7 minecraft:stone run setblock 2 100 2 minecraft:stone")
	if got := instance.testWorld().BlockAt(2, 100, 2); got != world.AirBlock {
		t.Fatal("unless block condition should not run command")
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute if score @s points = @s points run setblock 3 100 3 minecraft:stone")
	if got := instance.testWorld().BlockAt(3, 100, 3); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatal("if score equal condition did not run command")
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute if score @s points >= @s points run setblock 4 100 4 minecraft:stone")
	if got := instance.testWorld().BlockAt(4, 100, 4); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatal("if score >= condition did not run command")
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute if dimension overworld run setblock 10 100 10 minecraft:stone")
	if got := instance.testWorld().BlockAt(10, 100, 10); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatal("if dimension overworld did not run command")
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute if dimension the_nether run setblock 11 100 11 minecraft:stone")
	if got := instance.testWorld().BlockAt(11, 100, 11); got != world.AirBlock {
		t.Fatal("if dimension the_nether should not run in overworld")
	}

	buffer.Reset()
	instance.handleCommand(player, "/execute if loaded 5 100 7 run setblock 12 100 12 minecraft:stone")
	if got := instance.testWorld().BlockAt(12, 100, 12); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatal("if loaded loaded chunk did not run")
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute unless loaded 4000 100 4000 run setblock 13 100 13 minecraft:stone")
	if got := instance.testWorld().BlockAt(13, 100, 13); got != registry.BlockStateIDs["minecraft:stone"] {
		t.Fatal("unless loaded unloaded chunk did not run")
	}

	stone := registry.BlockStateIDs["minecraft:stone"]
	instance.testWorld().SetBlock(5, 100, 7, stone)
	instance.testWorld().SetBlock(15, 100, 17, stone)
	buffer.Reset()
	instance.handleCommand(player, "/execute if blocks 5 100 7 5 100 7 15 100 17 run setblock 16 100 16 minecraft:stone")
	if got := instance.testWorld().BlockAt(16, 100, 16); got != stone {
		t.Fatal("if blocks equal regions did not run")
	}
	instance.testWorld().SetBlock(15, 100, 17, world.AirBlock)
	buffer.Reset()
	instance.handleCommand(player, "/execute unless blocks 5 100 7 5 100 7 15 100 17 run setblock 17 100 17 minecraft:stone")
	if got := instance.testWorld().BlockAt(17, 100, 17); got != stone {
		t.Fatal("unless blocks unequal regions did not run")
	}
	// masked：源空气块不参与比较，因此源空气/目标石仍匹配。
	instance.testWorld().SetBlock(5, 100, 7, world.AirBlock)
	instance.testWorld().SetBlock(15, 100, 17, stone)
	buffer.Reset()
	instance.handleCommand(player, "/execute if blocks 5 100 7 5 100 7 15 100 17 masked run setblock 18 100 18 minecraft:stone")
	if got := instance.testWorld().BlockAt(18, 100, 18); got != stone {
		t.Fatal("if blocks masked did not ignore source air")
	}

	// items：玩家快捷栏中的物品谓词。
	player.inventory.Set(item.SlotHotbarStart, item.Stack{ItemID: registry.ItemIDs["minecraft:stone"], Count: 1})
	buffer.Reset()
	instance.handleCommand(player, "/execute if items entity @s hotbar.0 minecraft:stone run setblock 19 100 19 minecraft:stone")
	if got := instance.testWorld().BlockAt(19, 100, 19); got != stone {
		t.Fatal("if items matching item did not run")
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute unless items entity @s hotbar.0 minecraft:dirt run setblock 20 100 20 minecraft:stone")
	if got := instance.testWorld().BlockAt(20, 100, 20); got != stone {
		t.Fatal("unless items mismatching item did not run")
	}

	biomeID, ok := instance.testWorld().BiomeAt(5, 7)
	if ok {
		names := registry.SyncEntryNames("minecraft:worldgen/biome")
		if int(biomeID) < len(names) {
			buffer.Reset()
			instance.handleCommand(player, "/execute if biome 5 100 7 "+names[biomeID]+" run setblock 14 100 14 minecraft:stone")
			if got := instance.testWorld().BlockAt(14, 100, 14); got != registry.BlockStateIDs["minecraft:stone"] {
				t.Fatal("if biome matching did not run")
			}
		}
	}
}

// TestExecuteIfDataCondition 验证 if/unless data entity|block 路径判定。
func TestExecuteIfDataCondition(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{43}
	player.markJoined()
	instance.players[player.uuid] = player
	stone := registry.BlockStateIDs["minecraft:stone"]
	instance.handleCommand(player, "/tag @s add friendly")

	buffer.Reset()
	instance.handleCommand(player, "/execute if data entity @s Tags run setblock 6 100 6 minecraft:stone")
	if got := instance.testWorld().BlockAt(6, 100, 6); got != stone {
		t.Fatal("if data entity existing path did not run")
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute unless data entity @s Missing run setblock 7 100 7 minecraft:stone")
	if got := instance.testWorld().BlockAt(7, 100, 7); got != stone {
		t.Fatal("unless data missing path did not run")
	}

	typeID, _ := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:chest")
	if err := instance.testWorld().SetBlockEntity(5, 99, 7, world.BlockEntity{TypeID: typeID, LootTable: "minecraft:chests/simple_dungeon"}); err != nil {
		t.Fatal(err)
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute if data block 5 99 7 LootTable run setblock 8 100 8 minecraft:stone")
	if got := instance.testWorld().BlockAt(8, 100, 8); got != stone {
		t.Fatal("if data block existing path did not run")
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute if data block 5 99 7 Missing run setblock 9 100 9 minecraft:stone")
	if got := instance.testWorld().BlockAt(9, 100, 9); got != world.AirBlock {
		t.Fatal("if data block missing path should not run")
	}
}
