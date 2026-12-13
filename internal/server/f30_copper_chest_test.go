//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F30 铜箱子（minecraft:copper_chest 及 7 个氧化/打蜡变体）的 5 个独立
// 容器行为：
//   - 右键打开 27 格容器；
//   - 比较器按容器填充度输出；
//   - 漏斗从任意面插入/抽取；
//   - 铜傀儡从铜箱子取物；
//   - 氧化/打蜡转换保留库存与已打开窗口。
//
// 1.21.11 反编译依据：CopperChestBlock 继承 ChestBlock，构造函数传入
// BlockEntityType.CHEST；注册表没有独立的 copper_chest 方块实体类型，
// 因此 8 个变体共用 ChestBlockEntity、27 个槽位与 generic_9x3 菜单。
// CopperChestBlock.shouldChangedStateKeepBlockEntity 对 COPPER_CHESTS 标签
// 返回 true，氧化/打蜡只替换方块状态、不重建方块实体。

// f30CopperChestPlace 放置指定铜箱子变体并写入 27 格方块实体；返回该变体
// 在容器表中的定义。
func f30CopperChestPlace(t *testing.T, instance *Server, name string,
	x, y, z int, stacks []item.Stack) *containerDef {
	t.Helper()
	def, ok := instance.containerDefs[name]
	if !ok {
		t.Fatalf("容器表缺少铜箱子变体 %s", name)
	}
	if def.Slots != copperChestSlots {
		t.Fatalf("%s 槽位数 = %d, want %d", name, def.Slots, copperChestSlots)
	}
	state, ok := registry.BlockStateIDs[name]
	if !ok {
		t.Fatalf("注册表缺少方块状态 %s", name)
	}
	gameWorld := instance.testWorld()
	if !gameWorld.SetBlock(x, y, z, state) {
		t.Fatalf("放置 %s 失败 (%d,%d,%d)", name, x, y, z)
	}
	items := make([]world.ContainerItem, def.Slots)
	for index, stack := range stacks {
		if index >= len(items) || stack.IsEmpty() {
			continue
		}
		items[index] = containerItemFromStack(stack)
	}
	if err := gameWorld.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: def.BlockEntityTypeID,
		Items:  items,
	}); err != nil {
		t.Fatalf("写入 %s 方块实体失败: %v", name, err)
	}
	return def
}

// f30CopperChestItems 读取铜箱子方块实体的 27 个槽位。
func f30CopperChestItems(t *testing.T, instance *Server, x, y, z int) []item.Stack {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取铜箱子方块实体失败: %v", err)
	}
	items := make([]item.Stack, len(entity.Items))
	for index, slot := range entity.Items {
		items[index] = stackFromContainer(slot)
	}
	return items
}

// f30CopperChestTickGolem 在实体锁内推进一次铜傀儡取物状态机，返回锁内
// 排队的取物/投递事务。
func f30CopperChestTickGolem(t *testing.T, instance *Server, golem *mob) (
	sources []pendingCopperSource, deliveries []pendingCopperDelivery, handled bool) {
	t.Helper()
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	var pickups []pendingCopperPickup
	var envs []mobEnvironment
	handled, _ = instance.tickCopperGolem(instance.testWorld(), golem,
		&pickups, &sources, &deliveries, &envs)
	return sources, deliveries, handled
}

