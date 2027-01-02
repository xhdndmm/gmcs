//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 末影箱：按玩家独立存储的 27 槽容器（原版行为：内容随玩家走）。
//
// 内容保存在玩家数据（players.json 的 ender_inventory 字段），随退出/周期
// 自动保存持久化；末影箱方块本身只是入口，破坏/放置不影响内容。
//
// 窗口布局（generic_9x3 菜单）：0–26 末影箱槽、27–62 背包（27 主背包 + 9 快捷栏）。

// enderChestSlots 是末影箱容量（27 = 3×9）。
const enderChestSlots = 27

// enderChest 是玩家的末影箱内容（由会话串行访问 + 持久化路径加锁）。
type enderChestStorage struct {
	mu    sync.Mutex
	slots [enderChestSlots]item.Stack
}

// Get 返回槽位内容。
func (e *enderChestStorage) Get(slot int) item.Stack {
	if e == nil {
		return item.Empty()
	}
	e.mu.Lock()
	if slot < 0 || slot >= enderChestSlots {
		e.mu.Unlock()
		return item.Empty()
	}
	stack := e.slots[slot]
	e.mu.Unlock()
	return stack
}

// Set 设置槽位内容。
func (e *enderChestStorage) Set(slot int, stack item.Stack) {
	if e == nil {
		return
	}
	e.mu.Lock()
	if slot < 0 || slot >= enderChestSlots {
		e.mu.Unlock()
		return
	}
	if stack.Count <= 0 {
		stack = item.Empty()
	}
	e.slots[slot] = stack
	e.mu.Unlock()
}

// enderSlotBacking 是末影箱窗口的槽位访问层。
type enderSlotBacking struct {
	player *session
}

// SlotCount 返回窗口槽位总数（27 + 36）。
func (b enderSlotBacking) SlotCount() int { return enderChestSlots + 36 }

// invSlot 把窗口槽位映射到物品栏槽位。
func (b enderSlotBacking) invSlot(index int) (int, bool) {
	index -= enderChestSlots
	switch {
	case index >= 0 && index <= 26:
		return index + item.SlotMainStart, true
	case index >= 27 && index <= 35:
		return index - 27, true
	}
	return 0, false
}

// Get 返回槽位内容。
func (b enderSlotBacking) Get(index int) item.Stack {
	if b.player == nil || index < 0 || index >= b.SlotCount() {
		return item.Empty()
	}
	if index < enderChestSlots {
		return b.player.enderChest.Get(index)
	}
	if slot, ok := b.invSlot(index); ok {
		return b.player.inventory.Get(slot)
	}
	return item.Empty()
}

// Set 设置槽位内容。
func (b enderSlotBacking) Set(index int, stack item.Stack) {
	if b.player == nil || index < 0 || index >= b.SlotCount() {
		return
	}
	if index < enderChestSlots {
		b.player.enderChest.Set(index, stack)
		return
	}
	if slot, ok := b.invSlot(index); ok {
		b.player.inventory.Set(slot, stack)
	}
}

// Supported 报告槽位是否可交互。
func (b enderSlotBacking) Supported(index int) bool {
	return index >= 0 && index < b.SlotCount()
}

var enderChestMenuType = sync.OnceValue(func() int32 {
	if menuType, ok := registry.StaticEntryID("minecraft:menu", "minecraft:generic_9x3"); ok {
		return menuType
	}
	return protocol.MenuTypeGeneric9x3
})

// openEnderChest 打开玩家自己的末影箱窗口。
// 由会话 goroutine 调用。
func (s *Server) openEnderChest(player *session) {
	if s == nil || player == nil || player.isDead() || player.gameModeID() == uint8(config.GameModeSpectator) {
		return
	}
	s.closeAllWindows(player)
	menuType := enderChestMenuType()
	player.setOpenEnder(true)
	player.windowID = player.nextWindowID()
	player.windowState = 0

	if err := player.writePacket(protocol.EncodeOpenScreen(player.windowID, menuType, "Ender Chest")); err != nil {
		player.setOpenEnder(false)
		return
	}
	var enderSnapshot [enderChestSlots]item.Stack
	player.enderChest.r1307Snapshot(&enderSnapshot)
	backing := enderSlotBacking{player: player}
	count := backing.SlotCount()
	var slotHeaders [enderChestSlots + 36][]byte
	var r1908SlotBuf [(enderChestSlots + 36) * 8]byte
	buf := r1908SlotBuf[:0]
	for i := 0; i < count; i++ {
		start := len(buf)
		var stack item.Stack
		if i < enderChestSlots {
			stack = enderSnapshot[i]
		} else if slot, ok := backing.invSlot(i); ok {
			stack = player.inventory.Get(slot)
		}
		buf = stack.AppendSlot(buf)
		slotHeaders[i] = buf[start:len(buf):len(buf)]
	}
	var cursorBuf [64]byte
	_ = player.writePacket(protocol.EncodeContainerSetContent(
		player.windowID, player.windowState, slotHeaders[:count], player.getCursor().AppendSlot(cursorBuf[:0])))
}

// r1307Snapshot 在单次加锁下复制全部末影箱槽位。
func (e *enderChestStorage) r1307Snapshot(dst *[enderChestSlots]item.Stack) {
	e.mu.Lock()
	*dst = e.slots
	e.mu.Unlock()
}

// closeEnderChest 关闭末影箱窗口（内容已实时保存在会话状态，随玩家数据持久化）。
// sendClose 表示是否向客户端发送 Close Container。
// 由会话 goroutine 调用。
func (s *Server) closeEnderChest(player *session, sendClose bool) {
	if s == nil || player == nil {
		return
	}
	if !player.getOpenEnder() {
		return
	}
	player.setOpenEnder(false)
	s.releaseCursor(player)
	if sendClose {
		player.tryWrite(protocol.EncodeContainerClose(player.windowID))
	}
}
