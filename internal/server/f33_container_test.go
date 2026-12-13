//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f33Cont：容器/漏斗残差（双箱合并、漏斗向合成器禁用槽、交易窗口边界、
// 双击收集结果槽保护）。所有新增 helper/测试均以 f33Cont 前缀命名。
//
// 原版依据：ChestBlock/DoubleBlockCombiner（双箱）、
// CrafterBlockEntity.canPlaceItem（禁用槽位）、MerchantMenu#quickMoveStack
// （交易窗口 Shift/数字键边界）、AbstractContainerMenu#doClick 的 PICKUP_ALL
// （双击收集不结算结果槽）。

// f33ContChestTypeID 返回箱子类方块实体的注册表类型 ID。
func f33ContChestTypeID(t *testing.T, name string) int32 {
	t.Helper()
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", name)
	if !ok {
		t.Fatalf("缺少方块实体类型：%s", name)
	}
	return typeID
}

// f33ContSetBlockItems 以给定方块实体类型写入槽位内容（测试用）。
func f33ContSetBlockItems(t *testing.T, instance *Server, x, y, z int, typeID int32, stacks []item.Stack) {
	t.Helper()
	items := make([]world.ContainerItem, len(stacks))
	for i, stack := range stacks {
		items[i] = containerItemFromStack(stack)
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{TypeID: typeID, Items: items}); err != nil {
		t.Fatalf("写入方块实体失败：%v", err)
	}
}

// f33ContBlockItems 读取方块实体的槽位内容（缺失时返回空切片）。
func f33ContBlockItems(t *testing.T, instance *Server, x, y, z int) []item.Stack {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取方块实体失败：%v", err)
	}
	items := make([]item.Stack, len(entity.Items))
	for i, slot := range entity.Items {
		items[i] = stackFromContainer(slot)
	}
	return items
}

// f33ContTestPos 在出生点附近清出一块测试场地并返回地面坐标。
func f33ContTestPos(t *testing.T, instance *Server) (int, int, int) {
	t.Helper()
	x, z := 24, 24
	return x, hopperTestPad(t, instance, x, z, 4), z
}

// TestF33ContDoubleChestPartner 验证双箱配对：同一箱子的唯一水平邻居才合并；
// 木桶不参与；一排 3 个箱子时按“双向唯一”近似不合并（gmcs 不维护 chest 的
// facing/type 属性，无法按原版 left/right 选择配对）。
func TestF33ContDoubleChestPartner(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := f33ContTestPos(t, instance)
	placeBlockAt(t, instance, x, y, z, "minecraft:chest")
	placeBlockAt(t, instance, x+1, y, z, "minecraft:chest")

	partner, ok := instance.f33ContDoubleChestPartner(world.DimensionOverworld, [3]int{x, y, z}, "minecraft:chest")
	if !ok || partner != [3]int{x + 1, y, z} {
		t.Fatalf("双箱配对 = %v, %v；want (%d,%d,%d), true", partner, ok, x+1, y, z)
	}
	back, ok := instance.f33ContDoubleChestPartner(world.DimensionOverworld, [3]int{x + 1, y, z}, "minecraft:chest")
	if !ok || back != [3]int{x, y, z} {
		t.Fatalf("反向配对 = %v, %v；want (%d,%d,%d), true", back, ok, x, y, z)
	}

	// 木桶不属于 ChestBlock 家族，不能与箱子合并。
	placeBlockAt(t, instance, x, y, z+1, "minecraft:barrel")
	if _, ok := instance.f33ContDoubleChestPartner(world.DimensionOverworld, [3]int{x, y, z + 1}, "minecraft:barrel"); ok {
		t.Fatal("木桶不应参与双箱合并")
	}

	// 一排 3 个箱子：结束格只能看见中间格，但中间格能看见两端，双向唯一
	// 检查拒绝配对（近似：原版会按 type=left/right 组成两对）。
	placeBlockAt(t, instance, x+2, y, z, "minecraft:chest")
	if _, ok := instance.f33ContDoubleChestPartner(world.DimensionOverworld, [3]int{x, y, z}, "minecraft:chest"); ok {
		t.Fatal("3 连箱不应合并（gmcs 近似要求双向唯一邻居）")
	}
}

