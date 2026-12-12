//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// F34 进度残差测试：changed_dimension、rewards.function、Update Advancements
// 增量/完整快照（toast/根节点布局）与 announce_to_chat 公告。
//
// 原版依据：1.21.11 ChangedDimensionTrigger 的 from/to 条件、
// AdvancementRewards.grant 的 function 奖励、ClientboundUpdateAdvancementsPacket
// 的 holder/display/requirements/progress 布局，以及 PlayerAdvancements
// 在进度完成时广播 chat.type.advancement.<frame>。

const f34AdvChangedDimensionMatchJSON = `{
  "criteria": {
    "enter_nether": {
      "trigger": "minecraft:changed_dimension",
      "conditions": {"from": "minecraft:overworld", "to": "minecraft:the_nether"}
    }
  }
}`

const f34AdvChangedDimensionWrongJSON = `{
  "criteria": {
    "enter_end": {
      "trigger": "minecraft:changed_dimension",
      "conditions": {"to": "minecraft:the_end"}
    }
  }
}`

const f34AdvChangedDimensionAnyJSON = `{
  "criteria": {
    "changed": {"trigger": "minecraft:changed_dimension"}
  }
}`

const f34AdvRewardFunctionJSON = `{
  "criteria": {"done": {"trigger": "minecraft:tick"}},
  "rewards": {"function": "test:f34_adv_function"}
}`

const f34AdvMissingRewardFunctionJSON = `{
  "criteria": {"done": {"trigger": "minecraft:tick"}},
  "rewards": {"function": "test:f34_adv_missing_function"}
}`

const f34AdvDisplayPacketJSON = `{
  "display": {
    "title": {"text": "F34 进度"},
    "description": {"text": "F34 描述"},
    "icon": {"item": "minecraft:stone", "count": 3},
    "frame": "goal",
    "background": "minecraft:textures/block/stone.png",
    "show_toast": true,
    "announce_to_chat": false,
    "x": 1.5,
    "y": -2.25
  },
  "criteria": {
    "a": {"trigger": "minecraft:tick"},
    "b": {"trigger": "minecraft:tick"}
  },
  "requirements": [["a"], ["b"]]
}`

const f34AdvSnapshotRootJSON = `{
  "display": {
    "title": {"text": "根节点"},
    "description": {"text": "根描述"},
    "icon": {"item": "minecraft:apple"},
    "background": "minecraft:textures/block/stone.png",
    "x": 1.5,
    "y": -2.5
  },
  "criteria": {"root": {"trigger": "minecraft:tick"}}
}`

const f34AdvSnapshotChildJSON = `{
  "parent": "test:f34_root",
  "display": {
    "title": {"text": "子节点"},
    "description": {"text": "子描述"},
    "icon": {"item": "minecraft:stick"},
    "frame": "challenge",
    "x": 3,
    "y": 4
  },
  "criteria": {"child": {"trigger": "minecraft:tick"}}
}`

const f34AdvAnnounceJSON = `{
  "display": {
    "title": {"text": "公告标题"},
    "description": {"text": "公告描述"},
    "icon": {"item": "minecraft:apple"},
    "frame": "goal",
    "announce_to_chat": true
  },
  "criteria": {"done": {"trigger": "minecraft:tick"}}
}`

const f34AdvSilentJSON = `{
  "display": {
    "title": {"text": "静默标题"},
    "description": {"text": "静默描述"},
    "icon": {"item": "minecraft:apple"},
    "announce_to_chat": false
  },
  "criteria": {"done": {"trigger": "minecraft:tick"}}
}`

// f34AdvNewPlayer 构造带写缓冲、已加入状态并注册到玩家列表的会话，便于
// 收集进度包与广播公告。
func f34AdvNewPlayer(server *Server, name string, id byte) (*session, *bytes.Buffer) {
	buffer := &bytes.Buffer{}
	player := &session{server: server, writer: buffer, name: name}
	player.uuid = [16]byte{id}
	player.joined.Store(true)
	if server.players == nil {
		server.players = make(map[[16]byte]*session)
	}
	server.players[player.uuid] = player
	return player, buffer
}

