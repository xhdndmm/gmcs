//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// Allay 取物/投递：空手的 Allay 拾取附近最近的一份掉落物并携带，携带
// allayDeliveryTicks 后在自身位置把物品放回地面。
//
// 已知近似（见 allay.go 文件头）：
//   - 不做“飞到物品旁边再拾取”的寻路/振动感知，只按球形半径直接判定
//     拾取，物品在同一 tick 从掉落物表移除并整堆转给 Allay（不复制物品）；
//   - 投递仍是 40 tick 后在 Allay 位置掉落，没有原版的玩家物品栏投递路径；
//   - 拾取冷却 40 tick 未与反编译常量对拍，只用于避免 Allay 立刻把自己
//     刚投递的物品又捡起来（掉落物本身的拾取延迟同样生效）。

const (
	// allayDeliveryTicks 是 Allay 携带物品到投递的 tick 数。
	allayDeliveryTicks = 40
	// allayPickupRadius 是 Allay 主动寻找掉落物的半径（格，欧氏距离）。
	allayPickupRadius = 8.0
	// allayPickupCooldownTicks 是 Allay 投递物品后的拾取冷却 tick。
	allayPickupCooldownTicks = 40
)

// pendingAllayDrop 是 Allay 投递物品时待生成的掉落位置。
type pendingAllayDrop struct {
	dim     world.Dimension
	x, y, z float64
	stack   item.Stack
}

// pendingAllayPickup 是一次 Allay 拾取，用于在实体锁外广播拾取动画。
// 物品归属在锁内就已转移（掉落物从 s.items 删除），这里只记录广播所需的
// 位置与数量。
type pendingAllayPickup struct {
	itemID  int32
	allayID int32
	dim     world.Dimension
	x, y, z float64
	count   int32
}

// tickAllayDelivery 推进 Allay 携带物品的投递倒计时；调用方持有 entityMu。
// 简化为 40 tick 后在 Allay 位置掉落，而不是原版的玩家物品栏投递。
func (s *Server) tickAllayDelivery(m *mob, drops *[]pendingAllayDrop) {
	if m == nil || m.Kind != mobAllay || m.AllayHeld.IsEmpty() {
		return
	}
	if !s.itemsEnabled {
		// 掉落物系统未启用（注册表缺项）：物品留在 Allay 身上，
		// 避免“投递”即销毁物品。
		return
	}
	if m.AllayHeldTicks > 0 {
		m.AllayHeldTicks--
	}
	if m.AllayHeldTicks > 0 {
		return
	}
	*drops = append(*drops, pendingAllayDrop{
		dim: m.Dim, x: m.X, y: m.Y + 0.5, z: m.Z, stack: m.AllayHeld,
	})
	m.AllayHeld = item.Empty()
	// 投递后短暂停手：否则 Allay 会在下一 tick 立刻把刚放下的物品捡回来。
	m.AllayPickupCooldown = allayPickupCooldownTicks
}

// tickAllayPickup 让未携带物品的 Allay 拾取 allayPickupRadius 格内最近的一份
// 掉落物；调用方持有 entityMu。
//
// 掉落物整堆移入 AllayHeld 并从 s.items 删除，因此既不会复制物品，也不会
// 留下看不见的掉落物实体。仍在拾取延迟中的掉落物（例如 Allay 自己刚投递
// 的那一份）不会被拾取。
func (s *Server) tickAllayPickup(m *mob, pickups *[]pendingAllayPickup) {
	if m == nil || m.Kind != mobAllay || !s.itemsEnabled {
		return
	}
	if m.AllayPickupCooldown > 0 {
		m.AllayPickupCooldown--
	}
	// 已经带着物品时不再拾取第二份；投递冷却中也保持空手。
	if !m.AllayHeld.IsEmpty() || m.AllayPickupCooldown > 0 {
		return
	}
	var nearest *itemEntity
	nearestDistanceSq := allayPickupRadius * allayPickupRadius
	for _, e := range s.items {
		if e.Dim != m.Dim || e.Stack.IsEmpty() || e.PickupDelayTicks > 0 {
			continue
		}
		dx, dy, dz := e.X-m.X, e.Y-m.Y, e.Z-m.Z
		distanceSq := dx*dx + dy*dy + dz*dz
		if distanceSq > nearestDistanceSq {
			continue
		}
		nearest = e
		nearestDistanceSq = distanceSq
	}
	if nearest == nil {
		return
	}
	m.AllayHeld = nearest.Stack
	m.AllayHeldTicks = allayDeliveryTicks
	delete(s.items, nearest.ID)
	*pickups = append(*pickups, pendingAllayPickup{
		itemID: nearest.ID, allayID: m.ID, dim: nearest.Dim,
		x: nearest.X, y: nearest.Y, z: nearest.Z, count: m.AllayHeld.Count,
	})
}
