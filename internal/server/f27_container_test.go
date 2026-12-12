//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// f27ContBlockItems 读取方块实体的槽位内容（缺失方块实体时返回空切片）。
func f27ContBlockItems(t *testing.T, instance *Server, x, y, z int) []item.Stack {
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

// f27ContSetBlockItems 以给定方块实体类型写入槽位内容。
func f27ContSetBlockItems(t *testing.T, instance *Server, x, y, z int, typeID int32, items []world.ContainerItem) {
	t.Helper()
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{TypeID: typeID, Items: items}); err != nil {
		t.Fatalf("写入方块实体失败：%v", err)
	}
}

// f27ContLecternBook 返回讲台方块实体中的书；无书时返回空堆栈。
func f27ContLecternBook(t *testing.T, instance *Server, x, y, z int) item.Stack {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取讲台方块实体失败：%v", err)
	}
	if len(entity.Items) == 0 {
		return item.Empty()
	}
	return stackFromContainer(entity.Items[0])
}

// f27ContLecternHasBook 返回讲台方块状态的 has_book 值。
func f27ContLecternHasBook(t *testing.T, instance *Server, x, y, z int) bool {
	t.Helper()
	hasBook, ok := registry.LecternStateHasBook(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatal("缺少讲台方块状态")
	}
	return hasBook
}

// TestF27ContHopperIgnoresBeacon 验证漏斗不能向信标支付槽插入，也不能从
// 支付槽抽取（原版 BeaconBlockEntity 不是 Container；信标只登记容器定义
// 以复用窗口/持久化路径）。
func TestF27ContHopperIgnoresBeacon(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 12, 90
	groundY := hopperTestPad(t, instance, x, z, 5)
	beaconY := groundY + 2
	placeBlockAt(t, instance, x, beaconY, z, beaconBlockName)
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", beaconBlockName)
	if !ok {
		t.Fatal("缺少信标方块实体类型")
	}
	payment := testStack(t, "minecraft:diamond", 1)
	f27ContSetBlockItems(t, instance, x, beaconY, z, typeID, []world.ContainerItem{containerItemFromStack(payment)})

	// 上方漏斗不能把支付物品插入信标。
	above := hopperAt(t, instance, x, beaconY+1, z, "down")
	setHopperSlot(above, 0, testStack(t, "minecraft:iron_ingot", 1))
	for i := 0; i < hopperMoveItemSpeed*2; i++ {
		instance.tickHopper(above)
	}
	if held := hopperSlotAt(above, 0); held.IsEmpty() {
		t.Fatal("漏斗向信标插入了物品，原版信标不接受漏斗插入")
	}
	items := f27ContBlockItems(t, instance, x, beaconY, z)
	if len(items) == 0 || items[0].ItemID != payment.ItemID || items[0].Count != payment.Count {
		t.Fatalf("信标支付槽被漏斗改动：%+v", items)
	}

	// 下方漏斗不能从信标支付槽抽取。
	below := hopperAt(t, instance, x, beaconY-1, z, "down")
	for i := 0; i < hopperMoveItemSpeed*2; i++ {
		instance.tickHopper(below)
	}
	if held := hopperSlotAt(below, 0); !held.IsEmpty() {
		t.Fatalf("漏斗从信标抽出了物品：%+v", held)
	}
	items = f27ContBlockItems(t, instance, x, beaconY, z)
	if len(items) == 0 || items[0].ItemID != payment.ItemID || items[0].Count != payment.Count {
		t.Fatalf("信标支付槽被漏斗抽取：%+v", items)
	}
}

