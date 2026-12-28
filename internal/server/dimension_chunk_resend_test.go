//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"net"
	"testing"
	"time"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// 本文件验证 TODO §2.1 P0-2“传送/重生/维度切换后旧区块卸载与新中心区块重发”。
//
// 观测口径（协议级，未验证真实客户端渲染）：
//   - 同维度 /tp：客户端保留已加载的世界，服务端保留每玩家已发送集合（与原版
//     ChunkMap 一致），只补发新进入视距的区块，并把视距外（半径 + 2 之外）的
//     旧区块通过 Forget Level Chunk 卸载；不得重复发送客户端已有的 ChunkData。
//   - 重生 / 跨维度：Respawn 会让原版客户端丢弃整个客户端世界（见
//     docs/README.md“维度切换与死亡重生后（客户端清空世界）”与
//     entity_tick_loop.go/session_lifecycle.go 的注释），服务端清空已发送集合并重发
//     新中心窗口；此时不需要、也不会发送 Forget Level Chunk——Respawn 本身
//     就是客户端的卸载信号，与原版一致。
//   - 旧 generation 的后台流 worker：中心/维度变化后不得再把旧窗口区块帧
//     排到 Respawn 或新中心控制包之后，也不得写入新的已发送集合。

// chunkStreamEvent 是一次观察窗口内与区块流相关的单个数据包。
type chunkStreamEvent struct {
	id           int32
	pos          world.ChunkPos
	afterRespawn bool
}

// chunkStreamTrace 按到达顺序记录区块流事件。Read 辅助函数在收到
// Synchronize Player Position（每次同步发送的最后一个包）时结束。
type chunkStreamTrace struct {
	events     []chunkStreamEvent
	sawRespawn bool
	respawnAt  int
}

// decodeChunkDataPosition 解析 Chunk Data 的区块坐标：包 ID 之后是两个
// 定长大端 int32（X、Z，见 world.AppendChunkDataPacket）。
func decodeChunkDataPosition(t *testing.T, payload []byte) world.ChunkPos {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("解析 Chunk Data 包 ID: %v", err)
	}
	if len(payload) < offset+8 {
		t.Fatalf("Chunk Data 负载过短：%d 字节", len(payload))
	}
	x := int(int32(binary.BigEndian.Uint32(payload[offset:])))
	z := int(int32(binary.BigEndian.Uint32(payload[offset+4:])))
	return world.ChunkPos{X: x, Z: z}
}

// decodeForgetLevelChunkPosition 解析 Forget Level Chunk 的区块坐标：
// 包 ID 之后是定长 int32，字段顺序为 Z、X（与 Set Center Chunk 相反）。
func decodeForgetLevelChunkPosition(t *testing.T, payload []byte) world.ChunkPos {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("解析 Forget Level Chunk 包 ID: %v", err)
	}
	if len(payload) < offset+8 {
		t.Fatalf("Forget Level Chunk 负载过短：%d 字节", len(payload))
	}
	z := int(int32(binary.BigEndian.Uint32(payload[offset:])))
	x := int(int32(binary.BigEndian.Uint32(payload[offset+4:])))
	return world.ChunkPos{X: x, Z: z}
}

// decodeSetCenterChunkPosition 解析 Set Center Chunk 的区块坐标（两个 VarInt）。
func decodeSetCenterChunkPosition(t *testing.T, payload []byte) world.ChunkPos {
	t.Helper()
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatalf("解析 Set Center Chunk 包 ID: %v", err)
	}
	x, n, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatalf("解析 Set Center Chunk X: %v", err)
	}
	z, _, err := protocol.DecodeVarInt(payload[offset+n:])
	if err != nil {
		t.Fatalf("解析 Set Center Chunk Z: %v", err)
	}
	return world.ChunkPos{X: int(x), Z: int(z)}
}

// appendChunkStreamEvent 记录一个区块流事件；respawnSeen 决定事件是否位于
// 本窗口内收到的 Respawn 之后。
func (trace *chunkStreamTrace) appendChunkStreamEvent(id int32, pos world.ChunkPos) {
	trace.events = append(trace.events, chunkStreamEvent{
		id:           id,
		pos:          pos,
		afterRespawn: trace.sawRespawn,
	})
}

