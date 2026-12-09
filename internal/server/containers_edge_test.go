//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 容器窗口的边界组合测试。主路径见 containers_test.go / special_containers_test.go；
// 本文件补齐协议与状态一致性的边界：窗口编号不匹配、走出交互距离、关闭时输入槽
// 归还、Shift 到满背包、不同组件不合并、拖拽/双击边界、方块被替换或破坏。
//
// 断言只落在服务端权威状态（物品栏、窗口状态、方块实体、掉落物）上：边界路径
// 不保证逐包顺序一致，核心是物品既不丢失也不复制。客户端视觉未验证。

// edgeItemID 返回物品数字 ID（缺失注册表数据时直接失败）。
func edgeItemID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("缺少物品注册表数据 %s: %v", name, err)
	}
	return id
}

// edgeInventoryCount 统计玩家物品栏（含盔甲/副手槽）中指定物品的总数量。
func edgeInventoryCount(player *session, itemID int32) int32 {
	total := int32(0)
	for slot := 0; slot < item.InventorySlots; slot++ {
		if stack := player.inventory.Get(slot); stack.ItemID == itemID {
			total += stack.Count
		}
	}
	return total
}

// edgeDroppedCount 统计世界中指定物品的掉落物总数量。
func edgeDroppedCount(instance *Server, itemID int32) int32 {
	instance.entityMu.Lock()
	defer instance.entityMu.Unlock()
	total := int32(0)
	for _, entity := range instance.items {
		if entity.Stack.ItemID == itemID {
			total += entity.Stack.Count
		}
	}
	return total
}

// edgeChestItems 返回箱子方块实体中的非空槽位内容（方块实体固定保存 27 槽，
// 空槽是 ItemID == 0 的零值）。
func edgeChestItems(t *testing.T, instance *Server, x, y, z int) []item.Stack {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatalf("读取箱子方块实体失败: %v", err)
	}
	items := make([]item.Stack, 0, len(entity.Items))
	for _, slot := range entity.Items {
		if stack := stackFromContainer(slot); !stack.IsEmpty() {
			items = append(items, stack)
		}
	}
	return items
}

// edgeSeedChest 在指定坐标放置箱子，并把预置内容写入方块实体（打开前的世界状态）。
func edgeSeedChest(t *testing.T, instance *Server, x, y, z int, contents []item.Stack) {
	t.Helper()
	placeChest(t, instance, x, y, z)
	def := instance.containerDefs["minecraft:chest"]
	if def == nil {
		t.Fatal("缺少箱子容器定义")
	}
	items := make([]world.ContainerItem, len(contents))
	for i, stack := range contents {
		items[i] = containerItemFromStack(stack)
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: def.BlockEntityTypeID,
		Items:  items,
	}); err != nil {
		t.Fatalf("写入箱子方块实体失败: %v", err)
	}
}

// edgeSendContainerClose 发送 Container Close 包（客户端主动关闭窗口）。
func edgeSendContainerClose(t *testing.T, conn net.Conn, windowID int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDContainerClose)
	packet = protocol.AppendVarInt(packet, windowID)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestContainerEdgeClickWindowIDMismatchIgnored 验证窗口编号不匹配的点击/关闭包
