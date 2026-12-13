//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
)

// 架子潜行交互测试：潜行右键一次只搬运 1 件，非潜行右键搬运整组。
// 放入与取出两个方向都覆盖（见 TestF21ShelfSneakMovesOneItem 与
// TestF21ShelfNormalMovesWholeStack）。

// f21ShelfSlotState 返回架子命中槽位的物品堆栈。
func f21ShelfSlotState(t *testing.T, instance *Server, x, y, z, slot int) item.Stack {
	t.Helper()
	slots := shelfSlotsForTest(t, instance, x, y, z)
	return slots[slot]
}

// f21ShelfHeldState 返回玩家当前手持物品堆栈。
func f21ShelfHeldState(player *session) item.Stack {
	return player.inventory.Get(player.selectedHotbarSlot())
}

// TestF21ShelfSneakMovesOneItem 验证潜行右键一次只放入/取出 1 件：
// 手持 16 个石头潜行放入后架子只有 1 个、手上剩 15 个；再次潜行取出后
// 架子清空、手上恢复到 16 个。
func TestF21ShelfSneakMovesOneItem(t *testing.T) {
	instance, player := newShelfTestSpec(t)
	x, y, z := 6, 100, 6
	placeShelfForTest(t, instance, player, x, y, z, "minecraft:oak_shelf")
	stoneID := shelfItemID(t, "minecraft:stone")
	heldSlot := player.selectedHotbarSlot()
	player.inventory.Set(heldSlot, item.Stack{ItemID: stoneID, Count: 16})
	player.sneaking = true

	useShelfSlot(instance, player, x, y, z, 1)

	slot := f21ShelfSlotState(t, instance, x, y, z, 1)
	if slot.ItemID != stoneID || slot.Count != 1 {
		t.Fatalf("潜行放入后槽位 1 = %+v, want 1 个石头", slot)
	}
	if held := f21ShelfHeldState(player); held.ItemID != stoneID || held.Count != 15 {
		t.Fatalf("潜行放入后手持 = %+v, want 15 个石头", held)
	}
	for _, other := range []int{0, 2} {
		if slot := f21ShelfSlotState(t, instance, x, y, z, other); !slot.IsEmpty() {
			t.Fatalf("未命中的槽位 %d = %+v, want 空", other, slot)
		}
	}

	useShelfSlot(instance, player, x, y, z, 1)

	if slot := f21ShelfSlotState(t, instance, x, y, z, 1); !slot.IsEmpty() {
		t.Fatalf("潜行取出后槽位 1 = %+v, want 空", slot)
	}
	if held := f21ShelfHeldState(player); held.ItemID != stoneID || held.Count != 16 {
		t.Fatalf("潜行取出后手持 = %+v, want 16 个石头", held)
	}
	if name, _ := registry.BlockNameByState(instance.testWorld().BlockAt(x, y, z)); name != "minecraft:oak_shelf" {
		t.Fatalf("交互后方块 = %s, want minecraft:oak_shelf", name)
	}
}

// TestF21ShelfNormalMovesWholeStack 验证非潜行右键仍搬运整组：
// 放入 16 个石头后架子槽位为 16、手持清空；再次右键取回整组。
func TestF21ShelfNormalMovesWholeStack(t *testing.T) {
	instance, player := newShelfTestSpec(t)
	x, y, z := 6, 100, 6
	placeShelfForTest(t, instance, player, x, y, z, "minecraft:spruce_shelf")
	stoneID := shelfItemID(t, "minecraft:stone")
	heldSlot := player.selectedHotbarSlot()
	player.inventory.Set(heldSlot, item.Stack{ItemID: stoneID, Count: 16})
	player.sneaking = false

	useShelfSlot(instance, player, x, y, z, 2)

	slot := f21ShelfSlotState(t, instance, x, y, z, 2)
	if slot.ItemID != stoneID || slot.Count != 16 {
		t.Fatalf("非潜行放入后槽位 2 = %+v, want 16 个石头", slot)
	}
	if held := f21ShelfHeldState(player); !held.IsEmpty() {
		t.Fatalf("非潜行放入后手持 = %+v, want 空", held)
	}

	useShelfSlot(instance, player, x, y, z, 2)

	if slot := f21ShelfSlotState(t, instance, x, y, z, 2); !slot.IsEmpty() {
		t.Fatalf("非潜行取出后槽位 2 = %+v, want 空", slot)
	}
	if held := f21ShelfHeldState(player); held.ItemID != stoneID || held.Count != 16 {
		t.Fatalf("非潜行取出后手持 = %+v, want 16 个石头", held)
	}
}