// recordChunkStreamPacket 把区块流相关数据包记入 trace；无关数据包被忽略。
// Keep Alive 由调用方处理。
func (trace *chunkStreamTrace) recordChunkStreamPacket(t *testing.T, id int32, payload []byte) {
	t.Helper()
	switch id {
	case protocol.PlayPacketIDRespawn:
		trace.sawRespawn = true
		trace.respawnAt = len(trace.events)
	case protocol.PlayPacketIDSetCenterChunk:
		trace.appendChunkStreamEvent(id, decodeSetCenterChunkPosition(t, payload))
	case protocol.PlayPacketIDForgetLevelChunk:
		trace.appendChunkStreamEvent(id, decodeForgetLevelChunkPosition(t, payload))
	case protocol.PlayPacketIDChunkData:
		trace.appendChunkStreamEvent(id, decodeChunkDataPosition(t, payload))
	}
}

// readChunkStreamTraceUntilSync 读取数据包并记录区块流事件，直到收到
// Synchronize Player Position（每次传送/重生/维度切换同步发送的最后一个包）。
func readChunkStreamTraceUntilSync(t *testing.T, conn net.Conn) chunkStreamTrace {
	t.Helper()
	trace := chunkStreamTrace{respawnAt: -1}
	for {
		id, payload := readCompressedPacket(t, conn)
		if id == 0x2B { // Keep Alive
			replyKeepAlive(t, conn, payload)
			continue
		}
		trace.recordChunkStreamPacket(t, id, payload)
		if id == protocol.PlayPacketIDSynchronizePlayerPos {
			return trace
		}
	}
}

// readPlayPacketWithTimeout 读取一个压缩数据包；超时返回 net.Error 以便
// 调用方结束观察窗口（readCompressedPacket 遇到超时会直接 Fatal）。
func readPlayPacketWithTimeout(conn net.Conn) (int32, []byte, error) {
	packet, err := protocol.ReadPacketWithCompression(conn, compressionThreshold)
	if err != nil {
		return 0, nil, err
	}
	id, _, err := protocol.DecodeVarInt(packet)
	if err != nil {
		return 0, nil, err
	}
	return id, packet, nil
}

// readChunkStreamSettle 在 window 时间内继续记录区块流事件，用于统计
// “等一个窗口后”是否还有迟到的旧 generation 区块。超时视为窗口结束。
func readChunkStreamSettle(t *testing.T, conn net.Conn, window time.Duration) chunkStreamTrace {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(window)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.SetReadDeadline(time.Now().Add(playPacketTimeout)) }()
	trace := chunkStreamTrace{respawnAt: -1}
	for {
		id, payload, err := readPlayPacketWithTimeout(conn)
		if err != nil {
			var netErr net.Error
			if errors.As(err, &netErr) && netErr.Timeout() {
				return trace
			}
			t.Fatalf("读取区块流观察窗口: %v", err)
		}
		if id == 0x2B { // Keep Alive
			replyKeepAlive(t, conn, payload)
			continue
		}
		trace.recordChunkStreamPacket(t, id, payload)
	}
}

// readChunkStreamUntilChunkAt 读取数据包直到收到 want 中某个区块的
// Chunk Data（用于确认旧 generation 的流 worker 在切换前确实活跃）。
func readChunkStreamUntilChunkAt(t *testing.T, conn net.Conn, want map[world.ChunkPos]struct{}, window time.Duration) chunkStreamTrace {
	t.Helper()
	if err := conn.SetReadDeadline(time.Now().Add(window)); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = conn.SetReadDeadline(time.Now().Add(playPacketTimeout)) }()
	trace := chunkStreamTrace{respawnAt: -1}
	for {
		id, payload, err := readPlayPacketWithTimeout(conn)
		if err != nil {
			t.Fatalf("等待旧 generation 区块发送（窗口 %v）: %v", window, err)
		}
		if id == 0x2B { // Keep Alive
			replyKeepAlive(t, conn, payload)
			continue
		}
		if id == protocol.PlayPacketIDChunkData {
			pos := decodeChunkDataPosition(t, payload)
			if _, ok := want[pos]; ok {
				trace.recordChunkStreamPacket(t, id, payload)
				return trace
			}
		}
		trace.recordChunkStreamPacket(t, id, payload)
	}
}

// reportChunkSendRate 通过 Chunk Batch Received 上报客户端期望的每 tick
// 区块数，用于让后台流 worker 在切换时保持活跃（不依赖其他测试文件的辅助）。
func reportChunkSendRate(t *testing.T, conn net.Conn, rate float32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDChunkBatchReceived)
	packet = protocol.AppendFloat32(packet, rate)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// waitForDesiredChunkRate 等待会话读循环应用上报的区块速率。
