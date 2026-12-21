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

// TestDataBlockItemsPrependInsert 验证 /data modify block ... Items 按原版
// ContainerHelper.loadAllItems 语义应用 NBT 列表：Slot 决定最终槽位，列表
// 靠后的重复槽位覆盖靠前条目，prepend/insert 不移动其它条目 Slot。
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
		TypeID: 1, // chest，容量 27
		Items: []world.ContainerItem{
			{ItemID: stone, Count: 2},
			{},
			{},
			{ItemID: diamond, Count: 1},
		},
	}); err != nil {
		t.Fatal(err)
	}
	get := func() world.BlockEntity {
		t.Helper()
		entity, err := w.BlockEntityAt(0, 100, 0)
		if err != nil {
			t.Fatal(err)
		}
		return entity
	}

	// 在列表下标 1 插入 Slot1：列表顺序 [stone@0, apple@1, diamond@3]。
	buffer.Reset()
	instance.handleCommand(player, `/data modify block 0 100 0 Items insert 1 {Slot:1b,id:"minecraft:apple",count:1}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Items insert failed: %q", out)
	}
	entity := get()
	if len(entity.Items) < 4 || entity.Items[0].ItemID != stone || entity.Items[1].ItemID != apple ||
		entity.Items[3].ItemID != diamond {
		t.Fatalf("insert result = %+v, want stone@0 apple@1 diamond@3", entity.Items)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get block 0 100 0 Items[1]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "minecraft:apple") {
		t.Fatalf("Items[1] = %q, want apple", out)
	}

	// prepend Slot2：列表 [emerald@2, stone@0, apple@1, diamond@3] 按顺序
	// 加载后槽位 2 为 emerald，其余槽位不变。
	instance.handleCommand(player, `/data modify block 0 100 0 Items prepend {Slot:2b,id:"minecraft:emerald",count:3}`)
	entity = get()
	if entity.Items[0].ItemID != stone || entity.Items[1].ItemID != apple ||
		entity.Items[2].ItemID != emerald || entity.Items[2].Count != 3 ||
		entity.Items[3].ItemID != diamond {
		t.Fatalf("prepend result = %+v", entity.Items)
	}

	// prepend 同槽位 Slot0：新 apple 在列表前，后面的 stone@0 覆盖它。
	instance.handleCommand(player, `/data modify block 0 100 0 Items prepend {Slot:0b,id:"minecraft:apple",count:1}`)
	entity = get()
	if entity.Items[0].ItemID != stone || entity.Items[0].Count != 2 {
		t.Fatalf("prepend duplicate slot result = %+v, want existing stone@0 stay", entity.Items)
	}

	// append 同槽位 Slot3：新条目在列表末尾，覆盖 diamond@3。
	instance.handleCommand(player, `/data modify block 0 100 0 Items append {Slot:3b,id:"minecraft:emerald",count:2}`)
	entity = get()
	if entity.Items[3].ItemID != emerald || entity.Items[3].Count != 2 {
		t.Fatalf("append duplicate slot result = %+v, want emerald@3", entity.Items)
	}

	// 超出容器容量（27）的 Slot 被忽略，不影响已有内容。
	instance.handleCommand(player, `/data modify block 0 100 0 Items insert 0 {Slot:200b,id:"minecraft:stone",count:1}`)
	entity = get()
	if entity.Items[0].ItemID != stone || entity.Items[0].Count != 2 || len(entity.Items) != 4 {
		t.Fatalf("out-of-range Slot modified container: %+v", entity.Items)
	}

	buffer.Reset()
	instance.handleCommand(player, `/data modify block 0 100 0 Items insert 99 {id:"minecraft:stone",count:1}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "超出范围") {
		t.Fatalf("out-of-range insert index should fail: %q", out)
	}
}

// TestDataInventoryPrependInsert 验证玩家 Inventory 的 NBT 列表语义：
// Slot 决定槽位，缺失 Slot 按 0 处理，重复槽位由列表靠后条目覆盖，
// 超出 0..40 的 Slot 被忽略。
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

	// insert 1 Slot1 -> slot1 apple；其它槽位不动。
	buffer.Reset()
	instance.handleCommand(player, `/data modify entity @s Inventory insert 1 {Slot:1b,id:"minecraft:apple",count:1}`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "已修改") {
		t.Fatalf("Inventory insert failed: %q", out)
	}
	if got := player.inventory.Get(1); got.ItemID != apple || got.Count != 1 {
		t.Fatalf("Inventory[1] = %+v, want apple x1", got)
	}
	if got := player.inventory.Get(0); got.ItemID != stone || got.Count != 2 {
		t.Fatalf("Inventory[0] = %+v, want stone x2", got)
	}
	buffer.Reset()
	instance.handleCommand(player, `/data get entity @s Inventory[1]`)
	if out := sessionOutputText(t, buffer.Bytes()); !strings.Contains(out, "Slot:1b") || !strings.Contains(out, "minecraft:apple") {
		t.Fatalf("Inventory[1] get = %q", out)
	}

	// prepend Slot2 -> 槽位 2 放 emerald，列表按槽位排序为 0,1,2,5。
	instance.handleCommand(player, `/data modify entity @s Inventory prepend {Slot:2b,id:"minecraft:emerald",count:2}`)
	if got := player.inventory.Get(2); got.ItemID != emerald || got.Count != 2 {
		t.Fatalf("Inventory[2] = %+v, want emerald x2", got)
	}

	// prepend 不写 Slot（默认 0）：新条目排在列表最前，现有 stone@0 在后
	// 覆盖它，因此槽位 0 保持 stone。
	instance.handleCommand(player, `/data modify entity @s Inventory prepend {id:"minecraft:apple",count:1}`)
	if got := player.inventory.Get(0); got.ItemID != stone || got.Count != 2 {
		t.Fatalf("missing Slot default 0 result = %+v, want stone x2", got)
	}

	// insert 1 同 Slot1：列表 [stone0, apple@1, apple?..., ...] 中靠后的
	// 原 apple@1 覆盖新条目，槽位 1 仍为 apple；改用 Slot0 则新条目覆盖
	// stone（列表顺序 stone0, inserted apple0, apple1, emerald2, diamond5）。
	instance.handleCommand(player, `/data modify entity @s Inventory insert 1 {Slot:0b,id:"minecraft:apple",count:4}`)
	if got := player.inventory.Get(0); got.ItemID != apple || got.Count != 4 {
		t.Fatalf("insert duplicate Slot0 result = %+v, want apple x4", got)
	}
	if got := player.inventory.Get(1); got.ItemID != apple || got.Count != 1 {
		t.Fatalf("Inventory[1] changed unexpectedly: %+v", got)
	}

	// 超出 0..40 的 Slot 被忽略（不报错也不改变物品栏）。
	before := player.inventory.Get(5)
	instance.handleCommand(player, `/data modify entity @s Inventory append {Slot:99b,id:"minecraft:stone",count:7}`)
	if got := player.inventory.Get(5); got.ItemID != before.ItemID || got.Count != before.Count {
		t.Fatalf("out-of-range Slot modified inventory: %+v", got)
	}
}
