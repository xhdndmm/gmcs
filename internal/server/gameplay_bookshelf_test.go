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

// 雕纹书架（minecraft:chiseled_bookshelf）基础交互。
//
// 对照的原版行为（1.21.11）：ChiseledBookShelfBlockEntity 有 6 个槽位、每槽
// 1 本（getMaxStackSize = 1），只接受 ItemTags.BOOKSHELF_BOOKS；右键命中槽位
// 有书则取出、空槽且手持书架书则放入 1 本；比较器输出最后交互槽位 + 1
// （getAnalogOutputSignal，槽位 0–5 → 1–6，取出后不重置）；漏斗/投掷器按
// Container 默认面规则搬运（任意面、按槽位顺序），破坏时掉出全部书。
//
// 未验证项（见 docs/TODO.md）：registry 缺少 chiseled_bookshelf 的属性状态表，
// 因此无法写 slot_occupied_*、也读不到 facing：测试只覆盖服务端槽位/比较器/
// 搬运/持久化行为，客户端放置预览与书的渲染未验证。

// bookshelfTestServer 返回一个无玩家接入的服务器与一个可直接调用方块交互的会话。
func bookshelfTestServer(t *testing.T) (*Server, *session) {
	t.Helper()
	instance := newHopperTestServer(t)
	return instance, &session{server: instance, name: "ShelfReader", writer: io.Discard}
}

// placeBookshelfForTest 在 (x, y, z) 放置雕纹书架，并把会话站到方块正面 1 格内。
func placeBookshelfForTest(t *testing.T, instance *Server, player *session, x, y, z int) uint16 {
	t.Helper()
	state := placeBlockAt(t, instance, x, y, z, chiseledBookshelfName)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	return state
}

// bookshelfCursorForSlot 返回命中指定槽位（0–5）的光标坐标与点击面：
// 列 0–2 → x 0.1/0.5/0.9，排 0（下排，槽位 0–2）/排 1（上排，槽位 3–5）
// → y 0.25/0.75，点击南面（Direction 3，局部横轴为 +X）。
func bookshelfCursorForSlot(slot int) (face int32, cursorX, cursorY, cursorZ float32) {
	columns := [chiseledBookshelfColumns]float32{0.1, 0.5, 0.9}
	column := slot % chiseledBookshelfColumns
	row := slot / chiseledBookshelfColumns
	return 3, columns[column], 0.25 + 0.5*float32(row), 0.5
}

// useBookshelf 通过真实交互入口右键雕纹书架的指定槽位。
func useBookshelf(instance *Server, player *session, x, y, z int, slot int) {
	face, cursorX, cursorY, cursorZ := bookshelfCursorForSlot(slot)
	instance.handleUseItemOn(player, protocol.UseItemOn{
		X: x, Y: y, Z: z, Direction: face,
		CursorX: cursorX, CursorY: cursorY, CursorZ: cursorZ,
	})
}

// bookshelfSlotsForTest 读取雕纹书架的 6 个槽位与最后交互槽位（1 基）。
func bookshelfSlotsForTest(t *testing.T, instance *Server, x, y, z int) ([]item.Stack, int32) {
	t.Helper()
	slots, lastSlot, ok := instance.bookshelfContents(instance.testWorld(), [3]int{x, y, z})
	if !ok {
		t.Fatalf("读取雕纹书架失败 (%d,%d,%d)", x, y, z)
	}
	return slots[:], lastSlot
}

// bookshelfBookID 返回书架书的物品 ID（书/成书/附魔书/知识之书均在标签内）。
func bookshelfBookID(t *testing.T, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("缺少物品 %s：%v", name, err)
	}
	if !registry.ItemInTag(bookshelfBooksTag, id) {
		t.Fatalf("%s 不在 %s 标签内", name, bookshelfBooksTag)
	}
	return id
}

