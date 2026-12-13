//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package server

import (
	"go/ast"
	"go/parser"
	"go/token"
	"net"
	"testing"

	"gmcs/internal/config"
	"gmcs/internal/protocol"
)

// f40C2SWrite 发送一个 Play 阶段 serverbound 包。
func f40C2SWrite(t *testing.T, conn net.Conn, packet []byte) {
	t.Helper()
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatalf("write packet: %v", err)
	}
}

// f40C2SSetDifficultyPacket 构造 Set Difficulty（0x03）。
func f40C2SSetDifficultyPacket(difficulty int32) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetDifficulty)
	return protocol.AppendVarInt(packet, difficulty)
}

// f40C2SLockDifficultyPacket 构造 Lock Difficulty（0x1C）。
func f40C2SLockDifficultyPacket(locked bool) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDLockDifficulty)
	return protocol.AppendBool(packet, locked)
}

// f40C2SQueryBlockNBTPacket 构造 Query Block NBT（0x01）。
func f40C2SQueryBlockNBTPacket(transactionID int32) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDQueryBlockNBT)
	packet = protocol.AppendVarInt(packet, transactionID)
	return protocol.AppendInt64(packet, protocol.PackPosition(0, 64, 0))
}

// f40C2SQueryEntityNBTPacket 构造 Query Entity NBT（0x18）。
func f40C2SQueryEntityNBTPacket(transactionID, entityID int32) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDQueryEntityNBT)
	packet = protocol.AppendVarInt(packet, transactionID)
	return protocol.AppendVarInt(packet, entityID)
}

// f40C2SSetSlotStatePacket 构造 Set Slot State（0x13）。
func f40C2SSetSlotStatePacket(slotID, windowID int32, active bool) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetSlotState)
	packet = protocol.AppendVarInt(packet, slotID)
	packet = protocol.AppendVarInt(packet, windowID)
	return protocol.AppendBool(packet, active)
}

// f40C2SPickItemFromBlockPacket 构造 Pick Item From Block（0x23）。
func f40C2SPickItemFromBlockPacket(includeData bool) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromBlock)
	packet = protocol.AppendInt64(packet, protocol.PackPosition(0, 64, 0))
	return protocol.AppendBool(packet, includeData)
}

// f40C2SPickItemFromEntityPacket 构造 Pick Item From Entity（0x24）。
func f40C2SPickItemFromEntityPacket(entityID int32, includeData bool) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromEntity)
	packet = protocol.AppendVarInt(packet, entityID)
	return protocol.AppendBool(packet, includeData)
}

// f40C2SPongPacket 构造 Pong（0x2C）。
func f40C2SPongPacket(id int32) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPong)
	return protocol.AppendInt32(packet, id)
}

// f40C2SAdvancementTabPacket 构造 Advancement Tab（0x31）：
// action 0（OPENED_TAB）带页签 Identifier，action 1（CLOSED_SCREEN）没有。
func f40C2SAdvancementTabPacket(action int32, tabID string) []byte {
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDAdvancementTab)
	packet = protocol.AppendVarInt(packet, action)
	if action == 0 {
		packet = appendTestString(packet, tabID)
	}
	return packet
}

// TestF40C2SDifficultyFollowsOperatorAndLock 验证 Set Difficulty 与
// Lock Difficulty 的权限、锁定与广播语义：2 级管理员可改难度；锁定后
// 客户端改难度被忽略；解锁后恢复可改。
func TestF40C2SDifficultyFollowsOperatorAndLock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Difficulty = "normal"
	cfg.DifficultyLocked = false
	cfg.Ops = config.StringList{"F40Operator"}
	instance, conn := joinServer(t, cfg, "F40Operator")

	f40C2SWrite(t, conn, f40C2SSetDifficultyPacket(3))
	awaitSessionPackets(t, conn)
	if got := instance.difficultyID(); got != 3 {
		t.Fatalf("Set Difficulty 后难度 = %d, want 3", got)
	}
	if instance.difficultyLocked() {
		t.Fatal("Set Difficulty 不应改变锁定标志")
	}

	f40C2SWrite(t, conn, f40C2SLockDifficultyPacket(true))
	awaitSessionPackets(t, conn)
	if !instance.difficultyLocked() {
		t.Fatal("Lock Difficulty(true) 未锁定难度")
	}

	// 锁定期间客户端请求被忽略，难度保持 Hard(3)。
	f40C2SWrite(t, conn, f40C2SSetDifficultyPacket(0))
	awaitSessionPackets(t, conn)
	if got := instance.difficultyID(); got != 3 {
		t.Fatalf("锁定后 Set Difficulty 仍改变了难度：%d", got)
	}

	f40C2SWrite(t, conn, f40C2SLockDifficultyPacket(false))
	awaitSessionPackets(t, conn)
	if instance.difficultyLocked() {
		t.Fatal("Lock Difficulty(false) 未解除锁定")
	}
	f40C2SWrite(t, conn, f40C2SSetDifficultyPacket(1))
	awaitSessionPackets(t, conn)
	if got := instance.difficultyID(); got != 1 {
		t.Fatalf("解锁后 Set Difficulty 难度 = %d, want 1", got)
	}
}

