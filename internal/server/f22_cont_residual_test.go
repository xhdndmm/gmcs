//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"io"
	"testing"

	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件覆盖 F22 批次 5 个独立容器/红石残差：
//   - 雪层叠加（雪球/雪块，上限 8 层）；
//   - 漏斗向空唱片机插入音乐唱片（有唱片/非唱片不插入）；
//   - 漏斗向空讲台插入成书（有书/非书不插入）；
//   - 陷阱箱打开时向相邻红石供电、关闭后断电；
//   - 架子内容变化时发送 Block Entity Data（Items 列表）。
//
// 测试名与辅助函数统一使用 f22Cont 前缀，便于本批回归筛选。

// f22ContRegisterPlayer 把测试会话加入在线列表并刷新无锁快照；
// writeToNearbyPlayers 只从 playerSnapshot 读取玩家。
func f22ContRegisterPlayer(t *testing.T, instance *Server, player *session) {
	t.Helper()
	instance.mu.Lock()
	instance.players[player.uuid] = player
	instance.publishPlayersSnapshotLocked()
	instance.mu.Unlock()
	t.Cleanup(func() {
		instance.mu.Lock()
		if instance.players[player.uuid] == player {
			delete(instance.players, player.uuid)
		}
		instance.publishPlayersSnapshotLocked()
		instance.mu.Unlock()
	})
}

// f22ContSnowLayers 返回雪层方块状态的 layers；非雪层时终止测试。
func f22ContSnowLayers(t *testing.T, instance *Server, x, y, z int) int {
	t.Helper()
	layers, ok := snowLayerCount(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatalf("(%d,%d,%d) 不是雪层", x, y, z)
	}
	return layers
}

// f22ContRunHopperTicks 连续推进指定漏斗 n tick（用于等待传送冷却归零）。
func f22ContRunHopperTicks(instance *Server, hopper *hopperState, n int) {
	for i := 0; i < n; i++ {
		instance.tickHopper(hopper)
	}
}

// TestF22ContSnowLayerStacking 验证手持雪球/雪块点击雪层时 layers 递增、
// 上限 8 层、物品被消耗，且非雪物品不会触发层数增长。
//
// 原版依据：SnowLayerBlock.canBeReplaced/getStateForPlacement 在手持雪层
// 物品且 layers < 8 时把 layers 加 1；雪球/雪块可叠层是任务指定的放宽
// 行为（见 placement_extra.go 的 tryStackSnowLayer 注释）。
func TestF22ContSnowLayerStacking(t *testing.T) {
	instance := newHopperTestServer(t)
	player := &session{server: instance, name: "F22ContSnow", writer: io.Discard}
	x, y, z := 6, 100, 6
	base, ok := snowLayerState(3)
	if !ok {
		t.Fatal("缺少雪层方块状态")
	}
	if !instance.testWorld().SetBlock(x, y, z, base) {
		t.Fatal("放置雪层失败")
	}
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	slot := player.selectedHotbarSlot()
	use := protocol.UseItemOn{X: x, Y: y, Z: z, Direction: 1}

	snowballID, err := registry.ItemID("minecraft:snowball")
	if err != nil {
		t.Fatalf("缺少雪球：%v", err)
	}
	player.inventory.Set(slot, item.Stack{ItemID: snowballID, Count: 2})
	instance.handleUseItemOn(player, use)
	if got := f22ContSnowLayers(t, instance, x, y, z); got != 4 {
		t.Fatalf("雪球叠层后 layers = %d, want 4", got)
	}
	if held := player.inventory.Get(slot); held.ItemID != snowballID || held.Count != 1 {
		t.Fatalf("雪球叠层后手持 = %+v, want 1 个雪球", held)
	}

	snowBlockID, err := registry.ItemID("minecraft:snow_block")
	if err != nil {
		t.Fatalf("缺少雪块：%v", err)
	}
	for want := 5; want <= snowMaxLayers; want++ {
		player.inventory.Set(slot, item.Stack{ItemID: snowBlockID, Count: 1})
		instance.handleUseItemOn(player, use)
		if got := f22ContSnowLayers(t, instance, x, y, z); got != want {
			t.Fatalf("雪块叠层后 layers = %d, want %d", got, want)
		}
		if held := player.inventory.Get(slot); !held.IsEmpty() {
			t.Fatalf("第 %d 层叠层后雪块应被消耗，实际手持 = %+v", want, held)
		}
	}

	// 已达上限：雪球不再被消耗，也不改变层数。
	player.inventory.Set(slot, item.Stack{ItemID: snowballID, Count: 1})
	instance.handleUseItemOn(player, use)
	if got := f22ContSnowLayers(t, instance, x, y, z); got != snowMaxLayers {
		t.Fatalf("满层后 layers = %d, want %d", got, snowMaxLayers)
	}
	if held := player.inventory.Get(slot); held.ItemID != snowballID || held.Count != 1 {
		t.Fatalf("满层后雪球应保留，实际手持 = %+v", held)
	}
	if above := instance.testWorld().BlockAt(x, y+1, z); above != world.AirBlock {
		t.Fatalf("雪层上方 = %d, want 空气（不应放到上方）", above)
	}

	// 非雪物品不触发层数增长（苹果不是方块物品，通用放置流程不改变雪层）。
	appleID, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatalf("缺少苹果：%v", err)
	}
	player.inventory.Set(slot, item.Stack{ItemID: appleID, Count: 1})
	instance.handleUseItemOn(player, use)
	if got := f22ContSnowLayers(t, instance, x, y, z); got != snowMaxLayers {
		t.Fatalf("非雪物品交互后 layers = %d, want %d", got, snowMaxLayers)
	}
	if held := player.inventory.Get(slot); held.ItemID != appleID || held.Count != 1 {
		t.Fatalf("非雪物品交互后手持 = %+v, want 1 个苹果", held)
	}
}