// TestChiseledBookshelfInsertAndRemove 验证右键放入 1 本、再次右键取出，
// 且不打开任何容器窗口。
func TestChiseledBookshelfInsertAndRemove(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	bookID := bookshelfBookID(t, "minecraft:book")
	player.inventory.Set(0, item.Stack{ItemID: bookID, Count: 2})
	player.setSelectedHotbarSlot(0)

	useBookshelf(instance, player, x, y, z, 0)
	slots, lastSlot := bookshelfSlotsForTest(t, instance, x, y, z)
	if slots[0].ItemID != bookID || slots[0].Count != 1 {
		t.Fatalf("放入后槽位 0 = %+v, want 1 本书", slots[0])
	}
	if lastSlot != 1 {
		t.Fatalf("放入后最后交互槽位 = %d, want 1", lastSlot)
	}
	if held := player.inventory.Get(0); held.ItemID != bookID || held.Count != 1 {
		t.Fatalf("放入后手持 = %+v, want 1 本书（每次消耗 1 本）", held)
	}
	if player.connContainer() != nil {
		t.Fatal("雕纹书架不应打开容器窗口")
	}

	// 槽位有书时再次右键：书回到背包（原版 takeBook），最后交互槽位保持不变。
	useBookshelf(instance, player, x, y, z, 0)
	slots, lastSlot = bookshelfSlotsForTest(t, instance, x, y, z)
	if !slots[0].IsEmpty() {
		t.Fatalf("取出后槽位 0 = %+v, want 空", slots[0])
	}
	if lastSlot != 1 {
		t.Fatalf("取出后最后交互槽位 = %d, want 1（原版不重置）", lastSlot)
	}
	if held := player.inventory.Get(0); held.ItemID != bookID || held.Count != 2 {
		t.Fatalf("取出后手持 = %+v, want 2 本书", held)
	}
}

// TestChiseledBookshelfSixSlotsNotStackable 验证 6 个槽位各放 1 本、不可堆叠。
func TestChiseledBookshelfSixSlotsNotStackable(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	bookID := bookshelfBookID(t, "minecraft:written_book")
	player.inventory.Set(0, item.Stack{ItemID: bookID, Count: chiseledBookshelfSlots})
	player.setSelectedHotbarSlot(0)

	for slot := 0; slot < chiseledBookshelfSlots; slot++ {
		useBookshelf(instance, player, x, y, z, slot)
	}
	slots, lastSlot := bookshelfSlotsForTest(t, instance, x, y, z)
	for slot, stack := range slots {
		if stack.ItemID != bookID || stack.Count != 1 {
			t.Fatalf("槽位 %d = %+v, want 1 本成书（每槽 1 本）", slot, stack)
		}
	}
	if lastSlot != chiseledBookshelfSlots {
		t.Fatalf("最后交互槽位 = %d, want %d", lastSlot, chiseledBookshelfSlots)
	}
	if held := player.inventory.Get(0); !held.IsEmpty() {
		t.Fatalf("6 本全部放入后手持 = %+v, want 空", held)
	}

	// 满架时漏斗无法再放入：物品留在漏斗里（原版 isFullContainer）。
	hopper := hopperAt(t, instance, x, y+1, z, "down")
	extra := item.Stack{ItemID: bookID, Count: 2}
	setHopperSlot(hopper, 0, extra)
	for i := 0; i < hopperMoveItemSpeed+1; i++ {
		instance.tick()
	}
	if got := hopperSlotAt(hopper, 0); got.Count != 2 {
		t.Fatalf("满架后漏斗剩余 = %d, want 2（不搬运）", got.Count)
	}
}

