//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"math"
	"sync"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// slotPicker 是可选接口：窗口 backing 可禁止从槽位取出物品
// （原版 Slot.mayPickup，如生存模式带绑定诅咒的盔甲槽）。
type slotPicker interface {
	CanPickup(slot int, player *session) bool
}

// canPickupFrom 检查 backing 是否允许从槽位取出物品（未实现 slotPicker 时恒允许）。
func canPickupFrom(backing slotBacking, slot int, player *session) bool {
	picker, ok := backing.(slotPicker)
	if !ok {
		return true
	}
	return picker.CanPickup(slot, player)
}

// slotLimitAt 返回槽位的堆叠数量上限（未实现接口或返回 <= 0 时用 fallback）。
func slotLimitAt(backing slotBacking, slot int, fallback int32) int32 {
	limiter, ok := backing.(slotLimiter)
	if !ok {
		return fallback
	}
	if limit := limiter.SlotLimit(slot); limit > 0 {
		return limit
	}
	return fallback
}

// canPlaceInto 检查 backing 是否允许把 stack 放入槽位（未实现 slotPlacer 时恒允许）。
func canPlaceInto(backing slotBacking, slot int, stack item.Stack) bool {
	placer, ok := backing.(slotPlacer)
	if !ok || stack.IsEmpty() {
		return true
	}
	// 原版玩家物品栏的 Slot.mayPlace 恒为 true：商人窗口的 CanPlace 只约束
	// 两个交易输入槽（对其它槽位返回 false），通用点击路径必须先把玩家槽位
	// 排除，否则交易窗口内无法把光标物品放回自己的背包/快捷栏，Shift 快速
	// 移动也无法从输入槽移入背包。
	if _, merchant := backing.(merchantSlotBacking); merchant && slot >= merchantSlotCount {
		return true
	}
	return placer.CanPlace(slot, stack)
}

// applyContainerClick 在 working 副本上执行一次点击，返回新的光标物品。
// 行为对齐原版 AbstractContainerMenu#doClick 的主要模式。
func (s *Server) applyContainerClick(player *session, backing slotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	next, pendingThrowDrop := s.applyContainerClickDeferred(player, backing, working, cursor, click)
	if !pendingThrowDrop.IsEmpty() {
		s.dropFromContainer(player, pendingThrowDrop)
	}
	return next
}

// applyContainerClickDeferred 在 working 副本上执行一次点击，返回新的光标物品以及
// 需要延迟到共享容器 CAS 提交成功后才掉落的物品（ClickModeThrow）。
func (s *Server) applyContainerClickDeferred(player *session, backing slotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) (item.Stack, item.Stack) {
	slot := int(click.Slot)
	if click.Mode == protocol.ClickModeQuickCraft {
		return s.applyQuickCraft(player, backing, working, cursor, click), item.Empty()
	}
	if slot < 0 || slot >= len(working) || !backing.Supported(slot) {
		return cursor, item.Empty()
	}
	if !canPickupFrom(backing, slot, player) {
		return cursor, item.Empty()
	}
	// 收纳袋的窗口右键交互（原版 BundleItem 的 override 钩子）在普通点击之前
	// 处理，避免把“点入/取出”当成普通取放；放在 canPickupFrom 之后，
	// 让绑定诅咒等槽位限制同样生效。
	if bundleCursor, handled := s.clickBundleContainer(player, working, cursor, click); handled {
		return bundleCursor, item.Empty()
	}
	limit := cursor.MaxStack()
	if cursor.IsEmpty() {
		limit = working[slot].MaxStack()
	}
	limit = slotLimitAt(backing, slot, limit)
	switch click.Mode {
	case protocol.ClickModePickup:
		if click.MouseButton == 0 {
			return clickPickupLeft(backing, working, slot, cursor, limit), item.Empty()
		}
		return clickPickupRight(backing, working, slot, cursor, limit), item.Empty()
	case protocol.ClickModeQuickMove:
		// 原版 AbstractContainerMenu#clicked 的快速移动：反复调用 quickMoveStack，
		// 直到槽位清空或本次调用没有推进（每次调用至少移动 1 个物品，
		// 因此循环次数不超过原堆叠数量）。结果槽的“连续取走”语义也由此驱动。
		for i := 0; i < 64; i++ {
			before := working[slot]
			if before.IsEmpty() {
				break
			}
			quickMove(player, backing, working, slot)
			after := working[slot]
			if after.IsEmpty() || after.Count >= before.Count {
				break
			}
		}
		return cursor, item.Empty()
	case protocol.ClickModeSwapHotbar:
		hotbar := int(click.MouseButton)
		if hotbar < 0 || hotbar > 8 {
			return cursor, item.Empty()
		}
		hotbarSlot := swapHotbarIndex(backing, hotbar)
		if hotbarSlot < 0 || hotbarSlot == slot {
			return cursor, item.Empty()
		}
		// 快捷栏物品将被换入槽位：按原版 Slot.mayPlace 与槽位堆叠上限校验。
		if !canPlaceInto(backing, slot, working[hotbarSlot]) {
			return cursor, item.Empty()
		}
		if !working[hotbarSlot].IsEmpty() {
			swapLimit := slotLimitAt(backing, slot, working[hotbarSlot].MaxStack())
			if working[hotbarSlot].Count > swapLimit {
				return cursor, item.Empty()
			}
		}
		if !working[slot].IsEmpty() {
			hotbarLimit := slotLimitAt(backing, hotbarSlot, working[slot].MaxStack())
			if working[slot].Count > hotbarLimit {
				return cursor, item.Empty()
			}
		}
		working[hotbarSlot], working[slot] = working[slot], working[hotbarSlot]
		return cursor, item.Empty()
	case protocol.ClickModeClone:
		if player.gameModeID() != uint8(config.GameModeCreative) {
			return cursor, item.Empty()
		}
		stack := working[slot]
		if stack.IsEmpty() {
			return cursor, item.Empty()
		}
		clone := stack
		clone.Count = limit
		return clone, item.Empty()
	case protocol.ClickModeThrow:
		stack := working[slot]
		if stack.IsEmpty() {
			return cursor, item.Empty()
		}
		dropped := stack
		if click.MouseButton == 0 {
			dropped.Count = 1
		}
		stack.Count -= dropped.Count
		if stack.Count <= 0 {
			stack = item.Empty()
		}
		working[slot] = stack
		return cursor, dropped
	case protocol.ClickModePickupAll:
		return clickPickupAll(player, backing, working, cursor, limit), item.Empty()
	}
	return cursor, item.Empty()
}

