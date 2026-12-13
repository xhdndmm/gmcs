//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// f35ProtoSetAckBit 置位确认位图（小端位序，与原版 BitSet 一致）。
func f35ProtoSetAckBit(acked *[3]byte, i int) {
	acked[i/8] |= 1 << uint(i%8)
}

// f35ProtoSendClientInformation 发送 Play 阶段 Client Information（0x0D）。
func f35ProtoSendClientInformation(t *testing.T, conn net.Conn, viewDistance int8) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientInformation)
	packet = appendTestString(packet, "zh_CN")
	packet = append(packet, byte(viewDistance))
	packet = protocol.AppendVarInt(packet, 0) // chat mode
	packet = protocol.AppendBool(packet, true)
	packet = append(packet, 0x7F) // skin parts
	packet = protocol.AppendVarInt(packet, 1)
	packet = protocol.AppendBool(packet, false)
	packet = protocol.AppendBool(packet, true)
	packet = protocol.AppendVarInt(packet, 0)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f35ProtoSendMovementFlags 发送 Set Player Movement Flags（0x20）。
func f35ProtoSendMovementFlags(t *testing.T, conn net.Conn, flags byte) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerMovementFlags)
	packet = append(packet, flags)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f35ProtoSendSpectate 发送 Spectate（0x3D）。
func f35ProtoSendSpectate(t *testing.T, conn net.Conn, uuid [16]byte) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSpectate)
	packet = append(packet, uuid[:]...)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f35ProtoSendSignedCommand 发送带签名的 Chat Command（0x07），
// 消息确认窗口为空（offset 0、无确认位、checksum 1）。
func f35ProtoSendSignedCommand(t *testing.T, conn net.Conn, command string) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChatCommandSigned)
	packet = appendTestString(packet, command)
	packet = protocol.AppendInt64(packet, 0)
	packet = protocol.AppendInt64(packet, 0)
	packet = protocol.AppendVarInt(packet, 0) // argument signatures
	packet = protocol.AppendVarInt(packet, 0) // last seen offset
	packet = append(packet, 0, 0, 0)          // acknowledged
	packet = append(packet, 1)                // checksum（空窗口）
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// f35ProtoSendPlayerCommand 发送 Serverbound Player Command（0x29）。
func f35ProtoSendPlayerCommand(t *testing.T, conn net.Conn, entityID, action, data int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, playServerboundPacketIDPlayerCommand)
	packet = protocol.AppendVarInt(packet, entityID)
	packet = protocol.AppendVarInt(packet, action)
	packet = protocol.AppendVarInt(packet, data)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// TestF35ProtoPlayerCommandSprintAndGlide 验证 Player Command（0x29）的
// START/STOP_SPRINTING 与 START_FALL_FLYING 动作；骑乘跳跃仍由既有路径处理。
func TestF35ProtoPlayerCommandSprintAndGlide(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F35Command")
	player := findSession(t, instance, "F35Command")

	f35ProtoSendPlayerCommand(t, conn, player.entityID, playerCommandActionStartSprinting, 0)
	awaitSessionPackets(t, conn)
	if !player.sprintingStatus() {
		t.Fatal("START_SPRINTING 未置疾跑状态")
	}
	f35ProtoSendPlayerCommand(t, conn, player.entityID, playerCommandActionStopSprinting, 0)
	awaitSessionPackets(t, conn)
	if player.sprintingStatus() {
		t.Fatal("STOP_SPRINTING 未清除疾跑状态")
	}

	// 鞘翅起跳：装备胸甲为鞘翅并刷新装备快照，再发送 START_FALL_FLYING。
	elytra, err := item.FromName("minecraft:elytra", 1)
	if err != nil {
		t.Fatal(err)
	}
	player.inventory.Set(item.SlotChest, elytra)
	sendPlayerInput(t, conn, 0)
	waitFor(t, func() bool { return player.wearingElytra() }, "装备快照未刷新")
	player.airborne.Store(true)
	f35ProtoSendPlayerCommand(t, conn, player.entityID, playerCommandActionStartFallFlying, 0)
	awaitSessionPackets(t, conn)
	if !player.elytraGliding.Load() {
		t.Fatal("START_FALL_FLYING 未进入鞘翅滑翔")
	}
}

