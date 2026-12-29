//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

func TestDataGetEntityAndBlock(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{7}
	player.markJoined()
	instance.players[player.uuid] = player
	player.setPlayerPosition(2.5, 100, 2.5, 0, 0)
	player.health = 20

	instance.handleCommand(player, "/data get entity @s Health")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Health = 20") {
		t.Fatalf("entity data output = %q", output)
	}

	buffer.Reset()
	stone := registry.BlockStateIDs["minecraft:stone"]
	_ = stone
	itemID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID: 1, Items: []world.ContainerItem{{ItemID: itemID, Count: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, "/data get block 0 100 0 Items[0]")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "count:2") {
		t.Fatalf("block data output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/data get block 0 100 0 Items[0].id")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, `Items[0].id = "minecraft:stone"`) {
		t.Fatalf("nested block data output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/data get block 0 100 0")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Block at (0, 100, 0)") {
		t.Fatalf("full block data output = %q", output)
	}
}

func TestCommandEntityDataReadsCurrentMobState(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	x, y, z := instance.spawnPositionFor(world.DimensionOverworld)
	mob := instance.addMob(world.DimensionOverworld, mobZombie, x+1, y, z+1)
	instance.entityMu.Lock()
	mob.Health = 17
	mob.CustomName = "snapshot-name"
	instance.entityMu.Unlock()

	entities, err := instance.resolveCommandEntities(player, "@e[type=minecraft:zombie,limit=1]")
	if err != nil || len(entities) != 1 {
		t.Fatalf("resolve command entity = %v, %v", entities, err)
	}

	instance.entityMu.Lock()
	mob.Health = 3
	mob.CustomName = "live-name"
	instance.entityMu.Unlock()
	data := commandEntityData(entities[0])
	if value, ok := data.get("Health"); !ok || value != "3" {
		t.Fatalf("entity Health = %q (present=%v), want 3", value, ok)
	}
	if value, ok := data.get("CustomName"); !ok || !strings.Contains(value, "live-name") {
		t.Fatalf("entity CustomName = %q (present=%v), want live-name", value, ok)
	}
}

func TestTargetSelectorTeamFilter(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	player.uuid = [16]byte{0x31}
	player.markJoined()
	instance.players[player.uuid] = player
	player.setPlayerPosition(10.5, 64, -3.5, 0, 0)
	instance.scoreboardMu.Lock()
	team := newScoreboardTeam("red")
	team.members[player.name] = struct{}{}
	instance.teams = map[string]*scoreboardTeam{"red": team}
	instance.scoreboardMu.Unlock()

	players, err := instance.resolveCommandTargets(player, "@a[team=red]")
	if err != nil || len(players) != 1 || players[0] != player {
		t.Fatalf("team player selector = %v, %v", players, err)
	}
	entities, err := instance.resolveCommandEntities(player, "@e[team=red]")
	if err != nil || len(entities) != 1 || entities[0].player != player {
		t.Fatalf("team entity selector = %v, %v", entities, err)
	}
	if _, err := instance.resolveCommandTargets(player, "@a[team=!red]"); err == nil {
		t.Fatal("negated team selector matched a red player")
	}
	instance.scoreboardMu.Lock()
	instance.scores = map[string]map[string]int32{"points": {player.name: 7}}
	instance.scoreboardMu.Unlock()
	players, err = instance.resolveCommandTargets(player, "@a[scores={points=1..10}]")
	if err != nil || len(players) != 1 {
		t.Fatalf("score selector = %v, %v", players, err)
	}
	if entities, err := instance.resolveCommandEntities(player, "@e[scores={points=7}]"); err != nil ||
		len(entities) != 1 || entities[0].player != player {
		t.Fatalf("score entity selector = %v, %v", entities, err)
	}
	if _, err := instance.resolveCommandEntities(player, "@e[scores={points=8}]"); err == nil {
		t.Fatal("score selector matched the wrong value")
	}
	if players, err := instance.resolveCommandTargets(player, "@a[x=10.5,y=64,z=-3.5]"); err != nil ||
		len(players) != 1 {
		t.Fatalf("spatial target selector = %v, %v", players, err)
	}
	if players, err := instance.resolveCommandTargets(player, "@a[x=~,y=~,z=~]"); err != nil ||
		len(players) != 1 {
		t.Fatalf("relative target selector = %v, %v", players, err)
	}
	if players, err := instance.resolveCommandEntities(player, "@e[dx=1,dy=1,dz=1]"); err != nil ||
		len(players) != 1 {
		t.Fatalf("relative spatial entity selector = %v, %v", players, err)
	}
	if _, err := instance.resolveCommandTargets(player, "@a[x=20,y=64,z=-3.5]"); err == nil {
		t.Fatal("spatial selector matched an entity outside its box")
	}
}