// f34AdvReadPackets 按帧读取 buffer 中的全部数据包。
func f34AdvReadPackets(t *testing.T, buffer *bytes.Buffer) [][]byte {
	t.Helper()
	var packets [][]byte
	for buffer.Len() > 0 {
		packet, err := protocol.ReadPacketWithCompression(buffer, compressionThreshold)
		if err != nil {
			t.Fatalf("读取进度数据包失败: %v", err)
		}
		packets = append(packets, packet)
	}
	return packets
}

// f34AdvPacketsByID 返回指定包 ID 的完整数据包（含包 ID）。
func f34AdvPacketsByID(t *testing.T, packets [][]byte, id int32) [][]byte {
	t.Helper()
	var matched [][]byte
	for _, packet := range packets {
		packetID, _, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析数据包 ID 失败: %v", err)
		}
		if packetID == id {
			matched = append(matched, packet)
		}
	}
	return matched
}

// f34AdvPacketBody 去掉包 ID，返回负载。
func f34AdvPacketBody(t *testing.T, packet []byte) []byte {
	t.Helper()
	_, size, err := protocol.DecodeVarInt(packet)
	if err != nil {
		t.Fatalf("解析数据包 ID 失败: %v", err)
	}
	return packet[size:]
}

// f34AdvReader 按 Update Advancements 顺序读取负载。
type f34AdvReader struct {
	t      *testing.T
	data   []byte
	offset int
}

func f34AdvNewReader(t *testing.T, packet []byte) *f34AdvReader {
	t.Helper()
	return &f34AdvReader{t: t, data: f34AdvPacketBody(t, packet)}
}

func (r *f34AdvReader) varInt(field string) int32 {
	r.t.Helper()
	value, size, err := protocol.DecodeVarInt(r.data[r.offset:])
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset += size
	return value
}

func (r *f34AdvReader) boolean(field string) bool {
	r.t.Helper()
	value, next, err := protocol.DecodeBool(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset = next
	return value
}

func (r *f34AdvReader) text(field string) string {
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

func (r *f34AdvReader) int64(field string) int64 {
	r.t.Helper()
	value, next, err := protocol.DecodeInt64(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset = next
	return value
}

func (r *f34AdvReader) float32(field string) float32 {
	r.t.Helper()
	value, next, err := protocol.DecodeFloat32(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s: %v", field, err)
	}
	r.offset = next
	return value
}

func (r *f34AdvReader) nbt(field string) []byte {
	r.t.Helper()
	end, err := protocol.SkipNBT(r.data, r.offset)
	if err != nil {
		r.t.Fatalf("%s NBT: %v", field, err)
	}
	value := r.data[r.offset:end]
	r.offset = end
	return value
}

func (r *f34AdvReader) end() {
	r.t.Helper()
	if r.offset != len(r.data) {
		r.t.Fatalf("包尾多出 %d 字节: % x", len(r.data)-r.offset, r.data[r.offset:])
	}
}

// f34AdvCountItem 统计玩家物品栏中的物品数量。
func f34AdvCountItem(t *testing.T, player *session, name string) int32 {
	t.Helper()
	id, err := registry.ItemID(name)
	if err != nil {
		t.Fatalf("未知物品 %s: %v", name, err)
	}
	var count int32
	for _, stack := range player.inventory.Slots() {
		if stack.ItemID == id {
			count += stack.Count
		}
	}
	return count
}

// TestF34AdvChangedDimensionTrigger 验证 changed_dimension 在维度变化后的
// 首次位置更新按 from/to 匹配，且新会话首次进入维度不会被误判为变化。
func TestF34AdvChangedDimensionTrigger(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"pack/data/test/advancement/nether.json": f34AdvChangedDimensionMatchJSON,
		"pack/data/test/advancement/end.json":    f34AdvChangedDimensionWrongJSON,
		"pack/data/test/advancement/any.json":    f34AdvChangedDimensionAnyJSON,
	})
	player, _ := f34AdvNewPlayer(server, "Admin", 1)
	player.stateMu.Lock()
	player.advancementPosition = advancementPosition{dim: world.DimensionOverworld, dimKnown: true}
	player.advancementPositionValid = false
	player.stateMu.Unlock()

	advancementTriggerPosition(server, player, world.DimensionNether, 0.5, 64, 0.5)
	if !server.advancementCompleted(player, "test:nether") {
		t.Fatal("overworld→nether 应授予 changed_dimension 条件")
	}
	if server.advancementCompleted(player, "test:end") {
		t.Fatal("目标维度不匹配时不应授予")
	}
	if !server.advancementCompleted(player, "test:any") {
		t.Fatal("无 from/to 条件的 changed_dimension 应匹配任意维度变化")
	}

	// 新会话第一次位置更新（dimKnown=false）不是真实的维度变化。
	fresh, _ := f34AdvNewPlayer(server, "Fresh", 2)
	advancementTriggerPosition(server, fresh, world.DimensionNether, 0.5, 64, 0.5)
	if server.advancementCompleted(fresh, "test:any") {
		t.Fatal("新会话首次位置更新不应触发 changed_dimension")
	}
}

// TestF34AdvRewardFunctionRunsAndMissingIsSilent 验证 rewards.function 以
// 玩家身份执行，未知函数静默跳过（不向玩家输出错误）。
func TestF34AdvRewardFunctionRunsAndMissingIsSilent(t *testing.T) {
	server := newAdvancementTestServer(t)
	server.config.Ops = []string{"Admin"}
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"pack/data/test/advancement/function.json":            f34AdvRewardFunctionJSON,
		"pack/data/test/advancement/missing.json":             f34AdvMissingRewardFunctionJSON,
		"pack/data/test/function/f34_adv_function.mcfunction": "give @s minecraft:apple 2\n",
	})
	player, buffer := f34AdvNewPlayer(server, "Admin", 3)

	if !server.grantAdvancement(player, "test:function") {
		t.Fatal("grant 应使 test:function 新完成")
	}
	adv, ok := server.advancementByID("test:function")
	if !ok {
		t.Fatal("test:function 未加载")
	}
	server.awardAdvancementRewards(player, adv)
	if got := f34AdvCountItem(t, player, "minecraft:apple"); got != 2 {
		t.Fatalf("奖励函数给予苹果 = %d, want 2", got)
	}

	buffer.Reset()
	missing, ok := server.advancementByID("test:missing")
	if !ok {
		t.Fatal("test:missing 未加载")
	}
	if !server.grantAdvancement(player, "test:missing") {
		t.Fatal("grant 应使 test:missing 新完成")
	}
	server.awardAdvancementRewards(player, missing)
	for _, packet := range f34AdvReadPackets(t, buffer) {
		if id, _, err := protocol.DecodeVarInt(packet); err == nil && id == protocol.PlayPacketIDSystemChat {
			t.Fatalf("未知奖励函数不应向玩家输出错误: % x", packet)
		}
	}
}