// TestF33ContDoubleChestWindowMerges54Slots 验证双箱窗口合并 54 格、槽位顺序
// （主箱 0–26、副箱 27–53）以及写回时分别落盘到两半的方块实体。
func TestF33ContDoubleChestWindowMerges54Slots(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := f33ContTestPos(t, instance)
	placeBlockAt(t, instance, x, y, z, "minecraft:chest")
	placeBlockAt(t, instance, x+1, y, z, "minecraft:chest")

	stone := testStack(t, "minecraft:stone", 3)
	dirt := testStack(t, "minecraft:dirt", 2)
	left := make([]item.Stack, 27)
	left[0] = stone
	right := make([]item.Stack, 27)
	right[2] = dirt
	typeID := f33ContChestTypeID(t, "minecraft:chest")
	f33ContSetBlockItems(t, instance, x, y, z, typeID, left)
	f33ContSetBlockItems(t, instance, x+1, y, z, typeID, right)

	def := instance.containerDefs["minecraft:chest"]
	if def == nil {
		t.Fatal("缺少箱子容器定义")
	}
	if def.DoubleMenuType == 0 {
		t.Fatal("缺少双箱 6 行菜单类型（minecraft:generic_9x6）")
	}
	player := newEntityTestSession(t, instance, "F33DoubleChest", 710)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	instance.openContainer(player, x, y, z, def, "minecraft:chest")
	container := player.connContainer()
	if container == nil {
		t.Fatal("双箱窗口未打开")
	}
	container.mu.Lock()
	doubleChest, slots, pos := container.doubleChest, len(container.slots), container.pos
	gotLeft, gotRight := container.slots[0], container.slots[27+2]
	container.mu.Unlock()
	if !doubleChest || slots != 54 {
		t.Fatalf("双箱窗口 = double:%v slots:%d，want true/54", doubleChest, slots)
	}
	if pos != [3]int{x, y, z} {
		t.Fatalf("双箱主坐标 = %v，want (%d,%d,%d)（坐标排序较小者）", pos, x, y, z)
	}
	if !gotLeft.Equal(stone) || !gotRight.Equal(dirt) {
		t.Fatalf("双箱槽位 = [0]=%+v [29]=%+v，want %+v/%+v", gotLeft, gotRight, stone, dirt)
	}

	// 修改副箱槽位后 flush：必须写回 x+1 的方块实体，主箱保持原内容。
	updated := testStack(t, "minecraft:dirt", 5)
	container.mu.Lock()
	container.slots[27+2] = updated
	container.mu.Unlock()
	instance.flushContainer(container)
	rightItems := f33ContBlockItems(t, instance, x+1, y, z)
	if len(rightItems) <= 2 || !rightItems[2].Equal(updated) {
		t.Fatalf("副箱槽位 2 = %+v，want %+v", rightItems, updated)
	}
	leftItems := f33ContBlockItems(t, instance, x, y, z)
	if len(leftItems) == 0 || !leftItems[0].Equal(stone) {
		t.Fatalf("主箱槽位 0 = %+v，want %+v", leftItems, stone)
	}

	// 关闭窗口后两半的映射键都应删除（否则再次打开会复用旧副本）。
	instance.closeContainer(player, false)
	instance.containerMu.Lock()
	_, leftOpen := instance.containers[containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}]
	_, rightOpen := instance.containers[containerKey{dim: world.DimensionOverworld, x: x + 1, y: y, z: z}]
	instance.containerMu.Unlock()
	if leftOpen || rightOpen {
		t.Fatalf("关闭后双箱映射仍存在：left=%v right=%v", leftOpen, rightOpen)
	}
}

