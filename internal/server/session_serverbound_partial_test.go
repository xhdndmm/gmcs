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
	"gmcs/internal/registry"
	"gmcs/internal/world"
)

// 本文件覆盖 docs/SERVERBOUND_COVERAGE.md §5 里 serverbound partial 项的收口：
//
//	1. Player Rotation（0x1F）末尾 flags 字节 → 着地状态；
//	2. Swing Arm（0x3C）按 hand 广播主手（动画 0）/副手（动画 3）挥手；
//	3. Set Creative Mode Slot（0x37）组件白名单：只保留 item.Stack 能原样往返
//	   的组件，其余整包拒绝（不静默降级成默认物品）。

// sendPlayerRotation 发送 Player Rotation 包（末尾 flags 字节由 onGround 决定）。
func sendPlayerRotation(t *testing.T, conn net.Conn, yaw, pitch float32, onGround bool) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerRotation)
	packet = protocol.AppendFloat32(packet, yaw)
	packet = protocol.AppendFloat32(packet, pitch)
	packet = protocol.AppendBool(packet, onGround)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// sendTruncatedPlayerRotation 发送缺少末尾 flags 字节的 Player Rotation 包。
func sendTruncatedPlayerRotation(t *testing.T, conn net.Conn, yaw, pitch float32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerRotation)
	packet = protocol.AppendFloat32(packet, yaw)
	packet = protocol.AppendFloat32(packet, pitch)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// sendPlayerPositionOnGround 发送着地标志已知的 Player Position 包。
func sendPlayerPositionOnGround(t *testing.T, conn net.Conn, x, y, z float64, onGround bool) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPlayerPosition)
	packet = protocol.AppendFloat64(packet, x)
	packet = protocol.AppendFloat64(packet, y)
	packet = protocol.AppendFloat64(packet, z)
	packet = protocol.AppendBool(packet, onGround)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// awaitSessionPackets 用一条 /list 命令把读循环推进到“已处理此前所有包”：
// 只有收到 System Chat 回执后，测试才能安全读取会话状态（读循环按顺序处理包）。
func awaitSessionPackets(t *testing.T, conn net.Conn) {
	t.Helper()
	sendChatCommand(t, conn, "/list")
	expectSystemChat(t, conn, "当前有")
}

// TestPlayerRotationFlagsUpdateOnGround 验证 Player Rotation（0x1F）末尾 flags
// 字节按原版语义更新着地状态，且缺少 flags 字节的截断包被丢弃、不改变状态。
func TestPlayerRotationFlagsUpdateOnGround(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "Rotator")
	player := findSession(t, instance, "Rotator")

	// 先由位置包把着地状态置为 true，作为 rotation-only 包的对照基线。
	_, spawnY, _ := instance.spawnPositionFor(world.DimensionOverworld)
	sendPlayerPositionOnGround(t, conn, 0.5, spawnY, 0.5, true)
	awaitSessionPackets(t, conn)
	if !player.playerOnGround() {
		t.Fatal("位置包 flags bit0=1 未置为着地")
	}

	// rotation-only 包 flags bit0=0：必须把着地状态改回未着地。
	sendPlayerRotation(t, conn, 90, 10, false)
	awaitSessionPackets(t, conn)
	if player.playerOnGround() {
		t.Fatal("rotation-only 包 flags bit0=0 未更新着地状态")
	}

	// rotation-only 包 flags bit0=1：必须重新置为着地。
	sendPlayerRotation(t, conn, 120, 12, true)
	awaitSessionPackets(t, conn)
	if !player.playerOnGround() {
		t.Fatal("rotation-only 包 flags bit0=1 未更新着地状态")
	}
	if _, _, _, yaw, pitch := player.playerPosition(); yaw != 120 || pitch != 12 {
		t.Fatalf("rotation = (%v, %v), want (120, 12)", yaw, pitch)
	}

	// 缺少 flags 字节的截断包：解析失败被丢弃，朝向与着地状态必须保持不变。
	sendTruncatedPlayerRotation(t, conn, 30, 30)
	awaitSessionPackets(t, conn)
	if !player.playerOnGround() {
		t.Fatal("截断的 rotation 包不应改变着地状态")
	}
	if _, _, _, yaw, pitch := player.playerPosition(); yaw != 120 || pitch != 12 {
		t.Fatalf("截断的 rotation 包不应改变朝向：(%v, %v)", yaw, pitch)
	}
	if findSession(t, instance, "Rotator") == nil {
		t.Fatal("截断的 rotation 包导致会话被移除")
	}
}

