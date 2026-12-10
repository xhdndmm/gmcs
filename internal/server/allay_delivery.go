//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"gmcs/internal/item"
	"gmcs/internal/world"
)

// Allay 取物/投递：空手的 Allay 选择附近最近的一份掉落物作为目标，逐 tick
// 朝目标飞行，进入拾取距离后才把整堆物品收进 AllayHeld；携带
// allayDeliveryTicks 后在自身位置把物品放回地面。
//
// 已知近似（见 allay.go 文件头）：
//   - 目标选择只看球形半径与拾取延迟，不做原版的振动感知/物品记忆
//     （Allay 的 Brain 用最近一次振动而非距离选物品）；
//   - 飞行是每 tick 固定步长的直线三维移动，不做原版 Brain 的 MoveToTarget
//     寻路、不检查方块碰撞，速度也未与反编译常量逐项对拍；
//   - 拾取用 1.25 格球形距离近似“Allay 碰撞盒与物品相交”，同一 tick 从
//     掉落物表移除并整堆转给 Allay（不复制物品）；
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
	// allayFlySpeed 是 Allay 朝拾取目标飞行的每 tick 步长（格/tick）。
	// 原版 Allay 的飞行速度由 Brain 的 MoveToTargetSink 与实体属性驱动，这里
	// 用固定 0.25 格/tick（约 5 格/秒）的直线飞行近似，未与反编译常量对拍。
	allayFlySpeed = 0.25
	// allayPickupReach 是飞行接近后真正收起掉落物的距离（格，三维欧氏
	// 距离）。原版在 Allay 碰撞盒与物品相交时拾取，这里用球形近似。
	allayPickupReach = 1.25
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
	// 投递后短暂停手：否则 Allay 会在下一 tick 立刻把自己刚放下的物品捡回来。
	m.AllayPickupCooldown = allayPickupCooldownTicks
}

// tickAllayTarget 维护 Allay 的拾取目标（只记实体 ID）；调用方持有 entityMu。
//
//   - 拾取冷却每 tick 递减；携带物品或仍在冷却中时没有目标；
//   - 已有目标仍存在、同维度且未超出 allayPickupRadius 时保留，避免每 tick
//     重新挑选导致飞行方向抖动；
//   - 否则选择 allayPickupRadius 格内最近、已过拾取延迟的掉落物。
//
// 实际飞行与拾取见 tickAllayChase（在 AI 的飞行分支里执行，位置同步走
// tickMobs 的常规移动广播）。
func (s *Server) tickAllayTarget(m *mob) {
	if m == nil || m.Kind != mobAllay || !s.itemsEnabled {
		return
	}
	if m.AllayPickupCooldown > 0 {
		m.AllayPickupCooldown--
	}
	// 已经带着物品时不再找第二份；投递冷却中也保持空手。
	if !m.AllayHeld.IsEmpty() || m.AllayPickupCooldown > 0 {
		m.AllayTargetID = 0
		return
	}
	if m.AllayTargetID != 0 && allayTargetInRange(m, s.items[m.AllayTargetID]) {
		return
	}
	m.AllayTargetID = 0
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
	if nearest != nil {
		m.AllayTargetID = nearest.ID
	}
}

// allayTargetInRange 报告掉落物是否仍是 Allay 的有效拾取目标：仍在本 tick
// 的掉落物表里（由调用方按 ID 取出）、同维度、非空堆且在 allayPickupRadius
// 内。目标被其他拾取方拿走或水流冲远时返回 false，调用方据此清除目标。
func allayTargetInRange(m *mob, target *itemEntity) bool {
	if target == nil || m == nil || target.Dim != m.Dim || target.Stack.IsEmpty() {
		return false
	}
	dx, dy, dz := target.X-m.X, target.Y-m.Y, target.Z-m.Z
	return dx*dx+dy*dy+dz*dz <= allayPickupRadius*allayPickupRadius
}

// tickAllayChase 让 Allay 朝当前目标飞行一步，靠近到 allayPickupReach 后才
// 把物品收进 AllayHeld；返回是否发生了位移。调用方持有 entityMu，并把返回值
// 写进本 tick 的移动同步列表（客户端因此能看到 Allay 飞过去的过程）。
func (s *Server) tickAllayChase(m *mob, pickups *[]pendingAllayPickup) bool {
	if m == nil || m.Kind != mobAllay || !s.itemsEnabled || m.AllayTargetID == 0 {
		return false
	}
	target := s.items[m.AllayTargetID]
	if !allayTargetInRange(m, target) {
		// 目标消失或超出半径：放手，下一 tick 由 tickAllayTarget 重新选择。
		m.AllayTargetID = 0
		return false
	}
	dx, dy, dz := target.X-m.X, target.Y-m.Y, target.Z-m.Z
	if dx*dx+dy*dy+dz*dz <= allayPickupReach*allayPickupReach {
		// 仍在拾取延迟中的掉落物（例如它自己刚投递的那一份）停在旁边等。
		if target.PickupDelayTicks > 0 {
			return false
		}
		s.allayCollect(m, target, pickups)
		return false
	}
	return s.moveFlyingMobToward(m, target.X, target.Y, target.Z, allayFlySpeed)
}

// allayCollect 把掉落物整堆移入 AllayHeld 并从 s.items 删除；调用方持有
// entityMu。整堆转移因此既不会复制物品，也不会留下看不见的掉落物实体。
func (s *Server) allayCollect(m *mob, target *itemEntity, pickups *[]pendingAllayPickup) {
	m.AllayHeld = target.Stack
	m.AllayHeldTicks = allayDeliveryTicks
	m.AllayTargetID = 0
	delete(s.items, target.ID)
	*pickups = append(*pickups, pendingAllayPickup{
		itemID: target.ID, allayID: m.ID, dim: target.Dim,
		x: target.X, y: target.Y, z: target.Z, count: m.AllayHeld.Count,
	})
}
