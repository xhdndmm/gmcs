//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 书与笔 / 成书服务端行为测试（F31）。
//
// 覆盖 5 个独立行为：
//   - Edit Book 无标题分支：更新 writable_book_content 并同步槽位；
//   - Edit Book 有标题分支：签名为 written_book（作者/代数 0/resolved=false）；
//   - 成书/书与笔的讲台页数与翻页（原版 LecternBlockEntity.getPageCount 同时
//     识别 written_book_content 与 writable_book_content）；
//   - 讲台与雕纹书架都接受书与笔/成书（lectern_books / bookshelf_books 标签）；
//   - 两种书组件经 players.json 与容器槽位往返后保持不变。
//
// 原版依据：1.21.11 ServerboundEditBookPacket、
// ServerGamePacketListenerImpl.handleEditBook、LecternBlockEntity.getPageCount。
// 未验证：真实客户端过滤文本；packet ID/字段按 1.21.11（协议 774）协议页，
// 为 0x17、slot（快捷栏槽位或副手 40）。

// f31BookTestServer 创建带临时世界目录的测试服务器。
func f31BookTestServer(t *testing.T) *Server {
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

// f31BookTestPlayer 创建只写内存缓冲的已加入玩家，并登记到玩家快照。
func f31BookTestPlayer(t *testing.T, instance *Server, name string) (*session, *bytes.Buffer) {
	t.Helper()
	buf := &bytes.Buffer{}
	player := &session{
		writer: buf, server: instance, name: name,
		health: maxPlayerHealth, food: maxPlayerFood,
	}
	player.joined.Store(true)
	player.pose.Store(&playerPose{dim: world.DimensionOverworld, x: 0.5, y: 64, z: 0.5})
	players := []*session{player}
	instance.playersSnap.Store(&players)
	return player, buf
}

// f31BookTestStack 返回指定注册名与数量的堆栈。
func f31BookTestStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatal(err)
	}
	return stack
}

// f31BookTestWritable 返回带页列表的书与笔。
func f31BookTestWritable(t *testing.T, pages []string) item.Stack {
	t.Helper()
	return f31BookTestStack(t, "minecraft:writable_book", 1).WithWritableBookPages(pages)
}

// f31BookTestWritten 返回由书与笔签名得到的成书。
func f31BookTestWritten(t *testing.T, pages []string) item.Stack {
	t.Helper()
	written, ok := f31BookTestWritable(t, pages).SignWritableBook("F31 Book", "F31Author")
	if !ok {
		t.Fatal("构造测试成书失败")
	}
	return written
}

// f31BookTestEditPacket 编码 Edit Book 包（slot 为快捷栏槽位或副手 40；
// title=nil 表示只编辑页列表）。
func f31BookTestEditPacket(slot int, pages []string, title *string) []byte {
	packet := protocol.AppendVarInt(nil, playServerboundPacketIDEditBook)
	packet = protocol.AppendVarInt(packet, int32(slot))
	packet = protocol.AppendVarInt(packet, int32(len(pages)))
	for _, page := range pages {
		packet = protocol.AppendString(packet, page)
	}
	if title == nil {
		return protocol.AppendBool(packet, false)
	}
	packet = protocol.AppendBool(packet, true)
	return protocol.AppendString(packet, *title)
}