// sendSwingArm 发送指定手的 Swing Arm 包。
func sendSwingArm(t *testing.T, conn net.Conn, hand int32) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSwingArm)
	packet = protocol.AppendVarInt(packet, hand)
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// expectAnimateAnimation 等待 Animate 包并断言实体 ID 与动画编号。
func expectAnimateAnimation(t *testing.T, conn net.Conn, wantEntityID int32, wantAnimation byte) {
	t.Helper()
	payload := expectPlayPacket(t, conn, protocol.PlayPacketIDAnimate)
	// expectPlayPacket 返回的是含包 ID 的完整包；先跳过包 ID 再读实体 ID。
	_, offset, err := protocol.DecodeVarInt(payload)
	if err != nil {
		t.Fatal(err)
	}
	entityID, next, err := protocol.DecodeVarInt(payload[offset:])
	if err != nil {
		t.Fatal(err)
	}
	offset += next
	if entityID != wantEntityID {
		t.Fatalf("Animate 实体 ID = %d, want %d", entityID, wantEntityID)
	}
	if offset >= len(payload) {
		t.Fatal("Animate 包缺少动画编号")
	}
	if payload[offset] != wantAnimation {
		t.Fatalf("Animate 动画编号 = %d, want %d (payload=%x)", payload[offset], wantAnimation, payload)
	}
}

// TestSwingArmOffHandBroadcastsOffhandAnimation 验证 Swing Arm（0x3C）按 hand
// 广播对应手臂：主手 → 动画 0，副手 → 动画 3。
func TestSwingArmOffHandBroadcastsOffhandAnimation(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.ViewDistance = 2
	instance, observerConn := joinServer(t, cfg, "Observer")
	addr := observerConn.RemoteAddr().String()

	swingerConn := joinAt(t, cfg, addr, "Swinger")
	expectPlayPacket(t, observerConn, protocol.PlayPacketIDAddEntity)
	swinger := findSession(t, instance, "Swinger")

	// 副手（hand=1）：原版 Animate 的“挥副手”动画编号是 3。
	sendSwingArm(t, swingerConn, 1)
	expectAnimateAnimation(t, observerConn, swinger.entityID, 3)

	// 主手（hand=0）：动画编号 0。
	sendSwingArm(t, swingerConn, 0)
	expectAnimateAnimation(t, observerConn, swinger.entityID, 0)
}

// sendSetCreativeSlotComponents 发送带数据组件的创造模式槽位包。
// added 是已编码的组件列表（组件数量 + 每个组件的 ID 与负载）。
func sendSetCreativeSlotComponents(t *testing.T, conn net.Conn, menuSlot int16, itemID, count int32, added []byte) {
	t.Helper()
	packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
	packet = protocol.AppendInt16(packet, menuSlot)
	packet = protocol.AppendVarInt(packet, count)
	if count > 0 {
		packet = protocol.AppendVarInt(packet, itemID)
		packet = append(packet, added...)
		packet = protocol.AppendVarInt(packet, 0) // removed components
	}
	if err := protocol.WritePacketWithCompression(conn, packet, compressionThreshold); err != nil {
		t.Fatal(err)
	}
}

// encodeCreativeComponents 编码 added components 列表（数量 + 每个组件 ID 与负载）。
func encodeCreativeComponents(componentIDs []int32, payloads [][]byte) []byte {
	buf := protocol.AppendVarInt(nil, int32(len(componentIDs)))
	for i, id := range componentIDs {
		buf = protocol.AppendVarInt(buf, id)
		buf = append(buf, payloads[i]...)
	}
	return buf
}