// TestChiseledBookshelfComparatorOutput 验证比较器输出 = 最后交互槽位 + 1，
// 且取出书后保持该值（原版 lastInteractedSlot 不因取空而重置）。
func TestChiseledBookshelfComparatorOutput(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	comparator := placeState(t, instance, x-1, y, z, comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	comparatorPos := [3]int{x - 1, y, z}
	w := instance.testWorld()

	if got := instance.comparatorOutputSignal(w, comparatorPos, comparator); got != 0 {
		t.Fatalf("空书架比较器输出 = %d, want 0", got)
	}

	bookID := bookshelfBookID(t, "minecraft:enchanted_book")
	player.inventory.Set(0, item.Stack{ItemID: bookID, Count: 6})
	player.setSelectedHotbarSlot(0)
	for _, slot := range []int{0, 4, 5} {
		useBookshelf(instance, player, x, y, z, slot)
		if got, want := instance.comparatorOutputSignal(w, comparatorPos, comparator), slot+1; got != want {
			t.Fatalf("放入槽位 %d 后比较器输出 = %d, want %d", slot, got, want)
		}
	}

	// 取出槽位 4 的书：输出仍是 5。
	useBookshelf(instance, player, x, y, z, 4)
	want := 5
	if got := instance.comparatorOutputSignal(w, comparatorPos, comparator); got != want {
		t.Fatalf("取出槽位 4 后比较器输出 = %d, want %d", got, want)
	}
}

// TestChiseledBookshelfHopperTransfer 验证漏斗推入（每次 1 本、按槽位顺序）、
// 从下方抽取（最左非空槽）以及最后交互槽位随搬运更新。
func TestChiseledBookshelfHopperTransfer(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, chiseledBookshelfName)
	bookID := bookshelfBookID(t, "minecraft:knowledge_book")

	above := hopperAt(t, instance, x, y+1, z, "down")
	setHopperSlot(above, 0, item.Stack{ItemID: bookID, Count: 3})
	instance.tick()
	slots, lastSlot := bookshelfSlotsForTest(t, instance, x, y, z)
	if slots[0].ItemID != bookID || slots[0].Count != 1 {
		t.Fatalf("首次搬运后槽位 0 = %+v, want 1 本书", slots[0])
	}
	if lastSlot != 1 {
		t.Fatalf("首次搬运后最后交互槽位 = %d, want 1", lastSlot)
	}

	// 冷却 8 tick 后再次搬运：进入槽位 1（而不是合并进槽位 0）。
	for i := 0; i < hopperMoveItemSpeed; i++ {
		instance.tick()
	}
	slots, lastSlot = bookshelfSlotsForTest(t, instance, x, y, z)
	if slots[1].ItemID != bookID || slots[1].Count != 1 {
		t.Fatalf("第二次搬运后槽位 1 = %+v, want 1 本书", slots[1])
	}
	if lastSlot != 2 {
		t.Fatalf("第二次搬运后最后交互槽位 = %d, want 2", lastSlot)
	}
	for slot, stack := range slots {
		if stack.Count > 1 {
			t.Fatalf("槽位 %d = %+v, want 每槽最多 1 本", slot, stack)
		}
	}

	// 停止上方漏斗（清空其槽位）后，从下方漏斗抽取最左非空槽。
	setHopperSlot(above, 0, item.Empty())
	below := hopperAt(t, instance, x, y-1, z, "north")
	instance.tick()
	if got := hopperSlotAt(below, 0); got.ItemID != bookID || got.Count != 1 {
		t.Fatalf("下方漏斗 = %+v, want 1 本书（从槽位 0 抽取）", got)
	}
	slots, lastSlot = bookshelfSlotsForTest(t, instance, x, y, z)
	if !slots[0].IsEmpty() {
		t.Fatalf("抽取后槽位 0 = %+v, want 空", slots[0])
	}
	if lastSlot != 1 {
		t.Fatalf("抽取后最后交互槽位 = %d, want 1（被抽取的槽位）", lastSlot)
	}
}