// f22ContJukeboxHasRecord 报告唱片机方块状态的 has_record 值。
func f22ContJukeboxHasRecord(t *testing.T, instance *Server, x, y, z int) bool {
	t.Helper()
	withRecord, ok := jukeboxState(true)
	if !ok {
		t.Fatal("缺少唱片机方块状态")
	}
	return instance.testWorld().BlockAt(x, y, z) == withRecord
}

// TestF22ContHopperInsertsIntoJukebox 验证漏斗（上方或侧面指向）向空唱片机
// 插入音乐唱片；已有唱片或非唱片物品时不插入。
//
// 原版依据：JukeboxBlockEntity 实现 Container（单槽、每槽 1 张、
// canPlaceItem 只接受 JUKEBOX_PLAYABLE 物品），漏斗可从任意面插入。
func TestF22ContHopperInsertsIntoJukebox(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 8, 100, 8

	// 上方漏斗（facing=down）向唱片机插入。
	hopper := hopperAt(t, instance, x, y+1, z, "down")
	placeBlockAt(t, instance, x, y, z, jukeboxBlockName)
	disc, err := item.FromName("minecraft:music_disc_cat", 1)
	if err != nil {
		t.Fatalf("缺少音乐唱片：%v", err)
	}
	setHopperSlot(hopper, 0, disc)
	if got := instance.tickHopper(hopper); got != hopperTickChanged {
		t.Fatalf("插入唱片 tick 结果 = %v, want hopperTickChanged", got)
	}
	if held := hopperSlotAt(hopper, 0); !held.IsEmpty() {
		t.Fatalf("插入后漏斗槽位 = %+v, want 空", held)
	}
	if record := instance.jukeboxRecordAt(instance.testWorld(), x, y, z); record.ItemID != disc.ItemID {
		t.Fatalf("唱片机内容 = %+v, want %+v", record, disc)
	}
	if !f22ContJukeboxHasRecord(t, instance, x, y, z) {
		t.Fatal("插入唱片后 has_record = false, want true")
	}

	// 已有唱片：第二张不插入（冷却结束后仍留在漏斗里）。
	second, err := item.FromName("minecraft:music_disc_far", 1)
	if err != nil {
		t.Fatalf("缺少第二张唱片：%v", err)
	}
	setHopperSlot(hopper, 0, second)
	f22ContRunHopperTicks(instance, hopper, hopperMoveItemSpeed)
	if held := hopperSlotAt(hopper, 0); held.ItemID != second.ItemID || held.Count != 1 {
		t.Fatalf("唱片机已有唱片时漏斗槽位 = %+v, want 1 张唱片", held)
	}
	if record := instance.jukeboxRecordAt(instance.testWorld(), x, y, z); record.ItemID != disc.ItemID {
		t.Fatalf("唱片机内容被替换为 %+v, want 原唱片 %+v", record, disc)
	}

	// 侧面指向唱片机的漏斗同样可以插入。
	sideX := x + 4
	sideHopper := hopperAt(t, instance, sideX-1, y, z, "east")
	placeBlockAt(t, instance, sideX, y, z, jukeboxBlockName)
	sideDisc, err := item.FromName("minecraft:music_disc_blocks", 1)
	if err != nil {
		t.Fatalf("缺少侧面测试唱片：%v", err)
	}
	setHopperSlot(sideHopper, 0, sideDisc)
	if got := instance.tickHopper(sideHopper); got != hopperTickChanged {
		t.Fatalf("侧面插入唱片 tick 结果 = %v, want hopperTickChanged", got)
	}
	if record := instance.jukeboxRecordAt(instance.testWorld(), sideX, y, z); record.ItemID != sideDisc.ItemID {
		t.Fatalf("侧面插入后唱片机内容 = %+v, want %+v", record, sideDisc)
	}

	// 非唱片物品不插入。
	stoneX := x + 8
	stoneHopper := hopperAt(t, instance, stoneX, y+1, z, "down")
	placeBlockAt(t, instance, stoneX, y, z, jukeboxBlockName)
	stone, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatalf("缺少石头：%v", err)
	}
	setHopperSlot(stoneHopper, 0, stone)
	instance.tickHopper(stoneHopper)
	if record := instance.jukeboxRecordAt(instance.testWorld(), stoneX, y, z); !record.IsEmpty() {
		t.Fatalf("非唱片物品被插入唱片机：%+v", record)
	}
	if held := hopperSlotAt(stoneHopper, 0); held.ItemID != stone.ItemID || held.Count != 1 {
		t.Fatalf("非唱片物品插入失败后漏斗槽位 = %+v, want 1 个石头", held)
	}
}