// TestSetCreativeSlotComponentWhitelist 验证创造模式槽位的组件白名单：
// 带专用字段的组件（附魔/耐久/改名/纹饰/铁砧惩罚）整包拒绝——它们无法由
// item.Stack 原样往返，保留会让附魔/耐久被静默清零；白名单组件（旗帜图案、
// 底色）正常解析并写入物品栏。
func TestSetCreativeSlotComponentWhitelist(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	cfg.StartingItems = nil
	instance, conn := joinServer(t, cfg, "Builder")

	// 协议层：无法往返的组件 ID 必须整包拒绝。
	// 3=damage、6=custom_name、13=enchantments、19=repair_cost、
	// 41=stored_enchantments、54=trim（见 internal/protocol/components.go）。
	dedicated := []int32{3, 6, 13, 19, 41, 54}
	for _, componentID := range dedicated {
		packet := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
		packet = protocol.AppendInt16(packet, 36)
		packet = protocol.AppendVarInt(packet, 1) // count
		packet = protocol.AppendVarInt(packet, 1) // item id（解析不校验注册表）
		packet = append(packet, encodeCreativeComponents([]int32{componentID}, [][]byte{{0x00}})...)
		packet = protocol.AppendVarInt(packet, 0) // removed components
		if _, err := protocol.ParseSetCreativeSlot(packet); err == nil {
			t.Fatalf("组件 %d 带专用字段、无法原样往返，应被拒绝", componentID)
		}
	}

	// removed components 非空同样整包拒绝（没有落地路径，不能静默丢弃）。
	removed := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
	removed = protocol.AppendInt16(removed, 36)
	removed = protocol.AppendVarInt(removed, 1) // count
	removed = protocol.AppendVarInt(removed, 1) // item id
	removed = protocol.AppendVarInt(removed, 0) // added components
	removed = protocol.AppendVarInt(removed, 1) // removed components
	removed = protocol.AppendVarInt(removed, 3) // damage
	if _, err := protocol.ParseSetCreativeSlot(removed); err == nil {
		t.Fatal("removed components 非空应整包拒绝")
	}

	// 白名单组件（旗帜图案 + 底色）必须正常解析并保留负载。
	bannerID, err := registry.ItemID("minecraft:white_banner")
	if err != nil {
		t.Fatal(err)
	}
	bannerPatterns := protocol.AppendVarInt(nil, 1) // 1 层
	bannerPatterns = protocol.AppendVarInt(bannerPatterns, 5)
	bannerPatterns = protocol.AppendVarInt(bannerPatterns, 14)
	baseColor := protocol.AppendVarInt(nil, 0)
	acceptedComponents := encodeCreativeComponents(
		[]int32{item.ComponentBannerPatterns, item.ComponentBaseColor},
		[][]byte{bannerPatterns, baseColor})

	accepted := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDSetCreativeSlot)
	accepted = protocol.AppendInt16(accepted, 37)
	accepted = protocol.AppendVarInt(accepted, 1)
	accepted = protocol.AppendVarInt(accepted, bannerID)
	accepted = append(accepted, acceptedComponents...)
	accepted = protocol.AppendVarInt(accepted, 0) // removed components
	slot, err := protocol.ParseSetCreativeSlot(accepted)
	if err != nil {
		t.Fatalf("白名单组件应被接受：%v", err)
	}
	if len(slot.Components) != 2 {
		t.Fatalf("组件数量 = %d, want 2", len(slot.Components))
	}

	// 落地：被拒绝的槽位保持空，白名单组件的槽位写入并回执。
	enchantments := encodeCreativeComponents([]int32{13}, [][]byte{protocol.AppendVarInt(nil, 0)})
	sendSetCreativeSlotComponents(t, conn, 36, bannerID, 1, enchantments)
	sendSetCreativeSlotComponents(t, conn, 37, bannerID, 1, acceptedComponents)
	expectPlayPacket(t, conn, protocol.PlayPacketIDSetPlayerInventory)

	player := activeSession(t, instance, "Builder")
	if stack := player.inventory.Get(item.SlotHotbarStart); !stack.IsEmpty() {
		t.Fatalf("带无法往返组件的槽位应保持空，得到 %+v", stack)
	}
	stack := player.inventory.Get(item.SlotHotbarStart + 1)
	if stack.Count != 1 || stack.ItemID != bannerID {
		t.Fatalf("白名单组件槽位 = %+v, want 1×%d", stack, bannerID)
	}
	payload, ok := stack.Component(item.ComponentBannerPatterns)
	if !ok || len(payload) != 3 {
		t.Fatalf("banner_patterns 组件未保留：present=%v payload=%v", ok, payload)
	}
	if _, ok := stack.Component(item.ComponentBaseColor); !ok {
		t.Fatal("base_color 组件未保留")
	}
}