// TestF35ProtoClientViewDistanceClamp 验证 Client Information 的 view_distance
// 按原版 ChunkMap.b 与服务端视距取较小值，并钳到最小 2；未上报时沿用服务端值。
func TestF35ProtoClientViewDistanceClamp(t *testing.T) {
	cfg := config.Default()
	cfg.ViewDistance = 10
	player := &session{server: &Server{config: cfg}}
	if got := player.viewDistance(); got != 10 {
		t.Fatalf("未上报 view_distance 时视距 = %d, want 服务端 10", got)
	}
	player.setClientInfo(protocol.ClientInformation{ViewDistance: 12})
	if got := player.viewDistance(); got != 10 {
		t.Fatalf("客户端 12 / 服务端 10 时视距 = %d, want 10", got)
	}
	player.setClientInfo(protocol.ClientInformation{ViewDistance: 6})
	if got := player.viewDistance(); got != 6 {
		t.Fatalf("客户端 6 / 服务端 10 时视距 = %d, want 6", got)
	}
	player.setClientInfo(protocol.ClientInformation{ViewDistance: 0})
	if got := player.viewDistance(); got != 2 {
		t.Fatalf("客户端 0 时视距 = %d, want 原版最小 2", got)
	}
	player.setClientInfo(protocol.ClientInformation{ViewDistance: 40})
	if got := player.viewDistance(); got != 10 {
		t.Fatalf("客户端 40 时视距 = %d, want 服务端 10", got)
	}

	// gmcs 测试/小服务器允许服务端视距 < 2：保持原值，不强行升到 2。
	small := config.Default()
	small.ViewDistance = 1
	player = &session{server: &Server{config: small}}
	player.setClientInfo(protocol.ClientInformation{ViewDistance: 10})
	if got := player.viewDistance(); got != 1 {
		t.Fatalf("服务端视距 1 时视距 = %d, want 1", got)
	}
}

// TestF35ProtoClientViewDistanceChunkWindow 验证 view_distance 接入实际区块发送：
// 服务端视距 4、客户端上报 2 时，同步窗口只发送 5×5 个区块。
func TestF35ProtoClientViewDistanceChunkWindow(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 4
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })

	var buffer bytes.Buffer
	player := &session{server: instance, writer: &buffer, name: "F35View"}
	player.setDimension(world.DimensionOverworld)
	player.resetChunkTracking()
	if got := player.viewDistance(); got != 4 {
		t.Fatalf("初始视距 = %d, want 4", got)
	}
	// 视距 4 > chunkWindowRadius 的同步上限 3：首次同步不发送区块，
	// 只填后台队列；本测试关注随后客户端把视距缩到 2 的同步窗口。
	if err := player.syncChunks(0, 0); err != nil {
		t.Fatal(err)
	}
	player.setClientInfo(protocol.ClientInformation{ViewDistance: 2})
	if got := player.viewDistance(); got != 2 {
		t.Fatalf("客户端上报 2 后视距 = %d, want 2", got)
	}
	if err := player.syncChunks(0, 0); err != nil {
		t.Fatal(err)
	}
	if got := len(player.chunkSentSnapshot()); got != 25 {
		t.Fatalf("视距 2 的已发送区块 = %d, want 25", got)
	}
	if buffer.Len() == 0 {
		t.Fatal("同步窗口没有写出区块数据")
	}
}

// TestF35ProtoClientViewDistanceResync 验证 Play 阶段 Client Information 改变
// view_distance 后读循环立即按新视距重排区块（会话保持存活）。
func TestF35ProtoClientViewDistanceResync(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServerWithViewDistance(t, cfg, "F35Resync", 4)
	player := findSession(t, instance, "F35Resync")
	if got := player.viewDistance(); got != 4 {
		t.Fatalf("初始视距 = %d, want 4", got)
	}
	f35ProtoSendClientInformation(t, conn, 2)
	awaitSessionPackets(t, conn)
	if got := player.viewDistance(); got != 2 {
		t.Fatalf("Client Information 后视距 = %d, want 2", got)
	}
	if findSession(t, instance, "F35Resync") == nil {
		t.Fatal("视距变更导致会话被移除")
	}
}

// TestF35ProtoPlayerMovementFlagsState 验证 0x20 的 bit0/bit1 写入会话状态，
// 畸形包被丢弃且不改变状态。
func TestF35ProtoPlayerMovementFlagsState(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F35Flags")
	player := findSession(t, instance, "F35Flags")

	f35ProtoSendMovementFlags(t, conn, 0x03)
	awaitSessionPackets(t, conn)
	if !player.playerOnGround() || !player.playerHorizontalCollision() {
		t.Fatalf("flags 0x03 后 onGround=%v collision=%v, want true/true",
			player.playerOnGround(), player.playerHorizontalCollision())
	}

	f35ProtoSendMovementFlags(t, conn, 0x02)
	awaitSessionPackets(t, conn)
	if player.playerOnGround() || !player.playerHorizontalCollision() {
		t.Fatalf("flags 0x02 后 onGround=%v collision=%v, want false/true",
			player.playerOnGround(), player.playerHorizontalCollision())
	}

	// 缺少 flags 字节：解析失败，状态保持不变。
	malformed := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerMovementFlags)
	if err := protocol.WritePacketWithCompression(conn, malformed, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	awaitSessionPackets(t, conn)
	if player.playerOnGround() || !player.playerHorizontalCollision() {
		t.Fatalf("畸形 flags 包改变了状态：onGround=%v collision=%v",
			player.playerOnGround(), player.playerHorizontalCollision())
	}
	if findSession(t, instance, "F35Flags") == nil {
		t.Fatal("畸形 flags 包导致会话被移除")
	}
}

