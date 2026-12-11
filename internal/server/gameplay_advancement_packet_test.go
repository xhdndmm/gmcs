//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
)

// 进度授予/撤销时下发 Update Advancements（0x80）的测试：grant 携带
// parent/display/requirements 与条件完成状态，revoke 只携带 removed ID，
// 只授予部分条件时 progress 中该条件为已完成、其余为未完成。

const advancementPacketRootJSON = `{
  "criteria": {"root_done": {"trigger": "minecraft:tick"}}
}`

const advancementPacketChildJSON = `{
  "parent": "test:root",
  "display": {
    "title": {"text": "子进度"},
    "description": {"text": "子描述"},
    "icon": {"item": "minecraft:stone"},
    "frame": "goal"
  },
  "criteria": {"child_done": {"trigger": "minecraft:tick"}}
}`

const advancementPacketPairJSON = `{
  "criteria": {
    "zombie": {"trigger": "minecraft:tick"},
    "skeleton": {"trigger": "minecraft:tick"}
  },
  "requirements": [["zombie"], ["skeleton"]]
}`

// newAdvancementPacketTest 构造带进度数据包与写缓冲的最小服务器。
func newAdvancementPacketTest(t *testing.T) (*Server, *bytes.Buffer) {
	t.Helper()
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"pack/data/test/advancement/root.json":  advancementPacketRootJSON,
		"pack/data/test/advancement/child.json": advancementPacketChildJSON,
		"pack/data/test/advancement/pair.json":  advancementPacketPairJSON,
	})
	return server, &bytes.Buffer{}
}

// readUpdateAdvancementsPackets 按帧读取 buffer 中的全部数据包，返回
// Update Advancements 的负载（去掉包 ID）。
func readUpdateAdvancementsPackets(t *testing.T, buffer *bytes.Buffer) [][]byte {
	t.Helper()
	var packets [][]byte
	for buffer.Len() > 0 {
		packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
		if err != nil {
			t.Fatalf("读取进度数据包失败: %v", err)
		}
		packetID, size, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析进度数据包 ID 失败: %v", err)
		}
		if packetID == protocol.PlayPacketIDUpdateAdvancements {
			packets = append(packets, packet[size:])
		}
	}
	return packets
}

// advancementPacketReader 按编码顺序读取 Update Advancements 负载。
type advancementPacketReader struct {
	t      *testing.T
	data   []byte
	offset int
}

func newAdvancementPacketReader(t *testing.T, packet []byte) *advancementPacketReader {
	t.Helper()
	if len(packet) == 0 {
		t.Fatal("进度数据包负载为空")
	}
	return &advancementPacketReader{t: t, data: packet}
}

func (r *advancementPacketReader) varInt(field string) int32 {
	r.t.Helper()
	value, size, err := protocol.DecodeVarInt(r.data[r.offset:])
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset += size
	return value
}