// TestF33ContDoubleTrappedChestPowersBothHalves 验证双陷阱箱打开时两半都向
// 相邻红石供电（原版 CompoundContainer 的查看者计数对两半共享）。
func TestF33ContDoubleTrappedChestPowersBothHalves(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := f33ContTestPos(t, instance)
	placeBlockAt(t, instance, x, y, z, "minecraft:trapped_chest")
	placeBlockAt(t, instance, x+1, y, z, "minecraft:trapped_chest")
	def := instance.containerDefs["minecraft:trapped_chest"]
	if def == nil {
		t.Fatal("缺少陷阱箱容器定义")
	}
	player := newEntityTestSession(t, instance, "F33TrappedDouble", 712)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	instance.openContainer(player, x, y, z, def, "minecraft:trapped_chest")
	if !instance.trappedChestOpen(world.DimensionOverworld, [3]int{x, y, z}) ||
		!instance.trappedChestOpen(world.DimensionOverworld, [3]int{x + 1, y, z}) {
		t.Fatal("双陷阱箱打开后两半都应供电")
	}
	instance.closeContainer(player, false)
	if instance.trappedChestOpen(world.DimensionOverworld, [3]int{x, y, z}) ||
		instance.trappedChestOpen(world.DimensionOverworld, [3]int{x + 1, y, z}) {
		t.Fatal("双陷阱箱关闭后两半都应停止供电")
	}
}

// TestF33ContDoubleChestBreakDropsMergedContents 验证双箱窗口打开时破坏一半：
// 54 格内容全部掉落到被破坏半格中心，两半方块实体都被清除（原版会连带
// 破坏另一半；gmcs 保留另一半空箱子，属近似）。
func TestF33ContDoubleChestBreakDropsMergedContents(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := f33ContTestPos(t, instance)
	placeBlockAt(t, instance, x, y, z, "minecraft:chest")
	placeBlockAt(t, instance, x+1, y, z, "minecraft:chest")
	stone := testStack(t, "minecraft:stone", 3)
	dirt := testStack(t, "minecraft:dirt", 2)
	left := make([]item.Stack, 27)
	left[0] = stone
	right := make([]item.Stack, 27)
	right[0] = dirt
	typeID := f33ContChestTypeID(t, "minecraft:chest")
	f33ContSetBlockItems(t, instance, x, y, z, typeID, left)
	f33ContSetBlockItems(t, instance, x+1, y, z, typeID, right)

	def := instance.containerDefs["minecraft:chest"]
	player := newEntityTestSession(t, instance, "F33DoubleBreak", 713)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	instance.openContainer(player, x, y, z, def, "minecraft:chest")
	if player.connContainer() == nil {
		t.Fatal("双箱窗口未打开")
	}

	instance.destroyContainer(world.DimensionOverworld, nil, x, y, z, def)
	var total int32
	instance.entityMu.Lock()
	for _, entity := range instance.items {
		total += entity.Stack.Count
	}
	instance.entityMu.Unlock()
	if total != stone.Count+dirt.Count {
		t.Fatalf("双箱破坏掉落总数 = %d，want %d", total, stone.Count+dirt.Count)
	}
	if items := f33ContBlockItems(t, instance, x, y, z); len(items) != 0 {
		t.Fatalf("被破坏半箱仍有方块实体：%+v", items)
	}
	if items := f33ContBlockItems(t, instance, x+1, y, z); len(items) != 0 {
		t.Fatalf("双箱另一半的方块实体未清除：%+v", items)
	}
}