func TestTargetSelectorNameMatchesCustomName(t *testing.T) {
	instance, player, _ := newExecuteTestServer(t)
	player.uuid = [16]byte{0x41}
	player.markJoined()
	instance.players[player.uuid] = player
	player.setPlayerPosition(0.5, 64, 0.5, 0, 0)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 2.5, 64, 0.5)
	if zombie == nil {
		t.Fatal("spawn zombie failed")
	}
	instance.entityMu.Lock()
	zombie.CustomName = "NamedZombie"
	instance.entityMu.Unlock()

	entities, err := instance.resolveCommandEntities(player, "@e[name=NamedZombie]")
	if err != nil || len(entities) != 1 || entities[0].id != zombie.ID {
		t.Fatalf("custom name selector = %v, %v", entities, err)
	}
	if _, err := instance.resolveCommandEntities(player, "@e[name=zombie]"); err == nil {
		t.Fatal("name selector matched a mob type name")
	}
	if entities, err := instance.resolveCommandEntities(player, `@e[nbt={CustomName:"NamedZombie"}]`); err != nil ||
		len(entities) != 1 || entities[0].id != zombie.ID {
		t.Fatalf("nbt selector = %v, %v", entities, err)
	}
	if _, err := instance.resolveCommandEntities(player, `@e[nbt={CustomName:"Other"}]`); err == nil {
		t.Fatal("nbt selector matched the wrong custom name")
	}
	if players, err := instance.resolveCommandTargets(player, "@a[name=Builder]"); err != nil ||
		len(players) != 1 || players[0] != player {
		t.Fatalf("player name selector = %v, %v", players, err)
	}
}

func TestLocateBiome(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, "/locate biome minecraft:plains")
	output := sessionOutputText(t, buffer.Bytes())
	if !strings.Contains(output, "最近的 minecraft:plains") {
		t.Fatalf("locate output = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/locate structure village")
	if out := sessionOutputText(t, buffer.Bytes()); strings.Contains(out, "暂不支持") {
		t.Fatalf("locate structure still unsupported: %q", out)
	}
}

func TestTagCommandAndSelector(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{8}
	player.markJoined()
	instance.players[player.uuid] = player
	instance.handleCommand(player, "/tag @s add friendly")
	buffer.Reset()
	instance.handleCommand(player, "/tag @s list")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "friendly") {
		t.Fatalf("tag list = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/data get entity @s Tags")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "friendly") {
		t.Fatalf("data tags = %q", output)
	}
	entities, err := instance.resolveCommandEntities(player, "@e[tag=friendly]")
	if err != nil || len(entities) != 1 || entities[0].player != player {
		t.Fatalf("tag selector = %v, %v", entities, err)
	}
	players, err := instance.resolveCommandTargets(player, "@a[tag=friendly]")
	if err != nil || len(players) != 1 || players[0] != player {
		t.Fatalf("player tag selector = %v, %v", players, err)
	}
	if _, err := instance.resolveCommandTargets(player, "@a[tag=!friendly]"); err == nil {
		t.Fatal("negated player tag selector matched a tagged player")
	}
	instance.handleCommand(player, "/tag @s remove friendly")
}

