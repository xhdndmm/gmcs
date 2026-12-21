//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 本文件为“已发送但尚未接入官方客户端 oracle”的 clientbound 包补字节级布局测试。
//
// 每个 TestClientboundLayout<Packet> 都按编码函数的字段顺序逐字段解码，断言
// 字段类型/宽度/顺序与可选标志，并在最后断言没有剩余字节——布局一旦被改动
// （顺序互换、VarInt 换成定长、可选前辍丢失）测试立即失败。
//
// 覆盖的边界：VarInt 多字节编码（≥128）、int16/int32/int64 定长大端、
// optional 缺失/存在、UUID 16 字节二进制、字符串与数组的 VarInt 长度前缀、
// 文本组件的网络 NBT（u16 长度前缀）、bool 单字节。
//
// 这些断言只锁定 gmcs 当前实现与 1.21.11 包布局的一致性；官方 StreamCodec 的
// 端到端校验仍由 internal/protocol/oracle_test.go 负责（需要客户端 jar，
// 见 docs/PACKET_ORACLE.md）。

import (
	"bytes"
	"fmt"
	"testing"
)

// packetLayoutCursor 逐字段读取一个已编码的 clientbound 包。
type packetLayoutCursor struct {
	t      *testing.T
	packet string
	data   []byte
	offset int
}

func newPacketLayout(t *testing.T, packet string, data []byte) *packetLayoutCursor {
	t.Helper()
	if len(data) == 0 {
		t.Fatalf("%s: 编码结果为空", packet)
	}
	return &packetLayoutCursor{t: t, packet: packet, data: data}
}

func (c *packetLayoutCursor) remaining() int { return len(c.data) - c.offset }

func (c *packetLayoutCursor) failf(format string, args ...any) {
	c.t.Helper()
	c.t.Fatalf("%s 偏移 %d/%d: %s", c.packet, c.offset, len(c.data), fmt.Sprintf(format, args...))
}

func (c *packetLayoutCursor) take(field string, size int) []byte {
	c.t.Helper()
	if size < 0 || c.remaining() < size {
		c.failf("%s 需要 %d 字节，剩余 %d", field, size, c.remaining())
	}
	out := c.data[c.offset : c.offset+size]
	c.offset += size
	return out
}

// varInt 断言一个 VarInt 字段的值。
func (c *packetLayoutCursor) varInt(field string, want int32) {
	c.t.Helper()
	c.varIntSized(field, want, -1)
}

// varIntSized 断言一个 VarInt 字段的值与编码宽度（width < 0 表示不检查宽度）。
func (c *packetLayoutCursor) varIntSized(field string, want int32, width int) {
	c.t.Helper()
	value, size, err := DecodeVarInt(c.data[c.offset:])
	if err != nil {
		c.failf("%s VarInt 解码失败: %v", field, err)
	}
	c.offset += size
	if value != want {
		c.failf("%s = %d, want %d", field, value, want)
	}
	if width >= 0 && size != width {
		c.failf("%s 编码宽度 = %d 字节, want %d", field, size, width)
	}
}

func (c *packetLayoutCursor) int16(field string, want int16) {
	c.t.Helper()
	value, next, err := DecodeInt16(c.data, c.offset)
	if err != nil {
		c.failf("%s int16 解码失败: %v", field, err)
	}
	c.offset = next
	if value != want {
		c.failf("%s = %d, want %d", field, value, want)
	}
}

func (c *packetLayoutCursor) int32(field string, want int32) {
	c.t.Helper()
	value, next, err := DecodeInt32(c.data, c.offset)
	if err != nil {
		c.failf("%s int32 解码失败: %v", field, err)
	}
	c.offset = next
	if value != want {
		c.failf("%s = %d, want %d", field, value, want)
	}
}

func (c *packetLayoutCursor) int64(field string, want int64) {
	c.t.Helper()
	value, next, err := DecodeInt64(c.data, c.offset)
	if err != nil {
		c.failf("%s int64 解码失败: %v", field, err)
	}
	c.offset = next
	if value != want {
		c.failf("%s = %d, want %d", field, value, want)
	}
}

func (c *packetLayoutCursor) float32(field string, want float32) {
	c.t.Helper()
	value, next, err := DecodeFloat32(c.data, c.offset)
	if err != nil {
		c.failf("%s float32 解码失败: %v", field, err)
	}
	c.offset = next
	if value != want {
		c.failf("%s = %v, want %v", field, value, want)
	}
}

func (c *packetLayoutCursor) float64(field string, want float64) {
	c.t.Helper()
	value, next, err := DecodeFloat64(c.data, c.offset)
	if err != nil {
		c.failf("%s float64 解码失败: %v", field, err)
	}
	c.offset = next
	if value != want {
		c.failf("%s = %v, want %v", field, value, want)
	}
}

// boolean 断言一个 bool 占且仅占一个字节。
func (c *packetLayoutCursor) boolean(field string, want bool) {
	c.t.Helper()
	value, next, err := DecodeBool(c.data, c.offset)
	if err != nil {
		c.failf("%s bool 解码失败: %v", field, err)
	}
	if next != c.offset+1 {
		c.failf("%s bool 宽度 = %d 字节, want 1", field, next-c.offset)
	}
	c.offset = next
	if value != want {
		c.failf("%s = %v, want %v", field, value, want)
	}
}