// TestF30CopperChestOpens27SlotContainer 验证 8 个铜箱子变体都能通过右键
// 打开 27 格 generic_9x3 窗口，并载入方块实体中的内容。
func TestF30CopperChestOpens27SlotContainer(t *testing.T) {
	instance := newHopperTestServer(t)
	stone := behaviorTestStack(t, "minecraft:stone")
	stone.Count = 7

	for index, name := range copperChestBlockNames {
		x, y, z := 8+index*2, 100, 8
		def := f30CopperChestPlace(t, instance, name, x, y, z, []item.Stack{stone})
		player := &session{server: instance, name: "F30CopperChestOpen", writer: io.Discard}
		player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
		instance.handleUseItemOn(player, protocol.UseItemOn{
			X: x, Y: y, Z: z, Direction: 1,
		})

		container := player.connContainer()
		if container == nil {
			t.Fatalf("%s 右键后没有打开容器窗口", name)
		}
		if container.def != def {
			t.Fatalf("%s 窗口定义不是容器表中的共享定义", name)
		}
		if container.def.MenuType != protocol.MenuTypeGeneric9x3 {
			t.Fatalf("%s 菜单类型 = %d, want %d",
				name, container.def.MenuType, protocol.MenuTypeGeneric9x3)
		}
		if len(container.slots) != 27 {
			t.Fatalf("%s 窗口槽位数 = %d, want 27", name, len(container.slots))
		}
		if got := container.slots[0]; got.ItemID != stone.ItemID || got.Count != stone.Count {
			t.Fatalf("%s 槽位 0 = %+v, want %+v", name, got, stone)
		}
		if gotName, ok := instance.blockNameForContainer(container); !ok || gotName != name {
			t.Fatalf("%s Block Action 方块名 = %q (ok=%v), want %q", name, gotName, ok, name)
		}
		instance.closeContainer(player, false)
	}
}

// TestF30CopperChestComparatorOutput 验证铜箱子被比较器识别为模拟输出源，
// 并按原版 getRedstoneSignalFromContainer 的填充度公式输出。
func TestF30CopperChestComparatorOutput(t *testing.T) {
	instance := newHopperTestServer(t)
	gameWorld := instance.testWorld()
	stone := behaviorTestStack(t, "minecraft:stone")

	// 每个变体各放 1 个物品：fill = (1/64)/27，信号 = 0 + 1。
	stone.Count = 1
	for index, name := range copperChestBlockNames {
		x, y, z := 8+index*3, 100, 8
		f30CopperChestPlace(t, instance, name, x, y, z, []item.Stack{stone})
		state := gameWorld.BlockAt(x, y, z)
		if !instance.hasAnalogOutputSignal(state) {
			t.Fatalf("%s 未被视为模拟输出源", name)
		}
		if signal := instance.containerAnalogSignal(gameWorld, [3]int{x, y, z}); signal != 1 {
			t.Fatalf("%s 单物品信号 = %d, want 1", name, signal)
		}
	}

	// 27 槽全部放满：fill = 1，信号 = 14 + 1 = 15。
	full := make([]item.Stack, copperChestSlots)
	for index := range full {
		full[index] = stone
		full[index].Count = 64
	}
	x, y, z := 8, 104, 8
	f30CopperChestPlace(t, instance, "minecraft:oxidized_copper_chest", x, y, z, full)
	if signal := instance.containerAnalogSignal(gameWorld, [3]int{x, y, z}); signal != 15 {
		t.Fatalf("满箱信号 = %d, want 15", signal)
	}

	// 空箱子：fill = 0，无非空槽，信号 = 0。
	if err := gameWorld.SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: instance.containerDefs["minecraft:oxidized_copper_chest"].BlockEntityTypeID,
		Items:  make([]world.ContainerItem, copperChestSlots),
	}); err != nil {
		t.Fatalf("清空铜箱子方块实体失败: %v", err)
	}
	if signal := instance.containerAnalogSignal(gameWorld, [3]int{x, y, z}); signal != 0 {
		t.Fatalf("空箱信号 = %d, want 0", signal)
	}
}

