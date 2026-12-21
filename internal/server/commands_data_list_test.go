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

// TestDataBlockItemsPrependInsert 验证 /data modify block ... Items
// 的 prepend/insert 保持 /data get Items[下标] 的可见顺序。
func TestDataBlockItemsPrependInsert(t *testing.T) {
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
	emerald, err := registry.ItemID("minecraft:emerald")
	if err != nil {
		t.Fatal(err)
	}
	w := instance.testWorld()
	if err := w.SetBlockEntity(0, 100, 0, world.BlockEntity{
		TypeID: 1,
		Items: []world.ContainerItem{
			{ItemID: stone, Count: 2},
			{},
			{},
			{ItemID: diamond, Count: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify block 0 100 0 Items prepend {Slot:0b,id:"minecraft:apple",count:1}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Items prepend failed: %q", out)
	}
	entity, err := w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) < 2 || entity.Items[0].ItemID != apple || entity.Items[1].ItemID != stone ||
		entity.Items[3].ItemID != diamond {
		t.Fatalf("prepend result = %+v, want apple@0 stone@1 diamond@3", entity.Items)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get block 0 100 0 Items[0]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "minecraft:apple") {
		t.Fatalf("Items[0] = %q, want apple", out)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify block 0 100 0 Items insert 1 {id:"minecraft:emerald",count:2}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Items insert failed: %q", out)
	}
	entity, err = w.BlockEntityAt(0, 100, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(entity.Items) < 4 || entity.Items[0].ItemID != apple || entity.Items[1].ItemID != emerald ||
		entity.Items[2].ItemID != stone || entity.Items[3].ItemID != diamond {
		t.Fatalf("insert result = %+v, want apple,emerald,stone,diamond", entity.Items)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify block 0 100 0 Items insert 99 {id:"minecraft:stone",count:1}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "超出范围") {
		t.Fatalf("out-of-range insert should fail: %q", out)
	}
}

// TestDataInventoryPrependInsert 验证玩家 Inventory 的 prepend/insert
// 与容量不足时拒绝且不改变物品栏。
func TestDataInventoryPrependInsert(t *testing.T) {
	instance, player, buffer := newExecuteTestServer(t)
	player.uuid = [16]byte{0x72}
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
	emerald, err := registry.ItemID("minecraft:emerald")
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(0, item.Stack{ItemID: stone, Count: 2})
	player.inventory.Set(5, item.Stack{ItemID: diamond, Count: 1})

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Inventory prepend {Slot:0b,id:"minecraft:apple",count:1}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Inventory prepend failed: %q", out)
	}
	if got := player.inventory.Get(0); got.ItemID != apple || got.Count != 1 {
		t.Fatalf("Inventory[0] = %+v, want apple x1", got)
	}
	if got := player.inventory.Get(1); got.ItemID != stone || got.Count != 2 {
		t.Fatalf("Inventory[1] = %+v, want stone x2", got)
	}
	if got := player.inventory.Get(5); got.ItemID != diamond || got.Count != 1 {
		t.Fatalf("Inventory[5] = %+v, want diamond x1", got)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @s Inventory[1]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "Slot:1b") || !strings.Contains(out, "minecraft:stone") {
		t.Fatalf("Inventory[1] get = %q", out)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Inventory insert 1 {id:"minecraft:emerald",count:2}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Inventory insert failed: %q", out)
	}
	if got := player.inventory.Get(0); got.ItemID != apple {
		t.Fatalf("Inventory[0] after insert = %+v", got)
	}
	if got := player.inventory.Get(1); got.ItemID != emerald || got.Count != 2 {
		t.Fatalf("Inventory[1] after insert = %+v, want emerald x2", got)
	}
	if got := player.inventory.Get(2); got.ItemID != stone || got.Count != 2 {
		t.Fatalf("Inventory[2] after insert = %+v, want stone x2", got)
	}
	if got := player.inventory.Get(5); got.ItemID != diamond {
		t.Fatalf("Inventory[5] after insert = %+v, want diamond", got)
	}

	// 填满全部槽位后 prepend 必须报错且不改变任何槽位。
	for slot := 0; slot < item.InventorySlots; slot++ {
		player.inventory.Set(slot, item.Stack{ItemID: stone, Count: 1})
	}
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Inventory prepend {id:"minecraft:apple",count:1}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "容器槽位不足") {
		t.Fatalf("full inventory prepend should fail: %q", out)
	}
	if got := player.inventory.Get(0); got.ItemID != stone {
		t.Fatalf("full inventory was modified on failed insert: %+v", got)
	}
}
