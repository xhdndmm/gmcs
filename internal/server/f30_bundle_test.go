//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 收纳袋（minecraft:bundle）F30 交互测试。
//
// 覆盖 4 个独立行为（第 5 个“按内容列表下标取出”见 internal/item/f30_bundle_test.go）：
//   - 选中条目（handleSelectBundleItem 的服务端状态 + 取出选中项）；
//   - 长按连续取出（每 2 tick 一件、200 tick 上限、切换快捷栏/松开取消）；
//   - 交互音效（insert / insert_fail / remove_one）；
//   - 窗口右键把光标物品点入收纳袋 / 光标收纳袋把槽位物品存入。
//
// 原版依据：1.21.11 BundleItem.onUseTick 每 2 tick 取出一件、最长 200 tick；
// ServerboundSelectBundleItemPacket 按槽位保存选中条目；窗口点击由
// BundleItem.overrideStackedOnOther/overrideOtherStackedOnMe 处理。
// 未验证：真实客户端数据包（协议层未解析 ServerboundSelectBundleItemPacket）
// 与客户端收纳袋界面。

// f30BundleTestServer 创建带临时世界目录的测试服务器。
func f30BundleTestServer(t *testing.T) *Server {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if gameWorld := instance.worldFor(world.DimensionOverworld); gameWorld != nil {
			_ = gameWorld.Close()
		}
	})
	return instance
}

// f30BundleTestPlayer 创建只写内存缓冲的已加入玩家，并登记到玩家快照，
// 使音效广播（writeToNearbyPlayers）能到达该玩家。
func f30BundleTestPlayer(t *testing.T, instance *Server) (*session, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	player := &session{writer: buf, server: instance, health: maxPlayerHealth, food: maxPlayerFood}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0.5, y: 64, z: 0.5})
	players := []*session{player}
	instance.playersSnap.Store(&players)
	return player, buf
}

// f30BundleTestStack 返回指定注册名与数量的堆栈。
func f30BundleTestStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatal(err)
	}
	return stack
}

// f30BundleTestContents 返回收纳袋内容；负载损坏时失败。
func f30BundleTestContents(t *testing.T, player *session, slot int) []item.Stack {
	t.Helper()
	items, ok := player.inventory.Get(slot).BundleContents()
	if !ok {
		t.Fatalf("收纳袋 bundle_contents 组件无法解析：%+v", player.inventory.Get(slot).Components)
	}
	return items
}

// f30BundleTestInventoryCount 返回物品栏中指定物品的总数量（不含 exclude 槽位）。
func f30BundleTestInventoryCount(player *session, itemID int32, exclude int) int32 {
	var total int32
	for slot, stack := range player.inventory.Slots() {
		if slot == exclude || stack.ItemID != itemID {
			continue
		}
		total += stack.Count
	}
	return total
}

// f30BundleTestSelection 返回槽位的选中条目下标（无选择时 ok=false）。
func f30BundleTestSelection(player *session, slot int) (int, bool) {
	player.useMu.Lock()
	defer player.useMu.Unlock()
	index, ok := player.bundleSelection[slot]
	return index, ok
}

// f30BundleTestUsing 返回长按取出是否进行中。
func f30BundleTestUsing(player *session) bool {
	player.useMu.Lock()
	defer player.useMu.Unlock()
	return player.bundleUsing
}

// f30BundleTestReadPackets 解码缓冲区中已写出的全部数据包。
func f30BundleTestReadPackets(t *testing.T, buf *bytes.Buffer) [][]byte {
	t.Helper()
	var packets [][]byte
	for {
		packet, err := protocol.ReadPacketWithCompression(buf, compressionThreshold)
		if err != nil {
			return packets
		}
		packets = append(packets, packet)
	}
}

// f30BundleTestSound 返回指定音效事件的 Sound Effect 包。
func f30BundleTestSound(t *testing.T, name string, x, y, z float64) []byte {
	t.Helper()
	soundID, ok := registry.StaticEntryID("minecraft:sound_event", name)
	if !ok {
		t.Fatalf("缺少音效事件 %s", name)
	}
	return protocol.EncodeSoundEffect(soundID, protocol.SoundCategoryPlayer, x, y, z, 1, 1, 0)
}

// f30BundleTestHasPacket 报告已解码数据包中是否出现 want。
func f30BundleTestHasPacket(packets [][]byte, want []byte) bool {
	for _, packet := range packets {
		if bytes.Equal(packet, want) {
			return true
		}
	}
	return false
}