func waitForDesiredChunkRate(t *testing.T, player *session, rate float32) {
	t.Helper()
	want := math.Float32bits(rate)
	waitFor(t, func() bool { return player.desiredChunksPerTick.Load() == want },
		fmt.Sprintf("会话未应用客户端上报的区块速率 %v", rate))
}

// chunkPositions 返回 Chunk Data 的坐标（afterRespawnOnly 时只返回
// Respawn 之后收到的）。
func (trace chunkStreamTrace) chunkPositions(afterRespawnOnly bool) []world.ChunkPos {
	positions := make([]world.ChunkPos, 0, len(trace.events))
	for _, event := range trace.events {
		if event.id != protocol.PlayPacketIDChunkData {
			continue
		}
		if afterRespawnOnly && !event.afterRespawn {
			continue
		}
		positions = append(positions, event.pos)
	}
	return positions
}

// forgetPositions 返回 Forget Level Chunk 的坐标。
func (trace chunkStreamTrace) forgetPositions() []world.ChunkPos {
	positions := make([]world.ChunkPos, 0, len(trace.events))
	for _, event := range trace.events {
		if event.id == protocol.PlayPacketIDForgetLevelChunk {
			positions = append(positions, event.pos)
		}
	}
	return positions
}

// centerPositions 返回 Set Center Chunk 的坐标。
func (trace chunkStreamTrace) centerPositions() []world.ChunkPos {
	positions := make([]world.ChunkPos, 0, len(trace.events))
	for _, event := range trace.events {
		if event.id == protocol.PlayPacketIDSetCenterChunk {
			positions = append(positions, event.pos)
		}
	}
	return positions
}

// chunkWindowSet 返回中心窗口（chunkWindowRadius 决定半径）的全部区块坐标。
// 测试固定视距 2，窗口半径 = 视距，因此这就是客户端收到并保留的完整窗口。
func chunkWindowSet(center world.ChunkPos, viewDistance int) map[world.ChunkPos]struct{} {
	radius := chunkWindowRadius(viewDistance)
	set := make(map[world.ChunkPos]struct{}, (2*radius+1)*(2*radius+1))
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			set[world.ChunkPos{X: center.X + dx, Z: center.Z + dz}] = struct{}{}
		}
	}
	return set
}

// assertChunkWindowComplete 断言窗口内每个区块恰好发送一次，且没有窗口外
// 区块（同时覆盖“不重复”和“不丢失”）。
func assertChunkWindowComplete(t *testing.T, positions []world.ChunkPos, center world.ChunkPos, viewDistance int) {
	t.Helper()
	counts := make(map[world.ChunkPos]int, len(positions))
	for _, pos := range positions {
		counts[pos]++
	}
	radius := chunkWindowRadius(viewDistance)
	for dx := -radius; dx <= radius; dx++ {
		for dz := -radius; dz <= radius; dz++ {
			pos := world.ChunkPos{X: center.X + dx, Z: center.Z + dz}
			if counts[pos] != 1 {
				t.Fatalf("区块 (%d,%d) 发送次数 = %d, want 1（中心 %+v 视距 %d）",
					pos.X, pos.Z, counts[pos], center, viewDistance)
			}
		}
	}
	windowCells := (2*radius + 1) * (2*radius + 1)
	if len(counts) != windowCells {
		t.Fatalf("共发送 %d 个不同区块, want 窗口内 %d 个（存在窗口外区块）",
			len(counts), windowCells)
	}
}

// assertSetCenterBeforeChunks 断言 Set Center Chunk 在随后的 Chunk Data 之前
// 发送（客户端必须先设置中心再接收区块）。
func assertSetCenterBeforeChunks(t *testing.T, trace chunkStreamTrace, afterRespawnOnly bool) {
	t.Helper()
	centerSeen := false
	for _, event := range trace.events {
		if afterRespawnOnly && !event.afterRespawn {
			continue
		}
		switch event.id {
		case protocol.PlayPacketIDSetCenterChunk:
			centerSeen = true
		case protocol.PlayPacketIDChunkData:
			if !centerSeen {
				t.Fatalf("Chunk Data (%d,%d) 在 Set Center Chunk 之前发送", event.pos.X, event.pos.Z)
			}
		}
	}
}

// chunkSentSetSnapshot 复制会话的已发送区块集合（持 chunkMu 读取）。
func chunkSentSetSnapshot(player *session) map[world.ChunkPos]struct{} {
	player.chunkMu.Lock()
	defer player.chunkMu.Unlock()
	sent := make(map[world.ChunkPos]struct{}, len(player.sentChunks))
	for pos := range player.sentChunks {
		sent[pos] = struct{}{}
	}
	return sent
}