// byteValue 断言一个无符号单字节字段。
func (c *packetLayoutCursor) byteValue(field string, want byte) {
	c.t.Helper()
	if got := c.take(field, 1)[0]; got != want {
		c.failf("%s = %#x, want %#x", field, got, want)
	}
}

func (c *packetLayoutCursor) raw(field string, want []byte) {
	c.t.Helper()
	if got := c.take(field, len(want)); !bytes.Equal(got, want) {
		c.failf("%s = % x, want % x", field, got, want)
	}
}

func (c *packetLayoutCursor) uuid(field string, want [16]byte) {
	c.t.Helper()
	c.raw(field, want[:])
}

// text 断言一个带 VarInt 长度前缀的协议字符串。
func (c *packetLayoutCursor) text(field string, want string) {
	c.t.Helper()
	length, size, err := DecodeVarInt(c.data[c.offset:])
	if err != nil {
		c.failf("%s 长度前缀解码失败: %v", field, err)
	}
	c.offset += size
	if int(length) != len(want) {
		c.failf("%s 长度 = %d, want %d（VarInt 前缀）", field, length, len(want))
	}
	c.raw(field, []byte(want))
}

// nbtText 断言一个网络 NBT String Tag（0x08 + u16 长度 + 内容）。
func (c *packetLayoutCursor) nbtText(field string, want string) {
	c.t.Helper()
	if got := c.take(field+" tag", 1)[0]; got != nbtTagString {
		c.failf("%s tag = %#x, want %#x", field, got, nbtTagString)
	}
	length := c.take(field+" 长度", 2)
	if got := int(length[0])<<8 | int(length[1]); got != len(want) {
		c.failf("%s u16 长度 = %d, want %d", field, got, len(want))
	}
	c.raw(field, []byte(want))
}

// nbtStringPayload 断言一个 NBT 字符串负载（不含 tag，直接 u16 长度 + 内容）。
func (c *packetLayoutCursor) nbtStringPayload(field string, want string) {
	c.t.Helper()
	length := c.take(field+" 长度", 2)
	if got := int(length[0])<<8 | int(length[1]); got != len(want) {
		c.failf("%s u16 长度 = %d, want %d", field, got, len(want))
	}
	c.raw(field, []byte(want))
}

// nbt 断言一个完整的网络 NBT 标签（任意类型），返回其字节长度。
func (c *packetLayoutCursor) nbt(field string) int {
	c.t.Helper()
	end, err := SkipNBT(c.data, c.offset)
	if err != nil {
		c.failf("%s NBT 解析失败: %v", field, err)
	}
	size := end - c.offset
	c.offset = end
	return size
}

// end 断言包已恰好结束。
func (c *packetLayoutCursor) end() {
	c.t.Helper()
	if c.remaining() != 0 {
		c.failf("包尾多出 %d 字节: % x", c.remaining(), c.data[c.offset:])
	}
}

func TestClientboundLayoutAnimate(t *testing.T) {
	c := newPacketLayout(t, "animate", EncodeAnimate(300, 3))
	c.varInt("packet id", 0x02)
	c.varIntSized("entity id", 300, 2) // VarInt 多字节
	c.byteValue("animation", 3)        // u8
	c.end()
}

func TestClientboundLayoutBlockAction(t *testing.T) {
	c := newPacketLayout(t, "block_action", EncodeBlockAction(10, 64, -3, 1, 2, 54))
	c.varInt("packet id", 0x07)
	c.int64("position", PackPosition(10, 64, -3))
	c.byteValue("param a", 1)
	c.byteValue("param b", 2)
	c.varInt("block id", 54)
	c.end()
}

func TestClientboundLayoutBlockChangedAck(t *testing.T) {
	c := newPacketLayout(t, "block_changed_ack", EncodeBlockChangedAck(300))
	c.varInt("packet id", 0x04)
	c.varIntSized("sequence", 300, 2)
	c.end()
}

func TestClientboundLayoutBlockDestruction(t *testing.T) {
	c := newPacketLayout(t, "block_destruction", EncodeBlockDestruction(42, 10, 64, -3, -1))
	c.varInt("packet id", 0x05)
	c.varInt("entity id", 42)
	c.int64("position", PackPosition(10, 64, -3))
	c.byteValue("progress", 0xFF) // int8 -1 → 单字节
	c.end()
}

func TestClientboundLayoutEntityHeadRotation(t *testing.T) {
	c := newPacketLayout(t, "rotate_head", EncodeEntityHeadRotation(300, 90))
	c.varInt("packet id", 0x51)
	c.varIntSized("entity id", 300, 2)
	c.byteValue("head yaw", 64) // 90° → 1/256 圈
	c.end()

	c = newPacketLayout(t, "rotate_head", EncodeEntityHeadRotation(7, -90))
	c.varInt("packet id", 0x51)
	c.varInt("entity id", 7)
	c.byteValue("head yaw", 0xC0) // -64 的补码
	c.end()
}

func TestClientboundLayoutEntityMetadataByte(t *testing.T) {
	c := newPacketLayout(t, "set_entity_data/byte", EncodeEntityMetadataByte(300, 16, 0x7F))
	c.varInt("packet id", 0x61)
	c.varIntSized("entity id", 300, 2)
	c.byteValue("index", 16)
	c.varInt("type", 0) // byte
	c.byteValue("value", 0x7F)
	c.byteValue("terminator", 0xFF)
	c.end()
}