// TestF34AdvGrantSendsIncrementalUpdate 验证 grant/revoke 下发增量进度包：
// display 的 toast 标志、frame、图标与布局坐标、requirements 分组以及条件
// 完成状态；revoke 只清空条件，不发送 removed 定义。
func TestF34AdvGrantSendsIncrementalUpdate(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"pack/data/test/advancement/display.json": f34AdvDisplayPacketJSON,
	})
	player, buffer := f34AdvNewPlayer(server, "Admin", 4)
	if !server.ensureAdvancementSnapshot(player) {
		t.Fatal("完整进度树快照未下发")
	}
	buffer.Reset()

	// requirements=[["a"],["b"]] 是 OR-of-AND：只完成 a 就满足进度。
	if !server.grantAdvancementCriterion(player, "test:display", "a") {
		t.Fatal("a 单独完成应满足 OR 分组")
	}
	packets := f34AdvPacketsByID(t, f34AdvReadPackets(t, buffer), advancementPacketIDUpdateAdvancements)
	if len(packets) != 1 {
		t.Fatalf("条件授予下发 %d 个进度包, want 1", len(packets))
	}
	r := f34AdvNewReader(t, packets[0])
	if r.boolean("reset") {
		t.Fatal("增量进度包不应 reset")
	}
	if got := r.varInt("added count"); got != 1 {
		t.Fatalf("added count = %d, want 1", got)
	}
	if got := r.text("advancement id"); got != "test:display" {
		t.Fatalf("advancement id = %q", got)
	}
	if r.boolean("has parent") {
		t.Fatal("根进度不应携带 parent")
	}
	if !r.boolean("has display") {
		t.Fatal("进度应携带 display")
	}
	if title := r.nbt("title"); !bytes.Contains(title, []byte("F34 进度")) {
		t.Fatalf("title 组件 = % x, 未包含标题文本", title)
	}
	if description := r.nbt("description"); !bytes.Contains(description, []byte("F34 描述")) {
		t.Fatalf("description 组件 = % x, 未包含描述文本", description)
	}
	if got := r.varInt("icon count"); got != 3 {
		t.Fatalf("icon count = %d, want 3", got)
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
	if got := r.varInt("frame"); got != advancementFramePacketGoal {
		t.Fatalf("frame = %d, want goal(%d)", got, advancementFramePacketGoal)
	}
	if got := r.varInt("display flags"); got != advancementDisplayFlagBackground|advancementDisplayFlagShowToast {
		t.Fatalf("display flags = %d, want background|show_toast", got)
	}
	if got := r.text("background"); got != "minecraft:textures/block/stone.png" {
		t.Fatalf("background = %q", got)
	}
	if got := r.float32("x"); got != 1.5 {
		t.Fatalf("display x = %v, want 1.5", got)
	}
	if got := r.float32("y"); got != -2.25 {
		t.Fatalf("display y = %v, want -2.25", got)
	}
	if got := r.varInt("requirements count"); got != 2 {
		t.Fatalf("requirements count = %d, want 2", got)
	}
	for index, want := range []string{"a", "b"} {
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
	if got := r.text("progress advancement id"); got != "test:display" {
		t.Fatalf("progress advancement id = %q", got)
	}
	if got := r.varInt("criteria count"); got != 2 {
		t.Fatalf("criteria count = %d, want 2", got)
	}
	if got := r.text("criterion 0 name"); got != "a" {
		t.Fatalf("criterion 0 name = %q, want a", got)
	}
	if !r.boolean("criterion 0 obtained") {
		t.Fatal("criterion a 应为已完成")
	}
	if got := r.int64("criterion 0 obtained at"); got <= 0 {
		t.Fatalf("criterion a 完成时间 = %d, want 正数", got)
	}
	if got := r.text("criterion 1 name"); got != "b" {
		t.Fatalf("criterion 1 name = %q, want b", got)
	}
	if r.boolean("criterion 1 obtained") {
		t.Fatal("criterion b 应为未完成")
	}
	if !r.boolean("show advancements") {
		t.Fatal("showAdvancements 应为 true")
	}
	r.end()

	// revoke 全部条件：进度定义保留，只把条件标为未完成。
	buffer.Reset()
	server.revokeAdvancement(player, "test:display")
	packets = f34AdvPacketsByID(t, f34AdvReadPackets(t, buffer), advancementPacketIDUpdateAdvancements)
	if len(packets) != 1 {
		t.Fatalf("revoke 下发 %d 个进度包, want 1", len(packets))
	}
	r = f34AdvNewReader(t, packets[0])
	if r.boolean("revoke reset") {
		t.Fatal("revoke 不应 reset")
	}
	if got := r.varInt("added count"); got != 1 {
		t.Fatalf("revoke added count = %d, want 1（保留定义）", got)
	}
	r.text("revoke advancement id")
	r.boolean("revoke has parent")
	r.boolean("revoke has display")
	r.nbt("revoke title")
	r.nbt("revoke description")
	r.varInt("revoke icon count")
	r.varInt("revoke icon item")
	r.varInt("revoke added components")
	r.varInt("revoke removed components")
	r.varInt("revoke frame")
	r.varInt("revoke flags")
	r.text("revoke background")
	r.float32("revoke x")
	r.float32("revoke y")
	if got := r.varInt("revoke requirements count"); got != 2 {
		t.Fatalf("revoke requirements count = %d, want 2", got)
	}
	for i := 0; i < 2; i++ {
		r.varInt("revoke group count")
		r.text("revoke group criterion")
	}
	r.boolean("revoke telemetry")
	if got := r.varInt("revoke removed count"); got != 0 {
		t.Fatalf("revoke removed count = %d, want 0（不删除定义）", got)
	}
	if got := r.varInt("revoke progress count"); got != 1 {
		t.Fatalf("revoke progress count = %d, want 1", got)
	}
	r.text("revoke progress id")
	if got := r.varInt("revoke criteria count"); got != 2 {
		t.Fatalf("revoke criteria count = %d, want 2", got)
	}
	for i := 0; i < 2; i++ {
		r.text("revoke criterion name")
		if r.boolean("revoke criterion obtained") {
			t.Fatalf("revoke 后 criterion %d 应为未完成", i)
		}
	}
	if !r.boolean("revoke show advancements") {
		t.Fatal("revoke showAdvancements 应为 true")
	}
	r.end()
}

// TestF34AdvSnapshotRootTree 验证首次位置更新下发完整进度树：根节点无
// parent、携带背景与 x/y 布局坐标，子节点携带 parent；同一会话只发一次。
func TestF34AdvSnapshotRootTree(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"pack/data/test/advancement/f34_root.json":  f34AdvSnapshotRootJSON,
		"pack/data/test/advancement/f34_child.json": f34AdvSnapshotChildJSON,
	})
	player, buffer := f34AdvNewPlayer(server, "Admin", 5)
	// 已持久化的条件应随完整进度树恢复给客户端。
	restoreAdvancementProgress(server, player, []advancementProgressRecord{{
		ID: "test:f34_child", Criteria: []string{"child"},
	}})
	advancementTriggerPosition(server, player, world.DimensionOverworld, 0.5, 64, 0.5)

	packets := f34AdvPacketsByID(t, f34AdvReadPackets(t, buffer), advancementPacketIDUpdateAdvancements)
	if len(packets) != 1 {
		t.Fatalf("首次位置更新下发 %d 个进度包, want 1", len(packets))
	}
	r := f34AdvNewReader(t, packets[0])
	if !r.boolean("reset") {
		t.Fatal("完整进度树快照应 reset 客户端旧状态")
	}
	if got := r.varInt("added count"); got != 2 {
		t.Fatalf("added count = %d, want 2", got)
	}

	childID := r.text("child id")
	childParent := ""
	if r.boolean("child has parent") {
		childParent = r.text("child parent")
	}
	if childID != "test:f34_child" || childParent != "test:f34_root" {
		t.Fatalf("child = %q parent = %q, want test:f34_child/test:f34_root", childID, childParent)
	}
	if !r.boolean("child has display") {
		t.Fatal("child 应携带 display")
	}
	r.nbt("child title")
	r.nbt("child description")
	r.varInt("child icon count")
	r.varInt("child icon item")
	r.varInt("child added components")
	r.varInt("child removed components")
	if got := r.varInt("child frame"); got != advancementFramePacketChallenge {
		t.Fatalf("child frame = %d, want challenge(%d)", got, advancementFramePacketChallenge)
	}
	r.varInt("child flags")
	if got := r.float32("child x"); got != 3 {
		t.Fatalf("child x = %v, want 3", got)
	}
	if got := r.float32("child y"); got != 4 {
		t.Fatalf("child y = %v, want 4", got)
	}
	if got := r.varInt("child requirements"); got != 1 {
		t.Fatalf("child requirements = %d, want 1", got)
	}
	r.varInt("child group count")
	r.text("child criterion")
	r.boolean("child telemetry")

	rootID := r.text("root id")
	if rootID != "test:f34_root" {
		t.Fatalf("root id = %q", rootID)
	}
	if r.boolean("root has parent") {
		t.Fatal("根节点不应携带 parent")
	}
	if !r.boolean("root has display") {
		t.Fatal("根节点应携带 display")
	}
	if title := r.nbt("root title"); !bytes.Contains(title, []byte("根节点")) {
		t.Fatalf("root title 未包含根节点文本: % x", title)
	}
	r.nbt("root description")
	r.varInt("root icon count")
	r.varInt("root icon item")
	r.varInt("root added components")
	r.varInt("root removed components")
	if got := r.varInt("root frame"); got != advancementFramePacketTask {
		t.Fatalf("root frame = %d, want task(%d)", got, advancementFramePacketTask)
	}
	if got := r.varInt("root flags"); got != advancementDisplayFlagBackground|advancementDisplayFlagShowToast {
		t.Fatalf("root flags = %d, want background|show_toast", got)
	}
	if got := r.text("root background"); got != "minecraft:textures/block/stone.png" {
		t.Fatalf("root background = %q", got)
	}
	if got := r.float32("root x"); got != 1.5 {
		t.Fatalf("root x = %v, want 1.5", got)
	}
	if got := r.float32("root y"); got != -2.5 {
		t.Fatalf("root y = %v, want -2.5", got)
	}
	if got := r.varInt("root requirements"); got != 1 {
		t.Fatalf("root requirements = %d, want 1", got)
	}
	r.varInt("root group count")
	r.text("root criterion")
	r.boolean("root telemetry")

	if got := r.varInt("removed count"); got != 0 {
		t.Fatalf("removed count = %d, want 0", got)
	}
	if got := r.varInt("progress count"); got != 2 {
		t.Fatalf("progress count = %d, want 2", got)
	}
	for i := 0; i < 2; i++ {
		progressID := r.text("progress id")
		if got := r.varInt("progress criteria count"); got != 1 {
			t.Fatalf("progress %d criteria count = %d, want 1", i, got)
		}
		r.text("progress criterion")
		obtained := r.boolean("progress obtained")
		wantObtained := progressID == "test:f34_child"
		if obtained != wantObtained {
			t.Fatalf("progress %s obtained = %v, want %v", progressID, obtained, wantObtained)
		}
		if obtained {
			if got := r.int64("progress obtained at"); got <= 0 {
				t.Fatalf("progress %s 完成时间 = %d, want 正数", progressID, got)
			}
		}
	}
	if !r.boolean("show advancements") {
		t.Fatal("showAdvancements 应为 true")
	}
	r.end()

	// 同一会话的后续位置更新不应重复发送完整进度树。
	buffer.Reset()
	advancementTriggerPosition(server, player, world.DimensionOverworld, 0.5, 64, 0.5)
	for _, packet := range f34AdvReadPackets(t, buffer) {
		if id, _, err := protocol.DecodeVarInt(packet); err == nil && id == advancementPacketIDUpdateAdvancements {
			t.Fatal("完整进度树快照不应重复下发")
		}
	}
}

