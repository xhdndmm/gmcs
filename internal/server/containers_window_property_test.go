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
	"gmcs/internal/world"
)

// 熔炉/酿造台窗口属性（Set Container Property）同步测试（S9.88）：
//   - 打开窗口时下发全部初始属性（燃烧剩余/总量、烹饪进度/总量；酿造进度/燃料）；
//   - tick 推进时只下发值变化的属性；
//   - 值未变化时重复同步不重发属性；
//   - 关闭再打开窗口重新下发全部属性。
//
// 槽位（Set Container Slot）同步仍是逐 tick 全量下发（既有行为，不在本测试范围）。
// 客户端视觉未验证：这里只断言服务端下发的数据包。

// containerPropertySettleWindow 是判定“连接上没有更多数据包”的静默窗口。
const containerPropertySettleWindow = 500 * time.Millisecond

// windowPropertyPacket 是一个已解码的 Set Container Property 包。
type windowPropertyPacket struct {
	windowID int32
	index    int16
	value    int16
}

// decodeWindowPropertyPacket 解析 Set Container Property 包。
func decodeWindowPropertyPacket(t *testing.T, payload []byte) windowPropertyPacket {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload) // 包 ID
	if err != nil {
		t.Fatal(err)
	}
	windowID, size, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += size
	index, offset, err := protocol.DecodeInt16(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	value, _, err := protocol.DecodeInt16(payload, offset)
	if err != nil {
		t.Fatal(err)
	}
	return windowPropertyPacket{windowID: windowID, index: index, value: value}
}

// readWindowPropertyPackets 依次读取 count 个窗口属性包（跳过其他数据包）。
func readWindowPropertyPackets(t *testing.T, conn net.Conn, count int) []windowPropertyPacket {
	t.Helper()
	packets := make([]windowPropertyPacket, 0, count)
	for i := 0; i < count; i++ {
		packets = append(packets, decodeWindowPropertyPacket(t,
			expectPlayPacket(t, conn, protocol.PlayPacketIDSetContainerProperty)))
	}
	return packets
}

// collectPlayPacketIDs 收集静默窗口内到达的数据包 ID（超时结束）；同时清空
// 连接上已排队的数据包，便于后续断言。
func collectPlayPacketIDs(conn net.Conn) []int32 {
	ids := make([]int32, 0, 8)
	if err := conn.SetReadDeadline(time.Now().Add(containerPropertySettleWindow)); err != nil {
		return ids
	}
	for {
		id, _, err := readPlayPacketWithTimeout(conn)
		if err != nil {
			break
		}
		ids = append(ids, id)
	}
	_ = conn.SetReadDeadline(time.Now().Add(playPacketTimeout))
	return ids
}

// countPlayPacketID 统计 ids 中指定包 ID 的出现次数。
func countPlayPacketID(ids []int32, want int32) int {
	count := 0
	for _, id := range ids {
		if id == want {
			count++
		}
	}
	return count
}

// newFurnacePropertyServer 加入服务器并放置一个装好原料与燃料的熔炉。
func newFurnacePropertyServer(t *testing.T, name string) (*Server, net.Conn, int, int, int, *furnaceState) {
	t.Helper()
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, name)
	ironOre := mustItemID(t, "minecraft:iron_ore")
	coal := mustItemID(t, "minecraft:coal")
	x, y, z := placeFurnace(t, instance, "minecraft:furnace")
	state := instance.registerFurnace(world.DimensionOverworld, x, y, z)
	if state == nil {
		t.Fatal("熔炉状态注册失败")
	}
	state.mu.Lock()
	state.slots[furnaceInputSlot] = item.Stack{ItemID: ironOre, Count: 1}
	state.slots[furnaceFuelSlot] = item.Stack{ItemID: coal, Count: 1}
	state.mu.Unlock()
	return instance, conn, x, y, z, state
}

// openFurnacePropertyWindow 通过真实协议打开熔炉窗口，返回窗口编号。
func openFurnacePropertyWindow(t *testing.T, conn net.Conn, x, y, z int) int32 {
	t.Helper()
	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)
	return windowID
}

// furnacePropertyValues 读取熔炉状态的 4 项窗口属性（与包内顺序一致）。
func furnacePropertyValues(state *furnaceState) [4]int16 {
	return furnaceWindowProperties(state)
}