// assertChunkSentSet 断言会话的已发送集合与 want 完全一致（不丢、不残留）。
func assertChunkSentSet(t *testing.T, player *session, want map[world.ChunkPos]struct{}, context string) {
	t.Helper()
	got := chunkSentSetSnapshot(player)
	for pos := range want {
		if _, ok := got[pos]; !ok {
			t.Fatalf("%s: sentChunks 缺少 (%d,%d)", context, pos.X, pos.Z)
		}
	}
	for pos := range got {
		if _, ok := want[pos]; !ok {
			t.Fatalf("%s: sentChunks 残留旧区块 (%d,%d)", context, pos.X, pos.Z)
		}
	}
}

// assertNoChunkAt 断言 positions 中不含 set 里的任何区块。
func assertNoChunkAt(t *testing.T, positions []world.ChunkPos, set map[world.ChunkPos]struct{}, context string) {
	t.Helper()
	for _, pos := range positions {
		if _, ok := set[pos]; ok {
			t.Fatalf("%s: 仍发送了区块 (%d,%d)", context, pos.X, pos.Z)
		}
	}
}

// TestTeleportChunkResend 验证同维度 /tp 的区块流：
//  1. 近距传送（跨一个区块）：只补发新进入视距的一列区块，已发送区块不得
//     重复下发 ChunkData，窗口内不产生 Forget；
//  2. 远距传送（视距不重叠）：新中心 Set Center Chunk、新窗口完整重发、
//     旧窗口全部收到 Forget Level Chunk，已发送集合只保留新窗口。
func TestTeleportChunkResend(t *testing.T) {
	cfg := config.Default()
	cfg.ViewDistance = 2 // 与 joinServer 一致：视距 2 时 syncChunks 同步发送完整窗口
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Jumper"}
	instance, conn := joinServer(t, cfg, "Jumper")
	player := findSession(t, instance, "Jumper")

	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	floorY := instance.testWorld().SurfaceY(int(math.Floor(spawnX)), int(math.Floor(spawnZ))) + 1
	startCenter := player.chunkCenter()
	startSent := chunkWindowSet(startCenter, cfg.ViewDistance)
	assertChunkSentSet(t, player, startSent, "进入世界后")

	// 近距 /tp：只跨一个区块。
	nearX := spawnX + 16
	sendChatCommand(t, conn, fmt.Sprintf("/tp %.2f %d %.2f", nearX, floorY, spawnZ))
	near := readChunkStreamTraceUntilSync(t, conn)
	nearCenter := world.ChunkPos{X: int(math.Floor(nearX)) >> 4, Z: int(math.Floor(spawnZ)) >> 4}
	if got := near.centerPositions(); len(got) != 1 || got[0] != nearCenter {
		t.Fatalf("近距 /tp 的 Set Center Chunk = %v, want [%+v]", got, nearCenter)
	}
	if forgets := near.forgetPositions(); len(forgets) != 0 {
		t.Fatalf("近距 /tp 不应遗忘视距内区块，收到 %d 个 Forget: %v", len(forgets), forgets)
	}
	nearChunks := near.chunkPositions(false)
	if len(nearChunks) != 5 {
		t.Fatalf("近距 /tp 发送 %d 个 ChunkData, want 5（新进入视距的一列）: %v",
			len(nearChunks), nearChunks)
	}
	for _, pos := range nearChunks {
		if _, already := startSent[pos]; already {
			t.Fatalf("近距 /tp 重复发送了客户端已加载的区块 (%d,%d)", pos.X, pos.Z)
		}
	}
	assertSetCenterBeforeChunks(t, near, false)
	// 同维度传送保留已发送集合：旧窗口 + 新窗口（均在新中心半径 + 2 的
	// 保留环内，因此不产生 Forget）。
	wantNearSent := chunkWindowSet(startCenter, cfg.ViewDistance)
	for pos := range chunkWindowSet(nearCenter, cfg.ViewDistance) {
		wantNearSent[pos] = struct{}{}
	}
	assertChunkSentSet(t, player, wantNearSent, "近距 /tp 后")
	nearSent := chunkSentSetSnapshot(player)

	// 远距 /tp：目标窗口与已有窗口不重叠。
	farX := spawnX + 512
	sendChatCommand(t, conn, fmt.Sprintf("/tp %.2f %d %.2f", farX, floorY, spawnZ))
	far := readChunkStreamTraceUntilSync(t, conn)
	farCenter := world.ChunkPos{X: int(math.Floor(farX)) >> 4, Z: int(math.Floor(spawnZ)) >> 4}
	if got := far.centerPositions(); len(got) != 1 || got[0] != farCenter {
		t.Fatalf("远距 /tp 的 Set Center Chunk = %v, want [%+v]", got, farCenter)
	}
	assertChunkWindowComplete(t, far.chunkPositions(false), farCenter, cfg.ViewDistance)
	assertSetCenterBeforeChunks(t, far, false)

	// 视距外（半径 + 2 之外）的旧区块必须逐个 Forget。
	forgetSet := make(map[world.ChunkPos]struct{}, len(far.forgetPositions()))
	for _, pos := range far.forgetPositions() {
		if _, duplicate := forgetSet[pos]; duplicate {
			t.Fatalf("重复发送 Forget Level Chunk (%d,%d)", pos.X, pos.Z)
		}
		forgetSet[pos] = struct{}{}
	}
	for pos := range nearSent {
		if absInt(pos.X-farCenter.X) > cfg.ViewDistance+2 || absInt(pos.Z-farCenter.Z) > cfg.ViewDistance+2 {
			if _, forgotten := forgetSet[pos]; !forgotten {
				t.Fatalf("视距外旧区块 (%d,%d) 未收到 Forget Level Chunk", pos.X, pos.Z)
			}
		}
	}
	if len(forgetSet) != len(nearSent) {
		t.Fatalf("远距 /tp 收到 %d 个 Forget, want %d（全部旧窗口区块）", len(forgetSet), len(nearSent))
	}
	assertNoChunkAt(t, far.chunkPositions(false), nearSent, "远距 /tp 后")
	assertChunkSentSet(t, player, chunkWindowSet(farCenter, cfg.ViewDistance), "远距 /tp 后")
}