// 被忽略：原版 ServerGamePacketListenerImpl#handleContainerClick 只在 containerId
// 与当前菜单一致时处理点击，编号不符的关闭包同样不能关闭窗口。
// 断言物品既没有移动也没有复制，且用正确编号时窗口仍然可用。
func TestContainerEdgeClickWindowIDMismatchIgnored(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{"minecraft:stone*32"}
	instance, conn := joinServer(t, cfg, "Mismatch")
	player := activeSession(t, instance, "Mismatch")
	stoneID := edgeItemID(t, "minecraft:stone")

	cx, cy, cz := chestPositions(t, instance)
	placeChest(t, instance, cx, cy, cz)
	sendUseItemOn(t, conn, cx, cy, cz, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// 错误的窗口编号：点击快捷栏 0（窗口槽位 54）应被完全忽略。
	sendContainerClick(t, conn, windowID+7, 0, 54, 0, protocol.ClickModePickup)
	// 错误的窗口编号：关闭包不能关闭当前窗口。
	edgeSendContainerClose(t, conn, windowID+3)
	processBarrier(t, conn)

	if got := player.inventory.Get(item.SlotHotbarStart); got.ItemID != stoneID || got.Count != 32 {
		t.Fatalf("编号不匹配的点击改动了物品栏：%+v", got)
	}
	if !player.getCursor().IsEmpty() {
		t.Fatalf("编号不匹配的点击改动了光标：%+v", player.getCursor())
	}
	if player.connContainer() == nil {
		t.Fatal("编号不匹配的关闭包关闭了窗口")
	}
	if items := edgeChestItems(t, instance, cx, cy, cz); len(items) != 0 {
		t.Fatalf("编号不匹配的点击改动了箱子内容：%+v", items)
	}

	// 用正确编号仍然可以正常搬运：证明窗口未被前两个包破坏。
	sendContainerClick(t, conn, windowID, 0, 54, 0, protocol.ClickModePickup)
	if _, _, slot, stack := setContainerSlotPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerSlot)); slot != 54 || stack.Count != 0 {
		t.Fatalf("正确编号的点击未生效：slot=%d stack=%+v", slot, stack)
	}
	if stack := cursorItemPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDSetCursorItem)); stack.ID != stoneID || stack.Count != 32 {
		t.Fatalf("光标应持有 32 石头，得到 %+v", stack)
	}
	sendContainerClick(t, conn, windowID, 0, 0, 0, protocol.ClickModePickup)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerSlot)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetCursorItem)

	// 正确编号关闭窗口后内容写回方块实体：总量仍为 32（不丢失、不复制）。
	edgeSendContainerClose(t, conn, windowID)
	waitFor(t, func() bool {
		items := edgeChestItems(t, instance, cx, cy, cz)
		return len(items) == 1 && items[0].ItemID == stoneID && items[0].Count == 32
	}, "关闭窗口后箱子应保存 32 石头")
	if total := edgeInventoryCount(player, stoneID); total != 0 {
		t.Fatalf("物品栏不应再有石头，得到 %d", total)
	}
}

// TestContainerEdgeOutOfReachClosesLoomAndReturnsInputs 验证织布机窗口在玩家走出
// 交互距离后自动关闭，且关闭时输入槽物品归还物品栏（原版
// AbstractContainerMenu#removed 的槽位归还语义），数量守恒。
func TestContainerEdgeOutOfReachClosesLoomAndReturnsInputs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{"minecraft:white_banner*1", "minecraft:red_dye*2"}
	instance, conn := joinServer(t, cfg, "LoomWalker")
	player := activeSession(t, instance, "LoomWalker")
	bannerID := edgeItemID(t, "minecraft:white_banner")
	dyeID := edgeItemID(t, "minecraft:red_dye")

	x, y, z := placeMenuBlock(t, instance, "minecraft:loom")
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	if player.getLoom() == nil {
		t.Fatal("织布机窗口未打开")
	}

	// 快捷栏 0（窗口槽位 31）→ 旗帜槽 0；快捷栏 1（窗口槽位 32）→ 染料槽 1。
	sendContainerClick(t, conn, windowID, 0, 31, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomBannerSlot, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, 32, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomDyeSlot, 0, protocol.ClickModePickup)
	processBarrier(t, conn)

	loom := player.getLoom()
	if loom == nil {
		t.Fatal("织布机窗口在处理点击后消失")
	}
	if got := loom.input(loomBannerSlot); got.ItemID != bannerID || got.Count != 1 {
		t.Fatalf("旗帜槽 = %+v, want 1 个白色旗帜", got)
	}
	if got := loom.input(loomDyeSlot); got.ItemID != dyeID || got.Count != 2 {
		t.Fatalf("染料槽 = %+v, want 2 个红色染料", got)
	}
	// 物品已从物品栏移入窗口。
	if got := edgeInventoryCount(player, bannerID); got != 0 {
		t.Fatalf("物品栏中的旗帜 = %d, want 0（应已放入窗口）", got)
	}
	if got := edgeInventoryCount(player, dyeID); got != 0 {
		t.Fatalf("物品栏中的染料 = %d, want 0（应已放入窗口）", got)
	}

	// 走到 20 格外：下一个数据包触发 stillValid 校验并关闭窗口。
	player.setPlayerPosition(float64(x)+20.5, float64(y), float64(z)+0.5, 0, 0)
	sendPlayerPosition(t, conn, float64(x)+20.5, float64(y), float64(z)+0.5, true)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDCloseContainer)
	if got := closeContainerPacket(t, payload); got != windowID {
		t.Fatalf("关闭窗口编号 = %d, want %d", got, windowID)
	}
	if player.getLoom() != nil {
		t.Fatal("走出交互距离后织布机窗口状态未清理")
	}
	// 输入槽物品应回到物品栏（数量守恒）。
	if got := edgeInventoryCount(player, bannerID); got != 1 {
		t.Fatalf("关闭后物品栏中的旗帜 = %d, want 1", got)
	}
	if got := edgeInventoryCount(player, dyeID); got != 2 {
		t.Fatalf("关闭后物品栏中的染料 = %d, want 2", got)
	}
	if got := edgeDroppedCount(instance, bannerID) + edgeDroppedCount(instance, dyeID); got != 0 {
		t.Fatalf("背包有空位时输入槽物品不应掉落到世界，得到 %d", got)
	}
}

