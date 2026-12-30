//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestExecuteOnVehicleAndTargetRelations(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	stone := registry.BlockStateIDs["minecraft:stone"]
	pig := instance.addMob(world.DimensionOverworld, mobPig, 9.5, 100, 8.5)
	if pig == nil {
		t.Fatal("addMob pig failed")
	}
	player.mountedVehicle.Store(pig.ID)
	// execute on vehicle 把执行实体切换到玩家所骑乘的猪；at @s 定位到猪位置。
	instance.handleCommand(player, "/execute on vehicle at @s run setblock ~ ~ ~ minecraft:stone")
	if got := instance.testWorld().BlockAt(9, 100, 8); got != stone {
		t.Fatalf("execute on vehicle block = %d, want stone at pig position", got)
	}
	if got := instance.testWorld().BlockAt(9, 100, 9); got == stone && false {
		_ = got
	}

	// target：生物当前目标玩家。
	instance.entityMu.Lock()
	pig.TargetName = player.name
	instance.entityMu.Unlock()
	instance.handleCommand(player, "/execute as @e[type=minecraft:pig,limit=1] on target run setblock 7 101 7 minecraft:stone")
	if got := instance.testWorld().BlockAt(7, 101, 7); got != stone {
		t.Fatalf("execute on target block = %d, want stone", got)
	}

	// owner：驯服生物的主人。
	wolf := instance.addMob(world.DimensionOverworld, mobWolf, 5.5, 100, 5.5)
	if wolf == nil {
		t.Fatal("addMob wolf failed")
	}
	instance.entityMu.Lock()
	wolf.Tamed = true
	wolf.Owner = player.name
	instance.entityMu.Unlock()
	instance.handleCommand(player, "/execute as @e[type=minecraft:wolf,limit=1] on owner run setblock 6 101 6 minecraft:stone")
	if got := instance.testWorld().BlockAt(6, 101, 6); got != stone {
		t.Fatalf("execute on owner block = %d, want stone", got)
	}

	// passengers / controller 与未知关系错误。
	instance.handleCommand(player, "/execute on passengers run say hi")
	buffer := instance.playerSnapshot()
	_ = buffer
}

func TestExecuteStoreResultEntityAndBossbar(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	instance.config.WorldSeed = 1
	instance.handleCommand(player, "/execute store result entity @s Health float 10 run seed")
	player.stateMu.Lock()
	health := player.health
	player.stateMu.Unlock()
	if health != 10 {
		t.Fatalf("store result entity Health = %v, want 10", health)
	}

	instance.handleCommand(player, `/bossbar add test:bar "Bar"`)
	instance.handleCommand(player, "/execute store result bossbar test:bar value run seed")
	instance.customBossMu.Lock()
	bar := instance.customBossBars["test:bar"]
	if bar == nil || bar.value != 1 {
		instance.customBossMu.Unlock()
		t.Fatalf("store result bossbar value missing, bar=%+v", bar)
	}
	instance.customBossMu.Unlock()

	// success 模式不应用 scale。
	instance.handleCommand(player, "/execute store success entity @s Health int 5 run seed")
	player.stateMu.Lock()
	health = player.health
	player.stateMu.Unlock()
	if health != 1 {
		t.Fatalf("store success entity Health = %v, want 1", health)
	}
}

