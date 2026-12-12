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

// F31 告示牌测试：服务端侧的编辑器打开、前后文本提交、Block Entity Data
// 同步、染料/发光/蜡封与破坏清理。测试名/辅助函数统一使用 f31Sign 前缀。

// f31SignNewServer 构造轻量服务器并清理告示牌运行时表。
func f31SignNewServer(t *testing.T) *Server {
	t.Helper()
	instance := newHopperTestServer(t)
	t.Cleanup(func() { dropSignEditTable(instance) })
	return instance
}

// f31SignRegisterPlayer 把测试会话加入在线列表并刷新快照；writeToNearbyPlayers
// 只从 playerSnapshot 读取玩家。
func f31SignRegisterPlayer(t *testing.T, instance *Server, player *session) {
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

// f31SignNewPlayer 构造一个不经过网络登录的测试会话。
func f31SignNewPlayer(t *testing.T, instance *Server, name string, uuidByte byte, x, y, z float64, yaw float32, buffer *bytes.Buffer) *session {
	t.Helper()
	var writer io.Writer = io.Discard
	if buffer != nil {
		writer = buffer
	}
	player := &session{server: instance, name: name, uuid: [16]byte{uuidByte}, writer: writer}
	player.joined.Store(true)
	player.setPlayerPosition(x, y, z, yaw, 0)
	f31SignRegisterPlayer(t, instance, player)
	return player
}

// f31SignUse 通过 Use Item On 入口右键方块。
func f31SignUse(player *session, x, y, z int, face int32) {
	player.server.handleUseItemOn(player, protocol.UseItemOn{
		Hand: 0, X: x, Y: y, Z: z, Direction: face,
	})
}

// f31SignHold 把指定物品放到主手选中槽位。
func f31SignHold(t *testing.T, player *session, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("创建物品 %s 失败：%v", name, err)
	}
	player.inventory.Set(player.selectedHotbarSlot(), stack)
	return stack
}

// f31SignSetText 写入告示牌方块实体文本（模拟结构模板或上一次编辑的结果）。
func f31SignSetText(t *testing.T, instance *Server, x, y, z int, blockName string, front, back [4]string) {
	t.Helper()
	typeID, ok := signBlockEntityTypeID(blockName)
	if !ok {
		t.Fatalf("缺少告示牌方块实体类型：%s", blockName)
	}
	if err := instance.testWorld().SetBlockEntity(x, y, z, world.BlockEntity{
		TypeID: typeID, FrontText: front, BackText: back,
	}); err != nil {
		t.Fatalf("写入告示牌方块实体失败：%v", err)
	}
}

// f31SignReadPacket 从缓冲区读取一个完整数据包。
func f31SignReadPacket(t *testing.T, buffer *bytes.Buffer) (int32, []byte) {
	t.Helper()
	packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
	if err != nil {
		t.Fatalf("读取数据包失败：%v", err)
	}
	id, _, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解析包 ID 失败：%v", err)
	}
	return id, packet
}

// f31SignReadOpenEditor 跳过其它包，读取 Open Sign Editor 并返回位置与正反面。
func f31SignReadOpenEditor(t *testing.T, buffer *bytes.Buffer) ([3]int, bool) {
	t.Helper()
	for {
		id, packet := f31SignReadPacket(t, buffer)
		if id != protocol.PlayPacketIDOpenSignEditor {
			continue
		}
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析 Open Sign Editor 包 ID 失败：%v", err)
		}
		position, offset, err := protocol.DecodeInt64(packet, offset)
		if err != nil {
			t.Fatalf("解析 Open Sign Editor 位置失败：%v", err)
		}
		front, offset, err := protocol.DecodeBool(packet, offset)
		if err != nil {
			t.Fatalf("解析 Open Sign Editor 正反面失败：%v", err)
		}
		if offset != len(packet) {
			t.Fatalf("Open Sign Editor 有 %d 字节尾随数据", len(packet)-offset)
		}
		x, y, z := protocol.UnpackPosition(position)
		return [3]int{x, y, z}, front
	}
}

