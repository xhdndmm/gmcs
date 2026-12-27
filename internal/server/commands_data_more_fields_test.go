//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/world"
)

// TestDataMoreEntityFieldsAndNestedLists 验证 /data 对更多原版实体字段
// （生物 Motion/Rotation/Air，玩家 Air/Fire/PortalCooldown/TicksFrozen/XpTotal）
// 的读写，以及列表下标嵌套路径修改。
func TestDataMoreEntityFieldsAndNestedLists(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 4.5, 100, 4.5)
	if zombie == nil {
		t.Fatal("spawn zombie failed")
	}
	selector := `@e[type=minecraft:zombie,limit=1]`
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity `+selector+` Motion set [0.5d,0.25d,-0.125d]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("mob Motion set failed: %q", out)
	}
	instance.entityMu.Lock()
	mx, my, mz := zombie.MotionX, zombie.MotionY, zombie.MotionZ
	instance.entityMu.Unlock()
	if mx != 0.5 || my != 0.25 || mz != -0.125 {
		t.Fatalf("mob Motion = (%v,%v,%v)", mx, my, mz)
	}
	// Motion 列表下标嵌套修改。
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity `+selector+` Motion[1] set 1.5d`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("mob Motion[1] set failed: %q", out)
	}
	instance.entityMu.Lock()
	my = zombie.MotionY
	instance.entityMu.Unlock()
	if my != 1.5 {
		t.Fatalf("mob Motion[1] = %v, want 1.5", my)
	}
	instance.handleCommand(player, `/data modify entity `+selector+` Rotation set [90f,15f]`)
	instance.entityMu.Lock()
	yaw, pitch := zombie.Yaw, zombie.Pitch
	instance.entityMu.Unlock()
	if yaw != 90 || pitch != 15 {
		t.Fatalf("mob Rotation = (%v,%v)", yaw, pitch)
	}
	instance.handleCommand(player, `/data modify entity `+selector+` Air set 200`)
	instance.entityMu.Lock()
	air := zombie.AirTicks
	instance.entityMu.Unlock()
	if air != 200 {
		t.Fatalf("mob Air = %d, want 200", air)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity `+selector+` Motion`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "1.5") {
		t.Fatalf("mob Motion get = %q", out)
	}

	// 玩家字段：Air/Fire/PortalCooldown/TicksFrozen。
	instance.handleCommand(player, `/data modify entity @s Air set 77`)
	instance.handleCommand(player, `/data modify entity @s Fire set 40`)
	instance.handleCommand(player, `/data modify entity @s PortalCooldown set 12`)
	instance.handleCommand(player, `/data modify entity @s TicksFrozen set 33`)
	if got := player.air.Load(); got != 77 {
		t.Fatalf("player Air = %d, want 77", got)
	}
	if got := player.fireTicks.Load(); got != 40 {
		t.Fatalf("player Fire = %d, want 40", got)
	}
	if got := player.portalCooldown.Load(); got != 12 {
		t.Fatalf("player PortalCooldown = %d, want 12", got)
	}
	if got := player.ticksFrozen.Load(); got != 33 {
		t.Fatalf("player TicksFrozen = %d, want 33", got)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @s Air`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "Air = 77s") {
		t.Fatalf("player Air get = %q", out)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Air set 99999`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "无效") {
		t.Fatalf("out-of-range player Air should fail: %q", out)
	}
	// 任意自定义嵌套路径可读写并随 command_state.json 持久化。
	instance.handleCommand(player, `/data modify entity @s CustomNested.inner.value set "saved"`)
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @s CustomNested.inner.value`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "saved") {
		t.Fatalf("custom nested get = %q", out)
	}
	if err := instance.saveCommandState(); err != nil {
		t.Fatal(err)
	}
	loaded := &Server{config: instance.config}
	if err := loaded.loadCommandState(); err != nil {
		t.Fatal(err)
	}
	custom, ok := loaded.getCustomEntityField(player.uuid, "CustomNested")
	if !ok || !strings.Contains(custom, "saved") {
		t.Fatalf("custom entity data not persisted: %q ok=%v", custom, ok)
	}
}

func TestDataBlockSpawnerAndEndGatewayFields(t *testing.T) {
	instance, player, buffer := f41CmdJoinedServer(t)
	w := instance.testWorld()
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID:          1,
		SpawnerEntity:   "minecraft:zombie",
		SpawnerDelay:    20,
		SpawnerMinDelay: 200,
		SpawnerMaxDelay: 800,
	}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, `/data merge block 0 100 0 {Delay:45,MinSpawnDelay:100,MaxSpawnDelay:400,SpawnData:{entity:{id:"skeleton"}}}`)
	ent, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if ent.SpawnerDelay != 45 || ent.SpawnerMinDelay != 100 || ent.SpawnerMaxDelay != 400 || ent.SpawnerEntity != "minecraft:skeleton" {
		t.Fatalf("spawner after merge = %+v", ent)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get block 0 100 0 SpawnData.entity.id`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "minecraft:skeleton") {
		t.Fatalf("spawner get SpawnData.entity.id = %q", out)
	}
	instance.handleCommand(player, `/data modify block 0 100 0 SpawnData.entity.id set "minecraft:spider"`)
	ent, _ = w.BlockEntityAt(0, 100, 0)
	if ent.SpawnerEntity != "minecraft:spider" {
		t.Fatalf("spawner entity after modify = %q", ent.SpawnerEntity)
	}
	instance.handleCommand(player, `/data remove block 0 100 0 Delay`)
	ent, _ = w.BlockEntityAt(0, 100, 0)
	if ent.SpawnerDelay != 0 {
		t.Fatalf("spawner delay after remove = %d", ent.SpawnerDelay)
	}

	// EndGateway: ExactTeleport & exit_portal ([I;x,y,z] + legacy {X,Y,Z}).
	if err := w.SetBlockEntity(1, 100, 0, world.BlockEntity{
		TypeID:       1,
		GatewayExact: false,
		GatewayExit:  [3]int{10, 64, -20},
	}); err != nil {
		t.Fatal(err)
	}
	instance.handleCommand(player, `/data merge block 1 100 0 {ExactTeleport:1b,exit_portal:[I;100,75,-200]}`)
	gw, err := w.BlockEntityAt(1, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if !gw.GatewayExact || gw.GatewayExit != ([3]int{100, 75, -200}) {
		t.Fatalf("gateway after merge = %+v", gw)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get block 1 100 0 exit_portal`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "[I;100,75,-200]") {
		t.Fatalf("gateway get exit_portal = %q", out)
	}
	instance.handleCommand(player, `/data modify block 1 100 0 exit_portal set {X:5,Y:80,Z:9}`)
	gw, _ = w.BlockEntityAt(1, 100, 0)
	if gw.GatewayExit != ([3]int{5, 80, 9}) {
		t.Fatalf("gateway exit after legacy compound modify = %v", gw.GatewayExit)
	}
	instance.handleCommand(player, `/data remove block 1 100 0 ExactTeleport`)
	gw, _ = w.BlockEntityAt(1, 100, 0)
	if gw.GatewayExact {
		t.Fatalf("gateway ExactTeleport should be false after remove")
	}
}