// TestFurnaceOpenSendsInitialWindowProperties 验证打开熔炉窗口时下发 4 项初始
// 属性（0 燃烧剩余、1 燃料总时长、2 烹饪进度、3 烹饪总时长），值取当前状态。
func TestFurnaceOpenSendsInitialWindowProperties(t *testing.T) {
	_, conn, x, y, z, state := newFurnacePropertyServer(t, "FurnaceInit")
	state.mu.Lock()
	state.burnRemaining = 40
	state.burnTotal = 80
	state.cookProgress = 10
	state.cookTotal = 200
	state.mu.Unlock()

	windowID := openFurnacePropertyWindow(t, conn, x, y, z)
	want := furnacePropertyValues(state)
	packets := readWindowPropertyPackets(t, conn, len(want))
	for i, packet := range packets {
		if packet.windowID != windowID || packet.index != int16(i) || packet.value != want[i] {
			t.Fatalf("初始属性包 %d = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 %d, 值 %d)",
				i, packet.windowID, packet.index, packet.value, windowID, i, want[i])
		}
	}
	if want != [4]int16{40, 80, 10, 200} {
		t.Fatalf("初始属性值 = %v, want [40 80 10 200]", want)
	}
}

// TestFurnaceTickSendsChangedWindowPropertiesOnly 验证点燃后的熔炉 tick 只下发
// 变化的属性，值不变的属性不重发；状态未变化时重复同步不发属性包。
func TestFurnaceTickSendsChangedWindowPropertiesOnly(t *testing.T) {
	instance, conn, x, y, z, state := newFurnacePropertyServer(t, "FurnaceTick")
	windowID := openFurnacePropertyWindow(t, conn, x, y, z)

	// 打开时尚未点燃：4 项属性全为 0。
	for i, packet := range readWindowPropertyPackets(t, conn, 4) {
		if packet.windowID != windowID || packet.index != int16(i) || packet.value != 0 {
			t.Fatalf("打开时属性包 %d = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 %d, 值 0)",
				i, packet.windowID, packet.index, packet.value, windowID, i)
		}
	}
	_ = collectPlayPacketIDs(conn)

	// 第 1 tick：点燃燃料并推进烹饪 → 4 项全部变化。
	instance.tickFurnaces()
	want := furnacePropertyValues(state)
	if want[0] <= 0 || want[1] <= 0 || want[2] <= 0 || want[3] <= 0 {
		t.Fatalf("点燃后属性 = %v, want 全部为正", want)
	}
	for i, packet := range readWindowPropertyPackets(t, conn, 4) {
		if packet.windowID != windowID || packet.index != int16(i) || packet.value != want[i] {
			t.Fatalf("第 1 tick 属性包 %d = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 %d, 值 %d)",
				i, packet.windowID, packet.index, packet.value, windowID, i, want[i])
		}
	}
	_ = collectPlayPacketIDs(conn)

	// 第 2 tick：只有燃烧剩余（0）与烹饪进度（2）变化；燃料总时长与烹饪
	// 总时长不变，不得重发。
	instance.tickFurnaces()
	want = furnacePropertyValues(state)
	changed := readWindowPropertyPackets(t, conn, 2)
	if changed[0].index != 0 || changed[0].value != want[0] || changed[0].windowID != windowID {
		t.Fatalf("第 2 tick 首个属性包 = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 0, 值 %d)",
			changed[0].windowID, changed[0].index, changed[0].value, windowID, want[0])
	}
	if changed[1].index != 2 || changed[1].value != want[2] || changed[1].windowID != windowID {
		t.Fatalf("第 2 tick 第二个属性包 = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 2, 值 %d)",
			changed[1].windowID, changed[1].index, changed[1].value, windowID, want[2])
	}
	_ = collectPlayPacketIDs(conn)

	// 状态未变化时重复同步：不得再下发任何属性包。
	player := activeSession(t, instance, "FurnaceTick")
	container := player.connContainer()
	if container == nil || container.furnace != state {
		t.Fatal("熔炉窗口未打开")
	}
	instance.broadcastFurnaceUpdate(container)
	instance.broadcastFurnaceUpdate(container)
	ids := collectPlayPacketIDs(conn)
	if got := countPlayPacketID(ids, protocol.PlayPacketIDSetContainerProperty); got != 0 {
		t.Fatalf("属性未变化时仍下发了 %d 个窗口属性包", got)
	}

	// 熄火且烹饪进度回退到 0 后，tick 不再产生变化 → 不下发属性包。
	state.mu.Lock()
	state.burnRemaining = 0
	state.cookProgress = 0
	state.slots[furnaceInputSlot] = item.Empty()
	state.slots[furnaceFuelSlot] = item.Empty()
	state.mu.Unlock()
	instance.tickFurnaces()
	_ = collectPlayPacketIDs(conn)
	instance.tickFurnaces()
	ids = collectPlayPacketIDs(conn)
	if got := countPlayPacketID(ids, protocol.PlayPacketIDSetContainerProperty); got != 0 {
		t.Fatalf("静止熔炉 tick 下发了 %d 个窗口属性包", got)
	}
}