// TestContainerEdgeQuickMoveIntoFullInventoryKeepsItem 验证 Shift 点击把物品移入
// 已经装满（36 格全满、无可合并堆叠）的物品栏时物品留在容器里：原版
// moveItemStackTo 返回 false 时不消耗容器槽位，物品既不丢失也不复制。
func TestContainerEdgeQuickMoveIntoFullInventoryKeepsItem(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "FullPocket")
	player := activeSession(t, instance, "FullPocket")
	stoneID := edgeItemID(t, "minecraft:stone")

	// 物品栏 36 格全部放满另一种物品（快捷栏 0–8、主背包 9–35）。
	filler := testStack(t, "minecraft:dirt", 64)
	for slot := item.SlotHotbarStart; slot <= item.SlotMainEnd; slot++ {
		player.inventory.Set(slot, filler)
	}

	cx, cy, cz := chestPositions(t, instance)
	edgeSeedChest(t, instance, cx, cy, cz, []item.Stack{testStack(t, "minecraft:stone", 32)})
	sendUseItemOn(t, conn, cx, cy, cz, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// Shift 点击箱子槽 0：物品栏已满，物品必须留在箱子里。
	sendContainerClick(t, conn, windowID, 0, 0, 0, protocol.ClickModeQuickMove)
	processBarrier(t, conn)

	items := edgeChestItems(t, instance, cx, cy, cz)
	if len(items) != 1 || items[0].ItemID != stoneID || items[0].Count != 32 {
		t.Fatalf("满背包时 Shift 点击后箱子内容 = %+v, want 32 石头", items)
	}
	if total := edgeInventoryCount(player, stoneID); total != 0 {
		t.Fatalf("满背包时物品栏不应收到石头，得到 %d", total)
	}
	// 关闭窗口后再次确认：内容不因关闭而丢失。
	edgeSendContainerClose(t, conn, windowID)
	processBarrier(t, conn)
	items = edgeChestItems(t, instance, cx, cy, cz)
	if len(items) != 1 || items[0].Count != 32 {
		t.Fatalf("关闭后箱子内容 = %+v, want 32 石头", items)
	}
}

