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
	"gmcs/internal/item"
	"gmcs/internal/protocol"
	"gmcs/internal/world"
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

// TestF40C2SSessionDispatchCases 静态检查 session_play.go 的 switch 中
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
	file, err := parser.ParseFile(token.NewFileSet(), "session_play.go", nil, 0)
	if err != nil {
		t.Fatalf("parse session_play.go: %v", err)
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
		t.Errorf("session_play.go 的 switch 缺少 case protocol.%s", name)
	}
}

// TestServerboundSetSlotStateSyncsCrafter 验证 Set Slot State（0x13）接入
// 合成器窗口：空槽禁用/重新启用同步更新 crafterState.disabled 位掩码，
// 非空槽禁止禁用，窗口 ID 不匹配与旁观者被忽略。
func TestServerboundSetSlotStateSyncsCrafter(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "CrafterSlot")
	player := findSession(t, instance, "CrafterSlot")
	px, py, pz, _, _ := player.playerPosition()
	cx, cy, cz := int(px)+1, int(py), int(pz)
	placeBlockAt(t, instance, cx, cy, cz, crafterBlockName)

	// 预先在槽位 0 放入物品，用于验证非空槽禁止禁用。
	w := instance.worldFor(world.DimensionOverworld)
	stone, _ := item.FromName("minecraft:stone", 1)
	entity := world.BlockEntity{
		TypeID: crafterBlockEntityTypeID(),
		Items:  make([]world.ContainerItem, crafterSlots),
	}
	entity.Items[0] = containerItemFromStack(stone)
	if err := w.SetBlockEntity(cx, cy, cz, entity); err != nil {
		t.Fatalf("set crafter block entity: %v", err)
	}

	instance.openCrafter(player, cx, cy, cz)
	awaitSessionPackets(t, conn)
	windowID := player.windowID

	// 禁用空槽位 2（state=false）。
	f40C2SWrite(t, conn, f40C2SSetSlotStatePacket(2, windowID, false))
	awaitSessionPackets(t, conn)
	state := instance.crafterStateAt(world.DimensionOverworld, [3]int{cx, cy, cz})
	state.mu.Lock()
	disabled := state.disabled
	state.mu.Unlock()
	if disabled&(1<<2) == 0 {
		t.Fatalf("禁用槽位 2 后位掩码 = %#x，期望 bit 2 置位", disabled)
	}

	// 尝试禁用非空槽位 0：应被拒绝。
	f40C2SWrite(t, conn, f40C2SSetSlotStatePacket(0, windowID, false))
	awaitSessionPackets(t, conn)
	state.mu.Lock()
	disabled = state.disabled
	state.mu.Unlock()
	if disabled&(1<<0) != 0 {
		t.Fatalf("非空槽位 0 不应被禁用，位掩码 = %#x", disabled)
	}

	// 窗口 ID 不匹配：忽略。
	f40C2SWrite(t, conn, f40C2SSetSlotStatePacket(3, windowID+5, false))
	awaitSessionPackets(t, conn)
	state.mu.Lock()
	disabled = state.disabled
	state.mu.Unlock()
	if disabled&(1<<3) != 0 {
		t.Fatalf("错误窗口 ID 改变了禁用位掩码：%#x", disabled)
	}

	// 重新启用槽位 2（state=true）。
	f40C2SWrite(t, conn, f40C2SSetSlotStatePacket(2, windowID, true))
	awaitSessionPackets(t, conn)
	state.mu.Lock()
	disabled = state.disabled
	state.mu.Unlock()
	if disabled&(1<<2) != 0 {
		t.Fatalf("重新启用槽位 2 后位掩码 = %#x，期望 bit 2 清零", disabled)
	}
}

// TestServerboundPickItemFromBlock 验证 Pick Item From Block（0x23）：
// 创造模式拾取附近方块写入快捷栏并切换选中槽位，生存模式从背包交换，超距忽略。
func TestServerboundPickItemFromBlock(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "PickBlock")
	player := findSession(t, instance, "PickBlock")
	px, py, pz, _, _ := player.playerPosition()
	bx, by, bz := int(px)+1, int(py), int(pz)
	placeBlockAt(t, instance, bx, by, bz, "minecraft:diamond_block")
	diamondBlock, _ := item.FromName("minecraft:diamond_block", 1)

	pkt := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromBlock)
	pkt = protocol.AppendInt64(pkt, protocol.PackPosition(bx, by, bz))
	pkt = protocol.AppendBool(pkt, false)
	f40C2SWrite(t, conn, pkt)
	awaitSessionPackets(t, conn)

	slot := player.selectedHotbarSlot()
	got := player.inventory.Get(slot)
	if got.ItemID != diamondBlock.ItemID || got.Count != 1 {
		t.Fatalf("创造模式选取方块后手持 = %+v, want diamond_block x1", got)
	}

	// 超距方块（距离 > 6.5 格）应被忽略。
	placeBlockAt(t, instance, bx+15, by, bz, "minecraft:emerald_block")
	farPkt := protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDPickItemFromBlock)
	farPkt = protocol.AppendInt64(farPkt, protocol.PackPosition(bx+15, by, bz))
	farPkt = protocol.AppendBool(farPkt, false)
	f40C2SWrite(t, conn, farPkt)
	awaitSessionPackets(t, conn)
	if cur := player.inventory.Get(player.selectedHotbarSlot()); cur.ItemID != diamondBlock.ItemID {
		t.Fatalf("超距方块不应改变手持物品：%v", cur)
	}
}