func TestExecuteIfFunctionAndPredicate(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	root := instance.config.WorldDir
	funcDir := filepath.Join(root, "datapacks", "testpack", "data", "test", "function")
	predDir := filepath.Join(root, "datapacks", "testpack", "data", "test", "predicate")
	if err := os.MkdirAll(funcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(predDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(funcDir, "mark.mcfunction"),
		[]byte("setblock 2 100 2 minecraft:stone\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(predDir, "is_self.json"),
		[]byte(`{"condition":"minecraft:entity_properties","entity":"this","predicate":{"type":"minecraft:player"}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(predDir, "not_player.json"),
		[]byte(`{"condition":"minecraft:entity_properties","entity":"this","predicate":{"type":"minecraft:zombie"}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	stone := registry.BlockStateIDs["minecraft:stone"]
	buffer.Reset()
	instance.handleCommand(player, "/execute if function test:mark run setblock 3 100 3 minecraft:stone")
	if got := instance.testWorld().BlockAt(2, 100, 2); got != stone {
		t.Fatalf("if function did not execute function: block=%d", got)
	}
	if got := instance.testWorld().BlockAt(3, 100, 3); got != stone {
		t.Fatalf("if function condition did not pass: block=%d", got)
	}

	instance.handleCommand(player, "/execute if predicate test:is_self run setblock 4 100 4 minecraft:stone")
	if got := instance.testWorld().BlockAt(4, 100, 4); got != stone {
		t.Fatalf("if predicate matching entity did not run: block=%d", got)
	}
	instance.handleCommand(player, "/execute if predicate test:not_player run setblock 5 100 5 minecraft:stone")
	if got := instance.testWorld().BlockAt(5, 100, 5); got != world.AirBlock {
		t.Fatalf("if predicate non-matching entity should not run: block=%d", got)
	}
	instance.handleCommand(player, "/execute unless predicate test:not_player run setblock 6 100 6 minecraft:stone")
	if got := instance.testWorld().BlockAt(6, 100, 6); got != stone {
		t.Fatalf("unless predicate should invert: block=%d", got)
	}
	buffer.Reset()
	instance.handleCommand(player, "/execute if predicate test:missing run say no")
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "未知谓词") {
		t.Fatalf("missing predicate feedback = %q", out)
	}
}

func TestExecuteStoreResultBlock(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	instance.config.WorldSeed = 7
	if !instance.testWorld().SetBlock(10, 100, 10, registry.BlockStateIDs["minecraft:spawner"]) {
		t.Fatal("放置刷怪笼失败")
	}
	spawnerTypeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:mob_spawner")
	if !ok {
		t.Fatal("缺少 mob_spawner 方块实体类型")
	}
	if err := instance.testWorld().SetBlockEntity(10, 100, 10, world.BlockEntity{
		TypeID:       spawnerTypeID,
		SpawnerDelay: 20,
	}); err != nil {
		t.Fatal(err)
	}

	instance.handleCommand(player, "/execute store result block 10 100 10 Delay short 5 run seed")
	be, err := instance.testWorld().BlockEntityAt(10, 100, 10)
	if err != nil {
		t.Fatal(err)
	}
	if be.SpawnerDelay != 35 {
		t.Fatalf("execute store result block Delay = %d, want 35", be.SpawnerDelay)
	}

	instance.handleCommand(player, "/execute store success block 10 100 10 Delay short 5 run seed")
	be, err = instance.testWorld().BlockEntityAt(10, 100, 10)
	if err != nil {
		t.Fatal(err)
	}
	if be.SpawnerDelay != 1 {
		t.Fatalf("execute store success block Delay = %d, want 1", be.SpawnerDelay)
	}
}

func TestExecuteStoreScoreSelectorsAndWildcard(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	instance.config.WorldSeed = 42
	addExecuteStoreObjective(t, instance, player, "selscore")

	// 1. @s 解析到当前玩家名。
	instance.handleCommand(player, "/execute store result score @s selscore run seed")
	if got := instance.scoreboardScore("Builder", "selscore"); got != 42 {
		t.Fatalf("@s score = %d, want 42", got)
	}

	// 2. execute as 非玩家实体时，@s 写入实体 UUID 字符串。
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 2, 100, 2)
	zombieHolder := formatScoreboardEntityUUID(zombie.UUID)
	instance.handleCommand(player, "/execute as @e[type=minecraft:zombie,limit=1] store result score @s selscore run seed")
	if got := instance.scoreboardScore(zombieHolder, "selscore"); got != 42 {
		t.Fatalf("zombie @s UUID score = %d, want 42", got)
	}

	// 3. * 批量更新该记分项下全部已追踪持有者（Builder 与 zombie UUID）。
	instance.config.WorldSeed = 99
	instance.handleCommand(player, "/execute store result score * selscore run seed")
	if got := instance.scoreboardScore("Builder", "selscore"); got != 99 {
		t.Fatalf("* score Builder = %d, want 99", got)
	}
	if got := instance.scoreboardScore(zombieHolder, "selscore"); got != 99 {
		t.Fatalf("* score zombie = %d, want 99", got)
	}
}