func TestClientboundLayoutEntityMetadataFloat(t *testing.T) {
	c := newPacketLayout(t, "set_entity_data/float", EncodeEntityMetadataFloat(300, 9, 1.5))
	c.varInt("packet id", 0x61)
	c.varIntSized("entity id", 300, 2)
	c.byteValue("index", 9)
	c.varInt("type", 3) // float
	c.float32("value", 1.5)
	c.byteValue("terminator", 0xFF)
	c.end()
}

func TestClientboundLayoutEntityMetadataBool(t *testing.T) {
	c := newPacketLayout(t, "set_entity_data/boolean", EncodeEntityMetadataBool(300, 17, true))
	c.varInt("packet id", 0x61)
	c.varIntSized("entity id", 300, 2)
	c.byteValue("index", 17)
	c.varInt("type", 8) // boolean
	c.byteValue("value", 1)
	c.byteValue("terminator", 0xFF)
	c.end()

	c = newPacketLayout(t, "set_entity_data/boolean", EncodeEntityMetadataBool(300, 17, false))
	c.varInt("packet id", 0x61)
	c.varInt("entity id", 300)
	c.byteValue("index", 17)
	c.varInt("type", 8)
	c.byteValue("value", 0)
	c.byteValue("terminator", 0xFF)
	c.end()
}

func TestClientboundLayoutEntityMetadataVarInt(t *testing.T) {
	c := newPacketLayout(t, "set_entity_data/varint", EncodeEntityMetadataVarInt(300, 1, 300))
	c.varInt("packet id", 0x61)
	c.varIntSized("entity id", 300, 2)
	c.byteValue("index", 1)
	c.varInt("type", 1) // varint
	c.varIntSized("value", 300, 2)
	c.byteValue("terminator", 0xFF)
	c.end()
}

func TestClientboundLayoutEntityVelocity(t *testing.T) {
	// 低速向量 0,0,0 的 LpVec3 是单个 0x00 字节（1.21.2+ 布局）。
	c := newPacketLayout(t, "set_entity_motion", EncodeEntityVelocity(300, 0, 0, 0))
	c.varInt("packet id", 0x63)
	c.varIntSized("entity id", 300, 2)
	c.byteValue("lpvec3 (zero)", 0x00)
	c.end()
}

func TestClientboundLayoutSoundEffect(t *testing.T) {
	c := newPacketLayout(t, "sound", EncodeSoundEffect(1251, 2, 1.5, 64, -3.25, 1, 1, 0))
	c.varInt("packet id", 0x73)
	c.varInt("sound holder", 1251+1) // Holder 编码为注册表 ID + 1
	c.varInt("category", 2)
	c.int32("x", 12)  // 1.5 × 8
	c.int32("y", 512) // 64 × 8
	c.int32("z", -26) // -3.25 × 8
	c.float32("volume", 1)
	c.float32("pitch", 1)
	c.int64("seed", 0)
	c.end()
}

func TestClientboundLayoutOpenScreen(t *testing.T) {
	c := newPacketLayout(t, "open_screen", EncodeOpenScreen(3, MenuTypeGeneric9x3, "Chest"))
	c.varInt("packet id", 0x39)
	c.varInt("window id", 3)
	c.varInt("menu type", MenuTypeGeneric9x3)
	c.nbtText("title", "Chest")
	c.end()
}

func TestClientboundLayoutContainerClose(t *testing.T) {
	c := newPacketLayout(t, "container_close", EncodeContainerClose(3))
	c.varInt("packet id", 0x11)
	c.varInt("window id", 3)
	c.end()
}

func TestClientboundLayoutContainerSetContent(t *testing.T) {
	slots := [][]byte{{0x00}, {0x01, 0x02}}
	carried := []byte{0x00}
	c := newPacketLayout(t, "container_set_content", EncodeContainerSetContent(3, 7, slots, carried))
	c.varInt("packet id", 0x12)
	c.varInt("window id", 3)
	c.varInt("state id", 7)
	c.varInt("slot count", 2)
	c.raw("slot 0", slots[0])
	c.raw("slot 1", slots[1])
	c.raw("carried item", carried)
	c.end()
}

func TestClientboundLayoutSetContainerSlot(t *testing.T) {
	c := newPacketLayout(t, "container_set_slot", EncodeSetContainerSlot(3, 7, 2, []byte{0x00}))
	c.varInt("packet id", 0x14)
	c.varInt("window id", 3)
	c.varInt("state id", 7)
	c.int16("slot", 2) // i16 定长 2 字节
	c.raw("slot data", []byte{0x00})
	c.end()

	// 大槽位号（>127）走定长 int16 而不是 VarInt。
	c = newPacketLayout(t, "container_set_slot", EncodeSetContainerSlot(3, 7, 300, nil))
	c.varInt("packet id", 0x14)
	c.varInt("window id", 3)
	c.varInt("state id", 7)
	c.int16("slot", 300)
	c.end()
}

func TestClientboundLayoutSetCursorItem(t *testing.T) {
	c := newPacketLayout(t, "set_cursor_item", EncodeSetCursorItem([]byte{0x01, 0x02}))
	c.varInt("packet id", 0x5E)
	c.raw("cursor item", []byte{0x01, 0x02})
	c.end()
}