// swapHotbarIndex 把快捷栏下标（0–8）映射为当前窗口中的槽位下标。
func swapHotbarIndex(backing slotBacking, hotbar int) int {
	switch b := backing.(type) {
	case containerSlotBacking:
		return len(b.container.slots) + 27 + hotbar
	case craftSlotBacking:
		if b.windowZero {
			return 36 + hotbar
		}
		return 37 + hotbar
	case furnaceSlotBacking:
		return 30 + hotbar
	case brewingSlotBacking:
		return brewingSlots + 27 + hotbar
	case enderSlotBacking:
		return enderChestSlots + 27 + hotbar
	case stonecutterSlotBacking:
		return 2 + 27 + hotbar
	case smithingSlotBacking:
		return 4 + 27 + hotbar
	case loomSlotBacking:
		return 31 + hotbar
	case cartographySlotBacking:
		return 30 + hotbar
	case anvilSlotBacking:
		return 3 + 27 + hotbar
	case grindstoneSlotBacking:
		return 3 + 27 + hotbar
	case hopperSlotBacking:
		return hopperSlots + 27 + hotbar
	case enchantingSlotBacking:
		return 2 + 27 + hotbar
	case merchantSlotBacking:
		// 原版 MerchantMenu：3 个交易槽（输入 A、输入 B、结果）+ 36 玩家槽；
		// 快捷栏窗口槽位 = 3 + 27 + hotbar。缺少该分支时数字键交换静默失效。
		return merchantSlotCount + 27 + hotbar
	}
	return -1
}

// clickPickupLeft 处理左键取放（mode 0、button 0）。
// canPlace 在“放入/交换”时校验目标槽位是否接受该物品（原版 Slot.mayPlace）。
// limit 为目标槽位对该物品的堆叠上限（原版 Slot.getMaxStackSize；受限槽位如
// 盔甲槽/药水槽为 1），空槽放入量与同类合并量都受其限制。
func clickPickupLeft(backing slotBacking, working []item.Stack, slot int, cursor item.Stack, limit int32) item.Stack {
	current := working[slot]
	switch {
	case cursor.IsEmpty():
		working[slot] = item.Empty()
		return current
	case current.IsEmpty():
		if !canPlaceInto(backing, slot, cursor) {
			return cursor
		}
		// 原版 Slot.safeInsert：放入量受槽位上限限制，整栈点到受限槽位
		// （如 64 个头颅放到盔甲槽）时只放入上限数量，其余留在光标。
		inserted := min(cursor.Count, limit)
		if inserted <= 0 {
			return cursor
		}
		placed := cursor
		placed.Count = inserted
		working[slot] = placed
		cursor.Count -= inserted
		if cursor.Count <= 0 {
			return item.Empty()
		}
		return cursor
	case current.SameKind(cursor):
		space := limit - current.Count
		if space <= 0 {
			return cursor
		}
		moved := min(space, cursor.Count)
		current.Count += moved
		cursor.Count -= moved
		working[slot] = current
		if cursor.Count <= 0 {
			return item.Empty()
		}
		return cursor
	default:
		if !canPlaceInto(backing, slot, cursor) {
			return cursor
		}
		// 原版：槽位已有不同物品时必须整栈不超过槽位上限才允许交换。
		if cursor.Count > limit {
			return cursor
		}
		working[slot] = cursor
		return current
	}
}