// f22ContLecternHasBook 报告讲台方块状态的 has_book 值。
func f22ContLecternHasBook(t *testing.T, instance *Server, x, y, z int) bool {
	t.Helper()
	hasBook, ok := registry.LecternStateHasBook(instance.testWorld().BlockAt(x, y, z))
	if !ok {
		t.Fatal("缺少讲台方块状态")
	}
	return hasBook
}

// f22ContLecternBook 返回讲台方块实体中的书；无书时返回空堆栈。
func f22ContLecternBook(t *testing.T, instance *Server, x, y, z int) item.Stack {
	t.Helper()
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil || len(entity.Items) == 0 {
		return item.Empty()
	}
	return stackFromContainer(entity.Items[0])
}

// TestF22ContHopperInsertsIntoLectern 验证漏斗向空讲台插入成书；
// 已有书或非书物品时不插入。
//
// 原版依据：LecternBlockEntity 实现 Container（单槽、每槽 1 本、
// canPlaceItem 只接受 lectern_books 标签），插入后方块状态 has_book=true。
func TestF22ContHopperInsertsIntoLectern(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 8, 100, 30

	hopper := hopperAt(t, instance, x, y+1, z, "down")
	placeBlockAt(t, instance, x, y, z, lecternBlockName)
	book, err := item.FromName("minecraft:written_book", 1)
	if err != nil {
		t.Fatalf("缺少成书：%v", err)
	}
	setHopperSlot(hopper, 0, book)
	if got := instance.tickHopper(hopper); got != hopperTickChanged {
		t.Fatalf("插入成书 tick 结果 = %v, want hopperTickChanged", got)
	}
	if held := hopperSlotAt(hopper, 0); !held.IsEmpty() {
		t.Fatalf("插入后漏斗槽位 = %+v, want 空", held)
	}
	if got := f22ContLecternBook(t, instance, x, y, z); got.ItemID != book.ItemID {
		t.Fatalf("讲台内容 = %+v, want %+v", got, book)
	}
	if !f22ContLecternHasBook(t, instance, x, y, z) {
		t.Fatal("插入成书后 has_book = false, want true")
	}

	// 已有书：第二本不插入。
	second, err := item.FromName("minecraft:written_book", 1)
	if err != nil {
		t.Fatalf("缺少第二本成书：%v", err)
	}
	setHopperSlot(hopper, 0, second)
	f22ContRunHopperTicks(instance, hopper, hopperMoveItemSpeed)
	if held := hopperSlotAt(hopper, 0); held.ItemID != second.ItemID || held.Count != 1 {
		t.Fatalf("讲台已有书时漏斗槽位 = %+v, want 1 本成书", held)
	}
	if got := f22ContLecternBook(t, instance, x, y, z); got.ItemID != book.ItemID {
		t.Fatalf("讲台内容被替换为 %+v, want 原书 %+v", got, book)
	}

	// 非书物品不插入。
	stoneX := x + 4
	stoneHopper := hopperAt(t, instance, stoneX, y+1, z, "down")
	placeBlockAt(t, instance, stoneX, y, z, lecternBlockName)
	stone, err := item.FromName("minecraft:stone", 1)
	if err != nil {
		t.Fatalf("缺少石头：%v", err)
	}
	setHopperSlot(stoneHopper, 0, stone)
	instance.tickHopper(stoneHopper)
	if got := f22ContLecternBook(t, instance, stoneX, y, z); !got.IsEmpty() {
		t.Fatalf("非书物品被插入讲台：%+v", got)
	}
	if f22ContLecternHasBook(t, instance, stoneX, y, z) {
		t.Fatal("非书物品插入失败后 has_book = true, want false")
	}
	if held := hopperSlotAt(stoneHopper, 0); held.ItemID != stone.ItemID || held.Count != 1 {
		t.Fatalf("非书物品插入失败后漏斗槽位 = %+v, want 1 个石头", held)
	}
}