func TestClientboundLayoutSetContainerProperty(t *testing.T) {
	c := newPacketLayout(t, "container_set_data", EncodeSetContainerProperty(3, 2, 100))
	c.varInt("packet id", 0x13)
	c.varInt("window id", 3)
	c.int16("property", 2)
	c.int16("value", 100)
	c.end()
}

func TestClientboundLayoutChunkBatchStart(t *testing.T) {
	c := newPacketLayout(t, "chunk_batch_start", EncodeChunkBatchStart())
	c.varInt("packet id", 0x0C)
	c.end() // 空负载
}

func TestClientboundLayoutChunkBatchFinished(t *testing.T) {
	c := newPacketLayout(t, "chunk_batch_finished", EncodeChunkBatchFinished(300))
	c.varInt("packet id", 0x0B)
	c.varIntSized("batch size", 300, 2)
	c.end()
}

func TestClientboundLayoutSetCenterChunk(t *testing.T) {
	c := newPacketLayout(t, "set_chunk_cache_center", EncodeSetCenterChunk(3, -7))
	c.varInt("packet id", 0x5C)
	c.varInt("chunk x", 3)
	c.varIntSized("chunk z", -7, 5) // 负数 VarInt 固定 5 字节
	c.end()
}

func TestClientboundLayoutForgetLevelChunk(t *testing.T) {
	packet := EncodeForgetLevelChunk(3, -7)
	if len(packet) != 1+4+4 {
		t.Fatalf("forget_level_chunk 长度 = %d, want 9（Z、X 均为定长 int32）", len(packet))
	}
	c := newPacketLayout(t, "forget_level_chunk", packet)
	c.varInt("packet id", 0x25)
	c.int32("chunk z", -7) // 字段顺序是 Z、X
	c.int32("chunk x", 3)
	c.end()
}

func TestClientboundLayoutClearTitles(t *testing.T) {
	c := newPacketLayout(t, "clear_titles", EncodeClearTitles(false))
	c.varInt("packet id", 0x0E)
	c.boolean("reset times", false)
	c.end()
}

func TestClientboundLayoutSetTitleText(t *testing.T) {
	c := newPacketLayout(t, "set_title_text", EncodeSetTitleText(AppendNBTString(nil, "Hi")))
	c.varInt("packet id", 0x70)
	c.nbtText("title", "Hi")
	c.end()
}

func TestClientboundLayoutSetSubtitleText(t *testing.T) {
	c := newPacketLayout(t, "set_subtitle_text", EncodeSetSubtitleText(AppendNBTString(nil, "Sub")))
	c.varInt("packet id", 0x6E)
	c.nbtText("subtitle", "Sub")
	c.end()
}

func TestClientboundLayoutSetActionBarText(t *testing.T) {
	c := newPacketLayout(t, "set_action_bar_text", EncodeSetActionBarText(AppendNBTString(nil, "Bar")))
	c.varInt("packet id", 0x55)
	c.nbtText("action bar", "Bar")
	c.end()
}

func TestClientboundLayoutSetTitlesAnimation(t *testing.T) {
	packet := EncodeSetTitlesAnimation(10, 70, 20)
	if len(packet) != 1+4*3 {
		t.Fatalf("set_titles_animation 长度 = %d, want 13（三个定长 int32）", len(packet))
	}
	c := newPacketLayout(t, "set_titles_animation", packet)
	c.varInt("packet id", 0x71)
	c.int32("fade in", 10)
	c.int32("stay", 70)
	c.int32("fade out", 20)
	c.end()
}

func TestClientboundLayoutSetObjective(t *testing.T) {
	c := newPacketLayout(t, "set_objective", EncodeSetObjective("points", "Points", ObjectiveMethodAdd))
	c.varInt("packet id", 0x68)
	c.text("objective name", "points")
	c.byteValue("method", ObjectiveMethodAdd)
	c.nbtText("display name", "Points")
	c.varInt("render type", 0)        // integer
	c.boolean("number format", false) // Optional 不存在
	c.end()
}

func TestClientboundLayoutSetObjectiveWithRenderType(t *testing.T) {
	c := newPacketLayout(t, "set_objective", EncodeSetObjectiveWithRenderType("points", "Points", ObjectiveMethodChange, 1))
	c.varInt("packet id", 0x68)
	c.text("objective name", "points")
	c.byteValue("method", ObjectiveMethodChange)
	c.nbtText("display name", "Points")
	c.varInt("render type", 1) // hearts
	c.boolean("number format", false)
	c.end()

	// method = remove 时没有后续负载。
	c = newPacketLayout(t, "set_objective", EncodeSetObjective("points", "", ObjectiveMethodRemove))
	c.varInt("packet id", 0x68)
	c.text("objective name", "points")
	c.byteValue("method", ObjectiveMethodRemove)
	c.end()
}

func TestClientboundLayoutSetDisplayObjective(t *testing.T) {
	c := newPacketLayout(t, "set_display_objective", EncodeSetDisplayObjective(ScoreboardSlotSidebar, "points"))
	c.varInt("packet id", 0x60)
	c.varInt("display slot", ScoreboardSlotSidebar)
	c.text("objective name", "points")
	c.end()
}

