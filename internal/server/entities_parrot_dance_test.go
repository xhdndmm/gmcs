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

// 鹦鹉跳舞：1.21.11 的 Parrot 没有 DATA_DANCING 元数据字段。索引 18 是
// TamableAnimal.DATA_OWNERUUID_ID（OPTIONAL_LIVING_ENTITY_REFERENCE，类型 13），
// 19 才是 Parrot.DATA_VARIANT_ID；服务端若把布尔值写进索引 18，真实客户端
// 会按 Optional<EntityReference> 解码失败并断线。跳舞动画由客户端按附近
// 正在播放的唱片机本地驱动，服务端只保留 parrotDancing 谓词。

// parrotOwnerUUIDMetadataIndex 是 1.21.11 TamableAnimal.DATA_OWNERUUID_ID 的
// 元数据索引（Optional<EntityReference>）；服务端不得向客户端发送该索引。
// gmcs 曾误把它当作 Parrot.DATA_DANCING 写入布尔负载。
const parrotOwnerUUIDMetadataIndex uint8 = 18

// parrotDancePacketCount 返回测试会话写缓冲中“发往鹦鹉、索引 18”的元数据包
// 出现次数（true/false 两种负载都统计）。
func parrotDancePacketCount(t *testing.T, player *session, parrotID int32) int {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	return bytes.Count(buffer.Bytes(),
		protocol.EncodeEntityMetadataBool(parrotID, parrotOwnerUUIDMetadataIndex, true)) +
		bytes.Count(buffer.Bytes(),
			protocol.EncodeEntityMetadataBool(parrotID, parrotOwnerUUIDMetadataIndex, false))
}

// parrotDanceTick 清空测试玩家写缓冲并只推进一帧生物 Tick，便于逐帧统计
// 发往鹦鹉的元数据包而不受世界时间/天气等无关广播干扰。
func parrotDanceTick(t *testing.T, instance *Server, player *session) {
	t.Helper()
	buffer, ok := player.writer.(*bytes.Buffer)
	if !ok {
		t.Fatalf("测试会话写缓冲类型 = %T, want *bytes.Buffer", player.writer)
	}
	buffer.Reset()
	instance.tickMobs([]*session{player})
}

// TestParrotDancingSendsNoMetadata 验证鹦鹉的生成/跟踪元数据与跳舞 Tick 都
// 不再产生索引 18 的 Set Entity Data 包，同时唱片机检测逻辑仍然正确。
func TestParrotDancingSendsNoMetadata(t *testing.T) {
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

	// 生成/跟踪元数据不得包含索引 18（TamableAnimal owner UUID）。
	spawnFields := mobMetadataFieldsOf(t, mobMetadataPackets(parrot), parrotID)
	for _, field := range spawnFields {
		if field.index == parrotOwnerUUIDMetadataIndex {
			t.Fatalf("生成/跟踪元数据包含索引 %d（Parrot 没有该字段）", field.index)
		}
	}

	// 没有唱片机时鹦鹉不跳舞，也不应发包。
	instance.entityMu.Lock()
	dancing := instance.parrotDancing(parrot)
	instance.entityMu.Unlock()
	if dancing {
		t.Fatal("没有唱片机时 parrotDancing 应为 false")
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID); got != 0 {
		t.Fatalf("无唱片机时索引 18 元数据包数 = %d, want 0", got)
	}

	// 唱片机开始播放：服务端检测到跳舞条件，但不再发送元数据。
	withRecord, ok := jukeboxState(true)
	if !ok || !w.SetBlock(8, groundY+1, 8, withRecord) {
		t.Fatal("无法放置播放中的唱片机")
	}
	instance.entityMu.Lock()
	dancing = instance.parrotDancing(parrot)
	instance.entityMu.Unlock()
	if !dancing {
		t.Fatal("唱片机播放时 parrotDancing 应为 true")
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID); got != 0 {
		t.Fatalf("唱片机播放时索引 18 元数据包数 = %d, want 0", got)
	}
	// 播放持续时后续 Tick 同样不发包。
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID); got != 0 {
		t.Fatalf("持续播放时索引 18 元数据包数 = %d, want 0", got)
	}

	// 鹦鹉移出 3 格范围、唱片机停止后检测结果都应为 false，且仍不发包。
	instance.entityMu.Lock()
	parrot.X = 12.5 // 与唱片机水平距离 4 格，超出 3 格半径。
	instance.entityMu.Unlock()
	instance.entityMu.Lock()
	dancing = instance.parrotDancing(parrot)
	parrot.X = 8.5
	instance.entityMu.Unlock()
	if dancing {
		t.Fatal("鹦鹉移出 3 格后 parrotDancing 应为 false")
	}
	withoutRecord, ok := jukeboxState(false)
	if !ok || !w.SetBlock(8, groundY+1, 8, withoutRecord) {
		t.Fatal("无法停止唱片机")
	}
	instance.entityMu.Lock()
	dancing = instance.parrotDancing(parrot)
	instance.entityMu.Unlock()
	if dancing {
		t.Fatal("唱片机停止后 parrotDancing 应为 false")
	}
	parrotDanceTick(t, instance, player)
	if got := parrotDancePacketCount(t, player, parrotID); got != 0 {
		t.Fatalf("唱片机停止后索引 18 元数据包数 = %d, want 0", got)
	}
}
