//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
)

// f33ProtoStack 构造测试用品堆栈。
func f33ProtoStack(t *testing.T, name string, count int32) item.Stack {
	t.Helper()
	stack, err := item.FromName(name, count)
	if err != nil {
		t.Fatalf("构造物品 %s x%d: %v", name, count, err)
	}
	return stack
}

// f33ProtoCustomPayload 拼接 Custom Payload 包（配置/Play 共用布局）。
func f33ProtoCustomPayload(packetID int32, channel string, data []byte) []byte {
	packet := protocol.AppendVarInt(nil, packetID)
	packet = protocol.AppendString(packet, channel)
	return append(packet, data...)
}

// f33ProtoSendCustomPayload 发送 Custom Payload 包。
func f33ProtoSendCustomPayload(t *testing.T, conn net.Conn, packetID int32, channel string, data []byte) {
	t.Helper()
	if err := protocol.WritePacketWithCompression(conn, f33ProtoCustomPayload(packetID, channel, data), compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f33ProtoSendPlayerAbilities 发送 Player Abilities（0x27）。
func f33ProtoSendPlayerAbilities(t *testing.T, conn net.Conn, flying bool) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerAbilities)
	flags := byte(0)
	if flying {
		flags = 0x02
	}
	packet = append(packet, flags)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f33ProtoSendSelectBundleItem 发送 Bundle Item Selected（0x02）。
func f33ProtoSendSelectBundleItem(t *testing.T, conn net.Conn, windowSlot, index int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDBundleItemSelected)
	packet = protocol.AppendVarInt(packet, windowSlot)
	packet = protocol.AppendVarInt(packet, index)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f33ProtoSendChatAck 发送 Chat Ack（0x05）。
func f33ProtoSendChatAck(t *testing.T, conn net.Conn, offset int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChatAck)
	packet = protocol.AppendVarInt(packet, offset)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f33ProtoSendPingRequest 发送 Ping Request（0x25）。
func f33ProtoSendPingRequest(t *testing.T, conn net.Conn, value int64) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPingRequest)
	packet = protocol.AppendInt64(packet, value)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f33ProtoBundleSelection 读取收纳袋选中状态（与原版 NO_SELECTED=-1 不同，
// gmcs side table 用条目存在性表示“未选择”）。
func f33ProtoBundleSelection(player *session, slot int) (int, bool) {
	player.useMu.Lock()
	defer player.useMu.Unlock()
	index, ok := player.bundleSelection[slot]
	return index, ok
}

// TestF33ProtoPlayerAbilitiesFlightToggle 验证 Serverbound Player Abilities：
// 创造模式可以置位/清除飞行，切到生存后 mayfly 消失且旧飞行状态被清除。
func TestF33ProtoPlayerAbilitiesFlightToggle(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "F33Flyer")
	player := findSession(t, instance, "F33Flyer")
	if player.flying.Load() {
		t.Fatal("新会话默认不应处于飞行状态")
	}

	f33ProtoSendPlayerAbilities(t, conn, true)
	awaitSessionPackets(t, conn)
	if !player.flying.Load() {
		t.Fatal("创造模式下的飞行切换未生效")
	}
	f33ProtoSendPlayerAbilities(t, conn, false)
	awaitSessionPackets(t, conn)
	if player.flying.Load() {
		t.Fatal("清除飞行未生效")
	}

	// 切到生存后 mayfly=false：包被忽略，且旧的飞行状态必须清除。
	f33ProtoSendPlayerAbilities(t, conn, true)
	awaitSessionPackets(t, conn)
	player.setGameMode(uint8(config.GameModeSurvival))
	if player.flying.Load() {
		t.Fatal("离开创造模式后飞行状态未清除")
	}
	f33ProtoSendPlayerAbilities(t, conn, true)
	awaitSessionPackets(t, conn)
	if player.flying.Load() {
		t.Fatal("生存模式不应接受飞行切换")
	}
}