// TestServerboundPickItemFromEntity 验证 Pick Item From Entity（0x24）：
// 创造模式选取附近生物获得刷怪蛋，选取含物品展示框获得展示物品。
func TestServerboundPickItemFromEntity(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	cfg.GameMode = "creative"
	instance, conn := joinServer(t, cfg, "PickEntity")
	player := findSession(t, instance, "PickEntity")
	px, py, pz, _, _ := player.playerPosition()

	// 在玩家附近注册一只猪实体。
	m := &mob{
		ID:     99001,
		Kind:   mobPig,
		Dim:    world.DimensionOverworld,
		X:      px + 1.5,
		Y:      py,
		Z:      pz,
		Health: 10,
	}
	instance.entityMu.Lock()
	if instance.mobs == nil {
		instance.mobs = make(map[int32]*mob)
	}
	instance.mobs[m.ID] = m
	instance.entityMu.Unlock()
	pigEgg, err := item.FromName("minecraft:pig_spawn_egg", 1)
	if err != nil {
		t.Fatal("missing pig_spawn_egg")
	}

	f40C2SWrite(t, conn, f40C2SPickItemFromEntityPacket(m.ID, false))
	awaitSessionPackets(t, conn)
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.ItemID != pigEgg.ItemID {
		t.Fatalf("选取猪实体后手持 = %+v, want pig_spawn_egg(%d)", got, pigEgg.ItemID)
	}

	// 在玩家附近放置一个带苹果的展示框，选取应返回苹果。
	apple, _ := item.FromName("minecraft:apple", 1)
	frameID := int32(99002)
	instance.entityMu.Lock()
	if instance.frames == nil {
		instance.frames = make(map[int32]*frameEntity)
	}
	instance.frames[frameID] = &frameEntity{
		ID:     frameID,
		Dim:    world.DimensionOverworld,
		X:      px + 1.0,
		Y:      py + 1.0,
		Z:      pz,
		ItemID: apple.ItemID,
		Item:   apple,
	}
	instance.entityMu.Unlock()

	f40C2SWrite(t, conn, f40C2SPickItemFromEntityPacket(frameID, false))
	awaitSessionPackets(t, conn)
	if got := player.inventory.Get(player.selectedHotbarSlot()); got.ItemID != apple.ItemID {
		t.Fatalf("选取含物品展示框后手持 = %+v, want apple(%d)", got, apple.ItemID)
	}
}

// TestServerboundAdvancementTabSelectsAndClears 验证 Advancement Tab（0x31）：
// 打开已加载的根进度页签保存选中状态并回送 Select Advancements Tab（0x53），
// 关闭或打开未知页签清空选中状态。
func TestServerboundAdvancementTabSelectsAndClears(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "AdvTab")
	player := findSession(t, instance, "AdvTab")
	writeAdvancementFilesAndLoad(t, instance, map[string]string{
		"testpack/data/test/advancement/story/root.json": `{
			"display": {
				"icon": {"item": "minecraft:grass_block"},
				"title": "Story",
				"description": "Root tab",
				"frame": "task"
			},
			"criteria": {
				"tick": {"trigger": "minecraft:tick"}
			}
		}`,
	})

	f40C2SWrite(t, conn, f40C2SAdvancementTabPacket(0, "test:story/root"))
	awaitSessionPackets(t, conn)
	if got := player.selectedAdvancementTabID(); got != "test:story/root" {
		t.Fatalf("选中进度页签 = %q, want test:story/root", got)
	}

	f40C2SWrite(t, conn, f40C2SAdvancementTabPacket(1, ""))
	awaitSessionPackets(t, conn)
	if got := player.selectedAdvancementTabID(); got != "" {
		t.Fatalf("关闭进度界面后页签 = %q, want empty", got)
	}

	f40C2SWrite(t, conn, f40C2SAdvancementTabPacket(0, "test:missing/tab"))
	awaitSessionPackets(t, conn)
	if got := player.selectedAdvancementTabID(); got != "" {
		t.Fatalf("未知进度页签不应选中，got %q", got)
	}
}