// TestContainerEdgeQuickMoveKeepsComponentStacksApart 验证不同组件的同 ID 物品
// 在 Shift 点击时不会被合并（原版 ItemStack#isSameItemSameComponents）：改名后的
// 20 个石头应放进空槽，而不是并入未改名的同类堆叠。
func TestContainerEdgeQuickMoveKeepsComponentStacksApart(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Components")
	player := activeSession(t, instance, "Components")
	stoneID := edgeItemID(t, "minecraft:stone")

	// 物品栏快捷栏 0 放改名后的 20 个石头（自定义名称属于组件差异）。
	renamed := testStack(t, "minecraft:stone", 20)
	renamed.CustomName = "Custom"
	player.inventory.Set(item.SlotHotbarStart, renamed)

	cx, cy, cz := chestPositions(t, instance)
	edgeSeedChest(t, instance, cx, cy, cz, []item.Stack{testStack(t, "minecraft:stone", 20)})
	sendUseItemOn(t, conn, cx, cy, cz, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// 箱子窗口的快捷栏 0 = 27（容器槽） + 27 = 54。
	sendContainerClick(t, conn, windowID, 0, 54, 0, protocol.ClickModeQuickMove)
	processBarrier(t, conn)

	items := edgeChestItems(t, instance, cx, cy, cz)
	if len(items) != 2 {
		t.Fatalf("箱子应有 2 个有内容的槽位，得到 %+v", items)
	}
	if items[0].ItemID != stoneID || items[0].Count != 20 || items[0].CustomName != "" {
		t.Fatalf("槽位 0 应保持未改名的 20 个石头：%+v", items[0])
	}
	if items[1].ItemID != stoneID || items[1].Count != 20 || items[1].CustomName != "Custom" {
		t.Fatalf("改名石头应独占槽位 1（不合并）：%+v", items[1])
	}
	if total := edgeInventoryCount(player, stoneID); total != 0 {
		t.Fatalf("物品栏剩余石头 = %d, want 0", total)
	}
}

// TestContainerEdgeDoubleClickRespectsStackLimit 验证双击收集同类（ClickType
// PICKUP_ALL）在光标达到物品堆叠上限时停止：雪球上限 16，光标从 10 只收到 16，
// 剩下的留在原槽位（既不丢失也不超限）。
func TestContainerEdgeDoubleClickRespectsStackLimit(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "DoubleClick")
	player := activeSession(t, instance, "DoubleClick")
	snowballID := edgeItemID(t, "minecraft:snowball")

	cx, cy, cz := chestPositions(t, instance)
	edgeSeedChest(t, instance, cx, cy, cz, []item.Stack{
		testStack(t, "minecraft:snowball", 10),
		testStack(t, "minecraft:snowball", 10),
	})
	sendUseItemOn(t, conn, cx, cy, cz, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// 先左键拾取槽位 0 的 10 个雪球到光标。
	sendContainerClick(t, conn, windowID, 0, 0, 0, protocol.ClickModePickup)
	if _, _, slot, stack := setContainerSlotPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerSlot)); slot != 0 || stack.Count != 0 {
		t.Fatalf("槽位 0 应被清空：slot=%d stack=%+v", slot, stack)
	}
	if stack := cursorItemPacket(t, expectPlayPacket(t, conn, protocol.PlayPacketIDSetCursorItem)); stack.ID != snowballID || stack.Count != 10 {
		t.Fatalf("光标应持有 10 个雪球，得到 %+v", stack)
	}

	// 双击槽位 1：只收集到堆叠上限 16，槽位 1 剩 4。
	sendContainerClick(t, conn, windowID, 0, 1, 0, protocol.ClickModePickupAll)
	processBarrier(t, conn)
	if stack := player.getCursor(); stack.ItemID != snowballID || stack.Count != 16 {
		t.Fatalf("双击后光标应到达上限 16：%+v", stack)
	}
	items := edgeChestItems(t, instance, cx, cy, cz)
	if len(items) != 1 || items[0].ItemID != snowballID || items[0].Count != 4 {
		t.Fatalf("双击后箱子应保留 4 个雪球，得到 %+v", items)
	}

	// 关闭窗口后光标物品回到物品栏：20 个雪球守恒。
	edgeSendContainerClose(t, conn, windowID)
	waitFor(t, func() bool { return edgeInventoryCount(player, snowballID) == 16 }, "关闭窗口后光标雪球应回到物品栏")
	total := edgeInventoryCount(player, snowballID) + edgeDroppedCount(instance, snowballID)
	for _, stack := range edgeChestItems(t, instance, cx, cy, cz) {
		total += stack.Count
	}
	if total != 20 {
		t.Fatalf("雪球总量 = %d, want 20（不丢失不复制）", total)
	}
}