// TestF33ProtoFlyingSkipsSneakEdgeClamp 验证原版 maybeBackOffFromEdge 的
// flying 条件：能力飞行时不做潜行边缘钳制。
func TestF33ProtoFlyingSkipsSneakEdgeClamp(t *testing.T) {
	var player session
	player.flying.Store(true)
	x, z := player.maybeBackOffFromEdge(nil, 0, 0, 0, 4, 0, 4)
	if x != 4 || z != 4 {
		t.Fatalf("飞行时被边缘钳制：(%v, %v)", x, z)
	}
}

// TestF33ProtoBrandFromConfigPayload 验证配置阶段 Custom Payload 入口解析
// minecraft:brand；未知通道与畸形品牌不改变已保存的品牌。
func TestF33ProtoBrandFromConfigPayload(t *testing.T) {
	var player session
	brand := protocol.AppendString(nil, "f33-config-client")
	player.handleCustomPayload(f33ProtoCustomPayload(
		protocol.ConfigServerboundPacketIDPluginMessage, "minecraft:brand", brand))
	if got := player.clientBrandName(); got != "f33-config-client" {
		t.Fatalf("配置阶段品牌 = %q", got)
	}

	player.handleCustomPayload(f33ProtoCustomPayload(
		protocol.ConfigServerboundPacketIDPluginMessage, "example:probe", []byte{0x01}))
	if got := player.clientBrandName(); got != "f33-config-client" {
		t.Fatalf("未知通道覆盖了品牌：%q", got)
	}
	// 品牌负载不是合法字符串：解析失败，保留旧值。
	player.handleCustomPayload(f33ProtoCustomPayload(
		protocol.ConfigServerboundPacketIDPluginMessage, "minecraft:brand", []byte{0xFF}))
	if got := player.clientBrandName(); got != "f33-config-client" {
		t.Fatalf("畸形品牌覆盖了旧值：%q", got)
	}
}

// TestF33ProtoBrandFromPlayPayload 验证 Play 阶段 Custom Payload 的 brand 通道
// 落地；未知通道与畸形负载不影响会话存活。
func TestF33ProtoBrandFromPlayPayload(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F33Brand")
	player := findSession(t, instance, "F33Brand")

	brand := protocol.AppendString(nil, "f33-play-client")
	f33ProtoSendCustomPayload(t, conn, protocol.PlayServerboundPacketIDCustomPayload, "minecraft:brand", brand)
	awaitSessionPackets(t, conn)
	if got := player.clientBrandName(); got != "f33-play-client" {
		t.Fatalf("Play 阶段品牌 = %q", got)
	}

	f33ProtoSendCustomPayload(t, conn, protocol.PlayServerboundPacketIDCustomPayload, "example:probe", []byte{0x00})
	f33ProtoSendCustomPayload(t, conn, protocol.PlayServerboundPacketIDCustomPayload, "minecraft:brand", []byte{0xFF})
	awaitSessionPackets(t, conn)
	if got := player.clientBrandName(); got != "f33-play-client" {
		t.Fatalf("未知/畸形通道覆盖了品牌：%q", got)
	}
	if findSession(t, instance, "F33Brand") == nil {
		t.Fatal("Custom Payload 导致会话被移除")
	}
}

// TestF33ProtoChatAckOffset 验证 Chat Ack 偏移接入消息确认窗口：
// 合法偏移丢弃最早的待确认消息，非法偏移返回错误（读循环据此断开）。
func TestF33ProtoChatAckOffset(t *testing.T) {
	var player session
	if err := player.applyChatAckOffset(0); err != nil {
		t.Fatalf("空窗口的 offset 0 应合法：%v", err)
	}
	player.recordPendingChatSignature([]byte("f33-sig"))
	if got := player.chatLastSeenCount(); got != protocol.ChatLastSeenWindow+1 {
		t.Fatalf("待确认数量 = %d, want %d", got, protocol.ChatLastSeenWindow+1)
	}
	if err := player.applyChatAckOffset(1); err != nil {
		t.Fatalf("offset 1 应合法：%v", err)
	}
	if got := player.chatLastSeenCount(); got != protocol.ChatLastSeenWindow {
		t.Fatalf("确认后待确认数量 = %d, want %d", got, protocol.ChatLastSeenWindow)
	}
	if err := player.applyChatAckOffset(1); err == nil {
		t.Fatal("超出待确认数量的偏移应返回错误")
	}
}