func TestClientboundLayoutSetScore(t *testing.T) {
	c := newPacketLayout(t, "set_score", EncodeSetScore("Alice", "points", 7))
	c.varInt("packet id", 0x6C)
	c.text("owner", "Alice")
	c.text("objective name", "points")
	c.varInt("score", 7)
	c.boolean("display name", false) // Optional Component 不存在
	c.boolean("number format", false)
	c.end()
}

func TestClientboundLayoutResetScore(t *testing.T) {
	c := newPacketLayout(t, "reset_score", EncodeResetScore("Alice", "points", true))
	c.varInt("packet id", 0x4D)
	c.text("owner", "Alice")
	c.boolean("has objective", true)
	c.text("objective name", "points")
	c.end()

	c = newPacketLayout(t, "reset_score", EncodeResetScore("Alice", "points", false))
	c.varInt("packet id", 0x4D)
	c.text("owner", "Alice")
	c.boolean("has objective", false)
	c.end()
}

func TestClientboundLayoutRecipeBookRemove(t *testing.T) {
	c := newPacketLayout(t, "recipe_book_remove", EncodeRecipeBookRemove([]int32{7, 300}))
	c.varInt("packet id", 0x49)
	c.varInt("display id count", 2)
	c.varInt("display id 0", 7)
	c.varIntSized("display id 1", 300, 2)
	c.end()
}

func TestClientboundLayoutRecipeBookSettings(t *testing.T) {
	c := newPacketLayout(t, "recipe_book_settings", EncodeRecipeBookSettings(
		RecipeBookSetting{Open: true, Filtering: true},
		RecipeBookSetting{Open: true},
		RecipeBookSetting{Filtering: true},
		RecipeBookSetting{},
	))
	c.varInt("packet id", 0x4A)
	c.boolean("crafting open", true)
	c.boolean("crafting filtering", true)
	c.boolean("furnace open", true)
	c.boolean("furnace filtering", false)
	c.boolean("blast open", false)
	c.boolean("blast filtering", true)
	c.boolean("smoker open", false)
	c.boolean("smoker filtering", false)
	c.end()
}

func TestClientboundLayoutPlaceGhostRecipe(t *testing.T) {
	display := RecipeDisplay{
		Type:        RecipeDisplayCraftingShapeless,
		Ingredients: [][]int32{{1}},
		ResultItem:  1,
		ResultCount: 1,
	}
	c := newPacketLayout(t, "place_ghost_recipe", EncodePlaceGhostRecipe(3, display))
	c.varInt("packet id", 0x3D)
	c.varInt("window id", 3)
	c.raw("recipe display", appendRecipeDisplay(nil, display))
	c.end()
}

func TestClientboundLayoutGameEvent(t *testing.T) {
	c := newPacketLayout(t, "game_event", EncodeGameEvent(13, 0.5))
	c.varInt("packet id", 0x26)
	c.byteValue("event", 13)
	c.float32("value", 0.5)
	c.end()
}

func TestClientboundLayoutSetCooldown(t *testing.T) {
	c := newPacketLayout(t, "cooldown", EncodeSetCooldown("minecraft:shield", 100))
	c.varInt("packet id", 0x16)
	c.text("cooldown group", "minecraft:shield")
	c.varInt("duration", 100)
	c.end()
}

func TestClientboundLayoutSetEntityLink(t *testing.T) {
	c := newPacketLayout(t, "set_entity_link", EncodeSetEntityLink(12, 300))
	c.varInt("packet id", 0x62)
	c.int32("source id", 12)
	c.int32("dest id", 300)
	c.end()
}

func TestClientboundLayoutSetExperience(t *testing.T) {
	c := newPacketLayout(t, "set_experience", EncodeSetExperience(0.5, 7, 300))
	c.varInt("packet id", 0x65)
	c.float32("progress", 0.5)
	c.varInt("level", 7)
	c.varIntSized("total", 300, 2)
	c.end()
}

func TestClientboundLayoutUpdateTime(t *testing.T) {
	c := newPacketLayout(t, "set_time", EncodeUpdateTime(6000, 12000, true))
	c.varInt("packet id", 0x6F)
	c.int64("world age", 6000)
	c.int64("time of day", 12000)
	c.boolean("tick day time", true)
	c.end()

	c = newPacketLayout(t, "set_time", EncodeUpdateTime(-1, 0, false))
	c.varInt("packet id", 0x6F)
	c.int64("world age", -1)
	c.int64("time of day", 0)
	c.boolean("tick day time", false)
	c.end()
}

func TestClientboundLayoutUpdateAttributes(t *testing.T) {
	// 1.21 起修饰符 ID 是 Identifier（VarInt 长度 + UTF-8），不是 16 字节 UUID。
	const firstID = "minecraft:base_attack_damage"
	const secondID = "gmcs:test_boost"
	c := newPacketLayout(t, "update_attributes", EncodeUpdateAttributes(42, []AttributeSnapshot{
		{
			AttributeID: AttributeRegistryMaxHealth,
			Base:        30.5,
			Modifiers: []AttributeModifierSnapshot{
				{ID: firstID, Amount: 4, Operation: AttributeOperationAddValue},
				{ID: secondID, Amount: 0.5, Operation: AttributeOperationAddMultipliedBase},
			},
		},
		{AttributeID: AttributeRegistryMovementSpeed, Base: 0.1},
	}))
	c.varInt("packet id", PlayPacketIDUpdateAttributes)
	c.varInt("entity ID", 42)
	c.varInt("attribute count", 2)
	c.varInt("max_health registry ID", AttributeRegistryMaxHealth)
	c.float64("max_health base", 30.5)
	c.varInt("max_health modifier count", 2)
	c.text("first modifier ID", firstID)
	c.float64("first modifier amount", 4)
	c.varInt("first modifier operation", AttributeOperationAddValue)
	c.text("second modifier ID", secondID)
	c.float64("second modifier amount", 0.5)
	c.varInt("second modifier operation", AttributeOperationAddMultipliedBase)
	c.varInt("movement_speed registry ID", AttributeRegistryMovementSpeed)
	c.float64("movement_speed base", 0.1)
	c.varInt("movement_speed modifier count", 0)
	c.end()

	empty := newPacketLayout(t, "update_attributes", EncodeUpdateAttributes(7, nil))
	empty.varInt("packet id", PlayPacketIDUpdateAttributes)
	empty.varInt("entity ID", 7)
	empty.varInt("attribute count", 0)
	empty.end()
}