// TestContainerEdgeDragSkipsInvalidSlots 验证拖拽分发（ClickType QUICK_CRAFT）
// 的边界：经过窗口外槽位（越界）与重复槽位都不影响最终分摊——左键拖拽把整栈
// 平均分到两个槽位，光标清空。
func TestContainerEdgeDragSkipsInvalidSlots(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{"minecraft:stone*32"}
	instance, conn := joinServer(t, cfg, "Dragger")
	player := activeSession(t, instance, "Dragger")
	stoneID := edgeItemID(t, "minecraft:stone")

	cx, cy, cz := chestPositions(t, instance)
	placeChest(t, instance, cx, cy, cz)
	sendUseItemOn(t, conn, cx, cy, cz, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// 快捷栏 0（窗口槽位 54）→ 光标 32 个石头。
	sendContainerClick(t, conn, windowID, 0, 54, 0, protocol.ClickModePickup)
	processBarrier(t, conn)
	if stack := player.getCursor(); stack.ItemID != stoneID || stack.Count != 32 {
		t.Fatalf("光标应持有 32 石头，得到 %+v", stack)
	}

	// 左键拖拽：开始（button 0）→ 经过槽 0、1、越界槽 999、重复槽 0 → 结束（button 2）。
	sendContainerClick(t, conn, windowID, 0, 0, 0, protocol.ClickModeQuickCraft)
	for _, slot := range []int16{0, 1, 999, 0} {
		sendContainerClick(t, conn, windowID, 0, slot, 1, protocol.ClickModeQuickCraft)
	}
	sendContainerClick(t, conn, windowID, 0, 0, 2, protocol.ClickModeQuickCraft)
	processBarrier(t, conn)

	items := edgeChestItems(t, instance, cx, cy, cz)
	if len(items) != 2 {
		t.Fatalf("拖拽应填充 2 个槽位，得到 %+v", items)
	}
	total := int32(0)
	for i, stack := range items {
		if stack.ItemID != stoneID || stack.Count != 16 {
			t.Fatalf("第 %d 个有内容的槽位 = %+v, want 16 石头", i, stack)
		}
		total += stack.Count
	}
	if !player.getCursor().IsEmpty() {
		t.Fatalf("分摊后光标应清空，得到 %+v", player.getCursor())
	}
	if total != 32 {
		t.Fatalf("箱子中的石头 = %d, want 32", total)
	}
}

// TestContainerEdgeAnvilReplacedWhileOpenReturnsInputs 验证铁砧方块被替换（非破坏）
// 时窗口自动关闭，输入槽物品归还物品栏（原版 ItemCombinerMenu.stillValid +
// removed）：物品不随方块消失而丢失。
func TestContainerEdgeAnvilReplacedWhileOpenReturnsInputs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{"minecraft:diamond*3"}
	instance, conn := joinServer(t, cfg, "AnvilSwap")
	player := activeSession(t, instance, "AnvilSwap")
	diamondID := edgeItemID(t, "minecraft:diamond")

	x, y, z := placeMenuBlock(t, instance, "minecraft:anvil")
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	if player.getAnvil() == nil {
		t.Fatal("铁砧窗口未打开")
	}

	// 快捷栏 0（窗口槽位 30）→ 附加槽 1。
	sendContainerClick(t, conn, windowID, 0, 3+27, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, anvilAdditionSlot, 0, protocol.ClickModePickup)
	processBarrier(t, conn)
	anvil := player.getAnvil()
	if anvil == nil {
		t.Fatal("铁砧窗口在处理点击后消失")
	}
	if got := anvil.inputStack(anvilAdditionSlot); got.ItemID != diamondID || got.Count != 3 {
		t.Fatalf("附加槽 = %+v, want 3 个钻石", got)
	}

	// 另一方把铁砧替换成空气：下一个数据包触发校验并关闭窗口。
	if !instance.testWorld().SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("无法替换铁砧方块")
	}
	sendPlayerPosition(t, conn, float64(x)+0.5, float64(y)+1, float64(z)+0.5, true)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDCloseContainer)
	if got := closeContainerPacket(t, payload); got != windowID {
		t.Fatalf("关闭窗口编号 = %d, want %d", got, windowID)
	}
	if player.getAnvil() != nil {
		t.Fatal("方块被替换后铁砧窗口状态未清理")
	}
	if got := edgeInventoryCount(player, diamondID); got != 3 {
		t.Fatalf("关闭后物品栏中的钻石 = %d, want 3（输入槽应归还）", got)
	}
	if got := edgeDroppedCount(instance, diamondID); got != 0 {
		t.Fatalf("背包有空位时输入槽物品不应掉落，得到 %d", got)
	}
}