// TestF22ContTrappedChestOpenPowersNeighbors 验证陷阱箱窗口打开时相邻红石线
// 被充能到 15、最后一个观察者离开后归零。
//
// 原版依据：TrappedChestBlock.getSignal 按打开人数返回 15；
// ChestBlockEntity.startOpen/stopOpen 调 level.updateNeighborsAt 通知邻居。
func TestF22ContTrappedChestOpenPowersNeighbors(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 10, 100, 60
	clearRedstoneArea(instance, x, y, z, 2, 1, 1)
	placeBlockAt(t, instance, x, y, z, trappedChestBlockName)
	wireProps := map[string]string{"east": "none", "north": "none", "power": "0", "south": "none", "west": "none"}
	placeState(t, instance, x+1, y, z, wireName, wireProps)
	instance.updateRedstoneAround(world.DimensionOverworld, x, y, z)
	if power := wirePowerOf(instance.testWorld().BlockAt(x+1, y, z)); power != 0 {
		t.Fatalf("关闭的陷阱箱旁红石线 power = %d, want 0", power)
	}

	def := trappedChestContainerDef(t, instance, trappedChestBlockName)
	player := &session{server: instance, name: "F22ContTrappedChest", writer: io.Discard}
	container := instance.registerViewer(world.DimensionOverworld, x, y, z, def,
		containerItemsFromEntity(t, instance, x, y, z, def), player)
	player.setConnContainer(container)
	if power := wirePowerOf(instance.testWorld().BlockAt(x+1, y, z)); power != 15 {
		t.Fatalf("打开的陷阱箱旁红石线 power = %d, want 15", power)
	}

	instance.closeContainer(player, false)
	if power := wirePowerOf(instance.testWorld().BlockAt(x+1, y, z)); power != 0 {
		t.Fatalf("关闭陷阱箱后红石线 power = %d, want 0", power)
	}
}

