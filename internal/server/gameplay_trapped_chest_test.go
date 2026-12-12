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

// 陷阱箱（minecraft:trapped_chest）的比较器行为。
//
// 对照的原版行为（1.21.11）：TrappedChestBlockEntity 继承 ChestBlockEntity，
// 比较器读取走 AbstractContainerMenu.getRedstoneSignalFromContainer，
//   signal = floor(Σ(数量 / min(64, 物品堆叠上限)) / 槽位数 × 14) + (非空 ? 1 : 0)
// 因此陷阱箱的比较器输出与同内容的普通箱子完全相同（27 槽）。
//
// 容易混淆的是陷阱箱“被打开时向相邻方块供电”（TrappedChestBlock.getSignal
// 返回打开人数）——那是方块自身的红石发射值，不改变比较器输出；本文件断言
// 打开/关闭窗口不会改变比较器读取的填充度信号。
//
// 陷阱箱打开时向相邻方块/红石供电由 containers.go 的 updateTrappedChestSignal
// 在观察者数量变化时触发（已由 TestF22ContTrappedChestOpenPowersNeighbors 覆盖）；
// 未实现双箱（type=left/right）合并库存，因此双陷阱箱的比较器读数未对拍。

const (
	trappedChestBlockName = "minecraft:trapped_chest"
	plainChestBlockName   = "minecraft:chest"
)

// trappedChestContainerDef 返回箱子的容器定义（陷阱箱与箱子共用 27 槽菜单）。
func trappedChestContainerDef(t *testing.T, instance *Server, blockName string) *containerDef {
	t.Helper()
	def := instance.containerDefs[blockName]
	if def == nil {
		t.Fatalf("%s 缺少容器定义（注册表数据缺失）", blockName)
	}
	return def
}

// seedChestContents 把内容写入箱子方块实体（等价于打开前的世界状态）。
func seedChestContents(t *testing.T, instance *Server, blockName string, x, y, z int, contents []item.Stack) {
	t.Helper()
	def := trappedChestContainerDef(t, instance, blockName)
	items := make([]world.ContainerItem, def.Slots)
	for i, stack := range contents {
		if i >= len(items) {
			break
		}
		items[i] = containerItemFromStack(stack)
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: def.BlockEntityTypeID,
		Items:  items,
	}); err != nil {
		t.Fatalf("写入 %s 方块实体失败：%v", blockName, err)
	}
}

// chestSlotStacks 返回 slots 个槽位、每槽 count 个 itemName 的内容。
func chestSlotStacks(t *testing.T, itemName string, count int32, slots int) []item.Stack {
	t.Helper()
	id, err := registry.ItemID(itemName)
	if err != nil {
		t.Fatalf("缺少物品 %s：%v", itemName, err)
	}
	stacks := make([]item.Stack, slots)
	for i := range stacks {
		stacks[i] = item.Stack{ItemID: id, Count: count}
	}
	return stacks
}

// comparatorReadingEastChest 在容器西侧放置朝东的比较器（facing=east 表示
// 输入侧在东侧，即容器本身），返回比较器坐标。
func comparatorReadingEastChest(t *testing.T, instance *Server, x, y, z int) [3]int {
	t.Helper()
	comparatorPos := [3]int{x - 1, y, z}
	placeState(t, instance, comparatorPos[0], comparatorPos[1], comparatorPos[2], comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	return comparatorPos
}

// comparatorSignalAt 返回指定位置比较器的输出强度。
func comparatorSignalAt(t *testing.T, instance *Server, pos [3]int) int {
	t.Helper()
	w := instance.testWorld()
	return instance.comparatorOutputSignal(w, pos, w.BlockAt(pos[0], pos[1], pos[2]))
}

// containerItemsFromEntity 按 openContainer 的载入方式从方块实体读取 def.Slots
// 个槽位（未写入过的槽位为空）。
func containerItemsFromEntity(t *testing.T, instance *Server, x, y, z int, def *containerDef) []item.Stack {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取方块实体失败：%v", err)
	}
	items := make([]item.Stack, def.Slots)
	for i := 0; i < def.Slots && i < len(entity.Items); i++ {
		if !entity.Items[i].IsEmpty() {
			items[i] = stackFromContainer(entity.Items[i])
		}
	}
	return items
}