// clickPickupRight 处理右键取放（mode 0、button 1）：取一半 / 放一个 / 交换。
// 与原版 doClick 一致：不同物品时右键也会整栈交换（要求数量不超过槽位上限；
// 官方服务端实测：1 个金锭右键点击泥土槽会与之交换）。
func clickPickupRight(backing slotBacking, working []item.Stack, slot int, cursor item.Stack, limit int32) item.Stack {
	current := working[slot]
	switch {
	case cursor.IsEmpty():
		if current.IsEmpty() {
			return cursor
		}
		half := (current.Count + 1) / 2
		picked := current
		picked.Count = half
		current.Count -= half
		if current.Count <= 0 {
			current = item.Empty()
		}
		working[slot] = current
		return picked
	case current.IsEmpty():
		placed := cursor
		placed.Count = 1
		if !canPlaceInto(backing, slot, placed) {
			return cursor
		}
		cursor.Count--
		working[slot] = placed
		if cursor.Count <= 0 {
			return item.Empty()
		}
		return cursor
	case current.SameKind(cursor):
		if current.Count >= limit {
			return cursor // 槽位已满（如盔甲槽 1 个）：无操作
		}
		current.Count++
		cursor.Count--
		working[slot] = current
		if cursor.Count <= 0 {
			return item.Empty()
		}
		return cursor
	default:
		if !canPlaceInto(backing, slot, cursor) || cursor.Count > limit {
			return cursor
		}
		working[slot] = cursor
		return current
	}
}

// clickPickupAll 处理双击收集（mode 6）：把容器中同类物品收集到光标。
//
// 只收集 Supported 且允许取出的槽位：铁砧/砂轮/锻造台/切石机/织布机/
// 制图台/合成格与村民交易的结果槽由服务端根据输入动态计算（backing.Set
// 对结果槽通常是空操作），若把结果槽计入收集，光标会凭空多出产物（原版
// 结果槽由专用点击路径处理，PICKUP_ALL 不会跨过菜单的结果槽结算）。
func clickPickupAll(player *session, backing slotBacking, working []item.Stack, cursor item.Stack, limit int32) item.Stack {
	if cursor.IsEmpty() {
		return cursor
	}
	picker, hasPicker := backing.(slotPicker)
	for i := range working {
		if cursor.Count >= limit {
			break
		}
		stack := working[i]
		if stack.IsEmpty() || !stack.SameKind(cursor) {
			continue
		}
		if !backing.Supported(i) || (hasPicker && !picker.CanPickup(i, player)) {
			continue
		}
		moved := min(limit-cursor.Count, stack.Count)
		if moved <= 0 {
			continue
		}
		cursor.Count += moved
		stack.Count -= moved
		if stack.Count <= 0 {
			stack = item.Empty()
		}
		working[i] = stack
	}
	return cursor
}

// dragState 记录一次拖拽分发（mode 5）的中间状态，对应原版
// AbstractContainerMenu 的 quickCrafting / quickCraftingButton / quickCraftSlots。
type dragState struct {
	kind      int     // 原版 quickCraftingButton：0 左键、1 右键、2 中键（仅创造模式）
	slots     []int   // 原版 quickCraftSlots（Set → 去重）
	inlineBuf [16]int // 小规模拖拽的栈内联缓冲，避免追加时反复扩容分配
}

// quickCraftKind / quickCraftStage 解码拖拽包的 button（与原版
// AbstractContainerMenu#getQuickcraftType / #getQuickcraftHeader 一致）：
// button = 类型 << 2 | 阶段；类型 0 左键、1 右键、2 中键，阶段 0 开始、1 经过、2 结束。
func quickCraftKind(button int8) int  { return (int(button) >> 2) & 3 }
func quickCraftStage(button int8) int { return int(button) & 3 }

// dragContains 判断拖拽集合中是否已包含该槽位（原版 quickCraftSlots 为 Set）。
func dragContains(slots []int, slot int) bool {
	for _, s := range slots {
		if s == slot {
			return true
		}
	}
	return false
}

// canItemQuickReplace 对应原版 AbstractContainerMenu#canItemQuickReplace：
// 槽位为空即可替换；否则要求与携带物同类（同物品且同组件），且现有数量加上
// （ignoreCount 为 false 时）携带数量不超过物品自身的堆叠上限。
func canItemQuickReplace(target item.Stack, carried item.Stack, ignoreCount bool) bool {
	if target.IsEmpty() {
		return true
	}
	if !target.SameKind(carried) {
		return false
	}
	extra := int32(0)
	if !ignoreCount {
		extra = carried.Count
	}
	return target.Count+extra <= carried.MaxStack()
}

// applyQuickCraft 处理拖拽分发（mode 5），逐行对齐原版 AbstractContainerMenu#doClick
// 的 QUICK_CRAFT 分支（1.21.11 字节码 + 官方服务端实测）：
//
//   - 状态迁移只允许“同阶段重复”或“进行中 → 结束”，其余组合重置状态并丢弃该包；
//   - 光标为空时重置（客户端在窗口外拖动会带 slot=-999，此时光标通常为空）；
//   - 开始：记录按键类型，中键（创造）之外的类型要求创造模式；
//   - 经过：逐槽校验（可替换、槽位接受、非创造时携带数量严格大于已收集槽位数），
//     通过才加入集合；不通过只是跳过该槽，不会重置整次拖拽；
//   - 结束：只经过一个槽位时等价于对该槽位的一次普通点击（原版回退到 PICKUP）；
//     否则按原版 getQuickCraftPlaceCount 分摊（左键 floor(数量/槽位数)、右键 1、
//     中键整栈），每个槽位再按 min(物品上限, 槽位上限) 截断。
var r2309DragStatePool = sync.Pool{
	New: func() any { return new(dragState) },
}

