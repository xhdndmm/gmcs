//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 织布机（LoomMenu）端到端测试：打开窗口 → 放入旗帜/染料/图案物品 → 选择图案 →
// 取走结果（banner_patterns 组件写入旗帜）→ 消耗输入；以及非法组合被拒绝。
//
// 断言只落在服务端权威状态（loomState、物品栏、光标）与服务器实际发出的窗口
// 同步包（Set Container Slot / Set Cursor Item / Set Container Property）上。
// 客户端渲染与视觉效果未验证。

// loomPacket 是读取循环收集到的一个 play 数据包。
type loomPacket struct {
	id      int32
	payload []byte
}

// loomDrainPackets 发送 /list 并读取数据包直到收到系统提示，返回途中读到的
// 全部包。窗口同步包的相对顺序不作为断言对象（属性包与槽位包会交错出现），
// 因此统一先收集再按包类型筛选。
func loomDrainPackets(t *testing.T, conn net.Conn) []loomPacket {
	t.Helper()
	sendChatCommand(t, conn, "/list")
	deadline := time.Now().Add(5 * time.Second)
	packets := make([]loomPacket, 0, 16)
	for {
		if time.Now().After(deadline) {
			t.Fatal("未收到 /list 的系统提示")
		}
		id, payload := readCompressedPacket(t, conn)
		if id == 0x2B { // Play Keep Alive
			replyKeepAlive(t, conn, payload)
			continue
		}
		if id == protocol.PlayPacketIDSystemChat && bytes.Contains(payload, []byte("当前有")) {
			return packets
		}
		packets = append(packets, loomPacket{id: id, payload: payload})
	}
}

// loomSlotData 解析一个 Slot 结构（数量 + 物品 + 组件）为 item.Stack。
// 只支持测试关心的 banner_patterns 组件（ID 70），并按原始网络负载挂在栈上，
// 让 item.Stack.BannerLayers 复用生产解析逻辑；遇到其他组件直接失败，
// 避免把未解析的负载误当成“无组件”。
func loomSlotData(t *testing.T, payload []byte, offset int) (item.Stack, int) {
	t.Helper()
	count, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析槽位数量: %v", err)
	}
	offset += size
	if count <= 0 {
		return item.Empty(), offset
	}
	itemID, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析槽位物品: %v", err)
	}
	offset += size
	added, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析新增组件数: %v", err)
	}
	offset += size
	removed, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析移除组件数: %v", err)
	}
	offset += size
	if removed != 0 {
		t.Fatalf("测试不支持移除组件（removed=%d）", removed)
	}
	stack := item.Stack{ItemID: itemID, Count: count}
	for i := int32(0); i < added; i++ {
		componentID, size, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("解析组件 ID: %v", err)
		}
		offset += size
		if componentID != item.ComponentBannerPatterns {
			t.Fatalf("测试不支持组件 ID %d", componentID)
		}
		start := offset
		layers, size, err := protocol.DecodeVarInt(payload[offset:])
		if err != nil {
			t.Fatalf("解析旗帜图案层数: %v", err)
		}
		offset += size
		for j := int32(0); j < layers; j++ {
			if _, size, err = protocol.DecodeVarInt(payload[offset:]); err != nil {
				t.Fatalf("解析图案 Holder: %v", err)
			}
			offset += size
			if _, size, err = protocol.DecodeVarInt(payload[offset:]); err != nil {
				t.Fatalf("解析图案颜色: %v", err)
			}
			offset += size
		}
		stack = stack.WithComponent(item.ComponentBannerPatterns, payload[start:offset])
	}
	return stack, offset
}

