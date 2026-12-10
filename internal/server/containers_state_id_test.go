//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// 容器点击的 StateID 校验测试（S9.85）。服务端用 Container Click 的 StateID
// 判断客户端槽位状态是否失步：非零且不等于 player.windowState 的点击被丢弃，
// 并重发整个窗口内容（全部槽位 + 光标）。StateID 0 是每个窗口的初始状态，也是
// 未跟踪状态号的旧客户端/既有测试发送的值，因此始终接受——已知限制：从未应用
// 过首次槽位更新的客户端不会被重同步。客户端视觉未验证。

// stateIDTestWindow 是一个已打开的箱子窗口及其权威状态。
type stateIDTestWindow struct {
	server   *Server
	conn     net.Conn
	player   *session
	windowID int32
	stoneID  int32
	x, y, z  int
}

// chestHotbarSlotInWindow 是箱子窗口中玩家快捷栏 0 的槽位下标
// （27 个箱子槽位 + 玩家背包 27 格 → 54）。
const chestHotbarSlotInWindow = 54

// openStateIDTestWindow 加入服务器并打开一个箱子窗口，箱子里预置 3 个泥土，
// 玩家快捷栏 0 预置 32 个石头。
func openStateIDTestWindow(t *testing.T, name string) stateIDTestWindow {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{"minecraft:stone*32"}
	instance, conn := joinServer(t, cfg, name)
	player := activeSession(t, instance, name)
	x, y, z := chestPositions(t, instance)
	// 放置箱子并预置一格内容：重同步包必须带上全部槽位，而不只是玩家背包。
	edgeSeedChest(t, instance, x, y, z, []item.Stack{{ItemID: edgeItemID(t, "minecraft:dirt"), Count: 3}})
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	return stateIDTestWindow{
		server:   instance,
		conn:     conn,
		player:   player,
		windowID: windowID,
		stoneID:  edgeItemID(t, "minecraft:stone"),
		x:        x, y: y, z: z,
	}
}

// containerContentState 解析 Container Set Content 包的窗口状态号、全部槽位与
// 光标物品。
func containerContentState(t *testing.T, payload []byte) (stateID int32, slots []itemStack, cursor itemStack) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		t.Fatal(err)
	}
	_, size, err := protocol.DecodeVarInt(payload[offset:]) // 窗口编号
	if err != nil {
		t.Fatal(err)
	}
	offset += size
	stateID, size, err = protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += size
	count, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += size
	slots = make([]itemStack, 0, int(count))
	for i := int32(0); i < count; i++ {
		itemID, itemCount, err := protocol.ParseSlotItem(payload[offset:])
		if err != nil {
			t.Fatal(err)
		}
		_, offset = parseSlotLength(t, payload, offset)
		slots = append(slots, itemStack{ID: itemID, Count: itemCount})
	}
	cursorCount, _, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	if cursorCount > 0 {
		cursorID, cursorCount, err := protocol.ParseSlotItem(payload[offset:])
		if err != nil {
			t.Fatal(err)
		}
		cursor = itemStack{ID: cursorID, Count: cursorCount}
	}
	return stateID, slots, cursor
}

// TestContainersStateIDMatchingClickApplies 验证点击的 StateID 与服务端当前
// 窗口状态号一致时正常生效，并推进状态号。
func TestContainersStateIDMatchingClickApplies(t *testing.T) {
	w := openStateIDTestWindow(t, "StateIDMatch")
	if w.player.windowState != 0 {
		t.Fatalf("打开窗口后状态号应为 0，得到 %d", w.player.windowState)
	}

	sendContainerClick(t, w.conn, w.windowID, 0, chestHotbarSlotInWindow, 0, protocol.ClickModePickup)
	_, stateID, slot, stack := setContainerSlotPacket(t, expectPlayPacket(t, w.conn, protocol.PlayPacketIDSetContainerSlot))
	if slot != chestHotbarSlotInWindow || stack.Count != 0 {
		t.Fatalf("匹配状态号的点击未清空快捷栏 0：slot=%d stack=%+v", slot, stack)
	}
	if stateID != 1 {
		t.Fatalf("槽位更新的状态号应为 1，得到 %d", stateID)
	}
	cursor := cursorItemPacket(t, expectPlayPacket(t, w.conn, protocol.PlayPacketIDSetCursorItem))
	if cursor.ID != w.stoneID || cursor.Count != 32 {
		t.Fatalf("光标应持有 32 石头，得到 %+v", cursor)
	}
	if w.player.windowState != 1 {
		t.Fatalf("点击生效后状态号应为 1，得到 %d", w.player.windowState)
	}
}