func r2309ReleaseDrag(d *dragState) {
	if d == nil {
		return
	}
	d.kind = 0
	d.slots = nil
	r2309DragStatePool.Put(d)
}

func (s *Server) applyQuickCraft(player *session, backing slotBacking, working []item.Stack, cursor item.Stack, click protocol.ContainerClick) item.Stack {
	stage := quickCraftStage(click.MouseButton)
	kind := quickCraftKind(click.MouseButton)
	previous := 0
	if player.drag != nil {
		previous = 1
	}
	if (previous != 1 || stage != 2) && previous != stage {
		old := player.drag
		player.drag = nil
		r2309ReleaseDrag(old)
		return cursor
	}
	if cursor.IsEmpty() {
		old := player.drag
		player.drag = nil
		r2309ReleaseDrag(old)
		return cursor
	}
	switch stage {
	case 0: // 开始
		if kind == 2 && player.gameModeID() != uint8(config.GameModeCreative) {
			// 原版 canQuickCraftStart：中键拖拽要求 hasInfiniteMaterials。
			old := player.drag
			player.drag = nil
			r2309ReleaseDrag(old)
			return cursor
		}
		if old := player.drag; old != nil {
			player.drag = nil
			r2309ReleaseDrag(old)
		}
		d := r2309DragStatePool.Get().(*dragState)
		d.kind = kind
		d.slots = d.inlineBuf[:0]
		player.drag = d
		return cursor
	case 1: // 经过
		drag := player.drag
		if drag == nil {
			return cursor
		}
		slot := int(click.Slot)
		if slot < 0 || slot >= len(working) || !backing.Supported(slot) || !canPickupFrom(backing, slot, player) {
			return cursor
		}
		if drag.kind != 2 && cursor.Count <= int32(len(drag.slots)) {
			return cursor
		}
		if dragContains(drag.slots, slot) {
			return cursor
		}
		if !canItemQuickReplace(working[slot], cursor, true) {
			return cursor
		}
		if !canPlaceInto(backing, slot, cursor) {
			return cursor
		}
		drag.slots = append(drag.slots, slot)
		return cursor
	default: // 结束
		drag := player.drag
		player.drag = nil
		defer r2309ReleaseDrag(drag)
		if drag == nil || len(drag.slots) == 0 {
			return cursor
		}
		if len(drag.slots) == 1 {
			// 原版：只划过一格时重置拖拽状态后按普通点击（PICKUP）重新分派；
			// 中键按钮 2 在 PICKUP 分支没有对应处理，原版同样是无操作。
			if drag.kind == 2 {
				return cursor
			}
			sub := click
			sub.Mode = protocol.ClickModePickup
			sub.MouseButton = int8(drag.kind)
			sub.Slot = int16(drag.slots[0])
			return s.applyContainerClick(player, backing, working, cursor, sub)
		}
		return quickCraftDistribute(backing, working, cursor, drag)
	}
}

// quickCraftDistribute 执行拖拽结束阶段的分发（原版 doClick 结束分支的循环）：
// 每个槽位放入 min(每槽数量 + 现有数量, min(物品上限, 槽位上限))，
// 光标数量减去实际放入量（含与现有同物品堆的合并量）。
func quickCraftDistribute(backing slotBacking, working []item.Stack, cursor item.Stack, drag *dragState) item.Stack {
	count := cursor.Count
	size := int32(len(drag.slots))
	// 原版 getQuickCraftPlaceCount：左键向下取整均分、右键每槽 1 个、中键（创造）整栈。
	perSlot := int32(1)
	switch drag.kind {
	case 0:
		perSlot = count / size
	case 2:
		perSlot = cursor.MaxStack()
	}
	placer, hasPlacer := backing.(slotPlacer)
	_, isMerchant := backing.(merchantSlotBacking)
	limiter, hasLimiter := backing.(slotLimiter)
	cursorMax := cursor.MaxStack()
	remaining := count
	for _, slot := range drag.slots {
		if slot < 0 || slot >= len(working) {
			continue
		}
		if drag.kind != 2 && count < size {
			continue
		}
		stack := working[slot]
		if !canItemQuickReplace(stack, cursor, true) {
			continue
		}
		if hasPlacer && !(isMerchant && slot >= merchantSlotCount) && !placer.CanPlace(slot, cursor) {
			continue
		}
		existing := int32(0)
		if !stack.IsEmpty() {
			existing = stack.Count
		}
		slotLimit := cursorMax
		if hasLimiter {
			if l := limiter.SlotLimit(slot); l > 0 {
				slotLimit = l
			}
		}
		limit := min(cursorMax, slotLimit)
		if existing >= limit {
			continue
		}
		target := min(perSlot+existing, limit)
		remaining -= target - existing
		placed := cursor
		placed.Count = target
		working[slot] = placed
	}
	cursor.Count = remaining
	if cursor.Count <= 0 {
		return item.Empty()
	}
	return cursor
}