// TestServerboundConfigurationAcknowledgedReconfigures 验证服务端发起
// Start Configuration（0x74）后，客户端回送 Configuration Acknowledged（0x0F）
// 能够进入重配置握手并顺利返回 Play 阶段。
func TestServerboundConfigurationAcknowledgedReconfigures(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "ReconfigPlayer")
	player := findSession(t, instance, "ReconfigPlayer")

	if err := player.requestReconfiguration(); err != nil {
		t.Fatalf("requestReconfiguration: %v", err)
	}
	if !player.awaitingConfigAck.Load() {
		t.Fatal("requestReconfiguration 未置位 awaitingConfigAck")
	}
	// 客户端确认重配置，并在配置阶段回应 Known Packs 与 Finish Configuration。
	f40C2SWrite(t, conn, protocol.AppendVarInt(nil, protocol.PlayServerboundPacketIDConfigurationAcknowledged))
	knownPacksResp := protocol.AppendVarInt(nil, protocol.ConfigServerboundPacketIDKnownPacks)
	knownPacksResp = protocol.AppendVarInt(knownPacksResp, 1)
	knownPacksResp = protocol.AppendString(knownPacksResp, "minecraft")
	knownPacksResp = protocol.AppendString(knownPacksResp, "core")
	knownPacksResp = protocol.AppendString(knownPacksResp, "1.21.11")
	f40C2SWrite(t, conn, knownPacksResp)
	f40C2SWrite(t, conn, protocol.AppendVarInt(nil, protocol.ConfigPacketIDFinishConfiguration))

	awaitSessionPackets(t, conn)
	if player.awaitingConfigAck.Load() {
		t.Fatal("重配置完成后 awaitingConfigAck 仍为 true")
	}
	if findSession(t, instance, "ReconfigPlayer") == nil {
		t.Fatal("重配置完成后会话被意外移除")
	}
}

// TestServerboundPlayPongUpdatesLatency 验证通过网络发送 Play Pong（0x2C）
// 能够匹配服务端待回应 Ping 探针并更新延迟。
func TestServerboundPlayPongUpdatesLatency(t *testing.T) {
	cfg := config.Default()
	cfg.WorldDir = t.TempDir()
	cfg.SpawnMonsters = false
	instance, conn := joinServer(t, cfg, "PongPlayer")
	player := findSession(t, instance, "PongPlayer")

	player.sendPingProbe()
	player.pingMu.Lock()
	probeID := player.pendingPing
	player.pingMu.Unlock()
	if probeID == 0 {
		t.Fatal("sendPingProbe 未生成待回应 ID")
	}

	f40C2SWrite(t, conn, f40C2SPongPacket(probeID))
	awaitSessionPackets(t, conn)
	player.pingMu.Lock()
	remaining := player.pendingPing
	player.pingMu.Unlock()
	if remaining != 0 {
		t.Fatalf("收到匹配 Pong 后 pendingPing = %d, want 0", remaining)
	}
}

// TestConfigurationSendsNonSyncedWorldgenTags 验证配置阶段构建的 Update Tags
// 包包含非同步世界生成注册表标签（worldgen/structure、worldgen/world_preset、
// worldgen/flat_level_generator_preset），确保登录/配置阶段客户端收到正确数据。
func TestConfigurationSendsNonSyncedWorldgenTags(t *testing.T) {
	tags := registryTags()
	byRegistry := make(map[string]map[string][]int32, len(tags))
	for _, reg := range tags {
		m := make(map[string][]int32, len(reg.Tags))
		for _, tag := range reg.Tags {
			m[tag.Name] = tag.Entries
		}
		byRegistry[reg.Registry] = m
	}

	structTags, ok := byRegistry["minecraft:worldgen/structure"]
	if !ok {
		t.Fatal("Update Tags 缺少 minecraft:worldgen/structure")
	}
	if len(structTags) != 20 {
		t.Fatalf("minecraft:worldgen/structure 标签数 = %d, want 20", len(structTags))
	}
	for _, req := range []string{"minecraft:village", "minecraft:eye_of_ender_located", "minecraft:dolphin_located", "minecraft:on_trial_chambers_maps"} {
		if len(structTags[req]) == 0 {
			t.Errorf("minecraft:worldgen/structure 缺少非空标签 %s", req)
		}
	}

	if len(byRegistry["minecraft:worldgen/world_preset"]) != 2 {
		t.Fatalf("minecraft:worldgen/world_preset 标签数 = %d, want 2", len(byRegistry["minecraft:worldgen/world_preset"]))
	}
	if len(byRegistry["minecraft:worldgen/flat_level_generator_preset"]) != 1 {
		t.Fatalf("minecraft:worldgen/flat_level_generator_preset 标签数 = %d, want 1", len(byRegistry["minecraft:worldgen/flat_level_generator_preset"]))
	}

	// 验证 buildRegistryPackets 能成功预编码压缩帧。
	if _, tagsFrame, err := buildRegistryPackets(); err != nil || len(tagsFrame) == 0 {
		t.Fatalf("buildRegistryPackets tagsFrame err=%v len=%d", err, len(tagsFrame))
	}
}