// TestF35ProtoSpectateTargetValidation 验证 Spectate 的旁观模式限制与目标校验：
// 非旁观者/未知 UUID 不传送，合法玩家目标传送到目标位置。
func TestF35ProtoSpectateTargetValidation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, spectatorConn := joinServer(t, cfg, "F35Spectator")
	targetConn := joinAt(t, cfg, spectatorConn.RemoteAddr().String(), "F35Target")
	spectator := findSession(t, instance, "F35Spectator")
	target := findSession(t, instance, "F35Target")

	_, spawnY, _ := instance.spawnPositionFor(world.DimensionOverworld)
	sendPlayerPosition(t, targetConn, 3.5, spawnY, 2.5, true)
	awaitSessionPackets(t, targetConn)
	targetX, targetY, targetZ, targetYaw, targetPitch := target.playerPosition()

	// 非旁观模式：即使目标存在也不传送。
	f35ProtoSendSpectate(t, spectatorConn, target.uuid)
	awaitSessionPackets(t, spectatorConn)
	if got := spectator.teleportPending.Load(); got != 0 {
		t.Fatalf("非旁观者的 Spectate 触发了传送，pending teleport = %d", got)
	}

	// 旁观模式下未知 UUID：静默忽略。
	spectator.setGameMode(uint8(config.GameModeSpectator))
	f35ProtoSendSpectate(t, spectatorConn, [16]byte{0xDE, 0xAD, 0xBE, 0xEF})
	awaitSessionPackets(t, spectatorConn)
	if got := spectator.teleportPending.Load(); got != 0 {
		t.Fatalf("未知 UUID 的 Spectate 触发了传送，pending teleport = %d", got)
	}

	// 合法目标：传送到目标位置并下发同步位置包。
	f35ProtoSendSpectate(t, spectatorConn, target.uuid)
	expectPlayPacket(t, spectatorConn, protocol.PlayPacketIDSynchronizePlayerPos)
	if spectator.teleportPending.Load() == 0 {
		t.Fatal("合法 Spectate 未发起同步传送")
	}
	x, y, z, yaw, pitch := spectator.playerPosition()
	if spectator.dimensionID() != target.dimensionID() ||
		x != targetX || y != targetY || z != targetZ || yaw != targetYaw || pitch != targetPitch {
		t.Fatalf("旁观位置 = (%v,%v,%v,%v,%v) dim=%v, want (%v,%v,%v,%v,%v) dim=%v",
			x, y, z, yaw, pitch, spectator.dimensionID(), targetX, targetY, targetZ, targetYaw, targetPitch, target.dimensionID())
	}
}

// TestF35ProtoSignedChatCommandSeenMessages 验证带签名命令携带的
// LastSeenMessages.Update 会落地到确认窗口，非法偏移/校验和返回错误。
func TestF35ProtoSignedChatCommandSeenMessages(t *testing.T) {
	newPlayer := func() *session {
		return &session{server: &Server{config: config.Default()}}
	}
	sig1 := bytes.Repeat([]byte{0x11}, protocol.MaxChatSignatureLength)
	sig2 := bytes.Repeat([]byte{0x22}, protocol.MaxChatSignatureLength)

	player := newPlayer()
	player.recordPendingChatSignature(sig1)
	player.recordPendingChatSignature(sig2)
	var acked [3]byte
	f35ProtoSetAckBit(&acked, protocol.ChatLastSeenWindow-2)
	f35ProtoSetAckBit(&acked, protocol.ChatLastSeenWindow-1)
	command := protocol.SignedChatCommand{
		LastSeenOffset:       2,
		LastSeenAcknowledged: acked,
		LastSeenChecksum:     protocol.ChatLastSeenChecksum([][]byte{sig1, sig2}),
	}
	if err := player.applySignedChatCommandLastSeen(command); err != nil {
		t.Fatalf("合法确认窗口被拒绝：%v", err)
	}
	if got := player.chatLastSeenCount(); got != protocol.ChatLastSeenWindow {
		t.Fatalf("确认后待确认数量 = %d, want %d", got, protocol.ChatLastSeenWindow)
	}

	// 非法偏移：超过 len(tracked)-window（21-20=1）。
	badOffset := newPlayer()
	badOffset.recordPendingChatSignature(sig1)
	if err := badOffset.applySignedChatCommandLastSeen(protocol.SignedChatCommand{LastSeenOffset: 2}); err == nil {
		t.Fatal("非法确认偏移应报错")
	}
	// 校验和不匹配。
	badChecksum := newPlayer()
	badChecksum.recordPendingChatSignature(sig1)
	if err := badChecksum.applySignedChatCommandLastSeen(protocol.SignedChatCommand{
		LastSeenOffset:   1,
		LastSeenChecksum: 0x7F,
	}); err == nil {
		t.Fatal("确认窗口校验和不匹配应报错")
	}
}

// TestF35ProtoSignedChatCommandRuns 验证带签名命令经读循环应用空确认窗口后
// 仍会执行命令（/list 的系统消息回执作为屏障）。
func TestF35ProtoSignedChatCommandRuns(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "F35Signed")
	f35ProtoSendSignedCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
	if findSession(t, instance, "F35Signed") == nil {
		t.Fatal("带签名命令导致会话被移除")
	}
}
