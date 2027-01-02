//[https://github.com/xhdndmm/gmcs]
//MIT License
//Copyright (c) 2026 喜欢电脑的猫咪

package protocol

import (
	"encoding/binary"
	"errors"
	"fmt"
)

// 本文件补 1.21.11（协议 774）serverbound 审计中缺失的 10 个 Play 包：
//
//   - Query Block NBT（0x01）
//   - Set Difficulty（0x03）
//   - Configuration Acknowledged（0x0F）
//   - Set Slot State（0x13）
//   - Query Entity NBT（0x18）
//   - Lock Difficulty（0x1C）
//   - Pick Item From Block（0x23）
//   - Pick Item From Entity（0x24）
//   - Pong（0x2C）
//   - Advancement Tab（0x31）
//
// 包 ID 取自 1.21.11 官方 packets 报告的 play.serverbound 段，字段布局对照
// 对应的 Serverbound*Packet STREAM_CODEC。gmcs 的 Play 分发目前没有这些
// case，收到时由 default 分支丢弃；本文件的解析函数只服务于审计表和布局
// 测试，不改变现有分发行为。

const (
	// PlayServerboundPacketIDQueryBlockNBT 是 Query Block NBT（0x01）：
	// F3+I 调试查询，transaction id + BlockPos。
	PlayServerboundPacketIDQueryBlockNBT = 0x01
	// PlayServerboundPacketIDSetDifficulty 是 Set Difficulty（0x03）：
	// 客户端请求把难度改为 0–3。
	PlayServerboundPacketIDSetDifficulty = 0x03
	// PlayServerboundPacketIDConfigurationAcknowledged 是
	// Configuration Acknowledged（0x0F）：空负载，客户端确认开始重配置。
	PlayServerboundPacketIDConfigurationAcknowledged = 0x0F
	// PlayServerboundPacketIDSetSlotState 是 Set Slot State（0x13）：
	// 槽位 ID、窗口 ID 与状态布尔。
	PlayServerboundPacketIDSetSlotState = 0x13
	// PlayServerboundPacketIDQueryEntityNBT 是 Query Entity NBT（0x18）：
	// F3+I 调试查询，transaction id + entity id。
	PlayServerboundPacketIDQueryEntityNBT = 0x18
	// PlayServerboundPacketIDLockDifficulty 是 Lock Difficulty（0x1C）：
	// 单个布尔，原版用于锁定或解锁难度。
	PlayServerboundPacketIDLockDifficulty = 0x1C
	// PlayServerboundPacketIDPickItemFromBlock 是 Pick Item From Block（0x23）：
	// BlockPos + includeData 布尔（创造模式中键选取方块物品）。
	PlayServerboundPacketIDPickItemFromBlock = 0x23
	// PlayServerboundPacketIDPickItemFromEntity 是 Pick Item From Entity（0x24）：
	// entity id + includeData 布尔（创造模式中键选取实体物品）。
	PlayServerboundPacketIDPickItemFromEntity = 0x24
	// PlayServerboundPacketIDPong 是 Pong（0x2C）：回应服务端 Play Ping。
	PlayServerboundPacketIDPong = 0x2C
	// PlayServerboundPacketIDAdvancementTab 是 Advancement Tab（0x31，原版
	// ServerboundSeenAdvancementsPacket）：action + 可选页签 Identifier。
	PlayServerboundPacketIDAdvancementTab = 0x31
)

var (
	errInvalidQueryBlockNBT       = errors.New("invalid query block nbt packet")
	errInvalidSetDifficulty       = errors.New("invalid set difficulty packet")
	errInvalidConfigAck           = errors.New("invalid configuration acknowledged packet")
	errInvalidSetSlotState        = errors.New("invalid set slot state packet")
	errInvalidQueryEntityNBT      = errors.New("invalid query entity nbt packet")
	errInvalidLockDifficulty      = errors.New("invalid lock difficulty packet")
	errInvalidPickItemFromBlock   = errors.New("invalid pick item from block packet")
	errInvalidPickItemFromEntity  = errors.New("invalid pick item from entity packet")
	errInvalidAdvancementTab      = errors.New("invalid advancement tab packet")
	errInvalidPlayPong            = errors.New("invalid play pong packet")
	errUnexpectedEOFBool          = errors.New("unexpected EOF reading bool")
	errAdvancementTabLenOutOfRang = errors.New("advancement tab id: string length out of range")
)