func TestClientboundLayoutKeepAlivePlay(t *testing.T) {
	packet := EncodeKeepAlivePlay(1234567890123)
	if len(packet) != 1+8 {
		t.Fatalf("keep_alive 长度 = %d, want 9（ID + 定长 int64）", len(packet))
	}
	c := newPacketLayout(t, "keep_alive", packet)
	c.varInt("packet id", 0x2B)
	c.int64("keep alive id", 1234567890123)
	c.end()
}

func TestClientboundLayoutSetDefaultSpawnPosition(t *testing.T) {
	c := newPacketLayout(t, "set_default_spawn_position",
		EncodeSetDefaultSpawnPosition("minecraft:overworld", 10, 64, -3, 90, -45))
	c.varInt("packet id", 0x5F)
	c.text("dimension", "minecraft:overworld")
	c.int64("position", PackPosition(10, 64, -3))
	c.float32("yaw", 90)
	c.float32("pitch", -45)
	c.end()
}

func TestClientboundLayoutMoveVehicle(t *testing.T) {
	// 1.21.11 ClientboundMoveVehiclePacket：Vec3 + yRot/xRot，无 onGround。
	c := newPacketLayout(t, "move_vehicle", EncodeMoveVehicle(1.5, 64, -3.25, 90, -45))
	c.varInt("packet id", 0x37)
	c.float64("x", 1.5)
	c.float64("y", 64)
	c.float64("z", -3.25)
	c.float32("yaw", 90)
	c.float32("pitch", -45)
	c.end()
}

func TestClientboundLayoutMerchantOffers(t *testing.T) {
	offers := [][]byte{{0x01, 0x02}}
	c := newPacketLayout(t, "merchant_offers", EncodeMerchantOffers(3, offers, 2, 100, true, false))
	c.varInt("packet id", 0x32)
	c.varInt("window id", 3)
	c.varInt("offer count", 1)
	c.raw("offer 0", offers[0])
	c.varInt("villager level", 2) // VarInt
	c.varInt("villager xp", 100)
	c.boolean("show progress", true)
	c.boolean("can restock", false)
	c.end()

	c = newPacketLayout(t, "merchant_offers", EncodeMerchantOffers(3, nil, 1, 0, false, true))
	c.varInt("packet id", 0x32)
	c.varInt("window id", 3)
	c.varInt("offer count", 0)
	c.varInt("villager level", 1)
	c.varInt("villager xp", 0)
	c.boolean("show progress", false)
	c.boolean("can restock", true)
	c.end()
}

func TestClientboundLayoutSetEquipment(t *testing.T) {
	entries := []EquipmentSlotEntry{
		{Slot: EquipmentMainHand, Data: []byte{0x01}},
		{Slot: EquipmentHead, Data: []byte{0x00}},
	}
	c := newPacketLayout(t, "set_equipment", EncodeSetEquipment(300, entries))
	c.varInt("packet id", 0x64)
	c.varIntSized("entity id", 300, 2)
	c.byteValue("slot 0 (more follows)", 0x80|EquipmentMainHand)
	c.raw("slot 0 data", entries[0].Data)
	c.byteValue("slot 1 (last)", EquipmentHead)
	c.raw("slot 1 data", entries[1].Data)
	c.end()
}

func TestClientboundLayoutSetPassengers(t *testing.T) {
	c := newPacketLayout(t, "set_passengers", EncodeSetPassengers(42, []int32{7, 300}))
	c.varInt("packet id", 0x69)
	c.varInt("vehicle id", 42)
	c.varInt("passenger count", 2)
	c.varInt("passenger 0", 7)
	c.varIntSized("passenger 1", 300, 2)
	c.end()
}

func TestClientboundLayoutStopSound(t *testing.T) {
	c := newPacketLayout(t, "stop_sound", EncodeStopSound(nil, ""))
	c.varInt("packet id", 0x75)
	c.byteValue("flags", 0x00) // 无 source、无 sound
	c.end()

	source := int32(SoundCategoryWeather)
	c = newPacketLayout(t, "stop_sound", EncodeStopSound(&source, ""))
	c.varInt("packet id", 0x75)
	c.byteValue("flags", 0x01)
	c.varInt("source", source)
	c.end()

	c = newPacketLayout(t, "stop_sound", EncodeStopSound(nil, "minecraft:weather.rain"))
	c.varInt("packet id", 0x75)
	c.byteValue("flags", 0x02)
	c.text("sound", "minecraft:weather.rain")
	c.end()

	c = newPacketLayout(t, "stop_sound", EncodeStopSound(&source, "minecraft:weather.rain"))
	c.varInt("packet id", 0x75)
	c.byteValue("flags", 0x03)
	c.varInt("source", source)
	c.text("sound", "minecraft:weather.rain")
	c.end()
}