// TestF40C2SDifficultyRequiresOperator 验证非管理员发送 Set Difficulty /
// Lock Difficulty 不会改变服务器难度状态，也不会断线。
func TestF40C2SDifficultyRequiresOperator(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Difficulty = "normal"
	cfg.DifficultyLocked = false
	instance, conn := joinServer(t, cfg, "F40Guest")

	f40C2SWrite(t, conn, f40C2SSetDifficultyPacket(3))
	f40C2SWrite(t, conn, f40C2SLockDifficultyPacket(true))
	awaitSessionPackets(t, conn)
	if got := instance.difficultyID(); got != 2 {
		t.Fatalf("非管理员改变了难度：%d", got)
	}
	if instance.difficultyLocked() {
		t.Fatal("非管理员锁定了难度")
	}
	if findSession(t, instance, "F40Guest") == nil {
		t.Fatal("非管理员的难度包导致会话被移除")
	}
}

// TestF40C2SParseOnlyPacketsStayAlive 验证其余 8 个包（NBT 调试查询、
// 配置确认、槽位状态、选取物品、Pong、进度页签）在合法与非法负载下都只
// 解析校验后丢弃：不 panic、不断线、不改变难度等已实现状态。
func TestF40C2SParseOnlyPacketsStayAlive(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.Difficulty = "normal"
	cfg.DifficultyLocked = false
	instance, conn := joinServer(t, cfg, "F40Packets")
	player := findSession(t, instance, "F40Packets")

	valid := [][]byte{
		f40C2SQueryBlockNBTPacket(7),
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDConfigurationAcknowledged),
		f40C2SSetSlotStatePacket(0, 0, true),
		f40C2SQueryEntityNBTPacket(8, player.entityID),
		f40C2SPickItemFromBlockPacket(true),
		f40C2SPickItemFromEntityPacket(player.entityID, false),
		f40C2SPongPacket(123),
		f40C2SAdvancementTabPacket(0, "minecraft:story/root"),
		f40C2SAdvancementTabPacket(1, ""),
	}
	for _, packet := range valid {
		f40C2SWrite(t, conn, packet)
	}
	awaitSessionPackets(t, conn)
	if findSession(t, instance, "F40Packets") == nil {
		t.Fatal("合法解析包导致会话被移除")
	}
	if got := instance.difficultyID(); got != 2 {
		t.Fatalf("解析包改变了难度：%d", got)
	}
	if instance.difficultyLocked() {
		t.Fatal("解析包改变了难度锁定标志")
	}

	malformed := [][]byte{
		// Query Block NBT：只有 transaction id，缺 Position。
		protocol.AppendVarInt(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDQueryBlockNBT), 1),
		// Configuration Acknowledged：空负载后多一个字节。
		append(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDConfigurationAcknowledged), 0x00),
		// Set Slot State：缺 window id 与状态。
		protocol.AppendVarInt(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetSlotState), 0),
		// Query Entity NBT：缺 entity id。
		protocol.AppendVarInt(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDQueryEntityNBT), 1),
		// Pick Item From Block：Position 截断。
		append(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromBlock), 0, 0, 0, 0),
		// Pick Item From Entity：缺 entity id 与 includeData。
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromEntity),
		// Pong：负载只有 1 字节（需要 4）。
		append(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPong), 0x00),
		// Advancement Tab：action 0 缺 Identifier。
		protocol.AppendVarInt(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDAdvancementTab), 0),
		// Advancement Tab：action 越界。
		protocol.AppendVarInt(protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDAdvancementTab), 2),
		// Set Difficulty：缺 difficulty 字段。
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetDifficulty),
		// Lock Difficulty：缺布尔字段。
		protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDLockDifficulty),
	}
	for _, packet := range malformed {
		f40C2SWrite(t, conn, packet)
	}
	awaitSessionPackets(t, conn)
	if findSession(t, instance, "F40Packets") == nil {
		t.Fatal("非法负载导致会话被移除")
	}
}

// TestF40C2SSessionDispatchCases 静态检查 session_part3.go 的 switch 中
// 确实登记了这 10 个包 ID，避免“解析器存在但会话分发退回 default”。
func TestF40C2SSessionDispatchCases(t *testing.T) {
	want := map[string]bool{
		"PlayServerboundPacketIDQueryBlockNBT":             true,
		"PlayServerboundPacketIDSetDifficulty":             true,
		"PlayServerboundPacketIDConfigurationAcknowledged": true,
		"PlayServerboundPacketIDSetSlotState":              true,
		"PlayServerboundPacketIDQueryEntityNBT":            true,
		"PlayServerboundPacketIDLockDifficulty":            true,
		"PlayServerboundPacketIDPickItemFromBlock":         true,
		"PlayServerboundPacketIDPickItemFromEntity":        true,
		"PlayServerboundPacketIDPong":                      true,
		"PlayServerboundPacketIDAdvancementTab":            true,
	}
	file, err := parser.ParseFile(token.NewFileSet(), "session_part3.go", nil, 0)
	if err != nil {
		t.Fatalf("parse session_part3.go: %v", err)
	}
	ast.Inspect(file, func(node ast.Node) bool {
		clause, ok := node.(*ast.CaseClause)
		if !ok {
			return true
		}
		for _, expr := range clause.List {
			selector, ok := expr.(*ast.SelectorExpr)
			if !ok {
				continue
			}
			pkg, ok := selector.X.(*ast.Ident)
			if !ok || pkg.Name != "protocol" {
				continue
			}
			if want[selector.Sel.Name] {
				delete(want, selector.Sel.Name)
			}
		}
		return true
	})
	for name := range want {
		t.Errorf("session_part3.go 的 switch 缺少 case protocol.%s", name)
	}
}