// TestF27ContCrafterHopperInsertsInputSlotsOnly 验证漏斗只能向合成器的 9 个
// 输入槽插入，不能插入/抽取输出槽（原版 CrafterBlockEntity 的漏斗面只暴露
// 输入槽，canTakeItemThroughFace 恒 false）。
func TestF27ContCrafterHopperInsertsInputSlotsOnly(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 110
	groundY := hopperTestPad(t, instance, x, z, 4)
	crafterY := groundY + 1
	placeBlockAt(t, instance, x, crafterY, z, crafterBlockName)

	output := testStack(t, "minecraft:diamond", 1)
	seed := make([]world.ContainerItem, crafterSlots)
	seed[crafterOutputSlot] = containerItemFromStack(output)
	f27ContSetBlockItems(t, instance, x, crafterY, z, crafterBlockEntityTypeID(), seed)

	hopper := hopperAt(t, instance, x, crafterY+1, z, "down")
	stone := testStack(t, "minecraft:stone", 2)
	setHopperSlot(hopper, 0, stone)
	if got := instance.tickHopper(hopper); got != hopperTickChanged {
		t.Fatalf("漏斗向合成器插入的 tick 结果 = %v, want hopperTickChanged", got)
	}
	if held := hopperSlotAt(hopper, 0); held.ItemID != stone.ItemID || held.Count != 1 {
		t.Fatalf("漏斗剩余 = %+v, want 1 个石头", held)
	}
	items := f27ContBlockItems(t, instance, x, crafterY, z)
	if len(items) <= crafterOutputSlot {
		t.Fatalf("合成器方块实体只有 %d 个槽位，want %d", len(items), crafterSlots)
	}
	if items[0].ItemID != stone.ItemID || items[0].Count != 1 {
		t.Fatalf("合成器输入槽 = %+v, want 槽 0 为 1 个石头", items[0])
	}
	if items[crafterOutputSlot].ItemID != output.ItemID || items[crafterOutputSlot].Count != output.Count {
		t.Fatalf("合成器输出槽被漏斗改动：%+v", items[crafterOutputSlot])
	}

	// 下方漏斗既不能抽输入槽，也不能抽输出槽。
	below := hopperAt(t, instance, x, crafterY-1, z, "down")
	for i := 0; i < hopperMoveItemSpeed*2; i++ {
		instance.tickHopper(below)
	}
	if held := hopperSlotAt(below, 0); !held.IsEmpty() {
		t.Fatalf("漏斗从合成器抽出了物品：%+v", held)
	}
	items = f27ContBlockItems(t, instance, x, crafterY, z)
	if len(items) <= crafterOutputSlot {
		t.Fatalf("合成器方块实体只有 %d 个槽位，want %d", len(items), crafterSlots)
	}
	if items[0].ItemID != stone.ItemID || items[0].Count != 1 {
		t.Fatalf("合成器输入槽被漏斗抽取：%+v", items[0])
	}
	if items[crafterOutputSlot].ItemID != output.ItemID || items[crafterOutputSlot].Count != output.Count {
		t.Fatalf("合成器输出槽被漏斗抽取：%+v", items[crafterOutputSlot])
	}
}

// TestF27ContShulkerBoxRejectsNestedShulker 验证潜影盒不能收纳潜影盒：
// 漏斗插入与窗口放入都拒绝嵌套，普通物品仍可放入。
func TestF27ContShulkerBoxRejectsNestedShulker(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 130
	groundY := hopperTestPad(t, instance, x, z, 4)
	shulkerY := groundY + 1
	placeBlockAt(t, instance, x, shulkerY, z, "minecraft:shulker_box")
	hopper := hopperAt(t, instance, x, shulkerY+1, z, "down")

	nested := testStack(t, "minecraft:shulker_box", 1)
	setHopperSlot(hopper, 0, nested)
	instance.tickHopper(hopper)
	if held := hopperSlotAt(hopper, 0); held.IsEmpty() {
		t.Fatal("漏斗把潜影盒放进了潜影盒，原版拒绝嵌套")
	}
	if items := f27ContBlockItems(t, instance, x, shulkerY, z); len(items) > 0 && !items[0].IsEmpty() {
		t.Fatalf("潜影盒方块实体出现嵌套物品：%+v", items[0])
	}

	stone := testStack(t, "minecraft:stone", 1)
	setHopperSlot(hopper, 0, stone)
	if got := instance.tickHopper(hopper); got != hopperTickChanged {
		t.Fatalf("漏斗向潜影盒插入普通物品的 tick 结果 = %v, want hopperTickChanged", got)
	}
	items := f27ContBlockItems(t, instance, x, shulkerY, z)
	if len(items) == 0 || items[0].ItemID != stone.ItemID || items[0].Count != 1 {
		t.Fatalf("潜影盒内容 = %+v, want 1 个石头", items)
	}

	def := instance.containerDefs["minecraft:shulker_box"]
	if def == nil {
		t.Fatal("缺少潜影盒容器定义")
	}
	backing := containerSlotBacking{container: &containerState{def: def}}
	if backing.CanPlace(0, nested) {
		t.Fatal("潜影盒窗口接受嵌套潜影盒，原版拒绝嵌套")
	}
	if !backing.CanPlace(0, stone) {
		t.Fatal("潜影盒窗口拒绝普通物品")
	}
}