// loomContainerSlot 解析 Set Container Slot 包中的槽位下标与带组件的物品。
func loomContainerSlot(t *testing.T, payload []byte) (slot int16, stack item.Stack) {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 跳过包 ID
	if err != nil {
		t.Fatalf("解析包 ID: %v", err)
	}
	if _, size, err := protocol.DecodeVarInt(payload[offset:]); err != nil { // 窗口编号
		t.Fatalf("解析窗口编号: %v", err)
	} else {
		offset += size
	}
	if _, size, err := protocol.DecodeVarInt(payload[offset:]); err != nil { // 状态编号
		t.Fatalf("解析状态编号: %v", err)
	} else {
		offset += size
	}
	if len(payload)-offset < 2 {
		t.Fatal("截断的 Set Container Slot 包")
	}
	slot = int16(uint16(payload[offset])<<8 | uint16(payload[offset+1]))
	offset += 2
	stack, _ = loomSlotData(t, payload, offset)
	return slot, stack
}

// loomCursorItem 解析 Set Cursor Item 包中的带组件物品。
func loomCursorItem(t *testing.T, payload []byte) item.Stack {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 跳过包 ID
	if err != nil {
		t.Fatalf("解析包 ID: %v", err)
	}
	stack, _ := loomSlotData(t, payload, offset)
	return stack
}

// loomSlotsByIndex 把收集到的 Set Container Slot 包按槽位下标归档
// （同一槽位出现多次时保留最后一次，即客户端最终看到的内容）。
func loomSlotsByIndex(t *testing.T, packets []loomPacket) map[int16]item.Stack {
	t.Helper()
	slots := make(map[int16]item.Stack, len(packets))
	for _, packet := range packets {
		if packet.id != protocol.PlayPacketIDSetContainerSlot {
			continue
		}
		slot, stack := loomContainerSlot(t, packet.payload)
		slots[slot] = stack
	}
	return slots
}

// loomCursorFrom 返回收集到的最后一个 Set Cursor Item 包中的物品。
func loomCursorFrom(t *testing.T, packets []loomPacket) (item.Stack, bool) {
	t.Helper()
	for i := len(packets) - 1; i >= 0; i-- {
		if packets[i].id == protocol.PlayPacketIDSetCursorItem {
			return loomCursorItem(t, packets[i].payload), true
		}
	}
	return item.Empty(), false
}

// loomPropertyValues 返回收集到的 Set Container Property 包中的值（按出现顺序），
// 窗口编号不匹配的包会被跳过。
func loomPropertyValues(t *testing.T, packets []loomPacket, windowID int32) []int16 {
	t.Helper()
	values := make([]int16, 0, 4)
	for _, packet := range packets {
		if packet.id != protocol.PlayPacketIDSetContainerProperty {
			continue
		}
		gotWindow, property, value := stonecutterSelection(t, packet.payload)
		if gotWindow != windowID || property != 0 {
			t.Fatalf("属性包 = (%d,%d,%d), want (%d,0,*)", gotWindow, property, value, windowID)
		}
		values = append(values, value)
	}
	return values
}

// loomOpen 放置一个织布机方块并右键打开窗口，返回窗口编号。
func loomOpen(t *testing.T, instance *Server, conn net.Conn) int32 {
	t.Helper()
	x, y, z := placeMenuBlock(t, instance, "minecraft:loom")
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, menuType := openScreen(t, conn)
	wantMenu, ok := registry.StaticEntryID("minecraft:menu", "minecraft:loom")
	if !ok {
		t.Fatal("缺少 minecraft:loom 菜单类型")
	}
	if menuType != wantMenu {
		t.Fatalf("菜单类型 = %d, want %d", menuType, wantMenu)
	}
	content := expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	if gotWindow, slots := containerContent(t, content); gotWindow != windowID || len(slots) != loomSlots {
		t.Fatalf("窗口 = %d 槽位数 = %d, want %d/%d", gotWindow, len(slots), windowID, loomSlots)
	}
	return windowID
}

