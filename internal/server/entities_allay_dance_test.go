//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"bytes"
	"testing"

	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// allayDancePacketCount 返回测试会话写缓冲中指定 Allay 跳舞元数据包的出现次数。
func allayDancePacketCount(t *testing.T, player *session, allayID int32, dancing bool) int {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	packet := protocol.EncodeEntityMetadataBool(allayID, protocol.EntityMetadataAllayDancingIndex, dancing)
	return bytes.Count(buffer.Bytes(), packet)
}

// allayDanceTick 清空测试玩家写缓冲并只推进一帧生物 Tick，便于逐帧统计
// 跳舞元数据包而不受世界时间/天气等无关广播干扰。
func allayDanceTick(t *testing.T, instance *Server, player *session) {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	buffer.Reset()
	instance.tickMobs([]*session{player})
}

// TestAllayDancingMetadataTransitions 验证 Allay DATA_DANCING 只在唱片机开始/
// 停止或 Allay 进出 3 格范围时广播一次，状态不变时不重复发包。
func TestAllayDancingMetadataTransitions(t *testing.T) {
	if protocol.EntityMetadataAllayDancingIndex != 16 {
		t.Fatalf("Allay DATA_DANCING 索引 = %d, want 16（1.21.11 Allay.cB）",
			protocol.EntityMetadataAllayDancingIndex)
	}
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	instance.entityMu.Lock()
	allay.NoAI = true
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)

	// 没有唱片机时默认 false，不应发送跳舞元数据。
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, true); got != 0 {
		t.Fatalf("无唱片机时 true 元数据包数 = %d, want 0", got)
	}
	if got := allayDancePacketCount(t, player, allay.ID, false); got != 0 {
		t.Fatalf("无唱片机时 false 元数据包数 = %d, want 0（默认值不必发包）", got)
	}

	// 唱片机开始播放：只发一次 true；下一帧状态不变，不应重复发包。
	withRecord, ok := jukeboxState(true)
	if !ok || !w.SetBlock(8, groundY+1, 8, withRecord) {
		t.Fatal("无法放置播放中的唱片机")
	}
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, true); got != 1 {
		t.Fatalf("开始播放后 true 元数据包数 = %d, want 1", got)
	}
	if got := allayDancePacketCount(t, player, allay.ID, false); got != 0 {
		t.Fatalf("开始播放后 false 元数据包数 = %d, want 0", got)
	}
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, true); got != 0 {
		t.Fatalf("状态未变化时重复发送 true 元数据包 %d 次", got)
	}
	if got := allayDancePacketCount(t, player, allay.ID, false); got != 0 {
		t.Fatalf("状态未变化时发送 false 元数据包 %d 次", got)
	}

	// 唱片机停止：只发一次 false；下一帧不再重复。
	withoutRecord, ok := jukeboxState(false)
	if !ok || !w.SetBlock(8, groundY+1, 8, withoutRecord) {
		t.Fatal("无法停止唱片机")
	}
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, false); got != 1 {
		t.Fatalf("停止播放后 false 元数据包数 = %d, want 1", got)
	}
	if got := allayDancePacketCount(t, player, allay.ID, true); got != 0 {
		t.Fatalf("停止播放后 true 元数据包数 = %d, want 0", got)
	}
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, false); got != 0 {
		t.Fatalf("停止状态未变化时重复发送 false 元数据包 %d 次", got)
	}

	// Allay 移动出 3 格范围：发送 false；回到范围内：再发送 true。
	if !w.SetBlock(8, groundY+1, 8, withRecord) {
		t.Fatal("无法重新开始播放唱片机")
	}
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, true); got != 1 {
		t.Fatalf("重新开始播放后 true 元数据包数 = %d, want 1", got)
	}
	instance.entityMu.Lock()
	allay.X = 12.5 // 与唱片机水平距离 4 格，超出 3 格半径。
	instance.entityMu.Unlock()
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, false); got != 1 {
		t.Fatalf("Allay 移出范围后 false 元数据包数 = %d, want 1", got)
	}
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, false); got != 0 {
		t.Fatalf("Allay 停在范围外时重复发送 false 元数据包 %d 次", got)
	}
	instance.entityMu.Lock()
	allay.X = 8.5
	instance.entityMu.Unlock()
	allayDanceTick(t, instance, player)
	if got := allayDancePacketCount(t, player, allay.ID, true); got != 1 {
		t.Fatalf("Allay 回到范围后 true 元数据包数 = %d, want 1", got)
	}
}