// TestRespawnChunkResend 验证死亡重生后的区块流：Respawn 让客户端清空世界
// （原版语义，服务端不补发冗余 Forget），随后清空已发送集合、发送新中心、
// 完整重发出生点窗口，旧窗口区块不再重发且不残留在已发送集合中。
func TestRespawnChunkResend(t *testing.T) {
	cfg := config.Default()
	cfg.ViewDistance = 2 // 与 joinServer 一致：视距 2 时 syncChunks 同步发送完整窗口
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"Victim"}
	instance, conn := joinServer(t, cfg, "Victim")
	player := findSession(t, instance, "Victim")

	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	floorY := instance.testWorld().SurfaceY(int(math.Floor(spawnX)), int(math.Floor(spawnZ))) + 1
	spawnCenter := player.chunkCenter()

	// 先传送到 5 个区块外：旧窗口与重生点窗口不重叠，便于断言旧区块卸载。
	farX := spawnX + 80
	sendChatCommand(t, conn, fmt.Sprintf("/tp %.2f %d %.2f", farX, floorY, spawnZ))
	readChunkStreamTraceUntilSync(t, conn)
	if got := player.chunkCenter(); got.X != spawnCenter.X+5 || got.Z != spawnCenter.Z {
		t.Fatalf("传送后中心 = %+v, want (%d,%d)", got, spawnCenter.X+5, spawnCenter.Z)
	}
	// 已发送集合包含新窗口，以及在视距 + 2 保留环内的旧区块（跨边界往返
	// 不反复发送）；只有超出保留环的旧区块已被 Forget。
	oldCenter := player.chunkCenter()
	oldSent := chunkSentSetSnapshot(player)
	if _, ok := oldSent[oldCenter]; !ok {
		t.Fatalf("旧中心 %+v 不在已发送集合中", oldCenter)
	}
	if _, ok := chunkWindowSet(spawnCenter, cfg.ViewDistance)[oldCenter]; ok {
		t.Fatalf("测试前提不成立：旧中心 %+v 落在重生窗口内", oldCenter)
	}
	newWindow := chunkWindowSet(spawnCenter, cfg.ViewDistance)
	oldOutside := make(map[world.ChunkPos]struct{}, len(oldSent))
	for pos := range oldSent {
		if _, inNewWindow := newWindow[pos]; !inNewWindow {
			oldOutside[pos] = struct{}{}
		}
	}
	if len(oldOutside) == 0 {
		t.Fatal("测试前提不成立：旧已发送集合全部落在重生窗口内")
	}

	// 致命伤害后发送重生请求。
	if !instance.damagePlayer(player, maxPlayerHealth, "Zombie", -1, instance.mobAttackDamageTypeID, nil) {
		t.Fatal("致命伤害未生效")
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDDamageEvent)
	healthPacket := expectPlayPacket(t, conn, protocol.PlayPacketIDUpdateHealth)
	_, offset, err := protocol.DecodeVarInt(healthPacket)
	if err != nil {
		t.Fatal(err)
	}
	if health, _, err := protocol.DecodeFloat32(healthPacket, offset); err != nil || health != 0 {
		t.Fatalf("死亡后生命值 = %v (err=%v), want 0", health, err)
	}
	expectPlayPacket(t, conn, protocol.PlayPacketIDSoundEffect)
	expectSystemChat(t, conn, "was slain by Zombie")
	respawn := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientCommand)
	respawn = protocol.AppendVarInt(respawn, 0)
	if err := protocol.WritePacketWithCompression(conn, respawn, compressionThreshold); err != nil {
		t.Fatal(err)
	}

	trace := readChunkStreamTraceUntilSync(t, conn)
	if !trace.sawRespawn {
		t.Fatal("重生流程没有发送 Respawn")
	}
	// Respawn 必须排在所有区块流事件之前：客户端先清空世界，再接收新窗口。
	if trace.respawnAt != 0 {
		t.Fatalf("Respawn 之前收到 %d 个区块流事件，want 0", trace.respawnAt)
	}
	if got := player.dimensionID(); got != world.DimensionOverworld {
		t.Fatalf("重生后维度 = %v, want overworld", got)
	}
	if got := trace.centerPositions(); len(got) != 1 || got[0] != spawnCenter {
		t.Fatalf("重生后 Set Center Chunk = %v, want [%+v]", got, spawnCenter)
	}
	assertSetCenterBeforeChunks(t, trace, true)
	assertChunkWindowComplete(t, trace.chunkPositions(true), spawnCenter, cfg.ViewDistance)
	// Respawn 已让客户端丢弃旧世界：服务端与原版一致，不再发送 Forget。
	if forgets := trace.forgetPositions(); len(forgets) != 0 {
		t.Fatalf("重生后不应发送 Forget Level Chunk（Respawn 隐含客户端卸载），收到 %d 个: %v",
			len(forgets), forgets)
	}
	// 旧窗口（重生窗口之外的部分）不得重发，也不得残留在已发送集合。
	assertNoChunkAt(t, trace.chunkPositions(false), oldOutside, "重生后")
	assertChunkSentSet(t, player, newWindow, "重生后")
	if _, stale := chunkSentSetSnapshot(player)[oldCenter]; stale {
		t.Fatalf("重生后 sentChunks 仍包含旧中心区块 %+v", oldCenter)
	}
}