// trappedChestFillCase 是一组容器内容与其比较器输出（27 槽、按原版填充度公式）。
type trappedChestFillCase struct {
	name     string
	contents []item.Stack
	want     int
}

// trappedChestFillCases 返回覆盖填充度公式边界的内容集合：
// 空、单物品、1/2/14/27 个满堆、按物品堆叠上限（16）归一化、部分堆与混合。
func trappedChestFillCases(t *testing.T) []trappedChestFillCase {
	t.Helper()
	mixed := chestSlotStacks(t, "minecraft:stone", 64, 7)
	mixed = append(mixed, chestSlotStacks(t, "minecraft:snowball", 1, 1)...)
	return []trappedChestFillCase{
		{name: "空容器", contents: nil, want: 0},
		{name: "单物品", contents: chestSlotStacks(t, "minecraft:stone", 1, 1), want: 1},
		{name: "1 个满堆", contents: chestSlotStacks(t, "minecraft:stone", 64, 1), want: 1},
		{name: "2 个满堆", contents: chestSlotStacks(t, "minecraft:stone", 64, 2), want: 2},
		{name: "14 个满堆", contents: chestSlotStacks(t, "minecraft:stone", 64, 14), want: 8},
		{name: "满容器", contents: chestSlotStacks(t, "minecraft:stone", 64, 27), want: 15},
		{name: "满容器（16 堆叠上限）", contents: chestSlotStacks(t, "minecraft:snowball", 16, 27), want: 15},
		{name: "8 槽 8 份石头", contents: chestSlotStacks(t, "minecraft:stone", 8, 8), want: 1},
		{name: "8 槽 8 份雪球", contents: chestSlotStacks(t, "minecraft:snowball", 8, 8), want: 3},
		{name: "混合部分堆", contents: mixed, want: 4},
	}
}

// TestTrappedChestComparatorOutputTracksFill 验证陷阱箱比较器输出按原版填充度
// 公式计算（含物品堆叠上限归一化与 floor 截断），且比较器的 powered/发射值随之
// 变化（满箱时向输出侧发射 15，清空后归零）。
func TestTrappedChestComparatorOutputTracksFill(t *testing.T) {
	instance := newHopperTestServer(t)
	y, z := 100, 10
	for i, tc := range trappedChestFillCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			x := 10 + 4*i
			clearRedstoneArea(instance, x-1, y, z, 4, 1, 1)
			placeBlockAt(t, instance, x, y, z, trappedChestBlockName)
			comparatorPos := comparatorReadingEastChest(t, instance, x, y, z)
			seedChestContents(t, instance, trappedChestBlockName, x, y, z, tc.contents)

			if got := comparatorSignalAt(t, instance, comparatorPos); got != tc.want {
				t.Fatalf("陷阱箱（%s）比较器输出 = %d, want %d", tc.name, got, tc.want)
			}
		})
	}

	// 输出侧链路：满箱 → 比较器通电并向东发射 15；清空 → 断电归零。
	x, outZ := 10, 40
	clearRedstoneArea(instance, x-1, y, outZ, 4, 1, 1)
	placeBlockAt(t, instance, x, y, outZ, trappedChestBlockName)
	comparatorPos := comparatorReadingEastChest(t, instance, x, y, outZ)
	seedChestContents(t, instance, trappedChestBlockName, x, y, outZ,
		chestSlotStacks(t, "minecraft:stone", 64, 27))
	instance.updateRedstoneAround(world.DimensionOverworld, x, y, outZ)
	for i := 0; i < comparatorDelayTicks; i++ {
		instance.tick()
	}
	instance.updateRedstoneAround(world.DimensionOverworld, x, y, outZ)
	if _, props := blockProps(t, instance, comparatorPos[0], comparatorPos[1], comparatorPos[2]); props["powered"] != "true" {
		t.Fatalf("满陷阱箱旁比较器 powered = %s, want true", props["powered"])
	}
	if got := instance.emittedSignal(instance.testWorld(), comparatorPos, "east"); got != 15 {
		t.Fatalf("满陷阱箱比较器向东发射 = %d, want 15", got)
	}

	seedChestContents(t, instance, trappedChestBlockName, x, y, outZ, nil)
	instance.updateRedstoneAround(world.DimensionOverworld, x, y, outZ)
	for i := 0; i < comparatorDelayTicks; i++ {
		instance.tick()
	}
	instance.updateRedstoneAround(world.DimensionOverworld, x, y, outZ)
	if _, props := blockProps(t, instance, comparatorPos[0], comparatorPos[1], comparatorPos[2]); props["powered"] != "false" {
		t.Fatalf("空陷阱箱旁比较器 powered = %s, want false", props["powered"])
	}
	if got := instance.emittedSignal(instance.testWorld(), comparatorPos, "east"); got != 0 {
		t.Fatalf("空陷阱箱比较器向东发射 = %d, want 0", got)
	}
}