func TestClientboundLayoutSystemChat(t *testing.T) {
	c := newPacketLayout(t, "system_chat", EncodeSystemChat("hello"))
	c.varInt("packet id", 0x77)
	c.nbtText("content", "hello")
	c.boolean("overlay", false)
	c.end()
}

func TestClientboundLayoutSystemChatComponent(t *testing.T) {
	c := newPacketLayout(t, "system_chat", EncodeSystemChatComponent(AppendNBTString(nil, "hello"), true))
	c.varInt("packet id", 0x77)
	c.nbtText("content", "hello")
	c.boolean("overlay", true)
	c.end()
}

func TestClientboundLayoutTransfer(t *testing.T) {
	c := newPacketLayout(t, "transfer", EncodeTransfer("play.example.com", 25565))
	c.varInt("packet id", PlayPacketIDTransfer)
	c.text("host", "play.example.com")
	c.varInt("port", 25565)
	c.end()
}

func TestClientboundLayoutPlayDisconnect(t *testing.T) {
	c := newPacketLayout(t, "disconnect", EncodePlayDisconnect("Kicked"))
	c.varInt("packet id", 0x20)
	c.nbtText("reason", "Kicked")
	c.end()
}

func TestClientboundLayoutPlayDisconnectTranslatable(t *testing.T) {
	key := "chat.disabled.chain_broken"
	c := newPacketLayout(t, "disconnect", EncodePlayDisconnectTranslatable(key))
	c.varInt("packet id", 0x20)
	c.byteValue("reason tag", nbtTagCompound)
	c.nbtText("translate field name", "translate")
	c.nbtStringPayload("translate key", key)
	c.byteValue("compound end", nbtTagEnd)
	c.end()
}

func TestClientboundLayoutMapItemData(t *testing.T) {
	patch := &MapPatch{Columns: 2, Rows: 1, X: 3, Z: 4, Colors: []byte{5, 6}}
	c := newPacketLayout(t, "map_item_data", EncodeMapItemData(300, 2, true, nil, patch))
	c.varInt("packet id", 0x31)
	c.varIntSized("map id", 300, 2)
	c.byteValue("scale", 2) // i8
	c.boolean("locked", true)
	c.boolean("icons present", false)
	c.byteValue("patch columns", 2)
	c.byteValue("patch rows", 1)
	c.byteValue("patch x", 3)
	c.byteValue("patch z", 4)
	c.varInt("patch colour count", 2)
	c.raw("patch colours", patch.Colors)
	c.end()

	// 没有地图色块时只有一个 0 字节（Optional 的 present 标志位）。
	c = newPacketLayout(t, "map_item_data", EncodeMapItemData(7, 0, false, nil, nil))
	c.varInt("packet id", 0x31)
	c.varInt("map id", 7)
	c.byteValue("scale", 0)
	c.boolean("locked", false)
	c.boolean("icons present", false)
	c.byteValue("patch absent", 0x00)
	c.end()

	// 图标数组存在（含一个带显示名的图标），颜色补丁不存在。
	icons := []MapIcon{
		{Type: 3, X: -1, Z: 2, Direction: 4},
		{Type: 5, DisplayName: AppendNBTString(nil, "Home")},
	}
	c = newPacketLayout(t, "map_item_data", EncodeMapItemData(7, 1, false, icons, nil))
	c.varInt("packet id", 0x31)
	c.varInt("map id", 7)
	c.byteValue("scale", 1)
	c.boolean("locked", false)
	c.boolean("icons present", true)
	c.varInt("icon count", 2)
	c.varInt("icon 0 type", 3)
	c.byteValue("icon 0 x", 0xFF) // int8 -1
	c.byteValue("icon 0 z", 2)
	c.byteValue("icon 0 direction", 4)
	c.boolean("icon 0 display name", false)
	c.varInt("icon 1 type", 5)
	c.byteValue("icon 1 x", 0)
	c.byteValue("icon 1 z", 0)
	c.byteValue("icon 1 direction", 0)
	c.boolean("icon 1 display name", true)
	c.nbtText("icon 1 display name value", "Home")
	c.byteValue("patch absent", 0x00)
	c.end()
}