func TestScoreboardCommands(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{10}
	player.markJoined()
	instance.players[player.uuid] = player

	instance.handleCommand(player, "/scoreboard objectives add points dummy")
	buffer.Reset()
	instance.handleCommand(player, "/scoreboard players set @s points 7")
	buffer.Reset()
	instance.handleCommand(player, "/scoreboard players add @s points 5")
	buffer.Reset()
	instance.handleCommand(player, "/scoreboard players get @s points")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "分数为 12") {
		t.Fatalf("scoreboard get = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/scoreboard objectives list")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "points") {
		t.Fatalf("scoreboard list = %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, "/scoreboard players reset @s points")
	instance.handleCommand(player, "/scoreboard players get @s points")
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "分数为 0") {
		t.Fatalf("scoreboard reset = %q", output)
	}
}

// TestDataMutationTagsAndHealth 验证 /data merge、modify、remove 的实体
// Tags/Health 基础路径。
func TestDataMutationTagsAndHealth(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{77}
	player.markJoined()
	instance.players[player.uuid] = player
	player.health = 20

	instance.handleCommand(player, `/data merge entity @s {Tags:["alpha","beta"]}`)
	entities, err := instance.resolveCommandEntities(player, "@e[tag=alpha]")
	if err != nil || len(entities) != 1 {
		t.Fatalf("merged tags = %v, %v", entities, err)
	}
	instance.handleCommand(player, `/data modify entity @s Tags append "gamma"`)
	entities, err = instance.resolveCommandEntities(player, "@e[tag=gamma]")
	if err != nil || len(entities) != 1 {
		t.Fatalf("appended tag = %v, %v", entities, err)
	}
	instance.handleCommand(player, `/data remove entity @s Tags`)
	if entities, err := instance.resolveCommandEntities(player, "@e[tag=alpha]"); err == nil && len(entities) > 0 {
		t.Fatal("tags were not removed")
	}
	instance.handleCommand(player, `/data merge entity @s {Health:10}`)
	if health, _, _ := player.healthStatus(); health != 10 {
		t.Fatalf("health after merge = %v, want 10", health)
	}
	buffer.Reset()
}

// TestDataModifyTagsPrependInsertAndFrom 验证 /data modify 的 prepend、insert
// 下标与 from 形式，并确认保持列表顺序。
func TestDataModifyTagsPrependInsertAndFrom(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{78}
	player.markJoined()
	instance.players[player.uuid] = player
	w := instance.testWorld()
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID: 1, LootTable: "minecraft:chests/simple_dungeon",
	}); err != nil {
		t.Fatal(err)
	}

	instance.handleCommand(player, `/data merge entity @s {Tags:["alpha","gamma"]}`)
	instance.handleCommand(player, `/data modify entity @s Tags prepend "beta"`)
	instance.tagMu.Lock()
	got := append([]string(nil), instance.entityTags[player.uuid]...)
	instance.tagMu.Unlock()
	if strings.Join(got, ",") != "beta,alpha,gamma" {
		t.Fatalf("Tags after prepend = %v, want beta,alpha,gamma", got)
	}

	instance.handleCommand(player, `/data modify entity @s Tags insert 1 "delta"`)
	instance.tagMu.Lock()
	got = append([]string(nil), instance.entityTags[player.uuid]...)
	instance.tagMu.Unlock()
	if strings.Join(got, ",") != "beta,delta,alpha,gamma" {
		t.Fatalf("Tags after insert = %v, want beta,delta,alpha,gamma", got)
	}

	instance.handleCommand(player, `/data modify entity @s Tags insert 0 from block 0 100 0 LootTable`)
	instance.tagMu.Lock()
	got = append([]string(nil), instance.entityTags[player.uuid]...)
	instance.tagMu.Unlock()
	if strings.Join(got, ",") != "minecraft:chests/simple_dungeon,beta,delta,alpha,gamma" {
		t.Fatalf("Tags after insert from = %v", got)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Tags insert 99 "oops"`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "超出范围") {
		t.Fatalf("out-of-range insert should be rejected: %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Tags insert -1 "oops"`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "下标无效") {
		t.Fatalf("negative insert should be rejected: %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Inventory prepend {Slot:0b,id:"minecraft:stone",count:1}`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已修改") {
		t.Fatalf("Inventory prepend should succeed: %q", output)
	}
	if got := player.inventory.Get(0); got.Count != 1 {
		t.Fatalf("Inventory prepend result = %+v, want stone x1 at slot 0", got)
	}
}