// f31SignNBT 是测试用的最小 NBT 值表示（只覆盖告示牌包使用的标签）。
type f31SignNBT struct {
	kind     byte
	str      string
	number   int64
	children map[string]f31SignNBT
	list     []f31SignNBT
}

// f31SignParseNBT 解析网络 NBT 根 Compound（匿名根）。
func f31SignParseNBT(t *testing.T, data []byte) map[string]f31SignNBT {
	t.Helper()
	if len(data) == 0 || data[0] != 0x0A {
		t.Fatalf("NBT 根不是 Compound：%x", data)
	}
	root, offset := f31SignParseCompound(t, data, 1)
	if offset != len(data) {
		t.Fatalf("NBT 有 %d 字节尾随数据", len(data)-offset)
	}
	return root
}

func f31SignParseCompound(t *testing.T, data []byte, offset int) (map[string]f31SignNBT, int) {
	t.Helper()
	result := make(map[string]f31SignNBT)
	for {
		if offset >= len(data) {
			t.Fatal("NBT Compound 截断")
		}
		kind := data[offset]
		offset++
		if kind == 0 {
			return result, offset
		}
		name, next := f31SignParseNBTString(t, data, offset)
		offset = next
		value, next := f31SignParseNBTValue(t, data, offset, kind)
		offset = next
		result[name] = value
	}
}

func f31SignParseNBTString(t *testing.T, data []byte, offset int) (string, int) {
	t.Helper()
	if offset+2 > len(data) {
		t.Fatal("NBT 字符串长度截断")
	}
	length := int(binary.BigEndian.Uint16(data[offset:]))
	offset += 2
	if offset+length > len(data) {
		t.Fatal("NBT 字符串负载截断")
	}
	return string(data[offset : offset+length]), offset + length
}

func f31SignParseNBTValue(t *testing.T, data []byte, offset int, kind byte) (f31SignNBT, int) {
	t.Helper()
	value := f31SignNBT{kind: kind}
	switch kind {
	case 0x01: // TAG_Byte
		if offset >= len(data) {
			t.Fatal("NBT Byte 截断")
		}
		value.number = int64(int8(data[offset]))
		return value, offset + 1
	case 0x03: // TAG_Int
		if offset+4 > len(data) {
			t.Fatal("NBT Int 截断")
		}
		value.number = int64(int32(binary.BigEndian.Uint32(data[offset:])))
		return value, offset + 4
	case 0x08: // TAG_String
		text, next := f31SignParseNBTString(t, data, offset)
		value.str = text
		return value, next
	case 0x09: // TAG_List
		if offset+5 > len(data) {
			t.Fatal("NBT List 头截断")
		}
		elementKind := data[offset]
		length := int(int32(binary.BigEndian.Uint32(data[offset+1:])))
		offset += 5
		if length < 0 {
			t.Fatal("NBT List 长度为负")
		}
		for i := 0; i < length; i++ {
			element, next := f31SignParseNBTValue(t, data, offset, elementKind)
			offset = next
			value.list = append(value.list, element)
		}
		return value, offset
	case 0x0A: // TAG_Compound
		children, next := f31SignParseCompound(t, data, offset)
		value.children = children
		return value, next
	default:
		t.Fatalf("测试 NBT 解析器不支持标签 %#x", kind)
		return value, offset
	}
}

// f31SignReadSync 跳过其它包，读取指定位置的 Block Entity Data 并返回 NBT。
func f31SignReadSync(t *testing.T, buffer *bytes.Buffer, pos [3]int, wantType int32) map[string]f31SignNBT {
	t.Helper()
	for {
		id, packet := f31SignReadPacket(t, buffer)
		if id != protocol.PlayPacketIDBlockEntityData {
			continue
		}
		_, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析 Block Entity Data 包 ID 失败：%v", err)
		}
		position, offset, err := protocol.DecodeInt64(packet, offset)
		if err != nil {
			t.Fatalf("解析 Block Entity Data 位置失败：%v", err)
		}
		x, y, z := protocol.UnpackPosition(position)
		if x != pos[0] || y != pos[1] || z != pos[2] {
			continue
		}
		typeID, consumed, err := protocol.DecodeVarInt(packet[offset:])
		if err != nil {
			t.Fatalf("解析方块实体类型失败：%v", err)
		}
		if wantType != 0 && typeID != wantType {
			t.Fatalf("方块实体类型 = %d, want %d", typeID, wantType)
		}
		return f31SignParseNBT(t, packet[offset+consumed:])
	}
}

