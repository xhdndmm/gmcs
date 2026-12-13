//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
)

// TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive 验证 serverbound 覆盖
// 清单（docs/SERVERBOUND_COVERAGE.md）中“明确忽略”与未知 ID 的落地行为：
// play 读循环的 default 分支只丢弃数据包，不 panic、不断线、不影响后续包处理。
//
// 覆盖的包：Client Tick End（0x0C）、Player Loaded（0x2B）、
// Recipe Book Seen Recipe（0x2E，case 内忽略）与一个未声明的未知 ID；
// Player Movement Flags（0x20）已实现，这里发送合法 flags 验证处理它
// 不会影响后续包。另外再发几个格式非法但可识别的包，确认解析失败
// 也只是丢包。最后用一次位置同步证明会话仍在正常处理数据包。
func TestServerboundIgnoredAndUnknownPacketsKeepSessionAlive(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, observerConn := joinServer(t, cfg, "Observer")
	addr := observerConn.RemoteAddr().String()

	senderConn := joinAt(t, cfg, addr, "Sender")
	expectPlayPacket(t, observerConn, protocol.PlayPacketIDAddEntity)

	// 已忽略/已实现的非交互包：负载不参与本用例断言。
	recipeBookSeen := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDRecipeBookSeenRecipe)
	recipeBookSeen = protocol.AppendVarInt(recipeBookSeen, 7)
	movementFlags := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerMovementFlags)
	movementFlags = append(movementFlags, 0x03)
	ignored := [][]byte{
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDClientTickEnd),
		movementFlags,
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerLoaded),
		recipeBookSeen,
		protocol.AppendVarInt(nil, 0x7E), // 未声明的未知 ID
	}
	// 格式非法但可识别的包：截断的 Container Click / Container Close、
	// 越界手枚举的 Swing Arm、带尾部多余字节的 Container Button Click。
	malformed := [][]byte{
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDContainerClick),
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDContainerClose),
	}
	invalidHand := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSwingArm)
	invalidHand = protocol.AppendVarInt(invalidHand, 2)
	malformed = append(malformed, invalidHand)
	trailing := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDContainerButtonClick)
	trailing = protocol.AppendVarInt(trailing, 0)
	trailing = protocol.AppendVarInt(trailing, 1)
	trailing = append(trailing, 0x00)
	malformed = append(malformed, trailing)

	for _, packet := range append(ignored, malformed...) {
		if err := protocol.WritePacketWithCompression(senderConn, packet, compressionThreshold); err != nil {
			t.Fatal(err)
		}
	}

	// 会话仍然存活：一次位置同步必须被处理并广播给观察者。
	_, spawnY, _ := instance.spawnPositionFor(world.DimensionOverworld)
	move := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerPosition)
	move = protocol.AppendFloat64(move, 1.5)
	move = protocol.AppendFloat64(move, spawnY)
	move = protocol.AppendFloat64(move, 0.5)
	move = protocol.AppendBool(move, true)
	if err := protocol.WritePacketWithCompression(senderConn, move, compressionThreshold); err != nil {
		t.Fatal(err)
	}
	expectPlayPacket(t, observerConn, protocol.PlayPacketIDEntityPositionSync)

	// 未被踢出：会话仍登记在服务器上。
	if findSession(t, instance, "Sender") == nil {
		t.Fatal("忽略的/非法的包导致会话被移除")
	}
}