// f31BookTestReadPackets 解码缓冲区中已写出的全部数据包。
func f31BookTestReadPackets(t *testing.T, buf *bytes.Buffer) [][]byte {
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

// f31BookTestHasSlotUpdate 报告数据包中是否有指定槽位的 Set Player Inventory。
func f31BookTestHasSlotUpdate(packets [][]byte, slot int32) bool {
	for _, packet := range packets {
		packetID, offset, err := protocol.DecodeVarInt(packet)
		if err != nil || packetID != protocol.PlayPacketIDSetPlayerInventory {
			continue
		}
		got, _, err := protocol.DecodeVarInt(packet[offset:])
		if err == nil && got == slot {
			return true
		}
	}
	return false
}

// f31BookTestPlaceLectern 在出生点附近放置讲台并写入书与方块实体。
func f31BookTestPlaceLectern(t *testing.T, instance *Server, book item.Stack) [3]int {
	t.Helper()
	state, ok := registry.BlockStateIDs["minecraft:lectern"]
	if !ok {
		t.Fatal("缺少讲台方块状态")
	}
	if withBook, ok := registry.LecternStateWithBook(state, true); ok {
		state = withBook
	}
	x, y, z := buildSpotNearSpawn(t, instance)
	gameWorld := instance.testWorld()
	if !gameWorld.SetBlock(x, y, z, state) {
		t.Fatal("无法放置讲台")
	}
	typeID, ok := registry.StaticEntryID("minecraft:block_entity_type", "minecraft:lectern")
	if !ok {
		t.Fatal("缺少讲台方块实体类型")
	}
	entity, err := gameWorld.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	entity.TypeID = typeID
	entity.Items = []world.ContainerItem{containerItemFromStack(book)}
	entity.LecternPage = 0
	if err := gameWorld.SetBlockEntity(x, y, z, entity); err != nil {
		t.Fatal(err)
	}
	return [3]int{x, y, z}
}

// TestF31BookEditPacketUpdatesWritablePages 验证无标题 Edit Book 只更新书与笔
// 的内容：页列表写入 writable_book_content、服务端同步该槽位；非快捷栏/副手、
// 错误包 ID、尾随字节、超页数与超长页都被拒绝且不修改原书。
func TestF31BookEditPacketUpdatesWritablePages(t *testing.T) {
	instance := f31BookTestServer(t)
	player, buf := f31BookTestPlayer(t, instance, "F31Editor")
	slot := player.selectedHotbarSlot()
	player.inventory.Set(slot, f31BookTestWritable(t, []string{"old"}))
	buf.Reset()

	packet := f31BookTestEditPacket(slot, []string{"line 1", "line 2"}, nil)
	if _, err := parseEditBookPacket(packet); err != nil {
		t.Fatalf("parse edit book: %v (packet=% x)", err, packet)
	}
	instance.handleEditBookPacket(player, packet)
	stack := player.inventory.Get(slot)
	if name, ok := registry.ItemName(stack.ItemID); !ok || name != "minecraft:writable_book" {
		t.Fatalf("编辑后物品 = %q (ok=%v), want minecraft:writable_book", name, ok)
	}
	pages, ok := stack.WritableBookPages()
	if !ok || len(pages) != 2 || pages[0] != "line 1" || pages[1] != "line 2" {
		t.Fatalf("编辑后页列表 = %+v (ok=%v)", pages, ok)
	}
	if _, present := stack.Component(item.ComponentWrittenBookContent); present {
		t.Fatal("无标题编辑不应生成成书")
	}
	if packets := f31BookTestReadPackets(t, buf); !f31BookTestHasSlotUpdate(packets, int32(slot)) {
		t.Fatal("编辑后未同步书与笔所在槽位")
	}

	// 副手槽 40 也是原版允许编辑的位置。
	player.inventory.Set(item.SlotOffhand, f31BookTestWritable(t, []string{"off"}))
	instance.handleEditBookPacket(player, f31BookTestEditPacket(item.SlotOffhand, []string{"offhand"}, nil))
	if pages, ok := player.inventory.Get(item.SlotOffhand).WritableBookPages(); !ok || len(pages) != 1 || pages[0] != "offhand" {
		t.Fatalf("副手编辑后页列表 = %+v (ok=%v)", pages, ok)
	}

	// 主背包槽位不属于快捷栏/副手，必须被拒绝。
	mainSlot := item.SlotMainStart
	player.inventory.Set(mainSlot, f31BookTestWritable(t, []string{"keep"}))
	instance.handleEditBookPacket(player, f31BookTestEditPacket(mainSlot, []string{"changed"}, nil))
	if pages, ok := player.inventory.Get(mainSlot).WritableBookPages(); !ok || len(pages) != 1 || pages[0] != "keep" {
		t.Fatalf("主背包槽位被错误修改：%+v (ok=%v)", pages, ok)
	}

	// 错误包 ID、尾随字节、超页数与超长页都必须整包拒绝。
	wrongID := f31BookTestEditPacket(slot, []string{"changed"}, nil)
	wrongID[0] = 0x00
	trailing := append(f31BookTestEditPacket(slot, []string{"changed"}, nil), 0)
	tooManyPages := make([]string, item.MaxBookPages+1)
	for i := range tooManyPages {
		tooManyPages[i] = "p"
	}
	longPage := []string{strings.Repeat("x", item.MaxBookPageLength+1)}
	cases := [][]byte{
		wrongID,
		trailing,
		f31BookTestEditPacket(slot, tooManyPages, nil),
		f31BookTestEditPacket(slot, longPage, nil),
	}
	for index, packet := range cases {
		player.inventory.Set(slot, f31BookTestWritable(t, []string{"unchanged"}))
		instance.handleEditBookPacket(player, packet)
		if pages, ok := player.inventory.Get(slot).WritableBookPages(); !ok || len(pages) != 1 || pages[0] != "unchanged" {
			t.Fatalf("非法编辑包 %d 修改了书：%+v (ok=%v)", index, pages, ok)
		}
	}
}

// TestF31BookEditPacketSignsBook 验证有标题 Edit Book 把书与笔替换为成书：
// 作者取玩家名、代数 0、resolved=false、页数与标题保留；超长标题被拒绝，
// 原书保持书与笔。
func TestF31BookEditPacketSignsBook(t *testing.T) {
	instance := f31BookTestServer(t)
	player, buf := f31BookTestPlayer(t, instance, "F31Writer")
	slot := player.selectedHotbarSlot()
	// 服务端槽位还没有 writable_book_content：签名包自带最终页列表，
	// 对应客户端输入后直接点击“完成”的真实流程。
	player.inventory.Set(slot, f31BookTestStack(t, "minecraft:writable_book", 1))
	buf.Reset()

	title := "F31 Signed Book"
	instance.handleEditBookPacket(player, f31BookTestEditPacket(slot, []string{"page one", "page two"}, &title))
	stack := player.inventory.Get(slot)
	if name, ok := registry.ItemName(stack.ItemID); !ok || name != "minecraft:written_book" {
		t.Fatalf("签名后物品 = %q (ok=%v), want minecraft:written_book", name, ok)
	}
	content, ok := stack.WrittenBookContent()
	if !ok {
		t.Fatal("签名后的成书内容无法解析")
	}
	if content.Title != title || content.Author != player.name ||
		content.Generation != 0 || content.Pages != 2 || content.Resolved {
		t.Fatalf("签名成书内容 = %+v", content)
	}
	if _, present := stack.Component(item.ComponentWritableBookContent); present {
		t.Fatal("签名后不应保留 writable_book_content")
	}
	if packets := f31BookTestReadPackets(t, buf); !f31BookTestHasSlotUpdate(packets, int32(slot)) {
		t.Fatal("签名后未同步成书所在槽位")
	}

	// 超过 32 字符的标题：整包拒绝，槽位仍是书与笔。
	player.inventory.Set(slot, f31BookTestStack(t, "minecraft:writable_book", 1))
	longTitle := strings.Repeat("x", item.MaxBookTitleLength+1)
	instance.handleEditBookPacket(player, f31BookTestEditPacket(slot, []string{"page"}, &longTitle))
	stack = player.inventory.Get(slot)
	if name, ok := registry.ItemName(stack.ItemID); !ok || name != "minecraft:writable_book" {
		t.Fatalf("超长标题后物品 = %q (ok=%v), want minecraft:writable_book", name, ok)
	}
}

// TestF31BookLecternPagesAndTurning 验证讲台同时识别成书与书与笔的页数：
// 书与笔按 writable_book_content 页数翻页、clamp 与比较器输出按原版计算；
// 成书仍按 written_book_content 页数工作。两者都在讲台/雕纹书架标签内。
func TestF31BookLecternPagesAndTurning(t *testing.T) {
	instance := f31BookTestServer(t)
	player, _ := f31BookTestPlayer(t, instance, "F31Lectern")
	writable := f31BookTestWritable(t, []string{"p0", "p1", "p2"})
	written := f31BookTestWritten(t, []string{"q0", "q1"})

	if !isLecternBook(writable) || !isLecternBook(written) {
		t.Fatal("书与笔/成书都应在 minecraft:lectern_books 标签内")
	}
	if !isBookshelfBook(writable) || !isBookshelfBook(written) {
		t.Fatal("书与笔/成书都应在 minecraft:bookshelf_books 标签内")
	}

	pos := f31BookTestPlaceLectern(t, instance, writable)
	instance.openLectern(player, pos[0], pos[1], pos[2])
	state := player.getLectern()
	if state == nil {
		t.Fatal("讲台窗口未打开")
	}
	page, pages := state.pageInfo()
	if page != 0 || pages != 3 {
		t.Fatalf("书与笔讲台页码 = %d/%d, want 0/3", page, pages)
	}
	instance.handleLecternButton(player, lecternButtonNext)
	if page, _ := state.pageInfo(); page != 1 {
		t.Fatalf("下一页后页码 = %d, want 1", page)
	}
	instance.handleLecternButton(player, lecternPageJumpStart+2)
	if page, _ := state.pageInfo(); page != 2 {
		t.Fatalf("跳转到末页后页码 = %d, want 2", page)
	}
	if signal, ok := instance.lecternAnalogSignal(instance.testWorld(), pos); !ok || signal != 15 {
		t.Fatalf("书与笔末页比较器信号 = %d (ok=%v), want 15", signal, ok)
	}

	// 换成 2 页成书：讲台页数与页码 clamp 按 written_book_content 计算。
	instance.closeLectern(player, false)
	entity, err := instance.testWorld().BlockEntityAt(pos[0], pos[1], pos[2])
	if err != nil {
		t.Fatal(err)
	}
	entity.Items = []world.ContainerItem{containerItemFromStack(written)}
	entity.LecternPage = 1
	if err := instance.testWorld().SetBlockEntity(pos[0], pos[1], pos[2], entity); err != nil {
		t.Fatal(err)
	}
	instance.openLectern(player, pos[0], pos[1], pos[2])
	state = player.getLectern()
	if state == nil {
		t.Fatal("成书讲台窗口未打开")
	}
	page, pages = state.pageInfo()
	if page != 1 || pages != 2 {
		t.Fatalf("成书讲台页码 = %d/%d, want 1/2", page, pages)
	}
	instance.handleLecternButton(player, lecternButtonPrev)
	if page, _ := state.pageInfo(); page != 0 {
		t.Fatalf("成书上一页后页码 = %d, want 0", page)
	}
	instance.handleLecternButton(player, lecternButtonNext)
	instance.handleLecternButton(player, lecternButtonNext)
	if page, _ := state.pageInfo(); page != 1 {
		t.Fatalf("成书末页 clamp 后页码 = %d, want 1", page)
	}
}

// TestF31BookPersistenceRoundTrip 验证书与笔/成书组件经 players.json 与容器
// 槽位往返后保持页、标题、作者、代数与 resolved 不变。
func TestF31BookPersistenceRoundTrip(t *testing.T) {
	instance := f31BookTestServer(t)
	player, _ := f31BookTestPlayer(t, instance, "F31Store")
	writable := f31BookTestWritable(t, []string{"stored one", "stored two"})
	written := f31BookTestWritten(t, []string{"signed one"})
	player.inventory.Set(0, writable)
	player.inventory.Set(1, written)

	record := playerRecordFromSession(player)
	data, err := json.Marshal(playerFile{Players: []playerRecord{record}})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), `"components":[`) {
		t.Fatalf("players.json 未保存书组件：%s", data)
	}
	var decoded playerFile
	if err := json.Unmarshal(data, &decoded); err != nil {
		t.Fatal(err)
	}
	if len(decoded.Players) != 1 {
		t.Fatalf("往返后玩家记录数 = %d, want 1", len(decoded.Players))
	}
	restored := &session{server: instance}
	restored.applyPlayerRecord(decoded.Players[0])
	pages, ok := restored.inventory.Get(0).WritableBookPages()
	if !ok || len(pages) != 2 || pages[0] != "stored one" || pages[1] != "stored two" {
		t.Fatalf("恢复后的书与笔页 = %+v (ok=%v)", pages, ok)
	}
	content, ok := restored.inventory.Get(1).WrittenBookContent()
	if !ok || content.Title != "F31 Book" || content.Author != "F31Author" ||
		content.Generation != 0 || content.Pages != 1 || content.Resolved {
		t.Fatalf("恢复后的成书内容 = %+v (ok=%v)", content, ok)
	}

	// 容器槽位（方块实体持久化路径）的组件往返。
	for _, stack := range []item.Stack{writable, written} {
		roundTrip := stackFromContainer(containerItemFromStack(stack))
		if !roundTrip.Equal(stack) {
			t.Fatalf("容器槽位往返丢失组件：%+v != %+v", roundTrip, stack)
		}
	}
}