// TestContainerEdgeCartographyReplacedWhileOpenReturnsInputs 验证制图台方块被替换
// 时关闭窗口并归还添加物槽（纸），覆盖“非容器类菜单 + 方块替换 + 输入归还”的组合。
func TestContainerEdgeCartographyReplacedWhileOpenReturnsInputs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{"minecraft:paper*2"}
	instance, conn := joinServer(t, cfg, "Cartographer")
	player := activeSession(t, instance, "Cartographer")
	paperID := edgeItemID(t, "minecraft:paper")

	x, y, z := placeMenuBlock(t, instance, "minecraft:cartography_table")
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	if player.getCartography() == nil {
		t.Fatal("制图台窗口未打开")
	}

	// 快捷栏 0（窗口槽位 30）→ 添加物槽 1（纸）。
	sendContainerClick(t, conn, windowID, 0, 3+27, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, cartographyAdditionSlot, 0, protocol.ClickModePickup)
	processBarrier(t, conn)
	state := player.getCartography()
	if state == nil {
		t.Fatal("制图台窗口在处理点击后消失")
	}
	if got := state.input(cartographyAdditionSlot); got.ItemID != paperID || got.Count != 2 {
		t.Fatalf("添加物槽 = %+v, want 2 张纸", got)
	}

	if !instance.testWorld().SetBlock(x, y, z, world.AirBlock) {
		t.Fatal("无法替换制图台方块")
	}
	sendPlayerPosition(t, conn, float64(x)+0.5, float64(y)+1, float64(z)+0.5, true)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDCloseContainer)
	if got := closeContainerPacket(t, payload); got != windowID {
		t.Fatalf("关闭窗口编号 = %d, want %d", got, windowID)
	}
	if player.getCartography() != nil {
		t.Fatal("方块被替换后制图台窗口状态未清理")
	}
	if got := edgeInventoryCount(player, paperID); got != 2 {
		t.Fatalf("关闭后物品栏中的纸 = %d, want 2（输入槽应归还）", got)
	}
}