// TestF33ContHopperFillsBothHalvesOfDoubleChest 验证漏斗访问双箱时使用合并的
// 54 格：主箱 27 格全满后，漏斗从副箱上方推入的物品落入副箱槽位 0
// （原版 HopperBlockEntity.getContainerAt 对双箱返回合并容器）。
func TestF33ContHopperFillsBothHalvesOfDoubleChest(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := f33ContTestPos(t, instance)
	placeBlockAt(t, instance, x, y, z, "minecraft:chest")
	placeBlockAt(t, instance, x+1, y, z, "minecraft:chest")
	full := make([]item.Stack, 27)
	for i := range full {
		full[i] = testStack(t, "minecraft:stone", 64)
	}
	f33ContSetBlockItems(t, instance, x, y, z, f33ContChestTypeID(t, "minecraft:chest"), full)
	f33ContSetBlockItems(t, instance, x+1, y, z, f33ContChestTypeID(t, "minecraft:chest"), nil)

	dirt := testStack(t, "minecraft:dirt", 1)
	hopper := hopperAt(t, instance, x+1, y+1, z, "down")
	setHopperSlot(hopper, 0, dirt)
	instance.tick()

	right := f33ContBlockItems(t, instance, x+1, y, z)
	if len(right) == 0 || !right[0].Equal(dirt) {
		t.Fatalf("副箱槽位 0 = %+v，want %+v", right, dirt)
	}
	left := f33ContBlockItems(t, instance, x, y, z)
	if len(left) == 0 || !left[0].Equal(full[0]) {
		t.Fatalf("主箱槽位 0 被改动：%+v", left)
	}
}

// TestF33ContHopperSkipsDisabledCrafterSlot 验证漏斗不向合成器禁用槽插入：
// 槽位 0 被禁用时物品进入槽位 1（原版 CrafterBlockEntity.canPlaceItem 对
// 禁用槽位返回 false）。
func TestF33ContHopperSkipsDisabledCrafterSlot(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := f33ContTestPos(t, instance)
	placeBlockAt(t, instance, x, y, z, crafterBlockName)
	if !instance.setCrafterSlotDisabled(world.DimensionOverworld, [3]int{x, y, z}, 0, true) {
		t.Fatal("未设置合成器禁用槽位")
	}
	stone := testStack(t, "minecraft:stone", 1)
	hopper := hopperAt(t, instance, x, y+1, z, "down")
	setHopperSlot(hopper, 0, stone)
	instance.tick()

	items := f33ContBlockItems(t, instance, x, y, z)
	if len(items) < 2 {
		t.Fatalf("合成器方块实体槽位 = %d，want >= 2", len(items))
	}
	if !items[0].IsEmpty() {
		t.Fatalf("禁用槽位 0 被插入：%+v", items[0])
	}
	if !items[1].Equal(stone) {
		t.Fatalf("槽位 1 = %+v，want %+v", items[1], stone)
	}
}

// TestF33ContMerchantQuickMoveAndHotbarSwap 验证交易窗口的 Shift 快速移动分支
// 与数字键交换槽位映射（原版 MerchantMenu#quickMoveStack：结果槽专用、输入槽
// → 玩家、玩家主背包 ↔ 快捷栏；玩家槽位不受交易输入 CanPlace 限制）。
func TestF33ContMerchantQuickMoveAndHotbarSwap(t *testing.T) {
	backing := merchantSlotBacking{}
	working := make([]item.Stack, merchantSlotCount+36)

	steps := quickMoveSteps(backing, working, merchantInputSlotA)
	if len(steps) != 1 || steps[0].start != merchantSlotCount || steps[0].end != merchantSlotCount+36 || steps[0].reverse {
		t.Fatalf("输入槽快速移动 = %+v，want [%d,%d) 正向", steps, merchantSlotCount, merchantSlotCount+36)
	}
	steps = quickMoveSteps(backing, working, merchantSlotCount)
	if len(steps) != 1 || steps[0].start != merchantSlotCount+27 || steps[0].end != merchantSlotCount+36 || steps[0].reverse {
		t.Fatalf("主背包快速移动 = %+v，want [%d,%d) 正向", steps, merchantSlotCount+27, merchantSlotCount+36)
	}
	steps = quickMoveSteps(backing, working, merchantSlotCount+27)
	if len(steps) != 1 || steps[0].start != merchantSlotCount || steps[0].end != merchantSlotCount+27 || steps[0].reverse {
		t.Fatalf("快捷栏快速移动 = %+v，want [%d,%d) 正向", steps, merchantSlotCount, merchantSlotCount+27)
	}
	if steps := quickMoveSteps(backing, working, merchantResultSlot); len(steps) != 0 {
		t.Fatalf("结果槽应走专用路径，得到 %+v", steps)
	}
	if got := swapHotbarIndex(backing, 4); got != merchantSlotCount+27+4 {
		t.Fatalf("数字键交换槽位 = %d，want %d", got, merchantSlotCount+27+4)
	}
	// 玩家槽位必须允许放入（CanPlace 只约束两个交易输入槽）。
	if !canPlaceInto(backing, merchantSlotCount, testStack(t, "minecraft:stone", 1)) {
		t.Fatal("交易窗口的玩家背包槽位不应被交易输入限制")
	}
}