// f22ContShelfItem 是架子 Block Entity Data 中解析出的一个物品条目。
type f22ContShelfItem struct {
	slot  int
	id    string
	count int32
}

// f22ContParseShelfItems 解析架子 Block Entity Data 的 NBT 负载（根 Compound
// 的 Items 列表），同时校验字段类型与结尾，返回物品条目。
func f22ContParseShelfItems(t *testing.T, nbt []byte) []f22ContShelfItem {
	t.Helper()
	offset := 0
	readByte := func() byte {
		if offset >= len(nbt) {
			t.Fatal("NBT 负载提前结束")
		}
		value := nbt[offset]
		offset++
		return value
	}
	readUint16 := func() int {
		if offset+2 > len(nbt) {
			t.Fatal("NBT 字符串长度越界")
		}
		value := int(binary.BigEndian.Uint16(nbt[offset:]))
		offset += 2
		return value
	}
	readStringPayload := func() string {
		length := readUint16()
		if offset+length > len(nbt) {
			t.Fatal("NBT 字符串越界")
		}
		value := string(nbt[offset : offset+length])
		offset += length
		return value
	}
	readName := readStringPayload
	readInt32 := func() int32 {
		if offset+4 > len(nbt) {
			t.Fatal("NBT int 越界")
		}
		value := int32(binary.BigEndian.Uint32(nbt[offset:]))
		offset += 4
		return value
	}

	if tag := readByte(); tag != nbtTagCompound {
		t.Fatalf("NBT 根标签 = %#x, want Compound", tag)
	}
	if tag := readByte(); tag != nbtTagString {
		t.Fatalf("根 id 字段标签 = %#x, want String", tag)
	}
	if name := readName(); name != "id" {
		t.Fatalf("根第一个字段名 = %q, want id", name)
	}
	readStringPayload() // 方块实体类型名，如 minecraft:shelf
	if tag := readByte(); tag != nbtTagList {
		t.Fatalf("根 Items 字段标签 = %#x, want List", tag)
	}
	if name := readName(); name != "Items" {
		t.Fatalf("根字段名 = %q, want Items", name)
	}
	if elem := readByte(); elem != nbtTagCompound {
		t.Fatalf("Items 元素类型 = %#x, want Compound", elem)
	}
	length := int(readInt32())
	if length < 0 || length > shelfSlots {
		t.Fatalf("Items 长度 = %d, want 0–%d", length, shelfSlots)
	}
	items := make([]f22ContShelfItem, 0, length)
	for i := 0; i < length; i++ {
		entry := f22ContShelfItem{slot: -1}
		for {
			tag := readByte()
			if tag == nbtTagEnd {
				break
			}
			name := readName()
			switch name {
			case "Slot":
				if tag != nbtTagByte {
					t.Fatalf("Slot 标签 = %#x, want Byte", tag)
				}
				entry.slot = int(readByte())
			case "id":
				if tag != nbtTagString {
					t.Fatalf("id 标签 = %#x, want String", tag)
				}
				entry.id = readStringPayload()
			case "count":
				if tag != nbtTagInt {
					t.Fatalf("count 标签 = %#x, want Int", tag)
				}
				entry.count = readInt32()
			default:
				t.Fatalf("未知架子物品字段 %q", name)
			}
		}
		items = append(items, entry)
	}
	if tag := readByte(); tag != nbtTagEnd {
		t.Fatalf("NBT 根结尾 = %#x, want End", tag)
	}
	if offset != len(nbt) {
		t.Fatalf("NBT 负载有 %d 字节尾随数据", len(nbt)-offset)
	}
	return items
}