// TestF33ProtoChatAckPacketAlive 验证合法 Chat Ack 包经读循环处理后会话仍存活。
func TestF33ProtoChatAckPacketAlive(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F33Ack")
	player := findSession(t, instance, "F33Ack")

	player.recordPendingChatSignature([]byte("f33-ack-sig"))
	f33ProtoSendChatAck(t, conn, 1)
	awaitSessionPackets(t, conn)
	if got := player.chatLastSeenCount(); got != protocol.ChatLastSeenWindow {
		t.Fatalf("Chat Ack 后待确认数量 = %d, want %d", got, protocol.ChatLastSeenWindow)
	}
	if findSession(t, instance, "F33Ack") == nil {
		t.Fatal("Chat Ack 导致会话被移除")
	}
}

// TestF33ProtoBundleItemSelectedPacket 验证 Bundle Item Selected 按窗口槽位
// 更新收纳袋选中条目，并复刻原版 toggle 语义（同下标再次选择即清除）。
func TestF33ProtoBundleItemSelectedPacket(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.StartingItems = nil
	instance, conn := joinServer(t, cfg, "F33Bundle")
	player := findSession(t, instance, "F33Bundle")

	slot := player.selectedHotbarSlot()
	stone := f33ProtoStack(t, "minecraft:stone", 1)
	dirt := f33ProtoStack(t, "minecraft:dirt", 2)
	player.inventory.Set(slot, f33ProtoStack(t, "minecraft:bundle", 1).WithBundleContents([]item.Stack{stone, dirt}))
	windowSlot := int32(36 + slot)

	// 窗口 0：快捷栏槽位 36–44 对应物品栏 0–8。
	f33ProtoSendSelectBundleItem(t, conn, windowSlot, 1)
	awaitSessionPackets(t, conn)
	if index, ok := f33ProtoBundleSelection(player, slot); !ok || index != 1 {
		t.Fatalf("选中条目 = (%d, %v), want (1, true)", index, ok)
	}

	// 原版 BundleContents.Mutable.toggleSelectedItem：同一下标再次选择清除。
	f33ProtoSendSelectBundleItem(t, conn, windowSlot, 1)
	awaitSessionPackets(t, conn)
	if _, ok := f33ProtoBundleSelection(player, slot); ok {
		t.Fatal("重复选择同一下标应清除选择")
	}

	// 越界下标同样清除选择（原版把 selectedItem 置为 -1）。
	f33ProtoSendSelectBundleItem(t, conn, windowSlot, 1)
	awaitSessionPackets(t, conn)
	f33ProtoSendSelectBundleItem(t, conn, windowSlot, 99)
	awaitSessionPackets(t, conn)
	if _, ok := f33ProtoBundleSelection(player, slot); ok {
		t.Fatal("越界下标应清除选择")
	}
	if findSession(t, instance, "F33Bundle") == nil {
		t.Fatal("Bundle Item Selected 导致会话被移除")
	}
}

// TestF33ProtoPingRequestPong 验证 Ping Request（0x25）返回同值 Pong Response
// （clientbound 0x3C），且会话继续存活。
func TestF33ProtoPingRequestPong(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F33Ping")

	const value = int64(0x0A0B0C0D0E0F1011)
	f33ProtoSendPingRequest(t, conn, value)
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDPongResponse)
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	got, _, err := protocol.DecodeInt64(payload[offset:])
	if err != nil || got != value {
		t.Fatalf("Pong Response = %#x, want %#x (err=%v)", got, value, err)
	}
	if findSession(t, instance, "F33Ping") == nil {
		t.Fatal("Ping Request 导致会话被移除")
	}
}