func f31SignNBTChildren(t *testing.T, root map[string]f31SignNBT, name string) map[string]f31SignNBT {
	t.Helper()
	value, ok := root[name]
	if !ok || value.kind != 0x0A {
		t.Fatalf("NBT 字段 %s 不是 Compound：%+v", name, value)
	}
	return value.children
}

func f31SignNBTString(t *testing.T, root map[string]f31SignNBT, name string) string {
	t.Helper()
	value, ok := root[name]
	if !ok || value.kind != 0x08 {
		t.Fatalf("NBT 字段 %s 不是 String：%+v", name, value)
	}
	return value.str
}

func f31SignNBTInt(t *testing.T, root map[string]f31SignNBT, name string) int64 {
	t.Helper()
	value, ok := root[name]
	if !ok || (value.kind != 0x01 && value.kind != 0x03) {
		t.Fatalf("NBT 字段 %s 不是 Byte/Int：%+v", name, value)
	}
	return value.number
}

func f31SignNBTMessages(t *testing.T, text map[string]f31SignNBT) []string {
	t.Helper()
	value, ok := text["messages"]
	if !ok || value.kind != 0x09 || len(value.list) != 4 {
		t.Fatalf("messages 不是 4 元素 List：%+v", value)
	}
	result := make([]string, 0, 4)
	for _, element := range value.list {
		if element.kind != 0x08 {
			t.Fatalf("messages 元素不是 String：%+v", element)
		}
		result = append(result, element.str)
	}
	return result
}

// TestF31SignOpenEditorRightClick 验证空手右键告示牌：先发 Block Update，
// 再发 Open Sign Editor；正面/背面由玩家相对告示牌的位置决定。
func TestF31SignOpenEditorRightClick(t *testing.T) {
	instance := f31SignNewServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, "minecraft:oak_sign")

	southBuffer := &bytes.Buffer{}
	south := f31SignNewPlayer(t, instance, "F31SignSouth", 0xF1, float64(x)+0.5, float64(y), float64(z)+1.5, 180, southBuffer)
	f31SignUse(south, x, y, z, 1)

	id, packet := f31SignReadPacket(t, southBuffer)
	if id != protocol.PlayPacketIDBlockUpdate {
		t.Fatalf("第一个包 ID = %#x, want Block Update %#x", id, protocol.PlayPacketIDBlockUpdate)
	}
	_, offset, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatal(err)
	}
	position, _, err := protocol.DecodeInt64(packet, offset)
	if err != nil {
		t.Fatal(err)
	}
	if px, py, pz := protocol.UnpackPosition(position); px != x || py != y || pz != z {
		t.Fatalf("Block Update 位置 = (%d,%d,%d)", px, py, pz)
	}
	openedAt, front := f31SignReadOpenEditor(t, southBuffer)
	if openedAt != [3]int{x, y, z} || !front {
		t.Fatalf("Open Sign Editor = %v front=%v, want %v front=true", openedAt, front, [3]int{x, y, z})
	}
	table := signEditTableFor(instance)
	key := signEditKey{dim: world.DimensionOverworld, pos: [3]int{x, y, z}}
	if got := table.get(key).editor; got != south.uuid {
		t.Fatalf("编辑者 UUID = %x, want %x", got, south.uuid)
	}

	// 同一玩家移动到北侧：同一块立式告示牌（rotation=0）的背面。
	southBuffer.Reset()
	south.setPlayerPosition(float64(x)+0.5, float64(y), float64(z)-0.5, 0, 0)
	f31SignUse(south, x, y, z, 1)
	openedAt, front = f31SignReadOpenEditor(t, southBuffer)
	if openedAt != [3]int{x, y, z} || front {
		t.Fatalf("背面 Open Sign Editor = %v front=%v, want %v front=false", openedAt, front, [3]int{x, y, z})
	}
}