// TestFurnaceWindowPropertiesResentAfterReopen 验证关闭再打开熔炉窗口时重新
// 下发全部属性（即使属性值与关闭前相同）。
func TestFurnaceWindowPropertiesResentAfterReopen(t *testing.T) {
	instance, conn, x, y, z, state := newFurnacePropertyServer(t, "FurnaceReopen")
	firstWindow := openFurnacePropertyWindow(t, conn, x, y, z)
	_ = readWindowPropertyPackets(t, conn, 4)
	_ = collectPlayPacketIDs(conn)

	// 产生非零进度，使窗口属性有实际取值后再关闭。
	instance.tickFurnaces()
	want := furnacePropertyValues(state)
	if want[0] <= 0 {
		t.Fatalf("tick 后燃烧剩余 = %d, want 正数", want[0])
	}
	_ = readWindowPropertyPackets(t, conn, 4)
	_ = collectPlayPacketIDs(conn)

	player := activeSession(t, instance, "FurnaceReopen")
	instance.closeContainer(player, false)
	_ = collectPlayPacketIDs(conn)

	secondWindow := openFurnacePropertyWindow(t, conn, x, y, z)
	if secondWindow == firstWindow {
		t.Fatalf("重新打开的窗口编号 = %d, want 新编号", secondWindow)
	}
	packets := readWindowPropertyPackets(t, conn, 4)
	want = furnacePropertyValues(state)
	for i, packet := range packets {
		if packet.windowID != secondWindow || packet.index != int16(i) || packet.value != want[i] {
			t.Fatalf("重新打开后属性包 %d = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 %d, 值 %d)",
				i, packet.windowID, packet.index, packet.value, secondWindow, i, want[i])
		}
	}
}

// TestBrewingWindowPropertiesSync 验证酿造台窗口属性：打开时下发酿造进度与
// 燃料次数；酿造 tick 只下发变化项；值未变化时不重发。
func TestBrewingWindowPropertiesSync(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "BrewingProps")

	potion := mustItemID(t, "minecraft:potion")
	wart := mustItemID(t, "minecraft:nether_wart")
	blaze := mustItemID(t, "minecraft:blaze_powder")

	x, y, z, state := placeBrewingStand(t, instance)
	state.mu.Lock()
	state.slots[0] = item.Stack{ItemID: potion, Count: 1} // 水瓶（无组件 = 默认水）
	state.slots[3] = item.Stack{ItemID: wart, Count: 1}
	state.slots[4] = item.Stack{ItemID: blaze, Count: 1}
	state.mu.Unlock()

	sendUseItemOn(t, conn, x, y, z, 1)
	windowID, _ := openScreen(t, conn)
	expectPlayPacket(t, conn, protocol.PlayPacketIDContainerSetContent)

	// 打开时：0 酿造进度、1 剩余燃料次数，均为 0。
	for i, packet := range readWindowPropertyPackets(t, conn, 2) {
		if packet.windowID != windowID || packet.index != int16(i) || packet.value != 0 {
			t.Fatalf("打开时属性包 %d = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 %d, 值 0)",
				i, packet.windowID, packet.index, packet.value, windowID, i)
		}
	}
	_ = collectPlayPacketIDs(conn)

	// 第 1 tick：补充燃料并开始酿造 → 进度与燃料次数都变化。
	instance.tickBrewing(state)
	instance.refreshBrewingWindow(state)
	want := brewingWindowProperties(state)
	if want != [2]int16{brewingTimeTicks, brewingFuelUses - 1} {
		t.Fatalf("开始酿造后属性 = %v, want [%d %d]", want, brewingTimeTicks, brewingFuelUses-1)
	}
	for i, packet := range readWindowPropertyPackets(t, conn, 2) {
		if packet.windowID != windowID || packet.index != int16(i) || packet.value != want[i] {
			t.Fatalf("第 1 tick 属性包 %d = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 %d, 值 %d)",
				i, packet.windowID, packet.index, packet.value, windowID, i, want[i])
		}
	}
	_ = collectPlayPacketIDs(conn)

	// 第 2 tick：只有酿造进度变化，燃料次数不重发。
	instance.tickBrewing(state)
	instance.refreshBrewingWindow(state)
	want = brewingWindowProperties(state)
	progress := readWindowPropertyPackets(t, conn, 1)
	if progress[0].windowID != windowID || progress[0].index != 0 || progress[0].value != want[0] {
		t.Fatalf("第 2 tick 属性包 = (窗口 %d, 索引 %d, 值 %d), want (窗口 %d, 索引 0, 值 %d)",
			progress[0].windowID, progress[0].index, progress[0].value, windowID, want[0])
	}
	_ = collectPlayPacketIDs(conn)

	// 状态未变化时重复同步：不得再下发属性包。
	instance.refreshBrewingWindow(state)
	ids := collectPlayPacketIDs(conn)
	if got := countPlayPacketID(ids, protocol.PlayPacketIDSetContainerProperty); got != 0 {
		t.Fatalf("属性未变化时仍下发了 %d 个窗口属性包", got)
	}
}