// ParseQueryBlockNBT 解析 Query Block NBT（0x01）。
// 布局：VarInt transaction id + Position（打包 int64）。原版服务端把方块
// 实体 NBT 写进 NBT Query Response（clientbound 0x79）回包。
func ParseQueryBlockNBT(packet []byte) (transactionID int32, x, y, z int, err error) {
	if len(packet) == 10 && packet[0] == PlayServerboundPacketIDQueryBlockNBT && packet[1] < 0x80 {
		x, y, z = UnpackPosition(int64(binary.BigEndian.Uint64(packet[2:10])))
		return int32(packet[1]), x, y, z, nil
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDQueryBlockNBT {
		return 0, 0, 0, 0, errInvalidQueryBlockNBT
	}
	offset := 1
	if transactionID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, 0, 0, fmt.Errorf("query block nbt transaction id: %w", err)
	}
	if transactionID < 0 {
		return 0, 0, 0, 0, fmt.Errorf("query block nbt transaction id %d must be non-negative", transactionID)
	}
	var position int64
	if position, offset, err = DecodeInt64(packet, offset); err != nil {
		return 0, 0, 0, 0, fmt.Errorf("query block nbt position: %w", err)
	}
	if offset != len(packet) {
		return 0, 0, 0, 0, fmt.Errorf("query block nbt packet has %d trailing bytes", len(packet)-offset)
	}
	x, y, z = UnpackPosition(position)
	return transactionID, x, y, z, nil
}

// ParseSetDifficulty 解析 Set Difficulty（0x03）：单个 VarInt。
// 原版 Difficulty 只有 Peaceful(0)/Easy(1)/Normal(2)/Hard(3)，越界值拒绝，
// 避免把非法枚举带到上层。
func ParseSetDifficulty(packet []byte) (int32, error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDSetDifficulty && packet[1] <= 3 {
		return int32(packet[1]), nil
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDSetDifficulty {
		return 0, errInvalidSetDifficulty
	}
	difficulty, offset, err := decodeVarIntAt(packet, 1)
	if err != nil {
		return 0, fmt.Errorf("set difficulty value: %w", err)
	}
	if difficulty < 0 || difficulty > 3 {
		return 0, fmt.Errorf("difficulty %d out of range", difficulty)
	}
	if offset != len(packet) {
		return 0, fmt.Errorf("set difficulty packet has %d trailing bytes", len(packet)-offset)
	}
	return difficulty, nil
}

// ParseConfigurationAcknowledged 解析 Configuration Acknowledged（0x0F）。
// 该包没有字段；尾部出现任何字节都说明帧格式与协议不符。
func ParseConfigurationAcknowledged(packet []byte) error {
	if len(packet) == 1 && packet[0] == PlayServerboundPacketIDConfigurationAcknowledged {
		return nil
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDConfigurationAcknowledged {
		return errInvalidConfigAck
	}
	return fmt.Errorf("configuration acknowledged packet has %d trailing bytes", len(packet)-1)
}

// ParseSetSlotState 解析 Set Slot State（0x13）：slot id VarInt、
// window id VarInt（原版 ContainerID）与状态布尔。slot/window 的合法性由
// 具体菜单状态结算，协议层只校验字段完整性和尾部字节。
func ParseSetSlotState(packet []byte) (slotID, windowID int32, state bool, err error) {
	if len(packet) == 4 && packet[0] == PlayServerboundPacketIDSetSlotState && packet[1] < 0x80 && packet[2] < 0x80 {
		b := packet[3]
		if b <= 1 {
			return int32(packet[1]), int32(packet[2]), b == 1, nil
		}
		return 0, 0, false, fmt.Errorf("set slot state value: invalid bool byte %#x", b)
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDSetSlotState {
		return 0, 0, false, errInvalidSetSlotState
	}
	offset := 1
	if slotID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, false, fmt.Errorf("set slot state slot id: %w", err)
	}
	if slotID < 0 {
		return 0, 0, false, fmt.Errorf("set slot state slot id %d must be non-negative", slotID)
	}
	if windowID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, false, fmt.Errorf("set slot state window id: %w", err)
	}
	if windowID < 0 {
		return 0, 0, false, fmt.Errorf("set slot state window id %d must be non-negative", windowID)
	}
	if state, offset, err = decodeStrictBoolAt(packet, offset); err != nil {
		return 0, 0, false, fmt.Errorf("set slot state value: %w", err)
	}
	if offset != len(packet) {
		return 0, 0, false, fmt.Errorf("set slot state packet has %d trailing bytes", len(packet)-offset)
	}
	return slotID, windowID, state, nil
}

// ParseQueryEntityNBT 解析 Query Entity NBT（0x18）：transaction id 与
// entity id 两个 VarInt。原版服务端用 NBT Query Response（clientbound 0x79）
// 回送实体 NBT。
func ParseQueryEntityNBT(packet []byte) (transactionID, entityID int32, err error) {
	if len(packet) == 3 && packet[0] == PlayServerboundPacketIDQueryEntityNBT && packet[1] < 0x80 && packet[2] < 0x80 {
		return int32(packet[1]), int32(packet[2]), nil
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDQueryEntityNBT {
		return 0, 0, errInvalidQueryEntityNBT
	}
	offset := 1
	if transactionID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, fmt.Errorf("query entity nbt transaction id: %w", err)
	}
	if transactionID < 0 {
		return 0, 0, fmt.Errorf("query entity nbt transaction id %d must be non-negative", transactionID)
	}
	if entityID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, 0, fmt.Errorf("query entity nbt entity id: %w", err)
	}
	if entityID < 0 {
		return 0, 0, fmt.Errorf("query entity nbt entity id %d must be non-negative", entityID)
	}
	if offset != len(packet) {
		return 0, 0, fmt.Errorf("query entity nbt packet has %d trailing bytes", len(packet)-offset)
	}
	return transactionID, entityID, nil
}