// TestF30BundleSelectionTakesSelectedEntry 验证服务端保存的选中条目会驱动
// 右键取出：选中下标 1 时取出第 2 条条目；条目取空后选择失效并回退到首项；
// 越界索引、非收纳袋槽位不改变选择。
func TestF30BundleSelectionTakesSelectedEntry(t *testing.T) {
	instance := f30BundleTestServer(t)
	player, _ := f30BundleTestPlayer(t, instance)

	dirt := f30BundleTestStack(t, "minecraft:dirt", 2)
	stone := f30BundleTestStack(t, "minecraft:stone", 1)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot,
		f30BundleTestStack(t, "minecraft:bundle", 1).WithBundleContents([]item.Stack{stone, dirt}))

	if instance.handleSelectBundleItem(player, slot, 5) {
		t.Fatal("越界索引不应被接受")
	}
	if instance.handleSelectBundleItem(player, item.SlotOffhand, 0) {
		t.Fatal("非收纳袋槽位不应被接受")
	}
	if !instance.handleSelectBundleItem(player, slot, 1) {
		t.Fatal("选中下标 1 失败")
	}

	// 右键取出选中条目（下标 1 = 泥土）。
	instance.handleUseItem(player, 0)
	if got := f30BundleTestInventoryCount(player, dirt.ItemID, slot); got != 1 {
		t.Fatalf("取出的泥土 = %d，期望 1", got)
	}
	items := f30BundleTestContents(t, player, slot)
	if len(items) != 2 || !items[0].Equal(stone) || items[1].Count != 1 {
		t.Fatalf("取出后内容 = %+v，期望 [石头, 1 个泥土]", items)
	}
	if index, ok := f30BundleTestSelection(player, slot); !ok || index != 1 {
		t.Fatalf("选中条目仍存在时应保留选择（index=%d, ok=%v）", index, ok)
	}

	// 再取一条：泥土条目被取空，选择清除。
	instance.handleUseItem(player, 0)
	items = f30BundleTestContents(t, player, slot)
	if len(items) != 1 || !items[0].Equal(stone) {
		t.Fatalf("取空泥土后内容 = %+v，期望只剩石头", items)
	}
	if _, ok := f30BundleTestSelection(player, slot); ok {
		t.Fatal("选中条目被取空后应清除选择")
	}

	// 未选中时回退到首项（最后存入的石头）。
	instance.handleUseItem(player, 0)
	if got := f30BundleTestInventoryCount(player, stone.ItemID, slot); got != 1 {
		t.Fatalf("取出的石头 = %d，期望 1", got)
	}
	if items = f30BundleTestContents(t, player, slot); len(items) != 0 {
		t.Fatalf("取空后内容 = %+v，期望空", items)
	}
}