func TestClientboundLayoutLoginPlay(t *testing.T) {
	spawn := SpawnInfo{
		DimensionTypeID:  0,
		DimensionName:    "minecraft:overworld",
		HashedSeed:       -1,
		GameMode:         1,
		PreviousGameMode: 0xFF,
		HasDeathLocation: true,
		DeathDimension:   "minecraft:overworld",
		DeathPosition:    [3]int{10, 64, -3},
		SeaLevel:         63,
	}
	packet := EncodeLoginPlay(LoginPlayData{
		EntityID:            300,
		Hardcore:            true,
		DimensionNames:      []string{"minecraft:overworld", "minecraft:the_nether"},
		MaxPlayers:          20,
		ViewDistance:        10,
		SimulationDistance:  8,
		EnableRespawnScreen: true,
		Spawn:               spawn,
		EnforcesSecureChat:  true,
	})
	c := newPacketLayout(t, "login", packet)
	c.varInt("packet id", 0x30)
	c.int32("entity id", 300) // 定长 int32
	c.boolean("hardcore", true)
	c.varInt("dimension count", 2)
	c.text("dimension 0", "minecraft:overworld")
	c.text("dimension 1", "minecraft:the_nether")
	c.varInt("max players", 20)
	c.varInt("view distance", 10)
	c.varInt("simulation distance", 8)
	c.boolean("reduced debug info", false)
	c.boolean("enable respawn screen", true)
	c.boolean("limited crafting", false)
	c.varInt("dimension type id", 0)
	c.text("dimension name", "minecraft:overworld")
	c.int64("hashed seed", -1)
	c.byteValue("game mode", 1)
	c.byteValue("previous game mode", 0xFF)
	c.boolean("debug", false)
	c.boolean("flat", false)
	c.boolean("has death location", true)
	c.text("death dimension", "minecraft:overworld")
	c.int64("death position", PackPosition(10, 64, -3))
	c.varInt("portal cooldown", 0)
	c.varInt("sea level", 63)
	c.boolean("enforces secure chat", true)
	c.end()
}

func TestClientboundLayoutLoginDisconnect(t *testing.T) {
	c := newPacketLayout(t, "login_disconnect", EncodeLoginDisconnect("banned"))
	c.varInt("packet id", 0x00)
	c.nbtText("reason", "banned")
	c.end()
}

func TestClientboundLayoutLoginSuccessWithProperties(t *testing.T) {
	uuid := [16]byte{1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 14, 15, 16}
	properties := []GameProfileProperty{
		{Name: "textures", Value: "v", Signed: true, Signature: "sig"},
		{Name: "unsigned", Value: "u"},
	}
	c := newPacketLayout(t, "login_success", EncodeLoginSuccessWithProperties(uuid, "Steve", properties))
	c.varInt("packet id", 0x02)
	c.uuid("uuid", uuid)
	c.text("username", "Steve")
	c.varInt("property count", 2)
	c.text("property 0 name", "textures")
	c.text("property 0 value", "v")
	c.boolean("property 0 signed", true)
	c.text("property 0 signature", "sig")
	c.text("property 1 name", "unsigned")
	c.text("property 1 value", "u")
	c.boolean("property 1 signed", false)
	c.end()
}

func TestClientboundLayoutSetCompression(t *testing.T) {
	c := newPacketLayout(t, "set_compression", EncodeSetCompression(256))
	c.varInt("packet id", 0x03)
	c.varIntSized("threshold", 256, 2) // 多字节 VarInt
	c.end()
}

// TestClientboundLayoutCookieRequest 覆盖 Play 阶段的 Cookie Request（0x15）：
// 单个 Identifier 字符串。
func TestClientboundLayoutCookieRequest(t *testing.T) {
	c := newPacketLayout(t, "cookie_request", EncodeCookieRequest("gmcs:test"))
	c.varInt("packet id", PlayPacketIDCookieRequest)
	c.text("key", "gmcs:test")
	c.end()
}

// TestClientboundLayoutConfigurationCookieRequest 覆盖配置阶段的 Cookie Request
// （0x00）：字段与 Play 阶段相同，仅包 ID 不同。
func TestClientboundLayoutConfigurationCookieRequest(t *testing.T) {
	c := newPacketLayout(t, "cookie_request/configuration", EncodeConfigurationCookieRequest("gmcs:test"))
	c.varInt("packet id", ConfigPacketIDCookieRequest)
	c.text("key", "gmcs:test")
	c.end()
}

// TestClientboundLayoutServerLinks 覆盖 Play 阶段的 Server Links（0x87）：
// 条目数为 VarInt；每个条目是 Either（bool + 已知类型 VarInt / 自定义文本
// 组件 NBT）加 URL 字符串。
func TestClientboundLayoutServerLinks(t *testing.T) {
	links := []ServerLink{
		{KnownType: ServerLinkBugReport, URL: "https://example.com/bugs"},
		{KnownType: ServerLinkCustomType, Label: "Community", URL: "https://example.com/community"},
	}
	c := newPacketLayout(t, "server_links", EncodeServerLinks(links))
	c.varInt("packet id", PlayPacketIDServerLinks)
	c.varInt("link count", 2)
	c.boolean("known type flag", true)
	c.varInt("known type", ServerLinkBugReport)
	c.text("url", "https://example.com/bugs")
	c.boolean("known type flag", false)
	c.nbtText("label", "Community")
	c.text("url", "https://example.com/community")
	c.end()
}

// TestClientboundLayoutConfigurationServerLinks 覆盖配置阶段的 Server Links
// （0x10）：字段与 Play 阶段相同，仅包 ID 不同。
func TestClientboundLayoutConfigurationServerLinks(t *testing.T) {
	links := []ServerLink{{KnownType: ServerLinkStatus, URL: "https://status.example.com"}}
	c := newPacketLayout(t, "server_links/configuration", EncodeConfigurationServerLinks(links))
	c.varInt("packet id", ConfigPacketIDServerLinks)
	c.varInt("link count", 1)
	c.boolean("known type flag", true)
	c.varInt("known type", ServerLinkStatus)
	c.text("url", "https://status.example.com")
	c.end()
}