// TestScoreboardSetDisplay 验证 sidebar 显示槽命令与持久化字段。
func TestScoreboardSetDisplay(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, "/scoreboard objectives add points dummy Points")
	instance.handleCommand(player, "/scoreboard objectives setdisplay sidebar points")
	instance.scoreboardMu.Lock()
	got := instance.scoreboardDisplay["sidebar"]
	instance.scoreboardMu.Unlock()
	if got != "points" {
		t.Fatalf("sidebar objective = %q, want points", got)
	}
	instance.handleCommand(player, "/scoreboard objectives setdisplay sidebar")
	instance.scoreboardMu.Lock()
	_, exists := instance.scoreboardDisplay["sidebar"]
	instance.scoreboardMu.Unlock()
	if exists {
		t.Fatal("sidebar display was not cleared")
	}
	buffer.Reset()
}

// TestDataBlockMutation 验证 /data merge|modify|remove block 的 Items 与
// LootTable 路径；方块实体读写走真实世界存储。
func TestDataBlockMutation(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	diamond, err := registry.ItemID("minecraft:diamond")
	if err != nil {
		t.Fatal(err)
	}
	apple, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID: 1, Items: []world.ContainerItem{{ItemID: stone, Count: 2}},
	}); err != nil {
		t.Fatal(err)
	}

	instance.handleCommand(player, `/data merge block 0 100 0 {Items:[{Slot:0b,id:"minecraft:diamond",count:3}]}`)
	entity, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 1 || entity.Items[0].ItemID != diamond || entity.Items[0].Count != 3 {
		t.Fatalf("items after merge = %+v", entity.Items)
	}

	instance.handleCommand(player, `/data modify block 0 100 0 Items append {Slot:1b,id:"minecraft:apple",count:1}`)
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 2 || entity.Items[1].ItemID != apple || entity.Items[1].Count != 1 {
		t.Fatalf("items after append = %+v", entity.Items)
	}

	instance.handleCommand(player, `/data modify block 0 100 0 LootTable set "minecraft:chests/simple_dungeon"`)
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if entity.LootTable != "minecraft:chests/simple_dungeon" {
		t.Fatalf("loot table = %q", entity.LootTable)
	}

	instance.handleCommand(player, `/data remove block 0 100 0 Items`)
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 0 {
		t.Fatalf("items after remove = %+v", entity.Items)
	}
	buffer.Reset()
}

// TestScoreboardObjectiveModifyAndTeamSlot 验证 objectives modify 与
// sidebar.team.<color> 的显示槽映射。
func TestScoreboardObjectiveModifyAndTeamSlot(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	instance.handleCommand(player, "/scoreboard objectives add points dummy")
	instance.handleCommand(player, `/scoreboard objectives modify points displayname "My Points"`)
	instance.handleCommand(player, "/scoreboard objectives modify points rendertype hearts")
	instance.scoreboardMu.Lock()
	objective := instance.objectives["points"]
	if objective == nil || objective.display != "My Points" || objective.renderType != 1 {
		instance.scoreboardMu.Unlock()
		t.Fatalf("objective = %+v", objective)
	}
	instance.scoreboardMu.Unlock()

	if slot, ok := scoreboardSlotID("sidebar.team.red"); !ok || slot != protocol.ScoreboardSlotTeamRed {
		t.Fatalf("team red slot = %d, ok=%v", slot, ok)
	}
	if key := scoreboardDisplaySlotKey(protocol.ScoreboardSlotTeamRed); key != "sidebar.team.red" {
		t.Fatalf("team red key = %q", key)
	}
	instance.handleCommand(player, "/scoreboard objectives setdisplay sidebar.team.red points")
	instance.scoreboardMu.Lock()
	display := instance.scoreboardDisplay["sidebar.team.red"]
	instance.scoreboardMu.Unlock()
	if display != "points" {
		t.Fatalf("team sidebar objective = %q, want points", display)
	}
	buffer.Reset()
}