// quickMove 处理 Shift 点击（mode 1）：按原版 quickMoveStack 的分支顺序
// 尝试移动整栈。每次尝试对应一次原版 AbstractContainerMenu#moveItemStackTo：
// 只要该次尝试移动了物品，就不再尝试后续分支（原版 move 返回 true 时直接完成）。
//
// 方向语义（reverse）已对照 1.21.11 反编译与官方服务端实测确认：
// reverse=true 时从区间末尾向前扫描，例如合成结果槽 move(9,45,true) 会把
// 产物放进快捷栏末尾的空槽；reverse=false 时从区间起点向后扫描。
func quickMove(player *session, backing slotBacking, working []item.Stack, slot int) {
	stack := working[slot]
	if stack.IsEmpty() {
		return
	}
	steps, count := quickMoveStepsArray(backing, working, slot)
	for i := 0; i < count; i++ {
		step := steps[i]
		if step.single {
			if moveOneInto(backing, working, step.start, &stack) {
				break
			}
			continue
		}
		remaining, moved := quickMoveArea(backing, working, stack, step.start, step.end, step.reverse)
		stack = remaining
		if moved {
			break
		}
	}
	working[slot] = stack
}

// quickMoveStep 是原版 quickMoveStack 中的一次 moveItemStackTo 尝试：
// 在 [start, end) 区间内按 reverse 方向移动；
// single 表示只放入 1 个（原版附魔台输入槽的 split(1) 特例）。
type quickMoveStep struct {
	start, end int
	reverse    bool
	single     bool
}

// quickMoveSteps 返回 Shift 点击的尝试序列（对照各菜单的 quickMoveStack）：
// 每次尝试移动了物品就结束，未移动则尝试下一步。
func quickMoveSteps(backing slotBacking, working []item.Stack, slot int) []quickMoveStep {
	steps, count := quickMoveStepsArray(backing, working, slot)
	if count == 0 {
		return nil
	}
	out := make([]quickMoveStep, count)
	copy(out, steps[:count])
	return out
}