// TestF30CopperChestHopperTransfer 验证漏斗向铜箱子插入、以及从上方铜箱子
// 抽取；铜箱子按原版 Container 暴露全部 27 槽、无方向限制。
func TestF30CopperChestHopperTransfer(t *testing.T) {
	t.Run("insert", func(t *testing.T) {
		instance := newHopperTestServer(t)
		x, z := 8, 8
		groundY := hopperTestPad(t, instance, x, z, 4)
		f30CopperChestPlace(t, instance, "minecraft:exposed_copper_chest",
			x, groundY-1, z, nil)
		hopper := hopperAt(t, instance, x, groundY, z, "down")
		stone := behaviorTestStack(t, "minecraft:stone")
		stone.Count = 2
		setHopperSlot(hopper, 0, stone)

		instance.tick()
		chest := f30CopperChestItems(t, instance, x, groundY-1, z)
		if len(chest) != copperChestSlots {
			t.Fatalf("铜箱子方块实体槽位数 = %d, want %d", len(chest), copperChestSlots)
		}
		if got := chest[0]; got.ItemID != stone.ItemID || got.Count != 1 {
			t.Fatalf("插入后铜箱子槽位 0 = %+v, want 1 个石头", got)
		}
		if got := hopperSlotAt(hopper, 0); got.Count != 1 {
			t.Fatalf("插入后漏斗剩余 = %+v, want 1 个石头", got)
		}
	})

	t.Run("extract", func(t *testing.T) {
		instance := newHopperTestServer(t)
		x, z := 8, 8
		groundY := hopperTestPad(t, instance, x, z, 4)
		dirt := behaviorTestStack(t, "minecraft:dirt")
		dirt.Count = 5
		// 放在最后一个槽位：验证漏斗能访问全部 27 槽（无方向限制）。
		stacks := make([]item.Stack, copperChestSlots)
		stacks[copperChestSlots-1] = dirt
		f30CopperChestPlace(t, instance, "minecraft:waxed_copper_chest",
			x, groundY+1, z, stacks)
		hopper := hopperAt(t, instance, x, groundY, z, "down")

		instance.tick()
		if got := hopperSlotAt(hopper, 0); got.ItemID != dirt.ItemID || got.Count != 1 {
			t.Fatalf("抽取后漏斗槽位 = %+v, want 1 个泥土", got)
		}
		chest := f30CopperChestItems(t, instance, x, groundY+1, z)
		if len(chest) != copperChestSlots {
			t.Fatalf("抽取后铜箱子方块实体槽位数 = %d, want %d", len(chest), copperChestSlots)
		}
		if got := chest[copperChestSlots-1]; got.ItemID != dirt.ItemID || got.Count != 4 {
			t.Fatalf("抽取后铜箱子末槽 = %+v, want 4 个泥土", got)
		}
	})
}

// TestF30CopperChestCopperGolemTakesItems 验证铜傀儡把打蜡铜箱子当作源容器，
// 从首个非空槽取 min(16, 堆叠数量)；剩余物品留在箱子里。
func TestF30CopperChestCopperGolemTakesItems(t *testing.T) {
	instance := newHopperTestServer(t)
	if !instance.mobsEnabled {
		t.Skip("生物系统未启用")
	}
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	golem := instance.addMob(world.DimensionOverworld, mobCopperGolem,
		8.5, float64(groundY+1), 8.5)
	if golem == nil {
		t.Fatal("生成铜傀儡失败")
	}
	stack := behaviorTestStack(t, "minecraft:diamond")
	stack.Count = 20
	chestPos := [3]int{9, groundY + 1, 8}
	f30CopperChestPlace(t, instance, "minecraft:waxed_weathered_copper_chest",
		chestPos[0], chestPos[1], chestPos[2], []item.Stack{stack})

	sources, deliveries, handled := f30CopperChestTickGolem(t, instance, golem)
	if !handled {
		t.Fatal("铜傀儡没有接管铜箱子取物任务")
	}
	if len(sources) != 1 || len(deliveries) != 0 {
		t.Fatalf("取物/投递事务数 = %d/%d, want 1/0", len(sources), len(deliveries))
	}
	instance.takeCopperFromChest(sources[0])

	chest := f30CopperChestItems(t, instance, chestPos[0], chestPos[1], chestPos[2])
	if len(chest) != copperChestSlots {
		t.Fatalf("铜箱子方块实体槽位数 = %d, want %d", len(chest), copperChestSlots)
	}
	if got := chest[0]; got.ItemID != stack.ItemID || got.Count != 4 {
		t.Fatalf("铜箱子剩余 = %+v, want 4 个钻石", got)
	}
	instance.entityMu.Lock()
	held := golem.CopperHeld
	instance.entityMu.Unlock()
	if held.ItemID != stack.ItemID || held.Count != 16 {
		t.Fatalf("铜傀儡携带 = %+v, want 16 个钻石", held)
	}
}