// TestF34AdvAnnounceToChat 验证 announce_to_chat=true 时向所有在线玩家
// 广播 chat.type.advancement.<frame> 公告，false 时不广播。
func TestF34AdvAnnounceToChat(t *testing.T) {
	server := newAdvancementTestServer(t)
	writeAdvancementFilesAndLoad(t, server, map[string]string{
		"pack/data/test/advancement/announce.json": f34AdvAnnounceJSON,
		"pack/data/test/advancement/silent.json":   f34AdvSilentJSON,
	})
	admin, adminBuffer := f34AdvNewPlayer(server, "Admin", 6)
	_, otherBuffer := f34AdvNewPlayer(server, "Other", 7)

	announce, ok := server.advancementByID("test:announce")
	if !ok {
		t.Fatal("test:announce 未加载")
	}
	if !server.grantAdvancement(admin, "test:announce") {
		t.Fatal("grant 应使 test:announce 新完成")
	}
	server.awardAdvancementRewards(admin, announce)

	for name, buffer := range map[string]*bytes.Buffer{"admin": adminBuffer, "other": otherBuffer} {
		messages := f34AdvPacketsByID(t, f34AdvReadPackets(t, buffer), protocol.PlayPacketIDSystemChat)
		if len(messages) != 1 {
			t.Fatalf("%s 收到 %d 条公告, want 1", name, len(messages))
		}
		message := messages[0]
		for _, want := range []string{"chat.type.advancement.goal", "公告标题", "Admin"} {
			if !bytes.Contains(message, []byte(want)) {
				t.Fatalf("%s 公告缺少 %q: % x", name, want, message)
			}
		}
	}

	adminBuffer.Reset()
	otherBuffer.Reset()
	silent, ok := server.advancementByID("test:silent")
	if !ok {
		t.Fatal("test:silent 未加载")
	}
	if !server.grantAdvancement(admin, "test:silent") {
		t.Fatal("grant 应使 test:silent 新完成")
	}
	server.awardAdvancementRewards(admin, silent)
	for name, buffer := range map[string]*bytes.Buffer{"admin": adminBuffer, "other": otherBuffer} {
		messages := f34AdvPacketsByID(t, f34AdvReadPackets(t, buffer), protocol.PlayPacketIDSystemChat)
		if len(messages) != 0 {
			t.Fatalf("announce_to_chat=false 时 %s 不应收到公告", name)
		}
	}
}