// TestF30BundleHoldTakesEveryTwoTicks 验证长按取出：每 2 tick（100ms）取出一件，
// 200 tick 后停止；松开使用键（cancelUseItem）与切换快捷栏都会停止。
func TestF30BundleHoldTakesEveryTwoTicks(t *testing.T) {
	instance := f30BundleTestServer(t)
	player, _ := f30BundleTestPlayer(t, instance)

	stone := f30BundleTestStack(t, "minecraft:stone", 4)
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, f30BundleTestStack(t, "minecraft:bundle", 1).WithBundleContents([]item.Stack{stone}))

	base := time.Now()
	player.startBundleUse(slot, base)
	player.updateBundleUseAt(base.Add(50 * time.Millisecond))
	if items := f30BundleTestContents(t, player, slot); len(items) != 1 || items[0].Count != 4 {
		t.Fatalf("未到 2 tick 时内容 = %+v，期望 4 个石头不变", items)
	}

	player.updateBundleUseAt(base.Add(bundleUseInterval))
	if items := f30BundleTestContents(t, player, slot); len(items) != 1 || items[0].Count != 3 {
		t.Fatalf("第一个 2 tick 后内容 = %+v，期望 3 个石头", items)
	}
	if got := f30BundleTestInventoryCount(player, stone.ItemID, slot); got != 1 {
		t.Fatalf("第一个 2 tick 后背包石头 = %d，期望 1", got)
	}

	player.updateBundleUseAt(base.Add(150 * time.Millisecond))
	if items := f30BundleTestContents(t, player, slot); items[0].Count != 3 {
		t.Fatalf("未到下一次 2 tick 时内容 = %+v，期望仍是 3 个石头", items)
	}
	player.updateBundleUseAt(base.Add(2 * bundleUseInterval))
	if items := f30BundleTestContents(t, player, slot); items[0].Count != 2 {
		t.Fatalf("第二个 2 tick 后内容 = %+v，期望 2 个石头", items)
	}

	// 松开使用键：不再继续取出。
	player.cancelUseItem()
	player.updateBundleUseAt(base.Add(time.Second))
	if items := f30BundleTestContents(t, player, slot); items[0].Count != 2 {
		t.Fatalf("松开使用键后内容 = %+v，期望 2 个石头不变", items)
	}
	if f30BundleTestUsing(player) {
		t.Fatal("松开使用键后长按状态应结束")
	}

	// 200 tick 上限：到达截止时刻即停止，不再取出。
	player.startBundleUse(slot, base)
	player.updateBundleUseAt(base.Add(bundleUseDuration))
	if items := f30BundleTestContents(t, player, slot); items[0].Count != 2 {
		t.Fatalf("到达 200 tick 上限后内容 = %+v，期望 2 个石头不变", items)
	}
	if f30BundleTestUsing(player) {
		t.Fatal("到达 200 tick 上限后长按状态应结束")
	}

	// 切换快捷栏：停止长按，不取出。
	player.startBundleUse(slot, base)
	player.setSelectedHotbarSlot(slot + 1)
	player.updateBundleUseAt(base.Add(bundleUseInterval))
	if items := f30BundleTestContents(t, player, slot); items[0].Count != 2 {
		t.Fatalf("切换快捷栏后内容 = %+v，期望 2 个石头不变", items)
	}
	if f30BundleTestUsing(player) {
		t.Fatal("切换快捷栏后长按状态应结束")
	}

	// 取到最后一件后自动停止。
	player.setSelectedHotbarSlot(slot)
	player.inventory.Set(slot,
		f30BundleTestStack(t, "minecraft:bundle", 1).WithBundleContents([]item.Stack{f30BundleTestStack(t, "minecraft:stone", 1)}))
	player.startBundleUse(slot, base)
	player.updateBundleUseAt(base.Add(bundleUseInterval))
	if items := f30BundleTestContents(t, player, slot); len(items) != 0 {
		t.Fatalf("取最后一件后内容 = %+v，期望空", items)
	}
	if f30BundleTestUsing(player) {
		t.Fatal("取空收纳袋后长按状态应结束")
	}
}

// TestF30BundleInteractionSounds 验证收纳袋交互音效：存入播放 insert、容量
// 不足播放 insert_fail、取出播放 remove_one（原版 SoundSource.PLAYERS 事件）。
func TestF30BundleInteractionSounds(t *testing.T) {
	instance := f30BundleTestServer(t)
	player, buf := f30BundleTestPlayer(t, instance)
	x, y, z, _, _ := player.playerPosition()

	insert := f30BundleTestSound(t, "minecraft:item.bundle.insert", x, y, z)
	insertFail := f30BundleTestSound(t, "minecraft:item.bundle.insert_fail", x, y, z)
	removeOne := f30BundleTestSound(t, "minecraft:item.bundle.remove_one", x, y, z)

	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, f30BundleTestStack(t, "minecraft:bundle", 1))
	player.inventory.Set(item.SlotOffhand, f30BundleTestStack(t, "minecraft:stone", 5))

	buf.Reset()
	instance.handleUseItem(player, 0)
	if packets := f30BundleTestReadPackets(t, buf); !f30BundleTestHasPacket(packets, insert) {
		t.Fatal("存入成功应播放 item.bundle.insert")
	}

	buf.Reset()
	instance.handleUseItem(player, 0) // 副手空 → 取出一件
	if packets := f30BundleTestReadPackets(t, buf); !f30BundleTestHasPacket(packets, removeOne) {
		t.Fatal("取出应播放 item.bundle.remove_one")
	}

	// 容量已满：再存入播放 insert_fail，副手物品保持原样。
	player.inventory.Set(slot,
		f30BundleTestStack(t, "minecraft:bundle", 1).WithBundleContents([]item.Stack{
			f30BundleTestStack(t, "minecraft:stone", 64),
		}))
	player.inventory.Set(item.SlotOffhand, f30BundleTestStack(t, "minecraft:stone", 1))
	buf.Reset()
	instance.handleUseItem(player, 0)
	if packets := f30BundleTestReadPackets(t, buf); !f30BundleTestHasPacket(packets, insertFail) {
		t.Fatal("容量不足时应播放 item.bundle.insert_fail")
	}
	if offhand := player.inventory.Get(item.SlotOffhand); offhand.Count != 1 || offhand.ItemID != f30BundleTestStack(t, "minecraft:stone", 1).ItemID {
		t.Fatalf("容量不足时副手 = %+v，期望原样保留", offhand)
	}
}