// quickMoveStepsArray 与 quickMoveSteps 语义相同，但返回栈上固定数组避免热路径分配。
func quickMoveStepsArray(backing slotBacking, working []item.Stack, slot int) ([2]quickMoveStep, int) {
	stack := working[slot]
	switch b := backing.(type) {
	case containerSlotBacking:
		// 原版 ChestMenu：容器 → 玩家（反向，先放快捷栏末尾）；玩家 → 容器（正向）。
		n := len(b.container.slots)
		if slot < n {
			return [2]quickMoveStep{{n, n + 36, true, false}}, 1
		}
		if slot < n+36 {
			return [2]quickMoveStep{{0, n, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case enderSlotBacking:
		// 原版末影箱以 ChestMenu.threeRows 打开，语义与箱子一致。
		if slot < enderChestSlots {
			return [2]quickMoveStep{{enderChestSlots, enderChestSlots + 36, true, false}}, 1
		}
		if slot < enderChestSlots+36 {
			return [2]quickMoveStep{{0, enderChestSlots, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case hopperSlotBacking:
		// 原版 HopperMenu：容器 → 玩家（反向）；玩家 → 容器（正向）。
		if slot < hopperSlots {
			return [2]quickMoveStep{{hopperSlots, hopperSlots + 36, true, false}}, 1
		}
		if slot < hopperSlots+36 {
			return [2]quickMoveStep{{0, hopperSlots, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case furnaceSlotBacking:
		// 原版 AbstractFurnaceMenu：原料/燃料 → 玩家（正向）；结果槽由专用路径处理。
		if slot == 0 || slot == 1 {
			return [2]quickMoveStep{{3, 39, false, false}}, 1
		}
		if slot >= 3 && slot <= 38 {
			// 背包物品：烹饪原料 → 只试原料槽；否则是燃料 → 只试燃料槽；
			// 都不匹配时主背包 ↔ 快捷栏（原版 b()/c() 判断，失败不回退）。
			if _, ok := registry.CookingRecipeFor(b.state.kind, stack.ItemID); ok {
				return [2]quickMoveStep{{0, 1, false, false}}, 1
			}
			if registry.FuelBurnTicks(stack.ItemID) > 0 {
				return [2]quickMoveStep{{1, 2, false, false}}, 1
			}
			if slot <= 29 {
				return [2]quickMoveStep{{30, 39, false, false}}, 1
			}
			return [2]quickMoveStep{{3, 30, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case brewingSlotBacking:
		// 原版 BrewingStandMenu：酿造槽 → 玩家（反向，先放快捷栏末尾）。
		if slot >= 0 && slot < brewingSlots {
			return [2]quickMoveStep{{brewingSlots, brewingSlots + 36, true, false}}, 1
		}
		if slot >= brewingSlots && slot < brewingSlots+36 {
			// 玩家物品：燃料（brewing_fuel 标签，默认烈焰粉）→ 燃料槽，
			// 失败且材料槽可接受时再试材料槽；其次材料 → 材料槽；
			// 再其次瓶子 → 瓶子槽；都不匹配时主背包 ↔ 快捷栏。
			if stack.ItemID == blazePowderItemID {
				steps := [2]quickMoveStep{{4, 5, false, false}}
				count := 1
				if registry.BrewingIsIngredient(stack.ItemID) {
					steps[1] = quickMoveStep{3, 4, false, false}
					count = 2
				}
				return steps, count
			}
			if registry.BrewingIsIngredient(stack.ItemID) {
				return [2]quickMoveStep{{3, 4, false, false}}, 1
			}
			if registry.BrewingIsContainerItem(stack.ItemID) || stack.ItemID == glassBottleItemID {
				return [2]quickMoveStep{{0, 3, false, false}}, 1
			}
			if slot <= brewingSlots+26 {
				return [2]quickMoveStep{{brewingSlots + 27, brewingSlots + 36, false, false}}, 1
			}
			return [2]quickMoveStep{{brewingSlots, brewingSlots + 27, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case craftSlotBacking:
		if slot == 0 {
			return [2]quickMoveStep{}, 0 // 结果槽由合成路径处理
		}
		start, end := b.invRange()
		if slot <= b.gridCount() {
			return [2]quickMoveStep{{start, end, false, false}}, 1 // 合成格 → 玩家（正向）
		}
		if b.windowZero {
			if slot >= 5 && slot <= 8 { // 盔甲 → 玩家
				return [2]quickMoveStep{{9, 45, false, false}}, 1
			}
			// 原版 InventoryMenu 的装备分支（下标 9..45 均适用）：物品可由玩家装备到
			// 对应空装备槽（盔甲/副手）时只尝试那一个槽位；失败即结束，
			// 不回退到主背包 ↔ 快捷栏（目标容量为 1，实际不会失败）。
			if target := equipQuickMoveTarget(working, stack); target != 0 {
				return [2]quickMoveStep{{target, target + 1, false, false}}, 1
			}
			switch {
			case slot == 45: // 副手 → 玩家
				return [2]quickMoveStep{{9, 45, false, false}}, 1
			case slot >= 9 && slot <= 35: // 主背包 → 快捷栏
				return [2]quickMoveStep{{36, 45, false, false}}, 1
			case slot >= 36 && slot <= 44: // 快捷栏 → 主背包
				return [2]quickMoveStep{{9, 36, false, false}}, 1
			}
			return [2]quickMoveStep{}, 0
		}
		// 工作台：玩家槽位先尝试合成格，失败再退回主背包 ↔ 快捷栏。
		if slot <= 36 {
			return [2]quickMoveStep{{1, 10, false, false}, {37, 46, false, false}}, 2
		}
		return [2]quickMoveStep{{1, 10, false, false}, {10, 37, false, false}}, 2
	case stonecutterSlotBacking:
		if slot == stonecutterResultSlot {
			return [2]quickMoveStep{}, 0 // 结果槽由专用路径处理
		}
		if slot == stonecutterInputSlot {
			return [2]quickMoveStep{{2, 38, false, false}}, 1
		}
		// 原版 StonecutterMenu：是切石配方原料 → 只试输入槽；否则主背包 ↔ 快捷栏。
		if len(registry.StonecuttingRecipesFor(stack.ItemID)) > 0 {
			return [2]quickMoveStep{{0, 1, false, false}}, 1
		}
		if slot >= 2 && slot <= 28 {
			return [2]quickMoveStep{{29, 38, false, false}}, 1
		}
		if slot >= 29 && slot <= 37 {
			return [2]quickMoveStep{{2, 29, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case enchantingSlotBacking:
		// 原版 EnchantmentMenu：输入/青金石 → 玩家（反向）。
		if slot == enchantingInputSlot || slot == enchantingLapisSlot {
			return [2]quickMoveStep{{2, 38, true, false}}, 1
		}
		if stack.ItemID == enchantingLapisItemID() {
			return [2]quickMoveStep{{enchantingLapisSlot, enchantingLapisSlot + 1, true, false}}, 1
		}
		// 其余物品：输入槽为空且可接受时只放入 1 个（原版 split(1)），否则不动。
		return [2]quickMoveStep{{enchantingInputSlot, enchantingInputSlot + 1, false, true}}, 1
	case smithingSlotBacking:
		if slot == smithingResultSlot {
			return [2]quickMoveStep{}, 0 // 结果槽由专用路径处理
		}
		if slot >= 0 && slot <= 2 {
			return [2]quickMoveStep{{4, 40, false, false}}, 1
		}
		if slot >= 4 && slot <= 39 {
			// 原版 SmithingMenu：模板/基底/添加物任一对应槽为空且可接受时
			// 只尝试输入区；否则主背包 ↔ 快捷栏。
			if smithingInputAccepts(b, working, stack) {
				return [2]quickMoveStep{{0, 3, false, false}}, 1
			}
			if slot <= 30 {
				return [2]quickMoveStep{{31, 40, false, false}}, 1
			}
			return [2]quickMoveStep{{4, 31, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case loomSlotBacking:
		// 原版 LoomMenu#quickMoveStack：
		//   结果槽由专用路径处理；输入槽 → 玩家（正向）；
		//   玩家槽位先按物品类型尝试对应输入槽（失败即结束），否则主背包 ↔ 快捷栏。
		if slot == loomResultSlot {
			return [2]quickMoveStep{}, 0
		}
		if slot >= loomBannerSlot && slot <= loomPatternSlot {
			return [2]quickMoveStep{{loomResultSlot + 1, loomSlots, false, false}}, 1
		}
		if isBannerItem(stack) {
			return [2]quickMoveStep{{loomBannerSlot, loomBannerSlot + 1, false, false}}, 1
		}
		if _, ok := dyeColorOf(stack); ok {
			return [2]quickMoveStep{{loomDyeSlot, loomDyeSlot + 1, false, false}}, 1
		}
		if _, ok := isPatternItem(stack); ok {
			return [2]quickMoveStep{{loomPatternSlot, loomPatternSlot + 1, false, false}}, 1
		}
		if slot >= 4 && slot < 31 {
			return [2]quickMoveStep{{31, loomSlots, false, false}}, 1
		}
		return [2]quickMoveStep{{4, 31, false, false}}, 1
	case cartographySlotBacking:
		// 原版 CartographyTableMenu#quickMoveStack。
		if slot == cartographyResultSlot {
			return [2]quickMoveStep{}, 0
		}
		if slot == cartographyMapSlot || slot == cartographyAdditionSlot {
			return [2]quickMoveStep{{cartographyResultSlot + 1, cartographySlots, false, false}}, 1
		}
		if _, ok := stack.MapID(); ok {
			return [2]quickMoveStep{{cartographyMapSlot, cartographyMapSlot + 1, false, false}}, 1
		}
		if name, ok := specialItemName(stack); ok && (name == "minecraft:paper" || name == "minecraft:map" || name == "minecraft:glass_pane") {
			return [2]quickMoveStep{{cartographyAdditionSlot, cartographyAdditionSlot + 1, false, false}}, 1
		}
		if slot >= 3 && slot < 30 {
			return [2]quickMoveStep{{30, cartographySlots, false, false}}, 1
		}
		return [2]quickMoveStep{{3, 30, false, false}}, 1
	case merchantSlotBacking:
		// 原版 MerchantMenu#quickMoveStack：结果槽由专用路径处理；两个输入槽
		// → 玩家物品栏（正向）；玩家主背包 ↔ 快捷栏。交易输入永远不会被
		// Shift 点击从玩家物品栏自动填入（与原版一致）。
		if slot == merchantResultSlot {
			return [2]quickMoveStep{}, 0
		}
		if slot < merchantResultSlot {
			return [2]quickMoveStep{{merchantSlotCount, merchantSlotCount + 36, false, false}}, 1
		}
		if slot < merchantSlotCount+36 {
			if slot < merchantSlotCount+27 {
				return [2]quickMoveStep{{merchantSlotCount + 27, merchantSlotCount + 36, false, false}}, 1
			}
			return [2]quickMoveStep{{merchantSlotCount, merchantSlotCount + 27, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case lecternSlotBacking:
		return [2]quickMoveStep{}, 0 // 讲台只有书槽，且书槽不可放入
	case anvilSlotBacking:
		if slot == anvilResultSlot {
			return [2]quickMoveStep{}, 0 // 结果槽由专用路径处理
		}
		if slot == anvilInputSlot || slot == anvilAdditionSlot {
			return [2]quickMoveStep{{3, 39, false, false}}, 1
		}
		// 原版 ItemCombinerMenu 的 b() 对铁砧恒真：玩家槽位只尝试输入槽，
		// 失败即结束（不会退回主背包 ↔ 快捷栏）。
		if slot >= 3 && slot <= 38 {
			return [2]quickMoveStep{{0, 2, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	case grindstoneSlotBacking:
		if slot == grindstoneResultSlot {
			return [2]quickMoveStep{}, 0 // 结果槽由专用路径处理
		}
		if slot == grindstoneInputSlot || slot == grindstoneAdditionSlot {
			return [2]quickMoveStep{{3, 39, false, false}}, 1
		}
		// 原版 GrindstoneMenu：两个输入槽都非空时主背包 ↔ 快捷栏；
		// 否则只尝试输入槽（失败即结束）。
		if working[grindstoneInputSlot].IsEmpty() || working[grindstoneAdditionSlot].IsEmpty() {
			return [2]quickMoveStep{{0, 2, false, false}}, 1
		}
		if slot >= 3 && slot <= 29 {
			return [2]quickMoveStep{{30, 39, false, false}}, 1
		}
		if slot >= 30 && slot <= 38 {
			return [2]quickMoveStep{{3, 30, false, false}}, 1
		}
		return [2]quickMoveStep{}, 0
	}
	return [2]quickMoveStep{}, 0
}

// smithingInputAccepts 报告锻造台输入区是否接受该物品：三个输入槽中任一
// 为空且其物品集合接受（原版 SmithingMenu#quickMoveStack 的 b(stack)）。
func smithingInputAccepts(b smithingSlotBacking, working []item.Stack, stack item.Stack) bool {
	for slot := 0; slot <= 2; slot++ {
		if !working[slot].IsEmpty() {
			continue
		}
		if canPlaceInto(b, slot, stack) {
			return true
		}
	}
	return false
}

// quickMoveArea 执行一次原版 AbstractContainerMenu#moveItemStackTo：
// 先在 [start, end) 内按方向并入同类未满堆叠，再把剩余放入该方向上第一个
// 可接受的空槽（原版只放一个空槽后即返回）。返回剩余部分与是否移动了物品。
func quickMoveArea(backing slotBacking, working []item.Stack, stack item.Stack, start, end int, reverse bool) (item.Stack, bool) {
	if stack.IsEmpty() {
		return stack, false
	}
	limit := stack.MaxStack()
	first, last, step := start, end, 1
	if reverse {
		first, last, step = end-1, start-1, -1
	}
	placer, hasPlacer := backing.(slotPlacer)
	_, isMerchant := backing.(merchantSlotBacking)
	limiter, hasLimiter := backing.(slotLimiter)
	moved := false
	// 第一遍：并入同类未满堆叠（原版 isStackable 分支）。
	if limit > 1 {
		for i := first; i != last; i += step {
			if stack.Count <= 0 {
				break
			}
			current := working[i]
			if current.IsEmpty() || !current.SameKind(stack) {
				continue
			}
			if hasPlacer && !(isMerchant && i >= merchantSlotCount) && !placer.CanPlace(i, stack) {
				continue
			}
			slotLimit := limit
			if hasLimiter {
				if l := limiter.SlotLimit(i); l > 0 {
					slotLimit = l
				}
			}
			if current.Count >= slotLimit {
				continue
			}
			amount := min(slotLimit-current.Count, stack.Count)
			current.Count += amount
			stack.Count -= amount
			working[i] = current
			moved = true
		}
	}
	// 第二遍：放入第一个可接受的空槽（原版只放一个空槽，之后返回）。
	if stack.Count > 0 {
		for i := first; i != last; i += step {
			if !working[i].IsEmpty() {
				continue
			}
			if hasPlacer && !(isMerchant && i >= merchantSlotCount) && !placer.CanPlace(i, stack) {
				continue
			}
			slotLimit := limit
			if hasLimiter {
				if l := limiter.SlotLimit(i); l > 0 {
					slotLimit = l
				}
			}
			placed := stack
			placed.Count = min(slotLimit, stack.Count)
			working[i] = placed
			stack.Count -= placed.Count
			moved = true
			break
		}
	}
	if stack.Count <= 0 {
		return item.Empty(), moved
	}
	return stack, moved
}

// moveOneInto 把 stack 中的 1 个物品放入指定空槽（原版附魔台输入槽的
// split(1)：槽位必须为空且接受该物品）。返回是否放入。
func moveOneInto(backing slotBacking, working []item.Stack, slot int, stack *item.Stack) bool {
	if stack.Count <= 0 || !working[slot].IsEmpty() || !canPlaceInto(backing, slot, *stack) {
		return false
	}
	one := *stack
	one.Count = 1
	stack.Count--
	working[slot] = one
	return true
}

// mergeIntoArea 把 stack 合并/放入 [start, end) 区间，返回剩余部分。
func mergeIntoArea(backing slotBacking, working []item.Stack, stack item.Stack, start, end int) item.Stack {
	limit := stack.MaxStack()
	placer, hasPlacer := backing.(slotPlacer)
	_, isMerchant := backing.(merchantSlotBacking)
	limiter, hasLimiter := backing.(slotLimiter)
	stackNonEmpty := !stack.IsEmpty()
	// 先并入同类未满堆叠。
	for i := start; i < end && stack.Count > 0; i++ {
		current := working[i]
		if current.IsEmpty() || !current.SameKind(stack) {
			continue
		}
		if hasPlacer && stackNonEmpty && !(isMerchant && i >= merchantSlotCount) && !placer.CanPlace(i, stack) {
			continue
		}
		slotLimit := limit
		if hasLimiter {
			if l := limiter.SlotLimit(i); l > 0 {
				slotLimit = l
			}
		}
		if current.Count >= slotLimit {
			continue
		}
		moved := min(slotLimit-current.Count, stack.Count)
		current.Count += moved
		stack.Count -= moved
		working[i] = current
	}
	// 再放入空槽位。
	for i := start; i < end && stack.Count > 0; i++ {
		if !working[i].IsEmpty() {
			continue
		}
		if hasPlacer && stackNonEmpty && !(isMerchant && i >= merchantSlotCount) && !placer.CanPlace(i, stack) {
			continue
		}
		slotLimit := limit
		if hasLimiter {
			if l := limiter.SlotLimit(i); l > 0 {
				slotLimit = l
			}
		}
		placed := stack
		placed.Count = min(slotLimit, stack.Count)
		working[i] = placed
		stack.Count -= placed.Count
	}
	if stack.Count <= 0 {
		return item.Empty()
	}
	return stack
}

// dropFromContainer 把物品从窗口丢到世界中（Q 键；原版会沿视线抛出）。
func (s *Server) dropFromContainer(player *session, stack item.Stack) {
	if stack.IsEmpty() {
		return
	}
	if name, ok := registry.ItemName(stack.ItemID); ok {
		s.awardPlayerStat(player, statCategoryDropped, name, stack.Count)
	}
	player.awardCustomStat(protocol.CustomStatDrop, stack.Count)
	x, y, z, yaw, pitch := player.playerPosition()
	yawRad := float64(yaw) * math.Pi / 180
	pitchRad := float64(pitch) * math.Pi / 180
	dirX := -math.Cos(pitchRad) * math.Sin(yawRad)
	dirY := -math.Sin(pitchRad)
	dirZ := math.Cos(pitchRad) * math.Cos(yawRad)
	const throwSpeed = 0.3
	s.spawnItem(player.dimensionID(), stack, x, y+1.0, z, dirX*throwSpeed, dirY*throwSpeed+0.1, dirZ*throwSpeed, itemPickupDelayPlayer)
}