// TestF30CopperChestConversionPreservesInventory 验证氧化/打蜡转换保留库存，
// 且已打开的窗口继续有效（8 个变体共用一个容器定义，对应原版
// CopperChestBlock.shouldChangedStateKeepBlockEntity 保留方块实体）。
func TestF30CopperChestConversionPreservesInventory(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 8, 100, 8
	stone := behaviorTestStack(t, "minecraft:stone")
	stone.Count = 3
	dirt := behaviorTestStack(t, "minecraft:dirt")
	dirt.Count = 2
	f30CopperChestPlace(t, instance, "minecraft:copper_chest", x, y, z,
		[]item.Stack{stone, dirt})

	base := instance.containerDefs["minecraft:copper_chest"]
	for _, name := range copperChestBlockNames {
		if def := instance.containerDefs[name]; def != base {
			t.Fatalf("%s 没有共用铜箱子容器定义", name)
		}
	}

	player := &session{server: instance, name: "F30CopperChestConvert", writer: io.Discard}
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	instance.handleUseItemOn(player, protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1})
	container := player.connContainer()
	if container == nil {
		t.Fatal("右键铜箱子后没有打开容器窗口")
	}

	gameWorld := instance.testWorld()
	key := containerKey{dim: world.DimensionOverworld, x: x, y: y, z: z}
	if !instance.applyCopperOxidation(gameWorld, key, "minecraft:exposed_copper_chest") {
		t.Fatal("铜箱子氧化没有应用")
	}
	if name, _ := instance.blockNameOf(gameWorld.BlockAt(x, y, z)); name != "minecraft:exposed_copper_chest" {
		t.Fatalf("氧化后方块 = %s, want exposed_copper_chest", name)
	}
	if !instance.containerStillValid(player, container) {
		t.Fatal("氧化后已打开的铜箱子窗口不应失效")
	}
	if gotName, ok := instance.blockNameForContainer(container); !ok || gotName != "minecraft:exposed_copper_chest" {
		t.Fatalf("氧化后 Block Action 方块名 = %q (ok=%v), want exposed_copper_chest", gotName, ok)
	}
	items := f30CopperChestItems(t, instance, x, y, z)
	if items[0].ItemID != stone.ItemID || items[0].Count != stone.Count ||
		items[1].ItemID != dirt.ItemID || items[1].Count != dirt.Count {
		t.Fatalf("氧化后库存 = %+v/%+v, want %+v/%+v", items[0], items[1], stone, dirt)
	}

	honeycomb, err := item.FromName("minecraft:honeycomb", 1)
	if err != nil {
		t.Fatalf("缺少蜜脾: %v", err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), honeycomb)
	exposed := gameWorld.BlockAt(x, y, z)
	if !instance.tryUseCopper(player, gameWorld, world.DimensionOverworld,
		protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}, exposed) {
		t.Fatal("蜜脾打蜡没有应用")
	}
	if name, _ := instance.blockNameOf(gameWorld.BlockAt(x, y, z)); name != "minecraft:waxed_exposed_copper_chest" {
		t.Fatalf("打蜡后方块 = %s, want waxed_exposed_copper_chest", name)
	}
	if !instance.containerStillValid(player, container) {
		t.Fatal("打蜡后已打开的铜箱子窗口不应失效")
	}
	if gotName, ok := instance.blockNameForContainer(container); !ok || gotName != "minecraft:waxed_exposed_copper_chest" {
		t.Fatalf("打蜡后 Block Action 方块名 = %q (ok=%v), want waxed_exposed_copper_chest", gotName, ok)
	}
	items = f30CopperChestItems(t, instance, x, y, z)
	if items[0].ItemID != stone.ItemID || items[0].Count != stone.Count ||
		items[1].ItemID != dirt.ItemID || items[1].Count != dirt.Count {
		t.Fatalf("打蜡后库存 = %+v/%+v, want %+v/%+v", items[0], items[1], stone, dirt)
	}

	instance.closeContainer(player, false)
	items = f30CopperChestItems(t, instance, x, y, z)
	if items[0].ItemID != stone.ItemID || items[0].Count != stone.Count ||
		items[1].ItemID != dirt.ItemID || items[1].Count != dirt.Count {
		t.Fatalf("关闭窗口后库存 = %+v/%+v, want %+v/%+v", items[0], items[1], stone, dirt)
	}
}