// loomMoveSlot 用两次拾取点击把窗口槽位 from 的物品移到槽位 to（from/to 均为
// 窗口槽位下标；快捷栏 0–8 对应槽位 31–39）。
func loomMoveSlot(t *testing.T, conn net.Conn, windowID int32, from, to int16) {
	t.Helper()
	sendContainerClick(t, conn, windowID, 0, from, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, to, 0, protocol.ClickModePickup)
}

// TestGameplayLoomWindowAppliesPattern 验证织布机主路径：窗口打开（40 槽）、
// 放入旗帜+染料+图案物品、图案物品唯一图案自动选中、结果槽携带
// banner_patterns 组件、取走结果后组件进入光标、输入各消耗 1 个。
func TestGameplayLoomWindowAppliesPattern(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{
		"minecraft:white_banner*1",
		"minecraft:red_dye*2",
		"minecraft:creeper_banner_pattern*1",
	}
	instance, conn := joinServer(t, cfg, "LoomWeaver")
	player := activeSession(t, instance, "LoomWeaver")
	bannerID := edgeItemID(t, "minecraft:white_banner")
	dyeID := edgeItemID(t, "minecraft:red_dye")
	patternID := edgeItemID(t, "minecraft:creeper_banner_pattern")

	windowID := loomOpen(t, instance, conn)
	if player.getLoom() == nil {
		t.Fatal("织布机窗口未打开")
	}

	// 快捷栏 0/1/2 = 窗口槽位 31/32/33 → 旗帜/染料/图案槽。
	loomMoveSlot(t, conn, windowID, 31, loomBannerSlot)
	loomMoveSlot(t, conn, windowID, 32, loomDyeSlot)
	loomMoveSlot(t, conn, windowID, 33, loomPatternSlot)
	packets := loomDrainPackets(t, conn)

	loom := player.getLoom()
	if loom == nil {
		t.Fatal("处理点击后织布机窗口消失")
	}
	if got := loom.input(loomBannerSlot); got.ItemID != bannerID || got.Count != 1 {
		t.Fatalf("旗帜槽 = %+v, want 1 个白色旗帜", got)
	}
	if got := loom.input(loomDyeSlot); got.ItemID != dyeID || got.Count != 2 {
		t.Fatalf("染料槽 = %+v, want 2 个红色染料", got)
	}
	if got := loom.input(loomPatternSlot); got.ItemID != patternID || got.Count != 1 {
		t.Fatalf("图案槽 = %+v, want 1 个苦力怕图案物品", got)
	}

	// creeper 图案物品只解锁一个图案（pattern_item/creeper 标签），服务器自动选中
	// 下标 0 并通过 DataSlot 0 同步给客户端。
	values := loomPropertyValues(t, packets, windowID)
	if len(values) == 0 || values[len(values)-1] != 0 {
		t.Fatalf("图案选择属性 = %v, want 最后一个值为 0", values)
	}

	// 结果槽是一面带 banner_patterns 组件的白色旗帜（苦力怕图案 + 红色染料 14）。
	slots := loomSlotsByIndex(t, packets)
	result, seen := slots[loomResultSlot]
	if !seen {
		t.Fatal("未向客户端发送结果槽内容")
	}
	if result.ItemID != bannerID || result.Count != 1 {
		t.Fatalf("结果槽 = %+v, want 1 个白色旗帜", result)
	}
	layers, ok := result.BannerLayers()
	if !ok || len(layers) != 1 {
		t.Fatalf("结果旗帜图案 = %+v (ok=%v), want 1 层", layers, ok)
	}
	if layers[0].Pattern != "minecraft:creeper" || layers[0].Color != 14 {
		t.Fatalf("结果图案 = %+v, want minecraft:creeper/14", layers[0])
	}

	// 取走结果：组件随光标物品下发给客户端。
	sendContainerClick(t, conn, windowID, 0, loomResultSlot, 0, protocol.ClickModePickup)
	packets = loomDrainPackets(t, conn)
	taken, seen := loomCursorFrom(t, packets)
	if !seen {
		t.Fatal("取走结果后未收到 Set Cursor Item")
	}
	if taken.ItemID != bannerID || taken.Count != 1 {
		t.Fatalf("光标物品 = %+v, want 1 个白色旗帜", taken)
	}
	takenLayers, ok := taken.BannerLayers()
	if !ok || len(takenLayers) != 1 || takenLayers[0].Pattern != "minecraft:creeper" || takenLayers[0].Color != 14 {
		t.Fatalf("光标旗帜图案 = %+v (ok=%v), want minecraft:creeper/14", takenLayers, ok)
	}

	// 消耗：旗帜 1 → 0（清空）、染料 2 → 1、图案物品 1 → 0（清空）。
	if got := player.getLoom().input(loomBannerSlot); !got.IsEmpty() {
		t.Fatalf("消耗后旗帜槽 = %+v, want 空", got)
	}
	if got := player.getLoom().input(loomDyeSlot); got.ItemID != dyeID || got.Count != 1 {
		t.Fatalf("消耗后染料槽 = %+v, want 1 个红色染料", got)
	}
	if got := player.getLoom().input(loomPatternSlot); !got.IsEmpty() {
		t.Fatalf("消耗后图案槽 = %+v, want 空", got)
	}
	if !player.getLoom().result().IsEmpty() {
		t.Fatal("输入不足时结果槽应为空")
	}
	if got := edgeInventoryCount(player, bannerID); got != 0 {
		t.Fatalf("物品栏中的旗帜 = %d, want 0（产物在光标上）", got)
	}

	// 关闭窗口：剩余染料归还物品栏，数量守恒。
	edgeSendContainerClose(t, conn, windowID)
	waitFor(t, func() bool { return player.getLoom() == nil }, "关闭后织布机窗口状态应清理")
	if got := edgeInventoryCount(player, dyeID); got != 1 {
		t.Fatalf("关闭后物品栏中的染料 = %d, want 1", got)
	}
}