// TestF27ContChestMinecartHopperKeepsOpenWindow 验证箱子矿车窗口打开时，
// 漏斗搬运写入窗口权威槽位并在关闭时保留，不会被关闭写回的旧副本覆盖。
func TestF27ContChestMinecartHopperKeepsOpenWindow(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 150
	groundY := hopperTestPad(t, instance, x, z, 4)
	cart := addTestMinecart(t, instance, x, groundY+1, z, "minecraft:chest_minecart")

	player := &session{server: instance, name: "F27ContChestMinecart", writer: io.Discard}
	storage := append([]item.Stack(nil), cart.Storage...)
	container := instance.registerEntityViewer(world.DimensionOverworld, cart.ID, &containerDef{Slots: len(storage)}, storage, nil, cart, player)
	player.setConnContainer(container)

	hopper := hopperAt(t, instance, x, groundY+2, z, "down")
	stone := testStack(t, "minecraft:stone", 1)
	setHopperSlot(hopper, 0, stone)
	if got := instance.tickHopper(hopper); got != hopperTickChanged {
		t.Fatalf("漏斗向箱子矿车插入的 tick 结果 = %v, want hopperTickChanged", got)
	}
	container.mu.Lock()
	windowStack := container.slots[0]
	container.mu.Unlock()
	if windowStack.ItemID != stone.ItemID || windowStack.Count != 1 {
		t.Fatalf("打开中的箱子矿车窗口槽位 = %+v, want 1 个石头", windowStack)
	}
	instance.entityMu.Lock()
	vehicleStack := cart.Storage[0]
	instance.entityMu.Unlock()
	if vehicleStack.ItemID != stone.ItemID || vehicleStack.Count != 1 {
		t.Fatalf("箱子矿车库存 = %+v, want 1 个石头", vehicleStack)
	}

	instance.closeContainer(player, false)
	instance.entityMu.Lock()
	closedStack := cart.Storage[0]
	instance.entityMu.Unlock()
	if closedStack.ItemID != stone.ItemID || closedStack.Count != 1 {
		t.Fatalf("关闭窗口后箱子矿车库存 = %+v, want 漏斗搬入的 1 个石头", closedStack)
	}
}

// TestF27ContLecternHopperSyncsOpenWindow 验证讲台阅读窗口打开时，漏斗取出
// 或放回书都会同步窗口副本；关闭窗口不会把旧书重复写回。
func TestF27ContLecternHopperSyncsOpenWindow(t *testing.T) {
	instance := newHopperTestServer(t)
	x, z := 8, 170
	groundY := hopperTestPad(t, instance, x, z, 5)
	lecternY := groundY + 1
	state := placeBlockAt(t, instance, x, lecternY, z, lecternBlockName)
	withBook, ok := registry.LecternStateWithBook(state, true)
	if !ok {
		t.Fatal("缺少讲台 has_book 方块状态")
	}
	if !instance.testWorld().SetBlock(x, lecternY, z, withBook) {
		t.Fatal("设置讲台 has_book 状态失败")
	}
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", lecternBlockName)
	if !ok {
		t.Fatal("缺少讲台方块实体类型")
	}
	book := testStack(t, "minecraft:written_book", 1)
	f27ContSetBlockItems(t, instance, x, lecternY, z, typeID, []world.ContainerItem{containerItemFromStack(book)})

	player := &session{server: instance, name: "F27ContLectern", writer: io.Discard}
	players := []*session{player}
	instance.playersSnap.Store(&players)
	instance.openLectern(player, x, lecternY, z)
	lectern := player.getLectern()
	if lectern == nil {
		t.Fatal("打开讲台窗口失败")
	}

	// 下方漏斗抽出书：打开中的窗口副本必须同步为空。
	below := hopperAt(t, instance, x, lecternY-1, z, "down")
	for i := 0; i < hopperMoveItemSpeed*4 && hopperSlotAt(below, 0).IsEmpty(); i++ {
		instance.tickHopper(below)
	}
	if got := hopperSlotAt(below, 0); got.ItemID != book.ItemID || got.Count != 1 {
		t.Fatalf("漏斗应从讲台抽出 1 本成书，实际 = %+v", got)
	}
	if got := lectern.bookStack(); !got.IsEmpty() {
		t.Fatalf("打开中的讲台窗口仍保留被抽出的书：%+v", got)
	}
	if got := f27ContLecternBook(t, instance, x, lecternY, z); !got.IsEmpty() {
		t.Fatalf("讲台方块实体仍保留被抽出的书：%+v", got)
	}
	if f27ContLecternHasBook(t, instance, x, lecternY, z) {
		t.Fatal("抽书后讲台 has_book = true, want false")
	}
	// 模拟书已随下方漏斗离开：清空该槽位，避免同一本书同时存在于两处。
	setHopperSlot(below, 0, item.Empty())

	// 侧面漏斗把书放回讲台：窗口副本同步为有书。
	side := hopperAt(t, instance, x+1, lecternY, z, "west")
	setHopperSlot(side, 0, book)
	if got := instance.tickHopper(side); got != hopperTickChanged {
		t.Fatalf("漏斗向讲台插书的 tick 结果 = %v, want hopperTickChanged", got)
	}
	if got := lectern.bookStack(); got.ItemID != book.ItemID || got.Count != 1 {
		t.Fatalf("打开中的讲台窗口未同步漏斗插入的书：%+v", got)
	}
	if !f27ContLecternHasBook(t, instance, x, lecternY, z) {
		t.Fatal("插书后讲台 has_book = false, want true")
	}

	instance.closeLectern(player, false)
	if got := f27ContLecternBook(t, instance, x, lecternY, z); got.ItemID != book.ItemID || got.Count != 1 {
		t.Fatalf("关闭讲台后方块实体内容 = %+v, want 1 本成书", got)
	}
}