// TestF30BundleContainerClickTransfers 验证窗口右键转移：光标物品点入收纳袋
// （权重/堆叠合并）、光标收纳袋把槽位物品存入；左键点击与右键空槽位放置
// 仍是普通点击行为。
func TestF30BundleContainerClickTransfers(t *testing.T) {
	instance := f30BundleTestServer(t)
	player, _ := f30BundleTestPlayer(t, instance)

	bundleSlot := player.selectedHotbarSlot()             // 物品栏槽位 0
	menuSlot := int16(36 + bundleSlot)                    // 窗口 0 的快捷栏槽位
	stone := f30BundleTestStack(t, "minecraft:stone", 10) // 光标物品
	player.inventory.Set(bundleSlot, f30BundleTestStack(t, "minecraft:bundle", 1))

	// 光标 10 个石头 → 右键收纳袋槽位：全部存入，光标清空。
	player.setCursor(stone)
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: protocol.PlayerInventoryWindowID, StateID: player.windowState,
		Slot: menuSlot, Mode: protocol.ClickModePickup, MouseButton: 1,
	})
	if cursor := player.getCursor(); !cursor.IsEmpty() {
		t.Fatalf("存入后光标 = %+v，期望空", cursor)
	}
	items := f30BundleTestContents(t, player, bundleSlot)
	if len(items) != 1 || !items[0].Equal(stone) {
		t.Fatalf("存入后内容 = %+v，期望 10 个石头", items)
	}

	// 光标 5 个泥土 → 再右键同一收纳袋槽位：新条目放到列表首项。
	dirt := f30BundleTestStack(t, "minecraft:dirt", 5)
	player.setCursor(dirt)
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: protocol.PlayerInventoryWindowID, StateID: player.windowState,
		Slot: menuSlot, Mode: protocol.ClickModePickup, MouseButton: 1,
	})
	items = f30BundleTestContents(t, player, bundleSlot)
	if len(items) != 2 || !items[0].Equal(dirt) || !items[1].Equal(stone) {
		t.Fatalf("收纳袋内容 = %+v，期望 [5 个泥土, 10 个石头]", items)
	}

	// 光标拿起收纳袋 → 右键有物品的槽位：把槽位物品存入光标收纳袋。
	bundle := player.inventory.Get(bundleSlot)
	player.inventory.Set(bundleSlot, item.Empty())
	player.setCursor(bundle)
	slotWithDirt := bundleSlot + 2 // 物品栏槽位 2 → 窗口槽位 38
	player.inventory.Set(slotWithDirt, f30BundleTestStack(t, "minecraft:dirt", 3))
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: protocol.PlayerInventoryWindowID, StateID: player.windowState,
		Slot: int16(36 + slotWithDirt), Mode: protocol.ClickModePickup, MouseButton: 1,
	})
	if stack := player.inventory.Get(slotWithDirt); !stack.IsEmpty() {
		t.Fatalf("存入后槽位 = %+v，期望空", stack)
	}
	cursorItems, ok := player.getCursor().BundleContents()
	if !ok || len(cursorItems) != 2 || cursorItems[0].Count != 8 || cursorItems[1].Count != 10 {
		t.Fatalf("光标收纳袋内容 = %+v，期望 [8 个泥土, 10 个石头]", cursorItems)
	}

	// 光标收纳袋 + 右键空槽位：仍是普通放置，不被钩子拦截。
	emptySlot := bundleSlot + 1 // 物品栏槽位 1 → 窗口槽位 37
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: protocol.PlayerInventoryWindowID, StateID: player.windowState,
		Slot: int16(36 + emptySlot), Mode: protocol.ClickModePickup, MouseButton: 1,
	})
	if cursor := player.getCursor(); !cursor.IsEmpty() {
		t.Fatalf("放置后光标 = %+v，期望空", cursor)
	}
	if stack := player.inventory.Get(emptySlot); !stack.IsBundle() {
		t.Fatalf("右键空槽位后 = %+v，期望放置收纳袋", stack)
	}

	// 左键点击收纳袋槽位仍是普通拾取。
	instance.handleContainerClick(player, protocol.ContainerClick{
		WindowID: protocol.PlayerInventoryWindowID, StateID: player.windowState,
		Slot: int16(36 + emptySlot), Mode: protocol.ClickModePickup, MouseButton: 0,
	})
	if cursor := player.getCursor(); !cursor.IsBundle() || cursor.Count != 1 {
		t.Fatalf("左键拾取后光标 = %+v，期望 1 个收纳袋", cursor)
	}
	if stack := player.inventory.Get(emptySlot); !stack.IsEmpty() {
		t.Fatalf("左键拾取后槽位 = %+v，期望空", stack)
	}
}