// TestGameplayLoomRejectsInvalidInputs 验证织布机槽位校验（原版 Slot#mayPlace）：
// 非旗帜/非染料/非图案物品放入对应槽位被拒绝且不产生结果；图案下标越界被忽略；
// 合法组合后才产生带组件的结果。
func TestGameplayLoomRejectsInvalidInputs(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = []string{
		"minecraft:white_banner*1",
		"minecraft:red_dye*1",
		"minecraft:paper*1",
	}
	instance, conn := joinServer(t, cfg, "LoomReject")
	player := activeSession(t, instance, "LoomReject")
	bannerID := edgeItemID(t, "minecraft:white_banner")
	dyeID := edgeItemID(t, "minecraft:red_dye")
	paperID := edgeItemID(t, "minecraft:paper")

	windowID := loomOpen(t, instance, conn)
	loom := player.getLoom()
	if loom == nil {
		t.Fatal("织布机窗口未打开")
	}

	// 纸张不是旗帜/染料/图案物品：三个输入槽全部拒绝，物品留在光标上。
	sendContainerClick(t, conn, windowID, 0, 33, 0, protocol.ClickModePickup)
	for _, slot := range []int16{loomBannerSlot, loomDyeSlot, loomPatternSlot} {
		sendContainerClick(t, conn, windowID, 0, slot, 0, protocol.ClickModePickup)
	}
	loomDrainPackets(t, conn)
	for slot := 0; slot < loomResultSlot; slot++ {
		if got := loom.input(slot); !got.IsEmpty() {
			t.Fatalf("纸张被放进槽位 %d：%+v", slot, got)
		}
	}
	if got := player.getCursor(); got.ItemID != paperID || got.Count != 1 {
		t.Fatalf("被拒绝后光标 = %+v, want 1 张纸", got)
	}
	if !loom.result().IsEmpty() {
		t.Fatal("非法输入不应产生结果")
	}
	sendContainerClick(t, conn, windowID, 0, 33, 0, protocol.ClickModePickup) // 纸张放回快捷栏 2
	loomDrainPackets(t, conn)
	if got := player.getCursor(); !got.IsEmpty() {
		t.Fatalf("纸张应已放回物品栏，光标 = %+v", got)
	}

	// 旗帜只能进旗帜槽：染料槽与图案槽拒绝。
	sendContainerClick(t, conn, windowID, 0, 31, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomDyeSlot, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomPatternSlot, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomBannerSlot, 0, protocol.ClickModePickup)
	loomDrainPackets(t, conn)
	if got := loom.input(loomBannerSlot); got.ItemID != bannerID || got.Count != 1 {
		t.Fatalf("旗帜槽 = %+v, want 1 个白色旗帜", got)
	}
	if got := loom.input(loomDyeSlot); !got.IsEmpty() {
		t.Fatalf("染料槽接受了旗帜：%+v", got)
	}
	if got := loom.input(loomPatternSlot); !got.IsEmpty() {
		t.Fatalf("图案槽接受了旗帜：%+v", got)
	}

	// 染料只能进染料槽：旗帜槽与图案槽拒绝。
	sendContainerClick(t, conn, windowID, 0, 32, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomBannerSlot, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomPatternSlot, 0, protocol.ClickModePickup)
	sendContainerClick(t, conn, windowID, 0, loomDyeSlot, 0, protocol.ClickModePickup)
	loomDrainPackets(t, conn)
	if got := loom.input(loomBannerSlot); got.ItemID != bannerID || got.Count != 1 {
		t.Fatalf("旗帜槽被染料覆盖：%+v", got)
	}
	if got := loom.input(loomDyeSlot); got.ItemID != dyeID || got.Count != 1 {
		t.Fatalf("染料槽 = %+v, want 1 个红色染料", got)
	}

	// 没有图案物品时可选图案为 no_item_required 标签，需要客户端点选；
	// 尚未点选（或下标越界）时结果槽为空。
	patterns := registry.SyncTagEntries("minecraft:banner_pattern", "minecraft:no_item_required")
	if len(patterns) < 2 {
		t.Fatalf("no_item_required 图案数量 = %d, want >= 2", len(patterns))
	}
	if !loom.result().IsEmpty() {
		t.Fatal("未选择图案时结果槽应为空")
	}
	sendContainerButtonClick(t, conn, windowID, int32(len(patterns)))
	outOfRange := loomDrainPackets(t, conn)
	if !loom.result().IsEmpty() {
		t.Fatal("越界图案下标不应产生结果")
	}
	if values := loomPropertyValues(t, outOfRange, windowID); len(values) != 0 {
		t.Fatalf("越界图案下标不应同步选择值，得到 %v", values)
	}

	// 合法点选后产生结果：图案取 no_item_required 标签的第一项，颜色为染料红色。
	wantPattern, ok := patternByID(patterns[0])
	if !ok {
		t.Fatalf("缺少图案注册名（ID %d）", patterns[0])
	}
	sendContainerButtonClick(t, conn, windowID, 0)
	packets := loomDrainPackets(t, conn)
	if values := loomPropertyValues(t, packets, windowID); len(values) == 0 || values[len(values)-1] != 0 {
		t.Fatalf("图案选择属性 = %v, want 最后一个值为 0", values)
	}
	result, seen := loomSlotsByIndex(t, packets)[loomResultSlot]
	if !seen {
		t.Fatal("点选图案后未发送结果槽内容")
	}
	layers, ok := result.BannerLayers()
	if !ok || len(layers) != 1 {
		t.Fatalf("结果旗帜图案 = %+v (ok=%v), want 1 层", layers, ok)
	}
	if layers[0].Pattern != wantPattern || layers[0].Color != 14 {
		t.Fatalf("结果图案 = %+v, want %s/14", layers[0], wantPattern)
	}
}