// TestAllayCanDuplicateMetadataTransitions 验证 DATA_CAN_DUPLICATE（索引 17）
// 随复制冷却进入/结束切换，并同步给附近玩家且不重复发包。
func TestAllayCanDuplicateMetadataTransitions(t *testing.T) {
	if protocol.EntityMetadataAllayCanDuplicateIndex != 17 {
		t.Fatalf("Allay DATA_CAN_DUPLICATE 索引 = %d, want 17",
			protocol.EntityMetadataAllayCanDuplicateIndex)
	}
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	instance.entityMu.Lock()
	allay.NoAI = true
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	canDuplicatePacket := func(value bool) []byte {
		return protocol.EncodeEntityMetadataBool(allay.ID, protocol.EntityMetadataAllayCanDuplicateIndex, value)
	}
	count := func(value bool) int {
		return bytes.Count(buffer.Bytes(), canDuplicatePacket(value))
	}

	// 初始可复制，生成/跟踪元数据必须带 true。
	found := false
	for _, packet := range mobMetadataPackets(allay) {
		if bytes.Equal(packet, canDuplicatePacket(true)) {
			found = true
			break
		}
	}
	if !found {
		t.Fatal("生成/跟踪元数据缺少 DATA_CAN_DUPLICATE=true")
	}
	// 进入复制冷却：下一帧广播一次 false。
	instance.entityMu.Lock()
	allay.DuplicationCooldown = 3
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := count(false); got != 1 {
		t.Fatalf("进入冷却 false 元数据包数 = %d, want 1", got)
	}
	buffer.Reset()
	instance.tickMobs([]*session{player})
	if got := count(false); got != 0 {
		t.Fatalf("冷却状态未变时重复发送 false %d 次", got)
	}
	// 冷却归零：广播一次 true。
	instance.entityMu.Lock()
	allay.DuplicationCooldown = 1
	instance.entityMu.Unlock()
	buffer.Reset()
	instance.tickMobs([]*session{player}) // 本帧末尾冷却归零，下一帧同步 true
	instance.tickMobs([]*session{player})
	if got := count(true); got != 1 {
		t.Fatalf("冷却结束 true 元数据包数 = %d, want 1", got)
	}
}

// TestAllayDancingMetadataSpawnAndTracking 验证新生成/新跟踪的 Allay 在生成与
// 跟踪元数据中直接带上当前 DATA_DANCING，而不必等待后续状态变化。
func TestAllayDancingMetadataSpawnAndTracking(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	withRecord, ok := jukeboxState(true)
	if !ok || !w.SetBlock(8, groundY+1, 8, withRecord) {
		t.Fatal("无法放置播放中的唱片机")
	}
	allay := instance.addMob(world.DimensionOverworld, mobAllay, 8.5, float64(groundY+1), 8.5)
	if allay == nil {
		t.Fatal("生成 Allay 失败")
	}
	instance.entityMu.Lock()
	dancing := allay.AllayDancing
	instance.entityMu.Unlock()
	if !dancing {
		t.Fatal("生成时没有计算 Allay 的初始跳舞状态")
	}
	want := allayDancingMetadata(allay.ID, true)
	for _, packet := range mobMetadataPackets(allay) {
		if bytes.Equal(packet, want) {
			return
		}
	}
	t.Fatal("生成/跟踪元数据缺少 DATA_DANCING=true")
}
