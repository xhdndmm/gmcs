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

// 鹦鹉跳舞：3 格内有正在播放的唱片机时鹦鹉进入跳舞状态（原版
// Parrot.DATA_DANCING，元数据索引 18），音乐停止或鹦鹉离开范围后停止跳舞；
// 状态变化只广播一次，新生成/迟到跟踪的鹦鹉由生成元数据补发当前值。

// parrotDancePacketCount 返回测试会话写缓冲中指定鹦鹉跳舞元数据包的出现次数。
func parrotDancePacketCount(t *testing.T, player *session, parrotID int32, dancing bool) int {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	packet := protocol.EncodeEntityMetadataBool(parrotID, protocol.EntityMetadataParrotDancingIndex, dancing)
	return bytes.Count(buffer.Bytes(), packet)
}

// parrotDanceTick 清空测试玩家写缓冲并只推进一帧生物 Tick，便于逐帧统计
// 跳舞元数据包而不受世界时间/天气等无关广播干扰。
func parrotDanceTick(t *testing.T, instance *Server, player *session) {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	buffer.Reset()
	instance.tickMobs([]*session{player})
}

// TestParrotDancingMetadataTransitions 验证鹦鹉 DATA_DANCING 只在唱片机开始/
// 停止或鹦鹉进出 3 格范围时广播一次，状态不变时不重复发包。
func TestParrotDancingMetadataTransitions(t *testing.T) {
	if protocol.EntityMetadataParrotDancingIndex != 18 {
		t.Fatalf("Parrot DATA_DANCING 索引 = %d, want 18（TamableAnimal flags 17 之后）",
			protocol.EntityMetadataParrotDancingIndex)
	}
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	parrot := instance.addMob(world.DimensionOverworld, mobParrot, 8.5, float64(groundY+1), 8.5)
	if parrot == nil {
		t.Skip("注册表缺少鹦鹉实体类型")
	}
	instance.entityMu.Lock()
	parrot.NoAI = true
	parrotID := parrot.ID
	instance.entityMu.Unlock()
	player := trialChamberTestPlayer(t, instance, 9.5, float64(groundY+1), 8.5)

	// 没有唱片机时默认 false，不应发送跳舞元数据。
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, true); got != 0 {
		t.Fatalf("无唱片机时 true 元数据包数 = %d, want 0", got)
	}
	if got := parrotDancePacketCount(t, player, parrotID, false); got != 0 {
		t.Fatalf("无唱片机时 false 元数据包数 = %d, want 0（默认值不必发包）", got)
	}

	// 唱片机开始播放：只发一次 true；下一帧状态不变，不应重复发包。
	withRecord, ok := jukeboxState(true)
	if !ok || !w.SetBlock(8, groundY+1, 8, withRecord) {
		t.Fatal("无法放置播放中的唱片机")
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, true); got != 1 {
		t.Fatalf("开始播放后 true 元数据包数 = %d, want 1", got)
	}
	if got := parrotDancePacketCount(t, player, parrotID, false); got != 0 {
		t.Fatalf("开始播放后 false 元数据包数 = %d, want 0", got)
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, true); got != 0 {
		t.Fatalf("状态未变化时重复发送 true 元数据包 %d 次", got)
	}

	// 唱片机停止：只发一次 false；下一帧不再重复。
	withoutRecord, ok := jukeboxState(false)
	if !ok || !w.SetBlock(8, groundY+1, 8, withoutRecord) {
		t.Fatal("无法停止唱片机")
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, false); got != 1 {
		t.Fatalf("停止播放后 false 元数据包数 = %d, want 1", got)
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, false); got != 0 {
		t.Fatalf("停止状态未变化时重复发送 false 元数据包 %d 次", got)
	}

	// 重新播放后把鹦鹉移出 3 格范围：发送 false；回到范围内：再发送 true。
	if !w.SetBlock(8, groundY+1, 8, withRecord) {
		t.Fatal("无法重新开始播放唱片机")
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, true); got != 1 {
		t.Fatalf("重新开始播放后 true 元数据包数 = %d, want 1", got)
	}
	instance.entityMu.Lock()
	parrot.X = 12.5 // 与唱片机水平距离 4 格，超出 3 格半径。
	instance.entityMu.Unlock()
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, false); got != 1 {
		t.Fatalf("鹦鹉移出范围后 false 元数据包数 = %d, want 1", got)
	}
	instance.entityMu.Lock()
	parrot.X = 8.5
	instance.entityMu.Unlock()
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID, true); got != 1 {
		t.Fatalf("鹦鹉回到范围后 true 元数据包数 = %d, want 1", got)
	}
}

// TestParrotDancingMetadataSpawnAndTracking 验证新生成/新跟踪的鹦鹉在生成与
// 跟踪元数据中直接带上当前 DATA_DANCING，而不必等待后续状态变化。
func TestParrotDancingMetadataSpawnAndTracking(t *testing.T) {
	instance := newHopperTestServer(t)
	groundY := hopperTestPad(t, instance, 8, 8, 6)
	w := instance.testWorld()
	withRecord, ok := jukeboxState(true)
	if !ok || !w.SetBlock(8, groundY+1, 8, withRecord) {
		t.Fatal("无法放置播放中的唱片机")
	}
	parrot := instance.addMob(world.DimensionOverworld, mobParrot, 8.5, float64(groundY+1), 8.5)
	if parrot == nil {
		t.Skip("注册表缺少鹦鹉实体类型")
	}
	instance.entityMu.Lock()
	dancing := parrot.ParrotDancing
	instance.entityMu.Unlock()
	if !dancing {
		t.Fatal("生成时没有计算鹦鹉的初始跳舞状态")
	}
	want := parrotDancingMetadata(parrot.ID, true)
	for _, packet := range mobMetadataPackets(parrot) {
		if bytes.Equal(packet, want) {
			return
		}
	}
	t.Fatal("生成/跟踪元数据缺少鹦鹉 DATA_DANCING=true")
}