// ParseLockDifficulty 解析 Lock Difficulty（0x1C）：单个布尔。
func ParseLockDifficulty(packet []byte) (bool, error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDLockDifficulty {
		if packet[1] == 0 {
			return false, nil
		}
		if packet[1] == 1 {
			return true, nil
		}
		return false, fmt.Errorf("lock difficulty value: invalid bool byte %#x", packet[1])
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDLockDifficulty {
		return false, errInvalidLockDifficulty
	}
	locked, offset, err := decodeStrictBoolAt(packet, 1)
	if err != nil {
		return false, fmt.Errorf("lock difficulty value: %w", err)
	}
	if offset != len(packet) {
		return false, fmt.Errorf("lock difficulty packet has %d trailing bytes", len(packet)-offset)
	}
	return locked, nil
}

// ParsePickItemFromBlock 解析 Pick Item From Block（0x23）：
// BlockPos + includeData 布尔。
func ParsePickItemFromBlock(packet []byte) (x, y, z int, includeData bool, err error) {
	if len(packet) == 10 && packet[0] == PlayServerboundPacketIDPickItemFromBlock {
		b := packet[9]
		if b > 1 {
			return 0, 0, 0, false, fmt.Errorf("pick item from block include data: invalid bool byte %#x", b)
		}
		x, y, z = UnpackPosition(int64(binary.BigEndian.Uint64(packet[1:9])))
		return x, y, z, b == 1, nil
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDPickItemFromBlock {
		return 0, 0, 0, false, errInvalidPickItemFromBlock
	}
	position, offset, err := DecodeInt64(packet, 1)
	if err != nil {
		return 0, 0, 0, false, fmt.Errorf("pick item from block position: %w", err)
	}
	if includeData, offset, err = decodeStrictBoolAt(packet, offset); err != nil {
		return 0, 0, 0, false, fmt.Errorf("pick item from block include data: %w", err)
	}
	if offset != len(packet) {
		return 0, 0, 0, false, fmt.Errorf("pick item from block packet has %d trailing bytes", len(packet)-offset)
	}
	x, y, z = UnpackPosition(position)
	return x, y, z, includeData, nil
}

// ParsePickItemFromEntity 解析 Pick Item From Entity（0x24）：
// entity id VarInt + includeData 布尔。
func ParsePickItemFromEntity(packet []byte) (entityID int32, includeData bool, err error) {
	if len(packet) == 3 && packet[0] == PlayServerboundPacketIDPickItemFromEntity && packet[1] < 0x80 {
		b := packet[2]
		if b <= 1 {
			return int32(packet[1]), b == 1, nil
		}
		return 0, false, fmt.Errorf("pick item from entity include data: invalid bool byte %#x", b)
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDPickItemFromEntity {
		return 0, false, errInvalidPickItemFromEntity
	}
	offset := 1
	if entityID, offset, err = decodeVarIntAt(packet, offset); err != nil {
		return 0, false, fmt.Errorf("pick item from entity id: %w", err)
	}
	if entityID < 0 {
		return 0, false, fmt.Errorf("pick item from entity id %d must be non-negative", entityID)
	}
	if includeData, offset, err = decodeStrictBoolAt(packet, offset); err != nil {
		return 0, false, fmt.Errorf("pick item from entity include data: %w", err)
	}
	if offset != len(packet) {
		return 0, false, fmt.Errorf("pick item from entity packet has %d trailing bytes", len(packet)-offset)
	}
	return entityID, includeData, nil
}

// r1601IdentCharTable classifies bytes for Minecraft Identifier validation:
// 0 = invalid, 1 = namespace+path valid, 2 = path-only ('/'), 3 = separator (':').
var r1601IdentCharTable = func() [256]uint8 {
	var t [256]uint8
	for c := byte('a'); c <= 'z'; c++ {
		t[c] = 1
	}
	for c := byte('0'); c <= '9'; c++ {
		t[c] = 1
	}
	t['.'] = 1
	t['_'] = 1
	t['-'] = 1
	t['/'] = 2
	t[':'] = 3
	return t
}()

// ParseAdvancementTab 解析 Advancement Tab（0x31）：action VarInt；
// action=0（OPENED_TAB）后跟页签 Identifier，action=1（CLOSED_SCREEN）没有
// 后续字段。该包只影响客户端进度界面，不改变服务端进度数据。
func ParseAdvancementTab(packet []byte) (action int32, tabID string, err error) {
	if len(packet) == 2 && packet[0] == PlayServerboundPacketIDAdvancementTab && packet[1] == 1 {
		return 1, "", nil
	}
	if len(packet) >= 3 && packet[0] == PlayServerboundPacketIDAdvancementTab && packet[1] == 0 && packet[2] < 0x80 {
		length := int(packet[2])
		if length > len(packet)-3 {
			return 0, "", errAdvancementTabLenOutOfRang
		}
		end := 3 + length
		raw := packet[3:end]
		if !validIdentifierBytes(raw) {
			return 0, "", fmt.Errorf("invalid advancement tab id %q", raw)
		}
		if end != len(packet) {
			return 0, "", fmt.Errorf("advancement tab packet has %d trailing bytes", len(packet)-end)
		}
		return 0, string(raw), nil
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDAdvancementTab {
		return 0, "", errInvalidAdvancementTab
	}
	action, offset, err := decodeVarIntAt(packet, 1)
	if err != nil {
		return 0, "", fmt.Errorf("advancement tab action: %w", err)
	}
	switch action {
	case 0:
		length, nextOffset, err := decodeVarIntAt(packet, offset)
		if err != nil {
			return 0, "", fmt.Errorf("advancement tab id: %w", err)
		}
		if length < 0 || int(length) > len(packet)-nextOffset {
			return 0, "", errAdvancementTabLenOutOfRang
		}
		start := nextOffset
		end := start + int(length)
		raw := packet[start:end]
		if !validIdentifierBytes(raw) {
			return 0, "", fmt.Errorf("invalid advancement tab id %q", raw)
		}
		offset = end
		if offset != len(packet) {
			return 0, "", fmt.Errorf("advancement tab packet has %d trailing bytes", len(packet)-offset)
		}
		return action, string(raw), nil
	case 1:
		// CLOSED_SCREEN：没有 tab id 字段。
	default:
		return 0, "", fmt.Errorf("advancement tab action %d out of range", action)
	}
	if offset != len(packet) {
		return 0, "", fmt.Errorf("advancement tab packet has %d trailing bytes", len(packet)-offset)
	}
	return action, "", nil
}

// validIdentifierBytes reports whether value is a valid Minecraft Identifier
// without allocating a string. Because every permitted byte is ASCII, returning
// true also guarantees valid UTF-8.
func validIdentifierBytes(value []byte) bool {
	if len(value) == 0 || len(value) > MaxIdentifierLength {
		return false
	}
	seenColon := false
	seenSlash := false
	for i, c := range value {
		cls := r1601IdentCharTable[c]
		if cls == 1 {
			continue
		}
		if cls == 2 { // '/'
			if !seenColon {
				seenSlash = true
			}
			continue
		}
		if cls == 3 && !seenColon && !seenSlash && i > 0 && i+1 < len(value) {
			seenColon = true
			continue
		}
		return false
	}
	return true
}

// ParsePlayPong 解析 Pong（0x2C）：单个 int32。原版用它回应 Play 阶段的
// Ping（clientbound 0x3B）；gmcs 不发送该 Ping，因此没有待匹配的请求。
func ParsePlayPong(packet []byte) (int32, error) {
	if len(packet) == 5 && packet[0] == PlayServerboundPacketIDPong {
		return int32(binary.BigEndian.Uint32(packet[1:5])), nil
	}
	if len(packet) == 0 || packet[0] != PlayServerboundPacketIDPong {
		return 0, errInvalidPlayPong
	}
	return 0, fmt.Errorf("play pong payload size %d, want 4", len(packet)-1)
}

// decodeStrictBoolAt 解码布尔字节并严格拒绝非 0/1 值（防止畸形输入混过协议校验）。
func decodeStrictBoolAt(data []byte, offset int) (bool, int, error) {
	if uint(offset) >= uint(len(data)) {
		return false, offset, errUnexpectedEOFBool
	}
	switch data[offset] {
	case 0:
		return false, offset + 1, nil
	case 1:
		return true, offset + 1, nil
	default:
		return false, offset, fmt.Errorf("invalid bool byte %#x", data[offset])
	}
}