// TestChiseledBookshelfDropperInsert 验证投掷器向雕纹书架插入 1 本书。
func TestChiseledBookshelfDropperInsert(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, chiseledBookshelfName)
	bookID := bookshelfBookID(t, "minecraft:book")

	placeDispenserForTest(t, instance, x-1, y, z, dropperBlockName, "east")
	setDispenserSlot(t, instance, x-1, y, z, dropperBlockName, 0, item.Stack{ItemID: bookID, Count: 2})
	triggerDispenser(t, instance, x-1, y, z)

	slots, lastSlot := bookshelfSlotsForTest(t, instance, x, y, z)
	if slots[0].ItemID != bookID || slots[0].Count != 1 {
		t.Fatalf("投掷器插入后槽位 0 = %+v, want 1 本书", slots[0])
	}
	if lastSlot != 1 {
		t.Fatalf("投掷器插入后最后交互槽位 = %d, want 1", lastSlot)
	}
	// 插入成功时投掷器不弹出物品。
	instance.entityMu.Lock()
	dropped := len(instance.items)
	instance.entityMu.Unlock()
	if dropped != 0 {
		t.Fatalf("投掷器插入后掉落物数量 = %d, want 0", dropped)
	}
	if remaining := dispenserSlot(t, instance, x-1, y, z, 0); remaining.Count != 1 {
		t.Fatalf("投掷器剩余 = %d, want 1", remaining.Count)
	}
}

// TestChiseledBookshelfRejectsNonBook 验证非书架书物品既不进入槽位、也不会
// 因右键而放置方块（原版返回 CONSUME），漏斗同样不接受。
func TestChiseledBookshelfRejectsNonBook(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatal(err)
	}
	if registry.ItemInTag(bookshelfBooksTag, stoneID) {
		t.Fatal("石头不应在 bookshelf_books 标签内")
	}
	w := instance.testWorld()
	player.inventory.Set(0, item.Stack{ItemID: stoneID, Count: 5})
	player.setSelectedHotbarSlot(0)

	useBookshelf(instance, player, x, y, z, 0)
	slots, lastSlot := bookshelfSlotsForTest(t, instance, x, y, z)
	for slot, stack := range slots {
		if !stack.IsEmpty() {
			t.Fatalf("非书物品进入了槽位 %d：%+v", slot, stack)
		}
	}
	if lastSlot != 0 {
		t.Fatalf("非书单击未改变内容时最后交互槽位 = %d, want 0", lastSlot)
	}
	if held := player.inventory.Get(0); held.ItemID != stoneID || held.Count != 5 {
		t.Fatalf("非书右键后手持 = %+v, want 5 个石头（不消耗）", held)
	}
	// 原版 CONSUME：不会把石头放在书架南侧。
	if placed := w.BlockAt(x, y, z+1); placed != world.AirBlock {
		t.Fatalf("非书右键后南侧方块 = %d, want 空气", placed)
	}

	// 漏斗同样不接受非书物品。
	hopper := hopperAt(t, instance, x, y+1, z, "down")
	setHopperSlot(hopper, 0, item.Stack{ItemID: stoneID, Count: 2})
	for i := 0; i < hopperMoveItemSpeed+1; i++ {
		instance.tick()
	}
	slots, _ = bookshelfSlotsForTest(t, instance, x, y, z)
	for slot, stack := range slots {
		if !stack.IsEmpty() {
			t.Fatalf("漏斗把非书物品放进了槽位 %d：%+v", slot, stack)
		}
	}
	if got := hopperSlotAt(hopper, 0); got.ItemID != stoneID || got.Count != 2 {
		t.Fatalf("漏斗剩余 = %+v, want 2 个石头", got)
	}
}