// f22ContReadShelfSyncPacket 从会话缓冲读取一个 Block Entity Data 包，
// 校验位置与方块实体类型后返回 NBT 负载。
func f22ContReadShelfSyncPacket(t *testing.T, buffer *bytes.Buffer, pos [3]int) []byte {
	t.Helper()
	for {
		packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
		if err != nil {
			t.Fatalf("读取架子 Block Entity Data 包失败：%v", err)
		}
		id, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析包 ID 失败：%v", err)
		}
		if id != protocol.PlayPacketIDBlockEntityData {
			// syncShelfState 可能先广播方块更新（例如邻居红石使 powered 变化）；
			// 跳过非 Block Entity Data 包，继续找目标包。
			continue
		}
		packed, size, err := protocol.DecodeInt64(packet, offset)
		if err != nil {
			t.Fatalf("解析方块位置失败：%v", err)
		}
		offset += size
		if x, y, z := protocol.UnpackPosition(packed); x != pos[0] || y != pos[1] || z != pos[2] {
			t.Fatalf("Block Entity Data 位置 = (%d,%d,%d), want %v", x, y, z, pos)
		}
		typeID, size, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("解析方块实体类型失败：%v", err)
		}
		offset += size
		if want := shelfBlockEntity(); !want.ok || typeID != want.typeID {
			t.Fatalf("方块实体类型 = %d, want %d", typeID, want.typeID)
		}
		return packet[offset:]
	}
}

// TestF22ContShelfBlockEntityDataSync 验证架子内容变化后向附近玩家发送
// Block Entity Data，Items 列表按槽位包含 id/count；清空后发送空列表。
func TestF22ContShelfBlockEntityDataSync(t *testing.T) {
	instance := newHopperTestServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, "minecraft:oak_shelf")

	var buffer bytes.Buffer
	player := &session{server: instance, name: "F22ContShelf", writer: &buffer, uuid: [16]byte{0xF2, 0x2C}}
	player.joined.Store(true)
	player.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)+1.5, 0, 0)
	f22ContRegisterPlayer(t, instance, player)

	stoneID, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("缺少石头：%v", err)
	}
	appleID, err := registry.ItemID("minecraft:apple")
	if err != nil {
		t.Fatalf("缺少苹果：%v", err)
	}
	slots := [shelfSlots]item.Stack{
		{ItemID: stoneID, Count: 16},
		item.Empty(),
		{ItemID: appleID, Count: 3},
	}
	if !instance.saveShelf(world.DimensionOverworld, [3]int{x, y, z}, &slots) {
		t.Fatal("保存架子内容失败")
	}
	nbt := f22ContReadShelfSyncPacket(t, &buffer, [3]int{x, y, z})
	items := f22ContParseShelfItems(t, nbt)
	if len(items) != 2 {
		t.Fatalf("Items 条目数 = %d, want 2", len(items))
	}
	if items[0].slot != 0 || items[0].id != "minecraft:stone" || items[0].count != 16 {
		t.Fatalf("Items[0] = %+v, want slot=0 id=minecraft:stone count=16", items[0])
	}
	if items[1].slot != 2 || items[1].id != "minecraft:apple" || items[1].count != 3 {
		t.Fatalf("Items[1] = %+v, want slot=2 id=minecraft:apple count=3", items[1])
	}

	// 清空后发送空 Items 列表（客户端架子随之清空）。
	empty := [shelfSlots]item.Stack{}
	if !instance.saveShelf(world.DimensionOverworld, [3]int{x, y, z}, &empty) {
		t.Fatal("清空架子内容失败")
	}
	nbt = f22ContReadShelfSyncPacket(t, &buffer, [3]int{x, y, z})
	if items := f22ContParseShelfItems(t, nbt); len(items) != 0 {
		t.Fatalf("清空后 Items 条目 = %+v, want 空", items)
	}

	// 真实右键放入也走同一条保存/同步路径。
	heldSlot := player.selectedHotbarSlot()
	player.inventory.Set(heldSlot, item.Stack{ItemID: stoneID, Count: 4})
	useShelfSlot(instance, player, x, y, z, 1)
	nbt = f22ContReadShelfSyncPacket(t, &buffer, [3]int{x, y, z})
	items = f22ContParseShelfItems(t, nbt)
	if len(items) != 1 || items[0].slot != 1 || items[0].id != "minecraft:stone" || items[0].count != 4 {
		t.Fatalf("右键放入后的 Items = %+v, want slot=1 id=minecraft:stone count=4", items)
	}
}
