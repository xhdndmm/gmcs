//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import "gmcs/internal/item"

// hopperSlotBacking 是漏斗窗口的槽位访问层：
// 0–4 漏斗槽位、5–31 主背包、32–40 快捷栏（共 41 槽）。
//
// 漏斗槽位由 hopperState 权威持有（与传输 Tick 共享），因此这里统一在
// hopperState.mu 下读写，避免“窗口点击”与“搬运事务”并发修改同一份槽位。
type hopperSlotBacking struct {
	server    *Server
	player    *session
	container *containerState
	state     *hopperState
}

// SlotCount 返回窗口槽位总数（5 + 36）。
func (b hopperSlotBacking) SlotCount() int { return hopperSlots + 36 }

func (b hopperSlotBacking) sharedSlotCount() int {
	if b.state == nil {
		return 0
	}
	return len(b.state.slots)
}

func (b hopperSlotBacking) commitShared(before, working []item.Stack) ([]int, bool) {
	if b.state == nil {
		return nil, true
	}
	if b.container != nil {
		b.container.mu.Lock()
		closed := b.container.closed
		b.container.mu.Unlock()
		if closed {
			return nil, false
		}
	}
	b.state.mu.Lock()
	limit := len(b.state.slots)
	if len(working) < limit {
		limit = len(working)
	}
	if len(before) < limit {
		limit = len(before)
	}
	for i := 0; i < limit; i++ {
		if !working[i].Equal(before[i]) && !b.state.slots[i].Equal(before[i]) {
			b.state.mu.Unlock()
			return nil, false
		}
	}
	var r1908CommittedBuf [hopperSlots]int
	committedCount := 0
	for i := 0; i < limit; i++ {
		if !working[i].Equal(before[i]) {
			stack := working[i]
			if stack.Count <= 0 {
				stack = item.Empty()
			} else if stack.Count > 64 {
				stack.Count = 64
			}
			b.state.slots[i] = stack
			if committedCount < len(r1908CommittedBuf) {
				r1908CommittedBuf[committedCount] = i
				committedCount++
			}
		}
	}
	b.state.mu.Unlock()
	if committedCount == 0 {
		return nil, true
	}
	committed := make([]int, committedCount)
	copy(committed, r1908CommittedBuf[:committedCount])
	return committed, true
}

func (b hopperSlotBacking) afterSharedCommit(committed []int, working []item.Stack) {
	if len(committed) > 0 && b.server != nil && b.state != nil {
		b.server.flushHopper(b.state)
		b.server.refreshHopperWindow(b.state)
	}
}

// Get 返回槽位内容。
func (b hopperSlotBacking) Get(index int) item.Stack {
	if index < 0 || index >= b.SlotCount() {
		return item.Empty()
	}
	if index < hopperSlots {
		if b.state == nil || index >= len(b.state.slots) {
			return item.Empty()
		}
		b.state.mu.Lock()
		stack := b.state.slots[index]
		b.state.mu.Unlock()
		return stack
	}
	if b.player == nil {
		return item.Empty()
	}
	return b.player.inventory.Get(containerPlayerInvSlot(index - hopperSlots))
}

// Set 设置槽位内容；漏斗部分立即写回方块实体并同步窗口观察者。
func (b hopperSlotBacking) Set(index int, stack item.Stack) {
	if index < 0 || index >= b.SlotCount() {
		return
	}
	if stack.Count <= 0 {
		stack = item.Empty()
	} else if stack.Count > 64 {
		stack.Count = 64
	}
	if index < hopperSlots {
		if b.state == nil || index >= len(b.state.slots) {
			return
		}
		b.state.mu.Lock()
		changed := !b.state.slots[index].Equal(stack)
		b.state.slots[index] = stack
		b.state.mu.Unlock()
		if changed && b.server != nil {
			b.server.flushHopper(b.state)
			b.server.refreshHopperWindow(b.state)
		}
		return
	}
	if b.player == nil {
		return
	}
	b.player.inventory.Set(containerPlayerInvSlot(index-hopperSlots), stack)
}

// Supported 报告槽位是否可交互（漏斗全部槽位可自由取放）。
func (b hopperSlotBacking) Supported(index int) bool {
	return index >= 0 && index < b.SlotCount()
}