// TestDimensionSwitchChunkResend 验证 /dimension 跨维度切换：
// Respawn（客户端清空旧维度）→ Set Center Chunk（新维度中心）→ 新维度窗口
// 完整重发；旧维度区块不再发送、不残留在已发送集合。切换时还持有一个
// 旧维度后台流 worker（视距 2 下 syncChunks 全部同步发送，测试直接注入
// 队列以覆盖真实 streamChunks 路径），断言旧 generation 的区块帧不会排到
// Respawn 之后。
func TestDimensionSwitchChunkResend(t *testing.T) {
	cfg := config.Default()
	cfg.ViewDistance = 2 // 与 joinServer 一致：视距 2 时 syncChunks 同步发送完整窗口
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Ops = []string{"NetherHop"}
	instance, conn := joinServer(t, cfg, "NetherHop")
	player := findSession(t, instance, "NetherHop")

	spawnX, _, spawnZ := instance.spawnPositionFor(world.DimensionOverworld)
	floorY := instance.testWorld().SurfaceY(int(math.Floor(spawnX)), int(math.Floor(spawnZ))) + 1

	// 先在同维度传送到 10 个区块外：旧窗口与下界出生点窗口确定不重叠。
	farX := spawnX + 160
	sendChatCommand(t, conn, fmt.Sprintf("/tp %.2f %d %.2f", farX, floorY, spawnZ))
	readChunkStreamTraceUntilSync(t, conn)
	oldCenter := player.chunkCenter()
	oldSent := chunkSentSetSnapshot(player)
	if len(oldSent) != len(chunkWindowSet(oldCenter, cfg.ViewDistance)) {
		t.Fatalf("传送后已发送集合大小 = %d, want 新窗口 %d（旧窗口应全部 Forget）",
			len(oldSent), len(chunkWindowSet(oldCenter, cfg.ViewDistance)))
	}

	netherX, _, netherZ := instance.spawnPositionFor(world.DimensionNether)
	netherCenter := world.ChunkPos{X: int(math.Floor(netherX)) >> 4, Z: int(math.Floor(netherZ)) >> 4}
	netherWindow := chunkWindowSet(netherCenter, cfg.ViewDistance)
	for pos := range netherWindow {
		if _, overlaps := oldSent[pos]; overlaps {
			t.Fatalf("测试前提不成立：旧主世界窗口与下界窗口在 (%d,%d) 重叠", pos.X, pos.Z)
		}
	}

	// 视距 2 时 syncChunks 一次性同步发送，没有后台队列；为了覆盖旧
	// generation 的 streamChunks 路径，这里直接注入旧中心之外的待发区块并
	// 递增 generation（与 syncChunks 启动 worker 的方式一致），再用真实的
	// Chunk Batch Received 限速让 worker 在切换时仍活跃。
	reportChunkSendRate(t, conn, 1)
	waitForDesiredChunkRate(t, player, 1)
	seeded := make([]world.ChunkPos, 8)
	seededSet := make(map[world.ChunkPos]struct{}, len(seeded))
	for i := range seeded {
		seeded[i] = world.ChunkPos{X: oldCenter.X + 8 + i, Z: oldCenter.Z}
	}
	for _, pos := range seeded {
		if _, overlaps := oldSent[pos]; overlaps {
			t.Fatalf("注入的区块 (%d,%d) 已在已发送集合中", pos.X, pos.Z)
		}
		if _, overlaps := netherWindow[pos]; overlaps {
			t.Fatalf("注入的区块 (%d,%d) 与下界窗口重叠", pos.X, pos.Z)
		}
		seededSet[pos] = struct{}{}
	}
	player.chunkMu.Lock()
	if len(player.chunkQueue) != 0 {
		player.chunkMu.Unlock()
		t.Fatal("视距 2 下不应存在待发送队列")
	}
	player.chunkStreamGen++
	gen := player.chunkStreamGen
	player.chunkQueue = append(player.chunkQueue[:0], seeded...)
	player.chunkMu.Unlock()
	go player.streamChunks(gen, world.DimensionOverworld)
	// 等待至少一个旧 generation 区块真正发出，证明 worker 在切换前活跃。
	active := readChunkStreamUntilChunkAt(t, conn, seededSet, 10*time.Second)
	if len(active.chunkPositions(false)) == 0 {
		t.Fatal("旧 generation worker 未在切换前发送任何区块")
	}

	sendChatCommand(t, conn, "/dimension the_nether")
	trace := readChunkStreamTraceUntilSync(t, conn)
	settle := readChunkStreamSettle(t, conn, 200*time.Millisecond)

	if got := player.dimensionID(); got != world.DimensionNether {
		t.Fatalf("切换后维度 = %v, want nether", got)
	}
	if !trace.sawRespawn {
		t.Fatal("跨维度切换没有发送 Respawn")
	}
	if got := trace.centerPositions(); len(got) != 1 || got[0] != netherCenter {
		t.Fatalf("切换后 Set Center Chunk = %v, want [%+v]", got, netherCenter)
	}
	assertSetCenterBeforeChunks(t, trace, true)
	assertChunkWindowComplete(t, trace.chunkPositions(true), netherCenter, cfg.ViewDistance)
	// 旧维度区块：只要出现在 Respawn 之后就是错的（客户端已切到新维度，
	// 同名坐标会写入新维度的区块缓存）。
	for _, event := range trace.events {
		if event.id != protocol.PlayPacketIDChunkData || !event.afterRespawn {
			continue
		}
		if _, stale := oldSent[event.pos]; stale {
			t.Fatalf("Respawn 之后仍收到旧维度区块 (%d,%d)", event.pos.X, event.pos.Z)
		}
		if _, stale := seededSet[event.pos]; stale {
			t.Fatalf("Respawn 之后仍收到旧 generation 区块 (%d,%d)", event.pos.X, event.pos.Z)
		}
	}
	if stale := settle.chunkPositions(false); len(stale) != 0 {
		t.Fatalf("同步位置之后仍收到 %d 个 Chunk Data（旧 generation worker 未停止）: %v",
			len(stale), stale)
	}
	assertNoChunkAt(t, trace.chunkPositions(false), oldSent, "跨维度切换后")
	// 跨维度同样由 Respawn 隐含客户端卸载，不需要额外 Forget。
	if forgets := trace.forgetPositions(); len(forgets) != 0 {
		t.Fatalf("跨维度切换不应发送 Forget Level Chunk，收到 %d 个: %v", len(forgets), forgets)
	}
	assertChunkSentSet(t, player, netherWindow, "跨维度切换后")
}

