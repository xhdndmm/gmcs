//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

// 本文件为 clientbound_state.go 的客户端状态包补字节级布局测试：逐字段断言
// 包 ID、字段类型（定长 double / VarInt / VarLong / int32）与包尾无剩余字节。

import "testing"

// f39S2CDecodeVarLong 按 7 位分组解码一个 VarLong，返回值与占用字节数。
func f39S2CDecodeVarLong(t *testing.T, data []byte) (int64, int) {
	t.Helper()
	var value uint64
	for index := 0; index < 10; index++ {
		if index >= len(data) {
			t.Fatalf("VarLong 截断：已读 %d 字节，剩余 %d", index, len(data))
		}
		current := data[index]
		value |= uint64(current&0x7f) << (7 * index)
		if current&0x80 == 0 {
			return int64(value), index + 1
		}
	}
	t.Fatalf("VarLong 超过 10 字节")
	return 0, 0
}

// f39S2CVarLong 断言一个 VarLong 字段，返回其编码宽度。
func (c *packetLayoutCursor) f39S2CVarLong(field string, want int64) int {
	c.t.Helper()
	value, size := f39S2CDecodeVarLong(c.t, c.data[c.offset:])
	c.offset += size
	if value != want {
		c.failf("%s = %d, want %d", field, value, want)
	}
	return size
}

// TestF39S2COpenBook 覆盖 Open Book（0x38）：InteractionHand 枚举为 VarInt，
// 只允许主手 0 与副手 1。
func TestF39S2COpenBook(t *testing.T) {
	for _, hand := range []int32{0, 1} {
		c := newPacketLayout(t, "open_book", EncodeOpenBook(hand))
		c.varInt("packet id", PlayPacketIDOpenBook)
		c.varIntSized("hand", hand, 1)
		c.end()
	}
}

// TestF39S2CPing 覆盖 Ping（0x3B）：单个定长 int32，不能写成 VarInt；
// 与 Pong Response（0x3C）的 int64 负载是不同包。
func TestF39S2CPing(t *testing.T) {
	for _, id := range []int32{0, -123456789, 0x7FFFFFFF} {
		packet := EncodePing(id)
		c := newPacketLayout(t, "ping", packet)
		c.varInt("packet id", PlayPacketIDPing)
		c.int32("id", id)
		c.end()
		if len(packet) != 5 {
			t.Fatalf("Ping(%d) 长度 = %d, want 5（1 字节包 ID + 4 字节 int32）", id, len(packet))
		}
	}
}

// TestF39S2CSetBorderCenter 覆盖 Set Border Center（0x56）：两个定长 double。
func TestF39S2CSetBorderCenter(t *testing.T) {
	c := newPacketLayout(t, "set_border_center", EncodeSetBorderCenter(1234.5, -0.25))
	c.varInt("packet id", PlayPacketIDSetBorderCenter)
	c.float64("center x", 1234.5)
	c.float64("center z", -0.25)
	c.end()
}

// TestF39S2CSetBorderLerpSize 覆盖 Set Border Lerp Size（0x57）：
// double + double + VarLong；负值 VarLong 固定 10 字节（补码语义）。
func TestF39S2CSetBorderLerpSize(t *testing.T) {
	c := newPacketLayout(t, "set_border_lerp_size", EncodeSetBorderLerpSize(100, 200, 300))
	c.varInt("packet id", PlayPacketIDSetBorderLerpSize)
	c.float64("old size", 100)
	c.float64("new size", 200)
	if width := c.f39S2CVarLong("lerp time", 300); width != 2 {
		t.Fatalf("lerp time VarLong 宽度 = %d, want 2", width)
	}
	c.end()

	c = newPacketLayout(t, "set_border_lerp_size", EncodeSetBorderLerpSize(1.5, 2.5, -1))
	c.varInt("packet id", PlayPacketIDSetBorderLerpSize)
	c.float64("old size", 1.5)
	c.float64("new size", 2.5)
	if width := c.f39S2CVarLong("lerp time", -1); width != 10 {
		t.Fatalf("负值 lerp time 宽度 = %d, want 10", width)
	}
	c.end()
}

// TestF39S2CSetBorderSize 覆盖 Set Border Size（0x58）：单个定长 double。
func TestF39S2CSetBorderSize(t *testing.T) {
	c := newPacketLayout(t, "set_border_size", EncodeSetBorderSize(29999984))
	c.varInt("packet id", PlayPacketIDSetBorderSize)
	c.float64("size", 29999984)
	c.end()
}

// TestF39S2CSetBorderWarningDelay 覆盖 Set Border Warning Delay（0x59）：
// VarInt，取值 128 时必须占 2 字节。
func TestF39S2CSetBorderWarningDelay(t *testing.T) {
	c := newPacketLayout(t, "set_border_warning_delay", EncodeSetBorderWarningDelay(128))
	c.varInt("packet id", PlayPacketIDSetBorderWarningDelay)
	c.varIntSized("delay", 128, 2)
	c.end()
}

// TestF39S2CSetBorderWarningDistance 覆盖 Set Border Warning Distance（0x5A）：
// VarInt，取值 300 时必须占 2 字节。
func TestF39S2CSetBorderWarningDistance(t *testing.T) {
	c := newPacketLayout(t, "set_border_warning_distance", EncodeSetBorderWarningDistance(300))
	c.varInt("packet id", PlayPacketIDSetBorderWarningDistance)
	c.varIntSized("distance", 300, 2)
	c.end()
}

// TestF39S2CSetCamera 覆盖 Set Camera（0x5B）：视角跟随实体 ID 为 VarInt。
func TestF39S2CSetCamera(t *testing.T) {
	c := newPacketLayout(t, "set_camera", EncodeSetCamera(300))
	c.varInt("packet id", PlayPacketIDSetCamera)
	c.varIntSized("entity id", 300, 2)
	c.end()
}

// TestF39S2CSetChunkCacheRadius 覆盖 Set Chunk Cache Radius（0x5D）：
// 客户端区块缓存半径（区块数）为 VarInt。
func TestF39S2CSetChunkCacheRadius(t *testing.T) {
	c := newPacketLayout(t, "set_chunk_cache_radius", EncodeSetChunkCacheRadius(10))
	c.varInt("packet id", PlayPacketIDSetChunkCacheRadius)
	c.varIntSized("radius", 10, 1)
	c.end()
}

// TestF39S2CSetSimulationDistance 覆盖 Set Simulation Distance（0x6D）：
// 客户端模拟距离（区块数）为 VarInt。
func TestF39S2CSetSimulationDistance(t *testing.T) {
	c := newPacketLayout(t, "set_simulation_distance", EncodeSetSimulationDistance(8))
	c.varInt("packet id", PlayPacketIDSetSimulationDistance)
	c.varIntSized("distance", 8, 1)
	c.end()
}