// TestTrappedChestComparatorMatchesChest 验证同内容的陷阱箱与普通箱子给出完全
// 相同的比较器输出（两者共用同一容器读取逻辑），且都等于原版填充度信号。
func TestTrappedChestComparatorMatchesChest(t *testing.T) {
	instance := newHopperTestServer(t)
	y, z := 100, 20
	for i, tc := range trappedChestFillCases(t) {
		t.Run(tc.name, func(t *testing.T) {
			chestX := 10 + 8*i
			trappedX := chestX + 4
			clearRedstoneArea(instance, chestX-1, y, z, 8, 1, 1)

			placeBlockAt(t, instance, chestX, y, z, plainChestBlockName)
			chestComparator := comparatorReadingEastChest(t, instance, chestX, y, z)
			seedChestContents(t, instance, plainChestBlockName, chestX, y, z, tc.contents)

			placeBlockAt(t, instance, trappedX, y, z, trappedChestBlockName)
			trappedComparator := comparatorReadingEastChest(t, instance, trappedX, y, z)
			seedChestContents(t, instance, trappedChestBlockName, trappedX, y, z, tc.contents)

			chestSignal := comparatorSignalAt(t, instance, chestComparator)
			trappedSignal := comparatorSignalAt(t, instance, trappedComparator)
			if chestSignal != tc.want {
				t.Fatalf("普通箱子（%s）比较器输出 = %d, want %d", tc.name, chestSignal, tc.want)
			}
			if trappedSignal != chestSignal {
				t.Fatalf("陷阱箱（%s）比较器输出 = %d, 普通箱子 = %d（应相同）", tc.name, trappedSignal, chestSignal)
			}
		})
	}

	// 容器定义层面同样共用：同槽位数、同菜单类型。
	chestDef := trappedChestContainerDef(t, instance, plainChestBlockName)
	trappedDef := trappedChestContainerDef(t, instance, trappedChestBlockName)
	if chestDef.Slots != trappedDef.Slots {
		t.Fatalf("槽位数：普通箱子 %d, 陷阱箱 %d, want 相同", chestDef.Slots, trappedDef.Slots)
	}
	if chestDef.MenuType != trappedDef.MenuType {
		t.Fatalf("菜单类型：普通箱子 %d, 陷阱箱 %d, want 相同", chestDef.MenuType, trappedDef.MenuType)
	}
}