// TestF33ContShulkerWindowPlayerSlotsAllowShulkerItem 验证潜影盒窗口的槽位
// 边界：嵌套限制只作用于潜影盒自身的 27 个槽位，玩家背包槽位仍可接收
// 潜影盒物品（原版 Slot.mayPlace 只约束对应菜单槽位）。
func TestF33ContShulkerWindowPlayerSlotsAllowShulkerItem(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := f33ContTestPos(t, instance)
	placeBlockAt(t, instance, x, y, z, "minecraft:shulker_box")
	def := instance.containerDefs["minecraft:shulker_box"]
	if def == nil {
		t.Fatal("缺少潜影盒容器定义")
	}
	player := newEntityTestSession(t, instance, "F33ShulkerSlots", 714)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+0.5, 0, 0)
	instance.openContainer(player, x, y, z, def, "minecraft:shulker_box")
	container := player.connContainer()
	if container == nil {
		t.Fatal("潜影盒窗口未打开")
	}
	backing := containerSlotBacking{server: instance, player: player, container: container}
	shulker := testStack(t, "minecraft:shulker_box", 1)
	if backing.CanPlace(0, shulker) {
		t.Fatal("潜影盒自身槽位应拒绝嵌套潜影盒")
	}
	if !backing.CanPlace(len(container.slots), shulker) {
		t.Fatal("玩家背包槽位不应受潜影盒嵌套限制")
	}
	instance.closeContainer(player, false)
}

// TestF33ContPickupAllSkipsResultSlots 验证双击收集不会把服务端动态计算的
// 结果槽（此处为熔炉产物槽）算进光标：结果槽 Supported=false，只能由专用
// 结果槽点击路径结算，否则光标会凭空多出产物。
func TestF33ContPickupAllSkipsResultSlots(t *testing.T) {
	instance := newHopperTestServer(t)
	player := newEntityTestSession(t, instance, "F33PickupAll", 711)
	state := &furnaceState{}
	state.slots[0] = testStack(t, "minecraft:stone", 6)
	state.slots[2] = testStack(t, "minecraft:stone", 4)
	backing := furnaceSlotBacking{player: player, state: state}
	working := make([]item.Stack, backing.SlotCount())
	for i := range working {
		working[i] = backing.Get(i)
	}
	working[3] = testStack(t, "minecraft:stone", 5)
	cursor := testStack(t, "minecraft:stone", 10)
	click := protocol.ContainerClick{Slot: 3, Mode: protocol.ClickModePickupAll, MouseButton: 0}
	cursor = instance.applyContainerClick(player, backing, working, cursor, click)
	if cursor.Count != 21 {
		t.Fatalf("双击收集后光标 = %d，want 21（结果槽 4 个不应被收集）", cursor.Count)
	}
	if working[2].Count != 4 {
		t.Fatalf("结果槽被双击收集清空：%+v", working[2])
	}
}