// TestChiseledBookshelfPersists 验证 6 个槽位与最后交互槽位随区块保存并在
// 重新加载后保持（含比较器读数）。
func TestChiseledBookshelfPersists(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	comparator := placeState(t, instance, x-1, y, z, comparatorName,
		map[string]string{"facing": "east", "mode": "compare", "powered": "false"})
	w := instance.testWorld()
	bookID := bookshelfBookID(t, "minecraft:book")
	player.inventory.Set(0, item.Stack{ItemID: bookID, Count: 6})
	player.setSelectedHotbarSlot(0)
	useBookshelf(instance, player, x, y, z, 2)
	useBookshelf(instance, player, x, y, z, 5)

	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if _, err := w.UnloadFar([]world.ChunkPos{{X: 1000, Z: 1000}}, 0, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Chunk(x>>4, z>>4); err != nil {
		t.Fatal(err)
	}

	slots, lastSlot := bookshelfSlotsForTest(t, instance, x, y, z)
	for _, slot := range []int{2, 5} {
		if slots[slot].ItemID != bookID || slots[slot].Count != 1 {
			t.Fatalf("重载后槽位 %d = %+v, want 1 本书", slot, slots[slot])
		}
	}
	if lastSlot != 6 {
		t.Fatalf("重载后最后交互槽位 = %d, want 6", lastSlot)
	}
	if got := instance.comparatorOutputSignal(w, [3]int{x - 1, y, z}, comparator); got != 6 {
		t.Fatalf("重载后比较器输出 = %d, want 6", got)
	}
}

// TestChiseledBookshelfBreakDropsBooks 验证破坏雕纹书架时掉出全部书并清理方块实体。
func TestChiseledBookshelfBreakDropsBooks(t *testing.T) {
	instance, player := bookshelfTestServer(t)
	x, y, z := 6, 100, 6
	placeBookshelfForTest(t, instance, player, x, y, z)
	w := instance.testWorld()
	bookID := bookshelfBookID(t, "minecraft:book")
	player.inventory.Set(0, item.Stack{ItemID: bookID, Count: 3})
	player.setSelectedHotbarSlot(0)
	for slot := 0; slot < 3; slot++ {
		useBookshelf(instance, player, x, y, z, slot)
	}

	state := w.BlockAt(x, y, z)
	if instance.playerBreakHooks(player, world.DimensionOverworld, w, x, y, z, state) {
		t.Fatal("雕纹书架破坏不应由活塞联动处理")
	}
	instance.entityMu.Lock()
	dropped := int32(0)
	for _, entity := range instance.items {
		dropped += entity.Stack.Count
	}
	instance.entityMu.Unlock()
	if dropped != 3 {
		t.Fatalf("破坏后掉落 = %d, want 3 本书", dropped)
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err == nil && len(entity.Items) > 0 {
		t.Fatalf("破坏后仍有方块实体内容：%v", entity.Items)
	}
}

// TestChiseledBookshelfHitSlot 验证命中槽位映射：下排 0–2、上排 3–5，
// 列按被点击水平面的局部横轴三等分（东/西面用 Z 轴并镜像）。
func TestChiseledBookshelfHitSlot(t *testing.T) {
	cases := []struct {
		face                int32
		cursorX, cursorY    float32
		cursorZ             float32
		want                int
		wantInvalidPosition bool
	}{
		{face: 3, cursorX: 0.1, cursorY: 0.25, cursorZ: 0.5, want: 0},
		{face: 3, cursorX: 0.9, cursorY: 0.75, cursorZ: 0.5, want: 5},
		{face: 2, cursorX: 0.1, cursorY: 0.25, cursorZ: 0.5, want: 2},
		{face: 4, cursorX: 0.5, cursorY: 0.75, cursorZ: 0.1, want: 3},
		{face: 5, cursorX: 0.5, cursorY: 0.25, cursorZ: 0.9, want: 0},
		{face: 3, cursorX: 0.5, cursorY: 1, cursorZ: 0.5, wantInvalidPosition: true},
	}
	for _, tc := range cases {
		got, ok := bookshelfHitSlot(protocol.UseItemOn{
			Direction: tc.face, CursorX: tc.cursorX, CursorY: tc.cursorY, CursorZ: tc.cursorZ,
		})
		if tc.wantInvalidPosition {
			if ok {
				t.Fatalf("面 %d 光标 (%.2f,%.2f,%.2f) 应无命中槽位，实际 = %d", tc.face, tc.cursorX, tc.cursorY, tc.cursorZ, got)
			}
			continue
		}
		if !ok || got != tc.want {
			t.Fatalf("面 %d 光标 (%.2f,%.2f,%.2f) = %d(ok=%v), want %d", tc.face, tc.cursorX, tc.cursorY, tc.cursorZ, got, ok, tc.want)
		}
	}
}