// TestContainerEdgeBreakingOpenChestKeepsCursorItems 验证破坏正在打开的箱子时
// 光标物品先回到物品栏、方块实体被清空移除：既不随方块销毁丢失，也不复制。
func TestContainerEdgeBreakingOpenChestKeepsCursorItems(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative" // 创造模式立即破坏，避免挖掘进度时序
	cfg.StartingItems = nil
	instance, conn := joinServer(t, cfg, "ChestBreaker")
	player := activeSession(t, instance, "ChestBreaker")
	stoneID := edgeItemID(t, "minecraft:stone")

	cx, cy, cz := chestPositions(t, instance)
	edgeSeedChest(t, instance, cx, cy, cz, []item.Stack{testStack(t, "minecraft:stone", 32)})
	sendUseItemOn(t, conn, cx, cy, cz, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// 把箱子唯一的堆叠拾到光标（服务器副本已写回空槽）。
	sendContainerClick(t, conn, windowID, 0, 0, 0, protocol.ClickModePickup)
	processBarrier(t, conn)
	if stack := player.getCursor(); stack.ItemID != stoneID || stack.Count != 32 {
		t.Fatalf("光标应持有 32 石头，得到 %+v", stack)
	}

	// 破坏正在使用的箱子：窗口关闭、光标物品归还物品栏。
	sendPlayerAction(t, conn, 0, cx, cy, cz, 1)
	expectBreakClosesWindow(t, conn, windowID, cx, cy, cz, int32(world.AirBlock), true)
	waitFor(t, func() bool { return player.connContainer() == nil }, "破坏箱子后窗口状态应清理")
	if got := edgeInventoryCount(player, stoneID); got != 32 {
		t.Fatalf("物品栏中的石头 = %d, want 32（光标物品应归还）", got)
	}
	if got := edgeDroppedCount(instance, stoneID); got != 0 {
		t.Fatalf("箱子内容已被光标取走，不应再掉落石头，得到 %d", got)
	}
	if count := countBlockEntities(t, instance, cx, cy, cz); count != 0 {
		t.Fatalf("破坏后不应残留方块实体（count=%d）", count)
	}
}

// TestContainerEdgeLecternBreakDropsBookOnce 验证破坏正在阅读的讲台时书只掉出一次、
// 方块实体被清除：讲台窗口关闭时不得把窗口内的书副本写回已移除的方块实体
// （否则同一本书同时存在于掉落物与悬空的方块实体中）。
func TestContainerEdgeLecternBreakDropsBookOnce(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	cfg.StartingItems = nil
	instance, conn := joinServer(t, cfg, "LecternBreaker")
	player := activeSession(t, instance, "LecternBreaker")

	x, y, z := placeMenuBlock(t, instance, "minecraft:lectern")
	book := testWrittenBook(t, 2, 0)
	bookID := book.ItemID
	player.inventory.Set(player.selectedHotbarSlot(), book)
	processBarrier(t, conn)

	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	if player.getLectern() == nil {
		t.Fatal("讲台窗口未打开")
	}

	// 破坏正在阅读的讲台：书掉出一次，方块实体与窗口状态都清理。
	sendPlayerAction(t, conn, 0, x, y, z, 1)
	expectBreakClosesWindow(t, conn, windowID, x, y, z, int32(world.AirBlock), false)
	waitFor(t, func() bool { return player.getLectern() == nil }, "破坏讲台后窗口状态应清理")
	if got := edgeDroppedCount(instance, bookID); got != 1 {
		t.Fatalf("破坏讲台后掉落的书 = %d, want 1", got)
	}
	if count := countBlockEntities(t, instance, x, y, z); count != 0 {
		t.Fatalf("破坏讲台后不应残留方块实体（count=%d）", count)
	}
}

// expectBreakClosesWindow 在破坏“正在使用的容器”后收下 Close Container 与
// Block Update。服务端会先归还光标/关闭窗口再广播方块更新，但这两个包的
// 相对顺序不是协议保证；这里按任意顺序断言，避免把实现顺序当成契约。
func expectBreakClosesWindow(t *testing.T, conn net.Conn, windowID int32, x, y, z int, state int32, wantClose bool) {
	t.Helper()
	deadline := time.Now().Add(playPacketTimeout)
	gotClose, gotUpdate := false, false
	for !gotUpdate || (wantClose && !gotClose) {
		if time.Now().After(deadline) {
			t.Fatalf("破坏容器后未收到 Close Container=%v Block Update=%v (wantClose=%v)", gotClose, gotUpdate, wantClose)
		}
		id, payload := readCompressedPacket(t, conn)
		switch id {
		case protocol.PlayPacketIDCloseContainer:
			if got := closeContainerPacket(t, payload); got != windowID {
				t.Fatalf("关闭窗口编号 = %d, want %d", got, windowID)
			}
			gotClose = true
		case protocol.PlayPacketIDBlockUpdate:
			_, offset, err := protocol.DecodeVarInt(payload)
			if err != nil {
				t.Fatal(err)
			}
			position, offset, err := protocol.DecodeInt64(payload, offset)
			if err != nil {
				t.Fatal(err)
			}
			px, py, pz := protocol.UnpackPosition(position)
			if px != x || py != y || pz != z {
				t.Fatalf("方块更新位置 = (%d,%d,%d)，want (%d,%d,%d)", px, py, pz, x, y, z)
			}
			gotState, _, err := protocol.DecodeVarInt(payload[offset:])
			if err != nil || gotState != state {
				t.Fatalf("方块更新状态 = %d (err=%v)，want %d", gotState, err, state)
			}
			gotUpdate = true
		}
	}
}