// TestF31BookChiseledBookshelfAcceptsWritableBook 验证雕纹书架也接受书与笔
// （原版 ItemTags.BOOKSHELF_BOOKS）：右键放入 1 本、再右键取回，内容组件保持。
func TestF31BookChiseledBookshelfAcceptsWritableBook(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	writable := f31BookTestWritable(t, []string{"shelf page"})
	player.inventory.Set(player.selectedHotbarSlot(), writable)
	player.setSelectedHotbarSlot(0)

	useBookshelf(instance, player, x, y, z, 0)
	slots, lastSlot := bookshelfSlotsForTest(t, instance, x, y, z)
	if !slots[0].Equal(writable) {
		t.Fatalf("书与笔放入雕纹书架后槽位 = %+v, want %+v", slots[0], writable)
	}
	if lastSlot != 1 {
		t.Fatalf("最后交互槽位 = %d, want 1", lastSlot)
	}
	if held := player.inventory.Get(0); !held.IsEmpty() {
		t.Fatalf("放入 1 本后手持 = %+v, want 空", held)
	}

	useBookshelf(instance, player, x, y, z, 0)
	if !player.inventory.Get(0).Equal(writable) {
		t.Fatalf("取回的书与笔 = %+v, want %+v", player.inventory.Get(0), writable)
	}
	if slots, _ = bookshelfSlotsForTest(t, instance, x, y, z); !slots[0].IsEmpty() {
		t.Fatalf("取回后槽位 = %+v, want 空", slots[0])
	}
}