// TestF31SignPlacementOpensEditor 验证放置告示牌后自动打开正面编辑器
// （原版 SignItem.updateCustomBlockEntityTag → openTextEdit(front=true)）。
func TestF31SignPlacementOpensEditor(t *testing.T) {
	instance := f31SignNewServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, "minecraft:stone")

	buffer := &bytes.Buffer{}
	player := f31SignNewPlayer(t, instance, "F31SignPlace", 0xF2, float64(x)+0.5, float64(y)+1, float64(z)+1.5, 180, buffer)
	f31SignHold(t, player, "minecraft:oak_sign", 2)
	f31SignUse(player, x, y, z, 1) // 点击石头顶面，告示牌放到上方

	openedAt, front := f31SignReadOpenEditor(t, buffer)
	if openedAt != [3]int{x, y + 1, z} || !front {
		t.Fatalf("放置后 Open Sign Editor = %v front=%v, want %v front=true", openedAt, front, [3]int{x, y + 1, z})
	}
	state := instance.testWorld().BlockAtNoLoad(x, y+1, z)
	name, ok := instance.blockNameOf(state)
	if !ok || !registry.IsSignName(name) {
		t.Fatalf("放置位置方块 = %q (ok=%v), want 告示牌", name, ok)
	}
	if editor := signEditTableFor(instance).get(signEditKey{dim: world.DimensionOverworld, pos: [3]int{x, y + 1, z}}).editor; editor != player.uuid {
		t.Fatalf("放置后编辑者 = %x, want %x", editor, player.uuid)
	}
}

// TestF31SignUpdateWritesFrontAndSyncs 验证提交正面文本后写入方块实体，并向
// 附近玩家发送含 messages/color/has_glowing_text/is_waxed 的 Block Entity Data。
func TestF31SignUpdateWritesFrontAndSyncs(t *testing.T) {
	instance := f31SignNewServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, "minecraft:oak_sign")

	editorBuffer := &bytes.Buffer{}
	editor := f31SignNewPlayer(t, instance, "F31SignEditor", 0xF3, float64(x)+0.5, float64(y), float64(z)+1.5, 180, editorBuffer)
	observerBuffer := &bytes.Buffer{}
	f31SignNewPlayer(t, instance, "F31SignObserver", 0xF4, float64(x)+1.5, float64(y), float64(z)+1.5, 180, observerBuffer)

	f31SignUse(editor, x, y, z, 1)
	if _, front := f31SignReadOpenEditor(t, editorBuffer); !front {
		t.Fatal("正面编辑器未打开")
	}

	// §c 是旧式格式码：原版 handleSignUpdate 先用 ChatFormatting.stripFormatting
	// 删除，再写入告示牌。
	lines := [4]string{"第一行", "second", "", "😀"}
	rawLines := [4]string{"§c第一行", "second", "", "😀"}
	instance.handleSignUpdate(editor, protocol.SignUpdate{X: x, Y: y, Z: z, Front: true, Lines: rawLines})

	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.FrontText != lines {
		t.Fatalf("FrontText = %q, want %q", entity.FrontText, lines)
	}
	if entity.BackText != [4]string{} {
		t.Fatalf("BackText = %q, want 空", entity.BackText)
	}

	typeID, ok := signBlockEntityTypeID("minecraft:oak_sign")
	if !ok {
		t.Fatal("缺少 minecraft:sign 方块实体类型")
	}
	nbt := f31SignReadSync(t, observerBuffer, [3]int{x, y, z}, typeID)
	if got := f31SignNBTString(t, nbt, "id"); got != "minecraft:sign" {
		t.Fatalf("id = %q, want minecraft:sign", got)
	}
	front := f31SignNBTChildren(t, nbt, "front_text")
	messages := f31SignNBTMessages(t, front)
	for index, want := range lines {
		if messages[index] != want {
			t.Fatalf("front_text.messages[%d] = %q, want %q", index, messages[index], want)
		}
	}
	if got := f31SignNBTString(t, front, "color"); got != "black" {
		t.Fatalf("front_text.color = %q, want black", got)
	}
	if got := f31SignNBTInt(t, front, "has_glowing_text"); got != 0 {
		t.Fatalf("front_text.has_glowing_text = %d, want 0", got)
	}
	if got := f31SignNBTInt(t, nbt, "is_waxed"); got != 0 {
		t.Fatalf("is_waxed = %d, want 0", got)
	}

	// 非编辑者的提交不生效。
	observer := instance.playerByUUID([16]byte{0xF4})
	instance.handleSignUpdate(observer, protocol.SignUpdate{X: x, Y: y, Z: z, Front: true, Lines: [4]string{"hacked"}})
	entity, err = instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.FrontText != lines {
		t.Fatalf("非编辑者修改了文本：%q", entity.FrontText)
	}
}