// TestDataEntityPosAndRotation 验证通过 /data 修改实体 Pos/Rotation。
func TestDataEntityPosAndRotation(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 8.5, 100, 9.5)
	if zombie == nil {
		t.Fatal("addMob returned nil")
	}
	instance.handleCommand(player, `/data modify entity @e[type=zombie,limit=1] Pos set [3.5,101.0,-2.5]`)
	instance.entityMu.Lock()
	x, y, z := zombie.X, zombie.Y, zombie.Z
	instance.entityMu.Unlock()
	if x != 3.5 || y != 101 || z != -2.5 {
		t.Fatalf("position after Pos = (%v,%v,%v)", x, y, z)
	}
	instance.handleCommand(player, `/data modify entity @e[type=zombie,limit=1] Rotation set [90,15]`)
	instance.entityMu.Lock()
	yaw, pitch := zombie.Yaw, zombie.Pitch
	instance.entityMu.Unlock()
	if yaw != 90 || pitch != 15 {
		t.Fatalf("rotation after Rotation = (%v,%v)", yaw, pitch)
	}
	buffer.Reset()
}

// TestDataNestedBlockItemsMutation 验证 /data modify|merge|remove block 的
// Items[下标].字段 路径、列表下标删除与越界错误。
func TestDataNestedBlockItemsMutation(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	diamond, err := registry.ItemID("minecraft:diamond")
	if err != nil {
		t.Fatal(err)
	}
	apple, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID: 1,
		Items: []world.ContainerItem{
			{ItemID: stone, Count: 2},
			{ItemID: diamond, Count: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}

	instance.handleCommand(player, `/data modify block 0 100 0 Items[0].Count set 5`)
	entity, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 2 || entity.Items[0].Count != 5 || entity.Items[0].ItemID != stone {
		t.Fatalf("Items[0].Count = %+v", entity.Items)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get block 0 100 0 Items[0].Count`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Count = 5") {
		t.Fatalf("nested Items[0].Count get = %q", output)
	}

	instance.handleCommand(player, `/data modify block 0 100 0 Items[1].id set "minecraft:apple"`)
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if entity.Items[1].ItemID != apple || entity.Items[1].Count != 1 {
		t.Fatalf("Items[1].id = %+v, want apple ×1", entity.Items[1])
	}

	instance.handleCommand(player, `/data merge block 0 100 0 {Items[0].count:7}`)
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if entity.Items[0].Count != 7 {
		t.Fatalf("merged Items[0].count = %d, want 7", entity.Items[0].Count)
	}

	instance.handleCommand(player, `/data remove block 0 100 0 Items[0]`)
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) != 1 || entity.Items[0].ItemID != apple {
		t.Fatalf("items after nested remove = %+v", entity.Items)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify block 0 100 0 Items[5].Count set 1`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "超出范围") {
		t.Fatalf("out-of-range Items index should be rejected: %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify block 0 100 0 foo.bar set 1`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已修改方块实体数据") {
		t.Fatalf("custom block entity nested path should succeed: %q", output)
	}
}

// TestDataNestedEntityInventoryMutation 验证 /data 的 Inventory[下标].字段
// 路径、列表删除、merge 与越界错误。
func TestDataNestedEntityInventoryMutation(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{0x71}
	player.markJoined()
	instance.players[player.uuid] = player
	player.setPlayerPosition(0.5, 100, 0.5, 0, 0)
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	diamond, err := registry.ItemID("minecraft:diamond")
	if err != nil {
		t.Fatal(err)
	}
	apple, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, item.Stack{ItemID: stone, Count: 2})
	player.inventory.Set(5, item.Stack{ItemID: diamond, Count: 1})

	buffer.Reset()
	instance.handleCommand(player, `/data get entity @s Inventory[0]`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Slot:0b") {
		t.Fatalf("Inventory[0] output = %q", output)
	}
	instance.handleCommand(player, `/data modify entity @s Inventory[0].Count set 5`)
	if got := player.inventory.Get(0); got.Count != 5 || got.ItemID != stone {
		t.Fatalf("Inventory[0].Count = %+v, want stone ×5", got)
	}
	instance.handleCommand(player, `/data modify entity @s Inventory[0].id set "minecraft:apple"`)
	if got := player.inventory.Get(0); got.ItemID != apple || got.Count != 5 {
		t.Fatalf("Inventory[0].id = %+v, want apple ×5", got)
	}

	instance.handleCommand(player, `/data merge entity @s {Inventory:[{Slot:7b,id:"minecraft:stone",count:4}]}`)
	if got := player.inventory.Get(7); got.ItemID != stone || got.Count != 4 {
		t.Fatalf("merged Inventory slot 7 = %+v, want stone ×4", got)
	}

	instance.handleCommand(player, `/data remove entity @s Inventory[0]`)
	if got := player.inventory.Get(0); !got.IsEmpty() {
		t.Fatalf("Inventory[0] after remove = %+v, want empty", got)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @s Inventory[0]`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "Slot:5b") {
		t.Fatalf("Inventory list did not shift after remove: %q", output)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Inventory[9].Count set 1`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "超出范围") {
		t.Fatalf("out-of-range Inventory index should be rejected: %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s foo.bar set 1`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "已修改") {
		t.Fatalf("custom entity nested path should succeed: %q", output)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @s foo.bar`)
	if output := sessionOutputText(t, buffer.Bytes()); !strings.Contains(output, "1") {
		t.Fatalf("custom entity nested path get = %q", output)
	}

	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 4.5, 100, 0.5)
	if zombie == nil {
		t.Fatal("spawn zombie failed")
	}
	instance.handleCommand(player, `/data modify entity @e[type=zombie,limit=1] Pos[0] set 5.5`)
	instance.entityMu.Lock()
	zombieX := zombie.X
	instance.entityMu.Unlock()
	if zombieX != 5.5 {
		t.Fatalf("Pos[0] = %v, want 5.5", zombieX)
	}
	instance.handleCommand(player, `/data remove entity @s Inventory`)
	if got := player.inventory.Get(5); !got.IsEmpty() {
		t.Fatalf("Inventory after remove = %+v, want empty", got)
	}
}

// TestDataMutateUnrecognizedNBTAndSelectorOptions 验证 commands_data_mutate 扩展 NBT 字段
// 宽容存储/移除，以及目标选择器 x_rotation/y_rotation/advancements/sort=arbitrary 支持。
func TestDataMutateUnrecognizedNBTAndSelectorOptions(t *testing.T) {
	low, high, err := parseSelectorFloatRange("-45..45")
	if err != nil || low != -45 || high != 45 {
		t.Fatalf("parseSelectorFloatRange = (%v, %v, %v)", low, high, err)
	}
	if !matchSelectorAngle(30, low, high) || matchSelectorAngle(60, low, high) {
		t.Fatal("matchSelectorAngle 区间匹配失败")
	}
	advs, err := parseSelectorAdvancements("{story/mine_stone=true,adventure/root=false}")
	if err != nil || !advs["minecraft:story/mine_stone"] || advs["minecraft:adventure/root"] {
		t.Fatalf("parseSelectorAdvancements = (%v, %v)", advs, err)
	}

	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	stack := item.Stack{ItemID: stoneID, Count: 1}
	setStackExtraNBTField(&stack, "custom_tag", "42")
	if len(stack.Components) == 0 {
		t.Fatalf("扩展物品字段未写入 custom_data 组件: %+v", stack.Components)
	}
}
