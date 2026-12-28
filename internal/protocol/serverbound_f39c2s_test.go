//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import "testing"

// f39C2SPacket 拼接包 ID 与负载，供本文件的 serverbound 审计解析测试使用。
func f39C2SPacket(packetID int32, payload []byte) []byte {
	packet := AppendVarInt(nil, packetID)
	return append(packet, payload...)
}

// TestF39C2SParseQueryBlockNBT 验证 Query Block NBT（0x01）的
// transaction id + Position 布局，以及截断、尾部字节和错误包 ID。
func TestF39C2SParseQueryBlockNBT(t *testing.T) {
	payload := AppendVarInt(nil, 0x1020304)
	payload = AppendInt64(payload, PackPosition(-17500000, -64, 29999999))
	packet := f39C2SPacket(PlayServerboundPacketIDQueryBlockNBT, payload)

	transactionID, x, y, z, err := ParseQueryBlockNBT(packet)
	if err != nil {
		t.Fatalf("ParseQueryBlockNBT: %v", err)
	}
	if transactionID != 0x1020304 || x != -17500000 || y != -64 || z != 29999999 {
		t.Fatalf("query = tx %d pos (%d,%d,%d)", transactionID, x, y, z)
	}

	if _, _, _, _, err := ParseQueryBlockNBT(packet[:len(packet)-1]); err == nil {
		t.Fatal("截断的 Position 应报错")
	}
	trailing := append(append([]byte(nil), packet...), 0x00)
	if _, _, _, _, err := ParseQueryBlockNBT(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	wrongID := f39C2SPacket(PlayServerboundPacketIDQueryEntityNBT, payload)
	if _, _, _, _, err := ParseQueryBlockNBT(wrongID); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParseSetDifficulty 验证 Set Difficulty（0x03）的
// 0–3 枚举边界与尾部字节校验。
func TestF39C2SParseSetDifficulty(t *testing.T) {
	for _, want := range []int32{0, 1, 2, 3} {
		got, err := ParseSetDifficulty(f39C2SPacket(PlayServerboundPacketIDSetDifficulty, AppendVarInt(nil, want)))
		if err != nil || got != want {
			t.Fatalf("difficulty %d = %d, %v", want, got, err)
		}
	}
	for _, invalid := range []int32{-1, 4, 1000} {
		packet := f39C2SPacket(PlayServerboundPacketIDSetDifficulty, AppendVarInt(nil, invalid))
		if _, err := ParseSetDifficulty(packet); err == nil {
			t.Fatalf("difficulty %d 应报错", invalid)
		}
	}
	if _, err := ParseSetDifficulty(f39C2SPacket(PlayServerboundPacketIDSetDifficulty, nil)); err == nil {
		t.Fatal("缺少 difficulty 字段应报错")
	}
	trailing := f39C2SPacket(PlayServerboundPacketIDSetDifficulty, []byte{0x00, 0x00})
	if _, err := ParseSetDifficulty(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, err := ParseSetDifficulty(f39C2SPacket(PlayServerboundPacketIDChangeGameMode, []byte{0x00})); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParseConfigurationAcknowledged 验证 Configuration Acknowledged
// （0x0F）的空负载与尾部字节校验。
func TestF39C2SParseConfigurationAcknowledged(t *testing.T) {
	if err := ParseConfigurationAcknowledged(f39C2SPacket(PlayServerboundPacketIDConfigurationAcknowledged, nil)); err != nil {
		t.Fatalf("ParseConfigurationAcknowledged: %v", err)
	}
	if err := ParseConfigurationAcknowledged(f39C2SPacket(PlayServerboundPacketIDConfigurationAcknowledged, []byte{0x00})); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if err := ParseConfigurationAcknowledged(nil); err == nil {
		t.Fatal("缺少包 ID 应报错")
	}
	if err := ParseConfigurationAcknowledged(f39C2SPacket(PlayServerboundPacketIDPong, nil)); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParseSetSlotState 验证 Set Slot State（0x13）的
// slot id、window id 与状态布尔布局。
func TestF39C2SParseSetSlotState(t *testing.T) {
	payload := AppendVarInt(nil, 5)
	payload = AppendVarInt(payload, 0)
	payload = AppendBool(payload, true)
	packet := f39C2SPacket(PlayServerboundPacketIDSetSlotState, payload)

	slotID, windowID, state, err := ParseSetSlotState(packet)
	if err != nil {
		t.Fatalf("ParseSetSlotState: %v", err)
	}
	if slotID != 5 || windowID != 0 || !state {
		t.Fatalf("slot state = slot %d window %d state %v", slotID, windowID, state)
	}

	falsePayload := AppendVarInt(nil, 0)
	falsePayload = AppendVarInt(falsePayload, 12)
	falsePayload = AppendBool(falsePayload, false)
	slotID, windowID, state, err = ParseSetSlotState(f39C2SPacket(PlayServerboundPacketIDSetSlotState, falsePayload))
	if err != nil || slotID != 0 || windowID != 12 || state {
		t.Fatalf("false slot state = slot %d window %d state %v, %v", slotID, windowID, state, err)
	}

	if _, _, _, err := ParseSetSlotState(packet[:len(packet)-1]); err == nil {
		t.Fatal("缺少状态布尔应报错")
	}
	missingWindow := f39C2SPacket(PlayServerboundPacketIDSetSlotState, AppendVarInt(nil, 5))
	if _, _, _, err := ParseSetSlotState(missingWindow); err == nil {
		t.Fatal("缺少 window id 应报错")
	}
	trailing := append(append([]byte(nil), packet...), 0x00)
	if _, _, _, err := ParseSetSlotState(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, _, _, err := ParseSetSlotState(f39C2SPacket(PlayServerboundPacketIDContainerClose, payload)); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParseQueryEntityNBT 验证 Query Entity NBT（0x18）的
// transaction id + entity id 布局。
func TestF39C2SParseQueryEntityNBT(t *testing.T) {
	payload := AppendVarInt(nil, 7)
	payload = AppendVarInt(payload, 123456)
	packet := f39C2SPacket(PlayServerboundPacketIDQueryEntityNBT, payload)

	transactionID, entityID, err := ParseQueryEntityNBT(packet)
	if err != nil {
		t.Fatalf("ParseQueryEntityNBT: %v", err)
	}
	if transactionID != 7 || entityID != 123456 {
		t.Fatalf("query = tx %d entity %d", transactionID, entityID)
	}

	if _, _, err := ParseQueryEntityNBT(packet[:len(packet)-1]); err == nil {
		t.Fatal("截断的 entity id 应报错")
	}
	trailing := append(append([]byte(nil), packet...), 0x00)
	if _, _, err := ParseQueryEntityNBT(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, _, err := ParseQueryEntityNBT(f39C2SPacket(PlayServerboundPacketIDQueryBlockNBT, payload)); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParseLockDifficulty 验证 Lock Difficulty（0x1C）的布尔值。
func TestF39C2SParseLockDifficulty(t *testing.T) {
	for _, want := range []bool{false, true} {
		raw := byte(0)
		if want {
			raw = 1
		}
		got, err := ParseLockDifficulty(f39C2SPacket(PlayServerboundPacketIDLockDifficulty, []byte{raw}))
		if err != nil || got != want {
			t.Fatalf("locked = %v, want %v (err=%v)", got, want, err)
		}
	}
	if _, err := ParseLockDifficulty(f39C2SPacket(PlayServerboundPacketIDLockDifficulty, nil)); err == nil {
		t.Fatal("缺少布尔字段应报错")
	}
	trailing := f39C2SPacket(PlayServerboundPacketIDLockDifficulty, []byte{0x01, 0x00})
	if _, err := ParseLockDifficulty(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, err := ParseLockDifficulty(f39C2SPacket(PlayServerboundPacketIDSetDifficulty, []byte{0x01})); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParsePickItemFromBlock 验证 Pick Item From Block（0x23）的
// BlockPos + includeData 布局。
func TestF39C2SParsePickItemFromBlock(t *testing.T) {
	payload := AppendInt64(nil, PackPosition(12, 70, -34))
	payload = AppendBool(payload, true)
	packet := f39C2SPacket(PlayServerboundPacketIDPickItemFromBlock, payload)

	x, y, z, includeData, err := ParsePickItemFromBlock(packet)
	if err != nil {
		t.Fatalf("ParsePickItemFromBlock: %v", err)
	}
	if x != 12 || y != 70 || z != -34 || !includeData {
		t.Fatalf("pick = pos (%d,%d,%d) includeData %v", x, y, z, includeData)
	}

	if _, _, _, _, err := ParsePickItemFromBlock(packet[:len(packet)-1]); err == nil {
		t.Fatal("缺少 includeData 应报错")
	}
	trailing := append(append([]byte(nil), packet...), 0x00)
	if _, _, _, _, err := ParsePickItemFromBlock(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, _, _, _, err := ParsePickItemFromBlock(f39C2SPacket(PlayServerboundPacketIDPickItemFromEntity, payload)); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParsePickItemFromEntity 验证 Pick Item From Entity（0x24）的
// entity id + includeData 布局。
func TestF39C2SParsePickItemFromEntity(t *testing.T) {
	payload := AppendVarInt(nil, 99)
	payload = AppendBool(payload, false)
	packet := f39C2SPacket(PlayServerboundPacketIDPickItemFromEntity, payload)

	entityID, includeData, err := ParsePickItemFromEntity(packet)
	if err != nil {
		t.Fatalf("ParsePickItemFromEntity: %v", err)
	}
	if entityID != 99 || includeData {
		t.Fatalf("pick = entity %d includeData %v", entityID, includeData)
	}

	if _, _, err := ParsePickItemFromEntity(packet[:len(packet)-1]); err == nil {
		t.Fatal("缺少 includeData 应报错")
	}
	missingEntity := f39C2SPacket(PlayServerboundPacketIDPickItemFromEntity, []byte{0x01})
	if _, _, err := ParsePickItemFromEntity(missingEntity); err == nil {
		t.Fatal("缺少 entity id 应报错")
	}
	trailing := append(append([]byte(nil), packet...), 0x00)
	if _, _, err := ParsePickItemFromEntity(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, _, err := ParsePickItemFromEntity(f39C2SPacket(PlayServerboundPacketIDPickItemFromBlock, payload)); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParseAdvancementTab 验证 Advancement Tab（0x31）的
// action + 可选页签 Identifier 布局。
func TestF39C2SParseAdvancementTab(t *testing.T) {
	openPayload := AppendVarInt(nil, 0)
	openPayload = AppendString(openPayload, "minecraft:story/root")
	action, tabID, err := ParseAdvancementTab(f39C2SPacket(PlayServerboundPacketIDAdvancementTab, openPayload))
	if err != nil {
		t.Fatalf("ParseAdvancementTab(open): %v", err)
	}
	if action != 0 || tabID != "minecraft:story/root" {
		t.Fatalf("open = action %d tab %q", action, tabID)
	}

	action, tabID, err = ParseAdvancementTab(f39C2SPacket(PlayServerboundPacketIDAdvancementTab, AppendVarInt(nil, 1)))
	if err != nil || action != 1 || tabID != "" {
		t.Fatalf("close = action %d tab %q, %v", action, tabID, err)
	}

	if _, _, err := ParseAdvancementTab(f39C2SPacket(PlayServerboundPacketIDAdvancementTab, AppendVarInt(nil, 2))); err == nil {
		t.Fatal("越界 action 应报错")
	}
	if _, _, err := ParseAdvancementTab(f39C2SPacket(PlayServerboundPacketIDAdvancementTab, AppendVarInt(nil, 0))); err == nil {
		t.Fatal("缺少页签 Identifier 应报错")
	}
	badID := AppendVarInt(nil, 0)
	badID = AppendString(badID, "Bad Id")
	if _, _, err := ParseAdvancementTab(f39C2SPacket(PlayServerboundPacketIDAdvancementTab, badID)); err == nil {
		t.Fatal("非法页签 Identifier 应报错")
	}
	trailing := f39C2SPacket(PlayServerboundPacketIDAdvancementTab, AppendVarInt(nil, 1))
	trailing = append(trailing, 0x00)
	if _, _, err := ParseAdvancementTab(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, _, err := ParseAdvancementTab(f39C2SPacket(PlayServerboundPacketIDSelectTrade, AppendVarInt(nil, 1))); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

// TestF39C2SParsePlayPong 验证 Pong（0x2C）的单个 int32 与长度校验。
func TestF39C2SParsePlayPong(t *testing.T) {
	packet := f39C2SPacket(PlayServerboundPacketIDPong, AppendInt32(nil, -123456789))
	got, err := ParsePlayPong(packet)
	if err != nil {
		t.Fatalf("ParsePlayPong: %v", err)
	}
	if got != -123456789 {
		t.Fatalf("pong = %d, want -123456789", got)
	}
	if _, err := ParsePlayPong(packet[:len(packet)-1]); err == nil {
		t.Fatal("截断的 int32 应报错")
	}
	trailing := append(append([]byte(nil), packet...), 0x00)
	if _, err := ParsePlayPong(trailing); err == nil {
		t.Fatal("尾部多余字节应报错")
	}
	if _, err := ParsePlayPong(f39C2SPacket(PlayServerboundPacketIDPingRequest, AppendInt32(nil, 0))); err == nil {
		t.Fatal("错误的包 ID 应报错")
	}
}

func TestEncodeSelectAdvancementsTab(t *testing.T) {
	withTab := EncodeSelectAdvancementsTab("minecraft:story/root")
	id, off, err := DecodeVarInt(withTab)
	if err != nil || id != PlayPacketIDSelectAdvancementsTab {
		t.Fatalf("packet id = %#x (err=%v), want %#x", id, err, PlayPacketIDSelectAdvancementsTab)
	}
	hasTab, off, err := DecodeBool(withTab, off)
	if err != nil || !hasTab {
		t.Fatalf("hasTab = %v (err=%v), want true", hasTab, err)
	}
	tab, off, err := readStringAt(withTab, off)
	if err != nil || tab != "minecraft:story/root" || off != len(withTab) {
		t.Fatalf("tab = %q off=%d/%d err=%v", tab, off, len(withTab), err)
	}

	cleared := EncodeSelectAdvancementsTab("")
	id, off, err = DecodeVarInt(cleared)
	if err != nil || id != PlayPacketIDSelectAdvancementsTab {
		t.Fatalf("cleared packet id = %#x (err=%v), want %#x", id, err, PlayPacketIDSelectAdvancementsTab)
	}
	hasTab, off, err = DecodeBool(cleared, off)
	if err != nil || hasTab || off != len(cleared) {
		t.Fatalf("cleared hasTab=%v off=%d/%d err=%v", hasTab, off, len(cleared), err)
	}
}

func TestEncodeStartConfiguration(t *testing.T) {
	packet := EncodeStartConfiguration()
	id, off, err := DecodeVarInt(packet)
	if err != nil || id != PlayPacketIDStartConfiguration || off != len(packet) {
		t.Fatalf("start configuration id=%#x off=%d/%d err=%v", id, off, len(packet), err)
	}
}

func TestF39C2SMaliciousInputGuards(t *testing.T) {
	// AdvancementTab: 超长 Identifier（超过 MaxIdentifierLength）必须拒绝。
	oversized := make([]byte, MaxIdentifierLength+16)
	for i := range oversized {
		oversized[i] = 'a'
	}
	pkt := AppendVarInt(nil, PlayServerboundPacketIDAdvancementTab)
	pkt = AppendVarInt(pkt, 0)
	pkt = AppendString(pkt, "minecraft:"+string(oversized))
	if _, _, err := ParseAdvancementTab(pkt); err == nil {
		t.Fatal("超长 advancement tab id 应被拒绝")
	}

	// AdvancementTab: 声称极大字符串长度但实际负载为空（防 OOM 分配）。
	fakeLen := AppendVarInt(nil, PlayServerboundPacketIDAdvancementTab)
	fakeLen = AppendVarInt(fakeLen, 0)
	fakeLen = AppendVarInt(fakeLen, 1<<28)
	if _, _, err := ParseAdvancementTab(fakeLen); err == nil {
		t.Fatal("伪造超长字符串声明应被拒绝")
	}

	// SetSlotState: 非法布尔字节（非 0/1）必须拒绝。
	badBool := AppendVarInt(nil, PlayServerboundPacketIDSetSlotState)
	badBool = AppendVarInt(badBool, 0)
	badBool = AppendVarInt(badBool, 1)
	badBool = append(badBool, 0x02)
	if _, _, _, err := ParseSetSlotState(badBool); err == nil {
		t.Fatal("非法布尔字节应被拒绝")
	}

	// PickItemFromBlock: 非法布尔字节必须拒绝。
	badPickBlock := AppendVarInt(nil, PlayServerboundPacketIDPickItemFromBlock)
	badPickBlock = AppendInt64(badPickBlock, PackPosition(1, 64, 2))
	badPickBlock = append(badPickBlock, 0x05)
	if _, _, _, _, err := ParsePickItemFromBlock(badPickBlock); err == nil {
		t.Fatal("PickItemFromBlock 非法布尔字节应被拒绝")
	}

	// PickItemFromEntity: 非法布尔字节必须拒绝。
	badPickEntity := AppendVarInt(nil, PlayServerboundPacketIDPickItemFromEntity)
	badPickEntity = AppendVarInt(badPickEntity, 42)
	badPickEntity = append(badPickEntity, 0xFF)
	if _, _, err := ParsePickItemFromEntity(badPickEntity); err == nil {
		t.Fatal("PickItemFromEntity 非法布尔字节应被拒绝")
	}
}