// TestChunkStreamStopsAfterGenerationChange 确定性覆盖“旧 generation 的区块
// 帧已编码、尚未入队时中心/维度切换”的窗口：测试持有 server.chunkSendMu
// 把 worker 固定在编码与入队之间，凭 chunkPacket 缓存 miss 计数确认它已
// 完成（或正在完成）编码，然后递增 generation 并写入 Respawn 作为顺序
// marker；释放锁后旧 generation 的 worker 不得把任何 Chunk Data 排到
// marker 之后（也不得标记已发送）。
func TestChunkStreamStopsAfterGenerationChange(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, err := newServer(cfg, testGenerator{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = instance.closeWorlds() })

	pipeIn, pipeOut := net.Pipe()
	t.Cleanup(func() { _ = pipeIn.Close() })
	t.Cleanup(func() { _ = pipeOut.Close() })
	player := &session{
		server:              instance,
		conn:                pipeIn,
		sentChunks:          make(map[world.ChunkPos]struct{}),
		pendingBlockUpdates: make(map[world.ChunkPos][][]byte),
		chunkStop:           make(chan struct{}),
	}
	// 只捕获入队帧，不启动 writer goroutine（不做任何真实网络写）。
	player.output = &sessionOutput{
		session:  player,
		messages: make(chan outboundMessage, 16),
		stop:     make(chan struct{}),
		done:     make(chan struct{}),
	}
	pos := world.ChunkPos{X: 7, Z: -3}
	player.chunkStreamGen = 1
	player.chunkQueue = []world.ChunkPos{pos}

	// 固定交错点：worker 编码完成后会被 chunkSendMu 挡住。
	instance.chunkSendMu.Lock()
	sendMuLocked := true
	defer func() {
		// 断言失败提前返回时释放锁，避免 worker goroutine 永久阻塞。
		if sendMuLocked {
			instance.chunkSendMu.Unlock()
		}
	}()
	workerDone := make(chan struct{})
	go func() {
		player.streamChunks(1, world.DimensionOverworld)
		close(workerDone)
	}()
	// 缓存 miss 计数在加载区块后、取 chunkSendMu 之前递增：看到它说明 worker
	// 已完成（或正在完成）编码，正卡在入队之前——此时递增 generation 正好
	// 覆盖“已编码、尚未入队”的窗口（generation 校验在 chunkMu 内、入队前）。
	waitFor(t, func() bool { return instance.chunkPackets.misses.Load() > 0 }, "区块帧编码未开始")
	player.resetChunkTracking()
	marker := protocol.EncodeRespawn(instance.spawnInfo(world.DimensionNether, 0), 0)
	if err := player.writePacket(marker); err != nil {
		t.Fatal(err)
	}
	instance.chunkSendMu.Unlock()
	sendMuLocked = false
	select {
	case <-workerDone:
	case <-time.After(10 * time.Second):
		t.Fatal("旧 generation worker 未退出")
	}

	// 解码所有入队帧：Respawn marker 之后不得出现 Chunk Data。
	var frames bytes.Buffer
	for {
		select {
		case message := <-player.output.messages:
			frames.Write(message.frame)
		default:
			goto decode
		}
	}
decode:
	reader := bytes.NewReader(frames.Bytes())
	sawMarker := false
	chunks := 0
	for reader.Len() > 0 {
		packet, err := protocol.ReadPacketWithCompression(reader, compressionThreshold)
		if err != nil {
			t.Fatalf("解析入队帧: %v", err)
		}
		id, offset, err := protocol.DecodeVarInt(packet)
		if err != nil {
			t.Fatalf("解析入队帧包 ID: %v", err)
		}
		switch id {
		case protocol.PlayPacketIDRespawn:
			sawMarker = true
		case protocol.PlayPacketIDChunkData:
			chunks++
			if sawMarker {
				x := int(int32(binary.BigEndian.Uint32(packet[offset:])))
				z := int(int32(binary.BigEndian.Uint32(packet[offset+4:])))
				t.Fatalf("Respawn 之后仍入队旧 generation 区块 (%d,%d)", x, z)
			}
		}
	}
	if !sawMarker {
		t.Fatal("入队帧中没有 Respawn marker")
	}
	if chunks != 0 {
		t.Fatalf("旧 generation worker 在 generation 变化后仍入队了 %d 个区块", chunks)
	}
	if _, sent := chunkSentSetSnapshot(player)[pos]; sent {
		t.Fatalf("旧 generation worker 把 (%d,%d) 写入了新的已发送集合", pos.X, pos.Z)
	}
}