func (r *advancementPacketReader) boolean(field string) bool {
	r.t.Helper()
	value, next, err := protocol.DecodeBool(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset = next
	return value
}

func (r *advancementPacketReader) text(field string) string {
	r.t.Helper()
	length, size, err := protocol.DecodeVarInt(r.data[r.offset:])
	if err != nil {
		r.t.Fatalf("%s 长度: %v", field, err)
	}
	r.offset += size
	end := r.offset + int(length)
	if length < 0 || end > len(r.data) {
		r.t.Fatalf("%s 长度 %d 越界（剩余 %d）", field, length, len(r.data)-r.offset)
	}
	value := string(r.data[r.offset:end])
	r.offset = end
	return value
}

func (r *advancementPacketReader) int64(field string) int64 {
	r.t.Helper()
	value, next, err := protocol.DecodeInt64(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset = next
	return value
}

func (r *advancementPacketReader) float32(field string) float32 {
	r.t.Helper()
	value, next, err := protocol.DecodeFloat32(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset = next
	return value
}

func (r *advancementPacketReader) nbt(field string) []byte {
	r.t.Helper()
	end, err := protocol.SkipNBT(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s NBT: %v", field, err)
	}
	value := r.data[r.offset:end]
	r.offset = end
	return value
}

func (r *advancementPacketReader) end() {
	r.t.Helper()
	if r.offset != len(r.data) {
		r.t.Fatalf("包尾多出 %d 字节: % x", len(r.data)-r.offset, r.data[r.offset:])
	}
}

// TestAdvancementGrantSendsUpdateAdvancementsPacket 验证 grant 下发带
// display/parent/requirements 与完成状态的 Update Advancements。
func TestAdvancementGrantSendsUpdateAdvancementsPacket(t *testing.T) {
	server, buffer := newAdvancementPacketTest(t)
	player := &session{server: server, writer: buffer, name: "AdvancementTester"}
	if !server.grantAdvancement(player, "test:child") {
		t.Fatal("grant 应使进度新完成")
	}
	packets := readUpdateAdvancementsPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("grant 下发 %d 个进度包, want 1", len(packets))
	}
	r := newAdvancementPacketReader(t, packets[0])
	if r.boolean("reset") {
		t.Fatal("grant 不应 reset 客户端进度")
	}
	if got := r.varInt("added count"); got != 1 {
		t.Fatalf("added count = %d, want 1", got)
	}
	if got := r.text("advancement id"); got != "test:child" {
		t.Fatalf("advancement id = %q, want test:child", got)
	}
	if !r.boolean("has parent") {
		t.Fatal("子进度应携带 parent")
	}
	if got := r.text("parent"); got != "test:root" {
		t.Fatalf("parent = %q, want test:root", got)
	}
	if !r.boolean("has display") {
		t.Fatal("进度应携带 display")
	}
	if title := r.nbt("title"); !bytes.Contains(title, []byte("子进度")) {
		t.Fatalf("title 组件 = % x, 未包含标题文本", title)
	}
	if description := r.nbt("description"); !bytes.Contains(description, []byte("子描述")) {
		t.Fatalf("description 组件 = % x, 未包含描述文本", description)
	}
	if got := r.varInt("icon count"); got != 1 {
		t.Fatalf("icon count = %d, want 1", got)
	}
	stone, err := registry.ItemID("minecraft:stone")
	if err != nil {
		t.Fatalf("查询物品 ID 失败: %v", err)
	}
	if got := r.varInt("icon item id"); got != stone {
		t.Fatalf("icon item id = %d, want %d", got, stone)
	}
	if got := r.varInt("icon added components"); got != 0 {
		t.Fatalf("icon added components = %d, want 0", got)
	}
	if got := r.varInt("icon removed components"); got != 0 {
		t.Fatalf("icon removed components = %d, want 0", got)
	}
	if got := r.varInt("frame"); got != protocol.AdvancementFrameGoal {
		t.Fatalf("frame = %d, want goal(%d)", got, protocol.AdvancementFrameGoal)
	}
	if got := r.varInt("display flags"); got != 2 {
		t.Fatalf("display flags = %d, want 2（show_toast）", got)
	}
	r.float32("x")
	r.float32("y")
	if got := r.varInt("requirements count"); got != 1 {
		t.Fatalf("requirements count = %d, want 1", got)
	}
	if got := r.varInt("group 0 count"); got != 1 {
		t.Fatalf("group 0 count = %d, want 1", got)
	}
	if got := r.text("group 0 criterion"); got != "child_done" {
		t.Fatalf("group 0 criterion = %q, want child_done", got)
	}
	if r.boolean("sends telemetry event") {
		t.Fatal("sends_telemetry_event 应为 false")
	}
	if got := r.varInt("removed count"); got != 0 {
		t.Fatalf("removed count = %d, want 0", got)
	}
	if got := r.varInt("progress count"); got != 1 {
		t.Fatalf("progress count = %d, want 1", got)
	}
	if got := r.text("progress advancement id"); got != "test:child" {
		t.Fatalf("progress advancement id = %q, want test:child", got)
	}
	if got := r.varInt("criteria count"); got != 1 {
		t.Fatalf("criteria count = %d, want 1", got)
	}
	if got := r.text("criterion 0 name"); got != "child_done" {
		t.Fatalf("criterion 0 name = %q, want child_done", got)
	}
	if !r.boolean("criterion 0 obtained") {
		t.Fatal("criterion 0 应为已完成")
	}
	if got := r.int64("criterion 0 obtained at"); got <= 0 {
		t.Fatalf("criterion 0 完成时间 = %d, want 正数 epoch 毫秒", got)
	}
	if !r.boolean("show advancements") {
		t.Fatal("showAdvancements 应为 true")
	}
	r.end()
}

// TestAdvancementRevokeSendsUpdateAdvancementsPacket 验证 revoke 通过
// removed 集合撤销客户端进度，不重复下发进度定义。
func TestAdvancementRevokeSendsUpdateAdvancementsPacket(t *testing.T) {
	server, buffer := newAdvancementPacketTest(t)
	player := &session{server: server, writer: buffer, name: "AdvancementTester"}
	server.revokeAdvancement(player, "test:child")
	packets := readUpdateAdvancementsPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("revoke 下发 %d 个进度包, want 1", len(packets))
	}
	r := newAdvancementPacketReader(t, packets[0])
	if r.boolean("reset") {
		t.Fatal("revoke 不应 reset 客户端进度")
	}
	if got := r.varInt("added count"); got != 0 {
		t.Fatalf("added count = %d, want 0", got)
	}
	if got := r.varInt("removed count"); got != 1 {
		t.Fatalf("removed count = %d, want 1", got)
	}
	if got := r.text("removed id"); got != "test:child" {
		t.Fatalf("removed id = %q, want test:child", got)
	}
	if got := r.varInt("progress count"); got != 0 {
		t.Fatalf("progress count = %d, want 0", got)
	}
	if !r.boolean("show advancements") {
		t.Fatal("showAdvancements 应为 true")
	}
	r.end()
}

// TestAdvancementCriterionGrantSendsProgressUpdate 验证只授予部分条件时
// 下发的 progress 包含该进度全部条件：已授予条件为已完成、其余未完成。
func TestAdvancementCriterionGrantSendsProgressUpdate(t *testing.T) {
	server, buffer := newAdvancementPacketTest(t)
	player := &session{server: server, writer: buffer, name: "AdvancementTester"}
	if server.grantAdvancementCriterion(player, "test:pair", "zombie") {
		t.Fatal("单个条件不应完成双条件进度")
	}
	packets := readUpdateAdvancementsPackets(t, buffer)
	if len(packets) != 1 {
		t.Fatalf("条件授予下发 %d 个进度包, want 1", len(packets))
	}
	r := newAdvancementPacketReader(t, packets[0])
	if r.boolean("reset") {
		t.Fatal("条件授予不应 reset 客户端进度")
	}
	if got := r.varInt("added count"); got != 1 {
		t.Fatalf("added count = %d, want 1", got)
	}
	if got := r.text("advancement id"); got != "test:pair" {
		t.Fatalf("advancement id = %q, want test:pair", got)
	}
	if r.boolean("has parent") {
		t.Fatal("根进度不应携带 parent")
	}
	if r.boolean("has display") {
		t.Fatal("无 display 的进度不应携带 display")
	}
	if got := r.varInt("requirements count"); got != 2 {
		t.Fatalf("requirements count = %d, want 2", got)
	}
	for index, want := range []string{"zombie", "skeleton"} {
		if got := r.varInt("group count"); got != 1 {
			t.Fatalf("group %d count = %d, want 1", index, got)
		}
		if got := r.text("group criterion"); got != want {
			t.Fatalf("group %d criterion = %q, want %q", index, got, want)
		}
	}
	if r.boolean("sends telemetry event") {
		t.Fatal("sends_telemetry_event 应为 false")
	}
	if got := r.varInt("removed count"); got != 0 {
		t.Fatalf("removed count = %d, want 0", got)
	}
	if got := r.varInt("progress count"); got != 1 {
		t.Fatalf("progress count = %d, want 1", got)
	}
	if got := r.text("progress advancement id"); got != "test:pair" {
		t.Fatalf("progress advancement id = %q, want test:pair", got)
	}
	if got := r.varInt("criteria count"); got != 2 {
		t.Fatalf("criteria count = %d, want 2", got)
	}
	if got := r.text("criterion 0 name"); got != "skeleton" {
		t.Fatalf("criterion 0 name = %q, want skeleton", got)
	}
	if r.boolean("criterion 0 obtained") {
		t.Fatal("criterion 0 应为未完成")
	}
	if got := r.text("criterion 1 name"); got != "zombie" {
		t.Fatalf("criterion 1 name = %q, want zombie", got)
	}
	if !r.boolean("criterion 1 obtained") {
		t.Fatal("criterion 1 应为已完成")
	}
	if got := r.int64("criterion 1 obtained at"); got <= 0 {
		t.Fatalf("criterion 1 完成时间 = %d, want 正数 epoch 毫秒", got)
	}
	if !r.boolean("show advancements") {
		t.Fatal("showAdvancements 应为 true")
	}
	r.end()
}