// TestContainersStateIDStaleClickIgnoredAndResent 验证过期状态号的点击被丢弃，
// 并收到整个窗口内容（箱子槽位 + 玩家背包 + 光标）用于重同步。
func TestContainersStateIDStaleClickIgnoredAndResent(t *testing.T) {
	w := openStateIDTestWindow(t, "StateIDStale")
	// 模拟服务器已下发状态号 7、客户端仍停在 3。
	w.player.windowState = 7

	sendContainerClick(t, w.conn, w.windowID, 3, chestHotbarSlotInWindow, 0, protocol.ClickModePickup)
	stateID, slots, cursor := containerContentState(t, expectPlayPacket(t, w.conn, protocol.PlayPacketIDContainerSetContent))
	if stateID != 7 {
		t.Fatalf("重同步包的状态号应为服务端当前状态 7，得到 %d", stateID)
	}
	if len(slots) != 27+36 {
		t.Fatalf("重同步包应包含全部 %d 个槽位，得到 %d", 27+36, len(slots))
	}
	if slots[0].ID != edgeItemID(t, "minecraft:dirt") || slots[0].Count != 3 {
		t.Fatalf("重同步包未带箱子槽位内容：%+v", slots[0])
	}
	if slots[chestHotbarSlotInWindow].ID != w.stoneID || slots[chestHotbarSlotInWindow].Count != 32 {
		t.Fatalf("重同步包未带快捷栏内容：%+v", slots[chestHotbarSlotInWindow])
	}
	if cursor.ID != 0 || cursor.Count != 0 {
		t.Fatalf("空光标被错误重同步为 %+v", cursor)
	}

	// 点击被丢弃：快捷栏、光标、箱子内容与状态号都不变。
	if got := w.player.inventory.Get(item.SlotHotbarStart); got.ItemID != w.stoneID || got.Count != 32 {
		t.Fatalf("过期点击改动了快捷栏：%+v", got)
	}
	if !w.player.getCursor().IsEmpty() {
		t.Fatalf("过期点击改动了光标：%+v", w.player.getCursor())
	}
	if items := edgeChestItems(t, w.server, w.x, w.y, w.z); len(items) != 1 || items[0].Count != 3 {
		t.Fatalf("过期点击改动了箱子内容：%+v", items)
	}
	if w.player.windowState != 7 {
		t.Fatalf("被丢弃的点击不应推进状态号，得到 %d", w.player.windowState)
	}
}

// TestContainersStateIDStaleOutsideClickIgnored 验证槽位 -999（窗口外）同样
// 校验状态号：过期点击既不丢出光标物品，重同步包还会带回光标内容。
func TestContainersStateIDStaleOutsideClickIgnored(t *testing.T) {
	w := openStateIDTestWindow(t, "StateIDOutside")
	// 模拟客户端已丢失光标：服务端光标持有 5 个石头，客户端状态停在 2。
	w.player.setCursor(item.Stack{ItemID: w.stoneID, Count: 5})
	w.player.windowState = 4

	sendContainerClick(t, w.conn, w.windowID, 2, -999, 0, protocol.ClickModePickup)
	stateID, slots, cursor := containerContentState(t, expectPlayPacket(t, w.conn, protocol.PlayPacketIDContainerSetContent))
	if stateID != 4 {
		t.Fatalf("重同步包的状态号应为服务端当前状态 4，得到 %d", stateID)
	}
	if cursor.ID != w.stoneID || cursor.Count != 5 {
		t.Fatalf("重同步包应恢复光标中的 5 个石头，得到 %+v", cursor)
	}
	if slots[chestHotbarSlotInWindow].ID != w.stoneID || slots[chestHotbarSlotInWindow].Count != 32 {
		t.Fatalf("重同步包未带快捷栏内容：%+v", slots[chestHotbarSlotInWindow])
	}

	// 窗口外点击被丢弃：没有物品掉到世界，光标与物品栏保持权威状态。
	if dropped := edgeDroppedCount(w.server, w.stoneID); dropped != 0 {
		t.Fatalf("过期窗口外点击丢出了 %d 个石头", dropped)
	}
	if got := w.player.getCursor(); got.ItemID != w.stoneID || got.Count != 5 {
		t.Fatalf("过期点击改动了光标：%+v", got)
	}
	if total := edgeInventoryCount(w.player, w.stoneID); total != 32 {
		t.Fatalf("过期点击改动了物品栏，石头总数 %d", total)
	}
	if w.player.windowState != 4 {
		t.Fatalf("被丢弃的点击不应推进状态号，得到 %d", w.player.windowState)
	}
}

// TestContainersStateIDUnknownWindowIgnored 验证未知窗口编号的点击不会 panic，
// 不会推进状态号，也不影响随后使用正确窗口的点击。
func TestContainersStateIDUnknownWindowIgnored(t *testing.T) {
	w := openStateIDTestWindow(t, "StateIDUnknown")

	sendContainerClick(t, w.conn, w.windowID+7, 9, chestHotbarSlotInWindow, 0, protocol.ClickModePickup)
	processBarrier(t, w.conn)
	if w.player.windowState != 0 {
		t.Fatalf("未知窗口的点击推进了状态号：%d", w.player.windowState)
	}
	if !w.player.getCursor().IsEmpty() {
		t.Fatalf("未知窗口的点击改动了光标：%+v", w.player.getCursor())
	}
	if got := w.player.inventory.Get(item.SlotHotbarStart); got.ItemID != w.stoneID || got.Count != 32 {
		t.Fatalf("未知窗口的点击改动了物品栏：%+v", got)
	}

	// 连接与窗口仍然可用：正确窗口 + 匹配状态号的点击正常生效。
	sendContainerClick(t, w.conn, w.windowID, 0, chestHotbarSlotInWindow, 0, protocol.ClickModePickup)
	if _, _, slot, stack := setContainerSlotPacket(t, expectPlayPacket(t, w.conn, protocol.PlayPacketIDSetContainerSlot)); slot != chestHotbarSlotInWindow || stack.Count != 0 {
		t.Fatalf("未知窗口点击后正确点击未生效：slot=%d stack=%+v", slot, stack)
	}
	cursor := cursorItemPacket(t, expectPlayPacket(t, w.conn, protocol.PlayPacketIDSetCursorItem))
	if cursor.ID != w.stoneID || cursor.Count != 32 {
		t.Fatalf("光标应持有 32 石头，得到 %+v", cursor)
	}
}