// TestF31SignUpdateBackSideAndDistance 验证背面编辑，以及走远后的提交被拒绝。
func TestF31SignUpdateBackSideAndDistance(t *testing.T) {
	instance := f31SignNewServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, "minecraft:oak_sign")

	buffer := &bytes.Buffer{}
	player := f31SignNewPlayer(t, instance, "F31SignBack", 0xF5, float64(x)+0.5, float64(y), float64(z)-0.5, 0, buffer)
	f31SignUse(player, x, y, z, 1)
	if _, front := f31SignReadOpenEditor(t, buffer); front {
		t.Fatal("北侧应打开背面编辑器")
	}
	backLines := [4]string{"back one", "", "", ""}
	instance.handleSignUpdate(player, protocol.SignUpdate{X: x, Y: y, Z: z, Front: false, Lines: backLines})
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.BackText != backLines || entity.FrontText != [4]string{} {
		t.Fatalf("BackText = %q, FrontText = %q", entity.BackText, entity.FrontText)
	}

	// 重新打开编辑器后走远：提交应被拒绝并清除编辑者。
	buffer.Reset()
	f31SignUse(player, x, y, z, 1)
	if _, front := f31SignReadOpenEditor(t, buffer); front {
		t.Fatal("北侧应打开背面编辑器")
	}
	player.setPlayerPosition(float64(x)+40.5, float64(y), float64(z)+0.5, 0, 0)
	instance.handleSignUpdate(player, protocol.SignUpdate{X: x, Y: y, Z: z, Front: false, Lines: [4]string{"too far"}})
	entity, err = instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.BackText != backLines {
		t.Fatalf("走远后的提交被写入：%q", entity.BackText)
	}
	if editor := signEditTableFor(instance).get(signEditKey{dim: world.DimensionOverworld, pos: [3]int{x, y, z}}).editor; editor != ([16]byte{}) {
		t.Fatalf("走远后编辑者未清除：%x", editor)
	}
}

