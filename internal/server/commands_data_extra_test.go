//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"strings"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// TestDataExtraEntityFields 验证 /data modify entity 可写入更多原版实体
// NBT 字段（Fire/PortalCooldown/TicksFrozen 与掉落物 Motion/Age/
// PickupDelay/Item），并通过 /data get 读回。
func TestDataExtraEntityFields(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	zombie := instance.addMob(world.DimensionOverworld, mobZombie, 4.5, 100, 4.5)
	if zombie == nil {
		t.Fatal("spawn zombie failed")
	}
	selector := `@e[type=minecraft:zombie,limit=1]`

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity `+selector+` Fire set 120`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Fire set failed: %q", out)
	}
	instance.entityMu.Lock()
	fire := zombie.FireTicks
	instance.entityMu.Unlock()
	if fire != 120 {
		t.Fatalf("Fire = %d, want 120", fire)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity `+selector+` Fire`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "Fire = 120s") {
		t.Fatalf("Fire get = %q", out)
	}

	instance.handleCommand(player, `/data modify entity `+selector+` PortalCooldown set 35`)
	instance.handleCommand(player, `/data modify entity `+selector+` TicksFrozen set 80`)
	instance.entityMu.Lock()
	portal, frozen := zombie.PortalCooldown, zombie.TicksFrozen
	instance.entityMu.Unlock()
	if portal != 35 || frozen != 80 {
		t.Fatalf("PortalCooldown/TicksFrozen = %d/%d, want 35/80", portal, frozen)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity `+selector+` TicksFrozen set 9999`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "无效") {
		t.Fatalf("out-of-range TicksFrozen should be rejected: %q", out)
	}

	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	apple, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatal(err)
	}
	drop := instance.spawnItem(world.DimensionOverworld,
		item.Stack{ItemID: stone, Count: 1}, 8.5, 100, 8.5, 0, 0, 0, 0)
	if drop == nil {
		t.Fatal("spawn item failed")
	}
	itemSelector := `@e[type=minecraft:item,limit=1]`
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity `+itemSelector+` Motion set [0.5d,0.25d,-0.125d]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Motion set failed: %q", out)
	}
	instance.handleCommand(player, `/data modify entity `+itemSelector+` Age set 42`)
	instance.handleCommand(player, `/data modify entity `+itemSelector+` PickupDelay set 7`)
	instance.handleCommand(player, `/data modify entity `+itemSelector+` Item set {id:"minecraft:apple",count:3b}`)
	instance.entityMu.Lock()
	vx, vy, vz := drop.VelX, drop.VelY, drop.VelZ
	age, pickup := drop.AgeTicks, drop.PickupDelayTicks
	stack := drop.Stack
	instance.entityMu.Unlock()
	if vx != 0.5 || vy != 0.25 || vz != -0.125 {
		t.Fatalf("Motion = (%v,%v,%v), want (0.5,0.25,-0.125)", vx, vy, vz)
	}
	if age != 42 || pickup != 7 {
		t.Fatalf("Age/PickupDelay = %d/%d, want 42/7", age, pickup)
	}
	if stack.ItemID != apple || stack.Count != 3 {
		t.Fatalf("Item = %+v, want apple x3", stack)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity `+itemSelector+` Item`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "minecraft:apple") || !strings.Contains(out, "count:3") {
		t.Fatalf("Item get = %q", out)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity `+itemSelector+` Motion`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "0.5") {
		t.Fatalf("Motion get = %q", out)
	}
}