// TestTrappedChestComparatorUnaffectedByOpenWindow 验证陷阱箱窗口被打开/关闭不
// 改变比较器输出：打开期间读取的是同一份槽位状态（窗口内改动立即反映到比较器），
// 关闭时写回方块实体后输出不变。
func TestTrappedChestComparatorUnaffectedByOpenWindow(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 10, 100, 30
	clearRedstoneArea(instance, x-1, y, z, 4, 1, 1)
	placeBlockAt(t, instance, x, y, z, trappedChestBlockName)
	comparatorPos := comparatorReadingEastChest(t, instance, x, y, z)
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("缺少物品 minecraft:stone：%v", err)
	}
	seedChestContents(t, instance, trappedChestBlockName, x, y, z,
		chestSlotStacks(t, "minecraft:stone", 64, 2))
	closedSignal := comparatorSignalAt(t, instance, comparatorPos)
	if closedSignal != 2 {
		t.Fatalf("未打开时比较器输出 = %d, want 2", closedSignal)
	}

	// 以 openContainer 相同的方式登记窗口：从方块实体载入 27 个槽位。
	def := trappedChestContainerDef(t, instance, trappedChestBlockName)
	player := &session{server: instance, name: "TrappedChestViewer", writer: io.Discard}
	container := instance.registerViewer(world.DimensionOverworld, x, y, z, def,
		containerItemsFromEntity(t, instance, x, y, z, def), player)
	player.setConnContainer(container)

	if got := comparatorSignalAt(t, instance, comparatorPos); got != closedSignal {
		t.Fatalf("打开陷阱箱后比较器输出 = %d, want %d（打开状态不影响读数）", got, closedSignal)
	}

	// 窗口内的槽位是权威状态：把 27 个槽位全部填满 → 满容器 → 信号 15。
	container.mu.Lock()
	for i := range container.slots {
		container.slots[i] = item.Stack{ItemID: stoneID, Count: 64}
	}
	container.mu.Unlock()
	if got := comparatorSignalAt(t, instance, comparatorPos); got != 15 {
		t.Fatalf("窗口内填满容器后比较器输出 = %d, want 15", got)
	}

	// 关闭窗口把内容写回方块实体：读数不变。
	instance.closeContainer(player, false)
	if got := comparatorSignalAt(t, instance, comparatorPos); got != 15 {
		t.Fatalf("关闭窗口后比较器输出 = %d, want 15（写回方块实体后不变）", got)
	}
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取陷阱箱方块实体失败：%v", err)
	}
	filled := 0
	for _, slot := range entity.Items {
		if !slot.IsEmpty() {
			filled++
		}
	}
	if filled != 27 {
		t.Fatalf("关闭窗口后方块实体非空槽位 = %d, want 27", filled)
	}
}

// TestTrappedChestOpenEmitsRedstone 验证陷阱箱被打开时向相邻红石输出 15，
// 关闭后归零；普通箱子打开不输出。比较器输出由填充度路径处理，不受影响。
func TestTrappedChestOpenEmitsRedstone(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 10, 100, 50
	clearRedstoneArea(instance, x-1, y, z, 4, 1, 1)
	placeBlockAt(t, instance, x, y, z, trappedChestBlockName)
	def := trappedChestContainerDef(t, instance, trappedChestBlockName)
	player := &session{server: instance, name: "TrappedChestSignal", writer: io.Discard}
	pos := [3]int{x, y, z}
	w := instance.testWorld()
	if got := instance.blockOwnSignal(w, pos, w.BlockAt(x, y, z), "east"); got != 0 {
		t.Fatalf("关闭的陷阱箱红石输出 = %d, want 0", got)
	}
	container := instance.registerViewer(world.DimensionOverworld, x, y, z, def,
		containerItemsFromEntity(t, instance, x, y, z, def), player)
	player.setConnContainer(container)
	if got := instance.blockOwnSignal(w, pos, w.BlockAt(x, y, z), "east"); got != 15 {
		t.Fatalf("打开的陷阱箱红石输出 = %d, want 15", got)
	}
	instance.closeContainer(player, false)
	if got := instance.blockOwnSignal(w, pos, w.BlockAt(x, y, z), "east"); got != 0 {
		t.Fatalf("关闭后的陷阱箱红石输出 = %d, want 0", got)
	}

	// 普通箱子打开时不输出。
	px, py, pz := 20, 100, 50
	clearRedstoneArea(instance, px-1, py, pz, 4, 1, 1)
	placeBlockAt(t, instance, px, py, pz, plainChestBlockName)
	plainDef := trappedChestContainerDef(t, instance, plainChestBlockName)
	plainPlayer := &session{server: instance, name: "PlainChestSignal", writer: io.Discard}
	plain := instance.registerViewer(world.DimensionOverworld, px, py, pz, plainDef,
		containerItemsFromEntity(t, instance, px, py, pz, plainDef), plainPlayer)
	plainPlayer.setConnContainer(plain)
	if got := instance.blockOwnSignal(w, [3]int{px, py, pz}, w.BlockAt(px, py, pz), "east"); got != 0 {
		t.Fatalf("普通箱子打开时红石输出 = %d, want 0", got)
	}
	instance.closeContainer(plainPlayer, false)
}