// TestF31SignDyeGlowWax 验证染料改色、发光墨囊、蜜脾蜡封与蜡封右键不再打开编辑器。
func TestF31SignDyeGlowWax(t *testing.T) {
	instance := f31SignNewServer(t)
	x, y, z := 6, 100, 6
	placeBlockAt(t, instance, x, y, z, "minecraft:oak_sign")
	lines := [4]string{"hello", "", "", ""}
	f31SignSetText(t, instance, x, y, z, "minecraft:oak_sign", lines, [4]string{})

	buffer := &bytes.Buffer{}
	player := f31SignNewPlayer(t, instance, "F31SignDye", 0xF6, float64(x)+0.5, float64(y), float64(z)+1.5, 180, buffer)
	typeID, ok := signBlockEntityTypeID("minecraft:oak_sign")
	if !ok {
		t.Fatal("缺少 minecraft:sign 方块实体类型")
	}

	// 红色染料：front_text.color = red，消耗 1 个。
	stack := f31SignHold(t, player, "minecraft:red_dye", 2)
	f31SignUse(player, x, y, z, 1)
	nbt := f31SignReadSync(t, buffer, [3]int{x, y, z}, typeID)
	front := f31SignNBTChildren(t, nbt, "front_text")
	if got := f31SignNBTString(t, front, "color"); got != "red" {
		t.Fatalf("染色后 color = %q, want red", got)
	}
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.Count != stack.Count-1 {
		t.Fatalf("染料数量 = %d, want %d", got.Count, stack.Count-1)
	}
	buffer.Reset()

	// 发光墨囊：front_text.has_glowing_text = 1。
	f31SignHold(t, player, "minecraft:glow_ink_sac", 1)
	f31SignUse(player, x, y, z, 1)
	nbt = f31SignReadSync(t, buffer, [3]int{x, y, z}, typeID)
	front = f31SignNBTChildren(t, nbt, "front_text")
	if got := f31SignNBTInt(t, front, "has_glowing_text"); got != 1 {
		t.Fatalf("发光后 has_glowing_text = %d, want 1", got)
	}
	buffer.Reset()

	// 蜜脾：is_waxed = 1。
	f31SignHold(t, player, "minecraft:honeycomb", 1)
	f31SignUse(player, x, y, z, 1)
	nbt = f31SignReadSync(t, buffer, [3]int{x, y, z}, typeID)
	if got := f31SignNBTInt(t, nbt, "is_waxed"); got != 1 {
		t.Fatalf("蜡封后 is_waxed = %d, want 1", got)
	}
	buffer.Reset()

	// 蜡封后空手右键：不再发送 Open Sign Editor。
	player.inventory.Set(player.selectedHotbarSlot(), item.Empty())
	f31SignUse(player, x, y, z, 1)
	for buffer.Len() > 0 {
		id, _ := f31SignReadPacket(t, buffer)
		if id == protocol.PlayPacketIDOpenSignEditor {
			t.Fatal("蜡封告示牌不应打开编辑器")
		}
	}

	// 蜡封后提交也被拒绝。
	instance.handleSignUpdate(player, protocol.SignUpdate{X: x, Y: y, Z: z, Front: true, Lines: [4]string{"waxed"}})
	entity, err := instance.testWorld().BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.FrontText != lines {
		t.Fatalf("蜡封后文本被修改：%q", entity.FrontText)
	}
}

// TestF31SignPersistenceAndBreakCleanup 验证编辑后的文本经区块保存/重载保留，
// 破坏掉落仍是告示牌物品，并且破坏会删除方块实体。
func TestF31SignPersistenceAndBreakCleanup(t *testing.T) {
	instance := f31SignNewServer(t)
	x, y, z := 6, 100, 6
	state := placeBlockAt(t, instance, x, y, z, "minecraft:oak_sign")
	w := instance.testWorld()

	buffer := &bytes.Buffer{}
	player := f31SignNewPlayer(t, instance, "F31SignPersist", 0xF7, float64(x)+0.5, float64(y), float64(z)+1.5, 180, buffer)
	f31SignUse(player, x, y, z, 1)
	if _, front := f31SignReadOpenEditor(t, buffer); !front {
		t.Fatal("正面编辑器未打开")
	}
	lines := [4]string{"persist me", "line 2", "", ""}
	instance.handleSignUpdate(player, protocol.SignUpdate{X: x, Y: y, Z: z, Front: true, Lines: lines})

	// 保存并清除区块缓存，再按需要从磁盘加载。
	if _, err := w.UnloadAll(); err != nil {
		t.Fatalf("UnloadAll: %v", err)
	}
	entity, err := w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.FrontText != lines {
		t.Fatalf("重载后 FrontText = %q, want %q", entity.FrontText, lines)
	}

	// 破坏掉落：立式告示牌掉落同名物品（原版战利品表自映射）。
	drops := instance.blockDrops(state, item.Empty())
	if len(drops) != 1 || drops[0].Item != "minecraft:oak_sign" || drops[0].Count != 1 {
		t.Fatalf("告示牌掉落 = %+v, want 1×minecraft:oak_sign", drops)
	}

	// 破坏钩子删除方块实体（避免文本残留在空气位置）。
	instance.playerBreakHooks(player, world.DimensionOverworld, w, x, y, z, state)
	entity, err = w.BlockEntityAt(x, y, z)
	if err != nil {
		t.Fatal(err)
	}
	if entity.TypeID != 0 || entity.FrontText != [4]string{} {
		t.Fatalf("破坏后仍残留方块实体：%+v", entity)
	}
	if editor := signEditTableFor(instance).get(signEditKey{dim: world.DimensionOverworld, pos: [3]int{x, y, z}}).editor; editor != ([16]byte{}) {
		t.Fatalf("破坏后编辑者状态未清理：%x", editor)
	}
}
